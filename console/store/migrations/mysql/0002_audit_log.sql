-- MySQL form of ../0002_audit_log.sql.
-- Registry auth events record the username a client sent, so the text
-- columns are unbounded TEXT and the indexes on them use a prefix.
CREATE TABLE IF NOT EXISTS audit_log (
    id         VARCHAR(64) NOT NULL PRIMARY KEY,
    source     TEXT NOT NULL,
    actor      TEXT NOT NULL,
    action     TEXT NOT NULL,
    detail     TEXT NOT NULL DEFAULT (''),
    ip         TEXT NOT NULL DEFAULT (''),
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE INDEX idx_audit_log_created ON audit_log (created_at);
