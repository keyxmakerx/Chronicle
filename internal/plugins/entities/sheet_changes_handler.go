package entities

import (
	"fmt"
	"log/slog"
	"strconv"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// sheet_changes_handler.go is the Directors' side of the sheet changes that
// wait for review: the section on the Characters page and its two answers.
// The player's side is the Foundry module, which shows the stored number
// again and says the change went to the Director (sheet_changes.go).

// SetSheetChanges wires the review queue. Without it the section is left out.
func (h *Handler) SetSheetChanges(s *SheetChangeService) { h.sheetChanges = s }

// SheetReviewView is the Directors' "Waiting for review" section; nil for
// everyone else and when nothing waits.
type SheetReviewView struct {
	CampaignID string
	CSRFToken  string
	Rows       []SheetReviewRow
}

// SheetReviewRow is one waiting change as a Director reads it.
type SheetReviewRow struct {
	ID       int64
	EntityID string
	Line     string
}

// sheetReviewSection gathers the section. A failed read leaves it out.
func (h *Handler) sheetReviewSection(c *echo.Context, cc *campaigns.CampaignContext) *SheetReviewView {
	if h.sheetChanges == nil || !cc.CanAuthorDmOnly() {
		return nil
	}
	list, err := h.sheetChanges.Waiting(c.Request().Context(), cc.Campaign.ID)
	if err != nil {
		slog.Warn("cast page: sheet changes failed", slog.String("campaign_id", cc.Campaign.ID), slog.Any("error", err))
		return nil
	}
	if len(list) == 0 {
		return nil
	}
	v := &SheetReviewView{CampaignID: cc.Campaign.ID, CSRFToken: middleware.GetCSRFToken(c)}
	for _, q := range list {
		v.Rows = append(v.Rows, SheetReviewRow{ID: q.ID, EntityID: q.EntityID, Line: q.Line()})
	}
	return v
}

// answerSheetChange is the shared body of the two answers: Directors only,
// anyone else is answered as if the route were absent.
func (h *Handler) answerSheetChange(c *echo.Context, approve bool) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if h.sheetChanges == nil || !cc.CanAuthorDmOnly() {
		return apperror.NewNotFound("page not found")
	}
	id, err := strconv.ParseInt(c.Param("rid"), 10, 64)
	if err != nil || id <= 0 {
		return apperror.NewBadRequest("invalid request id")
	}
	ctx := c.Request().Context()
	by := auth.GetUserID(c)
	var ch *SheetChange
	if approve {
		ch, err = h.sheetChanges.Approve(ctx, cc.Campaign.ID, id, by)
	} else {
		ch, err = h.sheetChanges.TurnDown(ctx, cc.Campaign.ID, id, by)
	}
	if err != nil {
		return err
	}
	if approve {
		return h.castClaimedPage(c, cc, fmt.Sprintf("Approved. %s is now %s.", ch.FieldLabelOrKey()+" on "+ch.EntityName, sheetValueText(ch.New)))
	}
	return h.castClaimedPage(c, cc, fmt.Sprintf("Turned down. %s stays %s.", ch.FieldLabelOrKey()+" on "+ch.EntityName, sheetValueText(ch.Old)))
}

// ApproveSheetChange stores a player's number and publishes it like any edit.
//
// Route: POST /campaigns/:id/characters/sheet-changes/:rid/approve
func (h *Handler) ApproveSheetChange(c *echo.Context) error { return h.answerSheetChange(c, true) }

// TurnDownSheetChange leaves the hero's number as it is.
//
// Route: POST /campaigns/:id/characters/sheet-changes/:rid/turn-down
func (h *Handler) TurnDownSheetChange(c *echo.Context) error { return h.answerSheetChange(c, false) }
