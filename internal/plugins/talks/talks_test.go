package talks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// entries is a game system's negotiation in the shape its package ships.
func entries() []Entry {
	row := func(i, p float64) map[string]any { return map[string]any{"interest": i, "patience": p} }
	three := func(a, b, c map[string]any) map[string]any { return map[string]any{"t1": a, "t2": b, "t3": c} }
	line := "Power Roll + Reason, Intuition, or Presence"
	out := []Entry{
		{Slug: "attitude-hostile", Name: "Hostile", Description: "Opposed.", Properties: map[string]any{"kind": "attitude", "interest": 1.0, "patience": 2.0}},
		{Slug: "attitude-neutral", Name: "Neutral", Description: "Either way.", Properties: map[string]any{"kind": "attitude", "interest": 2.0, "patience": 3.0}},
		{Slug: "interest", Name: "Interest", Description: "How eager they are.", Properties: map[string]any{"kind": "rule", "minimum": 0.0, "maximum": 5.0}},
		{Slug: slugAppeal, Properties: map[string]any{"roll": line, "tiers": three(row(0, -1), row(1, -1), row(1, 0))}},
		{Slug: slugPlain, Properties: map[string]any{"roll": line, "tiers": three(row(-1, -1), row(0, -1), row(1, -1)),
			"natural": map[string]any{"rolls": []any{19.0, 20.0}, "patience": 0.0}, "repeat_tier": 1.0}},
		{Slug: slugRead, Properties: map[string]any{"tiers": three(row(0, -1), row(0, 0), row(0, 0))}},
		{Slug: slugReused, Properties: map[string]any{"interest": 0.0, "patience": -1.0}},
		{Slug: slugPitfall, Properties: map[string]any{"interest": -1.0, "patience": -1.0}},
		{Slug: slugLie, Properties: map[string]any{"interest": -1.0}},
		{Slug: slugLanguage, Properties: map[string]any{"patience_bonus": []any{map[string]any{"speakers": 1.0, "patience": 1.0}, map[string]any{"speakers": 3.0, "patience": 2.0}}}},
	}
	for _, m := range []string{"Greed", "Justice", "Protection"} {
		out = append(out, Entry{Slug: "motivation-" + strings.ToLower(m), Name: m, Description: "SECRETCARES-" + m + ".\n\nWith the pitfall, SECRETOFFENDS-" + m + ".", Properties: map[string]any{"kind": "motivation"}})
	}
	for i, a := range []string{"No, and...", "No.", "No, but...", "Yes, but...", "Yes.", "Yes, and..."} {
		out = append(out, Entry{Slug: fmt.Sprint("offer-interest-", i), Description: "SECRETOFFER.", Properties: map[string]any{"kind": "offer", "interest": float64(i), "response": a}})
	}
	return out
}

func test() Test {
	return Test{Tiers: []int{11, 16}, Critical: []int{19, 20}, Skill: 2,
		Stats: []Stat{{"might", "Might"}, {"reason", "Reason"}, {"intuition", "Intuition"}, {"presence", "Presence"}}}
}

func rules(t *testing.T) *Rules {
	t.Helper()
	r, ok := BuildRules("drawsteel", entries(), test())
	if !ok {
		t.Fatal("the rules did not build")
	}
	return r
}

// world is everything a service is built over, in memory.
type world struct {
	mu      sync.Mutex
	docs    map[string]json.RawMessage
	rules   *Rules
	page    Page
	opens   bool
	heroes  []Hero
	rolls   int
	made    Made
	rollErr error
	during  func()
	paused  bool
	news    []bool
	now     time.Time
}

