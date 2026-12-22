package maps

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// HexHandler serves the hex layer's JSON API. It binds, calls the service and
// renders; who may see or write what is decided in HexService.
type HexHandler struct {
	svc HexService
	// mapSvc answers which maps a viewer may see; unset, Players are refused
	// every hex route.
	mapSvc MapService
}

// NewHexHandler creates a new HexHandler.
// SetMapService wires the check that a viewer may see the map at all.
func (h *HexHandler) SetMapService(m MapService) { h.mapSvc = m }

func NewHexHandler(svc HexService) *HexHandler {
	return &HexHandler{svc: svc}
}

// GetHexes returns the map's hex layer with the cells the viewer may receive.
// GET /campaigns/:id/maps/:mid/hexes
func (h *HexHandler) GetHexes(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	// VisibilityRole, not MemberRole: a co-DM grant must see unexplored hexes.
	view, err := h.svc.GetLayerFor(c.Request().Context(), cc.Campaign.ID, c.Param("mid"), stormViewer(c, cc))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, view)
}

// stormViewer is who is looking, for the sandstorm: the public has no user id
// and the role a public visitor has.
func stormViewer(c *echo.Context, cc *campaigns.CampaignContext) StormViewer {
	return StormViewer{UserID: getUserID(c), Role: cc.VisibilityRole()}
}

// GetHexStorm returns only the sandstorm this viewer sees, for an open viewer
// to read again while the storm follows a tally or the calendar.
// GET /campaigns/:id/maps/:mid/hexes/storm
func (h *HexHandler) GetHexStorm(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	storm, err := h.svc.Storm(c.Request().Context(), cc.Campaign.ID, c.Param("mid"), stormViewer(c, cc))
	if err != nil {
		return err
	}
	// Never cached: the storm changes with a tally nobody's hex write announces.
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(http.StatusOK, storm)
}

// GetHexStormChoices lists the tests and regions the DM may link the
// sandstorm to.
// GET /campaigns/:id/maps/:mid/hexes/storm/choices
func (h *HexHandler) GetHexStormChoices(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	out, err := h.svc.StormChoices(c.Request().Context(), cc.Campaign.ID, c.Param("mid"), hexActor(c, cc), stormViewer(c, cc))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// hexCellRequest is one wire entry. Col and Row are pointers so a missing one
// can be refused instead of silently meaning hex 0; the rest are presence-aware.
type hexCellRequest struct {
	Col     *int                `json:"col"`
	Row     *int                `json:"row"`
	Terrain patch.Field[string] `json:"terrain"`
	Piece   patch.Field[int]    `json:"piece"`
	Road    patch.Field[int]    `json:"road"`
	River   patch.Field[int]    `json:"river"`
	Trail   patch.Field[int]    `json:"trail"`
	Name    patch.Field[string] `json:"name"`
	Notes   patch.Field[string] `json:"notes"`
}

// PatchHexCells changes a batch of hexes. Absent keys keep, null clears.
// PATCH /campaigns/:id/maps/:mid/hexes/cells
func (h *HexHandler) PatchHexCells(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var req struct {
		Cells []hexCellRequest `json:"cells"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request body")
	}
	entries := make([]UpdateHexCellInput, len(req.Cells))
	for i, e := range req.Cells {
		if e.Col == nil || e.Row == nil {
			return apperror.NewBadRequest("every hex needs a col and a row")
		}
		entries[i] = UpdateHexCellInput{Col: *e.Col, Row: *e.Row, Terrain: e.Terrain, Piece: e.Piece, Road: e.Road, River: e.River, Trail: e.Trail, Name: e.Name, Notes: e.Notes}
	}
	res, err := h.svc.PatchCells(c.Request().Context(), cc.Campaign.ID, c.Param("mid"), HexActor{
		UserID: getUserID(c),
		Role:   int(cc.MemberRole),
		IsDM:   cc.CanAuthorDmOnly(),
	}, entries)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, res)
}

// PutHexLayer changes the layer row. The body is partial: an absent
// anchor_drawing_id keeps, null means the whole map, an id pins the hexes to
// that picture; an absent fog_enabled keeps, null or false turns fog off; an
// absent miles_per_hex or miles_per_day keeps, null restores the default; an
// absent art keeps, null restores Detailed; an absent land keeps, null restores
// the gathered layout; an absent storm_test_id or
// storm_region_id keeps, null unlinks, an id links the sandstorm to it.
// PUT /campaigns/:id/maps/:mid/hexes/layer
func (h *HexHandler) PutHexLayer(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var req struct {
		AnchorDrawingID patch.Field[string] `json:"anchor_drawing_id"`
		FogEnabled      patch.Field[bool]   `json:"fog_enabled"`
		MilesPerHex     patch.Field[int]    `json:"miles_per_hex"`
		MilesPerDay     patch.Field[int]    `json:"miles_per_day"`
		Art             patch.Field[string] `json:"art"`
		Land            patch.Field[string] `json:"land"`
		StormTestID     patch.Field[string] `json:"storm_test_id"`
		StormRegionID   patch.Field[string] `json:"storm_region_id"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request body")
	}
	res, err := h.svc.UpdateLayer(c.Request().Context(), cc.Campaign.ID, c.Param("mid"), HexActor{
		UserID: getUserID(c),
		Role:   int(cc.MemberRole),
		IsDM:   cc.CanAuthorDmOnly(),
	}, UpdateHexLayerInput{
		AnchorDrawingID: req.AnchorDrawingID, FogEnabled: req.FogEnabled,
		MilesPerHex: req.MilesPerHex, MilesPerDay: req.MilesPerDay, Art: req.Art, Land: req.Land,
		StormTestID: req.StormTestID, StormRegionID: req.StormRegionID,
	})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, res)
}

