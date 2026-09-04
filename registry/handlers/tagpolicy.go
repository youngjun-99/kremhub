package handlers

import (
	"context"
	"sync"
)

// TagPolicyChecker reports whether a repository tag is immutable. Returning an
// error denies the mutation, so a policy-store outage cannot silently weaken it.
type TagPolicyChecker func(context.Context, string, string) (bool, error)

var tagPolicy struct {
	sync.RWMutex
	check TagPolicyChecker
}

// RegisterTagPolicyChecker installs the process-wide console policy hook.
func RegisterTagPolicyChecker(check TagPolicyChecker) {
	tagPolicy.Lock()
	defer tagPolicy.Unlock()
	tagPolicy.check = check
}

func tagImmutable(ctx context.Context, repository, tag string) (bool, error) {
	tagPolicy.RLock()
	check := tagPolicy.check
	tagPolicy.RUnlock()
	if check == nil {
		return false, nil
	}
	return check(ctx, repository, tag)
}
