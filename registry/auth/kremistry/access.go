// Package kremistry is a basic-auth access controller backed by the console
// database (postgres or sqlite via console/store). It replaces the deprecated
// htpasswd backend: credentials are managed in the console UI and take effect
// immediately, without registry restarts or file reloads.
//
// This authentication method MUST be used under TLS, as a simple token-replay
// attack is possible.
package kremistry

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/distribution/distribution/v3/internal/dcontext"
	"github.com/distribution/distribution/v3/registry/auth"
	"github.com/sirupsen/logrus"

	"github.com/distribution/distribution/v3/console/store"
)

func init() {
	// "dotgan" is the name configs used before the project was renamed.
	for _, name := range []string{"kremistry", "dotgan"} {
		if err := auth.Register(name, auth.InitFunc(newAccessController)); err != nil {
			logrus.Errorf("failed to register %s auth: %v", name, err)
		}
	}
	// htpasswd is removed in this fork. Registering a failing stub turns an
	// unhelpful "no access controller registered" into a migration hint.
	if err := auth.Register("htpasswd", auth.InitFunc(func(map[string]any) (auth.AccessController, error) {
		return nil, fmt.Errorf("htpasswd auth is deprecated in kremistry-registry: " +
			"switch config to `auth: kremistry: {realm: ...}` and manage secrets in the console UI")
	})); err != nil {
		logrus.Errorf("failed to register htpasswd deprecation stub: %v", err)
	}
}

// perm is a credential's effective registry permissions. Pull is universal
// after authentication. Push/delete may be denied, universal, or limited to
// an exact repository allowlist.
type perm struct {
	pullScope        store.PushScope
	pullRepositories map[string]struct{}
	pushScope        store.PushScope
	pushRepositories map[string]struct{}
	expiresAt        *time.Time
	robot            bool
}

func (p perm) expired(at time.Time) bool { return p.expiresAt != nil && !at.Before(*p.expiresAt) }

func (p perm) canPull(repository string) bool {
	switch p.pullScope {
	case store.PushScopeAll:
		return true
	case store.PushScopeSelected:
		_, allowed := p.pullRepositories[repository]
		return allowed
	default:
		return false
	}
}

func (p perm) canPush(repository string) bool {
	switch p.pushScope {
	case store.PushScopeAll:
		return true
	case store.PushScopeSelected:
		_, allowed := p.pushRepositories[repository]
		return allowed
	default:
		return false
	}
}

type accessController struct {
	realm    string
	store    *store.Store
	cache    *verifyCache
	activity *activityDedup
	proxies  []netip.Prefix
}

var _ auth.AccessController = &accessController{}

func newAccessController(options map[string]any) (auth.AccessController, error) {
	realm, present := options["realm"]
	if _, ok := realm.(string); !present || !ok {
		return nil, fmt.Errorf(`"realm" must be set for kremistry access controller`)
	}

	s, err := store.Default()
	if err != nil {
		return nil, fmt.Errorf("kremistry access controller: %w", err)
	}

	proxies, err := trustedProxies()
	if err != nil {
		return nil, fmt.Errorf("kremistry access controller: %w", err)
	}

	return &accessController{
		realm:    realm.(string),
		store:    s,
		cache:    newVerifyCache(verifyCacheTTL),
		activity: newActivityDedup(activityDedupTTL),
		proxies:  proxies,
	}, nil
}

