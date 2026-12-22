package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/packages"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

type listedPackages []packages.Package

func (l listedPackages) ListPackages(context.Context) ([]packages.Package, error) { return l, nil }

// A restart serves what the admin page says is running: approved and
// deprecated system packages, never a retired one.
func TestLoadSystemsFromPackagesByStatus(t *testing.T) {
	if err := systems.Init(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	pkg := func(id string, status packages.PackageStatus) packages.Package {
		dir := filepath.Join(t.TempDir(), id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		manifest := `{"id":"` + id + `","name":"` + id + `","api_version":"1","categories":[{"slug":"spells","name":"Spells","fields":[{"key":"level","label":"Level","type":"string"}]}]}`
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { systems.UnloadPackageDirsUnder(dir) })
		return packages.Package{ID: id, Slug: id, Type: packages.PackageTypeSystem, InstallPath: dir, Status: status}
	}

	(&App{}).loadSystemsFromPackages(listedPackages{
		pkg("status-approved", packages.StatusApproved),
		pkg("status-deprecated", packages.StatusDeprecated),
		pkg("status-archived", packages.StatusArchived),
	})

	for id, want := range map[string]bool{"status-approved": true, "status-deprecated": true, "status-archived": false} {
		if got := systems.Find(id) != nil; got != want {
			t.Errorf("%s loaded = %v, want %v", id, got, want)
		}
	}
}
