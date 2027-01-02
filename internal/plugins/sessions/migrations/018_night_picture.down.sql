-- Revert 018_night_picture. Which picture opens which night is lost; the
-- pictures themselves stay.
ALTER TABLE sessions DROP FOREIGN KEY IF EXISTS fk_sessions_picture;
ALTER TABLE sessions DROP COLUMN IF EXISTS picture_id;
