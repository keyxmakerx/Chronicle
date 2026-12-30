package sessions

// series_ask_test.go pins which answers settle a series' "are you coming?"
// ask, and that the bell counts one night's asks once.

import (
	"context"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/patch"
)

func TestSeriesAskClearedOnlyByTheNextNight(t *testing.T) {
	now := time.Date(2026, 11, 18, 18, 0, 0, 0, time.UTC)
	kind, start := RecurrenceWeekly, "2026-11-20"
	const next, later = "2026-11-20", "2026-11-27"
	day := func(d string) *string { return &d }

	tests := []struct {
		name    string
		app     *string // the date an answer in the app names; nil for none
		mailed  string  // the night an email link names, when not in the app
		cleared bool
	}{
		{name: "in the app, no date named", cleared: true},
		{name: "in the app, the next night", app: day(next), cleared: true},
		{name: "in the app, a later night", app: day(later)},
		{name: "by email, the next night", mailed: next, cleared: true},
		{name: "by email, a later night", mailed: later},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sess := &Session{ID: "S", CampaignID: "c1", Status: StatusPlanned, IsRecurring: true, RecurrenceType: &kind, ScheduledDate: &start}
			cleared := false
			repo := &mockSessionRepo{
				findByIDFn: func(context.Context, string) (*Session, error) { return sess, nil },
				findRSVPTokenFn: func(context.Context, string) (*RSVPToken, error) {
					return &RSVPToken{SessionID: "S", UserID: "me", Action: RSVPAccepted, Night: tt.mailed, ExpiresAt: time.Now().Add(time.Hour)}, nil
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
