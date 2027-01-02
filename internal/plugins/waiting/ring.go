// ring.go sends what is due: the day before a game, at once when a sync
// emptied a sheet, and once to a player whose hero can't play yet.
package waiting

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"
)

const (
	tickEvery = 5 * time.Minute
	// settle is how long an emptied sheet must stay empty, so a sync that is
	// still writing never rings.
	settle = 2 * time.Minute
	// playerWait is how long a hero may be half made before its player is
	// told, so nobody is told while they are still making it.
	playerWait = time.Hour
	// morning is the hour, on the reader's own clock, the day-before ring
	// waits for.
	morning = 9
)

// Run implements Service. Campaigns a sync wrote in lately are looked at every
// tick, all of them once an hour.
func (s *service) Run(ctx context.Context) {
	if s.src.People == nil || s.src.Ringer == nil {
		return
	}
	t := time.NewTicker(tickEvery)
	defer t.Stop()
	var full time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			ids, err := []string(nil), error(nil)
			if now.Sub(full) >= time.Hour {
				full = now
				ids, err = s.src.People.Campaigns(ctx)
			} else {
				ids, err = s.src.People.SyncedSince(ctx, now.Add(-settle-2*tickEvery))
			}
			if err != nil {
				slog.Warn("waiting: campaigns not read", slog.Any("error", err))
				continue
			}
			for _, id := range ids {
				if ctx.Err() != nil {
					return
				}
				if err := s.Tick(ctx, id, now); err != nil {
					slog.Warn("waiting: ring failed", slog.String("campaign_id", id), slog.Any("error", err))
				}
			}
		}
	}
}

// Tick implements Service. Each person's message is worked out from their own
// list, for the people who are members now.
func (s *service) Tick(ctx context.Context, campaignID string, now time.Time) error {
	people, err := s.src.People.People(ctx, campaignID)
	if err != nil {
		return err
	}
	started, counted, err := s.repo.Started(ctx, campaignID, now)
	if err != nil {
		return err
	}
	needs := s.src.Heroes.Needs(ctx, campaignID)
	for _, p := range people {
		at := now.UTC()
		if p.Zone != nil {
			at = now.In(p.Zone)
		}
		if p.Director {
			err = s.tickDirector(ctx, campaignID, p, at, started)
		} else if needs != "" {
			err = s.tickPlayer(ctx, campaignID, p, at, needs != counted)
		}
		if err != nil {
			return err
		}
	}
	// Last, so a look that stopped halfway starts over and rings nobody.
	if needs == "" || needs == counted {
		return nil
	}
	return s.repo.Counted(ctx, campaignID, needs)
}

// tickPlayer tells a player about their own unready heroes. first: what is
// open now was there before anybody looked, and is never rung.
func (s *service) tickPlayer(ctx context.Context, campaignID string, p Person, now time.Time, first bool) error {
	lines, states, n, err := s.mine(ctx, campaignID, p.UserID, now)
	if err != nil {
		return err
	}
	var open []string
	for _, l := range lines {
		key := heroKey(l.HeroID)
		open = append(open, key)
		st := states[key]
		if st.FirstSeen == nil {
			if err := s.repo.Seen(ctx, campaignID, p.UserID, key, now, first); err != nil {
				return err
			}
			continue
		}
		if st.WasThere || st.ToldAt != nil || now.Sub(*st.FirstSeen) < playerWait || hidden(st, l.mark, n, now) {
			continue
		}
		if err := s.repo.Told(ctx, campaignID, p.UserID, key, now); err != nil {
			return err
		}
		if err := s.src.Ringer.Ring(ctx, heroRing(campaignID, p.UserID, RingHeroUnready, l)); err != nil {
			return err
		}
	}
	for key := range states {
		if keyKind(key) == "hero" && !slices.Contains(open, key) {
			if err := s.repo.Gone(ctx, campaignID, p.UserID, key); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *service) tickDirector(ctx context.Context, campaignID string, p Person, now time.Time, started time.Time) error {
	v := Viewer{UserID: p.UserID, Director: true, Owner: p.Owner}
	lines, err := s.Director(ctx, campaignID, v, now)
	if err != nil {
		return err
	}
	for _, l := range lines {
		if !l.lost || !l.at.After(started) || now.Sub(l.at) < settle {
			continue
		}
		if err := s.ringOnce(ctx, l.Key, now, Ring{CampaignID: campaignID, UserID: p.UserID, Type: RingSheetEmptied,
			Title: l.Title, Detail: l.Why, Mail: l.name + "’s sheet needs a look", Action: l.Actions[0].Label, URL: ListURL(campaignID)}); err != nil {
			return err
		}
	}
	n := s.night(ctx, campaignID, now)
	if len(lines) == 0 || !gameSoon(n, now) || now.Hour() < morning {
		return nil
	}
	count := Count(lines)
	day := "Game tomorrow"
	if days, _ := daysUntil(n, now); days == 0 {
		day = "Game today"
	}
	things := "1 thing"
	if count != 1 {
		things = fmt.Sprintf("%d things", count)
	}
	detail := lines[0].Title
	if more := len(lines) - 1; more > 0 {
		detail += fmt.Sprintf(", and %d more", more)
	}
	return s.ringOnce(ctx, clip("night:"+n.Key+":"+n.Date, 120), now, Ring{CampaignID: campaignID, UserID: p.UserID,
		Type: RingGameTomorrow, Title: day + ": " + things + " to fix first", Detail: detail,
		Action: "See what’s waiting", URL: ListURL(campaignID)})
}

func (s *service) ringOnce(ctx context.Context, key string, now time.Time, r Ring) error {
	first, err := s.repo.Rang(ctx, r.CampaignID, r.UserID, key, now)
	if err != nil || !first {
		return err
	}
	return s.src.Ringer.Ring(ctx, r)
}
