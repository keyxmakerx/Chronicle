package relations

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// Handler handles HTTP requests for entity relation operations. Handlers are
// thin: bind request, call service, render response. No business logic lives
// here.
type Handler struct {
	service    RelationService
	typeLister EntityTypeListerForGraph
	entityGate EntityGate
}

// NewHandler creates a new relation handler backed by the given service.
func NewHandler(service RelationService) *Handler {
	return &Handler{service: service}
}

// SetEntityTypeLister injects the entity type lister for the graph page.
func (h *Handler) SetEntityTypeLister(lister EntityTypeListerForGraph) {
	h.typeLister = lister
}

// SetEntityGate injects the entity-visibility gate. Called during app wiring.
// When set, the public relations list enforces entity privacy + campaign
// binding on the source entity and filters private relation targets.
func (h *Handler) SetEntityGate(gate EntityGate) {
	h.entityGate = gate
}

// ListRelations returns all relations for an entity as JSON
// (GET /campaigns/:id/entities/:eid/relations).
func (h *Handler) ListRelations(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")
	if entityID == "" {
		return apperror.NewBadRequest("entity ID is required")
	}

	// Source-entity gate (mirrors the entity Show page): resolve the entity,
	// require it to belong to the URL campaign (kills the cross-campaign IDOR),
	// and require the caller's view access (anon = RoleNone). Without this an
	// anonymous visitor could read the relation list — including private target
	// names/slugs — of a private entity, or of any entity in another campaign.
	if h.entityGate == nil {
		// Fail closed: a missing gate must never serve ungated relations.
		return apperror.NewInternal(errors.New("relations: entity gate not configured"))
	}
	// Use cc.VisibilityRole(), not the raw cc.MemberRole (ADR-057): the
	// privileged branch just below already checks cc.IsDmGranted directly
	// for dm_only relation content, and the two role derivations must agree.
	userID := auth.GetUserID(c)
	campaignID, canView, err := h.entityGate.ResolveViewableEntity(
		c.Request().Context(), entityID, int(cc.VisibilityRole()), userID)
	if err != nil {
		return err // NotFound for a missing entity; propagates real errors.
	}
	if campaignID != cc.Campaign.ID || !canView {
		return apperror.NewNotFound("entity not found")
	}

	relations, err := h.visibleRelations(c.Request().Context(), cc, entityID, userID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, relations)
}

// FirstPaint is what the relations widget would fetch on load, for the entity
// page to send with the page. The page has already confirmed the viewer may
// open the entity; everything after that gate is the same code the list
// endpoint runs. The types are only needed by someone who can add a relation.
func (h *Handler) FirstPaint(ctx context.Context, cc *campaigns.CampaignContext, entityID, userID string, withTypes bool) (relations []Relation, types any, err error) {
	if h.entityGate == nil {
		return nil, nil, errors.New("relations: entity gate not configured")
	}
	relations, err = h.visibleRelations(ctx, cc, entityID, userID)
	if err != nil {
		return nil, nil, err
	}
	if withTypes {
		types = h.service.GetCommonTypes()
	}
	return relations, types, nil
}

// visibleRelations lists an entity's relations as this viewer may see them:
// dm_only relations and private targets are dropped for anyone but the owner,
// site admins and DM-granted viewers. The caller has gated the source entity.
func (h *Handler) visibleRelations(ctx context.Context, cc *campaigns.CampaignContext, entityID, userID string) ([]Relation, error) {
	relations, err := h.service.ListByEntity(ctx, cc.Campaign.ID, entityID)
	if err != nil {
		return nil, err
	}

	// Owner / site-admin / DM-granted viewers keep the full picture (dm_only
	// relations + private targets). Everyone else is filtered.
	privileged := cc.MemberRole == campaigns.RoleOwner || cc.IsSiteAdmin || cc.IsDmGranted
	if !privileged {
		// Drop dm_only relations.
		filtered := make([]Relation, 0, len(relations))
		for _, r := range relations {
			if !r.DmOnly {
				filtered = append(filtered, r)
			}
		}
		relations = filtered

		// Drop relations whose target entity the viewer cannot see — the target
		// name/slug/type are the leak. Batched visibility check (no N+1).
		// Promoted role for consistency with the source-entity gate above
		// (ADR-057): the two role derivations must agree.
		relations, err = h.filterByTargetVisibility(ctx, cc.Campaign.ID, relations, int(cc.VisibilityRole()), userID)
		if err != nil {
			return nil, err
		}
		relations, err = WithoutKeptItems(ctx, h.entityGate, cc.Campaign.ID, userID, relations)
		if err != nil {
			return nil, err
		}
	}

	// Return empty array instead of null when no relations exist.
	if relations == nil {
		relations = []Relation{}
	}

	return relations, nil
}

