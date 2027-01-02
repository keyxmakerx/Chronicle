package syncapi

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// The module reads table_rules on every connect, so it is sent even when the
// campaign keeps the book's rules: its absence means an older Chronicle.
func TestCampaignResponseTableRules(t *testing.T) {
	cases := []struct {
		rules *campaigns.TableRules
		want  string
	}{
		{nil, `"table_rules":{"ride_same_size":false}`},
		{&campaigns.TableRules{RideSameSize: true}, `"table_rules":{"ride_same_size":true}`},
	}
	for _, tc := range cases {
		b, err := json.Marshal(apiCampaignResponse{TableRules: tableRulesOf(tc.rules)})
		if err != nil || !strings.Contains(string(b), tc.want) {
			t.Errorf("err=%v, %s lacks %s", err, b, tc.want)
		}
	}
}
