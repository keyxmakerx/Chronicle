-- The night of a repeating series an emailed answer link asked about. A
-- series' answers are read per night, and the series can change between the
-- email and the press, so the night is kept with the link rather than worked
-- out later. NULL for a one-off night and for links made before this column.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
ALTER TABLE session_rsvp_tokens ADD COLUMN IF NOT EXISTS occurrence_date DATE DEFAULT NULL AFTER action;
