package sessions

// Real-database tests for a night in the logbook: who was there, the margin,
// the night asked for by address, and two people writing one recap.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

type bookFixture struct {
	*recapFixture
	h                           *Handler
	entries                     NightEntryService
	lines                       NightLineRepository
	journal                     *fakeJournal
	resolver                    *fakeResolver
	owner, scribe, player, codm string
	stranger                    string
}

// newBookFixture is recapFixture's weekly series with a table of four: the
// owner who made it, a scribe, a player and a co-DM.
func newBookFixture(t *testing.T) *bookFixture {
	t.Helper()
	f := &bookFixture{recapFixture: newRecapFixture(t)}
	f.owner = f.user
	f.scribe, f.player, f.codm = seedUser(t, f.db, "Sam"), seedUser(t, f.db, "Pia"), seedUser(t, f.db, "Cody")
	f.stranger = seedUser(t, f.db, "Stranger")
	f.journal = &fakeJournal{notes: map[string]NightNote{}, readable: map[string][]string{}}
	f.resolver = &fakeResolver{hidden: map[string]bool{recapHiddenPage: true}}
	f.lines = NewNightLineRepository(f.db)
	f.entries = NewNightEntryService(NewSessionRepository(f.db), NewNightEntryRepository(f.db), f.journal,
		&fakePageNamer{}, NewSightingRepository(f.db))
	f.entries.SetLines(f.lines, f.resolver, nil)

	f.h = NewHandler(f.svc)
	f.h.SetMentionHider(recapSeesOnly{})
	f.h.SetLogbook(NewLogbookReader(f.db), &stubLogbookPages{})
	f.h.SetNightEntryService(f.entries)
	f.h.SetNightPresence(NewNightPresence(f.db))
	f.h.SetMemberLister(&stubMemberLister{members: []campaigns.CampaignMember{
		{UserID: f.owner, Role: campaigns.RoleOwner, DisplayName: "Ana"},
		{UserID: f.scribe, Role: campaigns.RoleScribe, DisplayName: "Sam"},
		{UserID: f.player, Role: campaigns.RolePlayer, DisplayName: "Pia"},
		{UserID: f.codm, Role: campaigns.RolePlayer, DisplayName: "Cody"},
	}})
	return f
}

// who is a signed-in reader of the fixture's campaign.
type who struct {
	user    string
	role    campaigns.Role
	codm    bool
	preview bool
}

func (f *bookFixture) as(w who, method, target, body string, sid string) (*echo.Context, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(method, target, strings.NewReader(body)), rec)
	c.SetPathValues(echo.PathValues{{Name: "id", Value: f.camp}, {Name: "sid", Value: sid}})
	c.Set("campaign_context", &campaigns.CampaignContext{
		Campaign: &campaigns.Campaign{ID: f.camp}, MemberRole: w.role, IsDmGranted: w.codm, IsMember: true,
	})
	c.Set("auth_user_id", w.user)
	if w.preview {
		c.Request().AddCookie(&http.Cookie{Name: "chronicle_view_as_player", Value: f.camp})
	}
	return c, rec
}

func (f *bookFixture) asOwner() who  { return who{user: f.owner, role: campaigns.RoleOwner} }
func (f *bookFixture) asScribe() who { return who{user: f.scribe, role: campaigns.RoleScribe} }
func (f *bookFixture) asPlayer() who { return who{user: f.player, role: campaigns.RolePlayer} }
func (f *bookFixture) asCoDM() who   { return who{user: f.codm, role: campaigns.RolePlayer, codm: true} }

func (f *bookFixture) book(w who, query string, only bool) logbookView {
	f.t.Helper()
	c, _ := f.as(w, http.MethodGet, "/campaigns/"+f.camp+"/logbook"+query, "", "")
	ask := logbookAsk{SessionID: c.QueryParam("night"), Date: c.QueryParam("date"), Write: c.QueryParam("write") == "1"}
	v, err := f.h.logbookData(c, ask, only)
	if err != nil {
		f.t.Fatalf("logbook %s: %v", query, err)
	}
	return v
}

