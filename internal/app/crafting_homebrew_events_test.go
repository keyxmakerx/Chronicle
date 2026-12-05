package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/crafting"
	"github.com/keyxmakerx/chronicle/internal/plugins/homebrew"
)

// stepSvc records the project steps a rule asked crafting for; any other
// method panics on the nil embedded interface.
type stepSvc struct {
	crafting.Service
	calls []string
	err   error
}

func (s *stepSvc) AddProjectPoints(_ context.Context, _, id string, v crafting.Viewer, n int) (string, error) {
	s.calls = append(s.calls, fmt.Sprintf("add %s %d director=%v", id, n, v.Director))
	return "added", s.err
}
func (s *stepSvc) DrawAnother(_ context.Context, _, id string, _ crafting.Viewer) (string, error) {
	s.calls = append(s.calls, "draw "+id)
	return "drew", s.err
}
func (s *stepSvc) TakeMaterial(_ context.Context, _, id string, _ crafting.Viewer, item string, qty int) (string, error) {
	s.calls = append(s.calls, fmt.Sprintf("take %s %s %d", id, item, qty))
	return "took", s.err
}
func (s *stepSvc) SetOffMishap(_ context.Context, _, id string, _ crafting.Viewer) (string, error) {
	s.calls = append(s.calls, "mishap "+id)
	return "struck", s.err
}

// craftingRig is a Workshop with the crafting rolls, card decks, the test
// step and the ask step registered, over an in-memory recipe store.
func craftingRig(t *testing.T) (homebrew.Service, *homebrew.Registry, *stepSvc) {
	t.Helper()
	reg := homebrew.NewRegistry()
	steps := &stepSvc{}
	if err := registerCraftingRolls(reg, steps); err != nil {
		t.Fatal(err)
	}
	if err := registerDecksHomebrew(reg, newDecksStory(nil)); err != nil {
		t.Fatal(err)
	}
	if err := reg.RegisterAction(homebrew.OnlyIf()); err != nil {
		t.Fatal(err)
	}
	return homebrew.NewService(&memRecipes{stored: map[string]homebrew.Recipe{}}, reg, nil, nil), reg, steps
}

func TestCraftingRollsRegistration(t *testing.T) {
	_, reg, _ := craftingRig(t)
	if err := registerCraftingRolls(reg, &stepSvc{}); err == nil {
		t.Error("registering twice succeeded")
	}
	c := reg.Catalog()
	events, actions := map[string]homebrew.CatalogEntry{}, map[string]homebrew.CatalogEntry{}
	for _, e := range c.Events {
		events[e.Name] = e
	}
	for _, a := range c.Actions {
		actions[a.Name] = a
	}
	fields := func(e homebrew.CatalogEntry) string {
		var names []string
		for _, f := range e.Fields {
			if !f.Optional || f.Type != homebrew.FieldText {
				t.Errorf("%s field %s must be an optional text field", e.Name, f.Name)
			}
			names = append(names, f.Name)
		}
		return strings.Join(names, ",")
	}
	for name, want := range map[string]string{craftingCardDrawnEvent: "deck,card,kind", craftingProjectRolledEvent: "recipe", craftingProjectFinishedEvent: "recipe"} {
		e, ok := events[name]
		if !ok || fields(e) != want || len(e.PartKinds) != 0 || !homebrew.HasCarried(e.Carries, "projectId") {
			t.Errorf("event %s = %+v", name, e)
		}
	}
	// A number moves at once; a pack or a narrated mishap waits for Run.
	for name, waits := range map[string]bool{craftingAddPointsAction: false, craftingDrawAgainAction: false, craftingTakeMaterialAction: true, craftingMishapAction: true} {
		a, ok := actions[name]
		if !ok || a.Waits != waits || len(a.PartKinds) != 0 {
			t.Errorf("action %s = %+v, want waits %v", name, a, waits)
		}
	}
	if f := actions[craftingAddPointsAction].Fields; len(f) != 1 || f[0].Name != "amount" || !f[0].Optional || f[0].Type != homebrew.FieldWhole {
		t.Errorf("add-points fields = %+v", f)
	}
}

