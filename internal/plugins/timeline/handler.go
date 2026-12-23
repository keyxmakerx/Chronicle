package timeline

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/audit"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// Handler processes HTTP requests for the timeline plugin.
type Handler struct {
	svc          TimelineService
	memberLister campaigns.MemberLister
	auditSvc     audit.AuditService
}

// NewHandler creates a new timeline Handler.
func NewHandler(svc TimelineService) *Handler {
	return &Handler{svc: svc}
}

// SetMemberLister injects the campaign member lister for visibility settings.
func (h *Handler) SetMemberLister(ml campaigns.MemberLister) {
	h.memberLister = ml
}

// SetAuditService wires the audit-log emitter for timeline mutations.
// Called after all plugins are constructed (matches entities pattern).
func (h *Handler) SetAuditService(svc audit.AuditService) {
	h.auditSvc = svc
}

// logTimelineAudit fires a fire-and-forget audit entry. Errors are
// slog-logged and never block the primary operation.
func (h *Handler) logTimelineAudit(c *echo.Context, campaignID, action, entityType, entityID, entityName string, details map[string]any) {
	if h.auditSvc == nil {
		return
	}
	userID := auth.GetUserID(c)
	if err := h.auditSvc.Log(c.Request().Context(), &audit.AuditEntry{
		CampaignID: campaignID,
		UserID:     userID,
		Action:     action,
		EntityType: entityType,
		EntityID:   entityID,
		EntityName: entityName,
		Details:    details,
	}); err != nil {
		slog.Warn("timeline audit log failed",
			slog.String("action", action),
			slog.String("entity_id", entityID),
			slog.Any("error", err),
		)
	}
}

// requireTimelineInCampaign fetches a timeline by ID and verifies it belongs
// to the given campaign. Returns 404 if not found or mismatched, preventing
// cross-campaign IDOR attacks.
func (h *Handler) requireTimelineInCampaign(c *echo.Context, timelineID, campaignID string) (*Timeline, error) {
	return middleware.RequireInCampaign(c.Request().Context(), h.svc.GetTimeline, timelineID, campaignID, "timeline")
}

// requireTimelineForViewer is requireTimelineInCampaign for a route open to a
// Scribe: the timeline must also be one this caller's reads show them, and one
// hidden from them answers as missing. The role is the visibility role, so an
// owner or Co-DM passes.
func (h *Handler) requireTimelineForViewer(c *echo.Context, cc *campaigns.CampaignContext, timelineID string) (*Timeline, error) {
	return h.svc.GetTimelineForViewer(c.Request().Context(), timelineID, cc.Campaign.ID, writerViewer(c, cc))
}

// writerViewer is the caller as a writer: the site admin counts as an owner,
// matching canAuthorDmOnly on these routes.
func writerViewer(c *echo.Context, cc *campaigns.CampaignContext) permissions.Viewer {
	role := cc.VisibilityRole()
	if cc.IsSiteAdmin && role < int(campaigns.RoleOwner) {
		role = int(campaigns.RoleOwner)
	}
	return permissions.RequestViewer(role, auth.GetUserID(c))
}

// effectiveRole returns the role to use for content filtering. The
// view-as-player branch MUST win over the promotion below: an Owner
// previewing the player experience needs the actual player view, not a
// promoted-for-visibility role. It reads the toggle itself, because the
// layout's copy of the flag is only set while rendering, after the data
// has loaded.
//
// Outside preview mode, a DM-granted co-DM is promoted to Owner for
// visibility via cc.VisibilityRole(), the same promotion every entity path
// applies, so a co-DM sees dm_only timeline events too.
func effectiveRole(c *echo.Context, cc *campaigns.CampaignContext) int {
	if campaigns.ViewingAsPlayer(c, cc) {
		return int(campaigns.RolePlayer)
	}
	return cc.VisibilityRole()
}

// Index lists all timelines for a campaign.
// GET /campaigns/:id/timelines
func (h *Handler) Index(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	role := effectiveRole(c, cc)
	userID := auth.GetUserID(c)

	timelines, err := h.svc.ListTimelines(ctx, cc.Campaign.ID, permissions.RequestViewer(role, userID))
	if err != nil {
		return err
	}

	data := TimelineListData{
		CampaignID: cc.Campaign.ID,
		Timelines:  timelines,
		IsOwner:    cc.MemberRole >= campaigns.RoleOwner,
		IsScribe:   cc.MemberRole >= campaigns.RoleScribe,
		CSRFToken:  middleware.GetCSRFToken(c),
	}

	if middleware.IsHTMX(c) {
		return middleware.Render(c, http.StatusOK, TimelineListFragment(cc, data))
	}
	return middleware.Render(c, http.StatusOK, TimelineListPage(cc, data))
}

