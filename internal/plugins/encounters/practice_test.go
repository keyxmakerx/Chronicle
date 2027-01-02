package encounters

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// memPracticeRepo is an in-memory PracticeRepository with the same version
// rules as SQL, keyed by campaign and user.
type memPracticeRepo struct{ rows map[string]RunRow }

func newMemPracticeRepo() *memPracticeRepo { return &memPracticeRepo{rows: map[string]RunRow{}} }

func pkey(campaignID, userID string) string { return campaignID + "/" + userID }

func (m *memPracticeRepo) GetPractice(_ context.Context, c, u string) (RunRow, bool, error) {
	r, ok := m.rows[pkey(c, u)]
	return r, ok, nil
}

func (m *memPracticeRepo) CreatePractice(_ context.Context, c, u string, data []byte) (bool, error) {
	if _, ok := m.rows[pkey(c, u)]; ok {
		return false, nil
	}
	m.rows[pkey(c, u)] = RunRow{Data: data, Version: 1}
	return true, nil
}

func (m *memPracticeRepo) ReplacePractice(_ context.Context, c, u string, data []byte) error {
	m.rows[pkey(c, u)] = RunRow{Data: data, Version: m.rows[pkey(c, u)].Version + 1}
	return nil
}

func (m *memPracticeRepo) UpdatePractice(_ context.Context, c, u string, data []byte, expected int) (bool, error) {
	r, ok := m.rows[pkey(c, u)]
	if !ok || r.Version != expected {
		return false, nil
	}
	m.rows[pkey(c, u)] = RunRow{Data: data, Version: r.Version + 1}
	return true, nil
}

func (m *memPracticeRepo) EndPractice(_ context.Context, c, u string) (RunRow, bool, error) {
	r, ok := m.rows[pkey(c, u)]
	delete(m.rows, pkey(c, u))
	return r, ok, nil
}

// coDM is a second member with DM access.
var coDM = Viewer{UserID: "u-codm", VisibilityRole: permissions.RoleOwner}

type practiceTest struct {
	practice PracticeService
	runs     RunService
	runRepo  *memRunRepo
	enc      Service
	pages    *fakePages
	ready    string
	planned  string
}

func newPracticeTest(t *testing.T) *practiceTest {
	t.Helper()
	enc, _, pages := newTestService()
	ctx := context.Background()
	in := ramparts()
	in.Ready = true
	ready, err := enc.Create(ctx, "c1", "page1", dm, in)
	if err != nil {
		t.Fatalf("create ready: %v", err)
	}
	in = ramparts()
	in.Name = "Still being planned"
	planned, err := enc.Create(ctx, "c1", "page1", dm, in)
	if err != nil {
		t.Fatalf("create planned: %v", err)
	}
	runRepo := newMemRunRepo()
	// The pools as the last real fight left them: a practice may start from
	// them but must leave them exactly as they are.
	runRepo.party["c1"] = PartyLeft{Label: "Hero tokens", Amount: 2}
	runRepo.director = map[string]DirectorLeft{"c1": {Label: "Malice", Amount: 5}}
	return &practiceTest{
		practice: NewPracticeService(newMemPracticeRepo(), runRepo, enc, pages),
		runs:     NewRunService(runRepo, enc, pages),
		runRepo:  runRepo, enc: enc, pages: pages, ready: ready.ID, planned: planned.ID,
	}
}

func TestPracticeRefusesAllButTheDM(t *testing.T) {
	p := newPracticeTest(t)
	ctx := context.Background()
	for _, v := range []Viewer{scribe, player} {
		if _, err := p.practice.Current(ctx, "c1", v); statusOf(err) != 403 {
			t.Errorf("current as %d: %v", v.VisibilityRole, err)
		}
		if _, err := p.practice.Start(ctx, "c1", v, PracticeStart{EncounterID: p.ready}); statusOf(err) != 403 {
			t.Errorf("start as %d: %v", v.VisibilityRole, err)
		}
		if _, err := p.practice.Save(ctx, "c1", v, RunSave{Version: 1, Run: &Run{Round: 1}}); statusOf(err) != 403 {
			t.Errorf("save as %d: %v", v.VisibilityRole, err)
		}
		if _, err := p.practice.End(ctx, "c1", v); statusOf(err) != 403 {
			t.Errorf("end as %d: %v", v.VisibilityRole, err)
		}
	}
}

