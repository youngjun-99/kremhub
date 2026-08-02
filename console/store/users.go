package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ConsoleUser is a console login account. Passwords are operator-chosen
// (non-generated), stored as bcrypt.
type ConsoleUser struct {
	ID                 string
	Username           string
	DisplayName        string
	PasswordHash       string
	MustChangePassword bool
	CreatedAt          time.Time
	PasswordChangedAt  time.Time
}

const userColumns = `id, username, display_name, password_hash, must_change_password, created_at, password_changed_at`

func scanUser(row interface{ Scan(...any) error }) (*ConsoleUser, error) {
	var (
		u                    ConsoleUser
		createdAt, changedAt int64
	)
	if err := row.Scan(&u.ID, &u.Username, &u.DisplayName, &u.PasswordHash,
		&u.MustChangePassword, &createdAt, &changedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	u.CreatedAt = fromMillis(createdAt)
	u.PasswordChangedAt = fromMillis(changedAt)
	return &u, nil
}

// CreateUser inserts a console user. ID/CreatedAt/PasswordChangedAt are filled in.
func (s *Store) CreateUser(ctx context.Context, u *ConsoleUser) error {
	if u.ID == "" {
		u.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	u.CreatedAt = now
	u.PasswordChangedAt = now
	_, err := s.exec(ctx, `INSERT INTO console_user
		(id, username, display_name, password_hash, must_change_password, created_at, password_changed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		u.ID, u.Username, u.DisplayName, u.PasswordHash, u.MustChangePassword,
		millis(u.CreatedAt), millis(u.PasswordChangedAt))
	return err
}

// GetUser fetches a user by id.
func (s *Store) GetUser(ctx context.Context, id string) (*ConsoleUser, error) {
	return scanUser(s.queryRow(ctx, `SELECT `+userColumns+` FROM console_user WHERE id = ?`, id))
}

// GetUserByUsername fetches a user by username.
func (s *Store) GetUserByUsername(ctx context.Context, username string) (*ConsoleUser, error) {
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

// UpdateUserUsername renames a console account (login id).
func (s *Store) UpdateUserUsername(ctx context.Context, id, username string) error {
	res, err := s.exec(ctx, `UPDATE console_user SET username = ? WHERE id = ?`, username, id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

// UpdateUserDisplayName updates the display name.
func (s *Store) UpdateUserDisplayName(ctx context.Context, id, displayName string) error {
	res, err := s.exec(ctx, `UPDATE console_user SET display_name = ? WHERE id = ?`, displayName, id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

// UpdateUserPassword replaces the bcrypt hash and clears must_change_password.
func (s *Store) UpdateUserPassword(ctx context.Context, id, passwordHash string) error {
	res, err := s.exec(ctx, `UPDATE console_user
		SET password_hash = ?, must_change_password = ?, password_changed_at = ? WHERE id = ?`,
		passwordHash, false, millis(time.Now().UTC()), id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

// DeleteUser removes a console user and revokes all of their sessions.
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	res, err := s.exec(ctx, `DELETE FROM console_user WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if err := requireRowAffected(res); err != nil {
		return err
	}
	_, err = s.exec(ctx, `DELETE FROM console_session WHERE user_id = ?`, id)
	return err
}
