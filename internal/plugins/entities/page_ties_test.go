package entities

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	emw "github.com/labstack/echo/v5/middleware"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/timeutil"
)

func (m *backlinkGuardSvc) GetEntityTypeByID(context.Context, int) (*EntityType, error) {
	return &EntityType{}, nil
}

// tieStub answers with one tie of each kind.
type tieStub struct{ asked int }

func (s *tieStub) TiedPages(context.Context, *campaigns.CampaignContext, string, string) ([]TiedPage, error) {
	s.asked++
	return []TiedPage{{Label: "In Inventory Of", ID: "p", Name: "Orrin"}}, nil
}

func (s *tieStub) TiedMaps(context.Context, *campaigns.CampaignContext, string, string) ([]TiedMap, error) {
	return []TiedMap{{ID: "m", Name: "Coast"}}, nil
}

func (s *tieStub) TiedNights(context.Context, *campaigns.CampaignContext, string, string, time.Time) (*TiedNight, *TiedNight, error) {
	return &TiedNight{ID: "n1", Name: "Past", Date: "2020-12-05"}, &TiedNight{ID: "n2", Name: "Coming", Date: "2020-12-12"}, nil
}

// The ties of a page go only to someone who may open it, in its own campaign.
func TestTiesAPIIsGuarded(t *testing.T) {
	for _, tc := range []struct {
		name, campaign string
		canView, ok    bool
	}{
		{"another campaign's page", "camp-victim", true, false},
		{"a hidden page", "camp-public", false, false},
		{"a page they may open", "camp-public", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, src := &backlinkGuardSvc{entityCampaign: tc.campaign, canView: tc.canView}, &tieStub{}
			h := NewHandler(svc)
			h.SetTieSource(src)
			e := echo.New()
			e.Use(emw.Recover())
			RegisterRoutes(e, h, guardCampaignSvc{public: true}, guardAuthSvc{})
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/campaigns/camp-public/entities/e1/ties", nil))
			if (rec.Code == http.StatusOK) != tc.ok {
				t.Fatalf("got %d (%q)", rec.Code, rec.Body.String())
			}
			if !tc.ok {
				if src.asked > 0 || strings.Contains(rec.Body.String(), "Orrin") {
					t.Error("the ties were read for someone who may not have them")
				}
				return
			}
			var got struct {
				Rows []tieRow `json:"rows"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			var words []string
			for _, r := range got.Rows {
				words = append(words, r.Label+": "+r.Name+" ("+r.ID+")")
			}
			want := "In inventory of: Orrin (p); Mentioned on: Baron Vex's Secret Ledger (mentioner-1); On the map: Coast (); Last seen: Past (); Next game: Coming ()"
			if s := strings.Join(words, "; "); s != want {
				t.Errorf("rows\n got %s\nwant %s", s, want)
			}
			if got.Rows[3].Line != "5 December 2020" || got.Rows[3].Date != "2020-12-05" || got.Rows[3].DateForm != timeutil.DateLong {
				t.Errorf("the night's day reads %+v", got.Rows[3])
			}
		})
	}
}

// While an owner views as a player, the ties are a player's.
func TestAsPlayerReader(t *testing.T) {
	cc := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c"}, MemberRole: campaigns.RoleOwner, IsDmGranted: true, IsSiteAdmin: true}
	if got := asPlayerReader(cc, true); got.VisibilityRole() != int(campaigns.RolePlayer) || got.CanAuthorDmOnly() || got.IsSiteAdmin {
		t.Errorf("still reads as the owner: %+v", got)
	}
	if cc.MemberRole != campaigns.RoleOwner || asPlayerReader(cc, false) != cc {
		t.Error("the viewer's own context was changed")
	}
}
