package questions

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

var (
	dm     = Viewer{UserID: "u-dm", VisibilityRole: permissions.RoleOwner}
	alice  = Viewer{UserID: "u-alice", VisibilityRole: permissions.RolePlayer}
	bob    = Viewer{UserID: "u-bob", VisibilityRole: permissions.RolePlayer}
	ctx    = context.Background()
	layers = []Line{{ID: "l1", Text: "It is drake blood."}, {ID: "l2", Text: "The drake was touched by the Red Tide."}, {ID: "l3", Text: "It stirs near Saatraaol's own blood."}, {ID: "l4", Text: "It was left here on purpose."}}
	wrongs = []Line{{ID: "w1", Text: "Troll blood. It closes wounds."}, {ID: "w2", Text: "Wyvern venom."}}
	angles = []Angle{{ID: "a1", Text: "Heat a drop"}, {ID: "a2", Text: "Taste it"}, {ID: "a3", Text: "Ask the hedge-witch", Note: "edge, in town"}}
)

// rig is a service with dice that come out of a queue, so a test chooses
// the roll.
type rig struct {
	*service
	dice []int
}

func (r *rig) next(n int) { r.dice = append(r.dice, n) }

func newRig(plain bool) *rig {
	g := &rig{}
	repo := newMemRepo()
	heroes := fakeHeroes{claimed: map[string][]Hero{"u-alice": {{ID: "h-saat", Name: "Saatraaol"}}, "u-bob": {{ID: "h-vel", Name: "Velka"}}}}
	sheets := fakeSheets{stat: map[string]int{"h-saat": 3, "h-vel": 0}, skills: map[string][]string{"h-saat": {"Alchemy"}}}
	g.service = NewService(repo, newFakePages(), fakeCal{ok: true}, heroes, sheets, fakeRules{plain: plain}).(*service)
	g.service.now = func() time.Time { return time.Date(2026, 12, 13, 20, 0, 0, 0, time.UTC) }
	g.service.roll = func(int) int {
		n := g.dice[0]
		g.dice = g.dice[1:]
		return n
	}
	return g
}

func intp(n int) *int { return &n }

func statusOf(err error) int {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	return 0
}

func setup() SaveInput {
	return SaveInput{Name: "What is this blood?", Shown: true,
		Test:   Test{Characteristic: "reason", Difficulty: "hard", Skills: []string{"Magic", "alchemy"}},
		Layers: layers, Wrong: wrongs, Angles: angles}
}

func (g *rig) question(t *testing.T, in SaveInput) *Question {
	t.Helper()
	q, err := g.Create(ctx, "c1", "page1", dm, in)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	return q
}

// try rolls dice a and b for hero h with the angle, as v.
func (g *rig) try(t *testing.T, v Viewer, q *Question, hero, angle string, a, b int) (*TryResult, error) {
	t.Helper()
	g.next(a)
	g.next(b)
	cur, _, err := g.repo.Get(ctx, "c1", q.ID)
	if err != nil {
		t.Fatal(err)
	}
	return g.Try(ctx, "c1", q.ID, v, TryInput{Hero: hero, Angle: angle, Version: intp(cur.Version)})
}

