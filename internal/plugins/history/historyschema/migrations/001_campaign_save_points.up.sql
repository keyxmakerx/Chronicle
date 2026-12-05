-- 001_campaign_save_points: whole copies of a campaign the Director team can
-- go back to. A save point's copy is a gzip of every row the campaign owns,
-- split into parts so no single write passes the server's packet limit.
--
-- kind is 'yours' (made by hand, kept for good), 'game_night' (made before a
-- game night, the newest few kept) or 'before_going_back' (made by going
-- back, kept for good so going back can be undone). created_by is not a
-- foreign key: the row only records who made it. occasion names the game
-- night a game-night copy was made for (its id and date), so each night gets
-- one.
CREATE TABLE IF NOT EXISTS campaign_save_points (
    id           CHAR(36)     NOT NULL PRIMARY KEY,
    campaign_id  CHAR(36)     NOT NULL,
    name         VARCHAR(120) NOT NULL,
    kind         VARCHAR(20)  NOT NULL,
    created_by   CHAR(36)     NOT NULL DEFAULT '',
    size_bytes   BIGINT       NOT NULL DEFAULT 0,
    row_count    INT          NOT NULL DEFAULT 0,
    summary      TEXT         NULL,
    occasion     VARCHAR(80)  NULL,
    created_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    KEY idx_campaign_save_points_campaign (campaign_id, created_at),
    CONSTRAINT fk_campaign_save_points_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS campaign_save_point_parts (
    save_point_id CHAR(36)   NOT NULL,
    part          INT        NOT NULL,
    data          MEDIUMBLOB NOT NULL,
    PRIMARY KEY (save_point_id, part),
    CONSTRAINT fk_campaign_save_point_parts_point FOREIGN KEY (save_point_id) REFERENCES campaign_save_points(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Each time the campaign went back: to which save point, the copy made just
-- before, who did it and how it ended ('running', 'done', 'failed').
CREATE TABLE IF NOT EXISTS campaign_rewinds (
    id            CHAR(36)     NOT NULL PRIMARY KEY,
    campaign_id   CHAR(36)     NOT NULL,
    save_point_id CHAR(36)     NOT NULL,
    before_id     CHAR(36)     NOT NULL DEFAULT '',
    started_by    CHAR(36)     NOT NULL DEFAULT '',
    status        VARCHAR(20)  NOT NULL,
    problem       VARCHAR(500) NOT NULL DEFAULT '',
    started_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    finished_at   DATETIME(3)  NULL,
    -- review lists the rows whose audience differed between the save point
    -- and now, which were put back under the stricter of the two, for the
    -- Director to check (JSON array of {table, id, name}).
    review        JSON         NULL,
    KEY idx_campaign_rewinds_campaign (campaign_id, started_at),
    CONSTRAINT fk_campaign_rewinds_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Members besides the Director team who may open the campaign's history.
-- until NULL means until the Director takes it back; a past until means it
-- has run out.
CREATE TABLE IF NOT EXISTS campaign_history_access (
    campaign_id CHAR(36)    NOT NULL,
    user_id     CHAR(36)    NOT NULL,
    until       DATETIME(3) NULL,
    granted_by  CHAR(36)    NOT NULL DEFAULT '',
    created_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (campaign_id, user_id),
    CONSTRAINT fk_campaign_history_access_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Game nights that already had their automatic save point, kept apart from
-- the save points themselves so pruning an old copy never makes the night
-- look new again.
CREATE TABLE IF NOT EXISTS campaign_save_point_occasions (
    campaign_id CHAR(36)    NOT NULL,
    occasion    VARCHAR(80) NOT NULL,
    created_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (campaign_id, occasion),
    CONSTRAINT fk_campaign_save_point_occasions_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
