package media

import (
	"context"
	"errors"
	"log/slog"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/labstack/echo/v5"
)

// viewableWalkPage is the chunk size when the full list is walked to filter it.
const viewableWalkPage = 100

// isDirectorUser reports whether the user sees Director-only content in the
// campaign (the owner, or a member promoted by a DM grant). Fails closed: an
// unwired checker is not a Director.
func (h *Handler) isDirectorUser(campaignID, userID string) bool {
	return userID != "" && h.viewerVisibilityRole(campaignID, userID) >= int(campaigns.RoleOwner)
}

// checkSessionSignedAccess applies the page-visibility rule to a request whose
// valid signature is bound to a signed-in session. Directors and site admins
// are unchanged, except for a note picture, which its notes alone decide for
// everyone, as they do without a signature. Fails closed with the generic 404.
func (h *Handler) checkSessionSignedAccess(c *echo.Context, file *MediaFile) error {
	userID := auth.GetUserID(c)
	if file.IsNotePicture() {
		allowed, err := h.checkNoteImageAccess(c.Request().Context(), file, userID)
		if err != nil {
			slog.Error("media: note picture access check failed for a signed link; denying access",
				slog.String("file_id", file.ID), slog.Any("error", err))
		}
		if err != nil || !allowed {
			return apperror.NewNotFound("media file not found")
		}
		return nil
	}
	if userID == "" || file.CampaignID == nil || h.isDirectorUser(*file.CampaignID, userID) {
		return nil
	}
	if session := auth.GetSession(c); session != nil && session.IsAdmin {
		return nil
	}
	allowed, err := h.checkEntityScopedAccess(c.Request().Context(), file, userID)
	if err != nil {
		slog.Error("media: entity-scoped access check failed for a signed link; denying access",
			slog.String("file_id", file.ID), slog.Any("error", err))
		return apperror.NewNotFound("media file not found")
	}
	if !allowed {
		return apperror.NewNotFound("media file not found")
	}
	return nil
}

// MemberCanOpen reports whether one member may open one picture by the same
// rule the media server applies to an unsigned request. A Director may open
// any; for anyone else a used picture needs a page they may see. A caller
// about to mint a cookieless link for the member asks this first, since the
// link skips the media server's own check. Any failure refuses.
func (h *Handler) MemberCanOpen(ctx context.Context, file *MediaFile, userID string) (bool, error) {
	if file == nil || file.CampaignID == nil || userID == "" {
		return false, nil
	}
	if h.isDirectorUser(*file.CampaignID, userID) {
		return true, nil
	}
	return h.checkEntityScopedAccess(ctx, file, userID)
}

// ListViewableMedia is the campaign's picture list for one member, paged, with
// only the pictures that member may open by the media server's rule and that a
// page shows them. A Director gets the plain list. For
// anyone else the whole list is walked and filtered before paging, so totals
// and pages stay right and nothing is capped. Any failure refuses the list.
func (h *Handler) ListViewableMedia(ctx context.Context, campaignID, userID string, hidden []string, page, perPage int) ([]MediaFile, int, error) {
	list := func(p, pp int) ([]MediaFile, int, error) {
		if len(hidden) == 0 {
			return h.service.ListCampaignMedia(ctx, campaignID, p, pp)
		}
		return h.service.ListCampaignMediaExcluding(ctx, campaignID, hidden, p, pp)
	}
	if h.isDirectorUser(campaignID, userID) {
		return list(page, perPage)
	}
	if h.memberChecker == nil || h.entityVisibility == nil {
		return nil, 0, errors.New("media: access checks not configured")
	}
	idx, err := h.service.ReferencingEntities(ctx, campaignID)
	if err != nil {
		return nil, 0, err
	}
	var entityIDs []string
	for _, ids := range idx {
		entityIDs = append(entityIDs, ids...)
	}
	viewable := map[string]bool{}
	// shown is nil while no rule is wired: a page then shows all it uses.
	var shown map[string]map[string]bool
	if len(entityIDs) > 0 {
		role := h.viewerVisibilityRole(campaignID, userID)
		if viewable, err = h.entityVisibility.FilterViewableEntityIDs(ctx, campaignID, entityIDs, role, userID); err != nil {
			return nil, 0, err
		}
		if h.pagePictures != nil {
			uses := map[string][]string{}
			for mediaID, ids := range idx {
				for _, id := range ids {
					if viewable[id] {
						uses[id] = append(uses[id], mediaID)
					}
				}
			}
			if shown, err = h.pagePictures.ShownPictures(ctx, campaignID, uses, role, userID); err != nil {
				return nil, 0, err
			}
		}
	}
	member := h.memberChecker.IsCampaignMember(campaignID, userID)
	// An unused picture is open to members; a used one needs at least one page
	// that is open to the viewer and shows it to them. The second half is
	// stricter than checkEntityScopedAccess, which asks only for an open page.
	// A picture used only where players are not told about it is not unused, so
	// it is left out too, except for the person who uploaded it. Opening one by
	// its id is still the media server's rule alone: such a picture may also be
	// shown somewhere that isn't a page.
	secret, err := h.hiddenUseIDs(ctx, campaignID)
	if err != nil {
		return nil, 0, err
	}
	mayOpen := func(f MediaFile) bool {
		ids := idx[f.ID]
		if len(ids) == 0 {
			return member && (!secret[f.ID] || f.UploadedBy == userID)
		}
		for _, eid := range ids {
			if viewable[eid] && (h.pagePictures == nil || shown[eid][f.ID]) {
				return true
			}
		}
		return false
	}
	var visible []MediaFile
	for p := 1; ; p++ {
		files, total, err := list(p, viewableWalkPage)
		if err != nil {
			return nil, 0, err
		}
		for i := range files {
			if mayOpen(files[i]) {
				visible = append(visible, files[i])
			}
		}
		if len(files) == 0 || p*viewableWalkPage >= total {
			break
		}
	}
	start := (page - 1) * perPage
	if start >= len(visible) {
		return []MediaFile{}, len(visible), nil
	}
	end := start + perPage
	if end > len(visible) {
		end = len(visible)
	}
	return visible[start:end], len(visible), nil
}