func TestCraftingWhenChecksAndMatch(t *testing.T) {
	check := checkRollNames("deck", "card", "kind")
	got, err := check(context.Background(), "c", json.RawMessage(`{"deck":"  Fate   deck ","kind":"Embers"}`))
	if err != nil || string(got) != `{"deck":"Fate deck","kind":"Embers"}` {
		t.Fatalf("got %s, %v", got, err)
	}
	if _, err := check(context.Background(), "c", json.RawMessage(`{"recipe":"Potion"}`)); hbCode(err) != 422 {
		t.Errorf("a field the event doesn't list: %v, want 422", err)
	}
	if _, err := check(context.Background(), "c", json.RawMessage(`{"deck":5}`)); hbCode(err) != 422 {
		t.Errorf("wrong type: %v, want 422", err)
	}
	payload := json.RawMessage(`{"projectId":"p","recipe":"Healing potion","deck":"Fate deck","card":"Ace","kind":"Embers","number":7,"total":9}`)
	tests := []struct {
		name string
		args string
		want bool
	}{
		{"any", `{}`, true},
		{"recipe in other case", `{"recipe":"HEALING  potion"}`, true},
		{"deck and kind", `{"deck":"fate deck","kind":"embers"}`, true},
		{"wrong kind", `{"kind":"Frost"}`, false},
		{"right deck wrong card", `{"deck":"Fate deck","card":"Two"}`, false},
		{"part of a name is not the name", `{"recipe":"Healing"}`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := craftingMatches(json.RawMessage(tt.args), payload)
			if err != nil || got != tt.want {
				t.Errorf("got %v, %v; want %v", got, err, tt.want)
			}
		})
	}
	// A dice roll carries no card, so a rule naming a kind never meets it.
	dice := json.RawMessage(`{"projectId":"p","recipe":"Healing potion","deck":"","card":"","kind":"","number":null,"total":9}`)
	if ok, _ := craftingMatches(json.RawMessage(`{"kind":"Embers"}`), dice); ok {
		t.Error("a dice roll matched a card kind")
	}
}

func inlineCraftingStory(hb homebrew.Service) *craftingStory {
	st := newCraftingStory()
	st.spawn = func(f func()) { f() }
	if hb != nil {
		st.bindHomebrew(hb)
	}
	return st
}

func TestCraftingEventsFireOnceEachWithTheHeroAsScope(t *testing.T) {
	ev := crafting.ProjectEvent{ProjectID: "p1", HeroID: "mira", Recipe: "Healing potion", HasCard: true,
		Deck: "Fate deck", Card: "Ace", Kind: "Embers", Number: 7, Total: 9}
	tests := []struct {
		name string
		ev   func(e crafting.ProjectEvent) crafting.ProjectEvent
		want string
	}{
		{"a card roll", func(e crafting.ProjectEvent) crafting.ProjectEvent { return e }, "crafting.card-drawn,crafting.project-rolled"},
		{"a dice roll", func(e crafting.ProjectEvent) crafting.ProjectEvent {
			e.HasCard, e.Deck, e.Card, e.Kind, e.Number = false, "", "", "", 0
			return e
		}, "crafting.project-rolled"},
		{"a finishing card roll", func(e crafting.ProjectEvent) crafting.ProjectEvent { e.Finished = true; return e },
			"crafting.card-drawn,crafting.project-rolled,crafting.project-finished"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := &storyRecorder{}
			inlineCraftingStory(rec).Rolled(context.Background(), "camp", crafting.Viewer{UserID: "u-mira"}, tt.ev(ev))
			var got []string
			for _, f := range rec.fired {
				got = append(got, f.Event)
				if f.Scope != "mira" || f.Part != "" || f.RecipeID != "" || f.Once {
					t.Errorf("fired %+v", f)
				}
			}
			if strings.Join(got, ",") != tt.want {
				t.Fatalf("fired %v, want %s", got, tt.want)
			}
			// A roll that drew nothing carries no card number, so an Only if
			// on "0 or less" can't match it.
			var carried map[string]any
			if err := json.Unmarshal(rec.fired[0].Payload, &carried); err != nil {
				t.Fatal(err)
			}
			if n, ok := carried["number"]; !ok || (tt.ev(ev).HasCard != (n != nil)) {
				t.Errorf("number = %v (present %v) for HasCard %v", n, ok, tt.ev(ev).HasCard)
			}
			// A player's roll sets off the Director's rule with a Director's
			// standing, the player named as having set it off.
			if want := (homebrew.Viewer{UserID: "u-mira", Director: true, VisibilityRole: permissions.RoleOwner}); rec.by[0] != want {
				t.Errorf("by = %+v, want %+v", rec.by[0], want)
			}
		})
	}
	rec := &storyRecorder{}
	inlineCraftingStory(rec).Rolled(context.Background(), "camp", crafting.Viewer{}, ev)
	const payload = `{"projectId":"p1","heroId":"mira","recipe":"Healing potion","deck":"Fate deck","card":"Ace","kind":"Embers","number":7,"total":9}`
	if string(rec.fired[0].Payload) != payload {
		t.Errorf("payload = %s", rec.fired[0].Payload)
	}
}

