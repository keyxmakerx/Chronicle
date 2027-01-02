// Package calendar - handler.go binds HTTP requests to explicit input
// structs, calls the service, and renders the response. No business logic
// lives here — see routes.go for the route table and service.go for the
// rules each route ultimately enforces.
package calendar

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// Handler processes HTTP requests for the calendar plugin.
type Handler struct {
	svc CalendarService
	// userZones is optional (nil unless SetTimezoneLookup is called — see its
	// own doc comment in wizard_handler.go): a UX nicety for the real-world
	// calendar wizard step, never load-bearing, so NewHandler's existing
	// signature and every caller of it stay unchanged.
	userZones timezoneLookup
	// placement tells Today in the world whether the owner placed it on a page
	// a guest may open. Nil means only the Guests home counts.
	placement campaigns.BlockPlacementChecker
}

// SetPlacementChecker wires the check a guest-facing block asks for a page placement.
func (h *Handler) SetPlacementChecker(p campaigns.BlockPlacementChecker) {
	h.placement = p
}

// NewHandler creates a new calendar Handler.
func NewHandler(svc CalendarService) *Handler {
	return &Handler{svc: svc}
}

// viewerFrom builds the request's permissions.Viewer (ADR-049): the
// campaign-membership-aware role (VisibilityRole promotes a co-DM grant to
// Owner-equivalent for content visibility) plus the authenticated user id,
// empty for an anonymous public-campaign visitor. Every read handler below
// builds its viewer this exact way so a viewer can never be constructed by
// hand with an accidentally-empty-means-trusted user id.
//
// A read asking `?audience=players` gets what any player at the table may
// see, as the sync API's player audience does: an anonymous Player. The
// calendar's "See it as players do" uses it. It only ever narrows, so a
// viewer below Player keeps their own view, and writes ignore it. A page
// that feeds a save (the structure editor) uses ownViewer instead, so a
// narrowed read can never be written back over what was hidden.
func viewerFrom(c *echo.Context, cc *campaigns.CampaignContext) permissions.Viewer {
	role := cc.VisibilityRole()
	if c.Request().Method == http.MethodGet && c.QueryParam("audience") == "players" && role > int(campaigns.RolePlayer) {
		return permissions.RequestViewer(int(campaigns.RolePlayer), "")
	}
	return permissions.RequestViewer(role, auth.GetUserID(c))
}

// ownViewer is viewerFrom without the players' audience.
func ownViewer(c *echo.Context, cc *campaigns.CampaignContext) permissions.Viewer {
	return permissions.RequestViewer(cc.VisibilityRole(), auth.GetUserID(c))
}

// --- Calendars ---

// ListCalendarsAPI lists a campaign's calendars.
// GET /campaigns/:id/calendars/list
func (h *Handler) ListCalendarsAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	cals, err := h.svc.ListCalendars(c.Request().Context(), cc.Campaign.ID, viewerFrom(c, cc))
	if err != nil {
		return err
	}
	if cals == nil {
		cals = []Calendar{}
	}
	return c.JSON(http.StatusOK, cals)
}

// PreviewUpcomingEvents renders the small "upcoming events" HTML fragment
// other plugins' dashboard/category-dashboard blocks hx-get lazy-load
// (campaigns.dashCalendarPreview/dashCalendarFull, entities.catCalendarPreview
// — see dashboard_embed.templ). Public-capable and viewer-filtered like the
// JSON event reads: a campaign with no default calendar yet renders the
// "no calendar" empty state rather than an error, since that's a completely
// ordinary state for a campaign that has the addon enabled but never
// configured it.
// GET /campaigns/:id/calendars/upcoming?limit=N
func (h *Handler) PreviewUpcomingEvents(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	v := viewerFrom(c, cc)
	ctx := c.Request().Context()

	limit := 5
	if l, err := strconv.Atoi(c.QueryParam("limit")); err == nil && l >= 1 {
		limit = l
	}
	if limit > 20 {
		limit = 20
	}

	cal, err := h.svc.GetDefaultCalendarForViewer(ctx, cc.Campaign.ID, v)
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == http.StatusNotFound {
			// Only the owner is told none is set up. Anyone else may just
			// have every calendar hidden from them, so they get an empty
			// body and the card holding the fragment removes itself.
			if cc.MemberRole < campaigns.RoleOwner {
				return c.HTML(http.StatusOK, "")
			}
			return middleware.Render(c, http.StatusOK, UpcomingEventsEmbed(cc, nil, nil))
		}
		return err
	}

	events, err := h.svc.ListUpcomingEvents(ctx, cal.ID, cc.Campaign.ID, limit, v)
	if err != nil {
		return err
	}
	return middleware.Render(c, http.StatusOK, UpcomingEventsEmbed(cc, cal, events))
}

// GetCalendarAPI returns one calendar with its sub-resources.
// GET /campaigns/:id/calendars/:calid
func (h *Handler) GetCalendarAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	cal, err := h.svc.GetCalendarForViewer(c.Request().Context(), c.Param("calid"), cc.Campaign.ID, viewerFrom(c, cc))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, cal)
}

