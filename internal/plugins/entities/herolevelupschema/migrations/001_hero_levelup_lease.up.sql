-- 001_hero_levelup_lease: which side is levelling a hero up right now.
--
-- One row per hero page while a level-up is open. side says where it was
-- opened (chronicle or foundry), user_id who opened it (no foreign key: it
-- only records who acted), expires_at when the hold lapses unless its holder
-- renews it, so a closed browser frees the hero by itself. A hero with no
-- row, or an expired one, is free.
CREATE TABLE IF NOT EXISTS hero_levelup_lease (
    entity_id    CHAR(36)     NOT NULL,
    campaign_id  CHAR(36)     NOT NULL,
    side         VARCHAR(16)  NOT NULL,
    user_id      CHAR(36)     NOT NULL,
    expires_at   DATETIME(3)  NOT NULL,
    updated_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (entity_id),
    KEY idx_hero_levelup_lease_campaign (campaign_id),
    CONSTRAINT fk_hero_levelup_lease_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE,
    CONSTRAINT fk_hero_levelup_lease_entity   FOREIGN KEY (entity_id)   REFERENCES entities(id)  ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
