package store

import (
	"context"
	"database/sql"
	"errors"
)

// GetSetting returns the value for key, or ErrNotFound.
func (s *Store) GetSetting(ctx context.Context, key string) (string, error) {
	var v string
	err := s.queryRow(ctx, `SELECT value FROM console_setting WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return v, err
}

// SetSetting upserts a key/value pair. ON CONFLICT works on both
// postgres and sqlite (>= 3.24).
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	now := utcNow()
	_, err := s.exec(ctx, `INSERT INTO console_setting (key, value, created_at, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		key, value, now, now)
	return err
}
