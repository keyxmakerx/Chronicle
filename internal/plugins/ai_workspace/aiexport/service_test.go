package aiexport

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
	"github.com/keyxmakerx/chronicle/internal/plugins/timeline"
	"github.com/keyxmakerx/chronicle/internal/widgets/notes"
	"github.com/keyxmakerx/chronicle/internal/widgets/relations"
	"github.com/keyxmakerx/chronicle/internal/widgets/tags"
)

// stubEntityLister satisfies EntityLister with canned return values.
// Mirrors the calendar_api_handler_test pattern (interface-fill stubs
// rather than mock-library noise).
type stubEntityLister struct {
	kept  map[string]bool // pages whose layout keeps their text for the Director
	ents  []entities.Entity
	types []entities.EntityType
}

func (s *stubEntityLister) List(_ context.Context, _ string, _ int, _ int, _ string, _ entities.ListOptions) ([]entities.Entity, int, error) {
	return s.ents, len(s.ents), nil
}
func (s *stubEntityLister) GetEntityTypes(_ context.Context, _ string) ([]entities.EntityType, error) {
	return s.types, nil
}

type stubNoteLister struct{ list []notes.Note }

func (s *stubNoteLister) ListByUserAndCampaign(_ context.Context, _, _ string) ([]notes.Note, error) {
	return s.list, nil
}

// stubCalendarLister satisfies CalendarLister with canned return values —
// ListAllEventsForCalendar deliberately ignores its role-bypass warning here
// (a stub has no role to bypass); the renderer's own Safe-mode filter is
// what's under test wherever this stub is used with real event fixtures.
type stubCalendarLister struct {
	cal    *calendar.Calendar
	events []calendar.Event
}

func (s *stubCalendarLister) GetCalendar(_ context.Context, _ string) (*calendar.Calendar, error) {
	return s.cal, nil
}
func (s *stubCalendarLister) ListAllEventsForCalendar(_ context.Context, _, _ string) ([]calendar.Event, error) {
	return s.events, nil
}

type stubSessionLister struct {
	list   []sessions.Session
	full   []sessions.Session
	atts   map[string][]sessions.Attendee
	linked map[string][]sessions.SessionEntity
}

func (s *stubSessionLister) ListSessions(_ context.Context, _ string) ([]sessions.Session, error) {
	return s.list, nil
}

// GetSession answers from full, so a test's list can leave the recap out as
// the real one does.
func (s *stubSessionLister) GetSession(_ context.Context, id string) (*sessions.Session, error) {
	for _, l := range [][]sessions.Session{s.full, s.list} {
		for i := range l {
			if l[i].ID == id {
				return &l[i], nil
			}
		}
	}
	return nil, apperror.NewNotFound("session not found")
}
func (s *stubSessionLister) ListAttendees(_ context.Context, sessID string) ([]sessions.Attendee, error) {
	return s.atts[sessID], nil
}
func (s *stubSessionLister) ListSessionEntities(_ context.Context, sessID string) ([]sessions.SessionEntity, error) {
	return s.linked[sessID], nil
}

type stubTimelineLister struct {
	tls    []timeline.Timeline
	events map[string][]timeline.EventLink
}

func (s *stubTimelineLister) ListTimelines(_ context.Context, _ string, _ permissions.Viewer) ([]timeline.Timeline, error) {
	return s.tls, nil
}
func (s *stubTimelineLister) ListTimelineEvents(_ context.Context, tlID, _ string, _ permissions.Viewer) ([]timeline.EventLink, error) {
	return s.events[tlID], nil
}

type stubRelationLister struct {
	byEntity map[string][]relations.Relation
}

func (s *stubRelationLister) ListByEntity(_ context.Context, _, entityID string) ([]relations.Relation, error) {
	return s.byEntity[entityID], nil
}

type stubTagLister struct {
	byEntity map[string][]tags.Tag
}

func (s *stubTagLister) GetEntityTagsBatch(_ context.Context, _ []string, _ bool) (map[string][]tags.Tag, error) {
	return s.byEntity, nil
}

