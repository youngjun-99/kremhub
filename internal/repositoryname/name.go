// Package repositoryname validates canonical Docker Distribution repository names.
package repositoryname

import (
	"fmt"
	"regexp"
	"strings"
)

// pattern is the conservative repository grammar already used by kremistry's
// repository API. It accepts nested names such as org/team/image and rejects
// tags, digests, wildcard scopes, and uppercase letters.
var pattern = regexp.MustCompile(`^[a-z0-9]+(?:(?:[._]|__|[-]+)[a-z0-9]+)*(?:/[a-z0-9]+(?:(?:[._]|__|[-]+)[a-z0-9]+)*)*$`)

// Normalize validates a repository and returns its canonical form.
func Normalize(name string) (string, error) {
	name = strings.TrimSpace(name)
	if !pattern.MatchString(name) {
		return "", fmt.Errorf("invalid repository name %q", name)
	}
	return name, nil
}

// NormalizeList validates names and removes duplicates while retaining the
// first-seen order, which keeps API responses stable for callers.
func NormalizeList(names []string) ([]string, error) {
	out := make([]string, 0, len(names))
	seen := make(map[string]struct{}, len(names))
	for _, raw := range names {
		name, err := Normalize(raw)
		if err != nil {
			return nil, err
		}
		if _, exists := seen[name]; exists {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out, nil
}
