package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"

	"github.com/distribution/distribution/v3/internal/repositoryname"
)

const quotaReservationTTL = 10 * time.Minute

type RepositoryQuota struct {
	Repository    string    `json:"repository"`
	LimitBytes    int64     `json:"limitBytes"`
	UsedBytes     int64     `json:"usedBytes"`
	ReservedBytes int64     `json:"reservedBytes"`
	InitializedAt time.Time `json:"initializedAt"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type QuotaReservation struct {
	ID         string
	Repository string
	Digest     string
	SizeBytes  int64
}

type QuotaExceededError struct {
	CurrentBytes int64
	LimitBytes   int64
	UploadBytes  int64
}

func (e *QuotaExceededError) Error() string {
	return fmt.Sprintf("repository quota exceeded: current usage %d bytes, limit %d bytes, upload %d bytes", e.CurrentBytes, e.LimitBytes, e.UploadBytes)
}

func scanRepositoryQuota(row interface{ Scan(...any) error }) (*RepositoryQuota, error) {
	var quota RepositoryQuota
	var initializedAt, createdAt, updatedAt timestamp
	if err := row.Scan(&quota.Repository, &quota.LimitBytes, &quota.UsedBytes, &quota.ReservedBytes, &initializedAt, &createdAt, &updatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	quota.InitializedAt = initializedAt.Time()
	quota.CreatedAt = createdAt.Time()
	quota.UpdatedAt = updatedAt.Time()
	return &quota, nil
}

func (s *Store) GetRepositoryQuota(ctx context.Context, repository string) (*RepositoryQuota, error) {
	return scanRepositoryQuota(s.queryRow(ctx, `SELECT q.repository, q.limit_bytes, q.used_bytes,
		COALESCE((SELECT SUM(r.size_bytes) FROM repository_quota_reservation r WHERE r.repository = q.repository AND r.expires_at > ?), 0),
		q.initialized_at, q.created_at, q.updated_at FROM repository_quota q WHERE q.repository = ?`, utcNow(), repository))
}

func (s *Store) ListRepositoryQuotas(ctx context.Context) ([]*RepositoryQuota, error) {
	rows, err := s.query(ctx, `SELECT q.repository, q.limit_bytes, q.used_bytes,
		COALESCE((SELECT SUM(r.size_bytes) FROM repository_quota_reservation r WHERE r.repository = q.repository AND r.expires_at > ?), 0),
		q.initialized_at, q.created_at, q.updated_at FROM repository_quota q ORDER BY q.repository`, utcNow())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var quotas []*RepositoryQuota
	for rows.Next() {
		quota, err := scanRepositoryQuota(rows)
		if err != nil {
			return nil, err
		}
		quotas = append(quotas, quota)
	}
	return quotas, rows.Err()
}

// SetRepositoryQuota replaces the baseline with a pause-protected inventory.
func (s *Store) SetRepositoryQuota(ctx context.Context, repository string, limitBytes int64, blobs map[string]int64) error {
	repository, err := repositoryname.Normalize(repository)
	if err != nil {
		return errors.New("invalid repository name")
	}
	if limitBytes <= 0 {
		return errors.New("limitBytes must be greater than zero")
	}
	var usedBytes int64
	for digest, size := range blobs {
		if digest == "" || size < 0 || usedBytes > math.MaxInt64-size {
			return errors.New("invalid repository blob inventory")
		}
		usedBytes += size
	}
	now := utcNow()
	tx, err := s.beginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, s.rebind(`INSERT INTO repository_quota
		(repository, limit_bytes, used_bytes, initialized_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`+
		s.upsert(`repository`, `limit_bytes = excluded.limit_bytes, used_bytes = excluded.used_bytes,
			initialized_at = excluded.initialized_at, updated_at = excluded.updated_at`)),
		repository, limitBytes, usedBytes, now, now, now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM repository_quota_reservation WHERE repository = ?`), repository); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM repository_quota_blob WHERE repository = ?`), repository); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, s.rebind(`INSERT INTO repository_quota_blob
		(repository, digest, size_bytes, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`))
	if err != nil {
		return err
	}
	defer stmt.Close()
	for digest, size := range blobs {
		if _, err := stmt.ExecContext(ctx, repository, digest, size, now, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) DeleteRepositoryQuota(ctx context.Context, repository string) error {
	res, err := s.exec(ctx, `DELETE FROM repository_quota WHERE repository = ?`, repository)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

func (s *Store) quotaLockQuery() string {
	query := `SELECT limit_bytes, used_bytes FROM repository_quota WHERE repository = ?`
	if s.dialect != SQLite {
		query += ` FOR UPDATE`
	}
	return s.rebind(query)
}

// quotaTxOptions is the isolation every quota-row critical section runs at.
// Under READ COMMITTED, a transaction that waited for the quota-row lock
// reads what the previous holder committed. PostgreSQL defaults to it, and
// MySQL needs it spelled out: its REPEATABLE READ default would read from an
// older snapshot. SQLite has one connection per Store, so its writes are
// serialized anyway and the driver ignores the level.
var quotaTxOptions = &sql.TxOptions{Isolation: sql.LevelReadCommitted}

// ReserveQuotaBlob atomically includes concurrent commits in the limit check.
// A nil reservation means the repository is unlimited or already has the blob.
func (s *Store) ReserveQuotaBlob(ctx context.Context, repository, digest, reservationID string, sizeBytes int64) (*QuotaReservation, error) {
	if sizeBytes < 0 {
		return nil, errors.New("invalid upload size")
	}
	if reservationID == "" {
		reservationID = uuid.NewString()
	}
	// The quota-row lock plus READ COMMITTED makes a waiter see reservations
	// committed by the preceding holder (see quotaTxOptions).
	tx, err := s.beginTx(ctx, quotaTxOptions)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var limitBytes, usedBytes int64
	if err := tx.QueryRowContext(ctx, s.quotaLockQuery(), repository).Scan(&limitBytes, &usedBytes); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, tx.Commit()
		}
		return nil, err
	}
	now := utcNow()
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM repository_quota_reservation WHERE repository = ? AND expires_at <= ?`), repository, now); err != nil {
		return nil, err
	}
	var exists int
	if err := tx.QueryRowContext(ctx, s.rebind(`SELECT COUNT(*) FROM repository_quota_blob WHERE repository = ? AND digest = ?`), repository, digest).Scan(&exists); err != nil {
		return nil, err
	}
	if exists > 0 {
		return nil, tx.Commit()
	}
	var reservedBytes int64
	if err := tx.QueryRowContext(ctx, s.rebind(`SELECT COALESCE(SUM(size_bytes), 0) FROM repository_quota_reservation WHERE repository = ?`), repository).Scan(&reservedBytes); err != nil {
		return nil, err
	}
	if reservedBytes > math.MaxInt64-usedBytes {
		return nil, errors.New("repository quota accounting overflow")
	}
	currentBytes := usedBytes + reservedBytes
	if sizeBytes > limitBytes-currentBytes {
		return nil, &QuotaExceededError{CurrentBytes: currentBytes, LimitBytes: limitBytes, UploadBytes: sizeBytes}
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`INSERT INTO repository_quota_reservation
		(id, repository, digest, size_bytes, expires_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`),
		reservationID, repository, digest, sizeBytes, now.Add(quotaReservationTTL), now, now); err != nil {
		return nil, fmt.Errorf("quota reservation conflict: current usage %d bytes, limit %d bytes", currentBytes, limitBytes)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &QuotaReservation{ID: reservationID, Repository: repository, Digest: digest, SizeBytes: sizeBytes}, nil
}

