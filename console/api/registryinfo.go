package api

import (
	"net"
	"net/http"
	"strings"

	"github.com/distribution/distribution/v3/internal/legacyenv"
)

// EnvRegistryHost overrides the registry address the console shows to
// operators (docker login/pull/push targets). Set it when clients reach the
// registry through a different host or port than the one it listens on, e.g.
// behind a reverse proxy.
const EnvRegistryHost = "KREMISTRY_REGISTRY_HOST"

// registryListenPort is the port of the registry's own listener
// (config.http.addr), defaulting to 5000 like the loopback client.
func registryListenPort(addr string) string {
	_, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return "5000"
	}
	return port
}

// publicRegistryHost is the host[:port] clients use for the registry.
// KREMISTRY_REGISTRY_HOST wins; otherwise it is the hostname the operator used to
// reach the console plus the registry's listen port. The port is dropped only
// for a TLS registry on 443, where docker would add nothing.
func (h *Handler) publicRegistryHost(r *http.Request) string {
	if v := strings.TrimSpace(legacyenv.Getenv(EnvRegistryHost)); v != "" {
		return v
	}
	host := r.Host
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	host = strings.Trim(host, "[]")
	if host == "" {
		return ""
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]" // IPv6 literal
	}
	if h.registryTLS && h.registryPort == "443" {
		return host
	}
	return host + ":" + h.registryPort
}

// handleRegistryInfo tells every operator which address to log in, pull and
// push against, so the references and snippets the console copies work as
// pasted.
func (h *Handler) handleRegistryInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"host": h.publicRegistryHost(r)})
}
