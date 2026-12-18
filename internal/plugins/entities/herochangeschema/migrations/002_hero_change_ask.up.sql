-- 002_hero_change_ask: a player's ask for more time once their hero's picks
-- have shut. asked_at is when they asked and asked_by who (no foreign key:
-- it only records who acted); both are cleared when a Director reopens the
-- hero or says not now. A hero with no ask leaves them NULL. reopened_at is
-- when a Director last reopened the hero, so the player's page can show how
-- much of that time is left.
ALTER TABLE hero_change_state
    ADD COLUMN IF NOT EXISTS reopened_at DATETIME(3) NULL AFTER reopened_until,
    ADD COLUMN IF NOT EXISTS asked_at DATETIME(3) NULL AFTER reopened_by,
    ADD COLUMN IF NOT EXISTS asked_by CHAR(36)    NULL AFTER asked_at;
