-- Add explicit push modes while preserving existing credential behavior.
ALTER TABLE registry_credential ADD COLUMN push_scope TEXT NOT NULL DEFAULT 'none';

UPDATE registry_credential
SET push_scope = CASE WHEN can_push THEN 'all' ELSE 'none' END;

CREATE TABLE credential_push_repository (
    credential_id TEXT NOT NULL,
    repository    TEXT NOT NULL,
    created_at    TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at    TIMESTAMP WITH TIME ZONE NOT NULL,
    PRIMARY KEY (credential_id, repository),
    FOREIGN KEY (credential_id) REFERENCES registry_credential(id) ON DELETE CASCADE
);

CREATE INDEX idx_credential_push_repository_credential
    ON credential_push_repository (credential_id);
