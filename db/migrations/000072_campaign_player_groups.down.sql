-- Reverse 000072: the table holds only groups this migration introduced, so
-- dropping it loses nothing else.
DROP TABLE IF EXISTS campaign_player_groups;
