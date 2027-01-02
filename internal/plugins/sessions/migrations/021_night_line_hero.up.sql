-- A line written from a hero's log belongs to the night like any other line
-- and also names the hero, and optionally an item the hero carries, so both
-- places read one row. A page deleted for good leaves the line on its night.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
ALTER TABLE session_night_lines
    ADD COLUMN IF NOT EXISTS character_id   CHAR(36) NULL,
    ADD COLUMN IF NOT EXISTS item_entity_id CHAR(36) NULL;

ALTER TABLE session_night_lines
    ADD INDEX IF NOT EXISTS idx_session_night_lines_hero (campaign_id, character_id);

ALTER TABLE session_night_lines
    ADD CONSTRAINT FOREIGN KEY IF NOT EXISTS fk_session_night_line_hero (character_id)
        REFERENCES entities(id) ON DELETE SET NULL;

ALTER TABLE session_night_lines
    ADD CONSTRAINT FOREIGN KEY IF NOT EXISTS fk_session_night_line_item (item_entity_id)
        REFERENCES entities(id) ON DELETE SET NULL;
