// Package console runs the dotgan admin console (REST API + embedded React
// UI) on its own HTTP listener, next to the registry. Importing this package
// (blank import in cmd/registry/main.go) registers a middleware whose only
// job on the registry port is initialization — docker traffic (/v2/*) passes
// through untouched, and the console listens separately on
// DOTGAN_CONSOLE_ADDR (default :5001).
package console

import (
	"context"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/distribution/distribution/v3/configuration"
	"github.com/distribution/distribution/v3/console/api"
	"github.com/distribution/distribution/v3/console/quota"
	"github.com/distribution/distribution/v3/console/session"
	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/console/web"
	"github.com/distribution/distribution/v3/internal/registrymaintenance"
	"github.com/distribution/distribution/v3/registry"
	"github.com/distribution/distribution/v3/registry/handlers"
)

// EnvConsoleAddr sets the console listen address (default :5001).
// The registry API address stays under the upstream http.addr config.
const EnvConsoleAddr = "DOTGAN_CONSOLE_ADDR"

const defaultConsoleAddr = ":5001"

func init() {
	registry.RegisterHandler(mount)
}

func mount(config *configuration.Configuration, next http.Handler) http.Handler {
	enableQuotaMiddleware(config)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	s, err := store.Default()
	if err != nil {
		// No error path out of a registry middleware — fail fast with context.
		logrus.Fatalf("dotgan console: store init failed (set %s or ensure sqlite path is writable): %v",
			store.EnvDatabaseURL, err)
	}
	logrus.Infof("dotgan console: using %s database", s.Dialect())
	handlers.RegisterTagPolicyChecker(s.IsTagImmutable)

	if err := bootstrapAdmin(ctx, s); err != nil {
		logrus.Fatalf("dotgan console: admin bootstrap failed: %v", err)
	}

	sm, err := session.NewManager(ctx, s)
	if err != nil {
		logrus.Fatalf("dotgan console: session manager init failed: %v", err)
	}

	registryTLS := config.HTTP.TLS.Certificate != "" || config.HTTP.TLS.LetsEncrypt.CacheFile != ""

	// Repository-wide deletion works directly on the storage tree and is only
	// supported for the filesystem driver.
	storageRoot := ""
	if config.Storage.Type() == "filesystem" {
		if v, ok := config.Storage.Parameters()["rootdirectory"].(string); ok {
			storageRoot = v
		}
	}
	apiHandler := api.New(s, sm, config.HTTP.Addr, registryTLS, storageRoot)
	uiHandler := web.Handler()

	addr := os.Getenv(EnvConsoleAddr)
	if addr == "" {
		addr = defaultConsoleAddr
	}
	go serveConsole(addr, s, apiHandler, uiHandler)

	// Periodic maintenance: session GC, audit log retention, and per-repo
	// image limits (settings page).
	go func() {
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			if err := s.DeleteExpiredSessions(ctx); err != nil {
				logrus.Warnf("dotgan console: session gc: %v", err)
			}
			retention := s.LogRetentionDays(ctx)
			cutoff := time.Now().UTC().AddDate(0, 0, -retention)
			if err := s.DeleteAuditLogsBefore(ctx, cutoff); err != nil {
				logrus.Warnf("dotgan console: audit log gc: %v", err)
			}
			if _, err := apiHandler.EnforceRepoLimits(ctx); err != nil {
				logrus.Warnf("dotgan console: repo retention: %v", err)
			}
			cancel()
			time.Sleep(time.Hour)
		}
	}()

	// The registry port is left untouched: docker clients talk /v2/* here,
	// operators talk to the console port.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mutating := r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete
		if mutating && strings.HasPrefix(r.URL.Path, "/v2/") {
			if !registrymaintenance.BeginMutation() {
				http.Error(w, `{"errors":[{"code":"UNAVAILABLE","message":"registry maintenance in progress"}]}`, http.StatusServiceUnavailable)
				return
			}
			defer registrymaintenance.EndMutation()
		}
		next.ServeHTTP(w, r)
	})
}

func enableQuotaMiddleware(config *configuration.Configuration) {
	if config.Middleware == nil {
		config.Middleware = map[string][]configuration.Middleware{}
	}
	for _, middleware := range config.Middleware["repository"] {
		if middleware.Name == quota.MiddlewareName {
			return
		}
	}
	config.Middleware["repository"] = append(config.Middleware["repository"], configuration.Middleware{Name: quota.MiddlewareName})
}

// serveConsole runs the console's own HTTP server. It lives and dies with the
// process; a bind failure is fatal (bad DOTGAN_CONSOLE_ADDR or port clash).
func serveConsole(addr string, s *store.Store, apiHandler, uiHandler http.Handler) {
	mux := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/healthz":
			handleHealthz(s, w, r)
		case strings.HasPrefix(r.URL.Path, "/api/"):
			apiHandler.ServeHTTP(w, r)
		default:
			uiHandler.ServeHTTP(w, r)
		}
	})

	server := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	logrus.Infof("dotgan console: listening on %s", addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logrus.Fatalf("dotgan console: listen on %s: %v", addr, err)
	}
}

// handleHealthz reports process + database health; container healthchecks
// should hit this on the console port.
func handleHealthz(s *store.Store, w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.Ping(ctx); err != nil {
		http.Error(w, `{"status":"db unreachable"}`, http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}
