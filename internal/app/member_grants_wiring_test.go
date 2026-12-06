package app

import (
	"os"
	"strings"
	"testing"
)

// A removed member's page and tag grants are dropped on removal and pruned at
// boot; unwired, a removed player keeps seeing pages shared with them by name
// on a public campaign. RegisterRoutes is too large to run in a test, so this
// pins the calls.
func TestRegisterRoutesWiresMemberGrantCleanup(t *testing.T) {
	src, err := os.ReadFile("routes.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, call := range []string{"memberGrants.PruneNonMembers(", "memberGrants.DropInCampaign("} {
		if !strings.Contains(string(src), call) {
			t.Errorf("RegisterRoutes no longer calls %s", call)
		}
	}
}
