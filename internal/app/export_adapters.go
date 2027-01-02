// Package app — export_adapters.go provides adapter implementations that bridge
// plugin services to the campaign export/import interfaces. Each adapter converts
// plugin-specific types to the export model types defined in campaigns/export.go.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/addons"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/maps"
	"github.com/keyxmakerx/chronicle/internal/plugins/media"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
	"github.com/keyxmakerx/chronicle/internal/plugins/timeline"
	"github.com/keyxmakerx/chronicle/internal/widgets/notes"
	"github.com/keyxmakerx/chronicle/internal/widgets/posts"
	"github.com/keyxmakerx/chronicle/internal/widgets/relations"
	"github.com/keyxmakerx/chronicle/internal/widgets/tags"
)

// --- Entity Export Adapter ---

// entityExportAdapter implements campaigns.EntityExporter.
type entityExportAdapter struct {
	entitySvc   entities.EntityService
	tagSvc      tags.TagService
	relationSvc relations.RelationService
	// placeSvc carries a page's extra places in the tree; nil leaves them out.
	placeSvc entities.PlaceService
	// layouts carries each category's named layouts and the one each page
	// chose; nil leaves them out.
	layouts entities.PageLayoutService
	// fieldSwitch carries each category's answer to a game system's field
	// switch and the values it kept aside; nil leaves them out.
	fieldSwitch fieldSwitchBackup
}

// fieldSwitchBackup reads and restores the game system field switch for the
// campaign backup (entities' FieldSwitchService).
type fieldSwitchBackup interface {
	ForCampaign(ctx context.Context, campaignID string) (map[int]*entities.FieldSwitch, error)
	SetAsideForCampaign(ctx context.Context, campaignID string) (map[string]map[string]any, error)
	Restore(ctx context.Context, campaignID string, typeID int, sw *entities.FieldSwitch, userID string) error
	RestoreSetAside(ctx context.Context, campaignID string, typeID int, entityID string, values map[string]any) error
}

// categoryLayoutSaver checks and stores a category's named layouts
// (entities' service, which checks their blocks as the Customizer does).
type categoryLayoutSaver interface {
	SaveCategoryPageLayouts(ctx context.Context, campaignID string, typeID int, p entities.PageLayouts) error
}

// ExportEntities gathers all entity-related data for a campaign export.
func (a *entityExportAdapter) ExportEntities(ctx context.Context, campaignID string) (*campaigns.ExportEntityData, error) {
	data := &campaigns.ExportEntityData{}

	// Export entity types.
	etypes, err := a.entitySvc.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return nil, err
	}

	typeIDToSlug := make(map[int]string, len(etypes))
	for _, et := range etypes {
		typeIDToSlug[et.ID] = et.Slug
	}
	var typeLayouts map[int]entities.PageLayouts
	var pageKeys map[string]string
	if a.layouts != nil {
		typeLayouts = a.layouts.ForCampaign(ctx, campaignID)
		pageKeys = a.layouts.PageKeys(ctx, campaignID)
	}
	// A backup that dropped these would lose the GM's kept-aside values and
	// bring back an offer the owner already answered, so a failed read fails
	// the export.
	var switches map[int]*entities.FieldSwitch
	var keptAside map[string]map[string]any
	if a.fieldSwitch != nil {
		if switches, err = a.fieldSwitch.ForCampaign(ctx, campaignID); err != nil {
			return nil, err
		}
		if keptAside, err = a.fieldSwitch.SetAsideForCampaign(ctx, campaignID); err != nil {
			return nil, err
		}
	}
	for _, et := range etypes {
		var parentSlug *string
		if et.ParentTypeID != nil {
			if s, ok := typeIDToSlug[*et.ParentTypeID]; ok {
				parentSlug = &s
			}
		}

		fieldsJSON, err := json.Marshal(et.Fields)
		if err != nil {
			return nil, fmt.Errorf("marshal entity type fields: %w", err)
		}
		layoutJSON, err := json.Marshal(et.Layout)
		if err != nil {
			return nil, fmt.Errorf("marshal entity type layout: %w", err)
		}

		data.Types = append(data.Types, campaigns.ExportEntityType{
			OriginalID:      et.ID,
			Slug:            et.Slug,
			Name:            et.Name,
			NamePlural:      et.NamePlural,
			Icon:            et.Icon,
			Color:           et.Color,
			Description:     et.Description,
			PinnedEntityIDs: et.PinnedEntityIDs,
			DashboardLayout: et.DashboardLayout,
			Fields:          fieldsJSON,
			Layout:          layoutJSON,
			SortOrder:       et.SortOrder,
			IsDefault:       et.IsDefault,
			Enabled:         &et.Enabled,
			PresetCategory:  et.PresetCategory,
			ParentTypeSlug:  parentSlug,
			Claimable:       et.Claimable,
			NewPagesHidden:  et.NewPagesHiddenSetting,
			PageLayouts:     pageLayoutsJSON(typeLayouts[et.ID]),
			FieldSwitch:     exportFieldSwitch(switches[et.ID]),
		})
	}

	// Export all entities (paginated fetch, owner role = 3 sees everything).
	entitySlugToID := make(map[string]string)
	entityIDToSlug := make(map[string]string)
	entityIDToParentID := make(map[string]*string)

	const ownerRole = 3
	page := 1
	for {
		ents, _, err := a.entitySvc.List(ctx, campaignID, 0, ownerRole, "", entities.ListOptions{
			Page:    page,
			PerPage: 100,
			// A backup must carry the goods kept out of lists.
			ShopGoods: entities.ShopGoodsInclude,
		})
		if err != nil {
			return nil, err
		}
		if len(ents) == 0 {
			break
		}

		for _, e := range ents {
			entitySlugToID[e.Slug] = e.ID
			entityIDToSlug[e.ID] = e.Slug
			entityIDToParentID[e.ID] = e.ParentID

			var fieldsData json.RawMessage
			if e.FieldsData != nil {
				fieldsData, _ = json.Marshal(e.FieldsData)
			}
			var fieldOverrides json.RawMessage
			if e.FieldOverrides != nil {
				fieldOverrides, _ = json.Marshal(e.FieldOverrides)
			}
			var popupConfig json.RawMessage
			if e.PopupConfig != nil {
				popupConfig, _ = json.Marshal(e.PopupConfig)
			}

			exportEntity := campaigns.ExportEntity{
				OriginalID:     e.ID,
				EntityTypeSlug: typeIDToSlug[e.EntityTypeID],
				Name:           e.Name,
				Slug:           e.Slug,
				Entry:          e.Entry,
				EntryHTML:      e.EntryHTML,
				ImagePath:      e.ImagePath,
				CoverImagePath: e.CoverImagePath,
				TypeLabel:      e.TypeLabel,
				IsPrivate:      e.IsPrivate,
				IsTemplate:     e.IsTemplate,
				ShopGood:       e.ShopGood,
				Playable:       e.Playable,
				Visibility:     string(e.Visibility),
				FieldsData:     fieldsData,
				FieldOverrides: fieldOverrides,
				PopupConfig:    popupConfig,
				Layout:         pageKeys[e.ID],
			}
			if kept := keptAside[e.ID]; len(kept) > 0 {
				exportEntity.SetAside, _ = json.Marshal(kept)
			}
			names, err := a.entitySvc.GetAliases(ctx, e.ID)
			if err != nil {
				return nil, fmt.Errorf("export other names of page %q: %w", e.Name, err)
			}
			for _, n := range names {
				exportEntity.OtherNames = append(exportEntity.OtherNames, n.Alias)
			}

			// A hidden page may still hold the people it was shared with, for
			// when it is shown again; they travel with it.
			if e.Visibility == entities.VisibilityCustom || e.IsPrivate {
				perms, err := a.entitySvc.GetEntityPermissions(ctx, e.ID)
				if err != nil && !isNotFound(err) {
					return nil, fmt.Errorf("export page permissions: %w", err)
				}
				if err == nil {
					for _, p := range perms {
						exportEntity.Permissions = append(exportEntity.Permissions, campaigns.ExportEntityPermission{
							SubjectType: string(p.SubjectType),
							SubjectID:   p.SubjectID,
							Permission:  string(p.Permission),
						})
					}
				}
			}

			data.Entities = append(data.Entities, exportEntity)
		}

		page++
	}

	// Resolve parent slugs (second pass after all entities are loaded).
	for i, e := range data.Entities {
		if parentID := entityIDToParentID[e.OriginalID]; parentID != nil {
			if slug, ok := entityIDToSlug[*parentID]; ok {
				data.Entities[i].ParentSlug = &slug
			}
		}
	}

	// Extra places a page is listed in the tree, by the parent's slug like the
	// real parent. Read without a viewer filter: export is the owner's copy.
	if a.placeSvc != nil {
		places, err := a.placeSvc.ExportPlaces(ctx, campaignID)
		if err != nil {
			return nil, err
		}
		slugsByEntity := make(map[string][]string)
		for _, p := range places {
			if slug, ok := entityIDToSlug[p.ParentEntityID]; ok {
				slugsByEntity[p.EntityID] = append(slugsByEntity[p.EntityID], slug)
			}
		}
		for i, e := range data.Entities {
			data.Entities[i].AlsoListedUnder = slugsByEntity[e.OriginalID]
		}
	}

	// Export tags.
	allTags, err := a.tagSvc.ListByCampaign(ctx, campaignID, true)
	if err != nil {
		return nil, err
	}

	tagIDToSlug := make(map[int]string, len(allTags))
	for _, t := range allTags {
		tagIDToSlug[t.ID] = t.Slug
		data.Tags = append(data.Tags, campaigns.ExportTag{
			OriginalID: t.ID,
			Name:       t.Name,
			Slug:       t.Slug,
			// The stored colour, so a tag that follows this campaign's
			// colour follows the importing campaign's.
			Color:  t.StoredColor(),
			DmOnly: t.DmOnly,
		})
	}

	// Export entity-tag associations.
	entityIDs := make([]string, 0, len(entitySlugToID))
	for _, id := range entitySlugToID {
		entityIDs = append(entityIDs, id)
	}
	if len(entityIDs) > 0 {
		tagMap, err := a.tagSvc.GetEntityTagsBatch(ctx, entityIDs, true)
		if err != nil {
			return nil, err
		}
		for entityID, entityTags := range tagMap {
			entitySlug := entityIDToSlug[entityID]
			for _, t := range entityTags {
				tagSlug := tagIDToSlug[t.ID]
				if entitySlug != "" && tagSlug != "" {
					data.EntityTags = append(data.EntityTags, campaigns.ExportEntityTag{
						EntitySlug: entitySlug,
						TagSlug:    tagSlug,
					})
				}
			}
		}
	}

	// Export relations.
	// Relations are per-entity, so we collect from all entities and deduplicate.
	seenRelations := make(map[string]bool)
	for entityID := range entityIDToSlug {
		rels, err := a.relationSvc.ListByEntity(ctx, campaignID, entityID)
		if err != nil {
			if !isNotFound(err) {
				return nil, fmt.Errorf("export relations: %w", err)
			}
			continue
		}
		for _, r := range rels {
			// Deduplicate: each relation appears twice (source→target and target→source).
			key := fmt.Sprintf("%d", r.ID)
			if seenRelations[key] {
				continue
			}
			seenRelations[key] = true

			sourceSlug := entityIDToSlug[r.SourceEntityID]
			targetSlug := entityIDToSlug[r.TargetEntityID]
			if sourceSlug == "" || targetSlug == "" {
				continue
			}

			data.Relations = append(data.Relations, campaigns.ExportRelation{
				SourceEntitySlug:    sourceSlug,
				TargetEntitySlug:    targetSlug,
				RelationType:        r.RelationType,
				ReverseRelationType: r.ReverseRelationType,
				Metadata:            r.Metadata,
				DmOnly:              r.DmOnly,
			})
		}
	}

	return data, nil
}

// --- Calendar Export Adapter ---

// calendarExportAdapter implements campaigns.CalendarExporter.
type calendarExportAdapter struct {
	svc calendar.CalendarService
	// versions carries pages' era versions; nil leaves them out.
	versions calendar.EraVersionService
}

// isNotFound reports whether err is an apperror.AppError carrying a 404 —
// the "no calendar" case ExportCalendar's caller (ExportImportService.Export)
// already treats as "skip this section" rather than a hard failure.
func isNotFound(err error) bool {
	var ae *apperror.AppError
	return errors.As(err, &ae) && ae.Code == http.StatusNotFound
}

// ExportCalendar walks one campaign calendar into campaigns.ExportCalendarData
// for a campaign backup, as a declared SYSTEM caller (ADR-049) that bypasses
// the per-user visibility layer entirely — a backup must capture dm_only
// events, hidden moons and GM-only calendars, or a restore silently loses
// content the campaign actually had.
//
// The envelope's "calendar" key stays singular for backward compatibility:
// it holds the campaign's DEFAULT calendar (the first by sort order if none
// is marked default), and any further calendars ride on its
// AdditionalCalendars. campaigns.IDMap.CalendarID still names the default.
func (a *calendarExportAdapter) ExportCalendar(ctx context.Context, campaignID string, entitySlugLookup func(string) string) (*campaigns.ExportCalendarData, error) {
	const ownerRole = 3
	systemViewer := permissions.SystemViewer(ownerRole)

	cal, err := a.svc.GetDefaultCalendarForViewer(ctx, campaignID, systemViewer)
	if err != nil {
		if !isNotFound(err) {
			return nil, err
		}
		// No calendar is marked default — could be a campaign with zero
		// calendars (the common case, and the caller treats this NotFound as
		// "skip"), or one whose calendars predate SetDefaultCalendar ever
		// being called. Fall back to the first by sort order rather than
		// silently exporting nothing when a calendar clearly exists.
		cals, listErr := a.svc.ListCalendars(ctx, campaignID, systemViewer)
		if listErr != nil {
			return nil, listErr
		}
		if len(cals) == 0 {
			return nil, err
		}
		cal, err = a.svc.GetCalendarForViewer(ctx, cals[0].ID, campaignID, systemViewer)
		if err != nil {
			return nil, err
		}
	}

	data, err := a.exportOne(ctx, cal, campaignID, systemViewer, entitySlugLookup, true)
	if err != nil {
		return nil, err
	}

	// Every other calendar rides on the primary's AdditionalCalendars so the
	// envelope stays one singular "calendar" key that older importers still
	// read; they simply ignore the extras.
	others, err := a.svc.ListCalendars(ctx, campaignID, systemViewer)
	if err != nil {
		return nil, err
	}
	for _, o := range others {
		if o.ID == cal.ID {
			continue
		}
		full, err := a.svc.GetCalendarForViewer(ctx, o.ID, campaignID, systemViewer)
		if err != nil {
			return nil, err
		}
		extra, err := a.exportOne(ctx, full, campaignID, systemViewer, entitySlugLookup, false)
		if err != nil {
			return nil, err
		}
		data.AdditionalCalendars = append(data.AdditionalCalendars, *extra)
	}
	return data, nil
}

// exportPageVersions lists the pages' versions for one era.
func (a *calendarExportAdapter) exportPageVersions(ctx context.Context, eraID int, entitySlugLookup func(string) string) ([]campaigns.ExportEraPageVersion, error) {
	if a.versions == nil {
		return nil, nil
	}
	vs, err := a.versions.ForEra(ctx, eraID)
	if err != nil && !isNotFound(err) {
		return nil, fmt.Errorf("export era page versions: %w", err)
	}
	var out []campaigns.ExportEraPageVersion
	for _, v := range vs {
		slug := entitySlugLookup(v.EntityID)
		if slug == "" {
			continue
		}
		out = append(out, campaigns.ExportEraPageVersion{
			EntitySlug: slug, Name: v.Name, Entry: v.Entry, EntryHTML: v.EntryHTML, FieldsData: v.FieldsData,
		})
	}
	return out, nil
}

