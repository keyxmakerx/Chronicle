package app

// crafting_homebrew_events.go puts a recipe's project rolls in the Homebrew
// Workshop: three Whens crafting tells after a roll is stored, and the Thens a
// rule can take on that roll's project. The Workshop's palette is drawn from
// the registry, so these appear in the screen that exists. Crafting names a
// narrow ProjectEvents port and never imports the Workshop; this file answers
// it and fires the events.
//
// The rule of thumb for the Thens follows the Workshop's own: a number moves
// at once (points, another card), anything bigger waits for a Director to
// press Run (a pack changes, a mishap is narrated).

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/crafting"
	"github.com/keyxmakerx/chronicle/internal/plugins/homebrew"
)

// The events and actions a recipe names.
const (
	craftingCardDrawnEvent       = "crafting.card-drawn"
	craftingProjectRolledEvent   = "crafting.project-rolled"
	craftingProjectFinishedEvent = "crafting.project-finished"
	craftingAddPointsAction      = "crafting.add-points"
	craftingDrawAgainAction      = "crafting.draw-again"
	craftingTakeMaterialAction   = "crafting.take-material"
	craftingMishapAction         = "crafting.mishap"
)

// craftingStoryBudget bounds one firing: a roll's request must not wait on,
// or be failed by, a rule.
const craftingStoryBudget = 10 * time.Second

// craftingMaxName is the longest recipe, deck, card or kind name a When
// matches, the same bound a recipe's own name has.
const craftingMaxName = 120

func init() {
	addWorkshopSource("crafting rolls", func(reg *homebrew.Registry, d workshopDeps) error {
		if d.Crafting == nil {
			return nil
		}
		return registerCraftingRolls(reg, d.Crafting)
	})
}

// craftingStory is what crafting tells after a roll. The Workshop's service
// is bound once it exists, because crafting is built before it; until then,
// and while the Workshop is degraded, every roll tells nothing.
type craftingStory struct {
	// spawn runs a firing off the roll's own goroutine; tests run it inline.
	spawn func(func())

	mu       sync.RWMutex
	homebrew homebrew.Service
}

func newCraftingStory() *craftingStory {
	return &craftingStory{spawn: func(f func()) { go f() }}
}

// bindHomebrew sets the Workshop's service the events are fired into.
func (s *craftingStory) bindHomebrew(svc homebrew.Service) {
	s.mu.Lock()
	s.homebrew = svc
	s.mu.Unlock()
}

var _ crafting.ProjectEvents = (*craftingStory)(nil)

// craftingPayload is what a project event carries: names for a When's Match
// and a rule's Only if, ids for the Thens to act on. A roll of dice carries
// an empty deck, card and kind and no card number (null, never 0, so "0 or
// less" can't match a roll that drew nothing); a test on them fails quietly
// instead of erroring.
type craftingPayload struct {
	ProjectID string `json:"projectId"`
	HeroID    string `json:"heroId"`
	Recipe    string `json:"recipe"`
	Deck      string `json:"deck"`
	Card      string `json:"card"`
	Kind      string `json:"kind"`
	Number    *int   `json:"number"`
	Total     int    `json:"total"`
}

