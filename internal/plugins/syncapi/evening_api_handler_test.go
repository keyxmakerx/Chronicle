package syncapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

type fakeEvening struct{ did, user, session, body string }

func (f *fakeEvening) Tonight(_ context.Context, _ string, v BoardViewer) (any, error) {
	f.did, f.user = "tonight", v.UserID
	return map[string]any{"evening": nil}, nil
}

func (f *fakeEvening) Evening(_ context.Context, _, sid, do string, v BoardViewer, body json.RawMessage) (any, error) {
	f.did, f.user, f.session, f.body = do, v.UserID, sid, string(body)
	return map[string]any{}, nil
}

// Ending the night is the Director's: a player's key reaches nothing, and a
// co-DM's call runs as the co-DM.
func TestEveningAPI(t *testing.T) {
	members := &boardCampaigns{
		roles:  map[string]campaigns.Role{"user-1": campaigns.RoleOwner, "co": campaigns.RolePlayer, "pk": campaigns.RolePlayer},
		grants: map[string]bool{"co": true},
	}
	for _, tt := range []struct {
		name, user, do, body string
		want                 int
	}{
		{"a player cannot read tonight", "pk", "tonight", "", http.StatusForbidden},
		{"a player cannot read a night", "pk", EveningRead, "", http.StatusForbidden},
		{"a player cannot end it", "pk", EveningEnd, `{}`, http.StatusForbidden},
		{"the owner reads tonight", "user-1", "tonight", "", 200},
		{"a co-DM ends it", "co", EveningEnd, `{"date":"2026-10-10"}`, 200},
		{"a body that is not JSON", "user-1", EveningAnswer, `nope`, http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc := &fakeEvening{}
			h := NewEveningAPIHandler(svc, members, "sessions")
			method := http.MethodPost
			if tt.body == "" {
				method = http.MethodGet
			}
			c, rec := dmScreenContext(method, tt.body, 1, "sessionID", "s1")
			GetAPIKey(c).UserID = tt.user
			call := h.Tonight
			if tt.do != "tonight" {
				call = h.Call(tt.do)
			}
			err := call(c)
			if tt.want != 200 {
				if apperror.SafeCode(err) != tt.want || svc.did != "" {
					t.Fatalf("err = %v, reached %q", err, svc.did)
				}
				return
			}
			if err != nil || rec.Code != 200 || svc.did != tt.do || svc.user != tt.user {
				t.Fatalf("err = %v, code %d, %+v", err, rec.Code, svc)
			}
			if tt.body != "" && (svc.body != tt.body || svc.session != "s1") {
				t.Errorf("passed %+v", svc)
			}
		})
	}
}