// exportOne walks a single calendar. Event kinds are campaign-scoped, so only
// the primary calendar (withKinds) carries them; repeating them on every
// calendar would make the import create each kind once per calendar.
func (a *calendarExportAdapter) exportOne(ctx context.Context, cal *calendar.Calendar, campaignID string, systemViewer permissions.Viewer, entitySlugLookup func(string) string, withKinds bool) (*campaigns.ExportCalendarData, error) {
	events, err := a.svc.ListAllEventsForCalendar(ctx, cal.ID, campaignID, systemViewer)
	if err != nil {
		return nil, err
	}

	// EventKind id → slug, for Event.KindID → ExportCalendarEvent.Category.
	kindSlugByID := make(map[int]string, len(cal.EventKinds))
	for _, k := range cal.EventKinds {
		kindSlugByID[k.ID] = k.Slug
	}

	data := &campaigns.ExportCalendarData{
		Ref:              cal.ID,
		Name:             cal.Name,
		Description:      cal.Description,
		Mode:             cal.Mode,
		Visibility:       cal.Visibility,
		VisibilityRules:  cal.VisibilityRules,
		EpochName:        cal.EpochName,
		CurrentYear:      cal.CurrentYear,
		CurrentMonth:     cal.CurrentMonth,
		CurrentDay:       cal.CurrentDay,
		CurrentHour:      cal.CurrentHour,
		CurrentMinute:    cal.CurrentMinute,
		HoursPerDay:      cal.HoursPerDay,
		MinutesPerHour:   cal.MinutesPerHour,
		SecondsPerMinute: cal.SecondsPerMinute,
		LeapYearEvery:    cal.LeapYearEvery,
		LeapYearOffset:   cal.LeapYearOffset,
		// Additive settings on ExportCalendarData; see its doc comment.
		Hemisphere:         cal.Hemisphere,
		ForecastsEnabled:   cal.ForecastsEnabled,
		MonthStartsNewWeek: cal.MonthStartsNewWeek,
		TracksRealTime:     cal.TracksRealTime,
		RealTimeZone:       cal.RealTimeZone,
	}

	for _, m := range cal.Months {
		data.Months = append(data.Months, campaigns.ExportCalendarMonth{
			Name: m.Name, Days: m.Days, SortOrder: m.SortOrder,
			IsIntercalary: m.IsIntercalary, LeapYearDays: m.LeapYearDays,
		})
	}
	for _, w := range cal.Weekdays {
		data.Weekdays = append(data.Weekdays, campaigns.ExportCalendarWeekday{
			Name: w.Name, SortOrder: w.SortOrder, IsRestDay: w.IsRestDay,
		})
	}
	for _, m := range cal.Moons {
		// Always write a non-nil pointer: a fresh export must never itself
		// produce the "unknown, pre-V5 backup" shape ImportCalendar treats
		// as hidden — see ExportCalendarMoon's doc comment.
		hidden := m.HiddenFromPlayers
		var moonLoreSlug *string
		if m.LoreEntityID != nil {
			if s := entitySlugLookup(*m.LoreEntityID); s != "" {
				moonLoreSlug = &s
			}
		}
		em := campaigns.ExportCalendarMoon{
			Ref: m.ID, Name: m.Name, CycleDays: m.CycleDays, PhaseOffset: m.PhaseOffset,
			Color: m.Color, HiddenFromPlayers: &hidden,
			BaseDesign: m.BaseDesign, Tint: m.Tint, PhaseSource: m.PhaseSource,
			Size: m.Size, OrbitSpeed: m.OrbitSpeed, LoreEntitySlug: moonLoreSlug,
		}
		if m.Manual() {
			em.PhaseMode, em.StateNames = m.PhaseMode, m.StateNames
			for _, k := range m.Marks {
				em.Marks = append(em.Marks, campaigns.ExportCalendarMoonMark{
					Year: k.Year, Month: k.Month, Day: k.Day, State: k.State, Shown: k.Shown,
				})
			}
		}
		for _, r := range m.Reveals {
			er := campaigns.ExportCalendarMoonReveal{Kind: r.Kind}
			if r.Start != nil {
				er.Start = &campaigns.ExportCalendarDate{Year: r.Start.Year, Month: r.Start.Month, Day: r.Start.Day}
			}
			if r.End != nil {
				er.End = &campaigns.ExportCalendarDate{Year: r.End.Year, Month: r.End.Month, Day: r.End.Day}
			}
			if r.EventID != nil {
				er.EventRef = *r.EventID
			}
			em.Reveals = append(em.Reveals, er)
		}
		data.Moons = append(data.Moons, em)
	}
	for _, s := range cal.Seasons {
		data.Seasons = append(data.Seasons, campaigns.ExportCalendarSeason{
			Ref: s.ID, Name: s.Name, StartMonth: s.StartMonth, StartDay: s.StartDay,
			EndMonth: s.EndMonth, EndDay: s.EndDay, Description: s.Description,
			Color: s.Color, WeatherEffect: s.WeatherEffect,
		})
	}
	data.EraLook = &campaigns.ExportCalendarEraLook{
		ColorsOn: cal.EraLook.ColorsOn, Feel: cal.EraLook.Feel,
		Intensity: cal.EraLook.Intensity, Speed: cal.EraLook.Speed,
	}
	data.Sun = &campaigns.ExportCalendarSun{Kind: cal.Sun.Kind, Color: cal.Sun.Color, Style: cal.Sun.Style}
	data.AskWhenDayPasses, data.AskAtNightEnd = cal.AskWhenDayPasses, cal.AskAtNightEnd
	for _, e := range cal.Eras {
		var loreSlug *string
		if e.LoreEntityID != nil {
			if s := entitySlugLookup(*e.LoreEntityID); s != "" {
				loreSlug = &s
			}
		}
		pageVersions, err := a.exportPageVersions(ctx, e.ID, entitySlugLookup)
		if err != nil {
			return nil, err
		}
		data.Eras = append(data.Eras, campaigns.ExportCalendarEra{
			Name: e.Name, StartYear: e.StartYear, StartMonth: e.StartMonth, StartDay: e.StartDay,
			EndYear: e.EndYear, EndMonth: e.EndMonth, EndDay: e.EndDay,
			Description: e.Description, Color: e.Color, SortOrder: e.SortOrder,
			Color2: e.Color2, Style: e.Style, Feel: e.Feel, LoreEntitySlug: loreSlug,
			DMNote: e.DMNote, HiddenUntilBegins: e.HiddenUntilBegins,
			PageVersions: pageVersions,
		})
	}
	for _, k := range cal.EventKinds {
		if !withKinds {
			break
		}
		data.EventCategories = append(data.EventCategories, campaigns.ExportEventCategory{
			Slug: k.Slug, Name: k.Name, Icon: k.Icon, Color: k.Color, SortOrder: k.SortOrder,
			DefaultAnnounced: k.DefaultAnnounced,
		})
	}

	// Cycles/Festivals/Weather: cal already carries these eager-loaded
	// sub-resources (GetCalendarForViewer / GetDefaultCalendarForViewer),
	// same as Months/Weekdays/Moons/Seasons/Eras above.
	for _, c := range cal.Cycles {
		ec := campaigns.ExportCalendarCycle{
			Name: c.Name, CycleLength: c.CycleLength, Type: c.Type, SortOrder: c.SortOrder,
		}
		for _, entry := range c.Entries {
			ec.Entries = append(ec.Entries, campaigns.ExportCalendarCycleEntry{
				Name: entry.Name, Icon: entry.Icon, YearOffset: entry.YearOffset, SortOrder: entry.SortOrder,
			})
		}
		data.Cycles = append(data.Cycles, ec)
	}
	for _, f := range cal.Festivals {
		data.Festivals = append(data.Festivals, campaigns.ExportCalendarFestival{
			Name: f.Name, Month: f.Month, Day: f.Day, AfterMonth: f.AfterMonth,
			Description: f.Description, Color: f.Color, Icon: f.Icon, SortOrder: f.SortOrder,
		})
	}
	if w := cal.Weather; w != nil {
		reading := exportWeatherReading(w.PresetID, w.PresetLabel, w.Icon, w.Color, w.TemperatureCelsius,
			w.Wind, w.Precipitation, w.ZoneID, w.ZoneName, w.Description)
		data.Weather = &reading
	}

	// Day weather, hand-set moons' marks and event rolls live behind the
	// calendar's backup half; a service without it (a test fake) has none.
	backup, _ := a.svc.(calendar.BackupService)
	var rolls map[string]calendar.EventRollBackup
	if backup != nil {
		days, err := backup.DayWeatherForBackup(ctx, cal.ID, campaignID, systemViewer)
		if err != nil {
			return nil, fmt.Errorf("export day weather: %w", err)
		}
		for _, d := range days {
			data.WeatherDays = append(data.WeatherDays, exportWeatherDay(d))
		}
		if rolls, err = backup.EventRollsForBackup(ctx, cal.ID, campaignID, systemViewer); err != nil {
			return nil, fmt.Errorf("export event rolls: %w", err)
		}
		ws, err := a.svc.GetWeatherSettings(ctx, cal.ID, campaignID, systemViewer)
		if err != nil {
			return nil, fmt.Errorf("export weather settings: %w", err)
		}
		kinds, err := json.Marshal(ws.Kinds)
		if err != nil {
			return nil, fmt.Errorf("export kinds of weather: %w", err)
		}
		data.WeatherSettings = &campaigns.ExportCalendarWeatherSettings{
			Climate: ws.Climate, Continuity: ws.Continuity, ForecastDays: ws.ForecastDays, Kinds: kinds,
		}
	}
	if pb, ok := a.svc.(calendar.PlaceBackupService); ok {
		if err := exportPlaceWeather(ctx, pb, cal.ID, campaignID, systemViewer, entitySlugLookup, data); err != nil {
			return nil, err
		}
	}

	overrides, err := a.svc.ListOccurrenceOverrides(ctx, cal.ID, campaignID, systemViewer)
	if err != nil {
		return nil, err
	}

	for _, evt := range events {
		// Only an event that repeats by its rule carries one out.
		var rule json.RawMessage
		if evt.RecurrenceRule != nil && derefStr(evt.RecurrenceType) == calendar.RecurrenceByRule {
			if rule, err = json.Marshal(evt.RecurrenceRule); err != nil {
				return nil, fmt.Errorf("export recurrence rule: %w", err)
			}
		}
		var eventOverrides []campaigns.ExportCalendarEventOverride
		for _, o := range overrides[evt.ID] {
			eventOverrides = append(eventOverrides, campaigns.ExportCalendarEventOverride{
				Year: o.Year, Month: o.Month, Day: o.Day, Action: o.Action,
				NewYear: o.NewYear, NewMonth: o.NewMonth, NewDay: o.NewDay,
			})
		}
		var entitySlug *string
		if evt.EntityID != nil {
			if s := entitySlugLookup(*evt.EntityID); s != "" {
				entitySlug = &s
			}
		}
		var category *string
		if evt.KindID != nil {
			if slug, ok := kindSlugByID[*evt.KindID]; ok {
				category = &slug
			}
		}
		data.Events = append(data.Events, campaigns.ExportCalendarEvent{
			Name: evt.Name, Description: evt.Description, DescriptionHTML: evt.DescriptionHTML,
			EntitySlug: entitySlug, Year: evt.Year, Month: evt.Month, Day: evt.Day,
			StartHour: evt.StartHour, StartMinute: evt.StartMinute,
			EndYear: evt.EndYear, EndMonth: evt.EndMonth, EndDay: evt.EndDay,
			EndHour: evt.EndHour, EndMinute: evt.EndMinute,
			IsRecurring: evt.IsRecurring, RecurrenceType: evt.RecurrenceType,
			RecurrenceInterval: evt.RecurrenceInterval,
			RecurrenceEndYear:  evt.RecurrenceEndYear, RecurrenceEndMonth: evt.RecurrenceEndMonth, RecurrenceEndDay: evt.RecurrenceEndDay,
			RecurrenceMaxOccurrences: evt.RecurrenceMaxOccurrences,
			Visibility:               evt.Visibility, VisibilityRules: evt.VisibilityRules,
			Category:  category,
			Announced: evt.Announced, Tier: evt.Tier, Color: evt.Color, Icon: evt.Icon,
			AllDay: evt.AllDay, Payload: evt.Payload,
			Ref: evt.ID, RecurrenceRule: rule, Overrides: eventOverrides,
			Status: backupStatus(evt.Status), Outcome: evt.Outcome,
			MovedFromYear: evt.MovedFromYear, MovedFromMonth: evt.MovedFromMonth, MovedFromDay: evt.MovedFromDay,
			AskAfter: evt.AskAfter,
		})
		if r, ok := rolls[evt.ID]; ok {
			roll, err := exportEventRoll(r)
			if err != nil {
				return nil, err
			}
			data.Events[len(data.Events)-1].Roll = roll
		}
	}

	return data, nil
}

// exportWeatherReading flattens a reading, the calendar's current one or a
// day's, into the backup's shape.
func exportWeatherReading(presetID, presetLabel, icon, color *string, temp *float64, wind *calendar.Wind,
	precip *calendar.Precipitation, zoneID, zoneName, description *string) campaigns.ExportCalendarWeather {
	out := campaigns.ExportCalendarWeather{
		PresetID: presetID, PresetLabel: presetLabel, Icon: icon, Color: color,
		TemperatureCelsius: temp, ZoneID: zoneID, ZoneName: zoneName, Description: description,
	}
	if wind != nil {
		out.WindSpeedKPH, out.WindSpeedTier = wind.SpeedKPH, wind.SpeedTier
		out.WindDirection, out.WindDirectionDegrees = wind.Direction, wind.DirectionDegrees
	}
	if precip != nil {
		out.PrecipitationType, out.PrecipitationIntensity = precip.Type, precip.Intensity
	}
	return out
}

// exportEventRoll carries an event's roll and nights into the backup.
func exportEventRoll(r calendar.EventRollBackup) (*campaigns.ExportCalendarEventRoll, error) {
	cfg, err := json.Marshal(r.Config)
	if err != nil {
		return nil, fmt.Errorf("export event roll: %w", err)
	}
	out := &campaigns.ExportCalendarEventRoll{Config: cfg, TableName: r.TableName}
	for _, n := range r.Nights {
		out.Nights = append(out.Nights, campaigns.ExportCalendarRollNight{
			Year: n.Year, Month: n.Month, Day: n.Day, Total: n.Total, Faces: n.Faces,
			Entry: n.Entry, Source: n.Source, Locked: n.Locked, Told: n.Told,
		})
	}
	return out, nil
}

// timelineExportAdapter implements campaigns.TimelineExporter.
type timelineExportAdapter struct {
	svc timeline.TimelineService
}

// ExportTimelines gathers timeline data for a campaign export.
func (a *timelineExportAdapter) ExportTimelines(ctx context.Context, campaignID string, entitySlugLookup func(string) string) ([]campaigns.ExportTimeline, error) {
	// A campaign export is a declared SYSTEM caller (ADR-049): it walks the
	// owner's own rows with no per-request identity, stated explicitly rather
	// than inferred from an empty userID.
	const ownerRole = 3
	systemViewer := permissions.SystemViewer(ownerRole)
	timelines, err := a.svc.ListTimelines(ctx, campaignID, systemViewer)
	if err != nil {
		return nil, err
	}

	var result []campaigns.ExportTimeline
	for _, tl := range timelines {
		et := campaigns.ExportTimeline{
			Name:            tl.Name,
			Description:     tl.Description,
			DescriptionHTML: tl.DescriptionHTML,
			Color:           tl.Color,
			Icon:            tl.Icon,
			Visibility:      tl.Visibility,
			VisibilityRules: tl.VisibilityRules,
			SortOrder:       tl.SortOrder,
			ZoomDefault:     tl.ZoomDefault,
			CalendarRef:     tl.CalendarID,
			NoCalendar:      !tl.HasCalendar(),
		}

		// Standalone events travel here; calendar events travel in the
		// calendar section, and only the timeline's links to them here.
		// Build event ID → export index map for connection references.
		eventIDToIndex := make(map[string]int)
		events, err := a.svc.ListTimelineEvents(ctx, tl.ID, campaignID, systemViewer)
		if err != nil && !isNotFound(err) {
			return nil, fmt.Errorf("export events of timeline %q: %w", tl.Name, err)
		}
		if err == nil {
			for _, evt := range events {
				// A timeline event is either standalone or a calendar event
				// shown on it; the latter travels as a link.
				if evt.Source != "standalone" {
					et.CalendarEventLinks = append(et.CalendarEventLinks, campaigns.ExportTimelineEventLink{
						EventRef: evt.EventID, Label: evt.Label, ColorOverride: evt.ColorOverride,
						VisibilityOverride: evt.VisibilityOverride, VisibilityRules: evt.VisibilityRules,
					})
					continue
				}
				var entitySlug *string
				if evt.EventEntityID != nil {
					s := entitySlugLookup(*evt.EventEntityID)
					if s != "" {
						entitySlug = &s
					}
				}
				idx := len(et.Events)
				eventIDToIndex[evt.EventID] = idx
				out := campaigns.ExportTimelineEvent{
					Name: evt.EventName, EntitySlug: entitySlug,
					Year: evt.EventYear, Month: evt.EventMonth, Day: evt.EventDay,
					EndYear: evt.EventEndYear, EndMonth: evt.EventEndMonth, EndDay: evt.EventEndDay,
					Category: evt.EventCategory, Visibility: evt.EventVisibility,
					VisibilityRules: evt.VisibilityRules,
					DisplayOrder:    evt.DisplayOrder, Label: evt.Label, Color: evt.ColorOverride,
				}
				// The timeline's event list carries no text, times of day or
				// repeat; the event itself does.
				if full, err := a.svc.GetStandaloneEvent(ctx, evt.EventID); err == nil {
					out.Description, out.DescriptionHTML = full.Description, full.DescriptionHTML
					out.StartHour, out.StartMinute = full.StartHour, full.StartMinute
					out.EndHour, out.EndMinute = full.EndHour, full.EndMinute
					out.IsRecurring, out.RecurrenceType = full.IsRecurring, full.RecurrenceType
				} else if !isNotFound(err) {
					return nil, fmt.Errorf("export timeline event %q: %w", evt.EventName, err)
				}
				et.Events = append(et.Events, out)
			}
		}

		// Export connections between exported events.
		connections, err := a.svc.ListConnections(ctx, tl.ID, events)
		if err != nil && !isNotFound(err) {
			return nil, fmt.Errorf("export timeline connections: %w", err)
		}
		if err == nil {
			for _, c := range connections {
				srcIdx, srcOK := eventIDToIndex[c.SourceID]
				tgtIdx, tgtOK := eventIDToIndex[c.TargetID]
				if !srcOK || !tgtOK {
					continue // Skip connections to non-exported events.
				}
				et.Connections = append(et.Connections, campaigns.ExportEventConnection{
					SourceIndex: srcIdx,
					TargetIndex: tgtIdx,
					Label:       c.Label,
					Color:       c.Color,
					Style:       c.Style,
				})
			}
		}

		// Export entity groups (swim lanes).
		groups, err := a.svc.ListEntityGroups(ctx, tl.ID, campaignID, systemViewer)
		if err != nil && !isNotFound(err) {
			return nil, fmt.Errorf("export timeline groups: %w", err)
		}
		if err == nil {
			for _, g := range groups {
				eg := campaigns.ExportEntityGroup{
					Name:      g.Name,
					Color:     g.Color,
					SortOrder: g.SortOrder,
				}
				for _, m := range g.Members {
					slug := entitySlugLookup(m.EntityID)
					if slug != "" {
						eg.Members = append(eg.Members, slug)
					}
				}
				et.EntityGroups = append(et.EntityGroups, eg)
			}
		}

		result = append(result, et)
	}

	return result, nil
}

// --- Session Export Adapter ---

// sessionExportAdapter implements campaigns.SessionExporter.
type sessionExportAdapter struct {
	svc sessions.SessionService
	// pictures carries each night's picture. Nil-safe.
	pictures sessions.NightPictureStore
	// presence carries the corrections to who was at each night. Nil-safe.
	presence sessions.NightPresenceStore
}

// ExportSessions gathers session data for a campaign export.
func (a *sessionExportAdapter) ExportSessions(ctx context.Context, campaignID string, entitySlugLookup func(string) string) ([]campaigns.ExportSession, error) {
	allSessions, err := a.svc.ListSessions(ctx, campaignID)
	if err != nil {
		return nil, err
	}

	var result []campaigns.ExportSession
	for _, listed := range allSessions {
		// The list carries neither the recap nor the linked pages; the night
		// itself does.
		sess, err := a.svc.GetSession(ctx, listed.ID)
		if err != nil {
			return nil, fmt.Errorf("export game night %q: %w", listed.Name, err)
		}
		es := campaigns.ExportSession{
			Name:                 sess.Name,
			Summary:              sess.Summary,
			Notes:                sess.Notes,
			NotesHTML:            sess.NotesHTML,
			Recap:                sess.Recap,
			RecapHTML:            sess.RecapHTML,
			ScheduledDate:        sess.ScheduledDate,
			ScheduledTime:        sess.ScheduledTime,
			CalendarYear:         sess.CalendarYear,
			CalendarMonth:        sess.CalendarMonth,
			CalendarDay:          sess.CalendarDay,
			Status:               sess.Status,
			IsRecurring:          sess.IsRecurring,
			RecurrenceType:       sess.RecurrenceType,
			RecurrenceInterval:   sess.RecurrenceInterval,
			RecurrenceDayOfWeek:  sess.RecurrenceDayOfWeek,
			RecurrenceEndDate:    sess.RecurrenceEndDate,
			RecurrenceDayOfMonth: sess.RecurrenceDayOfMonth,
			SortOrder:            sess.SortOrder,
		}
		if a.pictures != nil {
			if es.PictureID, err = a.pictures.Picture(ctx, sess.ID, ""); err != nil {
				return nil, fmt.Errorf("export game night %q: %w", listed.Name, err)
			}
		}

		for _, n := range sess.NightRecaps {
			es.NightRecaps = append(es.NightRecaps, campaigns.ExportNightRecap{
				Date: n.Date, Recap: n.Recap, RecapHTML: n.RecapHTML, PictureID: n.PictureID,
			})
		}

		if a.presence != nil {
			list, err := a.presence.List(ctx, sess.ID)
			if err != nil {
				return nil, fmt.Errorf("export game night %q: %w", listed.Name, err)
			}
			for _, p := range list {
				es.Presence = append(es.Presence, campaigns.ExportNightPresence{Date: p.Date, UserID: p.UserID, WasThere: p.WasThere})
			}
		}

		// Session entities.
		for _, se := range sess.Entities {
			slug := entitySlugLookup(se.EntityID)
			if slug != "" {
				es.Entities = append(es.Entities, campaigns.ExportSessionEntity{
					EntitySlug: slug,
					Role:       se.Role,
				})
			}
		}

		// Session attendees (RSVP statuses).
		for _, att := range sess.Attendees {
			es.Attendees = append(es.Attendees, campaigns.ExportAttendee{
				UserID: att.UserID,
				Status: att.Status,
			})
		}

		result = append(result, es)
	}

	return result, nil
}

// --- Map Export Adapter ---

// mapExportAdapter implements campaigns.MapExporter.
type mapExportAdapter struct {
	mapSvc     maps.MapService
	drawingSvc maps.DrawingService
	hexSvc     maps.HexService
}

// ExportMapFrame returns the campaign's chosen map frame, "" for the default.
func (a *mapExportAdapter) ExportMapFrame(ctx context.Context, campaignID string) (string, error) {
	frame, err := a.mapSvc.GetCampaignFrame(ctx, campaignID)
	if frame == maps.DefaultFrame {
		frame = ""
	}
	return frame, err
}

// ExportMaps gathers map data for a campaign export.
func (a *mapExportAdapter) ExportMaps(ctx context.Context, campaignID string, entitySlugLookup func(string) string) ([]campaigns.ExportMap, error) {
	allMaps, err := a.mapSvc.ListMaps(ctx, campaignID)
	if err != nil {
		return nil, err
	}

	const ownerRole = 3
	var result []campaigns.ExportMap
	for _, m := range allMaps {
		em := campaigns.ExportMap{
			Ref:         m.ID,
			Name:        m.Name,
			Description: m.Description,
			ImageID:     m.ImageID,
			ImageWidth:  m.ImageWidth,
			ImageHeight: m.ImageHeight,
			SortOrder:   m.SortOrder,

			BackgroundColor: m.BackgroundColor,
		}
		if m.Display != nil {
			em.Display, _ = json.Marshal(m.Display)
		}
		if a.hexSvc != nil {
			b, err := a.hexSvc.BackupLayer(ctx, campaignID, m.ID)
			if err != nil && !isNotFound(err) {
				return nil, fmt.Errorf("export hexes of map %q: %w", m.Name, err)
			}
			if b != nil {
				em.Hex = exportHexLayer(b)
			}
		}

		// Markers (owner role sees all).
		markers, err := a.mapSvc.ListMarkers(ctx, campaignID, m.ID, ownerRole, "")
		if err != nil && !isNotFound(err) {
			return nil, fmt.Errorf("export pins of map %q: %w", m.Name, err)
		}
		if err == nil {
			for _, mk := range markers {
				var entitySlug *string
				if mk.EntityID != nil {
					s := entitySlugLookup(*mk.EntityID)
					if s != "" {
						entitySlug = &s
					}
				}
				em.Markers = append(em.Markers, campaigns.ExportMarker{
					Name: mk.Name, Description: mk.Description,
					X: mk.X, Y: mk.Y, Icon: mk.Icon, Color: mk.Color,
					EntitySlug: entitySlug, Visibility: mk.Visibility,
					VisibilityRules: mk.VisibilityRules,
					LinkedMapRef:    mk.LinkedMapID,
					PinCategory:     mk.PinCategory,
				})
			}
		}

		// Layers.
		layers, err := a.drawingSvc.ListLayers(ctx, m.ID)
		if err != nil && !isNotFound(err) {
			return nil, fmt.Errorf("export layers of map %q: %w", m.Name, err)
		}
		if err == nil {
			layerIDToName := make(map[string]string, len(layers))
			for _, l := range layers {
				layerIDToName[l.ID] = l.Name
				em.Layers = append(em.Layers, campaigns.ExportLayer{
					Ref: l.ID, Name: l.Name, LayerType: l.LayerType,
					Visible: l.IsVisible, Locked: l.IsLocked,
					Opacity: l.Opacity, SortOrder: l.SortOrder,
				})
			}

			// Drawings (owner sees all).
			drawings, err := a.drawingSvc.ListDrawings(ctx, m.ID, ownerRole, "")
			if err != nil && !isNotFound(err) {
				return nil, fmt.Errorf("export drawings of map %q: %w", m.Name, err)
			}
			if err == nil {
				for _, d := range drawings {
					var layerName *string
					var layerRef string
					if d.LayerID != nil {
						if name, ok := layerIDToName[*d.LayerID]; ok {
							layerName, layerRef = &name, *d.LayerID
						}
					}
					em.Drawings = append(em.Drawings, campaigns.ExportDrawing{
						DrawingType: d.DrawingType, LayerName: layerName,
						Points: d.Points, StrokeColor: d.StrokeColor,
						StrokeWidth: d.StrokeWidth, FillColor: d.FillColor,
						FillAlpha: d.FillAlpha, TextContent: d.TextContent,
						FontSize: d.FontSize, Rotation: d.Rotation,
						Visibility: d.Visibility, VisibilityRules: d.VisibilityRules,
						Ref: d.ID, LayerRef: layerRef,
						ImageID: d.ImageID, Crop: d.Crop, SortOrder: d.SortOrder,
					})
				}
			}

			// Tokens (owner sees all).
			tokens, err := a.drawingSvc.ListTokens(ctx, m.ID, ownerRole, "")
			if err != nil && !isNotFound(err) {
				return nil, fmt.Errorf("export tokens of map %q: %w", m.Name, err)
			}
			if err == nil {
				for _, t := range tokens {
					var entitySlug *string
					if t.EntityID != nil {
						s := entitySlugLookup(*t.EntityID)
						if s != "" {
							entitySlug = &s
						}
					}
					var layerName *string
					if t.LayerID != nil {
						if name, ok := layerIDToName[*t.LayerID]; ok {
							layerName = &name
						}
					}
					em.Tokens = append(em.Tokens, campaigns.ExportToken{
						Name: t.Name, EntitySlug: entitySlug,
						ImagePath: t.ImagePath, LayerName: layerName,
						X: t.X, Y: t.Y, Width: t.Width, Height: t.Height,
						Rotation: t.Rotation, Scale: t.Scale,
						IsHidden: t.IsHidden, IsLocked: t.IsLocked,
						Bar1Value: t.Bar1Value, Bar1Max: t.Bar1Max,
						Bar2Value: t.Bar2Value, Bar2Max: t.Bar2Max,
						AuraRadius: t.AuraRadius, AuraColor: t.AuraColor,
						LightRadius: t.LightRadius, LightDimRadius: t.LightDimRadius,
						LightColor: t.LightColor, VisionEnabled: t.VisionEnabled,
						VisionRange: t.VisionRange, Elevation: t.Elevation,
						StatusEffects: t.StatusEffects, Flags: t.Flags,
					})
				}
			}
		}

		// Fog regions.
		fog, err := a.drawingSvc.ListFog(ctx, m.ID)
		if err != nil && !isNotFound(err) {
			return nil, fmt.Errorf("export fog of map %q: %w", m.Name, err)
		}
		if err == nil {
			for _, f := range fog {
				em.FogRegions = append(em.FogRegions, campaigns.ExportFogRegion{
					Points: f.Points, IsExplored: f.IsExplored,
				})
			}
		}

		result = append(result, em)
	}

	return result, nil
}

