package cutscenes

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every kind the server accepts must be one the engine draws, or a scene the
// editor saved would play as a blank layer. The engine names each kind as a
// quoted string, so the test reads its source for each.
func TestEngineDrawsEveryAcceptedKind(t *testing.T) {
	path := filepath.Join("..", "..", "..", "static", "js", "cutscene_engine.js")
	src, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		t.Skipf("%s does not exist yet", path)
	}
	if err != nil {
		t.Fatal(err)
	}
	body := string(src)
	for _, list := range [][]Kind{BackgroundKinds, Arrivals, OverlayKinds, TextStyles, TextLayouts, TextArrivals, TextLeavings, EndingKinds} {
		for _, k := range list {
			if !strings.Contains(body, "'"+k.Key+"'") && !strings.Contains(body, `"`+k.Key+`"`) {
				t.Errorf("the engine does not name %q", k.Key)
			}
		}
	}
}

// The looks the server keeps and names must be the engine's own, in its order
// (the first is the engine's default), or the editor would offer a look the
// engine draws as something else. The test reads the LOOKS table out of the
// engine's source: each look is written as { id: '…', name: '…', … }.
func TestEngineLooksMatchTheServer(t *testing.T) {
	path := filepath.Join("..", "..", "..", "static", "js", "cutscene_engine.js")
	src, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		t.Skipf("%s does not exist yet", path)
	}
	if err != nil {
		t.Fatal(err)
	}
	body := string(src)
	start := strings.Index(body, "var LOOKS = {")
	if start < 0 {
		t.Fatal("the engine has no LOOKS table")
	}
	end := strings.Index(body[start:], "\n  };")
	if end < 0 {
		t.Fatal("the engine's LOOKS table does not end where expected")
	}
	table := body[start : start+end]
	kindRe := regexp.MustCompile(`'([a-z-]+)'\s*:\s*\[|\b([a-z]+)\s*:\s*\[`)
	lookRe := regexp.MustCompile(`\{\s*id:\s*'([^']+)',\s*name:\s*'([^']+)'`)
	engine := map[string][]Look{}
	kinds := kindRe.FindAllStringSubmatchIndex(table, -1)
	for i, m := range kinds {
		var kind string
		if m[2] >= 0 {
			kind = table[m[2]:m[3]]
		} else {
			kind = table[m[4]:m[5]]
		}
		stop := len(table)
		if i+1 < len(kinds) {
			stop = kinds[i+1][0]
		}
		for _, l := range lookRe.FindAllStringSubmatch(table[m[1]:stop], -1) {
			engine[kind] = append(engine[kind], Look{Key: l[1], Name: l[2]})
		}
	}
	if len(engine) != len(Looks) {
		t.Errorf("the engine has looks for %v, the server for %d kinds", engine, len(Looks))
	}
	for kind, want := range Looks {
		got := engine[kind]
		if len(got) != len(want) {
			t.Errorf("%s: the engine has %v, the server %v", kind, got, want)
			continue
		}
		for i := range want {
			if got[i].Key != want[i].Key || got[i].Name != want[i].Name {
				t.Errorf("%s look %d: the engine has %s %q, the server %s %q", kind, i, got[i].Key, got[i].Name, want[i].Key, want[i].Name)
			}
		}
	}
	for kind, want := range Looks {
		if !strings.Contains(body, kind+"': '"+want[0].Key+"'") && !strings.Contains(body, kind+": '"+want[0].Key+"'") {
			t.Errorf("the engine's default look for %s is not %q, the server's first", kind, want[0].Key)
		}
	}
}

