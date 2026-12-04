package decks

// bend_hand.go lists the fate cards a player could play on a roll, for the
// Table's line under a power roll. It reads the player's own hand through the
// same Hand read every other screen uses, so it names only face-up copies the
// viewer holds and never a card another person could not see.

import "context"

// FateCard is one face-up fate card in the viewer's own hand: where to send the
// play, whose hero holds it, what it is called and how it bends.
type FateCard struct {
	DeckID string `json:"deckId"`
	CopyID string `json:"copyId"`
	HeroID string `json:"heroId"`
	Name   string `json:"name"`
	How    string `json:"how"`
}

// FateHand lists the viewer's face-up fate cards that can be played on a roll
// now. A card that waits for a Director's yes is left out for a player, as a
// bend of it is refused; the Director may bend it.
func (s *service) FateHand(ctx context.Context, campaignID string, v Viewer) ([]FateCard, error) {
	h, err := s.Hand(ctx, campaignID, v)
	if err != nil {
		return nil, err
	}
	out := []FateCard{}
	for _, spot := range h.Mine {
		if spot.HeroID == "" || !spot.Acts {
			continue
		}
		for _, c := range spot.Hand {
			f := c.Copy.Face
			if !c.Copy.FaceUp || c.Copy.Waiting || f == nil || len(f.Effects) != 1 || f.Effects[0].Kind != EffectBend {
				continue
			}
			if c.Copy.AskFirst && !v.Director {
				continue
			}
			out = append(out, FateCard{DeckID: c.DeckID, CopyID: c.Copy.ID, HeroID: spot.HeroID, Name: f.Name, How: f.Effects[0].How})
		}
	}
	return out, nil
}
