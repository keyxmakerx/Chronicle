-- Per-category choice for how new pages start. Three-valued on purpose:
--   NULL  = never chosen: creature categories start new pages hidden; the
--           rest follow the campaign's own setting as before.
--   1     = new pages in this category start hidden from players.
--   0     = new pages in this category start visible to players.
-- Core table, core migration; no data is rewritten.

ALTER TABLE entity_types ADD COLUMN IF NOT EXISTS new_pages_hidden TINYINT(1) NULL AFTER claimable;
