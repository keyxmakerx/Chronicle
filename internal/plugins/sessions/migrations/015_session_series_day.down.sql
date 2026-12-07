-- Revert 015_session_series_day. Monthly series count from each row's
-- scheduled date again, so one on the 31st drifts to the 28th after February.
ALTER TABLE sessions DROP COLUMN IF EXISTS recurrence_day_of_month;
