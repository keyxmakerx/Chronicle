package systems

import (
	"strings"
	"testing"
)

func buildManifest(b *CreatorBuildDef) *SystemManifest {
	return &SystemManifest{
		Widgets: []WidgetDef{{Slug: "character-sheet"}},
		EntityPresets: []EntityPresetDef{{Slug: "hero", CreatorBuild: b, Fields: []FieldDef{
			{Key: "class", Type: "string"}, {Key: "kit", Type: "string"}, {Key: "level", Type: "number"},
		}}},
	}
}

func TestSanitizeCreatorBuild(t *testing.T) {
	suggest := func(from, to string, names ...string) *CreatorBuildDef {
		return &CreatorBuildDef{Sheet: "character-sheet", Suggest: map[string]map[string]map[string][]string{from: {"Fury": {to: names}}}}
	}
	tests := []struct {
		name string
		in   *CreatorBuildDef
		kept bool
		warn string
	}{
		{"another step", suggest("class", "kit", "Panther"), true, ""},
		{"a kind of grant", suggest("class", "ability", "Brutal Slam"), true, ""},
		{"from a field that is no step", suggest("level", "kit", "Panther"), false, "not a text field"},
		{"into nothing known", suggest("class", "level", "1"), false, "fills neither"},
		{"into itself", suggest("class", "class", "Fury"), false, "fills neither"},
		{"no names", suggest("class", "kit"), false, "needs 1 to"},
		{"an empty name", suggest("class", "kit", " "), false, "empty or overlong"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := buildManifest(tt.in)
			m.sanitizeCreatorBuild()
			kept := false
			for _, e := range m.EntityPresets[0].CreatorBuild.Suggest {
				kept = kept || len(e["Fury"]) > 0
			}
			if kept != tt.kept {
				t.Errorf("kept = %v, want %v", kept, tt.kept)
			}
			if got := strings.Join(m.CreatorBuildWarnings, "\n"); (tt.warn == "") != (got == "") || !strings.Contains(got, tt.warn) {
				t.Errorf("warnings = %q, want %q", got, tt.warn)
			}
		})
	}
}

func TestSanitizeCreatorBuildIcons(t *testing.T) {
	m := buildManifest(&CreatorBuildDef{Icons: map[string]map[string]string{
		"class": {"Fury": "hand-fist", "Conduit": `x" onload="`},
		"level": {"1": "star"},
	}})
	m.sanitizeCreatorBuild()
	got := m.EntityPresets[0].CreatorBuild.Icons
	if len(got) != 1 || len(got["class"]) != 1 || got["class"]["Fury"] != "hand-fist" {
		t.Errorf("icons = %v, want only the Fury's", got)
	}
	if len(m.CreatorBuildWarnings) != 2 {
		t.Errorf("warnings = %v, want two", m.CreatorBuildWarnings)
	}
}

func TestSanitizeCreatorBuildDropsAnUnknownSheet(t *testing.T) {
	m := buildManifest(&CreatorBuildDef{Sheet: "someone-elses"})
	m.sanitizeCreatorBuild()
	if got := m.EntityPresets[0].CreatorBuild.Sheet; got != "" {
		t.Errorf("sheet = %q, want none", got)
	}
	if len(m.CreatorBuildWarnings) != 1 {
		t.Errorf("warnings = %v, want one", m.CreatorBuildWarnings)
	}
}
