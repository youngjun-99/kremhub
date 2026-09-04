package store

import (
	"context"
	"time"

	"github.com/google/uuid"
)

const (
	SettingGCEnabled         = "gc_enabled"
	SettingGCIntervalMinutes = "gc_interval_minutes"
	SettingGCDryRun          = "gc_dry_run"
)

type GCRun struct {
	ID         string     `json:"id"`
	Status     string     `json:"status"`
	DryRun     bool       `json:"dryRun"`
	Details    string     `json:"details"`
	StartedAt  *time.Time `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

func (s *Store) CreateGCRun(ctx context.Context, run *GCRun) error {
	if run.ID == "" {
		run.ID = uuid.NewString()
	}
	run.Status = "queued"
	run.CreatedAt = utcNow()
	run.UpdatedAt = run.CreatedAt
	_, err := s.exec(ctx, `INSERT INTO garbage_collection_run
		(id, status, dry_run, details, started_at, finished_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		run.ID, run.Status, run.DryRun, run.Details, nullTime(run.StartedAt), nullTime(run.FinishedAt), run.CreatedAt, run.UpdatedAt)
	return err
}

func (s *Store) FailInterruptedGCRuns(ctx context.Context) error {
	_, err := s.exec(ctx, `UPDATE garbage_collection_run SET status='failed', details='interrupted by process restart', finished_at=?, updated_at=? WHERE status IN ('queued','running')`, utcNow(), utcNow())
	return err
}

func (s *Store) UpdateGCRun(ctx context.Context, id, status, details string, startedAt, finishedAt *time.Time) error {
	res, err := s.exec(ctx, `UPDATE garbage_collection_run SET status = ?, details = ?, started_at = ?, finished_at = ?, updated_at = ? WHERE id = ?`, status, details, nullTime(startedAt), nullTime(finishedAt), utcNow(), id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}

func (s *Store) ListGCRuns(ctx context.Context, limit int, cursor string) ([]*GCRun, string, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	at, id, err := decodeCursor(cursor)
	if err != nil {
		return nil, "", err
	}
	query := `SELECT id, status, dry_run, details, started_at, finished_at, created_at, updated_at FROM garbage_collection_run`
	args := []any{}
	if !at.IsZero() {
		query += ` WHERE (created_at < ? OR (created_at = ? AND id < ?))`
		args = append(args, at, at, id)
	}
	query += ` ORDER BY created_at DESC, id DESC LIMIT ?`
	args = append(args, limit+1)
	rows, err := s.query(ctx, query, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	var out []*GCRun
	for rows.Next() {
		var run GCRun
		var started, finished, created, updated timestamp
		if err := rows.Scan(&run.ID, &run.Status, &run.DryRun, &run.Details, &started, &finished, &created, &updated); err != nil {
			return nil, "", err
		}
		run.StartedAt, run.FinishedAt, run.CreatedAt, run.UpdatedAt = started.Ptr(), finished.Ptr(), created.Time(), updated.Time()
		out = append(out, &run)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(out) > limit {
		last := out[limit-1]
		next = encodeCursor(last.CreatedAt, last.ID)
		out = out[:limit]
	}
	return out, next, nil
}
