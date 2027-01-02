package systems

import (
	"cmp"
	"context"
	"path/filepath"
	"strings"
)

// maxCreatorSteps bounds how many questions the hero creator asks, so a
// system with dozens of listed text fields still gives a walkable creator.
const maxCreatorSteps = 12

// CreatorOptionsSuffix names the field beside a step's field that keeps what
// a hero bought from the chosen entry's list (ancestry_choices_json).
const CreatorOptionsSuffix = "_choices_json"

// CreatorStep is one question the hero creator asks: a text field on the
// system's character preset that has entries to pick from, whether the
// package lists them or the campaign's Directors added their own.
type CreatorStep struct {
	FieldKey string   `json:"fieldKey"`
	Label    string   `json:"label"`
	Choices  []Choice `json:"choices"`
	// CanMake: the viewer may write their own entry for this step.
	CanMake bool `json:"canMake,omitempty"`
	// Rules says what the hero-choice rules did to this step for the viewer.
	Rules *FieldRules `json:"rules,omitempty"`
	// Excluded is what the rules took off the list, kept server-side so a
	// hero that already holds one stays editable. Never served.
	Excluded []Choice `json:"-"`
	// Needed: the system's rules expect this pick, so the creator does not
	// call it optional. The server still accepts a hero without it.
	Needed bool `json:"needed,omitempty"`
	// Parent is the field key of the step this step's entries live inside
	// (each entry carries the parent entry's name in Choice.Parent).
	Parent string `json:"parent,omitempty"`
	// CountFrom says how many of this step the chosen parent entries allow;
	// see CreatorCount.
	CountFrom []CreatorCount `json:"countFrom,omitempty"`
	// Multi: the step takes as many picks as CountFrom gives (CreatorDef.Multi).
	Multi bool `json:"multi,omitempty"`
	// Levels says this step's entries may carry a level table; see
	// CreatorDef.Levels.
	Levels *CreatorLevels `json:"levels,omitempty"`
	// Grants says which property of this step's entries lists the skills
	// they give, and the list field those land in; see CreatorGrantsDef.
	Grants *CreatorGrantsDef `json:"grants,omitempty"`
}

// CreatorLevels is the levels hint checked against the preset: how many
// levels the system has, and the sheet's own numbers a level may raise.
type CreatorLevels struct {
	Max   int            `json:"max"`
	Stats []CreatorField `json:"stats"`
	// Known lists, per kind of word a level asks for, the names the system
	// has, so the table's editor can say which typed words are its own.
	Known map[string][]string `json:"known,omitempty"`
}

// levelWordKinds are the asks answered with a word from a list.
var levelWordKinds = []string{"skill", "language", "perk"}

// levelKnown reads the names in each data file the levels hint lists. A
// Director-only file is left out for anyone else, as the data route does.
func levelKnown(ctx context.Context, c choiceSystem, def *CreatorLevelsDef) map[string][]string {
	var out map[string][]string
	for _, kind := range levelWordKinds {
		base := def.Lists[kind]
		if !choiceBasenamePattern.MatchString(base) || (!ChoiceViewerIsDirector(ctx) && c.manifest.DirectorOnly(base)) {
			continue
		}
		list, ok := loadChoicesFile(filepath.Join(c.dir, "data", base+".json"))
		if !ok || len(list) == 0 {
			continue
		}
		names := make([]string, 0, len(list))
		for _, it := range list {
			names = append(names, it.Name)
		}
		if out == nil {
			out = map[string][]string{}
		}
		out[kind] = names
	}
	return out
}

// CreatorPlan is everything the creator needs to draw its steps. Steps is
// empty when neither the system nor the campaign lists anything yet, and the
// creator then asks only for a name.
type CreatorPlan struct {
	SystemID   string        `json:"systemId"`
	SystemName string        `json:"systemName"`
	Steps      []CreatorStep `json:"steps"`
	// Numbers is how the hero's starting numbers come from the picks, with
	// only fields the character preset has; nil when the system declares none.
	Numbers *CreatorNumbers `json:"numbers,omitempty"`
	// Hides names entry properties the creator never prints.
	Hides []string `json:"hides,omitempty"`
	// Build is the preset's creator_build; nil keeps the creator's steps.
	Build *CreatorBuildDef `json:"build,omitempty"`
}

