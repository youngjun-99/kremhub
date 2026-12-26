-- Networks whose clients may push without a registry credential.
-- Portable between PostgreSQL and SQLite.

CREATE TABLE trusted_push_ip (
    id TEXT PRIMARY KEY,
    cidr TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);