func (ac *accessController) Authorized(req *http.Request, accessRecords ...auth.Access) (*auth.Grant, error) {
	username, password, ok := req.BasicAuth()
	if !ok {
		if req.Header.Get("Authorization") == "" {
			if grant := ac.authorizeTrustedIP(req, accessRecords); grant != nil {
				return grant, nil
			}
		}
		return nil, &challenge{realm: ac.realm, err: auth.ErrInvalidCredential}
	}

	// In-memory system credential used by the console to call /v2/ over
	// loopback. Never stored, never listed, never logged.
	if su, sp := SystemCredential(); subtle.ConstantTimeCompare([]byte(username), []byte(su)) == 1 &&
		subtle.ConstantTimeCompare([]byte(password), []byte(sp)) == 1 {
		return &auth.Grant{User: auth.UserInfo{Name: username}}, nil
	}

	p, err := ac.authenticate(req.Context(), username, password)
	if err != nil {
		return nil, &challenge{realm: ac.realm, err: err}
	}

	// Authorization: pull is universal for every valid credential. Push and
	// delete are checked against the target repository's exact canonical name.
	// Docker push needs pull access mid-flow (layer HEADs and cross-repo mounts),
	// so repository pull remains allowed even for a selected push credential.
	// Catalog listing stays pull-only. Insufficient access surfaces as a 401
	// challenge (the AccessController contract has no 403 pathway).
	for _, access := range accessRecords {
		var allowed bool
		switch {
		case access.Type == "repository" && access.Action == "pull":
			allowed = p.canPull(access.Name)
		case access.Type == "repository": // push, delete
			allowed = p.canPush(access.Name)
		case access.Type == "registry": // catalog listing
			allowed = p.pullScope == store.PushScopeAll
		default:
			allowed = false
		}
		if !allowed {
			return nil, &challenge{
				realm: ac.realm,
				err:   fmt.Errorf("%w: %s access denied for %q", auth.ErrAuthenticationFailure, access.Action, username),
			}
		}
	}

	// Activity log: registry pull/push per image (manifest requests only —
	// blob traffic would flood the log).
	ac.logActivity(req, username, requestIP(req))

	return &auth.Grant{User: auth.UserInfo{Name: username}}, nil
}

// authorizeTrustedIP grants pull and push to a request without credentials
// from a trusted push network. Push needs pull mid-flow (layer HEADs and
// cross-repo mounts). Delete and catalog listing still require a credential.
// It returns nil when the request must be challenged as usual.
//
// The bare /v2/ probe has no access records and is granted too: docker reads
// the 401 there as "login required" and would never attempt the push.
func (ac *accessController) authorizeTrustedIP(req *http.Request, accessRecords []auth.Access) *auth.Grant {
	for _, access := range accessRecords {
		if access.Type != "repository" || (access.Action != "pull" && access.Action != "push") {
			return nil
		}
	}
	addr, err := resolveClientIP(req, ac.proxies)
	if err != nil {
		dcontext.GetLogger(req.Context()).Debugf("kremistry: trusted ip check skipped: %v", err)
		return nil
	}
	trusted, err := ac.store.IsTrustedPushIP(req.Context(), addr)
	if err != nil {
		dcontext.GetLogger(req.Context()).Warnf("kremistry: trusted ip lookup: %v", err)
		return nil
	}
	if !trusted {
		return nil
	}
	name := "ip:" + addr.String()
	ac.logActivity(req, name, addr.String())
	return &auth.Grant{User: auth.UserInfo{Name: name}}
}

// manifestPath matches /v2/<name>/manifests/<reference>.
var manifestPath = regexp.MustCompile(`^/v2/(.+)/manifests/([^/]+)$`)

// logActivity records one pull/push entry per image reference. docker issues
// several authenticated requests per operation, so entries are deduplicated
// over a short window and only manifest requests count.
func (ac *accessController) logActivity(r *http.Request, username, ip string) {
	var action string
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		action = "pull"
	case http.MethodPut:
		action = "push"
	default:
		return
	}
	m := manifestPath.FindStringSubmatch(r.URL.Path)
	if m == nil {
		return
	}
	ref := m[2]
	if strings.HasPrefix(ref, "sha256:") {
		ref = ref[:19] // sha256: + 12 digits
	}
	detail := ref
	if !ac.activity.shouldLog(username, action, m[1]+":"+detail) {
		return
	}
	ac.store.AuditEvent(store.AuditLog{
		Source: store.AuditSourceRegistry, Actor: username, Action: action, Detail: detail,
		TargetRepository: m[1], Outcome: "success", IP: ip,
	})
}

// requestIP extracts the client address, honoring X-Forwarded-For.
func requestIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if i := strings.IndexByte(xff, ','); i >= 0 {
			return strings.TrimSpace(xff[:i])
		}
		return strings.TrimSpace(xff)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// authenticate verifies username/password and returns the credential's
