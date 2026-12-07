package entities

import (
	"context"
	"reflect"
	"testing"
)

func TestEnsureStanceFields(t *testing.T) {
	custom := FieldDefinition{Key: "stance", Label: "Attitude", Type: "select", Options: []string{"Kind", "Cruel"}}
	tests := []struct {
		name      string
		types     map[int]*EntityType
		wantKeys  map[int][]string // type id -> field keys after the sweep
		wantWrote []int
		wantN     int
	}{
		{
			name: "adds both fields to a character category and keeps its own section",
			types: map[int]*EntityType{
				1: {ID: 1, CampaignID: "a", Slug: "character", Name: "Character", NamePlural: "Characters", Icon: "fa-user", Color: "#3b82f6", Fields: []FieldDefinition{{Key: "title", Label: "Title", Type: "text", Section: "Who"}}},
			},
			wantKeys:  map[int][]string{1: {"title", "stance", "stance_truth"}},
			wantWrote: []int{1},
			wantN:     1,
		},
		{
			name: "matches a system character category by preset category",
			types: map[int]*EntityType{
				1: {ID: 1, CampaignID: "a", Slug: "hero", Name: "Hero", NamePlural: "Heroes", Icon: "fa-user", Color: "#3b82f6", PresetCategory: strp("character")},
			},
			wantKeys:  map[int][]string{1: {"stance", "stance_truth"}},
			wantWrote: []int{1},
			wantN:     1,
		},
		{
			name: "leaves an existing stance field alone and adds only the truth",
			types: map[int]*EntityType{
				1: {ID: 1, CampaignID: "a", Slug: "character", Name: "Character", NamePlural: "Characters", Icon: "fa-user", Color: "#3b82f6", Fields: []FieldDefinition{custom}},
			},
			wantKeys:  map[int][]string{1: {"stance", "stance_truth"}},
			wantWrote: []int{1},
			wantN:     1,
		},
		{
			name: "no-op when both are already there",
			types: map[int]*EntityType{
				1: {ID: 1, CampaignID: "a", Slug: "character", Name: "Character", NamePlural: "Characters", Icon: "fa-user", Color: "#3b82f6", Fields: []FieldDefinition{stanceFieldDef, stanceTruthFieldDef}},
			},
			wantKeys: map[int][]string{1: {"stance", "stance_truth"}},
		},
		{
			name: "ignores categories that are not characters",
			types: map[int]*EntityType{
				1: {ID: 1, CampaignID: "a", Slug: "location", Name: "Location", NamePlural: "Locations", Icon: "fa-map", Color: "#ef4444"},
				2: {ID: 2, CampaignID: "a", Slug: "player-character", Name: "Player Character", NamePlural: "PCs", Icon: "fa-user", Color: "#3b82f6", PresetCategory: strp("player_character")},
			},
			wantKeys: map[int][]string{1: nil, 2: nil},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var wrote []int
			types := &mockEntityTypeRepo{
				listAllFn: func(context.Context) ([]EntityType, error) {
					out := []EntityType{}
					for i := 1; i <= len(tt.types); i++ {
						out = append(out, *tt.types[i])
					}
					return out, nil
				},
				findByIDFn: func(_ context.Context, id int) (*EntityType, error) {
					cp := *tt.types[id]
					cp.Fields = append([]FieldDefinition(nil), tt.types[id].Fields...)
					return &cp, nil
				},
				updateFn: func(_ context.Context, et *EntityType) error {
					tt.types[et.ID].Fields = et.Fields
					wrote = append(wrote, et.ID)
					return nil
				},
			}
			svc := newTestService(&mockEntityRepo{}, types).(*entityService)
			n, err := svc.EnsureStanceFields(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if n != tt.wantN || !reflect.DeepEqual(wrote, tt.wantWrote) {
				t.Fatalf("changed %d, wrote %v; want %d, %v", n, wrote, tt.wantN, tt.wantWrote)
			}
			for id, want := range tt.wantKeys {
				var got []string
				for _, f := range tt.types[id].Fields {
					got = append(got, f.Key)
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("type %d keys %v, want %v", id, got, want)
				}
			}
			// An owner's own stance field is never rewritten.
			if tt.name == "leaves an existing stance field alone and adds only the truth" {
				f := tt.types[1].Fields[0]
				if f.Label != "Attitude" || !reflect.DeepEqual(f.Options, custom.Options) {
					t.Errorf("existing stance changed: %+v", f)
				}
			}
			if tt.name == "adds both fields to a character category and keeps its own section" {
				for _, f := range tt.types[1].Fields[1:] {
					if f.Section != "Who" {
						t.Errorf("%s section %q, want Who", f.Key, f.Section)
					}
				}
				if !tt.types[1].Fields[2].GMOnly || tt.types[1].Fields[1].GMOnly {
					t.Error("only stance_truth is gm_only")
				}
			}

			// A second run changes nothing.
			wrote = nil
			if n, err := svc.EnsureStanceFields(context.Background()); err != nil || n != 0 || len(wrote) != 0 {
				t.Fatalf("second run: n=%d err=%v wrote=%v", n, err, wrote)
			}
		})
	}
}

// Every genre preset and the starting set that has a character category
// carries both fields, and only the truth is gm_only.
func TestPresetsCarryStanceFields(t *testing.T) {
	check := func(name string, types []EntityType) {
		for _, et := range types {
			if et.Slug != "character" {
				continue
			}
			var s, tr *FieldDefinition
			for i := range et.Fields {
				switch et.Fields[i].Key {
				case StanceKey:
					s = &et.Fields[i]
				case StanceTruthKey:
					tr = &et.Fields[i]
				}
			}
			if s == nil || tr == nil {
				t.Errorf("%s: character lacks stance fields", name)
				continue
			}
			if s.GMOnly || !tr.GMOnly || !reflect.DeepEqual(s.Options, tr.Options) {
				t.Errorf("%s: stance %+v truth %+v", name, s, tr)
			}
		}
	}
	for _, p := range GenrePresets() {
		check(p.ID, p.Types)
	}
	check("default", defaultEntityTypes)
}

// A viewer who is not the GM gets the stance but never the truth, whatever
// the read path, because every one filters with these same definitions.
func TestStanceTruthIsStrippedForPlayers(t *testing.T) {
	defs := []FieldDefinition{stanceFieldDef, stanceTruthFieldDef}
	data := map[string]any{"stance": "Friendly", "stance_truth": "Hostile"}
	tests := []struct {
		name      string
		canSeeGM  bool
		isOwner   bool
		wantTruth bool
	}{
		{"player", false, false, false},
		{"the page's own owner is still not the GM", false, true, false},
		{"gm", true, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FilterRestrictedFields(data, defs, tt.canSeeGM, tt.isOwner)
			if got["stance"] != "Friendly" {
				t.Errorf("stance missing: %v", got)
			}
			if _, ok := got["stance_truth"]; ok != tt.wantTruth {
				t.Errorf("stance_truth present=%v, want %v", ok, tt.wantTruth)
			}
		})
	}
}
