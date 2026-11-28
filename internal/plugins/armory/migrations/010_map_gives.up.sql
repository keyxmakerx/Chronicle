-- 010_map_gives: which map a Director's give put on a Has Item line. A
-- Player sees a map only through a row here, joined to a live line the
-- Director made that holds at least one. Only armory's Give writes it, from
-- the map the Director picked, so nothing a page or a line's metadata says
-- can grant a map. A row goes with its line (taken back, moved away) or its
-- map.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
-- Maps rank before armory, so its foreign key is safe.
CREATE TABLE IF NOT EXISTS armory_map_gives (
    relation_id INT          NOT NULL PRIMARY KEY,
    campaign_id VARCHAR(36)  NOT NULL,
    map_id      VARCHAR(36)  NOT NULL,
    given_by    VARCHAR(36)  NOT NULL,
    given_at    TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_armory_map_gives_map (campaign_id, map_id),
    CONSTRAINT fk_armory_map_gives_relation FOREIGN KEY (relation_id)
        REFERENCES entity_relations(id) ON DELETE CASCADE,
    CONSTRAINT fk_armory_map_gives_map FOREIGN KEY (map_id)
        REFERENCES maps(id) ON DELETE CASCADE,
    CONSTRAINT fk_armory_map_gives_campaign FOREIGN KEY (campaign_id)
        REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
