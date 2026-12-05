-- A campaign's named groups of players, such as "The Salt Crew". A Director
-- offers a level-up extra to a group; other features can reuse the list later.
--
-- These are not the permission groups of campaign_groups: those grant access
-- to pages, so editing one changes who can read what. A player group only says
-- who a thing is offered to, and may be edited freely.
--
-- user_ids is a JSON array of user ids, written whole by one UPDATE so a
-- members change is atomic. It carries no foreign key: a member who leaves
-- stays listed and is ignored when the group is resolved against the current
-- members. The unique name is case-insensitive through the table collation.
-- Only campaigns is referenced (core table, core migration). No data to
-- backfill: no row means the campaign has no groups.

CREATE TABLE IF NOT EXISTS campaign_player_groups (
    id          CHAR(36)    NOT NULL PRIMARY KEY,
    campaign_id CHAR(36)    NOT NULL,
    name        VARCHAR(60) NOT NULL,
    user_ids    JSON        NOT NULL,
    created_at  DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,

    UNIQUE KEY uq_campaign_player_groups_name (campaign_id, name),

    CONSTRAINT fk_campaign_player_groups_campaign
        FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