func TestTryResultsRevealAndHandOut(t *testing.T) {
	// Saatraaol has Reason 3 and Alchemy, so the roll is dice + 3 + 2 when the
	// question names Alchemy; the plain difficulty uses the system's plain tiers.
	cases := []struct {
		name       string
		difficulty string
		skills     []string
		a, b       int
		result     string
		layers     int
		wrong      int
		reward     bool
	}{
		{"hard, low: fail with a consequence", "hard", nil, 1, 2, systems.TestFailCost, 0, 1, false},
		{"easy, low: plain fail", "easy", nil, 1, 2, systems.TestFail, 0, 1, false},
		{"hard, middle: success at a cost reveals one", "hard", nil, 5, 5, systems.TestSuccessCost, 1, 0, false},
		{"hard, high: success reveals two", "hard", nil, 7, 8, systems.TestSuccess, 2, 0, false},
		{"easy, high: success with a reward reveals two", "easy", nil, 7, 8, systems.TestSuccessReward, 2, 0, true},
		{"a natural 20 is a reward at any difficulty", "hard", nil, 10, 10, systems.TestSuccessReward, 2, 0, true},
		{"the skill's +2 lifts the total over a line", "hard", []string{"alchemy"}, 4, 4, systems.TestSuccessCost, 1, 0, false},
		{"a skill the sheet lacks adds nothing", "hard", []string{"Smithing"}, 4, 4, systems.TestFailCost, 0, 1, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newRig(false)
			in := setup()
			in.Test.Difficulty, in.Test.Skills = tc.difficulty, tc.skills
			q := g.question(t, in)
			res, err := g.try(t, dm, q, "h-saat", "a1", tc.a, tc.b)
			if err != nil {
				t.Fatalf("try: %v", err)
			}
			if res.Result != tc.result {
				t.Fatalf("result = %s (total %d), want %s", res.Result, res.Rolled.Total, tc.result)
			}
			got := res.Question
			nl, nw := 0, 0
			for _, l := range got.Layers {
				if l.Revealed {
					nl++
				}
			}
			for _, w := range got.Wrong {
				if w.Handed {
					nw++
				}
			}
			if nl != tc.layers || nw != tc.wrong || len(got.Learned) != tc.layers+tc.wrong {
				t.Errorf("layers %d wrong %d learned %d, want %d and %d", nl, nw, len(got.Learned), tc.layers, tc.wrong)
			}
			last := got.Tries[len(got.Tries)-1]
			if last.Reward != tc.reward || last.Hero != "Saatraaol" || last.Angle != "Heat a drop" || last.DateLabel != "14 Sanguin 812" || len(last.Dice) != 2 {
				t.Errorf("try not recorded fully: %+v", last)
			}
		})
	}
}

func TestPlainTiersWhenSystemHasNoTestsBlock(t *testing.T) {
	g := newRig(true)
	in := setup()
	in.Test.Difficulty = ""
	q := g.question(t, in)
	// 1+2+3 = 6 is the lowest tier: a plain fail hands out a wrong answer.
	res, err := g.try(t, dm, q, "h-saat", "a1", 1, 2)
	if err != nil || res.Result != systems.TestFail || len(res.Question.Learned) != 1 || res.Question.Wrong[0].Handed != true {
		t.Fatalf("plain fail: %+v %v", res, err)
	}
	if _, err := g.Create(ctx, "c1", "page1", dm, setup()); statusOf(err) != 422 && statusOf(err) != 400 {
		t.Errorf("a difficulty the system doesn't have is refused, got %v", err)
	}
	// 7+8+3 = 18 is the top tier: success with a reward, no skill bonus.
	res, err = g.try(t, dm, q, "h-saat", "a2", 7, 8)
	if err != nil || res.Result != systems.TestSuccessReward || res.Rolled.Skill != 0 {
		t.Fatalf("plain top: %+v %v", res, err)
	}
}

func TestWrongAnswersGoOutInOrderThenNothing(t *testing.T) {
	g := newRig(false)
	q := g.question(t, setup())
	var texts []string
	for i, angle := range []string{"a1", "a2", "a3"} {
		res, err := g.try(t, dm, q, "h-vel", angle, 1, 1)
		if err != nil {
			t.Fatal(err)
		}
		q = res.Question
		if i < 2 {
			if len(q.Learned) != i+1 {
				t.Fatalf("try %d: learned %d", i, len(q.Learned))
			}
			texts = append(texts, q.Wrong[i].Text)
		} else if len(q.Learned) != 2 || len(q.Tries[2].Learned) != 0 || q.Tries[2].Result != systems.TestFailCost {
			t.Fatalf("with none left nothing is learned, but the try is kept: %+v", q.Tries[2])
		}
	}
	if !q.Wrong[0].Handed || !q.Wrong[1].Handed || q.Wrong[0].Hero != "Velka" || texts[0] != wrongs[0].Text {
		t.Errorf("wrong answers out of order: %+v", q.Wrong)
	}
}

func TestEachAngleIsUsedOnce(t *testing.T) {
	g := newRig(false)
	q := g.question(t, setup())
	if _, err := g.try(t, dm, q, "h-saat", "a1", 5, 5); err != nil {
		t.Fatal(err)
	}
	for name, angle := range map[string]string{"used": "a1", "unknown": "nope", "none": ""} {
		if _, err := g.try(t, dm, q, "h-saat", angle, 5, 5); statusOf(err) != 422 && statusOf(err) != 400 {
			t.Errorf("%s angle: got %v", name, err)
		}
	}
	// The refused tries rolled and discarded nothing that was kept.
	list, _ := g.ListForPage(ctx, "c1", "page1", dm)
	if len(list.Questions[0].Tries) != 1 {
		t.Errorf("tries = %d, want 1", len(list.Questions[0].Tries))
	}
}

