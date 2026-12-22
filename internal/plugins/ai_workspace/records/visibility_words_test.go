package records

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/widgets/entity_notes"
	"github.com/keyxmakerx/chronicle/internal/widgets/notes"
)

// What a row does to who sees something, or to its name, is on its review
// line, since that line is what the owner says yes to.
func TestPlanStatesWhoSeesIt(t *testing.T) {
	pages := fakeEntities{"the-rusty-anchor": {ID: "inn", CampaignID: camp, Name: "The Rusty Anchor"}}
	note := NoteKind{Svc: &fakeNotes{notes: []notes.Note{{ID: "n", CampaignID: camp, UserID: "owner", Title: "Plot"}}}, Entities: fakeEntities{}}
	pnote := PlayerNoteKind{Svc: &fakePlayerNotes{notes: []entity_notes.Note{
		{ID: "mine", EntityID: "inn", CampaignID: camp, AuthorUserID: "owner", Title: "Prices"},
	}}, Entities: pages}
	pin := PinKind{Svc: &fakeMaps{
		maps: []MapRef{{ID: "m1", CampaignID: camp, Name: "World"}},
		pins: []PinRef{{ID: "p1", Name: "Old Mill", X: 10, Y: 10, DMOnly: true}},
	}, Entities: fakeEntities(map[string]*entities.Entity{})}
	table := TableKind{Svc: &fakeTables{}}
	on := map[string]any{"page": "The Rusty Anchor", "share": "everyone", "rename_to": "Costs"}

	tests := []struct {
		name string
		kind Kind
		r    Record
		want []string
	}{
		{"note reshared", note, rec("note", ActionUpdate, "Plot", map[string]any{"share": "party", "rename_to": "The plot"}, ""),
			[]string{"shares it as party", `renames it to "The plot"`}},
		{"new note shared", note, rec("note", ActionCreate, "New", map[string]any{"share": "party"}, ""), []string{"shares it as party"}},
		{"player note reshared", pnote, rec(KindPlayerNote, ActionUpdate, "Prices", on, ""),
			[]string{"shares it as everyone", `renames it to "Costs"`}},
		{"new player note shared", pnote, rec(KindPlayerNote, ActionCreate, "Rumours", on, ""), []string{"shares it as everyone"}},
		{"pin shown, moved, renamed", pin, rec("pin", ActionUpdate, "Old Mill", map[string]any{"map": "World", "visibility": "everyone", "x": 20, "rename_to": "Mill"}, ""),
			[]string{"shows it to players", "moves it", `renames it to "Mill"`}},
		{"new pin", pin, rec("pin", ActionCreate, "Inn", map[string]any{"map": "World", "x": 1, "y": 1}, ""), []string{"players see it"}},
		{"new hidden pin", pin, rec("pin", ActionCreate, "Lair", map[string]any{"map": "World", "x": 1, "y": 1, "visibility": "dm_only"}, ""), []string{"hidden from players"}},
		{"new table", table, rec("table", ActionCreate, "Loot", nil, "- a"), []string{"everyone sees it"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := tc.kind.Plan(context.Background(), camp, owner, tc.r)
			if p.Error != "" {
				t.Fatal(p.Error)
			}
			for _, w := range tc.want {
				if !strings.Contains(p.Summary, w) {
					t.Errorf("summary %q lacks %q", p.Summary, w)
				}
			}
		})
	}
}
