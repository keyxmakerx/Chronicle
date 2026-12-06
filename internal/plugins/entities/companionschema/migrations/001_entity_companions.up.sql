-- 001_entity_companions: which hero page a companion page is tied to.
--
-- One row per companion page (a pet, a retainer, a mount, a summoned minion):
-- the companion follows whoever plays the hero, so its owner is the hero's
-- owner and it is never counted as a second hero. A hero may have several
-- companions; a companion has exactly one hero, hence companion_id as the key.
-- tied_by records which Director made the tie (no foreign key: it only
-- records who acted). Deleting either page removes the tie.
CREATE TABLE IF NOT EXISTS entity_companions (
    companion_id  CHAR(36)     NOT NULL,
    hero_id       CHAR(36)     NOT NULL,
    campaign_id   CHAR(36)     NOT NULL,
    tied_by       CHAR(36)     NULL,
    created_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (companion_id),
    KEY idx_entity_companions_campaign (campaign_id),
    KEY idx_entity_companions_hero (hero_id),
    CONSTRAINT fk_entity_companions_campaign  FOREIGN KEY (campaign_id)  REFERENCES campaigns(id) ON DELETE CASCADE,
    CONSTRAINT fk_entity_companions_companion FOREIGN KEY (companion_id) REFERENCES entities(id)  ON DELETE CASCADE,
    CONSTRAINT fk_entity_companions_hero      FOREIGN KEY (hero_id)      REFERENCES entities(id)  ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
