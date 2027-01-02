package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/changesource"
	"github.com/keyxmakerx/chronicle/internal/extensions"
	"github.com/keyxmakerx/chronicle/internal/hexsketch"
	"github.com/keyxmakerx/chronicle/internal/hostinfo"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/notifyprefs"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/addons"
	"github.com/keyxmakerx/chronicle/internal/plugins/admin"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/aiexport"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/connector"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/importer"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/prompt"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/records"
	"github.com/keyxmakerx/chronicle/internal/plugins/armory"
	"github.com/keyxmakerx/chronicle/internal/plugins/audit"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/backup"
	"github.com/keyxmakerx/chronicle/internal/plugins/bestiary"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/crafting"
	"github.com/keyxmakerx/chronicle/internal/plugins/cutscenes"
	"github.com/keyxmakerx/chronicle/internal/plugins/decks"
	"github.com/keyxmakerx/chronicle/internal/plugins/designlab"
	"github.com/keyxmakerx/chronicle/internal/plugins/designs"
	"github.com/keyxmakerx/chronicle/internal/plugins/dmscreen"
	"github.com/keyxmakerx/chronicle/internal/plugins/encounters"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities/companionschema"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities/herochangeschema"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities/herolevelupschema"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities/layoutschema"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities/pinschema"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities/practiceschema"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities/sheetchangeschema"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities/sheethistoryschema"
	"github.com/keyxmakerx/chronicle/internal/plugins/fieldrules"
	"github.com/keyxmakerx/chronicle/internal/plugins/foundry_vtt"
	"github.com/keyxmakerx/chronicle/internal/plugins/herothreads"
	"github.com/keyxmakerx/chronicle/internal/plugins/homebrew"
	"github.com/keyxmakerx/chronicle/internal/plugins/maps"
	"github.com/keyxmakerx/chronicle/internal/plugins/media"
	"github.com/keyxmakerx/chronicle/internal/plugins/mysteries"
	"github.com/keyxmakerx/chronicle/internal/plugins/npcs"
	"github.com/keyxmakerx/chronicle/internal/plugins/packages"
	"github.com/keyxmakerx/chronicle/internal/plugins/pageblocks"
	"github.com/keyxmakerx/chronicle/internal/plugins/pagetests"
	"github.com/keyxmakerx/chronicle/internal/plugins/playerchanges"
	"github.com/keyxmakerx/chronicle/internal/plugins/questions"
	"github.com/keyxmakerx/chronicle/internal/plugins/quests"
	"github.com/keyxmakerx/chronicle/internal/plugins/restore"
	"github.com/keyxmakerx/chronicle/internal/plugins/rolls"
	"github.com/keyxmakerx/chronicle/internal/plugins/rolltables"
	"github.com/keyxmakerx/chronicle/internal/plugins/rumours"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
	"github.com/keyxmakerx/chronicle/internal/plugins/settings"
	"github.com/keyxmakerx/chronicle/internal/plugins/smtp"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
	"github.com/keyxmakerx/chronicle/internal/plugins/systemstate"
	"github.com/keyxmakerx/chronicle/internal/plugins/tablelimits"
	"github.com/keyxmakerx/chronicle/internal/plugins/talks"
	"github.com/keyxmakerx/chronicle/internal/plugins/timeline"
	"github.com/keyxmakerx/chronicle/internal/plugins/trackers"
	"github.com/keyxmakerx/chronicle/internal/plugins/transformations"
	"github.com/keyxmakerx/chronicle/internal/plugins/vault_import"
	"github.com/keyxmakerx/chronicle/internal/plugins/waiting"
	"github.com/keyxmakerx/chronicle/internal/plugins/widgetbindings"
	"github.com/keyxmakerx/chronicle/internal/plugins/worldturn"
	"github.com/keyxmakerx/chronicle/internal/sitelook"
	"github.com/keyxmakerx/chronicle/internal/systems"
	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
	"github.com/keyxmakerx/chronicle/internal/templates/pages"
	"github.com/keyxmakerx/chronicle/internal/timeutil"
	"github.com/keyxmakerx/chronicle/internal/updatehealth"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
	"github.com/keyxmakerx/chronicle/internal/widgets/entity_notes"
	"github.com/keyxmakerx/chronicle/internal/widgets/notes"
	"github.com/keyxmakerx/chronicle/internal/widgets/posts"
	"github.com/keyxmakerx/chronicle/internal/widgets/relations"
	skywidget "github.com/keyxmakerx/chronicle/internal/widgets/sky/templates"
	"github.com/keyxmakerx/chronicle/internal/widgets/tags"
)

// bestiaryUserFetcherAdapter wraps auth.AuthService to implement the
// bestiary.UserFetcher interface for creator profile display names.
type bestiaryUserFetcherAdapter struct {
	authSvc auth.AuthService
}

// GetUserPublicInfo returns minimal public user info for bestiary creator profiles.
func (a *bestiaryUserFetcherAdapter) GetUserPublicInfo(ctx context.Context, userID string) (*bestiary.UserInfo, error) {
	user, err := a.authSvc.GetUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	info := &bestiary.UserInfo{
		ID:          user.ID,
		DisplayName: user.DisplayName,
	}
	// avatar_path holds a media id, not a URL. The bestiary pages are signed-in
	// only, and the media route serves an avatar to any signed-in session
	// without a signature, so the plain thumbnail path is enough here.
	if user.AvatarPath != nil {
		if id, err := uuid.Parse(*user.AvatarPath); err == nil {
			info.AvatarURL = "/media/" + id.String() + "/thumb/300"
		}
	}
	return info, nil
}

// bestiaryEntityCreatorAdapter wraps entities.EntityService to implement the
// bestiary.EntityCreator interface for importing creatures into campaigns.
//
// It carries campaignSvc only to read the campaign's DefaultVisibility
// setting. The bestiary plugin has no opinion about visibility and its
// EntityCreator interface has no is_private parameter, so an import is
// always the ABSENT case: the campaign default decides.
type bestiaryEntityCreatorAdapter struct {
	svc         entities.EntityService
	campaignSvc campaigns.CampaignService
}

// CreateFromStatblock creates a creature page in a campaign from a bestiary
// statblock, on the campaign's creature type with the type's fields filled
// from the statblock (see creatureFields). A campaign with no creature type
// is refused with a message saying so: the page needs a type to exist at all.
//
// Visibility comes from the category's setting for new pages (creature
// categories start hidden), falling back to the campaign's DefaultVisibility:
// the bestiary's EntityCreator interface has no is_private parameter and the
// import UI has no per-import visibility control.
func (a *bestiaryEntityCreatorAdapter) CreateFromStatblock(ctx context.Context, campaignID, userID, name, systemID string, statblock json.RawMessage) (string, error) {
	et, err := a.creatureType(ctx, campaignID, systemID)
	if err != nil {
		return "", err
	}
	private, unreadable := a.defaultPrivate(ctx, campaignID)
	input := entities.CreateEntityInput{
		Name:         name,
		EntityTypeID: et.ID,
		FieldsData:   creatureFields(et.Fields, statblock),
		IsPrivate:    private,
		// An import has no visibility control, so the category's setting
		// decides (creature categories start hidden). Only the unreadable
		// case is a decision of its own: hidden, whatever the category says.
		PrivacyChosen: unreadable,
	}
	// A Scribe's new page is open to players, as on every other create path
	// (ADR-070): only the owner and Co-DMs make hidden pages. A failed lookup
	// leaves the hidden default alone.
	if a.isPlainMember(ctx, campaignID, userID) {
		input.IsPrivate, input.PrivacyChosen = false, true
	}
	ent, err := a.svc.Create(ctx, campaignID, userID, input)
	if err != nil {
		return "", err
	}
	return ent.ID, nil
}

// EntityExists reports whether a page an earlier import made is still in the
// campaign. A missing page, or one that now belongs to another campaign, is
// "gone" so the creature can be imported again; any other lookup failure is an
// error rather than a guess.
func (a *bestiaryEntityCreatorAdapter) EntityExists(ctx context.Context, campaignID, entityID string) (bool, error) {
	ent, err := a.svc.GetByID(ctx, entityID)
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == http.StatusNotFound {
			return false, nil
		}
		return false, err
	}
	return ent != nil && ent.CampaignID == campaignID, nil
}

// creatureType picks the campaign's switched-on creature type, preferring the
// publication's system's own ("<system>-creature") when there are several.
func (a *bestiaryEntityCreatorAdapter) creatureType(ctx context.Context, campaignID, systemID string) (*entities.EntityType, error) {
	types, err := a.svc.GetEntityTypesByPresetCategory(ctx, campaignID, "creature")
	if err != nil {
		return nil, err
	}
	var pick *entities.EntityType
	for i := range types {
		if !types[i].Enabled {
			continue
		}
		if systemID != "" && types[i].Slug == systemID+"-creature" {
			return &types[i], nil
		}
		if pick == nil {
			pick = &types[i]
		}
	}
	if pick == nil {
		return nil, apperror.NewBadRequest("this campaign has no creature page type to add the creature to; enable its game system, or add a category for creatures, and try again")
	}
	return pick, nil
}

// creatureFields fills a creature type's fields from a published statblock,
// in the shapes game systems keep them: a statblock value fills the type's
// field of the same key. A list or object goes to the "<key>_json" field as
// JSON text when the type declares one, else to the key itself: a list of
// plain values (keywords) as comma text, anything else as JSON text. Keys the
// type does not declare are left out; the whole statblock is kept under
// statblock_json, so nothing in it is lost. statblock_json is not a
// declared field, so nothing strips it for players: a key the type marks
// GM-only or owner-only is kept in its own field and left out of the copy.
func creatureFields(defs []entities.FieldDefinition, statblock json.RawMessage) map[string]any {
	out := map[string]any{}
	blob := string(statblock)
	// The whole-statblock copy is set last so a statblock carrying its own
	// top-level statblock_json key cannot replace it.
	defer func() { out["statblock_json"] = blob }()
	var sb map[string]any
	if json.Unmarshal(statblock, &sb) != nil {
		return out
	}
	declared := make(map[string]bool, len(defs))
	types := make(map[string]string, len(defs))
	restricted := false
	copySB := make(map[string]any, len(sb))
	for k, v := range sb {
		copySB[k] = v
	}
	for _, d := range defs {
		declared[d.Key] = true
		types[d.Key] = d.Type
		if d.GMOnly || d.OwnerOnly {
			for _, k := range []string{d.Key, strings.TrimSuffix(d.Key, "_json")} {
				if _, ok := copySB[k]; ok {
					delete(copySB, k)
					restricted = true
				}
			}
		}
	}
	if restricted {
		if raw, err := json.Marshal(copySB); err == nil {
			blob = string(raw)
		} else {
			blob = "{}"
		}
	}
	for k, v := range sb {
		switch v := v.(type) {
		case nil:
		case map[string]any, []any:
			key := k
			if declared[k+"_json"] {
				key = k + "_json"
			} else if !declared[k] {
				continue
			}
			if text, ok := plainList(v); ok && !strings.HasSuffix(key, "_json") {
				out[key] = text
			} else if raw, err := json.Marshal(v); err == nil {
				out[key] = string(raw)
			}
		default:
			if declared[k] {
				if fv, ok := fieldValue(types[k], v); ok {
					out[k] = fv
				}
			}
		}
	}
	return out
}

// fieldValue fits a plain statblock value to its declared field type, so a
// string cannot land in a number or checkbox field. A value that does not fit
// is dropped (ok false); the full statblock copy still holds it.
func fieldValue(fieldType string, v any) (any, bool) {
	switch fieldType {
	case "number":
		f, ok := v.(float64)
		return f, ok
	case "checkbox":
		b, ok := v.(bool)
		return b, ok
	case "text", "textarea", "select", "url":
		if _, ok := v.(string); ok {
			return v, true
		}
		return fmt.Sprint(v), true
	}
	return v, true
}

// plainList joins a list of plain values with commas; ok is false for
// anything else.
func plainList(v any) (string, bool) {
	list, ok := v.([]any)
	if !ok {
		return "", false
	}
	parts := make([]string, 0, len(list))
	for _, item := range list {
		switch item.(type) {
		case string, float64, bool:
			parts = append(parts, fmt.Sprint(item))
		default:
			return "", false
		}
	}
	return strings.Join(parts, ", "), true
}

// defaultPrivate reports whether this campaign's DefaultVisibility setting
// means "new content starts hidden".
//
// It FAILS CLOSED. An import whose campaign settings cannot be read still
// succeeds — a transient read failure is no reason to break creature import —
// but it succeeds hidden, because "we could not find out what the DM asked
// for" is not a licence to publish. Over-hiding costs the DM one toggle;
// revealing a boss statblock to the party cannot be undone.
//
// The second result says the settings could not be read, so the caller keeps
// the hidden answer instead of letting a category setting overrule it.
func (a *bestiaryEntityCreatorAdapter) defaultPrivate(ctx context.Context, campaignID string) (private, unreadable bool) {
	if a.campaignSvc == nil {
		slog.Error("bestiary import: no campaign service wired; imported entity defaults to private",
			slog.String("campaign_id", campaignID))
		return true, true
	}
	campaign, err := a.campaignSvc.GetByID(ctx, campaignID)
	if err != nil || campaign == nil {
		slog.Error("bestiary import: could not read campaign default visibility; imported entity defaults to private",
			slog.String("campaign_id", campaignID), slog.Any("error", err))
		return true, true
	}
	return campaign.ParseSettings().DefaultsToPrivate(), false
}

// isPlainMember reports a member known to be neither the owner nor a Co-DM.
// Any failed lookup answers false, so it can never open a page up by mistake.
func (a *bestiaryEntityCreatorAdapter) isPlainMember(ctx context.Context, campaignID, userID string) bool {
	if a.campaignSvc == nil {
		return false
	}
	m, err := a.campaignSvc.GetMember(ctx, campaignID, userID)
	if err != nil || m == nil || m.Role >= campaigns.RoleOwner {
		return false
	}
	granted, err := a.campaignSvc.IsUserDmGranted(ctx, campaignID, userID)
	return err == nil && !granted
}

// bestiaryCampaignRoleAdapter wraps campaigns.CampaignService to implement the
// bestiary.CampaignRoleChecker interface for verifying import permissions.
type bestiaryCampaignRoleAdapter struct {
	svc campaigns.CampaignService
}

// HasMinRole checks if a user has at least the specified role in a campaign.
func (a *bestiaryCampaignRoleAdapter) HasMinRole(ctx context.Context, campaignID, userID string, minRole int) (bool, error) {
	member, err := a.svc.GetMember(ctx, campaignID, userID)
	if err != nil {
		return false, nil // Not a member → no role.
	}
	return int(member.Role) >= minRole, nil
}

// bestiaryCampaignSystemAdapter wraps campaigns.CampaignService to implement
// the bestiary.CampaignSystemFetcher interface. Used by Publish to tag a
// publication with the source campaign's selected game system rather than
// guessing a default.
type bestiaryCampaignSystemAdapter struct {
	svc campaigns.CampaignService
}

// GetCampaignSystemID returns the system_id from a campaign's settings JSON,
// or empty string if the campaign has no system selected or cannot be found.
func (a *bestiaryCampaignSystemAdapter) GetCampaignSystemID(ctx context.Context, campaignID string) (string, error) {
	c, err := a.svc.GetByID(ctx, campaignID)
	if err != nil {
		return "", err
	}
	if c == nil {
		return "", nil
	}
	return c.ParseSettings().SystemID, nil
}

// entityTypeListerAdapter wraps entities.EntityService to implement the
// campaigns.EntityTypeLister interface without creating a circular import.
type entityTypeListerAdapter struct {
	svc entities.EntityService
}

// GetEntityTypesForSettings returns entity types formatted for the settings page.
func (a *entityTypeListerAdapter) GetEntityTypesForSettings(ctx context.Context, campaignID string) ([]campaigns.SettingsEntityType, error) {
	etypes, err := a.svc.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	result := make([]campaigns.SettingsEntityType, len(etypes))
	for i, et := range etypes {
		result[i] = campaigns.SettingsEntityType{
			ID:           et.ID,
			Name:         et.Name,
			NamePlural:   et.NamePlural,
			Icon:         et.Icon,
			Color:        et.Color,
			Description:  et.Description,
			ParentTypeID: et.ParentTypeID,
		}
	}
	return result, nil
}

// recentEntityListerAdapter wraps entities.EntityService to implement the
// campaigns.RecentEntityLister interface without creating a circular import.
type recentEntityListerAdapter struct {
	svc entities.EntityService
}

// ListRecentForDashboard returns recently updated entities formatted for the dashboard.
func (a *recentEntityListerAdapter) ListRecentForDashboard(ctx context.Context, campaignID string, role int, userID string, limit int) ([]campaigns.RecentEntity, error) {
	ents, err := a.svc.ListRecent(ctx, campaignID, role, userID, limit)
	if err != nil {
		return nil, err
	}
	result := make([]campaigns.RecentEntity, len(ents))
	for i, e := range ents {
		result[i] = campaigns.RecentEntity{
			ID:        e.ID,
			Name:      e.Name,
			TypeName:  e.TypeName,
			TypeIcon:  e.TypeIcon,
			TypeColor: e.TypeColor,
			ImagePath: e.ImagePath,
			IsPrivate: e.IsPrivate,
			UpdatedAt: e.UpdatedAt,
		}
	}
	return result, nil
}

// campaignAuditAdapter wraps audit.AuditService to implement the
// campaigns.AuditLogger interface without creating a circular import
// (audit already imports campaigns for middleware).
type campaignAuditAdapter struct {
	svc audit.AuditService
}

// LogEvent records a campaign-scoped audit event.
func (a *campaignAuditAdapter) LogEvent(ctx context.Context, campaignID, userID, action string, details map[string]any) error {
	return a.svc.Log(ctx, &audit.AuditEntry{
		CampaignID: campaignID,
		UserID:     userID,
		Action:     action,
		Details:    details,
	})
}

// addonCampaignActivityAdapter writes a campaign feature switch to that
// campaign's activity log, with the feature's name as the line's subject.
type addonCampaignActivityAdapter struct {
	svc audit.AuditService
}

// LogCampaignActivity records one campaign-scoped feature switch.
func (a *addonCampaignActivityAdapter) LogCampaignActivity(ctx context.Context, campaignID, userID, action, subject string) error {
	return a.svc.Log(ctx, &audit.AuditEntry{
		CampaignID: campaignID,
		UserID:     userID,
		Action:     action,
		EntityName: subject,
	})
}

// siteNameAdapter reads the Site look name for emails. A failed read falls
// back to "Chronicle" rather than failing the email.
type siteNameAdapter struct {
	settings interface {
		GetSiteLook(ctx context.Context) (sitelook.Settings, error)
	}
}

// SiteName returns the name to put in account and site emails.
func (a siteNameAdapter) SiteName(ctx context.Context) string {
	look, err := a.settings.GetSiteLook(ctx)
	if err != nil {
		return sitelook.DefaultName
	}
	return look.DisplayName()
}

// systemManifestFinderAdapter bridges systems.Find to addons.SystemManifestFinder.
// Used for self-healing addon registration when a system is in the registry but
// not yet in the addons database.
type systemManifestFinderAdapter struct{}

func (a *systemManifestFinderAdapter) FindManifest(id string) *addons.SystemManifestInfo {
	m := systems.Find(id)
	if m == nil {
		return nil
	}
	return &addons.SystemManifestInfo{
		ID:          m.ID,
		Name:        m.Name,
		Description: m.Description,
		Version:     m.Version,
		Icon:        m.Icon,
		Author:      m.Author,
	}
}

// systemListerAdapter wraps systems.Registry to implement the
// campaigns.SystemLister interface for the game system dropdown.
type systemListerAdapter struct{}

// ListSystems returns all available game systems with loading status.
// Systems that are "available" but failed to instantiate are flagged
// with HasError so the settings page can show a warning.
func (a *systemListerAdapter) ListSystems() []campaigns.SystemOption {
	manifests := systems.Registry()
	opts := make([]campaigns.SystemOption, 0, len(manifests))
	for _, m := range manifests {
		// A system is in error state if its manifest says "available" but
		// it wasn't successfully instantiated into a live System instance.
		hasError := m.Status == systems.StatusAvailable && systems.FindSystem(m.ID) == nil
		opts = append(opts, campaigns.SystemOption{
			ID:       m.ID,
			Name:     m.Name,
			HasError: hasError,
		})
	}
	return opts
}

// addonListerAdapter wraps addons.AddonService to implement the
// campaigns.AddonLister interface for Game & features (/extensions).
type addonListerAdapter struct {
	svc addons.AddonService
}

// ListForPluginHub returns all addons as Game & features shows them. HasDashboard comes from the campaigns
// plugin's dashboard-page table (internal/plugins/campaigns/extensions_hub.go).
func (a *addonListerAdapter) ListForPluginHub(ctx context.Context, campaignID string) ([]campaigns.PluginHubAddon, error) {
	addonList, err := a.svc.ListForCampaign(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	result := make([]campaigns.PluginHubAddon, len(addonList))
	for i, ca := range addonList {
		// HasSetup: the registry is the single source of truth for which
		// addons expose a settings/onboarding page. NeedsSetup: a per-campaign
		// read (provider exists, enabled, not done/dismissed, actionable check)
		// — best-effort for the badge, so a read error just leaves it false.
		_, hasSetup := a.svc.SetupProviderFor(ca.AddonSlug)
		needsSetup := false
		if hasSetup {
			needsSetup, _ = a.svc.NeedsSetup(ctx, campaignID, ca.AddonSlug)
		}
		result[i] = campaigns.PluginHubAddon{
			AddonID:      ca.AddonID,
			Slug:         ca.AddonSlug,
			Name:         ca.AddonName,
			Description:  ca.AddonDescription,
			Icon:         ca.AddonIcon,
			Category:     string(ca.AddonCategory),
			Enabled:      ca.Enabled,
			Installed:    ca.Installed,
			HasDashboard: campaigns.HasExtensionDashboard(ca.AddonSlug),
			HasSetup:     hasSetup,
			NeedsSetup:   needsSetup,
		}
	}
	return result, nil
}

// foundryConnectorAdapter implements campaigns.FoundryConnector over the sync
// service (keys), the websocket hub (live presence) and the configured base
// URL, so the campaigns plugin never reaches into either plugin's internals.
type foundryConnectorAdapter struct {
	keys syncapi.SyncAPIService
	hub  interface {
		FoundryPresence(campaignID string) (*time.Time, bool)
	}
	baseURL string
	// served names the module version the campaign's world is served, so the
	// Foundry page can say when Foundry still runs an older one. May be nil.
	served interface {
		View(ctx context.Context, campaignID string) (*foundry_vtt.OwnerUpdateView, error)
	}
}

// foundryConnectKeyName and foundryConnectVTTTag mark keys minted from the
// Foundry page; the tag matches the value the Integrations form's
// Foundry option stores, so these keys group with hand-made Foundry keys.
const (
	foundryConnectKeyName = "Foundry connect line"
	foundryConnectVTTTag  = "foundry"
)

// FoundryConnection gathers the hub presence and the campaign's active keys.
// "Active" means enabled and unexpired; a revoked or lapsed key says nothing
// about whether Foundry is connected today.
func (a *foundryConnectorAdapter) FoundryConnection(ctx context.Context, campaignID string) (campaigns.FoundryConnection, error) {
	keys, err := a.keys.ListKeysByCampaign(ctx, campaignID)
	if err != nil {
		return campaigns.FoundryConnection{}, err
	}
	conn := campaigns.FoundryConnection{}
	if a.hub != nil {
		conn.HubLastSeen, conn.Connected = a.hub.FoundryPresence(campaignID)
	}

	// Keys arrive newest-created first, so the first active key is the one the
	// preview describes. Module version follows the most recently *used* key.
	var newestUse *time.Time
	for i := range keys {
		k := &keys[i]
		if !k.IsActive || k.IsExpired() {
			continue
		}
		// A key labelled "custom" belongs to some other tool (a bot, a
		// script); counting it would show that tool's activity as Foundry's.
		if k.VTTTag != nil && *k.VTTTag == "custom" {
			continue
		}
		if !conn.HasKey {
			conn.HasKey = true
			conn.KeyPrefix = k.KeyPrefix
		}
		if k.LastUsedAt != nil && (newestUse == nil || k.LastUsedAt.After(*newestUse)) {
			newestUse = k.LastUsedAt
			conn.KeyLastUsed = k.LastUsedAt
			conn.ModuleVersion = ""
			if k.ModuleVersion != nil {
				conn.ModuleVersion = *k.ModuleVersion
			}
		}
	}
	if conn.HasKey {
		// The prefix is stored in clear for display; the ellipsis is appended
		// after escaping so it stays a literal character.
		if line, err := campaigns.BuildFoundryConnectLine(a.baseURL, campaignID, conn.KeyPrefix); err == nil {
			conn.LinePreview = line + "\u2026"
		}
	}
	if a.served != nil {
		// A failed lookup only hides the version check; the rest of the page
		// still answers.
		if v, err := a.served.View(ctx, campaignID); err == nil && v != nil {
			conn.ServedVersion = v.Running
		}
	}
	return conn, nil
}

// NewFoundryConnectLine mints a read/write/sync key and returns the full
// connect line. Existing keys are left untouched. The base URL is checked
// before minting: the raw key is shown once, so a key minted and then lost to a
// line-building failure could never be recovered.
func (a *foundryConnectorAdapter) NewFoundryConnectLine(ctx context.Context, campaignID, userID string) (string, error) {
	if _, err := campaigns.BuildFoundryConnectLine(a.baseURL, campaignID, "probe"); err != nil {
		return "", apperror.NewInternal(fmt.Errorf("base url cannot form a connect line: %w", err))
	}
	result, err := a.keys.CreateKey(ctx, userID, syncapi.CreateAPIKeyInput{
		Name:        foundryConnectKeyName,
		VTTTag:      foundryConnectVTTTag,
		CampaignID:  campaignID,
		Permissions: []syncapi.APIKeyPermission{syncapi.PermRead, syncapi.PermWrite, syncapi.PermSync},
	})
	if err != nil {
		return "", err
	}
	return campaigns.BuildFoundryConnectLine(a.baseURL, campaignID, result.RawKey)
}

// addonListerAPIAdapter wraps the addon service to implement the
// syncapi.AddonLister interface for the REST API addon discovery endpoint.
type addonListerAPIAdapter struct {
	svc addons.AddonService
}

func (a *addonListerAPIAdapter) ListForCampaign(ctx context.Context, campaignID string) ([]syncapi.AddonInfo, error) {
	addonList, err := a.svc.ListForCampaign(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	result := make([]syncapi.AddonInfo, len(addonList))
	for i, ca := range addonList {
		result[i] = syncapi.AddonInfo{
			Slug:      ca.AddonSlug,
			Name:      ca.AddonName,
			Icon:      ca.AddonIcon,
			Category:  string(ca.AddonCategory),
			Enabled:   ca.Enabled,
			Installed: ca.Installed,
		}
	}
	return result, nil
}

// backdropUploaderAdapter wraps the media service to implement the
// campaigns.MediaUploader interface for backdrop image uploads.
type backdropUploaderAdapter struct {
	svc media.MediaService
}

// UploadBackdrop uploads an image via the media service with backdrop usage type.
func (a *backdropUploaderAdapter) UploadBackdrop(ctx context.Context, campaignID, userID string, fileBytes []byte, originalName, mimeType string) (string, error) {
	mf, err := a.svc.Upload(ctx, media.UploadInput{
		CampaignID:   campaignID,
		UploadedBy:   userID,
		OriginalName: originalName,
		MimeType:     mimeType,
		FileSize:     int64(len(fileBytes)),
		UsageType:    media.UsageBackdrop,
		FileBytes:    fileBytes,
	})
	if err != nil {
		return "", err
	}
	return mf.Filename, nil
}

// OwnsFile reports whether filename (the stored "YYYY/MM/<id>.<ext>" that
// UploadBackdrop returns) is a media file belonging to campaignID.
func (a *backdropUploaderAdapter) OwnsFile(ctx context.Context, campaignID, filename string) (bool, error) {
	base := path.Base(filename)
	id := strings.TrimSuffix(base, path.Ext(base))
	mf, err := a.svc.GetByID(ctx, id)
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == http.StatusNotFound {
			return false, nil
		}
		return false, err
	}
	// A note picture or page file is readable only through what holds it; a
	// campaign backdrop must not adopt one by its stored name.
	if mf.IsBound() || mf.IsTokenLoop() {
		return false, nil
	}
	return mf.Filename == filename && mf.CampaignID != nil && *mf.CampaignID == campaignID, nil
}

// DeletePicture deletes an appearance picture the Customize page uploaded
// and never saved. UsageBackdrop is what UploadBackdrop stamps on every file
// this adapter stores, so a campaign's other media (attachments, entity
// images, avatars) can never match, even by guessing a name.
func (a *backdropUploaderAdapter) DeletePicture(ctx context.Context, campaignID, filename string) (bool, error) {
	base := path.Base(filename)
	id := strings.TrimSuffix(base, path.Ext(base))
	mf, err := a.svc.GetByID(ctx, id)
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == http.StatusNotFound {
			return false, nil
		}
		return false, err
	}
	if mf.Filename != filename || mf.UsageType != media.UsageBackdrop ||
		mf.CampaignID == nil || *mf.CampaignID != campaignID {
		return false, nil
	}
	if err := a.svc.Delete(ctx, mf.ID); err != nil {
		return false, err
	}
	return true, nil
}

// siteMediaAdapter stores the site's logo and sign-in picture through the
// media service. They are campaignless UsageBackdrop files, which the media
// handler serves publicly (the sign-in page has no signed-in viewer). The only
// other writer of UsageBackdrop always sets a campaign, so a campaignless
// backdrop is a site picture and nothing else.
type siteMediaAdapter struct {
	svc media.MediaService
}

// StoreSitePicture saves a validated image with no campaign.
func (a *siteMediaAdapter) StoreSitePicture(ctx context.Context, userID string, data []byte, originalName, mimeType string) (string, error) {
	mf, err := a.svc.Upload(ctx, media.UploadInput{
		UploadedBy:   userID,
		OriginalName: originalName,
		MimeType:     mimeType,
		FileSize:     int64(len(data)),
		UsageType:    media.UsageBackdrop,
		FileBytes:    data,
	})
	if err != nil {
		return "", err
	}
	return mf.Filename, nil
}

// site returns the media row for filename when it is a site picture.
func (a *siteMediaAdapter) site(ctx context.Context, filename string) (*media.MediaFile, error) {
	base := path.Base(filename)
	id := strings.TrimSuffix(base, path.Ext(base))
	mf, err := a.svc.GetByID(ctx, id)
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == http.StatusNotFound {
			return nil, nil
		}
		return nil, err
	}
	if mf.Filename != filename || mf.UsageType != media.UsageBackdrop || mf.CampaignID != nil {
		return nil, nil
	}
	return mf, nil
}

// OwnsSitePicture reports whether filename is a site picture.
func (a *siteMediaAdapter) OwnsSitePicture(ctx context.Context, filename string) (bool, error) {
	mf, err := a.site(ctx, filename)
	return mf != nil, err
}

// DeleteSitePicture removes filename if it is a site picture.
func (a *siteMediaAdapter) DeleteSitePicture(ctx context.Context, filename string) error {
	mf, err := a.site(ctx, filename)
	if err != nil || mf == nil {
		return err
	}
	return a.svc.Delete(ctx, mf.ID)
}

// tagColoursAdapter wraps campaigns.CampaignService to implement
// tags.CampaignColours: the campaign's Tags and marks colour and its accent,
// which a tag with no colour of its own wears.
type tagColoursAdapter struct {
	svc campaigns.CampaignService
}

// TagColours reads the two colours from the campaign's settings.
func (a *tagColoursAdapter) TagColours(ctx context.Context, campaignID string) (string, string, error) {
	c, err := a.svc.GetByID(ctx, campaignID)
	if err != nil {
		return "", "", err
	}
	s := c.ParseSettings()
	return s.AccentSurface2, s.AccentColor, nil
}

// entityTagFetcherAdapter wraps tags.TagService to implement the
// entities.EntityTagFetcher interface for batch tag loading in list views.
// grantSvc backs the tag-grant glance methods.
type entityTagFetcherAdapter struct {
	svc      tags.TagService
	grantSvc tags.TagGrantService
}

// GetEntityTagsBatch returns minimal tag info for multiple entities.
// includeDmOnly adds dm_only tags, which only the owner and co-DMs may see.
func (a *entityTagFetcherAdapter) GetEntityTagsBatch(ctx context.Context, entityIDs []string, includeDmOnly bool) (map[string][]entities.EntityTagInfo, error) {
	tagsMap, err := a.svc.GetEntityTagsBatch(ctx, entityIDs, includeDmOnly)
	if err != nil {
		return nil, err
	}
	result := make(map[string][]entities.EntityTagInfo, len(tagsMap))
	for eid, tagList := range tagsMap {
		infos := make([]entities.EntityTagInfo, len(tagList))
		for i, t := range tagList {
			infos[i] = entities.EntityTagInfo{ID: t.ID, Name: t.Name, Color: t.Color, ImagePath: t.ImagePath}
		}
		result[eid] = infos
	}
	return result, nil
}

// GetEntityTags returns tags for a single entity.
func (a *entityTagFetcherAdapter) GetEntityTags(ctx context.Context, entityID string, includeDmOnly bool) ([]entities.EntityTagInfo, error) {
	tagList, err := a.svc.GetEntityTags(ctx, entityID, includeDmOnly)
	if err != nil {
		return nil, err
	}
	infos := make([]entities.EntityTagInfo, len(tagList))
	for i, t := range tagList {
		infos[i] = entities.EntityTagInfo{ID: t.ID, Name: t.Name, Color: t.Color, ImagePath: t.ImagePath}
	}
	return infos, nil
}

// SetEntityTags sets the tags for a single entity.
func (a *entityTagFetcherAdapter) SetEntityTags(ctx context.Context, entityID string, campaignID string, tagIDs []int, includeDmOnly bool) error {
	return a.svc.SetEntityTagsVisible(ctx, entityID, campaignID, tagIDs, includeDmOnly)
}

// GetEntityTagGrants resolves the tag-derived visibility grants on one entity
// for its effective-visibility glance.
func (a *entityTagFetcherAdapter) GetEntityTagGrants(ctx context.Context, campaignID, entityID string) ([]entities.EntityTagGrantInfo, error) {
	if a.grantSvc == nil {
		return nil, nil
	}
	grants, err := a.grantSvc.GrantsForEntity(ctx, campaignID, entityID)
	if err != nil {
		return nil, err
	}
	infos := make([]entities.EntityTagGrantInfo, len(grants))
	for i, g := range grants {
		infos[i] = entities.EntityTagGrantInfo{
			TagName:      g.TagName,
			TagSlug:      g.TagSlug,
			TagColor:     g.TagColor,
			SubjectType:  g.SubjectType,
			SubjectID:    g.SubjectID,
			SubjectLabel: g.SubjectLabel,
		}
	}
	return infos, nil
}

// entityCampaignCheckerAdapter wraps entities.EntityService to implement the
// sessions.EntityCampaignChecker interface, verifying entity-campaign membership
// to prevent cross-campaign IDOR attacks on entity linking.
type entityCampaignCheckerAdapter struct {
	svc entities.EntityService
}

// EntityBelongsToCampaign checks if the given entity exists in the given campaign.
func (a *entityCampaignCheckerAdapter) EntityBelongsToCampaign(ctx context.Context, entityID, campaignID string) (bool, error) {
	entity, err := a.svc.GetByID(ctx, entityID)
	if err != nil {
		return false, err
	}
	return entity.CampaignID == campaignID, nil
}

// syncMappingTargetAdapter implements syncapi.MappingTargetChecker over the
// entities and maps services, so a sync mapping can only name this campaign's
// own pages and maps.
type syncMappingTargetAdapter struct {
	entities entities.EntityService
	maps     maps.MapService
}

func (a *syncMappingTargetAdapter) TargetInCampaign(ctx context.Context, campaignID, chronicleType, chronicleID string) (bool, error) {
	var campaign string
	switch chronicleType {
	case "entity":
		e, err := a.entities.GetByID(ctx, chronicleID)
		if err != nil {
			return false, notFoundAsFalse(err)
		}
		campaign = e.CampaignID
	case "map":
		m, err := a.maps.GetMap(ctx, chronicleID)
		if err != nil {
			return false, notFoundAsFalse(err)
		}
		campaign = m.CampaignID
	default:
		return false, nil
	}
	return campaign == campaignID, nil
}

// notFoundAsFalse turns a not-found lookup into "not in this campaign" (nil)
// and keeps any other error.
func notFoundAsFalse(err error) error {
	var appErr *apperror.AppError
	if errors.As(err, &appErr) && appErr.Code == http.StatusNotFound {
		return nil
	}
	return err
}

// entityVisibilityFilterAdapter wraps entities.EntityService to implement the
// sessions.EntityVisibilityFilter interface, so the sessions plugin can hide a
// linked entity's name from a viewer who could not see that entity directly
// (ADR-055 rule 3) without importing the entities plugin's repository.
type entityVisibilityFilterAdapter struct {
	svc entities.EntityService
}

// FilterViewableEntityIDs delegates to the entities plugin's own visibility
// policy — the same one entity pages and the relations widget already apply.
func (a *entityVisibilityFilterAdapter) FilterViewableEntityIDs(ctx context.Context, campaignID string, entityIDs []string, role int, userID string) (map[string]bool, error) {
	return a.svc.FilterViewableEntityIDs(ctx, campaignID, entityIDs, role, userID)
}

// The three adapters below give the timeline what it needs from the calendar:
// the calendar selector, the event picker and the era bands. Each implements a
// narrow interface that the timeline plugin owns.
// calendarEventLinkListerAdapter, after them, supplies the calendar's name and
// the events that timeline_event_links points at.

// calendarListerAdapter powers the create-form's calendar selector
// (GET /campaigns/:id/timelines/calendars) — Owner-gated at the route, and
// this interface carries no role, so it reads explicitly at Owner level.
type calendarListerAdapter struct {
	svc calendar.CalendarService
}

func (a *calendarListerAdapter) ListCalendars(ctx context.Context, campaignID string) ([]timeline.CalendarRef, error) {
	cals, err := a.svc.ListCalendars(ctx, campaignID, permissions.RequestViewer(permissions.RoleOwner, ""))
	if err != nil {
		return nil, err
	}
	refs := make([]timeline.CalendarRef, len(cals))
	for i, cal := range cals {
		refs[i] = timeline.CalendarRef{ID: cal.ID, Name: cal.Name}
	}
	return refs, nil
}

// calendarEventListerAdapter powers the timeline event-picker's list of
// linkable calendar events. CalendarService.ListEventsForCalendar already
// scopes to campaignID and gates dm_only by role; this just reshapes.
type calendarEventListerAdapter struct {
	svc calendar.CalendarService
}

func (a *calendarEventListerAdapter) ListEventsForCalendar(ctx context.Context, campaignID, calendarID string, role int) ([]timeline.CalendarEventRef, error) {
	events, err := a.svc.ListEventsForCalendar(ctx, campaignID, calendarID, role)
	if err != nil {
		return nil, err
	}
	refs := make([]timeline.CalendarEventRef, 0, len(events))
	for _, ev := range events {
		var category *string
		if ev.KindSlug != "" {
			category = &ev.KindSlug
		}
		refs = append(refs, timeline.CalendarEventRef{
			ID: ev.ID, Name: ev.Name, Description: ev.Description,
			Year: ev.Year, Month: ev.Month, Day: ev.Day,
			EndYear: ev.EndYear, EndMonth: ev.EndMonth, EndDay: ev.EndDay,
			Category: category, Visibility: ev.Visibility,
			EntityID: ev.EntityID, EntityName: ev.EntityName, EntityIcon: ev.EntityIcon,
		})
	}
	return refs, nil
}

// calendarEraListerAdapter powers the timeline's era background bands.
// CalendarService.ListErasForCalendar gates on role alone
// — eras are calendar structure, Owner/co-DM only regardless of the bound
// calendar's own visibility.
type calendarEraListerAdapter struct {
	svc calendar.CalendarService
}

func (a *calendarEraListerAdapter) ListEras(ctx context.Context, campaignID, calendarID string, role int) ([]timeline.CalendarEra, error) {
	eras, err := a.svc.ListErasForCalendar(ctx, campaignID, calendarID, role)
	if err != nil {
		return nil, err
	}
	refs := make([]timeline.CalendarEra, 0, len(eras))
	for _, e := range eras {
		refs = append(refs, timeline.CalendarEra{Name: e.Name, StartYear: e.StartYear, EndYear: e.EndYear, Color: e.Color})
	}
	return refs, nil
}

// calendarEventLinkListerAdapter feeds timeline's calendar-name display and
// its timeline_event_links -> calendar_events resolution.
type calendarEventLinkListerAdapter struct {
	svc calendar.CalendarService
}

// CalendarName implements timeline.CalendarEventLinkLister. The read is
// role-gated so a dm_only calendar's name never reaches a player or an
// anonymous viewer. The interface carries no user id, so a calendar's per-user
// visibility_rules are not evaluated here. Any miss (not found, or hidden from
// this role) gives an empty name rather than a page error.
func (a *calendarEventLinkListerAdapter) CalendarName(ctx context.Context, campaignID, calendarID string, role int) string {
	if calendarID == "" {
		return ""
	}
	v := permissions.RequestViewer(role, "")
	name, err := a.svc.GetCalendarNameForViewer(ctx, calendarID, campaignID, v)
	if err != nil {
		return ""
	}
	return name
}

// EventsByIDs implements timeline.CalendarEventLinkLister. The interface
// carries no user id, so the viewer is role-only. The calendar service still
// applies each event's own visibility_rules and redacts a hidden linked
// entity. One batch read serves every id, so cost does not grow with link
// count.
func (a *calendarEventLinkListerAdapter) EventsByIDs(ctx context.Context, calendarID, campaignID string, eventIDs []string, role int) ([]timeline.CalendarEventRef, error) {
	if calendarID == "" || len(eventIDs) == 0 {
		return nil, nil
	}
	v := permissions.RequestViewer(role, "")
	events, err := a.svc.ListEventsByIDsForViewer(ctx, calendarID, campaignID, eventIDs, v)
	if err != nil {
		if isNotFound(err) {
			// Calendar missing or hidden from this role: no event resolves.
			return nil, nil
		}
		return nil, err
	}
	refs := make([]timeline.CalendarEventRef, 0, len(events))
	for i := range events {
		evt := &events[i]
		var category *string
		if evt.KindSlug != "" {
			category = &evt.KindSlug
		}
		refs = append(refs, timeline.CalendarEventRef{
			ID: evt.ID, Name: evt.Name, Description: evt.Description,
			Year: evt.Year, Month: evt.Month, Day: evt.Day,
			EndYear: evt.EndYear, EndMonth: evt.EndMonth, EndDay: evt.EndDay,
			Category: category, Visibility: evt.Visibility,
			EntityID: evt.EntityID, EntityName: evt.EntityName, EntityIcon: evt.EntityIcon,
		})
	}
	return refs, nil
}

// calendarScopeAdapter implements timeline.CalendarScope with the calendar
// plugin's own campaign-scoped read. It asks at Owner level, the level every
// caller already holds (the create route is Owner-only and campaign import
// runs as the owner), so any calendar in the campaign is found and the
// answer depends only on which campaign the calendar lives in.
type calendarScopeAdapter struct {
	svc calendar.CalendarService
}

// CalendarInCampaign implements timeline.CalendarScope.
func (a *calendarScopeAdapter) CalendarInCampaign(ctx context.Context, campaignID, calendarID string) (bool, error) {
	_, err := a.svc.GetCalendarForViewer(ctx, calendarID, campaignID, permissions.RequestViewer(permissions.RoleOwner, ""))
	if isNotFound(err) {
		return false, nil
	}
	return err == nil, err
}

type wsSessionAuthAdapter struct {
	svc auth.AuthService
}

// AuthenticateSessionForWS validates the session cookie and returns the user ID.
// Uses the scheme-appropriate cookie name (__Host- over HTTPS) so the WebSocket
// handshake reads the same cookie the browser was issued.
func (a *wsSessionAuthAdapter) AuthenticateSessionForWS(r *http.Request) (string, error) {
	token := auth.ReadSessionToken(r)
	if token == "" {
		return "", fmt.Errorf("no session cookie")
	}
	session, err := a.svc.ValidateSession(r.Context(), token)
	if err != nil {
		return "", fmt.Errorf("invalid session: %w", err)
	}
	return session.UserID, nil
}

// wsCampaignRoleAdapter wraps campaigns.CampaignService to implement the
// websocket.CampaignRoleLookup interface.
type wsCampaignRoleAdapter struct {
	svc campaigns.CampaignService
}

// GetUserCampaignRole returns the user's role in the campaign.
func (a *wsCampaignRoleAdapter) GetUserCampaignRole(ctx context.Context, campaignID, userID string) (int, error) {
	member, err := a.svc.GetMember(ctx, campaignID, userID)
	if err != nil {
		return 0, err
	}
	if member == nil {
		return 0, nil
	}
	return int(member.Role), nil
}

// IsUserDmGranted reports whether the campaign Owner has granted this user
// dm_only visibility via CampaignSettings.DmGrantIDs.
func (a *wsCampaignRoleAdapter) IsUserDmGranted(ctx context.Context, campaignID, userID string) (bool, error) {
	return a.svc.IsUserDmGranted(ctx, campaignID, userID)
}

// connectedNoteApps shows a person's notes grants on their account page as
// connected apps, each named after the campaign it reads.
type connectedNoteApps struct {
	grants    notes.AppGrantService
	campaigns campaigns.CampaignService
}

func (a *connectedNoteApps) ListForUser(ctx context.Context, userID string) ([]auth.ConnectedApp, error) {
	gs, err := a.grants.ListForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	out := make([]auth.ConnectedApp, 0, len(gs))
	for _, g := range gs {
		name, ok := names[g.CampaignID]
		if !ok {
			// A campaign that can't be read is still listed, so the
			// grant can be ended; it just goes unnamed.
			if c, err := a.campaigns.GetByID(ctx, g.CampaignID); err == nil {
				name = c.Name
			}
			names[g.CampaignID] = name
		}
		last := g.CreatedAt
		if g.LastUsedAt != nil && g.LastUsedAt.After(last) {
			last = *g.LastUsedAt
		}
		what := "Foundry (notes, calendar and screen)"
		if g.MayBuild {
			what = "Foundry (notes, calendar, screen and building)"
		}
		out = append(out, auth.ConnectedApp{ID: g.ID, Name: what, Place: name, Origin: g.Origin, LastUsed: last})
	}
	return out, nil
}

func (a *connectedNoteApps) DisconnectForUser(ctx context.Context, userID, appID string) error {
	return a.grants.RevokeForUser(ctx, userID, appID)
}

// wsNotesGrantAdapter checks a notes grant for a WebSocket upgrade the same
// way notes.RequireAppGrant checks it for a request: a live grant, in a
// campaign whose outside apps are on.
type wsNotesGrantAdapter struct {
	grants notes.AppGrantService
	gate   notes.AppGate
}

// AuthenticateNotesGrantForWS returns the grant's campaign and player.
func (a *wsNotesGrantAdapter) AuthenticateNotesGrantForWS(ctx context.Context, token string) (string, string, error) {
	g, err := a.grants.Authenticate(ctx, token)
	if err != nil {
		return "", "", err
	}
	if a.gate != nil {
		open, err := a.gate(ctx, g.CampaignID)
		if err != nil {
			return "", "", err
		}
		if !open {
			return "", "", apperror.NewForbidden("this campaign has outside apps turned off")
		}
	}
	return g.CampaignID, g.UserID, nil
}

// relationEventPublisherAdapter bridges the websocket.EventBus to the
// relations.RelationEventPublisher interface.
type relationEventPublisherAdapter struct {
	bus ws.EventBus
	// shares, when set, re-checks the row's source character's item shares
	// after a relation is deleted or its metadata changes, so a share never
	// outlives the holding. Runs detached: the armory's own moves call this
	// while holding the campaign lock the check takes.
	shares interface {
		ReleaseLetGoShares(ctx context.Context, campaignID, characterID string)
	}
	// pages, when set, looks up a shop's page so a change to what it sells
	// can nudge open shop rooms; without it no nudge is sent.
	pages interface {
		GetByID(ctx context.Context, id string) (*entities.Entity, error)
	}
}

// shopSellsRelation is the relation type of a shop's listing, the row whose
// writes (purchases, restocks, prices) change what an open shop room shows.
const shopSellsRelation = "sells"

// PublishRelationEvent translates a relation row write into a WebSocket
// message keyed on the row's source entity.
func (a *relationEventPublisherAdapter) PublishRelationEvent(eventType string, rel *relations.Relation) {
	if rel == nil || rel.CampaignID == "" {
		return
	}
	var msgType ws.MessageType
	switch eventType {
	case relations.RelationEventCreated:
		msgType = ws.MsgRelationCreated
	case relations.RelationEventDeleted:
		msgType = ws.MsgRelationDeleted
	case relations.RelationEventMetadataUpdated:
		msgType = ws.MsgRelationMetadataUpdated
	default:
		return
	}
	if rel.RelationType == shopSellsRelation {
		a.nudgeShop(rel)
	}
	// A relation can name a private entity or be dm_only, and the row
	// carries none of the per-viewer filtering the HTTP reads apply, so it
	// only goes to DM-equivalent sockets, like entity events.
	msg := ws.NewMessage(msgType, rel.CampaignID, rel.SourceEntityID, rel)
	msg.RequiresDM = true
	a.bus.Publish(msg)

	if a.shares != nil && eventType != relations.RelationEventCreated {
		campaignID, characterID := rel.CampaignID, rel.SourceEntityID
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			a.shares.ReleaseLetGoShares(ctx, campaignID, characterID)
		}()
	}
}

// nudgeShop tells open rooms of the listing's shop to read their wares
// again. The nudge is content-free, but a shop page not everyone may read, or
// a GM-only listing, still never announces itself to a player's socket: those
// reach DM-equivalent sockets only.
func (a *relationEventPublisherAdapter) nudgeShop(rel *relations.Relation) {
	if a.pages == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	shop, err := a.pages.GetByID(ctx, rel.SourceEntityID)
	if err != nil || shop == nil || shop.CampaignID != rel.CampaignID {
		return
	}
	nudge := ws.NewMessage(ws.MsgShopChanged, rel.CampaignID, rel.SourceEntityID, nil)
	if !rel.DmOnly && entityReadableByAll(shop) {
		nudge.Public = true
	} else {
		nudge.RequiresDM = true
	}
	a.bus.Publish(nudge)
}

// entityEventPublisherAdapter bridges the websocket.EventBus to the
// entities.EntityEventPublisher interface.
type entityEventPublisherAdapter struct {
	bus ws.EventBus
	// layouts, when set, names on each page sent what its layout keeps from
	// players, as the HTTP answers to the same readers do.
	layouts entities.LayoutAudience
}

// PublishEntityEvent translates entity domain events into WebSocket messages.
func (a *entityEventPublisherAdapter) PublishEntityEvent(eventType, campaignID, entityID string, entity *entities.Entity) {
	if campaignID == "" {
		return
	}
	// Shop goods never reach live sync or the change feed; the entities
	// service holds them back too, this keeps any other publisher honest.
	if entity != nil && entity.ShopGood && eventType != "deleted" {
		return
	}
	var msgType ws.MessageType
	switch eventType {
	case "created":
		msgType = ws.MsgEntityCreated
	case "updated":
		msgType = ws.MsgEntityUpdated
	case "deleted":
		msgType = ws.MsgEntityDeleted
	default:
		return
	}
	// The payload is the whole stored entity: private pages, GM-only fields
	// and secret text included, none of the per-viewer filtering the HTTP
	// reads apply. So it only goes to DM-equivalent sockets; anyone else
	// reads entities over HTTP, where that filtering happens.
	// Readers' open pages get a content-free nudge to fetch again, sent
	// first so the full-entity message stays the last one published. Only a
	// page everyone may read announces itself; a private, custom-access or
	// DM-category page stays silent to players.
	if eventType == "updated" && entity != nil && entityReadableByAll(entity) {
		nudge := ws.NewMessage(ws.MsgPageChanged, campaignID, entityID, nil)
		nudge.Public = true
		a.bus.Publish(nudge)
	}
	if entity != nil && a.layouts != nil && eventType != "deleted" {
		named := *entity
		named.KeptFromPlayers = entities.KeptPartsOf(context.Background(), a.layouts, entity).Names(entity)
		entity = &named
	}
	msg := ws.NewMessage(msgType, campaignID, entityID, entity)
	msg.RequiresDM = true
	a.bus.Publish(msg)
}

// entityReadableByAll reports whether every member may read the page: shared
// by default (not private), not on per-person access, and not in a DM-only
// category. Tag grants only widen access, so ignoring them errs silent.
func entityReadableByAll(e *entities.Entity) bool {
	return !e.IsPrivate && e.Visibility != entities.VisibilityCustom && !e.TypeDMOnly
}

// PublishEntityTypeEvent translates entity type domain events into WebSocket messages.
func (a *entityEventPublisherAdapter) PublishEntityTypeEvent(eventType, campaignID string, entityType *entities.EntityType) {
	if campaignID == "" {
		return
	}
	var msgType ws.MessageType
	switch eventType {
	case "created":
		msgType = ws.MsgEntityTypeCreated
	case "updated":
		msgType = ws.MsgEntityTypeUpdated
	case "deleted":
		msgType = ws.MsgEntityTypeDeleted
	default:
		return
	}
	// One message goes to every socket, so it carries what players may have.
	msg := ws.NewMessage(msgType, campaignID, fmt.Sprintf("%d", entityType.ID), entityType.ForPlayers())
	// A DM-only category's existence is itself hidden from players, so its
	// events never reach a socket below the DM team.
	msg.RequiresDM = entityType.DMOnly()
	msg.Public = !entityType.DMOnly()
	a.bus.Publish(msg)
}

// sidebarConfigStore is the narrow slice of the campaign service the sidebar
// auto-adder needs: read the current config and write back the items. Narrowing
// it (from the full CampaignService) keeps the auto-add behavior unit-testable.
type sidebarConfigStore interface {
	GetSidebarConfig(ctx context.Context, campaignID string) (*campaigns.SidebarConfig, error)
	UpdateSidebarConfig(ctx context.Context, campaignID string, req campaigns.UpdateSidebarConfigRequest) error
}

// sidebarAutoAdderAdapter implements entities.SidebarAutoAdder by appending
// new entity types to the campaign's unified sidebar config.
type sidebarAutoAdderAdapter struct {
	campaignService sidebarConfigStore
}

func (a *sidebarAutoAdderAdapter) AddEntityTypeToSidebar(ctx context.Context, campaignID string, typeID int) error {
	cfg, err := a.campaignService.GetSidebarConfig(ctx, campaignID)
	if err != nil {
		return fmt.Errorf("get sidebar config: %w", err)
	}

	// Only persist an auto-add when the campaign has an explicit, customized
	// items order. A campaign with empty Items renders the DEFAULT sidebar,
	// which campaigns.NormalizeNav already completes with every top-level
	// type — including this new one, in its natural sort_order position.
	// Persisting a lone category item here would instead make the new type the
	// only explicit entry and snap it to the FRONT of the list, so empty
	// configs are left to NormalizeNav. Converted campaigns (the reconciler put
	// them on a non-empty Items array) fall through and correctly auto-gain the
	// new type appended in their customized order.
	if len(cfg.Items) == 0 {
		return nil
	}

	// Check if the type is already present to avoid duplicates.
	for _, item := range cfg.Items {
		if item.Type == "category" && item.TypeID == typeID {
			return nil
		}
	}

	// Insert before "all_pages" if it exists, otherwise append to end.
	newItem := campaigns.SidebarItem{
		Type:    "category",
		TypeID:  typeID,
		Visible: true,
	}

	inserted := false
	for i, item := range cfg.Items {
		if item.Type == "all_pages" {
			cfg.Items = append(cfg.Items[:i+1], cfg.Items[i:]...)
			cfg.Items[i] = newItem
			inserted = true
			break
		}
	}
	if !inserted {
		cfg.Items = append(cfg.Items, newItem)
	}

	// Merge-write: this path only changes Items, so send only Items —
	// under load-merge-write semantics (#473) the other config fields
	// are preserved server-side.
	return a.campaignService.UpdateSidebarConfig(ctx, campaignID,
		campaigns.UpdateSidebarConfigRequest{Items: &cfg.Items})
}

// navAppDef is one app page the campaign sidebar can list. It lives here, in
// the composition root, because it names other plugins' addons and routes.
type navAppDef struct {
	slug    string // the app item's slug in sidebar_config (Journal keeps "notes", its addon)
	label   string
	icon    string
	path    string   // campaign-relative page
	caption string   // a few muted words beside the label
	addons  []string // the app is on when any of these addons is enabled
	needs   []string // and only while every one of these is enabled too
	always  bool     // on in every campaign, with no addon to turn it off
	access  campaigns.NavAccess
	pinned  bool   // starts in Pinned for a campaign that never arranged its sidebar
	system  bool   // the enabled game system's reference; label, icon and path come from it
	group   string // the app drawer's group (navDrawerGroups)
	part    bool   // switched with another app's addons, so its drawer tile offers no Turn off
	line    string // the app drawer's one line on what the app is for
}

// navAppCatalog lists every app the sidebar can show, in the order a campaign
// that never arranged its sidebar lists them. Each access level mirrors the
// app route's own gate, so the sidebar never offers a page that would turn
// the viewer away; Game nights has its own switch (addon slug "sessions")
// and also needs the calendar addon, because its routes need both. Its slug stays "sessions" so sidebars already arranged keep it. Characters is the campaign's cast, party and NPCs together, which is
// why the NPC gallery addon also turns it on.
var navAppCatalog = []navAppDef{
	{slug: "notes", label: "Journal", icon: "fa-book-open", path: "/journal", addons: []string{"notes"}, access: campaigns.NavAccessMember, pinned: true, group: "world", line: "Notes for you and for the party"},
	{slug: "calendar", label: "Calendar", icon: "fa-calendar-days", path: "/apps/calendar", addons: []string{calendar.PluginSlug}, access: campaigns.NavAccessMemberOrAdmin, pinned: true, group: "table", line: "Days, moons, weather and what is coming"},
	{slug: "sessions", label: "Game nights", icon: "fa-dice-d20", path: "/game-nights", addons: []string{"sessions"}, needs: []string{calendar.PluginSlug}, access: campaigns.NavAccessMember, group: "table", line: "When you play, and who can come"},
	// A second page of Game nights: turning it off from its own tile would
	// turn game nights off, so only Game nights carries that switch.
	{slug: "logbook", label: "Logbook", icon: "fa-book-bookmark", path: "/logbook", addons: []string{"sessions"}, needs: []string{calendar.PluginSlug}, access: campaigns.NavAccessMember, group: "table", line: "Every game night's story, in order", part: true},
	{slug: "maps", label: "Maps", icon: "fa-map", path: "/maps", addons: []string{"maps"}, access: campaigns.NavAccessAnyone, group: "world", line: "Your world, with pins to pages"},
	{slug: "characters", label: "Characters", icon: "fa-masks-theater", path: "/characters", caption: "Party & NPCs", addons: []string{entities.AddonPlayerCharacterClaiming, "npcs"}, access: campaigns.NavAccessAnyone, group: "table", line: "The party and the people they meet"},
	{slug: "armory", label: "Armory", icon: "fa-shield-halved", path: "/armory", addons: []string{"armory"}, access: campaigns.NavAccessAnyone, group: "goods", line: "Every item, and who carries it"},
	{slug: "crafting", label: "Crafting", icon: "fa-flask", path: "/crafting", addons: []string{crafting.AddonSlug}, needs: []string{"armory"}, access: campaigns.NavAccessMember, group: "goods", line: "Recipes, benches and tools"},
	{slug: "decks", label: "Card decks", icon: "fa-layer-group", path: "/decks/workshop", addons: []string{decks.AddonSlug}, access: campaigns.NavAccessDirector, group: "table", line: "Hero, party and event decks"},
	{slug: "cutscenes", label: "Cut scenes", icon: "fa-film", path: "/cutscenes", addons: []string{cutscenes.AddonSlug}, access: campaigns.NavAccessDirector, group: "table", line: "Full-screen moments you show your players"},
	{slug: "timeline", label: "Timeline", icon: "fa-timeline", path: "/timelines", addons: []string{"timeline"}, access: campaigns.NavAccessAnyone, group: "world", line: "What happened, and when"},
	{slug: "rulebook", label: "Rulebook", icon: "fa-book", system: true, access: campaigns.NavAccessMemberOrAdmin, group: "table", line: "The rulebook and your house rules"},
	{slug: "homebrew", label: "Homebrew", icon: "fa-flask-vial", path: "/homebrew", always: true, access: campaigns.NavAccessDirector, group: "make", line: "Your own rules and trackers"},
}

// navAppPath returns the campaign-relative page an app links to ("" for an
// unknown slug or the system reference, whose path depends on the system).
// The operator diagnostic reports the sidebar's Calendar destination from it.
func navAppPath(slug string) string {
	for _, d := range navAppCatalog {
		if d.slug == slug {
			return d.path
		}
	}
	return ""
}

// noteEventPublisherAdapter bridges the websocket.EventBus to the
// notes.NoteEventPublisher interface.
type noteEventPublisherAdapter struct {
	bus ws.EventBus
}

// PublishNoteEvent translates a note change into a WebSocket message that
// carries IDs only and reaches only the note's audience. Clients refetch the
// note over HTTP, where CanView decides what they get (#715). The payload
// deliberately has no "id" key: a client that reads payload.id as a whole
// note must skip the message, not overwrite its copy with an empty one.
func (a *noteEventPublisherAdapter) PublishNoteEvent(ev notes.NoteEvent) {
	if ev.CampaignID == "" {
		return
	}
	var msgType ws.MessageType
	switch ev.Type {
	case "created":
		msgType = ws.MsgNoteCreated
	case "updated":
		msgType = ws.MsgNoteUpdated
	case "deleted":
		msgType = ws.MsgNoteDeleted
	default:
		return
	}
	payload := map[string]string{"noteId": ev.NoteID}
	if ev.EntityID != nil {
		payload["entityId"] = *ev.EntityID
	}
	msg := ws.NewMessage(msgType, ev.CampaignID, ev.NoteID, payload)
	msg.AllowedUsers, msg.StrictAudience = noteAudience(ev.Audience)
	msg.Public = ev.Audience.Everyone
	a.bus.Publish(msg)
}

// noteAudience maps a note's audience onto the hub's allowlist. Shared with
// the party: no list. Otherwise the named users; a GM share lets the hub's
// usual DM bypass admit the Owner and co-DMs, and without one the list binds
// them too, because a private note is private from the GM.
func noteAudience(a notes.Audience) (allowed []string, strict bool) {
	if a.Everyone {
		return nil, false
	}
	if len(a.Users) == 0 {
		// An audience naming nobody reaches nobody; never widen a malformed
		// one to "everyone", which is what an empty allowlist means.
		return []string{noteNoRecipient}, true
	}
	return a.Users, !a.GMs
}

// noteNoRecipient is an allowlist entry no user id can equal (ids are UUIDs).
const noteNoRecipient = "-"

// entityNotesNotifierHolder is the late-bound bridge from
// entity_notes.Service.Notify (function-typed) to the WebSocket bus.
// We construct the service before wsHub exists, so the holder lets us
// inject the bus once boot reaches the WebSocket setup. Until then,
// Notify is a safe no-op — mutations during startup don't broadcast,
// which matters not at all because no client is connected.
//
// The `bus` field is plain (no mutex) because there's no concurrent
// writer: it's set exactly once in RegisterRoutes between two
// synchronous statements, before the HTTP server starts accepting
// connections.
type entityNotesNotifierHolder struct {
	bus ws.EventBus
}

// Notify is the entity_notes.Notifier callback. Translates the
// service's string event into a websocket message type and sends it only
// to the note's readers (entityNoteAudience); clients refetch the list,
// where the repository's ACL decides what they get.
func (h *entityNotesNotifierHolder) Notify(event string, note *entity_notes.Note, _ entity_notes.Audience) {
	if h.bus == nil || note == nil || note.CampaignID == "" {
		return
	}
	var msgType ws.MessageType
	switch event {
	case "entity_notes.created":
		msgType = ws.MsgEntityNoteCreated
	case "entity_notes.updated":
		msgType = ws.MsgEntityNoteUpdated
	case "entity_notes.deleted":
		msgType = ws.MsgEntityNoteDeleted
	default:
		return
	}
	// Payload is the note ID + entity ID only — clients refetch the list
	// for fresh ACL filtering. We deliberately do NOT broadcast the note
	// body so a private note's contents never leave the server, even
	// if a misconfigured client subscribes to the wrong campaign.
	msg := ws.NewMessage(msgType, note.CampaignID, note.ID, map[string]string{
		"entityId": note.EntityID,
		"noteId":   note.ID,
	})
	msg.AllowedUsers, msg.StrictAudience, msg.AdmitScribes = entityNoteAudience(note)
	msg.Public = note.Audience == entity_notes.AudienceEveryone
	h.bus.Publish(msg)
}

// entityNoteAudience maps a note onto the hub's audience fields so the
// nudge reaches exactly who entity_notes.NotePassesACL lets read it: a
// player must not learn that a hidden note exists on a page. The author
// is always named, since they read their own note whatever its audience.
func entityNoteAudience(note *entity_notes.Note) (allowed []string, strict, admitScribes bool) {
	switch note.Audience {
	case entity_notes.AudienceEveryone:
		return nil, false, false
	case entity_notes.AudienceDMOnly:
		return []string{note.AuthorUserID}, false, false
	case entity_notes.AudienceDMScribe:
		return []string{note.AuthorUserID}, false, true
	case entity_notes.AudienceCustom:
		return append([]string{note.AuthorUserID}, note.SharedWith...), true, false
	default:
		// Private, or anything unknown: the author alone.
		return []string{note.AuthorUserID}, true, false
	}
}

// wsRevokerHolder bridges each plugin's own ConnectionRevoker interface
// to the hub. hub is set once in RegisterRoutes before the server accepts
// connections, so the field needs no mutex.
type wsRevokerHolder struct {
	hub *ws.Hub
}

// RevokeAll disconnects every socket, for a restore that replaces the database.
func (h *wsRevokerHolder) RevokeAll() {
	if h.hub != nil {
		h.hub.RevokeAll()
	}
}

func (h *wsRevokerHolder) RevokeAPIKeyClients(campaignID string) {
	if h.hub != nil {
		h.hub.RevokeAPIKeyClients(campaignID)
	}
}

func (h *wsRevokerHolder) RevokeUser(campaignID, userID string) {
	if h.hub != nil {
		h.hub.RevokeUser(campaignID, userID)
	}
}

func (h *wsRevokerHolder) RevokeNotesAppClients(campaignID, userID string) {
	if h.hub != nil {
		h.hub.RevokeNotesAppClients(campaignID, userID)
	}
}

func (h *wsRevokerHolder) RevokeNotesAppClientsEverywhere(userID string) {
	if h.hub != nil {
		h.hub.RevokeNotesAppClientsEverywhere(userID)
	}
}

func (h *wsRevokerHolder) RevokeUserEverywhere(userID string) {
	if h.hub != nil {
		h.hub.RevokeUserEverywhere(userID)
	}
}

func (h *wsRevokerHolder) RevokeCampaign(campaignID string) {
	if h.hub != nil {
		h.hub.RevokeCampaign(campaignID)
	}
}

// mapEventPublisherAdapter bridges the websocket.EventBus to the maps.MapEventPublisher
// interface, translating domain events into WebSocket messages.
type mapEventPublisherAdapter struct {
	bus ws.EventBus
	// shadows resolves a map's shadow areas so a pin or drawing under one is
	// published to DM-equivalent clients only. Nil fails closed: with no way to
	// tell, every pin and drawing event is restricted.
	shadows maps.ShadowLookup
	// layers says whether an item sits on a Director layer; those events go to
	// DM-equivalent clients only. Nil fails closed.
	layers interface {
		IsOnGMLayer(ctx context.Context, mapID string, layerID *string) (bool, error)
	}
	// frames reads a map's frame, to place a turned picture against shadows.
	// Nil leaves the frame unknown, which withholds every turned picture.
	frames interface {
		MapFrame(ctx context.Context, mapID string) maps.MapFrame
	}
	// fog resolves a map's unexplored hexes so a pin or drawing wholly inside
	// them is published to DM-equivalent clients only. Nil fails closed, like
	// shadows.
	fog maps.HexFogLookup
	// holders names the Players a map was given to; every message about a map
	// reaches only them among Players. Nil fails closed: no Player hears.
	holders interface {
		MapAudience(ctx context.Context, campaignID, mapID string) ([]string, error)
	}
}

// onlyHolders narrows msg to the Players who were given every map in mapIDs.
// A lookup failure admits no Player, since a missed live update is
// recoverable and a hidden map's news is not.
func (a *mapEventPublisherAdapter) onlyHolders(msg *ws.Message, campaignID string, mapIDs ...string) {
	msg.OnlyPlayers = []string{}
	if a.holders == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var keep map[string]bool
	for _, id := range mapIDs {
		if id == "" {
			continue
		}
		users, err := a.holders.MapAudience(ctx, campaignID, id)
		if err != nil {
			slog.Error("maps: map holders lookup failed; no player gets this map event", slog.String("map_id", id), slog.Any("error", err))
			return
		}
		next := map[string]bool{}
		for _, u := range users {
			if keep == nil || keep[u] {
				next[u] = true
			}
		}
		keep = next
	}
	for u := range keep {
		msg.OnlyPlayers = append(msg.OnlyPlayers, u)
	}
}

// wireHexFog gives pins, drawings, tokens, the event publisher, the map picture
// and the media guard their fog source (the hex service, and the drawing
// service for which picture files it withholds), and the hex service the lookups it needs
// to build the fog and to announce changes. A named helper so a test can prove
// the production wiring sets all of it; without it players would see every pin
// and the whole picture under unexplored hexes.
func wireHexFog(mapsService maps.MapService, drawingService maps.DrawingService, events *mapEventPublisherAdapter, hexService maps.HexService) {
	mapsService.SetHexFogLookup(hexService)
	mapsService.SetPictureFileLookup(drawingService)
	drawingService.SetHexFogLookup(hexService)
	events.fog = hexService
	hexService.SetEventPublisher(events)
	hexService.SetMapLoader(mapsService.GetMap)
	// The terrain art and land layout live in the map's display settings; the
	// map service exposes the narrow writes by assertion, as the picture drop below does.
	if aw, ok := mapsService.(interface {
		SetHexArt(ctx context.Context, mapID, art string) error
		SetHexLand(ctx context.Context, mapID, land string) error
	}); ok {
		hexService.SetArtWriter(aw.SetHexArt)
		hexService.SetLandWriter(aw.SetHexLand)
	}
	// Fog on a whole-map layer changes who may fetch the original picture, so a
	// toggle drops the cached answers; the map service exposes the drop by
	// assertion, as other optional wiring here does.
	if inv, ok := mapsService.(interface{ InvalidateMapPictures(campaignID string) }); ok {
		hexService.SetPictureInvalidator(inv.InvalidateMapPictures)
	}
}

// wireMapShadows gives the map service its shadow source. A named helper so a
// test can prove the production wiring sets it; without it every player would
// see every pin.
func wireMapShadows(mapsService maps.MapService, drawingService maps.DrawingService) {
	mapsService.SetShadowLookup(drawingService)
}

// wireMapPictures gives the map service the media plugin's originals to render
// player copies from, and the media server the check that refuses the original
// of a shadowed map to anyone who may not see under the shadows. A named helper
// so a test can prove the production wiring sets both; without the guard the
// original stays one right-click away.
//
// Copies are cached in a sibling of the media root, not inside it: the media
// orphan sweep deletes every file under the root that has no database row.
func wireMapPictures(mapsService maps.MapService, mediaService media.MediaService, mediaHandler *media.Handler, mediaPath string) {
	mapsService.SetPlayerImageSource(&mapImageSourceAdapter{svc: mediaService},
		filepath.Join(filepath.Dir(filepath.Clean(mediaPath)), "map-player-images"))
	mediaHandler.SetMapImageGuard(mapsService)
}

// mapImageSourceAdapter reads a campaign picture's original bytes for the maps
// plugin, which has no access to media storage itself.
type mapImageSourceAdapter struct {
	svc media.MediaService
}

// ReadImage returns the file's bytes only for an image that belongs to the
// campaign, so a map cannot be pointed at another campaign's media.
func (a *mapImageSourceAdapter) ReadImage(ctx context.Context, campaignID, mediaID string) ([]byte, error) {
	file, err := a.svc.GetByID(ctx, mediaID)
	if err != nil {
		return nil, err
	}
	if file.CampaignID == nil || *file.CampaignID != campaignID || !file.IsImage() || file.IsBound() {
		return nil, apperror.NewNotFound("media file not found")
	}
	data, err := os.ReadFile(a.svc.FilePath(file))
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	return data, nil
}

// newMapEventPublisher builds the WebSocket publisher with its shadow lookup.
func newMapEventPublisher(bus ws.EventBus, drawingService maps.DrawingService) *mapEventPublisherAdapter {
	return &mapEventPublisherAdapter{bus: bus, shadows: drawingService, frames: drawingService, layers: drawingService}
}

// underShadow reports whether an event about a pin or drawing on mapID must be
// restricted to DM-equivalent clients because the item lies under a shadow
// area. The publisher has no request context, so it uses a short bounded one;
// on a lookup failure it answers true, because withholding a live update is
// recoverable and leaking a hidden pin is not.
//
// The hub gates by DM-equivalence, which is exactly who the HTTP paths exempt
// (owner or co-DM); scribes are hidden like players on both.
func (a *mapEventPublisherAdapter) underShadow(mapID string, check func([]maps.ShadowArea) bool) bool {
	if a.shadows == nil {
		slog.Error("maps: shadow lookup not wired; restricting map events to DMs", slog.String("map_id", mapID))
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	areas, err := a.shadows.ShadowAreas(ctx, mapID)
	if err != nil {
		slog.Error("maps: shadow lookup failed while publishing; restricting event to DMs",
			slog.String("map_id", mapID), slog.Any("error", err))
		return true
	}
	return check(areas)
}

// onGMLayer reports whether an item on mapID sits on a Director layer. A failed
// or missing lookup answers true: withholding a live update is recoverable.
func (a *mapEventPublisherAdapter) onGMLayer(mapID string, layerID *string) bool {
	if layerID == nil || *layerID == "" {
		return false
	}
	if a.layers == nil {
		slog.Error("maps: layer lookup not wired; restricting layered events to DMs", slog.String("map_id", mapID))
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	on, err := a.layers.IsOnGMLayer(ctx, mapID, layerID)
	if err != nil {
		slog.Error("maps: layer lookup failed while publishing; restricting event to DMs",
			slog.String("map_id", mapID), slog.Any("error", err))
		return true
	}
	return on
}

// underFog is underShadow for hex fog: it reports whether an event about a pin
// or drawing on mapID must be restricted to DM-equivalent clients because the
// item lies in unexplored hexes. Same fail-closed rule: an unwired or failing
// lookup restricts.
func (a *mapEventPublisherAdapter) underFog(mapID string, check func(*maps.FogMask) bool) bool {
	if a.fog == nil {
		slog.Error("maps: hex fog lookup not wired; restricting map events to DMs", slog.String("map_id", mapID))
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	mask, err := a.fog.FogMask(ctx, mapID)
	if err != nil {
		slog.Error("maps: hex fog lookup failed while publishing; restricting event to DMs",
			slog.String("map_id", mapID), slog.Any("error", err))
		return true
	}
	return mask != nil && check(mask)
}

// PublishHexChanged announces a hex write. The message carries the map id, the
// layer version and, only when the service judged it safe, the party's path:
// never a cell, a name or a note. Clients refetch the role-filtered read, so
// the audience rules live in one place. It goes to every client of the
// campaign: the version tells a viewer who cannot see the layer nothing.
func (a *mapEventPublisherAdapter) PublishHexChanged(campaignID, mapID string, version uint64, partyPath []maps.HexKey) {
	if campaignID == "" || a.bus == nil {
		return
	}
	payload := map[string]any{"map_id": mapID, "version": version}
	if len(partyPath) > 0 {
		payload["party_path"] = partyPath
	}
	msg := ws.NewMessage(ws.MsgHexChanged, campaignID, mapID, payload)
	msg.Public = true
	a.onlyHolders(msg, campaignID, mapID)
	a.bus.Publish(msg)
}

// Kinds carried by PublishItemsChanged; the viewer maps each to a refetch.
const (
	mapItemsMarkers  = "markers"
	mapItemsDrawings = "drawings"
	mapItemsShadows  = "shadows"
)

// publishItemsChanged announces that something of one kind changed on a map.
// It carries ids only: the viewer refetches through the role-filtered reads,
// so DM-only, shadow and hex-fog rules stay decided in one place and nothing
// secret rides this message. By default it goes to every client of the
// campaign; creating or deleting a DM-only or rule-restricted pin or drawing
// passes that item's audience (dmOnly, rules) so players are not told that a
// hidden thing appeared or vanished. Updates and shadows stay open: a shadow
// changes what players see, and an update may move an item into view. No
// token notice exists: tokens have no layer on the web viewer, and a notice
// per hidden drag would leak movement. It is
// sent just before the per-item event (which stays audience-gated) because the
// per-item event is not enough for a page to stay right: it cannot say what a
// shadow or the fog now covers or uncovers.
func (a *mapEventPublisherAdapter) publishItemsChanged(campaignID, mapID, kind string, dmOnly bool, rules *maps.VisibilityRules) {
	if campaignID == "" || mapID == "" || a.bus == nil {
		return
	}
	msg := ws.NewMessage(ws.MsgMapItemsChanged, campaignID, mapID, map[string]any{
		"map_id": mapID,
		"kind":   kind,
	})
	msg.RequiresDM = dmOnly
	msg.Public = !dmOnly
	if rules != nil {
		msg.AllowedUsers = rules.AllowedUsers
		msg.DeniedUsers = rules.DeniedUsers
	}
	a.onlyHolders(msg, campaignID, mapID)
	a.bus.Publish(msg)
}

// publishWithAudience wraps ws.NewMessage with the audience derived from
// the source row: the binary RequiresDM (dm_only) flag, plus — for
// markers and drawings, which carry per-user visibility_rules — the
// explicit allowed/denied user sets. Pulled out so every map sub-resource
// emit funnels the same way — one place to audit, not five.
//
// rules is nil for source kinds that don't carry per-user overrides
// (tokens, fog); those pass dmOnly with rules=nil.
// The hub (internal/websocket/hub.go) is what actually enforces this per
// recipient — this method only computes the audience, per ADR-055 rule 3:
// broadcasting to everyone and hoping the client hides it is forbidden.
//
// mapIDs are the maps the message is about (a pin's map, and the map it
// opens): only Players given all of them hear it.
func (a *mapEventPublisherAdapter) publishWithAudience(msgType ws.MessageType, campaignID, resourceID string, payload any, dmOnly bool, rules *maps.VisibilityRules, mapIDs ...string) {
	msg := ws.NewMessage(msgType, campaignID, resourceID, payload)
	msg.RequiresDM = dmOnly
	msg.Public = !dmOnly
	if rules != nil {
		msg.AllowedUsers = rules.AllowedUsers
		msg.DeniedUsers = rules.DeniedUsers
	}
	if !dmOnly {
		a.onlyHolders(msg, campaignID, mapIDs...)
	}
	a.bus.Publish(msg)
}

// PublishDrawingEvent translates map drawing domain events into WebSocket messages.
func (a *mapEventPublisherAdapter) PublishDrawingEvent(eventType string, campaignID string, drawing *maps.Drawing) {
	if campaignID == "" {
		return
	}
	var msgType ws.MessageType
	switch eventType {
	case "created":
		msgType = ws.MsgDrawingCreated
	case "updated":
		msgType = ws.MsgDrawingUpdated
	case "deleted":
		msgType = ws.MsgDrawingDeleted
	default:
		return
	}
	// A picture whose file the fog or a shadow withholds is DM-only on the
	// wire too: its event carries the file id, which is the secret.
	var frame maps.MapFrame
	if a.frames != nil && maps.PictureIsTurned(drawing) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		frame = a.frames.MapFrame(ctx, drawing.MapID)
		cancel()
	}
	dmOnly := drawing.Visibility == "dm_only" ||
		a.onGMLayer(drawing.MapID, drawing.LayerID) ||
		(drawing.DrawingType != maps.DrawingTypeShadow &&
			(a.underShadow(drawing.MapID, func(areas []maps.ShadowArea) bool {
				return maps.DrawingUnderShadow(areas, drawing) || maps.ShadowWithholdsImageOf(areas, drawing, frame)
			}) ||
				a.underFog(drawing.MapID, func(f *maps.FogMask) bool { return f.HidesDrawing(drawing) || f.WithholdsImageOf(drawing) })))
	// Shadows have their own kind so a viewer can tell that pins under or
	// uncovered by them need a refetch too; pictures count as drawings.
	kind := mapItemsDrawings
	if drawing.DrawingType == maps.DrawingTypeShadow {
		kind = mapItemsShadows
	}
	rules := maps.ParseVisibilityRules(drawing.VisibilityRules)
	if kind == mapItemsShadows || eventType == "updated" {
		a.publishItemsChanged(campaignID, drawing.MapID, kind, false, nil)
	} else {
		a.publishItemsChanged(campaignID, drawing.MapID, kind, dmOnly, rules)
	}
	payload := drawing
	if !dmOnly {
		stripped := *drawing
		stripped.VisibilityRules = maps.RulesOnTheWire(drawing.VisibilityRules)
		payload = &stripped
	}
	a.publishWithAudience(msgType, campaignID, drawing.ID, payload, dmOnly, rules, drawing.MapID)
}

// PublishTokenEvent translates map token domain events into WebSocket messages.
// Tokens flagged is_hidden are GM-only — same gate as the SQL filter in
// drawing_repository.ListTokens — and so are tokens in unexplored hexes, the
// gate DrawingService.ListTokens adds.
func (a *mapEventPublisherAdapter) PublishTokenEvent(eventType string, campaignID string, token *maps.Token) {
	if campaignID == "" {
		return
	}
	var msgType ws.MessageType
	switch eventType {
	case "created":
		msgType = ws.MsgTokenCreated
	case "updated":
		msgType = ws.MsgTokenUpdated
	case "deleted":
		msgType = ws.MsgTokenDeleted
	default:
		return
	}
	dmOnly := token.IsHidden || a.onGMLayer(token.MapID, token.LayerID) ||
		a.underShadow(token.MapID, func(areas []maps.ShadowArea) bool { return maps.PointUnderShadow(areas, token.X, token.Y) }) ||
		a.underFog(token.MapID, func(f *maps.FogMask) bool { return f.HidesToken(token) })
	payload := token
	if !dmOnly && token.EntityID != nil {
		// Players' clients refetch the filtered token list for the page link,
		// so the broadcast never carries a page id they may not be allowed to see.
		cp := *token
		cp.EntityID = nil
		payload = &cp
	}
	a.publishWithAudience(msgType, campaignID, token.ID, payload, dmOnly, nil, token.MapID)
}

// PublishTokenPositionEvent broadcasts a token position update via WebSocket.
// Gated on isHidden and the fog exactly like PublishTokenEvent, so neither a
// GM-only token's live drag position nor a token walking in unexplored land
// reaches a non-GM client.
func (a *mapEventPublisherAdapter) PublishTokenPositionEvent(campaignID, mapID, tokenID string, x, y float64, isHidden bool) {
	if campaignID == "" {
		return
	}
	dmOnly := isHidden ||
		a.underShadow(mapID, func(areas []maps.ShadowArea) bool { return maps.PointUnderShadow(areas, x, y) }) ||
		a.underFog(mapID, func(f *maps.FogMask) bool { return f.HidesPoint(x, y) })
	a.publishWithAudience(ws.MsgTokenMoved, campaignID, tokenID, map[string]float64{
		"x": x,
		"y": y,
	}, dmOnly, nil, mapID)
}

// PublishLayerEvent broadcasts a map layer event via WebSocket. Layers
// don't carry a visibility flag — they're z-order containers — so layer
// events are everyone-visible, except a Director ("gm") layer's. Hiding individual drawings/tokens on a
// layer happens via their own visibility/is_hidden gates. eventType drives
// the message type so clients can discriminate create/update/delete and
// apply a targeted local mutation instead of refetching the full layer list.
func (a *mapEventPublisherAdapter) PublishLayerEvent(eventType string, campaignID string, layer *maps.Layer) {
	if campaignID == "" {
		return
	}
	var msgType ws.MessageType
	switch eventType {
	case "created":
		msgType = ws.MsgLayerCreated
	case "updated":
		msgType = ws.MsgLayerUpdated
	case "deleted":
		msgType = ws.MsgLayerDeleted
	default:
		return
	}
	// A Director layer's name is the Director's own.
	a.publishWithAudience(msgType, campaignID, layer.ID, layer, layer.LayerType == "gm", nil, layer.MapID)
}

// PublishFogEvent broadcasts a fog-of-war event via WebSocket. All fog
// events are GM-only — non-GM clients should never learn the shape of
// the fog mask, since that'd reveal what they haven't explored yet.
// eventType drives the message type so clients can dispatch without
// parsing the payload; the redundant "event" key in the payload stays
// for backwards compatibility with the existing handler.
func (a *mapEventPublisherAdapter) PublishFogEvent(eventType string, campaignID, mapID string, region *maps.FogRegion) {
	if campaignID == "" {
		return
	}
	var msgType ws.MessageType
	switch eventType {
	case "created":
		msgType = ws.MsgFogCreated
	case "updated", "reset":
		msgType = ws.MsgFogUpdated
	case "deleted":
		msgType = ws.MsgFogDeleted
	default:
		return
	}
	payload := map[string]any{
		"event":  eventType,
		"map_id": mapID,
	}
	if region != nil {
		payload["region"] = region
	}
	a.publishWithAudience(msgType, campaignID, mapID, payload, true, nil)
}

// PublishMarkerEvent translates map marker domain events into WebSocket messages.
func (a *mapEventPublisherAdapter) PublishMarkerEvent(eventType string, campaignID string, marker *maps.Marker) {
	if campaignID == "" {
		return
	}
	var msgType ws.MessageType
	switch eventType {
	case "created":
		msgType = ws.MsgMarkerCreated
	case "updated":
		msgType = ws.MsgMarkerUpdated
	case "deleted":
		msgType = ws.MsgMarkerDeleted
	default:
		return
	}
	dmOnly := marker.IsDMOnly() ||
		a.underShadow(marker.MapID, func(areas []maps.ShadowArea) bool { return maps.MarkerUnderShadow(areas, marker) }) ||
		a.underFog(marker.MapID, func(f *maps.FogMask) bool { return f.HidesMarker(marker) })
	rules := maps.ParseVisibilityRules(marker.VisibilityRules)
	if eventType == "updated" {
		a.publishItemsChanged(campaignID, marker.MapID, mapItemsMarkers, false, nil)
	} else {
		a.publishItemsChanged(campaignID, marker.MapID, mapItemsMarkers, dmOnly, rules)
	}
	// A pin that opens another map carries that map's name, so a Player hears
	// it only when given both maps; the rest refetch on the notice above and
	// get the pin without its link.
	linked := ""
	if marker.LinkedMapID != nil {
		linked = *marker.LinkedMapID
	}
	// The event reaches clients of every role, so a page link rides it only to
	// DM-only audiences; the rest refetch the filtered list on the notice above.
	payload := marker
	if !dmOnly {
		stripped := *marker
		stripped.EntityID, stripped.EntityName, stripped.EntityIcon = nil, "", ""
		stripped.VisibilityRules = maps.RulesOnTheWire(marker.VisibilityRules)
		payload = &stripped
	}
	a.publishWithAudience(msgType, campaignID, marker.ID, payload, dmOnly, rules, marker.MapID, linked)
}

// (The campaigns show page lazy-loads the Foundry banner via
// foundry_vtt's /foundry-vtt/show-banner-fragment route, which owns
// the adapter shape internally.)

// foundryCampaignSettingsAdapter wraps campaigns.CampaignService to
// implement foundry_vtt.CampaignSettingsAdapter without creating
// a circular import. Reads/writes the FoundryModulePin field on
// CampaignSettings + checks campaign existence.
type foundryCampaignSettingsAdapter struct {
	svc campaigns.CampaignService
}

// SetFoundryModulePin delegates to the campaigns service's typed setter.
func (a *foundryCampaignSettingsAdapter) SetFoundryModulePin(ctx context.Context, campaignID, version string) error {
	return a.svc.SetFoundryModulePin(ctx, campaignID, version)
}

// GetFoundryModulePin delegates to the campaigns service's typed getter.
func (a *foundryCampaignSettingsAdapter) GetFoundryModulePin(ctx context.Context, campaignID string) (string, error) {
	return a.svc.GetFoundryModulePin(ctx, campaignID)
}

// SetFoundryModulePinMode delegates to the campaigns service, consumed by
// the owner-side UI's always-promote checkbox.
func (a *foundryCampaignSettingsAdapter) SetFoundryModulePinMode(ctx context.Context, campaignID, mode string) error {
	return a.svc.SetFoundryModulePinMode(ctx, campaignID, mode)
}

// GetFoundryModulePinMode delegates to the campaigns service, consumed by
// OwnerTabData population so the owner-side templ renders the right
// initial state.
func (a *foundryCampaignSettingsAdapter) GetFoundryModulePinMode(ctx context.Context, campaignID string) (string, error) {
	return a.svc.GetFoundryModulePinMode(ctx, campaignID)
}

// CampaignExists is the existence check foundry_vtt's install-URL
// builder and token-rotation flow use to reject unknown campaigns.
func (a *foundryCampaignSettingsAdapter) CampaignExists(ctx context.Context, campaignID string) (bool, error) {
	return a.svc.CampaignExistsByID(ctx, campaignID)
}

// foundryCampaignOwnerLookupAdapter resolves a campaign's owner email
// for foundry_vtt's NotifyOlderCampaigns SMTP fan-out. Pulls the
// owner's user row, then their email from the auth service.
// Best-effort — soft-fails to ("", "", err) which the notify path
// treats as "skip email but still log the audit event."
type foundryCampaignOwnerLookupAdapter struct {
	campaignSvc campaigns.CampaignService
	authSvc     auth.AuthService
}

// GetCampaignOwnerEmail returns (email, displayName, error). The
// foundry_vtt service handles a non-nil error by skipping the
// email send and falling back to the in-app banner.
func (a *foundryCampaignOwnerLookupAdapter) GetCampaignOwnerEmail(ctx context.Context, campaignID string) (string, string, error) {
	c, err := a.campaignSvc.GetByID(ctx, campaignID)
	if err != nil {
		return "", "", err
	}
	if c == nil {
		return "", "", nil
	}
	// CreatedBy is the current owner, not the first one: every change of
	// owner rewrites it along with the member roles.
	user, err := a.authSvc.GetUser(ctx, c.CreatedBy)
	if err != nil || user == nil {
		return "", "", err
	}
	// An owner who switched module-update emails off gets no address, which
	// the notify path already reads as "skip the email, keep the banner".
	if len(a.authSvc.AllowedRecipients(ctx, []string{user.ID}, notifyprefs.ModuleUpdates, notifyprefs.Email)) == 0 {
		return "", "", nil
	}
	display := user.DisplayName
	if display == "" {
		display = user.Email
	}
	return user.Email, display, nil
}

// packageOwnerReminder lets the admin Packages page remind an owner that a
// version is waiting, through the Foundry module's own notify path (an audit
// event and a best-effort email). It lives here so the packages plugin never
// imports the Foundry one.
type packageOwnerReminder struct {
	fvtt foundry_vtt.Service
}

// RemindOwner reminds the owner of a Foundry module campaign; other package
// types have no way to reach an owner yet.
func (r packageOwnerReminder) RemindOwner(ctx context.Context, pkg *packages.Package, campaignID, version string, actor packages.ActorInfo) error {
	if pkg.Type != packages.PackageTypeFoundryModule {
		return apperror.NewBadRequest("owners of this package cannot be reminded")
	}
	return r.fvtt.NotifyCampaignOfUpdate(ctx, campaignID, version, actor.UserID, actor.IP, actor.UserAgent)
}

// avatarUploaderAdapter wraps media.MediaService to implement the
// auth.AvatarUploader interface without creating a circular import: media
// already imports auth (for auth.GetUserID and friends), so auth cannot
// import media back. Mirrors media.Handler.Upload's own signed-vs-unsigned
// URL logic so a freshly uploaded avatar is immediately displayable the
// same way a freshly uploaded entity image is.
type avatarUploaderAdapter struct {
	svc    media.MediaService
	signer *media.URLSigner // nil when no signing secret is configured
}

// UploadAvatar stores fileBytes as userID's avatar with usage_type "avatar"
// and no campaign.
func (a *avatarUploaderAdapter) UploadAvatar(ctx context.Context, userID string, fileBytes []byte, originalName, mimeType string) (string, string, error) {
	file, err := a.svc.Upload(ctx, media.UploadInput{
		UploadedBy:   userID,
		OriginalName: originalName,
		MimeType:     mimeType,
		FileSize:     int64(len(fileBytes)),
		UsageType:    media.UsageAvatar,
		FileBytes:    fileBytes,
	})
	if err != nil {
		return "", "", err
	}
	if a.signer != nil {
		return file.ID, a.signer.Sign(file.ID, media.ViewerSession(userID), media.SignedURLTTL), nil
	}
	return file.ID, "/media/" + file.ID, nil
}

// DeleteAvatarMedia removes mediaID's row and file, but only if it still
// belongs to userID and is still usage_type "avatar" -- never someone
// else's file, and never one repurposed for something else since it was
// last a user's avatar. A media id that no longer exists or fails either
// check is treated as nothing-to-do rather than an error, since the caller
// (auth.authService, after replacing or clearing an avatar) always calls
// this as best-effort cleanup of what the column used to point at.
func (a *avatarUploaderAdapter) DeleteAvatarMedia(ctx context.Context, userID, mediaID string) error {
	file, err := a.svc.GetByID(ctx, mediaID)
	if err != nil {
		return nil
	}
	if file.UploadedBy != userID || file.UsageType != media.UsageAvatar {
		return nil
	}
	return a.svc.Delete(ctx, mediaID)
}

// mediaMemberCheckerAdapter wraps campaigns.CampaignService to implement the
// media.MemberChecker interface without creating a circular import.
// Uses background context since membership checks happen on unauthenticated
// serve requests where the request context may not carry campaign data.
type mediaMemberCheckerAdapter struct {
	svc campaigns.CampaignService
}

// IsCampaignMember checks if the user is a member of the campaign.
func (a *mediaMemberCheckerAdapter) IsCampaignMember(campaignID, userID string) bool {
	member, err := a.svc.GetMember(context.Background(), campaignID, userID)
	return err == nil && member != nil
}

// MemberRole returns the caller's membership role in the campaign, or
// campaigns.RoleNone if they are not a member (including "campaign doesn't
// exist" and any other lookup error — fail closed, never guess a role).
func (a *mediaMemberCheckerAdapter) MemberRole(campaignID, userID string) int {
	member, err := a.svc.GetMember(context.Background(), campaignID, userID)
	if err != nil || member == nil {
		return int(campaigns.RoleNone)
	}
	return int(member.Role)
}

// IsUserDmGranted reports whether the campaign Owner has granted the user
// co-DM/dm_only visibility (ADR-058: the media plugin needs the SAME
// promotion campaigns.CampaignContext.VisibilityRole() applies elsewhere,
// but has no *CampaignContext to call it on — /media/:id carries no
// :campaignId to hang campaigns.RequireCampaignAccess off of). Delegates to
// the campaign service's own IsUserDmGranted rather than re-deriving the
// DmGrantIDs check here, so this stays a thin signal, not a second copy of
// that predicate. Any lookup error resolves to false (not granted) — the
// safe direction, since a wrongly-withheld promotion only lowers a
// viewer's role, never raises it.
func (a *mediaMemberCheckerAdapter) IsUserDmGranted(campaignID, userID string) bool {
	granted, err := a.svc.IsUserDmGranted(context.Background(), campaignID, userID)
	if err != nil {
		return false
	}
	return granted
}

// storageLimiterAdapter wraps settings.SettingsService to implement the
// media.StorageLimiter interface without creating a circular import.
type storageLimiterAdapter struct {
	svc settings.SettingsService
}

// GetEffectiveLimits resolves storage limits for a user+campaign context.
func (a *storageLimiterAdapter) GetEffectiveLimits(ctx context.Context, userID, campaignID string) (int64, int64, int, error) {
	limits, err := a.svc.GetEffectiveLimits(ctx, userID, campaignID)
	if err != nil {
		return 0, 0, 0, err
	}
	return limits.MaxUploadSize, limits.MaxTotalStorage, limits.MaxFiles, nil
}

// registrationInviteCheckerAdapter wraps the campaigns invite service to satisfy
// auth.RegistrationInviteChecker, so the auth plugin can validate invite-only
// registrations without importing the campaigns plugin (T-B2).
type registrationInviteCheckerAdapter struct {
	invites campaigns.InviteService
}

// IsRegistrationInviteValid reports whether the token names a live invite that
// can still be used to create an account: it exists, has not been accepted, has
// not expired, and — when email is non-empty — was issued to that address.
// Campaign invites are email-scoped, so binding the token to the registering
// email makes an invite effectively single-use (a second registration for the
// same address hits email-uniqueness; no other address can consume the invite).
func (a *registrationInviteCheckerAdapter) IsRegistrationInviteValid(ctx context.Context, token, email string) bool {
	if token == "" {
		return false
	}
	inv, err := a.invites.GetInviteByToken(ctx, token)
	if err != nil || inv == nil {
		return false
	}
	if inv.AcceptedAt != nil || inv.IsExpired() {
		return false
	}
	if email != "" && !strings.EqualFold(strings.TrimSpace(inv.Email), strings.TrimSpace(email)) {
		return false
	}
	return true
}

// widgetBlockListerAdapter bridges extensions.Handler and systems.SystemHandler
// to entities.WidgetBlockLister. Converts widget metadata from both extension
// widgets and system-provided widgets into entity block metadata.
type widgetBlockListerAdapter struct {
	extHandler *extensions.Handler
	sysHandler *systems.SystemHandler
	// recipes adds one entry per saved Homebrew Workshop recipe; nil while
	// the homebrew or trackers plugin is degraded.
	recipes homebrew.Service
}

// GetWidgetBlockMetas returns widget blocks from both extensions and game systems.
func (a *widgetBlockListerAdapter) GetWidgetBlockMetas(ctx context.Context, campaignID string) []entities.BlockMeta {
	var metas []entities.BlockMeta

	// Extension widgets.
	if a.extHandler != nil {
		infos := a.extHandler.GetWidgetBlockInfos(ctx, campaignID)
		for _, info := range infos {
			icon := info.Icon
			if icon == "" {
				icon = "fa-puzzle-piece"
			}
			metas = append(metas, entities.BlockMeta{
				Type:        "ext_widget",
				Label:       info.Name,
				Icon:        icon,
				Description: info.Description,
				WidgetSlug:  info.Slug,
				TileSizes:   info.TileSizes,
			})
		}
	}

	// System-provided widgets.
	if a.sysHandler != nil {
		metas = append(metas, a.sysHandler.GetSystemWidgetBlockMetas(ctx, campaignID)...)
	}

	if a.recipes != nil {
		metas = append(metas, recipeBlockMetas(ctx, a.recipes, campaignID)...)
	}

	return metas
}

// mentionLinkAdapter wraps entities.EntityService to implement the
// relations.MentionLinkProvider interface, supplying @mention link data
// for the graph visualization without creating a circular import.
type mentionLinkAdapter struct {
	svc entities.EntityService
}

// GetMentionLinksForGraph returns @mention references across a campaign for
// the relations graph, with the pages at their ends. Converts between entity
// and relations package types.
func (a *mentionLinkAdapter) GetMentionLinksForGraph(ctx context.Context, campaignID string, includeDmOnly bool, userID string) ([]relations.MentionLinkData, map[string]relations.GraphNode, error) {
	// Determine role for visibility filtering: DM sees everything, others
	// see only entities they have access to.
	role := permissions.RolePlayer
	if includeDmOnly {
		role = permissions.RoleOwner
	}

	// Whoever gets the graph's whole picture also gets the links that sit in
	// DM-only text; nobody else does.
	graph, err := a.svc.GetMentionGraph(ctx, campaignID, role, userID, includeDmOnly)
	if err != nil {
		return nil, nil, err
	}
	links := make([]relations.MentionLinkData, len(graph.Links))
	for i, l := range graph.Links {
		links[i] = relations.MentionLinkData{
			SourceEntityID: l.SourceEntityID,
			TargetEntityID: l.TargetEntityID,
		}
	}
	nodes := make(map[string]relations.GraphNode, len(graph.Pages))
	for id, p := range graph.Pages {
		nodes[id] = relations.GraphNode{
			ID: p.ID, Name: p.Name, Icon: p.TypeIcon, Color: p.TypeColor, Slug: p.Slug, Type: p.TypeName,
		}
	}
	return links, nodes, nil
}

// registerPageTextBlocks registers Read-aloud, Table, Steps, Checklist and the Page map:
// content a DM types or draws in place, stored per page and block. They are always available (no addon) and
// usable several times on a page; the widget fetches its own content, so these
// only emit the mount point. A layout that places them (Adventures does) fails
// to save without them, so every registry that validates layouts needs them.
func registerPageTextBlocks(blockRegistry *entities.BlockRegistry) {
	for _, b := range []entities.BlockMeta{
		{
			Type: pageblocks.KindReadAloud, Label: "Read-aloud", Icon: "fa-bullhorn", Picture: entities.PictureQuote,
			Description: "Boxed text to read aloud to the table",
			Contexts:    []string{"template"},
			TileSizes:   []string{"2x1", "2x2", "4x1", "4x2"},
		},
		{
			Type: pageblocks.KindTable, Label: "Table", Icon: "fa-table", Picture: entities.PictureTable,
			Description: "Rows and columns typed in place, with columns you can hide from players",
			Contexts:    []string{"template"},
			TileSizes:   []string{"2x2", "4x2"},
		},
		{
			Type: pageblocks.KindSteps, Label: "Steps", Icon: "fa-list-ol", Picture: entities.PictureSteps,
			Description: "Numbered beats with a tick for each, for use during play",
			Contexts:    []string{"template"},
			TileSizes:   []string{"1x2", "2x2", "4x2"},
		},
		{
			Type: pageblocks.KindChecklist, Label: "Checklist", Icon: "fa-circle-half-stroke", Picture: entities.PictureSteps,
			Description: "Named things each held by one of two sides you name, with notes for you when a side reaches a count",
			Contexts:    []string{"template"},
			TileSizes:   []string{"2x1", "2x2", "4x2"},
		},
		{
			Type: pageblocks.KindPageMap, Label: "Page map", Icon: "fa-map-location-dot", Picture: entities.PictureMap,
			Description: "A map drawn in place from rooms, walls and markers, with hover cards for linked pages",
			Contexts:    []string{"template"},
			TileSizes:   []string{"2x2", "4x2", "4x3"},
		},
	} {
		kind := b.Type
		blockRegistry.Register(b, func(rc entities.BlockRenderContext) templ.Component {
			if rc.CC == nil || rc.Entity == nil || rc.Block.ID == "" {
				return templ.NopComponent
			}
			if kind == pageblocks.KindPageMap {
				return pageblocks.PageMapMount(rc.CC.Campaign.ID, rc.Entity.ID, rc.Block.ID, rc.CSRFToken)
			}
			if kind == pageblocks.KindChecklist {
				return pageblocks.ChecklistMount(rc.CC.Campaign.ID, rc.Entity.ID, rc.Block.ID, rc.CSRFToken, rc.CC.CanAuthorDmOnly())
			}
			return pageblocks.BlockMount(rc.CC.Campaign.ID, rc.Entity.ID, rc.Block.ID, kind, rc.CSRFToken)
		})
	}
}

// registerEncountersBlock registers the Encounters block: the fights a DM
// plans on a page. Like the text blocks it is always registered, because the
// Adventures layout places it and a layout fails to save without it. It
// draws only for the DM; the service refuses everyone else as well.
func registerEncountersBlock(blockRegistry *entities.BlockRegistry) {
	blockRegistry.Register(entities.BlockMeta{
		Type: encounters.BlockType, Label: "Encounters", Icon: "fa-khanda", Picture: entities.PictureLinks,
		Description: "Fights planned on this page, ready to load in Foundry",
		Contexts:    []string{"template"},
		TileSizes:   []string{"1x2", "2x2", "4x2"},
	}, func(rc entities.BlockRenderContext) templ.Component {
		if rc.CC == nil || rc.Entity == nil || rc.CC.VisibilityRole() < permissions.RoleOwner {
			return templ.NopComponent
		}
		return encounters.BlockMount(rc.CC.Campaign.ID, rc.Entity.ID, rc.CSRFToken)
	})
}

// registerWhereItIsBlock registers the "Where it is" block: the maps a page is
// pinned on, closest first, read from Maps. It has no settings, because the
// ladder is whatever the Director set in Maps, and one per page, because its
// enlarged map is a single sheet. What a viewer is shown is decided by the
// maps service from the pins they can see; the block adds no rule of its own.
func registerWhereItIsBlock(blockRegistry *entities.BlockRegistry, mapsService maps.MapService) {
	blockRegistry.Register(entities.BlockMeta{
		Type: maps.WhereItIsBlockType, Label: "Where it is", Icon: "fa-map-location-dot", Picture: entities.PictureMap,
		Description: "The maps this page is pinned on, closest first, zooming out",
		Addon:       "maps", Contexts: []string{"template"},
		TileSizes: []string{"4x2", "2x2"},
		Singleton: true,
	}, func(rc entities.BlockRenderContext) templ.Component {
		if rc.CC == nil || rc.CC.Campaign == nil || rc.Entity == nil {
			return templ.NopComponent
		}
		role := rc.CC.VisibilityRole()
		ladder, err := mapsService.WhereIs(context.Background(), rc.CC.Campaign.ID, rc.Entity.ID, role, rc.UserID)
		if err != nil {
			slog.Error("where it is: cannot read the page's place in the maps",
				slog.String("entity_id", rc.Entity.ID), slog.Any("error", err))
			return templ.NopComponent
		}
		return maps.BlockWhereItIs(rc.CC, rc.Entity.ID, rc.Entity.Name, ladder, permissions.CanSeeDmOnly(role))
	})
}

// registerLastSeenBlock registers the "Last seen" block: when the party last
// met a page, and every game night they did. It has no settings and one per
// page, because its list is a single sheet. What a viewer is told is decided
// by the sightings service for that viewer (a player gets no suggestions,
// dismissals or who-added-it, and nothing for a page they cannot open); the
// block adds no rule of its own, except that a player whose page was never
// seen gets no block at all.
func registerLastSeenBlock(blockRegistry *entities.BlockRegistry, sightings sessions.SightingService) {
	blockRegistry.Register(entities.BlockMeta{
		Type: sessions.LastSeenBlockType, Label: "Last seen", Icon: "fa-eye", Picture: entities.PictureTimeline,
		Description: "When the party last met this page, and every game night they did",
		Addon:       sessions.SessionsAddonSlug, Contexts: []string{"template"},
		TileSizes: []string{"4x1", "2x1"},
		Singleton: true,
	}, func(rc entities.BlockRenderContext) templ.Component {
		if rc.CC == nil || rc.CC.Campaign == nil || rc.Entity == nil {
			return templ.NopComponent
		}
		role := rc.CC.VisibilityRole()
		viewer := permissions.RequestViewer(role, rc.UserID)
		seen, err := sightings.SightingsFor(context.Background(), rc.CC.Campaign.ID, rc.Entity.ID, viewer)
		if err != nil {
			slog.Error("last seen: cannot read the page's sightings",
				slog.String("entity_id", rc.Entity.ID), slog.Any("error", err))
			return templ.NopComponent
		}
		dm := permissions.CanSeeDmOnly(role)
		view := sessions.BuildLastSeenView(seen, time.Now())
		if !sessions.ShowLastSeen(view, dm) {
			return templ.NopComponent
		}
		return sessions.BlockLastSeen(rc.CC.Campaign.ID, rc.Entity.ID, rc.Entity.Name, rc.UserID, view, dm)
	})
}

// registerStandingBlock registers the "Standing" block: how a page feels about
// the party or one character, with the Director's reasons. It has no settings
// in the layout (the page's "players can see this" switch is stored with the
// standing), and one per page, because its reasons are a single sheet. What a
// viewer is told is decided by the standing service for that viewer; the block
// adds no rule of its own, and a block the service hides for the viewer draws
// nothing.
func registerStandingBlock(blockRegistry *entities.BlockRegistry, standing entities.StandingService) {
	blockRegistry.Register(entities.BlockMeta{
		Type: entities.StandingBlockType, Label: "Standing", Icon: "fa-scale-balanced", Picture: entities.PictureCounter,
		Description: "How this page feels about the party, and why",
		Contexts:    []string{"template"},
		TileSizes:   []string{"4x1", "2x1"},
		Singleton:   true,
	}, func(rc entities.BlockRenderContext) templ.Component {
		if rc.CC == nil || rc.CC.Campaign == nil || rc.Entity == nil {
			return templ.NopComponent
		}
		view, err := standing.View(context.Background(), rc.CC.Campaign.ID, rc.Entity.ID, rc.CC.VisibilityRole(), rc.UserID)
		if err != nil {
			slog.Error("standing: cannot read the page's standing",
				slog.String("entity_id", rc.Entity.ID), slog.Any("error", err))
			return templ.NopComponent
		}
		if view.Hidden {
			return templ.NopComponent
		}
		return entities.BlockStanding(rc.CC.Campaign.ID, rc.Entity.ID, rc.Entity.Name, view)
	})
}

// registerFamilyTreeBlock registers the "Family tree" block: a page's parents,
// children and partners, read from its entity relations. It has no settings
// (the family is whatever the Relations block holds) and is one per page,
// because its tree is a single sheet. What a viewer is shown is decided by the
// family tree service for that viewer; the block adds no rule of its own.
func registerFamilyTreeBlock(blockRegistry *entities.BlockRegistry, family entities.FamilyTreeService) {
	blockRegistry.Register(entities.BlockMeta{
		Type: entities.FamilyTreeBlockType, Label: "Family tree", Icon: "fa-sitemap", Picture: entities.PictureTree,
		Description: "Parents, children and partners drawn from this page's relations",
		Contexts:    []string{"template"},
		TileSizes:   []string{"4x1", "2x1"},
		Singleton:   true,
	}, func(rc entities.BlockRenderContext) templ.Component {
		if rc.CC == nil || rc.CC.Campaign == nil || rc.Entity == nil {
			return templ.NopComponent
		}
		role := rc.CC.VisibilityRole()
		tree, err := family.Tree(context.Background(), rc.CC.Campaign.ID, rc.Entity.ID, role, rc.UserID)
		if err != nil {
			slog.Error("family tree: cannot read the page's family",
				slog.String("entity_id", rc.Entity.ID), slog.Any("error", err))
			return templ.NopComponent
		}
		return entities.BlockFamilyTree(rc.CC.Campaign.ID, rc.Entity.ID, rc.Entity.Name, tree, permissions.CanSeeDmOnly(role))
	})
}

// entityTypeListerForGraphAdapter wraps entities.EntityService to implement the
// relations.EntityTypeListerForGraph interface for the graph filter dropdown.
type entityTypeListerForGraphAdapter struct {
	svc entities.EntityService
}

// ListEntityTypesForGraph returns entity types as lightweight summaries.
func (a *entityTypeListerForGraphAdapter) ListEntityTypesForGraph(ctx context.Context, campaignID string, role int) ([]relations.EntityTypeSummary, error) {
	etypes, err := a.svc.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	etypes = entities.TypesForViewer(etypes, role)
	result := make([]relations.EntityTypeSummary, 0, len(etypes))
	for _, et := range etypes {
		if !et.Enabled {
			continue
		}
		result = append(result, relations.EntityTypeSummary{
			Slug:  et.Slug,
			Name:  et.Name,
			Color: et.Color,
			Icon:  et.Icon,
		})
	}
	return result, nil
}

// entityAccessAdapter wraps entities.EntityService to implement the entity-access
// seams the post / relation / tag widgets consume (posts.EntityGate,
// tags.EntityGate, relations.EntityGate / relations.EntityViewFilter). It lets
// those widgets honor entity visibility + campaign binding without importing the
// entities repo directly (plugin isolation), closing anonymous private-entity
// leaks and cross-campaign IDOR.
type entityAccessAdapter struct {
	svc entities.EntityService
}

// ResolveViewableEntity returns the entity's owning campaign ID and whether the
// viewer (role, userID) may view it. Mirrors the entity Show page gate
// (entities/handler.go Show): GetByID for the campaign binding + CheckEntityAccess
// for visibility. A missing entity surfaces as the GetByID error (NotFound), which
// the caller renders as 404.
func (a *entityAccessAdapter) ResolveViewableEntity(ctx context.Context, entityID string, role int, userID string) (string, bool, error) {
	ent, err := a.svc.GetByID(ctx, entityID)
	if err != nil {
		return "", false, err
	}
	access, err := a.svc.CheckEntityAccess(ctx, entityID, role, userID)
	if err != nil {
		return "", false, err
	}
	return ent.CampaignID, access.CanView, nil
}

// KeptFromPlayers reports whether the page's layout shows this kind of block
// only to the Director's team.
func (a *entityAccessAdapter) KeptFromPlayers(ctx context.Context, entityID, block string) (bool, error) {
	ent, err := a.svc.GetByID(ctx, entityID)
	if err != nil {
		return false, err
	}
	return a.svc.KeptFromPlayers(ctx, block, ent)[ent.ID], nil
}

// KeptItemHolders implements relations.ItemKeeper and armory.ItemKeeper. A
// page that is gone or in another campaign counts as keeping its items.
func (a *entityAccessAdapter) KeptItemHolders(ctx context.Context, campaignID, userID string, ids []string) (map[string]bool, error) {
	kept := map[string]bool{}
	pages := make([]*entities.Entity, 0, len(ids))
	for _, id := range ids {
		e, err := a.svc.GetByID(ctx, id)
		if err != nil && !isNotFound(err) {
			return nil, err
		}
		if err != nil || e.CampaignID != campaignID {
			kept[id] = true
			continue
		}
		pages = append(pages, e)
	}
	for id := range entities.KeptItemHolders(ctx, a.svc, userID, pages...) {
		kept[id] = true
	}
	return kept, nil
}

// ResolveEditableEntity is ResolveViewableEntity plus whether the caller may
// edit the page, for the widgets' write routes.
func (a *entityAccessAdapter) ResolveEditableEntity(ctx context.Context, entityID string, role int, userID string) (string, bool, bool, error) {
	ent, err := a.svc.GetByID(ctx, entityID)
	if err != nil {
		return "", false, false, err
	}
	access, err := a.svc.CheckEntityAccess(ctx, entityID, role, userID)
	if err != nil {
		return "", false, false, err
	}
	return ent.CampaignID, access.CanView, access.CanEdit, nil
}

// FilterViewableEntityIDs returns the subset of entityIDs the viewer may view,
// batched (no N+1). Used to hide private-entity relation targets + graph nodes.
func (a *entityAccessAdapter) FilterViewableEntityIDs(ctx context.Context, campaignID string, entityIDs []string, role int, userID string) (map[string]bool, error) {
	return a.svc.FilterViewableEntityIDs(ctx, campaignID, entityIDs, role, userID)
}

// npcEntityTypeFinderAdapter implements npcs.EntityTypeFinder from the page
// types the owner listed as NPCs, so the NPC section lists exactly those.
type npcEntityTypeFinderAdapter struct {
	lists entities.CharacterListReader
}

// FindCharacterTypeIDs returns the campaign's NPC page types.
func (a *npcEntityTypeFinderAdapter) FindCharacterTypeIDs(ctx context.Context, campaignID string) ([]int, error) {
	return a.lists.NPCTypeIDs(ctx, campaignID)
}

// npcVisibilityTogglerAdapter wraps entities.EntityService to implement the
// npcs.VisibilityToggler interface for the reveal toggle.
type npcVisibilityTogglerAdapter struct {
	svc entities.EntityService
}

// TogglePrivate flips an entity's is_private flag, scoped to campaignID so the
// npcs reveal toggle can't reach across campaigns (SEC-IDOR-1).
func (a *npcVisibilityTogglerAdapter) TogglePrivate(ctx context.Context, entityID, campaignID string) (bool, error) {
	return a.svc.TogglePrivateInCampaign(ctx, entityID, campaignID)
}

// npcPartyCheckAdapter implements npcs.PartyCheck over the addon settings. A
// failed lookup reads as no party, which keeps a playable character listed
// rather than shown nowhere.
type npcPartyCheckAdapter struct {
	addons addons.AddonService
}

func (a *npcPartyCheckAdapter) ShowsParty(ctx context.Context, campaignID string) bool {
	on, err := a.addons.IsEnabledForCampaign(ctx, campaignID, entities.AddonPlayerCharacterClaiming)
	return err == nil && on
}

// npcTagListerAdapter wraps tags.TagService to implement npcs.TagLister so NPC
// cards carry tags and the Characters page can offer a tag filter. dm_only tags
// are included only when the caller asks (the npcs handler decides by role).
type npcTagListerAdapter struct {
	svc tags.TagService
}

// ListTagsForEntities batch-fetches tags for the given entities.
func (a *npcTagListerAdapter) ListTagsForEntities(ctx context.Context, entityIDs []string, includeDmOnly bool) (map[string][]npcs.TagInfo, error) {
	tagsMap, err := a.svc.GetEntityTagsBatch(ctx, entityIDs, includeDmOnly)
	if err != nil {
		return nil, err
	}
	result := make(map[string][]npcs.TagInfo, len(tagsMap))
	for eid, tagList := range tagsMap {
		infos := make([]npcs.TagInfo, len(tagList))
		for i, t := range tagList {
			infos[i] = npcs.TagInfo{ID: t.ID, Name: t.Name, Slug: t.Slug, Color: t.Color}
		}
		result[eid] = infos
	}
	return result, nil
}

// auditEntityViewGuardAdapter wraps entities.EntityService to implement the
// audit.EntityViewGuard interface. Resolves an entity's campaign and the
// caller's view permission so the entity-history endpoint can enforce campaign
// ownership + per-entity visibility (SEC-IDOR-2).
type auditEntityViewGuardAdapter struct {
	svc entities.EntityService
}

// ResolveEntityView returns the entity's campaign and whether the given
// role/user may view it, mirroring the gate entities.GetEntry applies.
func (a *auditEntityViewGuardAdapter) ResolveEntityView(ctx context.Context, entityID string, role int, userID string) (string, bool, error) {
	e, err := a.svc.GetByID(ctx, entityID)
	if err != nil {
		return "", false, err
	}
	access, err := a.svc.CheckEntityAccess(ctx, entityID, role, userID)
	if err != nil {
		return e.CampaignID, false, err
	}
	return e.CampaignID, access.CanView, nil
}

// armoryItemTypeFinderAdapter wraps entities.EntityService to implement the
// armory.ItemTypeFinder interface over entities.ItemTypes.
type armoryItemTypeFinderAdapter struct {
	svc entities.EntityService
}

// armoryItemTypes is the campaign's item categories, the one rule every
// Armory, crafting and stash reader shares (entities.ItemTypes).
func armoryItemTypes(ctx context.Context, svc entities.EntityService, campaignID string) ([]entities.EntityType, error) {
	types, err := svc.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	return entities.ItemTypes(types), nil
}

// FindItemTypeIDs returns the IDs of the campaign's item categories.
func (a *armoryItemTypeFinderAdapter) FindItemTypeIDs(ctx context.Context, campaignID string) ([]int, error) {
	types, err := armoryItemTypes(ctx, a.svc, campaignID)
	if err != nil {
		return nil, err
	}
	ids := make([]int, len(types))
	for i, t := range types {
		ids[i] = t.ID
	}
	return ids, nil
}

// FindItemTypes returns item-category entity types for the Armory filter dropdown.
func (a *armoryItemTypeFinderAdapter) FindItemTypes(ctx context.Context, campaignID string) ([]armory.ItemTypeInfo, error) {
	types, err := armoryItemTypes(ctx, a.svc, campaignID)
	if err != nil {
		return nil, err
	}
	infos := make([]armory.ItemTypeInfo, len(types))
	for i, t := range types {
		infos[i] = armory.ItemTypeInfo{
			ID:    t.ID,
			Name:  t.Name,
			Icon:  t.Icon,
			Color: t.Color,
		}
	}
	return infos, nil
}

// armoryTagListerAdapter wraps tags.TagService to implement armory.TagLister,
// so gallery cards carry their tags. Whether GM-only tags are included is the
// caller's decision, passed through.
type armoryTagListerAdapter struct {
	svc tags.TagService
}

// ListTagsForEntities batch-fetches tags for the given entities.
func (a *armoryTagListerAdapter) ListTagsForEntities(ctx context.Context, entityIDs []string, includeDmOnly bool) (map[string][]armory.TagInfo, error) {
	tagsMap, err := a.svc.GetEntityTagsBatch(ctx, entityIDs, includeDmOnly)
	if err != nil {
		return nil, err
	}
	result := make(map[string][]armory.TagInfo, len(tagsMap))
	for eid, tagList := range tagsMap {
		infos := make([]armory.TagInfo, len(tagList))
		for i, t := range tagList {
			infos[i] = armory.TagInfo{ID: t.ID, Name: t.Name, Slug: t.Slug, Color: t.Color}
		}
		result[eid] = infos
	}
	return result, nil
}

// armoryRelationMetadataAdapter wraps the relations service to implement
// armory.RelationMetadataUpdater. Used by the transaction service to decrement
// shop stock when a purchase is made.
type armoryRelationMetadataAdapter struct {
	svc relations.RelationService
}

// UpdateMetadata updates the metadata JSON for a relation.
func (a *armoryRelationMetadataAdapter) UpdateMetadata(ctx context.Context, id int, metadata json.RawMessage) error {
	return a.svc.UpdateMetadata(ctx, id, metadata)
}

// UpdateMetadataIf delegates the conditional write used for shop stock.
func (a *armoryRelationMetadataAdapter) UpdateMetadataIf(ctx context.Context, id int, expected, metadata json.RawMessage) (bool, error) {
	return a.svc.UpdateMetadataIf(ctx, id, expected, metadata)
}

// entityMapVerifierAdapter wraps maps.MapService to implement
// entities.MapCampaignVerifier. Used by entityService.AssignMap to
// confirm a map exists AND lives in the entity's own campaign before
// writing entities.map_id. The FK alone catches non-existence; this
// adapter closes the cross-campaign IDOR (Scribe in campaign A cannot
// point an entity at a map from campaign B).
type entityMapVerifierAdapter struct {
	svc maps.MapService
}

// MapExistsInCampaign returns true only when the map exists AND its
// CampaignID matches. Map-not-found is NOT an error here — it's just
// false, since the caller's question is "is this a valid choice?"
func (a *entityMapVerifierAdapter) MapExistsInCampaign(ctx context.Context, mapID, campaignID string) (bool, error) {
	m, err := a.svc.GetMap(ctx, mapID)
	if err != nil {
		// Treat "not found" as a clean false; bubble other errors.
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == http.StatusNotFound {
			return false, nil
		}
		return false, err
	}
	if m == nil {
		return false, nil
	}
	return m.CampaignID == campaignID, nil
}

// entityMediaVerifierAdapter wraps media.MediaService to implement
// entities.MediaCampaignVerifier. Used by entityService.UpdateImage /
// UpdateCoverImage to confirm a media file exists AND lives in the
// entity's own campaign before writing it into an image field — the
// same cross-campaign IDOR that entityMapVerifierAdapter closes for
// map_id.
type entityMediaVerifierAdapter struct {
	svc media.MediaService
}

// MediaExistsInCampaign returns true only when the media file exists AND
// its CampaignID matches. Not-found is a clean false, not an error — the
// caller only wants to know "is this a valid choice?".
func (a *entityMediaVerifierAdapter) MediaExistsInCampaign(ctx context.Context, mediaID, campaignID string) (bool, error) {
	f, err := a.svc.GetByID(ctx, mediaID)
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == http.StatusNotFound {
			return false, nil
		}
		return false, err
	}
	// A token loop is a video: it is never a page's picture or cover.
	if f == nil || f.IsBound() || f.IsTokenLoop() {
		return false, nil
	}
	return f.CampaignID != nil && *f.CampaignID == campaignID, nil
}

// TokenMediaKind tells the entities service what a token key's media id is: a
// picture or a token loop of the page's campaign, or nothing it may use.
// Not-found, another campaign's file and a file only a note or page may open
// are all "missing", so the answer cannot be used to probe for media.
func (a *entityMediaVerifierAdapter) TokenMediaKind(ctx context.Context, mediaID, campaignID string) (entities.TokenMediaKind, error) {
	f, err := a.svc.GetByID(ctx, mediaID)
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == http.StatusNotFound {
			return entities.TokenMediaMissing, nil
		}
		return entities.TokenMediaMissing, err
	}
	if f == nil || f.IsBound() || f.InTrash() || f.CampaignID == nil || *f.CampaignID != campaignID {
		return entities.TokenMediaMissing, nil
	}
	switch {
	case f.IsTokenLoop():
		return entities.TokenMediaLoop, nil
	case f.IsImage():
		return entities.TokenMediaPicture, nil
	}
	return entities.TokenMediaMissing, nil
}

// mapMediaVerifierAdapter wraps media.MediaService to implement
// maps.MediaVerifier. A picture placed on a map must be an image of the map's
// own campaign, or one campaign could pull another's artwork onto its map by
// guessing a media id.
type mapMediaVerifierAdapter struct {
	svc media.MediaService
}

// ImageInCampaign is true only for an existing image file of the campaign.
// Not-found is a clean false so the caller answers the same for "no such
// file" and "someone else's file".
func (a *mapMediaVerifierAdapter) ImageInCampaign(ctx context.Context, mediaID, campaignID string) (bool, error) {
	f, err := a.svc.GetByID(ctx, mediaID)
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == http.StatusNotFound {
			return false, nil
		}
		return false, err
	}
	if f == nil || f.IsBound() || f.CampaignID == nil || *f.CampaignID != campaignID {
		return false, nil
	}
	return strings.HasPrefix(f.MimeType, "image/"), nil
}

// MediaCampaign names the campaign a media file belongs to, for the boot
// sweep that clears map pictures naming another campaign's file.
func (a *mapMediaVerifierAdapter) MediaCampaign(ctx context.Context, mediaID string) (string, bool, error) {
	f, err := a.svc.GetByID(ctx, mediaID)
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == http.StatusNotFound {
			return "", false, nil
		}
		return "", false, err
	}
	if f == nil {
		return "", false, nil
	}
	if f.CampaignID == nil {
		return "", true, nil
	}
	return *f.CampaignID, true, nil
}

// armoryShopCheckerAdapter wraps entities.EntityService to implement
// armory.ShopEntityChecker: an entity counts as a shop only when it is in the
// campaign and its entity type slug is "shop".
type armoryShopCheckerAdapter struct {
	svc entities.EntityService
}

// IsShopInCampaign reports false (not an error) for a missing entity.
func (a *armoryShopCheckerAdapter) IsShopInCampaign(ctx context.Context, campaignID, entityID string) (bool, error) {
	ent, err := a.svc.GetByID(ctx, entityID)
	if err != nil {
		var appErr *apperror.AppError
		if errors.As(err, &appErr) && appErr.Code == http.StatusNotFound {
			return false, nil
		}
		return false, err
	}
	return ent.CampaignID == campaignID && ent.TypeSlug == "shop", nil
}

// armoryLookEntityAdapter wraps entities.EntityService to implement
// armory.LookEntityFinder: the look endpoints accept any page in the
// campaign, since a Remnant's page holds the look its items inherit.
type armoryLookEntityAdapter struct {
	svc entities.EntityService
}

// EntityName reports ok=false (not an error) for a missing entity or one in
// another campaign.
func (a *armoryLookEntityAdapter) EntityName(ctx context.Context, campaignID, entityID string) (string, bool, error) {
	ent, err := a.svc.GetByID(ctx, entityID)
	if err != nil {
		var appErr *apperror.AppError
		if errors.As(err, &appErr) && appErr.Code == http.StatusNotFound {
			return "", false, nil
		}
		return "", false, err
	}
	if ent.CampaignID != campaignID {
		return "", false, nil
	}
	return ent.Name, true, nil
}

// armoryRelationFinderAdapter wraps the relations service to implement
// armory.RelationFinder. Used by the transaction service to validate stock
// before a purchase.
type armoryRelationFinderAdapter struct {
	svc relations.RelationService
}

// GetByID retrieves a relation by ID, mapping to the armory.RelationInfo type.
func (a *armoryRelationFinderAdapter) GetByID(ctx context.Context, id int) (*armory.RelationInfo, error) {
	rel, err := a.svc.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &armory.RelationInfo{
		ID:             rel.ID,
		Metadata:       rel.Metadata,
		CampaignID:     rel.CampaignID,
		SourceEntityID: rel.SourceEntityID,
		TargetEntityID: rel.TargetEntityID,
		RelationType:   rel.RelationType,
		DmOnly:         rel.DmOnly,
	}, nil
}

// packageLister is the part of the package catalog the system loader reads.
type packageLister interface {
	ListPackages(ctx context.Context) ([]packages.Package, error)
}

// loadSystemsFromPackages loads the installed version of every approved or
// deprecated system package into the system registry; a deprecated one is
// promised to keep running. The catalog, not the folders on disk, decides what
// is served: a removed or unapproved package's leftover folders never load.
func (a *App) loadSystemsFromPackages(pkgService packageLister) {
	pkgs, err := pkgService.ListPackages(context.Background())
	if err != nil {
		slog.Warn("failed to list packages for system loading", slog.Any("error", err))
		return
	}

	for _, pkg := range pkgs {
		if pkg.Type != packages.PackageTypeSystem {
			continue
		}
		served := pkg.Status == packages.StatusApproved || pkg.Status == packages.StatusDeprecated
		if pkg.InstallPath == "" || !served {
			continue
		}
		if err := systems.LoadAdditionalDir(pkg.InstallPath); err != nil {
			slog.Warn("failed to load package system",
				slog.String("package", pkg.Slug),
				slog.String("path", pkg.InstallPath),
				slog.Any("error", err),
			)
		}
	}
}

// registerManifestRenderers walks every loaded system manifest and
// auto-registers an EntityShowRenderer for every entry in its `renderers`
// field, letting JSON-only system packages ship page-level renderers
// without shipping Go: the manifest declares {slug, widget} pairs, and
// the renderer emits the widget mount point and lets boot.js take over.
//
// Must be called after loadSystemsFromPackages (so packaged manifests are
// in the registry) and before SetGlobalEntityShowRendererRegistry (so
// the global is published with renderers already in place — no observable
// half-built state for incoming requests).
func registerManifestRenderers(showRegistry *entities.EntityShowRendererRegistry) {
	for _, manifest := range systems.Registry() {
		if manifest == nil {
			continue
		}
		for _, r := range manifest.Renderers {
			renderer := entities.MakeWidgetMountRenderer(r.Widget)
			// A renderer binds by slug (a system's own type) or by preset_category
			// (the system-agnostic seam — fills a Chronicle-owned category). The
			// manifest validator guarantees exactly one is set.
			if r.Slug != "" {
				showRegistry.Register(r.Slug, renderer)
			} else if r.PresetCategory != "" {
				showRegistry.RegisterByPresetCategoryFor(manifest.ID, r.PresetCategory, renderer)
			}
		}
	}
}

// RegisterRoutes sets up all application routes. It registers public routes
// directly and delegates to each plugin's route registration function.
//
// This is the single place where all routes are aggregated. When a new
// plugin is added, its routes are registered here.
func (a *App) RegisterRoutes() {
	e := a.Echo

	// --- Public Routes (no auth required) ---

	// Health check endpoint for Docker/Cosmos health monitoring.
	// Pings both MariaDB and Redis to report actual infrastructure health.
	// Registered on both /healthz (Kubernetes convention) and /health (common alias).
	healthHandler := func(c *echo.Context) error {
		// While a restore has the site closed the database is being replaced,
		// so probing it would report a healthy site as down. The answer also
		// tells scripts/restore.sh that Chronicle itself is in maintenance.
		if a.Maintenance != nil && a.Maintenance.Active() {
			return c.JSON(http.StatusOK, map[string]string{"status": "maintenance"})
		}
		ctx, cancel := context.WithTimeout(c.Request().Context(), 3*time.Second)
		defer cancel()

		// Log full errors server-side but return only generic component names
		// to avoid leaking internal hostnames, ports, and driver details.
		if err := a.DB.PingContext(ctx); err != nil {
			slog.Error("health check failed: mariadb", slog.Any("error", err))
			return c.JSON(http.StatusServiceUnavailable, map[string]string{
				"status": "unhealthy",
				"error":  "mariadb unavailable",
			})
		}
		if err := a.Redis.Ping(ctx).Err(); err != nil {
			slog.Error("health check failed: redis", slog.Any("error", err))
			return c.JSON(http.StatusServiceUnavailable, map[string]string{
				"status": "unhealthy",
				"error":  "redis unavailable",
			})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	}
	e.GET("/healthz", healthHandler)
	e.GET("/health", healthHandler)
	e.POST(middleware.CSPReportPath, middleware.CSPReportHandler(), middleware.RateLimit(120, time.Minute))

	// wsRevoker is wired into syncapi, addons and campaigns below, well
	// before wsHub is constructed further down — see wsRevokerHolder.
	wsRevoker := &wsRevokerHolder{}

	// --- Plugin Routes ---

	// Auth plugin: login, register, logout (public routes).
	authRepo := auth.NewUserRepository(a.DB)
	authService := auth.NewAuthService(authRepo, a.Redis, a.Config.Auth.SessionTTL)
	authHandler := auth.NewHandler(authService, a.Config.Auth.SessionTTL)
	auth.RegisterRoutes(e, authHandler)
	// The scene behind the sign-in tabs loads only where its mount appears.
	a.registerPlugin(PluginRegistration{
		Slug: "auth",
		Widgets: []PluginWidget{
			{Name: "signin-scene", Scripts: []string{"/static/js/widgets/signin_scene.js"}},
		},
	})

	// SMTP plugin: outbound email for transfers, password resets.
	smtpRepo := smtp.NewSMTPRepository(a.DB)
	smtpService := smtp.NewSMTPService(smtpRepo, a.Config.Auth.SecretKey)
	smtpHandler := smtp.NewHandler(smtpService)

	// Register smtp in the App's metadata registry. HealthCheck wraps the
	// existing PluginHealth registry lookup for a uniform health signal.
	a.registerPlugin(PluginRegistration{
		Slug: smtp.PluginSlug,
		HealthCheck: func() error {
			if a.PluginHealth != nil && !a.PluginHealth.IsHealthy(smtp.PluginHealthKey) {
				return errors.New("smtp schema unhealthy")
			}
			return nil
		},
	})

	// Wire SMTP into auth service for password reset emails.
	auth.ConfigureMailSender(authService, smtpService, a.Config.BaseURL)
	// Two-factor keys are stored encrypted under a key derived from the site secret.
	auth.ConfigureTwoFactor(authService, a.Config.Auth.SecretKey)
	// Provider sign-in keeps its client secret sealed under the site secret too.
	auth.ConfigureOIDC(authService, auth.NewOIDCStore(a.DB), a.Config.Auth.SecretKey, a.Config.BaseURL)

	// Entities plugin: entity types + entity CRUD (must be created before
	// campaigns so we can pass EntityService as the EntityTypeSeeder).
	entityTypeRepo := entities.NewEntityTypeRepository(a.DB)
	entityRepo := entities.NewEntityRepository(a.DB)
	entityPermRepo := entities.NewEntityPermissionRepository(a.DB)
	entityService := entities.NewEntityService(entityRepo, entityTypeRepo, entityPermRepo)
	// A game system's one-time field switch (Draw Steel's treasure fields for
	// Items). The offers come from the enabled system, which is resolved once
	// the system handler exists further down.
	fieldSwitchOffers := &fieldSwitchOfferSource{types: entityService}
	// A companion's served numbers can follow its hero's, as the enabled game
	// system declares. servedEntities carries that overlay and is handed only
	// to paths that serve pages, never to one that writes a whole map back.
	companionFollow := &companionFollowSource{}
	entityService.SetCompanionFollow(companionFollow)
	servedEntities := entities.NewCompanionFollowReader(entityService, companionFollow)
	fieldSwitchService := entities.NewFieldSwitchService(entities.NewFieldSwitchRepository(a.DB), entityTypeRepo, fieldSwitchOffers.offer)
	fieldSwitchService.SetSearchReindex(func(ctx context.Context, typeID int) (int, error) {
		return entities.ReindexSearchText(ctx, entityRepo, entityTypeRepo, typeID)
	})

	// Pages saved before search_text stopped indexing what not every reader
	// may see (GM-only text, mention names, restricted field values) still
	// carry it until edited; recompute those rows. Idempotent, so it is a
	// no-op on later boots; detached so a large campaign can't stall startup.
	go func() {
		n, err := entities.ReindexSearchText(a.ShutdownCtx, entityRepo, entityTypeRepo, 0)
		if err != nil {
			slog.Warn("entities: search_text reindex stopped", slog.Any("error", err), slog.Int("rewritten", n))
			return
		}
		if n > 0 {
			slog.Info("entities: search_text reindexed", slog.Int("rewritten", n))
		}
	}()

	// One-shot heal of legacy auto-pluralize defaults that produced
	// "Mapss"-style values (name="Maps", plural="Mapss"). Idempotent;
	// failures are logged but never block boot. Runs in a goroutine
	// so a hung query can't stall startup.
	go func() {
		n, err := entityService.HealAutoPluralizedTypes(context.Background())
		if err != nil {
			slog.Warn("entity_types: doubled-plural heal failed", slog.Any("error", err))
			return
		}
		if n > 0 {
			slog.Info("entity_types: doubled-plural heal corrected rows", slog.Int("rows", n))
		}
	}()

	// Campaigns plugin: CRUD, membership, ownership transfer.
	// EntityService is passed as EntityTypeSeeder to seed defaults on campaign creation.
	userFinder := campaigns.NewUserFinderAdapter(authRepo)
	campaignRepo := campaigns.NewCampaignRepository(a.DB)
	campaignService := campaigns.NewCampaignService(campaignRepo, userFinder, smtpService, entityService, a.Config.BaseURL)
	// Drops a user's live sockets when their co-DM grant is pulled, so a
	// stale IsDmGranted resolved at connect time can't outlive the grant.
	// See wsRevokerHolder — wsHub itself is constructed further down.
	// The same changes end AI connector keys; aiKeys.svc is set where the
	// connector is wired.
	aiKeys := &aiKeyKeeper{}
	campaignService.SetConnectionRevoker(campaignRevokers{wsRevoker, aiKeys})

	// One-time, idempotent boot reconciler: convert any campaign still on the
	// legacy sidebar model onto the unified items model. Runs synchronously
	// before serving so a straggler never renders the default sidebar in
	// place of its saved order.
	if n, err := campaignService.EnsureSidebarItems(context.Background()); err != nil {
		slog.Error("sidebar items reconcile failed", slog.String("error", err.Error()))
	} else if n > 0 {
		slog.Info("sidebar items reconcile: converted legacy campaigns", slog.Int("campaigns", n))
	}

	campaignHandler := campaigns.NewHandler(campaignService)
	campaignHandler.SetBaseURL(a.Config.BaseURL)
	campaignHandler.SetEntityLister(&entityTypeListerAdapter{svc: entityService})
	campaignHandler.SetRecentEntityLister(&recentEntityListerAdapter{svc: entityService})
	campaignHandler.SetCustomizeCategoryLister(&customizeCategoryAdapter{svc: entityService})
	// The header's Customize brush: a page's category, and the person's own
	// choice to hide the brush.
	campaignHandler.SetPageCategoryLookup(&pageCategoryAdapter{svc: entityService})
	campaignHandler.SetBrushPrefs(&brushPrefsAdapter{svc: authService})
	// The person's own choice to put the top bar's Store icon away.
	campaignHandler.SetStorePrefs(&storePrefsAdapter{svc: authService})
	customizeDrafts := campaigns.NewCustomizeDraftService(campaigns.NewCustomizeDraftRepository(a.DB))
	campaignHandler.SetCustomizeDrafts(customizeDrafts)
	// Publishing a draft's field list would undo a field switch, so the
	// switch waits until that draft is published or discarded.
	fieldSwitchService.SetDraft(draftReplacesFields(customizeDrafts))
	// After the look, which NewHandler registers first: a category's menu
	// setting is applied on top of the saved sidebar.
	campaignHandler.RegisterCustomizeSection(newCategoriesSection(entityService, campaignService))
	// How conditions look on tokens: a "Tokens and effects" tab whose choices
	// are the campaign's own setting (customize_effectlooks.go).
	effectLooksNotifier := &effectLooksLive{}
	campaignHandler.RegisterCustomizeSection(newEffectLooksSection(campaignService, effectLooksNotifier))
	campaignHandler.SetTableRulesChanged(effectLooksNotifier.TableRulesChanged)
	campaignHandler.RegisterCustomizeTab(entities.EffectLooksTabFactory(func(ctx context.Context, campaignID string) ([]entities.Entity, error) {
		return entityService.ListClaimed(ctx, campaignID, int(campaigns.RoleOwner), "")
	}))
	groupRepo := campaigns.NewGroupRepository(a.DB)
	if n, err := groupRepo.PruneNonMemberGroupRows(context.Background()); err != nil {
		slog.Error("pruning group rows of removed members failed", slog.Any("error", err))
	} else if n > 0 {
		slog.Info("pruned group rows of removed members", slog.Int64("rows", n))
	}
	// Pages and tags shared with someone by name stop being shared when they
	// leave or are removed; the prune clears grants left by earlier removals.
	memberGrants := entities.NewMemberGrants(a.DB)
	if n, err := memberGrants.PruneNonMembers(context.Background()); err != nil {
		slog.Error("pruning page and tag grants of removed members failed", slog.Any("error", err))
	} else if n > 0 {
		slog.Info("pruned page and tag grants of removed members", slog.Int64("rows", n))
	}
	campaigns.OnMemberRemoved(campaignService, func(ctx context.Context, campaignID, userID string) {
		if err := memberGrants.DropInCampaign(ctx, campaignID, userID); err != nil {
			slog.Error("dropping a former member's page and tag grants failed",
				slog.String("campaign_id", campaignID), slog.String("user_id", userID), slog.Any("error", err))
		}
	})
	groupService := campaigns.NewGroupService(groupRepo)
	campaignHandler.SetGroupService(groupService)
	// Player groups are the campaign's named lists of players; the DM
	// Screen's level-up extras resolve them through playerGroupService.
	playerGroupService := campaigns.NewPlayerGroupService(campaigns.NewPlayerGroupRepository(a.DB), campaignRepo)
	campaignHandler.SetPlayerGroupService(playerGroupService)
	campaigns.RegisterRoutes(e, campaignHandler, campaignService, authService)

	// Campaign invites.
	inviteRepo := campaigns.NewInviteRepository(a.DB)
	inviteService := campaigns.NewInviteService(inviteRepo, campaignRepo, smtpService, a.Config.BaseURL)
	inviteHandler := campaigns.NewInviteHandler(inviteService, campaignService, a.Config.BaseURL)
	campaignHandler.SetInviteService(inviteService)
	campaigns.RegisterInviteRoutes(e, inviteHandler, campaignService, authService)
	// The desk's Invited row counts the invitations still waiting.
	campaignHandler.SetInviteLister(inviteService)
	// Every Manage page shows its own figures beside its title, built by the
	// same service the desk uses.
	layouts.SetManageFigure(campaignHandler.ManageFigure)
	// Every Campaign settings page wears the campaign's banner above its tabs.
	layouts.SetManageMast(campaignHandler.ManageMast)

	// Guest codes: the owner's card, and auth's join page redeeming them.
	// A guest exists only for their campaign, so removing them from it or
	// deleting it ends their account.
	guestCodeService := campaigns.NewGuestCodeService(campaigns.NewGuestCodeRepository(a.DB), campaignRepo)
	campaignHandler.SetInviteBox(inviteService, guestCodeService, a.Config.BaseURL)
	auth.ConfigureGuests(authService, guestCodeService)
	campaigns.ConfigureVisitPasses(campaignService, guestCodeService)
	// Before the membership step: when the account is a member already, that
	// one deletes the guest's membership, and their table limits go with it.
	if a.PluginHealth.IsHealthy(tablelimits.PluginSlug) {
		auth.OnGuestMerged(authService, tablelimits.NewRepository(a.DB).CopyToMember)
	}
	auth.OnGuestMerged(authService, guestCodeService.MoveGuestMembership)
	campaigns.OnMemberRemoved(campaignService, authService.EndGuest)
	campaigns.OnCampaignDeleted(campaignService, authService.EndCampaignGuests)

	// About/Welcome page -- Chronicle marketing and feature highlights.
	e.GET("/about", func(c *echo.Context) error {
		return middleware.Render(c, http.StatusOK, pages.AboutPage())
	}, auth.OptionalAuth(authService))

	// Entity routes (campaign-scoped, registered after campaign service exists).
	sidebarNodeRepo := entities.NewSidebarNodeRepository(a.DB)
	entityService.SetSidebarNodeRepo(sidebarNodeRepo)
	favoriteRepo := entities.NewFavoriteRepository(a.DB)
	entityHandler := entities.NewHandler(entityService)

	// Discover page (/) -- browse public campaigns. Uses OptionalAuth so
	// authenticated users get the App layout with sidebar, while guests
	// see a standalone page with signup CTA.
	discoverPages := discoverPagesAdapter{pages: entities.NewVisitorPages(a.DB, entityHandler)}
	// The calendar is built further down, so its answer is filled in there.
	frontSky := func(context.Context, string) string { return "" }
	e.GET("/", func(c *echo.Context) error {
		worlds := campaigns.BuildDiscover(c.Request().Context(), campaignService, discoverPages)
		if worlds.WantsSky() {
			worlds.SkyCalendarID = frontSky(c.Request().Context(), worlds.Lead.ID)
		}
		if auth.GetSession(c) != nil {
			return middleware.Render(c, http.StatusOK, pages.DiscoverAuthPage(worlds))
		}
		return middleware.Render(c, http.StatusOK, pages.DiscoverPublicPage(worlds))
	}, auth.OptionalAuth(authService))

	entityHandler.SetFieldSwitch(fieldSwitchService)
	// A practice hero's table has its own plugin migration, so it is gated on
	// that slug alone; when it did not apply the repository is nil and every
	// hook skips it, and the Standing block is unaffected.
	var practiceRepo entities.PracticeRepository
	if a.PluginHealth.IsHealthy(practiceschema.SchemaSlug) {
		practiceRepo = entities.NewPracticeRepository(a.DB)
	}
	entityHandler.SetSidebarNodeRepo(sidebarNodeRepo)
	entityHandler.SetMenuRows(entities.NewMenuRowRepository(a.DB))
	folderService := entities.NewFolderService(sidebarNodeRepo, entityRepo, entityTypeRepo, entities.NewChildOrderRepository(a.DB), entities.NewSidebarPinRepository(a.DB))
	entityHandler.SetFolderService(folderService)
	entityHandler.SetFavoriteRepo(favoriteRepo)
	entityHandler.SetSavedFilterRepo(entities.NewSavedFilterRepository(a.DB))
	entities.RegisterRoutes(e, entityHandler, campaignService, authService)
	// The creator's card borders are a "Hero creator" tab on the Customize page;
	// the campaigns plugin only hosts it, the section it saves into is
	// herolooks (customize_herolooks.go).
	campaignHandler.RegisterCustomizeTab(entities.CustomizeTabFactory())

	// Expose the entities plugin's embedded static assets at
	// /static/plugins/entities/ (js/characters.js, the Characters page's
	// mini→full launch enhancement, and the scripts below, each loaded on
	// sight: the Contents block's, Standing's, the Family tree's and the
	// Characters page's hero builder, the hero creator, the own-entries page,
	// the chip naming a page's layout, and
	// the search page's Alpine component).
	a.registerPlugin(PluginRegistration{
		Slug:     entities.PluginSlug,
		StaticFS: echo.MustSubFS(entities.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			{Name: entities.ContentsWidgetName, Scripts: []string{"js/page_contents.js"}},
			{Name: "standing", Scripts: []string{"js/standing.js"}},
			{Name: entities.FamilyTreeWidgetName, Scripts: []string{"js/family_tree.js"}},
			{Name: "hero-builder", Scripts: []string{"js/hero_rules_lines.js", "js/hero_borders.js", "js/hero_border_picker.js", "js/own_entry_editor.js", "js/hero_builder.js"}},
			{Name: "hero-creator", Scripts: []string{"js/hero_rules_lines.js", "js/hero_borders.js", "js/hero_border_picker.js", "js/own_entry_editor.js", "js/hero_stage.js", "js/hero_portrait.js", "js/hero_burst.js", "js/hero_hands_drag.js", "js/hero_hands.js", "js/hero_creator.js"}},
			{Name: "hero-portrait", Scripts: []string{"js/hero_portrait.js"}},
			{Name: "hero-tryout", Scripts: []string{"js/hero_tryout.js"}},
			{Name: "hero-looks", Scripts: []string{"js/hero_borders.js", "js/hero_border_picker.js", "js/hero_workshop.js", "js/hero_looks.js"}},
			{Name: "effect-looks", Scripts: []string{"js/effect_looks.js"}},
			{Name: "own-entries", Scripts: []string{"js/hero_borders.js", "js/hero_border_picker.js", "js/own_entry_editor.js", "js/own_entries.js"}},
			{Name: "page-layout-chip", Scripts: []string{"js/page_layout_chip.js"}},
			{Name: "search-page", Scripts: []string{"js/search_page.js"}},
			{Name: "brochure", Scripts: []string{"js/brochure.js"}},
		},
	})

	// Content template routes (entity content blueprints).
	contentTemplateRepo := entities.NewContentTemplateRepository(a.DB)
	// One-time, idempotent: built-in templates still as first seeded get
	// prompts that vanish when written over. Best-effort, never blocks startup.
	if store, ok := contentTemplateRepo.(entities.TemplatePromptStore); ok {
		if n, err := entities.ReconcileTemplatePrompts(context.Background(), store); err != nil {
			slog.Error("entities: template prompt reconcile failed", slog.Any("error", err))
		} else if n > 0 {
			slog.Info("entities: template prompt reconcile updated templates", slog.Int64("templates", n))
		}
	}
	contentTemplateService := entities.NewContentTemplateService(contentTemplateRepo, entityTypeRepo)
	contentTemplateHandler := entities.NewContentTemplateHandler(contentTemplateService, entityService)
	entities.RegisterContentTemplateRoutes(e, contentTemplateHandler, campaignService, authService)
	campaignService.SetContentTemplateSeeder(contentTemplateService)
	entityHandler.SetContentTemplateService(contentTemplateService)
	campaignHandler.RegisterCustomizeSection(newTemplatesSection(contentTemplateService))

	// Worldbuilding prompt routes (guided writing prompts for content creators).
	wbPromptRepo := entities.NewWorldbuildingPromptRepository(a.DB)
	wbPromptService := entities.NewWorldbuildingPromptService(wbPromptRepo, entityTypeRepo)
	wbPromptHandler := entities.NewWorldbuildingPromptHandler(wbPromptService)
	entities.RegisterWorldbuildingPromptRoutes(e, wbPromptHandler, campaignService, authService)
	campaignService.SetWorldbuildingPromptSeeder(wbPromptService)

	// Layout preset routes (reusable page layout configurations).
	layoutPresetRepo := entities.NewLayoutPresetRepository(a.DB)
	layoutPresetService := entities.NewLayoutPresetService(layoutPresetRepo)
	layoutPresetHandler := entities.NewLayoutPresetHandler(layoutPresetService)
	entities.RegisterLayoutPresetRoutes(e, layoutPresetHandler, campaignService, authService)
	campaignService.SetLayoutPresetSeeder(layoutPresetService)

	// Which page types are characters and which are NPCs is the owner's
	// choice, kept in the campaign settings; a new campaign starts with the
	// types its defaults provide.
	characterListService := entities.NewCharacterListService(entityService, &characterListStore{camps: campaignService})
	campaignService.SetCharacterListSeeder(characterListService)
	characterListService.SetPanelPlacer(entityService)
	entityHandler.SetCharacterLists(characterListService)
	if s, ok := entityService.(interface {
		SetNPCTypes(entities.NPCTypeLister)
	}); ok {
		s.SetNPCTypes(characterListService.NPCTypeIDs)
	}

	// Media plugin: file upload, storage, thumbnailing, serving.
	// Graceful degradation: if the media directory can't be created, log a warning
	// but don't crash -- the rest of the app keeps running.
	mediaRepo := media.NewMediaRepository(a.DB)
	mediaService := media.NewMediaService(mediaRepo, a.Config.Upload.MediaPath, a.Config.Upload.MaxSize)
	campaignHandler.RegisterDeskProvider(media.NewDeskProvider(mediaService))
	if err := mediaService.ValidateMediaPath(); err != nil {
		slog.Warn("media storage validation failed; uploads may not work",
			slog.Any("error", err),
		)
	}
	mediaHandler := media.NewHandler(mediaService)

	// Settings service is built here (instead of with the other admin
	// services below) because the media body-limit middleware needs to
	// resolve the live max-upload-size from settings on every request.
	// Without this ordering, the body-limit would freeze at the env-var
	// default forever and admin changes wouldn't take effect.
	settingsRepo := settings.NewSettingsRepository(a.DB)
	settingsService := settings.NewSettingsService(settingsRepo)
	mediaService.SetStorageLimiter(&storageLimiterAdapter{svc: settingsService})

	// The auth service reads the site registration mode from settings and
	// validates invite-only signups against live campaign invites. Both
	// deps are optional at the auth layer (nil ⇒ open).
	auth.ConfigureRegistrationGate(authService, settingsService, &registrationInviteCheckerAdapter{invites: inviteService})

	// Migration 26 added media_files.content_hash for per-campaign upload
	// dedup. Existing rows from before the migration have NULL hashes —
	// run the backfill in a detached goroutine so a campaign with
	// thousands of legacy media files doesn't stall startup. New uploads
	// always populate the hash inline; this only catches the gap.
	// Uses a.ShutdownCtx (not context.Background()) so the backfill stops
	// on graceful shutdown instead of continuing to work against a closing
	// DB connection (#711); BackfillContentHashes already checks ctx.Done()
	// between batches.
	go func() {
		n, err := mediaService.BackfillContentHashes(a.ShutdownCtx, 100)
		if err != nil {
			slog.Warn("media: content_hash backfill aborted", slog.Any("error", err), slog.Int("hashed_so_far", n))
			return
		}
		if n > 0 {
			slog.Info("media: content_hash backfill complete", slog.Int("hashed", n))
		}
	}()

	// Resolver consulted by the media body-limit middleware on every
	// /media/upload to honor the live admin-configured limit. Falls back
	// to the env-var value if the settings lookup fails so a transient
	// DB hiccup can't block all uploads.
	resolveMaxUpload := func(c *echo.Context) int64 {
		userID := auth.GetUserID(c)
		if eff, err := settingsService.GetEffectiveLimits(c.Request().Context(), userID, ""); err == nil && eff != nil {
			if eff.MaxUploadSize > 0 {
				return eff.MaxUploadSize
			}
		}
		return a.Config.Upload.MaxSize
	}

	// Initialize HMAC URL signer for secure media access. The same secret
	// feeds foundry_vtt.NewTokenSigner below, where it signs per-campaign
	// manifest tokens Foundry stores indefinitely — an in-memory-only secret
	// discarded on restart would silently invalidate every outstanding
	// token, so LoadOrInitSigningSecret persists the auto-generated one.
	signingSecret, secretSource, secretErr := media.LoadOrInitSigningSecret(
		a.Config.Upload.SigningSecret,
		a.Config.Upload.SigningSecretFile,
	)
	switch secretSource {
	case media.SecretFromEnv:
		// Operator-managed via MEDIA_SIGNING_SECRET; nothing to log.
	case media.SecretFromFile:
		slog.Info("media signing secret loaded from persisted file",
			slog.String("path", a.Config.Upload.SigningSecretFile))
	case media.SecretGeneratedAndPersisted:
		slog.Warn("MEDIA_SIGNING_SECRET not set; generated a new secret and "+
			"persisted it. Subsequent restarts will reuse this secret. For "+
			"production, set MEDIA_SIGNING_SECRET in env so the secret is "+
			"managed alongside other credentials.",
			slog.String("path", a.Config.Upload.SigningSecretFile))
	case media.SecretGeneratedInMemory:
		slog.Error("MEDIA_SIGNING_SECRET not set AND failed to persist a "+
			"generated secret. Foundry manifest tokens WILL be invalidated "+
			"on next restart. Set MEDIA_SIGNING_SECRET in env, or ensure "+
			"the configured path is writable.",
			slog.Any("error", secretErr),
			slog.String("path", a.Config.Upload.SigningSecretFile))
	}
	if secretErr != nil && secretSource != media.SecretGeneratedInMemory {
		// Non-fatal soft error (e.g., read error on a stale file
		// that we recovered from by regenerating). Surface it so
		// the operator can investigate.
		slog.Warn("media signing secret load reported a recoverable error",
			slog.Any("error", secretErr),
			slog.String("source", string(secretSource)))
	}
	var urlSigner *media.URLSigner
	if signingSecret != "" {
		urlSigner = media.NewURLSigner(signingSecret)
		mediaHandler.SetURLSigner(urlSigner)
	}

	// Avatar uploads go through the media pipeline: the auth plugin's upload
	// handler never touches disk itself, so it gets the same magic-byte
	// validation, EXIF stripping/re-encode and disk-space checks every other
	// upload gets (not the per-campaign storage quota — an avatar has no
	// campaign; auth/routes.go rate-limits the route instead). Wired here
	// (rather than at auth.NewHandler) because it needs mediaService, and
	// for a display-ready URL, the same signer media's own Upload handler
	// uses.
	avatarUploader := &avatarUploaderAdapter{svc: mediaService, signer: urlSigner}
	auth.ConfigureAvatarUploader(authService, avatarUploader)

	// One-time, idempotent startup migration for avatar_path rows still
	// pointing at a dead legacy /uploads/avatars/ web path: moves the file
	// into the media store if it's still there (rare — that directory lived
	// outside the Docker volume), or clears the column so the default avatar
	// shows instead of a permanent 404 (the common case). Best-effort: logs
	// and never blocks startup.
	if moved, cleared, err := auth.ReconcileLegacyAvatarPaths(context.Background(), authRepo, avatarUploader, filepath.Join("uploads", "avatars")); err != nil {
		slog.Error("auth: legacy avatar path reconciler failed; some legacy avatar_path rows may still point at the dead /uploads/ path",
			slog.String("error", err.Error()))
	} else if moved > 0 || cleared > 0 {
		slog.Info("auth: legacy avatar path reconciler complete", slog.Int("moved", moved), slog.Int("cleared", cleared))
	}

	// Wire campaign membership checker for private media access control.
	mediaHandler.SetMemberChecker(&mediaMemberCheckerAdapter{svc: campaignService})

	// ADR-058: a picture inherits the visibility of the pages that use it.
	// Reuses the same entityVisibilityFilterAdapter sessions, npcs and
	// armory wire above/below — never a second copy of the predicate.
	mediaHandler.SetEntityVisibilityFilter(&entityVisibilityFilterAdapter{svc: entityService})
	pagePictures := entities.NewPagePictures(a.DB, entityService)
	mediaHandler.SetPagePictures(pagePictures)
	mediaHandler.AddHiddenPictureUses(media.NewDirectorPictureUses(a.DB))
	// A degraded plugin has no tables to ask, and its failure must not take
	// the whole picture list down.
	if a.PluginHealth.IsHealthy(maps.PluginSlug) {
		mediaHandler.AddHiddenPictureUses(maps.HiddenTokenPictures{DB: a.DB})
	}
	if a.PluginHealth.IsHealthy(calendar.PluginSlug) {
		mediaHandler.AddHiddenPictureUses(calendar.EraVersionPictures{DB: a.DB})
	}

	// Same two seams, wired onto the service too, so mediaService.Upload
	// can decide whether a content-hash dedup match is safe to merge — a
	// decision made deep inside Upload, before any HTTP-layer check, so it
	// applies to every caller (notes attachments, campaign backdrops, the
	// Foundry sync API), not just the /media/upload route.
	mediaService.SetMemberChecker(&mediaMemberCheckerAdapter{svc: campaignService})
	mediaService.SetEntityVisibilityFilter(&entityVisibilityFilterAdapter{svc: entityService})
	mediaService.SetPagePictures(pagePictures)

	// Caches the entity-scoped access decision per (file, viewer) so a
	// lookup isn't repeated on every image request. Nil-safe if Redis init
	// failed.
	mediaHandler.SetCache(a.Redis)

	uploadsPerMin := uploadRate(settingsService, uploadCeilingTTL)
	media.RegisterRoutes(e, mediaHandler, authService, resolveMaxUpload, a.Config.Upload.ServeRateLimit, uploadsPerMin)
	// Campaign media routes registered after addon service init (needs media-gallery addon gating).

	// Admin plugin: site-wide management (users, campaigns, SMTP settings, storage).
	adminHandler := admin.NewHandler(authRepo, campaignService, smtpService)
	// Each admin's own sidebar pins; the sidebar's data names which pages can
	// be pinned, and the layout injector below reads the pins per request.
	adminNavPinService := admin.NewAdminNavPinService(admin.NewAdminNavPinRepository(a.DB), layouts.AdminNavPinnableHrefs())
	adminHandler.SetNavPinService(adminNavPinService)
	// Pass a function so the storage admin page reads the LIVE limit
	// (matching what the body-limit middleware enforces) rather than the
	// frozen-at-startup env value.
	adminHandler.SetMediaDeps(mediaRepo, mediaService, func() int64 {
		if g, err := settingsService.GetStorageLimits(context.Background()); err == nil && g != nil && g.MaxUploadSize > 0 {
			return g.MaxUploadSize
		}
		return a.Config.Upload.MaxSize
	})
	adminHandler.SetBaseURL(a.Config.BaseURL)

	// Site-wide admin change log, shown on admin Home. Other plugins write to
	// it through the adapter so none of them import admin.
	adminActivityService := admin.NewActivityService(admin.NewActivityRepository(a.DB))
	adminHandler.SetActivityService(adminActivityService)
	adminActivity := adminActivityAdapter{svc: adminActivityService}
	smtpHandler.SetActivityRecorder(adminActivity)
	adminGroup := admin.RegisterRoutes(e, adminHandler, authService, smtpHandler)

	// Admin Backup plugin: lists backup artifacts and exposes a "Run
	// backup" button that shells out to scripts/backup.sh under the
	// configured timeout.
	backupSvc := backup.NewService(backup.Config{
		ScriptPath: a.Config.BackupScriptPath,
		BackupDir:  a.Config.BackupDir,
		DBEnv:      a.Config.Database.ScriptEnv(),
	})
	backupHandler := backup.NewHandler(backupSvc)
	backupHandler.SetActivityRecorder(adminActivity)
	backupHandler.SetDownloadAuth(signingSecret, auth.GetUserID)
	backupHandler.SetScheduleStore(settingsRepo)
	backup.RegisterRoutes(adminGroup, backupHandler, auth.RequireReauth(authService))

	// Daily backup, when the owner turns it on under Admin > Backup.
	go backup.NewScheduler(backupSvc, settingsRepo, backupFailureMailer{users: authRepo, mail: smtpService, site: siteNameAdapter{settings: settingsService}}).Run(a.ShutdownCtx)

	// Admin Restore plugin: lists backup manifests in BACKUP_DIR and
	// shells out to scripts/restore.sh under a typed-RESTORE
	// confirmation. Reverses ADR-035's "sysadmin-only" stance — see
	// ADR-036 for the policy reasoning. Always registered: an empty
	// BACKUP_DIR (the documented way to turn the safety net off) leaves
	// the page saying the folder isn't configured and refuses every run.
	if a.Config.BackupDir == "" {
		slog.Warn("BACKUP_DIR is empty: pre-update backups, backups and restores are off")
	}
	restoreSvc := restore.NewService(restore.Config{
		ScriptPath: a.Config.RestoreScriptPath,
		BackupDir:  a.Config.BackupDir,
		DBEnv:      a.Config.Database.ScriptEnv(),
		State:      a.Maintenance,
		Activity:   adminActivity,
		Hooks: &restoreHooks{
			db:      a.DB,
			maxIdle: a.Config.Database.MaxIdleConns,
			rdb:     a.Redis,
			auth:    authService,
			ws:      wsRevoker,
			migrate: a.PostRestoreSchema,
		},
	})
	restoreHandler := restore.NewHandler(restoreSvc)
	restoreHandler.SetActor(auth.GetUserID)
	restore.RegisterRoutes(adminGroup, restoreHandler, auth.RequireReauth(authService), a.Maintenance)

	// Settings plugin route registration. The service + repo were
	// constructed earlier (above the media routes) so the body-limit
	// middleware can read live settings — see the resolveMaxUpload
	// closure. Per-user/campaign quotas wired via SetStorageLimiter
	// up there too. Here we just register the admin HTTP routes.
	settingsHandler := settings.NewHandler(settingsService)
	settingsHandler.SetActivityRecorder(adminActivity)
	settings.RegisterRoutes(adminGroup, settingsHandler)

	// Design Lab: admin-only page hosting the dynamic-surface demo (a live
	// character sheet built by the Chronicle.surface frame).
	designLabHandler := designlab.NewHandler()
	designlab.RegisterRoutes(adminGroup, designLabHandler)

	// Wire settings service into admin handler for the combined storage page.
	adminHandler.SetSettingsDeps(settingsService)

	// Site look: the admin page saves through the settings service and the
	// media adapter; new campaigns read the same look through the campaigns
	// service's narrow interface.
	adminHandler.SetSiteLookService(admin.NewSiteLookService(settingsService, &siteMediaAdapter{svc: mediaService}))
	// Account and site emails, and the default sender name, use the Site look name.
	siteNames := siteNameAdapter{settings: settingsService}
	auth.ConfigureSiteName(authService, siteNames)
	smtp.ConfigureSiteName(smtpService, siteNames)
	campaignService.SetSiteLookSource(settingsService)

	// Addons plugin: extension framework with per-campaign enable/disable toggles.
	addonRepo := addons.NewAddonRepository(a.DB)
	addonService := addons.NewAddonService(addonRepo)
	// A campaign made from now on starts with the usual set of features on.
	campaignService.SetFeatureEnabler(starterFeatures{addons: addonService})
	// A member's own sidebar pins are checked against the sidebar they see,
	// which only this composition root can draw.
	campaignService.SetNavSectionsSource(&navSectionsSource{entities: entityService, addons: addonService})
	// Drops live Foundry sockets when the Sync API addon is switched off
	// for a campaign, so a socket that authenticated while it was on can't
	// keep receiving after it's off. See wsRevokerHolder.
	addonService.SetConnectionRevoker(wsRevoker)
	// Auto-register discovered game systems as addons so new systems
	// (from internal/systems/, package manager, or GitHub) appear in the
	// addon UI without hardcoded definitions.
	a.loadSystemsFromPackages(packages.NewPackageRepository(a.DB))
	// Converge field marks from the systems just loaded onto existing types.
	// It must start after the package load above, or it reads a registry
	// without the packaged systems and a restart converges nothing for them.
	// It writes only the fields column; the one layout_json reconciler
	// (placePageExtrasOnce) runs synchronously later in boot, so no two
	// reconcilers rewrite the same layout, and a new layout_json reconciler
	// must run beside that one, not in a goroutine of its own. Detached so
	// a slow query can't stall startup.
	go reconcileFieldsFromSystems(context.Background(), entityService)
	sysAddonInfos := systems.AddonInfos()
	slog.Info("registering system addons at startup", slog.Int("count", len(sysAddonInfos)))
	for _, info := range sysAddonInfos {
		slog.Info("registering system addon", slog.String("slug", info.Slug), slog.String("name", info.Name))
		addons.RegisterSystemAddon(info.Slug, info.Name, info.Description, info.Version, info.Icon, info.Author)
	}
	// Seed all built-in addons (plugins, widgets, integrations + auto-registered
	// systems) into the database on startup.
	if err := addonService.SeedInstalledAddons(context.Background()); err != nil {
		slog.Error("failed to seed built-in addons", slog.String("error", err.Error()))
	}
	addonService.SetPresetApplier(newPresetApplier(entityService).withFieldSwitch(fieldSwitchService))
	// Register per-extension settings/onboarding providers (the SetupProvider
	// framework). The player-character provider drives the claiming addon's
	// settings page: detect existing PCs / sub-categories / the duplicate-category
	// artifact, choose the system vs a custom name, and merge the duplicate on
	// demand.
	addonService.RegisterSetupProvider(newPCSetupProvider(entityService))
	// One-time, idempotent startup backfill: premake the claimable "Player
	// Character" type for campaigns that enabled the claiming addon before its
	// enable-effect shipped. Safe to run every boot (no-op where present);
	// best-effort so a failure can't block startup.
	if n, err := backfillPlayerCharacterTypes(context.Background(), addonService, entityService); err != nil {
		slog.Error("player-character-type backfill failed", slog.String("error", err.Error()))
	} else if n > 0 {
		slog.Info("player-character-type backfill complete", slog.Int("campaigns", n))
	}
	// Move a system's character sheet off an empty duplicate type onto the
	// default Characters type; idempotent and never deletes.
	reconcileCharacterPresetHome(context.Background(), entityService)
	addonService.SetSystemFinder(&systemManifestFinderAdapter{})
	addonHandler := addons.NewHandler(addonService)
	addonHandler.SetActivityRecorder(adminActivity)
	addons.RegisterAdminRoutes(adminGroup, addonHandler, auth.RequireReauth(authService))
	addons.RegisterCampaignRoutes(e, addonHandler, campaignService, authService)

	// Campaign media browser routes (gated behind media-gallery addon).
	media.RegisterCampaignRoutes(e, mediaHandler, campaignService, authService, addonService)

	// Files attached to a page. Who may see, add or remove one is the page's
	// own rule, asked of the entities service, never of text that mentions it.
	pageFileService := media.NewPageFileService(media.NewPageFileRepository(a.DB), mediaService, &pageAccessAdapter{svc: entityService})
	pageFileHandler := media.NewPageFileHandler(pageFileService, mediaService)
	media.RegisterPageFileRoutes(e, pageFileHandler, campaignService, authService, resolveMaxUpload, a.Config.Upload.ServeRateLimit, uploadsPerMin)

	// Wire addon count into admin dashboard for the Extensions stat card.
	adminHandler.SetAddonCounter(addonService)
	adminHandler.SetAddonUsageCounter(addonService)

	// Wire addon checker into entity handler for conditional attributes rendering.
	entityHandler.SetAddonChecker(addonService)
	// Wire the same checker into the entity service so CreateEntityType can
	// gate player-character sub-type creation on the Player Character
	// Claiming addon.
	entityService.SetAddonChecker(addonService)

	// Content extensions: user-installable content packs (calendar presets,
	// entity type templates, entity packs, tag collections, marker icons, themes).
	extRepo := extensions.NewExtensionRepository(a.DB)
	extService := extensions.NewExtensionService(extRepo, a.Config.ExtensionsPath)
	extService.SetMigrationRunner(extensions.NewMigrationRunner(a.DB))
	extHandler := extensions.NewHandler(extService, a.Config.ExtensionsPath)
	extHandler.SetActivityRecorder(adminActivity)
	extensions.RegisterAdminRoutes(adminGroup, extHandler, auth.RequireReauth(authService))
	extensions.RegisterCampaignRoutes(e, extHandler, campaignService, authService)
	extensions.RegisterAssetRoutes(e, extHandler)

	// Let the top-level Extensions hub (campaigns plugin) embed the
	// per-campaign Content Packs list as a card, inverting the import
	// direction so campaigns stays extensions-agnostic at compile time.
	campaignHandler.SetContentPacksCardRenderer(extHandler)

	// Package manager: external repo management for systems and Foundry module.
	pkgRepo := packages.NewPackageRepository(a.DB)
	pkgGitHub := packages.NewGitHubClient()
	pkgService := packages.NewPackageService(pkgRepo, pkgGitHub, a.Config.Upload.MediaPath, a.Config.BaseURL)
	// Wire the pending-submission count into the admin dashboard. Without
	// this, SetPendingCounter is never called and the dashboard's "Pending"
	// stat reads 0 no matter how many submissions are actually queued.
	adminHandler.SetPendingCounter(pkgService)
	// Rescan system registry and re-register addons when a system package
	// is installed or updated, so it appears in the campaign Settings >
	// Game System dropdown immediately without requiring a server restart.
	packages.SetOnSystemInstall(pkgService, func(installPath string) {
		// Taken before the rescan swaps manifests, to tell which sheet fields
		// this install introduces.
		presetsBefore := snapshotPresetFieldKeys()
		a.loadSystemsFromPackages(pkgService)
		// Force-load the exact dir that was just installed. The rescan
		// above applies "highest version wins", which silently ignores a
		// deliberate rollback to an OLDER version; an explicit install is
		// operator intent and must be what the loader serves. Failure is
		// logged only — the post-install verifier persists it as the
		// package's last_error for the admin UI.
		if installPath != "" {
			if err := systems.ForceLoadDir(installPath); err != nil {
				slog.Error("force-load of installed system dir failed",
					slog.String("dir", installPath), slog.Any("error", err))
			}
		}
		// Re-register discovered systems as addons (idempotent — updates
		// existing entries, adds new ones) and upsert to DB so campaign
		// addon associations are preserved.
		for _, info := range systems.AddonInfos() {
			addons.RegisterSystemAddon(info.Slug, info.Name, info.Description, info.Version, info.Icon, info.Author)
		}
		if err := addonService.SeedInstalledAddons(context.Background()); err != nil {
			slog.Error("failed to re-seed addons after system install", slog.Any("error", err))
		}
		// Rebuild + republish the entity-show-renderer registry so a newly
		// installed/updated system's page renderers (e.g. a character sheet)
		// take effect without a server restart. Build fully, then publish —
		// no observable half-built state for in-flight requests.
		freshRegistry := entities.NewEntityShowRendererRegistry()
		registerManifestRenderers(freshRegistry)
		entities.SetGlobalEntityShowRendererRegistry(freshRegistry)

		// Converge gm_only and owner_only field flags now that the
		// freshly installed/updated manifest is in the registry, so an
		// updated system's flag changes take effect on existing types
		// without a restart — mirrors the boot-time reconcile.
		reconcileFieldsFromSystems(context.Background(), entityService)

		// Add the sheet fields this install introduced to campaigns already
		// using the system; background since it walks every such campaign.
		go reconcileSystemSheetFields(context.Background(), addonService, newPresetApplier(entityService).withFieldSwitch(fieldSwitchService), presetsBefore)
	})
	// A removed or archived system package stops being served now, and its
	// page renderers go with it.
	packages.SetOnSystemUnload(pkgService, func(packageRoot string) {
		dropped := systems.UnloadPackageDirsUnder(packageRoot)
		slog.Info("unloaded package systems", slog.String("dir", packageRoot), slog.Any("systems", dropped))
		freshRegistry := entities.NewEntityShowRendererRegistry()
		registerManifestRenderers(freshRegistry)
		entities.SetGlobalEntityShowRendererRegistry(freshRegistry)
	})
	packages.ConfigureSettings(pkgService, settingsRepo)
	// Fail-loud installs: run the FULL loader-grade manifest validation at
	// install time for system packages, so a manifest the boot scan would
	// reject (content caps, slugs, renderer bindings…) fails the install
	// with the real error instead of installing "green" and shadow-failing
	// at load while the old version keeps serving.
	packages.SetSystemDirProvider(pkgService, func(systemID string) string {
		for _, sh := range systems.LoadedHealth() {
			if sh.ID == systemID && sh.Source == "package" {
				return sh.Dir
			}
		}
		return ""
	})
	packages.SetManifestValidator(pkgService, func(manifestPath string) error {
		_, err := systems.LoadManifest(manifestPath)
		return err
	})
	// Verified installs: after the rescan, confirm the loader actually
	// serves the just-installed dir+version. On miss, pull the real
	// rejection reason from the load-event log so the persisted
	// last_error tells the admin WHY (e.g. a validation failure on a
	// pre-validator install, or a stale registry).
	// Stale-version cleanup safety: the prune wizard must never delete a
	// dir the loader is live-serving, even an OLD one (stale registry).
	packages.SetLoadedDirsProvider(pkgService, func() map[string]bool {
		out := map[string]bool{}
		for _, sh := range systems.LoadedHealth() {
			if sh.Dir != "" {
				out[sh.Dir] = true
			}
		}
		return out
	})
	packages.SetPostInstallVerifier(pkgService, func(installPath, version string) error {
		for _, sh := range systems.LoadedHealth() {
			if sh.Dir == installPath && sh.Version == version {
				return nil
			}
		}
		events := systems.DiagnosticEvents()
		for i := len(events) - 1; i >= 0; i-- {
			if events[i].Dir == installPath && events[i].Kind == systems.EventFailed {
				return fmt.Errorf("loader rejected it: %s", events[i].Error)
			}
		}
		return fmt.Errorf("loader did not register %s (an older version may still be serving)", installPath)
	})

	// Wire installed-package state into the operator diagnostics (dependency
	// inversion: systems can't import packages) so packages.installed-vs-loaded /
	// on-disk-versions can compare the DB's installed version to the live loader.
	systems.SetInstalledPackagesProvider(func() []systems.InstalledPackage {
		pkgs, err := pkgService.ListPackages(context.Background())
		if err != nil {
			return nil
		}
		out := make([]systems.InstalledPackage, 0, len(pkgs))
		for _, p := range pkgs {
			if p.Type == packages.PackageTypeSystem {
				out = append(out, systems.InstalledPackage{Slug: p.Slug, Version: p.InstalledVersion, InstallPath: p.InstallPath})
			}
		}
		return out
	})

	// Wire a read-only entity-data window into the operator diagnostics so
	// entity.fields / entity.field-coverage can inspect stored hero data (the
	// "renders blank — is the data even there?" check). Dependency inversion:
	// systems can't import entities, so the adapter lives in the app layer.
	systems.SetEntityDiagProvider(entityDiagAdapter{entities: entityService})

	// Wire the plugin registry's embedded static filesystems so host.embedded /
	// host.embedded-contains can list assets that exist ONLY inside the binary.
	// The closure reads the registry when the diagnostic runs, so it does not
	// matter that plugins register (and mountPluginStatic runs) after this line.
	systems.SetEmbeddedAssetsProvider(a.embeddedAssetSets)

	// Wire the merged plugin registries so host.plugins can answer "is this
	// plugin even loaded, and did its schema actually run?". Same late-binding
	// closure as above: the metadata registry is still being filled by the
	// registerPlugin calls further down this function.
	systems.SetHostPluginsProvider(a.hostPluginRows)

	// Wire the in-memory error ring so host.errors / host.errors-summary can
	// answer "what broke overnight?" without shell access to the container.
	// The ring itself is written by app.errorHandler and the panic-recovery
	// middleware and exists from process start; this only grants the read.
	// Until this line runs the diagnostics print "provider not wired" rather
	// than an empty list — "no errors" and "nobody is recording" must never
	// render the same.
	systems.SetRecentErrorsProvider(recentErrorSnapshot)

	// Wire the campaigns list (admin-only ListAll) so campaigns.list can resolve a
	// campaign id by name — the entry point for the entity.* diagnostics.
	systems.SetCampaignListProvider(func(ctx context.Context) ([]systems.CampaignInfo, error) {
		cs, _, err := campaignService.ListAll(ctx, campaigns.ListOptions{Page: 1, PerPage: 500})
		if err != nil {
			return nil, err
		}
		out := make([]systems.CampaignInfo, 0, len(cs))
		for _, c := range cs {
			out = append(out, systems.CampaignInfo{ID: c.ID, Name: c.Name, Slug: c.Slug})
		}
		return out, nil
	})

	// Wire the inbound-sync ring buffer (what external clients SENT) into the
	// operator diagnostics so sync.inbound / sync.recent can show the Foundry→
	// Chronicle payloads — the missing probe point between "sent" and "stored".
	systems.SetSyncInboundProvider(func(entityID string, limit int) []systems.InboundSyncRecord {
		recs := syncapi.RecentInbound(entityID, limit)
		out := make([]systems.InboundSyncRecord, 0, len(recs))
		for _, r := range recs {
			out = append(out, systems.InboundSyncRecord{EntityID: r.EntityID, At: r.At, Source: r.Source, Fields: r.Fields})
		}
		return out
	})

	pkgHandler := packages.NewHandler(pkgService)
	pkgHandler.SetActivityRecorder(adminActivity)
	pkgOwnerHandler := packages.NewOwnerHandler(pkgService)

	if a.PluginHealth.IsHealthy("packages") {
		packages.RegisterRoutes(adminGroup, pkgHandler, auth.RequireReauth(authService))

		// Owner-facing submission routes (authenticated, not admin-only).
		ownerGroup := e.Group("", auth.RequireAuth(authService))
		packages.RegisterOwnerRoutes(ownerGroup, pkgOwnerHandler)

		// Store package service reference.
		a.pkgService = pkgService

		// Start background auto-update worker.
		go pkgService.StartAutoUpdateWorker(context.Background())
	} else {
		slog.Warn("packages plugin degraded — routes not registered")
	}

	// Security admin: event logging, session management, user account actions.
	securityRepo := admin.NewSecurityEventRepository(a.DB)
	securityService := admin.NewSecurityService(securityRepo, authRepo, authService)
	adminHandler.SetSecurityService(securityService)

	// Per-campaign update modes (automatic / stay on a version / ask first).
	// The service holds the game-system binding; the Foundry binding joins
	// below if that plugin is healthy, and its owners are then asked before a
	// campaign moves. Game systems have no screens for it yet. When the
	// packages tables are degraded none of this is wired, and clean-up stays
	// refused because its campaign-versions provider is unset (fail closed).
	var pkgUpdateSvc packages.CampaignUpdateService
	if a.PluginHealth.IsHealthy("packages") {
		pkgUpdateSvc = packages.NewCampaignUpdateService(
			packages.NewCampaignUpdateRepository(a.DB), pkgService, securityService)
		// Admin Packages page: per-campaign state, hold, move.
		pkgHandler.SetCampaignUpdates(pkgUpdateSvc)
		// Clean-up must never delete a version some campaign is on.
		packages.SetCampaignVersionsProvider(pkgService, pkgUpdateSvc.KeptVersions)
		// Freeze pinned / ask-first campaigns when a system installs.
		packages.RegisterPostInstallHook(pkgService,
			packages.NewUpdateModeHook(pkgUpdateSvc, packages.PackageTypeSystem))
	}

	// Drops a disabled account's live sockets in every campaign, so a
	// socket that authenticated before the disable can't keep receiving.
	// See wsRevokerHolder — wsHub itself is constructed further down.
	securityService.SetConnectionRevoker(wsRevoker)
	// A live socket was opened by a session, so it closes when the person's
	// sessions all end (sign out everywhere, password reset or change).
	auth.OnSessionsRevoked(authService, func(_ context.Context, userID string) {
		wsRevoker.RevokeUserEverywhere(userID)
	})

	// Data hygiene scanner: orphan detection and cleanup for media, API keys, stale files.
	hygieneScanner := admin.NewHygieneService(a.DB, mediaRepo, mediaService, a.Config.Upload.MediaPath, securityRepo)
	adminHandler.SetHygieneScanner(hygieneScanner)

	// Site Trash: a deleted campaign and a file clean-up wait here with Undo
	// before anything is removed. The purger is the periodic job that empties
	// items older than the retention setting (an hourly ticker, started the
	// same way as the page Trash purger below).
	trashService := admin.NewTrashService(campaignService, mediaService, hygieneScanner,
		admin.NewTrashBatchRepository(a.DB), settingsService)
	adminHandler.SetTrashService(trashService)
	go trashService.StartPurger(a.ShutdownCtx)

	// Database explorer: schema visualization and migration management.
	dbExplorer := admin.NewDatabaseExplorer(a.DB, a.PluginHealth, a.PluginSchemas)
	adminHandler.SetDatabaseExplorer(dbExplorer)
	// Database page Health + Backups tabs: run the same checks boot runs, and
	// surface the existing backup/restore artifacts — adapters so admin imports
	// neither the boot config nor the backup/restore plugins.
	healthChecker := &adminHealthChecker{db: a.DB, cfg: a.Config, plugins: a.PluginHealth}
	if a.Redis != nil {
		healthChecker.redisPing = func(ctx context.Context) error { return a.Redis.Ping(ctx).Err() }
	}
	adminHandler.SetHealthChecker(healthChecker)
	adminBackups := &adminBackupLister{backups: backupSvc, restores: restoreSvc, settings: settingsRepo, backupDir: a.Config.BackupDir}
	adminHandler.SetBackupLister(adminBackups)

	// The new-version notice on Home checks GitHub's releases once a day; its
	// off switch also stops the check-up's Chronicle comparison.
	releaseNotice := admin.NewReleaseNoticeService(settingsRepo, newChronicleReleaseSource(), hostinfo.Version)
	adminHandler.SetReleaseNoticeService(releaseNotice)
	go releaseNotice.RunScheduler(a.ShutdownCtx)

	// Update health: count uses and failures of the features this release
	// changed, and show the ones that need a site admin in Needs you.
	updateHealthRecorder := updatehealth.NewRecorder(updatehealth.Changed)
	updatehealth.SetDefault(updateHealthRecorder)
	updateHealth := updatehealth.NewService(updateHealthRecorder, updatehealth.NewRepository(a.DB))
	adminHandler.SetUpdateHealth(updateHealth)
	go updateHealth.Run(a.ShutdownCtx)

	// The site check-up behind the admin top bar's shield: a weekly backup
	// read-back, sign-up, password reset and updates. Admin reaches the
	// backup plugin and GitHub only through these adapters.
	checkupDeps := admin.CheckupDeps{
		Store:            settingsRepo,
		ChronicleCheckOn: releaseNotice.CheckOn,
		Backup:           checkupBackup{svc: backupSvc, store: settingsRepo},
		Chronicle:        newChronicleVersionChecker(),
		Backups:          adminBackups,
		Registration:     settingsService.GetRegistrationMode,
		EmailReady:       smtpService.IsConfigured,
	}
	if a.pkgService != nil {
		checkupDeps.Packages = a.pkgService
	}
	checkupService := admin.NewCheckupService(checkupDeps)
	adminHandler.SetCheckupService(checkupService, a.ShutdownCtx)
	go checkupService.RunScheduler(a.ShutdownCtx)

	// Wire security event logging into the auth handler so logins, logouts,
	// failed attempts, and password resets are recorded automatically.
	authHandler.SetSecurityLogger(securityService)

	// Wire security event logging into the media handler so uploads, deletes,
	// and quota failures are recorded in the admin security dashboard.
	mediaHandler.SetSecurityLogger(securityService)
	pageFileHandler.SetSecurityLogger(securityService)

	// foundry_vtt sub-plugin: the Foundry-VTT-specific extension to the
	// generic packages plugin. Owns every Foundry-specific behavior:
	// per-campaign signed manifest URLs, per-campaign pinning,
	// chronicle-package.json descriptor reading + the post-install
	// module.json version rewrite, admin "campaigns using v0.1.5" cards.
	// The packages plugin itself has zero Foundry-specific code — Chronicle
	// is fully Foundry-agnostic at the packages layer.

	// Register foundry_vtt in the App's metadata registry. Slug is the
	// canonical external identifier (matches the WS protocol + URL
	// prefix); HealthCheck wraps PluginHealth via the plugin's exported
	// PluginHealthKey const (the Go-package-name underscore form, distinct
	// from PluginSlug).
	a.registerPlugin(PluginRegistration{
		Slug: foundry_vtt.PluginSlug,
		HealthCheck: func() error {
			if a.PluginHealth != nil && !a.PluginHealth.IsHealthy(foundry_vtt.PluginHealthKey) {
				return errors.New("foundry_vtt schema unhealthy")
			}
			return nil
		},
	})

	fvttRepo := foundry_vtt.NewRepository(a.DB)
	fvttTokenSigner := foundry_vtt.NewTokenSigner(signingSecret)
	fvttCampaignAdapter := &foundryCampaignSettingsAdapter{svc: campaignService}
	fvttOwnerLookup := &foundryCampaignOwnerLookupAdapter{
		campaignSvc: campaignService,
		authSvc:     authService,
	}
	fvttService := foundry_vtt.NewService(
		fvttRepo, fvttTokenSigner, fvttCampaignAdapter, pkgService,
		securityService, smtpService, fvttOwnerLookup,
		settingsRepo, // powers the auto-pin install banner
		a.Config.BaseURL,
	)
	fvttHandler := foundry_vtt.NewHandler(fvttService)
	// Also read by the Foundry page's version check; nil without packages.
	var fvttOwnerUpdates foundry_vtt.OwnerUpdates
	fvttHandler.SetActivityRecorder(adminActivity)
	pkgHandler.SetTypeUI(packages.PackageTypeFoundryModule, packages.TypeUI{
		ActionsFragmentURL: func(p packages.Package) string {
			return foundry_vtt.AdminPackageActionsFragmentURL(p.ID)
		},
	})
	if pkgUpdateSvc != nil {
		// Owners are asked before a new module version reaches their campaign.
		fvttOwnerUpdates = foundry_vtt.NewOwnerUpdates(pkgUpdateSvc, pkgService)
		fvttHandler.SetOwnerUpdates(fvttOwnerUpdates)
		pkgHandler.SetOwnerReminder(packageOwnerReminder{fvtt: fvttService})
	}
	// The campaign show page lazy-loads /foundry-vtt/show-banner-fragment
	// rather than using a banner adapter wire.
	if a.PluginHealth.IsHealthy(foundry_vtt.PluginHealthKey) && a.PluginHealth.IsHealthy("packages") {
		// Fires after every foundry-module typed install and rewrites
		// module.json's version field to match the installed version.
		packages.RegisterPostInstallHook(pkgService, foundry_vtt.NewPostInstallHook())
		// Pins auto-tracking campaigns to the previous version on every
		// foundry-module install so the admin sees the version spread
		// instead of silently bumping everyone.
		packages.RegisterPostInstallHook(pkgService, foundry_vtt.NewAutoPinHook(fvttService))
		// Update modes for the Foundry module read the same pin and pin mode.
		// Registered AFTER the auto-pin hook: it reads the state that hook
		// leaves behind and then handles ask-first campaigns.
		if pkgUpdateSvc != nil {
			pkgUpdateSvc.RegisterBinding(foundry_vtt.NewCampaignBinding(
				fvttService, fvttCampaignAdapter, foundry_vtt.NewCampaignPinLister(a.DB)))
			packages.RegisterPostInstallHook(pkgService,
				packages.NewUpdateModeHook(pkgUpdateSvc, packages.PackageTypeFoundryModule))
		}

		// One-time auto-pin migration for pre-feature campaigns: pins all
		// auto-tracking campaigns to the currently-installed version so
		// future installs trigger the state-preserving AutoPinHook flow
		// instead of silently bumping. Idempotent via a settings key; runs
		// synchronously so it completes before any campaign loads its
		// settings page. A failure is logged and startup goes on.
		if err := foundry_vtt.AutoPinMigrate(context.Background(), fvttService, settingsRepo); err != nil {
			slog.Error("foundry_vtt autopin migration failed", slog.Any("error", err))
			// Not fatal — migration is best-effort; a future boot retries.
		}

		// Admin routes: "campaigns using v0.1.5" fragment + force-pin
		// + notify + mass variants. Force-pin routes additionally
		// require admin password re-auth.
		foundry_vtt.RegisterAdminRoutes(adminGroup, fvttHandler, auth.RequireReauth(authService))

		// Owner-facing routes (per-campaign pin, token rotate, install
		// URL, settings tab fragment).
		fvttCampaignAuthed := e.Group("/campaigns/:id",
			auth.RequireAuth(authService),
			campaigns.RequireCampaignAccess(campaignService),
		)
		foundry_vtt.RegisterOwnerRoutes(fvttCampaignAuthed, fvttHandler,
			campaigns.RequireRole(campaigns.RoleOwner))
		foundry_vtt.RegisterDMTeamRoutes(fvttCampaignAuthed, fvttHandler)

		// Public manifest + download. Same rate limit as the packages
		// public endpoints — manifest hits are frequent (every Foundry
		// update check), the limit needs headroom for moderately-
		// sized deployments.
		foundry_vtt.RegisterPublicRoutes(e, fvttHandler, middleware.RateLimit(300, time.Minute))
	} else {
		slog.Warn("foundry_vtt plugin degraded — routes not registered")
	}

	// Idempotent boot pass for the update modes: held versions agree with the
	// installed version, empty rows go. Best effort; a failure is retried on
	// the next boot and changes nothing a campaign is served.
	if pkgUpdateSvc != nil {
		if res, err := pkgUpdateSvc.Reconcile(context.Background()); err != nil {
			slog.Error("update modes reconcile failed", slog.Any("error", err))
		} else {
			slog.Info("update modes reconciled",
				slog.Int("held_set", res.HeldSet), slog.Int("held_cleared", res.HeldCleared),
				slog.Int64("rows_removed", res.RowsRemoved))
		}
	}

	// Sync API plugin: external tool integration with API key auth,
	// request logging, security monitoring, and admin dashboard.
	syncRepo := syncapi.NewSyncAPIRepository(a.DB)
	syncService := syncapi.NewSyncAPIService(syncRepo)
	// The desk's Keys row counts the campaign's API keys.
	campaignHandler.RegisterDeskProvider(syncapi.NewDeskProvider(syncService))
	// A campaign has a Foundry world syncing once an active sync key of its
	// has been used; sheets say "set in Foundry" only then.
	// A system's preset-bound sheet draws only in its own campaigns; checks
	// made outside a page render ask which system that is.
	entities.SetCampaignSystemResolver(func(ctx context.Context, campaignID string) string {
		list, err := addonService.ListForCampaign(ctx, campaignID)
		if err != nil {
			return ""
		}
		_, sys := navAddonsFrom(list)
		return sys.Slug
	})
	foundryLinked := func(ctx context.Context, campaignID string) bool {
		keys, err := syncService.ListKeysByCampaign(ctx, campaignID)
		if err != nil {
			return false
		}
		for _, k := range keys {
			if k.IsActive && k.LastUsedAt != nil {
				return true
			}
		}
		return false
	}
	entities.SetFoundryLinkChecker(foundryLinked)
	// The campaign "Sync API" addon toggle is what gates external Bearer
	// access (REST via syncapi.RequireSyncAPIAddon, WebSocket via
	// AuthenticateKeyForWS). Both read it through this gate; the WS path
	// fails CLOSED if this line is ever dropped, which is the intended
	// direction for a security control.
	syncService.SetAddonGate(addonService)
	// The key's creator must currently be a campaign Owner or the key stops
	// working (REST via syncapi.RequireKeyOwnerStillOwner, WebSocket via
	// AuthenticateKeyForWS). Both read membership through this checker; the
	// WS path fails CLOSED if this line is ever dropped, same direction as
	// the addon gate above.
	syncService.SetMemberChecker(campaignService)
	// Drops live Foundry sockets when a key is revoked, so a socket that
	// authenticated with it can't keep receiving until it happens to
	// reconnect on its own. See wsRevokerHolder.
	syncService.SetConnectionRevoker(wsRevoker)
	// Syncing with a key counts as using Chronicle, so an owner who plays
	// through Foundry is never mistaken for away.
	syncService.SetSeenRecorder(authService)
	// One-time, idempotent startup backfill: enable sync-api for campaigns
	// that already own API keys but have no recorded toggle state, so
	// enforcing the toggle cannot cut off an integration that was working.
	// Only where no campaign_addons row exists — enabled=0 is an owner's
	// decision and is left alone. Best-effort: logs and never blocks startup.
	if n, err := syncapi.ReconcileAddonEnablement(context.Background(), syncService, addonService); err != nil {
		slog.Error("sync-api addon enablement backfill failed; campaigns that already use the "+
			"Sync API may be refused until an owner enables Sync API on the campaign's Game & features page (Campaign settings → Game & features)",
			slog.String("error", err.Error()))
	} else if n > 0 {
		slog.Info("sync-api addon enablement backfill complete", slog.Int("campaigns", n))
	}
	// Keys still on the old 60-a-minute default move to the current one.
	if raiser, ok := syncRepo.(syncapi.LegacyRateLimitRaiser); ok {
		if n, err := syncapi.ReconcileLegacyRateLimits(context.Background(), raiser); err != nil {
			slog.Error("sync-api rate limit backfill failed; older keys keep 60 requests a minute",
				slog.String("error", err.Error()))
		} else if n > 0 {
			slog.Info("sync-api rate limit backfill complete", slog.Int64("keys", n))
		}
	}
	syncHandler := syncapi.NewHandler(syncService)
	// Inject sync mapping service early so the owner dashboard can show sync status.
	syncMappingRepoEarly := syncapi.NewSyncMappingRepository(a.DB)
	syncMappingSvcEarly := syncapi.NewSyncMappingService(syncMappingRepoEarly)
	syncHandler.SetSyncMappingService(syncMappingSvcEarly)

	// Wire the sync-mapping reader into the operator diagnostics so
	// entity.sync-mappings can answer "is this entity linked to a Foundry actor?"
	systems.SetSyncMappingProvider(func(ctx context.Context, campaignID, entityID string) ([]systems.SyncMappingInfo, error) {
		ms, _, err := syncMappingSvcEarly.ListMappings(ctx, campaignID, 1000, 0)
		if err != nil {
			return nil, err
		}
		out := make([]systems.SyncMappingInfo, 0)
		for _, m := range ms {
			if m.ChronicleType == "entity" && m.ChronicleID == entityID {
				out = append(out, systems.SyncMappingInfo{
					ExternalSystem: m.ExternalSystem,
					ExternalID:     m.ExternalID,
					ChronicleType:  m.ChronicleType,
					ChronicleID:    m.ChronicleID,
					LastSync:       m.LastSyncedAt.UTC().Format("2006-01-02T15:04:05Z"),
				})
			}
		}
		return out, nil
	})
	syncHandler.SetCORSOriginLister(settingsService)
	syncHandler.SetActivityRecorder(adminActivity)
	adminHandler.SetAPIAlertCounter(adminAPIAlertCounter{sync: syncService})
	adminHandler.SetInstalledInventory(adminInventory{pkgs: pkgService, sync: syncService})
	adminHandler.SetRuntimeMode(a.Config.Env)
	syncHandler.SetBaseURL(a.Config.BaseURL)
	if a.PluginHealth.IsHealthy("syncapi") {
		syncapi.RegisterAdminRoutes(adminGroup, syncHandler, auth.RequireReauth(authService))
		syncapi.RegisterCampaignRoutes(e, syncHandler, campaignService, authService)
	} else {
		slog.Warn("syncapi plugin degraded — routes not registered")
	}

	// Calendar plugin: service + handler over the repositories, routed below
	// once migrations report healthy. Game-night answers live in the sessions
	// plugin, which the calendar reads over HTTP.
	calendarRepo := calendar.NewCalendarRepository(a.DB)
	// One-time, idempotent: repair Harptos calendars created before the
	// preset's season numbering was fixed. Only rows still exactly equal to
	// the old preset are rewritten; best-effort, never blocks startup.
	if store, ok := calendarRepo.(calendar.HarptosSeasonStore); ok {
		if n, err := calendar.ReconcileHarptosSeasons(context.Background(), store); err != nil {
			slog.Error("calendar: harptos season reconcile failed", slog.Any("error", err), slog.Int("repaired", n))
		} else if n > 0 {
			slog.Info("calendar: harptos season reconcile repaired calendars", slog.Int("calendars", n))
		}
	}
	// One-time: sky events generated before an event could carry its sky get
	// the one their words describe. Best-effort, never blocks startup.
	if n, err := calendar.DrawGeneratedSkies(context.Background(), calendar.NewGeneratedSkyStore(a.DB, calendarRepo), settingsRepo); err != nil {
		slog.Error("calendar: drawing generated sky events failed; the next boot tries again", slog.Any("error", err))
	} else if n > 0 {
		slog.Info("calendar: generated sky events now show in the sky", slog.Int("events", n))
	}
	// One-time, idempotent: give campaigns that have calendars but none
	// marked default their first one. Best-effort, never blocks startup.
	if store, ok := calendarRepo.(calendar.DefaultCalendarStore); ok {
		if n, err := calendar.ReconcileDefaultCalendars(context.Background(), store); err != nil {
			slog.Error("calendar: default calendar reconcile failed", slog.Any("error", err))
		} else if n > 0 {
			slog.Info("calendar: default calendar reconcile marked defaults", slog.Int("campaigns", n))
		}
	}
	calendarEventRepo := calendar.NewEventRepository(a.DB)
	calendarKindRepo := calendar.NewEventKindRepository(a.DB)
	calendarWeatherRepo := calendar.NewWeatherRepository(a.DB)
	calendarService := calendar.NewCalendarService(calendarRepo, calendarEventRepo, calendarKindRepo, calendarWeatherRepo)
	// The front page's sky, read as a visitor with no account sees it, whoever
	// is looking: it is the same page for everyone.
	if a.PluginHealth == nil || a.PluginHealth.IsHealthy(calendar.PluginSlug) {
		frontSky = func(ctx context.Context, campaignID string) string {
			if on, err := addonService.IsEnabledForCampaign(ctx, campaignID, calendar.PluginSlug); err != nil || !on {
				return ""
			}
			return headerSkyCalendarID(ctx, calendarService, campaignID, permissions.RequestViewer(permissions.RoleNone, ""))
		}
	}
	// The players' weather forecast is blurred under a key from the site
	// secret, so the blur cannot be replayed and stays put across restarts.
	if keyed, ok := calendarService.(interface{ SetForecastSecret(string) }); ok {
		keyed.SetForecastSecret(a.Config.Auth.SecretKey)
	}
	// Pages by era and moon lore pages: the calendar owns eras, moons and
	// each page's era versions; the entity page draws them.
	eraVersionService := calendar.NewEraVersionService(calendar.NewEraVersionRepository(a.DB), calendarService)
	entityHandler.SetEraPages(eraPagesAdapter{versions: eraVersionService})
	entityHandler.SetPageMoons(pageMoonsAdapter{calendars: calendarService})
	// An event's entity_id join reads straight from entities with no
	// visibility filter of its own (calendar.EntityVisibilityGate's doc
	// comment) — reuses the same entityVisibilityFilterAdapter sessions,
	// maps, npcs, armory and media wire above, never a second copy of the
	// predicate. Reached via a type assertion (the CalendarService interface
	// itself stays unchanged for callers that don't need it).
	if gated, ok := calendarService.(interface {
		SetEntityVisibilityGate(calendar.EntityVisibilityGate)
	}); ok {
		gated.SetEntityVisibilityGate(&entityVisibilityFilterAdapter{svc: entityService})
	}
	// Event rolls: their storage, and the rolling tables a table roll draws
	// from, read through the rolltables service (never its storage).
	if rolls, ok := calendarService.(interface {
		SetEventRollRepository(calendar.EventRollRepository)
		SetRollTableSource(calendar.RollTableSource)
	}); ok {
		rolls.SetEventRollRepository(calendar.NewEventRollRepository(a.DB))
		rolls.SetRollTableSource(calendarRollTablesAdapter{svc: rolltables.NewService(rolltables.NewRepository(a.DB))})
	}
	// A kept year-track draft saves in one transaction, over events and weather.
	if batch, ok := calendarService.(interface {
		SetEventBatchRepository(calendar.EventBatchRepository)
	}); ok {
		batch.SetEventBatchRepository(calendar.NewEventBatchRepository(a.DB))
	}
	// Moons the Director sets by hand: their marks' storage.
	if marks, ok := calendarService.(interface {
		SetMoonMarkRepository(calendar.MoonMarkRepository)
	}); ok {
		marks.SetMoonMarkRepository(calendar.NewMoonMarkRepository(a.DB))
	}
	// A hidden moon's reveals: the days players are shown it.
	if reveals, ok := calendarService.(interface {
		SetMoonRevealRepository(calendar.MoonRevealRepository)
	}); ok {
		reveals.SetMoonRevealRepository(calendar.NewMoonRevealRepository(a.DB))
	}
	calendarHandler := calendar.NewHandler(calendarService)
	// Optional UX nicety: suggest the owner's own stored account timezone as
	// the real-world calendar wizard step's starting default (see
	// calendar.Handler.SetTimezoneLookup's own doc comment).
	calendarHandler.SetTimezoneLookup(authService)
	a.registerPlugin(PluginRegistration{
		Slug: calendar.PluginSlug,
		Widgets: []PluginWidget{
			{Name: "page_timeline", Scripts: []string{"/static/js/widgets/page_timeline.js"}},
			{Name: "calendar_view", Scripts: calendarViewScripts},
			// A card opens its calendar in place, so the list loads the
			// calendar's own scripts ahead of the press.
			{Name: "calendar_open", Scripts: append(slices.Clone(calendarViewScripts), "/static/js/calendar_open.js")},
			{Name: "calendar_era_look", Scripts: []string{"/static/js/widgets/calendar_era_blend.js", "/static/js/widgets/calendar_era_look.js"}},
		},
		HealthCheck: func() error {
			if a.PluginHealth != nil && !a.PluginHealth.IsHealthy(calendar.PluginSlug) {
				return errors.New("calendar schema unhealthy")
			}
			return nil
		},
	})

	// Plugin body scripts contributed by plugins at registration time so
	// base.templ doesn't hardcode plugin asset paths; injected into every
	// page's Templ context by the LayoutInjector below.
	//
	// ORDER IS LOAD-BEARING: base.templ emits these in slice order with
	// `defer`, which executes in document order — a script reading global
	// state another sets up must come after it.
	//
	// These belong in this registry, not a `<script src>` tag inside a page
	// body: htmx boosted navigation swaps `#main-content` via makeFragment,
	// and with `htmx.config.allowScriptTags = false` that DELETES any
	// `<script>` in the swapped fragment, so a body-embedded tag would work
	// on direct load but silently no-op when reached via the sidebar. This
	// registry emits after `{children...}`, outside the swapped region, so
	// both paths deliver the same scripts; each re-inits on
	// htmx:afterSettle/htmx:load and no-ops when its mount is absent.
	//
	// Keep this list to scripts that have no widget mount of their own: a
	// feature that has one belongs in its plugin's Widgets (ADR-063).
	pluginBodyScripts := []string{
		"/static/plugins/" + entities.PluginSlug + "/js/characters.js",
		// After boot.js, so Chronicle exists before a token can arrive. It
		// does nothing on pages without #notes-embed.
		"/static/js/notes_embed.js",
	}

	// The sidebar, campaign dashboard and Extensions hub link to
	// /campaigns/:id/apps/calendar. That path and /calendar, the address in
	// older bookmarks, redirect to the calendars list page, which
	// calendar.RegisterRoutes serves below.
	calendarRebuildGroup := e.Group("/campaigns/:id",
		auth.RequireAuth(authService),
		campaigns.RequireCampaignAccess(campaignService),
	)
	calendarRedirectToCalendars := func(c *echo.Context) error {
		return c.Redirect(http.StatusFound, fmt.Sprintf("/campaigns/%s/calendars", c.Param("id")))
	}
	calendarRebuildGroup.GET("/apps/calendar", calendarRedirectToCalendars)
	calendarRebuildGroup.GET("/calendar", calendarRedirectToCalendars)

	// calendar.RegisterRoutes mounts the JSON API (calendars, events, event
	// kinds, eras, the moon hidden flag), the calendars list/preview pages,
	// the new-calendar wizard and each calendar's own page. If the
	// calendar plugin is unhealthy, none of it registers (the else branch
	// below only logs) and every one of these paths, including
	// /campaigns/:id/calendars itself, answers 404. /apps/calendar and
	// /calendar above redirect there regardless of plugin health. The Foundry
	// module's calendar API is syncapi's.
	if a.PluginHealth.IsHealthy(calendar.PluginSlug) {
		calendar.RegisterRoutes(e, calendarHandler, campaignService, authService, addonService)
	} else {
		slog.Warn("calendar plugin degraded — routes not registered")
	}

	// Bestiary plugin: community creature sharing with ratings, favorites, import.
	bestiaryRepo := bestiary.NewBestiaryRepository(a.DB)
	bestiarySvc := bestiary.NewBestiaryService(bestiaryRepo)
	bestiarySvc.SetUserFetcher(&bestiaryUserFetcherAdapter{authSvc: authService})
	bestiarySvc.SetEntityCreator(&bestiaryEntityCreatorAdapter{svc: entityService, campaignSvc: campaignService})
	bestiarySvc.SetCampaignRoleChecker(&bestiaryCampaignRoleAdapter{svc: campaignService})
	bestiarySvc.SetCampaignSystemFetcher(&bestiaryCampaignSystemAdapter{svc: campaignService})
	bestiaryHandler := bestiary.NewHandler(bestiarySvc)
	if a.PluginHealth.IsHealthy("bestiary") {
		// Names and descriptions the old write path HTML-escaped are unescaped
		// once per row, before any request can read them. A failure is logged;
		// the rows keep their marker and the next boot retries.
		if n, err := bestiaryRepo.ReconcileEscapedText(context.Background()); err != nil {
			slog.Error("bestiary text reconcile failed", slog.Any("error", err), slog.Int("rows_fixed", n))
		} else if n > 0 {
			slog.Info("bestiary text reconcile: unescaped stored text", slog.Int("rows", n))
		}
		bestiary.RegisterRoutes(e, bestiaryHandler, authService)
		bestiary.RegisterAdminRoutes(e, bestiaryHandler, authService)
	} else {
		slog.Warn("bestiary plugin degraded — routes not registered")
	}

	// Maps plugin: interactive maps with Leaflet.js, pin markers, entity linking.
	// Services created unconditionally (sync API references drawingService).
	mapsRepo := maps.NewMapRepository(a.DB)
	mapsService := maps.NewMapService(mapsRepo)
	// Reuses the same entityVisibilityFilterAdapter armory, media, npcs and
	// sessions wire, so a marker naming a dm_only/private entity is narrowed
	// by entities' one canonical visibility predicate. Type-asserted like
	// SetBindingCleaner below so the MapService interface stays unchanged.
	if g, ok := mapsService.(interface {
		SetEntityVisibilityGate(maps.EntityVisibilityGate)
	}); ok {
		g.SetEntityVisibilityGate(&entityVisibilityFilterAdapter{svc: entityService})
	}
	mapsHandler := maps.NewHandler(mapsService)
	// Names the players a pin's rules allow on the badge DMs see.
	mapsHandler.SetMemberLister(campaignService)
	drawingRepo := maps.NewDrawingRepository(a.DB)
	drawingService := maps.NewDrawingService(drawingRepo)
	// Tokens share pins' page-visibility check; unwired, players lose every
	// token's page link.
	if g, ok := drawingService.(interface {
		SetEntityVisibilityGate(maps.EntityVisibilityGate)
	}); ok {
		g.SetEntityVisibilityGate(&entityVisibilityFilterAdapter{svc: entityService})
	}
	hexService := maps.NewHexService(maps.NewHexRepository(a.DB))
	// One-time, idempotent: hexes still painted with the old road terrain become
	// land with a road line. Best-effort, never blocks startup.
	nm, nh, roadErr := maps.ReconcileOldRoadHexes(context.Background(), maps.NewOldRoadStore(a.DB))
	if roadErr != nil {
		slog.Error("maps: old road hex conversion failed; unconverted maps convert on the next boot", slog.Any("error", roadErr))
	}
	if nh > 0 {
		slog.Info("maps: old road hexes converted to road lines", slog.Int("maps", nm), slog.Int("hexes", nh))
	}
	// One-time: hexes named before the gathered layout keep the picture they
	// had. Best-effort, never blocks startup.
	if n, err := maps.PinNamedHexes(context.Background(), maps.NewNamedHexStore(a.DB), settingsRepo); err != nil {
		slog.Error("maps: pinning named hexes failed; the next boot tries again", slog.Any("error", err))
	} else if n > 0 {
		slog.Info("maps: named hexes keep the picture they had", slog.Int("hexes", n))
	}
	// Pins under a shadow area are withheld from players; the map service asks
	// the drawing service (which owns drawings) where the shadows are.
	wireMapShadows(mapsService, drawingService)
	wireMapPictures(mapsService, mediaService, mediaHandler, a.Config.Upload.MediaPath)
	// Wire the map-existence + same-campaign check used by AssignMap on
	// entities, as a post-construction dependency (mapsService doesn't
	// exist yet when entityService is constructed).
	entityService.SetMapVerifier(&entityMapVerifierAdapter{svc: mapsService})
	// Wire the media-existence + same-campaign check used by
	// UpdateImage/UpdateCoverImage — mediaService already exists by this
	// point (constructed earlier in this function).
	entityService.SetMediaVerifier(&entityMediaVerifierAdapter{svc: mediaService})
	// Map scripts load on sight (ADR-063). A page block's framed preview
	// unfolds into the live viewer, so the entity map lists the viewer and the
	// focus view ahead of its own script; the dashboard map draws annotations and shapes.
	a.registerPlugin(PluginRegistration{
		Slug:     maps.PluginSlug,
		StaticFS: echo.MustSubFS(maps.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			{Name: "map-viewer", Scripts: []string{"js/map_viewer.js"}},
			{Name: "entity-map", Scripts: []string{"js/map_viewer.js", "js/map_focus.js", "js/entity_map.js"}},
			{Name: "map-hex-thumb", Scripts: []string{"js/map_hex_thumb.js"}},
			{Name: "map-widget", Scripts: []string{"js/map_annotations.js", "js/map_shapes.js", "js/map_roads.js", "js/map_widget.js"}},
			{Name: "map-block-picker", Scripts: []string{"js/map_block_picker.js"}},
			{Name: "where-it-is", Scripts: []string{"js/where_it_is.js"}},
		},
	})
	if a.PluginHealth.IsHealthy(maps.PluginSlug) {
		maps.RegisterRoutes(e, mapsHandler, campaignService, authService, addonService)
		// The campaign-wide map frame is a "Maps" tab on the Customize page;
		// the campaigns plugin only hosts the tab, maps owns what is in it.
		campaignHandler.RegisterCustomizeTab(mapsHandler.CustomizeTabFactory())
		drawingHandler := maps.NewDrawingHandler(mapsService, drawingService)
		maps.RegisterDrawingRoutes(e, drawingHandler, campaignService, authService, addonService)
		hexHandler := maps.NewHexHandler(hexService)
		hexHandler.SetMapService(mapsService)
		maps.RegisterHexRoutes(e, hexHandler, campaignService, authService, addonService)
	} else {
		slog.Warn("maps plugin degraded — routes not registered")
	}

	// Sessions plugin: game session scheduling, linked entities, RSVP tracking.
	// Entity campaign checker prevents cross-campaign entity linking (IDOR).
	sessionsRepo := sessions.NewSessionRepository(a.DB)
	sessionsService := sessions.NewSessionService(sessionsRepo, &entityCampaignCheckerAdapter{svc: entityService}, &entityVisibilityFilterAdapter{svc: entityService})
	// The door a newcomer meets before joining: the campaign's picture,
	// its table and its next game night, for a link, emailed invite or code.
	invitationSource := campaigns.NewInvitationSource(campaignRepo, inviteRepo, guestCodeService,
		func(ctx context.Context, campaignID string, now time.Time) *auth.InvitationNight {
			n, err := sessionsService.NextGameNight(ctx, campaignID, now)
			if err != nil || n == nil {
				return nil
			}
			return &auth.InvitationNight{Date: n.Date, Time: n.Time, TZ: n.TZ, At: n.At}
		})
	auth.ConfigureInvitations(authService, invitationSource)
	inviteHandler.SetInvitations(invitationSource)
	// The calendar's anchor-move preview names the sessions it would re-date
	// through this lookup; without it the owner's warning would always read
	// "no sessions affected".
	if wired, ok := calendarService.(interface {
		SetGameNightsAffectedByAnchorMove(calendar.GameNightsAffectedByAnchorMove)
	}); ok {
		wired.SetGameNightsAffectedByAnchorMove(&gameNightsAnchorMoveAdapter{svc: sessionsService})
	}
	// Records which calendar a session's in-world date belongs to, and
	// stamps the dates saved before it was recorded. Best-effort: logs and
	// never blocks startup; a campaign with no calendar is retried next boot.
	defaultCalendarResolver := &sessionsDefaultCalendarAdapter{svc: calendarService}
	if wired, ok := sessionsService.(interface {
		SetDefaultCalendarResolver(sessions.DefaultCalendarResolver)
	}); ok {
		wired.SetDefaultCalendarResolver(defaultCalendarResolver)
	}
	if n, err := sessions.ReconcileWorldDateCalendars(context.Background(), sessionsService, defaultCalendarResolver); err != nil {
		slog.Error("sessions: world date calendar backfill failed", slog.Any("error", err), slog.Int("stamped", n))
	} else if n > 0 {
		slog.Info("sessions: world date calendar backfill complete", slog.Int("sessions", n))
	}
	// Keeps Game nights on for campaigns that already use them; a recorded
	// owner choice is left alone. Best-effort: logs and never blocks startup.
	if n, err := sessions.ReconcileAddonEnablement(context.Background(), sessionsService, addonService); err != nil {
		slog.Error("game nights addon enablement backfill failed; campaigns that already use game nights "+
			"may not see them until an owner turns on Game nights (Campaign settings → Game & features)",
			slog.String("error", err.Error()))
	} else if n > 0 {
		slog.Info("game nights addon enablement backfill complete", slog.Int("campaigns", n))
	}
	sessionsHandler := sessions.NewHandler(sessionsService)
	// A Foundry server asking to use a key locked to another world rings the
	// campaign owner, so the Allow choice isn't hidden in the key settings.
	syncService.SetPendingDeviceBell(pendingDeviceBell{camps: campaignService, bell: sessionsService})
	sessionsHandler.SetMemberLister(campaignService)
	sessionsHandler.SetMentionHider(entityService)
	sessionsHandler.SetLogbook(sessions.NewLogbookReader(a.DB), &logbookPagesAdapter{svc: entityService, cards: entities.NewPageCards(a.DB)})
	sessionsHandler.SetHiddenPages(&hiddenPagesAdapter{names: entities.NewHiddenNames(a.DB)})
	nightPictures := sessions.NewNightPictures(a.DB)
	nightPresence := sessions.NewNightPresence(a.DB)
	sessionsHandler.SetNightPresence(nightPresence)
	nightPicturesFor := &nightPictureAudience{files: mediaService, players: mediaHandler}
	sessionsHandler.SetNightPictures(nightPictures, nightPicturesFor)
	sessionsHandler.SetHeroChecker(&heroCheckerAdapter{svc: entityService, addons: addonService})
	sessionsHandler.SetMailSender(smtpService, a.Config.BaseURL)
	// People's notification choices (Account settings) filter the bell and
	// the game-night emails.
	sessionsHandler.SetRecipientFilter(authService)
	sessions.ConfigureRecipientFilter(sessionsService, authService)
	// Per-night sightings: the after-night check-in and a page's Last seen
	// read and write the same rows.
	sightingService := sessions.NewSightingService(sessions.NewSightingRepository(a.DB), sessionsRepo,
		&entityCampaignCheckerAdapter{svc: entityService}, &entityVisibilityFilterAdapter{svc: entityService})
	sessionsHandler.SetSightingService(sightingService)
	// The Last seen block's, the logbook's, the session edit dialog's and the night's Real date card's scripts load on
	// sight (ADR-063); the block itself is
	// registered with the other page blocks below.
	a.registerPlugin(PluginRegistration{
		Slug:     sessions.PluginSlug,
		StaticFS: echo.MustSubFS(sessions.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			{Name: "availability", Scripts: []string{"/static/js/availability.js"}},
			{Name: "coming-up", Scripts: []string{"/static/js/widgets/coming_up.js"}},
			{Name: "last-seen", Scripts: []string{"js/last_seen.js"}},
			{Name: "logbook", Scripts: []string{"js/logbook.js"}},
			{Name: "session-edit", Scripts: []string{"js/session_edit.js"}},
			{Name: "night-date", Scripts: []string{"js/night_date.js"}},
			{Name: "night-picture", Scripts: []string{"js/night_picture.js"}},
			{Name: "evening", Scripts: []string{"js/evening.js"}},
		},
	})
	// Game-night links open the real-world calendar; with the calendar plugin
	// down they go to the Calendar app.
	if a.PluginHealth.IsHealthy(calendar.PluginSlug) {
		sessionsHandler.SetCalendarFinder(&realWorldCalendarFinderAdapter{svc: calendarService})
		sessionsHandler.SetSessionEventSource(&sessionEventSourceAdapter{svc: calendarService})
		sessionsHandler.SetWorldDateWorder(&worldDateWorderAdapter{svc: calendarService})
		sessionsHandler.SetLookBackFinder(&nightLookBack{svc: calendarService})
	}

	if a.PluginHealth.IsHealthy("sessions") {
		sessions.RegisterRoutes(e, sessionsHandler, campaignService, authService, addonService)
	} else {
		slog.Warn("sessions plugin degraded — routes not registered")
	}

	// The dashboard's "Coming up" block joins the calendar and game nights, so
	// it is wired here rather than in either plugin. Each source is gated on
	// its addon and on its plugin being healthy inside the handler.
	registerComingUpRoutes(e, &comingUpHandler{
		src:     comingUpSources{Calendar: calendarService, Nights: sessionsService, Members: campaignService},
		addons:  addonService,
		healthy: func(slug string) bool { return a.PluginHealth == nil || a.PluginHealth.IsHealthy(slug) },
		now:     time.Now,
	}, campaignService, authService)

	// The home page's "Last night: write it up" card, wired here for the same
	// reason: the campaign home may not import the sessions plugin.
	registerLastNightRoutes(e, &lastNightHandler{
		nights:  sessionsService,
		addons:  addonService,
		healthy: func(slug string) bool { return a.PluginHealth == nil || a.PluginHealth.IsHealthy(slug) },
		now:     time.Now,
		zone: func(ctx context.Context, userID string) *time.Location {
			u, err := authService.GetUser(ctx, userID)
			if err != nil || u == nil || u.Timezone == nil {
				return nil
			}
			return timeutil.LoadLocation(*u.Timezone)
		},
	}, campaignService, authService)

	// The home page's "At a glance" sheet, wired here because its facts come
	// from the addons, sessions and entities plugins.
	registerAtAGlanceRoutes(e, &atAGlanceHandler{
		src: glanceSources{
			Addons: addonService,
			Nights: sessionsService,
			Pages:  entityService,
			NightsHealthy: func() bool {
				return a.PluginHealth == nil || (a.PluginHealth.IsHealthy(calendar.PluginSlug) && a.PluginHealth.IsHealthy(sessions.SessionsAddonSlug))
			},
		},
		now: time.Now,
		zone: func(ctx context.Context, userID string) *time.Location {
			u, err := authService.GetUser(ctx, userID)
			if err != nil || u == nil || u.Timezone == nil {
				return nil
			}
			return timeutil.LoadLocation(*u.Timezone)
		},
	}, campaignService, authService)

	// Timeline plugin: interactive visual timelines with zoom levels and entity grouping.
	timelineRepo := timeline.NewTimelineRepository(a.DB)
	// Connects the calendar selector dropdown, event picker and era bands to
	// the calendar plugin. SetCalendarEventLinkLister below connects the rest.
	timelineSvc := timeline.NewTimelineService(timelineRepo,
		&calendarListerAdapter{svc: calendarService},
		&calendarEventListerAdapter{svc: calendarService},
		&calendarEraListerAdapter{svc: calendarService},
	)
	// A structure edit that reorders months moves game nights and timeline
	// events with them.
	if wired, ok := calendarService.(interface {
		SetMonthRemapper(calendar.MonthRemapper)
	}); ok {
		wired.SetMonthRemapper(&monthRemapAdapter{sessions: sessionsService, timelines: timelineSvc})
	}
	// Reuses the same entityVisibilityFilterAdapter maps, media, npcs and
	// sessions wire, so a timeline event or entity-group member naming a
	// dm_only/private entity is narrowed by entities' one canonical
	// visibility predicate. Type-asserted like maps' own wiring above so the
	// TimelineService interface stays unchanged.
	if g, ok := timelineSvc.(interface {
		SetEntityVisibilityGate(timeline.EntityVisibilityGate)
	}); ok {
		g.SetEntityVisibilityGate(&entityVisibilityFilterAdapter{svc: entityService})
	}
	// SetCalendarEventLinkLister supplies timeline's calendar-name display
	// and calendar-linked event reads. Reached via a type assertion so
	// TimelineService's interface stays unchanged, the same pattern
	// SetBindingCleaner below uses.
	if t, ok := timelineSvc.(interface {
		SetCalendarEventLinkLister(timeline.CalendarEventLinkLister)
	}); ok {
		t.SetCalendarEventLinkLister(&calendarEventLinkListerAdapter{svc: calendarService})
	}
	// Timeline creation (the form and campaign import alike) binds a calendar
	// only once this confirms it is in the same campaign.
	if t, ok := timelineSvc.(interface {
		SetCalendarScope(timeline.CalendarScope)
	}); ok {
		t.SetCalendarScope(&calendarScopeAdapter{svc: calendarService})
	}
	timelineHandler := timeline.NewHandler(timelineSvc)
	timelineHandler.SetMemberLister(campaignService)
	// The timeline page's River line, the entity-page chart and the
	// dashboard/category preview cards load their scripts on sight, so pages
	// without a timeline never fetch them.
	a.registerPlugin(PluginRegistration{
		Slug:     timeline.PluginSlug,
		StaticFS: echo.MustSubFS(timeline.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			// The river counts days with the calendar's own maths, which
			// calendar_view.js publishes.
			{Name: "timeline-river", Scripts: []string{"/static/js/widgets/calendar_view.js", "js/timeline_river.js"}},
			{Name: "timeline-viz", Scripts: []string{"js/timeline_viz.js"}},
			{Name: "timeline-widget", Scripts: []string{"js/timeline_widget.js"}},
			{Name: "timeline-page", Scripts: []string{"js/timeline_page.js"}},
		},
	})
	if a.PluginHealth.IsHealthy("timeline") {
		timeline.RegisterRoutes(e, timelineHandler, campaignService, authService, addonService)
	} else {
		slog.Warn("timeline plugin degraded — routes not registered")
	}

	// Relations widget: bi-directional entity linking. Created before REST API
	// so it can be injected into the API handler for shop inventory support.
	relRepo := relations.NewRelationRepository(a.DB)
	relService := relations.NewRelationService(relRepo)
	// One-time, idempotent: metadata a client stored as text becomes the object
	// it holds. Best-effort, never blocks startup.
	if store, ok := relRepo.(relations.TextMetadataStore); ok {
		if n, err := relations.ReconcileTextMetadata(context.Background(), store); err != nil {
			slog.Error("relations: text metadata reconcile failed", slog.Any("error", err))
		} else if n > 0 {
			slog.Info("relations: text metadata reconcile repaired rows", slog.Int("rows", n))
		}
	}
	relService.SetMentionLinkProvider(&mentionLinkAdapter{svc: entityService})
	// Players see a map only once it is given to a character of theirs.
	// The give record comes from armory's service once it is built below;
	// until then, and if it never is, no map is given.
	mapGrants := &mapGrantsAdapter{entities: entityService, relations: relService, members: campaignService}
	mapsService.SetMapGrants(mapGrants)
	// Entity-privacy gate: hide private-entity nodes from the graph, and
	// enforce entity privacy + campaign binding on the list.
	relEntityGate := &entityAccessAdapter{svc: entityService}
	relService.SetEntityViewFilter(relEntityGate)
	relHandler := relations.NewHandler(relService)
	relHandler.SetEntityTypeLister(&entityTypeListerForGraphAdapter{svc: entityService})
	relHandler.SetEntityGate(relEntityGate)
	relations.RegisterRoutes(e, relHandler, campaignService, authService)

	// Posts widget: entity sub-notes with rich text, visibility, and reorder.
	postRepo := posts.NewPostRepository(a.DB)
	postService := posts.NewPostService(postRepo)
	postHandler := posts.NewHandler(postService)
	// Entity-privacy gate: the public posts list must respect entity
	// visibility + campaign binding, like the entity page.
	postHandler.SetEntityGate(&entityAccessAdapter{svc: entityService})
	postHandler.SetMentionHider(entityService)
	posts.RegisterRoutes(e, postHandler, campaignService, authService)

	// Player Notes (entity_notes) widget: per-user, per-entity notes
	// with a 5-tier audience ACL (private / dm_only / dm_scribe /
	// everyone / custom). The notifier is wired below after wsEventBus
	// is constructed; until then, mutations don't broadcast (which is
	// fine — this code path executes at startup, before any client can
	// reach the API).
	//
	// The holder is heap-allocated (pointer) so the method value bound
	// into the service captures the same struct that we mutate later
	// when wsEventBus exists.
	entityNotesRepo := entity_notes.NewRepository(a.DB)
	entityNotesNotifier := &entityNotesNotifierHolder{}
	entityNotesService := entity_notes.NewService(entityNotesRepo, entityNotesNotifier.Notify)
	entityNotesHandler := entity_notes.NewHandler(entityNotesService)
	entityNotesHandler.SetEntityGate(&entityAccessAdapter{svc: entityService})
	entity_notes.RegisterRoutes(e, entityNotesHandler, campaignService, authService, addonService)

	// Tags widget: campaign-scoped entity tagging (CRUD + entity associations).
	// Created before sync API so the tag service is available for the REST API handler.
	tagRepo := tags.NewTagRepository(a.DB)
	tagService := tags.NewTagService(tagRepo)
	// A tag with no colour of its own wears the campaign's Tags and marks
	// colour, read through this adapter so the widget never reads settings.
	tagColours := &tagColoursAdapter{svc: campaignService}
	tagService.SetCampaignColours(tagColours)
	tagService.SetMediaChecker(&entityMediaVerifierAdapter{svc: mediaService})
	tagHandler := tags.NewHandler(tagService)
	// Entity-privacy gate: the public per-entity tag read must respect
	// entity visibility + campaign binding, like the entity page.
	tagHandler.SetEntityGate(&entityAccessAdapter{svc: entityService})
	// Tag visibility grants: Owner-gated CRUD plus the effective-visibility
	// glance source. The grant service validates grant subjects against the
	// campaign (member/group lookups) and resolves labels for the badge.
	tagGrantRepo := tags.NewTagPermissionRepository(a.DB)
	tagGrantService := tags.NewTagGrantService(tagGrantRepo, tagRepo, campaignService, groupService)
	tagGrantService.SetCampaignColours(tagColours)
	tagHandler.SetGrantService(tagGrantService)
	tags.RegisterRoutes(e, tagHandler, campaignService, authService)
	// Shared tag adapter: feeds the entities glance (SetTagFetcher below) and the
	// syncapi permissions endpoint (SetTagGrantLister) the same tag-grant view.
	tagFetcherAdapter := &entityTagFetcherAdapter{svc: tagService, grantSvc: tagGrantService}

	// Stashes and moves: the service reaches entities, relations and members
	// only through the adapters in armory_stash_adapters.go. It is built before
	// the sync API so the API's stash endpoints can use it; the event bus does
	// not exist yet, so events bind to it later through stashEvents.
	stashEvents := &armoryStashEventAdapter{}
	// Sharing a hidden item needs the armory's own table; if its migration
	// failed the plugin is degraded and sharing is simply not offered. The
	// activity log is bound once the audit service exists, further down.
	var shareStore armory.ShareStore
	var copyStore armory.CopyStore
	var placeStore armory.PlaceStore
	if a.PluginHealth.IsHealthy(armory.AddonSlug) {
		shareStore = armory.NewShareRepository(a.DB)
		copyStore = armory.NewCopyRepository(a.DB)
		placeStore = armory.NewPlaceRepository(a.DB)
	} else {
		slog.Warn("armory plugin schema degraded — item sharing, remembered copies and item places are off")
	}
	shareAudit := &armoryShareAuditAdapter{}
	stashRepo := armory.NewStashRepository(a.DB)
	stashDirectory := &armoryStashDirectoryAdapter{svc: entityService, lists: characterListService}
	// The stash directory caches page-type facts for a few seconds; drop them
	// when the owner changes the lists so the change shows at once.
	characterListService.SetChangeHook(stashDirectory.Forget)
	panelActor := &armoryCharacterActorAdapter{svc: entityService}
	stashSvc := armory.NewStashService(armory.StashDeps{
		Repo:       stashRepo,
		Directory:  stashDirectory,
		Visibility: &entityVisibilityFilterAdapter{svc: entityService},
		Items:      relEntityGate,
		Actor:      panelActor,
		Fields:     &armoryEntityFieldsAdapter{svc: entityService},
		Relations:  &armoryHasItemAdapter{svc: relService},
		UserNames:  &armoryMemberNamesAdapter{svc: campaignService},
		Events:     stashEvents,
		Handouts:   &armoryHandoutAdapter{maps: mapsService, svc: entityService, dir: stashDirectory},
		Notifier:   &armoryGiveNotifierAdapter{svc: sessionsService},
		Shares:     shareStore,
		Auditor:    shareAudit,
		Copies:     copyStore,
		Places:     placeStore,
		Members:    &armoryMemberDirectoryAdapter{svc: campaignService},
	})
	mapGrants.gives = stashSvc
	// The hero's log reads game nights from sessions and keeps written lines in
	// the armory's own table, so it is off while that migration is unhealthy.
	if a.PluginHealth.IsHealthy(armory.AddonSlug) {
		stashSvc.SetHeroLog(armory.NewHeroLogRepository(a.DB), &armoryNightsAdapter{svc: sessionsService})
	}
	// A money change made on a sheet (web, Foundry, extension) leaves a line in
	// the character's history, like a move would.
	armoryObserver := &armoryMoneyObserver{history: armory.NewMoneyHistory(
		stashRepo, stashDirectory,
		func(ctx context.Context, campaignID string) bool {
			on, err := addonService.IsEnabledForCampaign(ctx, campaignID, "armory")
			return err == nil && on
		},
		stashEvents,
	)}
	// When players may change their hero's picks, and the Directors' bell for
	// a change. Its table belongs to its own schema; while that is unhealthy
	// the service is left out, so every hero stays open rather than a level
	// window never opening.
	var heroChangeSvc *entities.HeroChangeService
	if a.PluginHealth.IsHealthy(herochangeschema.SchemaSlug) {
		heroChangeSvc = entities.NewHeroChangeService(heroChangeRules{camps: campaignService},
			entities.NewHeroChangeRepository(a.DB), heroChangeBell{camps: campaignService, bell: sessionsService})
		entityHandler.SetHeroChanges(heroChangeSvc)
		campaignHandler.SetHeroChanges(func(ctx context.Context, campaignID string) bool {
			on, err := addonService.IsEnabledForCampaign(ctx, campaignID, entities.AddonPlayerCharacterClaiming)
			return err == nil && on
		})
	} else {
		slog.Warn("hero changes schema degraded — players' hero picks are never locked")
	}
	// Sheet history keeps every change to a page's field values so one can be
	// undone. Its tables belong to their own schema; while that is unhealthy
	// the history is not recorded and its buttons are left out.
	var sheetHistoryObs entities.FieldChangeObserver = noFieldObserver{}
	var sheetHistorySvc *entities.SheetHistoryService
	if a.PluginHealth.IsHealthy(sheethistoryschema.SchemaSlug) {
		sheetHistorySvc = entities.NewSheetHistoryService(entities.NewSheetHistoryRepository(a.DB), entityService)
		entityHandler.SetSheetHistory(sheetHistorySvc)
		sheetHistoryObs = sheetHistorySvc
		fieldSwitchService.SetHistory(sheetHistorySvc)
	} else {
		slog.Warn("sheet history schema degraded — sheet changes are not kept and cannot be undone")
	}
	waitingFightsSrc := &waitingCreatures{}
	waitingFolk := &waitingPeople{campaigns: campaignService, users: authService}
	entityService.SetFieldChangeObserver(fieldObservers{armoryObserver, heroChangeSvc, sheetHistoryObs, waitingFolk})
	// Companions: pages tied to a hero that follow the hero's player. The table
	// belongs to its own schema; while that is unhealthy no page is a companion,
	// the lists stay as they were and the Director's control is absent.
	var companionReconcile companionReconciler
	if a.PluginHealth.IsHealthy(companionschema.SchemaSlug) {
		entityService.SetCompanionStore(entities.NewCompanionRepository(a.DB))
		entityHandler.SetCompanions(entityService)
		companionReconcile = entityService
	} else {
		slog.Warn("companions schema degraded — companion pages are left out until it recovers")
	}
	// Numbers a player changes in Foundry that the game system keeps for the
	// Director wait here for a yes. Its table belongs to its own schema; while
	// that is unhealthy the Directors' list is left out, and filing fails, so
	// such a number is held with "try again" rather than stored unreviewed.
	sheetChangeSvc := entities.NewSheetChangeService(entities.NewSheetChangeRepository(a.DB), entityService)
	sheetChangeSvc.SetMoneyKeys(armory.SheetMoneyKeys())
	if a.PluginHealth.IsHealthy(sheetchangeschema.SchemaSlug) {
		entityHandler.SetSheetChanges(sheetChangeSvc)
		campaignHandler.RegisterDeskProvider(entities.NewSheetChangesDeskProvider(sheetChangeSvc))
	} else {
		slog.Warn("sheet changes schema degraded — players' Foundry changes to Director-held numbers are held until it recovers")
	}
	stashAPI := armory.NewStashAPI(stashSvc, &armoryMemberDirectoryAdapter{svc: campaignService})
	stashAPIHandler := syncapi.NewStashAPIHandler(
		&syncStashAPIAdapter{api: stashAPI},
		"armory",
	)
	// Quests for the Foundry module; the quest services attach below, once
	// the quests plugin is built.
	questAPI := &syncQuestAPIAdapter{stash: stashSvc, actors: stashAPI, signer: urlSigner}
	// Encounters for the Foundry module; the service attaches below.
	encounterAPI := &syncEncounterAPIAdapter{}
	// Homebrew asks for the Foundry module's GM card; the Workshop attaches
	// below, once it is built.
	homebrewAskAPI := &syncHomebrewAskAdapter{}
	heroRequestAPI := &syncHeroRequestAdapter{}
	campaignHandler.RegisterDeskProvider(homebrewAskDesk{asks: homebrewAskAPI})
	// Page trackers for the same card; the trackers service attaches below.
	trackersBoardAPI := &syncTrackersBoardAdapter{}
	// What players have worked out; the mysteries service attaches below.
	workedOutAPI := &syncWorkedOutAdapter{}
	// Crafting for the Foundry module; the service attaches below, once the
	// crafting plugin is built.
	craftingAPI := &syncCraftingAPIAdapter{actors: stashAPI}

	// REST API v1: versioned endpoints for external clients (Foundry VTT, etc.).
	// Authenticates via API keys, not browser sessions.
	syncAPIHandler := syncapi.NewAPIHandler(syncService, servedEntities, campaignService, relService)
	syncAPIHandler.SetHeroChanges(heroChangeSvc)
	syncAPIHandler.SetSheetReviewer(sheetChangeSvc)
	syncAPIHandler.SetItemFieldsGate(switchedCategoryGate(entityService, fieldSwitchService))
	syncAPIHandler.SetAddonLister(&addonListerAPIAdapter{svc: addonService})
	syncAPIHandler.SetFolderLister(folderService)
	if urlSigner != nil {
		syncAPIHandler.SetURLSigner(urlSigner)
	}
	// Expose tag-derived grants on the permissions endpoint for Foundry
	// ownership sync, reusing the entities glance adapter.
	syncAPIHandler.SetTagGrantLister(tagFetcherAdapter)
	syncAPIHandler.SetStandInSource(tagFetcherAdapter)
	syncAPIHandler.SetSystemEnabler(addonService)
	// The shop room service is shared with the armory web routes below, so the
	// Foundry module reads the same layout and visibility rules.
	shopRoomService := armory.NewShopRoomService(
		armory.NewShopRoomRepository(a.DB),
		&armoryShopCheckerAdapter{svc: entityService},
		&entityVisibilityFilterAdapter{svc: entityService},
	)
	armory.SetShopRoomPictures(shopRoomService, &shopRoomPictureAdapter{svc: mediaService})
	syncAPIHandler.SetShopRoomReader(shopRoomService, "armory")
	calendarAPIHandler := syncapi.NewCalendarAPIHandler(syncService, calendarService, campaignService)
	mediaAPIHandler := syncapi.NewMediaAPIHandler(syncService, mediaService)
	if urlSigner != nil {
		mediaAPIHandler.SetURLSigner(urlSigner)
	}
	// Needed to resolve the caller's role for ListMedia's Scribe+ gate.
	mediaAPIHandler.SetCampaignService(campaignService)
	mediaAPIHandler.SetMapImageGuard(mapsService)
	// A link the module hands to every player is for a file any player could open.
	mediaAPIHandler.SetPlayerMediaCheck(mediaHandler)
	// A Scribe's picture list holds only pictures their pages let them see.
	mediaAPIHandler.SetViewableMediaLister(mediaHandler)
	// The decks service is built here, ahead of its routes, because the media
	// server must be able to refuse a card's picture from the first request. It
	// asks even where the decks plugin is degraded: a campaign with no decks
	// tables has no card pictures, and any other failure refuses.
	decksLive := &decksLivePublisher{}
	// Cards wait for their moment: the facts a card's tests read are bound to
	// the trackers and layers services once they exist, and the watcher is told
	// whenever one of them may have changed.
	decksWatch := newDecksWatcher()
	decksFacts := &decksFactsAdapter{entities: entityService, characters: characterListService, tags: tagService}
	if a.PluginHealth.IsHealthy(calendar.PluginSlug) {
		decksFacts.calendars = calendarService
	}
	decksOn := func(ctx context.Context, campaignID string) bool {
		on, err := addonService.IsEnabledForCampaign(ctx, campaignID, decks.AddonSlug)
		return err == nil && on
	}
	// Told after each stored draw, deal and play; the Homebrew service joins it
	// below, once it exists.
	decksStory := newDecksStory(decksOn)
	// Fate cards bend a roll through the roll log, which is built later; it is
	// bound there.
	decksBender := &decksRollBender{}
	cardRules := &decksCardRules{sheet: entityService}
	decksOpts := []decks.Option{
		decks.WithRollBender(decksBender),
		decks.WithPictures(&decksPictureAdapter{svc: mediaService}),
		decks.WithNotifier(decksLive), decks.WithBell(&decksBellAdapter{notify: sessionsService}),
		decks.WithFacts(decksFacts), decks.WithMoments(decks.NewMomentRepository(a.DB)),
		decks.WithMomentNotifier(decksLive), decks.WithPoke(decksWatch.Poke),
		decks.WithSwitch(decksOn), decks.WithStory(decksStory), decks.WithAsks(decksStory),
		decks.WithScreen(decks.NewScreenRepository(a.DB)),
		// A card's number and condition effects are Homebrew rules; the Workshop
		// joins decksCardRules below, once it exists.
		decks.WithCardRules(cardRules),
	}
	// "From a rolling table" is offered only while the rolling tables plugin is
	// healthy; without it the option says so and a create is refused.
	if a.PluginHealth.IsHealthy(rolltables.PluginSlug) {
		decksOpts = append(decksOpts, decks.WithTables(&decksTablesAdapter{svc: rolltables.NewService(rolltables.NewRepository(a.DB))}))
	}
	decksSvc := decks.NewService(decks.NewRepository(a.DB),
		&decksHeroAdapter{svc: entityService}, &decksMemberAdapter{svc: campaignService}, decksOpts...)
	wireCardPictures(decksSvc, mediaService, mediaHandler, mediaAPIHandler)

	// Sync mapping handler for Foundry VTT bidirectional sync.
	// Reuses the sync mapping service created earlier for the owner dashboard.
	if g, ok := syncMappingSvcEarly.(interface {
		SetTargetChecker(syncapi.MappingTargetChecker)
	}); ok {
		g.SetTargetChecker(&syncMappingTargetAdapter{entities: entityService, maps: mapsService})
	}
	syncMappingHandler := syncapi.NewSyncHandler(syncMappingSvcEarly)
	mapAPIHandler := syncapi.NewMapAPIHandler(syncService, mapsService, drawingService, campaignService)
	syncChangeRepo := syncapi.NewSyncChangeRepository(a.DB)
	syncChangesHandler := syncapi.NewSyncChangesHandler(syncChangeRepo, campaignService)

	// Note API handler for sync API — uses the same note repo/service as the web handler.
	// Created here (before RegisterAPIRoutes) so the service is available; the web
	// handler wiring below reuses the same noteSvc instance.
	noteRepo := notes.NewNoteRepository(a.DB)
	attRepo := notes.NewAttachmentRepository(a.DB)
	noteSvc := notes.NewNoteServiceWithAttachments(noteRepo, attRepo)
	noteAPIHandler := syncapi.NewNoteAPIHandler(syncService, noteSvc)
	// Decides whether an API caller counts as a GM for notes shared with the GM.
	noteAPIHandler.SetCampaignService(campaignService)

	// Tag API handler for sync API — exposes tag CRUD and bulk tag operations.
	tagAPIHandler := syncapi.NewTagAPIHandler(syncService, tagService, entityService, campaignService)

	// Sync history: one record of both directions, read by the Manage page
	// and the Foundry module's History tab.
	// Every stored row also opens or closes a sync problem for the DM; a page
	// both sides changed keeps both versions there.
	syncAttentionRepo := syncapi.NewSyncAttentionRepository(a.DB)
	syncHistoryRepo := syncapi.ObserveAttention(syncapi.NewSyncHistoryRepository(a.DB), syncAttentionRepo)
	syncHistoryHandler := syncapi.NewSyncHistoryHandler(syncHistoryRepo, campaignService, syncService,
		syncHistoryEditorAdapter{audit: audit.NewAuditService(audit.NewAuditRepository(a.DB))})
	syncHistoryHandler.SetAttention(syncAttentionRepo)
	// Who is in each campaign's Foundry world, as the GM's client reports it.
	foundryPlayerRepo := syncapi.NewFoundryPlayerRepository(a.DB)
	syncHistoryHandler.SetFoundryPlayers(foundryPlayerRepo)
	// The monsters each campaign's Foundry world can place, for the AI.
	foundryMonsterRepo := syncapi.NewFoundryMonsterRepository(a.DB)
	syncHistoryHandler.SetFoundryMonsters(foundryMonsterRepo)
	// Which of those monsters each creature page is, and whose numbers play.
	foundryMatcher := syncapi.NewFoundryMatcher(foundryMonsterRepo, syncapi.NewFoundryMatchRepository(a.DB), foundryCreaturePages{entities: entityService})
	syncHistoryHandler.SetFoundryMatcher(foundryMatcher)
	// The scenes in each campaign's Foundry world, as the GM's client reports them.
	syncHistoryHandler.SetFoundryScenes(syncapi.NewFoundrySceneRepository(a.DB))
	// Codes a player types in Foundry to link their account without the GM.
	syncHistoryHandler.SetLinkCodes(syncapi.NewLinkCodes())

	// Cut scenes: built here, ahead of the sync API, which serves the Foundry
	// GM client a member's showings. The live channel and the presence hub
	// are bound once the websocket hub exists; the sync route is left out
	// while the plugin is degraded.
	cutsceneLive := &cutsceneLivePublisher{}
	cutscenePresence := &cutscenePresenceAdapter{foundry: foundryPlayerRepo}
	cutsceneRoll := &cutsceneRoller{} // bound once the roll log exists
	cutsceneFoundry := &cutsceneFoundryPreview{enabled: func(ctx context.Context, campaignID string) (bool, error) {
		return addonService.IsEnabledForCampaign(ctx, campaignID, syncapi.SyncAPIAddonSlug)
	}}
	cutscenesSvc := cutscenes.NewService(cutscenes.NewRepository(a.DB), &cutsceneMembersAdapter{svc: campaignService},
		cutscenes.WithPresence(cutscenePresence), cutscenes.WithPublisher(cutsceneLive), cutscenes.WithFoundryPreview(cutsceneFoundry),
		cutscenes.WithStory(cutsceneStoryAdapter{svc: entityService}), cutscenes.WithRoller(cutsceneRoll))
	var cutsceneSyncHandler *syncapi.CutsceneAPIHandler
	if a.PluginHealth.IsHealthy(cutscenes.PluginSlug) {
		cutsceneSyncHandler = syncapi.NewCutsceneAPIHandler(cutsceneSyncAdapter{svc: cutscenesSvc}, campaignService, cutscenes.AddonSlug)
	}

	// Hashes of the page scripts the Foundry module copies; filled after
	// every plugin's static files are mounted, at the end of RegisterRoutes.
	vendoredAssets := syncapi.NewVendoredAssetsHandler()

	// Card decks for the Foundry module; a degraded decks plugin leaves the
	// adapter empty, so its routes answer not found.
	// Tests for the Foundry module; attached once the Tests plugin is built
	// below, so a degraded plugin leaves its routes answering not found.
	testsSyncAPI := &syncTestsAdapter{}
	eveningSyncAPI := &syncEveningAdapter{sessions: sessionsService, camps: campaignService, announce: sessionsHandler.AnnounceNextNight}

	decksSyncAPI := &syncDecksAdapter{}
	if a.PluginHealth.IsHealthy(decks.PluginSlug) {
		decksSyncAPI.attach(decksSvc, decksOn)
	}

	if a.PluginHealth.IsHealthy("syncapi") {
		syncapi.RegisterAPIRoutes(e, syncAPIHandler, calendarAPIHandler, mediaAPIHandler, mapAPIHandler, noteAPIHandler, tagAPIHandler, syncMappingHandler, syncChangesHandler, stashAPIHandler, syncService, addonService, authService, campaignService, syncapi.WithSyncHistory(syncHistoryHandler), syncapi.WithQuests(syncapi.NewQuestAPIHandler(questAPI, campaignService, "armory")), syncapi.WithEncounters(syncapi.NewEncounterAPIHandler(encounterAPI, campaignService)), syncapi.WithCrafting(syncapi.NewCraftingAPIHandler(craftingAPI, crafting.AddonSlug)), syncapi.WithCutscenes(cutsceneSyncHandler), syncapi.WithVendoredAssets(vendoredAssets), syncapi.WithHomebrewAsks(syncapi.NewHomebrewAskAPIHandler(homebrewAskAPI, campaignService)), syncapi.WithHeroRequests(syncapi.NewHeroRequestAPIHandler(heroRequestAPI, campaignService)), syncapi.WithTrackersBoard(syncapi.NewTrackersBoardAPIHandler(trackersBoardAPI, campaignService)), syncapi.WithWorkedOut(syncapi.NewWorkedOutAPIHandler(workedOutAPI, campaignService)), syncapi.WithRollTables(syncapi.NewRollTablesAPIHandler(&syncRollTablesAdapter{svc: rolltables.NewService(rolltables.NewRepository(a.DB))}, campaignService)), syncapi.WithDecks(syncapi.NewDecksAPIHandler(decksSyncAPI, campaignService)), syncapi.WithTests(syncapi.NewTestsAPIHandler(testsSyncAPI, campaignService)), syncapi.WithEvening(syncapi.NewEveningAPIHandler(eveningSyncAPI, campaignService, sessions.SessionsAddonSlug)))
		syncapi.RegisterSyncHistoryPageRoutes(e, syncHistoryHandler, campaignService, authService)
		syncapi.RegisterFoundryPageRoutes(e, syncHistoryHandler, campaignService, authService)
		syncapi.RegisterAdminSyncFlowRoute(adminGroup, syncHistoryHandler)
		go syncapi.StartHistoryPruner(a.ShutdownCtx, syncHistoryRepo, foundryPlayerRepo, foundryMonsterRepo)
	}

	// NPC plugin: gallery/hub view for revealed character entities.
	// The visibility gate reuses entityVisibilityFilterAdapter (the same
	// adapter wired into sessions above), so Player/anonymous views are
	// narrowed by entities' canonical FilterViewableEntityIDs rather than a
	// second, hand-rolled predicate.
	npcRepo := npcs.NewNPCRepository(a.DB)
	npcSvc := npcs.NewNPCService(npcRepo, &npcEntityTypeFinderAdapter{lists: characterListService}, &entityVisibilityFilterAdapter{svc: entityService})
	npcSvc.SetTagLister(&npcTagListerAdapter{svc: tagService})
	npcSvc.SetPartyCheck(&npcPartyCheckAdapter{addons: addonService})
	npcSvc.SetStandInPicker(&npcStandInAdapter{tags: tagFetcherAdapter, types: entityService})
	npcSvc.SetFieldHider(npcFieldHider{types: entityService})
	npcHandler := npcs.NewHandler(npcSvc)
	npcHandler.SetVisibilityToggler(&npcVisibilityTogglerAdapter{svc: entityService})
	npcs.RegisterRoutes(e, npcHandler, campaignService, authService, addonService)
	// The npcs plugin contributes the NPCs/Monsters section of the unified
	// Characters page (the standalone NPC gallery folded in). npcHandler
	// structurally satisfies entities.NPCSectionProvider.
	entityHandler.SetNPCSectionProvider(npcHandler)

	// Armory plugin: gallery/hub view for item-category entities.
	// Same visibility-gate reasoning as the NPC plugin above.
	armoryRepo := armory.NewArmoryRepository(a.DB)
	armorySvc := armory.NewArmoryService(armoryRepo, &armoryItemTypeFinderAdapter{svc: entityService}, &entityVisibilityFilterAdapter{svc: entityService})
	armorySvc.SetTagLister(&armoryTagListerAdapter{svc: tagService})
	armorySvc.SetFieldHider(armoryFieldHider{types: entityService})
	armoryHandler := armory.NewHandler(armorySvc)

	// Instance service: named inventory collections per campaign.
	instRepo := armory.NewInstanceRepository(a.DB)
	instSvc := armory.NewInstanceService(instRepo, &entityVisibilityFilterAdapter{svc: entityService}, &entityCampaignCheckerAdapter{svc: entityService})
	instHandler := armory.NewInstanceHandler(instSvc)
	armoryHandler.SetInstanceService(instSvc)

	// Transaction service: purchase flow, stock management, transaction logging.
	txRepo := armory.NewTransactionRepository(a.DB)
	txSvc := armory.NewTransactionService(txRepo)
	txSvc.SetRelationMetadataUpdater(&armoryRelationMetadataAdapter{svc: relService})
	txSvc.SetRelationFinder(&armoryRelationFinderAdapter{svc: relService})
	txSvc.SetEntityCampaignChecker(&entityCampaignCheckerAdapter{svc: entityService})
	txHandler := armory.NewTransactionHandler(txSvc)
	txHandler.SetEntityVisibility(&entityVisibilityFilterAdapter{svc: entityService})
	// Stashes and moves: the service is built earlier, before the sync API.
	stashHandler := armory.NewStashHandler(stashSvc)
	// Buying shares the stash service's campaign lock, so a purchase and a
	// stash move can't spend the same coins.
	// Today's shelf: the goods out today are picked from the shop and the
	// calendar's day, and buying refuses one that is not out.
	shopTodaySvc := armory.NewShopTodayService(
		armory.NewShopShelfRepository(a.DB),
		&armoryShopCheckerAdapter{svc: entityService},
		&entityVisibilityFilterAdapter{svc: entityService},
		&shopSellsAdapter{svc: relService},
		&shelfDayAdapter{cal: calendarService},
	)
	armory.SetShopRoomListings(shopRoomService, &shopSellsAdapter{svc: relService})
	// A price won at the counter is charged on the day it was won; the table
	// exists only while the armory's own migration did.
	var shopBuyOpts []armory.ShopBuyOption
	var shopRollRepo armory.ShopRollRepository
	if a.PluginHealth.IsHealthy(armory.AddonSlug) {
		shopRollRepo = armory.NewShopRollRepository(a.DB)
		shopBuyOpts = append(shopBuyOpts, armory.WithHaggles(shopRollRepo))
	}
	shopBuySvc := armory.NewShopBuyService(stashSvc, txSvc, &armoryShopCheckerAdapter{svc: entityService}, armory.NewPurchaseRequestRepository(a.DB), shopTodaySvc, shopBuyOpts...)
	// The owner's Needs you counts waiting buy and stash requests while the
	// Armory is on for the campaign; a degraded Armory adds no line.
	if a.PluginHealth.IsHealthy(armory.AddonSlug) {
		campaignHandler.RegisterDeskProvider(armory.NewDeskProvider(a.DB, armoryOnFor(addonService)))
	}
	shopBuyHandler := armory.NewShopBuyHandler(shopBuySvc)
	// The Foundry module buys through the sync API as the player at the table,
	// with the same service and acting-as rule as the stash calls. Its routes
	// are registered above and read this at request time.
	syncAPIHandler.SetShopBuyer(&syncShopBuyAPIAdapter{actors: stashAPI, buy: shopBuySvc})
	// The level-up hold: its table has its own schema, so while that is
	// unhealthy the routes stay unwired (404) and no hero is ever held.
	// The player's web story takes the same hold, so it is built once here.
	var levelUpHoldSvc *entities.LevelUpHoldService
	if a.PluginHealth.IsHealthy(herolevelupschema.SchemaSlug) {
		levelUpHoldSvc = entities.NewLevelUpHoldService(entities.NewLevelUpLeaseStore(a.DB))
		holdAdapter := &levelUpHoldAdapter{actors: stashAPI, hero: entityService, holds: levelUpHoldSvc}
		syncAPIHandler.SetLevelUpHold(holdAdapter)
		syncAPIHandler.SetLevelUpGuard(levelUpHoldSvc)
		if a.PluginHealth.IsHealthy(dmscreen.PluginSlug) {
			// Without the level-up tables no player rule can be read, so players keep the old rule.
			holdAdapter.offers = levelUpOfferGate{settings: dmLevelUpSettingsAdapter{camps: campaignService}, ups: dmscreen.NewLevelUpRepository(a.DB)}
		}
		entityHandler.SetLevelUpHold(levelUpHoldSvc)
	}
	entityHandler.SetCharacterPagePanel(entities.PagePanel{
		Addon: "armory",
		URL: func(campaignID, entityID string) string {
			return "/campaigns/" + campaignID + "/armory/characters/" + entityID + "/panel"
		},
		// The panel answers empty to anyone who can't act for the hero (the
		// stash service's canAct). A Scribe is already on a page they can see.
		Draws: func(ctx context.Context, campaignID, entityID, userID string, role int) bool {
			if role >= int(campaigns.RoleScribe) {
				return true
			}
			ok, err := panelActor.CanUserActAsBuyer(ctx, campaignID, entityID, userID, role)
			return err == nil && ok
		},
	})
	shopRoomHandler := armory.NewShopRoomHandler(shopRoomService)
	lookPages := &armoryLookEntityAdapter{svc: entityService}
	itemLookService := armory.NewItemLookService(
		armory.NewItemLookRepository(a.DB),
		lookPages,
		&entityVisibilityFilterAdapter{svc: entityService},
	)
	itemLookHandler := armory.NewItemLookHandler(itemLookService)
	armory.RegisterRoutes(e, armoryHandler, txHandler, instHandler, stashHandler, shopRoomHandler, itemLookHandler, shopBuyHandler, campaignService, authService, addonService)
	// The Shops street: every shop page the viewer can see, drawn as storefronts.
	shopStreetService := armory.NewShopStreetService(
		armory.NewShopFrontRepository(a.DB),
		&armoryShopCheckerAdapter{svc: entityService},
		&armoryShopListerAdapter{svc: entityService},
		stashSvc,
	)
	syncAPIHandler.SetShopStreetReader(&syncShopStreetAdapter{svc: shopStreetService})
	armory.RegisterStreetRoutes(e, armory.NewShopStreetHandler(shopStreetService), campaignService, authService, addonService)
	armory.RegisterShelfRoutes(e, armory.NewShopTodayHandler(shopTodaySvc), campaignService, authService, addonService)

	// Notes widget: personal floating note-taking panel (Google Keep-style).
	// noteSvc was created above (before REST API v1 registration).
	noteHandler := notes.NewHandler(noteSvc)
	noteHandler.SetAttachmentService(noteSvc)
	noteHandler.SetMediaUploader(&mediaUploadAdapter{svc: mediaService})
	noteHandler.SetPictureUploader(&mediaUploadAdapter{svc: mediaService})
	// Who may open a picture in a note is decided by who can read the notes
	// holding it, asked of the notes service rather than its tables.
	mediaHandler.SetNoteMediaAccess(&noteMediaAccessAdapter{svc: noteSvc})
	mediaHandler.SetOwnPageChecker(&ownPageCheckerAdapter{svc: entityService})
	noteHandler.SetMemberLister(campaignService)
	noteHandler.SetCharacterLister(&journalCharacterAdapter{svc: entityService})
	notePages := &notesPagesAdapter{svc: entityService}
	noteHandler.SetPageNamer(notePages)
	noteHandler.SetPageLinker(notePages)
	noteHandler.SetPlayerNotes(&pageNotesAdapter{players: entityNotesService, addons: addonService})
	// Each game night gives every member a Journal entry; the night's log
	// reads the ones the DM can read for the check-in.
	nightEntries := sessions.NewNightEntryService(sessionsRepo, sessions.NewNightEntryRepository(a.DB),
		&nightJournalAdapter{svc: noteSvc}, notePages, sessions.NewSightingRepository(a.DB))
	nightJournal := &nightJournalAdapter{svc: noteSvc}
	nightEntries.SetLines(sessions.NewNightLineRepository(a.DB), &nightPageResolver{svc: entityService}, nightJournal)
	sessionsHandler.SetNightEntryService(nightEntries)
	// The hero's log shares its written lines with the night's.
	if a.PluginHealth.IsHealthy(sessions.PluginSlug) {
		stashSvc.SetHeroNights(&armoryHeroNightAdapter{lines: nightEntries, addons: addonService})
	}
	journalNights := &journalNightsAdapter{svc: nightEntries, sessions: sessionsService, addons: addonService}
	noteSvc.SetNightEntries(journalNights)
	noteHandler.SetNightEntries(journalNights)
	// A night that moves takes the entries started for it along.
	sessions.ConfigureNightEntryFollower(sessionsService, nightEntries)
	// One pass, once per site, removes the blank entries made before entries
	// started on request. Best effort, in the background: it never delays
	// startup, and a failed pass is retried on the next boot.
	go func() {
		res, _, err := tidyNightEntriesOnce(a.ShutdownCtx, settingsRepo, nightEntries, time.Now())
		if err != nil {
			slog.Error("tidying blank game-night entries failed", slog.Any("error", err))
			return
		}
		if res.Removed > 0 {
			slog.Info("blank game-night entries tidied", slog.Int("removed", res.Removed), slog.Int("checked", res.Checked))
		}
	}()
	// The day before each night, and after it, the entries put items in the
	// bell; a loop sends them.
	nightEntries.SetBells(&nightBellCampaignsAdapter{campaigns: campaignService, addons: addonService}, sessionsService, sessionsService)
	nightEntries.SetBellRoster(sessionsService)
	go sessions.StartNightBells(a.ShutdownCtx, nightEntries)
	notes.RegisterRoutes(e, noteHandler, campaignService, authService)
	// A player can allow the Foundry notebook to use their notes. Grants go
	// only to an address that may already call Chronicle across sites.
	noteGrants := notes.NewAppGrantService(notes.NewAppGrantRepository(a.DB))
	// See wsRevokerHolder: wsHub itself is constructed further down.
	noteGrants.SetConnectionRevoker(wsRevoker)
	go notes.StartAppGrantPruner(a.ShutdownCtx, noteGrants)
	noteGrantHandler := notes.NewAppGrantHandler(noteGrants, &notesOriginAllower{baseURL: a.Config.BaseURL, settings: settingsService})
	// Pictures and voice memos in the frames load through member-checked
	// signed links, as Foundry's media does.
	noteGrantHandler.SetMediaLinker(mediaHandler)
	// A grant ends whenever the player's sessions do (password reset or
	// change, force sign-out).
	auth.OnSessionsRevoked(authService, func(ctx context.Context, userID string) {
		if err := noteGrants.RevokeAllForUser(ctx, userID); err != nil {
			slog.Error("revoking notes app grants failed", slog.String("user_id", userID), slog.Any("error", err))
		}
	})
	// The account page lists those grants beside the person's browsers.
	authHandler.SetConnectedApps(&connectedNoteApps{grants: noteGrants, campaigns: campaignService})
	authHandler.SetCampaignLister(campaigns.AccountCampaignLister{Service: campaignService})
	// Deleting your own account: the campaign side runs first and refuses
	// while the person still owns a campaign; once the account is emptied,
	// the rest of what other plugins hold about the person goes.
	auth.ConfigureAccountDeletion(authService, &accountDeletionAdapter{campaigns: campaignService})
	auth.OnAccountDeleted(authService, func(ctx context.Context, userID string) {
		forgetDeletedAccount(ctx, userID, entityRepo, entityNotesRepo, noteRepo, sessionsRepo, syncService)
		if practiceRepo != nil {
			if _, err := practiceRepo.DeleteForUserEverywhere(ctx, userID); err != nil {
				slog.Error("clearing deleted account's practice heroes failed", slog.String("user_id", userID), slog.Any("error", err))
			}
		}
	})
	// A night's question is not asked of someone who has left its campaign.
	campaigns.OnMemberRemoved(campaignService, func(ctx context.Context, campaignID, userID string) {
		if err := sessionsRepo.ReadCampaignAsks(ctx, campaignID, userID); err != nil {
			slog.Error("clearing a former member's game-night asks failed",
				slog.String("campaign_id", campaignID), slog.String("user_id", userID), slog.Any("error", err))
		}
	})
	// Merging a guest: their characters and notes in the campaign go to the
	// account they merged into, before the guest account is emptied.
	auth.OnGuestMerged(authService, func(ctx context.Context, campaignID, guestID, targetID string) error {
		if err := moveGuestThings(ctx, campaignID, guestID, targetID, entityRepo, entityNotesRepo, noteRepo, sessionsRepo); err != nil {
			return err
		}
		if practiceRepo == nil {
			return nil
		}
		// The newest few stay, so the receiver never ends up past the cap.
		return practiceRepo.MoveUser(ctx, campaignID, guestID, targetID, entities.MaxPracticeHeroes)
	})
	// Removing a player from a campaign ends their grants there, so a later
	// re-invite starts with none.
	campaigns.OnMemberRemoved(campaignService, func(ctx context.Context, campaignID, userID string) {
		if err := noteGrants.RevokeAllInCampaign(ctx, campaignID, userID); err != nil {
			slog.Error("revoking notes app grants on removal failed", slog.String("campaign_id", campaignID), slog.String("user_id", userID), slog.Any("error", err))
		}
	})
	// A member who leaves or is removed takes their practice heroes with them;
	// they were only ever theirs to try things on.
	if practiceRepo != nil {
		campaigns.OnMemberRemoved(campaignService, func(ctx context.Context, campaignID, userID string) {
			if _, err := practiceRepo.DeleteForUser(ctx, campaignID, userID); err != nil {
				slog.Error("clearing a former member's practice heroes failed",
					slog.String("campaign_id", campaignID), slog.String("user_id", userID), slog.Any("error", err))
			}
		})
		// Practice heroes are for Players. Someone who stops being one has
		// nothing a Director could say yes to, so a waiting ask would only sit
		// in the list; the hero itself stays on their shelf.
		campaigns.OnMemberRoleChanged(campaignService, func(ctx context.Context, campaignID, userID string, from, to campaigns.Role) {
			if to == campaigns.RolePlayer {
				return
			}
			if _, err := practiceRepo.ClearWaitingForUser(ctx, campaignID, userID); err != nil {
				slog.Error("clearing a former player's waiting practice ask failed",
					slog.String("campaign_id", campaignID), slog.String("user_id", userID), slog.Any("error", err))
			}
		})
	}
	// Leaving a campaign: the leaver's characters go back to "Free to pick" and
	// the owner gets one bell note.
	campaigns.ConfigureLeaving(campaignService,
		&companionLeaveAdapter{inner: &leaveCharacterAdapter{store: entityRepo.(leaveCharacterStore)}, reconciler: companionReconcile},
		&leaveNotifierAdapter{svc: sessionsService})
	// The campaign's Sync API switch governs outside apps, the notebook too.
	notesAppGate := func(ctx context.Context, campaignID string) (bool, error) {
		return addonService.IsEnabledForCampaign(ctx, campaignID, syncapi.SyncAPIAddonSlug)
	}
	noteHandler.SetJotsGate(func(ctx context.Context, campaignID string) (bool, error) {
		return addonService.IsEnabledForCampaign(ctx, campaignID, addons.JotNotesAddonSlug)
	})
	notesApp := notes.RegisterAppGrantRoutes(e, noteHandler, noteGrantHandler, noteGrants, notesAppGate, campaignService, authService)
	// The jot panel lists a page's Player Notes too, each kind over its own
	// routes and rules.
	entity_notes.RegisterAppRoutes(notesApp, entityNotesHandler, addonService)
	// The editor's @ page picker, as the player sees pages.
	notesApp.GET("/entities/search", entityHandler.SearchAPI, campaigns.RequireViewAccess())
	notesApp.GET("/entities/:eid/preview", entityHandler.PreviewAPI, campaigns.RequireViewAccess())
	// Building monsters and heroes over a grant marked for it: every route
	// below and the game system's, further down, carries mayBuild.
	mayBuild := notes.RequireBuildGrant()
	noteGrantHandler.AllowEmbedMode("monster")
	noteGrantHandler.AllowEmbedMode("hero")
	entities.RegisterBuildAppRoutes(notesApp, entityHandler, mayBuild)
	syncapi.RegisterBuildAppRoutes(notesApp, syncAPIHandler, mayBuild)
	// The Foundry calendar window: the calendar page over the same grant,
	// each route at its site gate, only while the calendar plugin is healthy.
	if a.PluginHealth.IsHealthy(calendar.PluginSlug) {
		calendar.RegisterAppRoutes(notesApp, calendarHandler, addonService)
		noteGrantHandler.AllowEmbedMode(calendar.PluginSlug)
	}
	// The Tonight card's table log in the Foundry frame's player screen: the
	// card reads tonight's lines and writes the member's own over the grant.
	// Only with the screen and game nights both healthy.
	if a.PluginHealth.IsHealthy(sessions.PluginSlug) && a.PluginHealth.IsHealthy(dmscreen.PluginSlug) {
		sessions.RegisterNightLogAppRoutes(notesApp, sessionsHandler,
			addons.RequireAddon(addonService, "calendar"), addons.RequireAddon(addonService, sessions.SessionsAddonSlug))
	}

	// Relations widget routes already registered above (before REST API v1).

	// Audit plugin: campaign activity logging and history.
	auditRepo := audit.NewAuditRepository(a.DB)
	auditService := audit.NewAuditService(auditRepo)
	// A campaign's feature switches go to its own activity log.
	addonHandler.SetCampaignActivityLogger(&addonCampaignActivityAdapter{svc: auditService})
	shareAudit.svc = auditService
	// Recent Activity lists what Foundry wrote, connected and settled.
	auditService.SetFoundryActivity(auditFoundryAdapter{repo: syncapi.NewSyncHistoryRepository(a.DB)})
	auditHandler := audit.NewHandler(auditService)
	auditHandler.SetZone(func(ctx context.Context, userID string) *time.Location {
		u, err := authService.GetUser(ctx, userID)
		if err != nil || u == nil || u.Timezone == nil {
			return nil
		}
		return timeutil.LoadLocation(*u.Timezone)
	})
	// Guard the entity-history endpoint with campaign ownership + per-entity
	// visibility, resolved via the entities service (SEC-IDOR-2).
	auditHandler.SetEntityViewGuard(&auditEntityViewGuardAdapter{svc: entityService})
	audit.RegisterRoutes(e, auditHandler, campaignService, authService)
	// Campaign history: save points, going back, and the History page.
	historyAI := a.wireHistory(historyDeps{
		campaigns: campaignService, auth: authService, audit: auditService,
		entities: entityService, sheets: sheetHistorySvc,
		changes: syncChangeRepo, ws: wsRevoker, nights: nightEntries,
		settings: campaignHandler,
	})

	// Wire audit logging into mutation handlers so CRUD actions are recorded.
	entityHandler.SetAuditService(auditService)
	// The calendar plugin has no audit hook, so calendar changes are not in the
	// campaign's activity log.

	// Wire the per-campaign read window into the operator diagnostics, so it
	// can answer "why does MY campaign look like this?" and not only "which
	// code is running". The route table is a closure, evaluated when the
	// diagnostic runs, because routes are still being registered below this
	// line and because it keeps Echo types out of the adapter file.
	systems.SetCampaignDiagProvider(campaignDiagAdapter{
		campaigns: campaignService,
		addons:    addonService,
		entities:  entityService,
		routes: func() []systems.RouteFact {
			live := e.Router().Routes()
			out := make([]systems.RouteFact, 0, len(live))
			for _, r := range live {
				out = append(out, systems.RouteFact{Method: r.Method, Path: r.Path, Handler: a.routeHandler(r.Method, r.Path)})
			}
			return out
		},
		// Read from the same catalog the sidebar links from, never re-typed
		// here — a copied path would keep reporting the old destination
		// after the real one moved.
		sidebarCalendarPath: navAppPath(calendar.PluginSlug),
	})

	// The calendar.* diagnostic: counts only
	// (calendars/events/moons/eras/kinds), the plugin's own migration state,
	// and the Foundry sync state — never event text, member names, or
	// answers. A separate provider/interface from campaignDiagAdapter above,
	// mirroring how entity.* has its own EntityDiagProvider.
	systems.SetCalendarDiagProvider(calendarDiagAdapter{
		campaigns:    campaignService,
		addons:       addonService,
		calendar:     calendarService,
		pluginHealth: a.PluginHealth,
	})

	// And the enable-state checker the hub fragment route consults
	// to render the disabled-extension placeholder. addonService
	// already exposes IsEnabledForCampaign with the canonical narrow
	// interface shape entities + syncapi use.
	campaignHandler.SetExtensionEnableChecker(addonService)
	timelineHandler.SetAuditService(auditService)
	entityHandler.SetTagFetcher(tagFetcherAdapter)
	entityHandler.SetPageParts(&entityPagePartsAdapter{tags: tagHandler, rels: relHandler})
	entityHandler.SetTimelineSearcher(timelineSvc)
	entityHandler.SetMapSearcher(mapsService)
	entityHandler.SetCalendarSearcher(calendarService)
	entityHandler.SetSessionSearcher(&sessionSearchAdapter{addons: addonService, svc: sessionsService})
	systemSearch := systems.NewSystemSearchAdapter(addonService)
	entityHandler.SetSystemSearcher(systemSearch)
	entityHandler.SetMemberLister(campaignService)
	entityHandler.SetGroupLister(groupService)
	entityHandler.SetCache(a.Redis)

	// --- Undo for world pages: History, Trash, save clashes ---
	// Wired here, after settings exists, because the Trash's retention is a
	// site setting. Until SetPageSafety runs, deletes are permanent.
	pageSafetyRepo := entities.NewPageSafetyRepository(a.DB)
	entityService.SetPageSafety(pageSafetyRepo)
	pageSafetyService := entities.NewPageSafetyService(pageSafetyRepo, entityRepo, entityService, settingsService)
	// Player Notes are counted (never read) so a delete and the Trash can say
	// how many notes go with a page; without the wiring they just stay quiet.
	pageSafetyService.SetNoteCounter(entityNotesService)
	entityHandler.SetTrashNoteCounter(pageSafetyService)
	// Game nights, pictures and maps share the campaign Trash with pages.
	pageSafetyService.AddTrashKind(gameNightTrash{svc: sessionsService, backOn: sessionsHandler.EmailBackOn})
	pageSafetyService.AddTrashKind(pictureTrash{svc: mediaService})
	pageSafetyService.AddTrashKind(mapTrash{svc: mapsService})
	campaignHandler.RegisterDeskProvider(entities.NewDeskProvider(pageSafetyService))
	pageSafetyHandler := entities.NewPageSafetyHandler(pageSafetyService, entityService, campaignService)
	pageSafetyHandler.SetAuditService(auditService)
	entities.RegisterPageSafetyRoutes(e, pageSafetyHandler, campaignService, authService)
	go pageSafetyService.StartPurger(a.ShutdownCtx)

	// What players changed: every change a Player makes to a page, by hand or
	// through their AI, for the owner to search and undo. It hears about
	// writes beside the Armory's money history; without its tables, writes
	// go on exactly as before.
	a.registerPlugin(PluginRegistration{
		Slug:     playerchanges.PluginSlug,
		StaticFS: echo.MustSubFS(playerchanges.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			{Name: "player-changes", Scripts: []string{"js/player_changes.js"}},
		},
	})
	if a.PluginHealth.IsHealthy(playerchanges.PluginSlug) {
		keepMonths := func(ctx context.Context) int { return settingsService.LongTermTrashMonths(ctx) }
		playerChangesSvc := playerchanges.NewService(playerchanges.NewRepository(a.DB),
			&playerChangePages{entities: entityService, safety: pageSafetyService}, keepMonths)
		entityService.SetFieldChangeObserver(fieldObservers{armoryObserver, heroChangeSvc, sheetHistoryObs, waitingFolk,
			&playerChangeRecorder{svc: playerChangesSvc, members: campaignService, types: entityService}})
		playerchanges.RegisterRoutes(e, playerchanges.NewHandler(playerChangesSvc,
			func(c *echo.Context) int { return keepMonths(c.Request().Context()) },
			func(c *echo.Context) *time.Location {
				u, err := authService.GetUser(c.Request().Context(), auth.GetUserID(c))
				if err != nil || u == nil || u.Timezone == nil {
					return nil
				}
				return timeutil.LoadLocation(*u.Timezone)
			}), campaignService, authService)
		// Pages a player removed stay whole past the Trash's days, for the
		// Long-term trash's length, so the owner can still bring them back.
		pageSafetyService.SetLongTermTrash(playerChangesSvc)
		adminHandler.SetLongTermTrashSizer(playerChangesSvc)
		go playerChangesSvc.StartPacker(a.ShutdownCtx)
		campaignHandler.RegisterDeskProvider(playerchanges.NewDeskProvider(playerChangesSvc))
	} else {
		slog.Warn("player changes plugin degraded — What players changed is not available")
	}

	// --- Extra places in the page tree ---
	// One page listed under more than one parent. The service is also the
	// guard page moves ask, so a move can't loop through a listing.
	placeService := entities.NewPlaceService(entityRepo, entities.NewPlaceRepository(a.DB))
	entityHandler.SetPlaceService(placeService)
	if g, ok := entityService.(interface{ SetPlaceGuard(entities.PlaceGuard) }); ok {
		g.SetPlaceGuard(placeService)
	}

	// A category's named layouts exist only while their tables migrated;
	// without them every category keeps its one main layout.
	var pageLayoutService entities.PageLayoutService
	if a.PluginHealth.IsHealthy(layoutschema.PluginSlug) {
		pageLayoutService = entities.NewPageLayoutService(entities.NewPageLayoutRepository(a.DB))
		entityHandler.SetPageLayouts(pageLayoutService)
		if s, ok := entityService.(interface {
			SetPageLayoutStore(entities.PageLayoutService)
		}); ok {
			s.SetPageLayoutStore(pageLayoutService)
		}
	} else {
		slog.Warn("page layout tables degraded — each category has only its main layout")
	}

	// Home blocks that can sit on a page ask this before answering a guest,
	// so a block shows only where the owner placed it and the guest may open.
	blockPlacement := entities.NewBlockPlacementChecker(entityService, pageLayoutService)
	sessionsHandler.SetPlacementChecker(blockPlacement)
	calendarHandler.SetPlacementChecker(blockPlacement)

	// The home's Pinned Pages widget: each member's starred pages always, and
	// the Director's pins for everyone while their table migrated.
	pinsHealthy := a.PluginHealth.IsHealthy(pinschema.PluginSlug)
	if !pinsHealthy {
		slog.Warn("page pins table degraded — the Pinned Pages widget shows only each member's starred pages")
	}
	pagePinService := entities.NewPagePinService(entities.NewPagePinRepository(a.DB), entityService, pinsHealthy)
	entities.RegisterPagePinRoutes(e, entities.NewPagePinHandler(pagePinService), campaignService, authService)
	entities.RegisterEntityListRoutes(e, entities.NewEntityListHandler(entityService), campaignService, authService)

	// --- Entity Block Registry ---
	// Create the block registry and let each plugin register its block types.
	// This drives validation, rendering, and the Customizer's palette.
	blockRegistry := entities.NewBlockRegistry()
	entities.RegisterCoreBlocks(blockRegistry)
	// Recent Pages on an ordinary page reads its pages as the home does.
	blockRegistry.SetRecentPagesLister(&recentEntityListerAdapter{svc: entityService})
	// The Standing block and its routes exist only while its tables migrated
	// (its script loads on sight from the entities plugin's assets).
	if a.PluginHealth.IsHealthy(entities.StandingPluginSlug) {
		standingService := entities.NewStandingService(entities.NewStandingRepository(a.DB), entityService)
		entities.RegisterStandingRoutes(e, entities.NewStandingHandler(standingService, entityService), campaignService, authService)
		registerStandingBlock(blockRegistry, standingService)
	} else {
		slog.Warn("standing tables degraded — the Standing block is not available")
	}
	blockRegistry.Register(entities.BlockMeta{
		Type: entities.BlockCharacterItems, Label: "Items and money", Icon: "fa-sack-dollar", Picture: entities.PictureTable,
		Description: "What a character carries, their money and recent moves",
		Addon:       armory.AddonSlug, Contexts: []string{"template"},
	}, entities.RenderCharacterItemsBlock)

	// Widget-binding framework: the dynamic host↔widget-type↔instance
	// registry + service. Widget types register declaratively; the service
	// resolves a host's instance via the precedence chain (own binding →
	// entity-type template → default).
	widgetRegistry := widgetbindings.NewRegistry()
	widgetRegistry.Register(timeline.NewTimelineWidgetType(timelineSvc))
	// Registers the calendar and worldstate widget types. service.Sweep
	// skips widget types it does not recognize rather than deleting their
	// bindings, so a GM's entity→calendar bindings persist across any gap
	// in these types' registration and resolve again once InstanceExists
	// can answer for them.
	widgetRegistry.Register(calendar.NewCalendarWidgetType(calendarService))
	widgetRegistry.Register(calendar.NewWorldstateWidgetType(calendarService))
	// maps registers with no campaign default — the legacy entity.map_id
	// fallback lives in the map_editor closure instead.
	widgetRegistry.Register(maps.NewMapWidgetType(mapsService))
	widgetBindingSvc := widgetbindings.NewService(widgetbindings.NewRepository(a.DB), widgetRegistry)
	// The timeline and maps services call OnInstanceDeleted on delete so a
	// removed instance's bindings are swept promptly. The calendar service has
	// no such hook: Resolve's render-time guard skips and deletes its orphans.
	// Reached via a type assertion so the service interfaces stay unchanged.
	if t, ok := timelineSvc.(interface {
		SetBindingCleaner(timeline.BindingCleaner)
	}); ok {
		t.SetBindingCleaner(widgetBindingSvc)
	}
	if m, ok := mapsService.(interface {
		SetBindingCleaner(maps.BindingCleaner)
	}); ok {
		m.SetBindingCleaner(widgetBindingSvc)
	}
	// The create-or-pick binding UI (picker + bind/create/unbind, Scribe+).
	bindingHandler := widgetbindings.NewHandler(widgetBindingSvc, widgetRegistry)
	bindingHandler.SetPageAccess(bindingPageAccess{entities: entityService})
	widgetbindings.RegisterRoutes(e, bindingHandler, campaignService, authService)

	// renderBoundBlock is the single seam every widget-bound entity block goes
	// through on first render. It resolves the host's instance via the
	// framework and delegates to the widget type's RenderBlock — the same
	// path the binding handler uses for a post-mutation swap, so the initial
	// render and the swap are byte-identical. legacyID is the maps
	// `entity.map_id` fallback, used only when nothing else resolves (a
	// binding always wins).
	renderBoundBlock := func(widgetType string, rc entities.BlockRenderContext, legacyID string) templ.Component {
		wt, ok := widgetRegistry.Get(widgetType)
		if !ok {
			return templ.NopComponent
		}
		hostID := ""
		entityTypeID := ""
		if rc.Entity != nil {
			hostID = rc.Entity.ID
			entityTypeID = strconv.Itoa(rc.Entity.EntityTypeID)
		}
		var res widgetbindings.Resolution
		if rc.CC != nil && rc.CC.Campaign != nil && hostID != "" {
			host := widgetbindings.HostRef{
				CampaignID:   rc.CC.Campaign.ID,
				Type:         widgetbindings.HostTypeEntity,
				ID:           hostID,
				EntityTypeID: entityTypeID,
			}
			if r, err := widgetBindingSvc.Resolve(context.Background(), host, widgetType); err == nil {
				res = r
			}
		}
		// Legacy fallback (maps entity.map_id) only when nothing resolved.
		if !res.Resolved() && legacyID != "" {
			res = widgetbindings.Resolution{InstanceID: legacyID, Source: widgetbindings.SourceDefault, WidgetType: widgetType}
		}
		role := 0
		if rc.CC != nil {
			role = rc.CC.VisibilityRole()
		}
		return wt.RenderBlock(context.Background(), widgetbindings.BlockRenderContext{
			CC:         rc.CC,
			HostID:     hostID,
			UserID:     rc.UserID,
			CSRFToken:  rc.CSRFToken,
			Role:       role,
			Resolution: res,
			// Set by the entities plugin on the map block a handout's page gets.
			OpenOnArrival: rc.Block.Config[entities.BlockConfigOpenOnArrival] == true,
		})
	}

	// Calendar plugin blocks (requires "calendar" addon).
	blockRegistry.Register(entities.BlockMeta{
		Type: "upcoming_events", Label: "Upcoming events", Icon: "fa-calendar-check", Picture: entities.PictureCalendar,
		Description: "Upcoming calendar events list", Addon: "calendar",
		Contexts: []string{"template"},
		ConfigFields: []entities.ConfigFieldMeta{
			{Key: "limit", Label: "Events to show", Type: "number", Min: entities.IntPtr(1), Max: entities.IntPtr(20), Default: 5},
		},
	}, func(ctx entities.BlockRenderContext) templ.Component {
		// Reuses the calendar plugin's own hx-get fragment, the same one
		// the dashboard/category "Upcoming Events" cards lazy-load — see
		// upcoming_events_block.templ.
		limit := entities.BlockConfigLimit(ctx.Block.Config, "limit", 5)
		return upcomingEventsBlockShell(ctx.CC.Campaign.ID, limit)
	})
	// entity_calendar — the entity-page calendar embed, bindable to any of
	// the campaign's calendars (widgetbindings). Singleton per page (the
	// swap target is a fixed DOM id). Renders that calendar's upcoming
	// events only; calendar.calendarWidgetType's doc comment says why.
	// calendar_preview is the dashboard's own upcoming-events card.
	blockRegistry.Register(entities.BlockMeta{
		Type: "entity_calendar", Label: "Calendar (this page)", Icon: "fa-calendar-days", Picture: entities.PictureCalendar,
		Description: "Upcoming events for a bound calendar",
		Addon:       "calendar", Contexts: []string{"template"}, Singleton: true,
	}, func(rc entities.BlockRenderContext) templ.Component {
		return renderBoundBlock(calendar.WidgetTypeCalendar, rc, "")
	})

	// entity_worldstate — the entity-page/dashboard sky embed, bindable to
	// any of the campaign's calendars (widgetbindings). Singleton like
	// entity_calendar. It renders the sky only.
	blockRegistry.Register(entities.BlockMeta{
		Type: "entity_worldstate", Label: "World sky", Icon: "fa-hourglass-half", Picture: entities.PictureImage,
		Description: "Ambient sky for the current world date",
		Addon:       "calendar", Contexts: []string{"template", "dashboard"}, Singleton: true,
	}, func(rc entities.BlockRenderContext) templ.Component {
		return renderBoundBlock(calendar.WidgetTypeWorldstate, rc, "")
	})

	// skybox — the ambient sky-only block: no hourglass, no per-entity
	// binding (always the campaign's default calendar). Campaign-level, like
	// entity_worldstate, so it works on both the entity page and the
	// campaign dashboard.
	blockRegistry.Register(entities.BlockMeta{
		Type: "skybox", Label: "Sky", Icon: "fa-cloud-sun", Picture: entities.PictureImage,
		Description: "Ambient sky only — moons, stars, weather + celestial events for the current world date",
		Addon:       "calendar", Contexts: []string{"template", "dashboard"}, Singleton: true,
	}, func(rc entities.BlockRenderContext) templ.Component {
		return renderSkyboxBlock(context.Background(), calendarService, rc)
	})

	// page_timeline — the page's dated events on the campaign calendar, the
	// lean line from the first to today (or the subject's death). The calendar service filters every
	// event for the viewer, so a player's line holds only what their
	// calendar shows. show_dm "hide" leaves Director-only events off for
	// everyone.
	blockRegistry.Register(entities.BlockMeta{
		Type: "page_timeline", Label: "Page events", Icon: "fa-timeline", Picture: entities.PictureTimeline,
		Description: "A line of this page's own dated events on the campaign calendar, up to today",
		Addon:       "calendar", Contexts: []string{"template"}, Singleton: true,
		ConfigFields: []entities.ConfigFieldMeta{
			{Key: "show_dm", Label: "Director-only events", Type: "select", Default: "show",
				Options: []entities.Option{{Label: "Show to the Director", Value: "show"}, {Label: "Hide", Value: "hide"}}},
		},
	}, func(rc entities.BlockRenderContext) templ.Component {
		return renderPageTimelineBlock(context.Background(), calendarService, &pageTimelineLinker{timelines: timelineSvc, addons: addonService}, rc)
	})

	// Quest board and Notice boards: cork-board blocks for quest pages and
	// place pages. Always available (no addon); the widgets fetch their own
	// data, so these only emit the mount point.
	blockRegistry.Register(entities.BlockMeta{
		Type: "quest_board", Label: "Quest board", Icon: "fa-scroll", Picture: entities.PictureCard,
		Description: "Cork board with the quest's notice, a map scrap and a reward tag, plus a ledger players never see",
		Contexts:    []string{"template"}, Singleton: true,
	}, func(rc entities.BlockRenderContext) templ.Component {
		if rc.CC == nil || rc.Entity == nil {
			return templ.NopComponent
		}
		return quests.QuestBoardMount(rc.CC.Campaign.ID, rc.Entity.ID, rc.CSRFToken, rc.CC.CanControlWorldState())
	})
	blockRegistry.Register(entities.BlockMeta{
		Type: "notice_boards", Label: "Notice boards", Icon: "fa-thumbtack", Picture: entities.PictureGrid,
		Description: "Boards players can cycle through, with quest notices, notes, pinned pages and maps",
		Contexts:    []string{"template", "category"}, Singleton: true,
	}, func(rc entities.BlockRenderContext) templ.Component {
		if rc.CC == nil || rc.Entity == nil {
			return templ.NopComponent
		}
		return quests.NoticeBoardsMount(rc.CC.Campaign.ID, rc.Entity.ID, rc.CSRFToken, rc.CC.CanControlWorldState(), int(rc.CC.MemberRole))
	})
	// The same block on a category dashboard: its boards belong to the
	// category, not to a page.
	// The Shops street on the shop category's landing page, and as a block a
	// GM can place on any category home.
	entities.RegisterCategoryBlock("shop_street", func(cc *campaigns.CampaignContext, et *entities.EntityType) templ.Component {
		return armory.ShopStreetMount(cc.Campaign.ID, cc.MemberRole >= campaigns.RoleOwner, int(cc.MemberRole))
	})
	entities.RegisterCategoryLead("shop", "shop_street")
	entities.RegisterCategoryBlock("notice_boards", func(cc *campaigns.CampaignContext, et *entities.EntityType) templ.Component {
		return quests.CategoryBoardsMount(cc.Campaign.ID, et.ID, cc.CanControlWorldState(), int(cc.MemberRole))
	})

	registerPageTextBlocks(blockRegistry)
	registerEncountersBlock(blockRegistry)
	familyTree := entities.NewFamilyTreeService(
		&familyLinksAdapter{svc: relService}, entities.NewPageCards(a.DB), entityService)
	registerFamilyTreeBlock(blockRegistry, familyTree)
	entityHandler.SetFamilyEdit(entities.NewFamilyEditService(
		newFamilyWriterAdapter(relService), entityService, entityService, familyTree))

	// Timeline plugin blocks (requires "timeline" addon).
	blockRegistry.Register(entities.BlockMeta{
		Type: "timeline", Label: "Campaign timeline", Icon: "fa-timeline", Picture: entities.PictureTimeline,
		Description: "One of the campaign's timelines, or a list of them", Addon: "timeline",
		Contexts: []string{"template"},
	}, func(rc entities.BlockRenderContext) templ.Component {
		// Unbound (no default) renders BlockTimeline's campaign preview list;
		// bound renders that timeline instead.
		return renderBoundBlock(timeline.WidgetTypeTimeline, rc, "")
	})

	// Maps plugin blocks (requires "maps" addon).
	//
	// map_editor — per-entity Map block. The map is resolved from a widget
	// binding, else the legacy entities.map_id (NOT block config), so the
	// choice lives on the entity itself, not a shared entity-type layout.
	// Template context only. Three render branches: a resolved map → framed
	// preview that unfolds into the live viewer on click (Scribe+ can change
	// it); none + Scribe+ → create-or-pick prompt; none + Player → friendly
	// empty state.
	blockRegistry.Register(entities.BlockMeta{
		Type: "map_editor", Label: "Map", Icon: "fa-map-location-dot", Picture: entities.PictureMap,
		Description: "Framed map preview that opens the full map",
		Addon:       "maps", Contexts: []string{"template"},
		// No ConfigFields — the source of truth is entity.MapID. The
		// picker is rendered by the block itself, not the layout editor.
		// Singleton: only one map_editor per layout — every instance would
		// resolve to the same entity-bound map, and the live viewer it opens
		// binds fixed DOM IDs. See BlockMeta.Singleton docstring.
		Singleton: true,
	}, func(rc entities.BlockRenderContext) templ.Component {
		// Resolve + render via maps.mapWidgetType.RenderBlock. A
		// widget_bindings row (widget_type="map") wins; an unbound entity
		// with a legacy entity.map_id falls back to rendering that map.
		legacyID := ""
		if rc.Entity != nil && rc.Entity.MapID != nil {
			legacyID = *rc.Entity.MapID
		}
		return renderBoundBlock(maps.WidgetTypeMap, rc, legacyID)
	})

	registerWhereItIsBlock(blockRegistry, mapsService)
	registerLastSeenBlock(blockRegistry, sightingService)
	entityHandler.SetTieSource(&pageTiesAdapter{
		addons: addonService, pages: entityService, rels: relHandler, maps: mapsService,
		sightings: sightingService, nights: sessionsService, answers: sessions.NewLogbookReader(a.DB),
	})
	registerFitsInBlock(blockRegistry, entityHandler)

	// NPC gallery block — embeds a compact NPC grid on entity pages/dashboards.
	blockRegistry.Register(entities.BlockMeta{
		Type: "npc_gallery", Label: "NPC gallery", Icon: "fa-users", Picture: entities.PictureGrid,
		Description: "Grid of revealed NPCs", Addon: "npcs",
		Contexts: []string{"template"},
	}, npcGalleryBlock(npcHandler.GalleryBlock))

	// Armory preview block — embeds a compact item grid on entity pages/dashboards.
	blockRegistry.Register(entities.BlockMeta{
		Type: "armory_preview", Label: "Armory preview", Icon: "fa-shield-halved", Picture: entities.PictureGrid,
		Description: "Grid of campaign items", Addon: "armory",
		Contexts: []string{"template"},
	}, armoryPreviewBlock(armoryHandler.GalleryBlock))

	// Entity manager block — sortable, filterable entity list with visibility controls.
	blockRegistry.Register(entities.BlockMeta{
		Type: "entity_manager", Label: "Page manager", Icon: "fa-list-check", Picture: entities.PictureTable,
		Description: "Sortable, filterable page list with visibility controls",
		Contexts:    []string{"template"},
	}, func(bctx entities.BlockRenderContext) templ.Component {
		typeID := entities.BlockConfigInt(bctx.Block.Config, "entity_type_id", 0)
		return entities.BlockEntityManager(bctx.CC, typeID, bctx.CSRFToken)
	})

	// Set the registry on the entity service (validation) and as the global (rendering).
	// The addon checker lets Render() skip blocks whose addon is disabled.
	blockRegistry.SetAddonChecker(addonService)
	entityService.SetBlockRegistry(blockRegistry)
	entities.SetGlobalBlockRegistry(blockRegistry)
	// Dashboards check and draw tile sizes through the same registry.
	campaigns.SetTileSizeResolver(blockRegistry)
	entityHandler.SetBlockRegistry(blockRegistry)
	entityHandler.SetWidgetBlockLister(&widgetBlockListerAdapter{extHandler: extHandler})

	// Slug-keyed entity-show renderer registry. System packages register
	// character/monster/item renderers here at startup; an empty registry
	// is fine — lookupEntityShowRenderer returns nil for every slug and
	// show.templ falls through to the standard block dispatch. See
	// docs/system-package-rendering.md for the system-package contract.
	showRegistry := entities.NewEntityShowRendererRegistry()
	registerManifestRenderers(showRegistry)
	entities.SetGlobalEntityShowRendererRegistry(showRegistry)

	// One-time: place the page pieces that became blocks into existing
	// layouts, so no page loses anything (see page_extras.go). Best-effort;
	// a failure is retried on the next boot.
	// The lists come first: the page-extras pass reads them.
	// A failed seed skips the page-extras pass this boot: it would read empty
	// lists, place nothing for that campaign, and still mark itself done.
	var seedErr error
	if n, err := seedCharacterListsOnce(context.Background(), settingsRepo, campaignService, characterListService); err != nil {
		seedErr = err
		slog.Error("seeding character lists failed", slog.String("error", err.Error()))
	} else if n > 0 {
		slog.Info("checked character lists for existing campaigns", slog.Int("campaigns", n))
	}
	if seedErr != nil {
		slog.Warn("placing page extras deferred until character lists are seeded")
	} else if n, err := placePageExtrasOnce(context.Background(), settingsRepo, campaignService, addonService, entityService, characterListService); err != nil {
		slog.Error("placing page extras failed", slog.String("error", err.Error()))
	} else if n > 0 {
		slog.Info("placed page extras into layouts", slog.Int("layouts", n))
	}
	if n, err := placeCreaturePanelsOnce(context.Background(), settingsRepo, campaignService, entityService); err != nil {
		slog.Error("placing creature panels failed", slog.String("error", err.Error()))
	} else if n > 0 {
		slog.Info("placed game-system panels on creature types", slog.Int("layouts", n))
	}
	if n, err := placeCreaturePanelsOnNewCampaigns(context.Background(), settingsRepo, campaignService, entityService); err != nil {
		slog.Error("placing creature panels on newer campaigns failed", slog.String("error", err.Error()))
	} else if n > 0 {
		slog.Info("placed game-system panels on newer campaigns' creature types", slog.Int("layouts", n))
	}
	if n, err := repairSystemPanelsLayoutsOnce(context.Background(), settingsRepo, campaignService, entityService); err != nil {
		slog.Error("repairing system-panels-only layouts failed", slog.String("error", err.Error()))
	} else if n > 0 {
		slog.Info("restored the default layout on categories that held only game-system panels", slog.Int("layouts", n))
	}

	if n, err := repairPanelOnlyLayoutsOnce(context.Background(), settingsRepo, campaignService, entityService); err != nil {
		slog.Error("repairing panel-only layouts failed", slog.String("error", err.Error()))
	} else if n > 0 {
		slog.Info("restored the default page on panel-only layouts", slog.Int("layouts", n))
	}

	// One-time: existing campaigns move to the Material page look
	// (material_page_look.go). Only a failure to read the marker or list
	// campaigns runs it again on the next boot.
	if n, err := materialPageLookOnce(context.Background(), settingsRepo, campaignService); err != nil {
		slog.Error("moving campaigns to the Material page look failed", slog.String("error", err.Error()))
	} else if n > 0 {
		slog.Info("moved campaigns to the Material page look", slog.Int("campaigns", n))
	}

	// One-time: Notes became Journal plus Jot notes, so campaigns that had
	// Notes on keep both (see jot_notes_split.go). Retried on the next boot.
	if n, err := splitJotNotesOnce(context.Background(), settingsRepo, addonService); err != nil {
		slog.Error("splitting jot notes failed", slog.String("error", err.Error()))
	} else if n > 0 {
		slog.Info("turned jot notes on where the journal was on", slog.Int("campaigns", n))
	}

	// One-time: Scribes now see what players see, so owners are told which
	// of their Scribes that changes.
	if n, err := noteScribeAccessOnce(context.Background(), settingsRepo, campaignService, sessionsService); err != nil {
		slog.Error("sending the scribe access note failed", slog.String("error", err.Error()))
	} else if n > 0 {
		slog.Info("told owners their scribes now see what players see", slog.Int("campaigns", n))
	}

	campaignHandler.SetAuditLogger(&campaignAuditAdapter{svc: auditService})
	campaignHandler.SetAddonLister(&addonListerAdapter{svc: addonService})
	campaignHandler.SetSheetChecker(campaignSheetChecker{addons: addonService})
	campaignHandler.SetSystemAddonEnabler(addonService)
	campaignHandler.SetMediaUploader(&backdropUploaderAdapter{svc: mediaService})
	campaignHandler.SetSMTPChecker(smtpService)
	campaignHandler.SetTestMailer(smtpService)
	campaignHandler.SetSystemLister(&systemListerAdapter{})
	campaignHandler.SetPiecePlaceable(func(block string) bool {
		return blockRegistry.IsValidForContext(block, "template")
	})
	tagHandler.SetAuditService(auditService)

	// --- AI Workspace ---
	// Owns the AI Export feature, the Prompt builder, and the AI Import
	// surface. The renderer Service depends on narrow per-plugin listers,
	// which every plugin Service already implements. Owner-gated routes
	// mount on a /campaigns/:id group that already enforces auth + campaign
	// membership, mirroring foundry_vtt's RegisterOwnerRoutes pattern.
	//
	aiWorkspaceRenderer := aiexport.NewService(
		entityService,
		noteSvc,
		&aiExportCalendarListerAdapter{svc: calendarService},
		sessionsService,
		timelineSvc,
		relService,
		tagService,
	)
	aiWorkspaceRenderer.Pages = entityService
	aiWorkspaceHandler := ai_workspace.NewHandler(aiWorkspaceRenderer)
	aiWorkspaceHandler.SetAuditLogger(&aiWorkspaceAuditAdapter{svc: auditService})

	// Prompt builder reuses the aiexport renderer as the content Exporter
	// so the prompt's "Existing world context" section inherits
	// SEC-6-AMENDED egress sanitization + the privacy modes.
	aiWorkspacePrompt := prompt.NewService(
		entityService,
		tagService,
		aiWorkspaceRenderer,
	)
	if pageLayoutService != nil {
		aiWorkspacePrompt.Layouts = pageLayoutService
	}
	aiWorkspaceHandler.SetPromptBuilder(aiWorkspacePrompt)

	// The importer finds pages by name through aiPageNames. SEC-6-AMENDED
	// ingress sanitization is enforced by the AST pin in
	// internal/plugins/ai_workspace/importer/committer_sanitize_test.go.
	aiWorkspaceHandler.SetImportLookup(aiPageNames{entityService})
	aiWorkspaceCommitter := importer.NewCommitter(aiPageNames{entityService})
	// Pages by era go through the calendar plugin's version service, never
	// its repository.
	aiEraVersions := calendar.NewEraVersionService(calendar.NewEraVersionRepository(a.DB), calendarService)
	aiWorkspaceCommitter.SetEraWriter(aiImportEraAdapter{versions: aiEraVersions})
	aiWorkspaceCommitter.SetTagWriter(tagService)
	aiWorkspaceCommitter.SetFolders(folderService)
	if pageLayoutService != nil {
		aiWorkspaceCommitter.SetLayouts(pageLayoutService)
	}
	aiWorkspaceHandler.SetImportFolders(folderService)
	aiWorkspaceHandler.SetImportEras(aiImportEraAdapter{versions: aiEraVersions})
	aiWorkspaceRenderer.EraVersions = aiExportEraAdapter{versions: aiEraVersions}
	aiWorkspaceRenderer.Folders = aiFolderNames{folders: folderService}
	aiWorkspaceHandler.SetImportCommitter(aiWorkspaceCommitter)
	aiWorkspaceHandler.SetPageUndo(aiPageUndo{pages: entityService, safety: pageSafetyService})
	// Which parts of a split AI answer were applied; left out when its table
	// did not migrate, so labels are still read but earlier pastes unknown.
	// So are the owner's switches for which shared notes the AI may change;
	// without them it changes only the owner's own.
	var aiNoteAccessAPI records.NoteAccessAPI
	if a.PluginHealth == nil || a.PluginHealth.IsHealthy(ai_workspace.MemorySchemaSlug) {
		aiWorkspaceHandler.SetImportMemory(ai_workspace.NewImportMemoryRepository(a.DB))
		noteAccess := ai_workspace.NewNoteAccessRepository(a.DB)
		aiWorkspaceHandler.SetNoteAccess(noteAccess)
		aiNoteAccessAPI = aiNoteAccess{store: noteAccess, campaigns: campaignService}
	}

	// Connecting an AI app straight to a campaign (lookups and requests for
	// changes over the Model Context Protocol), left out when its tables did
	// not migrate. The
	// endpoint checks its own key and never reads a session cookie.
	var aiConnectorEndpoint *connector.Endpoint
	// The connector's request queue, for the AI's `waiting` lookup; nil
	// without the connector.
	var aiAsks aiAskLister
	// Pictures a token block may name by id, with where an AI brought them
	// from; nil without the connector, so tokens use the page's picture.
	var aiTokenPics records.TokenPictureAPI
	if a.PluginHealth == nil || a.PluginHealth.IsHealthy(connector.SchemaSlug) {
		aiConnectorSvc := connector.NewService(connector.NewRepository(a.DB), aiConnectorOwners{campaigns: campaignService})
		aiWorkspaceHandler.SetConnector(aiConnectorSvc, a.Config.BaseURL)
		campaignHandler.RegisterDeskProvider(ai_workspace.NewDeskProvider(aiConnectorSvc))
		aiConnectorSvc.SetCheck(aiWorkspaceHandler.ConnectorCheckDid)
		// What an applied request changed is kept for 30 days so the owner can
		// undo it from Your AI; the purge removes it once the time is up.
		aiConnectorSvc.SetUndo(connector.NewUndoRepository(a.DB))
		go aiConnectorSvc.StartBeforePurger(a.ShutdownCtx)
		aiConnectorSvc.SetNotes(aiWorkspaceHandler.ConnectorNotes)
		aiWorkspaceHandler.SetZone(func(ctx context.Context, userID string) *time.Location {
			u, err := authService.GetUser(ctx, userID)
			if err != nil || u == nil || u.Timezone == nil {
				return nil
			}
			return timeutil.LoadLocation(*u.Timezone)
		})
		aiAsks = aiConnectorSvc
		aiKeys.svc = aiConnectorSvc
		// Players' AI is for players with an account: a key a guest made
		// before that rule held is ended here, at every start.
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if n, err := aiConnectorSvc.EndGuestKeys(ctx); err != nil {
				slog.Error("ending guests' AI keys failed", slog.Any("error", err))
			} else if n > 0 {
				slog.Info("ended guests' AI keys", slog.Int64("count", n))
			}
		}()
		// A key ends whenever its maker's sign-ins do (password reset or
		// change, force sign-out), in every campaign.
		auth.OnSessionsRevoked(authService, func(ctx context.Context, userID string) {
			if err := aiConnectorSvc.EndAllKeysMadeBy(ctx, userID); err != nil {
				slog.Error("ending AI keys failed", slog.String("user_id", userID), slog.Any("error", err))
			}
		})
		// The watch: the server's and each campaign's AI switches, and
		// warnings about keys used in a way that looks wrong, shown to the
		// owner and on Site admin ▸ API & access ▸ AI apps.
		aiConnectorSvc.SetWatch(connector.NewWatchRepository(a.DB))
		aiAdminHandler := ai_workspace.NewAdminAIHandler(aiConnectorSvc)
		aiAdminHandler.SetActivityRecorder(adminActivity)
		aiAdminHandler.SetZone(func(c *echo.Context) *time.Location {
			u, err := authService.GetUser(c.Request().Context(), auth.GetUserID(c))
			if err != nil || u == nil || u.Timezone == nil {
				return nil
			}
			return timeutil.LoadLocation(*u.Timezone)
		})
		ai_workspace.RegisterAdminRoutes(adminGroup, aiAdminHandler, auth.RequireReauth(authService))
		aiConnectorEndpoint = connector.NewEndpoint(aiConnectorSvc, a.Config.BaseURL)
		aiConnectorEndpoint.SetInstructions(aiWorkspaceHandler.ConnectorInstructions)
		aiConnectorEndpoint.SetPictures(aiPicturesAdapter{svc: mediaService})
		// Pictures an AI brings by link or drop link, kept as the campaign's
		// own and put in the Trash when no token ends up using them.
		broughtStore := connector.NewBroughtStore(a.DB)
		bringer := connector.NewBringer(aiBroughtKeeper{svc: mediaService, uses: media.NewFileUses(a.DB)}, broughtStore)
		aiConnectorEndpoint.SetBringer(bringer, aiPictureLibrary{svc: mediaService})
		aiTokenPics = aiTokenPictures{svc: mediaService, brought: broughtStore}
		go bringer.StartSweeper(a.ShutdownCtx)
		connector.RegisterRoutes(e, aiConnectorEndpoint)
	}

	aiWorkspaceCampaignAuthed := e.Group("/campaigns/:id",
		auth.RequireAuth(authService),
		campaigns.RequireCampaignAccess(campaignService),
	)
	ai_workspace.RegisterOwnerRoutes(aiWorkspaceCampaignAuthed, aiWorkspaceHandler,
		campaigns.RequireRole(campaigns.RoleOwner))
	ai_workspace.RegisterPlayerRoutes(aiWorkspaceCampaignAuthed, aiWorkspaceHandler,
		campaigns.RequireRole(campaigns.RolePlayer))

	// --- Import from Obsidian or Markdown (Settings > Import) ---
	// Pages, pictures and page files are reached through the narrow adapters in
	// vault_import_adapters.go, so the import follows the same rules as a page
	// typed in the editor and never sees another plugin's repository.
	vaultImportService := vault_import.NewService(vault_import.Deps{
		Pages:     vaultPagesAdapter{svc: entityService},
		Pictures:  vaultPicturesAdapter{svc: mediaService},
		Files:     vaultFilesAdapter{svc: pageFileService},
		ToJSON:    vaultEditorJSON,
		Audit:     &aiWorkspaceAuditAdapter{svc: auditService},
		Lifecycle: a.ShutdownCtx,
	})
	vaultImportHandler := vault_import.NewHandler(vaultImportService)
	vault_import.RegisterRoutes(e, vaultImportHandler, authService, campaignService)
	campaignHandler.RegisterSettingsTab(vaultImportHandler.SettingsTabFactory())

	// --- Campaign Export/Import ---
	exportSvc := campaigns.NewExportImportService(campaignService)
	exportSvc.SetEntityExporter(&entityExportAdapter{entitySvc: entityService, tagSvc: tagService, relationSvc: relService, placeSvc: placeService, layouts: pageLayoutService, fieldSwitch: fieldSwitchService})
	exportSvc.SetCalendarExporter(&calendarExportAdapter{svc: calendarService, versions: eraVersionService})
	exportSvc.SetTimelineExporter(&timelineExportAdapter{svc: timelineSvc})
	exportSvc.SetSessionExporter(&sessionExportAdapter{svc: sessionsService, pictures: nightPictures, presence: nightPresence})
	exportSvc.SetMapExporter(&mapExportAdapter{mapSvc: mapsService, drawingSvc: drawingService, hexSvc: hexService})
	exportSvc.SetNoteExporter(&noteExportAdapter{svc: noteSvc})
	exportSvc.SetAddonExporter(&addonExportAdapter{svc: addonService})
	exportSvc.SetMediaExporter(&mediaExportAdapter{svc: mediaService})
	exportSvc.SetMediaBundler(&mediaBundleAdapter{svc: mediaService})
	exportSvc.SetEntityImporter(&entityImportAdapter{entitySvc: entityService, tagSvc: tagService, relationSvc: relService, placeSvc: placeService, layouts: pageLayoutService, fieldSwitch: fieldSwitchService})
	exportSvc.SetCalendarImporter(&calendarImportAdapter{svc: calendarService, versions: eraVersionService, users: authService})
	exportSvc.SetTimelineImporter(&timelineImportAdapter{svc: timelineSvc, users: authService})
	exportSvc.SetSessionImporter(&sessionImportAdapter{svc: sessionsService, pictures: nightPictures, presence: nightPresence})
	exportSvc.SetMapImporter(&mapImportAdapter{mapSvc: mapsService, drawingSvc: drawingService, hexSvc: hexService, users: authService})
	exportSvc.SetNoteImporter(&noteImportAdapter{svc: noteSvc})
	exportSvc.SetAddonImporter(&addonImportAdapter{svc: addonService})
	exportSvc.SetGroupExporter(&groupExportAdapter{svc: groupService})
	exportSvc.SetGroupImporter(&groupImportAdapter{svc: groupService})
	exportSvc.SetPostExporter(&postExportAdapter{postSvc: postService, entitySvc: entityService})
	exportSvc.SetPostImporter(&postImportAdapter{svc: postService})
	exportSvc.SetMediaImporter(&mediaImportAdapter{svc: mediaService})
	exportHandler := campaigns.NewExportHandler(exportSvc)
	campaigns.RegisterExportRoutes(e, exportHandler, campaignService, authService)

	// --- Content Extension Applier ---
	// Wire the content applier now that entity and tag services are available.
	// The applier creates campaign content (entity types, tags, etc.) when an
	// extension is enabled, with provenance tracking for clean removal.
	extApplier := extensions.NewContentApplier(
		a.Config.ExtensionsPath,
		extRepo,
		extensions.NewEntityTypeAdapter(extensionPackPages{svc: entityService}.createCategory),
		extensions.NewTagAdapter(func(ctx context.Context, campaignID string, name, color string, dmOnly bool) (int, error) {
			t, err := tagService.Create(ctx, campaignID, name, color, dmOnly)
			if err != nil {
				return 0, err
			}
			return t.ID, nil
		}),
	)
	extApplier.SetPackEntityCreator(extensionPackPages{svc: entityService})
	extService.SetApplier(extApplier)

	// --- WASM Runtime (Layer 3 Logic Extensions) ---
	// Wire the WASM plugin manager with the host functions a sandboxed plugin
	// may call: entity and tag reads, a key-value store, and the writes wired
	// further down.
	// Every host call acts for the member who made the call: a page they cannot
	// see reads as missing and a write needs their own edit right. A hook the
	// server fires has no member and keeps full authority (see wasmViewer).
	wasmEntityInCampaign := func(ctx context.Context, campaignID, entityID string) (*entities.Entity, error) {
		return entityForCaller(ctx, entityService, campaignID, entityID, false)
	}
	wasmEntityEditable := func(ctx context.Context, campaignID, entityID string) (*entities.Entity, error) {
		return entityForCaller(ctx, entityService, campaignID, entityID, true)
	}
	wasmEntityReader := extensions.NewWASMEntityAdapter(
		// get_entity: returns entity JSON by ID.
		func(ctx context.Context, campaignID, id string) (json.RawMessage, error) {
			ent, err := wasmEntityInCampaign(ctx, campaignID, id)
			if err != nil {
				return nil, err
			}
			if err := servePagesToCaller(ctx, entityService, campaignID, ent); err != nil {
				return nil, err
			}
			return json.Marshal(ent)
		},
		// search_entities: returns matching entities as JSON array.
		func(ctx context.Context, campaignID, query string, limit int) (json.RawMessage, error) {
			role, userID := wasmViewer(ctx)
			results, _, err := entityService.Search(ctx, campaignID, query, 0, role, userID, entities.ListOptions{Page: 1, PerPage: limit})
			if err != nil {
				return nil, err
			}
			pages := make([]*entities.Entity, len(results))
			for i := range results {
				pages[i] = &results[i]
			}
			if err := servePagesToCaller(ctx, entityService, campaignID, pages...); err != nil {
				return nil, err
			}
			return json.Marshal(results)
		},
		// list_entity_types: returns entity types as JSON array.
		func(ctx context.Context, campaignID string) (json.RawMessage, error) {
			types, err := entityService.GetEntityTypes(ctx, campaignID)
			if err != nil {
				return nil, err
			}
			role, _ := wasmViewer(ctx)
			return json.Marshal(entities.TypesForViewer(types, role))
		},
	)

	// Extensions cannot read the calendar. The adapter is wired and always
	// errors, so a WASM plugin calling get_calendar gets a reportable error
	// instead of a misleading null.
	errCalendarRebuilding := errors.New("calendar is being rebuilt (V5) and is unavailable to extensions")
	wasmCalendarReader := extensions.NewWASMCalendarAdapter(
		func(ctx context.Context, campaignID string) (json.RawMessage, error) {
			return nil, errCalendarRebuilding
		},
		func(ctx context.Context, campaignID string, limit int) (json.RawMessage, error) {
			return nil, errCalendarRebuilding
		},
	)

	wasmTagReader := extensions.NewWASMTagAdapter(
		// list_tags: returns all campaign tags as JSON.
		func(ctx context.Context, campaignID string) (json.RawMessage, error) {
			tags, err := tagService.ListByCampaign(ctx, campaignID, wasmSeesDirectorContent(ctx))
			if err != nil {
				return nil, err
			}
			return json.Marshal(tags)
		},
	)

	wasmKVStore := extensions.NewKVStore(extRepo)
	wasmHostEnv := extensions.NewHostEnvironment(wasmEntityReader, wasmCalendarReader, wasmTagReader, wasmKVStore)

	// Wire write adapters for WASM host functions.
	wasmHostEnv.SetEntityWriter(extensions.NewWASMEntityWriteAdapter(
		// update_entity_fields: unmarshal JSON fields and delegate to entity service.
		func(ctx context.Context, campaignID, entityID string, fieldsData json.RawMessage) error {
			ent, err := wasmEntityEditable(ctx, campaignID, entityID)
			if err != nil {
				return err
			}
			var fields map[string]any
			if err := json.Unmarshal(fieldsData, &fields); err != nil {
				return fmt.Errorf("invalid fields JSON: %w", err)
			}
			if fields, err = keepFieldsHiddenFromCaller(ctx, entityService, ent, fields); err != nil {
				return err
			}
			ctx = changesource.With(ctx, changesource.Source{Kind: changesource.KindExtension})
			return entityService.UpdateFields(ctx, entityID, fields)
		},
	))

	// Extensions cannot write calendar events either: create_event always
	// errors.
	wasmHostEnv.SetCalendarWriter(extensions.NewWASMCalendarWriteAdapter(
		func(ctx context.Context, campaignID string, input json.RawMessage) (json.RawMessage, error) {
			return nil, errCalendarRebuilding
		},
	))

	wasmHostEnv.SetTagWriter(extensions.NewWASMTagWriteAdapter(
		// set_entity_tags: unmarshal tag IDs and delegate to tag service.
		func(ctx context.Context, entityID, campaignID string, tagIDsJSON json.RawMessage) error {
			var tagIDs []int
			if err := json.Unmarshal(tagIDsJSON, &tagIDs); err != nil {
				return fmt.Errorf("invalid tag_ids JSON: %w", err)
			}
			if _, err := wasmEntityEditable(ctx, campaignID, entityID); err != nil {
				return err
			}
			ctx = changesource.With(ctx, changesource.Source{Kind: changesource.KindExtension})
			return tagService.SetEntityTagsVisible(ctx, entityID, campaignID, tagIDs, wasmSeesDirectorContent(ctx))
		},
		// get_entity_tags: return tags as JSON (DM-only ones only for a Director).
		func(ctx context.Context, campaignID, entityID string) (json.RawMessage, error) {
			if _, err := wasmEntityInCampaign(ctx, campaignID, entityID); err != nil {
				return nil, err
			}
			entityTags, err := tagService.GetEntityTags(ctx, entityID, wasmSeesDirectorContent(ctx))
			if err != nil {
				return nil, err
			}
			return json.Marshal(entityTags)
		},
	))

	wasmHostEnv.SetRelationWriter(extensions.NewWASMRelationWriteAdapter(
		// create_relation: unmarshal relation input and delegate to relation service.
		func(ctx context.Context, campaignID string, input json.RawMessage) (json.RawMessage, error) {
			req, err := relationForCaller(ctx, entityService, campaignID, input)
			if err != nil {
				return nil, err
			}
			rel, err := relService.Create(ctx, campaignID, req.SourceEntityID, req.TargetEntityID,
				req.RelationType, req.ReverseRelationType, req.CreatedBy, req.Metadata, req.DmOnly)
			if err != nil {
				return nil, err
			}
			return json.Marshal(rel)
		},
	))

	wasmPluginMgr := extensions.NewPluginManager(a.Config.ExtensionsPath, wasmHostEnv)
	wasmHostEnv.SetPluginManager(wasmPluginMgr)
	wasmHostEnv.SetCampaignExtensions(extService)
	wasmHookDispatcher := extensions.NewHookDispatcher(wasmPluginMgr, extService)
	wasmHandler := extensions.NewWASMHandler(wasmPluginMgr, wasmHookDispatcher, extService)
	wasmHandler.SetActivityRecorder(adminActivity)
	extensions.RegisterWASMAdminRoutes(adminGroup, wasmHandler)
	extensions.RegisterWASMCampaignRoutes(e, wasmHandler, campaignService, authService)

	// Wire WASM loader into the content applier so enabling an extension
	// with WASM plugins automatically loads them into the plugin manager.
	extApplier.SetWASMLoader(wasmPluginMgr)

	// Plugins live only in memory: load the enabled ones again after a
	// restart, in the background so a slow compile does not hold up startup.
	go func() {
		if n := extService.LoadEnabledPlugins(a.ShutdownCtx, wasmPluginMgr); n > 0 {
			slog.Info("loaded WASM plugins", slog.Int("count", n))
		}
	}()

	// Store references for graceful shutdown and auto-loading.
	a.WASMPluginManager = wasmPluginMgr
	a.WASMHookDispatcher = wasmHookDispatcher

	// Wire campaign deletion cleanup: media files and WASM hooks.
	campaignService.SetMediaCleaner(mediaService)
	campaignService.SetHookDispatcher(wasmHookDispatcher)
	entityService.SetHookDispatcher(wasmEntityHooks{d: wasmHookDispatcher})
	tagService.SetHookDispatcher(decksTagHooks{next: wasmTagHooks{d: wasmHookDispatcher}, poke: decksWatch.Poke})

	// --- Game Systems ---
	// System reference pages and tooltip API, gated by per-campaign addon checks.
	// Custom system manager stores per-campaign uploads under media/systems/.
	campaignSystemMgr := systems.NewCampaignSystemManager(filepath.Join(a.Config.Upload.MediaPath, "systems"))
	// A purged campaign's custom system would otherwise stay on disk and be
	// loaded at every boot.
	campaigns.OnCampaignDeleted(campaignService, func(_ context.Context, campaignID string) {
		if err := campaignSystemMgr.Uninstall(campaignID); err != nil {
			slog.Warn("failed to remove a purged campaign's custom system",
				slog.String("campaign_id", campaignID), slog.Any("error", err))
		}
	})
	systemHandler := systems.NewSystemHandler()
	fieldSwitchOffers.setSystems(systemHandler)
	companionFollow.setSystems(systemHandler)
	systemHandler.SetCampaignSystems(campaignSystemMgr)
	systemHandler.SetAddonService(addonService)
	systemHandler.SetAddonLister(&addonListerAdapter{svc: addonService})
	systemHandler.SetBookEdits(systems.NewBookEditService(systems.NewBookEditRepository(a.DB)))
	systems.RegisterRoutes(e, systemHandler, addonService, authService, campaignService)
	systems.RegisterBuildAppRoutes(notesApp, systemHandler, addonService, mayBuild)
	syncAPIHandler.SetBuildPages(&buildPagesAdapter{pages: &encountersPageAdapter{svc: entityService, lists: characterListService, sys: systemHandler}})
	systems.RegisterHouseRulesRoute(e, systemHandler, authService, campaignService)
	// Fill the shelves: a Director's draft of a shop's stock, kept in one batch.
	shopStockSvc := armory.NewShopStockService(
		&armoryShopCheckerAdapter{svc: entityService},
		&shopGoodPagesAdapter{svc: entityService},
		&shopStockWriterAdapter{svc: relService},
		&shopSellsAdapter{svc: relService},
		&armoryRelationFinderAdapter{svc: relService},
		armory.NewShopPriceRepository(a.DB),
		armorySvc,
		&armoryItemTypeFinderAdapter{svc: entityService},
		&systemGoodsAdapter{sys: systemHandler},
		&stockTxAdapter{db: a.DB},
		armory.NewListingActivity(a.DB),
	)
	// A shop good's page follows its listings: hidden unless a public one
	// sells it, whoever adds or removes the listing.
	relService.SetListingObserver(shopGoodVisibilityObserver(entityService, relService))
	armory.RegisterShopStockRoutes(e, armory.NewShopStockHandler(shopStockSvc), campaignService, authService, addonService)
	// The campaign's own pick-list entries, merged into the pick lists below.
	// The manifest is the campaign's custom upload, else its chosen built-in.
	manifestFor := campaignManifest(func(ctx context.Context, campaignID string) *systems.SystemManifest {
		if m := campaignSystemMgr.GetManifest(campaignID); m != nil {
			return m
		}
		c, err := campaignService.GetByID(ctx, campaignID)
		if err != nil {
			return nil
		}
		if m := systems.Find(c.ParseSettings().SystemID); m != nil {
			return m
		}
		// A system turned on as an add-on, without the settings' system
		// choice, is still the campaign's system.
		for _, sys := range systems.AllSystems() {
			if on, err := addonService.IsEnabledForCampaign(ctx, campaignID, sys.Info().ID); err == nil && on {
				return systems.Find(sys.Info().ID)
			}
		}
		return nil
	})
	campaigns.GMTermFor = func(ctx context.Context, campaignID string) string {
		return manifestFor(ctx, campaignID).GMTerm()
	}
	// Pick lists (Ancestry, Kit, Race, Class…) for the character attributes
	// editor, narrowed for each player by the Directors' hero-choice rules.
	// Built ahead of the entries service, which tells the rules when an entry
	// is deleted.
	characterChoiceSvc := systems.NewCharacterChoiceService(addonService, campaignSystemMgr)
	systemEntryRepo := systems.NewSystemEntryRepository(a.DB)
	choiceRuleSvc := systems.NewChoiceRuleService(systems.NewChoiceRuleRepository(a.DB), systemEntryRepo,
		characterChoiceSvc, systems.EntryManifestResolver(manifestFor),
		systems.WithChoiceHeroes(choiceHeroesAdapter{entities: entityService, lists: characterListService, members: campaignService}))
	characterChoiceSvc.SetChoiceLimiter(choiceRuleSvc)
	heroRequestAPI.attach(choiceRuleSvc)
	// The owner's card borders for package entries are laid over every list.
	cardLookSvc := systems.NewCardLookService(systems.NewCardLookRepository(a.DB), characterChoiceSvc)
	characterChoiceSvc.SetChoiceLooks(cardLookSvc)
	// The Director team's pins lead every list, after the rules have narrowed it.
	choicePinSvc := systems.NewChoicePinService(systems.NewChoicePinRepository(a.DB), characterChoiceSvc)
	characterChoiceSvc.SetChoicePins(choicePinSvc)
	// Entry writes reach a connected Foundry world; the bus is set below,
	// once it exists.
	entryChanges := &entryChangePublisher{}
	systemEntrySvc := systems.NewSystemEntryService(systemEntryRepo, systems.EntryManifestResolver(manifestFor),
		systems.WithEntryChanges(entryChanges),
		systems.WithEntryCharacters(entryCharactersAdapter{entities: entityService, lists: characterListService}),
		systems.WithEntryRules(choiceRuleSvc),
		systems.WithEntryLooks(cardLookSvc),
		systems.WithStandardSystem(systems.StandardSystemFor(campaignSystemMgr, systems.EntryManifestResolver(manifestFor))),
		systems.WithEntryPeople(entryPeopleAdapter{entities: entityService, lists: characterListService}))
	campaignHandler.RegisterDeskProvider(systems.NewEntriesDeskProvider(systemEntrySvc, choiceRuleSvc))
	// A campaign's own entry takes the owner's border in its own properties.
	cardLookSvc.SetEntries(systemEntrySvc)
	campaignHandler.RegisterCustomizeSection(newHeroLooksSection(cardLookSvc))
	// AI Import's brief carries the system's notes on sheet fields, and the
	// categories the system's sheets live on get the fields they lack
	// (system_sheet_fields.go).
	aiWorkspacePrompt.Notes = aiFieldNotes{manifest: manifestFor, lists: characterListService, types: entityService, choices: characterChoiceSvc, linked: foundryLinked}
	if n, err := addSystemSheetFields(context.Background(), settingsRepo, campaignService, manifestFor, entityService, characterListService); err != nil {
		slog.Error("adding system sheet fields failed", slog.String("error", err.Error()))
	} else if n > 0 {
		slog.Info("added game-system sheet fields to existing categories", slog.Int("fields", n))
	}
	if n, err := bindCharacterPresetOnce(context.Background(), settingsRepo, campaignService, manifestFor, entityService); err != nil {
		slog.Error("binding the character preset failed", slog.String("error", err.Error()))
	} else if n > 0 {
		slog.Info("bound Characters to the game system's character preset", slog.Int("campaigns", n))
	}
	systems.RegisterSystemEntryChoices(systemEntrySvc)
	// What a reader sees of the rules (lists, pages, peeks, hover cards, search) draws on the same catalog.
	rulesPages := systems.NewRulesPages(systemEntrySvc, systems.EntryManifestResolver(manifestFor), entryPeopleAdapter{entities: entityService, lists: characterListService})
	systemHandler.SetRulesPages(rulesPages)
	systemHandler.SetRulePageLinks(rulePagesAdapter{entities: entityService})
	systemSearch.SetRulesPages(rulesPages)
	systemEntryHandler := systems.NewSystemEntryHandler(systemEntrySvc)
	systems.RegisterSystemEntryRoutes(e, systemEntryHandler, authService, campaignService)
	systems.RegisterSystemEntryBuildRoutes(notesApp, systemEntryHandler, mayBuild)
	// Foundry fills the items it makes for these entries from the player view.
	syncAPIHandler.SetSystemEntryLister(systemEntrySvc)
	characterChoiceHandler := systems.NewCharacterChoiceHandler(characterChoiceSvc)
	characterChoiceHandler.SetPins(choicePinSvc)
	systems.RegisterCharacterChoiceRoutes(e, characterChoiceHandler, authService, campaignService)
	systems.RegisterChoiceRuleRoutes(e, systems.NewChoiceRuleHandler(choiceRuleSvc), authService, campaignService)
	entityHandler.SetHeroPlanner(heroPlannerAdapter{choices: characterChoiceSvc})
	// AI Import's review warns about hero values the creator would refuse.
	aiWorkspaceHandler.SetHeroPicks(heroPickChecker{planner: heroPlannerAdapter{choices: characterChoiceSvc}})
	entityHandler.SetVisitorPlanner(heroPlannerAdapter{choices: characterChoiceSvc})
	entityHandler.SetHeroPictures(heroPicturesAdapter{manifest: manifestFor})
	entityHandler.SetHeroTerms(heroTermsAdapter{choices: characterChoiceSvc})
	// A player's Foundry edit is judged with the same plan the web door uses.
	syncAPIHandler.SetHeroPlanner(heroPlannerAdapter{choices: characterChoiceSvc})
	entityHandler.SetHeroRules(heroRulesAdapter{rules: choiceRuleSvc})
	// What a class gives a new hero comes from the level tables the Director's
	// screen reads, which is built further down.
	heroStart := &lazyHeroStart{}
	entityHandler.SetHeroStart(heroStart)
	// Practice heroes exist only while their own schema migrated; without it
	// the shelf is absent.
	if practiceRepo != nil {
		entityHandler.SetPracticeService(entities.NewPracticeService(practiceRepo, heroPlannerAdapter{choices: characterChoiceSvc}, entities.PracticeDeps{
			Pages: entityService, Types: characterListService, Members: campaignService,
			Releaser: &companionReleaser{inner: entityRepo.(entities.HeroReleaser), reconciler: companionReconcile},
			Start:    heroStart,
		}))
	}
	// A player's AI changes only that player's own character, through the
	// same claimed-owner checks and hero builder plan as the sheet editor.
	aiWorkspaceHandler.SetPlayerSheets(aiPlayerSheets{entities: entityService, planner: heroPlannerAdapter{choices: characterChoiceSvc}, heroChanges: heroChangeSvc,
		effectLooks: func(ctx context.Context, campaignID string) (*campaigns.EffectLooks, error) {
			c, err := campaignService.GetByID(ctx, campaignID)
			if err != nil {
				return nil, err
			}
			return c.ParseSettings().EffectLooks, nil
		},
		gmTerm: campaigns.GMTermFor})

	// Admin-only deployment-health diagnostic: read-only fingerprints of the
	// version + files each system loader is ACTUALLY serving, to catch the
	// "Packages says X but the old file renders" mismatch from the UI.
	adminGroup.GET("/extensions/health", systemHandler.ExtensionsHealthAPI)

	// Operator AI-diagnostics report (copy-paste to the AI assistant): the
	// served-reality systems table + a modular run-and-paste-back probe library.
	adminGroup.GET("/diagnostics", systemHandler.OperatorDiagnosticsAPI)

	// Wire system widgets into the Customizer's palette (deferred from
	// block registry setup because systemHandler is created after entityHandler).
	widgetLister := &widgetBlockListerAdapter{extHandler: extHandler, sysHandler: systemHandler}
	entityHandler.SetWidgetBlockLister(widgetLister)
	campaignSystemHandler := systems.NewCampaignSystemHandler(campaignSystemMgr)
	// Wire upload policy provider so campaign handler checks admin setting.
	campaignSystemHandler.SetUploadPolicy(func(ctx context.Context) string {
		if a.PluginHealth.IsHealthy("packages") {
			if settings, err := pkgService.GetSecuritySettings(ctx); err == nil {
				return settings.OwnerUploadPolicy
			}
		}
		return "auto_approve"
	})
	// Wire entity data providers for the system diagnostics page.
	campaignSystemHandler.SetEntityDeps(
		func(ctx context.Context, campaignID string) (map[int]int, error) {
			return entityService.CountByType(ctx, campaignID, 3, "") // role=3 (owner) to see all
		},
		func(ctx context.Context, campaignID string) ([]systems.DiagEntityType, error) {
			types, err := entityService.GetEntityTypes(ctx, campaignID)
			if err != nil {
				return nil, err
			}
			result := make([]systems.DiagEntityType, len(types))
			for i, t := range types {
				cat := ""
				if t.PresetCategory != nil {
					cat = *t.PresetCategory
				}
				result[i] = systems.DiagEntityType{
					ID: t.ID, Name: t.Name, Slug: t.Slug,
					PresetCategory: cat,
				}
			}
			return result, nil
		},
	)
	systems.RegisterCustomSystemRoutes(e, campaignSystemHandler, authService, campaignService)

	// Wire campaign system lister into sync API so custom systems appear
	// in /systems and /systems/:id/character-fields endpoints.
	syncAPIHandler.SetCampaignSystemLister(campaignSystemMgr)

	// Dashboard redirects to campaigns list for authenticated users.
	e.GET("/dashboard", func(c *echo.Context) error {
		return c.Redirect(http.StatusSeeOther, "/campaigns")
	}, auth.RequireAuth(authService))

	// widgetScripts is the on-sight widget manifest. It is filled after every
	// plugin has registered and its static files are mounted (the content
	// hashes need them), which is before the server takes a request.
	var widgetScripts map[string][]string

	// --- Layout Data Injector ---
	// Registers the callback that copies auth/campaign data from Echo's
	// context into Go's context.Context so Templ templates can read it.
	// This runs inside middleware.Render() before every template render.
	middleware.MediaSigner = func(c *echo.Context) (layouts.MediaURLFunc, layouts.MediaThumbFunc) {
		return mediaSignerFor(urlSigner, c)
	}
	middleware.LayoutInjector = func(c *echo.Context, ctx context.Context) context.Context {
		// Inject plugin-contributed body scripts (constant for process lifetime),
		// so plugins can register widget scripts without hardcoding paths in the
		// core base.templ layout.
		ctx = layouts.SetPluginBodyScripts(ctx, pluginBodyScripts)
		ctx = layouts.SetWidgetScripts(ctx, widgetScripts)
		ctx = layouts.SetIsPane(ctx, middleware.IsSameOriginFrame(c))

		// Site look (name, logo, tab icon, and for pages outside a campaign the
		// borrowed look). A failed read leaves the shipped look rather than
		// failing the page. A campaign page only gets the name and tab icon:
		// ApplySiteLook does nothing inside a campaign.
		if sl, err := settingsService.GetSiteLook(c.Request().Context()); err != nil {
			slog.Warn("reading the site look", slog.Any("error", err))
		} else {
			ctx = layouts.SetSiteLook(ctx, sl)
		}

		// User info from auth session.
		if session := auth.GetSession(c); session != nil {
			ctx = layouts.SetIsAuthenticated(ctx, true)
			ctx = layouts.SetUserID(ctx, session.UserID)
			ctx = layouts.SetUserName(ctx, session.Name)
			ctx = layouts.SetUserEmail(ctx, session.Email)
			ctx = layouts.SetUserAvatarPath(ctx, session.AvatarPath)
			ctx = layouts.SetIsAdmin(ctx, session.IsAdmin)
			ctx = layouts.SetIsGuest(ctx, session.GuestCampaignID != "")
			// The notice bar is drawn with a full page, so it never arrives
			// after the page and pushes it down. A boosted swap discards the
			// strip, so it is not worked out for one.
			if !middleware.IsHTMX(c) {
				ctx = layouts.SetCalloutSeed(ctx, func() (string, bool) { return sessionsHandler.CalloutHTML(c) })
			}

			// The person's own look. HTMX swaps never replace <html>, so only
			// full-page renders need it. A failed read leaves the default look
			// rather than failing the page.
			if !middleware.IsHTMX(c) {
				if vp, err := authService.GetViewPrefs(ctx, session.UserID); err == nil {
					// The saved time zone, so dates read in it (static/js/dates.js).
					// A failed read leaves the device's zone.
					var tz string
					if zones, zerr := authService.GetTimezonesByIDs(ctx, []string{session.UserID}); zerr == nil {
						tz = zones[session.UserID]
					}
					ctx = layouts.SetViewPrefs(ctx, &layouts.ViewPrefsData{Theme: vp.Theme, Motion: vp.Motion, TextSize: vp.TextSize, Contrast: vp.Contrast, Timezone: tz, BrushHidden: vp.BrushHidden, StoreHidden: vp.StoreHidden})
				} else {
					slog.Warn("reading view prefs", slog.String("user_id", session.UserID), slog.Any("error", err))
				}
			}

			// Inject degraded plugin count for admin sidebar badge.
			if session.IsAdmin {
				ctx = layouts.SetDegradedPluginCount(ctx, len(a.PluginHealth.DegradedPlugins()))
				// The admin's own pins, read for this admin only. A failed
				// read leaves the Pinned group out rather than failing the page.
				if pins, err := adminNavPinService.Pins(ctx, session.UserID); err == nil {
					ctx = layouts.SetAdminNavPins(ctx, pins)
				} else {
					slog.Warn("reading admin nav pins", slog.String("user_id", session.UserID), slog.Any("error", err))
				}
			}
		}

		// Campaign info from campaign middleware.
		if cc := campaigns.GetCampaignContext(c); cc != nil {
			ctx = layouts.SetCampaignID(ctx, cc.Campaign.ID)
			ctx = layouts.SetCampaignName(ctx, cc.Campaign.Name)
			rememberCampaign(c, cc)

			// Campaign visual customization from settings.
			campaignSettings := cc.Campaign.ParseSettings()
			if campaignSettings.AccentColor != "" {
				ctx = layouts.SetAccentColor(ctx, campaignSettings.AccentColor)
			}
			if campaignSettings.AccentSurface1 != "" {
				ctx = layouts.SetAccentSurface(ctx, 1, campaignSettings.AccentSurface1)
			}
			if campaignSettings.AccentSurface2 != "" {
				ctx = layouts.SetAccentSurface(ctx, 2, campaignSettings.AccentSurface2)
			}
			if campaignSettings.AccentAction != "" {
				ctx = layouts.SetAccentAction(ctx, campaignSettings.AccentAction)
			}
			if campaignSettings.AccentApp != "" {
				ctx = layouts.SetAccentApp(ctx, campaignSettings.AccentApp)
			}
			if campaignSettings.BrandName != "" {
				ctx = layouts.SetBrandName(ctx, campaignSettings.BrandName)
			}
			if campaignSettings.BrandLogo != "" {
				ctx = layouts.SetBrandLogo(ctx, campaignSettings.BrandLogo)
			}
			if campaignSettings.FontFamily != "" {
				ctx = layouts.SetFontFamily(ctx, campaignSettings.FontFamily)
			}
			if ap := campaignSettings.Appearance; ap != nil {
				ad := &layouts.AppearanceData{
					NavStyle: ap.EffectiveNavStyle(), NavStrength: ap.NavStrength, NavPageName: ap.NavPageName,
					PageTone: ap.PageTone, Contrast: ap.Contrast,
					BodyFont: ap.BodyFont, HeadingFont: ap.HeadingFont, TypeScale: ap.TypeScale,
					ButtonStyle: ap.ButtonStyle, IconAmount: ap.IconAmount, IconColour: ap.IconColour, Elevation: ap.Elevation, MotionSpeed: ap.MotionSpeed,
					ReduceMotion:  ap.ReduceMotion,
					HeaderHeight:  ap.HeaderHeight,
					SidebarColour: ap.SidebarColour, SidebarOwn: ap.SidebarOwn,
					SidebarCorner: ap.SidebarCorner, SidebarSubtitle: ap.SidebarSubtitle, SidebarBanner: ap.SidebarBanner,
					PeekGlow: ap.PeekGlow, PeekGlowColour: ap.PeekGlowColour,
					HoverCard: ap.HoverCard,

					SheetStyle:  ap.SheetStyle,
					CraftArt:    ap.CraftArt,
					PageLook:    ap.PageLook,
					StyleKit:    ap.StyleKit,
					Entrance:    ap.Entrance,
					MomentSheen: ap.MomentSheen, MomentCascade: ap.MomentCascade, MomentSpark: ap.MomentSpark,
					DmScreenKit:   ap.DmScreenKit,
					TimelinePopup: ap.TimelinePopup,
					BuilderLook:   ap.BuilderLook,
				}
				ctx = layouts.SetAppearance(ctx, ad)
			}
			// This viewer's own look picks, for the parts the owner let them
			// change. They are laid over a copy of the campaign's look for this
			// request only, so nobody else ever sees them; a pick the owner has
			// since narrowed away is skipped by the service, not deleted. The
			// picks only reach <html> attributes and the head's CSS, so an HTMX
			// fragment skips the read, as the view prefs above do.
			if sess := auth.GetSession(c); sess != nil && cc.IsMember && !middleware.IsHTMX(c) {
				ap := campaignSettings.Appearance
				sheets := campaignSheetChecker{addons: addonService}
				shown := campaigns.ShownLookParts(campaigns.PickableParts(ap, cc), func() bool {
					return sheets.CampaignHasSheet(c.Request().Context(), cc.Campaign.ID)
				})
				ctx = layouts.SetHasYourLook(ctx, len(shown) > 0)
				picks, err := campaignService.MemberLookPicks(c.Request().Context(), cc, sess.UserID)
				if err != nil {
					slog.Warn("reading member look picks", slog.String("campaign_id", cc.Campaign.ID), slog.Any("error", err))
				}
				if len(picks) > 0 {
					own := layouts.AppearanceData{}
					if base := layouts.GetAppearance(ctx); base != nil {
						own = *base
					}
					if v, ok := picks[campaigns.LookPartSheet]; ok {
						own.SheetStyle = v
					}
					if v, ok := picks[campaigns.LookPartPage]; ok {
						own.StyleKit = v
					}
					if v, ok := picks[campaigns.LookPartHover]; ok {
						own.HoverCard = v
					}
					if v, ok := picks[campaigns.LookPartDmScreen]; ok {
						own.DmScreenKit = v
					}
					ctx = layouts.SetAppearance(ctx, &own)
				}
			}
			if campaignSettings.TopbarStyle != nil {
				ctx = layouts.SetTopbarStyle(ctx, &layouts.TopbarStyleData{
					Mode:         campaignSettings.TopbarStyle.Mode,
					Color:        campaignSettings.TopbarStyle.Color,
					GradientFrom: campaignSettings.TopbarStyle.GradientFrom,
					GradientTo:   campaignSettings.TopbarStyle.GradientTo,
					GradientDir:  campaignSettings.TopbarStyle.GradientDir,
					ImagePath:    campaignSettings.TopbarStyle.ImagePath,
					Scrim:        campaignSettings.TopbarStyle.Scrim,
				})
			}
			if campaignSettings.TopbarContent != nil && campaignSettings.TopbarContent.Mode != "" && campaignSettings.TopbarContent.Mode != "none" {
				tc := &layouts.TopbarContentData{
					Mode:    campaignSettings.TopbarContent.Mode,
					Quote:   campaignSettings.TopbarContent.Quote,
					Widgets: campaignSettings.TopbarContent.Widgets,
				}
				for _, link := range campaignSettings.TopbarContent.Links {
					tc.Links = append(tc.Links, layouts.TopbarLinkData{
						Label: link.Label,
						URL:   link.URL,
						Icon:  link.Icon,
					})
				}
				ctx = layouts.SetTopbarContent(ctx, tc)
			}

			// "View as player" override: when the owner or a co-DM has the
			// toggle active, templates see RolePlayer and no DM grant. Access
			// control (route middleware) still uses the real CampaignContext.
			effectiveRole := int(cc.MemberRole)
			isOwner := cc.MemberRole >= campaigns.RoleOwner
			viewingAsPlayer := campaigns.ViewingAsPlayer(c, cc)
			ctx = layouts.SetIsOwner(ctx, isOwner)
			ctx = layouts.SetIsDmGranted(ctx, cc.IsDmGranted && !viewingAsPlayer)
			if viewingAsPlayer {
				effectiveRole = int(campaigns.RolePlayer)
				ctx = layouts.SetViewingAsPlayer(ctx, true)
			}
			// A guest preview arrives already downgraded to a visitor's context
			// (campaigns.AllowPublicCampaignAccess), so everything above and
			// below is built from the visitor's values. The preview is noted
			// only to draw its own chrome, and the site-admin flag, which the
			// session carries, is blanked so the shell is a visitor's too.
			if cc.InGuestPreview() {
				ctx = layouts.SetPreviewAs(ctx, cc.Preview)
				ctx = layouts.SetIsAdmin(ctx, false)
			} else if viewingAsPlayer {
				ctx = layouts.SetPreviewAs(ctx, campaigns.PreviewPlayer)
			}
			ctx = layouts.SetCampaignRole(ctx, effectiveRole)
			ctx = layouts.SetCampaignArchived(ctx, cc.Campaign.IsArchived())
			ctx = layouts.SetTableLimits(ctx, cc.IsMember && (a.PluginHealth == nil || a.PluginHealth.IsHealthy(tablelimits.PluginSlug)))
			ctx = layouts.SetVisitUntil(ctx, cc.VisitUntil)
			ctx = layouts.SetCampaignPublic(ctx, cc.Campaign.IsPublic)

			// Entity types, per-type counts and the enabled addons: what the
			// sidebar is built from. Use the request context (not the
			// enriched ctx) since service calls only need cancellation/
			// deadline, not layout data.
			reqCtx := c.Request().Context()
			var sidebarTypes []layouts.SidebarEntityType
			etypes, typesErr := entityService.GetEntityTypes(reqCtx, cc.Campaign.ID)
			// A member the owner gave DM access is on the DM team whatever
			// their membership role, so the DM-only Adventures category is
			// theirs to see; an owner viewing as a player is not.
			sidebarRole := effectiveRole
			if cc.IsDmGranted && !viewingAsPlayer && sidebarRole < int(campaigns.RoleOwner) {
				sidebarRole = int(campaigns.RoleOwner)
			}
			if typesErr == nil {
				etypes = entities.TypesForViewer(etypes, sidebarRole)
				sidebarTypes = sidebarTypesFrom(etypes)
				ctx = layouts.SetEntityTypes(ctx, sidebarTypes)
			}

			// Entity counts per type for sidebar badges (use effectiveRole so
			// "view as player" mode hides private entity counts).
			// Pass user ID for permission-aware entity counts.
			layoutUserID := ""
			if session := auth.GetSession(c); session != nil {
				layoutUserID = session.UserID
			}
			counts, countsErr := entityService.CountByType(reqCtx, cc.Campaign.ID, sidebarRole, layoutUserID)
			if countsErr == nil {
				// CountByType already rolls child entity_type counts up into
				// their parent under the sub-category-as-template model.
				ctx = layouts.SetEntityCounts(ctx, counts)
			}

			// Enabled addons for conditional widget rendering, and the game
			// system that backs the campaign's rulebook.
			enabledSlugs := make(map[string]bool)
			var enabledSystem layouts.EnabledSystem
			var addonIDs map[string]int
			if campaignAddons, err := addonService.ListForCampaign(reqCtx, cc.Campaign.ID); err == nil {
				enabledSlugs, enabledSystem = navAddonsFrom(campaignAddons)
				addonIDs = navAddonIDsFrom(campaignAddons)
				ctx = layouts.SetEnabledAddons(ctx, enabledSlugs)
				if enabledSystem.Slug != "" {
					ctx = layouts.SetEnabledSystem(ctx, enabledSystem)
					ctx = layouts.SetHasTalks(ctx, systemHasTalks(enabledSystem.Slug))
					if term := systems.Find(enabledSystem.Slug).GMTerm(); term != "" {
						ctx = layouts.SetGMTerm(ctx, term)
					}
				}
			}

			// The sidebar, cut down for this viewer. Rows hidden from
			// players reach only the owner, and not while they view as a
			// player (effectiveRole is Player then); so does the whole
			// arrangement the owner's editor starts from.
			if typesErr == nil {
				in := navInputsFor(cc, sidebarTypes, counts, enabledSlugs, enabledSystem)
				navOwner := effectiveRole >= int(campaigns.RoleOwner)
				// Calendar is left out for anyone who can see no calendar in
				// it; its page would only say there is none. The owner keeps
				// it, so they can set one up.
				if !navOwner && enabledSlugs[calendar.PluginSlug] &&
					(a.PluginHealth == nil || a.PluginHealth.IsHealthy(calendar.PluginSlug)) {
					cals, err := calendarService.ListCalendars(reqCtx, cc.Campaign.ID,
						permissions.RequestViewer(sidebarRole, layoutUserID))
					if err == nil && len(cals) == 0 {
						markEmptyApps(in.apps, map[string]bool{calendar.PluginSlug: true})
					} else if err != nil {
						slog.Warn("sidebar: listing calendars for the viewer", slog.String("campaign_id", cc.Campaign.ID), slog.Any("error", err))
					}
				}
				// A member who is not the owner has pins of their own; they
				// are read for this user only.
				// The owner's are only Manage tools, which sit outside the
				// layout, so they go to Pinned after ViewNav, not through it.
				var pins []string
				if cc.IsMember && layoutUserID != "" {
					if p, err := campaignService.NavPins(reqCtx, cc.Campaign.ID, layoutUserID); err == nil {
						pins = p
					} else {
						slog.Warn("reading member nav pins", slog.String("campaign_id", cc.Campaign.ID), slog.Any("error", err))
					}
				}
				viewerPins := pins
				if cc.MemberRole >= campaigns.RoleOwner {
					viewerPins = nil
				}
				viewer := campaigns.NavViewer{Owner: navOwner, Access: navAccessFor(cc), Pins: viewerPins}
				secs := campaigns.ViewNav(in.layout, in.apps, in.cats, viewer)
				if navOwner {
					secs = campaigns.AppendManagePins(secs, pins, "/campaigns/"+cc.Campaign.ID,
						enabledSlugs["media-gallery"], enabledSlugs["sync-api"])
				}
				ctx = layouts.SetNavSections(ctx, navSectionViews(secs))
				ctx = layouts.SetNavDrawer(ctx, buildNavDrawer(in, secs,
					campaigns.NavDrawerRows(in.layout, in.apps, viewer), navOwner, addonIDs))
				if navOwner {
					ctx = layouts.SetNavEdit(ctx, buildNavEdit(in))
				}
			}

			// An addon can be on while its plugin's schema is degraded, in
			// which case its routes were never registered (see the health
			// gate around calendar's RegisterRoutes above). The "Upcoming
			// Events" cards need both facts as one flag, and campaigns and
			// entities may not name the calendar plugin (T-B2), so it is
			// resolved here.
			calendarHealthy := a.PluginHealth == nil || a.PluginHealth.IsHealthy(calendar.PluginSlug)
			ctx = layouts.SetUpcomingEventsAvailable(ctx, enabledSlugs[calendar.PluginSlug] && calendarHealthy)
			ctx = layouts.SetHomeBlocksOff(ctx, homeBlocksOff(enabledSlugs, calendarHealthy,
				a.PluginHealth == nil || a.PluginHealth.IsHealthy(sessions.PluginSlug)))

			// The header's data-backed widgets (date, weather, moon, game
			// night) read today's world from the calendar and sessions. This
			// sits here because it needs the enabled addons resolved above;
			// a fragment swap never draws the bar, so it skips the reads.
			if tc := layouts.GetTopbarContent(ctx); tc != nil && !middleware.IsHTMX(c) {
				liveCtx, cancel := context.WithTimeout(reqCtx, headerLiveTimeout)
				tc.Live = buildTopbarLive(liveCtx, calendarService, sessionsService, headerLiveRequest{
					CampaignID: cc.Campaign.ID,
					Viewer:     permissions.RequestViewer(cc.VisibilityRole(), layoutUserID),
					Widgets:    tc.TopbarWidgets(),
					Calendar:   enabledSlugs[calendar.PluginSlug] && calendarHealthy,
					// Game nights are the table's own business: members only,
					// never a public-campaign visitor.
					Nights: cc.IsMember && enabledSlugs[calendar.PluginSlug],
					Now:    time.Now(),
				})
				cancel()
			}

			// The campaign's sky is drawn from its default calendar, so the
			// Sky header background needs that calendar's id, and so does
			// the Customize page's example header. Without one the header
			// keeps its still night colours. A fragment swap never redraws
			// the bar, so only a full page reads it for the header.
			skyHeader := !middleware.IsHTMX(c)
			if ts := layouts.GetTopbarStyle(ctx); ts == nil || ts.Mode != "sky" {
				skyHeader = false
			}
			if (skyHeader || c.Path() == "/campaigns/:id/customize/look") && enabledSlugs[calendar.PluginSlug] && calendarHealthy {
				skyCtx, cancel := context.WithTimeout(reqCtx, headerLiveTimeout)
				ctx = layouts.SetSkyCalendarID(ctx, headerSkyCalendarID(skyCtx, calendarService, cc.Campaign.ID,
					permissions.RequestViewer(cc.VisibilityRole(), layoutUserID)))
				cancel()
			}

			// Extension widget scripts for campaign pages.
			if widgetURLs := extHandler.GetWidgetScriptURLs(reqCtx, cc.Campaign.ID); len(widgetURLs) > 0 {
				ctx = layouts.SetExtWidgetScripts(ctx, widgetURLs)
			}

			// System-provided widget scripts for the enabled game system.
			if sys := systemHandler.GetSystemWidgetScripts(reqCtx, cc.Campaign.ID); sys != nil {
				existing := layouts.GetExtWidgetScripts(ctx)
				ctx = layouts.SetExtWidgetScripts(ctx, append(existing, sys.Every...))
				ctx = layouts.AddWidgetScripts(ctx, sys.OnSight)
				ctx = layouts.SetWidgetExtras(ctx, sys.With)
			}
		}

		// Inject user campaigns for topbar navigation on non-campaign pages.
		// Skipped inside campaigns (sidebar handles navigation there).
		if session := auth.GetSession(c); session != nil && campaigns.GetCampaignContext(c) == nil {
			reqCtx := c.Request().Context()
			opts := campaigns.DefaultListOptions()
			opts.PerPage = 10
			if userCampaigns, _, err := campaignService.List(reqCtx, session.UserID, opts); err == nil && len(userCampaigns) > 0 {
				navCampaigns := make([]layouts.NavCampaign, len(userCampaigns))
				for i, uc := range userCampaigns {
					navCampaigns[i] = layouts.NavCampaign{
						ID:   uc.ID,
						Name: uc.Name,
					}
				}
				ctx = layouts.SetUserCampaigns(ctx, navCampaigns)
			}
			// The campaign this device was last in, as the way back from
			// Account settings and Site admin.
			if ck, err := c.Request().Cookie(lastCampaignCookie); err == nil {
				if rc := returnCampaign(reqCtx, campaignService, ck.Value, session.UserID, layouts.GetUserCampaigns(ctx)); rc != nil {
					ctx = layouts.SetReturnCampaign(ctx, rc)
				}
			}
		}

		// CSRF token for forms.
		ctx = layouts.SetCSRFToken(ctx, middleware.GetCSRFToken(c))

		// Active path for nav highlighting. Handlers can pre-set this on the
		// request context (e.g., entity show overrides to the category URL).
		if layouts.GetActivePath(ctx) == "" {
			ctx = layouts.SetActivePath(ctx, c.Request().URL.Path)
		}
		ctx = layouts.SetRequestPath(ctx, c.Request().URL.Path)

		// Where the viewer is in the campaign sidebar, and which sections
		// they folded (a per-campaign cookie sidebar_nav.js writes), so the
		// server paints the finished sidebar and nothing jumps on load.
		if campaigns.GetCampaignContext(c) != nil {
			if cookie, err := c.Cookie(layouts.NavFoldsCookie); err == nil {
				ctx = layouts.SetNavFolds(ctx, layouts.ParseNavFolds(cookie.Value))
			}
			ctx = layouts.ResolveNavState(ctx)
		}

		// Signed media URL generators for templates. Bound to whoever is
		// RENDERING this response (ADR-058), resolved once per render and
		// closed over by both funcs so every fileID in the response embeds
		// the same viewer. A session cookie present means the viewer is that
		// user; none means anonymous — media.URLSigner.Verify derives the
		// same identity from the same session lookup when links are fetched.
		if urlFn, thumbFn := mediaSignerFor(urlSigner, c); urlFn != nil {
			ctx = layouts.SetMediaURLFunc(ctx, urlFn)
			ctx = layouts.SetMediaThumbFunc(ctx, thumbFn)
		}

		// Last, so the campaign values above are already in place: a page
		// outside a campaign borrows the site look, a campaign page does not.
		ctx = layouts.ApplySiteLook(ctx)

		return ctx
	}

	// --- WebSocket Hub ---
	// Real-time bidirectional sync for Foundry VTT and browser clients.
	wsHub := ws.NewHub()
	cutscenePresence.hub = wsHub
	cutsceneFoundry.hub = wsHub
	go wsHub.Run()
	campaignHandler.SetFoundryConnector(&foundryConnectorAdapter{keys: syncService, hub: wsHub, baseURL: a.Config.BaseURL, served: fvttOwnerUpdates})
	// A player reads as in the world only while the world itself is connected.
	syncHistoryHandler.SetWorldPresence(func(campaignID string) bool {
		_, open := wsHub.FoundryPresence(campaignID)
		return open
	})

	// Late-bind now that wsHub exists — see wsRevokerHolder above. From
	// here on, every wired revoke path force-disconnects the sockets it
	// affects instead of being a no-op.
	wsRevoker.hub = wsHub

	// Remember who has loaded a campaign page lately, for the DM Screen's
	// "players here" count on pages that open no socket.
	e.Use(campaignPageSeen(wsHub))

	// Wire the WS hub's presence lookup into foundry_vtt. fvttHandler owns
	// both GET /campaigns/:id/foundry-presence (live diagnostic JSON) and
	// /foundry-vtt/presence-pill-fragment (lazy-loaded pill on the map detail
	// page); both read through foundry_vtt.PresenceLookup, so a single
	// SetPresenceLookup call covers them.
	fvttHandler.SetPresenceLookup(wsHub)

	// DM Screen: the owner's and scribes' control panel. It owns no data and
	// reads every section through the adapters in dm_screen_adapters.go;
	// registered here because Foundry presence comes from wsHub.
	// A ready level-up reaches its player's open tabs; the bus is bound below
	// with the other live publishers.
	levelUpLive := &levelUpLivePublisher{}
	// The respite reaches Crafting and Homebrew, wired further down.
	dmRespite := &dmRespiteAdapter{entities: entityService}
	dmNotes := &dmNotesAdapter{notes: noteSvc, members: campaignService}
	dmSources := dmscreen.Sources{
		Respite:  dmRespite,
		Downtime: &dmDowntimeAdapter{stash: stashSvc, addons: addonService},
		Notes:    dmNotes,
		Requests: &dmRequestsAdapter{stash: stashSvc, addons: addonService},
		World:    &dmWorldAdapter{svc: calendarService},
		Nights:   &dmNightAdapter{svc: sessionsService, members: campaignService, kept: dmNotes.kept},
		Foundry:  wsHub,
		Presence: &dmPresenceAdapter{members: campaignService, hub: wsHub, foundry: foundryPlayerRepo},
		Party:    &dmPartyAdapter{entities: entityService, campaigns: campaignService},
		Hidden:   &dmHiddenAdapter{entities: entityService, lists: characterListService},
		System:   systemHandler,
		// The players' screen: the party as a player may see it, and each
		// player's own private note (player_screen_adapters.go).
		PlayerParty: &dmPartyAdapter{entities: entityService, campaigns: campaignService},
		PlayerNotes: &playerNotesAdapter{notes: noteSvc},
	}
	// The Adventures tab needs its table; with the plugin degraded the rest of
	// the screen still works and the tab is simply left out.
	if a.PluginHealth.IsHealthy(dmscreen.PluginSlug) {
		dmSources.Board = dmscreen.NewBoardRepository(a.DB)
		dmSources.Adventures = &dmAdventuresAdapter{entities: entityService}
		// Level-up nights need the plugin's tables too; the self-serve
		// switch and the member list come from the campaigns service.
		dmSources.LevelUps = dmscreen.NewLevelUpRepository(a.DB)
		dmSources.LevelUpSettings = dmLevelUpSettingsAdapter{camps: campaignService}
		dmSources.PlayerGroups = dmPlayerGroupsAdapter{groups: playerGroupService}
		dmSources.LevelUpPublisher = levelUpLive
		// The player's story reads the hero and the class table and writes the
		// finished level-up; the hold keeps it in one window at a time, shared
		// with the Foundry module.
		dmSources.LevelUpSheet = levelUpSheetAdapter{entities: entityService}
		dmSources.LevelTable = levelTableAdapter{sys: systemHandler, entries: systemEntrySvc, choices: characterChoiceSvc,
			linked: func(ctx context.Context, campaignID, entityID string) bool {
				m, err := syncMappingSvcEarly.GetMappingByChronicle(ctx, campaignID, "entity", entityID, "foundry")
				if err != nil && apperror.SafeCode(err) != http.StatusNotFound {
					// Not knowing is read as linked: numbers written over
					// Foundry's own would count the level twice.
					slog.Warn("hero's Foundry link unreadable", "campaign", campaignID, "hero", entityID, "error", err)
					return true
				}
				return m != nil
			}}
		dmSources.SkillCatalog = levelUpSkills{sys: systemHandler}
		dmSources.PerkCatalog = levelUpSkills{sys: systemHandler}
		if levelUpHoldSvc != nil {
			dmSources.LevelUpHold = levelUpPlayerHold{entities: entityService, holds: levelUpHoldSvc}
			dmSources.LevelUpDirectorHold = levelUpPlayerHold{entities: entityService, holds: levelUpHoldSvc, director: true}
		}
	}
	// The Homebrew drawer runs recipes' rules, so it needs the homebrew
	// tables; its trackers section needs the trackers ones too.
	if a.PluginHealth.IsHealthy(homebrew.PluginSlug) {
		dmSources.Homebrew = &dmHomebrewAdapter{trackers: a.PluginHealth.IsHealthy(trackers.PluginSlug)}
	}
	// The Fight tab runs encounters, so it needs their tables.
	dmFight := &dmFightAdapter{}
	if a.PluginHealth.IsHealthy(encounters.PluginSlug) {
		dmSources.Fight = dmFight
	}
	// The players' Turn order card reads the run service, built later.
	playerFight := &playerFightAdapter{}
	if a.PluginHealth.IsHealthy(encounters.PluginSlug) {
		dmSources.PlayerFight = playerFight
	}
	playerTrackers := &playerTrackersAdapter{}
	if a.PluginHealth.IsHealthy(trackers.PluginSlug) {
		dmSources.PlayerTrackers = playerTrackers
	}
	// The Card decks section reads the decks plugin through its service.
	if a.PluginHealth.IsHealthy(decks.PluginSlug) {
		dmSources.Decks = &dmDecksAdapter{svc: decksSvc, addons: addonService}
	}
	// The World turn card moves clocks, so its service waits for the trackers
	// below; the adapter carries it here.
	turnSrc := &worldTurnBridge{}
	if a.PluginHealth.IsHealthy(worldturn.PluginSlug) {
		dmSources.WorldTurn = turnSrc
	}
	// The Mysteries card reads the rumours, built further down.
	mysterySrc := &mysteriesBridge{}
	if a.PluginHealth.IsHealthy(mysteries.PluginSlug) {
		dmSources.Mysteries = mysterySrc
	}
	// The At the benches card reads crafting, built further down.
	dmBenches := &dmBenchesAdapter{}
	dmSources.Benches = dmBenches
	// The party card's story threads read the game nights, built further down.
	heroThreadSrc := &heroThreadsBridge{}
	if a.PluginHealth.IsHealthy(herothreads.PluginSlug) {
		dmSources.HeroStories = heroThreadSrc
	}
	dmScreenSvc := dmscreen.NewService(dmSources)
	heroStart.svc = dmScreenSvc
	dmScreenHandler := dmscreen.NewHandler(dmScreenSvc)
	dmscreen.RegisterRoutes(e, dmScreenHandler, campaignService, authService)
	// A raised hand reaches the DM in Chronicle and in Foundry; the bus is
	// bound below with the other live publishers.
	handLive := &handLivePublisher{}
	dmHands := dmscreen.NewHands(&dmHandsAdapter{entities: entityService, members: campaignService}, handLive)
	dmscreen.RegisterHandRoutes(e, dmscreen.NewHandsHandler(dmHands), campaignService, authService)
	// The Foundry window's docked screen: the same screens over the notes
	// grant, each route at its site gate, only while the plugin is healthy and
	// only through the Sync API switch (notesApp's gate).
	if a.PluginHealth.IsHealthy(dmscreen.PluginSlug) {
		dmscreen.RegisterAppRoutes(notesApp, dmScreenHandler)
		campaigns.RegisterPlayerGroupRoutes(notesApp, campaignHandler)
		// The screen's downtime switch and waiting requests.
		armory.RegisterScreenAppRoutes(notesApp, stashHandler, shopBuyHandler, addonService)
		// The Homebrew card's "Put a Trackers block on a page".
		entities.RegisterPlacementAppRoutes(notesApp, entityHandler)
	}
	// Each person's screen layouts and style follow them between devices.
	// With the plugin degraded they stay in the browser alone.
	var screenPrefs dmscreen.PrefsRepository
	if a.PluginHealth.IsHealthy(dmscreen.PluginSlug) {
		screenPrefs = dmscreen.NewPrefsRepository(a.DB)
	}
	prefsHandler := dmscreen.NewPrefsHandler(dmscreen.NewPrefsService(screenPrefs, &screenKitAdapter{members: campaignService}))
	dmscreen.RegisterPrefsRoutes(e, prefsHandler, campaignService, authService)
	// Arrange and the Style drawer in the Foundry frame: the same layouts and
	// look, and the Style drawer's own-look picks.
	if a.PluginHealth.IsHealthy(dmscreen.PluginSlug) {
		dmscreen.RegisterPrefsAppRoutes(notesApp, prefsHandler)
		campaigns.RegisterLookAppRoutes(notesApp, campaignHandler)
	}
	// The sync API routes are already registered; they answer 404 until this
	// is set, and it is set before the server starts serving.
	syncAPIHandler.SetDMScreen(&dmScreenSyncAPIAdapter{svc: dmScreenSvc, hands: dmHands})

	wsAuth := ws.NewMultiAuthenticator(
		syncService,
		&wsSessionAuthAdapter{svc: authService},
		&wsCampaignRoleAdapter{svc: campaignService},
	)
	// The Foundry notebook's frames hold a notes grant, not a sign-in.
	wsAuth.SetNotesGrantAuth(&wsNotesGrantAdapter{grants: noteGrants, gate: notesAppGate})
	// Dynamic CORS origins for WebSocket — reuse the same settings service
	// that backs the HTTP CORS middleware so the admin whitelist applies to
	// both REST API and WebSocket connections.
	wsDynamicOrigins := ws.DynamicOrigins(func() []string {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		origins, err := settingsService.GetCORSOrigins(ctx)
		if err != nil {
			slog.Warn("failed to load dynamic CORS origins for ws", slog.Any("error", err))
			return nil
		}
		return origins
	})
	e.GET("/ws", ws.HandleUpgrade(wsHub, wsAuth, []string{a.Config.BaseURL}, wsDynamicOrigins))

	// Wire EventBus into services for real-time event publishing.
	// The recording wrapper appends allowlisted events to the change feed
	// before they reach the hub, so no publisher can forget to record.
	wsEventBus := ws.EventBus(syncapi.NewRecordingEventBus(ws.NewEventBus(wsHub), syncChangeRepo))
	entryChanges.bus = wsEventBus
	go syncapi.StartChangePruner(a.ShutdownCtx, syncChangeRepo)

	// The quests due-date events follow a page's visibility, so the entity
	// events also reach them once the quests service exists (attached below).
	questEntityEvts := newQuestEntityEvents(&entityEventPublisherAdapter{bus: wsEventBus, layouts: entityService})
	entityService.SetEventPublisher(&decksEntityEvents{next: questEntityEvts, poke: decksWatch.Poke})
	relService.SetEventPublisher(&relationEventPublisherAdapter{bus: wsEventBus, shares: stashSvc, pages: entityService})
	// Calendar writes reach the Foundry module live; without this it only
	// sees them on reconnect or a manual Pull. Reached by type assertion like
	// the visibility gate, so the CalendarService interface stays unchanged.
	// A card's moon, event and time tests read the calendar, so the same writes
	// wake the decks watcher.
	if pub, ok := calendarService.(interface {
		SetEventPublisher(calendar.CalendarEventPublisher)
	}); ok {
		pub.SetEventPublisher(&decksCalendarEvents{next: &calendarEventPublisherAdapter{bus: wsEventBus}, poke: decksWatch.Poke})
	}
	stashEvents.bus = wsEventBus
	entityService.SetSidebarAutoAdder(&sidebarAutoAdderAdapter{campaignService: campaignService})
	noteSvc.SetEventPublisher(&noteEventPublisherAdapter{bus: wsEventBus})

	// "Show in Foundry" on NPC pages: npc.spotlight is not a change-feed
	// type, so the recording wrapper passes it straight to the hub.
	fvttHandler.SetNPCSpotlight(&npcSpotlightResolver{entities: entityService, lists: characterListService}, &npcSpotlightPublisher{bus: wsEventBus})
	// "Add to Foundry" on creature pages: creature_add.requested is a
	// change-feed type, so a closed world makes the actor when it connects.
	fvttHandler.SetCreatureAdd(&creatureAddResolver{entities: entityService}, &creatureAddPublisher{bus: wsEventBus})

	// Game-system widget panels under NPC page titles (manifest entity_panels).
	// Crafting adds the Drops panel on the same NPC and creature pages.
	// Encounters puts "Try it in a fight" first on the same pages.
	entityHandler.SetSystemPanelResolver(withTryPanel(withDropsPanel(newSystemPanelResolver(systemHandler, characterListService), characterListService,
		func(ctx context.Context, campaignID string) bool {
			if !a.PluginHealth.IsHealthy(crafting.PluginSlug) {
				return false
			}
			on, err := addonService.IsEnabledForCampaign(ctx, campaignID, crafting.AddonSlug)
			return err == nil && on
		}), characterListService, func() bool { return a.PluginHealth.IsHealthy(encounters.PluginSlug) }))

	// Per-page game-system state. system_state.updated is not a change-feed
	// type, so the recording wrapper passes it straight to the hub. Kept for
	// the Homebrew Workshop; nil while the plugin is degraded.
	var systemStateSvc systemstate.Service
	talkHeroes, talkRoller := &talksHeroes{}, &talksRoller{}
	if a.PluginHealth.IsHealthy(systemstate.PluginSlug) {
		systemStateSvc = systemstate.NewService(
			systemstate.NewRepository(a.DB),
			&systemStateEntityLookup{entities: entityService},
			&systemStateSystemChecker{systems: systemHandler},
			&systemStatePublisher{bus: wsEventBus},
		)
		systemStateHandler := systemstate.NewHandler(systemStateSvc, &entityAccessAdapter{svc: entityService})
		systemstate.RegisterRoutes(e, systemStateHandler, campaignService, authService)
		systemstate.RegisterBuildAppRoutes(notesApp, systemStateHandler, mayBuild, syncAPIHandler.RequireBuildPage())
		systemStateSync := &systemStateSyncReader{svc: systemStateSvc}
		syncAPIHandler.SetSystemStateReader(systemStateSync)
		syncAPIHandler.SetSystemStateWriter(systemStateSync)

		// A talk with an NPC: the negotiation the page already keeps, run as a
		// scene. Rolling is bound once the roll log exists.
		talkHeroes.members, talkHeroes.entities, talkHeroes.characters, talkHeroes.sys = campaignService, entityService, characterListService, systemHandler
		talks.RegisterRoutes(e, talks.NewHandler(talks.NewService(talks.Deps{
			Store: talksStore{svc: systemStateSvc}, Rules: talksRules{sys: systemHandler}, Pages: talksPages{svc: entityService},
			Heroes: talkHeroes, Roller: talkRoller, Publisher: talksPublisher{bus: wsEventBus},
		}), talksPictures{svc: mediaService}), campaignService, authService)
	} else {
		slog.Warn("systemstate plugin degraded — routes not registered")
	}

	// Per-campaign rolling tables: the DM team edits them, scribes may roll.
	rollTablesSvc := rolltables.NewService(rolltables.NewRepository(a.DB))
	if a.PluginHealth.IsHealthy(rolltables.PluginSlug) {
		rolltables.RegisterRoutes(e, rolltables.NewHandler(rollTablesSvc), campaignService, authService)
		exportSvc.SetRollTableExporter(&rollTableExportAdapter{svc: rollTablesSvc})
		exportSvc.SetRollTableImporter(&rollTableImportAdapter{svc: rollTablesSvc})
	} else {
		slog.Warn("rolltables plugin degraded — routes not registered")
	}

	// Pages' calendar date fields ("Died on") read the campaign calendar.
	fieldDates := fieldDatesAdapter{svc: calendarService, addons: addonService}
	entityHandler.SetFieldCalendar(fieldDates)
	if fc, ok := entityService.(interface{ SetFieldCalendar(entities.FieldCalendar) }); ok {
		fc.SetFieldCalendar(fieldDates)
	}

	// A place's climate is a field on its page; the calendar keeps weather
	// for each place that has one, reaching pages only through the entities
	// service. Once per site, every Location category gets the Climate field
	// (climate_fields.go). Best-effort, never blocks startup.
	if pw, ok := calendarService.(interface {
		SetPlaceWeather(calendar.PlaceWeatherRepository, calendar.PlaceDirectory)
	}); ok {
		pw.SetPlaceWeather(calendar.NewPlaceWeatherRepository(a.DB), placeDirectoryAdapter{pages: entityService})
	}
	fieldClimates := fieldClimateAdapter{svc: calendarService, addons: addonService}
	entityHandler.SetFieldClimate(fieldClimates)
	if fc, ok := entityService.(interface{ SetFieldClimate(entities.FieldClimate) }); ok {
		fc.SetFieldClimate(fieldClimates)
	}
	if ec, ok := entityService.(climateFieldEnsurer); ok {
		if n, err := addClimateFieldsOnce(context.Background(), settingsRepo, ec); err != nil {
			slog.Error("entities: climate field reconcile failed", slog.Any("error", err))
		} else if n > 0 {
			slog.Info("entities: climate field reconcile added fields", slog.Int("categories", n))
		}
	}
	// Every character category gets Stance and True stance once per site
	// (stance_fields.go). Detached: a new GM-only field reindexes every page
	// in the category's search, which must not hold up serving after a deploy.
	// The marker is still written only after the whole sweep succeeds.
	if se, ok := entityService.(stanceFieldEnsurer); ok {
		go func() {
			n, err := addStanceFieldsOnce(a.ShutdownCtx, settingsRepo, se)
			if err != nil {
				slog.Error("entities: stance field reconcile failed", slog.Any("error", err), slog.Int("categories", n))
				return
			}
			if n > 0 {
				slog.Info("entities: stance field reconcile added fields", slog.Int("categories", n))
			}
		}()
	}

	// Quest sheets and notice boards. Cross-plugin lookups go through the
	// adapters in quests_adapters.go. Both boards share quest_board_kit.js,
	// so it loads first in each list (ADR-063).
	a.registerPlugin(PluginRegistration{
		Slug:     quests.PluginSlug,
		StaticFS: echo.MustSubFS(quests.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			{Name: "quest_board", Scripts: []string{"js/quest_board_kit.js", "js/quest_board.js"}},
			{Name: "notice_boards", Scripts: []string{"js/quest_board_kit.js", "js/notice_boards.js"}},
		},
	})
	// Kept for AI Import's quest and notice-board kinds, wired below.
	var aiQuests quests.QuestService
	var aiBoards quests.BoardService
	if a.PluginHealth.IsHealthy(quests.PluginSlug) {
		questEntities := &questEntityAdapter{svc: entityService, cards: entities.NewPageCards(a.DB)}
		questMaps := &questMapAdapter{svc: mapsService, addons: addonService}
		questRepo := quests.NewQuestRepository(a.DB)
		questCal := &questCalendarAdapter{svc: calendarService, addons: addonService}
		questTypes := &questTypeAdapter{svc: entityService}
		questSvc, boardSvc := quests.WithAnnouncer(
			quests.NewQuestService(questRepo, questEntities, questMaps, questCal),
			quests.NewBoardService(quests.NewBoardRepository(a.DB), questRepo, questEntities, questTypes, questMaps, &questMemberNamesAdapter{svc: campaignService}, questCal),
			questEntities, questTypes, &questAnnouncerAdapter{bus: wsEventBus})
		// After the announcer, so a board that fills itself redraws when a
		// quest's status moves it on or off.
		questSvc = quests.WithBoardFill(questSvc, boardSvc)
		questArchive := quests.NewArchive(questRepo, questEntities, questMaps, questCal)
		exportSvc.SetQuestExporter(&questExportAdapter{archive: questArchive})
		exportSvc.SetQuestImporter(&questImportAdapter{archive: questArchive})
		aiQuests, aiBoards = questSvc, boardSvc
		questEntityEvts.attach(questSvc)
		questPicker := quests.NewPickerService(questEntities, questMaps, &questCharacterAdapter{
			dir:   stashDirectory,
			names: &questMemberNamesAdapter{svc: campaignService},
		})
		questAPI.attach(questSvc, boardSvc, questPicker)
		questsHandler := quests.NewHandler(questSvc, boardSvc, questPicker)
		questsHandler.SetPlacementChecker(blockPlacement)
		entityHandler.SetPageBoardsCheck(func(ctx context.Context, campaignID, entityID string) bool {
			has, err := boardSvc.PageHasBoards(ctx, campaignID, entityID)
			if err != nil {
				slog.Warn("page boards check failed", slog.String("entity_id", entityID), slog.Any("error", err))
			}
			return has
		})
		quests.RegisterRoutes(e, questsHandler, campaignService, authService)
	} else {
		slog.Warn("quests plugin degraded — routes not registered")
	}

	// The home's "Since you were last here", wired here because its news comes
	// from the entities, quests, sessions and armory plugins. Quests are left out while
	// that plugin is degraded; game nights need both addons and both plugins.
	sincePagesReader := entities.NewPagesSinceReader(a.DB)
	sinceSrc := sinceSources{
		Pages:   sincePagesReader,
		Reveals: sincePagesReader,
		Answers: armory.NewAnsweredReader(a.DB),
		ArmoryOn: func(ctx context.Context, campaignID string) bool {
			return (a.PluginHealth == nil || a.PluginHealth.IsHealthy(armory.AddonSlug)) && armoryOnFor(addonService)(ctx, campaignID)
		},
		Nights: sessions.NewSinceReader(a.DB),
		NightsOn: sinceNightsOn(addonService, func(slug string) bool {
			return a.PluginHealth == nil || a.PluginHealth.IsHealthy(slug)
		}),
	}
	if aiQuests != nil {
		sinceSrc.Quests = aiQuests
	}
	registerSinceRoutes(e, &sinceHandler{
		src:     sinceSrc,
		markers: campaigns.NewHomeSeenStore(a.DB),
		now:     time.Now,
		zone: func(ctx context.Context, userID string) *time.Location {
			u, err := authService.GetUser(ctx, userID)
			if err != nil || u == nil || u.Timezone == nil {
				return nil
			}
			return timeutil.LoadLocation(*u.Timezone)
		},
	}, campaignService, authService)

	// Read-aloud, Table and Steps block content.
	a.registerPlugin(PluginRegistration{
		Slug:     pageblocks.PluginSlug,
		StaticFS: echo.MustSubFS(pageblocks.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			{Name: "page_blocks", Scripts: []string{"js/page_blocks.js"}},
			{Name: "page_map", Scripts: []string{"js/page_map.js"}},
		},
	})
	// Kept for the AI page's page-map kind; nil while the plugin is degraded.
	var pageBlocksSvc pageblocks.Service
	if a.PluginHealth.IsHealthy(pageblocks.PluginSlug) {
		pageBlocksSvc = pageblocks.NewService(pageblocks.NewRepository(a.DB),
			&pageBlocksEntityAdapter{svc: entityService, cards: entities.NewPageCards(a.DB), layouts: pageLayoutService})
		pageblocks.RegisterRoutes(e, pageblocks.NewHandler(pageBlocksSvc), campaignService, authService)
	} else {
		slog.Warn("pageblocks plugin degraded — routes not registered")
	}

	// Rumours: what the party has heard about a page. The block and its routes
	// exist only while its table migrated, so a failed migration leaves out
	// this block alone.
	a.registerPlugin(PluginRegistration{
		Slug:     rumours.PluginSlug,
		StaticFS: echo.MustSubFS(rumours.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			{Name: "rumours", Scripts: []string{"js/rumours.js"}},
		},
	})
	if a.PluginHealth.IsHealthy(rumours.PluginSlug) {
		rumoursSvc := rumours.NewService(rumours.NewRepository(a.DB))
		rumours.RegisterRoutes(e, rumours.NewHandler(rumoursSvc, &rumoursPagesAdapter{svc: entityService}), campaignService, authService)
		registerRumoursBlock(blockRegistry, rumoursSvc)
	} else {
		slog.Warn("rumours plugin degraded — the Rumours block is not available")
	}

	// Homebrew rules and local words: a field worked out from another, and what
	// a place or era calls a word. Pages read them; without the tables, rule
	// fields show only values typed by hand and nothing is renamed.
	a.registerPlugin(PluginRegistration{Slug: fieldrules.PluginSlug})
	var fieldRulesSvc fieldrules.Service
	var frWorld *fieldRulesWorld
	if a.PluginHealth.IsHealthy(fieldrules.PluginSlug) {
		frWorld = &fieldRulesWorld{pages: entityService, calendars: calendarService, eras: eraVersionService}
		fieldRulesSvc = fieldrules.NewService(fieldrules.NewRepository(a.DB), frWorld)
		fieldrules.RegisterRoutes(e, fieldrules.NewHandler(fieldRulesSvc), campaignService, authService)
		exportSvc.SetFieldRuleExporter(&fieldRuleExportAdapter{svc: fieldRulesSvc})
		exportSvc.SetFieldRuleImporter(&fieldRuleImportAdapter{svc: fieldRulesSvc})
		words := fieldWordsAdapter{svc: fieldRulesSvc}
		entityHandler.SetFieldWords(words)
		if fw, ok := entityService.(interface{ SetFieldWords(entities.FieldWords) }); ok {
			fw.SetFieldWords(words)
		}
	} else {
		slog.Warn("fieldrules plugin degraded — homebrew rules and local words are not available")
	}

	// Trackers: counters, named steps and clocks on pages, each with a dated
	// log. The block and its routes exist only while its tables migrated.
	a.registerPlugin(PluginRegistration{
		Slug:     trackers.PluginSlug,
		StaticFS: echo.MustSubFS(trackers.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			{Name: "trackers", Scripts: []string{"js/trackers.js"}},
		},
	})
	var trackersSvc trackers.Service
	if a.PluginHealth.IsHealthy(trackers.PluginSlug) {
		trackersSvc = trackers.NewService(trackers.NewRepository(a.DB),
			&trackersEntityAdapter{svc: entityService, cards: entities.NewPageCards(a.DB)},
			&trackersMemberAdapter{svc: campaignService},
			&trackersClockAdapter{svc: calendarService})
		trackersHandler := trackers.NewHandler(trackersSvc)
		playerTrackers.svc = trackersSvc
		trackersHandler.SetPlacementChecker(blockPlacement)
		trackers.RegisterRoutes(e, trackersHandler, campaignService, authService)
		// The Trackers card of the Foundry frame's DM Screen.
		if a.PluginHealth.IsHealthy(dmscreen.PluginSlug) {
			trackers.RegisterAppRoutes(notesApp, trackersHandler)
		}
		registerTrackersBlock(blockRegistry, trackersSvc)
		registerRecipeBlock(blockRegistry)
		// A worked-out field may follow a tracker on its page.
		if frWorld != nil {
			frWorld.trackers = trackersSvc
		}
		// Every tracker change, of any kind, may bring a card's moment.
		decksFacts.trackers = trackersSvc
		trackersBoardAPI.attach(trackersSvc)
		if o, ok := trackersSvc.(interface{ SetChangeObserver(trackers.ChangeObserver) }); ok {
			o.SetChangeObserver(trackerObservers{decksTrackerObserver{poke: decksWatch.Poke}, newTrackersLive(wsEventBus)})
		} else {
			slog.Error("decks: the trackers service cannot be observed, so cards will not hear tracker changes")
		}
	} else {
		slog.Warn("trackers plugin degraded — the Trackers block is not available")
	}
	// World turn: what the campaign's factions do between sessions, as a DM
	// Screen card, and the news players get from it on a home or page.
	a.registerPlugin(PluginRegistration{
		Slug:     worldturn.PluginSlug,
		StaticFS: echo.MustSubFS(worldturn.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			{Name: "world-turn", Scripts: []string{"js/world_turn.js"}},
		},
	})
	if a.PluginHealth.IsHealthy(worldturn.PluginSlug) {
		var clocks worldturn.Clocks
		if trackersSvc != nil {
			clocks = &worldTurnClocks{svc: trackersSvc}
		}
		turnSvc := worldturn.NewService(worldturn.NewRepository(a.DB),
			&worldTurnPages{svc: entityService, cards: entities.NewPageCards(a.DB)},
			clocks,
			&worldTurnDay{svc: calendarService},
			&worldTurnSwitch{addons: addonService})
		turnSrc.svc = turnSvc
		turnHandler := worldturn.NewHandler(turnSvc, blockPlacement)
		worldturn.RegisterRoutes(e, turnHandler, campaignService, authService, addonService)
		// The World turn card of the Foundry frame's DM Screen.
		if a.PluginHealth.IsHealthy(dmscreen.PluginSlug) {
			worldturn.RegisterAppRoutes(notesApp, turnHandler, addonService)
		}
		exportSvc.SetWorldTurnExporter(&worldTurnExport{svc: turnSvc})
		exportSvc.SetWorldTurnImporter(&worldTurnImport{svc: turnSvc})
	} else {
		slog.Warn("worldturn plugin degraded — the World turn card and its news block are not available")
	}
	// A played night offers the world turn (which does nothing until its own
	// service is wired) and lets a calendar ask what became of its events.
	nightHeard := nightPlayedListeners{turnSrc}
	if a.PluginHealth.IsHealthy(calendar.PluginSlug) {
		nightHeard = append(nightHeard, calendarService)
	}
	if n, ok := sessionsService.(interface {
		SetNightPlayedListener(sessions.NightPlayedListener)
	}); ok {
		n.SetNightPlayedListener(nightHeard)
	} else {
		slog.Error("the sessions service cannot be heard, so a played night offers no world turn and no looking back")
	}
	// Mysteries: what the party must work out and the pages that give it away,
	// as a DM Screen card and a Director-only page block, with the answers
	// shown to players on a home or page.
	a.registerPlugin(PluginRegistration{
		Slug:     mysteries.PluginSlug,
		StaticFS: echo.MustSubFS(mysteries.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			{Name: "mysteries", Scripts: []string{"js/mysteries.js"}},
		},
	})
	if a.PluginHealth.IsHealthy(mysteries.PluginSlug) {
		var clues mysteries.Rumours
		if a.PluginHealth.IsHealthy(rumours.PluginSlug) {
			clues = &mysteryRumours{svc: rumours.NewService(rumours.NewRepository(a.DB))}
		}
		mysterySvc := mysteries.NewService(mysteries.NewRepository(a.DB),
			&mysteryPages{turn: worldTurnPages{svc: entityService, cards: entities.NewPageCards(a.DB)}},
			&mysteryNights{seen: sessions.NewSeenPages(a.DB)},
			clues,
			&mysterySwitch{addons: addonService})
		workedOut := &workedOutLive{Service: mysterySvc, bus: wsEventBus}
		mysterySvc = workedOut
		if o, ok := addonService.(interface {
			SetToggleObserver(func(campaignID, slug string))
		}); ok {
			o.SetToggleObserver(workedOut.addonToggled)
		}
		workedOutAPI.svc = mysterySvc
		mysterySrc.svc = mysterySvc
		mysteryHandler := mysteries.NewHandler(mysterySvc, blockPlacement)
		mysteries.RegisterRoutes(e, mysteryHandler, campaignService, authService, addonService)
		// The Mysteries card of the Foundry frame's DM Screen.
		if a.PluginHealth.IsHealthy(dmscreen.PluginSlug) {
			mysteries.RegisterAppRoutes(notesApp, mysteryHandler, addonService)
		}
		registerGivesAwayBlock(blockRegistry, mysterySvc)
		exportSvc.SetMysteriesExporter(&mysteriesExport{svc: mysterySvc})
		exportSvc.SetMysteriesImporter(&mysteriesImport{svc: mysterySvc})
	} else {
		slog.Warn("mysteries plugin degraded — the Mysteries card and its blocks are not available")
	}

	// Hero threads: what each hero still wants, owes or fears, on the hero's
	// page for its player and in the DM Screen's party card.
	a.registerPlugin(PluginRegistration{
		Slug:     herothreads.PluginSlug,
		StaticFS: echo.MustSubFS(herothreads.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			{Name: "hero-threads", Scripts: []string{"js/hero_threads.js"}},
		},
	})
	if a.PluginHealth.IsHealthy(herothreads.PluginSlug) {
		threadSvc := herothreads.NewService(herothreads.NewRepository(a.DB),
			&heroThreadPages{
				pages:   mysteryPages{turn: worldTurnPages{svc: entityService, cards: entities.NewPageCards(a.DB)}},
				members: campaignService,
			},
			&heroThreadNights{nights: sessions.NewNightRecords(a.DB)},
			&heroThreadSwitch{addons: addonService})
		heroThreadSrc.svc = threadSvc
		threadHandler := herothreads.NewHandler(threadSvc)
		herothreads.RegisterRoutes(e, threadHandler, campaignService, authService, addonService)
		// The party card of the Foundry frame's DM Screen.
		if a.PluginHealth.IsHealthy(dmscreen.PluginSlug) {
			herothreads.RegisterAppRoutes(notesApp, threadHandler, addonService)
		}
		registerStoryThreadsBlock(blockRegistry, threadSvc)
		exportSvc.SetHeroThreadsExporter(&heroThreadsExport{svc: threadSvc})
		exportSvc.SetHeroThreadsImporter(&heroThreadsImport{svc: threadSvc})
	} else {
		slog.Warn("herothreads plugin degraded — story threads are not available")
	}

	// Waiting for you: what somebody must fix or answer before the game, on the
	// bell, the DM Screen and in Foundry. Its tables only remember who was told.
	if a.PluginHealth.IsHealthy(waiting.PluginSlug) {
		needs := waitingNeeds{sys: systemHandler}
		src := waiting.Sources{
			Heroes:    &waitingHeroes{needs: needs, pages: entityService, members: campaignService},
			Creatures: waitingFightsSrc,
			Requests:  waitingRequests{needs: campaignHandler.NeedsYouFor},
			Nights:    waitingNights{nights: sessions.NewNightRecords(a.DB)},
			People:    waitingFolk,
			Ringer: &waitingRinger{bell: sessionsService, mail: smtpService, campaigns: campaignService,
				prefs: authService, baseURL: a.Config.BaseURL},
		}
		waitingFightsSrc.needs, waitingFightsSrc.pages = needs, entityService
		var putter waiting.PutBacker
		if sheetHistorySvc != nil {
			sheets := &waitingSheets{needs: needs, pages: entityService, history: sheetHistorySvc}
			src.Emptied, putter = sheets, sheets
		}
		waitingSvc := waiting.NewService(waiting.NewRepository(a.DB), src)
		waiting.RegisterRoutes(e, waiting.NewHandler(waitingSvc, waitingFolk, putter), campaignService, authService)
		sessionsHandler.SetHeroStrip(waitingStrip(waitingSvc, waitingFolk))
		syncAPIHandler.SetWaiting(&waitingSyncAPI{svc: waitingSvc, folk: waitingFolk, putter: putter})
		go waitingSvc.Run(a.ShutdownCtx)
	} else {
		slog.Warn("waiting plugin degraded: the bell lists only notifications")
	}

	// Rolls: the campaign's roll log behind the header's Table tab. Rolls
	// made at the Table, reported by Foundry, or made by crafting go live to
	// the people each roll's mode lets see it.
	a.registerPlugin(PluginRegistration{
		Slug:     rolls.PluginSlug,
		StaticFS: echo.MustSubFS(rolls.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			{Name: "table", Scripts: []string{"js/table_dice.js", "js/table_nightlog.js", "js/power_roll.js", "js/roll_dice.js", "js/table.js"}},
			// The Table's Rolls, Tonight, Hand and Dice drawn into a players' screen card.
			{Name: "table-leaf", Scripts: []string{"js/table_dice.js", "js/table_nightlog.js", "js/power_roll.js", "js/roll_dice.js", "js/table.js", "js/table_leaf.js"}},
			// The Dice tray card on both screens: the shared game mat and the member's own
			// tray. The art, the 3D stage and the mountable tray are one reusable set (the
			// Foundry module loads the same three); the last file is the card's widget.
			{Name: "dice-tray", Scripts: []string{"js/roll_dice.js", "js/dice_tray_art.js", "js/dice_tray_stage.js", "js/dice_tray_core.js", "js/dice_tray.js"}},
			// The Dice tab on the Customize page.
			{Name: "dice-customize", Scripts: []string{"js/dice_customize.js"}},
		},
	})
	var rollsPower *rollsPowerAdapter     // nil while the roll log is degraded; layers join it later
	var rollLog crafting.RollLog          // nil while the roll log is degraded
	var shopRollLogger armory.ShopRollLog // nil while the roll log is degraded
	// The Workshop's "rolls first" step rolls through the roll log; both are
	// nil while it is degraded, and the step is then not offered.
	var homebrewRolls rollTable
	var homebrewPower rollFirstStats
	// The AI's rolls lookup reads the log; nil while the plugin is degraded.
	var aiRollLog rolls.Service
	if a.PluginHealth.IsHealthy(rolls.PluginSlug) {
		rollsSvc := rolls.NewService(rolls.NewRepository(a.DB), &rollsPublisher{bus: wsEventBus}, &rollsCritAdapter{sys: systemHandler},
			&rollsCharacterAdapter{entities: entityService})
		rollsHandler := rolls.NewHandler(rollsSvc)
		rollsPower = &rollsPowerAdapter{sys: systemHandler, entities: entityService, characters: characterListService}
		rollsHandler.SetPowerRolls(rollsPower)
		// A fate card plays on a power roll: the roll log learns which rolls
		// are one from the system, and the deck service is given the log.
		if p, ok := rollsSvc.(interface{ SetPowerRules(rolls.PowerRulesSource) }); ok {
			p.SetPowerRules(&rollsPowerRulesAdapter{sys: systemHandler})
		}
		if p, ok := rollsSvc.(interface{ SetHeroPower(rolls.HeroPowerSource) }); ok {
			p.SetHeroPower(rollsPower)
		}
		decksBender.bind(rollsSvc)
		homebrewRolls, homebrewPower = rollsSvc, rollsPower
		cutsceneRoll.rolls, cutsceneRoll.power = rollsSvc, rollsPower
		talkRoller.rolls, talkRoller.power, talkHeroes.power = rollsSvc, rollsPower, rollsPower
		aiRollLog = rollsSvc
		rolls.RegisterRoutes(e, rollsHandler, campaignService, authService)
		// The Table's cards and the Dice tray in the Foundry frame's screens.
		if a.PluginHealth.IsHealthy(dmscreen.PluginSlug) {
			rolls.RegisterAppRoutes(notesApp, rollsHandler, authService)
		}
		// The campaign's dice are a "Dice" tab on the Customize page; the
		// campaigns plugin only hosts it, rolls owns what is in it.
		campaignHandler.RegisterCustomizeTab(rolls.CustomizeTabFactory(rollsSvc))
		syncAPIHandler.SetRolls(&rollsSyncAdapter{svc: rollsSvc}, foundryPlayerRepo)
		rollLog = &craftingRollLog{svc: rollsSvc, pages: entityService}
		shopRollLogger = &shopRollLog{svc: rollsSvc}
	} else {
		slog.Warn("rolls plugin degraded — the Table tab's roll log is not available")
	}

	// Counter rolls at a shop (haggle, look closer) and the owner's hidden
	// notes. They throw and log through the roll log when it is up, and exist
	// only while the armory's own tables did.
	if shopRollRepo != nil {
		shopRollSvc := armory.NewShopRollService(armory.ShopRollDeps{
			Repo: shopRollRepo, Rooms: armory.NewShopRoomRepository(a.DB), Stash: stashSvc,
			Shops: &armoryShopCheckerAdapter{svc: entityService}, Rels: &armoryRelationFinderAdapter{svc: relService},
			Listings: &shopSellsAdapter{svc: relService}, Today: shopTodaySvc,
			Rules: &shopTestRulesAdapter{sys: systemHandler}, Sheets: &craftingSheetsAdapter{entities: entityService},
			Log: shopRollLogger,
		})
		armory.RegisterShopRollRoutes(e, armory.NewShopRollHandler(shopRollSvc), campaignService, authService, addonService)
	}

	// Crafting: recipes, crafting tags on Armory items, benches, the
	// campaign's crafting settings, and heroes' projects, which pay and
	// deliver through the Armory. The app, its routes and the character
	// block exist only while its tables migrated.
	a.registerPlugin(PluginRegistration{
		Slug:     crafting.PluginSlug,
		StaticFS: echo.MustSubFS(crafting.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			{Name: "crafting", Scripts: []string{"/static/js/widgets/craft_pictures.js", "js/crafting_lib.js", "js/crafting_recipes.js", "js/crafting_materials.js", "js/crafting_upgrades.js", "js/crafting_benches.js", "js/crafting_book.js", "js/crafting_projects.js", "js/crafting_tray.js", "js/crafting_study.js", "js/crafting_spoils.js", "js/crafting.js"}},
			{Name: "crafting-block", Scripts: []string{"/static/js/widgets/craft_pictures.js", "/static/js/widgets/made_items.js", "/static/js/widgets/craft_results.js", "/static/js/widgets/craft_results_real.js", "js/crafting_lib.js", "js/crafting_tray.js", "js/crafting_turns.js", "js/crafting_block.js"}},
			{Name: "crafting-turn", Scripts: []string{"/static/js/widgets/craft_pictures.js", "/static/js/widgets/made_items.js", "/static/js/widgets/craft_results.js", "/static/js/widgets/craft_results_real.js", "js/crafting_lib.js", "js/crafting_tray.js", "js/crafting_turns.js", "js/crafting_block.js", "js/crafting_turn.js"}},
			{Name: "hero-bench", Scripts: []string{"/static/js/widgets/craft_pictures.js", "/static/js/widgets/made_items.js", "/static/js/widgets/craft_results.js", "/static/js/widgets/craft_results_real.js", "js/crafting_lib.js", "js/crafting_tray.js", "js/crafting_turns.js", "js/crafting_block.js", "js/hero_bench.js"}},
			{Name: "crafting-drops", Scripts: []string{"js/crafting_study.js", "js/crafting_drops.js"}},
			{Name: "crafting-item", Scripts: []string{"/static/js/widgets/craft_pictures.js", "js/crafting_lib.js", "js/crafting_pick.js", "js/crafting_item.js"}},
			{Name: "crafting-recipes-part", Scripts: []string{"/static/js/widgets/craft_pictures.js", "js/crafting_lib.js", "js/crafting_pick.js", "js/crafting_part_more.js", "js/crafting_part.js"}},
		},
	})
	craftingOn := func(ctx context.Context, campaignID string) bool {
		on, err := addonService.IsEnabledForCampaign(ctx, campaignID, crafting.AddonSlug)
		return err == nil && on
	}
	// The Homebrew service is built further down; the hook is filled in then.
	craftingRespites := &craftingRespiteHook{}
	// craftingRolls tells the Workshop of each stored project roll; bound to
	// it below once it exists, and silent while it is degraded.
	craftingRolls := newCraftingStory()
	var craftingListener respiteListener // nil while crafting is degraded
	// The registry saved designs are checked by; crafting adds its kinds here.
	designKinds := newDesignKinds()
	var craftingFights encounters.FightListener
	var aiCrafting records.CraftingAPI    // nil while crafting is degraded
	var craftingWorkshop crafting.Service // nil while crafting is degraded
	if a.PluginHealth.IsHealthy(crafting.PluginSlug) {
		craftingRepo := crafting.NewRepository(a.DB)
		// A recipe's deck roll draws through the decks service; left nil while
		// the decks plugin is degraded, so such a recipe refuses to roll.
		var craftingDecks crafting.DeckDrawer
		if a.PluginHealth.IsHealthy(decks.PluginSlug) {
			craftingDecks = &craftingDeckAdapter{svc: decksSvc, enabled: decksOn}
		}
		craftingSvc := crafting.NewService(craftingRepo,
			&craftingDirectoryAdapter{dir: stashDirectory}, &craftingRulesAdapter{sys: systemHandler},
			crafting.ProjectDeps{
				Store:     craftingRepo.(crafting.ProjectStore),
				Armory:    &craftingArmoryAdapter{stash: stashSvc},
				Spoils:    craftingRepo.(crafting.SpoilStore),
				Pages:     &craftingPagesAdapter{entities: entityService},
				Sheets:    &craftingSheetsAdapter{entities: entityService},
				Tables:    craftingTablesAdapter{svc: rolltables.NewService(rolltables.NewRepository(a.DB))},
				Days:      &craftingDaysAdapter{cal: calendarService},
				Calendar:  &craftingCalendarAdapter{cal: calendarService},
				Respite:   craftingRespites,
				Rolls:     rollLog,
				Items:     &craftingItemMaker{dir: stashDirectory, svc: entityService},
				Layouts:   &craftingLayoutPlacer{svc: entityService},
				Campaigns: &craftingCampaigns{svc: campaignService},
				Packs:     crafting.NewPackStore(a.DB),
				Decks:     craftingDecks,
				Events:    craftingRolls,
				Turns:     &craftingTurnTeller{pages: entityService, bell: sessionsService, bus: wsEventBus},
			})
		craftingHandler := crafting.NewHandler(craftingSvc, &craftingCalendarAdapter{cal: calendarService})
		crafting.RegisterRoutes(e, craftingHandler, campaignService, authService, addonService)
		dmBenches.svc, dmBenches.enabled = craftingSvc, craftingOn
		// The At the benches card of the Foundry frame's DM Screen.
		if a.PluginHealth.IsHealthy(dmscreen.PluginSlug) {
			crafting.RegisterAppRoutes(notesApp, craftingHandler, addonService)
		}
		registerCraftingBlock(blockRegistry, craftingSvc)
		registerCraftingItemBlock(blockRegistry)
		craftingWorkshop = craftingSvc
		dmRespite.crafting, dmRespite.craftingOn = craftingSvc, craftingOn
		exportSvc.SetRecipeExporter(&recipeExportAdapter{svc: craftingSvc})
		exportSvc.SetRecipeImporter(&recipeImportAdapter{svc: craftingSvc})
		craftingListener = &craftingRespiteListener{svc: craftingSvc, enabled: craftingOn}
		craftingFights = &craftingFightListener{svc: craftingSvc, enabled: craftingOn}
		aiCrafting = aiCraftingAdapter{svc: craftingSvc, addons: addonService}
		craftingAPI.attach(craftingSvc)
		stashSvc.SetCraftGate(armoryCraftGate{svc: craftingSvc, enabled: craftingOn})
	} else {
		slog.Warn("crafting plugin degraded — the Crafting app is not available")
	}

	// Tests: montages and other long tests on a page, and how they ended.
	// Built before encounters, whose versions are picked by a test's result.
	encounterPages := &encountersPageAdapter{svc: servedEntities, cards: entities.NewPageCards(a.DB), lists: characterListService, sys: systemHandler}
	var encounterResults encounters.ResultDirectory
	var pageTests pagetests.Service // nil while the Tests block is degraded
	a.registerPlugin(PluginRegistration{
		Slug:     pagetests.PluginSlug,
		StaticFS: echo.MustSubFS(pagetests.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			{Name: "page_tests", Scripts: []string{"js/page_tests.js"}},
		},
	})
	if a.PluginHealth.IsHealthy(pagetests.PluginSlug) {
		testsSvc := pagetests.NewService(pagetests.NewRepository(a.DB), &pageTestsPageAdapter{pages: encounterPages},
			pageTestsCalendar{cal: &questCalendarAdapter{svc: calendarService, addons: addonService}})
		pagetests.RegisterRoutes(e, pagetests.NewHandler(testsSvc), campaignService, authService)
		registerPageTestsBlock(blockRegistry, testsSvc)
		encounterResults = encounterResultsAdapter{svc: testsSvc}
		testsSyncAPI.attach(testsSvc)
		pageTests = testsSvc
	} else {
		slog.Warn("page tests plugin degraded — the Tests block is not available")
	}

	// Table limits: what members privately ask to keep out of the game, and the
	// pause anyone can ask for from the Table without giving a name.
	a.registerPlugin(PluginRegistration{
		Slug:     tablelimits.PluginSlug,
		StaticFS: echo.MustSubFS(tablelimits.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			{Name: "table-limits", Scripts: []string{"js/table_limits.js"}},
		},
	})
	if a.PluginHealth.IsHealthy(tablelimits.PluginSlug) {
		tablelimits.RegisterRoutes(e, tablelimits.NewHandler(tablelimits.NewService(
			tablelimits.NewRepository(a.DB), &tablePausePublisher{bus: wsEventBus})), campaignService, authService)
	} else {
		slog.Warn("table limits plugin degraded — the limits page and the pause are not available")
	}

	// The hex layer's sandstorm follows a test's tally or a region's weather.
	wireHexStorm(hexService, pageTests, calendarService, addonService, placeDirectoryAdapter{pages: entityService})

	// Open questions: something the heroes don't understand, found out layer
	// by layer through tries a player makes for a hero they claimed.
	a.registerPlugin(PluginRegistration{
		Slug:     questions.PluginSlug,
		StaticFS: echo.MustSubFS(questions.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			{Name: "page_questions", Scripts: []string{"js/page_questions.js"}},
		},
	})
	if a.PluginHealth.IsHealthy(questions.PluginSlug) {
		questionsSvc := questions.NewService(questions.NewRepository(a.DB), &questionsPageAdapter{pages: encounterPages},
			questionsCalendar{cal: pageTestsCalendar{cal: &questCalendarAdapter{svc: calendarService, addons: addonService}}},
			questionsHeroes{dir: &craftingDirectoryAdapter{dir: stashDirectory}},
			&craftingSheetsAdapter{entities: entityService}, &craftingRulesAdapter{sys: systemHandler})
		questions.RegisterRoutes(e, questions.NewHandler(questionsSvc), campaignService, authService)
		registerQuestionsBlock(blockRegistry, questionsSvc)
	} else {
		slog.Warn("questions plugin degraded — the Open question block is not available")
	}

	// Transformations: layers on a hero (a vampire's bite, rising as a
	// revenant) that change sheet fields without writing them.
	a.registerPlugin(PluginRegistration{Slug: transformations.PluginSlug})
	var layersSvc transformations.Service // nil while degraded; the AI part is left out then
	if a.PluginHealth.IsHealthy(transformations.PluginSlug) {
		layersSvc = transformations.NewService(transformations.NewRepository(a.DB), &transformationsPageAdapter{pages: encounterPages},
			transformations.WithNotifier(decksLayersNotifier{next: &transformationsLayersPublisher{bus: wsEventBus}, poke: decksWatch.Poke}))
		decksFacts.layers = layersSvc
		if rollsPower != nil {
			rollsPower.layers, rollsPower.addons = layersSvc, addonService
		}
		encounterPages.layers, encounterPages.addons = layersSvc, addonService
		transformations.RegisterRoutes(e, transformations.NewHandler(layersSvc), campaignService, authService, addonService)
		syncAPIHandler.SetLayersReader(&transformationsLayersSyncAdapter{svc: layersSvc, pages: entityService})
		if ts, ok := entityService.(interface{ SetTokenStates(entities.TokenStates) }); ok {
			ts.SetTokenStates(&transformationsTokenStates{svc: layersSvc, addons: addonService})
		}
	} else {
		slog.Warn("transformations plugin degraded — layers on heroes are not available")
	}

	// Card decks: server-side draws and hands, behind the Card decks add-on.
	a.registerPlugin(PluginRegistration{
		Slug:     decks.PluginSlug,
		StaticFS: echo.MustSubFS(decks.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			// deck_effects.js is the hook for what a played card did to a hero
			// (the notice, the marks, Undo); it loads wherever a card does.
			{Name: "deck-cards", Scripts: []string{"js/deck_cards.js", "js/deck_effects.js"}},
			{Name: "deck-workshop", Scripts: []string{"js/deck_cards.js", "js/deck_effects.js", "js/deck_workshop.js"}},
			{Name: "deck-hand", Scripts: []string{"js/deck_cards.js", "js/deck_effects.js", "js/deck_hand.js"}},
		},
	})
	// aiDecks stays nil while the plugin is degraded, so its AI part is left
	// out then, as the transformations' is.
	var aiDecks decks.Service
	if a.PluginHealth.IsHealthy(decks.PluginSlug) {
		aiDecks = decksSvc
		decksHandler := decks.NewHandler(decksSvc)
		decks.RegisterRoutes(e, decksHandler, campaignService, authService, addonService)
		// The Card decks card of the Foundry frame's screens.
		if a.PluginHealth.IsHealthy(dmscreen.PluginSlug) {
			decks.RegisterAppRoutes(notesApp, decksHandler, addonService)
		}
		// Only a healthy plugin is rechecked: without its tables the watcher's
		// pokes do nothing.
		decksWatch.bind(decksSvc)
		decksStory.bindDecks(decksSvc)
		registerDecksBlock(blockRegistry, decksSvc, addonService)
	} else {
		slog.Warn("decks plugin degraded — card decks are not available")
	}

	// Cut scenes: full-screen moments the Director shows chosen players,
	// behind the Cut scenes add-on. aiCutscenes stays nil while the plugin is
	// degraded, so its AI part is left out then.
	a.registerPlugin(PluginRegistration{
		Slug:     cutscenes.PluginSlug,
		StaticFS: echo.MustSubFS(cutscenes.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			{Name: "cutscene-workshop", Scripts: []string{"js/cutscene_timeline.js", "js/cutscene_workshop.js"}},
		},
	})
	var aiCutscenes cutscenes.Service
	if a.PluginHealth.IsHealthy(cutscenes.PluginSlug) {
		aiCutscenes = cutscenesSvc
		cutscenesHandler := cutscenes.NewHandler(cutscenesSvc)
		cutscenes.RegisterRoutes(e, cutscenesHandler, campaignService, authService, addonService)
		// Tonight's "watch again" in the Foundry frame's screens.
		if a.PluginHealth.IsHealthy(dmscreen.PluginSlug) {
			cutscenes.RegisterMemberAppRoutes(notesApp, cutscenesHandler, addonService)
		}
	} else {
		slog.Warn("cutscenes plugin degraded — cut scenes are not available")
	}

	// Homebrew Workshop: saved recipes of parts and When/Then rules. The
	// store and its routes exist only while its table migrated. Features add
	// their parts from their own files (workshop_parts.go), so this block is
	// not edited when one joins.
	homebrewReg := homebrew.NewRegistry()
	var respiteLog testRespites // nil while crafting is degraded
	if craftingWorkshop != nil {
		respiteLog = craftingRespiteLog{svc: craftingWorkshop}
	}
	registerWorkshopParts(homebrewReg, workshopDeps{
		Entities:       entityService,
		FieldRules:     frWorld,
		FieldRuleStore: fieldRulesSvc,
		Health:         a.PluginHealth,
		SystemEntries:  systemEntrySvc,
		SystemState:    systemStateSvc,
		Systems:        systemHandler,
		Trackers:       trackersSvc,
		Respites:       craftingListener,
		Crafting:       craftingWorkshop,
		Decks:          decksStory,
		Rolls:          homebrewRolls,
		PowerRolls:     homebrewPower,
		Rules:          &craftingRulesAdapter{sys: systemHandler},
		Skills:         &craftingSheetsAdapter{entities: entityService},
		Tries:          homebrew.NewTryStore(a.DB),
		RespiteLog:     respiteLog,
		Party:          &homebrewPartyTeller{heroes: entityService, notify: sessionsService},
	})
	a.registerPlugin(PluginRegistration{
		Slug:     homebrew.PluginSlug,
		StaticFS: echo.MustSubFS(homebrew.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			{Name: "homebrew-workshop", Scripts: []string{"js/homebrew_workshop.js"}},
			{Name: "homebrew-drawer", Scripts: []string{"js/homebrew_drawer.js"}},
			{Name: "homebrew-asks", Scripts: []string{"js/homebrew_asks.js"}},
		},
	})
	// workshopWorld hears the calendar and the fights for the Workshop's rules;
	// nil while the Workshop is degraded.
	var workshopWorld *homebrewWorld
	// aiWorkshop is the Workshop's store for the AI tools; nil while the
	// plugin is degraded.
	var aiWorkshop homebrew.Service
	if a.PluginHealth.IsHealthy(homebrew.PluginSlug) {
		homebrewSvc := homebrew.NewService(homebrew.NewRepository(a.DB), homebrewReg, &recipePlacements{entities: entityService},
			homebrew.NewRunStore(a.DB), homebrew.WithAskPeople(&homebrewAskPeople{svc: campaignService}),
			homebrew.WithBell(&homebrewAskBell{notify: sessionsService}), homebrew.WithLive(&homebrewAskLive{bus: wsEventBus}),
			homebrew.WithPlayers(&homebrewScopePlayers{entities: entityService}), homebrew.WithTries(homebrew.NewTryStore(a.DB)),
			homebrew.WithPages(&homebrewPageNames{entities: entityService}))
		go homebrew.SweepStuckRuns(a.ShutdownCtx, homebrewSvc)
		homebrewHandler := homebrew.NewHandler(homebrewSvc)
		homebrew.RegisterRoutes(e, homebrewHandler, campaignService, authService)
		// The Homebrew card of the Foundry frame's DM Screen.
		if a.PluginHealth.IsHealthy(dmscreen.PluginSlug) {
			homebrew.RegisterAppRoutes(notesApp, homebrewHandler)
		}
		homebrewAskAPI.attach(homebrewSvc)
		workshopWorld = &homebrewWorld{homebrew: homebrewSvc, owner: (&dmNotesAdapter{members: campaignService}).ownerID,
			spawn: func(f func()) { go f() }}
		workshopWorld.story, _ = calendarService.(calendar.DayStoryTeller)
		// A rule can follow the main calendar's moons and event rolls.
		if l, ok := calendarService.(interface {
			SetDayMoveListener(calendar.DayMoveListener)
		}); ok {
			l.SetDayMoveListener(workshopWorld)
		}
		aiWorkshop = homebrewSvc
		// Recipes join the Store only while the Workshop is up; without it
		// the kind is unknown and the Store refuses it.
		designKinds.Register(homebrewRecipeKind, homebrewStoreKind{svc: homebrewSvc, members: campaignService})
		craftingRespites.homebrew = homebrewSvc
		dmRespite.homebrew = homebrewSvc
		craftingRolls.bindHomebrew(homebrewSvc)
		decksStory.bindHomebrew(homebrewSvc)
		cardRules.bind(homebrewSvc)
		// A saved recipe is placed with the Customizer only while the
		// block that shows it exists.
		if trackersSvc != nil {
			widgetLister.recipes = homebrewSvc
			// A tracker a recipe keeps sets off that recipe's rules.
			if l, ok := trackersSvc.(interface{ SetChangeListener(trackers.ChangeListener) }); ok {
				l.SetChangeListener(&trackerRules{svc: homebrewSvc})
			}
		}
	} else {
		slog.Warn("homebrew plugin degraded — the Homebrew Workshop is not available")
	}

	// Encounters: fights planned on a page, loaded in Foundry or run on the
	// DM Screen's Fight tab.
	a.registerPlugin(PluginRegistration{
		Slug:     encounters.PluginSlug,
		StaticFS: echo.MustSubFS(encounters.StaticAssetsFS, "static"),
		Widgets: []PluginWidget{
			{Name: "encounters", Scripts: []string{"js/creature_fold.js", "js/encounters.js"}},
			{Name: "encounter-run", Scripts: []string{"js/creature_fold.js", "js/encounter_run.js"}},
			{Name: "encounter-try", Scripts: []string{"js/creature_fold.js", "js/encounter_run.js", "js/encounter_try.js"}},
		},
	})
	// The log of played fights; nil while the plugin is degraded.
	var fightLog encounters.FightRecordService
	if a.PluginHealth.IsHealthy(encounters.PluginSlug) {
		encounterSvc := encounters.NewService(encounters.NewRepository(a.DB), encounterPages, encounterResults)
		encounterAPI.attach(encounterSvc)
		fightLog = encounters.NewFightRecordService(encounters.NewFightRecordRepository(a.DB))
		encounterAPI.attachFights(fightLog)
		dmFight.svc = encounterSvc
		waitingFightsSrc.attach(encounterSvc)
		encounters.RegisterRoutes(e, encounters.NewHandler(encounterSvc), campaignService, authService)
		runSvc := encounters.NewRunService(encounters.NewRunRepository(a.DB), encounterSvc, encounterPages)
		// Scenes show things to players: pages they may open, NPCs the
		// Reveal card can un-hide, and the DM's notes.
		scenes := &encountersSceneAdapter{
			members: campaignService, svc: entityService, cards: entities.NewPageCards(a.DB),
			reveal: &dmHiddenAdapter{entities: entityService, lists: characterListService},
			hub:    wsHub,
		}
		if d, ok := encounterSvc.(interface {
			SetSceneDirectory(encounters.SceneDirectory)
		}); ok {
			d.SetSceneDirectory(scenes)
		}
		if d, ok := encounterSvc.(interface {
			SetMonsterDirectory(encounters.MonsterDirectory)
		}); ok {
			d.SetMonsterDirectory(encountersMonsterAdapter{repo: foundryMonsterRepo, matcher: foundryMatcher})
		}
		if r, ok := runSvc.(interface {
			SetShowing(encounters.SceneDirectory, encounters.ShownRepository, encounters.ShowPublisher)
		}); ok {
			r.SetShowing(scenes, encounters.NewShownRepository(a.DB), &encountersShowPublisher{bus: wsEventBus})
		}
		// A DM's other screens read the fight again when it changes.
		if r, ok := runSvc.(interface{ SetChangeListener(func(string)) }); ok {
			r.SetChangeListener(func(campaignID string) { publishFightChanged(wsEventBus, campaignID) })
		}
		// A fight that ends is kept in the fight log.
		if r, ok := runSvc.(interface {
			SetFightRecords(encounters.FightRecordService)
		}); ok {
			r.SetFightRecords(fightLog)
		}
		// A fight that ends drops its defeated creatures' spoils.
		if l, ok := runSvc.(interface {
			SetFightListener(encounters.FightListener)
		}); ok && craftingFights != nil {
			l.SetFightListener(craftingFights)
		}
		// A fight that is over, here or in Foundry, sets off the Workshop's
		// rules for the creatures that died and the ones that waited for it.
		if workshopWorld != nil {
			for _, svc := range []any{runSvc, fightLog} {
				if l, ok := svc.(interface {
					SetOverListener(encounters.OverListener)
				}); ok {
					l.SetOverListener(workshopWorld)
				}
			}
		}
		// A fight that starts deals each hero their fate cards.
		if l, ok := runSvc.(interface {
			SetStartListener(encounters.StartListener)
		}); ok && a.PluginHealth.IsHealthy(decks.PluginSlug) {
			l.SetStartListener(&decksFightDeal{svc: decksSvc, on: decksOn})
		}
		playerFight.run = runSvc
		runHandler := encounters.NewRunHandler(runSvc)
		encounters.RegisterRunRoutes(e, runHandler, campaignService, authService)
		// Practice fights: their own table and service, wired to no listener,
		// change hook or publisher, so a practice reaches no one else. The
		// run repository is passed only to read the pools a fight starts from.
		practiceSvc := encounters.NewPracticeService(encounters.NewPracticeRepository(a.DB),
			encounters.NewRunRepository(a.DB), encounterSvc, encounterPages)
		encounters.RegisterPracticeRoutes(e, encounters.NewPracticeHandler(practiceSvc), campaignService, authService)
		// The Fight tab of the Foundry frame's DM Screen.
		if a.PluginHealth.IsHealthy(dmscreen.PluginSlug) {
			encounters.RegisterRunAppRoutes(notesApp, runHandler)
			dmScreenHandler.SetPageTeller(dmPageTeller{run: runSvc})
		}
	} else {
		slog.Warn("encounters plugin degraded — routes not registered")
	}

	// Ending a game night reads the fights, tests and rolls of its evening, so
	// it is wired once all three exist. The handler answers 404 without it.
	eveningSyncAPI.evenings = sessions.NewEveningService(nightEntries, sessionsService,
		sessions.NewNightLineRepository(a.DB), sessions.NewEveningRepository(a.DB),
		eveningSource{fights: fightLog, tests: pageTests, rolls: aiRollLog})
	sessionsHandler.SetEveningService(eveningSyncAPI.evenings)

	// AI Import's record kinds and lookups: the features beyond pages it may
	// write and read. Wired here, after the rulebook and rolling tables exist.
	// Kinds register from their own files (ai_kinds.go), so this block is not
	// edited when one is added.
	// The monster list lives in syncapi's table, so the AI reads it only
	// while that plugin's migrations are healthy.
	var aiFoundryMonsters syncapi.FoundryMonsterRepository
	var aiFoundryMatcher *syncapi.FoundryMatcher
	if a.PluginHealth.IsHealthy("syncapi") {
		aiFoundryMonsters, aiFoundryMatcher = foundryMonsterRepo, foundryMatcher
	}
	// The scenes the campaign's Foundry world reports, for the AI's
	// `scenes` lookup.
	var aiFoundryScenes records.FoundryScenesAPI
	if a.PluginHealth.IsHealthy("syncapi") {
		aiFoundryScenes = aiFoundryScenesAdapter{repo: syncapi.NewFoundrySceneRepository(a.DB)}
	}
	// Item looks live in the armory's own migration; while it is degraded
	// the AI neither reads nor writes them.
	var aiItemLooks records.ItemLooksAPI
	if a.PluginHealth.IsHealthy(armory.AddonSlug) {
		aiItemLooks = aiItemLooksAdapter{svc: itemLookService, names: lookPages}
	}
	var aiShopLooks records.ShopLooksAPI
	if a.PluginHealth.IsHealthy(armory.AddonSlug) {
		aiShopLooks = aiShopLooksAdapter{rooms: shopRoomService, fronts: shopStreetService, today: shopTodaySvc}
	}
	// Saved designs: the campaign library and its sharing. The kind registry is
	// the seam features add their design kinds to; the AI sees the library only
	// while the plugin's tables are up.
	var aiDesigns records.DesignsAPI
	if a.PluginHealth.IsHealthy(designs.PluginSlug) {
		// Package designs are validated by the same kinds as saved ones.
		systems.SetDesignKinds(designKindChecker{kinds: designKinds})
		designsSvc := designs.NewService(designs.NewRepository(a.DB), designsDirectory{svc: campaignService}, designKinds, designsPackageSource{})
		designsGallery := designs.NewGalleryService(designs.NewRepository(a.DB), designs.NewGalleryRepository(a.DB), designsDirectory{svc: campaignService}, designKinds, galleryUserNames{auth: authService})
		galleryHandler := designs.NewGalleryHandler(designsGallery, adminActivity)
		designs.RegisterRoutes(e, designs.NewHandler(designsSvc), galleryHandler, campaignService, authService)
		designs.RegisterAdminRoutes(adminGroup, galleryHandler)
		aiDesigns = aiDesignsAdapter{svc: designsSvc, gallery: designsGallery}
	} else {
		slog.Warn("designs plugin degraded — routes not registered")
	}
	var aiTimelines timeline.TimelineService
	if a.PluginHealth.IsHealthy(timeline.PluginSlug) {
		aiTimelines = timelineSvc
	}
	aiWiring := newAIDeps(aiDeps{
		AuditLog:        (&aiWorkspaceAuditAdapter{svc: auditService}).LogCampaignEvent,
		HistoryAI:       historyAI,
		SheetHistory:    sheetHistorySvc,
		FightLog:        fightLog,
		RollLog:         aiRollLog,
		SystemState:     systemStateSvc,
		Calendar:        calendarService,
		Campaigns:       campaignService,
		CharacterChoice: characterChoiceSvc,
		DMScreen:        dmScreenSvc,
		Drawings:        drawingService,
		Hexes:           hexService,
		Encounters:      encounterAPI.svc,
		Entities:        aiPageNames{entityService},
		TokenPictures:   aiTokenPics,
		FieldRules:      fieldRulesSvc,
		Folders:         folderService,
		Health:          a.PluginHealth,
		Maps:            mapsService,
		Notes:           noteSvc,
		PlayerNotes:     entityNotesService,
		NoteAccess:      aiNoteAccessAPI,
		Addons:          addonService,
		AddonLister:     &addonListerAdapter{svc: addonService},
		PageBlocks:      pageBlocksSvc,
		Quests:          aiQuests,
		Boards:          aiBoards,
		Relations:       relService,
		RollTables:      rollTablesSvc,
		Sessions:        sessionsService,
		AccountZone: func(ctx context.Context, userID string) string {
			zones, err := authService.GetTimezonesByIDs(ctx, []string{userID})
			if err != nil {
				return ""
			}
			return zones[userID]
		},
		SystemEntries:   systemEntrySvc,
		ChoiceRules:     choiceRuleSvc,
		Systems:         systemHandler,
		Tags:            tagService,
		PageLayouts:     pageLayoutService,
		SavedLayouts:    layoutPresetService,
		PageTemplates:   contentTemplateService,
		PageTests:       pageTests,
		Trackers:        trackersSvc,
		FoundryMonsters: aiFoundryMonsters,
		FoundryMatcher:  aiFoundryMatcher,
		FoundryScenes:   aiFoundryScenes,
		AIAsks:          aiAsks,
		ArmoryRequests:  dmSources.Requests,
		ItemLooks:       aiItemLooks,
		Crafting:        aiCrafting,
		ShopLooks:       aiShopLooks,
		Carried:         aiCarriedAdapter{stash: stashSvc, dir: stashDirectory, addons: addonService},
		Designs:         aiDesigns,
		Layers:          layersSvc,
		Decks:           aiDecks,
		Cutscenes:       aiCutscenes,
		Workshop:        aiWorkshop,
		PageCards:       entities.NewPageCards(a.DB),
		Mysteries:       mysterySrc.svc,
		HeroThreads:     heroThreadSrc.svc,
		WorldTurn:       turnSrc.svc,
		Timelines:       aiTimelines,
		LookDrafts:      customizeDrafts,
		FieldSwitch: aiFieldSwitchAdapter{
			owner:  aiMenuAdapter{campaigns: campaignService, types: entityService},
			offers: fieldSwitchOffers, svc: fieldSwitchService,
		},
	})
	aiRegistry := records.NewRegistry(aiKinds(aiWiring)...)
	aiWorkspaceHandler.SetRecords(aiRegistry)
	if a.PluginHealth.IsHealthy(rolltables.PluginSlug) {
		aiWorkspaceRenderer.RollTables = aiRollTableNames{tables: aiRollTablesAdapter{rollTablesSvc}}
	}
	aiWorkspaceLookups := aiLookups(aiWiring, aiRegistry)
	aiWorkspaceHandler.SetLookups(aiWorkspaceLookups)
	aiWorkspaceHandler.SetFeatureGate(aiFeatureGate(addonService))
	if aiConnectorEndpoint != nil {
		aiConnectorEndpoint.SetLookups(aiWorkspaceLookups)
	}

	// Late-bind the entity_notes notifier now that wsEventBus exists.
	// The service was constructed earlier with a holder.Notify reference;
	// setting holder.bus here makes future mutations broadcast over WS.
	entityNotesNotifier.bus = wsEventBus
	effectLooksNotifier.bus = wsEventBus
	decksLive.bus = wsEventBus
	cutsceneLive.bus = wsEventBus
	levelUpLive.bus = wsEventBus
	sessions.ConfigureBellRinger(sessionsService, &bellRinger{bus: wsEventBus})
	handLive.bus = wsEventBus
	cutsceneFoundry.bus = wsEventBus

	mapEvents := newMapEventPublisher(wsEventBus, drawingService)
	drawingService.SetEventPublisher(mapEvents)
	mapEvents.holders = mapsService
	drawingService.SetMapLookup(func(ctx context.Context, mapID string) (string, error) {
		m, err := mapsService.GetMap(ctx, mapID)
		if err != nil {
			return "", err
		}
		return m.CampaignID, nil
	})
	// The per-map "who can draw" gate is read from the map's display settings.
	// Wired here (not in NewDrawingService) so the drawing service never needs
	// the map repository itself.
	drawingService.SetDrawPolicyLookup(func(ctx context.Context, mapID string) (string, error) {
		m, err := mapsService.GetMap(ctx, mapID)
		if err != nil {
			return "", err
		}
		return m.DrawWho(), nil
	})
	drawingService.SetMapFrameLookup(func(ctx context.Context, mapID string) (int, int, error) {
		m, err := mapsService.GetMap(ctx, mapID)
		if err != nil {
			return 0, 0, err
		}
		return m.ImageWidth, m.ImageHeight, nil
	})
	drawingService.SetMediaVerifier(&mapMediaVerifierAdapter{svc: mediaService})
	mapsService.SetMediaVerifier(&mapMediaVerifierAdapter{svc: mediaService})
	// Idempotent boot sweep: a map picture stored before the write paths
	// checked the file's campaign is cleared if it names another campaign's.
	if n, err := maps.ClearForeignPictures(context.Background(), maps.NewPictureRefStore(a.DB), &mapMediaVerifierAdapter{svc: mediaService}); err != nil {
		slog.Error("maps: foreign picture sweep failed; some map pictures may still name another campaign's file", slog.Any("error", err))
	} else if n > 0 {
		slog.Warn("maps: foreign picture sweep cleared pictures", slog.Int("cleared", n))
	}
	mapsService.SetEventPublisher(mapEvents)
	wireHexFog(mapsService, drawingService, mapEvents, hexService)
	hexService.SetPictures(maps.NewHexPictures(drawingService))
	hexService.SetMapLookup(func(ctx context.Context, mapID string) (string, error) {
		m, err := mapsService.GetMap(ctx, mapID)
		if err != nil {
			return "", err
		}
		return m.CampaignID, nil
	})
	// Painting terrain is drawing on the map, so it follows the same gate.
	hexService.SetDrawPolicyLookup(func(ctx context.Context, mapID string) (string, error) {
		m, err := mapsService.GetMap(ctx, mapID)
		if err != nil {
			return "", err
		}
		return m.DrawWho(), nil
	})

	// --- Plugin Static Assets ---
	// Mount each registered plugin's static assets at /static/plugins/<slug>/.
	// Must run AFTER all plugins have called a.registerPlugin() above.
	a.mountPluginStatic()

	// Hash the vendored files from the same mounts, so the sync API reports
	// what this deploy serves rather than what the repo manifest says.
	var vendoredPaths []string
	for _, va := range foundry_vtt.VendoredAssets() {
		vendoredPaths = append(vendoredPaths, va.Path)
	}
	vendoredAssets.SetAssets(a.hashVendoredAssets(vendoredPaths))

	// A wiring mistake leaves only the widgets it names unloaded, so it is
	// logged rather than stopping the site.
	m, err := buildWidgetManifest(coreWidgets, a.registeredPlugins, layouts.AssetURL)
	if err != nil {
		slog.Error("on-sight widget manifest", slog.Any("error", err))
	}
	widgetScripts = m
}

// calendarViewScripts is the calendar page's code in load order. The first
// six publish what calendar_view.js and calendar_editor.js call; the editor
// comes last because it reads calendar_view.js's globals as it runs, and it
// attaches itself to a calendar already mounted.
var calendarViewScripts = []string{
	"/static/js/widgets/calendar_era_blend.js",
	"/static/js/widgets/calendar_game_night.js",
	"/static/js/widgets/calendar_rule.js",
	"/static/js/widgets/calendar_event_sky.js",
	"/static/js/widgets/calendar_event_drawer.js",
	"/static/js/widgets/calendar_weather_sheet.js",
	"/static/js/widgets/calendar_view.js",
	"/static/js/widgets/calendar_editor.js",
}

// editorScripts is what the page editor is built from, in load order: TipTap
// first, the slash menu before the parts that add a command to it. The jot,
// journal and note widgets write with the same parts.
var editorScripts = []string{
	"/static/vendor/tiptap-bundle.min.js",
	"/static/js/widgets/editor_mention.js",
	"/static/js/widgets/editor_notelink.js",
	"/static/js/widgets/editor_scene.js",
	"/static/js/widgets/editor_secret.js",
	"/static/js/widgets/editor_autolink.js",
	"/static/js/widgets/editor_slash.js",
	"/static/js/widgets/editor_outline.js",
	"/static/js/widgets/editor_image.js",
	"/static/js/widgets/editor_rolltable.js",
	"/static/js/widgets/editor_diagram.js",
	"/static/js/widgets/editor_phone.js",
}

// withEditor lists the editor's parts, then a widget's own scripts.
func withEditor(scripts ...string) []string {
	return append(slices.Clone(editorScripts), scripts...)
}

// skyScripts draw the campaign's sky, in load order: the world's clock and
// palette, the weathers, the moons and events, the plain 2D sky, then the
// realistic one (its shaders, the shared graphics context, what to paint,
// how to paint it) and the pane that holds them all.
var skyScripts = []string{
	"/static/js/widgets/sky_world.js",
	"/static/js/widgets/sky_looks.js",
	"/static/js/widgets/sky_moon.js",
	"/static/js/widgets/sky_events.js",
	"/static/js/widgets/sky_2d.js",
	"/static/js/widgets/sky_shaders.js",
	"/static/js/widgets/gl_shared.js",
	"/static/js/widgets/sky_real.js",
	"/static/js/widgets/sky_gl.js",
	"/static/js/widgets/sky_pane.js",
}

// headerSkyScript paints the sky across the header and in a shop's window.
const headerSkyScript = "/static/js/widgets/header_sky.js"

// withSky lists the sky's parts, then a widget's own scripts.
func withSky(scripts ...string) []string {
	return append(slices.Clone(skyScripts), scripts...)
}

// coreWidgets are the on-sight widgets whose scripts live under
// /static/js/widgets/ rather than in a plugin: each loads on the first page
// that mounts it (ADR-063). Helpers come first, the registering script last.
var coreWidgets = []PluginWidget{
	// The page editor draws its preview with the book's own renderer
	// (window.ChronicleRulebook), so the book's script comes first.
	{Name: "rulebook", Scripts: []string{"/static/js/widgets/rulebook.js"}},
	{Name: "rulebook-editor", Scripts: []string{"/static/js/widgets/rulebook.js", "/static/js/widgets/rulebook_editor.js"}},
	// The calendar and the look page ask for these two when they show a sky.
	{Name: "sky-pane", Scripts: skyScripts},
	{Name: "header-sky", Scripts: withSky(headerSkyScript)},
	{Name: "discover-sky", Scripts: []string{"/static/js/widgets/discover_sky.js"}},
	{Name: "campaign-leave", Scripts: []string{"/static/js/widgets/campaign_leave.js"}},
	{Name: "account-campaign", Scripts: []string{"/static/js/widgets/account_campaign.js"}},
	{Name: "invitation-time", Scripts: []string{"/static/js/widgets/invitation_time.js"}},
	{Name: "calendar_event_roll", Scripts: []string{"/static/js/widgets/calendar_event_roll.js"}},
	{Name: "editor", Scripts: withEditor("/static/js/widgets/editor.js")},
	{Name: "journal", Scripts: withEditor("/static/js/widgets/journal_list.js", "/static/js/widgets/journal.js")},
	{Name: "permissions", Scripts: []string{"/static/js/widgets/permissions.js"}},
	{Name: "groups", Scripts: []string{"/static/js/widgets/groups.js"}},
	{Name: "relation-graph", Scripts: []string{"/static/js/widgets/relation_graph.js"}},
	{Name: "db-explorer", Scripts: []string{"/static/js/widgets/db_explorer.js"}},
	{Name: "entity-posts", Scripts: withEditor("/static/js/widgets/entity_posts.js")},
	// The bell slides out what it rings for through arrivals.js.
	{Name: "notification-bell", Scripts: []string{"/static/js/arrivals.js", "/static/js/widgets/notification_bell.js"}},
	// "Waiting for you": on the bell, the DM Screen and its own page.
	{Name: "waiting-list", Scripts: []string{"/static/js/widgets/waiting_list.js"}},
	{Name: "empty-parts", Scripts: []string{"/static/js/widgets/empty_parts.js"}},
	{Name: "page-live", Scripts: []string{"/static/js/widgets/page_live.js"}},
	{Name: "picture-crop", Scripts: []string{"/static/js/widgets/picture_crop.js"}},
	{Name: "cutscene-stage", Scripts: []string{"/static/js/widgets/cutscene_stage.js"}},
	{Name: "npc-talk", Scripts: []string{"/static/js/widgets/npc_talk.js"}},
	// The talk's screens, and the same tools as a box on the NPC's page.
	{Name: "npc-talk-box", Scripts: []string{"/static/js/widgets/npc_talk_view.js"}},
	{Name: "levelup-arrival", Scripts: []string{"/static/js/widgets/levelup_arrival.js"}},
	{Name: "raised-hand", Scripts: []string{"/static/js/widgets/raised_hand.js"}},
	{Name: "player-cards", Scripts: []string{"/static/js/widgets/player_cards.js"}},
	{Name: "entity-notes", Scripts: withEditor("/static/js/widgets/entity_notes.js")},
	{Name: "notes", Scripts: []string{"/static/js/widgets/notes.js"}},
	{Name: "jot-capture", Scripts: []string{"/static/js/widgets/jot_capture.js"}},
	{Name: "entity_manager", Scripts: []string{"/static/js/chip_ink.js", "/static/js/widgets/entity_manager.js"}},
	{Name: "tag-picker", Scripts: []string{"/static/js/chip_ink.js", "/static/js/widgets/tag_picker.js"}},
	{Name: "transaction_log", Scripts: []string{"/static/js/widgets/transaction_log.js"}},
	{Name: "bulk-actions", Scripts: []string{"/static/js/widgets/bulk_actions.js"}},
	{Name: "ai-export", Scripts: []string{"/static/js/widgets/ai_export.js"}},
	{Name: "diag-picker", Scripts: []string{"/static/js/widgets/diag_picker.js"}},
	{Name: "import-sheet-check", Scripts: []string{"/static/js/widgets/import_sheet_check.js"}},
	{Name: "ai-import-review", Scripts: []string{"/static/js/widgets/ai_import_review.js"}},
	// A token row on the review is drawn with the token maker's own frames,
	// which the widget loads through Chronicle.tokenMaker on first sight.
	{Name: "ai-token-preview", Scripts: []string{"/static/js/widgets/ai_token_preview.js"}},
	// The picture of a hex map on the review is drawn with the map page's own
	// art and line code, so its widget loads them first.
	{Name: "hex-map-preview", Scripts: []string{
		"/static/plugins/" + maps.PluginSlug + "/js/map_hex_look.js",
		"/static/plugins/" + maps.PluginSlug + "/js/map_hex_art.js",
		"/static/js/widgets/hex_map_preview.js",
	}},
	{Name: "ai-chip", Scripts: []string{"/static/js/widgets/ai_chip.js"}},
	{Name: "mini-bar-chart", Scripts: []string{"/static/js/widgets/mini_bar_chart.js"}},
	{Name: "surface-demo", Scripts: []string{"/static/js/widgets/surface_demo.js"}},
	{Name: "impact_tree", Scripts: []string{"/static/js/widgets/impact_tree.js"}},
	{Name: "attributes", Scripts: []string{"/static/js/widgets/sheet_marks.js", "/static/js/widgets/attributes.js"}},
	{Name: "entity-type-editor", Scripts: []string{"/static/js/widgets/entity_type_editor.js"}},
	{Name: "customize-look", Scripts: []string{"/static/js/chip_ink.js", "/static/js/kit_try.js", "/static/js/look_kit_frame.js", "/static/js/widgets/customize_look.js"}},
	{Name: "customize-shell", Scripts: []string{"/static/js/find_palette.js", "/static/js/widgets/customize_shell.js"}},
	{Name: "customize-categories", Scripts: []string{"/static/js/widgets/customize_categories.js"}},
	{Name: "customize-templates", Scripts: []string{"/static/js/widgets/customize_templates.js"}},
	{Name: "customize-page-editor", Scripts: []string{"/static/js/widgets/widget_pictures.js", "/static/js/widgets/customize_page_editor.js"}},
	{Name: "site-look", Scripts: []string{"/static/js/widgets/site_look.js"}},
	{Name: "checkup", Scripts: []string{"/static/js/widgets/checkup.js"}},
	{Name: "player-view", Scripts: []string{"/static/js/widgets/player_view.js"}},
	{Name: "topbar-tools", Scripts: []string{"/static/js/widgets/topbar_tools.js"}},
	{Name: "customize-brush", Scripts: []string{"/static/js/kit_try.js", "/static/js/widgets/customize_brush.js"}},
	{Name: "put-on-page", Scripts: []string{"/static/js/widgets/put_on_page.js"}},
	{Name: "page-editor", Scripts: []string{"/static/js/widgets/page_editor.js"}},
	{Name: "page-tabs", Scripts: []string{"/static/js/widgets/page_tabs.js"}},
	{Name: "era-pages", Scripts: []string{"/static/js/widgets/era_pages.js"}},
	{Name: "dm-screen", Scripts: []string{"/static/js/widgets/dm_sheet.js", "/static/js/widgets/dm_levelup.js", "/static/js/widgets/dm_respite.js", "/static/js/widgets/dm_layout.js", "/static/js/widgets/dm_arrange.js", "/static/js/widgets/dm_screen.js"}},
	{Name: "level-up-story", Scripts: []string{"/static/js/widgets/level_up_story.js"}},
	{Name: "store", Scripts: []string{"/static/js/widgets/store.js"}},
	{Name: "tile", Scripts: []string{"/static/js/widgets/tile.js"}},
	{Name: "roll-tables-page", Scripts: []string{"/static/js/widgets/roll_tables_page.js"}},
	{Name: "shop_good_note", Scripts: []string{"/static/js/widgets/shop_good_note.js"}},
	{Name: "shop_inventory", Scripts: []string{"/static/js/widgets/shop_stock_gen.js", "/static/js/widgets/shop_stock_fill.js", "/static/js/widgets/shop_inventory.js"}},
	{Name: "hero-pack", Scripts: []string{"/static/js/widgets/craft_pictures.js", "/static/js/widgets/made_items.js", "/static/js/widgets/craft_results.js", "/static/js/widgets/craft_results_real.js", "/static/js/widgets/hero_pack.js"}},
	{Name: "hero-log", Scripts: []string{"/static/js/widgets/hero_log.js"}},
	// The street reads the calendar's hour and weather with the sky's own code.
	{Name: "shop_street", Scripts: withSky("/static/js/widgets/shop_facades.js", "/static/js/widgets/shop_storefront_architecture.js", "/static/js/widgets/shop_storefront.js", "/static/js/widgets/shop_front_painted.js", "/static/js/widgets/shop_room_live.js", "/static/js/widgets/shop_street.js")},
	{Name: "item_look", Scripts: []string{"/static/js/widgets/item_look_fx.js", "/static/js/widgets/item_look.js"}},
	{Name: "shop_room", Scripts: withSky(headerSkyScript, "/static/js/widgets/craft_pictures.js", "/static/js/widgets/made_items.js", "/static/js/widgets/shop_room_icons.js", "/static/js/widgets/shop_room_paper.js", "/static/js/widgets/shop_room_counter.js", "/static/js/widgets/shop_room_long.js", "/static/js/widgets/shop_room_live.js", "/static/js/widgets/shop_room_parts_strange.js", "/static/js/widgets/shop_room_parts_trades.js", "/static/js/widgets/shop_room_parts_places.js", "/static/js/widgets/shop_room_parts_buildings.js", "/static/js/widgets/design_library.js", "/static/js/widgets/design_library_gallery.js", "/static/js/widgets/design_library_suggest.js", "/static/js/widgets/shop_room_builder.js", "/static/js/widgets/shop_room_bays.js", "/static/js/widgets/shop_room_keeper.js", "/static/js/widgets/shop_rolls.js", "/static/js/widgets/shop_room_phone.js", "/static/js/widgets/shop_room.js")},
	{Name: "design_library", Scripts: []string{"/static/js/widgets/design_library.js"}},
	{Name: "design_gallery_admin", Scripts: []string{"/static/js/widgets/design_gallery_admin.js"}},
	{Name: "craft_moment_look", Scripts: []string{"/static/js/widgets/item_look_fx.js", "/static/js/widgets/craft_rules_stage.js", "/static/js/widgets/craft_moment_look.js"}},
	{Name: "craft_bench", Scripts: withSky("/static/js/widgets/craft_pictures.js", "/static/js/widgets/craft_scene.js", "/static/js/widgets/craft_desk.js", "/static/js/widgets/craft_journal.js", "/static/js/widgets/craft_bench_editor.js", "/static/js/widgets/craft_moments.js", "/static/js/widgets/craft_bench.js")},
	{Name: "craft_paint", Scripts: withSky("/static/js/widgets/craft_paint.js", "/static/js/widgets/craft_paint_forge.js", "/static/js/widgets/craft_paint_stage.js")},
	{Name: "craft_rules", Scripts: []string{"/static/js/widgets/sky_world.js", "/static/js/widgets/item_look_fx.js", "/static/js/widgets/craft_rules_logic.js", "/static/js/widgets/craft_rules_stage.js", "/static/js/widgets/craft_rules_editor.js", "/static/js/widgets/craft_rules_looks.js", "/static/js/widgets/craft_rules_more.js", "/static/js/widgets/craft_rules.js"}},
	{Name: "rules-page", Scripts: []string{"/static/js/widgets/rules_director.js", "/static/js/widgets/rules_page.js"}},
}

// journalCharacterAdapter adapts EntityService to notes.CharacterLister: the
// characters a player has claimed, most recently played first.
type journalCharacterAdapter struct {
	svc entities.EntityService
}

// ClaimedCharacters lists userID's characters in the campaign.
func (a *journalCharacterAdapter) ClaimedCharacters(ctx context.Context, campaignID, userID string) ([]notes.ClaimedCharacter, error) {
	if userID == "" {
		return nil, nil
	}
	owned, err := a.svc.ListByOwner(ctx, campaignID, userID)
	if err != nil {
		return nil, err
	}
	out := make([]notes.ClaimedCharacter, 0, len(owned))
	for _, e := range owned {
		out = append(out, notes.ClaimedCharacter{ID: e.ID, Name: e.Name, TypeName: e.TypeName})
	}
	return out, nil
}

// nightJournalAdapter adapts the notes widget to sessions.NightJournal. A
// member's game-night entries go in a "Game nights" folder of their own,
// made with the first entry; its id is fixed per member, so a renamed or
// moved folder keeps receiving them.
type nightJournalAdapter struct {
	svc notes.NoteService
}

// nightFolderNamespace seeds each member's Game nights folder id.
var nightFolderNamespace = uuid.MustParse("5e0c1f4a-2b7d-4c39-9a61-3f8e2d7b4c10")

// nightFolderTitle is the folder's name when it is made.
const nightFolderTitle = "Game nights"

func (a *nightJournalAdapter) CreateEntry(ctx context.Context, campaignID string, v permissions.Viewer, id, title string) error {
	if done, err := a.exists(ctx, id); done || err != nil {
		return err
	}
	folder, err := a.folder(ctx, campaignID, v)
	if err != nil {
		return err
	}
	if _, err := a.svc.Create(ctx, campaignID, v, notes.CreateNoteRequest{ID: id, Title: title, ParentID: &folder}); err != nil {
		// Another load made it a moment ago (duplicate key).
		if done, _ := a.exists(ctx, id); done {
			return nil
		}
		return err
	}
	return nil
}

// folder returns the member's Game nights folder, making it when missing.
func (a *nightJournalAdapter) folder(ctx context.Context, campaignID string, v permissions.Viewer) (string, error) {
	id := uuid.NewSHA1(nightFolderNamespace, []byte(campaignID+"\x00"+v.UserID())).String()
	if done, err := a.exists(ctx, id); done || err != nil {
		return id, err
	}
	if _, err := a.svc.Create(ctx, campaignID, v, notes.CreateNoteRequest{ID: id, Title: nightFolderTitle, IsFolder: true}); err != nil {
		if done, _ := a.exists(ctx, id); done {
			return id, nil
		}
		return "", err
	}
	return id, nil
}

func (a *nightJournalAdapter) exists(ctx context.Context, id string) (bool, error) {
	n, err := a.svc.GetByID(ctx, id)
	if err != nil {
		if isNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return n != nil, nil
}

func (a *nightJournalAdapter) RetitleEntry(ctx context.Context, campaignID, noteID, writerID, oldTitle, newTitle string) error {
	n, err := a.svc.GetByID(ctx, noteID)
	if err != nil {
		if isNotFound(err) {
			return nil // deleted by its writer
		}
		return err
	}
	// Only the writer's own entry of this campaign; the notes service
	// re-checks that the title is still the one this night gave it.
	if n == nil || n.IsFolder || n.CampaignID != campaignID || n.UserID != writerID {
		return nil
	}
	return a.svc.RetitleIfEquals(ctx, noteID, oldTitle, newTitle)
}

func (a *nightJournalAdapter) DeleteBlankEntry(ctx context.Context, campaignID, noteID, writerID, title string) (bool, error) {
	n, err := a.svc.GetByID(ctx, noteID)
	if err != nil {
		if isNotFound(err) {
			return true, nil // already gone
		}
		return false, err
	}
	if n == nil || n.IsFolder || n.CampaignID != campaignID || n.UserID != writerID {
		return false, nil
	}
	return a.svc.DeleteIfBlank(ctx, noteID, title)
}

func (a *nightJournalAdapter) ReadableEntries(ctx context.Context, campaignID string, v permissions.Viewer, ids []string) ([]sessions.NightNote, error) {
	found, err := a.svc.GetByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*notes.Note, len(found))
	for i := range found {
		byID[found[i].ID] = &found[i]
	}
	out := make([]sessions.NightNote, 0, len(ids))
	for _, id := range ids {
		// Absent when its writer deleted it. The same predicate the notes routes apply before showing a note.
		n := byID[id]
		if n == nil || n.IsFolder || n.EntityID != nil || !n.CanView(v, campaignID) {
			continue
		}
		body := ""
		if n.EntryHTML != nil {
			body = *n.EntryHTML
		}
		nn := sessions.NightNote{ID: n.ID, Title: n.Title, AuthorID: n.UserID, CreatedAt: n.CreatedAt, UpdatedAt: n.UpdatedAt,
			Audience: string(n.Visibility), Excerpt: nightNoteExcerpt(body)}
		for _, l := range notes.ParseLinks(body) {
			if l.Kind == notes.LinkPage {
				nn.PageIDs = append(nn.PageIDs, l.ID)
			}
		}
		if len(nn.PageIDs) > 0 {
			nn.Lines = notes.MentionLines(body)
		}
		out = append(out, nn)
	}
	return out, nil
}

// nightNoteExcerpt is the start of a note's text for a night's log. The
// night shortens it further; this only keeps a long note from being carried
// whole.
func nightNoteExcerpt(body string) string {
	text := notes.PlainText(body, func(string) string { return "" })
	if r := []rune(text); len(r) > 400 {
		text = string(r[:400])
	}
	return text
}

// nightOfferLimit bounds the notes a night offers to take in.
const nightOfferLimit = 10

// OwnNotesBetween lists v's own Journal notes made or edited in [from, to]:
// the notes a night offers to take in. Folders, jots on a page and archived
// notes are not offered. The notes service selects them in the database, so
// opening a night never walks every note the viewer can see.
func (a *nightJournalAdapter) OwnNotesBetween(ctx context.Context, campaignID string, v permissions.Viewer, from, to time.Time) ([]sessions.NightNote, error) {
	list, err := a.svc.OwnJournalBetween(ctx, campaignID, v.UserID(), from, to, nightOfferLimit)
	if err != nil {
		return nil, err
	}
	out := make([]sessions.NightNote, 0, len(list))
	for _, n := range list {
		out = append(out, sessions.NightNote{ID: n.ID, Title: n.Title, AuthorID: n.UserID, CreatedAt: n.CreatedAt, UpdatedAt: n.UpdatedAt, Audience: string(n.Visibility)})
	}
	return out, nil
}

// nightPageResolver adapts the entities service to sessions.NightPageResolver,
// so an @Name typed into a night's line becomes a link only to a page the
// writer can already see.
type nightPageResolver struct {
	svc entities.EntityService
}

func (a *nightPageResolver) ResolvePage(ctx context.Context, campaignID string, v permissions.Viewer, name string) (sessions.NightPageRef, bool, error) {
	found, _, err := a.svc.Search(ctx, campaignID, name, 0, int(v.Role()), v.UserID(), entities.ListOptions{PerPage: 20})
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == http.StatusBadRequest {
			return sessions.NightPageRef{}, false, nil // too short to search
		}
		return sessions.NightPageRef{}, false, err
	}
	var hit sessions.NightPageRef
	n := 0
	for _, e := range found {
		if e.CampaignID != campaignID || !strings.EqualFold(e.Name, name) {
			continue
		}
		perm, err := a.svc.CheckEntityAccess(ctx, e.ID, v.Role(), v.UserID())
		if err != nil || perm == nil || !perm.CanView {
			continue
		}
		hit, n = sessions.NightPageRef{ID: e.ID, Name: e.Name}, n+1
	}
	// Two pages of one name: no mention, rather than a guess.
	if n != 1 {
		return sessions.NightPageRef{}, false, nil
	}
	return hit, true, nil
}

// maxVisiblePageChecks bounds one batch of a visibility question.
const maxVisiblePageChecks = 100

// VisiblePages reports which of ids v may view in the campaign, using the
// entity service's own access check. A page of another campaign, a missing
// one or one the check refuses is false.
func (a *nightPageResolver) VisiblePages(ctx context.Context, campaignID string, v permissions.Viewer, ids []string) (map[string]bool, error) {
	// Asked in batches, so no one statement grows without bound and no page is
	// left unanswered, which would read as hidden.
	out := make(map[string]bool, len(ids))
	for chunk := range slices.Chunk(ids, maxVisiblePageChecks) {
		seen, err := a.svc.FilterViewableEntityIDs(ctx, campaignID, chunk, v.Role(), v.UserID())
		if err != nil {
			return nil, err
		}
		for id, ok := range seen {
			out[id] = ok
		}
	}
	return out, nil
}

// journalNightsAdapter adapts the sessions plugin to notes.NightEntries.
// Entries are offered and started only in campaigns with Game nights on.
type journalNightsAdapter struct {
	svc      sessions.NightEntryService
	sessions sessions.SessionService
	addons   addons.AddonService
}

func (a *journalNightsAdapter) Tonight(ctx context.Context, campaignID string, v permissions.Viewer) (*notes.NightTonight, error) {
	on, err := a.addons.IsEnabledForCampaign(ctx, campaignID, sessions.SessionsAddonSlug)
	if err != nil || !on {
		return nil, err
	}
	t, err := a.svc.Tonight(ctx, campaignID, v, time.Now())
	if err != nil || t == nil {
		return nil, err
	}
	return &notes.NightTonight{SessionID: t.SessionID, Date: t.Date, Name: t.Name, Time: t.Time}, nil
}

func (a *journalNightsAdapter) StartEntry(ctx context.Context, campaignID string, v permissions.Viewer, sessionID, date string) (string, error) {
	on, err := a.addons.IsEnabledForCampaign(ctx, campaignID, sessions.SessionsAddonSlug)
	if err != nil {
		return "", err
	}
	if !on {
		return "", apperror.NewNotFound("game nights are not turned on")
	}
	sess, err := a.sessions.GetSession(ctx, sessionID)
	if err != nil {
		return "", err
	}
	// A night of another campaign answers as if it were not there.
	if sess.CampaignID != campaignID {
		return "", apperror.NewNotFound("session not found")
	}
	return a.svc.StartEntry(ctx, sess, date, v)
}

func (a *journalNightsAdapter) Nights(ctx context.Context, campaignID string, noteIDs []string) (map[string]notes.NightTag, error) {
	tags, err := a.svc.Tags(ctx, campaignID, noteIDs, time.Now())
	if err != nil {
		return nil, err
	}
	out := make(map[string]notes.NightTag, len(tags))
	for id, t := range tags {
		out[id] = notes.NightTag{SessionID: t.SessionID, Date: t.Date, Name: t.Name, Time: t.Time, Started: t.Started}
	}
	return out, nil
}

// nightBellCampaignsAdapter gives the game-night bells the campaign's
// switch and members, with a co-DM's role raised to Owner as on a request.
type nightBellCampaignsAdapter struct {
	campaigns campaigns.CampaignService
	addons    addons.AddonService
}

func (a *nightBellCampaignsAdapter) GameNightsOn(ctx context.Context, campaignID string) (bool, error) {
	return a.addons.IsEnabledForCampaign(ctx, campaignID, sessions.SessionsAddonSlug)
}

func (a *nightBellCampaignsAdapter) BellMembers(ctx context.Context, campaignID string) ([]sessions.NightBellMember, error) {
	c, err := a.campaigns.GetByID(ctx, campaignID)
	if err != nil || c == nil {
		return nil, err
	}
	granted := map[string]bool{}
	for _, id := range c.ParseSettings().DmGrantIDs {
		granted[id] = true
	}
	list, err := a.campaigns.ListMembers(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	out := make([]sessions.NightBellMember, 0, len(list))
	for _, m := range list {
		role := int(m.Role)
		if granted[m.UserID] {
			role = int(campaigns.RoleOwner)
		}
		out = append(out, sessions.NightBellMember{UserID: m.UserID, Role: role})
	}
	return out, nil
}

// notesPagesAdapter adapts EntityService to notes.PageNamer and
// notes.PageLinker: pages named and listed only as far as the viewer may
// see them.
type notesPagesAdapter struct {
	svc entities.EntityService
}

// PageNames names the ids the viewer can see; the rest are left out.
func (a *notesPagesAdapter) PageNames(ctx context.Context, campaignID string, v permissions.Viewer, ids []string) (map[string]string, error) {
	out := make(map[string]string, len(ids))
	for _, id := range ids {
		e, err := a.svc.GetByID(ctx, id)
		if err != nil || e == nil || e.CampaignID != campaignID {
			continue
		}
		perm, err := a.svc.CheckEntityAccess(ctx, id, v.Role(), v.UserID())
		if err != nil || perm == nil || !perm.CanView {
			continue
		}
		out[id] = e.Name
	}
	return out, nil
}

// PagesLinkingNote lists the visible pages that link a note, by name only.
func (a *notesPagesAdapter) PagesLinkingNote(ctx context.Context, campaignID string, v permissions.Viewer, seesSecrets bool, noteID string) ([]notes.PageRef, error) {
	pages, err := a.svc.PagesLinkingNote(ctx, campaignID, noteID, v.Role(), v.UserID(), seesSecrets)
	if err != nil {
		return nil, err
	}
	out := make([]notes.PageRef, 0, len(pages))
	for _, p := range pages {
		out = append(out, notes.PageRef{ID: p.ID, Name: p.Name, TypeName: p.TypeName})
	}
	return out, nil
}

// skyboxCalendarService is the narrow seam renderSkyboxBlock needs from
// calendar.CalendarService — small enough that a test double
// (skybox_block_test.go) doesn't have to implement the plugin's whole
// surface. calendar.CalendarService satisfies this structurally, so
// RegisterRoutes passes it straight through with no adapter.
type skyboxCalendarService interface {
	GetDefaultCalendarForViewer(ctx context.Context, campaignID string, v permissions.Viewer) (*calendar.Calendar, error)
}

// renderSkyboxBlock resolves rc's viewer and campaign, then renders the
// "skybox" block (see its BlockRegistry.Register call above) for it.
// Extracted out of that block's registration closure purely so it can be
// unit tested without spinning up the whole app — see skybox_block_test.go.
//
// Failure modes:
//   - no campaign in context: an empty slot (nothing to resolve against).
//   - GetDefaultCalendarForViewer's NotFound (no default calendar yet, OR one
//     the viewer may not see — the two collapse identically, see that
//     method's own doc comment): sky.Empty's quiet placeholder, not a crash.
//   - any other error: an infra problem, not a policy outcome — logged and
//     failed safe to an empty slot, same as the npc_gallery/armory_preview
//     blocks' own error handling above: an ambient dashboard/entity-page
//     decoration never turns into a 500.
func renderSkyboxBlock(ctx context.Context, svc skyboxCalendarService, rc entities.BlockRenderContext) templ.Component {
	if rc.CC == nil || rc.CC.Campaign == nil {
		return templ.NopComponent
	}
	campaignID := rc.CC.Campaign.ID
	// Same viewer construction as calendar.viewerFrom (handler.go): promoted
	// VisibilityRole + the request's user id, empty for an anonymous
	// public-campaign visitor — this block has no *echo.Context to build it
	// the handler's own way.
	viewer := permissions.RequestViewer(rc.CC.VisibilityRole(), rc.UserID)
	cal, err := svc.GetDefaultCalendarForViewer(ctx, campaignID, viewer)
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == http.StatusNotFound {
			return skywidget.Empty(campaignID)
		}
		slog.Error("skybox block: get default calendar for viewer",
			slog.String("campaign_id", campaignID), slog.Any("error", err))
		return templ.NopComponent
	}
	return skywidget.Mount(campaignID, cal.ID)
}

// pageTimelineCalendarService is the slice of calendar.CalendarService the
// time line block reads.
type pageTimelineCalendarService interface {
	PageTimeline(ctx context.Context, campaignID, entityID string, hideDMOnly bool, v permissions.Viewer) (*calendar.PageTimeline, error)
}

// pageTimelineFullLink finds the full time line a page's line links to.
type pageTimelineFullLink interface {
	FullTimeline(ctx context.Context, campaignID, calendarID string, v permissions.Viewer) (string, bool)
}

// pageTimelineLinker answers with the first time line, visible to the
// viewer, that follows the campaign calendar, when the time line add-on is
// on. It lives here because the calendar plugin may not read time lines.
type pageTimelineLinker struct {
	timelines interface {
		ListTimelinesForCalendar(ctx context.Context, calendarID string, v permissions.Viewer) ([]timeline.Timeline, error)
	}
	addons interface {
		IsEnabledForCampaign(ctx context.Context, campaignID, slug string) (bool, error)
	}
}

// FullTimeline returns that time line's ID.
func (l *pageTimelineLinker) FullTimeline(ctx context.Context, campaignID, calendarID string, v permissions.Viewer) (string, bool) {
	if on, err := l.addons.IsEnabledForCampaign(ctx, campaignID, "timeline"); err != nil || !on {
		return "", false
	}
	tls, err := l.timelines.ListTimelinesForCalendar(ctx, calendarID, v)
	if err != nil {
		slog.Warn("time line block: list time lines for calendar",
			slog.String("campaign_id", campaignID), slog.Any("error", err))
		return "", false
	}
	for _, tl := range tls {
		if tl.CampaignID == campaignID {
			return tl.ID, true
		}
	}
	return "", false
}

// pageTimelineFocus is the event the full time line opens at: the page's
// latest event up to today, or its first when all lie ahead.
func pageTimelineFocus(t *calendar.PageTimeline) string {
	focus := t.Events[0].ID
	for _, e := range t.Events {
		if t.Later(e) {
			break
		}
		focus = e.ID
	}
	return focus
}

// renderPageTimelineBlock draws the time line block for the page being
// shown. A campaign with no calendar the viewer may open draws the empty
// state (the Director's note, nothing for a player); any other failure
// leaves the block out rather than failing the page. The link under the line
// goes to a full time line that follows the calendar when there is one, at
// the page's latest event, and to the calendar otherwise.
func renderPageTimelineBlock(ctx context.Context, svc pageTimelineCalendarService, links pageTimelineFullLink, rc entities.BlockRenderContext) templ.Component {
	if rc.CC == nil || rc.CC.Campaign == nil || rc.Entity == nil {
		return templ.NopComponent
	}
	campaignID := rc.CC.Campaign.ID
	// Same viewer construction as renderSkyboxBlock: the promoted role, so
	// a co-Director and the View as player preview get what they should.
	viewer := permissions.RequestViewer(rc.CC.VisibilityRole(), rc.UserID)
	hide := entities.BlockConfigString(rc.Block.Config, "show_dm") == "hide"
	canAuthor := rc.CC.CanControlWorldState()
	t, err := svc.PageTimeline(ctx, campaignID, rc.Entity.ID, hide, viewer)
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == http.StatusNotFound {
			return calendar.PageTimelineBlock(campaignID, nil, canAuthor)
		}
		slog.Error("time line block: page timeline",
			slog.String("campaign_id", campaignID), slog.Any("error", err))
		return templ.NopComponent
	}
	if links != nil && len(t.Events) > 0 {
		if tid, ok := links.FullTimeline(ctx, campaignID, t.CalendarID, viewer); ok {
			t.OpenURL = fmt.Sprintf("/campaigns/%s/timelines/%s?event=%s", campaignID, tid, url.QueryEscape("calendar:"+pageTimelineFocus(t)))
			t.OpenLabel = "Open the full time line"
		}
	}
	return calendar.PageTimelineBlock(campaignID, t, canAuthor)
}

// mediaUploadAdapter adapts MediaService to the notes.MediaUploader interface.
type mediaUploadAdapter struct {
	svc media.MediaService
}

// UploadRaw stores a file via the media service and returns the relative path.
func (a *mediaUploadAdapter) UploadRaw(ctx context.Context, campaignID, userID string, fileBytes []byte, originalName, mimeType string) (string, error) {
	file, err := a.svc.Upload(ctx, media.UploadInput{
		CampaignID:   campaignID,
		UploadedBy:   userID,
		OriginalName: originalName,
		MimeType:     mimeType,
		FileSize:     int64(len(fileBytes)),
		UsageType:    "attachment",
		FileBytes:    fileBytes,
	})
	if err != nil {
		return "", err
	}
	return file.Filename, nil
}

// UploadPicture stores a picture written into a note and returns its media id.
func (a *mediaUploadAdapter) UploadPicture(ctx context.Context, campaignID, userID string, fileBytes []byte, originalName, mimeType string) (string, error) {
	file, err := a.svc.Upload(ctx, media.UploadInput{
		CampaignID:   campaignID,
		UploadedBy:   userID,
		OriginalName: originalName,
		MimeType:     mimeType,
		FileSize:     int64(len(fileBytes)),
		UsageType:    media.UsageNoteImage,
		FileBytes:    fileBytes,
	})
	if err != nil {
		return "", err
	}
	return file.ID, nil
}

// ownPageCheckerAdapter answers the media plugin's hero-picture question over
// the entities service: the page is in that campaign and the user claimed it.
type ownPageCheckerAdapter struct {
	svc entities.EntityService
}

func (a *ownPageCheckerAdapter) OwnsPage(ctx context.Context, campaignID, entityID, userID string) bool {
	e, err := a.svc.GetByID(ctx, entityID)
	return err == nil && e != nil && e.CampaignID == campaignID && entities.PlayerHolds(ctx, a.svc, e, userID)
}

// noteMediaAccessAdapter answers the media plugin's note-picture question
// over the notes service, so media never touches note tables.
type noteMediaAccessAdapter struct {
	svc notes.NoteService
}

func (a *noteMediaAccessAdapter) CanReadNoteMedia(ctx context.Context, campaignID, mediaID string, role int, userID string) (bool, error) {
	return a.svc.ViewerReadsMedia(ctx, campaignID, mediaID, permissions.RequestViewer(role, userID))
}

// pageAccessAdapter answers the media plugin's page-file question over the
// entities service, so media never reads entity tables or repeats the page
// visibility rule.
type pageAccessAdapter struct {
	svc entities.EntityService
}

// PageAccess says whether the viewer can see the page (which is false for a
// page that is missing, in another campaign, in the Trash, or hidden from
// them) and whether they can edit it. Editing is only asked of a page already
// found visible, because CheckEntityAccess alone does not scope to a campaign.
func (a *pageAccessAdapter) PageAccess(ctx context.Context, campaignID, entityID string, role int, userID string) (media.PageAccess, error) {
	viewable, err := a.svc.FilterViewableEntityIDs(ctx, campaignID, []string{entityID}, role, userID)
	if err != nil || !viewable[entityID] {
		return media.PageAccess{}, err
	}
	ep, err := a.svc.CheckEntityAccess(ctx, entityID, role, userID)
	if err != nil {
		return media.PageAccess{}, err
	}
	return media.PageAccess{CanView: true, CanEdit: ep.CanEdit}, nil
}

// aiMapsAdapter is the maps service in AI Import's pin types, so the
// ai_workspace plugin never imports maps.
type aiMapsAdapter struct{ svc maps.MapService }

func (m aiMapsAdapter) ListMaps(ctx context.Context, campaignID string) ([]records.MapRef, error) {
	ms, err := m.svc.ListMaps(ctx, campaignID)
	out := make([]records.MapRef, len(ms))
	for i, x := range ms {
		out[i] = records.MapRef{ID: x.ID, CampaignID: x.CampaignID, Name: x.Name}
	}
	return out, err
}

func (m aiMapsAdapter) SeenMaps(ctx context.Context, campaignID string, role int, userID string) (func(string) bool, error) {
	f, err := m.svc.MapFilterFor(ctx, campaignID, role, userID)
	if err != nil {
		return nil, err
	}
	return f.Sees, nil
}

func (m aiMapsAdapter) ListPins(ctx context.Context, campaignID, mapID string, role int, userID string) ([]records.PinRef, error) {
	ps, err := m.svc.ListMarkers(ctx, campaignID, mapID, role, userID)
	out := make([]records.PinRef, len(ps))
	for i, x := range ps {
		out[i] = records.PinRef{ID: x.ID, Name: x.Name, X: x.X, Y: x.Y, DMOnly: x.IsDMOnly(), PageName: x.EntityName}
		if x.PinCategory != nil {
			out[i].Category = *x.PinCategory
		}
		if x.Description != nil {
			out[i].Description = *x.Description
		}
		if rules := maps.ParseVisibilityRules(x.VisibilityRules); rules != nil {
			out[i].OnlyFor, out[i].HiddenFrom = len(rules.AllowedUsers), len(rules.DeniedUsers)
		}
	}
	return out, err
}

func (m aiMapsAdapter) CreatePin(ctx context.Context, mapID, userID string, in records.PinInput) error {
	c := maps.CreateMarkerInput{MapID: mapID, Name: in.Name, Icon: in.Icon, Color: in.Color,
		Visibility: in.Visibility, Description: in.Description, EntityID: in.EntityID, CreatedBy: userID}
	if in.X != nil {
		c.X = *in.X
	}
	if in.Y != nil {
		c.Y = *in.Y
	}
	if in.Category != "" {
		c.PinCategory = &in.Category
	}
	_, err := m.svc.CreateMarker(ctx, c)
	return err
}

func (m aiMapsAdapter) UpdatePin(ctx context.Context, pinID string, in records.PinInput, canAuthorDmOnly bool) error {
	var u maps.UpdateMarkerInput
	set := func(f *patch.Field[string], v string) {
		if v != "" {
			*f = patch.Of(v)
		}
	}
	set(&u.Name, in.Name)
	set(&u.Icon, in.Icon)
	set(&u.Color, in.Color)
	set(&u.PinCategory, in.Category)
	set(&u.Visibility, in.Visibility)
	// nil means "not written": leave the stored value (never FromPtr,
	// which would clear it).
	if in.Description != nil {
		u.Description = patch.Of(*in.Description)
	}
	if in.EntityID != nil {
		u.EntityID = patch.Of(*in.EntityID)
	}
	if in.X != nil {
		u.X = patch.Of(*in.X)
	}
	if in.Y != nil {
		u.Y = patch.Of(*in.Y)
	}
	return m.svc.UpdateMarker(ctx, pinID, u, canAuthorDmOnly)
}

// DeletePin skips the concurrency token: the pin was read from its map in
// the same request.
func (m aiMapsAdapter) DeletePin(ctx context.Context, pinID string, canAuthorDmOnly bool, actorID string, role int) error {
	return m.svc.DeleteMarker(ctx, pinID, nil, canAuthorDmOnly, actorID, role)
}

// aiMapSketchAdapter makes the blank map and the drawings for AI Import's
// map sketch through the same services, and checks, as the map page.
type aiMapSketchAdapter struct {
	maps     maps.MapService
	drawings maps.DrawingService
}

func (m aiMapSketchAdapter) CreateGridMap(ctx context.Context, campaignID, name string, width, height, gridSize int) (string, error) {
	mp, err := m.maps.CreateMap(ctx, maps.CreateMapInput{CampaignID: campaignID, Name: name, ImageWidth: width, ImageHeight: height})
	if err != nil {
		return "", err
	}
	grid, err := json.Marshal(map[string]any{"grid": map[string]any{"type": "square", "size": gridSize}})
	if err != nil {
		return "", err
	}
	return mp.ID, m.maps.UpdateMap(ctx, mp.ID, maps.UpdateMapInput{Name: mp.Name, DisplaySettings: patch.Of(json.RawMessage(grid))})
}

func (m aiMapSketchAdapter) Draw(ctx context.Context, mapID string, a records.Actor, d records.SketchDrawing) error {
	pts, err := json.Marshal(d.Points)
	if err != nil {
		return err
	}
	var layerID *string
	if d.LayerID != "" {
		layerID = &d.LayerID
	}
	_, err = m.drawings.CreateDrawing(ctx, maps.CreateDrawingInput{
		MapID: mapID, LayerID: layerID, DrawingType: d.Type, Points: pts, StrokeColor: d.StrokeColor, StrokeWidth: d.StrokeWidth,
		TextContent: d.Text, FontSize: d.FontSize, Visibility: d.Visibility, CreatedBy: a.UserID,
		CallerRole: a.Role, CallerIsDM: a.CanAuthorDmOnly(),
	})
	return err
}

// sketchLayerOf finds the map's sketch layer without making one.
func (m aiMapSketchAdapter) sketchLayerOf(ctx context.Context, mapID string) (string, error) {
	layers, err := m.drawings.ListLayers(ctx, mapID)
	if err != nil {
		return "", err
	}
	for _, l := range layers {
		if l.LayerType == "drawing" && l.Name == records.SketchLayerName {
			return l.ID, nil
		}
	}
	return "", nil
}

func (m aiMapSketchAdapter) Inspect(ctx context.Context, mapID string, a records.Actor) (records.SketchTarget, error) {
	mp, err := m.maps.GetMap(ctx, mapID)
	if err != nil {
		return records.SketchTarget{}, err
	}
	t := records.SketchTarget{Width: mp.ImageWidth, Height: mp.ImageHeight}
	layer, err := m.sketchLayerOf(ctx, mapID)
	if err != nil || layer == "" {
		return t, err
	}
	ds, err := m.drawings.ListDrawings(ctx, mapID, a.Role, a.UserID)
	if err != nil {
		return t, err
	}
	for _, d := range ds {
		if d.LayerID != nil && *d.LayerID == layer {
			t.Sketched++
		}
	}
	return t, nil
}

func (m aiMapSketchAdapter) SketchLayer(ctx context.Context, mapID string) (string, error) {
	if id, err := m.sketchLayerOf(ctx, mapID); err != nil || id != "" {
		return id, err
	}
	l, err := m.drawings.CreateLayer(ctx, maps.CreateLayerInput{
		MapID: mapID, Name: records.SketchLayerName, LayerType: "drawing", IsVisible: true, Opacity: 1,
	})
	if err != nil {
		return "", err
	}
	return l.ID, nil
}

func (m aiMapSketchAdapter) ClearSketch(ctx context.Context, mapID, layerID string, a records.Actor) (int, error) {
	ds, err := m.drawings.ListDrawings(ctx, mapID, a.Role, a.UserID)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, d := range ds {
		if d.LayerID == nil || *d.LayerID != layerID {
			continue
		}
		if err := m.drawings.DeleteDrawing(ctx, d.ID, mapID, nil, a.UserID, a.Role, a.CanAuthorDmOnly()); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// aiHexMapAdapter makes the blank hex map and paints it through the same
// services, and checks, as the map page's Paint tools.
type aiHexMapAdapter struct {
	maps  maps.MapService
	hexes maps.HexService
}

func (m aiHexMapAdapter) CreateHexMap(ctx context.Context, campaignID, name string, cols, rows int) (string, error) {
	width, height, gridSize := maps.HexMapSize(cols, rows)
	mp, err := m.maps.CreateMap(ctx, maps.CreateMapInput{CampaignID: campaignID, Name: name, ImageWidth: width, ImageHeight: height})
	if err != nil {
		return "", err
	}
	// picture.blank is the owner's "no picture, keep it blank" answer, so the
	// map page does not ask for one.
	settings, err := json.Marshal(map[string]any{
		"grid":    map[string]any{"type": maps.GridHex, "size": gridSize},
		"picture": map[string]any{"blank": true},
	})
	if err != nil {
		return "", err
	}
	return mp.ID, m.maps.UpdateMap(ctx, mp.ID, maps.UpdateMapInput{Name: mp.Name, DisplaySettings: patch.Of(json.RawMessage(settings))})
}

func (m aiHexMapAdapter) UsesHexGrid(ctx context.Context, mapID string) (bool, error) {
	mp, err := m.maps.GetMap(ctx, mapID)
	if err != nil {
		return false, err
	}
	return maps.ResolveDisplay(mp, "").GridType == maps.GridHex, nil
}

// Read gives the hexes the actor may see, the map's art, and the map's own
// hex field laid over its whole picture the way the hex layer lays it. A layer
// pinned to a picture has a field this does not work out, so it reports none.
func (m aiHexMapAdapter) Read(ctx context.Context, campaignID, mapID string, a records.Actor) (records.HexMapState, error) {
	layer, err := m.hexes.GetLayer(ctx, campaignID, mapID, a.Role)
	if err != nil {
		return records.HexMapState{}, err
	}
	st := records.HexMapState{Cells: make([]records.HexCellState, len(layer.Cells)), Art: layer.Art}
	for i, c := range layer.Cells {
		cs := records.HexCellState{Col: c.Col, Row: c.Row, Road: c.Road, River: c.River, Trail: c.Trail, Name: c.Name, Explored: c.Explored}
		if c.Terrain != nil {
			cs.Terrain = *c.Terrain
		}
		if c.Notes != nil {
			cs.Notes = *c.Notes
		}
		st.Cells[i] = cs
	}
	mp, err := m.maps.GetMap(ctx, mapID)
	if err != nil {
		return records.HexMapState{}, err
	}
	// A layer hidden from this reader tells it nothing about the hexes.
	if layer.Hidden {
		return st, nil
	}
	d := maps.ResolveDisplay(mp, "")
	across, strength := maps.HexAcrossFor(d.GridSize), d.GridStrength
	perHex, perDay, fog := layer.Layer.MilesPerHex, layer.Layer.MilesPerDay, layer.Layer.FogEnabled
	art, who := mp.HexArt(), mp.PartyWho()
	st.Settings = records.HexSettings{Across: &across, GridStrength: &strength, MilesPerHex: &perHex, MilesPerDay: &perDay, Fog: &fog, Art: &art, PartyWho: &who}
	if layer.Layer.PartyCol != nil && layer.Layer.PartyRow != nil {
		st.Party = &hexsketch.Hex{Col: *layer.Layer.PartyCol, Row: *layer.Layer.PartyRow}
	}
	if layer.Layer.AnchorDrawingID != nil {
		return st, nil
	}
	if mp.ImageWidth > 0 && mp.ImageHeight > 0 {
		g := maps.NewHexGeometry(float64(maps.ResolveDisplay(mp, "").GridSize), float64(mp.ImageWidth), float64(mp.ImageHeight))
		st.Cols, st.Rows = min(g.Cols, maps.MaxHexCoord+1), min(g.Rows, maps.MaxHexCoord+1)
	}
	return st, nil
}

func (m aiHexMapAdapter) PaintCells(ctx context.Context, campaignID, mapID string, a records.Actor, cells []records.HexWrite) error {
	entries := make([]maps.UpdateHexCellInput, len(cells))
	for i, c := range cells {
		e := maps.UpdateHexCellInput{Col: c.Col, Row: c.Row}
		if c.Terrain != "" {
			e.Terrain = patch.Of(c.Terrain)
		}
		if c.Piece != nil {
			e.Piece = patch.Of(*c.Piece)
		}
		for _, l := range []struct {
			to   *patch.Field[int]
			mask *int
		}{{&e.Road, c.Road}, {&e.River, c.River}, {&e.Trail, c.Trail}} {
			if l.mask != nil {
				*l.to = patch.Of(*l.mask)
			}
		}
		// A clear with nothing new in its place writes null, which removes it.
		// The stamp belongs to the land, so it goes with it.
		if c.ClearLand && c.Terrain == "" {
			e.Terrain, e.Piece = patch.Null[string](), patch.Null[int]()
		}
		for _, l := range []struct {
			to      *patch.Field[int]
			cleared bool
			mask    *int
		}{{&e.Road, c.ClearRoad, c.Road}, {&e.River, c.ClearRiver, c.River}, {&e.Trail, c.ClearTrail, c.Trail}} {
			if l.cleared && l.mask == nil {
				*l.to = patch.Null[int]()
			}
		}
		if c.ClearPlace && !c.Place {
			e.Name, e.Notes = patch.Null[string](), patch.Null[string]()
		}
		if c.Place {
			e.Name = patch.Of(c.Name)
			// A place written without notes keeps the notes already on the
			// hex: renaming a hex must not cost the owner what they wrote.
			if c.Notes != "" {
				e.Notes = patch.Of(c.Notes)
			}
		}
		entries[i] = e
	}
	_, err := m.hexes.PatchCells(ctx, campaignID, mapID, hexActor(a), entries)
	return err
}

func hexActor(a records.Actor) maps.HexActor {
	return maps.HexActor{UserID: a.UserID, Role: a.Role, IsDM: a.CanAuthorDmOnly()}
}

// SetSettings writes the grid and the party rule into the map's display
// settings (only the fields named, through the settings merge) and the fog,
// travel figures and art through the hex layer's own update, which holds the
// owner-or-DM rule. The grid and party rule are the map settings' too, so
// they ask for the same access first.
func (m aiHexMapAdapter) SetSettings(ctx context.Context, campaignID, mapID string, a records.Actor, s records.HexSettings) error {
	act := hexActor(a)
	if !act.IsDM {
		return apperror.NewForbidden("only the owner or a DM can change a hex map's settings")
	}
	if s.Across != nil || s.GridStrength != nil || s.PartyWho != nil {
		mp, err := m.maps.GetMap(ctx, mapID)
		if err != nil {
			return err
		}
		if mp.CampaignID != campaignID {
			return apperror.NewNotFound("map not found")
		}
		// A settings group is replaced whole, so the grid is sent with its
		// type and the other figure as stored.
		d := maps.ResolveDisplay(mp, "")
		display := map[string]map[string]any{}
		if s.Across != nil || s.GridStrength != nil {
			size, strength := d.GridSize, d.GridStrength
			if s.Across != nil {
				size = maps.HexGridSizeFor(*s.Across)
			}
			if s.GridStrength != nil {
				strength = *s.GridStrength
			}
			display["grid"] = map[string]any{"type": d.GridType, "size": size, "strength": strength}
		}
		if s.PartyWho != nil {
			display["hexes"] = map[string]any{"party_who": *s.PartyWho, "art": mp.HexArt()}
		}
		raw, err := json.Marshal(display)
		if err != nil {
			return err
		}
		if err := m.maps.UpdateMap(ctx, mapID, maps.UpdateMapInput{Name: mp.Name, DisplaySettings: patch.Of(json.RawMessage(raw))}); err != nil {
			return err
		}
	}
	var in maps.UpdateHexLayerInput
	layer := false
	if s.Fog != nil {
		in.FogEnabled, layer = patch.Of(*s.Fog), true
	}
	if s.MilesPerHex != nil {
		in.MilesPerHex, layer = patch.Of(*s.MilesPerHex), true
	}
	if s.MilesPerDay != nil {
		in.MilesPerDay, layer = patch.Of(*s.MilesPerDay), true
	}
	if s.Art != nil {
		in.Art, layer = patch.Of(*s.Art), true
	}
	if !layer {
		return nil
	}
	_, err := m.hexes.UpdateLayer(ctx, campaignID, mapID, act, in)
	return err
}

// SetFog resets the fog first when asked, then reveals and hides in batches
// the layer accepts.
func (m aiHexMapAdapter) SetFog(ctx context.Context, campaignID, mapID string, a records.Actor, hideAll bool, fog []hexsketch.FogHex) error {
	act := hexActor(a)
	if hideAll {
		if _, err := m.hexes.ResetFog(ctx, campaignID, mapID, act); err != nil {
			return err
		}
	}
	for _, explored := range []bool{true, false} {
		var cells []maps.HexFogCell
		for _, f := range fog {
			if f.Explored == explored {
				cells = append(cells, maps.HexFogCell{Col: f.Col, Row: f.Row})
			}
		}
		for len(cells) > 0 {
			n := min(len(cells), maps.MaxFogBatch)
			if _, err := m.hexes.RevealFog(ctx, campaignID, mapID, act, cells[:n], explored); err != nil {
				return err
			}
			cells = cells[n:]
		}
	}
	return nil
}

func (m aiHexMapAdapter) MoveParty(ctx context.Context, campaignID, mapID string, a records.Actor, to hexsketch.Hex) error {
	_, err := m.hexes.MoveParty(ctx, campaignID, mapID, hexActor(a), maps.HexFogCell{Col: to.Col, Row: to.Row})
	return err
}

// aiRollTablesAdapter is the rolltables service as AI Import's TableDoc,
// a JSON round trip, so the ai_workspace plugin never imports rolltables.
type aiRollTablesAdapter struct{ svc rolltables.Service }

func (r aiRollTablesAdapter) Get(ctx context.Context, campaignID string) (records.TableDoc, error) {
	var out records.TableDoc
	doc, err := r.svc.Get(ctx, campaignID)
	if err != nil {
		return out, err
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(b, &out)
}

func (r aiRollTablesAdapter) Put(ctx context.Context, campaignID string, doc records.TableDoc, userID string) error {
	b, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	_, err = r.svc.Put(ctx, campaignID, b, userID)
	return err
}

// aiRollTableNames names the campaign's rolling tables for AI Export.
type aiRollTableNames struct{ tables records.RollTablesAPI }

func (n aiRollTableNames) RollTableNames(ctx context.Context, campaignID string) (map[string]string, error) {
	doc, err := n.tables.Get(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	return records.TableNames(doc), nil
}

// aiWorkspaceAuditAdapter bridges audit.AuditService to the narrow
// ai_workspace.AuditLogger contract, keeping the plugin from importing
// the audit package directly (plugin isolation).
type aiWorkspaceAuditAdapter struct {
	svc audit.AuditService
}

// The audit service refuses an entry without a user, so userID must be set
// or the event is lost.
func (a *aiWorkspaceAuditAdapter) LogCampaignEvent(ctx context.Context, campaignID, userID, action string, details map[string]any) {
	// Fire-and-forget; audit failures must not break the response.
	_ = a.svc.Log(ctx, &audit.AuditEntry{
		CampaignID: campaignID,
		UserID:     userID,
		Action:     action,
		Details:    details,
	})
}

// notesOriginAllower is the notes Allow window's origin check: the site's own
// address or an admin-allowed cross-site origin, exactly the list the CORS
// middleware in app.go uses.
type notesOriginAllower struct {
	baseURL  string
	settings settings.SettingsService
}

func (a *notesOriginAllower) AllowedOrigins(ctx context.Context) []string {
	out := []string{strings.TrimRight(a.baseURL, "/")}
	if a.settings != nil {
		if list, err := a.settings.GetCORSOrigins(ctx); err == nil {
			out = append(out, list...)
		}
	}
	return out
}

func (a *notesOriginAllower) OriginAllowed(ctx context.Context, origin string) bool {
	if origin == "" {
		return false
	}
	if strings.EqualFold(strings.TrimRight(a.baseURL, "/"), origin) {
		return true
	}
	if a.settings == nil {
		return false
	}
	list, err := a.settings.GetCORSOrigins(ctx)
	if err != nil {
		return false
	}
	for _, o := range list {
		if strings.EqualFold(o, origin) {
			return true
		}
	}
	return false
}

// accountDeletionAdapter gives auth's account deletion the campaign-side
// steps without auth importing the campaigns plugin.
type accountDeletionAdapter struct {
	campaigns campaigns.CampaignService
}

func (a *accountDeletionAdapter) OwnedCampaigns(ctx context.Context, userID string) ([]auth.OwnedCampaignRef, error) {
	owned, err := a.campaigns.OwnedCampaigns(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]auth.OwnedCampaignRef, len(owned))
	for i, o := range owned {
		out[i] = auth.OwnedCampaignRef{ID: o.ID, Name: o.Name, MemberCount: o.MemberCount}
	}
	return out, nil
}

func (a *accountDeletionAdapter) LeaveAllCampaigns(ctx context.Context, userID string) error {
	return a.campaigns.LeaveAllForDeletedAccount(ctx, userID)
}

// moveGuestThings hands a merged guest's characters, notes, page notes and
// game-night records in their campaign to the account they merged into. A store that can't
// move is an error, never a skip: the guest's private notes are deleted
// once the merge finishes, so anything left behind would be lost.
func moveGuestThings(ctx context.Context, campaignID, guestID, targetID string, entityRepo, entityNotesRepo, noteRepo, nightRepo any) error {
	type mover func(context.Context, string, string, string) (int64, error)
	var steps []mover
	if r, ok := entityRepo.(interface {
		ReassignOwner(context.Context, string, string, string) (int64, error)
	}); ok {
		steps = append(steps, r.ReassignOwner)
	}
	if r, ok := noteRepo.(interface {
		ReassignUser(context.Context, string, string, string) (int64, error)
	}); ok {
		steps = append(steps, r.ReassignUser)
	}
	if r, ok := entityNotesRepo.(interface {
		ReassignAuthor(context.Context, string, string, string) (int64, error)
	}); ok {
		steps = append(steps, r.ReassignAuthor)
	}
	if r, ok := nightRepo.(interface {
		ReassignNightRecords(context.Context, string, string, string) (int64, error)
	}); ok {
		steps = append(steps, r.ReassignNightRecords)
	}
	if len(steps) != 4 {
		return fmt.Errorf("a store can't move a guest's things")
	}
	for _, fn := range steps {
		if _, err := fn(ctx, campaignID, guestID, targetID); err != nil {
			return err
		}
	}
	return nil
}

// forgetDeletedAccount clears what other plugins hold about a deleted
// account: its characters' link to it, its private notes and night lines and
// its sync API keys. Each repository is type-asserted so a test double without the
// method just skips that step; a failure is logged and the rest still run.
func forgetDeletedAccount(ctx context.Context, userID string, entityRepo, entityNotesRepo, noteRepo, nightRepo any, syncSvc syncapi.SyncAPIService) {
	type cleaner func(context.Context, string) (int64, error)
	steps := map[string]cleaner{}
	if r, ok := entityRepo.(interface {
		ClearOwnerForUser(context.Context, string) (int64, error)
	}); ok {
		steps["character links"] = r.ClearOwnerForUser
	}
	if r, ok := entityNotesRepo.(interface {
		DeletePrivateByAuthor(context.Context, string) (int64, error)
	}); ok {
		steps["private page notes"] = r.DeletePrivateByAuthor
	}
	if r, ok := noteRepo.(interface {
		DeletePrivateByUser(context.Context, string) (int64, error)
	}); ok {
		steps["private notes"] = r.DeletePrivateByUser
	}
	if r, ok := nightRepo.(interface {
		DeletePrivateNightLines(context.Context, string) (int64, error)
	}); ok {
		steps["private night lines"] = r.DeletePrivateNightLines
	}
	for name, fn := range steps {
		if _, err := fn(ctx, userID); err != nil {
			slog.Error("clearing deleted account data failed", slog.String("step", name), slog.String("user_id", userID), slog.Any("error", err))
		}
	}
	if syncSvc == nil {
		return
	}
	keys, err := syncSvc.ListKeysByUser(ctx, userID)
	if err != nil {
		slog.Error("listing deleted account's API keys failed", slog.String("user_id", userID), slog.Any("error", err))
		return
	}
	for _, k := range keys {
		if err := syncSvc.DeactivateKey(ctx, k.ID); err != nil {
			slog.Error("deactivating deleted account's API key failed", slog.Int("key_id", k.ID), slog.Any("error", err))
		}
	}
}
