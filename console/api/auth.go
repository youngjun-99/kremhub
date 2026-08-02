package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/distribution/distribution/v3/console/session"
	"github.com/distribution/distribution/v3/console/store"
)

func contextWithPrincipal(ctx context.Context, p *session.Principal) context.Context {
	return context.WithValue(ctx, principalKey, p)
}

type userView struct {
	ID                 string    `json:"id"`
	Username           string    `json:"username"`
	DisplayName        string    `json:"displayName"`
	MustChangePassword bool      `json:"mustChangePassword"`
	CreatedAt          time.Time `json:"createdAt"`
	PasswordChangedAt  time.Time `json:"passwordChangedAt"`
}

func toUserView(u *store.ConsoleUser) userView {
	return userView{
		ID:                 u.ID,
		Username:           u.Username,
		DisplayName:        u.DisplayName,
		MustChangePassword: u.MustChangePassword,
		CreatedAt:          u.CreatedAt,
		PasswordChangedAt:  u.PasswordChangedAt,
	}
}

func (h *Handler) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	p, token, err := h.sessions.Login(r.Context(), req.Username, req.Password,
		r.UserAgent(), clientIP(r))
	if err != nil {
		if errors.Is(err, session.ErrUnauthorized) {
			writeError(w, http.StatusUnauthorized, "invalid username or password")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	setSessionCookie(w, r, token)
	writeJSON(w, http.StatusOK, map[string]any{"user": toUserView(p.User)})
}

func (h *Handler) handleLogout(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	if err := h.sessions.Logout(r.Context(), p.Session.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	clearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) handleMe(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	writeJSON(w, http.StatusOK, map[string]any{"user": toUserView(p.User)})
}

// handleConfig exposes UI-relevant settings. registryHost is the externally
// reachable registry address for docker login snippets. When
// DOTGAN_REGISTRY_HOST is unset it is empty and the UI falls back to
// "<console hostname>:<registryPort>" — which is automatically correct as
// long as the registry's container port is published unchanged.
func (h *Handler) handleConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"registryHost": h.registryHost,
		"registryPort": h.registryPort,
	})
}
