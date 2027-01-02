package app

// coming_up_series_test.go pins how a repeating night is asked about: one row
// for its next date on home, and the same date on the banner and in the bell.

import (
	"context"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
)

// seriesNight is one date of a weekly series, with the viewer's answer and
// whether it went stale.
func seriesNight(date, mine string, recheck bool) sessions.GameNight {
	n := night("S", date, "", mine, sessions.NightYes)
	n.Recurring, n.RecurrenceType = true, sessions.RecurrenceWeekly
	n.Roster[0].Recheck = recheck
	return n
}

func TestComingUpNightRows_Series(t *testing.T) {
	now := time.Date(2026, time.October, 10, 12, 0, 0, 0, time.UTC)
	const none, yes, no = sessions.NightNoAnswer, sessions.NightYes, sessions.NightNo
	dates := func(r comingUpRow) []string {
		var out []string
		for _, d := range r.LaterDates {
			out = append(out, d.Date)
		}
		return out
	}
	type row struct {
		date  string
		later []string
	}
	tests := []struct {
		name          string
		nights        []sessions.GameNight
		waiting, next []row
	}{
		{
			name:    "an unanswered series asks once, for its next date",
			nights:  []sessions.GameNight{seriesNight("2026-10-12", none, false), seriesNight("2026-10-19", none, false), seriesNight("2026-10-26", none, false)},
			waiting: []row{{"2026-10-12", []string{"2026-10-19", "2026-10-26"}}},
		},
		{
			name:   "a later unanswered date alone never waits",
			nights: []sessions.GameNight{seriesNight("2026-10-12", yes, false), seriesNight("2026-10-19", none, false)},
			next:   []row{{"2026-10-12", []string{"2026-10-19"}}},
		},
		{
			name:   "a declined answer is an answer",
			nights: []sessions.GameNight{seriesNight("2026-10-12", no, false), seriesNight("2026-10-19", none, false)},
			next:   []row{{"2026-10-12", []string{"2026-10-19"}}},
		},
		{
			name:    "the next date waits again when it moved",
			nights:  []sessions.GameNight{seriesNight("2026-10-12", yes, true), seriesNight("2026-10-19", yes, true)},
			waiting: []row{{"2026-10-12", []string{"2026-10-19"}}},
		},
		{
			name: "the earliest stale later date waits, and no date is listed twice",
			nights: []sessions.GameNight{
				seriesNight("2026-10-12", yes, false), seriesNight("2026-10-19", none, false),
				seriesNight("2026-10-26", yes, true), seriesNight("2026-11-02", yes, true),
			},
			waiting: []row{{"2026-10-26", []string{"2026-11-02"}}},
			next:    []row{{"2026-10-12", []string{"2026-10-19"}}},
		},
		{
			name:    "a date whose night has ended is passed over",
			nights:  []sessions.GameNight{seriesNight("2026-10-08", none, false), seriesNight("2026-10-15", none, false)},
			waiting: []row{{"2026-10-15", nil}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shown, waiting := comingUpNightRows(tt.nights, "/campaigns/c1", "me", now)
			for _, c := range []struct {
				label string
				got   []comingUpRow
				want  []row
			}{{"waiting", waiting, tt.waiting}, {"next", shown, tt.next}} {
				var got []row
				for _, r := range c.got {
					got = append(got, row{r.Date, dates(r)})
				}
				if !reflect.DeepEqual(got, c.want) {
					t.Errorf("%s = %+v, want %+v", c.label, got, c.want)
				}
			}
		})
	}
}

