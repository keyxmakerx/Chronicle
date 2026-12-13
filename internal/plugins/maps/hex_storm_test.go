package maps

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

func TestStormRing(t *testing.T) {
	tests := []struct {
		name                       string
		needed, successes, failure int
		want                       float64
	}{
		{"a fresh montage starts at the floor", 5, 0, 0, 0.6},
		{"each success widens the ring", 5, 1, 0, 1.38},
		{"halfway", 4, 2, 0, 2.55},
		{"every success needed reaches the ceiling", 5, 5, 0, 4.5},
		{"a failure closes it in", 5, 2, 1, 1.76},
		{"never below the floor", 5, 0, 3, 0.6},
		{"never above the ceiling", 2, 9, 0, 4.5},
		{"no success total", 0, 3, 1, StormRingNoGoal},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := StormRing(tc.needed, tc.successes, tc.failure); got != tc.want {
				t.Errorf("StormRing(%d, %d, %d) = %v, want %v", tc.needed, tc.successes, tc.failure, got, tc.want)
			}
		})
	}
}

func TestComputeStorm(t *testing.T) {
	running := StormMontage{Found: true, Needed: 5, Successes: 1}
	shown := running
	shown.ShownTo = true
	ended := shown
	ended.Recorded = true
	ring := 1.38

	tests := []struct {
		name   string
		st     StormState
		on     bool
		source string
		ring   *float64
		label  string
		live   bool
	}{
		{"no links: calm, nothing to watch", StormState{}, false, "", nil, "", false},
		{"no links for the DM either", StormState{SeesAll: true}, false, "", nil, "", false},
		{"a running montage shows the DM the ring", StormState{TestLinked: true, Montage: running, SeesAll: true}, true, StormSourceMontage, &ring, "", true},
		{"a hidden montage gives a player sand but no ring", StormState{TestLinked: true, Montage: running}, true, StormSourceMontage, nil, "", true},
		{"a shown montage gives a player the ring", StormState{TestLinked: true, Montage: shown}, true, StormSourceMontage, &ring, "", true},
		{"a montage beats the weather", StormState{TestLinked: true, Montage: running, RegionLinked: true, Sandstorm: true}, true, StormSourceMontage, nil, "", true},
		{"a recorded result ends the montage: nothing left to watch", StormState{TestLinked: true, Montage: ended, SeesAll: true}, false, "", nil, "", false},
		{"a test that is gone is not watched", StormState{TestLinked: true}, false, "", nil, "", false},
		{"after the montage the weather takes over", StormState{TestLinked: true, Montage: ended, RegionLinked: true, Sandstorm: true}, true, StormSourceWeather, nil, StormWeatherLabel, true},
		{"a deleted test falls back to the weather", StormState{TestLinked: true, RegionLinked: true, Sandstorm: true}, true, StormSourceWeather, nil, StormWeatherLabel, true},
		{"a sandstorm in the linked region", StormState{RegionLinked: true, Sandstorm: true}, true, StormSourceWeather, nil, StormWeatherLabel, true},
		{"other weather is calm but watched", StormState{RegionLinked: true}, false, "", nil, "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ComputeStorm(tc.st)
			if got.On != tc.on || got.Source != tc.source || got.Label != tc.label || got.Live != tc.live {
				t.Errorf("got %+v", got)
			}
			switch {
			case tc.ring == nil && got.ClearHexes != nil:
				t.Errorf("no ring expected, got %v", *got.ClearHexes)
			case tc.ring != nil && (got.ClearHexes == nil || *got.ClearHexes != *tc.ring):
				t.Errorf("ring: want %v, got %v", *tc.ring, got.ClearHexes)
			}
		})
	}
}

// fakeMontages is a StormMontages with tests t1 (campaign camp-1) and t9
// (another campaign). shown says whether t1 is shown to viewers below the DM.
type fakeMontages struct {
	m     StormMontage
	shown bool
	err   error
	asked []StormViewer
}

