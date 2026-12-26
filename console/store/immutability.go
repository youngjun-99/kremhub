package store

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"
)

// TagImmutabilityRule protects matching existing tags from overwrite or deletion.
type TagImmutabilityRule struct {
	ID             string    `json:"id"`
	RepositoryGlob string    `json:"repositoryGlob"`
	TagGlob        string    `json:"tagGlob"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

func ValidateTagGlob(glob string) error {
	if glob == "" || strings.Contains(glob, "\\") {
		return errors.New("glob must be non-empty and use forward slashes")
	}
	if len(glob) > 512 {
		return errors.New("glob must not exceed 512 characters")
	}
	segments := strings.Split(glob, "/")
	if len(segments) > 128 {
		return errors.New("glob must not exceed 128 path segments")
	}
	for _, segment := range segments {
		if segment == "" {
			return errors.New("glob must not contain empty path segments")
		}
		if segment == "**" {
			continue
		}
		if strings.Contains(segment, "**") {
			return errors.New("recursive wildcard ** must be a complete path segment")
		}
		if _, err := path.Match(segment, "validation"); err != nil {
			return fmt.Errorf("invalid glob: %w", err)
		}
	}
	return nil
}

// MatchTagGlob implements path-style globs with ** as a recursive whole-segment wildcard.
func MatchTagGlob(glob, value string) (bool, error) {
	if err := ValidateTagGlob(glob); err != nil {
		return false, err
	}
	patterns, values := strings.Split(glob, "/"), strings.Split(value, "/")
	type state struct{ pattern, value int }
	memo, known := map[state]bool{}, map[state]bool{}
	var match func(int, int) (bool, error)
	match = func(pi, vi int) (bool, error) {
		key := state{pi, vi}
		if known[key] {
			return memo[key], nil
		}
		known[key] = true
		var result bool
		if pi == len(patterns) {
			result = vi == len(values)
		} else if patterns[pi] == "**" {
			zero, err := match(pi+1, vi)
			if err != nil {
				return false, err
			}
			result = zero
			if !result && vi < len(values) {
				result, err = match(pi, vi+1)
				if err != nil {
					return false, err
				}
			}
		} else if vi < len(values) {
			segmentMatch, err := path.Match(patterns[pi], values[vi])
			if err != nil {
				return false, err
			}
			if segmentMatch {
				result, err = match(pi+1, vi+1)
				if err != nil {
					return false, err
				}
			}
		}
		memo[key] = result
		return result, nil
	}
	return match(0, 0)
}

func (s *Store) CreateTagImmutabilityRule(ctx context.Context, rule *TagImmutabilityRule) error {
	if err := ValidateTagGlob(rule.RepositoryGlob); err != nil {
		return err
	}
	if err := ValidateTagGlob(rule.TagGlob); err != nil {
		return err
	}
	if rule.ID == "" {
		rule.ID = uuid.NewString()
	}
	rule.CreatedAt = utcNow()
	rule.UpdatedAt = rule.CreatedAt
	_, err := s.exec(ctx, `INSERT INTO tag_immutability_rule
		(id, repository_glob, tag_glob, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		rule.ID, rule.RepositoryGlob, rule.TagGlob, rule.CreatedAt, rule.UpdatedAt)
	return err
}

func (s *Store) UpdateTagImmutabilityRule(ctx context.Context, rule *TagImmutabilityRule) error {
	if err := ValidateTagGlob(rule.RepositoryGlob); err != nil {
		return err
	}
	if err := ValidateTagGlob(rule.TagGlob); err != nil {
		return err
	}
	rule.UpdatedAt = utcNow()
	res, err := s.exec(ctx, `UPDATE tag_immutability_rule SET repository_glob = ?, tag_glob = ?, updated_at = ? WHERE id = ?`, rule.RepositoryGlob, rule.TagGlob, rule.UpdatedAt, rule.ID)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

func (s *Store) DeleteTagImmutabilityRule(ctx context.Context, id string) error {
	res, err := s.exec(ctx, `DELETE FROM tag_immutability_rule WHERE id = ?`, id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

func (s *Store) ListTagImmutabilityRules(ctx context.Context) ([]*TagImmutabilityRule, error) {
	rows, err := s.query(ctx, `SELECT id, repository_glob, tag_glob, created_at, updated_at FROM tag_immutability_rule ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*TagImmutabilityRule
	for rows.Next() {
		var rule TagImmutabilityRule
		var created, updated timestamp
		if err := rows.Scan(&rule.ID, &rule.RepositoryGlob, &rule.TagGlob, &created, &updated); err != nil {
			return nil, err
		}
		rule.CreatedAt, rule.UpdatedAt = created.Time(), updated.Time()
		out = append(out, &rule)
	}
	return out, rows.Err()
}

// IsTagImmutable fails closed on malformed stored rules.
func (s *Store) IsTagImmutable(ctx context.Context, repository, tag string) (bool, error) {
	rules, err := s.ListTagImmutabilityRules(ctx)
	if err != nil {
		return false, err
	}
	for _, rule := range rules {
		repoMatch, err := MatchTagGlob(rule.RepositoryGlob, repository)
		if err != nil {
			return false, err
		}
		tagMatch, err := MatchTagGlob(rule.TagGlob, tag)
		if err != nil {
			return false, err
		}
		if repoMatch && tagMatch {
			return true, nil
		}
	}
	return false, nil
}
