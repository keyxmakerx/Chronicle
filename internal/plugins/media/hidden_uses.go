package media

import (
	"context"
	"database/sql"
	"fmt"
)

// HiddenPictureUses finds pictures used somewhere players are not told about
// and no page's own fields show. Values are as stored: an image path, or text
// that embeds pictures. Each plugin answers for its own tables.
type HiddenPictureUses interface {
	HiddenPictureUses(ctx context.Context, campaignID string) ([]string, error)
}

// AddHiddenPictureUses adds one source of pictures ListViewableMedia must not
// offer as unused.
func (h *Handler) AddHiddenPictureUses(src HiddenPictureUses) {
	h.hiddenUses = append(h.hiddenUses, src)
}

// hiddenUseIDs is the media ids every source names. An error refuses the list.
func (h *Handler) hiddenUseIDs(ctx context.Context, campaignID string) (map[string]bool, error) {
	ids := map[string]bool{}
	for _, src := range h.hiddenUses {
		values, err := src.HiddenPictureUses(ctx, campaignID)
		if err != nil {
			return nil, fmt.Errorf("reading hidden picture uses: %w", err)
		}
		for _, v := range values {
			for _, id := range mediaIDsInPath(v) {
				ids[id] = true
			}
			for _, m := range mediaPathInHTML.FindAllStringSubmatch(v, -1) {
				ids[m[1]] = true
			}
		}
	}
	return ids, nil
}

// directorPictureUses reads the core tables: Director-only posts and tags.
type directorPictureUses struct{ db *sql.DB }

// NewDirectorPictureUses is the media plugin's own HiddenPictureUses.
func NewDirectorPictureUses(db *sql.DB) HiddenPictureUses { return directorPictureUses{db: db} }

func (r directorPictureUses) HiddenPictureUses(ctx context.Context, campaignID string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT entry_html FROM entity_posts
		 WHERE campaign_id = ? AND is_private = TRUE AND entry_html LIKE '%/media/%'
		 UNION ALL
		 SELECT image_path FROM tags WHERE campaign_id = ? AND dm_only = TRUE AND image_path <> ''`,
		campaignID, campaignID)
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
