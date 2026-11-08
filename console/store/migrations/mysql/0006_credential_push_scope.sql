-- MySQL form of ../0006_credential_push_scope.sql.
ALTER TABLE registry_credential ADD COLUMN push_scope VARCHAR(16) NOT NULL DEFAULT 'none';

UPDATE registry_credential
SET push_scope = CASE WHEN can_push THEN 'all' ELSE 'none' END;

CREATE TABLE credential_push_repository (
    credential_id VARCHAR(64) NOT NULL,
    repository    VARCHAR(255) NOT NULL,
    created_at    DATETIME(6) NOT NULL,
    updated_at    DATETIME(6) NOT NULL,
    PRIMARY KEY (credential_id, repository),
    FOREIGN KEY (credential_id) REFERENCES registry_credential(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE INDEX idx_credential_push_repository_credential
    ON credential_push_repository (credential_id);
