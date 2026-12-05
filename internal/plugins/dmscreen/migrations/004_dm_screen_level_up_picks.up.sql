-- 004_dm_screen_level_up_picks: what a player chose in their level-up story.
--
-- picks is {"asks": {<ask id>: [names]}, "extras": [names]}: the answers to
-- the class table's choices and the extras taken, kept so a waiting level-up
-- can be reviewed before anything is written to the sheet. review_note is the
-- Director's reply when they ask for a change. later_at is when the player
-- put the story away; the row stays open and the card keeps offering it.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
ALTER TABLE dm_screen_level_ups
    ADD COLUMN IF NOT EXISTS picks       JSON         NULL,
    ADD COLUMN IF NOT EXISTS review_note VARCHAR(300) NULL,
    ADD COLUMN IF NOT EXISTS later_at    DATETIME(3)  NULL;
