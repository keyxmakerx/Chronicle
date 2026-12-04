package rolls

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Get and Bend give the shared fake repository what a bend reads and writes.
// beforeBend runs between the bend's read and its write, so a test can let a
// competing bend land in the gap the SQL's condition closes.
func (f *fakeRepo) Get(_ context.Context, campaignID, id string) (Roll, bool, error) {
	for _, r := range f.rolls {
		if r.CampaignID == campaignID && r.ID == id {
			r.Dice = append([]Die(nil), r.Dice...)
			return r, true, nil
		}
	}
	return Roll{}, false, nil
}

func (f *fakeRepo) Bend(_ context.Context, campaignID, id string, a amendment) (bool, error) {
	if f.beforeBend != nil {
		hook := f.beforeBend
		f.beforeBend = nil
		hook()
	}
	for i, r := range f.rolls {
		if r.CampaignID != campaignID || r.ID != id {
			continue
		}
		if r.BentAt != nil {
			return false, nil
		}
		at := a.At
		f.rolls[i].Dice, f.rolls[i].Modifier, f.rolls[i].Total = a.Dice, a.Modifier, a.Total
		f.rolls[i].Formula, f.rolls[i].Label, f.rolls[i].Bent, f.rolls[i].BentAt = a.Formula, a.Label, a.Note, &at
		f.rolls[i].BentByCopy = a.ByCopy
		before := a.Before
		f.rolls[i].BentBefore = &before
		return true, nil
	}
	return false, nil
}

type fakePower struct {
	rules PowerRules
	ok    bool
}

func (f fakePower) PowerRules(context.Context, string) (PowerRules, bool) { return f.rules, f.ok }

// fakeSheet is the hero's characteristics as the sheet holds them. A world
// keeps it honest by default: every roll it makes records the number that roll
// was built from, so a test forges a bonus by changing the sheet or by
// making the roll some other way.
type fakeSheet struct {
	hero  string
	stats map[string]int
	err   error
	asked []sheetAsk
}

type sheetAsk struct {
	user, hero string
	gm         bool
}

func (f *fakeSheet) PowerRollOn(_ context.Context, _, userID, heroID string, gm bool) (PowerRollLine, error) {
	f.asked = append(f.asked, sheetAsk{userID, heroID, gm})
	if f.err != nil {
		return PowerRollLine{}, f.err
	}
	line := PowerRollLine{Declared: true, Dice: "2d10", Hero: "Hero", HeroID: f.hero}
	for _, name := range drawSteelPower.Characteristics {
		st := PowerStat{Key: strings.ToLower(name), Label: name}
		if v, ok := f.stats[name]; ok {
			n := v
			st.Value = &n
		}
		line.Characteristics = append(line.Characteristics, st)
	}
	return line, nil
}

var drawSteelPower = PowerRules{Dice: "2d10", Edge: 2, Bane: -2, Characteristics: []string{"Might", "Agility"}}

// bendWorld is a service whose dice come from a script, so a roll and a reroll
// land on the faces a test names.
type bendWorld struct {
	*service
	repo  *fakeRepo
	pub   *fakePub
	faces []int
	sheet *fakeSheet
}

func newBendWorld(t *testing.T) *bendWorld {
	t.Helper()
	s, repo, pub := newTestService()
	w := &bendWorld{service: s, repo: repo, pub: pub}
	s.roll = func(n int) int {
		if len(w.faces) == 0 {
			t.Fatalf("a d%d was rolled with no face scripted", n)
		}
		v := w.faces[0]
		w.faces = w.faces[1:]
		return v
	}
	s.crits = fakeCrits{rules: drawSteelCrits}
	s.SetPowerRules(fakePower{rules: drawSteelPower, ok: true})
	w.sheet = &fakeSheet{stats: map[string]int{}}
	s.SetHeroPower(w.sheet)
	return w
}

