package sessions

// A night's picture opens it in the logbook. Somebody puts it there by hand;
// nothing here makes one.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// nightPictureRefused is one answer for a picture that doesn't exist, is
// another campaign's or is only on a hidden page, so it never tells a Scribe
// which of them it was.
const nightPictureRefused = "Players can't open that picture, so it can't go on a night. Choose another one."

// NightPictureStore keeps which picture belongs to which night.
type NightPictureStore interface {
	// Picture is the night's media id, "" for none.
	Picture(ctx context.Context, sessionID string) (string, error)
	// SetPicture sets it; "" clears it.
	SetPicture(ctx context.Context, sessionID, mediaID string) error
}

// PictureAudience tells whether any player of the campaign could open a
// picture. The logbook is one page for the whole table, so a night shows a
// picture to everyone or to nobody.
type PictureAudience interface {
	PlayersCanOpen(ctx context.Context, campaignID, mediaID string) (bool, error)
}

// SetNightPictures wires the nights' pictures. Without them no night has one
// and none can be set.
func (h *Handler) SetNightPictures(store NightPictureStore, audience PictureAudience) {
	h.pictures, h.pictureAudience = store, audience
}

// NightPictures is the NightPictureStore over the database.
type NightPictures struct {
	db *sql.DB
}

// NewNightPictures creates the store.
func NewNightPictures(db *sql.DB) *NightPictures { return &NightPictures{db: db} }

// Picture implements NightPictureStore.
func (r *NightPictures) Picture(ctx context.Context, sessionID string) (string, error) {
	var id string
	err := r.db.QueryRowContext(ctx, `SELECT COALESCE(picture_id, '') FROM sessions WHERE id = ?`, sessionID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reading a night's picture: %w", err)
	}
	return id, nil
}

// SetPicture implements NightPictureStore.
func (r *NightPictures) SetPicture(ctx context.Context, sessionID, mediaID string) error {
	if _, err := r.db.ExecContext(ctx, `UPDATE sessions SET picture_id = NULLIF(?, ''), updated_at = ? WHERE id = ?`,
		mediaID, time.Now().UTC(), sessionID); err != nil {
		return fmt.Errorf("saving a night's picture: %w", err)
	}
	return nil
}

// pictureShows reports whether a night's picture may be drawn. A page it is on
// can be hidden after it was chosen, so this is asked on every read, and a
// check that fails draws nothing.
func (h *Handler) pictureShows(ctx context.Context, campaignID, mediaID string) bool {
	if mediaID == "" || h.pictureAudience == nil {
		return false
	}
	ok, err := h.pictureAudience.PlayersCanOpen(ctx, campaignID, mediaID)
	if err != nil {
		slog.Warn("sessions: checking who may open a night's picture failed; it is left out",
			slog.String("campaign_id", campaignID), slog.Any("error", err))
		return false
	}
	return ok
}

// nightPictureView is the night's picture as its page offers it to a writer.
type nightPictureView struct {
	ID string
	// Hidden is a picture players can no longer open, which the logbook leaves out.
	Hidden bool
}

// nightPicture reads it for the night's page. A failure offers an empty one.
func (h *Handler) nightPicture(ctx context.Context, campaignID, sessionID string) nightPictureView {
	if h.pictures == nil {
		return nightPictureView{}
	}
	id, err := h.pictures.Picture(ctx, sessionID)
	if err != nil {
		slog.Warn("sessions: reading a night's picture failed", slog.String("session_id", sessionID), slog.Any("error", err))
	}
	return nightPictureView{ID: id, Hidden: id != "" && !h.pictureShows(ctx, campaignID, id)}
}

// SetNightPictureAPI sets or clears a night's picture. The body is the one the
// picture uploader sends: {"image_path": "<media id>"}, "" to clear.
// PUT /campaigns/:id/sessions/:sid/picture
func (h *Handler) SetNightPictureAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	night, err := h.requireSessionInCampaign(c, c.Param("sid"), cc.Campaign.ID)
	if err != nil {
		return err
	}
	if h.pictures == nil {
		return apperror.NewNotFound("page not found")
	}
	var req struct {
		ImagePath *string `json:"image_path"`
	}
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil || req.ImagePath == nil {
		return apperror.NewBadRequest("image_path is required")
	}
	ctx := c.Request().Context()
	if *req.ImagePath != "" && !h.pictureShows(ctx, cc.Campaign.ID, *req.ImagePath) {
		return apperror.NewBadRequest(nightPictureRefused)
	}
	if err := h.pictures.SetPicture(ctx, night.ID, *req.ImagePath); err != nil {
		return apperror.NewInternal(err)
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}
