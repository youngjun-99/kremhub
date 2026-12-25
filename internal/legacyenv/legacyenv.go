// Package legacyenv reads the KREMISTRY_* environment, falling back to the
// DOTGAN_* names the project used before it was renamed, so that an existing
// deployment keeps running when only the image changes.
package legacyenv

import (
	"os"
	"strings"
)

const (
	prefix       = "KREMISTRY_"
	legacyPrefix = "DOTGAN_"
)

// Getenv returns the value of key. When a KREMISTRY_* key is unset, the same
// DOTGAN_* key is used. A key that is set to an empty string counts as set.
func Getenv(key string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	if rest, ok := strings.CutPrefix(key, prefix); ok {
		return os.Getenv(legacyPrefix + rest)
	}
	return ""
}

// InUse lists the DOTGAN_* names that are set and still take effect.
func InUse() []string {
	var names []string
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		rest, ok := strings.CutPrefix(name, legacyPrefix)
		if !ok {
			continue
		}
		if _, replaced := os.LookupEnv(prefix + rest); !replaced {
			names = append(names, name)
		}
	}
	return names
}
