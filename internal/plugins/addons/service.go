// Package addons manages the extension framework — installable addons
// (plugins, systems, widgets, integrations) with per-campaign enable/disable controls.
package addons

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/sanitize"
)

// AddonService handles business logic for addon operations.
// Admin-level methods manage the global registry; campaign-scoped methods
// control which addons are enabled per campaign.
type AddonService interface {
	// Global registry (admin only).
	CountAddons(ctx context.Context) (int, error)
	CountFeatures(ctx context.Context) (int, error)
	List(ctx context.Context) ([]Addon, error)
	GetByID(ctx context.Context, id int) (*Addon, error)
	GetBySlug(ctx context.Context, slug string) (*Addon, error)
	Create(ctx context.Context, input CreateAddonInput) (*Addon, error)
	Update(ctx context.Context, id int, input UpdateAddonInput) (*Addon, error)
	Delete(ctx context.Context, id int) error
	UpdateStatus(ctx context.Context, id int, status AddonStatus) error

	// SeedInstalledAddons upserts all built-in addons at startup.
	SeedInstalledAddons(ctx context.Context) error

	// Per-campaign controls (campaign owner).
	ListForCampaign(ctx context.Context, campaignID string) ([]CampaignAddon, error)
	EnableForCampaign(ctx context.Context, campaignID string, addonID int, userID string) error
	DisableForCampaign(ctx context.Context, campaignID string, addonID int) error
	IsEnabledForCampaign(ctx context.Context, campaignID string, addonSlug string) (bool, error)
	// EnableForCampaignBySlug is EnableForCampaign addressed by slug instead
	// of by numeric addon ID. Other plugins know their own addon by slug and
	// have no business looking up an ID in the addons table to call the
	// ID-keyed method — that would be a repo reach-through in disguise.
	EnableForCampaignBySlug(ctx context.Context, campaignID string, addonSlug string, userID string) error
	// HasCampaignAddonRecord reports whether the campaign has a
	// campaign_addons row for this addon at all, enabled or not. See the
	// repository doc comment: it is the only way to distinguish "never
	// configured" from "explicitly disabled".
	HasCampaignAddonRecord(ctx context.Context, campaignID string, addonSlug string) (bool, error)
	CountCampaignsUsingAddon(ctx context.Context, addonSlug string) (int, error)
	// ListCampaignsUsingAddon returns the IDs of every campaign with the addon
	// enabled — used by startup backfills that replay enable-effects.
	ListCampaignsUsingAddon(ctx context.Context, addonSlug string) ([]string, error)
	UpdateCampaignConfig(ctx context.Context, campaignID string, addonID int, config map[string]any) error

	// EnableSystemForCampaign looks up a system addon by slug and enables it
	// for the campaign. Other system addons are auto-disabled (mutual exclusivity).
	EnableSystemForCampaign(ctx context.Context, campaignID, systemSlug, userID string) error

	// DisableAllSystemsForCampaign disables all game system addons for the campaign.
	DisableAllSystemsForCampaign(ctx context.Context, campaignID string) error

	// SetPresetApplier injects the preset applier for auto-creating entity
	// types when a game system addon is enabled. Optional — if nil, no
	// presets are applied.
	SetPresetApplier(applier PresetApplier)

	// SetSystemFinder injects the system manifest finder for self-healing
	// addon registration. Optional — if nil, missing addons return an error.
	SetSystemFinder(finder SystemManifestFinder)

	// Extension settings / onboarding framework (see setup_provider.go).
	// RegisterSetupProvider registers a per-addon SetupProvider at startup.
	RegisterSetupProvider(p SetupProvider)
	// SetupProviderFor returns the provider for an addon slug, if registered.
	SetupProviderFor(slug string) (SetupProvider, bool)
	// NeedsSetup reports whether the owner should be nudged to open this addon's
	// settings page (provider exists, enabled, not done/dismissed, has an
	// actionable check). Used for the Features-card "Setup" badge.
	NeedsSetup(ctx context.Context, campaignID, addonSlug string) (bool, error)
	// GetSetupState / SaveSetupState read and persist per-campaign setup state
	// under campaign_addons.config_json["setup"].
	GetSetupState(ctx context.Context, campaignID, addonSlug string) (SetupState, error)
	SaveSetupState(ctx context.Context, campaignID, addonSlug string, state SetupState) error

	// SetConnectionRevoker injects the hub's revocation surface, used by
	// DisableForCampaign. Late-bound and nil-safe: a nil revoker only
	// skips the live-drop, since AuthenticateKeyForWS still gates reconnect.
	SetConnectionRevoker(cr ConnectionRevoker)
}

