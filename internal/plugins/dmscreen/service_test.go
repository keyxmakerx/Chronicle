package dmscreen

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"

	"github.com/keyxmakerx/chronicle/internal/systems"
)

type fakeSystem struct {
	m     *systems.SystemManifest
	items []systems.ReferenceItem
}

func (f fakeSystem) Info() *systems.SystemManifest                { return f.m }
func (f fakeSystem) DataProvider() systems.DataProvider           { return f }
func (f fakeSystem) TooltipRenderer() systems.TooltipRenderer     { return nil }
func (f fakeSystem) List(string) ([]systems.ReferenceItem, error) { return f.items, nil }
func (f fakeSystem) Get(string, string) (*systems.ReferenceItem, error) {
	return nil, errors.New("unused")
}
func (f fakeSystem) Search(string) ([]systems.ReferenceItem, error) { return nil, nil }
func (f fakeSystem) Categories() []string                           { return nil }

type fakeSystemSource struct{ sys systems.System }

func (f fakeSystemSource) EnabledSystem(context.Context, string) systems.System { return f.sys }

type fakeParty struct {
	heroes []Hero
	err    error
}

func (f fakeParty) Heroes(context.Context, string, Viewer) ([]Hero, error) { return f.heroes, f.err }

type fakeDowntime struct {
	open, ok bool
	pending  int
	err      error
}

func (f fakeDowntime) Downtime(context.Context, string, Viewer) (bool, int, bool, error) {
	return f.open, f.pending, f.ok, f.err
}

func (f fakeDowntime) SetDowntime(_ context.Context, _ string, _ Viewer, open bool) (int, int, error) {
	if f.err != nil {
		return 0, 0, f.err
	}
	if open {
		return f.pending, 0, nil
	}
	return 0, 0, nil
}

type fakeFoundry struct {
	last      *time.Time
	connected bool
}

func (f fakeFoundry) FoundryPresence(string) (*time.Time, bool) { return f.last, f.connected }

type fakeHidden struct {
	more     bool
	revealed string
	hidden   string
}

func (f *fakeHidden) HiddenCharacters(context.Context, string, Viewer, int) ([]Hidden, bool, error) {
	return []Hidden{{ID: "e1", Name: "Captain Vosk"}}, f.more, nil
}
func (f *fakeHidden) Reveal(_ context.Context, id, _ string) (string, error) {
	f.revealed = id
	return "Captain Vosk", nil
}
func (f *fakeHidden) Hide(_ context.Context, id, _ string) (string, error) {
	f.hidden = id
	return "Captain Vosk", nil
}

var drawSteel = &systems.SystemManifest{
	Name: "Draw Steel",
	DMScreen: &systems.DMScreenDef{
		Party: []systems.DMScreenMeter{
			{Label: "Stamina", Current: "stamina_current", Max: "stamina_max", WarnBelow: 0.5},
			{Label: "Recoveries", Current: "recoveries", Max: "recoveries_max"},
			{LabelField: "heroic_resource_name", Current: "heroic_resource_current"},
		},
		HeroSubtitle:   "class",
		HeroConditions: "conditions_json",
		Conditions:     &systems.DMScreenConditions{Category: "rules-glossary", Property: "category", Value: "condition"},
	},
}

func TestBuild_Roles(t *testing.T) {
	svc := NewService(Sources{})
	tests := []struct {
		name    string
		role    int
		wantErr bool
	}{
		{"player refused", 1, true},
		{"scribe refused", 2, true},
		{"owner allowed", 3, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.Build(context.Background(), "c1", Viewer{UserID: "u", Role: tt.role})
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if _, err := svc.Reveal(context.Background(), "e1", "c1", Viewer{Role: tt.role}); tt.wantErr && err == nil {
				t.Fatal("Reveal should refuse anyone but the owner and Co-DMs")
			}
		})
	}
}

// drawerMount stands in for homebrew's drawer content.
type drawerMount struct {
	asked    string
	canPlace bool
}

func (d *drawerMount) DrawerMount(campaignID string, canPlace bool) templ.Component {
	d.asked, d.canPlace = campaignID, canPlace
	return templ.Raw("drawer")
}

