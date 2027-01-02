package decks

// draw_asks.go is a Director asking one player to draw one card. The ask
// opens the deck to that player for one card, into one hero's hand, without
// changing the deck's rules or spending a draw; the player's own draw answers
// it. The card comes from the same pick as any player's draw, so the
// Director's "comes up next" card is the one they pull, and nothing on the
// player's side says it was chosen.

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
)

// AskDrawInput names the hero whose player is asked. Empty means the hero a
// hero deck belongs to.
type AskDrawInput struct {
	HeroID string `json:"heroId"`
	// CardID, when set, becomes the deck's "comes up next" card as the ask is
	// made, so the player pulls it without knowing it was chosen.
	CardID string `json:"cardId"`
	// Offer, when OfferSize, lays that many cards in front of the player to
	// pick one of, instead of a blind draw. 0 is the blind draw.
	Offer int `json:"offer"`
}

// OfferSize is how many cards a "pick one" ask lays out. A pile with only two
// different cards to offer lays out two.
const OfferSize = 3

// AskedDraw is an open ask as the asked player's screen needs it to pop up
// the draw: the deck and the hero the card goes to, never anything of a card.
type AskedDraw struct {
	DeckID   string
	DeckName string
	HeroID   string
	// Offer is how many cards they pick from; 0 is a blind draw.
	Offer int
	// Key changes each time the Director asks again, so a screen that already
	// popped up an ask pops up a new one.
	Key string
}

// askBell words the bell for an ask in the campaign's word for its game
// master. It rides on the same choice as a moment's invitation (BellInvited),
// since both ask the player to draw.
func askBell(gm, deckName string) string { return "Your " + gm + " asks you to draw from " + deckName }

// askedTitle and askedSub head the draw overlay for an ask.
func askedTitle(gm string) string { return "Your " + gm + " asks you to draw" }

// pickTitle and pickSub head the overlay when the player picks from cards.
func pickTitle(gm string) string { return "Your " + gm + " lets you pick a card" }

func pickSub(deckName, heroName string) string {
	if heroName == "" {
		return deckName + " · keep one"
	}
	return deckName + " · keep one, for " + heroName
}

func askedSub(deckName, heroName string) string {
	if heroName == "" {
		return deckName + " · one card"
	}
	return deckName + " · one card, for " + heroName
}

