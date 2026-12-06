package app

import (
	"context"
	"time"

	"github.com/keyxmakerx/chronicle/internal/plugins/admin"
	"github.com/keyxmakerx/chronicle/internal/plugins/packages"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
)

// adminInventory implements admin.InstalledInventory over the package manager
// and the sync API keys, so the admin plugin imports neither. Read-only.
type adminInventory struct {
	pkgs packages.PackageService
	sync syncapi.SyncAPIService
}

// InstalledPackages lists the approved packages: a pending, rejected or
// archived submission is not something this server runs.
func (a adminInventory) InstalledPackages(ctx context.Context) ([]admin.InstalledPackage, error) {
	if a.pkgs == nil {
		return nil, nil
	}
	list, err := a.pkgs.ListPackages(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]admin.InstalledPackage, 0, len(list))
	for _, p := range list {
		if p.Status != "" && p.Status != packages.StatusApproved && p.Status != packages.StatusDeprecated {
			continue
		}
		kind := admin.PackageKindSystem
		if p.Type == packages.PackageTypeFoundryModule {
			kind = admin.PackageKindModule
		}
		out = append(out, admin.InstalledPackage{
			Kind:    kind,
			Name:    p.Name,
			Slug:    p.Slug,
			Version: p.InstalledVersion,
			Pinned:  p.PinnedVersion,
			Problem: p.LastError,
		})
	}
	return out, nil
}

// inventoryKeyPage is how many keys one read asks for; the walk pages until
// the total is reached, so no key is left out.
const inventoryKeyPage = 100

// ConnectedModules groups the module versions Foundry worlds reported on
// their active keys. A key that never reported a version is not counted.
func (a adminInventory) ConnectedModules(ctx context.Context) ([]admin.ConnectedModule, error) {
	if a.sync == nil {
		return nil, nil
	}
	byVersion := map[string]*admin.ConnectedModule{}
	var order []string
	for offset := 0; ; offset += inventoryKeyPage {
		keys, total, err := a.sync.ListAllKeys(ctx, inventoryKeyPage, offset)
		if err != nil {
			return nil, err
		}
		for _, k := range keys {
			if !k.IsActive || k.ModuleVersion == nil || *k.ModuleVersion == "" {
				continue
			}
			var seen time.Time
			if k.LastUsedAt != nil {
				seen = *k.LastUsedAt
			}
			m, ok := byVersion[*k.ModuleVersion]
			if !ok {
				m = &admin.ConnectedModule{Version: *k.ModuleVersion}
				byVersion[m.Version] = m
				order = append(order, m.Version)
			}
			m.Connections++
			if seen.After(m.LastSeen) {
				m.LastSeen = seen
			}
		}
		if len(keys) == 0 || offset+len(keys) >= total {
			break
		}
	}
	out := make([]admin.ConnectedModule, 0, len(order))
	for _, v := range order {
		out = append(out, *byVersion[v])
	}
	return out, nil
}
