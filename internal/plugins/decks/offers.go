package decks

// offers.go is the "pick one of three" ask: the Director asks, three different
// cards are picked at that moment from what the player could draw, and the
// player sees their faces and keeps one. The cards never leave the pile until
// then, so an offer nobody answers holds nothing back. Choosing them when the
// Director asks, not when the player looks, means looking again shows the same
// three.

import (
	"context"
)

// OfferedCard is one card of an offer as the asked player reads it. It has no
// card id: a pick is a place in the offer.
type OfferedCard struct {
	// Place counts from 1.
	Place int
	Face  Face
	// Gone is a card whose last copy has left the pile since the ask.
	Gone bool
}

// offerFor picks the cards to lay in front of a player: different cards, each
// with a copy in the pile, among those their own draw may pull, by chance and
// weighted by copies as a draw is. The "kept for last" card is offered only
// when there is too little else, and "comes up next" plays no part.
func (s *service) offerFor(ctx context.Context, campaignID string, d Deck, player Viewer) ([]string, error) {
	cards, err := s.repo.ListCards(ctx, campaignID, d.ID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	copies, err := s.repo.ListCopies(ctx, campaignID, d.ID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	allowed := s.eligibleForPlayer(ctx, campaignID, d, cards, player)
	var main, last []string
	for _, c := range copies {
		switch {
		case c.Zone != ZonePile || (allowed != nil && !allowed[c.CardID]):
		case c.CardID == d.LastCardID:
			last = append(last, c.CardID)
		default:
			main = append(main, c.CardID)
		}
	}
	var out []string
	for _, from := range [][]string{main, last} {
		for len(out) < OfferSize && len(from) > 0 {
			id := from[s.pick(len(from))]
			out = append(out, id)
			var rest []string
			for _, other := range from {
				if other != id {
					rest = append(rest, other)
				}
			}
			from = rest
		}
	}
	if len(out) < 2 {
		return nil, errConflictMsg("There are not two different cards left to pick from. Ask them to draw instead.")
	}
	return out, nil
}

// offered reads an offer's faces for the player it was made to.
func (r *request) offered(d Deck, ask DrawAsk) ([]OfferedCard, error) {
	cards, err := r.s.repo.ListCards(r.ctx, r.cid, d.ID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	copies, err := r.s.repo.ListCopies(r.ctx, r.cid, d.ID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	inPile := map[string]bool{}
	for _, c := range copies {
		if c.Zone == ZonePile {
			inPile[c.CardID] = true
		}
	}
	cards = r.s.withRuleEffects(r.ctx, r.cid, cards)
	r.s.printLines(r.ctx, r.cid, d, r.v, cards)
	byID := make(map[string]Card, len(cards))
	for _, c := range cards {
		byID[c.ID] = c
	}
	out := make([]OfferedCard, 0, len(ask.Offer))
	for i, id := range ask.Offer {
		c, ok := byID[id]
		if !ok {
			// The card was deleted; its place stays so a pick still means the
			// card the player pressed.
			out = append(out, OfferedCard{Place: i + 1, Gone: true})
			continue
		}
		out = append(out, OfferedCard{Place: i + 1, Face: faceOf(c), Gone: !inPile[id]})
	}
	return out, nil
}

// pickFrom is the card an answer to an offer takes. A screen that does not
// know offers answers with no pick, which leaves it to chance among the cards
// offered.
func (s *service) pickFrom(ask DrawAsk, in DrawInput) (string, error) {
	if in.AskKey != "" && in.AskKey != ask.ID {
		return "", errConflictMsg("You were asked again with other cards. Look again before you pick.")
	}
	if in.Pick < 0 || in.Pick > len(ask.Offer) {
		return "", errInvalid("pick one of the cards offered")
	}
	if in.Pick == 0 {
		return ask.Offer[s.pick(len(ask.Offer))], nil
	}
	return ask.Offer[in.Pick-1], nil
}
