// data.go provides typed context helpers for passing layout data from
// handlers/middleware to Templ templates. Avoids importing plugin types
// into the layouts package — only simple types are stored.
//
// Data flow: Handler/Middleware → Echo Context → LayoutInjector → Go Context → Templ
package layouts

import (
	"context"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ctxKey is a private type for context keys to prevent collisions.
type ctxKey string

const (
	keyIsAuthenticated     ctxKey = "layout_is_authenticated"
	keyUserID              ctxKey = "layout_user_id"
	keyUserName            ctxKey = "layout_user_name"
	keyUserEmail           ctxKey = "layout_user_email"
	keyUserAvatarPath      ctxKey = "layout_user_avatar_path"
	keyIsAdmin             ctxKey = "layout_is_admin"
	keyIsGuest             ctxKey = "layout_is_guest"
	keyVisitUntil          ctxKey = "layout_visit_until"
	keyCampaignPublic      ctxKey = "layout_campaign_public"
	keyIsPane              ctxKey = "layout_is_pane"
	keyCalloutSeed         ctxKey = "layout_callout_seed"
	keyCampaignID          ctxKey = "layout_campaign_id"
	keyCampaignName        ctxKey = "layout_campaign_name"
	keyCampaignRole        ctxKey = "layout_campaign_role"
	keyCSRFToken           ctxKey = "layout_csrf_token"
	keyFlashSuccess        ctxKey = "layout_flash_success"
	keyActivePath          ctxKey = "layout_active_path"
	keyEntityTypes         ctxKey = "layout_entity_types"
	keyEntityCounts        ctxKey = "layout_entity_counts"
	keyEnabledAddons       ctxKey = "layout_enabled_addons"
	keyEnabledSystem       ctxKey = "layout_enabled_system"
	keyHasTalks            ctxKey = "layout_has_talks"
	keyGMTerm              ctxKey = "layout_gm_term"
	keyGMTermLookup        ctxKey = "layout_gm_term_lookup"
	keyViewingAsPlayer     ctxKey = "layout_viewing_as_player"
	keyPreviewAs           ctxKey = "layout_preview_as"
	keyTableLimits         ctxKey = "layout_table_limits"
	keyIsOwner             ctxKey = "layout_is_owner"
	keyIsDmGranted         ctxKey = "layout_is_dm_granted"
	keyHasYourLook         ctxKey = "layout_has_your_look"
	keyMediaURLFunc        ctxKey = "layout_media_url_func"
	keyMediaThumbFunc      ctxKey = "layout_media_thumb_func"
	keyExtWidgetScripts    ctxKey = "layout_ext_widget_scripts"
	keyPluginBodyScripts   ctxKey = "layout_plugin_body_scripts"
	keyWidgetScripts       ctxKey = "layout_widget_scripts"
	keyWidgetExtras        ctxKey = "layout_widget_extras"
	keyAccentColor         ctxKey = "layout_accent_color"
	keyBrandName           ctxKey = "layout_brand_name"
	keyBrandLogo           ctxKey = "layout_brand_logo"
	keyTopbarStyle         ctxKey = "layout_topbar_style"
	keyTopbarContent       ctxKey = "layout_topbar_content"
	keySkyCalendarID       ctxKey = "layout_sky_calendar_id"
	keyDegradedPluginCount ctxKey = "layout_degraded_plugin_count"
	keyAdminNavPins        ctxKey = "layout_admin_nav_pins"
	keyFontFamily          ctxKey = "layout_font_family"
	keyUserCampaigns       ctxKey = "layout_user_campaigns"
	keyReturnCampaign      ctxKey = "layout_return_campaign"
)

// NavCampaign holds the minimum info needed to render a campaign link
// in the topbar navigation. Defined here to avoid importing the campaigns package.
type NavCampaign struct {
	ID   string
	Name string
}

// SidebarEntityType holds the minimum entity type info needed for sidebar
// rendering. Defined here to avoid importing the entities package.
type SidebarEntityType struct {
	ID           int
	Slug         string
	Name         string
	NamePlural   string
	Icon         string
	Color        string
	SortOrder    int
	ParentTypeID *int // Parent entity type ID for sub-type hierarchy.
}

// --- Setters (called by the layout injector in app/routes.go) ---

// SetIsAuthenticated marks whether the current request has a valid session.
func SetIsAuthenticated(ctx context.Context, authed bool) context.Context {
	return context.WithValue(ctx, keyIsAuthenticated, authed)
}

// SetUserID stores the authenticated user's ID in context.
func SetUserID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, keyUserID, id)
}

// SetUserName stores the authenticated user's display name in context.
func SetUserName(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, keyUserName, name)
}

// SetUserEmail stores the authenticated user's email in context.
func SetUserEmail(ctx context.Context, email string) context.Context {
	return context.WithValue(ctx, keyUserEmail, email)
}

// SetUserAvatarPath stores the authenticated user's avatar media id in
// context (empty when the user has no avatar set).
func SetUserAvatarPath(ctx context.Context, avatarPath string) context.Context {
	return context.WithValue(ctx, keyUserAvatarPath, avatarPath)
}

// SetIsAdmin stores whether the user is a site admin.
func SetIsAdmin(ctx context.Context, isAdmin bool) context.Context {
	return context.WithValue(ctx, keyIsAdmin, isAdmin)
}

// SetIsGuest marks the signed-in person as a guest fenced to one campaign.
func SetIsGuest(ctx context.Context, isGuest bool) context.Context {
	return context.WithValue(ctx, keyIsGuest, isGuest)
}

// IsGuest reports whether the signed-in person is a guest.
func IsGuest(ctx context.Context) bool {
	v, _ := ctx.Value(keyIsGuest).(bool)
	return v
}

