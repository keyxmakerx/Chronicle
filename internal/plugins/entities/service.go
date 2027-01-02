package entities

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	gohtml "html"
	"log/slog"
	"net/http"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/editordoc"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/sanitize"
	"github.com/keyxmakerx/chronicle/internal/tilegrid"
)

// EntityService handles business logic for entity operations.
// It owns slug generation, privacy enforcement, and entity type seeding.
// Also implements the campaigns.EntityTypeSeeder interface.
type EntityService interface {
	// Entity CRUD
	Create(ctx context.Context, campaignID, userID string, input CreateEntityInput) (*Entity, error)
	Clone(ctx context.Context, campaignID, userID, sourceEntityID string) (*Entity, error)
	// EnsureShopGood returns the shop good page of that name (case-ignored)
	// in the campaign, making it in the given item type when there is none.
	// A good for sale to players is never left on a page hidden from them,
	// since the shop drops listings whose page a player cannot see.
	EnsureShopGood(ctx context.Context, campaignID, userID string, typeID int, name string, hiddenFromPlayers bool) (*Entity, error)
	// SetShopGood marks a page as a shop good or, with false, makes it a full page.
	SetShopGood(ctx context.Context, campaignID, entityID string, shopGood bool) error

	// ReconcileShopGoodVisibility hides a shop good page unless a public
	// listing sells it (publicListings > 0); other pages are untouched.
	ReconcileShopGoodVisibility(ctx context.Context, campaignID, entityID string, publicListings int) error
	GetByID(ctx context.Context, id string) (*Entity, error)
	GetBySlug(ctx context.Context, campaignID, slug string) (*Entity, error)
	// GetByNameSlug is the live page a name refers to, given Slugify(name):
	// the page holding that slug, else a page of that name whose slug took a
	// uniqueness suffix. Name lookups use it; URLs keep GetBySlug.
	GetByNameSlug(ctx context.Context, campaignID, nameSlug string) (*Entity, error)
	Update(ctx context.Context, entityID string, input UpdateEntityInput) (*Entity, error)
	UpdateEntry(ctx context.Context, entityID, entryJSON, entryHTML string) error
	// SaveEntry is the editor's save: with baseRev set it refuses to replace
	// text someone else saved since that revision, returning the conflict.
	SaveEntry(ctx context.Context, entityID, entryJSON, entryHTML string, baseRev *int) (int, *EntryConflict, error)
	// EntryRev is the page text's revision, for the editor to save against.
	EntryRev(ctx context.Context, entityID string) (int, error)
	UpdatePlayerNotes(ctx context.Context, entityID, notesJSON, notesHTML string) error
	UpdateFields(ctx context.Context, entityID string, fieldsData map[string]any) error
	MergeFields(ctx context.Context, entityID string, patch map[string]any) error
	// ApplyPlayEffects and UndoPlayEffects change a hero's sheet for a card,
	// planned against the fields as locked at write time (see play_effect.go).
	ApplyPlayEffects(ctx context.Context, campaignID, entityID string, effects []PlayEffect) ([]PlayEffectResult, error)
	UndoPlayEffects(ctx context.Context, campaignID, entityID string, done []PlayEffectResult) ([]PlayEffectResult, error)
	UpdateFieldOverrides(ctx context.Context, entityID string, overrides *FieldOverrides) error
	UpdateImage(ctx context.Context, entityID, imagePath string) error
	UpdateCoverImage(ctx context.Context, entityID, coverImagePath string) error
	// CheckImagePath refuses a picture path a page may not use: one outside
	// the media store or from another campaign. An empty path passes.
	CheckImagePath(ctx context.Context, entityID, imagePath string) error
	// Delete moves the page and its sub-pages to the Trash when page safety
	// is wired, and removes it for good otherwise.
	Delete(ctx context.Context, entityID string) error

	// Hierarchy
	GetChildren(ctx context.Context, entityID string, role int, userID string) ([]Entity, error)

	// Climates (field_climate.go). ClimateRegion is the page whose climate
	// covers a page and that climate; ClimatePlaces is every page holding a
	// climate of its own. Both read unfiltered, for the calendar's weather.
	ClimateRegion(ctx context.Context, e *Entity) (*Entity, string, error)
	ClimatePlaces(ctx context.Context, campaignID string) ([]PlaceClimate, error)
	// OwnTerrain is the terrain a page holds itself (field_terrain.go).
	OwnTerrain(ctx context.Context, e *Entity, director bool) string
	// SkiesOver is the page's own sky and those of the places it lies in,
	// nearest first.
	SkiesOver(ctx context.Context, e *Entity, director bool) ([]PlaceSky, error)
	GetAncestors(ctx context.Context, entityID string, role int, userID string) ([]Entity, error)
	ReorderEntity(ctx context.Context, campaignID, entityID string, parentID *string, parentNodeID *string, sortOrder int) error
	// ReorderEntityType densely re-sequences a sub-category type's position
	// among its parent's children. sortOrder is a desired 0-based index.
	ReorderEntityType(ctx context.Context, campaignID string, typeID int, sortOrder int) error
	// RestoreEntityTypePlacement sets a type's sort order, default flag and
	// on/off state as a campaign export recorded them.
	RestoreEntityTypePlacement(ctx context.Context, campaignID string, typeID, sortOrder int, isDefault, enabled bool) error

	// Backlinks — always campaign-scoped; mention ids alone are not.
	GetBacklinks(ctx context.Context, campaignID, entityID string, role int, userID string) ([]Entity, error)

	// Popup preview config
	UpdatePopupConfig(ctx context.Context, entityID string, config *PopupConfig) error

	// Listing and search
	List(ctx context.Context, campaignID string, typeID int, role int, userID string, opts ListOptions) ([]Entity, int, error)
	ListRecent(ctx context.Context, campaignID string, role int, userID string, limit int) ([]Entity, error)
	Search(ctx context.Context, campaignID, query string, typeID int, role int, userID string, opts ListOptions) ([]Entity, int, error)
	// SearchSnippets quotes the line of each page's reader-safe text that
	// holds the query's words; see search_snippet.go.
	SearchSnippets(ctx context.Context, campaignID, query string, ids []string, role int, userID string) map[string][]SnippetPart

	// Entity types
	GetEntityTypes(ctx context.Context, campaignID string) ([]EntityType, error)
	// PlacePageExtras places the page pieces drawn outside the layout into a campaign's entity types (see page_extras.go).
	PlacePageExtras(ctx context.Context, campaignID string, plans map[int]PageExtrasPlan) (int, error)
	// RepairSystemPanelsLayouts restores the default layout on types left with only the panels block (see page_extras.go).
	RepairSystemPanelsLayouts(ctx context.Context, campaignID string) (int, error)
	// PlaceSystemPanels adds only the Game System Panels block to the given
	// types (see page_extras.go).
	PlaceSystemPanels(ctx context.Context, campaignID string, typeIDs []int) (int, error)
	GetEntityTypeBySlug(ctx context.Context, campaignID, slug string) (*EntityType, error)
	GetEntityTypeByID(ctx context.Context, id int) (*EntityType, error)
	GetEntityTypesByPresetCategory(ctx context.Context, campaignID, category string) ([]EntityType, error)

	// EnsureAdventures makes the DM-only Adventures category if the campaign
	// has none, and returns it either way. created is false when it was
	// already there, so the call is safe to repeat.
	EnsureAdventures(ctx context.Context, campaignID string) (et *EntityType, created bool, err error)
	CountByType(ctx context.Context, campaignID string, role int, userID string) (map[int]int, error)

	// Per-entity permissions
	GetEntityPermissions(ctx context.Context, entityID string) ([]EntityPermission, error)
	SetEntityPermissions(ctx context.Context, entityID string, input SetPermissionsInput) error
	DropUserGrants(ctx context.Context, entityID string, userIDs []string) error
	CheckEntityAccess(ctx context.Context, entityID string, role int, userID string) (*EffectivePermission, error)
	// FilterViewableEntityIDs returns the subset of entityIDs (scoped to
	// campaignID) that a viewer with the given role + userID may view. Batched
	// building block for widgets that must hide private-entity nodes/targets.
	FilterViewableEntityIDs(ctx context.Context, campaignID string, entityIDs []string, role int, userID string) (map[string]bool, error)

	// KeptFromPlayers returns the pages whose layout keeps a kind of block
	// for the Director's team; see LayoutAudience.
	LayoutAudience
	// KeptPages lists a campaign's pages that keep a part from players.
	KeptPages(ctx context.Context, campaignID string) ([]KeptPage, error)
	// PageLayoutChosen announces that a page wears another layout.
	PageLayoutChosen(e *Entity)
	// HideUnviewableMentions turns each mention of a page the viewer can't
	// open into "a hidden page" in the given texts, in place, and reports how
	// many it replaced. On error every mention is hidden.
	HideUnviewableMentions(ctx context.Context, campaignID string, role int, userID string, texts ...*string) (int, error)
	CreateEntityType(ctx context.Context, campaignID string, input CreateEntityTypeInput) (*EntityType, error)
	// EnsurePlayerCharacterType idempotently premakes the campaign's claimable
	// "Player Character" type (with the dynamic character-surface layout). Called
	// when the Player Character Claiming addon is enabled.
	EnsurePlayerCharacterType(ctx context.Context, campaignID string) error
	// PlayerCharacterSetupSnapshot returns a read-only summary of the campaign's
	// player-character category state (generic vs system character types, entity
	// counts, sub-categories) for the player-character extension settings page.
	PlayerCharacterSetupSnapshot(ctx context.Context, campaignID string) (PCSetupSnapshot, error)
	// MergeDuplicatePlayerCharacterType reconciles the duplicate-category case
	// (a generic "Player Characters" alongside a system character type) on demand:
	// it moves the generic type's entities onto the system type and removes the
	// emptied generic. Owner-triggered from the settings page (replaces the old
	// silent boot migration). Idempotent; returns a human-readable conflict when
	// the campaign has more than one of either category.
	MergeDuplicatePlayerCharacterType(ctx context.Context, campaignID string) (MergeResult, error)
	UpdateEntityType(ctx context.Context, id int, input UpdateEntityTypeInput) (*EntityType, error)
	// ReconcileEntityTypeFields additively merges newly-declared schema fields
	// into an existing entity type. Used when a system package gains fields after
	// the type was first created: existing heroes' type picks up the new
	// fields without recreating it. Additive and idempotent — see the impl.
	ReconcileEntityTypeFields(ctx context.Context, typeID int, declared []FieldDefinition) (int, error)
	// AdoptDefaultCharacterType makes the campaign's seeded top-level
	// "Characters" type the home of a system's character sheet: it takes the
	// preset category and gains the declared fields (additively). Returns nil,
	// nil when there is nothing to adopt (no such type, or it already carries a
	// preset category), so the caller can fall back to creating a type.
	AdoptDefaultCharacterType(ctx context.Context, campaignID, category string, declared []FieldDefinition) (*EntityType, error)
	// ReconcileCharacterPresetHome moves the system character sheet off an
	// empty duplicate type onto "Characters" in every campaign, disabling (never
	// deleting) the duplicate. Idempotent; returns the number of campaigns changed.
	ReconcileCharacterPresetHome(ctx context.Context) (int, error)
	// CharacterHomeCandidate reports the system character type whose pages
	// could move into "Characters", or nil when there is none.
	CharacterHomeCandidate(ctx context.Context, campaignID string) (*CharacterHomeMove, error)
	// MoveCharacterPresetHome moves that type's pages into "Characters", gives
	// Characters the system's sheet and disables the emptied type. Owner-run.
	MoveCharacterPresetHome(ctx context.Context, campaignID string) (CharacterHomeMove, error)
	DeleteEntityType(ctx context.Context, id int) error
	// MergeEntityType moves every page of fromID (Trash included), its
	// sidebar folders and saved filters into toID, then deletes fromID. See
	// category_merge.go for the rules it keeps.
	MergeEntityType(ctx context.Context, campaignID string, fromID, toID int) (int, error)
	// ApplyCustomizeCategories applies the Customize page's category changes
	// (create, edit, delete) through the methods above, stopping at the first
	// failure and reporting what was done. See customize_categories.go.
	ApplyCustomizeCategories(ctx context.Context, campaignID string, in CustomizeCategoriesPatch) (CustomizeCategoriesResult, error)
	// CustomizeCategories lists the campaign's types with their effective
	// claimable flag and live and trashed page counts.
	CustomizeCategories(ctx context.Context, campaignID string) ([]CustomizeCategoryInfo, error)
	UpdateEntityTypeLayout(ctx context.Context, id int, layout EntityTypeLayout) error
	// AppendBlockToCategoryLayout puts a block at the end of a category's page
	// layouts unless they already hold it; added is false when none needed it.
	AppendBlockToCategoryLayout(ctx context.Context, campaignID string, typeID int, blockType string) (added bool, err error)
	// BlockPlacementOptions lists the categories a block can be put on, the
	// one it is made for first.
	BlockPlacementOptions(ctx context.Context, campaignID, blockType string) ([]PlacementOption, error)
	UpdateEntityTypeColor(ctx context.Context, id int, color string) error
	UpdateEntityTypeDashboard(ctx context.Context, id int, description *string, pinnedIDs []string) error

	// Category dashboard layout
	GetCategoryDashboardLayout(ctx context.Context, id int) (*string, error)
	UpdateCategoryDashboardLayout(ctx context.Context, id int, layoutJSON string) error
	// CheckCategoryDashboardLayout runs the rules a saved category home
	// meets, without saving.
	CheckCategoryDashboardLayout(ctx context.Context, id int, layout campaigns.DashboardLayout) error
	ResetCategoryDashboardLayout(ctx context.Context, id int) error

	// Auto-linking — returns lightweight name entries for all visible entities.
	ListEntityNames(ctx context.Context, campaignID string, role int, userID string) ([]EntityNameEntry, error)

	// Entity aliases — alternative names for auto-linking, search, and mentions.
	GetAliases(ctx context.Context, entityID string) ([]EntityAlias, error)
	SetAliases(ctx context.Context, entityID string, aliases []string) error

	// Backlinks with context snippets — always campaign-scoped. canSeeGM
	// gates whether the snippet is built from the linking page's raw HTML or
	// its GM-secret-stripped form (the owner and Co-DMs see it, as in
	// GetEntry/GetFieldsAPI).
	GetBacklinksWithSnippets(ctx context.Context, campaignID, entityID string, role int, userID string, canSeeGM bool) ([]BacklinkEntry, error)

	// PagesLinkingNote returns the pages of a campaign whose entry links the
	// note noteID and that the viewer may see. A viewer who does not see
	// inline secrets (seesSecrets false) does not get a page whose only link
	// to the note sits inside one.
	PagesLinkingNote(ctx context.Context, campaignID, noteID string, role int, userID string, seesSecrets bool) ([]Entity, error)

	// PagesLinkingHref returns the pages of a campaign whose entry links one
	// of hrefs (an anchor's exact href) and that the viewer may see, by name,
	// at most limit; more reports that further pages matched. A viewer who
	// does not see inline secrets (seesSecrets false) does not get a page
	// whose only link sits inside one. The pages carry their body, so a
	// caller passes on names only.
	PagesLinkingHref(ctx context.Context, campaignID string, hrefs []string, role int, userID string, seesSecrets bool, limit int) (pages []Entity, more bool, err error)

	// GetMentionGraph returns the @mention links across a campaign that the
	// viewer may know of, with the pages at their ends, for the relations
	// graph. A viewer who does not see inline secrets (seesSecrets false) gets
	// no link that exists only inside one. A link to a page hidden from the
	// viewer, in the trash or of another campaign is left out.
	GetMentionGraph(ctx context.Context, campaignID string, role int, userID string, seesSecrets bool) (*MentionGraph, error)

	// TogglePrivate flips an entity's is_private flag and returns the new state.
	// Callers MUST have already verified the entity belongs to the acting
	// campaign. Prefer TogglePrivateInCampaign
	// from surfaces that only hold a URL-supplied entity id.
	TogglePrivate(ctx context.Context, entityID string) (newPrivate bool, err error)

	// TogglePrivateInCampaign flips is_private only when the entity belongs to
	// campaignID, returning NotFound otherwise. The campaign-scoped guard for
	// callers that receive an entity id straight from the URL (the NPC reveal
	// toggle).
	TogglePrivateInCampaign(ctx context.Context, entityID, campaignID string) (newPrivate bool, err error)

	// SetPrivateInCampaign sets is_private to the given value only when the
	// entity belongs to campaignID (NotFound otherwise). Unlike the toggle it
	// is idempotent, so a repeated request can never flip the flag back.
	SetPrivateInCampaign(ctx context.Context, entityID, campaignID string, private bool) error

	// ListByOwner returns entities in a campaign owned by the given user,
	// ordered most-recently-updated first. Powers the Yours band
	// on the Characters page. No visibility filter:
	// owning the entity implies the player can see it.
	ListByOwner(ctx context.Context, campaignID, ownerUserID string) ([]Entity, error)

	// ListClaimed returns every claimed entity in a campaign (the whole party),
	// visibility-filtered for the viewer. Powers the "party" band of the
	// Characters page at GET /campaigns/:id/characters.
	ListClaimed(ctx context.Context, campaignID string, role int, userID string) ([]Entity, error)

	// ClaimEntity assigns the calling user as owner of an entity. Idempotent
	// when the caller already owns it; returns 409 Conflict when claimed by
	// a different user (the user must ask the GM to reassign). Refuses to
	// claim non-character entities — only entity_types whose preset_category
	// is "character" or whose slug ends in "-character" are claimable.
	ClaimEntity(ctx context.Context, entityID, userID string) (*Entity, error)

	// AssignOwner sets or clears entity ownership. Used by Owner/Scribe
	// to reassign characters between players. Pass ownerUserID = nil to
	// unclaim. Cross-campaign membership is the caller's (handler's)
	// responsibility — the service trusts upstream campaign auth.
	AssignOwner(ctx context.Context, entityID string, ownerUserID *string) (*Entity, error)

	// SetPlayable marks or unmarks a character as playable, which puts it on
	// (or takes it off) the Characters page's Players list unless it
	// is owned. The entity must belong to campaignID. Marking needs a claimable
	// type; unmarking is always allowed.
	SetPlayable(ctx context.Context, campaignID, entityID string, playable bool) (*Entity, error)

	// ListRoster returns the entities of typeIDs on the Players list
	// (playable or owned), visibility-filtered for the viewer.
	ListRoster(ctx context.Context, campaignID string, typeIDs []int, role int, userID string) ([]Entity, error)

	// SearchRoster returns the characters of typeIDs the Players finder offers,
	// free-to-pick first, then by name.
	SearchRoster(ctx context.Context, campaignID string, typeIDs []int, f RosterSearch, role int, userID string) ([]Entity, error)

	// AssignMap sets or clears the entity's map_id (the per-entity Map
	// Editor block reads from this). Pass mapID = nil to unassign.
	// Verifies the map exists in the entity's own campaign before
	// writing — closes the cross-campaign IDOR the FK alone wouldn't.
	AssignMap(ctx context.Context, entityID string, mapID *string) (*Entity, error)

	// SetSidebarNodeRepo wires the folder lookup ReorderEntity uses to refuse
	// a folder from another campaign. Without it a move into any folder is
	// refused.
	SetSidebarNodeRepo(r SidebarNodeRepository)
	// SetMapVerifier wires the cross-campaign existence check used by
	// AssignMap. Production startup wires an adapter over maps.MapsService.
	SetMapVerifier(v MapCampaignVerifier)

	// SetMediaVerifier wires the cross-campaign existence check used by
	// UpdateImage/UpdateCoverImage. Production startup wires an adapter
	// over media.MediaService.
	SetMediaVerifier(v MediaCampaignVerifier)

	// SetAddonChecker wires the per-campaign addon enablement check used to
	// gate player-character sub-type creation. Production startup wires the
	// addons service; when unset the gate fails open (used by tests).
	SetAddonChecker(checker AddonChecker)

	// SetPageSafety wires page history, the Trash and the save-clash check.
	// Unset (tests), Delete removes pages for good and nothing is versioned.
	SetPageSafety(repo PageSafetyRepository)

	// HealAutoPluralizedTypes corrects entity_types rows whose
	// name_plural was double-s'd by the legacy auto-pluralize default.
	// Returns the count of healed rows. Idempotent; safe to call on
	// every boot.
	HealAutoPluralizedTypes(ctx context.Context) (int, error)

	// SyncFieldGMFlags re-stamps the GMOnly flag on stored entity-type field
	// definitions from a caller-supplied (preset-category → field-key →
	// gm_only) map, so a system manifest that newly marks a field gm_only
	// propagates onto already-created types.
	// System-agnostic: the app layer builds the map from installed manifests;
	// core just applies it. Touches only the fields column (never layout), so
	// it can't race the layout backfills. Idempotent; safe at boot and after
	// package install. Returns the count of types updated.
	SyncFieldGMFlags(ctx context.Context, gmByCategory map[string]map[string]bool) (int, error)

	// SyncFieldOwnerOnlyFlags is SyncFieldGMFlags's counterpart for
	// FieldDefinition.OwnerOnly — same map shape, same idempotent per-type
	// walk, different flag.
	SyncFieldOwnerOnlyFlags(ctx context.Context, ownerOnlyByCategory map[string]map[string]bool) (int, error)

	// SyncFieldPlay re-stamps FieldDefinition.Play on stored entity types
	// from a (preset-category → field-key → play block) map; a nil block
	// clears. Same idempotent, fields-column-only contract as the flag syncs.
	SyncFieldPlay(ctx context.Context, playByCategory map[string]map[string]*FieldPlay) (int, error)
	// SyncFieldChecks re-stamps the value checks (min, max, JSON list) a system
	// declares onto stored entity types, the same way SyncFieldPlay does.
	SyncFieldChecks(ctx context.Context, checksByCategory map[string]map[string]FieldChecks) (int, error)

	// BulkUpdateType changes the entity type for multiple entities at once.
	// Returns the count of successfully updated entities. Validates that the
	// target type belongs to the campaign and each entity is campaign-scoped.
	BulkUpdateType(ctx context.Context, campaignID string, entityIDs []string, typeID int) (int, error)

	// Seeder (satisfies campaigns.EntityTypeSeeder interface).
	SeedDefaults(ctx context.Context, campaignID string) error
	SeedGenre(ctx context.Context, campaignID string, genre string) error

	// Wiring.
	SetEventPublisher(pub EntityEventPublisher)
	SetBlockRegistry(reg *BlockRegistry)
	SetSidebarAutoAdder(adder SidebarAutoAdder)
	SetFieldChangeObserver(obs FieldChangeObserver)

	// Companions are pages tied to a hero; see companions.go. The store is
	// wired only while its schema is healthy.
	SetCompanionStore(store CompanionStore)
	// SetCompanionFollow wires the game system's companion-follows-hero
	// rules; see companion_follow.go.
	SetCompanionFollow(src CompanionFollowSource)
	CompanionService
	SetHookDispatcher(d EntityHookDispatcher)
}

