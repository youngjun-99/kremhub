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
	"github.com/distribution/distribution/v3/console/session"
	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/console/web"
	"github.com/distribution/distribution/v3/registry"
)

// EnvConsoleAddr sets the console listen address (default :5001).
// The registry API address stays under the upstream http.addr config.
const EnvConsoleAddr = "DOTGAN_CONSOLE_ADDR"

const defaultConsoleAddr = ":5001"

func init() {
	registry.RegisterHandler(mount)
}

func mount(config *configuration.Configuration, next http.Handler) http.Handler {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	s, err := store.Default()
	if err != nil {
		// No error path out of a registry middleware — fail fast with context.
		logrus.Fatalf("dotgan console: store init failed (set %s or ensure sqlite path is writable): %v",
			store.EnvDatabaseURL, err)
	}
	logrus.Infof("dotgan console: using %s database", s.Dialect())

	if err := bootstrapAdmin(ctx, s); err != nil {
		logrus.Fatalf("dotgan console: admin bootstrap failed: %v", err)
	}

	sm, err := session.NewManager(ctx, s)
	if err != nil {
		logrus.Fatalf("dotgan console: session manager init failed: %v", err)
	}

	registryTLS := config.HTTP.TLS.Certificate != "" || config.HTTP.TLS.LetsEncrypt.CacheFile != ""
	apiHandler := api.New(s, sm, config.HTTP.Addr, registryTLS)
	uiHandler := web.Handler()

	addr := os.Getenv(EnvConsoleAddr)
	if addr == "" {
		addr = defaultConsoleAddr
	}
	go serveConsole(addr, s, apiHandler, uiHandler)

	// Periodic session GC — cheap, keeps console_session bounded.
	go func() {
		for {
			time.Sleep(6 * time.Hour)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			if err := s.DeleteExpiredSessions(ctx); err != nil {
				logrus.Warnf("dotgan console: session gc: %v", err)
			}
			cancel()
		}
	}()

	// The registry port is left untouched: docker clients talk /v2/* here,
	// operators talk to the console port.
	return next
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
