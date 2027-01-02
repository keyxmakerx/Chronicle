-- Back to one crit per column. It refuses while a stored mix is longer than
-- 24 characters rather than cut a pick short.
ALTER TABLE campaign_roll_member_dice
    MODIFY COLUMN crit_succ VARCHAR(24) NOT NULL DEFAULT '',
    MODIFY COLUMN crit_fail VARCHAR(24) NOT NULL DEFAULT '';

ALTER TABLE campaign_roll_settings
    MODIFY COLUMN crit_succ VARCHAR(24) NOT NULL DEFAULT '',
    MODIFY COLUMN crit_fail VARCHAR(24) NOT NULL DEFAULT '';
