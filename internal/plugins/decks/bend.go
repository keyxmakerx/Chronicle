package decks

// bend.go is a fate card played on a roll. A fate card is a card whose one
// effect is a bend: beside the dice, never instead of them, it turns a bane
// into an edge or rolls one die again. The rolls side decides the result and
// this plugin only moves the card: the browser names the roll, never the
// outcome. Decks imports no other plugin; the roll is reached through
// RollBender, declared here and implemented in internal/app over the rolls
// service.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// BendRequest is one card played on one roll, as the rolls side is asked.
type BendRequest struct {
	RollID string
	// CopyID is the deck copy being played, kept on the roll so a lost reply
	// can be told from a bend that never happened.
	CopyID string
	// HeroID is the hero whose hand the card left; the roll must be that
	// hero's.
	HeroID string
	// Card is the card's name, for the note the roll carries.
	Card string
	// How is BendEdge or BendReroll, from the card's own effect, never from
	// the request.
	How string
	// Die is the index of the die to roll again; read only for BendReroll.
	Die int
	By  Viewer
}

// BentDie is one die of a bent roll.
type BentDie struct {
	Sides int    `json:"sides"`
	Value int    `json:"value"`
	Crit  string `json:"crit,omitempty"`
}

// BentRoll is what a bend changed: the roll as it now stands and as it fell,
// and the public note the roll carries.
type BentRoll struct {
	RollID   string    `json:"rollId"`
	How      string    `json:"how"`
	Note     string    `json:"note"`
	Formula  string    `json:"formula"`
	Label    string    `json:"label"`
	Total    int       `json:"total"`
	Dice     []BentDie `json:"dice"`
	OldLabel string    `json:"oldLabel"`
	OldTotal int       `json:"oldTotal"`
	OldDice  []BentDie `json:"oldDice"`
}

// RollBender bends a roll in the roll log. It is owned here and implemented in
// internal/app over the rolls service, which decides the result, so decks
// never imports another plugin and a card never decides a number. A refusal
// with a status below 500 is shown to the player as its plain sentence.
type RollBender interface {
	Bend(ctx context.Context, campaignID string, req BendRequest) (*BentRoll, error)
	// BentBy is the bent roll when the copy named is the one that bent it, and
	// false otherwise: asked after a failure that may have come after the roll
	// was written.
	BentBy(ctx context.Context, campaignID, rollID, copyID string) (*BentRoll, bool, error)
}

// WithRollBender sets the roll log fate cards bend. Without it a fate card can
// be saved and held but not played.
func WithRollBender(b RollBender) Option { return func(s *service) { s.bender = b } }

// BendInput is the body of a play on a roll: which roll, and for a reroll
// which die. How the card bends is the card's own.
type BendInput struct {
	RollID string `json:"rollId"`
	// Die is the index of the roll's die to roll again; required for a reroll.
	Die *int `json:"die"`
}

// maxBendDie keeps a nonsense index from the browser out of the rolls call;
// the roll itself decides which dice it has.
const maxBendDie = 99

// playOnRollWords is what a plain play of a fate card says: its play is
// choosing a roll.
const playOnRollWords = "Play this card on a roll"

