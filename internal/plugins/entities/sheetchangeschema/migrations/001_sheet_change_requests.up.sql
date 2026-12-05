-- 001_sheet_change_requests: a number a player changed on their own hero in
-- Foundry that the game system keeps for the Director to change during play.
-- The hero's stored value stays as it was; the change waits here until a
-- Director says yes (the new value is stored through the ordinary entity
-- update) or no (nothing changes).
--
-- old_value and new_value are JSON text, so any number or text the sheet
-- holds round-trips. A newer change to the same field of the same hero
-- replaces the waiting one: the older row moves to 'replaced', so at most one
-- row per hero and field is 'waiting'. entity_name, field_label and
-- player_name are snapshots so the line still reads after a rename. No
-- foreign key to users: the row only records who asked and who answered.
CREATE TABLE IF NOT EXISTS sheet_change_requests (
    id           BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    campaign_id  CHAR(36)     NOT NULL,
    entity_id    CHAR(36)     NOT NULL,
    entity_name  VARCHAR(200) NOT NULL DEFAULT '',
    field_key    VARCHAR(100) NOT NULL,
    field_label  VARCHAR(200) NOT NULL DEFAULT '',
    user_id      CHAR(36)     NOT NULL,
    player_name  VARCHAR(200) NOT NULL DEFAULT '',
    old_value    TEXT         NULL,
    new_value    TEXT         NULL,
    status       ENUM('waiting','approved','turned_down','replaced') NOT NULL DEFAULT 'waiting',
    decided_by   CHAR(36)     NOT NULL DEFAULT '',
    decided_at   DATETIME(3)  NULL,
    created_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    KEY idx_sheet_change_campaign_status (campaign_id, status, created_at),
    KEY idx_sheet_change_entity_field (entity_id, field_key, status),
    CONSTRAINT fk_sheet_change_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE,
    CONSTRAINT fk_sheet_change_entity   FOREIGN KEY (entity_id)   REFERENCES entities(id)  ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
