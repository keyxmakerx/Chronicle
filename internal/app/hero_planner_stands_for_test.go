package app

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/systems"
)

// The creator finds a system's suggestion by its printed name, so a renamed
// campaign version has to say which entry it replaces.
func TestHeroChoices_StandsFor(t *testing.T) {
	got := heroChoices(context.Background(), []systems.Choice{
		{Key: "7", Name: "Ash Cat", Source: systems.ChoiceSourceCampaign, StandsForName: "Panther"},
		{Key: "8", Name: "Lantern Pole", Source: systems.ChoiceSourceCampaign},
	})
	if len(got) != 2 || got[0].StandsFor != "Panther" || got[1].StandsFor != "" {
		t.Errorf("stands for: %+v", got)
	}
}
