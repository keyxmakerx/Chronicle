package sessions

// Tonight in the logbook, a writer's empty places, and what moves with a
// merged or deleted account.

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// endSeries stops the fixture's weekly series long ago, so no date of it lands
// on the day a test runs.
func (f *bookFixture) endSeries() {
	f.exec(`UPDATE sessions SET recurrence_end_date = '2026-10-31' WHERE id = ?`, f.id)
}

// night makes a single night starting at, on UTC's clock.
func (f *bookFixture) night(name string, at time.Time) string {
	f.t.Helper()
	id := seedSession(f.t, f.db, f.camp, f.owner, name)
	f.exec(`UPDATE sessions SET scheduled_date = ?, scheduled_time = ?, scheduled_tz = 'UTC' WHERE id = ?`,
		at.Format(time.DateOnly), at.Format("15:04"), id)
	return id
}

func (f *bookFixture) fragment(w who, sid, date string) string {
	f.t.Helper()
	c, rec := f.as(w, http.MethodGet, "/x?session="+sid+"&date="+date, "", "")
	if err := f.h.LogbookNightFragment(c); err != nil {
		f.t.Fatal(err)
	}
	return rec.Body.String()
}

// A night that has begun and isn't over stays on the page, open, with the
// margin box and its answers, while next week's stays the coming night.
func TestDB_LogbookTonight(t *testing.T) {
	now := time.Now().UTC()
	for _, tt := range []struct {
		name    string
		written bool
	}{{"nothing written", false}, {"written up as it goes", true}} {
		t.Run(tt.name, func(t *testing.T) {
			f := newBookFixture(t)
			f.endSeries()
			start := now.Add(-time.Hour)
			date := start.Format(time.DateOnly)
			tonight := f.night("Tonight's game", start)
			next := f.night("Next week", now.AddDate(0, 0, 7))
			f.exec(`INSERT INTO session_attendees (session_id, user_id, status) VALUES (?,?,?)`, tonight, f.scribe, RSVPAccepted)
			if tt.written {
				f.write(tonight, date, "so far")
			}

			v := f.book(f.asPlayer(), "", false)
			e := openEntry(t, v)
			if e.ID != tonight || !e.Ongoing || e.Unwritten || e.Ahead || e.Next {
				t.Fatalf("open night = %q ongoing %v unwritten %v ahead %v", e.ID, e.Ongoing, e.Unwritten, e.Ahead)
			}
			if e.Detail == nil || e.Detail.LineDate != date || !e.Detail.AnswersOpen || e.Coming == nil {
				t.Errorf("margin box or answers missing: %+v", e.Detail)
			}
			if i := slices.IndexFunc(v.Nights, func(e logbookEntry) bool { return e.Next }); i < 0 || v.Nights[i].ID != next {
				t.Errorf("next week's night is not the coming one: %+v", v.Nights)
			}
			out := f.fragment(f.asPlayer(), tonight, date)
			if !strings.Contains(out, "tonight.") || !strings.Contains(out, "Sam is coming.") || strings.Contains(out, "there.") {
				t.Errorf("words for a night under way:\n%s", out)
			}
		})
	}
}

// Before anything is written, a writer who asks for a series' night sees its
// other begun nights too; a player sees only the one asked for.
func TestDB_LogbookSeriesEmptyPlaces(t *testing.T) {
	f := newBookFixture(t)
	f.endSeries()
	query := "?night=" + f.id + "&date=2026-10-17"
	dates := func(v logbookView) []string {
		var out []string
		for _, e := range v.Nights {
			out = append(out, e.Date)
		}
		return out
	}
	want := []string{"2026-10-03", "2026-10-10", "2026-10-17", "2026-10-24", "2026-10-31"}
	if got := dates(f.book(f.asScribe(), query, false)); !slices.Equal(got, want) {
		t.Errorf("a scribe with nothing written: %v, want %v", got, want)
	}
	if got := dates(f.book(f.asPlayer(), query, false)); !slices.Equal(got, []string{"2026-10-17"}) {
		t.Errorf("a player: %v", got)
	}
	// Nights before the first written recap stay listed for the writer.
	f.write(f.id, "2026-10-24", "later")
	if got := dates(f.book(f.asScribe(), query, false)); !slices.Equal(got, want) {
		t.Errorf("a scribe asking before the story starts: %v, want %v", got, want)
	}
}

