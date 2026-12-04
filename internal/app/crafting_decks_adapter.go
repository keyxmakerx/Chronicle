package app

// crafting_decks_adapter.go lets a recipe's project roll draw from a card
// deck. Crafting declares the narrow DeckDrawer port; this adapter answers it
// through the decks service, so crafting never imports the decks plugin and
// the draw obeys the deck's own rules (its empty-pile setting, the cards that
// fit now, the shown spot's limit) exactly as a Director's draw does.

import (
	"context"
	"log/slog"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/crafting"
	"github.com/keyxmakerx/chronicle/internal/plugins/decks"
)

type craftingDeckAdapter struct {
	svc     decks.Service
	enabled func(ctx context.Context, campaignID string) bool
}

// director is the viewer every draw is made as: the roller is not choosing
// the card, so the draw is the Director's whoever pressed Roll. Only a
// Director's route reaches Decks, and a player's roll reaches Draw.
func (a *craftingDeckAdapter) director(userID string) decks.Viewer {
	return decks.Viewer{UserID: userID, VisibilityRole: permissions.RoleOwner, Director: true}
}

func (a *craftingDeckAdapter) on(ctx context.Context, campaignID string) bool {
	return a.svc != nil && (a.enabled == nil || a.enabled(ctx, campaignID))
}

func (a *craftingDeckAdapter) Decks(ctx context.Context, campaignID string) ([]crafting.Named, error) {
	if !a.on(ctx, campaignID) {
		return []crafting.Named{}, nil
	}
	list, err := a.svc.List(ctx, campaignID, a.director(""))
	if err != nil {
		return nil, err
	}
	all, ok := list.(decks.DirectorList)
	if !ok {
		return []crafting.Named{}, nil
	}
	out := make([]crafting.Named, 0, len(all.Decks))
	for _, d := range all.Decks {
		out = append(out, crafting.Named{ID: d.ID, Name: d.Name})
	}
	return out, nil
}

func (a *craftingDeckAdapter) Draw(ctx context.Context, campaignID string, v crafting.Viewer, deckID string) (*crafting.DrawnCard, error) {
	if !a.on(ctx, campaignID) {
		return nil, apperror.NewConflict("this recipe draws from a deck, but Card decks are switched off for this campaign; the roll waits")
	}
	dv := a.director(v.UserID)
	got, err := a.svc.Draw(ctx, campaignID, deckID, dv, decks.DrawInput{Count: 1})
	if err != nil {
		if apperror.SafeCode(err) == 404 {
			return nil, apperror.NewConflict("the deck this recipe draws from is gone; the Director needs to pick another")
		}
		return nil, err
	}
	deck, ok := got.Deck.(decks.DirectorDeck)
	if !ok || len(got.CopyIDs) == 0 {
		return nil, apperror.NewConflict("the deck gave no card; try the roll again")
	}
	var cardID string
	for _, c := range deck.Copies {
		if c.ID == got.CopyIDs[0] {
			cardID = c.CardID
		}
	}
	for _, c := range deck.Cards {
		if c.ID != cardID {
			continue
		}
		out := &crafting.DrawnCard{Name: c.Name, Corner: c.Corner, Deck: deck.Name, DeckID: deckID, CopyID: got.CopyIDs[0]}
		for _, k := range deck.Look.Kinds {
			if k.Key == c.KindKey && c.KindKey != "" {
				out.Kind = k.Name
			}
		}
		// Without its face the roll still counts; the block shows the name.
		if face, err := decks.ProjectDrawHTML(ctx, deck.Look, c); err == nil {
			out.Face = face
		} else {
			slog.Warn("crafting: a drawn card's face did not render", slog.String("deck_id", deckID), slog.Any("error", err))
		}
		return out, nil
	}
	return nil, apperror.NewConflict("the drawn card could not be read; try the roll again")
}

// Settle applies the deck's fate to a copy whose roll was stored, so it
// leaves the shown spot, or puts it back in the pile when the roll was not.
// The roll's outcome is already decided either way, so a failure only leaves
// the copy shown for the Director to move; it is logged, not returned.
func (a *craftingDeckAdapter) Settle(ctx context.Context, campaignID string, v crafting.Viewer, c *crafting.DrawnCard, kept bool) {
	if c == nil || c.CopyID == "" || !a.on(ctx, campaignID) {
		return
	}
	verb := "put-back"
	if kept {
		verb = "spend"
	}
	if _, err := a.svc.Act(ctx, campaignID, c.DeckID, c.CopyID, verb, a.director(v.UserID), decks.ActInput{}); err != nil {
		slog.Warn("crafting: a drawn card could not be settled",
			slog.String("campaign_id", campaignID), slog.String("deck_id", c.DeckID), slog.String("verb", verb), slog.Any("error", err))
	}
}
