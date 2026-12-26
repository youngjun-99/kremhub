package api

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/distribution/distribution/v3/console/store"
	registryclient "github.com/distribution/distribution/v3/internal/client"
	"github.com/distribution/distribution/v3/internal/registrymaintenance"
	"github.com/distribution/distribution/v3/internal/repositoryname"
	kremhubauth "github.com/distribution/distribution/v3/registry/auth/kremhub"
	"github.com/distribution/reference"
)

// registryClient calls the registry's own /v2/ API over loopback using the
// in-memory system credential. No side channel into storage internals: the
// console goes through the same authenticated HTTP surface as any client.
type registryClient struct {
	base string
	http *http.Client
}

type authenticatedRoundTripper struct{ next http.RoundTripper }

func (t authenticatedRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	clone := r.Clone(r.Context())
	clone.Header = r.Header.Clone()
	clone.SetBasicAuth(kremhubauth.SystemCredential())
	return t.next.RoundTrip(clone)
}

func newRegistryClient(addr string, useTLS bool) *registryClient {
	port := registryListenPort(addr)
	scheme := "http"
	transport := &http.Transport{}
	if useTLS {
		scheme = "https"
		// Loopback call to ourselves; the cert won't carry a 127.0.0.1 SAN.
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	return &registryClient{
		base: fmt.Sprintf("%s://127.0.0.1:%s", scheme, port),
		http: &http.Client{Timeout: 30 * time.Second, Transport: transport},
	}
}

const manifestAccept = "application/vnd.oci.image.index.v1+json, " +
	"application/vnd.oci.image.manifest.v1+json, " +
	"application/vnd.docker.distribution.manifest.list.v2+json, " +
	"application/vnd.docker.distribution.manifest.v2+json"

func (c *registryClient) do(r *http.Request) (*http.Response, error) {
	r.SetBasicAuth(kremhubauth.SystemCredential())
	return c.http.Do(r)
}

func (c *registryClient) getJSON(path, accept string, v any) (http.Header, error) {
	req, err := http.NewRequest(http.MethodGet, c.base+path, nil)
	if err != nil {
		return nil, err
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := c.do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("registry %s: %s: %s", path, resp.Status, strings.TrimSpace(string(body)))
	}
	if v != nil {
		if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
			return nil, err
		}
	}
	return resp.Header, nil
}

// catalog lists all repositories, following Link pagination.
func (c *registryClient) catalog() ([]string, error) {
	var repos []string
	path := "/v2/_catalog?n=100"
	for i := 0; i < 20 && path != ""; i++ { // hard cap: 2000 repos
		var page struct {
			Repositories []string `json:"repositories"`
		}
		hdr, err := c.getJSON(path, "", &page)
		if err != nil {
			return nil, err
		}
		repos = append(repos, page.Repositories...)
		path = nextLink(hdr.Get("Link"))
	}
	return repos, nil
}

var linkPattern = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

func nextLink(header string) string {
	m := linkPattern.FindStringSubmatch(header)
	if m == nil {
		return ""
	}
	u, err := url.Parse(m[1])
	if err != nil {
		return ""
	}
	if u.RawQuery != "" {
		return u.Path + "?" + u.RawQuery
	}
	return u.Path
}

func (c *registryClient) tags(repo string) ([]string, error) {
	var out struct {
		Tags []string `json:"tags"`
	}
	if _, err := c.getJSON("/v2/"+repo+"/tags/list", "", &out); err != nil {
		return nil, err
	}
	return out.Tags, nil
}

type manifestInfo struct {
	Digest       string           `json:"digest"`
	MediaType    string           `json:"mediaType"`
	TotalSize    int64            `json:"totalSize"`
	LayerCount   int              `json:"layerCount"`
	Platforms    []string         `json:"platforms,omitempty"`
	Architecture string           `json:"architecture,omitempty"`
	Created      *time.Time       `json:"created,omitempty"`
	Blobs        map[string]int64 `json:"-"`
}

