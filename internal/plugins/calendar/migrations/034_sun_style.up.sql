-- 034_sun_style — how a calendar's sun is drawn, beside its colour.
--
-- calendars.sun_style: 'plain' (the sun as before), 'black' (a dark disc
-- with a pale crown, and a dim day), 'rimmed' (a hard white rim) or
-- 'ringed' (a standing ring of light with two bright spots). Validated in Go.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
ALTER TABLE calendars
  ADD COLUMN IF NOT EXISTS sun_style VARCHAR(12) NOT NULL DEFAULT 'plain';
