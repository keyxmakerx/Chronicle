-- 004_fight_records: a log of fights that have been played, so nothing is lost
-- when a fight ends (the Fight tab deletes its run on End, Foundry deletes its
-- combat). One row per fight; the combatants and events are one JSON document
-- the service validates. origin says which app played it and origin_key is that
-- app's own id for the fight, so a replayed save updates the row instead of
-- adding another. encounter_id has no foreign key: it only records which
-- planned encounter the fight ran and must not block deleting one. The
-- foreign key points at a core table, which migrates before any plugin, and
-- the collation matches it.
CREATE TABLE IF NOT EXISTS fight_records (
    id           CHAR(36)     NOT NULL,
    campaign_id  CHAR(36)     NOT NULL,
    origin       VARCHAR(10)  NOT NULL,
    origin_key   VARCHAR(80)  NOT NULL,
    encounter_id CHAR(36)     NULL,
    name         VARCHAR(160) NOT NULL DEFAULT '',
    status       VARCHAR(8)   NOT NULL DEFAULT 'running',
    rounds       INT          NOT NULL DEFAULT 0,
    started_at   DATETIME(3)  NOT NULL,
    ended_at     DATETIME(3)  NULL,
    updated_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    data         LONGTEXT     NOT NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uq_fight_records_origin (campaign_id, origin, origin_key),
    KEY idx_fight_records_recent (campaign_id, started_at),
    CONSTRAINT fk_fight_records_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
