package store

import (
	"context"
	"strconv"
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
	ID        string
	Source    string
	Actor     string
	Action    string
	Detail    string
	IP        string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CreateAuditLog inserts an audit entry.
func (s *Store) CreateAuditLog(ctx context.Context, e *AuditLog) error {
	if e.ID == "" {
		e.ID = uuid.NewString()
	}
	e.CreatedAt = utcNow()
	e.UpdatedAt = e.CreatedAt
	_, err := s.exec(ctx, `INSERT INTO audit_log
		(id, source, actor, action, detail, ip, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, e.Source, e.Actor, e.Action, e.Detail, e.IP, e.CreatedAt, e.UpdatedAt)
	return err
}

// ListAuditLogs returns the newest entries, capped at limit.
func (s *Store) ListAuditLogs(ctx context.Context, limit int) ([]*AuditLog, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.query(ctx, `SELECT id, source, actor, action, detail, ip, created_at, updated_at
		FROM audit_log ORDER BY created_at DESC LIMIT `+strconv.Itoa(limit))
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
		if err := rows.Scan(&e.ID, &e.Source, &e.Actor, &e.Action, &e.Detail, &e.IP,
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
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.CreateAuditLog(ctx, &AuditLog{
			Source: source, Actor: actor, Action: action, Detail: detail, IP: ip,
		})
	}()
}
