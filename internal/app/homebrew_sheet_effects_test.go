package app

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/decks"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/homebrew"
)

// sheetTypes serves one character category with a number and a conditions
// field, the part of the entities service the step's check reads.
type sheetTypes struct{ sheetChangeEntities }

func (sheetTypes) GetEntityTypes(context.Context, string) ([]entities.EntityType, error) {
	var fields []entities.FieldDefinition
	err := json.Unmarshal([]byte(`[
	 {"key":"stamina","label":"Stamina","type":"number","play":{"edit":"owner","kind":"counter"}},
	 {"key":"conds","label":"Conditions","type":"text","play":{"edit":"owner","kind":"conditions","options":["dazed","prone"]}}]`), &fields)
	if err != nil {
		panic(err)
	}
	return []entities.EntityType{{Slug: "character", Fields: fields}}, nil
}

// A card's effects are one step: a single effect keeps the plain form a
// Director can edit in the Workshop, several are a list, and both read back as
// the same effects.
func TestCardEffectsAreOneStepAndReadBack(t *testing.T) {
	num := decks.Effect{Kind: decks.EffectNumber, Field: "stamina", By: 5}
	cond := decks.Effect{Kind: decks.EffectCondition, Field: "conds", Value: "dazed"}
	tests := []struct {
		name string
		in   []decks.Effect
		args string
	}{
		{"one number", []decks.Effect{num}, `{"field":"stamina","by":5}`},
		{"one condition", []decks.Effect{cond}, `{"field":"conds","condition":"dazed"}`},
		{"several", []decks.Effect{num, cond}, `{"effects":[{"field":"stamina","by":5},{"field":"conds","condition":"dazed"}]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			step, err := stepOf(tt.in)
			if err != nil || step.Action != sheetChangeAction || string(step.Args) != tt.args {
				t.Fatalf("step %s %s err %v", step.Action, step.Args, err)
			}
			if got := effectsOf(step); !reflect.DeepEqual(got, tt.in) {
				t.Errorf("read back %+v, want %+v", got, tt.in)
			}
		})
	}
	if got := effectsOf(homebrew.Do{Action: "tracker.add", Args: json.RawMessage(`{}`)}); got != nil {
		t.Errorf("another action's step is not an effect: %+v", got)
	}
}

func TestSheetChangeCheckTakesASingleChangeOrAList(t *testing.T) {
	s := &sheetChange{svc: sheetTypes{}}
	tests := []struct {
		name string
		args string
		want string // canonical args; "" for a refusal
	}{
		{"single", `{"field":"Stamina","by":3}`, `{"field":"stamina","by":3}`},
		{"a list", `{"effects":[{"field":"Stamina","by":3},{"field":"conds","condition":"dazed"}]}`,
			`{"effects":[{"field":"stamina","by":3},{"field":"conds","condition":"dazed"}]}`},
		{"both forms", `{"field":"stamina","by":3,"effects":[{"field":"stamina","by":1}]}`, ""},
		{"a bad effect in the list", `{"effects":[{"field":"stamina","by":3},{"field":"conds","condition":"gone"}]}`, ""},
		{"a field the sheet lacks", `{"effects":[{"field":"nope","by":3}]}`, ""},
		{"a zero amount", `{"effects":[{"field":"stamina","by":0}]}`, ""},
		{"too many", `{"effects":[` + repeat(`{"field":"stamina","by":1},`, sheetChangeMaxEffects) + `{"field":"stamina","by":1}]}`, ""},
		{"nothing", `{}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.check(context.Background(), "c1", json.RawMessage(tt.args))
			if tt.want == "" {
				if err == nil {
					t.Fatalf("accepted %s", got)
				}
				return
			}
			if err != nil || string(got) != tt.want {
				t.Fatalf("got %s err %v, want %s", got, err, tt.want)
			}
		})
	}
}

func repeat(s string, n int) string {
	out := ""
	for i := 0; i < n; i++ {
		out += s
	}
	return out
}
