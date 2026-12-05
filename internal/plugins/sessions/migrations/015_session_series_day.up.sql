-- sessions.recurrence_day_of_month is a monthly series' own day of the month.
-- A night in a short month is clamped (the 31st falls on Feb 28), and the
-- next night is built from that clamped date, so without the series' own day
-- it would stay on the 28th for good. NULL on existing rows: they keep
-- counting from their scheduled date until the series is saved again.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.

ALTER TABLE sessions
  ADD COLUMN IF NOT EXISTS recurrence_day_of_month TINYINT UNSIGNED NULL DEFAULT NULL;
