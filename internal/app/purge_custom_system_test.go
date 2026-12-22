package app

import (
	"os"
	"strings"
	"testing"
)

// The campaign purge must take the campaign's custom game system with it.
func TestPurgeRemovesCustomSystem(t *testing.T) {
	src, err := os.ReadFile("routes.go")
	if err != nil {
		t.Fatal(err)
	}
	_, after, found := strings.Cut(string(src), "campaignSystemMgr := systems.NewCampaignSystemManager(")
	if !found {
		t.Fatal("custom system manager not built in routes.go")
	}
	_, hook, found := strings.Cut(after, "campaigns.OnCampaignDeleted(campaignService,")
	body, _, _ := strings.Cut(hook, "systemHandler :=")
	if !found || !strings.Contains(body, "campaignSystemMgr.Uninstall(campaignID)") {
		t.Error("purging a campaign does not remove its custom game system")
	}
}