// Rolled fires, in this order, "a card is drawn" (when the roll drew one),
// "a roll is made", and "a project is finished" (when it was). It never
// blocks and never fails: the roll is stored, so it runs on its own short
// context, logs what goes wrong, and survives a panic in a rule. The channel
// it returns closes when the rules are done.
func (s *craftingStory) Rolled(roll context.Context, campaignID string, v crafting.Viewer, e crafting.ProjectEvent) <-chan struct{} {
	s.mu.RLock()
	hb := s.homebrew
	s.mu.RUnlock()
	if hb == nil || campaignID == "" {
		return nil
	}
	done := make(chan struct{})
	s.spawn(func() {
		defer close(done)
		defer func() {
			if r := recover(); r != nil {
				slog.Error("crafting: a rule panicked", slog.Any("panic", r), slog.String("campaign_id", campaignID))
			}
		}()
		ctx, cancel := context.WithTimeout(crafting.CarryRuleMoves(context.Background(), roll), craftingStoryBudget)
		defer cancel()
		cp := craftingPayload{ProjectID: e.ProjectID, HeroID: e.HeroID, Recipe: e.Recipe,
			Deck: e.Deck, Card: e.Card, Kind: e.Kind, Total: e.Total}
		if e.HasCard {
			n := e.Number
			cp.Number = &n
		}
		payload, err := json.Marshal(cp)
		if err != nil {
			slog.Warn("crafting: could not describe a roll", slog.String("campaign_id", campaignID), slog.Any("error", err))
			return
		}
		// The roller's move sets off the Director's own rule, so it runs with
		// a Director's standing, as a card event does; the roller stays the
		// one named as having set it off. Scope is the hero's page.
		by := homebrew.Viewer{UserID: v.UserID, Director: true, VisibilityRole: permissions.RoleOwner}
		events := []string{}
		if e.HasCard {
			events = append(events, craftingCardDrawnEvent)
		}
		events = append(events, craftingProjectRolledEvent)
		if e.Finished {
			events = append(events, craftingProjectFinishedEvent)
		}
		for _, ev := range events {
			if err := hb.Fire(ctx, campaignID, by, homebrew.Fired{Event: ev, Scope: e.HeroID, Payload: payload}); err != nil {
				slog.Warn("crafting: a rule could not be started", slog.String("campaign_id", campaignID), slog.String("event", ev), slog.Any("error", err))
			}
		}
	})
	return done
}

// craftingCarries is what every crafting event carries.
func craftingCarries() []homebrew.Carried {
	return []homebrew.Carried{
		{Name: "projectId", Label: "Project", Id: true},
		{Name: "heroId", Label: "Hero", Id: true},
		{Name: "recipe", Label: "Recipe"},
		{Name: "deck", Label: "Deck"},
		{Name: "card", Label: "Card"},
		{Name: "kind", Label: "Kind"},
		{Name: "number", Label: "Card number", Number: true},
		{Name: "total", Label: "Roll total", Number: true},
	}
}

// craftingRollArgs is a When's test on a roll: names, any left empty meaning
// any.
type craftingRollArgs struct {
	Recipe string `json:"recipe,omitempty"`
	Deck   string `json:"deck,omitempty"`
	Card   string `json:"card,omitempty"`
	Kind   string `json:"kind,omitempty"`
}

func craftingName(field, s string) (string, error) {
	return calendarText(field, strings.Join(strings.Fields(s), " "), craftingMaxName, false)
}

// checkRollNames trims and caps the names a When may test; only the fields
// the event lists are accepted.
func checkRollNames(want ...string) homebrew.CheckFunc {
	return func(_ context.Context, _ string, raw json.RawMessage) (json.RawMessage, error) {
		var a craftingRollArgs
		if err := strictJSON(raw, &a); err != nil {
			return nil, err
		}
		allowed := map[string]bool{}
		for _, w := range want {
			allowed[w] = true
		}
		for name, v := range map[string]string{"recipe": a.Recipe, "deck": a.Deck, "card": a.Card, "kind": a.Kind} {
			if v != "" && !allowed[name] {
				return nil, apperror.NewValidation("this When has no " + name + " to set")
			}
		}
		var err error
		if a.Recipe, err = craftingName("the recipe's name", a.Recipe); err != nil {
			return nil, err
		}
		if a.Deck, err = craftingName("the deck's name", a.Deck); err != nil {
			return nil, err
		}
		if a.Card, err = craftingName("the card's name", a.Card); err != nil {
			return nil, err
		}
		if a.Kind, err = craftingName("the kind's name", a.Kind); err != nil {
			return nil, err
		}
		return json.Marshal(a)
	}
}

// craftingMatches meets a rule's When: each name it sets must equal the
// firing's, without regard to case or spacing; one left empty matches any.
func craftingMatches(args, payload json.RawMessage) (bool, error) {
	var a craftingRollArgs
	var p craftingPayload
	if len(args) > 0 {
		if err := json.Unmarshal(args, &a); err != nil {
			return false, fmt.Errorf("crafting event args: %w", err)
		}
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return false, fmt.Errorf("crafting event payload: %w", err)
	}
	for _, pair := range [][2]string{{a.Recipe, p.Recipe}, {a.Deck, p.Deck}, {a.Card, p.Card}, {a.Kind, p.Kind}} {
		if pair[0] != "" && foldName(pair[0]) != foldName(pair[1]) {
			return false, nil
		}
	}
	return true, nil
}

