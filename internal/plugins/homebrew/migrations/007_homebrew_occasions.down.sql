-- Reverses 007_homebrew_occasions. IF EXISTS so a second run is harmless.
ALTER TABLE homebrew_runs DROP COLUMN IF EXISTS at_fight_end;
DROP TABLE IF EXISTS homebrew_occasions;
