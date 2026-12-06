package syncapi

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// The Foundry module colours tokens from "stance"; "stance_truth" is the GM's
// secret. These pin that a player-level read never carries the truth, using
// the character fields exactly as the genre presets ship them.

func stanceFixtures(t *testing.T) (*entities.Entity, *entities.EntityType) {
	t.Helper()
	var fields []entities.FieldDefinition
	for _, p := range entities.GenrePresets() {
		for _, et := range p.Types {
			if et.Slug == "character" {
				fields = et.Fields
			}
		}
	}
	if len(fields) == 0 {
		t.Fatal("no preset character type")
	}
	return &entities.Entity{
			ID: "e1", CampaignID: "camp-1", EntityTypeID: 7,
			FieldsData: map[string]any{"stance": "Friendly", "stance_truth": "Hostile"},
		},
		&entities.EntityType{ID: 7, Fields: fields}
}

func TestStanceTruthNeverReachesPlayers(t *testing.T) {
	cases := []struct {
		name      string
		role      campaigns.Role
		bearer    bool
		wantTruth bool
	}{
		{"player", campaigns.RolePlayer, false, false},
		{"scribe", campaigns.RoleScribe, false, false},
		{"owner session", campaigns.RoleOwner, false, true},
		{"foundry bearer", campaigns.RoleOwner, true, true},
	}
	for _, tc := range cases {
		for _, route := range []string{"get", "list"} {
			t.Run(tc.name+" "+route, func(t *testing.T) {
				ent, et := stanceFixtures(t)
				h := NewAPIHandler(nil, &stubEntityServiceForGM{entity: ent, etype: et}, &stubCampaignSvcForGM{role: tc.role}, nil)
				var fd map[string]any
				if route == "get" {
					c, rec := gmContext(http.MethodGet, "/api/v1/campaigns/camp-1/entities/e1", "e1", tc.bearer)
					if err := h.GetEntity(c); err != nil {
						t.Fatal(err)
					}
					var resp map[string]any
					if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
						t.Fatal(err)
					}
					fd, _ = resp["fields_data"].(map[string]any)
				} else {
					c, rec := gmContext(http.MethodGet, "/api/v1/campaigns/camp-1/entities", "", tc.bearer)
					if err := h.ListEntities(c); err != nil {
						t.Fatal(err)
					}
					var resp map[string]any
					if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
						t.Fatal(err)
					}
					data, _ := resp["data"].([]any)
					if len(data) != 1 {
						t.Fatalf("want 1 entity, got %d", len(data))
					}
					item, _ := data[0].(map[string]any)
					fd, _ = item["fields_data"].(map[string]any)
				}
				if fd["stance"] != "Friendly" {
					t.Errorf("stance must reach every viewer; got %v", fd)
				}
				if _, ok := fd["stance_truth"]; ok != tc.wantTruth {
					t.Errorf("stance_truth present=%v, want %v", ok, tc.wantTruth)
				}
			})
		}
	}
}