// CreateCalendarAPI creates a calendar. Owner only.
// POST /campaigns/:id/calendars
func (h *Handler) CreateCalendarAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	var req struct {
		Mode             string  `json:"mode"`
		Name             string  `json:"name"`
		Description      *string `json:"description"`
		EpochName        *string `json:"epoch_name"`
		CurrentYear      int     `json:"current_year"`
		HoursPerDay      int     `json:"hours_per_day"`
		MinutesPerHour   int     `json:"minutes_per_hour"`
		SecondsPerMinute int     `json:"seconds_per_minute"`
		LeapYearEvery    int     `json:"leap_year_every"`
		LeapYearOffset   int     `json:"leap_year_offset"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	cal, err := h.svc.CreateCalendar(c.Request().Context(), cc.Campaign.ID, CreateCalendarInput{
		Mode:             req.Mode,
		Name:             req.Name,
		Description:      req.Description,
		EpochName:        req.EpochName,
		CurrentYear:      req.CurrentYear,
		HoursPerDay:      req.HoursPerDay,
		MinutesPerHour:   req.MinutesPerHour,
		SecondsPerMinute: req.SecondsPerMinute,
		LeapYearEvery:    req.LeapYearEvery,
		LeapYearOffset:   req.LeapYearOffset,
	})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, cal)
}

// SetTodayAPI moves the calendar's current date and time, and nothing else.
// Owner only, like the settings save it narrows. It is its own route so an
// app the Owner allowed (the Foundry calendar window) can set today without
// also reaching the rest of the calendar's settings.
// PUT /campaigns/:id/calendars/:calid/today
func (h *Handler) SetTodayAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	var req struct {
		Year   int `json:"year"`
		Month  int `json:"month"`
		Day    int `json:"day"`
		Hour   int `json:"hour"`
		Minute int `json:"minute"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if err := h.svc.SetCurrentDate(c.Request().Context(), c.Param("calid"), cc.Campaign.ID,
		req.Year, req.Month, req.Day, req.Hour, req.Minute); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// UpdateCalendarAPI applies a partial settings update. Owner only.
// PUT /campaigns/:id/calendars/:calid
func (h *Handler) UpdateCalendarAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	var req struct {
		Name             string              `json:"name"`
		Description      patch.Field[string] `json:"description"`
		EpochName        patch.Field[string] `json:"epoch_name"`
		Mode             patch.Field[string] `json:"mode"`
		CurrentYear      patch.Field[int]    `json:"current_year"`
		CurrentMonth     patch.Field[int]    `json:"current_month"`
		CurrentDay       patch.Field[int]    `json:"current_day"`
		CurrentHour      patch.Field[int]    `json:"current_hour"`
		CurrentMinute    patch.Field[int]    `json:"current_minute"`
		HoursPerDay      patch.Field[int]    `json:"hours_per_day"`
		MinutesPerHour   patch.Field[int]    `json:"minutes_per_hour"`
		SecondsPerMinute patch.Field[int]    `json:"seconds_per_minute"`
		LeapYearEvery    patch.Field[int]    `json:"leap_year_every"`
		LeapYearOffset   patch.Field[int]    `json:"leap_year_offset"`
		Hemisphere       patch.Field[string] `json:"hemisphere"`
		SetRealTime      *bool               `json:"set_real_time"`
		RealTimeZone     *string             `json:"real_time_zone"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	return h.svc.UpdateCalendar(c.Request().Context(), c.Param("calid"), cc.Campaign.ID, UpdateCalendarInput{
		Name:             req.Name,
		Description:      req.Description,
		EpochName:        req.EpochName,
		Mode:             req.Mode,
		CurrentYear:      req.CurrentYear,
		CurrentMonth:     req.CurrentMonth,
		CurrentDay:       req.CurrentDay,
		CurrentHour:      req.CurrentHour,
		CurrentMinute:    req.CurrentMinute,
		HoursPerDay:      req.HoursPerDay,
		MinutesPerHour:   req.MinutesPerHour,
		SecondsPerMinute: req.SecondsPerMinute,
		LeapYearEvery:    req.LeapYearEvery,
		LeapYearOffset:   req.LeapYearOffset,
		Hemisphere:       req.Hemisphere,
		SetRealTime:      req.SetRealTime,
		RealTimeZone:     req.RealTimeZone,
	})
}

// DeleteCalendarAPI deletes a calendar. Owner only.
// DELETE /campaigns/:id/calendars/:calid
func (h *Handler) DeleteCalendarAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if err := h.svc.DeleteCalendar(c.Request().Context(), c.Param("calid"), cc.Campaign.ID); err != nil {
		return err
	}
	return c.NoContent(http.StatusOK)
}

// SetDefaultCalendarAPI marks a calendar as the campaign's default. Owner only.
// PUT /campaigns/:id/calendars/:calid/default
func (h *Handler) SetDefaultCalendarAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if err := h.svc.SetDefaultCalendar(c.Request().Context(), cc.Campaign.ID, c.Param("calid")); err != nil {
		return err
	}
	return c.NoContent(http.StatusOK)
}

// --- Events ---

// ListEventsAPI lists a calendar's events for one (year, month).
// GET /campaigns/:id/calendars/:calid/events?year=YYYY&month=M
func (h *Handler) ListEventsAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	year, err := strconv.Atoi(c.QueryParam("year"))
	if err != nil {
		return apperror.NewBadRequest("year is required")
	}
	month, err := strconv.Atoi(c.QueryParam("month"))
	if err != nil {
		return apperror.NewBadRequest("month is required")
	}
	events, err := h.svc.ListEventsForMonth(c.Request().Context(), c.Param("calid"), cc.Campaign.ID, year, month, viewerFrom(c, cc))
	if err != nil {
		return err
	}
	if events == nil {
		events = []Event{}
	}
	return c.JSON(http.StatusOK, events)
}

// ListEventIndexAPI returns a compact calendar-wide event list for pickers
// (the repeat rule's "day of <event>"), optionally narrowed by name.
// GET /campaigns/:id/calendars/:calid/events/index?q=
func (h *Handler) ListEventIndexAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	entries, truncated, err := h.svc.ListEventIndexForViewer(c.Request().Context(), c.Param("calid"), cc.Campaign.ID, c.QueryParam("q"), viewerFrom(c, cc))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"data": entries, "truncated": truncated})
}

// ListEraEventsAPI returns the events dated within one era, for the era
// panel's key events.
// GET /campaigns/:id/calendars/:calid/eras/:eraID/events
func (h *Handler) ListEraEventsAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	eraID, err := strconv.Atoi(c.Param("eraID"))
	if err != nil {
		return apperror.NewBadRequest("invalid era id")
	}
	events, total, err := h.svc.ListEraEventsForViewer(c.Request().Context(), eraID, c.Param("calid"), cc.Campaign.ID, viewerFrom(c, cc))
	if err != nil {
		return err
	}
	if events == nil {
		events = []Event{}
	}
	return c.JSON(http.StatusOK, map[string]any{"data": events, "total": total})
}

// GetEventAPI returns one event.
// GET /campaigns/:id/calendars/:calid/events/:eid
func (h *Handler) GetEventAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	evt, err := h.svc.GetEventForViewer(c.Request().Context(), c.Param("eid"), c.Param("calid"), cc.Campaign.ID, viewerFrom(c, cc))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, evt)
}

// createEventRequest is the body of POST .../events, and of each item in a
// year-track batch's create list, so both take the same fields.
type createEventRequest struct {
	Name                     string          `json:"name"`
	Description              *string         `json:"description"`
	DescriptionHTML          *string         `json:"description_html"`
	EntityID                 *string         `json:"entity_id"`
	Year                     int             `json:"year"`
	Month                    int             `json:"month"`
	Day                      int             `json:"day"`
	StartHour                *int            `json:"start_hour"`
	StartMinute              *int            `json:"start_minute"`
	EndYear                  *int            `json:"end_year"`
	EndMonth                 *int            `json:"end_month"`
	EndDay                   *int            `json:"end_day"`
	EndHour                  *int            `json:"end_hour"`
	EndMinute                *int            `json:"end_minute"`
	IsRecurring              bool            `json:"is_recurring"`
	RecurrenceType           *string         `json:"recurrence_type"`
	RecurrenceInterval       *int            `json:"recurrence_interval"`
	RecurrenceEndYear        *int            `json:"recurrence_end_year"`
	RecurrenceEndMonth       *int            `json:"recurrence_end_month"`
	RecurrenceEndDay         *int            `json:"recurrence_end_day"`
	RecurrenceMaxOccurrences *int            `json:"recurrence_max_occurrences"`
	RecurrenceRule           json.RawMessage `json:"recurrence_rule"`
	Visibility               string          `json:"visibility"`
	VisibilityRules          *string         `json:"visibility_rules"`
	KindID                   *int            `json:"kind_id"`
	Announced                *string         `json:"announced"`
	Tier                     *string         `json:"tier"`
	Color                    *string         `json:"color"`
	Icon                     *string         `json:"icon"`
	AllDay                   bool            `json:"all_day"`
	Payload                  *string         `json:"payload"`
	AskAfter                 bool            `json:"ask_after"`
}

// toInput builds the service input. Who is writing, and so whether a dm_only
// event may be saved, comes from the caller's viewer, never from the body.
func (r createEventRequest) toInput(v permissions.Viewer, userID string) CreateEventInput {
	req := r
	return CreateEventInput{
		CanAuthorDmOnly:          v.SkipsPerUserRules(),
		Author:                   v,
		CreatedBy:                userID,
		RecurrenceRule:           req.RecurrenceRule,
		Name:                     req.Name,
		Description:              req.Description,
		DescriptionHTML:          req.DescriptionHTML,
		EntityID:                 req.EntityID,
		Year:                     req.Year,
		Month:                    req.Month,
		Day:                      req.Day,
		StartHour:                req.StartHour,
		StartMinute:              req.StartMinute,
		EndYear:                  req.EndYear,
		EndMonth:                 req.EndMonth,
		EndDay:                   req.EndDay,
		EndHour:                  req.EndHour,
		EndMinute:                req.EndMinute,
		IsRecurring:              req.IsRecurring,
		RecurrenceType:           req.RecurrenceType,
		RecurrenceInterval:       req.RecurrenceInterval,
		RecurrenceEndYear:        req.RecurrenceEndYear,
		RecurrenceEndMonth:       req.RecurrenceEndMonth,
		RecurrenceEndDay:         req.RecurrenceEndDay,
		RecurrenceMaxOccurrences: req.RecurrenceMaxOccurrences,
		Visibility:               req.Visibility,
		VisibilityRules:          req.VisibilityRules,
		KindID:                   req.KindID,
		Announced:                req.Announced,
		Tier:                     req.Tier,
		Color:                    req.Color,
		Icon:                     req.Icon,
		AllDay:                   req.AllDay,
		Payload:                  req.Payload,
		AskAfter:                 req.AskAfter,
	}
}

// CreateEventAPI creates an event. Scribe+; the service refuses (403) a
// visibility=dm_only, visibility_rules or announced from a caller who may not
// author dm_only content (CalendarService.CreateEvent's doc comment).
// POST /campaigns/:id/calendars/:calid/events
func (h *Handler) CreateEventAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	var req createEventRequest
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}

	evt, err := h.svc.CreateEvent(c.Request().Context(), c.Param("calid"), cc.Campaign.ID,
		req.toInput(viewerFrom(c, cc), auth.GetUserID(c)))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, evt)
}

// updateEventRequest is the body of PUT .../events/:eid, and the changes of
// each update item in a year-track batch. Every field is a patch.Field so an
// absent key preserves; it must stay field-for-field the same as
// UpdateEventInput, which the conversion in the handlers enforces at compile
// time.
type updateEventRequest struct {
	Name                     patch.Field[string]          `json:"name"`
	Description              patch.Field[string]          `json:"description"`
	DescriptionHTML          patch.Field[string]          `json:"description_html"`
	EntityID                 patch.Field[string]          `json:"entity_id"`
	Year                     patch.Field[int]             `json:"year"`
	Month                    patch.Field[int]             `json:"month"`
	Day                      patch.Field[int]             `json:"day"`
	StartHour                patch.Field[int]             `json:"start_hour"`
	StartMinute              patch.Field[int]             `json:"start_minute"`
	EndYear                  patch.Field[int]             `json:"end_year"`
	EndMonth                 patch.Field[int]             `json:"end_month"`
	EndDay                   patch.Field[int]             `json:"end_day"`
	EndHour                  patch.Field[int]             `json:"end_hour"`
	EndMinute                patch.Field[int]             `json:"end_minute"`
	IsRecurring              patch.Field[bool]            `json:"is_recurring"`
	RecurrenceType           patch.Field[string]          `json:"recurrence_type"`
	RecurrenceInterval       patch.Field[int]             `json:"recurrence_interval"`
	RecurrenceEndYear        patch.Field[int]             `json:"recurrence_end_year"`
	RecurrenceEndMonth       patch.Field[int]             `json:"recurrence_end_month"`
	RecurrenceEndDay         patch.Field[int]             `json:"recurrence_end_day"`
	RecurrenceMaxOccurrences patch.Field[int]             `json:"recurrence_max_occurrences"`
	RecurrenceRule           patch.Field[json.RawMessage] `json:"recurrence_rule"`
	Visibility               patch.Field[string]          `json:"visibility"`
	VisibilityRules          patch.Field[string]          `json:"visibility_rules"`
	KindID                   patch.Field[int]             `json:"kind_id"`
	Announced                patch.Field[string]          `json:"announced"`
	Tier                     patch.Field[string]          `json:"tier"`
	Color                    patch.Field[string]          `json:"color"`
	Icon                     patch.Field[string]          `json:"icon"`
	AllDay                   patch.Field[bool]            `json:"all_day"`
	Payload                  patch.Field[string]          `json:"payload"`
	Status                   patch.Field[string]          `json:"status"`
	Outcome                  patch.Field[string]          `json:"outcome"`
	AskAfter                 patch.Field[bool]            `json:"ask_after"`
}

// UpdateEventAPI applies a partial update to an event. Scribe+; the service
// (CalendarService.UpdateEvent) refuses (403) a caller who may not author
// dm_only content changing visibility/visibility_rules to anything other
// than what is already stored, and answers NotFound for an event the caller
// cannot see at all.
// PUT /campaigns/:id/calendars/:calid/events/:eid
func (h *Handler) UpdateEventAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	var req updateEventRequest
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}

	return h.svc.UpdateEvent(c.Request().Context(), c.Param("eid"), c.Param("calid"), cc.Campaign.ID,
		UpdateEventInput(req), viewerFrom(c, cc))
}

// occurrenceDate reads the :y/:m/:d path segments naming one occurrence.
func occurrenceDate(c *echo.Context) (DayDate, error) {
	y, errY := strconv.Atoi(c.Param("y"))
	m, errM := strconv.Atoi(c.Param("m"))
	d, errD := strconv.Atoi(c.Param("d"))
	if errY != nil || errM != nil || errD != nil {
		return DayDate{}, apperror.NewBadRequest("occurrence date must be numbers")
	}
	return DayDate{Year: y, Month: m, Day: d}, nil
}

// SetOccurrenceAPI skips or moves one occurrence of a repeating event
// ("this one only"). Scribe+, and the event must be visible to the caller.
// Body: {"action":"skip"} or {"action":"move","year":Y,"month":M,"day":D}.
// PUT /campaigns/:id/calendars/:calid/events/:eid/occurrences/:y/:m/:d
func (h *Handler) SetOccurrenceAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	occ, err := occurrenceDate(c)
	if err != nil {
		return err
	}
	var req struct {
		Action string `json:"action"`
		Year   int    `json:"year"`
		Month  int    `json:"month"`
		Day    int    `json:"day"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	o, err := h.svc.SetOccurrenceOverride(c.Request().Context(), c.Param("eid"), c.Param("calid"), cc.Campaign.ID, occ,
		OccurrenceOverrideInput{Action: req.Action, Year: req.Year, Month: req.Month, Day: req.Day}, viewerFrom(c, cc))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, o)
}

