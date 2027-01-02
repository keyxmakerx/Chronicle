package syncapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// Build routes: what the monster maker needs inside an outside app's frame
// (the Foundry window). They run as the holder of a grant marked for building,
// never as an API key, and do less than the /api/v1 routes beside them: creature
// pages only, stat block fields only, and never who sees a page, whose it is or
// which category it is in.

// BuildPages says which categories and fields the monster maker works on.
// Implemented in app, which knows the campaign's game system.
type BuildPages interface {
	// BuildTypes are the categories it works on.
	BuildTypes(ctx context.Context, campaignID string) (BuildTypes, error)
	// StatBlockFields are the field keys the game system gives a creature,
	// without the ones only Foundry writes.
	StatBlockFields(ctx context.Context, campaignID string) map[string]bool
}

// BuildTypes are category ids. A monster may be made in and saved to
// Creatures; StatBlocks adds the categories whose pages may also carry a stat
// block (an NPC), which are only ever read.
type BuildTypes struct {
	Creatures  []int
	StatBlocks []int
}

// SetBuildPages wires the monster maker's categories. Unwired, every build
// route answers as if the campaign had none.
func (h *APIHandler) SetBuildPages(p BuildPages) {
	h.buildPages = p
}

// maxBuildBody bounds a save: a stat block with fifty long abilities fits
// several times over.
const maxBuildBody = 512 * 1024

// requireDirectorTeam is the monster maker's gate: the owner and Co-DMs.
func requireDirectorTeam() echo.MiddlewareFunc {
	return campaigns.RequireCapability(func(cc *campaigns.CampaignContext) bool {
		return cc.CanAuthorDmOnly()
	}, "only the campaign owner or a Co-DM can build monsters")
}

// RegisterBuildAppRoutes mounts the monster maker's page routes on a grant
// group. mayBuild is the grant's mark (notes.RequireBuildGrant).
func RegisterBuildAppRoutes(g *echo.Group, h *APIHandler, mayBuild echo.MiddlewareFunc) {
	dm := requireDirectorTeam()
	g.GET("/build/types", h.BuildListTypes, mayBuild, dm)
	g.GET("/build/pages", h.BuildListPages, mayBuild, dm)
	g.POST("/build/pages", h.BuildCreatePage, mayBuild, dm)
	g.GET("/build/pages/:eid", h.BuildGetPage, mayBuild, dm)
	g.PUT("/build/pages/:eid", h.BuildSavePage, mayBuild, dm)
}

// RequireBuildPage refuses a route on a page (:eid) the monster maker doesn't
// work on. It lets another plugin's route join the build routes without
// widening what they reach.
func (h *APIHandler) RequireBuildPage() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			cc := campaigns.GetCampaignContext(c)
			if cc == nil {
				return apperror.NewMissingContext()
			}
			types, err := h.buildTypes(c, cc)
			if err != nil {
				return err
			}
			// Reading may reach an NPC's page; writing stays on creatures.
			ids := types.StatBlocks
			if m := c.Request().Method; m != http.MethodGet && m != http.MethodHead {
				ids = types.Creatures
			}
			if _, err := h.buildPage(c, cc, ids); err != nil {
				return err
			}
			return next(c)
		}
	}
}

func (h *APIHandler) buildTypes(c *echo.Context, cc *campaigns.CampaignContext) (BuildTypes, error) {
	if h.buildPages == nil {
		return BuildTypes{}, nil
	}
	t, err := h.buildPages.BuildTypes(c.Request().Context(), cc.Campaign.ID)
	if err != nil {
		return BuildTypes{}, apperror.NewInternal(fmt.Errorf("reading the monster maker's categories: %w", err))
	}
	return t, nil
}

