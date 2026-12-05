package app

// decks_card_rules.go keeps a deck card's number and condition effects as
// Homebrew rules. A card that says "Stamina +5 when played" is one rule in the
// campaign's "Card rules" recipe: when card.played names this card, change the
// hero's sheet. The Director's chips in the card editor write it, the
// Workshop edits it beside every other house rule, and nothing in decks
// applies a sheet change itself. Decks declares the CardRules seam; this is
// its implementation over the Workshop's service, so neither plugin imports
// the other.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/decks"
	"github.com/keyxmakerx/chronicle/internal/plugins/homebrew"
)

const (
	// cardRulesMarker finds the recipe by what it is, not by a name a Director
	// may change.
	cardRulesMarker = "card-rules"
	cardRulesName   = "Card rules"
	// cardRulesAsideMarker and cardRulesAsideName are the off recipe a rule is
	// moved to when it no longer checks out against the sheet (a condition
	// option the Director removed). It has its own marker so the card rules
	// are never read from it.
	cardRulesAsideMarker = "card-rules-aside"
	cardRulesAsideName   = "Card rules (needs fixing)"
	// conflictRetries is how often a save that lost a race to another save of
	// the same recipe is made again from what that save wrote.
	conflictRetries = 5
)

// decksCardRules implements decks.CardRules over the Workshop. The Workshop's
// service is bound once it exists (the deck service is built first); until
// then, and while the Workshop is degraded, nothing can be saved or read.
type decksCardRules struct {
	sheet sheetChangeEntities

	mu sync.RWMutex
	hb homebrew.Service

	// locks serialise one campaign's writes. The recipe's own version check
	// stops two saves from overwriting each other; this stops two first-ever
	// saves from each creating the recipe. It holds within one process: a second
	// process would still be stopped by the version check, and a recipe it made
	// twice is read as one, since every marked recipe is.
	locks sync.Map
}

var _ decks.CardRules = (*decksCardRules)(nil)

func (a *decksCardRules) bind(hb homebrew.Service) {
	a.mu.Lock()
	a.hb = hb
	a.mu.Unlock()
}

func (a *decksCardRules) workshop() (homebrew.Service, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.hb == nil {
		return nil, apperror.NewValidation("effects can't be saved on a card here: the Homebrew Workshop isn't available")
	}
	return a.hb, nil
}

