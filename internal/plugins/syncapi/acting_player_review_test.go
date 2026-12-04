package syncapi

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// reviewEntitySvc is a claimed hero whose category has a number the system
// keeps for the Director (gp, play edit "gm"), one the owner may change
// (stamina) and a plain number with no play block (hp).
type reviewEntitySvc struct{ actingEntitySvc }

func (s *reviewEntitySvc) GetByID(ctx context.Context, id string) (*entities.Entity, error) {
	e, _ := s.actingEntitySvc.GetByID(ctx, id)
	e.Name = "Ilsa"
	e.FieldsData["gp"] = float64(120)
	e.FieldsData["hp"] = float64(9)
	return e, nil
}

func (s *reviewEntitySvc) GetEntityTypeByID(_ context.Context, id int) (*entities.EntityType, error) {
	return &entities.EntityType{ID: id, CampaignID: "camp-1", Fields: []entities.FieldDefinition{
		{Key: "class", Type: "text"},
		{Key: "stamina", Type: "number", Play: &entities.FieldPlay{Edit: "owner", Kind: "counter"}},
		{Key: "gp", Type: "number", Label: "Coins", Play: &entities.FieldPlay{Edit: "gm", Kind: "counter"}},
		{Key: "hp", Type: "number"},
	}}, nil
}

// fakeReviewer keeps the queue as the service does: one waiting request per
// hero and field, a newer one replacing the older.
type fakeReviewer struct {
	waiting map[string]any
	filed   int
	fail    bool
}

func (f *fakeReviewer) ReviewKeys(e *entities.Entity, patch map[string]any, typeFields []entities.FieldDefinition) map[string]any {
	return entities.SheetReviewKeys(e, patch, typeFields, map[string]bool{"cp": true})
}

func (f *fakeReviewer) File(_ context.Context, e *entities.Entity, user, player string, held map[string]any, _ []entities.FieldDefinition) []string {
	if f.fail {
		return nil
	}
	if f.waiting == nil {
		f.waiting = map[string]any{}
	}
	var keys []string
	for k, v := range held {
		f.waiting[e.ID+"/"+k] = v
		f.filed++
		keys = append(keys, k)
	}
	return keys
}

// A player's change to a number the system keeps for the Director is not
// stored: it is filed for review and Foundry is told so. The numbers a player
// may change in play, a value sent back unchanged, a Director's write and a
// write with no named player behave as before.
func TestUpdateEntityFields_ActingPlayerSheetReview(t *testing.T) {
	roles := map[string]campaigns.Role{"u-1": campaigns.RoleOwner, "pat": campaigns.RolePlayer, "dir": campaigns.RoleOwner}
	tests := []struct {
		name       string
		body       string
		wantMerged map[string]any
		wantHeld   []string
		wantFiled  map[string]any
	}{
		{"player coins change is filed, not stored",
			`{"actingUserId":"pat","fields_data":{"gp":500}}`,
			nil, []string{"gp"}, map[string]any{"ent-1/gp": float64(500)}},
		{"player stamina change is stored",
			`{"actingUserId":"pat","fields_data":{"stamina":30}}`,
			map[string]any{"stamina": float64(30)}, nil, nil},
		{"undeclared number is stored",
			`{"actingUserId":"pat","fields_data":{"hp":3}}`,
			map[string]any{"hp": float64(3)}, nil, nil},
		{"mixed write stores the play number and files the coins",
			`{"actingUserId":"pat","fields_data":{"gp":500,"stamina":30}}`,
			map[string]any{"stamina": float64(30)}, []string{"gp"}, map[string]any{"ent-1/gp": float64(500)}},
		{"coins sent back unchanged are not filed",
			`{"actingUserId":"pat","fields_data":{"gp":120,"stamina":21}}`,
			map[string]any{"gp": float64(120), "stamina": float64(21)}, nil, nil},
		{"text for a number is refused, not filed",
			`{"actingUserId":"pat","fields_data":{"gp":"lots"}}`,
			nil, []string{"gp"}, nil},
		{"Director's write goes straight through",
			`{"actingUserId":"dir","fields_data":{"gp":500}}`,
			map[string]any{"gp": float64(500)}, nil, nil},
		{"write with no named player goes straight through",
			`{"fields_data":{"gp":500}}`,
			map[string]any{"gp": float64(500)}, nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ents := &reviewEntitySvc{}
			rev := &fakeReviewer{}
			h := NewAPIHandler(&stubSyncSvcForRole{}, ents, actingCampaignSvc{roles: roles}, nil)
			h.SetHeroPlanner(fixedPlan{&entities.HeroPlan{}})
			h.SetSheetReviewer(rev)
			c, rec := gateContext(http.MethodPut, tc.body)
			if err := h.UpdateEntityFields(c); err != nil {
				t.Fatalf("UpdateEntityFields: %v", err)
			}
			var merged map[string]any
			if len(ents.merges) == 1 {
				merged = ents.merges[0]
			}
			if !reflect.DeepEqual(merged, tc.wantMerged) {
				t.Errorf("stored %v, want %v", merged, tc.wantMerged)
			}
			if !reflect.DeepEqual(rev.waiting, tc.wantFiled) {
				t.Errorf("filed %v, want %v", rev.waiting, tc.wantFiled)
			}
			var resp struct {
				Held []struct {
					Key, Reason string
					ForReview   bool
				}
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatal(err)
			}
			var held []string
			for _, k := range resp.Held {
				held = append(held, k.Key)
				_, filed := tc.wantFiled["ent-1/"+k.Key]
				if filed && (!strings.Contains(k.Reason, "sent to your GM for review") || !k.ForReview) {
					t.Errorf("held %q reason %q", k.Key, k.Reason)
				}
				if !filed && (k.Reason != "must be a number" || k.ForReview) {
					t.Errorf("held %q reason %q, want a refusal", k.Key, k.Reason)
				}
			}
			if !reflect.DeepEqual(held, tc.wantHeld) {
				t.Errorf("held %v, want %v", held, tc.wantHeld)
			}
		})
	}
}

// A second change to the same field replaces the first, and a change that
// could not be filed is held with a reason that does not claim it was sent.
func TestUpdateEntityFields_ActingPlayerSheetReviewReplacesAndFails(t *testing.T) {
	roles := map[string]campaigns.Role{"u-1": campaigns.RoleOwner, "pat": campaigns.RolePlayer}
	ents := &reviewEntitySvc{}
	rev := &fakeReviewer{}
	h := NewAPIHandler(&stubSyncSvcForRole{}, ents, actingCampaignSvc{roles: roles}, nil)
	h.SetHeroPlanner(fixedPlan{&entities.HeroPlan{}})
	h.SetSheetReviewer(rev)
	for _, v := range []string{"500", "700"} {
		c, _ := gateContext(http.MethodPut, `{"actingUserId":"pat","fields_data":{"gp":`+v+`}}`)
		if err := h.UpdateEntityFields(c); err != nil {
			t.Fatal(err)
		}
	}
	if len(rev.waiting) != 1 || rev.waiting["ent-1/gp"] != float64(700) {
		t.Errorf("waiting %v, want only the newer 700", rev.waiting)
	}

	rev.fail = true
	c, rec := gateContext(http.MethodPut, `{"actingUserId":"pat","fields_data":{"gp":900}}`)
	if err := h.UpdateEntityFields(c); err != nil {
		t.Fatal(err)
	}
	if body := rec.Body.String(); !strings.Contains(body, "couldn't be sent") || strings.Contains(body, "sent to your GM for review") {
		t.Errorf("unfiled change answered %s", body)
	}
}
