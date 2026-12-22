package entities

import (
	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// RegisterRoutes sets up all entity-related routes on the given Echo instance.
// Entity routes are scoped to a campaign and require campaign membership.
// CRUD permissions: Player can view, Scribe can create/edit, Owner can delete.
// A Scribe edits only the pages they can see and edit (requirePageWrite).
// View routes use AllowPublicCampaignAccess so public campaigns are browseable
// without authentication.
func RegisterRoutes(e *echo.Echo, h *Handler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService) {
	// Authenticated routes: create, edit, delete, API mutations.
	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
		withActorMiddleware,
	)

	// The page body without chrome, for the DM Screen to open over itself. The
	// handler applies the DM team's rule and limits it to Adventures pages, and
	// answers 404 (not 403) to everyone else so the route confirms nothing.
	cg.GET("/entities/:eid/sheet", h.Sheet)

	// Entry API (JSON endpoints for editor widget). Below Scribe the save
	// admits only the player who claimed the page (authorizeOwnPageWrite).
	cg.GET("/entities/:eid/entry", h.GetEntry, campaigns.RequireRole(campaigns.RolePlayer))
	cg.PUT("/entities/:eid/entry", h.UpdateEntryAPI, campaigns.RequireRole(campaigns.RolePlayer), h.requireOwnPageOrPageWrite)

	// Player notes API (player-facing content, synced as a separate Foundry page).
	cg.GET("/entities/:eid/player-notes", h.GetPlayerNotes, campaigns.RequireRole(campaigns.RolePlayer))
	cg.PUT("/entities/:eid/player-notes", h.UpdatePlayerNotesAPI, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)

	// Fields API (JSON endpoints for attributes widget).
	cg.GET("/entities/:eid/fields", h.GetFieldsAPI, campaigns.RequireRole(campaigns.RolePlayer))
	// Player-admitted on purpose: the handler lets only a claimed owner through,
	// and only for the identity allowlist (identity_edit.go).
	cg.PUT("/entities/:eid/fields", h.UpdateFieldsAPI, campaigns.RequireRole(campaigns.RolePlayer))
	cg.PUT("/entities/:eid/field-overrides", h.UpdateFieldOverridesAPI, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)
	cg.DELETE("/entities/:eid/field-overrides", h.ResetFieldOverridesAPI, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)

	// Per-entity permissions API, for the DM team: the owner and co-DMs, who
	// already see every page and so decide who else may.
	dmTeam := campaigns.RequireCapability(func(cc *campaigns.CampaignContext) bool {
		return cc.CanAuthorDmOnly()
	}, "only the campaign owner or a member with DM access may do this")
	cg.GET("/entities/:eid/permissions", h.GetPermissionsAPI, dmTeam)
	cg.PUT("/entities/:eid/permissions", h.SetPermissionsAPI, dmTeam)
	cg.GET("/entities/members", h.GetMembersAPI, dmTeam)

	// Image API. The picture, like the description, is also the claiming
	// player's to change; the cover stays with Scribes.
	cg.PUT("/entities/:eid/image", h.UpdateImageAPI, campaigns.RequireRole(campaigns.RolePlayer), h.requireOwnPageOrPageWrite)
	cg.PUT("/entities/:eid/cover-image", h.UpdateCoverImageAPI, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)

	// A page's version for one era: making, removing and other eras are the
	// GM's. Its reads sit with the public widget reads below.
	cg.POST("/entities/:eid/eras/:eraID", h.CreateEraVersionAPI, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)
	cg.PATCH("/entities/:eid/eras/:eraID", h.UpdateEraIdentityAPI, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)
	cg.DELETE("/entities/:eid/eras/:eraID", h.DeleteEraVersionAPI, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)
	cg.PUT("/entities/:eid/eras/:eraID/image", h.UpdateEraImageAPI, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)
	cg.PUT("/entities/:eid/eras/:eraID/entry", h.UpdateEraEntryAPI, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)
	cg.PUT("/entities/:eid/eras/:eraID/fields", h.UpdateEraFieldsAPI, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)

	// Inline metadata API (Scribe+): name, descriptor, parent, privacy.
	// Player-admitted like /fields: a claimed owner may send {name} only.
	cg.PUT("/entities/:eid/metadata", h.UpdateMetadataAPI, campaigns.RequireRole(campaigns.RolePlayer))

	// Popup preview config API (Scribe+).
	cg.PUT("/entities/:eid/popup-config", h.UpdatePopupConfigAPI, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)

	// Auto-linking API (Scribe+, used by editor widget).
	cg.GET("/entity-names", h.EntityNamesAPI, campaigns.RequireRole(campaigns.RoleScribe))

	// Entity aliases API (Scribe+ for write, Player+ for read).
	cg.GET("/entities/:eid/aliases", h.GetAliasesAPI, campaigns.RequireRole(campaigns.RolePlayer))
	cg.PUT("/entities/:eid/aliases", h.SetAliasesAPI, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)

	// Scribe routes (create/edit).
	cg.GET("/entities/new", h.NewForm, campaigns.RequireRole(campaigns.RoleScribe))
	cg.POST("/entities", h.Create, campaigns.RequireRole(campaigns.RoleScribe))
	cg.POST("/entities/quick-create", h.QuickCreateAPI, campaigns.RequireRole(campaigns.RoleScribe))
	cg.GET("/entities/types", h.EntityTypesAPI, campaigns.RequireRole(campaigns.RolePlayer))
	cg.GET("/entities/:eid/edit", h.EditForm, campaigns.RequireRole(campaigns.RoleScribe))
	cg.POST("/entities/:eid/clone", h.Clone, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)
	// Extra places a page is listed in the page tree (Scribe, and the page's own edit check).
	cg.POST("/entities/:eid/places", h.AddPlaceAPI, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)
	cg.DELETE("/entities/:eid/places/:pid", h.RemovePlaceAPI, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)
	cg.PUT("/entities/:eid", h.Update, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)
	cg.PUT("/entities/:eid/reorder", h.ReorderAPI, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)
	cg.POST("/entities/bulk-move", h.BulkMoveAPI, campaigns.RequireRole(campaigns.RoleScribe))
	cg.POST("/entities/bulk-type", h.BulkChangeTypeAPI, campaigns.RequireRole(campaigns.RoleScribe))
	cg.POST("/entities/bulk-tags", h.BulkTagsAPI, campaigns.RequireRole(campaigns.RoleScribe))
	cg.POST("/entities/bulk-visibility", h.BulkVisibilityAPI, campaigns.RequireRole(campaigns.RoleScribe))
	cg.POST("/entities/bulk-delete", h.BulkDeleteAPI, campaigns.RequireRole(campaigns.RoleOwner))

	// The Family tree block's Edit tab: Director only (owner or granted
	// co-Director), not a Scribe. The handler's service checks again.
	cg.GET("/entities/:eid/family/candidates", h.FamilyCandidatesAPI, RequireFamilyDirector())
	cg.POST("/entities/:eid/family", h.FamilyEditAPI, RequireFamilyDirector())

	// A shop good becomes a full page: Director only.
	cg.POST("/entities/:eid/full-page", h.MakeFullPageAPI, campaigns.RequireCapability((*campaigns.CampaignContext).CanAuthorDmOnly, "only the Director can make a shop good a full page"))

	// Saved filter presets (per-user tag filter combos, Player+).
	cg.GET("/saved-filters", h.ListSavedFiltersAPI, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/saved-filters", h.CreateSavedFilterAPI, campaigns.RequireRole(campaigns.RolePlayer))
	cg.DELETE("/saved-filters/:fid", h.DeleteSavedFilterAPI, campaigns.RequireRole(campaigns.RolePlayer))

	// Favorites (per-user bookmarks, Player+).
	cg.POST("/entities/:eid/favorite", h.ToggleFavoriteAPI, campaigns.RequireRole(campaigns.RolePlayer))
	cg.GET("/favorites", h.ListFavoritesAPI, campaigns.RequireRole(campaigns.RolePlayer))
	cg.GET("/favorite-ids", h.FavoriteIDsAPI, campaigns.RequireRole(campaigns.RolePlayer))

	// Player Character Experience (CH2 + CH3).
	// /me — per-campaign player landing page listing the caller's characters.
	cg.GET("/me", h.MyCharacters, campaigns.RequireRole(campaigns.RolePlayer))
	// Claim flow: any campaign member can claim an unclaimed character.
	// Type-shape gate (only character-shaped entity_types) lives in the
	// service so the route surface stays uniform.
	cg.POST("/entities/:eid/claim", h.ClaimEntity, campaigns.RequireRole(campaigns.RolePlayer))
	// Owner picks which page types the Characters page lists as the party and
	// as NPCs.
	cg.POST("/characters/lists", h.UpdateCharacterLists, campaigns.RequireRole(campaigns.RoleOwner))
	// Staff keep the Players list: who plays which character, and
	// which characters are on it.
	// When players may change their hero's picks, reopening one hero, and
	// answering a player's ask with not now: the handlers admit the Director
	// team only.
	cg.POST("/characters/hero-changes", h.SaveHeroChanges, campaigns.RequireRole(campaigns.RoleScribe))
	cg.POST("/characters/hero-changes/:eid/reopen", h.ReopenHeroChanges, campaigns.RequireRole(campaigns.RoleScribe))
	cg.POST("/characters/hero-changes/:eid/not-now", h.NotNowHeroChanges, campaigns.RequireRole(campaigns.RoleScribe))
	// A hero's player asks for more time once its picks have shut; the
	// handler admits only the player who holds the hero.
	cg.POST("/entities/:eid/hero-changes/ask", h.AskHeroChanges, campaigns.RequireRole(campaigns.RolePlayer))
	// A hero's player reads its change window and asks the creator what its
	// picks would change; both answer 404 to anyone else.
	cg.GET("/entities/:eid/hero-changes", h.HeroChangesAPI, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/entities/:eid/hero-build", h.HeroBuildAPI, campaigns.RequireRole(campaigns.RolePlayer))
	// Sheet history: the routes admit Players; the handlers answer 404 to anyone
	// the Director has not given access (sheet_history_handler.go).
	cg.GET("/entities/:eid/sheet-history", h.SheetHistory, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/entities/:eid/sheet-history/access", h.SetSheetHistoryAccess, campaigns.RequireRole(campaigns.RoleScribe))
	cg.POST("/entities/:eid/sheet-history/:hid/undo", h.UndoSheetChange, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/entities/:eid/sheet-history/:hid/back", h.SheetBackTo, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/characters/sheet-changes/:rid/approve", h.ApproveSheetChange, campaigns.RequireRole(campaigns.RoleScribe))
	cg.POST("/characters/sheet-changes/:rid/turn-down", h.TurnDownSheetChange, campaigns.RequireRole(campaigns.RoleScribe))
	cg.POST("/characters/owner", h.SetCharacterOwner, campaigns.RequireRole(campaigns.RoleScribe))
	cg.POST("/characters/playable", h.SetCharacterPlayable, campaigns.RequireRole(campaigns.RoleScribe))
	// Which of its category's layouts a page wears; the handler admits the
	// Director team only.
	cg.PUT("/entities/:eid/layout", h.SetPageLayoutAPI, campaigns.RequireRole(campaigns.RolePlayer))
	cg.GET("/characters/players/search", h.SearchRosterFinder, campaigns.RequireRole(campaigns.RoleScribe))
	// Hero creator: staff make heroes for the table, players their own when
	// the owner allows claiming (checked in the handler).
	cg.GET("/characters/new", h.NewHero, campaigns.RequireRole(campaigns.RolePlayer))
	cg.GET("/characters/new/plan", h.HeroPlanAPI, campaigns.RequireRole(campaigns.RolePlayer), middleware.RulesGzip())
	cg.GET("/characters/new/terms", h.HeroTermsAPI, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/characters/new", h.CreateHero, campaigns.RequireRole(campaigns.RolePlayer))
	cg.GET("/characters/entries", h.OwnEntries, campaigns.RequireRole(campaigns.RolePlayer))
	// Practice heroes: saved creator results that are not pages. Each handler
	// answers 404 to anyone who may not make or open one; the service holds the
	// maker and Director rules, and only Directors answer an ask.
	cg.GET("/characters/practice/new", h.PracticeNew, campaigns.RequireRole(campaigns.RolePlayer))
	cg.GET("/characters/practice/plan", h.PracticePlanAPI, campaigns.RequireRole(campaigns.RolePlayer), middleware.RulesGzip())
	cg.GET("/characters/practice/terms", h.PracticeTermsAPI, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/characters/practice", h.PracticeCreate, campaigns.RequireRole(campaigns.RolePlayer))
	cg.GET("/characters/practice/:pid", h.PracticeShow, campaigns.RequireRole(campaigns.RolePlayer))
	cg.PUT("/characters/practice/:pid", h.PracticeUpdate, campaigns.RequireRole(campaigns.RolePlayer))
	cg.DELETE("/characters/practice/:pid", h.PracticeDelete, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/characters/practice/:pid/ask", h.PracticeAsk, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/characters/practice/:pid/allow", h.PracticeAllow, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/characters/practice/:pid/decline", h.PracticeDecline, campaigns.RequireRole(campaigns.RolePlayer))
	// Owner reassignment: Scribe+ only. Pass owner_user_id=null to clear.
	cg.PUT("/entities/:eid/owner", h.AssignOwner, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)
	// Companions: the Director ties a page to a hero (it then follows the hero's
	// player). The routes are always registered; the handlers answer 404
	// while the feature is off (the companion schema degraded, or
	// player character claiming switched off for the campaign).
	cg.PUT("/entities/:eid/companion-of", h.SetCompanionOf, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)
	cg.GET("/entities/:eid/companion", h.CompanionPanel, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)
	cg.GET("/entities/:eid/companion/search", h.CompanionSearch, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)
	cg.GET("/entities/:eid/companion/ask", h.CompanionAsk, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)
	// Map assignment for the per-entity Map Editor block: Scribe+ only.
	// Pass map_id=null (or empty string) to unassign.
	cg.PUT("/entities/:eid/map", h.AssignMap, campaigns.RequireRole(campaigns.RoleScribe), h.requirePageWrite)

	// Sidebar node (pure folder) routes (Scribe+ for create/reorder, Owner for delete).
	cg.POST("/sidebar-nodes", h.CreateSidebarNodeAPI, campaigns.RequireRole(campaigns.RoleScribe))
	cg.PUT("/sidebar-nodes/:nid", h.RenameSidebarNodeAPI, campaigns.RequireRole(campaigns.RoleScribe))
	cg.PUT("/sidebar-nodes/:nid/reorder", h.ReorderSidebarNodeAPI, campaigns.RequireRole(campaigns.RoleScribe))
	cg.DELETE("/sidebar-nodes/:nid", h.DeleteSidebarNodeAPI, campaigns.RequireRole(campaigns.RoleOwner))
	// How a category, folder or page orders the rows inside it, and moving a
	// row among its siblings when that order is by hand (Scribe+; a page
	// also needs its own edit check, made in the handler).
	cg.PUT("/sidebar-order", h.SetSidebarOrderAPI, campaigns.RequireRole(campaigns.RoleScribe))
	cg.PUT("/sidebar-order/move", h.MoveSidebarRowAPI, campaigns.RequireRole(campaigns.RoleScribe))
	cg.PUT("/sidebar-pins", h.SetSidebarPinAPI, campaigns.RequireRole(campaigns.RolePlayer))

	// Sub-category type reorder (Owner only): dense re-sequence of a sub-type
	// among its parent's children. Owner-gated to match every other
	// entity-type mutation below: reordering the type taxonomy is structural
	// campaign configuration, not per-page content a Scribe edits.
	cg.PUT("/entity-types/:etid/reorder", h.ReorderEntityTypeAPI, campaigns.RequireRole(campaigns.RoleOwner))

	// Owner routes.
	cg.DELETE("/entities/:eid", h.Delete, campaigns.RequireRole(campaigns.RoleOwner))

	// Entity type management (Owner only).
	cg.GET("/entity-types", h.EntityTypesPage, campaigns.RequireRole(campaigns.RoleOwner))
	cg.POST("/entity-types", h.CreateEntityType, campaigns.RequireRole(campaigns.RoleOwner))
	cg.PUT("/entity-types/:etid", h.UpdateEntityTypeAPI, campaigns.RequireRole(campaigns.RoleOwner))
	cg.DELETE("/entity-types/:etid", h.DeleteEntityType, campaigns.RequireRole(campaigns.RoleOwner))

	// Template editor (Owner only) — standalone, kept for backward compat.
	cg.GET("/entity-types/:etid/template", h.TemplateEditor, campaigns.RequireRole(campaigns.RoleOwner))

	// Unified entity type configuration (Owner only).
	cg.GET("/entity-types/:etid/config", h.EntityTypeConfig, campaigns.RequireRole(campaigns.RoleOwner))
	// Customize Hub fragment: identity + category dashboard for one entity type.
	cg.GET("/entity-types/:etid/customize", h.EntityTypeCustomizeFragment, campaigns.RequireRole(campaigns.RoleOwner))
	// Customize Hub fragment: attributes field editor (used in Extensions tab).
	cg.GET("/entity-types/:etid/attributes-fragment", h.EntityTypeAttributesFragment, campaigns.RequireRole(campaigns.RoleOwner))
	// Customize's category workspace: the tabs that still use today's editors.
	cg.GET("/entity-types/:etid/customize-tab/:tab", h.EntityTypeCustomizeTab, campaigns.RequireRole(campaigns.RoleOwner))
	// A game system's one-time field switch for a category (field_switch.go).
	cg.POST("/entity-types/:etid/field-switch", h.AcceptFieldSwitch, campaigns.RequireRole(campaigns.RoleOwner))
	cg.POST("/entity-types/:etid/field-switch/back", h.SwitchFieldsBack, campaigns.RequireRole(campaigns.RoleOwner))
	cg.POST("/entity-types/:etid/field-switch/dismiss", h.DismissFieldSwitch, campaigns.RequireRole(campaigns.RoleOwner))

	// Block types API — returns available block types filtered by campaign addons.
	cg.GET("/entity-types/block-types", h.BlockTypesAPI, campaigns.RequireRole(campaigns.RoleOwner))

	// Content template routes are registered separately via RegisterContentTemplateRoutes.

	// Entity type layout/color/dashboard API (Owner only).
	cg.GET("/entity-types/:etid/layout", h.GetEntityTypeLayout, campaigns.RequireRole(campaigns.RoleOwner))
	cg.PUT("/entity-types/:etid/layout", h.UpdateEntityTypeLayout, campaigns.RequireRole(campaigns.RoleOwner))
	cg.GET("/entity-types/placement", h.BlockPlacementAPI, campaigns.RequireRole(campaigns.RoleOwner))
	cg.POST("/entity-types/:etid/layout/blocks", h.AppendLayoutBlock, campaigns.RequireRole(campaigns.RoleOwner))
	cg.POST("/entity-types/:etid/layout-preview", h.LayoutPreview, campaigns.RequireRole(campaigns.RoleOwner))
	cg.POST("/entity-types/:etid/home-preview", h.CategoryHomePreview, campaigns.RequireRole(campaigns.RoleOwner))
	cg.PUT("/entity-types/:etid/color", h.UpdateEntityTypeColor, campaigns.RequireRole(campaigns.RoleOwner))
	cg.PUT("/entity-types/:etid/dashboard", h.UpdateEntityTypeDashboard, campaigns.RequireRole(campaigns.RoleOwner))

	// Category dashboard layout API (Owner only).
	cg.GET("/entity-types/:etid/dashboard-layout", h.GetCategoryDashboardLayout, campaigns.RequireRole(campaigns.RoleOwner))
	cg.PUT("/entity-types/:etid/dashboard-layout", h.UpdateCategoryDashboardLayout, campaigns.RequireRole(campaigns.RoleOwner))
	cg.DELETE("/entity-types/:etid/dashboard-layout", h.ResetCategoryDashboardLayout, campaigns.RequireRole(campaigns.RoleOwner))

	// Public-capable view routes: use AllowPublicCampaignAccess so that
	// public campaigns can be browsed without logging in.
	pub := e.Group("/campaigns/:id",
		auth.OptionalAuth(authSvc),
		campaigns.AllowPublicCampaignAccess(campaignSvc),
	)
	pub.GET("/entities", h.Index, campaigns.RequireViewAccess())
	pub.GET("/entities/search", h.SearchAPI, campaigns.RequireViewAccess())
	pub.GET("/entities/viewable", h.ViewableIDsAPI, campaigns.RequireViewAccess())
	pub.GET("/search", h.SearchPageHandler, campaigns.RequireViewAccess())
	pub.GET("/entities/:eid", h.Show, campaigns.RequireViewAccess())
	pub.GET("/entities/:eid/preview", h.PreviewAPI, campaigns.RequireViewAccess())
	pub.GET("/start-here", h.StartHere, campaigns.RequireViewAccess())
	pub.GET("/brochure", h.Brochure, campaigns.RequireViewAccess())
	pub.GET("/party", h.PartyBlock, campaigns.RequireViewAccess())
	pub.GET("/your-hero", h.YourHeroBlock, campaigns.RequireViewAccess())
	pub.GET("/entities/:eid/peek", h.Peek, campaigns.RequireViewAccess())
	pub.GET("/entities/:eid/backlinks", h.BacklinksFragment, campaigns.RequireViewAccess())
	// /characters — the campaign Cast (party + NPCs). Public so a public
	// campaign's cast is browsable signed out, like the old NPC gallery; the
	// handler lists only what the viewer's visibility role allows.
	pub.GET("/characters", h.Characters, campaigns.RequireViewAccess())
	// The try-out: a look-around visitor builds one practice hero that stays in
	// their own browser. Read-only on purpose, and each handler admits only a
	// signed-in non-member on a live pass; there is no write route for a
	// visitor, and none may be added here.
	pub.GET("/characters/try", h.TryoutNew, campaigns.RequireViewAccess())
	pub.GET("/characters/try/plan", h.TryoutPlanAPI, campaigns.RequireViewAccess())
	pub.GET("/characters/try/terms", h.TryoutTermsAPI, campaigns.RequireViewAccess())

	// Widget data endpoints (read-only) — needed so public campaign visitors
	// can load editor content, attribute fields, etc. Handlers already enforce
	// entity-level privacy checks (private entities require Scribe+).
	pub.GET("/entities/:eid/entry", h.GetEntry, campaigns.RequireViewAccess())
	pub.GET("/entities/:eid/fields", h.GetFieldsAPI, campaigns.RequireViewAccess())
	// What the page's place or the current era calls a word (field_kinds.go).
	pub.GET("/entities/:eid/local-words", h.GetLocalWordsAPI, campaigns.RequireViewAccess())
	// The same reads for the version of the era the page is shown in; anyone
	// but the GM reaches only the current era's.
	pub.GET("/entities/:eid/eras/:eraID/entry", h.GetEraEntryAPI, campaigns.RequireViewAccess())
	pub.GET("/entities/:eid/eras/:eraID/fields", h.GetEraFieldsAPI, campaigns.RequireViewAccess())
	// Aliases display data — the aliases widget mounts for every viewer, so
	// its read must be public-capable like entry/fields. GetAliasesAPI
	// enforces the same IDOR + entity-privacy gate.
	pub.GET("/entities/:eid/aliases", h.GetAliasesAPI, campaigns.RequireViewAccess())

	// Dynamic category route: resolves any entity type slug to a category
	// dashboard. Echo's router gives static segments (entities, settings, etc.)
	// priority over this parameter route, so it only catches actual type slugs.
	pub.GET("/:typeSlug", func(c *echo.Context) error {
		c.Set("entity_type_slug", c.Param("typeSlug"))
		return h.Index(c)
	}, campaigns.RequireViewAccess())
}

// withActorMiddleware marks the request context with the signed-in user, so
// page history credits saves and the Trash records who deleted a page.
func withActorMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if uid := auth.GetUserID(c); uid != "" {
			req := c.Request()
			c.SetRequest(req.WithContext(WithActor(req.Context(), uid)))
		}
		return next(c)
	}
}

// RegisterPlacementAppRoutes mounts the two routes "Put a block on a page"
// calls on an outside app's grant group (the Foundry frame's DM Screen, whose
// Homebrew card offers it). Owner only, as on the site.
func RegisterPlacementAppRoutes(g *echo.Group, h *Handler) {
	owner := campaigns.RequireRole(campaigns.RoleOwner)
	g.GET("/entity-types/placement", h.BlockPlacementAPI, owner)
	g.POST("/entity-types/:etid/layout/blocks", h.AppendLayoutBlock, owner)
}
