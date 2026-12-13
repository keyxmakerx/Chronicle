package app

// questions_block_test.go pins the Open question block's seam to the page:
// the viewer it asks the service about, and when it draws nothing at all.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/questions"
)

type fakeQuestionsService struct {
	questions.Service
	list *questions.PageList
	err  error
	got  questions.Viewer
}

func (f *fakeQuestionsService) ListForPage(_ context.Context, _, _ string, v questions.Viewer) (*questions.PageList, error) {
	f.got = v
	return f.list, f.err
}

func TestQuestionsBlock_Render(t *testing.T) {
	rc := func(role campaigns.Role, granted bool) entities.BlockRenderContext {
		return entities.BlockRenderContext{
			Block:  entities.TemplateBlock{Type: questions.BlockType},
			CC:     &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: role, IsDmGranted: granted},
			Entity: &entities.Entity{ID: "page-1", CampaignID: "camp-1"},
			UserID: "user-1",
		}
	}
	one := &questions.PageList{Player: []questions.PlayerQuestion{{ID: "q1", Name: "What is this blood?"}}}
	cases := []struct {
		name     string
		rc       entities.BlockRenderContext
		svc      *fakeQuestionsService
		wantRole int
		drawn    bool
	}{
		{"a player with a shown question sees the block", rc(campaigns.RolePlayer, false), &fakeQuestionsService{list: one}, int(campaigns.RolePlayer), true},
		{"a player with none shown sees nothing", rc(campaigns.RolePlayer, false), &fakeQuestionsService{list: &questions.PageList{}}, int(campaigns.RolePlayer), false},
		{"the DM sees an empty block to add to", rc(campaigns.RoleOwner, false), &fakeQuestionsService{list: &questions.PageList{CanEdit: true}}, int(campaigns.RoleOwner), true},
		{"a granted co-DM is asked as the owner", rc(campaigns.RolePlayer, true), &fakeQuestionsService{list: one}, int(campaigns.RoleOwner), true},
		{"a failed read draws nothing", rc(campaigns.RoleOwner, false), &fakeQuestionsService{err: errors.New("db down")}, int(campaigns.RoleOwner), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reg := entities.NewBlockRegistry()
			registerQuestionsBlock(reg, tc.svc)
			if !reg.IsValidForContext(questions.BlockType, "template") {
				t.Fatal("the Customizer must offer the block")
			}
			got := renderToString(t, reg.Render(context.Background(), tc.rc))
			if tc.svc.got.VisibilityRole != tc.wantRole || tc.svc.got.UserID != "user-1" {
				t.Errorf("viewer = %+v, want role %d user-1", tc.svc.got, tc.wantRole)
			}
			if drawn := strings.Contains(got, `data-widget="page_questions"`); drawn != tc.drawn {
				t.Errorf("drawn = %v, want %v: %q", drawn, tc.drawn, got)
			}
			if !tc.drawn && strings.TrimSpace(got) != "" {
				t.Errorf("a block that draws nothing must leave no markup: %q", got)
			}
		})
	}
}
