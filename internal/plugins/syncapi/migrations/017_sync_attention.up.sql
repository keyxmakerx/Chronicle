-- Sync problems that need the DM: a failed write Foundry made, or a clash
-- where Chronicle and Foundry changed the same page. A row is open until a
-- later success on the same thing closes it or the DM settles it. A clash
-- keeps both versions (what Foundry sent, what Chronicle held) so either can
-- be brought back; the copies can hold GM-only text and are read only by the
-- DM team. Rows go 30 days after they are settled or last seen.

CREATE TABLE IF NOT EXISTS sync_attention (
    id             BIGINT       NOT NULL AUTO_INCREMENT,
    campaign_id    CHAR(36)     NOT NULL,
    kind           VARCHAR(16)  NOT NULL,
    resource_kind  VARCHAR(20)  NOT NULL DEFAULT '',
    resource_id    VARCHAR(64)  NOT NULL DEFAULT '',
    resource_name  VARCHAR(200) NOT NULL DEFAULT '',
    call_desc      VARCHAR(200) NOT NULL DEFAULT '',
    status         VARCHAR(16)  NOT NULL DEFAULT '',
    message        VARCHAR(500) NOT NULL DEFAULT '',
    event_id       BIGINT       NULL,
    opened_at      DATETIME(3)  NOT NULL,
    seen_at        DATETIME(3)  NOT NULL,
    repeats        INT          NOT NULL DEFAULT 1,
    foundry_name   VARCHAR(200) NULL,
    foundry_entry  MEDIUMTEXT   NULL,
    chronicle_name VARCHAR(200) NULL,
    chronicle_entry MEDIUMTEXT  NULL,
    resolved_at    DATETIME(3)  NULL,
    resolved_by    CHAR(36)     NULL,
    resolution     VARCHAR(24)  NOT NULL DEFAULT '',

    PRIMARY KEY (id),
    KEY idx_sync_attention_open (campaign_id, resolved_at, kind, resource_id),
    KEY idx_sync_attention_prune (resolved_at, seen_at),
    CONSTRAINT fk_sync_attention_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
