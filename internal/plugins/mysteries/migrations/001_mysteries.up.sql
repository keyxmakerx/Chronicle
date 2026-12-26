-- 001_mysteries: what the party must work out, and the pages that can give each
-- answer away. title, body and hint are the Director's own. Players read
-- mystery_told.body and mysteries.heading, which are separate words, so
-- renaming a mystery or an answer never changes what players read.
CREATE TABLE IF NOT EXISTS mysteries (
    id          BIGINT       NOT NULL AUTO_INCREMENT,
    campaign_id CHAR(36)     NOT NULL,
    title       VARCHAR(200) NOT NULL,
    heading     VARCHAR(200) NOT NULL DEFAULT '',
    sort_order  INT          NOT NULL DEFAULT 0,
    created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    KEY idx_mysteries_campaign (campaign_id, sort_order),
    CONSTRAINT fk_mysteries_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- found_entity is the page it was found on; NULL when it came another way.
CREATE TABLE IF NOT EXISTS mystery_answers (
    id           BIGINT       NOT NULL AUTO_INCREMENT,
    campaign_id  CHAR(36)     NOT NULL,
    mystery_id   BIGINT       NOT NULL,
    body         VARCHAR(200) NOT NULL,
    sort_order   INT          NOT NULL DEFAULT 0,
    found_at     DATETIME     NULL,
    found_entity CHAR(36)     NULL,
    PRIMARY KEY (id),
    KEY idx_mystery_answers_campaign (campaign_id, mystery_id, sort_order),
    CONSTRAINT fk_mystery_answers_mystery FOREIGN KEY (mystery_id)   REFERENCES mysteries(id) ON DELETE CASCADE,
    CONSTRAINT fk_mystery_answers_page    FOREIGN KEY (found_entity) REFERENCES entities(id)  ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- rumour_id has no foreign key: it names a rumours plugin row, whose table may
-- be missing. A page is a way in once per answer.
CREATE TABLE IF NOT EXISTS mystery_ways (
    id          BIGINT       NOT NULL AUTO_INCREMENT,
    campaign_id CHAR(36)     NOT NULL,
    answer_id   BIGINT       NOT NULL,
    entity_id   CHAR(36)     NOT NULL,
    hint        VARCHAR(200) NOT NULL DEFAULT '',
    rumour_id   CHAR(36)     NOT NULL DEFAULT '',
    PRIMARY KEY (id),
    UNIQUE KEY uq_mystery_ways_page (answer_id, entity_id),
    KEY idx_mystery_ways_campaign (campaign_id),
    KEY idx_mystery_ways_entity (entity_id),
    CONSTRAINT fk_mystery_ways_answer FOREIGN KEY (answer_id) REFERENCES mystery_answers(id) ON DELETE CASCADE,
    CONSTRAINT fk_mystery_ways_page   FOREIGN KEY (entity_id) REFERENCES entities(id)        ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- A row here is what makes an answer public; it goes with its answer.
CREATE TABLE IF NOT EXISTS mystery_told (
    answer_id   BIGINT       NOT NULL,
    campaign_id CHAR(36)     NOT NULL,
    body        VARCHAR(280) NOT NULL,
    PRIMARY KEY (answer_id),
    KEY idx_mystery_told_campaign (campaign_id),
    CONSTRAINT fk_mystery_told_answer FOREIGN KEY (answer_id) REFERENCES mystery_answers(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
