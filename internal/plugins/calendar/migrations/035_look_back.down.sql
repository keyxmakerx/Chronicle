-- Reverts 035_look_back. Which events were rung, how far the Director had
-- looked back and the game-night setting are lost; no event's status is.
ALTER TABLE calendar_events
  DROP COLUMN IF EXISTS ask_after;

ALTER TABLE calendars
  DROP COLUMN IF EXISTS ask_at_night_end,
  DROP COLUMN IF EXISTS looked_back_year,
  DROP COLUMN IF EXISTS looked_back_month,
  DROP COLUMN IF EXISTS looked_back_day,
  DROP COLUMN IF EXISTS look_back_to_year,
  DROP COLUMN IF EXISTS look_back_to_month,
  DROP COLUMN IF EXISTS look_back_to_day;
