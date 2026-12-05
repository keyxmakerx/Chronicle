-- A linked provider sign-in can be put on hold after a password reset or
-- "sign out everywhere": while held_at is set the link cannot sign anyone in,
-- until the owner confirms it (clears held_at) or removes it. NULL means not
-- held, so every existing link keeps working. Core table, core migration.

ALTER TABLE user_identities ADD COLUMN IF NOT EXISTS held_at DATETIME NULL AFTER last_used_at;
