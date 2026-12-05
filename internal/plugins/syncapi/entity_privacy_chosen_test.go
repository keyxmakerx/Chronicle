package syncapi

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/patch"
)

// A sync create that states is_private has made a decision; one that omits it
// has not, so the category's setting for new pages gets to decide. An
// unreadable campaign is a decision of its own: hidden.
func TestEntityPrivacyResolver_ChosenOnlyWhenStated(t *testing.T) {
	tests := []struct {
		name        string
		requested   patch.Field[bool]
		wantPrivate bool
		wantChosen  bool
	}{
		{"omitted, campaign service unavailable fails closed", patch.Absent[bool](), true, true},
		{"stated hidden", patch.Of(true), true, true},
		{"stated visible", patch.Of(false), false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			private, chosen := (&APIHandler{}).newEntityPrivacyResolver("c1").resolve(context.Background(), tt.requested)
			if private != tt.wantPrivate || chosen != tt.wantChosen {
				t.Errorf("got private=%v chosen=%v, want %v %v", private, chosen, tt.wantPrivate, tt.wantChosen)
			}
		})
	}
}
