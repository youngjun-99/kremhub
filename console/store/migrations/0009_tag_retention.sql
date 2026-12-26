-- Repository tag retention rules and registry push-time state.
-- Rules are disabled until an administrator previews and enables them.

CREATE TABLE tag_retention_rule (
    id TEXT PRIMARY KEY,
    repository TEXT NOT NULL UNIQUE,
    keep_count INTEGER NOT NULL DEFAULT 0 CHECK (keep_count BETWEEN 0 AND 10000),
    preserve_regex TEXT NOT NULL DEFAULT '',
    untagged_days INTEGER NOT NULL DEFAULT 0 CHECK (untagged_days BETWEEN 0 AND 36500),
    enabled BOOLEAN NOT NULL DEFAULT FALSE CHECK (enabled IN (TRUE, FALSE)),
    previewed_at TIMESTAMP WITH TIME ZONE,
    last_run_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);

CREATE INDEX idx_tag_retention_rule_enabled
    ON tag_retention_rule (enabled, updated_at, id);

CREATE TABLE registry_manifest_state (
    repository TEXT NOT NULL,
    digest TEXT NOT NULL,
    unreferenced_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
    PRIMARY KEY (repository, digest)
);

CREATE INDEX idx_registry_manifest_state_unreferenced
    ON registry_manifest_state (repository, unreferenced_at);

CREATE TABLE registry_tag_state (
    repository TEXT NOT NULL,
    tag TEXT NOT NULL,
    digest TEXT NOT NULL,
    pushed_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
    PRIMARY KEY (repository, tag),
    FOREIGN KEY (repository, digest)
        REFERENCES registry_manifest_state(repository, digest) ON DELETE CASCADE
);

CREATE INDEX idx_registry_tag_state_manifest
    ON registry_tag_state (repository, digest);
CREATE INDEX idx_registry_tag_state_push_order
    ON registry_tag_state (repository, pushed_at, tag);
