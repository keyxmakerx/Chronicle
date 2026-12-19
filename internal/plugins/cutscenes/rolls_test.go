package cutscenes

import (
	"encoding/json"
	"errors"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

func TestTierOf(t *testing.T) {
	tests := []struct {
		name  string
		total int
		crit  bool
		want  int
	}{
		{"the floor", 2, false, 1},
		{"11 is still tier 1", 11, false, 1},
		{"12 is tier 2", 12, false, 2},
		{"16 is still tier 2", 16, false, 2},
		{"17 is tier 3", 17, false, 3},
		{"a big total", 30, false, 3},
		{"a negative total", -2, false, 1},
		{"a natural crit is tier 3 whatever the total", 12, true, 3},
		{"a crit on a low total", 5, true, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := TierOf(tt.total, tt.crit); got != tt.want {
				t.Errorf("TierOf(%d, %v) = %d, want %d", tt.total, tt.crit, got, tt.want)
			}
		})
	}
}

func TestRollText(t *testing.T) {
	tests := []struct {
		total, tier int
		crit        bool
		text        string
	}{
		{14, 2, false, "14 t2"},
		{19, 3, true, "19 t3 crit"},
		{-1, 1, false, "-1 t1"},
	}
	for _, tt := range tests {
		if got := RollText(tt.total, tt.tier, tt.crit); got != tt.text {
			t.Errorf("RollText = %q, want %q", got, tt.text)
		}
		total, tier, crit, ok := ParseRollText(tt.text)
		if !ok || total != tt.total || tier != tt.tier || crit != tt.crit {
			t.Errorf("ParseRollText(%q) = %d %d %v %v", tt.text, total, tier, crit, ok)
		}
	}
	for _, bad := range []string{"", "14", "14 t4", "14 t0", "x t2", "14 t2 boom", "14 t2 crit extra", "14 2"} {
		if _, _, _, ok := ParseRollText(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}

func rollMoment(picks string) Moment {
	return Moment{At: 2, Ask: "Keep your mount from bolting.", Ways: []Way{{Kind: WayRoll}},
		Roll: &Roll{Test: "might", Difficulty: "medium", Picks: picks, Lines: []string{"The herd scatters.", "You hold, barely.", "You ride it out."}}}
}

func TestNormalizeRoll(t *testing.T) {
	base := func(m Moment) Scene { s := NewScene(); s.Name = "Wall"; s.Moments = []Moment{m}; return s }
	long := strings.Repeat("x", MaxRollChars+1)
	tests := []struct {
		name    string
		moment  Moment
		wantErr string
		check   func(t *testing.T, m Moment)
	}{
		{name: "a roll with everything", moment: rollMoment(PicksParty), check: func(t *testing.T, m Moment) {
			want := Moment{At: 2, Ask: "Keep your mount from bolting.", Ways: []Way{{Kind: WayRoll}},
				Roll: &Roll{Test: "might", Difficulty: "medium", Picks: PicksParty, Lines: []string{"The herd scatters.", "You hold, barely.", "You ride it out."}}}
			if !reflect.DeepEqual(m, want) {
				t.Errorf("got %+v %+v", m, m.Roll)
			}
		}},
		{name: "defaults: medium, each their own, three empty lines, ways filled in", moment: Moment{Ask: "Q", Roll: &Roll{Test: " Agility "}}, check: func(t *testing.T, m Moment) {
			if !reflect.DeepEqual(m.Roll, &Roll{Test: "agility", Difficulty: "medium", Picks: PicksOwn, Lines: []string{"", "", ""}}) || len(m.Ways) != 1 || m.Ways[0].Kind != WayRoll {
				t.Errorf("got %+v %+v", m, m.Roll)
			}
		}},
		{name: "fewer than three lines are padded", moment: Moment{Ask: "Q", Roll: &Roll{Test: "reason", Lines: []string{"low"}}}, check: func(t *testing.T, m Moment) {
			if !reflect.DeepEqual(m.Roll.Lines, []string{"low", "", ""}) {
				t.Errorf("lines %q", m.Roll.Lines)
			}
		}},
		{name: "lines are plain text: control characters become spaces", moment: Moment{Ask: "Q", Roll: &Roll{Test: "might", Lines: []string{"a\nb\tc", "", ""}}}, check: func(t *testing.T, m Moment) {
			if m.Roll.Lines[0] != "a b c" {
				t.Errorf("line %q", m.Roll.Lines[0])
			}
		}},
		{name: "the way roll names the test too", moment: Moment{Ask: "Q", Ways: []Way{{Kind: "roll"}}}, wantErr: "offers a roll but not which test"},
		{name: "a roll can't be mixed with writing", moment: Moment{Ask: "Q", Ways: []Way{{Kind: WayWrite}, {Kind: WayRoll}}, Roll: &Roll{Test: "might"}}, wantErr: "can't also be written or left to the Director"},
		{name: "a roll can't be mixed with the Director answering", moment: Moment{Ask: "Q", Ways: []Way{{Kind: WayDirector}}, Roll: &Roll{Test: "might"}}, wantErr: "can't also be written"},
		{name: "an unknown test is refused by name", moment: Moment{Ask: "Q", Roll: &Roll{Test: "luck"}}, wantErr: `the test "luck" is not one of might, agility, reason, intuition, presence`},
		{name: "no test is refused", moment: Moment{Ask: "Q", Roll: &Roll{}}, wantErr: `the test "" is not one of`},
		{name: "an unknown difficulty is refused by name", moment: Moment{Ask: "Q", Roll: &Roll{Test: "might", Difficulty: "brutal"}}, wantErr: `the difficulty "brutal" is not one of easy, medium, hard`},
		{name: "an unknown picks is refused by name", moment: Moment{Ask: "Q", Roll: &Roll{Test: "might", Picks: "dm"}}, wantErr: `"dm", is not one of own, party`},
		{name: "four lines are refused", moment: Moment{Ask: "Q", Roll: &Roll{Test: "might", Lines: []string{"a", "b", "c", "d"}}}, wantErr: "one for each tier"},
		{name: "a line that is too long is refused", moment: Moment{Ask: "Q", Roll: &Roll{Test: "might", Lines: []string{"", long, ""}}}, wantErr: "tier 2 line is 201 characters"},
		{name: "invalid utf-8 in a line is refused", moment: Moment{Ask: "Q", Roll: &Roll{Test: "might", Lines: []string{"bad\xff"}}}, wantErr: "UTF-8"},
		{name: "a moment without a roll is unchanged", moment: Moment{Ask: "Q", Ways: []Way{{Kind: WayWrite}}}, check: func(t *testing.T, m Moment) {
			if m.Roll != nil {
				t.Errorf("a roll appeared: %+v", m.Roll)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Normalize(base(tt.moment))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			tt.check(t, got.Moments[0])
			again, err := Normalize(got)
			if err != nil || !reflect.DeepEqual(again.Moments, got.Moments) {
				t.Errorf("not idempotent: %v", err)
			}
		})
	}
}

// A player's screen learns which test is rolled, never what each tier reads.
func TestPlayerSceneDropsRollLines(t *testing.T) {
	sc := NewScene()
	sc.Moments = []Moment{rollMoment(PicksOwn)}
	pl := PlayerScene(sc)
	if pl.Moments[0].Roll == nil || pl.Moments[0].Roll.Test != "might" || pl.Moments[0].Roll.Picks != PicksOwn || pl.Moments[0].Roll.Difficulty != "medium" {
		t.Errorf("the test is lost: %+v", pl.Moments[0].Roll)
	}
	b, _ := json.Marshal(pl)
	for _, secret := range []string{"herd scatters", "hold, barely", "ride it out", `"lines"`} {
		if strings.Contains(string(b), secret) {
			t.Errorf("a player's scene carries %q: %s", secret, b)
		}
	}
	if len(sc.Moments[0].Roll.Lines) != 3 || sc.Moments[0].Roll.Lines[0] == "" {
		t.Errorf("the Director's own scene lost its lines")
	}
}

// rollRig shows a scene with one roll moment to Ana, Bo and Cy.
func rollRig(t *testing.T, picks string) (*rig, *Showing) {
	t.Helper()
	r := newRig()
	in := NewScene()
	in.Name = "Brown Wall"
	in.Moments = []Moment{rollMoment(picks)}
	sc, err := r.svc.Create(ctx, "camp-1", vDir, in)
	if err != nil {
		t.Fatal(err)
	}
	sh, err := r.svc.Show(ctx, "camp-1", sc.ID, vDir, ShowInput{To: []string{"ana", "bo"}})
	if err != nil {
		t.Fatal(err)
	}
	return r, sh
}

func TestAnswerRollMakesTheRollOnTheServer(t *testing.T) {
	r, sh := rollRig(t, PicksOwn)
	r.roller.next = []Rolled{{Total: 14, Natural: 9}}
	// A browser can only name its way; whatever it adds is not read.
	got, err := r.svc.Answer(ctx, "camp-1", sh.ID, 0, vAna, AnswerInput{Way: WayRoll, Text: "999 t3 crit"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Way != WayRoll || got.Total == nil || *got.Total != 14 || got.Tier != 2 || got.Crit || got.Line != "You hold, barely." || got.Text != "" {
		t.Errorf("answer %+v", got)
	}
	if len(r.roller.calls) != 1 {
		t.Fatalf("rolled %d times", len(r.roller.calls))
	}
	c := r.roller.calls[0]
	if c.Viewer.UserID != "ana" || c.Viewer.Name == "" || c.Test != "might" || c.Label != "Might test (medium): Brown Wall" {
		t.Errorf("the roll asked for: %+v", c)
	}
	stored, _ := r.repo.ListAnswers(ctx, "camp-1", sh.ID, "ana")
	if len(stored) != 1 || stored[0].Way != WayRoll || stored[0].Text != "14 t2" || stored[0].Status != AnswerWaiting {
		t.Errorf("stored %+v", stored)
	}
	if len(r.pub.answered) != 1 || r.pub.answered[0].UserID != "ana" {
		t.Errorf("the others weren't told: %+v", r.pub.answered)
	}
}

func TestAnswerRollCrit(t *testing.T) {
	r, sh := rollRig(t, PicksOwn)
	r.roller.next = []Rolled{{Total: 12, Natural: 19}}
	got, err := r.svc.Answer(ctx, "camp-1", sh.ID, 0, vAna, AnswerInput{Way: WayRoll})
	if err != nil {
		t.Fatal(err)
	}
	if *got.Total != 12 || got.Tier != 3 || !got.Crit || got.Line != "You ride it out." {
		t.Errorf("a natural 19 on a total of 12: %+v", got)
	}
	stored, _ := r.repo.ListAnswers(ctx, "camp-1", sh.ID, "ana")
	if stored[0].Text != "12 t3 crit" {
		t.Errorf("stored %q", stored[0].Text)
	}
}

// A viewer rolls once: pressing again gives back the roll made, so a bad
// roll can't be thrown away.
func TestAnswerRollOnlyOnce(t *testing.T) {
	r, sh := rollRig(t, PicksOwn)
	r.roller.next = []Rolled{{Total: 6, Natural: 6}, {Total: 20, Natural: 20}}
	first, err := r.svc.Answer(ctx, "camp-1", sh.ID, 0, vAna, AnswerInput{Way: WayRoll})
	if err != nil {
		t.Fatal(err)
	}
	again, err := r.svc.Answer(ctx, "camp-1", sh.ID, 0, vAna, AnswerInput{Way: WayRoll})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, again) || *again.Total != 6 || len(r.roller.calls) != 1 || len(r.pub.answered) != 1 {
		t.Errorf("a second press rolled again: %+v %+v, %d rolls, %d told", first, again, len(r.roller.calls), len(r.pub.answered))
	}
	// Two presses at the same instant roll once too.
	r2, sh2 := rollRig(t, PicksOwn)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = r2.svc.Answer(ctx, "camp-1", sh2.ID, 0, vAna, AnswerInput{Way: WayRoll})
		}()
	}
	wg.Wait()
	if len(r2.roller.calls) != 1 {
		t.Errorf("eight simultaneous presses rolled %d times", len(r2.roller.calls))
	}
}

func TestAnswerRollRefusals(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rig)
		in    AnswerInput
		want  int
		words string
	}{
		{name: "no hero to roll for", setup: func(r *rig) {
			r.roller.err = apperror.NewConflict("You have no hero to roll for in this campaign.")
		}, in: AnswerInput{Way: WayRoll}, want: 409, words: "no hero to roll for"},
		{name: "a failed roll stores nothing", setup: func(r *rig) { r.roller.err = errors.New("db down") }, in: AnswerInput{Way: WayRoll}, want: 0},
		{name: "writing at a roll moment", in: AnswerInput{Way: WayWrite, Text: "x"}, want: 400},
		{name: "leaving it to the Director at a roll moment", in: AnswerInput{Way: WayDirector}, want: 400},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, sh := rollRig(t, PicksOwn)
			if tt.setup != nil {
				tt.setup(r)
			}
			_, err := r.svc.Answer(ctx, "camp-1", sh.ID, 0, vAna, tt.in)
			if err == nil {
				t.Fatal("answered")
			}
			if code := codeOf(err); code != tt.want {
				t.Errorf("code %d (%v), want %d", code, err, tt.want)
			}
			if tt.words != "" && !strings.Contains(err.Error(), tt.words) {
				t.Errorf("%v", err)
			}
			if stored, _ := r.repo.ListAnswers(ctx, "camp-1", sh.ID, ""); len(stored) != 0 || len(r.pub.answered) != 0 {
				t.Errorf("a refused roll was kept or told: %+v", stored)
			}
		})
	}
	t.Run("without the roll log it says so", func(t *testing.T) {
		r := newRig()
		svc := NewService(r.repo, fakeMembers{}, WithPublisher(r.pub), WithClock(r.clock.now))
		in := NewScene()
		in.Name = "No dice"
		in.Moments = []Moment{rollMoment(PicksOwn)}
		sc, _ := svc.Create(ctx, "camp-1", vDir, in)
		sh, _ := svc.Show(ctx, "camp-1", sc.ID, vDir, ShowInput{To: []string{"ana"}})
		if _, err := svc.Answer(ctx, "camp-1", sh.ID, 0, vAna, AnswerInput{Way: WayRoll}); codeOf(err) != 409 || !strings.Contains(err.Error(), "isn't available") {
			t.Errorf("err %v", err)
		}
	})
	t.Run("a roll is not decided into the story", func(t *testing.T) {
		r, sh := rollRig(t, PicksOwn)
		if _, err := r.svc.Answer(ctx, "camp-1", sh.ID, 0, vAna, AnswerInput{Way: WayRoll}); err != nil {
			t.Fatal(err)
		}
		list, _ := r.repo.ListAnswers(ctx, "camp-1", sh.ID, "ana")
		for _, act := range []string{ResolveAdd, ResolveChange, ResolveDecline} {
			if _, err := r.svc.Resolve(ctx, "camp-1", sh.ID, list[0].ID, vDir, ResolveInput{Action: act, Line: "x", Page: "page-bell"}); codeOf(err) != 400 {
				t.Errorf("%s: %v", act, err)
			}
		}
		if len(r.story.added) != 0 {
			t.Errorf("a roll joined the story: %v", r.story.added)
		}
		lm, _ := r.svc.LiveMoments(ctx, "camp-1", sh.SceneID, vDir)
		if len(lm) != 1 || lm[0].Waiting() != 0 || len(lm[0].Answers) != 1 {
			t.Errorf("the panel counts a roll as waiting: %+v", lm)
		}
	})
}

