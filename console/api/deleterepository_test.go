package api

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/distribution/distribution/v3/configuration"
	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/internal/registrymaintenance"
	"github.com/distribution/distribution/v3/registry/handlers"
	_ "github.com/distribution/distribution/v3/registry/storage/driver/filesystem"
	"github.com/opencontainers/go-digest"
)

// realRegistry runs the registry itself on a temporary directory.
func realRegistry(t *testing.T) (*Handler, *store.Store) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the filesystem driver renames open files, which Windows refuses")
	}
	h, s := testSecretHandler(t)
	h.storageRoot = t.TempDir()
	config := &configuration.Configuration{Storage: configuration.Storage{
		"filesystem":  configuration.Parameters{"rootdirectory": h.storageRoot},
		"delete":      configuration.Parameters{"enabled": true},
		"cache":       configuration.Parameters{"blobdescriptor": "inmemory"},
		"maintenance": configuration.Parameters{"uploadpurging": map[any]any{"enabled": false}},
	}}
	config.Catalog.MaxEntries = 100
	server := httptest.NewServer(handlers.NewApp(t.Context(), config))
	t.Cleanup(server.Close)
	h.registry = &registryClient{base: server.URL, http: server.Client()}
	return h, s
}

func send(t *testing.T, h *Handler, method, url, contentType string, body []byte, want int) *http.Response {
	t.Helper()
	if !strings.HasPrefix(url, "http") {
		url = h.registry.base + url
	}
	req, err := http.NewRequest(method, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := h.registry.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if got, _ := io.ReadAll(resp.Body); resp.StatusCode != want {
		t.Fatalf("%s %s: %s %s, want %d", method, url, resp.Status, got, want)
	}
	return resp
}

var config = []byte(`{}`)

func pushConfig(t *testing.T, h *Handler, repo string) {
	t.Helper()
	start := send(t, h, http.MethodPost, "/v2/"+repo+"/blobs/uploads/", "", nil, http.StatusAccepted)
	send(t, h, http.MethodPut, start.Header.Get("Location")+"&digest="+digest.FromBytes(config).String(), "application/octet-stream", config, http.StatusCreated)
}

// pushImage pushes a one-blob image; ref is a tag, or "" to push it by digest.
func pushImage(t *testing.T, h *Handler, repo, ref string) {
	t.Helper()
	pushConfig(t, h, repo)
	const mediaType = "application/vnd.oci.image.manifest.v1+json"
	manifest := fmt.Appendf(nil, `{"schemaVersion":2,"mediaType":%q,"config":{"mediaType":"application/vnd.oci.image.config.v1+json","digest":%q,"size":%d},"layers":[]}`,
		mediaType, digest.FromBytes(config), len(config))
	if ref == "" {
		ref = digest.FromBytes(manifest).String()
	}
	send(t, h, http.MethodPut, "/v2/"+repo+"/manifests/"+ref, mediaType, manifest, http.StatusCreated)
}

func deleteRepository(h *Handler, query string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.handleDeleteRepository(w, httptest.NewRequest(http.MethodDelete, "/api/repository?repository="+query, nil))
	return w
}

func wantCatalog(t *testing.T, h *Handler, want ...string) {
	t.Helper()
	got, err := h.registry.catalog()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("catalog %v, want %v", got, want)
	}
}

func TestDeleteRepositoryAsksOnlyWhenItHasImages(t *testing.T) {
	h, _ := realRegistry(t)
	pushImage(t, h, "app", "v1")
	if w := deleteRepository(h, "app"); w.Code != http.StatusConflict {
		t.Fatalf("with images, unconfirmed: %d %s", w.Code, w.Body)
	}
	wantCatalog(t, h, "app")

	// the last image is deleted, the repository stays behind empty
	if err := h.registry.deleteManifest("app", "v1"); err != nil {
		t.Fatal(err)
	}
	wantCatalog(t, h, "app")
	if w := deleteRepository(h, "app"); w.Code != http.StatusOK {
		t.Fatalf("empty: %d %s", w.Code, w.Body)
	}
	wantCatalog(t, h)
	if w := deleteRepository(h, "app"); w.Code != http.StatusNotFound {
		t.Fatalf("deleted before: %d %s", w.Code, w.Body)
	}
}

