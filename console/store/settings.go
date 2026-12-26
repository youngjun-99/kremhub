package store

import (
	"context"
	"database/sql"
	"errors"
)

// The key column is quoted as "key" because KEY is a reserved word in
// MySQL, whose sessions run with ANSI_QUOTES. The quotes name the same
// column on PostgreSQL and SQLite.

// GetSetting returns the value for key, or ErrNotFound.
func (s *Store) GetSetting(ctx context.Context, key string) (string, error) {
	var v string
	err := s.queryRow(ctx, `SELECT value FROM console_setting WHERE "key" = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return v, err
}

// SetSetting upserts a key/value pair.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	now := utcNow()
	_, err := s.exec(ctx, `INSERT INTO console_setting ("key", value, created_at, updated_at) VALUES (?, ?, ?, ?)`+
		s.upsert(`"key"`, `value = excluded.value, updated_at = excluded.updated_at`),
		key, value, now, now)
	return err
}