// SetCampaignPublic records whether anyone may read the campaign without a
// code. The guest preview offers its no-code visitor only then.
func SetCampaignPublic(ctx context.Context, public bool) context.Context {
	return context.WithValue(ctx, keyCampaignPublic, public)
}

// IsCampaignPublic reports what SetCampaignPublic recorded.
func IsCampaignPublic(ctx context.Context) bool {
	v, _ := ctx.Value(keyCampaignPublic).(bool)
	return v
}

// SetVisitUntil records when the viewer's look-around pass for this
// campaign ends; nil for anyone not visiting on a pass.
func SetVisitUntil(ctx context.Context, until *time.Time) context.Context {
	return context.WithValue(ctx, keyVisitUntil, until)
}

// VisitUntil is when the viewer's look-around pass ends, or nil.
func VisitUntil(ctx context.Context) *time.Time {
	v, _ := ctx.Value(keyVisitUntil).(*time.Time)
	return v
}

// ctaTrigger is when the notice bar asks for itself: once on load, then every
// minute, unless the page already drew it, in which case only the minute.
func ctaTrigger(seeded bool) string {
	if seeded {
		return "every 60s"
	}
	return "load, every 60s"
}

// SetCalloutSeed gives the layout a way to draw the notice bar into the page,
// so it has its height from the first paint. The function is only called when
// a full page draws the bar; ok false means "ask for it after load instead".
func SetCalloutSeed(ctx context.Context, f func() (string, bool)) context.Context {
	return context.WithValue(ctx, keyCalloutSeed, f)
}

// CalloutSeed returns the notice bar's first content and whether it is known.
func CalloutSeed(ctx context.Context) (string, bool) {
	f, _ := ctx.Value(keyCalloutSeed).(func() (string, bool))
	if f == nil {
		return "", false
	}
	return f()
}

// SetIsPane marks a page drawn inside a pane beside another page: it gets
// only its content, since the page around it already has the sidebar and
// header.
func SetIsPane(ctx context.Context, pane bool) context.Context {
	return context.WithValue(ctx, keyIsPane, pane)
}

// IsPane reports whether the page is drawn inside a pane beside another.
func IsPane(ctx context.Context) bool {
	v, _ := ctx.Value(keyIsPane).(bool)
	return v
}

// SetCampaignID stores the current campaign's ID in context.
func SetCampaignID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, keyCampaignID, id)
}

// SetCampaignName stores the current campaign's display name in context.
func SetCampaignName(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, keyCampaignName, name)
}

// SetCampaignRole stores the user's campaign membership role (as int).
func SetCampaignRole(ctx context.Context, role int) context.Context {
	return context.WithValue(ctx, keyCampaignRole, role)
}

// SetCSRFToken stores the CSRF token for forms.
func SetCSRFToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, keyCSRFToken, token)
}

// SetFlashSuccess stores a success flash message for the current render.
func SetFlashSuccess(ctx context.Context, msg string) context.Context {
	return context.WithValue(ctx, keyFlashSuccess, msg)
}

// SetActivePath stores the current request path for nav highlighting.
func SetActivePath(ctx context.Context, path string) context.Context {
	return context.WithValue(ctx, keyActivePath, path)
}

// keyRequestPath holds the request's real URL path. The active path may be
// overridden for nav highlighting (an entity page highlights its category),
// so whatever needs the page actually shown reads this one.
const keyRequestPath ctxKey = "layout_request_path"

// SetRequestPath stores the request's real URL path.
func SetRequestPath(ctx context.Context, path string) context.Context {
	return context.WithValue(ctx, keyRequestPath, path)
}

// GetRequestPath returns the request's real URL path, falling back to the
// active path for a render that never set it.
func GetRequestPath(ctx context.Context) string {
	if p, _ := ctx.Value(keyRequestPath).(string); p != "" {
		return p
	}
	return GetActivePath(ctx)
}

// --- Getters (called by Templ templates) ---

// IsAuthenticated returns true if the current request has a valid session.
func IsAuthenticated(ctx context.Context) bool {
	authed, _ := ctx.Value(keyIsAuthenticated).(bool)
	return authed
}

// GetUserID returns the authenticated user's ID, or "".
func GetUserID(ctx context.Context) string {
	id, _ := ctx.Value(keyUserID).(string)
	return id
}

// GetUserName returns the authenticated user's display name, or "".
func GetUserName(ctx context.Context) string {
	name, _ := ctx.Value(keyUserName).(string)
	return name
}

// GetUserEmail returns the authenticated user's email, or "".
func GetUserEmail(ctx context.Context) string {
	email, _ := ctx.Value(keyUserEmail).(string)
	return email
}

// GetUserAvatarPath returns the authenticated user's avatar media id, or ""
// if they have none set.
func GetUserAvatarPath(ctx context.Context) string {
	avatarPath, _ := ctx.Value(keyUserAvatarPath).(string)
	return avatarPath
}

// GetIsAdmin returns true if the user is a site admin.
func GetIsAdmin(ctx context.Context) bool {
	isAdmin, _ := ctx.Value(keyIsAdmin).(bool)
	return isAdmin
}

// GetCampaignID returns the current campaign ID, or "" if not in campaign context.
func GetCampaignID(ctx context.Context) string {
	id, _ := ctx.Value(keyCampaignID).(string)
	return id
}

// GetCampaignName returns the current campaign name, or "".
func GetCampaignName(ctx context.Context) string {
	name, _ := ctx.Value(keyCampaignName).(string)
	return name
}

