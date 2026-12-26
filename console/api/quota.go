package api

import (
	"context"
	"fmt"
	"net/http"

	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/internal/registrymaintenance"
)

type quotaManager struct {
	store    *store.Store
	registry *registryClient
}

func newQuotaManager(s *store.Store, registry *registryClient) *quotaManager {
	return &quotaManager{store: s, registry: registry}
}

func (m *quotaManager) reconcileAll(ctx context.Context) error {
	quotas, err := m.store.ListRepositoryQuotas(ctx)
	if err != nil {
		return err
	}
	for _, quota := range quotas {
		blobs, err := m.registry.repositoryBlobs(quota.Repository)
		if err != nil {
			return fmt.Errorf("inventory %s: %w", quota.Repository, err)
		}
		if err := m.store.SetRepositoryQuota(ctx, quota.Repository, quota.LimitBytes, blobs); err != nil {
			return err
		}
	}
	return nil
}

func (h *Handler) handleListRepositoryQuotas(w http.ResponseWriter, r *http.Request) {
	quotas, err := h.store.ListRepositoryQuotas(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if quotas == nil {
		quotas = []*store.RepositoryQuota{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"quotas": quotas})
}

func (h *Handler) auditRepositoryQuota(r *http.Request, action, repository, detail string) {
	actor := "console"
	if principal := principalFrom(r); principal != nil && principal.User != nil {
		actor = principal.User.Username
	}
	h.store.AuditEvent(store.AuditLog{
		Source:           store.AuditSourceConsole,
		Actor:            actor,
		Action:           action,
		Detail:           detail,
		TargetRepository: repository,
		Outcome:          "success",
		IP:               clientIP(r),
	})
}

func (h *Handler) handleSetRepositoryQuota(w http.ResponseWriter, r *http.Request) {
	repository, ok := repoParam(w, r)
	if !ok {
		return
	}
	var req struct {
		LimitBytes int64 `json:"limitBytes"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.LimitBytes <= 0 {
		writeError(w, http.StatusBadRequest, "limitBytes must be greater than zero")
		return
	}
	if err := registrymaintenance.Pause(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "could not pause registry mutations")
		return
	}
	defer registrymaintenance.Resume()
	blobs, err := h.registry.repositoryBlobs(repository)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if err := h.store.SetRepositoryQuota(r.Context(), repository, req.LimitBytes, blobs); err != nil {
		writeStoreError(w, err)
		return
	}
	quota, err := h.store.GetRepositoryQuota(r.Context(), repository)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	h.auditRepositoryQuota(r, "repository_quota_set", repository, fmt.Sprintf("limitBytes=%d usedBytes=%d", quota.LimitBytes, quota.UsedBytes))
	writeJSON(w, http.StatusOK, map[string]any{"quota": quota})
}

func (h *Handler) handleDeleteRepositoryQuota(w http.ResponseWriter, r *http.Request) {
	repository, ok := repoParam(w, r)
	if !ok {
		return
	}
	if err := registrymaintenance.Pause(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "could not pause registry mutations")
		return
	}
	defer registrymaintenance.Resume()
	if err := h.store.DeleteRepositoryQuota(r.Context(), repository); err != nil {
		writeStoreError(w, err)
		return
	}
	h.auditRepositoryQuota(r, "repository_quota_delete", repository, "unlimited")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