func TestNightAskLine(t *testing.T) {
	with := func(kind string, every int, mine string, recheck bool, going ...string) sessions.GameNight {
		n := sessions.GameNight{Recurring: kind != "", RecurrenceType: kind, RecurrenceInterval: every,
			Mine: &sessions.NightAnswer{UserID: "me", Answer: mine, Recheck: recheck}}
		for _, name := range going {
			n.Roster = append(n.Roster, sessions.NightAnswer{UserID: name, Name: name, Answer: sessions.NightYes})
		}
		return n
	}
	tests := []struct {
		name  string
		night sessions.GameNight
		want  string
	}{
		{"weekly, two coming", with("weekly", 0, "", false, "Priya", "Tomas"), "Every week. Priya and Tomas are coming."},
		{"fortnightly, one coming", with("biweekly", 0, "", false, "Priya"), "Every two weeks. Priya is coming."},
		{"custom, three coming", with("custom", 3, "", false, "A", "B", "C"), "Every 3 weeks. A, B and C are coming."},
		{"monthly, many coming", with("monthly", 0, "", false, "A", "B", "C", "D"), "Every month. 4 people are coming."},
		{"single night, nobody", with("", 0, "", false), "Nobody has said yes yet."},
		{"moved", with("weekly", 0, "yes", true), "Every week. It moved since you answered. Nobody else has said yes."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := nightAskLine(tt.night, "me"); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// askRepo holds one weekly series for the real sessions service; anything
// else it is asked for is a bug in the test.
type askRepo struct {
	sessions.SessionRepository
	series  sessions.Session
	answers map[string][]sessions.OccurrenceRSVP
}

func (r askRepo) FindByID(context.Context, string) (*sessions.Session, error) {
	s := r.series
	return &s, nil
}
func (r askRepo) ListByDateRange(context.Context, string, string, string) ([]sessions.Session, error) {
	return []sessions.Session{r.series}, nil
}
func (r askRepo) ListOccurrenceRSVPs(_ context.Context, _, date string) ([]sessions.OccurrenceRSVP, error) {
	return r.answers[date], nil
}

// TestSeriesAskAgrees holds home, the banner and the bell to one date. The
// service reads the real clock, so the dates are counted from today.
func TestSeriesAskAgrees(t *testing.T) {
	now := time.Now().UTC()
	day := func(n int) string { return now.AddDate(0, 0, n).Format(time.DateOnly) }
	first, second := day(3), day(10)
	answer := func(status string, recheck bool) []sessions.OccurrenceRSVP {
		return []sessions.OccurrenceRSVP{{UserID: "me", Status: status, NeedsRecheck: recheck}}
	}
	tests := []struct {
		name    string
		start   int
		skipped []string
		answers map[string][]sessions.OccurrenceRSVP
		want    string // the date asked about, "" for none
	}{
		{name: "nothing answered", start: 3, want: first},
		{name: "only a later date answered", start: 3, answers: map[string][]sessions.OccurrenceRSVP{second: answer(sessions.RSVPAccepted, false)}, want: first},
		{name: "next answered", start: 3, answers: map[string][]sessions.OccurrenceRSVP{first: answer(sessions.RSVPAccepted, false)}},
		{name: "next declined", start: 3, answers: map[string][]sessions.OccurrenceRSVP{first: answer(sessions.RSVPDeclined, false)}},
		{name: "first date passed", start: -11, want: first},
		{name: "next date skipped or moved", start: 3, skipped: []string{first}, want: second},
		{name: "moved since answering", start: 3, answers: map[string][]sessions.OccurrenceRSVP{first: answer(sessions.RSVPAccepted, true)}, want: first},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kind, start := sessions.RecurrenceWeekly, day(tt.start)
			repo := askRepo{answers: tt.answers, series: sessions.Session{ID: "S", CampaignID: "c1", Name: "Weekly game",
				Status: sessions.StatusPlanned, IsRecurring: true, RecurrenceType: &kind, ScheduledDate: &start, Skipped: map[string]bool{}}}
			for _, d := range tt.skipped {
				repo.series.Skipped[d] = true
			}
			svc := sessions.NewSessionService(repo, nil, nil)

			nights, err := svc.ListGameNights(context.Background(), "c1", day(-1), day(30), day(-1), []sessions.NightMember{{UserID: "me", Name: "Me"}})
			if err != nil {
				t.Fatal(err)
			}
			_, waiting := comingUpNightRows(nights, "/campaigns/c1", "me", now)
			home := ""
			if len(waiting) > 0 {
				home = waiting[0].Date
			}

			link, payload := "/campaigns/c1/sessions/S", `{"message":"m","detail":"old"}`
			ask := sessions.Notification{ID: "n1", UserID: "me", Type: sessions.NotifSessionScheduled, Link: &link, Payload: &payload}
			older := ask
			older.ID = "n0"
			open := svc.OpenAsks(context.Background(), []sessions.Notification{ask, older}, nil)
			bar := sessions.BuildCallout(open, true, now)

			if home != tt.want {
				t.Errorf("home asks about %q, want %q", home, tt.want)
			}
			if tt.want == "" {
				if len(open) != 0 || bar.Count != 0 {
					t.Errorf("bell keeps %d asks, bar counts %d, want none", len(open), bar.Count)
				}
				return
			}
			want := "/campaigns/c1/game-nights?" + url.Values{"session": {"S"}, "date": {tt.want}}.Encode()
			if bar.Count != 1 || bar.Link != want {
				t.Errorf("bar = %d %q, want 1 %q", bar.Count, bar.Link, want)
			}
			d, _ := time.Parse(time.DateOnly, tt.want)
			if len(open) != 2 || *open[0].Link != want || strings.Contains(*open[0].Payload, `"old"`) ||
				!strings.Contains(*open[0].Payload, fmt.Sprint(d.Day())) {
				t.Errorf("bell row not worded for %s: %+v", tt.want, open)
			}
			if link != "/campaigns/c1/sessions/S" {
				t.Errorf("the stored link changed: %s", link)
			}
		})
	}
}

// A later date whose night moved draws no answer as pressed, so pressing the
// old one again confirms it.
func TestComingUpMovedDateShowsNoAnswer(t *testing.T) {
	moved := comingUpDate{Date: "2026-10-19", Answer: sessions.NightYes, Moved: true}
	view := comingUpView{Nights: []comingUpRow{{SessionID: "S", Date: "2026-10-12", Title: "Friday", Recurring: true,
		LaterDates: []comingUpDate{moved}}}, Answered: 1}
	var out strings.Builder
	if err := comingUpFragment("c1", view).Render(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), `aria-pressed="true"`) || !strings.Contains(out.String(), "Moved since you answered.") {
		t.Errorf("moved date drawn as answered:\n%s", out.String())
	}
}
