package decks

// effects.go is "cards that say what they do": a card carries up to four
// effects. A fate card's one effect, a bend, is the deck's own and is stored
// with the card. A number or a condition on the hero's sheet is a Homebrew
// rule ("when this card is played, change the hero's sheet"): decks saves it
// and reads it back through CardRules, declared here and implemented in
// internal/app over the Workshop, so decks imports no other plugin and applies
// nothing itself.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/keyxmakerx/chronicle/internal/changesource"
)

// Effect kinds.
const (
	EffectNumber    = "number"
	EffectCondition = "condition"
	// EffectBend is a fate card's one effect: it bends a roll beside the dice
	// (see bend.go) and touches no sheet field.
	EffectBend = "bend"
)

// How a bend bends a roll. The rolls side decides the result; these are only
// the words a card may carry.
const (
	BendEdge   = "edge"
	BendReroll = "reroll"
)

// bendHows is every way a card may bend, in one list so the decoder, the
// checker and their messages agree.
var bendHows = []string{BendEdge, BendReroll}

// bendAloneWords is what a Director is told when a bend is mixed with another
// effect: a fate card does one thing.
const bendAloneWords = "a fate card does one thing, it bends a roll; take its other effects off or make a second card"

// Limits on a card's effects.
const (
	MaxEffects  = 4
	MaxEffectBy = 999
)

// effectsBudget (a var only so a test can shorten it) bounds the work after a move has committed. It runs on a
// context cut loose from the request, so a player closing the tab mid-play
// cannot leave a played fate card half done.
var effectsBudget = 10 * time.Second

// ActUndo is the log line for a card an undo returned to a hero's hand.
const ActUndo = "undone"

// Effect is one thing a card does to the hero it is played for.
type Effect struct {
	Kind string `json:"kind"`
	// Field is a play field of the campaign's character sheet; a bend has none.
	Field string `json:"field,omitempty"`
	// By is the whole amount a number effect moves the field by, never 0.
	By int `json:"by,omitempty"`
	// Value is the condition a condition effect puts on.
	Value string `json:"value,omitempty"`
	// Label is the field's name on the sheet, filled by the server when the
	// effect is saved so a face can say it without asking the sheet. A value
	// sent in a request is ignored.
	Label string `json:"label,omitempty"`
	// How is how a bend bends a roll: "edge" or "reroll".
	How string `json:"how,omitempty"`
}

// EffectList is a card's effects as they arrive in a request. Its decoder
// refuses an unknown kind or key by name, so a typo is never stored as an
// effect that quietly does nothing; the sheet is checked by checkEffects.
type EffectList []Effect

