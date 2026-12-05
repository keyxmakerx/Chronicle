package systems

import (
	"crypto/rand"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// A homemade class can carry a level table: the detail EntryLevelsKey, a list
// of rows, one per level, each saying what that level gives the hero and what
// it asks the hero to choose. The kinds are a closed set so the hero creator
// and the Foundry sync can act on every one; anything else is refused rather
// than saved as something nothing reads.
//
// Every give and ask has an id the server fills and keeps stable, so a hero's
// recorded choice can name the ask it answered after the table is edited.

// EntryLevelsKey is the detail that holds the level table.
const EntryLevelsKey = "levels"

const (
	maxLevelRows      = 20
	maxLevelGives     = 8
	maxLevelAsks      = 4
	maxLevelOptions   = 40
	maxLevelCount     = 10
	maxLevelIncrease  = 5
	maxLevelsBytes    = 32768
	levelIDLength     = 8
	levelIDAlphabet   = "abcdefghijklmnopqrstuvwxyz0123456789"
	levelsStatPattern = `^[a-z][a-z0-9_]{0,39}$`
)

var (
	levelIDPattern   = regexp.MustCompile(`^[a-z0-9]{6,12}$`)
	levelStatPattern = regexp.MustCompile(levelsStatPattern)
)

// validateLevels checks the table. Ids are optional here: fillLevelIDs adds
// the missing ones after validation, but any id given must be well formed and
// unique across the table.
func validateLevels(v any) error {
	rows, ok := v.([]any)
	if !ok || len(rows) == 0 || len(rows) > maxLevelRows {
		return apperror.NewValidation(fmt.Sprintf("The detail %q needs 1 to %d level rows.", EntryLevelsKey, maxLevelRows))
	}
	ids := map[string]bool{}
	levels := map[int]bool{}
	for _, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			return apperror.NewValidation("Each level row must be an object with a level, gives and asks.")
		}
		for k := range row {
			// An extras key is reserved for later and refused for now.
			// TODO(#3022): accept per-level extras once the creator reads them.
			if k != "level" && k != "gives" && k != "asks" {
				return apperror.NewValidation("A level row can only have level, gives and asks.")
			}
		}
		lv, ok := wholeNumber(row["level"])
		if !ok || lv < 1 || lv > maxLevelRows {
			return apperror.NewValidation(fmt.Sprintf("Each level must be a whole number from 1 to %d.", maxLevelRows))
		}
		if levels[lv] {
			return apperror.NewValidation(fmt.Sprintf("Level %d is in the table twice.", lv))
		}
		levels[lv] = true
		gives, asks, err := levelLists(row, lv)
		if err != nil {
			return err
		}
		if len(gives)+len(asks) == 0 {
			return apperror.NewValidation(fmt.Sprintf("Level %d gives and asks nothing.", lv))
		}
		for _, g := range gives {
			if err := validateLevelGive(lv, g, ids); err != nil {
				return err
			}
		}
		for _, a := range asks {
			if err := validateLevelAsk(lv, a, ids); err != nil {
				return err
			}
		}
	}
	return nil
}

func levelLists(row map[string]any, lv int) (gives, asks []any, err error) {
	for _, s := range []struct {
		key   string
		max   int
		store *[]any
	}{{"gives", maxLevelGives, &gives}, {"asks", maxLevelAsks, &asks}} {
		v, has := row[s.key]
		if !has {
			continue
		}
		l, ok := v.([]any)
		if !ok || len(l) > s.max {
			return nil, nil, apperror.NewValidation(fmt.Sprintf("Level %d: %s must be a list of at most %d.", lv, s.key, s.max))
		}
		*s.store = l
	}
	return gives, asks, nil
}

// levelItem reads an item as an object whose keys are all in allowed.
func levelItem(lv int, raw any, what string, allowed ...string) (map[string]any, error) {
	it, ok := raw.(map[string]any)
	if !ok {
		return nil, apperror.NewValidation(fmt.Sprintf("Level %d: each %s must be an object.", lv, what))
	}
	for k := range it {
		if k == "id" || k == "kind" {
			continue
		}
		found := false
		for _, a := range allowed {
			found = found || a == k
		}
		if !found {
			return nil, apperror.NewValidation(fmt.Sprintf("Level %d: a %s %s can only have %s.", lv, it["kind"], what, strings.Join(append([]string{"id", "kind"}, allowed...), ", ")))
		}
	}
	return it, nil
}

