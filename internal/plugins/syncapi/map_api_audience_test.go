package syncapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/maps"
)

// audienceMapSvc and audienceDrawingSvc record the viewer each list is asked
// for, which is what carries hex fog, shadow, GM layer and per-user rules.
type audienceMapSvc struct {
	maps.MapService
	role   int
	userID string
}

func (s *audienceMapSvc) GetMap(context.Context, string) (*maps.Map, error) {
	return &maps.Map{ID: "map-1", CampaignID: "camp-1"}, nil
}
func (s *audienceMapSvc) CanSeeMap(context.Context, string, string, int, string) (bool, error) {
	return true, nil
}
func (s *audienceMapSvc) ListMarkers(_ context.Context, _, _ string, role int, userID string) ([]maps.Marker, error) {
	s.role, s.userID = role, userID
	return nil, nil
}

type audienceDrawingSvc struct {
	maps.DrawingService
	role   int
	userID string
	layers []maps.Layer
}

func (s *audienceDrawingSvc) ListDrawings(_ context.Context, _ string, role int, userID string) ([]maps.Drawing, error) {
	s.role, s.userID = role, userID
	return nil, nil
}
func (s *audienceDrawingSvc) WithholdImages(_ context.Context, _ string, _ int, ds []maps.Drawing) ([]maps.Drawing, error) {
	return ds, nil
}
func (s *audienceDrawingSvc) ListTokens(_ context.Context, _ string, role int, userID string) ([]maps.Token, error) {
	s.role, s.userID = role, userID
	return nil, nil
}
func (s *audienceDrawingSvc) ListLayers(context.Context, string) ([]maps.Layer, error) {
	return s.layers, nil
}

// `?audience=players` makes every map list answer as a plain player with no
// user id; without it the key's own view is unchanged.
func TestMapAPIHandler_Lists_AudiencePlayers(t *testing.T) {
	type result struct {
		role   int
		userID string
		header string
		err    bool
	}
	run := func(list, query string, keyRole campaigns.Role) result {
		ms := &audienceMapSvc{}
		ds := &audienceDrawingSvc{}
		h := NewMapAPIHandler(nil, ms, ds, &stubCampaignSvcOwnerGate{role: keyRole})
		key := &APIKey{ID: 1, CampaignID: "camp-1", UserID: "owner-1", IsActive: true, Permissions: []APIKeyPermission{PermRead}}
		c, rec := newMapAPIContext(http.MethodGet, "/api/v1/campaigns/camp-1/maps/map-1/"+list+query, key)
		var err error
		switch list {
		case "markers":
			err = h.ListMarkers(c)
		case "drawings":
			err = h.ListDrawings(c)
		case "tokens":
			err = h.ListTokens(c)
		}
		r := result{header: rec.Header().Get("X-Chronicle-Audience"), err: err != nil}
		if list == "markers" {
			r.role, r.userID = ms.role, ms.userID
		} else {
			r.role, r.userID = ds.role, ds.userID
		}
		return r
	}

	owner, player := int(campaigns.RoleOwner), int(campaigns.RolePlayer)
	cases := []struct {
		name    string
		query   string
		keyRole campaigns.Role
		want    result
	}{
		{"owner key, no param: unchanged", "", campaigns.RoleOwner, result{role: owner, userID: "owner-1"}},
		{"owner key, players: player with no user", "?audience=players", campaigns.RoleOwner, result{role: player, header: "players"}},
		{"scribe key, players: player with no user", "?audience=players", campaigns.RoleScribe, result{role: player, header: "players"}},
		{"player key, no param: its own user", "", campaigns.RolePlayer, result{role: player, userID: "owner-1"}},
		{"player key, players: no user", "?audience=players", campaigns.RolePlayer, result{role: player, header: "players"}},
		{"unknown audience is refused", "?audience=everyone", campaigns.RoleOwner, result{err: true}},
	}
	for _, list := range []string{"markers", "drawings", "tokens"} {
		for _, tc := range cases {
			t.Run(list+"/"+tc.name, func(t *testing.T) {
				got := run(list, tc.query, tc.keyRole)
				if got.err != tc.want.err {
					t.Fatalf("error = %v, want %v", got.err, tc.want.err)
				}
				if tc.want.err {
					return
				}
				if got != tc.want {
					t.Errorf("got %+v, want %+v", got, tc.want)
				}
			})
		}
	}
}

// A caller already below Player is never widened to Player by the param.
func TestMapAPIHandler_AudiencePlayers_NeverWidens(t *testing.T) {
	ms := &audienceMapSvc{}
	h := NewMapAPIHandler(nil, ms, &audienceDrawingSvc{}, &stubCampaignSvcOwnerGate{role: campaigns.Role(0)})
	key := &APIKey{ID: 1, CampaignID: "camp-1", UserID: "u", IsActive: true, Permissions: []APIKeyPermission{PermRead}}
	c, _ := newMapAPIContext(http.MethodGet, "/api/v1/campaigns/camp-1/maps/map-1/markers?audience=players", key)
	if err := h.ListMarkers(c); err != nil {
		t.Fatal(err)
	}
	if ms.role != 0 {
		t.Errorf("role = %d, want 0", ms.role)
	}
}

// The layer list drops the Director's layers for the players audience even on
// an owner key.
func TestMapAPIHandler_ListLayers_AudiencePlayers(t *testing.T) {
	ds := &audienceDrawingSvc{layers: []maps.Layer{{ID: "a", LayerType: "gm"}, {ID: "b", LayerType: "background"}}}
	h := NewMapAPIHandler(nil, &audienceMapSvc{}, ds, &stubCampaignSvcOwnerGate{role: campaigns.RoleOwner})
	key := &APIKey{ID: 1, CampaignID: "camp-1", UserID: "owner-1", IsActive: true, Permissions: []APIKeyPermission{PermRead}}
	for _, tc := range []struct {
		query string
		want  int
	}{{"", 2}, {"?audience=players", 1}} {
		c, rec := newMapAPIContext(http.MethodGet, "/api/v1/campaigns/camp-1/maps/map-1/layers"+tc.query, key)
		if err := h.ListLayers(c); err != nil {
			t.Fatal(err)
		}
		var got []maps.Layer
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if len(got) != tc.want {
			t.Errorf("%q: %d layers, want %d", tc.query, len(got), tc.want)
		}
	}
}
