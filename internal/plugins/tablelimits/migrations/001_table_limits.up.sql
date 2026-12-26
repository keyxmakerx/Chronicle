-- 001_table_limits: what each member asked to keep out of the game, and
-- whether someone has asked to pause.
--
-- Neither table has a time a limit was set, or anything else that would help
-- match one to a person. Limits follow the membership: they go when the member
-- leaves or the account is deleted, and move with it when a guest's place
-- becomes an account's (ON UPDATE CASCADE).
CREATE TABLE IF NOT EXISTS table_limits (
    campaign_id CHAR(36)         NOT NULL,
    user_id     CHAR(36)         NOT NULL,
    -- 0: topic is the key of one of Chronicle's topics. 1: the member's words.
    -- Compared byte for byte: unicode_ci holds any two emoji to be the same.
    own         TINYINT(1)       NOT NULL,
    topic       VARCHAR(80)      CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    -- 1 fade out, 2 not at all. No row means fine.
    level       TINYINT UNSIGNED NOT NULL,
    PRIMARY KEY (campaign_id, user_id, own, topic),
    CONSTRAINT fk_table_limits_member FOREIGN KEY (campaign_id, user_id)
        REFERENCES campaign_members(campaign_id, user_id) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- One row while a pause waits for a Director. It never says who asked.
CREATE TABLE IF NOT EXISTS table_pauses (
    campaign_id CHAR(36)    NOT NULL,
    asked_at    DATETIME(6) NOT NULL,
    PRIMARY KEY (campaign_id),
    CONSTRAINT fk_table_pauses_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
