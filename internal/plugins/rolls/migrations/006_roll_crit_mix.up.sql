-- 006_roll_crit_mix: room for a mix of crits in each crit column.
--
-- crit_succ and crit_fail now hold the crits a pick shuffles between, as
-- comma-separated keys, each kind once and in catalogue order, so the longest
-- is every crit of its kind; a roll still carries the one it played. Widening
-- keeps every stored value, and running it again changes nothing.
ALTER TABLE campaign_roll_settings
    MODIFY COLUMN crit_succ VARCHAR(255) NOT NULL DEFAULT '',
    MODIFY COLUMN crit_fail VARCHAR(255) NOT NULL DEFAULT '';

ALTER TABLE campaign_roll_member_dice
    MODIFY COLUMN crit_succ VARCHAR(255) NOT NULL DEFAULT '',
    MODIFY COLUMN crit_fail VARCHAR(255) NOT NULL DEFAULT '';
