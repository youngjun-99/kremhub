package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/google/uuid"

	"github.com/distribution/distribution/v3/internal/repositoryname"
)

const (
	MaxRetentionKeepCount    = 10000
	MaxRetentionUntaggedDays = 36500
)

var ErrRetentionPreviewRequired = errors.New("store: retention rule must be previewed before it can be enabled")

// TagRetentionRule automatically removes old tags in one repository.
// A zero keep count disables tag-count deletion and a zero untagged period
// disables untagged-manifest deletion.
type TagRetentionRule struct {
	ID            string     `json:"id"`
	Repository    string     `json:"repository"`
	KeepCount     int        `json:"keepCount"`
	PreserveRegex string     `json:"preserveRegex"`
	UntaggedDays  int        `json:"untaggedDays"`
	Enabled       bool       `json:"enabled"`
	PreviewedAt   *time.Time `json:"previewedAt"`
	LastRunAt     *time.Time `json:"lastRunAt"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

func validateTagRetentionRule(rule *TagRetentionRule) error {
	repository, err := repositoryname.Normalize(rule.Repository)
	if err != nil {
		return errors.New("invalid repository name")
	}
	rule.Repository = repository
	if rule.KeepCount < 0 || rule.KeepCount > MaxRetentionKeepCount {
		return fmt.Errorf("keepCount must be between 0 and %d", MaxRetentionKeepCount)
	}
	if rule.UntaggedDays < 0 || rule.UntaggedDays > MaxRetentionUntaggedDays {
		return fmt.Errorf("untaggedDays must be between 0 and %d", MaxRetentionUntaggedDays)
	}
	if rule.KeepCount == 0 && rule.UntaggedDays == 0 {
		return errors.New("keepCount or untaggedDays must enable at least one cleanup mode")
	}
	if len(rule.PreserveRegex) > 512 {
		return errors.New("preserveRegex must not exceed 512 characters")
	}
	if rule.PreserveRegex != "" {
		if _, err := regexp.Compile(rule.PreserveRegex); err != nil {
			return fmt.Errorf("invalid preserveRegex: %w", err)
		}
	}
	return nil
}

func scanTagRetentionRule(row interface{ Scan(...any) error }) (*TagRetentionRule, error) {
	var (
		rule                                     TagRetentionRule
		previewed, lastRun, createdAt, updatedAt timestamp
	)
	if err := row.Scan(&rule.ID, &rule.Repository, &rule.KeepCount, &rule.PreserveRegex,
		&rule.UntaggedDays, &rule.Enabled, &previewed, &lastRun, &createdAt, &updatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	rule.PreviewedAt = previewed.Ptr()
	rule.LastRunAt = lastRun.Ptr()
	rule.CreatedAt = createdAt.Time()
	rule.UpdatedAt = updatedAt.Time()
	return &rule, nil
}

const tagRetentionRuleColumns = `id, repository, keep_count, preserve_regex, untagged_days, enabled, previewed_at, last_run_at, created_at, updated_at`

func (s *Store) CreateTagRetentionRule(ctx context.Context, rule *TagRetentionRule) error {
	if err := validateTagRetentionRule(rule); err != nil {
		return err
	}
	if rule.Enabled {
		return ErrRetentionPreviewRequired
	}
	if rule.ID == "" {
		rule.ID = uuid.NewString()
	}
	rule.PreviewedAt = nil
	rule.LastRunAt = nil
	rule.CreatedAt = utcNow()
	rule.UpdatedAt = rule.CreatedAt
	_, err := s.exec(ctx, `INSERT INTO tag_retention_rule
		(id, repository, keep_count, preserve_regex, untagged_days, enabled, previewed_at, last_run_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, rule.ID, rule.Repository, rule.KeepCount,
		rule.PreserveRegex, rule.UntaggedDays, false, nil, nil, rule.CreatedAt, rule.UpdatedAt)
	return err
}

func (s *Store) GetTagRetentionRule(ctx context.Context, id string) (*TagRetentionRule, error) {
	return scanTagRetentionRule(s.queryRow(ctx, `SELECT `+tagRetentionRuleColumns+` FROM tag_retention_rule WHERE id = ?`, id))
}