// Bend plays a fate card from a hero's hand on that hero's roll, and answers
// like a move with `bend` set to what changed. The copy is claimed out of the
// hand first, by the same conditional move every verb uses; the rolls side is
// then asked; and if it refuses, or fails, the copy is put back and its plain
// sentence is the reply. The story hears `card.played` only for a bend that
// landed.
func (s *service) Bend(ctx context.Context, campaignID, deckID, copyID string, v Viewer, in BendInput) (*ActionResult, error) {
	if s.bender == nil {
		return nil, conflict("Playing a card on a roll isn't available right now.")
	}
	r := s.newRequest(ctx, campaignID, v)
	d, err := r.deck(deckID)
	if err != nil {
		return nil, err
	}
	c, err := r.lookupCopy(d, copyID)
	if err != nil {
		return nil, err
	}
	card, found, err := s.repo.GetCard(ctx, campaignID, d.ID, c.CardID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if !found {
		return nil, errNotFound("card")
	}
	if c.Zone != ZoneHand {
		return nil, conflict("that card is not in a hand")
	}
	if c.HolderEntityID == "" {
		return nil, conflict("a card in the party's hand has no hero to play it for")
	}
	own, err := r.owns(c.HolderEntityID)
	if err != nil {
		return nil, err
	}
	if !v.Director && !own {
		return nil, errForbidden("you can only play a card from your own hero's hand")
	}
	// Checked before what the card is, so a face-down card answers as it does
	// to any play and says nothing of itself.
	if !c.FaceUp {
		return nil, conflict("turn the card over before playing it")
	}
	bend, ok := bendOf(card)
	if !ok {
		return nil, conflict("that card doesn't bend a roll")
	}
	if card.AskFirst && !v.Director {
		// A play that needs a Director's yes cannot be made on a roll that
		// then cannot wait for it.
		return nil, conflict("that card needs the Director's yes, so it can't be played on a roll")
	}
	if !validToken(in.RollID) {
		return nil, errInvalid("name the roll to play this card on")
	}
	die := 0
	if bend.How == BendReroll {
		if in.Die == nil || *in.Die < 0 || *in.Die > maxBendDie {
			return nil, errInvalid("pick which die to roll again")
		}
		die = *in.Die
	}

	hero := c.HolderEntityID
	here := Place{Zone: c.Zone, HolderEntityID: hero, FaceUp: c.FaceUp, Open: c.Open, Everyone: c.Everyone}
	dest := afterPlay(fateOf(d, card), hero)
	m := Move{CampaignID: campaignID, DeckID: d.ID, CopyID: c.ID, From: here, To: dest, Asked: AskedClear,
		Log: LogLine{Action: ActPlay, ActorUserID: v.UserID, HolderEntityID: hero}}
	if err := s.repo.Move(ctx, m); err != nil {
		if errors.Is(err, errLostClaim) {
			return nil, errMoved()
		}
		return nil, apperrorInternal(err)
	}

	// From here the card is out of the hand, so everything runs on a context of
	// its own: a player closing the tab cannot leave a card spent with no bend.
	actx, cancel := afterCommit(ctx, v, card.Name)
	defer cancel()
	bent, err := s.askToBend(actx, campaignID, BendRequest{RollID: in.RollID, CopyID: c.ID, HeroID: hero, Card: card.Name, How: bend.How, Die: die, By: v})
	checked := true
	if err != nil && !plainRefusal(err) {
		// A timeout, a crash or a 5xx can come after the roll was written. The
		// roll says which copy bent it, so a bend that landed is not undone and
		// the card is not handed back for a roll that did change. When the ask
		// failed on the budget, the check and what follows it get a budget of
		// their own: on the spent one they would fail for the same reason.
		fctx, fcancel := followUpContext(actx)
		defer fcancel()
		got, ok, asked := s.bentBy(fctx, campaignID, in.RollID, c.ID)
		checked = asked
		if ok {
			if got.How == "" {
				got.How = bend.How
			}
			slog.Warn("decks: a roll was bent but the reply was lost; the card stays spent", slog.String("campaign_id", campaignID), slog.String("copy_id", c.ID), slog.Any("error", err))
			// The rest of the play (story, announce) also needs a live budget.
			actx = fctx
			bent, err = got, nil
		}
	}
	if err != nil {
		rctx, rcancel := followUpContext(actx)
		defer rcancel()
		restored := s.bendUndone(rctx, r, d, card, c, here, dest)
		if !restored {
			slog.Error("decks: a fate card was spent on a roll that was not bent and could not be put back",
				slog.String("campaign_id", campaignID), slog.String("deck_id", d.ID), slog.String("copy_id", c.ID), slog.Any("error", err))
			if !checked {
				// Not knowing whether the roll was bent is not "it was not".
				return nil, apperror.NewInternalMessage("Chronicle could not tell whether the roll was bent, and the card could not be put back in the hand. Tell your Director to check the roll.", err)
			}
			return nil, apperror.NewInternalMessage("The roll was not bent, but the card could not be put back in the hand. Tell your Director.", err)
		}
		if plainRefusal(err) {
			return nil, err
		}
		slog.Warn("decks: a roll was not bent", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return nil, apperror.NewInternalMessage("The roll could not be bent. The card is back in your hand; try again.", err)
	}
	s.announce(actx, campaignID, moveNote{Deck: d, Move: m, Action: ActPlay, Card: card.Name})
	s.poked(campaignID)
	s.tell(actx, campaignID, true, d, card, hero, v)
	named := c.ID
	if dest.Zone == ZonePile {
		named = ""
	}
	res, err := r.result(d, named)
	if err != nil {
		return nil, err
	}
	res.Bend = bent
	return res, nil
}

// plainRefusal is a plain answer below 500: the rolls side said no before it wrote
// anything.
func plainRefusal(err error) bool {
	var ae *apperror.AppError
	return errors.As(err, &ae) && ae.Code < 500 && ae.Message != ""
}

// followUpBudget is what the check of a lost reply, and the restore after it,
// are given once the ask's own budget has run out.
const followUpBudget = 5 * time.Second

// followUpContext keeps ctx's values and drops its deadline for one of its own.
func followUpContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), followUpBudget)
}

