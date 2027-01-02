package campaigns

import (
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
)

// RegisterRoutes sets up all campaign-related routes on the given Echo instance.
// Campaign list and creation require auth. Campaign-scoped view routes allow
// public access to public campaigns. Mutating routes require membership.
func RegisterRoutes(e *echo.Echo, h *Handler, svc CampaignService, authSvc auth.AuthService) {
	// Campaign list and creation require authentication only.
	authed := e.Group("", auth.RequireAuth(authSvc))
	authed.GET("/campaigns", h.Index)
	authed.GET("/campaigns/picker", h.Picker) // HTMX fragment for topbar dropdown.
	authed.GET("/campaigns/new", h.NewForm)
	authed.POST("/campaigns", h.Create)

	// One campaign's page in Account settings. It checks membership itself
	// (see CampaignSettings), so it keeps the account's frame.
	authed.GET("/account/campaigns/:id", h.CampaignSettings)

	// Accept transfer requires auth but not campaign membership (uses token).
	authed.GET("/campaigns/:id/accept-transfer", h.AcceptTransfer)

	// Join via shareable invite code (auth required, no campaign membership needed).
	authed.GET("/join/:code", h.JoinByCode, middleware.RateLimit(10, time.Minute))

	// Public-capable view routes: logged-in users see full UI, guests see
	// read-only content for public campaigns.
	pub := e.Group("/campaigns/:id",
		auth.OptionalAuth(authSvc),
		AllowPublicCampaignAccess(svc),
	)
	pub.GET("", h.Show, RequireViewAccess())
	// Sidebar drill-down for public visitors (clicking categories in sidebar).
	pub.GET("/sidebar/drill/:slug", h.SidebarDrill, RequireViewAccess())

	// Authenticated campaign-scoped routes require membership. Archived is
	// read-only by default here (RequireCampaignAccess blocks POST/PUT/
	// PATCH/DELETE) — cgArchived below is the short, explicit exception list.
	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		RequireCampaignAccess(svc),
	)

	// Writes that must keep working on an archived campaign, so an owner is
	// never locked out of undoing the archive, removing the campaign or
	// switching the display mode. Everything else waits for unarchive first.
	// TestArchivedExceptionList pins this list.
	cgArchived := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		RequireCampaignAccessEvenIfArchived(svc),
	)

	// All members.
	cg.GET("/members", h.Members, RequireRole(RolePlayer))
	cg.GET("/run-by", h.RunByBlock, RequireRole(RolePlayer))
	// The conditions' looks on tokens, for the Hero stage's Effects tab.
	cg.GET("/effect-looks", h.EffectLooksJSON, RequireRole(RolePlayer))
	cg.GET("/plugins", h.PluginHub, RequireRole(RolePlayer))
	// /foundry-presence is registered by foundry_vtt.RegisterOwnerRoutes.

	// Owner-only routes.
	cg.GET("/edit", h.EditForm, RequireRole(RoleOwner))
	cg.PUT("", h.Update, RequireRole(RoleOwner))
	// Deleting must still work once archived — an owner cleaning out old
	// campaigns shouldn't have to unarchive one first.
	cgArchived.DELETE("", h.Delete, RequireRole(RoleOwner))
	cg.GET("/settings", h.Settings, RequireRole(RoleOwner))
	// Campaign settings' Connections and Data tabs.
	cg.GET("/connections", h.ConnectionsPage, RequireRole(RoleOwner))
	cg.GET("/data", h.DataPage, RequireRole(RoleOwner))
	cg.GET("/setup-steps", h.SetupStepsBlock, RequireRole(RoleOwner))
	cg.POST("/setup-steps/:step/keep", h.KeepSetupStepPost, RequireRole(RoleOwner))
	// /ai-export/generate is registered by ai_workspace.RegisterOwnerRoutes
	// against this same campaign group.
	// Customize's areas (customize_pages.go). Each has its own address so
	// Find, the save bar and links can open one directly.
	cg.GET("/customize", h.Customize, RequireRole(RoleOwner))
	cg.GET("/customize/look", h.CustomizeLook, RequireRole(RoleOwner))
	cg.GET("/customize/home", h.CustomizeHome, RequireRole(RoleOwner))
	cg.GET("/customize/home/:who", h.CustomizeHome, RequireRole(RoleOwner))
	cg.POST("/customize/home-preview", h.HomePreview, RequireRole(RoleOwner))
	cg.GET("/customize/categories", h.CustomizeCategoriesPage, RequireRole(RoleOwner))
	cg.GET("/customize/categories/:key", h.CustomizeCategory, RequireRole(RoleOwner))
	cg.GET("/customize/categories/:key/:tab", h.CustomizeCategory, RequireRole(RoleOwner))
	cg.GET("/customize/x/:tab", h.CustomizePluginArea, RequireRole(RoleOwner))
	// The header brush's first row for the page the owner is on.
	cg.GET("/customize/here", h.CustomizeHere, RequireRole(RoleOwner))
	cg.GET("/customize/kit-try", h.CustomizeKitTry, RequireRole(RoleOwner))
	cg.POST("/customize/kit-try/keep", h.CustomizeKitKeep, RequireRole(RoleOwner))
	// The one Customize draft, kept until the owner presses Save or Discard.
	cg.GET("/customize/draft", h.GetCustomizeDraftAPI, RequireRole(RoleOwner))
	cg.PUT("/customize/draft", h.PutCustomizeDraftAPI, RequireRole(RoleOwner))
	cg.DELETE("/customize/draft", h.DeleteCustomizeDraftAPI, RequireRole(RoleOwner))
	cg.POST("/customize/publish", h.PublishCustomizeAPI, RequireRole(RoleOwner))

	// Top-level Extensions hub; Content Packs renders as a card inside it
	// via ContentPacksCardRenderer. /extensions/fragment is the HTMX swap
	// target after toggles; the addons-store toggle handler emits the
	// `extensions-hub-refresh` HX-Trigger when posted with
	// redirect_to=extensions-hub.
	cg.GET("/extensions", h.ExtensionsHub, RequireRole(RoleOwner))
	cg.GET("/extensions/fragment", h.ExtensionsHubFragmentAPI, RequireRole(RoleOwner))
	// Mints a Foundry connect line (a new API key) and swaps the Foundry
	// page's connection row. Owner only: it issues a credential.
	cg.POST("/extensions/foundry/connect-line", h.NewFoundryConnectLine, RequireRole(RoleOwner))
	cg.POST("/extensions/table-rules", h.SaveTableRules, RequireRole(RoleOwner))
	// The owner's Foundry page: checks, connection, module version, install.
	cg.GET("/foundry", h.FoundryPage, RequireRole(RoleOwner))

	// Sidebar config API (Owner only).
	cg.GET("/sidebar-config", h.GetSidebarConfig, RequireRole(RoleOwner))
	cg.PUT("/sidebar-config", h.UpdateSidebarConfig, RequireRole(RoleOwner))
	// A member's own pinned rows. The owner may pin only the Campaign settings
	// tools here; the rest they pin for everyone through sidebar-config.
	cg.PUT("/nav-pins", h.UpdateNavPins, RequireRole(RolePlayer))
	// A member's own look picks, for the parts the owner let them change. The
	// owner's routes under /customize stay owner-only; these check the
	// campaign's "who can change" setting in the service.
	cg.GET("/my-look", h.YourLook, RequireRole(RolePlayer))
	cg.PUT("/my-look/:part", h.PutLookPick, RequireRole(RolePlayer))

	// Dashboard layout API (Owner only).
	cg.GET("/dashboard-layout", h.GetDashboardLayout, RequireRole(RoleOwner))
	cg.PUT("/dashboard-layout", h.UpdateDashboardLayout, RequireRole(RoleOwner))
	cg.DELETE("/dashboard-layout", h.ResetDashboardLayout, RequireRole(RoleOwner))

	// The owner's desk, its Find list and the owner dashboard layout: the
	// owner only, never a co-DM.
	cg.GET("/dashboard", h.OwnerDashboard, RequireRole(RoleOwner))
	cg.GET("/dashboard/needs", h.DeskNeedsCount, RequireRole(RoleOwner))
	cg.GET("/dashboard/find", h.DeskFind, RequireRole(RoleOwner))
	cg.GET("/owner-dashboard-layout", h.GetOwnerDashboardLayout, RequireRole(RoleOwner))
	cg.PUT("/owner-dashboard-layout", h.UpdateOwnerDashboardLayout, RequireRole(RoleOwner))
	cg.DELETE("/owner-dashboard-layout", h.ResetOwnerDashboardLayout, RequireRole(RoleOwner))

	// Branding and appearance (Owner only).
	cg.PUT("/branding", h.UpdateBrandingAPI, RequireRole(RoleOwner))
	cg.PUT("/welcome-message", h.UpdateWelcomeMessageAPI, RequireRole(RoleOwner))
	cg.PUT("/appearance", h.SaveAppearanceAPI, RequireRole(RoleOwner))
	cg.POST("/appearance/picture", h.UploadAppearancePictureAPI, RequireRole(RoleOwner))
	cg.DELETE("/appearance/picture", h.DeleteAppearancePictureAPI, RequireRole(RoleOwner))
	// A test email goes only to the owner's own address; the limit keeps a
	// held-down button from flooding their inbox or the mail server.
	cg.POST("/appearance/email-test", h.SendTestEmailAPI, RequireRole(RoleOwner), middleware.RateLimit(5, time.Minute))
	cg.PUT("/default-visibility", h.UpdateDefaultVisibilityAPI, RequireRole(RoleOwner))
	// The desk's name and public/private blanks: a partial save, so naming
	// one never rewrites the description.
	cg.PUT("/details", h.UpdateDetailsAPI, RequireRole(RoleOwner))
	// Event tier definitions per campaign: owner-only campaign-config
	// surface, not exposed via syncapi.
	cg.GET("/event-tier-definitions", h.GetEventTierDefinitionsAPI, RequireRole(RoleOwner))
	cg.PUT("/event-tier-definitions", h.UpdateEventTierDefinitionsAPI, RequireRole(RoleOwner))

	// Player groups: named lists of players a Director offers things to. The
	// Director team (owner and co-DMs) only; a player or scribe is refused.
	RegisterPlayerGroupRoutes(cg, h)

	// DM grants (Owner only).
	cg.GET("/dm-grants", h.GetDmGrantsAPI, RequireRole(RoleOwner))
	cg.PUT("/dm-grants", h.UpdateDmGrantsAPI, RequireRole(RoleOwner))

	// "View as player" display toggle, for the DM team (the owner and
	// co-DMs). It only flips a display cookie, so it stays usable on an
	// archived campaign.
	cgArchived.POST("/toggle-view-mode", h.ToggleViewAsPlayer, RequireCapability(func(cc *CampaignContext) bool {
		return cc.CanAuthorDmOnly()
	}, "only the campaign owner or a member with DM access may do this"))

	// The one preview switch behind the "Dashboard for" line: self, player or
	// guest. Same gate as the eye, and for the same reason it works on an
	// archived campaign.
	cgArchived.POST("/view-as", h.ViewAs, RequireCapability(func(cc *CampaignContext) bool {
		return cc.CanAuthorDmOnly()
	}, "only the campaign owner or a member with DM access may do this"))

	// A member leaving by their own choice. Always the signed-in person; the
	// service refuses the owner, who hands over first.
	cg.POST("/leave", h.LeaveCampaign, RequireRole(RolePlayer))

	// Member management (Owner only).
	cg.POST("/members", h.AddMember, RequireRole(RoleOwner))
	cg.DELETE("/members/:uid", h.RemoveMember, RequireRole(RoleOwner))
	cg.POST("/members/removed/:uid/allow", h.AllowMemberBack, RequireRole(RoleOwner))
	cg.PUT("/members/:uid/role", h.UpdateRole, RequireRole(RoleOwner))
	cg.PUT("/members/:uid/character", h.UpdateMemberCharacterAPI, RequireRole(RoleOwner))
	cg.POST("/members/hero-changes", h.SaveHeroChangesSetting, RequireRole(RoleOwner))

	// Ownership transfer (Owner only).
	cg.GET("/transfer", h.TransferForm, RequireRole(RoleOwner))
	cg.POST("/transfer", h.Transfer, RequireRole(RoleOwner))
	cg.POST("/cancel-transfer", h.CancelTransfer, RequireRole(RoleOwner))
	cg.PUT("/handover-setting", h.UpdateHandoverSettingAPI, RequireRole(RoleOwner))

	// Archive (Owner only). Archiving only makes sense on an active campaign,
	// so it keeps the default gate; unarchiving is the only way out of
	// read-only, so it must work on an archived campaign.
	cg.POST("/archive", h.ArchiveCampaign, RequireRole(RoleOwner))
	cgArchived.POST("/unarchive", h.UnarchiveCampaign, RequireRole(RoleOwner))

	// Game system (Owner only).
	cg.PUT("/system", h.UpdateSystemID, RequireRole(RoleOwner))

	// Shareable invite link (Owner only).
	h.registerInviteBoxRoutes(cg)
	cg.POST("/join-code", h.GenerateJoinCode, RequireRole(RoleOwner))
	cg.DELETE("/join-code", h.RevokeJoinCode, RequireRole(RoleOwner))

	// Campaign groups (Owner only).
	cg.GET("/groups/manage", h.GroupsPage, RequireRole(RoleOwner))
	cg.GET("/groups", h.ListGroupsAPI, RequireRole(RoleOwner))
	cg.POST("/groups", h.CreateGroupAPI, RequireRole(RoleOwner))
	cg.GET("/groups/:gid", h.GetGroupAPI, RequireRole(RoleOwner))
	cg.PUT("/groups/:gid", h.UpdateGroupAPI, RequireRole(RoleOwner))
	cg.DELETE("/groups/:gid", h.DeleteGroupAPI, RequireRole(RoleOwner))
	cg.POST("/groups/:gid/members", h.AddGroupMemberAPI, RequireRole(RoleOwner))
	cg.DELETE("/groups/:gid/members/:uid", h.RemoveGroupMemberAPI, RequireRole(RoleOwner))
}

