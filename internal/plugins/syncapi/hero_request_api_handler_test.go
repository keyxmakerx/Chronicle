package syncapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

type fakeHeroRequests struct {
	did, user, message string
	id                 int64
}

func (f *fakeHeroRequests) Waiting(_ context.Context, _, userID string) (any, int, error) {
	f.did, f.user = "list", userID
	return []map[string]any{{"id": 7}}, 1, nil
}

func (f *fakeHeroRequests) Allow(_ context.Context, _, userID string, id int64) (any, error) {
	f.did, f.user, f.id = "allow", userID, id
	return map[string]bool{"heroUpdated": true}, nil
}

func (f *fakeHeroRequests) Suggest(_ context.Context, _, userID string, id int64, message string) error {
	f.did, f.user, f.id, f.message = "suggest", userID, id, message
	return nil
}

// Answering a pick is the Director's act, so only the owner's or a co-DM's
// key reaches the service.
func TestHeroRequestAPI(t *testing.T) {
	owner := &cutsceneCampaigns{role: campaigns.RoleOwner}
	scribe := &cutsceneCampaigns{role: campaigns.RoleScribe}
	coDM := &cutsceneCampaigns{role: campaigns.RolePlayer, granted: true}
	tests := []struct {
		name   string
		svc    *cutsceneCampaigns
		act    string
		id     string
		body   string
		want   int
		called string
	}{
		{"the owner's key lists", owner, "list", "", "", http.StatusOK, "list"},
		{"a co-DM's key allows", coDM, "allow", "7", "", http.StatusOK, "allow"},
		{"the owner's key suggests", owner, "suggest", "7", `{"message":"Try the Fury"}`, http.StatusNoContent, "suggest"},
		{"a scribe's key lists", scribe, "list", "", "", http.StatusForbidden, ""},
		{"a scribe's key allows", scribe, "allow", "7", "", http.StatusForbidden, ""},
		{"a scribe's key suggests", scribe, "suggest", "7", `{}`, http.StatusForbidden, ""},
		{"an id that is no number", owner, "allow", "x", "", http.StatusBadRequest, ""},
		{"a note that is not JSON", owner, "suggest", "7", "no", http.StatusBadRequest, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := &fakeHeroRequests{}
			h := NewHeroRequestAPIHandler(api, tt.svc)
			c, rec := dmScreenContext(http.MethodPost, tt.body, 1, "requestID", tt.id)
			got := 0
			if err := map[string]func(*echo.Context) error{"list": h.Waiting, "allow": h.Allow, "suggest": h.Suggest}[tt.act](c); err != nil {
				got = dmStatusOf(t, err)
			} else {
				got = rec.Code
			}
			if got != tt.want || api.did != tt.called {
				t.Fatalf("status %d and called %q, want %d and %q", got, api.did, tt.want, tt.called)
			}
			if tt.called == "" {
				return
			}
			if api.user != "user-1" || (tt.act != "list" && api.id != 7) || (tt.act == "suggest" && api.message != "Try the Fury") {
				t.Errorf("service got %+v", api)
			}
		})
	}
}
