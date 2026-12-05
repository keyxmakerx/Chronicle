-- A pending request is re-created the next time the other world is refused,
-- so dropping the columns loses no source-of-truth data.
ALTER TABLE api_keys DROP COLUMN IF EXISTS pending_device_at;
ALTER TABLE api_keys DROP COLUMN IF EXISTS pending_device_ip;
ALTER TABLE api_keys DROP COLUMN IF EXISTS pending_device_fingerprint;
