-- 006_encounter_director_pools: what the Director's pool stands at in a game
-- where it lasts the whole campaign.
--
-- Ending a fight deletes its run, so the number has to live outside it. One row
-- per campaign; label is the pool's name, so a number is never carried into
-- another game's pool. It belongs to the story, so a save point holds it.
CREATE TABLE IF NOT EXISTS encounter_director_pools (
    campaign_id  CHAR(36)     NOT NULL,
    label        VARCHAR(160) NOT NULL,
    amount       INT          NOT NULL,
    PRIMARY KEY (campaign_id),
    CONSTRAINT fk_encounter_director_pools_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
