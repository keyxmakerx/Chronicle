-- Revert 019_night_recaps. Every recap written for a later night of a series,
-- and which picture opens it, is lost. The series' own recaps and the picture
-- files stay.
DROP TABLE IF EXISTS session_night_recaps;