// hexActor resolves who is writing, the same way for every hex write.
func hexActor(c *echo.Context, cc *campaigns.CampaignContext) HexActor {
	return HexActor{UserID: getUserID(c), Role: int(cc.MemberRole), IsDM: cc.CanAuthorDmOnly()}
}

// hexPos is one position on the wire. Col and Row are pointers so a missing one
// is refused instead of silently meaning hex 0.
type hexPos struct {
	Col *int `json:"col"`
	Row *int `json:"row"`
}

func (p hexPos) cell() (HexFogCell, error) {
	if p.Col == nil || p.Row == nil {
		return HexFogCell{}, apperror.NewBadRequest("every hex needs a col and a row")
	}
	return HexFogCell{Col: *p.Col, Row: *p.Row}, nil
}

// PostHexFog reveals or hides hexes, or hides them all. A body of
// {"reset": true} hides every hex; otherwise {cells, explored} names them.
// POST /campaigns/:id/maps/:mid/hexes/fog
func (h *HexHandler) PostHexFog(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var req struct {
		Cells    []hexPos `json:"cells"`
		Explored *bool    `json:"explored"`
		Reset    bool     `json:"reset"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request body")
	}
	actor := hexActor(c, cc)
	if req.Reset {
		res, err := h.svc.ResetFog(c.Request().Context(), cc.Campaign.ID, c.Param("mid"), actor)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, res)
	}
	// explored has no safe default: a body that forgot it must not reveal.
	if req.Explored == nil {
		return apperror.NewBadRequest("explored must be true or false")
	}
	if len(req.Cells) > MaxFogBatch {
		return apperror.NewBadRequest("too many hexes in one request")
	}
	cells := make([]HexFogCell, len(req.Cells))
	for i, p := range req.Cells {
		cell, err := p.cell()
		if err != nil {
			return err
		}
		cells[i] = cell
	}
	res, err := h.svc.RevealFog(c.Request().Context(), cc.Campaign.ID, c.Param("mid"), actor, cells, *req.Explored)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, res)
}

// PutHexParty moves the party to a hex and returns the path it walked.
// PUT /campaigns/:id/maps/:mid/hexes/party
func (h *HexHandler) PutHexParty(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var req hexPos
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request body")
	}
	to, err := req.cell()
	if err != nil {
		return err
	}
	res, err := h.svc.MoveParty(c.Request().Context(), cc.Campaign.ID, c.Param("mid"), hexActor(c, cc), to)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, res)
}
