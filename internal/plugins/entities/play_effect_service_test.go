package entities

import (
	"context"
	"net/http"
	"reflect"
	"testing"
)

type playObserver struct{ calls int }

func (o *playObserver) FieldsChanged(_ context.Context, _ *Entity, _, _ map[string]any) error {
	o.calls++
	return nil
}

// lockedRepo hands the merge the stored fields, as the real repository does
// under its row lock, while FindByID serves an older read.
type lockedRepo struct {
	*mockEntityRepo
	stored *map[string]any
}

func (r *lockedRepo) MergeFieldsData(_ context.Context, _ string, merge FieldsMergeFunc) (map[string]any, map[string]any, error) {
	before := *r.stored
	next, _, err := merge(before)
	if err != nil {
		return nil, nil, err
	}
	*r.stored = next
	return before, next, nil
}

func playService(stored *map[string]any, campaign string, typ *EntityType) (*entityService, *playObserver) {
	stale := &Entity{ID: "h", CampaignID: campaign, EntityTypeID: 7, FieldsData: map[string]any{"stamina_current": float64(10)}}
	repo := &lockedRepo{stored: stored, mockEntityRepo: &mockEntityRepo{
		findByIDFn: func(context.Context, string) (*Entity, error) { e := *stale; return &e, nil },
	}}
	types := &mockEntityTypeRepo{findByIDFn: func(context.Context, int) (*EntityType, error) { return typ, nil }}
	svc := NewEntityService(repo, types, &mockPermissionRepo{}).(*entityService)
	obs := &playObserver{}
	svc.SetFieldChangeObserver(obs)
	return svc, obs
}

func playHeroType() *EntityType {
	yes := true
	return &EntityType{ID: 7, Slug: "character", Claimable: &yes, Fields: effectDefs()}
}

// The plan runs on the fields as locked, not on the earlier read, so a second
// card lands on top of the first rather than over it.
func TestApplyPlayEffectsPlansAgainstTheLockedFields(t *testing.T) {
	stored := map[string]any{"stamina_current": float64(7), "stamina_max": "20"}
	svc, obs := playService(&stored, "c1", playHeroType())
	res, err := svc.ApplyPlayEffects(context.Background(), "c1", "h", []PlayEffect{{Kind: "number", Field: "stamina_current", By: -2}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 || res[0].From != 7 || res[0].To != 5 {
		t.Fatalf("result = %+v, want 7 -> 5", res)
	}
	if stored["stamina_current"] != float64(5) || stored["stamina_max"] != "20" {
		t.Errorf("stored = %v, want stamina 5 and the rest untouched", stored)
	}
	if obs.calls != 1 {
		t.Errorf("observer told %d times, want once", obs.calls)
	}

	undone, err := svc.UndoPlayEffects(context.Background(), "c1", "h", res)
	if err != nil || len(undone) != 1 || stored["stamina_current"] != float64(7) {
		t.Fatalf("undo = %+v, %v, stored %v, want back to 7", undone, err, stored)
	}
}

// A page a card cannot reach is a 409 with a plain sentence, never a 500.
func TestApplyPlayEffectsRefusesAnUnreachableHero(t *testing.T) {
	yes := false
	cases := []struct {
		name     string
		campaign string
		typ      *EntityType
	}{
		{"another campaign", "other", playHeroType()},
		{"not a character", "c1", &EntityType{ID: 7, Slug: "location", Claimable: &yes, Fields: effectDefs()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stored := map[string]any{}
			svc, obs := playService(&stored, tc.campaign, tc.typ)
			_, err := svc.ApplyPlayEffects(context.Background(), "c1", "h", []PlayEffect{{Kind: "number", Field: "victories", By: 1}})
			assertAppError(t, err, http.StatusConflict)
			if !reflect.DeepEqual(stored, map[string]any{}) || obs.calls != 0 {
				t.Errorf("wrote %v, observer %d, want nothing", stored, obs.calls)
			}
		})
	}
	t.Run("trashed", func(t *testing.T) {
		svc := NewEntityService(&mockEntityRepo{}, &mockEntityTypeRepo{}, &mockPermissionRepo{})
		_, err := svc.ApplyPlayEffects(context.Background(), "c1", "h", nil)
		assertAppError(t, err, http.StatusConflict)
	})
}

// A card the sheet refuses is a 400 and nothing is written; the locked value,
// not the earlier read, is what is judged.
func TestApplyPlayEffectsRefusalWritesNothing(t *testing.T) {
	stored := map[string]any{"stamina_current": "abc"}
	svc, obs := playService(&stored, "c1", playHeroType())
	_, err := svc.ApplyPlayEffects(context.Background(), "c1", "h", []PlayEffect{{Kind: "number", Field: "stamina_current", By: 1}})
	assertAppError(t, err, http.StatusBadRequest)
	if stored["stamina_current"] != "abc" || obs.calls != 0 {
		t.Errorf("stored %v observer %d, want untouched", stored, obs.calls)
	}
}
