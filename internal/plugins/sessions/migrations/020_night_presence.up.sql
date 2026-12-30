-- Corrections to who was at a game night. A night's presence is each member's
-- answer for that date unless a row here says otherwise, so only the
-- differences are stored and the answers are never changed.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
CREATE TABLE IF NOT EXISTS session_night_presence (
    session_id CHAR(36)   NOT NULL,
    night_date DATE       NOT NULL,
    user_id    CHAR(36)   NOT NULL,
    was_there  TINYINT(1) NOT NULL,
    set_by     CHAR(36)   NOT NULL,
    updated_at DATETIME   NOT NULL DEFAULT CURRENT_TIMESTAMP,

    PRIMARY KEY (session_id, night_date, user_id),
    CONSTRAINT fk_session_night_presence_session FOREIGN KEY (session_id) REFERENCES sessions(id) ON DELETE CASCADE,
    CONSTRAINT fk_session_night_presence_user    FOREIGN KEY (user_id)    REFERENCES users(id)    ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