// FieldChangeObserver is told after an entity's custom fields were written.
// It lets another plugin react to field writes (for example to keep a history)
// without the entities plugin knowing it exists.
type FieldChangeObserver interface {
	// FieldsChanged receives the entity as stored after the write, the fields
	// as they were before it and the fields now. A returned error is logged by
	// the caller and never fails the write that already succeeded.
	FieldsChanged(ctx context.Context, e *Entity, oldFields, newFields map[string]any) error
}

// PageChangeObserver is told after a page's title or text was saved and
// after a page went to the Trash. The field change observer may also
// implement it; nothing else is needed to wire it. userID is the person
// whose request made the change, "" when none applies. Errors are logged
// and never fail the change.
type PageChangeObserver interface {
	TextChanged(ctx context.Context, before, after *Entity, userID string) error
	PageTrashed(ctx context.Context, e *Entity, userID string) error
}

// EntityEventPublisher emits domain events when entities or entity types change.
// Implemented by the WebSocket EventBus adapter in routes.go.
type EntityEventPublisher interface {
	PublishEntityEvent(eventType, campaignID, entityID string, entity *Entity)
	PublishEntityTypeEvent(eventType, campaignID string, entityType *EntityType)
}

// NoopEntityEventPublisher is a no-op implementation for tests.
type NoopEntityEventPublisher struct{}

func (NoopEntityEventPublisher) PublishEntityEvent(string, string, string, *Entity) {}
func (NoopEntityEventPublisher) PublishEntityTypeEvent(string, string, *EntityType) {}

// SidebarAutoAdder auto-adds new entity types to the campaign's sidebar config.
// Implemented by a campaigns-backed adapter in routes.go. Prevents the
// "I created a sub-type and it doesn't appear" problem.
type SidebarAutoAdder interface {
	AddEntityTypeToSidebar(ctx context.Context, campaignID string, typeID int) error
}

// NoopSidebarAutoAdder is a no-op implementation for tests.
type NoopSidebarAutoAdder struct{}

func (NoopSidebarAutoAdder) AddEntityTypeToSidebar(context.Context, string, int) error { return nil }

// MapCampaignVerifier confirms a map exists and belongs to a given
// campaign. Implemented by an adapter over maps.MapsService — kept as
// a minimal interface here so the entities package doesn't import the
// maps plugin (which would create a cycle: maps → entities for blocks,
// entities → maps for the verifier).
//
// Used by AssignMap to enforce same-campaign integrity *before* the
// FK constraint kicks in. The FK alone would catch "map doesn't exist"
// but not "map exists in a different campaign" — that would silently
// succeed and leak cross-campaign data.
type MapCampaignVerifier interface {
	MapExistsInCampaign(ctx context.Context, mapID, campaignID string) (bool, error)
}

// noopMapVerifier is the default — when no verifier is wired, AssignMap
// rejects all non-nil map IDs to be safe. Production startup wires a
// real verifier; tests can either wire a stub or test the unset path.
type noopMapVerifier struct{}

func (noopMapVerifier) MapExistsInCampaign(context.Context, string, string) (bool, error) {
	return false, nil
}

// MediaCampaignVerifier confirms a media file exists and belongs to a
// given campaign. Implemented by an adapter over media.MediaService —
// kept as a minimal interface here so the entities package doesn't
// import the media plugin (same cycle-avoidance reasoning as
// MapCampaignVerifier).
//
// Used by UpdateImage/UpdateCoverImage to enforce same-campaign
// integrity before storing a media ID on the entity: without it, any
// Scribe or Owner who learns a media UUID from another campaign could
// bind it as their own entity's image, and the show page would then
// mint a valid signed URL for a file they were never authorized to see.
type MediaCampaignVerifier interface {
	MediaExistsInCampaign(ctx context.Context, mediaID, campaignID string) (bool, error)
}

// noopMediaVerifier is the default — when no verifier is wired,
// UpdateImage/UpdateCoverImage reject all non-empty media IDs to be
// safe. Production startup wires a real verifier; tests can either
// wire a stub or test the unset path.
type noopMediaVerifier struct{}

func (noopMediaVerifier) MediaExistsInCampaign(context.Context, string, string) (bool, error) {
	return false, nil
}

// entityService implements EntityService.
type entityService struct {
	entities      EntityRepository
	types         EntityTypeRepository
	permissions   EntityPermissionRepository
	events        EntityEventPublisher
	sidebarAdder  SidebarAutoAdder
	blockRegistry *BlockRegistry
	mapVerifier   MapCampaignVerifier
	mediaVerifier MediaCampaignVerifier
	addonChecker  AddonChecker
	safety        PageSafetyRepository // nil: no history, no Trash (tests)
	placeGuard    PlaceGuard           // nil: no extra listings (tests)
	fieldObserver FieldChangeObserver
	fieldWords    FieldWords            // nil: rule fields are not checked against rules
	fieldCalendar FieldCalendar         // nil: date fields are checked for form only
	fieldClimate  FieldClimate          // nil: climate fields are not checked against the calendar's list
	tokenStates   TokenStates           // nil: a token never follows a state
	pageLayouts   PageLayoutService     // nil: each category has only its main layout
	hooks         EntityHookDispatcher  // nil: extension plugins are not told
	nodes         SidebarNodeRepository // nil: a move into any folder is refused
	companions    CompanionStore        // nil: no page is a companion
	follow        CompanionFollowSource // nil: no companion follows its hero
	npcTypes      NPCTypeLister         // nil: no category is on an NPC list
}

// NewEntityService creates a new entity service with the given dependencies.
func NewEntityService(entities EntityRepository, types EntityTypeRepository, permissions EntityPermissionRepository) EntityService {
	return &entityService{
		entities:      entities,
		types:         types,
		permissions:   permissions,
		events:        NoopEntityEventPublisher{},
		sidebarAdder:  NoopSidebarAutoAdder{},
		mapVerifier:   noopMapVerifier{},
		mediaVerifier: noopMediaVerifier{},
	}
}

// SetSidebarNodeRepo wires the folder lookup used by ReorderEntity. Call from
// startup once the sidebar node repository exists.
func (s *entityService) SetSidebarNodeRepo(r SidebarNodeRepository) {
	s.nodes = r
}

// folderInCampaign refuses a folder that is not in campaignID. The entity
// being moved is scoped to the campaign by its own write, but the folder it
// moves into is the caller's id, so the check lives here and does not depend
// on which handler called. An unreadable folder store refuses rather than
// allows.
func (s *entityService) folderInCampaign(ctx context.Context, campaignID string, nodeID *string) error {
	if nodeID == nil || *nodeID == "" {
		return nil
	}
	if s.nodes == nil {
		return apperror.NewNotFound("sidebar node not found")
	}
	node, err := s.nodes.FindByID(ctx, *nodeID)
	if err != nil {
		return err
	}
	if node.CampaignID != campaignID {
		return apperror.NewNotFound("sidebar node not found")
	}
	return nil
}

// folderHoldsCategory refuses a folder of another category, which would
// file the page somewhere its own sidebar tree never draws it. A
// sub-category's pages sit in its parent's tree, so the parent's folders
// hold them too; SetEntityFolder applies the same rule. The folder's
// campaign is checked separately by folderInCampaign.
func (s *entityService) folderHoldsCategory(ctx context.Context, nodeID *string, entityTypeID int) error {
	if nodeID == nil || *nodeID == "" || s.nodes == nil {
		return nil
	}
	node, err := s.nodes.FindByID(ctx, *nodeID)
	if err != nil {
		return err
	}
	if node.EntityTypeID == entityTypeID {
		return nil
	}
	et, err := s.types.FindByID(ctx, entityTypeID)
	if err != nil || et.ParentTypeID == nil || *et.ParentTypeID != node.EntityTypeID {
		return apperror.NewBadRequest("that folder belongs to a different category")
	}
	return nil
}

// SetMapVerifier wires the map-existence + same-campaign check used by
// AssignMap. Call from startup after the maps service is constructed.
func (s *entityService) SetMapVerifier(v MapCampaignVerifier) {
	if v == nil {
		s.mapVerifier = noopMapVerifier{}
		return
	}
	s.mapVerifier = v
}

// SetMediaVerifier wires the media-existence + same-campaign check used by
// UpdateImage/UpdateCoverImage. Call from startup after the media service
// is constructed.
func (s *entityService) SetMediaVerifier(v MediaCampaignVerifier) {
	if v == nil {
		s.mediaVerifier = noopMediaVerifier{}
		return
	}
	s.mediaVerifier = v
}

// SetAddonChecker wires the per-campaign addon enablement check. Call from
// startup with the addons service. When unset (tests), isAddonEnabled fails
// open so the player-character gate never blocks unrelated callers.
func (s *entityService) SetAddonChecker(checker AddonChecker) {
	s.addonChecker = checker
}

// isAddonEnabled reports whether an addon is enabled for the campaign.
// Fails open (returns true) when the checker is not wired or the lookup
// errors — matching the fail-open convention used by the handler's
// isAddonEnabled and the RequireAddon middleware, so a transient addon
// lookup failure never hard-blocks entity-type creation.
func (s *entityService) isAddonEnabled(ctx context.Context, campaignID, slug string) bool {
	if s.addonChecker == nil {
		return true
	}
	enabled, err := s.addonChecker.IsEnabledForCampaign(ctx, campaignID, slug)
	return err != nil || enabled
}

// SetEventPublisher sets the event publisher for real-time sync.
func (s *entityService) SetEventPublisher(pub EntityEventPublisher) {
	s.events = pub
}

// SetFieldChangeObserver wires the observer told after field writes. Optional;
// without one, writes behave exactly as before.
func (s *entityService) SetFieldChangeObserver(obs FieldChangeObserver) {
	s.fieldObserver = obs
}

// notifyFieldsChanged tells the observer about a completed field write. The
// write has already happened, so a failing observer is logged, not returned.
func (s *entityService) notifyFieldsChanged(ctx context.Context, e *Entity, oldFields, newFields map[string]any) {
	if s.fieldObserver == nil || e == nil {
		return
	}
	if err := s.fieldObserver.FieldsChanged(ctx, e, oldFields, newFields); err != nil {
		slog.Warn("entity field observer failed",
			slog.String("entity_id", e.ID), slog.Any("error", err))
	}
}

// notifyTextChanged tells the observer, when it wants to know, that a
// page's title or text was saved.
func (s *entityService) notifyTextChanged(ctx context.Context, before, after *Entity) {
	po, ok := s.fieldObserver.(PageChangeObserver)
	if !ok || before == nil || after == nil {
		return
	}
	if err := po.TextChanged(ctx, before, after, actorFrom(ctx)); err != nil {
		slog.Warn("page observer failed", slog.String("entity_id", after.ID), slog.Any("error", err))
	}
}

// cloneFields copies a fields map so a later in-place edit of the entity
// cannot change what the observer is shown as "before".
func cloneFields(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// SetBlockRegistry sets the block registry for layout validation.
// Called after all plugins have registered their block types.
func (s *entityService) SetBlockRegistry(reg *BlockRegistry) {
	s.blockRegistry = reg
}

// SetSidebarAutoAdder sets the callback that auto-adds new entity types to the
// campaign's sidebar config so they appear immediately after creation.
func (s *entityService) SetSidebarAutoAdder(adder SidebarAutoAdder) {
	s.sidebarAdder = adder
}

// --- Entity CRUD ---

// Create creates a new entity in a campaign.
func (s *entityService) Create(ctx context.Context, campaignID, userID string, input CreateEntityInput) (*Entity, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return nil, apperror.NewBadRequest("entity name is required")
	}
	if len(name) > 200 {
		return nil, apperror.NewBadRequest("entity name must be at most 200 characters")
	}

	// Verify the entity type exists and belongs to this campaign.
	et, err := s.types.FindByID(ctx, input.EntityTypeID)
	if err != nil {
		return nil, apperror.NewBadRequest("invalid entity type")
	}
	if et.CampaignID != campaignID {
		return nil, apperror.NewBadRequest("entity type does not belong to this campaign")
	}

	// Generate a unique slug scoped to the campaign.
	slug, err := s.generateSlug(ctx, campaignID, name)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("generating slug: %w", err))
	}

	now := time.Now().UTC()
	typeLabel := strings.TrimSpace(input.TypeLabel)
	var typeLabelPtr *string
	if typeLabel != "" {
		typeLabelPtr = &typeLabel
	}

	// Validate parent if specified.
	var parentIDPtr *string
	if pid := strings.TrimSpace(input.ParentID); pid != "" {
		parent, err := s.entities.FindByID(ctx, pid)
		if err != nil {
			return nil, apperror.NewBadRequest("parent entity not found")
		}
		if parent.CampaignID != campaignID {
			return nil, apperror.NewBadRequest("parent entity does not belong to this campaign")
		}
		parentIDPtr = &pid
	}

	fieldsData := input.FieldsData
	if fieldsData == nil {
		fieldsData = make(map[string]any)
	}

	// Owner trim: empty-string and whitespace-only values are treated as
	// unclaimed. Cross-campaign membership validation lives at the call
	// site (sync API handler today) — the service trusts the caller has
	// confirmed the user belongs to this campaign. Service-side double-
	// check would be duplicate work since every code path that reaches
	// here has already done a campaign auth check.
	var ownerUserIDPtr *string
	if input.OwnerUserID != nil {
		if owner := strings.TrimSpace(*input.OwnerUserID); owner != "" {
			ownerUserIDPtr = &owner
		}
	}

	entity := &Entity{
		ID:           generateUUID(),
		CampaignID:   campaignID,
		EntityTypeID: input.EntityTypeID,
		Name:         name,
		Slug:         slug,
		ParentID:     parentIDPtr,
		TypeLabel:    typeLabelPtr,
		IsPrivate:    resolveNewPageHidden(et, input),
		IsTemplate:   false,
		ShopGood:     input.ShopGood,
		FieldsData:   fieldsData,
		CreatedBy:    userID,
		OwnerUserID:  ownerUserIDPtr,
		Playable:     input.Playable,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.checkLinkValues(ctx, entity, nil, fieldsData); err != nil {
		return nil, err
	}
	if err := s.checkTokenFields(ctx, entity, nil, fieldsData); err != nil {
		return nil, err
	}
	entity.searchFields = searchableFields(fieldsData, et.Fields, nil)

	if err := s.entities.Create(ctx, entity); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("creating entity: %w", err))
	}

	slog.Info("entity created",
		slog.String("entity_id", entity.ID),
		slog.String("campaign_id", campaignID),
		slog.String("type", et.Slug),
		slog.String("name", name),
	)

	// History and the live event wait for the commit when the page is made
	// inside a larger transaction (Fill the shelves), so a rolled-back batch
	// leaves no trace of the page.
	database.AfterCommit(ctx, func() {
		s.recordVersion(WithActor(ctx, userID), nil, entity, VersionCreated)
		s.publishEntity(ctx, "created", campaignID, entity.ID, entity)
	})
	return entity, nil
}

// resolveNewPageHidden is the one rule for how a new page starts. A decision
// someone made (PrivacyChosen) stands, hidden or not. Otherwise the category
// decides: the owner's setting, else hidden. A caller that means "hidden"
// must say it with PrivacyChosen, because an unchosen IsPrivate is ignored.
func resolveNewPageHidden(et *EntityType, in CreateEntityInput) bool {
	if in.PrivacyChosen {
		return in.IsPrivate
	}
	return et.NewPagesHidden()
}

// Clone creates a copy of an existing entity. Copies name (with " (Copy)" suffix),
// entry, image, parent, privacy, fields, field overrides, popup config, and tags.
// Does NOT copy relations (they reference other entities and shouldn't be duplicated).
func (s *entityService) Clone(ctx context.Context, campaignID, userID, sourceEntityID string) (*Entity, error) {
	source, err := s.entities.FindByID(ctx, sourceEntityID)
	if err != nil {
		return nil, apperror.NewNotFound("source entity not found")
	}
	if source.CampaignID != campaignID {
		return nil, apperror.NewNotFound("source entity not found")
	}

	// Generate name and unique slug for the clone.
	cloneName := source.Name + " (Copy)"
	if len(cloneName) > 200 {
		cloneName = cloneName[:200]
	}
	slug, err := s.generateSlug(ctx, campaignID, cloneName)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("generating slug for clone: %w", err))
	}

	now := time.Now().UTC()
	fieldsData := source.FieldsData
	if fieldsData == nil {
		fieldsData = make(map[string]any)
	}

	clone := &Entity{
		ID:             generateUUID(),
		CampaignID:     campaignID,
		EntityTypeID:   source.EntityTypeID,
		Name:           cloneName,
		Slug:           slug,
		Entry:          source.Entry,
		EntryHTML:      source.EntryHTML,
		ImagePath:      source.ImagePath,
		ParentID:       source.ParentID,
		TypeLabel:      source.TypeLabel,
		IsPrivate:      source.IsPrivate || source.Visibility == VisibilityCustom,
		IsTemplate:     source.IsTemplate,
		ShopGood:       source.ShopGood,
		FieldsData:     fieldsData,
		FieldOverrides: source.FieldOverrides,
		PopupConfig:    source.PopupConfig,
		CreatedBy:      userID,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	clone.searchFields = s.searchFieldsOf(ctx, clone.EntityTypeID, clone.FieldOverrides, fieldsData)
	if err := s.entities.Create(ctx, clone); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("creating cloned entity: %w", err))
	}

	// A copy of a page shared with chosen people is shared with the same
	// people. It is made private above, so a failed copy of the grants leaves
	// it hidden rather than open to every player.
	// A hidden page that was shared keeps its people for when it is shown, and
	// so does its copy.
	if held := s.heldShared(ctx, source); held || source.Visibility == VisibilityCustom {
		if err := s.copyCustomVisibility(ctx, sourceEntityID, clone.ID, held); err != nil {
			slog.Warn("clone of a custom-visibility page left private; its grants could not be copied",
				slog.String("source", sourceEntityID), slog.String("clone", clone.ID), slog.Any("error", err))
		} else if !held {
			clone.Visibility = VisibilityCustom
		}
	}

	// Copy tags from source to clone.
	if err := s.entities.CopyEntityTags(ctx, sourceEntityID, clone.ID); err != nil {
		slog.Warn("failed to copy tags during clone", slog.String("source", sourceEntityID), slog.String("clone", clone.ID), slog.Any("error", err))
	}

	slog.Info("entity cloned",
		slog.String("source_id", sourceEntityID),
		slog.String("clone_id", clone.ID),
		slog.String("campaign_id", campaignID),
		slog.String("name", cloneName),
	)

	return clone, nil
}

// heldShared reports whether a hidden page still holds the people it was
// shared with. A failed read counts as yes: the copy then stays private.
func (s *entityService) heldShared(ctx context.Context, e *Entity) bool {
	if s.permissions == nil || !e.HiddenFromPlayers() {
		return false
	}
	perms, err := s.permissions.ListByEntity(ctx, e.ID)
	return err != nil || len(perms) > 0
}

// copyCustomVisibility gives the clone the source page's grants, and custom
// visibility unless the source is hidden and only holds them.
func (s *entityService) copyCustomVisibility(ctx context.Context, sourceID, cloneID string, held bool) error {
	if s.permissions == nil {
		return fmt.Errorf("permission store not configured")
	}
	perms, err := s.permissions.ListByEntity(ctx, sourceID)
	if err != nil {
		return err
	}
	grants := make([]PermissionGrant, 0, len(perms))
	for _, p := range perms {
		grants = append(grants, PermissionGrant{SubjectType: p.SubjectType, SubjectID: p.SubjectID, Permission: p.Permission})
	}
	if err := s.permissions.SetPermissions(ctx, cloneID, grants); err != nil {
		return err
	}
	if held {
		return s.permissions.HideShared(ctx, cloneID)
	}
	return s.permissions.UpdateVisibility(ctx, cloneID, VisibilityCustom)
}

// GetByID retrieves an entity by ID.
func (s *entityService) GetByID(ctx context.Context, id string) (*Entity, error) {
	return s.entities.FindByID(ctx, id)
}

// GetBySlug retrieves an entity by campaign ID and slug.
func (s *entityService) GetBySlug(ctx context.Context, campaignID, slug string) (*Entity, error) {
	return s.entities.FindBySlug(ctx, campaignID, slug)
}

// GetByNameSlug finds a page by its name's slug. A page's slug is its name's
// slug unless another row held that slug when the page was made or renamed,
// most often a page in the trash: then it got "-2" or a hex tail, and an
// exact slug lookup misses it. The oldest such page whose own name gives
// nameSlug wins, so "Rope 2" (slug rope-2) never answers for "Rope".
func (s *entityService) GetByNameSlug(ctx context.Context, campaignID, nameSlug string) (*Entity, error) {
	e, err := s.entities.FindBySlug(ctx, campaignID, nameSlug)
	if err == nil || apperror.SafeCode(err) != http.StatusNotFound {
		return e, err
	}
	candidates, lerr := s.entities.ListSuffixedSlugs(ctx, campaignID, nameSlug)
	if lerr != nil {
		return nil, lerr
	}
	for i := range candidates {
		c := &candidates[i]
		if Slugify(c.Name) == nameSlug && uniqueSuffixPattern.MatchString(c.Slug[len(nameSlug):]) {
			return c, nil
		}
	}
	return nil, err
}