func (f *fakeMontages) Montage(_ context.Context, campaignID, id string, v StormViewer) (StormMontage, error) {
	f.asked = append(f.asked, v)
	if f.err != nil {
		return StormMontage{}, f.err
	}
	if campaignID != "camp-1" || id != "t1" {
		return StormMontage{}, nil
	}
	m := f.m
	m.Found = true
	m.ShownTo = f.shown
	return m, nil
}

func (f *fakeMontages) MontageChoices(context.Context, string, StormViewer) ([]StormChoice, error) {
	return []StormChoice{{ID: "t1", Name: "Cross the salt flats", Note: "Lastwell"}}, nil
}

// fakeWeather has one region, r1, of camp-1; sand says whether it blows today
// for a viewer the calendar tells (forPlayers: also below the DM).
type fakeWeather struct {
	sand, forPlayers bool
	// off is the calendar addon being off: no weather source.
	off bool
}

func (f *fakeWeather) SandstormToday(_ context.Context, campaignID, id string, v StormViewer) (bool, error) {
	if campaignID != "camp-1" || id != "r1" {
		return false, nil
	}
	if !permissions.CanSeeDmOnly(v.Role) && !f.forPlayers {
		return false, nil
	}
	return f.sand, nil
}

func (f *fakeWeather) Usable(context.Context, string) bool { return !f.off }

func (f *fakeWeather) RegionInCampaign(_ context.Context, campaignID, id string) (bool, error) {
	return campaignID == "camp-1" && id == "r1", nil
}

func (f *fakeWeather) RegionChoices(context.Context, string) ([]StormChoice, error) {
	return []StormChoice{{ID: "r1", Name: "The Glass Waste"}}, nil
}

var (
	viewDM     = StormViewer{UserID: "u-dm", Role: permissions.RoleOwner}
	viewPlayer = StormViewer{UserID: "u-player", Role: permissions.RolePlayer}
	viewPublic = StormViewer{Role: permissions.RoleNone}
)

func stormSvc(repo *fakeHexRepo, m *fakeMontages, w *fakeWeather) HexService {
	s := hexSvc(repo, DrawWhoScribes)
	s.SetStormSources(m, w)
	return s
}

// The read carries the storm worked out per viewer: the ring only where the
// viewer may follow the montage, the links only to the DM, and the raw tally
// and ids never on the wire below the DM.
func TestGetLayerFor_Storm(t *testing.T) {
	tests := []struct {
		name    string
		test    *string
		region  *string
		shown   bool
		sand    bool
		v       StormViewer
		on      bool
		source  string
		ring    bool
		links   bool
		watched bool
	}{
		{"no links", nil, nil, false, false, viewPlayer, false, "", false, false, false},
		{"DM sees the ring and the links", strp("t1"), nil, false, false, viewDM, true, StormSourceMontage, true, true, true},
		{"player: hidden montage, no ring", strp("t1"), nil, false, false, viewPlayer, true, StormSourceMontage, false, false, true},
		{"player: shown montage, ring", strp("t1"), nil, true, false, viewPlayer, true, StormSourceMontage, true, false, true},
		{"public: hidden montage, no ring", strp("t1"), nil, false, false, viewPublic, true, StormSourceMontage, false, false, true},
		{"weather for the DM", nil, strp("r1"), false, true, viewDM, true, StormSourceWeather, false, true, true},
		{"weather a player is not told", nil, strp("r1"), false, true, viewPlayer, false, "", false, false, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newFakeHexRepo()
			l := DefaultHexLayer("map-1")
			l.StormTestID, l.StormRegionID = tc.test, tc.region
			repo.layer = &l
			m := &fakeMontages{m: StormMontage{Needed: 5, Successes: 1, Failures: 0}, shown: tc.shown}
			svc := stormSvc(repo, m, &fakeWeather{sand: tc.sand})
			view, err := svc.GetLayerFor(context.Background(), "camp-1", "map-1", tc.v)
			if err != nil {
				t.Fatal(err)
			}
			st := view.Storm
			if st == nil {
				t.Fatal("a visible layer always carries a storm")
			}
			if st.On != tc.on || st.Source != tc.source || (st.ClearHexes != nil) != tc.ring || st.Live != tc.watched {
				t.Errorf("storm %+v", st)
			}
			if (view.StormLinks != nil) != tc.links {
				t.Errorf("links: want %v, got %+v", tc.links, view.StormLinks)
			}
			raw, _ := json.Marshal(view)
			body := string(raw)
			for _, leak := range []string{"successes", "needed", "failures", "storm_test_id", "storm_region_id"} {
				if strings.Contains(body, leak) {
					t.Errorf("the read carries %q: %s", leak, body)
				}
			}
			if !tc.links && strings.Contains(body, "storm_players") {
				t.Errorf("the table's storm reached a viewer below the DM: %s", body)
			}
			if !tc.links && (strings.Contains(body, `"t1"`) || strings.Contains(body, `"r1"`)) {
				t.Errorf("a link id reached a viewer below the DM: %s", body)
			}
		})
	}
}

