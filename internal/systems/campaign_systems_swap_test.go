package systems

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func customZip(t *testing.T, files map[string]string) *bytes.Reader {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(buf.Bytes())
}

func customManifest(id string) string {
	return `{"id":"` + id + `","name":"` + id + `","api_version":"1","categories":[{"slug":"spells","name":"Spells","fields":[{"key":"level","label":"Level","type":"string"}]}]}`
}

const customSpells = `[{"slug":"a","name":"A","source":"custom"}]`

// A replacement that fails part way must leave the working system in place,
// and a nested data folder is refused with a reason rather than failing late.
func TestCustomSystemInstallKeepsOldOnFailure(t *testing.T) {
	base := t.TempDir()
	m := NewCampaignSystemManager(base)
	install := func(files map[string]string) error {
		z := customZip(t, files)
		_, err := m.Install("camp", z, z.Size())
		return err
	}
	if err := install(map[string]string{"manifest.json": customManifest("one"), "data/spells.json": customSpells}); err != nil {
		t.Fatal(err)
	}
	intact := func() {
		t.Helper()
		if got := m.GetManifest("camp"); got == nil || got.ID != "custom-one" {
			t.Fatalf("loaded system = %+v, want custom-one", got)
		}
		if _, err := os.Stat(filepath.Join(base, "camp", "data", "spells.json")); err != nil {
			t.Fatalf("old files gone: %v", err)
		}
		if entries, _ := os.ReadDir(base); len(entries) != 1 {
			t.Fatalf("leftover folders: %v", entries)
		}
	}

	err := install(map[string]string{"manifest.json": customManifest("two"), "data/more/spells.json": customSpells})
	if err == nil || !strings.Contains(err.Error(), "directly in data/") {
		t.Fatalf("nested data: err = %v", err)
	}
	intact()

	preview, err := PreviewFromZIP(readAll(t, customZip(t, map[string]string{"manifest.json": customManifest("two"), "data/more/spells.json": customSpells})))
	if err != nil || preview.Valid {
		t.Fatalf("preview accepted a nested data folder: %+v, %v", preview, err)
	}

	// Passes validation, then fails while being written: the name is too long
	// for the disk.
	long := "data/" + strings.Repeat("x", 300) + ".json"
	if err := install(map[string]string{"manifest.json": customManifest("two"), long: customSpells}); err == nil {
		t.Fatal("expected the extract to fail")
	}
	intact()

	if err := install(map[string]string{"manifest.json": customManifest("two"), "data/spells.json": customSpells}); err != nil {
		t.Fatal(err)
	}
	if got := m.GetManifest("camp"); got.ID != "custom-two" {
		t.Fatalf("replace gave %s", got.ID)
	}
	if reloaded := NewCampaignSystemManager(base).GetManifest("camp"); reloaded == nil || reloaded.ID != "custom-two" {
		t.Fatalf("restart gave %+v", reloaded)
	}
}

func readAll(t *testing.T, r *bytes.Reader) []byte {
	t.Helper()
	b := make([]byte, r.Len())
	if _, err := r.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}