// DeleteOccurrenceAPI puts one skipped or moved occurrence back.
// DELETE /campaigns/:id/calendars/:calid/events/:eid/occurrences/:y/:m/:d
func (h *Handler) DeleteOccurrenceAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	occ, err := occurrenceDate(c)
	if err != nil {
		return err
	}
	if err := h.svc.DeleteOccurrenceOverride(c.Request().Context(), c.Param("eid"), c.Param("calid"), cc.Campaign.ID, occ, viewerFrom(c, cc)); err != nil {
		return err
	}
	return c.NoContent(http.StatusOK)
}

// PreviewRecurrenceAPI lists the next dates a draft rule gives, for the
// event editor. Read-gated; writes nothing.
// POST /campaigns/:id/calendars/:calid/recurrence/preview
func (h *Handler) PreviewRecurrenceAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	var req struct {
		RecurrenceRule           json.RawMessage `json:"recurrence_rule"`
		Year                     int             `json:"year"`
		Month                    int             `json:"month"`
		Day                      int             `json:"day"`
		Count                    int             `json:"count"`
		RecurrenceMaxOccurrences *int            `json:"recurrence_max_occurrences"`
		RecurrenceEndYear        *int            `json:"recurrence_end_year"`
		RecurrenceEndMonth       *int            `json:"recurrence_end_month"`
		RecurrenceEndDay         *int            `json:"recurrence_end_day"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	input := RecurrencePreviewInput{
		Rule:                     req.RecurrenceRule,
		Start:                    DayDate{Year: req.Year, Month: req.Month, Day: req.Day},
		Count:                    req.Count,
		RecurrenceMaxOccurrences: req.RecurrenceMaxOccurrences,
	}
	if req.RecurrenceEndYear != nil && req.RecurrenceEndMonth != nil && req.RecurrenceEndDay != nil {
		input.RecurrenceEnd = &DayDate{Year: *req.RecurrenceEndYear, Month: *req.RecurrenceEndMonth, Day: *req.RecurrenceEndDay}
	}
	out, err := h.svc.PreviewRecurrence(c.Request().Context(), c.Param("calid"), cc.Campaign.ID, input, viewerFrom(c, cc))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// DeleteEventAPI deletes an event. Owner only.
// DELETE /campaigns/:id/calendars/:calid/events/:eid
func (h *Handler) DeleteEventAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if err := h.svc.DeleteEvent(c.Request().Context(), c.Param("eid"), c.Param("calid"), cc.Campaign.ID, viewerFrom(c, cc)); err != nil {
		return err
	}
	return c.NoContent(http.StatusOK)
}

// ListEventPagesAPI lists the pages tied to an event that the caller may see.
// GET /campaigns/:id/calendars/:calid/events/:eid/pages
func (h *Handler) ListEventPagesAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	pages, err := h.svc.EventPages(c.Request().Context(), c.Param("eid"), c.Param("calid"), cc.Campaign.ID, viewerFrom(c, cc))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, pages)
}

// LinkEventPageAPI ties a page to an event.
// POST /campaigns/:id/calendars/:calid/events/:eid/pages
func (h *Handler) LinkEventPageAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	var req struct {
		EntityID string `json:"entity_id"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if err := h.svc.LinkEventPage(c.Request().Context(), c.Param("eid"), c.Param("calid"), cc.Campaign.ID, req.EntityID, viewerFrom(c, cc)); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// UnlinkEventPageAPI removes a page's tie to an event.
// DELETE /campaigns/:id/calendars/:calid/events/:eid/pages/:entityID
func (h *Handler) UnlinkEventPageAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if err := h.svc.UnlinkEventPage(c.Request().Context(), c.Param("eid"), c.Param("calid"), cc.Campaign.ID, c.Param("entityID"), viewerFrom(c, cc)); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// SetEventVisibilityAPI is the dm_only toggle. Gated on
// campaigns.CanAuthorDmOnly (the Owner, or a co-DM with a grant), not
// RequireRole(Owner) — see routes.go.
// PUT /campaigns/:id/calendars/:calid/events/:eid/visibility
func (h *Handler) SetEventVisibilityAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	var req struct {
		Visibility      string              `json:"visibility"`
		VisibilityRules patch.Field[string] `json:"visibility_rules"`
		Announced       string              `json:"announced"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if err := h.svc.SetEventVisibility(c.Request().Context(), c.Param("eid"), c.Param("calid"), cc.Campaign.ID, UpdateEventVisibilityInput{
		Visibility:      req.Visibility,
		VisibilityRules: req.VisibilityRules,
		Announced:       req.Announced,
	}, viewerFrom(c, cc)); err != nil {
		return err
	}
	return c.NoContent(http.StatusOK)
}

// --- Event kinds (campaign-scoped; list Owner only, writes CanAuthorDmOnly) ---

// ListEventKindsAPI lists a campaign's event kinds.
// GET /campaigns/:id/calendars/event-kinds
func (h *Handler) ListEventKindsAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	kinds, err := h.svc.ListEventKinds(c.Request().Context(), cc.Campaign.ID)
	if err != nil {
		return err
	}
	if kinds == nil {
		kinds = []EventKind{}
	}
	return c.JSON(http.StatusOK, kinds)
}

func bindEventKindInput(c *echo.Context) (EventKindInput, error) {
	var req struct {
		Slug             string `json:"slug"`
		Name             string `json:"name"`
		Icon             string `json:"icon"`
		Color            string `json:"color"`
		SortOrder        int    `json:"sort_order"`
		DefaultAnnounced string `json:"default_announced"`
	}
	if err := c.Bind(&req); err != nil {
		return EventKindInput{}, apperror.NewBadRequest("invalid request")
	}
	return EventKindInput{
		Slug:             req.Slug,
		Name:             req.Name,
		Icon:             req.Icon,
		Color:            req.Color,
		SortOrder:        req.SortOrder,
		DefaultAnnounced: req.DefaultAnnounced,
	}, nil
}

// CreateEventKindAPI creates an event kind. CanAuthorDmOnly (Owner or a
// granted co-Director).
// POST /campaigns/:id/calendars/event-kinds
func (h *Handler) CreateEventKindAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	input, err := bindEventKindInput(c)
	if err != nil {
		return err
	}
	kind, err := h.svc.CreateEventKind(c.Request().Context(), cc.Campaign.ID, input)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, kind)
}

// UpdateEventKindAPI applies a partial update to an event kind.
// CanAuthorDmOnly (Owner or a granted co-Director).
// PUT /campaigns/:id/calendars/event-kinds/:kindID
func (h *Handler) UpdateEventKindAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	kindID, err := strconv.Atoi(c.Param("kindID"))
	if err != nil {
		return apperror.NewBadRequest("invalid event kind id")
	}
	var req struct {
		Slug             patch.Field[string] `json:"slug"`
		Name             string              `json:"name"`
		Icon             patch.Field[string] `json:"icon"`
		Color            patch.Field[string] `json:"color"`
		SortOrder        patch.Field[int]    `json:"sort_order"`
		DefaultAnnounced patch.Field[string] `json:"default_announced"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if err := h.svc.UpdateEventKind(c.Request().Context(), kindID, cc.Campaign.ID, UpdateEventKindInput{
		Slug:             req.Slug,
		Name:             req.Name,
		Icon:             req.Icon,
		Color:            req.Color,
		SortOrder:        req.SortOrder,
		DefaultAnnounced: req.DefaultAnnounced,
	}); err != nil {
		return err
	}
	return c.NoContent(http.StatusOK)
}

// DeleteEventKindAPI deletes an event kind. CanAuthorDmOnly (Owner or a
// granted co-Director).
// DELETE /campaigns/:id/calendars/event-kinds/:kindID
func (h *Handler) DeleteEventKindAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	kindID, err := strconv.Atoi(c.Param("kindID"))
	if err != nil {
		return apperror.NewBadRequest("invalid event kind id")
	}
	if err := h.svc.DeleteEventKind(c.Request().Context(), kindID, cc.Campaign.ID); err != nil {
		return err
	}
	return c.NoContent(http.StatusOK)
}

