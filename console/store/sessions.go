package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ConsoleSession is a revocable login session (nginx-proxy-guard's auth_session).
// The JWT only carries the session id; this row is the source of truth.
type ConsoleSession struct {
	ID         string
	UserID     string
	LastSeenAt time.Time
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	UserAgent  string
	IP         string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Active reports whether the session is usable at time t.
func (s *ConsoleSession) Active(t time.Time) bool {
	return s.RevokedAt == nil && t.Before(s.ExpiresAt)
}

const sessionColumns = `id, user_id, last_seen_at, expires_at, revoked_at, user_agent, ip, created_at, updated_at`

func scanSession(row interface{ Scan(...any) error }) (*ConsoleSession, error) {
	var (
		sess                                                   ConsoleSession
		lastSeenAt, expiresAt, revokedAt, createdAt, updatedAt timestamp
	)
	if err := row.Scan(&sess.ID, &sess.UserID, &lastSeenAt, &expiresAt,
		&revokedAt, &sess.UserAgent, &sess.IP, &createdAt, &updatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	sess.LastSeenAt = lastSeenAt.Time()
	sess.ExpiresAt = expiresAt.Time()
	sess.RevokedAt = revokedAt.Ptr()
	sess.CreatedAt = createdAt.Time()
	sess.UpdatedAt = updatedAt.Time()
	return &sess, nil
}

// CreateSession inserts a session. ID/timestamps are filled in.
func (s *Store) CreateSession(ctx context.Context, sess *ConsoleSession) error {
	if sess.ID == "" {
		sess.ID = uuid.NewString()
	}
	now := utcNow()
	sess.CreatedAt = now
	sess.UpdatedAt = now
	sess.LastSeenAt = now
	sess.ExpiresAt = sess.ExpiresAt.UTC()
	_, err := s.exec(ctx, `INSERT INTO console_session
		(id, user_id, last_seen_at, expires_at, revoked_at, user_agent, ip, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sess.ID, sess.UserID, sess.LastSeenAt, sess.ExpiresAt,
		nullTime(sess.RevokedAt), sess.UserAgent, sess.IP, sess.CreatedAt, sess.UpdatedAt)
	return err
}

// GetSession fetches a session by id.
func (s *Store) GetSession(ctx context.Context, id string) (*ConsoleSession, error) {
	return scanSession(s.queryRow(ctx, `SELECT `+sessionColumns+` FROM console_session WHERE id = ?`, id))
}

// ListSessionsByUser returns the user's non-revoked, unexpired sessions.
func (s *Store) ListSessionsByUser(ctx context.Context, userID string) ([]*ConsoleSession, error) {
	rows, err := s.query(ctx, `SELECT `+sessionColumns+` FROM console_session
		WHERE user_id = ? AND revoked_at IS NULL AND expires_at > ?
		ORDER BY last_seen_at DESC`, userID, utcNow())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*ConsoleSession
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sess)
	}
	return out, rows.Err()
}

// TouchSession extends the sliding expiry and bumps last_seen_at.
func (s *Store) TouchSession(ctx context.Context, id string, expiresAt time.Time) error {
	now := utcNow()
	_, err := s.exec(ctx, `UPDATE console_session SET last_seen_at = ?, expires_at = ?, updated_at = ? WHERE id = ?`,
		now, expiresAt.UTC(), now, id)
	return err
}

// RevokeSession marks one session revoked.
func (s *Store) RevokeSession(ctx context.Context, id string) error {
	now := utcNow()
	res, err := s.exec(ctx, `UPDATE console_session SET revoked_at = ?, updated_at = ? WHERE id = ? AND revoked_at IS NULL`,
		now, now, id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

// RevokeUserSessions revokes every session of a user except exceptID
// (pass "" to revoke all). Used on password change.
func (s *Store) RevokeUserSessions(ctx context.Context, userID, exceptID string) error {
	now := utcNow()
	_, err := s.exec(ctx, `UPDATE console_session SET revoked_at = ?, updated_at = ?
		WHERE user_id = ? AND id <> ? AND revoked_at IS NULL`,
		now, now, userID, exceptID)
	return err
}

// DeleteExpiredSessions garbage-collects sessions dead for more than 30 days.
func (s *Store) DeleteExpiredSessions(ctx context.Context) error {
	cutoff := utcNow().Add(-30 * 24 * time.Hour)
	_, err := s.exec(ctx, `DELETE FROM console_session WHERE expires_at < ? OR (revoked_at IS NOT NULL AND revoked_at < ?)`,
		cutoff, cutoff)
	return err
}