// buildPage is the page at :eid when it is in this campaign, in one of
// typeIDs, and the caller may open it. Anything else is the same 404.
func (h *APIHandler) buildPage(c *echo.Context, cc *campaigns.CampaignContext, typeIDs []int) (*entities.Entity, error) {
	ctx := c.Request().Context()
	e, err := h.entitySvc.GetByID(ctx, c.Param("eid"))
	if err != nil || e == nil || e.CampaignID != cc.Campaign.ID || !slices.Contains(typeIDs, e.EntityTypeID) {
		return nil, apperror.NewNotFound("page not found")
	}
	access, err := h.entitySvc.CheckEntityAccess(ctx, e.ID, cc.VisibilityRole(), auth.GetUserID(c))
	if err != nil || access == nil || !access.CanView {
		return nil, apperror.NewNotFound("page not found")
	}
	return e, nil
}

// BuildListTypes lists the categories whose pages can hold a stat block.
//
// GET /api/notes-app/campaigns/:id/build/types
func (h *APIHandler) BuildListTypes(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	ids, err := h.buildTypes(c, cc)
	if err != nil {
		return err
	}
	all, err := h.entitySvc.GetEntityTypes(c.Request().Context(), cc.Campaign.ID)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("listing categories: %w", err))
	}
	role := cc.VisibilityRole()
	out := []entities.EntityType{}
	visible := entities.TypesForViewer(all, role)
	for i := range visible {
		if slices.Contains(ids.StatBlocks, visible[i].ID) {
			out = append(out, *entities.TypeForViewer(&visible[i], role))
		}
	}
	return c.JSON(http.StatusOK, map[string]any{"data": out, "total": len(out)})
}

// BuildListPages lists one such category's pages with their fields.
//
// GET /api/notes-app/campaigns/:id/build/pages?type_id=&page=&per_page=&q=
func (h *APIHandler) BuildListPages(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	ids, err := h.buildTypes(c, cc)
	if err != nil {
		return err
	}
	typeID, _ := strconv.Atoi(c.QueryParam("type_id"))
	if !slices.Contains(ids.StatBlocks, typeID) {
		return apperror.NewNotFound("category not found")
	}
	return h.listPagesAs(c, cc.Campaign.ID, typeID, cc.VisibilityRole(), auth.GetUserID(c))
}

// BuildGetPage reads one page that can hold a stat block.
//
// GET /api/notes-app/campaigns/:id/build/pages/:eid
func (h *APIHandler) BuildGetPage(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	ids, err := h.buildTypes(c, cc)
	if err != nil {
		return err
	}
	e, err := h.buildPage(c, cc, ids.StatBlocks)
	if err != nil {
		return err
	}
	if err := h.viewerCopy(c, e, cc.VisibilityRole(), auth.GetUserID(c)); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, e)
}

// buildCreateRequest is a new monster. Only these keys are accepted.
type buildCreateRequest struct {
	Name         string         `json:"name"`
	EntityTypeID int            `json:"entity_type_id"`
	FieldsData   map[string]any `json:"fields_data"`
}

// buildSaveRequest changes a monster. An absent field keeps its value and null
// clears it. ExpectedUpdatedAt is the page's time as the maker last read it.
type buildSaveRequest struct {
	Name              patch.Field[string] `json:"name"`
	FieldsData        map[string]any      `json:"fields_data"`
	ExpectedUpdatedAt *time.Time          `json:"expected_updated_at"`
}

// readBuildBody decodes a save strictly: a key these routes don't take (who
// sees the page, its owner) is refused rather than quietly dropped.
func readBuildBody(c *echo.Context, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, maxBuildBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return &apperror.AppError{Code: http.StatusRequestEntityTooLarge, Type: "too_large", Message: "this stat block is too long to save"}
		}
		if strings.Contains(err.Error(), "unknown field") {
			return apperror.NewBadRequest("only the name and stat block can be saved here")
		}
		return apperror.NewBadRequest("invalid request body")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return apperror.NewBadRequest("invalid request body")
	}
	return nil
}

