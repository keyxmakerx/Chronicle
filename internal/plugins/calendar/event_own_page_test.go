// event_own_page_test.go: an event's own page (entity_id) is gated like a
// linked page. A Scribe can't tie an event to a page hidden from them on
// create or edit, nor untie or replace a tie they are served blanked; the
// owner can, and a Scribe's own visible ties work as before.
package calendar

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// ownPageFixture is eventDatesFixture's calendar with two stored events on
// its current day (so a player already knows of them), one
// tied to a page everyone sees and one tied to a hidden page, and the
// entity gate that hides ent-hidden from players and Scribes.
func ownPageFixture(t *testing.T) (CalendarService, *[]Event) {
	t.Helper()
	svc, _ := setDateFixture(t, nil)
	var written []Event
	str := func(s string) *string { return &s }
	stored := map[string]Event{
		"tied-open":   {ID: "tied-open", CalendarID: "cal-1", Name: "Fair", Year: 1000, Month: 1, Day: 1, Visibility: "everyone", EntityID: str("ent-1")},
		"tied-hidden": {ID: "tied-hidden", CalendarID: "cal-1", Name: "Plot", Year: 1000, Month: 1, Day: 1, Visibility: "everyone", EntityID: str("ent-hidden")},
	}
	svc.(*calendarService).eventRepo = &fakeEventRepo{
		createEventFn: func(_ context.Context, e *Event) error { written = append(written, *e); return nil },
		updateEventFn: func(_ context.Context, e *Event) error { written = append(written, *e); return nil },
		getEventFn: func(_ context.Context, id string) (*Event, error) {
			if e, ok := stored[id]; ok {
				return &e, nil
			}
			return nil, nil
		},
	}
	svc.(*calendarService).SetEntityVisibilityGate(fakeEntityGate{allowed: map[string]bool{"ent-1": true}})
	return svc, &written
}

func TestCreateEvent_OwnPageGate(t *testing.T) {
	str := func(s string) *string { return &s }
	tests := []struct {
		name     string
		entityID *string
		viewer   permissions.Viewer
		director bool
		notFound bool
	}{
		{"scribe ties a new event to a page they see", str("ent-1"), scribeViewer("u-s"), false, false},
		{"scribe cannot tie a new event to a hidden page", str("ent-hidden"), scribeViewer("u-s"), false, true},
		{"owner ties a new event to a hidden page", str("ent-hidden"), ownerViewer("u-o"), true, false},
		{"scribe's untied event is unchanged", nil, scribeViewer("u-s"), false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, written := ownPageFixture(t)
			in := CreateEventInput{Name: "Feast", Year: 1000, Month: 1, Day: 10, EntityID: tc.entityID, Author: tc.viewer, CanAuthorDmOnly: tc.director}
			_, err := svc.CreateEvent(context.Background(), "cal-1", testCampaignA, in)
			if tc.notFound {
				assertNotFound(t, err)
				if len(*written) != 0 {
					t.Errorf("a refused event was stored: %+v", *written)
				}
				return
			}
			if err != nil {
				t.Fatalf("CreateEvent: %v", err)
			}
		})
	}
}

func TestUpdateEvent_OwnPageGate(t *testing.T) {
	tests := []struct {
		name     string
		eventID  string
		in       UpdateEventInput
		viewer   permissions.Viewer
		notFound bool
		want     string // the stored entity_id after a successful save, "" for none
	}{
		{"scribe renames an event with a hidden tie; the tie stays", "tied-hidden", UpdateEventInput{Name: patch.Of("Plot thickens")}, scribeViewer("u-s"), false, "ent-hidden"},
		{"scribe cannot untie a hidden tie", "tied-hidden", UpdateEventInput{EntityID: patch.Null[string]()}, scribeViewer("u-s"), true, ""},
		{"scribe cannot replace a hidden tie", "tied-hidden", UpdateEventInput{EntityID: patch.Of("ent-1")}, scribeViewer("u-s"), true, ""},
		{"scribe cannot tie an event to a hidden page", "tied-open", UpdateEventInput{EntityID: patch.Of("ent-hidden")}, scribeViewer("u-s"), true, ""},
		{"scribe unties a page they see", "tied-open", UpdateEventInput{EntityID: patch.Null[string]()}, scribeViewer("u-s"), false, ""},
		{"owner unties a hidden tie", "tied-hidden", UpdateEventInput{EntityID: patch.Null[string]()}, ownerViewer("u-o"), false, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, written := ownPageFixture(t)
			err := svc.UpdateEvent(context.Background(), tc.eventID, "cal-1", testCampaignA, tc.in, tc.viewer)
			if tc.notFound {
				assertNotFound(t, err)
				if len(*written) != 0 {
					t.Errorf("a refused edit was stored: %+v", *written)
				}
				return
			}
			if err != nil {
				t.Fatalf("UpdateEvent: %v", err)
			}
			got := ""
			if len(*written) == 1 && (*written)[0].EntityID != nil {
				got = *(*written)[0].EntityID
			}
			if got != tc.want {
				t.Errorf("stored entity_id = %q, want %q", got, tc.want)
			}
		})
	}
}
