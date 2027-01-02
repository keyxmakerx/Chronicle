package dmscreen

import (
	"context"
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

// levelUpOfferedView is the same party with a night open for Mira and Wren
// (both to level 4): Tarn and the newcomer are not offered anything.
func levelUpOfferedView() *View {
	heroes := []HeroView{
		{ID: "h1", Name: "Mira Quill", Level: "3", PlayerUserID: "p1", PlayerName: "Pat"},
		{ID: "h2", Name: "Tarn Vey", Level: "4"},
		{ID: "h3", Name: "Wren Ashby", Level: "3", PlayerUserID: "p2", PlayerName: "Sam"},
		{ID: "h4", Name: "Odd Newcomer"},
	}
	heroes = markOffered(heroes, []LevelUpItem{{ID: "lu-1", EntityID: "h1", To: 4}, {ID: "lu-3", EntityID: "h3", To: 4}})
	lu := buildLevelUpView(heroes, true, false)
	heroes = markReady(heroes, lu.Target)
	return &View{CampaignID: "c1", Party: heroes, LevelUp: lu}
}

func TestPanel_LevelUp_OfferedHeroes(t *testing.T) {
	out := render(t, levelUpOfferedView())
	for _, want := range []string{
		"Level 4 offered",
		"Level-up night is open for 2 heroes.",
		"Take it back",
		`data-lu-withdraw-url="/campaigns/c1/dm-screen/level-ups/lu-1/withdraw"`,
		`data-lu-withdraw-url="/campaigns/c1/dm-screen/level-ups/lu-3/withdraw"`,
		", offered level 4",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("panel is missing %q", want)
		}
	}
	if strings.Count(out, "Take it back") != 2 {
		t.Errorf("only the two offered heroes can be taken back, got %d", strings.Count(out, "Take it back"))
	}
	if strings.Contains(out, "Ready for level") || strings.Contains(out, "ready for level") {
		t.Error("an offered hero, and Tarn who is already at the offered level, must not read as ready")
	}
	// Offered heroes start unticked in the fold, and so does Tarn, already at
	// the level the open night offers.
	for id, ticked := range map[string]bool{"h1": false, "h3": false, "h2": false} {
		box := out[strings.Index(out, `data-lu-hero="`+id+`"`):]
		box = box[:strings.Index(box, ">")]
		if strings.Contains(box, "checked") != ticked {
			t.Errorf("hero %s ticked = %v, want %v: %s", id, !ticked, ticked, box)
		}
	}
}

func TestPanel_LevelUp_NoOfferNoTakeItBack(t *testing.T) {
	out := render(t, levelUpPanelView(true))
	for _, bad := range []string{"Take it back", "offered", "Level-up night is open"} {
		if strings.Contains(out, bad) {
			t.Errorf("no night is open, but the panel says %q", bad)
		}
	}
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
	// The picker is a listbox the script fills from the fold's model, which
	// names each player once, by their hero; there is no native select.
	if strings.Contains(out, "<select") {
		t.Error("the audience is a native select again")
	}
	for _, want := range []string{
		`aria-haspopup="listbox"`, `role="listbox"`, `data-lu-pickval`,
		`&#34;players&#34;:[{&#34;id&#34;:&#34;p1&#34;,&#34;name&#34;:&#34;Mira Quill&#34;},{&#34;id&#34;:&#34;p2&#34;,&#34;name&#34;:&#34;Wren Ashby&#34;}]`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("panel is missing %q", want)
		}
	}
	if strings.Count(out, "&#34;id&#34;:&#34;p1&#34;") != 1 || strings.Count(out, "&#34;id&#34;:&#34;p2&#34;") != 1 {
		t.Error("a player is listed more than once")
	}
}

