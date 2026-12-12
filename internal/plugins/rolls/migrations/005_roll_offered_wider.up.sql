-- 005_roll_offered_wider: room for every set key in the list of sets on offer.
--
-- dice_offered holds the offered set keys comma-separated. The longest list
-- that is stored is every set but one (every set is stored as empty), and the
-- set list grows with the dice engine, so 200 characters no longer held it.
-- Widening keeps every stored value.
ALTER TABLE campaign_roll_settings
    MODIFY COLUMN dice_offered VARCHAR(600) NOT NULL DEFAULT '';
