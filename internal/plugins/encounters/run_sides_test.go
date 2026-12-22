package encounters

import (
	"context"
	"testing"
)

// drawSteelRules is the fight block the Draw Steel package declares.
func drawSteelRules() *FightRules {
	return &FightRules{
		Sides:          true,
		Director:       &FightPool{Label: "Malice", AverageOf: "victories", GrowHeroesPlusRound: true},
		Party:          &FightPool{Label: "Hero tokens", StartHeroes: true},
		Stamina:        "stamina",
		Organization:   "organization",
		Squads:         []string{"minion"},
		Villains:       []string{"leader", "solo"},
		VillainActions: 3,
		TwoTurns:       []string{"solo"},
	}
}

// A solo creature has two turns a round: the fight says so from its page, and
// a save keeps the count inside two and Acted true only once both are taken.
func TestRunTwoTurns(t *testing.T) {
	runs, _, pages, id := newRunTest(t)
	pages.fight = drawSteelRules()
	pages.fields = map[string]map[string]string{"gob": {"organization": "Solo"}, "hob": {"organization": "leader"}}
	view, err := runs.Start(context.Background(), "c1", dm, RunStart{EncounterID: id})
	if err != nil {
		t.Fatal(err)
	}
	if !view.Run.Lines[2].Twice || view.Run.Lines[3].Twice || view.Run.Lines[0].Twice {
		t.Fatalf("lines = %+v", view.Run.Lines)
	}
	tests := []struct {
		name      string
		took      int
		acted     bool
		wantTook  int
		wantActed bool
	}{
		{"one of two", 1, false, 1, false},
		{"one of two is not acted", 1, true, 1, false},
		{"both", 2, false, 2, true},
		{"too many", 7, false, 2, true},
		{"an older page says only acted", 0, true, 2, true},
		{"none", 0, false, 0, false},
	}
	version := view.Version
	for _, tt := range tests {
		r := *view.Run
		r.Lines = append([]RunLine{}, r.Lines...)
		r.First, r.Side, r.Last = SideEnemies, SideHeroes, r.Lines[2].ID
		r.Lines[2].Twice, r.Lines[2].Took, r.Lines[2].Acted = false, tt.took, tt.acted
		r.Lines[0].Twice, r.Lines[0].Took = true, 1
		saved, err := runs.Save(context.Background(), "c1", dm, RunSave{Version: version, Run: &r})
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		version = saved.Version
		l := saved.Run.Lines[2]
		if !l.Twice || l.Took != tt.wantTook || l.Acted != tt.wantActed || saved.Run.Last != l.ID {
			t.Errorf("%s: %+v last %q", tt.name, l, saved.Run.Last)
		}
		if h := saved.Run.Lines[0]; h.Twice || h.Took != 0 {
			t.Errorf("%s: a save gave a hero two turns: %+v", tt.name, h)
		}
	}
	r := *view.Run
	r.Last = "nobody"
	if _, err := runs.Save(context.Background(), "c1", dm, RunSave{Version: version, Run: &r}); err == nil {
		t.Error("a last turn naming no line was saved")
	}
}

// startDrawSteel starts the Ramparts fight with Draw Steel's rules: two
// heroes on 3 and 4 Victories, a leader on 80 Stamina and two minions on 5.
func startDrawSteel(t *testing.T) (RunService, *RunView) {
	t.Helper()
	runs, _, pages, id := newRunTest(t)
	pages.fight = drawSteelRules()
	pages.fields = map[string]map[string]string{
		"hero1": {"victories": "3"},
		"hero2": {"victories": "4"},
		"gob":   {"stamina": "80", "organization": "Leader"},
		"hob":   {"stamina": "5", "organization": "minion"},
	}
	view, err := runs.Start(context.Background(), "c1", dm, RunStart{EncounterID: id})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	return runs, view
}

func TestRunStartLaysOutADrawSteelRound(t *testing.T) {
	_, view := startDrawSteel(t)
	r := view.Run
	if r.Turns != TurnsSides || r.First != "" || r.Side != "" {
		t.Fatalf("turns: %+v", r)
	}
	// Malice: the average Victories (3), then round 1's heroes plus round (2+1).
	if r.Director == nil || *r.Director != 6 || r.DirectorLabel != "Malice" || !r.DirectorGrows {
		t.Errorf("director pool: %v %q %v", r.Director, r.DirectorLabel, r.DirectorGrows)
	}
	if r.Party == nil || *r.Party != 2 || r.PartyLabel != "Hero tokens" {
		t.Errorf("party pool: %v %q", r.Party, r.PartyLabel)
	}
	gob, hob, skel := r.Lines[2], r.Lines[3], r.Lines[4]
	if gob.Max == nil || *gob.Max != 80 || gob.VillainMax != 3 || gob.Squad {
		t.Errorf("leader: %+v", gob)
	}
	if hob.Max == nil || *hob.Max != 5 || !hob.Squad || hob.VillainMax != 0 || len(hob.HP) != 2 {
		t.Errorf("minions: %+v", hob)
	}
	if skel.Max != nil || skel.Squad || skel.VillainMax != 0 {
		t.Errorf("a row with no page took numbers: %+v", skel)
	}
}

