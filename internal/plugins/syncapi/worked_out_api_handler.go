package syncapi

import (
	"context"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// WorkedOutGroup is a heading players read with the lines under it.
type WorkedOutGroup struct {
	Heading string          `json:"heading"`
	Lines   []WorkedOutLine `json:"lines"`
}

// WorkedOutLine is one line players read. Page is left out when this member
// can't open the page it came from.
type WorkedOutLine struct {
	Body string    `json:"body"`
	Page string    `json:"page,omitempty"`
	At   time.Time `json:"at"`
}

// WorkedOutService reads what one member may see of what the party has worked
// out, implemented in internal/app over the mysteries service. on is false when
// the add-on is off.
type WorkedOutService interface {
	WorkedOut(ctx context.Context, campaignID string, v BoardViewer) (groups []WorkedOutGroup, on bool, err error)
}

// WorkedOutAPIHandler serves the "What we've worked out" block to the Foundry
// module, which shows it to the player it was read as.
type WorkedOutAPIHandler struct {
	svc         WorkedOutService
	campaignSvc campaigns.CampaignService
}

// NewWorkedOutAPIHandler creates the handler.
func NewWorkedOutAPIHandler(svc WorkedOutService, campaignSvc campaigns.CampaignService) *WorkedOutAPIHandler {
	return &WorkedOutAPIHandler{svc: svc, campaignSvc: campaignSvc}
}

// WithWorkedOut mounts the worked-out endpoint.
func WithWorkedOut(h *WorkedOutAPIHandler) func(*APIHandler) {
	return func(api *APIHandler) { api.workedOut = h }
}

// WorkedOut reads the block as the member named in ?user=, whose role is looked
// up here and never taken from the request.
// GET /api/v1/campaigns/:id/worked-out?user=<chronicleUserID>
// Every refusal about the member or the add-on is the same 404, so an answer
// says nothing about who is in the campaign.
func (h *WorkedOutAPIHandler) WorkedOut(c *echo.Context) error {
	if _, err := directorKeyUser(c, h.campaignSvc, "mysteries"); err != nil {
		return err
	}
	user := c.QueryParam("user")
	if user == "" {
		return apperror.NewBadRequest("user is required")
	}
	ctx, campaignID := c.Request().Context(), c.Param("id")
	gone := apperror.NewNotFound("nothing worked out to read")
	v, err := memberViewer(ctx, h.campaignSvc, campaignID, user)
	if err != nil {
		if apperror.SafeCode(err) == http.StatusNotFound {
			return gone
		}
		return err
	}
	groups, on, err := h.svc.WorkedOut(ctx, campaignID, v)
	if err != nil {
		return err
	}
	if !on {
		return gone
	}
	if groups == nil {
		groups = []WorkedOutGroup{}
	}
	return c.JSON(http.StatusOK, map[string]any{"data": groups})
}
