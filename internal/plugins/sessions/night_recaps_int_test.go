package sessions

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
)

// recapFixture is a weekly game night from 3 Oct 2026, read on 20 Oct.
type recapFixture struct {
	t          *testing.T
	db         *sql.DB
	svc        SessionService
	camp, user string
	id         string
}

const fixturePic = "0b0e7a5e-0000-4000-8000-000000000001"

func newRecapFixture(t *testing.T) *recapFixture {
	t.Helper()
	db := newScratchDB(t)
	svc := NewSessionService(NewSessionRepository(db), nil, nil)
	svc.(*sessionService).clock = func() time.Time { return time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC) }
	camp, user := seedCampaign(t, db)
	f := &recapFixture{t: t, db: db, svc: svc, camp: camp, user: user}
	f.exec(`INSERT INTO media_files (id, campaign_id, uploaded_by, filename, original_name, mime_type, file_size) VALUES (?,?,?,'a.jpg','a.jpg','image/jpeg',1)`, fixturePic, camp, user)
	d, rt := "2026-10-03", RecurrenceWeekly
	s, err := svc.CreateSession(context.Background(), camp, CreateSessionInput{Name: "Friday table", ScheduledDate: &d, IsRecurring: true, RecurrenceType: &rt, CreatedBy: user})
	if err != nil {
		t.Fatal(err)
	}
	f.id = s.ID
	return f
}

func (f *recapFixture) exec(q string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Exec(q, args...); err != nil {
		f.t.Fatalf("%s: %v", q, err)
	}
}

func (f *recapFixture) write(id, date, text string) {
	f.t.Helper()
	html := "<p>" + text + "</p>"
	if err := f.svc.UpdateNightRecap(context.Background(), id, date, &html, &html); err != nil {
		f.t.Fatalf("write %s: %v", date, err)
	}
}

// own is the row's own recap; dated its other records by date.
func (f *recapFixture) state(id string) (own string, dated map[string]string) {
	f.t.Helper()
	s, err := f.svc.GetSession(context.Background(), id)
	if err != nil {
		f.t.Fatal(err)
	}
	dated = map[string]string{}
	for _, n := range s.NightRecaps {
		dated[n.Date] = strPtrVal(n.RecapHTML)
	}
	return strPtrVal(s.RecapHTML), dated
}

func (f *recapFixture) expect(id, own string, dated map[string]string) {
	f.t.Helper()
	gotOwn, got := f.state(id)
	if gotOwn != own {
		f.t.Errorf("own recap = %q, want %q", gotOwn, own)
	}
	if len(got) != len(dated) {
		f.t.Errorf("dated = %v, want %v", got, dated)
		return
	}
	for d, v := range dated {
		if got[d] != v {
			f.t.Errorf("night %s = %q, want %q", d, got[d], v)
		}
	}
}

// target is the night of the fixture's game night a picture save names.
func (f *recapFixture) target(date string) NightTarget {
	f.t.Helper()
	s, err := f.svc.GetSession(context.Background(), f.id)
	if err != nil {
		f.t.Fatal(err)
	}
	return targetOf(s, date)
}

func (f *recapFixture) update(in UpdateSessionInput) (*Session, error) {
	return f.svc.UpdateSession(context.Background(), f.id, in)
}