// ConnectionRevoker is the narrow hub view this plugin needs: force-
// disconnect a campaign's Foundry sockets when Sync API turns off.
// Declared locally (not imported) so the plugin states only what it needs.
type ConnectionRevoker interface {
	RevokeAPIKeyClients(campaignID string)
}

// PresetApplier creates entity types from system presets when a game system
// addon is enabled for a campaign. Implemented outside the addons package
// to avoid circular imports with entities and systems packages.
type PresetApplier interface {
	ApplySystemPresets(ctx context.Context, campaignID, systemSlug string) (int, error)
	// ApplyAddonEnableEffects runs entity-type side effects for a NON-system
	// addon when it is enabled (e.g. premaking the "Player Characters" type when
	// the claiming addon is enabled). No-op for addons without effects.
	ApplyAddonEnableEffects(ctx context.Context, campaignID, addonSlug string) error
}

// SystemManifestInfo holds the minimal manifest data needed to auto-register
// a system addon. Avoids importing the systems package directly.
type SystemManifestInfo struct {
	ID          string
	Name        string
	Description string
	Version     string
	Icon        string
	Author      string
}

// SystemManifestFinder looks up a system manifest by ID. Used for self-healing
// addon registration when a system is in the registry but not in the addons DB.
type SystemManifestFinder interface {
	FindManifest(id string) *SystemManifestInfo
}

// addonService implements AddonService.
type addonService struct {
	repo           AddonRepository
	presetApplier  PresetApplier
	systemFinder   SystemManifestFinder
	setupProviders map[string]SetupProvider // addon slug -> settings/onboarding provider
	connRevoker    ConnectionRevoker        // Drops live Sync API sockets on disable/delete. May be nil until wiring reaches it.
	toggled        func(campaignID, slug string)
}

// NewAddonService creates a new addon service.
func NewAddonService(repo AddonRepository) AddonService {
	return &addonService{repo: repo}
}

// SetSystemFinder injects the system manifest finder for self-healing addon
// registration. When a user selects a game system that exists in the registry
// but not in the addons DB, the service auto-registers it.
func (s *addonService) SetSystemFinder(finder SystemManifestFinder) {
	s.systemFinder = finder
}

// SetPresetApplier injects the preset applier for auto-creating entity types
// when a game system is enabled. Optional — if nil, presets are not applied.
func (s *addonService) SetPresetApplier(applier PresetApplier) {
	s.presetApplier = applier
}

// SetConnectionRevoker injects the WebSocket hub's revocation surface.
func (s *addonService) SetConnectionRevoker(cr ConnectionRevoker) {
	s.connRevoker = cr
}

// SetToggleObserver has fn told after a campaign turned an addon on or off. It
// must not block. It is set once, while the routes are wired.
func (s *addonService) SetToggleObserver(fn func(campaignID, slug string)) { s.toggled = fn }

// CountAddons returns the total number of registered addons.
func (s *addonService) CountAddons(ctx context.Context) (int, error) {
	return s.repo.Count(ctx)
}

// CountFeatures returns the number of feature addons visible on the admin
// Features page. Excludes game systems (Content Packs page)
// and planned addons without backing code (future work, not actionable).
func (s *addonService) CountFeatures(ctx context.Context) (int, error) {
	addons, err := s.repo.List(ctx)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, a := range addons {
		if a.Category == CategorySystem {
			continue
		}
		if a.Status == StatusPlanned && !installedAddons[a.Slug] {
			continue
		}
		count++
	}
	return count, nil
}

// List returns all registered addons with installation status annotated.
func (s *addonService) List(ctx context.Context) ([]Addon, error) {
	addons, err := s.repo.List(ctx)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("listing addons: %w", err))
	}
	for i := range addons {
		addons[i].Installed = IsInstalled(addons[i].Slug)
	}
	return addons, nil
}

// GetByID retrieves an addon by its ID.
func (s *addonService) GetByID(ctx context.Context, id int) (*Addon, error) {
	addon, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err // Already an apperror from repo.
	}
	return addon, nil
}

