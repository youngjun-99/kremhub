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
			h.store.Audit(store.AuditSourceConsole, req.Username, "login_failed", "", clientIP(r))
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
