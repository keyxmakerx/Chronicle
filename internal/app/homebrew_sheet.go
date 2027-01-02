package app

// homebrew_sheet.go is the Workshop step "Change the hero's sheet": add to or
// take from a number on the hero's character sheet, or put a condition on it.
// Any rule can use it, and a deck card's effects are saved as rules that do
// (decks_card_rules.go). It moves a number at once, as every number does, and
// leaves what it did on the run so the change can be taken back. The sheet's
// own bounds and the locked-row merge belong to the entities service; this
// file only names the field, checks the args and words the result.

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/changesource"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/homebrew"
)

const (
	sheetChangeAction = "sheet.change"
	// sheetChangeMaxBy bounds one step's amount, as a card's effect always was.
	sheetChangeMaxBy = 999
	// sheetChangeNoHero is the one answer for a rule with no hero page to act
	// on, such as a respite.
	sheetChangeNoHero = "There is no hero to change."
)

func init() {
	addWorkshopSource("the hero's sheet", func(reg *homebrew.Registry, d workshopDeps) error {
		if d.Entities == nil {
			return nil
		}
		return registerSheetChange(reg, &sheetChange{svc: d.Entities})
	})
}

// sheetChangeEntities is the part of the entities service the step uses.
type sheetChangeEntities interface {
	GetEntityTypes(ctx context.Context, campaignID string) ([]entities.EntityType, error)
	GetByID(ctx context.Context, id string) (*entities.Entity, error)
	ApplyPlayEffects(ctx context.Context, campaignID, entityID string, effects []entities.PlayEffect) ([]entities.PlayEffectResult, error)
	UndoPlayEffects(ctx context.Context, campaignID, entityID string, done []entities.PlayEffectResult) ([]entities.PlayEffectResult, error)
}

type sheetChange struct{ svc sheetChangeEntities }

// sheetPlayField is a field of the character sheet a rule may change.
type sheetPlayField struct {
	Key   string
	Label string
	// Kind is the play block's kind: counter, resource or conditions.
	Kind    string
	Options []string
}

// sheetPlayFields lists the fields of the campaign's character categories that
// a rule may change: owner-editable play blocks of kind counter, resource or
// conditions, never a field kept to the GM. entities decides which; nothing
// here repeats its bounds.
func sheetPlayFields(ctx context.Context, svc sheetChangeEntities, campaignID string) ([]sheetPlayField, error) {
	types, err := svc.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	defs := entities.PlayEffectFields(types)
	out := make([]sheetPlayField, 0, len(defs))
	for _, f := range defs {
		out = append(out, sheetPlayField{Key: f.Key, Label: entities.PlayFieldLabel(f), Kind: f.Play.Kind,
			Options: append([]string{}, f.Play.Options...)})
	}
	return out, nil
}

// sheetChangeArgs is the step's settings: one change (Field with exactly one of
// By and Condition), or Effects, a list of such changes that land together or
// not at all. A card with several effects is one step with a list, so a later
// effect that cannot apply never leaves an earlier one on the sheet with no
// undo; the single form stays valid for a rule written by hand.
type sheetChangeArgs struct {
	Field     string              `json:"field,omitempty"`
	By        *int                `json:"by,omitempty"`
	Condition string              `json:"condition,omitempty"`
	Effects   []sheetChangeEffect `json:"effects,omitempty"`
}

// sheetChangeEffect is one change in a step's list.
type sheetChangeEffect struct {
	Field     string `json:"field"`
	By        *int   `json:"by,omitempty"`
	Condition string `json:"condition,omitempty"`
}

// sheetChangeMaxEffects bounds a step's list; a card's own editor offers four.
const sheetChangeMaxEffects = 10

// effects is the step's changes, whichever form it was written in.
func (a sheetChangeArgs) effects() []sheetChangeEffect {
	if len(a.Effects) > 0 {
		return a.Effects
	}
	return []sheetChangeEffect{{Field: a.Field, By: a.By, Condition: a.Condition}}
}

