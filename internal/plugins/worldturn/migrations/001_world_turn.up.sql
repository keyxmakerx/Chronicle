-- 001_world_turn: factions that act when time passes, the turns offered to
-- the Director, and the news players may read. Everything but
-- world_turn_news is the Director's own. tracker_ref has no foreign key: it
-- names a trackers plugin row, whose tables may be missing.
CREATE TABLE IF NOT EXISTS world_turn_factions (
    entity_id    CHAR(36)     NOT NULL,
    campaign_id  CHAR(36)     NOT NULL,
    wants        VARCHAR(200) NOT NULL DEFAULT '',
    tracker_ref  VARCHAR(60)  NOT NULL DEFAULT '',
    pace         VARCHAR(8)   NOT NULL DEFAULT 'always',
    created_at   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (entity_id),
    KEY idx_world_turn_factions_campaign (campaign_id),
    CONSTRAINT fk_world_turn_factions_entity   FOREIGN KEY (entity_id)   REFERENCES entities(id)  ON DELETE CASCADE,
    CONSTRAINT fk_world_turn_factions_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- open_slot is 1 while a turn waits and NULL after, so the unique key allows
-- one waiting turn per campaign however many presses arrive at once.
-- game_label is the Director's date; news_label is the one its news carries.
CREATE TABLE IF NOT EXISTS world_turns (
    id          BIGINT       NOT NULL AUTO_INCREMENT,
    campaign_id CHAR(36)     NOT NULL,
    cause       VARCHAR(8)   NOT NULL,
    status      VARCHAR(8)   NOT NULL DEFAULT 'open',
    open_slot   TINYINT      NULL,
    game_label  VARCHAR(120) NOT NULL DEFAULT '',
    news_label  VARCHAR(120) NOT NULL DEFAULT '',
    created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    closed_at   DATETIME     NULL,
    closed_by   CHAR(36)     NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uq_world_turns_open (campaign_id, open_slot),
    CONSTRAINT fk_world_turns_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- A move's done_turn is the turn it was kept in; NULL while it is still ahead.
CREATE TABLE IF NOT EXISTS world_turn_moves (
    id          BIGINT       NOT NULL AUTO_INCREMENT,
    campaign_id CHAR(36)     NOT NULL,
    entity_id   CHAR(36)     NOT NULL,
    sort_order  INT          NOT NULL DEFAULT 0,
    body        VARCHAR(200) NOT NULL DEFAULT '',
    news        VARCHAR(280) NOT NULL DEFAULT '',
    done_turn   BIGINT       NULL,
    PRIMARY KEY (id),
    KEY idx_world_turn_moves_faction (entity_id, sort_order),
    KEY idx_world_turn_moves_campaign (campaign_id),
    CONSTRAINT fk_world_turn_moves_faction FOREIGN KEY (entity_id) REFERENCES world_turn_factions(entity_id) ON DELETE CASCADE,
    CONSTRAINT fk_world_turn_moves_turn    FOREIGN KEY (done_turn) REFERENCES world_turns(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- entry_id is the clock's log line a kept step wrote, so Undo can strike it.
CREATE TABLE IF NOT EXISTS world_turn_steps (
    id          BIGINT       NOT NULL AUTO_INCREMENT,
    turn_id     BIGINT       NOT NULL,
    campaign_id CHAR(36)     NOT NULL,
    entity_id   CHAR(36)     NOT NULL,
    move_id     BIGINT       NULL,
    moves       TINYINT      NOT NULL DEFAULT 1,
    rolled      INT          NOT NULL DEFAULT 0,
    keep_it     TINYINT      NOT NULL DEFAULT 1,
    body        VARCHAR(200) NOT NULL DEFAULT '',
    news        VARCHAR(280) NOT NULL DEFAULT '',
    entry_id    BIGINT       NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uq_world_turn_steps_faction (turn_id, entity_id),
    KEY idx_world_turn_steps_campaign (campaign_id),
    CONSTRAINT fk_world_turn_steps_turn    FOREIGN KEY (turn_id)   REFERENCES world_turns(id) ON DELETE CASCADE,
    CONSTRAINT fk_world_turn_steps_faction FOREIGN KEY (entity_id) REFERENCES world_turn_factions(entity_id) ON DELETE CASCADE,
    CONSTRAINT fk_world_turn_steps_move    FOREIGN KEY (move_id)   REFERENCES world_turn_moves(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- The only table a player's read touches: words the Director wrote for
-- players. It names no faction or page.
CREATE TABLE IF NOT EXISTS world_turn_news (
    id          BIGINT       NOT NULL AUTO_INCREMENT,
    campaign_id CHAR(36)     NOT NULL,
    turn_id     BIGINT       NULL,
    body        VARCHAR(280) NOT NULL,
    game_label  VARCHAR(120) NOT NULL DEFAULT '',
    created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    KEY idx_world_turn_news_campaign (campaign_id, id),
    CONSTRAINT fk_world_turn_news_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE,
    CONSTRAINT fk_world_turn_news_turn     FOREIGN KEY (turn_id)     REFERENCES world_turns(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