// A dated night still to come offers a member the answer buttons, a past one
// lists who came, and a cancelled one says so though it has a recap.
func TestDB_LogbookAsks(t *testing.T) {
	f := newBookFixture(t)
	f.endSeries()
	coming := f.night("Coming", time.Now().UTC().AddDate(0, 0, 5))
	past := f.night("Past", time.Now().UTC().AddDate(0, 0, -5))
	f.exec(`INSERT INTO session_attendees (session_id, user_id, status) VALUES (?,?,?)`, past, f.scribe, RSVPAccepted)
	off := f.night("Off", time.Now().UTC().AddDate(0, 0, -9))
	f.write(off, "", "called off after all")
	f.exec(`UPDATE sessions SET status = ? WHERE id = ?`, StatusCancelled, off)

	const button = `data-cu-status="accepted"`
	if out := f.fragment(f.asPlayer(), coming, ""); !strings.Contains(out, button) {
		t.Error("a dated coming night has no answer buttons")
	}
	out := f.fragment(f.asPlayer(), past, "")
	if strings.Contains(out, button) || !strings.Contains(out, "Sam was there.") {
		t.Errorf("a past night:\n%s", out)
	}
	if out := f.fragment(f.asPlayer(), off, ""); !strings.Contains(out, "Cancelled.") {
		t.Errorf("a cancelled night with a recap does not say so:\n%s", out)
	}
}

// A merged guest's game-night records become the account's; where both had a
// row for one night the account's own stands. A deleted account's lines that
// the party can't read go.
func TestDB_AccountNightRecords(t *testing.T) {
	f := newBookFixture(t)
	ctx := context.Background()
	repo := NewSessionRepository(f.db).(*sessionRepository)
	guest := seedUser(t, f.db, "Guest")
	const d = "2026-10-10"
	f.line(f.id, d, guest, AudienceParty, "<p>shared</p>")
	f.line(f.id, d, guest, AudienceMe, "<p>mine</p>")
	f.answer(f.id, guest, d, RSVPAccepted)
	f.answer(f.id, f.player, d, RSVPDeclined)
	f.answer(f.id, guest, "2026-10-17", RSVPAccepted)
	f.exec(`INSERT INTO session_night_notes (session_id, occurrence_date, user_id, note_id) VALUES (?,?,?,?)`, f.id, d, guest, newDBID(t))
	f.exec(`INSERT INTO session_night_entries (session_id, occurrence_date, user_id, note_id) VALUES (?,?,?,?)`, f.id, d, guest, newDBID(t))
	for _, p := range []struct{ date, user, by string }{{d, guest, f.owner}, {d, f.player, guest}, {"2026-10-17", guest, guest}} {
		f.exec(`INSERT INTO session_night_presence (session_id, night_date, user_id, was_there, set_by) VALUES (?,?,?,1,?)`, f.id, p.date, p.user, p.by)
	}

	// Everyone is invited as the account's own row, which is no answer.
	single := f.night("Single", time.Now().UTC().AddDate(0, 0, 5))
	f.exec(`INSERT INTO session_attendees (session_id, user_id, status, note) VALUES (?,?,?,NULL), (?,?,?,'late')`,
		single, f.player, RSVPInvited, single, guest, RSVPAccepted)
	f.answer(f.id, f.player, "2026-10-24", RSVPCarriedYes)
	f.answer(f.id, guest, "2026-10-24", RSVPDeclined)

	for range 2 {
		if _, err := repo.ReassignNightRecords(ctx, f.camp, guest, f.player); err != nil {
			t.Fatal(err)
		}
	}
	count := func(q string, args ...any) (n int) {
		t.Helper()
		if err := f.db.QueryRow(q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, table := range []string{"session_night_lines", "session_occurrence_rsvps", "session_night_notes", "session_night_entries", "session_night_presence"} {
		if n := count(`SELECT COUNT(*) FROM `+table+` WHERE user_id = ?`, guest); n != 0 {
			t.Errorf("%s still holds %d of the guest's rows", table, n)
		}
	}
	if n := count(`SELECT COUNT(*) FROM session_night_presence WHERE set_by = ?`, guest); n != 0 {
		t.Errorf("set_by still names the guest %d times", n)
	}
	var kept string
	if err := f.db.QueryRow(`SELECT status FROM session_occurrence_rsvps WHERE user_id=? AND occurrence_date=?`, f.player, d).Scan(&kept); err != nil || kept != RSVPDeclined {
		t.Errorf("the account's own answer = %q %v", kept, err)
	}
	if n := count(`SELECT COUNT(*) FROM session_attendees WHERE session_id=? AND user_id=? AND status=? AND note='late'`, single, f.player, RSVPAccepted); n != 1 {
		t.Error("the guest's yes and note were lost to the account's invitation")
	}
	if n := count(`SELECT COUNT(*) FROM session_occurrence_rsvps WHERE user_id=? AND occurrence_date='2026-10-24' AND status=?`, f.player, RSVPDeclined); n != 1 {
		t.Error("the guest's no was lost to the account's carried yes")
	}
	if n := count(`SELECT COUNT(*) FROM session_night_lines WHERE user_id = ?`, f.player); n != 2 {
		t.Errorf("lines moved = %d", n)
	}

	if _, err := repo.DeletePrivateNightLines(ctx, f.player); err != nil {
		t.Fatal(err)
	}
	if n := count(`SELECT COUNT(*) FROM session_night_lines WHERE user_id = ?`, f.player); n != 1 {
		t.Errorf("after deleting the account's private lines = %d, want the shared one", n)
	}
}
