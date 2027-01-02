-- The recap and picture of each later night of a repeating game night. A
-- series is one sessions row: its own date keeps using that row's recap and
-- picture_id columns, and every other date has a row here.
--
-- id exists for the boot reconciler of public text, which rewrites rows by it.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
CREATE TABLE IF NOT EXISTS session_night_recaps (
    session_id      CHAR(36) NOT NULL,
    night_date      DATE     NOT NULL,
    id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    recap           TEXT     DEFAULT NULL,
    recap_html      TEXT     DEFAULT NULL,
    recap_posted_at DATETIME DEFAULT NULL,
    picture_id      CHAR(36) DEFAULT NULL,
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,

    PRIMARY KEY (session_id, night_date),
    UNIQUE KEY uq_session_night_recaps_id (id),
    INDEX idx_session_night_recaps_posted (recap_posted_at),
    CONSTRAINT fk_session_night_recaps_session FOREIGN KEY (session_id) REFERENCES sessions(id) ON DELETE CASCADE,
    CONSTRAINT fk_session_night_recaps_picture FOREIGN KEY (picture_id) REFERENCES media_files(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
