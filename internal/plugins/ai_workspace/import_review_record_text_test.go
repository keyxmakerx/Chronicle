package ai_workspace

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/records"
)

// A connected AI's record row shows the words it will write, as a page row does.
func TestReviewRecordRowShowsItsText(t *testing.T) {
	for _, tc := range []struct {
		name   string
		action string
		fromAI bool
		want   bool
	}{
		{"connected AI", records.ActionUpdate, true, true},
		{"the owner's own paste", records.ActionUpdate, false, false},
		{"a removal writes nothing", records.ActionDelete, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			r := RecordRow{Label: "Note", Action: tc.action, Name: "Plot", Body: "The duke lied."}
			if err := reviewRecordRow("camp-1", r, tc.fromAI).Render(context.Background(), &buf); err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(buf.String(), "The duke lied."); got != tc.want {
				t.Errorf("text shown = %v, want %v", got, tc.want)
			}
		})
	}
}
