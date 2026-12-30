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
	// Picture is the night's media id, "" for none. slot is the night's
	// record: "" for the row's own, else a date (see recapSlot).
	Picture(ctx context.Context, sessionID, slot string) (string, error)
	// SetPicture sets it on the night resolved as target; "" clears it.
	SetPicture(ctx context.Context, sessionID string, night NightTarget, mediaID string) error
	// RestorePicture puts a backup's picture on the record it names. It does
	// not ask that slot is still one of the series' nights, because a backup
	// holds nights the series has since moved away from.
	RestorePicture(ctx context.Context, sessionID, slot, mediaID string) error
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
func (r *NightPictures) Picture(ctx context.Context, sessionID, slot string) (string, error) {
	q, args := `SELECT COALESCE(picture_id, '') FROM sessions WHERE id = ?`, []any{sessionID}
	if slot != "" {
		q = `SELECT COALESCE(picture_id, '') FROM session_night_recaps WHERE session_id = ? AND night_date = ?`
		args = append(args, slot)
	}
	var id string
	err := r.db.QueryRowContext(ctx, q, args...).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reading a night's picture: %w", err)
	}
	return id, nil
}

// SetPicture implements NightPictureStore.
func (r *NightPictures) SetPicture(ctx context.Context, sessionID string, night NightTarget, mediaID string) error {
	return writeNight(ctx, r.db, sessionID, night, func(tx *sql.Tx, slot string) error {
		return writePicture(ctx, tx, sessionID, slot, mediaID)
	})
}

// RestorePicture implements NightPictureStore.
func (r *NightPictures) RestorePicture(ctx context.Context, sessionID, slot, mediaID string) error {
	return writePicture(ctx, r.db, sessionID, slot, mediaID)
}

func writePicture(ctx context.Context, db execer, sessionID, slot, mediaID string) error {
	now := time.Now().UTC()
	var err error
	if slot == "" {
		_, err = db.ExecContext(ctx, `UPDATE sessions SET picture_id = NULLIF(?, ''), updated_at = ? WHERE id = ?`,
			mediaID, now, sessionID)
	} else {
		_, err = db.ExecContext(ctx,
			`INSERT INTO session_night_recaps (session_id, night_date, picture_id, created_at, updated_at)
			 VALUES (?, ?, NULLIF(?, ''), ?, ?)
			 ON DUPLICATE KEY UPDATE picture_id = VALUES(picture_id), updated_at = VALUES(updated_at)`,
			sessionID, slot, mediaID, now, now)
	}
	if err != nil {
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
	// Query names the night on the save endpoint (see logbookTools.Query).
	Query string
}

// nightPicture reads it for the night's chapter. A failure offers an empty one.
func (h *Handler) nightPicture(ctx context.Context, campaignID, sessionID, slot string) nightPictureView {
	if h.pictures == nil {
		return nightPictureView{}
	}
	id, err := h.pictures.Picture(ctx, sessionID, slot)
	if err != nil {
		slog.Warn("sessions: reading a night's picture failed", slog.String("session_id", sessionID), slog.Any("error", err))
	}
	return nightPictureView{ID: id, Hidden: id != "" && !h.pictureShows(ctx, campaignID, id)}
}

// SetNightPictureAPI sets or clears a night's picture. The body is the one the
// picture uploader sends: {"image_path": "<media id>"}, "" to clear.
// PUT /campaigns/:id/sessions/:sid/picture[?date=YYYY-MM-DD]
func (h *Handler) SetNightPictureAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	night, err := h.requireSessionInCampaign(c, c.Param("sid"), cc.Campaign.ID)
	if err != nil {
		return err
	}
	if h.pictures == nil {
		return apperror.NewNotFound("page not found")
	}
	ctx := c.Request().Context()
	date := c.QueryParam("date")
	if _, err := h.svc.ResolveNight(ctx, night, date); err != nil {
		return err
	}
	var req struct {
		ImagePath *string `json:"image_path"`
	}
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil || req.ImagePath == nil {
		return apperror.NewBadRequest("image_path is required")
	}
	if *req.ImagePath != "" && !h.pictureShows(ctx, cc.Campaign.ID, *req.ImagePath) {
		return apperror.NewBadRequest(nightPictureRefused)
	}
	// The first accept uses the night already loaded; a second reads it again.
	loaded := night
	err = saveNight(func() (NightTarget, error) {
		s := loaded
		loaded = nil
		if s == nil {
			again, err := h.requireSessionInCampaign(c, night.ID, cc.Campaign.ID)
			if err != nil {
				return NightTarget{}, err
			}
			s = again
		}
		if _, err := h.svc.ResolveNight(ctx, s, date); err != nil {
			return NightTarget{}, err
		}
		return targetOf(s, date), nil
	}, func(target NightTarget) error {
		return h.pictures.SetPicture(ctx, night.ID, target, *req.ImagePath)
	})
	var app *apperror.AppError
	if errors.As(err, &app) {
		return err
	}
	if err != nil {
		return apperror.NewInternal(err)
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}
