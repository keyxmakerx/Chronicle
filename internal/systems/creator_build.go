package systems

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// The hero creator's hands-on look: the hero stands in the middle and the
// player drags pieces onto it. A system asks for it with creator_build on its
// character preset, and may suggest what each piece brings with it. Without
// the block the creator keeps its steps.

const (
	// maxBuildEntries bounds the entries one step may carry suggestions for.
	maxBuildEntries = 200
	// maxBuildNames bounds the names one suggestion may list.
	maxBuildNames = 24
	maxBuildName  = 120
)

// buildGrantKinds are the lists a suggestion may fill besides the steps: what
// a pick leaves open (CreatorGrantsDef).
var buildGrantKinds = []string{"skill", "language", "perk", "ability"}

// CreatorBuildDef is the preset's creator_build block.
type CreatorBuildDef struct {
	// Sheet is the package widget that draws the hero so far under the hero,
	// given the fields in data-fields-data. Empty: only the hero is drawn.
	Sheet string `json:"sheet,omitempty"`

	// Suggest names what an entry brings along, by step, then entry, then the
	// step or grant kind it fills. The creator only fills in what is still
	// empty and what this player may simply take, and the server checks every
	// pick as it would a typed one.
	Suggest map[string]map[string]map[string][]string `json:"suggest,omitempty"`

	// Icons names a Font Awesome solid icon for an entry without a picture, by
	// step and entry ("career", "Sailor", "anchor").
	Icons map[string]map[string]string `json:"icons,omitempty"`
}

var buildIcon = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+){0,5}$`)

// sanitizeCreatorBuild drops what can't be used from each preset's
// creator_build, with a warning for each, and never refuses the system.
func (m *SystemManifest) sanitizeCreatorBuild() {
	for i := range m.EntityPresets {
		p := &m.EntityPresets[i]
		b := p.CreatorBuild
		if b == nil {
			continue
		}
		warn := func(f string, a ...any) {
			m.CreatorBuildWarnings = append(m.CreatorBuildWarnings, fmt.Sprintf("preset %s: creator_build: ", p.Slug)+fmt.Sprintf(f, a...))
		}
		if b.Sheet != "" && !slices.ContainsFunc(m.Widgets, func(w WidgetDef) bool { return w.Slug == b.Sheet }) {
			warn("sheet %q is not one of this package's widgets", b.Sheet)
			b.Sheet = ""
		}
		step := map[string]bool{}
		for _, f := range p.Fields {
			if f.Type == "string" {
				step[f.Key] = true
			}
		}
		for _, from := range slices.Sorted(maps.Keys(b.Icons)) {
			if !step[from] || len(b.Icons[from]) > maxBuildEntries {
				warn("icons %q is not a text field of this preset, or names over %d entries", from, maxBuildEntries)
				delete(b.Icons, from)
				continue
			}
			for _, name := range slices.Sorted(maps.Keys(b.Icons[from])) {
				if icon := b.Icons[from][name]; len(icon) > 40 || !buildIcon.MatchString(icon) {
					warn("icon for %s %q is not an icon's name", from, name)
					delete(b.Icons[from], name)
				}
			}
		}
		for _, from := range slices.Sorted(maps.Keys(b.Suggest)) {
			entries := b.Suggest[from]
			if !step[from] || len(entries) > maxBuildEntries {
				warn("suggest %q is not a text field of this preset, or names over %d entries", from, maxBuildEntries)
				delete(b.Suggest, from)
				continue
			}
			for _, name := range slices.Sorted(maps.Keys(entries)) {
				for _, to := range slices.Sorted(maps.Keys(entries[name])) {
					if why := buildSuggestionProblem(from, to, entries[name][to], step); why != "" {
						warn("%s %q, %s: %s", from, name, to, why)
						delete(entries[name], to)
					}
				}
			}
		}
	}
}

// buildSuggestionProblem says why one list can't be used, or "".
func buildSuggestionProblem(from, to string, names []string, step map[string]bool) string {
	if to == from || (!step[to] && !slices.Contains(buildGrantKinds, to)) {
		return "fills neither another text field nor a kind of grant"
	}
	if len(names) == 0 || len(names) > maxBuildNames {
		return fmt.Sprintf("needs 1 to %d names", maxBuildNames)
	}
	for _, n := range names {
		if strings.TrimSpace(n) == "" || len(n) > maxBuildName {
			return "holds an empty or overlong name"
		}
	}
	return ""
}
