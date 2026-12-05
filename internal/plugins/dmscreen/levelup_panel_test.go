package dmscreen

import (
	"strings"
	"testing"
)

func levelUpPanelView(canSelf bool) *View {
	heroes := []HeroView{
		{ID: "h1", Name: "Mira Quill", Level: "3", PlayerUserID: "p1", PlayerName: "Pat"},
		{ID: "h2", Name: "Tarn Vey", Level: "4"},
		{ID: "h3", Name: "Wren Ashby", Level: "3", PlayerUserID: "p2", PlayerName: "Sam"},
		{ID: "h4", Name: "Odd Newcomer"},
	}
	lu := buildLevelUpView(heroes, canSelf, false)
	heroes = markReady(heroes, lu.Target)
	return &View{CampaignID: "c1", Party: heroes, LevelUp: lu}
}

func TestPanel_LevelUp(t *testing.T) {
	out := render(t, levelUpPanelView(true))
	for _, want := range []string{
		"Level up the party",
		"2 of 4 heroes are ready for level 4.",
		"Ready for level 4",
		"data-dms-lu",
		"/campaigns/c1/dm-screen/level-ups",
		"Level-up night",
		"Tonight&#39;s extras",
		"Check picks before they&#39;re saved",
		"Let players level up on their own",
		"Start level-up night",
		"level not set",
		"Offer it to",
		"Everyone",
		`data-lu-hero="h1"`,
		"data-lu-open-hero",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("panel is missing %q", want)
		}
	}
	// The fold starts shut, and the hero already at the level starts unticked.
	tag := out[strings.Index(out, `class="dms-lu"`):]
	if tag = tag[:strings.Index(tag, ">")]; !strings.Contains(tag, " hidden") {
		t.Errorf("the fold must start hidden: %s", tag)
	}
	tarn := out[strings.Index(out, `data-lu-hero="h2"`):]
	tarn = tarn[:strings.Index(tarn, ">")]
	if strings.Contains(tarn, "checked") {
		t.Errorf("a hero already at the target level must start unticked: %s", tarn)
	}
	mira := out[strings.Index(out, `data-lu-hero="h1"`):]
	mira = mira[:strings.Index(mira, ">")]
	if !strings.Contains(mira, "checked") {
		t.Errorf("a hero below the target level must start ticked: %s", mira)
	}
	// There is no XP field, so nothing may draw one.
	for _, bad := range []string{" XP", "Show all"} {
		if strings.Contains(out, bad) {
			t.Errorf("panel must not contain %q", bad)
		}
	}
}

func TestPanel_LevelUp_Switches(t *testing.T) {
	out := render(t, levelUpPanelView(true))
	check := out[strings.Index(out, "data-lu-check"):]
	check = check[:strings.Index(check, ">")]
	if !strings.Contains(check, "checked") {
		t.Error("check picks defaults on")
	}
	self := out[strings.Index(out, "data-lu-self"):]
	self = self[:strings.Index(self, ">")]
	if strings.Contains(self, "checked") || strings.Contains(self, "disabled") {
		t.Errorf("self-serve defaults off and, for the owner, editable: %s", self)
	}

	co := render(t, levelUpPanelView(false))
	self = co[strings.Index(co, "data-lu-self"):]
	self = self[:strings.Index(self, ">")]
	if !strings.Contains(self, "disabled") {
		t.Error("a co-DM sees the campaign setting but cannot change it")
	}
}

func TestPanel_LevelUp_Absent(t *testing.T) {
	tests := []struct {
		name string
		view View
	}{
		{"no heroes", View{CampaignID: "c1", LevelUp: nil}},
		{"table unavailable", View{CampaignID: "c1", Party: []HeroView{{ID: "h1", Name: "Mira", Level: "3"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := render(t, &tt.view)
			for _, bad := range []string{"Level up the party", "data-dms-lu", "Ready for level"} {
				if strings.Contains(out, bad) {
					t.Errorf("must not draw %q", bad)
				}
			}
		})
	}
}

func TestPanel_LevelUp_PlayersOfTheAudiencePicker(t *testing.T) {
	out := render(t, levelUpPanelView(true))
	// The extra's row template names each player once, by their hero.
	if strings.Count(out, `value="p1"`) != 1 || strings.Count(out, `value="p2"`) != 1 {
		t.Errorf("audience options wrong:\n%s", out)
	}
}

// Each ticked row can open a "To level" field whose minimum is that hero's
// own level plus one, so Tarn (level 4, ahead of the party's target of 4)
// can go to 5 alone.
func TestPanel_LevelUp_PerHeroTargetField(t *testing.T) {
	out := render(t, levelUpPanelView(true))
	row := func(id string) string {
		i := strings.Index(out, `data-lu-hero="`+id+`"`)
		j := strings.Index(out[i:], "</li>")
		return out[i : i+j]
	}
	for id, min := range map[string]string{"h1": "4", "h2": "5", "h3": "4", "h4": "2"} {
		r := row(id)
		for _, want := range []string{`min="` + min + `"`, `value="` + min + `"`, `max="99"`, "To level", "Set up"} {
			if !strings.Contains(r, want) {
				t.Errorf("row %s is missing %q:\n%s", id, want, r)
			}
		}
	}
	if strings.Contains(out, "data-target=") {
		t.Error("the fold no longer has one fixed target")
	}
}

func TestLevelUpHandlers_AreSwapSafe(t *testing.T) {
	for name, js := range map[string]string{
		"open": luOpenJS, "open hero": luOpenHeroJS, "close": luCloseJS, "add": luAddJS,
		"remove": luRemoveJS, "start": luStartJS, "touch": luTouchJS, "setup": luSetupJS,
	} {
		t.Run(name, func(t *testing.T) {
			if !strings.HasPrefix(js, "(function(") {
				t.Errorf("must start with an IIFE, got %.20q", js)
			}
			if strings.Contains(js, `"`) {
				t.Error("holds a double quote, which would end its attribute")
			}
			if strings.Contains(js, "__templ_") {
				t.Error("references a templ script helper")
			}
		})
	}
}
