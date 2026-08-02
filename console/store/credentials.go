package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrNotFound is returned when a requested row does not exist.
var ErrNotFound = errors.New("store: not found")

// RegistryCredential is a `docker login` account (a "secret" in the console UI).
type RegistryCredential struct {
	ID           string
	Username     string
	Description  string
	PasswordHash string
	CanPull      bool
	CanPush      bool
	Scope        string
	IsSystem     bool
	DisabledAt   *time.Time
	LastUsedAt   *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Disabled reports whether the credential is currently disabled.
func (c *RegistryCredential) Disabled() bool { return c.DisabledAt != nil }

const credentialColumns = `id, username, description, password_hash, can_pull, can_push, scope, is_system, disabled_at, last_used_at, created_at, updated_at`

func scanCredential(row interface{ Scan(...any) error }) (*RegistryCredential, error) {
	var (
		c                                            RegistryCredential
		disabledAt, lastUsedAt, createdAt, updatedAt timestamp
	)
	if err := row.Scan(&c.ID, &c.Username, &c.Description, &c.PasswordHash, &c.CanPull, &c.CanPush,
		&c.Scope, &c.IsSystem, &disabledAt, &lastUsedAt, &createdAt, &updatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	c.DisabledAt = disabledAt.Ptr()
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
	c.CreatedAt = utcNow()
	c.UpdatedAt = c.CreatedAt
	_, err := s.exec(ctx, `INSERT INTO registry_credential
		(id, username, description, password_hash, can_pull, can_push, scope, is_system, disabled_at, last_used_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.Username, c.Description, c.PasswordHash, c.CanPull, c.CanPush, c.Scope, c.IsSystem,
		nullTime(c.DisabledAt), nullTime(c.LastUsedAt), c.CreatedAt, c.UpdatedAt)
	return err
}

// GetCredential fetches a credential by id.
func (s *Store) GetCredential(ctx context.Context, id string) (*RegistryCredential, error) {
	return scanCredential(s.queryRow(ctx, `SELECT `+credentialColumns+` FROM registry_credential WHERE id = ?`, id))
}

// GetCredentialByUsername fetches a credential by username.
func (s *Store) GetCredentialByUsername(ctx context.Context, username string) (*RegistryCredential, error) {
	return scanCredential(s.queryRow(ctx, `SELECT `+credentialColumns+` FROM registry_credential WHERE username = ?`, username))
}

// ListCredentials returns all non-system credentials, newest first.
func (s *Store) ListCredentials(ctx context.Context) ([]*RegistryCredential, error) {
	rows, err := s.query(ctx, `SELECT `+credentialColumns+` FROM registry_credential
		WHERE is_system = ? ORDER BY created_at DESC`, false)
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
	return out, rows.Err()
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

// UpdateCredentialAccess updates the push grant. Pull is always granted.
func (s *Store) UpdateCredentialAccess(ctx context.Context, id string, canPush bool) error {
	res, err := s.exec(ctx, `UPDATE registry_credential SET can_pull = ?, can_push = ?, updated_at = ? WHERE id = ?`,
		true, canPush, utcNow(), id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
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
