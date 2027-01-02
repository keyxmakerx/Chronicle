package relations

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// keeperGate is a gate that knows which heroes keep their items, and whose.
type keeperGate struct {
	relDmGrantGate
	kept  map[string]bool
	owner map[string]string
	err   error
}

func (g keeperGate) KeptItemHolders(_ context.Context, _, userID string, ids []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, id := range ids {
		if g.kept[id] && (userID == "" || g.owner[id] != userID) {
			out[id] = true
		}
	}
	return out, g.err
}

var keptLinks = []Relation{
	{ID: 1, CampaignID: "camp-1", SourceEntityID: "hero", TargetEntityID: "rope", RelationType: HasItem, ReverseRelationType: InInventoryOf},
	{ID: 2, CampaignID: "camp-1", SourceEntityID: "rope", TargetEntityID: "hero", RelationType: InInventoryOf, ReverseRelationType: HasItem},
	{ID: 3, CampaignID: "camp-1", SourceEntityID: "hero", TargetEntityID: "ally", RelationType: "knows"},
	{ID: 4, CampaignID: "camp-1", SourceEntityID: "other", TargetEntityID: "rope", RelationType: HasItem},
}

func linkIDs(rels []Relation) string {
	var b strings.Builder
	for _, r := range rels {
		b.WriteByte(byte('0' + r.ID))
	}
	return b.String()
}

func TestWithoutKeptItems(t *testing.T) {
	ctx, kept := context.Background(), map[string]bool{"hero": true}
	for name, tt := range map[string]struct {
		gate any
		user string
		want string
	}{
		"nothing kept":             {keeperGate{}, "u1", "1234"},
		"kept, from both ends":     {keeperGate{kept: kept}, "u1", "34"},
		"the hero's own player":    {keeperGate{kept: kept, owner: map[string]string{"hero": "u1"}}, "u1", "1234"},
		"another player":           {keeperGate{kept: kept, owner: map[string]string{"hero": "u1"}}, "u2", "34"},
		"a gate that can't answer": {relDmGrantGate{}, "u1", "3"},
	} {
		got, err := WithoutKeptItems(ctx, tt.gate, "camp-1", tt.user, keptLinks)
		if err != nil || linkIDs(got) != tt.want {
			t.Errorf("%s: %s %v, want %s", name, linkIDs(got), err, tt.want)
		}
	}
	if got, err := WithoutKeptItems(ctx, keeperGate{err: errors.New("down")}, "camp-1", "", keptLinks); err == nil {
		t.Errorf("a failed ask answered %v", got)
	}
}

// The list's address and the page's first paint, which share one read.
func TestListRelations_KeptItems(t *testing.T) {
	gate := keeperGate{kept: map[string]bool{"hero": true}, relDmGrantGate: relDmGrantGate{campaignOf: map[string]string{"hero": "camp-1", "rope": "camp-1", "ally": "camp-1"}}}
	h := NewHandler(fakeRelService{rels: keptLinks[:1]})
	h.SetEntityGate(gate)
	for role, want := range map[campaigns.Role]int{campaigns.RolePlayer: 0, campaigns.RoleScribe: 0, campaigns.RoleOwner: 1} {
		cc := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: role, IsMember: true}
		rels, _, err := h.FirstPaint(context.Background(), cc, "hero", "u1", false)
		if err != nil || len(rels) != want {
			t.Errorf("role %v: %v %v, want %d", role, rels, err, want)
		}
	}
	rec := httptest.NewRecorder()
	newRelationsRouter(gate, keptLinks[:1]).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/campaigns/camp-1/entities/hero/relations", nil))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), HasItem) {
		t.Errorf("a visitor reads %d %s", rec.Code, rec.Body)
	}
}

// A writer who isn't shown a hero's items can't reach one by its number.
func TestRelationWrites_KeptItems(t *testing.T) {
	for role, want := range map[campaigns.Role]int{campaigns.RoleScribe: 0, campaigns.RoleOwner: 1} {
		svc := &relWriteService{rel: &keptLinks[0]}
		h := NewHandler(svc)
		h.SetEntityGate(keeperGate{kept: map[string]bool{"hero": true}, relDmGrantGate: relDmGrantGate{campaignOf: map[string]string{"hero": "camp-1", "rope": "camp-1"}}})
		c := echo.New().NewContext(httptest.NewRequest(http.MethodDelete, "/", nil), httptest.NewRecorder())
		c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "eid", Value: "hero"}, {Name: "rid", Value: "1"}})
		c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: role, IsMember: true})
		err := h.DeleteRelation(c)
		if svc.calls != want {
			t.Errorf("role %v: %d deletes (%v), want %d", role, svc.calls, err, want)
		}
	}
}

func TestGraph_KeptItems(t *testing.T) {
	repo := &mockRelationRepo{}
	repo.listByCampaignFn = func(string) ([]GraphRelation, error) {
		return []GraphRelation{
			{SourceEntityID: "hero", TargetEntityID: "rope", RelationType: HasItem},
			{SourceEntityID: "ally", TargetEntityID: "hero", RelationType: "knows"},
			{SourceEntityID: "aaa", TargetEntityID: "hero", RelationType: InInventoryOf},
		}, nil
	}
	svc := newTestService(repo)
	svc.SetEntityViewFilter(struct {
		stubViewFilter
		ItemKeeper
	}{stubViewFilter{map[string]bool{"hero": true, "rope": true, "ally": true, "aaa": true}}, keeperGate{kept: map[string]bool{"hero": true}}})
	for dmTeam, want := range map[bool]int{false: 1, true: 3} {
		data, err := svc.GetFilteredGraphData(context.Background(), "camp-1", GraphFilter{}, dmTeam, 1, "u1")
		if err != nil || len(data.Edges) != want {
			t.Errorf("dm team %v: %+v %v, want %d links", dmTeam, data, err, want)
		}
	}
}
