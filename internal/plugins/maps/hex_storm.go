package maps

import (
	"context"
	"log/slog"
	"math"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// The sandstorm over the hex layer. The DM links the layer to a montage (a
// test from the Tests block) and, for when no montage is running, to a region
// whose weather comes from the main calendar. The server works the storm out
// for each viewer, so the tally, the test and the region never leave it: a
// viewer is told only whether sand blows, where it comes from and, when they
// may know the montage's progress, how wide the clear ring around the party is.

// Where a storm comes from.
const (
	StormSourceMontage = "montage"
	StormSourceWeather = "weather"
)

// StormWeatherLabel is the note a weather storm carries, so the table knows
// the calendar raised it and not the DM's hand.
const StormWeatherLabel = "Sandstorm, from the calendar"

// SandstormPresetID is the calendar weather kind that raises the storm.
const SandstormPresetID = "sandstorm"

// The clear ring around the party, in hexes. Below the floor the ring would
// hide the party token itself; above the ceiling the storm stops reading as
// a storm.
const (
	StormRingMin = 0.6
	StormRingMax = 4.5
	// StormRingNoGoal is the ring of a montage with no success total, where
	// progress has nothing to be measured against.
	StormRingNoGoal = 1.2
)

// HexStorm is the storm one viewer sees. ClearHexes is set only while a
// montage runs and the viewer may know its progress; without it a montage
// storm covers the whole layer. Live says the storm follows something that
// can change without a hex write (a tally, the calendar), so an open viewer
// should read it again from time to time.
type HexStorm struct {
	On         bool     `json:"on"`
	Source     string   `json:"source,omitempty"`
	ClearHexes *float64 `json:"clear_hexes,omitempty"`
	Label      string   `json:"label,omitempty"`
	Live       bool     `json:"live,omitempty"`
}

// HexStormRead is the storm read on its own. StormPlayers is set only for a
// DM-level viewer, as in HexLayerView.
type HexStormRead struct {
	HexStorm
	StormPlayers *HexStorm `json:"storm_players,omitempty"`
}

// stormPlayerViewer is a plain player with no account of their own: what the
// DM's "what the table sees" line is worked out for. A test shown to players
// is judged on pages a player may open, and weather as PlaceToday tells one.
var stormPlayerViewer = StormViewer{Role: permissions.RolePlayer}

// HexStormLinks are the stored links, sent only to DM-level viewers.
type HexStormLinks struct {
	TestID   *string `json:"test_id"`
	RegionID *string `json:"region_id"`
}

// StormViewer is who is looking: their user id (empty for the public) and
// their visibility role, so a DM grant counts as the DM.
type StormViewer struct {
	UserID string
	Role   int
}

func (v StormViewer) seesAll() bool { return permissions.CanSeeDmOnly(v.Role) }

// StormMontage is what the storm needs to know about the linked test.
type StormMontage struct {
	// Found is false when no such test is in the campaign.
	Found bool
	// Recorded is true once the table settled on a result: the montage is over.
	Recorded bool
	// ShownTo is true when the test is marked shown and its page is one the
	// viewer may open.
	ShownTo   bool
	Needed    int
	Successes int
	Failures  int
}

// StormChoice is one entry of a picker: a test (Note is its page) or a region.
type StormChoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Note string `json:"note,omitempty"`
}

// StormChoices is what the DM picks the links from.
type StormChoices struct {
	Tests   []StormChoice `json:"tests"`
	Regions []StormChoice `json:"regions"`
}

// StormMontages is the maps plugin's view of the Tests block, implemented in
// internal/app so this plugin never imports another.
type StormMontages interface {
	// Montage reads one test of the campaign for viewer v.
	Montage(ctx context.Context, campaignID, testID string, v StormViewer) (StormMontage, error)
	// MontageChoices lists the campaign's tests the DM may link.
	MontageChoices(ctx context.Context, campaignID string, v StormViewer) ([]StormChoice, error)
}

// StormWeather is the maps plugin's view of the calendar's weather by place,
// implemented in internal/app.
type StormWeather interface {
	// SandstormToday reports whether today's weather in the region, as v may
	// read it, is a sandstorm. A viewer the calendar tells nothing gets false.
	SandstormToday(ctx context.Context, campaignID, regionID string, v StormViewer) (bool, error)
	// RegionInCampaign reports whether the page is one of the campaign's.
	RegionInCampaign(ctx context.Context, campaignID, regionID string) (bool, error)
	// Usable reports whether the campaign has a weather source at all (the
	// calendar addon is on). Without one no region can raise a storm.
	Usable(ctx context.Context, campaignID string) bool
	// RegionChoices lists the campaign's places that keep their own weather;
	// none while Usable is false.
	RegionChoices(ctx context.Context, campaignID string) ([]StormChoice, error)
}

