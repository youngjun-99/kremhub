package api

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/internal/repositoryname"
	kremistryauth "github.com/distribution/distribution/v3/registry/auth/kremistry"
)

// usernamePattern matches what `docker login` and GitHub Actions secrets can
// carry without quoting surprises.
var usernamePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9._-]{0,62}[a-z0-9])?$`)

type secretView struct {
	ID               string          `json:"id"`
	Username         string          `json:"username"`
	Description      string          `json:"description"`
	CanPull          bool            `json:"canPull"`
	CanPush          bool            `json:"canPush"`
	PushScope        store.PushScope `json:"pushScope"`
	PushRepositories []string        `json:"pushRepositories"`
	Disabled         bool            `json:"disabled"`
	ExpiresAt        *time.Time      `json:"expiresAt"`
	LastUsedAt       *time.Time      `json:"lastUsedAt"`
	CreatedAt        time.Time       `json:"createdAt"`
}

func toSecretView(c *store.RegistryCredential) secretView {
	return secretView{
		ID:               c.ID,
		Username:         c.Username,
		Description:      c.Description,
		CanPull:          c.CanPull,
		CanPush:          c.CanPush,
		PushScope:        c.PushScope,
		PushRepositories: c.PushRepositories,
		Disabled:         c.Disabled(),
		ExpiresAt:        c.ExpiresAt,
		LastUsedAt:       c.LastUsedAt,
		CreatedAt:        c.CreatedAt,
	}
}

type secretAccessRequest struct {
	// CanPush is accepted for backward compatibility. New clients should send
	// pushScope and pushRepositories instead.
	CanPush          *bool            `json:"canPush"`
	PushScope        *store.PushScope `json:"pushScope"`
	PushRepositories []string         `json:"pushRepositories"`
}

func validateFutureExpiry(expiresAt *time.Time) error {
	if expiresAt != nil && !expiresAt.After(time.Now().UTC()) {
		return fmt.Errorf("expiresAt must be in the future")
	}
	return nil
}

func (r secretAccessRequest) resolve(defaultScope store.PushScope) (store.PushScope, []string, error) {
	scope := defaultScope
	if r.PushScope != nil {
		scope = *r.PushScope
	} else if r.CanPush != nil {
		if *r.CanPush {
			scope = store.PushScopeAll
		} else {
			scope = store.PushScopeNone
		}
	}
	if !scope.Valid() {
		return "", nil, fmt.Errorf("pushScope must be one of none, all, selected")
	}
	if r.CanPush != nil && r.PushScope != nil && *r.CanPush != (scope != store.PushScopeNone) {
		return "", nil, fmt.Errorf("canPush conflicts with pushScope")
	}
	repositories, err := repositoryname.NormalizeList(r.PushRepositories)
	if err != nil {
		return "", nil, err
	}
	if scope == store.PushScopeSelected && len(repositories) == 0 {
		return "", nil, fmt.Errorf("pushRepositories is required when pushScope is selected")
	}
	if scope != store.PushScopeSelected && len(repositories) != 0 {
		return "", nil, fmt.Errorf("pushRepositories is only allowed when pushScope is selected")
	}
	return scope, repositories, nil
}

// generateSecret returns 32 random bytes as base64url — safe to paste into
// GitHub Actions secrets, docker login -p, and YAML without quoting.
func generateSecret() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

func (h *Handler) handleListSecrets(w http.ResponseWriter, r *http.Request) {
	creds, err := h.store.ListCredentials(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	views := make([]secretView, 0, len(creds))
	for _, c := range creds {
		views = append(views, toSecretView(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"secrets": views})
}

func (h *Handler) handleCreateSecret(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username    string     `json:"username"`
		Description string     `json:"description"`
		CanPull     bool       `json:"canPull"` // accepted but pull is always granted
		ExpiresAt   *time.Time `json:"expiresAt"`
		secretAccessRequest
	}
	if !readJSON(w, r, &req) {
		return
	}
	if !usernamePattern.MatchString(req.Username) {
		writeError(w, http.StatusBadRequest, "username must be lowercase alphanumeric with ._- (2-64 chars)")
		return
	}
	if err := validateFutureExpiry(req.ExpiresAt); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := h.store.GetCredentialByUsername(r.Context(), req.Username); err == nil {
		writeError(w, http.StatusConflict, "username already exists")
		return
	}
	if _, err := h.store.GetUserByUsername(r.Context(), req.Username); err == nil {
		writeError(w, http.StatusConflict, "username already exists")
		return
	}
	pushScope, pushRepositories, err := req.secretAccessRequest.resolve(store.PushScopeNone)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	secret, err := generateSecret()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	cred := &store.RegistryCredential{
		Username:         req.Username,
		Description:      req.Description,
		PasswordHash:     string(hash),
		CanPull:          true, // pull is always granted; push is the optional permission
		CanPush:          pushScope != store.PushScopeNone,
		PushScope:        pushScope,
		PushRepositories: pushRepositories,
		ExpiresAt:        req.ExpiresAt,
	}
	if err := h.store.CreateCredential(r.Context(), cred); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.auditMutation(r, "secret_create", cred.ID)

	// The plaintext secret is returned exactly once and never stored.
	writeJSON(w, http.StatusCreated, map[string]any{
		"secret":    toSecretView(cred),
		"plaintext": secret,
		"loginHint": "docker login <registry-host> -u " + cred.Username + " -p <plaintext>",
	})
}

func (h *Handler) handleRotateSecret(w http.ResponseWriter, r *http.Request) {
	cred, err := h.store.GetCredential(r.Context(), r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if cred.IsSystem {
		writeError(w, http.StatusForbidden, "system credential")
		return
	}
	var req struct {
		ExpiresAt *time.Time `json:"expiresAt"`
	}
	if r.ContentLength > 0 && !readJSON(w, r, &req) {
		return
	}
	if err := validateFutureExpiry(req.ExpiresAt); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	secret, err := generateSecret()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := h.store.RotateCredential(r.Context(), cred.ID, string(hash), req.ExpiresAt != nil, req.ExpiresAt); err != nil {
		writeStoreError(w, err)
		return
	}
	if req.ExpiresAt != nil {
		cred.ExpiresAt = req.ExpiresAt
	}
	// Old secret must stop working immediately, not after the cache TTL.
	kremistryauth.Invalidate(cred.Username)
	h.auditMutation(r, "secret_rotate", cred.ID)

	writeJSON(w, http.StatusOK, map[string]any{
		"secret":    toSecretView(cred),
		"plaintext": secret,
	})
}

func (h *Handler) handleDeleteSecret(w http.ResponseWriter, r *http.Request) {
	cred, err := h.store.GetCredential(r.Context(), r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if cred.IsSystem {
		writeError(w, http.StatusForbidden, "system credential")
		return
	}
	if err := h.store.DeleteCredential(r.Context(), cred.ID); err != nil {
		writeStoreError(w, err)
		return
	}
	kremistryauth.Invalidate(cred.Username)
	h.auditMutation(r, "secret_delete", cred.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleUpdateSecret atomically replaces a credential's push scope. Pull is
// always granted.
func (h *Handler) handleUpdateSecret(w http.ResponseWriter, r *http.Request) {
	var req struct {
		secretAccessRequest
		ExpiresAt      *time.Time `json:"expiresAt"`
		ClearExpiresAt bool       `json:"clearExpiresAt"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	cred, err := h.store.GetCredential(r.Context(), r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if cred.IsSystem {
		writeError(w, http.StatusForbidden, "system credential")
		return
	}
	if req.PushScope == nil && req.CanPush == nil && req.ExpiresAt == nil && !req.ClearExpiresAt {
		writeError(w, http.StatusBadRequest, "pushScope or expiry change is required")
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
	pushScope, pushRepositories, err := req.secretAccessRequest.resolve(cred.PushScope)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var scopeUpdate *store.PushScope
	if req.PushScope != nil || req.CanPush != nil {
		scopeUpdate = &pushScope
	}
	if err := h.store.UpdateCredentialLifecycle(r.Context(), cred.ID, scopeUpdate, pushRepositories, req.ExpiresAt != nil || req.ClearExpiresAt, req.ExpiresAt); err != nil {
		writeStoreError(w, err)
		return
	}
	// Permissions are cached in the auth verify cache — flush so the change
	// applies to the next docker request, not after the TTL.
	kremistryauth.Invalidate(cred.Username)
	h.auditMutation(r, "secret_update", cred.ID)

	updated, err := h.store.GetCredential(r.Context(), cred.ID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"secret": toSecretView(updated)})
}
