package api

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/distribution/distribution/v3/console/session"
	"github.com/distribution/distribution/v3/console/store"
)

func TestRegistryClientUntagUsesTagDeleteEndpoint(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/v2/release/service/manifests/old" {
			t.Errorf("unexpected untag request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Header.Get("Authorization") == "" {
			t.Error("untag request was not authenticated")
		}
		called = true
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	client := &registryClient{base: server.URL, http: server.Client()}
	if err := client.untag(context.Background(), "release/service", "old"); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("untag endpoint was not called")
	}
}

type fakeRetentionRegistry struct {
	tagList        []string
	digests        map[string]string
	untagged       []string
	deletedDigests []string
}

func (f *fakeRetentionRegistry) catalog() ([]string, error) { return []string{"release/service"}, nil }
func (f *fakeRetentionRegistry) tags(string) ([]string, error) {
	return append([]string(nil), f.tagList...), nil
}
func (f *fakeRetentionRegistry) resolveDigest(_ string, tag string) (string, error) {
	digest, ok := f.digests[tag]
	if !ok {
		return "", fmt.Errorf("unknown tag %s", tag)
	}
	return digest, nil
}
func (f *fakeRetentionRegistry) untag(_ context.Context, _, tag string) error {
	f.untagged = append(f.untagged, tag)
	f.tagList = slices.DeleteFunc(f.tagList, func(candidate string) bool { return candidate == tag })
	return nil
}
func (f *fakeRetentionRegistry) deleteDigest(_, digest string) error {
	f.deletedDigests = append(f.deletedDigests, digest)
	return nil
}

func TestTagRetentionRuleAPIRequiresDryRunBeforeEnable(t *testing.T) {
	h, s := testSecretHandler(t)
	registry := &fakeRetentionRegistry{digests: map[string]string{}}
	h.retention = newRetentionEngine(s, registry)
	body := []byte(`{"repository":"release/service","keepCount":2,"preserveRegex":"^v","untaggedDays":7,"enabled":false}`)
	w := httptest.NewRecorder()
	h.handleCreateTagRetentionRule(w, httptest.NewRequest(http.MethodPost, "/api/tag-retention-rules", bytes.NewReader(body)))
	if w.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", w.Code, w.Body.String())
	}
	rules, err := s.ListTagRetentionRules(context.Background(), false)
	if err != nil || len(rules) != 1 {
		t.Fatalf("rules=%+v,%v", rules, err)
	}
	rule := rules[0]
	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/tag-retention-rules/"+rule.ID, bytes.NewReader(bytes.Replace(body, []byte("false"), []byte("true"), 1)))
	req.SetPathValue("id", rule.ID)
	h.handleUpdateTagRetentionRule(w, req)
	if w.Code != http.StatusConflict {
		t.Fatalf("enable before preview status=%d body=%s", w.Code, w.Body.String())
	}
	admin := createTestUser(t, s, "retention-admin", store.RoleAdmin)
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/tag-retention-rules/"+rule.ID+"/dry-run", nil)
	req.SetPathValue("id", rule.ID)
	req = req.WithContext(contextWithPrincipal(req.Context(), &session.Principal{User: admin}))
	h.handlePreviewTagRetentionRule(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("preview status=%d body=%s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/tag-retention-rules/"+rule.ID, bytes.NewReader(bytes.Replace(body, []byte("false"), []byte("true"), 1)))
	req.SetPathValue("id", rule.ID)
	h.handleUpdateTagRetentionRule(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("enable after preview status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestTagRetentionDryRunImmutabilityAndExecution(t *testing.T) {
	ctx := context.Background()
	_, s := testSecretHandler(t)
	repository := "release/service"
	registry := &fakeRetentionRegistry{
		tagList: []string{"newest", "second", "old", "v1", "locked", "legacy"},
		digests: map[string]string{
			"newest": "sha256:newest", "second": "sha256:second", "old": "sha256:old",
			"v1": "sha256:v1", "locked": "sha256:locked", "legacy": "sha256:legacy",
		},
	}
	engine := newRetentionEngine(s, registry)
	rule := &store.TagRetentionRule{Repository: repository, KeepCount: 2, PreserveRegex: `^v\d+$`, UntaggedDays: 7}
	if err := s.CreateTagRetentionRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateTagImmutabilityRule(ctx, &store.TagImmutabilityRule{RepositoryGlob: repository, TagGlob: "locked"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for index, tag := range []string{"newest", "second", "old", "v1", "locked"} {
		if err := s.RecordManifestPush(ctx, repository, tag, registry.digests[tag], now.Add(-time.Duration(index)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.RecordManifestPush(ctx, repository, "", "sha256:orphan", now.AddDate(0, 0, -10)); err != nil {
		t.Fatal(err)
	}

	preview, err := engine.runRule(ctx, rule, true, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if preview.Deleted != 0 || len(registry.untagged) != 0 || len(registry.deletedDigests) != 0 {
		t.Fatalf("dry run mutated registry: %+v", preview)
	}
	decisions := map[string]retentionDecision{}
	for _, decision := range preview.Decisions {
		key := decision.Tag
		if key == "" {
			key = decision.Digest
		}
		decisions[key] = decision
	}
	if decisions["old"].Protected {
		t.Fatal("old tag was not selected")
	}
	if !decisions["v1"].Protected || decisions["v1"].ProtectionReason != "matches preserve regex" {
		t.Fatalf("preserve regex decision=%+v", decisions["v1"])
	}
	if !decisions["locked"].Protected || decisions["locked"].ProtectionReason != "tag immutability rule" {
		t.Fatalf("immutability decision=%+v", decisions["locked"])
	}
	if !decisions["legacy"].Protected || decisions["legacy"].ProtectionReason != "push time unknown" {
		t.Fatalf("unknown push-time decision=%+v", decisions["legacy"])
	}
	if decisions["sha256:orphan"].Protected || decisions["sha256:orphan"].Action != "delete_manifest" {
		t.Fatalf("untagged manifest decision=%+v", decisions["sha256:orphan"])
	}

	executed, err := engine.runRule(ctx, rule, false, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if executed.Deleted != 2 || !slices.Equal(registry.untagged, []string{"old"}) || !slices.Equal(registry.deletedDigests, []string{"sha256:orphan"}) {
		t.Fatalf("retention mutations=%+v untagged=%v manifests=%v", executed, registry.untagged, registry.deletedDigests)
	}
	logs, err := s.ListAuditLogs(ctx, store.AuditLogFilter{Actor: "admin", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	actions := map[string]bool{}
	for _, log := range logs {
		actions[log.Action] = log.Outcome == "success" && log.TargetRepository == repository
	}
	if !actions["retention_untag"] || !actions["retention_manifest_delete"] {
		t.Fatalf("missing retention audit entries: %+v", logs)
	}
	updatedRule, err := s.GetTagRetentionRule(ctx, rule.ID)
	if err != nil || updatedRule.LastRunAt == nil {
		t.Fatalf("retention run timestamp=%+v,%v", updatedRule, err)
	}
}
