-- Reverse 000074: drop tag pictures and the order of a page's tags.
ALTER TABLE entity_tags DROP COLUMN IF EXISTS sort_order;
ALTER TABLE tags DROP COLUMN IF EXISTS image_path;
