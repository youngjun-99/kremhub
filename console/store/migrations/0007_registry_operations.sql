-- Registry policy, maintenance, notification, and supply-chain records.
-- Portable between PostgreSQL and SQLite.

ALTER TABLE registry_credential ADD COLUMN expires_at TIMESTAMP WITH TIME ZONE;

CREATE TABLE tag_immutability_rule (
    id TEXT PRIMARY KEY,
    repository_glob TEXT NOT NULL,
    tag_glob TEXT NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE INDEX idx_tag_immutability_rule_repository ON tag_immutability_rule (repository_glob, tag_glob);

CREATE TABLE garbage_collection_run (
    id TEXT PRIMARY KEY,
    status TEXT NOT NULL,
    dry_run BOOLEAN NOT NULL,
    details TEXT NOT NULL DEFAULT '',
    started_at TIMESTAMP WITH TIME ZONE,
    finished_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE INDEX idx_garbage_collection_run_created ON garbage_collection_run (created_at, id);

CREATE TABLE webhook_endpoint (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    url TEXT NOT NULL,
    events TEXT NOT NULL,
    signing_secret TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    allow_private BOOLEAN NOT NULL DEFAULT FALSE,
    timeout_seconds INTEGER NOT NULL DEFAULT 10,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE TABLE webhook_delivery (
    id TEXT PRIMARY KEY,
    endpoint_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    payload TEXT NOT NULL,
    status TEXT NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    response_code INTEGER,
    error TEXT NOT NULL DEFAULT '',
    next_attempt_at TIMESTAMP WITH TIME ZONE,
    delivered_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
    FOREIGN KEY (endpoint_id) REFERENCES webhook_endpoint(id) ON DELETE CASCADE
);
CREATE INDEX idx_webhook_delivery_endpoint_created ON webhook_delivery (endpoint_id, created_at, id);
CREATE INDEX idx_webhook_delivery_retry ON webhook_delivery (status, next_attempt_at);

CREATE TABLE artifact_scan (
    id TEXT PRIMARY KEY,
    repository TEXT NOT NULL,
    reference TEXT NOT NULL,
    digest TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL,
    critical_count INTEGER NOT NULL DEFAULT 0,
    high_count INTEGER NOT NULL DEFAULT 0,
    medium_count INTEGER NOT NULL DEFAULT 0,
    low_count INTEGER NOT NULL DEFAULT 0,
    unknown_count INTEGER NOT NULL DEFAULT 0,
    report TEXT NOT NULL DEFAULT '',
    sbom TEXT NOT NULL DEFAULT '',
    error TEXT NOT NULL DEFAULT '',
    started_at TIMESTAMP WITH TIME ZONE,
    finished_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE INDEX idx_artifact_scan_repository_created ON artifact_scan (repository, created_at, id);
CREATE INDEX idx_artifact_scan_status_created ON artifact_scan (status, created_at);
