package app

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/addons"
	"github.com/keyxmakerx/chronicle/internal/plugins/armory"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
)

type offAddons struct{ addons.AddonService }

func (offAddons) IsEnabledForCampaign(context.Context, string, string) (bool, error) {
	return false, nil
}

type spyHeroLines struct {
	sessions.HeroLines
	query sessions.HeroQuery
}

func (s *spyHeroLines) ListHeroLines(_ context.Context, _ string, _ permissions.Viewer, q sessions.HeroQuery) ([]sessions.HeroLine, error) {
	s.query = q
	return nil, nil
}

// With Game nights off there is no night to write on, nothing is written, and
// only the lines written about the hero are read.
func TestArmoryHeroNightAdapter_GameNightsOff(t *testing.T) {
	ctx := context.Background()
	spy := &spyHeroLines{}
	h := &armoryHeroNightAdapter{lines: spy, addons: offAddons{}}
	a := armory.Actor{UserID: "u1", Role: 1}
	if n, err := h.WriteNight(ctx, "c", a); n != nil || err != nil {
		t.Errorf("night = %v, %v", n, err)
	}
	if err := h.AddLine(ctx, "c", a, armory.NightDraft{Body: "x", Audience: "party"}); err == nil {
		t.Error("wrote with Game nights off")
	}
	if _, err := h.Lines(ctx, "c", a, "hero", []string{"Orrin"}, 5); err != nil || !spy.query.OwnOnly {
		t.Errorf("query = %+v, %v", spy.query, err)
	}
}
