package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
	"github.com/sirupsen/logrus"
	"golang.org/x/oauth2"

	"github.com/distribution/distribution/v3/console/session"
	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/internal/legacyenv"
)

// Single sign-on through an OpenID Connect provider such as authentik. It is
// off until the issuer, client and console URL are all set. The console keeps
// its own sessions and roles; the provider only proves who is signing in.
const (
	EnvConsoleURL          = "KREMISTRY_CONSOLE_URL"
	EnvOIDCIssuer          = "KREMISTRY_OIDC_ISSUER"
	EnvOIDCClientID        = "KREMISTRY_OIDC_CLIENT_ID"
	EnvOIDCClientSecret    = "KREMISTRY_OIDC_CLIENT_SECRET"
	EnvOIDCName            = "KREMISTRY_OIDC_NAME"
	EnvOIDCAdminGroups     = "KREMISTRY_OIDC_ADMIN_GROUPS"
	EnvOIDCDeveloperGroups = "KREMISTRY_OIDC_DEVELOPER_GROUPS"

	oidcCallbackPath = "/api/auth/oidc/callback"
	oidcLoginPath    = "/api/auth/oidc/login"
	oidcFlowCookie   = "kremistry_oidc"
	oidcFlowTTL      = 10 * time.Minute
	oidcFlowAudience = "kremistry-oidc-flow"
	oidcHTTPTimeout  = 10 * time.Second
)

// Codes the sign-in page turns into a message (?sso=<code>).
const (
	ssoUnavailable   = "unavailable"
	ssoExpired       = "expired"
	ssoFailed        = "failed"
	ssoDenied        = "denied"
	ssoUsernameTaken = "username-taken"
	ssoIdentityTaken = "identity-taken"
	ssoLinked        = "linked"
)

type oidcConfig struct {
	Issuer, ClientID, ClientSecret string
	Name                           string
	ConsoleURL                     *url.URL
	AdminGroups, DeveloperGroups   []string
}

// oidcConfigFromEnv returns nil when single sign-on is not configured.
func oidcConfigFromEnv() (*oidcConfig, error) {
	issuer := legacyenv.Getenv(EnvOIDCIssuer)
	if issuer == "" {
		return nil, nil
	}
	c := &oidcConfig{
		Issuer:          issuer,
		ClientID:        legacyenv.Getenv(EnvOIDCClientID),
		ClientSecret:    legacyenv.Getenv(EnvOIDCClientSecret),
		Name:            legacyenv.Getenv(EnvOIDCName),
		AdminGroups:     splitList(legacyenv.Getenv(EnvOIDCAdminGroups)),
		DeveloperGroups: splitList(legacyenv.Getenv(EnvOIDCDeveloperGroups)),
	}
	if c.Name == "" {
		c.Name = "SSO"
	}
	if c.ClientID == "" || c.ClientSecret == "" {
		return nil, fmt.Errorf("%s and %s are required with %s", EnvOIDCClientID, EnvOIDCClientSecret, EnvOIDCIssuer)
	}
	base, err := url.Parse(legacyenv.Getenv(EnvConsoleURL))
	if err != nil || base.Host == "" || (base.Scheme != "https" && base.Scheme != "http") {
		return nil, fmt.Errorf("%s must be the address people open the console at, such as https://registry.example.com", EnvConsoleURL)
	}
	c.ConsoleURL = &url.URL{Scheme: base.Scheme, Host: base.Host}
	return c, nil
}

