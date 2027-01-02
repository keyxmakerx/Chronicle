package dmscreen

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/systems"
)

// fakeRespite records the writes and stands in for Crafting. It applies
// each write to the party's sheets, so a second call sees the first.
type fakeRespite struct {
	party    *fakeParty
	writes   map[string]map[string]any
	fail     map[string]bool
	projects map[string]int
	crafting bool
	left     []string
	logged   int
	logErr   error
}

func (f *fakeRespite) WriteHero(_ context.Context, _, heroID string, _ Viewer, patch map[string]any) error {
	if f.fail[heroID] {
		return errors.New("write refused")
	}
	if f.writes == nil {
		f.writes = map[string]map[string]any{}
	}
	f.writes[heroID] = patch
	for i := range f.party.heroes {
		if f.party.heroes[i].ID == heroID {
			for k, v := range patch {
				f.party.heroes[i].Fields[k] = v
			}
		}
	}
	return nil
}

func (f *fakeRespite) Projects(context.Context, string, Viewer) (map[string]int, bool, error) {
	return f.projects, f.crafting, nil
}

func (f *fakeRespite) LogRespite(_ context.Context, _ string, _ Viewer, leave []string) ([]string, error) {
	f.left = leave
	f.logged++
	return nil, f.logErr
}

type livePartySource struct{ p *fakeParty }

func (l livePartySource) Heroes(ctx context.Context, id string, v Viewer) ([]Hero, error) {
	return l.p.Heroes(ctx, id, v)
}

func drawSteelRespite() *systems.RespiteDef {
	return &systems.RespiteDef{
		Refill: []systems.RespiteRefill{
			{Label: "Stamina", Current: "stamina_current", Max: "stamina_max"},
			{Label: "Recoveries", Current: "recoveries", Max: "recoveries_max"},
		},
		Bank: &systems.RespiteBank{From: "victories", FromLabel: "Victories", Into: "xp", IntoLabel: "XP"},
		Days: 1,
	}
}

func respiteRig(heroes []Hero) (*service, *fakeRespite, *fakeWorld) {
	party := &fakeParty{heroes: heroes}
	rest := &fakeRespite{party: party, projects: map[string]int{"tyne": 1, "brin": 1}, crafting: true}
	world := &fakeWorld{canStep: true}
	sys := fakeSystem{m: &systems.SystemManifest{Name: "Draw Steel", DMScreen: &systems.DMScreenDef{Respite: drawSteelRespite()}}}
	svc := &service{src: Sources{Party: livePartySource{party}, System: fakeSystemSource{sys}, Respite: rest, World: world}}
	return svc, rest, world
}

func tyneAndBrin() []Hero {
	return []Hero{
		{ID: "tyne", Name: "Tyne", Fields: map[string]any{"stamina_current": float64(12), "stamina_max": float64(34), "recoveries": "2", "recoveries_max": "8", "victories": float64(3), "xp": float64(14)}},
		{ID: "brin", Name: "Brin", Fields: map[string]any{"stamina_current": float64(30), "stamina_max": float64(30), "recoveries": float64(6), "recoveries_max": float64(10), "victories": float64(0)}},
	}
}

var restDM = Viewer{UserID: "dm", Role: 3}

func TestHeroRespiteWritesOut(t *testing.T) {
	heroes := tyneAndBrin()
	patch, before, after, words := heroRespite(drawSteelRespite(), heroes[0].Fields)
	want := map[string]any{"stamina_current": 34, "recoveries": 8, "victories": 0, "xp": 17}
	for k, v := range want {
		if patch[k] != v {
			t.Errorf("patch[%s] = %v, want %v", k, patch[k], v)
		}
	}
	if before["xp"] != 14 || after["xp"] != 17 || before["victories"] != 3 {
		t.Errorf("before/after = %v / %v", before, after)
	}
	if got := strings.Join(words, " · "); got != "Stamina 12→34 · Recoveries 2→8 · 3 Victories → XP 17" {
		t.Errorf("words = %q", got)
	}
	patch, _, _, words = heroRespite(drawSteelRespite(), heroes[1].Fields)
	if _, ok := patch["stamina_current"]; ok || len(patch) != 1 {
		t.Errorf("a full hero writes only what is short: %v", patch)
	}
	if words[0] != "Stamina full" {
		t.Errorf("words = %v", words)
	}
}

