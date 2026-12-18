-- 002_hero_layers_seq: layers saved in the same millisecond tie on
-- created_at, and the id is a random UUID, so their order was random.
-- seq is assigned by the database on insert and breaks those ties in
-- the order the layers were saved.
ALTER TABLE hero_layers
    ADD COLUMN IF NOT EXISTS seq BIGINT NOT NULL AUTO_INCREMENT,
    ADD UNIQUE KEY IF NOT EXISTS uq_hero_layers_seq (seq);
