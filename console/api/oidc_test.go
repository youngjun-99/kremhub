package api

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/distribution/distribution/v3/console/store"
)

// fakeIDP is an OpenID Connect provider that signs in whoever claims says.
type fakeIDP struct {
	*httptest.Server
	key       *rsa.PrivateKey
	claims    jwt.MapClaims
	challenge string // code_challenge of the last authorization request
	nonce     string
}

func newFakeIDP(t *testing.T) *fakeIDP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	idp := &fakeIDP{key: key}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": idp.URL, "authorization_endpoint": idp.URL + "/authorize", "token_endpoint": idp.URL + "/token",
			"jwks_uri": idp.URL + "/jwks", "id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		b64 := base64.RawURLEncoding.EncodeToString
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "test",
			"n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if jwtChallenge(r.Form.Get("code_verifier")) != idp.challenge {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		claims := jwt.MapClaims{
			"iss": idp.URL, "aud": "console", "nonce": idp.nonce,
			"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
		}
		for k, v := range idp.claims {
			claims[k] = v
		}
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		token.Header["kid"] = "test"
		signed, err := token.SignedString(key)
		if err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "x", "token_type": "Bearer", "id_token": signed})
	})
	idp.Server = httptest.NewServer(mux)
	t.Cleanup(idp.Close)
	return idp
}

func jwtChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func oidcHandler(t *testing.T) (*Handler, *store.Store, *fakeIDP) {
	t.Helper()
	idp := newFakeIDP(t)
	t.Setenv(EnvOIDCIssuer, idp.URL)
	t.Setenv(EnvOIDCClientID, "console")
	t.Setenv(EnvOIDCClientSecret, "secret")
	t.Setenv(EnvOIDCName, "authentik")
	t.Setenv(EnvConsoleURL, "https://console.test/")
	t.Setenv(EnvOIDCAdminGroups, "authentik Admins")
	t.Setenv(EnvOIDCDeveloperGroups, "developers, contractors")
	h, s := securityHandler(t)
	if h.oidc == nil {
		t.Fatal("single sign-on is off")
	}
	return h, s, idp
}

func do(h *Handler, method, target string, cookies ...*http.Cookie) *http.Response {
	r := httptest.NewRequest(method, target, nil)
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Result()
}

func cookieNamed(res *http.Response, name string) *http.Cookie {
	for _, c := range res.Cookies() {
		if c.Name == name && c.MaxAge >= 0 {
			return c
		}
	}
	return nil
}

// authorize plays the provider's part: it reads the authorization URL and
// returns the state to send back.
func (idp *fakeIDP) authorize(t *testing.T, location string) string {
	t.Helper()
	u, err := url.Parse(location)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if !strings.HasPrefix(location, idp.URL+"/authorize") || q.Get("code_challenge_method") != "S256" ||
		q.Get("redirect_uri") != "https://console.test/api/auth/oidc/callback" {
		t.Fatalf("authorization url = %s", location)
	}
	idp.challenge, idp.nonce = q.Get("code_challenge"), q.Get("nonce")
	return q.Get("state")
}

func signIn(t *testing.T, h *Handler, idp *fakeIDP) *http.Response {
	t.Helper()
	res := do(h, "GET", "https://console.test/api/auth/oidc/login")
	state := idp.authorize(t, res.Header.Get("Location"))
	return do(h, "GET", "https://console.test/api/auth/oidc/callback?code=c&state="+state, cookieNamed(res, oidcFlowCookie))
}

func wantRefused(t *testing.T, res *http.Response, code string) {
	t.Helper()
	if got := res.Header.Get("Location"); got != "/?sso="+code {
		t.Fatalf("location = %q, want sso=%s", got, code)
	}
	if cookieNamed(res, CookieName) != nil {
		t.Fatal("a refused sign-in opened a session")
	}
}

func TestOIDCCreatesAccountAndFollowsGroups(t *testing.T) {
	h, s, idp := oidcHandler(t)
	createTestUser(t, s, "local-admin", store.RoleAdmin)
	idp.claims = jwt.MapClaims{"sub": "u1", "preferred_username": "Eun Sol", "name": "노은솔", "groups": []string{"authentik Admins"}}

	res := signIn(t, h, idp)
	cookie := cookieNamed(res, CookieName)
	if res.Header.Get("Location") != "/" || cookie == nil || !cookie.HttpOnly {
		t.Fatalf("location = %q cookie = %v", res.Header.Get("Location"), cookie)
	}
	user, err := s.GetUserByUsername(context.Background(), "eun-sol")
	if err != nil {
		t.Fatal(err)
	}
	if user.Role != store.RoleAdmin || !user.SSO || user.PasswordHash != "" || user.DisplayName != "노은솔" {
		t.Fatalf("user = %+v", user)
	}
	// no password means no password sign-in
	if _, _, err := h.sessions.Login(context.Background(), "eun-sol", "", "", ""); err == nil {
		t.Fatal("signed in with an empty password")
	}

	idp.claims["groups"] = []string{"contractors"}
	signIn(t, h, idp)
	if user, _ = s.GetUser(context.Background(), user.ID); user.Role != store.RoleDeveloper {
		t.Fatalf("role = %s, want developer", user.Role)
	}

	idp.claims["groups"] = []string{"someone else"}
	wantRefused(t, signIn(t, h, idp), ssoDenied)
	if res := do(h, "GET", "https://console.test/api/auth/me", cookie); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("session survived losing access: %d", res.StatusCode)
	}
}

