package syncapi

import (
	"context"
	"encoding/json"
	"net/http"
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

// tableRulesCampaignSvc answers the caller's role and records a save.
type tableRulesCampaignSvc struct {
	actingCampaignSvc
	saved *campaigns.TableRules
}

func (s *tableRulesCampaignSvc) UpdateTableRules(_ context.Context, _ string, r campaigns.TableRules) error {
	s.saved = &r
	return nil
}

func TestPutTableRules(t *testing.T) {
	cases := []struct {
		name, body string
		role       campaigns.Role
		status     int
		saved      *bool
	}{
		{"the owner turns same size on", `{"ride_same_size":true}`, campaigns.RoleOwner, http.StatusOK, ptrBool(true)},
		{"the owner goes back to the book", `{"ride_same_size":false}`, campaigns.RoleOwner, http.StatusOK, ptrBool(false)},
		{"an empty body is refused, not read as the book", `{}`, campaigns.RoleOwner, http.StatusBadRequest, nil},
		{"a player's session is refused", `{"ride_same_size":true}`, campaigns.RolePlayer, http.StatusForbidden, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &tableRulesCampaignSvc{actingCampaignSvc: actingCampaignSvc{roles: map[string]campaigns.Role{"u-1": tc.role}}}
			h := NewAPIHandler(&stubSyncSvcForRole{}, nil, svc, nil)
			c, _ := gateContext(http.MethodPut, tc.body)
			if got := gateStatus(h.PutTableRules(c)); got != tc.status {
				t.Fatalf("status %d, want %d", got, tc.status)
			}
			if (svc.saved == nil) != (tc.saved == nil) || (svc.saved != nil && svc.saved.RideSameSize != *tc.saved) {
				t.Fatalf("saved %+v, want %v", svc.saved, tc.saved)
			}
		})
	}
}
