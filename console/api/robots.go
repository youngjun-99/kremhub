package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/distribution/distribution/v3/console/store"
	kremistryauth "github.com/distribution/distribution/v3/registry/auth/kremistry"
)

type robotView struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Username         string          `json:"username"`
	Description      string          `json:"description"`
	Enabled          bool            `json:"enabled"`
	PullScope        store.PushScope `json:"pullScope"`
	PullRepositories []string        `json:"pullRepositories"`
	PushScope        store.PushScope `json:"pushScope"`
	PushRepositories []string        `json:"pushRepositories"`
	ExpiresAt        *time.Time      `json:"expiresAt"`
	LastUsedAt       *time.Time      `json:"lastUsedAt"`
	CreatedAt        time.Time       `json:"createdAt"`
}

func toRobotView(c *store.RegistryCredential) robotView {
	return robotView{
		ID: c.ID, Name: c.Name, Username: c.Username, Description: c.Description,
		Enabled: !c.Disabled(), PullScope: c.PullScope, PullRepositories: c.PullRepositories,
		PushScope: c.PushScope, PushRepositories: c.PushRepositories,
		ExpiresAt: c.ExpiresAt, LastUsedAt: c.LastUsedAt, CreatedAt: c.CreatedAt,
	}
}

type robotScopeRequest struct {
	PullScope        *store.PushScope `json:"pullScope"`
	PullRepositories []string         `json:"pullRepositories"`
	PushScope        *store.PushScope `json:"pushScope"`
	PushRepositories []string         `json:"pushRepositories"`
}

func resolveRobotScope(scope *store.PushScope, repositories []string, fallback store.PushScope) (store.PushScope, []string, error) {
	value := fallback
	if scope != nil {
		value = *scope
	}
	return secretAccessRequest{PushScope: &value, PushRepositories: repositories}.resolve(fallback)
}

func (h *Handler) handleListRobots(w http.ResponseWriter, r *http.Request) {
	robots, err := h.store.ListRobots(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	views := make([]robotView, 0, len(robots))
	for _, robot := range robots {
		views = append(views, toRobotView(robot))
	}
	writeJSON(w, http.StatusOK, map[string]any{"robots": views})
}

func (h *Handler) handleCreateRobot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string     `json:"name"`
		Description string     `json:"description"`
		ExpiresAt   *time.Time `json:"expiresAt"`
		Enabled     *bool      `json:"enabled"`
		robotScopeRequest
	}
	if !readJSON(w, r, &req) {
		return
	}
	name := strings.ToLower(strings.TrimSpace(req.Name))
	if len(name) > 56 || !usernamePattern.MatchString(name) {
		writeError(w, http.StatusBadRequest, "robot name must be lowercase alphanumeric with ._- (2-56 chars)")
		return
	}
	if err := validateFutureExpiry(req.ExpiresAt); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := h.store.GetUserByUsername(r.Context(), "robot-"+name); err == nil {
		writeError(w, http.StatusConflict, "robot username conflicts with an operator")
		return
	}
	pullScope, pullRepositories, err := resolveRobotScope(req.PullScope, req.PullRepositories, store.PushScopeAll)
	if err != nil {
		writeError(w, http.StatusBadRequest, strings.ReplaceAll(err.Error(), "push", "pull"))
		return
	}
	pushScope, pushRepositories, err := resolveRobotScope(req.PushScope, req.PushRepositories, store.PushScopeNone)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	token, err := generateSecret()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "robot creation failed")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(token), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "robot creation failed")
		return
	}
	robot := &store.RegistryCredential{
		Name: name, Username: "robot-" + name, Description: strings.TrimSpace(req.Description),
		CredentialType: "robot", PasswordHash: string(hash), ExpiresAt: req.ExpiresAt,
		PullScope: pullScope, PullRepositories: pullRepositories,
		PushScope: pushScope, PushRepositories: pushRepositories,
	}
	if req.Enabled != nil && !*req.Enabled {
		now := time.Now().UTC()
		robot.DisabledAt = &now
	}
	if err := h.store.CreateCredential(r.Context(), robot); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeError(w, http.StatusConflict, "robot name already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "robot creation failed")
		return
	}
	h.recordAudit(r, "", "robot_create", "", "success", "robot="+robot.ID)
	writeJSON(w, http.StatusCreated, map[string]any{"robot": toRobotView(robot), "token": token})
}

