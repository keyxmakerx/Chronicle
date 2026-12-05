-- 009_crafting_roll_deck: a recipe's project roll can draw from a card deck.
--
-- roll_deck is the id of a deck of the recipe's campaign, NULL for the
-- game system's dice (every existing recipe). It is deliberately not a
-- foreign key: the decks tables belong to another plugin, so a deck deleted
-- later leaves the id behind and the roll refuses with a plain sentence
-- until the Director picks again.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
ALTER TABLE crafting_recipes
    ADD COLUMN IF NOT EXISTS roll_deck CHAR(36) NULL AFTER stat;
