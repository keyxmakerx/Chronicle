-- Reverses 009_crafting_roll_deck. IF EXISTS so a second run is harmless.
ALTER TABLE crafting_recipes DROP COLUMN IF EXISTS roll_deck;
