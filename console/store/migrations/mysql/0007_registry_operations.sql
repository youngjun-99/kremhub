-- MySQL form of ../0007_registry_operations.sql.
-- Immutability globs are at most 512 characters and are indexed as a
-- unique pair, which only fits InnoDB's 3072-byte key limit as ASCII.
-- Repository names and tags are ASCII, so a glob that is not could never
-- match anything and is rejected by the server instead.

ALTER TABLE registry_credential ADD COLUMN expires_at DATETIME(6);

CREATE TABLE tag_immutability_rule (
    id VARCHAR(64) NOT NULL PRIMARY KEY,
    repository_glob VARCHAR(512) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    tag_glob VARCHAR(512) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    UNIQUE (repository_glob, tag_glob)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
CREATE INDEX idx_tag_immutability_rule_repository ON tag_immutability_rule (repository_glob, tag_glob);

CREATE TABLE garbage_collection_run (
    id VARCHAR(64) NOT NULL PRIMARY KEY,
    status VARCHAR(16) NOT NULL CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'rejected')),
    dry_run BOOLEAN NOT NULL CHECK (dry_run IN (TRUE, FALSE)),
    details TEXT NOT NULL DEFAULT (''),
    started_at DATETIME(6),
    finished_at DATETIME(6),
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
CREATE INDEX idx_garbage_collection_run_created ON garbage_collection_run (created_at, id);

CREATE TABLE webhook_endpoint (
    id VARCHAR(64) NOT NULL PRIMARY KEY,
    name TEXT NOT NULL,
    url TEXT NOT NULL,
    events TEXT NOT NULL CHECK (events <> ''),
    signing_secret TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE CHECK (enabled IN (TRUE, FALSE)),
    allow_private BOOLEAN NOT NULL DEFAULT FALSE CHECK (allow_private IN (TRUE, FALSE)),
    timeout_seconds INTEGER NOT NULL DEFAULT 10 CHECK (timeout_seconds BETWEEN 1 AND 30),
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
CREATE TABLE webhook_delivery (
    id VARCHAR(64) NOT NULL PRIMARY KEY,
    endpoint_id VARCHAR(64) NOT NULL,
    event_type VARCHAR(16) NOT NULL CHECK (event_type IN ('push', 'delete', 'retention', 'gc', 'scan')),
    payload LONGTEXT NOT NULL,
    status VARCHAR(16) NOT NULL CHECK (status IN ('queued', 'retrying', 'delivered', 'failed')),
    attempts INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    response_code INTEGER CHECK (response_code IS NULL OR response_code BETWEEN 100 AND 599),
    error TEXT NOT NULL DEFAULT (''),
    next_attempt_at DATETIME(6),
    delivered_at DATETIME(6),
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    FOREIGN KEY (endpoint_id) REFERENCES webhook_endpoint(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
CREATE INDEX idx_webhook_delivery_endpoint_created ON webhook_delivery (endpoint_id, created_at, id);
CREATE INDEX idx_webhook_delivery_retry ON webhook_delivery (status, next_attempt_at);

CREATE TABLE artifact_scan (
    id VARCHAR(64) NOT NULL PRIMARY KEY,
    repository VARCHAR(255) NOT NULL,
    reference TEXT NOT NULL,
    digest TEXT NOT NULL DEFAULT (''),
    status VARCHAR(16) NOT NULL CHECK (status IN ('queued', 'running', 'succeeded', 'failed')),
    critical_count INTEGER NOT NULL DEFAULT 0 CHECK (critical_count >= 0),
    high_count INTEGER NOT NULL DEFAULT 0 CHECK (high_count >= 0),
    medium_count INTEGER NOT NULL DEFAULT 0 CHECK (medium_count >= 0),
    low_count INTEGER NOT NULL DEFAULT 0 CHECK (low_count >= 0),
    unknown_count INTEGER NOT NULL DEFAULT 0 CHECK (unknown_count >= 0),
    report LONGTEXT NOT NULL DEFAULT (''),
    sbom LONGTEXT NOT NULL DEFAULT (''),
    error TEXT NOT NULL DEFAULT (''),
    started_at DATETIME(6),
    finished_at DATETIME(6),
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
CREATE INDEX idx_artifact_scan_repository_created ON artifact_scan (repository, created_at, id);
CREATE INDEX idx_artifact_scan_status_created ON artifact_scan (status, created_at);
