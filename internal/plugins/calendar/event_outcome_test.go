// event_outcome_test.go: table-driven tests for what became of an event:
// the status rules on update and import.
package calendar

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/patch"
)

func TestMergeEventStatus(t *testing.T) {
	weekly := RecurrenceWeekly
	day := func(y, m, d int) DayDate { return DayDate{Year: y, Month: m, Day: d} }
	tests := []struct {
		name      string
		evt       Event   // the event after the update's date fields merged
		was       DayDate // the date stored before
		in        UpdateEventInput
		wantErr   bool
		status    string
		movedFrom *DayDate
		outcome   *string
	}{
		{name: "nothing sent keeps planned", evt: Event{Year: 5, Month: 1, Day: 10}, was: day(5, 1, 10), status: EventStatusPlanned},
		{name: "an older row with no status reads planned", evt: Event{Year: 5, Month: 1, Day: 10, Status: ""}, was: day(5, 1, 10), status: EventStatusPlanned},
		{name: "happened with a line", evt: Event{Year: 5, Month: 1, Day: 10}, was: day(5, 1, 10),
			in: UpdateEventInput{Status: patch.Of(EventStatusHappened), Outcome: patch.Of("  Reached the well at dusk ")}, status: EventStatusHappened, outcome: ptr("Reached the well at dusk")},
		{name: "called off", evt: Event{Year: 5, Month: 1, Day: 10}, was: day(5, 1, 10),
			in: UpdateEventInput{Status: patch.Of(EventStatusCalledOff)}, status: EventStatusCalledOff},
		{name: "an unknown word is refused", evt: Event{Year: 5, Month: 1, Day: 10}, was: day(5, 1, 10),
			in: UpdateEventInput{Status: patch.Of("foiled")}, wantErr: true},
		{name: "moved without a new day is refused", evt: Event{Year: 5, Month: 1, Day: 10}, was: day(5, 1, 10),
			in: UpdateEventInput{Status: patch.Of(EventStatusMoved)}, wantErr: true},
		{name: "first move keeps the planned day", evt: Event{Year: 5, Month: 1, Day: 12}, was: day(5, 1, 10),
			in: UpdateEventInput{Status: patch.Of(EventStatusMoved)}, status: EventStatusMoved, movedFrom: ptr(day(5, 1, 10))},
		{name: "a second move keeps the first planned day",
			evt: Event{Year: 5, Month: 1, Day: 14, Status: EventStatusMoved, MovedFromYear: ptr(5), MovedFromMonth: ptr(1), MovedFromDay: ptr(10)},
			was: day(5, 1, 12), status: EventStatusMoved, movedFrom: ptr(day(5, 1, 10))},
		{name: "moved back onto its planned day is planned again",
			evt: Event{Year: 5, Month: 1, Day: 10, Status: EventStatusMoved, MovedFromYear: ptr(5), MovedFromMonth: ptr(1), MovedFromDay: ptr(10)},
			was: day(5, 1, 12), status: EventStatusPlanned},
		{name: "planned again leaves a moved event where it is",
			evt: Event{Year: 5, Month: 1, Day: 12, Status: EventStatusMoved, MovedFromYear: ptr(5), MovedFromMonth: ptr(1), MovedFromDay: ptr(10)},
			was: day(5, 1, 12), in: UpdateEventInput{Status: patch.Of(EventStatusPlanned)}, status: EventStatusPlanned},
		{name: "an empty line clears it", evt: Event{Year: 5, Month: 1, Day: 10, Status: EventStatusHappened, Outcome: ptr("old")}, was: day(5, 1, 10),
			in: UpdateEventInput{Outcome: patch.Of("   ")}, status: EventStatusHappened},
		{name: "null clears the line", evt: Event{Year: 5, Month: 1, Day: 10, Outcome: ptr("old")}, was: day(5, 1, 10),
			in: UpdateEventInput{Outcome: patch.Null[string]()}, status: EventStatusPlanned},
		{name: "a line over the limit is refused", evt: Event{Year: 5, Month: 1, Day: 10}, was: day(5, 1, 10),
			in: UpdateEventInput{Outcome: patch.Of(string(make([]rune, MaxOutcomeChars+1)) + "x")}, wantErr: true},
		{name: "a repeating event refuses a status", evt: Event{Year: 5, Month: 1, Day: 10, IsRecurring: true, RecurrenceType: &weekly}, was: day(5, 1, 10),
			in: UpdateEventInput{Status: patch.Of(EventStatusHappened)}, wantErr: true},
		{name: "a repeating event refuses a line", evt: Event{Year: 5, Month: 1, Day: 10, IsRecurring: true, RecurrenceType: &weekly}, was: day(5, 1, 10),
			in: UpdateEventInput{Outcome: patch.Of("it rained")}, wantErr: true},
		{name: "an event made to repeat goes back to planned",
			evt: Event{Year: 5, Month: 1, Day: 12, IsRecurring: true, RecurrenceType: &weekly, Status: EventStatusMoved, MovedFromYear: ptr(5), MovedFromMonth: ptr(1), MovedFromDay: ptr(10)},
			was: day(5, 1, 12), status: EventStatusPlanned},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evt := tt.evt
			err := mergeEventStatus(&evt, tt.was, tt.in)
			if tt.wantErr {
				wantValidationErr(t, err, tt.name)
				return
			}
			if err != nil {
				t.Fatalf("mergeEventStatus: %v", err)
			}
			if evt.Status != tt.status {
				t.Errorf("status = %q, want %q", evt.Status, tt.status)
			}
			if got := evt.movedFrom(); (got == nil) != (tt.movedFrom == nil) || (got != nil && *got != *tt.movedFrom) {
				t.Errorf("moved from = %v, want %v", got, tt.movedFrom)
			}
			if (evt.Outcome == nil) != (tt.outcome == nil) || (evt.Outcome != nil && *evt.Outcome != *tt.outcome) {
				t.Errorf("outcome = %v, want %v", evt.Outcome, tt.outcome)
			}
		})
	}
}

