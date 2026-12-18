-- When a page was last shown to players: set when a hidden page is made
-- visible (privacy turned off, or players given access), so "Since you were
-- last here" can list a page revealed long after it was written as "Shown
-- to you". NULL means it has never been revealed since this column existed;
-- pages that were always visible keep NULL and read as new by created_at.
-- Who may see the page is still decided by the visibility rules alone.
--
-- The index lets the block read one campaign's recent reveals without
-- scanning all its pages, as idx_entities_campaign_created does for new ones.
-- Core tables, core migration: no plugin tables referenced. Idempotent.

ALTER TABLE entities ADD COLUMN IF NOT EXISTS revealed_at DATETIME(6) NULL;

CREATE INDEX IF NOT EXISTS idx_entities_campaign_revealed ON entities (campaign_id, revealed_at);
