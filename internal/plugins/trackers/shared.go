package trackers

// Shared trackers: the read behind the campaign home's "The world's clocks"
// block. It is deliberately narrower than Page: only trackers set to
// "everyone" and only pages a plain player may open, whoever asks.

import (
	"context"
	"sort"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// sharedPageScan bounds how many distinct pages one read checks, so a campaign
// with a great many tracked pages cannot make the home slow. It is an abuse
// limit, not a display one.
const sharedPageScan = 60

// SharedTracker is a shown-to-everyone tracker reduced to what a small ring
// needs. It carries no log, notes or kind id.
type SharedTracker struct {
	EntityID string
	Name     string
	Shape    string
	Value    int
	// Bounded is true when the value has a top to measure against; Min is
	// the bottom and Max the top (a clock's segments, a steps' last index).
	Bounded  bool
	Min, Max int
	// Count is the number of named steps, for a steps tracker.
	Count int
	// Now is what the value means: the band's or step's words.
	Now string
	// LayoutKeeps marks a tracker players are not shown because its page's
	// layout keeps it. Only a Director is sent one.
	LayoutKeeps bool
}

// Shared lists the placed trackers shown to everyone, by name. A Director is
// also sent those a page's layout keeps, marked, so the block can say why
// players don't see them.
func (s *service) Shared(ctx context.Context, campaignID string, v Viewer) ([]SharedTracker, error) {
	return s.shared(ctx, campaignID, v, false)
}

// ForPlayer implements Service.
func (s *service) ForPlayer(ctx context.Context, campaignID string, v Viewer) ([]SharedTracker, error) {
	v.Director = false
	return s.shared(ctx, campaignID, v, true)
}

// shared is the read behind both; named adds the trackers that name v.
func (s *service) shared(ctx context.Context, campaignID string, v Viewer, named bool) ([]SharedTracker, error) {
	director := v.Director
	// Read as a player, never as the Director: the block is the table's view.
	if v.Director {
		v.UserID = ""
	}
	v.Director = false
	if v.VisibilityRole > permissions.RolePlayer {
		v.VisibilityRole = permissions.RolePlayer
	}
	kinds, _, err := s.kindMap(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	all, err := s.repo.ListAllTrackers(ctx, campaignID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	canView := map[string]bool{}
	var shown []Tracker
	var keeps []bool
	for _, t := range all {
		if _, mine := chosen(v, t); t.Visibility != SeeEveryone && (!named || !mine) {
			continue
		}
		k, ok := kinds[t.KindID]
		if !ok {
			continue
		}
		seen, checked := canView[t.EntityID]
		if !checked {
			if len(canView) >= sharedPageScan {
				continue
			}
			a, err := s.entities.Access(ctx, campaignID, t.EntityID, v)
			if err != nil {
				return nil, apperrorInternal(err)
			}
			seen = a.Exists && a.CanView
			canView[t.EntityID] = seen
		}
		if !seen {
			continue
		}
		open, kept, err := s.shownTo(ctx, campaignID, v, t, k)
		if err != nil {
			return nil, err
		}
		if open || (kept && director) {
			shown, keeps = append(shown, t), append(keeps, kept)
		}
	}
	out := []SharedTracker{}
	if len(shown) == 0 {
		return out, nil
	}
	ids := make([]string, 0, len(shown))
	for _, t := range shown {
		ids = append(ids, t.ID)
	}
	entries, err := s.repo.ListEntries(ctx, campaignID, ids)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	for i, t := range shown {
		k := kinds[t.KindID]
		value, _ := fold(k, entries[t.ID])
		lo, hi, hasMax := bounds(k)
		st := SharedTracker{
			EntityID: t.EntityID, Name: t.Name, Shape: k.Shape, Value: value,
			Bounded: hasMax && (k.Shape == ShapeSteps || hi > lo), Min: lo, Max: hi,
			Count: len(k.Steps), Now: nowText(k, value), LayoutKeeps: keeps[i],
		}
		out = append(out, st)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if a != b {
			return a < b
		}
		return out[i].EntityID < out[j].EntityID
	})
	return out, nil
}