// roll makes a Table roll for a hero with the given faces and returns its id.
func (w *bendWorld) roll(v Viewer, hero, formula, label, mode string, faces ...int) string {
	w.faces = faces
	out, err := w.Table(context.Background(), "c1", v, TableInput{Formula: formula, Label: label, Mode: mode, CharacterID: hero})
	if err != nil {
		panic(err)
	}
	// The sheet holds the number this roll was built from.
	if r, _, _ := w.repo.Get(context.Background(), "c1", out.ID); hero != "" {
		if p, ok := readPower(r, drawSteelPower); ok && p.base != powerPlain {
			w.sheet.hero = hero
			w.sheet.stats[p.base] = r.Modifier - netBonus(drawSteelPower, p.net)
		}
	}
	return out.ID
}

func (w *bendWorld) bend(v Viewer, rollID, hero, how string, die int) (*Bent, error) {
	return w.Bend(context.Background(), "c1", v, BendInput{RollID: rollID, HeroID: hero, Card: "Second wind", How: how, Die: die})
}

func (w *bendWorld) stored(id string) Roll {
	r, _, _ := w.repo.Get(context.Background(), "c1", id)
	return r
}

// A bane turns into an edge by the arithmetic the Table builds the roll with:
// the player's own bonus kept, the bane's -2 swapped for the edge's +2, the
// label's words changed and the same dice.
func TestBendEdgeMath(t *testing.T) {
	cases := []struct {
		name                   string
		formula, label         string
		wantFormula, wantLabel string
		wantTotal              int
		wantNote               string
		wantErr                int
		wantMsg                string
		faces                  []int
	}{
		{"a bane becomes an edge", "2d10+1", "Might, bane", "2d10+5", "Might, edge", 14, "Second wind: bane turned into an edge", 0, "", []int{4, 5}},
		{"a bane on a negative bonus", "2d10-2", "Agility, bane", "2d10+2", "Agility, edge", 11, "Second wind: bane turned into an edge", 0, "", []int{4, 5}},
		{"a plain power roll names no characteristic", "2d10-2", "Power roll, bane", "", "", 0, "", http.StatusConflict, "doesn't match the hero's sheet", []int{4, 5}},
		{"a bonus that crosses zero", "2d10-1", "Might, bane", "2d10+3", "Might, edge", 12, "Second wind: bane turned into an edge", 0, "", []int{4, 5}},
		{"a double bane becomes plain", "2d10+3", "Might, double bane", "2d10+3", "Might", 12, "Second wind: double bane taken away", 0, "", []int{4, 5}},
		{"no edge or bane is refused", "2d10+3", "Might", "", "", 0, "", http.StatusConflict, "no bane", []int{4, 5}},
		{"an edge is refused", "2d10+5", "Might, edge", "", "", 0, "", http.StatusConflict, "no bane", []int{4, 5}},
		{"a double edge is refused", "2d10+3", "Might, double edge", "", "", 0, "", http.StatusConflict, "no bane", []int{4, 5}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newBendWorld(t)
			id := w.roll(player, "hero-kai", tc.formula, tc.label, ModePublic, tc.faces...)
			got, err := w.bend(player, id, "hero-kai", BendEdge, 0)
			if tc.wantErr != 0 {
				if status(err) != tc.wantErr || !strings.Contains(err.Error(), tc.wantMsg) {
					t.Fatalf("err = %v, want %d saying %q", err, tc.wantErr, tc.wantMsg)
				}
				if w.stored(id).BentAt != nil {
					t.Fatal("a refused bend marked the roll")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Formula != tc.wantFormula || got.Label != tc.wantLabel || got.Total != tc.wantTotal || got.Note != tc.wantNote {
				t.Fatalf("bent = %+v", got)
			}
			if !reflect.DeepEqual(got.Dice, d([2]int{10, 4}, [2]int{10, 5})) {
				t.Errorf("an edge bend changed the dice: %+v", got.Dice)
			}
			r := w.stored(id)
			if r.Formula != tc.wantFormula || r.Label != tc.wantLabel || r.Total != tc.wantTotal || r.Bent != tc.wantNote || r.BentAt == nil {
				t.Errorf("stored = %+v", r)
			}
			if sumDice(r.Dice)+r.Modifier != r.Total {
				t.Errorf("total %d is not the dice and bonus", r.Total)
			}
		})
	}
}

// A reroll keeps the higher of the two faces, the total and the crit follow,
// and the note says what happened.
func TestBendRerollKeepsTheHigher(t *testing.T) {
	cases := []struct {
		name      string
		die       int
		faces     []int // the roll's two dice, then the reroll
		wantDice  []int
		wantTotal int
		wantNote  string
		wantCrit  []string
	}{
		{"a better face replaces", 0, []int{3, 5, 7}, []int{7, 5}, 14, "Second wind: rerolled a 3, got 7", []string{"", ""}},
		{"a worse face is dropped", 1, []int{3, 6, 2}, []int{3, 6}, 11, "Second wind: rerolled a 6, got 2, kept the 6", []string{"", ""}},
		{"an equal face changes nothing", 0, []int{4, 4, 4}, []int{4, 4}, 10, "Second wind: rerolled a 4, got 4, kept the 4", []string{"", ""}},
		{"a reroll that makes a crit", 1, []int{10, 4, 9}, []int{10, 9}, 21, "Second wind: rerolled a 4, got 9", []string{"succ", "succ"}},
		{"a crit stays when the reroll is lower", 0, []int{10, 9, 1}, []int{10, 9}, 21, "Second wind: rerolled a 10, got 1, kept the 10", []string{"succ", "succ"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newBendWorld(t)
			id := w.roll(player, "hero-kai", "2d10+2", "Might", ModePublic, tc.faces[:2]...)
			w.faces = tc.faces[2:]
			got, err := w.bend(player, id, "hero-kai", BendReroll, tc.die)
			if err != nil {
				t.Fatal(err)
			}
			r := w.stored(id)
			vals := []int{r.Dice[0].Value, r.Dice[1].Value}
			if !reflect.DeepEqual(vals, tc.wantDice) || r.Total != tc.wantTotal || got.Total != tc.wantTotal || got.Note != tc.wantNote {
				t.Fatalf("dice %v total %d note %q", vals, r.Total, got.Note)
			}
			if r.Label != "Might" || r.Formula != "2d10+2" {
				t.Errorf("a reroll rewrote the label or formula: %q %q", r.Label, r.Formula)
			}
			if c := []string{r.Dice[0].Crit, r.Dice[1].Crit}; !reflect.DeepEqual(c, tc.wantCrit) {
				t.Errorf("crits = %v, want %v", c, tc.wantCrit)
			}
			if len(got.OldDice) != 2 || got.OldDice[tc.die].Value != tc.faces[tc.die] {
				t.Errorf("the roll as it fell was lost: %+v", got.OldDice)
			}
		})
	}
}

func TestBendRerollNeedsADieOfTheRoll(t *testing.T) {
	for _, die := range []int{-1, 2, 9} {
		w := newBendWorld(t)
		id := w.roll(player, "hero-kai", "2d10", "Might", ModePublic, 3, 4)
		if _, err := w.bend(player, id, "hero-kai", BendReroll, die); status(err) != http.StatusBadRequest {
			t.Errorf("die %d: err = %v, want 400", die, err)
		}
		if w.stored(id).BentAt != nil {
			t.Errorf("die %d: a refused reroll marked the roll", die)
		}
	}
}

// What may be bent and by whom. Every refusal is a plain sentence and leaves
// the roll as it was.
func TestBendRefusals(t *testing.T) {
	cases := []struct {
		name  string
		setup func(w *bendWorld) (rollID string)
		v     Viewer
		hero  string
		how   string
		code  int
		say   string
	}{
		{"a roll that is not a power roll", func(w *bendWorld) string {
			return w.roll(player, "hero-kai", "d20", "Perception", ModePublic, 7)
		}, player, "hero-kai", BendReroll, http.StatusConflict, "isn't a power roll"},
		{"two d10 under some other name", func(w *bendWorld) string {
			return w.roll(player, "hero-kai", "2d10", "Lucky guess, bane", ModePublic, 3, 4)
		}, player, "hero-kai", BendEdge, http.StatusConflict, "isn't a power roll"},
		{"a roll with no hero", func(w *bendWorld) string {
			return w.roll(player, "", "2d10", "Might, bane", ModePublic, 3, 4)
		}, player, "hero-kai", BendEdge, http.StatusConflict, "wasn't made for this hero"},
		{"a roll made for another hero", func(w *bendWorld) string {
			return w.roll(other, "hero-mara", "2d10", "Might, bane", ModePublic, 3, 4)
		}, player, "hero-kai", BendEdge, http.StatusConflict, "wasn't made for this hero"},
		{"someone else's public roll for the same hero", func(w *bendWorld) string {
			return w.roll(director, "hero-kai", "2d10", "Might, bane", ModePublic, 3, 4)
		}, player, "hero-kai", BendEdge, http.StatusForbidden, "your own roll"},
		{"a blind roll", func(w *bendWorld) string {
			return w.roll(player, "hero-kai", "2d10", "Might, bane", ModeBlind, 3, 4)
		}, player, "hero-kai", BendEdge, http.StatusConflict, "blind"},
		{"a roll that is gone", func(w *bendWorld) string { return "no-such-roll" }, player, "hero-kai", BendEdge, http.StatusNotFound, ""},
		{"someone else's hidden roll", func(w *bendWorld) string {
			return w.roll(other, "hero-mara", "2d10", "Might, bane", ModeGM, 3, 4)
		}, player, "hero-kai", BendEdge, http.StatusNotFound, ""},
		{"a roll too old", func(w *bendWorld) string {
			id := w.roll(player, "hero-kai", "2d10", "Might, bane", ModePublic, 3, 4)
			w.now = func() time.Time { return time.Date(2026, 10, 28, 12, 10, 1, 0, time.UTC) }
			return id
		}, player, "hero-kai", BendEdge, http.StatusConflict, "too old"},
		{"a bad way to bend", func(w *bendWorld) string {
			return w.roll(player, "hero-kai", "2d10", "Might, bane", ModePublic, 3, 4)
		}, player, "hero-kai", "swap", http.StatusBadRequest, "bends a roll"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newBendWorld(t)
			id := tc.setup(w)
			before := len(w.pub.got)
			_, err := w.bend(tc.v, id, tc.hero, tc.how, 0)
			if status(err) != tc.code || (tc.say != "" && !strings.Contains(err.Error(), tc.say)) {
				t.Fatalf("err = %v, want %d saying %q", err, tc.code, tc.say)
			}
			if r := w.stored(id); r.BentAt != nil || r.Bent != "" {
				t.Errorf("a refused bend marked the roll: %+v", r)
			}
			if len(w.pub.got) != before {
				t.Error("a refused bend was broadcast")
			}
		})
	}
}

