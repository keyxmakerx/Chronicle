package calendarai

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
)

// fakeMarks records the moon mark writes a block makes.
type fakeMarks struct {
	modes []string
	names []map[string]string
	puts  []calendar.MoonMark
	dels  []calendar.DayDate
	// modeErr makes SetMoonMode fail, as a storage error would.
	modeErr error
}

func (f *fakeMarks) SetMoonMode(_ context.Context, _, _ string, _ int, mode string, names map[string]string, _ permissions.Viewer) (*calendar.Moon, error) {
	if f.modeErr != nil {
		return nil, f.modeErr
	}
	f.modes, f.names = append(f.modes, mode), append(f.names, names)
	return &calendar.Moon{}, nil
}
func (f *fakeMarks) SetMoonMark(_ context.Context, _, _ string, _ int, k calendar.MoonMark, _ permissions.Viewer) (*calendar.Moon, error) {
	f.puts = append(f.puts, k)
	return &calendar.Moon{}, nil
}
func (f *fakeMarks) DeleteMoonMark(_ context.Context, _, _ string, _ int, d calendar.DayDate, _ permissions.Viewer) (*calendar.Moon, error) {
	f.dels = append(f.dels, d)
	return nil, apperror.NewNotFound("no mark on that day")
}

func TestMoonKind(t *testing.T) {
	mark := func(fields map[string]any) any { return fields }
	tests := []struct {
		name    string
		actor   Actor
		mode    string // the moon's mode before
		action  string
		fields  map[string]any
		wantErr string
		check   func(t *testing.T, f *fakeMarks)
	}{
		{"set by hand with marks", owner, calendar.MoonCycle, ActionUpdate, map[string]any{
			"moves": "by_hand", "words": map[string]any{"vanished": "Gone below"},
			"marks": []any{
				mark(map[string]any{"year": 1492, "month": "Hammer", "day": 3, "state": "Full"}),
				mark(map[string]any{"year": 1492, "month": 1, "day": 9, "state": "vanished", "players_see": true}),
				mark(map[string]any{"year": 1492, "month": 2, "day": 1, "remove": true}),
			}}, "", func(t *testing.T, f *fakeMarks) {
			if len(f.modes) != 1 || f.modes[0] != calendar.MoonManual || f.names[0]["vanished"] != "Gone below" {
				t.Errorf("mode %v names %v", f.modes, f.names)
			}
			if len(f.puts) != 2 || f.puts[0].State != calendar.MoonFull || f.puts[0].Month != 1 || !f.puts[1].Shown || f.puts[0].Shown {
				t.Errorf("puts %+v", f.puts)
			}
			// Removing a mark that is already gone is not an error.
			if len(f.dels) != 1 {
				t.Errorf("dels %v", f.dels)
			}
		}},
		{"words keep the mode", owner, calendar.MoonManual, ActionUpdate, map[string]any{"words": map[string]any{"full": "Bright"}}, "", func(t *testing.T, f *fakeMarks) {
			if len(f.modes) != 1 || f.modes[0] != calendar.MoonManual {
				t.Errorf("mode %v", f.modes)
			}
		}},
		{"marks on a cycling moon", owner, calendar.MoonCycle, ActionUpdate, map[string]any{"marks": []any{mark(map[string]any{"year": 1492, "month": 1, "day": 3, "state": "full"})}}, "add `moves: by_hand`", nil},
		{"unknown state", owner, calendar.MoonManual, ActionUpdate, map[string]any{"marks": []any{mark(map[string]any{"year": 1492, "month": 1, "day": 3, "state": "gibbous"})}}, "state is full", nil},
		{"unknown mark key", owner, calendar.MoonManual, ActionUpdate, map[string]any{"marks": []any{mark(map[string]any{"year": 1492, "month": 1, "day": 3, "state": "full", "shown": true})}}, "not a mark key", nil},
		{"a day twice", owner, calendar.MoonManual, ActionUpdate, map[string]any{"marks": []any{
			mark(map[string]any{"year": 1492, "month": 1, "day": 3, "state": "full"}), mark(map[string]any{"year": 1492, "month": 1, "day": 3, "state": "dark"})}}, "listed twice", nil},
		{"unknown word state", owner, calendar.MoonManual, ActionUpdate, map[string]any{"words": map[string]any{"gibbous": "x"}}, "not a state", nil},
		{"bad moves", owner, calendar.MoonManual, ActionUpdate, map[string]any{"moves": "sideways"}, "by_hand", nil},
		{"nothing to do", owner, calendar.MoonManual, ActionUpdate, map[string]any{}, "say what to change", nil},
		{"create", owner, calendar.MoonManual, ActionCreate, map[string]any{"moves": "by_hand"}, "only takes action: update", nil},
		{"player", player, calendar.MoonManual, ActionUpdate, map[string]any{"moves": "cycle"}, "owner or a co-DM", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newCal()
			c.cal.Moons = []calendar.Moon{{ID: 7, Name: "Umbra", CycleDays: 30, PhaseMode: tt.mode}}
			f := &fakeMarks{}
			k := MoonKind{Cal: c, Marks: f}
			r := rec("moon", tt.action, "umbra", tt.fields, "")
			p := k.Plan(context.Background(), camp, tt.actor, r)
			if tt.wantErr != "" {
				if !strings.Contains(p.Error, tt.wantErr) {
					t.Fatalf("plan error %q, want %q", p.Error, tt.wantErr)
				}
				return
			}
			if p.Error != "" {
				t.Fatalf("plan: %s", p.Error)
			}
			if err := k.Apply(context.Background(), camp, tt.actor, r); err != nil {
				t.Fatal(err)
			}
			tt.check(t, f)
		})
	}
}

