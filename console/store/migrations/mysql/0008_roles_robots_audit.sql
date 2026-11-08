-- MySQL form of ../0008_roles_robots_audit.sql.
-- The partial unique index on robot names becomes a functional index over
-- an expression that is NULL for every other credential, and a unique index
-- admits any number of NULLs.

ALTER TABLE console_user ADD COLUMN role VARCHAR(16) NOT NULL DEFAULT 'admin';

CREATE INDEX idx_console_user_role ON console_user (role);

ALTER TABLE registry_credential ADD COLUMN credential_type VARCHAR(16) NOT NULL DEFAULT 'secret';
ALTER TABLE registry_credential ADD COLUMN name VARCHAR(255) NOT NULL DEFAULT '';
ALTER TABLE registry_credential ADD COLUMN pull_scope VARCHAR(16) NOT NULL DEFAULT 'all';

CREATE INDEX idx_registry_credential_type ON registry_credential (credential_type);
CREATE UNIQUE INDEX idx_registry_robot_name_unique
    ON registry_credential ((CASE WHEN credential_type = 'robot' THEN name END));

CREATE TABLE credential_pull_repository (
    credential_id VARCHAR(64) NOT NULL,
    repository    VARCHAR(255) NOT NULL,
    created_at    DATETIME(6) NOT NULL,
    updated_at    DATETIME(6) NOT NULL,
    PRIMARY KEY (credential_id, repository),
    FOREIGN KEY (credential_id) REFERENCES registry_credential(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE INDEX idx_credential_pull_repository_credential
    ON credential_pull_repository (credential_id);

ALTER TABLE audit_log ADD COLUMN target_repository TEXT NOT NULL DEFAULT ('');
ALTER TABLE audit_log ADD COLUMN outcome TEXT NOT NULL DEFAULT ('success');

CREATE INDEX idx_audit_log_cursor ON audit_log (created_at, id);
CREATE INDEX idx_audit_log_actor ON audit_log (actor(255));
CREATE INDEX idx_audit_log_action ON audit_log (action(255));
CREATE INDEX idx_audit_log_target_repository ON audit_log (target_repository(255));
CREATE INDEX idx_audit_log_outcome ON audit_log (outcome(255));
