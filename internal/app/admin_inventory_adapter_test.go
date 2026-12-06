package app

import (
	"context"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
)

// pagedKeys serves keys a page at a time, like the real ListAllKeys.
type pagedKeys struct {
	syncapi.SyncAPIService
	keys []syncapi.APIKey
}

func (p pagedKeys) ListAllKeys(_ context.Context, limit, offset int) ([]syncapi.APIKey, int, error) {
	if offset >= len(p.keys) {
		return nil, len(p.keys), nil
	}
	end := offset + limit
	if end > len(p.keys) {
		end = len(p.keys)
	}
	return p.keys[offset:end], len(p.keys), nil
}

// Every page is read, versions are grouped, inactive keys and keys that never
// reported a version are left out, and the newest sighting wins.
func TestConnectedModulesGroupsAllPages(t *testing.T) {
	v1, v2, empty := "3.1.0", "3.2.0", ""
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	var keys []syncapi.APIKey
	for i := 0; i < 250; i++ {
		seen := t0.Add(time.Duration(i) * time.Minute)
		keys = append(keys, syncapi.APIKey{IsActive: true, ModuleVersion: &v1, LastUsedAt: &seen})
	}
	late := t0.Add(48 * time.Hour)
	keys = append(keys,
		syncapi.APIKey{IsActive: true, ModuleVersion: &v2, LastUsedAt: &late},
		syncapi.APIKey{IsActive: false, ModuleVersion: &v2, LastUsedAt: &late},
		syncapi.APIKey{IsActive: true, ModuleVersion: &empty},
		syncapi.APIKey{IsActive: true},
	)
	got, err := adminInventory{sync: pagedKeys{keys: keys}}.ConnectedModules(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d versions, want 2: %+v", len(got), got)
	}
	if got[0].Version != v1 || got[0].Connections != 250 || !got[0].LastSeen.Equal(t0.Add(249*time.Minute)) {
		t.Errorf("3.1.0 row wrong: %+v", got[0])
	}
	if got[1].Version != v2 || got[1].Connections != 1 {
		t.Errorf("3.2.0 row wrong: %+v", got[1])
	}
}
