package api

import (
	"net/http"

	"github.com/distribution/distribution/v3/console/store"
)

func (h *Handler) handleListTagRules(w http.ResponseWriter, r *http.Request) {
	rules, err := h.store.ListTagImmutabilityRules(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if rules == nil {
		rules = []*store.TagImmutabilityRule{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules})
}

func (h *Handler) handleCreateTagRule(w http.ResponseWriter, r *http.Request) {
	var rule store.TagImmutabilityRule
	if !readJSON(w, r, &rule) {
		return
	}
	rule.ID = ""
	if err := h.store.CreateTagImmutabilityRule(r.Context(), &rule); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.auditMutation(r, "tag_immutability_create", rule.RepositoryGlob+":"+rule.TagGlob)
	writeJSON(w, http.StatusCreated, map[string]any{"rule": rule})
}

func (h *Handler) handleUpdateTagRule(w http.ResponseWriter, r *http.Request) {
	var rule store.TagImmutabilityRule
	if !readJSON(w, r, &rule) {
		return
	}
	rule.ID = r.PathValue("id")
	if err := h.store.UpdateTagImmutabilityRule(r.Context(), &rule); err != nil {
		writeStoreError(w, err)
		return
	}
	h.auditMutation(r, "tag_immutability_update", rule.RepositoryGlob+":"+rule.TagGlob)
	writeJSON(w, http.StatusOK, map[string]any{"rule": rule})
}

func (h *Handler) handleDeleteTagRule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.store.DeleteTagImmutabilityRule(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	h.auditMutation(r, "tag_immutability_delete", id)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) auditMutation(r *http.Request, action, detail string) {
	actor := "console"
	if p := principalFrom(r); p != nil && p.User != nil {
		actor = p.User.Username
	}
	h.store.Audit(store.AuditSourceConsole, actor, action, detail, clientIP(r))
}