// needsProject holds a step to a When that names the project it acts on. A
// rule on a deck or tracker event has none, so the save says so rather than
// the step failing later.
func needsProject(_ json.RawMessage, carries []homebrew.Carried) error {
	if !homebrew.HasCarried(carries, "projectId") {
		return apperror.NewValidation(`this step acts on a crafting project, so it needs a crafting When: "A card is drawn for a project", "A project roll is made" or "A project is finished"`)
	}
	return nil
}

// craftingMadeMark is what only "A project is finished" carries: an id-like
// mark nothing can test, so a step that moves an unfinished project's points
// can refuse that When at save time instead of failing on every run.
const craftingMadeMark = "madeProject"

func finishedEvent(e homebrew.EventDef) homebrew.EventDef {
	e.Carries = append(e.Carries, homebrew.Carried{Name: craftingMadeMark, Label: "Made project", Id: true})
	return e
}

// needsOpenProject is needsProject for a step that moves points: a project
// that is finished has no points left to move.
func needsOpenProject(args json.RawMessage, carries []homebrew.Carried) error {
	if err := needsProject(args, carries); err != nil {
		return err
	}
	if homebrew.HasCarried(carries, craftingMadeMark) {
		return apperror.NewValidation(`a finished project has no points left to move, so this step needs "A card is drawn for a project" or "A project roll is made"`)
	}
	return nil
}

// craftingProjectOf reads the project a step acts on from what the firing
// carried, or says plainly that it carried none.
func craftingProjectOf(a homebrew.Act) (craftingPayload, error) {
	var p craftingPayload
	if len(a.Payload) == 0 || json.Unmarshal(a.Payload, &p) != nil || p.ProjectID == "" {
		return p, apperror.NewValidation("this rule carries no crafting project to act on")
	}
	return p, nil
}

func craftingViewerOf(by homebrew.Viewer) crafting.Viewer {
	return crafting.Viewer{UserID: by.UserID, Director: by.Director, VisibilityRole: by.VisibilityRole}
}

// noArgs accepts a step that takes none.
func noArgs(_ context.Context, _ string, raw json.RawMessage) (json.RawMessage, error) {
	var a struct{}
	if err := strictJSON(raw, &a); err != nil {
		return nil, err
	}
	return json.RawMessage(`{}`), nil
}

const craftingMaxPoints = 999

type addPointsArgs struct {
	Amount *int `json:"amount,omitempty"`
}

func checkAddPoints(_ context.Context, _ string, raw json.RawMessage) (json.RawMessage, error) {
	var a addPointsArgs
	if err := strictJSON(raw, &a); err != nil {
		return nil, err
	}
	if a.Amount != nil && (*a.Amount < -craftingMaxPoints || *a.Amount > craftingMaxPoints) {
		return nil, apperror.NewValidation(fmt.Sprintf("points are a whole number from -%d to %d", craftingMaxPoints, craftingMaxPoints))
	}
	return json.Marshal(a)
}

type takeMaterialArgs struct {
	Item string `json:"item"`
	Qty  *int   `json:"qty"`
}

func checkTakeMaterial(_ context.Context, _ string, raw json.RawMessage) (json.RawMessage, error) {
	var a takeMaterialArgs
	if err := strictJSON(raw, &a); err != nil {
		return nil, err
	}
	var err error
	if a.Item, err = calendarText("the item's name", strings.Join(strings.Fields(a.Item), " "), craftingMaxName, true); err != nil {
		return nil, err
	}
	if a.Qty == nil || *a.Qty < 1 || *a.Qty > 99 {
		return nil, apperror.NewValidation("take a whole number from 1 to 99")
	}
	return json.Marshal(a)
}

