package dotgan

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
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

func TestPushOnlyAccount(t *testing.T) {
	ac, s := testController(t)
	addCredential(t, s, "pusher", "pw", false, true)

	// docker push requests pull+push together — push implies repo pull.
	if _, err := ac.Authorized(request("pusher", "pw"), pullAccess("a"), pushAccess("a")); err != nil {
		t.Fatalf("push denied for push-only account: %v", err)
	}
	// catalog listing still requires the pull grant
	if _, err := ac.Authorized(request("pusher", "pw"),
		auth.Access{Resource: auth.Resource{Type: "registry", Name: "catalog"}, Action: "*"}); err == nil {
		t.Fatal("catalog authorized for push-only account")
	}
}
