-- 005_card_sign: a card can wear its own rune.
--
-- deck_cards.sign is one of the rune signs, or '' for the card's kind sign.
-- The service checks every write against the list.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
ALTER TABLE deck_cards ADD COLUMN IF NOT EXISTS sign VARCHAR(16) NOT NULL DEFAULT '';
