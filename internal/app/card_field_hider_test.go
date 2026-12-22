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
