-- dotgan console schema. Portable DDL only: must run unchanged on both
-- PostgreSQL and SQLite. All tables carry created_at / updated_at as
-- TIMESTAMP WITH TIME ZONE. SQLite stores them as driver-formatted text --
-- values are always written in UTC so string comparisons stay correct.
-- NOTE: no semicolons in comments (the migration runner splits on them).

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
    disabled_at   TIMESTAMP WITH TIME ZONE,
    last_used_at  TIMESTAMP WITH TIME ZONE,
    created_at    TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at    TIMESTAMP WITH TIME ZONE NOT NULL
);

-- console login accounts: fully separate from registry secrets.
CREATE TABLE IF NOT EXISTS console_user (
    id                   TEXT PRIMARY KEY,
    username             TEXT NOT NULL UNIQUE,
    display_name         TEXT NOT NULL DEFAULT '',
    password_hash        TEXT NOT NULL,
    must_change_password BOOLEAN NOT NULL DEFAULT FALSE,
    password_changed_at  TIMESTAMP WITH TIME ZONE NOT NULL,
    created_at           TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at           TIMESTAMP WITH TIME ZONE NOT NULL
);

-- revocable sessions (nginx-proxy-guard style auth_session).
CREATE TABLE IF NOT EXISTS console_session (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL,
    last_seen_at TIMESTAMP WITH TIME ZONE NOT NULL,
    expires_at   TIMESTAMP WITH TIME ZONE NOT NULL,
    revoked_at   TIMESTAMP WITH TIME ZONE,
    user_agent   TEXT NOT NULL DEFAULT '',
    ip           TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at   TIMESTAMP WITH TIME ZONE NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_console_session_user ON console_session (user_id);

-- process-independent settings (e.g. auto-generated JWT secret).
CREATE TABLE IF NOT EXISTS console_setting (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);