func TestBuildEventStatus(t *testing.T) {
	weekly := RecurrenceWeekly
	tests := []struct {
		name      string
		evt       Event
		in        CreateEventInput
		status    string
		movedFrom bool
	}{
		{name: "none given is planned", evt: Event{Year: 5, Month: 1, Day: 10}, status: EventStatusPlanned},
		{name: "a restored happened", evt: Event{Year: 5, Month: 1, Day: 10}, in: CreateEventInput{Status: EventStatusHappened}, status: EventStatusHappened},
		{name: "a word it cannot use stays planned", evt: Event{Year: 5, Month: 1, Day: 10}, in: CreateEventInput{Status: "rumoured"}, status: EventStatusPlanned},
		{name: "moved with its planned day", evt: Event{Year: 5, Month: 1, Day: 12},
			in: CreateEventInput{Status: EventStatusMoved, MovedFrom: &DayDate{Year: 5, Month: 1, Day: 10}}, status: EventStatusMoved, movedFrom: true},
		{name: "moved without a planned day stays planned", evt: Event{Year: 5, Month: 1, Day: 12}, in: CreateEventInput{Status: EventStatusMoved}, status: EventStatusPlanned},
		{name: "moved from its own day stays planned", evt: Event{Year: 5, Month: 1, Day: 12},
			in: CreateEventInput{Status: EventStatusMoved, MovedFrom: &DayDate{Year: 5, Month: 1, Day: 12}}, status: EventStatusPlanned},
		{name: "a repeating event stays planned", evt: Event{Year: 5, Month: 1, Day: 12, IsRecurring: true, RecurrenceType: &weekly},
			in: CreateEventInput{Status: EventStatusCalledOff}, status: EventStatusPlanned},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evt := tt.evt
			if err := buildEventStatus(&evt, tt.in); err != nil {
				t.Fatalf("buildEventStatus: %v", err)
			}
			if evt.Status != tt.status || (evt.movedFrom() != nil) != tt.movedFrom {
				t.Errorf("got status %q moved from %v; want %q, moved from set %v", evt.Status, evt.movedFrom(), tt.status, tt.movedFrom)
			}
		})
	}
}

func TestUpdateEventStoresStatus(t *testing.T) {
	tests := []struct {
		name      string
		in        UpdateEventInput
		status    string
		movedFrom *DayDate
		wantErr   bool
	}{
		{name: "happened", in: UpdateEventInput{Status: patch.Of(EventStatusHappened), Outcome: patch.Of("Fine")}, status: EventStatusHappened},
		{name: "moved two days on", in: UpdateEventInput{Status: patch.Of(EventStatusMoved), Day: patch.Of(12)}, status: EventStatusMoved, movedFrom: &DayDate{1000, 1, 10}},
		{name: "moved nowhere", in: UpdateEventInput{Status: patch.Of(EventStatusMoved)}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := eventDatesFixture(t)
			var saved *Event
			repo := svc.(*calendarService).eventRepo.(*fakeEventRepo)
			repo.updateEventFn = func(_ context.Context, e *Event) error { c := *e; saved = &c; return nil }
			err := svc.UpdateEvent(context.Background(), "evt-1", "cal-1", testCampaignA, tt.in, ownerViewer("u-owner"))
			if tt.wantErr {
				wantValidationErr(t, err, tt.name)
				if saved != nil {
					t.Error("a refused update must not be stored")
				}
				return
			}
			if err != nil {
				t.Fatalf("UpdateEvent: %v", err)
			}
			if saved == nil || saved.Status != tt.status {
				t.Fatalf("stored %+v, want status %q", saved, tt.status)
			}
			if got := saved.movedFrom(); (got == nil) != (tt.movedFrom == nil) || (got != nil && *got != *tt.movedFrom) {
				t.Errorf("moved from = %v, want %v", got, tt.movedFrom)
			}
		})
	}
}