// IsCampaignMember reports whether the viewer is a member of the current
// campaign (Player or above): a visitor on a public campaign or a look-around
// pass reads pages but has no jots or favourites.
func IsCampaignMember(ctx context.Context) bool {
	return GetCampaignRole(ctx) >= 1
}

// GetCampaignRole returns the user's campaign role as int, or 0.
func GetCampaignRole(ctx context.Context) int {
	role, _ := ctx.Value(keyCampaignRole).(int)
	return role
}

// GetCSRFToken returns the CSRF token, or "".
func GetCSRFToken(ctx context.Context) string {
	token, _ := ctx.Value(keyCSRFToken).(string)
	return token
}

// GetFlashSuccess returns a success flash message, or "".
func GetFlashSuccess(ctx context.Context) string {
	msg, _ := ctx.Value(keyFlashSuccess).(string)
	return msg
}

// GetActivePath returns the current request path for nav highlighting.
func GetActivePath(ctx context.Context) string {
	path, _ := ctx.Value(keyActivePath).(string)
	return path
}

// InCampaign returns true if we're currently in a campaign context.
func InCampaign(ctx context.Context) bool {
	return GetCampaignID(ctx) != ""
}

// --- User Campaigns (for topbar navigation) ---

// SetUserCampaigns stores the user's campaign list for topbar navigation.
func SetUserCampaigns(ctx context.Context, campaigns []NavCampaign) context.Context {
	return context.WithValue(ctx, keyUserCampaigns, campaigns)
}

// GetUserCampaigns returns the user's campaigns for topbar navigation, or nil.
func GetUserCampaigns(ctx context.Context) []NavCampaign {
	campaigns, _ := ctx.Value(keyUserCampaigns).([]NavCampaign)
	return campaigns
}

// SetReturnCampaign stores the campaign this person was last in, offered as
// the way back on pages outside any campaign (Account settings, Site admin).
func SetReturnCampaign(ctx context.Context, c *NavCampaign) context.Context {
	return context.WithValue(ctx, keyReturnCampaign, c)
}

// GetReturnCampaign returns the campaign to offer as the way back, or nil.
func GetReturnCampaign(ctx context.Context) *NavCampaign {
	c, _ := ctx.Value(keyReturnCampaign).(*NavCampaign)
	return c
}

// --- Entity Types (for sidebar) ---

// SetEntityTypes stores the campaign's entity types for sidebar rendering.
func SetEntityTypes(ctx context.Context, types []SidebarEntityType) context.Context {
	return context.WithValue(ctx, keyEntityTypes, types)
}

// GetEntityTypes returns the campaign's entity types for the sidebar.
func GetEntityTypes(ctx context.Context) []SidebarEntityType {
	types, _ := ctx.Value(keyEntityTypes).([]SidebarEntityType)
	return types
}

// SetEntityCounts stores per-type entity counts for sidebar badges.
func SetEntityCounts(ctx context.Context, counts map[int]int) context.Context {
	return context.WithValue(ctx, keyEntityCounts, counts)
}

// GetEntityCounts returns per-type entity counts for sidebar badges.
func GetEntityCounts(ctx context.Context) map[int]int {
	counts, _ := ctx.Value(keyEntityCounts).(map[int]int)
	return counts
}

// GetEntityCount returns the entity count for a specific type ID.
func GetEntityCount(ctx context.Context, typeID int) int {
	counts := GetEntityCounts(ctx)
	if counts == nil {
		return 0
	}
	return counts[typeID]
}

// --- Enabled Addons (for conditional widget rendering) ---

// SetEnabledAddons stores the set of addon slugs enabled for the current campaign.
func SetEnabledAddons(ctx context.Context, slugs map[string]bool) context.Context {
	return context.WithValue(ctx, keyEnabledAddons, slugs)
}

// IsAddonEnabled checks whether an addon is enabled for the current campaign.
func IsAddonEnabled(ctx context.Context, slug string) bool {
	addons, _ := ctx.Value(keyEnabledAddons).(map[string]bool)
	return addons[slug]
}

// --- Upcoming-events availability (dashboard/category calendar cards) ---
//
// The campaign dashboard and entity-category dashboard each have an
// "Upcoming Events" card that hx-gets the calendar plugin's own embed
// route. That route exists only when the calendar addon is enabled for the
// campaign and the calendar plugin's schema is healthy: a degraded plugin's
// routes are never registered, and HTMX does not swap the 404, so the card
// would spin forever. Neither the campaigns nor the entities package may check by name:
// a literal calendar-plugin slug in either would cross plugin isolation
// (T-B2), since neither owns nor may import the calendar plugin. internal/app
// is allowed to name it (it wires every plugin), so it resolves both facts
// into this one neutral flag, once.
type ctxKeyUpcomingEventsAvailable struct{}

// SetUpcomingEventsAvailable records whether a dashboard/category "Upcoming
// Events" card's hx-get target is actually reachable for this request.
func SetUpcomingEventsAvailable(ctx context.Context, available bool) context.Context {
	return context.WithValue(ctx, ctxKeyUpcomingEventsAvailable{}, available)
}

// UpcomingEventsAvailable reports SetUpcomingEventsAvailable's value,
// defaulting to false (unavailable) when unset — the same fail-closed
// default IsAddonEnabled gives an addon it has no record of, so a template
// rendered without the request middleware (e.g. a bare unit test) shows the
// quiet "not enabled" state rather than an hx-get that 404s.
func UpcomingEventsAvailable(ctx context.Context) bool {
	available, _ := ctx.Value(ctxKeyUpcomingEventsAvailable{}).(bool)
	return available
}

