-- Reverses 005_homebrew_run_undo. IF EXISTS so a second run is harmless.
DROP INDEX IF EXISTS idx_homebrew_runs_scope ON homebrew_runs;
ALTER TABLE homebrew_runs
    DROP COLUMN IF EXISTS undone_by,
    DROP COLUMN IF EXISTS undone_at,
    DROP COLUMN IF EXISTS undo_json;
