package sessions

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
)

// A series marked played hands its later nights to a new row, so its own row
// is one night. Walking it again would list every later night twice.
func TestSeriesMarkedPlayedIsOneNight(t *testing.T) {
	done := weeklySeries("2026-12-03")
	done.Status = StatusCompleted
	if got := occurrenceDates(done, "2026-12-01", "2026-12-31"); !reflect.DeepEqual(got, []string{"2026-12-03"}) {
		t.Errorf("nights = %v, want the played one alone", got)
	}
	if got := occurrenceDates(done, "2026-12-04", "2026-12-31"); len(got) != 0 {
		t.Errorf("later nights = %v, want none", got)
	}
}

// Deleting or moving a played row must not tell anyone a later night is off:
// that night is on the row that took the series over.
func TestPlayedRowHasNoNextNight(t *testing.T) {
	done := weeklySeries("2026-12-03")
	if got := nextUpcomingOccurrenceDate(&done, "2026-12-04"); got != "2026-12-10" {
		t.Fatalf("planned series: next = %q", got)
	}
	done.Status = StatusCompleted
	if date, ok := upcomingNight(&done, "2026-12-04"); ok || date != "" {
		t.Errorf("played series: next = %q, want none", date)
	}
	if date, ok := upcomingNight(&done, "2026-12-03"); !ok || date != "2026-12-03" {
		t.Errorf("played tonight: next = %q, %v; want tonight", date, ok)
	}
}

func TestLastSeenListsAHandedOnNightOnce(t *testing.T) {
	old := weeklySeries("2026-12-03")
	old.Status = StatusCompleted
	next := weeklySeries("2026-12-10")
	next.ID = "s2"
	repo := &mockSessionRepo{listByCampaignFn: func(context.Context, string) ([]Session, error) { return []Session{old, next}, nil }}
	out, err := NewSightingService(&fakeSightingRepo{}, repo, nil, nil).NightsFor(context.Background(), "c1", "2026-12-20")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, n := range out.Nights {
		got = append(got, n.Date+" "+n.SessionID)
	}
	if want := []string{"2026-12-17 s2", "2026-12-10 s2", "2026-12-03 s1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("nights = %v, want %v", got, want)
	}
}

func TestMarkCompleteCarriesAnswers(t *testing.T) {
	var got string
	repo := &mockSessionRepo{
		createFn: func(context.Context, string, *Session) error { return nil },
		carryOccurrenceRSVPsFn: func(_ context.Context, from, to, date string) error {
			got = from + " " + date
			return nil
		},
	}
	done := weeklySeries("2026-12-10")
	done.Status = StatusCompleted
	if next, _ := newTestSessionService(repo).(*sessionService).generateNextOccurrence(context.Background(), &done); next == nil {
		t.Fatal("want the next night")
	}
	if got != "s1 2026-12-17" {
		t.Errorf("answers carried from %q, want s1 from 2026-12-17 on", got)
	}
}

func TestHandOnSeriesTakesTheCheckInAnswers(t *testing.T) {
	sightings := &fakeSightingRepo{}
	svc := NewNightEntryService(&fakeSessionLister{}, &fakeEntryRepo{}, &fakeJournal{}, &fakePageNamer{}, sightings)
	if err := svc.HandOnSeries(context.Background(), "old", "new", "2026-10-10"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sightings.handed, []string{"old>new|2026-10-10"}) {
		t.Errorf("handed on = %v", sightings.handed)
	}
}

func TestNextNightOfAnEndedSeries(t *testing.T) {
	s := weeklySeries("2026-12-03")
	s.RecurrenceEndDate = strp("2026-12-17")
	for today, want := range map[string]string{"2026-12-01": "2026-12-03", "2026-12-11": "2026-12-17", "2026-12-18": ""} {
		if got := nextUpcomingOccurrenceDate(&s, today); got != want {
			t.Errorf("on %s: %q, want %q", today, got, want)
		}
	}
}

