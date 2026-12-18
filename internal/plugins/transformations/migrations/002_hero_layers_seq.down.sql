ALTER TABLE hero_layers
    DROP INDEX IF EXISTS uq_hero_layers_seq,
    DROP COLUMN IF EXISTS seq;
