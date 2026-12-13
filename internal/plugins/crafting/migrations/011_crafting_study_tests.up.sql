-- 011_crafting_study_tests: a study judged by the game system's test table.
--
-- A study line may set a difficulty, the skills that add to the roll, a line
-- the Director wrote for each result, and how a hero who missed may try again
-- ("" is after a respite, "say" is when the Director says something changed).
-- carried_by names the hero whose pack holds the item of a study of
-- something carried: that line never moves the item.
-- A study's row keeps the result the judge gave and the line the player read,
-- and "cleared" marks a miss the Director allowed another try after.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
ALTER TABLE crafting_spoil_lines
    ADD COLUMN IF NOT EXISTS study_difficulty VARCHAR(40) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS study_skills     TEXT        NULL,
    ADD COLUMN IF NOT EXISTS study_says       TEXT        NULL,
    ADD COLUMN IF NOT EXISTS study_retry      VARCHAR(12) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS carried_by       CHAR(36)    NULL;

ALTER TABLE crafting_spoil_lines
    ADD CONSTRAINT fk_crafting_spoil_lines_carried FOREIGN KEY IF NOT EXISTS (carried_by) REFERENCES entities(id) ON DELETE CASCADE;

ALTER TABLE crafting_studies
    ADD COLUMN IF NOT EXISTS result_key  VARCHAR(20)  NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS result_line VARCHAR(500) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS cleared     TINYINT(1)   NOT NULL DEFAULT 0;
