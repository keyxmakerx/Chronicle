-- Revert 016_night_lines. The Journal notes stay as ordinary notes; only
-- their link to a game night goes, and the lines are lost.
DROP TABLE IF EXISTS session_night_notes;
DROP TABLE IF EXISTS session_night_lines;
