package entities

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/changesource"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/audit"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
)

// EntityTagFetcher retrieves tags for entities in batch. Defined here to avoid
// importing the tags widget package, keeping plugins loosely coupled via interfaces.
// includeDmOnly controls whether dm_only tags are returned (true for Scribes+).
//
// GetEntityTagGrants carries tag-derived visibility data across the same
// seam: it resolves the full grant summary for one entity's
// effective-visibility glance (show-page header badge + permissions editor).
type EntityTagFetcher interface {
	GetEntityTagsBatch(ctx context.Context, entityIDs []string, includeDmOnly bool) (map[string][]EntityTagInfo, error)
	GetEntityTags(ctx context.Context, entityID string, includeDmOnly bool) ([]EntityTagInfo, error)
	SetEntityTags(ctx context.Context, entityID string, campaignID string, tagIDs []int, includeDmOnly bool) error
	GetEntityTagGrants(ctx context.Context, campaignID, entityID string) ([]EntityTagGrantInfo, error)
}

// AddonChecker is a narrow interface for checking whether an addon is enabled
// for a campaign. Satisfied by addons.AddonService.
type AddonChecker interface {
	IsEnabledForCampaign(ctx context.Context, campaignID string, addonSlug string) (bool, error)
}

// TimelineSearcher provides timeline search results for the @mention popup.
// Implemented by the timeline plugin and injected via SetTimelineSearcher.
// Takes userID alongside role so the timeline plugin can apply its per-user
// visibility_rules filter, not just role-based dm_only narrowing — without
// it a restricted timeline's name reaches any viewer who passes the role
// check regardless of allow-list.
type TimelineSearcher interface {
	SearchTimelines(ctx context.Context, campaignID, query string, role int, userID string) ([]map[string]string, error)
}

// MapSearcher provides map search results for the quick search popup.
// Implemented by the maps plugin and injected via SetMapSearcher.
type MapSearcher interface {
	// role and userID decide which maps the viewer may know about.
	SearchMaps(ctx context.Context, campaignID, query string, role int, userID string) ([]map[string]string, error)
}

// CalendarSearcher provides calendar event search results for the quick search popup.
// Implemented by the calendar plugin and injected via SetCalendarSearcher.
type CalendarSearcher interface {
	SearchCalendarEvents(ctx context.Context, campaignID, query string, role int) ([]map[string]string, error)
}

// SessionSearcher provides session search results for the quick search popup.
// Implemented by the sessions plugin and injected via SetSessionSearcher.
type SessionSearcher interface {
	SearchSessions(ctx context.Context, campaignID, query string) ([]map[string]string, error)
}

// SystemSearcher provides game system search results for the quick
// search popup. Implemented by systems.SystemSearchAdapter. The reader's
// account and the campaign's name let it answer from that reader's own list.
type SystemSearcher interface {
	SearchSystemContent(ctx context.Context, campaignID, query string, director bool, userID, campaignName string) ([]map[string]string, error)
}

// MemberLister retrieves campaign members for the permissions UI.
// Satisfied by campaigns.CampaignService.
type MemberLister interface {
	ListMembers(ctx context.Context, campaignID string) ([]campaigns.CampaignMember, error)
}

// GroupLister retrieves campaign groups for the permissions UI.
// Satisfied by campaigns.GroupService.
type GroupLister interface {
	ListGroups(ctx context.Context, campaignID string) ([]campaigns.CampaignGroup, error)
}

// WidgetBlockLister returns extension widget block metadata for the template
// editor palette. Implemented by the extensions handler.
type WidgetBlockLister interface {
	GetWidgetBlockMetas(ctx context.Context, campaignID string) []BlockMeta
}

// Handler handles HTTP requests for entity operations. Handlers are thin:
// bind request, call service, render response. No business logic lives here.
type Handler struct {
	characterPanel     *PagePanel          // Optional panel under character pages; see page_panel.go.
	pageBoards         func(ctx context.Context, campaignID, entityID string) bool // see page_boards.go
	systemPanels       SystemPanelResolver // Optional game-system panels under the title; see system_panels.go.
	pageLayouts        PageLayoutService   // Optional: a category's named layouts; see page_layouts_handler.go.
	service            EntityService
	familyEdit         FamilyEditService
	trashNotes         TrashNoteCounter // Optional: Player Notes count in the post-delete message.
	auditSvc           audit.AuditService
	tagFetcher         EntityTagFetcher
	pageParts          PageParts // Optional: first content of a page's tags and connections; see first_paint.go.
	addonSvc           AddonChecker
	timelineSearcher   TimelineSearcher
	mapSearcher        MapSearcher
	calendarSearcher   CalendarSearcher
	sessionSearcher    SessionSearcher
	systemSearcher     SystemSearcher
	memberLister       MemberLister
	sheetChanges       *SheetChangeService
	sheetHistory       *SheetHistoryService // Optional; see sheet_history_handler.go.
	eraPages           EraPages
	fieldWords         FieldWords    // Optional: homebrew rules and local words; see field_kinds.go.
	fieldCalendar      FieldCalendar // Optional: the campaign calendar for date fields; see field_dates.go.
	fieldClimate       FieldClimate  // Optional: the calendar's climates and weather for climate fields; see field_climate.go.
	pageMoons          PageMoons
	npcSection         NPCSectionProvider
	charLists          CharacterListManager
	heroPlanner        HeroPlanner
	heroChanges        *HeroChangeService
	companions         CompanionService // nil: no page is a companion
	// levelHold keeps class and level from being written here while Foundry holds
	// the hero's level-up; nil leaves every write open.
	levelHold *LevelUpHoldService
	visitorPlanner     VisitorPlanner
	heroTerms          HeroTermsReader
	heroRules          HeroRules
	heroStart          HeroStart
	practice           PracticeService // Optional: practice heroes; see practice_handler.go.
	groupLister        GroupLister
	widgetBlockLister  WidgetBlockLister
	contentTemplateSvc ContentTemplateService
	sidebarNodeRepo    SidebarNodeRepository
	folders            FolderService
	favoriteRepo       FavoriteRepository
	savedFilterRepo    SavedFilterRepository
	blockRegistry      *BlockRegistry
	placeSvc           PlaceService // Optional: extra listings in the page tree; see place_service.go.
	cache              *redis.Client
	fieldSwitch        *FieldSwitchService // Optional: a game system's one-time field switch; see field_switch.go.
}

// NewHandler creates a new entity handler.
func NewHandler(service EntityService) *Handler {
	return &Handler{service: service}
}

// SetContentTemplateService sets the content template service for applying
// templates during entity creation.
func (h *Handler) SetContentTemplateService(svc ContentTemplateService) {
	h.contentTemplateSvc = svc
}

// SetAuditService sets the audit service for recording entity mutations.
// Called after all plugins are wired to avoid initialization order issues.
func (h *Handler) SetAuditService(svc audit.AuditService) {
	h.auditSvc = svc
}

// SetAddonChecker sets the addon checker for conditional feature rendering.
// Called after all plugins are wired to avoid initialization order issues.
func (h *Handler) SetAddonChecker(svc AddonChecker) {
	h.addonSvc = svc
}

// isAddonEnabled checks whether a specific addon is enabled for the campaign.
// Fails open (returns true) if the addon service is not wired or on DB errors,
// matching the fail-open convention used by RequireAddon middleware.
func (h *Handler) isAddonEnabled(ctx context.Context, campaignID, slug string) bool {
	if h.addonSvc == nil {
		return true
	}
	enabled, err := h.addonSvc.IsEnabledForCampaign(ctx, campaignID, slug)
	return err != nil || enabled
}

// toAnyMaps converts []map[string]string to []map[string]any for JSON
// serialization alongside entity results that include non-string fields.
func toAnyMaps(src []map[string]string) []map[string]any {
	out := make([]map[string]any, len(src))
	for i, m := range src {
		a := make(map[string]any, len(m))
		for k, v := range m {
			a[k] = v
		}
		out[i] = a
	}
	return out
}

// SetBlockRegistry sets the block registry for the block-types API endpoint.
// Called after all plugins have registered their block types.
func (h *Handler) SetBlockRegistry(reg *BlockRegistry) {
	h.blockRegistry = reg
}

// SetTagFetcher sets the tag fetcher for populating entity tags in list views.
// Called after all plugins are wired to avoid initialization order issues.
func (h *Handler) SetTagFetcher(f EntityTagFetcher) {
	h.tagFetcher = f
}

// SetTimelineSearcher sets the timeline searcher for @mention results.
// Called after all plugins are wired to avoid initialization order issues.
func (h *Handler) SetTimelineSearcher(ts TimelineSearcher) {
	h.timelineSearcher = ts
}

// SetMapSearcher sets the map searcher for quick search results.
// Called after all plugins are wired to avoid initialization order issues.
func (h *Handler) SetMapSearcher(ms MapSearcher) {
	h.mapSearcher = ms
}

// SetCalendarSearcher sets the calendar event searcher for quick search results.
// Called after all plugins are wired to avoid initialization order issues.
func (h *Handler) SetCalendarSearcher(cs CalendarSearcher) {
	h.calendarSearcher = cs
}

// SetSessionSearcher sets the session searcher for quick search results.
// Called after all plugins are wired to avoid initialization order issues.
func (h *Handler) SetSessionSearcher(ss SessionSearcher) {
	h.sessionSearcher = ss
}

// SetSystemSearcher sets the system searcher for quick search results.
// Called after all plugins are wired to avoid initialization order issues.
func (h *Handler) SetSystemSearcher(ms SystemSearcher) {
	h.systemSearcher = ms
}

// SetMemberLister sets the member lister for the permissions UI.
// Called after all plugins are wired to avoid initialization order issues.
func (h *Handler) SetMemberLister(ml MemberLister) {
	h.memberLister = ml
}

// SetGroupLister sets the group lister for the permissions UI.
// Called after all plugins are wired to avoid initialization order issues.
func (h *Handler) SetGroupLister(gl GroupLister) {
	h.groupLister = gl
}

// SetWidgetBlockLister sets the extension widget block lister for the template
// editor palette. Extension widgets appear as additional block types.
func (h *Handler) SetWidgetBlockLister(wbl WidgetBlockLister) {
	h.widgetBlockLister = wbl
	// The registry resolves an extension widget's tile sizes through the
	// same lister, so a tile section can be validated and drawn.
	if h.blockRegistry != nil {
		h.blockRegistry.SetWidgetLister(wbl)
	}
}

// SetFolderService wires the folder rules behind the sidebar's create,
// rename and delete endpoints.
func (h *Handler) SetFolderService(f FolderService) { h.folders = f }

// SetSidebarNodeRepo sets the sidebar node repository for folder operations.
func (h *Handler) SetSidebarNodeRepo(repo SidebarNodeRepository) {
	h.sidebarNodeRepo = repo
}

// SetFavoriteRepo sets the favorite repository for bookmark operations.
func (h *Handler) SetFavoriteRepo(repo FavoriteRepository) {
	h.favoriteRepo = repo
}

// SetSavedFilterRepo sets the saved filter repository for tag filter presets.
func (h *Handler) SetSavedFilterRepo(repo SavedFilterRepository) {
	h.savedFilterRepo = repo
}

// SetCache sets the Redis client for API response caching (e.g., entity names).
func (h *Handler) SetCache(rdb *redis.Client) {
	h.cache = rdb
}

// logAudit fires a fire-and-forget audit entry. Errors are logged but
// never block the primary operation.
func (h *Handler) logAudit(c *echo.Context, campaignID, action, entityID, entityName string) {
	if h.auditSvc == nil {
		return
	}
	userID := auth.GetUserID(c)
	if err := h.auditSvc.Log(c.Request().Context(), &audit.AuditEntry{
		CampaignID: campaignID,
		UserID:     userID,
		Action:     action,
		EntityType: "entity",
		EntityID:   entityID,
		EntityName: entityName,
	}); err != nil {
		slog.Warn("audit log failed", slog.String("action", action), slog.Any("error", err))
	}
}

// logAuditWithDetails is like logAudit but attaches a structured Details map
// (e.g. the new owner on an ownership change). Fire-and-forget; never blocks.
func (h *Handler) logAuditWithDetails(c *echo.Context, campaignID, action, entityID, entityName string, details map[string]any) {
	if h.auditSvc == nil {
		return
	}
	userID := auth.GetUserID(c)
	if err := h.auditSvc.Log(c.Request().Context(), &audit.AuditEntry{
		CampaignID: campaignID,
		UserID:     userID,
		Action:     action,
		EntityType: "entity",
		EntityID:   entityID,
		EntityName: entityName,
		Details:    details,
	}); err != nil {
		slog.Warn("audit log failed", slog.String("action", action), slog.Any("error", err))
	}
}

// --- Entity CRUD ---

// Index renders the entity list page (GET /campaigns/:id/entities).
func (h *Handler) Index(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	role := cc.VisibilityRole()
	campaignID := cc.Campaign.ID
	userID := auth.GetUserID(c)

	page, _ := strconv.Atoi(c.QueryParam("page"))
	opts := DefaultListOptions()
	if page > 0 {
		opts.Page = page
	}
	if sort := c.QueryParam("sort"); sort == "updated" || sort == "created" || sort == "name" {
		opts.Sort = sort
	}

	// Resolve entity type filter from shortcut route or query param.
	var typeID int
	var activeTypeSlug string
	var activeEntityType *EntityType
	if slug, ok := c.Get("entity_type_slug").(string); ok && slug != "" {
		activeTypeSlug = slug
		et, err := h.service.GetEntityTypeBySlug(c.Request().Context(), campaignID, slug)
		if err == nil {
			typeID = et.ID
			activeEntityType = et
		} else if apperror.SafeCode(err) != http.StatusNotFound {
			// A lookup failure is not "no such category"; do not dress it as one.
			return err
		}
	} else if tid, _ := strconv.Atoi(c.QueryParam("type")); tid > 0 {
		typeID = tid
		et, err := h.service.GetEntityTypeByID(c.Request().Context(), tid)
		if err == nil {
			activeEntityType = et
		}
	}

	// A DM-only category, or another campaign's, does not exist for this
	// viewer: the page answers exactly as it does for a category that was
	// never made (a slug is not found, a type id lists nothing), so neither
	// its name nor whether it exists can be told apart.
	if activeEntityType != nil && (activeEntityType.CampaignID != campaignID || !ViewerSeesType(activeEntityType, role)) {
		activeEntityType = nil
		if activeTypeSlug != "" {
			typeID = 0
		}
	}
	// An address that names no category is a dead link, not All pages; a
	// stale or mistyped URL must not look like a working list.
	if activeTypeSlug != "" && activeEntityType == nil {
		return apperror.NewNotFound("category not found")
	}

	// Fetch entity types for sidebar filter and counts. Non-fatal: degrade
	// gracefully if these fail (page still renders, just without filters).
	entityTypes, err := h.service.GetEntityTypes(c.Request().Context(), campaignID)
	if err != nil {
		slog.Warn("failed to load entity types for list page", slog.Any("error", err))
	}
	entityTypes = TypesForViewer(entityTypes, role)
	counts, err := h.service.CountByType(c.Request().Context(), campaignID, role, userID)
	if err != nil {
		slog.Warn("failed to load entity counts for list page", slog.Any("error", err))
	}

	// The search box filters this same page in place; one character is
	// treated as no query, matching Search's two-character floor.
	var entities []Entity
	var total int
	if q := strings.TrimSpace(c.QueryParam("q")); len(q) >= 2 {
		opts.Query = q
		entities, total, err = h.service.Search(c.Request().Context(), campaignID, q, typeID, role, userID, opts)
	} else {
		entities, total, err = h.service.List(c.Request().Context(), campaignID, typeID, role, userID, opts)
	}
	if err != nil {
		return err
	}

	// Batch-fetch tags for all entities in the list to show chips on cards.
	if h.tagFetcher != nil && len(entities) > 0 {
		entityIDs := make([]string, len(entities))
		for i := range entities {
			entityIDs[i] = entities[i].ID
		}
		// The owner and Co-DMs see dm_only tags; Scribes and Players see only
		// public tags.
		cc := campaigns.GetCampaignContext(c)
		includeDmOnly := cc != nil && cc.CanAuthorDmOnly()
		if tagsMap, err := h.tagFetcher.GetEntityTagsBatch(c.Request().Context(), entityIDs, includeDmOnly); err == nil {
			for i := range entities {
				if t, ok := tagsMap[entities[i].ID]; ok {
					entities[i].Tags = t
				}
			}
		} else {
			slog.Warn("failed to batch-fetch entity tags for list", slog.Any("error", err))
		}
	}

	h.addOpenings(c, cc, entities)

	csrfToken := middleware.GetCSRFToken(c)

	// When viewing a specific category (type), render the category dashboard.
	if activeEntityType != nil {
		h.addFieldSwitchView(c, cc, activeEntityType)
		parentIDs := make([]string, len(entities))
		for i := range entities {
			parentIDs[i] = entities[i].ID
		}
		if links := h.loadTreePlaces(c.Request().Context(), cc, parentIDs, int(cc.VisibilityRole()), userID, nil); len(links) > 0 {
			c.SetRequest(c.Request().WithContext(withTreePlaces(c.Request().Context(), links)))
		}
		if middleware.IsHTMX(c) {
			return middleware.Render(c, http.StatusOK,
				CategoryDashboardContent(cc, activeEntityType, entities, counts, total, opts, csrfToken))
		}
		return middleware.Render(c, http.StatusOK,
			CategoryDashboardPage(cc, activeEntityType, entities, counts, total, opts, csrfToken))
	}

	// Otherwise render the "All Pages" grid.
	if middleware.IsHTMX(c) {
		return middleware.Render(c, http.StatusOK,
			EntityListContent(cc, entities, entityTypes, counts, total, opts, typeID, activeTypeSlug, csrfToken))
	}
	return middleware.Render(c, http.StatusOK,
		EntityIndexPage(cc, entities, entityTypes, counts, total, opts, typeID, activeTypeSlug, csrfToken))
}

// NewForm renders the entity creation form (GET /campaigns/:id/entities/new).
//
// When the ?type= preselect is a top-level entity_type that has sub-category
// children, those children are passed through as layout variants so the form
// can render a variant picker scoped to that category. Sub-category entity_types
// are not navigable collections — they carry the layout differentiation.
func (h *Handler) NewForm(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityTypes, _ := h.service.GetEntityTypes(c.Request().Context(), cc.Campaign.ID)
	entityTypes = TypesForViewer(entityTypes, cc.VisibilityRole())
	csrfToken := middleware.GetCSRFToken(c)
	preselect, _ := strconv.Atoi(c.QueryParam("type"))

	// Collect sub-category variants for the preselected parent, if any.
	// These drive the "Create as: Default | Test | Monster" picker on the form.
	variants := collectVariants(entityTypes, preselect)

	// Pre-fill parent if ?parent_id= is set (from "Create sub-page" button).
	var parentEntity *Entity
	if parentID := c.QueryParam("parent_id"); parentID != "" {
		// A parent the viewer cannot see is left off, so the form never names it.
		if parent, err := h.viewableCampaignEntity(c, cc, parentID); err == nil {
			parentEntity = parent
		}
	}

	// The form opens on what the page will really be given, so its sentence
	// about who sees it is true before the person touches anything.
	var preselected *EntityType
	for i := range entityTypes {
		if entityTypes[i].ID == preselect {
			preselected = &entityTypes[i]
		}
	}
	draft := NewPageDraft{IsPrivate: newPageStartsHidden(cc, preselected), Return: openedFrom(c)}

	// ?sheet=1 is the small sheet over the place the person is on: the form
	// alone, for new_page_sheet.js to put in a dialog.
	if c.QueryParam("sheet") == "1" {
		draft.Sheet = true
		return middleware.Render(c, http.StatusOK, EntityNewSheet(cc, entityTypes, preselect, variants, parentEntity, prefillName(c.QueryParam("name")), csrfToken, draft))
	}
	// ?name= comes from quick search's "Create a page named …" row.
	return middleware.Render(c, http.StatusOK, EntityNewPage(cc, entityTypes, preselect, variants, parentEntity, prefillName(c.QueryParam("name")), csrfToken, "", draft))
}

// addOpenings gives each listed page with no picture its first words, for the
// Gallery tile that stands in for the picture. The words go through
// servedText first, so a reader never gets a secret or the name of a page
// they can't open that a row would not have shown.
func (h *Handler) addOpenings(c *echo.Context, cc *campaigns.CampaignContext, entities []Entity) {
	for i := range entities {
		e := &entities[i]
		if (e.ImagePath != nil && *e.ImagePath != "") || e.EntryHTML == nil || *e.EntryHTML == "" {
			continue
		}
		if _, served, _ := h.servedText(c, cc, nil, e.EntryHTML); served != nil {
			e.Opening = previewExcerpt(*served)
		}
	}
}

// prefillName is a name to start the create form with, trimmed and cut to the
// field's own limit so a long link can't overflow it.
func prefillName(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200])
	}
	return s
}

// collectVariants returns the parent entity_type plus all its child entity_types,
// flattened in a stable order (parent first, then children by sort_order / name
// which is already ListByCampaign's ORDER BY). Returns nil if preselect is zero,
// unknown, or a type that has no children — the caller treats this as "no
// variant picker, use the normal category dropdown."
func collectVariants(entityTypes []EntityType, preselect int) []EntityType {
	if preselect <= 0 {
		return nil
	}
	var parent *EntityType
	for i := range entityTypes {
		if entityTypes[i].ID == preselect {
			parent = &entityTypes[i]
			break
		}
	}
	if parent == nil || parent.ParentTypeID != nil {
		return nil
	}
	variants := []EntityType{*parent}
	for i := range entityTypes {
		et := entityTypes[i]
		if et.ParentTypeID != nil && *et.ParentTypeID == parent.ID && et.Enabled {
			variants = append(variants, et)
		}
	}
	if len(variants) == 1 {
		return nil // No children — caller falls back to the normal dropdown.
	}
	return variants
}

