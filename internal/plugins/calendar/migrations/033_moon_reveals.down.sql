-- 033_moon_reveals (down) — drop the reveals. A hidden moon is then hidden
-- from players on every day again. Destroys every reveal; take a backup
-- first if they matter. Idempotent.
DROP TABLE IF EXISTS calendar_moon_reveals;