func TestRespiteHealsADyingHeroAndBack(t *testing.T) {
	heroes := tyneAndBrin()
	heroes[0].Fields["stamina_current"] = float64(-5)
	svc, rest, _ := respiteRig(heroes)
	out, err := svc.TakeRespite(context.Background(), "c", restDM, RespiteInput{})
	if err != nil {
		t.Fatal(err)
	}
	if got := rest.writes["tyne"]["stamina_current"]; got != 34 {
		t.Fatalf("stamina after = %v, want 34", got)
	}
	if _, err := svc.UndoRespite(context.Background(), "c", restDM, out.Undo); err != nil {
		t.Fatal(err)
	}
	if got := rest.writes["tyne"]["stamina_current"]; got != -5 {
		t.Errorf("stamina after undo = %v, want -5", got)
	}
	for _, k := range []string{"stamina_max", "victories", "xp"} {
		fields := map[string]any{"stamina_current": float64(3), "stamina_max": float64(30), "victories": float64(2), "xp": float64(1)}
		fields[k] = float64(-4)
		if patch, _, _, _ := heroRespite(drawSteelRespite(), fields); patch[k] != nil {
			t.Errorf("%s below 0 was written: %v", k, patch)
		}
	}
}

func TestHeroRespiteLeavesUnreadableNumbers(t *testing.T) {
	fields := map[string]any{"stamina_current": "lots", "stamina_max": float64(30), "victories": float64(2), "xp": "a few"}
	patch, _, _, _ := heroRespite(drawSteelRespite(), fields)
	if len(patch) != 0 {
		t.Fatalf("unreadable numbers are never guessed: %v", patch)
	}
	// An XP never set counts from 0.
	patch, _, _, _ = heroRespite(drawSteelRespite(), map[string]any{"victories": float64(2)})
	if patch["xp"] != 2 || patch["victories"] != 0 {
		t.Fatalf("unset XP: %v", patch)
	}
}

func TestRespiteViewPreview(t *testing.T) {
	svc, _, _ := respiteRig(tyneAndBrin())
	rv := svc.respiteView(context.Background(), "c", restDM, drawSteelRespite(), tyneAndBrin(), &WorldView{DateLabel: "13 Harvest", CanStep: true}, func(string, error) {})
	if rv == nil || len(rv.Heroes) != 2 || rv.Projects != 2 || !rv.HasProjects || rv.Days != 1 || rv.DateLabel != "13 Harvest" {
		t.Fatalf("view = %+v", rv)
	}
	if rv.Heroes[1].Line() != "Stamina full · Recoveries 6→10" {
		t.Errorf("Brin = %q", rv.Heroes[1].Line())
	}
	// No step on a calendar that can't move; nothing for a scribe.
	if rv := svc.respiteView(context.Background(), "c", restDM, drawSteelRespite(), tyneAndBrin(), &WorldView{}, func(string, error) {}); rv.Days != 0 {
		t.Errorf("days on a fixed calendar = %d", rv.Days)
	}
	if rv := svc.respiteView(context.Background(), "c", Viewer{Role: 2}, drawSteelRespite(), tyneAndBrin(), nil, func(string, error) {}); rv != nil {
		t.Errorf("a scribe got the respite")
	}
}

