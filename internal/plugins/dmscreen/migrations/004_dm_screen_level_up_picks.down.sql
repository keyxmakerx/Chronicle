ALTER TABLE dm_screen_level_ups
    DROP COLUMN IF EXISTS picks,
    DROP COLUMN IF EXISTS review_note,
    DROP COLUMN IF EXISTS later_at;
