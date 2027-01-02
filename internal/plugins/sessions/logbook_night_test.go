package sessions

// What one night's chapter holds for each reader and each state of the night,
// and that the night's old address leads to it.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// reader is who a chapter is drawn for.
type reader struct {
	role    campaigns.Role
	codm    bool
	visitor bool
	user    string
	date    string
	write   bool
}

// nightHandler serves one session from a repository that holds only it.
func nightHandler(s *Session) *Handler {
	h := NewHandler(NewSessionService(&mockSessionRepo{
		findByIDFn: func(context.Context, string) (*Session, error) { c := *s; return &c, nil },
		listSessionEntitiesFn: func(context.Context, string) ([]SessionEntity, error) {
			return s.Entities, nil
		},
		listAttendeesFn: func(context.Context, string) ([]Attendee, error) { return s.Attendees, nil },
	}, nil, &stubEntityVisibility{}))
	h.SetMentionHider(recapSeesOnly{})
	h.SetLogbook(stubLogbook{}, &stubLogbookPages{})
	return h
}

func nightCtx(r reader, target string) (*echo.Context, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, target, nil), rec)
	c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "sid", Value: "s1"}})
	c.Set("campaign_context", &campaigns.CampaignContext{
		Campaign:   &campaigns.Campaign{ID: "camp-1", Name: "Camp"},
		MemberRole: r.role, IsDmGranted: r.codm, IsMember: !r.visitor,
	})
	if r.user != "" {
		auth.SetSession(c, &auth.Session{UserID: r.user})
	}
	return c, rec
}

// nightFragment draws one night's chapter as the reader.
func nightFragment(t *testing.T, h *Handler, sessionID string, r reader) string {
	t.Helper()
	target := "/campaigns/camp-1/logbook/night?session=" + sessionID + "&date=" + r.date
	if r.write {
		target += "&write=1"
	}
	c, rec := nightCtx(r, target)
	if err := h.LogbookNightFragment(c); err != nil {
		t.Fatalf("LogbookNightFragment: %v", err)
	}
	return rec.Body.String()
}

func dayFromNow(n int) *string {
	d := time.Now().UTC().AddDate(0, 0, n).Format("2006-01-02")
	return &d
}

// A completed night offers the Director "Level up the party?", and nobody
// else, and nothing for a night still ahead.
func TestLogbookNight_LevelUpNotice(t *testing.T) {
	tests := []struct {
		name   string
		status string
		who    reader
		want   bool
	}{
		{"owner, completed night", StatusCompleted, reader{role: campaigns.RoleOwner}, true},
		{"co-DM, completed night", StatusCompleted, reader{role: campaigns.RoleScribe, codm: true}, true},
		{"owner, night still ahead", StatusPlanned, reader{role: campaigns.RoleOwner}, false},
		{"owner, cancelled night", StatusCancelled, reader{role: campaigns.RoleOwner}, false},
		{"scribe, completed night", StatusCompleted, reader{role: campaigns.RoleScribe}, false},
		{"player, completed night", StatusCompleted, reader{role: campaigns.RolePlayer}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			date := "2020-11-13"
			s := &Session{ID: "s1", CampaignID: "camp-1", Name: "The Dark Lighthouse", Status: tt.status, ScheduledDate: &date}
			out := nightFragment(t, nightHandler(s), "s1", tt.who)
			if got := strings.Contains(out, "data-dms-levelup"); got != tt.want {
				t.Fatalf("notice shown = %v, want %v", got, tt.want)
			}
			if !tt.want {
				return
			}
			if !strings.Contains(out, "Played. Level up the party?") {
				t.Error("the notice's words are missing")
			}
			i := strings.Index(out, "data-dms-levelup")
			tag := out[strings.LastIndex(out[:i], "<button"):]
			tag = tag[:strings.Index(tag, ">")]
			if !strings.Contains(tag, "onclick=\"(function(") || strings.Contains(tag, "__templ_") {
				t.Errorf("the control must carry an inline IIFE handler: %s", tag)
			}
		})
	}
}

type fakeLookBack struct{ n int }

func (f fakeLookBack) NightLookBack(context.Context, string, string) (int, string, error) {
	return f.n, "/campaigns/camp-1/calendar/look-back", nil
}

