package entities

import (
	"context"
	"database/sql"
	"fmt"
)

// MemberGrants removes the page and tag grants made to one person by name
// once they are no longer a member. The visibility rules match a grant by
// user id alone, and a signed-in non-member keeps that id on a public
// campaign, so a grant left behind would keep showing a removed player the
// pages shared with them.
type MemberGrants struct {
	db *sql.DB
}

// NewMemberGrants returns the grant cleaner over the campaign database.
func NewMemberGrants(db *sql.DB) *MemberGrants {
	return &MemberGrants{db: db}
}

// DropInCampaign deletes every grant to userID on the campaign's pages and
// tags. Run when a member leaves or is removed.
func (g *MemberGrants) DropInCampaign(ctx context.Context, campaignID, userID string) error {
	if _, err := g.db.ExecContext(ctx,
		`DELETE ep FROM entity_permissions ep
		 JOIN entities e ON e.id = ep.entity_id
		 WHERE e.campaign_id = ? AND ep.subject_type = 'user' AND ep.subject_id = ?`,
		campaignID, userID); err != nil {
		return fmt.Errorf("dropping a former member's page grants: %w", err)
	}
	if _, err := g.db.ExecContext(ctx,
		`DELETE tp FROM tag_permissions tp
		 JOIN tags t ON t.id = tp.tag_id
		 WHERE t.campaign_id = ? AND tp.subject_type = 'user' AND tp.subject_id = ?`,
		campaignID, userID); err != nil {
		return fmt.Errorf("dropping a former member's tag grants: %w", err)
	}
	return nil
}

// PruneNonMembers deletes grants by name to anyone who is not a member of
// the campaign the page or tag belongs to, and returns how many it removed.
// Removal now takes these rows with it; this clears the ones left by
// removals before that. It is idempotent.
func (g *MemberGrants) PruneNonMembers(ctx context.Context) (int64, error) {
	var total int64
	for _, q := range []string{
		`DELETE ep FROM entity_permissions ep
		 JOIN entities e ON e.id = ep.entity_id
		 LEFT JOIN campaign_members cm ON cm.campaign_id = e.campaign_id AND cm.user_id = ep.subject_id
		 WHERE ep.subject_type = 'user' AND cm.user_id IS NULL`,
		`DELETE tp FROM tag_permissions tp
		 JOIN tags t ON t.id = tp.tag_id
		 LEFT JOIN campaign_members cm ON cm.campaign_id = t.campaign_id AND cm.user_id = tp.subject_id
		 WHERE tp.subject_type = 'user' AND cm.user_id IS NULL`,
	} {
		res, err := g.db.ExecContext(ctx, q)
		if err != nil {
			return total, fmt.Errorf("pruning grants of non-members: %w", err)
		}
		n, _ := res.RowsAffected()
		total += n
	}
	return total, nil
}
