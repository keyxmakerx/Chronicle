package encounters

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

type fakeMonsters struct{ asked, pages []string }

func (f *fakeMonsters) Monsters(_ context.Context, _ string, names, pages []string) (map[string]MonsterFigures, error) {
	f.asked, f.pages = names, pages
	return map[string]MonsterFigures{"human raider": {Level: "1", Organization: "Minion", EV: "3"}}, nil
}

// Foundry's monster list names what the Director has in store, so it follows
// the same gate as a planned fight.
func TestMonstersIsTheDirectors(t *testing.T) {
	svc, _, _ := newTestService()
	dir := &fakeMonsters{}
	svc.(*service).SetMonsterDirectory(dir)
	names := make([]string, MaxMonsterNames+5)
	for _, tc := range []struct {
		name string
		role int
		ok   bool
	}{
		{"player", permissions.RolePlayer, false},
		{"scribe", permissions.RoleScribe, false},
		{"director", permissions.RoleOwner, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir.asked = nil
			got, err := svc.Monsters(context.Background(), "c1", names, names, Viewer{UserID: "u", VisibilityRole: tc.role})
			if (err == nil) != tc.ok {
				t.Fatalf("err = %v, want ok %v", err, tc.ok)
			}
			if !tc.ok && dir.asked != nil {
				t.Error("the list was read for someone who may not see it")
			}
			if tc.ok && (got["human raider"].EV != "3" || len(dir.asked) != MaxMonsterNames || len(dir.pages) != MaxMonsterNames) {
				t.Errorf("got %v from %d names", got, len(dir.asked))
			}
		})
	}
}
