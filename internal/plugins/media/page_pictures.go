package media

import (
	"context"
	"fmt"
)

// PagePictures says which pictures a page shows a reader who may open it: a
// page's layout can keep its picture for the Director's team. uses is the
// media ids each page uses, by page id, and so is the answer.
type PagePictures interface {
	ShownPictures(ctx context.Context, campaignID string, uses map[string][]string, role int, userID string) (map[string]map[string]bool, error)
}

// SetPagePictures wires the rule. app/routes.go gives the handler and the
// service the same one.
func (h *Handler) SetPagePictures(p PagePictures) { h.pagePictures = p }

// SetPagePictures is Handler.SetPagePictures for the merge decision.
func (s *mediaService) SetPagePictures(p PagePictures) { s.pagePictures = p }

// pagesShowing returns which of the pages that use a file both are open to the
// reader and show it to them. Both questions are always asked about every
// page, so a refusal takes the same lookups whichever of them it came from.
func pagesShowing(ctx context.Context, pages EntityVisibilityFilter, pictures PagePictures, campaignID, mediaID string, pageIDs []string, role int, userID string) (map[string]bool, error) {
	if pages == nil {
		return nil, fmt.Errorf("media: entity visibility filter not configured")
	}
	viewable, err := pages.FilterViewableEntityIDs(ctx, campaignID, pageIDs, role, userID)
	if err != nil || pictures == nil {
		return viewable, err
	}
	uses := make(map[string][]string, len(pageIDs))
	for _, id := range pageIDs {
		uses[id] = []string{mediaID}
	}
	shown, err := pictures.ShownPictures(ctx, campaignID, uses, role, userID)
	if err != nil {
		return nil, fmt.Errorf("reading what pages show: %w", err)
	}
	out := make(map[string]bool, len(pageIDs))
	for _, id := range pageIDs {
		out[id] = viewable[id] && shown[id][mediaID]
	}
	return out, nil
}
