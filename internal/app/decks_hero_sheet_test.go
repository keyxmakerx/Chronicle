package app

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/decks"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// stubEntities serves one hero page and its category and records what is merged.
type stubEntities struct {
	entities.EntityService
	hero  *entities.Entity
	types []entities.EntityType
	// What ApplyPlayEffects and UndoPlayEffects were called with, and what the
	// first answers.
	campaign, entity string
	sent             []entities.PlayEffect
	undone           []entities.PlayEffectResult
	planned          []entities.PlayEffectResult
	err              error
}

func (s *stubEntities) GetByID(_ context.Context, id string) (*entities.Entity, error) {
	if s.hero != nil && s.hero.ID == id {
		return s.hero, nil
	}
	return nil, nil
}

func (s *stubEntities) GetEntityTypeByID(_ context.Context, id int) (*entities.EntityType, error) {
	for i := range s.types {
		if s.types[i].ID == id {
			return &s.types[i], nil
		}
	}
	return nil, nil
}

func (s *stubEntities) GetEntityTypes(context.Context, string) ([]entities.EntityType, error) {
	return s.types, nil
}

func (s *stubEntities) ApplyPlayEffects(_ context.Context, campaignID, entityID string, effects []entities.PlayEffect) ([]entities.PlayEffectResult, error) {
	s.campaign, s.entity, s.sent = campaignID, entityID, effects
	return s.planned, s.err
}

func (s *stubEntities) UndoPlayEffects(_ context.Context, _, _ string, done []entities.PlayEffectResult) ([]entities.PlayEffectResult, error) {
	s.undone = done
	return nil, s.err
}

func sheetFixture() (*decksHeroSheet, *stubEntities) {
	zero := 0.0
	yes := true
	stub := &stubEntities{
		hero: &entities.Entity{ID: "h1", CampaignID: "c1", EntityTypeID: 7, FieldsData: map[string]any{
			"stamina_current": float64(10), "stamina_max": float64(18), "notes": "keep me", "conditions_json": `["dazed"]`}},
		types: []entities.EntityType{
			{ID: 7, Slug: "hero", Claimable: &yes, Fields: []entities.FieldDefinition{
				{Key: "stamina_current", Label: "Current Stamina", Play: &entities.FieldPlay{Edit: "owner", Kind: "counter", MaxField: "stamina_max"}},
				{Key: "stamina_max", Label: "Max Stamina"},
				{Key: "surges", Label: "Surges", Play: &entities.FieldPlay{Edit: "owner", Kind: "counter", Min: &zero}},
				{Key: "doom", Label: "Doom", GMOnly: true, Play: &entities.FieldPlay{Edit: "owner", Kind: "counter"}},
				{Key: "conditions_json", Label: "Conditions", Play: &entities.FieldPlay{Edit: "owner", Kind: "conditions", Options: []string{"prone", "dazed"}}},
			}},
			{ID: 8, Slug: "location", Fields: []entities.FieldDefinition{{Key: "surges", Play: &entities.FieldPlay{Edit: "owner", Kind: "counter"}}}},
		},
	}
	return &decksHeroSheet{svc: stub}, stub
}

func TestDecksHeroSheetPlayFields(t *testing.T) {
	a, _ := sheetFixture()
	got, err := a.PlayFields(context.Background(), "c1")
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]decks.PlayField{}
	for _, f := range got {
		keys[f.Key] = f
	}
	for _, k := range []string{"stamina_current", "surges", "conditions_json"} {
		if _, ok := keys[k]; !ok {
			t.Errorf("%s is not offered: %v", k, keys)
		}
	}
	for _, k := range []string{"doom", "stamina_max"} {
		if _, ok := keys[k]; ok {
			t.Errorf("%s is offered but a card may not change it", k)
		}
	}
	if f := keys["conditions_json"]; f.Kind != "conditions" || !reflect.DeepEqual(f.Options, []string{"prone", "dazed"}) {
		t.Errorf("conditions field = %+v", f)
	}
}

// The adapter hands the entities service the effects as the card names them and
// gives back what it did; the bounds and refusals are the service's, tested in
// entities and against a real database in the integration test.
func TestDecksHeroSheetApplyAndUndo(t *testing.T) {
	a, stub := sheetFixture()
	ctx := context.Background()
	stub.planned = []entities.PlayEffectResult{
		{Kind: "number", Field: "stamina_current", Label: "Current Stamina", From: 10.5, To: 18},
		{Kind: "condition", Field: "conditions_json", Label: "Conditions", Condition: "prone", Already: true},
	}
	applied, err := a.Apply(ctx, "c1", "h1", []decks.Effect{
		{Kind: "number", Field: "stamina_current", By: 20},
		{Kind: "condition", Field: "conditions_json", Value: "prone"},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantSent := []entities.PlayEffect{
		{Kind: "number", Field: "stamina_current", By: 20},
		{Kind: "condition", Field: "conditions_json", Value: "prone"},
	}
	if stub.campaign != "c1" || stub.entity != "h1" || !reflect.DeepEqual(stub.sent, wantSent) {
		t.Errorf("sent %q %q %+v", stub.campaign, stub.entity, stub.sent)
	}
	want := []decks.Applied{
		{Kind: "number", Field: "stamina_current", Label: "Current Stamina", From: 10.5, To: 18},
		{Kind: "condition", Field: "conditions_json", Label: "Conditions", Condition: "prone", Already: true},
	}
	if !reflect.DeepEqual(applied, want) {
		t.Errorf("applied = %+v, want %+v", applied, want)
	}
	if _, err := a.Undo(ctx, "c1", "h1", applied); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(stub.undone, stub.planned) {
		t.Errorf("undo was handed %+v, want what the apply reported %+v", stub.undone, stub.planned)
	}
	t.Run("the service's refusal passes through untouched", func(t *testing.T) {
		stub.err = apperror.NewConflict("gone")
		_, err := a.Apply(ctx, "c1", "h1", nil)
		if !errors.Is(err, stub.err) {
			t.Errorf("err = %v, want the service's own", err)
		}
	})
}