// --- Eras (per-calendar, CanAuthorDmOnly — Owner or a granted co-Director) ---

func bindEraInput(c *echo.Context) (EraInput, error) {
	var req struct {
		Name              string  `json:"name"`
		StartYear         int     `json:"start_year"`
		StartMonth        int     `json:"start_month"`
		StartDay          int     `json:"start_day"`
		EndYear           *int    `json:"end_year"`
		EndMonth          *int    `json:"end_month"`
		EndDay            *int    `json:"end_day"`
		Description       *string `json:"description"`
		Color             string  `json:"color"`
		SortOrder         int     `json:"sort_order"`
		Color2            *string `json:"color_2"`
		Style             string  `json:"style"`
		Feel              *string `json:"feel"`
		LoreEntityID      *string `json:"lore_entity_id"`
		DMNote            *string `json:"dm_note"`
		HiddenUntilBegins bool    `json:"hidden_until_begins"`
	}
	if err := c.Bind(&req); err != nil {
		return EraInput{}, apperror.NewBadRequest("invalid request")
	}
	return EraInput{
		Name:              req.Name,
		StartYear:         req.StartYear,
		StartMonth:        req.StartMonth,
		StartDay:          req.StartDay,
		EndYear:           req.EndYear,
		EndMonth:          req.EndMonth,
		EndDay:            req.EndDay,
		Description:       req.Description,
		Color:             req.Color,
		SortOrder:         req.SortOrder,
		Color2:            req.Color2,
		Style:             req.Style,
		Feel:              req.Feel,
		LoreEntityID:      req.LoreEntityID,
		DMNote:            req.DMNote,
		HiddenUntilBegins: req.HiddenUntilBegins,
	}, nil
}

