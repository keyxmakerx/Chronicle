package decks

// draw_preview.go is the Director's preview of a player's draw: the same
// overlay a player sees, pulling the card a player's draw would take now,
// without moving anything. A Director never draws for real to see it.

import (
	"context"
)

// PreviewDrawView is a Director's read of the deck as a player's draw would
// show it: the pile and backs, never the shown spot.
func (s *service) PreviewDrawView(ctx context.Context, campaignID, deckID string, v Viewer) (*DrawView, error) {
	r := s.newRequest(ctx, campaignID, v)
	d, err := r.directorDeck(deckID)
	if err != nil {
		return nil, err
	}
	copies, err := s.repo.ListCopies(ctx, campaignID, d.ID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	pile := 0
	for _, c := range copies {
		if c.Zone == ZonePile {
			pile++
		}
	}
	out := &DrawView{DeckID: d.ID, Name: d.Name, Sub: deckSub(d.Kind, &pile), Shape: d.Look.Shape, Turn: d.Look.Turn,
		Look: d.Look, Pile: &pile, Fan: fanOf(&pile), Shown: []DrawShown{}}
	if pile == 0 {
		out.Refusal = nothingLeftWords
	}
	out.CanDraw = out.Refusal == ""
	return out, nil
}

// PreviewCard is the card a player's draw would take now: the card the
// Director is about to choose (chosen, a card of this deck with a copy in the
// pile), else the "comes up next" card while a copy of it is in the pile,
// else one picked as a player's draw picks (a card a player may pull, the
// "kept for last" card only when nothing else is left). Nothing moves and
// nothing is logged.
func (s *service) PreviewCard(ctx context.Context, campaignID, deckID string, v Viewer, chosen string) (*OpenedCard, error) {
	r := s.newRequest(ctx, campaignID, v)
	d, err := r.directorDeck(deckID)
	if err != nil {
		return nil, err
	}
	copies, err := s.repo.ListCopies(ctx, campaignID, d.ID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	cards, err := s.repo.ListCards(ctx, campaignID, d.ID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	allowed := s.eligibleForPlayer(ctx, campaignID, d, cards, v)
	var inPile, notLast []string
	for _, c := range copies {
		if c.Zone != ZonePile || (allowed != nil && !allowed[c.CardID]) {
			continue
		}
		inPile = append(inPile, c.CardID)
		if c.CardID != d.LastCardID {
			notLast = append(notLast, c.CardID)
		}
	}
	if len(inPile) == 0 {
		return nil, errConflictMsg("Nothing a player could draw is in the pile.")
	}
	pick := ""
	for _, id := range inPile {
		if id == d.NextCardID && pick == "" {
			pick = id
		}
	}
	if chosen != "" {
		found := false
		for _, id := range inPile {
			if id == chosen {
				found = true
			}
		}
		if !found {
			return nil, errConflictMsg("That card has no copy a player could draw in the pile.")
		}
		pick = chosen
	}
	if pick == "" {
		from := inPile
		if len(notLast) > 0 {
			from = notLast
		}
		pick = from[s.pick(len(from))]
	}
	var card Card
	for _, c := range cards {
		if c.ID == pick {
			card = c
		}
	}
	one := s.withRuleEffects(ctx, campaignID, []Card{card})
	s.printLines(ctx, campaignID, d, v, one)
	f := faceOf(one[0])
	return &OpenedCard{DeckID: d.ID, DeckName: d.Name, Look: d.Look,
		Copy: PlayerCopy{DeckID: d.ID, FaceUp: true, Face: &f}}, nil
}
