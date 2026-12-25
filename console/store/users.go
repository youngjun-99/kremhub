package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Role is one of the two console operator roles.
type Role string

const (
	RoleAdmin     Role = "admin"
	RoleDeveloper Role = "developer"
)

func (r Role) Valid() bool {
	return r == RoleAdmin || r == RoleDeveloper
}

var ErrLastAdmin = errors.New("store: cannot remove the last admin")

// ConsoleUser is a console login account. Passwords are operator-chosen
// (non-generated), stored as bcrypt.
type ConsoleUser struct {
	ID                 string
	Username           string
	Email              string
	DisplayName        string
	Role               Role
	PasswordHash       string
	MustChangePassword bool
	PasswordChangedAt  time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
	// SSO reports whether a single sign-on identity is linked. An account
	// created by single sign-on has no password (PasswordHash is empty).
	SSO bool
}

const userColumns = `id, username, email, display_name, role, password_hash, must_change_password, password_changed_at, created_at, updated_at,
	EXISTS (SELECT 1 FROM console_identity WHERE console_identity.user_id = console_user.id)`

func scanUser(row interface{ Scan(...any) error }) (*ConsoleUser, error) {
	var (
		u                               ConsoleUser
		changedAt, createdAt, updatedAt timestamp
	)
	if err := row.Scan(&u.ID, &u.Username, &u.Email, &u.DisplayName, &u.Role, &u.PasswordHash,
		&u.MustChangePassword, &changedAt, &createdAt, &updatedAt, &u.SSO); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	u.PasswordChangedAt = changedAt.Time()
	u.CreatedAt = createdAt.Time()
	u.UpdatedAt = updatedAt.Time()
	return &u, nil
}

const insertUserSQL = `INSERT INTO console_user
		(id, username, email, display_name, role, password_hash, must_change_password, password_changed_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

func insertUserArgs(u *ConsoleUser) []any {
	return []any{u.ID, u.Username, u.Email, u.DisplayName, u.Role, u.PasswordHash, u.MustChangePassword,
		u.PasswordChangedAt, u.CreatedAt, u.UpdatedAt}
}

// prepareUser normalizes a new user and fills in its ID and timestamps.
func prepareUser(u *ConsoleUser) error {
	u.Username = strings.ToLower(strings.TrimSpace(u.Username))
	u.Email = strings.ToLower(strings.TrimSpace(u.Email))
	if u.Role == "" {
		u.Role = RoleDeveloper
	}
	if !u.Role.Valid() {
		return fmt.Errorf("store: invalid role %q", u.Role)
	}
	if u.ID == "" {
		u.ID = uuid.NewString()
	}
	now := utcNow()
	u.CreatedAt = now
	u.UpdatedAt = now
	u.PasswordChangedAt = now
	return nil
}

// CreateUser inserts a console user. ID/timestamps are filled in.
func (s *Store) CreateUser(ctx context.Context, u *ConsoleUser) error {
	if err := prepareUser(u); err != nil {
		return err
	}
	_, err := s.exec(ctx, insertUserSQL, insertUserArgs(u)...)
	return err
}

// GetUser fetches a user by id.
func (s *Store) GetUser(ctx context.Context, id string) (*ConsoleUser, error) {
	return scanUser(s.queryRow(ctx, `SELECT `+userColumns+` FROM console_user WHERE id = ?`, id))
}

// GetUserByUsername fetches a user by username.
func (s *Store) GetUserByUsername(ctx context.Context, username string) (*ConsoleUser, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	return scanUser(s.queryRow(ctx, `SELECT `+userColumns+` FROM console_user WHERE username = ?`, username))
}

// ListUsers returns all console users ordered by username.
func (s *Store) ListUsers(ctx context.Context) ([]*ConsoleUser, error) {
	rows, err := s.query(ctx, `SELECT `+userColumns+` FROM console_user ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*ConsoleUser
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// CountUsers reports how many console users exist (bootstrap check).
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.queryRow(ctx, `SELECT COUNT(*) FROM console_user`).Scan(&n)
	return n, err
}

func (s *Store) CountAdmins(ctx context.Context) (int, error) {
	var n int
	err := s.queryRow(ctx, `SELECT COUNT(*) FROM console_user WHERE role = ?`, RoleAdmin).Scan(&n)
	return n, err
}

// UpdateUserUsername renames a console account (login id).
func (s *Store) UpdateUserUsername(ctx context.Context, id, username string) error {
	username = strings.ToLower(strings.TrimSpace(username))
	res, err := s.exec(ctx, `UPDATE console_user SET username = ?, updated_at = ? WHERE id = ?`,
		username, utcNow(), id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

// UpdateUserRole changes a role while preserving at least one administrator.
func (s *Store) UpdateUserRole(ctx context.Context, id string, role Role) error {
	if !role.Valid() {
		return fmt.Errorf("store: invalid role %q", role)
	}
	tx, err := s.beginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var current Role
	if err := tx.QueryRowContext(ctx, s.rebind(`SELECT role FROM console_user WHERE id = ?`), id).Scan(&current); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if current == RoleAdmin && role != RoleAdmin {
		var admins int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM console_user WHERE role = 'admin'`).Scan(&admins); err != nil {
			return err
		}
		if admins <= 1 {
			return ErrLastAdmin
		}
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE console_user SET role = ?, updated_at = ? WHERE id = ?`), role, utcNow(), id); err != nil {
		return err
	}
	return tx.Commit()
}

// UpdateUserDisplayName updates the display name.
func (s *Store) UpdateUserDisplayName(ctx context.Context, id, displayName string) error {
	res, err := s.exec(ctx, `UPDATE console_user SET display_name = ?, updated_at = ? WHERE id = ?`,
		displayName, utcNow(), id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

// UpdateUserPassword replaces the bcrypt hash and clears must_change_password.
func (s *Store) UpdateUserPassword(ctx context.Context, id, passwordHash string) error {
	now := utcNow()
	res, err := s.exec(ctx, `UPDATE console_user
		SET password_hash = ?, must_change_password = ?, password_changed_at = ?, updated_at = ? WHERE id = ?`,
		passwordHash, false, now, now, id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

// DeleteUser removes a console user and their sessions.
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	tx, err := s.beginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var role Role
	if err := tx.QueryRowContext(ctx, s.rebind(`SELECT role FROM console_user WHERE id = ?`), id).Scan(&role); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if role == RoleAdmin {
		var admins int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM console_user WHERE role = 'admin'`).Scan(&admins); err != nil {
			return err
		}
		if admins <= 1 {
			return ErrLastAdmin
		}
	}
	res, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM console_user WHERE id = ?`), id)
	if err != nil {
		return err
	}
	if err := requireRowAffected(res); err != nil {
		return err
	}
	for _, table := range []string{"console_session", "console_identity"} {
		if _, err = tx.ExecContext(ctx, s.rebind(`DELETE FROM `+table+` WHERE user_id = ?`), id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
