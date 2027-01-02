package posts

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/sanitize"
)

// EntityGate is the narrow cross-plugin seam the posts widget uses to honor
// entity visibility + campaign binding without importing the entities repo
// (plugin isolation). Implemented by an adapter over the entity service,
// wired in app/routes.go.
type EntityGate interface {
	// ResolveViewableEntity returns the entity's owning campaign ID and whether
	// the viewer (role, userID) may view it. A missing entity returns a
	// not-found error. Mirrors the entity Show page gate.
	ResolveViewableEntity(ctx context.Context, entityID string, role int, userID string) (campaignID string, canView bool, err error)
	// KeptFromPlayers reports whether the page's layout shows this kind of
	// block only to the Director's team.
	KeptFromPlayers(ctx context.Context, entityID, block string) (bool, error)
}

// EntityEditGate answers whether the caller may edit a page. The gate set
// with SetEntityGate must also satisfy it, or every write is refused.
type EntityEditGate interface {
	ResolveEditableEntity(ctx context.Context, entityID string, role int, userID string) (campaignID string, canView, canEdit bool, err error)
}

// Handler handles HTTP requests for entity post operations. Handlers are
// thin: bind request, call service, render response. No business logic.
type Handler struct {
	service    PostService
	entityGate EntityGate
	mentions   sanitize.MentionHider
}

// NewHandler creates a new post handler backed by the given service.
func NewHandler(service PostService) *Handler {
	return &Handler{service: service}
}

// SetEntityGate injects the entity-visibility gate. Called during app wiring.
// When set, the public list endpoint enforces entity privacy + campaign binding.
func (h *Handler) SetEntityGate(gate EntityGate) {
	h.entityGate = gate
}

// SetMentionHider injects the check that hides mentions of pages a reader
// can't open. Unset, every mention in a served post is hidden.
func (h *Handler) SetMentionHider(m sanitize.MentionHider) {
	h.mentions = m
}

// requireViewableEntity mirrors the entity Show page gate: the entity must
// belong to the URL campaign (kills the cross-campaign IDOR) and the caller
// must be able to view it (anon = RoleNone). Every post route runs it so a
// private or foreign entity's posts can be neither read nor changed.
func (h *Handler) requireViewableEntity(c *echo.Context, cc *campaigns.CampaignContext, entityID string) error {
	if h.entityGate == nil {
		// Fail closed: a missing gate must never serve ungated posts.
		return apperror.NewInternal(errors.New("posts: entity gate not configured"))
	}
	// Use cc.VisibilityRole(), not the raw cc.MemberRole (ADR-057): the raw
	// role would refuse a Co-DM a hidden page whose GM-only posts they may read.
	campaignID, canView, err := h.entityGate.ResolveViewableEntity(
		c.Request().Context(), entityID, int(cc.VisibilityRole()), auth.GetUserID(c))
	if err != nil {
		return err // NotFound for a missing entity; propagates real errors.
	}
	if campaignID != cc.Campaign.ID || !canView {
		return apperror.NewNotFound("entity not found")
	}
	return nil
}

// ListPosts returns all posts for an entity as JSON.
// GET /campaigns/:id/entities/:eid/posts
func (h *Handler) ListPosts(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")
	if entityID == "" {
		return apperror.NewBadRequest("entity ID is required")
	}

	if err := h.requireViewableEntity(c, cc, entityID); err != nil {
		return err
	}

	if kept, err := h.postsKept(c, cc, entityID); err != nil {
		return err
	} else if kept {
		return c.JSON(http.StatusOK, []Post{})
	}

	// The owner and Co-DMs see DM-only posts and their secrets; Scribes see
	// what players see.
	includeDMOnly := cc.CanAuthorDmOnly()

	posts, err := h.service.ListByEntity(c.Request().Context(), cc.Campaign.ID, entityID, includeDMOnly)
	if err != nil {
		return err
	}

	if posts == nil {
		posts = []Post{}
	}
	if !cc.CanAuthorDmOnly() {
		h.servePosts(c, cc, posts)
	}

	return c.JSON(http.StatusOK, posts)
}

// GetPostText returns one post's body, for the text editor to open.
// GET /campaigns/:id/entities/:eid/posts/:pid
func (h *Handler) GetPostText(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")
	postID := c.Param("pid")
	if entityID == "" || postID == "" {
		return apperror.NewBadRequest("entity and post ID are required")
	}
	if err := h.requireViewableEntity(c, cc, entityID); err != nil {
		return err
	}
	post, err := h.service.GetByID(c.Request().Context(), postID)
	if err != nil {
		return err
	}
	kept, err := h.postsKept(c, cc, entityID)
	if err != nil {
		return err
	}
	if kept || post.CampaignID != cc.Campaign.ID || post.EntityID != entityID || (post.IsPrivate && !cc.CanAuthorDmOnly()) {
		return apperror.NewNotFound("post not found")
	}

	locked := h.requirePostWrite(c, cc, post, true) != nil
	served := h.servedPost(c, cc, post)
	return c.JSON(http.StatusOK, PostText{Entry: served.Entry, EntryHTML: served.EntryHTML, Locked: locked})
}

