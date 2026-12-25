// Package campaigns — export_service.go implements the campaign export/import
// business logic. Uses adapter interfaces for all cross-plugin data access
// to avoid circular imports.
package campaigns

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// --- Adapter interfaces for cross-plugin data access ---

// ExportEntityData holds all entity-related data for export.
type ExportEntityData struct {
	Types      []ExportEntityType
	Entities   []ExportEntity
	Tags       []ExportTag
	EntityTags []ExportEntityTag
	Relations  []ExportRelation
}

// EntityExporter gathers all entity-related data for a campaign export.
// Implemented as an adapter in app/routes.go to avoid circular imports.
type EntityExporter interface {
	ExportEntities(ctx context.Context, campaignID string) (*ExportEntityData, error)
}

// CalendarExporter gathers calendar data for a campaign export.
type CalendarExporter interface {
	ExportCalendar(ctx context.Context, campaignID string, entitySlugLookup func(string) string) (*ExportCalendarData, error)
}

// TimelineExporter gathers timeline data for a campaign export.
type TimelineExporter interface {
	ExportTimelines(ctx context.Context, campaignID string, entitySlugLookup func(string) string) ([]ExportTimeline, error)
}

// SessionExporter gathers session data for a campaign export.
type SessionExporter interface {
	ExportSessions(ctx context.Context, campaignID string, entitySlugLookup func(string) string) ([]ExportSession, error)
}

// MapExporter gathers map data for a campaign export.
type MapExporter interface {
	ExportMaps(ctx context.Context, campaignID string, entitySlugLookup func(string) string) ([]ExportMap, error)
}

// MapFrameCarrier is an optional part of MapExporter and MapImporter for the
// campaign-wide map frame.
type MapFrameCarrier interface {
	ExportMapFrame(ctx context.Context, campaignID string) (string, error)
	ImportMapFrame(ctx context.Context, campaignID, frame string) error
}

// NoteExporter gathers shared notes for a campaign export.
type NoteExporter interface {
	ExportNotes(ctx context.Context, campaignID string, entitySlugLookup func(string) string) ([]ExportNote, error)
}

// AddonExporter gathers addon configuration for a campaign export.
type AddonExporter interface {
	ExportAddons(ctx context.Context, campaignID string) ([]ExportAddon, error)
}

// MediaExporter gathers media file metadata for a campaign export.
type MediaExporter interface {
	ExportMedia(ctx context.Context, campaignID string) ([]ExportMediaFile, error)
}

// BundledMediaFile pairs a media file's metadata with an opener that
// returns the file's raw bytes. The export handler walks these and
// embeds each in the output zip when ?include_media=1 is set. Open is
// a function rather than an io.Reader so the handler can size-cap the
// total bundle before it touches disk for the bytes themselves.
type BundledMediaFile struct {
	// Filename is the on-disk basename (UUID-based, the same name the
	// MediaService uses to serve the file). Used as the zip entry name
	// under media/. Must not contain path separators.
	Filename string

	// SizeBytes is the file size from the database. Used to enforce the
	// per-bundle cap before any reader is opened.
	SizeBytes int64

	// MimeType is the stored mime type, surfaced in the manifest entry.
	MimeType string

	// Open returns a reader for the file's raw bytes. The handler is
	// responsible for closing the returned ReadCloser.
	Open func() (io.ReadCloser, error)
}

// MediaBundler returns the per-campaign media files paired with byte
// readers. Used by the export handler to build a zip-with-bytes when
// the caller opts in via ?include_media=1. Separate from MediaExporter
// because the JSON-only export path doesn't need the byte-opener
// machinery and shouldn't pay for it.
type MediaBundler interface {
	BundleMedia(ctx context.Context, campaignID string) ([]BundledMediaFile, error)
}

// GroupExporter gathers campaign groups for export.
type GroupExporter interface {
	ExportGroups(ctx context.Context, campaignID string) ([]ExportGroup, error)
}

// PostExporter gathers entity posts (sub-notes) for export.
type PostExporter interface {
	ExportPosts(ctx context.Context, campaignID string, entitySlugLookup func(string) string) ([]ExportPost, error)
}

// RollTableExporter returns the campaign's rolling-tables document, or nil
// when it has none.
type RollTableExporter interface {
	ExportRollTables(ctx context.Context, campaignID string) (json.RawMessage, error)
}

// WorldTurnExporter returns the campaign's world turn, or nil when it has none.
type WorldTurnExporter interface {
	ExportWorldTurn(ctx context.Context, campaignID string) (json.RawMessage, error)
}

// MysteriesExporter returns the campaign's mysteries, or nil when it has none.
type MysteriesExporter interface {
	ExportMysteries(ctx context.Context, campaignID string) (json.RawMessage, error)
}

// HeroThreadsExporter returns the campaign's hero threads, or nil when it has none.
type HeroThreadsExporter interface {
	ExportHeroThreads(ctx context.Context, campaignID string) (json.RawMessage, error)
}

// QuestExporter gathers every quest sheet for a campaign export.
type QuestExporter interface {
	ExportQuests(ctx context.Context, campaignID string) ([]ExportQuest, error)
}

