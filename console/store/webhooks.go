package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

type WebhookEndpoint struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	URL            string    `json:"url"`
	Events         []string  `json:"events"`
	SigningSecret  string    `json:"-"`
	Enabled        bool      `json:"enabled"`
	AllowPrivate   bool      `json:"allowPrivate"`
	TimeoutSeconds int       `json:"timeoutSeconds"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}
type WebhookDelivery struct {
	ID            string     `json:"id"`
	EndpointID    string     `json:"endpointId"`
	EventType     string     `json:"eventType"`
	Payload       string     `json:"payload"`
	Status        string     `json:"status"`
	Attempts      int        `json:"attempts"`
	ResponseCode  *int       `json:"responseCode"`
	Error         string     `json:"error"`
	NextAttemptAt *time.Time `json:"nextAttemptAt"`
	DeliveredAt   *time.Time `json:"deliveredAt"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

func (s *Store) CreateWebhookEndpoint(ctx context.Context, e *WebhookEndpoint) error {
	if e.ID == "" {
		e.ID = uuid.NewString()
	}
	now := utcNow()
	e.CreatedAt = now
	e.UpdatedAt = now
	_, err := s.exec(ctx, `INSERT INTO webhook_endpoint (id,name,url,events,signing_secret,enabled,allow_private,timeout_seconds,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?,?)`, e.ID, e.Name, e.URL, strings.Join(e.Events, ","), e.SigningSecret, e.Enabled, e.AllowPrivate, e.TimeoutSeconds, now, now)
	return err
}
func (s *Store) UpdateWebhookEndpoint(ctx context.Context, e *WebhookEndpoint) error {
	e.UpdatedAt = utcNow()
	res, err := s.exec(ctx, `UPDATE webhook_endpoint SET name=?,url=?,events=?,enabled=?,allow_private=?,timeout_seconds=?,updated_at=? WHERE id=?`, e.Name, e.URL, strings.Join(e.Events, ","), e.Enabled, e.AllowPrivate, e.TimeoutSeconds, e.UpdatedAt, e.ID)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}
func (s *Store) RotateWebhookSecret(ctx context.Context, id, secret string) error {
	res, err := s.exec(ctx, `UPDATE webhook_endpoint SET signing_secret=?,updated_at=? WHERE id=?`, secret, utcNow(), id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}
func (s *Store) DeleteWebhookEndpoint(ctx context.Context, id string) error {
	res, err := s.exec(ctx, `DELETE FROM webhook_endpoint WHERE id=?`, id)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}
func scanEndpoint(row interface{ Scan(...any) error }) (*WebhookEndpoint, error) {
	var e WebhookEndpoint
	var events string
	var c, u timestamp
	if err := row.Scan(&e.ID, &e.Name, &e.URL, &events, &e.SigningSecret, &e.Enabled, &e.AllowPrivate, &e.TimeoutSeconds, &c, &u); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if events != "" {
		e.Events = strings.Split(events, ",")
	}
	e.CreatedAt = c.Time()
	e.UpdatedAt = u.Time()
	return &e, nil
}
func (s *Store) GetWebhookEndpoint(ctx context.Context, id string) (*WebhookEndpoint, error) {
	return scanEndpoint(s.queryRow(ctx, `SELECT id,name,url,events,signing_secret,enabled,allow_private,timeout_seconds,created_at,updated_at FROM webhook_endpoint WHERE id=?`, id))
}
func (s *Store) ListWebhookEndpoints(ctx context.Context) ([]*WebhookEndpoint, error) {
	rows, err := s.query(ctx, `SELECT id,name,url,events,signing_secret,enabled,allow_private,timeout_seconds,created_at,updated_at FROM webhook_endpoint ORDER BY created_at DESC,id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*WebhookEndpoint
	for rows.Next() {
		e, err := scanEndpoint(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) CreateWebhookDelivery(ctx context.Context, d *WebhookDelivery) error {
	if d.ID == "" {
		d.ID = uuid.NewString()
	}
	now := utcNow()
	d.CreatedAt = now
	d.UpdatedAt = now
	if d.Status == "" {
		d.Status = "queued"
	}
	_, err := s.exec(ctx, `INSERT INTO webhook_delivery (id,endpoint_id,event_type,payload,status,attempts,response_code,error,next_attempt_at,delivered_at,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`, d.ID, d.EndpointID, d.EventType, d.Payload, d.Status, d.Attempts, nil, d.Error, nullTime(d.NextAttemptAt), nullTime(d.DeliveredAt), now, now)
	return err
}
func (s *Store) UpdateWebhookDelivery(ctx context.Context, d *WebhookDelivery) error {
	var code any
	if d.ResponseCode != nil {
		code = *d.ResponseCode
	}
	res, err := s.exec(ctx, `UPDATE webhook_delivery SET status=?,attempts=?,response_code=?,error=?,next_attempt_at=?,delivered_at=?,updated_at=? WHERE id=?`, d.Status, d.Attempts, code, d.Error, nullTime(d.NextAttemptAt), nullTime(d.DeliveredAt), utcNow(), d.ID)
	if err != nil {
		return err
	}
	return requireRowAffected(res)
}
func scanDelivery(row interface{ Scan(...any) error }) (*WebhookDelivery, error) {
	var d WebhookDelivery
	var code sql.NullInt64
	var next, delivered, c, u timestamp
	if err := row.Scan(&d.ID, &d.EndpointID, &d.EventType, &d.Payload, &d.Status, &d.Attempts, &code, &d.Error, &next, &delivered, &c, &u); err != nil {
		return nil, err
	}
	if code.Valid {
		v := int(code.Int64)
		d.ResponseCode = &v
	}
	d.NextAttemptAt = next.Ptr()
	d.DeliveredAt = delivered.Ptr()
	d.CreatedAt = c.Time()
	d.UpdatedAt = u.Time()
	return &d, nil
}
func (s *Store) GetWebhookDelivery(ctx context.Context, id string) (*WebhookDelivery, error) {
	d, err := scanDelivery(s.queryRow(ctx, `SELECT id,endpoint_id,event_type,payload,status,attempts,response_code,error,next_attempt_at,delivered_at,created_at,updated_at FROM webhook_delivery WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return d, err
}
func (s *Store) ListWebhookDeliveries(ctx context.Context, endpointID string, limit int, cursor string) ([]*WebhookDelivery, string, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	at, id, err := decodeCursor(cursor)
	if err != nil {
		return nil, "", err
	}
	q := `SELECT id,endpoint_id,event_type,payload,status,attempts,response_code,error,next_attempt_at,delivered_at,created_at,updated_at FROM webhook_delivery WHERE endpoint_id=?`
	args := []any{endpointID}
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
	var out []*WebhookDelivery
	for rows.Next() {
		d, e := scanDelivery(rows)
		if e != nil {
			return nil, "", e
		}
		out = append(out, d)
	}
	next := ""
	if len(out) > limit {
		last := out[limit-1]
		next = encodeCursor(last.CreatedAt, last.ID)
		out = out[:limit]
	}
	return out, next, rows.Err()
}
func (s *Store) ListDueWebhookDeliveries(ctx context.Context, limit int) ([]*WebhookDelivery, error) {
	rows, err := s.query(ctx, `SELECT id,endpoint_id,event_type,payload,status,attempts,response_code,error,next_attempt_at,delivered_at,created_at,updated_at FROM webhook_delivery WHERE status IN ('queued','retrying') AND (next_attempt_at IS NULL OR next_attempt_at <= ?) ORDER BY created_at LIMIT ?`, utcNow(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*WebhookDelivery
	for rows.Next() {
		d, e := scanDelivery(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
