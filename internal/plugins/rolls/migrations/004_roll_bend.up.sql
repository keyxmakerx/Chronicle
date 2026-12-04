-- 004_roll_bend: the hero a Table roll was made for, and the mark a fate card
-- leaves when it bends the roll.
--
-- character_id is the hero page a power roll was made for. It was only ever
-- sent live; a card that bends a roll has to know whose roll it is, so the row
-- keeps it. It is never selected for the log, so the log still does not name
-- the hero. No foreign key: a page can go and the roll stays.
--
-- bent_at is the one-bend-per-roll mark: a bend is a conditional update on
-- bent_at IS NULL, so of two bends at once exactly one lands. bent_note is the
-- public line the roll then carries, and bent_before keeps the roll as it fell
-- (dice, total, label, formula) so a bend is never the only record of the roll.
--
-- bent_by_copy is the deck copy of the card that bent the roll. When the reply
-- to a bend is lost after the roll was written, the deck side reads it to tell
-- its own bend that landed from a bend that never happened, so a card is not
-- handed back for a roll that did change.
ALTER TABLE campaign_rolls
    ADD COLUMN IF NOT EXISTS character_id CHAR(36)     NULL,
    ADD COLUMN IF NOT EXISTS bent_at      DATETIME(3)  NULL,
    ADD COLUMN IF NOT EXISTS bent_note    VARCHAR(160) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS bent_before  TEXT         NULL,
    ADD COLUMN IF NOT EXISTS bent_by_copy CHAR(36)     NULL;
