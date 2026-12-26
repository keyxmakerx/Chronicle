package entities

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// HeroNumbers is how a new hero's starting numbers come from the creator's
// picks, as the game system declares it (systems.CreatorNumbers). Core keeps
// no game system's field or property names: they arrive here.
type HeroNumbers struct {
	Characteristics *HeroCharacteristics `json:"characteristics,omitempty"`
	Sums            []HeroSum            `json:"sums,omitempty"`
	Modifier        *HeroModifier        `json:"modifier,omitempty"`
	Figures         []HeroFigure         `json:"figures,omitempty"`
}

// HeroModifier turns a score into a modifier: (score - Base) / Per, rounded
// down. A nil one leaves the score as it is.
type HeroModifier struct {
	Base int `json:"base"`
	Per  int `json:"per"`
}

func (m *HeroModifier) of(score int) int {
	if m == nil {
		return score
	}
	return int(math.Floor(float64(score-m.Base) / float64(max(m.Per, 1))))
}

// HeroFigure is a number the creator shows on the hero: a field a sum sets,
// or a property of the entry picked at Step, as it is written.
type HeroFigure struct {
	Label    string `json:"label"`
	Field    string `json:"field,omitempty"`
	Step     string `json:"step,omitempty"`
	Property string `json:"property,omitempty"`
}

// HeroRaises lets the entry picked at Step raise the placed scores its
// Property names, by one of Spreads, each to at most Max. Its FixedProperty
// names scores it always raises, with the amount ("Constitution 2").
type HeroRaises struct {
	Step          string   `json:"step"`
	Property      string   `json:"property"`
	Spreads       []string `json:"spreads"`
	FixedProperty string   `json:"fixedProperty,omitempty"`
	Max           int      `json:"max,omitempty"`
}

// HeroCharacteristics is the creator's characteristics step: the entry
// picked at Step fixes some Fields at FixedValue (its FixedProperty lists
// them) and offers arrays (its ArraysProperty) for the rest.
type HeroCharacteristics struct {
	Label          string      `json:"label"`
	Step           string      `json:"step"`
	Fields         []HeroField `json:"fields"`
	FixedProperty  string      `json:"fixedProperty,omitempty"`
	FixedValue     int         `json:"fixedValue"`
	ArraysProperty string      `json:"arraysProperty"`
	Raises         *HeroRaises `json:"raises,omitempty"`
}

// HeroField is one number field the creator writes.
type HeroField struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// HeroSum sets each of Fields to the total of Parts, or half of it.
type HeroSum struct {
	Fields []string      `json:"fields"`
	Parts  []HeroSumPart `json:"parts"`
	Half   bool          `json:"half,omitempty"`
}

// HeroSumPart is a number property of the entry picked at Step, the modifier
// of the score in the field ModifierOf, or the fixed number Value. With
// Modifier the property names a score field, whose modifier is added when it
// raises the sum.
type HeroSumPart struct {
	Step       string `json:"step,omitempty"`
	Property   string `json:"property,omitempty"`
	ModifierOf string `json:"modifierOf,omitempty"`
	Value      int    `json:"value,omitempty"`
	Modifier   bool   `json:"modifier,omitempty"`
}

// addHeroNumbers puts the starting numbers into a new hero's fields. A pick
// already writes the field it names, so a number never overwrites one.
func addHeroNumbers(plan *HeroPlan, req HeroRequest, fields map[string]any) error {
	if plan == nil {
		return addHeroNumbersFrom(nil, nil, req.Characteristics, req.Raises, fields)
	}
	resolved, err := resolveHeroPicks(plan, req.Picks, false)
	if err != nil {
		return err
	}
	return addHeroNumbersFrom(plan.Numbers, resolved, req.Characteristics, req.Raises, fields)
}

func addHeroNumbersFrom(n *HeroNumbers, resolved map[string]heroPickResult, placed, raises map[string]int, fields map[string]any) error {
	nums, err := heroNumberFields(n, resolved, placed, raises)
	if err != nil {
		return err
	}
	for k, v := range nums {
		if _, taken := fields[k]; !taken {
			fields[k] = v
		}
	}
	return nil
}

