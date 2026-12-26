package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"
)

// SettingRepoMaxImages is the console_setting key holding the global default
// for images kept per repository (0 = unlimited).
const SettingRepoMaxImages = "repo_max_images"

// RepoPolicy is a per-repository image retention override.
type RepoPolicy struct {
	Repo      string
	MaxImages int // 0 = unlimited for this repo
	CreatedAt time.Time
	UpdatedAt time.Time
}

// GetRepoPolicy returns the override for repo, or ErrNotFound.
func (s *Store) GetRepoPolicy(ctx context.Context, repo string) (*RepoPolicy, error) {
	var (
		p                    RepoPolicy
		createdAt, updatedAt timestamp
	)
	err := s.queryRow(ctx, `SELECT repo, max_images, created_at, updated_at FROM repo_policy WHERE repo = ?`, repo).
		Scan(&p.Repo, &p.MaxImages, &createdAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.CreatedAt = createdAt.Time()
	p.UpdatedAt = updatedAt.Time()
	return &p, nil
}

// SetRepoPolicy upserts the override for repo.
func (s *Store) SetRepoPolicy(ctx context.Context, repo string, maxImages int) error {
	now := utcNow()
	_, err := s.exec(ctx, `INSERT INTO repo_policy (repo, max_images, created_at, updated_at) VALUES (?, ?, ?, ?)`+
		s.upsert(`repo`, `max_images = excluded.max_images, updated_at = excluded.updated_at`),
		repo, maxImages, now, now)
	return err
}

// DeleteRepoPolicy removes the override so the repo follows the global default.
func (s *Store) DeleteRepoPolicy(ctx context.Context, repo string) error {
	_, err := s.exec(ctx, `DELETE FROM repo_policy WHERE repo = ?`, repo)
	return err
}

// ListRepoPolicies returns every override as repo → max_images.
func (s *Store) ListRepoPolicies(ctx context.Context) (map[string]int, error) {
	rows, err := s.query(ctx, `SELECT repo, max_images FROM repo_policy`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var (
			repo string
			max  int
		)
		if err := rows.Scan(&repo, &max); err != nil {
			return nil, err
		}
		out[repo] = max
	}
	return out, rows.Err()
}

// GlobalMaxImages reads the global default (0 = unlimited).
func (s *Store) GlobalMaxImages(ctx context.Context) int {
	v, err := s.GetSetting(ctx, SettingRepoMaxImages)
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// ForgetRepository drops what the console recorded about a deleted repository:
// its tags, its image limit and the bytes counted against its quota. Quota and
// retention rules stay, since they may be set up before a repository exists.
func (s *Store) ForgetRepository(ctx context.Context, repo string) error {
	return s.retryConflicts(ctx, func() error {
		tx, err := s.beginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for _, query := range []string{
			`DELETE FROM registry_tag_state WHERE repository = ?`,
			`DELETE FROM registry_manifest_state WHERE repository = ?`,
			`DELETE FROM repo_policy WHERE repo = ?`,
			`DELETE FROM repository_quota_reservation WHERE repository = ?`,
			`DELETE FROM repository_quota_blob WHERE repository = ?`,
			`UPDATE repository_quota SET used_bytes = 0 WHERE repository = ?`,
		} {
			if _, err := tx.ExecContext(ctx, s.rebind(query), repo); err != nil {
				return err
			}
		}
		return tx.Commit()
	})
}