// Update modifies an existing entity's name, type_label, privacy, entry, and fields.
// If ExpectedUpdatedAt is set, the update is rejected with 409 Conflict if the
// entity has been modified since that timestamp (optimistic concurrency control).
func (s *entityService) Update(ctx context.Context, entityID string, input UpdateEntityInput) (*Entity, error) {
	entity, err := s.entities.FindByID(ctx, entityID)
	if err != nil {
		return nil, err
	}
	before := *entity

	// Optimistic concurrency check: reject if the entity was modified after
	// the caller's last-known version.
	if input.ExpectedUpdatedAt != nil {
		if entity.UpdatedAt.After(*input.ExpectedUpdatedAt) {
			return nil, apperror.NewConflict("entity was modified by another user; refresh and retry")
		}
	}

	// Load-merge-write. `entity` is the row as stored, so every merge below
	// defaults to the stored value: only a key the caller actually sent can
	// change anything. An absent name means "I am not editing the name" —
	// which is what a {status}-shaped or {fields_data}-shaped push means.
	name := strings.TrimSpace(input.Name.Val(entity.Name))
	if name == "" {
		return nil, apperror.NewBadRequest("entity name is required")
	}
	if len(name) > 200 {
		return nil, apperror.NewBadRequest("entity name must be at most 200 characters")
	}

	// Regenerate the slug only when the new name maps to a different one:
	// SlugExists counts this page's own slug, so a case-only rename would
	// otherwise become "name-2" and break links.
	if name != entity.Name && !slugMatchesName(entity.Slug, name) {
		slug, err := s.generateSlug(ctx, entity.CampaignID, name)
		if err != nil {
			return nil, apperror.NewInternal(fmt.Errorf("generating slug: %w", err))
		}
		entity.Slug = slug
	}

	entity.Name = name
	// A page shared with chosen people is hidden or shown again after the
	// save: writing the flag alone would leave the first readable and open
	// the second to every player.
	hideShared, showShared := false, false
	if input.IsPrivate != nil {
		hideShared = *input.IsPrivate && input.HideShared && entity.Visibility == VisibilityCustom
		showShared = !*input.IsPrivate && entity.HiddenFromPlayers()
		if !showShared {
			entity.IsPrivate = *input.IsPrivate
		}
	}

	// TypeLabel: absent preserves; "" or an explicit null clears; a value sets.
	if input.TypeLabel.Present() {
		typeLabel := strings.TrimSpace(input.TypeLabel.Val(""))
		if typeLabel != "" {
			entity.TypeLabel = &typeLabel
		} else {
			entity.TypeLabel = nil
		}
	}

	// ParentID: same three states. Absent must preserve — a caller (e.g.
	// syncapi) that carries no parent_id must not flatten the entity out of
	// the hierarchy.
	if input.ParentID.Present() {
		pid := strings.TrimSpace(input.ParentID.Val(""))
		if pid != "" {
			if pid == entityID {
				return nil, apperror.NewBadRequest("an entity cannot be its own parent")
			}
			parent, err := s.entities.FindByID(ctx, pid)
			if err != nil {
				return nil, apperror.NewBadRequest("parent entity not found")
			}
			if parent.CampaignID != entity.CampaignID {
				return nil, apperror.NewBadRequest("parent entity does not belong to this campaign")
			}
			// Check for circular reference: the proposed parent must not be
			// a descendant of this entity.
			//
			// DELIBERATELY BYPASSES the visibility filter (asks as Owner): a
			// data-integrity check, not a read, since the caller is never
			// shown these rows. Filtering here would let a partial view of
			// the tree create a cycle through a page the user cannot see —
			// unlike every other FindAncestors caller, this one must not filter.
			ancestors, err := s.entities.FindAncestors(ctx, pid, permissions.RoleOwner, "")
			if err != nil {
				return nil, apperror.NewInternal(fmt.Errorf("checking ancestors: %w", err))
			}
			for _, a := range ancestors {
				if a.ID == entityID {
					return nil, apperror.NewBadRequest("circular reference: the selected parent is a descendant of this entity")
				}
			}
			// The walk above follows real parents only; a page listed
			// elsewhere can still lead back down to this one.
			if err := s.refuseListingCycle(ctx, entity.CampaignID, entityID, pid); err != nil {
				return nil, err
			}
			entity.ParentID = &pid
		} else {
			entity.ParentID = nil
		}
	}

	// Update entry content if provided. Sanitize HTML to prevent stored XSS.
	// An empty string means "preserve" here rather than "clear" — no caller
	// can blank a body through this input. An EXPLICIT null does clear.
	if input.Entry.IsNull() {
		entity.Entry = nil
		entity.EntryHTML = nil
	} else if entry := strings.TrimSpace(input.Entry.Val("")); entry != "" {
		if !isEditorDoc(entry) {
			entry = editordoc.KeepSecretBlock(derefStr(entity.EntryHTML), entry)
		}
		entity.Entry, entity.EntryHTML = splitBodyText(entry)
	}

	// Update player-facing notes if provided.
	if input.PlayerNotes != nil {
		pn := strings.TrimSpace(*input.PlayerNotes)
		if pn == "" {
			entity.PlayerNotes = nil
			entity.PlayerNotesHTML = nil
		} else {
			entity.PlayerNotes, entity.PlayerNotesHTML = splitBodyText(pn)
		}
	}

	// The pre-write fields are kept only when this write replaces them, so the
	// observer is told about field changes and nothing else.
	var oldFields map[string]any
	fieldsWritten := input.FieldsData != nil
	if fieldsWritten {
		if err := s.checkLinkValues(ctx, entity, entity.FieldsData, input.FieldsData); err != nil {
			return nil, err
		}
		if err := s.checkTokenFields(ctx, entity, entity.FieldsData, input.FieldsData); err != nil {
			return nil, err
		}
		oldFields = cloneFields(entity.FieldsData)
		entity.FieldsData = input.FieldsData
	}

	entity.UpdatedAt = time.Now().UTC()
	entity.searchFields = s.searchFieldsOf(ctx, entity.EntityTypeID, entity.FieldOverrides, entity.FieldsData)

	entity.changedFrom = &before
	if err := s.entities.Update(ctx, entity); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("updating entity: %w", err))
	}
	if hideShared || showShared {
		if err := s.switchPrivate(ctx, entity, hideShared); err != nil {
			return nil, err
		}
	}
	if input.ParentID.Present() && entity.ParentID != nil {
		s.dropListingUnderRealParent(ctx, entityID, *entity.ParentID)
	}

	if entity.Name != before.Name || derefStr(entity.EntryHTML) != derefStr(before.EntryHTML) {
		s.recordVersion(ctx, &before, entity, VersionEdit)
	}
	s.publishEntity(ctx, "updated", entity.CampaignID, entity.ID, entity)
	if fieldsWritten {
		s.notifyFieldsChanged(ctx, entity, oldFields, entity.FieldsData)
		s.announceFollowers(ctx, entity, oldFields, entity.FieldsData)
	}
	return entity, nil
}

// --- Hierarchy ---

// GetChildren returns the direct children of an entity, respecting visibility.
func (s *entityService) GetChildren(ctx context.Context, entityID string, role int, userID string) ([]Entity, error) {
	children, err := s.entities.FindChildren(ctx, entityID, role, userID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("finding children: %w", err))
	}
	s.withoutKeptPictures(ctx, children, role, userID)
	return children, nil
}

// GetAncestors returns the ancestor chain from immediate parent to root,
// narrowed to what this viewer may see. A hidden ancestor is OMITTED from the
// chain rather than stubbed or counted -- ADR-055 rule 3, "hidden content is
// absent, not greyed, not counted, not named". Its visible parent still
// appears, because the filter runs on the finished chain and not inside the
// recursion.
func (s *entityService) GetAncestors(ctx context.Context, entityID string, role int, userID string) ([]Entity, error) {
	ancestors, err := s.entities.FindAncestors(ctx, entityID, role, userID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("finding ancestors: %w", err))
	}
	return ancestors, nil
}

// ReorderEntity updates an entity's parent and sort order for sidebar tree
// reordering and reparenting. An entity can be parented under either another
// entity (parentID) or a sidebar folder node (parentNodeID), but not both.
// When one is set, the other is automatically cleared.
// Validates campaign ownership and prevents self-parenting.
func (s *entityService) ReorderEntity(ctx context.Context, campaignID, entityID string, parentID *string, parentNodeID *string, sortOrder int) error {
	// The folder is the caller's id; it must be this campaign's before anything is read or written.
	if err := s.folderInCampaign(ctx, campaignID, parentNodeID); err != nil {
		return err
	}
	// Prevent self-parenting.
	if parentID != nil && *parentID == entityID {
		return apperror.NewBadRequest("an entity cannot be its own parent")
	}

	// Verify the entity exists and belongs to this campaign.
	entity, err := s.entities.FindByID(ctx, entityID)
	if err != nil {
		return apperror.NewNotFound("entity not found")
	}
	if entity.CampaignID != campaignID {
		return apperror.NewNotFound("entity not found")
	}
	if err := s.folderHoldsCategory(ctx, parentNodeID, entity.EntityTypeID); err != nil {
		return err
	}

	// If a parent entity is specified, verify it exists in the same campaign.
	if parentID != nil {
		parent, err := s.entities.FindByID(ctx, *parentID)
		if err != nil {
			return apperror.NewBadRequest("parent entity not found")
		}
		if parent.CampaignID != campaignID {
			return apperror.NewBadRequest("parent entity not found")
		}
	}

	if parentID != nil {
		if err := s.refuseListingCycle(ctx, campaignID, entityID, *parentID); err != nil {
			return err
		}
	}

	// An entity can be parented under an entity (parent_id) or a folder
	// node (parent_node_id), but not both. When one is set, clear the other.
	if parentNodeID != nil {
		// Reparenting under a folder node — clear entity parent.
		if err := s.entities.UpdateParent(ctx, entityID, campaignID, nil); err != nil {
			return err
		}
		if err := s.entities.UpdateParentNode(ctx, entityID, campaignID, parentNodeID); err != nil {
			return err
		}
	} else {
		// Reparenting under an entity or root — clear folder node parent.
		if err := s.entities.UpdateParentNode(ctx, entityID, campaignID, nil); err != nil {
			return err
		}
		if err := s.entities.UpdateParent(ctx, entityID, campaignID, parentID); err != nil {
			return err
		}
		if parentID != nil {
			s.dropListingUnderRealParent(ctx, entityID, *parentID)
		}
	}

	// Re-sequence the moved entity's new sibling set densely. sortOrder is now a
	// desired 0-based index among the final siblings, not a raw sort_order value.
	// Renumbering the whole set 0..N makes orders dense + unique, so the
	// (sort_order, name) tiebreak in the tree render can't snap the dragged
	// entity back to alphabetical position (the silent-revert bug).
	//
	// The repo list already includes the moved entity at its old position (its
	// parent was updated just above), so pull it out, clamp the requested index
	// into [0, len], reinsert at that index, then persist 0..N in one transaction.
	siblings, err := s.entities.ListSiblingIDsOrdered(ctx, campaignID, entity.EntityTypeID, parentID, parentNodeID)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("loading siblings for reorder: %w", err))
	}

	ordered := make([]string, 0, len(siblings)+1)
	for _, id := range siblings {
		if id != entityID {
			ordered = append(ordered, id)
		}
	}

	idx := sortOrder
	if idx < 0 {
		idx = 0
	}
	if idx > len(ordered) {
		idx = len(ordered)
	}
	ordered = append(ordered, "")
	copy(ordered[idx+1:], ordered[idx:])
	ordered[idx] = entityID

	if err := s.entities.ResequenceSiblings(ctx, campaignID, ordered); err != nil {
		return apperror.NewInternal(fmt.Errorf("re-sequencing siblings: %w", err))
	}
	return nil
}

// ReorderEntityType densely re-sequences a SUB-CATEGORY entity type's position
// among its parent's children — the order surfaced in the parent's +New variant
// picker and its aggregated entity listing (both read ORDER BY sort_order, name).
// sortOrder is a desired 0-based index among the final siblings, NOT a raw
// sort_order value; the whole sibling set is renumbered 0..N-1 so the
// (sort_order, name) tiebreak can't snap a moved type back. This is the
// sub-type analog of ReorderEntity and closes the gap that made sub-category
// order frozen at creation (it was written once, campaign-wide, and never
// updated by any endpoint).
//
// Only sub-category types (parent_type_id != nil) are reorderable this way:
// top-level category order lives positionally in the campaign's sidebar_config
// Items, not in entity_types.sort_order, so reordering a top-level type here
// would have no sidebar effect and is rejected.
func (s *entityService) ReorderEntityType(ctx context.Context, campaignID string, typeID int, sortOrder int) error {
	et, err := s.types.FindByID(ctx, typeID)
	if err != nil {
		return apperror.NewNotFound("entity type not found")
	}
	if et.CampaignID != campaignID {
		return apperror.NewNotFound("entity type not found")
	}
	if et.ParentTypeID == nil {
		return apperror.NewBadRequest("only sub-category types can be reordered; top-level category order is set in the sidebar layout")
	}

	// Load the parent's children in their current (sort_order, name) order, then
	// reinsert the moved type at the desired index and renumber the set densely.
	// ListChildTypes is inherently campaign-scoped (a parent belongs to one
	// campaign), and ResequenceChildTypes re-checks campaign_id on every write.
	children, err := s.types.ListChildTypes(ctx, *et.ParentTypeID)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("loading sub-category siblings: %w", err))
	}
	siblingIDs := make([]int, 0, len(children))
	for _, c := range children {
		siblingIDs = append(siblingIDs, c.ID)
	}
	ordered := reindexForReorder(siblingIDs, typeID, sortOrder)

	if err := s.types.ResequenceChildTypes(ctx, campaignID, ordered); err != nil {
		return apperror.NewInternal(fmt.Errorf("re-sequencing sub-category types: %w", err))
	}
	return nil
}

// RestoreEntityTypePlacement writes the position, default flag and on/off
// state an export recorded. No form edits these, so only an import calls it.
func (s *entityService) RestoreEntityTypePlacement(ctx context.Context, campaignID string, typeID, sortOrder int, isDefault, enabled bool) error {
	et, err := s.types.FindByID(ctx, typeID)
	if err != nil {
		return apperror.NewNotFound("entity type not found")
	}
	if et.CampaignID != campaignID {
		return apperror.NewNotFound("entity type not found")
	}
	if err := s.types.UpdatePlacement(ctx, typeID, sortOrder, isDefault, enabled); err != nil {
		return apperror.NewInternal(fmt.Errorf("restoring entity type placement: %w", err))
	}
	return nil
}

// GetBacklinks returns entities in campaignID that reference the given entity
// via @mention links in their entry content. Respects visibility filtering.
func (s *entityService) GetBacklinks(ctx context.Context, campaignID, entityID string, role int, userID string) ([]Entity, error) {
	backlinks, err := s.entities.FindBacklinks(ctx, campaignID, entityID, role, userID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("finding backlinks: %w", err))
	}
	if role < permissions.RoleOwner {
		backlinks = s.withoutKeptText(ctx, backlinks)
	}
	return backlinks, nil
}

// UpdatePopupConfig updates the entity's hover preview tooltip configuration.
func (s *entityService) UpdatePopupConfig(ctx context.Context, entityID string, config *PopupConfig) error {
	return s.entities.UpdatePopupConfig(ctx, entityID, config)
}

// UpdateEntry updates only the entry content for an entity. Used by the
// editor widget's autosave to persist content without a full entity update.
// The entryHTML is sanitized with bluemonday before storage to prevent stored XSS.
func (s *entityService) UpdateEntry(ctx context.Context, entityID, entryJSON, entryHTML string) error {
	if strings.TrimSpace(entryJSON) == "" {
		return apperror.NewBadRequest("entry content is required")
	}
	// Sanitize HTML to strip dangerous content (script tags, event handlers, etc.).
	entryHTML = sanitize.HTML(entryHTML)

	// Build search_text from sanitized HTML + existing field values.
	var fieldsData map[string]any
	before, beforeErr := s.entities.FindByID(ctx, entityID)
	if beforeErr == nil {
		fieldsData = s.searchFieldsOf(ctx, before.EntityTypeID, before.FieldOverrides, before.FieldsData)
	}
	searchText := buildSearchText(entryHTML, fieldsData)

	if err := s.entities.UpdateEntry(ctx, entityID, entryJSON, entryHTML, searchText); err != nil {
		return err
	}
	slog.Info("entity entry updated", slog.String("entity_id", entityID))
	// Emit entity updated event (fetch entity for campaign ID).
	if entity, err := s.entities.FindByID(ctx, entityID); err == nil {
		if beforeErr == nil {
			s.recordVersion(ctx, before, entity, VersionEdit)
		}
		s.publishEntity(ctx, "updated", entity.CampaignID, entityID, entity)
	}
	return nil
}

// UpdatePlayerNotes updates only the player-facing notes content for an entity.
// Used by the Foundry VTT sync module to set content visible to players.
func (s *entityService) UpdatePlayerNotes(ctx context.Context, entityID, notesJSON, notesHTML string) error {
	// Sanitize HTML to strip dangerous content.
	notesHTML = sanitize.HTML(notesHTML)
	if err := s.entities.UpdatePlayerNotes(ctx, entityID, notesJSON, notesHTML); err != nil {
		return err
	}
	slog.Info("entity player notes updated", slog.String("entity_id", entityID))
	// Emit entity updated event.
	if entity, err := s.entities.FindByID(ctx, entityID); err == nil {
		s.publishEntity(ctx, "updated", entity.CampaignID, entityID, entity)
	}
	return nil
}

// MergeFields applies a partial field update: a key in patch replaces that
// field, a null value clears it, and a key not in patch keeps its stored
// value. External clients (the sync API) only know the fields they map, so a
// whole-map replace would erase every field they don't.
func (s *entityService) MergeFields(ctx context.Context, entityID string, patch map[string]any) error {
	entity, err := s.entities.FindByID(ctx, entityID)
	if err != nil {
		return err
	}

	// The merge runs against the value the repository has locked, not the copy
	// read above, so a concurrent patch to another key is kept. The row read
	// above only supplies the parts the merge does not change.
	var entryHTML string
	if entity.EntryHTML != nil {
		entryHTML = *entity.EntryHTML
	}
	// Everything that queries the database runs before the row lock: the
	// lock holds one pool connection, and a callback that needed a second
	// could starve the pool when many patches arrive at once. Only the
	// patch's own keys change, so checking them against the earlier read
	// checks every value this write introduces.
	if err := s.checkLinkValues(ctx, entity, entity.FieldsData, MergeFieldPatch(entity.FieldsData, patch)); err != nil {
		return err
	}
	if err := s.checkTokenFields(ctx, entity, entity.FieldsData, patch); err != nil {
		return err
	}
	var typeFields []FieldDefinition
	if et, err := s.types.FindByID(ctx, entity.EntityTypeID); err == nil && et != nil {
		typeFields = et.Fields
	}
	oldFields, newFields, err := s.entities.MergeFieldsData(ctx, entityID, func(current map[string]any) (map[string]any, string, error) {
		merged := MergeFieldPatch(current, patch)
		var searchFields map[string]any
		if typeFields != nil && len(merged) > 0 {
			searchFields = searchableFields(merged, typeFields, entity.FieldOverrides)
		}
		return merged, buildSearchText(entryHTML, searchFields), nil
	})
	if err != nil {
		return err
	}
	s.afterFieldsWrite(ctx, entity, oldFields, newFields)
	return nil
}

// MergeFieldPatch returns a new map: current with patch applied (nil value
// deletes the key). Neither input is modified. Exported so partial-update
// callers of Update can merge before it replaces the whole map.
func MergeFieldPatch(current, patch map[string]any) map[string]any {
	merged := make(map[string]any, len(current))
	for k, v := range current {
		merged[k] = v
	}
	for k, v := range patch {
		if v == nil {
			delete(merged, k)
			continue
		}
		merged[k] = v
	}
	return merged
}

// UpdateFields updates only the entity's custom field values. Used by the
// attributes widget to persist inline field edits.
func (s *entityService) UpdateFields(ctx context.Context, entityID string, fieldsData map[string]any) error {
	if fieldsData == nil {
		fieldsData = make(map[string]any)
	}

	// Load the current entity (best-effort) for search_text composition and the
	// post-update broadcast below.
	entity, _ := s.entities.FindByID(ctx, entityID)
	if entity != nil {
		if err := s.checkLinkValues(ctx, entity, entity.FieldsData, fieldsData); err != nil {
			return err
		}
		if err := s.checkTokenFields(ctx, entity, entity.FieldsData, fieldsData); err != nil {
			return err
		}
	}

	// Build search_text from existing entry HTML + new field values.
	var entryHTML string
	var searchFields map[string]any
	if entity != nil {
		if entity.EntryHTML != nil {
			entryHTML = *entity.EntryHTML
		}
		searchFields = s.searchFieldsOf(ctx, entity.EntityTypeID, entity.FieldOverrides, fieldsData)
	}
	searchText := buildSearchText(entryHTML, searchFields)

	if err := s.entities.UpdateFields(ctx, entityID, fieldsData, searchText); err != nil {
		return err
	}

	if entity != nil {
		s.afterFieldsWrite(ctx, entity, cloneFields(entity.FieldsData), fieldsData)
	}
	slog.Info("entity fields updated", slog.String("entity_id", entityID))
	return nil
}

// afterFieldsWrite broadcasts a completed fields_data write.
func (s *entityService) afterFieldsWrite(ctx context.Context, entity *Entity, oldFields, fieldsData map[string]any) {
	entityID := entity.ID
	// Broadcast so live consumers — the web dynamic surface, other open clients,
	// and the Foundry sync — see the field change immediately, mirroring
	// Update/TogglePrivate/Claim. Without this, field pushes (e.g. a Foundry
	// HP/condition update via PUT /entities/:id/fields) stayed invisible until a
	// manual refresh, breaking the "one model, many consumers" contract (GAP-1).
	// Carry the new fields on the payload.
	// Re-read so the payload carries the row's new updated_at; consumers
	// that version by it would otherwise sit one edit behind.
	if fresh, err := s.entities.FindByID(ctx, entityID); err == nil && fresh != nil {
		entity = fresh
	}
	entity.FieldsData = fieldsData
	s.publishEntity(ctx, "updated", entity.CampaignID, entityID, entity)
	s.notifyFieldsChanged(ctx, entity, oldFields, fieldsData)
	s.announceFollowers(ctx, entity, oldFields, fieldsData)
}

// UpdateFieldOverrides persists per-entity field customizations (added, hidden,
// modified fields). Validates that added fields have required properties.
func (s *entityService) UpdateFieldOverrides(ctx context.Context, entityID string, overrides *FieldOverrides) error {
	if overrides != nil {
		// Validate added fields have keys and labels.
		for i, f := range overrides.Added {
			if f.Key == "" {
				return apperror.NewBadRequest(fmt.Sprintf("added field %d missing key", i))
			}
			if f.Label == "" {
				return apperror.NewBadRequest(fmt.Sprintf("added field %d missing label", i))
			}
			if f.Type == "" {
				overrides.Added[i].Type = "text"
			}
		}
	}
	if err := s.entities.UpdateFieldOverrides(ctx, entityID, overrides); err != nil {
		return err
	}
	// A field added to just this page may be GM-only or owner-only.
	s.refreshPageSearch(ctx, entityID)
	slog.Info("entity field overrides updated", slog.String("entity_id", entityID))
	return nil
}

// UpdateImage sets or clears the entity's header image path.
// Validates the path to prevent directory traversal attacks, and — for a
// non-empty value — that the media file belongs to the entity's own
// campaign. Without that second check, path validation alone accepts any
// well-formed media ID, including one from a campaign the caller can't
// see; the show page would then sign a URL for it regardless.
func (s *entityService) UpdateImage(ctx context.Context, entityID, imagePath string) error {
	if err := s.CheckImagePath(ctx, entityID, imagePath); err != nil {
		return err
	}
	before, _ := s.entities.FindByID(ctx, entityID)
	if err := s.entities.UpdateImage(ctx, entityID, imagePath); err != nil {
		return err
	}
	// The framed copy was made from the old picture, and hover art prefers
	// it, so a new picture would keep showing the old one framed.
	if before != nil && fieldText(before.FieldsData[FramedImageFieldKey]) != "" &&
		(before.ImagePath == nil || *before.ImagePath != imagePath) {
		if err := s.MergeFields(ctx, entityID, map[string]any{FramedImageFieldKey: nil}); err != nil {
			slog.Warn("clearing the framed picture after a picture change",
				slog.String("entity_id", entityID), slog.Any("error", err))
		}
	}
	s.publishUpdatedFromStore(ctx, entityID)
	slog.Info("entity image updated",
		slog.String("entity_id", entityID),
		slog.String("image_path", imagePath),
	)
	return nil
}

