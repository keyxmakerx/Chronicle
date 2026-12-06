package entities

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// templateCreateSvc makes the page and records the text a template wrote.
type templateCreateSvc struct {
	refusingCreateSvc
	wrote *string
}

func (s *templateCreateSvc) Create(_ context.Context, campaignID, _ string, in CreateEntityInput) (*Entity, error) {
	return &Entity{ID: "new-1", CampaignID: campaignID, Name: in.Name, EntityTypeID: in.EntityTypeID}, nil
}

func (s *templateCreateSvc) UpdateEntry(_ context.Context, _, _, html string) error {
	s.wrote = &html
	return nil
}

// A new page made from a template by its id gets the template as the writer
// may read it: a Scribe without DM access gets nothing from the DM-only
// category's template and no secret text from another, while a co-DM gets
// the template as stored.
func TestCreate_TemplateShapedForTheWriter(t *testing.T) {
	adv := PresetCategoryAdventures
	types := &mockEntityTypeRepo{findByIDFn: func(_ context.Context, id int) (*EntityType, error) {
		if id == 9 {
			return &EntityType{ID: 9, PresetCategory: &adv}, nil
		}
		return &EntityType{ID: id}, nil
	}}
	npc, advID := 7, 9
	camp := "camp-1"
	tsvc := &shapingTemplateSvc{
		real: NewContentTemplateService(&mockContentTemplateRepo{}, types),
		list: []ContentTemplate{
			{ID: 1, CampaignID: &camp, EntityTypeID: &npc, ContentJSON: `{"type":"doc"}`,
				ContentHTML: `<p>Trade</p><p><span data-secret="true">The smith is a spy</span></p>`},
			{ID: 2, CampaignID: &camp, EntityTypeID: &advID, ContentJSON: `{"type":"doc"}`, ContentHTML: "<p>Heist plan</p>"},
		},
	}
	tests := []struct {
		name     string
		dm       bool
		template string
		want     string // "" = nothing written
		not      string
	}{
		{"scribe, DM-only category's template", false, "2", "", ""},
		{"scribe, template with a secret", false, "1", "Trade", "The smith is a spy"},
		{"co-DM, DM-only category's template", true, "2", "Heist plan", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &templateCreateSvc{}
			h := &Handler{service: svc, contentTemplateSvc: tsvc}
			form := url.Values{"name": {"Fresh page"}, "entity_type_id": {"7"}, "template_id": {tt.template}}
			c := newCreateContext(t, "", form.Encode(), echo.MIMEApplicationForm)
			c.Set("campaign_context", &campaigns.CampaignContext{
				Campaign: &campaigns.Campaign{ID: "camp-1", Name: "Test", Settings: "{}"},
				MemberRole: campaigns.RoleScribe, IsDmGranted: tt.dm, IsMember: true,
			})
			if err := h.Create(c); err != nil {
				t.Fatalf("Create: %v", err)
			}
			switch {
			case tt.want == "" && svc.wrote != nil:
				t.Errorf("template text written: %q", *svc.wrote)
			case tt.want != "" && (svc.wrote == nil || !strings.Contains(*svc.wrote, tt.want)):
				t.Errorf("template text = %v, want it to hold %q", svc.wrote, tt.want)
			case tt.not != "" && svc.wrote != nil && strings.Contains(*svc.wrote, tt.not):
				t.Errorf("secret text written: %q", *svc.wrote)
			}
		})
	}
}
