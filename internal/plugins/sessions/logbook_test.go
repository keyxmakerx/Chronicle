package sessions

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/timeutil"
)

type stubLogbook []LogbookNight

func (s stubLogbook) Nights(context.Context, string, string) ([]LogbookNight, error) {
	return slices.Clone(s), nil
}

// Recent is the dated nights before the day, newest first, as the reader's.
func (s stubLogbook) Recent(_ context.Context, _, before string, limit int) ([]LogbookNight, error) {
	var out []LogbookNight
	for _, n := range slices.Backward(s) {
		if n.Date != "" && n.Date < before && n.RecapHTML != "" && len(out) < limit {
			out = append(out, n)
		}
	}
	return out, nil
}

// stubLogbookPages names every page it is asked for, and remembers what it was
// asked and as whom, so a test can see what reached the margin.
type stubLogbookPages struct {
	asked []string
	role  int
}

func (s *stubLogbookPages) LogbookPages(_ context.Context, _ string, ids []string, role int, _ string) (map[string]LogbookPage, error) {
	s.asked, s.role = ids, role
	out := map[string]LogbookPage{}
	for _, id := range ids {
		out[id] = LogbookPage{ID: id, Name: "Page " + id, Kind: "Location"}
	}
	return out, nil
}

// The logbook shows each reader what they may read: a player, and an owner
// viewing as one, get no GM-only words, no hidden page's name in the text or
// the margin, and no night whose recap is GM-only from end to end.
func TestLogbook(t *testing.T) {
	nights := stubLogbook{
		{ID: "s1", Name: "The covered lantern", Date: "2000-11-07", PageIDs: []string{"linked"},
			RecapHTML: `<p>We rested. <span data-secret="true">The duke <a data-mention-id="secretpage">followed</a> us.</span></p>` +
				`<p>We met <a data-mention-id="` + recapHiddenPage + `">The vampire duke</a>.</p>`},
		{ID: "s2", Name: "All behind the screen", Date: "2000-11-14", RecapHTML: `<p><span data-secret="true">The keeper lied.</span></p>`},
		{ID: "s3", Name: "Low tide", Date: "2000-11-21", Declined: true, RecapHTML: `<p>The bell rang itself.</p>`},
	}
	call := func(role campaigns.Role, preview bool) (string, *stubLogbookPages) {
		t.Helper()
		pages := &stubLogbookPages{}
		repo := &mockSessionRepo{findByIDFn: func(_ context.Context, id string) (*Session, error) {
			return &Session{ID: id, CampaignID: "camp-1", Status: StatusPlanned}, nil
		}}
		h := NewHandler(NewSessionService(repo, nil, &stubEntityVisibility{}))
		h.SetMentionHider(recapSeesOnly{})
		h.SetLogbook(nights, pages)
		c, rec := recapCtx(role, false, http.MethodGet, "")
		if preview {
			c.Request().AddCookie(&http.Cookie{Name: "chronicle_view_as_player", Value: "camp-1"})
		}
		if err := h.Logbook(c); err != nil {
			t.Fatalf("Logbook: %v", err)
		}
		return rec.Body.String(), pages
	}

	for _, tc := range []struct {
		name    string
		role    campaigns.Role
		preview bool
	}{{"player", campaigns.RolePlayer, false}, {"owner viewing as a player", campaigns.RoleOwner, true}} {
		t.Run(tc.name, func(t *testing.T) {
			body, pages := call(tc.role, tc.preview)
			for _, want := range []string{"We rested.", `id="night-s1"`, `href="#night-s1"`, "Low tide", "you were away", "Page linked", "7 Nov 2000",
				// The mark a style kit looks for before it dresses a page.
				`class="cb-title `} {
				if !strings.Contains(body, want) {
					t.Errorf("missing %q", want)
				}
			}
			for _, not := range []string{"followed", "vampire duke", "All behind the screen", "keeper lied"} {
				if strings.Contains(body, not) {
					t.Errorf("holds %q", not)
				}
			}
			if slices.Contains(pages.asked, "secretpage") {
				t.Errorf("a page named only in GM-only text reached the margin: %v", pages.asked)
			}
			if pages.role != int(campaigns.RolePlayer) {
				t.Errorf("pages asked for as role %d, want a player's", pages.role)
			}
		})
	}
	own, pages := call(campaigns.RoleOwner, false)
	if !strings.Contains(own, "followed") || !strings.Contains(own, "All behind the screen") || !slices.Contains(pages.asked, "secretpage") {
		t.Errorf("the owner reads everything; asked %v", pages.asked)
	}
	if strings.Index(own, "night-s1") > strings.Index(own, "night-s3") {
		t.Error("nights must keep their order, oldest first")
	}

	nights = nil
	if body, _ := call(campaigns.RolePlayer, false); !strings.Contains(body, `data-app-opening="empty"`) || strings.Contains(body, `data-widget="logbook"`) {
		t.Error("with nothing written the page says so and draws no rail")
	}
}