// CreatePost creates a new post attached to an entity.
// POST /campaigns/:id/entities/:eid/posts
func (h *Handler) CreatePost(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")
	if entityID == "" {
		return apperror.NewBadRequest("entity ID is required")
	}

	if err := h.requireEditableEntity(c, cc, entityID); err != nil {
		return err
	}

	var req CreatePostRequest
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}
	if req.IsPrivate && !cc.CanAuthorDmOnly() {
		return apperror.NewForbidden(hideRefusal)
	}

	userID := auth.GetUserID(c)

	post, err := h.service.Create(c.Request().Context(), cc.Campaign.ID, entityID, userID, req.Name, req)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusCreated, h.servedPost(c, cc, post))
}

// UpdatePost updates a post's name, content, or visibility.
// PUT /campaigns/:id/entities/:eid/posts/:pid
func (h *Handler) UpdatePost(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")
	postID := c.Param("pid")
	if entityID == "" || postID == "" {
		return apperror.NewBadRequest("entity and post ID are required")
	}
	if err := h.requireEditableEntity(c, cc, entityID); err != nil {
		return err
	}

	// Verify post belongs to this campaign.
	existing, err := h.service.GetByID(c.Request().Context(), postID)
	if err != nil {
		return err
	}
	if existing.CampaignID != cc.Campaign.ID || existing.EntityID != entityID {
		return apperror.NewNotFound("post not found")
	}

	var req UpdatePostRequest
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}
	if req.EntryHTML == nil {
		req.EntryHTML = req.EditorHTML
	}
	textChange := req.Entry != nil || req.EntryHTML != nil
	if err := h.requirePostWrite(c, cc, existing, textChange); err != nil {
		return err
	}
	if req.IsPrivate != nil && *req.IsPrivate && !cc.CanAuthorDmOnly() {
		return apperror.NewForbidden(hideRefusal)
	}

	post, err := h.service.Update(c.Request().Context(), postID, req)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, h.servedPost(c, cc, post))
}

// DeletePost removes a post.
// DELETE /campaigns/:id/entities/:eid/posts/:pid
func (h *Handler) DeletePost(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")
	postID := c.Param("pid")
	if entityID == "" || postID == "" {
		return apperror.NewBadRequest("entity and post ID are required")
	}
	if err := h.requireEditableEntity(c, cc, entityID); err != nil {
		return err
	}

	// Verify post belongs to this campaign.
	existing, err := h.service.GetByID(c.Request().Context(), postID)
	if err != nil {
		return err
	}
	if existing.CampaignID != cc.Campaign.ID || existing.EntityID != entityID {
		return apperror.NewNotFound("post not found")
	}
	if err := h.requirePostWrite(c, cc, existing, true); err != nil {
		return err
	}

	if err := h.service.Delete(c.Request().Context(), postID); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// ReorderPosts updates the sort order for posts within an entity.
// PUT /campaigns/:id/entities/:eid/posts/reorder
func (h *Handler) ReorderPosts(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	entityID := c.Param("eid")
	if entityID == "" {
		return apperror.NewBadRequest("entity ID is required")
	}

	if err := h.requireEditableEntity(c, cc, entityID); err != nil {
		return err
	}

	var req ReorderPostsRequest
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}

	if err := h.service.Reorder(c.Request().Context(), cc.Campaign.ID, entityID, req.PostIDs); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// requireEditableEntity is requireViewableEntity for a write: the caller must
// also be allowed to edit the page, so a page shown to them view only cannot
// be changed through this widget. It fails closed when the gate cannot say.
func (h *Handler) requireEditableEntity(c *echo.Context, cc *campaigns.CampaignContext, entityID string) error {
	gate, ok := h.entityGate.(EntityEditGate)
	if !ok {
		return apperror.NewInternal(errors.New("posts: entity edit gate not configured"))
	}
	campaignID, canView, canEdit, err := gate.ResolveEditableEntity(
		c.Request().Context(), entityID, int(cc.VisibilityRole()), auth.GetUserID(c))
	if err != nil {
		return err
	}
	if campaignID != cc.Campaign.ID || !canView {
		return apperror.NewNotFound("entity not found")
	}
	if !canEdit {
		return apperror.NewForbidden("you can't edit this page")
	}
	kept, err := h.postsKept(c, cc, entityID)
	if err != nil {
		return err
	}
	if kept {
		return apperror.NewForbidden(keptRefusal)
	}
	return nil
}

// keptRefusal answers a write to posts the page doesn't show the writer.
const keptRefusal = "This page's posts are hidden from players, so only the owner or a Co-DM can change them."

// postsKept reports whether the page shows its posts only to the Director's
// team and the caller is not on it.
func (h *Handler) postsKept(c *echo.Context, cc *campaigns.CampaignContext, entityID string) (bool, error) {
	if cc.CanAuthorDmOnly() {
		return false, nil
	}
	return h.entityGate.KeptFromPlayers(c.Request().Context(), entityID, "posts")
}
