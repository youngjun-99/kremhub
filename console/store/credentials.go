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
	CanPush      bool
	Scope        string
	IsSystem     bool
	DisabledAt   *time.Time
	LastUsedAt   *time.Time
	CreatedAt    time.Time
}

// Disabled reports whether the credential is currently disabled.
func (c *RegistryCredential) Disabled() bool { return c.DisabledAt != nil }

const credentialColumns = `id, username, description, password_hash, can_push, scope, is_system, disabled_at, last_used_at, created_at`

func scanCredential(row interface{ Scan(...any) error }) (*RegistryCredential, error) {
	var (
		c                      RegistryCredential
		disabledAt, lastUsedAt sql.NullInt64
		createdAt              int64
	)
	if err := row.Scan(&c.ID, &c.Username, &c.Description, &c.PasswordHash, &c.CanPush,
		&c.Scope, &c.IsSystem, &disabledAt, &lastUsedAt, &createdAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	c.DisabledAt = fromMillisPtr(disabledAt)
	c.LastUsedAt = fromMillisPtr(lastUsedAt)
	c.CreatedAt = fromMillis(createdAt)
	return &c, nil
}

// CreateCredential inserts a new registry credential. ID/CreatedAt are filled in.
func (s *Store) CreateCredential(ctx context.Context, c *RegistryCredential) error {
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	if c.Scope == "" {
		c.Scope = "*"
	}
	c.CreatedAt = time.Now().UTC()
	_, err := s.exec(ctx, `INSERT INTO registry_credential
		(id, username, description, password_hash, can_push, scope, is_system, disabled_at, last_used_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.Username, c.Description, c.PasswordHash, c.CanPush, c.Scope, c.IsSystem,
		millisPtr(c.DisabledAt), millisPtr(c.LastUsedAt), millis(c.CreatedAt))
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
	res, err := s.exec(ctx, `UPDATE registry_credential SET password_hash = ? WHERE id = ?`, passwordHash, id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

// DeleteCredential removes a non-system credential.
func (s *Store) DeleteCredential(ctx context.Context, id string) error {
	res, err := s.exec(ctx, `DELETE FROM registry_credential WHERE id = ? AND is_system = ?`, id, false)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

// SetCredentialDisabled toggles the disabled flag on a credential.
func (s *Store) SetCredentialDisabled(ctx context.Context, id string, disabled bool) error {
	var at sql.NullInt64
	if disabled {
		at = sql.NullInt64{Int64: nowMillis(), Valid: true}
	}
	res, err := s.exec(ctx, `UPDATE registry_credential SET disabled_at = ? WHERE id = ?`, at, id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

// TouchCredentialLastUsed records a successful docker login/pull/push.
// Called asynchronously from the auth hot path; errors are the caller's to log.
func (s *Store) TouchCredentialLastUsed(ctx context.Context, username string, at time.Time) error {
	_, err := s.exec(ctx, `UPDATE registry_credential SET last_used_at = ? WHERE username = ?`,
		millis(at), username)
	return err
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
