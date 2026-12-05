-- 001_sheet_field_changes: the history of a page's field values (a hero's
-- class, domains, traits, numbers). Page history keeps only the title and
-- text; this keeps the rest, so a change nobody wanted can be undone.
--
-- changes is a JSON array of {key, old, new}, one entry per field the write
-- changed; old or new is absent when the field was blank. source_kind and
-- source_label say which door the write came through (web, foundry, ai...),
-- user_id who it ran as; '' when no one. No foreign key to users: the row only
-- records who changed what.
CREATE TABLE IF NOT EXISTS sheet_field_changes (
    id           BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    campaign_id  CHAR(36)     NOT NULL,
    entity_id    CHAR(36)     NOT NULL,
    user_id      CHAR(36)     NOT NULL DEFAULT '',
    source_kind  VARCHAR(20)  NOT NULL DEFAULT '',
    source_label VARCHAR(100) NOT NULL DEFAULT '',
    changes      MEDIUMTEXT   NOT NULL,
    created_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    KEY idx_sheet_field_changes_entity (entity_id, id),
    CONSTRAINT fk_sheet_field_changes_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE,
    CONSTRAINT fk_sheet_field_changes_entity   FOREIGN KEY (entity_id)   REFERENCES entities(id)  ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Who besides the Director team may open a sheet's history: Scribes, or each
-- player for the hero they claimed. until NULL means until the Director takes
-- it back; a past until means it has run out.
CREATE TABLE IF NOT EXISTS sheet_history_access (
    campaign_id  CHAR(36)     NOT NULL,
    audience     VARCHAR(20)  NOT NULL,
    until        DATETIME(3)  NULL,
    granted_by   CHAR(36)     NOT NULL DEFAULT '',
    created_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (campaign_id, audience),
    CONSTRAINT fk_sheet_history_access_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