// heroNumberFields works out the numbers a new hero starts with from what
// the creator resolved, and checks the characteristics the player placed:
// every fixed one at its value and the rest exactly one of the entry's
// arrays. Placed values are refused when nothing was picked that offers
// arrays, then raised as another pick allows. An ask-first pick isn't the
// hero's yet, so it adds nothing.
func heroNumberFields(n *HeroNumbers, resolved map[string]heroPickResult, placed, raises map[string]int) (map[string]any, error) {
	out := map[string]any{}
	if n == nil {
		if len(placed)+len(raises) > 0 {
			return nil, apperror.NewBadRequest("this game system's creator doesn't place characteristics")
		}
		return out, nil
	}
	entry := func(step string) *HeroChoice {
		r, ok := resolved[step]
		if !ok || r.choice == nil || r.choice.State == HeroChoiceStateAskFirst {
			return nil
		}
		return r.choice
	}
	scores, err := heroScores(n, entry, placed, raises)
	if err != nil {
		return nil, err
	}
	for k, v := range scores {
		out[k] = v
	}
	for _, s := range n.Sums {
		// Entries' numbers may be missing one by one, but not all of them,
		// and a score's modifier never: the total would be a wrong number.
		total, reads, found, ready := 0, false, false, true
		for _, p := range s.Parts {
			switch {
			case p.ModifierOf != "":
				v, ok := scores[p.ModifierOf]
				total += n.Modifier.of(v)
				ready = ready && ok
			case p.Step == "":
				total += p.Value
			case p.Modifier:
				best := 0
				for _, c := range heldChoices(entry(p.Step), resolved[p.Step].choices) {
					if f, _ := c.Properties[p.Property].(string); f != "" {
						v, ok := scores[f]
						best = max(best, n.Modifier.of(v))
						ready = ready && ok
					}
				}
				total += best
			default:
				reads = true
				if e := entry(p.Step); e != nil {
					if v, ok := bestPropNumber(e, resolved[p.Step].choices, p.Property); ok {
						total += v
						found = true
					}
				}
			}
		}
		if !ready || (reads && !found) {
			continue
		}
		if s.Half {
			total = int(math.Floor(float64(total) / 2))
		}
		for _, f := range s.Fields {
			out[f] = total
		}
	}
	return out, nil
}

// heroScores checks the placed scores and their raises and adds the two up.
func heroScores(n *HeroNumbers, entry func(step string) *HeroChoice, placed, raises map[string]int) (map[string]int, error) {
	if len(placed) == 0 {
		if len(raises) > 0 {
			return nil, apperror.NewBadRequest("place the numbers before raising any of them")
		}
		return nil, nil
	}
	c := n.Characteristics
	var from *HeroChoice
	if c != nil {
		from = entry(c.Step)
	}
	if from == nil {
		return nil, apperror.NewBadRequest("choose the entry that gives the characteristics before placing them")
	}
	fixed, rest, arrays := heroArrays(c, from)
	if len(arrays) == 0 {
		return nil, apperror.NewBadRequest(fmt.Sprintf("%s offers no characteristic arrays", from.Name))
	}
	known := map[string]bool{}
	for _, f := range c.Fields {
		known[f.Key] = true
	}
	for k := range placed {
		if !known[k] {
			return nil, apperror.NewBadRequest(fmt.Sprintf("%q isn't a characteristic", k))
		}
	}
	for _, f := range fixed {
		if v, ok := placed[f.Key]; !ok || v != c.FixedValue {
			return nil, apperror.NewBadRequest(fmt.Sprintf("%s is %d for %s", f.Label, c.FixedValue, from.Name))
		}
	}
	got := make([]int, 0, len(rest))
	for _, f := range rest {
		v, ok := placed[f.Key]
		if !ok {
			return nil, apperror.NewBadRequest("place a number on every characteristic, or none")
		}
		got = append(got, v)
	}
	if !matchesAnArray(got, arrays) {
		return nil, apperror.NewBadRequest(fmt.Sprintf("those numbers aren't one of %s's arrays", from.Name))
	}
	out := make(map[string]int, len(placed))
	for k, v := range placed {
		out[k] = v
	}
	if len(raises) == 0 {
		return out, nil
	}
	r := c.Raises
	var by *HeroChoice
	if r != nil {
		by = entry(r.Step)
	}
	if by == nil {
		return nil, apperror.NewBadRequest("choose the entry that raises these numbers first")
	}
	may, always := heroRaisable(c, by), heroFixedRaises(c, by)
	for _, f := range c.Fields {
		if v := always[f.Key]; v != 0 && raises[f.Key] != v {
			return nil, apperror.NewBadRequest(fmt.Sprintf("%s raises %s by %d", by.Name, f.Label, v))
		}
	}
	got = make([]int, 0, len(raises))
	for k, v := range raises {
		if !may[k] && always[k] == 0 {
			return nil, apperror.NewBadRequest(fmt.Sprintf("%s doesn't raise %q", by.Name, k))
		}
		if r.Max > 0 && out[k]+v > r.Max {
			return nil, apperror.NewBadRequest(fmt.Sprintf("nothing may be raised past %d here", r.Max))
		}
		out[k] += v
		if always[k] == 0 {
			got = append(got, v)
		}
	}
	// An entry that offers no choice leaves nothing to match.
	if len(got) == 0 && len(may) == 0 {
		return out, nil
	}
	var spreads [][]int
	for _, s := range r.Spreads {
		if nums, ok := parseArray(s); ok {
			spreads = append(spreads, nums)
		}
	}
	if !matchesAnArray(got, spreads) {
		return nil, apperror.NewBadRequest(fmt.Sprintf("%s doesn't raise them that way", by.Name))
	}
	return out, nil
}

