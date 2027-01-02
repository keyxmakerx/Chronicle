-- A rule set off by a day passing or a fight ending runs once for it, however
-- often the day is set again or the fight's end is reported. One row per rule
-- per occasion it ran for: rule_key names the rule by what it says, occasion is
-- the owner's name for the day or the fight. recipe_id and rule_key are empty
-- for a fight's end as a whole.
-- at_fight_end marks a held run the next fight's end lets go of; runs held
-- before this existed keep 0 and wait for the Director instead.
-- Idempotent: applies on a fresh database and a second time on top of itself.
CREATE TABLE IF NOT EXISTS homebrew_occasions (
    campaign_id CHAR(36)     NOT NULL,
    recipe_id   VARCHAR(36)  NOT NULL DEFAULT '',
    rule_key    VARCHAR(80)  NOT NULL DEFAULT '',
    occasion    VARCHAR(160) NOT NULL,
    used_at     DATETIME     NOT NULL,
    PRIMARY KEY (campaign_id, recipe_id, rule_key, occasion),
    CONSTRAINT fk_homebrew_occasions_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

ALTER TABLE homebrew_runs
    ADD COLUMN IF NOT EXISTS at_fight_end TINYINT(1) NOT NULL DEFAULT 0;
