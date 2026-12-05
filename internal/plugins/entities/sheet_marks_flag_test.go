package entities

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// The fields answer tells the attributes widget to look for a hero's recent
// changes only for the two people the Workshop would answer: a Director and the
// hero's claimed owner. For anyone else, and on a page that is not a hero, it
// says nothing, so their page makes no request that can only be refused.
func TestFieldsAnswerOffersSheetMarksOnlyToWhoMayReadThem(t *testing.T) {
	owner := "player-1"
	yes := true
	hero := &EntityType{ID: 7, Claimable: &yes, Fields: []FieldDefinition{{Key: "stamina", Label: "Stamina"}}}
	npc := &EntityType{ID: 8, Fields: []FieldDefinition{{Key: "stamina", Label: "Stamina"}}}
	ent := func(typeID int) *Entity {
		return &Entity{ID: "e1", CampaignID: "c1", EntityTypeID: typeID, OwnerUserID: &owner, FieldsData: map[string]any{"stamina": 20}}
	}
	cases := []struct {
		name   string
		et     *EntityType
		role   campaigns.Role
		viewer string
		want   bool
	}{
		{"the Director on a hero", hero, campaigns.RoleOwner, "dm-1", true},
		{"the hero's own player", hero, campaigns.RolePlayer, owner, true},
		{"another player on the hero", hero, campaigns.RolePlayer, "player-2", false},
		{"a scribe who is not the owner", hero, campaigns.RoleScribe, "scribe-1", false},
		{"the Director on a page that is not a hero", npc, campaigns.RoleOwner, "dm-1", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := &Handler{service: &stubSvcForFields{entity: ent(tc.et.ID), etype: tc.et}}
			rec := httptest.NewRecorder()
			c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/campaigns/c1/entities/e1/fields", nil), rec)
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}, {Name: "eid", Value: "e1"}})
			c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: tc.role})
			auth.SetSession(c, &auth.Session{UserID: tc.viewer})
			if err := h.GetFieldsAPI(c); err != nil {
				t.Fatalf("GetFieldsAPI: %v", err)
			}
			var resp map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("decode: %v", err)
			}
			got, present := resp["sheet_marks"]
			if present != tc.want || (present && got != true) {
				t.Errorf("sheet_marks = %v (present %v), want offered=%v", got, present, tc.want)
			}
		})
	}
}
