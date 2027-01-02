package calendar

import (
	"context"
	"testing"
)

// A calendar made with festivals shows each on its day every year: to
// everyone, known ahead, once.
func TestCreateCalendarFromImport_FestivalsBecomeYearlyEvents(t *testing.T) {
	var made []*Event
	svc := newTestCalendarService(nil, &fakeEventRepo{
		createEventFn: func(_ context.Context, evt *Event) error { made = append(made, evt); return nil },
	}, nil, nil)
	desc := "The longest night."
	ir := &ImportResult{
		CalendarName: "Reckoning",
		Today:        ImportedToday{Year: 430, Month: ip(1), Day: ip(4)},
		Months: []MonthInput{
			{Name: "One", Days: 30}, {Name: "Feastday", Days: 1, IsIntercalary: true}, {Name: "Two", Days: 30},
		},
		Festivals: []FestivalInput{
			{Name: "Night of Fires", Month: ip(1), Day: ip(17), Description: &desc},
			{Name: "Between", AfterMonth: ip(1)},
			{Name: "Nowhere", Month: ip(3), Day: ip(31)},
			{Name: "Already There", Month: ip(3), Day: ip(2)},
		},
		Events: []ExportEvent{{Name: "already there", Year: 1, Month: 3, Day: 2}},
	}
	if _, err := svc.CreateCalendarFromImport(context.Background(), testCampaignA, ir, CreateCalendarFromImportOptions{}); err != nil {
		t.Fatal(err)
	}
	want := map[string][2]int{"Night of Fires": {1, 17}, "Between": {2, 1}}
	seen := 0
	for _, e := range made {
		at, ok := want[e.Name]
		if !ok {
			if e.Name != "already there" {
				t.Errorf("unexpected event %q", e.Name)
			}
			continue
		}
		seen++
		if e.Month != at[0] || e.Day != at[1] || e.Year != 430 || !e.AllDay {
			t.Errorf("%s is on %d-%d-%d", e.Name, e.Year, e.Month, e.Day)
		}
		if !e.IsRecurring || e.RecurrenceType == nil || *e.RecurrenceType != RecurrenceYearly {
			t.Errorf("%s does not repeat yearly", e.Name)
		}
		if e.Visibility != "everyone" || e.Announced == nil || *e.Announced != AnnouncedAhead {
			t.Errorf("%s is not known to everyone ahead of its day", e.Name)
		}
	}
	if seen != 2 || len(made) != 3 {
		t.Errorf("made %d events, %d of them festivals; want 3 and 2", len(made), seen)
	}
	if len(ir.Warnings) == 0 {
		t.Error("the festival with no day on this calendar was dropped without a word")
	}
}
