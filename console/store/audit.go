package store

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Audit log sources.
const (
	AuditSourceConsole  = "console"
	AuditSourceRegistry = "registry"
)

// SettingLogRetentionDays is the console_setting key for audit log retention.
const SettingLogRetentionDays = "log_retention_days"

// DefaultLogRetentionDays keeps audit logs for 30 days unless configured.
const DefaultLogRetentionDays = 30

// AuditLog is one recorded console action or registry auth event.
type AuditLog struct {
	ID               string
	Source           string
	Actor            string
	Action           string
	Detail           string
	IP               string
	TargetRepository string
	Outcome          string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// CreateAuditLog inserts an audit entry.
func (s *Store) CreateAuditLog(ctx context.Context, e *AuditLog) error {
	if e.ID == "" {
		e.ID = uuid.NewString()
	}
	e.CreatedAt = utcNow()
	e.UpdatedAt = e.CreatedAt
	if e.Outcome == "" {
		e.Outcome = "success"
	}
	_, err := s.exec(ctx, `INSERT INTO audit_log
		(id, source, actor, action, detail, ip, target_repository, outcome, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, e.Source, e.Actor, e.Action, e.Detail, e.IP, e.TargetRepository, e.Outcome, e.CreatedAt, e.UpdatedAt)
	return err
}

type AuditLogFilter struct {
	Actor, Action, TargetRepository, Outcome string
	From, To                                 *time.Time
	CursorTime                               *time.Time
	CursorID                                 string
	Limit                                    int
}

// ListAuditLogs returns a stable keyset page, newest first.
func (s *Store) ListAuditLogs(ctx context.Context, f AuditLogFilter) ([]*AuditLog, error) {
	limit := f.Limit
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	where := []string{"1 = 1"}
	args := []any{}
	addEqual := func(column, value string) {
		if value != "" {
			where = append(where, column+" = ?")
			args = append(args, value)
		}
	}
	addEqual("actor", f.Actor)
	addEqual("action", f.Action)
	addEqual("target_repository", f.TargetRepository)
	addEqual("outcome", f.Outcome)
	if f.From != nil {
		where = append(where, "created_at >= ?")
		args = append(args, f.From.UTC())
	}
	if f.To != nil {
		where = append(where, "created_at <= ?")
		args = append(args, f.To.UTC())
	}
	if f.CursorTime != nil && f.CursorID != "" {
		where = append(where, "(created_at < ? OR (created_at = ? AND id < ?))")
		args = append(args, f.CursorTime.UTC(), f.CursorTime.UTC(), f.CursorID)
	}
	args = append(args, limit)
	rows, err := s.query(ctx, `SELECT id, source, actor, action, detail, ip, target_repository, outcome, created_at, updated_at
		FROM audit_log WHERE `+strings.Join(where, " AND ")+` ORDER BY created_at DESC, id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*AuditLog
	for rows.Next() {
		var (
			e                    AuditLog
			createdAt, updatedAt timestamp
		)
		if err := rows.Scan(&e.ID, &e.Source, &e.Actor, &e.Action, &e.Detail, &e.IP, &e.TargetRepository, &e.Outcome,
			&createdAt, &updatedAt); err != nil {
			return nil, err
		}
		e.CreatedAt = createdAt.Time()
		e.UpdatedAt = updatedAt.Time()
		out = append(out, &e)
	}
	return out, rows.Err()
}

// DeleteAuditLogsBefore purges entries older than cutoff (retention cleanup).
func (s *Store) DeleteAuditLogsBefore(ctx context.Context, cutoff time.Time) error {
	_, err := s.exec(ctx, `DELETE FROM audit_log WHERE created_at < ?`, cutoff.UTC())
	return err
}

// LogRetentionDays reads the configured audit retention (default 30 days).
func (s *Store) LogRetentionDays(ctx context.Context) int {
	v, err := s.GetSetting(ctx, SettingLogRetentionDays)
	if err != nil {
		return DefaultLogRetentionDays
	}
	days, err := strconv.Atoi(v)
	if err != nil || days < 1 {
		return DefaultLogRetentionDays
	}
	return days
}

// Audit fire-and-forgets an audit entry off the request path. Errors are
// swallowed — logging must never break the operation being logged.
func (s *Store) Audit(source, actor, action, detail, ip string) {
	s.AuditEvent(AuditLog{Source: source, Actor: actor, Action: action, Detail: detail, IP: ip, Outcome: "success"})
}

// AuditEvent records a structured event off the request path.
func (s *Store) AuditEvent(event AuditLog) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.CreateAuditLog(ctx, &event)
	}()
}