func exportHexLayer(b *maps.HexBackup) *campaigns.ExportHexLayer {
	l := b.Layer
	out := &campaigns.ExportHexLayer{
		AnchorRef: l.AnchorDrawingID, FogEnabled: l.FogEnabled,
		PartyCol: l.PartyCol, PartyRow: l.PartyRow,
		MilesPerHex: l.MilesPerHex, MilesPerDay: l.MilesPerDay,
		StormRegionID: l.StormRegionID,
	}
	for _, c := range b.Cells {
		out.Cells = append(out.Cells, campaigns.ExportHexCell{
			Col: c.Col, Row: c.Row, Terrain: c.Terrain, Piece: c.Piece,
			Road: c.Road, River: c.River, Trail: c.Trail,
			Name: c.Name, Notes: c.Notes, Explored: c.Explored,
		})
	}
	return out
}

// --- Note Export Adapter ---

// noteExportAdapter implements campaigns.NoteExporter.
//
// Shared notes are campaign content (session recaps, party inventories,
// shared checklists), so a campaign backup carries them. Personal (unshared)
// notes stay out on purpose: they belong to a user, not to the campaign, and
// an export is handed to whoever imports it.
type noteExportAdapter struct {
	svc notes.NoteService
}

// ExportNotes gathers the campaign's shared notes. Folder membership is
// carried as an index into the returned slice, so the importer can rebuild
// the tree without depending on note IDs surviving the trip.
func (a *noteExportAdapter) ExportNotes(ctx context.Context, campaignID string, entitySlugLookup func(string) string) ([]campaigns.ExportNote, error) {
	shared, err := a.svc.ListSharedByCampaign(ctx, campaignID)
	if err != nil {
		return nil, err
	}

	// First pass fixes each note's position so parent references can be
	// resolved to an index regardless of the order rows came back in.
	indexByID := make(map[string]int, len(shared))
	for i, n := range shared {
		indexByID[n.ID] = i
	}

	result := make([]campaigns.ExportNote, 0, len(shared))
	for _, n := range shared {
		en := campaigns.ExportNote{
			Title:     n.Title,
			Entry:     n.Entry,
			EntryHTML: n.EntryHTML,
			Color:     n.Color,
			Pinned:    n.Pinned,
			IsFolder:  n.IsFolder,
		}
		if n.EntityID != nil {
			if slug := entitySlugLookup(*n.EntityID); slug != "" {
				s := slug
				en.EntitySlug = &s
			}
		}
		if len(n.Content) > 0 {
			raw, err := json.Marshal(n.Content)
			if err != nil {
				return nil, fmt.Errorf("export note %q: %w", n.Title, err)
			}
			en.Content = raw
		}
		// A parent outside the shared set (a shared note filed under a
		// private folder) cannot be represented; the note is exported at
		// top level rather than dropped.
		if n.ParentID != nil {
			if idx, ok := indexByID[*n.ParentID]; ok {
				i := idx
				en.ParentIndex = &i
			}
		}
		result = append(result, en)
	}

	return result, nil
}

// --- Addon Export Adapter ---

// addonExportAdapter implements campaigns.AddonExporter.
type addonExportAdapter struct {
	svc addons.AddonService
}

// ExportAddons gathers addon configuration for a campaign export.
func (a *addonExportAdapter) ExportAddons(ctx context.Context, campaignID string) ([]campaigns.ExportAddon, error) {
	campaignAddons, err := a.svc.ListForCampaign(ctx, campaignID)
	if err != nil {
		return nil, err
	}

	var result []campaigns.ExportAddon
	for _, ca := range campaignAddons {
		if !ca.Enabled {
			continue
		}
		var config json.RawMessage
		if ca.ConfigJSON != nil {
			config, _ = json.Marshal(ca.ConfigJSON)
		}
		result = append(result, campaigns.ExportAddon{
			Slug:    ca.AddonSlug,
			Enabled: ca.Enabled,
			Config:  config,
		})
	}

	return result, nil
}

// --- Media Export Adapter ---

// mediaBundleAdapter implements campaigns.MediaBundler. Walks the same
// per-campaign listing as mediaExportAdapter, but pairs each file's
// metadata with an Open closure that the export handler can call when
// it's actually about to write the bytes into the zip — keeps the
// metadata pass cheap and the per-file IO lazy.
type mediaBundleAdapter struct {
	svc media.MediaService
}

func (a *mediaBundleAdapter) BundleMedia(ctx context.Context, campaignID string) ([]campaigns.BundledMediaFile, error) {
	var result []campaigns.BundledMediaFile
	page := 1
	for {
		files, _, err := a.svc.ListCampaignMedia(ctx, campaignID, page, 100)
		if err != nil {
			return nil, err
		}
		if len(files) == 0 {
			break
		}
		for _, f := range files {
			f := f // capture
			path := a.svc.FilePath(&f)
			result = append(result, campaigns.BundledMediaFile{
				Filename:  f.Filename,
				SizeBytes: f.FileSize,
				MimeType:  f.MimeType,
				Open: func() (io.ReadCloser, error) {
					return os.Open(path)
				},
			})
		}
		page++
	}
	return result, nil
}

// mediaExportAdapter implements campaigns.MediaExporter.
type mediaExportAdapter struct {
	svc media.MediaService
}

// ExportMedia gathers media file metadata for a campaign export.
func (a *mediaExportAdapter) ExportMedia(ctx context.Context, campaignID string) ([]campaigns.ExportMediaFile, error) {
	// Fetch all media pages.
	var result []campaigns.ExportMediaFile
	page := 1
	for {
		files, _, err := a.svc.ListCampaignMedia(ctx, campaignID, page, 100)
		if err != nil {
			return nil, err
		}
		if len(files) == 0 {
			break
		}
		for _, f := range files {
			result = append(result, campaigns.ExportMediaFile{
				OriginalID:   f.ID,
				OriginalName: f.OriginalName,
				MimeType:     f.MimeType,
				FileSize:     f.FileSize,
				UsageType:    f.UsageType,
				Filename:     campaigns.MediaZipName(f.Filename),
			})
		}
		page++
	}

	return result, nil
}

// mediaImportAdapter implements campaigns.MediaImporter.
type mediaImportAdapter struct {
	svc media.MediaService
}

// ImportMedia uploads each manifest file the zip carries into the new
// campaign through the ordinary upload path, so it gets the same type,
// size and quota checks as any upload. Files the upload lacks (all of them,
// for a JSON upload) are reported once as a count.
func (a *mediaImportAdapter) ImportMedia(ctx context.Context, campaignID, userID string, files []campaigns.ExportMediaFile, bundle *campaigns.ImportMediaBundle, idMap *campaigns.IDMap, report *campaigns.ImportReport) error {
	// A file larger than this user may upload would be refused by Upload
	// anyway; reading stops at the limit instead of inflating it first.
	limit := a.svc.MaxUploadBytes(ctx, userID, campaignID)
	missing := 0
	for _, f := range files {
		data, ok, err := bundle.ReadAtMost(f, limit)
		if !ok {
			missing++
			continue
		}
		if err != nil {
			slog.Warn("import: read media file failed", slog.String("original_id", f.OriginalID), slog.Any("error", err))
			report.Fail("media", "media file", f.OriginalName, "the file in the zip could not be read")
			continue
		}
		usage := f.UsageType
		if usage == "" {
			usage = "attachment"
		}
		newFile, err := a.svc.Upload(ctx, media.UploadInput{
			CampaignID:   campaignID,
			UploadedBy:   userID,
			OriginalName: f.OriginalName,
			MimeType:     f.MimeType,
			FileSize:     int64(len(data)),
			UsageType:    usage,
			FileBytes:    data,
		})
		if err != nil {
			slog.Warn("import: restore media file failed", slog.String("original_id", f.OriginalID), slog.Any("error", err))
			report.Fail("media", "media file", f.OriginalName, apperror.SafeMessage(err))
			continue
		}
		idMap.MediaIDs[f.OriginalID] = newFile.ID
	}
	reason := "not in the zip"
	if bundle == nil {
		reason = "a JSON export carries no picture files; import the ZIP export to restore them"
	}
	report.FailN("media", "media file", "", reason, missing)
	return nil
}

// --- Import Adapters ---

// entityImportAdapter implements campaigns.EntityImporter.
type entityImportAdapter struct {
	entitySvc   entities.EntityService
	tagSvc      tags.TagService
	relationSvc relations.RelationService
	// placeSvc restores a page's extra places in the tree; nil skips them.
	placeSvc entities.PlaceService
	// layouts restores each category's named layouts and the one each page
	// chose; nil reports them as left out.
	layouts entities.PageLayoutService
	// fieldSwitch restores each category's field switch answer and the
	// values it kept aside; nil skips them.
	fieldSwitch fieldSwitchBackup
}

// ImportEntities creates entity types, entities, tags, and relations from
// import data. Returns an IDMap for cross-referencing by other importers.
func (a *entityImportAdapter) ImportEntities(ctx context.Context, campaignID, userID string, data *campaigns.ExportEntityData, idMap *campaigns.IDMap, report *campaigns.ImportReport) error {
	// 1. Create entity types. Add-ons are restored before this runs, and an
	// add-on can already have made some of the file's types (the Player
	// Character addon premakes its category, a game system its presets);
	// those are reused rather than duplicated. Parents go first so a
	// sub-category can name its parent's new id.
	existing, err := a.entitySvc.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return fmt.Errorf("list existing entity types: %w", err)
	}
	claimed := make(map[int]bool, len(existing))
	typeSlugToNewID := make(map[string]int)
	// Categories whose fields name another category or a homebrew rule, by new
	// id: written plain first and given the new ids once every category exists.
	typeFields := make(map[int][]entities.FieldDefinition)
	type heldType struct {
		id   int
		name string
	}
	var heldTypes []heldType
	for _, et := range importTypeOrder(data.Types) {
		var fields []entities.FieldDefinition
		fieldsOK := len(et.Fields) == 0
		if len(et.Fields) > 0 {
			if err := json.Unmarshal(et.Fields, &fields); err != nil {
				slog.Warn("import: invalid fields JSON", slog.String("type", et.Slug), slog.Any("error", err))
				report.Fail("entities", "entity type field set", et.Name, "field definitions were not readable")
			} else {
				fieldsOK = true
			}
		}
		allFields := fields
		fields, held := fieldsBeforeIDs(fields)
		var parentID *int
		if et.ParentTypeSlug != nil {
			if id, ok := typeSlugToNewID[*et.ParentTypeSlug]; ok {
				parentID = &id
			} else {
				report.Fail("entities", "entity type parent link", et.Name, "parent \""+*et.ParentTypeSlug+"\" is not in the file")
			}
		}

		var newType *entities.EntityType
		match := matchExistingType(existing, claimed, et)
		if match == nil && derefStr(et.PresetCategory) == entities.PresetCategoryAdventures {
			// CreateEntityType refuses the reserved marker, so the category
			// is made by the one function that may set it.
			if made, _, ensureErr := a.entitySvc.EnsureAdventures(ctx, campaignID); ensureErr != nil {
				slog.Warn("import: adding the Adventures category failed", slog.Any("error", ensureErr))
			} else {
				match = made
			}
		}
		if match != nil {
			claimed[match.ID] = true
			in := entities.UpdateEntityTypeInput{
				Name: patch.Of(et.Name), NamePlural: patch.Of(et.NamePlural), Icon: patch.Of(et.Icon), Color: patch.Of(et.Color),
				ParentTypeID: parentID, ClearParent: parentID == nil, Claimable: et.Claimable,
			}
			if fieldsOK {
				in.Fields = fields
			}
			newType, err = a.entitySvc.UpdateEntityType(ctx, match.ID, in)
		} else {
			newType, err = a.entitySvc.CreateEntityType(ctx, campaignID, entities.CreateEntityTypeInput{
				Name:           et.Name,
				NamePlural:     et.NamePlural,
				Icon:           et.Icon,
				Color:          et.Color,
				PresetCategory: derefStr(et.PresetCategory),
				ParentTypeID:   parentID,
				Claimable:      et.Claimable,
				Fields:         fields,
			})
		}
		if err != nil {
			slog.Warn("import: create entity type failed", slog.String("slug", et.Slug), slog.Any("error", err))
			report.Fail("entities", "entity type", et.Name, apperror.SafeMessage(err))
			continue
		}

		idMap.EntityTypeIDs[et.OriginalID] = newType.ID
		typeSlugToNewID[et.Slug] = newType.ID
		typeFields[newType.ID] = allFields
		if held {
			heldTypes = append(heldTypes, heldType{id: newType.ID, name: et.Name})
		}

		// Create and update both leave the position, default flag and on/off
		// state as they were, so the file's values are written here.
		enabled := et.Enabled == nil || *et.Enabled
		if err := a.entitySvc.RestoreEntityTypePlacement(ctx, campaignID, newType.ID, et.SortOrder, et.IsDefault, enabled); err != nil {
			slog.Warn("import: restore entity type order failed", slog.String("type", et.Slug), slog.Any("error", err))
			report.Fail("entities", "entity type order", et.Name, apperror.SafeMessage(err))
		}
		if et.NewPagesHidden != nil {
			if _, err := a.entitySvc.UpdateEntityType(ctx, newType.ID, entities.UpdateEntityTypeInput{NewPagesHidden: patch.Of(*et.NewPagesHidden)}); err != nil {
				slog.Warn("import: restore how new pages start failed", slog.String("type", et.Slug), slog.Any("error", err))
				report.Fail("entities", "how new pages start", et.Name, apperror.SafeMessage(err))
			}
		}

		// Apply layout if present.
		if len(et.Layout) > 0 {
			var layout entities.EntityTypeLayout
			if err := json.Unmarshal(et.Layout, &layout); err == nil {
				if err := a.entitySvc.UpdateEntityTypeLayout(ctx, newType.ID, layout); err != nil {
					slog.Warn("import: apply layout failed", slog.String("type", et.Slug), slog.Any("error", err))
					report.Fail("entities", "entity type layout", et.Name, apperror.SafeMessage(err))
				}
			}
		}
		a.restoreCategoryLayouts(ctx, campaignID, newType.ID, et, report)
		if fieldsOK {
			a.restoreFieldSwitch(ctx, campaignID, userID, newType.ID, et, report)
		}
	}

	for _, t := range heldTypes {
		fields := fieldsWithNewIDs(typeFields[t.id], idMap, t.name, report)
		if _, err := a.entitySvc.UpdateEntityType(ctx, t.id, entities.UpdateEntityTypeInput{Fields: fields}); err != nil {
			slog.Warn("import: restore link fields failed", slog.String("type", t.name), slog.Any("error", err))
			report.Fail("entities", "entity type field set", t.name, apperror.SafeMessage(err))
		}
	}

	// 2. Create entities (first pass: without parent references, text or
	// links to other pages).
	entitySlugToNewID := make(map[string]string)
	var toFinish []pageToFinish
	missingPictures := 0
	droppedTokens := 0
	for _, e := range data.Entities {
		typeID, ok := typeSlugToNewID[e.EntityTypeSlug]
		if !ok {
			slog.Warn("import: unknown entity type", slog.String("slug", e.EntityTypeSlug))
			report.Fail("entities", "entity", e.Name, "entity type \""+e.EntityTypeSlug+"\" is not in the file")
			continue
		}

		var fieldsData map[string]any
		if len(e.FieldsData) > 0 {
			_ = json.Unmarshal(e.FieldsData, &fieldsData)
		}
		droppedTokens += importTokenFields(fieldsData, idMap)
		var overrides *entities.FieldOverrides
		if len(e.FieldOverrides) > 0 {
			var o entities.FieldOverrides
			if err := json.Unmarshal(e.FieldOverrides, &o); err == nil {
				o.Added = fieldsWithNewIDs(o.Added, idMap, e.Name, report)
				overrides = &o
			}
		}
		links := holdLinks(fieldsData, typeFields[typeID], addedFields(overrides))

		newEntity, err := a.entitySvc.Create(ctx, campaignID, userID, entities.CreateEntityInput{
			Name:         e.Name,
			EntityTypeID: typeID,
			TypeLabel:    ptrString(e.TypeLabel),
			// A page with its own list of people starts hidden and opens to
			// them below, so a grant that can't be restored leaves it closed.
			IsPrivate: e.IsPrivate || e.Visibility == string(entities.VisibilityCustom),
			// An import restores each page as the file carried it.
			PrivacyChosen: true,
			ShopGood:      e.ShopGood,
			FieldsData:    fieldsData,
		})
		if err != nil {
			slog.Warn("import: create entity failed", slog.String("name", e.Name), slog.Any("error", err))
			report.Fail("entities", "entity", e.Name, apperror.SafeMessage(err))
			continue
		}

		idMap.EntityIDs[e.OriginalID] = newEntity.ID
		idMap.EntitySlugToID[e.Slug] = newEntity.ID
		entitySlugToNewID[e.Slug] = newEntity.ID

		toFinish = append(toFinish, pageToFinish{id: newEntity.ID, entry: e, fields: fieldsData, links: links})

		// Create already wrote the name, label, privacy and fields; the
		// pictures have their own writer, and the text waits for finishPage.
		missingPictures += a.restoreEntityPicture(ctx, newEntity.ID, e.Name, e.ImagePath, idMap, a.entitySvc.UpdateImage, report)
		missingPictures += a.restoreEntityPicture(ctx, newEntity.ID, e.Name, e.CoverImagePath, idMap, a.entitySvc.UpdateCoverImage, report)
		a.restorePageLayout(ctx, newEntity, e.Layout, e.Name, report)
		a.restoreSetAside(ctx, campaignID, typeID, newEntity.ID, e, report)
		if len(e.OtherNames) > 0 {
			if err := a.entitySvc.SetAliases(ctx, newEntity.ID, e.OtherNames); err != nil {
				slog.Warn("import: restore other names failed", slog.String("entity", e.Name), slog.Any("error", err))
				report.Fail("entities", "other names", e.Name, apperror.SafeMessage(err))
			}
		}
		if e.Playable {
			if _, err := a.entitySvc.SetPlayable(ctx, campaignID, newEntity.ID, true); err != nil {
				slog.Warn("import: restore playable mark failed", slog.String("entity", e.Name), slog.Any("error", err))
				report.Fail("entities", "playable mark", e.Name, apperror.SafeMessage(err))
			}
		}

		// Apply field overrides.
		if overrides != nil {
			if err := a.entitySvc.UpdateFieldOverrides(ctx, newEntity.ID, overrides); err != nil {
				slog.Warn("import: apply field overrides failed", slog.String("entity", e.Name), slog.Any("error", err))
				report.Fail("entities", "entity field override", e.Name, apperror.SafeMessage(err))
			}
		}

		// Apply popup config.
		if len(e.PopupConfig) > 0 {
			var config entities.PopupConfig
			if err := json.Unmarshal(e.PopupConfig, &config); err == nil {
				if err := a.entitySvc.UpdatePopupConfig(ctx, newEntity.ID, &config); err != nil {
					slog.Warn("import: apply popup config failed", slog.String("entity", e.Name), slog.Any("error", err))
					report.Fail("entities", "entity popup config", e.Name, apperror.SafeMessage(err))
				}
			}
		}

		// Apply entity permissions and visibility mode. A custom page with
		// nobody chosen is the owner's alone, and stays that.
		// A hidden page that lists people is restored as shared and then
		// hidden, so showing it later reaches them and nobody else.
		held := e.IsPrivate && e.Visibility != string(entities.VisibilityCustom) && len(e.Permissions) > 0
		if held || e.Visibility == string(entities.VisibilityCustom) {
			grants := make([]entities.PermissionGrant, 0, len(e.Permissions))
			for _, p := range e.Permissions {
				grants = append(grants, entities.PermissionGrant{
					SubjectType: entities.SubjectType(p.SubjectType),
					SubjectID:   p.SubjectID,
					Permission:  entities.Permission(p.Permission),
				})
			}
			err := a.entitySvc.SetEntityPermissions(ctx, newEntity.ID, entities.SetPermissionsInput{
				Visibility:  entities.VisibilityCustom,
				Permissions: grants,
			})
			if err != nil {
				// Shared with nobody, so a later reveal can't open it to all.
				err = errors.Join(err, a.entitySvc.SetEntityPermissions(ctx, newEntity.ID, entities.SetPermissionsInput{Visibility: entities.VisibilityCustom}))
			}
			if held {
				// Hidden again even when the grants failed part way.
				err = errors.Join(err, a.entitySvc.SetPrivateInCampaign(ctx, newEntity.ID, campaignID, true))
			}
			if err != nil {
				slog.Warn("import: set entity permissions failed", slog.String("entity", e.Name), slog.Any("error", err))
				report.Fail("entities", "entity permission set", e.Name, apperror.SafeMessage(err))
			}
		}
	}

	// 2b. Every page exists, so its text and links can name the others.
	for _, p := range toFinish {
		a.finishPage(ctx, p, idMap, report)
	}

	// 2c. Resolve parent references (second pass: all entities now exist).
	for _, e := range data.Entities {
		if e.ParentSlug == nil {
			continue
		}
		entityNewID, ok := entitySlugToNewID[e.Slug]
		if !ok {
			continue
		}
		parentNewID, ok := entitySlugToNewID[*e.ParentSlug]
		if !ok {
			slog.Warn("import: parent entity not found", slog.String("entity", e.Name), slog.String("parent_slug", *e.ParentSlug))
			report.Fail("entities", "entity parent link", e.Name, "parent \""+*e.ParentSlug+"\" is not in the file")
			continue
		}

		// A partial update: only the parent changes, so the text and
		// pictures restored in the first pass are kept as they are.
		_, err := a.entitySvc.Update(ctx, entityNewID, entities.UpdateEntityInput{
			ParentID: patch.Of(parentNewID),
		})
		if err != nil {
			slog.Warn("import: set parent failed", slog.String("entity", e.Name), slog.Any("error", err))
			report.Fail("entities", "entity parent link", e.Name, apperror.SafeMessage(err))
		}
	}

	// 2d. Extra places in the tree. They go in after every parent is set so the
	// cycle rule sees the finished tree; one that is refused is reported, not
	// fatal, and the page itself is already imported.
	if a.placeSvc != nil {
		for _, e := range data.Entities {
			entityNewID, ok := entitySlugToNewID[e.Slug]
			if !ok {
				continue
			}
			for _, parentSlug := range e.AlsoListedUnder {
				parentNewID, ok := entitySlugToNewID[parentSlug]
				if !ok {
					report.Fail("entities", "extra place in the page tree", e.Name, "parent \""+parentSlug+"\" is not in the file")
					continue
				}
				if err := a.placeSvc.AddPlace(ctx, campaignID, entityNewID, parentNewID, ""); err != nil {
					slog.Warn("import: add extra place failed", slog.String("entity", e.Name), slog.Any("error", err))
					report.Fail("entities", "extra place in the page tree", e.Name, apperror.SafeMessage(err))
				}
			}
		}
	}

	report.FailN("entities", "page picture", "",
		"its picture file was not in the upload; import the ZIP export to keep pictures", missingPictures)
	report.FailN("entities", "token picture", "",
		"moving tokens are not part of an export, and a token or framed picture whose file was not restored is left out; open the page in the token maker to make them again", droppedTokens)

	// 2e. Category descriptions and pinned pages. Pins name pages by id, so
	// they wait until every page has its new one; a pin whose page did not
	// come back is dropped.
	for _, et := range data.Types {
		typeID, ok := idMap.EntityTypeIDs[et.OriginalID]
		if !ok || (et.Description == nil && len(et.PinnedEntityIDs) == 0) {
			continue
		}
		pinned := make([]string, 0, len(et.PinnedEntityIDs))
		for _, old := range et.PinnedEntityIDs {
			if id, ok := idMap.EntityIDs[old]; ok {
				pinned = append(pinned, id)
			}
		}
		if err := a.entitySvc.UpdateEntityTypeDashboard(ctx, typeID, et.Description, pinned); err != nil {
			slog.Warn("import: apply category dashboard failed", slog.String("type", et.Slug), slog.Any("error", err))
			report.Fail("entities", "category description", et.Name, apperror.SafeMessage(err))
		}
	}

	// 3. Create tags.
	tagSlugToNewID := make(map[string]int)
	for _, t := range data.Tags {
		newTag, err := a.tagSvc.Create(ctx, campaignID, t.Name, t.Color, t.DmOnly)
		if err != nil {
			slog.Warn("import: create tag failed", slog.String("name", t.Name), slog.Any("error", err))
			report.Fail("entities", "tag", t.Name, apperror.SafeMessage(err))
			continue
		}
		idMap.TagIDs[t.OriginalID] = newTag.ID
		idMap.TagSlugToID[t.Slug] = newTag.ID
		tagSlugToNewID[t.Slug] = newTag.ID
	}

	// 4. Apply entity-tag associations.
	for _, et := range data.EntityTags {
		entityID, ok := entitySlugToNewID[et.EntitySlug]
		if !ok {
			continue
		}
		tagID, ok := tagSlugToNewID[et.TagSlug]
		if !ok {
			continue
		}

		// Get current tags for entity and add the new one.
		currentTags, err := a.tagSvc.GetEntityTags(ctx, entityID, true)
		if err != nil {
			continue
		}
		tagIDs := make([]int, 0, len(currentTags)+1)
		for _, ct := range currentTags {
			tagIDs = append(tagIDs, ct.ID)
		}
		tagIDs = append(tagIDs, tagID)
		_ = a.tagSvc.SetEntityTags(ctx, entityID, campaignID, tagIDs)
	}

	// 5. Create relations.
	for _, r := range data.Relations {
		sourceID, ok := entitySlugToNewID[r.SourceEntitySlug]
		if !ok {
			continue
		}
		targetID, ok := entitySlugToNewID[r.TargetEntitySlug]
		if !ok {
			continue
		}
		_, err := a.relationSvc.Create(ctx, campaignID, sourceID, targetID,
			r.RelationType, r.ReverseRelationType, userID, r.Metadata, r.DmOnly)
		if apperror.SafeCode(err) == http.StatusConflict {
			err = a.fillMirroredRelation(ctx, campaignID, sourceID, targetID, r)
		}
		if err != nil {
			slog.Warn("import: create relation failed",
				slog.String("source", r.SourceEntitySlug),
				slog.String("target", r.TargetEntitySlug),
				slog.Any("error", err))
			report.Fail("entities", "relation", r.SourceEntitySlug+" \u2192 "+r.TargetEntitySlug, apperror.SafeMessage(err))
		}
	}

	return nil
}