// The sync API relays the total the module rolled with Draw Steel's own
// test; the server works out the tier, and the same showing's other route
// never reads a number.
func TestAnswerRollReportedByFoundry(t *testing.T) {
	r, sh := rollRig(t, PicksOwn)
	got, err := r.svc.Answer(ctx, "camp-1", sh.ID, 0, Viewer{UserID: "bo"}, AnswerInput{Way: WayRoll, Reported: &ReportedRoll{Total: 17}})
	if err != nil {
		t.Fatal(err)
	}
	if *got.Total != 17 || got.Tier != 3 || got.Crit || got.Line != "You ride it out." || len(r.roller.calls) != 0 {
		t.Errorf("answer %+v, %d server rolls", got, len(r.roller.calls))
	}
	crit, _ := r.svc.Answer(ctx, "camp-1", sh.ID, 0, vAna, AnswerInput{Way: WayRoll, Reported: &ReportedRoll{Total: 9, Crit: true}})
	if crit.Tier != 3 || !crit.Crit {
		t.Errorf("a reported crit: %+v", crit)
	}
	for _, total := range []int{101, -101} {
		r2, sh2 := rollRig(t, PicksOwn)
		if _, err := r2.svc.Answer(ctx, "camp-1", sh2.ID, 0, vAna, AnswerInput{Way: WayRoll, Reported: &ReportedRoll{Total: total}}); codeOf(err) != 400 {
			t.Errorf("a total of %d: %v", total, err)
		}
	}
}

