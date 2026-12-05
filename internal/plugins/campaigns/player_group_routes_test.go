package campaigns

// player_group_routes_test.go drives /campaigns/:id/player-groups through the
// real route table behind the real access gate and the app's CSRF check, so
// who may reach the list is tested where a browser meets it.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
)

// groupRouter serves the routes for one signed-in person: role is their role
// in campaign c1, coDM gives them a DM grant, and member false makes them a
// stranger to it.
func groupRouter(t *testing.T, role Role, coDM, member bool) (*echo.Echo, *fakePlayerGroupRepo) {
	t.Helper()
	base := &mockCampaignRepo{
		findByIDFn: func(_ context.Context, id string) (*Campaign, error) {
			settings := "{}"
			if coDM {
				settings = `{"dm_grant_ids":["me"]}`
			}
			return &Campaign{ID: id, Name: "T", Slug: "t", Settings: settings, SidebarConfig: "{}"}, nil
		},
		findMemberFn: func(_ context.Context, campaignID, uid string) (*CampaignMember, error) {
			if !member || campaignID != "c1" {
				return nil, apperror.NewNotFound("member not found")
			}
			return &CampaignMember{CampaignID: campaignID, UserID: uid, Role: role}, nil
		},
		listMembersFn: func(_ context.Context, campaignID string) ([]CampaignMember, error) {
			return []CampaignMember{{CampaignID: campaignID, UserID: "mira"}, {CampaignID: campaignID, UserID: "me"}}, nil
		},
	}
	svc := NewCampaignService(base, &mockUserFinder{}, nil, nil, "http://localhost")
	repo := newFakePlayerGroupRepo()
	h := NewHandler(svc)
	h.SetPlayerGroupService(NewPlayerGroupService(repo, base))
	e := echo.New()
	e.HTTPErrorHandler = func(c *echo.Context, err error) {
		if ae, ok := err.(*apperror.AppError); ok {
			_ = c.NoContent(ae.Code)
			return
		}
		_ = c.NoContent(http.StatusInternalServerError)
	}
	e.Use(middleware.CSRF())
	RegisterRoutes(e, h, svc, sessionOnlyAuth{session: &auth.Session{UserID: "me"}})
	return e, repo
}

func groupCall(e *echo.Echo, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.AddCookie(&http.Cookie{Name: "chronicle_session", Value: "s"})
	req.AddCookie(&http.Cookie{Name: "chronicle_csrf", Value: "tok"})
	req.Header.Set("X-CSRF-Token", "tok")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestPlayerGroupRoutes_WhoMayReach(t *testing.T) {
	tests := []struct {
		name   string
		role   Role
		coDM   bool
		member bool
		want   int
	}{
		{"owner", RoleOwner, false, true, http.StatusOK},
		{"co-DM", RolePlayer, true, true, http.StatusOK},
		{"scribe", RoleScribe, false, true, http.StatusForbidden},
		{"player", RolePlayer, false, true, http.StatusForbidden},
		{"stranger", RoleNone, false, false, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, repo := groupRouter(t, tt.role, tt.coDM, tt.member)
			for _, call := range []struct{ method, path, body string }{
				{http.MethodGet, "/campaigns/c1/player-groups", ""},
				{http.MethodPost, "/campaigns/c1/player-groups", `{"name":"Crew","userIds":["mira"]}`},
			} {
				rec := groupCall(e, call.method, call.path, call.body)
				want := tt.want
				if call.method == http.MethodPost && want == http.StatusOK {
					want = http.StatusCreated
				}
				if rec.Code != want {
					t.Errorf("%s = %d, want %d", call.method, rec.Code, want)
				}
			}
			if tt.want != http.StatusOK && len(repo.groups) != 0 {
				t.Error("a refused request stored a group")
			}
		})
	}
}

