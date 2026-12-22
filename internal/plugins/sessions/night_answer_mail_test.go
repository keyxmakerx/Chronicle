package sessions

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// blockingMailer hands each email to the test, so mail sent from a goroutine
// is seen too.
type blockingMailer struct{ to chan string }

func (m *blockingMailer) IsConfigured(context.Context) bool { return true }
func (m *blockingMailer) SendHTMLMail(_ context.Context, to []string, _, _, _ string) error {
	m.to <- to[0]
	return nil
}

func answerMailHandler(repo *mockSessionRepo, today string) (*Handler, *blockingMailer) {
	mailer := &blockingMailer{to: make(chan string, 10)}
	return &Handler{svc: serviceOn(repo, today), mailer: mailer, baseURL: "https://x.test",
		memberLister: &stubMemberLister{members: []campaigns.CampaignMember{
			{UserID: "gm", Email: "gm@x.test", Role: campaigns.RoleOwner},
			{UserID: "u1", Email: "u1@x.test", Role: campaigns.RolePlayer},
			{UserID: "u2", Email: "u2@x.test", Role: campaigns.RolePlayer},
		}}}, mailer
}

func biweeklyNight() *Session {
	return &Session{ID: "s1", CampaignID: "c1", Name: "Night", Status: StatusPlanned, CreatedBy: "gm",
		ScheduledDate: strp("2027-01-02"), ScheduledTime: strp("16:00"), ScheduledTZ: strp("America/Chicago"),
		IsRecurring: true, RecurrenceType: strp(RecurrenceBiWeekly), RecurrenceInterval: 1}
}

func callNight(t *testing.T, h func(*echo.Context) error, method, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(method, "/", strings.NewReader(body)), rec)
	c.SetPathValues(echo.PathValues{{Name: "sid", Value: "s1"}, {Name: "token", Value: "rt"}})
	c.Set("campaign_context", &campaigns.CampaignContext{
		Campaign: &campaigns.Campaign{ID: "c1", Name: "Therin"}, MemberRole: campaigns.RoleScribe, IsMember: true})
	if err := h(c); err != nil {
		t.Fatalf("handler: %v", err)
	}
	return rec
}

func wantNoMail(t *testing.T, m *blockingMailer) {
	t.Helper()
	select {
	case to := <-m.to:
		t.Fatalf("an email went to %s", to)
	case <-time.After(100 * time.Millisecond):
	}
}

// An answer is between the player and the people running the game: whichever
// way it is given, nobody is emailed.
func TestAnsweringANightEmailsNobody(t *testing.T) {
	for _, status := range []string{RSVPAccepted, RSVPTentative, RSVPDeclined} {
		t.Run(status, func(t *testing.T) {
			wrote := 0
			repo := &mockSessionRepo{
				findByIDFn:             func(context.Context, string) (*Session, error) { return biweeklyNight(), nil },
				updateAttendeeStatusFn: func(context.Context, string, string, string) error { wrote++; return nil },
				findRSVPTokenFn: func(context.Context, string) (*RSVPToken, error) {
					return &RSVPToken{Token: "rt", SessionID: "s1", UserID: "u1", Action: status, ExpiresAt: time.Now().Add(time.Hour)}, nil
				},
			}
			h, mailer := answerMailHandler(repo, "2026-12-20")
			body, _ := json.Marshal(map[string]string{"status": status})
			if rec := callNight(t, h.RSVPSession, http.MethodPost, string(body)); rec.Code != http.StatusOK {
				t.Fatalf("answer on the site: %d %s", rec.Code, rec.Body)
			}
			if rec := callNight(t, h.ApplyRSVPToken, http.MethodPost, ""); !strings.Contains(rec.Body.String(), "Your answer is saved") {
				t.Fatalf("answer from the email: %s", rec.Body)
			}
			if wrote != 2 {
				t.Fatalf("recorded %d answers, want 2", wrote)
			}
			wantNoMail(t, mailer)
		})
	}
}

