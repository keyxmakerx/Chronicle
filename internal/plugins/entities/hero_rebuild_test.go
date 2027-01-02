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

func TestFixedKinds(t *testing.T) {
	plan := heldPlan()
	fields := []FieldDefinition{{Key: "skills_json", Type: "text"}, {Key: "abilities_json", Type: "text"}}
	if got := fixedKinds(plan, &Entity{}, fields); !reflect.DeepEqual(got, []string{"ability"}) {
		t.Errorf("fixed = %v, want the abilities only", got)
	}
}

// What the creator builds for a hero already in play: amounts stay as play
// left them, names it couldn't show stay, and a trait taken off goes.
func TestHeroBuildAPI_KeepsWhatPlayChanged(t *testing.T) {
	plan := testHeroPlan()
	plan.Steps[1].Rules = nil
	plan.Steps = append(plan.Steps, HeroStep{FieldKey: "kit", Label: "Kit", Multi: true, CountFrom: []HeroCount{{Step: "class", Property: "kits"}},
		Choices: []HeroChoice{{Name: "Panther"}, {Name: "Mountain"}}})
	plan.Steps[1].Choices[0].Properties = map[string]any{"kits": float64(2)}
	plan.Steps[0].Choices[0].Properties["stamina"] = float64(21)
	plan.Steps[0].Choices[1].Properties = map[string]any{"stamina": float64(30)}
	plan.Numbers = &HeroNumbers{Sums: []HeroSum{{Fields: []string{"stamina_max", "stamina_current"}, Parts: []HeroSumPart{{Step: "ancestry", Property: "stamina"}}},
		{Fields: []string{"winded"}, Parts: []HeroSumPart{{Step: "ancestry", Property: "stamina"}}, Half: true}}}
	r := newPracticeRig()
	r.planner.plan = plan
	owner := vPat.id
	low := -100.0
	play := &FieldPlay{Edit: "owner", Kind: playKindCounter, MaxField: "stamina_max", Min: &low}
	fields := func(maxEdit string) []FieldDefinition {
		out := []FieldDefinition{{Key: "stamina_current", Label: "Stamina", Type: "number", Play: play}, {Key: "stamina_max", Label: "Maximum Stamina", Type: "number"}}
		if maxEdit != "" {
			out[1].Play = &FieldPlay{Edit: maxEdit, Kind: playKindCounter}
		}
		for _, k := range []string{"ancestry", "ancestry_choices_json", "class", "kit"} {
			out = append(out, FieldDefinition{Key: k, Type: "text"})
		}
		return out
	}
	human := func(opts ...string) map[string]HeroPick {
		return map[string]HeroPick{"ancestry": {Name: "Human", Options: append([]string{}, opts...)}, "class": {Name: "Conduit"}}
	}
	with := func(p map[string]HeroPick, kit string) map[string]HeroPick { p["kit"] = HeroPick{Name: kit}; return p }
	dwarf := map[string]HeroPick{"ancestry": {Name: "Dwarf"}, "class": {Name: "Conduit"}}
	base := map[string]any{"level": float64(1), "ancestry": "Human", "class": "Conduit", "stamina_current": float64(8), "stamina_max": float64(21)}
	tests := []struct {
		name    string
		had     map[string]any
		picks   map[string]HeroPick
		maxEdit string
		want    map[string]any
		left    []any
	}{
		{"nothing changed", nil, human(), "", map[string]any{}, nil},
		{"below 0 stays", map[string]any{"stamina_current": float64(-5)}, human(), "", map[string]any{}, nil},
		{"never set starts full", map[string]any{"stamina_current": nil}, human(), "", map[string]any{"stamina_current": float64(21)}, nil},
		{"a maximum the player can't write holds the amount", nil, dwarf, "", map[string]any{"ancestry": "Dwarf"}, []any{"stamina_max"}},
		{"a new maximum keeps the damage taken", nil, dwarf, "owner", map[string]any{"ancestry": "Dwarf", "stamina_max": float64(30), "stamina_current": float64(17)}, nil},
		{"a maximum raised by hand is no change of theirs", map[string]any{"stamina_max": float64(25)}, human(), "", map[string]any{}, nil},
		{"a kit the list lacks stays", map[string]any{"kit": "Homemade, Panther"}, with(human(), "Panther"), "", map[string]any{}, nil},
		{"and stays beside a new one", map[string]any{"kit": "Panther, Homemade"}, with(human(), "Mountain"), "", map[string]any{"kit": "Mountain, Homemade"}, nil},
		{"a trait is taken off", map[string]any{"ancestry_choices_json": `["Tough","Quick"]`}, human("Quick"), "", map[string]any{"ancestry_choices_json": `["Quick"]`}, nil},
		{"the last trait too", map[string]any{"ancestry_choices_json": `["Tough"]`}, human(), "", map[string]any{"ancestry_choices_json": `[]`}, nil},
		{"the same traits in another order", map[string]any{"ancestry_choices_json": `["Tough", "Quick"]`}, human("Quick", "tough"), "", map[string]any{}, nil},
		{"a trait the entry lacks is not lost", map[string]any{"ancestry_choices_json": `["Wings","Tough"]`}, human("Tough"), "", map[string]any{}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			hero := &Entity{ID: "e1", CampaignID: "camp-1", EntityTypeID: practiceChar, OwnerUserID: &owner, FieldsData: map[string]any{}}
			for _, m := range []map[string]any{base, tc.had} {
				for k, v := range m {
					hero.FieldsData[k] = v
				}
			}
			r.h.service = ownHeroSvc{heroSvc: r.svc, hero: hero, kind: EntityType{ID: practiceChar, Fields: fields(tc.maxEdit)}}
			// The page sends an empty list when the last trait is taken off.
			picks := map[string]any{}
			for k, p := range tc.picks {
				picks[k] = map[string]any{"name": p.Name, "options": p.Options}
			}
			rec, err := r.call(t, vPat, http.MethodPost, "/campaigns/camp-1/entities/e1/hero-build", map[string]any{"picks": picks}, "",
				func(h *Handler, c *echo.Context) error { return h.HeroBuildAPI(c) })
			if err != nil {
				t.Fatal(err)
			}
			var out map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(out["patch"], tc.want) {
				t.Errorf("patch = %v, want %v", out["patch"], tc.want)
			}
			if left, _ := out["left"].([]any); len(left) != len(tc.left) || len(left) > 0 && !reflect.DeepEqual(left, tc.left) {
				t.Errorf("left = %v, want %v", left, tc.left)
			}
			// The sheet drawn while choosing is the hero after that save.
			rec, err = r.call(t, vPat, http.MethodPost, "/campaigns/camp-1/characters/new/preview?hero=e1", map[string]any{"picks": picks}, "",
				func(h *Handler, c *echo.Context) error { return h.HeroPreviewAPI(c) })
			if err != nil {
				t.Fatal(err)
			}
			var pre struct{ Fields map[string]any }
			if err := json.Unmarshal(rec.Body.Bytes(), &pre); err != nil {
				t.Fatal(err)
			}
			after := map[string]any{}
			for _, m := range []map[string]any{hero.FieldsData, tc.want} {
				for k, v := range m {
					after[k] = v
				}
			}
			if !reflect.DeepEqual(pre.Fields, after) {
				t.Errorf("preview = %v, want %v", pre.Fields, after)
			}
		})
	}
}
