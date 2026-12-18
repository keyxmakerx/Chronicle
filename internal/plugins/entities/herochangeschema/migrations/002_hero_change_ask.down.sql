ALTER TABLE hero_change_state
    DROP COLUMN IF EXISTS asked_by,
    DROP COLUMN IF EXISTS asked_at,
    DROP COLUMN IF EXISTS reopened_at;
