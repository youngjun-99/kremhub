-- audit log: console actions and registry auth events, purged by the
-- maintenance retention setting (log_retention_days).
CREATE TABLE IF NOT EXISTS audit_log (
    id         TEXT PRIMARY KEY,
    source     TEXT NOT NULL,
    actor      TEXT NOT NULL,
    action     TEXT NOT NULL,
    detail     TEXT NOT NULL DEFAULT '',
    ip         TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_audit_log_created ON audit_log (created_at);