func TestPlayerRollsOnlyForAClaimedHero(t *testing.T) {
	g := newRig(false)
	q := g.question(t, setup())
	if _, err := g.try(t, alice, q, "h-vel", "a1", 5, 5); statusOf(err) != 403 {
		t.Errorf("a hero another player claimed: %v", err)
	}
	if _, err := g.try(t, alice, q, "h-nobody", "a1", 5, 5); statusOf(err) != 403 {
		t.Errorf("an unknown hero: %v", err)
	}
	if _, err := g.try(t, alice, q, "", "a1", 5, 5); statusOf(err) != 403 {
		t.Errorf("no hero: %v", err)
	}
	g.dice = nil
	res, err := g.try(t, alice, q, "h-saat", "a1", 5, 5)
	if err != nil || res.Player == nil || res.Question != nil || res.Result != "" || res.Label != "" {
		t.Fatalf("own hero: %+v %v", res, err)
	}
	if res.Rolled.Total != 0 || res.Rolled.Stat != 0 || res.Rolled.Skill != 0 || len(res.Rolled.Dice) != 2 {
		t.Errorf("a player's answer holds more than the dice: %+v", res.Rolled)
	}
	if b, _ := json.Marshal(res); strings.Contains(string(b), `"total"`) {
		t.Errorf("a player's try answer carries the total: %s", b)
	}
	g.dice = nil
	if dres, err := g.try(t, dm, q, "h-vel", "a2", 5, 5); err != nil {
		t.Errorf("the DM tries for any hero: %v", err)
	} else if dres.Rolled.Total < 10 {
		t.Errorf("the DM's answer lost the total: %+v", dres.Rolled)
	}
	// A question the Director hasn't shown can't be tried by a player.
	hid := setup()
	hid.Shown = false
	h := g.question(t, hid)
	g.dice = nil
	if _, err := g.try(t, alice, h, "h-saat", "a1", 5, 5); statusOf(err) != 404 {
		t.Errorf("hidden question: %v", err)
	}
}

func TestStaleVersionIsAConflictAndRollsNothing(t *testing.T) {
	g := newRig(false)
	q := g.question(t, setup())
	g.dice = []int{5, 5}
	if _, err := g.Try(ctx, "c1", q.ID, dm, TryInput{Hero: "h-saat", Angle: "a1", Version: intp(q.Version + 3)}); statusOf(err) != 409 {
		t.Errorf("stale try: %v", err)
	}
	if len(g.dice) != 2 {
		t.Error("a conflict must not use the dice")
	}
	if _, err := g.Try(ctx, "c1", q.ID, dm, TryInput{Hero: "h-saat", Angle: "a1"}); statusOf(err) != 422 && statusOf(err) != 400 {
		t.Errorf("missing version: %v", err)
	}
}

