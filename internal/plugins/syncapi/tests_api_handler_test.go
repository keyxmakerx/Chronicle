package syncapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

type fakeTests struct {
	called string
	viewer BoardViewer
	step   TestStep
	record TestRecord
	testID string
}

func (f *fakeTests) List(_ context.Context, _ string, v BoardViewer) (any, error) {
	f.called, f.viewer = "list", v
	return []any{}, nil
}

func (f *fakeTests) Get(_ context.Context, _, id string, v BoardViewer) (any, error) {
	f.called, f.viewer, f.testID = "get", v, id
	return map[string]any{}, nil
}

func (f *fakeTests) Tally(_ context.Context, _, id string, v BoardViewer, s TestStep) (any, error) {
	f.called, f.viewer, f.testID, f.step = "tally", v, id, s
	return map[string]any{}, nil
}

func (f *fakeTests) Record(_ context.Context, _, id string, v BoardViewer, r TestRecord) (any, error) {
	f.called, f.viewer, f.testID, f.record = "record", v, id, r
	return map[string]any{}, nil
}

// Tests are the Director's: a player's key is refused before the service,
// a co-DM's key is let through, and every call runs as the key's own user
// whatever ?user= says.
func TestTestsAPI(t *testing.T) {
	members := func() *boardCampaigns {
		return &boardCampaigns{
			roles:  map[string]campaigns.Role{"user-1": campaigns.RoleOwner, "co": campaigns.RolePlayer, "pk": campaigns.RolePlayer},
			grants: map[string]bool{"co": true},
		}
	}
	tests := []struct {
		name    string
		keyUser string
		call    string
		query   string
		body    string
		want    int
		reach   string
		asUser  string
	}{
		{name: "a player's key cannot list tests", keyUser: "pk", call: "list", want: http.StatusForbidden},
		{name: "a player's key cannot count a roll", keyUser: "pk", call: "tally", body: `{"side":"success","step":1}`, want: http.StatusForbidden},
		{name: "a player's key cannot record", keyUser: "pk", call: "record", body: `{"result":"total"}`, want: http.StatusForbidden},
		{name: "the owner lists", keyUser: "user-1", call: "list", want: 200, reach: "list", asUser: "user-1"},
		{name: "a co-DM reads one", keyUser: "co", call: "get", want: 200, reach: "get", asUser: "co"},
		{name: "?user= never changes who a call runs as", keyUser: "user-1", call: "list", query: "user=pk", want: 200, reach: "list", asUser: "user-1"},
		{name: "a roll is passed through", keyUser: "user-1", call: "tally", want: 200, reach: "tally", asUser: "user-1",
			body: `{"side":"success","step":1,"version":3,"roll":{"hero":"Orrin","what":"Medium Reason","total":15,"result":"Success with a consequence"}}`},
		{name: "a tally without a version is refused", keyUser: "user-1", call: "tally", body: `{"side":"success","step":1}`, want: http.StatusBadRequest},
		{name: "a record is passed through", keyUser: "user-1", call: "record", body: `{"result":"total","version":4}`, want: 200, reach: "record", asUser: "user-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &fakeTests{}
			h := NewTestsAPIHandler(svc, members())
			method := http.MethodPost
			if tt.call == "list" || tt.call == "get" {
				method = http.MethodGet
			}
			body := tt.body
			if body == "" && method == http.MethodPost {
				body = "{}"
			}
			c, rec := dmScreenContext(method, body, 1, "testID", "t1")
			GetAPIKey(c).UserID = tt.keyUser
			c.Request().URL.RawQuery = tt.query
			var err error
			switch tt.call {
			case "list":
				err = h.List(c)
			case "get":
				err = h.Get(c)
			case "tally":
				err = h.Tally(c)
			default:
				err = h.Record(c)
			}
			got := rec.Code
			if err != nil {
				got = dmStatusOf(t, err)
			}
			if got != tt.want {
				t.Fatalf("status %d, want %d", got, tt.want)
			}
			if svc.called != tt.reach {
				t.Fatalf("reached %q, want %q", svc.called, tt.reach)
			}
			if tt.reach == "" {
				return
			}
			if svc.viewer.UserID != tt.asUser || !svc.viewer.Director {
				t.Errorf("ran as %+v, want Director %q", svc.viewer, tt.asUser)
			}
			if tt.reach != "list" && svc.testID != "t1" {
				t.Errorf("test id %q", svc.testID)
			}
			if tt.reach == "tally" {
				s := svc.step
				if s.Side != "success" || s.Step != 1 || s.Version == nil || *s.Version != 3 || s.Roll == nil || s.Roll.Hero != "Orrin" || s.Roll.Total != 15 {
					t.Errorf("step = %+v roll = %+v", s, s.Roll)
				}
			}
			if tt.reach == "record" && (svc.record.Result != "total" || svc.record.Version == nil || *svc.record.Version != 4) {
				t.Errorf("record = %+v", svc.record)
			}
		})
	}
}
