package calendar

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// A sky or moon-night event names moons by id in its payload. A player's read
// must not carry the id of a moon hidden from players, since the bare number
// still tells them the moon exists; the Director's read keeps every id.
func TestEventReads_DropHiddenMoonIDsForPlayers(t *testing.T) {
	cal := Calendar{
		ID: "cal-1", CampaignID: testCampaignA, Mode: ModeFantasy, Visibility: "everyone",
		CurrentYear: 1000, CurrentMonth: 1, CurrentDay: 10,
		HoursPerDay: 24, MinutesPerHour: 60, SecondsPerMinute: 60,
	}
	sky := `{"type":"conjunction","moons":[1,2],"note":"keep"}`
	plain := `{"type":"blood"}`
	events := []Event{
		{ID: "evt-sky", CalendarID: "cal-1", Name: "Conjunction", Year: 1000, Month: 1, Day: 12, Visibility: "everyone", Announced: func() *string { a := AnnouncedAhead; return &a }(), Payload: &sky},
		{ID: "evt-plain", CalendarID: "cal-1", Name: "Blood moon", Year: 1000, Month: 1, Day: 5, Visibility: "everyone", Payload: &plain},
	}
	copyEvents := func() []Event {
		out := append([]Event(nil), events...)
		for i := range out {
			if out[i].Payload != nil {
				p := *out[i].Payload
				out[i].Payload = &p
			}
		}
		return out
	}
	calRepo := &fakeCalendarRepo{
		getByIDFn:        func(context.Context, string) (*Calendar, error) { c := cal; return &c, nil },
		getDefaultFn:     func(context.Context, string) (*Calendar, error) { c := cal; return &c, nil },
		listByCampaignFn: func(context.Context, string) ([]Calendar, error) { return []Calendar{cal}, nil },
		getMonthsFn: func(context.Context, string) ([]Month, error) {
			return []Month{{Name: "First", Days: 30}}, nil
		},
		getMoonsFn: func(context.Context, string) ([]Moon, error) {
			return []Moon{{ID: 1, Name: "Selune"}, {ID: 2, Name: "Shadow", HiddenFromPlayers: true}}, nil
		},
	}
	eventRepo := &fakeEventRepo{
		getEventFn: func(_ context.Context, id string) (*Event, error) {
			for _, e := range copyEvents() {
				if e.ID == id {
					return &e, nil
				}
			}
			return nil, nil
		},
		getEventsByIDsFn: func(context.Context, string, []string) ([]Event, error) { return copyEvents(), nil },
		listForMonthFn:   func(context.Context, string, int, int, int) ([]Event, error) { return copyEvents(), nil },
		listUpcomingFn:   func(context.Context, string, int, int, int, int, int) ([]Event, error) { return copyEvents(), nil },
		listAllFn:        func(context.Context, string) ([]Event, error) { return copyEvents(), nil },
	}
	svc := newTestCalendarService(calRepo, eventRepo, &fakeEventKindRepo{}, nil).(*calendarService)

	moonsOf := func(t *testing.T, evs []Event) []int {
		t.Helper()
		for _, e := range evs {
			if e.ID != "evt-sky" {
				continue
			}
			var p struct {
				Type  string `json:"type"`
				Moons []int  `json:"moons"`
				Note  string `json:"note"`
			}
			if e.Payload == nil || json.Unmarshal([]byte(*e.Payload), &p) != nil {
				t.Fatalf("sky payload unreadable: %v", e.Payload)
			}
			if p.Type != "conjunction" || p.Note != "keep" {
				t.Fatalf("other payload fields changed: %s", *e.Payload)
			}
			return p.Moons
		}
		t.Fatal("sky event not returned")
		return nil
	}

	reads := map[string]func(v permissions.Viewer) ([]Event, error){
		"month": func(v permissions.Viewer) ([]Event, error) {
			return svc.ListEventsForMonth(context.Background(), "cal-1", testCampaignA, 1000, 1, v)
		},
		"one": func(v permissions.Viewer) ([]Event, error) {
			e, err := svc.GetEventForViewer(context.Background(), "evt-sky", "cal-1", testCampaignA, v)
			if err != nil {
				return nil, err
			}
			return []Event{*e}, nil
		},
		"by ids": func(v permissions.Viewer) ([]Event, error) {
			return svc.ListEventsByIDsForViewer(context.Background(), "cal-1", testCampaignA, []string{"evt-sky", "evt-plain"}, v)
		},
		"upcoming": func(v permissions.Viewer) ([]Event, error) {
			return svc.ListUpcomingEvents(context.Background(), "cal-1", testCampaignA, 10, v)
		},
	}
	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			player, err := read(permissions.RequestViewer(int(permissions.RolePlayer), ""))
			if err != nil {
				t.Fatal(err)
			}
			if got := moonsOf(t, player); !reflect.DeepEqual(got, []int{1}) {
				t.Errorf("player sees moons %v, want [1]", got)
			}
			owner, err := read(permissions.RequestViewer(int(permissions.RoleOwner), "u-0"))
			if err != nil {
				t.Fatal(err)
			}
			if got := moonsOf(t, owner); !reflect.DeepEqual(got, []int{1, 2}) {
				t.Errorf("owner sees moons %v, want [1 2]", got)
			}
		})
	}
}

