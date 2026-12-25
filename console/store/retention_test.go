package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestPostgresTagRetentionRoundTrip(t *testing.T) {
	dsn := os.Getenv("KREMISTRY_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("KREMISTRY_TEST_POSTGRES_URL is not set")
	}
	ctx := context.Background()
	s, err := Open(ctx, Postgres, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	repository := fmt.Sprintf("integration/retention-%d", time.Now().UnixNano())
	rule := &TagRetentionRule{Repository: repository, KeepCount: 2, PreserveRegex: "^v", UntaggedDays: 7}
	if err := s.CreateTagRetentionRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.DeleteTagRetentionRule(context.Background(), rule.ID) })
	now := time.Now().UTC().Truncate(time.Microsecond)
	if err := s.RecordManifestPush(ctx, repository, "v1", "sha256:postgres", now); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = s.RecordManifestDelete(context.Background(), repository, "sha256:postgres", time.Now().UTC())
	})
	states, err := s.ListRegistryTagStates(ctx, repository)
	if err != nil || len(states) != 1 || states[0].PushedAt == nil || !states[0].PushedAt.Equal(now) {
		t.Fatalf("PostgreSQL retention state=%+v,%v", states, err)
	}
	if err := s.RecordTagDelete(ctx, repository, "v1", now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	manifests, err := s.ListUnreferencedManifestStates(ctx, repository, now.Add(time.Minute))
	if err != nil || len(manifests) != 1 || manifests[0].Digest != "sha256:postgres" {
		t.Fatalf("PostgreSQL unreferenced state=%+v,%v", manifests, err)
	}
}

func TestTagRetentionRuleRequiresPreviewBeforeEnable(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	rule := &TagRetentionRule{Repository: "release/service", KeepCount: 3, PreserveRegex: `^v\d+$`, UntaggedDays: 14}
	if err := s.CreateTagRetentionRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	if rule.Enabled || rule.PreviewedAt != nil {
		t.Fatalf("new retention rule is not safely disabled: %+v", rule)
	}
	rule.Enabled = true
	if err := s.UpdateTagRetentionRule(ctx, rule); !errors.Is(err, ErrRetentionPreviewRequired) {
		t.Fatalf("enable before preview error=%v", err)
	}
	previewed := time.Now().UTC()
	if err := s.MarkTagRetentionRulePreviewed(ctx, rule.ID, previewed); err != nil {
		t.Fatal(err)
	}
	rule, _ = s.GetTagRetentionRule(ctx, rule.ID)
	rule.Enabled = true
	if err := s.UpdateTagRetentionRule(ctx, rule); err != nil {
		t.Fatalf("enable after preview: %v", err)
	}
	rule.KeepCount = 4
	rule.Enabled = false
	if err := s.UpdateTagRetentionRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	if rule.PreviewedAt != nil || rule.Enabled {
		t.Fatalf("policy edit did not invalidate preview: %+v", rule)
	}
	if err := s.CreateTagRetentionRule(ctx, &TagRetentionRule{Repository: "bad/name", KeepCount: 1, PreserveRegex: "["}); err == nil {
		t.Fatal("invalid preserve regex accepted")
	}
	if err := s.CreateTagRetentionRule(ctx, &TagRetentionRule{Repository: "disabled/all", PreserveRegex: "^v"}); err == nil {
		t.Fatal("rule without a deletion mode accepted")
	}
}

func TestRegistryRetentionStateTracksPushAndUntaggedTransitions(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	now := time.Now().UTC().Truncate(time.Second)
	if err := s.RecordManifestPush(ctx, "org/app", "stable", "sha256:first", now.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordManifestPush(ctx, "org/app", "stable", "sha256:second", now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	old, err := s.ListUnreferencedManifestStates(ctx, "org/app", now)
	if err != nil || len(old) != 1 || old[0].Digest != "sha256:first" {
		t.Fatalf("replaced digest was not marked unreferenced: %+v, %v", old, err)
	}
	if err := s.ObserveTag(ctx, "org/app", "legacy", "sha256:legacy", now); err != nil {
		t.Fatal(err)
	}
	states, err := s.ListRegistryTagStates(ctx, "org/app")
	if err != nil {
		t.Fatal(err)
	}
	var legacy *RegistryTagState
	for _, state := range states {
		if state.Tag == "legacy" {
			legacy = state
		}
	}
	if legacy == nil || legacy.PushedAt != nil {
		t.Fatalf("observed legacy tag invented push time: %+v", legacy)
	}
	if err := s.RecordTagDelete(ctx, "org/app", "stable", now); err != nil {
		t.Fatal(err)
	}
	untagged, err := s.ListUnreferencedManifestStates(ctx, "org/app", now)
	if err != nil || len(untagged) != 2 {
		t.Fatalf("last tag deletion did not mark manifest unreferenced: %+v, %v", untagged, err)
	}
	if err := s.RecordManifestPush(ctx, "org/app", "stable", "sha256:second", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordTagDelete(ctx, "org/app", "stable", now); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordManifestDelete(ctx, "org/app", "sha256:second", now); err != nil {
		t.Fatal(err)
	}
	untagged, err = s.ListUnreferencedManifestStates(ctx, "org/app", now.Add(time.Hour))
	if err != nil || len(untagged) != 1 || untagged[0].Digest != "sha256:first" {
		t.Fatalf("repush did not clear unreferenced state: %+v, %v", untagged, err)
	}
	if err := s.RecordManifestDelete(ctx, "org/app", "sha256:second", now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	states, _ = s.ListRegistryTagStates(ctx, "org/app")
	for _, state := range states {
		if state.Digest == "sha256:second" {
			t.Fatalf("manifest delete did not cascade tag state: %+v", state)
		}
	}
}

// TestObservedTagMoveClearsPushTime covers the upsert that decides pushed_at
// from the tag's previous digest. MySQL applies the SET assignments in
// order, so this fails there if digest is assigned before pushed_at reads it.
func TestObservedTagMoveClearsPushTime(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	pushed := time.Now().UTC().Truncate(time.Microsecond)
	if err := s.RecordManifestPush(ctx, "org/app", "v1", "sha256:first", pushed); err != nil {
		t.Fatal(err)
	}
	// Seeing the same digest again keeps the push time.
	if err := s.ObserveTag(ctx, "org/app", "v1", "sha256:first", pushed.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	states, err := s.ListRegistryTagStates(ctx, "org/app")
	if err != nil || len(states) != 1 || states[0].PushedAt == nil || !states[0].PushedAt.Equal(pushed) {
		t.Fatalf("same-digest observation lost the push time: %+v, %v", states, err)
	}
	// Seeing the tag on another digest means its push time is unknown.
	if err := s.ObserveTag(ctx, "org/app", "v1", "sha256:second", pushed.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	states, err = s.ListRegistryTagStates(ctx, "org/app")
	if err != nil || len(states) != 1 || states[0].Digest != "sha256:second" || states[0].PushedAt != nil {
		t.Fatalf("moved tag kept the old push time: %+v, %v", states[0], err)
	}
	old, err := s.ListUnreferencedManifestStates(ctx, "org/app", pushed.Add(time.Hour))
	if err != nil || len(old) != 1 || old[0].Digest != "sha256:first" {
		t.Fatalf("previous digest not marked unreferenced: %+v, %v", old, err)
	}
}
