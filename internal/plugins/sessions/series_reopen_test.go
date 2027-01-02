package sessions

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/patch"
)

// A played night set back to planned and played again continues the series it
// already continued, instead of starting a second one beside it.
func TestDB_ReplayingANightKeepsOneSeries(t *testing.T) {
	if testing.Short() {
		t.Skip("row-level test")
	}
	db := newScratchDB(t)
	campID, userID := seedCampaign(t, db)
	svc := NewSessionService(NewSessionRepository(db), nil, nil)
	ctx := context.Background()

	first, err := svc.CreateSession(ctx, campID, CreateSessionInput{
		Name: "Saturday game", ScheduledDate: strp("2027-01-02"), ScheduledTime: strp("16:00"), ScheduledTZ: strp("America/Chicago"),
		IsRecurring: true, RecurrenceType: strp(RecurrenceBiWeekly), RecurrenceInterval: 2, CreatedBy: userID,
	})
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	set := func(id, status string) *Session {
		t.Helper()
		next, err := svc.UpdateSession(ctx, id, UpdateSessionInput{Status: patch.Of(status)})
		if err != nil {
			t.Fatalf("set %s: %v", status, err)
		}
		return next
	}
	nights := func(date string) int {
		t.Helper()
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE campaign_id = ? AND scheduled_date = ?`, campID, date).Scan(&n); err != nil {
			t.Fatalf("count: %v", err)
		}
		return n
	}

	next := set(first.ID, StatusCompleted)
	if next == nil || derefStr(next.ScheduledDate) != "2027-01-16" {
		t.Fatalf("playing a night made %+v, want 16 January", next)
	}
	set(first.ID, StatusPlanned)
	if again := set(first.ID, StatusCompleted); again != nil {
		t.Errorf("playing it again made another night: %s", derefStr(again.ScheduledDate))
	}
	if n := nights("2027-01-16"); n != 1 {
		t.Errorf("%d nights on 16 January, want 1", n)
	}

	// Called off, the next night stays called off.
	set(next.ID, StatusCancelled)
	set(first.ID, StatusPlanned)
	set(first.ID, StatusCompleted)
	if n := nights("2027-01-16"); n != 1 {
		t.Errorf("%d nights on 16 January after calling it off, want 1", n)
	}

	// The series itself still goes on from the night it stands on.
	set(next.ID, StatusPlanned)
	if third := set(next.ID, StatusCompleted); third == nil || derefStr(third.ScheduledDate) != "2027-01-30" {
		t.Errorf("playing 16 January made %+v, want 30 January", third)
	}
}

func TestSeriesGoesOn(t *testing.T) {
	night := func(change func(*Session)) Session {
		s := Session{ID: "next", CampaignID: "c1", Name: "Saturday game", Status: StatusPlanned, IsRecurring: true, CreatedBy: "gm",
			ScheduledDate: strp("2027-01-16"), ScheduledTime: strp("16:00"), RecurrenceType: strp(RecurrenceBiWeekly), RecurrenceInterval: 1, CreatedAt: time.Now()}
		if change != nil {
			change(&s)
		}
		return s
	}
	played := night(func(s *Session) { s.ID, s.ScheduledDate, s.Status = "played", strp("2027-01-02"), StatusCompleted })
	tests := []struct {
		name string
		row  Session
		want bool
	}{
		{"the row playing it made", night(nil), true},
		{"played itself since", night(func(s *Session) { s.Status = StatusCompleted }), true},
		{"called off", night(func(s *Session) { s.Status = StatusCancelled }), true},
		{"renamed", night(func(s *Session) { s.Name = "Session 13" }), true},
		{"at a new time", night(func(s *Session) { s.ScheduledTime = strp("18:00") }), true},
		{"another group's game that day", night(func(s *Session) { s.Name, s.ScheduledTime = "Sunday crew", strp("20:00") }), false},
		{"another game with no time set", night(func(s *Session) { s.Name, s.ScheduledTime = "Sunday crew", nil }), false},
		{"a one-off on that day", night(func(s *Session) { s.IsRecurring = false }), false},
		{"another day", night(func(s *Session) { s.ScheduledDate = strp("2027-01-23") }), false},
		{"a weekly game", night(func(s *Session) { s.RecurrenceType = strp(RecurrenceWeekly) }), false},
		{"another person's game", night(func(s *Session) { s.CreatedBy = "someone" }), false},
		{"the played night itself", played, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newTestSessionService(&mockSessionRepo{listByCampaignFn: func(context.Context, string) ([]Session, error) {
				return []Session{tt.row}, nil
			}}).(*sessionService)
			if got := svc.seriesGoesOn(context.Background(), &played); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSeriesBefore(t *testing.T) {
	row := func(id, date, status, name string) Session {
		return Session{ID: id, Name: name, Status: status, IsRecurring: true, CreatedBy: "gm", ScheduledDate: &date,
			RecurrenceType: strp(RecurrenceWeekly), RecurrenceInterval: 1}
	}
	rows := []Session{
		row("s3", "2027-01-16", StatusPlanned, "Saturday game"),
		row("s2", "2027-01-09", StatusCompleted, "Saturday game"),
		row("s1", "2027-01-02", StatusCompleted, "Saturday game"),
		row("other", "2027-01-09", StatusCompleted, "Another table"),
		row("off", "2027-01-09", StatusCancelled, "Saturday game"),
	}
	for id, want := range map[string]string{"s3": "s2 s1", "s1": "", "gone": ""} {
		if got := strings.Join(seriesBefore(rows, id), " "); got != want {
			t.Errorf("before %s: got %q, want %q", id, got, want)
		}
	}
}