// RecipeExporter gathers crafting recipes for a campaign export.
type RecipeExporter interface {
	ExportRecipes(ctx context.Context, campaignID string) ([]ExportRecipe, error)
}

// --- Import adapter interfaces ---

// EntityImporter creates entities from import data, recording their new
// ids on idMap for cross-referencing by other importers. idMap.MediaIDs
// already holds the restored media files.
type EntityImporter interface {
	ImportEntities(ctx context.Context, campaignID, userID string, data *ExportEntityData, idMap *IDMap, report *ImportReport) error
}

// CalendarImporter creates calendar from import data.
type CalendarImporter interface {
	ImportCalendar(ctx context.Context, campaignID string, data *ExportCalendarData, idMap *IDMap, report *ImportReport) error
}

// TimelineImporter creates timelines from import data.
type TimelineImporter interface {
	ImportTimelines(ctx context.Context, campaignID, userID string, data []ExportTimeline, idMap *IDMap, report *ImportReport) error
}

// SessionImporter creates sessions from import data.
type SessionImporter interface {
	ImportSessions(ctx context.Context, campaignID, userID string, data []ExportSession, idMap *IDMap, report *ImportReport) error
}

// MapImporter creates maps from import data.
type MapImporter interface {
	ImportMaps(ctx context.Context, campaignID, userID string, data []ExportMap, idMap *IDMap, report *ImportReport) error
}

// NoteImporter creates notes from import data.
type NoteImporter interface {
	ImportNotes(ctx context.Context, campaignID, userID string, data []ExportNote, idMap *IDMap, report *ImportReport) error
}

// AddonImporter enables addons from import data.
type AddonImporter interface {
	ImportAddons(ctx context.Context, campaignID, userID string, data []ExportAddon, report *ImportReport) error
}

// GroupImporter creates campaign groups from import data.
type GroupImporter interface {
	ImportGroups(ctx context.Context, campaignID string, data []ExportGroup, report *ImportReport) error
}

// RollTableImporter restores the rolling-tables document.
type RollTableImporter interface {
	ImportRollTables(ctx context.Context, campaignID, userID string, data json.RawMessage, report *ImportReport) error
}

// WorldTurnImporter restores the world turn onto the pages' new copies.
type WorldTurnImporter interface {
	ImportWorldTurn(ctx context.Context, campaignID string, data json.RawMessage, idMap *IDMap, report *ImportReport) error
}

// MysteriesImporter restores the mysteries onto the pages' new copies.
type MysteriesImporter interface {
	ImportMysteries(ctx context.Context, campaignID string, data json.RawMessage, idMap *IDMap, report *ImportReport) error
}

// HeroThreadsImporter restores the hero threads onto the pages' new copies.
type HeroThreadsImporter interface {
	ImportHeroThreads(ctx context.Context, campaignID string, data json.RawMessage, idMap *IDMap, report *ImportReport) error
}

// QuestImporter restores quest sheets onto the imported pages, using idMap to
// point their page, map and calendar-event references at the new campaign.
type QuestImporter interface {
	ImportQuests(ctx context.Context, campaignID, userID string, data []ExportQuest, idMap *IDMap, report *ImportReport) error
}

// RecipeImporter restores crafting recipes, using idMap for the item and
// character pages they name.
type RecipeImporter interface {
	ImportRecipes(ctx context.Context, campaignID, userID string, data []ExportRecipe, idMap *IDMap, report *ImportReport) error
}

// FieldRuleExporter gathers the homebrew rules and local words.
type FieldRuleExporter interface {
	ExportFieldRules(ctx context.Context, campaignID string) ([]ExportFieldRule, []ExportLocalWord, error)
}

// FieldRuleImporter restores homebrew rules and local words. The rules come
// before the categories, which name them by the ids it records on idMap; the
// words come after the pages and the calendar they belong to.
type FieldRuleImporter interface {
	ImportFieldRules(ctx context.Context, campaignID, userID string, data []ExportFieldRule, idMap *IDMap, report *ImportReport)
	ImportLocalWords(ctx context.Context, campaignID, userID string, data []ExportLocalWord, idMap *IDMap, report *ImportReport)
}

// PostImporter creates entity posts from import data.
type PostImporter interface {
	ImportPosts(ctx context.Context, campaignID, userID string, data []ExportPost, idMap *IDMap, report *ImportReport) error
}

// absent reports a part the campaign does not have (nothing there, or its
// feature is switched off), which an export leaves out.
func absent(err error) bool {
	var ae *apperror.AppError
	return errors.As(err, &ae) && ae.Code == http.StatusNotFound
}

// partError fails the export, naming the part that could not be read: a copy
// that silently lacks a part reads as a whole backup.
func partError(part string, err error) error {
	return apperror.NewInternalMessage(
		"The export could not read your "+part+", so no file was made. Try again; if it keeps failing, tell your server admin.",
		fmt.Errorf("export %s: %w", part, err))
}

// --- Export/Import Service ---