// fillMirroredRelation finishes a relation that already stands. An export
// lists both directions of a pair, and creating the first writes the second
// too, without the details only its own row carries, such as a shop's price
// and stock. A GM-only row's details never go onto a row that isn't GM-only:
// the import reports them as not restored instead.
func (a *entityImportAdapter) fillMirroredRelation(ctx context.Context, campaignID, sourceID, targetID string, r campaigns.ExportRelation) error {
	if len(r.Metadata) == 0 || string(r.Metadata) == "null" {
		return nil
	}
	existing, err := a.relationSvc.ListByEntity(ctx, campaignID, sourceID)
	if err != nil {
		return err
	}
	relationType := strings.TrimSpace(r.RelationType)
	for _, rel := range existing {
		// The table's unique key ignores case.
		if rel.TargetEntityID == targetID && strings.EqualFold(rel.RelationType, relationType) {
			if r.DmOnly && !rel.DmOnly {
				break
			}
			return a.relationSvc.UpdateMetadata(ctx, rel.ID, r.Metadata)
		}
	}
	return apperror.NewConflict("this relation already exists between these entities")
}

// restoreEntityBody writes a page's text as the export had it. Editor
// pages carry the editor document and its HTML, saved together the way the
// editor saves them; a page written as plain HTML (the sync API's pages)
// has no editor document, and its HTML is the body.
func (a *entityImportAdapter) restoreEntityBody(ctx context.Context, entityID string, e campaigns.ExportEntity) error {
	doc, html := ptrString(e.Entry), ptrString(e.EntryHTML)
	switch {
	case strings.TrimSpace(doc) != "" && strings.TrimSpace(html) != "":
		return a.entitySvc.UpdateEntry(ctx, entityID, doc, html)
	case strings.TrimSpace(doc) != "":
		_, err := a.entitySvc.Update(ctx, entityID, entities.UpdateEntityInput{Entry: patch.Of(doc)})
		return err
	case strings.TrimSpace(html) != "":
		_, err := a.entitySvc.Update(ctx, entityID, entities.UpdateEntityInput{Entry: patch.Of(html)})
		return err
	}
	return nil
}

// importTokenFields makes an archived page's token keys safe to hand to Create,
// which checks them like any write: a file that did not come across must not
// fail the whole page. token_loop is always dropped (moving tokens are not
// exported, so no id could be remapped); token_image, framed_image and
// token_source are remapped to the file this import restored, and dropped when
// they name none of them (a missing file, another campaign's id, or legacy free
// text);
// a look in token_looks keeps its pictures remapped the same way and is
// dropped when its token picture did not come across; token_motion and
// token_framing are kept only when well formed. It edits
// fields in place and returns how many keys carrying a picture or moving token
// it dropped, for the report.
func importTokenFields(fields map[string]any, idMap *campaigns.IDMap) int {
	dropped := 0
	if _, has := fields[entities.TokenLoopFieldKey]; has {
		if fields[entities.TokenLoopFieldKey] != nil {
			dropped++
		}
		delete(fields, entities.TokenLoopFieldKey)
		// Moving needs a loop; leaving it set would only say something untrue.
		if _, has := fields[entities.TokenMotionFieldKey]; has {
			fields[entities.TokenMotionFieldKey] = entities.TokenMotionStill
		}
	}
	for _, key := range []string{entities.TokenFieldKey, entities.FramedImageFieldKey, entities.TokenSourceFieldKey} {
		v, has := fields[key]
		if !has || v == nil {
			continue
		}
		if s, ok := v.(string); ok && s == "" {
			continue
		}
		s, _ := v.(string)
		newID, ok := idMap.MediaIDs[s]
		if !ok || len(s) != 36 || uuid.Validate(s) != nil {
			delete(fields, key)
			dropped++
			continue
		}
		fields[key] = newID
	}
	dropped += importTokenLooks(fields, idMap)
	if v, has := fields[entities.TokenMotionFieldKey]; has && v != nil {
		if s, _ := v.(string); s != entities.TokenMotionMoving && s != entities.TokenMotionStill {
			delete(fields, entities.TokenMotionFieldKey)
		}
	}
	if v, has := fields[entities.TokenFramingFieldKey]; has && v != nil {
		if norm, err := entities.NormaliseTokenFraming(v); err != nil {
			delete(fields, entities.TokenFramingFieldKey)
		} else {
			fields[entities.TokenFramingFieldKey] = norm
		}
	}
	return dropped
}

// maxImportLooks matches the most looks a page may hold.
const maxImportLooks = 8

// importTokenLooks remaps the pictures of an archived page's looks for states
// and returns how many looks it dropped.
func importTokenLooks(fields map[string]any, idMap *campaigns.IDMap) int {
	list, ok := fields[entities.TokenLooksFieldKey].([]any)
	if !ok {
		if v, has := fields[entities.TokenLooksFieldKey]; has && v != nil {
			delete(fields, entities.TokenLooksFieldKey)
			return 1
		}
		return 0
	}
	remap := func(v any) (string, bool) {
		s, _ := v.(string)
		newID, ok := idMap.MediaIDs[s]
		return newID, ok && len(s) == 36 && uuid.Validate(s) == nil
	}
	kept, dropped, seen := make([]any, 0, len(list)), 0, map[string]bool{}
	for _, it := range list {
		m, ok := it.(map[string]any)
		img, mapped := "", false
		if ok {
			img, mapped = remap(m["token_image"])
		}
		if !mapped {
			dropped++
			continue
		}
		look := map[string]any{}
		for k, v := range m {
			look[k] = v
		}
		look["token_image"] = img
		if src, has := m["token_source"]; has && src != nil {
			if id, ok := remap(src); ok {
				look["token_source"] = id
			} else {
				delete(look, "token_source")
				dropped++
			}
		}
		// Create checks looks like any write; one bad look is dropped here
		// rather than failing the page.
		norm, err := entities.NormaliseTokenLook(look)
		if err != nil || seen[norm["state"].(string)] || len(kept) >= maxImportLooks {
			dropped++
			continue
		}
		seen[norm["state"].(string)] = true
		kept = append(kept, norm)
	}
	if len(kept) == 0 {
		delete(fields, entities.TokenLooksFieldKey)
	} else {
		fields[entities.TokenLooksFieldKey] = kept
	}
	return dropped
}

// restoreEntityPicture sets a page's portrait or cover through its own
// writer, which accepts only a file in the page's campaign. A picture whose
// file was not restored is not set and is counted (returns 1) so the report
// can say so once rather than once per page.
func (a *entityImportAdapter) restoreEntityPicture(ctx context.Context, entityID, name string, path *string, idMap *campaigns.IDMap,
	set func(ctx context.Context, entityID, mediaID string) error, report *campaigns.ImportReport) int {
	if path == nil || *path == "" {
		return 0
	}
	id, ok := restoredMediaID(idMap, *path)
	if !ok {
		return 1
	}
	if err := set(ctx, entityID, id); err != nil {
		slog.Warn("import: set entity picture failed", slog.String("entity", name), slog.Any("error", err))
		report.Fail("entities", "page picture", name, apperror.SafeMessage(err))
	}
	return 0
}

// restoredMediaID returns the media id a picture reference names when that
// file was restored into the new campaign by this import. Anything else
// (a file the upload did not carry, or an id from some other campaign) is
// not ok, so an import can never point a picture at a file it does not own.
func restoredMediaID(idMap *campaigns.IDMap, path string) (string, bool) {
	id := mediaIDFromPath(path)
	for _, newID := range idMap.MediaIDs {
		if newID == id {
			return id, true
		}
	}
	return "", false
}

// mediaIDFromPath reduces a stored picture reference to its media id: older
// rows hold the file's path ("2026/03/<id>.jpg"), newer ones the bare id.
func mediaIDFromPath(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		p = p[i+1:]
		if j := strings.LastIndex(p, "."); j > 0 {
			p = p[:j]
		}
	}
	return p
}

// importTypeOrder returns the file's types with every top-level type ahead
// of the sub-categories, keeping the file's order within each group, so a
// sub-category's parent already exists when it is created.
func importTypeOrder(types []campaigns.ExportEntityType) []campaigns.ExportEntityType {
	out := make([]campaigns.ExportEntityType, 0, len(types))
	for _, et := range types {
		if et.ParentTypeSlug == nil {
			out = append(out, et)
		}
	}
	for _, et := range types {
		if et.ParentTypeSlug != nil {
			out = append(out, et)
		}
	}
	return out
}

// importIsPlayerCharacterType is the entities plugin's rule for the Player
// Character category (preset player_character, or the premade slug), applied
// to a type from an export file.
func importIsPlayerCharacterType(preset, slug string) bool {
	return preset == entities.PresetCategoryPlayerCharacter || slug == entities.SlugPlayerCharacter
}

// matchExistingType finds a type already in the importing campaign that the
// file's type should become: the Player Character category the addon
// premade (a campaign has only one), else an unclaimed type with the same
// slug. A type made by a game-system addon carries the slug the exporting
// campaign's copy had, since both were named by the same preset.
func matchExistingType(existing []entities.EntityType, claimed map[int]bool, et campaigns.ExportEntityType) *entities.EntityType {
	wantPC := importIsPlayerCharacterType(derefStr(et.PresetCategory), et.Slug)
	wantDMOnly := derefStr(et.PresetCategory) == entities.PresetCategoryAdventures
	for i := range existing {
		t := &existing[i]
		if claimed[t.ID] {
			continue
		}
		if wantPC && importIsPlayerCharacterType(derefStr(t.PresetCategory), t.Slug) {
			return t
		}
	}
	for i := range existing {
		t := &existing[i]
		// The DM-only marker never moves between categories by a shared slug:
		// that would either hide an ordinary category from players or show
		// the Adventures pages to them.
		if !claimed[t.ID] && t.Slug == et.Slug && t.DMOnly() == wantDMOnly {
			return t
		}
	}
	if wantDMOnly {
		for i := range existing {
			if t := &existing[i]; !claimed[t.ID] && t.DMOnly() {
				return t
			}
		}
	}
	return nil
}

// calendarImportAdapter implements campaigns.CalendarImporter, the inverse of
// calendarExportAdapter.
type calendarImportAdapter struct {
	svc calendar.CalendarService
	// versions restores pages' era versions; nil leaves them out.
	versions calendar.EraVersionService
	// users tells whether an account a rule names is on this site; nil
	// restores anything carrying such a rule hidden from players.
	users importUserLookup
}

// importPageVersions restores the pages' versions for one restored era. A
// version whose page was not restored is skipped; a failed write is
// reported and the rest go on.
func (a *calendarImportAdapter) importPageVersions(ctx context.Context, campaignID string, eraID int, e campaigns.ExportCalendarEra, idMap *campaigns.IDMap, report *campaigns.ImportReport) {
	if a.versions == nil {
		return
	}
	for _, v := range e.PageVersions {
		entityID, ok := idMap.EntitySlugToID[v.EntitySlug]
		if !ok {
			continue
		}
		err := a.versions.Create(ctx, campaignID, entityID, eraID, "")
		if err == nil && v.Name != nil {
			err = a.versions.SetIdentity(ctx, campaignID, entityID, eraID, patch.Of(*v.Name), patch.Field[string]{}, "")
		}
		if err == nil && v.Entry != nil {
			html := ""
			if v.EntryHTML != nil {
				html = *v.EntryHTML
			}
			_, _, err = a.versions.SaveEntry(ctx, campaignID, entityID, eraID, *v.Entry, html, nil, "")
		}
		if err == nil && len(v.FieldsData) > 0 {
			err = a.versions.SaveFields(ctx, campaignID, entityID, eraID, v.FieldsData, "")
		}
		if err != nil {
			slog.Warn("import: era page version failed", slog.String("era", e.Name), slog.String("page", v.EntitySlug), slog.Any("error", err))
			report.Fail(campaigns.SectionCalendar, "era", e.Name+": "+v.EntitySlug, apperror.SafeMessage(err))
		}
	}
}

// ImportCalendar rebuilds one calendar (and its months/weekdays/moons/
// seasons/eras/event kinds/events) from data into a freshly-created campaign,
// re-linking entity ties through idMap. Best-effort: a bad sub-resource is
// reported via report.Fail and skipped rather than aborting the whole import
// (see ExportImportService.Import's doc comment) — a partially-restored
// calendar beats none.
//
// A pre-V5 backup's calendar section is the likeliest to partially fail: V4
// eras carried year-only boundaries (they get month/day defaults, see
// eraStartMonthDay) and V4 event kinds used emoji icons, which
// CreateEventKind rejects (Font Awesome class names only). An event whose
// kind failed to import is still created, with no KindID.
func (a *calendarImportAdapter) ImportCalendar(ctx context.Context, campaignID string, data *campaigns.ExportCalendarData, idMap *campaigns.IDMap, report *campaigns.ImportReport) error {
	kindIDBySlug, err := a.importOne(ctx, campaignID, data, idMap, report, true, nil)
	if err != nil {
		return err
	}
	// Extras are best-effort: a failing one is reported and the rest still
	// import, so one bad calendar never costs the others.
	for i := range data.AdditionalCalendars {
		extra := &data.AdditionalCalendars[i]
		if _, err := a.importOne(ctx, campaignID, extra, idMap, report, false, kindIDBySlug); err != nil {
			slog.Warn("import: additional calendar failed", slog.String("name", extra.Name), slog.Any("error", err))
			report.Fail(campaigns.SectionCalendar, campaigns.KindCalendar, extra.Name, apperror.SafeMessage(err))
		}
	}
	return nil
}

