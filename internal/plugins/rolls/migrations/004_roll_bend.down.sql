ALTER TABLE campaign_rolls
    DROP COLUMN IF EXISTS bent_by_copy,
    DROP COLUMN IF EXISTS bent_before,
    DROP COLUMN IF EXISTS bent_note,
    DROP COLUMN IF EXISTS bent_at,
    DROP COLUMN IF EXISTS character_id;