// GetBySlug retrieves an addon by its slug.
func (s *addonService) GetBySlug(ctx context.Context, slug string) (*Addon, error) {
	addon, err := s.repo.FindBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	return addon, nil
}

// validCategories enumerates allowed addon categories for input validation.
// Must stay in sync with the ENUM on addons.category in the database.
// See db/migrations/000001_baseline.up.sql for the current ENUM definition.
var validCategories = map[AddonCategory]bool{
	CategorySystem:      true,
	CategoryWidget:      true,
	CategoryIntegration: true,
	CategoryPlugin:      true,
}

// validStatuses enumerates allowed addon statuses for input validation.
var validStatuses = map[AddonStatus]bool{
	StatusActive:     true,
	StatusPlanned:    true,
	StatusDeprecated: true,
}

// addonDef describes a built-in addon that ships with the codebase.
// Used for automatic registration at startup — no migration needed.
type addonDef struct {
	Slug        string
	Name        string
	Description string
	Version     string
	Category    AddonCategory
	Status      AddonStatus
	Icon        string
	Author      string
}

// builtinAddons is the canonical registry of all addons that ship with
// Chronicle. Game system addons are NOT listed here — they are
// auto-registered from discovered system manifests via RegisterSystemAddon().
// Adding a new non-system addon here is all that's needed — the startup
// seeder will upsert it into the database automatically. No migration required.
var builtinAddons = []addonDef{
	// Plugins (feature apps).
	{Slug: "calendar", Name: "Calendar", Description: "Custom fantasy calendar with configurable months, weekdays, moons, seasons, and events. Link events to pages to follow them on a timeline.", Version: "0.1.0", Category: CategoryPlugin, Status: StatusActive, Icon: "fa-calendar-days", Author: "Chronicle"},
	{Slug: "maps", Name: "Interactive Maps", Description: "Maps of your world with pins that link to pages, and layers you can show or hide.", Version: "0.1.0", Category: CategoryPlugin, Status: StatusActive, Icon: "fa-map", Author: "Chronicle"},
	{Slug: "media-gallery", Name: "Media Gallery", Description: "Browse and organize the images in your campaign.", Version: "0.1.0", Category: CategoryPlugin, Status: StatusActive, Icon: "fa-images", Author: "Chronicle"},
	{Slug: "timeline", Name: "Timeline", Description: "Visual timelines you can zoom, with pages grouped into rows and events drawn from your calendar.", Version: "0.1.0", Category: CategoryPlugin, Status: StatusActive, Icon: "fa-timeline", Author: "Chronicle"},
	{Slug: "sessions", Name: "Game nights", Description: "Plan game nights, take RSVPs and see when players are free, on the real-world calendar. Needs the Calendar.", Version: "0.1.0", Category: CategoryPlugin, Status: StatusActive, Icon: "fa-dice-d20", Author: "Chronicle"},
	{Slug: "npcs", Name: "NPC Gallery", Description: "Browse your character pages as NPCs and reveal them to your players.", Version: "1.0.0", Category: CategoryPlugin, Status: StatusActive, Icon: "fa-users", Author: "Chronicle"},
	{Slug: "armory", Name: "Armory & Inventory", Description: "Item catalog, character inventories and shops. Item types follow your game system, and items can be shared with Foundry.", Version: "0.1.0", Category: CategoryPlugin, Status: StatusActive, Icon: "fa-shield-halved", Author: "Chronicle"},
	{Slug: "crafting", Name: "Crafting", Description: "Recipes your Directors write, crafting tags on Armory items, and the benches recipes are made at. Players read the recipes they know. Needs the Armory.", Version: "0.1.0", Category: CategoryPlugin, Status: StatusActive, Icon: "fa-flask", Author: "Chronicle"},
	{Slug: "transformations", Name: "Transformations", Description: "Layers on a hero for a vampire's bite, rising as undead, a curse or a polymorph. Each changes only the sheet fields it names and comes off cleanly; only the Director puts one on.", Version: "0.1.0", Category: CategoryPlugin, Status: StatusActive, Icon: "fa-masks-theater", Author: "Chronicle"},
	{Slug: "decks", Name: "Card decks", Description: "Card decks for your table: hero decks, party decks and event decks. The server draws at random, Directors deal cards to hands or the table, and players see only what a deck lets them know.", Version: "0.1.0", Category: CategoryPlugin, Status: StatusActive, Icon: "fa-layer-group", Author: "Chronicle"},
	{Slug: "cutscenes", Name: "Cut scenes", Description: "Short full-screen moments you show chosen players, in Chronicle and in Foundry: the screen goes dark, something appears, a few words. They can watch it again for a while.", Version: "0.1.0", Category: CategoryPlugin, Status: StatusActive, Icon: "fa-film", Author: "Chronicle"},
	{Slug: "world-turn", Name: "World turn", Description: "Your villains and factions act while the party is away. When a day passes or a game night is played, the DM Screen asks what each of them does; you keep or skip it and choose what players hear.", Version: "0.1.0", Category: CategoryPlugin, Status: StatusActive, Icon: "fa-flag", Author: "Chronicle"},
	{Slug: "mysteries", Name: "Mysteries", Description: "What the party must work out, and the pages that can give each answer away. The DM Screen warns you when one missed clue could stall the night; players see only the answers you show them.", Version: "0.1.0", Category: CategoryPlugin, Status: StatusActive, Icon: "fa-magnifying-glass", Author: "Chronicle"},
	{Slug: "hero-threads", Name: "Hero Threads", Description: "What each hero still wants, owes or fears, in the player's own words on their hero's page. The DM Screen tells you when one has been left alone for three nights. Only that player and the DM team see it.", Version: "0.1.0", Category: CategoryPlugin, Status: StatusActive, Icon: "fa-feather", Author: "Chronicle"},
	{Slug: "player-character-claiming", Name: "Player Character Claiming", Description: "Let players claim their own player characters. Adds a claimable \"Player Characters\" page type and shows who has claimed which character.", Version: "0.1.0", Category: CategoryPlugin, Status: StatusActive, Icon: "fa-user-check", Author: "Chronicle"},

	// Integrations.
	{Slug: "sync-api", Name: "Sync API", Description: "Lets Foundry connect to your campaign with a key you control, so pages and dates stay in step.", Version: "0.1.0", Category: CategoryIntegration, Status: StatusActive, Icon: "fa-arrows-rotate", Author: "Chronicle"},

	// Widgets.
	// The slug stays "notes" so campaigns that had it on keep their Journal.
	{Slug: "notes", Name: "Journal", Description: "A Journal in the sidebar for personal and shared campaign notes, with checklists, colours, earlier versions you can go back to, and a lock so two people do not overwrite each other.", Version: "0.1.0", Category: CategoryWidget, Status: StatusActive, Icon: "fa-book-open", Author: "Chronicle"},
	{Slug: JotNotesAddonSlug, Name: "Jot notes", Description: "A tab at the bottom right of every page that opens quick notes about that page.", Version: "0.1.0", Category: CategoryWidget, Status: StatusActive, Icon: "fa-note-sticky", Author: "Chronicle"},
	{Slug: "attributes", Name: "Attributes", Description: "Custom fields on your pages, such as race, alignment or HP. When this is off, the field panels are hidden.", Version: "0.1.0", Category: CategoryWidget, Status: StatusActive, Icon: "fa-sliders", Author: "Chronicle"},

	{Slug: "player-notes", Name: "Player Notes", Description: "Notes each person keeps on a page, private or shared with the people they choose. New notes show up for others without a refresh.", Version: "0.1.0", Category: CategoryWidget, Status: StatusActive, Icon: "fa-sticky-note", Author: "Chronicle"},

	// Planned (no backing code yet).
	{Slug: "family-tree", Name: "Family Tree", Description: "Visual family/org tree diagram from entity relations", Version: "0.1.0", Category: CategoryWidget, Status: StatusPlanned, Icon: "fa-sitemap", Author: "Chronicle"},
	{Slug: "dice-roller", Name: "Dice Roller", Description: "In-app dice rolling with formula support and history", Version: "0.1.0", Category: CategoryWidget, Status: StatusPlanned, Icon: "fa-dice-d20", Author: "Chronicle"},
}

