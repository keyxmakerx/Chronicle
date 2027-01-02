package mysteries

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
)

var (
	aiDir    = aiplug.Actor{UserID: owner, Role: 3}
	aiPlayer = aiplug.Actor{UserID: "tam", Role: 1, ReadsOwnNotes: true}
)

func (w *world) FindPage(_ context.Context, _, name string) (string, string, bool, error) {
	for id, n := range w.names {
		if aiplug.SameName(n, name) {
			return id, n, true, nil
		}
	}
	return "", "", false, nil
}

func (w *world) Slug(name string) string { return strings.ToLower(name) }

func block(name string, fields map[string]any) aiplug.Record {
	return aiplug.Record{Action: aiplug.ActionCreate, Name: name, Fields: fields}
}

// refused says every one of these blocks is turned down with these words.
func refused(t *testing.T, k aiplug.Kind, blocks map[string]aiplug.Record) {
	t.Helper()
	for want, r := range blocks {
		if p := k.Plan(context.Background(), camp, aiDir, r); !strings.Contains(p.Error, want) {
			t.Errorf("error %q, want %q", p.Error, want)
		}
		if err := k.Apply(context.Background(), camp, aiDir, r); err == nil {
			t.Errorf("applied a block that should say %q", want)
		}
	}
}

func TestDB_AIDraftsAMystery(t *testing.T) {
	r := newRig(t)
	k := NewAI(r.svc, r.w)
	hint := func(page, h string) any { return map[string]any{"page": page, "hint": h} }
	well := block("Who poisoned the well?", map[string]any{"answers": []any{
		map[string]any{"answer": "The miller", "ways": []any{hint("Old abbot", "a stained ladle"), "Ferryman", hint("court letter", "")}},
	}})

	p := k.Plan(r.ctx, camp, aiDir, well)
	for _, want := range []string{"Directors only", `"The miller"`, "Old abbot (a stained ladle)", "Ferryman", "Court letter"} {
		if !strings.Contains(p.Summary, want) {
			t.Errorf("the review leaves out %q: %q", want, p.Summary)
		}
	}
	if p.Error != "" || len(p.Warnings) != 0 {
		t.Errorf("plan = %+v", p)
	}
	before, err := k.Before(r.ctx, camp, aiDir, well)
	r.ok(err)
	r.ok(k.Apply(r.ctx, camp, aiDir, well))
	mark, err := k.Fingerprint(r.ctx, camp, aiDir, *before)
	r.ok(err)
	if r.players() != "" {
		t.Errorf("players read %q before anything was found", r.players())
	}
	if strings.Contains(before.Data+before.Target+before.Name, "miller") {
		t.Error("what Undo keeps holds an answer")
	}
	_, text, err := k.Answer(r.ctx, camp, aiDir, aiplug.Record{})
	r.ok(err)
	if !strings.Contains(text, "- Answer: The miller") || !strings.Contains(text, "Given away by Old abbot: a stained ladle") {
		t.Errorf("lookup = %s", text)
	}
	if _, text, err := k.Answer(r.ctx, camp, aiPlayer, aiplug.Record{}); err == nil || text != "" {
		t.Error("a player's key read the mysteries")
	}

	// The same block again adds nothing; a longer one adds only what is new
	// and leaves the Director's own words and marks alone.
	refused(t, k, map[string]aiplug.Record{
		"on the board already": well,
		"no page called":       block("New", map[string]any{"answers": []any{map[string]any{"answer": "x", "ways": []any{"Nowhere"}}}}),
		"a key it doesn't take": block("New", map[string]any{"answers": []any{
			map[string]any{"answer": "x", "found": true}}}),
		"written twice":               block("New", map[string]any{"answers": []any{"x", "X"}}),
		"needs `name`":                block("", nil),
		"at most 200":                 block(strings.Repeat("a", 201), nil),
		"only the Director removes":   {Action: aiplug.ActionDelete, Name: "Who poisoned the well?"},
		"no mystery called \"Other\"": {Action: aiplug.ActionUpdate, Name: "Other"},
	})
	v, _, err := r.svc.Screen(r.ctx, camp, dir)
	r.ok(err)
	miller := v.Mysteries[0].Answers[0].ID
	r.ok(r.svc.Find(r.ctx, camp, dir, miller, FoundInput{Page: ash, Show: true, Line: "It was the miller", Heading: "The well"}))
	if now, err := k.Fingerprint(r.ctx, camp, aiDir, *before); err != nil || now == mark {
		t.Errorf("a found answer reads as untouched, so Undo would take it away (%v)", err)
	}
	more := block("who poisoned the well?", map[string]any{"answers": []any{"The miller", map[string]any{"answer": "The reeve knew", "ways": []any{"Ferryman"}}}})
	if p := k.Plan(r.ctx, camp, aiDir, more); strings.Contains(p.Summary, "miller") || len(p.Warnings) != 1 {
		t.Errorf("plan = %+v", p)
	}
	before, err = k.Before(r.ctx, camp, aiDir, more)
	r.ok(err)
	r.ok(k.Apply(r.ctx, camp, aiDir, more))
	if a := r.answer(miller); a.Told != "It was the miller" || a.FoundAt == nil || len(a.Ways) != 3 {
		t.Errorf("the found answer changed: %+v", a)
	}
	r.ok(k.Restore(r.ctx, camp, aiDir, *before))
	if v, _, _ := r.svc.Screen(r.ctx, camp, dir); len(v.Mysteries) != 1 || len(v.Mysteries[0].Answers) != 1 {
		t.Errorf("after Undo = %+v", v.Mysteries)
	}

	// Undo of a whole new mystery takes it all off.
	door := block("What is behind the door?", map[string]any{"answers": []any{"A stair"}})
	before, err = k.Before(r.ctx, camp, aiDir, door)
	r.ok(err)
	r.ok(k.Apply(r.ctx, camp, aiDir, door))
	r.ok(k.Restore(r.ctx, camp, aiDir, *before))
	if v, _, _ := r.svc.Screen(r.ctx, camp, dir); len(v.Mysteries) != 1 {
		t.Errorf("%d mysteries after Undo, want 1", len(v.Mysteries))
	}

	// A page the same paste should have made, and didn't, leaves nothing half
	// written.
	half := door
	half.Fields = map[string]any{"answers": []any{map[string]any{"answer": "A stair", "ways": []any{"Ferryman", "Cellar"}}}}
	half.Made = map[string]bool{"cellar": true}
	if p := k.Plan(r.ctx, camp, aiDir, half); p.Error != "" {
		t.Errorf("a page made in the same paste is refused: %s", p.Error)
	}
	if err := k.Apply(r.ctx, camp, aiDir, half); err == nil {
		t.Error("applied with a page missing")
	}
	if v, _, _ := r.svc.Screen(r.ctx, camp, dir); len(v.Mysteries) != 1 {
		t.Error("half a mystery was left on the board")
	}

	r.w.on = false
	refused(t, k, map[string]aiplug.Record{"Mysteries is off": door})
}
