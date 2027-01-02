package waiting

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// doorAuth signs in whoever the session cookie names. "guest" came in on a
// guest code.
type doorAuth struct{ auth.AuthService }

func (doorAuth) ValidateSession(_ context.Context, token string) (*auth.Session, error) {
	if uid, ok := strings.CutPrefix(token, "tok-"); ok {
		return &auth.Session{UserID: uid}, nil
	}
	return nil, apperror.NewUnauthorized("no session")
}

// doorCampaigns is a public campaign with an owner, a co-Director, a scribe
// and two players; "guest" is signed in and no member.
type doorCampaigns struct{ campaigns.CampaignService }

func (doorCampaigns) GetByID(context.Context, string) (*campaigns.Campaign, error) {
	return &campaigns.Campaign{ID: "c", IsPublic: true, Settings: `{"dm_grant_ids":["co"]}`}, nil
}

func (doorCampaigns) GetMember(_ context.Context, _, userID string) (*campaigns.CampaignMember, error) {
	r, ok := map[string]campaigns.Role{"dm": campaigns.RoleOwner, "co": campaigns.RolePlayer, "scribe": campaigns.RoleScribe,
		"devin": campaigns.RolePlayer, "priya": campaigns.RolePlayer}[userID]
	if !ok {
		return nil, apperror.NewNotFound("not a member")
	}
	return &campaigns.CampaignMember{UserID: userID, Role: r}, nil
}

type doorReader struct{}

func (doorReader) Zone(context.Context, string) *time.Location { return time.UTC }
func (doorReader) Memberships(_ context.Context, userID string, _ int) ([]Membership, error) {
	m, err := doorCampaigns{}.GetMember(context.Background(), "c", userID)
	if err != nil {
		return nil, nil
	}
	return []Membership{{CampaignID: "c", Name: "The Toll Road",
		Viewer: Viewer{UserID: userID, Director: userID == "dm" || userID == "co", Owner: m.Role >= campaigns.RoleOwner}}}, nil
}

type doorPutter struct{ wrote int }

func (*doorPutter) Preview(context.Context, string, string, int64) (*PutBack, error) {
	return &PutBack{Name: "Sorrel", Values: []PutBackValue{{"Stamina", "21"}}}, nil
}
func (p *doorPutter) PutBack(context.Context, string, string, int64, string) error {
	p.wrote++
	return nil
}

func door(t *testing.T) (*echo.Echo, *world, *doorPutter) {
	t.Helper()
	w := full()
	day := time.Now().UTC().AddDate(0, 0, 1).Format("2006-01-02")
	w.night = &Night{Key: "n", Date: day}
	w.emptied = []Emptied{{EntityID: "ogre2", Name: "Mill keeper", RowID: 7, Lost: []Need{{"stamina", "Stamina"}}, At: time.Now()}}
	p := &doorPutter{}
	e := echo.New()
	e.HTTPErrorHandler = func(c *echo.Context, err error) { _ = c.NoContent(apperror.SafeCode(err)) }
	RegisterRoutes(e, NewHandler(build(w, newRepo()), doorReader{}, p), doorCampaigns{}, doorAuth{})
	return e, w, p
}