// A roll exactly at the edge of the window can still be bent.
func TestBendWindowIncludesTenMinutes(t *testing.T) {
	w := newBendWorld(t)
	id := w.roll(player, "hero-kai", "2d10", "Might, bane", ModePublic, 3, 4)
	w.now = func() time.Time { return time.Date(2026, 10, 28, 12, 10, 0, 0, time.UTC) }
	if _, err := w.bend(player, id, "hero-kai", BendEdge, 0); err != nil {
		t.Fatal(err)
	}
}

// A Director may bend a roll a player made for their hero, and may not bend a
// roll made for no hero. A signed-out caller is refused.
func TestBendWho(t *testing.T) {
	w := newBendWorld(t)
	id := w.roll(player, "hero-kai", "2d10", "Might, bane", ModePublic, 3, 4)
	if _, err := w.bend(director, id, "hero-kai", BendEdge, 0); err != nil {
		t.Fatalf("a Director could not bend: %v", err)
	}
	id = w.roll(player, "hero-kai", "2d10", "Might, bane", ModePublic, 3, 4)
	if _, err := w.bend(Viewer{}, id, "hero-kai", BendEdge, 0); status(err) != http.StatusForbidden {
		t.Fatalf("signed out: %v", err)
	}
}

// A roll another app reported can never be bent: it has no hero and its dice
// were not the server's, whatever its label says.
func TestBendNeverTouchesAFoundryRoll(t *testing.T) {
	w := newBendWorld(t)
	id, _, err := w.Report(context.Background(), "c1", ReportInput{Origin: OriginFoundry, OriginID: "m1", RollerID: "u-player",
		RollerName: "Kai", Label: "Might, bane", Formula: "2d10-2", Dice: d([2]int{10, 3}, [2]int{10, 4}), Total: 5, Mode: ModePublic})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.bend(player, id, "hero-kai", BendEdge, 0); status(err) != http.StatusConflict {
		t.Fatalf("err = %v, want 409", err)
	}
	// A hero id forced onto the row still does not make it bendable.
	for i := range w.repo.rolls {
		w.repo.rolls[i].CharacterID = "hero-kai"
	}
	if _, err := w.bend(player, id, "hero-kai", BendEdge, 0); status(err) != http.StatusConflict {
		t.Fatalf("err = %v, want 409", err)
	}
	if r := w.stored(id); r.BentAt != nil || r.Total != 5 {
		t.Fatalf("the Foundry roll changed: %+v", r)
	}
}

