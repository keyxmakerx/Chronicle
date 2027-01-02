package syncapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// The whole-page write routes (create, update, batch sync) take the same
// acting-member rules as the fields route: a name on the GM's key is judged as
// that member, never trusted as the key's own Owner.

type actingWriteSvc struct {
	*actingEntitySvc
	updates []entities.UpdateEntityInput
	creates []entities.CreateEntityInput
	deletes []string
	dmOnly  bool
}

func (s *actingWriteSvc) Update(_ context.Context, id string, in entities.UpdateEntityInput) (*entities.Entity, error) {
	s.updates = append(s.updates, in)
	return s.GetByID(context.Background(), id)
}

func (s *actingWriteSvc) Create(_ context.Context, campaignID, _ string, in entities.CreateEntityInput) (*entities.Entity, error) {
	s.creates = append(s.creates, in)
	return &entities.Entity{ID: "new-1", CampaignID: campaignID, EntityTypeID: in.EntityTypeID}, nil
}

func (s *actingWriteSvc) Delete(_ context.Context, id string) error {
	s.deletes = append(s.deletes, id)
	return nil
}

func (s *actingWriteSvc) GetEntityTypeByID(ctx context.Context, id int) (*entities.EntityType, error) {
	et, _ := s.actingEntitySvc.GetEntityTypeByID(ctx, id)
	if s.dmOnly {
		preset := entities.PresetCategoryAdventures
		et.PresetCategory = &preset
	}
	return et, nil
}

var actingWriteRoles = map[string]campaigns.Role{
	"u-1": campaigns.RoleOwner, "pat": campaigns.RolePlayer, "lee": campaigns.RolePlayer,
	"sam": campaigns.RoleScribe, "dir": campaigns.RoleOwner,
}

type actingWriteCampaignSvc struct{ actingCampaignSvc }

func (actingWriteCampaignSvc) GetByID(_ context.Context, id string) (*campaigns.Campaign, error) {
	return &campaigns.Campaign{ID: id}, nil
}

func actingWriteHandler(ents *actingWriteSvc) *APIHandler {
	plan := &entities.HeroPlan{Steps: []entities.HeroStep{{
		FieldKey: "class",
		Choices:  []entities.HeroChoice{{Name: "Fury"}, {Name: "Censor"}},
		Rules:    &entities.HeroStepRules{Limited: true},
	}}}
	h := NewAPIHandler(&stubSyncSvcForRole{}, ents, actingWriteCampaignSvc{actingCampaignSvc{roles: actingWriteRoles}}, nil)
	h.SetHeroPlanner(fixedPlan{plan})
	return h
}

func TestUpdateEntity_ActingPlayer(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantMerged map[string]any
		wantHeld   []string
		wantWrites int // Update calls
	}{
		{"off-list class held, number kept",
			`{"actingUserId":"pat","fields_data":{"class":"Wizard","stamina":30}}`,
			http.StatusOK, map[string]any{"stamina": float64(30)}, []string{"class"}, 0},
		{"on-list class kept",
			`{"actingUserId":"pat","fields_data":{"class":"Censor"}}`,
			http.StatusOK, map[string]any{"class": "Censor"}, nil, 0},
		{"no acting member: off-list class stored as before",
			`{"fields_data":{"class":"Wizard"}}`,
			http.StatusOK, map[string]any{"class": "Wizard"}, nil, 0},
		{"Director acting: unchanged",
			`{"actingUserId":"dir","fields_data":{"class":"Wizard"}}`,
			http.StatusOK, map[string]any{"class": "Wizard"}, nil, 0},
		{"player who does not own the page is refused",
			`{"actingUserId":"lee","name":"x"}`,
			http.StatusForbidden, nil, nil, 0},
		{"non-member is refused",
			`{"actingUserId":"ghost","name":"x"}`,
			http.StatusForbidden, nil, nil, 0},
		{"player may not hide their hero",
			`{"actingUserId":"pat","is_private":true}`,
			http.StatusForbidden, nil, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ents := &actingWriteSvc{actingEntitySvc: &actingEntitySvc{}}
			h := actingWriteHandler(ents)
			c, rec := gateContext(http.MethodPut, tt.body)
			err := h.UpdateEntity(c)
			if got := gateStatus(err); got != tt.wantStatus {
				t.Fatalf("status = %d (%v), want %d", got, err, tt.wantStatus)
			}
			if tt.wantStatus != http.StatusOK {
				if len(ents.merges) != 0 || len(ents.updates) != 0 {
					t.Fatalf("a refused write stored %v %v", ents.merges, ents.updates)
				}
				return
			}
			if len(ents.merges) != 1 || len(ents.merges[0]) != len(tt.wantMerged) {
				t.Fatalf("stored %v, want %v", ents.merges, tt.wantMerged)
			}
			for k, v := range tt.wantMerged {
				if ents.merges[0][k] != v {
					t.Errorf("stored[%q] = %v, want %v", k, ents.merges[0][k], v)
				}
			}
			var resp struct{ Held []struct{ Key string } }
			_ = json.Unmarshal(rec.Body.Bytes(), &resp)
			if len(resp.Held) != len(tt.wantHeld) {
				t.Fatalf("held = %v, want %v", resp.Held, tt.wantHeld)
			}
		})
	}
}

