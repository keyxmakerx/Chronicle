package maps

import (
	"context"
	"database/sql"
)

// HiddenTokenPictures names the pictures of hidden tokens, for the media list:
// a Scribe's picture picker must not offer an ambush's art as unused.
type HiddenTokenPictures struct{ DB *sql.DB }

// HiddenPictureUses implements media.HiddenPictureUses.
func (r HiddenTokenPictures) HiddenPictureUses(ctx context.Context, campaignID string) ([]string, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT t.image_path FROM map_tokens t JOIN maps m ON m.id = t.map_id
		 WHERE m.campaign_id = ? AND t.is_hidden = TRUE AND COALESCE(t.image_path, '') <> ''`, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
