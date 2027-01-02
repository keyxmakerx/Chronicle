package syncapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

type fakeWaiting struct{ asked []string }

func (f *fakeWaiting) did(what string) { f.asked = append(f.asked, what) }
func (f *fakeWaiting) Lines(context.Context, string, string) (any, error) {
	f.did("lines")
	return map[string]any{"lines": []string{"Quill has no Stamina"}}, nil
}
func (f *fakeWaiting) Hide(context.Context, string, string, string) error { f.did("hide"); return nil }
func (f *fakeWaiting) Remind(context.Context, string, string, string) error {
	f.did("remind")
	return nil
}
func (f *fakeWaiting) PutBackPreview(context.Context, string, string, string, int64) (any, error) {
	f.did("preview")
	return map[string]any{}, nil
}
func (f *fakeWaiting) PutBack(context.Context, string, string, string, int64) error {
	f.did("put back")
	return nil
}

// Only the Director's view opens any of the module's routes; for the rest the
// provider is never even asked.
func TestWaitingAPI_DirectorOnly(t *testing.T) {
	type call struct {
		name, method, body string
		do                 func(*APIHandler, *echo.Context) error
	}
	calls := []call{
		{"lines", "GET", "", (*APIHandler).GetWaiting},
		{"hide", "POST", `{"key":"hero:q"}`, (*APIHandler).HideWaiting},
		{"remind", "POST", `{"key":"hero:q"}`, (*APIHandler).RemindWaiting},
		{"preview", "GET", "", (*APIHandler).PreviewWaitingPutBack},
		{"put back", "POST", "", (*APIHandler).WaitingPutBack},
	}
	for _, who := range []struct {
		name  string
		keyID int
		role  campaigns.Role
		ok    bool
	}{
		{"the owner's key", 42, campaigns.RoleOwner, true},
		{"a scribe's session", synthKeySessionID, campaigns.RoleScribe, false},
		{"a player's session", synthKeySessionID, campaigns.RolePlayer, false},
		{"a guest's session", synthKeySessionID, campaigns.RoleNone, false},
	} {
		for _, tc := range calls {
			f := &fakeWaiting{}
			h := NewAPIHandler(nil, nil, &dmScreenRoleCampaigns{role: who.role}, nil)
			h.SetWaiting(f)
			c, _ := dmScreenContext(tc.method, tc.body, who.keyID, "entityID", "q", "row", "7")
			err := tc.do(h, c)
			if who.ok {
				if err != nil || len(f.asked) != 1 || f.asked[0] != tc.name {
					t.Errorf("%s, %s: asked %v, %v", who.name, tc.name, f.asked, err)
				}
				continue
			}
			if got := dmStatusOf(t, err); got != http.StatusForbidden || len(f.asked) != 0 {
				t.Errorf("%s, %s: status %d, asked %v", who.name, tc.name, got, f.asked)
			}
		}
	}
}

func TestWaitingAPI_NotWiredIs404(t *testing.T) {
	h := NewAPIHandler(nil, nil, &dmScreenRoleCampaigns{role: campaigns.RoleOwner}, nil)
	c, _ := dmScreenContext(http.MethodGet, "", 42)
	if got := dmStatusOf(t, h.GetWaiting(c)); got != http.StatusNotFound {
		t.Errorf("status %d, want 404", got)
	}
}