// A Director who loses DM access loses their practice at the next request,
// before anything is read.
func TestPracticeGoneWithDMAccess(t *testing.T) {
	p := newPracticeTest(t)
	ctx := context.Background()
	if _, err := p.practice.Start(ctx, "c1", coDM, PracticeStart{EncounterID: p.ready}); err != nil {
		t.Fatalf("start: %v", err)
	}
	demoted := Viewer{UserID: coDM.UserID, VisibilityRole: permissions.RolePlayer}
	if _, err := p.practice.Current(ctx, "c1", demoted); statusOf(err) != 403 {
		t.Fatalf("a demoted Co-DM read their practice: %v", err)
	}
}

// The heart of it: a whole practice writes nothing the real fight, the pools
// or anyone else reads.
func TestPracticeLeavesTheRealFightAndPoolsAlone(t *testing.T) {
	p := newPracticeTest(t)
	ctx := context.Background()
	view, err := p.practice.Start(ctx, "c1", dm, PracticeStart{EncounterID: p.ready})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	run := view.Run
	if run == nil || run.Name != "Ramparts fight" || view.Version != 1 {
		t.Fatalf("practice not laid out: %+v", view)
	}
	next := *run
	next.Round = 3
	zero := 0
	next.Party, next.Director = &zero, &zero
	if _, err := p.practice.Save(ctx, "c1", dm, RunSave{Version: 1, Run: &next}); err != nil {
		t.Fatalf("save: %v", err)
	}
	end, err := p.practice.End(ctx, "c1", dm)
	if err != nil {
		t.Fatalf("end: %v", err)
	}
	if end.Note != PracticeOverLine || len(end.Lines) != 0 {
		t.Errorf("end report: %+v", end)
	}
	if len(p.runRepo.rows) != 0 {
		t.Errorf("a practice wrote the real fight: %+v", p.runRepo.rows)
	}
	if got := p.runRepo.party["c1"]; got.Amount != 2 || len(p.runRepo.party) != 1 {
		t.Errorf("a practice changed the heroes' pool: %+v", p.runRepo.party)
	}
	if got := p.runRepo.director["c1"]; got.Amount != 5 || len(p.runRepo.director) != 1 {
		t.Errorf("a practice changed the Director's pool: %+v", p.runRepo.director)
	}
	if after, _ := p.practice.Current(ctx, "c1", dm); after.Run != nil {
		t.Errorf("practice still open after End: %+v", after.Run)
	}
}

// The real fight keeps its own rules while a practice runs, both ways round.
func TestPracticeAndRealFightSideBySide(t *testing.T) {
	p := newPracticeTest(t)
	ctx := context.Background()
	if _, err := p.practice.Start(ctx, "c1", dm, PracticeStart{EncounterID: p.ready}); err != nil {
		t.Fatalf("practice: %v", err)
	}
	real, err := p.runs.Start(ctx, "c1", dm, RunStart{EncounterID: p.ready})
	if err != nil || real.Run == nil || real.Version != 1 {
		t.Fatalf("the real fight could not start during a practice: %v %+v", err, real)
	}
	if _, err := p.runs.Start(ctx, "c1", dm, RunStart{EncounterID: p.ready}); statusOf(err) != 409 {
		t.Errorf("the real fight's one-at-a-time rule changed: %v", err)
	}
	if _, err := p.practice.Start(ctx, "c1", coDM, PracticeStart{EncounterID: p.planned}); err != nil {
		t.Errorf("a practice could not start during the real fight: %v", err)
	}
	if _, err := p.practice.End(ctx, "c1", dm); err != nil {
		t.Fatalf("end practice: %v", err)
	}
	if cur, _ := p.runs.Current(ctx, "c1", dm); cur.Run == nil {
		t.Errorf("ending the practice ended the real fight")
	}
}

