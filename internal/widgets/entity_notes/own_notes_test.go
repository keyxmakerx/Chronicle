package entity_notes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

type ownNotes struct{ Service }

func (ownNotes) ListOwn(_ context.Context, v ViewerContext) ([]Note, error) {
	return []Note{
		{ID: "open", CampaignID: "camp-1", EntityID: "e1", AuthorUserID: v.UserID},
		{ID: "hidden", CampaignID: "camp-1", EntityID: "e2", AuthorUserID: v.UserID},
		{ID: "gone", CampaignID: "camp-1", EntityID: "e3", AuthorUserID: v.UserID},
	}, nil
}

// A Player Note on a page its writer can no longer open is not read on that
// page, so the list of their own notes leaves it out too.
func TestOwn_OnlyPagesTheWriterCanOpen(t *testing.T) {
	h := NewHandler(ownNotes{})
	h.SetEntityGate(mapGate{campaignOf: map[string]string{"e1": "camp-1", "e2": "camp-1"}, canView: map[string]bool{"e1": true}})
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
	c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: campaigns.RolePlayer})
	auth.SetSession(c, &auth.Session{UserID: "u1"})
	if err := h.Own(c); err != nil {
		t.Fatal(err)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"open"`) || strings.Contains(body, "hidden") || strings.Contains(body, "gone") {
		t.Errorf("own notes: %s", body)
	}
}

// An author's note in another campaign can't be changed from this one.
func TestService_OwnNoteOfAnotherCampaign(t *testing.T) {
	repo := &stubRepo{findForAuthor: map[string]*Note{"n1": {ID: "n1", CampaignID: "c2", AuthorUserID: "u1", Audience: AudiencePrivate}}}
	svc := NewService(repo, nil)
	v := ViewerContext{UserID: "u1", CampaignID: "c1", IsOwner: true}
	everyone := AudienceEveryone
	if _, err := svc.Update(context.Background(), "n1", v, UpdateNoteRequest{Audience: &everyone}); !isStatus(err, http.StatusNotFound) {
		t.Errorf("update: %v, want not found", err)
	}
	if err := svc.Delete(context.Background(), "n1", v); !isStatus(err, http.StatusNotFound) {
		t.Errorf("delete: %v, want not found", err)
	}
	if len(repo.updated)+len(repo.deletedIDs) != 0 {
		t.Error("the other campaign's note was touched")
	}
}

// The allowed app's routes keep the add-on switch and the member gate the
// site's own routes have.
func TestAppRoutes_KeepTheGates(t *testing.T) {
	paths := []struct{ method, path string }{
		{http.MethodGet, "/player-notes/own"}, {http.MethodGet, "/entities/e1/notes"}, {http.MethodPost, "/entities/e1/notes"},
		{http.MethodGet, "/entities/e1/notes/n1"}, {http.MethodPut, "/entities/e1/notes/n1"}, {http.MethodDelete, "/entities/e1/notes/n1"},
	}
	for _, tt := range []struct {
		name  string
		role  campaigns.Role
		addon bool
	}{{"add-on off", campaigns.RoleOwner, false}, {"not a member", campaigns.RoleNone, true}} {
		e := echo.New()
		g := e.Group("/app/campaigns/:id", func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: tt.role})
				auth.SetSession(c, &auth.Session{UserID: "u1"})
				return next(c)
			}
		})
		// The handler has no service: reaching it would panic.
		RegisterAppRoutes(g, NewHandler(nil), gateFakeAddonSvc{enabled: tt.addon})
		for _, p := range paths {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(p.method, "/app/campaigns/camp-1"+p.path, strings.NewReader("{}"))
			req.Header.Set("Accept", "application/json")
			e.ServeHTTP(rec, req)
			if rec.Code < 400 {
				t.Errorf("%s: %s %s answered %d", tt.name, p.method, p.path, rec.Code)
			}
		}
	}
}