// JotNotesAddonSlug is the switch for the floating Jot notes tab, separate
// from the Journal ("notes") so each switch turns on one thing you see.
const JotNotesAddonSlug = "jot-notes"

// installedAddons is derived from builtinAddons for quick lookup.
var installedAddons map[string]bool

func init() {
	installedAddons = make(map[string]bool, len(builtinAddons))
	for _, a := range builtinAddons {
		if a.Status == StatusActive {
			installedAddons[a.Slug] = true
		}
	}
}

// IsInstalled reports whether an addon slug has backing code in the codebase.
func IsInstalled(slug string) bool {
	return installedAddons[slug]
}

// RegisterSystemAddon registers a dynamically discovered game system as
// a built-in addon. Called from app wiring after the systems registry
// has been initialized, before SeedInstalledAddons(). Also called at
// runtime when a system package is installed/updated so the addon
// metadata stays current without requiring a server restart.
//
// Idempotent: if the slug already exists, its metadata is updated in
// place rather than creating a duplicate entry.
func RegisterSystemAddon(slug, name, description, version, icon, author string) {
	// A package manifest is third-party input; an unusable icon falls back
	// to the column default rather than refusing the package.
	icon, _ = sanitize.IconOrDefault(icon, "fa-puzzle-piece")
	// Update existing entry if already registered (handles package updates).
	for i := range builtinAddons {
		if builtinAddons[i].Slug == slug {
			builtinAddons[i].Name = name
			builtinAddons[i].Description = description
			builtinAddons[i].Version = version
			builtinAddons[i].Icon = icon
			builtinAddons[i].Author = author
			return
		}
	}
	builtinAddons = append(builtinAddons, addonDef{
		Slug:        slug,
		Name:        name,
		Description: description,
		Version:     version,
		Category:    CategorySystem,
		Status:      StatusActive,
		Icon:        icon,
		Author:      author,
	})
	installedAddons[slug] = true
}

