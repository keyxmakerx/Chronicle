package entities

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// play_effect.go is the pure half of "a card that says what it does": it works
// out what a list of effects does to one hero's sheet, and what undoing them
// does, without touching storage. The Director's card names fields of the
// character sheet; this file is the only place that reads their play blocks
// for that purpose, so the bounds are the ones the owner's own edits obey.

// Play effect kinds, as a deck card names them.
const (
	PlayEffectNumber    = "number"
	PlayEffectCondition = "condition"
)

// PlayEffect is one change a card asks of a hero's sheet.
type PlayEffect struct {
	Kind  string
	Field string
	// By is the whole amount a number moves by (not zero).
	By int
	// Value is the condition a condition effect puts on.
	Value string
}

// PlayEffectResult is what one effect did to one sheet, enough to take it back.
type PlayEffectResult struct {
	Kind  string
	Field string
	Label string
	// From and To are a number's value before and after the clamp. They stay
	// floats so a sheet holding 10.5 is taken back to 10.5, not to 10.
	From, To float64
	// Condition is the condition a condition effect names; Already says it was
	// on the sheet before, so taking the play back leaves it there.
	Condition string
	Already   bool
}

// IsCharacterType reports whether a category is one a hero page belongs to, by
// the same rule that decides which pages a player may claim.
func IsCharacterType(et *EntityType) bool { return isClaimableType(et) }

// PlayDefsFor is every field a hero page has: its category's, minus the ones
// a Director hid on just this page, plus the ones added to it. A hidden field
// is not on the sheet, so a card must not reach it either.
func PlayDefsFor(et *EntityType, e *Entity) []FieldDefinition {
	var typeFields []FieldDefinition
	if et != nil {
		typeFields = et.Fields
	}
	var overrides *FieldOverrides
	if e != nil {
		overrides = e.FieldOverrides
	}
	return MergeFields(typeFields, overrides)
}

// effectKind says which effect kind a play block can carry, "" for none. A
// field kept to the GM, or one the system does not let the hero's owner change
// in play, is never a target: a card must not reach what the owner could not.
func effectKind(f *FieldDefinition) string {
	if f == nil || f.GMOnly || f.Play == nil || f.Play.Edit != playEditOwner {
		return ""
	}
	switch f.Play.Kind {
	case playKindCounter, playKindResource:
		return PlayEffectNumber
	case "conditions":
		return PlayEffectCondition
	}
	return ""
}

