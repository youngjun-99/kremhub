package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/distribution/distribution/v3/console/store"
)

func testSecretHandler(t *testing.T) (*Handler, *store.Store) {
	t.Helper()
	s, err := store.Open(context.Background(), store.SQLite, filepath.Join(t.TempDir(), "console.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return &Handler{store: s}, s
}

func TestSecretExpiryCreateUpdateClearAndRotate(t *testing.T) {
	h, s := testSecretHandler(t)
	first := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	w, req := secretRequest(t, http.MethodPost, "/api/secrets", `{"username":"expiring","expiresAt":"`+first.Format(time.RFC3339)+`"}`)
	h.handleCreateSecret(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create=%d %s", w.Code, w.Body.String())
	}
	credential, err := s.GetCredentialByUsername(context.Background(), "expiring")
	if err != nil || credential.ExpiresAt == nil || !credential.ExpiresAt.Equal(first) {
		t.Fatalf("created expiry=%v,%v", credential, err)
	}
	second := first.Add(time.Hour)
	w, req = secretRequest(t, http.MethodPatch, "/api/secrets/"+credential.ID, `{"expiresAt":"`+second.Format(time.RFC3339)+`"}`)
	req.SetPathValue("id", credential.ID)
	h.handleUpdateSecret(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("update=%d %s", w.Code, w.Body.String())
	}
	w, req = secretRequest(t, http.MethodPost, "/api/secrets/"+credential.ID+"/rotate", `{"expiresAt":"`+second.Add(time.Hour).Format(time.RFC3339)+`"}`)
	req.SetPathValue("id", credential.ID)
	h.handleRotateSecret(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("rotate=%d %s", w.Code, w.Body.String())
	}
	w, req = secretRequest(t, http.MethodPatch, "/api/secrets/"+credential.ID, `{"clearExpiresAt":true}`)
	req.SetPathValue("id", credential.ID)
	h.handleUpdateSecret(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("clear=%d %s", w.Code, w.Body.String())
	}
	credential, err = s.GetCredential(context.Background(), credential.ID)
	if err != nil || credential.ExpiresAt != nil {
		t.Fatalf("cleared expiry=%v,%v", credential, err)
	}
	w, req = secretRequest(t, http.MethodPost, "/api/secrets", `{"username":"already-expired","expiresAt":"2000-01-01T00:00:00Z"}`)
	h.handleCreateSecret(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("past expiry status=%d %s", w.Code, w.Body.String())
	}
}

func secretRequest(t *testing.T, method, target, body string) (*httptest.ResponseRecorder, *http.Request) {
	t.Helper()
	req := httptest.NewRequest(method, target, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	return httptest.NewRecorder(), req
}

func TestCreateListUpdateAndRotateSecretPushScope(t *testing.T) {
	h, s := testSecretHandler(t)
	w, req := secretRequest(t, http.MethodPost, "/api/secrets", `{
		"username":"ci-bot",
		"description":"deploy",
		"pushScope":"selected",
		"pushRepositories":[" org/team/image ","org/team/image","other/image"]
	}`)
	h.handleCreateSecret(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", w.Code, w.Body.String())
	}
	var created struct {
		Secret    secretView `json:"secret"`
		Plaintext string     `json:"plaintext"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Plaintext == "" || created.Secret.PushScope != store.PushScopeSelected ||
		len(created.Secret.PushRepositories) != 2 || !created.Secret.CanPush || !created.Secret.CanPull {
		t.Fatalf("unexpected create response: %+v", created)
	}

	w, req = secretRequest(t, http.MethodPatch, "/api/secrets/"+created.Secret.ID, `{"pushScope":"all","pushRepositories":[]}`)
	req.SetPathValue("id", created.Secret.ID)
	h.handleUpdateSecret(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("patch status = %d, body = %s", w.Code, w.Body.String())
	}
	updated, err := s.GetCredential(context.Background(), created.Secret.ID)
	if err != nil || updated.PushScope != store.PushScopeAll || len(updated.PushRepositories) != 0 {
		t.Fatalf("updated credential = %+v, %v", updated, err)
	}

	w, req = secretRequest(t, http.MethodPost, "/api/secrets/"+created.Secret.ID+"/rotate", `{}`)
	req.SetPathValue("id", created.Secret.ID)
	h.handleRotateSecret(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("rotate status = %d, body = %s", w.Code, w.Body.String())
	}
	rotated, err := s.GetCredential(context.Background(), created.Secret.ID)
	if err != nil || rotated.PushScope != store.PushScopeAll {
		t.Fatalf("rotate changed push scope: %+v, %v", rotated, err)
	}

	w = httptest.NewRecorder()
	h.handleListSecrets(w, httptest.NewRequest(http.MethodGet, "/api/secrets", nil))
	if w.Code != http.StatusOK || !bytes.Contains(w.Body.Bytes(), []byte(`"pushScope":"all"`)) {
		t.Fatalf("list response = %d %s", w.Code, w.Body.String())
	}
}

func TestSecretPushScopeValidation(t *testing.T) {
	h, _ := testSecretHandler(t)
	tests := []struct {
		name string
		body string
	}{
		{"selected without repositories", `{"username":"ci-one","pushScope":"selected","pushRepositories":[]}`},
		{"none with repositories", `{"username":"ci-two","pushScope":"none","pushRepositories":["repo"]}`},
		{"all with repositories", `{"username":"ci-three","pushScope":"all","pushRepositories":["repo"]}`},
		{"invalid repository", `{"username":"ci-four","pushScope":"selected","pushRepositories":["Repo:tag"]}`},
		{"wildcard repository", `{"username":"ci-five","pushScope":"selected","pushRepositories":["org/*"]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, req := secretRequest(t, http.MethodPost, "/api/secrets", tt.body)
			h.handleCreateSecret(w, req)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestLegacyCanPushRequestMapsToAll(t *testing.T) {
	h, s := testSecretHandler(t)
	w, req := secretRequest(t, http.MethodPost, "/api/secrets", `{"username":"legacy-ci","canPush":true}`)
	h.handleCreateSecret(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	credential, err := s.GetCredentialByUsername(context.Background(), "legacy-ci")
	if err != nil || credential.PushScope != store.PushScopeAll {
		t.Fatalf("legacy credential = %+v, %v", credential, err)
	}
}
