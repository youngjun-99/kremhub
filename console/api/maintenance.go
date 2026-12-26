package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/internal/legacyenv"
	"github.com/distribution/distribution/v3/internal/registryevents"
	"github.com/distribution/distribution/v3/internal/registrymaintenance"
	"github.com/sirupsen/logrus"
)

const (
	gcConfirm                 = "DELETE_UNREFERENCED_BLOBS"
	defaultUploadSafetyWindow = time.Hour
)

type maintenanceJobs struct {
	store       *store.Store
	storageRoot string
	retention   *retentionEngine
	quotas      *quotaManager
	gcQueue     chan string
	gcMu        sync.Mutex
	gcActive    bool
}

func newMaintenanceJobs(s *store.Store, storageRoot string, retention *retentionEngine, quotas *quotaManager) *maintenanceJobs {
	j := &maintenanceJobs{store: s, storageRoot: storageRoot, retention: retention, quotas: quotas, gcQueue: make(chan string, 8)}
	_ = s.FailInterruptedGCRuns(context.Background())
	go j.gcWorker()
	go j.gcScheduler()
	go j.retentionScheduler()
	return j
}

func (j *maintenanceJobs) retentionScheduler() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		j.retention.runEnabled(ctx)
		cancel()
	}
}

func (j *maintenanceJobs) gcScheduler() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		enabled, _ := j.store.GetSetting(ctx, store.SettingGCEnabled)
		intervalRaw, _ := j.store.GetSetting(ctx, store.SettingGCIntervalMinutes)
		dryRaw, _ := j.store.GetSetting(ctx, store.SettingGCDryRun)
		interval, _ := strconv.Atoi(intervalRaw)
		if enabled != "true" || interval < 15 {
			cancel()
			continue
		}
		if dryRaw == "false" {
			// Wait for a quiet hour instead of recording a failed run.
			if unsafe, err := recentUploads(j.storageRoot, defaultUploadSafetyWindow); err == nil && unsafe {
				cancel()
				continue
			}
		}
		runs, _, err := j.store.ListGCRuns(ctx, 1, "")
		if err == nil && (len(runs) == 0 || time.Since(runs[0].CreatedAt) >= time.Duration(interval)*time.Minute) {
			run := &store.GCRun{DryRun: dryRaw != "false"}
			if j.store.CreateGCRun(ctx, run) == nil && !j.enqueueGC(run.ID) {
				at := time.Now().UTC()
				_ = j.store.UpdateGCRun(ctx, run.ID, "rejected", "another GC run is active", nil, &at)
			}
		}
		cancel()
	}
}

func (j *maintenanceJobs) enqueueGC(id string) bool {
	j.gcMu.Lock()
	defer j.gcMu.Unlock()
	if j.gcActive || len(j.gcQueue) > 0 {
		return false
	}
	j.gcActive = true
	j.gcQueue <- id
	return true
}

func (j *maintenanceJobs) gcWorker() {
	for id := range j.gcQueue {
		j.runGC(id)
		j.gcMu.Lock()
		j.gcActive = false
		j.gcMu.Unlock()
	}
}