// CreateEraAPI creates an era. CanAuthorDmOnly (Owner or a granted
// co-Director).
// POST /campaigns/:id/calendars/:calid/eras
func (h *Handler) CreateEraAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	input, err := bindEraInput(c)
	if err != nil {
		return err
	}
	era, err := h.svc.CreateEra(c.Request().Context(), c.Param("calid"), cc.Campaign.ID, input)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, era)
}

// UpdateEraAPI applies a partial update to an era. CanAuthorDmOnly (Owner or
// a granted co-Director).
// PUT /campaigns/:id/calendars/:calid/eras/:eraID
func (h *Handler) UpdateEraAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	eraID, err := strconv.Atoi(c.Param("eraID"))
	if err != nil {
		return apperror.NewBadRequest("invalid era id")
	}
	var req struct {
		Name              string              `json:"name"`
		StartYear         patch.Field[int]    `json:"start_year"`
		StartMonth        patch.Field[int]    `json:"start_month"`
		StartDay          patch.Field[int]    `json:"start_day"`
		EndYear           patch.Field[int]    `json:"end_year"`
		EndMonth          patch.Field[int]    `json:"end_month"`
		EndDay            patch.Field[int]    `json:"end_day"`
		Description       patch.Field[string] `json:"description"`
		Color             patch.Field[string] `json:"color"`
		SortOrder         patch.Field[int]    `json:"sort_order"`
		Color2            patch.Field[string] `json:"color_2"`
		Style             patch.Field[string] `json:"style"`
		Feel              patch.Field[string] `json:"feel"`
		LoreEntityID      patch.Field[string] `json:"lore_entity_id"`
		DMNote            patch.Field[string] `json:"dm_note"`
		HiddenUntilBegins patch.Field[bool]   `json:"hidden_until_begins"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if err := h.svc.UpdateEra(c.Request().Context(), eraID, c.Param("calid"), cc.Campaign.ID, UpdateEraInput{
		Color2:            req.Color2,
		Style:             req.Style,
		Feel:              req.Feel,
		LoreEntityID:      req.LoreEntityID,
		DMNote:            req.DMNote,
		HiddenUntilBegins: req.HiddenUntilBegins,
		Name:              req.Name,
		StartYear:         req.StartYear,
		StartMonth:        req.StartMonth,
		StartDay:          req.StartDay,
		EndYear:           req.EndYear,
		EndMonth:          req.EndMonth,
		EndDay:            req.EndDay,
		Description:       req.Description,
		Color:             req.Color,
		SortOrder:         req.SortOrder,
	}); err != nil {
		return err
	}
	return c.NoContent(http.StatusOK)
}

// SaveEraLookAPI saves the calendar's era look and its eras' colours,
// styles and feels together. Owner only, like the other calendar settings.
// Each era entry is partial (absent keeps, null clears); the calendar-wide
// look is sent whole.
// PUT /campaigns/:id/calendars/:calid/era-look
func (h *Handler) SaveEraLookAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	var req struct {
		ColorsOn  bool    `json:"colors_on"`
		Feel      string  `json:"feel"`
		Intensity float64 `json:"intensity"`
		Speed     float64 `json:"speed"`
		Eras      []struct {
			ID     int                 `json:"id"`
			Color  patch.Field[string] `json:"color"`
			Color2 patch.Field[string] `json:"color_2"`
			Style  patch.Field[string] `json:"style"`
			Feel   patch.Field[string] `json:"feel"`
		} `json:"eras"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if len(req.Eras) > maxCalendarEras {
		return apperror.NewBadRequest("too many eras")
	}
	eras := make([]EraLookEra, 0, len(req.Eras))
	for _, e := range req.Eras {
		eras = append(eras, EraLookEra{ID: e.ID, Color: e.Color, Color2: e.Color2, Style: e.Style, Feel: e.Feel})
	}
	look := EraLook{ColorsOn: req.ColorsOn, Feel: req.Feel, Intensity: req.Intensity, Speed: req.Speed}
	if err := h.svc.SaveEraLook(c.Request().Context(), c.Param("calid"), cc.Campaign.ID, look, eras); err != nil {
		return err
	}
	return c.NoContent(http.StatusOK)
}

