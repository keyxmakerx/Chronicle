// The binding HTTP surface: the only Echo-aware code in the widgetbindings
// plugin; the Service stays Echo-free. Handlers are thin: collect inputs,
// call the Service, render the generic picker fragment (or, after a mutation,
// the widget's block for an in-place swap).
//
// SECURITY: the host's campaign always comes from the route's campaign
// context, never the request body; the Service re-checks the instance is
// in-campaign (no DB FK to lean on). host_type/widget_type are validated
// against the app-code namespace (registry + IsValidHostType), never a DB
// enum.
package widgetbindings

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// Handler serves the create-or-pick binding UI + bind/create/unbind mutations.
type Handler struct {
	svc      Service
	registry *Registry
	pages    PageAccess
}

// PageAccess answers whether a member may see and edit one page of the
// campaign. visibilityRole is CampaignContext.VisibilityRole. A page outside
// the campaign is not seen.
type PageAccess interface {
	PageAccess(ctx context.Context, campaignID, pageID string, visibilityRole int, userID string) (canView, canEdit bool, err error)
}

// SetPageAccess wires the page check a Scribe's binding change passes. Unwired,
// only the owner and Co-DMs can change a page's bindings.
func (h *Handler) SetPageAccess(p PageAccess) { h.pages = p }

// NewHandler builds the binding handler over the service + widget-type registry.
func NewHandler(svc Service, registry *Registry) *Handler {
	return &Handler{svc: svc, registry: registry}
}

// pickerData is the generic picker fragment's view model.
type pickerData struct {
	CampaignID   string
	HostType     string
	HostID       string
	EntityTypeID string
	WidgetType   string
	WidgetLabel  string
	Instances    []InstanceRef
	CurrentID    string // the resolved instance (highlight)
	Source       string // own | entity_type | default | none
	CSRFToken    string
	// CanCreate shows the create-new form: making a new instance is the DM
	// team's.
	CanCreate bool
}

// hostFrom builds a campaign-scoped HostRef from the route context + the given
// host fields. CampaignID is authoritative from the route (never the body).
func hostFrom(cc *campaigns.CampaignContext, hostType, hostID, entityTypeID string) HostRef {
	return HostRef{CampaignID: cc.Campaign.ID, Type: hostType, ID: hostID, EntityTypeID: entityTypeID}
}

// PickerAPI renders the picker fragment (Scribe+):
// GET /campaigns/:id/bindings/picker?host_type=&host_id=&widget_type=&entity_type_id=
func (h *Handler) PickerAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil || cc.Campaign == nil {
		return apperror.NewMissingContext()
	}
	hostType := c.QueryParam("host_type")
	hostID := c.QueryParam("host_id")
	widgetType := c.QueryParam("widget_type")
	entityTypeID := c.QueryParam("entity_type_id")

	wt, ok := h.validate(hostType, hostID, widgetType)
	if !ok {
		return apperror.NewBadRequest("unknown host or widget type")
	}

	ctx := c.Request().Context()
	role := cc.VisibilityRole()
	instances, err := wt.ListInstances(WithViewer(ctx, auth.GetUserID(c)), cc.Campaign.ID, role)
	if err != nil {
		// A widget type that can't list its instances (ErrNotImplemented) gives
		// an empty list, not a 500; the fragment still renders its controls.
		instances = nil
	}

	host := hostFrom(cc, hostType, hostID, entityTypeID)
	res, _ := h.svc.Resolve(ctx, host, widgetType)

	return middleware.Render(c, http.StatusOK, bindingPicker(pickerData{
		CampaignID:   cc.Campaign.ID,
		HostType:     hostType,
		HostID:       hostID,
		EntityTypeID: entityTypeID,
		WidgetType:   widgetType,
		WidgetLabel:  widgetLabel(widgetType),
		Instances:    instances,
		CurrentID:    res.InstanceID,
		Source:       res.Source,
		CSRFToken:    middleware.GetCSRFToken(c),
		CanCreate:    cc.CanAuthorDmOnly(),
	}))
}

// BindAPI binds a host to an existing instance (Scribe+):
// POST /campaigns/:id/bindings {host_type, host_id, widget_type, instance_id}
func (h *Handler) BindAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil || cc.Campaign == nil {
		return apperror.NewMissingContext()
	}
	hostType := c.FormValue("host_type")
	hostID := c.FormValue("host_id")
	widgetType := c.FormValue("widget_type")
	instanceID := c.FormValue("instance_id")
	wt, ok := h.validate(hostType, hostID, widgetType)
	if !ok {
		return apperror.NewBadRequest("unknown host or widget type")
	}
	if err := h.requireHostWrite(c, cc, hostType, hostID); err != nil {
		return err
	}
	if err := h.requirePickable(c, cc, wt, instanceID); err != nil {
		return err
	}
	host := hostFrom(cc, hostType, hostID, c.FormValue("entity_type_id"))
	if err := h.svc.Bind(c.Request().Context(), host, widgetType, instanceID); err != nil {
		return err
	}
	return h.swapHostBlock(c, cc, wt, host, widgetType)
}

// CreateBindAPI creates a new instance then binds it (owner or Co-DM):
// POST /campaigns/:id/bindings/create {host_type, host_id, widget_type, name, ...}
func (h *Handler) CreateBindAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil || cc.Campaign == nil {
		return apperror.NewMissingContext()
	}
	hostType := c.FormValue("host_type")
	hostID := c.FormValue("host_id")
	widgetType := c.FormValue("widget_type")
	wt, ok := h.validate(hostType, hostID, widgetType)
	if !ok {
		return apperror.NewBadRequest("unknown host or widget type")
	}
	// Making a new map or timeline is the DM team's, as on those apps' own
	// pages; a Scribe picks from what exists.
	if !cc.CanAuthorDmOnly() {
		return apperror.NewForbidden("only the owner or a Co-DM can create one here")
	}
	ctx := c.Request().Context()
	instanceID, err := wt.CreateInstance(ctx, cc.Campaign.ID, CreateInput{Name: c.FormValue("name")})
	if err != nil {
		return err
	}
	host := hostFrom(cc, hostType, hostID, c.FormValue("entity_type_id"))
	if err := h.svc.Bind(ctx, host, widgetType, instanceID); err != nil {
		return err
	}
	return h.swapHostBlock(c, cc, wt, host, widgetType)
}

