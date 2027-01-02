package systems

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

// The start of a WebP file, enough for its type to be read from its bytes.
const fakeWebP = "RIFF\x10\x00\x00\x00WEBPVP8 rest"

func pictureManifest() *SystemManifest {
	m := &SystemManifest{ID: "picsys", Name: "P", Version: `1.2.0"<`, HeroPictures: &HeroPicturesDef{
		Field: "class",
		None:  &HeroPictureDef{File: "pictures/none.webp"},
		Pictures: map[string]HeroPictureDef{
			"Fury": {File: "pictures/fury.webp", Small: "pictures/fury-small.webp", Motion: &HeroMotionDef{Glow: [][4]float64{{.5, .5, .2, 1}}}},
		},
	}}
	m.sanitizeHeroPictures()
	return m
}

func pictureDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestSanitizeHeroPictures(t *testing.T) {
	ok := "pictures/a.webp"
	nine := HeroMotionDef{Sparks: 9}
	tests := []struct {
		name     string
		def      HeroPicturesDef
		pictures int
		none     bool
		warns    int
	}{
		{"good", HeroPicturesDef{Field: "class", Pictures: map[string]HeroPictureDef{"Fury": {File: ok}}, None: &HeroPictureDef{File: ok}}, 1, true, 0},
		{"outside the folder", HeroPicturesDef{Field: "class", Pictures: map[string]HeroPictureDef{"A": {File: "data/a.webp"}}}, 0, false, 1},
		{"traversal", HeroPicturesDef{Field: "class", Pictures: map[string]HeroPictureDef{"A": {File: "pictures/../manifest.json"}}}, 0, false, 1},
		{"not webp", HeroPicturesDef{Field: "class", Pictures: map[string]HeroPictureDef{"A": {File: "pictures/a.svg"}}}, 0, false, 1},
		{"bad small", HeroPicturesDef{Field: "class", Pictures: map[string]HeroPictureDef{"A": {File: ok, Small: "x"}}}, 0, false, 1},
		{"bad none", HeroPicturesDef{Field: "class", None: &HeroPictureDef{File: "x"}}, 0, false, 1},
		{"wild motion stays still", HeroPicturesDef{Field: "class", Pictures: map[string]HeroPictureDef{"A": {File: ok, Motion: &nine}}}, 1, false, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &SystemManifest{ID: "x", HeroPictures: &tt.def}
			m.sanitizeHeroPictures()
			if len(m.HeroPictures.Pictures) != tt.pictures || (m.HeroPictures.None != nil) != tt.none || len(m.HeroPictureWarnings) != tt.warns {
				t.Errorf("got %+v, warnings %q", m.HeroPictures, m.HeroPictureWarnings)
			}
			if p := m.HeroPictures.For("a"); p != nil && p.Motion != nil {
				t.Error("unusable motion kept")
			}
		})
	}
	m := &SystemManifest{ID: "x", HeroPictures: &HeroPicturesDef{Field: "no such key!"}}
	if m.sanitizeHeroPictures(); m.HeroPictures != nil || len(m.HeroPictureWarnings) != 1 {
		t.Error("a bad field key should drop the block")
	}
}

func TestHeroPictureFor(t *testing.T) {
	m := pictureManifest()
	if m.HeroPictureFor("c1", "Fury") != nil {
		t.Error("a system with no installed folder serves no files, so it has no pictures")
	}
	withLoadedSystems(t, map[string]*loadedSystem{"picsys": {manifest: m, dir: t.TempDir()}}, func() {
		base := "/campaigns/c1/systems/picsys/hero-pictures/"
		p := m.HeroPictureFor("c1", " FURY ")
		if p == nil || p.URL != base+"fury.webp?v=1.2.0" || p.Small != base+"fury-small.webp?v=1.2.0" || p.Motion == nil {
			t.Fatalf("got %+v", p)
		}
		if p := m.HeroPictureFor("c1", ""); p == nil || p.Small != base+"none.webp?v=1.2.0" {
			t.Errorf("no class: got %+v", p)
		}
		if p := m.HeroPictureFor("c1", "Homemade"); p != nil {
			t.Errorf("a class without a picture: got %+v", p)
		}
		if p := (&SystemManifest{ID: "picsys"}).HeroPictureFor("c1", "Fury"); p != nil {
			t.Error("a system without the block has no pictures")
		}
	})
}

func TestHeroPictureAPI(t *testing.T) {
	m := pictureManifest()
	m.HeroPictures.Pictures["big"] = HeroPictureDef{File: "pictures/big.webp"}
	m.HeroPictures.Pictures["fake"] = HeroPictureDef{File: "pictures/fake.webp"}
	m.HeroPictures.Pictures["link"] = HeroPictureDef{File: "pictures/link.webp"}
	dir := pictureDir(t, map[string]string{
		"pictures/fury.webp": fakeWebP, "pictures/hidden.webp": fakeWebP,
		"pictures/fake.webp": "<html><script>alert(1)</script></html>",
		"pictures/big.webp":  fakeWebP + strings.Repeat("x", maxHeroPictureBytes),
		"manifest.json":      "{}",
	})
	outside := pictureDir(t, map[string]string{"secret.webp": fakeWebP})
	if err := os.Symlink(filepath.Join(outside, "secret.webp"), filepath.Join(dir, "pictures", "link.webp")); err != nil {
		t.Fatal(err)
	}
	linkedFolder := t.TempDir()
	if err := os.Symlink(filepath.Join(dir, "pictures"), filepath.Join(linkedFolder, "pictures")); err != nil {
		t.Fatal(err)
	}
	if _, err := heroPictureData(linkedFolder, m.HeroPictures, "fury.webp"); err == nil {
		t.Error("served through a folder that links out of the package")
	}

	prev := globalLoader
	t.Cleanup(func() { globalLoader = prev })
	globalLoader = NewSystemLoader("")
	globalLoader.modules["picsys"] = &loadedSystem{manifest: m, dir: dir}
	sys, err := NewGenericSystem(m, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	globalLoader.systemInstances["picsys"] = sys

	e := echo.New()
	h := &SystemHandler{}
	e.GET("/s/:mod/hero-pictures/:name", h.HeroPictureAPI)
	for name, want := range map[string]int{
		"fury.webp": 200, "hidden.webp": 404, "missing.webp": 404, "none.webp": 404, "fake.webp": 404, "big.webp": 404,
		"link.webp": 404, "manifest.json": 404, "..%2fmanifest.json": 404, "FURY.webp": 404,
	} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/s/picsys/hero-pictures/"+name, nil))
		if (rec.Code == 200) != (want == 200) {
			t.Errorf("%s: status %d, want %d", name, rec.Code, want)
		}
		if want != 200 {
			continue
		}
		hdr := rec.Header()
		if hdr.Get("Content-Type") != "image/webp" || hdr.Get("X-Content-Type-Options") != "nosniff" || hdr.Get("Content-Security-Policy") != "sandbox; default-src 'none'" {
			t.Errorf("%s: headers %v", name, hdr)
		}
	}
}
