-- sessions.picture_id is the picture that opens a night in the logbook, put
-- there by hand. NULL for a night without one. Purging the picture clears it.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.

ALTER TABLE sessions
  ADD COLUMN IF NOT EXISTS picture_id CHAR(36) NULL DEFAULT NULL;

ALTER TABLE sessions
  DROP FOREIGN KEY IF EXISTS fk_sessions_picture;

ALTER TABLE sessions
  ADD CONSTRAINT fk_sessions_picture
    FOREIGN KEY (picture_id) REFERENCES media_files(id) ON DELETE SET NULL;
