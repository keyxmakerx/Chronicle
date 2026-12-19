package campaigns

import (
	"testing"
)

func TestHeroStylesNormalise(t *testing.T) {
	cases := []struct {
		name  string
		looks EffectLooks
		ok    bool
	}{
		{"campaign style", EffectLooks{Defaults: map[string]string{"style": "grave"}}, true},
		{"unknown campaign style", EffectLooks{Defaults: map[string]string{"style": "neon"}}, false},
		{"offered styles", EffectLooks{Offered: map[string][]string{"style": {"ember", "void"}}}, true},
		{"no style offered", EffectLooks{Offered: map[string][]string{"style": {}}}, true},
		{"unknown offered style", EffectLooks{Offered: map[string][]string{"style": {"ember", "neon"}}}, false},
		{"offered shapes of several looks", EffectLooks{Offered: map[string][]string{"shape": {"thread", "rune-shell", "chain", "heavy-cleave"}}}, true},
		{"unknown offered shape", EffectLooks{Offered: map[string][]string{"shape": {"thread", "spiral"}}}, false},
		{"every shape offered fits the bound", EffectLooks{Offered: map[string][]string{"shape": {"thread", "hands", "pillar", "iron-ring", "rune-shell", "bone-cage", "sigil", "brand", "chain", "clean-arc", "double-cut", "heavy-cleave"}}}, true},
		{"a look set on an ability", EffectLooks{Abilities: map[string]map[string]string{"Healing Grace": {"style": "wild", "shape": "pillar"}}}, true},
		{"an ability's unknown shape", EffectLooks{Abilities: map[string]map[string]string{"healing grace": {"shape": "spiral"}}}, false},
		{"a condition is still a free slug", EffectLooks{Defaults: map[string]string{"dazed": "anything-new"}}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.looks.Normalise()
			if (err == nil) != tc.ok {
				t.Fatalf("err = %v, want ok=%v", err, tc.ok)
			}
		})
	}
}

func TestEveryAbilityKeyHoldsOnlyAStyle(t *testing.T) {
	out, err := NormaliseAbilityLooks("token_effects", map[string]map[string]string{"*": {"style": "void"}, "Healing Grace": {"shape": "hands", "style": "wild"}}, 80)
	if err != nil {
		t.Fatal(err)
	}
	if out["*"]["style"] != "void" || out["healing grace"]["shape"] != "hands" {
		t.Fatalf("stored form = %v", out)
	}
	for _, bad := range []map[string]string{{"shape": "hands"}, {"dazed": "halo"}, {"style": "neon"}} {
		if _, err := NormaliseAbilityLooks("token_effects", map[string]map[string]string{"*": bad}, 80); err == nil {
			t.Errorf("%v under * was accepted", bad)
		}
	}
}

func TestHeroStyleOffered(t *testing.T) {
	var none *EffectLooks
	if !none.HeroStyleOffered("style", "void") {
		t.Error("a campaign with no looks offers every style")
	}
	l := &EffectLooks{Offered: map[string][]string{"style": {"ember"}, "shape": {}}}
	if !l.HeroStyleOffered("style", "ember") || l.HeroStyleOffered("style", "void") {
		t.Error("offered styles not read")
	}
	if l.HeroStyleOffered("shape", "thread") {
		t.Error("an empty shape list offers none")
	}
	if !(&EffectLooks{Offered: map[string][]string{"style": {"ember"}}}).HeroStyleOffered("shape", "thread") {
		t.Error("an absent shape list offers every shape")
	}
}

func TestCheckHeroStylePicks(t *testing.T) {
	looks := &EffectLooks{Offered: map[string][]string{"style": {"ember", "hallowed"}, "shape": {"thread", "hands"}}}
	kept := map[string]map[string]string{"*": {"style": "void"}, "healing grace": {"shape": "pillar"}}
	cases := []struct {
		name string
		old  map[string]map[string]string
		next map[string]map[string]string
		ok   bool
	}{
		{"an offered style", nil, map[string]map[string]string{"*": {"style": "hallowed"}}, true},
		{"a style not offered", nil, map[string]map[string]string{"*": {"style": "void"}}, false},
		{"an ability's style not offered", nil, map[string]map[string]string{"blessed light": {"style": "grave"}}, false},
		{"an offered shape", nil, map[string]map[string]string{"healing grace": {"shape": "hands"}}, true},
		{"a shape not offered", nil, map[string]map[string]string{"healing grace": {"shape": "pillar"}}, false},
		{"picks kept from before stay", kept, map[string]map[string]string{"*": {"style": "void"}, "healing grace": {"shape": "pillar"}, "blessed light": {"style": "ember"}}, true},
		{"a kept pick moved to another ability is new", kept, map[string]map[string]string{"*": {"style": "void"}, "lightfall": {"shape": "pillar"}}, false},
		{"conditions are not judged here", nil, map[string]map[string]string{"repent!": {"dazed": "halo"}}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckHeroStylePicks(looks, tc.old, tc.next)
			if (err == nil) != tc.ok {
				t.Fatalf("err = %v, want ok=%v", err, tc.ok)
			}
		})
	}
	if err := CheckHeroStylePicks(nil, nil, map[string]map[string]string{"*": {"style": "void"}}); err != nil {
		t.Errorf("a campaign with no looks offers every style: %v", err)
	}
}
