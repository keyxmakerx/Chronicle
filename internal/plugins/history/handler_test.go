package history

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// grantRepo answers HasGrant from a set; everything else is unused here.
type grantRepo struct {
	Repository
	granted map[string]bool
}

func (g grantRepo) HasGrant(_ context.Context, _, userID string, _ time.Time) (bool, error) {
	return g.granted[userID], nil
}

// Only the Director team and members they let in open the history; the
// Director team renames and gives access; only the owner goes back and deletes.
func TestHandlerGuard(t *testing.T) {
	svc := &Service{repo: grantRepo{granted: map[string]bool{"let-in": true}}, now: time.Now}
	h := NewHandler(svc, nil, nil)
	camp := &campaigns.Campaign{ID: "c1"}
	cases := []struct {
		name                 string
		user                 string
		cc                   *campaigns.CampaignContext
		see, director, owner bool
	}{
		{"owner", "o", &campaigns.CampaignContext{Campaign: camp, MemberRole: campaigns.RoleOwner}, true, true, true},
		{"co-DM", "co", &campaigns.CampaignContext{Campaign: camp, MemberRole: campaigns.RolePlayer, IsDmGranted: true}, true, true, false},
		{"player", "p", &campaigns.CampaignContext{Campaign: camp, MemberRole: campaigns.RolePlayer}, false, false, false},
		{"scribe", "s", &campaigns.CampaignContext{Campaign: camp, MemberRole: campaigns.RoleScribe}, false, false, false},
		{"player let in", "let-in", &campaigns.CampaignContext{Campaign: camp, MemberRole: campaigns.RolePlayer}, true, false, false},
		{"let in but no longer a member", "let-in", &campaigns.CampaignContext{Campaign: camp, MemberRole: campaigns.RoleNone}, false, false, false},
	}
	e := echo.New()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := e.NewContext(httptest.NewRequest("GET", "/", nil), httptest.NewRecorder())
			c.Set("campaign_context", tc.cc)
			c.Set("auth_user_id", tc.user)
			_, err := h.guard(c, needSee)
			if (err == nil) != tc.see {
				t.Errorf("see: err=%v, want allowed=%v", err, tc.see)
			}
			_, err = h.guard(c, needDirector)
			if (err == nil) != tc.director {
				t.Errorf("director: err=%v, want allowed=%v", err, tc.director)
			}
			_, err = h.guard(c, needOwner)
			if (err == nil) != tc.owner {
				t.Errorf("owner (go back, delete): err=%v, want allowed=%v", err, tc.owner)
			}
		})
	}
}

// The list merges save points, times the campaign went back and changes,
// newest first, cut into days in the viewer's zone; a tab hides other areas'
// changes but never the save points.
func TestHistoryRows(t *testing.T) {
	loc := time.FixedZone("x", 2*3600)
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	v := PageView{
		Loc: loc, Now: now,
		Points:  []SavePoint{{ID: "sp", Name: "Before the siege", Kind: KindYours, CreatedAt: now.Add(-2 * time.Hour)}},
		Rewinds: []Rewind{{ID: "rw", Status: RewindDone, StartedAt: now.Add(-1 * time.Hour)}},
		Activity: []Activity{
			{At: now.Add(-30 * time.Minute), Words: "edited Saltreach", Area: "page"},
			{At: now.Add(-25 * time.Hour), Words: "moved the calendar", Area: "dates"},
			{At: now.Add(-24 * 4 * time.Hour), Words: "changed Tyne’s sheet", Area: "sheet"},
		},
	}
	days := historyRows(v)
	if len(days) != 3 || days[0].Label != "Today" || days[1].Label != "Yesterday" || days[2].Label != "" || days[2].Key != "2026-12-01" {
		t.Fatalf("days = %+v", days)
	}
	today := days[0].Rows
	if len(today) != 3 || today[0].Kind != RowChange || today[1].Kind != RowRewind || today[2].Kind != RowSavePoint {
		t.Fatalf("today's rows out of order: %+v", today)
	}

	v.Filter = "dates"
	days = historyRows(v)
	var kinds []RowKind
	for _, d := range days {
		for _, r := range d.Rows {
			kinds = append(kinds, r.Kind)
			if r.Kind == RowChange && r.Change.Area != "dates" {
				t.Errorf("dates tab shows a %s change", r.Change.Area)
			}
		}
	}
	if len(kinds) != 3 {
		t.Errorf("dates tab should keep the save point and rewind beside its one change, got %v", kinds)
	}

	since := changesSince(v.Activity, now.Add(-2*time.Hour), true)
	if since.Total != 1 || since.ByArea["page"] != 1 || since.AtLeast {
		t.Errorf("changesSince = %+v", since)
	}
	if cut := changesSince(v.Activity[:1], now.Add(-2*time.Hour), true); !cut.AtLeast {
		t.Error("a list that stops short of the save point should say the count is cut")
	}
	if got := sinceLine(SinceCount{ByArea: map[string]int{"page": 2, "sheet": 1}}); got != "1 sheet change · 2 page changes" {
		t.Errorf("sinceLine = %q", got)
	}
}
