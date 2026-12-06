-- 010_crafting_spoils_encounter: which planned encounter a fight's spoils
-- came from.
--
-- A fight can be ended twice, once on Chronicle's Fight tab and once in
-- Foundry; both name the encounter, so the second end can see what the first
-- already put in the tray and drop only the rest. NULL for spoils put in by
-- hand, a fight with no planned encounter, and every spoil from before.
-- Not a foreign key: encounters belong to another plugin, and a deleted
-- encounter's spoils stay in the tray.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
ALTER TABLE crafting_spoils
    ADD COLUMN IF NOT EXISTS encounter_id CHAR(36) NULL AFTER origin;

CREATE INDEX IF NOT EXISTS idx_crafting_spoils_encounter
    ON crafting_spoils (campaign_id, encounter_id, created_at);