func TestPracticeTakesAPlannedFight(t *testing.T) {
	p := newPracticeTest(t)
	view, err := p.practice.Start(context.Background(), "c1", dm, PracticeStart{EncounterID: p.planned})
	if err != nil || view.Run == nil || view.Run.Name != "Still being planned" {
		t.Fatalf("planned fight: %v %+v", err, view)
	}
}

// Each person has their own practice, and no one else can read, change or
// end it.
func TestPracticeIsThePersonsOwn(t *testing.T) {
	p := newPracticeTest(t)
	ctx := context.Background()
	if _, err := p.practice.Start(ctx, "c1", dm, PracticeStart{EncounterID: p.ready}); err != nil {
		t.Fatalf("start: %v", err)
	}
	other, err := p.practice.Current(ctx, "c1", coDM)
	if err != nil || other.Run != nil {
		t.Fatalf("a Co-DM read the owner's practice: %v %+v", err, other)
	}
	if _, err := p.practice.Save(ctx, "c1", coDM, RunSave{Version: 1, Run: &Run{Round: 2, Lines: []RunLine{}}}); statusOf(err) != 409 {
		t.Errorf("a Co-DM saved over the owner's practice: %v", err)
	}
	if rep, err := p.practice.End(ctx, "c1", coDM); err != nil || rep.Note != "" {
		t.Errorf("a Co-DM ended something: %v %+v", err, rep)
	}
	if mine, _ := p.practice.Current(ctx, "c1", dm); mine.Run == nil {
		t.Errorf("the owner's practice was lost")
	}
	if _, err := p.practice.Current(ctx, "c2", dm); err != nil {
		t.Errorf("another campaign: %v", err)
	} else if v, _ := p.practice.Current(ctx, "c2", dm); v.Run != nil {
		t.Errorf("a practice showed in another campaign")
	}
}

// A second practice asks first: the start is refused until it says Replace.
func TestPracticeAsksBeforeReplacing(t *testing.T) {
	p := newPracticeTest(t)
	ctx := context.Background()
	if _, err := p.practice.Start(ctx, "c1", dm, PracticeStart{EncounterID: p.ready}); err != nil {
		t.Fatalf("start: %v", err)
	}
	if _, err := p.practice.Start(ctx, "c1", dm, PracticeStart{CreatureID: "gob"}); statusOf(err) != 409 {
		t.Fatalf("second practice replaced the first without asking: %v", err)
	}
	view, err := p.practice.Start(ctx, "c1", dm, PracticeStart{CreatureID: "gob", Replace: true})
	if err != nil || view.Run == nil || view.Run.Name != "Goblin War Chief, tried out" || view.Version != 2 {
		t.Fatalf("replace: %v %+v", err, view)
	}
}

func TestPracticeChecksWhatItIsGiven(t *testing.T) {
	p := newPracticeTest(t)
	ctx := context.Background()
	// The ready encounter belongs to c1, so asked for from c2 it is unknown.
	if _, err := p.practice.Start(ctx, "c2", dm, PracticeStart{EncounterID: p.ready}); statusOf(err) != 404 {
		t.Errorf("an encounter of another campaign: %v", err)
	}
	cases := []struct {
		name string
		in   PracticeStart
		want int
	}{
		{"nothing named", PracticeStart{}, 422},
		{"both named", PracticeStart{EncounterID: p.ready, CreatureID: "gob"}, 422},
		{"unknown encounter", PracticeStart{EncounterID: "nope"}, 404},
		{"a creature the viewer can't open", PracticeStart{CreatureID: "secret"}, 404},
		{"a page that doesn't exist", PracticeStart{CreatureID: "nope"}, 404},
	}
	for _, c := range cases {
		if _, err := p.practice.Start(ctx, "c1", dm, c.in); statusOf(err) != c.want {
			t.Errorf("%s: got %d (%v), want %d", c.name, statusOf(err), err, c.want)
		}
	}
	if _, err := p.practice.Start(ctx, "c2", dm, PracticeStart{CreatureID: "gob"}); statusOf(err) != 404 {
		t.Errorf("a creature of another campaign: %v", err)
	}
}