// SeedInstalledAddons upserts all built-in addons into the database.
// Called once at startup so new addons are registered automatically
// without requiring SQL migrations.
func (s *addonService) SeedInstalledAddons(ctx context.Context) error {
	for _, def := range builtinAddons {
		desc := def.Description
		author := def.Author
		addon := &Addon{
			Slug:        def.Slug,
			Name:        def.Name,
			Description: &desc,
			Version:     def.Version,
			Category:    def.Category,
			Status:      def.Status,
			Icon:        def.Icon,
			Author:      &author,
		}
		if err := s.repo.Upsert(ctx, addon); err != nil {
			return fmt.Errorf("seeding addon %s: %w", def.Slug, err)
		}
	}
	slog.Info("built-in addons registered", slog.Int("count", len(builtinAddons)))
	return nil
}

// Create registers a new addon in the global registry.
func (s *addonService) Create(ctx context.Context, input CreateAddonInput) (*Addon, error) {
	slug := strings.TrimSpace(input.Slug)
	name := strings.TrimSpace(input.Name)

	if slug == "" {
		return nil, apperror.NewBadRequest("addon slug is required")
	}
	if name == "" {
		return nil, apperror.NewBadRequest("addon name is required")
	}
	if !validCategories[input.Category] {
		return nil, apperror.NewBadRequest("invalid addon category")
	}

	// Check slug uniqueness.
	existing, err := s.repo.FindBySlug(ctx, slug)
	if err == nil && existing != nil {
		return nil, apperror.NewConflict("an addon with this slug already exists")
	}
	icon, err := sanitize.ValidateIcon(input.Icon)
	if err != nil {
		return nil, err
	}
	if icon == "" {
		icon = "fa-puzzle-piece"
	}

	addon := &Addon{
		Slug:     slug,
		Name:     name,
		Version:  strings.TrimSpace(input.Version),
		Category: input.Category,
		Status:   StatusPlanned, // New addons start as planned.
		Icon:     icon,
	}
	if desc := strings.TrimSpace(input.Description); desc != "" {
		addon.Description = &desc
	}
	if author := strings.TrimSpace(input.Author); author != "" {
		addon.Author = &author
	}

	if err := s.repo.Create(ctx, addon); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("creating addon: %w", err))
	}

	slog.Info("addon created",
		slog.String("slug", addon.Slug),
		slog.Int("id", addon.ID),
	)
	return addon, nil
}