// UnmarshalJSON accepts a list of effects, and null or [] for none.
func (l *EffectList) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		*l = nil
		return nil
	}
	var items []map[string]json.RawMessage
	if err := json.Unmarshal(b, &items); err != nil {
		return errInvalid("a card's effects must be a list")
	}
	if len(items) > MaxEffects {
		return errInvalid(fmt.Sprintf("a card can have at most %d effects", MaxEffects))
	}
	out := make(EffectList, 0, len(items))
	for i, item := range items {
		n := i + 1
		var e Effect
		for k := range item {
			switch k {
			case "kind", "field", "by", "value", "label", "how":
			default:
				return errInvalid(fmt.Sprintf("effect %d has an unknown key %q", n, k))
			}
		}
		if err := json.Unmarshal(item["kind"], &e.Kind); err != nil || (e.Kind != EffectNumber && e.Kind != EffectCondition && e.Kind != EffectBend) {
			return errInvalid(fmt.Sprintf(`effect %d needs a "kind" of "number", "condition" or "bend"`, n))
		}
		if e.Kind == EffectBend {
			if err := decodeBend(n, item, &e); err != nil {
				return err
			}
			out = append(out, e)
			continue
		}
		if _, ok := item["how"]; ok {
			return errInvalid(fmt.Sprintf(`effect %d: only a bend has a "how"`, n))
		}
		if err := json.Unmarshal(item["field"], &e.Field); err != nil || e.Field == "" {
			return errInvalid(fmt.Sprintf(`effect %d needs a "field"`, n))
		}
		if _, ok := item["by"]; ok && e.Kind == EffectCondition {
			return errInvalid(fmt.Sprintf(`effect %d: a condition has no "by"`, n))
		}
		if _, ok := item["value"]; ok && e.Kind == EffectNumber {
			return errInvalid(fmt.Sprintf(`effect %d: a number has no "value"`, n))
		}
		if raw, ok := item["by"]; ok {
			var by float64
			if err := json.Unmarshal(raw, &by); err != nil || by != math.Trunc(by) || math.Abs(by) > MaxEffectBy {
				return errInvalid(fmt.Sprintf(`effect %d: "by" must be a whole number between -%d and %d`, n, MaxEffectBy, MaxEffectBy))
			}
			e.By = int(by)
		}
		if raw, ok := item["value"]; ok {
			if err := json.Unmarshal(raw, &e.Value); err != nil {
				return errInvalid(fmt.Sprintf(`effect %d: "value" must be text`, n))
			}
		}
		out = append(out, e)
	}
	if hasBend(out) && len(out) > 1 {
		return errInvalid(bendAloneWords)
	}
	*l = out
	return nil
}

// decodeBend reads a bend's "how". A bend names no sheet field, amount or
// condition, since it touches no sheet.
func decodeBend(n int, item map[string]json.RawMessage, e *Effect) error {
	for _, k := range []string{"field", "by", "value"} {
		if _, ok := item[k]; ok {
			return errInvalid(fmt.Sprintf(`effect %d: a bend has no %q`, n, k))
		}
	}
	if err := json.Unmarshal(item["how"], &e.How); err != nil || !contains(bendHows, e.How) {
		return errInvalid(fmt.Sprintf(`effect %d: a bend's "how" must be "edge" or "reroll"`, n))
	}
	return nil
}

// hasBend is whether any effect is a bend.
func hasBend(e []Effect) bool {
	for _, x := range e {
		if x.Kind == EffectBend {
			return true
		}
	}
	return false
}

// bendOf is a card's bend: its one effect, when that is a bend. A card with
// stored effects that mix a bend with others (written some way that skipped
// the checks) is not a fate card, so it plays as the plain effects it has.
func bendOf(card Card) (Effect, bool) {
	if len(card.Effects) == 1 && card.Effects[0].Kind == EffectBend {
		return card.Effects[0], true
	}
	return Effect{}, false
}

func effectsOrEmpty(e []Effect) []Effect {
	if e == nil {
		return []Effect{}
	}
	return e
}

// encodeEffects is the stored text, "" for none. Only a bend is stored with
// the card: a number or a condition lives in the Homebrew rule saved for it,
// and a copy left here would be a second, stale source.
func encodeEffects(e []Effect) string {
	if !hasBend(e) {
		return ""
	}
	b, err := json.Marshal(e)
	if err != nil {
		return ""
	}
	return string(b)
}

// decodeEffects reads a stored list. One that no longer parses reads as none:
// the card then does nothing when played, and listing a deck is never refused
// over it. The save path is strict and cannot write one.
func decodeEffects(stored string) []Effect {
	if stored == "" {
		return nil
	}
	var out []Effect
	if err := json.Unmarshal([]byte(stored), &out); err != nil {
		return nil
	}
	if len(out) > MaxEffects {
		out = out[:MaxEffects]
	}
	return out
}

// PlayField is a field of the character sheet that a card's effect may name.
type PlayField struct {
	Key   string
	Label string
	// Kind is the play block's kind: counter, resource or conditions.
	Kind string
	// Options are the values a conditions field allows.
	Options []string
}