// Create processes the entity creation form (POST /campaigns/:id/entities).
func (h *Handler) Create(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	var req CreateEntityRequest
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}

	// Validate field lengths before processing.
	if err := apperror.ValidateRequired("name", req.Name); err != nil {
		return err
	}
	if err := apperror.ValidateStringLength("name", req.Name, apperror.MaxNameLength); err != nil {
		return err
	}

	fieldsData := h.parseFieldsFromForm(c, cc.Campaign.ID, req.EntityTypeID)

	userID := auth.GetUserID(c)

	// Resolve visibility against the campaign's DefaultVisibility setting.
	//
	// The form always sends is_private ("true" or "false") because it tells
	// the person which one it will save. An explicit false has to reach the
	// resolver as false, not as absent, or a campaign whose pages start
	// hidden would hide a page the person chose to show. The merge itself
	// lives in CampaignSettings.ResolveNewEntityPrivacy, the single
	// implementation every creation path shares.
	requestedPrivacy := patch.Absent[bool]()
	if req.IsPrivate != nil {
		requestedPrivacy = patch.Of(*req.IsPrivate)
	}
	isPrivate := cc.NewPagePrivacy(requestedPrivacy)
	if err := h.requireCreatableType(c, cc, req.EntityTypeID); err != nil {
		return err
	}

	input := CreateEntityInput{
		Name:         req.Name,
		EntityTypeID: req.EntityTypeID,
		TypeLabel:    req.TypeLabel,
		ParentID:     req.ParentID,
		IsPrivate:    isPrivate,
		// The form always states who sees the page, and a member who cannot
		// hide pages gets a visible one; either way it is the person's, not
		// a fallback.
		PrivacyChosen: req.IsPrivate != nil || !cc.CanAuthorDmOnly(),
		FieldsData:    fieldsData,
	}

	entity, err := h.service.Create(c.Request().Context(), cc.Campaign.ID, userID, input)
	if err != nil {
		entityTypes, _ := h.service.GetEntityTypes(c.Request().Context(), cc.Campaign.ID)
		entityTypes = TypesForViewer(entityTypes, cc.VisibilityRole())
		csrfToken := middleware.GetCSRFToken(c)
		errMsg := apperror.UserMessage(err, "failed to create entity")
		// Preserve the same variant-aware picker across error re-render so a
		// failed submission doesn't drop the user back to the flat dropdown.
		variants := collectVariants(entityTypes, req.EntityTypeID)
		// Nothing the person chose is forgotten: the parent they were
		// adding under, and the descriptor, template and visibility.
		var parentEntity *Entity
		if req.ParentID != "" {
			if parent, perr := h.service.GetByID(c.Request().Context(), req.ParentID); perr == nil && parent.CampaignID == cc.Campaign.ID {
				parentEntity = parent
			}
		}
		// The mark on the redrawn form is what the page would have been given,
		// so it stays true after a refusal.
		draft := NewPageDraft{TypeLabel: req.TypeLabel, TemplateID: req.TemplateID, IsPrivate: isPrivate, Return: openedFrom(c), Sheet: req.Sheet}
		// A form posted by htmx replaces only itself; the page around it is
		// already on screen.
		if middleware.IsHTMX(c) {
			return middleware.Render(c, http.StatusOK, EntityCreateFormComponent(cc, entityTypes, req.EntityTypeID, variants, parentEntity, prefillName(req.Name), csrfToken, errMsg, draft))
		}
		return middleware.Render(c, http.StatusOK, EntityNewPage(cc, entityTypes, req.EntityTypeID, variants, parentEntity, prefillName(req.Name), csrfToken, errMsg, draft))
	}

	// Apply content template if one was selected.
	if req.TemplateID > 0 && h.contentTemplateSvc != nil {
		tmpl, tmplErr := h.contentTemplateSvc.GetByID(c.Request().Context(), req.TemplateID)
		if tmplErr == nil && tmpl.ContentJSON != "" {
			// IDOR check: template must belong to this campaign or be global.
			if tmpl.CampaignID != nil && *tmpl.CampaignID != cc.Campaign.ID {
				slog.Warn("content template IDOR blocked",
					slog.Int("template_id", req.TemplateID),
					slog.String("campaign_id", cc.Campaign.ID),
				)
			} else if shaped := h.contentTemplateSvc.ForViewer(c.Request().Context(), []ContentTemplate{*tmpl}, cc.CanAuthorDmOnly()); len(shaped) == 0 {
				// The same template a reader below the DM team is not listed:
				// one for a DM-only category is not applied by its id either.
				slog.Warn("content template not open to this writer",
					slog.Int("template_id", req.TemplateID),
					slog.String("campaign_id", cc.Campaign.ID),
				)
			} else if err := h.service.UpdateEntry(c.Request().Context(), entity.ID, shaped[0].ContentJSON, shaped[0].ContentHTML); err != nil {
				slog.Warn("failed to apply content template",
					slog.Int("template_id", req.TemplateID),
					slog.String("entity_id", entity.ID),
					slog.Any("error", err),
				)
			}
		}
	}

	h.logAudit(c, cc.Campaign.ID, audit.ActionEntityCreated, entity.ID, entity.Name)

	return middleware.HTMXRedirect(c, newPageURL(cc.Campaign.ID, entity.ID))
}

// showPage is everything the entity page and the DM Screen's sheet draw from,
// gathered once so the two views cannot disagree about what a viewer may see.
type showPage struct {
	cc              *campaigns.CampaignContext
	entity          *Entity
	entityType      *EntityType
	ancestors       []Entity
	children        []Entity
	showAttributes  bool
	showCalendar    bool
	claimingEnabled bool
	ownerName       string
	csrfToken       string
	userID          string
}

// Show renders the entity profile page (GET /campaigns/:id/entities/:eid).
func (h *Handler) Show(c *echo.Context) error {
	p, err := h.prepareShow(c)
	if err != nil {
		return err
	}
	// An owner viewing as a player gets the page drawn for a player, without
	// Edit page, the pens or the empty-picture upload. Access was decided
	// above on the real role.
	if campaigns.ViewingAsPlayer(c, p.cc) {
		p.cc = p.cc.PlayerPreview()
	}
	// Create lands here with ?write=1 and the text opens ready to type.
	if c.QueryParam(startWritingParam) == "1" {
		c.SetRequest(c.Request().WithContext(withStartWriting(c.Request().Context())))
	}
	// The Sheet history button shows only to someone the drawer would open for.
	if h.sheetHistory != nil {
		_, shErr := h.sheetHistoryFor(c.Request().Context(), p.cc, p.entity, p.userID)
		c.SetRequest(c.Request().WithContext(withSheetHistoryOn(c.Request().Context(), shErr == nil)))
	}
	// The page's tags, connections, words and attributes arrive with it, so
	// nothing lands late and pushes the text down. Built from the viewer
	// the page is drawn for.
	c.SetRequest(c.Request().WithContext(withFirstPaint(c.Request().Context(),
		h.newFirstPaint(c, p.cc, p.entity, p.userID, p.showAttributes))))
	return middleware.Render(c, http.StatusOK, EntityShowPage(p.cc, p.entity, p.entityType, p.ancestors, p.children, p.showAttributes, p.showCalendar, p.claimingEnabled, p.ownerName, p.csrfToken, p.userID))
}

// Sheet renders a DM-only page's body without the site chrome, for the DM
// Screen to open over itself (GET /campaigns/:id/entities/:eid/sheet). It is
// for the DM team and for Adventures pages only; anything else answers the
// same not-found as a page that does not exist, so the route cannot be used to
// probe for pages.
func (h *Handler) Sheet(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if !cc.CanAuthorDmOnly() {
		return apperror.NewNotFound("entity not found")
	}
	p, err := h.prepareShow(c)
	if err != nil {
		return err
	}
	if !p.entityType.DMOnly() {
		return apperror.NewNotFound("entity not found")
	}
	return middleware.Render(c, http.StatusOK, EntitySheet(p.cc, p.entity, p.entityType, p.ancestors, p.children, p.showAttributes, p.showCalendar, p.claimingEnabled, p.ownerName, p.csrfToken, p.userID))
}

// prepareShow loads the page for the viewer and puts the render context on the
// request. Every denial is the same not-found, so a hidden page is
// indistinguishable from a missing one.
func (h *Handler) prepareShow(c *echo.Context) (*showPage, error) {
	return h.prepareShowFor(c, c.Param("eid"))
}

// prepareShowFor is prepareShow for a page named by the caller rather than
// the route, so the Customizer's page layout can draw blocks as that page shows them.
func (h *Handler) prepareShowFor(c *echo.Context, entityID string) (*showPage, error) {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return nil, apperror.NewInternal(fmt.Errorf("campaign context is nil for entity show"))
	}

	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return nil, err
	}

	// IDOR protection: verify entity belongs to the campaign in the URL.
	if entity.CampaignID != cc.Campaign.ID {
		return nil, apperror.NewNotFound("entity not found")
	}

	// Visibility check: verify the user can view this entity.
	userID := auth.GetUserID(c)
	// Use VisibilityRole(), not raw MemberRole: it promotes a DM-granted
	// member to Owner for visibility purposes so a Co-DM can open a dm_only
	// entity (ADR-057 slice 1). Read (CanView) gate only.
	access, err := h.service.CheckEntityAccess(c.Request().Context(), entity.ID, int(cc.VisibilityRole()), userID)
	if err != nil || !access.CanView {
		return nil, apperror.NewNotFound("entity not found")
	}

	entityType, err := h.service.GetEntityTypeByID(c.Request().Context(), entity.EntityTypeID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("get entity type %d: %w", entity.EntityTypeID, err))
	}
	// The page is drawn with the layout it wears, which may be one of its
	// category's named layouts rather than the main one.
	entityType, layoutCtx := h.wornLayout(c.Request().Context(), cc, entity, entityType)
	c.SetRequest(c.Request().WithContext(layoutCtx))
	// A map handed to players opens as the map, whatever the item category's
	// layout holds.
	entityType = withHandoutMap(entity, entityType)

	// Fetch ancestor chain for breadcrumbs and children for sub-page listing.
	// Backlinks load asynchronously via HTMX to keep page load fast.
	// Both must use cc.VisibilityRole(), matching the CheckEntityAccess call
	// above: raw MemberRole would let a hidden ancestor or child leak into a
	// Co-DM's breadcrumb/sub-page list (ADR-057 slice 2).
	ancestors, _ := h.service.GetAncestors(c.Request().Context(), entity.ID, int(cc.VisibilityRole()), userID)
	children, _ := h.service.GetChildren(c.Request().Context(), entity.ID, int(cc.VisibilityRole()), userID)
	// For a viewer who sees more than players, mark the sub-pages a player
	// (the player role, no personal grants) wouldn't see, so player view can
	// hide them. Display only; access is decided above.
	var playerHidden map[string]bool
	if cc.VisibilityRole() > int(campaigns.RolePlayer) && len(children) > 0 {
		if asPlayer, err := h.service.GetChildren(c.Request().Context(), entity.ID, int(campaigns.RolePlayer), ""); err == nil {
			playerHidden = playerHiddenIDs(entityIDs(children), entityIDs(asPlayer))
		}
	}

	// Check if the "attributes" addon is enabled for this campaign.
	// Defaults to true (show attributes) if addon checker is not wired or
	// the addon hasn't been explicitly disabled.
	showAttributes := true
	if h.addonSvc != nil {
		enabled, err := h.addonSvc.IsEnabledForCampaign(c.Request().Context(), cc.Campaign.ID, "attributes")
		if err == nil {
			showAttributes = enabled
		}
	}

	// Check if the "calendar" addon is enabled — gates the lazy-loaded
	// entity-events fragment. Without this gate, the HTMX request to the
	// calendar endpoint would fire unconditionally, and any error (auth
	// mismatch, missing calendar, etc.) would trigger HX-Retarget:body
	// in the error handler, replacing the entire entity page.
	showCalendar := false
	if h.addonSvc != nil {
		enabled, err := h.addonSvc.IsEnabledForCampaign(c.Request().Context(), cc.Campaign.ID, "calendar")
		if err == nil {
			showCalendar = enabled
		}
	}

	csrfToken := middleware.GetCSRFToken(c)

	// Player Character Claiming: gate the claim affordance on the
	// addon, and resolve the current owner's display name for the "Claimed by"
	// banner. The member lookup only runs when the entity is actually claimed,
	// and only for members: a visitor sees the character, not who plays it.
	// An NPC's page never offers a claim: the Characters page lists it under
	// NPCs, and the owner's Playable mark is what moves it to the party.
	npcPage := h.isNPCPage(c.Request().Context(), cc.Campaign.ID, entity, entityType)
	claimingEnabled := !npcPage && h.isAddonEnabled(c.Request().Context(), cc.Campaign.ID, AddonPlayerCharacterClaiming)
	ownerName := ""
	if entity.OwnerUserID != nil && h.memberLister != nil && cc.MemberRole >= campaigns.RolePlayer {
		if members, mErr := h.memberLister.ListMembers(c.Request().Context(), cc.Campaign.ID); mErr == nil {
			ownerName = resolveOwnerName(entity.OwnerUserID, ownerDisplayNames(members))
		} else {
			slog.Warn("claim banner: owner name lookup failed",
				slog.String("entity_id", entity.ID), slog.Any("error", mErr))
		}
	}

	// Point the sidebar at the entity's category (e.g. /campaigns/{id}/city):
	// /entities/{eid} matches no category row. The hint also names the page,
	// which the category's row shows while it is open.
	// The page is shown as its version for the era the main calendar is in,
	// when it has one; the DM can pick another era in the Eras panel.
	reqCtx := withNPCPage(c.Request().Context(), npcPage)
	entity, eraV := h.applyEraView(reqCtx, cc, entity, entityType, userID, c.QueryParam("era"), c.QueryParam("hl"))
	h.fillStandIn(reqCtx, cc, entity, entityType)

	categoryPath := fmt.Sprintf("/campaigns/%s/%s", cc.Campaign.ID, entityType.Slug)
	ctx := layouts.SetActivePath(reqCtx, categoryPath)
	ctx = withEraView(ctx, eraV)
	ctx = withPageMoons(ctx, h.loadPageMoons(c.Request().Context(), cc, entity.ID, userID))
	ctx = layouts.WithNavHint(ctx, layouts.NavHint{TypeID: entityType.ID, PageName: entity.Name})
	// Install the per-request singleton tracker — RenderBlock uses it to
	// detect duplicate singleton blocks (e.g., two map_editor on one
	// page) and swap the second instance for an inline error rather
	// than letting their fixed DOM IDs collide silently.
	ctx = WithSingletonTracker(ctx)

	// Effective-visibility glance — Scribe+ only. Compute
	// the entity's configured visibility plus any tag grants that widen it, and
	// inject it for the show-page header badge so a tag can never silently
	// expose content. A grant-lookup failure degrades to the base 3-state badge.
	if cc.MemberRole >= campaigns.RoleScribe && h.tagFetcher != nil {
		grants, gerr := h.tagFetcher.GetEntityTagGrants(c.Request().Context(), cc.Campaign.ID, entity.ID)
		if gerr != nil {
			slog.Warn("effective-visibility glance: grant lookup failed",
				slog.String("entity_id", entity.ID), slog.Any("error", gerr))
		}
		ev := ComputeEffectiveVisibility(entity, grants)
		ctx = WithEffectiveVisibility(ctx, &ev)
	}

	ctx = withPageChildren(ctx, children)
	ctx = withPlayerHidden(ctx, playerHidden)
	ctx = withPagePlaces(ctx, h.loadPagePlaces(c.Request().Context(), cc, entity,
		cc.MemberRole >= campaigns.RoleScribe && access.CanEdit && !campaigns.ViewingAsPlayer(c, cc), userID))
	ctx = withPageParent(ctx, parentOfEntity(entity, ancestors))
	ctx = withOpenHistory(ctx, c.QueryParam("history"))
	companion := h.pageCompanionFor(c.Request().Context(), cc, entity, entityType, ownerName, userID)
	ctx = withPageCompanion(ctx, companion)

	// The items-and-money panel another plugin serves: drawn where the layout
	// places it, and on its own only on player-character pages without it
	// (or a page a game-system renderer owns, which has no layout to place
	// it in). The addon switch is only checked when one of those applies.
	// Members only: the panel's route is for players and up, and asking for
	// it as a signed-out visitor sends htmx's whole tab to the sign-in page.
	if p := h.characterPanel; p != nil && p.URL != nil && cc.MemberRole >= campaigns.RolePlayer {
		auto := autoCharacterPanel(entityType) ||
			(hasEntityShowRenderer(ctx, entityType) && mayHoldCharacterPanel(entityType))
		placed := layoutPlacesBlock(entityType.Layout, BlockCharacterItems)
		if (auto || placed) && h.isAddonEnabled(c.Request().Context(), cc.Campaign.ID, p.Addon) &&
			(p.Draws == nil || p.Draws(c.Request().Context(), cc.Campaign.ID, entity.ID, userID, int(cc.VisibilityRole()))) {
			ctx = withPagePanelURL(ctx, p.URL(cc.Campaign.ID, entity.ID))
			if auto {
				ctx = withAutoPagePanel(ctx)
			}
		}
	}

	// A page renderer has no layout to add the block to, so only layout
	// pages draw it on their own.
	if !hasEntityShowRenderer(ctx, entityType) && h.autoNoticeBoards(c.Request().Context(), cc.Campaign.ID, entity, entityType) {
		ctx = withAutoBoards(ctx)
	}

	// Widget panels the enabled game system mounts under the title. The
	// resolver owns the system and page-type rules; this only carries the result.
	if r := h.systemPanels; r != nil {
		if panels := r(c.Request().Context(), cc.Campaign.ID, entityType, panelsClaimed(entity, companion)); len(panels) > 0 {
			ctx = withSystemPanels(ctx, panels)
		}
	}

	c.SetRequest(c.Request().WithContext(ctx))

	return &showPage{
		cc: cc, entity: entity, entityType: entityType, ancestors: ancestors, children: children,
		showAttributes: showAttributes, showCalendar: showCalendar, claimingEnabled: claimingEnabled,
		ownerName: ownerName, csrfToken: csrfToken, userID: userID,
	}, nil
}

// Clone creates a copy of an entity (POST /campaigns/:id/entities/:eid/clone).
// Copies name (with " (Copy)" suffix), entry, fields, image, parent, privacy,
// field overrides, popup config, and tags. Does NOT copy relations.
func (h *Handler) Clone(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewInternal(fmt.Errorf("campaign context is nil for entity clone"))
	}

	userID := auth.GetUserID(c)
	entityID := c.Param("eid")
	clone, err := h.service.Clone(c.Request().Context(), cc.Campaign.ID, userID, entityID)
	if err != nil {
		return err
	}

	h.logAudit(c, cc.Campaign.ID, "entity.clone", clone.ID, clone.Name)

	// Redirect to the edit page of the new clone so user can review/rename.
	return middleware.HTMXRedirect(c, fmt.Sprintf("/campaigns/%s/entities/%s/edit", cc.Campaign.ID, clone.ID))
}

// EditForm redirects to the entity show page. The separate edit form has been
// replaced by inline editing on the show page (metadata panel + rich text editor).
// Kept as a redirect for backwards compatibility with bookmarks and old links.
func (h *Handler) EditForm(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")
	return c.Redirect(http.StatusFound, fmt.Sprintf("/campaigns/%s/entities/%s", cc.Campaign.ID, entityID))
}

// Update processes the entity edit form (PUT /campaigns/:id/entities/:eid).
func (h *Handler) Update(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")
	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return err
	}

	// IDOR protection.
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}

	var req UpdateEntityRequest
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}

	fieldsData := h.parseFieldsFromForm(c, cc.Campaign.ID, entity.EntityTypeID)

	// IsPrivate intentionally omitted: the form doesn't carry it (the
	// permissions card owns it via /permissions). A nil
	// IsPrivate means the service preserves the entity's current value
	// instead of resetting it to false on every save. See model.go
	// UpdateEntityInput for the rationale.
	//
	// This is the legacy full-form PUT: the edit form posts name, descriptor,
	// parent and entry on every save, so each is wrapped PRESENT — an empty
	// descriptor or parent select still means "clear", exactly as before.
	input := UpdateEntityInput{
		Name:              patch.Of(req.Name),
		TypeLabel:         patch.Of(req.TypeLabel),
		ParentID:          patch.Of(req.ParentID),
		Entry:             patch.Of(req.Entry),
		FieldsData:        fieldsData,
		ExpectedUpdatedAt: req.ExpectedUpdatedAt,
	}
	// A writer served the player copy keeps the hidden parts as stored: text
	// with hidden parts is left alone, and hidden fields keep their values.
	userID := auth.GetUserID(c)
	if !cc.CanAuthorDmOnly() {
		if h.textLocked(c, cc, entity.Entry, entity.EntryHTML) {
			input.Entry = patch.Absent[string]()
		}
		if et, err := h.service.GetEntityTypeByID(c.Request().Context(), entity.EntityTypeID); err == nil {
			input.FieldsData = keepRestrictedFields(entity.FieldsData, fieldsData, restrictedFieldKeys(entity, et, false, entity.IsOwnedBy(userID)))
		}
	}

	_, err = h.service.Update(webWriteContext(c), entityID, input)
	if err != nil {
		entityTypes, _ := h.service.GetEntityTypes(c.Request().Context(), cc.Campaign.ID)
		entityTypes = TypesForViewer(entityTypes, cc.VisibilityRole())
		entityType, _ := h.service.GetEntityTypeByID(c.Request().Context(), entity.EntityTypeID)
		entity = h.servedCopy(c, cc, entity, entityType, userID)
		csrfToken := middleware.GetCSRFToken(c)
		errMsg := apperror.UserMessage(err, "failed to update entity")
		// Fetch parent for re-rendering form.
		var parentEntity *Entity
		if entity.ParentID != nil {
			parent, pErr := h.service.GetByID(c.Request().Context(), *entity.ParentID)
			if pErr == nil {
				parentEntity = parent
			}
		}
		return middleware.Render(c, http.StatusOK, EntityEditPage(cc, entity, entityType, entityTypes, parentEntity, csrfToken, errMsg))
	}

	h.logAudit(c, cc.Campaign.ID, audit.ActionEntityUpdated, entityID, entity.Name)

	return middleware.HTMXRedirect(c, "/campaigns/"+cc.Campaign.ID+"/entities/"+entityID)
}

// Delete removes an entity (DELETE /campaigns/:id/entities/:eid).
func (h *Handler) Delete(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")

	// IDOR protection: verify entity belongs to the campaign.
	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}

	if err := h.service.Delete(c.Request().Context(), entityID); err != nil {
		return err
	}

	h.logAudit(c, cc.Campaign.ID, audit.ActionEntityDeleted, entityID, entity.Name)

	notes := 0
	if h.trashNotes != nil {
		notes = h.trashNotes.TrashedNoteCount(c.Request().Context(), cc.Campaign.ID, entityID)
	}
	return middleware.HTMXRedirect(c, trashedRedirectURL(cc.Campaign.ID, entityID, notes))
}

// trashedRedirectURL is where a delete lands. ?trashed= lets the list page
// offer Undo for the page that just went; ?notes= lets its message say how
// many Player Notes went with it. The count rides in the URL, not a second
// request, because it is only knowable at delete time and is only a number.
func trashedRedirectURL(campaignID, entityID string, notes int) string {
	u := "/campaigns/" + campaignID + "/entities?trashed=" + url.QueryEscape(entityID)
	if notes > 0 {
		u += "&notes=" + strconv.Itoa(notes)
	}
	return u
}

// TrashNoteCounter counts the Player Notes on a Trash item. The page safety
// service implements it.
type TrashNoteCounter interface {
	TrashedNoteCount(ctx context.Context, campaignID, rootID string) int
}

// SetTrashNoteCounter wires the note count shown after a delete. Unset, the
// message just says the page moved to the Trash.
func (h *Handler) SetTrashNoteCounter(nc TrashNoteCounter) {
	h.trashNotes = nc
}

// SearchPageHandler renders the dedicated search page with real-time filtering.
// GET /campaigns/:id/search
func (h *Handler) SearchPageHandler(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityTypes, err := h.service.GetEntityTypes(c.Request().Context(), cc.Campaign.ID)
	if err != nil {
		entityTypes = nil
	}
	entityTypes = TypesForViewer(entityTypes, cc.VisibilityRole())

	return middleware.Render(c, http.StatusOK, SearchPage(cc, entityTypes))
}