// An event about hidden moons alone carries no sky for a player: with its list
// emptied, an eclipse would be drawn with another moon crossing the sun.
func TestPayloadKeepingMoons_AllHidden(t *testing.T) {
	keep := map[int]bool{1: true}
	for payload, want := range map[string]string{
		`{"type":"eclipse-solar","moons":[2]}`:   "",
		`{"type":"eclipse-solar","moons":[1,2]}`: `{"moons":[1],"type":"eclipse-solar"}`,
		`{"type":"meteor-shower","moons":[]}`:    `{"moons":[],"type":"meteor-shower"}`,
	} {
		p, got := payload, ""
		if out := payloadKeepingMoons(&p, keep); out != nil {
			got = *out
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", payload, got, want)
		}
	}
}

// Once a reveal has shown players a hidden moon on one of an event's days,
// that event keeps the moon's id for them, so their sky can draw what the
// event does to it. An event whose night hasn't come, or that no reveal
// touches, still says nothing.
func TestDropHiddenMoonIDs_KeepsAMoonAlreadyShownOnTheEvent(t *testing.T) {
	blood := `{"type":"blood","moons":[7]}`
	ev := func(id string, month, day int) Event {
		p := blood
		return Event{ID: id, CalendarID: "cal", Name: id, Year: 5, Month: month, Day: day, Payload: &p}
	}
	yearly := RecurrenceYearly
	rep := ev("repeats", 1, 5)
	rep.Year, rep.IsRecurring, rep.RecurrenceType = 2, true, &yearly
	// The fixture's week has five days, so this one comes round on the 6th.
	weekly, everyWeek := ev("weekly", 1, 1), RecurrenceWeekly
	weekly.IsRecurring, weekly.RecurrenceType = true, &everyWeek
	events := []Event{weekly, ev("shown", 1, 5), ev("other night", 1, 20), ev("still to come", 2, 15), rep}
	cases := []struct {
		name    string
		reveals []MoonReveal
		want    map[string]bool
	}{
		{"no reveal", nil, nil},
		{"past nights", []MoonReveal{{Kind: RevealDays, Start: dd(5, 1, 3), End: dd(5, 1, 6)}}, map[string]bool{"shown": true, "repeats": true, "weekly": true}},
		{"a reveal reaching past today", []MoonReveal{{Kind: RevealDays, Start: dd(5, 2, 8), End: dd(5, 2, 18)}}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := revealFixture(t, true, tc.reveals...)
			cal, _ := svc.calRepo.GetByID(context.Background(), "cal")
			got, err := svc.dropHiddenMoonIDs(context.Background(), cal, events)
			if err != nil {
				t.Fatal(err)
			}
			for i, e := range got {
				if has := len(payloadMoons(e.Payload)) == 1; has != tc.want[e.ID] {
					t.Errorf("%s: names the moon = %v, want %v", e.ID, has, tc.want[e.ID])
				}
				if *events[i].Payload != blood {
					t.Fatalf("%s: the stored event was edited in place", e.ID)
				}
			}
		})
	}
}