// TestService_GenerateAllCategories drives the whole orchestrator
// through every category with a minimal dummy campaign. Asserts the
// document contains every section header + the token estimate is
// substituted (not the placeholder string).
func TestService_GenerateAllCategories(t *testing.T) {
	svc := NewService(
		&stubEntityLister{
			ents: []entities.Entity{
				{ID: "e1", Name: "Lyra Vance", EntityTypeID: 1,
					TypeName: "Character", EntryHTML: sp("<p>PC body.</p>")},
			},
			types: []entities.EntityType{
				{ID: 1, Name: "Character", NamePlural: "Characters"},
			},
		},
		&stubNoteLister{list: []notes.Note{
			{ID: "n1", UserID: "owner-1", Title: "Plot Threads", EntryHTML: sp("<p>note body</p>")},
			// Shared with the owner but someone else's writing: never exported.
			{ID: "n2", UserID: "player-9", Title: "Player Secret", IsShared: true, EntryHTML: sp("<p>theirs</p>")},
		}},
		&stubCalendarLister{
			cal: &calendar.Calendar{
				ID: "cal1", Name: "Ashfall Calendar", CurrentYear: 1102, CurrentMonth: 1, CurrentDay: 1,
				Months: []calendar.Month{{Name: "Firstmonth", Days: 30}},
			},
			events: []calendar.Event{
				{ID: "ce1", Name: "The Crowning", Year: 1102, Month: 1, Day: 1, Visibility: "everyone"},
			},
		},
		&stubSessionLister{
			list: []sessions.Session{{ID: "s1", Name: "Session 1",
				Status: sessions.StatusPlanned, Summary: sp("Cross into the maze.")}},
			full: []sessions.Session{{ID: "s1", RecapHTML: sp("<p>The maze closed behind them.</p>")}},
		},
		&stubTimelineLister{
			tls: []timeline.Timeline{{ID: "tl1", Name: "Rise & Fall"}},
			events: map[string][]timeline.EventLink{
				"tl1": {{ID: 1, TimelineID: "tl1", EventName: "Crowning",
					EventYear: 1102, EventMonth: 1, EventDay: 1}},
			},
		},
		&stubRelationLister{byEntity: nil},
		&stubTagLister{byEntity: nil},
	)

	got, err := svc.Generate(context.Background(), "Ashfall", "owner-1", "camp-1", Options{})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	for _, want := range []string{
		"# Ashfall — AI Export",
		"# Entities",
		"# Notes",
		"# Calendar Events",
		"# Sessions",
		"Cross into the maze.",
		"The maze closed behind them.",
		"# Timelines",
		"Privacy mode: safe",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Generate output missing %q. First 500 chars:\n%s", want, got[:min(500, len(got))])
		}
	}
	if strings.Contains(got, "Player Secret") {
		t.Error("exported a note another member wrote")
	}
	if strings.Contains(got, "__TOKEN_COUNT__") {
		t.Errorf("token placeholder not substituted; output starts:\n%s", got[:min(500, len(got))])
	}
}

// TestService_Generate_CategorySubset confirms a non-default
// category selection emits only the chosen sections.
func TestService_Generate_CategorySubset(t *testing.T) {
	svc := NewService(
		&stubEntityLister{
			ents: []entities.Entity{
				{ID: "e1", Name: "Solo", EntityTypeID: 1, TypeName: "Thing",
					EntryHTML: sp("<p>x</p>")},
			},
			types: []entities.EntityType{{ID: 1, Name: "Thing", NamePlural: "Things"}},
		},
		&stubNoteLister{},
		&stubCalendarLister{},
		&stubSessionLister{},
		&stubTimelineLister{},
		&stubRelationLister{},
		&stubTagLister{},
	)
	got, err := svc.Generate(context.Background(), "Ashfall", "owner-1", "camp-1",
		Options{Categories: []Category{CategoryEntities}})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if !strings.Contains(got, "# Entities") {
		t.Errorf("expected # Entities heading:\n%s", got)
	}
	for _, unwanted := range []string{"# Notes", "# Calendar Events", "# Sessions", "# Timelines"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("category subset leaked section %q:\n%s", unwanted, got)
		}
	}
}

// TestService_Generate_MissingCampaignID guards the most obvious
// caller mistake.
func TestService_Generate_MissingCampaignID(t *testing.T) {
	svc := NewService(nil, nil, nil, nil, nil, nil, nil)
	_, err := svc.Generate(context.Background(), "x", "owner-1", "", Options{})
	if err == nil {
		t.Fatal("expected error on empty campaignID")
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (s *stubEntityLister) KeptFromPlayers(context.Context, string, ...*entities.Entity) map[string]bool {
	return s.kept
}
