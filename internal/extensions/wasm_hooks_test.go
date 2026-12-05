package extensions

import (
	"context"
	"errors"
	"reflect"
	"testing"

	extism "github.com/extism/go-sdk"

	"github.com/keyxmakerx/chronicle/internal/changesource"
)

func TestAnnounced(t *testing.T) {
	tests := []struct {
		name string
		ctx  context.Context
		want bool
	}{
		{"no source", context.Background(), true},
		{"web write", changesource.With(context.Background(), changesource.Source{Kind: changesource.KindWeb}), true},
		{"foundry write", changesource.With(context.Background(), changesource.Source{Kind: changesource.KindFoundry}), true},
		{"plugin write", changesource.With(context.Background(), changesource.Source{Kind: changesource.KindExtension}), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := announced(tt.ctx); got != tt.want {
				t.Errorf("announced() = %v, want %v", got, tt.want)
			}
		})
	}
}

type fakeCampaignExts struct {
	byCampaign map[string][]CampaignExtension
	err        error
}

func (f fakeCampaignExts) ListForCampaign(_ context.Context, campaignID string) ([]CampaignExtension, error) {
	return f.byCampaign[campaignID], f.err
}

// A hook event reaches only plugins whose extension is switched on for the
// event's own campaign, the same check a direct call makes.
func TestHookDispatcher_TargetsOnlyEnabledForCampaign(t *testing.T) {
	pm := NewPluginManager("/tmp/nonexistent", nil)
	for _, ext := range []string{"ext-a", "ext-b"} {
		pm.plugins[ext+":main"] = &loadedPlugin{
			plugin:       &extism.Plugin{},
			info:         WASMPluginInfo{ExtID: ext, Slug: "main", Status: WASMStatusLoaded},
			contribution: WASMContribution{Hooks: []string{HookEntityCreated}},
		}
	}
	exts := fakeCampaignExts{byCampaign: map[string][]CampaignExtension{
		"camp-a": {{ExtID: "ext-a", Enabled: true}, {ExtID: "ext-b", Enabled: false}},
		"camp-b": {{ExtID: "ext-a", Enabled: false}},
	}}
	tests := []struct {
		name     string
		campaign string
		lister   CampaignExtensionLister
		want     []string
	}{
		{"enabled one only", "camp-a", exts, []string{"ext-a"}},
		{"nothing enabled", "camp-b", exts, nil},
		{"unknown campaign", "camp-c", exts, nil},
		{"lookup fails", "camp-a", fakeCampaignExts{err: errors.New("db down")}, nil},
		{"no lister wired", "camp-a", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := NewHookDispatcher(pm, tt.lister)
			var got []string
			for _, target := range d.targetsFor(context.Background(), HookEvent{Type: HookEntityCreated, CampaignID: tt.campaign}) {
				got = append(got, target.extID)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("targets = %v, want %v", got, tt.want)
			}
		})
	}
}
