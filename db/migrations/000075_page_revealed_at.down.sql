-- Reverse 000075. Reveal times are lost; revealed pages stop showing as
-- "Shown to you" until the column is added again.
DROP INDEX IF EXISTS idx_entities_campaign_revealed ON entities;
ALTER TABLE entities DROP COLUMN IF EXISTS revealed_at;
