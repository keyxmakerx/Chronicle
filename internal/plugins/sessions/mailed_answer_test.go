package sessions

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// A mailed answer to a repeating night must show where the calendar reads it,
// on the night the email named, whenever it is pressed.
func TestApplyRSVPToken_AnswersTheMailedNight(t *testing.T) {
	str := func(s string) *string { return &s }
	at := func(day, h int) time.Time { return time.Date(2026, 12, day, h, 0, 0, 0, time.UTC) }
	series := func() *Session {
		s := weeklySeries("2026-12-03")
		s.ScheduledTime, s.ScheduledTZ = str("19:00"), str("UTC")
		return &s
	}
	oneOff := func() *Session {
		s := series()
		s.IsRecurring, s.RecurrenceType = false, nil
		s.ScheduledDate = str("2026-12-10")
		return s
	}
	skipping := func() *Session {
		s := series()
		s.Skipped = map[string]bool{"2026-12-10": true}
		return s
	}
	for _, tt := range []struct {
		name         string
		sess         func() *Session
		night        string
		mailed, now  time.Time
		wantNight    string
		wantAttendee bool
	}{
		{"pressed the same day", series, "2026-12-10", at(5, 12), at(5, 13), "2026-12-10", true},
		{"mailed before the first night", series, "2026-12-03", at(1, 12), at(2, 12), "2026-12-03", true},
		{"pressed during the night", series, "2026-12-10", at(5, 12), at(10, 22), "2026-12-10", true},
		{"pressed after that night is over", series, "2026-12-10", at(5, 12), at(11, 12), "", false},
		{"that night has moved off the series", skipping, "2026-12-10", at(5, 12), at(6, 12), "", false},
		{"that night is not one of the series' any more", series, "2026-12-11", at(5, 12), at(6, 12), "", false},
		{"a series turned into one night on another day", oneOff, "2026-12-17", at(5, 12), at(6, 12), "", false},
		{"a series turned into the night the email named", oneOff, "2026-12-10", at(5, 12), at(6, 12), "", true},
		{"a link from before nights were kept", series, "", at(5, 12), at(6, 12), "2026-12-10", true},
		{"a one-off night has only its attendee row", oneOff, "", at(5, 12), at(6, 12), "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			night, attendee, used := "", false, false
			repo := &mockSessionRepo{
				findByIDFn: func(context.Context, string) (*Session, error) { return tt.sess(), nil },
				findRSVPTokenFn: func(context.Context, string) (*RSVPToken, error) {
					return &RSVPToken{Token: "rt", SessionID: "s1", UserID: "p1", Action: RSVPAccepted, Night: tt.night,
						CreatedAt: tt.mailed, ExpiresAt: time.Now().Add(time.Hour)}, nil
				},
				markRSVPTokenUsedFn:    func(context.Context, string) error { used = true; return nil },
				updateAttendeeStatusFn: func(context.Context, string, string, string) error { attendee = true; return nil },
				upsertOccurrenceRSVPFn: func(_ context.Context, _, user, date, status string, note *string) error {
					if user != "p1" || status != RSVPAccepted || note != nil {
						t.Errorf("wrote %s %s %v, want p1's Going with their note untouched", user, status, note)
					}
					night = date
					return nil
				},
			}
			svc := newTestSessionService(repo).(*sessionService)
			svc.clock = func() time.Time { return tt.now }
			_, err := svc.ApplyRSVPToken(context.Background(), "rt")
			if (err == nil) != tt.wantAttendee {
				t.Fatalf("err = %v, want accepted = %v", err, tt.wantAttendee)
			}
			if night != tt.wantNight || attendee != tt.wantAttendee || used != tt.wantAttendee {
				t.Errorf("night = %q attendee = %v used = %v, want %q %v", night, attendee, used, tt.wantNight, tt.wantAttendee)
			}
		})
	}
}