func (w *world) get(k string) (json.RawMessage, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.docs[k], nil
}
func (w *world) Sheet(_ context.Context, c, e, s string) (json.RawMessage, error) {
	return w.get(c + e + s)
}
func (w *world) Live(_ context.Context, c, s string) (json.RawMessage, error) { return w.get(c + s) }
func (w *world) ChangeSheet(_ context.Context, c, e, s, _ string, fn func(json.RawMessage) ([]byte, []byte, error)) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	gm, pub, err := fn(w.docs[c+e+s])
	if err == nil {
		w.docs[c+e+s], w.docs["public"] = gm, pub
	}
	return err
}
func (w *world) ChangeLive(_ context.Context, c, s, _ string, fn func(json.RawMessage) ([]byte, error)) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	gm, err := fn(w.docs[c+s])
	if err == nil {
		w.docs[c+s] = gm
	}
	return err
}
func (w *world) Rules(context.Context, string) (*Rules, bool) { return w.rules, w.rules != nil }
func (w *world) Page(_ context.Context, _, id string) (Page, error) {
	if id != w.page.ID {
		return Page{}, apperror.NewNotFound("page not found")
	}
	return w.page, nil
}
func (w *world) MayOpen(_ context.Context, _, _ string, v Viewer) bool { return w.opens || v.Director }
func (w *world) List(context.Context, string) ([]Hero, error)          { return w.heroes, nil }
func (w *world) Roll(context.Context, string, Viewer, string, string, int) (Made, error) {
	w.mu.Lock()
	w.rolls++
	w.mu.Unlock()
	if w.during != nil {
		w.during()
	}
	return w.made, w.rollErr
}
func (w *world) Paused(context.Context, string) (bool, error) { return w.paused, nil }
func (w *world) Changed(_ string, everyone bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.news = append(w.news, everyone)
}

type sheets struct{}

func (sheets) Sheet(context.Context, string, string, string) ([]HeroStat, []HeroSkill, error) {
	two := 2
	return []HeroStat{{Key: "presence", Label: "Presence", Value: &two}, {Key: "might", Label: "Might", Value: &two}}, []HeroSkill{{Name: "Persuade", Talking: true}}, nil
}

type heroSource struct {
	*world
	sheets
}

func (h heroSource) Sheet(ctx context.Context, a, b, c string) ([]HeroStat, []HeroSkill, error) {
	return h.sheets.Sheet(ctx, a, b, c)
}

var (
	director = Viewer{UserID: "dm", Director: true}
	vessas   = Viewer{UserID: "p1", Name: "Pat"}
	torrens  = Viewer{UserID: "p2"}
)

func start(t *testing.T) (*world, *Service, *DirectorView) {
	t.Helper()
	w := &world{docs: map[string]json.RawMessage{}, rules: rules(t), page: Page{ID: "npc", Name: "Hadrun Ironmantle", Picture: "picpicpicpic", Players: true},
		opens: true, heroes: []Hero{{ID: "vessa", Name: "Vessa", Owner: "p1"}, {ID: "torren", Name: "Torren", Owner: "p2"}, {ID: "dmhero", Name: "Cody", Owner: "codm", Directs: true}},
		made: Made{Dice: []int{7, 6}, StatLabel: "Presence", StatValue: 2, Total: 17, Natural: 13}, now: time.Date(2026, 1, 1, 20, 0, 0, 0, time.UTC)}
	s := NewService(Deps{Store: w, Rules: w, Pages: w, Heroes: heroSource{world: w}, Roller: w, Pauses: w, Publisher: w, Now: func() time.Time { return w.now }})
	d := &DirectorView{}
	for _, a := range []Act{{Do: "set", Pick: "protection", As: "cares"}, {Do: "set", Pick: "justice", As: "cares"}, {Do: "set", Pick: "greed", As: "offends"}} {
		a.Rev = d.Rev
		d = do(t, s, a)
	}
	d, err := s.Start(context.Background(), "c", "npc", director, false)
	if err != nil {
		t.Fatal(err)
	}
	return w, s, d
}

func do(t *testing.T, s *Service, a Act) *DirectorView {
	t.Helper()
	d, err := s.Do(context.Background(), "c", "npc", director, a)
	if err != nil {
		t.Fatalf("%+v: %v", a, err)
	}
	return d
}

