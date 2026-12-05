-- A key is locked to the one Foundry world that first used it
-- (device_fingerprint). When a different world presents the key it is refused,
-- and the latest such attempt is kept here so the campaign owner can see it
-- and press Allow ("yes, this is me") in Chronicle. Only the latest request is
-- kept; all three are NULL when nothing is waiting.
ALTER TABLE api_keys ADD COLUMN IF NOT EXISTS pending_device_fingerprint VARCHAR(255) DEFAULT NULL AFTER module_version;
ALTER TABLE api_keys ADD COLUMN IF NOT EXISTS pending_device_ip VARCHAR(45) DEFAULT NULL AFTER pending_device_fingerprint;
ALTER TABLE api_keys ADD COLUMN IF NOT EXISTS pending_device_at DATETIME DEFAULT NULL AFTER pending_device_ip;