// Show renders a single timeline with its events.
// GET /campaigns/:id/timelines/:tid
func (h *Handler) Show(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	timelineID := c.Param("tid")
	role := effectiveRole(c, cc)
	userID := auth.GetUserID(c)

	// This is a public route reachable by an anonymous viewer, so the
	// timeline's own visibility must be checked via GetTimelineForViewer,
	// not just requireTimelineInCampaign's campaign-scope check. A viewer
	// who may not see it gets the same NotFound as one that doesn't exist.
	t, err := h.svc.GetTimelineForViewer(ctx, timelineID, cc.Campaign.ID, permissions.RequestViewer(role, userID))
	if err != nil {
		return err
	}

	events, err := h.svc.ListTimelineEvents(ctx, timelineID, cc.Campaign.ID, permissions.RequestViewer(role, userID))
	if err != nil {
		return err
	}

	groups, err := h.svc.ListEntityGroups(ctx, timelineID, cc.Campaign.ID, permissions.RequestViewer(role, userID))
	if err != nil {
		return err
	}

	// Load campaign members for visibility settings (Owner only).
	var members []MemberRef
	if cc.MemberRole >= campaigns.RoleOwner && h.memberLister != nil {
		if ms, err := h.memberLister.ListMembers(ctx, cc.Campaign.ID); err == nil {
			for _, m := range ms {
				members = append(members, MemberRef{
					UserID:   m.UserID,
					Username: m.DisplayName,
					Role:     m.Role.String(),
				})
			}
		}
	}

	connections, err := h.svc.ListConnections(ctx, timelineID, events)
	if err != nil {
		return err
	}

	data := TimelineViewData{
		CampaignID:   cc.Campaign.ID,
		Timeline:     t,
		Events:       events,
		EntityGroups: groups,
		Connections:  connections,
		IsOwner:      cc.MemberRole >= campaigns.RoleOwner,
		IsScribe:     cc.MemberRole >= campaigns.RoleScribe,
		CSRFToken:    middleware.GetCSRFToken(c),
		Members:      members,
	}

	if middleware.IsHTMX(c) {
		return middleware.Render(c, http.StatusOK, TimelineShowFragment(cc, data))
	}
	return middleware.Render(c, http.StatusOK, TimelineShowPage(cc, data))
}

// CreateForm handles timeline creation from a form POST.
// POST /campaigns/:id/timelines
func (h *Handler) CreateForm(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	userID := auth.GetUserID(c)

	name := c.FormValue("name")

	// Validate field lengths.
	if err := apperror.ValidateRequired("name", name); err != nil {
		return err
	}
	if err := apperror.ValidateStringLength("name", name, apperror.MaxNameLength); err != nil {
		return err
	}

	calendarID := c.FormValue("calendar_id")
	var calPtr *string
	if calendarID != "" {
		calPtr = &calendarID
	}
	desc := c.FormValue("description")
	var descPtr *string
	if desc != "" {
		descPtr = &desc
	}

	color := c.FormValue("color")
	icon := c.FormValue("icon")
	visibility := c.FormValue("visibility")

	t, err := h.svc.CreateTimeline(ctx, cc.Campaign.ID, CreateTimelineInput{
		CampaignID:  cc.Campaign.ID,
		CalendarID:  calPtr,
		Name:        name,
		Description: descPtr,
		Color:       color,
		Icon:        icon,
		Visibility:  visibility,
		ZoomDefault: ZoomYear,
		CreatedBy:   userID,
	})
	if err != nil {
		return err
	}
	h.logTimelineAudit(c, cc.Campaign.ID, audit.ActionTimelineCreated, "timeline", t.ID, t.Name,
		map[string]any{"visibility": visibility})

	return c.Redirect(http.StatusSeeOther,
		fmt.Sprintf("/campaigns/%s/timelines/%s", cc.Campaign.ID, t.ID))
}