func (a *decksCardRules) lock(campaignID string) func() {
	m, _ := a.locks.LoadOrStore(campaignID, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// director is the standing the rules are saved with: the card editor is the
// Director's, and the Workshop's own checks run as for any Director.
func director(userID string) homebrew.Viewer {
	return homebrew.Viewer{UserID: userID, Director: true, VisibilityRole: permissions.RoleOwner}
}

func (a *decksCardRules) PlayFields(ctx context.Context, campaignID string) ([]decks.PlayField, error) {
	if a.sheet == nil {
		return nil, nil
	}
	fields, err := sheetPlayFields(ctx, a.sheet, campaignID)
	if err != nil {
		return nil, err
	}
	out := make([]decks.PlayField, 0, len(fields))
	for _, f := range fields {
		out = append(out, decks.PlayField{Key: f.Key, Label: f.Label, Kind: f.Kind, Options: f.Options})
	}
	return out, nil
}

// marked is every recipe the card rules live in, oldest name first. A campaign
// with more than one recipe's worth of rules has more than one, since a recipe
// holds at most homebrew.MaxRules.
func (a *decksCardRules) marked(ctx context.Context, hb homebrew.Service, campaignID string) ([]*homebrew.Recipe, error) {
	list, err := hb.List(ctx, campaignID, director(""))
	if err != nil {
		return nil, err
	}
	var out []*homebrew.Recipe
	for _, s := range list {
		if s.Marker != cardRulesMarker {
			continue
		}
		r, err := hb.Get(ctx, campaignID, s.ID, director(""))
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (a *decksCardRules) RecipeID(ctx context.Context, campaignID string) (string, bool, error) {
	hb, err := a.workshop()
	if err != nil {
		return "", false, nil
	}
	rs, err := a.marked(ctx, hb, campaignID)
	if err != nil || len(rs) == 0 {
		return "", false, err
	}
	return rs[0].ID, true, nil
}

// ruleCard reads which card a rule is for; ok is false for a rule that is not
// a card's own (no card.played event, no card id).
func ruleCard(r homebrew.Rule) (cardNameArgs, bool) {
	var args cardNameArgs
	if r.When.Event != cardPlayedEvent || json.Unmarshal(r.When.Args, &args) != nil || args.CardID == "" {
		return args, false
	}
	return args, true
}

// Effects reads the number and condition effects the card rules give each of
// these cards: every sheet.change step of every rule that names the card.
func (a *decksCardRules) Effects(ctx context.Context, campaignID string, cardIDs []string) (map[string][]decks.Effect, error) {
	hb, err := a.workshop()
	if err != nil {
		return nil, nil
	}
	rs, err := a.marked(ctx, hb, campaignID)
	if err != nil || len(rs) == 0 {
		return nil, err
	}
	want := make(map[string]bool, len(cardIDs))
	for _, id := range cardIDs {
		want[id] = true
	}
	out := map[string][]decks.Effect{}
	var labels map[string]string
	for _, rec := range rs {
		for _, rule := range rec.Doc.Rules {
			args, ok := ruleCard(rule)
			if !ok || !want[args.CardID] {
				continue
			}
			for _, step := range rule.Then {
				for _, e := range effectsOf(step) {
					if labels == nil {
						labels = a.labels(ctx, campaignID)
					}
					e.Label = labels[e.Field]
					if e.Label == "" {
						e.Label = e.Field
					}
					out[args.CardID] = append(out[args.CardID], e)
				}
			}
		}
	}
	return out, nil
}

// labels maps the sheet's play field keys to the names it shows.
func (a *decksCardRules) labels(ctx context.Context, campaignID string) map[string]string {
	out := map[string]string{}
	if a.sheet == nil {
		return out
	}
	fields, err := sheetPlayFields(ctx, a.sheet, campaignID)
	if err != nil {
		return out
	}
	for _, f := range fields {
		out[f.Key] = f.Label
	}
	return out
}

// effectsOf reads a sheet.change step as the effects the card editor shows: the
// one change of a hand-written step, or every change of a card's list.
func effectsOf(d homebrew.Do) []decks.Effect {
	if d.Action != sheetChangeAction {
		return nil
	}
	var args sheetChangeArgs
	if json.Unmarshal(d.Args, &args) != nil {
		return nil
	}
	var out []decks.Effect
	for _, c := range args.effects() {
		switch {
		case c.Field == "":
		case c.By != nil:
			out = append(out, decks.Effect{Kind: decks.EffectNumber, Field: c.Field, By: *c.By})
		case c.Condition != "":
			out = append(out, decks.Effect{Kind: decks.EffectCondition, Field: c.Field, Value: c.Condition})
		}
	}
	return out
}

// stepOf writes a card's effects as the one step that does them, so they land
// on the sheet together or not at all. A single effect keeps the plain form
// the Workshop's inspector edits; several are a list.
func stepOf(effects []decks.Effect) (homebrew.Do, error) {
	list := make([]sheetChangeEffect, 0, len(effects))
	for _, e := range effects {
		c := sheetChangeEffect{Field: e.Field}
		switch e.Kind {
		case decks.EffectNumber:
			by := e.By
			c.By = &by
		case decks.EffectCondition:
			c.Condition = e.Value
		default:
			return homebrew.Do{}, apperror.NewValidation("only a number or a condition can be saved as a Homebrew rule")
		}
		list = append(list, c)
	}
	args := sheetChangeArgs{Effects: list}
	if len(list) == 1 {
		args = sheetChangeArgs{Field: list[0].Field, By: list[0].By, Condition: list[0].Condition}
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return homebrew.Do{}, err
	}
	return homebrew.Do{Action: sheetChangeAction, Args: raw}, nil
}

// cardRule is the rule for one card: its names are labels, its id is the match.
func cardRule(d decks.Deck, c decks.Card, timing string, then []homebrew.Do) (homebrew.Rule, error) {
	args, err := json.Marshal(cardNameArgs{Deck: d.Name, Card: c.Name, CardID: c.ID})
	if err != nil {
		return homebrew.Rule{}, err
	}
	return homebrew.Rule{When: homebrew.When{Event: cardPlayedEvent, Args: args}, Timing: timing, Then: then}, nil
}

// SetEffects makes the card's rule say exactly these effects. Steps in the rule
// that are not sheet changes (a Director added a tracker step by hand) stay,
// after the card's own; a rule left with no steps is removed.
func (a *decksCardRules) SetEffects(ctx context.Context, campaignID string, by decks.Viewer, d decks.Deck, c decks.Card, effects []decks.Effect) error {
	hb, err := a.workshop()
	if err != nil {
		if len(effects) == 0 {
			return nil
		}
		return err
	}
	var steps []homebrew.Do
	if len(effects) > 0 {
		step, err := stepOf(effects)
		if err != nil {
			return err
		}
		steps = []homebrew.Do{step}
	}
	defer a.lock(campaignID)()
	// The recipe is the Director's shared one: a player whose keep made it is
	// not its creator, so it carries no creator at all.
	who := director("")
	var last error
	for try := 0; try < conflictRetries; try++ {
		if last = a.setOnce(ctx, hb, campaignID, who, d, c, steps); !isConflict(last) {
			return last
		}
	}
	return last
}

func isConflict(err error) bool {
	var ae *apperror.AppError
	return errors.As(err, &ae) && ae.Code == 409
}

// setOnce reads the recipes and writes the one change; a conflict means
// another save got there first and the caller reads again.
func (a *decksCardRules) setOnce(ctx context.Context, hb homebrew.Service, campaignID string, who homebrew.Viewer, d decks.Deck, c decks.Card, steps []homebrew.Do) error {
	rs, err := a.marked(ctx, hb, campaignID)
	if err != nil {
		return err
	}
	// The card's rule is wherever it already is.
	for _, rec := range rs {
		for i, rule := range rec.Doc.Rules {
			if args, ok := ruleCard(rule); !ok || args.CardID != c.ID {
				continue
			}
			then := append([]homebrew.Do{}, steps...)
			for _, s := range rule.Then {
				if s.Action != sheetChangeAction {
					then = append(then, s)
				}
			}
			doc := cloneDoc(rec.Doc)
			if len(then) == 0 {
				doc.Rules = append(doc.Rules[:i:i], doc.Rules[i+1:]...)
				doc.Layout = shiftLayout(doc.Layout, i)
			} else {
				nr, err := cardRule(d, c, rule.Timing, then)
				if err != nil {
					return err
				}
				doc.Rules[i] = nr
			}
			return a.save(ctx, hb, campaignID, who, rec, doc, c.ID)
		}
	}
	if len(steps) == 0 {
		return nil
	}
	nr, err := cardRule(d, c, homebrew.TimingNow, steps)
	if err != nil {
		return err
	}
	// A new rule goes in the first recipe with room, so a campaign past a
	// recipe's limit grows another and nothing is refused for being popular.
	for _, rec := range rs {
		if len(rec.Doc.Rules) < homebrew.MaxRules {
			doc := cloneDoc(rec.Doc)
			doc.Rules = append(doc.Rules, nr)
			return a.save(ctx, hb, campaignID, who, rec, doc, c.ID)
		}
	}
	return a.create(ctx, hb, campaignID, who, rs, nr)
}

// cloneDoc copies the lists a change edits, so a retry reads the stored recipe
// again rather than a half-edited one.
func cloneDoc(in homebrew.Doc) homebrew.Doc {
	out := in
	out.Rules = append([]homebrew.Rule{}, in.Rules...)
	if in.Layout != nil {
		out.Layout = make(map[string]homebrew.Pos, len(in.Layout))
		for k, v := range in.Layout {
			out.Layout[k] = v
		}
	}
	return out
}

// shiftLayout drops the cards of a removed rule and moves the later rules' cards
// up, so each still sits where the Director put it. Keys are "r<rule>" and
// "r<rule>.<step>"; part cards ("p:...") are untouched.
func shiftLayout(layout map[string]homebrew.Pos, removed int) map[string]homebrew.Pos {
	if layout == nil {
		return nil
	}
	out := make(map[string]homebrew.Pos, len(layout))
	for k, v := range layout {
		if !strings.HasPrefix(k, "r") {
			out[k] = v
			continue
		}
		head, tail, _ := strings.Cut(k[1:], ".")
		var n int
		if _, err := fmt.Sscanf(head, "%d", &n); err != nil {
			out[k] = v
			continue
		}
		switch {
		case n == removed:
			continue
		case n > removed:
			n--
		}
		nk := fmt.Sprintf("r%d", n)
		if tail != "" {
			nk += "." + tail
		}
		out[nk] = v
	}
	return out
}

// save writes the recipe. A rule left stale by a change to the sheet (a
// condition option removed) would make the Workshop refuse every save of the
// shared recipe, which would block every card; so when the save is refused the
// rules that no longer check out on their own are moved to an off recipe a
// Director can fix, and the save goes on without them. The card being saved
// (ownCard) is never set aside: its refusal is the Director's to read.
func (a *decksCardRules) save(ctx context.Context, hb homebrew.Service, campaignID string, who homebrew.Viewer, rec *homebrew.Recipe, doc homebrew.Doc, ownCard string) error {
	in := homebrew.RecipeInput{Name: rec.Name, Doc: doc, Version: rec.Version}
	_, err := hb.Update(ctx, campaignID, rec.ID, who, in)
	if !isRefusal(err) {
		return err
	}
	kept, stale := a.splitStale(ctx, hb, campaignID, who, rec, doc, ownCard)
	if len(stale) == 0 {
		return err
	}
	// Set aside first: a failure after this leaves the rule in both places, and
	// the repeat is harmless, where the other order could lose it.
	if _, aerr := hb.SetAside(ctx, campaignID, who, cardRulesAsideMarker, cardRulesAsideName, stale); aerr != nil {
		slog.Error("decks: a stale card rule could not be set aside", slog.String("campaign_id", campaignID), slog.Any("error", aerr))
		return err
	}
	for _, r := range stale {
		card, _ := ruleCard(r)
		slog.Warn("decks: a card rule no longer checks out and was set aside for fixing", slog.String("campaign_id", campaignID), slog.String("recipe", rec.ID), slog.String("card_id", card.CardID))
	}
	in.Doc = kept
	_, err = hb.Update(ctx, campaignID, rec.ID, who, in)
	return err
}

// isRefusal is the Workshop saying a recipe's content is not valid, as opposed
// to a lost race (409) or a failure.
func isRefusal(err error) bool {
	var ae *apperror.AppError
	return errors.As(err, &ae) && ae.Code == 422
}

// splitStale separates the rules the Workshop refuses on their own, other than
// ownCard's, from the doc and returns the doc without them. A check that fails
// for any other reason keeps the rule.
func (a *decksCardRules) splitStale(ctx context.Context, hb homebrew.Service, campaignID string, who homebrew.Viewer, rec *homebrew.Recipe, doc homebrew.Doc, ownCard string) (homebrew.Doc, []homebrew.Rule) {
	out := cloneDoc(doc)
	out.Rules = nil
	var stale []homebrew.Rule
	for i, rule := range doc.Rules {
		args, isCard := ruleCard(rule)
		if isCard && args.CardID == ownCard {
			out.Rules = append(out.Rules, rule)
			continue
		}
		err := hb.Check(ctx, campaignID, rec.ID, who, homebrew.RecipeInput{Name: rec.Name, Doc: homebrew.Doc{Rules: []homebrew.Rule{rule}}, Version: rec.Version})
		if !isRefusal(err) {
			out.Rules = append(out.Rules, rule)
			continue
		}
		out.Layout = shiftLayout(out.Layout, i-len(stale))
		stale = append(stale, rule)
	}
	return out, stale
}

// create makes the recipe, named so it does not collide with a recipe a
// Director already called "Card rules".
func (a *decksCardRules) create(ctx context.Context, hb homebrew.Service, campaignID string, who homebrew.Viewer, have []*homebrew.Recipe, first homebrew.Rule) error {
	list, err := hb.List(ctx, campaignID, who)
	if err != nil {
		return err
	}
	taken := map[string]bool{}
	for _, s := range list {
		taken[strings.ToLower(s.Name)] = true
	}
	name := cardRulesName
	for n := len(have) + 1; taken[strings.ToLower(name)]; n++ {
		name = fmt.Sprintf("%s (%d)", cardRulesName, n)
	}
	_, err = hb.Create(homebrew.WithMarker(ctx, cardRulesMarker), campaignID, who,
		homebrew.RecipeInput{Name: name, Doc: homebrew.Doc{Rules: []homebrew.Rule{first}}})
	return err
}

// Refresh puts the deck's and cards' current names into the rules that name
// these cards. The rules match by id, so this only keeps the labels the
// Workshop shows true.
func (a *decksCardRules) Refresh(ctx context.Context, campaignID string, d decks.Deck, cards []decks.Card) error {
	hb, err := a.workshop()
	if err != nil {
		return nil
	}
	byID := make(map[string]decks.Card, len(cards))
	for _, c := range cards {
		byID[c.ID] = c
	}
	defer a.lock(campaignID)()
	var last error
	for try := 0; try < conflictRetries; try++ {
		if last = a.refreshOnce(ctx, hb, campaignID, d, byID); !isConflict(last) {
			return last
		}
	}
	return last
}

func (a *decksCardRules) refreshOnce(ctx context.Context, hb homebrew.Service, campaignID string, d decks.Deck, byID map[string]decks.Card) error {
	rs, err := a.marked(ctx, hb, campaignID)
	if err != nil {
		return err
	}
	for _, rec := range rs {
		doc := cloneDoc(rec.Doc)
		changed := false
		for i, rule := range doc.Rules {
			args, ok := ruleCard(rule)
			if !ok {
				continue
			}
			c, ok := byID[args.CardID]
			if !ok || (args.Deck == d.Name && args.Card == c.Name) {
				continue
			}
			nr, err := cardRule(d, c, rule.Timing, rule.Then)
			if err != nil {
				return err
			}
			nr.When.Test = rule.When.Test
			doc.Rules[i], changed = nr, true
		}
		if changed {
			if err := a.save(ctx, hb, campaignID, director(""), rec, doc, ""); err != nil {
				return err
			}
		}
	}
	return nil
}

// Forget removes the rules of cards that are gone: such a rule can never match
// again. An emptied recipe stays, since a Director may have renamed or added to it.
func (a *decksCardRules) Forget(ctx context.Context, campaignID string, cardIDs []string) error {
	hb, err := a.workshop()
	if err != nil {
		return nil
	}
	gone := make(map[string]bool, len(cardIDs))
	for _, id := range cardIDs {
		gone[id] = true
	}
	defer a.lock(campaignID)()
	var last error
	for try := 0; try < conflictRetries; try++ {
		if last = a.forgetOnce(ctx, hb, campaignID, gone); !isConflict(last) {
			return last
		}
	}
	return last
}

func (a *decksCardRules) forgetOnce(ctx context.Context, hb homebrew.Service, campaignID string, gone map[string]bool) error {
	rs, err := a.marked(ctx, hb, campaignID)
	if err != nil {
		return err
	}
	for _, rec := range rs {
		doc := cloneDoc(rec.Doc)
		kept := doc.Rules[:0:0]
		layout := doc.Layout
		removed := 0
		for i, rule := range doc.Rules {
			if args, ok := ruleCard(rule); ok && gone[args.CardID] {
				layout = shiftLayout(layout, i-removed)
				removed++
				continue
			}
			kept = append(kept, rule)
		}
		if removed == 0 {
			continue
		}
		doc.Rules, doc.Layout = kept, layout
		if err := a.save(ctx, hb, campaignID, director(""), rec, doc, ""); err != nil {
			return err
		}
	}
	return nil
}
