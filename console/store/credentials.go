package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/distribution/distribution/v3/internal/repositoryname"
)

// ErrNotFound is returned when a requested row does not exist.
var ErrNotFound = errors.New("store: not found")

// PushScope is a credential's upload/delete authorization mode.
type PushScope string

const (
	PushScopeNone     PushScope = "none"
	PushScopeAll      PushScope = "all"
	PushScopeSelected PushScope = "selected"
)

// Valid reports whether the scope is a supported API and persistence value.
func (s PushScope) Valid() bool {
	return s == PushScopeNone || s == PushScopeAll || s == PushScopeSelected
}

// RegistryCredential is a `docker login` account (a "secret" in the console UI).
type RegistryCredential struct {
	ID               string
	Username         string
	Name             string
	Description      string
	CredentialType   string
	PasswordHash     string
	CanPull          bool
	PullScope        PushScope
	PullRepositories []string
	CanPush          bool
	PushScope        PushScope
	PushRepositories []string
	Scope            string
	IsSystem         bool
	DisabledAt       *time.Time
	ExpiresAt        *time.Time
	LastUsedAt       *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// Disabled reports whether the credential is currently disabled.
func (c *RegistryCredential) Disabled() bool { return c.DisabledAt != nil }

// Expired reports whether this credential must be rejected at at.
func (c *RegistryCredential) Expired(at time.Time) bool {
	return c.ExpiresAt != nil && !at.Before(*c.ExpiresAt)
}

const credentialColumns = `id, username, name, description, credential_type, password_hash, can_pull, pull_scope, can_push, push_scope, scope, is_system, disabled_at, expires_at, last_used_at, created_at, updated_at`

func scanCredential(row interface{ Scan(...any) error }) (*RegistryCredential, error) {
	var (
		c                                                       RegistryCredential
		disabledAt, expiresAt, lastUsedAt, createdAt, updatedAt timestamp
	)
	if err := row.Scan(&c.ID, &c.Username, &c.Name, &c.Description, &c.CredentialType, &c.PasswordHash, &c.CanPull, &c.PullScope, &c.CanPush, &c.PushScope,
		&c.Scope, &c.IsSystem, &disabledAt, &expiresAt, &lastUsedAt, &createdAt, &updatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	c.DisabledAt = disabledAt.Ptr()
	c.ExpiresAt = expiresAt.Ptr()
	c.LastUsedAt = lastUsedAt.Ptr()
	c.CreatedAt = createdAt.Time()
	c.UpdatedAt = updatedAt.Time()
	return &c, nil
}

// CreateCredential inserts a new registry credential. ID/timestamps are filled in.
func (s *Store) CreateCredential(ctx context.Context, c *RegistryCredential) error {
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	if c.Scope == "" {
		c.Scope = "*"
	}
	if c.Name == "" {
		c.Name = c.Username
	}
	if c.CredentialType == "" {
		c.CredentialType = "secret"
	}
	if c.PullScope == "" {
		c.PullScope = PushScopeAll
	}
	if c.PushScope == "" {
		if c.CanPush {
			c.PushScope = PushScopeAll
		} else {
			c.PushScope = PushScopeNone
		}
	}
	repositories, err := validatePushAccess(c.PushScope, c.PushRepositories)
	if err != nil {
		return err
	}
	c.PushRepositories = repositories
	pullRepositories, err := validatePushAccess(c.PullScope, c.PullRepositories)
	if err != nil {
		return err
	}
	c.PullRepositories = pullRepositories
	c.CanPull = c.PullScope != PushScopeNone
	c.CanPush = c.PushScope != PushScopeNone
	c.CreatedAt = utcNow()
	c.UpdatedAt = c.CreatedAt
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, s.rebind(`INSERT INTO registry_credential
		(id, username, name, description, credential_type, password_hash, can_pull, pull_scope, can_push, push_scope, scope, is_system, disabled_at, expires_at, last_used_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		c.ID, c.Username, c.Name, c.Description, c.CredentialType, c.PasswordHash, c.CanPull, c.PullScope, c.CanPush, c.PushScope, c.Scope, c.IsSystem,
		nullTime(c.DisabledAt), nullTime(c.ExpiresAt), nullTime(c.LastUsedAt), c.CreatedAt, c.UpdatedAt); err != nil {
		return err
	}
	if err := s.insertPushRepositories(ctx, tx, c.ID, repositories, c.CreatedAt); err != nil {
		return err
	}
	if err := s.insertPullRepositories(ctx, tx, c.ID, pullRepositories, c.CreatedAt); err != nil {
		return err
	}
	return tx.Commit()
}

// GetCredential fetches a credential by id.
func (s *Store) GetCredential(ctx context.Context, id string) (*RegistryCredential, error) {
	return s.getCredential(ctx, `SELECT `+credentialColumns+` FROM registry_credential WHERE id = ?`, id)
}

// GetCredentialByUsername fetches a credential by username.
func (s *Store) GetCredentialByUsername(ctx context.Context, username string) (*RegistryCredential, error) {
	return s.getCredential(ctx, `SELECT `+credentialColumns+` FROM registry_credential WHERE username = ?`, username)
}

func (s *Store) getCredential(ctx context.Context, query string, arg any) (*RegistryCredential, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	c, err := scanCredential(tx.QueryRowContext(ctx, s.rebind(query), arg))
	if err != nil {
		return nil, err
	}
	if err := s.loadPushRepositories(ctx, tx, c); err != nil {
		return nil, err
	}
	if err := s.loadPullRepositories(ctx, tx, c); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return c, nil
}

// ListCredentials returns all non-system credentials, newest first.
func (s *Store) ListCredentials(ctx context.Context) ([]*RegistryCredential, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, s.rebind(`SELECT `+credentialColumns+` FROM registry_credential
		WHERE is_system = ? AND credential_type = ? ORDER BY created_at DESC`), false, "secret")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*RegistryCredential
	for rows.Next() {
		c, err := scanCredential(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for _, c := range out {
		if err := s.loadPushRepositories(ctx, tx, c); err != nil {
			return nil, err
		}
		if err := s.loadPullRepositories(ctx, tx, c); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

// ListRobots returns all robot credentials, newest first.
func (s *Store) ListRobots(ctx context.Context) ([]*RegistryCredential, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, s.rebind(`SELECT `+credentialColumns+` FROM registry_credential
		WHERE credential_type = ? ORDER BY created_at DESC`), "robot")
	if err != nil {
		return nil, err
	}
	var out []*RegistryCredential
	for rows.Next() {
		c, err := scanCredential(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, c)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for _, c := range out {
		if err := s.loadPushRepositories(ctx, tx, c); err != nil {
			return nil, err
		}
		if err := s.loadPullRepositories(ctx, tx, c); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

// UpdateCredentialPassword replaces the bcrypt hash (secret rotation).
func (s *Store) UpdateCredentialPassword(ctx context.Context, id, passwordHash string) error {
	res, err := s.exec(ctx, `UPDATE registry_credential SET password_hash = ?, updated_at = ? WHERE id = ?`,
		passwordHash, utcNow(), id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

// RotateCredential atomically replaces the password and, when requested, expiry.
func (s *Store) RotateCredential(ctx context.Context, id, passwordHash string, updateExpiry bool, expiresAt *time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	query := `UPDATE registry_credential SET password_hash = ?, updated_at = ?`
	args := []any{passwordHash, utcNow()}
	if updateExpiry {
		query += `, expires_at = ?`
		args = append(args, nullTime(expiresAt))
	}
	query += ` WHERE id = ?`
	args = append(args, id)
	res, err := tx.ExecContext(ctx, s.rebind(query), args...)
	if err != nil {
		return err
	}
	if err := requireRowAffected(res); err != nil {
		return err
	}
	return tx.Commit()
}

// UpdateCredentialLifecycle atomically updates any supplied push scope and expiry.
func (s *Store) UpdateCredentialLifecycle(ctx context.Context, id string, scope *PushScope, repositories []string, updateExpiry bool, expiresAt *time.Time) error {
	var err error
	if scope != nil {
		repositories, err = validatePushAccess(*scope, repositories)
		if err != nil {
			return err
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := utcNow()
	if scope != nil {
		res, err := tx.ExecContext(ctx, s.rebind(`UPDATE registry_credential SET can_pull=?,can_push=?,push_scope=?,updated_at=? WHERE id=?`), true, *scope != PushScopeNone, *scope, now, id)
		if err != nil {
			return err
		}
		if err := requireRowAffected(res); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM credential_push_repository WHERE credential_id=?`), id); err != nil {
			return err
		}
		if err := s.insertPushRepositories(ctx, tx, id, repositories, now); err != nil {
			return err
		}
	}
	if updateExpiry {
		res, err := tx.ExecContext(ctx, s.rebind(`UPDATE registry_credential SET expires_at=?,updated_at=? WHERE id=?`), nullTime(expiresAt), now, id)
		if err != nil {
			return err
		}
		if err := requireRowAffected(res); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UpdateCredentialExpiry replaces the optional expiry instant.
func (s *Store) UpdateCredentialExpiry(ctx context.Context, id string, expiresAt *time.Time) error {
	res, err := s.exec(ctx, `UPDATE registry_credential SET expires_at = ?, updated_at = ? WHERE id = ?`,
		nullTime(expiresAt), utcNow(), id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

// UpdateCredentialAccess updates the push grant. Pull is always granted.
func (s *Store) UpdateCredentialAccess(ctx context.Context, id string, canPush bool) error {
	scope := PushScopeNone
	if canPush {
		scope = PushScopeAll
	}
	return s.UpdateCredentialPushAccess(ctx, id, scope, nil)
}

// UpdateCredentialPushAccess atomically replaces a credential's push scope.
func (s *Store) UpdateCredentialPushAccess(ctx context.Context, id string, scope PushScope, repositories []string) error {
	repositories, err := validatePushAccess(scope, repositories)
	if err != nil {
		return err
	}
	now := utcNow()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, s.rebind(`UPDATE registry_credential
		SET can_pull = ?, can_push = ?, push_scope = ?, updated_at = ? WHERE id = ?`),
		true, scope != PushScopeNone, scope, now, id)
	if err != nil {
		return err
	}
	if err := requireRowAffected(res); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM credential_push_repository WHERE credential_id = ?`), id); err != nil {
		return err
	}
	if err := s.insertPushRepositories(ctx, tx, id, repositories, now); err != nil {
		return err
	}
	return tx.Commit()
}

func validatePushAccess(scope PushScope, repositories []string) ([]string, error) {
	if !scope.Valid() {
		return nil, fmt.Errorf("store: invalid push scope %q", scope)
	}
	normalized, err := repositoryname.NormalizeList(repositories)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	if scope == PushScopeSelected && len(normalized) == 0 {
		return nil, errors.New("store: selected push scope requires repositories")
	}
	if scope != PushScopeSelected && len(normalized) != 0 {
		return nil, errors.New("store: repositories require selected push scope")
	}
	return normalized, nil
}

func (s *Store) insertPushRepositories(ctx context.Context, tx *sql.Tx, credentialID string, repositories []string, now time.Time) error {
	for _, repository := range repositories {
		if _, err := tx.ExecContext(ctx, s.rebind(`INSERT INTO credential_push_repository
			(credential_id, repository, created_at, updated_at) VALUES (?, ?, ?, ?)`),
			credentialID, repository, now, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) insertPullRepositories(ctx context.Context, tx *sql.Tx, credentialID string, repositories []string, now time.Time) error {
	for _, repository := range repositories {
		if _, err := tx.ExecContext(ctx, s.rebind(`INSERT INTO credential_pull_repository
			(credential_id, repository, created_at, updated_at) VALUES (?, ?, ?, ?)`),
			credentialID, repository, now, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) loadPushRepositories(ctx context.Context, tx *sql.Tx, c *RegistryCredential) error {
	rows, err := tx.QueryContext(ctx, s.rebind(`SELECT repository FROM credential_push_repository
		WHERE credential_id = ? ORDER BY repository`), c.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	c.PushRepositories = []string{}
	for rows.Next() {
		var repository string
		if err := rows.Scan(&repository); err != nil {
			return err
		}
		c.PushRepositories = append(c.PushRepositories, repository)
	}
	return rows.Err()
}

func (s *Store) loadPullRepositories(ctx context.Context, tx *sql.Tx, c *RegistryCredential) error {
	rows, err := tx.QueryContext(ctx, s.rebind(`SELECT repository FROM credential_pull_repository
		WHERE credential_id = ? ORDER BY repository`), c.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	c.PullRepositories = []string{}
	for rows.Next() {
		var repository string
		if err := rows.Scan(&repository); err != nil {
			return err
		}
		c.PullRepositories = append(c.PullRepositories, repository)
	}
	return rows.Err()
}

// UpdateRobot replaces mutable robot metadata and both repository scopes.
func (s *Store) UpdateRobot(ctx context.Context, c *RegistryCredential) error {
	pullRepositories, err := validatePushAccess(c.PullScope, c.PullRepositories)
	if err != nil {
		return err
	}
	pushRepositories, err := validatePushAccess(c.PushScope, c.PushRepositories)
	if err != nil {
		return err
	}
	now := utcNow()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, s.rebind(`UPDATE registry_credential SET description = ?, can_pull = ?, pull_scope = ?, can_push = ?, push_scope = ?, disabled_at = ?, expires_at = ?, updated_at = ? WHERE id = ? AND credential_type = ?`),
		c.Description, c.PullScope != PushScopeNone, c.PullScope, c.PushScope != PushScopeNone, c.PushScope,
		nullTime(c.DisabledAt), nullTime(c.ExpiresAt), now, c.ID, "robot")
	if err != nil {
		return err
	}
	if err := requireRowAffected(res); err != nil {
		return err
	}
	for _, table := range []string{"credential_pull_repository", "credential_push_repository"} {
		if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM `+table+` WHERE credential_id = ?`), c.ID); err != nil {
			return err
		}
	}
	if err := s.insertPullRepositories(ctx, tx, c.ID, pullRepositories, now); err != nil {
		return err
	}
	if err := s.insertPushRepositories(ctx, tx, c.ID, pushRepositories, now); err != nil {
		return err
	}
	return tx.Commit()
}

// SetCredentialDisabled toggles the disabled flag on a credential.
func (s *Store) SetCredentialDisabled(ctx context.Context, id string, disabled bool) error {
	var at sql.NullTime
	if disabled {
		at = sql.NullTime{Time: utcNow(), Valid: true}
	}
	res, err := s.exec(ctx, `UPDATE registry_credential SET disabled_at = ?, updated_at = ? WHERE id = ?`,
		at, utcNow(), id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

// TouchCredentialLastUsed records a successful docker login/pull/push.
// Called asynchronously from the auth hot path; errors are the caller's to log.
func (s *Store) TouchCredentialLastUsed(ctx context.Context, username string, at time.Time) error {
	_, err := s.exec(ctx, `UPDATE registry_credential SET last_used_at = ?, updated_at = ? WHERE username = ?`,
		at.UTC(), utcNow(), username)
	return err
}

// DeleteCredential removes a non-system credential.
func (s *Store) DeleteCredential(ctx context.Context, id string) error {
	res, err := s.exec(ctx, `DELETE FROM registry_credential WHERE id = ? AND is_system = ?`, id, false)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

func requireRowAffected(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
