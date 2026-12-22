// page_private_test.go pins who may set a new page private and
// that saving a page never makes it public by accident:
//
//   1. EntityCreateFormComponent renders no `<input ... id="is_private" ...>`
//      checkbox; a sentence says who sees the page.
//
//   2. The Update service keeps the page's current IsPrivate when
//      input.IsPrivate is nil, so a save that says nothing about it changes
//      nothing.

package entities

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// TestEntityCreateFormComponent_NoIsPrivateCheckbox pins that the create form
// never brings back the legacy DM-only checkbox. The sentence under the name
// replaces it; the hidden is_private field it writes is the one the Create
// handler reads, and only people who may change it get one.
func TestEntityCreateFormComponent_NoIsPrivateCheckbox(t *testing.T) {
	entityTypes := []EntityType{{ID: 1, Name: "Character", Enabled: true}}
	for _, tc := range []struct {
		name      string
		role      campaigns.Role
		wantField bool
	}{
		{"owner", campaigns.RoleOwner, true},
		{"scribe", campaigns.RoleScribe, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cc := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1", Name: "Test"}, MemberRole: tc.role}
			var buf bytes.Buffer
			if err := EntityCreateFormComponent(cc, entityTypes, 1, nil, nil, "", "csrf", "", NewPageDraft{}).Render(context.Background(), &buf); err != nil {
				t.Fatalf("render failed: %v", err)
			}
			html := buf.String()
			if strings.Contains(html, `type="checkbox" id="is_private"`) || strings.Contains(html, `Private (visible to GM only)`) {
				t.Errorf("create form re-introduced the legacy DM-only checkbox")
			}
			if got := strings.Contains(html, `name="is_private"`); got != tc.wantField {
				t.Errorf("is_private field present = %v, want %v", got, tc.wantField)
			}
			if strings.Contains(html, `data-widget="permissions"`) {
				t.Errorf("create form should say who sees the page in a sentence, not mount the corner chip")
			}
		})
	}
}

// TestUpdate_PreservesIsPrivateWhenInputNil pins that when the
// form/metadata handlers omit is_private (UpdateEntityInput.IsPrivate ==
// nil), the service keeps the entity's existing IsPrivate value — otherwise
// every entity-title save silently flips it to public.
func TestUpdate_PreservesIsPrivateWhenInputNil(t *testing.T) {
	entityRepo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
			return &Entity{
				ID:         "ent-1",
				CampaignID: "camp-1",
				Name:       "Gandalf",
				Slug:       "gandalf",
				IsPrivate:  true, // entity was private before the save.
			}, nil
		},
	}

	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	entity, err := svc.Update(context.Background(), "ent-1", UpdateEntityInput{
		Name: patch.Of("Gandalf the White"),
		// IsPrivate intentionally nil — same shape the form/metadata
		// handlers produce now that the UI toggle is gone.
	})
	if err != nil {
		t.Fatalf("Update returned unexpected error: %v", err)
	}
	if !entity.IsPrivate {
		t.Errorf("Update flipped IsPrivate from true→false when input.IsPrivate was nil; the dispatch's data-disclosure guard regressed")
	}
}

// TestUpdate_SetsIsPrivateWhenInputNonNil pins the other half: the
// permissions API (and syncapi callers that still write through
// UpdateEntityInput) must be able to set IsPrivate explicitly. A
// regression that ignored a non-nil pointer would mean Foundry sync
// and the /permissions endpoint silently dropped writes.
func TestUpdate_SetsIsPrivateWhenInputNonNil(t *testing.T) {
	entityRepo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
			return &Entity{
				ID:         "ent-1",
				CampaignID: "camp-1",
				Name:       "Gandalf",
				Slug:       "gandalf",
				IsPrivate:  false,
			}, nil
		},
	}

	priv := true
	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	entity, err := svc.Update(context.Background(), "ent-1", UpdateEntityInput{
		Name:      patch.Of("Gandalf"),
		IsPrivate: &priv,
	})
	if err != nil {
		t.Fatalf("Update returned unexpected error: %v", err)
	}
	if !entity.IsPrivate {
		t.Errorf("Update ignored non-nil input.IsPrivate; expected IsPrivate=true after explicit set")
	}
}
