package history

import (
	"strings"
	"testing"
)

func cols(names ...string) []column {
	out := make([]column, 0, len(names))
	for _, n := range names {
		nullable := strings.HasSuffix(n, "?")
		out = append(out, column{Name: strings.TrimSuffix(n, "?"), Nullable: nullable})
	}
	return out
}

// The plan saves campaign tables and their children to any depth, leaves the
// excluded ones and anything hanging off them, marks people's own writing as
// kept, skips generated columns, and orders parents before children.
func TestBuildPlan(t *testing.T) {
	info := schemaInfo{
		Columns: map[string][]column{
			"campaigns":        cols("id", "name"),
			"entities":         cols("id", "campaign_id", "name"),
			"entity_relations": cols("id", "source_id", "target_id"),
			"relation_tags":    cols("id", "relation_id"),
			"sessions":         cols("id", "campaign_id"),
			"session_rsvps":    cols("id", "session_id"),
			"notes":            cols("id", "campaign_id"),
			"note_versions":    cols("id", "note_id"),
			"note_blocks":      cols("id", "note_id"),
			"orphan":           cols("id"),
			"pins":             cols("id", "entity_id", "session_id?"),
		},
		Keys: []foreignKey{
			{Table: "entity_relations", Column: "source_id", RefTable: "entities", RefColumn: "id"},
			{Table: "entity_relations", Column: "target_id", RefTable: "entities", RefColumn: "id"},
			{Table: "relation_tags", Column: "relation_id", RefTable: "entity_relations", RefColumn: "id"},
			{Table: "session_rsvps", Column: "session_id", RefTable: "sessions", RefColumn: "id"},
			{Table: "note_versions", Column: "note_id", RefTable: "notes", RefColumn: "id"},
			{Table: "note_blocks", Column: "note_id", RefTable: "notes", RefColumn: "id"},
			{Table: "pins", Column: "entity_id", RefTable: "entities", RefColumn: "id"},
			{Table: "pins", Column: "session_id", RefTable: "sessions", RefColumn: "id"},
		},
	}
	info.Columns["entities"] = append(info.Columns["entities"], column{Name: "search_text", Generated: true})

	plan := buildPlan(info)
	got := map[string]tablePlan{}
	order := map[string]int{}
	for i, tp := range plan.Tables {
		got[tp.Name] = tp
		order[tp.Name] = i
	}

	for _, want := range []string{"entities", "entity_relations", "relation_tags", "notes", "note_blocks", "pins"} {
		if _, ok := got[want]; !ok {
			t.Errorf("%s should be saved; plan has %v", want, keys(got))
		}
	}
	// sessions is excluded, so a required link to it blocks session_rsvps;
	// note_versions is excluded by name; orphan has no way to a campaign.
	for _, not := range []string{"campaigns", "sessions", "session_rsvps", "note_versions", "orphan"} {
		if _, ok := got[not]; ok {
			t.Errorf("%s should not be saved", not)
		}
	}
	if !got["notes"].Kept || !got["note_blocks"].Kept {
		t.Errorf("notes and rows that need a note should be kept as they are: %+v %+v", got["notes"], got["note_blocks"])
	}
	if got["entities"].Kept || got["pins"].Kept {
		t.Error("entities and pins should be put back")
	}
	for _, c := range got["entities"].Columns {
		if c == "search_text" {
			t.Error("a generated column cannot be inserted and must not be saved")
		}
	}
	if order["entities"] > order["entity_relations"] || order["entity_relations"] > order["relation_tags"] {
		t.Errorf("parents must come before children: %v", order)
	}
	rel := got["entity_relations"]
	if rel.Args != 2 || !strings.Contains(rel.Where, " OR ") || rel.Depth != 1 {
		t.Errorf("a two-parent child is found through either parent: %+v", rel)
	}
	if tg := got["relation_tags"]; tg.Depth != 2 || tg.Args != 2 {
		t.Errorf("a grandchild is found through its parent's condition: %+v", tg)
	}
	if p := got["pins"]; p.Args != 1 {
		t.Errorf("an optional link to an excluded table is not followed: %+v", p)
	}
}

func keys(m map[string]tablePlan) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