// UpdateCoverImage updates the cover/banner image for an entity. Same
// traversal and same-campaign checks as UpdateImage — the two fields are
// an identical IDOR surface.
func (s *entityService) UpdateCoverImage(ctx context.Context, entityID, coverImagePath string) error {
	if coverImagePath != "" {
		if strings.HasPrefix(coverImagePath, "/") || strings.Contains(coverImagePath, "..") {
			return apperror.NewBadRequest("invalid cover image path")
		}
		if err := s.verifyMediaInCampaign(ctx, entityID, coverImagePath); err != nil {
			return err
		}
	}
	if err := s.entities.UpdateCoverImage(ctx, entityID, coverImagePath); err != nil {
		return err
	}
	s.publishUpdatedFromStore(ctx, entityID)
	slog.Info("entity cover image updated",
		slog.String("entity_id", entityID),
		slog.String("cover_image_path", coverImagePath),
	)
	return nil
}

// publishUpdatedFromStore broadcasts "updated" with the entity as stored now,
// so sync clients see a picture change without waiting for the page's next
// edit. Best-effort: a failed re-read skips the event, never the write.
func (s *entityService) publishUpdatedFromStore(ctx context.Context, entityID string) {
	entity, err := s.entities.FindByID(ctx, entityID)
	if err != nil || entity == nil {
		return
	}
	s.publishEntity(ctx, "updated", entity.CampaignID, entityID, entity)
}

// CheckImagePath refuses an absolute or traversing path, and media that
// isn't this page's campaign's.
func (s *entityService) CheckImagePath(ctx context.Context, entityID, imagePath string) error {
	if imagePath == "" {
		return nil
	}
	if strings.HasPrefix(imagePath, "/") || strings.Contains(imagePath, "..") {
		return apperror.NewBadRequest("invalid image path")
	}
	return s.verifyMediaInCampaign(ctx, entityID, imagePath)
}

// verifyMediaInCampaign confirms mediaID both exists and belongs to
// entityID's own campaign before it's allowed to be written into an image
// field. Shared by UpdateImage/UpdateCoverImage so both fields enforce the
// same cross-campaign boundary the same way.
func (s *entityService) verifyMediaInCampaign(ctx context.Context, entityID, mediaID string) error {
	entity, err := s.entities.FindByID(ctx, entityID)
	if err != nil {
		return err
	}
	exists, err := s.mediaVerifier.MediaExistsInCampaign(ctx, mediaID, entity.CampaignID)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("verifying media: %w", err))
	}
	if !exists {
		// Same response for "doesn't exist" and "wrong campaign" — don't
		// leak the existence of cross-campaign media.
		return apperror.NewBadRequest("invalid image path")
	}
	return nil
}

// Delete moves an entity and its sub-pages to the Trash, or removes it for
// good when page safety isn't wired. Either way it is gone for every reader,
// so subscribers (Foundry sync) get the same "deleted" event.
func (s *entityService) Delete(ctx context.Context, entityID string) error {
	// Fetch entity before deletion to get campaign ID for event publishing.
	entity, _ := s.entities.FindByID(ctx, entityID)

	if s.safety != nil {
		if entity == nil {
			return apperror.NewNotFound("entity not found")
		}
		ids, err := s.safety.TrashSubtree(ctx, entity.CampaignID, entityID, actorFrom(ctx), time.Now().UTC())
		if err != nil {
			return err
		}
		slog.Info("entity moved to trash", slog.String("entity_id", entityID), slog.Int("pages", len(ids)))
		if po, ok := s.fieldObserver.(PageChangeObserver); ok {
			if err := po.PageTrashed(ctx, entity, actorFrom(ctx)); err != nil {
				slog.Warn("page observer failed", slog.String("entity_id", entityID), slog.Any("error", err))
			}
		}
		s.publishEntity(ctx, "deleted", entity.CampaignID, entityID, entity)
		for _, id := range ids[1:] {
			s.publishEntity(ctx, "deleted", entity.CampaignID, id, &Entity{ID: id, CampaignID: entity.CampaignID})
		}
		return nil
	}

	if err := s.releaseCompanionsOf(ctx, []string{entityID}); err != nil {
		return apperror.NewInternal(fmt.Errorf("releasing companions before delete: %w", err))
	}
	if err := s.entities.Delete(ctx, entityID); err != nil {
		return err
	}
	slog.Info("entity deleted", slog.String("entity_id", entityID))

	if entity != nil {
		s.publishEntity(ctx, "deleted", entity.CampaignID, entityID, entity)
	}
	return nil
}

// TogglePrivate flips an entity's is_private flag and returns the new state.
func (s *entityService) TogglePrivate(ctx context.Context, entityID string) (bool, error) {
	return s.togglePrivate(ctx, entityID, "")
}

// TogglePrivateInCampaign flips is_private only when the entity belongs to
// campaignID. Returns NotFound on a campaign mismatch so a caller
// holding only a URL-supplied id can't flip visibility on another campaign's
// entity.
func (s *entityService) TogglePrivateInCampaign(ctx context.Context, entityID, campaignID string) (bool, error) {
	return s.togglePrivate(ctx, entityID, campaignID)
}

// togglePrivate flips an entity's is_private flag and returns the new state.
// When campaignID is non-empty the entity must belong to it, otherwise the
// call fails with NotFound before any write — the cross-campaign IDOR guard.
func (s *entityService) togglePrivate(ctx context.Context, entityID, campaignID string) (bool, error) {
	entity, err := s.entities.FindByID(ctx, entityID)
	if err != nil {
		return false, err
	}
	if campaignID != "" && entity.CampaignID != campaignID {
		return false, apperror.NewNotFound("entity not found")
	}

	newPrivate := !entity.HiddenFromPlayers()
	if err := s.switchPrivate(ctx, entity, newPrivate); err != nil {
		return false, err
	}
	return newPrivate, nil
}

// SetPrivateInCampaign hides or shows the entity when it belongs to
// campaignID. An entity already in that state is left untouched and no event
// is published.
func (s *entityService) SetPrivateInCampaign(ctx context.Context, entityID, campaignID string, private bool) error {
	entity, err := s.entities.FindByID(ctx, entityID)
	if err != nil {
		return err
	}
	if entity.CampaignID != campaignID {
		return apperror.NewNotFound("entity not found")
	}
	return s.switchPrivate(ctx, entity, private)
}

// switchPrivate hides entity from every player or shows it again, and tells
// live clients. Hiding a page shared with chosen people takes it from them
// too; showing it again gives it back to them and no one else. A page already
// in the wanted state is left alone.
func (s *entityService) switchPrivate(ctx context.Context, entity *Entity, private bool) error {
	shared := entity.Visibility == VisibilityCustom
	switch {
	case private && shared:
		if err := s.permissions.HideShared(ctx, entity.ID); err != nil {
			return apperror.NewInternal(err)
		}
		entity.Visibility = VisibilityDefault
	case entity.IsPrivate == private:
		return nil
	default:
		back := false
		if !private && !shared && s.permissions != nil {
			var err error
			if back, err = s.permissions.ShowShared(ctx, entity.ID); err != nil {
				return apperror.NewInternal(err)
			}
		}
		if back {
			entity.Visibility = VisibilityCustom
		} else if err := s.entities.UpdatePrivate(ctx, entity.ID, private); err != nil {
			return err
		}
	}
	entity.IsPrivate = private
	s.publishEntity(ctx, "updated", entity.CampaignID, entity.ID, entity)
	return nil
}

// ListByOwner returns entities in a campaign owned by the given user.
// Powers GET /campaigns/:id/me. Trusts the caller (handler) has already
// verified the user is a member of the campaign.
func (s *entityService) ListByOwner(ctx context.Context, campaignID, ownerUserID string) ([]Entity, error) {
	if ownerUserID == "" {
		return nil, apperror.NewBadRequest("owner user id is required")
	}
	list, err := s.entities.ListByOwner(ctx, campaignID, ownerUserID)
	if err != nil {
		return nil, err
	}
	// A companion is owned but is not one of the player's heroes.
	return s.dropCompanions(ctx, campaignID, list), nil
}

// ListClaimed returns every claimed entity in a campaign (the whole party),
// visibility-filtered for the viewer. Powers the "party" band of the Characters
// page. Trusts the caller (handler) has verified campaign membership.
func (s *entityService) ListClaimed(ctx context.Context, campaignID string, role int, userID string) ([]Entity, error) {
	list, err := s.entities.ListClaimed(ctx, campaignID, role, userID)
	if err != nil {
		return nil, err
	}
	s.withoutKeptPictures(ctx, list, role, userID)
	// The party counts heroes; a companion shows under its hero instead.
	return s.dropCompanions(ctx, campaignID, list), nil
}

// Player Character Claiming constants.
const (
	// PresetCategoryPlayerCharacter marks an entity type as the player-claimable
	// "Player Character" sub-type via its system preset category.
	PresetCategoryPlayerCharacter = "player_character"
	// SlugPlayerCharacter is the conventional slug for a Player Characters
	// sub-type created by name ("Player Character" → "player-character").
	SlugPlayerCharacter = "player-character"
	// AddonPlayerCharacterClaiming is the addon slug that must be enabled for
	// a campaign before player-character sub-types can be created.
	AddonPlayerCharacterClaiming = "player-character-claiming"
	// DefaultCharacterTypeSlug is the slug of the default "Characters" category
	// seeded into every campaign (see repository.go defaultEntityTypes). The
	// premade "Player Character" sub-type nests under it.
	DefaultCharacterTypeSlug = "character"
)

// normalizeTypeFields returns a non-nil field slice for storage (the repository
// and JSON serialization prefer [] over null), passing through any provided schema
// (e.g. fields applied from a system preset on create).
func normalizeTypeFields(fields []FieldDefinition) []FieldDefinition {
	if len(fields) == 0 {
		return []FieldDefinition{}
	}
	return fields
}

// mergeNewFields additively merges declared schema fields into an existing set:
// any declared field whose Key is not already present (and is non-empty) is
// appended, in declared order, after the existing fields. Existing fields — and
// their order, labels, types, and any user edits — are left untouched, and
// nothing is ever removed. This makes it idempotent: a second merge of the same
// declared set adds nothing. Returns the merged slice and the fields that were
// added (empty when nothing changed). Pure — no I/O — so it is unit-tested
// directly.
func mergeNewFields(existing, declared []FieldDefinition) (merged, added []FieldDefinition) {
	present := make(map[string]bool, len(existing))
	for _, f := range existing {
		present[f.Key] = true
	}
	merged = append(merged, existing...)
	for _, f := range declared {
		if f.Key == "" || present[f.Key] {
			continue
		}
		present[f.Key] = true
		merged = append(merged, f)
		added = append(added, f)
	}
	return merged, added
}

// isPlayerCharacterType reports whether a to-be-created entity type is the
// player-claimable "Player Character" sub-type, by either its preset category
// or its (already-generated) slug. Drives both the addon gate and the
// claimable=true default in CreateEntityType.
func isPlayerCharacterType(presetCategory, slug string) bool {
	return presetCategory == PresetCategoryPlayerCharacter || slug == SlugPlayerCharacter
}

// EnsurePlayerCharacterType idempotently ensures the campaign's claimable
// "Player Character" sub-type exists and is nested under the default
// "Characters" category (ADR-039). Runs safely on every boot — the startup
// backfill replays it across campaigns that enabled the addon earlier.
//
// Three cases, independent and idempotent:
//  1. A premade PC type exists at the top level (older builds put it
//     there) — re-parent it under "Characters". UpdateEntityType only
//     flips the parent pointer, so claimed characters and layout survive.
//  2. A system's own character type (e.g. drawsteel-character) already
//     serves as the PC — nest it under "Characters" without renaming, so
//     the system's terminology is preserved.
//  3. Only when neither exists: premake the claimable "Player Character"
//     sub-type (CharacterLayout + claimable=true), nested under
//     "Characters" when one exists, else top-level.
//
// The addon gate in CreateEntityType already confirmed the addon is
// enabled before this runs.
func (s *entityService) EnsurePlayerCharacterType(ctx context.Context, campaignID string) error {
	types, err := s.types.ListByCampaign(ctx, campaignID)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("listing entity types: %w", err))
	}

	var charParentID *int          // the default top-level "Characters" category, if present
	var pcType *EntityType         // an existing premade / claimable PC sub-type, if present
	var systemCharType *EntityType // a system's own character type (e.g. drawsteel-character)

	for i := range types {
		t := &types[i]
		preset := ""
		if t.PresetCategory != nil {
			preset = *t.PresetCategory
		}
		switch {
		case t.ParentTypeID == nil && t.Slug == DefaultCharacterTypeSlug:
			id := t.ID
			charParentID = &id
			// Characters carrying the system's preset is the system's character
			// type itself, so no separate Player Character type is premade.
			if preset == "character" {
				systemCharType = t
			}
		case isPlayerCharacterType(preset, t.Slug):
			pcType = t
		case isClaimableType(t):
			systemCharType = t
		}
	}

	// nest re-parents a character type under the default "Characters" category —
	// idempotent (only when it's top-level and a Characters parent exists that
	// isn't the type itself). It does NOT rename (the system's terminology
	// stands). Used for BOTH a stray top-level generic PC type AND a system's own
	// character type: when a campaign has both, each is nested independently
	// (de-duplicating a pre-existing stray is a separate, deliberate migration —
	// the ensure path never deletes).
	nest := func(t *EntityType, which string) error {
		if t == nil {
			return nil
		}
		if t.ParentTypeID != nil || (charParentID != nil && *charParentID == t.ID) {
			return nil // already nested, or it IS the Characters parent
		}
		if charParentID == nil {
			// Top-level but no default "Characters" category to nest under
			// (deleted/renamed). Leave it; surface a signal for the operator.
			slog.Warn("character type is top-level but no default \"Characters\" category was found to nest it under",
				slog.String("which", which),
				slog.Int("entity_type_id", t.ID),
				slog.String("campaign_id", campaignID),
			)
			return nil
		}
		if _, err := s.UpdateEntityType(ctx, t.ID, UpdateEntityTypeInput{
			ParentTypeID: charParentID,
		}); err != nil {
			return err
		}
		slog.Info("nested character type under the Characters category",
			slog.String("which", which),
			slog.Int("entity_type_id", t.ID),
			slog.Int("parent_type_id", *charParentID),
			slog.String("campaign_id", campaignID),
		)
		return nil
	}

	// Migrate a stray top-level generic PC type, and (independently) nest a
	// system's own character type — either or both may be present. Both run; an
	// early return would leave the system type unnested when a stray exists.
	if err := nest(pcType, "player-character"); err != nil {
		return err
	}
	if err := nest(systemCharType, "system-character"); err != nil {
		return err
	}

	// Premake the generic "Player Characters" sub-type ONLY when neither a generic
	// PC type nor a system character type already serves as the claimable PC.
	if pcType == nil && systemCharType == nil {
		_, err = s.CreateEntityType(ctx, campaignID, CreateEntityTypeInput{
			Name:           "Player Character",
			NamePlural:     "Player Characters",
			Icon:           "fa-user-shield",
			Color:          "#6366f1",
			PresetCategory: PresetCategoryPlayerCharacter,
			ParentTypeID:   charParentID,
		})
		return err
	}
	return nil
}

// PlayerCharacterSetupSnapshot returns a read-only summary of the campaign's
// player-character category state. It classifies entity types with the SAME
// predicates EnsurePlayerCharacterType uses (so the snapshot agrees with the
// ensure path) and counts entities at Owner visibility (so private/dm-only
// characters are included in the owner-facing wizard). No writes.
func (s *entityService) PlayerCharacterSetupSnapshot(ctx context.Context, campaignID string) (PCSetupSnapshot, error) {
	types, err := s.types.ListByCampaign(ctx, campaignID)
	if err != nil {
		return PCSetupSnapshot{}, apperror.NewInternal(fmt.Errorf("listing entity types: %w", err))
	}
	// Owner role (3), empty user → counts include all entities regardless of
	// visibility (mirrors DeleteEntityType's count-all approach).
	counts, err := s.entities.CountByType(ctx, campaignID, 3, "")
	if err != nil {
		return PCSetupSnapshot{}, apperror.NewInternal(fmt.Errorf("counting entities by type: %w", err))
	}

	var snap PCSetupSnapshot
	for i := range types {
		t := &types[i]
		preset := ""
		if t.PresetCategory != nil {
			preset = *t.PresetCategory
		}
		// Same ordering as EnsurePlayerCharacterType: the default "Characters"
		// parent first, then generic PC types, then a system's own character type.
		switch {
		case t.ParentTypeID == nil && t.Slug == DefaultCharacterTypeSlug:
			id := t.ID
			snap.DefaultCharsParentID = &id
			if preset == "character" {
				snap.SystemCharTypes = append(snap.SystemCharTypes, *t)
				snap.SystemCharCount += counts[t.ID]
			}
		case isPlayerCharacterType(preset, t.Slug):
			snap.GenericPCTypes = append(snap.GenericPCTypes, *t)
			snap.GenericPCCount += counts[t.ID]
		case isClaimableType(t):
			snap.SystemCharTypes = append(snap.SystemCharTypes, *t)
			snap.SystemCharCount += counts[t.ID]
		}
	}
	// Count sub-categories nested under the default "Characters" category.
	if snap.DefaultCharsParentID != nil {
		for i := range types {
			if types[i].ParentTypeID != nil && *types[i].ParentTypeID == *snap.DefaultCharsParentID {
				snap.SubCategoryCount++
			}
		}
	}
	return snap, nil
}

// MergeDuplicatePlayerCharacterType reconciles a duplicate player-character
// category on demand: core migration 000030 does the same, once per database.
// It requires an UNAMBIGUOUS pair — exactly one generic
// player_character type and exactly one system character type — and moves the
// generic's entities onto the system type, then removes the emptied generic.
// "Heroes wins": the system's own type survives so its terminology + sheet
// renderer stand. Claims follow because they reference entities(id), not the
// type. Idempotent: once the generic is gone, a re-run is a no-op success.
func (s *entityService) MergeDuplicatePlayerCharacterType(ctx context.Context, campaignID string) (MergeResult, error) {
	snap, err := s.PlayerCharacterSetupSnapshot(ctx, campaignID)
	if err != nil {
		return MergeResult{}, err
	}

	// Nothing to merge: no generic stray (already reconciled, or never existed).
	if len(snap.GenericPCTypes) == 0 {
		return MergeResult{NoOp: true}, nil
	}
	// Ambiguous: more than one of either category — the service can't safely
	// pick the (from, to) pair. Surface a human-readable conflict.
	if len(snap.GenericPCTypes) > 1 || len(snap.SystemCharTypes) > 1 {
		return MergeResult{}, apperror.NewConflict(
			"Couldn't merge automatically — this campaign has more than one player-character or system character category. " +
				"Please consolidate them so exactly one of each remains, then try again.")
	}
	// No system character type to merge into — the generic already IS the single
	// player-character category. Nothing to reconcile.
	if len(snap.SystemCharTypes) == 0 {
		return MergeResult{NoOp: true}, nil
	}

	generic := snap.GenericPCTypes[0]
	system := snap.SystemCharTypes[0]

	moved, err := s.types.MoveEntitiesAndDeleteType(ctx, campaignID, generic.ID, system.ID)
	if err != nil {
		return MergeResult{}, err
	}

	// Notify live consumers (sidebar/nav) that the generic type is gone.
	removed := generic
	s.events.PublishEntityTypeEvent("deleted", campaignID, &removed)

	return MergeResult{
		Moved:         int(moved),
		RemovedTypeID: generic.ID,
		TargetTypeID:  system.ID,
		TargetName:    system.Name,
	}, nil
}

// isClaimableType reports whether an entity_type is one a player can claim
// ownership of. The Owner's explicit choice wins: when claimable is set
// (TRUE/FALSE) it is authoritative. Only when claimable is NULL (unset) do
// the legacy heuristics apply:
//   - preset_category == "character" (set when seeded from a system pack
//     or the default seed), or
//   - slug ends in "-character" (e.g. drawsteel-character, dnd5e-character).
//
// Catches both the canonical preset path and the convention used by
// system packages that ship their own character entity_type.
func isClaimableType(et *EntityType) bool {
	// A DM-only category's pages never belong to a player, whatever its
	// claimable setting says: an owner would see the page in their own lists.
	if et == nil || et.DMOnly() {
		return false
	}
	// Explicit Owner choice overrides the heuristic.
	if et.Claimable != nil {
		return *et.Claimable
	}
	if et.PresetCategory != nil && *et.PresetCategory == "character" {
		return true
	}
	if strings.HasSuffix(et.Slug, "-character") || et.Slug == "character" {
		return true
	}
	return false
}

// ClaimEntity assigns the calling user as owner. Idempotent for the same
// user (returns the entity unchanged); 409 Conflict if owned by a
// different user; 400 if the entity type isn't character-shaped.
func (s *entityService) ClaimEntity(ctx context.Context, entityID, userID string) (*Entity, error) {
	if userID == "" {
		return nil, apperror.NewBadRequest("user id is required")
	}
	entity, err := s.entities.FindByID(ctx, entityID)
	if err != nil {
		return nil, err
	}

	// Feature gate: claiming is part of the Player Character Claiming addon.
	// When it is disabled for the campaign the endpoint must behave as if it
	// does not exist — the UI hides the claim affordance, but a hand-rolled
	// POST would otherwise still set ownership. Mirrors the service-side gate
	// CreateEntityType applies to player-character sub-types and the
	// RequireAddon middleware used by maps/calendar/etc.
	if !s.isAddonEnabled(ctx, entity.CampaignID, AddonPlayerCharacterClaiming) {
		return nil, apperror.NewForbidden("player character claiming is not enabled for this campaign")
	}

	// A companion's owner is its hero's; claiming it directly would make it a
	// second hero. Checked before the idempotent case so a player cannot
	// "claim" a companion they already follow into the hero lists.
	if err := s.refuseCompanionOwnerChange(ctx, entityID); err != nil {
		return nil, err
	}

	// Idempotent: already owned by this user, no-op.
	if entity.OwnerUserID != nil && *entity.OwnerUserID == userID {
		return entity, nil
	}
	// Owned by someone else: refuse. The user must ask the GM to reassign.
	if entity.OwnerUserID != nil {
		return nil, apperror.NewConflict("entity is already claimed by another player")
	}

	// Type guardrail: only character-shaped entities are claimable.
	et, err := s.types.FindByID(ctx, entity.EntityTypeID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("loading entity type for claim: %w", err))
	}
	if !isClaimableType(et) {
		return nil, apperror.NewBadRequest("only character entities can be claimed")
	}

	// The read above can be stale by now: another player may have claimed
	// the same character in between, so the write itself checks the owner.
	won, err := s.entities.ClaimOwner(ctx, entityID, userID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	if !won {
		return nil, apperror.NewConflict("entity is already claimed by another player")
	}

	entity.OwnerUserID = &userID
	entity.Playable = true // ClaimOwner marks it in the same statement.
	s.publishEntity(ctx, "updated", entity.CampaignID, entityID, entity)
	// The hero's companions follow their new player.
	_ = s.ReconcileCompanions(ctx, entity.CampaignID)
	slog.Info("entity claimed",
		slog.String("entity_id", entityID),
		slog.String("user_id", userID),
		slog.String("campaign_id", entity.CampaignID),
	)
	return entity, nil
}

