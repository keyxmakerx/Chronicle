-- A rule's steps can leave what an undo needs. undo_json is that, one entry
-- per step that can be taken back ({step, action, data}), NULL for a run that
-- left none or whose undo has finished. undone_at and undone_by claim the
-- undo once, with a conditional update, so two presses can't both change the
-- sheet. The person whose move set the run off is created_by, already kept.
-- scope is indexed so a hero's recent changes are read without scanning the
-- campaign's runs.
-- Idempotent: applies on a fresh database and a second time on top of itself.
ALTER TABLE homebrew_runs
    ADD COLUMN IF NOT EXISTS undo_json MEDIUMTEXT NULL,
    ADD COLUMN IF NOT EXISTS undone_at DATETIME NULL,
    ADD COLUMN IF NOT EXISTS undone_by CHAR(36) NULL;

CREATE INDEX IF NOT EXISTS idx_homebrew_runs_scope ON homebrew_runs (campaign_id, scope, created_at);