func (j *maintenanceJobs) runGC(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	runs, _, err := j.store.ListGCRuns(ctx, 100, "")
	if err != nil {
		return
	}
	var run *store.GCRun
	for _, candidate := range runs {
		if candidate.ID == id {
			run = candidate
			break
		}
	}
	if run == nil {
		return
	}
	started := time.Now().UTC()
	_ = j.store.UpdateGCRun(ctx, id, "running", "", &started, nil)
	finish := func(status, detail string) {
		at := time.Now().UTC()
		_ = j.store.UpdateGCRun(context.Background(), id, status, detail, &started, &at)
		registryevents.Emit(registryevents.Event{Type: "gc", Detail: status})
	}
	configPath := legacyenv.Getenv("KREMHUB_GC_CONFIG")
	if configPath == "" {
		finish("failed", "KREMHUB_GC_CONFIG is not configured")
		return
	}
	if !run.DryRun {
		if err := registrymaintenance.Pause(ctx); err != nil {
			finish("failed", "could not pause registry mutations")
			return
		}
		defer registrymaintenance.Resume()
		unsafe, err := recentUploads(j.storageRoot, defaultUploadSafetyWindow)
		if err != nil {
			finish("failed", err.Error())
			return
		}
		if unsafe {
			finish("failed", "recent or active upload detected inside the safety window")
			return
		}
		// The collector is another process: whatever it removed, even in a run
		// that failed halfway, must leave this process's cache too.
		defer registrymaintenance.BlobsRemoved()
	}
	binary, err := os.Executable()
	if err != nil {
		finish("failed", err.Error())
		return
	}
	args := []string{"garbage-collect"}
	if run.DryRun {
		args = append(args, "--dry-run")
	}
	if j.collectsUntagged(ctx) {
		args = append(args, "--delete-untagged")
	}
	args = append(args, "--", configPath)
	cmd := exec.CommandContext(ctx, binary, args...)
	var output, logs cappedBuffer
	cmd.Stdout = &output
	cmd.Stderr = &logs
	if err := cmd.Run(); err != nil {
		tail := logs.Bytes()
		logrus.Errorf("kremhub: garbage collection: %v: %s", err, tail[max(0, len(tail)-2048):])
		finish("failed", "garbage collection command failed: "+err.Error())
		return
	}
	detail := strings.TrimSpace(output.String())
	if detail == "" {
		detail = "garbage collection completed"
	}
	// Destructive GC still owns the mutation pause here. Rebuild quota
	// baselines before writes resume, rather than racing an asynchronous event
	// listener against the first post-GC push.
	if !run.DryRun && j.quotas != nil {
		if err := j.quotas.reconcileAll(ctx); err != nil {
			logrus.Warnf("kremhub: reconcile repository quotas after GC: %v", err)
			detail += "\nwarning: repository quota reconciliation failed; accounting remains conservative until the next successful reconciliation"
		}
	}
	finish("succeeded", detail)
}

// collectsUntagged reports whether a run also removes manifests that no tag
// reaches, directly or through an image index. Without that, the platform
// images of a deleted tag stay on disk forever. An enabled retention rule with
// a waiting period for untagged manifests takes over that decision.
func (j *maintenanceJobs) collectsUntagged(ctx context.Context) bool {
	rules, err := j.store.ListTagRetentionRules(ctx, true)
	if err != nil {
		return false
	}
	for _, rule := range rules {
		if rule.UntaggedDays > 0 {
			return false
		}
	}
	return true
}

type cappedBuffer struct{ bytes.Buffer }

func (b *cappedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if b.Len() < 1<<20 {
		room := (1 << 20) - b.Len()
		if len(p) > room {
			p = p[:room]
		}
		_, _ = b.Buffer.Write(p)
	}
	return n, nil
}

