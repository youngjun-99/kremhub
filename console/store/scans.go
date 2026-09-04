package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
)

const (
	SettingScanOnPush         = "scan_on_push"
	SettingScanTimeoutSeconds = "scan_timeout_seconds"
)

type ArtifactScan struct {
	ID            string     `json:"id"`
	Repository    string     `json:"repository"`
	Reference     string     `json:"reference"`
	Digest        string     `json:"digest"`
	Status        string     `json:"status"`
	CriticalCount int        `json:"criticalCount"`
	HighCount     int        `json:"highCount"`
	MediumCount   int        `json:"mediumCount"`
	LowCount      int        `json:"lowCount"`
	UnknownCount  int        `json:"unknownCount"`
	Report        string     `json:"report,omitempty"`
	SBOM          string     `json:"sbom,omitempty"`
	Error         string     `json:"error"`
	StartedAt     *time.Time `json:"startedAt"`
	FinishedAt    *time.Time `json:"finishedAt"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

func (s *Store) CreateArtifactScan(ctx context.Context, x *ArtifactScan) error {
	if x.ID == "" {
		x.ID = uuid.NewString()
	}
	x.Status = "queued"
	x.CreatedAt = utcNow()
	x.UpdatedAt = x.CreatedAt
	_, err := s.exec(ctx, `INSERT INTO artifact_scan (id,repository,reference,digest,status,critical_count,high_count,medium_count,low_count,unknown_count,report,sbom,error,started_at,finished_at,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, x.ID, x.Repository, x.Reference, x.Digest, x.Status, 0, 0, 0, 0, 0, "", "", "", nil, nil, x.CreatedAt, x.UpdatedAt)
	return err
}
func (s *Store) FailInterruptedArtifactScans(ctx context.Context) error {
	_, err := s.exec(ctx, `UPDATE artifact_scan SET status='failed', error='interrupted by process restart', finished_at=?, updated_at=? WHERE status IN ('queued','running')`, utcNow(), utcNow())
	return err
}
func (s *Store) UpdateArtifactScan(ctx context.Context, x *ArtifactScan) error {
	res, err := s.exec(ctx, `UPDATE artifact_scan SET digest=?,status=?,critical_count=?,high_count=?,medium_count=?,low_count=?,unknown_count=?,report=?,sbom=?,error=?,started_at=?,finished_at=?,updated_at=? WHERE id=?`, x.Digest, x.Status, x.CriticalCount, x.HighCount, x.MediumCount, x.LowCount, x.UnknownCount, x.Report, x.SBOM, x.Error, nullTime(x.StartedAt), nullTime(x.FinishedAt), utcNow(), x.ID)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}
func scanArtifact(row interface{ Scan(...any) error }) (*ArtifactScan, error) {
	var x ArtifactScan
	var started, finished, c, u timestamp
	if err := row.Scan(&x.ID, &x.Repository, &x.Reference, &x.Digest, &x.Status, &x.CriticalCount, &x.HighCount, &x.MediumCount, &x.LowCount, &x.UnknownCount, &x.Report, &x.SBOM, &x.Error, &started, &finished, &c, &u); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	x.StartedAt = started.Ptr()
	x.FinishedAt = finished.Ptr()
	x.CreatedAt = c.Time()
	x.UpdatedAt = u.Time()
	return &x, nil
}

const scanColumns = `id,repository,reference,digest,status,critical_count,high_count,medium_count,low_count,unknown_count,report,sbom,error,started_at,finished_at,created_at,updated_at`

func (s *Store) GetArtifactScan(ctx context.Context, id string) (*ArtifactScan, error) {
	return scanArtifact(s.queryRow(ctx, `SELECT `+scanColumns+` FROM artifact_scan WHERE id=?`, id))
}
func (s *Store) ListArtifactScans(ctx context.Context, repository string, limit int, cursor string) ([]*ArtifactScan, string, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	at, id, err := decodeCursor(cursor)
	if err != nil {
		return nil, "", err
	}
	q := `SELECT ` + scanColumns + ` FROM artifact_scan WHERE (? = '' OR repository = ?)`
	args := []any{repository, repository}
	if !at.IsZero() {
		q += ` AND (created_at < ? OR (created_at = ? AND id < ?))`
		args = append(args, at, at, id)
	}
	q += ` ORDER BY created_at DESC,id DESC LIMIT ?`
	args = append(args, limit+1)
	rows, err := s.query(ctx, q, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	var out []*ArtifactScan
	for rows.Next() {
		x, e := scanArtifact(rows)
		if e != nil {
			return nil, "", e
		}
		out = append(out, x)
	}
	next := ""
	if len(out) > limit {
		last := out[limit-1]
		next = encodeCursor(last.CreatedAt, last.ID)
		out = out[:limit]
	}
	return out, next, rows.Err()
}
