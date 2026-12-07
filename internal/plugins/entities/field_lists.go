package entities

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// FieldListItem is one entry of a field that stores a JSON list of objects
// (a creature's traits or abilities), shaped for reading instead of as the
// stored text.
type FieldListItem struct {
	Name string `json:"name"`
	// Meta is the short parts on one line: type, keywords, distance, target.
	Meta string `json:"meta,omitempty"`
	// Parts are the longer parts, each on its own line under its label.
	Parts []FieldListPart `json:"parts,omitempty"`
	// Text is the item's own prose (a trait's description).
	Text string `json:"text,omitempty"`
}

// FieldListPart is one labelled line of a FieldListItem.
type FieldListPart struct {
	Label string `json:"label"`
	Text  string `json:"text"`
}

// metaKeys read as one short line under an item's name, in this order.
var metaKeys = []string{"type", "action_type", "order", "cost", "keywords", "distance", "target"}

// partKeys read as labelled lines in this order; any other key follows
// alphabetically.
var partKeys = []string{"trigger", "power_roll", "tier1", "tier2", "tier3", "effect", "special", "spend_effect"}

// itemTextKeys hold an item's own prose.
var itemTextKeys = []string{"description", "text"}

// quietKeys are switches for tools (the stat block editor's auto_damage), or
// parts read together with another (spend_vp beside spend_effect): never a
// line of their own.
var quietKeys = map[string]bool{"name": true, "auto_damage": true, "spend_vp": true, "id": true, "slug": true}

// isListField says a field stores a JSON list as text: the manifest flags it,
// or its key says so for a field stored before the flag existed.
func isListField(fd FieldDefinition) bool {
	return fd.JSONList || strings.HasSuffix(fd.Key, "_json")
}

// readFieldList is readListField for one field. A field the system flags as
// a list reads either way; any other text field is read only when it holds
// a list of named objects, so a category made before the system flagged its
// field still shows entries, while a hand-typed "[x]" is left as typed.
func readFieldList(fd FieldDefinition, val any) (words string, items []FieldListItem, ok bool) {
	words, items, ok = readListField(val)
	if !ok || isListField(fd) {
		return words, items, ok
	}
	if len(items) == 0 {
		return "", nil, false
	}
	return "", items, true
}

// listFieldLabel drops the " Data" a system adds to name a list field's
// storage ("Abilities Data"), which means nothing to a reader.
func listFieldLabel(fd FieldDefinition) string {
	l := strings.TrimSpace(fd.Label)
	if isListField(fd) {
		if t := strings.TrimSpace(strings.TrimSuffix(l, " Data")); t != "" {
			return t
		}
	}
	return l
}

// readListField turns a stored JSON list into what a reader sees. words is a
// comma line for a list of plain values ("bleeding, prone"); items is set for
// a list of named objects. ok is false when the value is not such a list, so
// the caller shows it as stored rather than guessing.
func readListField(val any) (words string, items []FieldListItem, ok bool) {
	list, isList := val.([]any)
	if !isList {
		s, isStr := val.(string)
		s = strings.TrimSpace(s)
		if !isStr || !strings.HasPrefix(s, "[") {
			return "", nil, false
		}
		if err := json.Unmarshal([]byte(s), &list); err != nil {
			return "", nil, false
		}
	}
	if len(list) == 0 {
		return "", nil, true
	}

	if w, isWords := listWords(list); isWords {
		return w, nil, true
	}
	out := make([]FieldListItem, 0, len(list))
	for _, it := range list {
		m, isObj := it.(map[string]any)
		if !isObj {
			return "", nil, false
		}
		item, named := listItem(m)
		if !named {
			return "", nil, false
		}
		out = append(out, item)
	}
	return "", out, true
}

// listWords reads a list of scalars as one comma line.
func listWords(list []any) (string, bool) {
	words := make([]string, 0, len(list))
	for _, it := range list {
		s, ok := listScalar(it)
		if !ok {
			return "", false
		}
		if s != "" {
			words = append(words, s)
		}
	}
	return strings.Join(words, ", "), true
}

func listItem(m map[string]any) (FieldListItem, bool) {
	name, _ := listScalar(m["name"])
	if name == "" {
		return FieldListItem{}, false
	}
	item := FieldListItem{Name: name}
	used := map[string]bool{}
	for k := range quietKeys {
		used[k] = true
	}

	var meta []string
	for _, k := range metaKeys {
		used[k] = true
		if s := listText(m[k]); s != "" {
			if k == "type" || k == "order" {
				s = upperFirst(s)
			}
			meta = append(meta, s)
		}
	}
	item.Meta = strings.Join(meta, " · ")

	for _, k := range itemTextKeys {
		used[k] = true
		if s := listText(m[k]); s != "" && item.Text == "" {
			item.Text = s
		}
	}

	add := func(k string) {
		used[k] = true
		s := listText(m[k])
		if s == "" {
			return
		}
		label := listKeyLabel(k)
		if k == "spend_effect" {
			if vp := listText(m["spend_vp"]); vp != "" {
				label = "Spend " + vp
			}
		}
		item.Parts = append(item.Parts, FieldListPart{Label: label, Text: s})
	}
	for _, k := range partKeys {
		add(k)
	}
	rest := make([]string, 0, len(m))
	for k := range m {
		if !used[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	for _, k := range rest {
		add(k)
	}
	return item, true
}

// listText renders a part's value: a scalar as itself, a list of words as a
// comma line. Anything nested deeper is left out rather than printed as code.
func listText(v any) string {
	if s, ok := listScalar(v); ok {
		return s
	}
	if l, ok := v.([]any); ok {
		if w, ok := listWords(l); ok {
			return w
		}
	}
	return ""
}

func listScalar(v any) (string, bool) {
	switch t := v.(type) {
	case nil:
		return "", true
	case string:
		return strings.TrimSpace(t), true
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64), true
	case bool:
		if t {
			return "Yes", true
		}
		return "No", true
	}
	return "", false
}

// listKeyLabel names a stored key for a reader: "power_roll" reads
// "Power roll", "tier1" reads "Tier 1".
func listKeyLabel(k string) string {
	var b strings.Builder
	prevDigit := false
	for _, r := range strings.ReplaceAll(k, "_", " ") {
		isDigit := unicode.IsDigit(r)
		if isDigit && !prevDigit && b.Len() > 0 && !strings.HasSuffix(b.String(), " ") {
			b.WriteByte(' ')
		}
		prevDigit = isDigit
		b.WriteRune(r)
	}
	return upperFirst(strings.TrimSpace(b.String()))
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}

// fieldLine is a field as one line of text, for places with room only for
// a label and a value (a hover card, a sheet summary): a list field reads as
// its entries' names, never as the stored JSON.
func fieldLine(fd FieldDefinition, val any) (label, text string) {
	if tokenFieldKeys[fd.Key] {
		return fd.Label, "" // a media id; the picture shows the token
	}
	if words, items, ok := readFieldList(fd, val); ok {
		if len(items) > 0 {
			names := make([]string, len(items))
			for i, it := range items {
				names[i] = it.Name
			}
			words = strings.Join(names, ", ")
		}
		return listFieldLabel(fd), words
	}
	if val == nil {
		return fd.Label, ""
	}
	return fd.Label, fmt.Sprintf("%v", val)
}