// UpdateAPI updates timeline settings.
// PUT /campaigns/:id/timelines/:tid
func (h *Handler) UpdateAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	timelineID := c.Param("tid")

	if _, err := h.requireTimelineInCampaign(c, timelineID, cc.Campaign.ID); err != nil {
		return err
	}

	// Partial update: absent preserves, explicit null clears, a present
	// value replaces (ADR-054). visibility_rules and description_html are
	// deliberately NOT members here: PUT .../visibility owns visibility_rules,
	// and no route writes description_html for a timeline.
	var req struct {
		Name        string              `json:"name"`
		Description patch.Field[string] `json:"description"`
		Color       patch.Field[string] `json:"color"`
		Icon        patch.Field[string] `json:"icon"`
		Visibility  patch.Field[string] `json:"visibility"`
		ZoomDefault patch.Field[string] `json:"zoom_default"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}

	if err := h.svc.UpdateTimeline(ctx, timelineID, UpdateTimelineInput{
		Name:        req.Name,
		Description: req.Description,
		Color:       req.Color,
		Icon:        req.Icon,
		Visibility:  req.Visibility,
		ZoomDefault: req.ZoomDefault,
	}); err != nil {
		return err
	}
	h.logTimelineAudit(c, cc.Campaign.ID, audit.ActionTimelineUpdated, "timeline", timelineID, req.Name,
		map[string]any{"visibility": req.Visibility})
	return nil
}

// DeleteAPI deletes a timeline and all associated data.
// DELETE /campaigns/:id/timelines/:tid
func (h *Handler) DeleteAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	timelineID := c.Param("tid")

	tl, err := h.requireTimelineInCampaign(c, timelineID, cc.Campaign.ID)
	if err != nil {
		return err
	}

	if err := h.svc.DeleteTimeline(ctx, timelineID); err != nil {
		return err
	}
	h.logTimelineAudit(c, cc.Campaign.ID, audit.ActionTimelineDeleted, "timeline", timelineID, tl.Name, nil)
	return c.NoContent(http.StatusOK)
}

// LinkEventAPI links a calendar event to a timeline.
// POST /campaigns/:id/timelines/:tid/events
func (h *Handler) LinkEventAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	timelineID := c.Param("tid")

	if _, err := h.requireTimelineForViewer(c, cc, timelineID); err != nil {
		return err
	}

	var req struct {
		EventID       string  `json:"event_id"`
		Label         *string `json:"label"`
		ColorOverride *string `json:"color_override"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}

	if err := h.svc.RequireVisibleTargets(ctx, timelineID, cc.Campaign.ID, writerViewer(c, cc), WriteTargets{LinkEventID: req.EventID}); err != nil {
		return err
	}
	link, err := h.svc.LinkEvent(ctx, timelineID, req.EventID, LinkEventInput{
		Label:         req.Label,
		ColorOverride: req.ColorOverride,
	})
	if err != nil {
		return err
	}
	h.logTimelineAudit(c, cc.Campaign.ID, audit.ActionTimelineEventLinked, "timeline_event_link", req.EventID, "",
		map[string]any{"timeline_id": timelineID})
	return c.JSON(http.StatusCreated, link)
}

// UnlinkEventAPI removes a calendar event from a timeline.
// DELETE /campaigns/:id/timelines/:tid/events/:eid
func (h *Handler) UnlinkEventAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	timelineID := c.Param("tid")
	eventID := c.Param("eid")

	if _, err := h.requireTimelineForViewer(c, cc, timelineID); err != nil {
		return err
	}

	if err := h.svc.RequireVisibleTargets(ctx, timelineID, cc.Campaign.ID, writerViewer(c, cc),
		WriteTargets{UnlinkEventID: eventID}); err != nil {
		return err
	}
	if err := h.svc.UnlinkEvent(ctx, timelineID, eventID); err != nil {
		return err
	}
	h.logTimelineAudit(c, cc.Campaign.ID, audit.ActionTimelineEventUnlinked, "timeline_event_link", eventID, "",
		map[string]any{"timeline_id": timelineID})
	return c.NoContent(http.StatusOK)
}

// --- Standalone Event Handlers ---

