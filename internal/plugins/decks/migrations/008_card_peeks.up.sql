-- 008_card_peeks: a player looking at a face-down card without turning it over.
--
-- deck_copies.peeked_at is when the card's holder last looked at it while it
-- lay face down in their hero's hand. It goes when the copy goes anywhere else.
-- deck_rooms.same_room is 1 for a campaign that plays in one room, where the
-- others see a card being turned, so no deck offers a peek. No row is 0.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
ALTER TABLE deck_copies ADD COLUMN IF NOT EXISTS peeked_at DATETIME NULL;
CREATE TABLE IF NOT EXISTS deck_rooms (
    campaign_id CHAR(36)   NOT NULL,
    same_room   TINYINT(1) NOT NULL DEFAULT 0,
    PRIMARY KEY (campaign_id),
    CONSTRAINT fk_deck_rooms_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