func TestDeleteRepositoryThatNeverHadATag(t *testing.T) {
	h, _ := realRegistry(t)
	pushImage(t, h, "app", "")
	wantCatalog(t, h, "app")
	w := httptest.NewRecorder()
	h.handleListTags(w, httptest.NewRequest(http.MethodGet, "/api/tags?repository=app", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"tags":[]`) {
		t.Fatalf("tags: %d %s", w.Code, w.Body)
	}
	if w := deleteRepository(h, "app"); w.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	wantCatalog(t, h)
}

func TestDeleteRepositoryKeepsTheOnesBelowIt(t *testing.T) {
	h, _ := realRegistry(t)
	for _, repo := range []string{"team", "team/app", "team/app/web"} {
		pushImage(t, h, repo, "v1")
	}
	for _, step := range []struct {
		repo string
		left []string
	}{{"team", []string{"team/app", "team/app/web"}}, {"team/app/web", []string{"team/app"}}, {"team/app", nil}} {
		if w := deleteRepository(h, step.repo+"&withImages=true"); w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", step.repo, w.Code, w.Body)
		}
		wantCatalog(t, h, step.left...)
	}
	root := filepath.Join(h.storageRoot, "docker", "registry", "v2", "repositories")
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatalf("left behind: %v %v", entries, err)
	}
}

func TestDeletedRepositoryStartsOver(t *testing.T) {
	ctx := context.Background()
	h, s := realRegistry(t)
	pushImage(t, h, "app", "v1")
	blob := "/v2/app/blobs/" + digest.FromBytes(config).String()
	send(t, h, http.MethodHead, blob, "", nil, http.StatusOK) // now cached
	for _, err := range []error{
		s.RecordManifestPush(ctx, "app", "v1", "sha256:a", time.Now()),
		s.RecordManifestPush(ctx, "app/web", "v1", "sha256:a", time.Now()),
		s.SetRepoPolicy(ctx, "app", 7),
		s.SetRepositoryQuota(ctx, "app", 100, map[string]int64{"sha256:a": 40}),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if w := deleteRepository(h, "app&withImages=true"); w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	// docker push skips the layers this request finds
	send(t, h, http.MethodHead, blob, "", nil, http.StatusNotFound)
	if states, err := s.ListRegistryTagStates(ctx, "app"); err != nil || len(states) != 0 {
		t.Fatalf("tag states %v %v", states, err)
	}
	if states, err := s.ListRegistryTagStates(ctx, "app/web"); err != nil || len(states) != 1 {
		t.Fatalf("tag states of another repository %v %v", states, err)
	}
	if _, err := s.GetRepoPolicy(ctx, "app"); err != store.ErrNotFound {
		t.Fatalf("image limit: %v", err)
	}
	if quota, err := s.GetRepositoryQuota(ctx, "app"); err != nil || quota.LimitBytes != 100 || quota.UsedBytes != 0 {
		t.Fatalf("quota %+v %v", quota, err)
	}
	pushImage(t, h, "app", "v2")
	wantCatalog(t, h, "app")
}

func TestDeleteRepositoryHonorsImmutableTags(t *testing.T) {
	h, s := realRegistry(t)
	pushImage(t, h, "app", "v1")
	if err := s.CreateTagImmutabilityRule(context.Background(), &store.TagImmutabilityRule{RepositoryGlob: "app", TagGlob: "v*"}); err != nil {
		t.Fatal(err)
	}
	if w := deleteRepository(h, "app&withImages=true"); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "immutable") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	wantCatalog(t, h, "app")
	if !registrymaintenance.BeginMutation() {
		t.Fatal("pushes stay refused after a rejected delete")
	}
	registrymaintenance.EndMutation()
}
