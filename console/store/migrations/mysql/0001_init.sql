-- MySQL form of ../0001_init.sql. Every file in this directory mirrors the
-- portable migration of the same name and records the same version.
-- How the MySQL forms differ from the portable DDL:
--   * DATETIME(6) stands in for TIMESTAMP WITH TIME ZONE. The store writes
--     UTC and runs the session with time_zone +00:00.
--   * MySQL cannot key or uniquely index unbounded TEXT, so keys use
--     VARCHAR sized to what the console accepts. Free-form columns stay TEXT
--     (LONGTEXT for reports and payloads) with expression defaults.
--   * utf8mb4_0900_bin keeps comparisons case-sensitive, accent-sensitive
--     and free of trailing-space padding, as they are on PostgreSQL.
--   * Partial and expression indexes become functional indexes.
--   * MySQL has no CREATE INDEX IF NOT EXISTS. The runner instead skips
--     "already exists" errors, because MySQL commits each DDL statement
--     on its own and an interrupted migration runs again from its start.
-- NOTE: no semicolons in comments (the migration runner splits on them).

CREATE TABLE IF NOT EXISTS registry_credential (
    id            VARCHAR(64) NOT NULL PRIMARY KEY,
    username      VARCHAR(255) NOT NULL UNIQUE,
    description   TEXT NOT NULL DEFAULT (''),
    password_hash TEXT NOT NULL,
    can_push      BOOLEAN NOT NULL DEFAULT FALSE,
    scope         TEXT NOT NULL DEFAULT ('*'),
    is_system     BOOLEAN NOT NULL DEFAULT FALSE,
    disabled_at   DATETIME(6),
    last_used_at  DATETIME(6),
    created_at    DATETIME(6) NOT NULL,
    updated_at    DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS console_user (
    id                   VARCHAR(64) NOT NULL PRIMARY KEY,
    username             VARCHAR(255) NOT NULL UNIQUE,
    display_name         TEXT NOT NULL DEFAULT (''),
    password_hash        TEXT NOT NULL,
    must_change_password BOOLEAN NOT NULL DEFAULT FALSE,
    password_changed_at  DATETIME(6) NOT NULL,
    created_at           DATETIME(6) NOT NULL,
    updated_at           DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS console_session (
    id           VARCHAR(64) NOT NULL PRIMARY KEY,
    user_id      VARCHAR(64) NOT NULL,
    last_seen_at DATETIME(6) NOT NULL,
    expires_at   DATETIME(6) NOT NULL,
    revoked_at   DATETIME(6),
    user_agent   TEXT NOT NULL DEFAULT (''),
    ip           TEXT NOT NULL DEFAULT (''),
    created_at   DATETIME(6) NOT NULL,
    updated_at   DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE INDEX idx_console_session_user ON console_session (user_id);

-- key is a reserved word in MySQL. The store's sessions run with
-- ANSI_QUOTES so queries quote it as "key" in every dialect.
CREATE TABLE IF NOT EXISTS console_setting (
    "key"      VARCHAR(255) NOT NULL PRIMARY KEY,
    value      TEXT NOT NULL,
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