// CreateStandaloneEventAPI creates a new standalone event on a timeline.
// POST /campaigns/:id/timelines/:tid/standalone-events
func (h *Handler) CreateStandaloneEventAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	timelineID := c.Param("tid")
	userID := auth.GetUserID(c)

	if _, err := h.requireTimelineForViewer(c, cc, timelineID); err != nil {
		return err
	}

	var req struct {
		Name            string  `json:"name"`
		Description     *string `json:"description"`
		DescriptionHTML *string `json:"description_html"`
		EntityID        *string `json:"entity_id"`
		Year            int     `json:"year"`
		Month           int     `json:"month"`
		Day             int     `json:"day"`
		StartHour       *int    `json:"start_hour"`
		StartMinute     *int    `json:"start_minute"`
		EndYear         *int    `json:"end_year"`
		EndMonth        *int    `json:"end_month"`
		EndDay          *int    `json:"end_day"`
		EndHour         *int    `json:"end_hour"`
		EndMinute       *int    `json:"end_minute"`
		IsRecurring     bool    `json:"is_recurring"`
		RecurrenceType  *string `json:"recurrence_type"`
		Category        *string `json:"category"`
		Visibility      string  `json:"visibility"`
		Label           *string `json:"label"`
		Color           *string `json:"color"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}

	// Only a caller who can author dm_only content (Owner or a co-DM grant)
	// may create a dm_only event; anyone else defaults to 'everyone'.
	visibility := req.Visibility
	if visibility == "dm_only" && !cc.CanAuthorDmOnly() && !cc.IsSiteAdmin {
		visibility = "everyone"
	}

	e, err := h.svc.CreateStandaloneEvent(ctx, timelineID, CreateTimelineEventInput{
		Name:            req.Name,
		Description:     req.Description,
		DescriptionHTML: req.DescriptionHTML,
		EntityID:        req.EntityID,
		Year:            req.Year,
		Month:           req.Month,
		Day:             req.Day,
		StartHour:       req.StartHour,
		StartMinute:     req.StartMinute,
		EndYear:         req.EndYear,
		EndMonth:        req.EndMonth,
		EndDay:          req.EndDay,
		EndHour:         req.EndHour,
		EndMinute:       req.EndMinute,
		IsRecurring:     req.IsRecurring,
		RecurrenceType:  req.RecurrenceType,
		Category:        req.Category,
		Visibility:      visibility,
		Label:           req.Label,
		Color:           req.Color,
		CreatedBy:       userID,
	})
	if err != nil {
		return err
	}
	h.logTimelineAudit(c, cc.Campaign.ID, audit.ActionTimelineStandaloneEventCreated, "timeline_standalone_event", e.ID, e.Name,
		map[string]any{"timeline_id": timelineID, "year": req.Year, "month": req.Month, "day": req.Day, "visibility": visibility})
	return c.JSON(http.StatusCreated, e)
}

// UpdateStandaloneEventAPI modifies a standalone event.
// PUT /campaigns/:id/timelines/:tid/standalone-events/:eid
func (h *Handler) UpdateStandaloneEventAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	timelineID := c.Param("tid")
	eventID := c.Param("eid")

	if _, err := h.requireTimelineForViewer(c, cc, timelineID); err != nil {
		return err
	}

	// Partial update: absent preserves, explicit null clears, a present
	// value replaces. visibility_rules is deliberately NOT a member here:
	// PUT .../standalone-events/:eid/visibility owns it.
	var req struct {
		Name            patch.Field[string] `json:"name"`
		Description     patch.Field[string] `json:"description"`
		DescriptionHTML patch.Field[string] `json:"description_html"`
		EntityID        patch.Field[string] `json:"entity_id"`
		Year            patch.Field[int]    `json:"year"`
		Month           patch.Field[int]    `json:"month"`
		Day             patch.Field[int]    `json:"day"`
		StartHour       patch.Field[int]    `json:"start_hour"`
		StartMinute     patch.Field[int]    `json:"start_minute"`
		EndYear         patch.Field[int]    `json:"end_year"`
		EndMonth        patch.Field[int]    `json:"end_month"`
		EndDay          patch.Field[int]    `json:"end_day"`
		EndHour         patch.Field[int]    `json:"end_hour"`
		EndMinute       patch.Field[int]    `json:"end_minute"`
		IsRecurring     patch.Field[bool]   `json:"is_recurring"`
		RecurrenceType  patch.Field[string] `json:"recurrence_type"`
		Category        patch.Field[string] `json:"category"`
		Visibility      patch.Field[string] `json:"visibility"`
		Label           patch.Field[string] `json:"label"`
		Color           patch.Field[string] `json:"color"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}

	// Only a caller who can author dm_only content (Owner or a co-DM grant)
	// may set dm_only visibility; anyone else defaults to 'everyone'. The
	// downgrade only applies to a visibility the caller actually SENT — an
	// absent visibility is not an attempt to set dm_only.
	canAuthorDmOnly := cc.CanAuthorDmOnly() || cc.IsSiteAdmin
	visibility := req.Visibility
	if v, ok := req.Visibility.Get(); ok && v == "dm_only" && !canAuthorDmOnly {
		visibility = patch.Of("everyone")
	}

	if err := h.svc.UpdateStandaloneEvent(ctx, timelineID, eventID, UpdateTimelineEventInput{
		Name:            req.Name,
		Description:     req.Description,
		DescriptionHTML: req.DescriptionHTML,
		EntityID:        req.EntityID,
		Year:            req.Year,
		Month:           req.Month,
		Day:             req.Day,
		StartHour:       req.StartHour,
		StartMinute:     req.StartMinute,
		EndYear:         req.EndYear,
		EndMonth:        req.EndMonth,
		EndDay:          req.EndDay,
		EndHour:         req.EndHour,
		EndMinute:       req.EndMinute,
		IsRecurring:     req.IsRecurring,
		RecurrenceType:  req.RecurrenceType,
		Category:        req.Category,
		Visibility:      visibility,
		Label:           req.Label,
		Color:           req.Color,
	}, writerViewer(c, cc)); err != nil {
		return err
	}
	// The audit payload records what the request CARRIED; an absent key logs
	// its zero, which is honest — nothing was asked of that field.
	h.logTimelineAudit(c, cc.Campaign.ID, audit.ActionTimelineStandaloneEventUpdated, "timeline_standalone_event", eventID, req.Name.Val(""),
		map[string]any{"timeline_id": timelineID, "year": req.Year.Val(0), "month": req.Month.Val(0), "day": req.Day.Val(0), "visibility": visibility.Val("")})
	return c.NoContent(http.StatusOK)
}

// DeleteStandaloneEventAPI removes a standalone event from a timeline.
// DELETE /campaigns/:id/timelines/:tid/standalone-events/:eid
func (h *Handler) DeleteStandaloneEventAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	timelineID := c.Param("tid")
	eventID := c.Param("eid")

	if _, err := h.requireTimelineForViewer(c, cc, timelineID); err != nil {
		return err
	}

	if err := h.svc.DeleteStandaloneEvent(ctx, timelineID, eventID, writerViewer(c, cc)); err != nil {
		return err
	}
	h.logTimelineAudit(c, cc.Campaign.ID, audit.ActionTimelineStandaloneEventDeleted, "timeline_standalone_event", eventID, "",
		map[string]any{"timeline_id": timelineID})
	return c.NoContent(http.StatusOK)
}

