-- Revert 017_rsvp_token_night. Links already mailed go back to answering the
-- series as a whole.
ALTER TABLE session_rsvp_tokens DROP COLUMN IF EXISTS occurrence_date;
