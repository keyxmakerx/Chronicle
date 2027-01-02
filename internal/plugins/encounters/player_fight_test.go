package encounters

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type brokenScenes struct{ *fakeScenes }

func (brokenScenes) PlayerCanView(context.Context, string, string, string) (bool, error) {
	return true, errors.New("down")
}

// fightRig stores run as the campaign's fight and reads it back as a player.
func fightRig(t *testing.T, run *Run, broken bool) (*PlayerFight, error) {
	t.Helper()
	pages := newFakePages()
	scenes := newFakeScenes(pages)
	scenes.hidden = map[string]bool{"secret": true}
	repo := newMemRunRepo()
	if run != nil {
		raw, err := json.Marshal(run)
		if err != nil {
			t.Fatal(err)
		}
		repo.rows["c1"] = RunRow{Data: raw, Version: 1}
	}
	runs := NewRunService(repo, nil, pages)
	var dir SceneDirectory = scenes
	if broken {
		dir = brokenScenes{scenes}
	}
	runs.(*runService).SetShowing(dir, &memShown{}, &fakePub{})
	return runs.PlayerFight(context.Background(), "c1", player)
}

// secretRun is a fight holding one of everything a player must never learn.
func secretRun() *Run {
	line := func(id, kind, name, page string, init int) RunLine {
		return RunLine{ID: id, Kind: kind, Name: name, EntityID: page, Init: intp(init), HP: []*int{intp(7777)}, Conds: []string{}}
	}
	lurker := line("l-hidden", LineCreature, "SECRET-LURKER", "gob", 18)
	lurker.Hidden = true
	wait := line("l-wait", LineCreature, "SECRET-LATECOMER", "hob", 30)
	wait.Waiting = true
	boss := line("l-boss", LineCreature, "SECRET-ROWNAME", "secret", 12)
	boss.Conds = []string{"SECRET-COND"}
	boss.Group, boss.VillainMax, boss.Squad, boss.Pool = "B", 3, true, intp(6666)
	boss.HP = []*int{intp(7777), nil, nil}
	return &Run{
		EncounterID: "SECRET-ENCOUNTER", Name: "SECRET-FIGHTNAME", Round: 3, Turn: "l-boss", HiddenMarked: true,
		Director: intp(5555), DirectorLabel: "SECRET-MALICE", Party: intp(4), PartyLabel: "Hero tokens",
		Lines: []RunLine{
			line("h-hero1", LineHero, "Ash", "hero1", 20),
			lurker, wait, boss,
			line("l-hob", LineCreature, "Hob", "hob", 5),
			line("l-nopage", LineCreature, "SECRET-TYPED", "", 2),
		},
	}
}

