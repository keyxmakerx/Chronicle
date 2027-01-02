package calendar

import (
	"context"
	"sync"
	"testing"
	"time"
)

type showPublisher struct {
	mu  sync.Mutex
	got []string
}

func (p *showPublisher) PublishCalendarEvent(eventType, _, _ string, payload any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if payload != nil {
		eventType += " with a payload"
	}
	p.got = append(p.got, eventType)
}

func (p *showPublisher) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.got)
}

func showService(t *testing.T) (*calendarService, *showPublisher) {
	t.Helper()
	pub := &showPublisher{}
	svc := newTestCalendarService(&fakeCalendarRepo{
		getByIDFn: func(context.Context, string) (*Calendar, error) {
			return &Calendar{ID: "cal", CampaignID: "camp", Visibility: "everyone", HoursPerDay: 24, MinutesPerHour: 60, CurrentYear: 1, CurrentMonth: 1, CurrentDay: 1}, nil
		},
		getMonthsFn: func(context.Context, string) ([]Month, error) { return []Month{{Name: "M", Days: 30}}, nil },
		getMoonsFn: func(context.Context, string) ([]Moon, error) {
			return []Moon{{ID: 1, Name: "A"}, {ID: 2, Name: "B", HiddenFromPlayers: true}, {ID: 3, Name: "C"}}, nil
		},
	}, nil, nil, nil).(*calendarService)
	svc.SetEventPublisher(pub)
	return svc, pub
}

func TestStartSkyShow_Checks(t *testing.T) {
	h := func(n int) *int { return &n }
	tests := []struct {
		name string
		in   SkyShowInput
		ok   bool
	}{
		{"a weather", SkyShowInput{Weather: "blizzard", Minutes: 5}, true},
		{"a weather at night", SkyShowInput{Weather: "rain", Hour: h(22), Minute: 30, Minutes: 5}, true},
		{"a blood moon", SkyShowInput{Event: "blood", Moons: []int{1}, Minutes: 5}, true},
		{"lights need no moon", SkyShowInput{Event: "aurora", Minutes: 5}, true},
		{"two moons meet", SkyShowInput{Event: "conjunction", Moons: []int{1, 3}, Minutes: 5}, true},
		{"one moon cannot meet itself", SkyShowInput{Event: "conjunction", Moons: []int{1, 1}, Minutes: 5}, false},
		{"a moon hidden from players", SkyShowInput{Event: "blood", Moons: []int{2}, Minutes: 5}, false},
		{"no such weather", SkyShowInput{Weather: "nope", Minutes: 5}, false},
		{"no such sky", SkyShowInput{Event: "custom", Minutes: 5}, false},
		{"both", SkyShowInput{Weather: "rain", Event: "aurora", Minutes: 5}, false},
		{"neither", SkyShowInput{Minutes: 5}, false},
		{"no time", SkyShowInput{Weather: "rain"}, false},
		{"too long", SkyShowInput{Weather: "rain", Minutes: 121}, false},
		{"no such hour", SkyShowInput{Weather: "rain", Hour: h(24), Minutes: 5}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := showService(t)
			_, now, err := svc.StartSkyShow(context.Background(), "cal", "camp", tt.in)
			if (err == nil) != tt.ok {
				t.Fatalf("err = %v, want ok=%v", err, tt.ok)
			}
			if err == nil && now.Label == "" {
				t.Error("a shown sky has no name")
			}
		})
	}
	svc, _ := showService(t)
	if _, _, err := svc.StartSkyShow(context.Background(), "cal", "other", SkyShowInput{Weather: "rain", Minutes: 5}); err == nil {
		t.Error("another campaign's calendar was shown a sky")
	}
}

func TestSkyShow_EveryoneReadsItAndNothingIsSaved(t *testing.T) {
	ctx := context.Background()
	svc, pub := showService(t)
	id, _, err := svc.StartSkyShow(ctx, "cal", "camp", SkyShowInput{Weather: "blizzard", Minutes: 5})
	if err != nil {
		t.Fatal(err)
	}
	cal, err := svc.GetCalendarForViewer(ctx, "cal", "camp", pwPlayer)
	if err != nil {
		t.Fatal(err)
	}
	if cal.SkyNow == nil || cal.SkyNow.Weather.PresetID != "blizzard" {
		t.Fatalf("a player reads %+v", cal.SkyNow)
	}
	if cal.Weather != nil {
		t.Errorf("the saved weather became %+v", cal.Weather)
	}
	// A page that closes late must not end the show that took its place.
	second, _, _ := svc.StartSkyShow(ctx, "cal", "camp", SkyShowInput{Weather: "rain", Minutes: 5})
	_ = svc.StopSkyShow(ctx, "cal", "camp", id)
	if svc.skyShows.get("cal") == nil {
		t.Fatal("the old page stopped the new show")
	}
	if svc.KeepSkyShow(ctx, "cal", "camp", id) == nil {
		t.Error("the replaced show can still be kept")
	}
	if err := svc.KeepSkyShow(ctx, "cal", "camp", second); err != nil {
		t.Error(err)
	}
	// Another of the Director's side stops whatever is on.
	_ = svc.StopSkyShow(ctx, "cal", "camp", "")
	if svc.skyShows.get("cal") != nil {
		t.Error("still showing after Stop")
	}
	if n := pub.count(); n != 3 || pub.got[0] != PubSkyShown {
		t.Errorf("announced %v, want started twice and stopped once, with nothing in them", pub.got)
	}
}

func TestSkyShow_EndsByItself(t *testing.T) {
	var at time.Time
	m := &skyShows{on: map[string]*skyShow{}, clock: func() time.Time { return at }}
	base := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	show := func(d time.Duration) (string, *skyShow) {
		at = base
		id := m.start("cal", "camp", SkyNow{EndsAt: base.Add(d)}, func() {})
		sh := m.on["cal"]
		sh.timer.Stop() // the test moves the clock itself
		return id, sh
	}

	_, sh := show(time.Minute)
	at = base.Add(59 * time.Second)
	if m.get("cal") == nil || m.expire("cal", sh) {
		t.Error("ended before its time")
	}
	at = base.Add(time.Minute)
	if m.get("cal") != nil || !m.expire("cal", sh) {
		t.Error("still on after its time")
	}

	id, sh := show(time.Hour)
	at = base.Add(skyShowLease - time.Second)
	if !m.keep("cal", id) {
		t.Fatal("an open page could not keep it")
	}
	at = base.Add(skyShowLease + time.Second)
	if m.get("cal") == nil || m.expire("cal", sh) {
		t.Error("ended though its page is open")
	}
	at = at.Add(skyShowLease)
	if m.get("cal") != nil || m.keep("cal", id) || !m.expire("cal", sh) {
		t.Error("outlived its page")
	}
}