// SearchAPI handles entity search requests (GET /campaigns/:id/entities/search).
// Returns HTML fragments for HTMX callers and JSON for API callers (e.g., the
// @mention widget) based on the Accept header.
func (h *Handler) SearchAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	role := cc.VisibilityRole()
	userID := auth.GetUserID(c)
	query := c.QueryParam("q")
	typeID, _ := strconv.Atoi(c.QueryParam("type"))

	opts := DefaultListOptions()
	opts.PerPage = 20

	// Sidebar drill panel uses chunked loading: first 50, then more on demand.
	isSidebar := c.QueryParam("sidebar") == "1"
	if isSidebar {
		opts.PerPage = 50
		// An owner previewing as a player gets the player's tree, matching
		// the category counts beside it.
		if campaigns.ViewingAsPlayer(c, cc) {
			role = int(campaigns.RolePlayer)
		}
	}

	// The sidebar's hover peek asks for a category's five most recently
	// changed pages, seen as the sidebar sees them.
	if c.QueryParam("peek") == "1" {
		opts.PerPage = 5
		opts.Sort = "updated"
		if campaigns.ViewingAsPlayer(c, cc) {
			role = int(campaigns.RolePlayer)
		}
	}

	// Tag filtering: comma-separated tag slugs (AND logic).
	if tags := c.QueryParam("tags"); tags != "" {
		opts.TagSlugs = strings.Split(tags, ",")
	}

	// Pagination: allow callers to request a specific page.
	if p, _ := strconv.Atoi(c.QueryParam("page")); p > 1 {
		opts.Page = p
	}

	// The Search page asks for its two groups separately. Any other caller
	// leaves scope out and gets the whole answer, as quick search does.
	scope := c.QueryParam("scope")
	switch scope {
	case SearchScopeNamed, SearchScopeMention:
		opts.SearchScope = scope
	default:
		scope = ""
	}

	// Check if the caller wants JSON (used by the editor @mention widget).
	wantsJSON := strings.Contains(c.Request().Header.Get("Accept"), "application/json")

	// Use List (no search filter) when query is empty, Search when the user
	// has typed a query. This allows the sidebar drill panel to auto-load
	// all pages of a category without requiring a search term.
	var results []Entity
	var total int
	var err error

	if q := strings.TrimSpace(query); len(q) >= 2 {
		// When typeID references a parent, service.Search rolls up child
		// entity_types automatically (sub-category-as-template model), so no
		// per-type merge is needed here.
		results, total, err = h.service.Search(c.Request().Context(), cc.Campaign.ID, query, typeID, role, userID, opts)
	} else if q == "" {
		results, total, err = h.service.List(c.Request().Context(), cc.Campaign.ID, typeID, role, userID, opts)
	} else {
		// 1 character — not enough for search, return empty results.
		results, total = nil, 0
	}
	if err != nil {
		if _, ok := err.(*apperror.AppError); ok {
			if wantsJSON {
				return c.JSON(http.StatusOK, map[string]any{"results": []any{}, "total": 0})
			}
			return middleware.Render(c, http.StatusOK, SearchResultsFragment(nil, 0, cc))
		}
		return err
	}

	if wantsJSON {
		// Batch-fetch tags for all entities in the result set.
		var tagMap map[string][]EntityTagInfo
		if h.tagFetcher != nil && len(results) > 0 {
			ids := make([]string, len(results))
			for i, e := range results {
				ids[i] = e.ID
			}
			includeDM := role >= int(campaigns.RoleOwner)
			tagMap, _ = h.tagFetcher.GetEntityTagsBatch(c.Request().Context(), ids, includeDM)
		}

		items := make([]map[string]any, len(results))
		for i, e := range results {
			tags := tagMap[e.ID]
			if tags == nil {
				tags = []EntityTagInfo{}
			}
			item := map[string]any{
				"id":         e.ID,
				"name":       e.Name,
				"type_name":  e.TypeName,
				"type_icon":  e.TypeIcon,
				"type_color": e.TypeColor,
				"url":        fmt.Sprintf("/campaigns/%s/entities/%s", cc.Campaign.ID, e.ID),
				"tags":       tags,
				"sort_order": e.SortOrder,
			}
			if e.ParentID != nil {
				item["parent_id"] = *e.ParentID
			}
			// The Search page draws the descriptor beside the category and
			// the page's own small picture at the row's end.
			if scope != "" {
				if e.TypeLabel != nil && *e.TypeLabel != "" {
					item["type_label"] = *e.TypeLabel
				}
				if e.ImagePath != nil && *e.ImagePath != "" {
					item["image"] = layouts.MediaThumbURL(c.Request().Context(), *e.ImagePath, "300")
				}
			}
			// Link pickers mark a page not everyone can read, so an author
			// knows a link to it would show its name to players who can't
			// open it. Only pages this viewer can already see are listed,
			// and its page shows the same state.
			if state := baseVisibilityState(&results[i]); state != VisStateEveryone {
				item["restricted"] = state
			}
			items[i] = item
		}
		// The mention group quotes where each page holds the words. The text
		// comes from the same reader-safe column the match ran on, for the
		// role this request searched as, in one query for the whole page.
		if scope == SearchScopeMention && len(results) > 0 {
			ids := make([]string, len(results))
			for i := range results {
				ids[i] = results[i].ID
			}
			snippets := h.service.SearchSnippets(c.Request().Context(), cc.Campaign.ID, query, ids, role, userID)
			for i := range results {
				if parts := snippets[results[i].ID]; len(parts) > 0 {
					items[i]["snippet"] = parts
				}
			}
		}
		// Append cross-plugin search results from registered searchers.
		// Each searcher is gated by its addon being enabled for the campaign,
		// so disabled features don't leak results into search.
		ctx := c.Request().Context()
		// pages=1 asks for pages only (the place picker): the other searchers
		// return maps, timelines, events, sessions and modules, which are not
		// pages a listing can sit under.
		if c.QueryParam("pages") == "1" {
			return c.JSON(http.StatusOK, map[string]any{"results": items, "total": total})
		}
		// The other searchers are not paged, so they answer once, with the
		// first page; asked again on page 2 they would list the same maps and
		// events a second time. entity_total is the pages' own count, which is
		// what a pager steps through: total also holds the unpaged hits.
		entityTotal := total
		// Maps, events and the rest are found by name only, so they belong
		// to the named group, and a category or tag filter excludes them
		// (they have neither).
		onlyPages := scope == SearchScopeMention || (scope != "" && (typeID > 0 || len(opts.TagSlugs) > 0))
		if opts.Page > 1 || onlyPages {
			return c.JSON(http.StatusOK, map[string]any{"results": items, "total": total, "entity_total": entityTotal})
		}
		if h.timelineSearcher != nil && query != "" && h.isAddonEnabled(ctx, cc.Campaign.ID, "timeline") {
			if tlResults, err := h.timelineSearcher.SearchTimelines(
				ctx, cc.Campaign.ID, query, role, userID,
			); err == nil {
				items = append(items, toAnyMaps(tlResults)...)
				total += len(tlResults)
			}
		}
		if h.mapSearcher != nil && query != "" && h.isAddonEnabled(ctx, cc.Campaign.ID, "maps") {
			if mapResults, err := h.mapSearcher.SearchMaps(
				ctx, cc.Campaign.ID, query, role, userID,
			); err == nil {
				items = append(items, toAnyMaps(mapResults)...)
				total += len(mapResults)
			}
		}
		if h.calendarSearcher != nil && query != "" && h.isAddonEnabled(ctx, cc.Campaign.ID, "calendar") {
			if calResults, err := h.calendarSearcher.SearchCalendarEvents(
				ctx, cc.Campaign.ID, query, role,
			); err == nil {
				items = append(items, toAnyMaps(calResults)...)
				total += len(calResults)
			}
		}
		// Game nights are the table's own dates: a public campaign's visitors
		// can't open them, so search doesn't list them either.
		if h.sessionSearcher != nil && query != "" && h.isAddonEnabled(ctx, cc.Campaign.ID, "calendar") {
			if cc.MemberRole < campaigns.RolePlayer {
				// Not a member: no game nights.
			} else if sessResults, err := h.sessionSearcher.SearchSessions(
				ctx, cc.Campaign.ID, query,
			); err == nil {
				items = append(items, toAnyMaps(sessResults)...)
				total += len(sessResults)
			}
		}
		if h.systemSearcher != nil && query != "" {
			if modResults, err := h.systemSearcher.SearchSystemContent(
				c.Request().Context(), cc.Campaign.ID, query,
				cc.VisibilityRole() >= int(campaigns.RoleOwner), auth.GetUserID(c), cc.Campaign.Name,
			); err == nil {
				items = append(items, toAnyMaps(modResults)...)
				total += len(modResults)
			}
		}
		return c.JSON(http.StatusOK, map[string]any{"results": items, "total": total, "entity_total": entityTotal})
	}

	// Sidebar mode returns a compact list for the sidebar drill panel.
	// Hidden entities are filtered out for players but shown dimmed for owners.
	if c.QueryParam("sidebar") == "1" {
		sidebarCfg := cc.Campaign.ParseSidebarConfig()
		hiddenIDs := make(map[string]bool, len(sidebarCfg.HiddenEntityIDs))
		for _, id := range sidebarCfg.HiddenEntityIDs {
			hiddenIDs[id] = true
		}

		// Players and Scribes don't see individually hidden entities at all.
		if role < int(campaigns.RoleOwner) && len(hiddenIDs) > 0 {
			filtered := results[:0]
			for _, e := range results {
				if !hiddenIDs[e.ID] {
					filtered = append(filtered, e)
				}
			}
			results = filtered
			total = len(results)
		}

		// Fetch sidebar folder nodes for this category.
		var nodes []SidebarNode
		if h.sidebarNodeRepo != nil && typeID > 0 && h.seesCategory(c.Request().Context(), cc, typeID) == nil {
			nodes, _ = h.sidebarNodeRepo.ListByType(c.Request().Context(), cc.Campaign.ID, typeID)
		}

		// Pass the drilled category's typeID so the tree advertises it as
		// data-entity-type-id. A new empty folder (sidebar_nodes row) is then
		// scoped to this category and reloads via ListByType(typeID) above,
		// instead of being scoped to a rolled-up sub-type row and vanishing.
		// Extra listings sit under their parent's row; a search shows pages
		// once, so they are left out of a filtered list.
		if strings.TrimSpace(query) == "" {
			parentIDs := make([]string, len(results))
			for i := range results {
				parentIDs[i] = results[i].ID
			}
			if links := h.loadTreePlaces(c.Request().Context(), cc, parentIDs, role, userID, hiddenIDs); len(links) > 0 {
				c.SetRequest(c.Request().WithContext(withTreePlaces(c.Request().Context(), links)))
			}
		}
		// A failed read leaves every list A to Z, which still shows every page.
		var orders map[string]string
		if h.folders != nil {
			orders, _ = h.folders.ChildOrders(c.Request().Context(), cc.Campaign.ID)
			// Pins only arrange the list, so a failed read leaves none.
			if pins, err := h.folders.SidebarPins(c.Request().Context(), cc.Campaign.ID); err == nil && len(pins) > 0 {
				c.SetRequest(c.Request().WithContext(withSidebarPins(c.Request().Context(), servedPinRanks(pins, results))))
			}
		}
		return middleware.Render(c, http.StatusOK, SidebarEntityList(results, nodes, total, typeID, cc, hiddenIDs, orders))
	}

	return middleware.Render(c, http.StatusOK, SearchResultsFragment(results, total, cc))
}

// --- Reorder API (sidebar tree drag-and-drop) ---

// seesCategory answers NotFound for a category this viewer may not see, or
// one that can't be read, so its folders' names stay as hidden as it is.
func (h *Handler) seesCategory(ctx context.Context, cc *campaigns.CampaignContext, typeID int) error {
	et, err := h.service.GetEntityTypeByID(ctx, typeID)
	if err != nil || et == nil || et.CampaignID != cc.Campaign.ID || !ViewerSeesType(et, cc.VisibilityRole()) {
		return apperror.NewNotFound("category not found")
	}
	return nil
}

// folderForWriter loads a folder this member may rename or move: one of this
// campaign's, in a category they can see.
func (h *Handler) folderForWriter(ctx context.Context, cc *campaigns.CampaignContext, nodeID string) (*SidebarNode, error) {
	if h.sidebarNodeRepo == nil {
		return nil, apperror.NewNotFound("sidebar node not found")
	}
	node, err := h.sidebarNodeRepo.FindByID(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	if node.CampaignID != cc.Campaign.ID || h.seesCategory(ctx, cc, node.EntityTypeID) != nil {
		return nil, apperror.NewNotFound("sidebar node not found")
	}
	return node, nil
}

// folderInCampaign refuses a sidebar folder from another campaign. The page
// or folder being moved is scoped to the campaign by its write, but the
// folder it moves into is the caller's id and must be checked too.
func (h *Handler) folderInCampaign(ctx context.Context, campaignID string, nodeID *string) error {
	if nodeID == nil || *nodeID == "" {
		return nil
	}
	if h.sidebarNodeRepo == nil {
		return apperror.NewNotFound("sidebar node not found")
	}
	node, err := h.sidebarNodeRepo.FindByID(ctx, *nodeID)
	if err != nil {
		return err
	}
	if node.CampaignID != campaignID {
		return apperror.NewNotFound("sidebar node not found")
	}
	return nil
}

// ReorderAPI updates an entity's parent and sort order for sidebar tree reordering.
// PUT /campaigns/:id/entities/:eid/reorder
func (h *Handler) ReorderAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewForbidden("no campaign context")
	}
	entityID := c.Param("eid")

	var input struct {
		ParentID     *string `json:"parent_id"`
		ParentNodeID *string `json:"parent_node_id"`
		SortOrder    *int    `json:"sort_order"`
	}
	if err := c.Bind(&input); err != nil {
		return apperror.NewValidation("invalid request body")
	}

	sortOrder := 0
	if input.SortOrder != nil {
		sortOrder = *input.SortOrder
	}
	if err := h.folderInCampaign(c.Request().Context(), cc.Campaign.ID, input.ParentNodeID); err != nil {
		return err
	}

	if err := h.parentInView(c, cc, input.ParentID); err != nil {
		return err
	}
	if err := h.service.ReorderEntity(c.Request().Context(), cc.Campaign.ID, entityID, input.ParentID, input.ParentNodeID, sortOrder); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// --- Quick Create API (JSON endpoint for shop widget) ---

// QuickCreateAPI creates a new entity from a JSON request and returns its data.
// POST /campaigns/:id/entities/quick-create
// Used by the shop inventory widget to create items inline.
func (h *Handler) QuickCreateAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	var req struct {
		Name         string `json:"name"`
		EntityTypeID int    `json:"entity_type_id"`
		// IsPrivate is three-state: ABSENT lets the campaign's
		// DefaultVisibility decide, an explicit value overrides it. The
		// shop widget omits the key entirely, which is exactly why it has
		// to stay distinguishable from an explicit false — bound as a
		// plain bool it decoded to "public", so every item created in a
		// DM-only campaign was visible to the whole table on arrival.
		IsPrivate patch.Field[bool] `json:"is_private"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if err := apperror.ValidateRequired("name", req.Name); err != nil {
		return err
	}
	if err := apperror.ValidateStringLength("name", req.Name, apperror.MaxNameLength); err != nil {
		return err
	}

	// If no entity type specified, use the first available type.
	if req.EntityTypeID == 0 {
		types, err := h.service.GetEntityTypes(c.Request().Context(), cc.Campaign.ID)
		if err != nil || len(types) == 0 {
			return apperror.NewBadRequest("no entity types available")
		}
		req.EntityTypeID = types[0].ID
	}

	if err := h.requireCreatableType(c, cc, req.EntityTypeID); err != nil {
		return err
	}

	userID := auth.GetUserID(c)
	input := CreateEntityInput{
		Name:         req.Name,
		EntityTypeID: req.EntityTypeID,
		IsPrivate:    cc.NewPagePrivacy(req.IsPrivate),
		// An omitted is_private (the shop widget) lets the category decide.
		PrivacyChosen: req.IsPrivate.Present() && !req.IsPrivate.IsNull() || !cc.CanAuthorDmOnly(),
	}

	entity, err := h.service.Create(c.Request().Context(), cc.Campaign.ID, userID, input)
	if err != nil {
		return err
	}

	h.logAudit(c, cc.Campaign.ID, audit.ActionEntityCreated, entity.ID, entity.Name)

	return c.JSON(http.StatusCreated, map[string]string{
		"id":         entity.ID,
		"name":       entity.Name,
		"type_name":  entity.TypeName,
		"type_icon":  entity.TypeIcon,
		"type_color": entity.TypeColor,
	})
}

// --- Bulk Operations API ---

// BulkMoveAPI reparents multiple entities under a target parent (entity or folder node).
// POST /campaigns/:id/entities/bulk-move
func (h *Handler) BulkMoveAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	var req struct {
		EntityIDs    []string `json:"entity_ids"`
		ParentID     *string  `json:"parent_id"`
		ParentNodeID *string  `json:"parent_node_id"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if len(req.EntityIDs) == 0 {
		return apperror.NewBadRequest("no entities selected")
	}

	if len(req.EntityIDs) > 200 {
		return apperror.NewBadRequest("maximum 200 entities per request")
	}

	ctx := c.Request().Context()
	if err := h.folderInCampaign(ctx, cc.Campaign.ID, req.ParentNodeID); err != nil {
		return err
	}
	if err := h.parentInView(c, cc, req.ParentID); err != nil {
		return err
	}
	req.EntityIDs = h.editablePageIDs(c, cc, req.EntityIDs)
	// Where each moved page was, so the list's Undo can put it back. Each
	// page goes to the end of its new list, in the order it was picked.
	previous := make(map[string]bulkMovePlace, len(req.EntityIDs))
	moved := 0
	for _, eid := range req.EntityIDs {
		e, err := h.service.GetByID(ctx, eid)
		if err != nil || e.CampaignID != cc.Campaign.ID {
			continue
		}
		if err := h.service.ReorderEntity(ctx, cc.Campaign.ID, eid, req.ParentID, req.ParentNodeID, math.MaxInt32); err != nil {
			slog.Warn("bulk move: entity failed",
				slog.String("entity_id", eid),
				slog.Any("error", err),
			)
			continue
		}
		previous[eid] = bulkMovePlace{ParentID: e.ParentID, ParentNodeID: e.ParentNodeID}
		moved++
	}

	return c.JSON(http.StatusOK, map[string]any{
		"status":   "ok",
		"moved":    moved,
		"previous": previous,
	})
}

// bulkMovePlace is where a page sat before a bulk move: under a page, under
// a sidebar folder, or (both nil) at the top of its category.
type bulkMovePlace struct {
	ParentID     *string `json:"parentId"`
	ParentNodeID *string `json:"parentNodeId"`
}

// BulkChangeTypeAPI changes the entity type for multiple entities.
// POST /campaigns/:id/entities/bulk-type
func (h *Handler) BulkChangeTypeAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	var req struct {
		EntityIDs    []string `json:"entity_ids"`
		EntityTypeID int      `json:"entity_type_id"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if len(req.EntityIDs) == 0 {
		return apperror.NewBadRequest("no entities selected")
	}
	if len(req.EntityIDs) > 200 {
		return apperror.NewBadRequest("maximum 200 entities per request")
	}

	// A Scribe changes only pages they can edit, and cannot move pages into
	// the DM-only category, where they would no longer see them.
	if !cc.CanAuthorDmOnly() {
		target, err := h.service.GetEntityTypeByID(c.Request().Context(), req.EntityTypeID)
		if err == nil && target.DMOnly() {
			return apperror.NewForbidden("only the owner or a Co-DM can move pages into this category")
		}
		req.EntityIDs = h.keepHiddenOnMove(c, h.editablePageIDs(c, cc, req.EntityIDs), target)
	}
	// What each page was before, so the list's Undo can put it back.
	previous := make(map[string]int, len(req.EntityIDs))
	for _, eid := range req.EntityIDs {
		if e, err := h.service.GetByID(c.Request().Context(), eid); err == nil && e.CampaignID == cc.Campaign.ID && e.EntityTypeID != req.EntityTypeID {
			previous[eid] = e.EntityTypeID
		}
	}
	updated, err := h.service.BulkUpdateType(c.Request().Context(), cc.Campaign.ID, req.EntityIDs, req.EntityTypeID)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]any{"status": "ok", "updated": updated, "previous": previous})
}

// BulkTagsAPI assigns, removes, or sets tags on multiple entities.
// POST /campaigns/:id/entities/bulk-tags
func (h *Handler) BulkTagsAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	var req struct {
		EntityIDs []string `json:"entity_ids"`
		TagIDs    []int    `json:"tag_ids"`
		Action    string   `json:"action"` // "add", "remove", "set"
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if len(req.EntityIDs) == 0 {
		return apperror.NewBadRequest("no entities selected")
	}
	if len(req.EntityIDs) > 200 {
		return apperror.NewBadRequest("maximum 200 entities per request")
	}
	if req.Action != "add" && req.Action != "remove" && req.Action != "set" {
		return apperror.NewBadRequest("action must be add, remove, or set")
	}

	if h.tagFetcher == nil {
		return apperror.NewInternal(nil)
	}

	ctx := c.Request().Context()
	processed := 0
	// For "add", the tags each page newly gained, so Undo removes only those.
	added := map[string][]int{}
	role, userID := int(cc.VisibilityRole()), auth.GetUserID(c)
	// A caller who cannot see dm_only tags must not read, add or clear them.
	seeDmOnly := cc.MemberRole >= campaigns.RoleOwner || cc.IsSiteAdmin || cc.IsDmGranted
	for _, eid := range req.EntityIDs {
		// Ids come from the body, so each must be a page in this campaign
		// the caller can see; any other is skipped, as in BulkUpdateType.
		entity, err := h.service.GetByID(ctx, eid)
		if err != nil || entity.CampaignID != cc.Campaign.ID {
			continue
		}
		if access, err := h.service.CheckEntityAccess(ctx, eid, role, userID); err != nil || !access.CanEdit {
			continue
		}
		switch req.Action {
		case "add":
			existing, _ := h.tagFetcher.GetEntityTags(ctx, eid, seeDmOnly)
			existingIDs := make([]int, len(existing))
			for i, t := range existing {
				existingIDs[i] = t.ID
			}
			merged := mergeIntSets(existingIDs, req.TagIDs)
			if err := h.tagFetcher.SetEntityTags(ctx, eid, cc.Campaign.ID, merged, seeDmOnly); err == nil {
				processed++
				if gained := subtractIntSet(merged, existingIDs); len(gained) > 0 {
					added[eid] = gained
				}
			}
		case "remove":
			existing, _ := h.tagFetcher.GetEntityTags(ctx, eid, seeDmOnly)
			removeSet := make(map[int]bool)
			for _, id := range req.TagIDs {
				removeSet[id] = true
			}
			var remaining []int
			for _, t := range existing {
				if !removeSet[t.ID] {
					remaining = append(remaining, t.ID)
				}
			}
			if err := h.tagFetcher.SetEntityTags(ctx, eid, cc.Campaign.ID, remaining, seeDmOnly); err == nil {
				processed++
			}
		case "set":
			if err := h.tagFetcher.SetEntityTags(ctx, eid, cc.Campaign.ID, req.TagIDs, seeDmOnly); err == nil {
				processed++
			}
		}
	}

	return c.JSON(http.StatusOK, map[string]any{"status": "ok", "processed": processed, "added": added})
}

// BulkVisibilityAPI toggles privacy for multiple entities.
// POST /campaigns/:id/entities/bulk-visibility
func (h *Handler) BulkVisibilityAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	var req struct {
		EntityIDs []string `json:"entity_ids"`
		Private   bool     `json:"private"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if len(req.EntityIDs) == 0 {
		return apperror.NewBadRequest("no entities selected")
	}
	// Hiding and showing pages is the owner's and Co-DMs'; a Scribe sees what
	// players see.
	if !cc.CanAuthorDmOnly() {
		return apperror.NewForbidden("only the owner or a Co-DM can hide or show pages")
	}

	ctx := c.Request().Context()
	toggled := 0
	// The pages that changed, so Undo flips back only those.
	toggledIDs := []string{}
	for _, eid := range req.EntityIDs {
		entity, err := h.service.GetByID(ctx, eid)
		if err != nil || entity.CampaignID != cc.Campaign.ID {
			continue
		}
		if entity.HiddenFromPlayers() != req.Private {
			if err := h.service.SetPrivateInCampaign(ctx, eid, cc.Campaign.ID, req.Private); err == nil {
				toggled++
				toggledIDs = append(toggledIDs, eid)
			}
		}
	}

	return c.JSON(http.StatusOK, map[string]any{"status": "ok", "toggled": toggled, "toggledIds": toggledIDs})
}