func openEntry(t *testing.T, v logbookView) logbookEntry {
	t.Helper()
	// The coming night is open too, so the asked-for one comes first, then
	// the one the page opened by itself.
	for _, want := range []func(logbookEntry) bool{
		func(e logbookEntry) bool { return e.Asked },
		func(e logbookEntry) bool { return e.Open && !e.Next },
		func(e logbookEntry) bool { return e.Open },
	} {
		if i := slices.IndexFunc(v.Nights, want); i >= 0 {
			return v.Nights[i]
		}
	}
	t.Fatalf("no night is open: %+v", v.Nights)
	return logbookEntry{}
}

func (f *bookFixture) presence(sid, date string) map[string]bool {
	f.t.Helper()
	rec, err := NewNightPresence(f.db).Records(context.Background(), f.camp, []string{sid})
	if err != nil {
		f.t.Fatal(err)
	}
	out := map[string]bool{}
	for name, id := range map[string]string{"owner": f.owner, "scribe": f.scribe, "player": f.player} {
		out[name] = rec.There(sid, date, id)
	}
	return out
}

func (f *bookFixture) corrections(sid string) []string {
	f.t.Helper()
	list, err := NewNightPresence(f.db).List(context.Background(), sid)
	if err != nil {
		f.t.Fatal(err)
	}
	out := []string{}
	for _, p := range list {
		name := map[string]string{f.owner: "owner", f.scribe: "scribe", f.player: "player", f.codm: "codm"}[p.UserID]
		out = append(out, fmt.Sprintf("%s %s %v", p.Date, name, p.WasThere))
	}
	slices.Sort(out)
	return out
}

func (f *bookFixture) setOne(w who, sid, date, user string, there bool) error {
	body, _ := json.Marshal(map[string]any{"date": date, "user": user, "there": there})
	c, _ := f.as(w, http.MethodPut, "/", string(body), sid)
	return f.h.SetPresenceAPI(c)
}

// setPresence corrects the table one member at a time so that those listed,
// and only they, came.
func (f *bookFixture) setPresence(w who, sid, date string, there ...string) error {
	users := []string{f.owner, f.scribe, f.player, f.codm}
	for _, id := range there {
		if !slices.Contains(users, id) {
			users = append([]string{id}, users...)
		}
	}
	for _, id := range users {
		if err := f.setOne(w, sid, date, id, slices.Contains(there, id)); err != nil {
			return err
		}
	}
	return nil
}

func (f *bookFixture) answer(sid, user, date, status string) {
	f.exec(`INSERT INTO session_occurrence_rsvps (session_id, user_id, occurrence_date, status) VALUES (?,?,?,?)`, sid, user, date, status)
}