func TestMoonKindRefusesRealWorld(t *testing.T) {
	c := newCal()
	c.cal.Mode = calendar.ModeRealLife
	c.cal.Moons = []calendar.Moon{{ID: 1, Name: "Moon", CycleDays: 29.5}}
	k := MoonKind{Cal: c, Marks: &fakeMarks{}}
	if p := k.Plan(context.Background(), camp, owner, rec("moon", ActionUpdate, "Moon", map[string]any{"moves": "by_hand"}, "")); !strings.Contains(p.Error, "real Moon") {
		t.Fatalf("plan error %q", p.Error)
	}
}

// fakeReveals records the reveal writes a moon block makes.
type fakeReveals struct {
	added   []calendar.MoonReveal
	removed []int
}

func (f *fakeReveals) AddMoonReveal(_ context.Context, _, _ string, _ int, r calendar.MoonReveal, _ permissions.Viewer) (*calendar.Moon, error) {
	f.added = append(f.added, r)
	return &calendar.Moon{}, nil
}
func (f *fakeReveals) RemoveMoonReveal(_ context.Context, _, _ string, _, id int, _ permissions.Viewer) (*calendar.Moon, error) {
	f.removed = append(f.removed, id)
	return &calendar.Moon{}, nil
}

func TestMoonKindReveals(t *testing.T) {
	day := func(d int) *calendar.DayDate { return &calendar.DayDate{Year: 1492, Month: 1, Day: d} }
	existing := []calendar.MoonReveal{
		{ID: 11, Kind: calendar.RevealDays, Start: day(3), End: day(5)},
		{ID: 12, Kind: calendar.RevealEvent, EventID: func() *string { s := "ev-1"; return &s }()},
	}
	item := func(m map[string]any) any { return m }
	tests := []struct {
		name        string
		actor       Actor
		fields      map[string]any
		wantErr     string
		wantAdded   int
		wantRemoved []int
	}{
		{"a day and a range", owner, map[string]any{"reveals": []any{
			item(map[string]any{"year": 1492, "month": "Hammer", "day": 9}),
			item(map[string]any{"year": 1492, "month": 1, "day": 20, "end_year": 1492, "end_month": "Alturiak", "end_day": 2})}}, "", 2, nil},
		{"an event by name", owner, map[string]any{"reveals": []any{item(map[string]any{"event": "the eclipse"})}}, "", 1, nil},
		{"remove by days and by event", owner, map[string]any{"reveals": []any{
			item(map[string]any{"year": 1492, "month": 1, "day": 3, "end_year": 1492, "end_month": 1, "end_day": 5, "remove": true}),
			item(map[string]any{"event": "Umbra turns to blood", "remove": true})}}, "", 0, []int{11, 12}},
		{"one already there is kept", owner, map[string]any{"reveals": []any{
			item(map[string]any{"year": 1492, "month": 1, "day": 3, "end_year": 1492, "end_month": 1, "end_day": 5})}}, "", 0, nil},
		{"removing one that is gone", owner, map[string]any{"reveals": []any{item(map[string]any{"year": 1492, "month": 1, "day": 30, "remove": true})}}, "", 0, nil},
		{"missing event", owner, map[string]any{"reveals": []any{item(map[string]any{"event": "Nothing"})}}, "no event called", 0, nil},
		{"ambiguous event", owner, map[string]any{"reveals": []any{item(map[string]any{"event": "Twin"})}}, "more than one event", 0, nil},
		{"end before start", owner, map[string]any{"reveals": []any{item(map[string]any{"year": 1492, "month": 1, "day": 9, "end_year": 1492, "end_month": 1, "end_day": 2})}}, "cannot end before", 0, nil},
		{"not a day of the month", owner, map[string]any{"reveals": []any{item(map[string]any{"year": 1492, "month": 1, "day": 31})}}, "no day 31", 0, nil},
		{"days and event", owner, map[string]any{"reveals": []any{item(map[string]any{"year": 1492, "month": 1, "day": 3, "event": "Twin"})}}, "either days or an event", 0, nil},
		{"unknown key", owner, map[string]any{"reveals": []any{item(map[string]any{"year": 1492, "month": 1, "day": 3, "shown": true})}}, "not a reveal key", 0, nil},
		{"listed twice", owner, map[string]any{"reveals": []any{
			item(map[string]any{"year": 1492, "month": 1, "day": 9}), item(map[string]any{"year": 1492, "month": 1, "day": 9})}}, "listed twice", 0, nil},
		{"not a list", owner, map[string]any{"reveals": "always"}, "reveals is a list", 0, nil},
		{"player", player, map[string]any{"reveals": []any{item(map[string]any{"year": 1492, "month": 1, "day": 9})}}, "owner or a co-DM", 0, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newCal()
			c.stored = []calendar.Event{
				{ID: "ev-1", Name: "Umbra turns to blood"}, {ID: "ev-2", Name: "Twin"}, {ID: "ev-3", Name: "twin"}, {ID: "ev-4", Name: "The Eclipse"},
			}
			c.cal.Moons = []calendar.Moon{{ID: 7, Name: "Umbra", CycleDays: 30, HiddenFromPlayers: true, Reveals: existing}}
			f := &fakeReveals{}
			k := MoonKind{Cal: c, Reveals: f}
			r := rec("moon", ActionUpdate, "Umbra", tt.fields, "")
			p := k.Plan(context.Background(), camp, tt.actor, r)
			if tt.wantErr != "" {
				if !strings.Contains(p.Error, tt.wantErr) {
					t.Fatalf("plan error %q, want %q", p.Error, tt.wantErr)
				}
				return
			}
			if p.Error != "" {
				t.Fatalf("plan: %s", p.Error)
			}
			if err := k.Apply(context.Background(), camp, tt.actor, r); err != nil {
				t.Fatal(err)
			}
			if len(f.added) != tt.wantAdded || len(f.removed) != len(tt.wantRemoved) {
				t.Fatalf("added %+v removed %v", f.added, f.removed)
			}
			for i, id := range tt.wantRemoved {
				if f.removed[i] != id {
					t.Errorf("removed %v, want %v", f.removed, tt.wantRemoved)
				}
			}
			if tt.name == "an event by name" && (f.added[0].Kind != calendar.RevealEvent || *f.added[0].EventID != "ev-4") {
				t.Errorf("event reveal %+v is not by the event's id", f.added[0])
			}
		})
	}
}