// CardRules is where a card's number and condition effects live: one Homebrew
// rule per card, "when this card is played, change the hero's sheet", kept in
// step with the card. It is owned here and implemented in internal/app over
// the Workshop, so decks never imports another plugin. Without one no such
// effect can be saved and a card carries none.
type CardRules interface {
	// PlayFields lists the character sheet's fields a card may name: play
	// blocks of kind counter, resource or conditions that are not the GM's.
	PlayFields(ctx context.Context, campaignID string) ([]PlayField, error)
	// Effects reads the number and condition effects the saved rules give
	// each of these cards, by card id; a card with none is absent. It is one
	// call for many cards because a deck is read whole.
	Effects(ctx context.Context, campaignID string, cardIDs []string) (map[string][]Effect, error)
	// SetEffects makes the card's rule say exactly these effects, creating it
	// on first use; none removes the rule. The Workshop's own checks decide
	// whether they are valid, as a Director, and its plain sentences come back
	// as validation errors. Steps a Director added to the rule by hand are kept.
	SetEffects(ctx context.Context, campaignID string, by Viewer, deck Deck, card Card, effects []Effect) error
	// Refresh puts the deck's and cards' current names into the rules that
	// have them; the rules match by id, so a rename never breaks one.
	Refresh(ctx context.Context, campaignID string, deck Deck, cards []Card) error
	// Forget removes the rules of cards that no longer exist.
	Forget(ctx context.Context, campaignID string, cardIDs []string) error
	// RecipeID is the recipe the rules live in, for the editor's link to the
	// Workshop; ok is false before any card has a rule.
	RecipeID(ctx context.Context, campaignID string) (id string, ok bool, err error)
}

// WithCardRules sets where a card's number and condition effects are kept.
func WithCardRules(r CardRules) Option { return func(s *service) { s.rules = r } }

// EffectFieldView is one thing on the character sheet a card's effect may
// name, as the card editor offers it.
type EffectFieldView struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Kind is counter or resource (a number effect) or conditions.
	Kind string `json:"kind"`
	// Options are the conditions a conditions field allows.
	Options []string `json:"options"`
}

// EffectFieldsView is what the card editor may offer for a card's effects.
// Available is false when no character sheet or Workshop is wired, so the
// editor says effects cannot be set here instead of offering nothing.
// RuleRecipe is the Workshop recipe the effects are saved in, once there is one.
type EffectFieldsView struct {
	Available  bool              `json:"available"`
	Fields     []EffectFieldView `json:"fields"`
	MaxEffects int               `json:"maxEffects"`
	RuleRecipe string            `json:"ruleRecipe,omitempty"`
}

// EffectFields lists the sheet's play fields a card may name. It is for
// Directors: the editor is theirs, and a sheet's field names are not a
// player's to read through a card.
func (s *service) EffectFields(ctx context.Context, campaignID string, v Viewer) (EffectFieldsView, error) {
	if err := directorOnly(v); err != nil {
		return EffectFieldsView{}, err
	}
	out := EffectFieldsView{Fields: []EffectFieldView{}, MaxEffects: MaxEffects}
	if s.rules == nil {
		return out, nil
	}
	fields, err := s.rules.PlayFields(ctx, campaignID)
	if err != nil {
		return EffectFieldsView{}, apperrorInternal(err)
	}
	out.Available = true
	for _, f := range fields {
		opts := f.Options
		if opts == nil {
			opts = []string{}
		}
		out.Fields = append(out.Fields, EffectFieldView{Key: f.Key, Label: f.Label, Kind: f.Kind, Options: opts})
	}
	// A recipe that can't be found only leaves the link out.
	if id, ok, err := s.rules.RecipeID(ctx, campaignID); err == nil && ok {
		out.RuleRecipe = id
	}
	return out, nil
}

// CheckEffects is checkEffects for a caller outside the package.
func (s *service) CheckEffects(ctx context.Context, campaignID string, in []Effect) ([]Effect, error) {
	return s.checkEffects(ctx, campaignID, in)
}

