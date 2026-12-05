-- 008_ai_connection_paused_by: remember who paused a key.
--
-- paused_by is the user who paused it; paused_by_level is the standing they
-- paused from ('self', 'owner' or 'admin'). A resume is refused to anyone
-- below that standing. Both stay NULL on a key that is not paused and on a
-- pause made before this column existed; such a pause may be lifted by the
-- campaign's owner or a site admin, not by the key's holder.
ALTER TABLE ai_connections ADD COLUMN IF NOT EXISTS paused_by VARCHAR(36) NULL DEFAULT NULL;
ALTER TABLE ai_connections ADD COLUMN IF NOT EXISTS paused_by_level VARCHAR(8) NULL DEFAULT NULL;