// AssignOwner sets or clears entity ownership, used by Owner/Scribe to
// reassign characters between players. Pass ownerUserID = nil to unclaim.
// Cross-campaign membership is validated at the handler before calling
// in; this function trusts the upstream auth chain.
func (s *entityService) AssignOwner(ctx context.Context, entityID string, ownerUserID *string) (*Entity, error) {
	entity, err := s.entities.FindByID(ctx, entityID)
	if err != nil {
		return nil, err
	}

	// Feature gate: owner reassignment is part of the Player Character
	// Claiming addon. When it is disabled the endpoint must be unreachable
	// even though the route is Scribe+ — the GM roster UI that drives it is
	// hidden while the addon is off, so a hand-rolled PUT is the only way in.
	// Mirrors ClaimEntity / CreateEntityType.
	if !s.isAddonEnabled(ctx, entity.CampaignID, AddonPlayerCharacterClaiming) {
		return nil, apperror.NewForbidden("player character claiming is not enabled for this campaign")
	}

	if err := s.refuseCompanionOwnerChange(ctx, entityID); err != nil {
		return nil, err
	}

	// No-op if the new value matches current.
	switch {
	case ownerUserID == nil && entity.OwnerUserID == nil:
		return entity, nil
	case ownerUserID != nil && entity.OwnerUserID != nil && *ownerUserID == *entity.OwnerUserID:
		return entity, nil
	}

	// Type guardrail: an owner may only be *assigned* to a character-shaped
	// type — the same gate ClaimEntity enforces — so a Scribe cannot stamp
	// ownership onto a Location (which would then surface in the target
	// player's Yours band, since ListByOwner is not visibility- or
	// type-filtered). Clearing ownership (nil) is always allowed so a stale
	// claim can be scrubbed regardless of the type's current claimable flag.
	if ownerUserID != nil {
		et, err := s.types.FindByID(ctx, entity.EntityTypeID)
		if err != nil {
			return nil, apperror.NewInternal(fmt.Errorf("loading entity type for owner assignment: %w", err))
		}
		if !isClaimableType(et) {
			return nil, apperror.NewBadRequest("only character entities can be assigned an owner")
		}
	}

	if err := s.entities.UpdateOwner(ctx, entityID, ownerUserID); err != nil {
		return nil, apperror.NewInternal(err)
	}

	entity.OwnerUserID = ownerUserID
	if ownerUserID != nil {
		entity.Playable = true // UpdateOwner marks it in the same statement.
	}
	s.publishEntity(ctx, "updated", entity.CampaignID, entityID, entity)
	// The hero's companions follow their new player (or lose theirs).
	_ = s.ReconcileCompanions(ctx, entity.CampaignID)
	slog.Info("entity owner reassigned",
		slog.String("entity_id", entityID),
		slog.String("campaign_id", entity.CampaignID),
		slog.Any("new_owner", ownerUserID),
	)
	return entity, nil
}

// SetPlayable marks or unmarks a character as one a player may play.
func (s *entityService) SetPlayable(ctx context.Context, campaignID, entityID string, playable bool) (*Entity, error) {
	entity, err := s.entities.FindByID(ctx, entityID)
	if err != nil {
		return nil, err
	}
	// A page from another campaign must look absent, not forbidden.
	if entity.CampaignID != campaignID {
		return nil, apperror.NewNotFound("entity not found")
	}
	if !s.isAddonEnabled(ctx, entity.CampaignID, AddonPlayerCharacterClaiming) {
		return nil, apperror.NewForbidden("player character claiming is not enabled for this campaign")
	}
	if entity.Playable == playable {
		return entity, nil
	}
	// Only marking is gated on type: a stale mark must stay removable even
	// after the type stops being claimable.
	if playable {
		// A companion is kept off the roster; marking it would make it a hero.
		if err := s.refuseCompanionOwnerChange(ctx, entityID); err != nil {
			return nil, err
		}
		et, err := s.types.FindByID(ctx, entity.EntityTypeID)
		if err != nil {
			return nil, apperror.NewInternal(fmt.Errorf("loading entity type for playable mark: %w", err))
		}
		if !isClaimableType(et) {
			return nil, apperror.NewBadRequest("only character entities can be marked playable")
		}
	}
	if err := s.entities.SetPlayable(ctx, entityID, playable); err != nil {
		return nil, apperror.NewInternal(err)
	}
	entity.Playable = playable
	s.publishEntity(ctx, "updated", entity.CampaignID, entityID, entity)
	return entity, nil
}

// ListRoster returns the entities of typeIDs on the Players list.
func (s *entityService) ListRoster(ctx context.Context, campaignID string, typeIDs []int, role int, userID string) ([]Entity, error) {
	list, err := s.entities.ListOnRoster(ctx, campaignID, typeIDs, role, userID)
	if err != nil {
		return nil, err
	}
	s.withoutKeptPictures(ctx, list, role, userID)
	// A companion is owned but is not a hero, and its owner and playable mark
	// are its hero's to set, so it is no roster entry.
	return s.dropCompanions(ctx, campaignID, list), nil
}

// SearchRoster returns the characters the Players finder offers.
func (s *entityService) SearchRoster(ctx context.Context, campaignID string, typeIDs []int, f RosterSearch, role int, userID string) ([]Entity, error) {
	f.Query = strings.TrimSpace(f.Query)
	list, err := s.entities.SearchRoster(ctx, campaignID, typeIDs, f, role, userID)
	if err != nil {
		return nil, err
	}
	s.withoutKeptPictures(ctx, list, role, userID)
	return s.dropCompanions(ctx, campaignID, list), nil
}

// AssignMap sets or clears entity.map_id. Pass mapID = nil to unassign.
//
// Enforces same-campaign integrity for non-nil mapIDs: the map must
// exist and live in the entity's campaign. Without this check, the FK
// alone would let a Scribe in campaign A point an entity at a map from
// campaign B (FK only enforces existence, not campaign scoping). The
// FK is still useful — it covers map-deletion cleanup via ON DELETE
// SET NULL — but cross-campaign IDOR is closed here.
func (s *entityService) AssignMap(ctx context.Context, entityID string, mapID *string) (*Entity, error) {
	entity, err := s.entities.FindByID(ctx, entityID)
	if err != nil {
		return nil, err
	}
	// No-op if the new value matches current.
	switch {
	case mapID == nil && entity.MapID == nil:
		return entity, nil
	case mapID != nil && entity.MapID != nil && *mapID == *entity.MapID:
		return entity, nil
	}

	if mapID != nil {
		exists, err := s.mapVerifier.MapExistsInCampaign(ctx, *mapID, entity.CampaignID)
		if err != nil {
			return nil, apperror.NewInternal(fmt.Errorf("verifying map: %w", err))
		}
		if !exists {
			// Same response for "doesn't exist" and "wrong campaign" —
			// don't leak existence of cross-campaign maps.
			return nil, apperror.NewNotFound("map not found in this campaign")
		}
	}

	if err := s.entities.UpdateMapID(ctx, entityID, mapID); err != nil {
		return nil, apperror.NewInternal(err)
	}

	entity.MapID = mapID
	s.publishEntity(ctx, "updated", entity.CampaignID, entityID, entity)
	slog.Info("entity map assigned",
		slog.String("entity_id", entityID),
		slog.String("campaign_id", entity.CampaignID),
		slog.Any("map_id", mapID),
	)
	return entity, nil
}

// BulkUpdateType changes the entity type for multiple entities. Validates
// the target type belongs to the campaign, verifies each entity is
// campaign-scoped, and publishes update events for WebSocket sync.
func (s *entityService) BulkUpdateType(ctx context.Context, campaignID string, entityIDs []string, typeID int) (int, error) {
	// Validate target entity type belongs to the campaign.
	et, err := s.types.FindByID(ctx, typeID)
	if err != nil {
		return 0, apperror.NewBadRequest("entity type not found")
	}
	if et.CampaignID != campaignID {
		return 0, apperror.NewBadRequest("entity type does not belong to this campaign")
	}

	updated := 0
	for _, entityID := range entityIDs {
		entity, err := s.entities.FindByID(ctx, entityID)
		if err != nil || entity.CampaignID != campaignID {
			continue // Skip entities that don't exist or belong to another campaign.
		}

		if err := s.entities.UpdateEntityType(ctx, entityID, typeID); err != nil {
			slog.Warn("bulk update type: failed to update entity",
				slog.String("entity_id", entityID),
				slog.Any("error", err),
			)
			continue
		}

		entity.EntityTypeID = typeID
		s.publishEntity(ctx, "updated", campaignID, entityID, entity)
		updated++
	}

	return updated, nil
}

// --- Listing and Search ---

// expandTypeIDsForListing returns the set of entity_type IDs to include when
// listing/searching entities under the given typeID. Under the sub-category-
// as-template model, a parent's listing aggregates entities from itself and
// all its child entity_types. Returns nil when typeID <= 0 (no filter).
//
// Errors from the child lookup are logged and swallowed — the caller falls
// back to the single typeID, preserving historical behavior rather than
// failing the whole list/search call.
func (s *entityService) expandTypeIDsForListing(ctx context.Context, typeID int) []int {
	if typeID <= 0 {
		return nil
	}
	typeIDs := []int{typeID}
	children, err := s.types.ListChildTypes(ctx, typeID)
	if err != nil {
		slog.Warn("listing child entity types for aggregation",
			slog.Int("parent_type_id", typeID),
			slog.Any("error", err),
		)
		return typeIDs
	}
	for _, c := range children {
		typeIDs = append(typeIDs, c.ID)
	}
	return typeIDs
}

// List returns entities with pagination, optional type filter, and visibility enforcement.
func (s *entityService) List(ctx context.Context, campaignID string, typeID int, role int, userID string, opts ListOptions) ([]Entity, int, error) {
	if opts.PerPage < 1 || opts.PerPage > 100 {
		opts.PerPage = 24
	}
	if opts.Page < 1 {
		opts.Page = 1
	}
	list, total, err := s.entities.ListByCampaign(ctx, campaignID, s.expandTypeIDsForListing(ctx, typeID), role, userID, opts)
	s.withoutKeptPictures(ctx, list, role, userID)
	return list, total, err
}

// ListRecent returns the most recently updated entities for a campaign dashboard.
func (s *entityService) ListRecent(ctx context.Context, campaignID string, role int, userID string, limit int) ([]Entity, error) {
	if limit < 1 || limit > 20 {
		limit = 8
	}
	list, err := s.entities.ListRecent(ctx, campaignID, role, userID, limit)
	s.withoutKeptPictures(ctx, list, role, userID)
	return list, err
}

// Search performs a text search on entity names with a minimum query length.
func (s *entityService) Search(ctx context.Context, campaignID, query string, typeID int, role int, userID string, opts ListOptions) ([]Entity, int, error) {
	q := strings.TrimSpace(query)
	if len(q) < 2 {
		return nil, 0, apperror.NewBadRequest("search query must be at least 2 characters")
	}
	if opts.PerPage < 1 || opts.PerPage > 100 {
		opts.PerPage = 24
	}
	if opts.Page < 1 {
		opts.Page = 1
	}
	closed, err := s.categoriesKeepingText(ctx, campaignID, role)
	if err != nil {
		return nil, 0, err
	}
	opts.TextClosedTypes = closed
	list, total, err := s.entities.Search(ctx, campaignID, q, s.expandTypeIDsForListing(ctx, typeID), role, userID, opts)
	s.withoutKeptPictures(ctx, list, role, userID)
	return list, total, err
}

// --- Entity Types ---

// GetEntityTypes returns all entity types for a campaign.
func (s *entityService) GetEntityTypes(ctx context.Context, campaignID string) ([]EntityType, error) {
	return s.types.ListByCampaign(ctx, campaignID)
}

// GetEntityTypeBySlug returns an entity type by campaign ID and slug.
func (s *entityService) GetEntityTypeBySlug(ctx context.Context, campaignID, slug string) (*EntityType, error) {
	return s.types.FindBySlug(ctx, campaignID, slug)
}

// GetEntityTypesByPresetCategory returns entity types created from a system
// preset with the given category (e.g., "item" for armory items).
func (s *entityService) GetEntityTypesByPresetCategory(ctx context.Context, campaignID, category string) ([]EntityType, error) {
	return s.types.ListByPresetCategory(ctx, campaignID, category)
}

// GetEntityTypeByID returns an entity type by its auto-increment ID.
func (s *entityService) GetEntityTypeByID(ctx context.Context, id int) (*EntityType, error) {
	return s.types.FindByID(ctx, id)
}

// CountByType returns entity counts per entity type for sidebar badges.
//
// Under the sub-category-as-template model, a parent entity_type's count
// includes entities stored under any of its child entity_types. This method
// fetches the raw per-type counts, then walks the entity_type tree to roll
// child counts into their parent. The parent still keeps its own direct
// count in the map (entities directly typed as the parent), but the value
// visible to the caller is the aggregate — which matches what the user
// sees on the parent's listing page.
func (s *entityService) CountByType(ctx context.Context, campaignID string, role int, userID string) (map[int]int, error) {
	counts, err := s.entities.CountByType(ctx, campaignID, role, userID)
	if err != nil {
		return nil, err
	}

	// Walk the entity type list once to find parent→child relationships and
	// roll up. If the lookup fails, return raw counts rather than failing the
	// badge render — unaggregated counts are better than no counts.
	types, err := s.types.ListByCampaign(ctx, campaignID)
	if err != nil {
		slog.Warn("listing entity types for count aggregation",
			slog.String("campaign_id", campaignID),
			slog.Any("error", err),
		)
		return counts, nil
	}
	for _, t := range types {
		if t.ParentTypeID == nil {
			continue
		}
		if cnt, ok := counts[t.ID]; ok {
			counts[*t.ParentTypeID] += cnt
		}
	}
	return counts, nil
}

// --- Entity Type CRUD ---

// maxEntityTypeSlugAttempts caps slug deduplication iterations for entity types.
const maxEntityTypeSlugAttempts = 100

// CreateEntityType validates input and creates a new entity type in a campaign.
func (s *entityService) CreateEntityType(ctx context.Context, campaignID string, input CreateEntityTypeInput) (*EntityType, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return nil, apperror.NewBadRequest("entity type name is required")
	}
	if len(name) > 100 {
		return nil, apperror.NewBadRequest("entity type name must be at most 100 characters")
	}

	namePlural := strings.TrimSpace(input.NamePlural)
	if namePlural == "" {
		// Auto-pluralize when not provided. Naive +s doubled the s on
		// names already ending in 's' ("Maps" → "Mapss") which then
		// surfaced verbatim on the dashboard category cards. Detect
		// the s-ending case and use the name unchanged so the cards
		// don't say "Mapss". Doesn't cover irregular plurals (Mouse →
		// Mice) — author can supply name_plural explicitly when the
		// default is wrong.
		namePlural = autoPluralize(name)
	}
	if len(namePlural) > 100 {
		return nil, apperror.NewBadRequest("entity type plural name must be at most 100 characters")
	}

	icon, err := sanitize.ValidateIcon(input.Icon)
	if err != nil {
		return nil, err
	}
	if icon == "" {
		icon = "fa-circle" // Default icon.
	}

	color := strings.TrimSpace(input.Color)
	if color == "" {
		color = "#6b7280" // Default gray.
	}
	if !hexColorPattern.MatchString(color) {
		return nil, apperror.NewBadRequest("color must be a valid hex value like #ff0000")
	}

	// Generate a unique slug scoped to the campaign.
	slug, err := s.generateEntityTypeSlug(ctx, campaignID, name)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("generating entity type slug: %w", err))
	}

	// Get the next sort order.
	maxOrder, err := s.types.MaxSortOrder(ctx, campaignID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("querying max sort order: %w", err))
	}

	// Set preset category if provided (from system manifest presets). The
	// Adventures marker hides a category from players, so only EnsureAdventures
	// may set it: a manifest or request naming it would otherwise hide a
	// category without the owner meaning to.
	var presetCategory *string
	if input.PresetCategory == PresetCategoryAdventures {
		return nil, apperror.NewBadRequest("that category is reserved for Adventures, which every campaign is given when it is made")
	}
	if input.PresetCategory != "" {
		presetCategory = &input.PresetCategory
	}

	// Validate parent type if provided (sub-type hierarchy).
	var parent *EntityType
	if input.ParentTypeID != nil {
		parent, err = s.types.FindByID(ctx, *input.ParentTypeID)
		if err != nil {
			return nil, apperror.NewBadRequest("parent entity type not found")
		}
		if parent.CampaignID != campaignID {
			return nil, apperror.NewBadRequest("parent entity type belongs to a different campaign")
		}
		// Prevent deep nesting: parent must be a top-level type.
		if parent.ParentTypeID != nil {
			return nil, apperror.NewBadRequest("sub-types cannot be nested more than one level deep")
		}
		if parent.DMOnly() {
			return nil, apperror.NewBadRequest(errNoKindsInAdventures)
		}
	}

	// Player-character sub-types are gated behind the Player Character
	// Claiming addon. Creating one while the addon is off would
	// mint a claimable type the campaign has no claim flow for — reject with a
	// clear pointer to the toggle. With the addon on, default claimable=true
	// (unless the caller set it explicitly) so the type is immediately
	// claimable without a second step.
	pcType := isPlayerCharacterType(input.PresetCategory, slug)
	if pcType && !s.isAddonEnabled(ctx, campaignID, AddonPlayerCharacterClaiming) {
		return nil, apperror.NewBadRequest(
			`enable the "Player Character Claiming" addon for this campaign before creating a Player Character type`)
	}
	// Single-owner guard: the "Player Characters" sub-category is owned and
	// premade by the addon — reject a manual attempt to create a SECOND one (the
	// premake only runs when none exists, so it is unaffected). Generic across
	// systems; no system names.
	if pcType {
		existing, lerr := s.types.ListByCampaign(ctx, campaignID)
		if lerr != nil {
			return nil, apperror.NewInternal(fmt.Errorf("listing entity types: %w", lerr))
		}
		for i := range existing {
			ep := ""
			if existing[i].PresetCategory != nil {
				ep = *existing[i].PresetCategory
			}
			if isPlayerCharacterType(ep, existing[i].Slug) {
				return nil, apperror.NewConflict(
					`a "Player Characters" category already exists — it is provided by the Player Character addon; you don't need to create another`)
			}
		}
	}
	claimable := input.Claimable
	if pcType && claimable == nil {
		defaultClaimable := true
		claimable = &defaultClaimable
	}

	// Player characters default to the dynamic character-sheet surface (the "big
	// widget"); everything else gets the standard two-column layout. Owners can
	// re-arrange either in the layout editor afterwards.
	layout := NewCategoryLayout()
	if pcType {
		layout = CharacterLayout()
	}
	// A creature type shows the game system's creature panels (a stat block)
	// from the start, and a sub-type shows the panels where its parent does.
	layout = withCreaturePanels(EntityType{Slug: slug, PresetCategory: presetCategory}, layout)
	inherits := parent != nil && !pcType && layoutPlacesBlock(parent.Layout, BlockSystemPanels)
	if inherits && !layoutPlacesBlock(layout, BlockSystemPanels) {
		layout = insertAfterTitle(layout, TemplateBlock{ID: "blk-system-panels", Type: BlockSystemPanels})
	}

	et := &EntityType{
		CampaignID:     campaignID,
		Slug:           slug,
		Name:           name,
		NamePlural:     namePlural,
		Icon:           icon,
		Color:          color,
		PresetCategory: presetCategory,
		ParentTypeID:   input.ParentTypeID,
		Claimable:      claimable,
		Fields:         normalizeTypeFields(input.Fields),
		Layout:         layout,
		SortOrder:      maxOrder + 1,
		IsDefault:      false,
		Enabled:        true,
	}

	if err := s.types.Create(ctx, et); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("creating entity type: %w", err))
	}

	slog.Info("entity type created",
		slog.Int("entity_type_id", et.ID),
		slog.String("campaign_id", campaignID),
		slog.String("slug", et.Slug),
		slog.String("name", name),
	)

	s.events.PublishEntityTypeEvent("created", campaignID, et)

	// Auto-add the new entity type to the sidebar config so it appears
	// immediately without requiring a manual sidebar edit. Sub-category
	// entity_types (ParentTypeID != nil) are template variants, not
	// navigable collections, so they never get a sidebar entry — they
	// surface through the +New picker on the parent instead.
	if et.ParentTypeID == nil {
		if err := s.sidebarAdder.AddEntityTypeToSidebar(ctx, campaignID, et.ID); err != nil {
			slog.Warn("failed to auto-add entity type to sidebar",
				slog.Int("entity_type_id", et.ID),
				slog.String("campaign_id", campaignID),
				slog.Any("error", err),
			)
			// Non-fatal: entity type was created successfully, sidebar can be
			// updated manually by the user.
		}
	}

	return et, nil
}