// The pupils the server keeps and names must be the engine's, in its order,
// and each eye look's own pupil must be the one the engine draws for it, or
// the review's "(the look's own)" would name a pupil the player never sees.
func TestEnginePupilsMatchTheServer(t *testing.T) {
	path := filepath.Join("..", "..", "..", "static", "js", "cutscene_engine.js")
	src, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		t.Skipf("%s does not exist yet", path)
	}
	if err != nil {
		t.Fatal(err)
	}
	body := string(src)
	start := strings.Index(body, "var PUPILS = [")
	if start < 0 {
		t.Fatal("the engine has no PUPILS table")
	}
	end := strings.Index(body[start:], "\n  ];")
	if end < 0 {
		t.Fatal("the engine's PUPILS table does not end where expected")
	}
	got := regexp.MustCompile(`\{\s*id:\s*'([^']+)',\s*name:\s*'([^']+)'`).FindAllStringSubmatch(body[start:start+end], -1)
	if len(got) != len(Pupils) {
		t.Fatalf("the engine has %d pupils, the server %d", len(got), len(Pupils))
	}
	for i, p := range Pupils {
		if got[i][1] != p.Key || got[i][2] != p.Name {
			t.Errorf("pupil %d: the engine has %s %q, the server %s %q", i, got[i][1], got[i][2], p.Key, p.Name)
		}
	}
	own := map[string]string{}
	for _, m := range regexp.MustCompile(`\{\s*id:\s*'([^']+)',\s*name:\s*'[^']+',\s*about:\s*'(?:[^'\\]|\\.)*',\s*pupil:\s*'([^']+)'`).FindAllStringSubmatch(body, -1) {
		own[m[1]] = m[2]
	}
	for _, l := range Looks[OverlayEye] {
		if _, ok := pupilOf(l.Pupil); !ok {
			t.Errorf("eye look %s names no known pupil (%q)", l.Key, l.Pupil)
		}
		if own[l.Key] != l.Pupil {
			t.Errorf("eye look %s: the engine draws pupil %q, the server says %q", l.Key, own[l.Key], l.Pupil)
		}
	}
}

// Each coloured kind's own colour must be the engine's, or a layer saved
// without a colour would look one way in the editor and another on screen.
// The engine writes its table as `var DEFAULT_COLOR = { kind: '#rrggbb', … }`,
// with the eye and embers named through DEFAULT_EYE and DEFAULT_EMBER.
func TestEngineColorsMatchTheServer(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "static", "js", "cutscene_engine.js"))
	if err != nil {
		t.Fatal(err)
	}
	body := string(src)
	start := strings.Index(body, "var DEFAULT_COLOR = {")
	if start < 0 {
		t.Fatal("the engine has no DEFAULT_COLOR table")
	}
	end := strings.Index(body[start:], "};")
	table := body[start : start+end]
	consts := map[string]string{}
	for _, m := range regexp.MustCompile(`var (DEFAULT_[A-Z]+) = '(#[0-9a-f]{6})'`).FindAllStringSubmatch(body, -1) {
		consts[m[1]] = m[2]
	}
	engine := map[string]string{}
	for _, m := range regexp.MustCompile(`([a-z]+): (?:'(#[0-9a-f]{6})'|(DEFAULT_[A-Z]+))`).FindAllStringSubmatch(table, -1) {
		c := m[2]
		if c == "" {
			c = consts[m[3]]
		}
		engine[m[1]] = c
	}
	if len(engine) != len(DefaultColors) {
		t.Errorf("the engine has %d default colours, the server %d: %v vs %v", len(engine), len(DefaultColors), engine, DefaultColors)
	}
	for k, c := range DefaultColors {
		if engine[k] != c {
			t.Errorf("%s: the engine's colour is %q, the server's %q", k, engine[k], c)
		}
	}
	for _, k := range OverlayKinds {
		if _, ok := DefaultColors[k.Key]; ok != takesColor(k.Key) {
			t.Errorf("%s has a default colour: %v, takes one: %v", k.Key, ok, takesColor(k.Key))
		}
	}
}

// A film's layer builds for as long as its story takes, on both sides, or
// Close would come up in the middle of one; and every film the server offers
// has its clip and its still beside the engine.
func TestEngineFilmsMatchTheServer(t *testing.T) {
	js := filepath.Join("..", "..", "..", "static", "js")
	src, err := os.ReadFile(filepath.Join(js, "cutscene_engine.js"))
	if err != nil {
		t.Fatal(err)
	}
	engine := map[string]string{}
	for _, m := range regexp.MustCompile(`\{ id: '([a-z]+)',[^\n]* secs: ([0-9.]+),`).FindAllStringSubmatch(string(src), -1) {
		engine[m[1]] = m[2]
	}
	if len(engine) != len(Films) || len(Films) != len(Looks[OverlayFilm]) {
		t.Fatalf("the engine has %d films, the server %d and %d looks", len(engine), len(Films), len(Looks[OverlayFilm]))
	}
	for _, l := range Looks[OverlayFilm] {
		if got := num(Films[l.Key].Seconds); engine[l.Key] != got {
			t.Errorf("%s: the engine takes %s s, the server %s", l.Key, engine[l.Key], got)
		}
		for _, ext := range []string{".webm", ".webp"} {
			if _, err := os.Stat(filepath.Join(js, "cut_film", l.Key+ext)); err != nil {
				t.Errorf("%s: %v", l.Key, err)
			}
		}
	}
}
