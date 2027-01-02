package app

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/media"
)

// nightPictureAudience answers whether a campaign's players could open a
// picture, by the media server's own rule for a plain player.
type nightPictureAudience struct {
	files interface {
		GetByID(ctx context.Context, id string) (*media.MediaFile, error)
	}
	players interface {
		PlainPlayerCanOpen(ctx context.Context, file *media.MediaFile) (bool, error)
	}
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
	return a.players.PlainPlayerCanOpen(ctx, f)
}
