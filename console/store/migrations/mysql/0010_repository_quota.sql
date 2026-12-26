-- MySQL form of ../0010_repository_quota.sql.

CREATE TABLE repository_quota (
    repository VARCHAR(255) NOT NULL PRIMARY KEY,
    limit_bytes BIGINT NOT NULL CHECK (limit_bytes > 0),
    used_bytes BIGINT NOT NULL DEFAULT 0 CHECK (used_bytes >= 0),
    initialized_at DATETIME(6) NOT NULL,
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE repository_quota_blob (
    repository VARCHAR(255) NOT NULL,
    digest VARCHAR(255) NOT NULL,
    size_bytes BIGINT NOT NULL CHECK (size_bytes >= 0),
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    PRIMARY KEY (repository, digest),
    FOREIGN KEY (repository) REFERENCES repository_quota(repository) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE repository_quota_reservation (
    id VARCHAR(64) NOT NULL PRIMARY KEY,
    repository VARCHAR(255) NOT NULL,
    digest VARCHAR(255) NOT NULL,
    size_bytes BIGINT NOT NULL CHECK (size_bytes >= 0),
    expires_at DATETIME(6) NOT NULL,
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    UNIQUE (repository, digest),
    FOREIGN KEY (repository) REFERENCES repository_quota(repository) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE INDEX idx_repository_quota_reservation_repository
    ON repository_quota_reservation (repository, expires_at);