// importOne rebuilds a single calendar. isPrimary controls the things that
// are per-campaign rather than per-calendar: only the primary becomes the
// default and idMap.CalendarID (timelines bind to it), and only it creates
// the campaign-scoped event kinds, which sharedKinds hands to later calendars
// so their events still resolve a category. It returns the slug-to-kind map.
func (a *calendarImportAdapter) importOne(ctx context.Context, campaignID string, data *campaigns.ExportCalendarData, idMap *campaigns.IDMap, report *campaigns.ImportReport, isPrimary bool, sharedKinds map[string]int) (map[string]int, error) {
	months := make([]calendar.MonthInput, len(data.Months))
	for i, m := range data.Months {
		months[i] = calendar.MonthInput{
			Name: m.Name, Days: m.Days, SortOrder: m.SortOrder,
			IsIntercalary: m.IsIntercalary, LeapYearDays: m.LeapYearDays,
		}
	}
	weekdays := make([]calendar.WeekdayInput, len(data.Weekdays))
	for i, w := range data.Weekdays {
		weekdays[i] = calendar.WeekdayInput{Name: w.Name, SortOrder: w.SortOrder, IsRestDay: w.IsRestDay}
	}

	calVis, calRules, demoted := importPlayerRules(ctx, a.users, importCalendarVisibility(data.Visibility), data.VisibilityRules)
	if demoted {
		report.Fail(campaigns.SectionCalendar, campaigns.KindCalendar, data.Name, importedHiddenReason)
	}
	cal, err := a.svc.CreateCalendar(ctx, campaignID, calendar.CreateCalendarInput{
		Name:             data.Name,
		Description:      data.Description,
		Mode:             data.Mode,
		EpochName:        data.EpochName,
		CurrentYear:      data.CurrentYear,
		HoursPerDay:      data.HoursPerDay,
		MinutesPerHour:   data.MinutesPerHour,
		SecondsPerMinute: data.SecondsPerMinute,
		LeapYearEvery:    data.LeapYearEvery,
		LeapYearOffset:   data.LeapYearOffset,
		Visibility:       calVis,
		VisibilityRules:  calRules,
	})
	if err != nil {
		return nil, fmt.Errorf("create calendar: %w", err)
	}
	if isPrimary {
		idMap.CalendarID = cal.ID
	}
	if data.Ref != "" {
		idMap.CalendarIDs[data.Ref] = cal.ID
	}

	// The primary is the campaign's first calendar, so it becomes the default — every default-calendar
	// reader (GetDefaultCalendarForViewer, the skybox/dashboard/category
	// blocks) needs one marked, and CreateCalendar itself never sets it.
	if isPrimary {
		if err := a.svc.SetDefaultCalendar(ctx, campaignID, cal.ID); err != nil {
			slog.Warn("import: set default calendar failed", slog.Any("error", err))
			report.Fail(campaigns.SectionCalendar, campaigns.KindCalendar, data.Name, apperror.SafeMessage(err))
		}
	}

	if len(months) > 0 {
		if err := a.svc.SetMonths(ctx, cal.ID, campaignID, months); err != nil {
			slog.Warn("import: set months failed", slog.Any("error", err))
			report.Fail(campaigns.SectionCalendar, "months", data.Name, apperror.SafeMessage(err))
		}
	}
	if len(weekdays) > 0 {
		if err := a.svc.SetWeekdays(ctx, cal.ID, campaignID, weekdays); err != nil {
			slog.Warn("import: set weekdays failed", slog.Any("error", err))
			report.Fail(campaigns.SectionCalendar, "weekdays", data.Name, apperror.SafeMessage(err))
		}
	}
	if len(data.Moons) > 0 {
		moons := make([]calendar.MoonInput, len(data.Moons))
		for i, m := range data.Moons {
			var moonLoreID *string
			if m.LoreEntitySlug != nil {
				if id, ok := idMap.EntitySlugToID[*m.LoreEntitySlug]; ok {
					moonLoreID = &id
				}
			}
			moons[i] = calendar.MoonInput{
				Name: m.Name, CycleDays: m.CycleDays, PhaseOffset: m.PhaseOffset,
				Color: m.Color, HiddenFromPlayers: importMoonHidden(m.HiddenFromPlayers),
				// Render params: zero-valued when absent from the import data.
				// upsertMoons' own insert-time fallback treats that the same
				// way it would a hand-created moon's zero value — never an
				// empty/invalid look.
				BaseDesign: m.BaseDesign, Tint: m.Tint, PhaseSource: m.PhaseSource,
				Size: m.Size, OrbitSpeed: m.OrbitSpeed, LoreEntityID: moonLoreID,
			}
		}
		if err := a.svc.SetMoons(ctx, cal.ID, campaignID, moons); err != nil {
			slog.Warn("import: set moons failed", slog.Any("error", err))
			report.Fail(campaigns.SectionCalendar, "moons", data.Name, apperror.SafeMessage(err))
		}
	}
	if len(data.Seasons) > 0 {
		seasons := make([]calendar.Season, len(data.Seasons))
		for i, s := range data.Seasons {
			seasons[i] = calendar.Season{
				Name: s.Name, StartMonth: s.StartMonth, StartDay: s.StartDay,
				EndMonth: s.EndMonth, EndDay: s.EndDay, Description: s.Description,
				Color: s.Color, WeatherEffect: s.WeatherEffect,
			}
		}
		if err := a.svc.SetSeasons(ctx, cal.ID, campaignID, seasons); err != nil {
			slog.Warn("import: set seasons failed", slog.Any("error", err))
			report.Fail(campaigns.SectionCalendar, "seasons", data.Name, apperror.SafeMessage(err))
		}
	}

	// Cycles/Festivals/Weather: same bulk-replace shape as
	// months/weekdays/moons/seasons above.
	if len(data.Cycles) > 0 {
		cycles := make([]calendar.CycleInput, len(data.Cycles))
		for i, c := range data.Cycles {
			ci := calendar.CycleInput{Name: c.Name, CycleLength: c.CycleLength, Type: c.Type, SortOrder: c.SortOrder}
			for _, entry := range c.Entries {
				ci.Entries = append(ci.Entries, calendar.CycleEntryInput{
					Name: entry.Name, Icon: entry.Icon, YearOffset: entry.YearOffset, SortOrder: entry.SortOrder,
				})
			}
			cycles[i] = ci
		}
		if err := a.svc.SetCycles(ctx, cal.ID, campaignID, cycles); err != nil {
			slog.Warn("import: set cycles failed", slog.Any("error", err))
			report.Fail(campaigns.SectionCalendar, "cycles", data.Name, apperror.SafeMessage(err))
		}
	}
	if len(data.Festivals) > 0 {
		festivals := make([]calendar.FestivalInput, len(data.Festivals))
		for i, f := range data.Festivals {
			festivals[i] = calendar.FestivalInput{
				Name: f.Name, Month: f.Month, Day: f.Day, AfterMonth: f.AfterMonth,
				Description: f.Description, Color: f.Color, Icon: f.Icon, SortOrder: f.SortOrder,
			}
		}
		if err := a.svc.SetFestivals(ctx, cal.ID, campaignID, festivals); err != nil {
			slog.Warn("import: set festivals failed", slog.Any("error", err))
			report.Fail(campaigns.SectionCalendar, "festivals", data.Name, apperror.SafeMessage(err))
		}
	}
	if w := data.Weather; w != nil {
		input := calendar.WeatherInput{
			PresetID: w.PresetID, PresetLabel: w.PresetLabel, Icon: w.Icon, Color: w.Color,
			TemperatureCelsius: w.TemperatureCelsius,
			WindSpeedKPH:       w.WindSpeedKPH, WindSpeedTier: w.WindSpeedTier,
			WindDirection: w.WindDirection, WindDirectionDeg: w.WindDirectionDegrees,
			PrecipitationType: w.PrecipitationType, PrecipitationIntensity: w.PrecipitationIntensity,
			ZoneID: w.ZoneID, ZoneName: w.ZoneName, Description: w.Description,
		}
		if err := a.svc.SetWeather(ctx, cal.ID, campaignID, input); err != nil {
			slog.Warn("import: set weather failed", slog.Any("error", err))
			report.Fail(campaigns.SectionCalendar, "weather", data.Name, apperror.SafeMessage(err))
		}
	}

	// Day weather, hand-set moons and event rolls go through the calendar's
	// backup half, as a system caller; a service without it restores none.
	backup, _ := a.svc.(calendar.BackupService)
	systemViewer := permissions.SystemViewer(3)
	// Settings before days: a day may name one of the owner's own kinds.
	if data.WeatherSettings != nil {
		a.importWeatherSettings(ctx, cal.ID, campaignID, data, report)
	}
	if data.AskWhenDayPasses || data.AskAtNightEnd {
		if err := a.svc.SetLookBackSettings(ctx, cal.ID, campaignID, data.AskWhenDayPasses, data.AskAtNightEnd); err != nil {
			slog.Warn("import: set ask when a day passes failed", slog.Any("error", err))
			report.Fail(campaigns.SectionCalendar, campaigns.KindCalendar, data.Name, apperror.SafeMessage(err))
		}
	}
	if backup != nil && len(data.WeatherDays) > 0 {
		a.importWeatherDays(ctx, backup, cal.ID, campaignID, data, systemViewer, report)
	}
	if pb, ok := a.svc.(calendar.PlaceBackupService); ok && (len(data.PlaceWeather) > 0 || len(data.PartyMoves) > 0) {
		a.importPlaceWeather(ctx, pb, cal.ID, campaignID, data, idMap, systemViewer, report)
	}
	if backup != nil && calendarDataHasHandSetMoons(data) {
		a.importMoonHands(ctx, backup, cal.ID, campaignID, data, systemViewer, report)
	}

	// Eras, one CreateEra call each — the only way to write eras this
	// service exposes (no bulk SetEras; see CalendarService's doc comment).
	for _, e := range data.Eras {
		startMonth, startDay := eraStartMonthDay(e.StartMonth, e.StartDay)
		var endMonth, endDay *int
		if e.EndYear != nil {
			endMonth, endDay = e.EndMonth, e.EndDay
			if endMonth == nil {
				m := 12
				endMonth = &m
			}
			if endDay == nil {
				d := 31
				endDay = &d
			}
		}
		var loreID *string
		if e.LoreEntitySlug != nil {
			if id, ok := idMap.EntitySlugToID[*e.LoreEntitySlug]; ok {
				loreID = &id
			}
		}
		era, err := a.svc.CreateEra(ctx, cal.ID, campaignID, calendar.EraInput{
			Name: e.Name, StartYear: e.StartYear, StartMonth: startMonth, StartDay: startDay,
			EndYear: e.EndYear, EndMonth: endMonth, EndDay: endDay,
			Description: e.Description, Color: e.Color, SortOrder: e.SortOrder,
			Color2: e.Color2, Style: e.Style, Feel: e.Feel, LoreEntityID: loreID,
			DMNote: e.DMNote, HiddenUntilBegins: e.HiddenUntilBegins,
		})
		if err != nil {
			slog.Warn("import: create era failed", slog.String("name", e.Name), slog.Any("error", err))
			report.Fail(campaigns.SectionCalendar, "era", e.Name, apperror.SafeMessage(err))
			continue
		}
		a.importPageVersions(ctx, campaignID, era.ID, e, idMap, report)
	}
	if l := data.EraLook; l != nil {
		if err := a.svc.SaveEraLook(ctx, cal.ID, campaignID, calendar.EraLook{
			ColorsOn: l.ColorsOn, Feel: l.Feel, Intensity: l.Intensity, Speed: l.Speed,
		}, nil); err != nil {
			slog.Warn("import: set era look failed", slog.Any("error", err))
			report.Fail(campaigns.SectionCalendar, campaigns.KindCalendar, data.Name, apperror.SafeMessage(err))
		}
	}
	if l := data.Sun; l != nil {
		if err := a.svc.SaveSunLook(ctx, cal.ID, campaignID, calendar.SunLook{Kind: l.Kind, Color: l.Color, Style: l.Style}); err != nil {
			slog.Warn("import: set sun failed", slog.Any("error", err))
			report.Fail(campaigns.SectionCalendar, campaigns.KindCalendar, data.Name, apperror.SafeMessage(err))
		}
	}

	// Event kinds (categories), by slug — an event referencing a slug whose
	// kind failed to import (see the icon-validation note above) is still
	// created below, just with no KindID.
	kindIDBySlug := make(map[string]int, len(data.EventCategories)+len(sharedKinds))
	for slug, id := range sharedKinds {
		kindIDBySlug[slug] = id
	}
	for _, c := range data.EventCategories {
		kind, err := a.svc.CreateEventKind(ctx, campaignID, calendar.EventKindInput{
			Slug: c.Slug, Name: c.Name, Icon: c.Icon, Color: c.Color, SortOrder: c.SortOrder,
			DefaultAnnounced: c.DefaultAnnounced,
		})
		if err != nil {
			slog.Warn("import: create event kind failed", slog.String("slug", c.Slug), slog.Any("error", err))
			report.Fail(campaigns.SectionCalendar, "event category", c.Name, apperror.SafeMessage(err))
			continue
		}
		kindIDBySlug[c.Slug] = kind.ID
	}

	// Set current date/time (CreateCalendar only takes CurrentYear) plus the
	// settings CreateCalendarInput has no field for: Hemisphere/
	// ForecastsEnabled/MonthStartsNewWeek. A full restore of an already-
	// exported row, so every field is sent PRESENT — the same reasoning the
	// entity/session importers already use elsewhere in this file (an
	// absent value in the source really does mean "unset"). Real-time
	// tracking is switched on only when the backup carries a zone this
	// server knows; otherwise the fresh calendar's off-by-default state
	// stands, so a bad zone can't also lose the date and settings above.
	var setRealTime *bool
	if data.TracksRealTime && data.RealTimeZone != nil && *data.RealTimeZone != "" {
		if _, err := time.LoadLocation(*data.RealTimeZone); err == nil {
			on := true
			setRealTime = &on
		} else {
			report.Fail(campaigns.SectionCalendar, "real-time setting", data.Name, "its time zone is not one this server knows")
		}
	}
	if err := a.svc.UpdateCalendar(ctx, cal.ID, campaignID, calendar.UpdateCalendarInput{
		Name:               data.Name,
		CurrentMonth:       patch.Of(data.CurrentMonth),
		CurrentDay:         patch.Of(data.CurrentDay),
		CurrentHour:        patch.Of(data.CurrentHour),
		CurrentMinute:      patch.Of(data.CurrentMinute),
		Hemisphere:         patch.FromPtr(data.Hemisphere),
		ForecastsEnabled:   patch.Of(data.ForecastsEnabled),
		MonthStartsNewWeek: patch.Of(data.MonthStartsNewWeek),
		SetRealTime:        setRealTime,
		RealTimeZone:       data.RealTimeZone,
	}); err != nil {
		slog.Warn("import: set current date failed", slog.Any("error", err))
		report.Fail(campaigns.SectionCalendar, campaigns.KindCalendar, data.Name, apperror.SafeMessage(err))
	}

	// Events. CanAuthorDmOnly is forced true: this is a Director-initiated
	// campaign restore (the export/import endpoints are Owner-only end to
	// end), rebuilding events the campaign already had, including dm_only
	// ones — the same trust level ExportCalendar itself was read under.
	//
	// Repeat rules name moons, seasons and other events by their exporting
	// ids, so those are mapped to the new ones. Events another event repeats
	// relative to are created first (an anchor never itself repeats relative
	// to another, so two passes always suffice), and skips and moves go on
	// last, once every event they depend on exists.
	refs := calendarRuleRefs{events: map[string]string{}}
	if calendarDataHasRules(data) || calendarDataHasSkyMoons(data) {
		refs = a.ruleRefsFor(ctx, cal.ID, campaignID, data)
	}
	created := make([]string, len(data.Events))
	for pass := 0; pass < 2; pass++ {
		for i, evt := range data.Events {
			if ruleHasAnchor(evt) != (pass == 1) {
				continue
			}
			created[i] = a.importEvent(ctx, cal.ID, campaignID, evt, idMap, kindIDBySlug, refs, report)
			if created[i] != "" && evt.Ref != "" {
				refs.events[evt.Ref] = created[i]
				idMap.CalendarEventIDs[evt.Ref] = created[i]
			}
		}
	}
	for i, evt := range data.Events {
		if created[i] != "" && len(evt.Overrides) > 0 {
			a.replayOverrides(ctx, cal.ID, campaignID, created[i], evt, report)
		}
		if created[i] != "" && evt.Roll != nil && backup != nil {
			a.importEventRoll(ctx, backup, cal.ID, campaignID, created[i], evt, systemViewer, report)
		}
	}
	// Reveals go on last: an event reveal needs the re-created event.
	if backup != nil && calendarDataHasMoonReveals(data) {
		a.importMoonReveals(ctx, backup, cal.ID, campaignID, data, idMap.CalendarEventIDs, systemViewer, report)
	}

	return kindIDBySlug, nil
}

// importWeatherSettings restores the world's climate and the owner's own
// kinds of weather. Kinds that can't be read are reported and the climate is
// still kept.
func (a *calendarImportAdapter) importWeatherSettings(ctx context.Context, calendarID, campaignID string, data *campaigns.ExportCalendarData, report *campaigns.ImportReport) {
	ws := data.WeatherSettings
	in := calendar.WeatherSettings{
		Climate: ws.Climate, Continuity: ws.Continuity, Kinds: []calendar.WeatherKind{},
		ForecastDays: ws.ForecastDays, ForecastsEnabled: data.ForecastsEnabled,
	}
	if in.ForecastDays == 0 {
		in.ForecastDays = calendar.DefaultForecastDays
	}
	if len(ws.Kinds) > 0 {
		if err := json.Unmarshal(ws.Kinds, &in.Kinds); err != nil {
			in.Kinds = []calendar.WeatherKind{}
			report.Fail(campaigns.SectionCalendar, "kinds of weather", data.Name, "they were not readable")
		}
	}
	if err := a.svc.SetWeatherSettings(ctx, calendarID, campaignID, in); err != nil {
		slog.Warn("import: set weather settings failed", slog.Any("error", err))
		report.Fail(campaigns.SectionCalendar, "weather settings", data.Name, apperror.SafeMessage(err))
	}
}

// exportWeatherDay is one stored reading as a backup carries it.
func exportWeatherDay(d calendar.DayWeather) campaigns.ExportCalendarWeatherDay {
	return campaigns.ExportCalendarWeatherDay{
		Year: d.Year, Month: d.Month, Day: d.Day, Source: d.Source,
		Locked: d.Locked != nil && *d.Locked,
		ExportCalendarWeather: exportWeatherReading(d.PresetID, d.PresetLabel, d.Icon, d.Color,
			d.TemperatureCelsius, d.Wind, d.Precipitation, d.ZoneID, d.ZoneName, d.Description),
	}
}

// exportPlaceWeather adds each place's readings and the party's moves,
// naming places by page slug. A place with no slug (not a page this backup
// carries) is left out, as is a move there: restored, it could only point
// somewhere else.
func exportPlaceWeather(ctx context.Context, pb calendar.PlaceBackupService, calendarID, campaignID string, v permissions.Viewer, entitySlugLookup func(string) string, data *campaigns.ExportCalendarData) error {
	backup, err := pb.PlaceWeatherForBackup(ctx, calendarID, campaignID, v)
	if err != nil {
		return fmt.Errorf("export place weather: %w", err)
	}
	if backup == nil {
		return nil
	}
	for placeID, days := range backup.Days {
		slug := entitySlugLookup(placeID)
		if slug == "" || len(days) == 0 {
			continue
		}
		place := campaigns.ExportCalendarPlaceWeather{PlaceSlug: slug}
		for _, d := range days {
			place.Days = append(place.Days, exportWeatherDay(d))
		}
		data.PlaceWeather = append(data.PlaceWeather, place)
	}
	// Map order is random; a stable order keeps two backups of the same
	// campaign comparable.
	sort.Slice(data.PlaceWeather, func(i, j int) bool { return data.PlaceWeather[i].PlaceSlug < data.PlaceWeather[j].PlaceSlug })
	for _, m := range backup.Marks {
		move := campaigns.ExportCalendarPartyMove{Year: m.Year, Month: m.Month, Day: m.Day}
		if m.PlaceID != "" {
			if move.PlaceSlug = entitySlugLookup(m.PlaceID); move.PlaceSlug == "" {
				continue
			}
		}
		data.PartyMoves = append(data.PartyMoves, move)
	}
	return nil
}

// importPlaceWeather restores each place's readings and the party's moves,
// finding each place by its page slug among the pages this import created.
func (a *calendarImportAdapter) importPlaceWeather(ctx context.Context, pb calendar.PlaceBackupService, calendarID, campaignID string, data *campaigns.ExportCalendarData, idMap *campaigns.IDMap, v permissions.Viewer, report *campaigns.ImportReport) {
	for _, p := range data.PlaceWeather {
		placeID, ok := idMap.EntitySlugToID[p.PlaceSlug]
		if !ok {
			report.Fail(campaigns.SectionCalendar, "place weather", p.PlaceSlug, "the place's page was not restored, so its weather was not either")
			continue
		}
		days := make([]calendar.DayWeather, len(p.Days))
		for i, d := range p.Days {
			days[i] = importWeatherDay(d)
		}
		skipped, err := pb.RestorePlaceWeather(ctx, calendarID, campaignID, placeID, days, v)
		if err != nil {
			slog.Warn("import: place weather failed", slog.String("place", p.PlaceSlug), slog.Any("error", err))
			report.Fail(campaigns.SectionCalendar, "place weather", p.PlaceSlug, apperror.SafeMessage(err))
			continue
		}
		if skipped > 0 {
			report.FailN(campaigns.SectionCalendar, "place weather", p.PlaceSlug, "a reading's day is not on this calendar, or the reading is not valid", skipped)
		}
	}
	if len(data.PartyMoves) == 0 {
		return
	}
	marks := make([]calendar.PartyMark, 0, len(data.PartyMoves))
	missing := 0
	for _, m := range data.PartyMoves {
		mark := calendar.PartyMark{Year: m.Year, Month: m.Month, Day: m.Day}
		if m.PlaceSlug != "" {
			id, ok := idMap.EntitySlugToID[m.PlaceSlug]
			if !ok {
				missing++
				continue
			}
			mark.PlaceID = id
		}
		marks = append(marks, mark)
	}
	if missing > 0 {
		report.FailN(campaigns.SectionCalendar, "party move", data.Name, "the place's page was not restored", missing)
	}
	skipped, err := pb.RestorePartyMoves(ctx, calendarID, campaignID, marks, v)
	if err != nil {
		slog.Warn("import: party moves failed", slog.Any("error", err))
		report.Fail(campaigns.SectionCalendar, "party moves", data.Name, apperror.SafeMessage(err))
		return
	}
	if skipped > 0 {
		report.FailN(campaigns.SectionCalendar, "party move", data.Name, "a move's day is not on this calendar, or its place is not a page here", skipped)
	}
}

