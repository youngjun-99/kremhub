-- Restore normalized self-registration identity data without changing the
-- already-applied roles and robot migration.

ALTER TABLE console_user ADD COLUMN email TEXT NOT NULL DEFAULT '';

UPDATE console_user SET username = LOWER(TRIM(username));

CREATE UNIQUE INDEX idx_console_user_username_normalized_unique
    ON console_user (LOWER(TRIM(username)));
CREATE UNIQUE INDEX idx_console_user_email_normalized_unique
    ON console_user (LOWER(TRIM(email))) WHERE TRIM(email) <> '';
