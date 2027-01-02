package worldturn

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

func TestDB_AIPlansAFaction(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	w := &world{names: map[string]string{ash: "Ash Court", briar: "Briar"}, on: true, day: "3 Frost", clocks: map[string]*Clock{}, lines: map[int64]string{}}
	svc := NewService(NewRepository(db), w, clocksOf{w}, w, switchOf{w})
	k := NewAI(svc, w)
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ashen := func() *FactionView {
		t.Helper()
		v, _, err := svc.Screen(ctx, camp, dir)
		ok(err)
		return v.faction(ash)
	}
	plan := block("ash court", map[string]any{"wants": "The crown", "pace": "roll", "moves": []any{
		map[string]any{"does": "Bribe the guard", "news": "The gate stands open."}, "Take the bridge"}})
	p := k.Plan(ctx, camp, aiDir, plan)
	for _, want := range []string{"Add Ash Court to the world turn", `"The crown"`, `"Bribe the guard" (players will read: "The gate stands open.")`, `"Take the bridge" (players hear nothing)`} {
		if !strings.Contains(p.Summary, want) {
			t.Errorf("the review leaves out %q: %q", want, p.Summary)
		}
	}
	if p.Error != "" || len(p.Warnings) != 1 {
		t.Errorf("plan = %+v", p)
	}
	before, err := k.Before(ctx, camp, aiDir, plan)
	ok(err)
	ok(k.Apply(ctx, camp, aiDir, plan))
	if f := ashen(); f.Wants != "The crown" || f.Pace != PaceRoll || len(f.Moves) != 2 || f.Moves[0].News != "The gate stands open." {
		t.Errorf("faction = %+v", f)
	}
	if list, _, _, err := svc.NewsForPlayers(ctx, camp); err != nil || len(list) != 0 {
		t.Errorf("players read %+v before a turn was kept (%v)", list, err)
	}
	_, text, err := k.Answer(ctx, camp, aiDir, aiplug.Record{})
	ok(err)
	if !strings.Contains(text, "- Move 1: Bribe the guard") || !strings.Contains(text, "- Wants: The crown") {
		t.Errorf("lookup = %s", text)
	}
	if _, text, err := k.Answer(ctx, camp, aiPlayer, aiplug.Record{}); err == nil || text != "" {
		t.Error("a player's key read the factions' plans")
	}
	refused(t, k, map[string]aiplug.Record{
		"planned already, so there is": plan,
		"`pace` is":                    block("Briar", map[string]any{"pace": "fast"}),
		"no page called":               block("Nobody", nil),
		"needs `does`":                 block("Briar", map[string]any{"moves": []any{map[string]any{"news": "x"}}}),
		"takes a faction out":          {Action: aiplug.ActionDelete, Name: "Ash Court"},
		"at most 30":                   block("Ash Court", map[string]any{"moves": numbered(29)}),
	})

	// New wants are written only over the ones the owner was shown.
	change := block("Ash Court", map[string]any{"wants": "The throne", "moves": []any{"Crown a child"}})
	p = k.Plan(ctx, camp, aiDir, change)
	if !strings.Contains(p.Summary, `"The throne" in place of "The crown"`) {
		t.Errorf("summary = %q", p.Summary)
	}
	change.Seen = p.Seen
	ok(svc.SaveFaction(ctx, camp, dir, ash, FactionInput{Wants: ptr("Peace")}))
	if err := k.Apply(ctx, camp, aiDir, change); err == nil || ashen().Wants != "Peace" {
		t.Error("the Director's newer words were written over")
	}
	change.Seen = k.Plan(ctx, camp, aiDir, change).Seen
	second, err := k.Before(ctx, camp, aiDir, change)
	ok(err)
	ok(k.Apply(ctx, camp, aiDir, change))
	mark, err := k.Fingerprint(ctx, camp, aiDir, *second)
	ok(err)
	ok(k.Restore(ctx, camp, aiDir, *second))
	if f := ashen(); f.Wants != "Peace" || f.Pace != PaceRoll || len(f.Moves) != 2 {
		t.Errorf("after Undo = %+v", f)
	}
	if now, _ := k.Fingerprint(ctx, camp, aiDir, *second); now == mark {
		t.Error("the fingerprint misses a change")
	}
	ok(k.Restore(ctx, camp, aiDir, *before))
	if ashen() != nil {
		t.Error("Undo left the faction in the world turn")
	}
	w.on = false
	refused(t, k, map[string]aiplug.Record{"World turn is off": plan})
}

func numbered(n int) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = strings.Repeat("a", i+1)
	}
	return out
}
