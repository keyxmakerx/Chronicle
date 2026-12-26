package history

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// The line under a save point says how long it stays, so it must match what
// making one prunes.
func TestSavePointLine_SaysHowLongItIsKept(t *testing.T) {
	for kind, want := range map[string]string{
		KindYours:           "kept for good",
		KindGameNight:       fmt.Sprintf("the newest %d are kept", gameNightKept),
		KindBeforeGoingBack: fmt.Sprintf("the newest %d are kept", beforeKept),
	} {
		if got := savePointLine(&SavePoint{Kind: kind}, time.UTC); !strings.HasSuffix(got, want) {
			t.Errorf("%s: %q, want it to end with %q", kind, got, want)
		}
	}
}