// permissions. Successful verifications are cached to keep bcrypt off the hot
// path (docker sends credentials on every request).
func (ac *accessController) authenticate(ctx context.Context, username, password string) (perm, error) {
	if p, ok := ac.cache.get(username, password); ok {
		if p.expired(time.Now().UTC()) {
			ac.cache.invalidate(username)
			if p.robot && ac.activity.shouldLog(username, "robot_expired", "") {
				ac.store.AuditEvent(store.AuditLog{Source: store.AuditSourceRegistry, Actor: username, Action: "robot_expired", Outcome: "denied"})
			}
			return perm{}, auth.ErrAuthenticationFailure
		}
		return p, nil
	}

	cred, err := ac.store.GetCredentialByUsername(ctx, username)
	if err != nil {
		if err == store.ErrNotFound {
			return ac.authenticateOperator(ctx, username, password)
		}
		return perm{}, fmt.Errorf("kremistry: credential lookup: %w", err)
	}
	if cred.Disabled() || cred.Expired(time.Now().UTC()) {
		if cred.CredentialType == "robot" && cred.Expired(time.Now().UTC()) && ac.activity.shouldLog(username, "robot_expired", "") {
			ac.store.AuditEvent(store.AuditLog{Source: store.AuditSourceRegistry, Actor: username, Action: "robot_expired", Outcome: "denied"})
		}
		return perm{}, auth.ErrAuthenticationFailure
	}
	if err := bcrypt.CompareHashAndPassword([]byte(cred.PasswordHash), []byte(password)); err != nil {
		return perm{}, auth.ErrAuthenticationFailure
	}

	p := perm{
		pullScope:        cred.PullScope,
		pullRepositories: make(map[string]struct{}, len(cred.PullRepositories)),
		pushScope:        cred.PushScope,
		pushRepositories: make(map[string]struct{}, len(cred.PushRepositories)),
		expiresAt:        cred.ExpiresAt,
		robot:            cred.CredentialType == "robot",
	}
	for _, repository := range cred.PullRepositories {
		p.pullRepositories[repository] = struct{}{}
	}
	for _, repository := range cred.PushRepositories {
		p.pushRepositories[repository] = struct{}{}
	}
	ac.cache.put(username, password, p)

	// Record usage off the request path.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := ac.store.TouchCredentialLastUsed(ctx, username, time.Now().UTC()); err != nil {
			dcontext.GetLogger(ctx).Warnf("kremistry: touch last_used_at for %q: %v", username, err)
		}
	}()

	return p, nil
}

func (ac *accessController) authenticateOperator(ctx context.Context, username, password string) (perm, error) {
	user, err := ac.store.GetUserByUsername(ctx, username)
	if err != nil {
		if err == store.ErrNotFound {
			_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
			return perm{}, auth.ErrAuthenticationFailure
		}
		return perm{}, fmt.Errorf("kremistry: operator lookup: %w", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return perm{}, auth.ErrAuthenticationFailure
	}
	p := perm{pullScope: store.PushScopeAll, pullRepositories: map[string]struct{}{}, pushScope: store.PushScopeNone, pushRepositories: map[string]struct{}{}}
	if user.Role == store.RoleAdmin || user.Role == store.RoleDeveloper {
		p.pushScope = store.PushScopeAll
	}
	if !user.Role.Valid() {
		return perm{}, auth.ErrAuthenticationFailure
	}
	ac.cache.put(username, password, p)
	return p, nil
}

// dummyHash is compared against when the user is unknown, so response timing
// does not reveal whether a username exists.
var dummyHash = func() []byte {
	h, err := bcrypt.GenerateFromPassword([]byte("kremistry-dummy-password"), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	return h
}()

// challenge implements the auth.Challenge interface.
type challenge struct {
	realm string
	err   error
}

var _ auth.Challenge = challenge{}

// SetHeaders sets the basic challenge header on the response.
func (ch challenge) SetHeaders(r *http.Request, w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", fmt.Sprintf("Basic realm=%q", ch.realm))
}

func (ch challenge) Error() string {
	return fmt.Sprintf("basic authentication challenge for realm %q: %s", ch.realm, ch.err)
}