func TestWaitWords(t *testing.T) {
	for _, tt := range []struct{ date, want string }{
		{"2026-12-29", "tonight"}, {"2026-12-30", "tomorrow"}, {"2027-01-02", "in 4 days"}, {"2026-12-28", ""}, {"soon", ""},
	} {
		if got := waitWords(tt.date, "2026-12-29"); got != tt.want {
			t.Errorf("waitWords(%q) = %q, want %q", tt.date, got, tt.want)
		}
	}
}

func TestPickPages(t *testing.T) {
	known := map[string]LogbookPage{}
	var ids []string
	for _, id := range strings.Split("abcdefghij", "") {
		known[id] = LogbookPage{ID: id}
		ids = append(ids, id, id)
	}
	got := pickPages(append([]string{"hidden"}, ids...), known)
	if len(got) != logbookPagesShown || got[0].ID != "a" || got[1].ID != "b" {
		t.Errorf("pickPages = %+v", got)
	}
}

// The reader's own query: which nights are in the book, in what order, and
// whose answer counts for "you were away".
func TestDB_LogbookNights(t *testing.T) {
	db := newScratchDB(t)
	ctx := context.Background()
	camp, owner := seedCampaign(t, db)
	elsewhere, _ := seedCampaign(t, db)
	tam, jo := seedUser(t, db, "Tam"), seedUser(t, db, "Jo")
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	night := func(campaign, date, status, recap string, series bool) string {
		t.Helper()
		id := seedSession(t, db, campaign, owner, date)
		exec(`UPDATE sessions SET scheduled_date = ?, status = ?, recap_html = ?, is_recurring = ? WHERE id = ?`, date, status, recap, series, id)
		return id
	}
	later := night(camp, "2026-02-06", StatusCompleted, "<p>b</p>", true)
	first := night(camp, "2026-01-02", StatusPlanned, "<p>a</p>", false)
	undated := night(camp, "2026-01-02", StatusCompleted, "<p>u</p>", false)
	exec(`UPDATE sessions SET scheduled_date = NULL, created_at = '2026-01-20 10:00:00' WHERE id = ?`, undated)
	night(camp, "2026-01-05", StatusCompleted, "", false)
	night(camp, "2026-01-06", StatusCancelled, "<p>x</p>", false)
	night(elsewhere, "2026-01-07", StatusCompleted, "<p>x</p>", false)
	gone := night(camp, "2026-01-08", StatusCompleted, "<p>x</p>", false)
	exec(`UPDATE sessions SET deleted_at = NOW() WHERE id = ?`, gone)
	exec(`INSERT INTO session_attendees (session_id, user_id, status) VALUES (?,?,?), (?,?,?), (?,?,?)`,
		first, tam, RSVPDeclined, first, jo, RSVPAccepted, later, tam, RSVPDeclined)
	exec(`INSERT INTO session_occurrence_rsvps (session_id, user_id, occurrence_date, status) VALUES (?,?,?,?), (?,?,?,?)`,
		later, tam, "2026-02-06", RSVPAccepted, later, tam, "2026-02-13", RSVPDeclined)

	recent, err := NewLogbookReader(db).Recent(ctx, camp, "2026-02-06", 5)
	if err != nil || len(recent) != 1 || recent[0].ID != first || recent[0].Date != "2026-01-02" {
		t.Errorf("recent before the day = %+v, %v", recent, err)
	}
	if recent, err = NewLogbookReader(db).Recent(ctx, camp, "2026-03-01", 1); err != nil || len(recent) != 1 || recent[0].ID != later {
		t.Errorf("newest first = %+v, %v", recent, err)
	}

	got, err := NewLogbookReader(db).Nights(ctx, camp, tam)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].ID != first || got[1].ID != undated || got[2].ID != later {
		t.Fatalf("nights = %+v", got)
	}
	if got[0].Date != "2026-01-02" || got[1].Date != "" {
		t.Errorf("dates = %q, %q", got[0].Date, got[1].Date)
	}
	const pic = "0b0e7a5e-0000-4000-8000-000000000001"
	exec(`INSERT INTO media_files (id, campaign_id, uploaded_by, filename, original_name, mime_type, file_size) VALUES (?,?,?,'a.jpg','a.jpg','image/jpeg',1)`, pic, camp, owner)
	store := NewNightPictures(db)
	if err := store.SetPicture(ctx, first, NightTarget{date: ""}, pic); err != nil {
		t.Fatal(err)
	}
	withPic, err := NewLogbookReader(db).Nights(ctx, camp, tam)
	if err != nil || withPic[0].PictureID != pic || withPic[1].PictureID != "" {
		t.Errorf("only the first night has a picture: %+v, %v", withPic, err)
	}
	exec(`DELETE FROM media_files WHERE id = ?`, pic)
	if left, err := store.Picture(ctx, first, ""); err != nil || left != "" {
		t.Errorf("a purged picture leaves its night: %q, %v", left, err)
	}
	if !got[0].Declined || got[2].Declined {
		t.Errorf("Tam said no to the first night, and yes to that date of the series: %+v", got)
	}
	theirs, err := NewLogbookReader(db).Nights(ctx, camp, jo)
	if err != nil {
		t.Fatal(err)
	}
	if len(theirs) != 3 || theirs[0].Declined {
		t.Errorf("another member's answer is never read as Jo's: %+v", theirs)
	}
}

