package syncapi

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// TestStep is one step of a test's tally, in the Tests plugin's words;
// internal/app converts it so this plugin never imports pagetests. Roll is
// the counted test behind a step up, or nil.
type TestStep struct {
	Side    string
	Step    int
	Version *int
	Roll    *TestRoll
}

// TestRoll names the test a hero made: who, what they tried, the total and
// the result's own words.
type TestRoll struct {
	Hero   string `json:"hero"`
	What   string `json:"what"`
	Total  int    `json:"total"`
	Result string `json:"result"`
}

// TestRecord records a result, or clears it when Result is empty.
type TestRecord struct {
	Result  string
	Reset   bool
	Version *int
}

// TestsSyncService is the Tests block (montages and other long tests) as the
// Foundry module needs it, implemented in internal/app over the pagetests
// service, which decides what the Director may see and change. Values are
// opaque here and serialised as returned.
type TestsSyncService interface {
	List(ctx context.Context, campaignID string, v BoardViewer) (any, error)
	Get(ctx context.Context, campaignID, testID string, v BoardViewer) (any, error)
	Tally(ctx context.Context, campaignID, testID string, v BoardViewer, s TestStep) (any, error)
	Record(ctx context.Context, campaignID, testID string, v BoardViewer, r TestRecord) (any, error)
}

// TestsAPIHandler serves tests to the Foundry module so a montage rolled in
// Foundry counts on the Chronicle page. Only the owner or a co-DM may call
// it: the tally is the Director's, never sent to a player, and the calls
// always run as the key's own user.
type TestsAPIHandler struct {
	svc         TestsSyncService
	campaignSvc campaigns.CampaignService
}

// NewTestsAPIHandler creates the handler.
func NewTestsAPIHandler(svc TestsSyncService, campaignSvc campaigns.CampaignService) *TestsAPIHandler {
	return &TestsAPIHandler{svc: svc, campaignSvc: campaignSvc}
}

// WithTests mounts the tests endpoints.
func WithTests(h *TestsAPIHandler) func(*APIHandler) {
	return func(api *APIHandler) { api.tests = h }
}

func (h *TestsAPIHandler) viewer(c *echo.Context) (BoardViewer, error) {
	user, err := directorKeyUser(c, h.campaignSvc, "tests")
	if err != nil {
		return BoardViewer{}, err
	}
	return memberViewer(c.Request().Context(), h.campaignSvc, c.Param("id"), user)
}

// List reads every test on a page the Director may see, with its tally.
// GET /api/v1/campaigns/:id/tests
func (h *TestsAPIHandler) List(c *echo.Context) error {
	v, err := h.viewer(c)
	if err != nil {
		return err
	}
	out, err := h.svc.List(c.Request().Context(), c.Param("id"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// Get reads one test.
// GET /api/v1/campaigns/:id/tests/:testID
func (h *TestsAPIHandler) Get(c *echo.Context) error {
	v, err := h.viewer(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Get(c.Request().Context(), c.Param("id"), c.Param("testID"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

type testTallyBody struct {
	Side    string    `json:"side"`
	Step    int       `json:"step"`
	Version *int      `json:"version"`
	Roll    *TestRoll `json:"roll"`
}

// Tally moves one side of the tally by one, optionally naming the roll.
// POST /api/v1/campaigns/:id/tests/:testID/tally {"side","step","version","roll"}
func (h *TestsAPIHandler) Tally(c *echo.Context) error {
	v, err := h.viewer(c)
	if err != nil {
		return err
	}
	var body testTallyBody
	if err := c.Bind(&body); err != nil {
		return apperror.NewBadRequest("invalid request body")
	}
	out, err := h.svc.Tally(c.Request().Context(), c.Param("id"), c.Param("testID"), v,
		TestStep{Side: body.Side, Step: body.Step, Version: body.Version, Roll: body.Roll})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

type testRecordBody struct {
	Result  string `json:"result"`
	Reset   bool   `json:"reset"`
	Version *int   `json:"version"`
}

// Record records the result the Director confirmed, or clears it.
// POST /api/v1/campaigns/:id/tests/:testID/record {"result","reset","version"}
func (h *TestsAPIHandler) Record(c *echo.Context) error {
	v, err := h.viewer(c)
	if err != nil {
		return err
	}
	var body testRecordBody
	if err := c.Bind(&body); err != nil {
		return apperror.NewBadRequest("invalid request body")
	}
	out, err := h.svc.Record(c.Request().Context(), c.Param("id"), c.Param("testID"), v,
		TestRecord{Result: body.Result, Reset: body.Reset, Version: body.Version})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}
