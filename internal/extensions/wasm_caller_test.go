package extensions

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// A member's WASM call carries that member's visibility role into the host
// functions, so a Scribe is never run as the owner.
func TestCallContextCarriesTheCallersRole(t *testing.T) {
	tests := []struct {
		name string
		cc   *campaigns.CampaignContext
		want int
	}{
		{"scribe", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RoleScribe}, int(campaigns.RoleScribe)},
		{"scribe with dm access", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RoleScribe, IsDmGranted: true}, int(campaigns.RoleOwner)},
		{"owner", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RoleOwner}, int(campaigns.RoleOwner)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := echo.New().NewContext(httptest.NewRequest(http.MethodPost, "/", nil), httptest.NewRecorder())
			c.Set("auth_user_id", "u1")
			ctx := (&WASMHandler{}).callContext(c, tt.cc)
			caller, ok := CallerFrom(ctx)
			if !ok || caller.VisibilityRole != tt.want || caller.UserID != "u1" {
				t.Errorf("caller = %+v (ok %v), want role %d user u1", caller, ok, tt.want)
			}
		})
	}
}
