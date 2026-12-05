package app

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

type fakeLevelUpCampaigns struct {
	settings string
	set      *bool
}

func (f *fakeLevelUpCampaigns) GetByID(context.Context, string) (*campaigns.Campaign, error) {
	return &campaigns.Campaign{ID: "c1", Settings: f.settings}, nil
}
func (f *fakeLevelUpCampaigns) UpdateLevelUpSelfServe(_ context.Context, _ string, on bool) error {
	f.set = &on
	return nil
}
func (f *fakeLevelUpCampaigns) ListMembers(context.Context, string) ([]campaigns.CampaignMember, error) {
	return []campaigns.CampaignMember{{UserID: "u1", DisplayName: "Pat"}}, nil
}

func TestDMLevelUpSettingsAdapter(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		settings string
		want     bool
	}{{``, false}, {`{"level_up_self_serve":true}`, true}} {
		f := &fakeLevelUpCampaigns{settings: tt.settings}
		a := dmLevelUpSettingsAdapter{camps: f}
		if got, err := a.SelfServe(ctx, "c1"); err != nil || got != tt.want {
			t.Errorf("SelfServe(%q) = %v, %v; want %v", tt.settings, got, err, tt.want)
		}
	}
	f := &fakeLevelUpCampaigns{}
	a := dmLevelUpSettingsAdapter{camps: f}
	if err := a.SetSelfServe(ctx, "c1", true); err != nil || f.set == nil || !*f.set {
		t.Errorf("SetSelfServe did not reach the campaigns service: %v %v", err, f.set)
	}
	m, err := a.Members(ctx, "c1")
	if err != nil || len(m) != 1 || m[0].UserID != "u1" || m[0].Name != "Pat" {
		t.Errorf("Members = %v, %v", m, err)
	}
}
