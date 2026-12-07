package records

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

type fakeCompanions map[string]string

func (f fakeCompanions) CompanionLinks(context.Context, string) (map[string]string, error) {
	return f, nil
}

// A page says whose companion it is, or which companions it has, naming a
// page on the other end only when the reader can see it.
func TestLookups_PageCompanions(t *testing.T) {
	tyne := page("tyne", "Tyne", "Character", false)
	wolf := page("wolf", "Grey Wolf", "Creature", false)
	shade := page("shade", "Shade", "Creature", true)
	l := world()
	l.Pages = &fakePages{all: []entities.Entity{tyne, wolf, shade}}
	l.Companions = fakeCompanions{"wolf": "tyne", "shade": "tyne"}

	tests := []struct {
		name, page string
		a          Actor
		want, not  []string
	}{
		{"a companion names its hero", "Grey Wolf", player, []string{"Companion of: Tyne"}, []string{"Companions:"}},
		{"a hero lists its companions to the Director", "Tyne", owner, []string{"Companions: Grey Wolf, Shade"}, nil},
		{"a hidden companion is left out for a player", "Tyne", player, []string{"Companions: Grey Wolf"}, []string{"Shade"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ans := l.Answer(context.Background(), camp, tt.a, []Record{lookup("page", map[string]any{"name": tt.page})})
			if ans[0].Error != "" {
				t.Fatalf("error = %q", ans[0].Error)
			}
			for _, w := range tt.want {
				if !strings.Contains(ans[0].Text, w) {
					t.Errorf("answer lacks %q:\n%s", w, ans[0].Text)
				}
			}
			for _, w := range tt.not {
				if strings.Contains(ans[0].Text, w) {
					t.Errorf("answer leaks %q:\n%s", w, ans[0].Text)
				}
			}
		})
	}
}
