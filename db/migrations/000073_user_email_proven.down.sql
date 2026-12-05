-- Reverse 000073: drop the email-proven time.
ALTER TABLE users DROP COLUMN IF EXISTS email_proven_at;
