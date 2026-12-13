-- 005_deck_asks: a Director asking one player to draw, and a deck's description.
--
-- deck_draw_asks holds one open ask per deck and player: the hero the card
-- goes to and who asked. The player's draw that answers it deletes the row in
-- the same transaction, so one ask is one card. decks.description is the
-- Director's one-line note on what a deck is for; it is never sent to a
-- player.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
CREATE TABLE IF NOT EXISTS deck_draw_asks (
    id          CHAR(36)  NOT NULL,
    campaign_id CHAR(36)  NOT NULL,
    deck_id     CHAR(36)  NOT NULL,
    user_id     CHAR(36)  NOT NULL,
    hero_id     CHAR(36)  NOT NULL,
    asked_by    CHAR(36)  NOT NULL,
    created_at  DATETIME  NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    UNIQUE KEY uq_deck_draw_asks (deck_id, user_id),
    KEY idx_deck_draw_asks_user (campaign_id, user_id),
    CONSTRAINT fk_deck_draw_asks_deck FOREIGN KEY (deck_id) REFERENCES decks(id)    ON DELETE CASCADE,
    CONSTRAINT fk_deck_draw_asks_user FOREIGN KEY (user_id) REFERENCES users(id)    ON DELETE CASCADE,
    CONSTRAINT fk_deck_draw_asks_hero FOREIGN KEY (hero_id) REFERENCES entities(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

ALTER TABLE decks ADD COLUMN IF NOT EXISTS description VARCHAR(200) NOT NULL DEFAULT '';