func code(err error) int {
	if err == nil {
		return 200
	}
	return apperror.SafeCode(err)
}

func TestBuildRules(t *testing.T) {
	r := rules(t)
	if got := []string{r.Stats[0].Key, r.Stats[1].Key, r.Stats[2].Key}; !slices.Equal(got, []string{"reason", "intuition", "presence"}) || len(r.Stats) != 3 {
		t.Errorf("stats = %v, want only those the test names", r.Stats)
	}
	if m, _ := r.motivation("greed"); m.Cares != "SECRETCARES-Greed." || m.Offends != "With the pitfall, SECRETOFFENDS-Greed." {
		t.Errorf("greed = %+v", m)
	}
	for _, drop := range []string{slugAppeal, slugPlain, slugReused, slugPitfall, slugLie, slugRead, "interest", "offer-interest-3"} {
		kept := slices.DeleteFunc(entries(), func(e Entry) bool { return e.Slug == drop })
		if _, ok := BuildRules("x", kept, test()); ok {
			t.Errorf("a system without %s must not offer a talk", drop)
		}
	}
	if _, ok := BuildRules("x", nil, Test{}); ok {
		t.Error("a system with nothing must not offer a talk")
	}
}

// TestArgue walks every row of every kind of argument.
func TestArgue(t *testing.T) {
	tests := []struct {
		name         string
		act          Act
		first        []Act
		interest     int
		patience     int
		wantCode     int
		keepsUnsaved bool
	}{
		{name: "motivation low", act: Act{Pick: "protection", Tier: 1}, interest: 2, patience: 2},
		{name: "motivation middle", act: Act{Pick: "protection", Tier: 2}, interest: 3, patience: 2},
		{name: "motivation high", act: Act{Pick: "protection", Tier: 3}, interest: 3, patience: 3},
		{name: "so good it needs no roll", act: Act{Pick: "protection", Great: true}, interest: 3, patience: 3},
		{name: "motivation again", first: []Act{{Pick: "protection", Tier: 3}}, act: Act{Pick: "protection"}, interest: 3, patience: 2},
		{name: "pitfall", act: Act{Pick: "greed"}, interest: 1, patience: 2},
		{name: "pitfall ignores a roll", act: Act{Pick: "greed", Tier: 3}, interest: 1, patience: 2},
		{name: "nothing low", act: Act{Pick: "none", Tier: 1}, interest: 1, patience: 2},
		{name: "nothing middle", act: Act{Pick: "none", Tier: 2}, interest: 2, patience: 2},
		{name: "nothing high", act: Act{Pick: "none", Tier: 3}, interest: 3, patience: 2},
		{name: "nothing, natural 19", act: Act{Pick: "none", Tier: 3, Natural: true}, interest: 3, patience: 3},
		{name: "same argument again", first: []Act{{Pick: "none", Tier: 2}}, act: Act{Pick: "none", Same: true}, interest: 1, patience: 1},
		{name: "same before any", act: Act{Pick: "none", Same: true}, wantCode: 422},
		{name: "reading low", act: Act{Pick: "read", Tier: 1}, interest: 2, patience: 2},
		{name: "reading high", act: Act{Pick: "read", Tier: 3}, interest: 2, patience: 3},
		{name: "reading twice", first: []Act{{Pick: "read", Tier: 3}}, act: Act{Pick: "read", Tier: 3}, wantCode: 409},
		{name: "no row", act: Act{Pick: "none"}, wantCode: 422},
		{name: "not set on them", act: Act{Pick: "legacy", Tier: 3}, wantCode: 422},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, s, d := start(t)
			for _, a := range append(tt.first, tt.act) {
				a.Do, a.Hero, a.Rev = "argue", "vessa", d.Rev
				next, err := s.Do(context.Background(), "c", "npc", director, a)
				if err != nil {
					if got := code(err); got != tt.wantCode {
						t.Fatalf("code %d (%v), want %d", got, err, tt.wantCode)
					}
					return
				}
				d = next
			}
			if tt.wantCode != 0 {
				t.Fatal("was accepted")
			}
			if d.Interest != tt.interest || d.Patience != tt.patience {
				t.Errorf("meters %d/%d, want %d/%d", d.Interest, d.Patience, tt.interest, tt.patience)
			}
		})
	}
}