func TestMoonKindRevealsNeedService(t *testing.T) {
	c := newCal()
	c.cal.Moons = []calendar.Moon{{ID: 7, Name: "Umbra", CycleDays: 30}}
	k := MoonKind{Cal: c, Marks: &fakeMarks{}}
	p := k.Plan(context.Background(), camp, owner, rec("moon", ActionUpdate, "Umbra", map[string]any{"reveals": []any{}}, ""))
	if !strings.Contains(p.Error, "aren't available") {
		t.Fatalf("plan %+v", p)
	}
}

func TestMoonKindExportsReveals(t *testing.T) {
	c := newCal()
	ev := "ev-1"
	c.stored = []calendar.Event{{ID: ev, Name: "Umbra turns to blood"}}
	c.cal.Moons = []calendar.Moon{{ID: 7, Name: "Umbra", HiddenFromPlayers: true, Reveals: []calendar.MoonReveal{
		{Kind: calendar.RevealDays, Start: &calendar.DayDate{Year: 1492, Month: 1, Day: 3}},
		{Kind: calendar.RevealEvent, EventID: &ev}}}}
	out, _ := MoonKind{Cal: c, Reveals: &fakeReveals{}}.Export(context.Background(), camp, owner)
	for _, want := range []string{"name: \"Umbra\"", "reveals:", "{year: 1492, month: 1, day: 3, end_year: 1492, end_month: 1, end_day: 3}", "{event: \"Umbra turns to blood\"}"} {
		if !strings.Contains(out, want) {
			t.Errorf("export lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "moves:") {
		t.Errorf("a moon that follows its cycle was exported as set by hand:\n%s", out)
	}
}
