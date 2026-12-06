-- A tag can carry a picture (a media id, '' for none) that pages wearing the
-- tag show until they have a picture of their own, and a page's tags keep the
-- order they were arranged in, since the first tag with a picture is the one
-- a page shows. Rows that exist keep sort_order 0 and fall back to name order.
-- Core tables, core migration: no plugin tables referenced.

ALTER TABLE tags ADD COLUMN IF NOT EXISTS image_path VARCHAR(500) NOT NULL DEFAULT '';
ALTER TABLE entity_tags ADD COLUMN IF NOT EXISTS sort_order INT NOT NULL DEFAULT 0;