// --- Home blocks whose feature is off ---
//
// A home block another plugin draws loads its content from that plugin's
// route, and an off addon answers that route 404: HTMX does not swap it, so
// the block stays a grey loading bar and the error body pops a toast at every
// viewer. internal/app, which may name every plugin, resolves which block
// types have their feature off into this map (block type to a short name of
// the feature) so campaigns and entities can skip the block without naming a
// plugin (T-B2).
type ctxKeyHomeBlocksOff struct{}

// SetHomeBlocksOff records the block types whose feature is off for this
// request, each with the feature's name for the owner's note.
func SetHomeBlocksOff(ctx context.Context, off map[string]string) context.Context {
	return context.WithValue(ctx, ctxKeyHomeBlocksOff{}, off)
}

// HomeBlockOff reports whether blockType's feature is off, and the feature's
// name. Unset means nothing is off: a template rendered without the request
// middleware draws every block.
func HomeBlockOff(ctx context.Context, blockType string) (string, bool) {
	off, _ := ctx.Value(ctxKeyHomeBlocksOff{}).(map[string]string)
	feature, ok := off[blockType]
	return feature, ok
}

// EnabledSystem identifies the game system enabled for the current campaign,
// used to render its rulebook (reference) nav link. Slug is the system's
// module ID (the `:mod` path segment, e.g. "drawsteel").
type EnabledSystem struct {
	Slug string
	Name string
	Icon string
}

// SetEnabledSystem stores the campaign's enabled game system (if any).
func SetEnabledSystem(ctx context.Context, sys EnabledSystem) context.Context {
	return context.WithValue(ctx, keyEnabledSystem, sys)
}

// GetEnabledSystem returns the campaign's enabled game system. ok is false when
// no system is enabled (or no Slug resolved), so the rulebook link is omitted.
func GetEnabledSystem(ctx context.Context) (EnabledSystem, bool) {
	sys, _ := ctx.Value(keyEnabledSystem).(EnabledSystem)
	return sys, sys.Slug != ""
}

// SetHasTalks stores whether the campaign's game system has rules for a talk
// with an NPC.
func SetHasTalks(ctx context.Context, has bool) context.Context {
	return context.WithValue(ctx, keyHasTalks, has)
}

// HasTalks reports whether a talk with an NPC can come up in this campaign.
func HasTalks(ctx context.Context) bool {
	has, _ := ctx.Value(keyHasTalks).(bool)
	return has
}

// DefaultGMTerm is the game master's name where the campaign's system gives
// none.
const DefaultGMTerm = "GM"

// SetGMTerm stores the campaign system's name for the game master.
func SetGMTerm(ctx context.Context, term string) context.Context {
	return context.WithValue(ctx, keyGMTerm, term)
}

// SetGMTermLookup lets GMTerm find the word itself, once and only when asked,
// so a handler or a service can name the game master outside a page render.
func SetGMTermLookup(ctx context.Context, find func() string) context.Context {
	return context.WithValue(ctx, keyGMTermLookup, sync.OnceValue(find))
}

// GMTerm is what this campaign calls its game master ("Director" in Draw
// Steel), so every page names the role in its game's word. It is a
// capitalised noun that takes a plain "s" for plurals.
func GMTerm(ctx context.Context) string {
	if t, _ := ctx.Value(keyGMTerm).(string); t != "" {
		return t
	}
	if find, _ := ctx.Value(keyGMTermLookup).(func() string); find != nil {
		if t := find(); t != "" {
			return t
		}
	}
	return DefaultGMTerm
}

// drillSearchURL builds the search endpoint URL for a drill panel.
// Sub-category entity_types are not surfaced in the sidebar, so the drill
// panel searches only the parent's own type — child entities flow into the
// parent's listing via aggregation in the entities service.
func drillSearchURL(_ context.Context, campaignID string, typeID int) string {
	return fmt.Sprintf("/campaigns/%s/entities/search?type=%d&sidebar=1", campaignID, typeID)
}

// --- View As Player (owner preview toggle) ---

// SetTableLimits marks whether the Table offers the limits page and the pause:
// the viewer is a member and the feature is running.
func SetTableLimits(ctx context.Context, on bool) context.Context {
	return context.WithValue(ctx, keyTableLimits, on)
}

// HasTableLimits reports whether the Table offers the limits page and the pause.
func HasTableLimits(ctx context.Context) bool {
	on, _ := ctx.Value(keyTableLimits).(bool)
	return on
}

// SetViewingAsPlayer marks whether the owner is currently in "view as player" mode.
func SetViewingAsPlayer(ctx context.Context, viewing bool) context.Context {
	return context.WithValue(ctx, keyViewingAsPlayer, viewing)
}

// SetPreviewAs records which preview the DM team is in ("player", "guest",
// "guestcode" or ""), for the preview's own chrome: the eye, the strip and the
// way back.
// The role and owner values in this context are already the viewer's during a
// preview; this never decides what is shown.
func SetPreviewAs(ctx context.Context, preview string) context.Context {
	return context.WithValue(ctx, keyPreviewAs, preview)
}

// InGuestPreview reports whether the DM team is in either guest preview: a
// visitor with no code, or one on a guest code.
func InGuestPreview(ctx context.Context) bool {
	p := PreviewAs(ctx)
	return p == "guest" || p == "guestcode"
}

// PreviewAs returns "player", "guest", "guestcode" or "" (no preview).
func PreviewAs(ctx context.Context) string {
	p, _ := ctx.Value(keyPreviewAs).(string)
	return p
}

// IsViewingAsPlayer returns true if the owner has toggled "view as player" mode.
func IsViewingAsPlayer(ctx context.Context) bool {
	viewing, _ := ctx.Value(keyViewingAsPlayer).(bool)
	return viewing
}