// TimelineDataAPI returns a timeline's JSON for the River page
// (timeline_river.js) and the D3 chart (timeline_viz.js).
// GET /campaigns/:id/timelines/:tid/data
func (h *Handler) TimelineDataAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	timelineID := c.Param("tid")
	role := effectiveRole(c, cc)
	userID := auth.GetUserID(c)

	// Public JSON data endpoint both timeline widgets read, reachable
	// without an account on a public campaign; must check visibility here
	// too, same as Show.
	t, err := h.svc.GetTimelineForViewer(ctx, timelineID, cc.Campaign.ID, permissions.RequestViewer(role, userID))
	if err != nil {
		return err
	}

	events, err := h.svc.ListTimelineEvents(ctx, timelineID, cc.Campaign.ID, permissions.RequestViewer(role, userID))
	if err != nil {
		return err
	}

	groups, err := h.svc.ListEntityGroups(ctx, timelineID, cc.Campaign.ID, permissions.RequestViewer(role, userID))
	if err != nil {
		return err
	}

	// Fetch calendar eras for visualization background bands. Eras are
	// Owner-only calendar structure (ListCalendarEras' doc comment), so an
	// anonymous or Player role on this public endpoint correctly resolves to
	// none.
	var eras []CalendarEra
	if t.HasCalendar() && t.CalendarID != nil {
		eras, _ = h.svc.ListCalendarEras(ctx, cc.Campaign.ID, *t.CalendarID, role)
	}

	connections, err := h.svc.ListConnections(ctx, timelineID, events)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]any{
		"timeline":    t,
		"events":      events,
		"groups":      groups,
		"eras":        eras,
		"connections": connections,
	})
}

// ListAvailableEventsAPI returns calendar events not yet linked to a timeline.
// GET /campaigns/:id/timelines/:tid/available-events
func (h *Handler) ListAvailableEventsAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	timelineID := c.Param("tid")
	role := cc.VisibilityRole()

	if _, err := h.requireTimelineForViewer(c, cc, timelineID); err != nil {
		return err
	}

	events, err := h.svc.ListAvailableEvents(ctx, timelineID, role)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, events)
}

// LinkAllEventsAPI links all available calendar events to a timeline at once.
// POST /campaigns/:id/timelines/:tid/events/all
func (h *Handler) LinkAllEventsAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	timelineID := c.Param("tid")
	role := cc.VisibilityRole()

	if _, err := h.requireTimelineForViewer(c, cc, timelineID); err != nil {
		return err
	}

	count, err := h.svc.LinkAllEvents(ctx, timelineID, role)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]int{"linked": count})
}

// ListCalendarsAPI returns available calendars for the create timeline form.
// GET /campaigns/:id/timelines/calendars
func (h *Handler) ListCalendarsAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()

	calendars, err := h.svc.ListCalendars(ctx, cc.Campaign.ID)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, calendars)
}

// CreateEntityGroupAPI creates a new entity group for swim-lane organization.
// POST /campaigns/:id/timelines/:tid/groups
func (h *Handler) CreateEntityGroupAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	timelineID := c.Param("tid")

	if _, err := h.requireTimelineInCampaign(c, timelineID, cc.Campaign.ID); err != nil {
		return err
	}

	var req struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}

	g, err := h.svc.CreateEntityGroup(c.Request().Context(), timelineID, CreateEntityGroupInput{
		Name:  req.Name,
		Color: req.Color,
	})
	if err != nil {
		return err
	}
	h.logTimelineAudit(c, cc.Campaign.ID, audit.ActionTimelineEntityGroupCreated, "timeline_entity_group",
		fmt.Sprintf("%d", g.ID), g.Name, map[string]any{"timeline_id": timelineID})
	return c.JSON(http.StatusCreated, g)
}

// UpdateEntityGroupAPI modifies an existing entity group.
// PUT /campaigns/:id/timelines/:tid/groups/:gid
func (h *Handler) UpdateEntityGroupAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	timelineID := c.Param("tid")
	groupID, err := parseIntParam(c, "gid")
	if err != nil {
		return err
	}

	if _, err := h.requireTimelineInCampaign(c, timelineID, cc.Campaign.ID); err != nil {
		return err
	}

	var req UpdateEntityGroupInput
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}

	if err := h.svc.UpdateEntityGroup(c.Request().Context(), timelineID, groupID, req); err != nil {
		return err
	}
	name, _ := req.Name.Get()
	h.logTimelineAudit(c, cc.Campaign.ID, audit.ActionTimelineEntityGroupUpdated, "timeline_entity_group",
		fmt.Sprintf("%d", groupID), name, map[string]any{"timeline_id": timelineID})
	return nil
}

