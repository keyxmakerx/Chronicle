package entities

import (
	"context"
	"database/sql"
	"fmt"
)

// HiddenName is a page players can't open yet, by name.
type HiddenName struct{ ID, Name string }

// HiddenNames lists the pages of a campaign that are hidden from every player
// and would open to all of them if revealed, longest name first. It answers
// for the Director's team alone: the caller checks who is asking.
type HiddenNames interface {
	HiddenNames(ctx context.Context, campaignID string) ([]HiddenName, error)
}

// NewHiddenNames builds the reader.
func NewHiddenNames(db *sql.DB) HiddenNames { return &hiddenNames{db: db} }

type hiddenNames struct{ db *sql.DB }

// Left out: a page in a category hidden as a whole, which revealing would not
// open; one a tag already opens to someone; and a name two pages share, or one
// too short, since the words may not mean this page.
func (h *hiddenNames) HiddenNames(ctx context.Context, campaignID string) ([]HiddenName, error) {
	rows, err := h.db.QueryContext(ctx, `SELECT e.id, e.name FROM entities e
		WHERE e.campaign_id = ? AND e.visibility = 'default' AND e.is_private = TRUE
		  AND CHAR_LENGTH(TRIM(e.name)) >= 3`+shopGoodClause(ShopGoodsHide)+liveOnly+dmOnlyTypeClause+`
		  AND NOT EXISTS (SELECT 1 FROM entity_tags etg
			JOIN tag_permissions tp ON tp.tag_id = etg.tag_id WHERE etg.entity_id = e.id)
		  AND e.name IN (SELECT o.name FROM entities o
			WHERE o.campaign_id = ? AND o.deleted_at IS NULL GROUP BY o.name HAVING COUNT(*) = 1)
		ORDER BY CHAR_LENGTH(e.name) DESC, e.name`, campaignID, campaignID)
	if err != nil {
		return nil, fmt.Errorf("listing hidden names: %w", err)
	}
	defer rows.Close()
	var out []HiddenName
	for rows.Next() {
		var n HiddenName
		if err := rows.Scan(&n.ID, &n.Name); err != nil {
			return nil, fmt.Errorf("scanning hidden name: %w", err)
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