func TestPlayerFight_Filter(t *testing.T) {
	names := func(f *PlayerFight) string {
		var out []string
		for _, l := range f.Lines {
			s := l.Name
			if l.Now {
				s += "*"
			}
			if l.Done {
				s += "+"
			}
			out = append(out, s)
		}
		return strings.Join(out, ", ")
	}
	sides := func(side string, acted ...string) func(*Run) {
		return func(r *Run) {
			r.Turns, r.Turn, r.Side = TurnsSides, "", side
			for i := range r.Lines {
				for _, id := range acted {
					if r.Lines[i].ID == id {
						r.Lines[i].Acted = true
					}
				}
			}
		}
	}
	cases := []struct {
		name   string
		edit   func(*Run)
		broken bool
		want   string
	}{
		{"initiative order, unreadable and typed foes unnamed", func(*Run) {}, false,
			"Ash+, Foe 1*, Hobgoblin Soldier, Foe 3"},
		{"a hidden line's turn says only that", func(r *Run) { r.Turn = "l-hidden" }, false,
			"Ash+, Someone unseen*, Foe 1, Hobgoblin Soldier, Foe 3"},
		{"as listed before the first turn", func(r *Run) { r.Turn = "" }, false,
			"Ash, Foe 1, Hobgoblin Soldier, Foe 3"},
		{"a failed lookup gives the generic names", func(*Run) {}, true,
			"A hero+, Foe 1*, Foe 2, Foe 3"},
		{"a single foe is not numbered", func(r *Run) { r.Lines = r.Lines[:4] }, false,
			"Ash+, A foe*"},
		{"sides: heroes first, done from the marks", sides(SideHeroes, "l-boss"), false,
			"Ash, Foe 1+, Hobgoblin Soldier, Foe 3"},
		{"sides: only an unseen foe left to pick", sides(SideEnemies, "l-boss", "l-hob", "l-nopage"), false,
			"Ash, Foe 1+, Hobgoblin Soldier+, Foe 3+, Someone unseen*"},
		{"an unmarked fight shows no creatures", func(r *Run) { r.HiddenMarked = false }, false,
			"Ash+, Someone unseen*"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			run := secretRun()
			tt.edit(run)
			got, err := fightRig(t, run, tt.broken)
			if err != nil || got == nil {
				t.Fatalf("PlayerFight = %v, %v", got, err)
			}
			if names(got) != tt.want {
				t.Errorf("lines = %q, want %q", names(got), tt.want)
			}
			raw, _ := json.Marshal(got)
			for _, banned := range []string{"SECRET", "7777", "6666", "5555", "traitor", "The chief", "War Chief",
				`"hp"`, `"init"`, `"conds"`, `"group"`, `"max"`, `"director`, `"villain`, `"name":"SECRET`, "encounterId", "l-boss", "l-hidden", `"entityId":"secret"`, `"entityId":"gob"`} {
				if strings.Contains(string(raw), banned) {
					t.Errorf("the player's fight holds %q: %s", banned, raw)
				}
			}
			if got.Pool == nil || *got.Pool != 4 || got.PoolLabel != "Hero tokens" {
				t.Errorf("the heroes' pool = %v %q", got.Pool, got.PoolLabel)
			}
			if tt.broken && strings.Contains(string(raw), "entityId") {
				t.Errorf("a page was linked without a check: %s", raw)
			}
		})
	}
}

func TestPlayerFight_Nil(t *testing.T) {
	scene := secretRun()
	scene.Kind = KindScene
	for name, run := range map[string]*Run{"no fight": nil, "a scene": scene} {
		t.Run(name, func(t *testing.T) {
			got, err := fightRig(t, run, false)
			if err != nil || got != nil {
				t.Errorf("PlayerFight = %v, %v; want nothing", got, err)
			}
		})
	}
	runs, _, _, _ := newRunTest(t)
	if _, err := runs.PlayerFight(context.Background(), "c1", Viewer{}); statusOf(err) != 403 {
		t.Errorf("a stranger: %v", err)
	}
}

// A practice is its own document; the players' read never sees it.
func TestPlayerFight_NotAPractice(t *testing.T) {
	enc, _, pages := newTestService()
	in := ramparts()
	in.Ready = true
	e, err := enc.Create(context.Background(), "c1", "page1", dm, in)
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRunRepo()
	runs := NewRunService(repo, enc, pages)
	if _, err := runs.Start(context.Background(), "c1", dm, RunStart{EncounterID: e.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := runs.End(context.Background(), "c1", dm); err != nil {
		t.Fatal(err)
	}
	if got, err := runs.PlayerFight(context.Background(), "c1", player); err != nil || got != nil {
		t.Errorf("after the end = %v, %v", got, err)
	}
}

func TestPlayerFight_HiddenComesFromTheEncounter(t *testing.T) {
	enc, _, pages := newTestService()
	in := ramparts()
	in.Ready = true
	in.Creatures[0].Start = StartHidden
	e, err := enc.Create(context.Background(), "c1", "page1", dm, in)
	if err != nil {
		t.Fatal(err)
	}
	runs := NewRunService(newMemRunRepo(), enc, pages)
	view, err := runs.Start(context.Background(), "c1", dm, RunStart{EncounterID: e.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, claim := range []bool{false, true} {
		r := *view.Run
		r.Lines = append([]RunLine{}, r.Lines...)
		r.HiddenMarked = claim
		for i := range r.Lines {
			r.Lines[i].Hidden = claim
		}
		view, err = runs.Save(context.Background(), "c1", dm, RunSave{Version: view.Version, Run: &r})
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range view.Run.Lines {
			if l.Hidden != (l.ID == "r1") {
				t.Errorf("a save changed Hidden on %s", l.ID)
			}
		}
		if !view.Run.HiddenMarked {
			t.Error("a save dropped the mark")
		}
	}
}
