package entities

import (
	"context"
	"errors"
	"testing"
)

// TestClone_KeepsCustomVisibility pins that a copy of a page shared with
// chosen people is shared with the same people, and is created private so a
// failed grant copy leaves it hidden instead of open to every player. A plain
// page's copy keeps its privacy as before.
func TestClone_KeepsCustomVisibility(t *testing.T) {
	grants := []EntityPermission{
		{EntityID: "src", SubjectType: SubjectUser, SubjectID: "u-bryn", Permission: PermView},
	}
	tests := []struct {
		name        string
		source      Entity
		setErr      error
		wantPrivate bool
		wantGrants  int
		wantVis     VisibilityMode
		wantHidden  bool
	}{
		{"custom page", Entity{Visibility: VisibilityCustom}, nil, true, 1, VisibilityCustom, false},
		{"custom page, grant copy fails", Entity{Visibility: VisibilityCustom}, errors.New("db down"), true, -1, "", false},
		{"public page", Entity{Visibility: VisibilityDefault}, nil, false, -1, "", false},
		{"private page", Entity{Visibility: VisibilityDefault, IsPrivate: true}, nil, true, -1, "", false},
		{"hidden page that was shared", Entity{Visibility: VisibilityDefault, IsPrivate: true}, nil, true, 1, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := tt.source
			src.ID, src.CampaignID, src.Name = "src", "camp-1", "Secret Lair"
			var created *Entity
			repo := &mockEntityRepo{
				findByIDFn: func(_ context.Context, _ string) (*Entity, error) { e := src; return &e, nil },
				createFn:   func(_ context.Context, e *Entity) error { created = e; return nil },
			}
			gotGrants, gotVis, gotHidden := -1, VisibilityMode(""), false
			perms := &mockPermissionRepo{
				listByEntityFn: func(_ context.Context, id string) ([]EntityPermission, error) {
					if id != "src" {
						t.Errorf("grants read from %q, want the source page", id)
					}
					if src.Visibility == VisibilityDefault && !tt.wantHidden {
						return nil, nil
					}
					return grants, nil
				},
				setPermissionsFn: func(_ context.Context, _ string, g []PermissionGrant) error {
					if tt.setErr != nil {
						return tt.setErr
					}
					gotGrants = len(g)
					return nil
				},
				updateVisibilityFn: func(_ context.Context, _ string, v VisibilityMode) error { gotVis = v; return nil },
			}
			perms.hideSharedFn = func(context.Context, string) error { gotHidden = true; return nil }
			svc := NewEntityService(repo, &mockEntityTypeRepo{}, perms)
			if _, err := svc.Clone(context.Background(), "camp-1", "u-owner", "src"); err != nil {
				t.Fatal(err)
			}
			if created == nil || created.IsPrivate != tt.wantPrivate {
				t.Errorf("copy created private = %v, want %v", created != nil && created.IsPrivate, tt.wantPrivate)
			}
			if gotHidden != tt.wantHidden {
				t.Errorf("copy hidden again = %v, want %v", gotHidden, tt.wantHidden)
			}
			if gotGrants != tt.wantGrants || gotVis != tt.wantVis {
				t.Errorf("grants copied = %d, visibility = %q; want %d, %q", gotGrants, gotVis, tt.wantGrants, tt.wantVis)
			}
		})
	}
}
