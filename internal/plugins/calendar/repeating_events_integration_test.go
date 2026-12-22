package calendar

import (
	"context"
	"strings"
	"testing"
)

// TestEventRepository_ListRepeatingEvents_Integration pins what the upcoming
// list reads: this calendar's live repeats, and none hidden from the reader.
func TestEventRepository_ListRepeatingEvents_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	events, cals := NewEventRepository(db), NewCalendarRepository(db)
	fix := newTestCampaign(t, db, "evrepeat")
	calA := newTestCalendar(testUUID(t), fix.CampaignID, "Calendar A")
	calB := newTestCalendar(testUUID(t), fix.CampaignID, "Calendar B")
	for _, c := range []*Calendar{calA, calB} {
		if err := cals.Create(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	weekly := RecurrenceWeekly
	mk := func(cal *Calendar, name, visibility string, repeats bool) string {
		e := &Event{ID: testUUID(t), CalendarID: cal.ID, Name: name, Year: 1, Month: 1, Day: 1, Visibility: visibility, AllDay: true}
		if repeats {
			e.IsRecurring, e.RecurrenceType = true, &weekly
		}
		if err := events.CreateEvent(ctx, e); err != nil {
			t.Fatal(err)
		}
		return e.ID
	}
	mk(calA, "market", "everyone", true)
	mk(calA, "secret", "dm_only", true)
	mk(calA, "once", "everyone", false)
	mk(calB, "elsewhere", "everyone", true)
	off := mk(calA, "off", "everyone", true)
	if _, err := db.ExecContext(ctx, `UPDATE calendar_events SET status = 'called_off' WHERE id = ?`, off); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		role int
		want []string
	}{{1, []string{"market"}}, {3, []string{"market", "secret"}}} {
		got, err := events.ListRepeatingEvents(ctx, calA.ID, tt.role)
		if err != nil {
			t.Fatal(err)
		}
		names := map[string]bool{}
		for _, e := range got {
			names[e.Name] = true
		}
		if len(got) != len(tt.want) {
			t.Errorf("role %d got %v, want %s", tt.role, names, strings.Join(tt.want, ", "))
		}
		for _, w := range tt.want {
			if !names[w] {
				t.Errorf("role %d is missing %s", tt.role, w)
			}
		}
	}
	plain, err := events.ListUpcomingEvents(ctx, calA.ID, 1, 1, 1, 3, 1)
	if err != nil || len(plain) != 1 || plain[0].Name != "once" {
		t.Errorf("the one-off list = %v, %v; want once, with no repeat taking its place", plain, err)
	}
}
