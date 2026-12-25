package systems

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
)

// AddedValueDef is a value an item starts with when the Foundry module adds
// it to a hero from a list field.
type AddedValueDef struct {
	// Value is a text, a number or true/false.
	Value any `json:"value"`
	// When names an item path that must hold something other than 0, "" or
	// false, so a cantrip isn't marked prepared as a level 1 spell is.
	When string `json:"when,omitempty"`
}

// plainValue reports whether v is a text, number or boolean as JSON decodes
// them: the only values the module writes or compares.
func plainValue(v any) bool {
	switch v.(type) {
	case string, bool, float64, int, json.Number:
		return true
	}
	return false
}

// sanitizeAddedItems drops the foundry_item_added and foundry_item_prefer
// entries that can't be used, recording a warning for each: both name item
// paths in the module's hands, so they follow usableEntryPath as the entry
// mappings do.
func (m *SystemManifest) sanitizeAddedItems() {
	warn := func(where, reason string) {
		m.EntryFieldWarnings = append(m.EntryFieldWarnings, where+" "+reason)
		slog.Warn("system manifest: added item declaration dropped",
			slog.String("system", m.ID), slog.String("where", where), slog.String("reason", reason))
	}
	const badPath = "path must be a dotted path under system (system.a.b), each part starting with a letter"

	for _, path := range sortedKeys(m.FoundryItemPrefer) {
		reason := ""
		if !usableEntryPath(path) {
			reason = badPath
		} else if !plainValue(m.FoundryItemPrefer[path]) {
			reason = "the value must be text, a number or true/false"
		}
		if reason != "" {
			warn("foundry_item_prefer", fmt.Sprintf("%q ignored: %s", path, reason))
			delete(m.FoundryItemPrefer, path)
		}
	}
	if len(m.FoundryItemPrefer) == 0 {
		m.FoundryItemPrefer = nil
	}

	for i := range m.EntityPresets {
		preset := &m.EntityPresets[i]
		for j := range preset.Fields {
			f := &preset.Fields[j]
			if len(f.FoundryItemAdded) == 0 {
				f.FoundryItemAdded = nil
				continue
			}
			where := fmt.Sprintf("Preset %q field %q: foundry_item_added", preset.Slug, f.Key)
			if reason := addedRefused(f); reason != "" {
				warn(where, reason)
				f.FoundryItemAdded = nil
				continue
			}
			for _, path := range sortedKeys(f.FoundryItemAdded) {
				d := f.FoundryItemAdded[path]
				reason := ""
				switch {
				case !usableEntryPath(path):
					reason = badPath
				case !plainValue(d.Value):
					reason = "value must be text, a number or true/false"
				case d.When != "" && !usableEntryPath(d.When):
					reason = "when: " + badPath
				}
				if reason != "" {
					warn(where, fmt.Sprintf("%q ignored: %s", path, reason))
					delete(f.FoundryItemAdded, path)
				}
			}
			if len(f.FoundryItemAdded) == 0 {
				f.FoundryItemAdded = nil
			}
		}
	}
}

// addedRefused returns why a field can't declare values for added items, or
// "" when it can: only a list the module writes adds any.
func addedRefused(f *FieldDef) string {
	switch {
	case f.GMOnly:
		return "ignored: the field is GM-only"
	case f.FoundryCollection != "items" || f.FoundryItemSingle || f.FoundryWritable == nil || !*f.FoundryWritable:
		return "ignored: the field is not a list of items Chronicle writes to Foundry"
	case len(f.FoundryItemAdded) > maxEntryFields:
		return fmt.Sprintf("ignored: more than %d values", maxEntryFields)
	}
	return ""
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