// The DM's summary line is the table's storm, not the DM's: a hidden montage
// shows players sand without a ring, and weather a player is not told leaves
// them calm while the DM sees sand. Neither the layer read nor the storm read
// sends it below the DM.
func TestStorm_PlayersStormForTheDM(t *testing.T) {
	tests := []struct {
		name     string
		test     *string
		region   *string
		shown    bool
		sand     bool
		off      bool
		dmOn     bool
		dmRing   bool
		dmLive   bool
		playerOn bool
		playerRg bool
	}{
		{"hidden test: DM ring, players none", strp("t1"), nil, false, false, false, true, true, true, true, false},
		{"shown test: both see the ring", strp("t1"), nil, true, false, false, true, true, true, true, true},
		{"region the party is not in today: DM sand, players calm", nil, strp("r1"), false, true, false, true, false, true, false, false},
		{"calendar addon off: nothing to watch", nil, strp("r1"), false, true, true, false, false, false, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newFakeHexRepo()
			l := DefaultHexLayer("map-1")
			l.StormTestID, l.StormRegionID = tc.test, tc.region
			repo.layer = &l
			svc := stormSvc(repo, &fakeMontages{m: StormMontage{Needed: 5, Successes: 1}, shown: tc.shown}, &fakeWeather{sand: tc.sand, off: tc.off})
			view, err := svc.GetLayerFor(context.Background(), "camp-1", "map-1", viewDM)
			if err != nil {
				t.Fatal(err)
			}
			read, err := svc.Storm(context.Background(), "camp-1", "map-1", viewDM)
			if err != nil {
				t.Fatal(err)
			}
			for name, pair := range map[string][2]*HexStorm{"layer": {view.Storm, view.StormPlayers}, "storm": {&read.HexStorm, read.StormPlayers}} {
				own, players := pair[0], pair[1]
				if own == nil || players == nil {
					t.Fatalf("%s read: storm %v, players %v", name, own, players)
				}
				if own.On != tc.dmOn || (own.ClearHexes != nil) != tc.dmRing || own.Live != tc.dmLive {
					t.Errorf("%s read: the DM's own storm %+v", name, own)
				}
				if players.On != tc.playerOn || (players.ClearHexes != nil) != tc.playerRg {
					t.Errorf("%s read: the table's storm %+v", name, players)
				}
			}
			// A player's reads never carry it.
			pv, err := svc.GetLayerFor(context.Background(), "camp-1", "map-1", viewPlayer)
			if err != nil {
				t.Fatal(err)
			}
			pr, err := svc.Storm(context.Background(), "camp-1", "map-1", viewPlayer)
			if err != nil {
				t.Fatal(err)
			}
			raw1, _ := json.Marshal(pv)
			raw2, _ := json.Marshal(pr)
			if pv.StormPlayers != nil || pr.StormPlayers != nil || strings.Contains(string(raw1)+string(raw2), "storm_players") {
				t.Errorf("a player's read carries the table's storm: %s %s", raw1, raw2)
			}
		})
	}
}

