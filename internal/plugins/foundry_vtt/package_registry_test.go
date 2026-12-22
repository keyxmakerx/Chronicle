package foundry_vtt

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/packages"
)

type listOnlyPackages struct {
	PackageReader
	list []packages.Package
}

func (l listOnlyPackages) ListPackages(context.Context) ([]packages.Package, error) {
	return l.list, nil
}

// A turned-down submission listed first must not hide the real module.
func TestFoundryPackagePicksTheLiveOne(t *testing.T) {
	mod := func(id string, status packages.PackageStatus, version string) packages.Package {
		return packages.Package{ID: id, Type: packages.PackageTypeFoundryModule, Status: status, InstalledVersion: version}
	}
	cases := []struct {
		name string
		list []packages.Package
		want string
	}{
		{"rejected first", []packages.Package{mod("no", packages.StatusRejected, ""), mod("yes", packages.StatusApproved, "1.0.0")}, "yes"},
		{"deprecated beats pending", []packages.Package{mod("new", packages.StatusPending, ""), mod("old", packages.StatusDeprecated, "1.0.0")}, "old"},
		{"installed beats not", []packages.Package{mod("empty", packages.StatusApproved, ""), mod("full", packages.StatusApproved, "1.0.0")}, "full"},
		{"only rejected", []packages.Package{mod("no", packages.StatusRejected, "")}, ""},
	}
	for _, c := range cases {
		got, err := NewPackageRegistry(listOnlyPackages{list: c.list}).FoundryPackage(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		id := ""
		if got != nil {
			id = got.ID
		}
		if id != c.want {
			t.Errorf("%s: got %q, want %q", c.name, id, c.want)
		}
	}
}
