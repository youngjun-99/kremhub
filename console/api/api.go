// Package api implements the kremhub console REST API mounted next to the
// registry's /v2/ endpoints.
package api

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/distribution/distribution/v3/console/session"
	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/internal/legacyenv"
	kremhubauth "github.com/distribution/distribution/v3/registry/auth/kremhub"
)

// CookieName carries the console session JWT.
const CookieName = "kremhub_console"

// Handler bundles the console API dependencies.
type Handler struct {
	store    *store.Store
	sessions *session.Manager
	registry *registryClient
	// imageSizes holds the size of images already read, by digest.
	imageSizes sync.Map
	// registryPort and registryTLS describe the registry's own listener,
	// used to tell operators which address to log in and push to.
	registryPort string
	registryTLS  bool
	storageRoot  string // filesystem storage root ("" for other drivers)
	mux          *http.ServeMux
	jobs         *maintenanceJobs
	retention    *retentionEngine
	quotas       *quotaManager
	webhooks     *webhookManager
	scans        *scanManager
	oidc         *oidcAuth // nil when single sign-on is off
	routeSpecs   []routeSpec
}

// New builds the console API. registryAddr is the registry's own HTTP address
// (config.http.addr) used for loopback /v2/ calls; registryTLS indicates the
// registry itself terminates TLS. storageRoot enables repository-wide deletes.
func New(s *store.Store, sm *session.Manager, registryAddr string, registryTLS bool, storageRoot string) *Handler {
	h := &Handler{
		store:        s,
		sessions:     sm,
		registry:     newRegistryClient(registryAddr, registryTLS),
		storageRoot:  storageRoot,
		registryPort: registryListenPort(registryAddr),
		registryTLS:  registryTLS,
	}
	h.retention = newRetentionEngine(s, h.registry)
	h.quotas = newQuotaManager(s, h.registry)
	h.jobs = newMaintenanceJobs(s, storageRoot, h.retention, h.quotas)
	h.webhooks = newWebhookManager(s)
	h.oidc = newOIDCAuth(sm)
	systemUsername, systemPassword := kremhubauth.SystemCredential()
	h.scans = newScanManager(s, trivyRunner{
		path: legacyenv.Getenv("KREMHUB_TRIVY_PATH"), registry: legacyenv.Getenv("KREMHUB_SCAN_REGISTRY"),
		username: systemUsername, password: systemPassword,
		insecure: strings.EqualFold(legacyenv.Getenv("KREMHUB_TRIVY_INSECURE"), "true"),
	})

	mux := http.NewServeMux()

	routes := []struct {
		spec    routeSpec
		handler http.HandlerFunc
	}{
		{routeSpec{Pattern: "POST /api/auth/login", Public: true}, h.handleLogin},
		{routeSpec{Pattern: "GET /api/auth/methods", Public: true}, h.handleAuthMethods},
		{routeSpec{Pattern: "GET " + oidcLoginPath, Public: true}, h.handleOIDCLogin},
		{routeSpec{Pattern: "GET " + oidcCallbackPath, Public: true}, h.handleOIDCCallback},
		{routeSpec{Pattern: "POST /api/auth/oidc/link", Roles: allOperators()}, h.handleOIDCLink},
		{routeSpec{Pattern: "DELETE /api/auth/oidc/link", Roles: allOperators()}, h.handleOIDCUnlink},
		{routeSpec{Pattern: "POST /api/auth/logout", Roles: allOperators()}, h.handleLogout},
		{routeSpec{Pattern: "GET /api/auth/me", Roles: allOperators()}, h.handleMe},
		{routeSpec{Pattern: "GET /api/secrets", Roles: developers()}, h.handleListSecrets},
		{routeSpec{Pattern: "POST /api/secrets", Roles: developers()}, h.handleCreateSecret},
		{routeSpec{Pattern: "PATCH /api/secrets/{id}", Roles: developers()}, h.handleUpdateSecret},
		{routeSpec{Pattern: "POST /api/secrets/{id}/rotate", Roles: developers()}, h.handleRotateSecret},
		{routeSpec{Pattern: "DELETE /api/secrets/{id}", Roles: developers()}, h.handleDeleteSecret},
		{routeSpec{Pattern: "GET /api/tag-immutability-rules", Roles: developers()}, h.handleListTagRules},
		{routeSpec{Pattern: "POST /api/tag-immutability-rules", Roles: developers()}, h.handleCreateTagRule},
		{routeSpec{Pattern: "PUT /api/tag-immutability-rules/{id}", Roles: developers()}, h.handleUpdateTagRule},
		{routeSpec{Pattern: "DELETE /api/tag-immutability-rules/{id}", Roles: developers()}, h.handleDeleteTagRule},
		{routeSpec{Pattern: "GET /api/tag-retention-rules", Roles: admins()}, h.handleListTagRetentionRules},
		{routeSpec{Pattern: "POST /api/tag-retention-rules", Roles: admins()}, h.handleCreateTagRetentionRule},
		{routeSpec{Pattern: "PUT /api/tag-retention-rules/{id}", Roles: admins()}, h.handleUpdateTagRetentionRule},
		{routeSpec{Pattern: "DELETE /api/tag-retention-rules/{id}", Roles: admins()}, h.handleDeleteTagRetentionRule},
		{routeSpec{Pattern: "POST /api/tag-retention-rules/{id}/dry-run", Roles: admins()}, h.handlePreviewTagRetentionRule},
		{routeSpec{Pattern: "POST /api/tag-retention-rules/{id}/run", Roles: admins()}, h.handleRunTagRetentionRule},
		{routeSpec{Pattern: "GET /api/trusted-ips", Roles: admins()}, h.handleListTrustedIPs},
		{routeSpec{Pattern: "POST /api/trusted-ips", Roles: admins()}, h.handleCreateTrustedIP},
		{routeSpec{Pattern: "DELETE /api/trusted-ips/{id}", Roles: admins()}, h.handleDeleteTrustedIP},
		{routeSpec{Pattern: "GET /api/users", Roles: admins()}, h.handleListUsers},
		{routeSpec{Pattern: "POST /api/users", Roles: admins()}, h.handleCreateUser},
		{routeSpec{Pattern: "PATCH /api/users/me", Roles: developers()}, h.handleUpdateMe},
		{routeSpec{Pattern: "PATCH /api/users/{id}", Roles: admins()}, h.handleUpdateUser},
		{routeSpec{Pattern: "DELETE /api/users/{id}", Roles: admins()}, h.handleDeleteUser},
		{routeSpec{Pattern: "POST /api/users/me/password", Roles: developers()}, h.handleChangeMyPassword},
		{routeSpec{Pattern: "GET /api/sessions", Roles: developers()}, h.handleListSessions},
		{routeSpec{Pattern: "DELETE /api/sessions/{id}", Roles: developers()}, h.handleRevokeSession},
		{routeSpec{Pattern: "GET /api/settings", Roles: admins()}, h.handleGetSettings},
		{routeSpec{Pattern: "PUT /api/settings", Roles: admins()}, h.handleUpdateSettings},
		{routeSpec{Pattern: "GET /api/logs", Roles: admins()}, h.handleListLogs},
		{routeSpec{Pattern: "GET /api/robots", Roles: admins()}, h.handleListRobots},
		{routeSpec{Pattern: "POST /api/robots", Roles: admins()}, h.handleCreateRobot},
		{routeSpec{Pattern: "PATCH /api/robots/{id}", Roles: admins()}, h.handleUpdateRobot},
		{routeSpec{Pattern: "POST /api/robots/{id}/rotate", Roles: admins()}, h.handleRotateRobot},
		{routeSpec{Pattern: "DELETE /api/robots/{id}", Roles: admins()}, h.handleDeleteRobot},
		{routeSpec{Pattern: "GET /api/registry", Roles: allOperators()}, h.handleRegistryInfo},
		{routeSpec{Pattern: "GET /api/repositories", Roles: allOperators()}, h.handleListRepositories},
		{routeSpec{Pattern: "DELETE /api/repository", Roles: admins()}, h.handleDeleteRepository},
		{routeSpec{Pattern: "GET /api/repo-policy", Roles: admins()}, h.handleGetRepoPolicy},
		{routeSpec{Pattern: "PUT /api/repo-policy", Roles: admins()}, h.handleSetRepoPolicy},
		{routeSpec{Pattern: "POST /api/maintenance/cleanup", Roles: admins()}, h.handleCleanupNow},
		{routeSpec{Pattern: "POST /api/maintenance/gc", Roles: admins()}, h.handleCreateGCRun},
		{routeSpec{Pattern: "GET /api/maintenance/gc/runs", Roles: admins()}, h.handleListGCRuns},
		{routeSpec{Pattern: "GET /api/maintenance/gc/settings", Roles: admins()}, h.handleGetGCSettings},
		{routeSpec{Pattern: "PUT /api/maintenance/gc/settings", Roles: admins()}, h.handlePutGCSettings},
		{routeSpec{Pattern: "GET /api/storage/usage", Roles: admins()}, h.handleStorageUsage},
		{routeSpec{Pattern: "GET /api/repository-quotas", Roles: admins()}, h.handleListRepositoryQuotas},
		{routeSpec{Pattern: "PUT /api/repository-quota", Roles: admins()}, h.handleSetRepositoryQuota},
		{routeSpec{Pattern: "DELETE /api/repository-quota", Roles: admins()}, h.handleDeleteRepositoryQuota},
		{routeSpec{Pattern: "GET /api/webhooks", Roles: admins()}, h.handleListWebhooks},
		{routeSpec{Pattern: "POST /api/webhooks", Roles: admins()}, h.handleCreateWebhook},
		{routeSpec{Pattern: "PUT /api/webhooks/{id}", Roles: admins()}, h.handleUpdateWebhook},
		{routeSpec{Pattern: "DELETE /api/webhooks/{id}", Roles: admins()}, h.handleDeleteWebhook},
		{routeSpec{Pattern: "POST /api/webhooks/{id}/rotate", Roles: admins()}, h.handleRotateWebhook},
		{routeSpec{Pattern: "GET /api/webhooks/{id}/deliveries", Roles: admins()}, h.handleListWebhookDeliveries},
		{routeSpec{Pattern: "POST /api/scans", Roles: developers()}, h.handleTriggerScan},
		{routeSpec{Pattern: "GET /api/scans", Roles: allOperators()}, h.handleListScans},
		{routeSpec{Pattern: "GET /api/scans/{id}", Roles: allOperators()}, h.handleGetScan},
		{routeSpec{Pattern: "GET /api/scan-settings", Roles: allOperators()}, h.handleGetScanSettings},
		{routeSpec{Pattern: "PUT /api/scan-settings", Roles: admins()}, h.handlePutScanSettings},
		{routeSpec{Pattern: "GET /api/tags", Roles: allOperators()}, h.handleListTags},
		{routeSpec{Pattern: "GET /api/manifest", Roles: allOperators()}, h.handleGetManifest},
		{routeSpec{Pattern: "DELETE /api/manifest", Roles: admins()}, h.handleDeleteManifest},
	}
	for _, route := range routes {
		h.routeSpecs = append(h.routeSpecs, route.spec)
		mux.HandleFunc(route.spec.Pattern, h.authorize(route.spec, route.handler))
	}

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