func checkLevelID(lv int, it map[string]any, ids map[string]bool) error {
	v, has := it["id"]
	if !has {
		return nil
	}
	id, ok := v.(string)
	if !ok || !levelIDPattern.MatchString(id) {
		return apperror.NewValidation(fmt.Sprintf("Level %d: an id is 6 to 12 lowercase letters or digits.", lv))
	}
	if ids[id] {
		return apperror.NewValidation(fmt.Sprintf("Level %d: the id %q is used twice in the table.", lv, id))
	}
	ids[id] = true
	return nil
}

func levelName(lv int, v any, what string) error {
	n, _ := v.(string)
	if strings.TrimSpace(n) == "" || utf8.RuneCountInString(n) > maxEntryItemName {
		return apperror.NewValidation(fmt.Sprintf("Level %d: each %s needs a name of at most %d characters.", lv, what, maxEntryItemName))
	}
	return nil
}

func levelText(lv int, it map[string]any, key string) error {
	v, has := it[key]
	if !has {
		return nil
	}
	s, ok := v.(string)
	if !ok || utf8.RuneCountInString(s) > maxEntryItemText {
		return apperror.NewValidation(fmt.Sprintf("Level %d: the %s can be at most %d characters of text.", lv, key, maxEntryItemText))
	}
	return nil
}

func levelAbility(lv int, v any) error {
	a, ok := v.(map[string]any)
	if !ok {
		return apperror.NewValidation(fmt.Sprintf("Level %d: an ability needs an ability object.", lv))
	}
	return validateAbility(EntryLevelsKey, a)
}

func validateLevelGive(lv int, raw any, ids map[string]bool) error {
	kind, _ := func() (string, bool) {
		m, ok := raw.(map[string]any)
		if !ok {
			return "", false
		}
		s, ok := m["kind"].(string)
		return s, ok
	}()
	var it map[string]any
	var err error
	switch kind {
	case "feature":
		if it, err = levelItem(lv, raw, "give", "name", "description"); err != nil {
			return err
		}
		if err := levelName(lv, it["name"], "feature"); err != nil {
			return err
		}
		if err := levelText(lv, it, "description"); err != nil {
			return err
		}
	case "ability":
		if it, err = levelItem(lv, raw, "give", "ability"); err != nil {
			return err
		}
		if err := levelAbility(lv, it["ability"]); err != nil {
			return err
		}
	case "increase":
		if it, err = levelItem(lv, raw, "give", "stat", "amount"); err != nil {
			return err
		}
		if s, _ := it["stat"].(string); !levelStatPattern.MatchString(s) {
			return apperror.NewValidation(fmt.Sprintf("Level %d: an increase needs a stat word of lowercase letters, digits and underscores.", lv))
		}
		if n, ok := wholeNumber(it["amount"]); !ok || n < 1 || n > maxLevelIncrease {
			return apperror.NewValidation(fmt.Sprintf("Level %d: an increase needs an amount from 1 to %d.", lv, maxLevelIncrease))
		}
	default:
		return apperror.NewValidation(fmt.Sprintf("Level %d: a give is a feature, an ability or an increase.", lv))
	}
	return checkLevelID(lv, it, ids)
}

func validateLevelAsk(lv int, raw any, ids map[string]bool) error {
	m, ok := raw.(map[string]any)
	if !ok {
		return apperror.NewValidation(fmt.Sprintf("Level %d: each ask must be an object.", lv))
	}
	kind, _ := m["kind"].(string)
	var it map[string]any
	var err error
	var size int
	switch kind {
	case "skill", "language", "perk":
		if it, err = levelItem(lv, raw, "ask", "count", "from"); err != nil {
			return err
		}
		from, ok := it["from"].([]any)
		if !ok || len(from) == 0 || len(from) > maxLevelOptions {
			return apperror.NewValidation(fmt.Sprintf("Level %d: a %s ask needs a from list of 1 to %d words.", lv, kind, maxLevelOptions))
		}
		for _, w := range from {
			s, isText := w.(string)
			if !isText || strings.TrimSpace(s) == "" || utf8.RuneCountInString(s) > maxEntryPropString {
				return apperror.NewValidation(fmt.Sprintf("Level %d: each from word must be text of at most %d characters.", lv, maxEntryPropString))
			}
		}
		size = len(from)
	case "feature", "ability":
		if it, err = levelItem(lv, raw, "ask", "count", "options"); err != nil {
			return err
		}
		opts, ok := it["options"].([]any)
		if !ok || len(opts) == 0 || len(opts) > maxLevelOptions {
			return apperror.NewValidation(fmt.Sprintf("Level %d: a %s ask needs 1 to %d options.", lv, kind, maxLevelOptions))
		}
		for _, o := range opts {
			if err := validateLevelOption(lv, kind, o); err != nil {
				return err
			}
		}
		size = len(opts)
	default:
		return apperror.NewValidation(fmt.Sprintf("Level %d: an ask is a skill, language, feature, ability or perk.", lv))
	}
	if n, ok := wholeNumber(it["count"]); !ok || n < 1 || n > maxLevelCount || n > size {
		return apperror.NewValidation(fmt.Sprintf("Level %d: an ask's count is a whole number from 1 to %d, and no more than its choices.", lv, maxLevelCount))
	}
	return checkLevelID(lv, it, ids)
}

