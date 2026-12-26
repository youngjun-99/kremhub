package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/distribution/distribution/v3/console/session"
	"github.com/distribution/distribution/v3/console/store"
)

func securityHandler(t *testing.T) (*Handler, *store.Store) {
	t.Helper()
	s, err := store.Open(context.Background(), store.SQLite, filepath.Join(t.TempDir(), "console.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	sm, err := session.NewManager(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	return New(s, sm, "127.0.0.1:0", false, ""), s
}

func createTestUser(t *testing.T, s *store.Store, username string, role store.Role) *store.ConsoleUser {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("Example!Password42"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	u := &store.ConsoleUser{Username: username, Email: username + "@example.test", Role: role, PasswordHash: string(hash)}
	if err := s.CreateUser(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	return u
}

func TestConsoleEndpointRoleMatrixDefaultDeny(t *testing.T) {
	h, s := securityHandler(t)
	users := map[store.Role]*store.ConsoleUser{
		store.RoleAdmin:     createTestUser(t, s, "matrix-admin", store.RoleAdmin),
		store.RoleDeveloper: createTestUser(t, s, "matrix-dev", store.RoleDeveloper),
	}
	tokens := map[store.Role]string{}
	for role, user := range users {
		_, token, err := h.sessions.Login(context.Background(), user.Username, "Example!Password42", "test", "127.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		tokens[role] = token
	}

	tests := []struct {
		pattern string
		roles   []store.Role
	}{
		{"POST /api/auth/logout", allOperators()}, {"GET /api/auth/me", allOperators()},
		{"GET /api/secrets", developers()}, {"POST /api/secrets", developers()}, {"PATCH /api/secrets/{id}", developers()}, {"POST /api/secrets/{id}/rotate", developers()}, {"DELETE /api/secrets/{id}", developers()},
		{"GET /api/tag-immutability-rules", developers()}, {"POST /api/tag-immutability-rules", developers()}, {"PUT /api/tag-immutability-rules/{id}", developers()}, {"DELETE /api/tag-immutability-rules/{id}", developers()},
		{"GET /api/tag-retention-rules", admins()}, {"POST /api/tag-retention-rules", admins()}, {"PUT /api/tag-retention-rules/{id}", admins()}, {"DELETE /api/tag-retention-rules/{id}", admins()}, {"POST /api/tag-retention-rules/{id}/dry-run", admins()}, {"POST /api/tag-retention-rules/{id}/run", admins()},
		{"GET /api/trusted-ips", admins()}, {"POST /api/trusted-ips", admins()}, {"DELETE /api/trusted-ips/{id}", admins()},
		{"GET /api/users", admins()}, {"POST /api/users", admins()}, {"PATCH /api/users/me", developers()}, {"PATCH /api/users/{id}", admins()}, {"DELETE /api/users/{id}", admins()}, {"POST /api/users/me/password", developers()},
		{"GET /api/sessions", developers()}, {"DELETE /api/sessions/{id}", developers()},
		{"GET /api/settings", admins()}, {"PUT /api/settings", admins()}, {"GET /api/logs", admins()},
		{"GET /api/robots", admins()}, {"POST /api/robots", admins()}, {"PATCH /api/robots/{id}", admins()}, {"POST /api/robots/{id}/rotate", admins()}, {"DELETE /api/robots/{id}", admins()},
		{"GET /api/registry", allOperators()}, {"GET /api/repositories", allOperators()}, {"DELETE /api/repository", admins()}, {"GET /api/repo-policy", admins()}, {"PUT /api/repo-policy", admins()},
		{"POST /api/maintenance/cleanup", admins()}, {"POST /api/maintenance/gc", admins()}, {"GET /api/maintenance/gc/runs", admins()}, {"GET /api/maintenance/gc/settings", admins()}, {"PUT /api/maintenance/gc/settings", admins()}, {"GET /api/storage/usage", admins()},
		{"GET /api/repository-quotas", admins()}, {"PUT /api/repository-quota", admins()}, {"DELETE /api/repository-quota", admins()},
		{"GET /api/webhooks", admins()}, {"POST /api/webhooks", admins()}, {"PUT /api/webhooks/{id}", admins()}, {"DELETE /api/webhooks/{id}", admins()}, {"POST /api/webhooks/{id}/rotate", admins()}, {"GET /api/webhooks/{id}/deliveries", admins()},
		{"POST /api/scans", developers()}, {"GET /api/scans", allOperators()}, {"GET /api/scans/{id}", allOperators()}, {"GET /api/scan-settings", allOperators()}, {"PUT /api/scan-settings", admins()},
		{"GET /api/tags", allOperators()}, {"GET /api/manifest", allOperators()}, {"DELETE /api/manifest", admins()},
		{"POST /api/auth/oidc/link", allOperators()}, {"DELETE /api/auth/oidc/link", allOperators()},
	}
	registered := make(map[string]routeSpec, len(h.routeSpecs))
	public := map[string]bool{
		"POST /api/auth/login":        true,
		"GET /api/auth/methods":       true,
		"GET /api/auth/oidc/login":    true,
		"GET /api/auth/oidc/callback": true,
	}
	for _, spec := range h.routeSpecs {
		if _, duplicate := registered[spec.Pattern]; duplicate {
			t.Fatalf("duplicate registered route %q", spec.Pattern)
		}
		if spec.Public {
			if !public[spec.Pattern] {
				t.Fatalf("unexpected public route %q", spec.Pattern)
			}
			delete(public, spec.Pattern)
			continue
		}
		registered[spec.Pattern] = spec
	}
	if len(public) != 0 {
		t.Fatalf("missing public routes in registration: %v", public)
	}
	if len(registered) != len(tests) {
		t.Fatalf("role matrix has %d entries for %d protected routes", len(tests), len(registered))
	}
	for _, tc := range tests {
		spec, ok := registered[tc.pattern]
		if !ok {
			t.Fatalf("role matrix route %q is not registered", tc.pattern)
		}
		for _, role := range []store.Role{store.RoleAdmin, store.RoleDeveloper} {
			if roleAllowed(role, spec.Roles) != roleAllowed(role, tc.roles) {
				t.Fatalf("route %q has unexpected policy for %s", tc.pattern, role)
			}
			t.Run(strings.ReplaceAll(tc.pattern+"_"+string(role), "/", "_"), func(t *testing.T) {
				called := false
				next := func(w http.ResponseWriter, _ *http.Request) { called = true; w.WriteHeader(http.StatusNoContent) }
				handler := h.authorize(spec, next)
				req := httptest.NewRequest(http.MethodGet, "/", nil)
				req.AddCookie(&http.Cookie{Name: CookieName, Value: tokens[role]})
				w := httptest.NewRecorder()
				handler(w, req)
				want := roleAllowed(role, tc.roles)
				if called != want || (!want && w.Code != http.StatusForbidden) {
					t.Fatalf("called=%t status=%d wantAllowed=%t", called, w.Code, want)
				}
			})
		}
		delete(registered, tc.pattern)
	}
	for pattern := range registered {
		t.Fatalf("registered route %q has no role-matrix entry", pattern)
	}
	// A forgotten policy is not an implicit allow.
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: tokens[store.RoleAdmin]})
	h.authorize(routeSpec{Pattern: "GET /api/future"}, func(http.ResponseWriter, *http.Request) { t.Fatal("default allowed") })(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("default policy status=%d", w.Code)
	}
}

func TestLastAdminCannotDemoteOrDeleteThemselves(t *testing.T) {
	h, s := securityHandler(t)
	admin := createTestUser(t, s, "only-admin", store.RoleAdmin)
	principal := &session.Principal{User: admin}

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/users/"+admin.ID, bytes.NewBufferString(`{"role":"developer"}`))
	req.SetPathValue("id", admin.ID)
	req = req.WithContext(contextWithPrincipal(req.Context(), principal))
	h.handleUpdateUser(w, req)
	if w.Code != http.StatusConflict {
		t.Fatalf("demote status=%d body=%s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/api/users/"+admin.ID, nil)
	req.SetPathValue("id", admin.ID)
	req = req.WithContext(contextWithPrincipal(req.Context(), principal))
	h.handleDeleteUser(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("delete status=%d body=%s", w.Code, w.Body.String())
	}
	admins, err := s.CountAdmins(context.Background())
	if err != nil || admins != 1 {
		t.Fatalf("admins=%d err=%v", admins, err)
	}
}

func TestGuestRoleIsRejectedByOperatorAPI(t *testing.T) {
	h, s := securityHandler(t)
	admin := createTestUser(t, s, "role-admin", store.RoleAdmin)
	principal := &session.Principal{User: admin}

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/users", bytes.NewBufferString(
		`{"username":"guest-candidate","password":"Example!Password42","role":"guest"}`))
	req = req.WithContext(contextWithPrincipal(req.Context(), principal))
	h.handleCreateUser(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("create guest status=%d body=%s", w.Code, w.Body.String())
	}

	target := createTestUser(t, s, "role-target", store.RoleDeveloper)
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/users/"+target.ID, bytes.NewBufferString(`{"role":"guest"}`))
	req.SetPathValue("id", target.ID)
	req = req.WithContext(contextWithPrincipal(req.Context(), principal))
	h.handleUpdateUser(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("update guest status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestConsolePasswordPolicy(t *testing.T) {
	for _, tc := range []struct {
		password string
		valid    bool
	}{
		{"Example!Password42", true},
		{"short!A1", false},
		{"alllowercase!42", false},
		{"ALLUPPERCASE!42", false},
		{"NoNumber!Password", false},
		{"NoSymbolPassword42", false},
	} {
		if got := validateConsolePassword(tc.password); got != tc.valid {
			t.Errorf("validateConsolePassword(%q)=%t want %t", tc.password, got, tc.valid)
		}
	}
}

func TestRobotLifecycleAuditContainsNoTokenAndRobotCannotUseConsole(t *testing.T) {
	h, s := securityHandler(t)
	createTestUser(t, s, "robot-admin", store.RoleAdmin)
	createBody := `{"name":"build-agent","description":"CI","pullScope":"selected","pullRepositories":["source/image"],"pushScope":"selected","pushRepositories":["target/image"]}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/robots", bytes.NewBufferString(createBody))
	h.handleCreateRobot(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", w.Code, w.Body.String())
	}
	var created struct {
		Robot robotView `json:"robot"`
		Token string    `json:"token"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.Token == "" {
		t.Fatalf("create response=%v token=%t", err, created.Token != "")
	}
	if _, _, err := h.sessions.Login(context.Background(), created.Robot.Username, created.Token, "test", "127.0.0.1"); !errors.Is(err, session.ErrUnauthorized) {
		t.Fatalf("robot console login err=%v", err)
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/robots/"+created.Robot.ID+"/rotate", nil)
	req.SetPathValue("id", created.Robot.ID)
	h.handleRotateRobot(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("rotate status=%d", w.Code)
	}
	var rotated struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &rotated)

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/api/robots/"+created.Robot.ID, nil)
	req.SetPathValue("id", created.Robot.ID)
	h.handleDeleteRobot(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("revoke status=%d", w.Code)
	}
	logs, err := s.ListAuditLogs(context.Background(), store.AuditLogFilter{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(logs)
	for _, token := range []string{created.Token, rotated.Token} {
		if token != "" && strings.Contains(string(encoded), token) {
			t.Fatal("audit log contains robot token")
		}
	}
	for _, action := range []string{"robot_create", "robot_rotate", "robot_revoke"} {
		found := false
		for _, entry := range logs {
			if entry.Action == action {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing audit action %s", action)
		}
	}
}

func TestLoginSuccessAndFailureAreAuditedWithoutPassword(t *testing.T) {
	h, s := securityHandler(t)
	createTestUser(t, s, "login-admin", store.RoleAdmin)
	for _, password := range []string{"Example!Password42", "wrong-password"} {
		w := httptest.NewRecorder()
		h.handleLogin(w, httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(`{"username":"login-admin","password":"`+password+`"}`)))
	}
	logs, err := s.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "login", Limit: 10})
	if err != nil || len(logs) != 2 {
		t.Fatalf("login logs=%d err=%v", len(logs), err)
	}
	encoded, _ := json.Marshal(logs)
	if strings.Contains(string(encoded), "Example!Password42") || strings.Contains(string(encoded), "wrong-password") {
		t.Fatal("login audit contains password")
	}
}

func TestRoleChangeIsAudited(t *testing.T) {
	h, s := securityHandler(t)
	admin := createTestUser(t, s, "role-admin", store.RoleAdmin)
	target := createTestUser(t, s, "role-target", store.RoleDeveloper)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/users/"+target.ID, bytes.NewBufferString(`{"role":"admin"}`))
	req.SetPathValue("id", target.ID)
	req = req.WithContext(contextWithPrincipal(req.Context(), &session.Principal{User: admin}))
	h.handleUpdateUser(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("role update status=%d body=%s", w.Code, w.Body.String())
	}
	logs, err := s.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "role_change", Limit: 10})
	if err != nil || len(logs) != 1 || logs[0].Actor != admin.Username {
		t.Fatalf("role logs=%v err=%v", logs, err)
	}
}

func TestAuditLogFiltersAndStableCursor(t *testing.T) {
	h, s := securityHandler(t)
	for _, event := range []store.AuditLog{
		{Source: store.AuditSourceConsole, Actor: "alice", Action: "push", TargetRepository: "org/app", Outcome: "success"},
		{Source: store.AuditSourceConsole, Actor: "bob", Action: "push", TargetRepository: "org/app", Outcome: "denied"},
		{Source: store.AuditSourceConsole, Actor: "alice", Action: "login", Outcome: "success"},
	} {
		entry := event
		if err := s.CreateAuditLog(context.Background(), &entry); err != nil {
			t.Fatal(err)
		}
	}
	w := httptest.NewRecorder()
	h.handleListLogs(w, httptest.NewRequest(http.MethodGet, "/api/logs?actor=alice&limit=1", nil))
	var first struct {
		Logs []logView `json:"logs"`
		Next string    `json:"nextCursor"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &first); err != nil || len(first.Logs) != 1 || first.Next == "" {
		t.Fatalf("first page=%s err=%v", w.Body.String(), err)
	}
	w = httptest.NewRecorder()
	h.handleListLogs(w, httptest.NewRequest(http.MethodGet, "/api/logs?actor=alice&limit=1&cursor="+first.Next, nil))
	var second struct {
		Logs []logView `json:"logs"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &second); err != nil || len(second.Logs) != 1 || second.Logs[0].ID == first.Logs[0].ID {
		t.Fatalf("second page=%s err=%v", w.Body.String(), err)
	}
}