func splitList(raw string) []string {
	var out []string
	for _, item := range strings.Split(raw, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func (c *oidcConfig) url(path string) string {
	u := *c.ConsoleURL
	u.Path = path
	return u.String()
}

// roleFor maps provider groups to a console role; ok is false when no group
// gives access.
func (c *oidcConfig) roleFor(groups []string) (role store.Role, ok bool) {
	in := func(allowed []string) bool {
		return slices.ContainsFunc(groups, func(g string) bool { return slices.Contains(allowed, g) })
	}
	switch {
	case in(c.AdminGroups):
		return store.RoleAdmin, true
	case in(c.DeveloperGroups):
		return store.RoleDeveloper, true
	}
	return "", false
}

type oidcAuth struct {
	config *oidcConfig
	key    []byte // signs the flow cookie

	mu       sync.Mutex
	provider *oidc.Provider
}

// newOIDCAuth never fails the start of the registry: a broken configuration
// is logged and single sign-on stays off, so password sign-in keeps working.
func newOIDCAuth(sm *session.Manager) *oidcAuth {
	config, err := oidcConfigFromEnv()
	if err != nil {
		logrus.Errorf("kremistry console: single sign-on is off: %v", err)
	}
	if config == nil {
		return nil
	}
	return &oidcAuth{config: config, key: sm.DeriveKey(oidcFlowAudience)}
}

// client discovers the provider on first use and remembers it once it answers.
func (a *oidcAuth) client() (*oauth2.Config, *oidc.Provider, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.provider == nil {
		// The provider keeps this context to refresh its signing keys later,
		// so the limit sits on the HTTP client instead of the context.
		ctx := oidc.ClientContext(context.Background(), &http.Client{Timeout: oidcHTTPTimeout})
		provider, err := oidc.NewProvider(ctx, a.config.Issuer)
		if err != nil {
			return nil, nil, err
		}
		a.provider = provider
	}
	return &oauth2.Config{
		ClientID:     a.config.ClientID,
		ClientSecret: a.config.ClientSecret,
		Endpoint:     a.provider.Endpoint(),
		RedirectURL:  a.config.url(oidcCallbackPath),
		Scopes:       []string{oidc.ScopeOpenID, "profile"},
	}, a.provider, nil
}

// oidcFlow is one sign-in in progress. It lives in a signed cookie, so only
// the browser that started the flow can finish it.
type oidcFlow struct {
	State    string `json:"state"`
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"`
	// LinkUser is set when a signed-in user connects the identity to their
	// account instead of signing in with it.
	LinkUser string `json:"linkUser,omitempty"`
	jwt.RegisteredClaims
}

func randomToken() string {
	var b [32]byte
	_, _ = rand.Read(b[:]) // never fails since Go 1.24
	return base64.RawURLEncoding.EncodeToString(b[:])
}

// begin stores a new flow in the browser and returns the provider's sign-in URL.
func (a *oidcAuth) begin(w http.ResponseWriter, linkUser string) (string, error) {
	client, _, err := a.client()
	if err != nil {
		return "", err
	}
	flow := oidcFlow{
		State: randomToken(), Nonce: randomToken(), Verifier: oauth2.GenerateVerifier(), LinkUser: linkUser,
		RegisteredClaims: jwt.RegisteredClaims{
			Audience:  jwt.ClaimStrings{oidcFlowAudience},
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(oidcFlowTTL)),
		},
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, flow).SignedString(a.key)
	if err != nil {
		return "", err
	}
	a.setFlowCookie(w, signed, int(oidcFlowTTL/time.Second))
	return client.AuthCodeURL(flow.State, oidc.Nonce(flow.Nonce), oauth2.S256ChallengeOption(flow.Verifier)), nil
}

func (a *oidcAuth) setFlowCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: oidcFlowCookie, Value: value, Path: oidcCallbackPath, MaxAge: maxAge,
		HttpOnly: true, Secure: a.config.ConsoleURL.Scheme == "https", SameSite: http.SameSiteLaxMode,
	})
}

func (a *oidcAuth) flowFrom(r *http.Request) (*oidcFlow, error) {
	cookie, err := r.Cookie(oidcFlowCookie)
	if err != nil {
		return nil, err
	}
	flow := &oidcFlow{}
	_, err = jwt.ParseWithClaims(cookie.Value, flow, func(*jwt.Token) (any, error) { return a.key, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithAudience(oidcFlowAudience), jwt.WithExpirationRequired())
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare([]byte(flow.State), []byte(r.URL.Query().Get("state"))) != 1 {
		return nil, errors.New("state does not match")
	}
	return flow, nil
}

// oidcIdentity is what the console reads from a verified ID token.
type oidcIdentity struct {
	Issuer   string   `json:"-"`
	Subject  string   `json:"-"`
	Username string   `json:"preferred_username"`
	Name     string   `json:"name"`
	Groups   []string `json:"groups"`
}

func (a *oidcAuth) redeem(ctx context.Context, flow *oidcFlow, code string) (*oidcIdentity, error) {
	client, provider, err := a.client()
	if err != nil {
		return nil, err
	}
	ctx = oidc.ClientContext(ctx, &http.Client{Timeout: oidcHTTPTimeout})
	token, err := client.Exchange(ctx, code, oauth2.VerifierOption(flow.Verifier))
	if err != nil {
		return nil, fmt.Errorf("exchange code: %w", err)
	}
	raw, _ := token.Extra("id_token").(string)
	idToken, err := provider.Verifier(&oidc.Config{ClientID: a.config.ClientID}).Verify(ctx, raw)
	if err != nil {
		return nil, fmt.Errorf("verify id token: %w", err)
	}
	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(flow.Nonce)) != 1 {
		return nil, errors.New("nonce does not match")
	}
	identity := &oidcIdentity{}
	if err := idToken.Claims(identity); err != nil {
		return nil, fmt.Errorf("read claims: %w", err)
	}
	identity.Issuer, identity.Subject = idToken.Issuer, idToken.Subject
	return identity, nil
}