// importWeatherDay is one backed-up reading as the calendar stores it.
func importWeatherDay(d campaigns.ExportCalendarWeatherDay) calendar.DayWeather {
	locked := d.Locked
	w := d.ExportCalendarWeather
	return calendar.DayWeather{
		Year: d.Year, Month: d.Month, Day: d.Day, Source: d.Source, Locked: &locked,
		PresetID: w.PresetID, PresetLabel: w.PresetLabel, Icon: w.Icon, Color: w.Color,
		TemperatureCelsius: w.TemperatureCelsius, ZoneID: w.ZoneID, ZoneName: w.ZoneName,
		Description: w.Description,
		Wind: &calendar.Wind{SpeedKPH: w.WindSpeedKPH, SpeedTier: w.WindSpeedTier,
			Direction: w.WindDirection, DirectionDegrees: w.WindDirectionDegrees},
		Precipitation: &calendar.Precipitation{Type: w.PrecipitationType, Intensity: w.PrecipitationIntensity},
	}
}

// importWeatherDays restores the day-by-day readings with their sources and
// locks. A reading the calendar no longer has room for is reported.
func (a *calendarImportAdapter) importWeatherDays(ctx context.Context, backup calendar.BackupService, calendarID, campaignID string, data *campaigns.ExportCalendarData, v permissions.Viewer, report *campaigns.ImportReport) {
	days := make([]calendar.DayWeather, len(data.WeatherDays))
	for i, d := range data.WeatherDays {
		days[i] = importWeatherDay(d)
	}
	skipped, err := backup.RestoreDayWeather(ctx, calendarID, campaignID, days, v)
	if err != nil {
		slog.Warn("import: day weather failed", slog.Any("error", err))
		report.Fail(campaigns.SectionCalendar, "day weather", data.Name, apperror.SafeMessage(err))
		return
	}
	if skipped > 0 {
		report.FailN(campaigns.SectionCalendar, "day weather", data.Name, "a reading's day is not on this calendar, or the reading is not valid", skipped)
	}
}

// calendarDataHasHandSetMoons reports whether any moon was set by hand.
func calendarDataHasHandSetMoons(data *campaigns.ExportCalendarData) bool {
	for _, m := range data.Moons {
		if m.PhaseMode == calendar.MoonManual {
			return true
		}
	}
	return false
}

// calendarDataHasMoonReveals reports whether any moon carries a reveal.
func calendarDataHasMoonReveals(data *campaigns.ExportCalendarData) bool {
	for _, m := range data.Moons {
		if len(m.Reveals) > 0 {
			return true
		}
	}
	return false
}

// importMoonReveals puts the days hidden moons are shown back, matching each
// moon by name and each event reveal to the re-created event by its export
// ref. A reveal whose event was not restored is skipped and counted, never
// pointed at another event.
func (a *calendarImportAdapter) importMoonReveals(ctx context.Context, backup calendar.BackupService, calendarID, campaignID string, data *campaigns.ExportCalendarData, eventIDs map[string]string, v permissions.Viewer, report *campaigns.ImportReport) {
	cal, err := a.svc.GetCalendarForViewer(ctx, calendarID, campaignID, v)
	if err != nil {
		report.Fail(campaigns.SectionCalendar, "moons", data.Name, apperror.SafeMessage(err))
		return
	}
	idByName := make(map[string]int, len(cal.Moons))
	for _, m := range cal.Moons {
		idByName[m.Name] = m.ID
	}
	for _, m := range data.Moons {
		if len(m.Reveals) == 0 {
			continue
		}
		id, ok := idByName[m.Name]
		if !ok {
			report.Fail(campaigns.SectionCalendar, "moon", m.Name, "the moon was not restored, so the days it is shown were not either")
			continue
		}
		var reveals []calendar.MoonReveal
		unmatched := 0
		for _, r := range m.Reveals {
			rv := calendar.MoonReveal{Kind: r.Kind}
			if r.Start != nil {
				rv.Start = &calendar.DayDate{Year: r.Start.Year, Month: r.Start.Month, Day: r.Start.Day}
			}
			if r.End != nil {
				rv.End = &calendar.DayDate{Year: r.End.Year, Month: r.End.Month, Day: r.End.Day}
			}
			if r.Kind == calendar.RevealEvent {
				newID, ok := eventIDs[r.EventRef]
				if !ok {
					unmatched++
					continue
				}
				rv.EventID = &newID
			}
			reveals = append(reveals, rv)
		}
		skipped, err := backup.RestoreMoonReveals(ctx, calendarID, campaignID, id, reveals, v)
		if err != nil {
			slog.Warn("import: moon reveals failed", slog.String("moon", m.Name), slog.Any("error", err))
			report.Fail(campaigns.SectionCalendar, "moon", m.Name, apperror.SafeMessage(err))
			continue
		}
		if skipped+unmatched > 0 {
			report.FailN(campaigns.SectionCalendar, "moon reveal", m.Name, "a reveal's day is not on this calendar, or its event was not restored", skipped+unmatched)
		}
	}
}

// importMoonHands puts hand-set moons back, matching each to the re-created
// moon by name.
func (a *calendarImportAdapter) importMoonHands(ctx context.Context, backup calendar.BackupService, calendarID, campaignID string, data *campaigns.ExportCalendarData, v permissions.Viewer, report *campaigns.ImportReport) {
	cal, err := a.svc.GetCalendarForViewer(ctx, calendarID, campaignID, v)
	if err != nil {
		report.Fail(campaigns.SectionCalendar, "moons", data.Name, apperror.SafeMessage(err))
		return
	}
	idByName := make(map[string]int, len(cal.Moons))
	for _, m := range cal.Moons {
		idByName[m.Name] = m.ID
	}
	for _, m := range data.Moons {
		if m.PhaseMode != calendar.MoonManual {
			continue
		}
		id, ok := idByName[m.Name]
		if !ok {
			report.Fail(campaigns.SectionCalendar, "moon", m.Name, "the moon was not restored, so its hand-set marks were not either")
			continue
		}
		hand := calendar.MoonHand{StateNames: m.StateNames}
		for _, k := range m.Marks {
			hand.Marks = append(hand.Marks, calendar.MoonMark{Year: k.Year, Month: k.Month, Day: k.Day, State: k.State, Shown: k.Shown})
		}
		skipped, err := backup.RestoreMoonHand(ctx, calendarID, campaignID, id, hand, v)
		if err != nil {
			slog.Warn("import: hand-set moon failed", slog.String("moon", m.Name), slog.Any("error", err))
			report.Fail(campaigns.SectionCalendar, "moon", m.Name, apperror.SafeMessage(err))
			continue
		}
		if skipped > 0 {
			report.FailN(campaigns.SectionCalendar, "moon mark", m.Name, "a mark's day is not on this calendar, or its state is unknown", skipped)
		}
	}
}

// importEventRoll restores one event's roll and its stored nights.
func (a *calendarImportAdapter) importEventRoll(ctx context.Context, backup calendar.BackupService, calendarID, campaignID, eventID string, evt campaigns.ExportCalendarEvent, v permissions.Viewer, report *campaigns.ImportReport) {
	roll := calendar.EventRollBackup{TableName: evt.Roll.TableName}
	if err := json.Unmarshal(evt.Roll.Config, &roll.Config); err != nil {
		report.Fail(campaigns.SectionCalendar, "event roll", evt.Name, "the roll's settings could not be read")
		return
	}
	for _, n := range evt.Roll.Nights {
		roll.Nights = append(roll.Nights, calendar.RollNight{
			Year: n.Year, Month: n.Month, Day: n.Day, Total: n.Total, Faces: n.Faces,
			Entry: n.Entry, Source: n.Source, Locked: n.Locked, Told: n.Told,
		})
	}
	dropped, err := backup.RestoreEventRoll(ctx, eventID, calendarID, campaignID, roll, v)
	if err != nil {
		slog.Warn("import: event roll failed", slog.String("event", evt.Name), slog.Any("error", err))
		report.Fail(campaigns.SectionCalendar, "event roll", evt.Name, apperror.SafeMessage(err))
		return
	}
	if dropped {
		report.Fail(campaigns.SectionCalendar, "event roll", evt.Name,
			fmt.Sprintf("it rolls on the table %q, which this campaign does not have, so the roll was left off", evt.Roll.TableName))
	}
}

// replayOverrides re-applies one event's skips and moves. The export lists
// them by date, which is not an order they can always be written in: moving
// D1 onto D2 is refused while D2 still holds its own occurrence, so a
// series where D2 was first moved away (or skipped) must have that written
// first. Skips go first, then moves, and a move refused as a conflict is
// retried after the others until a round makes no progress; only what is
// still refused then is reported.
func (a *calendarImportAdapter) replayOverrides(ctx context.Context, calendarID, campaignID, eventID string, evt campaigns.ExportCalendarEvent, report *campaigns.ImportReport) {
	systemViewer := permissions.SystemViewer(3)
	apply := func(o campaigns.ExportCalendarEventOverride) error {
		input := calendar.OccurrenceOverrideInput{Action: o.Action}
		if o.NewYear != nil && o.NewMonth != nil && o.NewDay != nil {
			input.Year, input.Month, input.Day = *o.NewYear, *o.NewMonth, *o.NewDay
		}
		occ := calendar.DayDate{Year: o.Year, Month: o.Month, Day: o.Day}
		_, err := a.svc.SetOccurrenceOverride(ctx, eventID, calendarID, campaignID, occ, input, systemViewer)
		return err
	}
	fail := func(err error) {
		slog.Warn("import: occurrence override failed", slog.String("event", evt.Name), slog.Any("error", err))
		report.Fail(campaigns.SectionCalendar, "calendar event occurrence", evt.Name, apperror.SafeMessage(err))
	}

	var pending []campaigns.ExportCalendarEventOverride
	for _, o := range evt.Overrides {
		if o.Action == calendar.OverrideMove {
			pending = append(pending, o)
			continue
		}
		if err := apply(o); err != nil {
			fail(err)
		}
	}
	lastErr := map[int]error{}
	for len(pending) > 0 {
		var retry []campaigns.ExportCalendarEventOverride
		for _, o := range pending {
			err := apply(o)
			switch {
			case err == nil:
			case apperror.SafeCode(err) == http.StatusConflict:
				lastErr[len(retry)] = err
				retry = append(retry, o)
			default:
				fail(err)
			}
		}
		if len(retry) == len(pending) {
			for i := range retry {
				fail(lastErr[i])
			}
			return
		}
		pending = retry
		lastErr = map[int]error{}
	}
}

// calendarRuleRefs maps an export's ids (moons, seasons, events) to the ones
// the import created, for repeat rules that name them.
type calendarRuleRefs struct {
	moons   map[int]int
	seasons map[int]int
	events  map[string]string
}

// calendarDataHasSkyMoons reports whether any event's sky event names a
// moon, whose id must be mapped like a rule's.
func calendarDataHasSkyMoons(data *campaigns.ExportCalendarData) bool {
	for _, e := range data.Events {
		if calendar.PayloadNamesMoons(e.Payload) {
			return true
		}
	}
	return false
}

// calendarDataHasRules reports whether any event carries a repeat rule.
func calendarDataHasRules(data *campaigns.ExportCalendarData) bool {
	for _, e := range data.Events {
		if len(e.RecurrenceRule) > 0 {
			return true
		}
	}
	return false
}

// ruleHasAnchor reports whether an exported event repeats relative to
// another event. A rule on an event of any other type is never used, so it
// never orders the import; an unreadable rule counts as anchor-free and
// importEvent reports it.
func ruleHasAnchor(evt campaigns.ExportCalendarEvent) bool {
	if len(evt.RecurrenceRule) == 0 || derefStr(evt.RecurrenceType) != calendar.RecurrenceByRule {
		return false
	}
	var r calendar.RecurrenceRule
	if err := json.Unmarshal(evt.RecurrenceRule, &r); err != nil {
		return false
	}
	for _, c := range r.Match {
		if c.Kind == calendar.RuleAfterEvent || c.Kind == calendar.RuleRelativeToEvent {
			return true
		}
	}
	return false
}

// derefStr is *s, or "" for nil.
func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// ruleRefsFor pairs the export's moons and seasons with the ones just
// created, in order: SetMoons/SetSeasons insert in list order, so the new
// rows sorted by id line up with the export's. A count mismatch (a failed
// set) leaves that map empty and a rule naming one then fails its own
// create, reported per event.
func (a *calendarImportAdapter) ruleRefsFor(ctx context.Context, calendarID, campaignID string, data *campaigns.ExportCalendarData) calendarRuleRefs {
	refs := calendarRuleRefs{moons: map[int]int{}, seasons: map[int]int{}, events: map[string]string{}}
	cal, err := a.svc.GetCalendarForViewer(ctx, calendarID, campaignID, permissions.SystemViewer(3))
	if err != nil {
		slog.Warn("import: reading new calendar for rule references failed", slog.Any("error", err))
		return refs
	}
	moons := append([]calendar.Moon(nil), cal.Moons...)
	sort.Slice(moons, func(i, j int) bool { return moons[i].ID < moons[j].ID })
	if len(moons) == len(data.Moons) {
		for i, m := range data.Moons {
			if m.Ref != 0 {
				refs.moons[m.Ref] = moons[i].ID
			}
		}
	}
	seasons := append([]calendar.Season(nil), cal.Seasons...)
	sort.Slice(seasons, func(i, j int) bool { return seasons[i].ID < seasons[j].ID })
	if len(seasons) == len(data.Seasons) {
		for i, s := range data.Seasons {
			if s.Ref != 0 {
				refs.seasons[s.Ref] = seasons[i].ID
			}
		}
	}
	return refs
}

// remapRule rewrites a stored rule's moon, season and event ids to the
// import's. An id with no mapping is left as is, so the create refuses it
// and the event is reported rather than repeating on the wrong thing.
func remapRule(raw json.RawMessage, refs calendarRuleRefs) (json.RawMessage, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var r calendar.RecurrenceRule
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	for i := range r.Match {
		c := &r.Match[i]
		if id, ok := refs.moons[c.MoonID]; ok && c.MoonID != 0 {
			c.MoonID = id
		}
		if id, ok := refs.seasons[c.SeasonID]; ok && c.SeasonID != 0 {
			c.SeasonID = id
		}
		if id, ok := refs.events[c.EventID]; ok && c.EventID != "" {
			c.EventID = id
		}
	}
	return json.Marshal(r)
}

// importEvent creates one exported event and returns its new id, or "" when
// it failed (reported).
func (a *calendarImportAdapter) importEvent(ctx context.Context, calendarID, campaignID string, evt campaigns.ExportCalendarEvent, idMap *campaigns.IDMap, kindIDBySlug map[string]int, refs calendarRuleRefs, report *campaigns.ImportReport) string {
	var entityID *string
	if evt.EntitySlug != nil {
		if id, ok := idMap.EntitySlugToID[*evt.EntitySlug]; ok {
			entityID = &id
		}
	}
	var kindID *int
	if evt.Category != nil {
		if id, ok := kindIDBySlug[*evt.Category]; ok {
			kindID = &id
		}
	}
	// A rule left on an event of another type (an older export) is not
	// sent: the create would drop it anyway, and an unreadable one must not
	// cost the event.
	var rule json.RawMessage
	var err error
	if derefStr(evt.RecurrenceType) == calendar.RecurrenceByRule {
		rule, err = remapRule(evt.RecurrenceRule, refs)
	}
	if err != nil {
		report.Fail(campaigns.SectionCalendar, "calendar event", evt.Name, "unreadable repeat rule")
		return ""
	}
	// A sky event's moons are the exporting calendar's ids; one that cannot
	// be mapped, or a sky event that no longer passes, is left off and
	// reported rather than costing the event. The report's kind names the
	// setting, not the event, because the event itself is restored.
	payload, skyNote := calendar.ImportedEventPayload(evt.Payload, refs.moons)
	if skyNote != "" {
		report.Fail(campaigns.SectionCalendar, "event sky setting", evt.Name, skyNote)
	}
	evtVis, evtRules, demoted := importPlayerRules(ctx, a.users, evt.Visibility, evt.VisibilityRules)
	if demoted {
		report.Fail(campaigns.SectionCalendar, "calendar event", evt.Name, importedHiddenReason)
	}
	created, err := a.svc.CreateEvent(ctx, calendarID, campaignID, calendar.CreateEventInput{
		Name:                     evt.Name,
		Description:              evt.Description,
		DescriptionHTML:          evt.DescriptionHTML,
		EntityID:                 entityID,
		Year:                     evt.Year,
		Month:                    evt.Month,
		Day:                      evt.Day,
		StartHour:                evt.StartHour,
		StartMinute:              evt.StartMinute,
		EndYear:                  evt.EndYear,
		EndMonth:                 evt.EndMonth,
		EndDay:                   evt.EndDay,
		EndHour:                  evt.EndHour,
		EndMinute:                evt.EndMinute,
		IsRecurring:              evt.IsRecurring,
		RecurrenceType:           evt.RecurrenceType,
		RecurrenceInterval:       evt.RecurrenceInterval,
		RecurrenceEndYear:        evt.RecurrenceEndYear,
		RecurrenceEndMonth:       evt.RecurrenceEndMonth,
		RecurrenceEndDay:         evt.RecurrenceEndDay,
		RecurrenceMaxOccurrences: evt.RecurrenceMaxOccurrences,
		RecurrenceRule:           rule,
		Visibility:               evtVis,
		VisibilityRules:          evtRules,
		KindID:                   kindID,
		Announced:                evt.Announced,
		Tier:                     evt.Tier,
		Color:                    evt.Color,
		Icon:                     evt.Icon,
		AllDay:                   evt.AllDay,
		Payload:                  payload,
		Status:                   evt.Status,
		Outcome:                  evt.Outcome,
		MovedFrom:                backupMovedFrom(evt),
		AskAfter:                 evt.AskAfter,
		CanAuthorDmOnly:          true,
		Author:                   permissions.SystemViewer(3),
	})
	if err != nil {
		slog.Warn("import: create calendar event failed", slog.String("name", evt.Name), slog.Any("error", err))
		report.Fail(campaigns.SectionCalendar, "calendar event", evt.Name, apperror.SafeMessage(err))
		return ""
	}
	return created.ID
}

// backupStatus is the status a backup writes: planned (and an older row's
// empty status) is left out, so the file reads as before.
func backupStatus(s string) string {
	if s == calendar.EventStatusPlanned {
		return ""
	}
	return s
}

// backupMovedFrom is the day a backed-up moved event was planned for, or
// nil. The calendar keeps it only on a moved event and checks it there.
func backupMovedFrom(evt campaigns.ExportCalendarEvent) *calendar.DayDate {
	if evt.MovedFromYear == nil || evt.MovedFromMonth == nil || evt.MovedFromDay == nil {
		return nil
	}
	return &calendar.DayDate{Year: *evt.MovedFromYear, Month: *evt.MovedFromMonth, Day: *evt.MovedFromDay}
}

// eraStartMonthDay resolves an imported era's start month/day: a modern
// export always carries real values (validated 1-12 / 1-31 at creation, see
// validateEraShape), so 0 only appears from a PRE-V5 backup whose
// ExportCalendarEra never had these fields (see its doc comment) — read as
// "day-level precision unknown" and defaulted to the 1st of the start year,
// the same "whole year" reading Era.ContainsDate gives an end year with no
// end month/day.
func eraStartMonthDay(month, day int) (int, int) {
	if month == 0 {
		month = 1
	}
	if day == 0 {
		day = 1
	}
	return month, day
}

// importCalendarVisibility resolves an imported calendar's visibility,
// never trusting the JSON blindly. A recognized value ("everyone" or
// "dm_only") passes through unchanged. Anything else — including "" from a
// PRE-V5 backup, which never had this field (see ExportCalendarData's doc
// comment) — fails toward privacy rather than toward exposure: a calendar
// that was actually dm_only before the backup must never come back as
// "everyone" just because the backup predates this field or was corrupted,
// so an unknown value defaults to dm_only, not everyone.
func importCalendarVisibility(v string) string {
	switch v {
	case "everyone", "dm_only":
		return v
	default:
		return "dm_only"
	}
}

// importMoonHidden resolves an imported moon's HiddenFromPlayers, mirroring
// importCalendarVisibility's reasoning one field down: a nil pointer means
// the backup predates ExportCalendarMoon.HiddenFromPlayers and
// never recorded whether the Director had hidden this moon, so it must fail
// toward privacy rather than toward exposure — an unknown value imports as
// hidden, never visible, so restoring an old backup can never un-hide a moon
// on its own.
func importMoonHidden(hidden *bool) bool {
	if hidden == nil {
		return true
	}
	return *hidden
}