// keyCampaignArchived marks an archived (read-only) campaign.
const keyCampaignArchived ctxKey = "layout_campaign_archived"

// SetCampaignArchived records that the campaign is archived, so controls
// whose save the server would refuse are not drawn.
func SetCampaignArchived(ctx context.Context, archived bool) context.Context {
	return context.WithValue(ctx, keyCampaignArchived, archived)
}

// IsCampaignArchived reports whether the campaign is archived (read-only).
func IsCampaignArchived(ctx context.Context) bool {
	archived, _ := ctx.Value(keyCampaignArchived).(bool)
	return archived
}

// SetIsOwner stores whether the user's actual campaign role is Owner.
// This is separate from GetCampaignRole because "view as player" overrides
// GetCampaignRole to RolePlayer, but the toggle button must still render.
func SetIsOwner(ctx context.Context, isOwner bool) context.Context {
	return context.WithValue(ctx, keyIsOwner, isOwner)
}

// IsOwner returns true if the user's actual campaign role is Owner,
// regardless of the "view as player" display override.
func IsOwner(ctx context.Context) bool {
	isOwner, _ := ctx.Value(keyIsOwner).(bool)
	return isOwner
}

// SetIsDmGranted stores whether the owner has given this member DM access.
func SetIsDmGranted(ctx context.Context, granted bool) context.Context {
	return context.WithValue(ctx, keyIsDmGranted, granted)
}

// IsDmGranted reports whether the owner has given this member DM access.
// Their role stays what it is; DM access adds the game-running tools.
func IsDmGranted(ctx context.Context) bool {
	granted, _ := ctx.Value(keyIsDmGranted).(bool)
	return granted
}

// SetHasYourLook stores whether the viewer may change any part of the look for
// themselves, which is when the menu offers them the "Your look" page.
func SetHasYourLook(ctx context.Context, has bool) context.Context {
	return context.WithValue(ctx, keyHasYourLook, has)
}

// HasYourLook reports whether to offer the viewer the "Your look" page.
func HasYourLook(ctx context.Context) bool {
	has, _ := ctx.Value(keyHasYourLook).(bool)
	return has
}

// --- Signed Media URLs ---

// MediaURLFunc generates a signed media URL given a file ID.
// The function encapsulates the HMAC signing logic so templates don't
// need to import the media package.
type MediaURLFunc func(fileID string) string

// MediaThumbFunc generates a signed thumbnail URL given a file ID and size.
type MediaThumbFunc func(fileID, size string) string

// SetMediaURLFunc stores the signed URL generator in context. Called by
// the LayoutInjector in app/routes.go after the URLSigner is created.
func SetMediaURLFunc(ctx context.Context, fn MediaURLFunc) context.Context {
	return context.WithValue(ctx, keyMediaURLFunc, fn)
}

// SetMediaThumbFunc stores the signed thumbnail URL generator in context.
func SetMediaThumbFunc(ctx context.Context, fn MediaThumbFunc) context.Context {
	return context.WithValue(ctx, keyMediaThumbFunc, fn)
}

// MediaURL returns a signed URL for a media file. Falls back to an
// unsigned URL if no signing function is configured (dev mode, migration).
// Normalizes path-format fileIDs (e.g., "2026/03/uuid.jpg") to just the UUID.
func MediaURL(ctx context.Context, fileID string) string {
	fileID = normalizeMediaID(fileID)
	if fn, ok := ctx.Value(keyMediaURLFunc).(MediaURLFunc); ok && fn != nil {
		return fn(fileID)
	}
	return "/media/" + fileID
}

// MediaThumbURL returns a signed URL for a media thumbnail at the given
// size. Falls back to an unsigned URL if no signing function is configured.
func MediaThumbURL(ctx context.Context, fileID, size string) string {
	fileID = normalizeMediaID(fileID)
	if fn, ok := ctx.Value(keyMediaURLFunc).(MediaURLFunc); ok && fn != nil {
		if thumbFn, ok2 := ctx.Value(keyMediaThumbFunc).(MediaThumbFunc); ok2 && thumbFn != nil {
			return thumbFn(fileID, size)
		}
	}
	return "/media/" + fileID + "/thumb/" + size
}

// AvatarThumbSize is the thumbnail edge, in pixels, JSON responses link an
// avatar at: large enough for any roster chip, small enough to stay cheap.
const AvatarThumbSize = "300"

// AvatarURL turns a stored users.avatar_path into a link a client can load.
// The column holds a media id, so it goes through the same signed-or-fallback
// path as MediaThumbURL. A value that is already a path or URL (a legacy row)
// is returned as-is rather than wrapped into a broken /media/ link, and an
// empty value stays empty so omitempty still drops the field.
func AvatarURL(ctx context.Context, stored string) string {
	if stored == "" || strings.HasPrefix(stored, "/") || strings.HasPrefix(stored, "http") {
		return stored
	}
	return MediaThumbURL(ctx, stored, AvatarThumbSize)
}

// normalizeMediaID extracts the UUID from a media file identifier.
// Handles both UUID-only ("b7c17bb1-...") and path-format ("2026/03/b7c17bb1-....jpg")
// inputs, returning just the UUID portion without extension.
func normalizeMediaID(fileID string) string {
	if !strings.Contains(fileID, "/") {
		return fileID
	}
	// Extract basename: "2026/03/b7c17bb1-6563-462c-8b49-5b2e8bd57108.jpg" → "b7c17bb1-...108.jpg"
	if idx := strings.LastIndex(fileID, "/"); idx >= 0 {
		fileID = fileID[idx+1:]
	}
	// Strip extension: "b7c17bb1-...108.jpg" → "b7c17bb1-...108"
	if idx := strings.LastIndex(fileID, "."); idx > 0 {
		fileID = fileID[:idx]
	}
	return fileID
}

