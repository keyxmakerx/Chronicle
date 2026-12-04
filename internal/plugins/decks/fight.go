package decks

// fight.go deals fate cards when a fight starts. A deck whose fightDeal is set
// tops up each hero in the fight so their hand holds that many copies of it.
// Every card is drawn straight to the hero's hand, one at a time, so the
// guards that hold for a Director's deal hold here too: only cards that fit now,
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
	// The lock is per process: a second instance of the app would not share it,
	// which is fine while Chronicle runs as one.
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
		// A hero the page can no longer be dealt to is skipped; the rest are
		// still dealt.
		to, err := s.target(ctx, campaignID, d, "hand", hero)
		if err != nil {
			slog.Warn("decks: a hero could not be dealt to for a fight", slog.String("campaign_id", campaignID), slog.String("deck_id", d.ID), slog.String("hero_id", hero), slog.Any("error", err))
			continue
		}
		for i := held[hero]; i < d.Settings.FightDeal; i++ {
			// Straight into the hand, among the cards that fit now and by the
			// deck's own empty-pile rule, so a full shown spot never blocks the
			// deal and no card is left lying there.
			cards, err := s.repo.ListCards(ctx, campaignID, d.ID)
			if err != nil {
				slog.Warn("decks: a deck's cards could not be read to deal for a fight", slog.String("campaign_id", campaignID), slog.String("deck_id", d.ID), slog.Any("error", err))
				return dealt
			}
			plan := DrawPlan{CampaignID: campaignID, DeckID: d.ID, Count: 1, To: to, DealtBy: v.UserID, Pick: s.pick,
				Reshuffle: d.Settings.Empty == "reshuffle",
				Log:       LogLine{Action: ActDeal, ActorUserID: v.UserID, HolderEntityID: hero}}
			if allowed := s.fittingCards(ctx, campaignID, d, cards); allowed != nil {
				plan.Restrict, plan.Allowed = true, allowed
			}
			got, err := s.repo.Draw(ctx, plan)
			if err != nil || len(got) == 0 {
				slog.Warn("decks: a deck stopped dealing for a fight short of what it was set to deal",
					slog.String("campaign_id", campaignID), slog.String("deck_id", d.ID), slog.String("hero_id", hero),
					slog.Int("held", i), slog.Int("wanted", d.Settings.FightDeal), slog.Any("error", err))
				return dealt
			}
			s.announce(ctx, campaignID, moveNote{Deck: d, Action: ActDeal,
				Move: Move{CampaignID: campaignID, DeckID: d.ID, CopyID: got[0].ID, From: Place{Zone: ZonePile}, To: to, Log: plan.Log}})
			s.toldDrawn(ctx, campaignID, d, cards, got, hero, v)
			dealt++
		}
	}
	s.poked(campaignID)
	return dealt
}
