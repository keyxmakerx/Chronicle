package ai_workspace

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/importer"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// A page row states the folder, layout, lift to the top level and tag
// clearing that Apply would carry out.
func TestReviewRowListsItsChanges(t *testing.T) {
	existing := importer.Classification{ConflictEntity: &entities.Entity{Name: "Lyra"}}
	for _, tc := range []struct {
		name string
		fm   importer.FrontMatter
		want []string
	}{
		{"folder and layout", importer.FrontMatter{Action: importer.ActionUpdate, Folder: "Gods", Layout: "Hero"},
			[]string{"Puts it in the folder Gods", "Uses the Hero layout"}},
		{"clearing", importer.FrontMatter{Action: importer.ActionUpdate, Folder: "none", Parent: "none", Tags: []string{}},
			[]string{"Takes it out of its folder", "Moves it to the top level", "Removes all its tags"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			page := importer.ParsedPage{Name: "Lyra", FrontMatter: tc.fm}
			if err := reviewRow("camp-1", 0, page, existing, ImportReviewData{}).Render(context.Background(), &b); err != nil {
				t.Fatal(err)
			}
			for _, w := range tc.want {
				if !strings.Contains(b.String(), w) {
					t.Errorf("row lacks %q", w)
				}
			}
		})
	}
}

// A change to a page offers no category for a type that does not exist.
func TestReviewRowNoCategoryForUnknownTypeOnUpdate(t *testing.T) {
	cls := importer.Classification{ProposedTypeSlug: "starship", ConflictEntity: &entities.Entity{Name: "Lyra"}}
	for action, want := range map[string]bool{importer.ActionCreate: true, importer.ActionUpdate: false, importer.ActionDelete: false} {
		var b strings.Builder
		page := importer.ParsedPage{Name: "Lyra", FrontMatter: importer.FrontMatter{Action: action, Type: "starship"}}
		if err := reviewRowFields(0, page, cls, ImportReviewData{}).Render(context.Background(), &b); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(b.String(), `name="page_0_category"`); got != want {
			t.Errorf("%s: category control = %v, want %v", action, got, want)
		}
	}
}
