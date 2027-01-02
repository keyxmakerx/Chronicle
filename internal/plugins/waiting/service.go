package waiting

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// Service works out the two lists and the few things a line's buttons do.
type Service interface {
	// Director is the list for the people running the campaign, and no one
	// else. now carries the reader's own time zone.
	Director(ctx context.Context, campaignID string, v Viewer, now time.Time) ([]Line, error)
	// Mine is a player's list: their own unfinished heroes and nothing more.
	Mine(ctx context.Context, campaignID, userID string, now time.Time) ([]HeroLine, error)
	// Strip is the first hero of userID's own, in any campaign, that they were
	// told about and that still isn't ready; nil when there is none.
	Strip(ctx context.Context, userID string, now time.Time) (*Strip, error)
	// Hide puts a line away for this person until it changes or the day
	// before the game.
	Hide(ctx context.Context, campaignID string, v Viewer, key string, now time.Time) error
	// Remind tells a hero's player what it lacks, once a day at most.
	Remind(ctx context.Context, campaignID string, v Viewer, key string, now time.Time) error
	// Tick sends what is due in one campaign.
	Tick(ctx context.Context, campaignID string, now time.Time) error
	// Run ticks until ctx ends.
	Run(ctx context.Context)
}

type service struct {
	repo Repository
	src  Sources
}

// NewService returns a Service reading from src.
func NewService(repo Repository, src Sources) Service { return &service{repo: repo, src: src} }

func warn(section, campaignID string, err error) {
	slog.Warn("waiting: lines unavailable", slog.String("section", section), slog.String("campaign_id", campaignID), slog.Any("error", err))
}

func (s *service) night(ctx context.Context, campaignID string, now time.Time) *Night {
	if s.src.Nights == nil {
		return nil
	}
	n, err := s.src.Nights.Next(ctx, campaignID, now)
	if err != nil {
		warn("nights", campaignID, err)
		return nil
	}
	return n
}

// Director implements Service.
func (s *service) Director(ctx context.Context, campaignID string, v Viewer, now time.Time) ([]Line, error) {
	all, states, n, err := s.director(ctx, campaignID, v, now)
	if err != nil {
		return nil, err
	}
	out := make([]Line, 0, len(all))
	emptied := map[string]bool{}
	for _, l := range all {
		// A sheet a sync emptied is one job: put it back, then see what is
		// still missing.
		if hidden(states[v.UserID][l.Key], l.mark, n, now) || emptied[l.url] && !l.lost {
			continue
		}
		if l.lost {
			emptied[l.url] = true
		}
		out = append(out, l)
	}
	return out, nil
}

// director is every line, the put-off ones included.
func (s *service) director(ctx context.Context, campaignID string, v Viewer, now time.Time) ([]Line, map[string]map[string]State, *Night, error) {
	if !v.Director {
		return nil, nil, nil, apperror.NewForbidden("this list is for the people running this campaign")
	}
	states, err := s.repo.States(ctx, campaignID)
	if err != nil {
		return nil, nil, nil, err
	}
	n := s.night(ctx, campaignID, now)
	var out []Line
	if s.src.Emptied != nil {
		list, err := s.src.Emptied.Emptied(ctx, campaignID, now.AddDate(0, 0, -emptiedDays))
		if err != nil {
			warn("emptied", campaignID, err)
		}
		for _, e := range list {
			if len(e.Lost) > 0 {
				out = append(out, emptiedLine(campaignID, e, now))
			}
		}
	}
	if s.src.Heroes != nil {
		list, err := s.src.Heroes.Unready(ctx, campaignID, v)
		if err != nil {
			warn("heroes", campaignID, err)
		}
		for _, h := range list {
			st := states[h.PlayerID][heroKey(h.ID)]
			if len(h.Missing) > 0 && reachesDirector(h, n, now, st, v.UserID) {
				out = append(out, heroLine(campaignID, h, n, now, st.ToldAt, v.UserID))
			}
		}
	}
	if s.src.Creatures != nil {
		list, err := s.src.Creatures.Unready(ctx, campaignID, v)
		if err != nil {
			warn("creatures", campaignID, err)
		}
		for _, c := range list {
			if len(c.Missing) > 0 {
				out = append(out, creatureLine(campaignID, c))
			}
		}
	}
	if s.src.Requests != nil && v.Owner {
		list, err := s.src.Requests.Requests(ctx, campaignID, v.UserID)
		if err != nil {
			warn("requests", campaignID, err)
		}
		for _, r := range list {
			out = append(out, requestLine(r))
		}
	}
	for _, src := range s.src.More {
		list, err := src.Waiting(ctx, campaignID, v)
		if err != nil {
			warn("more", campaignID, err)
		}
		for _, r := range list {
			out = append(out, requestLine(r))
		}
	}
	return out, states, n, nil
}

