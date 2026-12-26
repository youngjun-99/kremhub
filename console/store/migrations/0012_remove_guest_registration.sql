-- Guest access and open registration were removed by owner decision.
-- Preserve existing accounts by promoting Guest users to Developer, then
-- remove the obsolete registration toggle. The 0011 identity normalization
-- and uniqueness indexes remain in force.

UPDATE console_user
SET role = 'developer', updated_at = CURRENT_TIMESTAMP
WHERE role = 'guest';

DELETE FROM console_setting WHERE key = 'registration_enabled';
