package entities

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// play_edit.go is the owner's half of a system's play blocks: a number the
// system declares owner-editable during play (a counter or resource, such as
// a hero's Victories or Stamina) may be written by the hero's claimed owner,
// within the block's bounds. Core never names the fields; the manifest does.

// Play edit modes and kinds as stored on FieldDefinition.Play, matching the
// systems package's names.
const (
	playEditOwner      = "owner"
	playEditGM         = "gm"
	playKindCounter    = "counter"
	playKindResource   = "resource"
	playKindConditions = "conditions"
	playKindNames      = "names"
	playNumberLimit    = 1e9 // larger than any stat; keeps stored numbers exact
)

// playOwnerNumber reports whether f is a number the claimed owner may change
// during play. A GM-only field never is, whatever its block says.
func playOwnerNumber(f *FieldDefinition) bool {
	if f == nil || f.GMOnly || f.Play == nil || f.Play.Edit != playEditOwner {
		return false
	}
	return f.Play.Kind == playKindCounter || f.Play.Kind == playKindResource
}

// playOwnerConditions reports whether f is a list of conditions the owner may
// put on and take off during play, such as a hero's or a companion's.
func playOwnerConditions(f *FieldDefinition) bool {
	return f != nil && !f.GMOnly && f.Play != nil && f.Play.Edit == playEditOwner &&
		f.Play.Kind == playKindConditions && len(f.Play.Options) > 0
}

// checkPlayConditions checks an owner's conditions: empty or null clears
// them, otherwise a JSON list (as text, the way the sheet stores it, or as a
// list) of the block's options, each once. Anything else is refused whole, so
// a player's write can only name conditions the system lists.
func checkPlayConditions(f FieldDefinition, v any) error {
	var list []any
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		if strings.TrimSpace(x) == "" {
			return nil
		}
		if len(x) > 4096 || json.Unmarshal([]byte(x), &list) != nil {
			return apperror.NewBadRequest(fmt.Sprintf("%s takes a list of conditions", fieldName(f)))
		}
	case []any:
		list = x
	default:
		return apperror.NewBadRequest(fmt.Sprintf("%s takes a list of conditions", fieldName(f)))
	}
	allowed := make(map[string]bool, len(f.Play.Options))
	for _, o := range f.Play.Options {
		allowed[strings.ToLower(o)] = true
	}
	seen := map[string]bool{}
	for _, item := range list {
		name, ok := item.(string)
		if !ok || !allowed[strings.ToLower(name)] {
			return apperror.NewBadRequest(fmt.Sprintf("%s can only hold the conditions the system lists", fieldName(f)))
		}
		if seen[strings.ToLower(name)] {
			return apperror.NewBadRequest(fmt.Sprintf("%s lists a condition twice", fieldName(f)))
		}
		seen[strings.ToLower(name)] = true
	}
	return nil
}

// playOwnerNames reports whether f is a list of names the owner chooses for
// their hero, such as its spells or weapons.
func playOwnerNames(f *FieldDefinition) bool {
	return f != nil && !f.GMOnly && f.Play != nil && f.Play.Edit == playEditOwner && f.Play.Kind == playKindNames
}

// A names list is bounded in entries, and each new name in characters.
const (
	maxPlayNames      = 200
	maxPlayNameLength = 100
)

// checkPlayNames checks an owner's list of names: a JSON list as text, each
// entry a plain name or an entry the hero already holds, unchanged (Foundry
// sends objects with a name and more). So an owner adds and takes off names,
// and can never write anything else into an entry.
func checkPlayNames(entity *Entity, f FieldDefinition, v any) error {
	if v == nil {
		return nil
	}
	text, ok := v.(string)
	if ok && strings.TrimSpace(text) == "" {
		return nil
	}
	var list []any
	if !ok || json.Unmarshal([]byte(text), &list) != nil {
		return apperror.NewBadRequest(fmt.Sprintf("%s takes a list of names", fieldName(f)))
	}
	if len(list) > maxPlayNames {
		return apperror.NewBadRequest(fmt.Sprintf("%s holds at most %d names", fieldName(f), maxPlayNames))
	}
	var held []any
	if entity != nil {
		if s, isText := entity.FieldsData[f.Key].(string); isText {
			_ = json.Unmarshal([]byte(s), &held)
		}
	}
	seen := map[string]bool{}
	for _, item := range list {
		name, plain := item.(string)
		if !plain {
			if !slices.ContainsFunc(held, func(h any) bool { return reflect.DeepEqual(h, item) }) {
				return apperror.NewBadRequest(fmt.Sprintf("%s takes names only", fieldName(f)))
			}
			obj, _ := item.(map[string]any)
			name, _ = obj["name"].(string)
		}
		id := strings.ToLower(strings.TrimSpace(name))
		if plain && (id == "" || utf8.RuneCountInString(name) > maxPlayNameLength || seen[id]) {
			return apperror.NewBadRequest(fmt.Sprintf("%s takes different names of up to %d characters", fieldName(f), maxPlayNameLength))
		}
		seen[id] = true
	}
	return nil
}