func knock(e *echo.Echo, method, path, user string, asPlayer bool, form url.Values) (int, string) {
	req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if user != "" {
		req.AddCookie(&http.Cookie{Name: "chronicle_session", Value: "tok-" + user})
	}
	if asPlayer {
		req.AddCookie(&http.Cookie{Name: "chronicle_view_as_player", Value: "c"})
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// Everything the full list holds, to check what each reader gets of it.
var doorWords = []string{"Quill", "Sorrel", "River ogre", "Mill keeper", "Your AI"}

func TestDoorsListAndBadge(t *testing.T) {
	for _, tc := range []struct {
		name, user string
		asPlayer   bool
		sees       []string
		badge      string // "" for none
	}{
		{"owner", "dm", false, doorWords, "5"},
		{"co-Director has no owner-only line", "co", false, doorWords[:4], "4"},
		{"scribe plays no hero", "scribe", false, nil, ""},
		{"the hero's player", "devin", false, []string{"Quill"}, "1"},
		{"another player", "priya", false, []string{"Sorrel"}, "1"},
		{"owner viewing as a player", "dm", true, nil, ""},
		{"co-Director viewing as a player", "co", true, nil, ""},
	} {
		for _, base := range []string{"/campaigns/c/waiting", "/waiting"} {
			if tc.asPlayer && base == "/waiting" {
				continue // the preview belongs to the campaign it was turned on in
			}
			e, _, _ := door(t)
			code, body := knock(e, "GET", base+"/list", tc.user, tc.asPlayer, nil)
			if code != http.StatusOK {
				t.Errorf("%s: %s/list: status %d", tc.name, base, code)
			}
			for _, w := range doorWords {
				want := false
				for _, s := range tc.sees {
					want = want || s == w
				}
				if strings.Contains(body, w) != want {
					t.Errorf("%s: %s/list: %q shown %v, want %v", tc.name, base, w, !want, want)
				}
			}
			_, badge := knock(e, "GET", base+"/badge", tc.user, tc.asPlayer, nil)
			if tc.badge == "" && badge != "" || tc.badge != "" && !strings.Contains(badge, `data-wait-count="`+tc.badge+`"`) {
				t.Errorf("%s: %s/badge: %q, want %q", tc.name, base, badge, tc.badge)
			}
		}
	}
}

func TestDoorsShutToOutsiders(t *testing.T) {
	e, _, _ := door(t)
	for _, user := range []string{"", "guest"} {
		for _, path := range []string{"", "/list", "/badge"} {
			if code, body := knock(e, "GET", "/campaigns/c/waiting"+path, user, false, nil); code == http.StatusOK {
				t.Errorf("%q opened %q: %s", user, path, body)
			}
		}
	}
	if _, body := knock(e, "GET", "/waiting/list", "guest", false, nil); strings.Contains(body, "data-wfy=") {
		t.Errorf("a guest's bell lists %s", body)
	}
}

// The page itself holds no line: it fetches the same list as the bell.
func TestDoorPageCarriesNoLines(t *testing.T) {
	e, _, _ := door(t)
	code, body := knock(e, "GET", "/campaigns/c/waiting", "devin", false, nil)
	if code != http.StatusOK || !strings.Contains(body, `data-url="/campaigns/c/waiting/list"`) {
		t.Fatalf("page: %d", code)
	}
	for _, w := range doorWords {
		if strings.Contains(body, w) {
			t.Errorf("page holds %q", w)
		}
	}
}

func TestDoorsButtons(t *testing.T) {
	quill, sorrel := url.Values{"key": {"hero:quill"}}, url.Values{"key": {"hero:sorrel"}}
	for _, tc := range []struct {
		name, method, path, user string
		asPlayer                 bool
		form                     url.Values
		ok                       bool
	}{
		{"player puts off their own hero", "POST", "/hide", "devin", false, quill, true},
		{"player can't touch another's", "POST", "/hide", "devin", false, sorrel, false},
		{"player can't touch a Director's line", "POST", "/hide", "devin", false, url.Values{"key": {"creature:ogre"}}, false},
		{"co-Director reminds", "POST", "/remind", "co", false, quill, true},
		{"player can't remind", "POST", "/remind", "priya", false, quill, false},
		{"scribe can't remind", "POST", "/remind", "scribe", false, quill, false},
		{"no reminding while viewing as a player", "POST", "/remind", "dm", true, quill, false},
		{"Director reads a put-back", "GET", "/put-back/ogre2/7", "co", false, nil, true},
		{"player can't read one", "GET", "/put-back/ogre2/7", "devin", false, nil, false},
		{"scribe can't put back", "POST", "/put-back/ogre2/7", "scribe", false, nil, false},
		{"not while viewing as a player", "POST", "/put-back/ogre2/7", "dm", true, nil, false},
		{"Director puts back", "POST", "/put-back/ogre2/7", "dm", false, nil, true},
	} {
		e, _, p := door(t)
		code, body := knock(e, tc.method, "/campaigns/c/waiting"+tc.path, tc.user, tc.asPlayer, tc.form)
		if ok := code < 300; ok != tc.ok {
			t.Errorf("%s: status %d", tc.name, code)
		}
		if wrote := p.wrote > 0; wrote != (tc.ok && tc.method == "POST" && strings.HasPrefix(tc.path, "/put-back")) {
			t.Errorf("%s: wrote %v", tc.name, wrote)
		}
		if tc.ok && tc.method == "GET" && !strings.Contains(body, "21") {
			t.Errorf("%s: the value is not shown: %s", tc.name, body)
		}
	}
}
