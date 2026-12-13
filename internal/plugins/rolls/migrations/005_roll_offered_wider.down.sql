-- Back to the narrower column. It refuses while a stored list is longer than
-- 200 characters rather than cut a campaign's offer short.
ALTER TABLE campaign_roll_settings
    MODIFY COLUMN dice_offered VARCHAR(200) NOT NULL DEFAULT '';
