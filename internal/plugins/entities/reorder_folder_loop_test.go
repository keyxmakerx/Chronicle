package entities

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// The sidebar's folder move route goes through the folder rules, so a move
// the browser's own tree would refuse (into itself, into its own sub-folder,
// into another category) is refused on the server too. Two open tabs can
// each send a move the other's tree allowed.
func TestReorderSidebarNodeAPI_RefusesLoopsAndOtherCategories(t *testing.T) {
	str := func(s string) *string { return &s }
	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantParent *string
		wantMoved  bool
	}{
		{"into a sibling folder", `{"parent_id":"b"}`, 0, str("b"), true},
		{"to the top level", `{"parent_id":null}`, 0, nil, true},
		{"empty parent is the top level", `{"parent_id":""}`, 0, nil, true},
		{"into itself", `{"parent_id":"a"}`, http.StatusBadRequest, nil, false},
		{"into its own sub-folder", `{"parent_id":"a-child"}`, http.StatusBadRequest, nil, false},
		{"into another category's folder", `{"parent_id":"other-cat"}`, http.StatusBadRequest, nil, false},
		{"into another campaign's folder", `{"parent_id":"theirs"}`, http.StatusBadRequest, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nodes := &fakeNodes{
				nodes: map[string]*SidebarNode{
					"a":         {ID: "a", CampaignID: "c1", EntityTypeID: 1},
					"a-child":   {ID: "a-child", CampaignID: "c1", EntityTypeID: 1, ParentID: str("a")},
					"b":         {ID: "b", CampaignID: "c1", EntityTypeID: 1},
					"other-cat": {ID: "other-cat", CampaignID: "c1", EntityTypeID: 2},
					"theirs":    {ID: "theirs", CampaignID: "c2", EntityTypeID: 1},
				},
				parents: map[string]*string{},
			}
			h := &Handler{sidebarNodeRepo: nodes, service: folderTypesSvc{}}
			h.SetFolderService(NewFolderService(nodes, nil, nil, nil, nil))

			e := echo.New()
			req := httptest.NewRequest(http.MethodPut, "/campaigns/c1/sidebar-nodes/a/reorder", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			c := e.NewContext(req, httptest.NewRecorder())
			c.SetPathValues(echo.PathValues{{Name: "nid", Value: "a"}})
			c.Set("campaign_context", &campaigns.CampaignContext{
				Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RoleScribe, IsMember: true,
			})

			err := h.ReorderSidebarNodeAPI(c)
			if tt.wantStatus == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			} else {
				ae, ok := err.(*apperror.AppError)
				if !ok || ae.Code != tt.wantStatus {
					t.Fatalf("error = %v, want status %d", err, tt.wantStatus)
				}
			}
			got, moved := nodes.parents["a"]
			if moved != tt.wantMoved {
				t.Fatalf("moved = %v, want %v", moved, tt.wantMoved)
			}
			if moved && !sameParent(got, tt.wantParent) {
				t.Fatalf("parent = %v, want %v", got, tt.wantParent)
			}
		})
	}
}