// --- Extension Widget Scripts ---

// SetExtWidgetScripts stores the list of extension widget script URLs
// that should be injected into campaign pages.
func SetExtWidgetScripts(ctx context.Context, urls []string) context.Context {
	return context.WithValue(ctx, keyExtWidgetScripts, urls)
}

// GetExtWidgetScripts returns extension widget script URLs for the current campaign.
func GetExtWidgetScripts(ctx context.Context) []string {
	urls, _ := ctx.Value(keyExtWidgetScripts).([]string)
	return urls
}

// --- Plugin Body Scripts ---

// SetPluginBodyScripts stores script URLs that plugins contribute to the
// page <body> before the extension-widget block, so plugins can inject their
// own widget scripts without hardcoding plugin paths in the core layout.
// Called from App startup (RegisterRoutes) for always-on plugin assets.
//
// Unlike SetExtWidgetScripts (per-campaign, set per-request), plugin body
// scripts are global and constant for the lifetime of the process.
func SetPluginBodyScripts(ctx context.Context, urls []string) context.Context {
	return context.WithValue(ctx, keyPluginBodyScripts, urls)
}

// GetPluginBodyScripts returns plugin-contributed body script URLs.
func GetPluginBodyScripts(ctx context.Context) []string {
	urls, _ := ctx.Value(keyPluginBodyScripts).([]string)
	return urls
}

// SetWidgetScripts stores the on-sight widget manifest (widget name → script
// URLs in load order). base.templ emits it as JSON for boot.js, which fetches
// a widget's scripts when its mount first appears. Global and constant for
// the process lifetime, like the plugin body scripts.
func SetWidgetScripts(ctx context.Context, m map[string][]string) context.Context {
	return context.WithValue(ctx, keyWidgetScripts, m)
}

// GetWidgetScripts returns the on-sight widget manifest, never nil, so the
// emitted JSON is always an object.
func GetWidgetScripts(ctx context.Context) map[string][]string {
	if m, ok := ctx.Value(keyWidgetScripts).(map[string][]string); ok && m != nil {
		return m
	}
	return map[string][]string{}
}

// AddWidgetScripts adds one page's on-sight widgets (the campaign's game
// system) to the manifest. A name Chronicle already lists keeps Chronicle's
// scripts. The shared map is copied, never written.
func AddWidgetScripts(ctx context.Context, add map[string][]string) context.Context {
	m := maps.Clone(add)
	if m == nil {
		return ctx
	}
	maps.Copy(m, GetWidgetScripts(ctx))
	return SetWidgetScripts(ctx, m)
}

// SetWidgetExtras stores which on-sight widgets add to another one (host
// widget name → widget names). boot.js loads them when the host appears.
func SetWidgetExtras(ctx context.Context, m map[string][]string) context.Context {
	return context.WithValue(ctx, keyWidgetExtras, m)
}

// GetWidgetExtras returns the widgets that add to others, never nil.
func GetWidgetExtras(ctx context.Context) map[string][]string {
	if m, ok := ctx.Value(keyWidgetExtras).(map[string][]string); ok && m != nil {
		return m
	}
	return map[string][]string{}
}

// SetAccentColor stores the campaign's custom accent color in the context.
func SetAccentColor(ctx context.Context, color string) context.Context {
	return context.WithValue(ctx, keyAccentColor, color)
}

// keyAccentSurface1/2 hold the campaign's surface-pair accents: slot 1 stays
// the chrome accent above; these two are consumed by themed content surfaces
// as primary/secondary via --color-accent-surface-1/2 tokens. Unset surfaces
// fall back to the chrome accent through var(..., var(--color-accent)) chains.
const (
	keyAccentSurface1 ctxKey = "layout_accent_surface_1"
	keyAccentSurface2 ctxKey = "layout_accent_surface_2"
)

// SetAccentSurface stores a surface-pair accent (slot 1 or 2) in the context.
// Any other slot value is ignored — the trio is a fixed vocabulary, not a list.
func SetAccentSurface(ctx context.Context, slot int, color string) context.Context {
	switch slot {
	case 1:
		return context.WithValue(ctx, keyAccentSurface1, color)
	case 2:
		return context.WithValue(ctx, keyAccentSurface2, color)
	}
	return ctx
}

// GetAccentSurface returns the surface-pair accent for slot 1 or 2, or empty
// string when unset (consumers then inherit the chrome accent via CSS fallback).
func GetAccentSurface(ctx context.Context, slot int) string {
	switch slot {
	case 1:
		color, _ := ctx.Value(keyAccentSurface1).(string)
		return color
	case 2:
		color, _ := ctx.Value(keyAccentSurface2).(string)
		return color
	}
	return ""
}

// GetAccentColor returns the campaign's custom accent color, or empty string for default.
func GetAccentColor(ctx context.Context) string {
	color, _ := ctx.Value(keyAccentColor).(string)
	return color
}

// keyAccentAction/keyAccentApp hold the campaign's two semantic accent slots:
// slot 2 "Action highlight" (primary buttons, hover/press, FABs) and slot 3
// "App accent" (per-app identity — character pages, calendar app). Site
// accent (slot 1) is the existing keyAccentColor above.
const (
	keyAccentAction ctxKey = "layout_accent_action"
	keyAccentApp    ctxKey = "layout_accent_app"
)

// SetAccentAction stores the campaign's action-highlight accent in the context.
func SetAccentAction(ctx context.Context, color string) context.Context {
	return context.WithValue(ctx, keyAccentAction, color)
}