// DeleteEraAPI deletes an era. CanAuthorDmOnly (Owner or a granted
// co-Director).
// DELETE /campaigns/:id/calendars/:calid/eras/:eraID
func (h *Handler) DeleteEraAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	eraID, err := strconv.Atoi(c.Param("eraID"))
	if err != nil {
		return apperror.NewBadRequest("invalid era id")
	}
	if err := h.svc.DeleteEra(c.Request().Context(), eraID, c.Param("calid"), cc.Campaign.ID); err != nil {
		return err
	}
	return c.NoContent(http.StatusOK)
}

// --- Real-date anchor (preview only) ---

// AnchorPreviewAPI is a READ-ONLY preview of moving the calendar's real-date
// anchor: it writes nothing, and only reports the day shift + up to three
// affected sessions. No endpoint writes the anchor and no page calls this.
// Owner only, like the rest of the calendar's settings.
// real_date is an RFC3339 timestamp; only its calendar date is used.
// POST /campaigns/:id/calendars/:calid/anchor-preview
func (h *Handler) AnchorPreviewAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	var req struct {
		AnchorYear  int       `json:"anchor_year"`
		AnchorMonth int       `json:"anchor_month"`
		AnchorDay   int       `json:"anchor_day"`
		RealDate    time.Time `json:"real_date"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if req.RealDate.IsZero() {
		return apperror.NewValidation("real_date is required")
	}
	preview, err := h.svc.PreviewAnchorMove(c.Request().Context(), c.Param("calid"), cc.Campaign.ID,
		req.AnchorYear, req.AnchorMonth, req.AnchorDay, req.RealDate)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, preview)
}

// --- Moon ---

// SetMoonHiddenAPI toggles a moon's visibility to players. CanAuthorDmOnly
// (Owner or a granted co-Director).
// PUT /campaigns/:id/calendars/:calid/moons/:moonID/hidden
func (h *Handler) SetMoonHiddenAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	moonID, err := strconv.Atoi(c.Param("moonID"))
	if err != nil {
		return apperror.NewBadRequest("invalid moon id")
	}
	var req struct {
		Hidden bool `json:"hidden"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if err := h.svc.SetMoonHidden(c.Request().Context(), moonID, c.Param("calid"), cc.Campaign.ID, req.Hidden); err != nil {
		return err
	}
	return c.NoContent(http.StatusOK)
}