func TestBuild_HomebrewOwnerOnly(t *testing.T) {
	d := &drawerMount{}
	svc := NewService(Sources{Homebrew: d})
	owner, err := svc.Build(context.Background(), "c1", Viewer{UserID: "u", Role: 3})
	if err != nil {
		t.Fatal(err)
	}
	if owner.Homebrew == nil || d.asked != "c1" {
		t.Errorf("owner drawer = %v, asked for %q", owner.Homebrew, d.asked)
	}
	// Placing a Trackers block changes a page layout: the owner's, not a co-DM's.
	for _, tt := range []struct {
		name    string
		layouts bool
	}{{"co-DM", false}, {"owner", true}} {
		if _, err := svc.Build(context.Background(), "c1", Viewer{UserID: "u", Role: 3, Layouts: tt.layouts}); err != nil {
			t.Fatal(err)
		}
		if d.canPlace != tt.layouts {
			t.Errorf("%s: canPlace = %v, want %v", tt.name, d.canPlace, tt.layouts)
		}
	}
	if none, _ := NewService(Sources{}).Build(context.Background(), "c1", Viewer{UserID: "u", Role: 3}); none.Homebrew != nil {
		t.Error("no source should mean no drawer")
	}
}

// fightMount stands in for the encounter tracker.
type fightMount struct {
	asked      string
	conditions []string
	ready      int
	readyErr   error
}

func (f *fightMount) ReadyCount(context.Context, string, Viewer) (int, error) {
	return f.ready, f.readyErr
}

func (f *fightMount) FightMount(campaignID string, conditions []string) templ.Component {
	f.asked, f.conditions = campaignID, conditions
	return templ.Raw("fight")
}

func TestBuild_FightWithConditionNames(t *testing.T) {
	f := &fightMount{}
	items := []systems.ReferenceItem{
		{Name: "Slowed", Properties: map[string]any{"category": "condition"}},
		{Name: "Bleeding", Properties: map[string]any{"category": "condition"}},
	}
	svc := NewService(Sources{Fight: f, System: fakeSystemSource{sys: fakeSystem{m: drawSteel, items: items}}})
	owner, err := svc.Build(context.Background(), "c1", Viewer{UserID: "u", Role: 3})
	if err != nil {
		t.Fatal(err)
	}
	if owner.Fight == nil || f.asked != "c1" || strings.Join(f.conditions, ",") != "Bleeding,Slowed" {
		t.Errorf("owner fight = %v, asked for %q with %v", owner.Fight, f.asked, f.conditions)
	}
	if none, _ := NewService(Sources{}).Build(context.Background(), "c1", Viewer{UserID: "u", Role: 3}); none.Fight != nil {
		t.Error("no source should mean no Fight tab")
	}
}

func TestBuild_FightReadyCountFeedsItsLine(t *testing.T) {
	ctx := context.Background()
	v, err := NewService(Sources{Fight: &fightMount{ready: 3}}).Build(ctx, "c1", Viewer{UserID: "u", Role: 3})
	if err != nil || !v.FightCounted || v.FightReady != 3 {
		t.Fatalf("view = %+v, err %v", v, err)
	}
	// A count that cannot be read leaves the line plain, never a guess.
	v, err = NewService(Sources{Fight: &fightMount{readyErr: errors.New("db down")}}).Build(ctx, "c1", Viewer{UserID: "u", Role: 3})
	if err != nil || v.FightCounted || v.Fight == nil {
		t.Fatalf("a failed count must not drop the tab: %+v, err %v", v, err)
	}
}

func TestBuild_DowntimeOwnerOnlyToggle(t *testing.T) {
	tests := []struct {
		name       string
		role       int
		src        fakeDowntime
		wantNil    bool
		wantToggle bool
	}{
		{"owner can toggle", 3, fakeDowntime{open: true, ok: true, pending: 2}, false, true},
		{"no armory hides it", 3, fakeDowntime{ok: false}, true, false},
		{"error hides it", 3, fakeDowntime{ok: true, err: errors.New("db down")}, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := NewService(Sources{Downtime: tt.src}).Build(context.Background(), "c1", Viewer{Role: tt.role})
			if err != nil {
				t.Fatal(err)
			}
			if (v.Downtime == nil) != tt.wantNil {
				t.Fatalf("Downtime = %+v, wantNil %v", v.Downtime, tt.wantNil)
			}
			if v.Downtime != nil && v.Downtime.CanToggle != tt.wantToggle {
				t.Fatalf("CanToggle = %v, want %v", v.Downtime.CanToggle, tt.wantToggle)
			}
		})
	}
}