// sessionImportAdapter implements campaigns.SessionImporter.
type sessionImportAdapter struct {
	svc sessions.SessionService
	// pictures restores each night's picture. Nil-safe.
	pictures sessions.NightPictureStore
	// presence carries the corrections to who was at each night. Nil-safe.
	presence sessions.NightPresenceStore
}

// ImportSessions creates sessions from import data.
func (a *sessionImportAdapter) ImportSessions(ctx context.Context, campaignID, userID string, data []campaigns.ExportSession, idMap *campaigns.IDMap, report *campaigns.ImportReport) error {
	for _, sess := range data {
		newSession, err := a.svc.CreateSession(ctx, campaignID, sessions.CreateSessionInput{
			Name:                 sess.Name,
			ScheduledDate:        sess.ScheduledDate,
			ScheduledTime:        sess.ScheduledTime,
			CalendarYear:         sess.CalendarYear,
			CalendarMonth:        sess.CalendarMonth,
			CalendarDay:          sess.CalendarDay,
			IsRecurring:          sess.IsRecurring,
			RecurrenceType:       sess.RecurrenceType,
			RecurrenceInterval:   sess.RecurrenceInterval,
			RecurrenceDayOfWeek:  sess.RecurrenceDayOfWeek,
			RecurrenceEndDate:    sess.RecurrenceEndDate,
			RecurrenceDayOfMonth: sess.RecurrenceDayOfMonth,
			CreatedBy:            userID,
		})
		if err != nil {
			slog.Warn("import: create session failed", slog.String("name", sess.Name), slog.Any("error", err))
			report.Fail("sessions", "session", sess.Name, apperror.SafeMessage(err))
			continue
		}

		// Apply summary and status via UpdateSession.
		if sess.Summary != nil || sess.Status != "" {
			status := sess.Status
			if status == "" {
				status = "planned"
			}
			// Full restore of an exported row: every field is sent
			// explicitly, since an explicit null clears under the
			// partial-update contract and patch.FromPtr renders exactly that.
			_, _ = a.svc.UpdateSession(ctx, newSession.ID, sessions.UpdateSessionInput{
				Name:               patch.Of(sess.Name),
				Summary:            patch.FromPtr(sess.Summary),
				ScheduledDate:      patch.FromPtr(sess.ScheduledDate),
				ScheduledTime:      patch.FromPtr(sess.ScheduledTime),
				CalendarYear:       patch.FromPtr(sess.CalendarYear),
				CalendarMonth:      patch.FromPtr(sess.CalendarMonth),
				CalendarDay:        patch.FromPtr(sess.CalendarDay),
				Status:             patch.Of(status),
				IsRecurring:        patch.Of(sess.IsRecurring),
				RecurrenceType:     patch.FromPtr(sess.RecurrenceType),
				RecurrenceInterval: patch.Of(sess.RecurrenceInterval),
			})
		}

		// Apply recap if present.
		if sess.Recap != nil || sess.RecapHTML != nil {
			if err := a.svc.UpdateSessionRecap(ctx, newSession.ID, sess.Recap, sess.RecapHTML); err != nil {
				slog.Warn("import: restore recap failed", slog.String("session", sess.Name), slog.Any("error", err))
				report.Fail("sessions", "recap", sess.Name, apperror.SafeMessage(err))
			}
		}

		a.restoreNightPicture(ctx, newSession.ID, "", sess.Name, sess.PictureID, idMap, report)

		for _, n := range sess.NightRecaps {
			if n.Recap != nil || n.RecapHTML != nil {
				if err := a.svc.RestoreNightRecap(ctx, newSession.ID, n.Date, n.Recap, n.RecapHTML); err != nil {
					slog.Warn("import: restore night recap failed", slog.String("session", sess.Name), slog.Any("error", err))
					report.Fail("sessions", "recap", sess.Name+", "+n.Date, apperror.SafeMessage(err))
					continue
				}
			}
			a.restoreNightPicture(ctx, newSession.ID, n.Date, sess.Name+", "+n.Date, n.PictureID, idMap, report)
		}

		if a.presence != nil {
			for _, p := range sess.Presence {
				c := sessions.PresenceCorrection{Date: p.Date, UserID: p.UserID, WasThere: p.WasThere, SetBy: userID}
				if err := a.presence.Restore(ctx, newSession.ID, c); err != nil {
					slog.Warn("import: restore who was there failed", slog.String("session", sess.Name), slog.Any("error", err))
					report.Fail("sessions", "session attendee list", sess.Name+", "+p.Date, apperror.SafeMessage(err))
				}
			}
		}

		// Link entities (LinkEntity requires campaignID for IDOR checks).
		for _, se := range sess.Entities {
			if entityID, ok := idMap.EntitySlugToID[se.EntitySlug]; ok {
				_ = a.svc.LinkEntity(ctx, newSession.ID, entityID, se.Role, campaignID)
			}
		}

		// Import attendees. Invite all, then update RSVP status for non-invited.
		if len(sess.Attendees) > 0 {
			userIDs := make([]string, 0, len(sess.Attendees))
			for _, att := range sess.Attendees {
				userIDs = append(userIDs, att.UserID)
			}
			if err := a.svc.InviteAll(ctx, newSession.ID, userIDs); err != nil {
				slog.Warn("import: invite attendees failed", slog.String("session", sess.Name), slog.Any("error", err))
				report.Fail("sessions", "session attendee list", sess.Name, apperror.SafeMessage(err))
			} else {
				// Update statuses for attendees who responded.
				for _, att := range sess.Attendees {
					if att.Status != "invited" {
						_ = a.svc.UpdateRSVP(ctx, newSession.ID, att.UserID, att.Status)
					}
				}
			}
		}
	}
	return nil
}

// restoreNightPicture puts one night's picture back, only when the import
// restored its file. slot is "" for the game night's own, else a date.
func (a *sessionImportAdapter) restoreNightPicture(ctx context.Context, sessionID, slot, name, pictureID string, idMap *campaigns.IDMap, report *campaigns.ImportReport) {
	if a.pictures == nil || pictureID == "" {
		return
	}
	if id, ok := restoredMediaID(idMap, pictureID); !ok {
		report.Fail("sessions", "picture", name, "its picture was not restored")
	} else if err := a.pictures.RestorePicture(ctx, sessionID, slot, id); err != nil {
		slog.Warn("import: restore night picture failed", slog.String("session", name), slog.Any("error", err))
		report.Fail("sessions", "picture", name, apperror.SafeMessage(err))
	}
}

// timelineImportAdapter implements campaigns.TimelineImporter.
type timelineImportAdapter struct {
	svc   timeline.TimelineService
	users importUserLookup
}

// ImportTimelines creates timelines from import data.
func (a *timelineImportAdapter) ImportTimelines(ctx context.Context, campaignID, userID string, data []campaigns.ExportTimeline, idMap *campaigns.IDMap, report *campaigns.ImportReport) error {
	for _, tl := range data {
		calendarID := importTimelineCalendar(tl, idMap)

		// Per-player rules are written after the row exists, so the row starts
		// Director-only and opens only once its rules are on it.
		vis, rules, demoted := importPlayerRules(ctx, a.users, tl.Visibility, tl.VisibilityRules)
		firstVis := vis
		if rules != nil {
			firstVis = "dm_only"
		}
		newTimeline, err := a.svc.CreateTimeline(ctx, campaignID, timeline.CreateTimelineInput{
			CampaignID:  campaignID,
			CalendarID:  calendarID,
			Name:        tl.Name,
			Description: tl.Description,
			Color:       tl.Color,
			Icon:        tl.Icon,
			Visibility:  firstVis,
			ZoomDefault: tl.ZoomDefault,
			CreatedBy:   userID,
		})
		if err != nil {
			slog.Warn("import: create timeline failed", slog.String("name", tl.Name), slog.Any("error", err))
			report.Fail(campaigns.SectionTimelines, campaigns.KindTimeline, tl.Name, apperror.SafeMessage(err))
			continue
		}
		if rules != nil {
			if err := a.svc.UpdateTimeline(ctx, newTimeline.ID, timeline.UpdateTimelineInput{
				Name: tl.Name, Visibility: patch.Of(vis), VisibilityRules: patch.Of(*rules),
			}); err != nil {
				slog.Warn("import: timeline visibility failed", slog.String("name", tl.Name), slog.Any("error", err))
				report.Fail(campaigns.SectionTimelines, campaigns.KindTimeline, tl.Name, apperror.SafeMessage(err))
			}
		}
		if demoted {
			report.Fail(campaigns.SectionTimelines, campaigns.KindTimeline, tl.Name, importedHiddenReason)
		}

		// Create standalone events and track index → new event ID for connections.
		eventIndexToID := make(map[int]string, len(tl.Events))
		for i, evt := range tl.Events {
			var entityID *string
			if evt.EntitySlug != nil {
				if id, ok := idMap.EntitySlugToID[*evt.EntitySlug]; ok {
					entityID = &id
				}
			}
			evtVis, evtRules, evtDemoted := importPlayerRules(ctx, a.users, evt.Visibility, evt.VisibilityRules)
			firstVis := evtVis
			if evtRules != nil {
				firstVis = "dm_only"
			}
			newEvt, err := a.svc.CreateStandaloneEvent(ctx, newTimeline.ID, timeline.CreateTimelineEventInput{
				Name:            evt.Name,
				Description:     evt.Description,
				DescriptionHTML: evt.DescriptionHTML,
				EntityID:        entityID,
				Year:            evt.Year,
				Month:           evt.Month,
				Day:             evt.Day,
				StartHour:       evt.StartHour,
				StartMinute:     evt.StartMinute,
				EndYear:         evt.EndYear,
				EndMonth:        evt.EndMonth,
				EndDay:          evt.EndDay,
				EndHour:         evt.EndHour,
				EndMinute:       evt.EndMinute,
				IsRecurring:     evt.IsRecurring,
				RecurrenceType:  evt.RecurrenceType,
				Category:        evt.Category,
				Visibility:      firstVis,
				Label:           evt.Label,
				Color:           evt.Color,
				CreatedBy:       userID,
			})
			if err != nil {
				slog.Warn("import: create timeline event failed", slog.String("name", evt.Name), slog.Any("error", err))
				report.Fail("timelines", "timeline event", evt.Name, apperror.SafeMessage(err))
				continue
			}
			if evtRules != nil {
				// A restore is a declared SYSTEM caller (ADR-049), like the export.
				if err := a.svc.UpdateStandaloneEvent(ctx, newTimeline.ID, newEvt.ID, timeline.UpdateTimelineEventInput{
					Visibility: patch.Of(evtVis), VisibilityRules: patch.Of(*evtRules),
				}, permissions.SystemViewer(permissions.RoleOwner)); err != nil {
					slog.Warn("import: timeline event visibility failed", slog.String("name", evt.Name), slog.Any("error", err))
					report.Fail("timelines", "timeline event", evt.Name, apperror.SafeMessage(err))
				}
			}
			if evtDemoted {
				report.Fail("timelines", "timeline event", evt.Name, importedHiddenReason)
			}
			eventIndexToID[i] = newEvt.ID
		}

		// Create connections between imported events.
		for _, conn := range tl.Connections {
			srcID, srcOK := eventIndexToID[conn.SourceIndex]
			tgtID, tgtOK := eventIndexToID[conn.TargetIndex]
			if !srcOK || !tgtOK {
				continue
			}
			_, err := a.svc.CreateConnection(ctx, newTimeline.ID, timeline.CreateConnectionInput{
				SourceID:   srcID,
				TargetID:   tgtID,
				SourceType: "standalone",
				TargetType: "standalone",
				Label:      conn.Label,
				Color:      conn.Color,
				Style:      conn.Style,
			})
			if err != nil {
				slog.Warn("import: create timeline connection failed", slog.Any("error", err))
				report.Fail("timelines", "timeline connection", tl.Name, apperror.SafeMessage(err))
			}
		}

		// Re-link the calendar events the timeline showed, in their order.
		if calendarID != nil {
			for _, l := range tl.CalendarEventLinks {
				eventID, ok := idMap.CalendarEventIDs[l.EventRef]
				if !ok {
					report.Fail("timelines", "timeline event link", tl.Name, "its calendar event is not in the file")
					continue
				}
				// An older file may carry a colour that is not a hex colour;
				// the link comes back without it rather than not at all.
				color := l.ColorOverride
				if color != nil && !timeline.IsHexColor(*color) {
					color = nil
				}
				if _, err := a.svc.LinkEvent(ctx, newTimeline.ID, eventID, timeline.LinkEventInput{
					Label: l.Label, ColorOverride: color,
				}); err != nil {
					slog.Warn("import: link timeline event failed", slog.String("name", tl.Name), slog.Any("error", err))
					report.Fail("timelines", "timeline event link", tl.Name, apperror.SafeMessage(err))
					continue
				}
				override, rules := l.VisibilityOverride, l.VisibilityRules
				if hidden, kept, demoted := importPlayerRules(ctx, a.users, "", rules); demoted {
					override, rules = &hidden, nil
					report.Fail("timelines", "timeline event link", tl.Name, importedHiddenReason)
				} else {
					rules = kept
				}
				if override != nil || rules != nil {
					if err := a.svc.UpdateEventLinkVisibility(ctx, newTimeline.ID, eventID, timeline.UpdateEventVisibilityInput{
						// A restore states the whole link, so a nil pointer means "none", not "absent".
						VisibilityOverride: patch.FromPtr(override), VisibilityRules: patch.FromPtr(rules),
					}); err != nil {
						slog.Warn("import: timeline link visibility failed", slog.String("name", tl.Name), slog.Any("error", err))
						report.Fail("timelines", "timeline event link", tl.Name, apperror.SafeMessage(err))
					}
				}
			}
		} else if len(tl.CalendarEventLinks) > 0 {
			report.FailN("timelines", "timeline event link", tl.Name, "its calendar was not restored", len(tl.CalendarEventLinks))
		}

		// Create entity groups (swim lanes).
		for _, eg := range tl.EntityGroups {
			newGroup, err := a.svc.CreateEntityGroup(ctx, newTimeline.ID, timeline.CreateEntityGroupInput{
				Name:  eg.Name,
				Color: eg.Color,
			})
			if err != nil {
				slog.Warn("import: create entity group failed", slog.String("name", eg.Name), slog.Any("error", err))
				report.Fail("timelines", "timeline entity group", eg.Name, apperror.SafeMessage(err))
				continue
			}
			for _, memberSlug := range eg.Members {
				if entityID, ok := idMap.EntitySlugToID[memberSlug]; ok {
					_ = a.svc.AddGroupMember(ctx, newTimeline.ID, newGroup.ID, entityID)
				}
			}
		}
	}
	return nil
}

// importTimelineCalendar picks the calendar a restored timeline draws on:
// none for a timeline that had none, the restored copy of the one it named
// (none if that calendar was not restored, rather than some other calendar),
// and the default calendar for a file from before timelines recorded theirs.
func importTimelineCalendar(tl campaigns.ExportTimeline, idMap *campaigns.IDMap) *string {
	if tl.NoCalendar {
		return nil
	}
	if tl.CalendarRef != nil {
		if id, ok := idMap.CalendarIDs[*tl.CalendarRef]; ok {
			return &id
		}
		return nil
	}
	if idMap.CalendarID != "" {
		id := idMap.CalendarID
		return &id
	}
	return nil
}

// mapImportAdapter implements campaigns.MapImporter.
type mapImportAdapter struct {
	mapSvc     maps.MapService
	drawingSvc maps.DrawingService
	hexSvc     maps.HexService
	users      importUserLookup
}

// ImportMapFrame sets the imported campaign's map frame.
func (a *mapImportAdapter) ImportMapFrame(ctx context.Context, campaignID, frame string) error {
	return a.mapSvc.SetCampaignFrame(ctx, campaignID, frame)
}

// restoreMapLook puts back a map's colour and display settings, which a new
// map does not take at creation.
func (a *mapImportAdapter) restoreMapLook(ctx context.Context, mapID string, m campaigns.ExportMap) error {
	if m.BackgroundColor == nil && len(m.Display) == 0 {
		return nil
	}
	in := maps.UpdateMapInput{Name: m.Name, BackgroundColor: m.BackgroundColor}
	if len(m.Display) > 0 {
		in.DisplaySettings = patch.Of(m.Display)
	}
	return a.mapSvc.UpdateMap(ctx, mapID, in)
}

// restoreHexLayer writes an exported hex layer onto the new map. drawingIDs
// maps exported drawing refs to their copies.
func (a *mapImportAdapter) restoreHexLayer(ctx context.Context, userID, mapID, mapName string, h *campaigns.ExportHexLayer,
	drawingIDs map[string]string, idMap *campaigns.IDMap, report *campaigns.ImportReport) {
	if h == nil || a.hexSvc == nil {
		return
	}
	b := maps.HexBackup{Layer: maps.HexLayer{
		AnchorDrawingID: h.AnchorRef, FogEnabled: h.FogEnabled,
		PartyCol: h.PartyCol, PartyRow: h.PartyRow,
		MilesPerHex: h.MilesPerHex, MilesPerDay: h.MilesPerDay,
	}}
	if h.AnchorRef != nil {
		if id, ok := drawingIDs[*h.AnchorRef]; ok {
			b.Layer.AnchorDrawingID = &id
		} else {
			report.Fail("maps", "hex map", mapName, "the picture its hexes cover was not imported, so players cannot see them")
		}
	}
	if h.StormRegionID != nil {
		if id, ok := idMap.EntityIDs[*h.StormRegionID]; ok {
			b.Layer.StormRegionID = &id
		}
	}
	for _, c := range h.Cells {
		b.Cells = append(b.Cells, maps.HexCell{
			Col: c.Col, Row: c.Row, Terrain: c.Terrain, Piece: c.Piece,
			Road: c.Road, River: c.River, Trail: c.Trail,
			Name: c.Name, Notes: c.Notes, Explored: c.Explored,
		})
	}
	refused, err := a.hexSvc.RestoreLayer(ctx, idMap.CampaignID, mapID, userID, b)
	if err != nil {
		slog.Warn("import: restore hex map failed", slog.String("name", mapName), slog.Any("error", err))
		report.Fail("maps", "hex map", mapName, apperror.SafeMessage(err))
	}
	report.FailN("maps", "hex", mapName, "was not a hex this site accepts", refused)
}

// importUserLookup finds a user of this site, so a pin's per-player rules are
// restored only when they name real players.
type importUserLookup interface {
	GetUser(ctx context.Context, userID string) (*auth.User, error)
}

// importPinVisibility restores a pin's per-player rules when every user they
// name exists on this site. A rule naming anyone else (an export from another
// site) can't be honoured: dropping a deny entry would show the pin to the
// very player it was hidden from, so the pin becomes Director-only instead.
// demoted reports that fallback.
func (a *mapImportAdapter) importPinVisibility(ctx context.Context, visibility string, rules *string) (vis string, kept *string, demoted bool) {
	return importPlayerRules(ctx, a.users, visibility, rules)
}

// importedHiddenReason is what the import report says of something restored
// Director-only because its per-player rules could not be.
const importedHiddenReason = "hidden from players: its rules name someone who is not on this site"

// importPlayerRules is importPinVisibility's rule for anything with a
// per-player allow/deny list; pins, timelines and their events store the same
// shape.
func importPlayerRules(ctx context.Context, users importUserLookup, visibility string, rules *string) (vis string, kept *string, demoted bool) {
	if rules == nil || strings.TrimSpace(*rules) == "" {
		return visibility, nil, false
	}
	parsed := maps.ParseVisibilityRules(rules)
	if parsed == nil {
		return "dm_only", nil, true
	}
	if len(parsed.AllowedUsers) == 0 && len(parsed.DeniedUsers) == 0 {
		return visibility, nil, false
	}
	if users == nil {
		return "dm_only", nil, true
	}
	for _, id := range append(append([]string{}, parsed.AllowedUsers...), parsed.DeniedUsers...) {
		if u, err := users.GetUser(ctx, id); err != nil || u == nil {
			return "dm_only", nil, true
		}
	}
	return visibility, rules, false
}

// importTokenImage keeps a token picture that names no media file (an
// inline data: image, a bundled icon) as it is, and one that names a media
// file only when this import restored that file; ok is false when a media
// picture was dropped.
func importTokenImage(idMap *campaigns.IDMap, path *string) (*string, bool) {
	if path == nil || *path == "" {
		return path, true
	}
	if uuid.Validate(mediaIDFromPath(*path)) != nil {
		return path, true
	}
	if _, ok := restoredMediaID(idMap, *path); ok {
		return path, true
	}
	return nil, false
}