// StormRing is the clear ring's radius in hexes: wider with each success,
// narrower with each failure, clamped so the party always stands in a little
// clear land and the storm never vanishes while the montage runs.
func StormRing(needed, successes, failures int) float64 {
	if needed <= 0 {
		return StormRingNoGoal
	}
	r := StormRingMin + 3.9*float64(successes)/float64(needed) - 0.4*float64(failures)
	r = math.Max(StormRingMin, math.Min(StormRingMax, r))
	// Rounded so the wire carries a tidy figure; the viewer eases between them.
	return math.Round(r*1000) / 1000
}

// StormState is everything the storm rule reads, gathered by the service.
type StormState struct {
	TestLinked bool
	Montage    StormMontage
	// RegionLinked is a link to a region whose weather can be read.
	RegionLinked bool
	Sandstorm    bool
	// SeesAll is a DM-level viewer, who always sees the ring.
	SeesAll bool
}

// ComputeStorm is the storm rule. A linked test with no recorded result is a
// running montage: sand everywhere but the ring, and the ring only for a
// viewer who may follow the montage (the DM, or anyone when the test is shown),
// so a hidden montage's progress never reaches the table. Otherwise a linked
// region with a sandstorm today covers the whole layer. Anything else is calm.
//
// Live is set only while something linked can still change: a montage that
// runs, or readable weather. A recorded test could be reopened, but that is
// picked up by the next read of the layer, not by polling.
func ComputeStorm(st StormState) HexStorm {
	m := st.Montage
	live := st.RegionLinked || (st.TestLinked && m.Found && !m.Recorded)
	if st.TestLinked && m.Found && !m.Recorded {
		out := HexStorm{On: true, Source: StormSourceMontage, Live: true}
		if st.SeesAll || m.ShownTo {
			r := StormRing(m.Needed, m.Successes, m.Failures)
			out.ClearHexes = &r
		}
		return out
	}
	if st.RegionLinked && st.Sandstorm {
		return HexStorm{On: true, Source: StormSourceWeather, Label: StormWeatherLabel, Live: true}
	}
	return HexStorm{Live: live}
}

// stormFor works the storm out for a viewer of a layer they may see. A source
// that cannot be read leaves the storm calm and is logged: calm says nothing
// about the montage or the weather, and a map must not fail to open because
// the Tests block or the calendar is unwell.
func (s *hexService) stormFor(ctx context.Context, campaignID string, layer HexLayer, v StormViewer) HexStorm {
	st := StormState{SeesAll: v.seesAll()}
	if layer.StormTestID != nil && s.montages != nil {
		st.TestLinked = true
		m, err := s.montages.Montage(ctx, campaignID, *layer.StormTestID, v)
		if err != nil {
			slog.Warn("maps: cannot read the sandstorm's montage", slog.String("map_id", layer.MapID), slog.Any("error", err))
			return HexStorm{Live: true}
		}
		st.Montage = m
	}
	montageRuns := st.TestLinked && st.Montage.Found && !st.Montage.Recorded
	if !montageRuns && layer.StormRegionID != nil && s.weather != nil && s.weather.Usable(ctx, campaignID) {
		st.RegionLinked = true
		sand, err := s.weather.SandstormToday(ctx, campaignID, *layer.StormRegionID, v)
		if err != nil {
			slog.Warn("maps: cannot read the sandstorm's weather", slog.String("map_id", layer.MapID), slog.Any("error", err))
			return HexStorm{Live: true}
		}
		st.Sandstorm = sand
	}
	return ComputeStorm(st)
}

// withStorm adds the storm, and for a DM-level viewer the links, to a read.
// A hidden layer gets neither: it carries nothing about itself.
func (s *hexService) withStorm(ctx context.Context, campaignID string, view *HexLayerView, layer HexLayer, v StormViewer) {
	if view.Hidden {
		return
	}
	storm := s.stormFor(ctx, campaignID, layer, v)
	view.Storm = &storm
	if v.seesAll() {
		view.StormLinks = &HexStormLinks{TestID: layer.StormTestID, RegionID: layer.StormRegionID}
		players := s.stormFor(ctx, campaignID, layer, stormPlayerViewer)
		view.StormPlayers = &players
	}
}