// TestUndoIsExact makes random changes and takes each back: the document must
// be what it was, read afresh from the store each time.
func TestUndoIsExact(t *testing.T) {
	core := func(d *DirectorView) string {
		b, _ := json.Marshal([]any{d.Interest, d.Patience, d.Attitude.Slug, d.Over, d.Speakers, d.Repeat, d.Options, d.Offer})
		return string(b)
	}
	acts := []Act{{Do: "argue", Pick: "protection", Tier: 2}, {Do: "tell", Pick: "protection", Known: true}, {Do: "argue", Pick: "greed"}, {Do: "lie"}}
	extra := []Act{{Do: "set", Pick: "legacy"}, {Do: "set", Pick: "greed", As: "cares"}, {Do: "speakers", Number: 3}, {Do: "interest", Number: 4}, {Do: "patience", Number: 1},
		{Do: "argue", Pick: "none", Tier: 1}, {Do: "argue", Pick: "read", Tier: 2}, {Do: "over"}, {Do: "attitude", Pick: "hostile"}}
	for i := range extra {
		_, s, d := start(t)
		seq := append(slices.Clone(acts), extra[i:]...)
		var seen []string
		for _, a := range seq {
			before := core(d)
			a.Hero, a.Rev = "vessa", d.Rev
			next, err := s.Do(context.Background(), "c", "npc", director, a)
			if err != nil {
				continue
			}
			if core(next) == before && a.Do != "argue" {
				d = next
				continue // setting a meter to what it is leaves nothing to undo
			}
			if len(seen) == keepUndo {
				seen = seen[1:]
			}
			seen, d = append(seen, before), next
		}
		if len(seen) < 4 {
			t.Fatalf("only %d changes were made", len(seen))
		}
		for n := len(seen) - 1; n >= 0; n-- {
			d = do(t, s, Act{Do: "undo", Rev: d.Rev})
			if got := core(d); got != seen[n] {
				t.Fatalf("run %d, undo to %d:\n got %s\nwant %s", i, n, got, seen[n])
			}
		}
	}
}

func TestTwoDirectorsAtOnceCountOnce(t *testing.T) {
	_, s, d := start(t)
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = s.Do(context.Background(), "c", "npc", director, Act{Do: "argue", Hero: "vessa", Pick: "protection", Tier: 2, Rev: d.Rev})
		})
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		} else if code(err) != http.StatusConflict {
			t.Errorf("refused with %v", err)
		}
	}
	now, _ := s.Director(context.Background(), "c", "npc", director)
	if ok != 1 || now.Interest != 3 || now.Patience != 2 {
		t.Errorf("%d counted, meters %d/%d; want 1 and 3/2", ok, now.Interest, now.Patience)
	}
}

func ask(t *testing.T, s *Service, d *DirectorView, pick string) *AskView {
	t.Helper()
	do(t, s, Act{Do: "ask", Hero: "vessa", Pick: pick, Rev: d.Rev})
	p, err := s.Player(context.Background(), "c", vessas)
	if err != nil || p.Ask == nil {
		t.Fatalf("no ask: %v", err)
	}
	return p.Ask
}