// fieldNamed finds a play field by its key, or else by its label without
// regard to case, so a Director may write either. A label two fields share is
// refused rather than guessed.
func fieldNamed(fields []sheetPlayField, name string) (sheetPlayField, error) {
	name = strings.TrimSpace(name)
	for _, f := range fields {
		if f.Key == name {
			return f, nil
		}
	}
	var hit []sheetPlayField
	for _, f := range fields {
		if foldName(f.Label) == foldName(name) {
			hit = append(hit, f)
		}
	}
	switch len(hit) {
	case 1:
		return hit[0], nil
	case 0:
		return sheetPlayField{}, apperror.NewValidation(fmt.Sprintf("%q is not a field of the character sheet that a rule can change", name))
	}
	return sheetPlayField{}, apperror.NewValidation(fmt.Sprintf("more than one field is called %q; use its key", name))
}

// check validates the step against the character sheet and stores each field's
// key, so a renamed label never breaks a saved rule.
func (s *sheetChange) check(ctx context.Context, campaignID string, raw json.RawMessage) (json.RawMessage, error) {
	var a sheetChangeArgs
	if err := strictJSON(raw, &a); err != nil {
		return nil, err
	}
	if len(a.Effects) > 0 && (a.Field != "" || a.By != nil || a.Condition != "") {
		return nil, apperror.NewValidation("give either one change or a list of effects, not both")
	}
	if len(a.Effects) > sheetChangeMaxEffects {
		return nil, apperror.NewValidation(fmt.Sprintf("a step can change at most %d things", sheetChangeMaxEffects))
	}
	fields, err := sheetPlayFields(ctx, s.svc, campaignID)
	if err != nil {
		return nil, apperror.NewValidation("the character sheet can't be read just now")
	}
	if len(a.Effects) == 0 {
		one, err := checkEffect(fields, sheetChangeEffect{Field: a.Field, By: a.By, Condition: a.Condition})
		if err != nil {
			return nil, err
		}
		return json.Marshal(sheetChangeArgs{Field: one.Field, By: one.By, Condition: one.Condition})
	}
	out := sheetChangeArgs{Effects: make([]sheetChangeEffect, 0, len(a.Effects))}
	for _, e := range a.Effects {
		one, err := checkEffect(fields, e)
		if err != nil {
			return nil, err
		}
		out.Effects = append(out.Effects, one)
	}
	return json.Marshal(out)
}

// checkEffect validates one change against the sheet's fields and returns it
// with the field's key.
func checkEffect(fields []sheetPlayField, e sheetChangeEffect) (sheetChangeEffect, error) {
	if strings.TrimSpace(e.Field) == "" {
		return e, apperror.NewValidation("name the field to change")
	}
	if (e.By == nil) == (strings.TrimSpace(e.Condition) == "") {
		return e, apperror.NewValidation("give either a number to change it by or a condition to put on, not both and not neither")
	}
	f, err := fieldNamed(fields, e.Field)
	if err != nil {
		return e, err
	}
	out := sheetChangeEffect{Field: f.Key}
	if e.By != nil {
		if f.Kind != "counter" && f.Kind != "resource" {
			return e, apperror.NewValidation(fmt.Sprintf("%s is not a number a rule can move", f.Label))
		}
		if *e.By == 0 || *e.By < -sheetChangeMaxBy || *e.By > sheetChangeMaxBy {
			return e, apperror.NewValidation(fmt.Sprintf("the amount must be a whole number from -%d to %d, not 0", sheetChangeMaxBy, sheetChangeMaxBy))
		}
		out.By = e.By
		return out, nil
	}
	if f.Kind != "conditions" {
		return e, apperror.NewValidation(fmt.Sprintf("%s is not a list of conditions", f.Label))
	}
	for _, o := range f.Options {
		if o == strings.TrimSpace(e.Condition) {
			out.Condition = o
		}
	}
	if out.Condition == "" {
		return e, apperror.NewValidation(fmt.Sprintf("%q is not one of the conditions %s allows", e.Condition, f.Label))
	}
	return out, nil
}

// sheetUndo is what a run keeps to take a change back: the hero it landed on,
// what each effect did (the sheet's own record, so a clamped number is taken
// back to what it was), and where the change came from.
type sheetUndo struct {
	Hero    string            `json:"hero"`
	Source  string            `json:"source,omitempty"`
	Results []sheetUndoResult `json:"results"`
}

