package entities

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// TestGetBacklinksWithSnippets_HidesUnviewableMentions pins that a backlink
// snippet never quotes the name of another page the viewer can't open: the
// snippet is cut from the text around the mention, which may mention a
// hidden page too. The DM team keeps the names.
func TestGetBacklinksWithSnippets_HidesUnviewableMentions(t *testing.T) {
	const hiddenName = "The Lich Queen"
	html := `<p>Sworn to <a data-mention-id="hidden-1" href="/e/hidden-1">@` + hiddenName + `</a>, ` +
		`see <a data-mention-id="target-1" href="/e/target-1">@Target</a>.</p>`
	tests := []struct {
		name     string
		role     int
		canSeeGM bool
		wantName bool
	}{
		{"owner keeps the name", permissions.RoleOwner, true, true},
		{"scribe without DM access", permissions.RoleScribe, false, false},
		{"player", permissions.RolePlayer, false, false},
		{"visitor", permissions.RoleNone, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockEntityRepo{
				findBacklinksFn: func(_ context.Context, _, _ string, _ int, _ string) ([]Entity, error) {
					return []Entity{{ID: "ref-1", Name: "Source", EntryHTML: &html}}, nil
				},
				filterViewableFn: func(ids []string) (map[string]bool, error) {
					out := map[string]bool{}
					for _, id := range ids {
						out[id] = id != "hidden-1"
					}
					return out, nil
				},
			}
			svc := newTestService(repo, &mockEntityTypeRepo{})
			entries, err := svc.GetBacklinksWithSnippets(context.Background(), "camp-1", "target-1", tt.role, "user-1", tt.canSeeGM)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 {
				t.Fatalf("got %d entries, want 1", len(entries))
			}
			if got := strings.Contains(entries[0].Snippet, hiddenName); got != tt.wantName {
				t.Errorf("snippet names the hidden page = %v, want %v (%q)", got, tt.wantName, entries[0].Snippet)
			}
			if !strings.Contains(entries[0].Snippet, "Target") {
				t.Errorf("snippet lost the mention it is about: %q", entries[0].Snippet)
			}
		})
	}
}
