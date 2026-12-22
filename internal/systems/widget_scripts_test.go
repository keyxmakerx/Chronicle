package systems

import (
	"reflect"
	"strings"
	"testing"
)

// loadingManifest has an eager helper and widget beside on-sight ones.
func loadingManifest() *SystemManifest {
	return &SystemManifest{
		ID: "sys", Version: "1.0 b",
		TextRenderers: []TextRendererDef{
			{Slug: "refs", File: "refs.js"},
			{Slug: "math", File: "math.js", OnSight: true},
		},
		Widgets: []WidgetDef{
			{Slug: "builder", OnSight: true, Needs: []string{"block", "math", "refs"}},
			{Slug: "block", OnSight: true, Needs: []string{"math"}, LoadsWith: []string{"import-sheet-check"}},
			{Slug: "plain"},
		},
	}
}

func TestWidgetScripts(t *testing.T) {
	u := func(slug string) string { return "/campaigns/c1/systems/sys/widgets/" + slug + ".js?v=1.0+b" }
	got := widgetScripts(loadingManifest(), "c1")
	want := &WidgetScripts{
		Every: []string{u("refs"), u("plain")},
		OnSight: map[string][]string{
			"builder": {u("math"), u("builder"), u("block")},
			"block":   {u("math"), u("block")},
		},
		With: map[string][]string{"import-sheet-check": {"block"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("widgetScripts =\n%+v\nwant\n%+v", got, want)
	}
}

// A package that says nothing about loading keeps every script on every page.
func TestWidgetScriptsDefault(t *testing.T) {
	m := loadingManifest()
	m.TextRenderers[1].OnSight = false
	for i := range m.Widgets {
		m.Widgets[i] = WidgetDef{Slug: m.Widgets[i].Slug}
	}
	got := widgetScripts(m, "c1")
	if len(got.Every) != 5 || len(got.OnSight) != 0 || len(got.With) != 0 {
		t.Errorf("got %+v, want five scripts on every page and none on sight", got)
	}
}

func TestValidateWidgetLoading(t *testing.T) {
	tests := []struct {
		name string
		edit func(*SystemManifest)
		want string
	}{
		{"valid", func(*SystemManifest) {}, ""},
		{"unknown need", func(m *SystemManifest) { m.Widgets[0].Needs = []string{"blok"} }, `needs "blok"`},
		{"bad host name", func(m *SystemManifest) { m.Widgets[1].LoadsWith = []string{"A b"} }, "is not a widget name"},
		{"needs without on_sight", func(m *SystemManifest) { m.Widgets[2].Needs = []string{"refs"} }, "only apply with on_sight"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := loadingManifest()
			tt.edit(m)
			err := validateWidgetLoading(m)
			if tt.want == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
				t.Fatalf("error = %v, want it to say %q", err, tt.want)
			}
		})
	}
}