// Update modifies an addon's metadata.
func (s *addonService) Update(ctx context.Context, id int, input UpdateAddonInput) (*Addon, error) {
	addon, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		return nil, apperror.NewBadRequest("addon name is required")
	}
	if !validStatuses[input.Status] {
		return nil, apperror.NewBadRequest("invalid addon status")
	}
	icon, err := sanitize.ValidateIcon(input.Icon)
	if err != nil {
		return nil, err
	}
	if icon == "" {
		icon = "fa-puzzle-piece"
	}

	addon.Name = name
	addon.Version = strings.TrimSpace(input.Version)
	addon.Status = input.Status
	addon.Icon = icon
	if desc := strings.TrimSpace(input.Description); desc != "" {
		addon.Description = &desc
	} else {
		addon.Description = nil
	}

	if err := s.repo.Update(ctx, addon); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("updating addon: %w", err))
	}

	slog.Info("addon updated",
		slog.String("slug", addon.Slug),
		slog.Int("id", addon.ID),
	)
	return addon, nil
}

// Delete removes an addon from the registry. Deleting Sync API also drops
// live Foundry sockets in every campaign that had it enabled, since the
// campaign_addons cascade otherwise switches it off with no reconnect forced.
func (s *addonService) Delete(ctx context.Context, id int) error {
	// Collected before delete: campaign_addons is gone once the row is,
	// and a lookup failure here only costs the live-drop nicety below.
	var campaignIDs []string
	if addon, err := s.repo.FindByID(ctx, id); err == nil && addon != nil && addon.Slug == syncAPIAddonSlug {
		campaignIDs, _ = s.repo.ListCampaignsUsingAddon(ctx, addon.Slug)
	}

	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}

	if s.connRevoker != nil {
		for _, campaignID := range campaignIDs {
			s.connRevoker.RevokeAPIKeyClients(campaignID)
		}
	}

	slog.Info("addon deleted", slog.Int("id", id))
	return nil
}

// UpdateStatus changes an addon's lifecycle status. Activating an addon
// requires its code to be installed — uninstalled addons cannot be active.
func (s *addonService) UpdateStatus(ctx context.Context, id int, status AddonStatus) error {
	if !validStatuses[status] {
		return apperror.NewBadRequest("invalid addon status")
	}

	// Block activating addons that have no backing code.
	if status == StatusActive {
		addon, err := s.repo.FindByID(ctx, id)
		if err != nil {
			return err
		}
		if !IsInstalled(addon.Slug) {
			return apperror.NewBadRequest("cannot activate: extension code is not installed")
		}
	}

	if err := s.repo.UpdateStatus(ctx, id, status); err != nil {
		return err
	}
	slog.Info("addon status updated",
		slog.Int("id", id),
		slog.String("status", string(status)),
	)
	return nil
}

// ListForCampaign returns all active addons with their per-campaign enabled
// state and installation status annotated.
func (s *addonService) ListForCampaign(ctx context.Context, campaignID string) ([]CampaignAddon, error) {
	addons, err := s.repo.ListForCampaign(ctx, campaignID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("listing campaign addons: %w", err))
	}
	for i := range addons {
		addons[i].Installed = IsInstalled(addons[i].AddonSlug)
	}
	return addons, nil
}

