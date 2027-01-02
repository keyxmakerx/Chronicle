package sessions

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

func weeklySeries(start string, skipped ...string) Session {
	weekly, at, tz := RecurrenceWeekly, "19:00", "America/Chicago"
	s := Session{ID: "s1", CampaignID: "c1", Name: "Thursday game", Status: StatusPlanned,
		ScheduledDate: &start, ScheduledTime: &at, ScheduledTZ: &tz, IsRecurring: true, RecurrenceType: &weekly}
	if len(skipped) > 0 {
		s.Skipped = map[string]bool{}
		for _, d := range skipped {
			s.Skipped[d] = true
		}
	}
	return s
}

func TestOccurrenceDatesLeavesSkippedNightsOut(t *testing.T) {
	tests := []struct {
		name    string
		skipped []string
		want    []string
	}{
		{"none skipped", nil, []string{"2026-12-10", "2026-12-17", "2026-12-24", "2026-12-31"}},
		{"one skipped", []string{"2026-12-24"}, []string{"2026-12-10", "2026-12-17", "2026-12-31"}},
		{"first night skipped", []string{"2026-12-10"}, []string{"2026-12-17", "2026-12-24", "2026-12-31"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := occurrenceDates(weeklySeries("2026-12-10", tt.skipped...), "2026-12-01", "2026-12-31")
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNextUpcomingOccurrenceSkipsSkippedNights(t *testing.T) {
	tests := []struct {
		name, today string
		skipped     []string
		want        string
	}{
		{"start night skipped", "2026-12-01", []string{"2026-12-10"}, "2026-12-17"},
		{"later night skipped", "2026-12-20", []string{"2026-12-24"}, "2026-12-31"},
		{"nothing skipped", "2026-12-20", nil, "2026-12-24"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := weeklySeries("2026-12-10", tt.skipped...)
			if got := nextUpcomingOccurrenceDate(&s, tt.today); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMoveOccurrence(t *testing.T) {
	tests := []struct {
		name               string
		occ, date, at      string
		wantErr            bool
		wantTime, wantSkip string
	}{
		{"moves one night, keeps the time", "2026-12-24", "2026-12-26", "", false, "19:00", "2026-12-24"},
		{"moves one night to a new time", "2026-12-24", "2026-12-26", "18:30", false, "18:30", "2026-12-24"},
		{"not a night of the series", "2026-12-25", "2026-12-26", "", true, "", ""},
		{"bad date", "2026-12-24", "26/12/2026", "", true, "", ""},
		{"bad time", "2026-12-24", "2026-12-26", "7pm", true, "", ""},
		{"no change", "2026-12-24", "2026-12-24", "19:00", true, "", ""},
		{"a night that has passed", "2026-12-03", "2026-12-26", "", true, "", ""},
		{"to a day that has passed", "2026-12-24", "2026-12-02", "", true, "", ""},
		{"onto another night of the series", "2026-12-24", "2026-12-31", "", true, "", ""},
		{"same day, new time", "2026-12-24", "2026-12-24", "20:00", false, "20:00", "2026-12-24"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var created *Session
			var skipped, movedTo string
			repo := &mockSessionRepo{
				findByIDFn: func(_ context.Context, id string) (*Session, error) {
					if created != nil && id == created.ID {
						return created, nil
					}
					s := weeklySeries("2026-11-26")
					return &s, nil
				},
				createFn: func(_ context.Context, _ string, s *Session) error {
					s.ID = "new1"
					created = s
					return nil
				},
				skipOccurrenceFn: func(_ context.Context, sid, date string, to *string) error {
					skipped = date
					if to != nil {
						movedTo = *to
					}
					return nil
				},
			}
			svc := newTestSessionService(repo).(*sessionService)
			svc.clock = func() time.Time { return time.Date(2026, 12, 4, 18, 0, 0, 0, time.UTC) }
			night, err := svc.MoveOccurrence(context.Background(), "c1", "s1",
				MoveOccurrenceInput{OccurrenceDate: tt.occ, NewDate: tt.date, NewTime: tt.at, MovedBy: "u1"})
			if tt.wantErr {
				if err == nil {
					t.Fatal("want an error")
				}
				if created != nil || skipped != "" {
					t.Fatalf("a refused move must change nothing (created %v, skipped %q)", created, skipped)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if night.IsRecurring || strPtrVal(night.ScheduledDate) != tt.date || strPtrVal(night.ScheduledTime) != tt.wantTime {
				t.Fatalf("new night %+v, want a one-off on %s at %s", night, tt.date, tt.wantTime)
			}
			if strPtrVal(night.ScheduledTZ) != "America/Chicago" || night.Name != "Thursday game" {
				t.Fatalf("new night must keep the series' name and zone, got %q %q", night.Name, strPtrVal(night.ScheduledTZ))
			}
			if skipped != tt.wantSkip || movedTo != "new1" {
				t.Fatalf("skipped %q moved to %q, want %q moved to new1", skipped, movedTo, tt.wantSkip)
			}
		})
	}
}

func TestMoveOccurrenceRefusesAnotherCampaignsSeries(t *testing.T) {
	repo := &mockSessionRepo{findByIDFn: func(context.Context, string) (*Session, error) {
		s := weeklySeries("2026-12-10")
		return &s, nil
	}}
	_, err := newTestSessionService(repo).MoveOccurrence(context.Background(), "other", "s1",
		MoveOccurrenceInput{OccurrenceDate: "2026-12-24", NewDate: "2026-12-26"})
	if err == nil {
		t.Fatal("a series from another campaign must not move")
	}
}

func TestMoveOccurrenceRefusesASeriesNoLongerPlanned(t *testing.T) {
	for _, st := range []string{StatusCompleted, StatusCancelled} {
		repo := &mockSessionRepo{findByIDFn: func(context.Context, string) (*Session, error) {
			s := weeklySeries("2026-12-10")
			s.Status = st
			return &s, nil
		}}
		svc := newTestSessionService(repo).(*sessionService)
		svc.clock = func() time.Time { return time.Date(2026, 12, 4, 18, 0, 0, 0, time.UTC) }
		if _, err := svc.MoveOccurrence(context.Background(), "c1", "s1",
			MoveOccurrenceInput{OccurrenceDate: "2026-12-24", NewDate: "2026-12-26"}); err == nil {
			t.Fatalf("a %s series must not have a night moved", st)
		}
	}
}

// Mark Complete hands the series on to a new row; a night moved off the
// old row must stay off the new one, or it comes back with a bell.
func TestMarkCompleteCarriesSkippedNights(t *testing.T) {
	var from, to, since string
	repo := &mockSessionRepo{
		createFn: func(_ context.Context, _ string, s *Session) error { return nil },
		carrySkipsFn: func(_ context.Context, f, t, d string) error {
			from, to, since = f, t, d
			return nil
		},
	}
	svc := newTestSessionService(repo).(*sessionService)
	done := weeklySeries("2026-12-10")
	done.Status = StatusCompleted
	next, _ := svc.generateNextOccurrence(context.Background(), &done)
	if next == nil {
		t.Fatal("want the next night")
	}
	if from != "s1" || to != next.ID || since != "2026-12-17" {
		t.Fatalf("carried skips from %q to %q since %q, want s1 to %q since 2026-12-17", from, to, since, next.ID)
	}
}

// A night set back to planned and marked played again must not run the series
// twice.
func TestMarkCompleteAgainMakesNoSecondSeries(t *testing.T) {
	done := weeklySeries("2026-12-10")
	done.Status = StatusCompleted
	other := weeklySeries("2026-12-17")
	other.ID, other.Name = "s9", "Another series"
	mine := weeklySeries("2026-12-17")
	mine.ID = "s2"
	tests := []struct {
		name string
		rows []Session
		want int
	}{
		{"the first time", []Session{done, other}, 1},
		{"again", []Session{done, other, mine}, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			made := 0
			svc := newTestSessionService(&mockSessionRepo{
				createFn:         func(context.Context, string, *Session) error { made++; return nil },
				listByCampaignFn: func(context.Context, string) ([]Session, error) { return tc.rows, nil },
			}).(*sessionService)
			if _, err := svc.generateNextOccurrence(context.Background(), &done); err != nil || made != tc.want {
				t.Errorf("made %d nights (%v), want %d", made, err, tc.want)
			}
		})
	}
}

func TestScheduleMoved(t *testing.T) {
	d1, d2, t1, t2, z := "2026-12-10", "2026-12-12", "19:00", "20:00", "America/Chicago"
	tests := []struct {
		name          string
		before, after Session
		want          bool
	}{
		{"same night", Session{ScheduledDate: &d1, ScheduledTime: &t1}, Session{ScheduledDate: &d1, ScheduledTime: &t1}, false},
		{"another day", Session{ScheduledDate: &d1}, Session{ScheduledDate: &d2}, true},
		{"another time", Session{ScheduledDate: &d1, ScheduledTime: &t1}, Session{ScheduledDate: &d1, ScheduledTime: &t2}, true},
		{"another zone", Session{ScheduledDate: &d1}, Session{ScheduledDate: &d1, ScheduledTZ: &z}, true},
	}
	for _, tt := range tests {
		if got := scheduleMoved(&tt.before, &tt.after); got != tt.want {
			t.Errorf("%s: scheduleMoved = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// A moved night invites everyone the "check your answer" notice missed.
func TestMembersNotIn(t *testing.T) {
	members := []campaigns.CampaignMember{{UserID: "dm"}, {UserID: "ana"}, {UserID: "bo"}, {UserID: "cy"}}
	got := membersNotIn(members, []string{"dm", "ana"})
	if len(got) != 2 || got[0].UserID != "bo" || got[1].UserID != "cy" {
		t.Fatalf("membersNotIn = %+v, want bo and cy", got)
	}
}

// Each member hears about a move once per channel: one bell and one email.
func TestMoveInvitees(t *testing.T) {
	members := []campaigns.CampaignMember{{UserID: "dm"}, {UserID: "yes"}, {UserID: "no"}, {UserID: "quiet"}}
	ids := func(ms []campaigns.CampaignMember) []string {
		var out []string
		for _, m := range ms {
			out = append(out, m.UserID)
		}
		return out
	}
	bell, mail := moveInvitees(members, "dm", []string{"yes", "no"}, []string{"yes"})
	if !reflect.DeepEqual(bell, []string{"quiet"}) {
		t.Errorf("bell = %v, want only the member who never answered", bell)
	}
	if got := ids(mail); !reflect.DeepEqual(got, []string{"no", "quiet"}) {
		t.Errorf("email = %v, want the member who said no and the one who never answered", got)
	}
	bell, mail = moveInvitees(members, "dm", nil, []string{"yes"})
	if !reflect.DeepEqual(bell, []string{"yes", "no", "quiet"}) || len(mail) != 3 {
		t.Errorf("with no answers yet everyone but the mover is invited, got bell %v email %v", bell, ids(mail))
	}
}