func TestRunStartWithoutRulesKeepsInitiative(t *testing.T) {
	runs, _, pages, id := newRunTest(t)
	pages.fields = map[string]map[string]string{"gob": {"stamina": "80"}}
	view, err := runs.Start(context.Background(), "c1", dm, RunStart{EncounterID: id})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	r := view.Run
	if r.Turns != "" || r.Director != nil || r.Party != nil || r.Lines[2].Max != nil {
		t.Errorf("a system without fight rules was laid out by them: %+v", r)
	}
}

// A number that isn't whole is left for the DM, and a squad of one is just
// a creature.
func TestApplyRulesLeavesUnreadableNumbers(t *testing.T) {
	run := &Run{Round: 1, Lines: []RunLine{
		{ID: "h-a", Kind: LineHero, EntityID: "a", HP: []*int{nil}},
		{ID: "c1", Kind: LineCreature, EntityID: "m", HP: make([]*int, 1)},
		{ID: "c2", Kind: LineCreature, EntityID: "n", HP: make([]*int, 3)},
	}}
	applyRules(run, drawSteelRules(), map[string]map[string]string{
		"a": {"victories": "lots"},
		"m": {"stamina": "12.5", "organization": "minion"},
		"n": {"stamina": "-4", "organization": "horde"},
	})
	if *run.Director != 2 {
		t.Errorf("malice with no readable victories = %d, want 0 + 1 hero + round 1", *run.Director)
	}
	if run.Lines[1].Max != nil || run.Lines[1].Squad {
		t.Errorf("one minion: %+v", run.Lines[1])
	}
	if run.Lines[2].Max != nil || run.Lines[2].Squad || run.Lines[2].VillainMax != 0 {
		t.Errorf("a horde with negative stamina: %+v", run.Lines[2])
	}
}

func TestRunSaveKeepsTheRulesOfTheRound(t *testing.T) {
	runs, view := startDrawSteel(t)
	r := *view.Run
	r.Lines = append([]RunLine{}, r.Lines...)
	r.Turns, r.DirectorLabel, r.PartyLabel = "", "Gold", "Coins"
	r.First, r.Side = SideHeroes, SideEnemies
	r.Director, r.Party = intp(9), nil
	r.Lines[0].Acted = true
	r.Lines[2].VillainMax, r.Lines[2].Villain = 9, 5
	r.Lines[3].Squad, r.Lines[3].Pool = false, intp(7)
	r.Lines[4].Squad, r.Lines[4].Pool = true, intp(1)
	saved, err := runs.Save(context.Background(), "c1", dm, RunSave{Version: view.Version, Run: &r})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	got := saved.Run
	if got.Turns != TurnsSides || got.DirectorLabel != "Malice" || got.PartyLabel != "Hero tokens" {
		t.Errorf("a save changed how the fight runs: %+v", got)
	}
	if got.First != SideHeroes || got.Side != SideEnemies || *got.Director != 9 {
		t.Errorf("the DM's moves weren't kept: %+v", got)
	}
	if got.Party == nil || *got.Party != 2 {
		t.Errorf("a save took the party's pool away: %v", got.Party)
	}
	if !got.Lines[0].Acted {
		t.Errorf("acted wasn't kept")
	}
	if l := got.Lines[2]; l.VillainMax != 3 || l.Villain != 3 {
		t.Errorf("villain actions: %+v", l)
	}
	if l := got.Lines[3]; !l.Squad || l.Pool == nil || *l.Pool != 7 {
		t.Errorf("the minions stopped being a squad: %+v", l)
	}
	if l := got.Lines[4]; l.Squad || l.Pool != nil {
		t.Errorf("a save made a squad: %+v", l)
	}
}

// Without sides, a save can't add them.
func TestRunSaveRefusesSidesOnAnInitiativeFight(t *testing.T) {
	runs, _, _, id := newRunTest(t)
	view, err := runs.Start(context.Background(), "c1", dm, RunStart{EncounterID: id})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	r := *view.Run
	r.Lines = append([]RunLine{}, r.Lines...)
	r.Turns, r.Side, r.Director = TurnsSides, SideHeroes, intp(4)
	r.Lines[0].Acted = true
	saved, err := runs.Save(context.Background(), "c1", dm, RunSave{Version: view.Version, Run: &r})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if g := saved.Run; g.Turns != "" || g.Side != "" || g.Director != nil || g.Lines[0].Acted {
		t.Errorf("a save turned an initiative fight into sides: %+v", g)
	}
}

