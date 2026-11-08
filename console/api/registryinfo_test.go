package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPublicRegistryHost(t *testing.T) {
	tests := []struct {
		name    string
		env     string
		reqHost string
		port    string
		tls     bool
		want    string
	}{
		{"console host with registry port", "", "registry.lan:5001", "5000", false, "registry.lan:5000"},
		{"console host without port", "", "registry.lan", "5000", false, "registry.lan:5000"},
		{"ipv4", "", "10.0.0.7:5001", "5000", false, "10.0.0.7:5000"},
		{"ipv6", "", "[fd00::7]:5001", "5000", false, "[fd00::7]:5000"},
		{"ipv6 without port", "", "[fd00::7]", "5000", false, "[fd00::7]:5000"},
		{"tls on 443 drops the port", "", "registry.example.com", "443", true, "registry.example.com"},
		{"plain http on 443 keeps the port", "", "registry.example.com", "443", false, "registry.example.com:443"},
		{"env override wins", "cr.example.com", "10.0.0.7:5001", "5000", false, "cr.example.com"},
		{"env override is trimmed", "  cr.example.com:8443 ", "10.0.0.7:5001", "5000", false, "cr.example.com:8443"},
		{"no host", "", "", "5000", false, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(EnvRegistryHost, tc.env)
			h := &Handler{registryPort: tc.port, registryTLS: tc.tls}
			req := httptest.NewRequest(http.MethodGet, "/api/registry", nil)
			req.Host = tc.reqHost
			if got := h.publicRegistryHost(req); got != tc.want {
				t.Fatalf("publicRegistryHost() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHandleRegistryInfo(t *testing.T) {
	t.Setenv(EnvRegistryHost, "")
	h := &Handler{registryPort: registryListenPort(":5000")}
	req := httptest.NewRequest(http.MethodGet, "/api/registry", nil)
	req.Host = "registry.lan:5001"
	w := httptest.NewRecorder()
	h.handleRegistryInfo(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	var body struct {
		Host string `json:"host"`
	}
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Host != "registry.lan:5000" {
		t.Fatalf("host = %q", body.Host)
	}
}

func TestRegistryListenPort(t *testing.T) {
	for addr, want := range map[string]string{":5000": "5000", "0.0.0.0:6000": "6000", "": "5000", "bad": "5000"} {
		if got := registryListenPort(addr); got != want {
			t.Fatalf("registryListenPort(%q) = %q, want %q", addr, got, want)
		}
	}
}
