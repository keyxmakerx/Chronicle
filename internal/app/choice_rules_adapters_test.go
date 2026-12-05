package app

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/changesource"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// fakeChoiceEntities records the change source each field write carries.
type fakeChoiceEntities struct {
	e       *entities.Entity
	sources []changesource.Source
}

func (f *fakeChoiceEntities) GetByID(context.Context, string) (*entities.Entity, error) {
	return f.e, nil
}
func (f *fakeChoiceEntities) ListRoster(context.Context, string, []int, int, string) ([]entities.Entity, error) {
	return nil, nil
}
func (f *fakeChoiceEntities) MergeFields(ctx context.Context, _ string, _ map[string]any) error {
	src, _ := changesource.From(ctx)
	f.sources = append(f.sources, src)
	return nil
}

// A Director's Allow is their own web write, so sheet history names them and
// never folds two Allows into one row.
func TestChoiceHeroesAdapter_SetFieldIsTheDirectorsOwn(t *testing.T) {
	owner := "player1"
	fake := &fakeChoiceEntities{e: &entities.Entity{ID: "e1", CampaignID: "c1", OwnerUserID: &owner, FieldsData: map[string]any{}}}
	a := choiceHeroesAdapter{entities: fake}
	ok, err := a.SetField(context.Background(), "c1", "e1", owner, "dm1", "ancestry", "Elf", false)
	if err != nil || !ok {
		t.Fatalf("SetField = %v, %v", ok, err)
	}
	if len(fake.sources) != 1 || fake.sources[0].Kind != changesource.KindWeb || fake.sources[0].UserID != "dm1" {
		t.Errorf("source = %+v, want the Director's web write", fake.sources)
	}
}