func TestBuild_PartyMeters(t *testing.T) {
	heroes := []Hero{
		{ID: "a", Name: "Aria", Fields: map[string]any{
			"stamina_current": float64(34), "stamina_max": "42",
			"recoveries": "6", "recoveries_max": float64(8),
			"heroic_resource_name": "Focus", "heroic_resource_current": float64(3),
			"class": "Tactician", "conditions_json": `["bleeding",{"name":"slowed"}]`,
		}},
		{ID: "b", Name: "Bren", Fields: map[string]any{"stamina_current": "11", "stamina_max": "39"}},
	}
	tests := []struct {
		name       string
		sys        systems.System
		wantFilled bool
		wantMeters []int
	}{
		{"draw steel declares meters", fakeSystem{m: drawSteel}, true, []int{3, 1}},
		{"system without dm_screen", fakeSystem{m: &systems.SystemManifest{Name: "Plain"}}, false, []int{0, 0}},
		{"no system", nil, false, []int{0, 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := Sources{Party: fakeParty{heroes: heroes}}
			if tt.sys != nil {
				src.System = fakeSystemSource{sys: tt.sys}
			}
			v, err := NewService(src).Build(context.Background(), "c1", Viewer{Role: 3})
			if err != nil {
				t.Fatal(err)
			}
			if v.PartyFilled != tt.wantFilled {
				t.Fatalf("PartyFilled = %v", v.PartyFilled)
			}
			for i, n := range tt.wantMeters {
				if got := len(v.Party[i].Meters); got != n {
					t.Fatalf("hero %d meters = %d, want %d", i, got, n)
				}
			}
			if tt.wantFilled {
				a := v.Party[0]
				if a.Subtitle != "Tactician" || strings.Join(a.Conditions, ",") != "Bleeding,Slowed" {
					t.Fatalf("Aria subtitle=%q conditions=%v", a.Subtitle, a.Conditions)
				}
				if v.Party[1].Subtitle != "" || v.Party[1].Conditions != nil {
					t.Fatalf("Bren has no class or conditions, got %+v", v.Party[1])
				}
			}
		})
	}
}

func TestBuildMeters(t *testing.T) {
	defs := drawSteel.DMScreen.Party
	got := buildMeters(defs, map[string]any{
		"stamina_current": "11", "stamina_max": float64(39),
		"heroic_resource_name": "Ferocity", "heroic_resource_current": float64(5),
		"recoveries": []any{"not", "a", "number"},
	})
	if len(got) != 2 {
		t.Fatalf("got %d meters, want 2 (list-valued recoveries skipped): %+v", len(got), got)
	}
	st := got[0]
	if !st.HasMax || st.Percent != 28 || !st.Low || st.Current != "11" || st.Max != "39" {
		t.Fatalf("stamina meter wrong: %+v", st)
	}
	if got[1].Label != "Ferocity" || got[1].HasMax || got[1].Current != "5" {
		t.Fatalf("resource meter wrong: %+v", got[1])
	}
	// Current above max clamps the bar instead of overflowing it.
	over := buildMeters(defs[:1], map[string]any{"stamina_current": "50", "stamina_max": "40"})
	if over[0].Percent != 100 || over[0].Low {
		t.Fatalf("overfull meter wrong: %+v", over[0])
	}
}

