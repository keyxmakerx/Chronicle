package aiexport

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
	"github.com/keyxmakerx/chronicle/internal/widgets/relations"
)

// allowPages is a PageFilter that lets exactly the named pages through.
type allowPages map[string]bool

func (a allowPages) FilterViewableEntityIDs(_ context.Context, _ string, ids []string, _ int, _ string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, id := range ids {
		if a[id] {
			out[id] = true
		}
	}
	return out, nil
}

// The player view's export must not name Director-only links, links to pages
// players cannot open, or hidden pages linked from a game night; the
// director's modes still list everything.
func TestService_SafeExport_LinksAndGameNights(t *testing.T) {
	tests := []struct {
		name    string
		privacy PrivacyMode
		want    []string
		notWant []string
	}{
		{"safe", PrivacyModeSafe, []string{"ally of [Open Page](#open-page)", "- [Open Page](#open-page) — *key*"},
			[]string{"Secret Plot", "Hidden Duke", "Director Link"}},
		{"permitted", PrivacyModePermitted, []string{"Secret Plot", "Hidden Duke", "Director Link"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := NewService(
				&stubEntityLister{
					ents: []entities.Entity{
						{ID: "e1", Name: "Lyra", EntityTypeID: 1, TypeName: "Character"},
						{ID: "e2", Name: "Open Page", EntityTypeID: 1, TypeName: "Character"},
					},
					types: []entities.EntityType{{ID: 1, Name: "Character", NamePlural: "Characters"}},
				},
				nil, nil,
				&stubSessionLister{
					list: []sessions.Session{{ID: "s1", Name: "Night One", Status: sessions.StatusPlanned}},
					linked: map[string][]sessions.SessionEntity{"s1": {
						{EntityID: "e2", EntityName: "Open Page", Role: "key"},
						{EntityID: "h1", EntityName: "Hidden Duke", Role: "key"},
					}},
				},
				nil,
				&stubRelationLister{byEntity: map[string][]relations.Relation{"e1": {
					{SourceEntityID: "e1", TargetEntityID: "e2", TargetEntityName: "Open Page", RelationType: "ally of"},
					{SourceEntityID: "e1", TargetEntityID: "h1", TargetEntityName: "Secret Plot", RelationType: "plots with"},
					{SourceEntityID: "e1", TargetEntityID: "e2", TargetEntityName: "Director Link", RelationType: "betrays", DmOnly: true},
				}}},
				nil,
			)
			svc.Pages = allowPages{"e1": true, "e2": true}
			got, err := svc.Generate(context.Background(), "Ashfall", "owner-1", "camp-1",
				Options{Privacy: tt.privacy, Categories: []Category{CategoryEntities, CategorySessions}})
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("export lost %q:\n%s", w, got)
				}
			}
			for _, n := range tt.notWant {
				if strings.Contains(got, n) {
					t.Errorf("export names %q:\n%s", n, got)
				}
			}
		})
	}
}

// A calendar event restricted to chosen players is not part of what players
// see, so the Safe export leaves it out; the director's modes keep it.
func TestRenderCalendarEvents_SafeDropsPerPlayerEvents(t *testing.T) {
	allowed, denied := `{"allowed_users":["p1"]}`, `{"denied_users":["p2"]}`
	cal := &calendar.Calendar{ID: "cal1", Name: "Ashfall", CurrentYear: 1102, CurrentMonth: 1, CurrentDay: 5,
		Months: []calendar.Month{{Name: "Firstmonth", Days: 30}}}
	events := []calendar.Event{
		{ID: "a", Name: "Open Feast", Year: 1102, Month: 1, Day: 1, Visibility: "everyone"},
		{ID: "b", Name: "Chosen Meeting", Year: 1102, Month: 1, Day: 2, Visibility: "everyone", VisibilityRules: &allowed},
		{ID: "c", Name: "Excluded Meeting", Year: 1102, Month: 1, Day: 3, Visibility: "everyone", VisibilityRules: &denied},
	}
	tests := []struct {
		name    string
		privacy PrivacyMode
		want    []string
		notWant []string
	}{
		{"safe", PrivacyModeSafe, []string{"Open Feast"}, []string{"Chosen Meeting", "Excluded Meeting"}},
		{"permitted", PrivacyModePermitted, []string{"Open Feast", "Chosen Meeting", "Excluded Meeting"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := RenderCalendarEvents(context.Background(), cal, events, Options{Privacy: tt.privacy})
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("lost %q:\n%s", w, got)
				}
			}
			for _, n := range tt.notWant {
				if strings.Contains(got, n) {
					t.Errorf("names %q:\n%s", n, got)
				}
			}
		})
	}
}