func TestHeadedByDate(t *testing.T) {
	now := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name, date string
		want       timeutil.DateForm
	}{
		{"Game night", "2026-12-12", timeutil.DateDayLong},
		{"  game NIGHT ", "2025-12-12", timeutil.DateLong},
		{"Game night 4", "2026-12-12", ""},
		{"The covered lantern", "2026-12-12", ""},
		{"Game night", "", ""},
		{"Game night", "soon", ""},
	} {
		if got := headedByDate(tt.name, tt.date, now); got != tt.want {
			t.Errorf("headedByDate(%q, %q) = %q, want %q", tt.name, tt.date, got, tt.want)
		}
	}
}

func TestUnwrittenNights(t *testing.T) {
	str := func(s string) *string { return &s }
	weekly := RecurrenceWeekly
	list := []Session{
		{ID: "one", Name: "One", ScheduledDate: str("2026-03-10"), Status: StatusCompleted},
		{ID: "early", Name: "Early", ScheduledDate: str("2026-01-01"), Status: StatusCompleted},
		{ID: "off", Name: "Off", ScheduledDate: str("2026-03-11"), Status: StatusCancelled},
		{ID: "today", Name: "Today", ScheduledDate: str("2026-06-01"), Status: StatusPlanned},
		{ID: "soon", Name: "Soon", ScheduledDate: str("2026-06-08"), Status: StatusPlanned},
		{ID: "none", Name: "No date", Status: StatusPlanned},
		{ID: "run", Name: "Run", ScheduledDate: str("2026-01-05"), Status: StatusPlanned, IsRecurring: true,
			RecurrenceType: &weekly, Skipped: map[string]bool{"2026-05-18": true}},
	}
	repo := &mockSessionRepo{listByCampaignFn: func(context.Context, string) ([]Session, error) { return list, nil }}
	svc := NewSessionService(repo, nil, &stubEntityVisibility{})
	got, err := svc.UnwrittenNights(context.Background(), "c1", map[string]bool{"run|2026-05-25": true}, "2026-02-01", "2026-06-01")
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	run := 0
	for _, n := range got {
		keys = append(keys, nightKey(n.SessionID, n.Date))
		if n.SessionID == "run" {
			run++
		}
	}
	if run != unwrittenPerSeries {
		t.Errorf("a long series adds %d nights, want %d: %v", run, unwrittenPerSeries, keys)
	}
	for _, not := range []string{"early|2026-01-01", "off|2026-03-11", "today|2026-06-01", "soon|2026-06-08", "run|2026-05-25", "run|2026-05-18", "run|2026-06-01"} {
		if slices.Contains(keys, not) {
			t.Errorf("%s must not be listed: %v", not, keys)
		}
	}
	if !slices.Contains(keys, "one|2026-03-10") || !slices.Contains(keys, "run|2026-05-11") {
		t.Errorf("missing a night: %v", keys)
	}
	if !slices.IsSortedFunc(got, func(a, b UnwrittenNight) int { return strings.Compare(a.Date, b.Date) }) {
		t.Errorf("not oldest first: %v", keys)
	}
}

