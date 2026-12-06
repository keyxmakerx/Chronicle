package ai_workspace

import (
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/records"
)

// A token row hands its plan to the token widget, never to the generator
// engine, and shows the page's picture beside the token it draws.
func TestImportReview_TokenRow(t *testing.T) {
	client := `{"token":true,"campaign":"camp-1","entity":"e1","picture":"11111111-1111-1111-1111-111111111111","name":"Goblin Sneak","frame":"bone","colour":"","shape":"round"}`
	d := ImportReviewData{
		CampaignID: "camp-1",
		RequestID:  7,
		Records: []RecordRow{
			{Index: 0, Label: "Token", Action: records.ActionCreate, Name: "Token of Goblin Sneak", Block: 1, Plan: records.Plan{Summary: "Make a token", Client: client}},
		},
		SummaryCounts: ReviewSummary{Total: 1},
	}
	out := renderReview(t, d)
	for _, want := range []string{`data-ai-token="`, `data-widget="ai-token-preview"`, `/media/11111111-1111-1111-1111-111111111111`, `name="rec_0_generated"`, `data-air-verb="Make"`, `aria-expanded="false"`} {
		if !strings.Contains(out, want) {
			t.Errorf("token row lacks %s", want)
		}
	}
	if strings.Contains(out, "data-ai-gen") {
		t.Error("a token row was handed to the generator engine")
	}
}
