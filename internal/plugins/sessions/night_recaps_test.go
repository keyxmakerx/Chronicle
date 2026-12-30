package sessions

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// weekly is a series from 3 Oct 2026.
func weekly() *Session {
	d, rt := "2026-10-03", RecurrenceWeekly
	return &Session{ID: "s1", CampaignID: "camp-1", Status: StatusPlanned, ScheduledDate: &d, IsRecurring: true, RecurrenceType: &rt}
}

func TestResolveNight(t *testing.T) {
	dated := map[string][]DatedRecap{"s1": {{Date: "2026-10-05"}}}
	played := weekly()
	played.Status = StatusCompleted
	moved := weekly()
	moved.Skipped = map[string]bool{"2026-10-17": true}
	d := "2026-10-03"
	once := &Session{ID: "s1", Status: StatusPlanned, ScheduledDate: &d}

	for _, tt := range []struct {
		name    string
		session *Session
		date    string
		slot    string
		wantErr bool
	}{
		{"no date is the row's own", weekly(), "", "", false},
		{"the own date uses the row", weekly(), "2026-10-03", "", false},
		{"a later night has its own record", weekly(), "2026-10-10", "2026-10-10", false},
		{"a day the series does not meet", weekly(), "2026-10-11", "", true},
		{"before the series began", weekly(), "2026-09-26", "", true},
		{"a night moved off the series", moved, "2026-10-17", "", true},
		{"not a date", weekly(), "10/10/2026", "", true},
		{"a date with a time", weekly(), "2026-10-10T00:00", "", true},
		{"a night already written stays readable", weekly(), "2026-10-05", "2026-10-05", false},
		{"and on a played row", played, "2026-10-05", "2026-10-05", false},
		{"a played row has no other nights", played, "2026-10-10", "", true},
		{"a one-off has one night", once, "2026-10-10", "", true},
		{"a one-off's own date", once, "2026-10-03", "", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc := NewSessionService(&mockSessionRepo{nightRecaps: dated}, nil, nil)
			got, err := svc.ResolveNight(context.Background(), tt.session, tt.date)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, want error %v", err, tt.wantErr)
			}
			if err != nil && apperror.SafeCode(err) != http.StatusBadRequest {
				t.Errorf("code = %d", apperror.SafeCode(err))
			}
			if got.Slot != tt.slot {
				t.Errorf("slot = %q, want %q", got.Slot, tt.slot)
			}
		})
	}
}

