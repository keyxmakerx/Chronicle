-- Reverses 010_crafting_spoils_encounter. IF EXISTS so a second run is harmless.
DROP INDEX IF EXISTS idx_crafting_spoils_encounter ON crafting_spoils;
ALTER TABLE crafting_spoils DROP COLUMN IF EXISTS encounter_id;