func TestTakeRespite(t *testing.T) {
	svc, rest, world := respiteRig(tyneAndBrin())
	out, err := svc.TakeRespite(context.Background(), "c", restDM, RespiteInput{MoveDate: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Rested) != 2 || len(out.Undo) != 2 || out.Projects != 2 || !out.Moved || rest.logged != 1 {
		t.Fatalf("result = %+v, logged %d", out, rest.logged)
	}
	if world.days != 1 || world.hours != 0 {
		t.Errorf("date moved %d days %d hours", world.days, world.hours)
	}
	if rest.writes["tyne"]["xp"] != 17 {
		t.Errorf("tyne write = %v", rest.writes["tyne"])
	}
	if out.Message != "The party took a respite." {
		t.Errorf("message = %q", out.Message)
	}
}

func TestTakeRespiteLeavesHeroesOutAndKeepsDate(t *testing.T) {
	svc, rest, world := respiteRig(tyneAndBrin())
	out, err := svc.TakeRespite(context.Background(), "c", restDM, RespiteInput{Leave: []string{"tyne"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, wrote := rest.writes["tyne"]; wrote || world.advanced {
		t.Fatalf("left-out hero written or date moved: %v %v", rest.writes, world.advanced)
	}
	if len(out.Rested) != 1 || out.Rested[0] != "Brin" || out.Message != "Brin took a respite." {
		t.Errorf("result = %+v", out)
	}
}

func TestTakeRespiteCarriesOnPastAFailedHero(t *testing.T) {
	svc, rest, _ := respiteRig(tyneAndBrin())
	rest.fail = map[string]bool{"tyne": true}
	rest.logErr = errors.New("crafting down")
	out, err := svc.TakeRespite(context.Background(), "c", restDM, RespiteInput{})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Failed) != 1 || len(out.Rested) != 1 || len(out.Undo) != 1 || out.Projects != 0 {
		t.Fatalf("result = %+v", out)
	}
	if !strings.Contains(out.Message, "Not saved for Tyne") || !strings.Contains(out.Message, "Crafting") {
		t.Errorf("message = %q", out.Message)
	}
}

func TestTakeRespiteRefusals(t *testing.T) {
	svc, _, _ := respiteRig(tyneAndBrin())
	if _, err := svc.TakeRespite(context.Background(), "c", Viewer{Role: 2}, RespiteInput{}); err == nil {
		t.Error("a scribe took a respite")
	}
	svc.src.System = fakeSystemSource{fakeSystem{m: &systems.SystemManifest{DMScreen: &systems.DMScreenDef{}}}}
	if _, err := svc.TakeRespite(context.Background(), "c", restDM, RespiteInput{}); err == nil {
		t.Error("a system with no respite took one")
	}
}

func TestUndoRespite(t *testing.T) {
	svc, rest, _ := respiteRig(tyneAndBrin())
	out, err := svc.TakeRespite(context.Background(), "c", restDM, RespiteInput{})
	if err != nil {
		t.Fatal(err)
	}
	// Tyne's player spends a recovery after the respite: Undo keeps that.
	rest.party.heroes[0].Fields["recoveries"] = float64(7)
	u, err := svc.UndoRespite(context.Background(), "c", restDM, out.Undo)
	if err != nil {
		t.Fatal(err)
	}
	if rest.writes["tyne"]["xp"] != 14 || rest.writes["tyne"]["victories"] != 3 || rest.writes["tyne"]["stamina_current"] != 12 {
		t.Errorf("tyne undo = %v", rest.writes["tyne"])
	}
	if _, ok := rest.writes["tyne"]["recoveries"]; ok {
		t.Errorf("Undo wiped a later change: %v", rest.writes["tyne"])
	}
	if len(u.Restored) != 2 || len(u.Kept) != 1 || u.Kept[0] != "Tyne" {
		t.Errorf("undo result = %+v", u)
	}
}

func TestUndoRespiteTouchesOnlyRespiteKeysOfPartyHeroes(t *testing.T) {
	svc, rest, _ := respiteRig(tyneAndBrin())
	forged := []RespiteUndo{
		{Hero: "tyne", Before: map[string]int{"level": 10, "xp": 99, "victories": 5}, After: map[string]int{"level": 0, "xp": 14, "victories": 3}},
		{Hero: "stranger", Before: map[string]int{"xp": 1}, After: map[string]int{"xp": 0}},
	}
	if _, err := svc.UndoRespite(context.Background(), "c", restDM, forged); err != nil {
		t.Fatal(err)
	}
	if _, ok := rest.writes["tyne"]["level"]; ok {
		t.Errorf("Undo wrote a key the respite never writes: %v", rest.writes["tyne"])
	}
	if rest.writes["tyne"]["xp"] != 99 || rest.writes["tyne"]["victories"] != 5 {
		t.Errorf("tyne xp = %v", rest.writes["tyne"])
	}
	if _, ok := rest.writes["stranger"]; ok {
		t.Error("Undo wrote a page outside the party")
	}
	if _, err := svc.UndoRespite(context.Background(), "c", Viewer{Role: 1}, forged); err == nil {
		t.Error("a player undid a respite")
	}
	if _, err := svc.UndoRespite(context.Background(), "c", restDM, make([]RespiteUndo, maxRespiteUndo+1)); err == nil {
		t.Error("an oversized undo was taken")
	}
}

func awardRig(heroes []Hero) (*service, *fakeRespite) {
	svc, rest, _ := respiteRig(heroes)
	sys := fakeSystem{m: &systems.SystemManifest{DMScreen: &systems.DMScreenDef{Award: &systems.AwardDef{Field: "victories", Label: "Award a victory"}}}}
	svc.src.System = fakeSystemSource{sys}
	return svc, rest
}

func TestAwardVictory(t *testing.T) {
	heroes := tyneAndBrin()
	heroes = append(heroes, Hero{ID: "orsolya", Name: "Orsolya", Fields: map[string]any{}}, Hero{ID: "odd", Name: "Odd", Fields: map[string]any{"victories": "many"}})
	svc, rest := awardRig(heroes)
	out, err := svc.AwardVictory(context.Background(), "c", restDM, []string{"tyne", "orsolya", "odd", "stranger"})
	if err != nil {
		t.Fatal(err)
	}
	if rest.writes["tyne"]["victories"] != 4 || rest.writes["orsolya"]["victories"] != 1 {
		t.Errorf("writes = %v", rest.writes)
	}
	if _, ok := rest.writes["brin"]; ok {
		t.Error("a hero not in the fight was awarded")
	}
	if _, ok := rest.writes["odd"]; ok || len(out.Failed) != 1 {
		t.Errorf("an unreadable number was written over: %v %v", rest.writes, out.Failed)
	}
	if !strings.HasPrefix(out.Message, "Tyne, Orsolya each won a victory.") {
		t.Errorf("message = %q", out.Message)
	}
	u, err := svc.UndoAward(context.Background(), "c", restDM, out.Undo)
	if err != nil || len(u.Restored) != 2 || rest.writes["tyne"]["victories"] != 3 || rest.writes["orsolya"]["victories"] != 0 {
		t.Fatalf("undo = %+v, %v, writes %v", u, err, rest.writes)
	}
}

func TestAwardRefusals(t *testing.T) {
	svc, _ := awardRig(tyneAndBrin())
	if _, err := svc.AwardVictory(context.Background(), "c", Viewer{Role: 2}, []string{"tyne"}); err == nil {
		t.Error("a scribe awarded a victory")
	}
	if _, err := svc.AwardVictory(context.Background(), "c", restDM, make([]string, maxAwardHeroes+1)); err == nil {
		t.Error("an oversized award was taken")
	}
	// Undo of an award never touches the respite's other numbers.
	svc2, rest := awardRig(tyneAndBrin())
	forged := []RespiteUndo{{Hero: "tyne", Before: map[string]int{"xp": 0}, After: map[string]int{"xp": 14}}}
	if _, err := svc2.UndoAward(context.Background(), "c", restDM, forged); err != nil {
		t.Fatal(err)
	}
	if len(rest.writes) != 0 {
		t.Errorf("award undo wrote %v", rest.writes)
	}
	svc.src.System = fakeSystemSource{fakeSystem{m: &systems.SystemManifest{DMScreen: &systems.DMScreenDef{}}}}
	if _, err := svc.AwardVictory(context.Background(), "c", restDM, []string{"tyne"}); err == nil {
		t.Error("a system with no award took one")
	}
}

func TestRespiteFoldDrawsThePreview(t *testing.T) {
	v := &View{CampaignID: "c1", Party: []HeroView{{ID: "tyne", Name: "Tyne"}}, Respite: &RespiteView{
		Heroes:   []RespiteHero{{ID: "tyne", Name: "Tyne", Changes: []string{"Stamina 12→34"}}, {ID: "brin", Name: "Brin"}},
		Projects: 1, HasProjects: true, Days: 1, DateLabel: "13 Harvest",
	}}
	html := render(t, v)
	for _, want := range []string{
		`data-dms-rest-open`, `>Take a respite</button>`, `data-url="/campaigns/c1/dm-screen/respite"`,
		`data-rest-hero="tyne"`, `Stamina 12→34`, `Nothing to refill`, `1 in progress gets its roll`,
		`data-rest-date`, `Move the date on a day, from 13 Harvest`, `>Take the respite</button>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("panel lacks %q", want)
		}
	}
	v.Respite = nil
	if strings.Contains(render(t, v), "data-dms-rest") {
		t.Error("a system with no respite drew the fold")
	}
}

func TestUndoRespiteKeepsTheBankWhole(t *testing.T) {
	svc, rest, _ := respiteRig(tyneAndBrin())
	out, err := svc.TakeRespite(context.Background(), "c", restDM, RespiteInput{})
	if err != nil {
		t.Fatal(err)
	}
	// A victory awarded after the respite: Victories moved, XP did not.
	rest.party.heroes[0].Fields["victories"] = float64(1)
	rest.writes = nil
	u, err := svc.UndoRespite(context.Background(), "c", restDM, out.Undo)
	if err != nil {
		t.Fatal(err)
	}
	w := rest.writes["tyne"]
	if _, ok := w["xp"]; ok {
		t.Errorf("XP went back without its Victories, losing the banked amount: %v", w)
	}
	if w["stamina_current"] != 12 || w["recoveries"] != 2 {
		t.Errorf("the refills should still go back: %v", w)
	}
	if len(u.Kept) != 1 || u.Kept[0] != "Tyne" {
		t.Errorf("undo result = %+v", u)
	}
}

func TestTakeRespiteLeavesOutTheAbsentHerosProjects(t *testing.T) {
	svc, rest, _ := respiteRig(tyneAndBrin())
	rest.projects = map[string]int{"tyne": 1, "brin": 2}
	rv, err := svc.PreviewRespite(context.Background(), "c", restDM)
	if err != nil || rv.Projects != 3 || rv.Heroes[1].Projects != 2 {
		t.Fatalf("preview = %+v, %v; want 3 projects, 2 of them Brin's", rv, err)
	}
	out, err := svc.TakeRespite(context.Background(), "c", restDM, RespiteInput{Leave: []string{"brin"}})
	if err != nil {
		t.Fatal(err)
	}
	if out.Projects != 1 || len(rest.left) != 1 || rest.left[0] != "brin" {
		t.Errorf("projects = %d, left out of the rolls = %v; want 1 and brin", out.Projects, rest.left)
	}
}

func TestTakeRespiteRefusesWithEveryHeroLeftOut(t *testing.T) {
	svc, rest, world := respiteRig(tyneAndBrin())
	if _, err := svc.TakeRespite(context.Background(), "c", restDM, RespiteInput{Leave: []string{"tyne", "brin"}, MoveDate: true}); err == nil {
		t.Fatal("a respite with nobody in it was taken")
	}
	if rest.logged != 0 || world.advanced {
		t.Errorf("projects rolled (%d) or the date moved (%v) with nobody resting", rest.logged, world.advanced)
	}
}

// The preview the Foundry module reads names every hero's changes and writes
// nothing; a scribe, an empty party and a system with no respite get none.
func TestPreviewRespite(t *testing.T) {
	svc, rest, _ := respiteRig(tyneAndBrin())
	rv, err := svc.PreviewRespite(context.Background(), "c", restDM)
	if err != nil {
		t.Fatal(err)
	}
	if len(rv.Heroes) != 2 || rv.Heroes[0].ID != "tyne" || rv.Days != 1 || rv.Projects != 2 {
		t.Fatalf("preview = %+v", rv)
	}
	if len(rest.writes) != 0 {
		t.Fatalf("the preview wrote %v", rest.writes)
	}
	if _, err := svc.PreviewRespite(context.Background(), "c", Viewer{Role: 2}); err == nil {
		t.Error("a scribe read the preview")
	}
	empty, _, _ := respiteRig(nil)
	if _, err := empty.PreviewRespite(context.Background(), "c", restDM); err == nil {
		t.Error("an empty party has nothing to preview")
	}
	svc.src.System = fakeSystemSource{fakeSystem{m: &systems.SystemManifest{DMScreen: &systems.DMScreenDef{}}}}
	if _, err := svc.PreviewRespite(context.Background(), "c", restDM); err == nil {
		t.Error("a system with no respite previewed one")
	}
}