// ExportImportService handles campaign export and import operations.
type ExportImportService struct {
	campaigns CampaignService

	// Export adapters.
	entityExp    EntityExporter
	calendarExp  CalendarExporter
	timelineExp  TimelineExporter
	sessionExp   SessionExporter
	mapExp       MapExporter
	noteExp      NoteExporter
	addonExp     AddonExporter
	mediaExp     MediaExporter
	mediaBundler MediaBundler
	groupExp     GroupExporter
	postExp      PostExporter
	tableExp     RollTableExporter
	turnExp      WorldTurnExporter
	mystExp      MysteriesExporter
	threadExp    HeroThreadsExporter
	questExp     QuestExporter
	recipeExp    RecipeExporter
	ruleExp      FieldRuleExporter

	// Import adapters.
	entityImp   EntityImporter
	calendarImp CalendarImporter
	timelineImp TimelineImporter
	sessionImp  SessionImporter
	mapImp      MapImporter
	noteImp     NoteImporter
	addonImp    AddonImporter
	groupImp    GroupImporter
	postImp     PostImporter
	tableImp    RollTableImporter
	turnImp     WorldTurnImporter
	mystImp     MysteriesImporter
	threadImp   HeroThreadsImporter
	questImp    QuestImporter
	recipeImp   RecipeImporter
	ruleImp     FieldRuleImporter
	mediaImp    MediaImporter
}

// NewExportImportService creates a new export/import service.
func NewExportImportService(campaigns CampaignService) *ExportImportService {
	return &ExportImportService{campaigns: campaigns}
}

// --- Setter methods for wiring adapters after construction ---

// SetEntityExporter wires the entity export adapter.
func (s *ExportImportService) SetEntityExporter(e EntityExporter) { s.entityExp = e }

// SetCalendarExporter wires the calendar export adapter.
func (s *ExportImportService) SetCalendarExporter(e CalendarExporter) { s.calendarExp = e }

// SetTimelineExporter wires the timeline export adapter.
func (s *ExportImportService) SetTimelineExporter(e TimelineExporter) { s.timelineExp = e }

// SetSessionExporter wires the session export adapter.
func (s *ExportImportService) SetSessionExporter(e SessionExporter) { s.sessionExp = e }

// SetMapExporter wires the map export adapter.
func (s *ExportImportService) SetMapExporter(e MapExporter) { s.mapExp = e }

// SetNoteExporter wires the note export adapter.
func (s *ExportImportService) SetNoteExporter(e NoteExporter) { s.noteExp = e }

// SetAddonExporter wires the addon export adapter.
func (s *ExportImportService) SetAddonExporter(e AddonExporter) { s.addonExp = e }

// SetMediaExporter wires the media export adapter.
func (s *ExportImportService) SetMediaExporter(e MediaExporter) { s.mediaExp = e }

// SetMediaBundler wires the optional media bytes bundler. If unset,
// ?include_media=1 export requests fall back to the JSON-only path.
func (s *ExportImportService) SetMediaBundler(b MediaBundler) { s.mediaBundler = b }

// MediaBundler returns the wired bundler, or nil if none is configured.
// Used by the export handler to decide whether to honor ?include_media.
func (s *ExportImportService) MediaBundlerImpl() MediaBundler { return s.mediaBundler }

// SetEntityImporter wires the entity import adapter.
func (s *ExportImportService) SetEntityImporter(i EntityImporter) { s.entityImp = i }

// SetCalendarImporter wires the calendar import adapter.
func (s *ExportImportService) SetCalendarImporter(i CalendarImporter) { s.calendarImp = i }

// SetTimelineImporter wires the timeline import adapter.
func (s *ExportImportService) SetTimelineImporter(i TimelineImporter) { s.timelineImp = i }

// SetSessionImporter wires the session import adapter.
func (s *ExportImportService) SetSessionImporter(i SessionImporter) { s.sessionImp = i }

// SetMapImporter wires the map import adapter.
func (s *ExportImportService) SetMapImporter(i MapImporter) { s.mapImp = i }

// SetNoteImporter wires the note import adapter.
func (s *ExportImportService) SetNoteImporter(i NoteImporter) { s.noteImp = i }

// SetAddonImporter wires the addon import adapter.
func (s *ExportImportService) SetAddonImporter(i AddonImporter) { s.addonImp = i }

// SetGroupExporter wires the group export adapter.
func (s *ExportImportService) SetGroupExporter(e GroupExporter) { s.groupExp = e }

// SetGroupImporter wires the group import adapter.
func (s *ExportImportService) SetGroupImporter(i GroupImporter) { s.groupImp = i }

// SetPostExporter wires the post export adapter.
func (s *ExportImportService) SetPostExporter(e PostExporter) { s.postExp = e }

// SetPostImporter wires the post import adapter.
func (s *ExportImportService) SetPostImporter(i PostImporter) { s.postImp = i }

// SetRollTableExporter wires the rolling-tables export adapter.
func (s *ExportImportService) SetRollTableExporter(e RollTableExporter) { s.tableExp = e }

// SetRollTableImporter wires the rolling-tables import adapter.
func (s *ExportImportService) SetRollTableImporter(i RollTableImporter) { s.tableImp = i }

// SetWorldTurnExporter wires the world turn export adapter.
func (s *ExportImportService) SetWorldTurnExporter(e WorldTurnExporter) { s.turnExp = e }

// SetWorldTurnImporter wires the world turn import adapter.
func (s *ExportImportService) SetWorldTurnImporter(i WorldTurnImporter) { s.turnImp = i }

