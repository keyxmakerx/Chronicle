-- 004_deck_effects: cards that say what they do.
--
-- deck_cards.effects_json is a card's effects, a list of at most four
-- ({kind: number, field, by} or {kind: condition, field, value}), NULL for
-- none. The service validates every write against the character sheet; the
-- column is never sent to a player except as part of a face-up card.
--
-- deck_effect_plays is one play of such a card from a hero's hand: what it did
-- to the hero's sheet (applied: per effect the field, the number before and
-- after, or the condition and whether it was already on) so the play can be
-- undone, once. It is written after the move commits, because the sheet is
-- another plugin's, so a play whose effects failed leaves no row.
--
-- hero_id, copy_id and card_id carry no foreign key: a copy that returns to the
-- pile is given a new id in place, a card can be deleted and a hero page purged
-- while the row still says what happened. card_name is kept for the same
-- reason. left_zone and left_holder_entity_id are where the play put the copy,
-- so an undo can tell whether it is still there. A campaign or deck going
-- takes its rows with it. Rows older than the window the sheet reads are
-- pruned when a new play for the same hero is written.
--
-- Idempotent: applies on a fresh database and a second time on top of itself.
ALTER TABLE deck_cards ADD COLUMN IF NOT EXISTS effects_json TEXT NULL;

CREATE TABLE IF NOT EXISTS deck_effect_plays (
    id                    CHAR(36)     NOT NULL,
    campaign_id           CHAR(36)     NOT NULL,
    deck_id               CHAR(36)     NOT NULL,
    card_id               CHAR(36)     NOT NULL,
    card_name             VARCHAR(120) NOT NULL,
    copy_id               CHAR(36)     NOT NULL,
    hero_id               CHAR(36)     NOT NULL,
    applied               TEXT         NOT NULL,
    left_zone             VARCHAR(8)   NOT NULL DEFAULT '',
    left_holder_entity_id CHAR(36)     NULL,
    played_by             CHAR(36)     NOT NULL,
    created_at            DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    undone_at             DATETIME     NULL,
    undone_by             CHAR(36)     NULL,
    PRIMARY KEY (id),
    KEY idx_deck_effect_plays_hero (campaign_id, hero_id, created_at),
    KEY idx_deck_effect_plays_copy (campaign_id, copy_id),
    CONSTRAINT fk_deck_effect_plays_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE,
    CONSTRAINT fk_deck_effect_plays_deck     FOREIGN KEY (deck_id)     REFERENCES decks(id)     ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