func TestPracticeTriesOneCreatureAgainstTheHeroes(t *testing.T) {
	p := newPracticeTest(t)
	view, err := p.practice.Start(context.Background(), "c1", dm, PracticeStart{CreatureID: "gob"})
	if err != nil {
		t.Fatalf("try out: %v", err)
	}
	var heroes, creatures []string
	for _, l := range view.Run.Lines {
		if l.Kind == LineHero {
			heroes = append(heroes, l.EntityID)
		} else {
			creatures = append(creatures, l.EntityID)
		}
	}
	if len(heroes) != 2 || len(creatures) != 1 || creatures[0] != "gob" || view.Run.EncounterID != "" {
		t.Errorf("tried-out fight: heroes %v creatures %v encounter %q", heroes, creatures, view.Run.EncounterID)
	}
}

// A save cannot rename the practice or point its lines at other pages.
func TestPracticeSaveKeepsWhatItIs(t *testing.T) {
	p := newPracticeTest(t)
	ctx := context.Background()
	view, err := p.practice.Start(ctx, "c1", dm, PracticeStart{EncounterID: p.ready})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	raw, _ := json.Marshal(view.Run)
	var forged Run
	_ = json.Unmarshal(raw, &forged)
	forged.Name, forged.EncounterID = "Something else", "other"
	for i := range forged.Lines {
		forged.Lines[i].EntityID = "secret"
	}
	out, err := p.practice.Save(ctx, "c1", dm, RunSave{Version: 1, Run: &forged})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if out.Run.Name != "Ramparts fight" || out.Run.EncounterID != p.ready {
		t.Errorf("save renamed the practice: %q %q", out.Run.Name, out.Run.EncounterID)
	}
	for _, l := range out.Run.Lines {
		if l.EntityID == "secret" {
			t.Errorf("save pointed a line at another page: %+v", l)
		}
	}
}

// Only stat blocks the game system says roll privately reach a practice, and
// each is marked so its fold mounts it as a practice.
func TestPracticeBlocksKeepOnlyPrivateRollers(t *testing.T) {
	pt := PickerTypes{Heroes: []int{1}, StatBlocks: []StatBlock{{Widget: "sb", SystemID: "ds", TypeIDs: []int{5}}, {Widget: "other", TypeIDs: []int{6}}}}
	if blocks, hero := practiceBlocks(pt); len(blocks) != 0 || hero != nil {
		t.Fatalf("without the system's word a practice got %+v %+v", blocks, hero)
	}
	pt.Practice = &PracticeRules{PrivateRolls: []string{"sb"}, HeroView: "sb", HeroTypes: []int{1}, SystemID: "ds"}
	blocks, hero := practiceBlocks(pt)
	if len(blocks) != 1 || blocks[0].Widget != "sb" || !blocks[0].Practice {
		t.Errorf("blocks: %+v", blocks)
	}
	if hero == nil || hero.Widget != "sb" || !hero.Practice || hero.SystemID != "ds" || len(hero.TypeIDs) != 1 {
		t.Errorf("hero view: %+v", hero)
	}
	if pt.StatBlocks[0].Practice {
		t.Errorf("the real fight's stat blocks were marked")
	}
}

