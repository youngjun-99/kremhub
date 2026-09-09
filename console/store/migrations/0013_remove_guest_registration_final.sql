-- Final owner decision: operator roles are Admin and Developer only, and
-- operator accounts are created by an Admin. Keep 0011 and any previously
-- applied removal migration immutable. This forward migration handles Guest
-- accounts created after public registration was temporarily restored.
-- Preserve account access without granting Admin privileges.

UPDATE console_user
SET role = 'developer', updated_at = CURRENT_TIMESTAMP
WHERE role = 'guest';

DELETE FROM console_setting WHERE key = 'registration_enabled';