// requireViewableEntity answers 404 unless the entity is in the URL's campaign
// and the caller may view it, failing closed when no gate is wired. It uses
// cc.VisibilityRole() like ListRelations (ADR-057).
func (h *Handler) requireViewableEntity(c *echo.Context, cc *campaigns.CampaignContext, entityID, userID string) error {
	if h.entityGate == nil {
		return apperror.NewInternal(errors.New("relations: entity gate not configured"))
	}
	campaignID, canView, err := h.entityGate.ResolveViewableEntity(
		c.Request().Context(), entityID, int(cc.VisibilityRole()), userID)
	if err != nil {
		return err // NotFound for a missing entity; propagates real errors.
	}
	if campaignID != cc.Campaign.ID || !canView {
		return apperror.NewNotFound("entity not found")
	}
	return nil
}

// filterByTargetVisibility drops relations whose target entity the viewer cannot
// see, using one batched visibility query for all distinct targets (no per-row
// N+1). Callers must have already confirmed h.entityGate is non-nil.
func (h *Handler) filterByTargetVisibility(ctx context.Context, campaignID string, rels []Relation, role int, userID string) ([]Relation, error) {
	if len(rels) == 0 {
		return rels, nil
	}

	// Collect distinct target IDs.
	ids := make([]string, 0, len(rels))
	seen := make(map[string]bool, len(rels))
	for _, r := range rels {
		if !seen[r.TargetEntityID] {
			seen[r.TargetEntityID] = true
			ids = append(ids, r.TargetEntityID)
		}
	}

	viewable, err := h.entityGate.FilterViewableEntityIDs(ctx, campaignID, ids, role, userID)
	if err != nil {
		return nil, err
	}

	out := make([]Relation, 0, len(rels))
	for _, r := range rels {
		if viewable[r.TargetEntityID] {
			out = append(out, r)
		}
	}
	return out, nil
}

// CreateRelation creates a new bi-directional relation between two entities
// (POST /campaigns/:id/entities/:eid/relations).
func (h *Handler) CreateRelation(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	sourceEntityID := c.Param("eid")
	if sourceEntityID == "" {
		return apperror.NewBadRequest("entity ID is required")
	}

	var req CreateRelationRequest
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}

	if req.TargetEntityID == "" {
		return apperror.NewBadRequest("target entity ID is required")
	}

	userID := auth.GetUserID(c)

	// Both ends come from the request, so both must be in this campaign and
	// visible to the caller; a listed relation shows the target's name. The
	// page the link is made from must be one they may edit.
	if err := h.requireEditableEntity(c, cc, sourceEntityID, userID); err != nil {
		return err
	}
	if err := h.requireViewableEntity(c, cc, req.TargetEntityID, userID); err != nil {
		return err
	}

	// Refused, never quietly made public: the person asked for a hidden link.
	dmOnly := req.DmOnly
	if dmOnly && !cc.CanAuthorDmOnly() && !cc.IsSiteAdmin {
		return apperror.NewForbidden("only the owner or a co-DM can hide a link from players")
	}

	rel, err := h.service.Create(
		c.Request().Context(),
		cc.Campaign.ID,
		sourceEntityID,
		req.TargetEntityID,
		req.RelationType,
		req.ReverseRelationType,
		userID,
		req.Metadata,
		dmOnly,
	)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusCreated, rel)
}

