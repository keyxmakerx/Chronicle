package sessions

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// A completed night offers the Director "Level up the party?", and nobody
// else, and nothing for a night still ahead.
func TestSessionDetailPage_LevelUpNotice(t *testing.T) {
	date := "2026-11-13"
	tests := []struct {
		name   string
		status string
		cc     campaigns.CampaignContext
		want   bool
	}{
		{"owner, completed night", StatusCompleted, campaigns.CampaignContext{IsMember: true, MemberRole: campaigns.RoleOwner}, true},
		{"co-DM, completed night", StatusCompleted, campaigns.CampaignContext{IsMember: true, MemberRole: campaigns.RoleScribe, IsDmGranted: true}, true},
		{"owner, night still ahead", StatusPlanned, campaigns.CampaignContext{IsMember: true, MemberRole: campaigns.RoleOwner}, false},
		{"owner, cancelled night", StatusCancelled, campaigns.CampaignContext{IsMember: true, MemberRole: campaigns.RoleOwner}, false},
		{"scribe, completed night", StatusCompleted, campaigns.CampaignContext{IsMember: true, MemberRole: campaigns.RoleScribe}, false},
		{"player, completed night", StatusCompleted, campaigns.CampaignContext{IsMember: true, MemberRole: campaigns.RolePlayer}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cc := tt.cc
			cc.Campaign = &campaigns.Campaign{ID: "camp-1", Name: "Camp"}
			s := &Session{ID: "s1", CampaignID: "camp-1", Name: "The Dark Lighthouse", Status: tt.status, ScheduledDate: &date}
			var sb strings.Builder
			isOwner := cc.MemberRole == campaigns.RoleOwner
			isScribe := cc.MemberRole >= campaigns.RoleScribe
			if err := SessionDetailPage(&cc, s, "csrf", isOwner, isScribe, "u1", RecapView{}, "", NightDateNote{}).Render(context.Background(), &sb); err != nil {
				t.Fatal(err)
			}
			out := sb.String()
			if got := strings.Contains(out, "data-dms-levelup"); got != tt.want {
				t.Errorf("notice shown = %v, want %v", got, tt.want)
			}
			if tt.want {
				if !strings.Contains(out, "Played. Level up the party?") {
					t.Error("the notice's words are missing")
				}
				i := strings.Index(out, "data-dms-levelup")
				tag := out[strings.LastIndex(out[:i], "<button"):]
				tag = tag[:strings.Index(tag, ">")]
				if !strings.Contains(tag, "onclick=\"(function(") || strings.Contains(tag, "__templ_") {
					t.Errorf("the control must carry an inline IIFE handler: %s", tag)
				}
			}
		})
	}
}