// GetAccentAction returns the campaign's action-highlight accent, or empty
// string when unset (consumers then inherit the site accent via CSS fallback).
func GetAccentAction(ctx context.Context) string {
	color, _ := ctx.Value(keyAccentAction).(string)
	return color
}

// SetAccentApp stores the campaign's app-identity accent in the context.
func SetAccentApp(ctx context.Context, color string) context.Context {
	return context.WithValue(ctx, keyAccentApp, color)
}

// GetAccentApp returns the campaign's app-identity accent, or empty string
// when unset (consumers then inherit the legacy surface-1 accent, then the
// site accent, via CSS fallback chains).
func GetAccentApp(ctx context.Context) string {
	color, _ := ctx.Value(keyAccentApp).(string)
	return color
}

// AccentColorCSS returns a CSS block that overrides the accent color custom
// properties. It computes hover (darker) and light (lighter) variants from the
// base hex color. Returns empty string if no accent is set.
func AccentColorCSS(ctx context.Context) string {
	// Site slot (semantic slot 1 — "chrome"). Campaigns that never touch the
	// other slots must render exactly this CSS (pinned by TestAccentColorCSS_*).
	css := accentSlotCSS("--color-accent", GetAccentColor(ctx))
	// Legacy surface pair. Unset slots emit nothing — consumers inherit
	// chrome via var(--color-accent-surface-N, var(--color-accent)).
	css += accentSlotCSS("--color-accent-surface-1", GetAccentSurface(ctx, 1))
	css += accentSlotCSS("--color-accent-surface-2", GetAccentSurface(ctx, 2))
	// Semantic slots. Unset emits nothing; consumers' var() fallback chains
	// resolve through the legacy trio down to the site accent, so this is
	// additive and never changes the bytes emitted above.
	css += accentSlotCSS("--color-accent-action", GetAccentAction(ctx))
	css += accentSlotCSS("--color-accent-app", GetAccentApp(ctx))
	return css
}

// accentSlotCSS renders one accent slot's :root block: the base color plus
// derived hover (12% darken) and light (60% white-blend) variants and their
// RGB triples. The derivation is shared by all slots so they can never drift.
// Empty base emits nothing; a non-#RRGGBB base passes through without
// variants (for hand-entered values the picker never produces).
func accentSlotCSS(varName, base string) string {
	if base == "" {
		return ""
	}
	r, g, b, ok := parseHex(base)
	if !ok {
		return fmt.Sprintf(":root{%s:%s;}", varName, base)
	}
	// Hover: darken by ~12%
	hr, hg, hb := clampByte(int(float64(r)*0.88)), clampByte(int(float64(g)*0.88)), clampByte(int(float64(b)*0.88))
	// Light: blend toward white by ~60%
	lr, lg, lb := clampByte(int(float64(r)+float64(255-r)*0.6)), clampByte(int(float64(g)+float64(255-g)*0.6)), clampByte(int(float64(b)+float64(255-b)*0.6))
	return fmt.Sprintf(
		":root{%[1]s:%[2]s;%[1]s-hover:#%02[3]x%02[4]x%02[5]x;%[1]s-light:#%02[6]x%02[7]x%02[8]x;"+
			"%[1]s-rgb:%[9]d %[10]d %[11]d;%[1]s-hover-rgb:%[3]d %[4]d %[5]d;%[1]s-light-rgb:%[6]d %[7]d %[8]d;}",
		varName, base, hr, hg, hb, lr, lg, lb, r, g, b,
	)
}

// parseHex parses a #RRGGBB hex color into RGB components.
func parseHex(hex string) (r, g, b uint8, ok bool) {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) != 6 {
		return 0, 0, 0, false
	}
	rv, err1 := strconv.ParseUint(hex[0:2], 16, 8)
	gv, err2 := strconv.ParseUint(hex[2:4], 16, 8)
	bv, err3 := strconv.ParseUint(hex[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, 0, 0, false
	}
	return uint8(rv), uint8(gv), uint8(bv), true
}

// clampByte clamps an int to the 0-255 range.
func clampByte(v int) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// SetFontFamily stores the campaign's custom font family in the context.
func SetFontFamily(ctx context.Context, family string) context.Context {
	return context.WithValue(ctx, keyFontFamily, family)
}

// GetFontFamily returns the campaign's custom font family, or empty string for default.
func GetFontFamily(ctx context.Context) string {
	family, _ := ctx.Value(keyFontFamily).(string)
	return family
}

// fontFamilyCSSMap maps font family setting values to CSS font-family declarations.
var fontFamilyCSSMap = map[string]string{
	"serif":        "Georgia, 'Times New Roman', serif",
	"sans-serif":   "'Inter', system-ui, sans-serif",
	"monospace":    "'JetBrains Mono', 'Fira Code', monospace",
	"georgia":      "Georgia, Cambria, serif",
	"merriweather": "'Merriweather', Georgia, serif",
}

// FontFamilyCSS returns a CSS block that overrides the body font family.
// Returns empty string if no custom font is set.
func FontFamilyCSS(ctx context.Context) string {
	family := GetFontFamily(ctx)
	if family == "" {
		return ""
	}
	css, ok := fontFamilyCSSMap[family]
	if !ok {
		return ""
	}
	return fmt.Sprintf(":root{--font-campaign:%s;}", css)
}

// SetBrandName stores the campaign's custom brand name in the context.
func SetBrandName(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, keyBrandName, name)
}

// GetBrandName returns the campaign's custom brand name, or empty string for default.
func GetBrandName(ctx context.Context) string {
	name, _ := ctx.Value(keyBrandName).(string)
	return name
}

