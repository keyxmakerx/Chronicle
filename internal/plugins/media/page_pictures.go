package media

import "context"

// PagePictures says which pictures a page shows a reader who may open it: a
// page's layout can keep its picture for the Director's team. uses is the
// media ids each page uses, by page id, and so is the answer.
type PagePictures interface {
	ShownPictures(ctx context.Context, campaignID string, uses map[string][]string, role int, userID string) (map[string]map[string]bool, error)
}

// SetPagePictures wires the rule for the picture list.
func (h *Handler) SetPagePictures(p PagePictures) { h.pagePictures = p }
