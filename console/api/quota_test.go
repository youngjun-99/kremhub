package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/distribution/distribution/v3/console/store"
)

func TestRepositoryQuotaAPIInventoriesNewRepositoryAndReturnsUnlimitedOnDelete(t *testing.T) {
	registry := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/org/new/tags/list":
			writeError(w, http.StatusNotFound, "unknown repository")
		case "/v2/_catalog":
			writeJSON(w, http.StatusOK, map[string]any{"repositories": []string{}})
		default:
			t.Errorf("unexpected registry request %s %s", r.Method, r.URL.RequestURI())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer registry.Close()
	h, s := testSecretHandler(t)
	h.registry = &registryClient{base: registry.URL, http: registry.Client()}

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/repository-quota?repository=org/new", bytes.NewBufferString(`{"limitBytes":1048576}`))
	h.handleSetRepositoryQuota(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("set quota status=%d body=%s", w.Code, w.Body.String())
	}
	quota, err := s.GetRepositoryQuota(context.Background(), "org/new")
	if err != nil || quota.LimitBytes != 1048576 || quota.UsedBytes != 0 {
		t.Fatalf("stored quota=%+v,%v", quota, err)
	}

	w = httptest.NewRecorder()
	h.handleListRepositoryQuotas(w, httptest.NewRequest(http.MethodGet, "/api/repository-quotas", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("list quota status=%d body=%s", w.Code, w.Body.String())
	}
	var list struct {
		Quotas []*store.RepositoryQuota `json:"quotas"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list.Quotas) != 1 || list.Quotas[0].Repository != "org/new" {
		t.Fatalf("quota list=%+v,%v", list.Quotas, err)
	}

	w = httptest.NewRecorder()
	h.handleDeleteRepositoryQuota(w, httptest.NewRequest(http.MethodDelete, "/api/repository-quota?repository=org/new", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("delete quota status=%d body=%s", w.Code, w.Body.String())
	}
	if _, err := s.GetRepositoryQuota(context.Background(), "org/new"); err != store.ErrNotFound {
		t.Fatalf("deleted quota error=%v", err)
	}
}
