package decks

// peek.go lets a player look at a face-down card they hold and leave it face
// down, where the deck allows it and the group doesn't play in one room. The
// copy keeps when it was looked at: Directors are shown it, the other players
// never, and the card's picture is open to its holder from then on.

import "context"

// sameRoom is whether the campaign plays in one room, read once per request.
// A failed read counts as yes, so no card is shown on a guess.
func (r *request) sameRoom() bool {
	if !r.roomF {
		r.roomF, r.room = true, true
		if r.s.screen != nil {
			if yes, err := r.s.screen.SameRoom(r.ctx, r.cid); err == nil {
				r.room = yes
			}
		}
	}
	return r.room
}

// mayPeek is whether holders may look at this deck's face-down cards now.
func (r *request) mayPeek(d Deck) bool { return d.Settings.Peek && !r.sameRoom() }

// Peek reads a face-down copy in the hand of a hero the viewer plays. Anyone
// else, a Director included, gets the answer of a card that is not there, and
// so does the party's hand, where a face belongs to everyone or to no one.
func (s *service) Peek(ctx context.Context, campaignID, deckID, copyID string, v Viewer) (*OpenedCard, error) {
	r := s.newRequest(ctx, campaignID, v)
	d, err := r.deck(deckID)
	if err != nil {
		return nil, sameNotFound(err)
	}
	c, err := r.lookupCopy(d, copyID)
	if err != nil {
		return nil, sameNotFound(err)
	}
	own, err := r.owns(c.HolderEntityID)
	if err != nil {
		return nil, err
	}
	if !own || c.Zone != ZoneHand {
		return nil, errNotFound("page")
	}
	if !r.mayPeek(d) {
		return nil, errForbidden("this deck's cards can't be looked at without turning them over")
	}
	if c.FaceUp {
		return nil, conflict("that card is already face up")
	}
	card, found, err := s.repo.GetCard(ctx, campaignID, d.ID, c.CardID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if !found {
		return nil, errNotFound("page")
	}
	one := s.withRuleEffects(ctx, campaignID, []Card{card})
	s.printLines(ctx, campaignID, d, v, one)
	// The mark comes before the face leaves, so a look is never unrecorded.
	ok, err := s.repo.MarkPeeked(ctx, c)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if !ok {
		return nil, errMoved()
	}
	if c.PeekedAt == nil && s.notify != nil {
		if people, err := s.members(ctx, campaignID); err == nil {
			s.notify.Changed(campaignID, Audience{Users: people.directors})
		}
	}
	f := faceOf(one[0])
	look := d.Look
	look.Kinds = kindsOf(d.Look, map[string]bool{f.KindKey: true})
	return &OpenedCard{DeckID: d.ID, DeckName: d.Name, Look: look, InHand: true, Peeked: true,
		Copy: PlayerCopy{ID: c.ID, DeckID: c.DeckID, Face: &f}}, nil
}

// peekedAt is whether the viewer has looked at, and may still look at, a
// face-down copy of one of these cards in their own hero's hand.
func (r *request) peekedAt(d Deck, want map[string]bool) (bool, error) {
	if !r.mayPeek(d) {
		return false, nil
	}
	held, err := r.heldCopies()
	if err != nil {
		return false, err
	}
	for _, c := range held {
		if c.DeckID == d.ID && c.Zone == ZoneHand && !c.FaceUp && c.PeekedAt != nil && want[c.CardID] {
			return true, nil
		}
	}
	return false, nil
}

// SetSameRoom says whether the campaign plays in one room. Directors only.
func (s *service) SetSameRoom(ctx context.Context, campaignID string, v Viewer, same bool) error {
	if !v.Director || s.screen == nil {
		return errNotFound("deck")
	}
	if err := s.screen.SetSameRoom(ctx, campaignID, same); err != nil {
		return apperrorInternal(err)
	}
	if s.notify != nil {
		s.notify.Changed(campaignID, Audience{Members: true})
	}
	return nil
}