// DeleteEntityGroupAPI removes an entity group and all its members.
// DELETE /campaigns/:id/timelines/:tid/groups/:gid
func (h *Handler) DeleteEntityGroupAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	timelineID := c.Param("tid")
	groupID, err := parseIntParam(c, "gid")
	if err != nil {
		return err
	}

	if _, err := h.requireTimelineInCampaign(c, timelineID, cc.Campaign.ID); err != nil {
		return err
	}

	if err := h.svc.DeleteEntityGroup(c.Request().Context(), timelineID, groupID); err != nil {
		return err
	}
	h.logTimelineAudit(c, cc.Campaign.ID, audit.ActionTimelineEntityGroupDeleted, "timeline_entity_group",
		fmt.Sprintf("%d", groupID), "", map[string]any{"timeline_id": timelineID})
	return c.NoContent(http.StatusOK)
}

// AddGroupMemberAPI adds an entity to an entity group.
// POST /campaigns/:id/timelines/:tid/groups/:gid/members
func (h *Handler) AddGroupMemberAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	timelineID := c.Param("tid")
	groupID, err := parseIntParam(c, "gid")
	if err != nil {
		return err
	}

	if _, err := h.requireTimelineInCampaign(c, timelineID, cc.Campaign.ID); err != nil {
		return err
	}

	var req struct {
		EntityID string `json:"entity_id"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if req.EntityID == "" {
		return apperror.NewBadRequest("entity_id is required")
	}

	if err := h.svc.AddGroupMember(c.Request().Context(), timelineID, groupID, req.EntityID); err != nil {
		return err
	}
	h.logTimelineAudit(c, cc.Campaign.ID, audit.ActionTimelineEntityGroupMemberAdded, "timeline_entity_group",
		fmt.Sprintf("%d", groupID), "", map[string]any{"timeline_id": timelineID, "entity_id": req.EntityID})
	return c.NoContent(http.StatusCreated)
}

// RemoveGroupMemberAPI removes an entity from an entity group.
// DELETE /campaigns/:id/timelines/:tid/groups/:gid/members/:eid
func (h *Handler) RemoveGroupMemberAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	timelineID := c.Param("tid")
	groupID, err := parseIntParam(c, "gid")
	if err != nil {
		return err
	}
	entityID := c.Param("eid")

	if _, err := h.requireTimelineInCampaign(c, timelineID, cc.Campaign.ID); err != nil {
		return err
	}

	if err := h.svc.RemoveGroupMember(c.Request().Context(), timelineID, groupID, entityID); err != nil {
		return err
	}
	h.logTimelineAudit(c, cc.Campaign.ID, audit.ActionTimelineEntityGroupMemberRemoved, "timeline_entity_group",
		fmt.Sprintf("%d", groupID), "", map[string]any{"timeline_id": timelineID, "entity_id": entityID})
	return c.NoContent(http.StatusOK)
}

// ListEntityGroupsAPI returns all entity groups for a timeline.
// GET /campaigns/:id/timelines/:tid/groups
func (h *Handler) ListEntityGroupsAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	timelineID := c.Param("tid")

	if _, err := h.requireTimelineInCampaign(c, timelineID, cc.Campaign.ID); err != nil {
		return err
	}

	// This is the Owner-only group-manager API (routes.go requires RoleOwner),
	// not a content-viewing surface: it must show the real data even while
	// the Owner is previewing as a player elsewhere, so it uses cc.MemberRole
	// directly rather than effectiveRole's view-as-player override.
	userID := auth.GetUserID(c)
	groups, err := h.svc.ListEntityGroups(c.Request().Context(), timelineID, cc.Campaign.ID, permissions.RequestViewer(int(cc.MemberRole), userID))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, groups)
}

// UpdateTimelineVisibilityAPI updates timeline visibility and per-user rules.
// PUT /campaigns/:id/timelines/:tid/visibility
func (h *Handler) UpdateTimelineVisibilityAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	timelineID := c.Param("tid")

	t, err := h.requireTimelineInCampaign(c, timelineID, cc.Campaign.ID)
	if err != nil {
		return err
	}

	var req struct {
		Visibility      string  `json:"visibility"`
		VisibilityRules *string `json:"visibility_rules"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}

	// `t` was read fresh at the top of this request, so echoing it back via
	// patch.Of/patch.FromPtr is safe (not a stale snapshot bound elsewhere).
	if err := h.svc.UpdateTimeline(ctx, timelineID, UpdateTimelineInput{
		Name:            t.Name,
		Description:     patch.FromPtr(t.Description),
		DescriptionHTML: patch.FromPtr(t.DescriptionHTML),
		Color:           patch.Of(t.Color),
		Icon:            patch.Of(t.Icon),
		Visibility:      patch.Of(req.Visibility),
		VisibilityRules: patch.FromPtr(req.VisibilityRules),
		ZoomDefault:     patch.Of(t.ZoomDefault),
	}); err != nil {
		return err
	}
	h.logTimelineAudit(c, cc.Campaign.ID, audit.ActionTimelineVisibilityChanged, "timeline", timelineID, t.Name,
		map[string]any{"old_visibility": t.Visibility, "new_visibility": req.Visibility})
	return nil
}

