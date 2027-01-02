package app

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/npcs"
)

// fakeStandInTags answers the GM's tags only when asked for them.
type fakeStandInTags struct {
	public, gm map[string][]entities.EntityTagInfo
}

func (f fakeStandInTags) GetEntityTagsBatch(_ context.Context, _ []string, includeDmOnly bool) (map[string][]entities.EntityTagInfo, error) {
	if includeDmOnly {
		return f.gm, nil
	}
	return f.public, nil
}

type fakeStandInTypes []entities.EntityType

func (f fakeStandInTypes) KeptFromPlayers(context.Context, string, ...*entities.Entity) map[string]bool {
	return nil
}

func (f fakeStandInTypes) GetEntityTypes(context.Context, string) ([]entities.EntityType, error) {
	return f, nil
}

// A card's stand-in is the one its page shows, and a player's is chosen from
// what players may see: a hidden tag or field must not show through it.
func TestNPCStandInAdapter(t *testing.T) {
	people := entities.EntityType{ID: 1, Slug: "character"}
	creature := entities.EntityType{ID: 2, Slug: "creature", Fields: []entities.FieldDefinition{{Key: "keywords", Label: "Keywords", Type: "text", GMOnly: true}}}
	place := entities.EntityType{ID: 3, Slug: "location"}
	tags := fakeStandInTags{
		public: map[string][]entities.EntityTagInfo{"pic": {{Name: "Crew", ImagePath: "tag-pic"}}},
		gm: map[string][]entities.EntityTagInfo{
			"pic":    {{Name: "Crew", ImagePath: "tag-pic"}},
			"secret": {{Name: "Cult priest"}},
		},
	}
	tests := []struct {
		name   string
		card   npcs.NPCCard
		dmTeam bool
		want   npcs.StandIn
	}{
		{"a guard by name", npcs.NPCCard{ID: "g", Name: "Town guard", TypeID: 1}, false, npcs.StandIn{StaticPath: "/static/img/standins/guard.svg"}},
		{"a tag's picture wins", npcs.NPCCard{ID: "pic", Name: "Town guard", TypeID: 1}, false, npcs.StandIn{MediaPath: "tag-pic"}},
		{"a hidden tag, to a player", npcs.NPCCard{ID: "secret", Name: "Old Brannoc", TypeID: 1}, false, npcs.StandIn{StaticPath: "/static/img/standins/townsfolk.svg"}},
		{"a hidden tag, to the GM", npcs.NPCCard{ID: "secret", Name: "Old Brannoc", TypeID: 1}, true, npcs.StandIn{StaticPath: "/static/img/standins/priest.svg"}},
		{"a hidden keyword, to a player", npcs.NPCCard{ID: "c", Name: "The pale one", TypeID: 2, Fields: map[string]any{"keywords": "Undead"}}, false, npcs.StandIn{StaticPath: "/static/img/standins/monstrous.svg"}},
		{"a hidden keyword, to the GM", npcs.NPCCard{ID: "c", Name: "The pale one", TypeID: 2, Fields: map[string]any{"keywords": "Undead"}}, true, npcs.StandIn{StaticPath: "/static/img/standins/undead.svg"}},
		{"unreadable overrides use no field", npcs.NPCCard{ID: "c", Name: "The pale one", TypeID: 2, Fields: map[string]any{"keywords": "Undead"}, OverridesRaw: []byte("{")}, true, npcs.StandIn{StaticPath: "/static/img/standins/monstrous.svg"}},
		{"a hero waiting for a player gets none", npcs.NPCCard{ID: "h", Name: "Sefa", TypeID: 1, Playable: true}, true, npcs.StandIn{}},
		{"a place gets none", npcs.NPCCard{ID: "p", Name: "Harbour", TypeID: 3}, true, npcs.StandIn{}},
	}
	a := &npcStandInAdapter{tags: tags, types: fakeStandInTypes{people, creature, place}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := a.StandIns(context.Background(), "camp", []npcs.NPCCard{tt.card}, tt.dmTeam)
			if err != nil {
				t.Fatal(err)
			}
			if got[tt.card.ID] != tt.want {
				t.Errorf("got %+v, want %+v", got[tt.card.ID], tt.want)
			}
		})
	}
}

// standInRepo lists one creature, whose keywords are Undead.
type standInRepo struct{ npcs.NPCRepository }

func (standInRepo) FindCharacterTypeIDs(context.Context, string) ([]int, error) { return []int{2}, nil }
func (standInRepo) ListRevealedIDs(context.Context, string, []int, npcs.NPCListOptions) ([]string, error) {
	return []string{"c"}, nil
}
func (standInRepo) GetNPCCardsByIDs(context.Context, string, []string) ([]npcs.NPCCard, error) {
	return []npcs.NPCCard{{ID: "c", Name: "The pale one", TypeID: 2, Fields: map[string]any{"keywords": "Undead"}}}, nil
}

func (standInRepo) FilterViewableEntityIDs(context.Context, string, []string, int, string) (map[string]bool, error) {
	return map[string]bool{"c": true}, nil
}

type keptStandInTypes struct{ fakeStandInTypes }

func (keptStandInTypes) KeptFromPlayers(_ context.Context, _ string, pages ...*entities.Entity) map[string]bool {
	out := map[string]bool{}
	for _, p := range pages {
		out[p.ID] = true
	}
	return out
}

// Fields a page's layout keeps for the Director pick no figure for a player's
// card, the way the list makes it: hidden fields out first, then stand-ins.
func TestNPCStandInAdapter_KeptFields(t *testing.T) {
	types := keptStandInTypes{fakeStandInTypes{{ID: 2, Slug: "creature", Fields: []entities.FieldDefinition{{Key: "keywords"}}}}}
	svc := npcs.NewNPCService(standInRepo{}, standInRepo{}, standInRepo{})
	svc.SetStandInPicker(&npcStandInAdapter{tags: fakeStandInTags{}, types: types})
	svc.SetFieldHider(npcFieldHider{types: types})
	for role, want := range map[int]string{1: "monstrous", 2: "monstrous", 3: "undead"} {
		cards, _, err := svc.ListNPCs(context.Background(), "camp", role, "u1", npcs.NPCListOptions{PerPage: 5, IncludeDmOnlyTags: role == 3})
		if err != nil || len(cards) != 1 {
			t.Fatalf("role %d: %v, %v", role, cards, err)
		}
		if got := cards[0].StandIn.StaticPath; got != "/static/img/standins/"+want+".svg" {
			t.Errorf("role %d: figure %s, want %s", role, got, want)
		}
	}
}