func (s *Store) FinalizeQuotaReservation(ctx context.Context, reservation *QuotaReservation) error {
	if reservation == nil {
		return nil
	}
	tx, err := s.beginTx(ctx, quotaTxOptions)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var limit, used int64
	if err := tx.QueryRowContext(ctx, s.quotaLockQuery(), reservation.Repository).Scan(&limit, &used); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return tx.Commit()
		}
		return err
	}
	var digest string
	var size int64
	if err := tx.QueryRowContext(ctx, s.rebind(`SELECT digest, size_bytes FROM repository_quota_reservation WHERE id = ? AND repository = ?`), reservation.ID, reservation.Repository).Scan(&digest, &size); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return tx.Commit()
		}
		return err
	}
	now := utcNow()
	insertBlob := `INSERT INTO repository_quota_blob
		(repository, digest, size_bytes, created_at, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (repository, digest) DO NOTHING`
	if s.dialect == MySQL {
		// MySQL has no DO NOTHING. IGNORE also turns other errors into
		// warnings, but here a duplicate key is the only one left: the
		// locked quota row satisfies the foreign key and every value was
		// already stored once in the reservation row.
		insertBlob = `INSERT IGNORE INTO repository_quota_blob
		(repository, digest, size_bytes, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`
	}
	res, err := tx.ExecContext(ctx, s.rebind(insertBlob), reservation.Repository, digest, size, now, now)
	if err != nil {
		return err
	}
	inserted, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if inserted > 0 {
		if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE repository_quota SET used_bytes = used_bytes + ?, updated_at = ? WHERE repository = ?`), size, now, reservation.Repository); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM repository_quota_reservation WHERE id = ?`), reservation.ID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ReleaseQuotaReservation(ctx context.Context, reservation *QuotaReservation) error {
	if reservation == nil {
		return nil
	}
	_, err := s.exec(ctx, `DELETE FROM repository_quota_reservation WHERE id = ?`, reservation.ID)
	return err
}

func (s *Store) RemoveRepositoryQuotaBlob(ctx context.Context, repository, digest string) error {
	tx, err := s.beginTx(ctx, quotaTxOptions)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var limit, used int64
	if err := tx.QueryRowContext(ctx, s.quotaLockQuery(), repository).Scan(&limit, &used); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return tx.Commit()
		}
		return err
	}
	var size int64
	if err := tx.QueryRowContext(ctx, s.rebind(`SELECT size_bytes FROM repository_quota_blob WHERE repository = ? AND digest = ?`), repository, digest).Scan(&size); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return tx.Commit()
		}
		return err
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM repository_quota_blob WHERE repository = ? AND digest = ?`), repository, digest); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE repository_quota SET used_bytes = CASE WHEN used_bytes >= ? THEN used_bytes - ? ELSE 0 END, updated_at = ? WHERE repository = ?`), size, size, utcNow(), repository); err != nil {
		return err
	}
	return tx.Commit()
}