func TestDB_NightPresence(t *testing.T) {
	f := newBookFixture(t)
	f.answer(f.id, f.scribe, "2026-10-10", RSVPAccepted)
	f.answer(f.id, f.player, "2026-10-10", RSVPDeclined)
	f.answer(f.id, f.owner, "2026-10-17", RSVPAccepted)

	if got := f.presence(f.id, "2026-10-10"); !reflect.DeepEqual(got, map[string]bool{"owner": false, "scribe": true, "player": false}) {
		t.Fatalf("from the answers: %v", got)
	}
	if err := f.setPresence(f.asScribe(), f.id, "2026-10-10", f.owner, f.player); err != nil {
		t.Fatal(err)
	}
	want := []string{"2026-10-10 owner true", "2026-10-10 player true", "2026-10-10 scribe false"}
	if got := f.corrections(f.id); !reflect.DeepEqual(got, want) {
		t.Fatalf("corrections = %v", got)
	}
	if got := f.presence(f.id, "2026-10-17"); !got["owner"] || got["player"] {
		t.Errorf("another date is untouched: %v", got)
	}
	var declined string
	if err := f.db.QueryRow(`SELECT status FROM session_occurrence_rsvps WHERE session_id=? AND user_id=? AND occurrence_date='2026-10-10'`,
		f.id, f.player).Scan(&declined); err != nil || declined != RSVPDeclined {
		t.Errorf("an answer was changed: %q %v", declined, err)
	}
	// The rail and Home's Last time follow the correction.
	f.write(f.id, "2026-10-10", "two")
	for user, away := range map[string]bool{f.player: false, f.scribe: true} {
		nights, err := NewLogbookReader(f.db).Nights(context.Background(), f.camp, user)
		if err != nil || len(nights) != 1 || nights[0].Declined != away {
			t.Errorf("Nights away = %+v %v, want %v", nights, err, away)
		}
		got, err := NewLogbookReader(f.db).DeclinedOn(context.Background(), f.id, "2026-10-10", user)
		if err != nil || got != away {
			t.Errorf("DeclinedOn = %v %v, want %v", got, err, away)
		}
	}
	// Saying what the answers say leaves nothing stored.
	if err := f.setPresence(f.asCoDM(), f.id, "2026-10-10", f.scribe); err != nil {
		t.Fatal(err)
	}
	if got := f.corrections(f.id); len(got) != 0 {
		t.Errorf("corrections left: %v", got)
	}

	cancelled := seedSession(t, f.db, f.camp, f.owner, "Off")
	f.exec(`UPDATE sessions SET scheduled_date='2026-10-01', status=? WHERE id=?`, StatusCancelled, cancelled)
	for _, tt := range []struct {
		name, sid, date string
		there           []string
	}{
		{"a night still to come", f.id, "2099-10-10", nil},
		{"not one of its dates", f.id, "2026-10-11", nil},
		{"no date", f.id, "", nil},
		{"not a member", f.id, "2026-10-10", []string{f.stranger}},
		{"cancelled", cancelled, "2026-10-01", nil},
	} {
		if err := f.setPresence(f.asScribe(), tt.sid, tt.date, tt.there...); apperror.SafeCode(err) != http.StatusBadRequest {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
	c, _ := f.as(f.asScribe(), http.MethodPut, "/", `{"date":"2026-10-10"}`, f.id)
	if err := f.h.SetPresenceAPI(c); apperror.SafeCode(err) != http.StatusBadRequest {
		t.Errorf("a body without there: %v", err)
	}
}

// Two people with the same page open each correct a different name: neither
// press may undo the other's, or anyone else's standing correction.
func TestDB_NightPresence_TwoCorrectors(t *testing.T) {
	f := newBookFixture(t)
	f.answer(f.id, f.scribe, "2026-10-10", RSVPAccepted)
	if err := f.setOne(f.asScribe(), f.id, "2026-10-10", f.owner, true); err != nil {
		t.Fatal(err)
	}
	if err := f.setOne(f.asCoDM(), f.id, "2026-10-10", f.player, true); err != nil {
		t.Fatal(err)
	}
	if err := f.setOne(f.asScribe(), f.id, "2026-10-10", f.scribe, false); err != nil {
		t.Fatal(err)
	}
	want := []string{"2026-10-10 owner true", "2026-10-10 player true", "2026-10-10 scribe false"}
	if got := f.corrections(f.id); !reflect.DeepEqual(got, want) {
		t.Fatalf("corrections = %v, want %v", got, want)
	}
	// Putting one back to the member's answer removes that row alone.
	if err := f.setOne(f.asScribe(), f.id, "2026-10-10", f.scribe, true); err != nil {
		t.Fatal(err)
	}
	if got := f.corrections(f.id); !reflect.DeepEqual(got, want[:2]) {
		t.Errorf("corrections = %v, want %v", got, want[:2])
	}
}

// A single night answers in its attendee row, and corrections follow a night
// that changes date or hands its dates on.
func TestDB_NightPresence_Moves(t *testing.T) {
	f := newBookFixture(t)
	ctx := context.Background()
	date := "2026-10-12"
	one, err := f.svc.CreateSession(ctx, f.camp, CreateSessionInput{Name: "One off", ScheduledDate: &date, CreatedBy: f.owner})
	if err != nil {
		t.Fatal(err)
	}
	f.exec(`INSERT INTO session_attendees (session_id, user_id, status) VALUES (?,?,?)`, one.ID, f.player, RSVPAccepted)
	if got := f.presence(one.ID, date); !got["player"] {
		t.Fatalf("attendee row ignored: %v", got)
	}
	if err := f.setPresence(f.asOwner(), one.ID, date, f.scribe); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpdateSession(ctx, one.ID, UpdateSessionInput{ScheduledDate: patch.Of("2026-10-13")}); err != nil {
		t.Fatal(err)
	}
	if got := f.corrections(one.ID); !reflect.DeepEqual(got, []string{"2026-10-13 player false", "2026-10-13 scribe true"}) {
		t.Errorf("after a date change: %v", got)
	}

	// A series marked played hands later dates to the next row.
	for _, d := range []string{"2026-10-03", "2026-10-10"} {
		if err := f.setPresence(f.asOwner(), f.id, d, f.scribe); err != nil {
			t.Fatal(err)
		}
	}
	next := seedSession(t, f.db, f.camp, f.owner, "Next row")
	if err := NewSessionRepository(f.db).HandOnNightRecaps(ctx, f.id, next, "2026-10-10"); err != nil {
		t.Fatal(err)
	}
	if got := f.corrections(f.id); !reflect.DeepEqual(got, []string{"2026-10-03 scribe true"}) {
		t.Errorf("kept: %v", got)
	}
	if got := f.corrections(next); !reflect.DeepEqual(got, []string{"2026-10-10 scribe true"}) {
		t.Errorf("handed on: %v", got)
	}

	// One night moved off a series takes its correction to the one-off.
	f.exec(`INSERT INTO session_night_presence (session_id, night_date, user_id, was_there, set_by) VALUES (?,'2026-10-24',?,1,?)`,
		f.id, f.player, f.owner)
	moved, err := f.svc.MoveOccurrence(ctx, f.camp, f.id, MoveOccurrenceInput{OccurrenceDate: "2026-10-24", NewDate: "2026-10-26", MovedBy: f.owner})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.corrections(moved.ID); !reflect.DeepEqual(got, []string{"2026-10-26 player true"}) {
		t.Errorf("moved: %v", got)
	}
}

func (f *bookFixture) line(sid, date, user, audience, html string) {
	f.t.Helper()
	if err := f.lines.InsertLine(context.Background(), NightLineRow{ID: newDBID(f.t), CampaignID: f.camp, SessionID: sid,
		Date: date, UserID: user, BodyHTML: html, Audience: audience, CreatedAt: time.Now()}); err != nil {
		f.t.Fatal(err)
	}
}

func TestDB_NightMargins(t *testing.T) {
	f := newBookFixture(t)
	ctx := context.Background()
	hidden := `<p>Met <a data-mention-id="` + recapHiddenPage + `">The vampire duke</a></p>`
	f.line(f.id, "2026-10-10", f.scribe, AudienceParty, hidden)
	f.line(f.id, "2026-10-10", f.scribe, AudienceMe, "<p>scribe secret</p>")
	f.line(f.id, "2026-10-10", f.player, AudienceMe, "<p>player secret</p>")
	f.line(f.id, "2026-10-10", f.owner, AudienceMe, "<p>owner secret</p>")
	f.line(f.id, "2026-10-17", f.player, AudienceParty, "<p>second week</p>")
	// An entry kept for the GM, and a shared note added to the night.
	f.journal.notes["entry"] = NightNote{ID: "entry", Title: "My entry", AuthorID: f.scribe, Audience: "gm", CreatedAt: time.Now()}
	f.journal.readable["entry"] = []string{f.owner, f.codm}
	f.journal.notes["added"] = NightNote{ID: "added", Title: "Map", AuthorID: f.player, Audience: "party", CreatedAt: time.Now()}
	f.journal.readable["added"] = []string{f.owner, f.codm, f.scribe}
	f.exec(`INSERT INTO session_night_entries (session_id, occurrence_date, user_id, note_id) VALUES (?,'2026-10-10',?,'entry')`, f.id, f.scribe)
	f.exec(`INSERT INTO session_night_notes (session_id, occurrence_date, user_id, note_id) VALUES (?,'2026-10-10',?,'added')`, f.id, f.player)
	for _, d := range []string{"2026-10-10", "2026-10-17"} {
		f.write(f.id, d, "written")
	}

	sess, err := f.svc.GetSession(ctx, f.id)
	if err != nil {
		t.Fatal(err)
	}
	keys := []NightKey{{f.id, "2026-10-10"}, {f.id, "2026-10-17"}}
	for _, tt := range []struct {
		name    string
		reader  who
		secret  string // the one private line this reader may see
		gmEntry bool
	}{
		{"player", f.asPlayer(), "player secret", false},
		{"scribe", f.asScribe(), "scribe secret", true},
		{"co-DM", f.asCoDM(), "", true},
		{"owner", f.asOwner(), "owner secret", true},
		{"owner viewing as a player", who{user: f.owner, role: campaigns.RoleOwner, preview: true}, "owner secret", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			v := f.book(tt.reader, "", false)
			var text []string
			for _, e := range v.Nights {
				for _, it := range e.Margin {
					text = append(text, it.HTML+" "+it.Title+" by "+it.AuthorName)
				}
			}
			all := strings.Join(text, "|")
			for _, s := range []string{"scribe secret", "player secret", "owner secret"} {
				if strings.Contains(all, s) != (s == tt.secret) {
					t.Errorf("%q in margin = %v: %s", s, s != tt.secret, all)
				}
			}
			// The fake journal reads by member, so preview keeps the owner's notes.
			if strings.Contains(all, "My entry") != tt.gmEntry || !strings.Contains(all, "Map by Pia") || !strings.Contains(all, "second week") {
				t.Errorf("margin = %s", all)
			}
			if tt.name == "player" && !strings.Contains(all, "vampire duke") {
				// Unwrapped to plain words, with no id to follow.
				t.Errorf("the hidden page's words are gone: %s", all)
			}
			if tt.name == "player" && strings.Contains(all, recapHiddenPage) {
				t.Errorf("a hidden page is linked: %s", all)
			}

			// What is drawn: the page and one night's own fragment.
			for name, draw := range map[string]struct {
				query string
				call  func(*echo.Context) error
			}{
				"page":     {"/x?night=" + f.id + "&date=2026-10-10&write=1", f.h.Logbook},
				"fragment": {"/x?session=" + f.id + "&date=2026-10-10&write=1", f.h.LogbookNightFragment},
			} {
				c, rec := f.as(tt.reader, http.MethodGet, draw.query, "", "")
				if err := draw.call(c); err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				body := rec.Body.String()
				for _, secret := range []string{"scribe secret", "player secret", "owner secret"} {
					if secret != tt.secret && strings.Contains(body, secret) {
						t.Errorf("%s holds %q", name, secret)
					}
				}
				if tt.name != "player" {
					continue
				}
				for _, tool := range []string{"data-lb-write", "data-lb-came", "Edit night", "Move to the Trash", `data-widget="editor"`, "/recap"} {
					if strings.Contains(body, tool) {
						t.Errorf("a player's %s holds %q", name, tool)
					}
				}
			}

			// The same as each night's own page.
			cc := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: f.camp}, MemberRole: tt.reader.role, IsDmGranted: tt.reader.codm}
			if tt.reader.preview {
				cc = cc.PlayerPreview()
			}
			viewer := permissions.RequestViewer(cc.VisibilityRole(), tt.reader.user)
			batch, err := f.entries.Margins(ctx, f.camp, viewer, keys)
			if err != nil {
				t.Fatal(err)
			}
			for _, k := range keys {
				one, err := f.entries.ForNight(ctx, sess, k.Date, viewer, time.Now())
				if err != nil {
					t.Fatal(err)
				}
				if len(one.Items) != len(batch[k]) || (len(one.Items) > 0 && !reflect.DeepEqual(one.Items, batch[k])) {
					t.Errorf("%s: batch %+v\nForNight %+v", k.Date, batch[k], one.Items)
				}
			}
		})
	}
}

