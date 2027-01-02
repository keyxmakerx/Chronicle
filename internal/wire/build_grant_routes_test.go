package wire

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The chain names of the two gates every building route carries.
const (
	appGrantGate   = "widgets/notes.RequireAppGrant"
	buildGrantGate = "widgets/notes.RequireBuildGrant"
)

// Every route an outside app's grant reaches either needs the grant's
// building mark or is listed in notes_app_plain_routes.txt as one a plain
// grant may use. A new route left without the mark by mistake fails here
// rather than widening every grant already handed out. To accept one on
// purpose, add its line to the list.
func TestNotesAppRoutes_BuildingNeedsItsMark(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "internal", "wire", "notes_app_plain_routes.txt"))
	if err != nil {
		t.Fatal(err)
	}
	plain := map[string]bool{}
	for _, l := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		plain[l] = false
	}
	marked := 0
	for _, r := range buildRouteRecords(t) {
		f, ok := splitSnapshotLine(r.String())
		if !ok || !strings.HasPrefix(f[1], "/api/notes-app/") {
			continue
		}
		route, chain := f[0]+" "+f[1], chainOf(r.String())
		at := func(name string) int {
			for i, n := range chain {
				if n == name {
					return i
				}
			}
			return -1
		}
		if at(buildGrantGate) >= 0 {
			marked++
			if at(appGrantGate) < 0 || at(appGrantGate) > at(buildGrantGate) {
				t.Errorf("%s checks the building mark before the grant itself", route)
			}
			if at(buildGrantGate) == len(chain)-1 {
				t.Errorf("%s has no site gate after the building mark", route)
			}
			if _, both := plain[route]; both {
				t.Errorf("%s needs the building mark, so take it off notes_app_plain_routes.txt", route)
			}
			continue
		}
		if strings.Contains(f[1], "/build/") {
			t.Errorf("%s is a building route without notes.RequireBuildGrant", route)
		}
		if _, listed := plain[route]; !listed {
			t.Errorf("%s is open to every outside app's grant: give it notes.RequireBuildGrant, or list it in notes_app_plain_routes.txt", route)
		}
		plain[route] = true
	}
	if marked == 0 {
		t.Error("no route carries the building mark; the gate's name may have changed")
	}
	for route, found := range plain {
		if !found {
			t.Errorf("%s is listed in notes_app_plain_routes.txt but not registered", route)
		}
	}
}