// EnableForCampaign enables an addon for a campaign. Game systems are
// mutually exclusive: enabling one auto-disables any other active game
// system for that campaign.
func (s *addonService) EnableForCampaign(ctx context.Context, campaignID string, addonID int, userID string) error {
	// Verify addon exists, is active, and has backing code.
	addon, err := s.repo.FindByID(ctx, addonID)
	if err != nil {
		return err
	}
	if addon.Status != StatusActive {
		return apperror.NewBadRequest("only active addons can be enabled")
	}
	if !IsInstalled(addon.Slug) {
		return apperror.NewBadRequest("cannot enable: extension code is not installed")
	}

	// Game systems are mutually exclusive — disable any other enabled one.
	if addon.Category == CategorySystem {
		campaignAddons, err := s.repo.ListForCampaign(ctx, campaignID)
		if err != nil {
			return apperror.NewInternal(fmt.Errorf("listing campaign addons: %w", err))
		}
		for _, ca := range campaignAddons {
			if ca.AddonCategory == CategorySystem && ca.Enabled && ca.AddonID != addonID {
				if err := s.repo.DisableForCampaign(ctx, campaignID, ca.AddonID); err != nil {
					return apperror.NewInternal(fmt.Errorf("disabling previous game system: %w", err))
				}
				slog.Info("auto-disabled game system (mutual exclusivity)",
					slog.String("campaign_id", campaignID),
					slog.String("disabled_slug", ca.AddonSlug),
					slog.String("replacing_with", addon.Slug),
				)
			}
		}
	}

	if err := s.repo.EnableForCampaign(ctx, campaignID, addonID, userID); err != nil {
		return apperror.NewInternal(fmt.Errorf("enabling addon: %w", err))
	}

	// Auto-create entity types from system presets when a game system is enabled.
	if addon.Category == CategorySystem && s.presetApplier != nil {
		count, err := s.presetApplier.ApplySystemPresets(ctx, campaignID, addon.Slug)
		if err != nil {
			slog.Warn("failed to apply system presets (addon still enabled)",
				slog.String("campaign_id", campaignID),
				slog.String("system_slug", addon.Slug),
				slog.Any("error", err),
			)
		} else if count > 0 {
			slog.Info("system presets applied",
				slog.String("campaign_id", campaignID),
				slog.String("system_slug", addon.Slug),
				slog.Int("types_created", count),
			)
		}
	}

	// Addon-specific enable effects for non-system addons (e.g. premaking the
	// "Player Characters" type when the claiming addon is enabled). Best-effort:
	// a failure is logged but the addon stays enabled.
	if s.presetApplier != nil {
		if err := s.presetApplier.ApplyAddonEnableEffects(ctx, campaignID, addon.Slug); err != nil {
			slog.Warn("addon enable effects failed (addon still enabled)",
				slog.String("campaign_id", campaignID),
				slog.String("addon_slug", addon.Slug),
				slog.Any("error", err),
			)
		}
	}

	if s.toggled != nil {
		s.toggled(campaignID, addon.Slug)
	}

	slog.Info("addon enabled for campaign",
		slog.String("campaign_id", campaignID),
		slog.String("addon_slug", addon.Slug),
		slog.String("user_id", userID),
	)
	return nil
}

// EnableForCampaignBySlug resolves the addon by slug and enables it for the
// campaign. Thin wrapper over EnableForCampaign so every enable — whoever
// initiates it — goes through the same status / installed-code / mutual-
// exclusivity checks and the same enable-effects.
func (s *addonService) EnableForCampaignBySlug(ctx context.Context, campaignID string, addonSlug string, userID string) error {
	addon, err := s.repo.FindBySlug(ctx, addonSlug)
	if err != nil {
		return err
	}
	if addon == nil {
		return apperror.NewNotFound("addon not found: " + addonSlug)
	}
	return s.EnableForCampaign(ctx, campaignID, addon.ID, userID)
}

// HasCampaignAddonRecord reports whether the campaign has any campaign_addons
// row for this addon, enabled or not.
func (s *addonService) HasCampaignAddonRecord(ctx context.Context, campaignID string, addonSlug string) (bool, error) {
	return s.repo.HasCampaignAddonRecord(ctx, campaignID, addonSlug)
}

// syncAPIAddonSlug identifies the Sync API addon whose disable also has to
// drop live Foundry sockets — see DisableForCampaign.
const syncAPIAddonSlug = "sync-api"

// DisableForCampaign disables an addon for a campaign. When it's Sync API,
// this also drops the campaign's already-open Foundry sockets — otherwise
// they'd keep receiving until they happened to reconnect on their own.
func (s *addonService) DisableForCampaign(ctx context.Context, campaignID string, addonID int) error {
	if err := s.repo.DisableForCampaign(ctx, campaignID, addonID); err != nil {
		return apperror.NewInternal(fmt.Errorf("disabling addon: %w", err))
	}

	if s.connRevoker != nil || s.toggled != nil {
		// Best-effort lookup: a failure here only costs the live-drop
		// nicety, not the disable itself, which already succeeded above.
		if addon, err := s.repo.FindByID(ctx, addonID); err == nil && addon != nil {
			if s.connRevoker != nil && addon.Slug == syncAPIAddonSlug {
				s.connRevoker.RevokeAPIKeyClients(campaignID)
			}
			if s.toggled != nil {
				s.toggled(campaignID, addon.Slug)
			}
		}
	}

	slog.Info("addon disabled for campaign",
		slog.String("campaign_id", campaignID),
		slog.Int("addon_id", addonID),
	)
	return nil
}