// A layer hidden from the viewer says nothing about a storm either.
func TestStorm_HiddenLayerIsCalm(t *testing.T) {
	repo := newFakeHexRepo()
	l := DefaultHexLayer("map-1")
	l.AnchorDrawingID, l.StormTestID = strp("pic-1"), strp("t1")
	repo.layer = &l
	svc := stormSvc(repo, &fakeMontages{shown: true}, &fakeWeather{})
	pic := picture("pic-1", "map-1")
	pic.Visibility = "dm_only"
	svc.SetPictures(&fakeHexPictures{drawings: map[string]*Drawing{"pic-1": pic}})

	view, err := svc.GetLayerFor(context.Background(), "camp-1", "map-1", viewPlayer)
	if err != nil {
		t.Fatal(err)
	}
	if !view.Hidden || view.Storm != nil || view.StormLinks != nil {
		t.Errorf("hidden layer: %+v", view)
	}
	st, err := svc.Storm(context.Background(), "camp-1", "map-1", viewPlayer)
	if err != nil {
		t.Fatal(err)
	}
	if st.On || st.Live || st.ClearHexes != nil {
		t.Errorf("the storm read of a hidden layer: %+v", st)
	}
	if _, err := svc.Storm(context.Background(), "camp-2", "map-1", viewDM); !isHexNotFound(err) {
		t.Errorf("another campaign's map: want 404, got %v", err)
	}
}

// A source that cannot be read leaves the map calm rather than failing it.
func TestStorm_SourceErrorIsCalm(t *testing.T) {
	repo := newFakeHexRepo()
	l := DefaultHexLayer("map-1")
	l.StormTestID = strp("t1")
	repo.layer = &l
	svc := stormSvc(repo, &fakeMontages{err: errors.New("tests down")}, &fakeWeather{})
	st, err := svc.Storm(context.Background(), "camp-1", "map-1", viewDM)
	if err != nil {
		t.Fatal(err)
	}
	if st.On || st.ClearHexes != nil {
		t.Errorf("got %+v", st)
	}
}