type manifestDoc struct {
	MediaType string `json:"mediaType"`
	Config    struct {
		Digest string `json:"digest"`
		Size   int64  `json:"size"`
	} `json:"config"`
	Layers []struct {
		Digest string `json:"digest"`
		Size   int64  `json:"size"`
	} `json:"layers"`
	Manifests []struct {
		Digest   string `json:"digest"`
		Size     int64  `json:"size"`
		Platform struct {
			OS           string `json:"os"`
			Architecture string `json:"architecture"`
		} `json:"platform"`
	} `json:"manifests"`
}

// manifest resolves a tag to digest/size/platform information. For an image
// index it descends into up to 8 child manifests and sums their sizes.
func (c *registryClient) manifest(repo, reference string) (*manifestInfo, error) {
	var doc manifestDoc
	hdr, err := c.getJSON("/v2/"+repo+"/manifests/"+reference, manifestAccept, &doc)
	if err != nil {
		return nil, err
	}
	info := &manifestInfo{
		Digest:    hdr.Get("Docker-Content-Digest"),
		MediaType: doc.MediaType,
		Blobs:     map[string]int64{},
	}

	if len(doc.Manifests) > 0 { // image index / manifest list
		info.Created = c.indexCreated(repo, doc)
		for i, m := range doc.Manifests {
			info.Blobs[m.Digest] = m.Size
			if m.Platform.OS != "" || m.Platform.Architecture != "" {
				info.Platforms = append(info.Platforms, m.Platform.OS+"/"+m.Platform.Architecture)
			}
			if i >= 8 {
				continue
			}
			var child manifestDoc
			if _, err := c.getJSON("/v2/"+repo+"/manifests/"+m.Digest, manifestAccept, &child); err != nil {
				continue // attestation manifests etc. may not resolve; skip
			}
			info.TotalSize += child.Config.Size
			info.Blobs[child.Config.Digest] = child.Config.Size
			for _, l := range child.Layers {
				info.TotalSize += l.Size
				info.Blobs[l.Digest] = l.Size
			}
			info.LayerCount += len(child.Layers)
		}
		return info, nil
	}

	info.TotalSize = doc.Config.Size
	info.Blobs[doc.Config.Digest] = doc.Config.Size
	for _, l := range doc.Layers {
		info.TotalSize += l.Size
		info.Blobs[l.Digest] = l.Size
	}
	info.LayerCount = len(doc.Layers)

	// Fetch the config blob for created/architecture — small and cacheable.
	if doc.Config.Digest != "" {
		var cfg struct {
			Created      *time.Time `json:"created"`
			Architecture string     `json:"architecture"`
			OS           string     `json:"os"`
		}
		if _, err := c.getJSON("/v2/"+repo+"/blobs/"+doc.Config.Digest, "", &cfg); err == nil {
			info.Created = cfg.Created
			info.Architecture = cfg.OS + "/" + cfg.Architecture
		}
	}
	return info, nil
}

// indexCreated returns the build time of the first platform image in an index
// that has one. Attestations are listed with an "unknown" platform.
func (c *registryClient) indexCreated(repo string, index manifestDoc) *time.Time {
	for i, m := range index.Manifests {
		if i >= 8 {
			break
		}
		if m.Platform.OS == "unknown" {
			continue
		}
		var child manifestDoc
		if _, err := c.getJSON("/v2/"+repo+"/manifests/"+m.Digest, manifestAccept, &child); err != nil || child.Config.Digest == "" {
			continue
		}
		var cfg struct {
			Created *time.Time `json:"created"`
		}
		if _, err := c.getJSON("/v2/"+repo+"/blobs/"+child.Config.Digest, "", &cfg); err == nil && cfg.Created != nil {
			return cfg.Created
		}
	}
	return nil
}

// children lists the manifests an image index points at. A plain image has
// none, and neither has a manifest that no longer exists.
func (c *registryClient) children(repo, digest string) ([]string, error) {
	req, err := http.NewRequest(http.MethodGet, c.base+"/v2/"+repo+"/manifests/"+digest, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", manifestAccept)
	resp, err := c.do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("registry GET manifest: %s", resp.Status)
	}
	var doc manifestDoc
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return nil, err
	}
	digests := make([]string, 0, len(doc.Manifests))
	for _, m := range doc.Manifests {
		digests = append(digests, m.Digest)
	}
	return digests, nil
}

