-- MySQL form of ../0009_tag_retention.sql.

CREATE TABLE tag_retention_rule (
    id VARCHAR(64) NOT NULL PRIMARY KEY,
    repository VARCHAR(255) NOT NULL UNIQUE,
    keep_count INTEGER NOT NULL DEFAULT 0 CHECK (keep_count BETWEEN 0 AND 10000),
    preserve_regex TEXT NOT NULL DEFAULT (''),
    untagged_days INTEGER NOT NULL DEFAULT 0 CHECK (untagged_days BETWEEN 0 AND 36500),
    enabled BOOLEAN NOT NULL DEFAULT FALSE CHECK (enabled IN (TRUE, FALSE)),
    previewed_at DATETIME(6),
    last_run_at DATETIME(6),
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE INDEX idx_tag_retention_rule_enabled
    ON tag_retention_rule (enabled, updated_at, id);

CREATE TABLE registry_manifest_state (
    repository VARCHAR(255) NOT NULL,
    digest VARCHAR(255) NOT NULL,
    unreferenced_at DATETIME(6),
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    PRIMARY KEY (repository, digest)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE INDEX idx_registry_manifest_state_unreferenced
    ON registry_manifest_state (repository, unreferenced_at);

CREATE TABLE registry_tag_state (
    repository VARCHAR(255) NOT NULL,
    tag VARCHAR(255) NOT NULL,
    digest VARCHAR(255) NOT NULL,
    pushed_at DATETIME(6),
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    PRIMARY KEY (repository, tag),
    FOREIGN KEY (repository, digest)
        REFERENCES registry_manifest_state(repository, digest) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE INDEX idx_registry_tag_state_manifest
    ON registry_tag_state (repository, digest);
CREATE INDEX idx_registry_tag_state_push_order
    ON registry_tag_state (repository, pushed_at, tag);