type sheetUndoResult struct {
	Kind      string  `json:"kind"`
	Field     string  `json:"field"`
	Label     string  `json:"label"`
	From      float64 `json:"from"`
	To        float64 `json:"to"`
	Condition string  `json:"condition,omitempty"`
	Already   bool    `json:"already,omitempty"`
}

func toResults(in []entities.PlayEffectResult) []sheetUndoResult {
	out := make([]sheetUndoResult, 0, len(in))
	for _, r := range in {
		out = append(out, sheetUndoResult{Kind: r.Kind, Field: r.Field, Label: r.Label, From: r.From, To: r.To, Condition: r.Condition, Already: r.Already})
	}
	return out
}

func (u sheetUndo) results() []entities.PlayEffectResult {
	out := make([]entities.PlayEffectResult, 0, len(u.Results))
	for _, r := range u.Results {
		out = append(out, entities.PlayEffectResult{Kind: r.Kind, Field: r.Field, Label: r.Label, From: r.From, To: r.To, Condition: r.Condition, Already: r.Already})
	}
	return out
}

// sourceOf names where a change came from, for the player's change feed and
// the hero's list: the card for a card that was played, else the recipe. A
// drawn card is deliberately not named: it lands face down.
func sourceOf(a homebrew.Act) string {
	if a.Event == cardPlayedEvent {
		var p cardPayload
		if json.Unmarshal(a.Payload, &p) == nil && p.Card != "" {
			return "card: " + p.Card
		}
	}
	if a.RecipeName != "" {
		return "Homebrew: " + a.RecipeName
	}
	return "Homebrew"
}

// asSource marks the write as the person's own move, as a card play always
// was, so their change feed records it.
func asSource(ctx context.Context, by homebrew.Viewer, label string) context.Context {
	return changesource.With(ctx, changesource.Source{Kind: changesource.KindWeb, UserID: by.UserID, Label: label})
}

func (s *sheetChange) heroName(ctx context.Context, campaignID, heroID string) string {
	if e, err := s.svc.GetByID(ctx, heroID); err == nil && e != nil && e.CampaignID == campaignID && strings.TrimSpace(e.Name) != "" {
		return e.Name
	}
	return "The hero"
}

func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// possessive is "Orrin's" and "Wes'", the way a sentence says whose it is.
func possessive(name string) string {
	if strings.HasSuffix(name, "s") {
		return name + "'"
	}
	return name + "'s"
}

// say words what a result did, in the line the run and the list show.
func say(hero string, r sheetUndoResult) string {
	if r.Kind == entities.PlayEffectCondition {
		if r.Already {
			return fmt.Sprintf("%s was already %s.", hero, r.Condition)
		}
		return fmt.Sprintf("%s is now %s.", hero, r.Condition)
	}
	return fmt.Sprintf("%s %s %s → %s", possessive(hero), r.Label, num(r.From), num(r.To))
}

func (s *sheetChange) run(ctx context.Context, campaignID string, a homebrew.Act) (string, json.RawMessage, error) {
	if a.Scope == "" {
		return "", nil, apperror.NewValidation(sheetChangeNoHero)
	}
	var args sheetChangeArgs
	if err := strictJSON(a.Args, &args); err != nil {
		return "", nil, err
	}
	// One call for the whole list: the entities service plans every effect
	// inside the row lock and writes none if any cannot apply.
	var plan []entities.PlayEffect
	for _, c := range args.effects() {
		e := entities.PlayEffect{Field: c.Field}
		switch {
		case c.By != nil:
			e.Kind, e.By = entities.PlayEffectNumber, *c.By
		case c.Condition != "":
			e.Kind, e.Value = entities.PlayEffectCondition, c.Condition
		default:
			return "", nil, apperror.NewValidation("this step has nothing to change")
		}
		plan = append(plan, e)
	}
	source := sourceOf(a)
	results, err := s.svc.ApplyPlayEffects(asSource(ctx, a.By, source), campaignID, a.Scope, plan)
	if err != nil {
		return "", nil, err
	}
	undo := sheetUndo{Hero: a.Scope, Source: source, Results: toResults(results)}
	raw, err := json.Marshal(undo)
	if err != nil {
		return "", nil, err
	}
	hero := s.heroName(ctx, campaignID, a.Scope)
	lines := make([]string, 0, len(undo.Results))
	for _, r := range undo.Results {
		lines = append(lines, say(hero, r))
	}
	return strings.Join(lines, "\n"), raw, nil
}