// checkEffects validates a card's effects against the character sheet and
// returns them normalized, with each field's label filled in. Every writer of
// a card's effects calls it. Its messages are for a Director.
func (s *service) checkEffects(ctx context.Context, campaignID string, in []Effect) ([]Effect, error) {
	if len(in) == 0 {
		return nil, nil
	}
	if len(in) > MaxEffects {
		return nil, errInvalid(fmt.Sprintf("a card can have at most %d effects", MaxEffects))
	}
	// A bend needs no sheet, so it saves even where none is wired.
	if hasBend(in) {
		if len(in) > 1 {
			return nil, errInvalid(bendAloneWords)
		}
		if !contains(bendHows, in[0].How) {
			return nil, errInvalid(`a bend's "how" must be "edge" or "reroll"`)
		}
		return []Effect{{Kind: EffectBend, How: in[0].How}}, nil
	}
	if s.rules == nil {
		return nil, errInvalid("effects can't be saved on a card here: the character sheet or the Homebrew Workshop isn't available")
	}
	fields, err := s.rules.PlayFields(ctx, campaignID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	byKey := make(map[string]PlayField, len(fields))
	for _, f := range fields {
		byKey[f.Key] = f
	}
	out := make([]Effect, 0, len(in))
	seen := map[string]bool{}
	for i, e := range in {
		n := i + 1
		f, ok := byKey[e.Field]
		if !ok {
			return nil, errInvalid(fmt.Sprintf("effect %d: %q is not a field of the character sheet that a card can change", n, e.Field))
		}
		clean := Effect{Kind: e.Kind, Field: f.Key, Label: f.Label}
		switch e.Kind {
		case EffectNumber:
			if f.Kind != "counter" && f.Kind != "resource" {
				return nil, errInvalid(fmt.Sprintf("effect %d: %s is not a number a card can move", n, f.Label))
			}
			if e.By == 0 || e.By < -MaxEffectBy || e.By > MaxEffectBy {
				return nil, errInvalid(fmt.Sprintf("effect %d: the amount must be a whole number from -%d to %d, not 0", n, MaxEffectBy, MaxEffectBy))
			}
			clean.By = e.By
		case EffectCondition:
			if f.Kind != "conditions" {
				return nil, errInvalid(fmt.Sprintf("effect %d: %s is not a list of conditions", n, f.Label))
			}
			if !contains(f.Options, e.Value) {
				return nil, errInvalid(fmt.Sprintf("effect %d: %q is not one of the conditions %s allows", n, e.Value, f.Label))
			}
			clean.Value = e.Value
		default:
			return nil, errInvalid(fmt.Sprintf(`effect %d needs a "kind" of "number", "condition" or "bend"`, n))
		}
		// The same number twice or the same condition twice would unwind in
		// an order the clamps could make differ from the play.
		key := clean.Kind + "\x00" + clean.Field + "\x00" + clean.Value
		if clean.Kind == EffectNumber {
			key = clean.Kind + "\x00" + clean.Field
		}
		if seen[key] {
			return nil, errInvalid(fmt.Sprintf("effect %d repeats an earlier one; combine them", n))
		}
		seen[key] = true
		out = append(out, clean)
	}
	return out, nil
}

// splitEffects separates what is stored with the card (a bend) from what is
// saved as a Homebrew rule (numbers and conditions).
func splitEffects(all []Effect) (stored, ruled []Effect) {
	for _, e := range all {
		if e.Kind == EffectBend {
			stored = append(stored, e)
		} else {
			ruled = append(ruled, e)
		}
	}
	return stored, ruled
}

// withRuleEffects adds the effects each card's Homebrew rule gives to the
// cards a deck is read with, so every view of a card (the editor, a face that
// is shown) says what it does as it did when the deck stored it. A rule store
// that cannot be read leaves the cards without them: the deck still opens.
func (s *service) withRuleEffects(ctx context.Context, campaignID string, cards []Card) []Card {
	if s.rules == nil || len(cards) == 0 {
		return cards
	}
	ids := make([]string, 0, len(cards))
	for _, c := range cards {
		ids = append(ids, c.ID)
	}
	ruled, err := s.rules.Effects(ctx, campaignID, ids)
	if err != nil {
		slog.Warn("decks: the cards' Homebrew rules could not be read", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return cards
	}
	if len(ruled) == 0 {
		return cards
	}
	out := make([]Card, len(cards))
	copy(out, cards)
	for i := range out {
		if e := ruled[out[i].ID]; len(e) > 0 {
			out[i].Effects = append(append([]Effect{}, out[i].Effects...), e...)
		}
	}
	return out
}

// withRowEffects does for the face-up cards lying on the table what
// withRuleEffects does for a deck's cards.
func (s *service) withRowEffects(ctx context.Context, campaignID string, rows []TableRow) {
	if s.rules == nil || len(rows) == 0 {
		return
	}
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.Face.CardID)
	}
	ruled, err := s.rules.Effects(ctx, campaignID, ids)
	if err != nil {
		slog.Warn("decks: the cards' Homebrew rules could not be read", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return
	}
	for i := range rows {
		if e := ruled[rows[i].Face.CardID]; len(e) > 0 {
			rows[i].Face.Effects = append(append([]Effect{}, rows[i].Face.Effects...), e...)
		}
	}
}

// ruleEffectsOf reads one card's number and condition effects from its rule.
func (s *service) ruleEffectsOf(ctx context.Context, campaignID, cardID string) ([]Effect, error) {
	if s.rules == nil {
		return nil, nil
	}
	m, err := s.rules.Effects(ctx, campaignID, []string{cardID})
	if err != nil {
		return nil, err
	}
	return m[cardID], nil
}

// saveRule makes a card's rule say these effects. With no rules store it can
// only be asked to clear nothing.
func (s *service) saveRule(ctx context.Context, campaignID string, v Viewer, d Deck, c Card, ruled []Effect) error {
	if s.rules == nil {
		if len(ruled) == 0 {
			return nil
		}
		return errInvalid("effects can't be saved on a card here: the Homebrew Workshop isn't available")
	}
	return s.rules.SetEffects(ctx, campaignID, v, d, c, ruled)
}

// forgetRules removes the rules of cards that are gone. It never fails the
// delete that caused it: a rule left behind names no card and does nothing.
func (s *service) forgetRules(ctx context.Context, campaignID string, cardIDs []string) {
	if s.rules == nil || len(cardIDs) == 0 {
		return
	}
	if err := s.rules.Forget(context.WithoutCancel(ctx), campaignID, cardIDs); err != nil {
		slog.Warn("decks: the rules of removed cards were not removed", slog.String("campaign_id", campaignID), slog.Any("error", err))
	}
}

// refreshRules puts new names into the rules of cards that were renamed. A
// rule's id match keeps working if this fails; only the Workshop's label is stale.
func (s *service) refreshRules(ctx context.Context, campaignID string, d Deck, cards []Card) {
	if s.rules == nil || len(cards) == 0 {
		return
	}
	if err := s.rules.Refresh(context.WithoutCancel(ctx), campaignID, d, cards); err != nil {
		slog.Warn("decks: the rules' card names were not refreshed", slog.String("campaign_id", campaignID), slog.Any("error", err))
	}
}

// afterCommit is the context for work that must finish once a move has
// committed: the request's values (the viewer's change source) without its
// cancellation, and a deadline of its own. The change source says the write is
// the player's own play, so their change feed records it.
func afterCommit(ctx context.Context, by Viewer, card string) (context.Context, context.CancelFunc) {
	actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), effectsBudget)
	actx = changesource.With(actx, changesource.Source{Kind: changesource.KindWeb, UserID: by.UserID, Label: "card: " + card})
	return actx, cancel
}