func TestPickConditions(t *testing.T) {
	items := []systems.ReferenceItem{
		{Name: "Slowed", Properties: map[string]any{"category": "condition"}, Description: "Your speed is 2 unless {@condition dazed|you are dazed}."},
		{Name: "Bleeding", Properties: map[string]any{"category": "condition"}, Summary: "<b>Lose</b> stamina when you {@action act}."},
		{Name: "Shift", Properties: map[string]any{"category": "movement"}, Description: "Move without provoking."},
	}
	got := pickConditions(items, drawSteel.DMScreen.Conditions)
	// Also adds named entries filed under another category value.
	winded := append(items, systems.ReferenceItem{ID: "winded", Name: "Winded", Properties: map[string]any{"category": "combat"}, Summary: "At half Stamina or less."})
	withAlso := pickConditions(winded, &systems.DMScreenConditions{Category: "x", Property: "category", Value: "condition", Also: []string{"winded"}})
	if len(withAlso) != 3 || withAlso[2].Name != "Winded" {
		t.Fatalf("also entry missing: %+v", withAlso)
	}
	if len(got) != 2 || got[0].Name != "Bleeding" || got[1].Name != "Slowed" {
		t.Fatalf("got %+v", got)
	}
	if got[0].Text != "Lose stamina when you act." {
		t.Fatalf("markup not flattened: %q", got[0].Text)
	}
	if got[1].Text != "Your speed is 2 unless you are dazed." {
		t.Fatalf("display override not used: %q", got[1].Text)
	}
	all := pickConditions(items, &systems.DMScreenConditions{Category: "x"})
	if len(all) != 3 {
		t.Fatalf("no filter should keep all, got %d", len(all))
	}
}

func TestBuild_FoundryAndFailures(t *testing.T) {
	src := Sources{
		Foundry: fakeFoundry{},
		Party:   fakeParty{err: errors.New("boom")},
		Hidden:  &fakeHidden{},
	}
	v, err := NewService(src).Build(context.Background(), "c1", Viewer{Role: 3})
	if err != nil {
		t.Fatalf("a failing source must not fail the screen: %v", err)
	}
	if !v.Foundry.NeverSeen || v.Foundry.Connected {
		t.Fatalf("Foundry = %+v", v.Foundry)
	}
	if len(v.Party) != 0 || len(v.Hidden) != 1 {
		t.Fatalf("party %d hidden %d", len(v.Party), len(v.Hidden))
	}
}

func TestReveal(t *testing.T) {
	h := &fakeHidden{}
	name, err := NewService(Sources{Hidden: h}).Reveal(context.Background(), "e1", "c1", Viewer{Role: 3})
	if err != nil || name != "Captain Vosk" || h.revealed != "e1" {
		t.Fatalf("name %q err %v revealed %q", name, err, h.revealed)
	}
	if _, err := NewService(Sources{Hidden: h}).Reveal(context.Background(), "", "c1", Viewer{Role: 3}); err == nil {
		t.Fatal("empty id should fail")
	}
}

// Undo is the DM team's: a scribe who can open the screen can't hide a page
// again, and nothing is hidden for a refused or empty request.
func TestUndoReveal(t *testing.T) {
	tests := []struct {
		name    string
		id      string
		role    int
		wantErr bool
	}{
		{"owner or co-DM hides again", "e1", 3, false},
		{"scribe is refused", "e1", 2, true},
		{"player is refused", "e1", 1, true},
		{"empty id is refused", "", 3, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &fakeHidden{}
			name, err := NewService(Sources{Hidden: h}).UndoReveal(context.Background(), tt.id, "c1", Viewer{Role: tt.role})
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr && h.hidden != "" {
				t.Fatalf("a refused undo hid %q", h.hidden)
			}
			if !tt.wantErr && (name != "Captain Vosk" || h.hidden != "e1") {
				t.Fatalf("name %q hidden %q", name, h.hidden)
			}
		})
	}
}