// requireRelationAccess answers 404 unless the caller may see the relation: it
// is in the URL campaign, both ends are viewable, and a dm_only relation is
// only reachable by the same viewers ListRelations shows it to. Delete and
// metadata edits take a bare relation ID, so without this a caller could
// change a relation whose entities or visibility they cannot see.
func (h *Handler) requireRelationAccess(c *echo.Context, cc *campaigns.CampaignContext, rel *Relation) error {
	if rel.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("relation not found")
	}
	if rel.DmOnly && cc.MemberRole != campaigns.RoleOwner && !cc.IsSiteAdmin && !cc.IsDmGranted {
		return apperror.NewNotFound("relation not found")
	}
	userID := auth.GetUserID(c)
	if cc.MemberRole != campaigns.RoleOwner && !cc.IsSiteAdmin && !cc.IsDmGranted {
		left, err := WithoutKeptItems(c.Request().Context(), h.entityGate, cc.Campaign.ID, userID, []Relation{*rel})
		if err != nil {
			return err
		}
		if len(left) == 0 {
			return apperror.NewNotFound("relation not found")
		}
	}
	for _, id := range []string{rel.SourceEntityID, rel.TargetEntityID} {
		if err := h.requireViewableEntity(c, cc, id, userID); err != nil {
			return err
		}
	}
	// Changing a link changes the page it is listed on, which the caller
	// must be allowed to edit.
	return h.requireEditableEntity(c, cc, rel.SourceEntityID, userID)
}

// DeleteRelation removes a relation and its reverse direction
// (DELETE /campaigns/:id/entities/:eid/relations/:rid).
func (h *Handler) DeleteRelation(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	relationID, err := strconv.Atoi(c.Param("rid"))
	if err != nil {
		return apperror.NewBadRequest("invalid relation ID")
	}

	existing, err := h.service.GetByID(c.Request().Context(), relationID)
	if err != nil {
		return err
	}
	if err := h.requireRelationAccess(c, cc, existing); err != nil {
		return err
	}

	if err := h.service.Delete(c.Request().Context(), relationID); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// UpdateRelationMetadata replaces the metadata JSON of a single relation
// (PUT /campaigns/:id/entities/:eid/relations/:rid/metadata).
func (h *Handler) UpdateRelationMetadata(c *echo.Context) error {
	relationID, req, err := h.metadataRequest(c)
	if err != nil {
		return err
	}
	if len(req.Metadata) == 0 {
		return apperror.NewBadRequest("metadata is required")
	}
	if err := h.service.UpdateMetadata(c.Request().Context(), relationID, req.Metadata); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// PatchRelationMetadata changes only the metadata keys sent
// (PATCH /campaigns/:id/entities/:eid/relations/:rid/metadata), so an edit
// from a page loaded a while ago does not undo stock sold since.
func (h *Handler) PatchRelationMetadata(c *echo.Context) error {
	relationID, req, err := h.metadataRequest(c)
	if err != nil {
		return err
	}
	var changes map[string]json.RawMessage
	if err := json.Unmarshal(req.Metadata, &changes); err != nil || len(changes) == 0 {
		return apperror.NewBadRequest("metadata must be an object with the keys to change")
	}
	if err := h.service.MergeMetadata(c.Request().Context(), relationID, changes); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// metadataRequest checks the caller may change the relation and reads the
// body; both metadata writes go through it.
func (h *Handler) metadataRequest(c *echo.Context) (int, UpdateRelationMetadataRequest, error) {
	var req UpdateRelationMetadataRequest
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return 0, req, apperror.NewMissingContext()
	}
	relationID, err := strconv.Atoi(c.Param("rid"))
	if err != nil {
		return 0, req, apperror.NewBadRequest("invalid relation ID")
	}
	existing, err := h.service.GetByID(c.Request().Context(), relationID)
	if err != nil {
		return 0, req, err
	}
	if err := h.requireRelationAccess(c, cc, existing); err != nil {
		return 0, req, err
	}
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return 0, req, apperror.NewBadRequest("invalid JSON body")
	}
	return relationID, req, nil
}

// GetCommonTypes returns the predefined relation type pairs for the frontend
// UI suggestion list (GET /campaigns/:id/relation-types).
func (h *Handler) GetCommonTypes(c *echo.Context) error {
	return c.JSON(http.StatusOK, h.service.GetCommonTypes())
}

// GraphAPI returns the relations graph data (nodes + edges) for a campaign
// as JSON. Used by the D3 force-directed graph widget.
//
// Query parameters:
//   - types:            comma-separated entity type slugs to filter by
//   - search:           filter nodes whose name matches (case-insensitive)
//   - focus:            entity ID for local/ego graph (BFS from this node)
//   - hops:             number of hops from focus entity (default 2)
//   - include_mentions: include @mention edges (default "true")
//   - include_orphans:  include entities with no connections (default "false")
//
// GET /campaigns/:id/relations-graph
func (h *Handler) GraphAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	includeDmOnly := cc.MemberRole == campaigns.RoleOwner || cc.IsSiteAdmin || cc.IsDmGranted

	// Parse filter parameters.
	filter := GraphFilter{
		Search:          c.QueryParam("search"),
		FocusEntityID:   c.QueryParam("focus"),
		IncludeMentions: c.QueryParam("include_mentions") != "false", // default true
		IncludeOrphans:  c.QueryParam("include_orphans") == "true",
	}

	if typesParam := c.QueryParam("types"); typesParam != "" {
		for _, t := range strings.Split(typesParam, ",") {
			t = strings.TrimSpace(t)
			if t != "" {
				filter.Types = append(filter.Types, t)
			}
		}
	}

	if hopsParam := c.QueryParam("hops"); hopsParam != "" {
		if n, err := strconv.Atoi(hopsParam); err == nil && n > 0 && n <= 10 {
			filter.Hops = n
		}
	}
	if filter.Hops == 0 {
		filter.Hops = 2
	}

	// Determine user ID + role for visibility filtering. viewerRole drives the
	// per-viewer entity-visibility filter that hides private-entity nodes from
	// non-privileged viewers (includeDmOnly viewers keep the full picture).
	userID := auth.GetUserID(c)

	// Promoted role for consistency with includeDmOnly above: it only runs
	// `if !includeDmOnly`, but the two role derivations must agree (ADR-057),
	// same as the other relations call sites.
	data, err := h.service.GetFilteredGraphData(c.Request().Context(), cc.Campaign.ID, filter, includeDmOnly, int(cc.VisibilityRole()), userID)
	if err != nil {
		return apperror.NewInternal(err)
	}

	return c.JSON(http.StatusOK, data)
}

