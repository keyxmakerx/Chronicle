package records

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// companionPages adds companion ties to fakePages.
type companionPages struct {
	*fakePages
	tied map[string]bool
}

func (c companionPages) CompanionHero(_ context.Context, id string) (string, bool, error) {
	return "hero", c.tied[id], nil
}

// A companion hidden from players after its tie shows its player no
// owner-only value in read_page; a hero shown the same way still does.
func TestLookups_HiddenCompanionIsNotTheirs(t *testing.T) {
	mk := func(id, name string) entities.Entity {
		e := page(id, name, "Creature", false)
		e.EntityTypeID = 1
		pl := player.UserID
		e.OwnerUserID = &pl
		e.Visibility = entities.VisibilityCustom
		e.FieldsData = map[string]any{"bond": "loyal to Tyne"}
		return e
	}
	l := &Lookups{Pages: companionPages{
		fakePages: &fakePages{
			all:   []entities.Entity{mk("ash", "Ash"), mk("tyne", "Tyne")},
			types: []entities.EntityType{{ID: 1, Name: "Creature", NamePlural: "Creatures", Fields: []entities.FieldDefinition{{Key: "bond", Label: "Bond", OwnerOnly: true}}}},
		},
		tied: map[string]bool{"ash": true},
	}}
	for _, tc := range []struct {
		name, page string
		want       bool
	}{
		{"the hidden companion", "Ash", false},
		{"a hero shown the same way", "Tyne", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ans := l.Answer(context.Background(), camp, player, []Record{lookup("page", map[string]any{"name": tc.page})})
			if ans[0].Error != "" {
				t.Fatalf("lookup failed: %+v", ans[0])
			}
			if got := strings.Contains(ans[0].Text, "loyal to Tyne"); got != tc.want {
				t.Errorf("owner-only value shown = %v, want %v:\n%s", got, tc.want, ans[0].Text)
			}
		})
	}
}

func (companionPages) KeptFromPlayers(context.Context, string, ...*entities.Entity) map[string]bool {
	return nil
}