// Which night of a series an answer lands on, whichever control gave it.
func TestSeriesAnswerLandsOnItsNight(t *testing.T) {
	ended := weeklySeries("2026-12-03")
	ended.RecurrenceEndDate = strp("2026-12-17")
	tests := []struct {
		name, now string
		sess      Session
		date      *string
		note      patch.Field[string]
		want      string
		code      int
	}{
		// 01:00 UTC on the 18th is still the evening of the 17th in Chicago.
		{"plain answer during the game", "2026-12-18 01:00", weeklySeries("2026-12-03"), nil, patch.Absent[string](), "2026-12-17", 0},
		{"answer with a note during the game", "2026-12-18 01:00", weeklySeries("2026-12-03"), nil, patch.Of("late"), "2026-12-17", 0},
		{"the night named", "2026-12-05 12:00", weeklySeries("2026-12-03"), strp("2026-12-24"), patch.Absent[string](), "2026-12-24", 0},
		{"a date with no night", "2026-12-05 12:00", weeklySeries("2026-12-03"), strp("2026-12-25"), patch.Absent[string](), "", http.StatusBadRequest},
		{"a note once the series has ended", "2026-12-28 12:00", ended, nil, patch.Of("hi"), "", http.StatusBadRequest},
		{"a night past the end", "2026-12-05 12:00", ended, strp("2026-12-24"), patch.Absent[string](), "", http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			repo := &mockSessionRepo{
				findByIDFn:             func(context.Context, string) (*Session, error) { s := tt.sess; return &s, nil },
				updateAttendeeStatusFn: func(context.Context, string, string, string) error { return nil },
				upsertOccurrenceRSVPFn: func(_ context.Context, _, _, date, _ string, _ *string) error { got = date; return nil },
			}
			at, err := time.Parse("2006-01-02 15:04", tt.now)
			if err != nil {
				t.Fatal(err)
			}
			svc := NewSessionService(repo, nil, nil).(*sessionService)
			svc.clock = func() time.Time { return at }
			err = svc.RespondRSVP(context.Background(), &tt.sess, "p1", RSVPAccepted, tt.date, tt.note)
			if tt.code != 0 {
				if apperror.SafeCode(err) != tt.code {
					t.Fatalf("err = %v, want %d", err, tt.code)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("answer on %q, want %q", got, tt.want)
			}
		})
	}
}

// 140 characters fit the note column whatever the alphabet.
func TestNoteLimitCountsCharacters(t *testing.T) {
	s := &Session{ID: "s1", Status: StatusPlanned}
	repo := &mockSessionRepo{
		findByIDFn:             func(context.Context, string) (*Session, error) { return s, nil },
		updateAttendeeStatusFn: func(context.Context, string, string, string) error { return nil },
		setAttendeeNoteFn:      func(context.Context, string, string, *string) error { return nil },
	}
	svc := newTestSessionService(repo)
	for n, ok := range map[int]bool{140: true, 141: false} {
		err := svc.UpdateRSVPDetailed(context.Background(), "s1", "p1", RSVPAccepted, nil, patch.Of(strings.Repeat("ж", n)))
		if (err == nil) != ok {
			t.Errorf("%d characters: err = %v", n, err)
		}
	}
}

// The phone calendar gets every night of a series, not the row's first date.
func TestFeedListsEveryNightOfASeries(t *testing.T) {
	series := weeklySeries("2026-12-03", "2026-12-24")
	series.RecurrenceEndDate = strp("2026-12-31")
	oneOff := Session{ID: "one", Name: "One\r\nshot", Status: StatusPlanned, ScheduledDate: strp("2026-12-20")}
	repo := &mockSessionRepo{listByDateRangeFn: func(context.Context, string, string, string) ([]Session, error) {
		return []Session{series, oneOff}, nil
	}}
	svc := serviceOn(repo, "2026-12-12")
	list, err := svc.ListFeedSessions(context.Background(), "c1")
	if err != nil {
		t.Fatal(err)
	}
	ics := svc.BuildFeedICS(list)
	for _, want := range []string{
		"UID:session-s1-2026-12-17@chronicle\r\n", "DTSTART:20261218T010000Z\r\n",
		"UID:session-s1-2026-12-31@chronicle\r\n",
		"UID:session-one@chronicle\r\n", `SUMMARY:One\nshot` + "\r\n",
	} {
		if !strings.Contains(ics, want) {
			t.Errorf("feed lacks %q:\n%s", want, ics)
		}
	}
	if n := strings.Count(ics, "BEGIN:VEVENT"); n != 3 {
		t.Errorf("%d entries, want 3: past, skipped and ended nights stay out", n)
	}
}