// handleAuthMethods tells the sign-in page which ways in there are.
func (h *Handler) handleAuthMethods(w http.ResponseWriter, r *http.Request) {
	name := ""
	if h.oidc != nil {
		name = h.oidc.config.Name
	}
	writeJSON(w, http.StatusOK, map[string]string{"sso": name})
}

func (h *Handler) handleOIDCLogin(w http.ResponseWriter, r *http.Request) {
	if h.oidc == nil {
		writeError(w, http.StatusNotFound, "single sign-on is not configured")
		return
	}
	// The provider sends people back to the console URL. Someone who opened
	// the console at another address has to start there, or the flow cookie
	// would belong to the wrong host.
	if !strings.EqualFold(r.Host, h.oidc.config.ConsoleURL.Host) {
		http.Redirect(w, r, h.oidc.config.url(oidcLoginPath), http.StatusFound)
		return
	}
	target, err := h.oidc.begin(w, "")
	if err != nil {
		logrus.Warnf("kremistry console: single sign-on: %v", err)
		h.finishSSO(w, r, "/", ssoUnavailable)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, target, http.StatusFound)
}

// handleOIDCLink starts connecting an identity to the signed-in account. It
// is a POST so another site cannot start it.
func (h *Handler) handleOIDCLink(w http.ResponseWriter, r *http.Request) {
	if h.oidc == nil {
		writeError(w, http.StatusNotFound, "single sign-on is not configured")
		return
	}
	if !strings.EqualFold(r.Host, h.oidc.config.ConsoleURL.Host) {
		writeError(w, http.StatusConflict, "open the console at "+h.oidc.config.url("")+" to connect your account")
		return
	}
	target, err := h.oidc.begin(w, principalFrom(r).User.ID)
	if err != nil {
		logrus.Warnf("kremistry console: single sign-on: %v", err)
		writeError(w, http.StatusBadGateway, h.oidc.config.Name+" did not answer; try again shortly")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": target})
}

func (h *Handler) handleOIDCUnlink(w http.ResponseWriter, r *http.Request) {
	user := principalFrom(r).User
	if user.PasswordHash == "" {
		writeError(w, http.StatusConflict, "this account has no password, so single sign-on is its only way in")
		return
	}
	if err := h.store.UnlinkIdentities(r.Context(), user.ID); err != nil {
		writeStoreError(w, err)
		return
	}
	h.sessions.InvalidateUser(user.ID)
	h.recordAudit(r, "", "sso_unlink", "", "success", "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) finishSSO(w http.ResponseWriter, r *http.Request, path, code string) {
	if code != "" {
		path += "?sso=" + code
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, path, http.StatusFound)
}

func (h *Handler) handleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	if h.oidc == nil {
		writeError(w, http.StatusNotFound, "single sign-on is not configured")
		return
	}
	flow, err := h.oidc.flowFrom(r)
	h.oidc.setFlowCookie(w, "", -1) // one use
	if err != nil {
		h.finishSSO(w, r, "/", ssoExpired)
		return
	}
	fail := func(actor, code string, err error) {
		logrus.Warnf("kremistry console: single sign-on refused (%s): %v", code, err)
		h.recordAudit(r, actor, "login", "", "failure", "sso "+code)
		h.finishSSO(w, r, "/", code)
	}
	if reason := r.URL.Query().Get("error"); reason != "" {
		fail("", ssoDenied, fmt.Errorf("provider answered %q", reason))
		return
	}
	identity, err := h.oidc.redeem(r.Context(), flow, r.URL.Query().Get("code"))
	if err != nil {
		fail("", ssoFailed, err)
		return
	}
	if flow.LinkUser != "" {
		h.finishLink(w, r, flow.LinkUser, identity)
		return
	}
	user, code, err := h.userForIdentity(r.Context(), identity)
	if err != nil {
		fail(identity.Username, code, err)
		return
	}
	p, token, err := h.sessions.Open(r.Context(), user, r.UserAgent(), clientIP(r))
	if err != nil {
		fail(user.Username, ssoFailed, err)
		return
	}
	h.recordAudit(r, p.User.Username, "login", "", "success", "sso")
	setSessionCookie(w, r, token)
	h.finishSSO(w, r, "/", "")
}

func (h *Handler) finishLink(w http.ResponseWriter, r *http.Request, userID string, identity *oidcIdentity) {
	// The person who started linking must still be the one signed in.
	cookie, err := r.Cookie(CookieName)
	if err != nil {
		h.finishSSO(w, r, "/", ssoExpired)
		return
	}
	p, err := h.sessions.Verify(r.Context(), cookie.Value)
	if err != nil || p.User.ID != userID {
		h.finishSSO(w, r, "/", ssoExpired)
		return
	}
	code, outcome := ssoLinked, "success"
	if err := h.store.LinkIdentity(r.Context(), userID, identity.Issuer, identity.Subject); err != nil {
		code, outcome = ssoFailed, "failure"
		if errors.Is(err, store.ErrIdentityTaken) {
			code = ssoIdentityTaken
		}
		logrus.Warnf("kremistry console: link identity: %v", err)
	}
	h.sessions.InvalidateUser(userID)
	h.recordAudit(r, p.User.Username, "sso_link", "", outcome, "")
	h.finishSSO(w, r, "/", code)
}

var usernameUnsafe = regexp.MustCompile(`[^a-z0-9._-]+`)

// userForIdentity finds or creates the account for a verified identity.
//
// An account with a password was made in the console, so its role stays what
// an admin set there. An account made here follows the provider's groups on
// every sign-in, and loses its sessions once no group gives access.
// A username that already exists is never taken over: its owner signs in with
// the password and connects the identity from the account window.
func (h *Handler) userForIdentity(ctx context.Context, identity *oidcIdentity) (*store.ConsoleUser, string, error) {
	role, allowed := h.oidc.config.roleFor(identity.Groups)
	user, err := h.store.GetUserByIdentity(ctx, identity.Issuer, identity.Subject)
	if err == nil {
		if user.PasswordHash != "" {
			return user, "", nil
		}
		if !allowed {
			_ = h.sessions.RevokeUserSessions(ctx, user.ID, "")
			return nil, ssoDenied, fmt.Errorf("%s is in no group with access", user.Username)
		}
		if user.Role != role {
			if err := h.store.UpdateUserRole(ctx, user.ID, role); err != nil {
				return nil, ssoFailed, fmt.Errorf("update role: %w", err)
			}
			h.sessions.InvalidateUser(user.ID)
			user.Role = role
		}
		return user, "", nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, ssoFailed, err
	}
	if !allowed {
		return nil, ssoDenied, fmt.Errorf("%s is in no group with access", identity.Username)
	}

	username := usernameUnsafe.ReplaceAllString(strings.ToLower(strings.TrimSpace(identity.Username)), "-")
	if !usernamePattern.MatchString(username) {
		return nil, ssoFailed, fmt.Errorf("username %q cannot be used", identity.Username)
	}
	for _, lookup := range []func() error{
		func() error { _, err := h.store.GetUserByUsername(ctx, username); return err },
		func() error { _, err := h.store.GetCredentialByUsername(ctx, username); return err },
	} {
		if err := lookup(); err == nil {
			return nil, ssoUsernameTaken, fmt.Errorf("username %q already exists", username)
		} else if !errors.Is(err, store.ErrNotFound) {
			return nil, ssoFailed, err
		}
	}
	user = &store.ConsoleUser{Username: username, DisplayName: identity.Name, Role: role}
	if err := h.store.CreateUserWithIdentity(ctx, user, identity.Issuer, identity.Subject); err != nil {
		return nil, ssoFailed, fmt.Errorf("create user: %w", err)
	}
	return user, "", nil
}