// playNumber reads a written number. JSON numbers arrive as float64; a
// json.Number or an integer type is taken too. Text is never a number here,
// so a stat can't be typed into as words.
func playNumber(v any) (float64, bool) {
	var n float64
	switch x := v.(type) {
	case float64:
		n = x
	case float32:
		n = float64(x)
	case int:
		n = float64(x)
	case int64:
		n = float64(x)
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return 0, false
		}
		n = f
	default:
		return 0, false
	}
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, false
	}
	return n, true
}

// checkPlayNumber checks a claimed owner's value for a play number: a number
// (or null to clear it), never below the block's min and never above its
// max_field's value (see playMax) or its max. A counter or resource moves in
// whole steps, so a fraction is refused. field is the category's fields by
// key, for the max_field's own play block.
func checkPlayNumber(entity *Entity, patch map[string]any, field map[string]*FieldDefinition, f FieldDefinition, v any) error {
	if v == nil {
		return nil
	}
	n, ok := playNumber(v)
	if !ok {
		return apperror.NewBadRequest(fmt.Sprintf("%s takes a number", fieldName(f)))
	}
	if math.Abs(n) > playNumberLimit {
		return apperror.NewBadRequest(fmt.Sprintf("%s is too large", fieldName(f)))
	}
	if n != math.Trunc(n) {
		return apperror.NewBadRequest(fmt.Sprintf("%s takes a whole number", fieldName(f)))
	}
	p := f.Play
	if p.Min != nil && n < *p.Min {
		return apperror.NewBadRequest(fmt.Sprintf("%s can't go below %s", fieldName(f), playNumberText(*p.Min)))
	}
	if limit, has := playMax(entity, patch, field, p); has && n > limit {
		return apperror.NewBadRequest(fmt.Sprintf("%s can't go above %s", fieldName(f), playNumberText(limit)))
	}
	return nil
}

// playMax is a play block's upper bound: its max_field's value, else its max.
// The same write's max counts only when the owner may set that max too and
// the value passes its own check; otherwise a write the door holds back in
// part could raise or clear the bound on the number it is bounding. A
// max_field holding no number bounds nothing rather than refusing every write.
func playMax(entity *Entity, patch map[string]any, field map[string]*FieldDefinition, p *FieldPlay) (float64, bool) {
	if p.MaxField != "" {
		if v, set := patch[p.MaxField]; set {
			if def := field[p.MaxField]; playOwnerNumber(def) && checkPlayNumber(entity, patch, nil, *def, v) == nil {
				return playNumber(v)
			}
		}
		if entity != nil {
			if n, ok := playNumber(entity.FieldsData[p.MaxField]); ok {
				return n, true
			}
		}
		return 0, false
	}
	if p.Max != nil {
		return *p.Max, true
	}
	return 0, false
}

// playNumberText writes a number as the bell and the refusals show it.
func playNumberText(n float64) string {
	return strconv.FormatFloat(n, 'f', -1, 64)
}

// fieldName is a field's label for a message, its key when it has none.
func fieldName(f FieldDefinition) string {
	if l := strings.TrimSpace(f.Label); l != "" {
		return l
	}
	return capitalFirst(f.Key)
}

// playBellNumber reports whether a play number rings the Directors' bell when
// its owner changes it: the system asks for it with the block's bell.
func playBellNumber(f *FieldDefinition) bool {
	return playOwnerNumber(f) && f.Play.Bell
}
