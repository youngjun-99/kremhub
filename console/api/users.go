package api

import (
	"net/http"

	"golang.org/x/crypto/bcrypt"

	"github.com/distribution/distribution/v3/console/store"
)

const minPasswordLen = 8

func (h *Handler) handleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.store.ListUsers(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	views := make([]userView, 0, len(users))
	for _, u := range users {
		views = append(views, toUserView(u))
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": views})
}

func (h *Handler) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
		Password    string `json:"password"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if !usernamePattern.MatchString(req.Username) {
		writeError(w, http.StatusBadRequest, "username must be lowercase alphanumeric with ._- (2-64 chars)")
		return
	}
	// Console passwords are operator-chosen (non-generated), unlike registry secrets.
	if len(req.Password) < minPasswordLen {
		writeError(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}
	if _, err := h.store.GetUserByUsername(r.Context(), req.Username); err == nil {
		writeError(w, http.StatusConflict, "username already exists")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	user := &store.ConsoleUser{
		Username:     req.Username,
		DisplayName:  req.DisplayName,
		PasswordHash: string(hash),
	}
	if err := h.store.CreateUser(r.Context(), user); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": toUserView(user)})
}

// handleUpdateMe lets the logged-in user change their own login id and
// display name — e.g. renaming a bootstrap admin/admin right after login.
func (h *Handler) handleUpdateMe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username    *string `json:"username"`
		DisplayName *string `json:"displayName"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	p := principalFrom(r)

	if req.Username != nil && *req.Username != p.User.Username {
		if !usernamePattern.MatchString(*req.Username) {
			writeError(w, http.StatusBadRequest, "username must be lowercase alphanumeric with ._- (2-64 chars)")
			return
		}
		if _, err := h.store.GetUserByUsername(r.Context(), *req.Username); err == nil {
			writeError(w, http.StatusConflict, "username already exists")
			return
		}
		if err := h.store.UpdateUserUsername(r.Context(), p.User.ID, *req.Username); err != nil {
			writeStoreError(w, err)
			return
		}
	}
	if req.DisplayName != nil {
		if err := h.store.UpdateUserDisplayName(r.Context(), p.User.ID, *req.DisplayName); err != nil {
			writeStoreError(w, err)
			return
		}
	}

	// Sessions stay valid (they reference the user id); just refresh the cache.
	h.sessions.InvalidateUser(p.User.ID)

	user, err := h.store.GetUser(r.Context(), p.User.ID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": toUserView(user)})
}

func (h *Handler) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DisplayName string `json:"displayName"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	id := r.PathValue("id")
	if err := h.store.UpdateUserDisplayName(r.Context(), id, req.DisplayName); err != nil {
		writeStoreError(w, err)
		return
	}
	user, err := h.store.GetUser(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": toUserView(user)})
}

func (h *Handler) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	if id == p.User.ID {
		writeError(w, http.StatusBadRequest, "cannot delete yourself")
		return
	}
	n, err := h.store.CountUsers(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if n <= 1 {
		writeError(w, http.StatusBadRequest, "cannot delete the last user")
		return
	}
	if err := h.store.DeleteUser(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	h.sessions.RevokeUserSessions(r.Context(), id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) handleChangeMyPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	p := principalFrom(r)
	if bcrypt.CompareHashAndPassword([]byte(p.User.PasswordHash), []byte(req.Current)) != nil {
		writeError(w, http.StatusForbidden, "current password is incorrect")
		return
	}
	if len(req.New) < minPasswordLen {
		writeError(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.New), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := h.store.UpdateUserPassword(r.Context(), p.User.ID, string(hash)); err != nil {
		writeStoreError(w, err)
		return
	}
	// Kill every other session for this user; the current one stays valid.
	if err := h.sessions.RevokeUserSessions(r.Context(), p.User.ID, p.Session.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Drop the current session's cached user snapshot too, so the next
	// request (e.g. /api/auth/me) sees must_change_password cleared.
	h.sessions.InvalidateUser(p.User.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
