package entities

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// TestContentTemplateForViewer pins what a template reader below the DM team
// gets: no template for the DM-only category or for a category that can't be
// looked up, and no secret text in the rest. The DM team gets every template
// as stored.
func TestContentTemplateForViewer(t *testing.T) {
	adv := PresetCategoryAdventures
	types := &mockEntityTypeRepo{findByIDFn: func(_ context.Context, id int) (*EntityType, error) {
		switch id {
		case 1:
			return &EntityType{ID: 1, Slug: "npc"}, nil
		case 9:
			return &EntityType{ID: 9, Slug: "adventures", PresetCategory: &adv}, nil
		}
		return nil, apperror.NewNotFound("entity type not found")
	}}
	svc := NewContentTemplateService(&mockContentTemplateRepo{}, types)
	npc, advID, gone := 1, 9, 404
	const secret = "The smith is a spy"
	html := `<p>Trade</p><p><span data-secret="true">` + secret + `</span></p>`
	json := `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Trade"}]},` +
		`{"type":"paragraph","content":[{"type":"text","text":"` + secret + `","marks":[{"type":"secret"}]}]}]}`
	in := []ContentTemplate{
		{ID: 1, Name: "Shopkeeper", EntityTypeID: &npc, ContentHTML: html, ContentJSON: json},
		{ID: 2, Name: "Heist", EntityTypeID: &advID, ContentHTML: "<p>Heist</p>"},
		{ID: 3, Name: "Orphan", EntityTypeID: &gone, ContentHTML: "<p>x</p>"},
		{ID: 4, Name: "Blank", ContentHTML: "<p>Blank</p>"},
	}

	dm := svc.ForViewer(context.Background(), in, true)
	if len(dm) != 4 || !strings.Contains(dm[0].ContentHTML, secret) {
		t.Fatalf("DM team should get every template as stored, got %+v", dm)
	}

	got := svc.ForViewer(context.Background(), in, false)
	names := []string{}
	for _, tpl := range got {
		names = append(names, tpl.Name)
		if strings.Contains(tpl.ContentHTML, secret) || strings.Contains(tpl.ContentJSON, secret) {
			t.Errorf("template %q kept secret text: %q / %q", tpl.Name, tpl.ContentHTML, tpl.ContentJSON)
		}
	}
	if strings.Join(names, ",") != "Shopkeeper,Blank" {
		t.Errorf("templates for a reader = %v, want [Shopkeeper Blank]", names)
	}
	if !strings.Contains(in[0].ContentHTML, secret) {
		t.Error("ForViewer changed the caller's stored template")
	}
}

// shapingTemplateSvc serves one DM-only-category template and one ordinary
// one, and shapes them with the real ForViewer.
type shapingTemplateSvc struct {
	ContentTemplateService
	real ContentTemplateService
	list []ContentTemplate
}

func (s *shapingTemplateSvc) ListForCampaign(context.Context, string) ([]ContentTemplate, error) {
	return append([]ContentTemplate(nil), s.list...), nil
}

func (s *shapingTemplateSvc) GetByID(_ context.Context, id int) (*ContentTemplate, error) {
	for _, t := range s.list {
		if t.ID == id {
			cp := t
			return &cp, nil
		}
	}
	return nil, apperror.NewNotFound("content template not found")
}

func (s *shapingTemplateSvc) ForViewer(ctx context.Context, t []ContentTemplate, seesDM bool) []ContentTemplate {
	return s.real.ForViewer(ctx, t, seesDM)
}

// The template routes answer through ForViewer: a Scribe without DM access
// neither lists nor fetches the DM-only category's template and gets no
// secret text; a co-DM gets both as stored.
func TestContentTemplateRoutes_ShapeForTheReader(t *testing.T) {
	adv := PresetCategoryAdventures
	types := &mockEntityTypeRepo{findByIDFn: func(_ context.Context, id int) (*EntityType, error) {
		if id == 9 {
			return &EntityType{ID: 9, PresetCategory: &adv}, nil
		}
		return &EntityType{ID: id}, nil
	}}
	npc, advID := 1, 9
	camp := "c1"
	svc := &shapingTemplateSvc{
		real: NewContentTemplateService(&mockContentTemplateRepo{}, types),
		list: []ContentTemplate{
			{ID: 1, CampaignID: &camp, Name: "Shopkeeper", EntityTypeID: &npc, ContentHTML: `<p>Trade</p><p><span data-secret="true">The smith is a spy</span></p>` + hiddenMentionHTML,
				ContentJSON: `{"type":"doc","content":[{"type":"paragraph","attrs":{"prompt":"What do they sell?"}}]}`},
			{ID: 2, CampaignID: &camp, Name: "Heist plan", EntityTypeID: &advID, ContentHTML: "<p>Heist</p>"},
		},
	}
	h := NewContentTemplateHandler(svc, &hiddenPartsSvc{})
	for _, tc := range []struct {
		name   string
		dm     bool
		wantDM bool
	}{{"scribe", false, false}, {"co-DM", true, true}} {
		t.Run(tc.name, func(t *testing.T) {
			c, rec := hiddenPartsCtx(scribeCC(tc.dm), http.MethodGet, "")
			if err := h.ListAPI(c); err != nil {
				t.Fatal(err)
			}
			body := rec.Body.String()
			if got := strings.Contains(body, "Heist plan"); got != tc.wantDM {
				t.Errorf("DM-only template listed = %v, want %v", got, tc.wantDM)
			}
			if got := strings.Contains(body, "The smith is a spy"); got != tc.wantDM {
				t.Errorf("secret text listed = %v, want %v", got, tc.wantDM)
			}
			if got := strings.Contains(body, "The smuggler king"); got != tc.wantDM {
				t.Errorf("hidden page named = %v, want %v", got, tc.wantDM)
			}
			if !strings.Contains(body, "What do they sell?") {
				t.Error("the hint did not reach someone about to write")
			}
			c, _ = hiddenPartsCtx(scribeCC(tc.dm), http.MethodGet, "")
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}, {Name: "tid", Value: "2"}})
			if err := h.GetAPI(c); (err == nil) != tc.wantDM {
				t.Errorf("fetching the DM-only template: err = %v, want ok=%v", err, tc.wantDM)
			}
		})
	}
}