// A practice hero line's Stamina comes from the hero's page when the game
// system names the fields; the real fight's stays as it is.
func TestPracticeFillsHeroStamina(t *testing.T) {
	p := newPracticeTest(t)
	p.pages.practice = &PracticeRules{HeroStamina: "stamina_max", HeroStaminaNow: "stamina_current"}
	p.pages.fields = map[string]map[string]string{
		"hero1": {"stamina_max": "21", "stamina_current": "14"},
		"hero2": {"stamina_max": "18"},
	}
	ctx := context.Background()
	view, err := p.practice.Start(ctx, "c1", dm, PracticeStart{EncounterID: p.ready})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	got := map[string][2]string{}
	for _, l := range view.Run.Lines {
		if l.Kind == LineHero {
			m, n := "nil", "full"
			if l.Max != nil {
				m = strconv.Itoa(*l.Max)
			}
			if len(l.HP) > 0 && l.HP[0] != nil {
				n = strconv.Itoa(*l.HP[0])
			}
			got[l.EntityID] = [2]string{m, n}
		}
	}
	if got["hero1"] != [2]string{"21", "14"} || got["hero2"] != [2]string{"18", "full"} {
		t.Errorf("hero Stamina: %v", got)
	}
	real, err := p.runs.Start(ctx, "c1", dm, RunStart{EncounterID: p.ready})
	if err != nil {
		t.Fatalf("real start: %v", err)
	}
	for _, l := range real.Run.Lines {
		if l.Kind == LineHero && l.Max != nil {
			t.Errorf("the real fight's hero line changed: %+v", l)
		}
	}
}

// A practice carries the game system's conditions, for the monster drawer
// that has no list of its own; the real fight's view does not.
func TestPracticeCarriesConditions(t *testing.T) {
	p := newPracticeTest(t)
	p.pages.conds = []string{"Dazed", "Prone"}
	ctx := context.Background()
	view, err := p.practice.Start(ctx, "c1", dm, PracticeStart{EncounterID: p.ready})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if len(view.Conditions) != 2 || view.Conditions[0] != "Dazed" {
		t.Errorf("practice conditions: %v", view.Conditions)
	}
	real, err := p.runs.Start(ctx, "c1", dm, RunStart{EncounterID: p.ready})
	if err != nil {
		t.Fatalf("real start: %v", err)
	}
	if len(real.Conditions) != 0 {
		t.Errorf("the real fight's view got conditions: %v", real.Conditions)
	}
}

// A transformed hero's practice line starts from the Stamina the sheet
// shows, with the layers applied, not the page's own number.
func TestPracticeHeroStaminaFollowsLayers(t *testing.T) {
	p := newPracticeTest(t)
	p.pages.practice = &PracticeRules{HeroStamina: "stamina_max"}
	p.pages.fields = map[string]map[string]string{"hero1": {"stamina_max": "21"}}
	p.pages.layered = map[string]map[string]string{"hero1": {"stamina_max": "16"}}
	view, err := p.practice.Start(context.Background(), "c1", dm, PracticeStart{EncounterID: p.ready})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	found := false
	for _, l := range view.Run.Lines {
		if l.EntityID == "hero1" {
			found = true
			if l.Max == nil || *l.Max != 16 {
				t.Errorf("hero1 Stamina: %+v", l.Max)
			}
		}
	}
	if !found {
		t.Fatal("no hero1 line")
	}
}

// A practice ends without a word to whoever hears that fights are over, so no
// rule that waits for a fight's end runs on one. The real fight is ended after
// it to show the listener was there to hear.
func TestPracticeEndIsNotAFightOver(t *testing.T) {
	p := newPracticeTest(t)
	ctx := context.Background()
	var heard heardFights
	for _, s := range []any{p.runs, p.practice} {
		if l, ok := s.(interface{ SetOverListener(OverListener) }); ok {
			l.SetOverListener(&heard)
		}
	}
	if _, err := p.practice.Start(ctx, "c1", dm, PracticeStart{EncounterID: p.ready}); err != nil {
		t.Fatalf("start practice: %v", err)
	}
	if _, err := p.practice.End(ctx, "c1", dm); err != nil {
		t.Fatalf("end practice: %v", err)
	}
	if len(heard) != 0 {
		t.Fatalf("a practice was told as a fight that is over: %+v", heard)
	}
	if _, err := p.runs.Start(ctx, "c1", dm, RunStart{EncounterID: p.ready}); err != nil {
		t.Fatalf("start the real fight: %v", err)
	}
	if _, err := p.runs.End(ctx, "c1", dm); err != nil {
		t.Fatalf("end the real fight: %v", err)
	}
	if len(heard) != 1 {
		t.Errorf("the real fight was told %d times, want 1", len(heard))
	}
}
