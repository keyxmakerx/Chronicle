-- A sandstorm over the hex layer follows one of two sources the DM links: a
-- Test from the Tests block (a montage) or a region whose weather comes from the
-- main calendar. Both columns hold another plugin's id, so neither has a foreign
-- key: the service checks each belongs to the map's campaign when it is set, a
-- deleted test or page simply stops raising a storm, and the layer row is
-- never removed with it.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
ALTER TABLE map_hex_layers
    ADD COLUMN IF NOT EXISTS storm_test_id   VARCHAR(36) NULL,
    ADD COLUMN IF NOT EXISTS storm_region_id VARCHAR(36) NULL;