func TestRollCountsOnce(t *testing.T) {
	w, s, d := start(t)
	a := ask(t, s, d, "protection")
	var wg sync.WaitGroup
	oks := make([]*RollView, 6)
	for i := range oks {
		wg.Go(func() {
			oks[i], _ = s.Roll(context.Background(), "c", vessas, RollInput{Ask: a.ID, Stat: "presence", Skill: "persuade"})
		})
	}
	wg.Wait()
	oks = slices.DeleteFunc(oks, func(v *RollView) bool { return v == nil })
	if w.rolls != 1 || len(oks) != 1 {
		t.Fatalf("%d rolls were made and %d answered; want 1 and 1", w.rolls, len(oks))
	}
	if oks[0].Row != 3 || oks[0].Roll.Total != 17 || oks[0].Roll.Skill != "Persuade" {
		t.Errorf("roll = %+v", oks[0])
	}
	if _, err := s.Roll(context.Background(), "c", vessas, RollInput{Ask: a.ID, Stat: "presence"}); code(err) != http.StatusConflict {
		t.Errorf("a later press: %v", err)
	}
	now, _ := s.Director(context.Background(), "c", "npc", director)
	if now.Interest != 3 || now.Patience != 3 || now.Ask != nil || len(now.Turns) != 1 {
		t.Errorf("after: %d/%d ask %v turns %d", now.Interest, now.Patience, now.Ask, len(now.Turns))
	}
}

func TestRollRefusals(t *testing.T) {
	good := RollInput{Stat: "presence"}
	tests := []struct {
		name  string
		as    Viewer
		in    RollInput
		setup func(*world, *Service, *DirectorView)
		code  int
	}{
		{name: "another player", as: torrens, in: good, code: 409},
		{name: "a stranger", as: Viewer{}, in: good, code: 409},
		{name: "the Director", as: director, in: good, code: 409},
		{name: "wrong ask", as: vessas, in: RollInput{Ask: "nope", Stat: "presence"}, code: 409},
		{name: "a characteristic the test doesn't take", as: vessas, in: RollInput{Stat: "might"}, code: 422},
		{name: "a skill they don't have", as: vessas, in: RollInput{Stat: "presence", Skill: "Magic"}, code: 422},
		{name: "table paused", as: vessas, in: good, code: 409, setup: func(w *world, _ *Service, _ *DirectorView) { w.paused = true }},
		{name: "hero given away since", as: vessas, in: good, code: 409, setup: func(w *world, _ *Service, _ *DirectorView) { w.heroes[0].Owner = "p2" }},
		{name: "taken back", as: vessas, in: good, code: 409, setup: func(_ *world, s *Service, d *DirectorView) {
			_, _ = s.Do(context.Background(), "c", "npc", director, Act{Do: "unask", Rev: d.Rev + 1})
		}},
		{name: "talk ended", as: vessas, in: good, code: 409, setup: func(_ *world, s *Service, _ *DirectorView) { _ = s.End(context.Background(), "c", director) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, s, d := start(t)
			a := ask(t, s, d, "none")
			if tt.setup != nil {
				tt.setup(w, s, d)
			}
			if tt.in.Ask == "" {
				tt.in.Ask = a.ID
			}
			_, err := s.Roll(context.Background(), "c", tt.as, tt.in)
			if code(err) != tt.code {
				t.Errorf("got %d (%v), want %d", code(err), err, tt.code)
			}
			w.paused = false
			now, _ := s.Director(context.Background(), "c", "npc", director)
			if w.rolls != 0 || now.Interest != 2 || now.Patience != 3 {
				t.Errorf("%d rolls, meters %d/%d: a refused roll changed something", w.rolls, now.Interest, now.Patience)
			}
		})
	}
}

func TestFailedRollCanBeMadeAgain(t *testing.T) {
	w, s, d := start(t)
	a := ask(t, s, d, "none")
	w.rollErr = errors.New("the roll log is down")
	if _, err := s.Roll(context.Background(), "c", vessas, RollInput{Ask: a.ID, Stat: "presence"}); err == nil {
		t.Fatal("no error")
	}
	w.rollErr = nil
	if _, err := s.Roll(context.Background(), "c", vessas, RollInput{Ask: a.ID, Stat: "presence"}); err != nil {
		t.Fatal(err)
	}
}

