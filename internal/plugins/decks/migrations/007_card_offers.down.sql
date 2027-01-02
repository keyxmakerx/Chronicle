ALTER TABLE deck_copies DROP COLUMN IF EXISTS shown_all;
ALTER TABLE deck_draw_asks DROP COLUMN IF EXISTS card_id;
ALTER TABLE deck_draw_asks DROP COLUMN IF EXISTS offer_json;