// UpdateEventVisibilityAPI updates per-event visibility on a timeline event link.
// PUT /campaigns/:id/timelines/:tid/events/:eid/visibility
func (h *Handler) UpdateEventVisibilityAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	timelineID := c.Param("tid")
	eventID := c.Param("eid")

	if _, err := h.requireTimelineInCampaign(c, timelineID, cc.Campaign.ID); err != nil {
		return err
	}

	var req UpdateEventVisibilityInput
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}

	if err := h.svc.UpdateEventLinkVisibility(ctx, timelineID, eventID, req); err != nil {
		return err
	}
	override, _ := req.VisibilityOverride.Get()
	h.logTimelineAudit(c, cc.Campaign.ID, audit.ActionTimelineEventLinkVisibilityChanged, "timeline_event_link", eventID, "",
		map[string]any{"timeline_id": timelineID, "new_override": override})
	return c.NoContent(http.StatusOK)
}

// UpdateStandaloneEventVisibilityAPI updates visibility and per-user rules on a standalone event.
// PUT /campaigns/:id/timelines/:tid/standalone-events/:eid/visibility
func (h *Handler) UpdateStandaloneEventVisibilityAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	timelineID := c.Param("tid")
	eventID := c.Param("eid")

	if _, err := h.requireTimelineInCampaign(c, timelineID, cc.Campaign.ID); err != nil {
		return err
	}

	var req struct {
		Visibility      string  `json:"visibility"`
		VisibilityRules *string `json:"visibility_rules"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}

	// Get the standalone event and verify it belongs to this timeline.
	e, err := h.svc.GetStandaloneEvent(ctx, eventID)
	if err != nil {
		return err
	}
	if e.TimelineID != timelineID {
		return apperror.NewNotFound("event not found")
	}

	// Validate visibility.
	if req.Visibility == "" {
		req.Visibility = e.Visibility
	}
	if req.Visibility != "everyone" && req.Visibility != "dm_only" {
		return apperror.NewBadRequest("visibility must be 'everyone' or 'dm_only'")
	}

	// This endpoint owns visibility and visibility_rules and sends only
	// those two (partial-update contract: absent preserves). A nil
	// visibility_rules means "no rules", i.e. clear.
	if err := h.svc.UpdateStandaloneEvent(ctx, timelineID, eventID, UpdateTimelineEventInput{
		Visibility:      patch.Of(req.Visibility),
		VisibilityRules: patch.FromPtr(req.VisibilityRules),
	}, writerViewer(c, cc)); err != nil {
		return err
	}
	h.logTimelineAudit(c, cc.Campaign.ID, audit.ActionTimelineStandaloneEventUpdated, "timeline_standalone_event", eventID, e.Name,
		map[string]any{"timeline_id": timelineID, "new_visibility": req.Visibility, "via": "visibility_only"})
	return c.NoContent(http.StatusOK)
}

// ListCampaignMembersAPI returns campaign members for the visibility user selector.
// GET /campaigns/:id/timelines/members
func (h *Handler) ListCampaignMembersAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)

	if h.memberLister == nil {
		return c.JSON(http.StatusOK, []MemberRef{})
	}

	ms, err := h.memberLister.ListMembers(c.Request().Context(), cc.Campaign.ID)
	if err != nil {
		return err
	}

	refs := make([]MemberRef, 0, len(ms))
	for _, m := range ms {
		refs = append(refs, MemberRef{
			UserID:   m.UserID,
			Username: m.DisplayName,
			Role:     m.Role.String(),
		})
	}
	return c.JSON(http.StatusOK, refs)
}

// PreviewAPI returns an HTMX fragment for the dashboard timeline preview block.
// GET /campaigns/:id/timelines/preview
func (h *Handler) PreviewAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	role := effectiveRole(c, cc)
	userID := auth.GetUserID(c)

	timelines, err := h.svc.ListTimelines(ctx, cc.Campaign.ID, permissions.RequestViewer(role, userID))
	if err != nil {
		return err
	}

	// Apply limit from query param (default 5, max 20).
	limit := 5
	if l := c.QueryParam("limit"); l != "" {
		if _, err := fmt.Sscanf(l, "%d", &limit); err != nil || limit < 1 {
			limit = 5
		}
		if limit > 20 {
			limit = 20
		}
	}
	if limit > len(timelines) {
		limit = len(timelines)
	}
	timelines = timelines[:limit]

	return middleware.Render(c, http.StatusOK, timelinePreviewFragment(cc.Campaign.ID, timelines))
}

// EmbedTimeline returns a compact timeline visualization fragment for dashboard embedding.
// GET /campaigns/:id/timelines/embed
func (h *Handler) EmbedTimeline(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	role := effectiveRole(c, cc)
	userID := auth.GetUserID(c)

	// If a specific timeline_id is provided, show that timeline.
	// Otherwise, show the first available timeline.
	timelineID := c.QueryParam("timeline_id")

	if timelineID == "" {
		timelines, err := h.svc.ListTimelines(ctx, cc.Campaign.ID, permissions.RequestViewer(role, userID))
		if err != nil {
			return err
		}
		if len(timelines) == 0 {
			return middleware.Render(c, http.StatusOK, TimelineEmbedEmpty(cc))
		}
		timelineID = timelines[0].ID
	}

	// timeline_id is attacker-controlled on this public route, so visibility
	// must be checked via GetTimelineForViewer, not just campaign scope.
	// On error, fall through to the empty-state render (never error).
	t, err := h.svc.GetTimelineForViewer(ctx, timelineID, cc.Campaign.ID, permissions.RequestViewer(role, userID))
	if err != nil {
		return middleware.Render(c, http.StatusOK, TimelineEmbedEmpty(cc))
	}

	return middleware.Render(c, http.StatusOK, TimelineEmbedFragment(cc, t))
}

// --- Event Connection Handlers ---

// CreateConnectionAPI creates a connection between two events on a timeline.
// POST /campaigns/:id/timelines/:tid/connections
func (h *Handler) CreateConnectionAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	timelineID := c.Param("tid")

	if _, err := h.requireTimelineForViewer(c, cc, timelineID); err != nil {
		return err
	}

	var req struct {
		SourceID   string  `json:"source_id"`
		TargetID   string  `json:"target_id"`
		SourceType string  `json:"source_type"`
		TargetType string  `json:"target_type"`
		Label      *string `json:"label"`
		Color      *string `json:"color"`
		Style      string  `json:"style"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request body")
	}

	if err := h.svc.RequireVisibleTargets(ctx, timelineID, cc.Campaign.ID, writerViewer(c, cc), WriteTargets{Events: []EventRef{
		{Source: req.SourceType, ID: req.SourceID}, {Source: req.TargetType, ID: req.TargetID}}}); err != nil {
		return err
	}
	conn, err := h.svc.CreateConnection(ctx, timelineID, CreateConnectionInput{
		SourceID:   req.SourceID,
		TargetID:   req.TargetID,
		SourceType: req.SourceType,
		TargetType: req.TargetType,
		Label:      req.Label,
		Color:      req.Color,
		Style:      req.Style,
	})
	if err != nil {
		return err
	}
	h.logTimelineAudit(c, cc.Campaign.ID, audit.ActionTimelineEventConnectionCreated, "timeline_event_connection",
		fmt.Sprintf("%d", conn.ID), "", map[string]any{"timeline_id": timelineID,
			"source_id": req.SourceID, "target_id": req.TargetID})
	return c.JSON(http.StatusCreated, conn)
}