// recentUploads reports whether an upload is running or a push ended inside the
// window: finishing an upload touches the repository's _uploads directory.
func recentUploads(root string, window time.Duration) (bool, error) {
	if root == "" {
		return false, errors.New("destructive GC requires filesystem storage")
	}
	cutoff := time.Now().Add(-window)
	base := filepath.Join(root, "docker", "registry", "v2", "repositories")
	err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !strings.Contains(filepath.ToSlash(path)+"/", "/_uploads/") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.ModTime().After(cutoff) {
			return errRecentUpload
		}
		return nil
	})
	if errors.Is(err, errRecentUpload) {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

var errRecentUpload = errors.New("recent upload")

func (h *Handler) handleCreateGCRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DryRun  bool   `json:"dryRun"`
		Confirm string `json:"confirm"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if !req.DryRun && req.Confirm != gcConfirm {
		writeError(w, http.StatusBadRequest, "destructive GC requires confirm value "+gcConfirm)
		return
	}
	run := &store.GCRun{DryRun: req.DryRun}
	if err := h.store.CreateGCRun(r.Context(), run); err != nil {
		writeStoreError(w, err)
		return
	}
	if !h.jobs.enqueueGC(run.ID) {
		at := time.Now().UTC()
		_ = h.store.UpdateGCRun(r.Context(), run.ID, "rejected", "another GC run is active", nil, &at)
		writeError(w, http.StatusConflict, "another GC run is active")
		return
	}
	h.auditMutation(r, "gc_trigger", fmt.Sprintf("run=%s dryRun=%t", run.ID, run.DryRun))
	writeJSON(w, http.StatusAccepted, map[string]any{"run": run})
}

func (h *Handler) handleListGCRuns(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	runs, next, err := h.store.ListGCRuns(r.Context(), limit, r.URL.Query().Get("cursor"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if runs == nil {
		runs = []*store.GCRun{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs, "nextCursor": next})
}

func (h *Handler) handleGetGCSettings(w http.ResponseWriter, r *http.Request) {
	enabled, _ := h.store.GetSetting(r.Context(), store.SettingGCEnabled)
	dry, _ := h.store.GetSetting(r.Context(), store.SettingGCDryRun)
	interval := 1440
	if raw, err := h.store.GetSetting(r.Context(), store.SettingGCIntervalMinutes); err == nil {
		if n, e := strconv.Atoi(raw); e == nil {
			interval = n
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"enabled": enabled == "true", "dryRun": dry != "false", "intervalMinutes": interval, "uploadSafetyWindowMinutes": int(defaultUploadSafetyWindow / time.Minute)})
}
func (h *Handler) handlePutGCSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled         bool   `json:"enabled"`
		DryRun          bool   `json:"dryRun"`
		IntervalMinutes int    `json:"intervalMinutes"`
		Confirm         string `json:"confirm"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.IntervalMinutes < 15 || req.IntervalMinutes > 525600 {
		writeError(w, http.StatusBadRequest, "intervalMinutes must be between 15 and 525600")
		return
	}
	if req.Enabled && !req.DryRun && req.Confirm != gcConfirm {
		writeError(w, http.StatusBadRequest, "destructive schedule requires confirm value "+gcConfirm)
		return
	}
	for key, value := range map[string]string{store.SettingGCEnabled: strconv.FormatBool(req.Enabled), store.SettingGCDryRun: strconv.FormatBool(req.DryRun), store.SettingGCIntervalMinutes: strconv.Itoa(req.IntervalMinutes)} {
		if err := h.store.SetSetting(r.Context(), key, value); err != nil {
			writeStoreError(w, err)
			return
		}
	}
	h.auditMutation(r, "gc_settings_update", fmt.Sprintf("enabled=%t dryRun=%t interval=%d", req.Enabled, req.DryRun, req.IntervalMinutes))
	h.handleGetGCSettings(w, r)
}

func (h *Handler) handleStorageUsage(w http.ResponseWriter, r *http.Request) {
	if h.storageRoot == "" {
		writeError(w, http.StatusNotImplemented, "physical usage requires filesystem storage")
		return
	}
	var physical int64
	registryStorage := filepath.Join(h.storageRoot, "docker", "registry")
	err := filepath.WalkDir(registryStorage, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			info, e := d.Info()
			if e != nil {
				return e
			}
			physical += info.Size()
		}
		return nil
	})
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	repos, err := h.registry.catalog()
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	usage := newLogicalUsage()
	for _, repo := range repos {
		tags, e := h.registry.tags(repo)
		if e != nil {
			continue
		}
		seen := map[string]bool{}
		for _, tag := range tags {
			info, e := h.registry.manifest(repo, tag)
			if e != nil || seen[info.Digest] {
				continue
			}
			seen[info.Digest] = true
			usage.add(repo, info)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"physicalStoredBytes": physical, "logicalReferencedBytes": usage.total, "repositoryLogicalBytes": usage.repositories, "note": "logical totals deduplicate content digests globally; repository totals deduplicate within each repository and may overlap each other"})
}

type logicalUsage struct {
	total        int64
	repositories map[string]int64
	global       map[string]bool
	byRepository map[string]map[string]bool
}

func newLogicalUsage() *logicalUsage {
	return &logicalUsage{repositories: map[string]int64{}, global: map[string]bool{}, byRepository: map[string]map[string]bool{}}
}
func (u *logicalUsage) add(repository string, info *manifestInfo) {
	blobs := info.Blobs
	if len(blobs) == 0 {
		blobs = map[string]int64{info.Digest: info.TotalSize}
	}
	repoBlobs := u.byRepository[repository]
	if repoBlobs == nil {
		repoBlobs = map[string]bool{}
		u.byRepository[repository] = repoBlobs
	}
	for digest, size := range blobs {
		if digest == "" {
			digest = info.Digest
		}
		if !repoBlobs[digest] {
			repoBlobs[digest] = true
			u.repositories[repository] += size
		}
		if !u.global[digest] {
			u.global[digest] = true
			u.total += size
		}
	}
}