// A late screen reads its own roll back, with the line only when each
// player reads their own.
func TestRollAnswersReadBack(t *testing.T) {
	for _, picks := range []string{PicksOwn, PicksParty} {
		t.Run(picks, func(t *testing.T) {
			r, sh := rollRig(t, picks)
			r.roller.next = []Rolled{{Total: 14, Natural: 9}}
			if _, err := r.svc.Answer(ctx, "camp-1", sh.ID, 0, vAna, AnswerInput{Way: WayRoll}); err != nil {
				t.Fatal(err)
			}
			read, _ := r.svc.Read(ctx, "camp-1", sh.ID, vAna)
			members, _ := r.svc.MemberShowings(ctx, "camp-1", "ana")
			for name, ans := range map[string][]MyAnswer{"read": read.Answers, "members": members[0].Answers} {
				if len(ans) != 1 || ans[0].Way != WayRoll || *ans[0].Total != 14 || ans[0].Tier != 2 {
					t.Fatalf("%s: %+v", name, ans)
				}
				if want := map[string]string{PicksOwn: "You hold, barely.", PicksParty: ""}[picks]; ans[0].Line != want {
					t.Errorf("%s: line %q, want %q", name, ans[0].Line, want)
				}
			}
			b, _ := json.Marshal(read)
			if strings.Contains(string(b), "herd scatters") || strings.Contains(string(b), "ride it out") {
				t.Errorf("a player's read carries the other tiers: %s", b)
			}
		})
	}
}