// registerCraftingRolls plugs project rolls into the Workshop.
func registerCraftingRolls(reg *homebrew.Registry, svc crafting.Service) error {
	rolled := func(name, label string, fields ...homebrew.Field) homebrew.EventDef {
		names := make([]string, len(fields))
		for i, f := range fields {
			names[i] = f.Name
		}
		return homebrew.EventDef{Name: name, Label: label, Fields: fields, Carries: craftingCarries(),
			Check: checkRollNames(names...), Match: craftingMatches}
	}
	text := func(name, label, from, of string) homebrew.Field {
		return homebrew.Field{Name: name, Label: label, Type: homebrew.FieldText, Optional: true, From: from, Of: of}
	}
	for _, e := range []homebrew.EventDef{
		rolled(craftingCardDrawnEvent, "A card is drawn for a project", text("deck", "Deck", pickFromDeckNames, ""), text("card", "Card", pickFromCardNames, "deck"), text("kind", "Kind", "", "")),
		rolled(craftingProjectRolledEvent, "A project roll is made", text("recipe", "Recipe", pickFromCraftRecipes, "")),
		finishedEvent(rolled(craftingProjectFinishedEvent, "A project is finished", text("recipe", "Recipe", pickFromCraftRecipes, ""))),
	} {
		if err := reg.RegisterEvent(e); err != nil {
			return err
		}
	}
	for _, a := range craftingActions(svc) {
		if err := reg.RegisterAction(a); err != nil {
			return err
		}
	}
	return nil
}

// craftingActions are the Thens a rule can take on the project a crafting
// When carried.
func craftingActions(svc crafting.Service) []homebrew.ActionDef {
	return []homebrew.ActionDef{
		{Name: craftingAddPointsAction, Label: "Add points to the project",
			Fields: []homebrew.Field{{Name: "amount", Label: "Points (empty: the card's number)", Type: homebrew.FieldWhole, Optional: true}},
			Check:  checkAddPoints, Needs: needsOpenProject,
			Run: func(ctx context.Context, campaignID string, a homebrew.Act) (string, error) {
				p, err := craftingProjectOf(a)
				if err != nil {
					return "", err
				}
				var args addPointsArgs
				if err := json.Unmarshal(a.Args, &args); err != nil {
					return "", apperror.NewValidation("the rule's points can't be read")
				}
				var amount int
				switch {
				case args.Amount != nil:
					amount = *args.Amount
				case p.Number != nil:
					amount = *p.Number
				default:
					return "", apperror.NewValidation("this roll drew no card, so there is no card number to add; give the step a number of points")
				}
				return svc.AddProjectPoints(ctx, campaignID, p.ProjectID, craftingViewerOf(a.By), amount)
			}},
		{Name: craftingDrawAgainAction, Label: "Draw another card and add it", Check: noArgs, Needs: needsOpenProject,
			Run: func(ctx context.Context, campaignID string, a homebrew.Act) (string, error) {
				p, err := craftingProjectOf(a)
				if err != nil {
					return "", err
				}
				return svc.DrawAnother(ctx, campaignID, p.ProjectID, craftingViewerOf(a.By))
			}},
		{Name: craftingTakeMaterialAction, Label: "Take a material from the hero", Waits: true,
			Fields: []homebrew.Field{{Name: "item", Label: "Item", Type: homebrew.FieldText, From: pickFromItems}, {Name: "qty", Label: "How many", Type: homebrew.FieldWhole}},
			Says:   "takes {qty} {item} from the hero", Check: checkTakeMaterial, Needs: needsProject,
			Run: func(ctx context.Context, campaignID string, a homebrew.Act) (string, error) {
				p, err := craftingProjectOf(a)
				if err != nil {
					return "", err
				}
				var args takeMaterialArgs
				if err := json.Unmarshal(a.Args, &args); err != nil || args.Qty == nil {
					return "", apperror.NewValidation("the rule's item can't be read")
				}
				return svc.TakeMaterial(ctx, campaignID, p.ProjectID, craftingViewerOf(a.By), args.Item, *args.Qty)
			}},
		{Name: craftingMishapAction, Label: "Set off the recipe's mishap", Waits: true, Check: noArgs, Needs: needsProject,
			Run: func(ctx context.Context, campaignID string, a homebrew.Act) (string, error) {
				p, err := craftingProjectOf(a)
				if err != nil {
					return "", err
				}
				return svc.SetOffMishap(ctx, campaignID, p.ProjectID, craftingViewerOf(a.By))
			}},
	}
}
