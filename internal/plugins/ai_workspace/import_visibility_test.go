package ai_workspace

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/importer"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// hiddenPages is a campaign with one hidden page; it keeps what an import
// sends to it.
type hiddenPages struct {
	importer.EntityCreator
	updates []entities.UpdateEntityInput
}

func (h *hiddenPages) GetEntityTypes(context.Context, string) ([]entities.EntityType, error) {
	return []entities.EntityType{{ID: 1, Name: "Character", Slug: "character", Enabled: true}}, nil
}

func (h *hiddenPages) GetBySlug(_ context.Context, _, slug string) (*entities.Entity, error) {
	if slug == "lyra-vance" {
		return &entities.Entity{ID: "e1", CampaignID: "camp-1", Name: "Lyra Vance", Slug: slug, EntityTypeID: 1, IsPrivate: true}, nil
	}
	return nil, nil
}

func (h *hiddenPages) Update(_ context.Context, _ string, in entities.UpdateEntityInput) (*entities.Entity, error) {
	h.updates = append(h.updates, in)
	return nil, nil
}

// The review's default visibility is for new pages: applying it never
// changes who sees a page that already exists.
func TestCommitImport_DefaultVisibilityLeavesExistingPages(t *testing.T) {
	const paste = "---\nname: Lyra Vance\naction: update\ntags: []\n---\n"
	for _, tc := range []struct {
		name   string
		chosen string
		want   *bool
	}{
		{"left alone", "", nil},
		{"the owner chose public", "public", new(bool)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &hiddenPages{}
			h := recordsHandler(&memTables{})
			h.SetImportCommitter(importer.NewCommitter(f))
			commitPaste(t, h, url.Values{
				"markdown_source":         {paste},
				"bulk_default_visibility": {"public"},
				"page_0_include":          {"on"},
				"page_0_visibility":       {tc.chosen},
			})
			if len(f.updates) != 1 {
				t.Fatalf("updates = %d", len(f.updates))
			}
			got := f.updates[0].IsPrivate
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Errorf("IsPrivate = %v, want %v", got, tc.want)
			}
		})
	}
}

// On a change, choosing no visibility leaves the page as it is, and the
// dropdown says so and starts there unless the block names one.
func TestReviewRowFields_UpdateVisibilityDefault(t *testing.T) {
	for _, tc := range []struct{ block, want string }{
		{"", `<option value="" selected>Leave as it is</option>`},
		{"private", `<option value="private" selected>Private</option>`},
	} {
		var b strings.Builder
		page := importer.ParsedPage{Name: "Lyra", FrontMatter: importer.FrontMatter{Action: importer.ActionUpdate, Visibility: tc.block}}
		if err := reviewRowFields(0, page, importer.Classification{}, ImportReviewData{}).Render(context.Background(), &b); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), tc.want) {
			t.Errorf("block %q: no %s in %s", tc.block, tc.want, b.String())
		}
	}
}
