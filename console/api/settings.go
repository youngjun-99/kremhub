package api

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/distribution/distribution/v3/console/session"
	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/version"
)

const (
	minRetentionDays = 1
	maxRetentionDays = 3650
)

type settingsView struct {
	Version            string `json:"version"`
	SessionIdleMinutes int    `json:"sessionIdleMinutes"`
	MinIdleMinutes     int    `json:"minIdleMinutes"`
	MaxIdleMinutes     int    `json:"maxIdleMinutes"`
	LogRetentionDays   int    `json:"logRetentionDays"`
	MinRetentionDays   int    `json:"minRetentionDays"`
	MaxRetentionDays   int    `json:"maxRetentionDays"`
	RepoMaxImages      int    `json:"repoMaxImages"`
	MaxRepoImages      int    `json:"maxRepoImages"`
}

func (h *Handler) currentSettings(r *http.Request) settingsView {
	return settingsView{
		Version:            version.Version(),
		SessionIdleMinutes: int(h.sessions.IdleTTL().Minutes()),
		MinIdleMinutes:     session.MinIdleMinutes,
		MaxIdleMinutes:     session.MaxIdleMinutes,
		LogRetentionDays:   h.store.LogRetentionDays(r.Context()),
		MinRetentionDays:   minRetentionDays,
		MaxRetentionDays:   maxRetentionDays,
		RepoMaxImages:      h.store.GlobalMaxImages(r.Context()),
		MaxRepoImages:      maxRepoImages,
	}
}

func (h *Handler) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.currentSettings(r))
}

func (h *Handler) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionIdleMinutes *int `json:"sessionIdleMinutes"`
		LogRetentionDays   *int `json:"logRetentionDays"`
		RepoMaxImages      *int `json:"repoMaxImages"`
	}
	if !readJSON(w, r, &req) {
		return
	}

	if req.SessionIdleMinutes != nil {
		if err := h.sessions.SetIdleTTL(r.Context(), *req.SessionIdleMinutes); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if req.LogRetentionDays != nil {
		days := *req.LogRetentionDays
		if days < minRetentionDays || days > maxRetentionDays {
			writeError(w, http.StatusBadRequest,
				fmt.Sprintf("log retention must be between %d and %d days", minRetentionDays, maxRetentionDays))
			return
		}
		if err := h.store.SetSetting(r.Context(), store.SettingLogRetentionDays, strconv.Itoa(days)); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if req.RepoMaxImages != nil {
		n := *req.RepoMaxImages
		if n < minRepoImages || n > maxRepoImages {
			writeError(w, http.StatusBadRequest,
				fmt.Sprintf("repo max images must be between %d and %d (0 = unlimited)", minRepoImages, maxRepoImages))
			return
		}
		if err := h.store.SetSetting(r.Context(), store.SettingRepoMaxImages, strconv.Itoa(n)); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, h.currentSettings(r))
}
