package entities

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
)

// A preview answers the fields a half-made hero has, and keeps nothing.
func TestHeroPreviewAPI_Practice(t *testing.T) {
	r := newPracticeRig()
	first := testHeroPlan().Steps[0]
	picks := map[string]HeroPick{first.FieldKey: {Name: first.Choices[0].Name}}
	rec, err := r.call(t, vPat, http.MethodPost, "/campaigns/camp-1/characters/new/preview?practice=1", HeroRequest{Picks: picks}, "",
		func(h *Handler, c *echo.Context) error { return h.HeroPreviewAPI(c) })
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Fields map[string]any `json:"fields"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Fields[first.FieldKey] != first.Choices[0].Name {
		t.Errorf("fields = %v, want the picked %s", got.Fields, first.FieldKey)
	}
	if len(r.svc.created) != 0 || len(r.repo.rows) != 0 {
		t.Error("a preview must write nothing")
	}
	if rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Error("a preview must not be cached")
	}
}

func TestHeroPreviewAPI_ScribesAndStrangersCantPractice(t *testing.T) {
	r := newPracticeRig()
	_, err := r.call(t, vScribe, http.MethodPost, "/campaigns/camp-1/characters/new/preview?practice=1", HeroRequest{}, "",
		func(h *Handler, c *echo.Context) error { return h.HeroPreviewAPI(c) })
	if err == nil {
		t.Error("only a player who may make a practice hero may preview one")
	}
}

func heldPlan() *HeroPlan {
	p := grantPlan()
	p.Steps[0].Grants.Fields = map[string]string{"ability": "abilities_json"}
	return p
}

func TestHeroHeldReadsNamesAndObjects(t *testing.T) {
	data := map[string]any{"skills_json": `["vLead","vBrag"]`, "abilities_json": `[{"name":"Mark"},"Strike"]`}
	got := heroHeld(heldPlan(), data, nil)
	want := map[string][]string{"skill": {"vLead", "vBrag"}, "ability": {"Mark", "Strike"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("held = %v, want %v", got, want)
	}
	if got := heroHeld(heldPlan(), data, map[string]bool{"skills_json": true}); got["skill"] != nil {
		t.Error("a hidden list must not reach the page")
	}
}

func TestTakeOffHero(t *testing.T) {
	had := map[string]any{"skills_json": `["vLead","vBrag"]`, "abilities_json": `[{"name":"Mark","cost":3},"Strike"]`, "notes": `["Mark"]`}
	got := takeOffHero(heldPlan(), had, map[string][]string{"ability": {"mark"}, "skill": {"nobody"}})
	if got["abilities_json"] != `["Strike"]` {
		t.Errorf("abilities = %v", got["abilities_json"])
	}
	if got["skills_json"] != had["skills_json"] || got["notes"] != had["notes"] {
		t.Error("only the named kind's own list may change")
	}
	if had["abilities_json"] == got["abilities_json"] {
		t.Error("the hero's own fields must not be changed in place")
	}
}

// The mark changes with what the creator edits and not with play.
func TestHeroSeen(t *testing.T) {
	plan, et := heldPlan(), &EntityType{}
	e := &Entity{FieldsData: map[string]any{"class": "Tactician", "skills_json": `["vLead"]`, "stamina_current": 20}, UpdatedAt: time.Now()}
	was := heroSeen(plan, et, e, nil)
	e.FieldsData["stamina_current"] = 3
	if heroSeen(plan, et, e, nil) != was {
		t.Error("play must not read as a change to the build")
	}
	e.FieldsData["class"] = "Censor"
	if heroSeen(plan, et, e, nil) == was {
		t.Error("another class must read as a change")
	}
}
