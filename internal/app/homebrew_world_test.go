package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/encounters"
	"github.com/keyxmakerx/chronicle/internal/plugins/homebrew"
)

// worldHomebrew records what the world sets off, in order.
type worldHomebrew struct {
	homebrew.Service
	marks []homebrew.RecipePart
	log   []string
	fail  bool
}

func (f *worldHomebrew) ShareBudget(ctx context.Context) context.Context { return ctx }

func (f *worldHomebrew) PartsOfKind(context.Context, string, homebrew.Viewer, string, ...string) ([]homebrew.RecipePart, error) {
	return f.marks, nil
}

func (f *worldHomebrew) Fire(_ context.Context, _ string, v homebrew.Viewer, e homebrew.Fired) error {
	if f.fail {
		return errors.New("the rule store is down")
	}
	if v.UserID != "the-owner" || !v.Director {
		f.log = append(f.log, "wrong viewer")
	}
	f.log = append(f.log, strings.TrimSpace(strings.Join([]string{e.Event, e.RecipeID, e.Part, e.Scope, occasionsOf(e)}, " ")))
	return nil
}

func occasionsOf(e homebrew.Fired) string {
	var out []string
	for _, o := range e.Occasions {
		out = append(out, strings.Join(append([]string{o.Key}, o.Also...), "+")+" "+string(o.Payload))
	}
	return strings.Join(out, " ")
}

func (f *worldHomebrew) EncounterEnded(_ context.Context, _ string, fight homebrew.Occasion, _ homebrew.Viewer) error {
	f.log = append(f.log, "released "+strings.Join(append([]string{fight.Key}, fight.Also...), "+"))
	return nil
}

type fakeStory struct{ story calendar.DayStory }

func (f fakeStory) Story(context.Context, string, string, calendar.DayDate, calendar.DayDate) (calendar.DayStory, error) {
	return f.story, nil
}
func (f fakeStory) RollingEvents(context.Context, string, string) ([]calendar.RollingEvent, error) {
	return nil, nil
}

func newWorld(hb *worldHomebrew, story calendar.DayStory) *homebrewWorld {
	return &homebrewWorld{homebrew: hb, story: fakeStory{story}, spawn: func(f func()) { f() },
		owner: func(context.Context, string) (string, error) { return "the-owner", nil }}
}

func TestWorldFiresTheDaysStory(t *testing.T) {
	hb := &worldHomebrew{}
	newWorld(hb, calendar.DayStory{CalendarID: "cal",
		Moons: []calendar.MoonChange{{Moon: "Umbra", State: "dark", Day: 4}, {Moon: "Umbra", State: "full", Day: 9}},
		Rolls: []calendar.RollCame{{Event: "Bloodnight", Result: "Red Tide", Day: 9}},
	}).DayMoved("camp", "cal", calendar.DayDate{}, calendar.DayDate{})
	want := `moon.changed    day:cal:4 {"moon":"Umbra","state":"dark"} day:cal:9 {"moon":"Umbra","state":"full"}
calendar.roll    day:cal:9 {"event":"Bloodnight","result":"Red Tide"}`
	if got := strings.Join(hb.log, "\n"); got != want {
		t.Errorf("fired:\n%s\nwant:\n%s", got, want)
	}
}

// A marked creature that was down dies on its own page and sets off only the
// recipe that marks it, before the rules waiting for the fight are let go.
func TestWorldFightOver(t *testing.T) {
	mark := func(recipe, key string, d creatureMark) homebrew.RecipePart {
		raw, _ := json.Marshal(d)
		return homebrew.RecipePart{RecipeID: recipe, Part: homebrew.Part{Key: key, Kind: "creature-mark", Data: raw}}
	}
	hb := &worldHomebrew{marks: []homebrew.RecipePart{
		mark("r1", "m", creatureMark{Marked: []string{"wolf", "bear", "risen"}, Variants: map[string]string{"risen": "risen-2"}}),
		mark("r2", "n", creatureMark{Marked: []string{"elk"}}),
	}}
	newWorld(hb, calendar.DayStory{}).FightOver("camp", encounters.EndedFight{Name: "Den", Key: "k1", Also: []string{"f1"}, Creatures: []encounters.EndedCreature{
		{EntityID: "wolf", Copies: 3, Down: 2}, {EntityID: "bear", Copies: 1}, {EntityID: "risen", Copies: 1, Down: 1}, {Name: "Nobody", Down: 1},
	}})
	if got := strings.Join(hb.log, "; "); got != "creature.dies r1 m wolf fight:k1:wolf+fight:f1:wolf {}; released fight:k1+fight:f1" {
		t.Errorf("fired %q", got)
	}
}

// A rule store that fails, or a second move while the first is at work, never
// reaches the calendar and never stops what comes next.
func TestWorldKeepsGoing(t *testing.T) {
	hb := &worldHomebrew{fail: true}
	w := newWorld(hb, calendar.DayStory{Moons: []calendar.MoonChange{{Moon: "Umbra", State: "dark"}}})
	w.DayMoved("camp", "cal", calendar.DayDate{}, calendar.DayDate{})
	hb.fail = false
	w.DayMoved("camp", "cal", calendar.DayDate{}, calendar.DayDate{})
	if len(hb.log) != 1 || w.busy {
		t.Errorf("log %q, busy %v", hb.log, w.busy)
	}
}
