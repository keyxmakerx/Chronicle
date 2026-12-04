package syncapi

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// BoardViewer is who a tracker board is read as, in the terms the trackers
// plugin uses for its own Viewer; internal/app converts it so this plugin never
// imports trackers.
type BoardViewer struct {
	UserID         string
	MemberRole     int
	VisibilityRole int
	Director       bool
}

// TrackersBoardService reads every tracker a viewer may see, grouped by page,
// implemented in internal/app over the trackers service. Pages are opaque here
// and serialised as the service returns them.
type TrackersBoardService interface {
	Board(ctx context.Context, campaignID string, v BoardViewer) (pages any, total int, err error)
}

// TrackersBoardAPIHandler serves the trackers board to the Foundry module,
// which holds only the GM's key. Only the campaign owner or a co-DM may call
// it: the module may ask for a board as a named player, which it then shows to
// that player, so the key must be the Director's.
type TrackersBoardAPIHandler struct {
	svc         TrackersBoardService
	campaignSvc campaigns.CampaignService
}

// NewTrackersBoardAPIHandler creates the handler.
func NewTrackersBoardAPIHandler(svc TrackersBoardService, campaignSvc campaigns.CampaignService) *TrackersBoardAPIHandler {
	return &TrackersBoardAPIHandler{svc: svc, campaignSvc: campaignSvc}
}

// WithTrackersBoard mounts the board endpoint.
func WithTrackersBoard(h *TrackersBoardAPIHandler) func(*APIHandler) {
	return func(api *APIHandler) { api.trackersBoard = h }
}

// viewerOf builds the viewer for a campaign member the way the trackers
// routes do from a signed-in session: the real role, the visibility role
// (a DM grant counts as owner) and Director for the owner or a co-DM. A lookup
// that fails on the grant reads as not granted, the narrower reading.
func (h *TrackersBoardAPIHandler) viewerOf(ctx context.Context, campaignID, userID string) (BoardViewer, error) {
	return memberViewer(ctx, h.campaignSvc, campaignID, userID)
}

// memberViewer is viewerOf for any handler that reads as a named member.
func memberViewer(ctx context.Context, campaignSvc campaigns.CampaignService, campaignID, userID string) (BoardViewer, error) {
	member, err := campaignSvc.GetMember(ctx, campaignID, userID)
	if err != nil {
		if apperror.SafeCode(err) == http.StatusNotFound {
			return BoardViewer{}, apperror.NewNotFound("that user is not a member of this campaign")
		}
		return BoardViewer{}, apperror.NewInternal(err)
	}
	if member == nil {
		return BoardViewer{}, apperror.NewNotFound("that user is not a member of this campaign")
	}
	granted, gerr := campaignSvc.IsUserDmGranted(ctx, campaignID, userID)
	granted = gerr == nil && granted
	v := BoardViewer{UserID: userID, MemberRole: int(member.Role), VisibilityRole: int(member.Role)}
	if granted {
		v.VisibilityRole = int(campaigns.RoleOwner)
	}
	v.Director = member.Role >= campaigns.RoleOwner || granted
	return v, nil
}

// Board lists every tracker the chosen viewer may see.
// GET /api/v1/campaigns/:id/trackers/board[?user=<chronicleUserID>]
// Without user the viewer is the key's own user, a Director. Response:
// {"data": [{"page": {"id","name"}, "trackers": [tracker views, log empty,
// logCount kept]}], "total": N pages}; 404 when user is not a member.
func (h *TrackersBoardAPIHandler) Board(c *echo.Context) error {
	keyUser, err := directorKeyUser(c, h.campaignSvc, "trackers")
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	campaignID := c.Param("id")
	target := keyUser
	if u := c.QueryParam("user"); u != "" {
		target = u
	}
	v, err := h.viewerOf(ctx, campaignID, target)
	if err != nil {
		return err
	}
	pages, total, err := h.svc.Board(ctx, campaignID, v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"data": pages, "total": total})
}
