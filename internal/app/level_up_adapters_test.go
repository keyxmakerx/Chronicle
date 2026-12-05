package app

import (
	"context"
	"reflect"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/changesource"
	"github.com/keyxmakerx/chronicle/internal/plugins/dmscreen"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

type fakeLevelUpEntities struct {
	e       *entities.Entity
	merged  []map[string]any
	source  changesource.Source
}

func (f *fakeLevelUpEntities) GetByID(context.Context, string) (*entities.Entity, error) {
	return f.e, nil
}

func (f *fakeLevelUpEntities) MergeFields(ctx context.Context, _ string, patch map[string]any) error {
	f.merged = append(f.merged, patch)
	f.source, _ = changesource.From(ctx)
	return nil
}

func ownedHero(owner string) *entities.Entity {
	return &entities.Entity{ID: "h1", CampaignID: "c1", Name: "Wren", OwnerUserID: &owner, FieldsData: map[string]any{"level": float64(3)}}
}

func TestLevelUpSheetAdapter(t *testing.T) {
	ctx := context.Background()
	t.Run("hero carries the owner and fields", func(t *testing.T) {
		a := levelUpSheetAdapter{entities: &fakeLevelUpEntities{e: ownedHero("p1")}}
		h, err := a.Hero(ctx, "c1", "h1")
		if err != nil || h == nil || h.OwnerUserID != "p1" || h.Name != "Wren" || h.Fields["level"] != float64(3) {
			t.Fatalf("hero = %+v %v", h, err)
		}
	})
	t.Run("another campaign's page is not found", func(t *testing.T) {
		a := levelUpSheetAdapter{entities: &fakeLevelUpEntities{e: ownedHero("p1")}}
		if h, err := a.Hero(ctx, "c2", "h1"); h != nil || err != nil {
			t.Fatalf("hero = %+v %v", h, err)
		}
	})
	t.Run("unclaimed has no owner", func(t *testing.T) {
		e := ownedHero("p1")
		e.OwnerUserID = nil
		a := levelUpSheetAdapter{entities: &fakeLevelUpEntities{e: e}}
		h, _ := a.Hero(ctx, "c1", "h1")
		if h == nil || h.OwnerUserID != "" {
			t.Fatalf("hero = %+v", h)
		}
	})
	t.Run("apply is one merge as the player", func(t *testing.T) {
		f := &fakeLevelUpEntities{e: ownedHero("p1")}
		a := levelUpSheetAdapter{entities: f}
		patch := map[string]any{"level": 4, "might": float64(3)}
		if err := a.Apply(ctx, "c1", "h1", "p1", patch); err != nil {
			t.Fatal(err)
		}
		if len(f.merged) != 1 || !reflect.DeepEqual(f.merged[0], patch) {
			t.Fatalf("merged = %v", f.merged)
		}
		if f.source.Kind != changesource.KindWeb || f.source.UserID != "p1" {
			t.Errorf("source = %+v", f.source)
		}
	})
	t.Run("apply refuses a page that is no longer theirs", func(t *testing.T) {
		f := &fakeLevelUpEntities{e: ownedHero("p2")}
		a := levelUpSheetAdapter{entities: f}
		if err := a.Apply(ctx, "c1", "h1", "p1", map[string]any{"level": 4}); err == nil || len(f.merged) != 0 {
			t.Fatalf("err = %v merged = %v", err, f.merged)
		}
	})
}

type fakeLevelEntries struct {
	entry *systems.SystemEntry
	asked []string
	actor systems.EntryActor
}

func (f *fakeLevelEntries) FindByName(_ context.Context, _, key, name string, actor systems.EntryActor) (*systems.SystemEntry, error) {
	f.asked = append(f.asked, key+"/"+name)
	f.actor = actor
	return f.entry, nil
}

func classEntry() *systems.SystemEntry {
	return &systems.SystemEntry{Name: "Tempest", Properties: map[string]any{"levels": []any{
		map[string]any{"level": float64(3), "gives": []any{map[string]any{"kind": "feature", "name": "Old", "id": "o1"}}},
		map[string]any{"level": float64(4),
			"gives": []any{
				map[string]any{"id": "g1", "kind": "increase", "stat": "might", "amount": float64(1)},
				map[string]any{"id": "g2", "kind": "feature", "name": "Second Wind", "description": "Heal."},
				map[string]any{"id": "g3", "kind": "ability", "ability": map[string]any{"name": "Thunderhead", "distance": "Ranged 10"}},
			},
			"asks": []any{
				map[string]any{"id": "a1", "kind": "skill", "count": float64(1), "from": []any{"Alchemy", "Lore"}},
				map[string]any{"id": "a2", "kind": "ability", "count": float64(1), "options": []any{
					map[string]any{"name": "Eye of the Gale", "ability": map[string]any{"name": "Eye of the Gale"}},
				}},
			}},
	}}}
}

func TestLevelTableAdapterRow(t *testing.T) {
	ctx := context.Background()
	hero := dmscreen.LevelUpHero{ID: "h1", Fields: map[string]any{"class": "Tempest"}}
	f := &fakeLevelEntries{entry: classEntry()}
	a := levelTableAdapter{entries: f}

	row, err := a.Row(ctx, "c1", hero, "p1", 4)
	if err != nil || row == nil {
		t.Fatalf("row = %+v %v", row, err)
	}
	if !reflect.DeepEqual(f.asked, []string{"class/Tempest"}) || f.actor.UserID != "p1" || f.actor.IsDirector {
		t.Errorf("looked up %v as %+v: the class must be found as the player, never a Director", f.asked, f.actor)
	}
	if len(row.Gives) != 3 || row.Gives[0].Kind != "increase" || row.Gives[0].Stat != "might" || row.Gives[0].Amount != 1 {
		t.Errorf("gives = %+v", row.Gives)
	}
	if row.Gives[2].Name != "Thunderhead" || row.Gives[2].Ability["distance"] != "Ranged 10" {
		t.Errorf("ability give = %+v", row.Gives[2])
	}
	if len(row.Asks) != 2 || row.Asks[0].ID != "a1" || !reflect.DeepEqual(row.Asks[0].From, []string{"Alchemy", "Lore"}) || row.Asks[0].Count != 1 {
		t.Errorf("asks = %+v", row.Asks)
	}
	if o := row.Asks[1].Options; len(o) != 1 || o[0].Name != "Eye of the Gale" || o[0].Ability == nil {
		t.Errorf("options = %+v", o)
	}

	tests := []struct {
		name  string
		hero  dmscreen.LevelUpHero
		entry *systems.SystemEntry
		level int
	}{
		{"no row for the level", hero, classEntry(), 9},
		{"class entry hidden from the player", hero, nil, 4},
		{"printed class with no entry", dmscreen.LevelUpHero{Fields: map[string]any{"class": "Nonesuch"}}, nil, 4},
		{"no class on the sheet", dmscreen.LevelUpHero{Fields: map[string]any{}}, classEntry(), 4},
		{"entry without a table", hero, &systems.SystemEntry{Properties: map[string]any{}}, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := levelTableAdapter{entries: &fakeLevelEntries{entry: tt.entry}}
			row, err := a.Row(ctx, "c1", tt.hero, "p1", tt.level)
			if err != nil || row != nil {
				t.Errorf("row = %+v %v, want none", row, err)
			}
		})
	}
}
