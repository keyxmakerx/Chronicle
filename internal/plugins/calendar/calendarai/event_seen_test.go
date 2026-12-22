package calendarai

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
)

// An event row says who will see the event and what it is renamed to.
func TestEventKind_PlanStatesWhoSeesIt(t *testing.T) {
	stored := []calendar.Event{{ID: "e1", Name: "Feast", Year: 1492, Month: 1, Day: 5, Visibility: "dm_only"}}
	tests := []struct {
		name   string
		action string
		fields map[string]any
		want   []string
	}{
		{"shown and renamed", ActionUpdate, map[string]any{"visibility": "everyone", "rename_to": "Banquet"},
			[]string{"shows it to players", `renames it to "Banquet"`}},
		{"new, open", ActionCreate, map[string]any{"year": 1492, "month": 1, "day": 6}, []string{"players see it"}},
		{"new, hidden", ActionCreate, map[string]any{"year": 1492, "month": 1, "day": 6, "visibility": "dm_only"}, []string{"hidden from players"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newCal()
			c.stored = append([]calendar.Event(nil), stored...)
			p := EventKind{Svc: c, Tiers: defaultTiers()}.Plan(context.Background(), camp, owner, rec("event", tt.action, "Feast", tt.fields, ""))
			if p.Error != "" {
				t.Fatal(p.Error)
			}
			for _, w := range tt.want {
				if !strings.Contains(p.Summary, w) {
					t.Errorf("summary %q lacks %q", p.Summary, w)
				}
			}
		})
	}
}
