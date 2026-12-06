package armory

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func shareRow(v *MapShareView, id string) *MapShareRow {
	for i := range v.Rows {
		if v.Rows[i].CharacterID == id {
			return &v.Rows[i]
		}
	}
	return nil
}

// The list holds the characters a player claimed, ticked for those holding
// the map; a tick gives the "Map: <name>" item, a repeat tick gives nothing
// more, and unticking takes the line back and closes the handout to the
// player.
func TestMapShare_TickGivesUntickTakesBack(t *testing.T) {
	g := newGiveFx()
	ctx := context.Background()
	v, err := g.svc.MapShare(ctx, "camp", gm, "m1")
	if err != nil {
		t.Fatal(err)
	}
	if shareRow(v, "c4") != nil || v.Unclaimed == 0 {
		t.Fatalf("an unclaimed character must be left out and counted: %+v", v)
	}
	r := shareRow(v, "c2")
	if r == nil || r.Holds || r.Player != "Robin" {
		t.Fatalf("c2 row %+v", r)
	}

	said, err := g.svc.SetMapShare(ctx, "camp", gm, "m1", "c2", true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(said, "Map: Dungeon") || g.carried("c2", "hm1") != 1 {
		t.Fatalf("said %q, c2 holds %d", said, g.carried("c2", "hm1"))
	}
	if _, err := g.svc.SetMapShare(ctx, "camp", gm, "m1", "c2", true); err != nil {
		t.Fatal(err)
	}
	if g.carried("c2", "hm1") != 1 {
		t.Fatalf("a repeated tick gave again: %d", g.carried("c2", "hm1"))
	}
	if v, _ = g.svc.MapShare(ctx, "camp", gm, "m1"); !shareRow(v, "c2").Holds {
		t.Fatal("c2 should show as holding the map")
	}

	if _, err := g.svc.SetMapShare(ctx, "camp", gm, "m1", "c2", false); err != nil {
		t.Fatal(err)
	}
	if g.carried("c2", "hm1") != 0 {
		t.Fatalf("take back left %d", g.carried("c2", "hm1"))
	}
	for _, u := range g.hand.allowed["hm1"] {
		if u == "u2" {
			t.Fatalf("the player still sees the handout page: %v", g.hand.allowed["hm1"])
		}
	}
	if v, _ = g.svc.MapShare(ctx, "camp", gm, "m1"); shareRow(v, "c2").Holds {
		t.Fatal("c2 should no longer hold the map")
	}
}

func TestMapShare_GiveToEveryone(t *testing.T) {
	g := newGiveFx()
	ctx := context.Background()
	if _, err := g.svc.SetMapShare(ctx, "camp", gm, "m1", "c2", true); err != nil {
		t.Fatal(err)
	}
	if _, err := g.svc.ShareMapWithAll(ctx, "camp", gm, "m1"); err != nil {
		t.Fatal(err)
	}
	v, _ := g.svc.MapShare(ctx, "camp", gm, "m1")
	if v.HoldCount() != len(v.Rows) || len(v.Rows) == 0 {
		t.Fatalf("everyone should hold it: %+v", v.Rows)
	}
	if g.carried("c2", "hm1") != 1 {
		t.Fatalf("someone who had it was given it again: %d", g.carried("c2", "hm1"))
	}
	if g.carried("c4", "hm1") != 0 {
		t.Fatal("an unclaimed character was given the map")
	}
}

func TestMapShare_Refusals(t *testing.T) {
	g := newGiveFx()
	ctx := context.Background()
	if _, err := g.svc.MapShare(ctx, "camp", Actor{"u1", rPlayer}, "m1"); code(err) != http.StatusForbidden {
		t.Fatalf("player: %v", err)
	}
	if _, err := g.svc.MapShare(ctx, "camp", Actor{"sc", rScribe}, "m1"); code(err) != http.StatusForbidden {
		t.Fatalf("scribe: %v", err)
	}
	if _, err := g.svc.MapShare(ctx, "camp", gm, "foreign"); code(err) != http.StatusNotFound {
		t.Fatalf("foreign map: %v", err)
	}
	if _, err := g.svc.SetMapShare(ctx, "camp", Actor{"u1", rPlayer}, "m1", "c1", true); code(err) != http.StatusForbidden {
		t.Fatalf("player tick: %v", err)
	}
	if g.svc.CanShareMaps(Actor{"sc", rScribe}) || !g.svc.CanShareMaps(gm) {
		t.Fatal("only Owner visibility gets the button")
	}
}
