-- 035_look_back — which events ask what became of them, and when.
--
-- calendar_events.ask_after: the bell. An event is silent unless the
-- Director rings it; a silent event reads as happened once its day passes.
--
-- calendars.looked_back_year/_month/_day: the day the Director has looked
-- back up to. Rung events from it up to today wait to be answered. NULL
-- until today first moves forward, so nothing older is ever asked about.
--
-- calendars.ask_at_night_end: ask once when a game night is marked played,
-- instead of as the days pass. calendars.look_back_to_*: today as it stood
-- at the last played night, which is as far as that list reaches.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
ALTER TABLE calendar_events
  ADD COLUMN IF NOT EXISTS ask_after TINYINT(1) NOT NULL DEFAULT 0;

ALTER TABLE calendars
  ADD COLUMN IF NOT EXISTS ask_at_night_end   TINYINT(1) NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS looked_back_year   INT DEFAULT NULL,
  ADD COLUMN IF NOT EXISTS looked_back_month  INT DEFAULT NULL,
  ADD COLUMN IF NOT EXISTS looked_back_day    INT DEFAULT NULL,
  ADD COLUMN IF NOT EXISTS look_back_to_year  INT DEFAULT NULL,
  ADD COLUMN IF NOT EXISTS look_back_to_month INT DEFAULT NULL,
  ADD COLUMN IF NOT EXISTS look_back_to_day   INT DEFAULT NULL;
