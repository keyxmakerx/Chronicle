package entities

import (
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/audit"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/sanitize"
)

// PageSafetyHandler serves a page's History panel and the campaign Trash.
// History is for owners and scribes (the people who can edit pages); the
// Trash is the owner's, like deleting.
type PageSafetyHandler struct {
	svc      PageSafetyService
	entities EntityService
	members  MemberLister
	audit    audit.AuditService
}

// SetAuditService records each restore from the Trash in the campaign's
// activity log. nil leaves restores unrecorded.
func (h *PageSafetyHandler) SetAuditService(svc audit.AuditService) { h.audit = svc }

// logRestore writes one restore to the activity log; a failure never undoes
// the restore.
func (h *PageSafetyHandler) logRestore(c *echo.Context, campaignID, kind, id, name string) {
	if h.audit == nil {
		return
	}
	if err := h.audit.Log(c.Request().Context(), &audit.AuditEntry{
		CampaignID: campaignID,
		UserID:     auth.GetUserID(c),
		Action:     audit.ActionTrashRestored,
		EntityType: kind,
		EntityID:   id,
		EntityName: name,
	}); err != nil {
		slog.Warn("audit log failed", slog.String("action", audit.ActionTrashRestored), slog.Any("error", err))
	}
}

// NewPageSafetyHandler creates the History/Trash handler. members may be nil;
// history then shows names without roles.
func NewPageSafetyHandler(svc PageSafetyService, entities EntityService, members MemberLister) *PageSafetyHandler {
	return &PageSafetyHandler{svc: svc, entities: entities, members: members}
}

// RegisterPageSafetyRoutes mounts History and Trash.
func RegisterPageSafetyRoutes(e *echo.Echo, h *PageSafetyHandler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService) {
	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
		withActorMiddleware,
	)
	scribe := campaigns.RequireRole(campaigns.RoleScribe)
	owner := campaigns.RequireRole(campaigns.RoleOwner)
	cg.GET("/entities/:eid/history", h.History, scribe)
	cg.POST("/entities/:eid/history/:vid/restore", h.RestoreVersion, scribe)
	cg.GET("/trash", h.Trash, owner)
	cg.POST("/trash/:eid/restore", h.RestoreFromTrash, owner)
	cg.POST("/trash/:kind/:tid/restore", h.RestoreOtherFromTrash, owner)
}

// pageInCampaign loads a live page the caller may see, so an id from another
// campaign, or a page hidden from this scribe, reads as not found. History
// holds every past text of the page, so it is gated like the page itself;
// edit says the caller must also be allowed to change it.
func (h *PageSafetyHandler) pageInCampaign(c *echo.Context, cc *campaigns.CampaignContext, edit bool) (*Entity, error) {
	ctx := c.Request().Context()
	entity, err := h.entities.GetByID(ctx, c.Param("eid"))
	if err != nil {
		return nil, err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return nil, apperror.NewNotFound("entity not found")
	}
	// VisibilityRole, as on the page itself, so a Co-DM sees what the owner sees.
	access, err := h.entities.CheckEntityAccess(ctx, entity.ID, int(cc.VisibilityRole()), auth.GetUserID(c))
	if err != nil || !access.CanView {
		return nil, apperror.NewNotFound("entity not found")
	}
	if edit && !access.CanEdit {
		return nil, apperror.NewForbidden("you can't edit this page")
	}
	return entity, nil
}