// SetMoonLookAPI sets one moon's colour and colour strength, from the sky's
// hand controls. Owner only, like the sun's look; a null strength returns
// the moon to the sky's default.
// PUT /campaigns/:id/calendars/:calid/moons/:moonID/look
func (h *Handler) SetMoonLookAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	moonID, err := strconv.Atoi(c.Param("moonID"))
	if err != nil {
		return apperror.NewBadRequest("invalid moon id")
	}
	var req struct {
		Color    string   `json:"color"`
		Strength *float64 `json:"strength"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if err := h.svc.SetMoonLook(c.Request().Context(), moonID, c.Param("calid"), cc.Campaign.ID, req.Color, req.Strength); err != nil {
		return err
	}
	return c.NoContent(http.StatusOK)
}

// SaveSunLookAPI sets the calendar's sun: its kind of star and an optional
// exact colour (null keeps the kind's own). Owner only, like the rest of
// the calendar settings.
// PUT /campaigns/:id/calendars/:calid/sun
func (h *Handler) SaveSunLookAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	var look SunLook
	if err := c.Bind(&look); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if err := h.svc.SaveSunLook(c.Request().Context(), c.Param("calid"), cc.Campaign.ID, look); err != nil {
		return err
	}
	return c.NoContent(http.StatusOK)
}

// --- Day weather ---

// ListDayWeatherAPI returns a year's day readings, or one month's when
// month is given. Players get only days up to today (the service decides).
// GET /campaigns/:id/calendars/:calid/weather/days?year=Y[&month=M]
func (h *Handler) ListDayWeatherAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	year, err := strconv.Atoi(c.QueryParam("year"))
	if err != nil {
		return apperror.NewBadRequest("year is required")
	}
	month := 0
	if m := c.QueryParam("month"); m != "" {
		if month, err = strconv.Atoi(m); err != nil || month < 1 {
			return apperror.NewBadRequest("invalid month")
		}
	}
	days, err := h.svc.ListDayWeather(c.Request().Context(), c.Param("calid"), cc.Campaign.ID, year, month, viewerFrom(c, cc))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, days)
}

// GetWeatherSettingsAPI returns the calendar's climate and how long weather
// lasts, for the weather calendar. Same gate as the day-weather writes, since
// only those who can store generated weather need it.
// GET /campaigns/:id/calendars/:calid/weather/settings
func (h *Handler) GetWeatherSettingsAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	s, err := h.svc.GetWeatherSettings(c.Request().Context(), c.Param("calid"), cc.Campaign.ID, viewerFrom(c, cc))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, s)
}

// SetDayWeatherAPI paints or stores generated readings on a set of days.
// PUT /campaigns/:id/calendars/:calid/weather/days  {"days":[{year,month,day,source,...}]}
func (h *Handler) SetDayWeatherAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	var req struct {
		Days []DayWeatherInput `json:"days"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if err := h.svc.SetDayWeather(c.Request().Context(), c.Param("calid"), cc.Campaign.ID, req.Days); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// ClearDayWeatherAPI removes the readings on a set of days. A POST action,
// not DELETE, because it carries a body.
// POST /campaigns/:id/calendars/:calid/weather/days/clear  {"days":[{year,month,day}]}
func (h *Handler) ClearDayWeatherAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	var req struct {
		Days []DayDate `json:"days"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if err := h.svc.ClearDayWeather(c.Request().Context(), c.Param("calid"), cc.Campaign.ID, req.Days); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// LockDayWeatherAPI locks or unlocks the readings on a set of days. Only days
// that already hold a reading change; the answer says how many did. A POST
// action like clear. "locked" must be present so an omitted field can never
// read as an unlock.
// POST /campaigns/:id/calendars/:calid/weather/days/lock  {"days":[{year,month,day}],"locked":true}
func (h *Handler) LockDayWeatherAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	var req struct {
		Days   []DayDate `json:"days"`
		Locked *bool     `json:"locked"`
	}
	if err := c.Bind(&req); err != nil || req.Locked == nil {
		return apperror.NewBadRequest("days and locked are required")
	}
	n, err := h.svc.LockDayWeather(c.Request().Context(), c.Param("calid"), cc.Campaign.ID, req.Days, *req.Locked)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]int{"changed": n})
}

// SkyShowChoicesAPI lists the skies "Show it now" can show.
// GET /campaigns/:id/calendars/:calid/sky/show
func (h *Handler) SkyShowChoicesAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	out, err := h.svc.SkyShowChoices(c.Request().Context(), c.Param("calid"), cc.Campaign.ID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// StartSkyShowAPI shows everyone another sky for a while and answers with the
// show's id, which the page sends to KeepSkyShowAPI while it stays open.
// POST /campaigns/:id/calendars/:calid/sky/show
func (h *Handler) StartSkyShowAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	var in SkyShowInput
	if err := c.Bind(&in); err != nil {
		return apperror.NewBadRequest("invalid request body")
	}
	id, now, err := h.svc.StartSkyShow(c.Request().Context(), c.Param("calid"), cc.Campaign.ID, in)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"id": id, "sky_now": now})
}

// skyShowID reads the {"id"} body the two routes below share.
func skyShowID(c *echo.Context) (string, error) {
	var req struct {
		ID string `json:"id"`
	}
	if err := c.Bind(&req); err != nil {
		return "", apperror.NewBadRequest("invalid request body")
	}
	return req.ID, nil
}

// KeepSkyShowAPI says the page that started a show is still open.
// POST /campaigns/:id/calendars/:calid/sky/show/keep
func (h *Handler) KeepSkyShowAPI(c *echo.Context) error {
	id, err := skyShowID(c)
	if err != nil {
		return err
	}
	if err := h.svc.KeepSkyShow(c.Request().Context(), c.Param("calid"), campaigns.GetCampaignContext(c).Campaign.ID, id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// StopSkyShowAPI gives everyone the day's own sky back: one show by its id,
// or without one whatever is showing.
// POST /campaigns/:id/calendars/:calid/sky/show/stop
func (h *Handler) StopSkyShowAPI(c *echo.Context) error {
	id, err := skyShowID(c)
	if err != nil {
		return err
	}
	if err := h.svc.StopSkyShow(c.Request().Context(), c.Param("calid"), campaigns.GetCampaignContext(c).Campaign.ID, id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// ListWeatherForecastAPI returns the blurred outlook for the days after
// today, the same for every viewer who can see the calendar.
// GET /campaigns/:id/calendars/:calid/weather/forecast
func (h *Handler) ListWeatherForecastAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	out, err := h.svc.ListWeatherForecast(c.Request().Context(), c.Param("calid"), cc.Campaign.ID, viewerFrom(c, cc))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// --- Calendar creation wizard (presets, import) ---
//
// Every route below is Owner only (routes.go): creating a calendar's
// INITIAL structure is calendar structure too, but stricter than editing an
// existing one's eras, event kinds or moon-hidden flag (CanAuthorDmOnly) —
// there is no co-Director grant to check until the calendar (and so the
// campaign's own DM-grant list) already exists.

// maxCalendarImportSize caps an uploaded calendar file. Calendar exports are
// JSON only (never a zip, unlike campaigns' own import/export — see
// internal/plugins/campaigns/export_handler.go's MaxImportZipSize), so a
// much smaller ceiling is appropriate; 10MB comfortably fits even a large
// calendar's full event history.
const maxCalendarImportSize = 10 * 1024 * 1024

// readCalendarImportFile reads and size-caps the "file" field of a
// multipart upload, shared by PreviewImportAPI and CreateFromImportAPI —
// mirrors campaigns.ExportHandler.ImportCampaign's own FormFile handling.
func readCalendarImportFile(c *echo.Context) ([]byte, error) {
	fh, err := c.FormFile("file")
	if err != nil {
		return nil, apperror.NewBadRequest("file upload required")
	}
	if fh.Size > maxCalendarImportSize {
		return nil, apperror.NewBadRequest(fmt.Sprintf("file too large, maximum %d MB", maxCalendarImportSize/(1024*1024)))
	}
	src, err := fh.Open()
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("open uploaded file: %w", err))
	}
	defer func() { _ = src.Close() }()
	data, err := io.ReadAll(io.LimitReader(src, maxCalendarImportSize+1))
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("read uploaded file: %w", err))
	}
	if int64(len(data)) > maxCalendarImportSize {
		return nil, apperror.NewBadRequest(fmt.Sprintf("file too large, maximum %d MB", maxCalendarImportSize/(1024*1024)))
	}
	return data, nil
}

// formIntPtr parses a multipart/form value as *int, or nil when absent or
// unparseable. An unparseable override is treated as "not supplied" (the
// value the import itself determined, or a validation error if it
// specified none, still governs) rather than a hard 400 on a field the
// wizard's own review step already validated client-side.
func formIntPtr(c *echo.Context, key string) *int {
	v := c.FormValue(key)
	if v == "" {
		return nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return nil
	}
	return &n
}

// presetSummary is one entry in ListPresetsAPI's response: enough to show a
// preset card without a second request per preset.
type presetSummary struct {
	Name         string       `json:"name"`
	CalendarName string       `json:"calendar_name"`
	Format       ImportFormat `json:"format"`
	MonthCount   int          `json:"month_count"`
	WeekdayCount int          `json:"weekday_count"`
}

// calendarImportResponse is CreateFromPresetAPI/CreateFromImportAPI's
// response shape: the created calendar plus any warnings the import
// produced (parse-time clamps, apply-time event-kind-slug fallbacks — see
// ImportResult.Warnings), so the wizard's confirmation step can show
// whatever didn't come through exactly as the source described it.
type calendarImportResponse struct {
	Calendar *Calendar `json:"calendar"`
	Warnings []string  `json:"warnings,omitempty"`
}

// ListPresetsAPI lists the shipped calendar presets. Owner only.
// GET /campaigns/:id/calendars/presets
func (h *Handler) ListPresetsAPI(c *echo.Context) error {
	names, err := PresetNames()
	if err != nil {
		return apperror.NewInternal(err)
	}
	summaries := make([]presetSummary, 0, len(names))
	for _, name := range names {
		ir, err := h.svc.PreviewPreset(c.Request().Context(), name)
		if err != nil {
			return err
		}
		summaries = append(summaries, presetSummary{
			Name:         name,
			CalendarName: ir.CalendarName,
			Format:       ir.Format,
			MonthCount:   len(ir.Months),
			WeekdayCount: len(ir.Weekdays),
		})
	}
	return c.JSON(http.StatusOK, summaries)
}

// PreviewPresetAPI parses one shipped preset without creating anything.
// Owner only.
// GET /campaigns/:id/calendars/presets/:name
func (h *Handler) PreviewPresetAPI(c *echo.Context) error {
	ir, err := h.svc.PreviewPreset(c.Request().Context(), c.Param("name"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, ir)
}

// CreateFromPresetAPI creates a new calendar from a shipped preset by name.
// Owner only. The wizard's Review step is expected to have already called
// PreviewPresetAPI and shown ir.Today for confirmation; current_month/
// current_day in the body are only REQUIRED when the preset itself left
// them unspecified — the Calendaria-format "elven" preset does (Calendaria
// has no day-level current-date concept at all, only a year — see
// parseCalendaria's own comment), so this is a real, exercised path, not a
// hypothetical one; the other three shipped presets are Chronicle-native
// exports that always specify a full current date. Same contract
// CreateFromImportAPI enforces for an upload that might.
// POST /campaigns/:id/calendars/presets/:name
func (h *Handler) CreateFromPresetAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	var req struct {
		CurrentYear  *int `json:"current_year"`
		CurrentMonth *int `json:"current_month"`
		CurrentDay   *int `json:"current_day"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	ir, err := h.svc.PreviewPreset(c.Request().Context(), c.Param("name"))
	if err != nil {
		return err
	}
	cal, err := h.svc.CreateCalendarFromImport(c.Request().Context(), cc.Campaign.ID, ir, CreateCalendarFromImportOptions{
		CurrentYear:  req.CurrentYear,
		CurrentMonth: req.CurrentMonth,
		CurrentDay:   req.CurrentDay,
	})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, calendarImportResponse{Calendar: cal, Warnings: ir.Warnings})
}

