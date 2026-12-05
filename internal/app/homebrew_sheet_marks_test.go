package app

import (
	"encoding/json"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// A change names the fields it moved so the sheet can mark each number. A number
// is marked by what it really moved (the sheet clamps), a number held at its
// bound moved nothing and is not marked, and a condition already on is not marked.
func TestSheetChangeMarksNameWhatReallyMoved(t *testing.T) {
	raw, err := json.Marshal(sheetUndo{Hero: "h1", Results: []sheetUndoResult{
		{Kind: entities.PlayEffectNumber, Field: "stamina", Label: "Stamina", From: 20, To: 22},
		{Kind: entities.PlayEffectNumber, Field: "focus", Label: "Focus", From: 3, To: 3},
		{Kind: entities.PlayEffectNumber, Field: "recoveries", Label: "Recoveries", From: 4, To: 3},
		{Kind: entities.PlayEffectCondition, Field: "conditions", Label: "Conditions", Condition: "dazed"},
		{Kind: entities.PlayEffectCondition, Field: "conditions", Label: "Conditions", Condition: "prone", Already: true},
	}})
	if err != nil {
		t.Fatal(err)
	}
	got := (&sheetChange{}).marks(raw)
	if len(got) != 3 {
		t.Fatalf("marks = %+v, want stamina, recoveries and the dazed condition", got)
	}
	if got[0].Field != "stamina" || got[0].By != 2 || got[0].Label != "Stamina" {
		t.Errorf("clamped number = %+v, want +2 (what moved, not what was asked)", got[0])
	}
	if got[1].Field != "recoveries" || got[1].By != -1 {
		t.Errorf("loss = %+v, want -1", got[1])
	}
	if got[2].Field != "conditions" || got[2].Condition != "dazed" || got[2].By != 0 {
		t.Errorf("condition = %+v", got[2])
	}
	if (&sheetChange{}).marks(json.RawMessage(`not json`)) != nil {
		t.Error("data that cannot be read marks nothing")
	}
}