// GetDisplayName returns the name to show for the current campaign in chrome
// (topbar + sidebar): the custom brand name when the owner has set one, else
// the campaign's real name. Single source of truth for the brand-name-override
// fallback, so topbar and sidebar can't disagree. Callers already inside an
// in-campaign guard can use this directly; GetBrandName is empty whenever no
// brand is set (or off-campaign), so the fallback is always correct.
func GetDisplayName(ctx context.Context) string {
	if name := GetBrandName(ctx); name != "" {
		return name
	}
	return GetCampaignName(ctx)
}

// SetBrandLogo stores the campaign's brand logo media path in the context.
func SetBrandLogo(ctx context.Context, path string) context.Context {
	return context.WithValue(ctx, keyBrandLogo, path)
}

// GetBrandLogo returns the campaign's brand logo path, or empty string if none.
func GetBrandLogo(ctx context.Context) string {
	path, _ := ctx.Value(keyBrandLogo).(string)
	return path
}

// TopbarStyleData holds topbar visual customization for template rendering.
// Defined here to avoid importing the campaigns package.
type TopbarStyleData struct {
	Mode         string
	Color        string
	GradientFrom string
	GradientTo   string
	GradientDir  string
	ImagePath    string
	Scrim        string // "light", "strong" or "" (medium) over an image
}

// SetTopbarStyle stores the campaign's topbar style in the context.
func SetTopbarStyle(ctx context.Context, style *TopbarStyleData) context.Context {
	return context.WithValue(ctx, keyTopbarStyle, style)
}

// GetTopbarStyle returns the campaign's topbar style, or nil for default.
func GetTopbarStyle(ctx context.Context) *TopbarStyleData {
	style, _ := ctx.Value(keyTopbarStyle).(*TopbarStyleData)
	return style
}

// SetSkyCalendarID stores the calendar the campaign's sky is drawn from for
// this viewer: the Sky header background and the Customize page's example
// of it read it.
func SetSkyCalendarID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, keySkyCalendarID, id)
}

// GetSkyCalendarID returns the calendar the sky is drawn from, or "" when
// there is none this viewer may see.
func GetSkyCalendarID(ctx context.Context) string {
	id, _ := ctx.Value(keySkyCalendarID).(string)
	return id
}

// TopbarContentData holds the topbar center area content for templates.
type TopbarContentData struct {
	Mode  string
	Quote string
	Links []TopbarLinkData
	// Widgets is the Customize page's ordered list ("links", "text"); nil
	// for an older save, where Mode alone decides.
	Widgets []string
	// Live is today's data for the date, weather, moon and game-night
	// widgets, filled per request by the app from the calendar and sessions
	// services. Nil, or any empty field, means that widget has nothing to
	// draw and stays out of the bar.
	Live *TopbarLiveData
}

// TopbarLiveData is the read-only, already-formatted text of the header's
// data-backed widgets. The layouts package takes strings, never the
// calendar or sessions types, so the templates stay plugin-agnostic.
type TopbarLiveData struct {
	// Date is the in-world date, e.g. "14 Frostfall 1203".
	Date string
	// Weather is today's weather only, never a forecast, e.g. "Clear, 4°".
	Weather string
	// Moons holds today's phase for each visible moon.
	Moons []TopbarMoon
	// Era is the name of the era today falls in, e.g. "Age of Ash".
	Era string
	// NextNight is the countdown to the next game night, e.g. "Fri 7 pm".
	NextNight TopbarNight
}

// TopbarMoon is one moon's phase today.
type TopbarMoon struct {
	Name  string
	Phase string
}

// TopbarNight is the next game night: Label is the short text in the chip,
// Title the fuller wording shown on hover.
type TopbarNight struct {
	Label string
	Title string
}

// TopbarWidgets returns the header's widgets in order, reading an older
// save's single Mode as a one-widget list.
func (tc *TopbarContentData) TopbarWidgets() []string {
	if tc == nil {
		return nil
	}
	if tc.Widgets != nil {
		return tc.Widgets
	}
	switch tc.Mode {
	case "links":
		return []string{"links"}
	case "quote":
		return []string{"text"}
	}
	return nil
}

// TopbarLinkData holds a single quick-link button for the topbar.
type TopbarLinkData struct {
	Label string
	URL   string
	Icon  string
}

// SetTopbarContent stores the campaign's topbar content configuration in the context.
func SetTopbarContent(ctx context.Context, content *TopbarContentData) context.Context {
	return context.WithValue(ctx, keyTopbarContent, content)
}

// GetTopbarContent returns the campaign's topbar content, or nil for empty.
func GetTopbarContent(ctx context.Context) *TopbarContentData {
	content, _ := ctx.Value(keyTopbarContent).(*TopbarContentData)
	return content
}

// SetDegradedPluginCount stores the number of unhealthy plugins in the context.
// Used by the admin sidebar to show a warning badge on the Database link.
func SetDegradedPluginCount(ctx context.Context, count int) context.Context {
	return context.WithValue(ctx, keyDegradedPluginCount, count)
}

// SetAdminNavPins stores the signed-in admin's own pinned admin pages
// (sidebar item links, in pin order).
func SetAdminNavPins(ctx context.Context, pins []string) context.Context {
	return context.WithValue(ctx, keyAdminNavPins, pins)
}

// GetAdminNavPins returns the admin's pinned page links, or nil.
func GetAdminNavPins(ctx context.Context) []string {
	pins, _ := ctx.Value(keyAdminNavPins).([]string)
	return pins
}

// GetDegradedPluginCount returns the number of unhealthy plugins, or 0.
func GetDegradedPluginCount(ctx context.Context) int {
	count, _ := ctx.Value(keyDegradedPluginCount).(int)
	return count
}

// boolString is the "true"/"false" an aria attribute needs.
func boolString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