// UpdateEntityType validates input and updates an existing entity type.
func (s *entityService) UpdateEntityType(ctx context.Context, id int, input UpdateEntityTypeInput) (*EntityType, error) {
	et, err := s.types.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	restrictedBefore := restrictedFieldSet(et.Fields)

	// Load-merge-write: `et` is the stored row, so an absent key keeps its
	// value and only what the caller sent can change.
	name := strings.TrimSpace(input.Name.Val(et.Name))
	if name == "" {
		return nil, apperror.NewBadRequest("entity type name is required")
	}
	if len(name) > 100 {
		return nil, apperror.NewBadRequest("entity type name must be at most 100 characters")
	}

	namePlural := et.NamePlural
	if input.NamePlural.Present() {
		namePlural = strings.TrimSpace(input.NamePlural.Val(et.NamePlural))
		if namePlural == "" {
			// Same s-ending guard as Create — see autoPluralize for the
			// rationale. Reached only when the caller sent an empty plural.
			namePlural = autoPluralize(name)
		}
	}
	if len(namePlural) > 100 {
		return nil, apperror.NewBadRequest("entity type plural name must be at most 100 characters")
	}

	icon := et.Icon
	if input.Icon.Present() {
		icon, err = sanitize.ValidateIcon(input.Icon.Val(et.Icon))
		if err != nil {
			return nil, err
		}
		if icon == "" {
			icon = "fa-circle"
		}
	}

	color := strings.TrimSpace(input.Color.Val(et.Color))
	if color == "" {
		color = et.Color // Keep existing color if not provided.
	}
	if !hexColorPattern.MatchString(color) {
		return nil, apperror.NewBadRequest("color must be a valid hex value like #ff0000")
	}

	// Same rule as pages: keep the slug when the new name maps to it.
	if name != et.Name && !slugMatchesName(et.Slug, name) {
		slug, err := s.generateEntityTypeSlug(ctx, et.CampaignID, name)
		if err != nil {
			return nil, apperror.NewInternal(fmt.Errorf("generating entity type slug: %w", err))
		}
		et.Slug = slug
	}

	et.Name = name
	et.NamePlural = namePlural
	et.Icon = icon
	et.Color = color
	et.NewPagesHiddenSetting = input.NewPagesHidden.Ptr(et.NewPagesHiddenSetting)

	// Update fields if provided.
	if input.Fields != nil {
		if err := s.checkFieldKinds(ctx, et.CampaignID, input.Fields); err != nil {
			return nil, err
		}
		et.Fields = input.Fields
	}

	// Handle parent type changes.
	if input.ClearParent {
		et.ParentTypeID = nil
	} else if input.ParentTypeID != nil {
		if *input.ParentTypeID == et.ID {
			return nil, apperror.NewBadRequest("entity type cannot be its own parent")
		}
		parent, err := s.types.FindByID(ctx, *input.ParentTypeID)
		if err != nil {
			return nil, apperror.NewBadRequest("parent entity type not found")
		}
		if parent.CampaignID != et.CampaignID {
			return nil, apperror.NewBadRequest("parent entity type belongs to a different campaign")
		}
		if parent.ParentTypeID != nil {
			return nil, apperror.NewBadRequest("sub-types cannot be nested more than one level deep")
		}
		if parent.DMOnly() {
			return nil, apperror.NewBadRequest(errNoKindsInAdventures)
		}
		et.ParentTypeID = input.ParentTypeID
	}

	// Apply an explicit claimable change; nil preserves the stored value
	// (et was loaded with the current claimable via FindByID).
	if input.Claimable != nil {
		et.Claimable = input.Claimable
	}

	if err := s.types.Update(ctx, et); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("updating entity type: %w", err))
	}
	// A field may have become GM-only or owner-only, or stopped being.
	if restrictedFieldSet(et.Fields) != restrictedBefore {
		s.reindexCategorySearch(ctx, et.ID)
	}

	slog.Info("entity type updated",
		slog.Int("entity_type_id", et.ID),
		slog.String("name", name),
	)

	s.events.PublishEntityTypeEvent("updated", et.CampaignID, et)
	return et, nil
}

// ReconcileEntityTypeFields additively merges newly-declared schema fields into
// an existing entity type and persists the result. A system
// package can gain character fields (e.g. backstory, abilities) after a campaign
// already created the type, and those existing types — the heroes already in
// play — must pick up the new fields without being recreated (which would orphan
// every entity under them).
//
// Additive and idempotent by construction (see mergeNewFields): only declared
// fields whose Key is absent are appended; existing fields and their order are
// never touched, and nothing is removed. So this is safe to run on every system
// enable/update. A no-op (no missing fields) returns 0 without writing. Returns
// the number of fields added.
func (s *entityService) ReconcileEntityTypeFields(ctx context.Context, typeID int, declared []FieldDefinition) (int, error) {
	if len(declared) == 0 {
		return 0, nil
	}

	et, err := s.types.FindByID(ctx, typeID)
	if err != nil {
		return 0, err
	}

	merged, added := mergeNewFields(et.Fields, declared)
	if len(added) == 0 {
		return 0, nil // already up to date — no write.
	}

	// Reuse UpdateEntityType so validation, slug stability, and the "updated"
	// event all stay in one place. Naming only Fields leaves the rest of the
	// type untouched.
	if _, err := s.UpdateEntityType(ctx, typeID, UpdateEntityTypeInput{
		Fields:    merged,
		Claimable: et.Claimable, // nil preserves stored value; non-nil re-sets the same.
	}); err != nil {
		return 0, err
	}

	slog.Info("entity type fields reconciled from system preset",
		slog.Int("entity_type_id", typeID),
		slog.Int("fields_added", len(added)),
	)
	return len(added), nil
}

// presetCategoryCharacter is the system preset category whose sheet renders on
// character pages.
const presetCategoryCharacter = "character"

// AdoptDefaultCharacterType exists because real characters live in the seeded
// "Characters" type, so a system's sheet (bound by preset category) must land
// there rather than on a second, empty type. It refuses a Characters type that
// already has a preset category: that is someone's earlier choice.
func (s *entityService) AdoptDefaultCharacterType(ctx context.Context, campaignID, category string, declared []FieldDefinition) (*EntityType, error) {
	chars, err := s.types.FindBySlug(ctx, campaignID, DefaultCharacterTypeSlug)
	if err != nil {
		if apperror.SafeCode(err) == http.StatusNotFound {
			return nil, nil // the campaign deleted its Characters type
		}
		return nil, err
	}
	if chars.ParentTypeID != nil || (chars.PresetCategory != nil && *chars.PresetCategory != "") {
		return nil, nil
	}
	if err := s.types.AdoptPresetCategory(ctx, chars.ID, category, nil); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("adopting preset category: %w", err))
	}
	if _, err := s.ReconcileEntityTypeFields(ctx, chars.ID, declared); err != nil {
		return nil, err
	}
	// Reload so the caller and the "updated" event see the stored row.
	updated, err := s.types.FindByID(ctx, chars.ID)
	if err != nil {
		return nil, err
	}
	s.events.PublishEntityTypeEvent("updated", updated.CampaignID, updated)
	return updated, nil
}

// ReconcileCharacterPresetHome heals campaigns where a system's character type
// was created beside "Characters" before AdoptDefaultCharacterType existed. It
// only acts when the duplicate holds no pages at all (any visibility, plus the
// Trash) and "Characters" has no preset category; anything else is logged and
// left for the owner, because moving pages between types is not this
// reconciler's call (MoveCharacterPresetHome is the owner's step). It never
// deletes: the duplicate is disabled so it can be re-enabled.
func (s *entityService) ReconcileCharacterPresetHome(ctx context.Context) (int, error) {
	all, err := s.types.ListAll(ctx)
	if err != nil {
		return 0, fmt.Errorf("listing entity types for character preset home: %w", err)
	}
	byCampaign := make(map[string][]EntityType)
	for _, t := range all {
		byCampaign[t.CampaignID] = append(byCampaign[t.CampaignID], t)
	}

	changed := 0
	for campaignID, types := range byCampaign {
		chars, dupe, why := characterHomePair(types)
		if chars == nil || dupe == nil {
			if why != "" {
				slog.Info("character preset home: "+why+"; leaving the types alone",
					slog.String("campaign_id", campaignID))
			}
			continue
		}

		pages, err := s.countAllPagesOfType(ctx, campaignID, dupe.ID)
		if err != nil {
			slog.Warn("character preset home: counting pages failed",
				slog.String("campaign_id", campaignID), slog.Any("error", err))
			continue
		}
		if pages > 0 {
			slog.Info("character preset home: system character type holds pages; the owner can move them from the player-character setup page",
				slog.String("campaign_id", campaignID), slog.Int("characters_type_id", chars.ID),
				slog.Int("system_type_id", dupe.ID), slog.Int("pages", pages))
			continue
		}

		if _, err := s.ReconcileEntityTypeFields(ctx, chars.ID, dupe.Fields); err != nil {
			slog.Warn("character preset home: merging fields failed",
				slog.String("campaign_id", campaignID), slog.Any("error", err))
			continue
		}
		if err := s.types.AdoptPresetCategory(ctx, chars.ID, presetCategoryCharacter, &dupe.ID); err != nil {
			slog.Warn("character preset home: moving the preset category failed",
				slog.String("campaign_id", campaignID), slog.Any("error", err))
			continue
		}
		slog.Info("character preset home: sheet moved onto Characters; empty system type disabled",
			slog.String("campaign_id", campaignID), slog.Int("characters_type_id", chars.ID),
			slog.Int("disabled_type_id", dupe.ID))
		if updated, err := s.types.FindByID(ctx, chars.ID); err == nil {
			s.events.PublishEntityTypeEvent("updated", campaignID, updated)
		}
		changed++
	}
	return changed, nil
}

// characterHomePair finds the campaign's top-level "Characters" type and the
// one system character type whose sheet could move onto it: carrying the
// "character" preset, top-level or directly under Characters, with no
// sub-categories of its own. A nil pair with a reason means a candidate exists
// but the shape is ambiguous, so it is left for the owner.
func characterHomePair(types []EntityType) (chars, dupe *EntityType, why string) {
	for i := range types {
		if types[i].ParentTypeID == nil && types[i].Slug == DefaultCharacterTypeSlug {
			chars = &types[i]
		}
	}
	if chars == nil {
		return nil, nil, ""
	}
	var dupes []*EntityType
	for i := range types {
		t := &types[i]
		if t.ID != chars.ID && t.PresetCategory != nil && *t.PresetCategory == presetCategoryCharacter &&
			(t.ParentTypeID == nil || *t.ParentTypeID == chars.ID) {
			dupes = append(dupes, t)
		}
	}
	switch {
	case len(dupes) == 0:
		return nil, nil, ""
	case chars.PresetCategory != nil && *chars.PresetCategory != "":
		return nil, nil, "Characters already has a preset category"
	case len(dupes) > 1:
		return nil, nil, "more than one system character type"
	}
	for i := range types {
		if types[i].ParentTypeID != nil && *types[i].ParentTypeID == dupes[0].ID {
			return nil, nil, "the system character type has sub-categories"
		}
	}
	return chars, dupes[0], ""
}

// CharacterHomeCandidate reports the system character type whose pages the
// owner can move into "Characters", with its page count (Trash included), or
// nil when there is none.
func (s *entityService) CharacterHomeCandidate(ctx context.Context, campaignID string) (*CharacterHomeMove, error) {
	types, err := s.types.ListByCampaign(ctx, campaignID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("listing entity types: %w", err))
	}
	chars, dupe, _ := characterHomePair(types)
	if chars == nil || dupe == nil {
		return nil, nil
	}
	pages, err := s.countAllPagesOfType(ctx, campaignID, dupe.ID)
	if err != nil {
		return nil, err
	}
	return &CharacterHomeMove{FromTypeID: dupe.ID, FromName: dupe.NamePlural, ToTypeID: chars.ID,
		ToName: chars.NamePlural, Pages: pages}, nil
}

// MoveCharacterPresetHome is the owner's step for what ReconcileCharacterPresetHome
// will not do on its own: it moves every page of the system character type into
// "Characters", gives Characters the type's fields and the system's sheet, and
// disables the emptied type (never deletes it). A campaign with nothing to move
// is a no-op, so a replay is harmless.
func (s *entityService) MoveCharacterPresetHome(ctx context.Context, campaignID string) (CharacterHomeMove, error) {
	types, err := s.types.ListByCampaign(ctx, campaignID)
	if err != nil {
		return CharacterHomeMove{}, apperror.NewInternal(fmt.Errorf("listing entity types: %w", err))
	}
	chars, dupe, why := characterHomePair(types)
	if why != "" {
		return CharacterHomeMove{}, apperror.NewConflict("Couldn't move the characters automatically: " + why + ".")
	}
	if chars == nil || dupe == nil {
		return CharacterHomeMove{NoOp: true}, nil
	}
	if _, err := s.ReconcileEntityTypeFields(ctx, chars.ID, dupe.Fields); err != nil {
		return CharacterHomeMove{}, err
	}
	// The pages were claimable where they were, so an explicit "not
	// claimable" on Characters would strand their claims.
	if chars.Claimable != nil && !*chars.Claimable && isClaimableType(dupe) {
		on := true
		if _, err := s.UpdateEntityType(ctx, chars.ID, UpdateEntityTypeInput{Claimable: &on}); err != nil {
			return CharacterHomeMove{}, err
		}
	}
	moved, err := s.types.MovePagesAndAdoptPresetCategory(ctx, campaignID, dupe.ID, chars.ID, presetCategoryCharacter)
	if err != nil {
		return CharacterHomeMove{}, apperror.NewInternal(err)
	}
	slog.Info("character preset home: owner moved the system character pages onto Characters",
		slog.String("campaign_id", campaignID), slog.Int("characters_type_id", chars.ID),
		slog.Int("disabled_type_id", dupe.ID), slog.Int64("pages", moved))
	for _, id := range []int{chars.ID, dupe.ID} {
		if updated, err := s.types.FindByID(ctx, id); err == nil {
			s.events.PublishEntityTypeEvent("updated", campaignID, updated)
		}
	}
	return CharacterHomeMove{FromTypeID: dupe.ID, FromName: dupe.NamePlural, ToTypeID: chars.ID,
		ToName: chars.NamePlural, Pages: int(moved)}, nil
}

// countAllPagesOfType counts a type's pages at every visibility plus its Trash.
func (s *entityService) countAllPagesOfType(ctx context.Context, campaignID string, typeID int) (int, error) {
	counts, err := s.entities.CountByType(ctx, campaignID, 3, "")
	if err != nil {
		return 0, apperror.NewInternal(fmt.Errorf("counting entities by type: %w", err))
	}
	trashed := 0
	if s.safety != nil {
		if trashed, err = s.safety.CountTrashedByType(ctx, typeID); err != nil {
			return 0, apperror.NewInternal(err)
		}
	}
	return counts[typeID] + trashed, nil
}

// DeleteEntityType removes an entity type if no entities reference it.
func (s *entityService) DeleteEntityType(ctx context.Context, id int) error {
	et, err := s.types.FindByID(ctx, id)
	if err != nil {
		return err
	}

	// Check if any entities use this type. Count with Owner role (3) to include
	// all entities regardless of visibility.
	counts, err := s.entities.CountByType(ctx, et.CampaignID, 3, "")
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("counting entities by type: %w", err))
	}

	if count, ok := counts[id]; ok && count > 0 {
		return apperror.NewConflict(fmt.Sprintf("cannot delete entity type: %d entities still use it", count))
	}

	// Pages in the Trash still belong to the kind; deleting it would take them
	// with it before anyone could restore them.
	if s.safety != nil {
		trashed, err := s.safety.CountTrashedByType(ctx, id)
		if err != nil {
			return apperror.NewInternal(err)
		}
		if trashed > 0 {
			return apperror.NewConflict(fmt.Sprintf("cannot delete entity type: %d of its pages are in the Trash; restore them or wait until they expire", trashed))
		}
	}

	if err := s.types.Delete(ctx, id); err != nil {
		return apperror.NewInternal(fmt.Errorf("deleting entity type: %w", err))
	}

	slog.Info("entity type deleted",
		slog.Int("entity_type_id", id),
		slog.String("campaign_id", et.CampaignID),
		slog.String("name", et.Name),
	)

	s.events.PublishEntityTypeEvent("deleted", et.CampaignID, et)
	return nil
}

// generateEntityTypeSlug creates a unique slug for an entity type within a campaign.
// If the base slug is taken, appends -2, -3, etc. After maxEntityTypeSlugAttempts,
// falls back to a random suffix.
func (s *entityService) generateEntityTypeSlug(ctx context.Context, campaignID, name string) (string, error) {
	base := Slugify(name)
	slug := base

	for i := 2; i < maxEntityTypeSlugAttempts+2; i++ {
		exists, err := s.types.SlugExists(ctx, campaignID, slug)
		if err != nil {
			return "", fmt.Errorf("checking entity type slug: %w", err)
		}
		if !exists {
			return slug, nil
		}
		slug = fmt.Sprintf("%s-%d", base, i)
	}

	// Fallback: append random suffix to guarantee uniqueness.
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generating random slug suffix: %w", err)
	}
	return fmt.Sprintf("%s-%s", base, hex.EncodeToString(b)), nil
}

// Layout validation limits.
const (
	maxLayoutRows   = 20
	maxLayoutCols   = 4
	maxLayoutBlocks = 10
	gridWidth       = 12
)

// isValidBlockType checks the block registry for allowed block types.
// Falls back to a minimal hardcoded set if no registry is configured (tests).
func (s *entityService) isValidBlockType(blockType string) bool {
	if s.blockRegistry != nil {
		return s.blockRegistry.IsValid(blockType)
	}
	// Fallback for tests that don't wire a registry.
	return defaultBlockTypes[blockType]
}

// isSingletonBlockType checks the block registry for blocks declared as
// max-one-per-layout. Returns false (no singleton constraints) if no
// registry is wired — tests don't need to exercise this path.
func (s *entityService) isSingletonBlockType(blockType string) bool {
	if s.blockRegistry == nil {
		return false
	}
	return s.blockRegistry.IsSingleton(blockType)
}

// tileSizesFor returns the tile-size lookup for a layout being saved to an
// entity type, or nil when the layout has no tile section or no registry is
// wired. Extension widgets declare their sizes per campaign, so the entity
// type is read to find its campaign; layouts without tiles skip that read.
func (s *entityService) tileSizesFor(ctx context.Context, entityTypeID int, layout EntityTypeLayout) tilegrid.SizesFunc {
	if s.blockRegistry == nil {
		return nil
	}
	hasTiles := false
	for _, row := range layout.Rows {
		if row.Kind == tilegrid.KindTiles {
			hasTiles = true
			break
		}
	}
	if !hasTiles {
		return nil
	}
	campaignID := ""
	if et, err := s.types.FindByID(ctx, entityTypeID); err == nil && et != nil {
		campaignID = et.CampaignID
	}
	return func(blockType string, config map[string]any) []string {
		return s.blockRegistry.TileSizesFor(ctx, campaignID, blockType, config)
	}
}

// defaultBlockTypes is used when no block registry is set (e.g., unit tests).
var defaultBlockTypes = map[string]bool{
	"title": true, "image": true, "entry": true,
	"attributes": true, "details": true, "divider": true,
	"posts": true, "tags": true, "relations": true,
	"shop_inventory": true, "inventory": true, "text_block": true,
}

// maxLayoutSize is the maximum allowed size for serialized layout JSON (100KB).
const maxLayoutSize = 102400

// ValidateLayout checks that a layout conforms to structural constraints.
// The optional isValidBlock callback validates block types; if nil, block
// type validation is skipped (useful for layout presets where block
// availability is campaign-dependent). The optional isSingletonBlock
// callback identifies block types that may only appear once per layout
// (e.g., map_editor — see BlockMeta.Singleton); if nil, the singleton
// check is skipped. The optional tileSizes callback reports the sizes a
// block type can take as a tile (BlockMeta.TileSizes); if nil, a tile
// section's types and size membership are not checked, only its shape.
//
// Error messages are written for the *user* in the Customizer:
// concise, no internal IDs, no block-system jargon. The save toast
// surfaces them verbatim, so they're the operator's
// only feedback when a save fails.
func ValidateLayout(layout EntityTypeLayout, isValidBlock func(string) bool, isSingletonBlock func(string) bool, tileSizes tilegrid.SizesFunc) error {
	if len(layout.Rows) > maxLayoutRows {
		return apperror.NewBadRequest(fmt.Sprintf("Layout has too many rows (max %d). Remove a row before saving.", maxLayoutRows))
	}

	seenBlockIDs := make(map[string]bool)
	singletonCount := make(map[string]int) // type → count, for friendly multi-instance error
	blockLabels := make(map[string]string) // type → "Map" for the error message; populated lazily
	for rowIdx, row := range layout.Rows {
		if strings.TrimSpace(row.ID) == "" {
			return apperror.NewBadRequest("A row in this layout has lost its ID. Reload the page and try again.")
		}
		if err := tilegrid.ValidateKind(rowIdx+1, row.Kind); err != nil {
			return err
		}
		if row.Kind == tilegrid.KindTiles {
			// Unknown types are reported before sizes, so a removed block
			// says so instead of "can't be a tile".
			for _, t := range row.Tiles {
				if isValidBlock != nil && !isValidBlock(t.Type) {
					return apperror.NewBadRequest(fmt.Sprintf("This layout contains an unknown block type (%q). It may have been removed or its addon disabled — delete the block and save again.", t.Type))
				}
				if isSingletonBlock != nil && isSingletonBlock(t.Type) {
					singletonCount[t.Type]++
					blockLabels[t.Type] = humanizeBlockType(t.Type)
				}
			}
			if err := tilegrid.ValidateSection(rowIdx+1, len(row.Columns) > 0, row.Tiles, seenBlockIDs, tileSizes); err != nil {
				return err
			}
			continue
		}
		if len(row.Tiles) > 0 {
			return apperror.NewBadRequest(fmt.Sprintf("Row %d has tiles but is not a tile section. Make it a tile section, or move the tiles out.", rowIdx+1))
		}
		if len(row.Columns) == 0 || len(row.Columns) > maxLayoutCols {
			return apperror.NewBadRequest(fmt.Sprintf("Row %d must have between 1 and %d columns.", rowIdx+1, maxLayoutCols))
		}

		totalWidth := 0
		for _, col := range row.Columns {
			if strings.TrimSpace(col.ID) == "" {
				return apperror.NewBadRequest("A column in this layout has lost its ID. Reload the page and try again.")
			}
			if col.Width < 1 || col.Width > gridWidth {
				return apperror.NewBadRequest(fmt.Sprintf("Row %d has a column with an invalid width — column widths must be between 1 and %d.", rowIdx+1, gridWidth))
			}
			totalWidth += col.Width

			if len(col.Blocks) > maxLayoutBlocks {
				return apperror.NewBadRequest(fmt.Sprintf("A column in row %d has too many blocks (max %d). Move some to another column.", rowIdx+1, maxLayoutBlocks))
			}
			for _, blk := range col.Blocks {
				if strings.TrimSpace(blk.ID) == "" {
					return apperror.NewBadRequest("A block in this layout has lost its ID. Reload the page and try again.")
				}
				if seenBlockIDs[blk.ID] {
					return apperror.NewBadRequest("The same block is in this layout twice. Reload the page and try the move again.")
				}
				seenBlockIDs[blk.ID] = true
				if isValidBlock != nil && !isValidBlock(blk.Type) {
					return apperror.NewBadRequest(fmt.Sprintf("This layout contains an unknown block type (%q). It may have been removed or its addon disabled — delete the block and save again.", blk.Type))
				}
				if isSingletonBlock != nil && isSingletonBlock(blk.Type) {
					singletonCount[blk.Type]++
					blockLabels[blk.Type] = humanizeBlockType(blk.Type)
				}
			}
		}
		if totalWidth != gridWidth {
			return apperror.NewBadRequest(fmt.Sprintf("Row %d has columns that don't fit (their widths add up to %d, but each row must total %d). Adjust the column widths and save again.", rowIdx+1, totalWidth, gridWidth))
		}
	}

	// Singleton enforcement — runs after the per-block loop so the error
	// names the type once even when 3+ instances are present.
	for blkType, n := range singletonCount {
		if n > 1 {
			return apperror.NewBadRequest(fmt.Sprintf("Only one %s block is allowed per layout. Remove the extra one and save again.", blockLabels[blkType]))
		}
	}
	return nil
}