func TestCraftingEventsAreQuietWhenTheyShouldBe(t *testing.T) {
	e := crafting.ProjectEvent{ProjectID: "p"}
	t.Run("homebrew not bound", func(t *testing.T) {
		inlineCraftingStory(nil).Rolled(context.Background(), "camp", crafting.Viewer{}, e)
	})
	t.Run("no campaign", func(t *testing.T) {
		rec := &storyRecorder{}
		inlineCraftingStory(rec).Rolled(context.Background(), "", crafting.Viewer{}, e)
		if len(rec.fired) != 0 {
			t.Errorf("fired %+v", rec.fired)
		}
	})
	t.Run("a failing rule does not stop the next event", func(t *testing.T) {
		rec := &storyRecorder{err: fmt.Errorf("the rule store is down")}
		e := e
		e.HasCard, e.Finished = true, true
		inlineCraftingStory(rec).Rolled(context.Background(), "camp", crafting.Viewer{}, e)
		if len(rec.fired) != 3 {
			t.Errorf("fired %d, want all three tried", len(rec.fired))
		}
	})
	t.Run("a panicking rule is caught", func(t *testing.T) {
		inlineCraftingStory(&storyRecorder{boom: true}).Rolled(context.Background(), "camp", crafting.Viewer{}, e)
	})
}

func craftRule(event string, when string, then ...homebrew.Do) homebrew.Rule {
	return homebrew.Rule{When: homebrew.When{Event: event, Args: json.RawMessage(when)}, Timing: homebrew.TimingNow, Then: then}
}

func craftDo(action, args string) homebrew.Do {
	return homebrew.Do{Action: action, Args: json.RawMessage(args)}
}

func TestOnlyIfIsHeldToWhatTheWhenCarries(t *testing.T) {
	svc, _, _ := craftingRig(t)
	tests := []struct {
		name string
		rule homebrew.Rule
		want string // "" saves
	}{
		{"kind after a crafting card", craftRule(craftingCardDrawnEvent, `{}`, craftDo("only-if", `{"test":"kind","is":"Fate"}`), craftDo(craftingAddPointsAction, `{}`)), ""},
		{"a card number as a range", craftRule(craftingCardDrawnEvent, `{}`, craftDo("only-if", `{"test":"number","is":"5 or more"}`), craftDo(craftingAddPointsAction, `{}`)), ""},
		{"the roll total after a roll", craftRule(craftingProjectRolledEvent, `{}`, craftDo("only-if", `{"test":"total","is":"15 or less"}`), craftDo(craftingMishapAction, `{}`)), ""},
		{"deck after a deck's own card event", craftRule(cardDrawnEvent, `{}`, craftDo("only-if", `{"test":"deck","is":"Omens"}`), craftDo(deckShuffleBack, `{"deck":"Omens"}`)), ""},
		{"kind is not carried by a deck's own card event", craftRule(cardDrawnEvent, `{}`, craftDo("only-if", `{"test":"kind","is":"Fate"}`), craftDo(deckShuffleBack, `{"deck":"Omens"}`)), `doesn't carry "kind"`},
		{"an id is nothing to test", craftRule(craftingCardDrawnEvent, `{}`, craftDo("only-if", `{"test":"projectId","is":"x"}`), craftDo(craftingAddPointsAction, `{}`)), `doesn't carry "projectId"`},
		{"an event that carries nothing", craftRule("respite.logged", `{}`, craftDo("only-if", `{"test":"kind","is":"x"}`), craftDo(craftingAddPointsAction, `{}`)), "which this campaign doesn't have"},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.Create(context.Background(), "camp", hbDirector, homebrew.RecipeInput{Name: fmt.Sprintf("R%d", i), Doc: homebrew.Doc{Rules: []homebrew.Rule{tt.rule}}})
			if tt.want == "" {
				if err != nil {
					t.Fatalf("want it saved: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want one saying %q", err, tt.want)
			}
		})
	}
}

