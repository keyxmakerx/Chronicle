-- Revert 021_night_line_hero. The lines stay on their nights; only the link
-- to a hero and an item goes.
ALTER TABLE session_night_lines DROP FOREIGN KEY IF EXISTS fk_session_night_line_hero;
ALTER TABLE session_night_lines DROP FOREIGN KEY IF EXISTS fk_session_night_line_item;
ALTER TABLE session_night_lines DROP INDEX IF EXISTS idx_session_night_lines_hero;
ALTER TABLE session_night_lines DROP COLUMN IF EXISTS character_id, DROP COLUMN IF EXISTS item_entity_id;
