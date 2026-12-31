package aiexport

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// The player view leaves out text a page's layout keeps for the Director, in
// the page and in the era version laid over it; the director's modes keep it.
func TestService_SafeExport_KeptText(t *testing.T) {
	kept, open, era := "<p>KEPTWORDS</p>", "<p>Open words.</p>", "<p>KEPTERA</p>"
	for privacy, want := range map[PrivacyMode]bool{PrivacyModeSafe: false, PrivacyModePermitted: true} {
		svc := NewService(&stubEntityLister{
			kept: map[string]bool{"e1": true, "e3": true},
			ents: []entities.Entity{
				{ID: "e1", Name: "Vale", EntityTypeID: 1, EntryHTML: &kept, FieldsData: map[string]any{"race": "KEPTFIELD"}},
				{ID: "e2", Name: "Inn", EntityTypeID: 1, EntryHTML: &open},
				{ID: "e3", Name: "Fort", EntityTypeID: 1, EntryHTML: &open},
			},
			types: []entities.EntityType{{ID: 1, Name: "Place", NamePlural: "Places", Fields: []entities.FieldDefinition{{Key: "race", Label: "Race", Type: "text"}}}},
		}, nil, nil, nil, nil, nil, nil)
		svc.EraVersions = &stubEraSource{versions: map[string][]EraVersion{"e3": {{EraName: "Now", Current: true, EntryHTML: &era}}}}
		got, err := svc.Generate(context.Background(), "Ashfall", "owner-1", "camp-1", Options{Privacy: privacy, Categories: []Category{CategoryEntities}})
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range []string{"KEPTWORDS", "KEPTERA", "KEPTFIELD"} {
			if strings.Contains(got, w) != want {
				t.Errorf("%v export says %s = %v, want %v", privacy, w, !want, want)
			}
		}
		if !strings.Contains(got, "Vale") || !strings.Contains(got, "Open words.") {
			t.Errorf("%v export lost more than the kept text:\n%s", privacy, got)
		}
	}
}
