// Package campaigns manages campaigns (worldbuilding containers) and their
// role-based membership system. A campaign is the top-level organizational
// unit that holds all entities, maps, timelines, etc.
//
// This is a CORE plugin -- always enabled, cannot be disabled.
package campaigns

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/tilegrid"
)

// --- Role System ---

// Role represents a user's permission level within a campaign.
// Higher numeric values indicate more permissions. Use >= comparisons:
//
//	if role >= RoleScribe { /* allow content creation */ }
type Role int

const (
	// RoleNone indicates the user has no membership in the campaign.
	// Used when a site admin accesses a campaign they haven't joined.
	RoleNone Role = 0

	// RolePlayer grants read access to permitted content. Default role on join.
	RolePlayer Role = 1

	// RoleScribe grants create/edit access to notes and entities.
	// The TTRPG note-taker / co-author.
	RoleScribe Role = 2

	// RoleOwner grants full control over the campaign. One per campaign.
	// Can transfer ownership, manage members, and change settings.
	RoleOwner Role = 3
)

// RoleFromString converts a database role string to a Role constant.
func RoleFromString(s string) Role {
	switch s {
	case "owner":
		return RoleOwner
	case "scribe":
		return RoleScribe
	case "player":
		return RolePlayer
	default:
		return RoleNone
	}
}

// String returns the database-safe string representation of a Role.
func (r Role) String() string {
	switch r {
	case RoleOwner:
		return "owner"
	case RoleScribe:
		return "scribe"
	case RolePlayer:
		return "player"
	default:
		return ""
	}
}

// DisplayName returns a human-readable label for the role.
func (r Role) DisplayName() string {
	switch r {
	case RoleOwner:
		return "Owner"
	case RoleScribe:
		return "Scribe"
	case RolePlayer:
		return "Player"
	default:
		return "None"
	}
}

// IsValid returns true if this is a valid campaign membership role.
func (r Role) IsValid() bool {
	return r >= RolePlayer && r <= RoleOwner
}

// --- Domain Models ---

// Validation constants for campaign fields.
const (
	MaxCampaignNameLen    = 200
	MaxDescriptionLen     = 5000
	MaxWelcomeMessageLen  = 500
)

