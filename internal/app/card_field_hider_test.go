package app

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/armory"
	"github.com/keyxmakerx/chronicle/internal/plugins/crafting"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/npcs"
	"github.com/keyxmakerx/chronicle/internal/plugins/rolls"
)

// A card keeps the fields its page shows this reader: a GM-only one, one the
// page hides or adds as GM-only, and someone else's owner-only one all go.
func TestCardFieldHiders(t *testing.T) {
	people := entities.EntityType{ID: 1, Fields: []entities.FieldDefinition{{Key: "race"}, {Key: "class", GMOnly: true}, {Key: "past", OwnerOnly: true}}}
	mine := "u"
	all := func() map[string]any {
		return map[string]any{"race": "Elf", "class": "Spy", "past": "Exile", "true_name": "Vane"}
	}
	for _, tt := range []struct {
		name string
		card npcs.NPCCard
		want string
	}{
		{"a stranger's page", npcs.NPCCard{TypeID: 1}, "race true_name"},
		{"the reader's own page", npcs.NPCCard{TypeID: 1, OwnerUserID: &mine}, "past race true_name"},
		{"a field hidden on this page", npcs.NPCCard{TypeID: 1, OverridesRaw: []byte(`{"hidden":["race"]}`)}, "true_name"},
		{"a GM-only field added to this page", npcs.NPCCard{TypeID: 1, OverridesRaw: []byte(`{"added":[{"key":"true_name","gm_only":true}]}`)}, "race"},
		{"unreadable overrides", npcs.NPCCard{TypeID: 1, OverridesRaw: []byte(`{`)}, ""},
		{"an unknown category", npcs.NPCCard{TypeID: 9}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.card.Fields = all()
			cards := []npcs.NPCCard{tt.card}
			if err := (npcFieldHider{types: fakeStandInTypes{people}}).HideFields(context.Background(), "camp", cards, "u"); err != nil {
				t.Fatal(err)
			}
			items := []armory.ItemCard{{TypeID: tt.card.TypeID, OwnerUserID: tt.card.OwnerUserID, OverridesRaw: tt.card.OverridesRaw, Fields: all()}}
			if err := (armoryFieldHider{types: fakeStandInTypes{people}}).HideFields(context.Background(), "camp", items, "u"); err != nil {
				t.Fatal(err)
			}
			for card, fields := range map[string]map[string]any{"character": cards[0].Fields, "item": items[0].Fields} {
				if got := strings.Join(slices.Sorted(maps.Keys(fields)), " "); got != tt.want {
					t.Errorf("%s card left %q, want %q", card, got, tt.want)
				}
			}
		})
	}
}

type logSpy struct {
	rolls.Service
	in rolls.LogInput
}

func (l *logSpy) Log(_ context.Context, _ string, in rolls.LogInput) error {
	l.in = in
	return nil
}

type pagesSeen map[string]bool

func (p pagesSeen) FilterViewableEntityIDs(context.Context, string, []string, int, string) (map[string]bool, error) {
	return p, nil
}

// Everyone at the table reads the roll log, so a hero hidden from players is
// not named by their crafting.
func TestCraftingRollLog_HiddenHero(t *testing.T) {
	for _, tt := range []struct {
		seen pagesSeen
		want string
	}{{pagesSeen{"h": true}, "Vane"}, {nil, "A hero"}} {
		spy := &logSpy{}
		(&craftingRollLog{svc: spy, pages: tt.seen}).ProjectRolled(context.Background(), "camp", crafting.Viewer{}, crafting.ProjectRoll{HeroID: "h", Hero: "Vane", Recipe: "Rope"})
		if spy.in.RollerName != tt.want || spy.in.From != "Crafting, "+tt.want+"’s projects" {
			t.Errorf("logged %q from %q, want %q", spy.in.RollerName, spy.in.From, tt.want)
		}
	}
}

// keepingTypes is a category whose layout keeps everything on these pages.
type keepingTypes struct {
	fakeStandInTypes
	kept map[string]bool
}

func (k keepingTypes) KeptFromPlayers(context.Context, string, ...*entities.Entity) map[string]bool {
	return k.kept
}

// A gallery card shows no field and no picture its page keeps for the
// Director's team, except to the player who claimed the page.
func TestCardFieldHiders_KeptParts(t *testing.T) {
	types := keepingTypes{fakeStandInTypes{{ID: 1, Fields: []entities.FieldDefinition{{Key: "race"}}}}, map[string]bool{"kept": true, "mine": true}}
	me, picture := "u", "pic"
	want := map[string]bool{"kept": false, "mine": true, "open": true}
	var people []npcs.NPCCard
	var items []armory.ItemCard
	for id := range want {
		var owner *string
		if id == "mine" {
			owner = &me
		}
		people = append(people, npcs.NPCCard{ID: id, TypeID: 1, OwnerUserID: owner, ImagePath: &picture, Fields: map[string]any{"race": "Elf"}})
		items = append(items, armory.ItemCard{ID: id, TypeID: 1, OwnerUserID: owner, ImagePath: &picture, Fields: map[string]any{"race": "Elf"}})
	}
	if err := (npcFieldHider{types: types}).HideFields(context.Background(), "camp", people, "u"); err != nil {
		t.Fatal(err)
	}
	if err := (armoryFieldHider{types: types}).HideFields(context.Background(), "camp", items, "u"); err != nil {
		t.Fatal(err)
	}
	for i := range people {
		p, it := people[i], items[i]
		if (p.Fields["race"] != nil) != want[p.ID] || (p.ImagePath != nil) != want[p.ID] {
			t.Errorf("character %s: %+v", p.ID, p)
		}
		if (it.Fields["race"] != nil) != want[it.ID] || (it.ImagePath != nil) != want[it.ID] {
			t.Errorf("item %s: %+v", it.ID, it)
		}
	}
}