func TestCraftingStepsNeedACraftingWhen(t *testing.T) {
	svc, _, _ := craftingRig(t)
	for i, action := range []string{craftingAddPointsAction, craftingDrawAgainAction, craftingTakeMaterialAction, craftingMishapAction} {
		args := `{}`
		if action == craftingTakeMaterialAction {
			args = `{"item":"Bloodmoss","qty":1}`
		}
		for j, when := range []string{cardPlayedEvent, cardDrawnEvent} {
			_, err := svc.Create(context.Background(), "camp", hbDirector, homebrew.RecipeInput{Name: fmt.Sprintf("R%d-%d", i, j),
				Doc: homebrew.Doc{Rules: []homebrew.Rule{craftRule(when, `{}`, craftDo(action, args))}}})
			if err == nil || !strings.Contains(err.Error(), "needs a crafting When") {
				t.Errorf("%s after %s: %v, want a refusal naming the crafting Whens", action, when, err)
			}
		}
		if _, err := svc.Create(context.Background(), "camp", hbDirector, homebrew.RecipeInput{Name: fmt.Sprintf("OK%d", i),
			Doc: homebrew.Doc{Rules: []homebrew.Rule{craftRule(craftingProjectRolledEvent, `{}`, craftDo(action, args))}}}); err != nil {
			t.Errorf("%s after a crafting When: %v", action, err)
		}
		// A finished project has no points to move; the others still act on it.
		_, err := svc.Create(context.Background(), "camp", hbDirector, homebrew.RecipeInput{Name: fmt.Sprintf("Fin%d", i),
			Doc: homebrew.Doc{Rules: []homebrew.Rule{craftRule(craftingProjectFinishedEvent, `{}`, craftDo(action, args))}}})
		moves := action == craftingAddPointsAction || action == craftingDrawAgainAction
		if moves != (err != nil) || (moves && !strings.Contains(err.Error(), "no points left")) {
			t.Errorf("%s after a project is finished: %v", action, err)
		}
	}
}

func craftAct(payload string, args string, by homebrew.Viewer) homebrew.Act {
	return homebrew.Act{Args: json.RawMessage(args), Payload: json.RawMessage(payload), By: by}
}

func TestCraftingStepsActOnTheFiringsProject(t *testing.T) {
	steps := &stepSvc{}
	defs := map[string]homebrew.ActionDef{}
	for _, d := range craftingActions(steps) {
		defs[d.Name] = d
	}
	run := func(name string, a homebrew.Act) (string, error) {
		t.Helper()
		return defs[name].Run(context.Background(), "camp", a)
	}
	dm := homebrew.Viewer{UserID: "dm", Director: true}
	card := `{"projectId":"p1","heroId":"mira","recipe":"R","deck":"D","card":"Ace","kind":"K","number":7,"total":9}`
	dice := `{"projectId":"p1","heroId":"mira","recipe":"R","deck":"","card":"","kind":"","number":null,"total":9}`

	if _, err := run(craftingAddPointsAction, craftAct(card, `{}`, dm)); err != nil {
		t.Fatal(err)
	}
	if _, err := run(craftingAddPointsAction, craftAct(card, `{"amount":3}`, dm)); err != nil {
		t.Fatal(err)
	}
	if _, err := run(craftingAddPointsAction, craftAct(card, `{"amount":-2}`, dm)); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ name, args string }{
		{craftingDrawAgainAction, `{}`}, {craftingTakeMaterialAction, `{"item":"Bloodmoss","qty":2}`}, {craftingMishapAction, `{}`},
	} {
		if _, err := run(step.name, craftAct(card, step.args, dm)); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
	}
	want := []string{"add p1 7 director=true", "add p1 3 director=true", "add p1 -2 director=true", "draw p1", "take p1 Bloodmoss 2", "mishap p1"}
	if strings.Join(steps.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls = %q\nwant   %q", steps.calls, want)
	}

	// No project: refused plainly, and crafting is never asked.
	steps.calls = nil
	for _, name := range []string{craftingAddPointsAction, craftingDrawAgainAction, craftingTakeMaterialAction, craftingMishapAction} {
		args := `{}`
		if name == craftingTakeMaterialAction {
			args = `{"item":"Bloodmoss","qty":1}`
		}
		for _, payload := range []string{``, `{"deck":"Omens","card":"Ash"}`, `nope`} {
			if _, err := run(name, craftAct(payload, args, dm)); hbCode(err) != 422 || !strings.Contains(err.Error(), "no crafting project") {
				t.Errorf("%s with payload %q: %v, want a plain 422", name, payload, err)
			}
		}
	}
	// An empty amount on a roll of dice has no card number to use.
	if _, err := run(craftingAddPointsAction, craftAct(dice, `{}`, dm)); hbCode(err) != 422 || !strings.Contains(err.Error(), "no card") {
		t.Errorf("empty amount on a dice roll: %v, want a 422", err)
	}
	if len(steps.calls) != 0 {
		t.Errorf("crafting was asked after a refusal: %v", steps.calls)
	}
}

