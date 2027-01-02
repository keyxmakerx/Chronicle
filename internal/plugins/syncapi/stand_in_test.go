package syncapi

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// fakeStandIns answers with a public tag picture and, when asked for dm_only
// tags, a Director-only one ahead of it.
type fakeStandIns struct{ askedDm []bool }

func (f *fakeStandIns) GetEntityTagsBatch(_ context.Context, ids []string, dm bool) (map[string][]entities.EntityTagInfo, error) {
	f.askedDm = append(f.askedDm, dm)
	out := map[string][]entities.EntityTagInfo{}
	for _, id := range ids {
		var list []entities.EntityTagInfo
		if dm {
			list = append(list, entities.EntityTagInfo{Name: "Secret cult", ImagePath: "dm-pic"})
		}
		out[id] = append(list, entities.EntityTagInfo{Name: "Townsfolk", ImagePath: "folk-pic"})
	}
	return out, nil
}

func TestFillStandIns(t *testing.T) {
	own := "own-pic"
	tests := []struct {
		name string
		page entities.Entity
		want string // "" = no stand-in
	}{
		{"the public tag's picture, never a Director-only one", entities.Entity{ID: "e1"}, "folk-pic"},
		{"a page with its own picture gets none", entities.Entity{ID: "e1", ImagePath: &own}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &APIHandler{}
			src := &fakeStandIns{}
			h.SetStandInSource(src)
			p := tt.page
			h.fillStandIns(context.Background(), &p)
			for _, dm := range src.askedDm {
				if dm {
					t.Error("the sync API must never read Director-only tags for a stand-in")
				}
			}
			got := ""
			if p.StandIn != nil {
				got = p.StandIn.ImagePath
			}
			if got != tt.want {
				t.Errorf("stand-in = %q, want %q", got, tt.want)
			}
		})
	}
	// Unwired, nothing happens.
	p := entities.Entity{ID: "e1"}
	(&APIHandler{}).fillStandIns(context.Background(), &p)
	if p.StandIn != nil {
		t.Error("an unwired handler must not set a stand-in")
	}
}

type noPictureTags struct{}

func (noPictureTags) GetEntityTagsBatch(_ context.Context, ids []string, _ bool) (map[string][]entities.EntityTagInfo, error) {
	return map[string][]entities.EntityTagInfo{}, nil
}

type standInTypesSvc struct {
	entities.EntityService
	types []entities.EntityType
	kept  map[string]bool
}

func (s standInTypesSvc) KeptFromPlayers(context.Context, string, ...*entities.Entity) map[string]bool {
	return s.kept
}

func (s standInTypesSvc) GetEntityTypes(context.Context, string) ([]entities.EntityType, error) {
	return s.types, nil
}

// With no tag picture, a creature gets its drawn figure for Foundry, read
// from public fields only: a GM-only keyword never picks the figure.
func TestFillStandIns_DrawnFigure(t *testing.T) {
	public := entities.EntityType{ID: 1, Slug: "creature", Fields: []entities.FieldDefinition{{Key: "keywords"}}}
	secret := entities.EntityType{ID: 2, Slug: "drawsteel-monster", Fields: []entities.FieldDefinition{{Key: "keywords", GMOnly: true}}}
	tests := []struct {
		name string
		page entities.Entity
		want string
	}{
		{"public keyword", entities.Entity{ID: "e1", EntityTypeID: 1, FieldsData: map[string]any{"keywords": "Undead"}}, "undead"},
		{"GM-only keyword is not read", entities.Entity{ID: "e2", EntityTypeID: 2, FieldsData: map[string]any{"keywords": "Undead"}}, "monstrous"},
		{"unknown type gets none", entities.Entity{ID: "e3", EntityTypeID: 9}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &APIHandler{entitySvc: standInTypesSvc{types: []entities.EntityType{public, secret}}}
			h.SetStandInSource(noPictureTags{})
			p := tt.page
			h.fillStandIns(context.Background(), &p)
			got := ""
			if p.StandIn != nil {
				got = p.StandIn.Figure
			}
			if got != tt.want {
				t.Errorf("figure = %q, want %q", got, tt.want)
			}
		})
	}
}

// Foundry saves the figure where players see it, so fields the page's layout
// keeps for the Director never pick it, whoever's key asks.
func TestFillStandIns_KeptFields(t *testing.T) {
	h := &APIHandler{entitySvc: standInTypesSvc{
		types: []entities.EntityType{{ID: 1, Slug: "creature", Fields: []entities.FieldDefinition{{Key: "keywords"}}}},
		kept:  map[string]bool{"kept": true},
	}}
	h.SetStandInSource(noPictureTags{})
	page := func(id string) *entities.Entity {
		return &entities.Entity{ID: id, EntityTypeID: 1, FieldsData: map[string]any{"keywords": "Undead"}}
	}
	kept, open := page("kept"), page("open")
	h.fillStandIns(context.Background(), kept, open)
	if kept.StandIn == nil || kept.StandIn.Figure != "monstrous" || open.StandIn == nil || open.StandIn.Figure != "undead" {
		t.Errorf("kept %+v, open %+v; want monstrous, undead", kept.StandIn, open.StandIn)
	}
}