func (s *hexService) SetStormSources(m StormMontages, w StormWeather) {
	s.montages, s.weather = m, w
}

func (s *hexService) GetLayerFor(ctx context.Context, campaignID, mapID string, v StormViewer) (*HexLayerView, error) {
	view, layer, err := s.readLayer(ctx, campaignID, mapID, v.Role)
	if err != nil {
		return nil, err
	}
	s.withStorm(ctx, campaignID, view, layer, v)
	return view, nil
}

func (s *hexService) Storm(ctx context.Context, campaignID, mapID string, v StormViewer) (*HexStormRead, error) {
	if err := s.requireMapInCampaign(ctx, campaignID, mapID); err != nil {
		return nil, err
	}
	layer, err := s.layerOrDefault(ctx, mapID)
	if err != nil {
		return nil, err
	}
	hidden, _, err := s.anchorState(ctx, mapID, layer, v.Role)
	if err != nil {
		return nil, err
	}
	if hidden {
		return &HexStormRead{}, nil
	}
	out := &HexStormRead{HexStorm: s.stormFor(ctx, campaignID, layer, v)}
	if v.seesAll() {
		players := s.stormFor(ctx, campaignID, layer, stormPlayerViewer)
		out.StormPlayers = &players
	}
	return out, nil
}

func (s *hexService) StormChoices(ctx context.Context, campaignID, mapID string, actor HexActor, v StormViewer) (*StormChoices, error) {
	if err := s.requireMapInCampaign(ctx, campaignID, mapID); err != nil {
		return nil, err
	}
	if !actor.IsDM {
		return nil, apperror.NewForbidden("only the owner or a DM can set the sandstorm")
	}
	out := &StormChoices{Tests: []StormChoice{}, Regions: []StormChoice{}}
	if s.montages != nil {
		got, err := s.montages.MontageChoices(ctx, campaignID, v)
		if err != nil {
			return nil, err
		}
		out.Tests = append(out.Tests, got...)
	}
	if s.weather != nil {
		got, err := s.weather.RegionChoices(ctx, campaignID)
		if err != nil {
			return nil, err
		}
		out.Regions = append(out.Regions, got...)
	}
	return out, nil
}

// maxStormLinkLen bounds a link id before it reaches another plugin; every id
// in the campaign is a 36-character UUID.
const maxStormLinkLen = 36

// stormLink validates one link field: absent is not written, null clears it,
// an id must name a test (or region) of the campaign. One message covers a
// missing id and another campaign's, so the answer cannot probe other
// campaigns.
func stormLink(f patch.Field[string], what string, inCampaign func(id string) (bool, error)) (set bool, id *string, err error) {
	if !f.Present() {
		return false, nil, nil
	}
	if f.IsNull() {
		return true, nil, nil
	}
	v, _ := f.Get()
	if v == "" {
		return true, nil, nil
	}
	if len(v) > maxStormLinkLen {
		return false, nil, apperror.NewBadRequest("that " + what + " is not in this campaign")
	}
	if inCampaign == nil {
		return false, nil, apperror.NewMissingContext()
	}
	ok, err := inCampaign(v)
	if err != nil {
		return false, nil, err
	}
	if !ok {
		return false, nil, apperror.NewBadRequest("that " + what + " is not in this campaign")
	}
	return true, &v, nil
}

// stormLinks validates both links of a layer change before anything is
// written, so a bad region cannot leave a body that also moved the anchor
// half applied.
func (s *hexService) stormLinks(ctx context.Context, campaignID string, actor HexActor, in UpdateHexLayerInput) (setTest bool, testID *string, setRegion bool, regionID *string, err error) {
	var testCheck, regionCheck func(string) (bool, error)
	if s.montages != nil {
		testCheck = func(id string) (bool, error) {
			// Whether a test exists does not depend on who asks; the DM's
			// standing is used so the check never hangs on page visibility.
			m, err := s.montages.Montage(ctx, campaignID, id, StormViewer{UserID: actor.UserID, Role: permissions.RoleOwner})
			return m.Found, err
		}
	}
	if s.weather != nil {
		regionCheck = func(id string) (bool, error) { return s.weather.RegionInCampaign(ctx, campaignID, id) }
	}
	if setTest, testID, err = stormLink(in.StormTestID, "test", testCheck); err != nil {
		return false, nil, false, nil, err
	}
	if setRegion, regionID, err = stormLink(in.StormRegionID, "place", regionCheck); err != nil {
		return false, nil, false, nil, err
	}
	return setTest, testID, setRegion, regionID, nil
}