// BulkDeleteAPI deletes multiple entities. Owner only.
// POST /campaigns/:id/entities/bulk-delete
func (h *Handler) BulkDeleteAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	var req struct {
		EntityIDs []string `json:"entity_ids"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if len(req.EntityIDs) == 0 {
		return apperror.NewBadRequest("no entities selected")
	}
	if len(req.EntityIDs) > 100 {
		return apperror.NewBadRequest("maximum 100 entities per delete request")
	}

	ctx := c.Request().Context()
	deleted := 0
	// The pages moved to the Trash, so Undo restores exactly those.
	deletedIDs := []string{}
	for _, eid := range req.EntityIDs {
		entity, err := h.service.GetByID(ctx, eid)
		if err != nil || entity.CampaignID != cc.Campaign.ID {
			continue
		}
		if err := h.service.Delete(ctx, eid); err == nil {
			deleted++
			deletedIDs = append(deletedIDs, eid)
		}
	}

	return c.JSON(http.StatusOK, map[string]any{"status": "ok", "deleted": deleted, "deletedIds": deletedIDs})
}

// subtractIntSet returns the values of a that are not in b.
func subtractIntSet(a, b []int) []int {
	inB := make(map[int]bool, len(b))
	for _, v := range b {
		inB[v] = true
	}
	var out []int
	for _, v := range a {
		if !inB[v] {
			out = append(out, v)
		}
	}
	return out
}

// mergeIntSets merges two int slices, deduplicating.
func mergeIntSets(a, b []int) []int {
	seen := make(map[int]bool, len(a)+len(b))
	for _, v := range a {
		seen[v] = true
	}
	for _, v := range b {
		seen[v] = true
	}
	result := make([]int, 0, len(seen))
	for v := range seen {
		result = append(result, v)
	}
	return result
}

// --- Favorites API ---

// ToggleFavoriteAPI adds or removes an entity from the user's favorites.
// POST /campaigns/:id/entities/:eid/favorite
func (h *Handler) ToggleFavoriteAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")
	userID := auth.GetUserID(c)

	// A bookmark echoes the page's name back in the favorites list, so only a
	// page the viewer can open may be bookmarked (a DM-only category's pages
	// never are for a player).
	viewable, err := h.service.FilterViewableEntityIDs(c.Request().Context(), cc.Campaign.ID, []string{entityID}, int(cc.VisibilityRole()), userID)
	if err != nil {
		return err
	}
	if !viewable[entityID] {
		return apperror.NewNotFound("entity not found")
	}

	favorited, err := h.favoriteRepo.Toggle(c.Request().Context(), userID, entityID, cc.Campaign.ID)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("toggling favorite: %w", err))
	}

	return c.JSON(http.StatusOK, map[string]bool{"favorited": favorited})
}

// ListFavoritesAPI returns the user's favorites for a campaign as JSON.
// GET /campaigns/:id/favorites
func (h *Handler) ListFavoritesAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	userID := auth.GetUserID(c)
	items, err := h.favoriteRepo.List(c.Request().Context(), userID, cc.Campaign.ID)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("listing favorites: %w", err))
	}
	if items == nil {
		items = []FavoriteItem{}
	}

	// A page may have become hidden since it was bookmarked.
	if cc.VisibilityRole() < permissions.RoleOwner && len(items) > 0 {
		ids := make([]string, len(items))
		for i := range items {
			ids[i] = items[i].EntityID
		}
		viewable, verr := h.service.FilterViewableEntityIDs(c.Request().Context(), cc.Campaign.ID, ids, int(cc.VisibilityRole()), userID)
		if verr != nil {
			return verr
		}
		kept := items[:0]
		for _, it := range items {
			if viewable[it.EntityID] {
				kept = append(kept, it)
			}
		}
		items = kept
	}

	return c.JSON(http.StatusOK, items)
}

// FavoriteIDsAPI returns a set of entity IDs favorited by the user.
// Used by the sidebar to mark starred entities.
// GET /campaigns/:id/favorite-ids
func (h *Handler) FavoriteIDsAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	userID := auth.GetUserID(c)
	ids, err := h.favoriteRepo.ListIDs(c.Request().Context(), userID, cc.Campaign.ID)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("listing favorite IDs: %w", err))
	}

	// Convert to array for JSON, leaving out pages hidden from this viewer.
	var viewable map[string]bool
	if cc.VisibilityRole() < permissions.RoleOwner && len(ids) > 0 {
		all := make([]string, 0, len(ids))
		for id := range ids {
			all = append(all, id)
		}
		viewable, err = h.service.FilterViewableEntityIDs(c.Request().Context(), cc.Campaign.ID, all, int(cc.VisibilityRole()), userID)
		if err != nil {
			return err
		}
	}
	result := make([]string, 0, len(ids))
	for id := range ids {
		if viewable != nil && !viewable[id] {
			continue
		}
		result = append(result, id)
	}

	return c.JSON(http.StatusOK, result)
}

// --- Saved Filter Presets API ---

// ListSavedFiltersAPI returns the user's saved tag filter presets.
// GET /campaigns/:id/saved-filters
func (h *Handler) ListSavedFiltersAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	userID := auth.GetUserID(c)
	filters, err := h.savedFilterRepo.List(c.Request().Context(), userID, cc.Campaign.ID)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("listing saved filters: %w", err))
	}
	if filters == nil {
		filters = []SavedFilter{}
	}
	return c.JSON(http.StatusOK, filters)
}

// CreateSavedFilterAPI creates a new saved tag filter preset.
// POST /campaigns/:id/saved-filters
func (h *Handler) CreateSavedFilterAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	var req struct {
		Name         string   `json:"name"`
		TagSlugs     []string `json:"tag_slugs"`
		EntityTypeID *int     `json:"entity_type_id"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if err := apperror.ValidateRequired("name", req.Name); err != nil {
		return err
	}
	if len(req.TagSlugs) == 0 {
		return apperror.NewBadRequest("at least one tag is required")
	}

	userID := auth.GetUserID(c)
	filter := &SavedFilter{
		ID:           generateFilterID(),
		UserID:       userID,
		CampaignID:   cc.Campaign.ID,
		EntityTypeID: req.EntityTypeID,
		Name:         strings.TrimSpace(req.Name),
		TagSlugs:     req.TagSlugs,
		CreatedAt:    time.Now().UTC(),
	}

	if err := h.savedFilterRepo.Create(c.Request().Context(), filter); err != nil {
		return apperror.NewInternal(fmt.Errorf("creating saved filter: %w", err))
	}

	return c.JSON(http.StatusCreated, filter)
}

// DeleteSavedFilterAPI deletes a saved filter preset.
// DELETE /campaigns/:id/saved-filters/:fid
func (h *Handler) DeleteSavedFilterAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	userID := auth.GetUserID(c)
	filterID := c.Param("fid")

	if err := h.savedFilterRepo.Delete(c.Request().Context(), filterID, userID); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// --- Sidebar Node API (pure folders) ---

// CreateSidebarNodeAPI creates a new sidebar folder node.
// POST /campaigns/:id/sidebar-nodes
func (h *Handler) CreateSidebarNodeAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	var req struct {
		Name         string `json:"name"`
		EntityTypeID int    `json:"entity_type_id"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}

	if err := h.seesCategory(c.Request().Context(), cc, req.EntityTypeID); err != nil {
		return err
	}
	node, err := h.folders.CreateFolder(c.Request().Context(), cc.Campaign.ID, CreateSidebarNodeInput{
		Name: req.Name, EntityTypeID: req.EntityTypeID,
	})
	if err != nil {
		return err
	}

	return c.JSON(http.StatusCreated, map[string]string{
		"id":   node.ID,
		"name": node.Name,
	})
}

// DeleteSidebarNodeAPI deletes a sidebar folder node. Sub-folders move up
// to its parent and its pages return to the top level of the category.
// DELETE /campaigns/:id/sidebar-nodes/:nid
func (h *Handler) DeleteSidebarNodeAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	if err := h.folders.DeleteFolder(c.Request().Context(), cc.Campaign.ID, c.Param("nid")); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// RenameSidebarNodeAPI renames a sidebar folder node.
// PUT /campaigns/:id/sidebar-nodes/:nid
func (h *Handler) RenameSidebarNodeAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	var req struct {
		Name string `json:"name"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if _, err := h.folderForWriter(c.Request().Context(), cc, c.Param("nid")); err != nil {
		return err
	}
	if err := h.folders.RenameFolder(c.Request().Context(), cc.Campaign.ID, c.Param("nid"), req.Name); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// ReorderSidebarNodeAPI updates a sidebar node's parent and sort order.
// PUT /campaigns/:id/sidebar-nodes/:nid/reorder
func (h *Handler) ReorderSidebarNodeAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	nodeID := c.Param("nid")
	node, err := h.folderForWriter(c.Request().Context(), cc, nodeID)
	if err != nil {
		return err
	}

	var req struct {
		ParentID  *string `json:"parent_id"`
		SortOrder *int    `json:"sort_order"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	// An empty parent is the top level, stored as NULL like every other
	// top-level folder.
	if req.ParentID != nil && *req.ParentID == "" {
		req.ParentID = nil
	}
	// The folder service refuses a parent in another category and a move
	// into the folder's own sub-tree, either of which hides folders from the
	// sidebar. Two open tabs can each send a move the other's tree allowed.
	if h.folders != nil {
		if err := h.folders.MoveFolder(c.Request().Context(), cc.Campaign.ID, nodeID, req.ParentID); err != nil {
			return err
		}
	} else {
		if err := h.folderInCampaign(c.Request().Context(), cc.Campaign.ID, req.ParentID); err != nil {
			return err
		}
		if err := h.sidebarNodeRepo.UpdateParent(c.Request().Context(), nodeID, cc.Campaign.ID, req.ParentID); err != nil {
			return apperror.NewInternal(fmt.Errorf("updating node parent: %w", err))
		}
	}

	// Dense re-sequence the moved node's new sibling set (same campaign, entity
	// type, and parent). req.SortOrder is a desired 0-based index among the final
	// siblings — NOT a raw sort_order value — so renumbering the set 0..N-1 makes
	// orders dense and unique, closing the (sort_order, name) silent-revert
	// tiebreak the old raw single-row write left open for folder nodes (the same
	// bug #477 fixed for entity rows). ListByType returns nodes ordered by
	// (sort_order, name) and, because UpdateParent ran just above, already
	// includes the moved node in its new sibling set.
	if req.SortOrder != nil {
		siblings, err := h.sidebarNodeRepo.ListByType(c.Request().Context(), cc.Campaign.ID, node.EntityTypeID)
		if err != nil {
			return apperror.NewInternal(fmt.Errorf("loading sibling nodes for reorder: %w", err))
		}
		siblingIDs := make([]string, 0, len(siblings))
		for _, n := range siblings {
			if sameParent(n.ParentID, req.ParentID) {
				siblingIDs = append(siblingIDs, n.ID)
			}
		}
		ordered := reindexForReorder(siblingIDs, nodeID, *req.SortOrder)
		if err := h.sidebarNodeRepo.ResequenceNodes(c.Request().Context(), cc.Campaign.ID, ordered); err != nil {
			return apperror.NewInternal(fmt.Errorf("re-sequencing sibling nodes: %w", err))
		}
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// ReorderEntityTypeAPI re-sequences a sub-category type among its parent's
// children, making sub-category order editable (persisted, survives reload) —
// the order shown in the parent's +New variant picker and aggregated listing.
// PUT /campaigns/:id/entity-types/:etid/reorder
// Body: {"sort_order": <desired 0-based index among the parent's children>}.
func (h *Handler) ReorderEntityTypeAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	typeID, err := strconv.Atoi(c.Param("etid"))
	if err != nil {
		return apperror.NewBadRequest("invalid entity type id")
	}

	var req struct {
		SortOrder int `json:"sort_order"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}

	if err := h.service.ReorderEntityType(c.Request().Context(), cc.Campaign.ID, typeID, req.SortOrder); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// EntityTypesAPI returns entity types as JSON for widget dropdowns.
// GET /campaigns/:id/entities/types
func (h *Handler) EntityTypesAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	types, err := h.service.GetEntityTypes(c.Request().Context(), cc.Campaign.ID)
	if err != nil {
		return err
	}
	types = TypesForViewer(types, cc.VisibilityRole())

	items := make([]map[string]any, len(types))
	for i, t := range types {
		items[i] = map[string]any{
			"id":          t.ID,
			"name":        t.Name,
			"name_plural": t.NamePlural,
			"slug":        t.Slug,
			"icon":        t.Icon,
			"color":       t.Color,
			"sort_order":  t.SortOrder,
			"enabled":     t.Enabled,
		}
	}
	return c.JSON(http.StatusOK, items)
}

// --- Entry API (JSON endpoints for editor widget) ---

// GetEntry returns the entity's entry content as JSON.
// GET /campaigns/:id/entities/:eid/entry
func (h *Handler) GetEntry(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")
	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return err
	}

	// IDOR protection.
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}

	// Visibility gate: canonical CheckEntityAccess honors custom (grant-based)
	// visibility, not just legacy is_private — matches Show.
	userID := auth.GetUserID(c)
	// Use VisibilityRole(), not raw MemberRole: it promotes a DM-granted
	// member to Owner for visibility purposes so a Co-DM can open a dm_only
	// entity (ADR-057 slice 1). Read (CanView) gate only.
	access, err := h.service.CheckEntityAccess(c.Request().Context(), entity.ID, int(cc.VisibilityRole()), userID)
	if err != nil || !access.CanView {
		return apperror.NewNotFound("entity not found")
	}

	return c.JSON(http.StatusOK, h.entryPayload(c, cc, entity))
}

// entryPayload is what the editor widget loads: the text as the viewer may
// read it, and what its save is checked against. The entry endpoint and the
// page itself (first_paint.go) both send it, so the two never differ.
func (h *Handler) entryPayload(c *echo.Context, cc *campaigns.CampaignContext, entity *Entity) map[string]any {
	// Strip inline secrets for everyone but the owner and Co-DMs, so players
	// and Scribes never receive GM-only text. The owner and Co-DMs see
	// secrets with a visual indicator.
	entry, entryHTML, hidden := h.servedText(c, cc, entity.Entry, entity.EntryHTML)

	response := map[string]any{
		"entry":      entry,
		"entry_html": entryHTML,
	}
	// rev is what the editor saves against, so a save on top of someone
	// else's newer text is caught. Only editors save. locked tells an editor
	// served the player copy that the text is not theirs to change.
	if cc.MemberRole >= campaigns.RoleScribe {
		if rev, err := h.service.EntryRev(c.Request().Context(), entity.ID); err == nil {
			response["rev"] = rev
		}
		if hidden {
			response["locked"] = true
		}
	}
	return response
}

// UpdateEntryAPI saves the entity's entry content from the editor widget.
// PUT /campaigns/:id/entities/:eid/entry
func (h *Handler) UpdateEntryAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")

	// IDOR protection.
	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}
	userID := auth.GetUserID(c)
	if err := authorizeOwnPageWrite(cc.MemberRole, entity, userID, cc.Campaign.ID); err != nil {
		return err
	}
	owner := IsClaimedOwnerPlayer(cc.MemberRole, entity, userID)
	// A clash answer carries the stored text, so the caller must be allowed
	// to see and edit this page, as on the page itself.
	access, err := h.service.CheckEntityAccess(c.Request().Context(), entity.ID, int(cc.VisibilityRole()), userID)
	if err != nil || !access.CanView {
		return apperror.NewNotFound("entity not found")
	}
	if !access.CanEdit && !owner {
		return apperror.NewForbidden("you can't edit this page")
	}
	if h.textLocked(c, cc, entity.Entry, entity.EntryHTML) {
		return apperror.NewForbidden(entryLockedMessage)
	}

	var body struct {
		Entry     string `json:"entry"`
		EntryHTML string `json:"entry_html"`
		// BaseRev is the text revision the editor loaded; absent from older
		// clients, which then save as before (last save wins).
		BaseRev *int `json:"base_rev"`
	}
	if err := json.NewDecoder(c.Request().Body).Decode(&body); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}
	if owner {
		if body.Entry, body.EntryHTML, err = ownerEntryWrite(entity, body.Entry, body.EntryHTML); err != nil {
			return err
		}
	}

	rev, conflict, err := h.service.SaveEntry(c.Request().Context(), entityID, body.Entry, body.EntryHTML, body.BaseRev)
	if err != nil {
		return err
	}
	if conflict != nil {
		// The newer text goes back to this writer, so it is served like a read.
		theirs, theirsHTML, _ := h.servedText(c, cc, conflict.Entry, conflict.EntryHTML)
		return c.JSON(http.StatusConflict, map[string]any{
			"error":      "edit_conflict",
			"rev":        conflict.Rev,
			"entry":      theirs,
			"entry_html": theirsHTML,
			"by_name":    conflict.ByName,
			"at":         conflict.At,
		})
	}

	h.logAudit(c, cc.Campaign.ID, audit.ActionEntityUpdated, entityID, entity.Name)

	return c.JSON(http.StatusOK, map[string]any{"status": "ok", "rev": rev})
}

// --- Player Notes API ---

// GetPlayerNotes returns the entity's player-facing notes as JSON.
// GET /campaigns/:id/entities/:eid/player-notes
func (h *Handler) GetPlayerNotes(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")
	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}

	// Visibility gate: canonical CheckEntityAccess honors custom (grant-based)
	// visibility, not just legacy is_private — matches GetEntry/GetFieldsAPI so a
	// player excluded from this entity can't read its player_notes (SEC-IDOR-5).
	userID := auth.GetUserID(c)
	// Use VisibilityRole(), not raw MemberRole: it promotes a DM-granted
	// member to Owner for visibility purposes so a Co-DM can open a dm_only
	// entity (ADR-057 slice 1). Read (CanView) gate only.
	access, err := h.service.CheckEntityAccess(c.Request().Context(), entity.ID, int(cc.VisibilityRole()), userID)
	if err != nil || !access.CanView {
		return apperror.NewNotFound("entity not found")
	}

	// Player notes are meant for players, but the API accepts any editor
	// content, so they are served the same way as the entry.
	notes, notesHTML, hidden := h.servedText(c, cc, entity.PlayerNotes, entity.PlayerNotesHTML)

	resp := map[string]any{
		"player_notes":      notes,
		"player_notes_html": notesHTML,
	}
	if cc.MemberRole >= campaigns.RoleScribe && hidden {
		resp["locked"] = true
	}
	return c.JSON(http.StatusOK, resp)
}

// UpdatePlayerNotesAPI updates only the entity's player-facing notes.
// PUT /campaigns/:id/entities/:eid/player-notes
func (h *Handler) UpdatePlayerNotesAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")
	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}
	if h.textLocked(c, cc, entity.PlayerNotes, entity.PlayerNotesHTML) {
		return apperror.NewForbidden(entryLockedMessage)
	}

	var body struct {
		PlayerNotes     string `json:"player_notes"`
		PlayerNotesHTML string `json:"player_notes_html"`
	}
	if err := json.NewDecoder(c.Request().Body).Decode(&body); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}

	if err := h.service.UpdatePlayerNotes(c.Request().Context(), entityID, body.PlayerNotes, body.PlayerNotesHTML); err != nil {
		return err
	}

	h.logAudit(c, cc.Campaign.ID, audit.ActionEntityUpdated, entityID, entity.Name)

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// --- Fields API ---

// GetFieldsAPI returns the entity's custom field values and type definitions.
// GET /campaigns/:id/entities/:eid/fields
func (h *Handler) GetFieldsAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")
	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}
	// Visibility gate: canonical CheckEntityAccess honors custom (grant-based)
	// visibility, not just legacy is_private — matches Show.
	userID := auth.GetUserID(c)
	// Use VisibilityRole(), not raw MemberRole: it promotes a DM-granted
	// member to Owner for visibility purposes so a Co-DM can open a dm_only
	// entity (ADR-057 slice 1). Read (CanView) gate only.
	access, err := h.service.CheckEntityAccess(c.Request().Context(), entity.ID, int(cc.VisibilityRole()), userID)
	if err != nil || !access.CanView {
		return apperror.NewNotFound("entity not found")
	}

	response, err := h.fieldsPayload(c, cc, entity, userID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response)
}

// fieldsPayload is what the attributes widget loads: the field definitions and
// the values the viewer may see. The fields endpoint and the page itself
// (first_paint.go) both send it, so the two never differ. The caller has
// already checked the viewer may see the entity.
func (h *Handler) fieldsPayload(c *echo.Context, cc *campaigns.CampaignContext, entity *Entity, userID string) (map[string]any, error) {
	// Look up the entity type to get field definitions.
	et, err := h.service.GetEntityTypeByID(c.Request().Context(), entity.EntityTypeID)
	if err != nil {
		return nil, err
	}

	// Merge type-level fields with per-entity overrides for effective field list.
	effectiveFields := MergeFields(et.Fields, entity.FieldOverrides)

	// Default to empty overrides so the frontend always gets a valid object.
	overrides := entity.FieldOverrides
	if overrides == nil {
		overrides = &FieldOverrides{}
	}

	// Strip GM-only and owner-only field VALUES for viewers who can't see
	// them. The field DEFINITIONS stay so the attributes widget can render
	// its schema (and hide the box); only the restricted values are
	// withheld. Gate on RestrictionDefs, not effectiveFields, so a
	// per-entity "hidden" override can't leave a restricted value
	// un-stripped and a field added to this page is gated too. The owner, Co-DMs and
	// Foundry Bearer callers keep full data — same bar as inline secrets;
	// an owner-only value is also kept for the entity's own claimed owner.
	canSeeGM := cc.CanAuthorDmOnly()
	isOwner := entity.IsOwnedBy(userID)
	visible := FilterRestrictedFields(entity.FieldsData, RestrictionDefs(et.Fields, entity.FieldOverrides), canSeeGM, isOwner)
	response := map[string]any{
		"fields":          effectiveFields,
		"fields_data":     visible,
		"field_overrides": overrides,
		"type_fields":     et.Fields,
		// sees_gm tells the widget whether gm_only values were sent to this
		// viewer, so a Scribe's form leaves out a control whose value they
		// are never given and whose write the server would drop.
		"sees_gm": canSeeGM,
		"shown": h.shownFields(c.Request().Context(), cc.Campaign.ID, entity, effectiveFields, visible,
			restrictedKeys(canSeeGM, isOwner, et.Fields, effectiveFields), int(cc.VisibilityRole()), userID, canSeeGM),
	}
	// The token's own picture goes out as a link the Hero stage can load to
	// reframe it; only when the viewer was sent the key at all.
	if src, ok := visible[TokenSourceFieldKey].(string); ok && src != "" {
		response["token_source_url"] = layouts.MediaURL(c.Request().Context(), src)
	}
	// The Hero stage reopens a look on its own pictures.
	if looks := ReadTokenLooks(visible); len(looks) > 0 {
		urls := map[string]string{}
		for _, l := range looks {
			for _, id := range []string{l.TokenImage, l.Source} {
				if id != "" {
					urls[id] = layouts.MediaURL(c.Request().Context(), id)
				}
			}
		}
		response["token_look_urls"] = urls
	}
	if look, ok := h.tokenLook(c.Request().Context(), entity, visible); ok {
		response["token_look"] = map[string]any{"state": look.State, "name": look.Name, "url": layouts.MediaURL(c.Request().Context(), look.TokenImage)}
	}
	if cal := h.dateFieldCalendar(c.Request().Context(), cc.Campaign.ID, effectiveFields); cal != nil {
		response["dateBook"] = cal
	}
	if book := h.climateBook(c.Request().Context(), cc.Campaign.ID, entity, effectiveFields, int(cc.VisibilityRole()), userID); book != nil {
		response["climateBook"] = book
	}
	if k, _ := terrainKey(effectiveFields); k != "" {
		response["terrainBook"] = Terrains
	}
	if keys := h.ownerFieldsFor(c.Request().Context(), cc, entity, et, userID); len(keys) > 0 {
		response["owner_fields"] = keys
	}
	h.addHeroRuleNotes(c.Request().Context(), response, cc.Campaign.ID, entity, canSeeGM || isOwner)
	// Only the two people who may read a hero's recent changes are told to ask
	// for them, so no one else's page makes a request that can only be refused.
	if (canSeeGM || isOwner) && isClaimableType(et) {
		response["sheet_marks"] = true
	}
	// What a field switch took off this page, for the GM's fold only: the
	// values are kept apart from fields_data, so no other viewer gets them.
	if canSeeGM && h.fieldSwitch != nil {
		if kept := h.fieldSwitch.SetAside(c.Request().Context(), et, entity.ID); len(kept) > 0 {
			response["set_aside"] = kept
		}
	}
	return response, nil
}