// A completed night tells the owner, and nobody else, how many calendar events
// with a bell went by.
func TestLogbookNight_LookBackNotice(t *testing.T) {
	tests := []struct {
		name   string
		status string
		who    reader
		n      int
		want   string
	}{
		{"owner, one waiting", StatusCompleted, reader{role: campaigns.RoleOwner}, 1, "One event with a bell went by."},
		{"owner, several waiting", StatusCompleted, reader{role: campaigns.RoleOwner}, 3, "3 events with a bell went by."},
		{"owner, none waiting", StatusCompleted, reader{role: campaigns.RoleOwner}, 0, ""},
		{"owner, night still ahead", StatusPlanned, reader{role: campaigns.RoleOwner}, 3, ""},
		{"co-DM", StatusCompleted, reader{role: campaigns.RoleScribe, codm: true}, 3, ""},
		{"player", StatusCompleted, reader{role: campaigns.RolePlayer}, 3, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			date := "2020-11-13"
			s := &Session{ID: "s1", CampaignID: "camp-1", Name: "The Dark Lighthouse", Status: tt.status, ScheduledDate: &date}
			h := nightHandler(s)
			h.SetLookBackFinder(fakeLookBack{tt.n})
			out := nightFragment(t, h, "s1", tt.who)
			if got := strings.Contains(out, "look-back-notice"); got != (tt.want != "") {
				t.Fatalf("notice shown = %v, want %q", got, tt.want)
			}
			if tt.want != "" && (!strings.Contains(out, tt.want) || !strings.Contains(out, `href="/campaigns/camp-1/calendar/look-back"`)) {
				t.Errorf("the notice lacks its words or its link")
			}
		})
	}
}

// Every member is asked, one who joined after the night was made included; a
// night that is over or called off asks nothing, and nor does it ask a visitor.
func TestLogbookNight_WhoIsAsked(t *testing.T) {
	const button = `data-cu-status="accepted"`
	members := []campaigns.CampaignMember{
		{UserID: "owner", DisplayName: "Ana"}, {UserID: "player-1", DisplayName: "Bo"}, {UserID: "newcomer", DisplayName: "Cy"},
	}
	attendees := []Attendee{{UserID: "owner", Status: RSVPAccepted}, {UserID: "player-1", Status: RSVPAccepted}}
	member := func(user string) reader { return reader{role: campaigns.RolePlayer, user: user} }
	tests := []struct {
		name    string
		status  string
		date    *string
		rows    []Attendee
		who     reader
		asked   bool
		pressed bool
	}{
		{"a late joiner with no row", StatusPlanned, nil, attendees, member("newcomer"), true, false},
		{"nobody has a row", StatusPlanned, nil, nil, member("player-1"), true, false},
		{"a given answer stays pressed", StatusPlanned, nil, attendees, member("player-1"), true, true},
		{"a night still ahead", StatusPlanned, dayFromNow(4), attendees, member("player-1"), false, false},
		{"a visitor", StatusPlanned, nil, attendees, reader{role: campaigns.RolePlayer, visitor: true}, false, false},
		{"a night marked Played", StatusPlanned, dayFromNow(-4), attendees, member("player-1"), false, false},
		{"a completed night", StatusCompleted, nil, attendees, member("player-1"), false, false},
		{"a cancelled night", StatusCancelled, dayFromNow(4), attendees, member("player-1"), false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Session{ID: "s1", CampaignID: "camp-1", Name: "Night", Status: tt.status, ScheduledDate: tt.date, Attendees: tt.rows}
			h := nightHandler(s)
			h.SetMemberLister(&stubMemberLister{members: members})
			who := tt.who
			if tt.date != nil {
				who.date = *tt.date
			}
			out := nightFragment(t, h, "s1", who)
			// A dated night's answers come from the nights query, which this
			// repository leaves empty; TestDB_LogbookAsks covers it.
			if got := strings.Contains(out, button); got != tt.asked {
				t.Errorf("answer buttons shown = %v, want %v", got, tt.asked)
			}
			if got := strings.Contains(out, `aria-pressed="true">Going`); got != tt.pressed {
				t.Errorf("Going pressed = %v, want %v", got, tt.pressed)
			}
		})
	}
}