// PlayEffectFields lists the fields of every character category that a card
// may name, one per key (the first category that has a key wins), in key order.
func PlayEffectFields(types []EntityType) []FieldDefinition {
	seen := map[string]bool{}
	var out []FieldDefinition
	for i := range types {
		if !isClaimableType(&types[i]) {
			continue
		}
		for _, f := range types[i].Fields {
			f := f
			if seen[f.Key] || effectKind(&f) == "" {
				continue
			}
			seen[f.Key] = true
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// PlayFieldLabel is a field's label as a message shows it.
func PlayFieldLabel(f FieldDefinition) string { return fieldName(f) }

// byKey indexes fields by key.
func byKey(defs []FieldDefinition) map[string]*FieldDefinition {
	m := make(map[string]*FieldDefinition, len(defs))
	for i := range defs {
		m[defs[i].Key] = &defs[i]
	}
	return m
}

// stepNumber moves cur by by and clamps to the block's bounds. A number
// already outside a bound is not pulled back by a move away from it: only the
// move itself is held to the bound, so a card never takes more than it gave.
func stepNumber(cur, by float64, lo *float64, hi float64, hasHi bool) float64 {
	n := cur + by
	if by > 0 && hasHi && n > hi {
		n = math.Max(hi, cur)
	}
	if by < 0 && lo != nil && n < *lo {
		n = math.Min(*lo, cur)
	}
	return n
}

// readNumber reads a stored number. The Director's attributes form saves every
// field as text, so a hero holds "12" as often as 12. Absent and empty text are
// missing (present false, read as 0 by the caller); text that is not a number
// is an error, so a card never treats what it cannot read as 0 and writes over
// it.
func readNumber(v any, label string) (n float64, present bool, err error) {
	switch x := v.(type) {
	case nil:
		return 0, false, nil
	case string:
		t := strings.TrimSpace(x)
		if t == "" {
			return 0, false, nil
		}
		f, perr := strconv.ParseFloat(t, 64)
		if perr != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false, apperror.NewBadRequest(fmt.Sprintf("%s holds %q, which isn't a number, so the card can't change it", label, t))
		}
		return f, true, nil
	}
	f, ok := playNumber(v)
	if !ok {
		return 0, false, apperror.NewBadRequest(fmt.Sprintf("%s doesn't hold a number the card can read", label))
	}
	return f, true, nil
}

// numberBound is the highest value a number may reach: its max_field's current
// value in the running copy (a card may have moved it earlier), else the
// block's literal max. A max_field that is absent or empty is no bound.
func numberBound(work map[string]any, fields map[string]*FieldDefinition, p *FieldPlay) (float64, bool, error) {
	if p.MaxField != "" {
		label := p.MaxField
		if def := fields[p.MaxField]; def != nil {
			label = fieldName(*def)
		}
		return readNumber(work[p.MaxField], label)
	}
	if p.Max != nil {
		return *p.Max, true, nil
	}
	return 0, false, nil
}

// storedConditions is a conditions field as read: its items, and whether it was
// stored as JSON text so it is written back the same way.
type storedConditions struct {
	items []any
	text  bool
}

// conditionList reads a stored conditions field: a JSON list as text (what a
// system's sheet stores) or a list already. Items are ids or {name,...}
// objects and are kept as they are. A non-empty value that is not a list is an
// error, so a card never overwrites what it cannot read. An absent field is
// written as text, the form a sheet saves.
func conditionList(v any) (storedConditions, error) {
	switch x := v.(type) {
	case nil:
		return storedConditions{text: true}, nil
	case []any:
		return storedConditions{items: append([]any{}, x...)}, nil
	case string:
		if strings.TrimSpace(x) == "" {
			return storedConditions{text: true}, nil
		}
		var out []any
		if err := json.Unmarshal([]byte(x), &out); err != nil {
			return storedConditions{}, fmt.Errorf("conditions are not a list")
		}
		return storedConditions{items: out, text: true}, nil
	}
	return storedConditions{}, fmt.Errorf("conditions are not a list")
}

func conditionName(item any) string {
	switch x := item.(type) {
	case string:
		return x
	case map[string]any:
		if n, ok := x["name"].(string); ok {
			return n
		}
	}
	return ""
}

// sameCondition compares names the way the sheet's picker does not need to:
// without regard to case, so "Prone" on a sheet is the card's "prone".
func sameCondition(item any, name string) bool {
	return strings.EqualFold(strings.TrimSpace(conditionName(item)), strings.TrimSpace(name))
}

func hasCondition(list []any, name string) bool {
	for _, it := range list {
		if sameCondition(it, name) {
			return true
		}
	}
	return false
}

// encode writes the list back in the shape it was read in.
func (c storedConditions) encode(items []any) any {
	if items == nil {
		items = []any{}
	}
	if !c.text {
		return items
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// PlanPlayEffects works out what the effects do to the hero's sheet: the keys
// to merge into its fields and one result per effect. It changes nothing and
// is all or nothing: one effect the sheet cannot take refuses the lot, so a
// card never half applies. Effects are worked through in order against a
// running copy, so a later bound sees an earlier change.
func PlanPlayEffects(e *Entity, defs []FieldDefinition, effects []PlayEffect) (map[string]any, []PlayEffectResult, error) {
	fields := byKey(defs)
	work := cloneFields(e.FieldsData)
	patch := map[string]any{}
	out := make([]PlayEffectResult, 0, len(effects))
	for _, ef := range effects {
		f := fields[ef.Field]
		kind := effectKind(f)
		if kind == "" || kind != ef.Kind {
			return nil, nil, apperror.NewBadRequest(fmt.Sprintf("this hero's sheet has no %q a card can change", ef.Field))
		}
		label := fieldName(*f)
		switch kind {
		case PlayEffectNumber:
			cur, _, err := readNumber(work[ef.Field], label)
			if err != nil {
				return nil, nil, err
			}
			hi, hasHi, err := numberBound(work, fields, f.Play)
			if err != nil {
				return nil, nil, err
			}
			n := stepNumber(cur, float64(ef.By), f.Play.Min, hi, hasHi)
			if n != cur {
				work[ef.Field], patch[ef.Field] = n, n
			}
			out = append(out, PlayEffectResult{Kind: kind, Field: ef.Field, Label: label, From: cur, To: n})
		case PlayEffectCondition:
			cl, err := conditionList(work[ef.Field])
			if err != nil {
				return nil, nil, apperror.NewBadRequest(fmt.Sprintf("%s can't be read as a list of conditions", label))
			}
			res := PlayEffectResult{Kind: kind, Field: ef.Field, Label: label, Condition: ef.Value}
			if hasCondition(cl.items, ef.Value) {
				res.Already = true
			} else {
				v := cl.encode(append(cl.items, ef.Value))
				work[ef.Field], patch[ef.Field] = v, v
			}
			out = append(out, res)
		}
	}
	return patch, out, nil
}

// PlanPlayUndo works out how to take a play back from the hero's sheet as it is
// now: each number moves back by what the play moved it, clamped again, and
// only a condition the play added comes off. A field the sheet no longer has
// is left alone. The results say what the undo did.
func PlanPlayUndo(e *Entity, defs []FieldDefinition, done []PlayEffectResult) (map[string]any, []PlayEffectResult, error) {
	fields := byKey(defs)
	work := cloneFields(e.FieldsData)
	patch := map[string]any{}
	out := make([]PlayEffectResult, 0, len(done))
	// Back to front, so a field named twice unwinds in the order it was wound.
	for i := len(done) - 1; i >= 0; i-- {
		d := done[i]
		f := fields[d.Field]
		if effectKind(f) != d.Kind {
			continue
		}
		label := fieldName(*f)
		switch d.Kind {
		case PlayEffectNumber:
			moved := d.To - d.From
			if moved == 0 {
				continue
			}
			cur, _, err := readNumber(work[d.Field], label)
			if err != nil {
				return nil, nil, err
			}
			hi, hasHi, err := numberBound(work, fields, f.Play)
			if err != nil {
				return nil, nil, err
			}
			n := stepNumber(cur, -moved, f.Play.Min, hi, hasHi)
			if n != cur {
				work[d.Field], patch[d.Field] = n, n
			}
			out = append(out, PlayEffectResult{Kind: d.Kind, Field: d.Field, Label: label, From: cur, To: n})
		case PlayEffectCondition:
			if d.Already {
				continue
			}
			cl, err := conditionList(work[d.Field])
			if err != nil {
				return nil, nil, apperror.NewBadRequest(fmt.Sprintf("%s can't be read as a list of conditions", label))
			}
			// Only the last match comes off: the play appended the one it added,
			// and any duplicate before it was the sheet's own.
			at := -1
			for i, it := range cl.items {
				if sameCondition(it, d.Condition) {
					at = i
				}
			}
			if at < 0 {
				continue
			}
			kept := make([]any, 0, len(cl.items))
			kept = append(append(kept, cl.items[:at]...), cl.items[at+1:]...)
			v := cl.encode(kept)
			work[d.Field], patch[d.Field] = v, v
			out = append(out, PlayEffectResult{Kind: d.Kind, Field: d.Field, Label: label, Condition: d.Condition})
		}
	}
	return patch, out, nil
}
