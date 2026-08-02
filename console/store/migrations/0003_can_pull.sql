-- Split registry permissions: pull and push are now independent flags.
-- Existing credentials keep pull access (previous behavior).
ALTER TABLE registry_credential ADD COLUMN can_pull BOOLEAN NOT NULL DEFAULT TRUE;