// Cancelling a repeating game stops the nights to come. The ones already
// written stay in the logbook and are not called cancelled.
func TestDB_LogbookKeepsACancelledSeries(t *testing.T) {
	f := newBookFixture(t)
	f.exec(`UPDATE sessions SET recap=?, recap_html=? WHERE id=?`, "<p>week one</p>", "<p>week one</p>", f.id)
	f.write(f.id, "2026-10-10", "week two")
	once := seedSession(t, f.db, f.camp, f.owner, "One-off")
	f.exec(`UPDATE sessions SET scheduled_date='2026-10-05', recap='<p>x</p>', recap_html='<p>x</p>', status=? WHERE id=?`, StatusCancelled, once)
	f.exec(`UPDATE sessions SET status=? WHERE id=?`, StatusCancelled, f.id)

	r := NewLogbookReader(f.db)
	nights, err := r.Nights(context.Background(), f.camp, f.player)
	if err != nil || len(nights) != 2 || nights[0].ID != f.id || nights[1].ID != f.id {
		t.Errorf("Nights = %+v %v, want the series' two", nights, err)
	}
	if recent, err := r.Recent(context.Background(), f.camp, "2099-01-01", 5); err != nil || len(recent) != 2 {
		t.Errorf("Recent = %+v %v, want the series' two", recent, err)
	}
	if e := openEntry(t, f.book(f.asPlayer(), "?night="+f.id+"&date=2026-10-10", false)); e.Cancelled || !strings.Contains(e.HTML, "week two") {
		t.Errorf("the written night: %+v", e)
	}
	if e := openEntry(t, f.book(f.asPlayer(), "?night="+f.id+"&date=2026-10-17", false)); !e.Cancelled {
		t.Errorf("a date with no recap is not called cancelled: %+v", e)
	}
	// With Repeats off as well, the Trash still takes the other written night.
	f.exec(`UPDATE sessions SET is_recurring=0 WHERE id=?`, f.id)
	e := openEntry(t, f.book(f.asOwner(), "?night="+f.id+"&date=2026-10-10", false))
	if e.Cancelled || e.Detail.Tools == nil || e.Detail.Tools.TrashAsk == "" {
		t.Errorf("repeats off: %+v", e)
	}
}