// Campaign represents a top-level worldbuilding container.
type Campaign struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Slug            string    `json:"slug"`
	Description     *string   `json:"description,omitempty"`
	IsPublic        bool      `json:"is_public"`
	Settings        string    `json:"settings"`
	BackdropPath    *string   `json:"backdrop_path,omitempty"`
	SidebarConfig   string    `json:"sidebar_config"`
	DashboardLayout      *string   `json:"dashboard_layout,omitempty"`       // JSON layout; nil = use hardcoded default.
	OwnerDashboardLayout *string   `json:"owner_dashboard_layout,omitempty"` // Owner-only dashboard layout; nil = use default.
	CreatedBy            string    `json:"created_by"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	ArchivedAt      *time.Time `json:"archived_at,omitempty"`               // Soft-archive timestamp; nil = active.
	JoinCode        *string    `json:"join_code,omitempty"`                  // Shareable invite code; nil = no active link.
}

// TrashedCampaign is a campaign waiting in the site Trash, as the admin Trash
// page needs it. It is a separate type from Campaign on purpose: a trashed
// campaign must never come back from the reads that open one, so nothing that
// takes a *Campaign can be handed a trashed row by mistake.
type TrashedCampaign struct {
	ID   string
	Name string
	Slug string
	// DeletedAt starts the retention clock.
	DeletedAt time.Time
	// DeletedBy is the account that deleted it; DeletedByName is a copy of
	// the name taken then, so the Trash still reads right if the account goes.
	DeletedBy     *string
	DeletedByName string
	// Emptying is true once the final delete has begun and Undo is refused.
	Emptying bool
	// StorageBytes is the size of the media it holds, which still counts
	// against the site's storage while it waits.
	StorageBytes int64
}

// IsArchived returns true if the campaign has been soft-archived.
func (c *Campaign) IsArchived() bool {
	return c.ArchivedAt != nil
}

// SidebarConfig holds campaign-level sidebar customization settings.
// Stored as JSON in campaigns.sidebar_config. Controls the ordered list of
// sidebar items plus the sets of individually-hidden entities and folder
// nodes. This is the single, unified sidebar model; the EnsureSidebarItems
// boot reconciler converts any straggler campaign onto Items (see
// sidebar_reconcile.go). An empty Items array is valid — it renders the
// default sidebar, synthesized by the render injector.
type SidebarConfig struct {
	// Items is the unified, ordered list of all sidebar items. Each item
	// has a type (dashboard, addon, category, section, link, all_pages)
	// and is rendered in array order. Owners can reorder, show/hide any item.
	Items []SidebarItem `json:"items,omitempty"`

	// HiddenEntityIDs is a set of individual entity IDs that should be
	// hidden from the sidebar for non-owner roles.
	HiddenEntityIDs []string `json:"hidden_entity_ids,omitempty"`

	// HiddenNodeIDs is a set of sidebar folder node IDs that should be
	// hidden from the sidebar for non-owner roles.
	HiddenNodeIDs []string `json:"hidden_node_ids,omitempty"`
}

// SidebarItem represents a single item in the unified sidebar navigation.
// Apps, categories, the owner's sections and links are all items, so owners
// can arrange everything with one mechanism; nav.go reads them into sections.
//
// Nesting is intentionally NOT a field here. Whether a category renders
// nested under a parent is derived from entity_types.parent_type_id (the
// structural source of truth); a persisted "nested" flag would be a second
// source of truth that can drift.
type SidebarItem struct {
	Type string `json:"type"` // "app" (or its older spelling "addon"), "category", "section", "link"; "dashboard" and "all_pages" in older configs
	// Visible false hides the item from players. The owner still sees it,
	// marked as hidden, so they can reach what they hid while they prep.
	Visible bool   `json:"visible"`
	Slug    string `json:"slug,omitempty"`    // App slug (for type=app/addon).
	TypeID  int    `json:"type_id,omitempty"` // Entity type ID (for type=category).
	ID      string `json:"id,omitempty"`      // Unique ID (for sections/links).
	Label   string `json:"label,omitempty"`   // Display label (for sections/links).
	URL     string `json:"url,omitempty"`     // Link URL (for type=link).
	Icon    string `json:"icon,omitempty"`    // FontAwesome icon (for type=link).
	// Section is the section the item sits in: "pinned", "apps",
	// "categories" or the id of one of the owner's sections. Empty on items
	// saved before sections existed; NormalizeNav places those where the old
	// sidebar drew them.
	Section string `json:"section,omitempty"`
}

// ParseSidebarConfig parses the campaign's sidebar_config JSON into a
// SidebarConfig struct. Returns an empty config on parse failure.
func (c *Campaign) ParseSidebarConfig() SidebarConfig {
	var cfg SidebarConfig
	if c.SidebarConfig != "" {
		if err := json.Unmarshal([]byte(c.SidebarConfig), &cfg); err != nil {
			slog.Warn("failed to parse sidebar config, using defaults",
				slog.String("campaign_id", c.ID),
				slog.String("error", err.Error()),
			)
		}
	}
	return cfg
}

// MemberLister provides campaign membership data. Defined here so plugins
// (timeline, sessions, etc.) can depend on campaigns.MemberLister instead
// of duplicating the interface.
type MemberLister interface {
	ListMembers(ctx context.Context, campaignID string) ([]CampaignMember, error)
}

// CampaignMember represents a user's membership in a campaign.
type CampaignMember struct {
	CampaignID string `json:"campaign_id"`
	UserID     string `json:"user_id"`
	Role       Role   `json:"role"`
	// CharacterEntityID is, from ListMembers, the character the member plays
	// (the page they own, else the older per-member link); single-member
	// reads return the stored link only.
	CharacterEntityID *string   `json:"character_entity_id,omitempty"`
	JoinedAt          time.Time `json:"joined_at"`

	// Joined from users table for display purposes.
	DisplayName   string  `json:"display_name,omitempty"`
	Email         string  `json:"email,omitempty"`
	AvatarPath    *string `json:"avatar_path,omitempty"`
	// IsGuest marks someone who joined with a guest code and has no email
	// yet; Email is then empty.
	IsGuest bool `json:"is_guest,omitempty"`
	// CharacterName is that character's name, from ListMembers only.
	CharacterName *string `json:"character_name,omitempty"`
	// CharacterShared says every player may see that character's page, so
	// its name and id may go to members other than its player.
	CharacterShared bool `json:"-"`
}

// RedactMemberCharacters clears, for a viewer below Owner visibility, the
// character of every other member whose page players can't all see: a
// hidden hero's name must not reach the rest of the table through the
// member list. Custom-shared pages are cleared too; the list cannot tell
// which viewers a custom grant covers.
func RedactMemberCharacters(members []CampaignMember, visibilityRole int, viewerID string) {
	if visibilityRole >= int(RoleOwner) {
		return
	}
	for i := range members {
		m := &members[i]
		if m.CharacterShared || (viewerID != "" && m.UserID == viewerID) {
			continue
		}
		m.CharacterEntityID, m.CharacterName = nil, nil
	}
}

// CampaignContext holds the resolved campaign and the requesting user's
// effective permissions. Injected into the Echo context by
// RequireCampaignAccess middleware.
//
// MemberRole is the actual campaign_members role (content visibility);
// IsSiteAdmin is the site-level admin flag (admin routes only) — an admin
// who joined as Player sees Player-visible content, and one who hasn't
// joined has MemberRole=RoleNone.
//
// A non-member viewer (logged-out, or authenticated but not in the
// campaign) also gets MemberRole=RoleNone — strictly below RolePlayer, so
// RolePlayer always means "an authenticated party member". IsMember/
// IsAnonymous record WHY MemberRole is RoleNone, so callers can tell "the
// public" from "a Player" without re-deriving it from the role int.
type CampaignContext struct {
	Campaign    *Campaign
	MemberRole  Role // Actual membership role, or RoleNone if not a member.
	IsSiteAdmin bool // True if user has users.is_admin flag.
	IsDmGranted bool // True if user has been granted dm_only visibility by Owner.
	// IsMember is true only when MemberRole came from a real campaign_members
	// row. False for anonymous visitors, authenticated non-members, and
	// admins viewing without joining. Lets callers distinguish "RoleNone
	// because not a member" from a genuine low role.
	IsMember bool
	// IsAnonymous is true when there is no authenticated session at all
	// (logged-out public-campaign visitor). Implies !IsMember. Used by the
	// glance badge to label content "visible to the public".
	IsAnonymous bool
	// VisitUntil is set for a signed-in non-member reading the campaign on a
	// look-around pass: when the pass ends. They see what a public visitor
	// sees (RoleNone), and write routes refuse them like any non-member.
	VisitUntil *time.Time

	// Preview, PreviewerRole and PreviewerCanDM exist ONLY to draw the
	// preview's own chrome: the "Dashboard for" line, the strip, the eye and
	// the way back. They record that the DM team is looking as someone else
	// and who they really are. Nothing may ever grant access, widen
	// visibility or pick a role from them; every access decision reads
	// MemberRole, IsMember and IsDmGranted, which a preview has already
	// lowered.
	Preview        string // "", PreviewPlayer, PreviewGuest or PreviewGuestCode
	PreviewerRole  Role   // The viewer's real role while Preview is set.
	PreviewerCanDM bool   // Whether the viewer is really on the DM team.
}

// The ways the DM team can look at the campaign as someone else: as a
// player, as a visitor with no code, and as a visitor who came in on a guest
// code (a look-around pass).
const (
	PreviewPlayer    = "player"
	PreviewGuest     = "guest"
	PreviewGuestCode = "guestcode"
)

// previewPassDays is how long the pass in a guest-code preview runs. A real
// pass lasts at most a week, so the preview shows the longest one.
const previewPassDays = 7

// InGuestPreview reports whether this context is either guest preview.
// Chrome only (see Preview).
func (cc *CampaignContext) InGuestPreview() bool {
	return cc.Preview == PreviewGuest || cc.Preview == PreviewGuestCode
}

// DMTeamChrome reports whether the viewer is really on the DM team, even
// while a preview has lowered their role. Chrome only (see Preview).
func (cc *CampaignContext) DMTeamChrome() bool {
	return cc.CanAuthorDmOnly() || cc.PreviewerCanDM
}

// OwnerChrome reports whether the viewer is really the owner, even while a
// preview has lowered their role. Chrome only (see Preview).
func (cc *CampaignContext) OwnerChrome() bool {
	return cc.MemberRole >= RoleOwner || cc.PreviewerRole >= RoleOwner
}

// PlayerPreview is a copy of cc that draws a page as a player sees it, for an
// owner with "view as player" on: edit controls, owner menus and Director
// grants fall away. Display only: pass it to templates, never to a write or
// an access check.
func (cc *CampaignContext) PlayerPreview() *CampaignContext {
	out := *cc
	out.Preview = PreviewPlayer
	out.PreviewerRole = cc.MemberRole
	out.PreviewerCanDM = cc.CanAuthorDmOnly()
	out.MemberRole = RolePlayer
	out.IsDmGranted = false
	out.IsSiteAdmin = false
	return &out
}

// GuestPreviewContext is the context a signed-in visitor who is not a member
// gets, with the real viewer recorded for the preview's chrome. It is built
// from nothing but the campaign, never copied from cc, so a field added to
// CampaignContext later defaults to no access in a guest preview. It can only
// lower privileges. Call it on the REAL context of a request from the DM
// team; ADR-074.
func (cc *CampaignContext) GuestPreviewContext() *CampaignContext {
	return &CampaignContext{
		Campaign:       cc.Campaign,
		MemberRole:     RoleNone,
		Preview:        PreviewGuest,
		PreviewerRole:  cc.MemberRole,
		PreviewerCanDM: cc.CanAuthorDmOnly(),
	}
}

// GuestCodePreviewContext is GuestPreviewContext for a visitor who came in on
// a guest code: the same visitor, holding a look-around pass that ends a week
// from now. A pass gives exactly what a public visit gives (RoleNone) and
// opens a private campaign for reading, so this lowers a DM-team member as
// far as GuestPreviewContext does; ADR-076.
func (cc *CampaignContext) GuestCodePreviewContext(now time.Time) *CampaignContext {
	out := cc.GuestPreviewContext()
	out.Preview = PreviewGuestCode
	until := now.Add(previewPassDays * 24 * time.Hour)
	out.VisitUntil = &until
	return out
}

// EffectiveRole returns the permission level to use for route-level authorization.
// Site admins who are not members still get RoleNone here -- they should use
// /admin routes instead for admin operations.
func (cc *CampaignContext) EffectiveRole() Role {
	return cc.MemberRole
}

// VisibilityRole returns the effective role for content visibility filtering.
// DM-granted users are treated as Owners for visibility purposes so they
// can see dm_only content, while their actual MemberRole stays unchanged
// for authorization (create/edit) checks.
//
// For anonymous / non-member viewers this returns int(RoleNone) == 0, which is
// below RolePlayer (1). In the visibility filter a role-tier grant matches when
// subject_id <= viewerRole, so a viewer at 0 matches no Player-role grant — the
// public sees only content marked public/everyone (default + not-private, or an
// explicit 'public' grant), never Player-only or Player-role tag grants.
func (cc *CampaignContext) VisibilityRole() int {
	if cc.IsDmGranted {
		return int(RoleOwner)
	}
	return int(cc.MemberRole)
}

// CanControlWorldState reports whether the user may drive live world-state
// (advance time, set weather/mood): the campaign Owner OR a DM-grantee.
// A DmGrant is a co-DM grant, not just secret-viewing — see CanAuthorDmOnly.
func (cc *CampaignContext) CanControlWorldState() bool {
	return cc.MemberRole >= RoleOwner || cc.IsDmGranted
}

// CanAuthorDmOnly reports whether the user may CREATE/mark dm_only content.
// Same co-DM capability as world-state control: a DM grant confers writing
// dm_only content as well as reading it (VisibilityRole). Gate create, edit
// and visibility controls on this, so the grant is honoured.
func (cc *CampaignContext) CanAuthorDmOnly() bool {
	return cc.MemberRole >= RoleOwner || cc.IsDmGranted
}

// OwnershipTransfer represents a pending campaign ownership transfer.
type OwnershipTransfer struct {
	ID         string    `json:"id"`
	CampaignID string    `json:"campaign_id"`
	FromUserID string    `json:"from_user_id"`
	ToUserID   string    `json:"to_user_id"`
	Token      string    `json:"-"` // Never expose in JSON.
	ExpiresAt  time.Time `json:"expires_at"`
	CreatedAt  time.Time `json:"created_at"`
}

// --- Dashboard Layout Types ---

// DefaultDashboardLayout returns the synthesized dashboard layout used
// when a campaign has no custom layout saved. Single source of truth for
// both the live page render and the customization editor — operators
// see the same structure they're about to edit. Each row is full-width
// (12-grid) so existing block components render at their natural width.
func DefaultDashboardLayout() *DashboardLayout {
	full := func(id, blockType string) DashboardRow {
		return DashboardRow{
			ID: "row-" + id,
			Columns: []DashboardColumn{
				{
					ID:    "col-" + id,
					Width: 12,
					Blocks: []DashboardBlock{
						{ID: "blk-" + id, Type: blockType},
					},
				},
			},
		}
	}
	return &DashboardLayout{
		Rows: []DashboardRow{
			full("welcome", BlockWelcomeBanner),
			full("quick", BlockQuickActions),
			full("categories", BlockCategoryGrid),
			full("recent", BlockRecentPages),
		},
	}
}

// ComingUpRepeats marks, by row, column and block index, every Coming up
// block after the first. The retired session tracker draws the same card, so
// a layout holding both would otherwise show it twice.
func (l *DashboardLayout) ComingUpRepeats() map[[3]int]bool {
	repeats := map[[3]int]bool{}
	seen := false
	for ri, row := range l.Rows {
		// Tiles are keyed by column -1 and their position in the section.
		for ti, t := range row.Tiles {
			if t.Type != BlockComingUp && t.Type != BlockSessionTracker {
				continue
			}
			if seen {
				repeats[[3]int{ri, -1, ti}] = true
			}
			seen = true
		}
		for ci, col := range row.Columns {
			for bi, b := range col.Blocks {
				if b.Type != BlockComingUp && b.Type != BlockSessionTracker {
					continue
				}
				if seen {
					repeats[[3]int{ri, ci, bi}] = true
				}
				seen = true
			}
		}
	}
	return repeats
}

// DashboardLayout defines a configurable dashboard using a row/column/block
// grid system inspired by Kanka. Stored as JSON in the dashboard_layout column
// of campaigns (and entity_types for category dashboards). NULL means "use the
// hardcoded default dashboard".
type DashboardLayout struct {
	Rows []DashboardRow `json:"rows"`
}

// DashboardRow is a horizontal row in the dashboard grid. An ordinary row
// (Kind empty) holds columns of blocks. A tile section (Kind "tiles") holds
// Tiles on a 4-column grid instead and has no columns; see internal/tilegrid.
type DashboardRow struct {
	ID      string            `json:"id"`
	Kind    string            `json:"kind,omitempty"`
	Columns []DashboardColumn `json:"columns"`
	Tiles   []tilegrid.Tile   `json:"tiles,omitempty"`
}

// DashboardColumn is a column within a row. Width is 1-12 (12-column grid).
type DashboardColumn struct {
	ID     string           `json:"id"`
	Width  int              `json:"width"` // 1-12 grid units.
	Blocks []DashboardBlock `json:"blocks"`
}

// DashboardBlock is a single content block within a column.
// The Type field determines which Templ component renders it.
// Config holds type-specific options (e.g. limit, entity_type_id).
type DashboardBlock struct {
	ID     string         `json:"id"`
	Type   string         `json:"type"`
	Config map[string]any `json:"config,omitempty"`
}

// RoleDashboardLayouts holds per-role campaign page layouts. When the
// dashboard_layout column uses the new role-keyed format, each role can have
// its own layout. Players, Scribes and the Director fall back to Default when
// their own layout is nil; guests fall back to DefaultGuestDashboardLayout
// instead, so a home arranged for members never reaches a visitor.
type RoleDashboardLayouts struct {
	Default  *DashboardLayout `json:"default,omitempty"`
	Player   *DashboardLayout `json:"player,omitempty"`
	Scribe   *DashboardLayout `json:"scribe,omitempty"`
	Director *DashboardLayout `json:"director,omitempty"`
	Guest    *DashboardLayout `json:"guest,omitempty"`
}

// isEmpty reports whether no role has a saved layout.
func (r *RoleDashboardLayouts) isEmpty() bool {
	return r.Default == nil && r.Player == nil && r.Scribe == nil && r.Director == nil && r.Guest == nil
}

// Home audiences: who a campaign home is arranged for. The names are the
// `?role=` values of the dashboard-layout endpoint.
const (
	HomeDefault  = "default"
	HomePlayer   = "player"
	HomeScribe   = "scribe"
	HomeDirector = "director"
	HomeGuest    = "guest"
)

// ValidHomeAudience reports whether name is one of the home audiences.
func ValidHomeAudience(name string) bool {
	switch name {
	case HomeDefault, HomePlayer, HomeScribe, HomeDirector, HomeGuest:
		return true
	}
	return false
}

// HomeAudience returns which saved home this viewer gets: the owner and every
// co-DM get the Director's, a viewer with no membership gets the guest one,
// and members get their role's.
func (cc *CampaignContext) HomeAudience() string {
	switch {
	case cc.CanAuthorDmOnly():
		return HomeDirector
	case !cc.IsMember:
		return HomeGuest
	case cc.MemberRole == RoleScribe:
		return HomeScribe
	case cc.MemberRole == RolePlayer:
		return HomePlayer
	}
	return HomeDefault
}

// DefaultGuestDashboardLayout is the home a visitor sees until the owner
// arranges one for guests: the about, the pages open to them and the latest
// of those. It holds no block a visitor can't use.
func DefaultGuestDashboardLayout() *DashboardLayout {
	full := DefaultDashboardLayout()
	guest := &DashboardLayout{}
	for _, row := range full.Rows {
		if row.ID == "row-quick" {
			continue
		}
		guest.Rows = append(guest.Rows, row)
	}
	return guest
}

// HasSavedHome reports whether the audience has a layout of its own saved.
func (c *Campaign) HasSavedHome(audience string) bool {
	return c.GetRoleDashboardJSON(audience) != nil
}

// HomeLayout returns the layout an audience sees and whether it is that
// audience's own saved layout (false means it is borrowed from a fallback).
// Fallbacks: guest → the built-in guest home; every other audience → the
// saved Default → the built-in home.
func (c *Campaign) HomeLayout(audience string) (*DashboardLayout, bool) {
	if own := c.GetRoleDashboardJSON(audience); own != nil {
		return own, true
	}
	if audience == HomeGuest {
		return DefaultGuestDashboardLayout(), false
	}
	if def := c.ParseDashboardLayout(); def != nil {
		return def, false
	}
	return DefaultDashboardLayout(), false
}

// ParseDashboardLayout parses the campaign's dashboard_layout JSON into a
// DashboardLayout struct. Returns nil if the column is NULL (use default).
// For backward compatibility, this returns the "default" layout from the
// role-keyed format, or the bare layout from the legacy format.
func (c *Campaign) ParseDashboardLayout() *DashboardLayout {
	if c.DashboardLayout == nil || *c.DashboardLayout == "" {
		return nil
	}
	var layout DashboardLayout
	if err := json.Unmarshal([]byte(*c.DashboardLayout), &layout); err != nil {
		slog.Warn("failed to parse dashboard layout, using default",
			slog.String("campaign_id", c.ID),
			slog.String("error", err.Error()),
		)
		return nil
	}
	// If we got a valid layout with rows, it's legacy format.
	if len(layout.Rows) > 0 {
		return &layout
	}
	// Try role-keyed format.
	roles := c.parseRoleDashboardLayouts()
	if roles != nil && roles.Default != nil {
		return roles.Default
	}
	return nil
}

// ParseRoleDashboardLayout returns the dashboard layout for the given role.
// Falls back: role-specific → default → nil (use hardcoded default).
// Handles both legacy format (bare layout) and new role-keyed format.
func (c *Campaign) ParseRoleDashboardLayout(role Role) *DashboardLayout {
	if c.DashboardLayout == nil || *c.DashboardLayout == "" {
		return nil
	}

	// Try legacy format first (bare {"rows": [...]}).
	var bare DashboardLayout
	if err := json.Unmarshal([]byte(*c.DashboardLayout), &bare); err == nil && len(bare.Rows) > 0 {
		return &bare // Legacy: all roles see the same layout.
	}

	// Try role-keyed format.
	roles := c.parseRoleDashboardLayouts()
	if roles == nil {
		return nil
	}

	// Look up role-specific layout, fall back to default.
	switch role {
	case RolePlayer:
		if roles.Player != nil {
			return roles.Player
		}
	case RoleScribe:
		if roles.Scribe != nil {
			return roles.Scribe
		}
	}
	return roles.Default
}

// parseRoleDashboardLayouts attempts to parse the dashboard_layout column as
// the role-keyed wrapper format.
func (c *Campaign) parseRoleDashboardLayouts() *RoleDashboardLayouts {
	if c.DashboardLayout == nil || *c.DashboardLayout == "" {
		return nil
	}
	var roles RoleDashboardLayouts
	if err := json.Unmarshal([]byte(*c.DashboardLayout), &roles); err != nil {
		return nil
	}
	if roles.isEmpty() {
		return nil
	}
	return &roles
}

// GetRoleDashboardJSON extracts a single role's layout from the dashboard_layout
// column. Used by the API to return role-specific layouts to the editor.
func (c *Campaign) GetRoleDashboardJSON(roleName string) *DashboardLayout {
	if c.DashboardLayout == nil || *c.DashboardLayout == "" {
		return nil
	}

	// Check legacy format (bare layout → treat as "default").
	var bare DashboardLayout
	if err := json.Unmarshal([]byte(*c.DashboardLayout), &bare); err == nil && len(bare.Rows) > 0 {
		if roleName == "default" || roleName == "" {
			return &bare
		}
		return nil // Legacy format has no role-specific layouts.
	}

	// Role-keyed format.
	roles := c.parseRoleDashboardLayouts()
	if roles == nil {
		return nil
	}
	switch roleName {
	case HomePlayer:
		return roles.Player
	case HomeScribe:
		return roles.Scribe
	case HomeDirector:
		return roles.Director
	case HomeGuest:
		return roles.Guest
	default:
		return roles.Default
	}
}

// SetRoleDashboardJSON updates a single role's layout within the role-keyed
// wrapper format and returns the new full JSON string. Migrates legacy format
// to role-keyed format automatically.
func (c *Campaign) SetRoleDashboardJSON(roleName string, layout *DashboardLayout) (*string, error) {
	var roles RoleDashboardLayouts

	if c.DashboardLayout != nil && *c.DashboardLayout != "" {
		// Check if legacy format.
		var bare DashboardLayout
		if err := json.Unmarshal([]byte(*c.DashboardLayout), &bare); err == nil && len(bare.Rows) > 0 {
			// Migrate legacy to role-keyed: existing layout becomes "default".
			roles.Default = &bare
		} else {
			// Try parsing as role-keyed.
			_ = json.Unmarshal([]byte(*c.DashboardLayout), &roles)
		}
	}

	switch roleName {
	case HomePlayer:
		roles.Player = layout
	case HomeScribe:
		roles.Scribe = layout
	case HomeDirector:
		roles.Director = layout
	case HomeGuest:
		roles.Guest = layout
	default:
		roles.Default = layout
	}

	// If all roles are nil, return nil (reset to default).
	if roles.isEmpty() {
		return nil, nil
	}

	data, err := json.Marshal(&roles)
	if err != nil {
		return nil, err
	}
	s := string(data)
	return &s, nil
}

// RemoveRoleDashboardJSON removes a single role's layout from the wrapper.
// Returns the new full JSON string, or nil if all roles are now empty.
func (c *Campaign) RemoveRoleDashboardJSON(roleName string) (*string, error) {
	return c.SetRoleDashboardJSON(roleName, nil)
}

// ParseOwnerDashboardLayout parses the campaign's owner_dashboard_layout JSON
// into a DashboardLayout struct. Returns nil if the column is NULL (use default).
func (c *Campaign) ParseOwnerDashboardLayout() *DashboardLayout {
	if c.OwnerDashboardLayout == nil || *c.OwnerDashboardLayout == "" {
		return nil
	}
	var layout DashboardLayout
	if err := json.Unmarshal([]byte(*c.OwnerDashboardLayout), &layout); err != nil {
		slog.Warn("failed to parse owner dashboard layout, using default",
			slog.String("campaign_id", c.ID),
			slog.String("error", err.Error()),
		)
		return nil
	}
	return &layout
}

// CampaignSettings holds campaign-level configuration stored as JSON in
// the campaigns.settings column. Accent color, display preferences, etc.
type CampaignSettings struct {
	AccentColor       string       `json:"accent_color,omitempty"`        // Hex color, e.g. "#6366f1". "Site accent": overall feel — nav/chrome, links, selection, today ring.
	AccentSurface1    string       `json:"accent_surface_1,omitempty"`    // Customize's "Headers and events" colour. Empty = inherit AccentColor.
	AccentSurface2    string       `json:"accent_surface_2,omitempty"`    // Customize's "Tags and marks" colour. Empty = inherit AccentColor.
	AccentAction      string       `json:"accent_action,omitempty"`       // Older slot for primary buttons; a Customize save clears it. Empty = inherit AccentColor.
	AccentApp         string       `json:"accent_app,omitempty"`          // Older slot for per-app identity; a Customize save clears it. Empty = inherit AccentSurface1, then AccentColor.
	DmGrantIDs        []string     `json:"dm_grant_ids,omitempty"`        // User IDs granted dm_only visibility.
	RemovedMemberIDs  []string     `json:"removed_member_ids,omitempty"`  // People the owner removed; the join link turns them away.
	BrandName         string       `json:"brand_name,omitempty"`          // Custom sidebar brand name (replaces campaign name).
	BrandLogo         string       `json:"brand_logo,omitempty"`          // Media path for brand logo image.
	TopbarStyle       *TopbarStyle   `json:"topbar_style,omitempty"`        // Topbar visual customization.
	TopbarContent     *TopbarContent `json:"topbar_content,omitempty"`     // Customizable topbar center content.
	FontFamily        string         `json:"font_family,omitempty"`       // Campaign body font: "serif", "sans-serif", "monospace", "georgia", "merriweather".
	WelcomeMessage    string       `json:"welcome_message,omitempty"`     // MOTD banner shown on campaign dashboard (max 500 chars).
	Appearance        *Appearance  `json:"appearance,omitempty"`          // Customize page style choices (look, menu highlight, type, buttons, motion); nil = Classic.
	DefaultVisibility string       `json:"default_visibility,omitempty"`  // Default visibility for new entities: "", "dm_only", "private".
	SystemID          string       `json:"system_id,omitempty"`           // Game system ID (e.g. "dnd5e", "drawsteel") or "custom:<url>".
	SetupKept         []string     `json:"setup_kept,omitempty"`          // Setup steps the owner passed on instead of doing ("game", "look"); the others are worked out from what exists.

	// HandoverAfterMonths is the owner's "If you're away" choice: how long
	// they can be unseen before a site admin may hand the campaign to another
	// member. 0 (the default) means never.
	HandoverAfterMonths int `json:"handover_after_months,omitempty"`

	// CharacterTypeIDs and NPCTypeIDs are the page types the owner chose to
	// show as The Party and as NPCs. Pointers because "never chosen" (nil) and
	// "chose none" (empty) differ: the one-time reconciler fills only nil.
	CharacterTypeIDs *[]int `json:"character_type_ids,omitempty"`
	NPCTypeIDs       *[]int `json:"npc_type_ids,omitempty"`

	// FoundryModulePin is the version string the campaign is pinned
	// to for the Chronicle-served Foundry module catalog (e.g. "0.1.5").
	// Empty = follow latest available (manifest endpoint resolves to
	// LatestAvailable).
	FoundryModulePin string `json:"foundry_module_pin,omitempty"`

	// FoundryModulePinMode controls how AutoPinOnInstall treats the
	// campaign when an admin installs a new module version. Valid
	// values are the foundry_vtt.PinMode* constants:
	//   "preserve" → on install, campaign's pin is set to the previous
	//                version (state preserved).
	//   "promote"  → on install, campaign's pin is set to the new
	//                version (auto-bump).
	//   "pinned"   → explicit version pin; install doesn't touch.
	//   "approve_first" → on install, the campaign keeps its pin and the
	//                new version is held until the owner approves it.
	//   "automatic" → serves like "promote", but the owner chose it, so
	//                the ask-first default never replaces it.
	// Empty string means "not yet set"; AutoPinOnInstall treats it the
	// same as "promote".
	FoundryModulePinMode string `json:"foundry_module_pin_mode,omitempty"`

	// EventTierDefinitions holds the per-campaign event tier vocabulary.
	// Empty/nil at read time returns the platform default trio
	// (major / standard / detail) via GetEventTierDefinitions.
	EventTierDefinitions []TierDefinition `json:"event_tier_definitions,omitempty"`

	// HeroChanges is when players may change their own hero's picks. Nil
	// means any time, as before the Director chose.
	HeroChanges *HeroChangeRule `json:"hero_changes,omitempty"`

	// EffectLooks is how conditions look on tokens (see EffectLooks); nil
	// means every condition shows its own look.
	EffectLooks *EffectLooks `json:"effect_looks,omitempty"`

	// TableRules are the Director's house rules that Foundry follows and the
	// campaign AI reads; nil means the book's rules throughout.
	TableRules *TableRules `json:"table_rules,omitempty"`

	// LevelUpSelfServe lets players level their own hero up without a
	// level-up night the Director started. Off by default: the Director
	// opts in, from the DM Screen's level-up fold.
	LevelUpSelfServe bool `json:"level_up_self_serve,omitempty"`
}

// HeroChangeRule is the Director's choice of when a player may change the
// picks of their own hero: for some days after making it, after reaching a
// level, or both. Outside those times the picks are locked until a Director
// reopens one hero. Players may always write their hero's name and story.
type HeroChangeRule struct {
	// AfterMakingDays opens the picks for this many days after the hero is
	// made; 0 does not.
	AfterMakingDays int `json:"after_making_days,omitempty"`
	// AfterLevel opens them for AfterLevelDays days each time the hero
	// reaches a new level of FromLevel or more (every level-up when FromLevel
	// is 0, 1 or 2). A level window always has a length, so a Director never
	// has to remember to close it.
	AfterLevel     bool `json:"after_level,omitempty"`
	FromLevel      int  `json:"from_level,omitempty"`
	AfterLevelDays int  `json:"after_level_days,omitempty"`
}

// HeroChangeMaxDays and HeroChangeMaxLevel bound what a Director may set.
const (
	HeroChangeMaxDays  = 365
	HeroChangeMaxLevel = 100
)

// Validate refuses a rule that opens nothing or holds numbers out of range.
func (r *HeroChangeRule) Validate() error {
	if r == nil {
		return nil
	}
	if r.AfterMakingDays < 0 || r.AfterMakingDays > HeroChangeMaxDays || r.AfterLevelDays < 0 || r.AfterLevelDays > HeroChangeMaxDays {
		return apperror.NewBadRequest(fmt.Sprintf("days must be between 1 and %d", HeroChangeMaxDays))
	}
	if r.AfterLevel && r.AfterLevelDays == 0 {
		return apperror.NewBadRequest("say how many days a new level keeps the picks open")
	}
	if r.FromLevel < 0 || r.FromLevel > HeroChangeMaxLevel {
		return apperror.NewBadRequest(fmt.Sprintf("the level must be between 1 and %d", HeroChangeMaxLevel))
	}
	if r.AfterMakingDays == 0 && !r.AfterLevel {
		return apperror.NewBadRequest("choose after making the hero, after a new level, or both")
	}
	if !r.AfterLevel {
		r.FromLevel, r.AfterLevelDays = 0, 0
	}
	return nil
}

// --- Default visibility for newly created content ---

// DefaultVisibility* are the accepted values of
// CampaignSettings.DefaultVisibility besides empty, which is "Everyone": what
// a stored campaign that never chose reads as. A new campaign starts on
// dm_only (newCampaignSettings).
//
// The Campaign tab offers only Everyone and DM only. "private" is an older
// stored value: entities.is_private is the only flag there is, so it means
// "start hidden" just as dm_only does (ADR-056).
const (
	DefaultVisibilityDMOnly  = "dm_only"
	DefaultVisibilityPrivate = "private"
)

// DefaultsToPrivate reports whether this campaign's DefaultVisibility setting
// means "new content starts hidden from players".
func (s CampaignSettings) DefaultsToPrivate() bool {
	return s.DefaultVisibility == DefaultVisibilityDMOnly ||
		s.DefaultVisibility == DefaultVisibilityPrivate
}

// ResolveNewEntityPrivacy decides is_private for a newly created entity,
// merging the caller's request over the campaign's DefaultVisibility:
//
//	absent         -> campaign default decides
//	explicit false -> public, even under a private default
//	explicit true  -> private
//
// requested is patch.Field[bool], not a plain bool, because a bool can't
// distinguish "omitted" from "sent false" — collapsing them made new
// entities public under a DM-only default. This is the only
// implementation; don't re-derive the rule inline.
//
// An explicit JSON null is treated as absent (create has no stored value to
// clear), matching patch.Field.Val's rule that null on a NOT NULL column
// preserves rather than zeroes.
func (s CampaignSettings) ResolveNewEntityPrivacy(requested patch.Field[bool]) bool {
	if v, ok := requested.Get(); ok {
		return v
	}
	return s.DefaultsToPrivate()
}

// NewPagePrivacy is ResolveNewEntityPrivacy for a page this member is making.
// A Player's or Scribe's new page is always open to players: hidden pages are
// the owner's and Co-DMs', and everyone else sees what players see, so a page
// they made hidden would answer "not found" to them the moment they saved it.
// That includes a hero a player just made for themselves.
func (cc *CampaignContext) NewPagePrivacy(requested patch.Field[bool]) bool {
	if !cc.CanAuthorDmOnly() {
		return false
	}
	return cc.Campaign.ParseSettings().ResolveNewEntityPrivacy(requested)
}

// TierDefinition is a single entry in the per-campaign event tier
// vocabulary. Slugs are stored on Event.Tier as foreign-key-like
// references; TierDefinition supplies the rendering hints (color,
// prominence) the calendar UI consumes. Exactly one tier per
// definition set carries IsDefault=true.
type TierDefinition struct {
	Slug       string `json:"slug"`        // e.g. "major", "standard", "detail", "encounter"
	Name       string `json:"name"`        // display name
	Color      string `json:"color"`       // hex, validated as #RRGGBB
	Prominence int    `json:"prominence"`  // 0-100 visual weight; higher = larger/bolder render
	IsDefault  bool   `json:"is_default"`  // exactly one per definition set
}

// TopbarStyle configures the visual appearance of the campaign's top navigation bar.
type TopbarStyle struct {
	Mode         string `json:"mode"`                       // "solid", "gradient", "moving", "sky" or "image".
	Color        string `json:"color,omitempty"`             // Hex color for solid mode.
	GradientFrom string `json:"gradient_from,omitempty"`     // Start color for gradient mode.
	GradientTo   string `json:"gradient_to,omitempty"`       // End color for gradient mode.
	GradientDir  string `json:"gradient_dir,omitempty"`      // Direction: "to-r", "to-br", etc.
	ImagePath    string `json:"image_path,omitempty"`        // Media path for background image.
	Scrim        string `json:"scrim,omitempty"`             // Shade over an image: "light", "strong"; empty = medium.
}

// TopbarContent configures what the owner wants displayed in the topbar center area.
type TopbarContent struct {
	Mode  string       `json:"mode"`            // "none", "links", "quote", or "widgets" when the first widget is neither.
	Quote string       `json:"quote,omitempty"` // Text to display in quote mode (max 200 chars).
	Links []TopbarLink `json:"links,omitempty"` // Quick-link buttons in links mode (max 8).
	// Widgets is the header's widgets in order (names from AppearanceWidgets),
	// written by the Customize page. Nil means an older save: Mode alone
	// decides.
	Widgets []string `json:"widgets,omitempty"`
}

// TopbarLink is a quick-link button displayed in the topbar center area.
type TopbarLink struct {
	Label string `json:"label"`              // Button text (max 30 chars).
	URL   string `json:"url"`                // Navigation URL.
	Icon  string `json:"icon,omitempty"`     // Optional FA icon class (e.g., "fa-user").
}

// ParseSettings parses the campaign's settings JSON into a CampaignSettings
// struct. Returns a zero-value struct if parsing fails or settings are empty.
func (c *Campaign) ParseSettings() CampaignSettings {
	var s CampaignSettings
	if c.Settings == "" || c.Settings == "{}" {
		return s
	}
	_ = json.Unmarshal([]byte(c.Settings), &s)
	return s
}

// Supported dashboard block types. Each maps to a Templ component that knows
// how to render the block with its config. Used by both campaign and category
// dashboard editors.
const (
	// Campaign dashboard blocks.
	BlockWelcomeBanner = "welcome_banner" // Campaign name + description hero.
	BlockQuickActions  = "quick_actions"  // All Pages / Members / Categories cards.
	BlockCategoryGrid  = "category_grid"  // Quick-nav grid of entity types.
	BlockRecentPages   = "recent_pages"   // Recently updated entities.
	BlockEntityList    = "entity_list"    // Filtered entity list by category.
	BlockTextBlock     = "text_block"     // Custom rich text / markdown.
	BlockPinnedPages     = "pinned_pages"     // Pinned entities grid.
	BlockCalendarPreview = "calendar_preview" // Upcoming calendar events.
	BlockTimelinePreview = "timeline_preview" // Timeline visualization preview.
	// "map_preview" is not a block type: a saved layout that still holds one
	// draws nothing for it.
	BlockRelationsGraph = "relations_graph" // Entity relations force-directed graph.
	BlockCalendarFull    = "calendar_full"    // Full interactive calendar grid view.
	BlockTimelineFull    = "timeline_full"    // Full timeline visualization with D3.
	BlockRelationsGraphFull = "relations_graph_full" // Large relations graph view.
	BlockMapFull         = "map_full"         // Full interactive map viewer with markers/drawings.
	BlockSessionTracker  = "session_tracker"  // Retired: a saved one draws the Coming up card.
	BlockActivityFeed    = "activity_feed"    // Recent campaign activity log.
	BlockSyncStatus      = "sync_status"      // Foundry VTT sync health/status.
	BlockComingUp        = "coming_up"        // Next game nights, what the viewer owes the table, next events.
	BlockStartHere       = "start_here"       // One page the owner picks, as the home's lead (entities plugin).
	BlockBrochure        = "brochure"         // One page the owner wrote for new players, as a small box that opens it folded out (entities plugin).
	BlockAtAGlance       = "at_a_glance"      // System, next game, last session, page count (internal/app).
	BlockParty           = "party"            // The claimed heroes: name, ancestry, class, level, player (entities plugin).
	BlockWhenWePlay      = "when_we_play"     // The times most of the table is free (sessions plugin).
	BlockWhenWeCouldPlay = "when_we_could_play" // Upcoming days: set nights and where the table tends to be free (sessions plugin).
	BlockNextGame        = "next_game"        // Days until the next set game night (sessions plugin).
	BlockTodayInWorld    = "today_in_world"   // The in-world date, weather, moons and next event (calendar plugin).
	BlockOpenQuests      = "open_quests"      // The open quests that most need attention (quests plugin).
	BlockWorldClocks     = "world_clocks"     // Trackers shown to everyone, drawn small (trackers plugin).
	BlockWhileAway       = "while_away"       // News the Director posted from a world turn (worldturn plugin).
	BlockWorkedOut       = "worked_out"       // Answers the Director showed players (mysteries plugin).
	BlockSinceLastHere   = "since_last_here"  // What changed since the member last pressed "Mark as seen" (assembled in internal/app).
	BlockWhereWePlay     = "where_we_play"    // The owner's Foundry address and voice channel, typed in the block's config.
	BlockHouseRules      = "house_rules"      // The rulebook's house chapters (systems).
	BlockLastTime        = "last_time"        // The latest session's recap, as its viewer may read it (sessions plugin).
	BlockGettingStarted  = "getting_started"  // A new player's steps, ticked as they are done (sessions plugin).
	BlockYourHero        = "your_hero"        // The viewer's own claimed hero, or a way to choose one (entities plugin).
	BlockTableAgreement  = "table_agreement"  // The owner's table agreement, typed into the block's config.
	BlockMakingAHero     = "making_a_hero"    // The owner's notes on making a hero, typed into the block's config.
	BlockRunBy           = "run_by"           // The owner and co-Directors by name (campaigns).
	BlockSetupSteps      = "setup_steps"      // The owner's "Getting your table ready" line, ticked from what exists (campaigns).

	// Category dashboard blocks.
	BlockCategoryHeader = "category_header" // Category name, icon, count, description.
	BlockEntityGrid     = "entity_grid"     // All entities in category as card grid.
	BlockSearchBar      = "search_bar"      // Search input for filtering within category.
)

// ValidBlockTypes is the set of supported dashboard block types. Used for
// validation when saving layouts (both campaign and category dashboards).
var ValidBlockTypes = map[string]bool{
	BlockWelcomeBanner:  true,
	BlockQuickActions:   true,
	BlockCategoryGrid:   true,
	BlockRecentPages:    true,
	BlockEntityList:     true,
	BlockTextBlock:      true,
	BlockPinnedPages:     true,
	BlockCalendarPreview: true,
	BlockTimelinePreview: true,
	BlockRelationsGraph:  true,
	BlockCalendarFull:    true,
	BlockTimelineFull:    true,
	BlockRelationsGraphFull: true,
	BlockMapFull:         true,
	BlockSessionTracker:  true,
	BlockActivityFeed:    true,
	BlockSyncStatus:      true,
	BlockComingUp:        true,
	BlockStartHere:       true,
	BlockBrochure:        true,
	BlockAtAGlance:       true,
	BlockParty:           true,
	BlockWhenWePlay:      true,
	BlockWhenWeCouldPlay: true,
	BlockNextGame:        true,
	BlockTodayInWorld:    true,
	BlockOpenQuests:      true,
	BlockWorldClocks:     true,
	BlockWhileAway:       true,
	BlockWorkedOut:       true,
	BlockSinceLastHere:   true,
	BlockWhereWePlay:     true,
	BlockHouseRules:      true,
	BlockLastTime:        true,
	BlockYourHero:        true,
	BlockTableAgreement:  true,
	BlockMakingAHero:     true,
	BlockRunBy:           true,
	BlockSetupSteps:      true,
	BlockGettingStarted:  true,
	BlockCategoryHeader:  true,
	BlockEntityGrid:     true,
	BlockSearchBar:      true,
}

// --- Cross-Plugin Interfaces ---

// UserFinder finds users for membership operations. Avoids importing the
// auth plugin's types directly. Implemented by UserFinderAdapter which
// wraps auth.UserRepository.
type UserFinder interface {
	FindUserByEmail(ctx context.Context, email string) (*MemberUser, error)
	FindUserByID(ctx context.Context, id string) (*MemberUser, error)
}

// MemberUser is the minimal user info needed for membership operations.
type MemberUser struct {
	ID          string
	Email       string
	DisplayName string
}

// MailService is the interface for sending email. Implemented by the SMTP
// plugin. Campaigns depends on this for ownership transfer emails. May be
// nil if SMTP is not configured.
type MailService interface {
	SendMail(ctx context.Context, to []string, subject, body string) error
	IsConfigured(ctx context.Context) bool
}

// EntityTypeSeeder seeds default entity types when a campaign is created.
// Implemented by the entities plugin's EntityService. Avoids importing the
// entities package directly.
type EntityTypeSeeder interface {
	SeedDefaults(ctx context.Context, campaignID string) error
	SeedGenre(ctx context.Context, campaignID string, genre string) error
}

// ContentTemplateSeeder seeds default content templates when a campaign is
// created. Implemented by the entities plugin's ContentTemplateService.
type ContentTemplateSeeder interface {
	SeedDefaults(ctx context.Context, campaignID string) error
}

// WorldbuildingPromptSeeder seeds default worldbuilding prompts when a campaign
// is created. Implemented by the entities plugin's WorldbuildingPromptService.
type WorldbuildingPromptSeeder interface {
	SeedDefaults(ctx context.Context, campaignID string) error
}

// CharacterListSeeder records which page types a new campaign lists as
// characters and NPCs. Implemented by the entities plugin's character list
// service, and run after the entity types exist.
type CharacterListSeeder interface {
	Seed(ctx context.Context, campaignID string) error
}

// LayoutPresetSeeder seeds default layout presets when a campaign is created.
// Implemented by the entities plugin's LayoutPresetService.
type LayoutPresetSeeder interface {
	SeedDefaults(ctx context.Context, campaignID string) error
}

// --- Request DTOs (bound from HTTP requests) ---

// CreateCampaignRequest holds the data submitted by the campaign creation form.
type CreateCampaignRequest struct {
	Name        string `json:"name" form:"name"`
	Description string `json:"description" form:"description"`
	Genre       string `json:"genre" form:"genre"`
}

// UpdateCampaignRequest holds the data submitted by the campaign edit form.
//
// Every field is a pointer: the Details tab posts only the description, so an
// absent name or is_public must keep what is stored rather than blank the name
// or flip a public campaign private.
type UpdateCampaignRequest struct {
	Name        *string `json:"name" form:"name"`
	Description *string `json:"description" form:"description"`
	IsPublic    *bool   `json:"is_public" form:"is_public"`
}

// UpdateCampaignDetailsInput is the owner's save of the details the desk
// changes where they stand: the name, the description, and whether people
// outside the campaign may read it. It is a partial update: a body naming one
// key leaves the others exactly as stored, and an explicit null description
// clears it.
type UpdateCampaignDetailsInput struct {
	Name        patch.Field[string] `json:"name"`
	Description patch.Field[string] `json:"description"`
	IsPublic    patch.Field[bool]   `json:"isPublic"`
}

// AddMemberRequest holds the data for adding a member to a campaign.
type AddMemberRequest struct {
	Email string `json:"email" form:"email"`
	Role  string `json:"role" form:"role"`
}

// UpdateRoleRequest holds the data for changing a member's role.
type UpdateRoleRequest struct {
	Role string `json:"role" form:"role"`
}

// TransferOwnershipRequest holds the data for initiating an ownership transfer.
type TransferOwnershipRequest struct {
	Email string `json:"email" form:"email"`
}

// UpdateSidebarConfigRequest holds the data for updating sidebar configuration.
// Pointer fields let the server distinguish "field absent from JSON" (nil →
// preserve stored value) from "field explicitly sent" (non-nil → replace
// stored value, even an explicitly-empty slice clears the field).
type UpdateSidebarConfigRequest struct {
	Items           *[]SidebarItem `json:"items"`
	HiddenEntityIDs *[]string      `json:"hidden_entity_ids"`
	HiddenNodeIDs   *[]string      `json:"hidden_node_ids"`
}

// --- Service Input DTOs ---

// CreateCampaignInput is the validated input for creating a campaign.
type CreateCampaignInput struct {
	Name        string
	Description string
	Genre       string // Optional genre preset for entity type seeding.
	// SkipEntityTypeSeed leaves the campaign with no default categories.
	// Import sets it when the file carries its own, which would otherwise
	// arrive as a second copy of every default ("Character", "Character 2").
	SkipEntityTypeSeed bool
	// SkipDefaultFeatures leaves every feature off. Import sets it: a
	// restored campaign carries its own switches, and the usual set would
	// turn on features the original had off.
	SkipDefaultFeatures bool
}

// UpdateCampaignInput is the validated input for updating a campaign.
// A nil field is absent and keeps the stored value; a pointer to the empty
// string clears the description.
type UpdateCampaignInput struct {
	Name        *string
	Description *string
	IsPublic    *bool
}

// ListOptions holds pagination parameters for list queries.
type ListOptions struct {
	Page    int
	PerPage int
}

// DefaultListOptions returns sensible defaults for pagination.
func DefaultListOptions() ListOptions {
	return ListOptions{Page: 1, PerPage: 24}
}

// Offset returns the SQL OFFSET value for the current page.
func (o ListOptions) Offset() int {
	if o.Page < 1 {
		o.Page = 1
	}
	return (o.Page - 1) * o.PerPage
}

// --- Campaign Groups ---

// CampaignGroup is a named collection of campaign members used for
// per-entity permission grants (e.g., "Party A can see this entity").
type CampaignGroup struct {
	ID          int        `json:"id"`
	CampaignID  string     `json:"campaign_id"`
	Name        string     `json:"name"`
	Description *string    `json:"description,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	Members     []GroupMemberInfo `json:"members,omitempty"`
}