// TestDirectorMovesOnWhileDiceRoll: the roll that lands late changes nothing.
func TestDirectorMovesOnWhileDiceRoll(t *testing.T) {
	w, s, d := start(t)
	a := ask(t, s, d, "none")
	w.during = func() { do(t, s, Act{Do: "argue", Hero: "torren", Pick: "greed", Rev: d.Rev + 1}) }
	if _, err := s.Roll(context.Background(), "c", vessas, RollInput{Ask: a.ID, Stat: "presence"}); code(err) != 409 {
		t.Fatalf("got %v", err)
	}
	now, _ := s.Director(context.Background(), "c", "npc", director)
	if now.Interest != 1 || now.Patience != 2 || len(now.Turns) != 1 {
		t.Errorf("meters %d/%d, %d turns", now.Interest, now.Patience, len(now.Turns))
	}
}

// TestPlayersNeverGetTheNumbers reads everything a player is sent at every
// point of a talk and looks for what is the Director's.
func TestPlayersNeverGetTheNumbers(t *testing.T) {
	w, s, d := start(t)
	w.opens = false
	check := func(at string, v any) {
		t.Helper()
		b, _ := json.Marshal(v)
		low := strings.ToLower(string(b))
		for _, bad := range []string{"secret", "greed", "justice", "protection", "interest", "patience\"", "attitude", "motivation", "pitfall", "npc", "yes, ", "no, "} {
			if strings.Contains(low, bad) {
				t.Errorf("%s: a player was sent %q in %s", at, bad, b)
			}
		}
	}
	look := func(at string) {
		t.Helper()
		for _, v := range []Viewer{vessas, torrens, {UserID: "scribe"}, {}} {
			p, err := s.Player(context.Background(), "c", v)
			if err != nil {
				t.Fatal(err)
			}
			check(at, p)
			if v.UserID != "p1" && p.Ask != nil {
				t.Errorf("%s: %q was sent someone else's roll", at, v.UserID)
			}
		}
		check(at+" (page's public half)", w.docs["public"])
	}
	w.docs["public"] = nil
	look("start")
	var rows []string
	for _, pick := range []string{"protection", "none"} {
		a := ask(t, s, d, pick)
		b, _ := json.Marshal([]any{a.Rows, a.Stats, a.Skills, a.Reading, a.Hero, a.SkillValue})
		rows = append(rows, string(b))
		w.docs["public"] = nil
		look("asked")
		r, err := s.Roll(context.Background(), "c", vessas, RollInput{Ask: a.ID, Stat: "presence"})
		if err != nil {
			t.Fatal(err)
		}
		check("rolled", r)
		w.docs["public"] = nil
		look("after")
		d, _ = s.Director(context.Background(), "c", "npc", director)
	}
	if rows[0] != rows[1] {
		t.Errorf("the ask differs between a motivation and nothing:\n%s\n%s", rows[0], rows[1])
	}
	d = do(t, s, Act{Do: "tell", Pick: "protection", Known: true, Rev: d.Rev})
	p, _ := s.Player(context.Background(), "c", torrens)
	if len(p.Known) != 1 || p.Known[0].Name != "Protection" {
		t.Errorf("known = %+v", p.Known)
	}
	if !strings.Contains(string(w.docs["public"]), `"motivationsFound":["Protection"]`) || strings.Contains(string(w.docs["public"]), "Justice") {
		t.Errorf("public half = %s", w.docs["public"])
	}
	do(t, s, Act{Do: "undo", Rev: d.Rev})
	if p, _ = s.Player(context.Background(), "c", torrens); len(p.Known) != 0 {
		t.Error("undo did not take back what players were told")
	}
}

