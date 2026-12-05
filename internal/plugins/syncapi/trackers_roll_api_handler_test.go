package syncapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// boardCampaigns knows each user's role and DM grant, so one test can have a
// Director key read the board as other people.
type boardCampaigns struct {
	campaigns.CampaignService
	roles  map[string]campaigns.Role
	grants map[string]bool
}

func (s *boardCampaigns) GetMember(_ context.Context, campaignID, userID string) (*campaigns.CampaignMember, error) {
	r, ok := s.roles[userID]
	if !ok {
		return nil, apperror.NewNotFound("member")
	}
	return &campaigns.CampaignMember{CampaignID: campaignID, UserID: userID, Role: r}, nil
}

func (s *boardCampaigns) IsUserDmGranted(_ context.Context, _, userID string) (bool, error) {
	return s.grants[userID], nil
}

type fakeBoard struct {
	called bool
	viewer BoardViewer
}

func (f *fakeBoard) Board(_ context.Context, _ string, v BoardViewer) (any, int, error) {
	f.called, f.viewer = true, v
	return []map[string]any{{"page": map[string]string{"id": "p1"}}}, 1, nil
}

func TestTrackersBoardAPI(t *testing.T) {
	members := func() *boardCampaigns {
		return &boardCampaigns{
			roles:  map[string]campaigns.Role{"user-1": campaigns.RoleOwner, "jo": campaigns.RolePlayer, "co": campaigns.RolePlayer, "pk": campaigns.RolePlayer},
			grants: map[string]bool{"co": true},
		}
	}
	tests := []struct {
		name     string
		keyUser  string
		query    string
		want     int
		viewer   BoardViewer
		reaching bool
	}{
		{name: "the owner's key reads as a Director", keyUser: "user-1", want: 200, reaching: true,
			viewer: BoardViewer{UserID: "user-1", MemberRole: 3, VisibilityRole: 3, Director: true}},
		{name: "a co-DM's key reads as a Director with owner visibility", keyUser: "co", want: 200, reaching: true,
			viewer: BoardViewer{UserID: "co", MemberRole: 1, VisibilityRole: 3, Director: true}},
		{name: "a player's key is refused", keyUser: "pk", want: http.StatusForbidden},
		{name: "a player's key cannot ask as someone else", keyUser: "pk", query: "user=user-1", want: http.StatusForbidden},
		{name: "as a player", keyUser: "user-1", query: "user=jo", want: 200, reaching: true,
			viewer: BoardViewer{UserID: "jo", MemberRole: 1, VisibilityRole: 1}},
		{name: "as a co-DM member", keyUser: "user-1", query: "user=co", want: 200, reaching: true,
			viewer: BoardViewer{UserID: "co", MemberRole: 1, VisibilityRole: 3, Director: true}},
		{name: "as a user who is not a member", keyUser: "user-1", query: "user=stranger", want: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &fakeBoard{}
			h := NewTrackersBoardAPIHandler(svc, members())
			c, rec := dmScreenContext(http.MethodGet, "", 1)
			GetAPIKey(c).UserID = tt.keyUser
			c.Request().URL.RawQuery = tt.query
			err := h.Board(c)
			got := rec.Code
			if err != nil {
				got = dmStatusOf(t, err)
			}
			if got != tt.want {
				t.Fatalf("status %d, want %d", got, tt.want)
			}
			if svc.called != tt.reaching {
				t.Fatalf("reached the service = %v", svc.called)
			}
			if tt.reaching {
				if svc.viewer != tt.viewer {
					t.Errorf("viewer = %+v, want %+v", svc.viewer, tt.viewer)
				}
				var body struct {
					Data  []any `json:"data"`
					Total int   `json:"total"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Total != 1 || len(body.Data) != 1 {
					t.Errorf("body = %s (%v)", rec.Body.String(), err)
				}
			}
		})
	}
}

type fakeRollTables struct{ listed, rolled bool }

func (f *fakeRollTables) List(context.Context, string) (any, error) {
	f.listed = true
	return []map[string]any{{"id": "t1", "name": "Omens", "visibility": "everyone", "lines": 2}}, nil
}

func (f *fakeRollTables) Roll(_ context.Context, _, tableID string) (any, error) {
	f.rolled = true
	if tableID != "t1" {
		return nil, apperror.NewNotFound("rolling table not found")
	}
	return map[string]any{"index": 0, "of": 2}, nil
}

func TestRollTablesAPI(t *testing.T) {
	tests := []struct {
		name  string
		svc   *cutsceneCampaigns
		roll  string
		want  int
		reach bool
	}{
		{name: "a player's key lists", svc: &cutsceneCampaigns{role: campaigns.RolePlayer}, want: http.StatusForbidden},
		{name: "a player's key rolls", svc: &cutsceneCampaigns{role: campaigns.RolePlayer}, roll: "t1", want: http.StatusForbidden},
		{name: "the owner lists", svc: &cutsceneCampaigns{role: campaigns.RoleOwner}, want: 200, reach: true},
		{name: "a co-DM rolls", svc: &cutsceneCampaigns{role: campaigns.RolePlayer, granted: true}, roll: "t1", want: 200, reach: true},
		{name: "an unknown table", svc: &cutsceneCampaigns{role: campaigns.RoleOwner}, roll: "nope", want: http.StatusNotFound, reach: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := &fakeRollTables{}
			h := NewRollTablesAPIHandler(api, tt.svc)
			var params []string
			if tt.roll != "" {
				params = []string{"tableID", tt.roll}
			}
			c, rec := dmScreenContext(http.MethodPost, "", 1, params...)
			var err error
			if tt.roll == "" {
				err = h.List(c)
			} else {
				err = h.Roll(c)
			}
			got := rec.Code
			if err != nil {
				got = dmStatusOf(t, err)
			}
			if got != tt.want {
				t.Fatalf("status %d, want %d", got, tt.want)
			}
			if (api.listed || api.rolled) != tt.reach {
				t.Fatalf("reached the service = %v", api.listed || api.rolled)
			}
		})
	}
}

// The list carries sizes, never the text of a line.
func TestRollTablesListOmitsEntryText(t *testing.T) {
	h := NewRollTablesAPIHandler(&fakeRollTables{}, &cutsceneCampaigns{role: campaigns.RoleOwner})
	c, rec := dmScreenContext(http.MethodGet, "", 1)
	if err := h.List(c); err != nil {
		t.Fatal(err)
	}
	var body struct {
		Tables []map[string]any `json:"tables"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body.Tables) != 1 {
		t.Fatalf("body = %s (%v)", rec.Body.String(), err)
	}
	for _, banned := range []string{"entries", "brief", "weight"} {
		if strings.Contains(rec.Body.String(), banned) {
			t.Errorf("list mentions %q: %s", banned, rec.Body.String())
		}
	}
}
