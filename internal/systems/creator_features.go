package systems

import (
	"strings"
)

// CreatorFeatures is a package's declaration of a data file listing the
// features a class (and subclass) grants by level, so a hero's feature list
// can be filled from package data and not only from Foundry. The field names
// are the package's own: Chronicle names no game's classes or fields.
type CreatorFeatures struct {
	// File is the data file, e.g. "class-features.json".
	File string `json:"file"`
	// Field is the sheet field holding the feature list.
	Field string `json:"field"`
	// ClassField and SubclassField are the sheet fields holding the hero's
	// class and subclass, and the same-named keys inside each item's
	// properties; an item with an empty subclass is class-wide.
	ClassField    string `json:"class_field"`
	SubclassField string `json:"subclass_field"`
	// Kinds are the properties.kind values that are written to the sheet; the
	// rest (choices the player must make) are left to the level-up asks.
	Kinds []string `json:"kinds"`
	// AbilitiesProperty is the item property listing, by slug, the abilities a
	// feature gives or offers. Empty means features give none.
	AbilitiesProperty string `json:"abilities_property,omitempty"`
}

// Category is the data provider's name for the file.
func (c *CreatorFeatures) Category() string {
	return strings.TrimSuffix(c.File, ".json")
}

// Valid reports whether the declaration names everything it needs; a partial
// one is ignored rather than guessed at.
func (c *CreatorFeatures) Valid() bool {
	return c != nil && c.File != "" && c.Field != "" && c.ClassField != "" && c.SubclassField != "" && len(c.Kinds) > 0
}

// CreatorFeature is one feature to write onto a hero's sheet.
type CreatorFeature struct {
	Name        string
	Description string
	Level       int
}

// featureWord folds case, spacing and joining marks so "Fire Domain" and
// "fire-domain" are one word.
func featureWord(v any) string {
	s, _ := v.(string)
	return strings.NewReplacer(" ", "", "-", "", "_", "").Replace(strings.ToLower(strings.TrimSpace(s)))
}

func featureLevel(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), n == float64(int(n))
	case int:
		return n, true
	case int64:
		return int(n), true
	}
	return 0, false
}

// MatchCreatorFeatures picks the features a hero of the given class words and
// subclass words has by level. classWords are every spelling the class goes
// by (the sheet's value, the entry's name and slug); subclassWords likewise.
// An item with no subclass is class-wide. Items with no readable level are
// skipped, never assumed to be level 1. When atLevel is true only that exact
// level matches (a level-up); otherwise every level up to level (a new hero).
func MatchCreatorFeatures(items []ReferenceItem, decl *CreatorFeatures, classWords, subclassWords []string, level int, atLevel bool) []CreatorFeature {
	if !decl.Valid() || level < 1 {
		return nil
	}
	var out []CreatorFeature
	for _, it := range items {
		if it.Name == "" || !decl.gives(it, decl.Kinds) || !decl.fits(it, classWords, subclassWords) {
			continue
		}
		lv, ok := featureLevel(it.Properties["level"])
		if !ok || lv < 1 || lv > level || (atLevel && lv != level) {
			continue
		}
		out = append(out, CreatorFeature{Name: it.Name, Description: it.Description, Level: lv})
	}
	return out
}

// fits says whether an item belongs to the class, and to the subclass when it
// names one.
func (c *CreatorFeatures) fits(it ReferenceItem, classWords, subclassWords []string) bool {
	if !hasFeatureWord(classWords, it.Properties[c.ClassField]) {
		return false
	}
	sub, _ := it.Properties[c.SubclassField].(string)
	return strings.TrimSpace(sub) == "" || hasFeatureWord(subclassWords, sub)
}

func (c *CreatorFeatures) gives(it ReferenceItem, kinds []string) bool {
	kind, _ := it.Properties["kind"].(string)
	for _, k := range kinds {
		if strings.EqualFold(k, kind) {
			return true
		}
	}
	return false
}

func hasFeatureWord(words []string, v any) bool {
	k := featureWord(v)
	for _, w := range words {
		if k != "" && featureWord(w) == k {
			return true
		}
	}
	return false
}
