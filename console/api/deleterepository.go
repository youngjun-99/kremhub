package api

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/internal/registryevents"
	"github.com/distribution/distribution/v3/internal/registrymaintenance"
	"github.com/sirupsen/logrus"
)

// deletePauseTimeout is how long a repository delete waits for running pushes
// or a garbage collection before it gives up.
const deletePauseTimeout = 15 * time.Second

// handleDeleteRepository removes a whole repository. One that still has images
// is only removed with withImages=true, so a push that arrived after the
// console showed the repository as empty is not lost without a warning. Layer
// data stays on disk, unreachable, until the next garbage collection.
func (h *Handler) handleDeleteRepository(w http.ResponseWriter, r *http.Request) {
	repo, ok := repoParam(w, r)
	if !ok {
		return
	}
	if h.storageRoot == "" {
		writeError(w, http.StatusNotImplemented, "repository deletion requires filesystem storage")
		return
	}
	// No push may land between the checks below and the removal.
	pauseCtx, cancel := context.WithTimeout(r.Context(), deletePauseTimeout)
	defer cancel()
	if err := registrymaintenance.Pause(pauseCtx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "the registry is busy with a push or garbage collection, try again later")
		return
	}
	defer registrymaintenance.Resume()

	tags, err := h.registry.tags(repo)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if len(tags) > 0 && r.URL.Query().Get("withImages") != "true" {
		writeError(w, http.StatusConflict, fmt.Sprintf("repository has images (%d tags), confirm that they are deleted too", len(tags)))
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

	found, err := removeRepositoryFiles(filepath.Join(h.storageRoot, "docker", "registry", "v2", "repositories"), repo)
	if found {
		// Even after a partial removal the cache must not vouch for links that
		// are gone: the next push would skip those layers.
		registrymaintenance.BlobsRemoved()
	}
	event := store.AuditLog{
		Source: store.AuditSourceConsole, Actor: "console", Action: "repository_delete",
		Detail: fmt.Sprintf("tags=%d", len(tags)), TargetRepository: repo, Outcome: "success", IP: clientIP(r),
	}
	if p := principalFrom(r); p != nil && p.User != nil {
		event.Actor = p.User.Username
	}
	if err != nil {
		event.Outcome = "failure"
		h.store.AuditEvent(event)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "repository not found")
		return
	}
	h.store.AuditEvent(event)
	// The files are gone whatever happens to the bookkeeping or the client.
	if err := h.store.ForgetRepository(context.WithoutCancel(r.Context()), repo); err != nil {
		logrus.Warnf("kremhub: forget deleted repository %s: %v", repo, err)
	}
	registryevents.Emit(registryevents.Event{Type: "delete", Repository: repo, Detail: "repository"})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// removeRepositoryFiles deletes what belongs to repo below root and reports
// whether there was anything. The directory of "team" also holds the repository
// "team/app": only the entries starting with "_" are the repository's own,
// because no repository name can start with one.
func removeRepositoryFiles(root, repo string) (bool, error) {
	// repositoryname forbids path traversal (no empty or dot-only segments).
	dir := filepath.Join(root, filepath.FromSlash(repo))
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var own []fs.DirEntry
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "_") {
			own = append(own, entry)
		}
	}
	// _manifests is what makes it a repository. It goes last, so that after a
	// failure the repository is still listed and can be deleted again.
	for _, manifests := range []bool{false, true} {
		for _, entry := range own {
			if (entry.Name() == "_manifests") != manifests {
				continue
			}
			if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
				return true, err
			}
		}
	}
	// Drop the directories this leaves empty; Remove refuses the others.
	for ; dir != root; dir = filepath.Dir(dir) {
		if os.Remove(dir) != nil {
			break
		}
	}
	return len(own) > 0, nil
}