func TestMyAnswer(t *testing.T) {
	if got := myAnswer(nil); got != "" {
		t.Errorf("no night = %q", got)
	}
	if got := myAnswer(&GameNight{}); got != "" {
		t.Errorf("no row of one's own = %q", got)
	}
	if got := myAnswer(&GameNight{Mine: &NightAnswer{Answer: NightMaybe}}); got != NightMaybe {
		t.Errorf("stored answer = %q", got)
	}
}

// htmx removes script tags from swapped content, so the edit dialog and the
// real date fold are widget mounts with their state in the markup.
func TestLogbookNight_WorksAfterASwap(t *testing.T) {
	s := &Session{ID: "s1", CampaignID: "camp-1", Name: "Night one", Status: StatusCompleted}
	h := nightHandler(s)
	out := nightFragment(t, h, "s1", reader{role: campaigns.RoleOwner})
	for _, want := range []string{`data-widget="session-edit"`, `<option value="completed" selected>`} {
		if !strings.Contains(out, want) {
			t.Errorf("lacks %s", want)
		}
	}
	if strings.Contains(out, "<script") {
		t.Error("the chapter carries a script tag")
	}

	s.Status = StatusPlanned
	h = nightHandler(s)
	h.SetWorldDateWorder(fakeWorder{words: "14 Hammer, 1492"})
	y, m, d := 1492, 3, 14
	s.CalendarYear, s.CalendarMonth, s.CalendarDay = &y, &m, &d
	out = nightFragment(t, h, "s1", reader{role: campaigns.RoleScribe})
	at := strings.Index(out, `data-testid="set-real-date"`)
	if at < 0 {
		t.Fatal("no real date fold on a date-less night for a Scribe")
	}
	card := out[at:]
	card = card[:strings.Index(card, "Save the date")]
	for _, want := range []string{`data-widget="night-date"`, `data-night-date-input`, `data-night-date-save`} {
		if !strings.Contains(out, want) {
			t.Errorf("lacks %s", want)
		}
	}
	if strings.Contains(card, "onclick") || strings.Contains(card, "<script") {
		t.Error("the real date fold has an inline handler or script tag")
	}
}

// The tools follow the role each route asks for, and nothing of them is in a
// player's page.
func TestLogbookNight_Tools(t *testing.T) {
	const written = "<p>The vault door was a mimic</p>"
	tools := []string{"data-lb-write", "Change who came", "Edit night", "Mark complete", "Move to the Trash",
		`data-widget="session-edit"`, `data-widget="night-picture"`, `data-widget="editor"`, "/recap", "/presence"}
	tests := []struct {
		name string
		who  reader
		has  []string
		not  []string
	}{
		{"player", reader{role: campaigns.RolePlayer, write: true}, nil, tools},
		{"owner", reader{role: campaigns.RoleOwner}, []string{"Edit the recap", "Edit night", "Mark complete", "Move to the Trash"}, []string{`data-widget="editor"`}},
		{"owner writing", reader{role: campaigns.RoleOwner, write: true}, []string{`data-widget="editor"`, "Done writing", `data-start-editing="true"`}, []string{"Edit the recap", "Edit night", "Move to the Trash"}},
		{"scribe", reader{role: campaigns.RoleScribe}, []string{"Edit the recap", "Edit night"}, []string{"Move to the Trash"}},
		{"co-DM player", reader{role: campaigns.RolePlayer, codm: true, write: true}, []string{"Edit night", "Move to the Trash"}, []string{`data-widget="editor"`, "data-lb-write"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recap := written
			date := "2020-11-13"
			s := &Session{ID: "s1", CampaignID: "camp-1", Name: "Night", Status: StatusPlanned, ScheduledDate: &date, RecapHTML: &recap}
			out := nightFragment(t, nightHandler(s), "s1", tt.who)
			if !strings.Contains(out, "mimic") && !strings.Contains(out, `data-widget="editor"`) {
				t.Error("the recap is gone")
			}
			for _, want := range tt.has {
				if !strings.Contains(out, want) {
					t.Errorf("lacks %q", want)
				}
			}
			for _, not := range tt.not {
				if strings.Contains(out, not) {
					t.Errorf("holds %q", not)
				}
			}
		})
	}
}

