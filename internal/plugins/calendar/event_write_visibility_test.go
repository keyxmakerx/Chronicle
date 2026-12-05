package calendar

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// The general event edit must not let a writer below Director widen who sees
// an event or change when players learn of it, and an event a reader cannot
// know about yet must read as missing to a writer too.
func TestEventGeneralEdit_BelowDirector(t *testing.T) {
	rules := `{"allowed_users":["u-scribe","u-a"]}`
	onDay := AnnouncedOnDay
	events := []Event{
		{ID: "ev-rules", CalendarID: eraCalendarID, Name: "Council", Year: 1022, Month: 7, Day: 19, Visibility: "everyone", VisibilityRules: &rules},
		{ID: "ev-future", CalendarID: eraCalendarID, Name: "Ambush", Year: 1030, Month: 1, Day: 1, Visibility: "everyone", Announced: &onDay},
		{ID: "ev-secret", CalendarID: eraCalendarID, Name: "Return", Year: 1040, Month: 1, Day: 1, Visibility: "everyone", Announced: func() *string { a := AnnouncedAhead; return &a }()},
	}
	cal, eras, _ := eraFixture()
	scribe := permissions.RequestViewer(int(campaigns.RoleScribe), "u-scribe")
	owner := permissions.RequestViewer(int(campaigns.RoleOwner), "u-owner")
	ahead := AnnouncedAhead

	tests := []struct {
		name    string
		v       permissions.Viewer
		id      string
		input   UpdateEventInput
		delete  bool
		wantErr int // 0: success
	}{
		{"scribe clears the named players", scribe, "ev-rules", UpdateEventInput{VisibilityRules: patch.Null[string]()}, false, 403},
		{"scribe changes the named players", scribe, "ev-rules", UpdateEventInput{VisibilityRules: patch.Of(`{"allowed_users":["u-scribe"]}`)}, false, 403},
		{"scribe resends the named players", scribe, "ev-rules", UpdateEventInput{VisibilityRules: patch.Of(rules)}, false, 0},
		{"scribe changes announced", scribe, "ev-rules", UpdateEventInput{Announced: patch.Of(ahead)}, false, 403},
		{"scribe renames", scribe, "ev-rules", UpdateEventInput{Name: patch.Of("Council II")}, false, 0},
		{"scribe edits a not yet announced event", scribe, "ev-future", UpdateEventInput{Name: patch.Of("x")}, false, 404},
		{"scribe edits an event in a secret era", scribe, "ev-secret", UpdateEventInput{Name: patch.Of("x")}, false, 404},
		{"scribe deletes a not yet announced event", scribe, "ev-future", UpdateEventInput{}, true, 404},
		{"owner clears the named players", owner, "ev-rules", UpdateEventInput{VisibilityRules: patch.Null[string]()}, false, 0},
		{"owner changes announced", owner, "ev-rules", UpdateEventInput{Announced: patch.Of(ahead)}, false, 0},
		{"owner edits a not yet announced event", owner, "ev-future", UpdateEventInput{Name: patch.Of("x")}, false, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			writes := 0
			calRepo := &fakeCalendarRepo{
				getByIDFn:   func(context.Context, string) (*Calendar, error) { c := cal; return &c, nil },
				getMonthsFn: func(context.Context, string) ([]Month, error) { return eraMonths(), nil },
				getErasFn:   func(context.Context, string) ([]Era, error) { return append([]Era(nil), eras...), nil },
			}
			eventRepo := &fakeEventRepo{
				getEventFn: func(_ context.Context, id string) (*Event, error) {
					for _, e := range events {
						if e.ID == id {
							ev := e
							return &ev, nil
						}
					}
					return nil, nil
				},
				updateEventFn: func(context.Context, *Event) error { writes++; return nil },
				deleteEventFn: func(context.Context, string) error { writes++; return nil },
			}
			svc := NewCalendarService(calRepo, eventRepo, &fakeEventKindRepo{}, &fakeWeatherRepo{})
			var err error
			if tt.delete {
				err = svc.DeleteEvent(context.Background(), tt.id, eraCalendarID, eraCampaignID, tt.v)
			} else {
				err = svc.UpdateEvent(context.Background(), tt.id, eraCalendarID, eraCampaignID, tt.input, tt.v)
			}
			if tt.wantErr == 0 {
				if err != nil {
					t.Fatalf("want ok, got %v", err)
				}
				return
			}
			if got := apperror.SafeCode(err); got != tt.wantErr {
				t.Fatalf("code = %d (err %v), want %d", got, err, tt.wantErr)
			}
			if writes > 0 {
				t.Fatal("refused request still wrote")
			}
		})
	}
}
