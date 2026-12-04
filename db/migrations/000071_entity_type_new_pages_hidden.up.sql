-- Per-category choice for how new pages start. Three-valued on purpose:
--   NULL  = never chosen: the built-in default applies (hidden for creature
--           categories, visible for the rest), so no existing category changes.
--   1     = new pages in this category start hidden from players.
--   0     = new pages in this category start visible to players.
-- Core table, core migration; no data is rewritten.

ALTER TABLE entity_types ADD COLUMN IF NOT EXISTS new_pages_hidden TINYINT(1) NULL AFTER claimable;
