package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

func TestListedImagesAreTheReverseOfTheRemovalOrder(t *testing.T) {
	ctx := context.Background()
	h, s := testSecretHandler(t)
	registry, _ := fakeIndexRegistry(t, map[string]string{
		"v1": "2026-01-01T00:00:00Z", "v2": "2026-01-02T00:00:00Z", "v3": "2026-01-03T00:00:00Z", "unknown": "",
	})
	h.registry = registry
	pushed := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	if err := s.RecordManifestPush(ctx, "app", "v1", "sha256:v1", pushed); err != nil {
		t.Fatal(err)
	}

	w := httptest.NewRecorder()
	h.handleListTags(w, httptest.NewRequest(http.MethodGet, "/api/tags?repository=app", nil))
	var listed struct {
		Images []imageView `json:"images"`
	}
	if err := json.NewDecoder(w.Body).Decode(&listed); err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, image := range listed.Images {
		order = append(order, image.Tags...)
	}
	if want := []string{"v1", "v3", "v2", "unknown"}; !slices.Equal(order, want) {
		t.Fatalf("listed %v, want %v", order, want)
	}
	if first := listed.Images[0]; !first.Pushed || !first.Since.Equal(pushed) {
		t.Fatalf("v1 is listed as %+v", first)
	}
	if second := listed.Images[1]; second.Pushed || second.Since == nil {
		t.Fatalf("v3 is listed as %+v", second)
	}
	if last := listed.Images[3]; last.Since != nil {
		t.Fatalf("an image of unknown age got the date %v", last.Since)
	}
}

func TestLatestImageIsTheLastPush(t *testing.T) {
	ctx := context.Background()
	h, s := testSecretHandler(t)
	registry, _ := fakeIndexRegistry(t, map[string]string{"v1": "", "v2": "", "latest": ""})
	h.registry = registry
	if got, ok := h.latestImage(ctx, "app", []string{"latest", "v1"}); !ok || got.Tag != "latest" || got.PushedAt != nil {
		t.Fatalf("without a recorded push: %+v %v", got, ok)
	}
	if _, ok := h.latestImage(ctx, "app", nil); ok {
		t.Fatal("an empty repository has a latest image")
	}
	at := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	for i, push := range [][2]string{{"v1", "sha256:v1"}, {"v2", "sha256:v2"}, {"latest", "sha256:v2"}, {"gone", "sha256:gone"}} {
		if err := s.RecordManifestPush(ctx, "app", push[0], push[1], at.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	got, ok := h.latestImage(ctx, "app", []string{"latest", "v1", "v2"})
	if !ok || got.Tag != "v2" || got.Size != 1 || !got.PushedAt.Equal(at.Add(2*time.Minute)) {
		t.Fatalf("latest image %+v %v", got, ok)
	}
}

func TestImagesAreNamedByTheirExactVersion(t *testing.T) {
	got := byName([]string{"latest", "2", "2.4", "stable", "2.4.1"})
	if want := []string{"2.4.1", "2.4", "stable", "2", "latest"}; !slices.Equal(got, want) {
		t.Fatalf("named %v, want %v", got, want)
	}
}