func (c *registryClient) repositoryBlobs(repo string) (map[string]int64, error) {
	tags, err := c.tags(repo)
	if err != nil {
		repositories, catalogErr := c.catalog()
		if catalogErr == nil && !slices.Contains(repositories, repo) {
			return map[string]int64{}, nil
		}
		return nil, err
	}
	blobs := map[string]int64{}
	for _, tag := range tags {
		info, err := c.manifest(repo, tag)
		if err != nil {
			return nil, err
		}
		manifestBlobs := info.Blobs
		if len(manifestBlobs) == 0 {
			manifestBlobs = map[string]int64{info.Digest: info.TotalSize}
		}
		for digest, size := range manifestBlobs {
			if size > blobs[digest] {
				blobs[digest] = size
			}
		}
	}
	return blobs, nil
}

// resolveDigest returns the manifest digest for a tag via HEAD.
func (c *registryClient) resolveDigest(repo, tag string) (string, error) {
	req, err := http.NewRequest(http.MethodHead, c.base+"/v2/"+repo+"/manifests/"+tag, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", manifestAccept)
	resp, err := c.do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("registry HEAD manifest: %s", resp.Status)
	}
	digest := resp.Header.Get("Docker-Content-Digest")
	if digest == "" {
		return "", fmt.Errorf("registry did not return Docker-Content-Digest")
	}
	return digest, nil
}

// deleteDigest deletes a manifest by digest (every tag pointing at it).
func (c *registryClient) deleteDigest(repo, digest string) error {
	req, err := http.NewRequest(http.MethodDelete, c.base+"/v2/"+repo+"/manifests/"+digest, nil)
	if err != nil {
		return err
	}
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("registry DELETE manifest: %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}

// untag removes only one tag association. It deliberately uses the shared
// distribution HTTP client TagService rather than deleting a digest, since a
// retention rule must not remove sibling tags that point at the same manifest.
func (c *registryClient) untag(ctx context.Context, repo, tag string) error {
	named, err := reference.WithName(repo)
	if err != nil {
		return err
	}
	repository, err := registryclient.NewRepository(named, c.base, authenticatedRoundTripper{next: c.http.Transport})
	if err != nil {
		return err
	}
	return repository.Tags(ctx).Untag(ctx, tag)
}

// deleteManifest deletes the manifest a tag points at. Note: this removes the
// digest, i.e. every tag pointing at the same image.
func (c *registryClient) deleteManifest(repo, tag string) error {
	digest, err := c.resolveDigest(repo, tag)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodDelete, c.base+"/v2/"+repo+"/manifests/"+digest, nil)
	if err != nil {
		return err
	}
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("registry DELETE manifest: %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}

// --- HTTP handlers ---

func repoParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	repo, err := repositoryname.Normalize(r.URL.Query().Get("repository"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid repository name")
		return "", false
	}
	return repo, true
}

func (h *Handler) handleListRepositories(w http.ResponseWriter, r *http.Request) {
	repos, err := h.registry.catalog()
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if repos == nil {
		repos = []string{}
	}
	counts, latest := h.repositorySummaries(r.Context(), repos)
	writeJSON(w, http.StatusOK, map[string]any{"repositories": repos, "tagCounts": counts, "latest": latest})
}

// latestImage is the image pushed last to a repository.
type latestImage struct {
	Tag      string     `json:"tag"`
	PushedAt *time.Time `json:"pushedAt,omitempty"`
	Size     int64      `json:"size,omitempty"`
}

// repositorySummaries reads how many tags each repository has and which image
// was pushed last, a few repositories at a time. What cannot be read is left out.
func (h *Handler) repositorySummaries(ctx context.Context, repos []string) (map[string]int, map[string]latestImage) {
	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		slots  = make(chan struct{}, 8)
		counts = make(map[string]int, len(repos))
		latest = make(map[string]latestImage, len(repos))
	)
	for _, repo := range repos {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			tags, err := h.registry.tags(repo)
			if err != nil {
				return
			}
			image, ok := h.latestImage(ctx, repo, tags)
			mu.Lock()
			defer mu.Unlock()
			counts[repo] = len(tags)
			if ok {
				latest[repo] = image
			}
		}()
	}
	wg.Wait()
	return counts, latest
}

// latestImage finds the image pushed last and the tag people know it by.
func (h *Handler) latestImage(ctx context.Context, repo string, tags []string) (latestImage, bool) {
	if len(tags) == 0 {
		return latestImage{}, false
	}
	states, err := h.store.ListRegistryTagStates(ctx, repo)
	if err != nil {
		return latestImage{}, false
	}
	var newest *store.RegistryTagState
	for _, state := range states {
		if state.PushedAt == nil || !slices.Contains(tags, state.Tag) {
			continue
		}
		if newest == nil || state.PushedAt.After(*newest.PushedAt) {
			newest = state
		}
	}
	if newest == nil {
		// pushed before the console kept track: only the name is known
		if slices.Contains(tags, "latest") {
			return latestImage{Tag: "latest"}, true
		}
		return latestImage{Tag: tags[len(tags)-1]}, true
	}
	names := []string{newest.Tag}
	for _, state := range states {
		if state.Digest == newest.Digest && slices.Contains(tags, state.Tag) {
			names = append(names, state.Tag)
		}
	}
	return latestImage{Tag: byName(names)[0], PushedAt: newest.PushedAt, Size: h.imageSize(repo, newest.Digest)}, true
}

// imageSize reads the size of an image once: a digest never changes content.
func (h *Handler) imageSize(repo, digest string) int64 {
	if size, ok := h.imageSizes.Load(digest); ok {
		return size.(int64)
	}
	info, err := h.registry.manifest(repo, digest)
	if err != nil {
		return 0
	}
	h.imageSizes.Store(digest, info.TotalSize)
	return info.TotalSize
}

func (h *Handler) handleListTags(w http.ResponseWriter, r *http.Request) {
	repo, ok := repoParam(w, r)
	if !ok {
		return
	}
	tags, err := h.registry.tags(repo)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if tags == nil {
		tags = []string{}
	}
	images, err := h.images(r.Context(), repo, tags)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"repository": repo, "tags": tags, "images": newestFirst(images)})
}

