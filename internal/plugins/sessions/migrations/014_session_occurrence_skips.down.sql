-- Revert 014_session_occurrence_skips. Nights taken out of a series come back
-- into it; the one-off nights made in their place stay.
DROP TABLE IF EXISTS session_occurrence_skips;