func TestPlayerGroupRoutes_Lifecycle(t *testing.T) {
	e, _ := groupRouter(t, RoleOwner, false, true)
	rec := groupCall(e, http.MethodPost, "/campaigns/c1/player-groups", `{"name":"The Salt Crew","userIds":["mira"]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d", rec.Code)
	}
	var g struct {
		ID      string   `json:"id"`
		Name    string   `json:"name"`
		UserIDs []string `json:"userIds"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &g); err != nil || g.ID == "" || g.Name != "The Salt Crew" || len(g.UserIDs) != 1 {
		t.Fatalf("create body %q (%v)", rec.Body.String(), err)
	}

	rec = groupCall(e, http.MethodGet, "/campaigns/c1/player-groups", "")
	var list struct {
		Groups []struct {
			ID string `json:"id"`
		} `json:"groups"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Groups) != 1 || list.Groups[0].ID != g.ID {
		t.Fatalf("list body %q (%v)", rec.Body.String(), err)
	}

	// A name alone keeps the members.
	rec = groupCall(e, http.MethodPut, "/campaigns/c1/player-groups/"+g.ID, `{"name":"Salt"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"mira"`) || !strings.Contains(rec.Body.String(), `"Salt"`) {
		t.Errorf("rename = %d %q", rec.Code, rec.Body.String())
	}
	rec = groupCall(e, http.MethodPut, "/campaigns/c1/player-groups/"+g.ID, `{"userIds":null}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"userIds":[]`) {
		t.Errorf("clear = %d %q", rec.Code, rec.Body.String())
	}
	if rec = groupCall(e, http.MethodPut, "/campaigns/c1/player-groups/"+g.ID, `{`); rec.Code != http.StatusBadRequest {
		t.Errorf("bad json = %d", rec.Code)
	}
	if rec = groupCall(e, http.MethodPost, "/campaigns/c1/player-groups", `{"name":"Salt"}`); rec.Code != http.StatusConflict {
		t.Errorf("duplicate name = %d", rec.Code)
	}

	if rec = groupCall(e, http.MethodDelete, "/campaigns/c1/player-groups/"+g.ID, ""); rec.Code != http.StatusNoContent {
		t.Errorf("delete = %d", rec.Code)
	}
	if rec = groupCall(e, http.MethodDelete, "/campaigns/c1/player-groups/"+g.ID, ""); rec.Code != http.StatusNotFound {
		t.Errorf("delete again = %d", rec.Code)
	}
}

func TestPlayerGroupRoutes_OtherCampaign(t *testing.T) {
	e, repo := groupRouter(t, RoleOwner, false, true)
	repo.groups["g9"] = &PlayerGroup{ID: "g9", CampaignID: "c2", Name: "Theirs"}
	// The viewer is not a member of c2, so the gate refuses before any group
	// is looked at.
	if rec := groupCall(e, http.MethodGet, "/campaigns/c2/player-groups", ""); rec.Code == http.StatusOK {
		t.Errorf("another campaign's list = %d", rec.Code)
	}
	// A c2 group id through c1 is not found and is left alone.
	if rec := groupCall(e, http.MethodDelete, "/campaigns/c1/player-groups/g9", ""); rec.Code != http.StatusNotFound {
		t.Errorf("delete across campaigns = %d, want 404", rec.Code)
	}
	if rec := groupCall(e, http.MethodPut, "/campaigns/c1/player-groups/g9", `{"name":"Mine"}`); rec.Code != http.StatusNotFound {
		t.Errorf("update across campaigns = %d, want 404", rec.Code)
	}
	if repo.groups["g9"] == nil || repo.groups["g9"].Name != "Theirs" {
		t.Error("another campaign's group changed")
	}
}

func TestPlayerGroupRoutes_NeedsCSRF(t *testing.T) {
	e, repo := groupRouter(t, RoleOwner, false, true)
	req := httptest.NewRequest(http.MethodPost, "/campaigns/c1/player-groups", strings.NewReader(`{"name":"Crew"}`))
	req.AddCookie(&http.Cookie{Name: "chronicle_session", Value: "s"})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || len(repo.groups) != 0 {
		t.Errorf("no token = %d, groups %d", rec.Code, len(repo.groups))
	}
}

// A group stored with someone who has left comes back from the list without
// them, so the Edit groups form never offers a save the server would refuse.
func TestPlayerGroupRoutes_ListLeavesOutDepartedMembers(t *testing.T) {
	e, repo := groupRouter(t, RoleOwner, false, true)
	repo.groups["g1"] = &PlayerGroup{ID: "g1", CampaignID: "c1", Name: "Crew", UserIDs: []string{"mira", "ghost"}}

	rec := groupCall(e, http.MethodGet, "/campaigns/c1/player-groups", "")
	var list struct {
		Groups []struct {
			UserIDs []string `json:"userIds"`
		} `json:"groups"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Groups) != 1 {
		t.Fatalf("list body %q (%v)", rec.Body.String(), err)
	}
	if got := list.Groups[0].UserIDs; len(got) != 1 || got[0] != "mira" {
		t.Errorf("members = %v, want only mira", got)
	}
	// What the form then sends is accepted.
	rec = groupCall(e, http.MethodPut, "/campaigns/c1/player-groups/g1", `{"userIds":["mira"]}`)
	if rec.Code != http.StatusOK {
		t.Errorf("saving the listed members = %d", rec.Code)
	}
}
