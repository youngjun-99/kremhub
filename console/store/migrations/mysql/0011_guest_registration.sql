-- MySQL form of ../0011_guest_registration.sql.
-- Expression indexes need their own parentheses in MySQL. The partial email
-- index becomes a functional index that maps blank emails to NULL, which a
-- unique index does not compare.

ALTER TABLE console_user ADD COLUMN email VARCHAR(255) NOT NULL DEFAULT '';

UPDATE console_user SET username = LOWER(TRIM(username));

CREATE UNIQUE INDEX idx_console_user_username_normalized_unique
    ON console_user ((LOWER(TRIM(username))));
CREATE UNIQUE INDEX idx_console_user_email_normalized_unique
    ON console_user ((NULLIF(LOWER(TRIM(email)), '')));
