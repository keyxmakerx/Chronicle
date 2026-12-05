package syncapi

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// RollTablesAPIService is the campaign's rolling tables as the sync API needs
// them, implemented in internal/app so this plugin never imports rolltables.
// Results are opaque here and serialised as the service returns them.
type RollTablesAPIService interface {
	// List describes each table by size, never by its text.
	List(ctx context.Context, campaignID string) (tables any, err error)
	// Roll draws one entry from a table on the server.
	Roll(ctx context.Context, campaignID, tableID string) (result any, err error)
}

// RollTablesAPIHandler lets the Foundry GM client list and roll the
// campaign's tables. Owner or co-DM only: a table may be Director-only, and
// the roll happens here so the table's text never has to travel to Foundry.
type RollTablesAPIHandler struct {
	svc         RollTablesAPIService
	campaignSvc campaigns.CampaignService
}

// NewRollTablesAPIHandler creates the handler.
func NewRollTablesAPIHandler(svc RollTablesAPIService, campaignSvc campaigns.CampaignService) *RollTablesAPIHandler {
	return &RollTablesAPIHandler{svc: svc, campaignSvc: campaignSvc}
}

// WithRollTables mounts the rolling-table endpoints.
func WithRollTables(h *RollTablesAPIHandler) func(*APIHandler) {
	return func(api *APIHandler) { api.rollTables = h }
}

// List describes the campaign's tables.
// GET /api/v1/campaigns/:id/roll-tables
// Response: {"tables": [{"id","name","visibility","lines","credit"?}]}
func (h *RollTablesAPIHandler) List(c *echo.Context) error {
	if _, err := directorKeyUser(c, h.campaignSvc, "rolling tables"); err != nil {
		return err
	}
	tables, err := h.svc.List(c.Request().Context(), c.Param("id"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"tables": tables})
}

// Roll rolls one table.
// POST /api/v1/campaigns/:id/roll-tables/:tableID/roll
// Response: {"table": {"id","name","visibility"}, "entry": {"name","brief"},
// "index": i, "of": n}; 404 for an unknown table, 409 when no line can come up.
func (h *RollTablesAPIHandler) Roll(c *echo.Context) error {
	if _, err := directorKeyUser(c, h.campaignSvc, "rolling tables"); err != nil {
		return err
	}
	out, err := h.svc.Roll(c.Request().Context(), c.Param("id"), c.Param("tableID"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}