// When the party's best roll picks the line, Continue sends that line, from
// whoever rolled it; ties go to the first.
func TestGoSendsThePartysBestLine(t *testing.T) {
	tests := []struct {
		name     string
		picks    string
		rolls    map[string]Rolled
		wantLine string
		wantFrom string
	}{
		{name: "the best tier wins", picks: PicksParty, rolls: map[string]Rolled{"ana": {Total: 9}, "bo": {Total: 18}}, wantLine: "You ride it out.", wantFrom: "Bo rolled 18"},
		{name: "a tie goes to the first to roll", picks: PicksParty, rolls: map[string]Rolled{"ana": {Total: 13}, "bo": {Total: 16}}, wantLine: "You hold, barely.", wantFrom: "Ana rolled 13"},
		{name: "a natural crit counts as tier 3", picks: PicksParty, rolls: map[string]Rolled{"ana": {Total: 12, Natural: 19}, "bo": {Total: 16}}, wantLine: "You ride it out.", wantFrom: "Ana rolled 12"},
		{name: "no rolls yet sends no line", picks: PicksParty, rolls: nil, wantLine: ""},
		{name: "each their own sends no line", picks: PicksOwn, rolls: map[string]Rolled{"ana": {Total: 9}, "bo": {Total: 18}}, wantLine: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, sh := rollRig(t, tt.picks)
			for _, who := range []struct {
				id string
				v  Viewer
			}{{"ana", vAna}, {"bo", vBo}} {
				if rl, ok := tt.rolls[who.id]; ok {
					r.roller.next = []Rolled{rl}
					if _, err := r.svc.Answer(ctx, "camp-1", sh.ID, 0, who.v, AnswerInput{Way: WayRoll}); err != nil {
						t.Fatal(err)
					}
				}
			}
			if _, err := r.svc.Go(ctx, "camp-1", sh.ID, 0, vDir); err != nil {
				t.Fatal(err)
			}
			lines := r.pub.gone[0].lines
			if tt.wantLine == "" {
				if len(lines) != 0 {
					t.Errorf("lines %+v", lines)
				}
				return
			}
			if len(lines) != 1 || lines[0].Line != tt.wantLine || lines[0].From != tt.wantFrom {
				t.Errorf("lines %+v, want %q from %q", lines, tt.wantLine, tt.wantFrom)
			}
		})
	}
}

