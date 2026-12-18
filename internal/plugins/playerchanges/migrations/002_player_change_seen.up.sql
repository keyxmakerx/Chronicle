-- 002_player_change_seen: when each owner last opened "What players
-- changed", so the desk's Needs you counts only what changed since. One row
-- per person and campaign; no row means never opened, and the desk falls
-- back to the last week. Removing the campaign removes its rows.
CREATE TABLE IF NOT EXISTS player_change_seen (
    campaign_id CHAR(36)    NOT NULL,
    user_id     CHAR(36)    NOT NULL,
    seen_at     DATETIME(6) NOT NULL,
    PRIMARY KEY (campaign_id, user_id),
    CONSTRAINT fk_player_change_seen_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
