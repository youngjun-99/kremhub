package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/distribution/distribution/v3/console/store"
	kremistryauth "github.com/distribution/distribution/v3/registry/auth/kremistry"
)

// handleListTrustedIPs also reports the caller's own address as access
// decisions see it, or why it cannot be determined, so a missing
// KREMISTRY_TRUSTED_PROXIES shows up before a push fails.
func (h *Handler) handleListTrustedIPs(w http.ResponseWriter, r *http.Request) {
	entries, err := h.store.ListTrustedPushIPs(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	currentIP, currentIPError := "", ""
	if addr, err := kremistryauth.ClientIP(r); err != nil {
		currentIPError = err.Error()
	} else {
		currentIP = addr.String()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"trustedIps": entries, "currentIp": currentIP, "currentIpError": currentIPError,
	})
}

func (h *Handler) handleCreateTrustedIP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CIDR        string `json:"cidr"`
		Description string `json:"description"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if _, err := store.NormalizeTrustedCIDR(req.CIDR); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	entry := &store.TrustedPushIP{CIDR: req.CIDR, Description: strings.TrimSpace(req.Description)}
	if err := h.store.CreateTrustedPushIP(r.Context(), entry); err != nil {
		if errors.Is(err, store.ErrTrustedIPExists) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeStoreError(w, err)
		return
	}
	h.auditMutation(r, "trusted_ip_create", entry.CIDR)
	writeJSON(w, http.StatusCreated, map[string]any{"trustedIp": entry})
}

func (h *Handler) handleDeleteTrustedIP(w http.ResponseWriter, r *http.Request) {
	cidr, err := h.store.DeleteTrustedPushIP(r.Context(), r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	h.auditMutation(r, "trusted_ip_delete", cidr)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
