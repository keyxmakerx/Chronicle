package worldturn

import "testing"

func TestChangedElsewhere(t *testing.T) {
	step := func(body, news string) Step { return Step{Keep: true, Body: body, News: news} }
	was := StepWas{Keep: true, Body: "Bribe the guard", News: "The gate stands open."}
	drawn := step(was.Body, was.News)
	tests := []struct {
		name         string
		stored, sent Step
		want         bool
	}{
		{"nothing changed", drawn, drawn, false},
		{"this card's own change, not saved yet", drawn, step(was.Body, "The gate fell."), false},
		{"both cards say the same", step(was.Body, "The gate fell."), step(was.Body, "The gate fell."), false},
		{"another card's news", step(was.Body, "The gate fell."), drawn, true},
		{"another card's move", step("Burn the gate", was.News), drawn, true},
		{"another card skipped it", Step{Body: was.Body, News: was.News}, drawn, true},
		{"both changed the same line", step(was.Body, "The gate fell."), step(was.Body, "The gate burns."), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := changedElsewhere(tt.stored, tt.sent, was); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
