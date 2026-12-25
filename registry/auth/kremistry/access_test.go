package kremistry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/registry/auth"
)

func testController(t *testing.T) (*accessController, *store.Store) {
	t.Helper()
	s, err := store.Open(context.Background(), store.SQLite, filepath.Join(t.TempDir(), "console.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return &accessController{
		realm:    "test-realm",
		store:    s,
		cache:    newVerifyCache(time.Minute),
		activity: newActivityDedup(time.Second),
	}, s
}

func addCredential(t *testing.T, s *store.Store, username, password string, canPull, canPush bool) *store.RegistryCredential {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	cred := &store.RegistryCredential{Username: username, PasswordHash: string(hash), CanPull: canPull, CanPush: canPush}
	if err := s.CreateCredential(context.Background(), cred); err != nil {
		t.Fatal(err)
	}
	return cred
}

func addScopedCredential(t *testing.T, s *store.Store, username, password string, scope store.PushScope, repositories ...string) *store.RegistryCredential {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	cred := &store.RegistryCredential{
		Username: username, PasswordHash: string(hash), PushScope: scope, PushRepositories: repositories,
	}
	if err := s.CreateCredential(context.Background(), cred); err != nil {
		t.Fatal(err)
	}
	return cred
}

func request(username, password string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/v2/", nil)
	if username != "" {
		r.SetBasicAuth(username, password)
	}
	return r
}

func pullAccess(repo string) auth.Access {
	return auth.Access{Resource: auth.Resource{Type: "repository", Name: repo}, Action: "pull"}
}

func pushAccess(repo string) auth.Access {
	return auth.Access{Resource: auth.Resource{Type: "repository", Name: repo}, Action: "push"}
}

func deleteAccess(repo string) auth.Access {
	return auth.Access{Resource: auth.Resource{Type: "repository", Name: repo}, Action: "delete"}
}

func TestNoCredentialsChallenges(t *testing.T) {
	ac, _ := testController(t)
	_, err := ac.Authorized(request("", ""))
	ch, ok := err.(auth.Challenge)
	if !ok {
		t.Fatalf("want challenge, got %v", err)
	}
	w := httptest.NewRecorder()
	ch.SetHeaders(nil, w)
	if got := w.Header().Get("WWW-Authenticate"); got != `Basic realm="test-realm"` {
		t.Fatalf("WWW-Authenticate = %q", got)
	}
}

func TestUnknownUserAndWrongPassword(t *testing.T) {
	ac, s := testController(t)
	addCredential(t, s, "ci", "right-password", true, true)

	if _, err := ac.Authorized(request("ghost", "x"), pullAccess("a")); err == nil {
		t.Fatal("unknown user authorized")
	}
	if _, err := ac.Authorized(request("ci", "wrong"), pullAccess("a")); err == nil {
		t.Fatal("wrong password authorized")
	}
}

func TestPullOnlyCannotPush(t *testing.T) {
	ac, s := testController(t)
	addCredential(t, s, "deploy", "pw", true, false)

	if _, err := ac.Authorized(request("deploy", "pw"), pullAccess("a")); err != nil {
		t.Fatalf("pull denied for pull-only account: %v", err)
	}
	if _, err := ac.Authorized(request("deploy", "pw"), pushAccess("a")); err == nil {
		t.Fatal("push authorized for pull-only account")
	}
	// mixed request (docker push asks pull+push) must also be denied
	if _, err := ac.Authorized(request("deploy", "pw"), pullAccess("a"), pushAccess("a")); err == nil {
		t.Fatal("mixed pull+push authorized for pull-only account")
	}
}

func TestPushAccountGetsGrant(t *testing.T) {
	ac, s := testController(t)
	addCredential(t, s, "ci", "pw", true, true)

	grant, err := ac.Authorized(request("ci", "pw"), pullAccess("a"), pushAccess("a"))
	if err != nil {
		t.Fatalf("push denied: %v", err)
	}
	if grant.User.Name != "ci" {
		t.Fatalf("grant user = %q", grant.User.Name)
	}
}

func TestSelectedPushScopeUsesExactRepositoryName(t *testing.T) {
	ac, s := testController(t)
	addScopedCredential(t, s, "ci", "pw", store.PushScopeSelected, "org/team/image")

	for _, access := range []auth.Access{pushAccess("org/team/image"), deleteAccess("org/team/image")} {
		if _, err := ac.Authorized(request("ci", "pw"), access); err != nil {
			t.Fatalf("selected repository denied for %s: %v", access.Action, err)
		}
	}
	for _, repository := range []string{"org/team", "org/team/image/sub", "other/org/team/image"} {
		if _, err := ac.Authorized(request("ci", "pw"), pushAccess(repository)); err == nil {
			t.Fatalf("unselected repository %q authorized", repository)
		}
	}
	if _, err := ac.Authorized(request("ci", "pw"), pullAccess("unselected/nested/image")); err != nil {
		t.Fatalf("pull should remain universal: %v", err)
	}
}

func TestSelectedPushScopeCrossRepositoryMountChecksTarget(t *testing.T) {
	ac, s := testController(t)
	addScopedCredential(t, s, "ci", "pw", store.PushScopeSelected, "target/image")

	// A blob mount records push on the target and pull on the source. Pull is
	// universal, but the target must be in the exact selected allowlist.
	if _, err := ac.Authorized(request("ci", "pw"), pushAccess("target/image"), pullAccess("source/image")); err != nil {
		t.Fatalf("mount into selected target denied: %v", err)
	}
	if _, err := ac.Authorized(request("ci", "pw"), pushAccess("source/image"), pullAccess("target/image")); err == nil {
		t.Fatal("mount into unselected target authorized")
	}
}

func TestDisabledCredentialDenied(t *testing.T) {
	ac, s := testController(t)
	cred := addCredential(t, s, "old", "pw", true, true)
	if err := s.SetCredentialDisabled(context.Background(), cred.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := ac.Authorized(request("old", "pw"), pullAccess("a")); err == nil {
		t.Fatal("disabled credential authorized")
	}
}

func TestCredentialExpiryInvalidatesCachedAuthentication(t *testing.T) {
	ac, s := testController(t)
	cred := addCredential(t, s, "temporary", "pw", true, true)
	expires := time.Now().UTC().Add(75 * time.Millisecond)
	if err := s.UpdateCredentialExpiry(context.Background(), cred.ID, &expires); err != nil {
		t.Fatal(err)
	}
	if _, err := ac.Authorized(request("temporary", "pw"), pullAccess("a")); err != nil {
		t.Fatalf("credential denied before expiry: %v", err)
	}
	time.Sleep(time.Until(expires) + 25*time.Millisecond)
	if _, err := ac.Authorized(request("temporary", "pw"), pullAccess("a")); err == nil {
		t.Fatal("cached credential authorized after expiry")
	}
}

func TestRobotScopeExpiryRevocationAndExpiryAudit(t *testing.T) {
	ac, s := testController(t)
	hash, err := bcrypt.GenerateFromPassword([]byte("robot-test-token"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	expires := time.Now().UTC().Add(100 * time.Millisecond)
	robot := &store.RegistryCredential{
		Name: "builder", Username: "robot-builder", CredentialType: "robot", PasswordHash: string(hash),
		PullScope: store.PushScopeSelected, PullRepositories: []string{"source/image"},
		PushScope: store.PushScopeSelected, PushRepositories: []string{"target/image"}, ExpiresAt: &expires,
	}
	if err := s.CreateCredential(context.Background(), robot); err != nil {
		t.Fatal(err)
	}
	if _, err := ac.Authorized(request(robot.Username, "robot-test-token"), pullAccess("source/image"), pushAccess("target/image")); err != nil {
		t.Fatalf("scoped robot denied: %v", err)
	}
	for _, denied := range []auth.Access{pullAccess("private/image"), pushAccess("other/image")} {
		if _, err := ac.Authorized(request(robot.Username, "robot-test-token"), denied); err == nil {
			t.Fatalf("robot authorized outside scope: %+v", denied)
		}
	}
	time.Sleep(time.Until(expires) + 25*time.Millisecond)
	if _, err := ac.Authorized(request(robot.Username, "robot-test-token"), pullAccess("source/image")); err == nil {
		t.Fatal("expired robot authorized")
	}
	deadline := time.Now().Add(time.Second)
	foundExpiryAudit := false
	for time.Now().Before(deadline) {
		logs, err := s.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "robot_expired", Limit: 10})
		if err == nil && len(logs) > 0 && logs[0].Actor == robot.Username && logs[0].Outcome == "denied" {
			foundExpiryAudit = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !foundExpiryAudit {
		t.Fatal("robot expiry was not audited")
	}

	revokedHash, _ := bcrypt.GenerateFromPassword([]byte("robot-revoke-token"), bcrypt.MinCost)
	revoked := &store.RegistryCredential{Name: "revoked", Username: "robot-revoked", CredentialType: "robot", PasswordHash: string(revokedHash), PullScope: store.PushScopeAll}
	if err := s.CreateCredential(context.Background(), revoked); err != nil {
		t.Fatal(err)
	}
	if _, err := ac.Authorized(request(revoked.Username, "robot-revoke-token"), pullAccess("any/image")); err != nil {
		t.Fatalf("robot before revoke: %v", err)
	}
	if err := s.DeleteCredential(context.Background(), revoked.ID); err != nil {
		t.Fatal(err)
	}
	Invalidate(revoked.Username)
	if _, err := ac.Authorized(request(revoked.Username, "robot-revoke-token"), pullAccess("any/image")); err == nil {
		t.Fatal("revoked robot authorized")
	}
}

func TestOperatorRolesEnforceRegistryPushAndPull(t *testing.T) {
	ac, s := testController(t)
	for _, tc := range []struct {
		role     store.Role
		username string
		canPush  bool
	}{
		{store.RoleAdmin, "operator-admin", true},
		{store.RoleDeveloper, "operator-developer", true},
	} {
		hash, _ := bcrypt.GenerateFromPassword([]byte("operator-password"), bcrypt.MinCost)
		if err := s.CreateUser(context.Background(), &store.ConsoleUser{Username: tc.username, Role: tc.role, PasswordHash: string(hash)}); err != nil {
			t.Fatal(err)
		}
		if _, err := ac.Authorized(request(tc.username, "operator-password"), pullAccess("org/image")); err != nil {
			t.Fatalf("%s pull denied: %v", tc.role, err)
		}
		_, err := ac.Authorized(request(tc.username, "operator-password"), pushAccess("org/image"))
		if (err == nil) != tc.canPush {
			t.Fatalf("%s push err=%v wantPush=%t", tc.role, err, tc.canPush)
		}
	}
}

func TestCacheHitAndInvalidate(t *testing.T) {
	ac, s := testController(t)
	cred := addCredential(t, s, "ci", "pw", true, true)

	if _, err := ac.Authorized(request("ci", "pw"), pullAccess("a")); err != nil {
		t.Fatalf("first auth: %v", err)
	}

	// Change the stored hash out from under the cache: the old password keeps
	// working via the cache until Invalidate flushes it.
	newHash, _ := bcrypt.GenerateFromPassword([]byte("rotated"), bcrypt.MinCost)
	if err := s.UpdateCredentialPassword(context.Background(), cred.ID, string(newHash)); err != nil {
		t.Fatal(err)
	}
	if _, err := ac.Authorized(request("ci", "pw"), pullAccess("a")); err != nil {
		t.Fatalf("cached auth should still pass before invalidate: %v", err)
	}

	Invalidate("ci")
	if _, err := ac.Authorized(request("ci", "pw"), pullAccess("a")); err == nil {
		t.Fatal("old password authorized after invalidate")
	}
	if _, err := ac.Authorized(request("ci", "rotated"), pullAccess("a")); err != nil {
		t.Fatalf("rotated password rejected: %v", err)
	}
}

func TestPushScopeCacheInvalidation(t *testing.T) {
	ac, s := testController(t)
	cred := addScopedCredential(t, s, "ci", "pw", store.PushScopeAll)

	if _, err := ac.Authorized(request("ci", "pw"), pushAccess("old/repo")); err != nil {
		t.Fatalf("initial all scope denied: %v", err)
	}
	if err := s.UpdateCredentialPushAccess(context.Background(), cred.ID, store.PushScopeSelected, []string{"new/repo"}); err != nil {
		t.Fatal(err)
	}
	// Cached permissions remain until the console invalidates the credential.
	if _, err := ac.Authorized(request("ci", "pw"), pushAccess("old/repo")); err != nil {
		t.Fatalf("cached all scope should still pass: %v", err)
	}
	Invalidate("ci")
	if _, err := ac.Authorized(request("ci", "pw"), pushAccess("old/repo")); err == nil {
		t.Fatal("old repository authorized after cache invalidation")
	}
	if _, err := ac.Authorized(request("ci", "pw"), pushAccess("new/repo")); err != nil {
		t.Fatalf("selected repository denied after cache invalidation: %v", err)
	}
}

func TestSystemCredential(t *testing.T) {
	ac, _ := testController(t)
	u, p := SystemCredential()
	grant, err := ac.Authorized(request(u, p), pushAccess("any"),
		auth.Access{Resource: auth.Resource{Type: "registry", Name: "catalog"}, Action: "*"})
	if err != nil {
		t.Fatalf("system credential denied: %v", err)
	}
	if grant.User.Name != u {
		t.Fatalf("grant user = %q", grant.User.Name)
	}
}

func TestPullIsAlwaysGranted(t *testing.T) {
	ac, s := testController(t)
	addCredential(t, s, "pusher", "pw", false, true)

	// CreateCredential normalizes every secret to pull-enabled.
	if _, err := ac.Authorized(request("pusher", "pw"), pullAccess("a"), pushAccess("a")); err != nil {
		t.Fatalf("push denied for push-only account: %v", err)
	}
	// Catalog listing is pull access and is therefore also granted.
	if _, err := ac.Authorized(request("pusher", "pw"),
		auth.Access{Resource: auth.Resource{Type: "registry", Name: "catalog"}, Action: "*"}); err != nil {
		t.Fatalf("catalog denied: %v", err)
	}
}

func TestLegacyAuthNameStillWorks(t *testing.T) {
	for _, name := range []string{"kremistry", "dotgan"} {
		if _, err := auth.GetAccessController(name, map[string]any{}); err == nil || !strings.Contains(err.Error(), "realm") {
			t.Errorf("auth %q must be registered and ask for a realm, got %v", name, err)
		}
	}
}
