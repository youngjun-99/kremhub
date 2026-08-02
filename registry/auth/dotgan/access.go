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
	"net/http"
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

type accessController struct {
	realm string
	store *store.Store
	cache *verifyCache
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
		realm: realm.(string),
		store: s,
		cache: newVerifyCache(verifyCacheTTL),
	}, nil
}

func (ac *accessController) Authorized(req *http.Request, accessRecords ...auth.Access) (*auth.Grant, error) {
	username, password, ok := req.BasicAuth()
	if !ok {
		return nil, &challenge{realm: ac.realm, err: auth.ErrInvalidCredential}
	}

	canPush, err := ac.authenticate(req.Context(), username, password)
	if err != nil {
		return nil, &challenge{realm: ac.realm, err: err}
	}

	// Authorization: pull is granted to every active credential, push/delete
	// only to credentials with can_push. Insufficient access surfaces as a
	// 401 challenge (the AccessController contract has no 403 pathway).
	if !canPush {
		for _, access := range accessRecords {
			if access.Type == "repository" && access.Action != "pull" {
				return nil, &challenge{
					realm: ac.realm,
					err:   fmt.Errorf("%w: %s access denied for %q", auth.ErrAuthenticationFailure, access.Action, username),
				}
			}
		}
	}

	return &auth.Grant{User: auth.UserInfo{Name: username}}, nil
}

// authenticate verifies username/password and returns the credential's push
// capability. Successful verifications are cached to keep bcrypt off the hot
// path (docker sends credentials on every request).
func (ac *accessController) authenticate(ctx context.Context, username, password string) (canPush bool, err error) {
	// In-memory system credential used by the console to call /v2/ over
	// loopback. Never stored, never listed.
	if su, sp := SystemCredential(); subtle.ConstantTimeCompare([]byte(username), []byte(su)) == 1 &&
		subtle.ConstantTimeCompare([]byte(password), []byte(sp)) == 1 {
		return true, nil
	}

	if canPush, ok := ac.cache.get(username, password); ok {
		return canPush, nil
	}

	cred, err := ac.store.GetCredentialByUsername(ctx, username)
	if err != nil {
		if err == store.ErrNotFound {
			// Equalize timing between unknown and known users.
			_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
			return false, auth.ErrAuthenticationFailure
		}
		return false, fmt.Errorf("dotgan: credential lookup: %w", err)
	}
	if cred.Disabled() {
		return false, auth.ErrAuthenticationFailure
	}
	if err := bcrypt.CompareHashAndPassword([]byte(cred.PasswordHash), []byte(password)); err != nil {
		return false, auth.ErrAuthenticationFailure
	}

	ac.cache.put(username, password, cred.CanPush)

	// Record usage off the request path.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := ac.store.TouchCredentialLastUsed(ctx, username, time.Now().UTC()); err != nil {
			dcontext.GetLogger(ctx).Warnf("dotgan: touch last_used_at for %q: %v", username, err)
		}
	}()

	return cred.CanPush, nil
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
