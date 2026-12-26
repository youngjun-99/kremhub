-- MySQL form of ../0012_remove_guest_registration.sql.

UPDATE console_user
SET role = 'developer', updated_at = CURRENT_TIMESTAMP(6)
WHERE role = 'guest';

DELETE FROM console_setting WHERE "key" = 'registration_enabled';
