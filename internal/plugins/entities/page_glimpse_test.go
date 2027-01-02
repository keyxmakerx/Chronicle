package entities

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

type glimpseSvc struct {
	lineSvc
	page Entity
}

func (s *glimpseSvc) GetByID(context.Context, string) (*Entity, error) { p := s.page; return &p, nil }

// The slip on a player's screen says no more than the page would to them.
func TestGlimpse(t *testing.T) {
	picture := func(visibility string) EntityTypeLayout {
		return EntityTypeLayout{Rows: []TemplateRow{{ID: "r", Columns: []TemplateColumn{{ID: "c", Width: 12, Blocks: []TemplateBlock{
			{ID: "e", Type: "entry"}, {ID: "i", Type: "image", Config: map[string]any{"visibility": visibility}}}}}}}}
	}
	noPicture := DefaultPopupConfig()
	noPicture.ShowImage = false
	tests := []struct {
		name        string
		role        campaigns.Role
		campaign    string
		shut        bool
		layout      EntityTypeLayout
		popup       *PopupConfig
		wantStatus  bool
		wantPicture bool
	}{
		{name: "a page they may open", role: campaigns.RolePlayer, campaign: "c", layout: picture(""), wantStatus: true, wantPicture: true},
		{name: "a page closed to them", role: campaigns.RolePlayer, campaign: "c", shut: true},
		{name: "a page of another campaign", role: campaigns.RoleOwner, campaign: "other"},
		{name: "a picture kept for the GM team", role: campaigns.RolePlayer, campaign: "c", layout: picture("dm_only"), wantStatus: true},
		{name: "which the owner still gets", role: campaigns.RoleOwner, campaign: "c", layout: picture("dm_only"), wantStatus: true, wantPicture: true},
		{name: "a page that keeps its picture out of its card", role: campaigns.RolePlayer, campaign: "c", popup: noPicture, wantStatus: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &glimpseSvc{lineSvc: lineSvc{layout: tt.layout, open: map[string]bool{"p": !tt.shut}},
				page: Entity{ID: "p", CampaignID: tt.campaign, EntityTypeID: 1, Name: "Hester", ImagePath: strPtr("a/b.png"), EntryHTML: strPtr("<p>Buys names.</p>"), PopupConfig: tt.popup}}
			rec := httptest.NewRecorder()
			c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
			c.SetPathValues(echo.PathValues{{Name: "eid", Value: "p"}})
			c.Set("campaign_context", lineCtx(tt.role))
			err := NewHandler(svc).GlimpseAPI(c)
			if (err == nil) != tt.wantStatus {
				t.Fatalf("err = %v", err)
			}
			if err != nil {
				return
			}
			var got glimpseDTO
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Name != "Hester" || got.Line != "Buys names." || (got.Image != "") != tt.wantPicture {
				t.Errorf("got %+v", got)
			}
		})
	}
}