func TestDB_NightRecaps_EachWeekItsOwn(t *testing.T) {
	f := newRecapFixture(t)
	ctx := context.Background()
	f.write(f.id, "", "one") // a recap saved before nights had their own
	f.write(f.id, "2026-10-10", "two")
	f.expect(f.id, "<p>one</p>", map[string]string{"2026-10-10": "<p>two</p>"})
	f.write(f.id, "2026-10-10", "two again")
	f.write(f.id, "2026-10-03", "one again")
	f.expect(f.id, "<p>one again</p>", map[string]string{"2026-10-10": "<p>two again</p>"})

	html := "<p>x</p>"
	if err := f.svc.UpdateNightRecap(ctx, f.id, "2026-10-11", &html, &html); apperror.SafeCode(err) != http.StatusBadRequest {
		t.Errorf("a date that is not a night: %v", err)
	}

	// Posted is stamped when the night is first written, not on a later edit.
	var first, second time.Time
	q := `SELECT recap_posted_at FROM session_night_recaps WHERE session_id = ? AND night_date = '2026-10-10'`
	if err := f.db.QueryRow(q, f.id).Scan(&first); err != nil {
		t.Fatalf("posted: %v", err)
	}
	f.exec(`UPDATE session_night_recaps SET recap_posted_at = '2020-01-01' WHERE session_id = ?`, f.id)
	f.write(f.id, "2026-10-10", "edited")
	if err := f.db.QueryRow(q, f.id).Scan(&second); err != nil || second.Year() != 2020 {
		t.Errorf("an edit restamped the night: %v, %v", second, err)
	}

	nights, err := NewLogbookReader(f.db).Nights(ctx, f.camp, f.user)
	if err != nil || len(nights) != 2 || nights[0].Date != "2026-10-03" || nights[0].Slot != "" ||
		nights[1].Date != "2026-10-10" || nights[1].Slot != "2026-10-10" || nights[1].RecapHTML != "<p>edited</p>" {
		t.Errorf("logbook = %+v, %v", nights, err)
	}
	f.exec(`INSERT INTO session_occurrence_rsvps (session_id, user_id, occurrence_date, status) VALUES (?,?,'2026-10-10',?)`, f.id, f.user, RSVPDeclined)
	nights, _ = NewLogbookReader(f.db).Nights(ctx, f.camp, f.user)
	if len(nights) != 2 || nights[0].Declined || !nights[1].Declined {
		t.Errorf("away is per date: %+v", nights)
	}
	since, err := NewSinceReader(f.db).RecapsSince(ctx, f.camp, time.Date(2019, 1, 1, 0, 0, 0, 0, time.UTC), SinceViewer{})
	if err != nil || len(since) != 2 {
		t.Fatalf("since = %+v, %v", since, err)
	}
	for _, it := range since {
		if it.Night != "2026-10-03" && it.Night != "2026-10-10" {
			t.Errorf("a series link names its date: %+v", it)
		}
	}

	// Trash keeps the dated recaps out of sight and brings them back; a purge
	// takes them.
	if _, err := f.svc.DeleteSession(ctx, f.id); err != nil {
		t.Fatal(err)
	}
	if nights, _ = NewLogbookReader(f.db).Nights(ctx, f.camp, f.user); len(nights) != 0 {
		t.Errorf("a trashed night is still in the logbook: %+v", nights)
	}
	if _, _, _, err := f.svc.RestoreSession(ctx, f.id); err != nil {
		t.Fatal(err)
	}
	f.expect(f.id, "<p>one again</p>", map[string]string{"2026-10-10": "<p>edited</p>"})
	f.exec(`DELETE FROM sessions WHERE id = ?`, f.id)
	var left int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM session_night_recaps`).Scan(&left); err != nil || left != 0 {
		t.Errorf("purge left %d rows, %v", left, err)
	}
}

func TestDB_NightRecaps_MarkComplete(t *testing.T) {
	f := newRecapFixture(t)
	ctx := context.Background()
	f.write(f.id, "", "one")
	f.write(f.id, "2026-10-10", "two")
	f.write(f.id, "2026-10-17", "three")
	store := NewNightPictures(f.db)
	if err := store.SetPicture(ctx, f.id, f.target("2026-10-10"), fixturePic); err != nil {
		t.Fatal(err)
	}
	next, err := f.update(UpdateSessionInput{Status: patch.Of(StatusCompleted)})
	if err != nil || next == nil {
		t.Fatalf("complete: %v, %v", next, err)
	}
	f.expect(f.id, "<p>one</p>", map[string]string{})
	f.expect(next.ID, "<p>two</p>", map[string]string{"2026-10-17": "<p>three</p>"})
	if pic, err := store.Picture(ctx, next.ID, ""); err != nil || pic != fixturePic {
		t.Errorf("the next night's picture went with it: %q, %v", pic, err)
	}
}

// A night between the played one and the next, left by a change of pattern,
// stays readable on the played row.
func TestDB_NightRecaps_BetweenPlayedAndNext(t *testing.T) {
	f := newRecapFixture(t)
	f.write(f.id, "2026-10-10", "two")
	if _, err := f.update(UpdateSessionInput{RecurrenceType: patch.Of(RecurrenceBiWeekly)}); err != nil {
		t.Fatal(err)
	}
	next, err := f.update(UpdateSessionInput{Status: patch.Of(StatusCompleted)})
	if err != nil || next == nil {
		t.Fatalf("complete: %v, %v", next, err)
	}
	f.expect(f.id, "", map[string]string{"2026-10-10": "<p>two</p>"})
	f.expect(next.ID, "", map[string]string{})
	f.write(f.id, "2026-10-10", "two, edited")
	f.expect(f.id, "", map[string]string{"2026-10-10": "<p>two, edited</p>"})
}

func TestDB_NightRecaps_MoveOneNight(t *testing.T) {
	for _, tt := range []struct {
		name, night, to string
		own             string
		dated           map[string]string
	}{
		{"a later night", "2026-10-24", "2026-10-26", "<p>one</p>", map[string]string{}},
		{"the series' own date", "2026-10-03", "2026-10-26", "", map[string]string{"2026-10-24": "<p>moving</p>"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newRecapFixture(t)
			ctx := context.Background()
			// Only a night not yet past can be moved.
			f.svc.(*sessionService).clock = func() time.Time { return time.Date(2026, 10, 3, 12, 0, 0, 0, time.UTC) }
			store := NewNightPictures(f.db)
			want := "<p>moving</p>"
			slot := tt.night
			if tt.night == "2026-10-03" {
				f.write(f.id, "", "one")
				f.write(f.id, "2026-10-24", "moving")
				slot, want = "", "<p>one</p>"
			} else {
				f.write(f.id, "", "one")
				f.write(f.id, tt.night, "moving")
			}
			if err := store.SetPicture(ctx, f.id, f.target(slot), fixturePic); err != nil {
				t.Fatal(err)
			}
			one, err := f.svc.MoveOccurrence(ctx, f.camp, f.id, MoveOccurrenceInput{OccurrenceDate: tt.night, NewDate: tt.to, MovedBy: f.user})
			if err != nil {
				t.Fatal(err)
			}
			f.expect(one.ID, want, map[string]string{})
			f.expect(f.id, tt.own, tt.dated)
			if pic, _ := store.Picture(ctx, one.ID, ""); pic != fixturePic {
				t.Errorf("picture did not move: %q", pic)
			}
			if pic, _ := store.Picture(ctx, f.id, slot); pic != "" {
				t.Errorf("picture stayed behind: %q", pic)
			}
		})
	}
}

func TestDB_NightRecaps_DateAndRepeatChanges(t *testing.T) {
	f := newRecapFixture(t)
	ctx := context.Background()
	f.write(f.id, "", "one")
	f.write(f.id, "2026-10-10", "two")

	// The series now starts a week later: each recap keeps its date, and the
	// night that is now the row's own moves into the row.
	if _, err := f.update(UpdateSessionInput{ScheduledDate: patch.Of("2026-10-10")}); err != nil {
		t.Fatal(err)
	}
	f.expect(f.id, "<p>two</p>", map[string]string{"2026-10-03": "<p>one</p>"})

	// And to a day nothing is written for.
	if _, err := f.update(UpdateSessionInput{ScheduledDate: patch.Of("2026-10-15")}); err != nil {
		t.Fatal(err)
	}
	written := map[string]string{"2026-10-03": "<p>one</p>", "2026-10-10": "<p>two</p>"}
	f.expect(f.id, "", written)
	f.write(f.id, "2026-10-03", "one") // no longer a night, still editable

	for _, repeat := range []bool{false, true} {
		if _, err := f.update(UpdateSessionInput{IsRecurring: patch.Of(repeat)}); err != nil {
			t.Fatal(err)
		}
		f.expect(f.id, "", written)
		if nights, err := NewLogbookReader(f.db).Nights(ctx, f.camp, f.user); err != nil || len(nights) != 2 {
			t.Errorf("repeat %v: logbook = %+v, %v", repeat, nights, err)
		}
	}
}

// A one-off night takes its recap along when it moves, and is refused a date
// that already has a written recap of its own.
func TestDB_NightRecaps_OneOffMove(t *testing.T) {
	f := newRecapFixture(t)
	f.write(f.id, "2026-10-10", "two")
	if _, err := f.update(UpdateSessionInput{IsRecurring: patch.Of(false)}); err != nil {
		t.Fatal(err)
	}
	f.write(f.id, "", "one")
	if _, err := f.update(UpdateSessionInput{ScheduledDate: patch.Of("2026-10-08")}); err != nil {
		t.Fatal(err)
	}
	f.expect(f.id, "<p>one</p>", map[string]string{"2026-10-10": "<p>two</p>"})
	_, err := f.update(UpdateSessionInput{ScheduledDate: patch.Of("2026-10-10")})
	if apperror.SafeCode(err) != http.StatusConflict {
		t.Fatalf("moving onto a written night: %v", err)
	}
	for _, want := range []string{"Sat, Oct 10, 2026", "Delete the text of one of them"} {
		if msg := apperror.SafeMessage(err); !strings.Contains(msg, want) {
			t.Errorf("message %q does not say %q", msg, want)
		}
	}
	f.expect(f.id, "<p>one</p>", map[string]string{"2026-10-10": "<p>two</p>"})
	if s, err := f.svc.GetSession(context.Background(), f.id); err != nil || strPtrVal(s.ScheduledDate) != "2026-10-08" {
		t.Errorf("the refused move changed the date: %v", err)
	}
}

// Correcting a played night's date takes its recap with it.
func TestDB_NightRecaps_PlayedRowDateFix(t *testing.T) {
	f := newRecapFixture(t)
	f.write(f.id, "", "one")
	if _, err := f.update(UpdateSessionInput{Status: patch.Of(StatusCompleted)}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.update(UpdateSessionInput{ScheduledDate: patch.Of("2026-10-02")}); err != nil {
		t.Fatal(err)
	}
	f.expect(f.id, "<p>one</p>", map[string]string{})
}

// A picture set ahead of time follows a rescheduled series; one on a night
// already begun stays with that date.
func TestDB_NightRecaps_PictureAloneOnReschedule(t *testing.T) {
	for _, tt := range []struct {
		name, today string
		stays       bool
	}{{"not yet begun", "2026-10-01", false}, {"begun", "2026-10-20", true}} {
		t.Run(tt.name, func(t *testing.T) {
			f := newRecapFixture(t)
			ctx := context.Background()
			day, _ := time.Parse("2006-01-02", tt.today)
			f.svc.(*sessionService).clock = func() time.Time { return day.Add(12 * time.Hour) }
			store := NewNightPictures(f.db)
			if err := store.SetPicture(ctx, f.id, f.target(""), fixturePic); err != nil {
				t.Fatal(err)
			}
			if _, err := f.update(UpdateSessionInput{ScheduledDate: patch.Of("2026-10-04")}); err != nil {
				t.Fatal(err)
			}
			own, _ := store.Picture(ctx, f.id, "")
			old, _ := store.Picture(ctx, f.id, "2026-10-03")
			if (old == fixturePic) != tt.stays || (own == fixturePic) == tt.stays {
				t.Errorf("own %q, old date %q", own, old)
			}
		})
	}
}
