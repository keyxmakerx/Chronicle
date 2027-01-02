package entities

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/changesource"
)

func lostKeys(cs []SheetFieldChange) (out []string) {
	for _, c := range cs {
		out = append(out, c.Key)
	}
	return out
}

func TestLostFields(t *testing.T) {
	vital := map[string]bool{"stamina_max": true}
	ch := func(k string, was, now any) SheetFieldChange { return SheetFieldChange{Key: k, Old: was, New: now} }
	cases := []struct {
		name    string
		kind    string
		changes []SheetFieldChange
		current map[string]any
		want    []string
	}{
		{"a vital number went to 0", "foundry", []SheetFieldChange{ch("stamina_max", 21.0, 0.0)}, map[string]any{"stamina_max": 0.0}, []string{"stamina_max"}},
		{"one cleared word is an edit", "foundry", []SheetFieldChange{ch("kit", "Sword", nil)}, nil, nil},
		{"three cleared at once are a loss", "foundry", []SheetFieldChange{ch("kit", "Sword", nil), ch("career", "Sailor", ""), ch("skills", []any{"Swim"}, []any{})}, map[string]any{"career": "", "skills": []any{}}, []string{"kit", "career", "skills"}},
		{"a maximum goes with what was lost", "foundry", []SheetFieldChange{ch("stamina_max", 21.0, 0.0), ch("recoveries_max", 8.0, 0.0)}, map[string]any{"stamina_max": 0.0, "recoveries_max": 0.0}, []string{"stamina_max", "recoveries_max"}},
		{"0 current Stamina is play", "foundry", []SheetFieldChange{ch("stamina_current", 4.0, 0.0)}, map[string]any{"stamina_current": 0.0}, nil},
		{"filled in since", "foundry", []SheetFieldChange{ch("stamina_max", 21.0, 0.0)}, map[string]any{"stamina_max": 24.0}, nil},
		{"a person did it", "web", []SheetFieldChange{ch("stamina_max", 21.0, nil)}, nil, nil},
	}
	for _, tc := range cases {
		got := lostFields(&SheetHistoryEntry{SourceKind: tc.kind, Changes: tc.changes}, tc.current, vital)
		if !reflect.DeepEqual(lostKeys(got), tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, lostKeys(got), tc.want)
		}
	}
}

func TestPutBackLostKeepsWhatChangedSince(t *testing.T) {
	store, w := &memSheetHistory{}, &recordingWriter{}
	s := NewSheetHistoryService(store, w)
	e := &Entity{ID: "sorrel", CampaignID: "c"}
	old := map[string]any{"stamina_max": 21.0, "level": 3.0, "class": "Null", "xp": 8.0}
	now := map[string]any{"stamina_max": 0.0, "class": "", "xp": 9.0}
	e.FieldsData = now
	if err := s.FieldsChanged(foundryCtx(), e, old, now); err != nil {
		t.Fatal(err)
	}
	vital := map[string]bool{"stamina_max": true}
	page := func(context.Context, string) (*Entity, error) { return e, nil }
	list, err := s.Emptied(context.Background(), "c", time.Now().Add(-time.Hour), vital, page)
	if err != nil || len(list) != 1 || !reflect.DeepEqual(lostKeys(list[0].Lost), []string{"class", "level", "stamina_max"}) {
		t.Fatalf("emptied: %+v, %v", list, err)
	}
	// Somebody types a level before the put-back.
	e.FieldsData = map[string]any{"stamina_max": 0.0, "class": "", "xp": 9.0, "level": 4.0}
	if _, err := s.PutBackLost(context.Background(), e, list[0].RowID, vital, "dm"); err != nil {
		t.Fatal(err)
	}
	if want := (map[string]any{"stamina_max": 21.0, "class": "Null"}); len(w.patches) != 1 || !reflect.DeepEqual(w.patches[0], want) {
		t.Errorf("wrote %v, want %v", w.patches, want)
	}
	if w.sources[0].Kind != changesource.KindWeb || w.sources[0].Label != SheetHistoryLabel {
		t.Errorf("source %+v", w.sources[0])
	}
	e.FieldsData = old
	if _, err := s.PutBackLost(context.Background(), e, list[0].RowID, vital, "dm"); err == nil {
		t.Error("put back twice")
	}
}