// Mine implements Service.
func (s *service) Mine(ctx context.Context, campaignID, userID string, now time.Time) ([]HeroLine, error) {
	all, states, n, err := s.mine(ctx, campaignID, userID, now)
	if err != nil {
		return nil, err
	}
	out := make([]HeroLine, 0, len(all))
	for _, l := range all {
		if !hidden(states[heroKey(l.HeroID)], l.mark, n, now) {
			out = append(out, l)
		}
	}
	return out, nil
}

func (s *service) mine(ctx context.Context, campaignID, userID string, now time.Time) ([]HeroLine, map[string]State, *Night, error) {
	if userID == "" || s.src.Heroes == nil {
		return nil, nil, nil, nil
	}
	heroes, err := s.src.Heroes.Mine(ctx, campaignID, userID)
	if err != nil {
		return nil, nil, nil, err
	}
	states, err := s.repo.States(ctx, campaignID)
	if err != nil {
		return nil, nil, nil, err
	}
	n := s.night(ctx, campaignID, now)
	var out []HeroLine
	for _, h := range heroes {
		// The source already asked for this player's heroes; a slip there
		// must still not show someone else's.
		if h.PlayerID != userID || len(h.Missing) == 0 {
			continue
		}
		out = append(out, heroLineFor(campaignID, h, n, now))
	}
	return out, states[userID], n, nil
}

var errGone = apperror.NewNotFound("that is no longer waiting")

// Strip is a hero line and where it belongs.
type Strip struct {
	HeroLine
	CampaignID string
}

func (s *service) Strip(ctx context.Context, userID string, now time.Time) (*Strip, error) {
	ids, err := s.repo.ToldIn(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		lines, states, n, err := s.mine(ctx, id, userID, now)
		if err != nil {
			return nil, err
		}
		for _, l := range lines {
			if st := states[heroKey(l.HeroID)]; st.ToldAt != nil && !hidden(st, l.mark, n, now) {
				return &Strip{HeroLine: l, CampaignID: id}, nil
			}
		}
	}
	return nil, nil
}

// Hide implements Service.
func (s *service) Hide(ctx context.Context, campaignID string, v Viewer, key string, now time.Time) error {
	if !v.Director {
		lines, _, _, err := s.mine(ctx, campaignID, v.UserID, now)
		if err != nil {
			return err
		}
		for _, l := range lines {
			if heroKey(l.HeroID) == key {
				return s.repo.Hide(ctx, campaignID, v.UserID, key, l.mark, now)
			}
		}
		return errGone
	}
	l, err := s.find(ctx, campaignID, v, key, now)
	if err != nil {
		return err
	}
	return s.repo.Hide(ctx, campaignID, v.UserID, key, l.mark, now)
}

func (s *service) find(ctx context.Context, campaignID string, v Viewer, key string, now time.Time) (*Line, error) {
	lines, _, _, err := s.director(ctx, campaignID, v, now)
	if err != nil {
		return nil, err
	}
	for i := range lines {
		if lines[i].Key == key {
			return &lines[i], nil
		}
	}
	return nil, errGone
}

// Remind implements Service. What the player reads is built from their own
// list, never from the Director's line.
func (s *service) Remind(ctx context.Context, campaignID string, v Viewer, key string, now time.Time) error {
	l, err := s.find(ctx, campaignID, v, key, now)
	if err != nil {
		return err
	}
	if l.player == "" || s.src.Ringer == nil {
		return apperror.NewBadRequest("there is no player to ask about this")
	}
	lines, _, _, err := s.mine(ctx, campaignID, l.player, now)
	if err != nil {
		return err
	}
	for _, m := range lines {
		if heroKey(m.HeroID) != key {
			continue
		}
		first, err := s.repo.Rang(ctx, campaignID, l.player, "asked:"+key+":"+now.UTC().Format("2006-01-02"), now)
		if err != nil {
			return err
		}
		if !first {
			return apperror.NewBadRequest("They were already asked today.")
		}
		if err := s.repo.Told(ctx, campaignID, l.player, key, now); err != nil {
			return err
		}
		return s.src.Ringer.Ring(ctx, heroRing(campaignID, l.player, RingAsked, m))
	}
	// What is missing is hidden from the player, so they can't fix it.
	return apperror.NewBadRequest("What is missing is hidden from the player, so it is yours to fill in.")
}

func heroRing(campaignID, userID, kind string, m HeroLine) Ring {
	return Ring{CampaignID: campaignID, UserID: userID, Type: kind,
		Title: m.Title, Detail: m.Why, Action: m.Label, URL: m.URL}
}

// keyKind is a line key's part before the colon.
func keyKind(key string) string { k, _, _ := strings.Cut(key, ":"); return k }
