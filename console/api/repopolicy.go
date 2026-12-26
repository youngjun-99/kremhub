package api

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"time"

	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/internal/registryevents"
	"github.com/sirupsen/logrus"
)

const (
	minRepoImages = 0 // 0 = unlimited
	maxRepoImages = 10000
)

type repoPolicyView struct {
	Repository string `json:"repository"`
	// MaxImages is the per-repo override; null when the repo follows the default.
	MaxImages  *int `json:"maxImages"`
	DefaultMax int  `json:"defaultMax"`
	Effective  int  `json:"effective"`
}

func (h *Handler) repoPolicyView(ctx context.Context, repo string) repoPolicyView {
	view := repoPolicyView{Repository: repo, DefaultMax: h.store.GlobalMaxImages(ctx)}
	view.Effective = view.DefaultMax
	if p, err := h.store.GetRepoPolicy(ctx, repo); err == nil {
		view.MaxImages = &p.MaxImages
		view.Effective = p.MaxImages
	}
	return view
}

func (h *Handler) handleGetRepoPolicy(w http.ResponseWriter, r *http.Request) {
	repo, ok := repoParam(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, h.repoPolicyView(r.Context(), repo))
}

// handleSetRepoPolicy sets or clears the per-repo image limit.
// maxImages: null → follow the global default; 0 → unlimited; N → keep N.
func (h *Handler) handleSetRepoPolicy(w http.ResponseWriter, r *http.Request) {
	repo, ok := repoParam(w, r)
	if !ok {
		return
	}
	var req struct {
		MaxImages *int `json:"maxImages"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.MaxImages == nil {
		if err := h.store.DeleteRepoPolicy(r.Context(), repo); err != nil {
			writeStoreError(w, err)
			return
		}
	} else {
		if *req.MaxImages < minRepoImages || *req.MaxImages > maxRepoImages {
			writeError(w, http.StatusBadRequest,
				fmt.Sprintf("maxImages must be between %d and %d", minRepoImages, maxRepoImages))
			return
		}
		if err := h.store.SetRepoPolicy(r.Context(), repo, *req.MaxImages); err != nil {
			writeStoreError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, h.repoPolicyView(r.Context(), repo))
}

// handleCleanupNow runs retention enforcement on demand.
func (h *Handler) handleCleanupNow(w http.ResponseWriter, r *http.Request) {
	deleted, err := h.EnforceRepoLimits(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"deleted": deleted})
}

// image is one stored image (digest) with the tags pointing at it.
type image struct {
	digest   string
	tags     []string
	since    time.Time // last push, else build time; zero when unknown
	pushed   bool      // since is a push the console saw
	isLatest bool
}

// images groups the tags of a repository by digest, oldest first: the order in
// which the image limit removes them, and the reverse of what the console
// shows. Images of unknown age sort last. Tags that do not resolve are skipped.
func (h *Handler) images(ctx context.Context, repo string, tags []string) ([]*image, error) {
	byDigest := map[string]*image{}
	for _, tag := range tags {
		digest, err := h.registry.resolveDigest(repo, tag)
		if err != nil {
			continue
		}
		img := byDigest[digest]
		if img == nil {
			img = &image{digest: digest}
			byDigest[digest] = img
		}
		img.tags = append(img.tags, tag)
		if tag == "latest" {
			img.isLatest = true
		}
	}

	// The push time the console saw decides what is recent. Images pushed
	// before it kept track fall back to their build time.
	states, err := h.store.ListRegistryTagStates(ctx, repo)
	if err != nil {
		return nil, err
	}
	for _, state := range states {
		if img := byDigest[state.Digest]; img != nil && state.PushedAt != nil && state.PushedAt.After(img.since) {
			img.since, img.pushed = *state.PushedAt, true
		}
	}
	images := make([]*image, 0, len(byDigest))
	for _, img := range byDigest {
		if img.since.IsZero() {
			if mi, err := h.registry.manifest(repo, img.digest); err == nil && mi.Created != nil {
				img.since = *mi.Created
			}
		}
		images = append(images, img)
	}
	sort.Slice(images, func(i, j int) bool {
		a, b := images[i], images[j]
		if a.since.IsZero() != b.since.IsZero() {
			return b.since.IsZero()
		}
		if !a.since.Equal(b.since) {
			return a.since.Before(b.since)
		}
		return a.digest < b.digest
	})
	return images, nil
}

var versionTag = regexp.MustCompile(`^v?\d+\.\d`)

// byName puts the tag people know an image by first: the most exact version
// (1.2.3 before 1.2), then other names, then "latest".
func byName(tags []string) []string {
	rank := func(tag string) int {
		switch {
		case versionTag.MatchString(tag):
			return 0
		case tag != "latest":
			return 1
		default:
			return 2
		}
	}
	sorted := slices.Clone(tags)
	slices.SortFunc(sorted, func(a, b string) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(len(b), len(a)), cmp.Compare(a, b))
	})
	return sorted
}

// imageView is one image as the console lists it.
type imageView struct {
	Digest string     `json:"digest"`
	Tags   []string   `json:"tags"` // the name to show comes first
	Since  *time.Time `json:"since,omitempty"`
	// Pushed is false when Since is the build time.
	Pushed bool `json:"pushed"`
}

// newestFirst turns the removal order into the reading order.
func newestFirst(images []*image) []imageView {
	views := make([]imageView, 0, len(images))
	for _, img := range images {
		view := imageView{Digest: img.digest, Tags: byName(img.tags), Pushed: img.pushed}
		if !img.since.IsZero() {
			view.Since = &img.since
		}
		views = append(views, view)
	}
	slices.Reverse(views)
	// what nobody knows the age of goes below the images with a date
	slices.SortStableFunc(views, func(a, b imageView) int {
		switch {
		case (a.Since == nil) == (b.Since == nil):
			return 0
		case a.Since == nil:
			return 1
		default:
			return -1
		}
	})
	return views
}

// EnforceRepoLimits deletes the oldest images from repositories that exceed
// their configured limit (per-repo override, else the global default; 0 means
// unlimited). Images are counted per digest; the digest `latest` points at is
// never deleted. Called by the maintenance loop and the cleanup-now endpoint.
func (h *Handler) EnforceRepoLimits(ctx context.Context) (int, error) {
	defaultMax := h.store.GlobalMaxImages(ctx)
	overrides, err := h.store.ListRepoPolicies(ctx)
	if err != nil {
		return 0, err
	}
	if defaultMax <= 0 && len(overrides) == 0 {
		return 0, nil // nothing configured
	}

	repos, err := h.registry.catalog()
	if err != nil {
		return 0, err
	}

	total := 0
	for _, repo := range repos {
		limit := defaultMax
		if v, ok := overrides[repo]; ok {
			limit = v
		}
		if limit <= 0 {
			continue
		}
		n, err := h.enforceRepo(repo, limit)
		if err != nil {
			logrus.Warnf("kremhub: retention for %s: %v", repo, err)
			continue
		}
		total += n
	}
	return total, nil
}

func (h *Handler) enforceRepo(repo string, limit int) (int, error) {
	tags, err := h.registry.tags(repo)
	if err != nil {
		return 0, err
	}
	if len(tags) <= limit {
		return 0, nil // cannot exceed the limit with fewer tags than images
	}

	images, err := h.images(context.Background(), repo, tags)
	if err != nil {
		return 0, err
	}
	if len(images) <= limit {
		return 0, nil
	}

	deleted := 0
	remaining := len(images)
	for _, img := range images {
		if remaining <= limit {
			break
		}
		if img.isLatest || img.since.IsZero() {
			continue // never delete what `latest` points at, nor guess an age
		}
		immutable := false
		for _, tag := range img.tags {
			protected, err := h.store.IsTagImmutable(context.Background(), repo, tag)
			if err != nil {
				return deleted, fmt.Errorf("check immutable tag %s:%s: %w", repo, tag, err)
			}
			if protected {
				immutable = true
				break
			}
		}
		if immutable {
			continue
		}
		if err := h.registry.deleteDigest(repo, img.digest); err != nil {
			logrus.Warnf("kremhub: retention delete %s@%s: %v", repo, img.digest, err)
			continue
		}
		deleted++
		_ = h.store.CreateAuditLog(context.Background(), &store.AuditLog{
			Source: store.AuditSourceConsole, Actor: "system:legacy-retention", Action: "retention_manifest_delete",
			Detail:           fmt.Sprintf("legacy image limit=%d digest=%s tags=%v", limit, img.digest, img.tags),
			TargetRepository: repo, Outcome: "success",
		})
		registryevents.Emit(registryevents.Event{Type: "retention", Repository: repo, Digest: img.digest, Detail: "deleted"})
		remaining--
		logrus.Infof("kremhub: retention removed %s@%s (tags %v, limit %d)", repo, img.digest, img.tags, limit)
	}
	return deleted, nil
}