func TestDB_LogbookAskedNight(t *testing.T) {
	f := newBookFixture(t)
	mk := func(name, date, status string) string {
		id := seedSession(t, f.db, f.camp, f.owner, name)
		var d any
		if date != "" {
			d = date
		}
		f.exec(`UPDATE sessions SET scheduled_date=?, status=? WHERE id=?`, d, status, id)
		return id
	}
	early := mk("Early", "2026-09-01", StatusCompleted)
	undated := mk("Undated", "", StatusPlanned)
	cancelled := mk("Cancelled", "2026-10-08", StatusCancelled)
	hidden := mk("Hidden", "2026-10-15", StatusCompleted)
	html := `<p><span data-secret="true">The keeper lied.</span></p>`
	f.exec(`UPDATE sessions SET recap=?, recap_html=? WHERE id=?`, html, html, hidden)
	f.write(f.id, "2026-10-10", "week two")

	gone := newDBID(t)
	for _, tt := range []struct {
		name, query string
		id, date    string
		unwritten   bool
		text        string
	}{
		{"written", "?night=" + f.id + "&date=2026-10-10", f.id, "2026-10-10", false, "week two"},
		{"a played night with no recap", "?night=" + f.id + "&date=2026-10-17", f.id, "2026-10-17", true, ""},
		{"before the story starts", "?night=" + early, early, "2026-09-01", true, ""},
		{"undated", "?night=" + undated, undated, "", false, ""},
		{"cancelled", "?night=" + cancelled, cancelled, "2026-10-08", false, ""},
		{"a later date of a series", "?night=" + f.id + "&date=2099-10-03", f.id, "2099-10-03", false, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, only := range []bool{false, true} {
				v := f.book(f.asPlayer(), tt.query, only)
				e := openEntry(t, v)
				if e.ID != tt.id || e.Date != tt.date || e.Unwritten != tt.unwritten || !strings.Contains(e.HTML, tt.text) || e.Detail == nil || e.Detail.Tools != nil {
					t.Errorf("only=%v: %+v", only, e)
				}
				if only && len(v.Nights) != 1 {
					t.Errorf("the fragment holds %d nights", len(v.Nights))
				}
				if n := len(slices.DeleteFunc(slices.Clone(v.Nights), func(o logbookEntry) bool { return o.ID != tt.id || o.Date != tt.date })); n != 1 {
					t.Errorf("the night is listed %d times", n)
				}
			}
		})
	}

	// A hidden recap is neither text nor a gap.
	e := openEntry(t, f.book(f.asPlayer(), "?night="+hidden, false))
	if e.HTML != "" || e.Unwritten || e.WriteHref != "" {
		t.Errorf("hidden recap: %+v", e)
	}
	if e = openEntry(t, f.book(f.asOwner(), "?night="+hidden, false)); !strings.Contains(e.HTML, "keeper lied") {
		t.Errorf("the owner reads it: %+v", e)
	}
	e = openEntry(t, f.book(f.asScribe(), "?night="+hidden+"&write=1", false))
	if e.Detail.Tools == nil || !e.Detail.Tools.Locked || e.Writing {
		t.Errorf("a scribe can't write over hidden parts: %+v", e.Detail.Tools)
	}

	// A date the series no longer has opens its default night.
	def := openEntry(t, f.book(f.asPlayer(), "?night="+f.id, false))
	for _, date := range []string{"2026-10-11", "nonsense"} {
		if got := openEntry(t, f.book(f.asPlayer(), "?night="+f.id+"&date="+date, false)); got.Date != def.Date || got.ID != f.id {
			t.Errorf("%s opened %s, want %s", date, got.Date, def.Date)
		}
	}
	// With nothing asked, the latest night already played is open.
	v := f.book(f.asPlayer(), "", false)
	latest := ""
	for _, o := range v.Nights {
		if o.Date <= time.Now().Format("2006-01-02") {
			latest = max(latest, o.Date)
		}
	}
	if got := openEntry(t, v); got.Date != latest {
		t.Errorf("open = %s, want %s", got.Date, latest)
	}
	for _, o := range v.Nights {
		if o.Unwritten && o.Date >= time.Now().Format("2006-01-02") {
			t.Errorf("a night still to come is marked unwritten: %s", o.Date)
		}
	}
	// The coming night carries its roster and the reader's own answer.
	at := slices.IndexFunc(v.Nights, func(o logbookEntry) bool { return o.Next })
	if at < 0 || !v.Nights[at].Open || v.Nights[at].Coming == nil || len(v.Nights[at].Coming.Roster) != 4 || v.Nights[at].Coming.Mine == nil {
		t.Errorf("no coming night with its answers: %+v", v.Nights)
	}

	// Tools follow the role each route asks for.
	q := "?night=" + f.id + "&date=2026-10-17&write=1"
	writing := openEntry(t, f.book(f.asScribe(), q, true))
	tools := writing.Detail.Tools
	if tools == nil || !tools.CanWrite || !writing.Writing || tools.CanTrash || !tools.CanEdit || !tools.CanSetPresence ||
		tools.RecapURL != "/campaigns/"+f.camp+"/sessions/"+f.id+"/recap?date=2026-10-17" || tools.Completes != "Oct 3" || tools.Session.RecapHTML != nil {
		t.Errorf("scribe tools: %+v", tools)
	}
	if tools = openEntry(t, f.book(f.asCoDM(), q, false)).Detail.Tools; tools == nil || tools.CanWrite || !tools.CanTrash {
		t.Errorf("co-DM player tools: %+v", tools)
	}
	preview := who{user: f.owner, role: campaigns.RoleOwner, preview: true}
	if got := openEntry(t, f.book(preview, q, false)); got.Detail.Tools != nil {
		t.Errorf("viewing as a player has tools: %+v", got.Detail.Tools)
	}

	other := seedSession(t, f.db, func() string { c, _ := seedCampaign(t, f.db); return c }(), f.owner, "Elsewhere")
	for _, id := range []string{gone, other} {
		c, _ := f.as(f.asOwner(), http.MethodGet, "/x?night="+id+"&session="+id, "", "")
		for name, call := range map[string]func(*echo.Context) error{"page": f.h.Logbook, "fragment": f.h.LogbookNightFragment} {
			if err := call(c); apperror.SafeCode(err) != http.StatusNotFound {
				t.Errorf("%s of %s: %v", name, id, err)
			}
		}
	}
	c, rec := f.as(f.asPlayer(), http.MethodGet, "/x?session="+f.id+"&date=2026-10-10", "", "")
	if err := f.h.LogbookNightFragment(c); err != nil || !strings.Contains(rec.Body.String(), "week two") || strings.Contains(rec.Body.String(), "lb-rail") {
		t.Errorf("fragment: %v %s", err, rec.Body.String())
	}
}

