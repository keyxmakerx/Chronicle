-- Reverses 011_crafting_study_tests. IF EXISTS so a second run is harmless.
ALTER TABLE crafting_studies
    DROP COLUMN IF EXISTS cleared,
    DROP COLUMN IF EXISTS result_line,
    DROP COLUMN IF EXISTS result_key;
ALTER TABLE crafting_spoil_lines DROP FOREIGN KEY IF EXISTS fk_crafting_spoil_lines_carried;
ALTER TABLE crafting_spoil_lines
    DROP COLUMN IF EXISTS carried_by,
    DROP COLUMN IF EXISTS study_retry,
    DROP COLUMN IF EXISTS study_says,
    DROP COLUMN IF EXISTS study_skills,
    DROP COLUMN IF EXISTS study_difficulty;
