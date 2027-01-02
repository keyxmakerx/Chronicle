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
	secret := &EntityType{ID: 3, Fields: []FieldDefinition{{Key: "land", Label: "Terrain", Type: FieldTypeTerrain, GMOnly: true}}}
	mine := &EntityType{ID: 4, Fields: []FieldDefinition{{Key: "land", Label: "Terrain", Type: FieldTypeTerrain, OwnerOnly: true}}}
	types := &mockEntityTypeRepo{findByIDFn: func(_ context.Context, id int) (*EntityType, error) {
		switch id {
		case 1:
			return et, nil
		case 3:
			return secret, nil
		case 4:
			return mine, nil
		}
		return plain, nil
	}}
	s := &entityService{types: types}
	tests := []struct {
		name     string
		e        *Entity
		director bool
		want     string
	}{
		{"its own terrain", &Entity{EntityTypeID: 1, FieldsData: map[string]any{"land": "city"}}, false, "city"},
		{"spaces are trimmed", &Entity{EntityTypeID: 1, FieldsData: map[string]any{"land": " swamp "}}, false, "swamp"},
		{"none set", &Entity{EntityTypeID: 1}, false, ""},
		{"an id that is no longer a choice", &Entity{EntityTypeID: 1, FieldsData: map[string]any{"land": "lava"}}, false, ""},
		{"a category with no terrain field", &Entity{EntityTypeID: 2, FieldsData: map[string]any{"land": "city"}}, false, ""},
		{"a field added on the page itself", &Entity{EntityTypeID: 2, FieldsData: map[string]any{"t": "coast"},
			FieldOverrides: &FieldOverrides{Added: []FieldDefinition{{Key: "t", Type: FieldTypeTerrain}}}}, false, "coast"},
		{"a Director-only field is not for players", &Entity{EntityTypeID: 3, FieldsData: map[string]any{"land": "city"}}, false, ""},
		{"a Director-only field counts for the Director", &Entity{EntityTypeID: 3, FieldsData: map[string]any{"land": "city"}}, true, "city"},
		{"an owner-only field is not for players", &Entity{EntityTypeID: 4, FieldsData: map[string]any{"land": "desert"}}, false, ""},
		{"a hidden field added on the page is not for players", &Entity{EntityTypeID: 2, FieldsData: map[string]any{"t": "coast"},
			FieldOverrides: &FieldOverrides{Added: []FieldDefinition{{Key: "t", Type: FieldTypeTerrain, GMOnly: true}}}}, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := s.OwnTerrain(context.Background(), tt.e, tt.director); got != tt.want {
				t.Fatalf("OwnTerrain = %q, want %q", got, tt.want)
			}
		})
	}
}

// A layout that keeps the fields for the Director keeps the land and the sky
// they set out of the players' sky too.
func TestPlaceLooksFollowTheLayout(t *testing.T) {
	for blocks, kept := range map[string]bool{forDM(fieldsBlock): true, forDM(fieldsBlock) + "," + forAll(fieldsBlock): false} {
		h, page := keptHarness(t, blocks)
		s := h.service.(*entityService)
		et, _ := s.types.FindByID(context.Background(), page.EntityTypeID)
		et.Fields = append(et.Fields, FieldDefinition{Key: "land", Type: FieldTypeTerrain}, FieldDefinition{Key: "sky", Type: FieldTypeSky})
		page.FieldsData["land"], page.FieldsData["sky"] = "city", "endless-night"
		s.types.(*mockEntityTypeRepo).findByIDFn = func(context.Context, int) (*EntityType, error) { return et, nil }
		for _, director := range []bool{true, false} {
			want := director || !kept
			if got := s.OwnTerrain(context.Background(), page, director); (got == "city") != want {
				t.Errorf("%s director=%v: terrain %q", blocks, director, got)
			}
			if got := s.ownLook(context.Background(), page, FieldTypeSky, director); (got == "endless-night") != want {
				t.Errorf("%s director=%v: sky %q", blocks, director, got)
			}
		}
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
			looksShown(defs, tt.data, out)
			if got := out["land"].Text; got != tt.want {
				t.Fatalf("text = %q, want %q", got, tt.want)
			}
		})
	}
}

// A place's sky and those of the places around it, nearest first; a field
// kept from players is only the Director's.
func TestSkiesOver(t *testing.T) {
	types := &mockEntityTypeRepo{findByIDFn: func(_ context.Context, id int) (*EntityType, error) {
		return &EntityType{ID: id, Fields: []FieldDefinition{{Key: "sky", Label: "Sky", Type: FieldTypeSky, GMOnly: id == 2}}}, nil
	}}
	page := func(id string, typ int, sky string) Entity {
		return Entity{ID: id, CampaignID: "camp", EntityTypeID: typ, FieldsData: map[string]any{"sky": sky}}
	}
	other := page("elsewhere", 1, "burning-sky")
	other.CampaignID = "another"
	pages := &mockEntityRepo{findAncestorsFn: func(context.Context, string, int, string) ([]Entity, error) {
		return []Entity{page("land", 2, "endless-dusk"), other, page("plane", 1, "northern-lights"), page("old", 1, "no-such-sky")}, nil
	}}
	s := &entityService{types: types, entities: pages}
	town := page("town", 1, "")
	for _, tt := range []struct {
		director bool
		want     string
	}{{true, "land:endless-dusk plane:northern-lights"}, {false, "plane:northern-lights"}} {
		got, err := s.SkiesOver(context.Background(), &town, tt.director)
		if err != nil {
			t.Fatal(err)
		}
		var said []string
		for _, p := range got {
			said = append(said, p.PageID+":"+p.Sky)
		}
		if strings.Join(said, " ") != tt.want {
			t.Errorf("director %v: %v, want %s", tt.director, said, tt.want)
		}
	}
	if err := s.checkLinkValues(context.Background(), &town, nil, map[string]any{"sky": "pink"}); err == nil || !strings.Contains(err.Error(), "Sky must be one of: endless-day") {
		t.Errorf("an unknown sky was let through: %v", err)
	}
}
