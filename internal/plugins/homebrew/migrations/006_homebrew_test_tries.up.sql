-- Where a hero stands with a test step's retry rule: one row per hero per
-- step of a recipe, holding when they last tried and whether the Director
-- has allowed another go since. Idempotent.
CREATE TABLE IF NOT EXISTS homebrew_test_tries (
    campaign_id CHAR(36)    NOT NULL,
    recipe_id   CHAR(36)    NOT NULL,
    step_key    VARCHAR(40) NOT NULL,
    hero_key    VARCHAR(80) NOT NULL,
    tried_at    DATETIME    NOT NULL,
    allowed     TINYINT(1)  NOT NULL DEFAULT 0,
    PRIMARY KEY (campaign_id, recipe_id, step_key, hero_key),
    CONSTRAINT fk_homebrew_test_tries_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