// A reminder can ask about any night of a series. The answer belongs to that
// night alone: the series' own row stands for the next one.
func TestApplyRSVPToken_ALaterNightLeavesTheNextOneAlone(t *testing.T) {
	repo := &mockSessionRepo{
		findByIDFn: func(context.Context, string) (*Session, error) {
			s := weeklySeries("2026-12-03")
			return &s, nil
		},
		findRSVPTokenFn: func(context.Context, string) (*RSVPToken, error) {
			return &RSVPToken{Token: "rt", SessionID: "s1", UserID: "p1", Action: RSVPDeclined, Night: "2026-12-24", ExpiresAt: time.Now().Add(time.Hour)}, nil
		},
		markRSVPTokenUsedFn: func(context.Context, string) error { return nil },
		updateAttendeeStatusFn: func(context.Context, string, string, string) error {
			t.Error("an answer about a later night changed the series' own row")
			return nil
		},
	}
	night := ""
	repo.upsertOccurrenceRSVPFn = func(_ context.Context, _, _, date, _ string, _ *string) error { night = date; return nil }
	svc := newTestSessionService(repo).(*sessionService)
	svc.clock = func() time.Time { return time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC) }
	if _, err := svc.ApplyRSVPToken(context.Background(), "rt"); err != nil {
		t.Fatal(err)
	}
	if night != "2026-12-24" {
		t.Errorf("answered night %q, want 2026-12-24", night)
	}
}

// The invite names the night its links answer: the next one still to play,
// not the row's own first date.
func TestSendRSVPEmails_NamesTheNightItsLinksAnswer(t *testing.T) {
	for _, tt := range []struct {
		name    string
		skipped map[string]bool
		want    string
		words   string
	}{
		{"the next night of a running series", nil, "2026-12-10", "Dec 10"},
		{"passing over one moved off it", map[string]bool{"2026-12-10": true}, "2026-12-17", "Dec 17"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			nights := map[string]bool{}
			repo := &mockSessionRepo{
				findByIDFn: func(context.Context, string) (*Session, error) {
					s := weeklySeries("2026-12-03")
					s.Skipped = tt.skipped
					return &s, nil
				},
				createRSVPTokenFn: func(_ context.Context, tok *RSVPToken) error { nights[tok.Night] = true; return nil },
			}
			svc := newTestSessionService(repo).(*sessionService)
			svc.clock = func() time.Time { return time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC) }
			mailer := &listMailer{}
			h := &Handler{svc: svc, mailer: mailer, baseURL: "https://x.test"}
			row := weeklySeries("2026-12-03")
			h.sendRSVPEmails(context.Background(), &row, mailCampaign{ID: "c1", Name: "Therin"},
				[]campaigns.CampaignMember{{UserID: "p1", Email: "p1@x.test"}})
			if len(nights) != 1 || !nights[tt.want] {
				t.Errorf("links are for %v, want only %s", nights, tt.want)
			}
			if len(mailer.sent) != 1 || !strings.Contains(mailer.sent[0].plain, tt.words) {
				t.Errorf("the email must name %s: %+v", tt.words, mailer.sent)
			}
		})
	}
}

// The night is stored with the link and the answer lands on it.
func TestDB_MailedAnswerLandsOnItsNight(t *testing.T) {
	if testing.Short() {
		t.Skip("row-level test")
	}
	db := newScratchDB(t)
	campID, userID := seedCampaign(t, db)
	repo := NewSessionRepository(db)
	svc := NewSessionService(repo, nil, nil)
	ctx := context.Background()
	first, weekly := time.Now().UTC().AddDate(0, 0, 3).Format("2006-01-02"), RecurrenceWeekly
	second := time.Now().UTC().AddDate(0, 0, 10).Format("2006-01-02")
	sess, err := svc.CreateSession(ctx, campID, CreateSessionInput{Name: "Night", ScheduledDate: &first,
		IsRecurring: true, RecurrenceType: &weekly, RecurrenceInterval: 1, CreatedBy: userID})
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.AddAttendee(ctx, sess.ID, userID, RSVPInvited); err != nil {
		t.Fatal(err)
	}
	for _, night := range []string{second, ""} {
		toks, err := svc.CreateRSVPTokens(ctx, sess.ID, userID, night)
		if err != nil {
			t.Fatal(err)
		}
		got, err := repo.FindRSVPToken(ctx, toks.Accept)
		if err != nil || got.Night != night {
			t.Fatalf("stored night = %+v, %v; want %q", got, err, night)
		}
		if _, err := svc.ApplyRSVPToken(ctx, toks.Accept); err != nil {
			t.Fatal(err)
		}
		want := night
		if want == "" {
			want = first // a link from before nights were kept
		}
		var status string
		if err := db.QueryRow(`SELECT status FROM session_occurrence_rsvps WHERE session_id = ? AND user_id = ? AND occurrence_date = ?`,
			sess.ID, userID, want).Scan(&status); err != nil || status != RSVPAccepted {
			t.Errorf("answer on %s = %q, %v; want accepted", want, status, err)
		}
	}
}