func validateLevelOption(lv int, kind string, raw any) error {
	allowed := []string{"name", "description"}
	if kind == "ability" {
		allowed = []string{"name", "ability"}
	}
	o, ok := raw.(map[string]any)
	if !ok {
		return apperror.NewValidation(fmt.Sprintf("Level %d: each option must be an object with a name.", lv))
	}
	for k := range o {
		found := false
		for _, a := range allowed {
			found = found || a == k
		}
		if !found {
			return apperror.NewValidation(fmt.Sprintf("Level %d: a %s option can only have %s.", lv, kind, strings.Join(allowed, " and ")))
		}
	}
	if err := levelName(lv, o["name"], "option"); err != nil {
		return err
	}
	if kind == "ability" {
		return levelAbility(lv, o["ability"])
	}
	return levelText(lv, o, "description")
}

// cleanLevelTexts runs every text in the table through the description HTML
// policy, in place, and says whether anything changed.
func cleanLevelTexts(p map[string]any) bool {
	v, ok := p[EntryLevelsKey]
	if !ok {
		return false
	}
	cleaned, changed := cleanLevelValue(v)
	p[EntryLevelsKey] = cleaned
	return changed
}

func cleanLevelValue(v any) (any, bool) {
	changed := false
	switch t := v.(type) {
	case string:
		return cleanItemText(t)
	case []any:
		for i, x := range t {
			c, did := cleanLevelValue(x)
			t[i], changed = c, changed || did
		}
	case map[string]any:
		for k, x := range t {
			c, did := cleanLevelValue(x)
			t[k], changed = c, changed || did
		}
	}
	return v, changed
}

// levelEntries visits every give and ask of a table, with its level and the
// section it sits in.
func levelEntries(p map[string]any, visit func(level int, section string, it map[string]any)) {
	rows, _ := p[EntryLevelsKey].([]any)
	for _, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		lv, _ := wholeNumber(row["level"])
		for _, sec := range []string{"gives", "asks"} {
			list, _ := row[sec].([]any)
			for _, x := range list {
				if it, ok := x.(map[string]any); ok {
					visit(lv, sec, it)
				}
			}
		}
	}
}

// levelItemName is what identifies an item inside its level and kind: the
// feature's name, the ability's name, the stat; an ask has none.
func levelItemName(it map[string]any) string {
	if n, ok := it["name"].(string); ok {
		return strings.ToLower(strings.TrimSpace(n))
	}
	if a, ok := it["ability"].(map[string]any); ok {
		n, _ := a["name"].(string)
		return strings.ToLower(strings.TrimSpace(n))
	}
	s, _ := it["stat"].(string)
	return s
}

func levelMatchKey(level int, section string, it map[string]any) string {
	kind, _ := it["kind"].(string)
	return fmt.Sprintf("%d|%s|%s|%s", level, section, kind, levelItemName(it))
}

// fillLevelIDs gives every give and ask without an id one. An item that
// matches a stored one by level, kind and name takes the stored id, in
// order, so a rewrite that leaves ids out does not orphan the choices heroes
// recorded against them. An id the writer gave is kept.
func fillLevelIDs(p, stored map[string]any) {
	used := map[string]bool{}
	levelEntries(p, func(_ int, _ string, it map[string]any) {
		if id, ok := it["id"].(string); ok {
			used[id] = true
		}
	})
	prev := map[string][]string{}
	levelEntries(stored, func(lv int, sec string, it map[string]any) {
		if id, ok := it["id"].(string); ok && levelIDPattern.MatchString(id) {
			k := levelMatchKey(lv, sec, it)
			prev[k] = append(prev[k], id)
		}
	})
	levelEntries(p, func(lv int, sec string, it map[string]any) {
		if _, has := it["id"]; has {
			return
		}
		k := levelMatchKey(lv, sec, it)
		for len(prev[k]) > 0 {
			id := prev[k][0]
			prev[k] = prev[k][1:]
			if !used[id] {
				it["id"], used[id] = id, true
				return
			}
		}
		for {
			id := newLevelID()
			if !used[id] {
				it["id"], used[id] = id, true
				return
			}
		}
	})
}