// SetMysteriesExporter wires the mysteries export adapter.
func (s *ExportImportService) SetMysteriesExporter(e MysteriesExporter) { s.mystExp = e }

// SetHeroThreadsExporter wires the hero threads export adapter.
func (s *ExportImportService) SetHeroThreadsExporter(e HeroThreadsExporter) { s.threadExp = e }

// SetMysteriesImporter wires the mysteries import adapter.
func (s *ExportImportService) SetMysteriesImporter(i MysteriesImporter) { s.mystImp = i }

// SetHeroThreadsImporter wires the hero threads import adapter.
func (s *ExportImportService) SetHeroThreadsImporter(i HeroThreadsImporter) { s.threadImp = i }

// SetQuestExporter wires the quest sheet export adapter.
func (s *ExportImportService) SetQuestExporter(e QuestExporter) { s.questExp = e }

// SetQuestImporter wires the quest sheet import adapter.
func (s *ExportImportService) SetQuestImporter(i QuestImporter) { s.questImp = i }

// SetRecipeExporter wires the crafting recipe export adapter.
func (s *ExportImportService) SetRecipeExporter(e RecipeExporter) { s.recipeExp = e }

// SetRecipeImporter wires the crafting recipe import adapter.
func (s *ExportImportService) SetRecipeImporter(i RecipeImporter) { s.recipeImp = i }

// SetFieldRuleExporter wires the homebrew rules and local words export adapter.
func (s *ExportImportService) SetFieldRuleExporter(e FieldRuleExporter) { s.ruleExp = e }

// SetFieldRuleImporter wires the homebrew rules and local words import adapter.
func (s *ExportImportService) SetFieldRuleImporter(i FieldRuleImporter) { s.ruleImp = i }

// SetMediaImporter wires the media import adapter.
func (s *ExportImportService) SetMediaImporter(i MediaImporter) { s.mediaImp = i }

