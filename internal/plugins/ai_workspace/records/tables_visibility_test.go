package records

import (
	"context"
	"strings"
	"testing"
)

func TestTableKind_Visibility(t *testing.T) {
	scribe := Actor{UserID: "sc", Role: 2}
	cases := []struct {
		name    string
		actor   Actor
		action  string
		fields  map[string]any
		body    string
		wantErr string
		wantVis string
	}{
		{"owner hides a table", owner, ActionUpdate, map[string]any{"visibility": "dm_only"}, "", "", "dm_only"},
		{"private is dm_only", owner, ActionUpdate, map[string]any{"visibility": "private"}, "", "", "dm_only"},
		{"public shows it again", owner, ActionUpdate, map[string]any{"visibility": "everyone"}, "", "", ""},
		{"absent key keeps it", owner, ActionUpdate, nil, "- New", "", "dm_only"},
		{"scribe refused", scribe, ActionUpdate, map[string]any{"visibility": "dm_only"}, "", "only the owner or a co-DM", "dm_only"},
		{"player refused", player, ActionUpdate, map[string]any{"visibility": "dm_only"}, "", "only the owner or a co-DM", "dm_only"},
		{"bad value", owner, ActionUpdate, map[string]any{"visibility": "friends"}, "", "visibility is everyone or dm_only", "dm_only"},
		{"created hidden", owner, ActionCreate, map[string]any{"visibility": "dm_only"}, "- a", "", "dm_only"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ft := &fakeTables{doc: TableDoc{Tables: []Table{{ID: "loot", Name: "Loot", Visibility: "dm_only", Entries: []Entry{{Name: "Coin", Weight: 1}}}}}}
			k := TableKind{Svc: ft}
			name := "Loot"
			if c.action == ActionCreate {
				name = "Fresh"
			}
			r := rec("table", c.action, name, c.fields, c.body)
			p := k.Plan(context.Background(), camp, c.actor, r)
			err := k.Apply(context.Background(), camp, c.actor, r)
			if c.wantErr != "" {
				if !strings.Contains(p.Error, c.wantErr) || err == nil {
					t.Fatalf("plan %q, apply %v; want refusal %q", p.Error, err, c.wantErr)
				}
				if ft.doc.Tables[0].Visibility != "dm_only" || len(ft.doc.Tables) != 1 {
					t.Fatalf("a refused row changed the tables: %+v", ft.doc)
				}
				return
			}
			if p.Error != "" || err != nil {
				t.Fatalf("plan %q, apply %v", p.Error, err)
			}
			got := ft.doc.Tables[len(ft.doc.Tables)-1].Visibility
			if c.action == ActionUpdate {
				got = ft.doc.Tables[0].Visibility
			}
			if got != c.wantVis {
				t.Errorf("stored visibility %q, want %q", got, c.wantVis)
			}
		})
	}
}
