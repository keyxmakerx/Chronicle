-- Reverse 000071: drop the new_pages_hidden column.
ALTER TABLE entity_types DROP COLUMN IF EXISTS new_pages_hidden;