// With player groups wired the picker ends in "New group..." and "Edit
// groups", the fold carries the groups and the address to change them, and
// the editor is drawn shut. Without them none of that is drawn.
func TestPanel_LevelUp_GroupControls(t *testing.T) {
	v := levelUpPanelView(true)
	v.LevelUp.GroupsOn = true
	v.LevelUp.Groups = []LevelUpGroup{{ID: "g1", Name: "The Salt Crew", UserIDs: []string{"p1", "p2"}}}
	out := render(t, v)
	for _, want := range []string{
		"New group&#8230;", "Edit groups", "Save group", `data-groups-url="/campaigns/c1/player-groups"`,
		`data-lu-gm role="group" aria-label="Player groups" hidden`,
		`&#34;groups&#34;:[{&#34;id&#34;:&#34;g1&#34;,&#34;name&#34;:&#34;The Salt Crew&#34;,&#34;userIds&#34;:[&#34;p1&#34;,&#34;p2&#34;]}]`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("panel is missing %q", want)
		}
	}
	plain := render(t, levelUpPanelView(true))
	for _, bad := range []string{"New group", "Edit groups", "data-groups-url", "data-lu-gm"} {
		if strings.Contains(plain, bad) {
			t.Errorf("a campaign with no groups wired draws %q", bad)
		}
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
		"remove": luRemoveJS, "start": luStartJS, "touch": luTouchJS, "setup": luSetupJS, "take it back": luTakeBackJS,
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

func waitingRow() LevelUpWaitingView {
	return LevelUpWaitingView{ID: "lu-1", HeroID: "h3", HeroName: "Wren Ashby", To: 4,
		Chose: []string{"Thunderhead", "+1 Reason"}, Extras: []string{"Stormglass Charm"}}
}

func TestPanel_WaitingLevelUps(t *testing.T) {
	out := render(t, &View{CampaignID: "c1", LevelUpPicks: []LevelUpWaitingView{waitingRow()}})
	for _, want := range []string{
		"Waiting for you",
		"Wren Ashby chose Thunderhead and +1 Reason for level 4, and took the extra Stormglass Charm",
		`data-url="/campaigns/c1/dm-screen/level-ups/lu-1/allow"`,
		`data-url="/campaigns/c1/dm-screen/level-ups/lu-1/change"`,
		`>Allow</button>`, `>Change</button>`,
		`maxlength="300"`, `data-dms-lu-note`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("panel is missing %q", want)
		}
	}
	// The note field starts folded away: Change reveals it.
	i := strings.Index(out, "data-dms-lu-note")
	if tag := out[strings.LastIndex(out[:i], "<"):i]; !strings.Contains(out[i:i+200], "hidden") && !strings.Contains(tag, "hidden") {
		t.Error("the note field must start hidden")
	}
	// Change is the quiet word, never a bordered button.
	j := strings.Index(out, `>Change</button>`)
	btn := out[strings.LastIndex(out[:j], "<button"):j]
	if !strings.Contains(btn, "dms-quiet") {
		t.Errorf("Change is not a quiet word: %s", btn)
	}
}

func TestPanel_WaitingBlockShowsForEitherList(t *testing.T) {
	req := &RequestsView{Items: []RequestView{{Kind: RequestMove, ID: 9, Text: "Bren: move a potion"}}}
	tests := []struct {
		name         string
		v            View
		block        bool
		levelUp, req bool
	}{
		{"nothing waiting", View{CampaignID: "c1"}, false, false, false},
		{"only level-ups", View{CampaignID: "c1", LevelUpPicks: []LevelUpWaitingView{waitingRow()}}, true, true, false},
		{"only requests", View{CampaignID: "c1", Requests: req}, true, false, true},
		{"both", View{CampaignID: "c1", Requests: req, LevelUpPicks: []LevelUpWaitingView{waitingRow()}}, true, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := render(t, &tt.v)
			if got := strings.Contains(out, "data-dms-waiting"); got != tt.block {
				t.Errorf("block shown = %v, want %v", got, tt.block)
			}
			if got := strings.Contains(out, "Wren Ashby chose"); got != tt.levelUp {
				t.Errorf("level-up row shown = %v, want %v", got, tt.levelUp)
			}
			if got := strings.Contains(out, "Bren: move a potion"); got != tt.req {
				t.Errorf("request row shown = %v, want %v", got, tt.req)
			}
		})
	}
}

func TestPanel_WaitingLevelUpTextIsEscaped(t *testing.T) {
	w := waitingRow()
	w.HeroName = `<img src=x onerror=alert(1)>`
	w.Chose = []string{`"><script>boom()</script>`}
	out := render(t, &View{CampaignID: "c1", LevelUpPicks: []LevelUpWaitingView{w}})
	if strings.Contains(out, "<img src=x") || strings.Contains(out, "<script>boom") {
		t.Error("a hero's or pick's name reached the page unescaped")
	}
}

func TestPanel_WhatWasTakenIsAQuietLineOnTheHeroRow(t *testing.T) {
	v := levelUpPanelView(true)
	v.Party[2].Took = []string{"Stormglass Charm", "<b>Boon</b>"}
	out := render(t, v)
	if !strings.Contains(out, "Took: Stormglass Charm, &lt;b&gt;Boon&lt;/b&gt;") {
		t.Error("the hero row does not say what was taken, escaped")
	}
	if n := strings.Count(out, "Took:"); n != 1 {
		t.Errorf("Took line drawn %d times, want only the hero that took something", n)
	}
}

func TestPlayersScreenNeverShowsWaitingLevelUps(t *testing.T) {
	var buf strings.Builder
	if err := PlayerPanel(&PlayerView{CampaignID: "c1"}).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"Waiting for you", "Allow", "level-ups"} {
		if strings.Contains(buf.String(), s) {
			t.Errorf("the players' screen says %q", s)
		}
	}
}

func TestWaitingLevelUpHandlers_AreSwapSafe(t *testing.T) {
	for name, js := range map[string]string{
		"allow": luAllowJS, "change": luChangeJS, "send": luChangeSendJS, "cancel": luChangeCancelJS, "keys": luChangeKeyJS,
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
