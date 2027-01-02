-- 007_card_offers: asking a player to pick one of three, and turning a held card
-- over for everyone.
--
-- deck_draw_asks.offer_json holds the cards a Director's ask offers, as a
-- list of this deck's card ids, NULL for an ordinary ask. The cards stay in
-- the pile until the player picks one.
-- deck_draw_asks.card_id is the one card a Director chose for the player to
-- draw, NULL when chance decides. It is never sent to the player.
-- deck_copies.shown_all is 1 on a card a Director turned over for everyone
-- while it stays in a hero's hand. It only means something with is_open.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
ALTER TABLE deck_draw_asks ADD COLUMN IF NOT EXISTS offer_json TEXT NULL;
ALTER TABLE deck_draw_asks ADD COLUMN IF NOT EXISTS card_id VARCHAR(64) NULL;
ALTER TABLE deck_copies ADD COLUMN IF NOT EXISTS shown_all TINYINT(1) NOT NULL DEFAULT 0;
