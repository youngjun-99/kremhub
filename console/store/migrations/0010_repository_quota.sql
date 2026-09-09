-- Repository byte quotas, committed blob accounting, and short reservations.

CREATE TABLE repository_quota (
    repository TEXT PRIMARY KEY,
    limit_bytes BIGINT NOT NULL CHECK (limit_bytes > 0),
    used_bytes BIGINT NOT NULL DEFAULT 0 CHECK (used_bytes >= 0),
    initialized_at TIMESTAMP WITH TIME ZONE NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);

CREATE TABLE repository_quota_blob (
    repository TEXT NOT NULL,
    digest TEXT NOT NULL,
    size_bytes BIGINT NOT NULL CHECK (size_bytes >= 0),
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
    PRIMARY KEY (repository, digest),
    FOREIGN KEY (repository) REFERENCES repository_quota(repository) ON DELETE CASCADE
);

CREATE TABLE repository_quota_reservation (
    id TEXT PRIMARY KEY,
    repository TEXT NOT NULL,
    digest TEXT NOT NULL,
    size_bytes BIGINT NOT NULL CHECK (size_bytes >= 0),
    expires_at TIMESTAMP WITH TIME ZONE NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
    UNIQUE (repository, digest),
    FOREIGN KEY (repository) REFERENCES repository_quota(repository) ON DELETE CASCADE
);

CREATE INDEX idx_repository_quota_reservation_repository
    ON repository_quota_reservation (repository, expires_at);