// PreviewImportAPI parses an uploaded calendar file without creating
// anything. Owner only.
// POST /campaigns/:id/calendars/import/preview (multipart, field "file")
func (h *Handler) PreviewImportAPI(c *echo.Context) error {
	data, err := readCalendarImportFile(c)
	if err != nil {
		return err
	}
	ir, err := h.svc.PreviewImport(c.Request().Context(), data)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, ir)
}

// CreateFromImportAPI creates a new calendar from an uploaded file. Owner
// only. current_year/current_month/current_day are ordinary multipart form
// fields alongside "file" — see CreateCalendarFromImportOptions's doc
// comment on when current_month/current_day are required.
// POST /campaigns/:id/calendars/import (multipart, field "file")
func (h *Handler) CreateFromImportAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	data, err := readCalendarImportFile(c)
	if err != nil {
		return err
	}
	ir, err := h.svc.PreviewImport(c.Request().Context(), data)
	if err != nil {
		return err
	}
	cal, err := h.svc.CreateCalendarFromImport(c.Request().Context(), cc.Campaign.ID, ir, CreateCalendarFromImportOptions{
		CurrentYear:  formIntPtr(c, "current_year"),
		CurrentMonth: formIntPtr(c, "current_month"),
		CurrentDay:   formIntPtr(c, "current_day"),
	})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, calendarImportResponse{Calendar: cal, Warnings: ir.Warnings})
}