// Ending the night stands on its page for the owner and co-Directors alone, in
// place of Mark complete, and folds behind a word once it is played.
func TestLogbookNight_Evening(t *testing.T) {
	const widget, fold = `data-widget="evening"`, "The evening</button>"
	past, ahead := "2020-11-13", *dayFromNow(3)
	owner := reader{role: campaigns.RoleOwner}
	tests := []struct {
		name   string
		who    reader
		date   string
		status string
		has    []string
		not    []string
	}{
		{"owner", owner, past, StatusPlanned, []string{widget, `data-date="2020-11-13"`, "/sessions/s1/evening"}, []string{"Mark complete", fold}},
		{"co-Director", reader{role: campaigns.RolePlayer, codm: true}, past, StatusPlanned, []string{widget}, nil},
		{"played", owner, past, StatusCompleted, []string{widget, fold}, []string{"lb-evening"}},
		{"cancelled", owner, past, StatusCancelled, nil, []string{widget, fold}},
		{"still ahead", owner, ahead, StatusPlanned, nil, []string{widget, fold}},
		{"scribe", reader{role: campaigns.RoleScribe}, past, StatusPlanned, []string{"Mark complete"}, []string{widget, fold}},
		{"player", reader{role: campaigns.RolePlayer}, past, StatusPlanned, nil, []string{widget, fold}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recap := "<p>We rested.</p>"
			h := nightHandler(&Session{ID: "s1", CampaignID: "camp-1", Name: "Night", Status: tt.status, ScheduledDate: &tt.date, RecapHTML: &recap})
			h.SetEveningService(&EveningService{})
			out := nightFragment(t, h, "s1", tt.who)
			for _, want := range tt.has {
				if !strings.Contains(out, want) {
					t.Errorf("lacks %q", want)
				}
			}
			for _, not := range tt.not {
				if strings.Contains(out, not) {
					t.Errorf("holds %q", not)
				}
			}
		})
	}
}

// The Trash takes a repeating game whole, so a chapter of one asks first; a
// night on its own goes at once, and the list offers Undo.
func TestLogbookNight_TrashAsks(t *testing.T) {
	recap, weekly, date := "<p>We rested.</p>", "weekly", "2020-11-13"
	tests := []struct {
		name string
		set  func(s *Session)
		asks bool
	}{
		{"one night", func(*Session) {}, false},
		{"a repeating game", func(s *Session) { s.IsRecurring, s.RecurrenceType = true, &weekly }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Session{ID: "s1", CampaignID: "camp-1", Name: "Friday table", Status: StatusPlanned, ScheduledDate: &date, RecapHTML: &recap}
			tt.set(s)
			out := nightFragment(t, nightHandler(s), "s1", reader{role: campaigns.RoleOwner})
			if !strings.Contains(out, "Move to the Trash") {
				t.Fatal("no Trash button")
			}
			for _, want := range []string{"Move all of Friday table to the Trash?", "Every date goes", "people who answered are told", "Move the whole game"} {
				if got := strings.Contains(out, want); got != tt.asks {
					t.Errorf("%q shown = %v, want %v", want, got, tt.asks)
				}
			}
		})
	}
}

// A recap a Scribe may not read whole is served without its GM parts, locked,
// and never put in an editor.
func TestLogbookNight_LockedRecap(t *testing.T) {
	recap := `<p>We rested. <span data-secret="true">The duke followed.</span></p>`
	date := "2020-11-13"
	s := &Session{ID: "s1", CampaignID: "camp-1", Name: "Night", Status: StatusPlanned, ScheduledDate: &date, RecapHTML: &recap}
	for _, role := range []campaigns.Role{campaigns.RolePlayer, campaigns.RoleScribe} {
		out := nightFragment(t, nightHandler(s), "s1", reader{role: role, write: true})
		if strings.Contains(out, "duke followed") || strings.Contains(out, `data-widget="editor"`) || strings.Contains(out, "data-lb-write") {
			t.Errorf("role %d: %s", role, out)
		}
		if got := strings.Contains(out, "fa-lock"); got != (role == campaigns.RoleScribe) {
			t.Errorf("role %d: lock note = %v", role, got)
		}
	}
}

// A recap is members' reading: the logbook's routes turn a visitor away.
func TestLogbook_MembersOnly(t *testing.T) {
	h := nightHandler(&Session{ID: "s1", CampaignID: "camp-1", Status: StatusPlanned})
	for _, call := range []echo.HandlerFunc{h.Logbook, h.LogbookNightFragment, h.ShowSession} {
		c, rec := nightCtx(reader{role: campaigns.RoleNone, visitor: true}, "/x?session=s1")
		if err := campaigns.RequireRole(campaigns.RolePlayer)(call)(c); err == nil {
			t.Errorf("a visitor was answered: %d %s", rec.Code, rec.Body.String())
		}
	}
}

