package app

import (
	"context"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities/cardborders"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

// heroPlannerAdapter gives the entities plugin's hero creator its steps from
// the systems pick lists, so the plugin never imports the systems package
// (which already imports entities).
type heroPlannerAdapter struct {
	choices systems.CharacterChoiceService
}

// HeroPlan reads the plan as the account userID gets it. The campaign's
// hero-choice rules apply to that account unless the viewer is a Director, or
// staff making a hero for the table (entities.WithUnlimitedPlan).
func (a heroPlannerAdapter) HeroPlan(ctx context.Context, campaignID, userID string, director bool) (*entities.HeroPlan, error) {
	cctx := systems.WithChoiceFor(systems.WithChoiceViewerUser(systems.WithChoiceViewer(ctx, director), userID), userID)
	if entities.PlanUnlimited(ctx) {
		cctx = systems.WithChoiceUnlimited(cctx)
	}
	if director || entities.PlanUnlimited(ctx) {
		cctx = systems.WithChoiceStaffMarks(cctx)
	}
	p, err := a.choices.CreatorPlan(cctx, campaignID)
	if err != nil {
		return nil, err
	}
	out := &entities.HeroPlan{SystemID: p.SystemID, SystemName: p.SystemName, Steps: make([]entities.HeroStep, 0, len(p.Steps)), Numbers: heroNumbers(p.Numbers), Hides: p.Hides, Build: heroBuild(p.Build)}
	for _, s := range p.Steps {
		step := entities.HeroStep{
			FieldKey: s.FieldKey, Label: s.Label, CanMake: s.CanMake,
			Choices: heroChoices(cctx, s.Choices), Held: heroChoices(cctx, s.Excluded), Rules: heroStepRules(s.Rules),
			Needed: s.Needed, Parent: s.Parent, CountFrom: heroCounts(s.CountFrom), Multi: s.Multi,
			Levels: heroLevels(s.Levels),
		}
		if s.Grants != nil {
			step.Grants = &entities.HeroGrants{Property: s.Grants.Property, Field: s.Grants.Field, Fields: s.Grants.Fields}
		}
		out.Steps = append(out.Steps, step)
	}
	keepInsidePrivate(out.Steps)
	return out, nil
}

// keepInsidePrivate takes the Everyone mark from a choice that lives inside
// one that isn't for everyone (a subclass of a class kept to one hero): its
// name would give the other away.
func keepInsidePrivate(steps []entities.HeroStep) {
	private := map[string]map[string]bool{}
	for _, st := range steps {
		for _, c := range st.Choices {
			if !c.Everyone {
				if private[st.FieldKey] == nil {
					private[st.FieldKey] = map[string]bool{}
				}
				private[st.FieldKey][strings.ToLower(c.Name)] = true
			}
		}
	}
	for _, st := range steps {
		for i := range st.Choices {
			if p := st.Choices[i].Parent; p != "" && private[st.Parent][strings.ToLower(p)] {
				st.Choices[i].Everyone = false
			}
		}
	}
}

// heroBuild copies the system's hands-on look into the plan.
func heroBuild(b *systems.CreatorBuildDef) *entities.HeroBuild {
	if b == nil {
		return nil
	}
	return &entities.HeroBuild{Sheet: b.Sheet, Suggest: b.Suggest, Icons: b.Icons}
}

// heroLevels copies a step's levels hint for the entry editor.
func heroLevels(l *systems.CreatorLevels) *entities.HeroLevels {
	if l == nil {
		return nil
	}
	out := &entities.HeroLevels{Max: l.Max, Stats: make([]entities.HeroLevelStat, 0, len(l.Stats)), Known: l.Known}
	for _, f := range l.Stats {
		out.Stats = append(out.Stats, entities.HeroLevelStat{Key: f.Key, Label: f.Label})
	}
	return out
}

// VisitorPlan reads the plan as a look-around visitor gets it: the list a
// brand-new player with no rules or grants of their own is offered, built from
// what the public can read (systems.WithChoiceVisitor). Rule details, held
// entries and asks are never copied across, so the plan has no way to carry
// them.
func (a heroPlannerAdapter) VisitorPlan(ctx context.Context, campaignID string) (*entities.HeroPlan, error) {
	p, err := a.choices.CreatorPlan(systems.WithChoiceVisitor(ctx), campaignID)
	if err != nil {
		return nil, err
	}
	out := &entities.HeroPlan{SystemID: p.SystemID, SystemName: p.SystemName, Steps: make([]entities.HeroStep, 0, len(p.Steps)), Numbers: heroNumbers(p.Numbers), Hides: p.Hides, Build: heroBuild(p.Build)}
	for _, s := range p.Steps {
		out.Steps = append(out.Steps, entities.HeroStep{
			FieldKey: s.FieldKey, Label: s.Label, Choices: heroChoices(ctx, s.Choices),
			Needed: s.Needed, Parent: s.Parent, CountFrom: heroCounts(s.CountFrom), Multi: s.Multi,
		})
	}
	return out, nil
}

// heroChoices copies a list into the plan. What the game system itself gives
// a card, and whether the owner has changed it, are copied only for a
// Director (ctx): the Customizer needs them, and a player's plan has no use
// for them.
func heroChoices(ctx context.Context, in []systems.Choice) []entities.HeroChoice {
	director := systems.ChoiceViewerIsDirector(ctx)
	out := make([]entities.HeroChoice, 0, len(in))
	for _, c := range in {
		props, look := heroLook(c.Properties)
		var sysLook *entities.HeroLook
		changed := false
		if director && c.LookChanged {
			changed = true
			if c.SystemLook != nil {
				sysLook = &entities.HeroLook{Border: c.SystemLook.Border, Colour: c.SystemLook.Colour}
			}
		}
		out = append(out, entities.HeroChoice{
			SystemLook: sysLook, LookChanged: changed,
			Key: c.Key, Slug: c.Slug, Name: c.Name, Summary: c.Summary, Source: c.Source,
			Description: c.Description, Properties: props, Look: look,
			Status: c.Status, Mine: c.Mine, EntryID: c.EntryID, State: c.State, Parent: c.Parent, At: c.At, Pinned: c.Pinned,
			StandsFor:  c.StandsForName,
			PlayersOff: c.PlayersOff, PlayersOffReason: c.PlayersOffReason,
			Everyone: !c.PlayersOff && systems.ChoiceForEveryone(c),
		})
	}
	return out
}

// heroLook lifts the card border an entry names out of its properties. The
// properties it returns never hold the two border keys, so the creator does
// not list them as facts; they are a copy, because the entry's own map is
// shared and cached. An entry that names no (valid) border still loses the
// two keys and gets no look.
func heroLook(in map[string]any) (map[string]any, *entities.HeroLook) {
	_, hasBorder := in[cardborders.PropBorder]
	_, hasColour := in[cardborders.PropColour]
	if !hasBorder && !hasColour {
		return in, nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		if k != cardborders.PropBorder && k != cardborders.PropColour {
			out[k] = v
		}
	}
	l, ok := cardborders.LookFrom(in)
	if !ok {
		return out, nil
	}
	return out, &entities.HeroLook{Border: l.Border, Colour: l.Colour}
}

func heroCounts(in []systems.CreatorCount) []entities.HeroCount {
	if len(in) == 0 {
		return nil
	}
	out := make([]entities.HeroCount, 0, len(in))
	for _, c := range in {
		out = append(out, entities.HeroCount{Step: c.Step, Property: c.Property, Note: c.Note})
	}
	return out
}

func heroStepRules(r *systems.FieldRules) *entities.HeroStepRules {
	if r == nil {
		return nil
	}
	out := &entities.HeroStepRules{
		Limited: r.Limited, Required: r.Required, Prefilled: r.Prefilled, NotHereCount: r.NotHereCount,
		Waiting: heroRequestView(r.Waiting), Suggested: heroRequestView(r.Suggested),
	}
	for _, n := range r.NotHere {
		out.NotHere = append(out.NotHere, entities.HeroNotHere{Name: n.Name, Reason: n.Reason})
	}
	return out
}

func heroRequestView(v *systems.RequestView) *entities.HeroRequestView {
	if v == nil {
		return nil
	}
	return &entities.HeroRequestView{ID: v.ID, EntryName: v.EntryName, EntityID: v.EntityID, Message: v.Message, CreatedAt: v.CreatedAt}
}

// heroTermsAdapter gives the hero builder its rules words from the systems
// package's Rules book glossary, so the entities plugin never imports it.
type heroTermsAdapter struct {
	choices systems.CharacterChoiceService
}

// HeroTerms copies the words across; the systems side has already made them
// plain text and left out anything Director-only.
func (a heroTermsAdapter) HeroTerms(ctx context.Context, campaignID string) (*entities.HeroTerms, error) {
	t, err := a.choices.RulesTerms(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	out := &entities.HeroTerms{Terms: make(map[string]entities.HeroTerm, len(t.Terms)), Present: t.Present}
	for k, v := range t.Terms {
		out.Terms[k] = entities.HeroTerm{Name: v.Name, Category: v.Category, Text: v.Text}
	}
	return out, nil
}

// heroPickChecker gives AI Import's review the hero creator's check of a
// hero's pick-list values, over the same plan the creator draws, so the
// review and the creator cannot disagree on what is on a list.
type heroPickChecker struct {
	planner entities.HeroPlanner
}

// HeroPickWarnings is words for each written field that is off the list. A
// Director is checked against the whole list, the hero-choice rules not
// applied: the owner is reviewing what the AI proposed, not playing the
// creator. Anyone else gets the plan their own account would see. A plan
// that can't be read gives no warning.
func (c heroPickChecker) HeroPickWarnings(ctx context.Context, campaignID, userID string, director bool, fields map[string]any, written []string) []string {
	if director {
		ctx = entities.WithUnlimitedPlan(ctx)
	}
	plan, err := c.planner.HeroPlan(ctx, campaignID, userID, director)
	if err != nil {
		return nil
	}
	return entities.HeroFieldWarnings(plan, fields, written)
}

// heroNumbers copies the system's starting-number declaration across.
func heroNumbers(n *systems.CreatorNumbers) *entities.HeroNumbers {
	if n == nil {
		return nil
	}
	out := &entities.HeroNumbers{}
	if c := n.Characteristics; c != nil {
		ch := &entities.HeroCharacteristics{Label: c.Label, Step: c.Step, FixedProperty: c.FixedProperty,
			FixedValue: c.FixedValue, ArraysProperty: c.ArraysProperty}
		for _, f := range c.Fields {
			ch.Fields = append(ch.Fields, entities.HeroField{Key: f.Key, Label: f.Label})
		}
		if r := c.Raises; r != nil {
			ch.Raises = &entities.HeroRaises{Step: r.Step, Property: r.Property, Spreads: r.Spreads, FixedProperty: r.FixedProperty, Max: r.Max}
		}
		out.Characteristics = ch
	}
	for _, s := range n.Sums {
		sum := entities.HeroSum{Fields: append([]string(nil), s.Fields...), Half: s.Half}
		for _, p := range s.Parts {
			sum.Parts = append(sum.Parts, entities.HeroSumPart(p))
		}
		out.Sums = append(out.Sums, sum)
	}
	if m := n.Modifier; m != nil {
		out.Modifier = &entities.HeroModifier{Base: m.Base, Per: m.Per}
	}
	for _, f := range n.Figures {
		out.Figures = append(out.Figures, entities.HeroFigure(f))
	}
	return out
}