// Without a power roll declared, or with no source wired, nothing bends.
func TestBendNeedsAPowerRoll(t *testing.T) {
	for name, src := range map[string]PowerRulesSource{"undeclared": fakePower{}, "unwired": nil} {
		t.Run(name, func(t *testing.T) {
			w := newBendWorld(t)
			id := w.roll(player, "hero-kai", "2d10", "Might, bane", ModePublic, 3, 4)
			w.power = src
			if _, err := w.bend(player, id, "hero-kai", BendEdge, 0); status(err) != http.StatusConflict {
				t.Fatalf("err = %v, want 409", err)
			}
		})
	}
}

// Two bends of one roll: one wins, the other is a 409, and the roll shows the
// winner's work only.
func TestBendOnceOnly(t *testing.T) {
	t.Run("one after the other", func(t *testing.T) {
		w := newBendWorld(t)
		id := w.roll(player, "hero-kai", "2d10+1", "Might, bane", ModePublic, 4, 5)
		if _, err := w.bend(player, id, "hero-kai", BendEdge, 0); err != nil {
			t.Fatal(err)
		}
		_, err := w.bend(player, id, "hero-kai", BendReroll, 0)
		if status(err) != http.StatusConflict || !strings.Contains(err.Error(), "already bent") {
			t.Fatalf("second bend: %v", err)
		}
		if r := w.stored(id); r.Label != "Might, edge" || r.Total != 14 {
			t.Errorf("stored = %+v", r)
		}
	})
	t.Run("at the same moment", func(t *testing.T) {
		w := newBendWorld(t)
		id := w.roll(player, "hero-kai", "2d10+1", "Might, bane", ModePublic, 4, 5)
		var inner error
		// The competing bend lands after this one has read the roll and before
		// it writes: the write must lose, not overwrite.
		w.repo.beforeBend = func() { _, inner = w.bend(player, id, "hero-kai", BendEdge, 0) }
		_, err := w.bend(player, id, "hero-kai", BendEdge, 0)
		if inner != nil {
			t.Fatalf("the first writer lost: %v", inner)
		}
		if status(err) != http.StatusConflict {
			t.Fatalf("the late writer: %v, want 409", err)
		}
		bent := 0
		for _, p := range w.pub.got {
			if p.v.Bent != "" {
				bent++
			}
		}
		if bent != 1 {
			t.Errorf("%d bends were broadcast, want 1", bent)
		}
	})
}