// Changing only the time zone moves the night, so its answers need another look.
func TestMoveSessionZoneChangeAsksAgain(t *testing.T) {
	flagged := false
	stored := Session{ID: "s1", CampaignID: "c1", Name: "Night", Status: StatusPlanned,
		ScheduledDate: strp("2026-12-20"), ScheduledTime: strp("19:00"), ScheduledTZ: strp("America/Chicago")}
	repo := &mockSessionRepo{
		findByIDFn:               func(context.Context, string) (*Session, error) { s := stored; return &s, nil },
		updateFn:                 func(_ context.Context, s *Session) error { stored = *s; return nil },
		listRespondedUserIDsFn:   func(context.Context, string) ([]string, error) { return []string{"p1"}, nil },
		markSeriesNeedsRecheckFn: func(context.Context, string) error { flagged = true; return nil },
	}
	svc := newTestSessionService(repo).(*sessionService)
	svc.clock = func() time.Time { return time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC) }
	_, told, err := svc.MoveSession(context.Background(), "s1", UpdateSessionInput{ScheduledTZ: patch.Of("Europe/Berlin")})
	if err != nil || !flagged || len(told) != 1 {
		t.Errorf("flagged = %v, told = %v, err = %v", flagged, told, err)
	}

	// Correcting a night long over asks nobody.
	flagged = false
	svc.clock = func() time.Time { return time.Date(2027, 1, 5, 12, 0, 0, 0, time.UTC) }
	_, told, err = svc.MoveSession(context.Background(), "s1", UpdateSessionInput{ScheduledTime: patch.Of("20:00")})
	if err != nil || flagged || len(told) != 0 {
		t.Errorf("past night: flagged = %v, told = %v, err = %v", flagged, told, err)
	}
}

// nightsPlayed is a NightPlayedListener that counts what it hears.
type nightsPlayed struct {
	n   int
	err error
}

func (l *nightsPlayed) NightPlayed(context.Context, string) error { l.n++; return l.err }

func TestMarkingANightPlayedIsHeardOnce(t *testing.T) {
	stored := Session{ID: "s1", CampaignID: "c1", Name: "Night", Status: StatusPlanned, ScheduledDate: strp("2026-12-10")}
	repo := &mockSessionRepo{
		findByIDFn: func(context.Context, string) (*Session, error) { s := stored; return &s, nil },
		updateFn:   func(_ context.Context, s *Session) error { stored = *s; return nil },
	}
	svc := newTestSessionService(repo).(*sessionService)
	svc.clock = func() time.Time { return time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC) }
	heard := &nightsPlayed{err: errors.New("listener down")}
	svc.SetNightPlayedListener(heard)
	move := func(in UpdateSessionInput) {
		t.Helper()
		if _, _, err := svc.MoveSession(context.Background(), "s1", in); err != nil {
			t.Fatal(err)
		}
	}
	move(UpdateSessionInput{Name: patch.Of("Renamed")})
	if heard.n != 0 {
		t.Error("a rename was heard as a played night")
	}
	move(UpdateSessionInput{Status: patch.Of(StatusCompleted)})
	move(UpdateSessionInput{Status: patch.Of(StatusCompleted)})
	if heard.n != 1 || stored.Status != StatusCompleted {
		t.Errorf("heard %d times, status %s", heard.n, stored.Status)
	}
}

// The morning after a game, "Going" means the next one, though last night's
// date is still under way somewhere.
func TestAnswerTheMorningAfterIsForTheNextNight(t *testing.T) {
	at := func(day, h int) time.Time { return time.Date(2026, 12, day, h, 0, 0, 0, time.UTC) }
	for _, tt := range []struct {
		name, hhmm, tz string
		now            time.Time
		want           string
	}{
		{"before the game", "19:00", "Europe/Berlin", at(3, 9), "2026-12-03"},
		{"during it", "19:00", "Europe/Berlin", at(3, 21), "2026-12-03"},
		{"the morning after", "19:00", "Europe/Berlin", at(4, 9), "2026-12-10"},
		{"the same moment, an evening game in Chicago", "19:00", "America/Chicago", at(4, 9), "2026-12-03"},
		{"no start time, late that evening", "", "UTC", at(4, 1), "2026-12-03"},
		{"no start time, the morning after", "", "UTC", at(4, 9), "2026-12-10"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := weeklySeries("2026-12-03")
			s.ScheduledTime, s.ScheduledTZ = &tt.hhmm, &tt.tz
			svc := newTestSessionService(&mockSessionRepo{}).(*sessionService)
			svc.clock = func() time.Time { return tt.now }
			if got := svc.nextNightToAnswer(&s); got != tt.want {
				t.Errorf("night = %s, want %s", got, tt.want)
			}
		})
	}
}