// keys is the sorted JSON keys of an object.
func keys(t *testing.T, raw json.RawMessage) []string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestPlayerViewLeaksNothing(t *testing.T) {
	g := newRig(false)
	q := g.question(t, setup())
	// One wrong answer handed out, then two layers revealed.
	res, _ := g.try(t, dm, q, "h-saat", "a1", 1, 1)
	res, _ = g.try(t, dm, res.Question, "h-saat", "a2", 7, 8)
	if _, err := g.Suggest(ctx, "c1", q.ID, bob, SuggestInput{Text: "Pour it on iron", Version: intp(res.Question.Version)}); err != nil {
		t.Fatal(err)
	}

	list, err := g.ListForPage(ctx, "c1", "page1", alice)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(list)
	body := string(raw)
	for _, secret := range []string{layers[2].Text, layers[3].Text, wrongs[1].Text, "Pour it on iron", "Hard", "hard", "u-dm", "u-bob"} {
		if strings.Contains(body, secret) {
			t.Errorf("a player's JSON holds %q: %s", secret, body)
		}
	}
	for _, key := range []string{`"layers"`, `"wrong"`, `"tries"`, `"result"`, `"kind"`, `"handed"`, `"revealed"`, `"difficulty"`, `"ref"`, `"questions"`, `"rules"`, `"test"`, `"by"`} {
		if strings.Contains(body, key) {
			t.Errorf("a player's JSON holds the key %s: %s", key, body)
		}
	}
	if len(list.Player) != 1 || len(list.Player[0].Learned) != 3 || !list.Player[0].More {
		t.Fatalf("player view: %+v", list.Player)
	}
	// A revealed layer and a handed-out wrong answer have the same keys.
	var shape struct {
		Player []struct {
			Learned []json.RawMessage `json:"learned"`
		} `json:"player"`
	}
	if err := json.Unmarshal(raw, &shape); err != nil {
		t.Fatal(err)
	}
	first := keys(t, shape.Player[0].Learned[0])
	for _, l := range shape.Player[0].Learned {
		if !reflect.DeepEqual(keys(t, l), first) {
			t.Errorf("learned lines differ in shape: %v vs %v", keys(t, l), first)
		}
	}
	// No count: nothing but a flag says whether there is more.
	if strings.Contains(body, `"more":true`) == false || strings.Contains(strings.ToLower(body), "remaining") {
		t.Errorf("more flag missing or a count leaked: %s", body)
	}
	// The player sees the angles still unused, and Bob's suggestion is only Bob's.
	if len(list.Player[0].Angles) != 1 || list.Player[0].Angles[0].ID != "a3" || len(list.Player[0].Mine) != 0 {
		t.Errorf("angles: %+v", list.Player[0])
	}
	bobs, _ := g.ListForPage(ctx, "c1", "page1", bob)
	if len(bobs.Player[0].Mine) != 1 || bobs.Player[0].Mine[0].Text != "Pour it on iron" {
		t.Errorf("Bob's own suggestion: %+v", bobs.Player[0].Mine)
	}
	// A try's answer to a player is as plain.
	g.dice = nil
	pr, err := g.try(t, alice, res.Question, "h-saat", "a3", 7, 8)
	if err != nil {
		t.Fatal(err)
	}
	pj, _ := json.Marshal(pr)
	for _, key := range []string{`"result"`, `"label"`, `"wrong"`, `"layers"`, `"questions"`} {
		if strings.Contains(string(pj), key) {
			t.Errorf("a player's try answer holds %s: %s", key, pj)
		}
	}
	// Once every layer is revealed there is nothing more to find.
	g.dice = nil
	last, _ := g.ListForPage(ctx, "c1", "page1", dm)
	rv := last.Questions[0]
	for _, l := range rv.Layers {
		if !l.Revealed {
			rv2, err := g.Reveal(ctx, "c1", rv.ID, dm, RevealInput{Layer: l.ID, Revealed: true, Version: intp(rv.Version)})
			if err != nil {
				t.Fatal(err)
			}
			rv = *rv2
		}
	}
	done, _ := g.ListForPage(ctx, "c1", "page1", alice)
	if done.Player[0].More {
		t.Error("more must be false when every layer is revealed")
	}
}

func TestPlayerSeesNothingWhenNotShown(t *testing.T) {
	g := newRig(false)
	in := setup()
	in.Shown = false
	g.question(t, in)
	list, err := g.ListForPage(ctx, "c1", "page1", alice)
	if err != nil || len(list.Player) != 0 || len(list.Questions) != 0 {
		t.Fatalf("hidden question reached a player: %+v %v", list, err)
	}
	if _, err := g.ListForPage(ctx, "c1", "secret", alice); statusOf(err) != 404 {
		t.Errorf("a hidden page: %v", err)
	}
	if _, err := g.Create(ctx, "c1", "page1", alice, setup()); statusOf(err) != 403 {
		t.Errorf("a player creating: %v", err)
	}
}

