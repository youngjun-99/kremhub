package api

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"regexp"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/distribution/distribution/v3/console/store"
	dotganauth "github.com/distribution/distribution/v3/registry/auth/dotgan"
)

// usernamePattern matches what `docker login` and GitHub Actions secrets can
// carry without quoting surprises.
var usernamePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9._-]{0,62}[a-z0-9])?$`)

type secretView struct {
	ID          string     `json:"id"`
	Username    string     `json:"username"`
	Description string     `json:"description"`
	CanPull     bool       `json:"canPull"`
	CanPush     bool       `json:"canPush"`
	Disabled    bool       `json:"disabled"`
	LastUsedAt  *time.Time `json:"lastUsedAt"`
	CreatedAt   time.Time  `json:"createdAt"`
}

func toSecretView(c *store.RegistryCredential) secretView {
	return secretView{
		ID:          c.ID,
		Username:    c.Username,
		Description: c.Description,
		CanPull:     c.CanPull,
		CanPush:     c.CanPush,
		Disabled:    c.Disabled(),
		LastUsedAt:  c.LastUsedAt,
		CreatedAt:   c.CreatedAt,
	}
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
		Username    string `json:"username"`
		Description string `json:"description"`
		CanPull     bool   `json:"canPull"`
		CanPush     bool   `json:"canPush"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if !usernamePattern.MatchString(req.Username) {
		writeError(w, http.StatusBadRequest, "username must be lowercase alphanumeric with ._- (2-64 chars)")
		return
	}
	if _, err := h.store.GetCredentialByUsername(r.Context(), req.Username); err == nil {
		writeError(w, http.StatusConflict, "username already exists")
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
		Username:     req.Username,
		Description:  req.Description,
		PasswordHash: string(hash),
		CanPull:      true, // pull is always granted; push is the optional permission
		CanPush:      req.CanPush,
	}
	if err := h.store.CreateCredential(r.Context(), cred); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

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
	if err := h.store.UpdateCredentialPassword(r.Context(), cred.ID, string(hash)); err != nil {
		writeStoreError(w, err)
		return
	}
	// Old secret must stop working immediately, not after the cache TTL.
	dotganauth.Invalidate(cred.Username)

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
	dotganauth.Invalidate(cred.Username)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleUpdateSecret edits a credential's permissions. Pull is always
// granted; only the push grant is toggled.
func (h *Handler) handleUpdateSecret(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CanPush bool `json:"canPush"`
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
	if err := h.store.UpdateCredentialAccess(r.Context(), cred.ID, req.CanPush); err != nil {
		writeStoreError(w, err)
		return
	}
	// Permissions are cached in the auth verify cache — flush so the change
	// applies to the next docker request, not after the TTL.
	dotganauth.Invalidate(cred.Username)

	updated, err := h.store.GetCredential(r.Context(), cred.ID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"secret": toSecretView(updated)})
}