// Export generates a complete campaign export as a CampaignExport struct.
// Requires the caller to have owner access to the campaign.
func (s *ExportImportService) Export(ctx context.Context, campaignID string) (*CampaignExport, error) {
	// Fetch campaign metadata.
	campaign, err := s.campaigns.GetByID(ctx, campaignID)
	if err != nil {
		return nil, fmt.Errorf("export campaign: %w", err)
	}

	export := &CampaignExport{
		Format:     ExportFormat,
		Version:    ExportVersion,
		ExportedAt: time.Now().UTC(),
		Campaign: ExportCampaignMeta{
			Name:        campaign.Name,
			Description: campaign.Description,
			IsPublic:    campaign.IsPublic,
		},
	}

	// Serialize campaign JSON settings.
	if campaign.Settings != "" {
		export.Campaign.Settings = json.RawMessage(campaign.Settings)
	}
	if campaign.SidebarConfig != "" {
		export.Campaign.SidebarConfig = json.RawMessage(campaign.SidebarConfig)
	}
	if campaign.DashboardLayout != nil {
		export.Campaign.DashboardLayout = json.RawMessage(*campaign.DashboardLayout)
	}

	// Build entity ID → slug lookup for cross-references.
	var entityIDToSlug map[string]string

	// Export entities (types, entities, tags, relations).
	if s.entityExp != nil {
		entityData, err := s.entityExp.ExportEntities(ctx, campaignID)
		if err != nil {
			return nil, partError("pages and categories", err)
		}
		export.EntityTypes = entityData.Types
		export.Entities = entityData.Entities
		export.Tags = entityData.Tags
		export.EntityTags = entityData.EntityTags
		export.Relations = entityData.Relations

		// Build slug lookup from exported entities.
		entityIDToSlug = make(map[string]string, len(entityData.Entities))
		for _, e := range entityData.Entities {
			entityIDToSlug[e.OriginalID] = e.Slug
		}
	}

	slugLookup := func(entityID string) string {
		if entityIDToSlug == nil {
			return ""
		}
		return entityIDToSlug[entityID]
	}

	// Export calendar (if addon enabled and adapter wired).
	if s.calendarExp != nil {
		calData, err := s.calendarExp.ExportCalendar(ctx, campaignID, slugLookup)
		if err != nil {
			if !absent(err) {
				return nil, partError("world calendar", err)
			}
		} else {
			export.Calendar = calData
		}
	}

	// Export timelines.
	if s.timelineExp != nil {
		timelines, err := s.timelineExp.ExportTimelines(ctx, campaignID, slugLookup)
		if err != nil {
			if !absent(err) {
				return nil, partError("timelines", err)
			}
		} else {
			export.Timelines = timelines
		}
	}

	// Export sessions.
	if s.sessionExp != nil {
		sessions, err := s.sessionExp.ExportSessions(ctx, campaignID, slugLookup)
		if err != nil {
			if !absent(err) {
				return nil, partError("sessions", err)
			}
		} else {
			export.Sessions = sessions
		}
	}

	// Export maps.
	if s.mapExp != nil {
		maps, err := s.mapExp.ExportMaps(ctx, campaignID, slugLookup)
		if err != nil {
			if !absent(err) {
				return nil, partError("maps", err)
			}
		} else {
			export.Maps = maps
		}
		if f, ok := s.mapExp.(MapFrameCarrier); ok {
			frame, err := f.ExportMapFrame(ctx, campaignID)
			if err != nil {
				if !absent(err) {
					return nil, partError("maps", err)
				}
			} else {
				export.MapFrame = frame
			}
		}
	}

	// Export notes.
	if s.noteExp != nil {
		notes, err := s.noteExp.ExportNotes(ctx, campaignID, slugLookup)
		if err != nil {
			if !absent(err) {
				return nil, partError("shared notes", err)
			}
		} else {
			export.Notes = notes
		}
	}

	// Export addon configuration.
	if s.addonExp != nil {
		addons, err := s.addonExp.ExportAddons(ctx, campaignID)
		if err != nil {
			if !absent(err) {
				return nil, partError("feature settings", err)
			}
		} else {
			export.Addons = addons
		}
	}

	// Export media manifest.
	if s.mediaExp != nil {
		media, err := s.mediaExp.ExportMedia(ctx, campaignID)
		if err != nil {
			if !absent(err) {
				return nil, partError("media files", err)
			}
		} else {
			export.Media = media
		}
	}

	// Export campaign groups.
	if s.groupExp != nil {
		groups, err := s.groupExp.ExportGroups(ctx, campaignID)
		if err != nil {
			if !absent(err) {
				return nil, partError("player groups", err)
			}
		} else {
			export.Groups = groups
		}
	}

	// Export entity posts (sub-notes).
	if s.postExp != nil {
		posts, err := s.postExp.ExportPosts(ctx, campaignID, slugLookup)
		if err != nil {
			if !absent(err) {
				return nil, partError("page posts", err)
			}
		} else {
			export.Posts = posts
		}
	}

	if s.tableExp != nil {
		raw, err := s.tableExp.ExportRollTables(ctx, campaignID)
		if err != nil {
			if !absent(err) {
				return nil, partError("rolling tables", err)
			}
		} else {
			export.RollTables = raw
		}
	}
	if s.turnExp != nil {
		raw, err := s.turnExp.ExportWorldTurn(ctx, campaignID)
		if err != nil {
			if !absent(err) {
				return nil, partError("world turn", err)
			}
		} else {
			export.WorldTurn = raw
		}
	}
	if s.mystExp != nil {
		raw, err := s.mystExp.ExportMysteries(ctx, campaignID)
		if err != nil {
			if !absent(err) {
				return nil, partError("mysteries", err)
			}
		} else {
			export.Mysteries = raw
		}
	}
	if s.threadExp != nil {
		raw, err := s.threadExp.ExportHeroThreads(ctx, campaignID)
		if err != nil {
			if !absent(err) {
				return nil, partError("hero threads", err)
			}
		} else {
			export.HeroThreads = raw
		}
	}
	if s.questExp != nil {
		quests, err := s.questExp.ExportQuests(ctx, campaignID)
		if err != nil {
			if !absent(err) {
				return nil, partError("quest sheets", err)
			}
		} else {
			export.Quests = quests
		}
	}
	if s.recipeExp != nil {
		recipes, err := s.recipeExp.ExportRecipes(ctx, campaignID)
		if err != nil {
			if !absent(err) {
				return nil, partError("crafting recipes", err)
			}
		} else {
			export.Recipes = recipes
		}
	}
	if s.ruleExp != nil {
		rules, words, err := s.ruleExp.ExportFieldRules(ctx, campaignID)
		if err != nil {
			if !absent(err) {
				return nil, partError("homebrew rules", err)
			}
		} else {
			export.FieldRules, export.LocalWords = rules, words
		}
	}

	return export, nil
}