func TestSuggestions(t *testing.T) {
	g := newRig(false)
	q := g.question(t, setup())
	v := q.Version
	sug, err := g.Suggest(ctx, "c1", q.ID, alice, SuggestInput{Text: "  Burn it  ", Note: "at night", Version: intp(v)})
	if err != nil || len(sug.Mine) != 1 || sug.Mine[0].Text != "Burn it" {
		t.Fatalf("suggest: %+v %v", sug, err)
	}
	// Waiting means it can't be tried, by anyone.
	pending := sug.Mine[0].ID
	if _, err := g.try(t, dm, q, "h-saat", pending, 5, 5); statusOf(err) != 422 && statusOf(err) != 400 && statusOf(err) != 409 {
		t.Errorf("a pending angle was tried: %v", err)
	}
	g.dice = nil
	dmList, _ := g.ListForPage(ctx, "c1", "page1", dm)
	dq := dmList.Questions[0]
	if len(dq.Angles) != 4 || !dq.Angles[3].Pending || dq.Angles[3].Name != "Saatraaol" {
		t.Fatalf("the DM sees who asked: %+v", dq.Angles)
	}
	if _, err := g.Suggest(ctx, "c1", q.ID, dm, SuggestInput{Text: "x", Version: intp(dq.Version)}); statusOf(err) != 403 {
		t.Errorf("the DM suggesting: %v", err)
	}
	if _, err := g.Suggest(ctx, "c1", q.ID, alice, SuggestInput{Text: "", Version: intp(dq.Version)}); statusOf(err) == 0 {
		t.Error("an empty suggestion was accepted")
	}
	// Accept makes it a plain unused angle everyone sees.
	acc, err := g.Resolve(ctx, "c1", q.ID, dm, ResolveInput{Angle: pending, Accept: true, Version: intp(dq.Version)})
	if err != nil || acc.Angles[3].Pending {
		t.Fatalf("accept: %+v %v", acc, err)
	}
	bobs, _ := g.ListForPage(ctx, "c1", "page1", bob)
	if len(bobs.Player[0].Angles) != 4 {
		t.Errorf("accepted angle not offered: %+v", bobs.Player[0].Angles)
	}
	// Decline removes it. A player can't answer one.
	s2, _ := g.Suggest(ctx, "c1", q.ID, alice, SuggestInput{Text: "Shout at it", Version: intp(acc.Version)})
	cur, _, _ := g.repo.Get(ctx, "c1", q.ID)
	if _, err := g.Resolve(ctx, "c1", q.ID, alice, ResolveInput{Angle: s2.Mine[0].ID, Accept: true, Version: intp(cur.Version)}); statusOf(err) != 403 {
		t.Errorf("a player resolving: %v", err)
	}
	dec, err := g.Resolve(ctx, "c1", q.ID, dm, ResolveInput{Angle: s2.Mine[0].ID, Version: intp(cur.Version)})
	if err != nil || len(dec.Angles) != 4 {
		t.Fatalf("decline: %+v %v", dec, err)
	}
	// At most three wait at once.
	ver := dec.Version
	for i := 0; i < 4; i++ {
		p, err := g.Suggest(ctx, "c1", q.ID, bob, SuggestInput{Text: "Idea", Version: intp(ver)})
		if i < 3 && err != nil {
			t.Fatalf("suggestion %d: %v", i, err)
		}
		if i == 3 && statusOf(err) != 422 && statusOf(err) != 400 {
			t.Errorf("a fourth waiting suggestion: %v", err)
		}
		if p != nil {
			ver = p.Version
		}
	}
}