func TestCreateEntity_ActingPlayer(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		dmOnly     bool
		wantStatus int
		wantCreate bool
	}{
		{"no acting member: key's rights", `{"name":"x","entity_type_id":1}`, false, http.StatusCreated, true},
		{"player cannot add pages", `{"actingUserId":"pat","name":"x","entity_type_id":1}`, false, http.StatusForbidden, false},
		{"non-member refused", `{"actingUserId":"ghost","name":"x","entity_type_id":1}`, false, http.StatusForbidden, false},
		{"scribe adds a plain page", `{"actingUserId":"sam","name":"x","entity_type_id":1}`, false, http.StatusCreated, true},
		{"scribe cannot hide a page", `{"actingUserId":"sam","name":"x","entity_type_id":1,"is_private":true}`, false, http.StatusForbidden, false},
		{"scribe cannot add to a Director-only category", `{"actingUserId":"sam","name":"x","entity_type_id":1}`, true, http.StatusForbidden, false},
		{"Director acting may hide", `{"actingUserId":"dir","name":"x","entity_type_id":1,"is_private":true}`, false, http.StatusCreated, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ents := &actingWriteSvc{actingEntitySvc: &actingEntitySvc{}, dmOnly: tt.dmOnly}
			h := actingWriteHandler(ents)
			c, _ := gateContext(http.MethodPost, tt.body)
			err := h.CreateEntity(c)
			if refused := gateStatus(err) == http.StatusForbidden; refused != (tt.wantStatus == http.StatusForbidden) {
				t.Fatalf("status = %d (%v), want %d", gateStatus(err), err, tt.wantStatus)
			}
			if (len(ents.creates) == 1) != tt.wantCreate {
				t.Fatalf("creates = %v, want created=%v", ents.creates, tt.wantCreate)
			}
		})
	}
}

func TestSyncBatch_ActingPlayer(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantStatus string
		wantMerged map[string]any
		wantHeld   int
		wantDelete bool
		wantCreate bool
	}{
		{"update, off-list class held",
			`{"actingUserId":"pat","changes":[{"action":"update","entity_id":"e1","fields_data":{"class":"Wizard","stamina":30}}]}`,
			"ok", map[string]any{"stamina": float64(30)}, 1, false, false},
		{"change-level member overrides the request's",
			`{"actingUserId":"dir","changes":[{"action":"update","entity_id":"e1","actingUserId":"pat","fields_data":{"class":"Wizard"}}]}`,
			"ok", map[string]any{}, 1, false, false},
		{"no acting member: stored as before",
			`{"changes":[{"action":"update","entity_id":"e1","fields_data":{"class":"Wizard"}}]}`,
			"ok", map[string]any{"class": "Wizard"}, 0, false, false},
		{"update by a player who does not own the page",
			`{"actingUserId":"lee","changes":[{"action":"update","entity_id":"e1","fields_data":{"stamina":30}}]}`,
			"error", nil, 0, false, false},
		{"delete by a player is refused",
			`{"actingUserId":"pat","changes":[{"action":"delete","entity_id":"e1"}]}`,
			"error", nil, 0, false, false},
		{"delete by a Director goes through",
			`{"actingUserId":"dir","changes":[{"action":"delete","entity_id":"e1"}]}`,
			"ok", nil, 0, true, false},
		{"create by a player is refused",
			`{"actingUserId":"pat","changes":[{"action":"create","entity_type_id":1,"name":"x"}]}`,
			"error", nil, 0, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ents := &actingWriteSvc{actingEntitySvc: &actingEntitySvc{}}
			h := actingWriteHandler(ents)
			c, rec := gateContext(http.MethodPost, tt.body)
			if err := h.Sync(c); err != nil {
				t.Fatal(err)
			}
			var resp struct {
				Results []struct {
					Status string
					Held   []struct{ Key string }
				}
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || len(resp.Results) != 1 {
				t.Fatalf("response %s (%v)", rec.Body.String(), err)
			}
			if resp.Results[0].Status != tt.wantStatus {
				t.Fatalf("status = %q, want %q (%s)", resp.Results[0].Status, tt.wantStatus, rec.Body.String())
			}
			if len(resp.Results[0].Held) != tt.wantHeld {
				t.Errorf("held = %v, want %d", resp.Results[0].Held, tt.wantHeld)
			}
			if (len(ents.deletes) == 1) != tt.wantDelete {
				t.Errorf("deletes = %v", ents.deletes)
			}
			if tt.wantMerged != nil {
				if len(ents.merges) != 1 || len(ents.merges[0]) != len(tt.wantMerged) {
					t.Fatalf("stored %v, want %v", ents.merges, tt.wantMerged)
				}
				for k, v := range tt.wantMerged {
					if ents.merges[0][k] != v {
						t.Errorf("stored[%q] = %v, want %v", k, ents.merges[0][k], v)
					}
				}
			} else if len(ents.merges) != 0 || len(ents.updates) != 0 || len(ents.creates) != 0 {
				t.Fatalf("a refused change stored %v %v %v", ents.merges, ents.updates, ents.creates)
			}
		})
	}
}

// KeptFromPlayers is asked for the Director's own answers too, which name
// what a layout keeps.
func (s *actingWriteSvc) KeptFromPlayers(context.Context, string, ...*entities.Entity) map[string]bool {
	return nil
}
