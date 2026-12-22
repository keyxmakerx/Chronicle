package entities

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// folderTypesSvc knows two categories of campaign c1: 1 is ordinary, 9 is the
// Director-only Adventures.
type folderTypesSvc struct{ EntityService }

func (folderTypesSvc) GetEntityTypeByID(_ context.Context, id int) (*EntityType, error) {
	switch id {
	case 1:
		return &EntityType{ID: 1, CampaignID: "c1", Slug: "npc"}, nil
	case 9:
		return &EntityType{ID: 9, CampaignID: "c1", Slug: "adventures", PresetCategory: advPreset()}, nil
	}
	return nil, apperror.NewNotFound("entity type not found")
}

func (folderTypesSvc) List(context.Context, string, int, int, string, ListOptions) ([]Entity, int, error) {
	return nil, 0, nil
}

func (folderTypesSvc) Search(context.Context, string, string, int, int, string, ListOptions) ([]Entity, int, error) {
	return nil, 0, nil
}

func folderCtx(method, target, body, nid string, cc *campaigns.CampaignContext) (*echo.Context, *httptest.ResponseRecorder) {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetPathValues(echo.PathValues{{Name: "nid", Value: nid}})
	c.Set("campaign_context", cc)
	return c, rec
}

// The folders of a Director-only category name what is in it, so a Scribe can
// neither list, make, rename nor move them; the owner and a Co-DM can.
func TestHiddenCategoryFolders(t *testing.T) {
	who := []struct {
		name string
		cc   *campaigns.CampaignContext
		sees bool
	}{
		{"scribe", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RoleScribe, IsMember: true}, false},
		{"co-DM", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RoleScribe, IsMember: true, IsDmGranted: true}, true},
		{"owner", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RoleOwner, IsMember: true}, true},
	}
	for _, w := range who {
		t.Run(w.name, func(t *testing.T) {
			fresh := func() *Handler {
				nodes := &fakeNodes{parents: map[string]*string{}, nodes: map[string]*SidebarNode{
					"plot": {ID: "plot", CampaignID: "c1", EntityTypeID: 9, Name: "The betrayal"},
				}}
				h := &Handler{sidebarNodeRepo: nodes, service: folderTypesSvc{}}
				return h
			}
			writer := func() *Handler {
				h := fresh()
				h.SetFolderService(NewFolderService(h.sidebarNodeRepo, nil,
					&fakeFolderTypes{types: map[int]*EntityType{9: {ID: 9, CampaignID: "c1"}}}, nil, nil))
				return h
			}
			writes := map[string]func(*Handler, *echo.Context) error{
				`{"name":"x","entity_type_id":9}`: (*Handler).CreateSidebarNodeAPI,
				`{"name":"x"}`:                    (*Handler).RenameSidebarNodeAPI,
				`{"parent_id":null}`:              (*Handler).ReorderSidebarNodeAPI,
			}
			for body, call := range writes {
				c, _ := folderCtx(http.MethodPut, "/", body, "plot", w.cc)
				refused := apperror.SafeCode(call(writer(), c)) == http.StatusNotFound
				if w.sees == refused {
					t.Errorf("%s: refused = %v, sees the category = %v", body, refused, w.sees)
				}
			}
			c, rec := folderCtx(http.MethodGet, "/campaigns/c1/entities/search?sidebar=1&type=9", "", "", w.cc)
			if err := fresh().SearchAPI(c); err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(rec.Body.String(), "The betrayal"); got != w.sees {
				t.Errorf("sidebar names the hidden folder = %v, want %v", got, w.sees)
			}
		})
	}
}

type countingSessions struct{ calls int }

func (s *countingSessions) SearchSessions(context.Context, string, string) ([]map[string]string, error) {
	s.calls++
	return []map[string]string{{"id": "s1", "name": "Session 1"}}, nil
}

// Search lists game nights to members only: a public campaign's visitor can't
// open one.
func TestSearchListsGameNightsToMembersOnly(t *testing.T) {
	for _, tt := range []struct {
		role campaigns.Role
		want bool
	}{{campaigns.RoleNone, false}, {campaigns.RolePlayer, true}} {
		s := &countingSessions{}
		h := &Handler{service: folderTypesSvc{}, sessionSearcher: s}
		c, rec := folderCtx(http.MethodGet, "/campaigns/c1/entities/search?q=session", "", "",
			&campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1", IsPublic: true}, MemberRole: tt.role})
		c.Request().Header.Set("Accept", "application/json")
		if err := h.SearchAPI(c); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(rec.Body.String(), "Session 1"); got != tt.want {
			t.Errorf("role %v: listed = %v, want %v", tt.role, got, tt.want)
		}
	}
}

// Below Owner a DM-only tag matches nothing, so guessing its name can't tell
// which pages carry it.
func TestTagFilterClause_DMOnlyTags(t *testing.T) {
	for role, public := range map[int]bool{permissions.RolePlayer: true, permissions.RoleScribe: true, permissions.RoleOwner: false} {
		clause, _ := tagFilterClause([]string{"traitor"}, role)
		if got := strings.Contains(clause, "dm_only = 0"); got != public {
			t.Errorf("role %d: public tags only = %v, want %v", role, got, public)
		}
	}
}
