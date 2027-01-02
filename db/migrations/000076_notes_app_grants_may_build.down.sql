-- Reverse 000076: no grant may build.
ALTER TABLE notes_app_grants DROP COLUMN IF EXISTS may_build;
