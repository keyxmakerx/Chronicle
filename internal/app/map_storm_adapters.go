package app

// map_storm_adapters.go gives the hex layer's sandstorm the Tests block and
// the calendar's weather by place. The maps plugin owns the narrow interfaces
// (maps.StormMontages, maps.StormWeather); the adapters live here so it
// imports neither plugin.

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/maps"
	"github.com/keyxmakerx/chronicle/internal/plugins/pagetests"
)

// stormMontagesAdapter reads tests through the tests service, never its
// repository.
type stormMontagesAdapter struct{ svc pagetests.Service }

var _ maps.StormMontages = stormMontagesAdapter{}

func testsViewerOf(v maps.StormViewer) pagetests.Viewer {
	return pagetests.Viewer{UserID: v.UserID, VisibilityRole: v.Role}
}

func (a stormMontagesAdapter) Montage(ctx context.Context, campaignID, testID string, v maps.StormViewer) (maps.StormMontage, error) {
	m, err := a.svc.Montage(ctx, campaignID, testID, testsViewerOf(v))
	if err != nil {
		return maps.StormMontage{}, err
	}
	return maps.StormMontage{
		Found: m.Found, Recorded: m.Recorded, ShownTo: m.ShownTo,
		Needed: m.Needed, Successes: m.Successes, Failures: m.Failures,
	}, nil
}

// MontageChoices is the encounter builder's list of the campaign's tests,
// which already keeps to pages the DM may see.
func (a stormMontagesAdapter) MontageChoices(ctx context.Context, campaignID string, v maps.StormViewer) ([]maps.StormChoice, error) {
	got, err := a.svc.Choices(ctx, campaignID, testsViewerOf(v))
	if err != nil {
		return nil, err
	}
	out := make([]maps.StormChoice, len(got))
	for i, c := range got {
		out[i] = maps.StormChoice{ID: c.ID, Name: c.Name, Note: c.Page.Name}
	}
	return out, nil
}

// stormWeatherAdapter reads a region's weather the way a place page's climate
// line does (fieldClimateAdapter): nothing while the calendar addon is off,
// and PlaceToday's own rule for who is told what.
type stormWeatherAdapter struct {
	climate fieldClimateAdapter
	places  placeDirectoryAdapter
}

var _ maps.StormWeather = stormWeatherAdapter{}

func (a stormWeatherAdapter) SandstormToday(ctx context.Context, campaignID, regionID string, v maps.StormViewer) (bool, error) {
	pw, ok := a.climate.places(ctx, campaignID)
	if !ok {
		return false, nil
	}
	// The link may name a place inside a region; the weather is kept for the
	// page whose climate covers it.
	region, err := a.places.RegionOf(ctx, campaignID, regionID)
	if err != nil || region == nil {
		return false, err
	}
	t, err := pw.PlaceToday(ctx, campaignID, region.ID, permissions.RequestViewer(v.Role, v.UserID))
	if err != nil || t == nil || t.Reading == nil || t.Reading.PresetID == nil {
		return false, err
	}
	return *t.Reading.PresetID == maps.SandstormPresetID, nil
}

func (a stormWeatherAdapter) Usable(ctx context.Context, campaignID string) bool {
	_, ok := a.climate.places(ctx, campaignID)
	return ok
}

func (a stormWeatherAdapter) RegionInCampaign(ctx context.Context, campaignID, regionID string) (bool, error) {
	_, ok := a.places.PlaceName(ctx, campaignID, regionID)
	return ok, nil
}

// RegionChoices are the places that keep their own weather. The list is the
// DM's (the route is owner or DM only), so it is read unfiltered. With the
// calendar addon off none are offered, as no weather could ever be read.
func (a stormWeatherAdapter) RegionChoices(ctx context.Context, campaignID string) ([]maps.StormChoice, error) {
	if !a.Usable(ctx, campaignID) {
		return []maps.StormChoice{}, nil
	}
	got, err := a.places.ClimatePlaces(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	out := make([]maps.StormChoice, len(got))
	for i, p := range got {
		out[i] = maps.StormChoice{ID: p.ID, Name: p.Name}
	}
	return out, nil
}

// wireHexStorm gives the hex layer its storm sources. With the Tests block
// degraded only the weather is wired, and a stored test link raises nothing.
func wireHexStorm(hexes maps.HexService, tests pagetests.Service, cal calendar.CalendarService, addons questAddonChecker, places placeDirectoryAdapter) {
	var montages maps.StormMontages
	if tests != nil {
		montages = stormMontagesAdapter{svc: tests}
	}
	hexes.SetStormSources(montages, stormWeatherAdapter{climate: fieldClimateAdapter{svc: cal, addons: addons}, places: places})
}