// UnbindAPI removes a host's binding, reverting to the default (Scribe+):
// DELETE /campaigns/:id/bindings?host_type=&host_id=&widget_type=
func (h *Handler) UnbindAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil || cc.Campaign == nil {
		return apperror.NewMissingContext()
	}
	hostType := c.QueryParam("host_type")
	hostID := c.QueryParam("host_id")
	widgetType := c.QueryParam("widget_type")
	entityTypeID := c.QueryParam("entity_type_id")
	wt, ok := h.validate(hostType, hostID, widgetType)
	if !ok {
		return apperror.NewBadRequest("unknown host or widget type")
	}
	// Keep entity_type_id so the post-unbind re-Resolve can still surface an
	// inherited entity-type template binding (the precedence rung below "own").
	if err := h.requireHostWrite(c, cc, hostType, hostID); err != nil {
		return err
	}
	host := hostFrom(cc, hostType, hostID, entityTypeID)
	if err := h.svc.Unbind(c.Request().Context(), host, widgetType); err != nil {
		return err
	}
	return h.swapHostBlock(c, cc, wt, host, widgetType)
}

// requireHostAccess refuses a Scribe changing what the campaign home or a
// whole category shows; those belong to the DM team. A single page stays
// open to Scribes.
func requireHostAccess(cc *campaigns.CampaignContext, hostType string) error {
	if hostType != HostTypeEntity && !cc.CanAuthorDmOnly() {
		return apperror.NewForbidden("only the owner or a Co-DM can change this")
	}
	return nil
}

// requireHostWrite is requireHostAccess plus, for a Scribe, the page rule every
// other Scribe page write keeps (ADR-070): a page they can't see answers 404
// and one they can't edit 403.
func (h *Handler) requireHostWrite(c *echo.Context, cc *campaigns.CampaignContext, hostType, hostID string) error {
	if err := requireHostAccess(cc, hostType); err != nil {
		return err
	}
	if cc.CanAuthorDmOnly() {
		return nil
	}
	if h.pages == nil {
		return apperror.NewForbidden("only the owner or a Co-DM can change this")
	}
	view, edit, err := h.pages.PageAccess(c.Request().Context(), cc.Campaign.ID, hostID, cc.VisibilityRole(), auth.GetUserID(c))
	if err != nil || !view {
		return apperror.NewNotFound("page not found")
	}
	if !edit {
		return apperror.NewForbidden("you can't edit this page")
	}
	return nil
}

// requirePickable holds a Scribe to the instances their picker lists, so a
// map, timeline or calendar hidden from them can't be put on a page by id.
func (h *Handler) requirePickable(c *echo.Context, cc *campaigns.CampaignContext, wt WidgetType, instanceID string) error {
	if cc.CanAuthorDmOnly() {
		return nil
	}
	list, err := wt.ListInstances(WithViewer(c.Request().Context(), auth.GetUserID(c)), cc.Campaign.ID, cc.VisibilityRole())
	if err != nil {
		return apperror.NewNotFound("that one couldn't be found")
	}
	for _, in := range list {
		if in.ID == instanceID {
			return nil
		}
	}
	return apperror.NewNotFound("that one couldn't be found")
}

// validate checks the host_type + widget_type against the app-code namespaces
// (no DB enum) and returns the resolved WidgetType.
func (h *Handler) validate(hostType, hostID, widgetType string) (WidgetType, bool) {
	if hostID == "" || !IsValidHostType(hostType) {
		return nil, false
	}
	wt, ok := h.registry.Get(widgetType)
	return wt, ok
}

// swapHostBlock re-resolves the host's binding and renders the widget's
// block for an in-place HTMX swap. The widget plugin owns the block
// template; this delegates rendering through the registry (RenderBlock) so
// the binding plugin imports no widget plugin. The rendered fragment is
// wrapped in BlockHost, so the outerHTML swap the picker targets replaces
// the block in place. Defensive fallback: if a widget can't render (nil
// component), reload.
func (h *Handler) swapHostBlock(c *echo.Context, cc *campaigns.CampaignContext, wt WidgetType, host HostRef, widgetType string) error {
	ctx := c.Request().Context()
	res, _ := h.svc.Resolve(ctx, host, widgetType)
	comp := wt.RenderBlock(ctx, BlockRenderContext{
		CC:         cc,
		HostID:     host.ID,
		UserID:     auth.GetUserID(c),
		CSRFToken:  middleware.GetCSRFToken(c),
		Role:       cc.VisibilityRole(),
		Resolution: res,
	})
	if comp == nil {
		return reloadHost(c)
	}
	return middleware.Render(c, http.StatusOK, comp)
}

// reloadHost signals the client to do a full reload — the defensive fallback
// when a widget can't produce a swap fragment.
func reloadHost(c *echo.Context) error {
	c.Response().Header().Set("HX-Refresh", "true")
	return c.NoContent(http.StatusOK)
}

// widgetLabel is a small display label for the picker header.
func widgetLabel(slug string) string {
	switch slug {
	case "calendar":
		return "calendar"
	case "worldstate":
		return "world-state calendar"
	case "timeline":
		return "timeline"
	case "map":
		return "map"
	default:
		return slug
	}
}
