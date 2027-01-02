// look_back_integration_test.go checks against a real MariaDB that the bell,
// the day looked back up to and a played night are stored and read back.
// Skipped under `-short`.
package calendar

import (
	"context"
	"testing"
)

func TestLookBackRepository_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })

	ctx := context.Background()
	repo, events := NewCalendarRepository(db), NewEventRepository(db)
	fix := newTestCampaign(t, db, "lookback")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	add := func(name string) *Calendar {
		cal := newTestCalendar(testUUID(t), fix.CampaignID, name)
		cal.CurrentYear, cal.CurrentMonth, cal.CurrentDay = 5, 2, 7
		must(repo.Create(ctx, cal))
		return cal
	}
	read := func(id string) *Calendar {
		t.Helper()
		c, err := repo.GetByID(ctx, id)
		must(err)
		return c
	}
	nightly, quiet := add("Nightly"), add("Quiet")
	if c := read(nightly.ID); !c.AskWhenDayPasses || c.AskAtNightEnd || c.lookedBack() != nil {
		t.Errorf("a new calendar asks %v at night %v looked back %v", c.AskWhenDayPasses, c.AskAtNightEnd, c.lookedBack())
	}

	// The bell: silent unless rung, and only an unanswered one is open.
	e := &Event{ID: testUUID(t), CalendarID: nightly.ID, Name: "Arrival", Year: 5, Month: 2, Day: 6, Visibility: "everyone", AllDay: true}
	must(events.CreateEvent(ctx, e))
	open := func(want bool) {
		t.Helper()
		got, err := events.HasOpenBells(ctx, nightly.ID)
		must(err)
		if got != want {
			t.Errorf("open bells = %v, want %v", got, want)
		}
	}
	open(false)
	stored, err := events.GetEvent(ctx, e.ID)
	must(err)
	stored.AskAfter = true
	must(events.UpdateEvent(ctx, stored))
	if stored, err = events.GetEvent(ctx, e.ID); err != nil || !stored.AskAfter {
		t.Fatalf("the bell was not stored: %v", err)
	}
	open(true)
	stored.Status = EventStatusHappened
	must(events.UpdateEvent(ctx, stored))
	open(false)

	// A played night reaches only the calendars that wait for one.
	must(repo.SetLookBackSettings(ctx, nightly.ID, true, true))
	must(repo.SetLookedBack(ctx, nightly.ID, DayDate{5, 2, 3}))
	must(repo.MarkNightEnd(ctx, fix.CampaignID))
	c := read(nightly.ID)
	if from, to, ok := c.lookBackSpan(); !ok || from != (DayDate{5, 2, 3}) || to != (DayDate{5, 2, 7}) {
		t.Errorf("span = %v to %v, %v", from, to, ok)
	}
	if c := read(quiet.ID); c.LookBackToDay != nil {
		t.Error("a calendar that asks as days pass took the night")
	}

	// The days follow their month when the months are rearranged, and are
	// forgotten when it is removed.
	plan := func(months int, remap map[int]int, removed []int) func(*StructureState) (*StructureWrite, error) {
		return func(*StructureState) (*StructureWrite, error) {
			w := &StructureWrite{CurrentMonth: 1, CurrentDay: 1, MonthRemap: remap, RemovedMonths: removed}
			for i := range months {
				w.Months = append(w.Months, MonthInput{Name: string(rune('A' + i)), Days: 5, SortOrder: i})
			}
			return w, nil
		}
	}
	must(repo.ApplyStructure(ctx, nightly.ID, plan(3, map[int]int{2: 3}, nil)))
	if got := read(nightly.ID); *got.lookedBack() != (DayDate{5, 3, 3}) || *got.nightEnd() != (DayDate{5, 3, 5}) {
		t.Errorf("after the months moved: %v and %v", got.lookedBack(), got.nightEnd())
	}
	must(repo.ApplyStructure(ctx, nightly.ID, plan(2, nil, []int{3})))
	if got := read(nightly.ID); got.lookedBack() != nil || got.nightEnd() != nil {
		t.Errorf("after the month went: %v and %v", got.lookedBack(), got.nightEnd())
	}

	// Saving the calendar itself keeps the settings and the night.
	c.CurrentDay = 9
	must(repo.Update(ctx, c))
	if got := read(nightly.ID); !got.AskAtNightEnd || got.LookBackToDay == nil || *got.LookBackToDay != 7 || got.lookedBack() == nil {
		t.Errorf("after a save: %+v", got)
	}
}