// ImportMaps creates maps from import data. A map background or token
// picture is kept only when it names a file this import restored.
func (a *mapImportAdapter) ImportMaps(ctx context.Context, campaignID, userID string, data []campaigns.ExportMap, idMap *campaigns.IDMap, report *campaigns.ImportReport) error {
	missingPictures := 0
	defer func() {
		report.FailN("maps", "map picture", "",
			"its picture file was not in the upload; import the ZIP export to keep pictures", missingPictures)
	}()
	// A marker may open a map that comes later in the file, so links are set
	// once every map exists: refs maps each exported map to its copy.
	refs := make(map[string]string, len(data))
	type pendingLink struct{ markerID, mapRef, name string }
	var links []pendingLink
	for _, m := range data {
		var imageID *string
		if m.ImageID != nil && *m.ImageID != "" {
			if id, ok := restoredMediaID(idMap, *m.ImageID); ok {
				imageID = &id
			} else {
				missingPictures++
			}
		}
		newMap, err := a.mapSvc.CreateMap(ctx, maps.CreateMapInput{
			CampaignID:  campaignID,
			Name:        m.Name,
			Description: m.Description,
			ImageID:     imageID,
			ImageWidth:  m.ImageWidth,
			ImageHeight: m.ImageHeight,
			SortOrder:   m.SortOrder,
		})
		if err != nil {
			slog.Warn("import: create map failed", slog.String("name", m.Name), slog.Any("error", err))
			report.Fail("maps", "map", m.Name, apperror.SafeMessage(err))
			continue
		}
		if m.Ref != "" {
			refs[m.Ref] = newMap.ID
			idMap.MapIDs[m.Ref] = newMap.ID
		}

		if err := a.restoreMapLook(ctx, newMap.ID, m); err != nil {
			slog.Warn("import: map settings failed", slog.String("name", m.Name), slog.Any("error", err))
			report.Fail("maps", "map settings", m.Name, apperror.SafeMessage(err))
		}

		// Create layers first (needed for drawing/token references).
		layerNameToID := make(map[string]string)
		layerRefToID := make(map[string]string)
		for _, l := range m.Layers {
			newLayer, err := a.drawingSvc.CreateLayer(ctx, maps.CreateLayerInput{
				MapID: newMap.ID, Name: l.Name, LayerType: l.LayerType,
				SortOrder: l.SortOrder, IsVisible: l.Visible,
				Opacity: l.Opacity, IsLocked: l.Locked,
			})
			if err != nil {
				slog.Warn("import: create layer failed", slog.String("name", l.Name), slog.Any("error", err))
				report.Fail("maps", "map layer", l.Name, apperror.SafeMessage(err))
				continue
			}
			layerNameToID[l.Name] = newLayer.ID
			if l.Ref != "" {
				layerRefToID[l.Ref] = newLayer.ID
			}
		}

		// Markers.
		for _, mk := range m.Markers {
			var entityID *string
			if mk.EntitySlug != nil {
				if id, ok := idMap.EntitySlugToID[*mk.EntitySlug]; ok {
					entityID = &id
				}
			}
			vis, rules, demoted := a.importPinVisibility(ctx, mk.Visibility, mk.VisibilityRules)
			created, err := a.mapSvc.CreateMarker(ctx, maps.CreateMarkerInput{
				MapID: newMap.ID, Name: mk.Name, Description: mk.Description,
				X: mk.X, Y: mk.Y, Icon: mk.Icon, Color: mk.Color,
				EntityID: entityID, Visibility: vis, VisibilityRules: rules, CreatedBy: userID,
				PinCategory: mk.PinCategory,
			})
			if err != nil {
				slog.Warn("import: create marker failed", slog.String("name", mk.Name), slog.Any("error", err))
				report.Fail("maps", "map marker", mk.Name, apperror.SafeMessage(err))
				continue
			}
			if demoted {
				report.Fail("maps", "map pin", mk.Name, "its player rules name players not on this site, so it is Director-only")
			}
			if mk.LinkedMapRef != nil && *mk.LinkedMapRef != "" {
				links = append(links, pendingLink{markerID: created.ID, mapRef: *mk.LinkedMapRef, name: mk.Name})
			}
		}

		// Drawings.
		drawingIDs := make(map[string]string)
		for _, d := range m.Drawings {
			var layerID *string
			if d.LayerName != nil {
				if id, ok := layerNameToID[*d.LayerName]; ok {
					layerID = &id
				}
			}
			if id, ok := layerRefToID[d.LayerRef]; ok {
				layerID = &id
			}
			var imageID *string
			if d.ImageID != nil && *d.ImageID != "" {
				id, ok := restoredMediaID(idMap, *d.ImageID)
				if !ok {
					missingPictures++
					continue
				}
				imageID = &id
			}
			vis, rules, demoted := a.importPinVisibility(ctx, d.Visibility, d.VisibilityRules)
			created, err := a.drawingSvc.CreateDrawing(ctx, maps.CreateDrawingInput{
				VisibilityRules: rules,
				ImageID:         imageID, Crop: d.Crop, SortOrder: d.SortOrder,
				MapID: newMap.ID, LayerID: layerID, DrawingType: d.DrawingType,
				Points: d.Points, StrokeColor: d.StrokeColor,
				StrokeWidth: d.StrokeWidth, FillColor: d.FillColor,
				FillAlpha: d.FillAlpha, TextContent: d.TextContent,
				FontSize: d.FontSize, Rotation: d.Rotation,
				Visibility: vis, CreatedBy: userID,
				// An import runs as the campaign's owner and writes into a map it
				// just created, so the draw gate (which defaults to scribes) is met.
				CallerRole: permissions.RoleOwner,
				CallerIsDM: true,
				Imported:   true,
			})
			if err != nil {
				slog.Warn("import: create drawing failed", slog.Any("error", err))
				report.Fail("maps", "map drawing", m.Name, apperror.SafeMessage(err))
				continue
			}
			if demoted {
				report.Fail("maps", "map drawing", m.Name, "its player rules name players not on this site, so it is Director-only")
			}
			if d.Ref != "" {
				drawingIDs[d.Ref] = created.ID
			}
		}
		a.restoreHexLayer(ctx, userID, newMap.ID, m.Name, m.Hex, drawingIDs, idMap, report)

		// Tokens.
		for _, t := range m.Tokens {
			var entityID *string
			if t.EntitySlug != nil {
				if id, ok := idMap.EntitySlugToID[*t.EntitySlug]; ok {
					entityID = &id
				}
			}
			var layerID *string
			if t.LayerName != nil {
				if id, ok := layerNameToID[*t.LayerName]; ok {
					layerID = &id
				}
			}
			imagePath, ok := importTokenImage(idMap, t.ImagePath)
			if !ok {
				missingPictures++
			}
			_, err := a.drawingSvc.CreateToken(ctx, maps.CreateTokenInput{
				MapID: newMap.ID, LayerID: layerID, EntityID: entityID,
				Name: t.Name, ImagePath: imagePath,
				X: t.X, Y: t.Y, Width: t.Width, Height: t.Height,
				Rotation: t.Rotation, Scale: t.Scale,
				IsHidden: t.IsHidden, IsLocked: t.IsLocked,
				Bar1Value: t.Bar1Value, Bar1Max: t.Bar1Max,
				Bar2Value: t.Bar2Value, Bar2Max: t.Bar2Max,
				AuraRadius: t.AuraRadius, AuraColor: t.AuraColor,
				LightRadius: t.LightRadius, LightDimRadius: t.LightDimRadius,
				LightColor: t.LightColor, VisionEnabled: t.VisionEnabled,
				VisionRange: t.VisionRange, Elevation: t.Elevation,
				StatusEffects: t.StatusEffects,
				Flags:         t.Flags,
				CreatedBy:     userID,
			})
			if err != nil {
				slog.Warn("import: create token failed", slog.String("name", t.Name), slog.Any("error", err))
				report.Fail("maps", "map token", t.Name, apperror.SafeMessage(err))
			}
		}

		// Fog regions.
		for _, f := range m.FogRegions {
			_, err := a.drawingSvc.CreateFog(ctx, maps.CreateFogInput{
				MapID: newMap.ID, Points: f.Points, IsExplored: f.IsExplored,
			})
			if err != nil {
				slog.Warn("import: create fog region failed", slog.Any("error", err))
				report.Fail("maps", "map fog region", m.Name, apperror.SafeMessage(err))
			}
		}
	}
	for _, l := range links {
		to, ok := refs[l.mapRef]
		if !ok {
			report.Fail("maps", "map marker link", l.name, "the map it opened was not imported")
			continue
		}
		if err := a.mapSvc.UpdateMarker(ctx, l.markerID, maps.UpdateMarkerInput{LinkedMapID: patch.Of(to)}, true); err != nil {
			slog.Warn("import: link marker failed", slog.String("name", l.name), slog.Any("error", err))
			report.Fail("maps", "map marker link", l.name, apperror.SafeMessage(err))
		}
	}
	return nil
}

// --- Note Import Adapter ---

// noteImportAdapter implements campaigns.NoteImporter.
type noteImportAdapter struct {
	svc notes.NoteService
}

// ImportNotes recreates the campaign's shared notes, owned by the importing
// user. Runs in two passes: create every note flat, then re-parent the ones
// that were filed in a folder. Two passes rather than one because a folder
// may appear after its children in the export, and a single pass would have
// to drop those children.
//
// Entry / EntryHTML / Pinned are applied through Update rather than Create
// because CreateNoteRequest carries neither, and because Update runs the
// imported HTML through the sanitizer on the way in — an imported export is
// untrusted input.
func (a *noteImportAdapter) ImportNotes(ctx context.Context, campaignID, userID string, data []campaigns.ExportNote, idMap *campaigns.IDMap, report *campaigns.ImportReport) error {
	newIDs := make([]string, len(data))
	// The importer owns every note it creates here, so its own role never
	// widens what it can see; a plain-member viewer is enough to re-file its
	// own notes into its own folders.
	importer := permissions.RequestViewer(permissions.RolePlayer, userID)

	for i, n := range data {
		var entityID *string
		if n.EntitySlug != nil {
			if id, ok := idMap.EntitySlugToID[*n.EntitySlug]; ok {
				eid := id
				entityID = &eid
			} else {
				slog.Warn("import: note entity not found; importing note campaign-wide",
					slog.String("entity_slug", *n.EntitySlug), slog.String("note", n.Title))
				report.Fail("notes", "note entity link", n.Title, "the linked entity is not in the file")
			}
		}

		var blocks []notes.Block
		if len(n.Content) > 0 {
			if err := json.Unmarshal(n.Content, &blocks); err != nil {
				slog.Warn("import: note content unreadable; importing note without blocks",
					slog.String("note", n.Title), slog.Any("error", err))
				report.Fail("notes", "note checklist", n.Title, "block content was not readable")
				blocks = nil
			}
		}

		created, err := a.svc.Create(ctx, campaignID, importer, notes.CreateNoteRequest{
			EntityID: entityID,
			IsFolder: n.IsFolder,
			Title:    n.Title,
			Content:  blocks,
			Color:    n.Color,
			IsShared: true, // Only shared notes are exported; keep them shared.
		})
		if err != nil {
			slog.Warn("import: create note failed", slog.String("note", n.Title), slog.Any("error", err))
			report.Fail("notes", "note", n.Title, apperror.SafeMessage(err))
			continue
		}
		newIDs[i] = created.ID

		if n.Entry != nil || n.EntryHTML != nil || n.Pinned {
			pinned := n.Pinned
			if _, err := a.svc.Update(ctx, created.ID, importer, notes.UpdateNoteRequest{
				Entry:     n.Entry,
				EntryHTML: n.EntryHTML,
				Pinned:    &pinned,
			}); err != nil {
				slog.Warn("import: note body not applied", slog.String("note", n.Title), slog.Any("error", err))
				report.Fail("notes", "note body", n.Title, apperror.SafeMessage(err))
			}
		}
	}

	// Second pass: re-parent notes whose folder now exists.
	for i, n := range data {
		if n.ParentIndex == nil || newIDs[i] == "" {
			continue
		}
		pi := *n.ParentIndex
		if pi < 0 || pi >= len(newIDs) || newIDs[pi] == "" {
			slog.Warn("import: note parent folder missing; note left at top level",
				slog.String("note", n.Title))
			report.Fail("notes", "note folder link", n.Title, "its folder is not in the file")
			continue
		}
		parentID := newIDs[pi]
		if _, err := a.svc.Update(ctx, newIDs[i], importer, notes.UpdateNoteRequest{
			ParentID: &parentID,
		}); err != nil {
			slog.Warn("import: note re-parent failed", slog.String("note", n.Title), slog.Any("error", err))
			report.Fail("notes", "note folder link", n.Title, apperror.SafeMessage(err))
		}
	}

	return nil
}

// addonImportAdapter implements campaigns.AddonImporter.
type addonImportAdapter struct {
	svc addons.AddonService
}

// ImportAddons enables addons from import data.
func (a *addonImportAdapter) ImportAddons(ctx context.Context, campaignID, userID string, data []campaigns.ExportAddon, report *campaigns.ImportReport) error {
	for _, ad := range data {
		// Look up addon by slug.
		addon, err := a.svc.GetBySlug(ctx, ad.Slug)
		if err != nil {
			slog.Warn("import: addon not found", slog.String("slug", ad.Slug))
			report.Fail("addons", "addon", ad.Slug, "not installed on this instance")
			continue
		}

		if err := a.svc.EnableForCampaign(ctx, campaignID, addon.ID, userID); err != nil {
			slog.Warn("import: enable addon failed", slog.String("slug", ad.Slug), slog.Any("error", err))
			report.Fail("addons", "addon", ad.Slug, apperror.SafeMessage(err))
			continue
		}

		// Apply config if present.
		if len(ad.Config) > 0 {
			var config map[string]any
			if err := json.Unmarshal(ad.Config, &config); err == nil {
				_ = a.svc.UpdateCampaignConfig(ctx, campaignID, addon.ID, config)
			}
		}
	}
	return nil
}

// --- Group Export/Import Adapters ---

// groupExportAdapter implements campaigns.GroupExporter.
type groupExportAdapter struct {
	svc campaigns.GroupService
}

// ExportGroups gathers campaign groups with their member user IDs.
func (a *groupExportAdapter) ExportGroups(ctx context.Context, campaignID string) ([]campaigns.ExportGroup, error) {
	groups, err := a.svc.ListGroups(ctx, campaignID)
	if err != nil {
		return nil, err
	}

	var result []campaigns.ExportGroup
	for _, g := range groups {
		eg := campaigns.ExportGroup{
			Name:        g.Name,
			Description: g.Description,
		}

		members, err := a.svc.ListGroupMembers(ctx, g.ID)
		if err != nil && !isNotFound(err) {
			return nil, fmt.Errorf("export members of group %q: %w", g.Name, err)
		}
		if err == nil {
			for _, m := range members {
				eg.MemberIDs = append(eg.MemberIDs, m.UserID)
			}
		}

		result = append(result, eg)
	}

	return result, nil
}

// groupImportAdapter implements campaigns.GroupImporter.
type groupImportAdapter struct {
	svc campaigns.GroupService
}

// ImportGroups creates campaign groups from import data.
// Member user IDs that don't exist on the target instance are skipped.
func (a *groupImportAdapter) ImportGroups(ctx context.Context, campaignID string, data []campaigns.ExportGroup, report *campaigns.ImportReport) error {
	for _, g := range data {
		newGroup, err := a.svc.CreateGroup(ctx, campaignID, g.Name, g.Description)
		if err != nil {
			slog.Warn("import: create group failed", slog.String("name", g.Name), slog.Any("error", err))
			report.Fail("groups", "group", g.Name, apperror.SafeMessage(err))
			continue
		}

		for _, userID := range g.MemberIDs {
			if err := a.svc.AddGroupMember(ctx, newGroup.ID, userID); err != nil {
				slog.Warn("import: add group member skipped (not a member of the campaign)",
					slog.String("group", g.Name), slog.String("user_id", userID))
				report.Fail("groups", "group member", userID, "not a member of this campaign")
			}
		}
	}
	return nil
}

// --- Post Export/Import Adapters ---

// postExportAdapter implements campaigns.PostExporter.
type postExportAdapter struct {
	postSvc   posts.PostService
	entitySvc entities.EntityService
}

// ExportPosts gathers all entity posts for a campaign. Iterates all entities
// and collects their posts.
func (a *postExportAdapter) ExportPosts(ctx context.Context, campaignID string, entitySlugLookup func(string) string) ([]campaigns.ExportPost, error) {
	// Paginate through all entities to collect their IDs.
	const ownerRole = 3
	var result []campaigns.ExportPost
	page := 1

	for {
		ents, _, err := a.entitySvc.List(ctx, campaignID, 0, ownerRole, "", entities.ListOptions{
			Page:    page,
			PerPage: 100,
		})
		if err != nil {
			return nil, err
		}
		if len(ents) == 0 {
			break
		}

		for _, e := range ents {
			entityPosts, err := a.postSvc.ListByEntity(ctx, e.CampaignID, e.ID, true)
			if err != nil {
				if !isNotFound(err) {
					return nil, fmt.Errorf("export posts of page %q: %w", e.Name, err)
				}
				continue
			}

			slug := entitySlugLookup(e.ID)
			if slug == "" {
				continue
			}

			for _, p := range entityPosts {
				result = append(result, campaigns.ExportPost{
					EntitySlug: slug,
					Name:       p.Name,
					Entry:      p.Entry,
					EntryHTML:  p.EntryHTML,
					IsPrivate:  p.IsPrivate,
					SortOrder:  p.SortOrder,
				})
			}
		}

		page++
	}

	return result, nil
}

// postImportAdapter implements campaigns.PostImporter.
type postImportAdapter struct {
	svc posts.PostService
}

// ImportPosts creates entity posts from import data, resolving entity slugs
// to new IDs via the IDMap.
func (a *postImportAdapter) ImportPosts(ctx context.Context, campaignID, userID string, data []campaigns.ExportPost, idMap *campaigns.IDMap, report *campaigns.ImportReport) error {
	for _, p := range data {
		entityID, ok := idMap.EntitySlugToID[p.EntitySlug]
		if !ok {
			slog.Warn("import: post entity not found", slog.String("entity_slug", p.EntitySlug), slog.String("post", p.Name))
			report.Fail("posts", "post", p.Name, "its entity is not in the file")
			continue
		}

		_, err := a.svc.Create(ctx, campaignID, entityID, userID, p.Name, posts.CreatePostRequest{
			Entry:     p.Entry,
			EntryHTML: p.EntryHTML,
			IsPrivate: p.IsPrivate,
		})
		if err != nil {
			slog.Warn("import: create post failed", slog.String("post", p.Name), slog.Any("error", err))
			report.Fail("posts", "post", p.Name, apperror.SafeMessage(err))
		}
	}
	return nil
}

// ptrString dereferences a *string or returns empty string.
func ptrString(s *string) string {
	if s != nil {
		return *s
	}
	return ""
}

// aiExportCalendarListerAdapter implements aiexport.CalendarLister.
// A declared SYSTEM caller (ADR-049): the AI export is a Director-only tool
// (ai_workspace's own route gating enforces this) that needs the FULL
// picture — dm_only events, not-yet-announced ones, hidden moons — so the
// renderer's own Safe-mode filter (aiexport/renderer.go's
// RenderCalendarEvents) can apply its own honest rules rather than trusting
// a per-viewer calendar read to already agree with what "Safe" means.
type aiExportCalendarListerAdapter struct {
	svc calendar.CalendarService
}

// GetCalendar returns the campaign's default calendar, unfiltered. Same
// "no calendar yet" -> nil,nil degrade aiexport's service.go already expects
// (a disabled addon or a campaign with no calendar just skips the section).
func (a *aiExportCalendarListerAdapter) GetCalendar(ctx context.Context, campaignID string) (*calendar.Calendar, error) {
	const ownerRole = 3
	cal, err := a.svc.GetDefaultCalendarForViewer(ctx, campaignID, permissions.SystemViewer(ownerRole))
	if err != nil {
		if isNotFound(err) {
			return nil, nil //nolint:nilerr // no calendar yet — a normal state, not a failure
		}
		return nil, err
	}
	return cal, nil
}

// ListAllEventsForCalendar returns every event on calendarID, unfiltered —
// see the type doc comment for why this bypass is safe here specifically.
func (a *aiExportCalendarListerAdapter) ListAllEventsForCalendar(ctx context.Context, campaignID, calendarID string) ([]calendar.Event, error) {
	const ownerRole = 3
	return a.svc.ListAllEventsForCalendar(ctx, calendarID, campaignID, permissions.SystemViewer(ownerRole))
}

// pageLayoutsJSON is a category's named layouts for the file; nil when it has
// none, so the key stays out.
func pageLayoutsJSON(p entities.PageLayouts) json.RawMessage {
	if p.Empty() {
		return nil
	}
	b, err := json.Marshal(p)
	if err != nil {
		return nil
	}
	return b
}

// restoreCategoryLayouts puts a category's named layouts back, checked like a
// Customize Save. A file from before named layouts has none to restore.
func (a *entityImportAdapter) restoreCategoryLayouts(ctx context.Context, campaignID string, typeID int, et campaigns.ExportEntityType, report *campaigns.ImportReport) {
	if len(et.PageLayouts) == 0 {
		return
	}
	saver, ok := a.entitySvc.(categoryLayoutSaver)
	if a.layouts == nil || !ok {
		report.Fail("entities", "category layouts", et.Name, "this server keeps one layout per category, so the others were left out")
		return
	}
	var p entities.PageLayouts
	if err := json.Unmarshal(et.PageLayouts, &p); err != nil {
		report.Fail("entities", "category layouts", et.Name, "the file's layouts for this category could not be read")
		return
	}
	if err := saver.SaveCategoryPageLayouts(ctx, campaignID, typeID, p); err != nil {
		slog.Warn("import: restore category layouts failed", slog.String("type", et.Slug), slog.Any("error", err))
		report.Fail("entities", "category layouts", et.Name, apperror.SafeMessage(err))
	}
}

// restorePageLayout puts back the layout a page chose.
func (a *entityImportAdapter) restorePageLayout(ctx context.Context, e *entities.Entity, key, name string, report *campaigns.ImportReport) {
	if key == "" || a.layouts == nil {
		return
	}
	et, err := a.entitySvc.GetEntityTypeByID(ctx, e.EntityTypeID)
	if err == nil {
		err = a.layouts.RestorePageKey(ctx, e, et, key)
	}
	if err != nil {
		slog.Warn("import: restore page layout failed", slog.String("entity", name), slog.Any("error", err))
		report.Fail("entities", "page layout", name, apperror.SafeMessage(err))
	}
}
