package systems

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
)

// LevelNumbersDef is how a hero's numbers grow with each level. The package
// names every field and property: Chronicle knows no game's numbers.
type LevelNumbersDef struct {
	// Max is the last level that raises anything; 0 leaves it open.
	Max int `json:"max,omitempty"`
	// Parts are numbers of the hero's picks added again at some levels.
	Parts []LevelNumberPart `json:"parts,omitempty"`
	// FeatureKinds are the kinds of creator_features items every hero of the
	// class has. An item of another kind counts only when the hero's own list
	// names it (an option they chose).
	FeatureKinds []string `json:"feature_kinds,omitempty"`
	// Traits are the lists a hero buys from (an ancestry's traits).
	Traits []LevelTraitList `json:"traits,omitempty"`
	// Follow are fields that move with another (current and winded Stamina).
	Follow []LevelFollow `json:"follow,omitempty"`
}

// LevelTraitList is the list property of the entry picked at Step.
type LevelTraitList struct {
	Step     string `json:"step"`
	Property string `json:"property"`
}

// LevelNumberPart adds to Field, at the levels in At or at every level from
// From, one number: a property of the entry picked at Step, the modifier of
// the score in the field ModifierOf, or By.
type LevelNumberPart struct {
	Field      string `json:"field"`
	Step       string `json:"step,omitempty"`
	Property   string `json:"property,omitempty"`
	ModifierOf string `json:"modifier_of,omitempty"`
	By         int    `json:"by,omitempty"`
	From       int    `json:"from,omitempty"`
	At         []int  `json:"at,omitempty"`
}

// LevelFollow keeps Field in step with Of: by the same amount, or at half of
// it rounded down. With Modifier it moves by what the modifier of Of moved,
// and with PerLevel that once for every level the hero has (Constitution
// raises the Hit Points of the levels already gained).
type LevelFollow struct {
	Field    string `json:"field"`
	Of       string `json:"of"`
	Half     bool   `json:"half,omitempty"`
	Modifier bool   `json:"modifier,omitempty"`
	PerLevel bool   `json:"per_level,omitempty"`
}

// Moves is what Field, now at cur, gains at a level when Of goes from was to
// total.
func (f LevelFollow) Moves(m *CreatorModifierDef, was, total, cur, level int) int {
	n := total - was
	switch {
	case f.Modifier:
		n = m.Of(total) - m.Of(was)
	case f.Half:
		return int(math.Floor(float64(total)/2)) - cur
	}
	if f.PerLevel {
		n *= max(level, 1)
	}
	return n
}

// Total is what the sum gives a hero whose sheet numbers and picks these
// read; false when it can't be known.
func (d CreatorSumDef) Total(m *CreatorModifierDef, number func(field string) (int, bool), picks func(step string) []map[string]any) (int, bool) {
	total, reads, found := 0, false, false
	for _, p := range d.Parts {
		switch {
		case p.ModifierOf != "":
			v, ok := number(p.ModifierOf)
			if !ok {
				return 0, false
			}
			total += m.Of(v)
		case p.Step == "":
			total += p.Value
		default:
			best := 0
			for _, props := range picks(p.Step) {
				if !p.Modifier {
					if n, ok := featureLevel(props[p.Property]); ok {
						best, found = max(best, n), true
					}
					continue
				}
				if f, _ := props[p.Property].(string); f != "" {
					v, ok := number(f)
					if !ok {
						return 0, false
					}
					best = max(best, m.Of(v))
				}
			}
			reads = reads || !p.Modifier
			total += best
		}
	}
	if reads && !found {
		return 0, false
	}
	if d.Half {
		total = int(math.Floor(float64(total) / 2))
	}
	return total, true
}

// levelRaise is one item of an entry's or feature's "increases" property: the
// fields it raises, by an amount or to a score, and when. With Choose the
// player picks that many of the fields. Max caps the score.
type levelRaise struct {
	Fields []string `json:"fields"`
	By     int      `json:"by"`
	To     int      `json:"to"`
	Max    int      `json:"max"`
	Choose int      `json:"choose"`
	From   int      `json:"from"`
	At     []int    `json:"at"`
}

func raisesOf(props map[string]any) []levelRaise {
	raw, err := json.Marshal(props["increases"])
	if err != nil {
		return nil
	}
	var out []levelRaise
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}

// happens says whether something due at the levels in at, from a level on, or
// else only at the item's own level, is due now.
func happens(level, own, from int, at []int) bool {
	switch {
	case len(at) > 0:
		return slices.Contains(at, level)
	case from > 0:
		return level >= from
	}
	return own > 0 && level == own
}

// LevelIncrease is one number a level raises. Quiet marks one that only
// follows another, so a reader need not be told of both.
type LevelIncrease struct {
	Field  string
	Amount int
	Quiet  bool
}

// LevelRaiseAsk is a choice of Count fields to raise by By, none past Max
// when it is set.
type LevelRaiseAsk struct {
	Count  int
	By     int
	Max    int
	Fields []CreatorField
}

