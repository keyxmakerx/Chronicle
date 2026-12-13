-- 001_page_questions: the Open question page block. A question is
-- something the heroes don't understand, with the true layers under it and
-- the tries made at it.
--
-- name and shown are columns because players are sent shown questions only;
-- the test, layers, wrong answers, angles, what was learned and the tries
-- are one JSON document validated by the service. version guards concurrent
-- edits, which matter because several players and the Director can write
-- during play. Foreign keys point at core tables only, which migrate before
-- any plugin, and the collation matches them; deleting a page deletes its
-- questions.
CREATE TABLE IF NOT EXISTS page_questions (
    id           CHAR(36)     NOT NULL,
    campaign_id  CHAR(36)     NOT NULL,
    entity_id    CHAR(36)     NOT NULL,
    name         VARCHAR(160) NOT NULL,
    shown        TINYINT(1)   NOT NULL DEFAULT 0,
    data         LONGTEXT     NOT NULL,
    version      INT          NOT NULL DEFAULT 1,
    created_by   CHAR(36)     NULL,
    updated_by   CHAR(36)     NULL,
    created_at   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    KEY idx_page_questions_page (entity_id, created_at),
    CONSTRAINT fk_page_questions_entity   FOREIGN KEY (entity_id)   REFERENCES entities(id)  ON DELETE CASCADE,
    CONSTRAINT fk_page_questions_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
