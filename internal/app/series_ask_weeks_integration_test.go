package app

// A weekly night's "are you coming?" over three weeks: the bell's count, the
// bar and home must ask at the same moments, across a date passing and the
// series being marked complete.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/database/dbtest"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
)

func TestIntegration_SeriesAskOverThreeWeeks(t *testing.T) {
	db := dbtest.Open(t, dbtest.Options{Prefix: "chronicle_asks_", Plugins: []dbtest.PluginMigrations{
		dbtest.PluginDir(t, calendar.PluginSlug), dbtest.PluginDir(t, sessions.SessionsAddonSlug),
	}})
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	owner, pia, camp := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for id, name := range map[string]string{owner: "Ana", pia: "Pia"} {
		exec(`INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, 'x')`, id, id+"@example.test", name)
	}
	exec(`INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, 'Table', ?, ?)`, camp, camp, owner)

	svc := sessions.NewSessionService(sessions.NewSessionRepository(db), nil, nil)
	h := sessions.NewHandler(svc)
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format(time.DateOnly) }
	first, every := day(3), sessions.RecurrenceWeekly
	s, err := svc.CreateSession(ctx, camp, sessions.CreateSessionInput{Name: "Friday", ScheduledDate: &first,
		IsRecurring: true, RecurrenceType: &every, CreatedBy: owner})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.NotifySessionScheduled(ctx, s, owner, "Ana", []string{pia}); err != nil {
		t.Fatal(err)
	}
	row := s.ID

	// asks reads all three places; want is the date asked about, "" for none.
	badge := regexp.MustCompile(`data-count="(\d+)"`)
	asks := func(step, want string) {
		t.Helper()
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/notifications/badge", nil), rec)
		c.Set("auth_user_id", pia)
		if err := h.NotificationBadgeAPI(c); err != nil {
			t.Fatal(err)
		}
		count := "0"
		if m := badge.FindStringSubmatch(rec.Body.String()); m != nil {
			count = m[1]
		}
		notes, err := svc.ListMyNotifications(ctx, pia, 30)
		if err != nil {
			t.Fatal(err)
		}
		bar := sessions.BuildCallout(svc.OpenAsks(ctx, notes, nil), true, time.Now())
		nights, err := svc.ListGameNights(ctx, camp, day(-1), day(40), day(-1), []sessions.NightMember{{UserID: pia, Name: "Pia"}})
		if err != nil {
			t.Fatal(err)
		}
		_, waiting := comingUpNightRows(nights, "/campaigns/"+camp, pia, time.Now().UTC())
		home := ""
		if len(waiting) > 0 {
			home = waiting[0].Date
		}
		n, wantCount := 0, "0"
		if want != "" {
			n, wantCount = 1, "1"
		}
		if home != want || bar.Count != n || count != wantCount {
			t.Errorf("%s: home asks %q, bar %d, bell %s; want %q, %d, %s", step, home, bar.Count, count, want, n, wantCount)
		}
	}
	answer := func(date string) {
		t.Helper()
		sess, err := svc.GetSession(ctx, row)
		if err != nil {
			t.Fatal(err)
		}
		if err := svc.RespondRSVP(ctx, sess, pia, sessions.RSVPAccepted, &date, patch.Field[string]{}); err != nil {
			t.Fatal(err)
		}
	}
	// aWeekPasses moves the series and its answers back instead of the clock.
	aWeekPasses := func() {
		exec(`UPDATE sessions SET scheduled_date = scheduled_date - INTERVAL 7 DAY WHERE campaign_id = ?`, camp)
		exec(`UPDATE session_occurrence_rsvps SET occurrence_date = occurrence_date - INTERVAL 7 DAY ORDER BY occurrence_date`)
	}

	asks("week one, unanswered", day(3))
	answer(day(3))
	asks("week one, answered", "")

	aWeekPasses()
	asks("week two, the first date over", day(3))
	answer(day(3))
	asks("week two, answered", "")

	if _, err := svc.UpdateSession(ctx, row, sessions.UpdateSessionInput{Status: patch.Of(sessions.StatusCompleted)}); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT id FROM sessions WHERE campaign_id = ? AND id <> ?`, camp, s.ID).Scan(&row); err != nil {
		t.Fatal(err)
	}
	asks("marked complete, next already answered", "")

	aWeekPasses()
	asks("week three, on the new row", day(3))
	var unread int
	if err := db.QueryRow(`SELECT COUNT(*) FROM notifications WHERE user_id = ? AND read_at IS NULL`, pia).Scan(&unread); err != nil || unread != 1 {
		t.Errorf("unread rows = %d, %v; want the one ask", unread, err)
	}

	// Sixty newer rows push the ask out of both lists' reach; the bar and the
	// bell still show what the badge counts.
	for range 60 {
		exec(`INSERT INTO notifications (id, user_id, campaign_id, type, created_at) VALUES (?, ?, ?, ?, UTC_TIMESTAMP() + INTERVAL 1 HOUR)`,
			uuid.NewString(), pia, camp, sessions.NotifProposalConfirmed)
	}
	reads := func(fn func(*echo.Context) error) string {
		t.Helper()
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
		c.Set("auth_user_id", pia)
		if err := fn(c); err != nil {
			t.Fatal(err)
		}
		return rec.Body.String()
	}
	if bar, bell := reads(h.CalloutAPI), reads(h.ListNotificationsAPI); !strings.Contains(bar, "Answer now") || strings.Count(bell, `"type":"session_scheduled"`) != 1 {
		t.Errorf("a buried ask: bar %q, bell %s", bar, bell)
	}

	// Turning Repeats off leaves the ask unread; an answer already given still counts.
	exec(`UPDATE sessions SET is_recurring = 0, recurrence_type = NULL, scheduled_date = ? WHERE id = ?`, day(3), row)
	if bar := reads(h.CalloutAPI); !strings.Contains(bar, "Answer now") {
		t.Errorf("one night, unanswered: bar %q", bar)
	}
	exec(`INSERT INTO session_attendees (session_id, user_id, status) VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE status = VALUES(status), needs_recheck = 0`,
		row, pia, sessions.RSVPAccepted)
	if bar := reads(h.CalloutAPI); strings.Contains(bar, "Answer now") {
		t.Errorf("one night, answered: bar %q", bar)
	}

	exec(`DELETE FROM session_attendees WHERE user_id = ?`, pia)
	if err := sessions.NewSessionRepository(db).ReadCampaignAsks(ctx, camp, pia); err != nil {
		t.Fatal(err)
	}
	if bar := reads(h.CalloutAPI); strings.Contains(bar, "Answer now") {
		t.Errorf("asked after leaving: bar %q", bar)
	}
}