// The night's old address, kept in stored notices and sent mail, leads to its
// chapter, and only for a night this campaign has.
func TestShowSession_LeadsToTheLogbook(t *testing.T) {
	const book = "/campaigns/camp-1/logbook?night=s1"
	tests := []struct{ name, query, want string }{
		{"plain", "", book},
		{"a night of a series", "?date=2026-10-10", book + "&date=2026-10-10"},
		{"to write it up", "?write=1", book + "&write=1"},
		{"both", "?date=2026-10-10&write=1", book + "&date=2026-10-10&write=1"},
		{"a date that is not one", "?date=%22%3E%3Cscript", book},
		{"anything else is dropped", "?write=yes&next=//evil.test", book},
	}
	s := &Session{ID: "s1", CampaignID: "camp-1", Status: StatusPlanned}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, rec := nightCtx(reader{role: campaigns.RolePlayer}, "/campaigns/camp-1/sessions/s1"+tt.query)
			if err := nightHandler(s).ShowSession(c); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != tt.want {
				t.Errorf("%d %q, want %q", rec.Code, rec.Header().Get("Location"), tt.want)
			}
		})
	}
	other := &Session{ID: "s1", CampaignID: "camp-2", Status: StatusPlanned}
	c, rec := nightCtx(reader{role: campaigns.RoleOwner}, "/campaigns/camp-1/sessions/s1")
	if err := nightHandler(other).ShowSession(c); err == nil || rec.Header().Get("Location") != "" {
		t.Errorf("another campaign's night was redirected: %q %v", rec.Header().Get("Location"), err)
	}
}

// Notices already stored name the old address; opening the night still has to
// find them.
func TestStoredLinksStillNameTheNight(t *testing.T) {
	link := sessionLink("c1", "s4")
	if link != "/campaigns/c1/sessions/s4" {
		t.Fatalf("the stored shape changed: %s", link)
	}
	if got := sessionIDFromLink(&link); got != "s4" {
		t.Errorf("sessionIDFromLink(%q) = %q", link, got)
	}
}