// The amended roll is sent to the audience its mode allows, as a roll, with
// the dice, total, label and note already in it.
func TestBendIsBroadcastToTheRollsAudience(t *testing.T) {
	cases := []struct {
		mode string
		want Audience
	}{
		{ModePublic, Audience{Everyone: true}},
		{ModeGM, Audience{Users: []string{"u-player"}}},
		{ModeSelf, Audience{Users: []string{"u-player"}, Strict: true}},
	}
	for _, tc := range cases {
		t.Run(tc.mode, func(t *testing.T) {
			w := newBendWorld(t)
			id := w.roll(player, "hero-kai", "2d10+1", "Might, bane", tc.mode, 4, 5)
			sentBefore := len(w.pub.got)
			if _, err := w.bend(player, id, "hero-kai", BendEdge, 0); err != nil {
				t.Fatal(err)
			}
			if len(w.pub.got) != sentBefore+1 {
				t.Fatalf("sent %d messages, want 1", len(w.pub.got)-sentBefore)
			}
			m := w.pub.got[len(w.pub.got)-1]
			if m.v.ID != id || m.v.Label != "Might, edge" || *m.v.Total != 14 || m.v.Bent != "Second wind: bane turned into an edge" || !reflect.DeepEqual(m.a, tc.want) {
				t.Fatalf("sent %+v to %+v", m.v, m.a)
			}
		})
	}
}

