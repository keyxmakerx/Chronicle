package calendar

import (
	"context"
	"database/sql"
)

// EraVersionPictures names the pictures pages wear in another era, for the
// media list. Every era counts, begun or not: whether one is still secret
// depends on the calendar's date, and leaving a shown picture out of a picker
// costs little, while offering a secret one gives it away.
type EraVersionPictures struct{ DB *sql.DB }

// HiddenPictureUses implements media.HiddenPictureUses.
func (r EraVersionPictures) HiddenPictureUses(ctx context.Context, campaignID string) ([]string, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT COALESCE(v.image_path, ''), CASE WHEN v.entry_html LIKE '%/media/%' THEN v.entry_html ELSE '' END
		 FROM entity_era_versions v
		 JOIN calendar_eras er ON er.id = v.era_id
		 JOIN calendars c ON c.id = er.calendar_id
		 WHERE c.campaign_id = ?`, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var img, html string
		if err := rows.Scan(&img, &html); err != nil {
			return nil, err
		}
		out = append(out, img, html)
	}
	return out, rows.Err()
}
