package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/media"
)

// nightPictureAudience answers whether a campaign's players may be shown a
// picture: by the media server's own rule for a plain player, and by what the
// pages that use it show a player.
type nightPictureAudience struct {
	files interface {
		GetByID(ctx context.Context, id string) (*media.MediaFile, error)
		FindReferences(ctx context.Context, campaignID, mediaID string) ([]media.MediaRef, error)
	}
	players interface {
		PlainPlayerCanOpen(ctx context.Context, file *media.MediaFile) (bool, error)
	}
	pages nightPicturePages
}

// nightPicturePages is what the audience asks about pages. EntityService is one.
type nightPicturePages interface {
	entities.PageServer
	GetByID(ctx context.Context, id string) (*entities.Entity, error)
	GetEntityTypes(ctx context.Context, campaignID string) ([]entities.EntityType, error)
	FilterViewableEntityIDs(ctx context.Context, campaignID string, entityIDs []string, role int, userID string) (map[string]bool, error)
}

// PlayersCanOpen implements sessions.PictureAudience. A missing file, another
// campaign's or one that is not a picture is a plain no.
func (a *nightPictureAudience) PlayersCanOpen(ctx context.Context, campaignID, mediaID string) (bool, error) {
	f, err := a.files.GetByID(ctx, mediaID)
	var app *apperror.AppError
	if errors.As(err, &app) && app.Code == http.StatusNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if f == nil || f.CampaignID == nil || *f.CampaignID != campaignID || !strings.HasPrefix(f.MimeType, "image/") {
		return false, nil
	}
	if ok, err := a.players.PlainPlayerCanOpen(ctx, f); err != nil || !ok {
		return false, err
	}
	return a.someShowIt(ctx, campaignID, mediaID)
}

// someShowIt reports whether no page uses the picture, or at least one shows
// it to a plain player. A page can be open to players and still keep the
// picture for the Director's team, by its layout or as a secret in its text.
func (a *nightPictureAudience) someShowIt(ctx context.Context, campaignID, mediaID string) (bool, error) {
	refs, err := a.files.FindReferences(ctx, campaignID, mediaID)
	if err != nil {
		return false, fmt.Errorf("finding the pages that use a picture: %w", err)
	}
	if len(refs) == 0 {
		return true, nil
	}
	ids := make([]string, 0, len(refs))
	for _, r := range refs {
		ids = append(ids, r.EntityID)
	}
	viewable, err := a.pages.FilterViewableEntityIDs(ctx, campaignID, ids, permissions.RolePlayer, "")
	if err != nil {
		return false, fmt.Errorf("filtering the pages that use a picture: %w", err)
	}
	types, err := a.pages.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return false, fmt.Errorf("reading categories for a picture: %w", err)
	}
	for id, ok := range viewable {
		if !ok {
			continue
		}
		page, err := a.pages.GetByID(ctx, id)
		if err != nil {
			return false, fmt.Errorf("reading a page that uses a picture: %w", err)
		}
		// A reference that isn't on the page itself is in one of its open posts.
		if !pageHolds(page, mediaID) {
			if !a.pages.KeptFromPlayers(ctx, entities.PostsBlock, page)[page.ID] {
				return true, nil
			}
			continue
		}
		entities.ServePages(ctx, a.pages, campaignID, permissions.RolePlayer, "", types, page)
		if pageHolds(page, mediaID) {
			return true, nil
		}
	}
	return false, nil
}

// pageHolds reports whether a page, as stored or as served to a reader, has a
// picture in any of the places media references are found.
func pageHolds(e *entities.Entity, mediaID string) bool {
	for _, s := range []*string{e.ImagePath, e.CoverImagePath, e.EntryHTML, e.PlayerNotesHTML} {
		if s != nil && strings.Contains(*s, mediaID) {
			return true
		}
	}
	return strings.Contains(fmt.Sprint(e.FieldsData), mediaID)
}