func TestPageNight(t *testing.T) {
	old := weekly()
	start := "2001-01-06"
	old.ScheduledDate = &start
	ended := weekly()
	end := "2026-10-17"
	ended.RecurrenceEndDate = &end
	for _, tt := range []struct {
		name    string
		session *Session
		today   string
		want    string
	}{
		{"the latest night begun", weekly(), "2026-10-20", "2026-10-17"},
		{"tonight counts", weekly(), "2026-10-17", "2026-10-17"},
		{"nothing begun", weekly(), "2026-10-01", ""},
		{"a series older than the date walk's cap", old, "2026-10-20", "2026-10-17"},
		{"an ended series shows its last night", ended, "2030-01-01", "2026-10-17"},
	} {
		if got := pageNight(tt.session, tt.today); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestOtherRecapNights(t *testing.T) {
	text := "<p>x</p>"
	s := weekly()
	s.RecapHTML = &text
	s.NightRecaps = []DatedRecap{{Date: "2026-10-10", RecapHTML: &text}, {Date: "2026-10-17"}}
	for _, tt := range []struct {
		name  string
		shown string
		write bool
		want  []string
	}{
		{"a reader gets the written nights", "2026-10-24", false, []string{"2026-10-10", "2026-10-03"}},
		{"a writer gets every night begun", "2026-10-24", true, []string{"2026-10-17", "2026-10-10", "2026-10-03"}},
		{"never the one shown", "2026-10-10", false, []string{"2026-10-03"}},
	} {
		if got := otherRecapNights(s, tt.shown, "2026-10-24", tt.write); !slices.Equal(got, tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

// The recap routes read and write the night the date names, refuse a game
// night of another campaign before looking at the date, and judge "hidden
// from you" on that night's recap alone.
func TestRecapRoutesByDate(t *testing.T) {
	hidden := `<p>We met <a data-mention-id="` + recapHiddenPage + `">The vampire duke</a>.</p>`
	open := "<p>open</p>"
	for _, tt := range []struct {
		name, campaign, date string
		role                 campaigns.Role
		code                 int
		wrote                string // the dated record written, "own" for the row
	}{
		{"own night, no date", "camp-1", "", campaigns.RoleScribe, http.StatusOK, "own"},
		{"a later night", "camp-1", "2026-10-10", campaigns.RoleScribe, http.StatusOK, "2026-10-10"},
		{"a night whose copy hides something", "camp-1", "2026-10-17", campaigns.RoleScribe, http.StatusForbidden, ""},
		{"the owner sees it all", "camp-1", "2026-10-17", campaigns.RoleOwner, http.StatusOK, "2026-10-17"},
		{"not a night", "camp-1", "2026-10-11", campaigns.RoleScribe, http.StatusBadRequest, ""},
		{"another campaign's night", "camp-2", "2026-10-10", campaigns.RoleOwner, http.StatusNotFound, ""},
		{"another campaign's, with a bad date", "camp-2", "nonsense", campaigns.RoleOwner, http.StatusNotFound, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			own := false
			repo := &mockSessionRepo{
				findByIDFn: func(context.Context, string) (*Session, error) {
					s := weekly()
					s.RecapHTML = &open
					return s, nil
				},
				updateRecapFn: func(context.Context, string, *string, *string) error { own = true; return nil },
				nightRecaps:   map[string][]DatedRecap{"s1": {{Date: "2026-10-17", RecapHTML: &hidden}}},
			}
			h := NewHandler(NewSessionService(repo, nil, &stubEntityVisibility{}))
			h.SetMentionHider(recapSeesOnly{})
			rec := httptest.NewRecorder()
			c := echo.New().NewContext(httptest.NewRequest(http.MethodPut,
				"/campaigns/"+tt.campaign+"/sessions/s1/recap?date="+tt.date, strings.NewReader(`{"recap_html":"<p>new</p>"}`)), rec)
			c.SetPathValues(echo.PathValues{{Name: "id", Value: tt.campaign}, {Name: "sid", Value: "s1"}})
			c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: tt.campaign}, MemberRole: tt.role, IsMember: true})

			var code int
			if err := h.UpdateRecapAPI(c); err != nil {
				code = apperror.SafeCode(err)
			} else {
				code = rec.Code
			}
			if code != tt.code {
				t.Fatalf("code = %d, want %d", code, tt.code)
			}
			wrote := ""
			if own {
				wrote = "own"
			}
			for _, n := range repo.nightRecaps["s1"] {
				if n.RecapHTML != nil && *n.RecapHTML == "<p>new</p>" {
					wrote = n.Date
				}
			}
			if wrote != tt.wrote {
				t.Errorf("wrote %q, want %q", wrote, tt.wrote)
			}
		})
	}
}

func TestMergeRecords(t *testing.T) {
	rec := func(html, pic string) recapRecord {
		var r recapRecord
		r.html.String, r.html.Valid = html, html != ""
		r.picture.String, r.picture.Valid = pic, pic != ""
		return r
	}
	for _, tt := range []struct {
		name       string
		into, from recapRecord
		want       recapRecord
		ok         bool
	}{
		{"into an empty night", rec("", ""), rec("b", "p"), rec("b", "p"), true},
		{"written text is never replaced", rec("a", ""), rec("b", ""), rec("a", ""), false},
		{"a picture joins the written side", rec("a", ""), rec("", "p"), rec("a", "p"), true},
		{"two pictures are never joined", rec("", "old"), rec("b", "new"), rec("", "old"), false},
		{"the same picture on both is one", rec("a", "p"), rec("", "p"), rec("a", "p"), true},
		{"a second picture is never lost", rec("a", "mine"), rec("", "p"), rec("a", "mine"), false},
	} {
		got, ok := mergeRecords(tt.into, tt.from)
		if ok != tt.ok || got != tt.want {
			t.Errorf("%s: %+v, %v", tt.name, got, ok)
		}
	}
}

// seriesHandler is a weekly series from 3 Oct 2026 with its own recap and one
// for the next week.
func seriesHandler() *Handler {
	one, two := "<p>week one</p>", "<p>week two</p>"
	repo := &mockSessionRepo{
		findByIDFn: func(context.Context, string) (*Session, error) {
			s := weekly()
			s.RecapHTML = &one
			return s, nil
		},
		nightRecaps: map[string][]DatedRecap{"s1": {{Date: "2026-10-10", RecapHTML: &two}}},
	}
	h := NewHandler(NewSessionService(repo, nil, &stubEntityVisibility{}))
	h.SetMentionHider(recapSeesOnly{})
	return h
}

func dateCtx(date string) (*echo.Context, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/campaigns/camp-1/sessions/s1?date="+date, nil), rec)
	c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "sid", Value: "s1"}})
	c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: campaigns.RoleScribe, IsMember: true})
	return c, rec
}

