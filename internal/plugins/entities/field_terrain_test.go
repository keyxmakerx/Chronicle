package entities

import (
	"context"
	"strings"
	"testing"
)

func TestCheckLinkValues_Terrain(t *testing.T) {
	et := &EntityType{ID: 3, CampaignID: "camp", Fields: []FieldDefinition{{Key: "terrain", Label: "Terrain", Type: FieldTypeTerrain}}}
	types := &mockEntityTypeRepo{findByIDFn: func(context.Context, int) (*EntityType, error) { return et, nil }}
	page := &Entity{ID: "p", CampaignID: "camp", EntityTypeID: 3}
	tests := []struct {
		name       string
		oldD, newD map[string]any
		wantErr    string
	}{
		{"one of the six", nil, map[string]any{"terrain": "city"}, ""},
		{"empty means none of its own", map[string]any{"terrain": "city"}, map[string]any{"terrain": ""}, ""},
		{"an id that is not a terrain", nil, map[string]any{"terrain": "lava"}, "Terrain must be one of: mountains, coast, desert, forest, city, swamp"},
		{"an unknown id already stored is not re-checked", map[string]any{"terrain": "lava"}, map[string]any{"terrain": "lava"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &entityService{types: types, entities: &mockEntityRepo{}}
			err := s.checkLinkValues(context.Background(), page, tt.oldD, tt.newD)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestCheckFieldKinds_TerrainClearsStraySettings(t *testing.T) {
	s := &entityService{types: &mockEntityTypeRepo{}}
	fields := []FieldDefinition{{Key: "terrain", Label: "Terrain", Type: FieldTypeTerrain, LinkTo: 3, RuleID: 7, DateAgo: true, Options: []string{"a"}}}
	if err := s.checkFieldKinds(context.Background(), "camp", fields); err != nil {
		t.Fatal(err)
	}
	f := fields[0]
	if f.LinkTo != 0 || f.RuleID != 0 || f.DateAgo || f.Options != nil {
		t.Fatalf("stray settings kept: %+v", f)
	}
}

func TestOwnTerrain(t *testing.T) {
	et := &EntityType{ID: 1, Fields: []FieldDefinition{{Key: "land", Label: "Terrain", Type: FieldTypeTerrain}}}
	plain := &EntityType{ID: 2, Fields: []FieldDefinition{{Key: "land", Label: "Land", Type: "text"}}}
	types := &mockEntityTypeRepo{findByIDFn: func(_ context.Context, id int) (*EntityType, error) {
		if id == 1 {
			return et, nil
		}
		return plain, nil
	}}
	s := &entityService{types: types}
	tests := []struct {
		name string
		e    *Entity
		want string
	}{
		{"its own terrain", &Entity{EntityTypeID: 1, FieldsData: map[string]any{"land": "city"}}, "city"},
		{"spaces are trimmed", &Entity{EntityTypeID: 1, FieldsData: map[string]any{"land": " swamp "}}, "swamp"},
		{"none set", &Entity{EntityTypeID: 1}, ""},
		{"an id that is no longer a choice", &Entity{EntityTypeID: 1, FieldsData: map[string]any{"land": "lava"}}, ""},
		{"a category with no terrain field", &Entity{EntityTypeID: 2, FieldsData: map[string]any{"land": "city"}}, ""},
		{"a field added on the page itself", &Entity{EntityTypeID: 2, FieldsData: map[string]any{"t": "coast"},
			FieldOverrides: &FieldOverrides{Added: []FieldDefinition{{Key: "t", Type: FieldTypeTerrain}}}}, "coast"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := s.OwnTerrain(context.Background(), tt.e); got != tt.want {
				t.Fatalf("OwnTerrain = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTerrainShown(t *testing.T) {
	defs := []FieldDefinition{{Key: "land", Type: FieldTypeTerrain}}
	tests := []struct {
		name string
		data map[string]any
		want string
	}{
		{"the choice's name, not its id", map[string]any{"land": "city"}, "City"},
		{"nothing set shows nothing", map[string]any{}, ""},
		{"an unknown id shows nothing", map[string]any{"land": "lava"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := map[string]FieldShown{}
			terrainShown(defs, tt.data, out)
			if got := out["land"].Text; got != tt.want {
				t.Fatalf("text = %q, want %q", got, tt.want)
			}
		})
	}
}