// GraphPage renders the standalone relations graph visualization page.
// GET /campaigns/:id/relations-graph/page
func (h *Handler) GraphPage(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	// Fetch entity types for the filter dropdown.
	var entityTypes []EntityTypeSummary
	if h.typeLister != nil {
		var err error
		entityTypes, err = h.typeLister.ListEntityTypesForGraph(c.Request().Context(), cc.Campaign.ID, int(cc.VisibilityRole()))
		if err != nil {
			return apperror.NewInternal(err)
		}
	}

	return middleware.Render(c, http.StatusOK, GraphPage(cc, entityTypes))
}

// requireEditableEntity is requireViewableEntity for a write: the caller must
// also be allowed to edit the page, so a page shown to them view only cannot
// be changed through this widget. It fails closed when the gate cannot say.
func (h *Handler) requireEditableEntity(c *echo.Context, cc *campaigns.CampaignContext, entityID, userID string) error {
	gate, ok := h.entityGate.(EntityEditGate)
	if !ok {
		return apperror.NewInternal(errors.New("relations: entity edit gate not configured"))
	}
	campaignID, canView, canEdit, err := gate.ResolveEditableEntity(
		c.Request().Context(), entityID, int(cc.VisibilityRole()), userID)
	if err != nil {
		return err
	}
	if campaignID != cc.Campaign.ID || !canView {
		return apperror.NewNotFound("entity not found")
	}
	if !canEdit {
		return apperror.NewForbidden("you can't edit this page")
	}
	return nil
}
