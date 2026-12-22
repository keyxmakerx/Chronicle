package homebrew

import (
	"context"
	"testing"
)

func TestSetAside(t *testing.T) {
	ctx := context.Background()
	rule := func(card string) Rule {
		return Rule{When: When{Event: "rest", Args: raw(`{"card":"` + card + `"}`)}, Timing: TimingNow, Then: []Do{{Action: "boom", Args: raw(`{}`)}}}
	}

	t.Run("makes an off recipe a save cannot clear, and adds to it later", func(t *testing.T) {
		rg := newRunRig(t)
		first, err := rg.svc.SetAside(ctx, camp, dm, "aside", "Needs fixing", []Rule{rule("a")})
		if err != nil || !first.Doc.Off || first.Doc.Marker != "aside" || len(first.Doc.Rules) != 1 {
			t.Fatalf("%+v %v", first, err)
		}
		again, err := rg.svc.SetAside(ctx, camp, dm, "aside", "Needs fixing", []Rule{rule("b")})
		if err != nil || again.ID != first.ID || len(again.Doc.Rules) != 2 {
			t.Fatalf("a second rule joins the same recipe: %+v %v", again, err)
		}
	})
	t.Run("the same rule twice is kept once", func(t *testing.T) {
		rg := newRunRig(t)
		for i := 0; i < 2; i++ {
			if _, err := rg.svc.SetAside(ctx, camp, dm, "aside", "Needs fixing", []Rule{rule("a")}); err != nil {
				t.Fatal(err)
			}
		}
		list, _ := rg.svc.List(ctx, camp, dm)
		if len(list) != 1 || list[0].Rules != 1 {
			t.Fatalf("%+v", list)
		}
	})
	t.Run("never adds to a recipe a Director switched on", func(t *testing.T) {
		rg := newRunRig(t)
		first, err := rg.svc.SetAside(ctx, camp, dm, "aside", "Needs fixing", []Rule{rule("a")})
		if err != nil {
			t.Fatal(err)
		}
		// Any save through the Workshop switches the recipe on.
		on, err := rg.svc.Update(ctx, camp, first.ID, dm, RecipeInput{Name: first.Name, Doc: Doc{Rules: first.Doc.Rules}, Version: first.Version})
		if err != nil || on.Doc.Off {
			t.Fatalf("%+v %v", on, err)
		}
		got, err := rg.svc.SetAside(ctx, camp, dm, "aside", "Needs fixing", []Rule{rule("b")})
		if err != nil || got.ID == first.ID || !got.Doc.Off || len(got.Doc.Rules) != 1 {
			t.Fatalf("a rule that no longer checks out joined a live recipe: %+v %v", got, err)
		}
		if live, _ := rg.svc.Get(ctx, camp, first.ID, dm); len(live.Doc.Rules) != 1 {
			t.Fatalf("the live recipe changed: %+v", live.Doc.Rules)
		}
	})
	t.Run("a taken name is numbered, and only a Director may", func(t *testing.T) {
		rg := newRunRig(t)
		rg.save(t, "Needs fixing", nil, rule("x"))
		got, err := rg.svc.SetAside(ctx, camp, dm, "aside", "Needs fixing", []Rule{rule("a")})
		if err != nil || got.Name != "Needs fixing (2)" {
			t.Fatalf("%+v %v", got, err)
		}
		if _, err := rg.svc.SetAside(ctx, camp, Viewer{UserID: "jo-1"}, "aside", "Needs fixing", []Rule{rule("a")}); codeOf(err) != 403 {
			t.Fatalf("err %v", err)
		}
	})
}