// webWriteContext marks a field write as coming from the web UI, so observers
// can tell it apart from a sync client's or an extension's write.
func webWriteContext(c *echo.Context) context.Context {
	return changesource.With(c.Request().Context(), changesource.Source{
		Kind: changesource.KindWeb, UserID: auth.GetUserID(c),
	})
}

// UpdateFieldsAPI saves the entity's custom field values from the attributes widget.
// PUT /campaigns/:id/entities/:eid/fields
func (h *Handler) UpdateFieldsAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")

	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}

	// fields_data replaces the whole map (the attributes form sends every
	// field). fields_patch changes only the keys it carries (null clears), for
	// single-field editors such as the choice picker that never hold the rest.
	var body struct {
		FieldsData  map[string]any  `json:"fields_data"`
		FieldsPatch json.RawMessage `json:"fields_patch"`
	}
	if err := json.NewDecoder(c.Request().Body).Decode(&body); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}

	var fieldsPatch map[string]any
	if body.FieldsPatch != nil {
		// A patch must be an object and must come alone: a null patch would
		// otherwise fall through to the replace path and clear every field.
		if body.FieldsData != nil {
			return apperror.NewBadRequest("send fields_data or fields_patch, not both")
		}
		if err := json.Unmarshal(body.FieldsPatch, &fieldsPatch); err != nil || fieldsPatch == nil {
			return apperror.NewBadRequest("fields_patch must be an object")
		}
	}

	// The route admits Players so a claimed owner can reach the identity
	// allowlist; every other Player is refused here, before any write.
	var typeFields []FieldDefinition
	if cc.MemberRole < campaigns.RoleScribe {
		et, err := h.service.GetEntityTypeByID(c.Request().Context(), entity.EntityTypeID)
		if err != nil {
			return err
		}
		// A field a GM added to just this page can be GM-only too.
		typeFields = append([]FieldDefinition{}, et.Fields...)
		if entity.FieldOverrides != nil {
			typeFields = append(typeFields, entity.FieldOverrides.Added...)
		}
		// A character page of a type that declares no token field still takes
		// the owner's token, as "Make token" offers it there.
		if takesToken(et, entity) && !declaresField(typeFields, TokenFieldKey) {
			typeFields = append(typeFields, FieldDefinition{Key: TokenFieldKey, Label: "Token picture", Type: "string"})
		}
	}
	// A claimed owner's patch past the identity keys can only be hero builder
	// picks, checked against the plan a player sees.
	var picks builderPicks
	var plan *HeroPlan
	if h.heroPlanner != nil && IsClaimedOwnerPlayer(cc.MemberRole, entity, auth.GetUserID(c)) && needsBuilderPicks(fieldsPatch) {
		plan, err = h.heroPlanner.HeroPlan(c.Request().Context(), cc.Campaign.ID, auth.GetUserID(c), false)
		if err != nil {
			return err
		}
		picks = builderPicksFrom(plan)
	}
	if err := authorizeFieldsWrite(cc.MemberRole, entity, auth.GetUserID(c), cc.Campaign.ID,
		body.FieldsPatch == nil, fieldsPatch, typeFields, picks); err != nil {
		return err
	}
	if err := h.requirePlayerCanView(c, cc, entity); err != nil {
		return err
	}
	// A player picks their hero's styles and shapes only from those the
	// campaign offers.
	if cc.MemberRole < campaigns.RoleScribe {
		if err := CheckOwnerHeroStyles(cc.Campaign.ParseSettings().EffectLooks, entity.FieldsData, fieldsPatch); err != nil {
			return err
		}
	}
	// Class and level stay with the side levelling the hero up: a write from
	// here is refused while Foundry holds it.
	if h.levelHold != nil {
		written := fieldsPatch
		if body.FieldsPatch == nil {
			written = body.FieldsData
		}
		held, herr := h.levelHold.GuardKeys(c.Request().Context(), entity, LeaseChronicle, written)
		if herr != nil {
			slog.Warn("level-up hold unreadable; write allowed", slog.String("entity_id", entityID), slog.Any("error", herr))
		} else if len(held) > 0 {
			return apperror.NewConflict("This hero is being levelled up in Foundry, so class and level can't be changed here until that is finished or cancelled.")
		}
	}

	// A claimed owner's pick of an ask-first entry is not written: it waits for
	// a Director as a request, and the write answers with that outcome. The
	// rest of the patch is saved as usual.
	var asks []HeroAsk
	if len(picks) > 0 && fieldsPatch != nil {
		for _, t := range takeAskFirst(entity, fieldsPatch, picks) {
			asks = append(asks, HeroAsk{FieldKey: t.fieldKey, EntryName: t.name})
		}
	}
	// What is left changes the hero's picks outright, which the Director's
	// times allow or refuse. An ask-first pick waits for a Director's yes
	// anyway, so it was taken out above and is never locked.
	// A list, story or identity change is never refused, but it rings the
	// bell, so a claimed owner's patch is judged even when it needed no plan.
	var heroChanges []HeroPickChange
	if fieldsPatch != nil && IsClaimedOwnerPlayer(cc.MemberRole, entity, auth.GetUserID(c)) {
		if heroChanges, err = h.heroChanges.CheckPicks(c.Request().Context(), entity, fieldsPatch, picks, plan, typeFields); err != nil {
			return err
		}
	}

	// A Scribe is not served the hidden fields, so their save neither changes
	// nor clears them.
	fieldsData := body.FieldsData
	if cc.MemberRole >= campaigns.RoleScribe && !cc.CanAuthorDmOnly() {
		et, err := h.service.GetEntityTypeByID(c.Request().Context(), entity.EntityTypeID)
		if err != nil {
			return err
		}
		hidden := restrictedFieldKeys(entity, et, false, entity.IsOwnedBy(auth.GetUserID(c)))
		fieldsPatch = dropRestrictedFields(fieldsPatch, hidden)
		fieldsData = keepRestrictedFields(entity.FieldsData, fieldsData, hidden)
	}

	var saveErr error
	if body.FieldsPatch != nil {
		patch := fieldsPatch
		ClearStaleStepOptions(entity, patch)
		// Nothing left to write when every key was an ask-first pick.
		if len(patch) > 0 || len(asks) == 0 {
			saveErr = h.service.MergeFields(webWriteContext(c), entityID, patch)
		}
	} else {
		// A whole-map write replaces only the fields this page declares; a
		// value under any other key (a hidden field, a hero builder pick, a
		// sync client's key) was never on the form, so it is kept, not erased.
		// When the category can't be read, nothing counts as declared, so the
		// save keeps every stored key rather than fail or erase.
		var declared []FieldDefinition
		if et, err := h.service.GetEntityTypeByID(c.Request().Context(), entity.EntityTypeID); err == nil && et != nil {
			declared = MergeFields(et.Fields, entity.FieldOverrides)
		}
		fieldsData = keepUndeclaredFields(entity.FieldsData, fieldsData, declared)
		saveErr = h.service.UpdateFields(webWriteContext(c), entityID, fieldsData)
	}
	if saveErr != nil {
		return saveErr
	}

	h.logAudit(c, cc.Campaign.ID, audit.ActionEntityUpdated, entityID, entity.Name)
	h.heroChanges.Changed(c.Request().Context(), entity, auth.GetUserID(c), heroChanges)

	if len(asks) > 0 {
		requests, failed := h.recordAsks(c, cc.Campaign.ID, entity, asks)
		resp := map[string]any{"status": "ok", "requests": requests}
		if len(failed) > 0 {
			resp["requestFailed"] = failed
		}
		return c.JSON(http.StatusOK, resp)
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// UpdateFieldOverridesAPI saves per-entity field customizations (added, hidden,
// modified fields) from the attributes widget's gear menu.
// PUT /campaigns/:id/entities/:eid/field-overrides
func (h *Handler) UpdateFieldOverridesAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")

	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}

	var body FieldOverrides
	if err := json.NewDecoder(c.Request().Body).Decode(&body); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}
	overrides := &body
	if !cc.CanAuthorDmOnly() {
		overrides = keepRestrictedOverrides(entity.FieldOverrides, overrides)
	}

	if err := h.service.UpdateFieldOverrides(c.Request().Context(), entityID, overrides); err != nil {
		return err
	}

	h.logAudit(c, cc.Campaign.ID, audit.ActionEntityUpdated, entityID, entity.Name)

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// ResetFieldOverridesAPI clears all per-entity field customizations, restoring
// the entity to its category's default field template.
// DELETE /campaigns/:id/entities/:eid/field-overrides
func (h *Handler) ResetFieldOverridesAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")

	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}

	// A writer who may not show hidden content keeps the page's hidden fields.
	var overrides *FieldOverrides
	if !cc.CanAuthorDmOnly() {
		overrides = keepRestrictedOverrides(entity.FieldOverrides, nil)
	}
	if err := h.service.UpdateFieldOverrides(c.Request().Context(), entityID, overrides); err != nil {
		return err
	}

	h.logAudit(c, cc.Campaign.ID, audit.ActionEntityUpdated, entityID, entity.Name)

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// --- Image API ---

// UpdateImageAPI updates the entity's header image path.
// PUT /campaigns/:id/entities/:eid/image
func (h *Handler) UpdateImageAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")

	// IDOR protection.
	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}

	if err := authorizeOwnPageWrite(cc.MemberRole, entity, auth.GetUserID(c), cc.Campaign.ID); err != nil {
		return err
	}

	var body struct {
		ImagePath string `json:"image_path"`
	}
	if err := json.NewDecoder(c.Request().Body).Decode(&body); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}

	if err := h.service.UpdateImage(c.Request().Context(), entityID, body.ImagePath); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// UpdateCoverImageAPI updates the entity's cover/banner image path.
// PUT /campaigns/:id/entities/:eid/cover-image
func (h *Handler) UpdateCoverImageAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")

	// IDOR protection.
	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}

	var body struct {
		ImagePath string `json:"image_path"`
	}
	if err := json.NewDecoder(c.Request().Body).Decode(&body); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}

	if err := h.service.UpdateCoverImage(c.Request().Context(), entityID, body.ImagePath); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// --- Preview API ---

// PreviewAPI returns entity data for tooltip/popover display, respecting the
// entity's popup_config to control which sections are included.
// GET /campaigns/:id/entities/:eid/preview
func (h *Handler) PreviewAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")
	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return err
	}

	// IDOR protection: verify entity belongs to the campaign in the URL.
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}

	// Visibility gate: canonical CheckEntityAccess honors custom (grant-based)
	// visibility, not just legacy is_private — matches Show.
	userID := auth.GetUserID(c)
	// Use VisibilityRole(), not raw MemberRole: it promotes a DM-granted
	// member to Owner for visibility purposes so a Co-DM can open a dm_only
	// entity (ADR-057 slice 1). Read (CanView) gate only.
	access, err := h.service.CheckEntityAccess(c.Request().Context(), entity.ID, int(cc.VisibilityRole()), userID)
	if err != nil || !access.CanView {
		return apperror.NewNotFound("entity not found")
	}

	// Look up the entity type for icon, color, name, and field definitions.
	entityType, err := h.service.GetEntityTypeByID(c.Request().Context(), entity.EntityTypeID)
	if err != nil {
		return apperror.NewMissingContext()
	}
	entity = h.currentEraEntity(c.Request().Context(), cc, entity, entityType, userID)

	cfg := entity.EffectivePopupConfig()

	var entryExcerpt string
	if cfg.ShowEntry && entity.EntryHTML != nil {
		_, served, _ := h.servedText(c, cc, nil, entity.EntryHTML)
		entryExcerpt = previewExcerpt(*served)
	}

	// Resolve image path when popup config allows it.
	var imagePath string
	if cfg.ShowImage && entity.ImagePath != nil && *entity.ImagePath != "" {
		// MediaURL, not "/media/"+path: a stored path like "2026/03/<id>.jpg"
		// has to be reduced to the file id or the route never matches.
		imagePath = layouts.MediaURL(c.Request().Context(), *entity.ImagePath)
	}
	// The token maker's framed copy of the picture stands in for the raw
	// portrait when the page has one; the page's own picture is never changed.
	// Read from the viewer-filtered fields below, so a GM-only field gives no
	// one else a picture.

	// Strip GM-only and owner-only field values for viewers who can't see
	// them — this preview/tooltip is player-reachable via the public
	// campaign route.
	var fieldsData map[string]any
	if entityType != nil {
		fieldsData = FilterRestrictedFields(entity.FieldsData, RestrictionDefs(entityType.Fields, entity.FieldOverrides), cc.CanAuthorDmOnly(), entity.IsOwnedBy(userID))
	}

	var tokenPath string
	if cfg.ShowImage {
		tokenPath = previewTokenPath(c.Request().Context(), fieldsData)
		// A look for a state replaces the token while the state is on. Read
		// from the viewer-filtered fields: a viewer kept from the token is
		// kept from its looks too.
		if look, ok := h.tokenLook(c.Request().Context(), entity, fieldsData); ok {
			tokenPath = layouts.MediaURL(c.Request().Context(), look.TokenImage)
		}
		if framed := previewMediaPath(c.Request().Context(), fieldsData, FramedImageFieldKey); framed != "" && imagePath != "" {
			imagePath = framed
		}
	}
	// A page with no picture shows its tag's picture, as its page does.
	if cfg.ShowImage && imagePath == "" && tokenPath == "" {
		h.fillStandIn(c.Request().Context(), cc, entity, entityType)
		if entity.StandIn != nil {
			imagePath = standInSrc(c.Request().Context(), entity.StandIn)
		}
	}

	// Build attributes list: field label + value pairs for the first few fields.
	// Initialize to empty slice so JSON serializes as [] instead of null.
	attributes := make([]map[string]string, 0)
	if cfg.ShowAttributes && entityType != nil {
		effectiveFields := MergeFields(entityType.Fields, entity.FieldOverrides)
		for _, fd := range effectiveFields {
			if tokenFieldKeys[fd.Key] {
				continue // a picture or a token setting, never shown as a raw value
			}
			val, ok := fieldsData[fd.Key]
			if !ok || val == nil {
				continue
			}
			label, text := fieldLine(fd, val)
			if text == "" {
				continue
			}
			attributes = append(attributes, map[string]string{
				"label": label,
				"value": text,
			})
			if len(attributes) >= 5 {
				break // Limit to 5 attributes in tooltip.
			}
		}
	}

	// Resolve type label.
	var typeLabel string
	if entity.TypeLabel != nil {
		typeLabel = *entity.TypeLabel
	}

	// Set cache headers: short-lived cache for fast repeated hovers.
	c.Response().Header().Set("Cache-Control", "private, max-age=60")

	return c.JSON(http.StatusOK, map[string]any{
		"name":          entity.Name,
		"type_name":     entityType.Name,
		"type_icon":     entityType.Icon,
		"type_color":    entityType.Color,
		"image_path":    imagePath,
		"token_path":    tokenPath,
		"type_label":    typeLabel,
		"is_private":    entity.IsPrivate,
		"entry_excerpt": entryExcerpt,
		"attributes":    attributes,
	})
}

// TokenFieldKey is the field a page keeps its token picture in, as a media
// id: a game system declares it on its creature type, the hover card shows it
// on the corner of the page picture, and the Foundry module uses it as the
// creature's token.
const TokenFieldKey = "token_image"

// tokenLook is the look a page's token shows now, when the service can say.
func (h *Handler) tokenLook(ctx context.Context, e *Entity, fields map[string]any) (TokenLook, bool) {
	r, ok := h.service.(interface {
		ActiveTokenLookFor(context.Context, *Entity, map[string]any) (TokenLook, bool)
	})
	if !ok || fields == nil {
		return TokenLook{}, false
	}
	return r.ActiveTokenLookFor(ctx, e, fields)
}

// previewTokenPath is the link to a page's token picture, or "" when the field
// is empty or holds anything but a media id (it is free text to the editor).
func previewTokenPath(ctx context.Context, fieldsData map[string]any) string {
	return previewMediaPath(ctx, fieldsData, TokenFieldKey)
}

// previewMediaPath is the link to the picture a media-id field holds, or ""
// when the field is empty or holds anything but a bare media id. A token loop
// is never linked this way: it has its own route, and the hover card shows
// stills.
func previewMediaPath(ctx context.Context, fieldsData map[string]any, key string) string {
	s, _ := fieldsData[key].(string)
	s = strings.TrimSpace(s)
	// uuid.Parse also takes braced and urn: forms; a stored id is the bare 36.
	if len(s) != 36 {
		return ""
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return ""
	}
	return layouts.MediaURL(ctx, id.String())
}

// UpdatePopupConfigAPI saves the entity's hover preview tooltip configuration.
// PUT /campaigns/:id/entities/:eid/popup-config
func (h *Handler) UpdatePopupConfigAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")

	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}

	var body PopupConfig
	if err := json.NewDecoder(c.Request().Body).Decode(&body); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}

	if err := h.service.UpdatePopupConfig(c.Request().Context(), entityID, &body); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// UpdateMetadataAPI saves entity metadata (name, descriptor, parent, privacy)
// without touching entry content or field values. Used by the inline metadata
// panel on the entity show page.
// PUT /campaigns/:id/entities/:eid/metadata
func (h *Handler) UpdateMetadataAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")
	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}

	// is_private intentionally absent. The permissions card writes it
	// via /permissions; the inline metadata panel only owns name,
	// descriptor, and parent. Passing IsPrivate=nil tells the service
	// to preserve the entity's current value.
	//
	// PARTIAL: absent preserves, explicit null clears, a value replaces.
	// The panel sends all three keys today, but binding them as
	// patch.Field means a panel that ever stops sending one stops erasing it.
	var req struct {
		Name      patch.Field[string] `json:"name"`
		TypeLabel patch.Field[string] `json:"type_label"`
		ParentID  patch.Field[string] `json:"parent_id"`
	}
	// Read the raw body once: the Player path checks the exact key set, which a
	// typed decode would hide by ignoring unknown keys.
	rawBody, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}
	if err := authorizeMetadataWrite(cc.MemberRole, entity, auth.GetUserID(c), cc.Campaign.ID, rawBody); err != nil {
		return err
	}
	if err := h.requirePlayerCanView(c, cc, entity); err != nil {
		return err
	}
	if err := json.Unmarshal(rawBody, &req); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}

	// Use the existing Update service with absent entry/fields so they stay unchanged.
	input := UpdateEntityInput{
		Name:      req.Name,
		TypeLabel: req.TypeLabel,
		ParentID:  req.ParentID,
	}

	updated, err := h.service.Update(c.Request().Context(), entityID, input)
	if err != nil {
		return err
	}

	h.logAudit(c, cc.Campaign.ID, audit.ActionEntityUpdated, entityID, updated.Name)

	return c.JSON(http.StatusOK, map[string]any{
		"status": "ok",
		"name":   updated.Name,
		"slug":   updated.Slug,
	})
}

// --- Per-Entity Permissions API ---

// permissionsResponse is the JSON response for the GET permissions endpoint.
type permissionsResponse struct {
	Visibility  VisibilityMode      `json:"visibility"`
	IsPrivate   bool                `json:"is_private"`
	Members     []permissionsMember `json:"members"`
	Groups      []permissionsGroup  `json:"groups"`
	Permissions []EntityPermission  `json:"permissions"`
	// TagGrants are the tag-derived visibility grants on this entity.
	// Additive field — pre-existing consumers ignore it. Feeds the inline
	// editor's effective-visibility summary.
	TagGrants []EntityTagGrantInfo `json:"tag_grants"`
}

