-- 005_encounter_party_pools: what the heroes' pool (hero tokens) stood at when
-- the campaign's last fight ended, and when that fight was last played.
--
-- Ending a fight deletes its run, so the count has to live outside it for the
-- next fight of the same session to carry on from. One row per campaign; label
-- is the pool's name, so a count is never carried into another game's pool. The
-- foreign key points at a core table, which migrates before any plugin, and the
-- collation matches it.
CREATE TABLE IF NOT EXISTS encounter_party_pools (
    campaign_id  CHAR(36)     NOT NULL,
    label        VARCHAR(160) NOT NULL,
    amount       INT          NOT NULL,
    played_at    DATETIME(3)  NOT NULL,
    PRIMARY KEY (campaign_id),
    CONSTRAINT fk_encounter_party_pools_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
