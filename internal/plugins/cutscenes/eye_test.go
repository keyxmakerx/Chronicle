package cutscenes

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The eyes and their settings the server keeps must be the engine's, in its
// order, with the same own colours, power and sparks: the editor shows what
// an eye plays from the server's table, the player sees the engine's.
func TestEngineEyesMatchTheServer(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "static", "js", "cutscene_engine.js"))
	if err != nil {
		t.Fatal(err)
	}
	body := string(src)
	start := strings.Index(body, "var EYE = {")
	if start < 0 {
		t.Fatal("the engine has no EYE table")
	}
	table := body[start : start+strings.Index(body[start:], "\n  };")]
	entry := regexp.MustCompile(`\{ id: '([^']+)', name: '([^']+)'`)
	for _, s := range EyeSettings {
		i := strings.Index(table, "\n    "+s.Key+": [")
		if i < 0 {
			t.Errorf("the engine has no %s", s.Key)
			continue
		}
		list := table[i : i+strings.Index(table[i:], "\n    ]")]
		got := entry.FindAllStringSubmatch(list, -1)
		if len(got) != len(s.Choices) {
			t.Errorf("%s: the engine has %d choices, the server %d", s.Key, len(got), len(s.Choices))
			continue
		}
		for n, k := range s.Choices {
			if got[n][1] != k.Key || got[n][2] != k.Name {
				t.Errorf("%s %d: the engine has %s %q, the server %s %q", s.Key, n, got[n][1], got[n][2], k.Key, k.Name)
			}
		}
	}
	own := regexp.MustCompile(`id: '([^']+)'.*color: '([^']+)', glow: '([^']+)', power: '([^']+)', sparks: '([^']+)'`).FindAllStringSubmatch(table, -1)
	if len(own) != len(Eyes) {
		t.Fatalf("the engine gives %d eyes their own values, the server %d", len(own), len(Eyes))
	}
	for i, e := range Eyes {
		if g := own[i]; g[1] != e.Key || g[2] != e.Color || g[3] != e.Glow || g[4] != e.Power || g[5] != e.Sparks {
			t.Errorf("the engine has %v, the server %+v", g[1:], e)
		}
	}
}

func TestEyeLayer(t *testing.T) {
	norm := func(t *testing.T, kind string, p Params) Params {
		t.Helper()
		s, err := Normalize(Scene{Name: "N", Background: Background{Kind: BackgroundBlack}, Overlays: []Overlay{{Kind: kind, Params: p}}, Ending: Ending{Kind: EndingTap}})
		if err != nil {
			t.Fatal(err)
		}
		return s.Overlays[0].Params
	}
	tests := []struct {
		name string
		kind string
		in   Params
		want Params
	}{
		{"an eye saved before the settings keeps exactly what it had", OverlayEye, Params{Color: "#112233", Look: "almond", Pupil: "slit"}, Params{Color: "#112233", Look: "almond", Pupil: "slit"}},
		{"an eye takes its own colour when none is named", OverlayEye, Params{Eye: "sky"}, Params{Eye: "sky", Color: "#6a6cff"}},
		{"what an eye plays anyway is stored blank", OverlayEye, Params{Eye: "god", Size: "normal", Power: "steady", Glow: "#FFB52E", Life: "awake", Lids: "wide", Sparks: "few"}, Params{Eye: "god", Color: "#ff3a12"}},
		{"what differs is kept", OverlayEye, Params{Eye: " Plain ", Size: "large", Power: "steady", Glow: "#010203", Life: "calm", Lids: "narrowed", Sparks: "many"}, Params{Eye: "plain", Color: "#d8a13a", Size: "large", Power: "steady", Glow: "#010203", Life: "calm", Lids: "narrowed", Sparks: "many"}},
		{"an unknown choice is dropped", OverlayEye, Params{Eye: "cat", Size: "vast", Power: "x"}, Params{Color: DefaultEyeColor}},
		{"only an eye has them", OverlayEmbers, Params{Eye: "god", Size: "large", Glow: "#010203"}, Params{Color: DefaultEmbersColor}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := norm(t, tt.kind, tt.in); got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

// Every eye picker posts once a row, so a row's settings stay with its layer.
func TestEyeSettingsAreReadByRow(t *testing.T) {
	s, err := SceneFromForm(url.Values{"name": {"N"}, "bg_kind": {"black"}, "ov_kind": {"embers", "eye"},
		"ov_eye": {"original", "remnant"}, "ov_size": {"normal", "small"}, "ov_power": {"steady", "none"}, "ov_glow": {"#d8ff6a", "#00ff00"},
		"ov_life": {"awake", "calm"}, "ov_lids": {"wide", "narrowed"}, "ov_sparks": {"none", "many"}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := s.Overlays[1].Params, (Params{Eye: "remnant", Size: "small", Power: "none", Glow: "#00ff00", Life: "calm", Lids: "narrowed", Sparks: "many"}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