// permissionsGroup is a campaign group summary for the permissions UI.
type permissionsGroup struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// permissionsMember is a campaign member summary for the permissions UI.
type permissionsMember struct {
	UserID      string `json:"user_id"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
	Role        int    `json:"role"`
	AvatarPath  string `json:"avatar_path,omitempty"`
}

// setPermissionsRequest is the JSON body for setting entity permissions.
type setPermissionsRequest struct {
	Visibility  VisibilityMode    `json:"visibility"`
	IsPrivate   bool              `json:"is_private"`
	Permissions []PermissionGrant `json:"permissions"`
}

// GetPermissionsAPI returns the entity's current visibility mode, campaign
// members, and permission grants, for the DM team. Member emails go to the
// owner only; a co-DM picks members by name.
// GET /campaigns/:id/entities/:eid/permissions
func (h *Handler) GetPermissionsAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return respondPermissionsError(c, apperror.NewMissingContext())
	}

	entityID := c.Param("eid")
	ctx := c.Request().Context()

	entity, err := h.service.GetByID(ctx, entityID)
	if err != nil {
		return respondPermissionsError(c, err)
	}
	if entity.CampaignID != cc.Campaign.ID {
		return respondPermissionsError(c, apperror.NewNotFound("entity not found"))
	}

	// Fetch current permission grants.
	grants, err := h.service.GetEntityPermissions(ctx, entityID)
	if err != nil {
		return respondPermissionsError(c, wrapPermissionError(ctx, "loading existing grants", err))
	}
	if grants == nil {
		grants = []EntityPermission{}
	}

	// Fetch campaign members for the picker UI. avatar_path holds a media id,
	// so it is resolved to a link here rather than sent raw.
	mediaCtx := middleware.MediaContext(c)
	var members []permissionsMember
	if h.memberLister != nil {
		campaignMembers, err := h.memberLister.ListMembers(ctx, cc.Campaign.ID)
		if err != nil {
			slog.Error("failed to list campaign members for permissions", slog.Any("error", err))
		} else {
			for _, m := range campaignMembers {
				pm := permissionsMember{
					UserID:      m.UserID,
					DisplayName: m.DisplayName,
					Role:        int(m.Role),
				}
				if cc.MemberRole >= campaigns.RoleOwner {
					pm.Email = m.Email
				}
				if m.AvatarPath != nil {
					pm.AvatarPath = layouts.AvatarURL(mediaCtx, *m.AvatarPath)
				}
				members = append(members, pm)
			}
		}
	}
	if members == nil {
		members = []permissionsMember{}
	}

	// Fetch campaign groups for the group grants selector.
	var groups []permissionsGroup
	if h.groupLister != nil {
		campaignGroups, err := h.groupLister.ListGroups(ctx, cc.Campaign.ID)
		if err != nil {
			slog.Error("failed to list campaign groups for permissions", slog.Any("error", err))
		} else {
			for _, g := range campaignGroups {
				groups = append(groups, permissionsGroup{
					ID:   g.ID,
					Name: g.Name,
				})
			}
		}
	}
	if groups == nil {
		groups = []permissionsGroup{}
	}

	// Tag-derived grants for the inline editor's effective-visibility
	// summary. Best-effort: a failure here must not break the permissions
	// editor, so we log and return an empty list.
	var tagGrants []EntityTagGrantInfo
	if h.tagFetcher != nil {
		tagGrants, err = h.tagFetcher.GetEntityTagGrants(ctx, cc.Campaign.ID, entityID)
		if err != nil {
			slog.Error("failed to load tag grants for permissions", slog.Any("error", err))
			tagGrants = nil
		}
	}
	if tagGrants == nil {
		tagGrants = []EntityTagGrantInfo{}
	}

	return c.JSON(http.StatusOK, permissionsResponse{
		Visibility:  entity.Visibility,
		IsPrivate:   entity.IsPrivate,
		Members:     members,
		Groups:      groups,
		Permissions: grants,
		TagGrants:   tagGrants,
	})
}

// SetPermissionsAPI updates an entity's visibility mode and permission grants,
// for the DM team.
// PUT /campaigns/:id/entities/:eid/permissions
func (h *Handler) SetPermissionsAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return respondPermissionsError(c, apperror.NewMissingContext())
	}

	entityID := c.Param("eid")
	ctx := c.Request().Context()

	entity, err := h.service.GetByID(ctx, entityID)
	if err != nil {
		return respondPermissionsError(c, err)
	}
	if entity.CampaignID != cc.Campaign.ID {
		return respondPermissionsError(c, apperror.NewNotFound("entity not found"))
	}

	var req setPermissionsRequest
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return respondPermissionsError(c, apperror.NewBadRequest("invalid JSON body"))
	}

	if err := h.service.SetEntityPermissions(ctx, entityID, SetPermissionsInput(req)); err != nil {
		return respondPermissionsError(c, err)
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// GetMembersAPI returns campaign members as JSON for the permission user picker,
// for the DM team.
// GET /campaigns/:id/entities/members
func (h *Handler) GetMembersAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	if h.memberLister == nil {
		return c.JSON(http.StatusOK, []any{})
	}

	members, err := h.memberLister.ListMembers(c.Request().Context(), cc.Campaign.ID)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("loading members: %w", err))
	}

	type memberJSON struct {
		UserID      string `json:"user_id"`
		DisplayName string `json:"display_name"`
		Role        int    `json:"role"`
	}

	result := make([]memberJSON, 0, len(members))
	for _, m := range members {
		result = append(result, memberJSON{
			UserID:      m.UserID,
			DisplayName: m.DisplayName,
			Role:        int(m.Role),
		})
	}

	return c.JSON(http.StatusOK, result)
}

// --- Entity Type CRUD ---

// --- Auto-Linking API ---

// entityNamesCacheTTL is how long entity names are cached in Redis.
const entityNamesCacheTTL = 5 * time.Minute

// EntityNamesAPI returns a lightweight list of all visible entity names for
// auto-linking in the editor. Results are cached in Redis for 5 minutes.
// GET /campaigns/:id/entity-names
func (h *Handler) EntityNamesAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	ctx := c.Request().Context()
	role := cc.VisibilityRole()
	userID := auth.GetUserID(c)
	cacheKey := fmt.Sprintf("entity-names:%s:%d:%s", cc.Campaign.ID, role, userID)

	// Try Redis cache first.
	if h.cache != nil {
		cached, err := h.cache.Get(ctx, cacheKey).Result()
		if err == nil {
			c.Response().Header().Set("Content-Type", "application/json")
			c.Response().Header().Set("X-Cache", "HIT")
			return c.String(http.StatusOK, cached)
		}
	}

	names, err := h.service.ListEntityNames(ctx, cc.Campaign.ID, role, userID)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("list entity names: %w", err))
	}
	if names == nil {
		names = []EntityNameEntry{}
	}

	result, err := json.Marshal(map[string]any{"names": names})
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("marshal entity names: %w", err))
	}

	// Cache in Redis.
	if h.cache != nil {
		if err := h.cache.Set(ctx, cacheKey, string(result), entityNamesCacheTTL).Err(); err != nil {
			slog.Error("failed to cache entity names", slog.Any("error", err))
		}
	}

	c.Response().Header().Set("X-Cache", "MISS")
	return c.JSONBlob(http.StatusOK, result)
}

// EntityTypesPage renders the entity type management page.
// GET /campaigns/:id/entity-types
func (h *Handler) EntityTypesPage(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	// Categories are set up in Customize now; an HTMX refresh of the old
	// list (after its own create or delete) still gets the list.
	if !middleware.IsHTMX(c) {
		return c.Redirect(http.StatusSeeOther, "/campaigns/"+cc.Campaign.ID+"/customize/categories")
	}

	entityTypes, err := h.service.GetEntityTypes(c.Request().Context(), cc.Campaign.ID)
	if err != nil {
		return err
	}

	// Get entity counts per type so we can show usage and protect used types.
	role := cc.VisibilityRole()
	counts, _ := h.service.CountByType(c.Request().Context(), cc.Campaign.ID, role, auth.GetUserID(c))

	csrfToken := middleware.GetCSRFToken(c)

	// Surface the per-type "Players can claim" toggle only when the addon is on.
	claimingEnabled := h.isAddonEnabled(c.Request().Context(), cc.Campaign.ID, AddonPlayerCharacterClaiming)

	if middleware.IsHTMX(c) {
		return middleware.Render(c, http.StatusOK,
			EntityTypeListContent(cc, entityTypes, counts, csrfToken, claimingEnabled))
	}
	return middleware.Render(c, http.StatusOK,
		EntityTypesManagePage(cc, entityTypes, counts, csrfToken, "", claimingEnabled))
}

// CreateEntityType processes the entity type creation form.
// POST /campaigns/:id/entity-types
func (h *Handler) CreateEntityType(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	var req CreateEntityTypeRequest
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}

	input := CreateEntityTypeInput{
		Name:         req.Name,
		NamePlural:   req.NamePlural,
		Icon:         req.Icon,
		Color:        req.Color,
		ParentTypeID: req.ParentTypeID,
		Claimable:    req.Claimable,
	}

	et, err := h.service.CreateEntityType(c.Request().Context(), cc.Campaign.ID, input)
	if err != nil {
		entityTypes, _ := h.service.GetEntityTypes(c.Request().Context(), cc.Campaign.ID)
		role := cc.VisibilityRole()
		counts, _ := h.service.CountByType(c.Request().Context(), cc.Campaign.ID, role, auth.GetUserID(c))
		csrfToken := middleware.GetCSRFToken(c)
		errMsg := apperror.UserMessage(err, "failed to create entity type")
		claimingEnabled := h.isAddonEnabled(c.Request().Context(), cc.Campaign.ID, AddonPlayerCharacterClaiming)
		// Return partial for HTMX requests so the swap target (#entity-type-list) gets correct content.
		// Use HX-Trigger to show a toast notification with the error message.
		if middleware.IsHTMX(c) {
			c.Response().Header().Set("HX-Retarget", "#entity-type-list")
			c.Response().Header().Set("HX-Reswap", "innerHTML")
			triggerData := map[string]any{
				"chronicle:notify": map[string]string{"message": errMsg, "type": "error"},
			}
			if triggerJSON, err := json.Marshal(triggerData); err == nil {
				c.Response().Header().Set("HX-Trigger", string(triggerJSON))
			}
			return middleware.Render(c, http.StatusOK,
				EntityTypeListContent(cc, entityTypes, counts, csrfToken, claimingEnabled))
		}
		return middleware.Render(c, http.StatusOK,
			EntityTypesManagePage(cc, entityTypes, counts, csrfToken, errMsg, claimingEnabled))
	}

	h.logAudit(c, cc.Campaign.ID, audit.ActionEntityTypeCreated, strconv.Itoa(et.ID), et.Name)

	// JSON response for API callers (Layout Studio, sidebar quick-create).
	if strings.Contains(c.Request().Header.Get("Accept"), "application/json") {
		return c.JSON(http.StatusCreated, map[string]any{
			"id":             et.ID,
			"name":           et.Name,
			"name_plural":    et.NamePlural,
			"slug":           et.Slug,
			"icon":           et.Icon,
			"color":          et.Color,
			"parent_type_id": et.ParentTypeID,
		})
	}

	return middleware.HTMXRedirect(c, "/campaigns/"+cc.Campaign.ID+"/entity-types")
}

// UpdateEntityTypeAPI updates an entity type.
// PUT /campaigns/:id/entity-types/:etid
func (h *Handler) UpdateEntityTypeAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	etID, err := strconv.Atoi(c.Param("etid"))
	if err != nil {
		return apperror.NewBadRequest("invalid entity type ID")
	}

	// IDOR protection: verify entity type belongs to this campaign.
	et, err := h.service.GetEntityTypeByID(c.Request().Context(), etID)
	if err != nil {
		return err
	}
	if et.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity type not found")
	}

	var body UpdateEntityTypeRequest
	if err := json.NewDecoder(c.Request().Body).Decode(&body); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}

	input := UpdateEntityTypeInput(body)

	updated, err := h.service.UpdateEntityType(c.Request().Context(), etID, input)
	if err != nil {
		if appErr, ok := err.(*apperror.AppError); ok {
			return c.JSON(appErr.Code, map[string]string{"error": appErr.Message})
		}
		return err
	}

	h.logAudit(c, cc.Campaign.ID, audit.ActionEntityTypeUpdated, strconv.Itoa(etID), updated.Name)

	return c.JSON(http.StatusOK, updated)
}

// DeleteEntityType removes an entity type.
// DELETE /campaigns/:id/entity-types/:etid
func (h *Handler) DeleteEntityType(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	etID, err := strconv.Atoi(c.Param("etid"))
	if err != nil {
		return apperror.NewBadRequest("invalid entity type ID")
	}

	// IDOR protection: verify entity type belongs to this campaign.
	et, err := h.service.GetEntityTypeByID(c.Request().Context(), etID)
	if err != nil {
		return err
	}
	if et.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity type not found")
	}

	if err := h.service.DeleteEntityType(c.Request().Context(), etID); err != nil {
		if appErr, ok := err.(*apperror.AppError); ok {
			return c.JSON(appErr.Code, map[string]string{"error": appErr.Message})
		}
		return err
	}

	h.logAudit(c, cc.Campaign.ID, audit.ActionEntityTypeDeleted, strconv.Itoa(etID), et.Name)

	// HTMX: redirect to entity types page after deletion.
	redirectURL := "/campaigns/" + cc.Campaign.ID + "/entity-types"
	if middleware.IsHTMX(c) {
		c.Response().Header().Set("HX-Redirect", redirectURL)
		return c.NoContent(http.StatusNoContent)
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// --- Template Editor ---

// BlockTypesAPI returns the available block types for the layout editor,
// filtered by which addons are enabled for the current campaign and
// optionally by editor context (?context=dashboard|template|category).
// GET /campaigns/:id/entity-types/block-types
func (h *Handler) BlockTypesAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	if h.blockRegistry == nil {
		return c.JSON(http.StatusOK, []BlockMeta{})
	}

	editorCtx := c.QueryParam("context") // "dashboard", "template", "category", or "" (all)
	types := h.blockRegistry.TypesForCampaignAndContext(c.Request().Context(), cc.Campaign.ID, h.addonSvc, editorCtx)

	// Append extension widget blocks from enabled extensions (template context only).
	if h.widgetBlockLister != nil && (editorCtx == "" || editorCtx == "template") {
		extWidgets := h.widgetBlockLister.GetWidgetBlockMetas(c.Request().Context(), cc.Campaign.ID)
		types = append(types, extWidgets...)
		// A system's character-sheet WIDGET is already excluded from the palette
		// at its source (GetSystemWidgetBlockMetas drops renderer-bound widgets),
		// so no character-sheet de-dup is needed here.
	}

	// When a game system owns the character sheet — it registers a page renderer
	// bound to the "character" preset_category, which takes over every character
	// entity's show page — the generic core "character_surface" block is
	// redundant, so drop it from the palette. The binding is the system's, so
	// only a campaign running one of the binding systems loses the block.
	systemOwnsCharacterSheet := false
	if reg := globalEntityShowRendererRegistry.Load(); reg != nil {
		for _, sys := range reg.PresetSystems("character") {
			if sys == "" || h.isAddonEnabled(c.Request().Context(), cc.Campaign.ID, sys) {
				systemOwnsCharacterSheet = true
				break
			}
		}
	}
	types = hideRedundantCharacterSurface(types, systemOwnsCharacterSheet)

	return c.JSON(http.StatusOK, types)
}

// hideRedundantCharacterSurface drops the generic core "character_surface"
// block from a palette block list when a game system already owns the character
// sheet (systemOwnsCharacterSheet), so the editor doesn't offer a redundant
// generic sheet next to the system's renderer. When no system character
// renderer is registered it returns the list unchanged — the block stays
// available for system-agnostic campaigns. Pure (no receiver) so it is unit
// testable without an HTTP context.
func hideRedundantCharacterSurface(types []BlockMeta, systemOwnsCharacterSheet bool) []BlockMeta {
	if !systemOwnsCharacterSheet {
		return types
	}
	kept := make([]BlockMeta, 0, len(types))
	for _, t := range types {
		if t.Type == "character_surface" {
			continue
		}
		kept = append(kept, t)
	}
	return kept
}

// TemplateEditor sends the old page-layout editor's address to the
// category's Page layout tab in Customize, so saved links keep working.
// GET /campaigns/:id/entity-types/:etid/template
func (h *Handler) TemplateEditor(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	etID, err := strconv.Atoi(c.Param("etid"))
	if err != nil {
		return apperror.NewBadRequest("invalid entity type ID")
	}

	et, err := h.service.GetEntityTypeByID(c.Request().Context(), etID)
	if err != nil {
		return err
	}

	if et.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity type not found")
	}

	// A category's page layout is edited in Customize now.
	return c.Redirect(http.StatusSeeOther, fmt.Sprintf("/campaigns/%s/customize/categories/%d/layout", cc.Campaign.ID, et.ID))
}

// EntityTypeConfig sends the old category configuration page's address to
// the category's Customize workspace, so saved links keep working.
// GET /campaigns/:id/entity-types/:etid/config
func (h *Handler) EntityTypeConfig(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	etID, err := strconv.Atoi(c.Param("etid"))
	if err != nil {
		return apperror.NewBadRequest("invalid entity type ID")
	}

	et, err := h.service.GetEntityTypeByID(c.Request().Context(), etID)
	if err != nil {
		return err
	}

	if et.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity type not found")
	}

	// Everything this page held is in the category's Customize workspace now.
	return c.Redirect(http.StatusSeeOther, fmt.Sprintf("/campaigns/%s/customize/categories/%d/layout", cc.Campaign.ID, et.ID))
}

// EntityTypeCustomizeFragment returns an HTMX fragment for the Customization
// Hub's Categories tab. Contains identity settings, attribute field editor,
// and category dashboard editor for a single entity type.
// GET /campaigns/:id/entity-types/:etid/customize
func (h *Handler) EntityTypeCustomizeFragment(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	etID, err := strconv.Atoi(c.Param("etid"))
	if err != nil {
		return apperror.NewBadRequest("invalid entity type ID")
	}

	et, err := h.service.GetEntityTypeByID(c.Request().Context(), etID)
	if err != nil {
		return err
	}

	if et.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity type not found")
	}

	csrfToken := middleware.GetCSRFToken(c)
	return middleware.Render(c, http.StatusOK, EntityTypeCustomizeFragmentTmpl(cc, et, csrfToken))
}

// EntityTypeAttributesFragment returns an HTMX fragment for the Customization
// Hub's Extensions tab. Contains just the attribute field editor for a single
// entity type.
// GET /campaigns/:id/entity-types/:etid/attributes-fragment
func (h *Handler) EntityTypeAttributesFragment(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	etID, err := strconv.Atoi(c.Param("etid"))
	if err != nil {
		return apperror.NewBadRequest("invalid entity type ID")
	}

	et, err := h.service.GetEntityTypeByID(c.Request().Context(), etID)
	if err != nil {
		return err
	}

	if et.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity type not found")
	}

	csrfToken := middleware.GetCSRFToken(c)
	return middleware.Render(c, http.StatusOK, EntityTypeAttributesFragmentTmpl(cc, et, csrfToken))
}

// EntityTypeCustomizeTab returns one of a category's Customize tabs that
// still use today's editors: GET /campaigns/:id/entity-types/:etid/customize-tab/:tab
// with tab "layout", "home" or "fields". Customize's category workspace
// loads it under its own header.
func (h *Handler) EntityTypeCustomizeTab(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	etID, err := strconv.Atoi(c.Param("etid"))
	if err != nil {
		return apperror.NewBadRequest("invalid entity type ID")
	}
	tab := c.Param("tab")
	if tab != "layout" && tab != "home" && tab != "fields" {
		return apperror.NewNotFound("that part of a category doesn't exist")
	}
	et, err := h.service.GetEntityTypeByID(c.Request().Context(), etID)
	if err != nil {
		return err
	}
	if et.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity type not found")
	}
	// An NPC type's unclaimed pages keep their layout under a hero-sheet
	// renderer, so its layout tab must not say the layout goes unused.
	ctx := withNPCPage(c.Request().Context(), h.typeOnNPCList(c.Request().Context(), cc.Campaign.ID, et.ID))
	if h.pageLayouts != nil && tab == "layout" {
		ctx = withTypeLayouts(ctx, h.pageLayouts.ForType(ctx, et))
	}
	c.SetRequest(c.Request().WithContext(ctx))
	if tab == "fields" {
		h.addFieldSwitchView(c, cc, et)
	}
	return middleware.Render(c, http.StatusOK, EntityTypeCustomizeTabTmpl(cc, et, tab, middleware.GetCSRFToken(c)))
}

// typeOnNPCList reports whether the type, or a parent, is on the campaign's
// NPC list. A lookup failure reads as not listed, which keeps a game
// system's sheet where it was.
func (h *Handler) typeOnNPCList(ctx context.Context, campaignID string, typeID int) bool {
	if h.charLists == nil {
		return false
	}
	ids, err := h.charLists.NPCTypeIDs(ctx, campaignID)
	if err != nil {
		slog.Warn("npc page check: NPC list unavailable",
			slog.String("campaign_id", campaignID), slog.Any("error", err))
		return false
	}
	return slices.Contains(ids, typeID)
}

// isPlayersCharacter reports whether a page is a player's character, whatever
// its type: claimed, or marked playable (a hero nobody has claimed yet).
func isPlayersCharacter(entity *Entity) bool {
	return entity != nil && (entity.OwnerUserID != nil || entity.Playable)
}

// panelsClaimed is the "a player's character" the game-system panels go by. A
// companion is still its own creature though its hero's player holds it, so
// it keeps its stat block, which is where that player plays it from.
func panelsClaimed(entity *Entity, companion pageCompanion) bool {
	return isPlayersCharacter(entity) && !companion.Tied
}

// isNPCPage reports whether a page is an NPC's: not a player's character, and
// of a type on the NPC list.
func (h *Handler) isNPCPage(ctx context.Context, campaignID string, entity *Entity, et *EntityType) bool {
	if entity == nil || et == nil || isPlayersCharacter(entity) {
		return false
	}
	return h.typeOnNPCList(ctx, campaignID, et.ID)
}

// --- Layout API ---

// GetEntityTypeLayout returns the entity type's layout as JSON.
// GET /campaigns/:id/entity-types/:etid/layout
func (h *Handler) GetEntityTypeLayout(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	etID, err := strconv.Atoi(c.Param("etid"))
	if err != nil {
		return apperror.NewBadRequest("invalid entity type ID")
	}

	et, err := h.service.GetEntityTypeByID(c.Request().Context(), etID)
	if err != nil {
		return err
	}

	// IDOR protection: ensure entity type belongs to this campaign.
	if et.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity type not found")
	}

	return c.JSON(http.StatusOK, map[string]any{
		"layout": et.Layout,
		"fields": et.Fields,
	})
}

// UpdateEntityTypeLayout saves the entity type's profile layout.
// PUT /campaigns/:id/entity-types/:etid/layout
func (h *Handler) UpdateEntityTypeLayout(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	etID, err := strconv.Atoi(c.Param("etid"))
	if err != nil {
		return apperror.NewBadRequest("invalid entity type ID")
	}

	et, err := h.service.GetEntityTypeByID(c.Request().Context(), etID)
	if err != nil {
		return err
	}

	// IDOR protection: ensure entity type belongs to this campaign.
	if et.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity type not found")
	}

	var body struct {
		Layout EntityTypeLayout `json:"layout"`
	}
	if err := json.NewDecoder(c.Request().Body).Decode(&body); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}

	if err := h.service.UpdateEntityTypeLayout(c.Request().Context(), etID, body.Layout); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// BlockPlacementAPI lists the categories a block can be put on.
// GET /campaigns/:id/entity-types/placement?block=trackers
func (h *Handler) BlockPlacementAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	opts, err := h.service.BlockPlacementOptions(c.Request().Context(), cc.Campaign.ID, c.QueryParam("block"))
	if err != nil {
		return err
	}
	if opts == nil {
		opts = []PlacementOption{}
	}
	return c.JSON(http.StatusOK, map[string]any{"categories": opts})
}

// AppendLayoutBlock puts one block at the end of a category's page layout.
// POST /campaigns/:id/entity-types/:etid/layout/blocks {"type": "..."}
// It answers {"status": "added"|"already_there", "category": name}. The
// block's own rules (one per page, its context) are the service's.
func (h *Handler) AppendLayoutBlock(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	etID, err := strconv.Atoi(c.Param("etid"))
	if err != nil {
		return apperror.NewBadRequest("invalid entity type ID")
	}
	var body struct {
		Type string `json:"type"`
	}
	if err := json.NewDecoder(c.Request().Body).Decode(&body); err != nil || body.Type == "" {
		return apperror.NewBadRequest("say which block to put on the page")
	}
	ctx := c.Request().Context()
	// IDOR protection: the service rejects a category of another campaign.
	added, err := h.service.AppendBlockToCategoryLayout(ctx, cc.Campaign.ID, etID, body.Type)
	if err != nil {
		return err
	}
	et, err := h.service.GetEntityTypeByID(ctx, etID)
	if err != nil {
		return err
	}
	status := "already_there"
	if added {
		status = "added"
	}
	return c.JSON(http.StatusOK, map[string]string{"status": status, "category": et.NamePlural})
}

// UpdateEntityTypeColor saves the entity type's display color.
// PUT /campaigns/:id/entity-types/:etid/color
func (h *Handler) UpdateEntityTypeColor(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	etID, err := strconv.Atoi(c.Param("etid"))
	if err != nil {
		return apperror.NewBadRequest("invalid entity type ID")
	}

	et, err := h.service.GetEntityTypeByID(c.Request().Context(), etID)
	if err != nil {
		return err
	}

	// IDOR protection: ensure entity type belongs to this campaign.
	if et.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity type not found")
	}

	var body struct {
		Color string `json:"color"`
	}
	if err := json.NewDecoder(c.Request().Body).Decode(&body); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}

	if err := h.service.UpdateEntityTypeColor(c.Request().Context(), etID, body.Color); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// UpdateEntityTypeDashboard updates the category dashboard description and,
// when the body names them, its pinned pages
// (PUT /campaigns/:id/entity-types/:etid/dashboard).
func (h *Handler) UpdateEntityTypeDashboard(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	etID, err := strconv.Atoi(c.Param("etid"))
	if err != nil {
		return apperror.NewBadRequest("invalid entity type ID")
	}

	et, err := h.service.GetEntityTypeByID(c.Request().Context(), etID)
	if err != nil {
		return err
	}

	// IDOR protection: ensure entity type belongs to this campaign.
	if et.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity type not found")
	}

	var body struct {
		Description     *string   `json:"description"`
		PinnedEntityIDs *[]string `json:"pinned_entity_ids"`
	}
	if err := json.NewDecoder(c.Request().Body).Decode(&body); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}
	// The update is partial for pins: a save that doesn't name them (the
	// description editor) keeps the pages already pinned.
	pinned := et.PinnedEntityIDs
	if body.PinnedEntityIDs != nil {
		pinned = *body.PinnedEntityIDs
	}

	if err := h.service.UpdateEntityTypeDashboard(c.Request().Context(), etID, body.Description, pinned); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// GetCategoryDashboardLayout returns the dashboard layout JSON for an entity type
// (GET /campaigns/:id/entity-types/:etid/dashboard-layout).
func (h *Handler) GetCategoryDashboardLayout(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	etID, err := strconv.Atoi(c.Param("etid"))
	if err != nil {
		return apperror.NewBadRequest("invalid entity type ID")
	}

	et, err := h.service.GetEntityTypeByID(c.Request().Context(), etID)
	if err != nil {
		return err
	}

	// IDOR protection: ensure entity type belongs to this campaign.
	if et.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity type not found")
	}

	layoutJSON, err := h.service.GetCategoryDashboardLayout(c.Request().Context(), etID)
	if err != nil {
		return err
	}

	// Return null JSON when no custom layout is saved.
	if layoutJSON == nil {
		return c.JSONBlob(http.StatusOK, []byte("null"))
	}
	return c.JSONBlob(http.StatusOK, []byte(*layoutJSON))
}

// UpdateCategoryDashboardLayout saves a custom dashboard layout for an entity type
// (PUT /campaigns/:id/entity-types/:etid/dashboard-layout).
func (h *Handler) UpdateCategoryDashboardLayout(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	etID, err := strconv.Atoi(c.Param("etid"))
	if err != nil {
		return apperror.NewBadRequest("invalid entity type ID")
	}

	et, err := h.service.GetEntityTypeByID(c.Request().Context(), etID)
	if err != nil {
		return err
	}

	if et.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity type not found")
	}

	// Read raw JSON body.
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, 1<<20)) // 1 MB max
	if err != nil {
		return apperror.NewBadRequest("failed to read request body")
	}

	layoutJSON := string(body)
	if err := h.service.UpdateCategoryDashboardLayout(c.Request().Context(), etID, layoutJSON); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// ResetCategoryDashboardLayout removes the custom dashboard layout for an entity type,
// reverting to the hardcoded default (DELETE /campaigns/:id/entity-types/:etid/dashboard-layout).
func (h *Handler) ResetCategoryDashboardLayout(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	etID, err := strconv.Atoi(c.Param("etid"))
	if err != nil {
		return apperror.NewBadRequest("invalid entity type ID")
	}

	et, err := h.service.GetEntityTypeByID(c.Request().Context(), etID)
	if err != nil {
		return err
	}

	if et.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity type not found")
	}

	if err := h.service.ResetCategoryDashboardLayout(c.Request().Context(), etID); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// --- Helpers ---

// parseFieldsFromForm collects field_<key> form parameters and builds a
// map of field values.
func (h *Handler) parseFieldsFromForm(c *echo.Context, campaignID string, entityTypeID int) map[string]any {
	fieldsData := make(map[string]any)

	et, err := h.service.GetEntityTypeByID(c.Request().Context(), entityTypeID)
	if err != nil {
		return fieldsData
	}

	for _, fd := range et.Fields {
		key := "field_" + fd.Key
		value := c.FormValue(key)
		if value != "" {
			fieldsData[fd.Key] = value
		}
	}

	return fieldsData
}

// --- Entity Aliases API ---

// GetAliasesAPI returns all aliases for an entity.
// GET /campaigns/:id/entities/:eid/aliases
func (h *Handler) GetAliasesAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")

	// Load the entity to enforce campaign scope + privacy, mirroring
	// GetEntry/GetFieldsAPI. Without this gate aliases are readable by id
	// across campaigns and privacy levels (IDOR); required for public-campaign
	// visitors.
	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}
	// Visibility gate: canonical CheckEntityAccess honors custom (grant-based)
	// visibility, not just legacy is_private — matches Show.
	userID := auth.GetUserID(c)
	// Use VisibilityRole(), not raw MemberRole: it promotes a DM-granted
	// member to Owner for visibility purposes so a Co-DM can open a dm_only
	// entity (ADR-057 slice 1). Read (CanView) gate only.
	access, err := h.service.CheckEntityAccess(c.Request().Context(), entity.ID, int(cc.VisibilityRole()), userID)
	if err != nil || !access.CanView {
		return apperror.NewNotFound("entity not found")
	}

	aliases, err := h.service.GetAliases(c.Request().Context(), entityID)
	if err != nil {
		return err
	}
	if aliases == nil {
		aliases = []EntityAlias{}
	}
	return c.JSON(http.StatusOK, map[string]any{"aliases": aliases})
}

// SetAliasesAPI replaces all aliases for an entity.
// PUT /campaigns/:id/entities/:eid/aliases
func (h *Handler) SetAliasesAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")

	// The page must be in this campaign and visible to the caller, as for
	// GetAliasesAPI; the service writes by entity id alone.
	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}
	access, err := h.service.CheckEntityAccess(c.Request().Context(), entity.ID, int(cc.VisibilityRole()), auth.GetUserID(c))
	if err != nil || !access.CanView {
		return apperror.NewNotFound("entity not found")
	}

	var input SetAliasesInput
	if err := c.Bind(&input); err != nil {
		return apperror.NewBadRequest("invalid request body")
	}

	if err := h.service.SetAliases(c.Request().Context(), entityID, input.Aliases); err != nil {
		return err
	}

	// Invalidate entity names cache for the campaign so auto-linker picks up changes.
	if h.cache != nil {
		pattern := fmt.Sprintf("entity-names:%s:*", cc.Campaign.ID)
		h.invalidateCachePattern(c.Request().Context(), pattern)
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// --- Backlinks API ---

// backlinksCacheTTL is how long backlink results are cached in Redis.
const backlinksCacheTTL = 5 * time.Minute

// BacklinksFragment returns the "Referenced by" section as an HTMX fragment
// or JSON. Results are cached in Redis for 5 minutes.
// GET /campaigns/:id/entities/:eid/backlinks
func (h *Handler) BacklinksFragment(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")
	ctx := c.Request().Context()
	role := cc.VisibilityRole()
	userID := auth.GetUserID(c)
	// Same bar as inline secrets (GetEntry) and GM field values (GetFieldsAPI):
	// the owner and Co-DMs see secret text in snippets, everyone else gets it
	// stripped.
	canSeeGM := cc.CanAuthorDmOnly()

	entity, err := h.service.GetByID(ctx, entityID)
	if err != nil {
		return err
	}

	// IDOR protection: verify entity belongs to the campaign in the URL. This
	// route is public-capable, so without it an anonymous visitor to ANY public
	// campaign could read another campaign's entities through it.
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}

	// Visibility gate: canonical CheckEntityAccess honors custom (grant-based)
	// visibility, not just legacy is_private — matches PreviewAPI / GetAliasesAPI.
	// Must reuse `role` (cc.VisibilityRole(), already computed above for the
	// backlinks list query) rather than re-deriving int(cc.MemberRole): a
	// Co-DM's promoted Owner-for-visibility role must match on both halves of
	// this function, or a Co-DM sees evidence a dm_only entity has backlinks
	// and then gets 404'd loading them (ADR-057 slice 1).
	access, err := h.service.CheckEntityAccess(ctx, entity.ID, role, userID)
	if err != nil || !access.CanView {
		return apperror.NewNotFound("entity not found")
	}

	// Try Redis cache for JSON response. The campaign is part of the key because
	// the result set is campaign-scoped (mention ids alone are not). canSeeGM is
	// part of the key too, explicitly, so a Scribe's cached (unstripped) entries
	// can never be served to a player or anonymous visitor even if some future
	// change makes two viewers share a role/userID pairing.
	cacheKey := fmt.Sprintf("backlinks:%s:%s:%d:%s:%t", cc.Campaign.ID, entityID, role, userID, canSeeGM)
	var entries []BacklinkEntry

	if h.cache != nil {
		cached, err := h.cache.Get(ctx, cacheKey).Result()
		if err == nil {
			if err := json.Unmarshal([]byte(cached), &entries); err == nil {
				if isHTMX(c) {
					return middleware.Render(c, http.StatusOK, blockBacklinks(cc, entries))
				}
				return c.JSON(http.StatusOK, map[string]any{"backlinks": entries})
			}
		}
	}

	entries, err = h.service.GetBacklinksWithSnippets(ctx, cc.Campaign.ID, entityID, role, userID, canSeeGM)
	if err != nil {
		return err
	}
	if entries == nil {
		entries = []BacklinkEntry{}
	}
	// For a viewer who sees more than players, mark the rows a player (the
	// player role, no personal grants, secrets stripped) wouldn't get, so
	// player view can hide them.
	if role > int(campaigns.RolePlayer) && len(entries) > 0 {
		if asPlayer, err := h.service.GetBacklinksWithSnippets(ctx, cc.Campaign.ID, entityID, int(campaigns.RolePlayer), "", false); err == nil {
			shown := make([]string, len(entries))
			for i, e := range entries {
				shown[i] = e.Entity.ID
			}
			seen := make([]string, len(asPlayer))
			for i, e := range asPlayer {
				seen[i] = e.Entity.ID
			}
			hidden := playerHiddenIDs(shown, seen)
			for i := range entries {
				entries[i].DmOnly = hidden[entries[i].Entity.ID]
			}
		}
	}

	// Cache in Redis.
	if h.cache != nil {
		if data, err := json.Marshal(entries); err == nil {
			if err := h.cache.Set(ctx, cacheKey, string(data), backlinksCacheTTL).Err(); err != nil {
				slog.Error("failed to cache backlinks", slog.Any("error", err))
			}
		}
	}

	if isHTMX(c) {
		return middleware.Render(c, http.StatusOK, blockBacklinks(cc, entries))
	}
	return c.JSON(http.StatusOK, map[string]any{"backlinks": entries})
}

// isHTMX returns true if the request was sent by HTMX.
func isHTMX(c *echo.Context) bool {
	return c.Request().Header.Get("HX-Request") != ""
}

// invalidateCachePattern deletes all Redis keys matching a glob pattern.
// Used for cache invalidation when entity data changes.
func (h *Handler) invalidateCachePattern(ctx context.Context, pattern string) {
	iter := h.cache.Scan(ctx, 0, pattern, 100).Iterator()
	for key := range iter.Vals(ctx) {
		h.cache.Del(ctx, key)
	}
	if err := iter.Err(); err != nil {
		slog.Error("failed to invalidate cache", slog.String("pattern", pattern), slog.Any("error", err))
	}
}

// --- Player Character Experience (CH2 + CH3) ---

// MyCharacters answers the old "My Characters" address. A player's own
// characters are the Yours band on the Characters page, so old links and
// bookmarks go there.
//
// Route: GET /campaigns/:id/me  (Player+ role required by the route group).
func (h *Handler) MyCharacters(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	return c.Redirect(http.StatusSeeOther, fmt.Sprintf("/campaigns/%s/characters", cc.Campaign.ID))
}

// CastTagSlug is the conventional tag a GM applies to an NPC to feature it in
// the portrait row of the Characters page's NPC section, so curation needs no
// new column.
const CastTagSlug = "cast"

// AddonNPCs is the addon slug that gates the NPCs/Monsters section.
const AddonNPCs = "npcs"

// NPCSectionProvider renders the Characters page's NPCs/Monsters section
// (featured portrait row + revealed list + reveal toggles). It is implemented by
// the npcs plugin and injected via SetNPCSectionProvider, so the core entities
// plugin never imports the addon. nil/absent → no NPC section.
type NPCSectionProvider interface {
	NPCSection(ctx context.Context, cc *campaigns.CampaignContext, userID, csrfToken, featureTag string) templ.Component
}

// SetNPCSectionProvider injects the npcs plugin's section renderer.
func (h *Handler) SetNPCSectionProvider(p NPCSectionProvider) { h.npcSection = p }

// SetCharacterLists injects the service behind the owner's choice of which
// page types are characters and NPCs. Without it the Characters page lists
// nothing, since no list is ever guessed.
func (h *Handler) SetCharacterLists(m CharacterListManager) { h.charLists = m }

// Characters renders the per-campaign Characters page. It has two addon-gated
// sections: the Party (player characters — when the player-character-claiming
// addon is on) and NPCs/Monsters (contributed by the npcs plugin when its addon
// is on). The page 404s when neither addon is enabled.
//
// Route: GET /campaigns/:id/characters  (anyone who can view the campaign, so
// a public campaign's cast is visible signed out; every list below is
// visibility-filtered for that viewer).
func (h *Handler) Characters(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	view, err := h.buildCastView(c, cc)
	if err != nil {
		return err
	}
	// A link that names the Players box (a leaver's note) opens it. Only
	// staff have a roster, so anyone else's link just shows the page.
	if c.QueryParam("open") == "players" && view.Roster != nil {
		view.Open = "players"
	}
	return h.renderCast(c, cc, view)
}

func (h *Handler) renderCast(c *echo.Context, cc *campaigns.CampaignContext, view CastView) error {
	if middleware.IsHTMX(c) {
		return middleware.Render(c, http.StatusOK, CharactersContent(cc, view))
	}
	return middleware.Render(c, http.StatusOK, CharactersPage(cc, view))
}

// buildCastView gathers the page: the viewer's own characters, the party and
// NPC bands narrowed to the page types the owner listed, and, for the owner
// only, the controls to change those lists.
func (h *Handler) buildCastView(c *echo.Context, cc *campaigns.CampaignContext) (CastView, error) {
	ctx := c.Request().Context()
	campaignID := cc.Campaign.ID
	userID := auth.GetUserID(c)

	pcOn := h.isAddonEnabled(ctx, campaignID, AddonPlayerCharacterClaiming)
	npcsOn := h.isAddonEnabled(ctx, campaignID, AddonNPCs)
	if !pcOn && !npcsOn {
		return CastView{}, apperror.NewNotFound("the Characters page requires the Player Character Claiming or NPC Gallery addon")
	}

	var view CastView
	view.ShowPlayers = pcOn
	view.IsMember = cc.MemberRole >= campaigns.RolePlayer
	view.CSRFToken = middleware.GetCSRFToken(c)
	isOwner := cc.MemberRole >= campaigns.RoleOwner
	if h.heroPlanner != nil {
		if _, access, err := h.heroTarget(c, cc); err == nil {
			view.CanCreateHero = access.Allowed
		}
	}

	var charTypes []int
	if h.charLists != nil {
		var err error
		if charTypes, err = h.charLists.CharacterTypeIDs(ctx, campaignID); err != nil {
			return CastView{}, err
		}
		chosen, err := h.charLists.Chosen(ctx, campaignID)
		if err != nil {
			return CastView{}, err
		}
		view.PartyListed = len(chosen.CharacterTypeIDs) > 0
		view.NPCsListed = len(chosen.NPCTypeIDs) > 0
	}

	view.Yours = h.buildYours(ctx, campaignID, userID)
	if h.heroPlanner != nil && view.IsMember {
		view.Builder = h.buildHeroBuilder(c, cc, view.Yours, charTypes)
	}
	if pcOn && view.IsMember {
		view.Practice = h.practiceShelf(c, cc, view.Yours)
		view.PracticeDirector = h.practiceDirectorList(c, cc)
	}
	if pcOn {
		if t := h.tryoutMount(c, cc); t != nil {
			view.Tryout = t
			if view.Practice != nil && !t.Visitor {
				view.Practice.Tryout = t
			}
		}
		view.Party = filterCastByType(h.buildCastParty(ctx, cc, userID, int(cc.VisibilityRole())), charTypes)
		view.Unclaimed = h.unclaimedHeroes(ctx, cc, userID, charTypes)
		h.fillCastRoster(ctx, cc, userID, charTypes, &view)
		view.HeroChanges = h.heroChangesSection(c, cc, view.Party)
		view.SheetReview = h.sheetReviewSection(c, cc)
		// Only a member with no party yet needs a pointer to where claiming happens.
		if view.IsMember && len(view.Party) == 0 {
			if types, err := h.service.GetEntityTypes(ctx, campaignID); err == nil {
				counts, err := h.service.CountByType(ctx, campaignID, int(cc.VisibilityRole()), userID)
				if err != nil {
					counts = nil
				}
				view.ClaimTypeID = claimLinkTypeID(types, counts)
			}
		}
	}
	if npcsOn && h.npcSection != nil {
		view.ShowNPCs = true
		if view.NPCsListed {
			view.NPCSection = h.npcSection.NPCSection(ctx, cc, userID, view.CSRFToken, CastTagSlug)
		}
	} else if npcsOn {
		slog.Warn("characters page: npcs addon enabled but no NPCSectionProvider wired", slog.String("campaign_id", campaignID))
	}

	if isOwner && h.charLists != nil {
		if pcOn {
			ed, err := h.charLists.Editor(ctx, campaignID, CharacterListCharacters)
			if err != nil {
				return CastView{}, err
			}
			view.PartyEditor = &ed
		}
		if view.ShowNPCs {
			ed, err := h.charLists.Editor(ctx, campaignID, CharacterListNPCs)
			if err != nil {
				return CastView{}, err
			}
			view.NPCEditor = &ed
		}
	}
	return view, nil
}

// buildHeroBuilder gathers the hero builder's mount: the viewer's own heroes
// and, when they may make one, the new hero's page type. nil when there is
// nothing to build. A failed type lookup leaves the builder out rather than
// breaking the page.
func (h *Handler) buildHeroBuilder(c *echo.Context, cc *campaigns.CampaignContext, yours []CastMember, charTypes []int) *HeroBuilderView {
	types, err := h.service.GetEntityTypes(c.Request().Context(), cc.Campaign.ID)
	if err != nil {
		slog.Warn("cast page: hero builder types failed", slog.String("campaign_id", cc.Campaign.ID), slog.Any("error", err))
		return nil
	}
	heroes := builderHeroes(c.Request().Context(), yours, charTypes, types, cc.CanAuthorDmOnly())
	// A new hero is made in the creator, so the builder is only for heroes
	// the viewer already has.
	if len(heroes) == 0 {
		return nil
	}
	// A player's picks follow the Director's times; staff change any hero
	// whenever they like, so their builder carries no lock.
	if h.heroChanges != nil && cc.MemberRole < campaigns.RoleScribe {
		mine := make([]Entity, 0, len(yours))
		for _, m := range yours {
			mine = append(mine, m.Entity)
		}
		if locks, err := h.heroChanges.Locks(c.Request().Context(), cc.Campaign.ID, mine); err == nil {
			for i := range heroes {
				if l, ok := locks[heroes[i].ID]; ok && l.Ruled {
					heroes[i].Lock = &l
				}
			}
		} else {
			slog.Warn("cast page: hero locks failed", slog.String("campaign_id", cc.Campaign.ID), slog.Any("error", err))
		}
	}
	return &HeroBuilderView{
		CampaignID: cc.Campaign.ID,
		CSRFToken:  middleware.GetCSRFToken(c),
		Heroes:     heroes,
	}
}

// fillCastRoster adds the Players box data: the full roster for staff who
// may reassign, and for a member with no character yet, the playable ones they
// could take. A failed lookup leaves the part out; it must not break the page.
func (h *Handler) fillCastRoster(ctx context.Context, cc *campaigns.CampaignContext, userID string, charTypes []int, view *CastView) {
	if len(charTypes) == 0 || userID == "" {
		return
	}
	campaignID := cc.Campaign.ID
	role := cc.VisibilityRole()
	isStaff := cc.MemberRole >= campaigns.RoleScribe && h.memberLister != nil
	// Staff hand characters out from the list instead, so only players get the pick box.
	wantsPick := cc.MemberRole == campaigns.RolePlayer && len(view.Yours) == 0
	if !isStaff && !wantsPick {
		return
	}
	onRoster, err := h.service.ListRoster(ctx, campaignID, charTypes, role, userID)
	if err != nil {
		slog.Warn("cast page: roster failed", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return
	}
	if isStaff {
		if members, err := h.memberLister.ListMembers(ctx, campaignID); err == nil {
			view.Roster = &ClaimRoster{Characters: onRoster, Members: members, OwnerNames: ownerDisplayNames(members)}
		} else {
			slog.Warn("cast page: member lookup failed", slog.String("campaign_id", campaignID), slog.Any("error", err))
		}
	}
	if wantsPick {
		for _, e := range onRoster {
			if e.Playable && e.OwnerUserID == nil {
				view.Pickable = append(view.Pickable, e)
			}
		}
	}
}

// filterCastByType keeps the cards whose page type is in typeIDs.
func filterCastByType(members []CastMember, typeIDs []int) []CastMember {
	allowed := make(map[int]bool, len(typeIDs))
	for _, id := range typeIDs {
		allowed[id] = true
	}
	out := make([]CastMember, 0, len(members))
	for _, m := range members {
		if allowed[m.Entity.EntityTypeID] {
			out = append(out, m)
		}
	}
	return out
}

// buildYours lists the viewer's own characters, whatever their type: a page
// they claimed is theirs even when its type is not on the party list. A failed
// lookup only leaves the band out.
func (h *Handler) buildYours(ctx context.Context, campaignID, userID string) []CastMember {
	if userID == "" {
		return nil
	}
	mine, err := h.service.ListByOwner(ctx, campaignID, userID)
	if err != nil {
		slog.Warn("cast page: own characters failed", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return nil
	}
	out := make([]CastMember, 0, len(mine))
	for _, e := range mine {
		out = append(out, CastMember{Entity: e, IsViewer: true})
	}
	return h.attachCompanions(ctx, campaignID, int(campaigns.RolePlayer), userID, out)
}

// UpdateCharacterLists adds or removes one page type on the party or NPC list.
// Owner only (the route enforces it); the service checks the type belongs to
// this campaign. Answers with the refreshed page body for the HTMX swap.
//
// Route: POST /campaigns/:id/characters/lists
func (h *Handler) UpdateCharacterLists(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if h.charLists == nil {
		return apperror.NewNotFound("page type lists are not available")
	}
	var req struct {
		List   string `form:"list"`
		Op     string `form:"op"`
		TypeID int    `form:"type_id"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	ctx := c.Request().Context()
	kind := CharacterListKind(req.List)
	label := bandLabel(kind)
	var name, notice string
	var err error
	switch req.Op {
	case "add":
		name, err = h.charLists.Add(ctx, cc.Campaign.ID, kind, req.TypeID)
		notice = label + " now shows " + name + " pages"
	case "remove":
		name, err = h.charLists.Remove(ctx, cc.Campaign.ID, kind, req.TypeID)
		notice = label + " no longer shows " + name + " pages"
	default:
		err = apperror.NewBadRequest("unknown action")
	}
	if err != nil {
		return err
	}
	if !isHTMX(c) {
		return c.Redirect(http.StatusSeeOther, fmt.Sprintf("/campaigns/%s/characters", cc.Campaign.ID))
	}
	view, err := h.buildCastView(c, cc)
	if err != nil {
		return err
	}
	view.Notice = notice
	if req.Op == "add" {
		view.Landed = req.TypeID
	}
	return middleware.Render(c, http.StatusOK, CharactersContent(cc, view))
}

