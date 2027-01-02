-- 001_waiting: what each person has already been told or put off in "Waiting
-- for you". The lines themselves are worked out on every read and never kept.
--
-- mark says what a line stood for, so "Not now" ends when the line changes.
-- was_there is set for a line already open when the campaign was first looked
-- at: its player is never told about it.
CREATE TABLE IF NOT EXISTS waiting_state (
    campaign_id CHAR(36)     NOT NULL,
    user_id     CHAR(36)     NOT NULL,
    line_key    VARCHAR(120) NOT NULL,
    first_seen  DATETIME     NULL,
    was_there   TINYINT(1)   NOT NULL DEFAULT 0,
    told_at     DATETIME     NULL,
    hidden_mark VARCHAR(64)  NOT NULL DEFAULT '',
    hidden_at   DATETIME     NULL,
    PRIMARY KEY (campaign_id, user_id, line_key),
    CONSTRAINT fk_waiting_state_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE,
    CONSTRAINT fk_waiting_state_user     FOREIGN KEY (user_id)     REFERENCES users(id)     ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- One row per ring a person has had, so none is sent twice.
CREATE TABLE IF NOT EXISTS waiting_rings (
    campaign_id CHAR(36)     NOT NULL,
    user_id     CHAR(36)     NOT NULL,
    ring_key    VARCHAR(120) NOT NULL,
    rung_at     DATETIME     NOT NULL,
    PRIMARY KEY (campaign_id, user_id, ring_key),
    CONSTRAINT fk_waiting_rings_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE,
    CONSTRAINT fk_waiting_rings_user     FOREIGN KEY (user_id)     REFERENCES users(id)     ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- When each campaign was first looked at. Nothing older than this rings.
-- needs says which list of hero needs the players' pages were counted for: a
-- new list, such as a package update brings, makes no player's old gap news.
CREATE TABLE IF NOT EXISTS waiting_started (
    campaign_id CHAR(36) NOT NULL,
    started_at  DATETIME NOT NULL,
    needs       CHAR(64) NOT NULL DEFAULT '',
    PRIMARY KEY (campaign_id),
    CONSTRAINT fk_waiting_started_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
