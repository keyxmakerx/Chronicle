package decks

// fight.go deals fate cards when a fight starts. A deck whose fightDeal is set
// tops up each hero in the fight so their hand holds that many copies of it.
// Every card goes by the Director's own draw and deal, one at a time, so the
// guards that hold for a draw by hand hold here too: only cards that fit now,
// the deck's empty rule, how a card arrives, the bell to the player and
// card.drawn once per card.

import (
	"context"
	"log/slog"
	"slices"
	"sync"
)

// DealForFight tops up each named hero's hand from every deck that sets a
// fightDeal, as the Director who started the fight. A hero deck with a holder
// page deals only to its holder, and only when that hero is in the fight;
// every other deck deals to each hero in the fight. A deck that runs out, or
// that has nothing that fits, stops quietly: a fight must start whatever the
// decks hold. It returns how many cards it dealt.
func (s *service) DealForFight(ctx context.Context, campaignID string, heroIDs []string, v Viewer) (int, error) {
	if err := requireDirector(v); err != nil {
		return 0, err
	}
	var heroes []string
	for _, id := range heroIDs {
		if validToken(id) && !slices.Contains(heroes, id) {
			heroes = append(heroes, id)
		}
	}
	if len(heroes) == 0 {
		return 0, nil
	}
	// One fight deal at a time per campaign: each counts the hands as they
	// are, so two at once would both see an empty hand and deal twice.
	mu, _ := s.fightMu.LoadOrStore(campaignID, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()

	all, err := s.repo.ListDecks(ctx, campaignID)
	if err != nil {
		return 0, apperrorInternal(err)
	}
	dealt := 0
	for _, d := range all {
		if d.Settings.FightDeal <= 0 {
			continue
		}
		who := heroes
		if d.Kind == KindHero && d.HolderEntityID != "" {
			who = nil
			if slices.Contains(heroes, d.HolderEntityID) {
				who = []string{d.HolderEntityID}
			}
		}
		if len(who) == 0 {
			continue
		}
		dealt += s.dealDeckForFight(ctx, campaignID, d, who, v)
	}
	return dealt, nil
}

// dealDeckForFight tops each hero up from one deck. Failing to read the hands
// or to draw ends this deck only, with a log line, never the fight.
func (s *service) dealDeckForFight(ctx context.Context, campaignID string, d Deck, who []string, v Viewer) int {
	copies, err := s.repo.ListCopies(ctx, campaignID, d.ID)
	if err != nil {
		slog.Warn("decks: a deck could not be read to deal for a fight", slog.String("campaign_id", campaignID), slog.String("deck_id", d.ID), slog.Any("error", err))
		return 0
	}
	held := map[string]int{}
	for _, c := range copies {
		if c.Zone == ZoneHand && c.HolderEntityID != "" {
			held[c.HolderEntityID]++
		}
	}
	dealt := 0
	for _, hero := range who {
		for i := held[hero]; i < d.Settings.FightDeal; i++ {
			// The Director's own draw: among the cards that fit now, with the
			// deck's own empty-pile rule. Whatever stops it stops the deck.
			drawn, err := s.Draw(ctx, campaignID, d.ID, v, DrawInput{Count: 1})
			if err != nil || len(drawn.CopyIDs) == 0 {
				slog.Info("decks: a deck stopped dealing for a fight", slog.String("campaign_id", campaignID), slog.String("deck_id", d.ID), slog.Any("error", err))
				return dealt
			}
			if _, err := s.act(ctx, campaignID, d.ID, drawn.CopyIDs[0], verbDeal, v, ActInput{To: "hand", HeroID: hero}, nil); err != nil {
				// This hero cannot hold it (a page that is gone); the card goes
				// back to the pile and the next hero is dealt.
				slog.Info("decks: a card could not be dealt to a hero for a fight", slog.String("campaign_id", campaignID), slog.String("deck_id", d.ID), slog.String("hero_id", hero), slog.Any("error", err))
				if _, perr := s.act(ctx, campaignID, d.ID, drawn.CopyIDs[0], verbPutBack, v, ActInput{}, nil); perr != nil {
					slog.Warn("decks: a card drawn for a fight could not be put back", slog.String("campaign_id", campaignID), slog.String("deck_id", d.ID), slog.Any("error", perr))
				}
				break
			}
			dealt++
		}
	}
	return dealt
}