// LevelHero is the hero a level's numbers are worked out for.
type LevelHero struct {
	// Number reads a sheet field that holds a number. A field it does not
	// hold is never raised: Chronicle invents no starting value.
	Number func(field string) (int, bool)
	// Picks are the properties of the entries picked at a step.
	Picks func(step string) []map[string]any
	// Holds says whether the hero has the named feature or trait.
	Holds func(name string) bool
	// Class and Subclass are every spelling the hero's class goes by.
	Class, Subclass []string
	// Told are the fields the class's own level table already raises at this
	// level, whose class number is then not added again.
	Told map[string]bool
}

// LevelNumbers works out what one level adds to a hero's numbers and what it
// lets the player raise. features are the creator_features items.
func (p *EntityPresetDef) LevelNumbers(level int, h LevelHero, decl *CreatorFeatures, features []ReferenceItem, classStep string) ([]LevelIncrease, []LevelRaiseAsk) {
	if p == nil || p.CreatorNumbers == nil || p.CreatorNumbers.Levels == nil || level < 1 {
		return nil, nil
	}
	d := p.CreatorNumbers.Levels
	if d.Max > 0 && level > d.Max {
		return nil, nil
	}
	labels := map[string]string{}
	for _, f := range p.Fields {
		if f.Type == "number" {
			labels[f.Key] = f.Label
		}
	}
	now := map[string]int{}
	var order []string
	add := func(field string, n int) {
		cur, ok := h.Number(field)
		if _, numeric := labels[field]; !ok || !numeric || n == 0 {
			return
		}
		if _, seen := now[field]; !seen {
			now[field] = cur
			order = append(order, field)
		}
		now[field] += n
	}
	score := func(field string) (int, bool) {
		if v, ok := now[field]; ok {
			return v, true
		}
		return h.Number(field)
	}

	for _, pt := range d.Parts {
		if !happens(level, 0, pt.From, pt.At) || (pt.Step == classStep && h.Told[pt.Field]) {
			continue
		}
		if pt.ModifierOf != "" {
			if v, ok := h.Number(pt.ModifierOf); ok {
				add(pt.Field, p.CreatorNumbers.Modifier.Of(v))
			}
			continue
		}
		if pt.Step == "" {
			add(pt.Field, pt.By)
			continue
		}
		// Several picks at one step don't add up: the best counts.
		best := 0
		for _, props := range h.Picks(pt.Step) {
			if n, ok := featureLevel(props[pt.Property]); ok {
				best = max(best, n)
			}
		}
		add(pt.Field, best)
	}

	var raises []levelRaise
	collect := func(own int, props map[string]any) {
		for _, r := range raisesOf(props) {
			if happens(level, own, r.From, r.At) {
				raises = append(raises, r)
			}
		}
	}
	for _, t := range d.Traits {
		for _, props := range h.Picks(t.Step) {
			list, _ := props[t.Property].([]any)
			for _, raw := range list {
				m, _ := raw.(map[string]any)
				if name, _ := m["name"].(string); name != "" && h.Holds(name) {
					collect(0, m)
				}
			}
		}
	}
	if decl.Valid() {
		for _, it := range features {
			own, ok := featureLevel(it.Properties["level"])
			if !ok || own > level || !decl.fits(it, h.Class, h.Subclass) {
				continue
			}
			if decl.gives(it, d.FeatureKinds) || h.Holds(it.Name) {
				collect(own, it.Properties)
			}
		}
	}

	var asks []LevelRaiseAsk
	for _, r := range raises {
		if r.Choose > 0 {
			continue
		}
		for _, f := range r.Fields {
			cur, ok := score(f)
			if !ok {
				continue
			}
			n := r.By
			if r.To > 0 {
				n = r.To - cur
			}
			if r.Max > 0 {
				n = min(n, r.Max-cur)
			}
			add(f, max(n, 0))
		}
	}
	// A choice is offered over the scores the rest of the level leaves.
	for _, r := range raises {
		if r.Choose < 1 {
			continue
		}
		ask := LevelRaiseAsk{Count: r.Choose, By: r.By, Max: r.Max}
		for _, f := range r.Fields {
			cur, ok := score(f)
			label, numeric := labels[f]
			if !ok || !numeric || (r.Max > 0 && cur+r.By > r.Max) {
				continue
			}
			if strings.TrimSpace(label) == "" {
				label = f
			}
			ask.Fields = append(ask.Fields, CreatorField{Key: f, Label: label})
		}
		if len(ask.Fields) >= ask.Count {
			asks = append(asks, ask)
		}
	}

	quiet := map[string]bool{}
	for _, fo := range d.Follow {
		total, moved := now[fo.Of]
		if !moved {
			continue
		}
		was, _ := h.Number(fo.Of)
		cur, ok := score(fo.Field)
		if !ok {
			continue
		}
		if _, raised := now[fo.Field]; !raised {
			quiet[fo.Field] = true
		}
		add(fo.Field, fo.Moves(p.CreatorNumbers.Modifier, was, total, cur, level))
	}
	var out []LevelIncrease
	for _, f := range order {
		cur, _ := h.Number(f)
		out = append(out, LevelIncrease{Field: f, Amount: now[f] - cur, Quiet: quiet[f]})
	}
	return out, asks
}
