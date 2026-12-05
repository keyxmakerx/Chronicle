-- 004_deck_effects: cards that say what they do.
--
-- deck_cards.effects_json holds a fate card's one effect, a bend ({kind:
-- bend, how}), NULL for none. A number or a condition on a hero's sheet is not
-- stored here: it is a Homebrew rule the card's effects are saved as. The
-- service validates every write; the column is never sent to a player except
-- as part of a face-up card.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
ALTER TABLE deck_cards ADD COLUMN IF NOT EXISTS effects_json TEXT NULL;