// playerFields is every field a player may ever be sent. Adding one is a
// decision about what players see, so it is made here too.
func TestPlayerViewFields(t *testing.T) {
	want := map[string][]string{
		"PlayerView": {"On", "Name", "Short", "Link", "Picture", "Near", "Candle", "Manner", "Over", "Known", "Heroes", "Ask", "Paused"},
		"RollView":   {"Roll", "Row", "Words", "Talk"},
		"Roll":       {"Dice", "Stat", "StatValue", "Skill", "SkillValue", "Total"},
		"AskView":    {"ID", "Hero", "Reading", "Stats", "Skills", "SkillValue", "Rows"},
		"Known":      {"Name", "Offends", "Text"},
	}
	for _, v := range []any{PlayerView{}, RollView{}, Roll{}, AskView{}, Known{}} {
		ty := reflect.TypeOf(v)
		var got []string
		for i := range ty.NumField() {
			got = append(got, ty.Field(i).Name)
		}
		if !slices.Equal(got, want[ty.Name()]) {
			t.Errorf("%s has %v, want %v", ty.Name(), got, want[ty.Name()])
		}
	}
}

func TestOnlyDirectorsRunIt(t *testing.T) {
	_, s, d := start(t)
	ctx := context.Background()
	for _, v := range []Viewer{vessas, {UserID: "scribe"}, {}} {
		_, err1 := s.Director(ctx, "c", "npc", v)
		_, err2 := s.Do(ctx, "c", "npc", v, Act{Do: "argue", Pick: "greed", Rev: d.Rev})
		_, err3 := s.Start(ctx, "c", "npc", v, true)
		err4 := s.End(ctx, "c", v)
		for i, err := range []error{err1, err2, err3, err4} {
			if code(err) != 404 {
				t.Errorf("%q, call %d: %v, want 404", v.UserID, i, err)
			}
		}
	}
}

func TestHiddenPage(t *testing.T) {
	w, s, _ := start(t)
	ctx := context.Background()
	w.page.Players, w.opens = false, false
	// Hidden after the talk began: it leaves players' screens.
	if p, _ := s.Player(ctx, "c", vessas); p.On {
		t.Error("a page hidden mid-talk still shows")
	}
	if _, err := s.DirectorPicture(ctx, "c", "npc", vessas); code(err) != 404 {
		t.Errorf("a player asking for the Director's picture: %v, want 404", err)
	}
	if _, err := s.Picture(ctx, "c"); code(err) != 404 {
		t.Errorf("its picture: %v", err)
	}
	if _, err := s.Start(ctx, "c", "npc", director, false); code(err) != 409 {
		t.Errorf("started without the warning: %v", err)
	}
	if _, err := s.Start(ctx, "c", "npc", director, true); err != nil {
		t.Fatal(err)
	}
	p, _ := s.Player(ctx, "c", vessas)
	if !p.On || p.Name != "Hadrun Ironmantle" || p.Link != "" || p.Picture == "" {
		t.Errorf("view = %+v", p)
	}
	if err := s.End(ctx, "c", director); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Picture(ctx, "c"); code(err) != 404 {
		t.Errorf("the picture outlived the talk: %v", err)
	}
}

func TestHands(t *testing.T) {
	w, s, d := start(t)
	ctx := context.Background()
	if _, err := s.Hand(ctx, "c", vessas, "torren", true); code(err) != 403 {
		t.Errorf("someone else's hero: %v", err)
	}
	w.paused = true
	if _, err := s.Hand(ctx, "c", vessas, "vessa", true); code(err) != 409 {
		t.Errorf("while paused: %v", err)
	}
	w.paused = false
	if p, err := s.Hand(ctx, "c", vessas, "vessa", true); err != nil || !p.Heroes[0].Hand {
		t.Fatalf("%v %+v", err, p)
	}
	d = do(t, s, Act{Do: "argue", Hero: "vessa", Pick: "protection", Tier: 1, Rev: d.Rev})
	if d.Heroes[0].Hand {
		t.Error("the hand stayed up after they spoke")
	}
}

