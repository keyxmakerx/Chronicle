package entities

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// heroGrant is one item of an entry's grants list: what it gives outright
// (Gives), or a choice of Count from Options. Kind is skill, language, perk
// or ability.
type heroGrant struct {
	Label   string
	Kind    string
	Count   int
	Options []heroGrantOption
	Gives   []heroGrantOption
}

// heroGrantOption is one option: the name the player sees and the value the
// hero's list field stores.
type heroGrantOption struct {
	Name  string
	Value string
}

// maxGrantPicks bounds the answers one request may carry, so a hostile
// body cannot make the server walk a huge map.
const maxGrantPicks = 64

// readGrants reads an entry's grants list; anything not shaped as one is
// skipped, so a malformed item never fails a hero.
func readGrants(raw any) []heroGrant {
	list, ok := raw.([]any)
	if !ok {
		return nil
	}
	var out []heroGrant
	for _, it := range list {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		g := heroGrant{Label: grantString(m["label"]), Kind: grantString(m["kind"]), Options: grantOptions(m["options"]), Gives: grantOptions(m["gives"])}
		if g.Kind == "" {
			g.Kind = "skill"
		}
		if n, ok := m["count"].(float64); ok && n >= 1 {
			g.Count = int(n)
		}
		out = append(out, g)
	}
	return out
}

func grantString(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func grantOptions(raw any) []heroGrantOption {
	list, _ := raw.([]any)
	var out []heroGrantOption
	for _, it := range list {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		name, value := grantString(m["name"]), grantString(m["value"])
		if name == "" {
			continue
		}
		if value == "" {
			value = name
		}
		out = append(out, heroGrantOption{Name: name, Value: value})
	}
	return out
}

// addHeroGrants adds to a new hero's list fields what its picked entries
// give: every value given outright, and the player's answer to each choice
// they leave open, each kind to its own field (a skill to the hint's Field,
// a language, perk or ability to the field Fields names; a kind with no
// field is skipped, as the creator skips asking it). Ask ids are
// "grant:<field>:<n>", n counting the asked choices of the step's picked
// entries in order, as the creator numbers them. A choice left unanswered
// stays open for the sheet; one answered must be answered in full from its
// own list, and an id that names no choice is refused, so a pick is never
// dropped in silence.
func addHeroGrants(plan *HeroPlan, picks map[string]HeroPick, answers map[string][]string, fields map[string]any) error {
	if len(answers) > maxGrantPicks {
		return apperror.NewBadRequest("too many choices")
	}
	used := map[string]bool{}
	if plan != nil {
		resolved, err := resolveHeroPicks(plan, picks, false)
		if err != nil {
			return err
		}
		for i := range plan.Steps {
			st := &plan.Steps[i]
			r, ok := resolved[st.FieldKey]
			if st.Grants == nil || !ok {
				continue
			}
			entries := r.choices
			if len(entries) == 0 {
				entries = []*HeroChoice{r.choice}
			}
			add := map[string][]string{}
			var order []string
			put := func(field string, vals ...string) {
				if _, seen := add[field]; !seen {
					order = append(order, field)
				}
				add[field] = append(add[field], vals...)
			}
			n := 0
			for _, c := range entries {
				if c == nil {
					continue
				}
				// An entry waiting on a Director still numbers its choices, as
				// the creator does, but gives nothing yet and its answers wait.
				asked := c.State == HeroChoiceStateAskFirst
				for _, g := range readGrants(c.Properties[st.Grants.Property]) {
					field := grantField(st.Grants, g.Kind)
					if field == "" {
						continue
					}
					if !asked {
						for _, o := range g.Gives {
							put(field, o.Value)
						}
					}
					if len(g.Options) == 0 {
						continue
					}
					id := "grant:" + st.FieldKey + ":" + strconv.Itoa(n)
					n++
					names, answered := answers[id]
					if !answered || g.Count < 1 {
						continue
					}
					used[id] = true
					if asked {
						continue
					}
					vals, err := grantAnswer(g, names)
					if err != nil {
						return err
					}
					put(field, vals...)
				}
			}
			for _, field := range order {
				if err := addToList(fields, field, add[field], field == grantField(st.Grants, "ability")); err != nil {
					return err
				}
			}
		}
	}
	for id := range answers {
		if !used[id] {
			return apperror.NewBadRequest("that choice is not part of these picks")
		}
	}
	return nil
}

// grantField is the list field a grant of this kind lands in, or "" when
// the hint names none for it.
func grantField(g *HeroGrants, kind string) string {
	if kind == "" || kind == "skill" {
		return g.Field
	}
	return g.Fields[kind]
}

// grantAnswer checks one answer against its choice: exactly Count names,
// each once, each on its list. It returns the values to store.
func grantAnswer(g heroGrant, names []string) ([]string, error) {
	label := g.Label
	if label == "" {
		label = "a pick"
	}
	// Fewer is fine: the hero is made, and the sheet says what is left.
	if len(names) > g.Count {
		return nil, apperror.NewBadRequest(fmt.Sprintf("%s gives %d %s choices; choose no more than that", label, g.Count, g.Kind))
	}
	seen := map[string]bool{}
	var out []string
	for _, n := range names {
		key := strings.ToLower(strings.TrimSpace(n))
		if seen[key] {
			return nil, apperror.NewBadRequest("the same " + g.Kind + " is chosen twice")
		}
		seen[key] = true
		found := ""
		for _, o := range g.Options {
			if strings.ToLower(o.Name) == key {
				found = o.Value
				break
			}
		}
		if found == "" {
			return nil, apperror.NewBadRequest(fmt.Sprintf("%s does not offer that %s", label, g.Kind))
		}
		out = append(out, found)
	}
	return out, nil
}

// addToList adds values to a JSON-list text field, once each by name,
// keeping what it already holds first. asObjects stores each new value as
// {"name": value}, the shape an ability list holds; what the field held is
// kept as it was.
func addToList(fields map[string]any, key string, values []string, asObjects bool) error {
	var have []any
	if s, ok := fields[key].(string); ok && strings.TrimSpace(s) != "" {
		if err := json.Unmarshal([]byte(s), &have); err != nil {
			have = nil
		}
	}
	seen := map[string]bool{}
	out := []any{}
	keep := func(name string, v any) {
		k := strings.ToLower(strings.TrimSpace(name))
		if k == "" || seen[k] {
			return
		}
		seen[k] = true
		out = append(out, v)
	}
	for _, v := range have {
		switch t := v.(type) {
		case string:
			keep(t, t)
		case map[string]any:
			name, _ := t["name"].(string)
			keep(name, t)
		}
	}
	for _, v := range values {
		if asObjects {
			keep(v, map[string]any{"name": v})
		} else {
			keep(v, v)
		}
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return apperror.NewInternal(err)
	}
	fields[key] = string(raw)
	return nil
}
