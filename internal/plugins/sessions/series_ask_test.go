package sessions

// series_ask_test.go pins which answers mark an "are you coming?" ask read,
// and that the bell counts one night's asks once.

import (
	"context"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/patch"
)

// A series' ask is asked again about the date after, so no answer marks it
// read; a single night's answer does.
func TestAnswerMarksAskRead(t *testing.T) {
	now := time.Date(2026, 11, 18, 18, 0, 0, 0, time.UTC)
	kind, start := RecurrenceWeekly, "2026-11-20"
	const next, later = "2026-11-20", "2026-11-27"
	day := func(d string) *string { return &d }

	tests := []struct {
		name    string
		single  bool
		app     *string // the date an answer in the app names; nil for none
		mailed  string  // the night an email link names, when not in the app
		cleared bool
	}{
		{name: "series, no date named"},
		{name: "series, the next night", app: day(next)},
		{name: "series, a later night", app: day(later)},
		{name: "series, by email", mailed: next},
		{name: "single night, in the app", single: true, cleared: true},
		{name: "single night, by email", single: true, mailed: "-", cleared: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sess := &Session{ID: "S", CampaignID: "c1", Status: StatusPlanned, IsRecurring: true, RecurrenceType: &kind, ScheduledDate: &start}
			if tt.single {
				sess.IsRecurring, sess.RecurrenceType = false, nil
			}
			night := tt.mailed
			if night == "-" {
				night = ""
			}
			cleared := false
			repo := &mockSessionRepo{
				findByIDFn: func(context.Context, string) (*Session, error) { return sess, nil },
				findRSVPTokenFn: func(context.Context, string) (*RSVPToken, error) {
					return &RSVPToken{SessionID: "S", UserID: "me", Action: RSVPAccepted, Night: night, ExpiresAt: time.Now().Add(time.Hour)}, nil
				},
				markReadForLinkFn: func(context.Context, string, string, string) error { cleared = true; return nil },
			}
			svc := &sessionService{repo: repo, clock: func() time.Time { return now }}
			var err error
			if tt.mailed != "" {
				_, err = svc.ApplyRSVPToken(context.Background(), "t")
			} else {
				err = svc.RespondRSVP(context.Background(), sess, "me", RSVPAccepted, tt.app, patch.Field[string]{})
			}
			if err != nil {
				t.Fatal(err)
			}
			if cleared != tt.cleared {
				t.Errorf("ask cleared = %v, want %v", cleared, tt.cleared)
			}
		})
	}
}

func TestSettledAsks_CountsOneNightOnce(t *testing.T) {
	kind, start := RecurrenceWeekly, "2020-01-03"
	repo := &mockSessionRepo{findByIDFn: func(context.Context, string) (*Session, error) {
		return &Session{ID: "S", CampaignID: "c1", Status: StatusPlanned, IsRecurring: true, RecurrenceType: &kind, ScheduledDate: &start}, nil
	}}
	h := &Handler{svc: &sessionService{repo: repo}}
	a, b := note(NotifSessionScheduled, false, sessionLink("c1", "S")), note(NotifSessionScheduled, false, sessionLink("c1", "S"))
	a.ID, b.ID = "newer", "older"
	a.UserID, b.UserID = "me", "me"

	settled, reworded := h.settledAsks(context.Background(), "me", []Notification{a, b})
	if len(settled) != 1 || !settled["older"] {
		t.Errorf("settled = %v, want only the older row", settled)
	}
	if got := sessionIDFromLink(a.Link); got != "S" {
		t.Errorf("stored link no longer names its session: %q", got)
	}
	if r, ok := reworded["newer"]; !ok || *r.Link == *a.Link {
		t.Errorf("the open ask should name its next night: %+v", reworded)
	}
}
