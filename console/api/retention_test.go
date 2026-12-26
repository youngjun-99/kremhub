package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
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
	indexes        map[string][]string
	childrenErr    error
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
func (f *fakeRetentionRegistry) children(_, digest string) ([]string, error) {
	return f.indexes[digest], f.childrenErr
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

// Platform images are pushed by digest before the index that a tag names, so
// they are recorded as untagged. Retention must still keep them.
func TestRetentionKeepsPlatformImagesOfLiveIndexes(t *testing.T) {
	ctx := context.Background()
	_, s := testSecretHandler(t)
	repository := "release/service"
	registry := &fakeRetentionRegistry{
		tagList: []string{"live"},
		digests: map[string]string{"live": "sha256:live"},
		indexes: map[string][]string{
			"sha256:live":   {"sha256:live-amd64", "sha256:live-nested"},
			"sha256:recent": {"sha256:recent-amd64"},
			"sha256:gone":   {"sha256:gone-amd64"},
			// an index may hold another index
			"sha256:live-nested": {"sha256:live-arm64"},
		},
	}
	engine := newRetentionEngine(s, registry)
	rule := &store.TagRetentionRule{Repository: repository, UntaggedDays: 7}
	if err := s.CreateTagRetentionRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	old := now.AddDate(0, 0, -30)
	for _, digest := range []string{"live-amd64", "live-arm64", "live-nested", "recent-amd64", "gone-amd64", "gone"} {
		if err := s.RecordManifestPush(ctx, repository, "", "sha256:"+digest, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.RecordManifestPush(ctx, repository, "live", "sha256:live", old); err != nil {
		t.Fatal(err)
	}
	// lost its tag a day ago: still inside the waiting period, children too
	if err := s.RecordManifestPush(ctx, repository, "", "sha256:recent", now.AddDate(0, 0, -1)); err != nil {
		t.Fatal(err)
	}

	registry.childrenErr = fmt.Errorf("registry unavailable")
	if _, err := engine.runRule(ctx, rule, false, "admin"); err == nil || len(registry.deletedDigests) != 0 {
		t.Fatalf("deleted %v without knowing what is in use (err=%v)", registry.deletedDigests, err)
	}
	registry.childrenErr = nil
	if _, err := engine.runRule(ctx, rule, false, "admin"); err != nil {
		t.Fatal(err)
	}
	slices.Sort(registry.deletedDigests)
	if want := []string{"sha256:gone", "sha256:gone-amd64"}; !slices.Equal(registry.deletedDigests, want) {
		t.Fatalf("deleted %v, want %v", registry.deletedDigests, want)
	}
}

// fakeIndexRegistry serves repository "app" with one multi-platform image per tag.
func fakeIndexRegistry(t *testing.T, created map[string]string) (*registryClient, *[]string) {
	t.Helper()
	deleted := &[]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ref := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		tag := strings.TrimPrefix(ref, "sha256:")
		tag = strings.TrimPrefix(strings.TrimPrefix(tag, "child-"), "config-")
		switch {
		case r.URL.Path == "/v2/_catalog":
			fmt.Fprint(w, `{"repositories":["app"]}`)
		case strings.HasSuffix(r.URL.Path, "/tags/list"):
			tags := []string{}
			for name := range created {
				tags = append(tags, name)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "app", "tags": tags})
		case r.Method == http.MethodDelete:
			*deleted = append(*deleted, tag)
			delete(created, tag)
			w.WriteHeader(http.StatusAccepted)
		case strings.HasPrefix(ref, "sha256:child-"):
			fmt.Fprintf(w, `{"config":{"digest":"sha256:config-%s","size":1},"layers":[]}`, tag)
		case strings.HasPrefix(ref, "sha256:config-"):
			if created[tag] == "" {
				fmt.Fprint(w, `{}`)
				return
			}
			fmt.Fprintf(w, `{"created":%q}`, created[tag])
		default:
			w.Header().Set("Docker-Content-Digest", "sha256:"+tag)
			if r.Method != http.MethodHead {
				fmt.Fprintf(w, `{"manifests":[{"digest":"sha256:attestation","platform":{"os":"unknown","architecture":"unknown"}},{"digest":"sha256:child-%s","platform":{"os":"linux","architecture":"amd64"}}]}`, tag)
			}
		}
	}))
	t.Cleanup(server.Close)
	return &registryClient{base: server.URL, http: server.Client()}, deleted
}

func TestImageLimitDeletesOldestIndexes(t *testing.T) {
	ctx := context.Background()
	h, s := testSecretHandler(t)
	if err := s.SetSetting(ctx, store.SettingRepoMaxImages, "3"); err != nil {
		t.Fatal(err)
	}
	created := map[string]string{
		"image-v1": "2026-01-01T00:00:00Z", "image-v2": "2026-01-02T00:00:00Z", "image-v3": "2026-01-03T00:00:00Z",
		"image-v4": "2026-01-04T00:00:00Z", "image-v5": "2026-01-05T00:00:00Z", "image-v6": "2026-01-06T00:00:00Z",
	}
	registry, deleted := fakeIndexRegistry(t, created)
	h.registry = registry
	// v1 was pushed again after everything else, so it is recent.
	if err := s.RecordManifestPush(ctx, "app", "image-v1", "sha256:image-v1", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if n, err := h.EnforceRepoLimits(ctx); err != nil || n != 3 {
		t.Fatalf("deleted %d, %v", n, err)
	}
	if want := []string{"image-v2", "image-v3", "image-v4"}; !slices.Equal(*deleted, want) {
		t.Fatalf("deleted %v, want %v", *deleted, want)
	}
}

func TestImageLimitNeverGuessesAnAge(t *testing.T) {
	ctx := context.Background()
	h, s := testSecretHandler(t)
	if err := s.SetSetting(ctx, store.SettingRepoMaxImages, "1"); err != nil {
		t.Fatal(err)
	}
	registry, deleted := fakeIndexRegistry(t, map[string]string{"a": "", "b": "", "c": "2026-01-01T00:00:00Z"})
	h.registry = registry
	if _, err := h.EnforceRepoLimits(ctx); err != nil {
		t.Fatal(err)
	}
	if want := []string{"c"}; !slices.Equal(*deleted, want) {
		t.Fatalf("deleted %v, want %v", *deleted, want)
	}
}

func TestGCLeavesUntaggedManifestsToARetentionRule(t *testing.T) {
	ctx := context.Background()
	_, s := testSecretHandler(t)
	jobs := &maintenanceJobs{store: s}
	if !jobs.collectsUntagged(ctx) {
		t.Fatal("GC keeps what no tag reaches")
	}
	rule := &store.TagRetentionRule{Repository: "app", UntaggedDays: 7}
	if err := s.CreateTagRetentionRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	if !jobs.collectsUntagged(ctx) {
		t.Fatal("a disabled rule changed GC")
	}
	if err := s.MarkTagRetentionRulePreviewed(ctx, rule.ID, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	rule.Enabled = true
	if err := s.UpdateTagRetentionRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	if jobs.collectsUntagged(ctx) {
		t.Fatal("GC ignores the waiting period of an enabled rule")
	}
}