func TestDB_RecapConflict(t *testing.T) {
	f := newBookFixture(t)
	get := func(w who, date string) map[string]any {
		t.Helper()
		c, rec := f.as(w, http.MethodGet, "/x?date="+date, "", f.id)
		if err := f.h.GetRecapAPI(c); err != nil {
			t.Fatal(err)
		}
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}
	put := func(date, text string, rev any) (int, map[string]any) {
		t.Helper()
		body := map[string]any{"recap": text, "recap_html": "<p>" + text + "</p>"}
		if rev != nil {
			body["base_rev"] = rev
		}
		raw, _ := json.Marshal(body)
		c, rec := f.as(f.asScribe(), http.MethodPut, "/x?date="+date, string(raw), f.id)
		if err := f.h.UpdateRecapAPI(c); err != nil {
			t.Fatal(err)
		}
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	if _, ok := get(f.asPlayer(), "")["rev"]; ok {
		t.Error("a player is told a version")
	}
	// The row's own recap, by its date and without one, and a dated record.
	for _, date := range []string{"", "2026-10-03", "2026-10-10"} {
		t.Run("date "+date, func(t *testing.T) {
			loaded := get(f.asScribe(), date)["rev"]
			code, first := put(date, "first"+date, loaded)
			if code != http.StatusOK || first["rev"] == nil {
				t.Fatalf("first: %d %v", code, first)
			}
			code, clash := put(date, "second", loaded)
			if code != http.StatusConflict || clash["error"] != "edit_conflict" || clash["rev"] != first["rev"] ||
				clash["entry_html"] != "<p>first"+date+"</p>" || !strings.Contains(clash["entry"].(string), "first"+date) || !isEditorDoc(clash["entry"].(string)) {
				t.Fatalf("stale: %d %v", code, clash)
			}
			if got := get(f.asScribe(), date)["entry_html"]; got != "<p>first"+date+"</p>" {
				t.Errorf("a refused save wrote: %v", got)
			}
			// Sending what is already stored is no clash, and the new version saves.
			if code, _ := put(date, "first"+date, loaded); code != http.StatusOK {
				t.Errorf("retry: %d", code)
			}
			if code, _ := put(date, "kept mine", clash["rev"]); code != http.StatusOK {
				t.Errorf("save on theirs: %d", code)
			}
			if code, _ := put(date, "plain box", nil); code != http.StatusOK {
				t.Errorf("no version: %d", code)
			}
		})
	}
}

// The logbook's reads don't grow with the number of nights.
func TestDB_LogbookQueryCount(t *testing.T) {
	measure := func(n int) (map[string]int, time.Duration) {
		f := newBookFixture(t)
		start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
		for i := range n {
			id := seedSession(t, f.db, f.camp, f.owner, "Night "+strconv.Itoa(i))
			date := start.AddDate(0, 0, i*3).Format("2006-01-02")
			html := `<p>We met <a data-mention-id="` + recapVisiblePage + `">Bram</a>.</p>`
			f.exec(`UPDATE sessions SET scheduled_date=?, status=?, recap=?, recap_html=? WHERE id=?`, date, StatusCompleted, html, html, id)
			for j := range 5 {
				f.line(id, date, []string{f.owner, f.scribe, f.player}[j%3], AudienceParty, "<p>line</p>")
			}
		}
		f.db.SetMaxOpenConns(1)
		asked := func() int {
			var name, value string
			if err := f.db.QueryRow(`SHOW SESSION STATUS LIKE 'Questions'`).Scan(&name, &value); err != nil {
				t.Fatal(err)
			}
			q, _ := strconv.Atoi(value)
			return q
		}
		out := map[string]int{}
		var took time.Duration
		for name, w := range map[string]who{"player": f.asPlayer(), "scribe": f.asScribe()} {
			before := asked()
			began := time.Now()
			c, _ := f.as(w, http.MethodGet, "/campaigns/x/logbook", "", "")
			if err := f.h.Logbook(c); err != nil {
				t.Fatal(err)
			}
			took = max(took, time.Since(began))
			out[name] = asked() - before
		}
		return out, took
	}
	few, _ := measure(5)
	many, took := measure(100)
	t.Logf("queries with 5 nights %v, with 100 %v; slowest /logbook with 100 nights and 500 lines: %s", few, many, took)
	if !reflect.DeepEqual(few, many) {
		t.Errorf("queries grew with the nights: %v then %v", few, many)
	}
}