// heroRaisable is the characteristic fields the entry says it may raise, by
// key or label, ignoring case. The property is a list, or text with commas.
// One the entry always raises isn't offered as well.
func heroRaisable(c *HeroCharacteristics, e *HeroChoice) map[string]bool {
	always := heroFixedRaises(c, e)
	names := map[string]bool{}
	for _, v := range propList(e.Properties[c.Raises.Property]) {
		for _, w := range strings.Split(v, ",") {
			names[strings.ToLower(strings.TrimSpace(w))] = true
		}
	}
	out := map[string]bool{}
	for _, f := range c.Fields {
		if always[f.Key] == 0 && (names[strings.ToLower(f.Key)] || names[strings.ToLower(f.Label)]) {
			out[f.Key] = true
		}
	}
	return out
}

// heroFixedRaises is what the entry always adds, by characteristic. Each part
// of its FixedProperty is a key or label, a space and a whole number above 0.
func heroFixedRaises(c *HeroCharacteristics, e *HeroChoice) map[string]int {
	out := map[string]int{}
	if c.Raises.FixedProperty == "" {
		return out
	}
	for _, t := range propList(e.Properties[c.Raises.FixedProperty]) {
		for _, w := range strings.Split(t, ",") {
			w = strings.ToLower(strings.TrimSpace(w))
			at := strings.LastIndex(w, " ")
			if at < 0 {
				continue
			}
			v, err := strconv.Atoi(strings.TrimPrefix(w[at+1:], "+"))
			if err != nil || v <= 0 {
				continue
			}
			for _, f := range c.Fields {
				if n := strings.TrimSpace(w[:at]); n == strings.ToLower(f.Key) || n == strings.ToLower(f.Label) {
					out[f.Key] = v
				}
			}
		}
	}
	return out
}

// bestPropNumber reads a number property of a step's pick. A multi step's
// picks don't add up: each number counts once, at the highest any gives (two
// kits' Stamina bonuses). A pick to ask for first isn't the hero's yet.
func bestPropNumber(first *HeroChoice, all []*HeroChoice, prop string) (int, bool) {
	best, found := 0, false
	for _, c := range heldChoices(first, all) {
		if v, ok := propNumber(c.Properties[prop]); ok && (!found || v > best) {
			best, found = v, true
		}
	}
	return best, found
}

// heldChoices is a step's picks that are the hero's already.
func heldChoices(first *HeroChoice, all []*HeroChoice) []*HeroChoice {
	if len(all) == 0 {
		all = []*HeroChoice{first}
	}
	var out []*HeroChoice
	for _, c := range all {
		if c != nil && c.State != HeroChoiceStateAskFirst {
			out = append(out, c)
		}
	}
	return out
}

// heroArrays splits the characteristic fields into the ones the entry fixes
// and the rest, and reads the entry's arrays, keeping only arrays as long as
// the rest. A fixed name matches a field by key or label, ignoring case.
func heroArrays(c *HeroCharacteristics, e *HeroChoice) (fixed, rest []HeroField, arrays [][]int) {
	names := map[string]bool{}
	if c.FixedProperty != "" {
		for _, v := range propList(e.Properties[c.FixedProperty]) {
			names[strings.ToLower(strings.TrimSpace(v))] = true
		}
	}
	for _, f := range c.Fields {
		if names[strings.ToLower(f.Key)] || names[strings.ToLower(f.Label)] {
			fixed = append(fixed, f)
		} else {
			rest = append(rest, f)
		}
	}
	for _, a := range propList(e.Properties[c.ArraysProperty]) {
		if nums, ok := parseArray(a); ok && len(nums) == len(rest) {
			arrays = append(arrays, nums)
		}
	}
	return fixed, rest, arrays
}

// parseArray reads "2, 1, 0, −1": numbers split by commas, with a minus sign,
// an en dash or a hyphen for negatives and an optional plus.
func parseArray(s string) ([]int, bool) {
	s = strings.NewReplacer("−", "-", "–", "-", "+", "").Replace(s)
	var out []int
	for _, part := range strings.Split(s, ",") {
		v, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			return nil, false
		}
		out = append(out, v)
	}
	return out, len(out) > 0
}

// matchesAnArray reports whether got holds the same numbers as one of the
// arrays, in any order: the player chooses where each one goes.
func matchesAnArray(got []int, arrays [][]int) bool {
	g := append([]int(nil), got...)
	sort.Ints(g)
	for _, a := range arrays {
		b := append([]int(nil), a...)
		sort.Ints(b)
		same := len(b) == len(g)
		for i := 0; same && i < len(b); i++ {
			same = b[i] == g[i]
		}
		if same {
			return true
		}
	}
	return false
}

// propNumber reads a whole number from an entry property: a JSON number or
// numeric text.
func propNumber(v any) (int, bool) {
	switch t := v.(type) {
	case float64:
		if t == math.Trunc(t) {
			return int(t), true
		}
	case int:
		return t, true
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(strings.Replace(t, "−", "-", 1))); err == nil {
			return n, true
		}
	}
	return 0, false
}

// propList reads an entry property that holds a list of text, or one text.
func propList(v any) []string {
	switch t := v.(type) {
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case []string:
		return t
	case string:
		return []string{t}
	}
	return nil
}