// bentBy asks the rolls side whether this copy bent the roll; a failure to ask
// or a bender that panics is "no", so the card goes back as it would. asked is
// false when the answer is that failure rather than the roll's own word.
func (s *service) bentBy(ctx context.Context, campaignID, rollID, copyID string) (out *BentRoll, ok, asked bool) {
	defer func() {
		if p := recover(); p != nil {
			slog.Error("decks: reading a bent roll panicked", slog.Any("panic", p), slog.String("campaign_id", campaignID))
			out, ok, asked = nil, false, false
		}
	}()
	got, ok, err := s.bender.BentBy(ctx, campaignID, rollID, copyID)
	if err != nil {
		return nil, false, false
	}
	if !ok || got == nil {
		return nil, false, true
	}
	return got, true, true
}

// askToBend calls the rolls side and turns a panic, a nil answer and a failure
// into an error, so a broken bender can never strand a card.
func (s *service) askToBend(ctx context.Context, campaignID string, req BendRequest) (out *BentRoll, err error) {
	defer func() {
		if p := recover(); p != nil {
			slog.Error("decks: bending a roll panicked", slog.Any("panic", p), slog.String("campaign_id", campaignID))
			out, err = nil, fmt.Errorf("bender panicked: %v", p)
		}
	}()
	out, err = s.bender.Bend(ctx, campaignID, req)
	if err == nil && out == nil {
		return nil, errors.New("bender answered nothing")
	}
	return out, err
}

// bendUndone puts a card whose bend failed back in the hero's hand, face up,
// and says whether it did. A card that went to the pile has a new id there, so
// a copy of the same card is dealt back instead; any other place is moved from
// by the conditional move, which fails harmlessly if the card has moved on.
func (s *service) bendUndone(ctx context.Context, r *request, d Deck, card Card, c Copy, from, was Place) bool {
	campaignID, v := r.cid, r.v
	hero := c.HolderEntityID
	back := Place{Zone: ZoneHand, HolderEntityID: hero, FaceUp: true, Open: c.Open, Everyone: c.Everyone}
	log := LogLine{Action: ActUndo, ActorUserID: v.UserID, HolderEntityID: hero}
	if was.Zone == ZonePile {
		plan := DrawPlan{CampaignID: campaignID, DeckID: d.ID, Count: 1, To: Place{Zone: ZoneHand, HolderEntityID: hero, FaceUp: true, Open: c.Open},
			DealtBy: v.UserID, CardID: card.ID, Pick: s.pick, Log: log}
		got, err := s.repo.Draw(ctx, plan)
		if err != nil || len(got) == 0 {
			slog.Warn("decks: a card for a roll that was not bent was not dealt back", slog.String("campaign_id", campaignID), slog.Any("error", err))
			return false
		}
		s.announce(ctx, campaignID, moveNote{Deck: d, Action: ActUndo, Card: card.Name,
			Move: Move{CampaignID: campaignID, DeckID: d.ID, CopyID: got[0].ID, From: Place{Zone: ZonePile}, To: back, Log: log}})
		s.poked(campaignID)
		return true
	}
	m := Move{CampaignID: campaignID, DeckID: d.ID, CopyID: c.ID, From: was, To: back, Asked: AskedClear, Log: log}
	if err := s.repo.Move(ctx, m); err != nil {
		slog.Warn("decks: a card for a roll that was not bent was not put back", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return false
	}
	s.announce(ctx, campaignID, moveNote{Deck: d, Move: m, Action: ActUndo, Card: card.Name})
	s.poked(campaignID)
	return true
}