func newLevelID() string {
	b := make([]byte, levelIDLength)
	if _, err := rand.Read(b); err != nil {
		panic("systems: no randomness for a level id: " + err.Error())
	}
	for i := range b {
		b[i] = levelIDAlphabet[int(b[i])%len(levelIDAlphabet)]
	}
	return string(b)
}

// LevelsGuide is the plain-words note on the level table, for the people and
// tools that write entries.
func LevelsGuide() string {
	return "A class may carry `" + EntryLevelsKey + "`, a list of rows, one per level 1 to 20 (each level once), each `{level, gives, asks}`. " +
		"`gives` (up to 8 per level) is what the level hands the hero: `{kind: feature, name, description}`, `{kind: ability, ability: {...}}` (an ability object as above; these do not count toward the entry's ability limit) " +
		"or `{kind: increase, stat: <the key of one of the character sheet's number fields, such as might; a stat the sheet lacks is refused>, amount: 1 to 5}`. " +
		"`asks` (up to 4 per level) is what the hero chooses: `{kind: skill | language | perk, count, from: [words]}` or `{kind: feature, count, options: [{name, description}]}` or `{kind: ability, count, options: [{name, ability: {...}}]}`; " +
		"`count` is 1 to 10 and no more than the words or options offered (40 at most). " +
		"Leave out `id`: the server gives every give and ask a stable one and keeps it when you rewrite the table with the same level, kind and name. An ask has no name, so two asks of one kind at one level keep their ids by order: keep each ask's `id` when you reorder or remove asks. " +
		"Any other key or kind is refused. The table has its own size limit (32 KB) apart from the rest of the entry."
}

// levelStats lists the number fields a level table on fieldKey's entries may
// raise: the ones the step's levels hint names, in that order, else every
// number field but the level itself. A name that is not one of the preset's
// number fields is dropped, so an increase always lands on a real number.
func levelStats(p *EntityPresetDef, fieldKey string) []CreatorField {
	out := []CreatorField{}
	if p == nil {
		return out
	}
	numeric := map[string]FieldDef{}
	var named []string
	for _, f := range p.Fields {
		if f.Type == "number" && f.Key != "level" {
			numeric[f.Key] = f
			named = append(named, f.Key)
		}
	}
	for _, f := range p.Fields {
		if f.Key == fieldKey && f.Creator != nil && f.Creator.Levels != nil && len(f.Creator.Levels.Stats) > 0 {
			named = f.Creator.Levels.Stats
		}
	}
	seen := map[string]bool{}
	for _, k := range named {
		f, ok := numeric[k]
		if !ok || seen[k] {
			continue
		}
		seen[k] = true
		label := strings.TrimSpace(f.Label)
		if label == "" {
			label = k
		}
		out = append(out, CreatorField{Key: k, Label: label})
	}
	return out
}

// checkLevelStats refuses a level table whose increase names a stat the
// sheet does not hold as a number: levelling would skip it without a word.
// A table unchanged from stored rides along, as in validateEntryProperties,
// and with no character preset, or one with no numbers, there is nothing to
// check against.
func checkLevelStats(preset *EntityPresetDef, fieldKey string, p, stored map[string]any) error {
	v, ok := p[EntryLevelsKey]
	if !ok || preset == nil || carried(v, stored, EntryLevelsKey) {
		return nil
	}
	stats := levelStats(preset, fieldKey)
	// A sheet with no numbers to offer leaves the stat typed, as the editor
	// does: there is nothing to check it against.
	if len(stats) == 0 {
		return nil
	}
	known := map[string]bool{}
	labels := make([]string, 0, len(stats))
	for _, f := range stats {
		known[f.Key] = true
		labels = append(labels, f.Label)
	}
	var err error
	levelEntries(p, func(level int, section string, it map[string]any) {
		if err != nil || section != "gives" || it["kind"] != "increase" {
			return
		}
		if s, _ := it["stat"].(string); !known[s] {
			err = apperror.NewValidation(fmt.Sprintf("Level %d: the sheet has no number called %q. Pick one of: %s.", level, s, strings.Join(labels, ", ")))
		}
	})
	return err
}
