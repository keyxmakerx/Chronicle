package crafting

import (
	"context"
	"reflect"
	"testing"
)

// TestPageDrops pins the Drops panel's read: the page's own list, the other
// lists it can copy or also drop from, and the recipes each of its items
// feeds. Players never read it.
func TestPageDrops(t *testing.T) {
	ctx := context.Background()
	fx := newSpoilFx()
	if _, err := fx.s.PageDrops(ctx, "c", "remnant", player); code(err) != 403 {
		t.Fatalf("player: %v", err)
	}
	if _, err := fx.s.PageDrops(ctx, "c", "nobody", director); code(err) != 404 {
		t.Fatalf("no such page: %v", err)
	}
	got, err := fx.s.PageDrops(ctx, "c", "remnant", director)
	if err != nil {
		t.Fatal(err)
	}
	if got.Page.Name != "Troll Remnant" || got.Drop == nil || got.Drop.Also != "troll" || got.Drop.AlsoName != "Troll" {
		t.Fatalf("own list: %+v", got.Drop)
	}
	var others []string
	for _, o := range got.Others {
		others = append(others, o.Page)
	}
	if !reflect.DeepEqual(others, []string{"The Weeping Shrine", "Troll"}) {
		t.Errorf("others %v", others)
	}
	// Bloodmoss comes through the troll's list and the healing potion asks
	// for it; the secret item feeds nothing.
	if !reflect.DeepEqual(got.UsedIn["moss"], []string{"Healing potion"}) || len(got.UsedIn["secret"]) != 0 {
		t.Errorf("used in %v", got.UsedIn)
	}
	if len(got.Items) == 0 || len(got.Tiers) != 3 {
		t.Errorf("pickers: %d items, tiers %v", len(got.Items), got.Tiers)
	}
	// A page with no list reads as none, ready for a first line.
	got, err = fx.s.PageDrops(ctx, "c", "goblin", director)
	if err != nil || got.Drop != nil || len(got.Others) != 3 || len(got.UsedIn) != 0 {
		t.Fatalf("no list: %+v, %v", got, err)
	}
}