// GroupMemberInfo is a campaign member's summary within a group.
type GroupMemberInfo struct {
	UserID      string  `json:"user_id"`
	DisplayName string  `json:"display_name"`
	Email       string  `json:"email"`
	Role        Role    `json:"role"`
	AvatarPath  *string `json:"avatar_path,omitempty"`
}

// slugPattern matches one or more non-alphanumeric characters for replacement.
var slugPattern = regexp.MustCompile(`[^a-z0-9]+`)

// Slugify creates a URL-safe slug from a name. Lowercase, replace
// non-alphanumeric characters with hyphens, trim leading/trailing hyphens.
func Slugify(name string) string {
	slug := strings.ToLower(strings.TrimSpace(name))
	slug = slugPattern.ReplaceAllString(slug, "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		slug = "campaign"
	}
	return slug
}

// WhereWeLink is a typed-in address as the block draws it: the text to show
// and, only when it is a safe web address, the link to open.
type WhereWeLink struct {
	Text string
	Href string
}

// maxWhereWePlayLen bounds an address typed into the block.
const maxWhereWePlayLen = 300

// WhereWePlayLink turns what the owner typed into the Foundry row. A bare
// host ("foundry.example.com") gets https; only http and https addresses
// become links, so a javascript: or data: address is shown as text and never
// opened. Over-long input is shown cut.
func WhereWePlayLink(raw string) WhereWeLink {
	text := strings.TrimSpace(raw)
	if len(text) > maxWhereWePlayLen {
		text = text[:maxWhereWePlayLen]
	}
	if text == "" || strings.ContainsAny(text, " \t\r\n") {
		return WhereWeLink{Text: text}
	}
	candidate := text
	if !strings.Contains(candidate, "://") {
		if strings.Contains(candidate, ":") && !strings.Contains(candidate, ".") && !strings.HasPrefix(candidate, "localhost") {
			// "javascript:alert(1)" and the like have a scheme but no host.
			return WhereWeLink{Text: text}
		}
		candidate = "https://" + candidate
	}
	u, err := url.Parse(candidate)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return WhereWeLink{Text: text}
	}
	return WhereWeLink{Text: text, Href: u.String()}
}

// firstTitle finds the first title block (row, column, block index), the place
// the home's preview line sits under. Tile rows hold no title.
func (l *DashboardLayout) firstTitle() ([3]int, bool) {
	for ri, row := range l.Rows {
		for ci, col := range row.Columns {
			for bi, b := range col.Blocks {
				if b.Type == "welcome_banner" {
					return [3]int{ri, ci, bi}, true
				}
			}
		}
	}
	return [3]int{}, false
}

// TableRules are house rules a table may play differently from the book.
// Each field's zero value is the book's rule, so an empty struct and nil
// mean the same thing.
type TableRules struct {
	// RideSameSize lets a mount carry a rider of its own size. The book's
	// rule, and the default, is that a mount must be bigger than its rider.
	RideSameSize bool `json:"ride_same_size,omitempty"`
}

// IsBook reports whether every rule is the book's; nil counts as the book.
func (r *TableRules) IsBook() bool {
	return r == nil || *r == TableRules{}
}
