-- Single sign-on identities (OpenID Connect) linked to console users.
-- Portable between PostgreSQL and SQLite.

CREATE TABLE console_identity (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    issuer TEXT NOT NULL,
    subject TEXT NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
    UNIQUE (issuer, subject),
    UNIQUE (user_id, issuer)
);
