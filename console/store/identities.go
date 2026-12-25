package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
)

// ErrIdentityTaken is returned when a single sign-on identity already belongs
// to another console user.
var ErrIdentityTaken = errors.New("store: identity is linked to another user")

// GetUserByIdentity fetches the console user linked to an OpenID Connect
// identity, or ErrNotFound.
func (s *Store) GetUserByIdentity(ctx context.Context, issuer, subject string) (*ConsoleUser, error) {
	return scanUser(s.queryRow(ctx, `SELECT `+userColumns+` FROM console_user
		WHERE id = (SELECT user_id FROM console_identity WHERE issuer = ? AND subject = ?)`, issuer, subject))
}

// LinkIdentity ties an identity to a user, replacing the one the user had at
// the same issuer.
func (s *Store) LinkIdentity(ctx context.Context, userID, issuer, subject string) error {
	owner, err := s.GetUserByIdentity(ctx, issuer, subject)
	if err == nil {
		if owner.ID == userID {
			return nil
		}
		return ErrIdentityTaken
	}
	if !errors.Is(err, ErrNotFound) {
		return err
	}
	tx, err := s.beginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM console_identity WHERE user_id = ? AND issuer = ?`), userID, issuer); err != nil {
		return err
	}
	if err := insertIdentity(ctx, s, tx, userID, issuer, subject); err != nil {
		return err
	}
	return tx.Commit()
}

// CreateUserWithIdentity inserts a user and its identity together, so a failed
// first sign-in never leaves an account nobody can use.
func (s *Store) CreateUserWithIdentity(ctx context.Context, u *ConsoleUser, issuer, subject string) error {
	tx, err := s.beginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := prepareUser(u); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.rebind(insertUserSQL), insertUserArgs(u)...); err != nil {
		return err
	}
	if err := insertIdentity(ctx, s, tx, u.ID, issuer, subject); err != nil {
		return err
	}
	u.SSO = true
	return tx.Commit()
}

func insertIdentity(ctx context.Context, s *Store, tx *sql.Tx, userID, issuer, subject string) error {
	now := utcNow()
	_, err := tx.ExecContext(ctx, s.rebind(`INSERT INTO console_identity
		(id, user_id, issuer, subject, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`),
		uuid.NewString(), userID, issuer, subject, now, now)
	return err
}

// UnlinkIdentities removes every identity of a user.
func (s *Store) UnlinkIdentities(ctx context.Context, userID string) error {
	_, err := s.exec(ctx, `DELETE FROM console_identity WHERE user_id = ?`, userID)
	return err
}