// RegisterInviteRoutes sets up campaign invite routes.
// The accept page is publicly accessible (with optional auth).
// Invite CRUD is owner-only within the campaign scope.
func RegisterInviteRoutes(e *echo.Echo, ih *InviteHandler, svc CampaignService, authSvc auth.AuthService) {
	// Accept invite — accessible without campaign membership.
	// Uses optional auth so logged-in users auto-accept.
	e.GET("/invites/accept", ih.AcceptInvitePage, auth.OptionalAuth(authSvc))

	// Campaign-scoped invite management (Owner only).
	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		RequireCampaignAccess(svc),
	)
	cg.GET("/invites", ih.ListInvitesAPI, RequireRole(RoleOwner))
	cg.POST("/invites", ih.CreateInviteAPI, RequireRole(RoleOwner))
	cg.DELETE("/invites/:inviteId", ih.RevokeInviteAPI, RequireRole(RoleOwner))
}

// RegisterExportRoutes sets up campaign export/import routes.
// Export is campaign-scoped (owner only). Import is auth-only (creates new campaign).
// Both are heavy (media zips, adapters across many tables), so they carry
// tight rate limits to stop a runaway refresh or POST flood from
// monopolizing the server.
func RegisterExportRoutes(e *echo.Echo, eh *ExportHandler, svc CampaignService, authSvc auth.AuthService) {
	// Import creates a new campaign (auth only, no campaign scope needed).
	authed := e.Group("", auth.RequireAuth(authSvc))
	authed.GET("/campaigns/import", eh.ImportCampaignForm)
	authed.POST("/campaigns/import", eh.ImportCampaign, middleware.RateLimit(5, 1*time.Hour))

	// Export requires campaign owner access.
	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		RequireCampaignAccess(svc),
	)
	cg.GET("/export", eh.ExportCampaign, RequireRole(RoleOwner), middleware.RateLimit(10, 1*time.Hour))
}

// RegisterPlayerGroupRoutes mounts the player-group routes on g at their one
// gate: the Director team only. The site's campaign group and the Foundry
// frame's grant group both call it, so the two can never differ on who may
// manage groups.
func RegisterPlayerGroupRoutes(g *echo.Group, h *Handler) {
	directorOnly := RequireCapability(func(cc *CampaignContext) bool {
		return cc.CanAuthorDmOnly()
	}, "only the campaign owner or a member with DM access may manage player groups")
	g.GET("/player-groups", h.ListPlayerGroupsAPI, directorOnly)
	g.POST("/player-groups", h.CreatePlayerGroupAPI, directorOnly)
	g.PUT("/player-groups/:gid", h.UpdatePlayerGroupAPI, directorOnly)
	g.DELETE("/player-groups/:gid", h.DeletePlayerGroupAPI, directorOnly)
}

// RegisterLookAppRoutes mounts the own-look pick the screens' Style drawer
// saves on an outside app's grant group (the Foundry frame's screens), at the
// site's gate.
func RegisterLookAppRoutes(g *echo.Group, h *Handler) {
	g.PUT("/my-look/:part", h.PutLookPick, RequireRole(RolePlayer))
}