// IsEnabledForCampaign checks if a specific addon is enabled for a campaign.
func (s *addonService) IsEnabledForCampaign(ctx context.Context, campaignID string, addonSlug string) (bool, error) {
	return s.repo.IsEnabledForCampaign(ctx, campaignID, addonSlug)
}

// CountCampaignsUsingAddon returns the number of campaigns that have the addon enabled.
func (s *addonService) CountCampaignsUsingAddon(ctx context.Context, addonSlug string) (int, error) {
	return s.repo.CountCampaignsUsingAddon(ctx, addonSlug)
}

// ListCampaignsUsingAddon returns the IDs of every campaign that has the addon enabled.
func (s *addonService) ListCampaignsUsingAddon(ctx context.Context, addonSlug string) ([]string, error) {
	return s.repo.ListCampaignsUsingAddon(ctx, addonSlug)
}

// EnableSystemForCampaign looks up a system addon by slug and enables it for
// the campaign. Any previously enabled system addon is auto-disabled (mutual
// exclusivity handled by EnableForCampaign). Called when the user selects a
// game system from the Settings > General dropdown.
//
// Self-healing: if the addon doesn't exist in the DB but the system IS in the
// registry, it auto-registers and seeds the addon. This handles the case where
// the system was installed after the last boot or boot-time registration failed.
func (s *addonService) EnableSystemForCampaign(ctx context.Context, campaignID, systemSlug, userID string) error {
	addon, err := s.repo.FindBySlug(ctx, systemSlug)
	if err != nil {
		return fmt.Errorf("looking up system addon %q: %w", systemSlug, err)
	}

	// Self-healing: addon not in DB but system may be in the registry.
	if addon == nil {
		if s.systemFinder == nil {
			return apperror.NewBadRequest(
				fmt.Sprintf("game system %q not found — is the package installed?", systemSlug))
		}

		manifest := s.systemFinder.FindManifest(systemSlug)
		if manifest == nil {
			return apperror.NewBadRequest(
				fmt.Sprintf("game system %q not found — is the package installed?", systemSlug))
		}

		// Register the system addon (same as boot-time registration).
		RegisterSystemAddon(manifest.ID, manifest.Name, manifest.Description,
			manifest.Version, manifest.Icon, manifest.Author)

		// Upsert to database.
		if err := s.SeedInstalledAddons(ctx); err != nil {
			return fmt.Errorf("auto-registering system addon: %w", err)
		}

		// Re-fetch the now-existing addon.
		addon, err = s.repo.FindBySlug(ctx, systemSlug)
		if err != nil || addon == nil {
			return apperror.NewInternal(
				fmt.Errorf("system addon %q still not found after auto-registration", systemSlug))
		}

		slog.Info("auto-registered system addon on first use",
			slog.String("slug", systemSlug),
			slog.Int("addon_id", addon.ID),
		)
	}

	return s.EnableForCampaign(ctx, campaignID, addon.ID, userID)
}

// DisableAllSystemsForCampaign disables every game system addon for a campaign.
// Called when the user sets the game system to "None".
func (s *addonService) DisableAllSystemsForCampaign(ctx context.Context, campaignID string) error {
	campaignAddons, err := s.repo.ListForCampaign(ctx, campaignID)
	if err != nil {
		return fmt.Errorf("listing campaign addons: %w", err)
	}
	for _, ca := range campaignAddons {
		if ca.AddonCategory == CategorySystem && ca.Enabled {
			if err := s.repo.DisableForCampaign(ctx, campaignID, ca.AddonID); err != nil {
				slog.Warn("failed to disable system addon",
					slog.String("slug", ca.AddonSlug),
					slog.Any("error", err),
				)
			}
		}
	}
	return nil
}

// UpdateCampaignConfig updates the addon-specific configuration for a campaign.
func (s *addonService) UpdateCampaignConfig(ctx context.Context, campaignID string, addonID int, config map[string]any) error {
	if err := s.repo.UpdateCampaignConfig(ctx, campaignID, addonID, config); err != nil {
		return apperror.NewInternal(fmt.Errorf("updating campaign addon config: %w", err))
	}
	return nil
}
