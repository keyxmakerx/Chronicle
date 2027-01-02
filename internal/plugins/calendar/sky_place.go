package calendar

import (
	"context"
	"log/slog"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// PlaceSkyAt is a page with a sky of its own, by id.
type PlaceSkyAt struct{ PageID, Sky string }

// PlaceSky is a sky a place always has, as the sky pane draws it: a time of
// day that never passes, a weather's look, or lights that are always there.
type PlaceSky struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// When is the time of day the place keeps: day, dusk or night.
	When string `json:"when,omitempty"`
	// Weather is the weather (a preset's id) the sky always looks like.
	Weather string `json:"weather,omitempty"`
	// Event is a special sky (one of SkyEventTypes) that is there every day.
	Event string `json:"event,omitempty"`
}

// PlaceSkies are the skies a place can have. Pages keep their own list of the
// ids and names; a test in internal/app pins the two together.
var PlaceSkies = []PlaceSky{
	{ID: "endless-day", Label: "Endless day", When: "day"},
	{ID: "endless-dusk", Label: "Endless dusk", When: "dusk"},
	{ID: "endless-night", Label: "Endless night", When: "night"},
	{ID: "northern-lights", Label: "Northern lights", Event: SkyAurora},
	{ID: "arcane-lights", Label: "Arcane lights", Event: SkyArcaneAurora},
	{ID: "falling-stars", Label: "Falling stars", Event: SkyMeteorShower},
	{ID: "endless-storm", Label: "Endless storm", Weather: "thunderstorm"},
	{ID: "endless-mist", Label: "Endless mist", Weather: "mist"},
	{ID: "burning-sky", Label: "Burning sky", Weather: "brimstone"},
	{ID: "sunless-gloom", Label: "Sunless gloom", Weather: "shadowfall"},
}

// skyPlace is the sky of the party's place, or of the nearest place around it
// that has one, for v. A page v may not open is passed over, so the sky cannot
// hint at a place they cannot see. Nil is the world's own sky, and so is any
// failure to read the places.
func (s *calendarService) skyPlace(ctx context.Context, cal *Calendar, v permissions.Viewer) *PlaceSky {
	if !s.placesOn() {
		return nil
	}
	marks, err := s.placeRepo.ListPartyMarks(ctx, cal.ID)
	if err != nil {
		slog.Warn("calendar: the party's place is unreadable, showing the world's sky", slog.String("calendar_id", cal.ID), slog.Any("error", err))
		return nil
	}
	cur := markInForce(marks, cal)
	if cur == nil || cur.PlaceID == "" {
		return nil
	}
	over, err := s.places.SkiesOver(ctx, cal.CampaignID, cur.PlaceID, v.SkipsPerUserRules())
	if err != nil {
		slog.Warn("calendar: the place's sky is unreadable, showing the world's", slog.String("calendar_id", cal.ID), slog.Any("error", err))
		return nil
	}
	if len(over) == 0 {
		return nil
	}
	var seeable map[string]bool
	if !v.SkipsPerUserRules() {
		ids := make([]string, len(over))
		for i, p := range over {
			ids[i] = p.PageID
		}
		seeable = s.places.Viewable(ctx, cal.CampaignID, ids, v)
	}
	for _, p := range over {
		if seeable != nil && !seeable[p.PageID] {
			continue
		}
		for i := range PlaceSkies {
			if PlaceSkies[i].ID == p.Sky {
				return &PlaceSkies[i]
			}
		}
	}
	return nil
}