// History renders the History panel (GET .../entities/:eid/history?v=<id>).
// v picks the version whose changes are shown; the newest by default.
func (h *PageSafetyHandler) History(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	entity, err := h.pageInCampaign(c, cc, false)
	if err != nil {
		return err
	}
	// The panel is a fragment. A link followed in the browser lands on the
	// page, which opens its History panel as it loads.
	if !middleware.IsHTMX(c) {
		v := c.QueryParam("v")
		if v == "" {
			v = "1"
		}
		return c.Redirect(http.StatusSeeOther, "/campaigns/"+cc.Campaign.ID+"/entities/"+entity.ID+"?history="+url.QueryEscape(v))
	}
	ctx := c.Request().Context()
	versions, selected, err := h.svc.History(ctx, entity.ID, c.QueryParam("v"), h.redactFor(c, cc, entity))
	if err != nil {
		return err
	}
	data := HistoryPanelData{
		CampaignID: cc.Campaign.ID,
		Entity:     entity,
		Versions:   versions,
		Selected:   selected,
		ViewerID:   auth.GetUserID(c),
		Roles:      h.roleLabels(c, cc.Campaign.ID),
		Now:        time.Now(),
		// Only a link from the sheet's changes asks for the tab back; the
		// sheet history route checks access itself.
		SheetTab: c.QueryParam("sheet") == "1",
		Still:    c.QueryParam("sheet") == "1" || c.QueryParam("v") != "",
	}
	return middleware.Render(c, http.StatusOK, HistoryPanel(data))
}

// redactFor strips each past version the way the page is served to this
// reader: Director-only passages go, and a mention of a page they can't
// open reads "a hidden page". Text the page's layout keeps for the Director
// goes whole. The Owner and Co-DMs read versions whole.
func (h *PageSafetyHandler) redactFor(c *echo.Context, cc *campaigns.CampaignContext, page *Entity) func(*EntityVersion) {
	if cc.CanAuthorDmOnly() {
		return nil
	}
	kept := h.entities.KeptFromPlayers(c.Request().Context(), entryBlock, page)[page.ID]
	return func(v *EntityVersion) {
		if kept {
			v.Entry, v.EntryHTML = nil, nil
			return
		}
		entry, entryHTML := v.Entry, v.EntryHTML
		if entry != nil {
			t := sanitize.StripSecretsJSON(*entry)
			entry = &t
		}
		if entryHTML != nil {
			t := sanitize.StripSecretsHTML(*entryHTML)
			entryHTML = &t
		}
		// Fails closed: on an error every mention reads "a hidden page".
		if _, err := h.entities.HideUnviewableMentions(c.Request().Context(), cc.Campaign.ID, int(cc.VisibilityRole()), auth.GetUserID(c), entry, entryHTML); err != nil {
			slog.Warn("checking which mentioned pages a reader can open failed; all are hidden",
				slog.String("campaign_id", cc.Campaign.ID), slog.Any("error", err))
		}
		v.Entry, v.EntryHTML = entry, entryHTML
	}
}

// roleLabels maps member user ids to their role word ("scribe"), for the
// "Sam (scribe)" labels. Best-effort: a failed read just drops the roles.
func (h *PageSafetyHandler) roleLabels(c *echo.Context, campaignID string) map[string]string {
	out := map[string]string{}
	if h.members == nil {
		return out
	}
	members, err := h.members.ListMembers(c.Request().Context(), campaignID)
	if err != nil {
		return out
	}
	for _, m := range members {
		out[m.UserID] = m.Role.String()
	}
	return out
}

// RestoreVersion puts an old version back and reloads the page
// (POST .../entities/:eid/history/:vid/restore).
func (h *PageSafetyHandler) RestoreVersion(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	entity, err := h.pageInCampaign(c, cc, true)
	if err != nil {
		return err
	}
	// The editor's lock holds here too: a writer served the player copy may
	// not put back text over hidden parts (erasing them), nor text that has
	// hidden parts of its own (an older version may hold what is hidden now).
	if !cc.CanAuthorDmOnly() {
		if h.entities.KeptFromPlayers(c.Request().Context(), entryBlock, entity)[entity.ID] {
			return apperror.NewForbidden(entryLockedMessage)
		}
		v, err := h.svc.Version(c.Request().Context(), entity.ID, c.Param("vid"))
		if err != nil {
			return err
		}
		if h.hasHiddenParts(c, cc, entity.Entry, entity.EntryHTML) || h.hasHiddenParts(c, cc, v.Entry, v.EntryHTML) {
			return apperror.NewForbidden(entryLockedMessage)
		}
	}
	if err := h.svc.RestoreVersion(c.Request().Context(), entity.ID, c.Param("vid")); err != nil {
		return err
	}
	return middleware.HTMXRedirect(c, "/campaigns/"+cc.Campaign.ID+"/entities/"+entity.ID)
}