func TestHeroConditions(t *testing.T) {
	many := make([]any, 20)
	for i := range many {
		many[i] = "dazed"
	}
	tests := []struct {
		name string
		raw  any
		want string
	}{
		{"json list of ids", `["frightened","dazed-1"]`, "Frightened|Dazed 1"},
		{"foundry objects", []any{map[string]any{"name": "grabbed"}, map[string]any{"severity": "x"}}, "Grabbed"},
		{"comma string", "Prone, taunted ,", "Prone|Taunted"},
		{"broken json", `["bleeding"`, ""},
		{"empty", "", ""},
		{"number", float64(3), ""},
		{"nil", nil, ""},
		{"capped", many, strings.TrimSuffix(strings.Repeat("Dazed|", maxHeroConditions), "|")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := strings.Join(heroConditions(tt.raw), "|"); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSetDowntime(t *testing.T) {
	tests := []struct {
		name    string
		src     Sources
		role    int
		open    bool
		wantErr bool
		want    DowntimeResult
	}{
		{"owner opens and waiting requests apply", Sources{Downtime: fakeDowntime{ok: true, pending: 2}}, 3, true, false, DowntimeResult{Open: true, Applied: 2}},
		{"owner closes", Sources{Downtime: fakeDowntime{ok: true}}, 3, false, false, DowntimeResult{}},
		{"scribe refused", Sources{Downtime: fakeDowntime{ok: true}}, 2, true, true, DowntimeResult{}},
		{"no armory", Sources{}, 3, true, true, DowntimeResult{}},
		{"armory error passes through", Sources{Downtime: fakeDowntime{err: errors.New("boom")}}, 3, true, true, DowntimeResult{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewService(tt.src).SetDowntime(context.Background(), "c1", Viewer{Role: tt.role}, tt.open)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestBuild_HiddenMore(t *testing.T) {
	for _, more := range []bool{false, true} {
		v, err := NewService(Sources{Hidden: &fakeHidden{more: more}}).Build(context.Background(), "c1", Viewer{Role: 3})
		if err != nil {
			t.Fatal(err)
		}
		if v.HiddenMore != more {
			t.Errorf("HiddenMore = %v, want %v", v.HiddenMore, more)
		}
	}
}

// decksSource is a DecksSource that answers as set and counts its calls.
type decksSource struct {
	ok    bool
	err   error
	calls int
}

func (d *decksSource) DecksSection(_ context.Context, _ string, _ Viewer) (templ.Component, string, bool, error) {
	d.calls++
	if d.err != nil || !d.ok {
		return nil, "", false, d.err
	}
	return templ.Raw(`<div data-dkd-screen></div>`), "3 decks · 2 drawn", true, nil
}

func TestBuild_CardDecksSection(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name     string
		src      *decksSource
		viewer   Viewer
		want     bool
		wantCall bool
	}{
		{"the owner gets it with the add-on on", &decksSource{ok: true}, Viewer{UserID: "u", Role: 3}, true, true},
		{"the add-on off leaves it out", &decksSource{ok: false}, Viewer{UserID: "u", Role: 3}, false, true},
		{"a failing source leaves it out without failing the screen", &decksSource{err: errors.New("db down")}, Viewer{UserID: "u", Role: 3}, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := NewService(Sources{Decks: tt.src}).Build(ctx, "c1", tt.viewer)
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			if got := v.Decks != nil; got != tt.want {
				t.Errorf("section present = %v, want %v", got, tt.want)
			}
			if tt.want && v.DecksSummary != "3 decks · 2 drawn" {
				t.Errorf("summary = %q", v.DecksSummary)
			}
			if got := tt.src.calls > 0; got != tt.wantCall {
				t.Errorf("source asked = %v, want %v", got, tt.wantCall)
			}
		})
	}
	if none, _ := NewService(Sources{}).Build(ctx, "c1", Viewer{UserID: "u", Role: 3}); none.Decks != nil {
		t.Error("no source should mean no section")
	}
	// The screen is not built for a Scribe at all, so the decks are never asked.
	scribe := &decksSource{ok: true}
	if _, err := NewService(Sources{Decks: scribe}).Build(ctx, "c1", Viewer{UserID: "u", Role: 2}); err == nil || scribe.calls != 0 {
		t.Errorf("a Scribe: err %v, source asked %d times", err, scribe.calls)
	}
}

// Marks count up from 0, so a fresh hero is not low and a nearly full row is.
func TestBuildMetersCountsUp(t *testing.T) {
	defs := []systems.DMScreenMeter{{Label: "Wounds", Current: "w", Max: "wm", WarnBelow: 0.5, CountsUp: true}}
	for marked, low := range map[string]bool{"0": false, "3": false, "4": true, "6": true} {
		got := buildMeters(defs, map[string]any{"w": marked, "wm": "6"})
		if len(got) != 1 || got[0].Low != low || got[0].Current != marked {
			t.Errorf("%s of 6 marked = %+v, want low %v", marked, got, low)
		}
	}
}