// A bend keeps the roll as it fell beside the new one.
func TestBendKeepsTheOriginal(t *testing.T) {
	w := newBendWorld(t)
	id := w.roll(player, "hero-kai", "2d10+1", "Might, bane", ModePublic, 4, 5)
	got, err := w.bend(player, id, "hero-kai", BendEdge, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got.OldLabel != "Might, bane" || got.OldTotal != 10 || got.RollID != id || got.How != BendEdge {
		t.Fatalf("bent = %+v", got)
	}
}

// The list read shows a roll's note and still does not name the hero.
func TestBendNoteReachesTheLogAndTheHeroStaysOut(t *testing.T) {
	w := newBendWorld(t)
	id := w.roll(player, "hero-kai", "2d10+1", "Might, bane", ModePublic, 4, 5)
	if _, err := w.bend(player, id, "hero-kai", BendEdge, 0); err != nil {
		t.Fatal(err)
	}
	page, err := w.List(context.Background(), "c1", other, "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Rolls) != 1 || page.Rolls[0].Bent == "" || page.Rolls[0].Label != "Might, edge" {
		t.Fatalf("page = %+v", page.Rolls)
	}
}

// A roll's bonus, less what its edge or bane added, must be the hero's own
// number for the characteristic named, as the sheet holds it now; any other
// bonus was typed in, and a card does not stretch it. Whatever cannot be
// checked is refused the same way.
func TestBendRefusesABonusTheSheetDoesNotHold(t *testing.T) {
	const say = "doesn't match the hero's sheet"
	cases := []struct {
		name  string
		setup func(w *bendWorld) string
		code  int
		say   string
	}{
		{"a bonus the sheet does not hold", func(w *bendWorld) string {
			id := w.roll(player, "hero-kai", "2d10+9", "Might, bane", ModePublic, 3, 4)
			w.sheet.stats["Might"] = 3 // the roll implies 11
			return id
		}, http.StatusConflict, say},
		{"a sheet that changed since the roll", func(w *bendWorld) string {
			id := w.roll(player, "hero-kai", "2d10+1", "Might, bane", ModePublic, 3, 4)
			w.sheet.stats["Might"] = 4
			return id
		}, http.StatusConflict, say},
		{"a characteristic the sheet has no number for", func(w *bendWorld) string {
			id := w.roll(player, "hero-kai", "2d10+1", "Might, bane", ModePublic, 3, 4)
			delete(w.sheet.stats, "Might")
			return id
		}, http.StatusConflict, say},
		{"another hero's sheet", func(w *bendWorld) string {
			id := w.roll(player, "hero-kai", "2d10+1", "Might, bane", ModePublic, 3, 4)
			w.sheet.hero = "hero-mara"
			return id
		}, http.StatusConflict, say},
		{"a plain power roll with a hero named", func(w *bendWorld) string {
			id := w.roll(player, "hero-kai", "2d10+9", "Power roll, bane", ModePublic, 3, 4)
			w.sheet.hero = "hero-kai"
			return id
		}, http.StatusConflict, say},
		{"a sheet that cannot be read", func(w *bendWorld) string {
			id := w.roll(player, "hero-kai", "2d10+1", "Might, bane", ModePublic, 3, 4)
			w.sheet.err = errors.New("db down")
			return id
		}, http.StatusInternalServerError, "could not be read"},
		{"a double bane that moves no bonus but a forged one", func(w *bendWorld) string {
			id := w.roll(player, "hero-kai", "2d10+5", "Might, double bane", ModePublic, 3, 4)
			w.sheet.stats["Might"] = 2
			return id
		}, http.StatusConflict, say},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newBendWorld(t)
			id := tc.setup(w)
			before := len(w.pub.got)
			_, err := w.bend(player, id, "hero-kai", BendEdge, 0)
			if status(err) != tc.code || !strings.Contains(err.Error(), tc.say) {
				t.Fatalf("err = %v, want %d saying %q", err, tc.code, tc.say)
			}
			if r := w.stored(id); r.BentAt != nil {
				t.Error("a refused bend marked the roll")
			}
			if len(w.pub.got) != before {
				t.Error("a refused bend was broadcast")
			}
		})
	}

	t.Run("no sheet source at all", func(t *testing.T) {
		w := newBendWorld(t)
		id := w.roll(player, "hero-kai", "2d10+1", "Might, bane", ModePublic, 3, 4)
		w.service.hero = nil
		if _, err := w.bend(player, id, "hero-kai", BendEdge, 0); status(err) != http.StatusConflict || !strings.Contains(err.Error(), say) {
			t.Fatalf("err = %v", err)
		}
	})

	// The sheet is read as the roller, with a Director's wider view only for a
	// Director's own roll.
	t.Run("whose eyes the sheet is read with", func(t *testing.T) {
		w := newBendWorld(t)
		id := w.roll(player, "hero-kai", "2d10+1", "Might, bane", ModePublic, 3, 4)
		if _, err := w.bend(director, id, "hero-kai", BendEdge, 0); err != nil {
			t.Fatal(err)
		}
		if got := w.sheet.asked; len(got) != 1 || got[0] != (sheetAsk{"u-player", "hero-kai", false}) {
			t.Errorf("asked %+v, want the player's sheet without GM sight", got)
		}
	})
}