// Setting the links: owner or DM only, each must be of the map's campaign,
// null unlinks, an absent link is kept, and nothing is written when either
// is refused.
func TestUpdateLayer_StormLinks(t *testing.T) {
	tests := []struct {
		name       string
		actor      HexActor
		test       patch.Field[string]
		region     patch.Field[string]
		start      [2]*string
		wantErr    func(error) bool
		wantTest   *string
		wantRegion *string
	}{
		{"owner links a test", actorOwner, patch.Of("t1"), patch.Field[string]{}, [2]*string{}, nil, strp("t1"), nil},
		{"DM grant links a region", actorDM, patch.Field[string]{}, patch.Of("r1"), [2]*string{}, nil, nil, strp("r1")},
		{"both at once", actorOwner, patch.Of("t1"), patch.Of("r1"), [2]*string{}, nil, strp("t1"), strp("r1")},
		{"setting the region keeps the test", actorOwner, patch.Field[string]{}, patch.Of("r1"), [2]*string{strp("t1"), nil}, nil, strp("t1"), strp("r1")},
		{"null unlinks the test", actorOwner, patch.Null[string](), patch.Field[string]{}, [2]*string{strp("t1"), strp("r1")}, nil, nil, strp("r1")},
		{"empty unlinks the region", actorOwner, patch.Field[string]{}, patch.Of(""), [2]*string{strp("t1"), strp("r1")}, nil, strp("t1"), nil},
		{"another campaign's test", actorOwner, patch.Of("t9"), patch.Field[string]{}, [2]*string{}, isBadRequest, nil, nil},
		{"another campaign's region", actorOwner, patch.Field[string]{}, patch.Of("r9"), [2]*string{}, isBadRequest, nil, nil},
		{"a good test with a bad region writes nothing", actorOwner, patch.Of("t1"), patch.Of("r9"), [2]*string{}, isBadRequest, nil, nil},
		{"an over-long id", actorOwner, patch.Of(strings.Repeat("x", 37)), patch.Field[string]{}, [2]*string{}, isBadRequest, nil, nil},
		{"a scribe may not", actorScribe, patch.Of("t1"), patch.Field[string]{}, [2]*string{}, isForbidden, nil, nil},
		{"a player may not", actorPlayer, patch.Field[string]{}, patch.Of("r1"), [2]*string{}, isForbidden, nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newFakeHexRepo()
			l := DefaultHexLayer("map-1")
			l.StormTestID, l.StormRegionID = tc.start[0], tc.start[1]
			repo.layer = &l
			svc := stormSvc(repo, &fakeMontages{}, &fakeWeather{})
			res, err := svc.UpdateLayer(context.Background(), "camp-1", "map-1", tc.actor, UpdateHexLayerInput{StormTestID: tc.test, StormRegionID: tc.region})
			if tc.wantErr != nil {
				if !tc.wantErr(err) {
					t.Fatalf("want a refusal, got %v", err)
				}
				if repo.stormSets != 0 || repo.layer.Version != 0 {
					t.Errorf("a refused change wrote: %d sets, version %d", repo.stormSets, repo.layer.Version)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !samePtr(res.StormTestID, tc.wantTest) || !samePtr(res.StormRegionID, tc.wantRegion) {
				t.Errorf("result links: %v %v", deref(res.StormTestID), deref(res.StormRegionID))
			}
			if !samePtr(repo.layer.StormTestID, tc.wantTest) || !samePtr(repo.layer.StormRegionID, tc.wantRegion) {
				t.Errorf("stored links: %v %v", deref(repo.layer.StormTestID), deref(repo.layer.StormRegionID))
			}
			if res.Version == 0 {
				t.Error("a link change bumps the version so open viewers read again")
			}
		})
	}
}

// Without the sources wired a link cannot be set: the campaign check has
// nothing to ask, so it fails closed.
func TestUpdateLayer_StormUnwired(t *testing.T) {
	repo := newFakeHexRepo()
	svc := hexSvc(repo, DrawWhoScribes)
	if _, err := svc.UpdateLayer(context.Background(), "camp-1", "map-1", actorOwner, UpdateHexLayerInput{StormTestID: patch.Of("t1")}); err == nil {
		t.Fatal("want an error with no test lookup wired")
	}
	if repo.stormSets != 0 {
		t.Error("nothing is written")
	}
	// Unlinking needs no lookup.
	if _, err := svc.UpdateLayer(context.Background(), "camp-1", "map-1", actorOwner, UpdateHexLayerInput{StormTestID: patch.Null[string]()}); err != nil {
		t.Fatalf("unlink: %v", err)
	}
}

func TestStormChoices_DMOnly(t *testing.T) {
	svc := stormSvc(newFakeHexRepo(), &fakeMontages{}, &fakeWeather{})
	if _, err := svc.StormChoices(context.Background(), "camp-1", "map-1", actorScribe, StormViewer{Role: permissions.RoleScribe}); !isForbidden(err) {
		t.Errorf("a scribe: want 403, got %v", err)
	}
	got, err := svc.StormChoices(context.Background(), "camp-1", "map-1", actorDM, viewDM)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Tests) != 1 || got.Tests[0].Note != "Lastwell" || len(got.Regions) != 1 {
		t.Errorf("got %+v", got)
	}
}

func samePtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