// CreatorNumbers is CreatorNumbersDef checked against the preset's fields.
type CreatorNumbers struct {
	Characteristics *CreatorCharacteristics `json:"characteristics,omitempty"`
	Sums            []CreatorSumDef         `json:"sums,omitempty"`
	Modifier        *CreatorModifierDef     `json:"modifier,omitempty"`
	Figures         []CreatorFigureDef      `json:"figures,omitempty"`
}

// CreatorCharacteristics is the characteristics step with each field's label.
type CreatorCharacteristics struct {
	Label          string         `json:"label"`
	Step           string         `json:"step"`
	Fields         []CreatorField `json:"fields"`
	FixedProperty  string         `json:"fixedProperty,omitempty"`
	FixedValue     int            `json:"fixedValue"`
	ArraysProperty string         `json:"arraysProperty"`
	// Raises is nil when the system declares none that can be used.
	Raises *CreatorRaisesDef `json:"raises,omitempty"`
}

// CreatorField is one field the creator writes a number to.
type CreatorField struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// CreatorPlan lists the campaign system's character fields that have
// entries: the ones the preset's creator_order names first, in that order,
// then the rest in the order the preset declares them. The viewer recorded with
// WithChoiceViewer decides whether Directors-only entries are included.
func (s *characterChoiceService) CreatorPlan(ctx context.Context, campaignID string) (*CreatorPlan, error) {
	plan := &CreatorPlan{Steps: []CreatorStep{}}
	var preset *EntityPresetDef
	var owner choiceSystem
	for _, c := range s.candidates(ctx, campaignID) {
		if p := characterPresetOf(c.manifest); p != nil {
			preset, owner = p, c
			plan.SystemID, plan.SystemName = c.manifest.ID, c.manifest.Name
			break
		}
	}
	if preset == nil {
		return plan, nil
	}
	plan.Numbers = creatorNumbers(preset)
	plan.Hides = preset.CreatorHides
	plan.Build = preset.CreatorBuild
	for _, f := range creatorOrdered(preset) {
		// A key ending in the creator's options suffix would collide with the
		// field that keeps another step's bought options.
		if f.Type != "string" || !ValidChoiceFieldKey(f.Key) || strings.HasSuffix(f.Key, CreatorOptionsSuffix) {
			continue
		}
		if f.Creator != nil && f.Creator.At > 1 && (f.Creator.From == nil || f.Creator.From.AtProperty == "") {
			continue
		}
		l, err := s.CharacterChoiceList(ctx, campaignID, f.Key)
		if err != nil {
			return nil, err
		}
		if f.Creator != nil && f.Creator.At > 1 && !setPickLevels(l.Choices, f.Creator.At) {
			continue
		}
		// A limited step stays even with nothing offered, or a typed value
		// would slip past the list the rules leave.
		limited := l.Rules != nil && l.Rules.Limited
		if len(l.Choices) == 0 && !l.CanMake && !limited {
			continue
		}
		label := strings.TrimSpace(f.Label)
		if label == "" {
			label = f.Key
		}
		step := CreatorStep{FieldKey: f.Key, Label: label, Choices: l.Choices, CanMake: l.CanMake, Rules: l.Rules, Excluded: l.Excluded}
		if c := f.Creator; c != nil {
			step.Needed = c.Needed
			if c.From != nil {
				step.Parent = c.From.Step
			}
			step.CountFrom = c.CountFrom
			step.Multi = c.Multi
			if c.Levels != nil {
				step.Levels = &CreatorLevels{Max: c.Levels.Max, Stats: levelStats(preset, f.Key), Known: levelKnown(ctx, owner, c.Levels)}
			}
			step.Grants = creatorGrants(preset, c.Grants)
		}
		plan.Steps = append(plan.Steps, step)
		if len(plan.Steps) == maxCreatorSteps {
			break
		}
	}
	return plan, nil
}

// setPickLevels gives an entry whose parent names no level of its own the
// step's usual one, and says whether any entry is picked at level 1.
func setPickLevels(all []Choice, usual int) bool {
	first := false
	for i := range all {
		all[i].At = cmp.Or(all[i].At, usual)
		first = first || all[i].At == 1
	}
	return first
}

// characterPresetOf prefers the preset a system marks as its character and
// falls back to the older "-character" slug convention.
func characterPresetOf(m *SystemManifest) *EntityPresetDef {
	if p := m.CharacterPresetByCategory(); p != nil {
		return p
	}
	return m.CharacterPreset()
}