// A deck whose reply was lost can ask which copy bent a roll.
func TestBentByNamesTheCopyThatBentTheRoll(t *testing.T) {
	w := newBendWorld(t)
	id := w.roll(player, "hero-kai", "2d10+1", "Might, bane", ModePublic, 4, 5)
	if got, ok, err := w.BentBy(context.Background(), "c1", id, "copy-1"); err != nil || ok || got != nil {
		t.Fatalf("an unbent roll: %v %v %v", got, ok, err)
	}
	if _, err := w.Bend(context.Background(), "c1", player, BendInput{RollID: id, HeroID: "hero-kai", CopyID: "copy-1", Card: "Second wind", How: BendEdge}); err != nil {
		t.Fatal(err)
	}
	got, ok, err := w.BentBy(context.Background(), "c1", id, "copy-1")
	if err != nil || !ok {
		t.Fatalf("the copy that bent it: %v %v", ok, err)
	}
	if got.Label != "Might, edge" || got.Total != 14 || got.OldLabel != "Might, bane" || got.OldTotal != 10 || got.Note == "" {
		t.Errorf("read back %+v", got)
	}
	if _, ok, _ := w.BentBy(context.Background(), "c1", id, "copy-2"); ok {
		t.Error("another copy was told it bent the roll")
	}
	if _, ok, _ := w.BentBy(context.Background(), "c1", id, ""); ok {
		t.Error("no copy at all matched")
	}
}
