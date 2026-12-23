package calendar

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// generatedSkies is what the browser's generator wrote for a made-up
// calendar, with the payload it gives the same event now.
func generatedSkies(t *testing.T, path string) []generatedSky {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []generatedSky
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	for i := range out {
		if string(out[i].Raw) == "null" {
			continue
		}
		p, err := ParseSkyEventPayload(string(out[i].Raw))
		if err != nil || p == nil {
			t.Fatalf("the calendar refuses the generator's own %s: %v", out[i].Raw, err)
		}
		out[i].Want = p
	}
	return out
}

type generatedSky struct {
	Name, Description string
	Moons             int
	Raw               json.RawMessage  `json:"want"`
	Want              *SkyEventPayload `json:"-"`
}

var skyTestMoons = []Moon{
	{ID: 11, Name: "Umbra", CycleDays: 28}, {ID: 12, Name: "Sanguin'mor", CycleDays: 24}, {ID: 13, Name: "Old Pale", CycleDays: 31.5},
}

// The words of every kind of generated sky event lead back to the kind of
// sky, the moons and the direction the generator gives it today.
func TestSkyFromWordsMatchesTheGenerator(t *testing.T) {
	for _, g := range generatedSkies(t, "testdata/generated_skies.json") {
		t.Run(g.Name, func(t *testing.T) {
			w := skyFromWords(g.Description)
			if g.Want == nil {
				if w != nil {
					t.Fatalf("%q: got a %s, want nothing to draw", g.Description, w.sky.Type)
				}
				return
			}
			if w == nil {
				t.Fatalf("%q was not recognised", g.Description)
			}
			got := w.payload(g.Name, skyTestMoons[:g.Moons])
			if got == nil {
				t.Fatalf("%q: no moon found", g.Description)
			}
			if err := got.Validate(); err != nil {
				t.Fatal(err)
			}
			if got.Type != g.Want.Type || got.Subtype != g.Want.Subtype {
				t.Fatalf("%q: got %s %s, want %s %s", g.Description, got.Type, got.Subtype, g.Want.Type, g.Want.Subtype)
			}
			if g.Want.Type != SkyDarkNight && !reflect.DeepEqual(got.Moons, g.Want.Moons) {
				t.Errorf("%q: moons %v, want %v", g.Description, got.Moons, g.Want.Moons)
			}
			// These sentences leave the exact direction out, so a likely one stands in.
			unsaid := oneOf(g.Want.Type, []string{SkyStarFall, SkyComet, SkyArcaneAurora})
			if !unsaid && !reflect.DeepEqual(got.Direction, g.Want.Direction) {
				t.Errorf("%q: direction %v, want %v", g.Description, got.Direction, g.Want.Direction)
			}
		})
	}
}

type fakeSkyStore struct {
	events []PlainSkyEvent
	saved  map[string]string
}

func (f *fakeSkyStore) EachPlainEvent(_ context.Context, fn func(PlainSkyEvent)) error {
	for _, e := range f.events {
		fn(e)
	}
	return nil
}
func (f *fakeSkyStore) GetMoons(context.Context, string) ([]Moon, error) { return skyTestMoons, nil }
func (f *fakeSkyStore) SetPayload(_ context.Context, id string, _ *string, p string) (bool, error) {
	f.saved[id] = p
	return true, nil
}

type fakeSkyOnce map[string]string

func (f fakeSkyOnce) Get(_ context.Context, k string) (string, error) {
	if v, ok := f[k]; ok {
		return v, nil
	}
	return "", apperror.NewNotFound("no setting")
}
func (f fakeSkyOnce) Set(_ context.Context, k, v string) error { f[k] = v; return nil }

func TestDrawGeneratedSkies(t *testing.T) {
	mark := `{"type":"generated","lane":"sky","sig":"abc"}`
	blood := "Umbra turns copper-red for an hour around midnight; anyone awake can see it."
	store := &fakeSkyStore{saved: map[string]string{}, events: []PlainSkyEvent{
		{ID: "blood", Name: "Umbra turns to blood", Description: blood},
		{ID: "marked", Name: "Umbra turns to blood", Description: blood, Payload: &mark},
		{ID: "reworded", Name: "Umbra turns to blood", Description: "The cult gathers under the red moon."},
		{ID: "no-such-moon", Name: "x", Description: "Selune turns copper-red for an hour before dawn; anyone awake can see it."},
	}}
	once := fakeSkyOnce{}
	n, err := DrawGeneratedSkies(context.Background(), store, once)
	if err != nil || n != 2 {
		t.Fatalf("got %d, %v; want 2 drawn", n, err)
	}
	want := map[string]string{
		"blood":  `{"type":"blood","moons":[11]}`,
		"marked": `{"type":"blood","moons":[11],"generated":{"lane":"sky","sig":"abc"}}`,
	}
	if !reflect.DeepEqual(store.saved, want) {
		t.Errorf("saved %v, want %v", store.saved, want)
	}
	for id, p := range store.saved {
		if got, err := ParseSkyEventPayload(p); err != nil || got == nil {
			t.Errorf("%s: the calendar would refuse its own %s: %v", id, p, err)
		}
	}
	store.saved = map[string]string{}
	if n, err := DrawGeneratedSkies(context.Background(), store, once); err != nil || n != 0 || len(store.saved) != 0 {
		t.Errorf("a second boot drew %d (%v), want none", n, err)
	}
}

func TestEventPlainText(t *testing.T) {
	rich := "<p>Umbra turns copper-red for an hour\n around midnight; anyone awake can see it.</p>"
	plain := "x"
	if got := eventPlainText(&plain, &rich); skyFromWords(got) == nil {
		t.Errorf("%q was not recognised", got)
	}
}