// castRosterPage answers a roster change with the refreshed Characters page
// body, the Players box left open. A non-HTMX post (no script) goes
// back to the page instead.
func (h *Handler) castRosterPage(c *echo.Context, cc *campaigns.CampaignContext, notice string) error {
	if !isHTMX(c) {
		return c.Redirect(http.StatusSeeOther, fmt.Sprintf("/campaigns/%s/characters", cc.Campaign.ID))
	}
	view, err := h.buildCastView(c, cc)
	if err != nil {
		return err
	}
	view.Open = "players"
	view.Notice = notice
	return middleware.Render(c, http.StatusOK, CharactersContent(cc, view))
}

// castClaimedPage answers a claim made from the pick box with the refreshed
// Characters page body and a notice; without script it goes back to the page.
func (h *Handler) castClaimedPage(c *echo.Context, cc *campaigns.CampaignContext, notice string) error {
	if !isHTMX(c) {
		return c.Redirect(http.StatusSeeOther, fmt.Sprintf("/campaigns/%s/characters", cc.Campaign.ID))
	}
	view, err := h.buildCastView(c, cc)
	if err != nil {
		return err
	}
	view.Notice = notice
	return middleware.Render(c, http.StatusOK, CharactersContent(cc, view))
}

// castClaimedPageAlert is castClaimedPage for a result that needs the reader to
// act, shown as a lasting line in the page instead of a toast that fades. It
// always draws the page, since a redirect would lose the sentence.
func (h *Handler) castClaimedPageAlert(c *echo.Context, cc *campaigns.CampaignContext, alert string) error {
	view, err := h.buildCastView(c, cc)
	if err != nil {
		return err
	}
	view.Alert = alert
	return middleware.Render(c, http.StatusOK, CharactersContent(cc, view))
}