func TestRollRowInThePanel(t *testing.T) {
	tests := map[string]string{
		"14 t2":      "Tyne · 14 · tier 2",
		"19 t3 crit": "Tyne · 19 · tier 3 · natural crit",
		"junk":       "Tyne rolled",
	}
	for text, want := range tests {
		if got := answerBy(Answer{Name: "Tyne", Way: WayRoll, Text: text}); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

// The form posts a roll as fields on the moment's row; they count only when
// the row's way is "roll", so a hidden leftover never turns a question into
// a roll.
func TestSceneFromFormRoll(t *testing.T) {
	f := url.Values{"name": {"N"}, "mo_ask": {"Q1", "Q2", "Q3"}, "mo_at": {"1", "2", "3"}, "mo_ways": {"roll", "write", "roll"},
		"mo_rtest": {"agility", "might", "presence"}, "mo_rdiff": {"hard", "easy", "medium"}, "mo_rpicks": {"party", "own", "own"},
		"mo_rl1": {"a", "b", "c"}, "mo_rl2": {"d", "e", "f"}, "mo_rl3": {"g", "h", "i"}}
	s, err := SceneFromForm(f)
	if err != nil {
		t.Fatal(err)
	}
	if s.Moments[1].Roll != nil {
		t.Errorf("a written moment picked up a roll: %+v", s.Moments[1].Roll)
	}
	want := &Roll{Test: "agility", Difficulty: "hard", Picks: "party", Lines: []string{"a", "d", "g"}}
	if !reflect.DeepEqual(s.Moments[0].Roll, want) {
		t.Errorf("roll %+v", s.Moments[0].Roll)
	}
	if got := s.Moments[2].Roll; got == nil || got.Test != "presence" || got.Lines[2] != "i" {
		t.Errorf("third roll %+v", got)
	}
	if _, err := Normalize(s); err != nil {
		t.Fatal(err)
	}
}