// Marking a repeating night complete makes the next one and invites everyone,
// so it must wait for the night's own day.
func TestMarkComplete_WaitsForTheNight(t *testing.T) {
	for _, tc := range []struct {
		name, today string
		wantCode    int
		wantMail    int
	}{
		{"two weeks early", "2026-12-20", http.StatusConflict, 0},
		{"on its day", "2027-01-02", http.StatusOK, 3},
		{"the week after", "2027-01-09", http.StatusOK, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var updated bool
			var next *Session
			repo, _ := tokenRecorder()
			repo.findByIDFn = func(context.Context, string) (*Session, error) { return biweeklyNight(), nil }
			repo.updateFn = func(context.Context, *Session) error { updated = true; return nil }
			repo.createFn = func(_ context.Context, _ string, s *Session) error { next = s; return nil }
			h, mailer := answerMailHandler(repo, tc.today)
			rec := callNight(t, h.UpdateSessionAPI, http.MethodPut, `{"status":"completed"}`)
			if rec.Code != tc.wantCode {
				t.Fatalf("code = %d %s, want %d", rec.Code, rec.Body, tc.wantCode)
			}
			for i := 0; i < tc.wantMail; i++ {
				select {
				case <-mailer.to:
				case <-time.After(5 * time.Second):
					t.Fatalf("only %d of %d invites were sent", i, tc.wantMail)
				}
			}
			wantNoMail(t, mailer)
			if tc.wantMail == 0 {
				if updated || next != nil {
					t.Fatal("a refused completion must change nothing")
				}
				return
			}
			if next == nil || derefStr(next.ScheduledDate) != "2027-01-16" || derefStr(next.ScheduledTZ) != "America/Chicago" {
				t.Fatalf("next night = %+v, want Jan 16 in the same zone", next)
			}
		})
	}
}

func TestNotYetPlayed(t *testing.T) {
	// 11:00 UTC on the 1st is already the 2nd in UTC+14.
	at := time.Date(2027, 1, 1, 11, 0, 0, 0, time.UTC)
	for date, want := range map[string]bool{"2027-01-01": false, "2027-01-02": false, "2027-01-03": true} {
		if got := notYetPlayed(&Session{ScheduledDate: strp(date)}, at); got != want {
			t.Errorf("%s: %v, want %v", date, got, want)
		}
	}
	chicago := &Session{ScheduledDate: strp("2027-01-02"), ScheduledTZ: strp("America/Chicago")}
	if !notYetPlayed(chicago, at) || notYetPlayed(chicago, at.Add(24*time.Hour)) {
		t.Error("a night with a zone is judged on that zone's day")
	}
	if notYetPlayed(&Session{}, at) {
		t.Error("a night with no date is never held back")
	}
}

// Moving a night to today and completing it in one save is judged on the new date.
func TestMarkComplete_JudgesTheSavedDate(t *testing.T) {
	repo := &mockSessionRepo{findByIDFn: func(context.Context, string) (*Session, error) {
		n := biweeklyNight()
		n.IsRecurring = false
		return n, nil
	}}
	svc := serviceOn(repo, "2026-12-20")
	if _, _, err := svc.MoveSession(context.Background(), "s1", UpdateSessionInput{
		Status: patch.Of(StatusCompleted), ScheduledDate: patch.Of("2026-12-20")}); err != nil {
		t.Errorf("a night moved to today can be completed: %v", err)
	}
	if _, _, err := svc.MoveSession(context.Background(), "s1", UpdateSessionInput{
		Status: patch.Of(StatusCompleted)}); apperror.SafeCode(err) != http.StatusConflict {
		t.Errorf("a coming night can't be completed, got %v", err)
	}
}

func TestAICreate_RefusesAPlayedNightStillAhead(t *testing.T) {
	made := false
	repo := &mockSessionRepo{createFn: func(context.Context, string, *Session) error { made = true; return nil }}
	ahead := time.Now().UTC().AddDate(0, 0, 14).Format("2006-01-02")
	_, err := serviceNights{svc: NewSessionService(repo, nil, nil)}.Create(context.Background(), "c1", aiplug.Actor{UserID: "gm"},
		aiNightInput{Name: strp("Night"), Date: &ahead, Status: strp(StatusCompleted)})
	if apperror.SafeCode(err) != http.StatusConflict || made {
		t.Errorf("err = %v, made = %v; want a refusal and no night", err, made)
	}
}

// A backup can hold a night marked played ahead of its day; restoring puts it
// back as it was.
func TestUpdateSession_RestoreKeepsAPlayedNightAhead(t *testing.T) {
	var written *Session
	repo := &mockSessionRepo{
		findByIDFn: func(context.Context, string) (*Session, error) {
			n := biweeklyNight()
			n.IsRecurring = false
			return n, nil
		},
		updateFn: func(_ context.Context, s *Session) error { written = s; return nil },
	}
	if _, err := serviceOn(repo, "2026-12-20").UpdateSession(context.Background(), "s1", UpdateSessionInput{
		Status: patch.Of(StatusCompleted), Summary: patch.Of("Session 0")}); err != nil {
		t.Fatal(err)
	}
	if written == nil || written.Status != StatusCompleted || derefStr(written.Summary) != "Session 0" {
		t.Errorf("written = %+v, want it played with its summary", written)
	}
}