func (h *Handler) handleGetManifest(w http.ResponseWriter, r *http.Request) {
	repo, ok := repoParam(w, r)
	if !ok {
		return
	}
	tag := r.URL.Query().Get("tag")
	if tag == "" {
		writeError(w, http.StatusBadRequest, "tag is required")
		return
	}
	info, err := h.registry.manifest(repo, tag)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

// handleDeleteRepository removes a whole repository (every tag and manifest
// reference) by deleting its storage subtree. Content-addressed blobs stay
// behind until `registry garbage-collect`; they are unreachable meanwhile.
func (h *Handler) handleDeleteRepository(w http.ResponseWriter, r *http.Request) {
	if !registrymaintenance.BeginMutation() {
		writeError(w, http.StatusServiceUnavailable, "registry maintenance in progress")
		return
	}
	defer registrymaintenance.EndMutation()
	repo, ok := repoParam(w, r)
	if !ok {
		return
	}
	if h.storageRoot == "" {
		writeError(w, http.StatusNotImplemented, "repository deletion requires filesystem storage")
		return
	}
	tags, err := h.registry.tags(repo)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	for _, tag := range tags {
		immutable, err := h.store.IsTagImmutable(r.Context(), repo, tag)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "tag policy unavailable")
			return
		}
		if immutable {
			writeError(w, http.StatusConflict, "repository contains immutable tag "+tag)
			return
		}
	}
	// repoNamePattern forbids path traversal (no empty or dot-only segments).
	dir := filepath.Join(h.storageRoot, "docker", "registry", "v2", "repositories", filepath.FromSlash(repo))
	if _, err := os.Stat(dir); err != nil {
		if os.IsNotExist(err) {
			writeError(w, http.StatusNotFound, "repository not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := os.RemoveAll(dir); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) handleDeleteManifest(w http.ResponseWriter, r *http.Request) {
	repo, ok := repoParam(w, r)
	if !ok {
		return
	}
	tag := r.URL.Query().Get("tag")
	if tag == "" {
		writeError(w, http.StatusBadRequest, "tag is required")
		return
	}
	if err := h.registry.deleteManifest(repo, tag); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
