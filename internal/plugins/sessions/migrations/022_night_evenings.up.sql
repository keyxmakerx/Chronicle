-- What the Director answered and left out when ending a game night, kept apart
-- from the recap: every member can read a recap, and these are the Director's
-- working notes for one. One row per night of a series. ended_at is NULL while
-- the night is still open.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
CREATE TABLE IF NOT EXISTS session_evenings (
    session_id  CHAR(36)    NOT NULL,
    night_date  DATE        NOT NULL,
    notes       TEXT        NOT NULL,
    ended_at    DATETIME(3) NULL,
    updated_at  DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,

    PRIMARY KEY (session_id, night_date),
    CONSTRAINT fk_session_evenings_session FOREIGN KEY (session_id) REFERENCES sessions(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
