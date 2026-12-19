-- A game night's log: the short lines members jot down during it, and the
-- Journal notes a member added to it afterwards. Both belong to a night the
-- way session_night_entries does (a session row on one of its dates) and
-- follow it when it moves.
--
-- body_html is sanitised before it is stored; audience is who may read the
-- line, 'party' (every member) or 'me' (its writer only). A line has no
-- foreign key to a note: it is its own text. session_night_notes holds
-- only the link to a member's own note, never a copy, so the note's own
-- sharing still decides who can read it; note_id has no foreign key for the
-- same reason session_night_entries has none.
--
-- Lines keep milliseconds so two written in one second stay in the order they
-- were written.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
CREATE TABLE IF NOT EXISTS session_night_lines (
    id              CHAR(36)    NOT NULL,
    campaign_id     CHAR(36)    NOT NULL,
    session_id      CHAR(36)    NOT NULL,
    occurrence_date DATE        NOT NULL,
    user_id         CHAR(36)    NOT NULL,
    body_html       TEXT        NOT NULL,
    audience        VARCHAR(8)  NOT NULL DEFAULT 'party',
    created_at      DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at      DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),
    KEY idx_session_night_lines_night (session_id, occurrence_date),
    CONSTRAINT fk_session_night_line_session FOREIGN KEY (session_id) REFERENCES sessions(id) ON DELETE CASCADE,
    CONSTRAINT fk_session_night_line_user    FOREIGN KEY (user_id)    REFERENCES users(id)    ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS session_night_notes (
    session_id      CHAR(36) NOT NULL,
    occurrence_date DATE     NOT NULL,
    user_id         CHAR(36) NOT NULL,
    note_id         CHAR(36) NOT NULL,
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,

    PRIMARY KEY (session_id, occurrence_date, note_id),
    KEY idx_session_night_notes_note (note_id),
    CONSTRAINT fk_session_night_note_session FOREIGN KEY (session_id) REFERENCES sessions(id) ON DELETE CASCADE,
    CONSTRAINT fk_session_night_note_user    FOREIGN KEY (user_id)    REFERENCES users(id)    ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