// undo takes the change back from the sheet as it is now.
func (s *sheetChange) undo(ctx context.Context, campaignID string, a homebrew.Act, raw json.RawMessage) (string, error) {
	var u sheetUndo
	if err := json.Unmarshal(raw, &u); err != nil || u.Hero == "" {
		return "", apperror.NewConflict("What this step changed was not kept, so it can't be taken back.")
	}
	results, err := s.svc.UndoPlayEffects(asSource(ctx, a.By, "undo: "+u.Source), campaignID, u.Hero, u.results())
	if err != nil {
		return "", err
	}
	hero := s.heroName(ctx, campaignID, u.Hero)
	lines := make([]string, 0, len(results))
	for _, r := range toResults(results) {
		lines = append(lines, say(hero, r))
	}
	return strings.Join(lines, "\n"), nil
}

// mayUndo lets a hero's own player take a change on their hero back; the
// service has already checked it was their move that set it off, so they can't
// reverse what the Director dealt them.
func (s *sheetChange) mayUndo(ctx context.Context, campaignID string, a homebrew.Act) (bool, error) {
	if a.By.UserID == "" || a.Scope == "" {
		return false, nil
	}
	e, err := s.svc.GetByID(ctx, a.Scope)
	if err != nil || e == nil || e.CampaignID != campaignID || e.OwnerUserID == nil {
		return false, nil
	}
	return *e.OwnerUserID == a.By.UserID, nil
}

func (s *sheetChange) credit(raw json.RawMessage) string {
	var u sheetUndo
	if json.Unmarshal(raw, &u) != nil {
		return ""
	}
	return u.Source
}

// marks names the fields the change moved. A number that did not move (held
// at its bound) and a condition that was already on wear no mark.
func (s *sheetChange) marks(raw json.RawMessage) []homebrew.Mark {
	var u sheetUndo
	if json.Unmarshal(raw, &u) != nil {
		return nil
	}
	var out []homebrew.Mark
	for _, r := range u.Results {
		switch {
		case r.Kind == entities.PlayEffectCondition && !r.Already:
			out = append(out, homebrew.Mark{Field: r.Field, Label: r.Label, Condition: r.Condition})
		case r.Kind != entities.PlayEffectCondition && r.To != r.From:
			out = append(out, homebrew.Mark{Field: r.Field, Label: r.Label, By: r.To - r.From})
		}
	}
	return out
}

func registerSheetChange(reg *homebrew.Registry, s *sheetChange) error {
	return reg.RegisterAction(homebrew.ActionDef{
		Name: sheetChangeAction, Label: "Change the hero's sheet",
		Fields: []homebrew.Field{
			{Name: "field", Label: "Field", Type: homebrew.FieldText, From: pickFromPlayFields, Hint: "A counter, resource or conditions field on the hero's sheet."},
			{Name: "by", Label: "Change a number by", Type: homebrew.FieldWhole, Optional: true},
			{Name: "condition", Label: "Or give a condition", Type: homebrew.FieldText, Optional: true, From: pickFromConditions, Of: "field"},
			// A card with several effects keeps them here; the inspector shows
			// the list and the card's own editor changes it.
			{Name: "effects", Label: "Effects", Type: homebrew.FieldList, Optional: true},
		},
		Says:  "changes the hero's {field}: {by}{condition}",
		Check: s.check,
		// A field key is a name on the sheet, not an id, so it means the same
		// in another campaign and is shared as written.
		Share:       func(raw json.RawMessage) (json.RawMessage, error) { return raw, nil },
		RunUndoable: s.run,
		Undo:        s.undo,
		MayUndo:     s.mayUndo,
		Credit:      s.credit,
		Marks:       s.marks,
	})
}
