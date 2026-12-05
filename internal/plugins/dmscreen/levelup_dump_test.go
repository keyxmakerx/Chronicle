package dmscreen

import (
	"os"
	"testing"
)

// TestDumpLevelUpPanelForBrowser writes the real rendered panel, with a party
// and its level-up fold, to $DMS_LEVELUP_OUT so
// test/js/dm_levelup_browser.test.mjs can drive it in a browser. It does
// nothing unless that variable is set.
func TestDumpLevelUpPanelForBrowser(t *testing.T) {
	out := os.Getenv("DMS_LEVELUP_OUT")
	if out == "" {
		t.Skip("DMS_LEVELUP_OUT not set")
	}
	v := levelUpPanelView(true)
	if err := os.WriteFile(out, []byte(render(t, v)), 0o600); err != nil {
		t.Fatal(err)
	}
}
