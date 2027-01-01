package entities

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"github.com/labstack/echo/v5"
)

// ownHeroSvc is a campaign with one hero, of vPat's.
type ownHeroSvc struct {
	*heroSvc
	hero *Entity
	kind EntityType
}

func (s ownHeroSvc) GetByID(context.Context, string) (*Entity, error) { return s.hero, nil }
func (s ownHeroSvc) GetEntityTypeByID(context.Context, int) (*EntityType, error) {
	return &s.kind, nil
}
func (s ownHeroSvc) GetEntityTypes(context.Context, string) ([]EntityType, error) {
	return []EntityType{s.kind}, nil
}

// Saving an opened hero: a change made elsewhere since is asked about first,
// what the player took off is emptied, and a name only play gave it stays.
func TestHeroBuildAPI_ChangedAndDropped(t *testing.T) {
	r := newPracticeRig()
	plan := testHeroPlan()
	plan.Steps = append(plan.Steps[:1], HeroStep{FieldKey: "career", Label: "Career", Choices: []HeroChoice{{Name: "Sailor"}}})
	r.planner.plan = plan
	owner := vPat.id
	hero := &Entity{ID: "e1", CampaignID: "camp-1", EntityTypeID: practiceChar, OwnerUserID: &owner,
		FieldsData: map[string]any{"ancestry": "Human", "career": "Sailor", "stamina_current": float64(9)}}
	kind := EntityType{ID: practiceChar, Fields: []FieldDefinition{{Key: "ancestry", Type: "text"}, {Key: "career", Type: "text"}, {Key: "class", Type: "text"}}}
	r.h.service = ownHeroSvc{heroSvc: r.svc, hero: hero, kind: kind}
	save := func(req HeroRequest) map[string]any {
		t.Helper()
		rec, err := r.call(t, vPat, http.MethodPost, "/campaigns/camp-1/entities/e1/hero-build", req, "",
			func(h *Handler, c *echo.Context) error { return h.HeroBuildAPI(c) })
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	req := HeroRequest{Picks: map[string]HeroPick{"ancestry": {Name: "Dwarf"}}, Dropped: map[string][]string{"step": {"career", "stamina_current"}}, Seen: "older"}
	if got := save(req); got["changed"] != true || got["patch"] != nil {
		t.Fatalf("a hero changed elsewhere gave %v", got)
	}
	want := map[string]any{"ancestry": "Dwarf", "career": ""}
	req.Anyway = true
	if got := save(req); !reflect.DeepEqual(got["patch"], want) {
		t.Errorf("saved over: %v, want %v", got, want)
	}
	req.Anyway, req.Seen = false, heroSeen(plan, &kind, hero, nil)
	if got := save(req); !reflect.DeepEqual(got["patch"], want) {
		t.Errorf("unchanged since: %v, want %v", got, want)
	}
	req.Dropped = nil
	if got := save(req); !reflect.DeepEqual(got["patch"], map[string]any{"ancestry": "Dwarf"}) {
		t.Errorf("a pick that is only missing must stay: %v", got)
	}
	if hero.FieldsData["career"] != "Sailor" {
		t.Error("the answer must not write the hero")
	}
}