// humanizeBlockType turns a block type slug into a human-friendly label
// for error messages ("map_editor" → "Map"). Strict slug→label
// transform — the registry has the real Label but exposing it from a
// non-receiver helper would tangle the import graph more than this
// warrants. Block-type slugs are stable so the heuristic is safe.
func humanizeBlockType(t string) string {
	if t == "" {
		return "this"
	}
	if t == "map_editor" {
		return "Map" // the block's on-screen name; the stored type keeps its old slug
	}
	parts := strings.Split(t, "_")
	for i, p := range parts {
		if p == "" {
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, " ")
}

// UpdateEntityTypeLayout validates and persists a new layout for an entity type.
// Accepts the new row/column/block format.
func (s *entityService) UpdateEntityTypeLayout(ctx context.Context, id int, layout EntityTypeLayout) error {
	if err := ValidateLayout(layout, s.isValidBlockType, s.isSingletonBlockType, s.tileSizesFor(ctx, id, layout)); err != nil {
		return err
	}

	layoutJSON, err := json.Marshal(layout)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("marshaling layout: %w", err))
	}

	if len(layoutJSON) > maxLayoutSize {
		return apperror.NewBadRequest("layout exceeds maximum size")
	}

	if err := s.types.UpdateLayout(ctx, id, string(layoutJSON)); err != nil {
		return err
	}

	slog.Info("entity type layout updated", slog.Int("entity_type_id", id))
	s.layoutSaved(ctx, id)
	return nil
}

// hexColorPattern validates CSS hex color values (#rgb or #rrggbb).
var hexColorPattern = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// UpdateEntityTypeColor validates and persists a new color for an entity type.
func (s *entityService) UpdateEntityTypeColor(ctx context.Context, id int, color string) error {
	color = strings.TrimSpace(color)
	if !hexColorPattern.MatchString(color) {
		return apperror.NewBadRequest("color must be a valid hex value like #ff0000")
	}
	return s.types.UpdateColor(ctx, id, color)
}

// UpdateEntityTypeDashboard updates the category dashboard description and
// pinned page IDs for an entity type.
func (s *entityService) UpdateEntityTypeDashboard(ctx context.Context, id int, description *string, pinnedIDs []string) error {
	if pinnedIDs == nil {
		pinnedIDs = []string{}
	}
	return s.types.UpdateDashboard(ctx, id, description, pinnedIDs)
}

// GetCategoryDashboardLayout returns the raw dashboard_layout JSON for an
// entity type. Returns nil when the type uses the default layout.
func (s *entityService) GetCategoryDashboardLayout(ctx context.Context, id int) (*string, error) {
	et, err := s.types.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return et.DashboardLayout, nil
}

// UpdateCategoryDashboardLayout validates and saves a custom dashboard layout
// for an entity type. Same validation rules as campaign dashboard layouts.
func (s *entityService) UpdateCategoryDashboardLayout(ctx context.Context, id int, layoutJSON string) error {
	var layout campaigns.DashboardLayout
	if err := json.Unmarshal([]byte(layoutJSON), &layout); err != nil {
		return apperror.NewBadRequest("invalid dashboard layout JSON")
	}
	if err := s.validateCategoryDashboardLayout(ctx, id, layout); err != nil {
		return err
	}
	return s.types.UpdateDashboardLayout(ctx, id, &layoutJSON)
}

// CheckCategoryDashboardLayout is the rules a category home's save meets,
// size included, for a caller that wants the answer before it writes.
func (s *entityService) CheckCategoryDashboardLayout(ctx context.Context, id int, layout campaigns.DashboardLayout) error {
	if err := s.validateCategoryDashboardLayout(ctx, id, layout); err != nil {
		return err
	}
	if b, err := json.Marshal(layout); err != nil || len(b) > maxLayoutSize {
		return apperror.NewBadRequest("the category home's layout is too big")
	}
	return nil
}

// validateCategoryDashboardLayout checks a category home's layout the way
// every save of one does.
func (s *entityService) validateCategoryDashboardLayout(ctx context.Context, id int, layout campaigns.DashboardLayout) error {
	if len(layout.Rows) > 50 {
		return apperror.NewBadRequest("dashboard layout cannot exceed 50 rows")
	}
	var sizesFor tilegrid.SizesFunc
	seenTileIDs := make(map[string]bool)
	for rowIdx, row := range layout.Rows {
		if err := tilegrid.ValidateKind(rowIdx+1, row.Kind); err != nil {
			return err
		}
		if row.Kind == tilegrid.KindTiles {
			if sizesFor == nil {
				sizesFor = s.tileSizesFor(ctx, id, EntityTypeLayout{Rows: []TemplateRow{{Kind: tilegrid.KindTiles}}})
			}
			for _, t := range row.Tiles {
				if !campaigns.ValidBlockTypes[t.Type] && !IsExtraCategoryBlock(t.Type) {
					return apperror.NewBadRequest(fmt.Sprintf("invalid block type: %s", t.Type))
				}
			}
			if err := tilegrid.ValidateSection(rowIdx+1, len(row.Columns) > 0, row.Tiles, seenTileIDs, sizesFor); err != nil {
				return err
			}
			continue
		}
		if len(row.Tiles) > 0 {
			return apperror.NewBadRequest("tiles belong in a tile section")
		}
		blockCount := 0
		for _, col := range row.Columns {
			if col.Width < 1 || col.Width > 12 {
				return apperror.NewBadRequest("column width must be between 1 and 12")
			}
			blockCount += len(col.Blocks)
			for _, block := range col.Blocks {
				if !campaigns.ValidBlockTypes[block.Type] && !IsExtraCategoryBlock(block.Type) {
					return apperror.NewBadRequest(fmt.Sprintf("invalid block type: %s", block.Type))
				}
			}
		}
		if blockCount > 20 {
			return apperror.NewBadRequest("a row cannot have more than 20 blocks")
		}
	}
	return nil
}

// ResetCategoryDashboardLayout removes the custom dashboard layout for an
// entity type, reverting it to the hardcoded default.
func (s *entityService) ResetCategoryDashboardLayout(ctx context.Context, id int) error {
	return s.types.UpdateDashboardLayout(ctx, id, nil)
}

// --- Per-Entity Permissions ---

// GetEntityPermissions returns all permission grants for an entity.
func (s *entityService) GetEntityPermissions(ctx context.Context, entityID string) ([]EntityPermission, error) {
	return s.permissions.ListByEntity(ctx, entityID)
}

// DropUserGrants takes the named people's view grants off a page whatever its
// visibility, so a hidden page doesn't return to someone who lost it meanwhile.
func (s *entityService) DropUserGrants(ctx context.Context, entityID string, userIDs []string) error {
	if len(userIDs) == 0 {
		return nil
	}
	if err := s.permissions.DropUserGrants(ctx, entityID, userIDs); err != nil {
		return apperror.NewInternal(err)
	}
	return nil
}

// SetEntityPermissions replaces all permission grants and updates visibility mode.
// When visibility is "default" and not private, existing custom permissions are
// cleared; when private they are kept, unread, for the page to be shown again.
// When visibility is "custom", the provided grants are validated and stored.
//
// Stage failures preserve typed AppError causes (e.g. NotFound when
// UpdateVisibility hits a row deleted by a concurrent client) so the
// wire response surfaces the actual category rather than smothering
// every sub-error as generic Internal; wrapPermissionError in
// permissions_api.go has the rationale.
func (s *entityService) SetEntityPermissions(ctx context.Context, entityID string, input SetPermissionsInput) error {
	entity, err := s.entities.FindByID(ctx, entityID)
	if err != nil {
		return err
	}

	switch input.Visibility {
	case VisibilityDefault:
		// Hiding a page that is or was shared with chosen people keeps them for
		// when it is shown again. Dropping them would let the next reveal open
		// it to every player. Choosing "everyone" is what clears the list.
		if input.IsPrivate && (entity.Visibility == VisibilityCustom || s.heldShared(ctx, entity)) {
			if err := s.permissions.HideShared(ctx, entityID); err != nil {
				return wrapPermissionError(ctx, "hiding a shared page", err)
			}
			entity.IsPrivate = true
			break
		}
		// Switch to legacy mode: update is_private, clear custom permissions.
		before := *entity
		entity.changedFrom = &before
		entity.IsPrivate = input.IsPrivate
		entity.UpdatedAt = time.Now().UTC()
		entity.searchFields = s.searchFieldsOf(ctx, entity.EntityTypeID, entity.FieldOverrides, entity.FieldsData)
		if err := s.entities.Update(ctx, entity); err != nil {
			return wrapPermissionError(ctx, "updating entity privacy", err)
		}
		// Visibility switches before the grants are cleared, so the switch
		// can tell whether every player could already see the page.
		if err := s.permissions.UpdateVisibility(ctx, entityID, VisibilityDefault); err != nil {
			return wrapPermissionError(ctx, "switching visibility to default", err)
		}
		if err := s.permissions.DeleteByEntity(ctx, entityID); err != nil {
			return wrapPermissionError(ctx, "clearing existing grants", err)
		}

	case VisibilityCustom:
		// Validate grants.
		for i, g := range input.Permissions {
			if !ValidSubjectType(g.SubjectType) {
				return apperror.NewBadRequest(fmt.Sprintf("permission %d: invalid subject type %q", i, g.SubjectType))
			}
			if !ValidPermission(g.Permission) {
				return apperror.NewBadRequest(fmt.Sprintf("permission %d: invalid permission %q", i, g.Permission))
			}
			if g.SubjectID == "" {
				return apperror.NewBadRequest(fmt.Sprintf("permission %d: subject_id is required", i))
			}
		}

		if err := s.permissions.SetPermissions(ctx, entityID, input.Permissions); err != nil {
			return wrapPermissionError(ctx, "writing grant rows", err)
		}
		if err := s.permissions.UpdateVisibility(ctx, entityID, VisibilityCustom); err != nil {
			return wrapPermissionError(ctx, "switching visibility to custom", err)
		}

	default:
		return apperror.NewBadRequest(fmt.Sprintf("invalid visibility mode %q", input.Visibility))
	}

	slog.Info("entity permissions updated",
		slog.String("entity_id", entityID),
		slog.String("visibility", string(input.Visibility)),
		slog.Int("grants", len(input.Permissions)),
	)

	// Reflect the new visibility on the in-memory entity before broadcasting so
	// WebSocket clients (e.g. the Foundry module) receive the NEW state. The
	// entity fetched above carries the OLD visibility from the DB; the switch
	// above only called repo helpers (UpdateVisibility / Update) without updating
	// the struct. We patch both Visibility and IsPrivate here so the published
	// payload is consistent with what a subsequent GetEntityPermissions call
	// would return.
	//
	// For VisibilityDefault the IsPrivate field was already set on the entity at
	// the top of that case branch, so only Visibility needs setting here.
	entity.Visibility = input.Visibility
	// The grant writes stamp updated_at in SQL, so the struct above carries
	// the pre-save timestamp. Take the stored one for the broadcast; a client
	// that compares versions would otherwise see the save as stale. Only the
	// timestamp is copied: the fields above are already the saved values.
	if fresh, err := s.entities.FindByID(ctx, entityID); err == nil {
		entity.UpdatedAt = fresh.UpdatedAt
	} else {
		slog.Warn("re-read after permission change failed; broadcasting the pre-save entity",
			slog.String("entity_id", entityID), slog.Any("error", err))
	}
	s.publishEntity(ctx, "updated", entity.CampaignID, entityID, entity)

	return nil
}

// CheckEntityAccess resolves whether a user can view/edit a specific entity.
// For "default" visibility, a private page is the owner's and Co-DMs' alone.
// For "custom" visibility, queries entity_permissions.
// A page either mode keeps closed still opens, to view only, for whoever its
// tags are shared with.
// Owners always have full access.
func (s *entityService) CheckEntityAccess(ctx context.Context, entityID string, role int, userID string) (*EffectivePermission, error) {
	// Owners always have full access.
	if role >= permissions.RoleOwner {
		return &EffectivePermission{CanView: true, CanEdit: true}, nil
	}

	entity, err := s.entities.FindByID(ctx, entityID)
	if err != nil {
		return nil, err
	}

	// A page of a DM-only category (Adventures) is closed below Owner whatever
	// its own visibility or grants say. Checked before either mode, and a type
	// that cannot be read fails closed: the page is then unknown, not shown.
	et, terr := s.types.FindByID(ctx, entity.EntityTypeID)
	if terr != nil || et.DMOnly() {
		return &EffectivePermission{}, nil
	}

	ep := &EffectivePermission{}
	if entity.Visibility == VisibilityCustom {
		if ep, err = s.permissions.GetEffectivePermission(ctx, entityID, role, userID); err != nil {
			return nil, err
		}
	} else if !entity.IsPrivate {
		// A private page is the owner's and Co-DMs' alone, who returned above;
		// a Scribe sees what players see and edits only that.
		ep.CanView = true
		ep.CanEdit = role >= permissions.RoleScribe
	}
	if ep.CanView {
		return ep, nil
	}

	// A page can still be shared through its tags, which the owner's page
	// settings say in words. The lists' own rule answers, so a page they show
	// a reader is one that reader can open. It never adds the right to edit.
	shown, err := s.entities.FilterViewableEntityIDs(ctx, entity.CampaignID, []string{entity.ID}, role, userID)
	if err != nil {
		return nil, err
	}
	ep.CanView = shown[entity.ID]
	return ep, nil
}

// FilterViewableEntityIDs returns the subset of entityIDs (scoped to campaignID)
// that a viewer with the given role + userID may view, applying the canonical
// visibility policy. Batched — one query, no N+1. Exposed for the entity widgets
// (relation lists, relations graph) so they can hide private-entity targets/nodes
// without touching the entities repo directly (plugin-isolation).
func (s *entityService) FilterViewableEntityIDs(ctx context.Context, campaignID string, entityIDs []string, role int, userID string) (map[string]bool, error) {
	return s.entities.FilterViewableEntityIDs(ctx, campaignID, entityIDs, role, userID)
}

// --- Seeder ---

// SeedDefaults seeds the default entity types for a campaign. This method
// satisfies the campaigns.EntityTypeSeeder interface.
func (s *entityService) SeedDefaults(ctx context.Context, campaignID string) error {
	return s.types.SeedDefaults(ctx, campaignID)
}

// SeedGenre seeds genre-specific entity types for a campaign. If the genre
// is empty or "standard", falls back to SeedDefaults. Otherwise uses the
// genre preset definitions from genre_presets.go.
func (s *entityService) SeedGenre(ctx context.Context, campaignID string, genre string) error {
	if genre == "" || genre == "standard" {
		return s.SeedDefaults(ctx, campaignID)
	}
	preset := FindGenrePreset(genre)
	if preset == nil {
		return s.SeedDefaults(ctx, campaignID)
	}
	return s.types.SeedFromTypes(ctx, campaignID, preset.Types)
}

// --- Helpers ---

// maxSlugAttempts caps slug deduplication iterations to prevent DoS from
// adversarial name collisions (e.g., creating "test", "test-2" ... "test-N").
const maxSlugAttempts = 100

// uniqueSuffixPattern matches the "-2" / "-<hex>" tail generateSlug appends.
var uniqueSuffixPattern = regexp.MustCompile(`^-(\d+|[0-9a-f]{8})$`)

// slugMatchesName reports whether current is already the slug name produces,
// either exactly or with the uniqueness suffix generateSlug added to it.
func slugMatchesName(current, name string) bool {
	base := Slugify(name)
	if current == base {
		return true
	}
	return strings.HasPrefix(current, base) && uniqueSuffixPattern.MatchString(current[len(base):])
}

// generateSlug creates a unique slug for an entity within a campaign.
// If the base slug is taken, appends -2, -3, etc. After maxSlugAttempts,
// falls back to a random suffix.
func (s *entityService) generateSlug(ctx context.Context, campaignID, name string) (string, error) {
	base := Slugify(name)
	slug := base

	for i := 2; i < maxSlugAttempts+2; i++ {
		exists, err := s.entities.SlugExists(ctx, campaignID, slug)
		if err != nil {
			return "", fmt.Errorf("checking slug: %w", err)
		}
		if !exists {
			return slug, nil
		}
		slug = fmt.Sprintf("%s-%d", base, i)
	}

	// Fallback: append random suffix to guarantee uniqueness.
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generating random slug suffix: %w", err)
	}
	return fmt.Sprintf("%s-%s", base, hex.EncodeToString(b)), nil
}

// ListEntityNames returns lightweight name entries for all visible entities
// in a campaign, including aliases. Used by the auto-linking feature in the editor.
func (s *entityService) ListEntityNames(ctx context.Context, campaignID string, role int, userID string) ([]EntityNameEntry, error) {
	return s.entities.ListNames(ctx, campaignID, role, userID)
}

// GetAliases returns all aliases for a given entity.
func (s *entityService) GetAliases(ctx context.Context, entityID string) ([]EntityAlias, error) {
	aliases, err := s.entities.ListAliases(ctx, entityID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("listing aliases: %w", err))
	}
	return aliases, nil
}

// SetAliases replaces an entity's aliases. Validates count (max 10) and
// length (2-200 chars per alias). Trims whitespace and deduplicates.
func (s *entityService) SetAliases(ctx context.Context, entityID string, aliases []string) error {
	// Trim and deduplicate.
	seen := make(map[string]bool, len(aliases))
	cleaned := make([]string, 0, len(aliases))
	for _, a := range aliases {
		a = strings.TrimSpace(a)
		lower := strings.ToLower(a)
		if a == "" || seen[lower] {
			continue
		}
		seen[lower] = true
		cleaned = append(cleaned, a)
	}

	if len(cleaned) > MaxAliasesPerEntity {
		return apperror.NewBadRequest(fmt.Sprintf("maximum %d aliases allowed", MaxAliasesPerEntity))
	}
	for _, a := range cleaned {
		if len(a) < MinAliasLength || len(a) > MaxAliasLength {
			return apperror.NewBadRequest(fmt.Sprintf("alias must be %d-%d characters", MinAliasLength, MaxAliasLength))
		}
	}

	if err := s.entities.SetAliases(ctx, entityID, cleaned); err != nil {
		return apperror.NewInternal(fmt.Errorf("setting aliases: %w", err))
	}
	slog.Info("entity aliases updated", slog.String("entity_id", entityID), slog.Int("count", len(cleaned)))
	return nil
}

// GetBacklinksWithSnippets returns backlink entities with context snippets
// showing text around the @mention. Builds on the existing GetBacklinks by
// extracting snippets from each referencing entity's entry_html. Only a safe
// summary of each linking entity is returned (BacklinkEntity), never its raw
// content; for canSeeGM=false the snippet is extracted from GM-secret-stripped
// HTML, and a linking page whose only mention was inside that secret is
// dropped entirely rather than shown with an empty snippet.
func (s *entityService) GetBacklinksWithSnippets(ctx context.Context, campaignID, entityID string, role int, userID string, canSeeGM bool) ([]BacklinkEntry, error) {
	backlinks, err := s.entities.FindBacklinks(ctx, campaignID, entityID, role, userID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("finding backlinks: %w", err))
	}

	if !canSeeGM {
		backlinks = s.withoutKeptText(ctx, backlinks)
	}

	needle := `data-mention-id="` + entityID + `"`
	entries := make([]BacklinkEntry, 0, len(backlinks))
	for _, bl := range backlinks {
		html := bl.EntryHTML
		if !canSeeGM && html != nil {
			stripped := sanitize.StripSecretsHTML(*html)
			html = &stripped
			// FindBacklinks matched the mention in the page's RAW entry_html,
			// which may have been inside the secret span just removed. If so,
			// the only link to this page's target lived in GM-only content —
			// omit the entry entirely for such a viewer rather than
			// showing a bare "referenced by" row with an empty snippet.
			if !strings.Contains(*html, needle) {
				continue
			}
			// The snippet quotes the text around the mention, so a mention of
			// another page this viewer can't open would show its name.
			if _, err := s.HideUnviewableMentions(ctx, campaignID, role, userID, html); err != nil {
				continue
			}
		}
		snippet := extractMentionSnippet(html, entityID)
		entries = append(entries, BacklinkEntry{
			Entity: BacklinkEntity{
				ID:        bl.ID,
				Name:      bl.Name,
				TypeName:  bl.TypeName,
				TypeSlug:  bl.TypeSlug,
				TypeIcon:  bl.TypeIcon,
				TypeColor: bl.TypeColor,
			},
			Snippet: snippet,
		})
	}
	return entries, nil
}

// PagesLinkingNote lists the visible pages that link a note; see the
// interface. The secret check reads the stored HTML the way the entry route
// strips it for the same viewer.
func (s *entityService) PagesLinkingNote(ctx context.Context, campaignID, noteID string, role int, userID string, seesSecrets bool) ([]Entity, error) {
	pages, err := s.entities.FindPagesLinkingNote(ctx, campaignID, noteID, role, userID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("finding pages linking a note: %w", err))
	}
	if seesSecrets {
		return pages, nil
	}
	needle := `data-note-id="` + noteID + `"`
	pages = s.withoutKeptText(ctx, pages)
	out := pages[:0]
	for _, p := range pages {
		if p.EntryHTML != nil && strings.Contains(sanitize.StripSecretsHTML(*p.EntryHTML), needle) {
			out = append(out, p)
		}
	}
	return out, nil
}

// PagesLinkingHref lists the visible pages that link one of hrefs; see the
// interface. It asks for one page more than limit so a full list can say
// there is more, and reads the stored HTML as the entry route strips it for
// the same viewer.
func (s *entityService) PagesLinkingHref(ctx context.Context, campaignID string, hrefs []string, role int, userID string, seesSecrets bool, limit int) ([]Entity, bool, error) {
	pages, err := s.entities.FindPagesLinkingHref(ctx, campaignID, hrefs, role, userID, limit+1)
	if err != nil {
		return nil, false, apperror.NewInternal(fmt.Errorf("finding pages linking a target: %w", err))
	}
	more := len(pages) > limit
	if more {
		pages = pages[:limit]
	}
	if seesSecrets {
		return pages, more, nil
	}
	pages = s.withoutKeptText(ctx, pages)
	out := pages[:0]
	for _, p := range pages {
		if p.EntryHTML == nil {
			continue
		}
		open := sanitize.StripSecretsHTML(*p.EntryHTML)
		for _, h := range hrefs {
			if strings.Contains(open, `href="`+h+`"`) {
				out = append(out, p)
				break
			}
		}
	}
	return out, more, nil
}

// mentionIDPattern matches data-mention-id="<uuid>" attributes in entry_html.
var mentionIDPattern = regexp.MustCompile(`data-mention-id="([a-f0-9-]+)"`)