// requireRosterAddon hides the roster routes, as if absent, when Player
// Character Claiming is off for the campaign.
func (h *Handler) requireRosterAddon(c *echo.Context, cc *campaigns.CampaignContext) error {
	if !h.isAddonEnabled(c.Request().Context(), cc.Campaign.ID, AddonPlayerCharacterClaiming) {
		return apperror.NewNotFound("player character claiming is not enabled")
	}
	return nil
}

// campaignEntity loads an entity and 404s when it belongs to another campaign.
func (h *Handler) campaignEntity(c *echo.Context, cc *campaigns.CampaignContext, entityID string) (*Entity, error) {
	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return nil, err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return nil, apperror.NewNotFound("entity not found")
	}
	return entity, nil
}

// viewableCampaignEntity is campaignEntity for a caller who must be able to see
// the page: one they cannot see reads as missing, before anything is changed
// or its name is spoken. The visibility role is the promoted one, so a Co-DM
// reaches a Director-only page as they can open it.
func (h *Handler) viewableCampaignEntity(c *echo.Context, cc *campaigns.CampaignContext, entityID string) (*Entity, error) {
	entity, err := h.campaignEntity(c, cc, entityID)
	if err != nil {
		return nil, err
	}
	access, err := h.service.CheckEntityAccess(c.Request().Context(), entity.ID, int(cc.VisibilityRole()), auth.GetUserID(c))
	if err != nil || !access.CanView {
		return nil, apperror.NewNotFound("entity not found")
	}
	return entity, nil
}

// SetCharacterOwner hands a character to a member, or takes it back, from the
// Characters page's Players list. Scribe+ (the route enforces it).
//
// Route: POST /campaigns/:id/characters/owner
func (h *Handler) SetCharacterOwner(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if err := h.requireRosterAddon(c, cc); err != nil {
		return err
	}
	var req struct {
		EntityID    string `form:"entity_id"`
		OwnerUserID string `form:"owner_user_id"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	ctx := c.Request().Context()
	entity, err := h.viewableCampaignEntity(c, cc, req.EntityID)
	if err != nil {
		return err
	}
	if err := h.pageWriteErr(c, entity.ID); err != nil {
		return err
	}
	owner, ownerName, err := h.resolveOwnerMember(ctx, cc.Campaign.ID, &req.OwnerUserID)
	if err != nil {
		return err
	}
	if _, err := h.service.AssignOwner(ctx, entity.ID, owner); err != nil {
		return err
	}

	details := map[string]any{"cleared": true}
	notice := entity.Name + " is unclaimed now, and free to pick."
	if owner != nil {
		details = map[string]any{"new_owner_id": *owner, "new_owner_name": ownerName}
		notice = entity.Name + " is now " + ownerName + "'s."
	}
	h.logAuditWithDetails(c, cc.Campaign.ID, audit.ActionEntityOwnerChanged, entity.ID, entity.Name, details)
	return h.castRosterPage(c, cc, notice)
}

// SetCharacterPlayable puts a character on or takes it off the "Who plays
// whom" list. Scribe+ (the route enforces it).
//
// Route: POST /campaigns/:id/characters/playable
func (h *Handler) SetCharacterPlayable(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if err := h.requireRosterAddon(c, cc); err != nil {
		return err
	}
	var req struct {
		EntityID string `form:"entity_id"`
		Playable string `form:"playable"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	playable := req.Playable == "1"
	if !playable && req.Playable != "0" {
		return apperror.NewBadRequest("playable must be 1 or 0")
	}
	// The service re-checks the campaign; loading first gives the notice a name.
	entity, err := h.viewableCampaignEntity(c, cc, req.EntityID)
	if err != nil {
		return err
	}
	if err := h.pageWriteErr(c, entity.ID); err != nil {
		return err
	}
	if _, err := h.service.SetPlayable(c.Request().Context(), cc.Campaign.ID, entity.ID, playable); err != nil {
		return err
	}
	notice := entity.Name + " is off Free to pick."
	if playable {
		notice = entity.Name + " is free to pick now."
	}
	return h.castRosterPage(c, cc, notice)
}

// finderLimit caps the Players finder's rows; the list is a shortlist to type
// against, not a place to scroll.
const finderLimit = 8

// SearchRosterFinder answers the Players box's finder with result rows. for is
// "free" (adding to Free to pick) or the user id of the member who would
// receive the character. With nothing typed, giving offers only the free
// characters and adding offers none; typing searches every character of the
// party's page types the viewer may see. Scribe+ (the route enforces it).
//
// Route: GET /campaigns/:id/characters/players/search?q=&for=
func (h *Handler) SearchRosterFinder(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if h.charLists == nil {
		return apperror.NewNotFound("page type lists are not available")
	}
	if err := h.requireRosterAddon(c, cc); err != nil {
		return err
	}
	ctx := c.Request().Context()
	campaignID := cc.Campaign.ID
	q := strings.TrimSpace(c.QueryParam("q"))

	// The target is checked against the member list so a hand-typed id cannot
	// aim a Give button at someone outside the campaign.
	give := c.QueryParam("for")
	var ownerNames map[string]string
	if h.memberLister != nil {
		members, err := h.memberLister.ListMembers(ctx, campaignID)
		if err != nil {
			return apperror.NewInternal(err)
		}
		ownerNames = ownerDisplayNames(members)
	}
	if give == "free" {
		give = ""
	} else if _, ok := ownerNames[give]; !ok {
		return apperror.NewBadRequest("for must be free or a member of this campaign")
	}

	f := RosterSearch{Query: q, Limit: finderLimit}
	if give == "" {
		f.SkipListed = true
	} else {
		f.SkipOwnedBy = give
		f.OnlyFree = q == ""
	}
	var hits []rosterHit
	if q != "" || give != "" {
		typeIDs, err := h.charLists.CharacterTypeIDs(ctx, campaignID)
		if err != nil {
			return err
		}
		found, err := h.service.SearchRoster(ctx, campaignID, typeIDs, f, cc.VisibilityRole(), auth.GetUserID(c))
		if err != nil {
			return err
		}
		hits = rosterHits(found, ownerNames)
	}
	return middleware.Render(c, http.StatusOK, rosterFinderResults(campaignID, give, hits, q != ""))
}

// buildCastParty fetches the party for the Players section: the campaign-wide
// claimed set (ListClaimed, visibility-filtered) unioned with the viewer's own
// characters (ListByOwner — unfiltered, so a player always sees their own PC
// even if it was marked private). Owner names are resolved best-effort; the page
// must never fail on a roster lookup.
func (h *Handler) buildCastParty(ctx context.Context, cc *campaigns.CampaignContext, userID string, role int) []CastMember {
	campaignID := cc.Campaign.ID

	// Player display names are for members only: a signed-out visitor (or a
	// non-member viewing a public campaign) sees the characters, not who plays them.
	ownerNames := map[string]string{}
	if h.memberLister != nil && cc.MemberRole >= campaigns.RolePlayer {
		if members, err := h.memberLister.ListMembers(ctx, campaignID); err == nil {
			ownerNames = ownerDisplayNames(members)
		}
	}

	var claimed, mine []Entity
	if c, err := h.service.ListClaimed(ctx, campaignID, role, userID); err == nil {
		claimed = c
	} else {
		slog.Warn("cast page: claimed list failed", slog.String("campaign_id", campaignID), slog.Any("error", err))
	}
	if userID != "" {
		if m, err := h.service.ListByOwner(ctx, campaignID, userID); err == nil {
			mine = m
		}
	}

	return h.attachCompanions(ctx, campaignID, role, userID, assembleCastParty(claimed, mine, ownerNames, userID))
}

// attachCompanions hangs each hero's visible companions under it. A lookup that
// fails leaves the party without chips; the party must never fail on it.
func (h *Handler) attachCompanions(ctx context.Context, campaignID string, role int, userID string, members []CastMember) []CastMember {
	if h.companions == nil || len(members) == 0 {
		return members
	}
	ids := make([]string, len(members))
	for i, m := range members {
		ids[i] = m.Entity.ID
	}
	byHero, err := h.companions.CompanionsOfHeroes(ctx, campaignID, ids, role, userID)
	if err != nil {
		slog.Warn("cast page: companions lookup failed", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return members
	}
	return withCompanionChips(members, byHero)
}

// withCompanionChips is the pure step of attachCompanions.
func withCompanionChips(members []CastMember, byHero map[string][]Entity) []CastMember {
	if len(byHero) == 0 {
		return members
	}
	out := make([]CastMember, len(members))
	copy(out, members)
	for i := range out {
		for _, c := range byHero[out[i].Entity.ID] {
			out[i].Companions = append(out[i].Companions, CastCompanion{ID: c.ID, Name: c.Name})
		}
	}
	return out
}

// companionChipText is the chip's words: "Ash, Tyne’s companion".
func companionChipText(heroName string, c CastCompanion) string {
	return c.Name + ", " + possessive(heroName) + " companion"
}

// unclaimedHeroes lists the playable characters nobody has claimed yet, of
// the Party's types or the NPC list's: marked playable, a character is a hero
// waiting for a player, and the NPC list leaves it out (npcs.PartyCheck). A
// failed lookup leaves them off the page rather than breaking it.
func (h *Handler) unclaimedHeroes(ctx context.Context, cc *campaigns.CampaignContext, userID string, charTypes []int) []CastMember {
	types := append([]int(nil), charTypes...)
	if h.charLists != nil {
		if npc, err := h.charLists.NPCTypeIDs(ctx, cc.Campaign.ID); err == nil {
			for _, id := range npc {
				if !slices.Contains(types, id) {
					types = append(types, id)
				}
			}
		}
	}
	if len(types) == 0 {
		return nil
	}
	list, err := h.service.ListRoster(ctx, cc.Campaign.ID, types, int(cc.VisibilityRole()), userID)
	if err != nil {
		slog.Warn("cast page: unclaimed heroes failed", slog.String("campaign_id", cc.Campaign.ID), slog.Any("error", err))
		return nil
	}
	return unclaimedCast(list)
}

// unclaimedCast keeps the playable pages with no owner.
func unclaimedCast(list []Entity) []CastMember {
	var out []CastMember
	for _, e := range list {
		if e.Playable && e.OwnerUserID == nil {
			out = append(out, CastMember{Entity: e, Unclaimed: true})
		}
	}
	return out
}

// claimTypeID picks the entity type to send a party-less player to: the Player
// Character sub-type when there is one, else the first claimable type, else 0
// (no link). With counts (pages per type the viewer can see), a type with
// pages wins over an empty one, so the link never lands on an empty list
// while the characters to claim sit in another type. Pure so the choice is
// unit-testable.
func claimTypeID(types []EntityType, counts map[int]int) int {
	pick := func(nonEmpty bool) int {
		first := 0
		for i := range types {
			t := &types[i]
			if !isClaimableType(t) || (nonEmpty && counts[t.ID] == 0) {
				continue
			}
			if t.Slug == SlugPlayerCharacter || (t.PresetCategory != nil && *t.PresetCategory == PresetCategoryPlayerCharacter) {
				return t.ID
			}
			if first == 0 {
				first = t.ID
			}
		}
		return first
	}
	if counts != nil {
		if id := pick(true); id != 0 {
			return id
		}
	}
	return pick(false)
}

// claimLinkTypeID is claimTypeID, except that it gives no link when the
// per-type counts show the chosen type holds no page the viewer can see: the
// party is empty here, so any visible page of a claimable type is one nobody
// has claimed, and a link into an empty list would only mislead. Unknown
// counts (nil) keep the link, since an absent answer is not an empty one.
func claimLinkTypeID(types []EntityType, counts map[int]int) int {
	id := claimTypeID(types, counts)
	if id != 0 && counts != nil && counts[id] == 0 {
		return 0
	}
	return id
}

// castEmptyPartyHint is the second line of the empty Party box when there is
// no claim link to offer. Only a viewer who may make a hero is pointed at
// Create hero; the rest are sent to the game master.
func castEmptyPartyHint(view CastView, gm string) string {
	switch {
	case !view.IsMember:
		return "Claimed characters appear here. Players can claim a character from its page."
	case view.CanCreateHero:
		return "Claimed characters appear here. Make one with Create hero, or ask your " + gm + " for one."
	default:
		return "Claimed characters appear here. Ask your " + gm + " for one."
	}
}

// assembleCastParty is the pure assembly step (no IO), split out so the
// ordering/dedup rules are unit-testable: the claimed set unioned with the
// viewer's own characters, de-duplicated by ID and sorted so the viewer's own
// come first (the rest keep input order).
func assembleCastParty(claimed, mine []Entity, ownerNames map[string]string, userID string) []CastMember {
	party := []CastMember{}
	seen := map[string]bool{}
	addParty := func(e Entity) {
		if seen[e.ID] {
			return
		}
		seen[e.ID] = true
		isViewer := userID != "" && e.OwnerUserID != nil && *e.OwnerUserID == userID
		name := ""
		if e.OwnerUserID != nil {
			name = ownerNames[*e.OwnerUserID]
		}
		party = append(party, CastMember{Entity: e, OwnerName: name, IsViewer: isViewer})
	}
	for _, e := range claimed {
		addParty(e)
	}
	for _, e := range mine {
		addParty(e)
	}
	sort.SliceStable(party, func(i, j int) bool {
		return party[i].IsViewer && !party[j].IsViewer
	})
	return party
}

// ClaimEntity assigns the calling user as the owner of an entity. Idempotent
// when the caller already owns it; 409 if claimed by a different player;
// 400 if the entity isn't a character-shaped type. The route is
// Player+ — anyone with campaign access can claim an unclaimed character;
// the type-shape check in the service is what prevents claiming a Location.
//
// Route: POST /campaigns/:id/entities/:eid/claim
func (h *Handler) ClaimEntity(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	userID := auth.GetUserID(c)
	if userID == "" {
		return apperror.NewUnauthorized("authentication required")
	}
	entityID := c.Param("eid")

	// IDOR protection — entity must belong to the URL campaign.
	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}

	// ACL guard: a player may only claim a character they can actually see.
	// The claim button only renders on entities the player can view, but a
	// hand-rolled POST with a known UUID would otherwise let a player claim
	// (and, via the non-visibility-filtered Yours band, learn the
	// name of) a hidden character. Use the real member role, promoted via
	// cc.VisibilityRole() the same way Show does — a Co-DM must be able to
	// claim a dm_only character exactly as they can open its Show page — not
	// the view-as-player preview override.
	access, err := h.service.CheckEntityAccess(c.Request().Context(), entityID, int(cc.VisibilityRole()), userID)
	if err != nil {
		return err
	}
	if !access.CanView {
		return apperror.NewNotFound("entity not found")
	}
	// The page offers no claim on an NPC; a hand-rolled POST gets the same.
	if et, err := h.service.GetEntityTypeByID(c.Request().Context(), entity.EntityTypeID); err == nil && h.isNPCPage(c.Request().Context(), cc.Campaign.ID, entity, et) {
		return apperror.NewBadRequest("this character is an NPC; the game master can mark it playable on the Characters page")
	}

	updated, err := h.service.ClaimEntity(c.Request().Context(), entityID, userID)
	if err != nil {
		return err
	}

	// Distinct, legible audit: the acting user IS the claimant (joined to a
	// display name in the activity feed), so recording the character's real
	// name yields "Alice claimed Tyne" — filterable via the entity.claimed
	// action rather than buried under generic entity.updated.
	h.logAudit(c, cc.Campaign.ID, audit.ActionEntityClaimed, entityID, entity.Name)

	// The Characters page's pick box claims in place: it asks for the page
	// body back so the new card shows without leaving the page.
	if c.FormValue("from") == "characters" {
		return h.castClaimedPage(c, cc, entity.Name+" is yours now.")
	}
	if middleware.IsHTMX(c) {
		// Return the entity show page so the claim button disappears.
		return middleware.HTMXRedirect(c, "/campaigns/"+cc.Campaign.ID+"/entities/"+entityID)
	}
	return c.JSON(http.StatusOK, h.servedReply(c, cc, updated))
}

// assignOwnerRequest is the JSON body for PUT .../owner. owner_user_id may
// be null (clear) or a campaign-member user ID.
type assignOwnerRequest struct {
	OwnerUserID *string `json:"owner_user_id"`
}

// AssignOwner sets or clears entity ownership. Used by Owner/Scribe to
// hand a character to a different player or unassign one. Cross-campaign
// membership is validated here before delegating to the service.
//
// Route: PUT /campaigns/:id/entities/:eid/owner  (Scribe+ role required).
func (h *Handler) AssignOwner(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	entityID := c.Param("eid")

	// IDOR protection — entity must belong to the URL campaign.
	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}

	var req assignOwnerRequest
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request body")
	}

	// Membership validation when assigning (not when clearing). Capture the
	// new owner's display name for a legible audit entry.
	var newOwnerName string
	req.OwnerUserID, newOwnerName, err = h.resolveOwnerMember(c.Request().Context(), cc.Campaign.ID, req.OwnerUserID)
	if err != nil {
		return err
	}

	updated, err := h.service.AssignOwner(c.Request().Context(), entityID, req.OwnerUserID)
	if err != nil {
		return err
	}

	// Record who the character was reassigned to (or cleared) under a distinct,
	// filterable action — the new owner lives in Details for the activity feed
	// and API consumers.
	details := map[string]any{}
	if req.OwnerUserID != nil {
		details["new_owner_id"] = *req.OwnerUserID
		details["new_owner_name"] = newOwnerName
	} else {
		details["cleared"] = true
	}
	h.logAuditWithDetails(c, cc.Campaign.ID, audit.ActionEntityOwnerChanged, entityID, entity.Name, details)

	return c.JSON(http.StatusOK, h.servedReply(c, cc, updated))
}

// resolveOwnerMember validates a requested owner against the campaign's
// members. An empty or nil id means "unassign" and comes back nil; otherwise
// the id must be a member, and the member's display name is returned for
// audit and notice text.
func (h *Handler) resolveOwnerMember(ctx context.Context, campaignID string, owner *string) (*string, string, error) {
	if owner == nil || *owner == "" {
		return nil, "", nil
	}
	if h.memberLister == nil {
		return nil, "", apperror.NewInternal(fmt.Errorf("member lister not configured"))
	}
	members, err := h.memberLister.ListMembers(ctx, campaignID)
	if err != nil {
		return nil, "", apperror.NewInternal(err)
	}
	for _, m := range members {
		if m.UserID == *owner {
			return owner, m.DisplayName, nil
		}
	}
	return nil, "", apperror.NewBadRequest("owner_user_id is not a member of this campaign")
}

// assignMapRequest is the JSON body for PUT .../map. map_id may be null
// (unassign) or a UUID of a map in the same campaign as the entity.
type assignMapRequest struct {
	MapID *string `json:"map_id"`
}

// AssignMap sets or clears the entity's assigned map. Drives the
// per-entity Map Editor block — Scribe+ DMs use this to point an entity
// (typically a Location) at one of the campaign's maps.
//
// Cross-campaign integrity is enforced inside the service via the
// MapCampaignVerifier (the FK alone catches non-existence but not
// wrong-campaign — that would silently succeed).
//
// Route: PUT /campaigns/:id/entities/:eid/map  (Scribe+ role required).
func (h *Handler) AssignMap(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	entityID := c.Param("eid")

	// IDOR protection — entity must belong to the URL campaign.
	entity, err := h.service.GetByID(c.Request().Context(), entityID)
	if err != nil {
		return err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}

	var req assignMapRequest
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request body")
	}
	// Treat empty string as unassign — caller convenience.
	if req.MapID != nil && *req.MapID == "" {
		req.MapID = nil
	}

	updated, err := h.service.AssignMap(c.Request().Context(), entityID, req.MapID)
	if err != nil {
		return err
	}

	h.logAudit(c, cc.Campaign.ID, audit.ActionEntityUpdated, entityID, "map assigned")
	return c.JSON(http.StatusOK, h.servedReply(c, cc, updated))
}

// requirePlayerCanView keeps a write to pages the writer can still open: a
// GM can hide a claimed character from its player, and the claim alone must
// not outlive that. A Scribe sees what players see, so the same holds for
// them, and they must also be allowed to edit the page.
func (h *Handler) requirePlayerCanView(c *echo.Context, cc *campaigns.CampaignContext, entity *Entity) error {
	if cc.CanAuthorDmOnly() {
		return nil
	}
	access, err := h.service.CheckEntityAccess(c.Request().Context(), entity.ID, int(cc.VisibilityRole()), auth.GetUserID(c))
	if err != nil || !access.CanView {
		return apperror.NewNotFound("entity not found")
	}
	if cc.MemberRole >= campaigns.RoleScribe && !access.CanEdit {
		return apperror.NewForbidden("you can't edit this page")
	}
	return nil
}

// SetSidebarOrderAPI sets how one sidebar container orders its rows: a
// category's top level, a folder, or a page with pages under it.
// PUT /campaigns/:id/sidebar-order
func (h *Handler) SetSidebarOrderAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var req struct {
		Kind string `json:"kind"`
		ID   string `json:"id"`
		Mode string `json:"mode"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if req.Kind == OrderContainerPage {
		if err := h.pageWriteErr(c, req.ID); err != nil {
			return err
		}
	}
	if err := h.folders.SetChildOrder(c.Request().Context(), cc.Campaign.ID, req.Kind, req.ID, req.Mode); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// SetSidebarPinAPI pins a page so it leads its list in the sidebar, or unpins
// it. The service refuses anyone below the Director team; the route lets
// every member reach it so that answer is one place.
// PUT /campaigns/:id/sidebar-pins
func (h *Handler) SetSidebarPinAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if h.folders == nil {
		return apperror.NewNotFound("pins are not available")
	}
	var req struct {
		EntityID string `json:"entity_id"`
		Pinned   bool   `json:"pinned"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if err := h.folders.SetSidebarPin(c.Request().Context(), cc.Campaign.ID, req.EntityID, auth.GetUserID(c), cc.CanAuthorDmOnly(), req.Pinned); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// MoveSidebarRowAPI puts a page or folder just before or after a sibling,
// for a list ordered by hand. Naming the neighbour rather than an index
// keeps the move right when the mover cannot see every sibling.
// PUT /campaigns/:id/sidebar-order/move
func (h *Handler) MoveSidebarRowAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var req struct {
		Kind   string `json:"kind"`
		ID     string `json:"id"`
		NextTo string `json:"next_to"`
		After  bool   `json:"after"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if req.Kind == OrderContainerPage {
		if err := h.pageWriteErr(c, req.ID); err != nil {
			return err
		}
		if err := h.pageViewErr(c, req.NextTo); err != nil {
			return err
		}
	}
	if err := h.folders.MoveNextTo(c.Request().Context(), cc.Campaign.ID, req.Kind, req.ID, req.NextTo, req.After); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// MakeFullPageAPI brings a shop good into lists, search and links by clearing
// its mark. Director only; asking again for a page that is already full is a
// no-op, so a second press never errors.
//
// Route: POST /campaigns/:id/entities/:eid/full-page
func (h *Handler) MakeFullPageAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	entity, err := h.campaignEntity(c, cc, c.Param("eid"))
	if err != nil {
		return err
	}
	if !entity.ShopGood {
		return c.JSON(http.StatusOK, map[string]bool{"shopGood": false})
	}
	if err := h.service.SetShopGood(c.Request().Context(), cc.Campaign.ID, entity.ID, false); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]bool{"shopGood": false})
}
