-- What lies behind the Shops street of one town: the place, its weather and
-- hour, or whether it follows the campaign's calendar. town_id is the page the
-- shops sit under, '' for shops of no town, so it carries no foreign key; a
-- row left by a deleted town is never read. updated_by is not one either, so the
-- look outlives the account that saved it.
CREATE TABLE IF NOT EXISTS armory_shop_streets (
    campaign_id VARCHAR(36) NOT NULL,
    town_id     VARCHAR(36) NOT NULL DEFAULT '',
    look        TEXT        NOT NULL,
    updated_by  VARCHAR(36) DEFAULT NULL,
    updated_at  TIMESTAMP   NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (campaign_id, town_id),
    CONSTRAINT fk_armory_shop_streets_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