// checkStatBlockFields refuses any field that isn't part of the stat block,
// naming each, then runs the same value check every field save gets.
func (h *APIHandler) checkStatBlockFields(ctx context.Context, campaignID string, typeID int, stored, fields map[string]any) error {
	allowed := h.buildPages.StatBlockFields(ctx, campaignID)
	var other []string
	for k := range fields {
		if !allowed[k] {
			other = append(other, strconv.Quote(k))
		}
	}
	if len(other) > 0 {
		sort.Strings(other)
		return apperror.NewBadRequest("not saved: " + strings.Join(other, ", ") + " can't be changed from the monster maker")
	}
	return h.checkFields(ctx, campaignID, typeID, stored, fields)
}

// BuildCreatePage makes a creature page. Who sees it follows the category's
// and the campaign's setting for new pages.
//
// POST /api/notes-app/campaigns/:id/build/pages
func (h *APIHandler) BuildCreatePage(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var req buildCreateRequest
	if err := readBuildBody(c, &req); err != nil {
		return err
	}
	if err := checkBuildName(req.Name); err != nil {
		return err
	}
	ctx, userID := c.Request().Context(), auth.GetUserID(c)
	ids, err := h.buildTypes(c, cc)
	if err != nil {
		return err
	}
	if !slices.Contains(ids.Creatures, req.EntityTypeID) {
		return apperror.NewBadRequest("monsters can only be made in this campaign's creature category")
	}
	if err := h.checkStatBlockFields(ctx, cc.Campaign.ID, req.EntityTypeID, nil, req.FieldsData); err != nil {
		return err
	}
	private, chosen := h.newEntityPrivacyResolver(cc.Campaign.ID).resolve(ctx, patch.Absent[bool]())
	e, err := h.entitySvc.Create(ctx, cc.Campaign.ID, userID, entities.CreateEntityInput{
		Name: req.Name, EntityTypeID: req.EntityTypeID,
		IsPrivate: private, PrivacyChosen: chosen, FieldsData: req.FieldsData,
	})
	if err != nil {
		return err
	}
	if err := h.viewerCopy(c, e, cc.VisibilityRole(), userID); err != nil {
		// The page is made: an error here would have the maker make it twice.
		slog.Error("build: preparing a new page's answer failed", slog.Any("error", err))
		return c.JSON(http.StatusCreated, map[string]any{"id": e.ID, "name": e.Name})
	}
	return c.JSON(http.StatusCreated, e)
}

// checkBuildName applies the page name's own rules.
func checkBuildName(name string) error {
	if err := apperror.ValidateRequired("name", name); err != nil {
		return err
	}
	return apperror.ValidateStringLength("name", name, apperror.MaxNameLength)
}

// BuildSavePage saves changed stat block fields onto a creature page. The
// expected time is required, so a page someone else changed since answers 409
// instead of being written over.
//
// PUT /api/notes-app/campaigns/:id/build/pages/:eid
func (h *APIHandler) BuildSavePage(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	ids, err := h.buildTypes(c, cc)
	if err != nil {
		return err
	}
	e, err := h.buildPage(c, cc, ids.Creatures)
	if err != nil {
		return err
	}
	var req buildSaveRequest
	if err := readBuildBody(c, &req); err != nil {
		return err
	}
	if req.ExpectedUpdatedAt == nil {
		return apperror.NewBadRequest("expected_updated_at is required")
	}
	if name, ok := req.Name.Get(); ok {
		if err := checkBuildName(name); err != nil {
			return err
		}
	} else if req.Name.IsNull() {
		return apperror.NewBadRequest("a monster needs a name")
	}
	ctx, userID := c.Request().Context(), auth.GetUserID(c)
	if err := h.checkStatBlockFields(ctx, cc.Campaign.ID, e.EntityTypeID, e.FieldsData, req.FieldsData); err != nil {
		return err
	}
	updated, err := h.applyEntityUpdate(ctx, e.ID, entities.UpdateEntityInput{
		Name: req.Name, ExpectedUpdatedAt: req.ExpectedUpdatedAt,
	}, req.FieldsData)
	if err != nil {
		return err
	}
	if err := h.viewerCopy(c, updated, cc.VisibilityRole(), userID); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, updated)
}
