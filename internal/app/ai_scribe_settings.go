package app

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/records"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// The settings only the owner changes by hand, each behind the same route
// the UI uses: the People page's role menu, a category's "new pages" choice
// and the campaign's default for new pages. They sit with the sidebar menu's
// kinds, which are owner-only in the same way.
func init() {
	addAIKinds(186, func(d *aiDeps) []records.Kind {
		out := []records.Kind{
			records.MemberRoleKind{Svc: d.Campaigns, Audit: d.AuditLog},
			records.CampaignDefaultKind{Svc: d.Campaigns},
		}
		if d.Entities != nil {
			menu := aiMenuAdapter{campaigns: d.Campaigns, types: d.Entities}
			out = append(out, records.CategoryNewPagesKind{Svc: aiNewPagesAdapter{owners: menu, types: d.Entities}})
		}
		return out
	})
}

// aiNewPagesAdapter implements records.NewPagesAPI over the entities
// service's category update, the one the category settings form calls.
type aiNewPagesAdapter struct {
	owners interface {
		IsOwner(ctx context.Context, campaignID, userID string) (bool, error)
	}
	types interface {
		GetEntityTypes(ctx context.Context, campaignID string) ([]entities.EntityType, error)
		UpdateEntityType(ctx context.Context, id int, input entities.UpdateEntityTypeInput) (*entities.EntityType, error)
	}
}

var _ records.NewPagesAPI = aiNewPagesAdapter{}

func (a aiNewPagesAdapter) IsOwner(ctx context.Context, campaignID, userID string) (bool, error) {
	return a.owners.IsOwner(ctx, campaignID, userID)
}

func (a aiNewPagesAdapter) Categories(ctx context.Context, campaignID string) ([]entities.EntityType, error) {
	return a.types.GetEntityTypes(ctx, campaignID)
}

// SetNewPagesHidden sends only the one field, so nothing else about the
// category is rewritten.
func (a aiNewPagesAdapter) SetNewPagesHidden(ctx context.Context, _ string, typeID int, hidden *bool) error {
	in := entities.UpdateEntityTypeInput{NewPagesHidden: patch.Null[bool]()}
	if hidden != nil {
		in.NewPagesHidden = patch.Of(*hidden)
	}
	_, err := a.types.UpdateEntityType(ctx, typeID, in)
	return err
}