// TestDumpNightPageForBrowser writes a date-less night's real rendered page to
// $NIGHT_PAGE_OUT so test/js/night_page_layout_browser.test.mjs can measure its
// layout in a browser. It does nothing unless that variable is set.
func TestDumpNightPageForBrowser(t *testing.T) {
	out := os.Getenv("NIGHT_PAGE_OUT")
	if out == "" {
		t.Skip("NIGHT_PAGE_OUT not set")
	}
	y, m, d := 1523, 1, 22
	s := &Session{ID: "s1", CampaignID: "camp-1", Name: "Session 7", Status: StatusPlanned, CreatorName: "Mara Owner",
		CalendarYear: &y, CalendarMonth: &m, CalendarDay: &d}
	h := nightHandler(s)
	h.SetWorldDateWorder(fakeWorder{words: "22 Hammer, 1523"})
	c, rec := nightCtx(reader{role: campaigns.RoleOwner}, "/campaigns/camp-1/logbook?night=s1")
	if err := h.Logbook(c); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, rec.Body.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// An answer given before the night moved is owed again, so none is drawn as
// pressed and the reader's own old one is not said back to them.
func TestMovedAnswerIsNotDrawnAsGiven(t *testing.T) {
	mine := NightAnswer{UserID: "me", Name: "Me", Answer: NightYes, Recheck: true}
	n := &GameNight{Mine: &mine, Roster: []NightAnswer{mine}}
	if got := myAnswer(n); got != NightNoAnswer {
		t.Errorf("pressed = %q", got)
	}
	if got := comingWords(n, "me"); got != "" {
		t.Errorf("words = %q", got)
	}
}

func TestNameListNamesEveryone(t *testing.T) {
	if got := nameList([]string{"Ana", "Bo", "Cy", "Di", "Ed"}, true); got != "You, Ana, Bo, Cy, Di and Ed" {
		t.Errorf("got %q", got)
	}
}

// The facts under an open night add the time to the day already said, and keep
// a date only when the reader's clock puts the start on another one.
func TestLogbookNight_FactsDoNotRepeatTheDate(t *testing.T) {
	date, at, tz := "2026-11-13", "19:00", "UTC"
	s := &Session{ID: "s1", CampaignID: "camp-1", Name: "Night", Status: StatusPlanned,
		ScheduledDate: &date, ScheduledTime: &at, ScheduledTZ: &tz}
	out := nightFragment(t, nightHandler(s), "s1", reader{role: campaigns.RolePlayer, date: date})
	facts := out[strings.Index(out, `data-testid="night-meta"`):]
	facts = facts[:strings.Index(facts, "</p>")]
	if !strings.Contains(facts, "7:00 PM UTC") || strings.Contains(facts, "Nov 13") {
		t.Errorf("facts = %s", facts)
	}
}

func TestUnderWay(t *testing.T) {
	r := &logbookRead{now: time.Date(2026, 12, 30, 21, 0, 0, 0, time.UTC), today: "2026-12-30"}
	for _, tt := range []struct {
		name, date, at   string
		played           bool
		current, ongoing bool
	}{
		{"not begun", "2026-12-30", "22:00", false, false, false},
		{"begun", "2026-12-30", "19:00", false, true, true},
		{"today, over", "2026-12-30", "07:00", false, true, false},
		{"today, marked played", "2026-12-30", "19:00", true, true, false},
		{"yesterday, still going", "2026-12-29", "23:00", false, false, false},
		{"yesterday, over", "2026-12-29", "08:00", false, false, false},
		{"untimed today", "2026-12-30", "", false, true, true},
		{"untimed tomorrow", "2026-12-31", "", false, false, false},
	} {
		if tt.name == "yesterday, still going" {
			// Begun 22 hours ago is over; begun 10 hours ago is not.
			r.now = time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
			tt.current, tt.ongoing = true, true
		}
		current, ongoing := r.underWay(tt.date, tt.at, "UTC", tt.played)
		if current != tt.current || ongoing != tt.ongoing {
			t.Errorf("%s: current %v ongoing %v, want %v %v", tt.name, current, ongoing, tt.current, tt.ongoing)
		}
		r.now = time.Date(2026, 12, 30, 21, 0, 0, 0, time.UTC)
	}
}

// picturedPages gives a linked page's picture to the Director only, as a
// layout that keeps it does.
type picturedPages struct{}

func (picturedPages) LogbookPages(_ context.Context, _ string, ids []string, role int, _ string) (map[string]LogbookPage, error) {
	out := map[string]LogbookPage{}
	for _, id := range ids {
		p := LogbookPage{ID: id, Name: "Town Square"}
		if role >= int(campaigns.RoleOwner) {
			p.Image = "kept.png"
		}
		out[id] = p
	}
	return out, nil
}

// One night fetched on its own asks for page pictures as the reader it is
// drawn for, the owner viewing as a player included.
func TestLogbookNight_KeptPagePicture(t *testing.T) {
	date := "2020-11-13"
	s := &Session{ID: "s1", CampaignID: "camp-1", Name: "Low tide", Status: StatusCompleted, ScheduledDate: &date,
		Entities: []SessionEntity{{EntityID: "ent-1", EntityName: "Town Square", Role: EntityRoleMentioned}}}
	for _, tt := range []struct {
		name    string
		who     reader
		preview bool
		want    bool
	}{
		{"owner", reader{role: campaigns.RoleOwner, user: "u"}, false, true},
		{"owner viewing as a player", reader{role: campaigns.RoleOwner, user: "u"}, true, false},
		{"scribe", reader{role: campaigns.RoleScribe, user: "u"}, false, false},
		{"player", reader{role: campaigns.RolePlayer, user: "u"}, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := nightHandler(s)
			h.SetLogbook(stubLogbook{}, picturedPages{})
			c, rec := nightCtx(tt.who, "/campaigns/camp-1/logbook/night?session=s1&date="+date)
			if tt.preview {
				c.Request().AddCookie(&http.Cookie{Name: "chronicle_view_as_player", Value: "camp-1"})
			}
			if err := h.LogbookNightFragment(c); err != nil {
				t.Fatal(err)
			}
			out := rec.Body.String()
			if !strings.Contains(out, "Town Square") || strings.Contains(out, "kept.png") != tt.want {
				t.Errorf("picture shown = %v, want %v, and the page named:\n%s", !tt.want, tt.want, out)
			}
		})
	}
}