// A played night with no recap holds a place from the first readable recap
// on. A recap hidden from a reader leaves no trace of its night, and a deleted
// or cancelled night is never listed.
func TestLogbook_UnwrittenNights(t *testing.T) {
	str := func(s string) *string { return &s }
	night := func(id, date, status string) Session {
		return Session{ID: id, CampaignID: "camp-1", Name: "Night " + id, ScheduledDate: str(date), Status: status}
	}
	list := []Session{
		night("before", "2000-01-01", StatusCompleted),
		night("w1", "2000-01-08", StatusCompleted),
		night("bare", "2000-01-15", StatusCompleted),
		night("gm", "2000-01-22", StatusCompleted),
		night("cancelled", "2000-01-29", StatusCancelled),
		night("blank", "2000-02-05", StatusCompleted),
		night("future", "2999-01-01", StatusPlanned),
	}
	stored := stubLogbook{
		{ID: "w1", Name: "Night w1", Date: "2000-01-08", RecapHTML: "<p>We rested.</p>"},
		{ID: "gm", Name: "Night gm", Date: "2000-01-22", RecapHTML: `<p><span data-secret="true">The keeper lied.</span></p>`},
		{ID: "blank", Name: "Night blank", Date: "2000-02-05", RecapHTML: "<p></p>"},
	}
	repo := &mockSessionRepo{
		listByCampaignFn: func(context.Context, string) ([]Session, error) { return list, nil },
		findByIDFn: func(_ context.Context, id string) (*Session, error) {
			i := slices.IndexFunc(list, func(n Session) bool { return n.ID == id })
			s := list[i]
			return &s, nil
		},
	}
	call := func(nights stubLogbook, role campaigns.Role, preview bool) string {
		t.Helper()
		h := NewHandler(NewSessionService(repo, nil, &stubEntityVisibility{}))
		h.SetMentionHider(recapSeesOnly{})
		h.SetLogbook(nights, &stubLogbookPages{})
		c, rec := recapCtx(role, false, http.MethodGet, "")
		if preview {
			c.Request().AddCookie(&http.Cookie{Name: "chronicle_view_as_player", Value: "camp-1"})
		}
		if err := h.Logbook(c); err != nil {
			t.Fatalf("Logbook: %v", err)
		}
		return rec.Body.String()
	}

	for _, tc := range []struct {
		name    string
		role    campaigns.Role
		preview bool
		writes  bool
	}{
		{"player", campaigns.RolePlayer, false, false},
		{"owner viewing as a player", campaigns.RoleOwner, true, false},
		{"scribe", campaigns.RoleScribe, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := call(stored, tc.role, tc.preview)
			for _, want := range []string{`id="night-bare"`, `href="#night-bare"`, `id="night-blank"`, "Not written up yet"} {
				if !strings.Contains(body, want) {
					t.Errorf("missing %q", want)
				}
			}
			for _, not := range []string{"night-gm", "Night gm", "night=gm", "keeper lied", "night-before", "night-cancelled", "night-future\""} {
				if strings.Contains(body, not) {
					t.Errorf("holds %q", not)
				}
			}
			link := "/campaigns/camp-1/logbook?night=bare&amp;date=2000-01-15&amp;write=1"
			if got := strings.Contains(body, link); got != tc.writes {
				t.Errorf("write link shown = %v, want %v", got, tc.writes)
			}
			if strings.Index(body, `id="night-w1"`) > strings.Index(body, `id="night-bare"`) {
				t.Error("an unwritten night must sit in its place")
			}
		})
	}

	// Nothing readable yet: players keep the empty page; a writer is pointed
	// at the latest played night, never one whose recap is hidden from them.
	only := stubLogbook{stored[1]}
	list = list[:4]
	player := call(only, campaigns.RolePlayer, false)
	if !strings.Contains(player, `data-app-opening="empty"`) || strings.Contains(player, "write=1") || strings.Contains(player, "night-gm") {
		t.Errorf("a player with nothing to read gets the empty page:\n%s", player)
	}
	scribe := call(only, campaigns.RoleScribe, false)
	if !strings.Contains(scribe, "/logbook?night=bare&amp;date=2000-01-15&amp;write=1") || strings.Contains(scribe, "night=gm") {
		t.Errorf("a writer starts at the latest unwritten night:\n%s", scribe)
	}
}

// A night left with the form's name is headed by its date, said once.
func TestLogbook_HeadsDefaultNameWithDate(t *testing.T) {
	h := NewHandler(NewSessionService(&mockSessionRepo{findByIDFn: func(_ context.Context, id string) (*Session, error) {
		return &Session{ID: id, CampaignID: "camp-1", Status: StatusPlanned}, nil
	}}, nil, &stubEntityVisibility{}))
	h.SetLogbook(stubLogbook{{ID: "s1", Name: "Game night", Date: "2000-12-12", RecapHTML: "<p>x</p>"}}, &stubLogbookPages{})
	c, rec := recapCtx(campaigns.RolePlayer, false, http.MethodGet, "")
	if err := h.Logbook(c); err != nil {
		t.Fatalf("Logbook: %v", err)
	}
	body := rec.Body.String()
	if strings.Contains(body, "Game night</a>") || strings.Contains(body, `class="lb-date"`) || !strings.Contains(body, "12 December 2000") {
		t.Errorf("headed by date, once:\n%s", body)
	}
}
