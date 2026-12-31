package syncapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

func (s *stubEntitySvcForDmGrantEgress) List(context.Context, string, int, int, string, entities.ListOptions) ([]entities.Entity, int, error) {
	return []entities.Entity{*s.entity}, 1, nil
}

func (s *stubEntitySvcForDmGrantEgress) GetEntityTypes(context.Context, string) ([]entities.EntityType, error) {
	return []entities.EntityType{*s.etype}, nil
}

// Text, player notes, fields and pictures a page's layout keeps for the
// Director leave by neither the page nor the list for anyone below them.
func TestKeptText_PageAndList(t *testing.T) {
	for _, tt := range []struct {
		name    string
		role    campaigns.Role
		granted bool
		want    bool
	}{
		{"owner", campaigns.RoleOwner, false, true},
		{"co-DM", campaigns.RolePlayer, true, true},
		{"scribe", campaigns.RoleScribe, false, false},
		{"player", campaigns.RolePlayer, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			doc, html := `{"type":"doc","content":[{"type":"text","text":"KEPTWORDS"}]}`, `<p>KEPTWORDS</p>`
			notes, picture := `<p>KEPTNOTES</p>`, "keptpicture"
			svc := &stubEntitySvcForDmGrantEgress{
				kept: map[string]bool{"e1": true},
				entity: &entities.Entity{ID: "e1", CampaignID: "camp-1", EntityTypeID: 7, Name: "Vale", Entry: &doc, EntryHTML: &html,
					PlayerNotesHTML: &notes, ImagePath: &picture, FieldsData: map[string]any{"race": "KEPTFIELD"}},
				etype: &entities.EntityType{ID: 7, CampaignID: "camp-1", Fields: []entities.FieldDefinition{{Key: "race"}}},
			}
			h := NewAPIHandler(nil, svc, &stubCampaignSvcForDmGrant{role: tt.role, granted: tt.granted}, nil)
			for route, call := range map[string]func(*echo.Context) error{"page": h.GetEntity, "list": h.ListEntities} {
				rec := httptest.NewRecorder()
				c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
				c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "entityID", Value: "e1"}})
				c.Set(apiKeyContextKey, &APIKey{ID: synthKeySessionID, CampaignID: "camp-1", UserID: "member-1", IsActive: true})
				if err := call(c); err != nil {
					t.Fatalf("%s: %v", route, err)
				}
				if !strings.Contains(rec.Body.String(), "Vale") {
					t.Errorf("%s: the page itself is gone: %s", route, rec.Body)
				}
				for _, w := range []string{"KEPTWORDS", "KEPTNOTES", "KEPTFIELD", "keptpicture"} {
					if got := strings.Contains(rec.Body.String(), w); got != tt.want {
						t.Errorf("%s: says %s = %v, want %v", route, w, got, tt.want)
					}
				}
			}
		})
	}
}

// A writer who isn't shown the text or the picture may not replace it.
func TestKeptText_Save(t *testing.T) {
	for _, tt := range []struct {
		name    string
		granted bool
		want    int
	}{
		{"scribe", false, http.StatusForbidden},
		{"co-DM", true, http.StatusOK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ents := &hiddenPartsEntitySvc{kept: map[string]bool{}}
			h := NewAPIHandler(&stubSyncSvcForRole{}, ents, gateCampaignSvc{role: campaigns.RoleScribe, dmGranted: tt.granted}, nil)
			c, _ := gateContext(http.MethodPut, `{"entry":"{}"}`)
			ents.kept[c.Param("entityID")] = true
			if got := gateStatus(h.UpdateEntity(c)); got != tt.want {
				t.Errorf("status %d, want %d", got, tt.want)
			}
			c, _ = gateContext(http.MethodPut, `{"image_path":""}`)
			if got := gateStatus(h.UpdateEntityImage(c)); (got == http.StatusForbidden) != (tt.want == http.StatusForbidden) {
				t.Errorf("picture: status %d, want %d", got, tt.want)
			}
		})
	}
}

func (s *hiddenPartsEntitySvc) UpdateImage(context.Context, string, string) error { return nil }