func TestCraftingStepChecks(t *testing.T) {
	ctx := context.Background()
	if got, err := checkAddPoints(ctx, "c", json.RawMessage(`{}`)); err != nil || string(got) != `{}` {
		t.Errorf("empty amount: %s, %v", got, err)
	}
	for _, bad := range []string{`{"amount":1000}`, `{"amount":-1000}`, `{"amount":"x"}`, `{"by":2}`} {
		if _, err := checkAddPoints(ctx, "c", json.RawMessage(bad)); hbCode(err) != 422 {
			t.Errorf("add-points %s: %v, want 422", bad, err)
		}
	}
	for _, bad := range []string{`{"item":"","qty":1}`, `{"item":"Moss"}`, `{"item":"Moss","qty":0}`, `{"item":"Moss","qty":100}`} {
		if _, err := checkTakeMaterial(ctx, "c", json.RawMessage(bad)); hbCode(err) != 422 {
			t.Errorf("take-material %s: %v, want 422", bad, err)
		}
	}
	if got, err := checkTakeMaterial(ctx, "c", json.RawMessage(`{"item":"  Blood   moss ","qty":2}`)); err != nil || string(got) != `{"item":"Blood moss","qty":2}` {
		t.Errorf("take-material: %s, %v", got, err)
	}
	if _, err := noArgs(ctx, "c", json.RawMessage(`{"x":1}`)); hbCode(err) != 422 {
		t.Errorf("noArgs with an arg: %v, want 422", err)
	}
}

// The AI writes recipes from the catalog the registry draws, so the new
// Whens and Thens need no code of their own: the catalog text names them and
// says what each carries, and an AI-written rule that uses them is planned
// by the same check a Director's save gets.
func TestAICatalogNamesTheCraftingWorkAndOnlyIf(t *testing.T) {
	svc, _, _ := craftingRig(t)
	ai := homebrew.NewAI(svc)
	actor := aiplug.Actor{UserID: "dm", Role: permissions.RoleOwner}
	_, text, err := ai.Answer(context.Background(), "camp", actor, aiplug.Record{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"`crafting.card-drawn`", "`crafting.project-rolled`", "`crafting.project-finished`",
		"`crafting.add-points`", "`crafting.draw-again`", "`crafting.take-material`", "`crafting.mishap`", "`only-if`",
		"carries `recipe`, `deck`, `card`, `kind`, `number` (a number), `total` (a number) for an `only-if` step to test",
		"tests a value the rule's When carries",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the catalog text lacks %q", want)
		}
	}
	if strings.Contains(text, "`projectId` (") || strings.Contains(text, "carries `projectId`") {
		t.Error("an id is not something an only-if tests, so the catalog must not offer it")
	}
	r := aiplug.Record{Kind: "workshop-recipe", Name: "Fated brewing", Fields: map[string]any{
		"rules": []any{map[string]any{
			"when":   map[string]any{"event": craftingCardDrawnEvent, "args": map[string]any{"deck": "Fate deck"}},
			"timing": "now",
			"then": []any{
				map[string]any{"action": "only-if", "args": map[string]any{"test": "kind", "is": "Embers"}},
				map[string]any{"action": craftingAddPointsAction, "args": map[string]any{}},
				map[string]any{"action": craftingTakeMaterialAction, "args": map[string]any{"item": "Bloodmoss", "qty": 1}},
			},
		}},
	}}
	if p := ai.Plan(context.Background(), "camp", actor, r); p.Error != "" {
		t.Fatalf("the AI's recipe was refused: %s", p.Error)
	}
	r.Fields["rules"].([]any)[0].(map[string]any)["then"].([]any)[0].(map[string]any)["args"] = map[string]any{"test": "hero", "is": "Mira"}
	if p := ai.Plan(context.Background(), "camp", actor, r); p.Error == "" {
		t.Error("an only-if on a value the When never carried was planned")
	}
}
