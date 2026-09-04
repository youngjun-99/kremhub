// Package api implements the dotgan console REST API mounted next to the
// registry's /v2/ endpoints.
package api

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/distribution/distribution/v3/console/session"
	"github.com/distribution/distribution/v3/console/store"
	dotganauth "github.com/distribution/distribution/v3/registry/auth/dotgan"
)

// CookieName carries the console session JWT.
const CookieName = "dotgan_console"

// Handler bundles the console API dependencies.
type Handler struct {
	store       *store.Store
	sessions    *session.Manager
	registry    *registryClient
	storageRoot string // filesystem storage root ("" for other drivers)
	mux         *http.ServeMux
	jobs        *maintenanceJobs
	webhooks    *webhookManager
	scans       *scanManager
}

// New builds the console API. registryAddr is the registry's own HTTP address
// (config.http.addr) used for loopback /v2/ calls; registryTLS indicates the
// registry itself terminates TLS. storageRoot enables repository-wide deletes.
func New(s *store.Store, sm *session.Manager, registryAddr string, registryTLS bool, storageRoot string) *Handler {
	h := &Handler{
		store:       s,
		sessions:    sm,
		registry:    newRegistryClient(registryAddr, registryTLS),
		storageRoot: storageRoot,
	}
	h.jobs = newMaintenanceJobs(s, storageRoot)
	h.webhooks = newWebhookManager(s)
	systemUsername, systemPassword := dotganauth.SystemCredential()
	h.scans = newScanManager(s, trivyRunner{
		path: os.Getenv("DOTGAN_TRIVY_PATH"), registry: os.Getenv("DOTGAN_SCAN_REGISTRY"),
		username: systemUsername, password: systemPassword,
		insecure: strings.EqualFold(os.Getenv("DOTGAN_TRIVY_INSECURE"), "true"),
	})

	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/auth/login", h.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", h.auth(h.handleLogout))
	mux.HandleFunc("GET /api/auth/me", h.auth(h.handleMe))

	mux.HandleFunc("GET /api/secrets", h.auth(h.handleListSecrets))
	mux.HandleFunc("POST /api/secrets", h.auth(h.handleCreateSecret))
	mux.HandleFunc("PATCH /api/secrets/{id}", h.auth(h.handleUpdateSecret))
	mux.HandleFunc("POST /api/secrets/{id}/rotate", h.auth(h.handleRotateSecret))
	mux.HandleFunc("DELETE /api/secrets/{id}", h.auth(h.handleDeleteSecret))
	mux.HandleFunc("GET /api/tag-immutability-rules", h.auth(h.handleListTagRules))
	mux.HandleFunc("POST /api/tag-immutability-rules", h.auth(h.handleCreateTagRule))
	mux.HandleFunc("PUT /api/tag-immutability-rules/{id}", h.auth(h.handleUpdateTagRule))
	mux.HandleFunc("DELETE /api/tag-immutability-rules/{id}", h.auth(h.handleDeleteTagRule))

	mux.HandleFunc("GET /api/users", h.auth(h.handleListUsers))
	mux.HandleFunc("POST /api/users", h.auth(h.handleCreateUser))
	mux.HandleFunc("PATCH /api/users/me", h.auth(h.handleUpdateMe))
	mux.HandleFunc("PATCH /api/users/{id}", h.auth(h.handleUpdateUser))
	mux.HandleFunc("DELETE /api/users/{id}", h.auth(h.handleDeleteUser))
	mux.HandleFunc("POST /api/users/me/password", h.auth(h.handleChangeMyPassword))

	mux.HandleFunc("GET /api/sessions", h.auth(h.handleListSessions))
	mux.HandleFunc("DELETE /api/sessions/{id}", h.auth(h.handleRevokeSession))

	mux.HandleFunc("GET /api/settings", h.auth(h.handleGetSettings))
	mux.HandleFunc("PUT /api/settings", h.auth(h.handleUpdateSettings))

	mux.HandleFunc("GET /api/logs", h.auth(h.handleListLogs))

	mux.HandleFunc("GET /api/repositories", h.auth(h.handleListRepositories))
	mux.HandleFunc("DELETE /api/repository", h.auth(h.handleDeleteRepository))
	mux.HandleFunc("GET /api/repo-policy", h.auth(h.handleGetRepoPolicy))
	mux.HandleFunc("PUT /api/repo-policy", h.auth(h.handleSetRepoPolicy))
	mux.HandleFunc("POST /api/maintenance/cleanup", h.auth(h.handleCleanupNow))
	mux.HandleFunc("POST /api/maintenance/gc", h.auth(h.handleCreateGCRun))
	mux.HandleFunc("GET /api/maintenance/gc/runs", h.auth(h.handleListGCRuns))
	mux.HandleFunc("GET /api/maintenance/gc/settings", h.auth(h.handleGetGCSettings))
	mux.HandleFunc("PUT /api/maintenance/gc/settings", h.auth(h.handlePutGCSettings))
	mux.HandleFunc("GET /api/storage/usage", h.auth(h.handleStorageUsage))
	mux.HandleFunc("GET /api/webhooks", h.auth(h.handleListWebhooks))
	mux.HandleFunc("POST /api/webhooks", h.auth(h.handleCreateWebhook))
	mux.HandleFunc("PUT /api/webhooks/{id}", h.auth(h.handleUpdateWebhook))
	mux.HandleFunc("DELETE /api/webhooks/{id}", h.auth(h.handleDeleteWebhook))
	mux.HandleFunc("POST /api/webhooks/{id}/rotate", h.auth(h.handleRotateWebhook))
	mux.HandleFunc("GET /api/webhooks/{id}/deliveries", h.auth(h.handleListWebhookDeliveries))
	mux.HandleFunc("POST /api/scans", h.auth(h.handleTriggerScan))
	mux.HandleFunc("GET /api/scans", h.auth(h.handleListScans))
	mux.HandleFunc("GET /api/scans/{id}", h.auth(h.handleGetScan))
	mux.HandleFunc("GET /api/scan-settings", h.auth(h.handleGetScanSettings))
	mux.HandleFunc("PUT /api/scan-settings", h.auth(h.handlePutScanSettings))
	mux.HandleFunc("GET /api/tags", h.auth(h.handleListTags))
	mux.HandleFunc("GET /api/manifest", h.auth(h.handleGetManifest))
	mux.HandleFunc("DELETE /api/manifest", h.auth(h.handleDeleteManifest))

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "unknown api route")
	})

	h.mux = mux
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) { h.mux.ServeHTTP(w, r) }

// principalKey carries the *session.Principal through the request.
type contextKey struct{}

var principalKey contextKey

func principalFrom(r *http.Request) *session.Principal {
	p, _ := r.Context().Value(principalKey).(*session.Principal)
	return p
}

// auth wraps a handler with cookie-JWT session verification.
func (h *Handler) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(CookieName)
		if err != nil || cookie.Value == "" {
			writeError(w, http.StatusUnauthorized, "not logged in")
			return
		}
		p, err := h.sessions.Verify(r.Context(), cookie.Value)
		if err != nil {
			clearSessionCookie(w, r)
			writeError(w, http.StatusUnauthorized, "session expired")
			return
		}
		ctx := contextWithPrincipal(r.Context(), p)
		next(w, r.WithContext(ctx))
	}
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(session.AbsoluteTTL / time.Second),
		HttpOnly: true,
		Secure:   requestIsTLS(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   requestIsTLS(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func requestIsTLS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if i := strings.IndexByte(xff, ','); i >= 0 {
			return strings.TrimSpace(xff[:i])
		}
		return strings.TrimSpace(xff)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// writeStoreError maps store errors to HTTP statuses.
func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

// readJSON decodes the request body into v with a size cap.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json: "+err.Error())
		return false
	}
	return true
}
