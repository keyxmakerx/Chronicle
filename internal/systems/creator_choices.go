package systems

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// levelChoice is one item of a feature's "asks" property: a choice the
// feature's level gives. From names the entries on offer by slug, Groups keeps
// only the entries of those groups, and neither offers the whole list. An
// ability choice with no From offers what the feature's abilities property
// names. Items that share a Pool at one level are one choice between them.
type levelChoice struct {
	Kind   string   `json:"kind"`
	Count  int      `json:"count"`
	From   []string `json:"from"`
	Groups []string `json:"groups"`
	Pool   string   `json:"pool"`
}

// LevelChoice is a choice one level gives, with every entry a hero may take.
type LevelChoice struct {
	ID      string
	Kind    string
	Count   int
	Options []LevelChoiceOption
}

// LevelChoiceOption is one entry on offer. Group is its own group, if it has one.
type LevelChoiceOption struct {
	Name  string
	Group string
	Item  ReferenceItem
}

// levelChoiceKinds are the kinds a feature's asks may name.
var levelChoiceKinds = map[string]bool{"skill": true, "language": true, "perk": true, "ability": true, "feature": true}

// LevelChoices lists what a hero of the class picks at exactly this level.
// list reads the system's entries of a kind, and held says whether the hero
// already has one, which is then not offered. A choice nothing is left for is
// dropped and one with too few left asks for fewer, so a player is never
// stuck on it.
func (c *CreatorFeatures) LevelChoices(level int, features []ReferenceItem, classWords, subclassWords []string, list func(kind string) []ReferenceItem, held func(kind, name string) bool) []LevelChoice {
	if !c.Valid() || level < 1 {
		return nil
	}
	var out []LevelChoice
	pools := map[string]int{}
	for _, it := range c.at(level, features, classWords, subclassWords) {
		for i, a := range choicesOf(it.Properties) {
			if !levelChoiceKinds[a.Kind] {
				continue
			}
			from := a.From
			if a.Kind == "ability" && len(from) == 0 {
				from = c.abilitySlugs(it)
			}
			// An ability or feature choice always names what it offers: one
			// that does not is a mistake, never the whole book.
			if (a.Kind == "ability" || a.Kind == "feature") && len(from) == 0 {
				continue
			}
			var opts []LevelChoiceOption
			for _, e := range list(a.Kind) {
				group, _ := e.Properties["group"].(string)
				if e.Name == "" || (len(from) > 0 && !slices.Contains(from, itemSlug(e))) || (len(a.Groups) > 0 && !hasFeatureWord(a.Groups, group)) {
					continue
				}
				if name := bareName(e); !held(a.Kind, name) {
					opts = append(opts, LevelChoiceOption{Name: name, Group: group, Item: e})
				}
			}
			if a.Pool != "" {
				key := a.Kind + "\n" + a.Pool
				if at, ok := pools[key]; ok {
					out[at].Options = append(out[at].Options, opts...)
					continue
				}
				pools[key] = len(out)
			}
			id := itemSlug(it)
			switch {
			case a.Pool != "":
				id = fmt.Sprintf("%s-%d", a.Pool, level)
			case i > 0:
				id = fmt.Sprintf("%s-%d", id, i+1)
			}
			out = append(out, LevelChoice{ID: id, Kind: a.Kind, Count: max(a.Count, 1), Options: opts})
		}
	}
	kept := out[:0]
	for _, ch := range out {
		ch.Count = min(ch.Count, len(ch.Options))
		if ch.Count == 0 {
			continue
		}
		sort.SliceStable(ch.Options, func(i, j int) bool { return ch.Options[i].Group < ch.Options[j].Group })
		kept = append(kept, ch)
	}
	return kept
}

// LevelAbilities lists the abilities the class's features give outright at
// exactly this level.
func (c *CreatorFeatures) LevelAbilities(level int, features []ReferenceItem, classWords, subclassWords []string, abilities []ReferenceItem) []LevelChoiceOption {
	if !c.Valid() {
		return nil
	}
	var out []LevelChoiceOption
	for _, it := range c.at(level, features, classWords, subclassWords) {
		if c.gives(it, c.Kinds) {
			out = append(out, c.GrantedAbilities(it, abilities)...)
		}
	}
	return out
}

// GrantedAbilities are the abilities one feature gives whoever has it.
func (c *CreatorFeatures) GrantedAbilities(it ReferenceItem, abilities []ReferenceItem) []LevelChoiceOption {
	var out []LevelChoiceOption
	for _, slug := range c.abilitySlugs(it) {
		for _, a := range abilities {
			if a.Name != "" && itemSlug(a) == slug {
				out = append(out, LevelChoiceOption{Name: bareName(a), Item: a})
				break
			}
		}
	}
	return out
}

// at keeps the class's items of exactly this level.
func (c *CreatorFeatures) at(level int, features []ReferenceItem, classWords, subclassWords []string) []ReferenceItem {
	var out []ReferenceItem
	for _, it := range features {
		if lv, ok := featureLevel(it.Properties["level"]); ok && lv == level && c.fits(it, classWords, subclassWords) {
			out = append(out, it)
		}
	}
	return out
}

func (c *CreatorFeatures) abilitySlugs(it ReferenceItem) []string {
	if c.AbilitiesProperty == "" {
		return nil
	}
	raw, _ := it.Properties[c.AbilitiesProperty].([]any)
	var out []string
	for _, v := range raw {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func choicesOf(props map[string]any) []levelChoice {
	raw, err := json.Marshal(props["asks"])
	if err != nil {
		return nil
	}
	var out []levelChoice
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}

func itemSlug(it ReferenceItem) string {
	if it.Slug != "" {
		return it.Slug
	}
	return it.ID
}

// bareName is an entry's name without the cost a package adds to tell
// abilities apart ("Arrest (5 Wrath)"), which a hero's sheet does not keep.
func bareName(it ReferenceItem) string {
	cost, _ := it.Properties["cost"].(string)
	name := strings.TrimSpace(it.Name)
	if tail := " (" + strings.ToLower(strings.TrimSpace(cost)) + ")"; cost != "" && strings.HasSuffix(strings.ToLower(name), tail) {
		return strings.TrimSpace(name[:len(name)-len(tail)])
	}
	return name
}