// DeleteConnectionAPI removes a connection between two events.
// DELETE /campaigns/:id/timelines/:tid/connections/:cid
func (h *Handler) DeleteConnectionAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	timelineID := c.Param("tid")

	if _, err := h.requireTimelineForViewer(c, cc, timelineID); err != nil {
		return err
	}

	connID, err := parseIntParam(c, "cid")
	if err != nil {
		return err
	}

	if err := h.svc.RequireVisibleTargets(ctx, timelineID, cc.Campaign.ID, writerViewer(c, cc), WriteTargets{ConnectionID: connID}); err != nil {
		return err
	}
	if err := h.svc.DeleteConnection(ctx, timelineID, connID); err != nil {
		return err
	}
	h.logTimelineAudit(c, cc.Campaign.ID, audit.ActionTimelineEventConnectionDeleted, "timeline_event_connection",
		fmt.Sprintf("%d", connID), "", map[string]any{"timeline_id": timelineID})
	return c.NoContent(http.StatusNoContent)
}

// ListConnectionsAPI returns the timeline's connections between events the
// viewer may see.
// GET /campaigns/:id/timelines/:tid/connections
func (h *Handler) ListConnectionsAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	ctx := c.Request().Context()
	timelineID := c.Param("tid")

	if _, err := h.requireTimelineForViewer(c, cc, timelineID); err != nil {
		return err
	}

	events, err := h.svc.ListTimelineEvents(ctx, timelineID, cc.Campaign.ID, permissions.RequestViewer(effectiveRole(c, cc), auth.GetUserID(c)))
	if err != nil {
		return err
	}
	connections, err := h.svc.ListConnections(ctx, timelineID, events)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, connections)
}

// parseIntParam extracts an integer path parameter, returning 400 on failure.
func parseIntParam(c *echo.Context, name string) (int, error) {
	s := c.Param(name)
	var v int
	if _, err := fmt.Sscanf(s, "%d", &v); err != nil {
		return 0, apperror.NewBadRequest(name + " must be a number")
	}
	return v, nil
}
