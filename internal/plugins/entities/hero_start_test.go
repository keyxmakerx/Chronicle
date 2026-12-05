package entities

import (
	"context"
	"reflect"
	"testing"
)

type fakeHeroStart struct {
	gives map[string]any
	level int
	user  string
}

func (f *fakeHeroStart) StartingGives(_ context.Context, _, userID string, _ map[string]any, level int) map[string]any {
	f.level, f.user = level, userID
	return f.gives
}

// What a class gives outright lands on the new hero's fields, read as the
// person the hero is for, and with nothing wired the fields are untouched.
func TestAddHeroStart(t *testing.T) {
	fields := map[string]any{"class": "Stormcaller", "might": float64(2)}
	addHeroStart(context.Background(), nil, "c1", "u1", fields, 1)
	if !reflect.DeepEqual(fields, map[string]any{"class": "Stormcaller", "might": float64(2)}) {
		t.Errorf("fields changed with nothing wired: %v", fields)
	}
	start := &fakeHeroStart{gives: map[string]any{"might": float64(3), "features_json": `[{"name":"Storm Surge"}]`}}
	addHeroStart(context.Background(), start, "c1", "u1", fields, 3)
	want := map[string]any{"class": "Stormcaller", "might": float64(3), "features_json": `[{"name":"Storm Surge"}]`}
	if !reflect.DeepEqual(fields, want) {
		t.Errorf("fields = %v, want %v", fields, want)
	}
	if start.level != 3 || start.user != "u1" {
		t.Errorf("asked as %q at level %d", start.user, start.level)
	}
}