// Import creates a new campaign from a CampaignExport. Returns the newly
// created campaign and a report of everything that could not be restored.
// Processes data in dependency order: campaign metadata, addons, media,
// homebrew rules, entity types + entities + tags + relations, sidebar, groups, calendar,
// timelines, sessions, maps, notes, posts. Addons come first because they
// gate what may be created: the Player Character category is refused while its addon
// is off, so restoring it first keeps the player characters. Media comes
// before everything that points at a picture, so those references can be
// rewritten to the restored files. media is the ZIP's files, or nil
// for a JSON upload.
//
// Import is best-effort: a single bad row must not abandon a half-built
// campaign. The returned *ImportReport is never nil; a non-zero Count()
// means the caller MUST tell the operator the restore is partial and what
// was lost.
func (s *ExportImportService) Import(ctx context.Context, userID string, data *CampaignExport, media *ImportMediaBundle) (*Campaign, *ImportReport, error) {
	report := NewImportReport()
	for _, w := range data.Warnings {
		report.Warn(w)
	}
	// Create the new campaign.
	campaign, err := s.campaigns.Create(ctx, userID, CreateCampaignInput{
		Name:               data.Campaign.Name,
		Description:        ptrToString(data.Campaign.Description),
		SkipEntityTypeSeed: len(data.EntityTypes) > 0,
		// The file's own addon list is applied below.
		SkipDefaultFeatures: true,
	})
	if err != nil {
		return nil, report, fmt.Errorf("import create campaign: %w", err)
	}

	campaignID := campaign.ID

	normalizeImportIcons(data, report)

	// Import addons before anything they gate.
	if s.addonImp != nil && len(data.Addons) > 0 {
		if err := s.addonImp.ImportAddons(ctx, campaignID, userID, data.Addons, report); err != nil {
			slog.Warn("import addons failed", slog.Any("error", err))
			report.Fail("addons", "addon", "", apperror.SafeMessage(err))
		}
	}

	idMap := NewIDMap(campaignID)

	// Restore media files, then point every reference at the new copies.
	if s.mediaImp != nil && len(data.Media) > 0 {
		if err := s.mediaImp.ImportMedia(ctx, campaignID, userID, data.Media, media, idMap, report); err != nil {
			slog.Warn("import media failed", slog.Any("error", err))
			report.Fail("media", "media file", "", apperror.SafeMessage(err))
		}
		if err := remapMediaReferences(data, idMap.MediaIDs); err != nil {
			slog.Warn("import media remap failed", slog.Any("error", err))
			report.FailN("media", "media file", "", "restored, but pages and maps still point at the old copies", len(idMap.MediaIDs))
		}
	}

	// Homebrew rules go first: a category's worked-out field names one.
	if s.ruleImp != nil && len(data.FieldRules) > 0 {
		s.ruleImp.ImportFieldRules(ctx, campaignID, userID, data.FieldRules, idMap, report)
	}

	// Import entities (creates entity types, entities, tags, relations).
	if s.entityImp != nil && (len(data.EntityTypes) > 0 || len(data.Entities) > 0) {
		entityData := &ExportEntityData{
			Types:      data.EntityTypes,
			Entities:   data.Entities,
			Tags:       data.Tags,
			EntityTags: data.EntityTags,
			Relations:  data.Relations,
		}
		if err := s.entityImp.ImportEntities(ctx, campaignID, userID, entityData, idMap, report); err != nil {
			return nil, report, fmt.Errorf("import entities: %w", err)
		}
	}
	if err := remapPageReferences(data, idMap); err != nil {
		slog.Warn("import page link remap failed", slog.Any("error", err))
		report.Fail("entities", "links to pages", "", "calendars, game nights, notes and maps still link to the old campaign's pages")
	}

	// The home and the sidebar name categories and pages by id, so they are
	// written once the import has given those their new ids.
	if len(data.Campaign.DashboardLayout) > 0 {
		if err := s.importDashboardLayout(ctx, idMap, data.Campaign.DashboardLayout); err != nil {
			slog.Warn("import dashboard layout failed", slog.Any("error", err))
			report.Fail("campaign", "dashboard layout", data.Campaign.Name, apperror.SafeMessage(err))
		}
	}
	if len(data.Campaign.SidebarConfig) > 0 {
		// A legacy export carries the old sidebar fields; convert it to the
		// unified items model on the way in. A modern export is already on
		// items and unmarshals directly. Either way we write only the
		// unified fields (Items + hidden sets).
		cfg, converted := convertLegacySidebarConfig(string(data.Campaign.SidebarConfig))
		if !converted {
			var parsed SidebarConfig
			if err := json.Unmarshal(data.Campaign.SidebarConfig, &parsed); err == nil {
				cfg = parsed
			}
		}
		normalizeSidebarIcons(cfg.Items, data.Campaign.Name, report)
		remapSidebarIDs(&cfg, idMap)
		sidebarReq := UpdateSidebarConfigRequest{
			Items:           &cfg.Items,
			HiddenEntityIDs: &cfg.HiddenEntityIDs,
			HiddenNodeIDs:   &cfg.HiddenNodeIDs,
		}
		if err := s.campaigns.UpdateSidebarConfig(ctx, campaignID, sidebarReq); err != nil {
			slog.Warn("import sidebar config failed", slog.Any("error", err))
			report.Fail("campaign", "sidebar layout", data.Campaign.Name, apperror.SafeMessage(err))
		}
	}

	// The character and NPC lists name categories by id too.
	s.restoreCharacterLists(ctx, campaignID, data, idMap, report)

	// Import campaign groups (before calendar, since group-based permission
	// grants may reference group IDs).
	if s.groupImp != nil && len(data.Groups) > 0 {
		if err := s.groupImp.ImportGroups(ctx, campaignID, data.Groups, report); err != nil {
			slog.Warn("import groups failed", slog.Any("error", err))
			report.Fail("groups", "group", "", apperror.SafeMessage(err))
		}
	}

	// Import calendar.
	if s.calendarImp != nil && data.Calendar != nil {
		if err := s.calendarImp.ImportCalendar(ctx, campaignID, data.Calendar, idMap, report); err != nil {
			slog.Warn("import calendar failed", slog.Any("error", err))
			report.Fail(SectionCalendar, KindCalendar, data.Calendar.Name, apperror.SafeMessage(err))
		}
	}

	if s.ruleImp != nil && len(data.LocalWords) > 0 {
		s.ruleImp.ImportLocalWords(ctx, campaignID, userID, data.LocalWords, idMap, report)
	}

	// Import timelines.
	if s.timelineImp != nil && len(data.Timelines) > 0 {
		if err := s.timelineImp.ImportTimelines(ctx, campaignID, userID, data.Timelines, idMap, report); err != nil {
			slog.Warn("import timelines failed", slog.Any("error", err))
			report.Fail(SectionTimelines, KindTimeline, "", apperror.SafeMessage(err))
		}
	}

	// Import sessions.
	if s.sessionImp != nil && len(data.Sessions) > 0 {
		if err := s.sessionImp.ImportSessions(ctx, campaignID, userID, data.Sessions, idMap, report); err != nil {
			slog.Warn("import sessions failed", slog.Any("error", err))
			report.Fail("sessions", "session", "", apperror.SafeMessage(err))
		}
	}

	// Import maps.
	if f, ok := s.mapImp.(MapFrameCarrier); ok && data.MapFrame != "" {
		if err := f.ImportMapFrame(ctx, campaignID, data.MapFrame); err != nil {
			slog.Warn("import map frame failed", slog.Any("error", err))
			report.Fail("maps", "map frame", "", apperror.SafeMessage(err))
		}
	}

	if s.mapImp != nil && len(data.Maps) > 0 {
		if err := s.mapImp.ImportMaps(ctx, campaignID, userID, data.Maps, idMap, report); err != nil {
			slog.Warn("import maps failed", slog.Any("error", err))
			report.Fail("maps", "map", "", apperror.SafeMessage(err))
		}
	}

	// Import notes.
	if s.noteImp != nil && len(data.Notes) > 0 {
		if err := s.noteImp.ImportNotes(ctx, campaignID, userID, data.Notes, idMap, report); err != nil {
			slog.Warn("import notes failed", slog.Any("error", err))
			report.Fail("notes", "note", "", apperror.SafeMessage(err))
		}
	}

	// Import entity posts (after entities are created).
	if s.postImp != nil && len(data.Posts) > 0 {
		if err := s.postImp.ImportPosts(ctx, campaignID, userID, data.Posts, idMap, report); err != nil {
			slog.Warn("import posts failed", slog.Any("error", err))
			report.Fail("posts", "post", "", apperror.SafeMessage(err))
		}
	}

	if s.tableImp != nil && len(data.RollTables) > 0 {
		if err := s.tableImp.ImportRollTables(ctx, campaignID, userID, data.RollTables, report); err != nil {
			slog.Warn("import rolling tables failed", slog.Any("error", err))
			report.Fail(SectionRollTables, KindRollTables, "", apperror.SafeMessage(err))
		}
	}

	// Factions are pages, so they follow the pages.
	if s.turnImp != nil && len(data.WorldTurn) > 0 {
		if err := s.turnImp.ImportWorldTurn(ctx, campaignID, data.WorldTurn, idMap, report); err != nil {
			slog.Warn("import world turn failed", slog.Any("error", err))
			report.Fail(SectionWorldTurn, KindFaction, "", apperror.SafeMessage(err))
		}
	}

	// The ways in are pages, so they follow the pages.
	if s.mystImp != nil && len(data.Mysteries) > 0 {
		if err := s.mystImp.ImportMysteries(ctx, campaignID, data.Mysteries, idMap, report); err != nil {
			slog.Warn("import mysteries failed", slog.Any("error", err))
			report.Fail(SectionMysteries, KindMystery, "", apperror.SafeMessage(err))
		}
	}

	// They belong to the heroes' pages, so they follow the pages.
	if s.threadImp != nil && len(data.HeroThreads) > 0 {
		if err := s.threadImp.ImportHeroThreads(ctx, campaignID, data.HeroThreads, idMap, report); err != nil {
			slog.Warn("import hero threads failed", slog.Any("error", err))
			report.Fail(SectionHeroThreads, KindHeroThread, "", apperror.SafeMessage(err))
		}
	}

	// Recipes name Armory item and character pages, so they follow the pages.
	if s.recipeImp != nil && len(data.Recipes) > 0 {
		if err := s.recipeImp.ImportRecipes(ctx, campaignID, userID, data.Recipes, idMap, report); err != nil {
			slog.Warn("import crafting recipes failed", slog.Any("error", err))
			report.Fail(SectionRecipes, KindRecipe, "", apperror.SafeMessage(err))
		}
	}

	// Quest sheets name pages, maps and the due-date calendar events, so they
	// come after all three.
	if s.questImp != nil && len(data.Quests) > 0 {
		if err := s.questImp.ImportQuests(ctx, campaignID, userID, data.Quests, idMap, report); err != nil {
			slog.Warn("import quest sheets failed", slog.Any("error", err))
			report.Fail(SectionQuests, KindQuest, "", apperror.SafeMessage(err))
		}
	}

	if report.HasFailures() {
		slog.Warn("campaign import completed with losses",
			slog.String("campaign", campaignID),
			slog.Int("failed_objects", report.Count()),
			slog.String("summary", report.Summary()),
		)
	}

	return campaign, report, nil
}

