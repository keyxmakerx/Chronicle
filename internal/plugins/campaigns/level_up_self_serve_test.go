package campaigns

import (
	"context"
	"encoding/json"
	"testing"
)

// UpdateLevelUpSelfServe changes one switch and leaves every other setting
// as it was, in both directions.
func TestUpdateLevelUpSelfServe(t *testing.T) {
	tests := []struct {
		name   string
		stored string
		on     bool
		want   bool
	}{
		{"turned on", `{"hero_changes":{"days":3}}`, true, true},
		{"turned off", `{"level_up_self_serve":true}`, false, false},
		{"already off stays off", ``, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var saved string
			repo := &mockCampaignRepo{
				findByIDFn: func(context.Context, string) (*Campaign, error) {
					return &Campaign{ID: "c1", Settings: tt.stored}, nil
				},
				updateSettingsFn: func(_ context.Context, _, s string) error { saved = s; return nil },
			}
			svc := newTestCampaignService(repo, &mockUserFinder{})
			if err := svc.UpdateLevelUpSelfServe(context.Background(), "c1", tt.on); err != nil {
				t.Fatal(err)
			}
			got := (&Campaign{Settings: saved}).ParseSettings()
			if got.LevelUpSelfServe != tt.want {
				t.Errorf("LevelUpSelfServe = %v, want %v (saved %q)", got.LevelUpSelfServe, tt.want, saved)
			}
			if tt.name == "turned on" {
				var m map[string]json.RawMessage
				_ = json.Unmarshal([]byte(saved), &m)
				if _, ok := m["hero_changes"]; !ok {
					t.Error("another setting was dropped")
				}
			}
		})
	}
}