func (h *Handler) robotByID(w http.ResponseWriter, r *http.Request) (*store.RegistryCredential, bool) {
	robot, err := h.store.GetCredential(r.Context(), r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return nil, false
	}
	if robot.CredentialType != "robot" {
		writeError(w, http.StatusNotFound, "not found")
		return nil, false
	}
	return robot, true
}

func (h *Handler) handleUpdateRobot(w http.ResponseWriter, r *http.Request) {
	robot, ok := h.robotByID(w, r)
	if !ok {
		return
	}
	var req struct {
		Description    *string    `json:"description"`
		ExpiresAt      *time.Time `json:"expiresAt"`
		ClearExpiresAt bool       `json:"clearExpiresAt"`
		Enabled        *bool      `json:"enabled"`
		robotScopeRequest
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.ExpiresAt != nil && req.ClearExpiresAt {
		writeError(w, http.StatusBadRequest, "expiresAt conflicts with clearExpiresAt")
		return
	}
	if err := validateFutureExpiry(req.ExpiresAt); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Description != nil {
		robot.Description = strings.TrimSpace(*req.Description)
	}
	if req.ExpiresAt != nil || req.ClearExpiresAt {
		robot.ExpiresAt = req.ExpiresAt
	}
	if req.Enabled != nil {
		if *req.Enabled {
			robot.DisabledAt = nil
		} else if robot.DisabledAt == nil {
			now := time.Now().UTC()
			robot.DisabledAt = &now
		}
	}
	if req.PullScope != nil {
		var err error
		robot.PullScope, robot.PullRepositories, err = resolveRobotScope(req.PullScope, req.PullRepositories, robot.PullScope)
		if err != nil {
			writeError(w, http.StatusBadRequest, strings.ReplaceAll(err.Error(), "push", "pull"))
			return
		}
	}
	if req.PushScope != nil {
		var err error
		robot.PushScope, robot.PushRepositories, err = resolveRobotScope(req.PushScope, req.PushRepositories, robot.PushScope)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if err := h.store.UpdateRobot(r.Context(), robot); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	kremistryauth.Invalidate(robot.Username)
	h.recordAudit(r, "", "robot_update", "", "success", fmt.Sprintf("robot=%s enabled=%t", robot.ID, !robot.Disabled()))
	updated, _ := h.store.GetCredential(r.Context(), robot.ID)
	writeJSON(w, http.StatusOK, map[string]any{"robot": toRobotView(updated)})
}

func (h *Handler) handleRotateRobot(w http.ResponseWriter, r *http.Request) {
	robot, ok := h.robotByID(w, r)
	if !ok {
		return
	}
	token, err := generateSecret()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "robot rotation failed")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(token), bcrypt.DefaultCost)
	if err != nil || h.store.RotateCredential(r.Context(), robot.ID, string(hash), false, nil) != nil {
		writeError(w, http.StatusInternalServerError, "robot rotation failed")
		return
	}
	kremistryauth.Invalidate(robot.Username)
	h.recordAudit(r, "", "robot_rotate", "", "success", "robot="+robot.ID)
	writeJSON(w, http.StatusOK, map[string]any{"robot": toRobotView(robot), "token": token})
}

func (h *Handler) handleDeleteRobot(w http.ResponseWriter, r *http.Request) {
	robot, ok := h.robotByID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteCredential(r.Context(), robot.ID); err != nil {
		writeStoreError(w, err)
		return
	}
	kremistryauth.Invalidate(robot.Username)
	h.recordAudit(r, "", "robot_revoke", "", "success", "robot="+robot.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
