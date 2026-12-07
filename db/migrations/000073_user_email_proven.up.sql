-- When an account's email was proven to belong to its owner: a password
-- reset link used from that inbox, a confirmed email change, or an account
-- made by a provider that vouched for the email. NULL means never proven. Provider sign-in links an
-- account by email only when this is set, because an address typed in at
-- registration on an open site proves nothing.
-- Core tables, core migration: no plugin tables referenced.

ALTER TABLE users ADD COLUMN IF NOT EXISTS email_proven_at DATETIME NULL;
