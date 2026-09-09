-- Operator roles, robot metadata, and structured audit fields. Existing
-- operators remain administrators.

ALTER TABLE console_user ADD COLUMN role TEXT NOT NULL DEFAULT 'admin';

CREATE INDEX idx_console_user_role ON console_user (role);

ALTER TABLE registry_credential ADD COLUMN credential_type TEXT NOT NULL DEFAULT 'secret';
ALTER TABLE registry_credential ADD COLUMN name TEXT NOT NULL DEFAULT '';
ALTER TABLE registry_credential ADD COLUMN pull_scope TEXT NOT NULL DEFAULT 'all';

CREATE INDEX idx_registry_credential_type ON registry_credential (credential_type);
CREATE UNIQUE INDEX idx_registry_robot_name_unique
    ON registry_credential (name) WHERE credential_type = 'robot';

CREATE TABLE credential_pull_repository (
    credential_id TEXT NOT NULL,
    repository    TEXT NOT NULL,
    created_at    TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at    TIMESTAMP WITH TIME ZONE NOT NULL,
    PRIMARY KEY (credential_id, repository),
    FOREIGN KEY (credential_id) REFERENCES registry_credential(id) ON DELETE CASCADE
);

CREATE INDEX idx_credential_pull_repository_credential
    ON credential_pull_repository (credential_id);

ALTER TABLE audit_log ADD COLUMN target_repository TEXT NOT NULL DEFAULT '';
ALTER TABLE audit_log ADD COLUMN outcome TEXT NOT NULL DEFAULT 'success';

CREATE INDEX idx_audit_log_cursor ON audit_log (created_at, id);
CREATE INDEX idx_audit_log_actor ON audit_log (actor);
CREATE INDEX idx_audit_log_action ON audit_log (action);
CREATE INDEX idx_audit_log_target_repository ON audit_log (target_repository);
CREATE INDEX idx_audit_log_outcome ON audit_log (outcome);