// creatorOrdered returns the preset's fields with the ones creator_order
// names first, in that order. A name that matches no field is ignored and a
// repeated name counts once, so a stale declaration never drops a step.
func creatorOrdered(p *EntityPresetDef) []FieldDef {
	if len(p.CreatorOrder) == 0 {
		return p.Fields
	}
	out := make([]FieldDef, 0, len(p.Fields))
	used := map[string]bool{}
	for _, k := range p.CreatorOrder {
		for _, f := range p.Fields {
			if f.Key == k && !used[k] {
				used[k] = true
				out = append(out, f)
				break
			}
		}
	}
	for _, f := range p.Fields {
		if !used[f.Key] {
			out = append(out, f)
		}
	}
	return out
}

// creatorNumbers keeps the parts of the preset's declaration that name its
// own number fields, so a stale or mistyped key never reaches a hero.
func creatorNumbers(p *EntityPresetDef) *CreatorNumbers {
	d := p.CreatorNumbers
	if d == nil {
		return nil
	}
	numeric := map[string]FieldDef{}
	for _, f := range p.Fields {
		if f.Type == "number" {
			numeric[f.Key] = f
		}
	}
	out := &CreatorNumbers{}
	if c := d.Characteristics; c != nil && c.Step != "" && c.ArraysProperty != "" {
		ch := &CreatorCharacteristics{Label: strings.TrimSpace(c.Label), Step: c.Step, FixedProperty: c.FixedProperty,
			FixedValue: c.FixedValue, ArraysProperty: c.ArraysProperty}
		if ch.Label == "" {
			ch.Label = "Characteristics"
		}
		seen := map[string]bool{}
		for _, k := range c.Fields {
			if f, ok := numeric[k]; ok && !seen[k] {
				seen[k] = true
				label := strings.TrimSpace(f.Label)
				if label == "" {
					label = k
				}
				ch.Fields = append(ch.Fields, CreatorField{Key: k, Label: label})
			}
		}
		if r := c.Raises; r != nil && r.Step != "" && (r.FixedProperty != "" || r.Property != "" && len(r.Spreads) > 0) {
			ch.Raises = r
		}
		if len(ch.Fields) > 0 {
			out.Characteristics = ch
		}
	}
	for _, sum := range d.Sums {
		var fields []string
		for _, k := range sum.Fields {
			if _, ok := numeric[k]; ok {
				fields = append(fields, k)
			}
		}
		var parts []CreatorSumPart
		for _, pt := range sum.Parts {
			_, scored := numeric[pt.ModifierOf]
			switch {
			case pt.ModifierOf != "" && !scored:
				// A sum that misses a part it needs would be a wrong number.
				parts, fields = nil, nil
			case scored, pt.Value != 0, pt.Step != "" && pt.Property != "":
				parts = append(parts, pt)
			}
			if fields == nil {
				break
			}
		}
		if len(fields) > 0 && len(parts) > 0 {
			out.Sums = append(out.Sums, CreatorSumDef{Fields: fields, Parts: parts, Half: sum.Half, Keep: sum.Keep})
		}
	}
	for _, fig := range d.Figures {
		_, known := numeric[fig.Field]
		if strings.TrimSpace(fig.Label) != "" && (known || (fig.Step != "" && fig.Property != "")) {
			out.Figures = append(out.Figures, fig)
		}
	}
	out.Modifier = d.Modifier
	if out.Characteristics == nil && len(out.Sums) == 0 && len(out.Figures) == 0 {
		return nil
	}
	return out
}

// creatorGrants keeps a grants hint only when its property is a plain key
// and its fields are the preset's text fields, so a stale or mistyped hint
// never writes elsewhere on a hero.
func creatorGrants(p *EntityPresetDef, g *CreatorGrantsDef) *CreatorGrantsDef {
	if g == nil || !ValidChoiceFieldKey(g.Property) {
		return nil
	}
	isText := func(key string) bool {
		if !ValidChoiceFieldKey(key) {
			return false
		}
		for _, f := range p.Fields {
			if f.Key == key && f.Type == "string" {
				return true
			}
		}
		return false
	}
	if !isText(g.Field) {
		return nil
	}
	out := &CreatorGrantsDef{Property: g.Property, Field: g.Field}
	// A kind whose field is unknown is dropped alone; its grants are then
	// not asked, and the rest of the hint stands.
	for kind, field := range g.Fields {
		if GrantKinds[kind] && isText(field) {
			if out.Fields == nil {
				out.Fields = map[string]string{}
			}
			out.Fields[kind] = field
		}
	}
	return out
}