func TestSetupKeepsWhatPlayRecorded(t *testing.T) {
	g := newRig(false)
	q := g.question(t, setup())
	res, _ := g.try(t, dm, q, "h-saat", "a1", 7, 8)
	got := res.Question
	in := setup()
	in.Version = intp(got.Version)
	in.Layers = []Line{{ID: "l1", Text: "Drake blood, renamed."}, {ID: "l3", Text: layers[2].Text}, {ID: "l2", Text: layers[1].Text}}
	in.Angles = angles[1:]
	up, err := g.Update(ctx, "c1", q.ID, dm, in)
	if err != nil {
		t.Fatal(err)
	}
	if !up.Layers[0].Revealed || !up.Layers[2].Revealed || up.Layers[1].Revealed || len(up.Learned) != 2 || up.Layers[0].Text != "Drake blood, renamed." {
		t.Errorf("revealed layers did not follow their ids: %+v", up)
	}
	pl, _ := g.ListForPage(ctx, "c1", "page1", alice)
	if pl.Player[0].Learned[0].Text != "Drake blood, renamed." || len(pl.Player[0].Learned) != 2 {
		t.Errorf("a rename reaches what the party learned: %+v", pl.Player[0].Learned)
	}
	// Removing a revealed layer removes what was learned from it.
	in.Version = intp(up.Version)
	in.Layers = in.Layers[1:]
	up, err = g.Update(ctx, "c1", q.ID, dm, in)
	if err != nil || len(up.Learned) != 1 || len(up.Tries) != 1 {
		t.Fatalf("remove a layer: %+v %v", up, err)
	}
	// Bad setups.
	bad := map[string]func(*SaveInput){
		"no question":        func(s *SaveInput) { s.Name = " " },
		"unknown stat":       func(s *SaveInput) { s.Test.Characteristic = "luck" },
		"unknown difficulty": func(s *SaveInput) { s.Test.Difficulty = "nightmare" },
		"13 layers": func(s *SaveInput) {
			s.Layers = nil
			for i := 0; i < 13; i++ {
				s.Layers = append(s.Layers, Line{ID: "x" + string(rune('a'+i)), Text: "t"})
			}
		},
		"7 wrong answers": func(s *SaveInput) {
			s.Wrong = nil
			for i := 0; i < 7; i++ {
				s.Wrong = append(s.Wrong, Line{ID: "y" + string(rune('a'+i)), Text: "t"})
			}
		},
		"duplicate ids": func(s *SaveInput) { s.Wrong = []Line{{ID: "l1", Text: "same id as a layer"}} },
		"empty layer":   func(s *SaveInput) { s.Layers = []Line{{ID: "z", Text: " "}} },
	}
	for name, f := range bad {
		in := setup()
		f(&in)
		if _, err := g.Create(ctx, "c1", "page1", dm, in); statusOf(err) != 422 && statusOf(err) != 400 {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestRevealByHandAndReset(t *testing.T) {
	g := newRig(false)
	q := g.question(t, setup())
	rv, err := g.Reveal(ctx, "c1", q.ID, dm, RevealInput{Layer: "l3", Revealed: true, Version: intp(q.Version)})
	if err != nil || !rv.Layers[2].Revealed || len(rv.Learned) != 1 || rv.Learned[0].DateLabel != "14 Sanguin 812" {
		t.Fatalf("reveal: %+v %v", rv, err)
	}
	// The next two found by a try are the first two unrevealed, in order.
	res, _ := g.try(t, dm, rv, "h-saat", "a1", 7, 8)
	if !res.Question.Layers[0].Revealed || !res.Question.Layers[1].Revealed || res.Question.Layers[3].Revealed {
		t.Errorf("next layers: %+v", res.Question.Layers)
	}
	hid, err := g.Reveal(ctx, "c1", q.ID, dm, RevealInput{Layer: "l3", Revealed: false, Version: intp(res.Question.Version)})
	if err != nil || hid.Layers[2].Revealed || len(hid.Learned) != 2 {
		t.Fatalf("hide: %+v %v", hid, err)
	}
	if _, err := g.Reveal(ctx, "c1", q.ID, dm, RevealInput{Layer: "nope", Revealed: true, Version: intp(hid.Version)}); statusOf(err) == 0 {
		t.Error("revealing an unknown layer was accepted")
	}
	if _, err := g.Reveal(ctx, "c1", q.ID, alice, RevealInput{Layer: "l4", Revealed: true, Version: intp(hid.Version)}); statusOf(err) != 403 {
		t.Errorf("a player revealing: %v", err)
	}
	rs, err := g.Reset(ctx, "c1", q.ID, dm, ResetInput{Version: intp(hid.Version)})
	if err != nil || len(rs.Learned) != 0 || len(rs.Tries) != 0 {
		t.Fatalf("reset: %+v %v", rs, err)
	}
	for _, l := range rs.Layers {
		if l.Revealed {
			t.Error("a layer survived the reset")
		}
	}
	for _, a := range rs.Angles {
		if a.Used != "" {
			t.Error("an angle stayed used after the reset")
		}
	}
	if _, err := g.Reset(ctx, "c1", q.ID, dm, ResetInput{Version: intp(hid.Version)}); statusOf(err) != 409 {
		t.Errorf("stale reset: %v", err)
	}
	if err := g.Delete(ctx, "c1", q.ID, dm); err != nil {
		t.Fatal(err)
	}
	if err := g.Delete(ctx, "c1", q.ID, dm); statusOf(err) != 404 {
		t.Errorf("delete twice: %v", err)
	}
}

func TestCalendarFailureStillKeepsTheTry(t *testing.T) {
	g := newRig(false)
	g.service.cal = fakeCal{err: errCalendar}
	q := g.question(t, setup())
	res, err := g.try(t, dm, q, "h-saat", "a1", 7, 8)
	if err != nil || res.Question.Tries[0].DateLabel != "" {
		t.Fatalf("a failed calendar stops the try or invents a date: %+v %v", res, err)
	}
}

func TestSheetWithoutTheCharacteristicRefuses(t *testing.T) {
	g := newRig(false)
	g.service.sheets = fakeSheets{stat: map[string]int{}}
	q := g.question(t, setup())
	if _, err := g.try(t, dm, q, "h-saat", "a1", 7, 8); statusOf(err) != 422 && statusOf(err) != 400 {
		t.Errorf("no Reason on the sheet: %v", err)
	}
}
