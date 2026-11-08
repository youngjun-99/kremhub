-- MySQL form of ../0003_can_pull.sql.
ALTER TABLE registry_credential ADD COLUMN can_pull BOOLEAN NOT NULL DEFAULT TRUE;
