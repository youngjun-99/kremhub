// Package dotgan is a basic-auth access controller backed by the console
// database (postgres or sqlite via console/store). It replaces the deprecated
// htpasswd backend: credentials are managed in the console UI and take effect
// immediately, without registry restarts or file reloads.
//
// This authentication method MUST be used under TLS, as a simple token-replay
// attack is possible.
package dotgan

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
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
	if err := auth.Register("dotgan", auth.InitFunc(newAccessController)); err != nil {
		logrus.Errorf("failed to register dotgan auth: %v", err)
	}
	// htpasswd is removed in this fork. Registering a failing stub turns an
	// unhelpful "no access controller registered" into a migration hint.
	if err := auth.Register("htpasswd", auth.InitFunc(func(map[string]any) (auth.AccessController, error) {
		return nil, fmt.Errorf("htpasswd auth is deprecated in dotgan-registry: " +
			"switch config to `auth: dotgan: {realm: ...}` and manage secrets in the console UI")
	})); err != nil {
		logrus.Errorf("failed to register htpasswd deprecation stub: %v", err)
	}
}

// perm is a credential's effective registry permissions. Pull is universal
// after authentication. Push/delete may be denied, universal, or limited to
// an exact repository allowlist.
type perm struct {
	pull             bool
	pushScope        store.PushScope
	pushRepositories map[string]struct{}
	expiresAt        *time.Time
}

func (p perm) expired(at time.Time) bool { return p.expiresAt != nil && !at.Before(*p.expiresAt) }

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
}

var _ auth.AccessController = &accessController{}

func newAccessController(options map[string]any) (auth.AccessController, error) {
	realm, present := options["realm"]
	if _, ok := realm.(string); !present || !ok {
		return nil, fmt.Errorf(`"realm" must be set for dotgan access controller`)
	}

	s, err := store.Default()
	if err != nil {
		return nil, fmt.Errorf("dotgan access controller: %w", err)
	}

	return &accessController{
		realm:    realm.(string),
		store:    s,
		cache:    newVerifyCache(verifyCacheTTL),
		activity: newActivityDedup(activityDedupTTL),
	}, nil
}

func (ac *accessController) Authorized(req *http.Request, accessRecords ...auth.Access) (*auth.Grant, error) {
	username, password, ok := req.BasicAuth()
	if !ok {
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
			allowed = p.pull
		case access.Type == "repository": // push, delete
			allowed = p.canPush(access.Name)
		case access.Type == "registry": // catalog listing
			allowed = p.pull
		default:
			allowed = true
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
	ac.logActivity(req, username)

	return &auth.Grant{User: auth.UserInfo{Name: username}}, nil
}

// manifestPath matches /v2/<name>/manifests/<reference>.
var manifestPath = regexp.MustCompile(`^/v2/(.+)/manifests/([^/]+)$`)

// logActivity records one pull/push entry per image reference. docker issues
// several authenticated requests per operation, so entries are deduplicated
// over a short window and only manifest requests count.
func (ac *accessController) logActivity(r *http.Request, username string) {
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
	detail := m[1] + ":" + ref
	if !ac.activity.shouldLog(username, action, detail) {
		return
	}
	ac.store.Audit(store.AuditSourceRegistry, username, action, detail, requestIP(r))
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
			return perm{}, auth.ErrAuthenticationFailure
		}
		return p, nil
	}

	cred, err := ac.store.GetCredentialByUsername(ctx, username)
	if err != nil {
		if err == store.ErrNotFound {
			// Equalize timing between unknown and known users.
			_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
			return perm{}, auth.ErrAuthenticationFailure
		}
		return perm{}, fmt.Errorf("dotgan: credential lookup: %w", err)
	}
	if cred.Disabled() || cred.Expired(time.Now().UTC()) {
		return perm{}, auth.ErrAuthenticationFailure
	}
	if err := bcrypt.CompareHashAndPassword([]byte(cred.PasswordHash), []byte(password)); err != nil {
		return perm{}, auth.ErrAuthenticationFailure
	}

	p := perm{
		pull:             cred.CanPull,
		pushScope:        cred.PushScope,
		pushRepositories: make(map[string]struct{}, len(cred.PushRepositories)),
		expiresAt:        cred.ExpiresAt,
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
			dcontext.GetLogger(ctx).Warnf("dotgan: touch last_used_at for %q: %v", username, err)
		}
	}()

	return p, nil
}

// dummyHash is compared against when the user is unknown, so response timing
// does not reveal whether a username exists.
var dummyHash = func() []byte {
	h, err := bcrypt.GenerateFromPassword([]byte("dotgan-dummy-password"), bcrypt.DefaultCost)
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