// mentionTargets lists the pages a page's text names, once each, leaving out
// the page itself. For a viewer who does not see inline secrets the text is
// read the way the entry route strips it, so a name that appears only inside
// a secret is not a link they can know of.
func mentionTargets(sourceID, entryHTML string, seesSecrets bool) []string {
	if !seesSecrets {
		entryHTML = sanitize.StripSecretsHTML(entryHTML)
	}
	var targets []string
	seen := make(map[string]bool)
	for _, match := range mentionIDPattern.FindAllStringSubmatch(entryHTML, -1) {
		id := match[1]
		if id == sourceID || seen[id] {
			continue
		}
		seen[id] = true
		targets = append(targets, id)
	}
	return targets
}

// GetMentionGraph returns the @mention links across a campaign and the pages
// at their ends; see the interface. The pages are looked up for the same
// viewer as the links, and a link is kept only when both of its pages came
// back, so every link a caller draws has two named, visible ends.
func (s *entityService) GetMentionGraph(ctx context.Context, campaignID string, role int, userID string, seesSecrets bool) (*MentionGraph, error) {
	sources, err := s.entities.FindMentionSources(ctx, campaignID, role, userID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("finding mention sources: %w", err))
	}

	var kept map[string]bool
	if !seesSecrets {
		pages := make([]*Entity, len(sources))
		for i, src := range sources {
			pages[i] = &Entity{ID: src.ID, EntityTypeID: src.EntityTypeID, OwnerUserID: src.OwnerUserID, Playable: src.Playable}
		}
		kept = s.KeptFromPlayers(ctx, entryBlock, pages...)
	}

	var found []MentionLink
	var ids []string
	listed := make(map[string]bool)
	list := func(id string) {
		if !listed[id] {
			listed[id] = true
			ids = append(ids, id)
		}
	}
	for _, src := range sources {
		if kept[src.ID] {
			continue
		}
		for _, target := range mentionTargets(src.ID, src.EntryHTML, seesSecrets) {
			found = append(found, MentionLink{SourceEntityID: src.ID, TargetEntityID: target})
			list(src.ID)
			list(target)
		}
	}

	graph := &MentionGraph{Pages: map[string]MentionPage{}}
	if len(found) == 0 {
		return graph, nil
	}
	pages, err := s.entities.FindMentionPages(ctx, campaignID, ids, role, userID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("finding mention pages: %w", err))
	}
	for _, l := range found {
		src, okSrc := pages[l.SourceEntityID]
		dst, okDst := pages[l.TargetEntityID]
		if !okSrc || !okDst {
			continue
		}
		graph.Links = append(graph.Links, l)
		graph.Pages[src.ID] = src
		graph.Pages[dst.ID] = dst
	}
	return graph, nil
}

// extractMentionSnippet returns ~120 characters of plain text around the
// first mention of entityID. Tags are stripped from the whole document before
// any window is cut: cutting raw HTML first can split a long mention anchor,
// whose unterminated tag the tag stripper cannot see and so shows as markup.
func extractMentionSnippet(html *string, entityID string) string {
	if html == nil || *html == "" {
		return ""
	}
	idx := strings.Index(*html, `data-mention-id="`+entityID+`"`)
	if idx < 0 {
		return ""
	}
	tagStart := strings.LastIndex((*html)[:idx], "<")
	if tagStart < 0 {
		tagStart = idx
	}
	before := []rune(htmlToPlain((*html)[:tagStart]))
	after := []rune(htmlToPlain((*html)[tagStart:]))

	const lead, total = 60, 120
	clipped := false
	if len(before) > lead {
		before = before[len(before)-lead:]
		// Start on a word, not half way through one.
		if sp := strings.IndexRune(string(before), ' '); sp >= 0 {
			before = []rune(string(before)[sp+1:])
		}
		clipped = true
	}
	plain := string(before)
	if len(before) > 0 {
		plain += " "
	}
	plain += string(after)
	plain = strings.TrimSpace(plain)
	if r := []rune(plain); len(r) > total {
		cut := strings.LastIndex(string(r[:total]), " ")
		if cut < 40 {
			cut = len(string(r[:total]))
		}
		plain = plain[:cut] + "…"
	}
	if clipped {
		plain = "…" + plain
	}
	return plain
}

// blockTagRegex matches tags that separate words visually, so the text on
// either side keeps a space between it once tags are gone.
var blockTagRegex = regexp.MustCompile(`(?i)</?(p|div|br|li|ul|ol|h[1-6]|tr|td|th|blockquote|section)\b[^>]*>`)

// htmlToPlain turns an HTML fragment into one line of readable text: tags
// gone, entities decoded, whitespace collapsed.
func htmlToPlain(s string) string {
	s = blockTagRegex.ReplaceAllString(s, " ")
	s = gohtml.UnescapeString(stripHTMLTags(s))
	return strings.Join(strings.Fields(s), " ")
}

var htmlTagRegex = regexp.MustCompile(`<[^>]*>`)

// blockEndRegex matches the end of a line of text: without a space there, a
// heading's last word and the next paragraph's first are indexed as one word,
// which no search finds and a snippet shows run together.
var blockEndRegex = regexp.MustCompile(`(?i)</(?:p|h[1-6]|li|blockquote|pre|td|th|div|summary)>|<br\s*/?>`)

// stripHTMLTags removes HTML tags from a string, leaving only text content.
func stripHTMLTags(s string) string {
	return htmlTagRegex.ReplaceAllString(s, "")
}

// buildSearchText creates the denormalized search text for an entity by
// combining stripped HTML entry content with flattened custom field values.
// Used to populate the search_text column for FULLTEXT search.
//
// search_text is one shared column matched for every viewer regardless of
// role, so it holds only what every reader of the page may see: GM secret
// text is stripped, mention link text (the mentioned page's name, which some
// readers may not be allowed to see) is dropped, and fieldsData must already
// be searchableFields. Stripping here rather than at query time means a
// player's search can't match a word they could never read.
//
// The column holds searchTextMaxBytes, so a very long page's entry text is
// cut to fit beside its field values: search misses the page's last words
// rather than the save failing.
func buildSearchText(entryHTML string, fieldsData map[string]any) string {
	var parts []string
	for _, v := range fieldsData {
		switch val := v.(type) {
		case string:
			if val != "" {
				parts = append(parts, val)
			}
		case float64:
			parts = append(parts, fmt.Sprintf("%g", val))
		}
	}
	values := cutBytes(strings.Join(parts, " "), searchTextMaxBytes)
	if entryHTML == "" {
		return values
	}
	entry := stripHTMLTags(blockEndRegex.ReplaceAllString(sanitize.DropMentionText(sanitize.StripSecretsHTML(entryHTML)), " $0"))
	if values == "" {
		return cutBytes(entry, searchTextMaxBytes)
	}
	room := searchTextMaxBytes - len(values) - 1
	if room <= 0 {
		return values
	}
	return cutBytes(entry, room) + " " + values
}

// searchTextMaxBytes is what the search_text TEXT column holds.
const searchTextMaxBytes = 65535

// cutBytes shortens s to at most limit bytes without splitting a character.
func cutBytes(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	return s[:limit]
}

// searchableFields is the part of a page's field values search may index:
// GM-only and owner-only values stay out, as they do from a player's copy of
// the page. A field added to just this page counts like a category field.
func searchableFields(fields map[string]any, typeFields []FieldDefinition, overrides *FieldOverrides) map[string]any {
	return FilterRestrictedFields(fields, RestrictionDefs(typeFields, overrides), false, false)
}

// searchFieldsOf loads the page's category and returns its searchableFields.
// If the category can't be read no value is indexed, since nothing then
// says which values are restricted.
func (s *entityService) searchFieldsOf(ctx context.Context, typeID int, overrides *FieldOverrides, fields map[string]any) map[string]any {
	if len(fields) == 0 {
		return nil
	}
	et, err := s.types.FindByID(ctx, typeID)
	if err != nil || et == nil {
		return nil
	}
	return searchableFields(fields, et.Fields, overrides)
}

// reindexCategorySearch recomputes search_text for one category's pages
// after its fields change, so a value that just became GM-only or owner-only
// stops matching searches now rather than at the next restart. A failure is
// logged; the boot reindex finishes the job.
func (s *entityService) reindexCategorySearch(ctx context.Context, typeID int) {
	if n, err := ReindexSearchText(ctx, s.entities, s.types, typeID); err != nil {
		slog.Warn("entities: category search_text reindex failed",
			slog.Int("entity_type_id", typeID), slog.Int("rewritten", n), slog.Any("error", err))
	}
}

// restrictedFieldSet names, in order, the fields whose values only some
// readers see, so a change to which fields those are can be spotted.
func restrictedFieldSet(defs []FieldDefinition) string {
	var keys []string
	for _, d := range defs {
		if d.GMOnly {
			keys = append(keys, "gm:"+d.Key)
		} else if d.OwnerOnly {
			keys = append(keys, "owner:"+d.Key)
		}
	}
	sort.Strings(keys)
	return strings.Join(keys, ",")
}

// refreshPageSearch recomputes one page's search_text from its stored text
// and fields. A failure is logged; the boot reindex finishes the job.
func (s *entityService) refreshPageSearch(ctx context.Context, entityID string) {
	store, ok := s.entities.(SearchTextReindexStore)
	if !ok {
		return
	}
	e, err := s.entities.FindByID(ctx, entityID)
	if err != nil || e == nil {
		return
	}
	html := ""
	if e.EntryHTML != nil {
		html = *e.EntryHTML
	}
	text := buildSearchText(html, s.searchFieldsOf(ctx, e.EntityTypeID, e.FieldOverrides, e.FieldsData))
	if err := store.SetSearchText(ctx, entityID, text); err != nil {
		slog.Warn("entities: page search_text refresh failed",
			slog.String("entity_id", entityID), slog.Any("error", err))
	}
}

// generateUUID creates a new v4 UUID string using crypto/rand.
// Panics if the system entropy source fails, as this indicates a
// catastrophic system problem that would compromise all security.
func generateUUID() string {
	uuid := make([]byte, 16)
	if _, err := rand.Read(uuid); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	uuid[6] = (uuid[6] & 0x0f) | 0x40 // Version 4
	uuid[8] = (uuid[8] & 0x3f) | 0x80 // Variant RFC 4122
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		uuid[0:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:16])
}

// autoPluralize returns a default plural form of name for entity-type
// creation when the operator didn't supply name_plural explicitly.
// Trivial heuristics — not a full English pluralizer:
//   - Empty stays empty.
//   - Names ending in 's' (case-insensitive) stay unchanged so "Maps"
//     doesn't become "Mapss" (the bug operators reported on dashboard
//     category cards).
//   - Everything else gets a literal 's' appended.
//
// Irregular plurals (Mouse → Mice, Person → People) need the operator
// to fill in name_plural in the entity-type form. The heuristic only
// has to NOT make things visibly worse than the user's input.
func autoPluralize(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	last := name[len(name)-1]
	if last == 's' || last == 'S' {
		return name
	}
	return name + "s"
}

// HealAutoPluralizedTypes walks entity_types and corrects name_plural
// values that the legacy auto-pluralize default produced as
// "<name-ending-in-s> + s" (e.g., "Maps" → "Mapss"). Idempotent —
// rows that already have a sane plural are skipped at the WHERE
// clause. Runs once at startup as a best-effort cleanup; failures
// are logged but don't block boot.
//
// Conservative match: only renames rows where
//
//	LOWER(name) ends in 's' AND LOWER(name_plural) = LOWER(name) || 's'
//
// so a legitimate "Bus" → "Buses" stays put (the plural isn't just
// name + s) and a user-set "Mapss" stays put if it doesn't match
// the bad-default pattern.
func (s *entityService) HealAutoPluralizedTypes(ctx context.Context) (int, error) {
	if s.types == nil {
		return 0, nil
	}
	healer, ok := s.types.(interface {
		HealDoubledPluralS(ctx context.Context) (int, error)
	})
	if !ok {
		// Repository doesn't implement the heal — non-fatal, no-op.
		return 0, nil
	}
	return healer.HealDoubledPluralS(ctx)
}

// SyncFieldGMFlags re-stamps FieldDefinition.GMOnly on stored entity types
// from a (preset-category → field-key → gm_only) map. When a system manifest
// newly marks a field gm_only (e.g. Draw Steel's gm_notes), preset
// application only stamps NEW types, so this walks every existing type whose
// preset category is in the map and flips the flag on any field whose key
// the manifest marks. Core stays system-agnostic — it applies whatever flags
// the app-built map carries, no system-specific keys here. Only the fields
// column is written (never layout_json), so this never races the layout
// backfills. Idempotent — a type is written only when a flag actually
// changes. Best-effort per row.
func (s *entityService) SyncFieldGMFlags(ctx context.Context, gmByCategory map[string]map[string]bool) (int, error) {
	return s.syncFieldFlag(ctx, gmByCategory, "gm-flag",
		func(f *FieldDefinition) bool { return f.GMOnly },
		func(f *FieldDefinition, v bool) { f.GMOnly = v },
	)
}

// SyncFieldOwnerOnlyFlags is SyncFieldGMFlags's counterpart for
// FieldDefinition.OwnerOnly: same (preset-category → field-key → owner_only)
// map shape, same idempotent per-type walk via the shared syncFieldFlag
// helper, different flag.
func (s *entityService) SyncFieldOwnerOnlyFlags(ctx context.Context, ownerOnlyByCategory map[string]map[string]bool) (int, error) {
	return s.syncFieldFlag(ctx, ownerOnlyByCategory, "owner-only-flag",
		func(f *FieldDefinition) bool { return f.OwnerOnly },
		func(f *FieldDefinition, v bool) { f.OwnerOnly = v },
	)
}

// SyncFieldPlay converges FieldDefinition.Play on stored entity types the same
// way SyncFieldGMFlags converges gm_only, so a system update that adds or
// changes play blocks reaches types created before it. A nil block in the map
// clears the field's stored play; a key absent from the map is left alone.
func (s *entityService) SyncFieldPlay(ctx context.Context, playByCategory map[string]map[string]*FieldPlay) (int, error) {
	if s.types == nil || len(playByCategory) == 0 {
		return 0, nil
	}
	types, err := s.types.ListAll(ctx)
	if err != nil {
		return 0, fmt.Errorf("listing entity types for play sync: %w", err)
	}
	updated := 0
	for i := range types {
		et := &types[i]
		if et.PresetCategory == nil || *et.PresetCategory == "" {
			continue
		}
		want, ok := playByCategory[*et.PresetCategory]
		if !ok {
			continue
		}
		changed := false
		for j := range et.Fields {
			wantPlay, has := want[et.Fields[j].Key]
			if has && !reflect.DeepEqual(et.Fields[j].Play, wantPlay) {
				et.Fields[j].Play = wantPlay
				changed = true
			}
		}
		if !changed {
			continue
		}
		fieldsJSON, mErr := json.Marshal(et.Fields)
		if mErr != nil {
			slog.Warn("play sync: failed to marshal fields",
				slog.Int("entity_type_id", et.ID), slog.Any("error", mErr))
			continue
		}
		if uErr := s.types.UpdateFieldsSchema(ctx, et.ID, string(fieldsJSON)); uErr != nil {
			slog.Warn("play sync: failed to update fields",
				slog.Int("entity_type_id", et.ID), slog.Any("error", uErr))
			continue
		}
		updated++
	}
	return updated, nil
}

// SyncFieldChecks converges FieldDefinition.Min, Max, JSONList and Formula on stored
// entity types so AI Import's range checks reach categories created before a
// system declared them. A key absent from the map is left alone.
func (s *entityService) SyncFieldChecks(ctx context.Context, checksByCategory map[string]map[string]FieldChecks) (int, error) {
	if s.types == nil || len(checksByCategory) == 0 {
		return 0, nil
	}
	types, err := s.types.ListAll(ctx)
	if err != nil {
		return 0, fmt.Errorf("listing entity types for field check sync: %w", err)
	}
	updated := 0
	for i := range types {
		et := &types[i]
		if et.PresetCategory == nil || *et.PresetCategory == "" {
			continue
		}
		want, ok := checksByCategory[*et.PresetCategory]
		if !ok {
			continue
		}
		changed := false
		for j := range et.Fields {
			c, has := want[et.Fields[j].Key]
			if !has {
				continue
			}
			f := &et.Fields[j]
			if !reflect.DeepEqual(f.Min, c.Min) || !reflect.DeepEqual(f.Max, c.Max) || f.JSONList != c.JSONList || f.Formula != c.Formula {
				f.Min, f.Max, f.JSONList, f.Formula = c.Min, c.Max, c.JSONList, c.Formula
				changed = true
			}
		}
		if !changed {
			continue
		}
		fieldsJSON, mErr := json.Marshal(et.Fields)
		if mErr != nil {
			slog.Warn("field check sync: failed to marshal fields",
				slog.Int("entity_type_id", et.ID), slog.Any("error", mErr))
			continue
		}
		if uErr := s.types.UpdateFieldsSchema(ctx, et.ID, string(fieldsJSON)); uErr != nil {
			slog.Warn("field check sync: failed to update fields",
				slog.Int("entity_type_id", et.ID), slog.Any("error", uErr))
			continue
		}
		updated++
	}
	return updated, nil
}

// syncFieldFlag is the shared walk behind SyncFieldGMFlags and
// SyncFieldOwnerOnlyFlags: it re-stamps ONE boolean FieldDefinition flag
// (selected via get/set) on stored entity types from a (preset-category →
// field-key → desired value) map. logLabel only distinguishes log lines
// between the two callers. See SyncFieldGMFlags's doc for the full
// convergence rationale — identical here, just parameterized on the flag.
func (s *entityService) syncFieldFlag(
	ctx context.Context,
	byCategory map[string]map[string]bool,
	logLabel string,
	get func(*FieldDefinition) bool,
	set func(*FieldDefinition, bool),
) (int, error) {
	if s.types == nil || len(byCategory) == 0 {
		return 0, nil
	}
	types, err := s.types.ListAll(ctx)
	if err != nil {
		return 0, fmt.Errorf("listing entity types for %s sync: %w", logLabel, err)
	}

	updated := 0
	for i := range types {
		et := &types[i]
		if et.PresetCategory == nil || *et.PresetCategory == "" {
			continue
		}
		want, ok := byCategory[*et.PresetCategory]
		if !ok {
			continue
		}
		changed := false
		for j := range et.Fields {
			if wantVal, has := want[et.Fields[j].Key]; has && get(&et.Fields[j]) != wantVal {
				set(&et.Fields[j], wantVal)
				changed = true
			}
		}
		if !changed {
			continue
		}
		fieldsJSON, mErr := json.Marshal(et.Fields)
		if mErr != nil {
			slog.Warn(logLabel+" sync: failed to marshal fields",
				slog.Int("entity_type_id", et.ID), slog.Any("error", mErr))
			continue
		}
		if uErr := s.types.UpdateFieldsSchema(ctx, et.ID, string(fieldsJSON)); uErr != nil {
			slog.Warn(logLabel+" sync: failed to update fields",
				slog.Int("entity_type_id", et.ID), slog.Any("error", uErr))
			continue
		}
		s.reindexCategorySearch(ctx, et.ID)
		updated++
	}
	return updated, nil
}

// isEditorDoc reports whether an entry body is editor JSON (a JSON object)
// rather than HTML or plain text. A bare JSON scalar such as "2024" is page
// text, not a document.
func isEditorDoc(entry string) bool {
	return strings.HasPrefix(entry, "{") && json.Valid([]byte(entry))
}

// splitBodyText turns text a client sent into the pair of columns that hold
// it. The document column only accepts editor JSON, so plain HTML (how the
// sync API's clients send text) leaves it empty and the editor opens the HTML
// copy. Editor JSON is kept as sent and rendered here, since no browser editor
// produced the HTML alongside it.
func splitBodyText(text string) (doc, html *string) {
	body := text
	if isEditorDoc(text) {
		doc = &text
		body = ""
		if rendered, ok := editordoc.ToHTML(text); ok {
			body = rendered
		}
	}
	sanitized := sanitize.HTML(body)
	return doc, &sanitized
}

// maxShopGoodName is the longest name a shop good page is made with.
const maxShopGoodName = 200

// EnsureShopGood finds or makes the shop good page for a name. Two shops
// selling the same good share one page, found by name within the campaign's
// shop goods only: an ordinary page with the same name is never taken over,
// so a Director's own "Healing Potion" page is never turned into a good.
func (s *entityService) EnsureShopGood(ctx context.Context, campaignID, userID string, typeID int, name string, hiddenFromPlayers bool) (*Entity, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, apperror.NewBadRequest("A good needs a name.")
	}
	if len(name) > maxShopGoodName {
		return nil, apperror.NewBadRequest("A good's name can be at most 200 characters.")
	}
	existing, err := s.entities.FindShopGoodByName(ctx, campaignID, name)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	if existing != nil {
		// Who may see an existing good follows its listings, not this one:
		// ReconcileShopGoodVisibility runs when the listing is written.
		return existing, nil
	}
	return s.Create(ctx, campaignID, userID, CreateEntityInput{
		Name: name, EntityTypeID: typeID, IsPrivate: hiddenFromPlayers, PrivacyChosen: true, ShopGood: true,
	})
}

// ReconcileShopGoodVisibility makes a shop good page hidden from players
// unless at least one public listing sells it: used only by Director-only
// listings it stays hidden, and when the last public listing goes it is
// hidden again. Any other page is left alone.
func (s *entityService) ReconcileShopGoodVisibility(ctx context.Context, campaignID, entityID string, publicListings int) error {
	e, err := s.entities.FindByID(ctx, entityID)
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == http.StatusNotFound {
			return nil
		}
		return err
	}
	if e.CampaignID != campaignID || !e.ShopGood {
		return nil
	}
	wantPrivate := publicListings == 0
	if e.IsPrivate == wantPrivate {
		return nil
	}
	if !wantPrivate && s.permissions != nil {
		if back, err := s.permissions.ShowShared(ctx, entityID); err != nil || back {
			return err
		}
	}
	if err := s.entities.UpdatePrivate(ctx, entityID, wantPrivate); err != nil {
		return apperror.NewInternal(err)
	}
	return nil
}

// SetShopGood changes the shop good mark. Who may is decided by the route.
func (s *entityService) SetShopGood(ctx context.Context, campaignID, entityID string, shopGood bool) error {
	if err := s.entities.SetShopGood(ctx, campaignID, entityID, shopGood); err != nil {
		return err
	}
	e, err := s.entities.FindByID(ctx, entityID)
	if err != nil {
		return nil
	}
	if shopGood {
		// Sync may already hold the page from before it became a shop good;
		// tell it the page is gone from its world.
		s.events.PublishEntityEvent("deleted", campaignID, entityID, &Entity{ID: entityID, CampaignID: campaignID})
		return nil
	}
	// Promoted: to sync this is a page that has just appeared.
	s.publishEntity(ctx, "created", campaignID, entityID, e)
	return nil
}
