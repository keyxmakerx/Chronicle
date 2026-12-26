package worldturn

import (
	"context"
	"errors"
)

// Archive is a campaign's world turn as a copy or backup file holds it. The
// clock is left out because trackers are not in that file; the Director picks
// it again. Turns already settled stay behind.
type Archive struct {
	Factions []ArchiveFaction `json:"factions,omitempty"`
	News     []ArchiveNews    `json:"news,omitempty"`
}

// ArchiveFaction is one faction with its moves ahead, in order.
type ArchiveFaction struct {
	EntityID string        `json:"entity_id"`
	Name     string        `json:"name"`
	Wants    string        `json:"wants,omitempty"`
	Pace     string        `json:"pace"`
	Clock    bool          `json:"clock,omitempty"`
	Moves    []ArchiveMove `json:"moves,omitempty"`
}

// ArchiveMove is one planned move.
type ArchiveMove struct {
	Body string `json:"body"`
	News string `json:"news,omitempty"`
}

// ArchiveNews is one posted line.
type ArchiveNews struct {
	Body string `json:"body"`
	When string `json:"when,omitempty"`
}

func (s *service) Export(ctx context.Context, campaignID string) (*Archive, error) {
	fs, err := s.repo.Factions(ctx, campaignID)
	if err != nil {
		return nil, internal(err)
	}
	names, err := s.names(ctx, campaignID, fs)
	if err != nil {
		return nil, internal(err)
	}
	ms, err := s.repo.Moves(ctx, campaignID)
	if err != nil {
		return nil, internal(err)
	}
	ahead := byFaction(ms)
	count, err := s.repo.CountNews(ctx, campaignID)
	if err != nil {
		return nil, internal(err)
	}
	news, err := s.repo.News(ctx, campaignID, count)
	if err != nil {
		return nil, internal(err)
	}
	a := &Archive{}
	for _, f := range fs {
		if _, live := names[f.EntityID]; !live {
			continue
		}
		af := ArchiveFaction{EntityID: f.EntityID, Name: names[f.EntityID], Wants: f.Wants, Pace: f.Pace, Clock: f.TrackerRef != ""}
		for _, m := range ahead[f.EntityID] {
			af.Moves = append(af.Moves, ArchiveMove{Body: m.Body, News: m.News})
		}
		a.Factions = append(a.Factions, af)
	}
	// Oldest first, so a restore writes them in the order they were posted.
	for i := len(news) - 1; i >= 0; i-- {
		a.News = append(a.News, ArchiveNews{Body: news[i].Body, When: news[i].GameLabel})
	}
	if len(a.Factions) == 0 && len(a.News) == 0 {
		return nil, nil
	}
	return a, nil
}

// Import writes an archive into a new campaign. page gives a page's new id.
// left says, per faction, what did not come back. The file is the owner's own
// but may have been edited, so every line passes the same checks as typing it.
func (s *service) Import(ctx context.Context, campaignID string, a *Archive, page func(string) (string, bool)) ([]string, error) {
	var left []string
	v := Viewer{Director: true}
	for _, f := range a.Factions {
		id, ok := page(f.EntityID)
		if !ok {
			left = append(left, f.Name+": its page did not come back")
			continue
		}
		if err := s.AddFaction(ctx, campaignID, v, id); err != nil {
			return left, err
		}
		pace := f.Pace
		var errs []error
		errs = append(errs, s.SaveFaction(ctx, campaignID, v, id, FactionInput{Wants: &f.Wants, Pace: &pace}))
		for _, m := range f.Moves {
			errs = append(errs, s.AddMove(ctx, campaignID, v, id, MoveInput{Body: &m.Body, News: &m.News}))
		}
		if err := errors.Join(errs...); err != nil {
			left = append(left, f.Name+": some of its plan was not readable")
		}
		if f.Clock {
			left = append(left, f.Name+": pick its clock again")
		}
	}
	for _, n := range a.News {
		body, err := newsLine(n.Body)
		when, werr := clean(n.When, 120, "a date")
		if err != nil || werr != nil {
			left = append(left, "a line of news was not readable")
			continue
		}
		if err := s.repo.AddNews(ctx, campaignID, News{Body: body, GameLabel: when}); err != nil {
			return left, internal(err)
		}
	}
	return left, nil
}