// Trash renders the campaign's Trash under Campaign settings (GET /campaigns/:id/trash).
func (h *PageSafetyHandler) Trash(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	ctx := c.Request().Context()
	items, err := h.svc.ListTrash(ctx, cc.Campaign.ID)
	if err != nil {
		return err
	}
	data := TrashPageData{
		CampaignID: cc.Campaign.ID,
		Items:      items,
		Retention:  h.svc.RetentionDays(ctx),
		ViewerID:   auth.GetUserID(c),
		Now:        time.Now(),
		Restored:   c.QueryParam("restored"),
		Others:     h.svc.ListOtherTrash(ctx, cc.Campaign.ID),
	}
	return middleware.Render(c, http.StatusOK, TrashPage(cc, data))
}

// RestoreFromTrash brings a page back (POST /campaigns/:id/trash/:eid/restore).
// The Undo toast calls it with fetch and gets JSON; the Trash page's button
// is an htmx form and gets the refreshed Trash.
func (h *PageSafetyHandler) RestoreFromTrash(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	item, err := h.svc.RestoreFromTrash(c.Request().Context(), cc.Campaign.ID, c.Param("eid"))
	if err != nil {
		return err
	}
	h.logRestore(c, cc.Campaign.ID, "entity", item.ID, item.Name)
	pageURL := "/campaigns/" + cc.Campaign.ID + "/entities/" + item.ID
	if middleware.IsHTMX(c) {
		return middleware.HTMXRedirect(c, "/campaigns/"+cc.Campaign.ID+"/trash?restored="+item.ID)
	}
	return c.JSON(http.StatusOK, map[string]any{"status": "ok", "id": item.ID, "name": item.Name, "url": pageURL})
}

// RestoreOtherFromTrash brings back a picture, game night or map
// (POST /campaigns/:id/trash/:kind/:tid/restore). The Undo toast gets JSON
// with the link; the Trash page's button opens the restored thing.
func (h *PageSafetyHandler) RestoreOtherFromTrash(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	item, link, err := h.svc.RestoreOther(c.Request().Context(), cc.Campaign.ID, c.Param("kind"), c.Param("tid"))
	if err != nil {
		return err
	}
	h.logRestore(c, cc.Campaign.ID, item.Kind, item.ID, item.Name)
	// The link comes from the kind's own adapter; anything that isn't a
	// path in this campaign falls back to the Trash rather than redirecting
	// somewhere else.
	if !strings.HasPrefix(link, "/campaigns/"+cc.Campaign.ID+"/") {
		link = "/campaigns/" + cc.Campaign.ID + "/trash"
	}
	if middleware.IsHTMX(c) {
		return middleware.HTMXRedirect(c, link)
	}
	return c.JSON(http.StatusOK, map[string]any{"status": "ok", "id": c.Param("tid"), "url": link})
}

// hasHiddenParts reports whether this viewer's copy of the text would leave
// something out: a GM-only block or a mention of a page they can't open. A
// failed mention check counts as hidden. The texts are not changed.
func (h *PageSafetyHandler) hasHiddenParts(c *echo.Context, cc *campaigns.CampaignContext, entry, entryHTML *string) bool {
	if sanitize.HasSecrets(deref(entry), deref(entryHTML)) {
		return true
	}
	if len(sanitize.MentionIDs(deref(entry))) == 0 && len(sanitize.MentionIDs(deref(entryHTML))) == 0 {
		return false
	}
	e, html := deref(entry), deref(entryHTML)
	n, err := h.entities.HideUnviewableMentions(c.Request().Context(), cc.Campaign.ID, int(cc.VisibilityRole()), auth.GetUserID(c), &e, &html)
	return err != nil || n > 0
}
