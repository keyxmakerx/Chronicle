-- One night of a repeating game night taken out of its series: "This night
-- only" when a night is dragged to another day on the calendar. The series
-- keeps its pattern; the listed dates leave this one out. moved_to_session_id
-- is the one-off night made in its place (NULL when it was only called off),
-- and moving that night back is how the skip is undone.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
CREATE TABLE IF NOT EXISTS session_occurrence_skips (
    session_id          CHAR(36)    NOT NULL,
    occurrence_date     DATE        NOT NULL,
    moved_to_session_id CHAR(36)    DEFAULT NULL,
    created_at          DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,

    PRIMARY KEY (session_id, occurrence_date),
    CONSTRAINT fk_session_occ_skip_session FOREIGN KEY (session_id) REFERENCES sessions(id) ON DELETE CASCADE,
    CONSTRAINT fk_session_occ_skip_moved   FOREIGN KEY (moved_to_session_id) REFERENCES sessions(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
