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
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	UserAgent  string
	IP         string
}

// Active reports whether the session is usable at time t.
func (s *ConsoleSession) Active(t time.Time) bool {
	return s.RevokedAt == nil && t.Before(s.ExpiresAt)
}

const sessionColumns = `id, user_id, created_at, last_seen_at, expires_at, revoked_at, user_agent, ip`

func scanSession(row interface{ Scan(...any) error }) (*ConsoleSession, error) {
	var (
		sess                             ConsoleSession
		createdAt, lastSeenAt, expiresAt int64
		revokedAt                        sql.NullInt64
	)
	if err := row.Scan(&sess.ID, &sess.UserID, &createdAt, &lastSeenAt, &expiresAt,
		&revokedAt, &sess.UserAgent, &sess.IP); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	sess.CreatedAt = fromMillis(createdAt)
	sess.LastSeenAt = fromMillis(lastSeenAt)
	sess.ExpiresAt = fromMillis(expiresAt)
	sess.RevokedAt = fromMillisPtr(revokedAt)
	return &sess, nil
}

// CreateSession inserts a session. ID/CreatedAt/LastSeenAt are filled in.
func (s *Store) CreateSession(ctx context.Context, sess *ConsoleSession) error {
	if sess.ID == "" {
		sess.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	sess.CreatedAt = now
	sess.LastSeenAt = now
	_, err := s.exec(ctx, `INSERT INTO console_session
		(id, user_id, created_at, last_seen_at, expires_at, revoked_at, user_agent, ip)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		sess.ID, sess.UserID, millis(sess.CreatedAt), millis(sess.LastSeenAt),
		millis(sess.ExpiresAt), millisPtr(sess.RevokedAt), sess.UserAgent, sess.IP)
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
		ORDER BY last_seen_at DESC`, userID, nowMillis())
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
	_, err := s.exec(ctx, `UPDATE console_session SET last_seen_at = ?, expires_at = ? WHERE id = ?`,
		nowMillis(), millis(expiresAt), id)
	return err
}

// RevokeSession marks one session revoked.
func (s *Store) RevokeSession(ctx context.Context, id string) error {
	res, err := s.exec(ctx, `UPDATE console_session SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`,
		nowMillis(), id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

// RevokeUserSessions revokes every session of a user except exceptID
// (pass "" to revoke all). Used on password change.
func (s *Store) RevokeUserSessions(ctx context.Context, userID, exceptID string) error {
	_, err := s.exec(ctx, `UPDATE console_session SET revoked_at = ?
		WHERE user_id = ? AND id <> ? AND revoked_at IS NULL`,
		nowMillis(), userID, exceptID)
	return err
}

// DeleteExpiredSessions garbage-collects sessions dead for more than 30 days.
func (s *Store) DeleteExpiredSessions(ctx context.Context) error {
	cutoff := time.Now().UTC().Add(-30 * 24 * time.Hour)
	_, err := s.exec(ctx, `DELETE FROM console_session WHERE expires_at < ? OR (revoked_at IS NOT NULL AND revoked_at < ?)`,
		millis(cutoff), millis(cutoff))
	return err
}

func nowMillis() int64 { return time.Now().UTC().UnixMilli() }