// The editor's load, the calendar's panel and the night's page all answer
// with the recap of the date asked for.
func TestRecapReadersByDate(t *testing.T) {
	h := seriesHandler()
	for name, read := range map[string]func(*echo.Context) error{"editor": h.GetRecapAPI, "night panel": h.NightPageAPI, "page": h.ShowSession} {
		for _, tt := range []struct{ date, want, not string }{
			{"2026-10-10", "week two", "week one"},
			{"2026-10-03", "week one", "week two"},
		} {
			c, rec := dateCtx(tt.date)
			if err := read(c); err != nil {
				t.Fatalf("%s %s: %v", name, tt.date, err)
			}
			body := rec.Body.String()
			if name == "page" {
				// A writer gets the editor, which loads and saves that date.
				if !strings.Contains(body, "/sessions/s1/recap?date="+tt.date) || !strings.Contains(body, "/sessions/s1/picture?date="+tt.date) {
					t.Errorf("page %s: the editor or picture saves elsewhere", tt.date)
				}
				// A player reads the text itself.
				c, rec = dateCtx(tt.date)
				campaigns.GetCampaignContext(c).MemberRole = campaigns.RolePlayer
				if err := read(c); err != nil {
					t.Fatal(err)
				}
				body = rec.Body.String()
			}
			if !strings.Contains(body, tt.want) || strings.Contains(body, tt.not) {
				t.Errorf("%s %s: wrong night's recap", name, tt.date)
			}
		}
		// The page redirects instead; see TestShowSession_RefusedDateRedirects.
		if name == "page" {
			continue
		}
		c, _ := dateCtx("2026-10-11")
		if err := read(c); apperror.SafeCode(err) != http.StatusBadRequest {
			t.Errorf("%s: a date that is not a night: %v", name, err)
		}
	}
}

// A series gives the logbook one entry per written date, each with its own
// place on the page; the row's own date keeps the plain one.
func TestLogbook_Series(t *testing.T) {
	h := NewHandler(NewSessionService(&mockSessionRepo{findByIDFn: func(_ context.Context, id string) (*Session, error) {
		weekly, start := "weekly", "2000-11-21"
		return &Session{ID: id, CampaignID: "camp-1", Status: StatusPlanned, ScheduledDate: &start, IsRecurring: true, RecurrenceType: &weekly}, nil
	}}, nil, &stubEntityVisibility{}))
	h.SetMentionHider(recapSeesOnly{})
	h.SetLogbook(stubLogbook{
		{ID: "s1", Name: "Friday", Date: "2000-11-21", RecapHTML: "<p>a</p>", Repeats: true},
		{ID: "s1", Name: "Friday", Date: "2000-11-28", Slot: "2000-11-28", RecapHTML: "<p>b</p>", Repeats: true},
	}, &stubLogbookPages{})
	c, rec := recapCtx(campaigns.RolePlayer, false, http.MethodGet, "")
	if err := h.Logbook(c); err != nil {
		t.Fatal(err)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`id="night-s1"`, `id="night-s1-2000-11-28"`, `id="lb-h-s1"`, `id="lb-h-s1-2000-11-28"`,
		`href="#night-s1-2000-11-28"`, `sessions/s1?date=2000-11-21`, `sessions/s1?date=2000-11-28`,
	} {
		if strings.Count(body, want) != 1 {
			t.Errorf("%s appears %d times", want, strings.Count(body, want))
		}
	}
}