// A night with no start time is played in the evening like any other, so it
// is still tonight then, and takes in a note written then.
func TestUntimedNightLastsTheEvening(t *testing.T) {
	r := newLinesRig()
	r.sess.ScheduledTime = nil
	svc := NewNightEntryService(&fakeSessionLister{list: []Session{*r.sess}}, r.entries, r.journal, &fakePageNamer{}, &fakeSightingRepo{})
	at := func(day, h int) time.Time { return time.Date(2026, 10, day, h, 0, 0, 0, time.UTC) }
	for _, tt := range []struct {
		at   time.Time
		want bool
	}{{at(9, 23), false}, {at(10, 9), true}, {at(10, 21), true}, {at(11, 2), true}, {at(11, 9), false}} {
		got, err := svc.Tonight(context.Background(), "c1", playerViewer, tt.at)
		if err != nil || (got != nil) != tt.want {
			t.Errorf("at %s: tonight = %+v, %v; want %v", tt.at, got, err, tt.want)
		}
	}
	r.offers.notes = []NightNote{{ID: "a", Title: "a", AuthorID: "p1", CreatedAt: at(10, 21), UpdatedAt: at(10, 21)}}
	got, err := r.svc.ForNight(context.Background(), r.sess, nightOn, playerViewer, at(10, 22))
	if err != nil || len(got.Offers) != 1 {
		t.Errorf("offers = %+v, %v", got, err)
	}
}

// A time the AI writes is the reviewer's own clock, as on the page.
func TestAINightKeepsTheReviewersZone(t *testing.T) {
	account := func(_ context.Context, id string) string { return map[string]string{"dm": "America/Chicago"}[id] }
	for user, want := range map[string]string{"dm": "America/Chicago", "nobody": ""} {
		var made *Session
		repo := &mockSessionRepo{createFn: func(_ context.Context, _ string, s *Session) error { made = s; return nil }}
		k := serviceNights{svc: NewSessionService(repo, nil, nil), accountZone: account}
		if _, err := k.Create(context.Background(), "c1", aiplug.Actor{UserID: user, Role: 3}, aiNightInput{Name: strp("N"), Date: strp("2026-12-20"), Time: strp("19:00")}); err != nil {
			t.Fatal(err)
		}
		if got := derefStr(made.ScheduledTZ); got != want {
			t.Errorf("%s: zone %q, want %q", user, got, want)
		}
	}
}

// A reader ahead of the table is on tomorrow's date while tonight is still to
// be played; the night must stay on their home page.
func TestHomeNightsJudgedByTheTablesDay(t *testing.T) {
	now := time.Date(2026, 12, 21, 23, 0, 0, 0, time.UTC) // 08:00 on the 22nd in Tokyo
	night := Session{ID: "s1", Name: "Night", Status: StatusPlanned,
		ScheduledDate: strp("2026-12-21"), ScheduledTime: strp("20:00"), ScheduledTZ: strp("America/Chicago")}
	repo := &mockSessionRepo{listByDateRangeFn: func(context.Context, string, string, string) ([]Session, error) { return []Session{night}, nil }}
	nights, err := NewSessionService(repo, nil, nil).ListGameNights(context.Background(), "c1", "2026-12-21", "2027-01-25", nightsToday(now), nil)
	if err != nil {
		t.Fatal(err)
	}
	tokyo, _ := time.LoadLocation("Asia/Tokyo")
	got := couldPlayNightsFrom(nights, "/campaigns/c1", "p1", tokyo, false, now, "2026-12-22", "2027-01-25")
	if len(got) != 1 || got[0].Date != "2026-12-22" {
		t.Errorf("nights = %+v, want tonight's game on the 22nd", got)
	}
}

// The shading reads whole weeks, so a day past the window must not add a row.
func TestCouldPlayStopsAtTheWindow(t *testing.T) {
	free := func(date string) OverlayDay {
		d := OverlayDay{Date: date, Hours: make([]OverlayHour, 24)}
		for h := range d.Hours {
			d.Hours[h].Free = 5
		}
		return d
	}
	v := buildCouldPlay(couldPlayInput{Today: "2026-12-22", Last: "2027-01-25",
		Weeks: []WeekOverlay{{TotalMembers: 5, Days: []OverlayDay{free("2027-01-25"), free("2027-01-26")}}}})
	if len(v.Rows) != 1 || v.Rows[0].Date != "2027-01-25" {
		t.Errorf("rows = %+v, want the window's last day alone", v.Rows)
	}
}