func TestOIDCRefusesUnknownGroupsAndTakenNames(t *testing.T) {
	h, s, idp := oidcHandler(t)
	createTestUser(t, s, "yj.ro", store.RoleAdmin)

	idp.claims = jwt.MapClaims{"sub": "u1", "preferred_username": "guest"}
	wantRefused(t, signIn(t, h, idp), ssoDenied)
	if n, _ := s.CountUsers(context.Background()); n != 1 {
		t.Fatalf("users = %d, want 1", n)
	}

	idp.claims = jwt.MapClaims{"sub": "u2", "preferred_username": "yj.ro", "groups": []string{"authentik Admins"}}
	wantRefused(t, signIn(t, h, idp), ssoUsernameTaken)
}

func TestOIDCChecksStateNonceAndAudience(t *testing.T) {
	h, _, idp := oidcHandler(t)
	idp.claims = jwt.MapClaims{"sub": "u1", "preferred_username": "dev", "groups": []string{"developers"}}
	const callback = "https://console.test/api/auth/oidc/callback?code=c&state="

	res := do(h, "GET", "https://console.test/api/auth/oidc/login")
	state, flow := idp.authorize(t, res.Header.Get("Location")), cookieNamed(res, oidcFlowCookie)
	wantRefused(t, do(h, "GET", callback+state), ssoExpired)
	wantRefused(t, do(h, "GET", callback+"other", flow), ssoExpired)

	idp.nonce = "replayed"
	wantRefused(t, do(h, "GET", callback+state, flow), ssoFailed)

	idp.claims["aud"] = "another-app"
	wantRefused(t, signIn(t, h, idp), ssoFailed)

	// the flow cookie is not a session
	res = do(h, "GET", "https://console.test/api/auth/me", &http.Cookie{Name: CookieName, Value: flow.Value})
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("flow token accepted as a session: %d", res.StatusCode)
	}
}

func TestOIDCStartsAtTheConsoleURL(t *testing.T) {
	h, _, _ := oidcHandler(t)
	res := do(h, "GET", "http://10.1.0.11:55001/api/auth/oidc/login")
	if got := res.Header.Get("Location"); got != "https://console.test/api/auth/oidc/login" {
		t.Fatalf("location = %q", got)
	}
}

func TestOIDCLinksAPasswordAccount(t *testing.T) {
	h, s, idp := oidcHandler(t)
	ctx := context.Background()
	owner := createTestUser(t, s, "yj.ro", store.RoleAdmin)
	other := createTestUser(t, s, "other", store.RoleAdmin)
	cookieFor := func(u *store.ConsoleUser) *http.Cookie {
		_, token, err := h.sessions.Open(ctx, u, "test", "127.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		return &http.Cookie{Name: CookieName, Value: token}
	}
	idp.claims = jwt.MapClaims{"sub": "u1", "preferred_username": "yj.ro"}
	link := func(starter, finisher *http.Cookie) string {
		res := do(h, "POST", "https://console.test/api/auth/oidc/link", starter)
		var body struct{ URL string }
		if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		state := idp.authorize(t, body.URL)
		return do(h, "GET", "https://console.test/api/auth/oidc/callback?code=c&state="+state,
			cookieNamed(res, oidcFlowCookie), finisher).Header.Get("Location")
	}
	ownerCookie, otherCookie := cookieFor(owner), cookieFor(other)
	if got := link(ownerCookie, otherCookie); got != "/?sso="+ssoExpired {
		t.Fatalf("another user finished the link: %q", got)
	}
	if got := link(ownerCookie, ownerCookie); got != "/?sso="+ssoLinked {
		t.Fatalf("location = %q", got)
	}
	if got := link(otherCookie, otherCookie); got != "/?sso="+ssoIdentityTaken {
		t.Fatalf("location = %q", got)
	}

	// no group is needed, and the console role stays
	if cookieNamed(signIn(t, h, idp), CookieName) == nil {
		t.Fatal("linked account could not sign in")
	}
	if u, _ := s.GetUser(ctx, owner.ID); u.Role != store.RoleAdmin || !u.SSO {
		t.Fatalf("user = %+v", u)
	}

	if res := do(h, "DELETE", "https://console.test/api/auth/oidc/link", ownerCookie); res.StatusCode != http.StatusOK {
		t.Fatalf("unlink = %d", res.StatusCode)
	}
	wantRefused(t, signIn(t, h, idp), ssoDenied)
}

func TestOIDCIsOffWithoutCompleteConfiguration(t *testing.T) {
	t.Setenv(EnvOIDCIssuer, "https://idp.test/")
	h, _ := securityHandler(t)
	if h.oidc != nil {
		t.Fatal("single sign-on is on without a client")
	}
	if res := do(h, "GET", "https://console.test/api/auth/oidc/login"); res.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d", res.StatusCode)
	}
}
