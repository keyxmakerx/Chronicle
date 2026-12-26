package tablelimits

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

func request(t *testing.T, s Service, do func(*Handler) echo.HandlerFunc, cc *campaigns.CampaignContext, user string, preview bool, body string) (string, error) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/campaigns/c1/table-limits", strings.NewReader(body))
	if preview {
		req.AddCookie(&http.Cookie{Name: "chronicle_view_as_player", Value: "c1"})
	}
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	auth.SetSession(c, &auth.Session{UserID: user})
	c.Set("campaign_context", cc)
	err := do(NewHandler(s))(c)
	return rec.Body.String(), err
}

func member(role campaigns.Role, granted bool) *campaigns.CampaignContext {
	return &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: role, IsMember: true, IsDmGranted: granted}
}

// TestPageShowsWhose: what each viewer's page holds, with one limit set by a
// player and one by the co-DM.
func TestPageShowsWhose(t *testing.T) {
	s, repo, _ := newSvc()
	repo.rows["u-pat"] = []Row{{Own: true, Topic: "PATS-WORDS", Level: No}}
	repo.rows["u-co"] = []Row{{Own: true, Topic: "COS-WORDS", Level: Fade}}
	for _, tt := range []struct {
		name      string
		cc        *campaigns.CampaignContext
		user      string
		preview   bool
		pats, cos bool
	}{
		{"player", member(campaigns.RolePlayer, false), "u-pat", false, true, false},
		{"other player", member(campaigns.RolePlayer, false), "u-quinn", false, false, false},
		{"scribe", member(campaigns.RoleScribe, false), "u-sam", false, false, false},
		{"co-DM", member(campaigns.RolePlayer, true), "u-co", false, true, true},
		{"owner", member(campaigns.RoleOwner, false), "u-own", false, true, true},
		{"owner as a player", member(campaigns.RoleOwner, false), "u-own", true, false, false},
		{"co-DM as a player", member(campaigns.RolePlayer, true), "u-co", true, false, false},
		// The cookie is the DM team's; a player who sets it changes nothing.
		{"player with the cookie", member(campaigns.RolePlayer, false), "u-pat", true, true, false},
	} {
		html, err := request(t, s, func(h *Handler) echo.HandlerFunc { return h.Page }, tt.cc, tt.user, tt.preview, "")
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if got := strings.Contains(html, "PATS-WORDS"); got != tt.pats {
			t.Errorf("%s sees the player's words = %v, want %v", tt.name, got, tt.pats)
		}
		if got := strings.Contains(html, "COS-WORDS"); got != tt.cos {
			t.Errorf("%s sees the co-DM's words = %v, want %v", tt.name, got, tt.cos)
		}
		for _, id := range []string{"u-pat", "u-co"} {
			if strings.Contains(html, id) && id != tt.user {
				t.Errorf("%s: the page carries %s", tt.name, id)
			}
		}
		if editable := strings.Contains(html, `data-widget="table-limits"`); tt.preview && tt.name != "player with the cookie" && editable {
			t.Errorf("%s can set limits", tt.name)
		}
	}
}

// TestSetOnlyForTheCaller: a body can't name someone else.
func TestSetOnlyForTheCaller(t *testing.T) {
	s, repo, _ := newSvc()
	if _, err := request(t, s, func(h *Handler) echo.HandlerFunc { return h.Set }, member(campaigns.RolePlayer, false), "u-pat", false,
		`{"topic":"torture","level":"no","userId":"u-quinn","user_id":"u-quinn"}`); err != nil {
		t.Fatal(err)
	}
	if len(repo.rows["u-pat"]) != 1 || len(repo.rows["u-quinn"]) != 0 {
		t.Errorf("rows = %+v", repo.rows)
	}
}
