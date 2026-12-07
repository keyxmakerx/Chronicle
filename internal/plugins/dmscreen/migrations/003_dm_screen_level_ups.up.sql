-- 003_dm_screen_level_ups: what the Director starts from the DM Screen's
-- party card: one level-up night, and one level-up row per hero in it.
--
-- A night holds what is shared by everyone in it: tonight's extras (a JSON
-- list the service validates and caps before every write) and whether picks
-- are checked before they are saved. A level-up row is one hero going from
-- from_level to to_level; from_level 0 means the sheet had no level. status
-- is open (started, nothing done), waiting (reserved for the player flow),
-- done or withdrawn. A hero has at most one open or waiting row: starting
-- again withdraws the earlier one in the same transaction, so there is no
-- unique key to trip over. Nothing here writes a hero's sheet.
-- created_by has no foreign key on purpose: it only records who started the
-- night and must not block removing a user. Rows go with their campaign, and
-- a level-up row with its hero. Core tables run before plugin ones and the
-- collation matches them, so the foreign keys are safe.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
CREATE TABLE IF NOT EXISTS dm_screen_level_up_nights (
    id          CHAR(36)    NOT NULL,
    campaign_id CHAR(36)    NOT NULL,
    extras      JSON        NOT NULL,
    check_picks TINYINT(1)  NOT NULL DEFAULT 1,
    created_by  CHAR(36)    NULL,
    created_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    KEY idx_dm_lun_campaign (campaign_id, created_at),
    CONSTRAINT fk_dm_lun_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS dm_screen_level_ups (
    id          CHAR(36)    NOT NULL,
    night_id    CHAR(36)    NOT NULL,
    campaign_id CHAR(36)    NOT NULL,
    entity_id   CHAR(36)    NOT NULL,
    from_level  INT         NOT NULL DEFAULT 0,
    to_level    INT         NOT NULL,
    status      VARCHAR(16) NOT NULL DEFAULT 'open',
    created_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    KEY idx_dm_lu_entity (entity_id, status),
    KEY idx_dm_lu_campaign (campaign_id, status),
    KEY idx_dm_lu_night (night_id),
    CONSTRAINT fk_dm_lu_night    FOREIGN KEY (night_id)    REFERENCES dm_screen_level_up_nights(id) ON DELETE CASCADE,
    CONSTRAINT fk_dm_lu_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE,
    CONSTRAINT fk_dm_lu_entity   FOREIGN KEY (entity_id)   REFERENCES entities(id)  ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
