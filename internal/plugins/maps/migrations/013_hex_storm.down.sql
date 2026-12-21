ALTER TABLE map_hex_layers
    DROP COLUMN IF EXISTS storm_test_id,
    DROP COLUMN IF EXISTS storm_region_id;