func (s *service) AskToDraw(ctx context.Context, campaignID, deckID string, v Viewer, in AskDrawInput) (DeckView, error) {
	r := s.newRequest(ctx, campaignID, v)
	d, err := r.directorDeck(deckID)
	if err != nil {
		return nil, err
	}
	heroID := in.HeroID
	if heroID == "" && d.Kind == KindHero {
		heroID = d.HolderEntityID
	}
	if heroID == "" {
		return nil, errInvalid("choose the hero whose player draws")
	}
	// A hero's deck is drawn only into that hero's hand.
	if d.Kind == KindHero && heroID != d.HolderEntityID {
		return nil, errInvalid("a hero's deck is drawn by that hero's player")
	}
	if !validToken(heroID) {
		return nil, errInvalid("that hero is not in this campaign")
	}
	people, err := s.members(ctx, campaignID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	owner, err := s.ownerOf(ctx, campaignID, heroID, people)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if owner == "" || !people.player(owner) {
		return nil, errConflictMsg("Nobody plays that hero yet, so there is no one to ask.")
	}
	if in.Offer != 0 && in.Offer != OfferSize {
		return nil, errInvalid(fmt.Sprintf("offer must be 0 or %d", OfferSize))
	}
	if in.Offer != 0 && in.CardID != "" {
		return nil, errInvalid("choose one card for them, or let them pick, not both")
	}
	var offer []string
	if in.Offer != 0 {
		m := people.byID[owner]
		if offer, err = s.offerFor(ctx, campaignID, d, Viewer{UserID: owner, MemberRole: m.Role, VisibilityRole: m.Role}); err != nil {
			return nil, err
		}
	}
	if in.CardID != "" {
		// The choice rides on the ask, not on the deck's "comes up next", so
		// another draw cannot take it and two players can each be given one.
		if err := s.canChoose(ctx, campaignID, d.ID, in.CardID); err != nil {
			return nil, err
		}
	}
	a := DrawAsk{ID: uuid.NewString(), CampaignID: campaignID, DeckID: d.ID, UserID: owner, HeroID: heroID, AskedBy: v.UserID, Offer: offer, CardID: in.CardID}
	if err := s.repo.PutAsk(ctx, a); err != nil {
		return nil, apperrorInternal(err)
	}
	if s.bell != nil {
		if err := s.bell.Ring(ctx, campaignID, BellEntry{Users: []string{owner}, Kind: BellInvited,
			Message: askBell(layouts.GMTerm(ctx), d.Name), Link: handLink(campaignID)}); err != nil {
			slog.Warn("decks: bell notice not written", slog.Any("error", err))
		}
	}
	s.askChanged(campaignID, owner)
	return r.directorFull(d)
}

// canChoose refuses a card that is not this deck's or has no copy left to draw.
func (s *service) canChoose(ctx context.Context, campaignID, deckID, cardID string) error {
	if !validToken(cardID) {
		return errInvalid("that card is not in this deck")
	}
	if _, found, err := s.repo.GetCard(ctx, campaignID, deckID, cardID); err != nil {
		return apperrorInternal(err)
	} else if !found {
		return errInvalid("that card is not in this deck")
	}
	copies, err := s.repo.ListCopies(ctx, campaignID, deckID)
	if err != nil {
		return apperrorInternal(err)
	}
	for _, c := range copies {
		if c.CardID == cardID && c.Zone == ZonePile {
			return nil
		}
	}
	return errConflictMsg("No copy of that card is left in the pile.")
}

func (s *service) TakeBackAsk(ctx context.Context, campaignID, deckID string, v Viewer, userID string) (DeckView, error) {
	r := s.newRequest(ctx, campaignID, v)
	d, err := r.directorDeck(deckID)
	if err != nil {
		return nil, err
	}
	if !validToken(userID) {
		return nil, errNotFound("ask")
	}
	gone, err := s.repo.DeleteAsk(ctx, campaignID, d.ID, userID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if !gone {
		return nil, errConflictMsg("That player has already drawn, or the ask was taken back.")
	}
	s.askChanged(campaignID, userID)
	return r.directorFull(d)
}

// endAsks withdraws every open ask on a deck that was just gathered, so a
// deck taken back whole has nothing still waiting on it. The cards are already
// home, so a failure here is logged and the ask can be taken back by hand.
func (s *service) endAsks(ctx context.Context, campaignID, deckID string) {
	asks, err := s.repo.ListAsks(ctx, campaignID, deckID)
	if err != nil {
		slog.Warn("decks: asks of a gathered deck not read", slog.Any("error", err))
		return
	}
	for _, a := range asks {
		if gone, err := s.repo.DeleteAsk(ctx, campaignID, deckID, a.UserID); err != nil {
			slog.Warn("decks: ask of a gathered deck not withdrawn", slog.Any("error", err))
		} else if gone {
			s.askChanged(campaignID, a.UserID)
		}
	}
}

// askChanged tells the asked player's screens to look again; Directors are
// always told.
func (s *service) askChanged(campaignID, userID string) {
	if s.notify == nil {
		return
	}
	s.notify.Changed(campaignID, Audience{Users: []string{userID}})
}

// myAsk is the viewer's open ask on a deck. The viewer's asks are read once
// per request, so listing many decks costs one query.
func (r *request) myAsk(deckID string) (DrawAsk, bool) {
	if !r.mineF {
		r.mineF = true
		r.mine = map[string]DrawAsk{}
		asks, err := r.s.repo.AsksForUser(r.ctx, r.cid, r.v.UserID)
		if err != nil {
			slog.Warn("decks: asks to draw not read", slog.Any("error", err))
		}
		for _, a := range asks {
			r.mine[a.DeckID] = a
		}
	}
	a, ok := r.mine[deckID]
	return a, ok
}

// openAsk is the viewer's open ask on the deck, when it is for this hero and
// the viewer still plays that hero.
func (r *request) openAsk(d Deck, heroID string) (DrawAsk, bool) {
	if r.v.Director || r.v.UserID == "" || heroID == "" {
		return DrawAsk{}, false
	}
	a, ok := r.myAsk(d.ID)
	if !ok || a.HeroID != heroID {
		return DrawAsk{}, false
	}
	own, err := r.owns(heroID)
	if err != nil || !own {
		return DrawAsk{}, false
	}
	return a, true
}

// askedHero is the hero the viewer is asked to draw for on this deck, "" for
// none.
func (r *request) askedHero(d Deck) string {
	if r.v.Director || r.v.UserID == "" {
		return ""
	}
	a, ok := r.myAsk(d.ID)
	if !ok {
		return ""
	}
	if own, err := r.owns(a.HeroID); err != nil || !own {
		return ""
	}
	return a.HeroID
}

// AskedDraws lists the viewer's open asks whose hero they still play, oldest
// first. A Director is asked nothing.
func (s *service) AskedDraws(ctx context.Context, campaignID string, v Viewer) ([]AskedDraw, error) {
	r := s.newRequest(ctx, campaignID, v)
	if !r.member() {
		return nil, errNotFound("hand")
	}
	out := []AskedDraw{}
	if v.Director || v.UserID == "" {
		return out, nil
	}
	asks, err := s.repo.AsksForUser(ctx, campaignID, v.UserID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	for _, a := range asks {
		own, err := r.owns(a.HeroID)
		if err != nil {
			return nil, err
		}
		if !own {
			continue
		}
		d, ok, err := s.repo.GetDeck(ctx, campaignID, a.DeckID)
		if err != nil {
			return nil, apperrorInternal(err)
		}
		if !ok {
			continue
		}
		out = append(out, AskedDraw{DeckID: d.ID, DeckName: d.Name, HeroID: a.HeroID, Offer: len(a.Offer), Key: a.ID})
	}
	return out, nil
}

// directorAsks lists a deck's open asks for the Director's deck.
func (s *service) directorAsks(ctx context.Context, campaignID, deckID string) ([]DirectorAsk, error) {
	asks, err := s.repo.ListAsks(ctx, campaignID, deckID)
	if err != nil {
		return nil, err
	}
	out := make([]DirectorAsk, 0, len(asks))
	for _, a := range asks {
		out = append(out, DirectorAsk{UserID: a.UserID, HeroID: a.HeroID, Offer: len(a.Offer), CardID: a.CardID, At: a.CreatedAt})
	}
	return out, nil
}
