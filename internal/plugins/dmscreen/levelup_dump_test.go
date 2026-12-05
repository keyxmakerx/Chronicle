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

// TestDumpLevelUpOfferedPanelForBrowser is the same with a night open for two
// heroes, written to $DMS_LEVELUP_OFFERED_OUT.
func TestDumpLevelUpOfferedPanelForBrowser(t *testing.T) {
	out := os.Getenv("DMS_LEVELUP_OFFERED_OUT")
	if out == "" {
		t.Skip("DMS_LEVELUP_OFFERED_OUT not set")
	}
	if err := os.WriteFile(out, []byte(render(t, levelUpOfferedView())), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestDumpLevelUpWaitingPanelForBrowser is the panel with a level-up waiting on
// the Director, written to $DMS_LEVELUP_WAITING_OUT.
func TestDumpLevelUpWaitingPanelForBrowser(t *testing.T) {
	out := os.Getenv("DMS_LEVELUP_WAITING_OUT")
	if out == "" {
		t.Skip("DMS_LEVELUP_WAITING_OUT not set")
	}
	v := levelUpOfferedView()
	v.LevelUpPicks = []LevelUpWaitingView{waitingRow()}
	if err := os.WriteFile(out, []byte(render(t, v)), 0o600); err != nil {
		t.Fatal(err)
	}
}
