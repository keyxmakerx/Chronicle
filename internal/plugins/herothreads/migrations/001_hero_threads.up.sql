-- 001_hero_threads: what a hero still wants, owes or fears. body, about_entity
-- and settled are shared by the hero's player and the Directors; every other
-- column, and hero_thread_follows, is the Directors' alone.
CREATE TABLE IF NOT EXISTS hero_threads (
    id           BIGINT       NOT NULL AUTO_INCREMENT,
    campaign_id  CHAR(36)     NOT NULL,
    hero_id      CHAR(36)     NOT NULL,
    body         VARCHAR(200) NOT NULL,
    about_entity CHAR(36)     NULL,
    settled      TINYINT(1)   NOT NULL DEFAULT 0,
    written_on   DATE         NOT NULL,
    came_up_on   DATE         NULL,
    plan_session CHAR(36)     NOT NULL DEFAULT '',
    plan_date    DATE         NULL,
    PRIMARY KEY (id),
    KEY idx_hero_threads_hero (campaign_id, hero_id),
    CONSTRAINT fk_hero_threads_campaign FOREIGN KEY (campaign_id)  REFERENCES campaigns(id) ON DELETE CASCADE,
    CONSTRAINT fk_hero_threads_hero     FOREIGN KEY (hero_id)      REFERENCES entities(id)  ON DELETE CASCADE,
    CONSTRAINT fk_hero_threads_about    FOREIGN KEY (about_entity) REFERENCES entities(id)  ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Pages a Director also follows for a thread. No player is told they exist.
CREATE TABLE IF NOT EXISTS hero_thread_follows (
    thread_id   BIGINT   NOT NULL,
    entity_id   CHAR(36) NOT NULL,
    campaign_id CHAR(36) NOT NULL,
    PRIMARY KEY (thread_id, entity_id),
    KEY idx_hero_thread_follows_campaign (campaign_id),
    CONSTRAINT fk_hero_thread_follows_thread FOREIGN KEY (thread_id) REFERENCES hero_threads(id) ON DELETE CASCADE,
    CONSTRAINT fk_hero_thread_follows_page   FOREIGN KEY (entity_id) REFERENCES entities(id)     ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