func TestEndsAndExpires(t *testing.T) {
	w, s, d := start(t)
	d = do(t, s, Act{Do: "interest", Number: 1, Rev: d.Rev})
	d = do(t, s, Act{Do: "argue", Hero: "vessa", Pick: "greed", Rev: d.Rev})
	if !d.Over || d.Interest != 0 {
		t.Fatalf("over %v at %d", d.Over, d.Interest)
	}
	if _, err := s.Do(context.Background(), "c", "npc", director, Act{Do: "argue", Hero: "vessa", Pick: "protection", Tier: 3, Rev: d.Rev}); code(err) != 409 {
		t.Errorf("argued after the end: %v", err)
	}
	w.now = w.now.Add(lasts + time.Minute)
	if p, _ := s.Player(context.Background(), "c", vessas); p.On {
		t.Error("a forgotten talk is still on")
	}
}

func TestNoRulesIsNoTalk(t *testing.T) {
	w, s, _ := start(t)
	w.rules = nil
	if p, err := s.Player(context.Background(), "c", vessas); err != nil || p.On {
		t.Errorf("%v %+v", err, p)
	}
	if _, err := s.Director(context.Background(), "c", "npc", director); code(err) != 404 {
		t.Errorf("%v", err)
	}
}

// TestOldRecordKeepsWorking: a record the package's own box wrote is run as it
// stands, and keeps the fields that box reads.
func TestOldRecordKeepsWorking(t *testing.T) {
	w, s, _ := start(t)
	w.docs["cnpcdrawsteel"] = json.RawMessage(`{"attitude":"hostile","interest":3,"patience":2,"impression":4,"motivations":["justice","gone"],"pitfalls":["greed"],
		"found":{"motivations":["justice"],"pitfalls":[]},"used":["justice"],"speakers":1,"languageApplied":1,"shown":true,"over":false,"log":[{"at":"x","text":"old line"}]}`)
	d, err := s.Director(context.Background(), "c", "npc", director)
	if err != nil || d.Interest != 3 || d.Patience != 2 || d.Attitude.Slug != "hostile" || len(d.Options) != 4 || !d.Options[0].Told {
		t.Fatalf("%v %+v", err, d)
	}
	do(t, s, Act{Do: "argue", Hero: "vessa", Pick: "none", Tier: 2, Rev: d.Rev})
	var got map[string]any
	_ = json.Unmarshal(w.docs["cnpcdrawsteel"], &got)
	if got["impression"] != 4.0 || got["shown"] != false || got["patience"] != 1.0 || len(got["log"].([]any)) != 2 {
		t.Errorf("record = %v", got)
	}
}

// TestDocumentStaysSmall fills a talk to its limits with the longest names.
func TestDocumentStaysSmall(t *testing.T) {
	w, s, d := start(t)
	w.heroes[0].Name = strings.Repeat("Ω", 200)
	w.made.StatLabel = "Intuition"
	for i := range 60 {
		d = do(t, s, Act{Do: "patience", Number: 3 + i%2, Rev: d.Rev})
		d = do(t, s, Act{Do: "interest", Number: 2 + i%2, Rev: d.Rev})
		a := ask(t, s, d, "none")
		if _, err := s.Roll(context.Background(), "c", vessas, RollInput{Ask: a.ID, Stat: "intuition", Skill: "Persuade"}); err != nil {
			t.Fatal(err)
		}
		d, _ = s.Director(context.Background(), "c", "npc", director)
	}
	if n := len(w.docs["cnpcdrawsteel"]); n > 14*1024 {
		t.Errorf("the document is %d bytes, too near the 16 KiB half", n)
	}
}

func TestShortNames(t *testing.T) {
	for in, want := range map[string]string{"Hadrun Ironmantle": "Hadrun", "The Duke": "The Duke", "Lady Maera": "Lady Maera", "Mim": "Mim", "Al Two": "Al Two", "": ""} {
		if got := short(in); got != want {
			t.Errorf("short(%q) = %q, want %q", in, got, want)
		}
	}
}
