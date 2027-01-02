-- 007_encounter_practice_runs: a practice fight, one per person per campaign.
--
-- A practice is kept apart from encounter_runs so nothing that hears about
-- real fights (fate cards, spoils, the fight log, the pools, other screens)
-- can ever see one, and the campaign's one real fight stays free. Only the
-- person who started it reads it, so it goes with their account or the
-- campaign. updated_at lets an abandoned practice be cleared on next read.
CREATE TABLE IF NOT EXISTS encounter_practice_runs (
    campaign_id  CHAR(36)  NOT NULL,
    user_id      CHAR(36)  NOT NULL,
    data         LONGTEXT  NOT NULL,
    version      INT       NOT NULL DEFAULT 1,
    updated_at   DATETIME  NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (campaign_id, user_id),
    KEY idx_encounter_practice_runs_user (user_id),
    CONSTRAINT fk_encounter_practice_runs_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE,
    CONSTRAINT fk_encounter_practice_runs_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