func (s *Store) ListTagRetentionRules(ctx context.Context, enabledOnly bool) ([]*TagRetentionRule, error) {
	query := `SELECT ` + tagRetentionRuleColumns + ` FROM tag_retention_rule`
	args := []any{}
	if enabledOnly {
		query += ` WHERE enabled = ?`
		args = append(args, true)
	}
	query += ` ORDER BY repository, id`
	rows, err := s.query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var rules []*TagRetentionRule
	for rows.Next() {
		rule, err := scanTagRetentionRule(rows)
		if err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	return rules, rows.Err()
}

func (s *Store) UpdateTagRetentionRule(ctx context.Context, rule *TagRetentionRule) error {
	if err := validateTagRetentionRule(rule); err != nil {
		return err
	}
	tx, err := s.beginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, err := scanTagRetentionRule(tx.QueryRowContext(ctx, s.rebind(`SELECT `+tagRetentionRuleColumns+` FROM tag_retention_rule WHERE id = ?`), rule.ID))
	if err != nil {
		return err
	}
	policyChanged := current.Repository != rule.Repository || current.KeepCount != rule.KeepCount ||
		current.PreserveRegex != rule.PreserveRegex || current.UntaggedDays != rule.UntaggedDays
	if rule.Enabled && (policyChanged || current.PreviewedAt == nil) {
		return ErrRetentionPreviewRequired
	}
	previewedAt := current.PreviewedAt
	if policyChanged {
		previewedAt = nil
		rule.Enabled = false
	}
	rule.PreviewedAt = previewedAt
	rule.LastRunAt = current.LastRunAt
	rule.CreatedAt = current.CreatedAt
	rule.UpdatedAt = utcNow()
	res, err := tx.ExecContext(ctx, s.rebind(`UPDATE tag_retention_rule
		SET repository = ?, keep_count = ?, preserve_regex = ?, untagged_days = ?, enabled = ?, previewed_at = ?, updated_at = ?
		WHERE id = ?`), rule.Repository, rule.KeepCount, rule.PreserveRegex, rule.UntaggedDays,
		rule.Enabled, nullTime(rule.PreviewedAt), rule.UpdatedAt, rule.ID)
	if err != nil {
		return err
	}
	if err := requireRowAffected(res); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteTagRetentionRule(ctx context.Context, id string) error {
	res, err := s.exec(ctx, `DELETE FROM tag_retention_rule WHERE id = ?`, id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

func (s *Store) MarkTagRetentionRulePreviewed(ctx context.Context, id string, at time.Time) error {
	res, err := s.exec(ctx, `UPDATE tag_retention_rule SET previewed_at = ?, updated_at = ? WHERE id = ?`, at.UTC(), at.UTC(), id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

func (s *Store) MarkTagRetentionRuleRun(ctx context.Context, id string, at time.Time) error {
	res, err := s.exec(ctx, `UPDATE tag_retention_rule SET last_run_at = ?, updated_at = ? WHERE id = ?`, at.UTC(), at.UTC(), id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

type RegistryTagState struct {
	Repository string
	Tag        string
	Digest     string
	PushedAt   *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type RegistryManifestState struct {
	Repository     string
	Digest         string
	UnreferencedAt *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (s *Store) RecordManifestPush(ctx context.Context, repository, tag, digest string, at time.Time) error {
	return s.recordTagState(ctx, repository, tag, digest, at.UTC(), true)
}

// ObserveTag records a pre-existing live tag without inventing a push time.
func (s *Store) ObserveTag(ctx context.Context, repository, tag, digest string, at time.Time) error {
	return s.recordTagState(ctx, repository, tag, digest, at.UTC(), false)
}

func (s *Store) recordTagState(ctx context.Context, repository, tag, digest string, at time.Time, pushed bool) error {
	return s.retryConflicts(ctx, func() error { return s.recordTagStateOnce(ctx, repository, tag, digest, at, pushed) })
}

func (s *Store) recordTagStateOnce(ctx context.Context, repository, tag, digest string, at time.Time, pushed bool) error {
	tx, err := s.beginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var (
		oldDigest string
		oldPushed timestamp
	)
	if tag != "" {
		err = tx.QueryRowContext(ctx, s.rebind(`SELECT digest, pushed_at FROM registry_tag_state WHERE repository = ? AND tag = ?`), repository, tag).Scan(&oldDigest, &oldPushed)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if pushed && oldPushed.valid && oldPushed.Time().After(at) {
			return tx.Commit()
		}
	}
	unreferenced := any(nil)
	if tag == "" {
		unreferenced = at
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`INSERT INTO registry_manifest_state
		(repository, digest, unreferenced_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`+
		s.upsert(`repository, digest`, `updated_at = excluded.updated_at`)),
		repository, digest, unreferenced, at, at); err != nil {
		return err
	}
	if tag != "" {
		var pushedAt any
		if pushed {
			pushedAt = at
		}
		// pushed_at is assigned before digest because it compares against
		// the old digest, and MySQL applies assignments in order.
		if _, err := tx.ExecContext(ctx, s.rebind(`INSERT INTO registry_tag_state
			(repository, tag, digest, pushed_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`+
			s.upsert(`repository, tag`, `
				pushed_at = CASE WHEN ? THEN excluded.pushed_at
					WHEN registry_tag_state.digest = excluded.digest THEN registry_tag_state.pushed_at ELSE NULL END,
				digest = excluded.digest,
				updated_at = excluded.updated_at`)), repository, tag, digest, pushedAt, at, at, pushed); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE registry_manifest_state SET unreferenced_at = NULL, updated_at = ? WHERE repository = ? AND digest = ?`), at, repository, digest); err != nil {
			return err
		}
	}
	if oldDigest != "" && oldDigest != digest {
		if err := s.markManifestUnreferencedIfNeeded(ctx, tx, repository, oldDigest, at); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) RecordTagDelete(ctx context.Context, repository, tag string, at time.Time) error {
	return s.retryConflicts(ctx, func() error { return s.recordTagDeleteOnce(ctx, repository, tag, at) })
}

func (s *Store) recordTagDeleteOnce(ctx context.Context, repository, tag string, at time.Time) error {
	tx, err := s.beginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var (
		digest string
		pushed timestamp
	)
	err = tx.QueryRowContext(ctx, s.rebind(`SELECT digest, pushed_at FROM registry_tag_state WHERE repository = ? AND tag = ?`), repository, tag).Scan(&digest, &pushed)
	if errors.Is(err, sql.ErrNoRows) {
		return tx.Commit()
	}
	if err != nil {
		return err
	}
	if pushed.valid && pushed.Time().After(at) {
		return tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM registry_tag_state WHERE repository = ? AND tag = ?`), repository, tag); err != nil {
		return err
	}
	if err := s.markManifestUnreferencedIfNeeded(ctx, tx, repository, digest, at.UTC()); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) markManifestUnreferencedIfNeeded(ctx context.Context, tx *sql.Tx, repository, digest string, at time.Time) error {
	var references int
	if err := tx.QueryRowContext(ctx, s.rebind(`SELECT COUNT(*) FROM registry_tag_state WHERE repository = ? AND digest = ?`), repository, digest).Scan(&references); err != nil {
		return err
	}
	if references == 0 {
		_, err := tx.ExecContext(ctx, s.rebind(`UPDATE registry_manifest_state
			SET unreferenced_at = COALESCE(unreferenced_at, ?), updated_at = ? WHERE repository = ? AND digest = ?`),
			at, at, repository, digest)
		return err
	}
	return nil
}

func (s *Store) RecordManifestDelete(ctx context.Context, repository, digest string, at time.Time) error {
	_, err := s.exec(ctx, `DELETE FROM registry_manifest_state WHERE repository = ? AND digest = ? AND updated_at <= ?`, repository, digest, at.UTC())
	return err
}

func (s *Store) ListRegistryTagStates(ctx context.Context, repository string) ([]*RegistryTagState, error) {
	rows, err := s.query(ctx, `SELECT repository, tag, digest, pushed_at, created_at, updated_at
		FROM registry_tag_state WHERE repository = ? ORDER BY tag`, repository)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var states []*RegistryTagState
	for rows.Next() {
		var state RegistryTagState
		var pushedAt, createdAt, updatedAt timestamp
		if err := rows.Scan(&state.Repository, &state.Tag, &state.Digest, &pushedAt, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		state.PushedAt = pushedAt.Ptr()
		state.CreatedAt = createdAt.Time()
		state.UpdatedAt = updatedAt.Time()
		states = append(states, &state)
	}
	return states, rows.Err()
}

func (s *Store) ListUnreferencedManifestStates(ctx context.Context, repository string, before time.Time) ([]*RegistryManifestState, error) {
	rows, err := s.query(ctx, `SELECT repository, digest, unreferenced_at, created_at, updated_at
		FROM registry_manifest_state WHERE repository = ? AND unreferenced_at IS NOT NULL AND unreferenced_at <= ?
		ORDER BY unreferenced_at, digest`, repository, before.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var states []*RegistryManifestState
	for rows.Next() {
		var state RegistryManifestState
		var unreferencedAt, createdAt, updatedAt timestamp
		if err := rows.Scan(&state.Repository, &state.Digest, &unreferencedAt, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		state.UnreferencedAt = unreferencedAt.Ptr()
		state.CreatedAt = createdAt.Time()
		state.UpdatedAt = updatedAt.Time()
		states = append(states, &state)
	}
	return states, rows.Err()
}
