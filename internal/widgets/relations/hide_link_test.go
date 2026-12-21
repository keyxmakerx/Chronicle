package relations

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// A link asked for as hidden is made hidden or refused, never made public.
func TestCreateRelation_HiddenLink(t *testing.T) {
	for _, tt := range []struct {
		name    string
		role    campaigns.Role
		granted bool
		want    int
	}{
		{"scribe", campaigns.RoleScribe, false, http.StatusForbidden},
		{"co-DM", campaigns.RoleScribe, true, http.StatusCreated},
		{"owner", campaigns.RoleOwner, false, http.StatusCreated},
	} {
		t.Run(tt.name, func(t *testing.T) {
			created := 0
			h := NewHandler(scopeRelService{created: &created})
			h.SetEntityGate(relDmGrantGate{campaignOf: map[string]string{"a": "camp-1", "b": "camp-1"}})
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"targetEntityId":"b","relationType":"ally","reverseRelationType":"ally","dmOnly":true}`))
			rec := httptest.NewRecorder()
			c := echo.New().NewContext(req, rec)
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "eid", Value: "a"}})
			c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: tt.role, IsDmGranted: tt.granted, IsMember: true})
			auth.SetSession(c, &auth.Session{UserID: "u"})
			got := rec.Code
			if err := h.CreateRelation(c); err != nil {
				got = apperror.SafeCode(err)
			} else {
				got = rec.Code
			}
			if got != tt.want || (created == 1) != (tt.want == http.StatusCreated) {
				t.Errorf("status %d with %d created, want %d", got, created, tt.want)
			}
		})
	}
}
