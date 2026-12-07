-- 033_moon_reveals — the days a hidden moon is shown to players.
--
-- calendar_moons.hidden_from_players stays the master switch. A reveal lifts
-- it for some days, so a moon the Director keeps secret can be seen on the
-- nights it rises over a festival or across a stretch of days.
--
-- calendar_moon_reveals: one row per reveal. kind 'days' holds an inclusive
-- start..end range (end NULL is the single day start). kind 'event' holds
-- event_id instead: the moon is shown on every day that event spans, on
-- every occurrence if it repeats, and the date columns stay NULL. A reveal
-- on a moon that is not hidden does nothing. Rows cascade with the moon,
-- the calendar and the event.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
CREATE TABLE IF NOT EXISTS calendar_moon_reveals (
    id          INT          NOT NULL AUTO_INCREMENT PRIMARY KEY,
    calendar_id VARCHAR(36)  NOT NULL,
    moon_id     INT          NOT NULL,
    kind        VARCHAR(10)  NOT NULL,
    start_year  INT          DEFAULT NULL,
    start_month INT          DEFAULT NULL,
    start_day   INT          DEFAULT NULL,
    end_year    INT          DEFAULT NULL,
    end_month   INT          DEFAULT NULL,
    end_day     INT          DEFAULT NULL,
    event_id    VARCHAR(36)  DEFAULT NULL,
    created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,

    INDEX idx_cal_moon_reveals_calendar (calendar_id),
    INDEX idx_cal_moon_reveals_moon (moon_id),
    INDEX idx_cal_moon_reveals_event (event_id),
    CONSTRAINT fk_cal_moon_reveals_calendar FOREIGN KEY (calendar_id) REFERENCES calendars(id) ON DELETE CASCADE,
    CONSTRAINT fk_cal_moon_reveals_moon FOREIGN KEY (moon_id) REFERENCES calendar_moons(id) ON DELETE CASCADE,
    CONSTRAINT fk_cal_moon_reveals_event FOREIGN KEY (event_id) REFERENCES calendar_events(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
