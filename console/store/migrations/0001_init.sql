-- dotgan console schema. Portable DDL only: must run unchanged on both
-- PostgreSQL and SQLite. Timestamps are unix milliseconds (BIGINT).

-- registry secrets: the accounts `docker login` uses (e.g. github-action).
-- Passwords are generated server-side, shown once, stored only as bcrypt.
CREATE TABLE IF NOT EXISTS registry_credential (
    id            TEXT PRIMARY KEY,
    username      TEXT NOT NULL UNIQUE,
    description   TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL,
    can_push      BOOLEAN NOT NULL DEFAULT FALSE,
    scope         TEXT NOT NULL DEFAULT '*',
    is_system     BOOLEAN NOT NULL DEFAULT FALSE,
    disabled_at   BIGINT,
    last_used_at  BIGINT,
    created_at    BIGINT NOT NULL
);

-- console login accounts: fully separate from registry secrets,
-- passwords chosen by the operator (non-generated).
CREATE TABLE IF NOT EXISTS console_user (
    id                   TEXT PRIMARY KEY,
    username             TEXT NOT NULL UNIQUE,
    display_name         TEXT NOT NULL DEFAULT '',
    password_hash        TEXT NOT NULL,
    must_change_password BOOLEAN NOT NULL DEFAULT FALSE,
    created_at           BIGINT NOT NULL,
    password_changed_at  BIGINT NOT NULL
);

-- revocable sessions (nginx-proxy-guard style auth_session).
CREATE TABLE IF NOT EXISTS console_session (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL,
    created_at   BIGINT NOT NULL,
    last_seen_at BIGINT NOT NULL,
    expires_at   BIGINT NOT NULL,
    revoked_at   BIGINT,
    user_agent   TEXT NOT NULL DEFAULT '',
    ip           TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_console_session_user ON console_session (user_id);

-- process-independent settings (e.g. auto-generated JWT secret) so sessions
-- survive restarts.
CREATE TABLE IF NOT EXISTS console_setting (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
