-- 009_ai_brought_pictures: pictures a connected AI brought into a campaign,
-- by a web link or a drop link, before anyone used them.
--
-- The picture itself is a media file of the campaign, stored through the
-- media service's checks. This row says an AI brought it and from where
-- (source: the site's name, or 'drop'), so the review can say so, and so a
-- picture nobody kept can be put in the Trash: one no page uses and no
-- waiting request names, once its request was answered or a day has passed.
-- A row goes when its picture is kept by a page or put in the Trash.
CREATE TABLE IF NOT EXISTS ai_brought_pictures (
    media_id      VARCHAR(36)  NOT NULL,
    campaign_id   VARCHAR(36)  NOT NULL,
    connection_id BIGINT       NOT NULL,
    source        VARCHAR(255) NOT NULL DEFAULT '',
    created_at    DATETIME     NOT NULL,
    PRIMARY KEY (media_id),
    INDEX idx_ai_brought_pictures_created (created_at),
    CONSTRAINT fk_ai_brought_pictures_campaign FOREIGN KEY (campaign_id)
        REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