// restoreCharacterLists carries the owner's character and NPC lists across
// with the categories' new ids. A file without lists leaves them unset, so the
// campaign is seeded from its own categories on first read. When a listed
// category did not come back, both lists are cleared the same way rather than
// kept half-right.
func (s *ExportImportService) restoreCharacterLists(ctx context.Context, campaignID string, data *CampaignExport, idMap *IDMap, report *ImportReport) {
	exported := make(map[int]bool, len(data.EntityTypes))
	for _, et := range data.EntityTypes {
		exported[et.OriginalID] = true
	}
	chars, npcs, state := remapCharacterLists(data.Campaign.Settings, exported, idMap.EntityTypeIDs)
	var err error
	switch state {
	case listsRemapped:
		err = s.campaigns.UpdateCharacterLists(ctx, campaignID, chars, npcs)
	case listsLost:
		err = s.campaigns.ClearCharacterLists(ctx, campaignID)
	}
	if err != nil {
		slog.Warn("import character lists failed", slog.Any("error", err))
		report.Fail("campaign", "character and NPC lists", data.Campaign.Name, apperror.SafeMessage(err))
	}
}

// listsState is what remapCharacterLists found.
type listsState int

const (
	listsAbsent   listsState = iota // the file carries no lists
	listsRemapped                   // every listed category has its new id
	listsLost                       // a listed category was not restored
)

