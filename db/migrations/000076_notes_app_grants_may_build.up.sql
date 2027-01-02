-- Whether a notes grant may also build monsters and heroes for its holder.
-- Off for every grant made before the question was asked: the Allow window
-- they pressed promised nothing beyond their screen.
ALTER TABLE notes_app_grants
    ADD COLUMN IF NOT EXISTS may_build BOOLEAN NOT NULL DEFAULT FALSE;