func TestSquadDown(t *testing.T) {
	tests := []struct {
		name      string
		max, pool *int
		copies    int
		want      int
	}{
		{"untouched", intp(5), nil, 4, 0},
		{"one lost", intp(5), intp(15), 4, 1},
		{"part of one", intp(5), intp(14), 4, 1},
		{"all gone", intp(5), intp(0), 4, 4},
		{"below zero", intp(5), intp(-3), 4, 4},
		{"no full number, some left", nil, intp(3), 4, 0},
		{"no full number, empty", nil, intp(0), 4, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := RunLine{Squad: true, Max: tt.max, Pool: tt.pool, HP: make([]*int, tt.copies)}
			if got := squadDown(l); got != tt.want {
				t.Errorf("squadDown = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestRunEndCountsASquadsLosses(t *testing.T) {
	runs, view := startDrawSteel(t)
	l := &fakeListener{}
	runs.(*runService).SetFightListener(l)
	r := *view.Run
	r.Lines = append([]RunLine{}, r.Lines...)
	r.Lines[3].Pool = intp(4)
	if _, err := runs.Save(context.Background(), "c1", dm, RunSave{Version: view.Version, Run: &r}); err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, err := runs.End(context.Background(), "c1", dm); err != nil {
		t.Fatalf("end: %v", err)
	}
	if len(l.ended) != 1 || l.ended[0].Creatures[1].Down != 1 {
		t.Errorf("ended: %+v", l.ended)
	}
}

func TestValidateRunSides(t *testing.T) {
	base := func() *Run {
		return &Run{Round: 1, Lines: []RunLine{{ID: "a", Kind: LineCreature, Name: "A", HP: []*int{nil}}}}
	}
	tests := []struct {
		name string
		mod  func(r *Run)
		ok   bool
	}{
		{"plain", func(r *Run) {}, true},
		{"sides", func(r *Run) { r.First, r.Side = SideHeroes, SideEnemies }, true},
		{"bad side", func(r *Run) { r.Side = "villains" }, false},
		{"pool too big", func(r *Run) { r.Director = intp(MaxPool + 1) }, false},
		{"negative pool", func(r *Run) { r.Party = intp(-1) }, false},
		{"villain actions out of range", func(r *Run) { r.Lines[0].Villain = MaxVillainActions + 1 }, false},
		{"squad box out of range", func(r *Run) { r.Lines[0].Pool = intp(MaxHitPoints*MaxCreatureCount + 1) }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := base()
			tt.mod(r)
			_, err := validateRun(r)
			if (err == nil) != tt.ok {
				t.Errorf("validateRun err = %v, want ok %v", err, tt.ok)
			}
		})
	}
}

// A hero with no Victories on the sheet counts as 0 in the average.
func TestAverageCountsEveryHero(t *testing.T) {
	run := &Run{Round: 1, Lines: []RunLine{
		{ID: "h-a", Kind: LineHero, EntityID: "a", HP: []*int{nil}},
		{ID: "h-b", Kind: LineHero, EntityID: "b", HP: []*int{nil}},
		{ID: "h-c", Kind: LineHero, HP: []*int{nil}},
		{ID: "h-d", Kind: LineHero, EntityID: "d", HP: []*int{nil}},
	}}
	got := averageOf(run, map[string]map[string]string{"a": {"victories": "7"}, "d": {"victories": "x"}}, "victories")
	if got != 1 {
		t.Errorf("average = %d, want 7 over 4 heroes = 1", got)
	}
}

func TestAwardLabelComesFromTheRulesAndStays(t *testing.T) {
	run := &Run{Kind: KindFight, Lines: []RunLine{{ID: "h", Kind: LineHero, Name: "Tyne", EntityID: "tyne", HP: []*int{nil}}}}
	applyRules(run, &FightRules{Award: "Award a victory"}, nil)
	if run.AwardLabel != "Award a victory" || run.Turns != "" {
		t.Fatalf("award-only rules: label %q turns %q", run.AwardLabel, run.Turns)
	}
	saved := *run
	saved.AwardLabel = "Award a thousand victories"
	keepRules(&saved, run)
	if saved.AwardLabel != "Award a victory" {
		t.Errorf("a save changed the award label to %q", saved.AwardLabel)
	}
}
