-- Reverse 000070. Links that were on hold become ordinary links again, so
-- anyone who still holds the provider account can sign in with it.
ALTER TABLE user_identities DROP COLUMN IF EXISTS held_at;