// remapCharacterLists reads the exported settings' character and NPC lists and
// maps each category id to its new one. An id the file has no category for was
// already stale in the source campaign and is dropped, as reading the lists
// there would.
func remapCharacterLists(settings json.RawMessage, exported map[int]bool, typeIDs map[int]int) (chars, npcs []int, state listsState) {
	if len(settings) == 0 {
		return nil, nil, listsAbsent
	}
	var st CampaignSettings
	if err := json.Unmarshal(settings, &st); err != nil {
		return nil, nil, listsAbsent
	}
	if st.CharacterTypeIDs == nil && st.NPCTypeIDs == nil {
		return nil, nil, listsAbsent
	}
	remap := func(ids *[]int) ([]int, bool) {
		out := []int{}
		if ids == nil {
			return out, true
		}
		for _, id := range *ids {
			if !exported[id] {
				continue
			}
			n, found := typeIDs[id]
			if !found {
				return nil, false
			}
			out = append(out, n)
		}
		return out, true
	}
	chars, okC := remap(st.CharacterTypeIDs)
	npcs, okN := remap(st.NPCTypeIDs)
	if !okC || !okN {
		return nil, nil, listsLost
	}
	return chars, npcs, listsRemapped
}

// Validate checks a CampaignExport for structural integrity before import.
// Returns nil if the export is valid, or an error describing the problem.
func (s *ExportImportService) Validate(data *CampaignExport) error {
	if data.Format != ExportFormat {
		return apperror.NewBadRequest(fmt.Sprintf("unsupported format %q", data.Format))
	}
	if data.Campaign.Name == "" {
		return apperror.NewBadRequest("campaign name is required")
	}
	if len(data.Media) > maxImportMediaFiles {
		return apperror.NewBadRequest(fmt.Sprintf("the export lists more than %d media files", maxImportMediaFiles))
	}

	// Check for duplicate entity type slugs.
	typeSlugs := make(map[string]bool)
	for _, et := range data.EntityTypes {
		if typeSlugs[et.Slug] {
			return apperror.NewBadRequest(fmt.Sprintf("duplicate entity type slug: %s", et.Slug))
		}
		typeSlugs[et.Slug] = true
	}

	// Check for duplicate entity slugs.
	entitySlugs := make(map[string]bool)
	for _, e := range data.Entities {
		if entitySlugs[e.Slug] {
			return apperror.NewBadRequest(fmt.Sprintf("duplicate entity slug: %s", e.Slug))
		}
		entitySlugs[e.Slug] = true
	}

	return nil
}

// ptrToString dereferences a *string or returns empty string.
func ptrToString(s *string) string {
	if s != nil {
		return *s
	}
	return ""
}

// campaignLinkRe matches "/campaigns/<id>" inside a saved home.
var campaignLinkRe = regexp.MustCompile(`(/campaigns/)[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)

// importDashboardLayout saves an exported campaign home. The column holds
// either one layout or the role-keyed shape; reading the second as the first
// succeeds with no rows and would blank every home, so the keyed shape is
// tried first and each role's layout is validated like a Customizer save.
func (s *ExportImportService) importDashboardLayout(ctx context.Context, idMap *IDMap, raw json.RawMessage) error {
	campaignID := idMap.CampaignID
	// The default home links into its own campaign; a copy must link to
	// itself, not to the campaign it was exported from.
	raw = campaignLinkRe.ReplaceAll(raw, []byte("${1}"+campaignID))
	raw = idMap.remapBlockCategories(raw)
	var roles RoleDashboardLayouts
	if err := json.Unmarshal(raw, &roles); err == nil && !roles.isEmpty() {
		for _, l := range []*DashboardLayout{roles.Default, roles.Player, roles.Scribe, roles.Director, roles.Guest} {
			if l == nil {
				continue
			}
			if err := validateDashboardLayout(ctx, campaignID, l); err != nil {
				return err
			}
		}
		out, err := json.Marshal(&roles)
		if err != nil {
			return fmt.Errorf("marshaling imported home layouts: %w", err)
		}
		str := string(out)
		return s.campaigns.UpdateDashboardLayoutRaw(ctx, campaignID, &str)
	}
	var single DashboardLayout
	if err := json.Unmarshal(raw, &single); err != nil {
		return nil
	}
	return s.campaigns.UpdateDashboardLayout(ctx, campaignID, &single)
}
