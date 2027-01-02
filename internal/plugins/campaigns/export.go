// Package campaigns — export.go defines the JSON structure for campaign exports.
// A campaign export is a self-contained JSON document that captures all
// campaign data: metadata, entity types, entities, tags, relations, calendar,
// timelines, sessions, maps, notes, and addon configuration.
//
// Media files are not embedded in the JSON itself; the export includes a
// media manifest with file metadata, and ?include_media=1 bundles the actual
// bytes alongside it in a zip (see export_handler.go).
package campaigns

import (
	"encoding/json"
	"time"
)

// ExportFormat is the format identifier for Chronicle campaign exports.
const ExportFormat = "chronicle-campaign-v1"

// ExportVersion is the current schema version.
const ExportVersion = 1

// CampaignExport is the top-level JSON envelope for a campaign export.
type CampaignExport struct {
	Format  string `json:"format"`  // "chronicle-campaign-v1"
	Version int    `json:"version"` // schema version

	Campaign    ExportCampaignMeta  `json:"campaign"`
	EntityTypes []ExportEntityType  `json:"entity_types"`
	Entities    []ExportEntity      `json:"entities"`
	Tags        []ExportTag         `json:"tags"`
	EntityTags  []ExportEntityTag   `json:"entity_tags"`
	Relations   []ExportRelation    `json:"relations"`
	Groups      []ExportGroup       `json:"groups,omitempty"`
	Posts       []ExportPost        `json:"posts,omitempty"`
	Calendar    *ExportCalendarData `json:"calendar,omitempty"`
	Timelines   []ExportTimeline    `json:"timelines,omitempty"`
	Sessions    []ExportSession     `json:"sessions,omitempty"`
	Maps        []ExportMap         `json:"maps,omitempty"`
	// MapFrame is the campaign's chosen frame around its maps.
	MapFrame string            `json:"map_frame,omitempty"`
	Notes    []ExportNote      `json:"notes,omitempty"`
	Addons   []ExportAddon     `json:"addons,omitempty"`
	Media    []ExportMediaFile `json:"media,omitempty"`
	// RollTables is the campaign's rolling-tables document, kept as the
	// plugin's own JSON so restoring it runs the plugin's validation.
	RollTables json.RawMessage `json:"roll_tables,omitempty"`

	// WorldTurn is the factions with their planned moves and the news posted,
	// kept as the worldturn plugin wrote it. Only the owner can export.
	WorldTurn json.RawMessage `json:"world_turn,omitempty"`

	// Mysteries is what the party must work out with the ways in, kept as the
	// mysteries plugin wrote it. Only the owner can export.
	Mysteries json.RawMessage `json:"mysteries,omitempty"`

	// HeroThreads is what each hero still wants, owes or fears, kept as the
	// herothreads plugin wrote it. Only the owner can export.
	HeroThreads json.RawMessage `json:"hero_threads,omitempty"`
	Quests      []ExportQuest   `json:"quests,omitempty"`
	Recipes     []ExportRecipe  `json:"recipes,omitempty"`
	// FieldRules are the homebrew rules a category's worked-out fields follow,
	// and LocalWords what a place or an era calls a word.
	FieldRules []ExportFieldRule `json:"field_rules,omitempty"`
	LocalWords []ExportLocalWord `json:"local_words,omitempty"`

	// Warnings say what this copy could not include, such as a picture file
	// missing on the server. An import shows them.
	Warnings []string `json:"warnings,omitempty"`

	// ExportedAt records when this export was generated.
	ExportedAt time.Time `json:"exported_at"`
}

// ExportFieldRule is one homebrew rule in the fieldrules plugin's own JSON.
// Categories name rules by OriginalID.
type ExportFieldRule struct {
	OriginalID int             `json:"original_id"`
	Name       string          `json:"name"`
	Rule       json.RawMessage `json:"rule"`
}

// ExportLocalWord is what one place (a page) or one era calls a word. The era
// goes by name, since an era has no id outside its campaign.
type ExportLocalWord struct {
	Word    string `json:"word"`
	Local   string `json:"local"`
	PlaceID string `json:"place_id,omitempty"`
	Era     string `json:"era,omitempty"`
	DmOnly  bool   `json:"dm_only,omitempty"`
}

// --- Campaign Metadata ---

// ExportCampaignMeta holds the campaign-level configuration.
type ExportCampaignMeta struct {
	Name            string          `json:"name"`
	Description     *string         `json:"description,omitempty"`
	IsPublic        bool            `json:"is_public"`
	Settings        json.RawMessage `json:"settings,omitempty"`
	SidebarConfig   json.RawMessage `json:"sidebar_config,omitempty"`
	DashboardLayout json.RawMessage `json:"dashboard_layout,omitempty"`
}

// --- Entity Types ---

// ExportEntityType captures an entity type template with fields and layout.
type ExportEntityType struct {
	// OriginalID is the entity type's original ID, used to remap entity references.
	OriginalID      int             `json:"original_id"`
	Slug            string          `json:"slug"`
	Name            string          `json:"name"`
	NamePlural      string          `json:"name_plural"`
	Icon            string          `json:"icon"`
	Color           string          `json:"color"`
	Description     *string         `json:"description,omitempty"`
	PinnedEntityIDs []string        `json:"pinned_entity_ids,omitempty"`
	DashboardLayout *string         `json:"dashboard_layout,omitempty"`
	Fields          json.RawMessage `json:"fields"`
	Layout          json.RawMessage `json:"layout"`
	SortOrder       int             `json:"sort_order"`
	IsDefault       bool            `json:"is_default"`
	// Enabled is a pointer so a file without the key leaves the type on
	// rather than switching it off.
	Enabled *bool `json:"enabled"`
	// PresetCategory, ParentTypeSlug and Claimable are additive. They are
	// what makes a type the campaign's Player Character category (and a
	// sub-category of its parent); without them a restored PC type comes
	// back as an ordinary top-level category nobody can claim from.
	PresetCategory *string `json:"preset_category,omitempty"`
	ParentTypeSlug *string `json:"parent_type_slug,omitempty"`
	Claimable      *bool   `json:"claimable,omitempty"`
	// NewPagesHidden is the owner's choice of how new pages start; nil keeps
	// the built-in default.
	NewPagesHidden *bool `json:"new_pages_hidden,omitempty"`
	// PageLayouts is the category's named layouts besides Layout (additive).
	PageLayouts json.RawMessage `json:"page_layouts,omitempty"`
	// FieldSwitch is the owner's answer to a game system's offer of its own
	// fields for this category (additive). Absent means never answered, so
	// a restore shows the offer again.
	FieldSwitch *ExportFieldSwitch `json:"field_switch,omitempty"`
}

// ExportFieldSwitch is a category's answer to a game system's field switch.
type ExportFieldSwitch struct {
	// State is "switched", "dismissed" ("Not now") or "back" (switched,
	// then switched back).
	State      string `json:"state"`
	SystemID   string `json:"system_id"`
	PresetSlug string `json:"preset_slug"`
	// OldFields is the field list from before the switch, which switching
	// back restores; absent when the category began with the system's
	// fields and has nothing to go back to.
	OldFields         json.RawMessage `json:"old_fields,omitempty"`
	OldPresetCategory *string         `json:"old_preset_category,omitempty"`
}

// --- Entities ---

// UnmarshalJSON reads a page that does not say whether it is hidden as hidden,
// so a file from an older or another tool never opens one by leaving it out.
func (e *ExportEntity) UnmarshalJSON(b []byte) error {
	type plain ExportEntity
	in := struct {
		*plain
		IsPrivate *bool `json:"is_private"`
	}{plain: (*plain)(e)}
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	e.IsPrivate = in.IsPrivate == nil || *in.IsPrivate
	return nil
}

// ExportEntity captures a single entity with all its data.
type ExportEntity struct {
	OriginalID     string  `json:"original_id"`
	EntityTypeSlug string  `json:"entity_type_slug"`
	Name           string  `json:"name"`
	Slug           string  `json:"slug"`
	Entry          *string `json:"entry,omitempty"`
	EntryHTML      *string `json:"entry_html,omitempty"`
	ImagePath      *string `json:"image_path,omitempty"`
	CoverImagePath *string `json:"cover_image_path,omitempty"`
	ParentSlug     *string `json:"parent_slug,omitempty"`
	// AlsoListedUnder holds the slugs of the other pages this page is listed
	// under in the page tree (additive; older files simply lack it).
	AlsoListedUnder []string `json:"also_listed_under,omitempty"`
	TypeLabel       *string  `json:"type_label,omitempty"`
	IsPrivate       bool     `json:"is_private"`
	IsTemplate      bool     `json:"is_template"`
	// ShopGood is additive; a file without it is read as an ordinary page.
	ShopGood bool `json:"shop_good,omitempty"`
	// OtherNames are the page's aliases, which links and search also match.
	OtherNames []string `json:"other_names,omitempty"`
	// Playable marks a ready-made hero a player may still claim. Who plays a
	// claimed one is not carried.
	Playable       bool                     `json:"playable,omitempty"`
	Visibility     string                   `json:"visibility,omitempty"`
	Permissions    []ExportEntityPermission `json:"permissions,omitempty"`
	FieldsData     json.RawMessage          `json:"fields_data,omitempty"`
	FieldOverrides json.RawMessage          `json:"field_overrides,omitempty"`
	PopupConfig    json.RawMessage          `json:"popup_config,omitempty"`
	// Layout is the key of the category layout the page chose (additive);
	// empty means it follows its category.
	Layout string `json:"layout,omitempty"`
	// SetAside is the values a game system field switch took off this page,
	// shown only to the GM and put back on switching back (additive).
	SetAside json.RawMessage `json:"set_aside,omitempty"`
}

// --- Tags ---

// ExportTag captures a tag definition.
type ExportTag struct {
	OriginalID int    `json:"original_id"`
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	// Color is the tag's own #rrggbb, or "" for a tag that follows the
	// campaign's Tags and marks colour (and follows it again on import).
	Color  string `json:"color"`
	DmOnly bool   `json:"dm_only"`
}

// ExportEntityTag captures a tag assignment to an entity.
type ExportEntityTag struct {
	EntitySlug string `json:"entity_slug"`
	TagSlug    string `json:"tag_slug"`
}

// --- Relations ---

// ExportRelation captures a bidirectional relationship between two entities.
type ExportRelation struct {
	SourceEntitySlug    string          `json:"source_entity_slug"`
	TargetEntitySlug    string          `json:"target_entity_slug"`
	RelationType        string          `json:"relation_type"`
	ReverseRelationType string          `json:"reverse_relation_type"`
	Metadata            json.RawMessage `json:"metadata,omitempty"`
	DmOnly              bool            `json:"dm_only,omitempty"`
}

// --- Calendar ---

// ExportCalendarData captures the full calendar configuration and events.
// Reuses the existing calendar export types for sub-resources.
//
// Visibility/VisibilityRules are additive: a calendar can itself be dm_only
// (see calendar.Calendar), independent of any one event's visibility. A file
// without them imports as dm_only, never as "everyone"
// (importCalendarVisibility in internal/app/export_adapters.go).
type ExportCalendarData struct {
	// Ref is the calendar's id in the exporting campaign, so a timeline can
	// be bound back to the same calendar on import. Additive.
	Ref              string  `json:"ref,omitempty"`
	Name             string  `json:"name"`
	Description      *string `json:"description,omitempty"`
	Mode             string  `json:"mode"`
	Visibility       string  `json:"visibility,omitempty"`
	VisibilityRules  *string `json:"visibility_rules,omitempty"`
	EpochName        *string `json:"epoch_name,omitempty"`
	CurrentYear      int     `json:"current_year"`
	CurrentMonth     int     `json:"current_month"`
	CurrentDay       int     `json:"current_day"`
	CurrentHour      int     `json:"current_hour"`
	CurrentMinute    int     `json:"current_minute"`
	HoursPerDay      int     `json:"hours_per_day"`
	MinutesPerHour   int     `json:"minutes_per_hour"`
	SecondsPerMinute int     `json:"seconds_per_minute"`
	LeapYearEvery    int     `json:"leap_year_every"`
	LeapYearOffset   int     `json:"leap_year_offset"`
	// Hemisphere/ForecastsEnabled/MonthStartsNewWeek are additive: a restored
	// campaign carries the GM's own choices, not the unset or off defaults.
	//
	// TracksRealTime/RealTimeZone keep a calendar that follows real time
	// doing so after a restore. The zone is the one the GM picked for their
	// world, not a member's own; it is the one named exception to the
	// scheduler-data export guard (sessions.TestScheduler_AbsentFromCampaignExport).
	// Absent in older backups, which restore the calendar not following
	// real time.
	Hemisphere         *string `json:"hemisphere,omitempty"`
	ForecastsEnabled   bool    `json:"forecasts_enabled,omitempty"`
	MonthStartsNewWeek bool    `json:"month_starts_new_week,omitempty"`
	TracksRealTime     bool    `json:"tracks_real_time,omitempty"`
	RealTimeZone       *string `json:"real_time_zone,omitempty"`
	// EraLook is the calendar's era colours setting; nil in a backup from
	// before it existed, which keeps the defaults on restore.
	EraLook *ExportCalendarEraLook `json:"era_look,omitempty"`
	// Sun is the calendar's kind of star; nil in a backup from before suns
	// had a kind, which keeps the yellow sun on restore.
	Sun *ExportCalendarSun `json:"sun,omitempty"`
	// AskWhenDayPasses is the sheet asking what became of a day's events.
	AskWhenDayPasses bool `json:"ask_when_day_passes,omitempty"`
	// AskAtNightEnd keeps that asking for when a game night ends.
	AskAtNightEnd bool `json:"ask_at_night_end,omitempty"`
	// WeatherSettings is the world's climate and the owner's own kinds of
	// weather; nil in a backup from before it was carried, which keeps the
	// defaults on restore.
	WeatherSettings *ExportCalendarWeatherSettings `json:"weather_settings,omitempty"`

	Months   []ExportCalendarMonth   `json:"months"`
	Weekdays []ExportCalendarWeekday `json:"weekdays"`
	Moons    []ExportCalendarMoon    `json:"moons,omitempty"`
	Seasons  []ExportCalendarSeason  `json:"seasons,omitempty"`
	Eras     []ExportCalendarEra     `json:"eras,omitempty"`
	// Cycles/Festivals/Weather are additive sub-resources, the same
	// "restored config the GM set, not silently reset to nothing" case as
	// the settings above.
	Cycles    []ExportCalendarCycle    `json:"cycles,omitempty"`
	Festivals []ExportCalendarFestival `json:"festivals,omitempty"`
	Weather   *ExportCalendarWeather   `json:"weather,omitempty"`
	// WeatherDays are the day-by-day readings, painted or generated, with
	// their locks. Additive.
	WeatherDays []ExportCalendarWeatherDay `json:"weather_days,omitempty"`
	// PlaceWeather is the weather of each place with a climate of its own,
	// and PartyMoves the days the party arrived somewhere. Places are named
	// by page slug, since page ids are new in the restored campaign.
	// Additive: absent in older backups, which restore no place weather.
	PlaceWeather    []ExportCalendarPlaceWeather `json:"place_weather,omitempty"`
	PartyMoves      []ExportCalendarPartyMove    `json:"party_moves,omitempty"`
	EventCategories []ExportEventCategory        `json:"event_categories,omitempty"`
	Events          []ExportCalendarEvent        `json:"events,omitempty"`
	// AdditionalCalendars are the campaign's non-default calendars. They live
	// under the primary rather than as a second envelope key so a file
	// written by this version still reads in an importer that only knows the
	// singular "calendar"; such an importer simply drops the extras. Only the
	// primary carries EventCategories, because event kinds are campaign-wide
	// and extras reference them by slug.
	AdditionalCalendars []ExportCalendarData `json:"additional_calendars,omitempty"`
}

// ExportCalendarMonth is a month definition for export.
type ExportCalendarMonth struct {
	Name          string `json:"name"`
	Days          int    `json:"days"`
	SortOrder     int    `json:"sort_order"`
	IsIntercalary bool   `json:"is_intercalary"`
	LeapYearDays  int    `json:"leap_year_days"`
}

// ExportCalendarWeekday is a weekday definition for export.
type ExportCalendarWeekday struct {
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
	IsRestDay bool   `json:"is_rest_day,omitempty"`
}

// ExportCalendarMoon is a moon definition for export.
//
// HiddenFromPlayers must be exported: dropping it would make an imported
// campaign show a GM-only moon to players. It is a *bool, not bool, so a
// backup that omits the key can be told apart from one that explicitly recorded
// "visible": the exporter always writes a non-nil true/false, and a nil read
// back on import means "unknown, from an old backup" — see
// calendarImportAdapter.ImportCalendar, which fails that case closed
// (treats it as hidden), mirroring importCalendarVisibility's reasoning.
// BaseDesign/Tint/PhaseSource/Size/OrbitSpeed are additive fields: they
// drive the sky pane's rendering (calendar.Moon's own doc comment), and a
// restored moon keeps the look the GM actually picked rather than falling
// back to the library default.
type ExportCalendarMoon struct {
	// Ref is the moon's id in the exporting campaign, so an event's repeat
	// rule naming it can be pointed at the re-created moon on import.
	Ref               int     `json:"ref,omitempty"`
	Name              string  `json:"name"`
	CycleDays         float64 `json:"cycle_days"`
	PhaseOffset       float64 `json:"phase_offset"`
	Color             string  `json:"color"`
	HiddenFromPlayers *bool   `json:"hidden_from_players"`
	BaseDesign        string  `json:"base_design,omitempty"`
	Tint              *string `json:"tint,omitempty"`
	PhaseSource       string  `json:"phase_source,omitempty"`
	Size              float64 `json:"size,omitempty"`
	OrbitSpeed        float64 `json:"orbit_speed,omitempty"`
	// LoreEntitySlug names the moon's lore page by slug, re-pointed at the
	// restored page on import, the way an era's is. Additive: an older
	// backup has none.
	LoreEntitySlug *string `json:"lore_entity_slug,omitempty"`
	// PhaseMode is "manual" for a moon set by hand, with the Director's
	// StateNames and Marks; empty (an older backup, or a cycling moon)
	// restores it following its cycle. Additive.
	PhaseMode  string                   `json:"phase_mode,omitempty"`
	StateNames map[string]string        `json:"state_names,omitempty"`
	Marks      []ExportCalendarMoonMark `json:"marks,omitempty"`
	// Reveals are the days a hidden moon is shown to players. Additive: an
	// older backup has none, so its hidden moons stay hidden.
	Reveals []ExportCalendarMoonReveal `json:"reveals,omitempty"`
}

// ExportCalendarMoonReveal is one lifting of a hidden moon: a days range, or
// an event named by its Ref in the same backup (an event is re-created with a
// new id, so its old id means nothing on import).
type ExportCalendarMoonReveal struct {
	Kind     string              `json:"kind"`
	Start    *ExportCalendarDate `json:"start,omitempty"`
	End      *ExportCalendarDate `json:"end,omitempty"`
	EventRef string              `json:"event_ref,omitempty"`
}

// ExportCalendarDate is one calendar day.
type ExportCalendarDate struct {
	Year  int `json:"year"`
	Month int `json:"month"`
	Day   int `json:"day"`
}

// ExportCalendarMoonMark is one day a hand-set moon was set to a state, and
// whether players see the change.
type ExportCalendarMoonMark struct {
	Year  int    `json:"year"`
	Month int    `json:"month"`
	Day   int    `json:"day"`
	State string `json:"state"`
	Shown bool   `json:"shown"`
}

// ExportCalendarSeason is a season definition for export.
type ExportCalendarSeason struct {
	// Ref: as ExportCalendarMoon.Ref, for a repeat rule naming a season.
	Ref           int     `json:"ref,omitempty"`
	Name          string  `json:"name"`
	StartMonth    int     `json:"start_month"`
	StartDay      int     `json:"start_day"`
	EndMonth      int     `json:"end_month"`
	EndDay        int     `json:"end_day"`
	Description   *string `json:"description,omitempty"`
	Color         string  `json:"color"`
	WeatherEffect *string `json:"weather_effect,omitempty"`
}

// ExportCalendarEra is an era definition for export.
//
// StartMonth/StartDay/EndMonth/EndDay make the era day-granular (see
// calendar.Era). A backup (or importer) that omits them unmarshals as zero —
// calendarImportAdapter treats a zero StartMonth/StartDay as "day-level
// precision unknown" and defaults to month 1 day 1 of the year (and month 12
// day 31 of EndYear when set), the same "whole year" reading
// Era.ContainsDate already gives an end year with no end month/day.
type ExportCalendarEra struct {
	Name        string  `json:"name"`
	StartYear   int     `json:"start_year"`
	StartMonth  int     `json:"start_month,omitempty"`
	StartDay    int     `json:"start_day,omitempty"`
	EndYear     *int    `json:"end_year,omitempty"`
	EndMonth    *int    `json:"end_month,omitempty"`
	EndDay      *int    `json:"end_day,omitempty"`
	Description *string `json:"description,omitempty"`
	Color       string  `json:"color"`
	SortOrder   int     `json:"sort_order"`
	// Additive: the era's look and lore (calendar.Era). LoreEntitySlug names
	// the lore page by slug, re-pointed at the restored page on import, the
	// way an event's linked page is.
	Color2            *string `json:"color_2,omitempty"`
	Style             string  `json:"style,omitempty"`
	Feel              *string `json:"feel,omitempty"`
	LoreEntitySlug    *string `json:"lore_entity_slug,omitempty"`
	DMNote            *string `json:"dm_note,omitempty"`
	HiddenUntilBegins bool    `json:"hidden_until_begins,omitempty"`
	// PageVersions are the pages' versions for this era, each naming its
	// page by slug. Additive; an older backup has none.
	PageVersions []ExportEraPageVersion `json:"page_versions,omitempty"`
}

// ExportEraPageVersion is one page's version for an era: only what it
// changes from the usual page. Its picture is not carried yet.
type ExportEraPageVersion struct {
	EntitySlug string         `json:"entity_slug"`
	Name       *string        `json:"name,omitempty"`
	Entry      *string        `json:"entry,omitempty"`
	EntryHTML  *string        `json:"entry_html,omitempty"`
	FieldsData map[string]any `json:"fields_data,omitempty"`
}

// ExportCalendarEraLook is a calendar's era colours setting for export.
type ExportCalendarEraLook struct {
	ColorsOn  bool    `json:"colors_on"`
	Feel      string  `json:"feel"`
	Intensity float64 `json:"intensity"`
	Speed     float64 `json:"speed"`
}

// ExportCalendarSun is a calendar's sun for export.
type ExportCalendarSun struct {
	Kind  string  `json:"kind"`
	Color *string `json:"color,omitempty"`
	Style string  `json:"style,omitempty"`
}

// ExportCalendarCycle is a repeating named cycle (a zodiac of years, say)
// for export, with its entries. Additive.
type ExportCalendarCycle struct {
	Name        string                     `json:"name"`
	CycleLength int                        `json:"cycle_length"`
	Type        string                     `json:"type"`
	SortOrder   int                        `json:"sort_order"`
	Entries     []ExportCalendarCycleEntry `json:"entries,omitempty"`
}

// ExportCalendarCycleEntry is a single entry within a cycle for export.
type ExportCalendarCycleEntry struct {
	Name       string  `json:"name"`
	Icon       *string `json:"icon,omitempty"`
	YearOffset int     `json:"year_offset"`
	SortOrder  int     `json:"sort_order"`
}

// ExportCalendarFestival is a fixed calendar entry (holiday) for export.
// Additive.
type ExportCalendarFestival struct {
	Name        string  `json:"name"`
	Month       *int    `json:"month,omitempty"`
	Day         *int    `json:"day,omitempty"`
	AfterMonth  *int    `json:"after_month,omitempty"`
	Description *string `json:"description,omitempty"`
	Color       *string `json:"color,omitempty"`
	Icon        *string `json:"icon,omitempty"`
	SortOrder   int     `json:"sort_order"`
}

// ExportCalendarWeather is the calendar's current weather reading for
// export: a GM-set reading, or one synced from an external tool, carried
// through a restore rather than left unset.
type ExportCalendarWeather struct {
	PresetID               *string  `json:"preset_id,omitempty"`
	PresetLabel            *string  `json:"preset_label,omitempty"`
	Icon                   *string  `json:"icon,omitempty"`
	Color                  *string  `json:"color,omitempty"`
	TemperatureCelsius     *float64 `json:"temperature_celsius,omitempty"`
	WindSpeedKPH           *float64 `json:"wind_speed_kph,omitempty"`
	WindSpeedTier          *string  `json:"wind_speed_tier,omitempty"`
	WindDirection          *string  `json:"wind_direction,omitempty"`
	WindDirectionDegrees   *int     `json:"wind_direction_degrees,omitempty"`
	PrecipitationType      *string  `json:"precipitation_type,omitempty"`
	PrecipitationIntensity *float64 `json:"precipitation_intensity,omitempty"`
	ZoneID                 *string  `json:"zone_id,omitempty"`
	ZoneName               *string  `json:"zone_name,omitempty"`
	Description            *string  `json:"description,omitempty"`
}

// ExportCalendarWeatherSettings is what the calendar makes its weather from.
// Kinds is the calendar's own JSON for the owner's kinds of weather, which
// day readings name by id. The forecast switch is ForecastsEnabled above.
type ExportCalendarWeatherSettings struct {
	Climate      string          `json:"climate"`
	Continuity   float64         `json:"continuity"`
	ForecastDays int             `json:"forecast_days,omitempty"`
	Kinds        json.RawMessage `json:"kinds,omitempty"`
}

// ExportCalendarWeatherDay is one day's weather reading: Month is the
// month's position in the calendar's order, Source "manual" (painted) or
// "generated".
type ExportCalendarWeatherDay struct {
	Year   int    `json:"year"`
	Month  int    `json:"month"`
	Day    int    `json:"day"`
	Source string `json:"source"`
	Locked bool   `json:"locked,omitempty"`
	ExportCalendarWeather
}

// ExportCalendarPlaceWeather is one place's day readings.
type ExportCalendarPlaceWeather struct {
	PlaceSlug string                     `json:"place_slug"`
	Days      []ExportCalendarWeatherDay `json:"days"`
}

// ExportCalendarPartyMove says the party is at PlaceSlug from this day until
// the next move; no slug means nowhere with a climate of its own.
type ExportCalendarPartyMove struct {
	Year      int    `json:"year"`
	Month     int    `json:"month"`
	Day       int    `json:"day"`
	PlaceSlug string `json:"place_slug,omitempty"`
}

// ExportEventCategory is an event category definition for export.
//
// DefaultAnnounced carries a category whose events are meant to be knowable
// ahead of time (a festival, say) through a restore, rather than falling
// back to "on_day".
type ExportEventCategory struct {
	Slug             string `json:"slug"`
	Name             string `json:"name"`
	Icon             string `json:"icon"`
	Color            string `json:"color"`
	SortOrder        int    `json:"sort_order"`
	DefaultAnnounced string `json:"default_announced,omitempty"`
}

// ExportCalendarEvent captures a single calendar event.
//
// RecurrenceInterval/RecurrenceEndYear/RecurrenceEndMonth/RecurrenceEndDay/
// RecurrenceMaxOccurrences/VisibilityRules/Announced/Tier/Color/Icon/AllDay/
// Payload are additive. A field calendar.Event gains must be added here too,
// or a backup looks complete while silently losing it: a dm_only event's
// per-user allow/deny list and a moon night's Payload are content a Director
// expects a backup to keep.
type ExportCalendarEvent struct {
	Name            string  `json:"name"`
	Description     *string `json:"description,omitempty"`
	DescriptionHTML *string `json:"description_html,omitempty"`
	EntitySlug      *string `json:"entity_slug,omitempty"`
	Year            int     `json:"year"`
	Month           int     `json:"month"`
	Day             int     `json:"day"`
	StartHour       *int    `json:"start_hour,omitempty"`
	StartMinute     *int    `json:"start_minute,omitempty"`
	EndYear         *int    `json:"end_year,omitempty"`
	EndMonth        *int    `json:"end_month,omitempty"`
	EndDay          *int    `json:"end_day,omitempty"`
	EndHour         *int    `json:"end_hour,omitempty"`
	EndMinute       *int    `json:"end_minute,omitempty"`
	IsRecurring     bool    `json:"is_recurring"`
	RecurrenceType  *string `json:"recurrence_type,omitempty"`
	// RecurrenceInterval/RecurrenceEnd*/RecurrenceMaxOccurrences mirror
	// calendar.Event's own recurrence fields — see that struct's doc comment.
	RecurrenceInterval       *int   `json:"recurrence_interval,omitempty"`
	RecurrenceEndYear        *int   `json:"recurrence_end_year,omitempty"`
	RecurrenceEndMonth       *int   `json:"recurrence_end_month,omitempty"`
	RecurrenceEndDay         *int   `json:"recurrence_end_day,omitempty"`
	RecurrenceMaxOccurrences *int   `json:"recurrence_max_occurrences,omitempty"`
	Visibility               string `json:"visibility"`
	// VisibilityRules is the optional {allowed_users,denied_users} JSON
	// blob (see calendar.VisibilityRules) — raw, not re-typed, so it
	// round-trips exactly.
	VisibilityRules *string `json:"visibility_rules,omitempty"`
	Category        *string `json:"category,omitempty"`
	// Announced overrides the event's kind's default announced setting; nil
	// means "inherit" (see calendar.Event.EffectiveAnnounced).
	Announced *string `json:"announced,omitempty"`
	Tier      *string `json:"tier,omitempty"`
	Color     *string `json:"color,omitempty"`
	Icon      *string `json:"icon,omitempty"`
	AllDay    bool    `json:"all_day,omitempty"`
	// Payload is the raw JSON extras blob (e.g. a sky event) — see
	// calendar.Event.Payload / calendar.SkyEventPayload.
	Payload *string `json:"payload,omitempty"`
	// Ref is the event's id in the exporting campaign. RecurrenceRule is the
	// event's repeat rule as stored, still naming moons, seasons and events
	// by their exporting ids; the importer maps those through the Refs.
	// Overrides are its "this one only" skips and moves. All additive.
	Ref            string                        `json:"ref,omitempty"`
	RecurrenceRule json.RawMessage               `json:"recurrence_rule,omitempty"`
	Overrides      []ExportCalendarEventOverride `json:"overrides,omitempty"`
	// Roll is the event's dice or table roll and its stored nights.
	// Additive.
	Roll *ExportCalendarEventRoll `json:"roll,omitempty"`
	// Status is what became of the event: happened, moved or called_off.
	// Planned is left out, so a file from before it existed, or an event
	// nobody answered, reads as planned. Outcome is the line on what
	// happened; MovedFrom* is the day a moved event was planned for. All
	// additive.
	Status         string  `json:"status,omitempty"`
	Outcome        *string `json:"outcome,omitempty"`
	MovedFromYear  *int    `json:"moved_from_year,omitempty"`
	MovedFromMonth *int    `json:"moved_from_month,omitempty"`
	MovedFromDay   *int    `json:"moved_from_day,omitempty"`
	// AskAfter is the event's bell: the calendar asks what became of it.
	AskAfter bool `json:"ask_after,omitempty"`
}

// ExportCalendarEventRoll is an event's roll. Config is the calendar
// plugin's roll settings as stored, carried raw like RecurrenceRule;
// TableName names a table roll's table, which the import finds by name.
type ExportCalendarEventRoll struct {
	Config    json.RawMessage           `json:"config"`
	TableName string                    `json:"table_name,omitempty"`
	Nights    []ExportCalendarRollNight `json:"nights,omitempty"`
}

// ExportCalendarRollNight is one night's stored result. Told is absent when
// the night follows its result's own "tell players".
type ExportCalendarRollNight struct {
	Year   int    `json:"year"`
	Month  int    `json:"month"`
	Day    int    `json:"day"`
	Total  *int   `json:"total,omitempty"`
	Faces  []int  `json:"faces,omitempty"`
	Entry  string `json:"entry,omitempty"`
	Source string `json:"source"`
	Locked bool   `json:"locked,omitempty"`
	Told   *bool  `json:"told,omitempty"`
}

// ExportCalendarEventOverride is one skipped or moved occurrence of a
// repeating event: the date its repeat put it on, and for a move, where to.
type ExportCalendarEventOverride struct {
	Year     int    `json:"year"`
	Month    int    `json:"month"`
	Day      int    `json:"day"`
	Action   string `json:"action"`
	NewYear  *int   `json:"new_year,omitempty"`
	NewMonth *int   `json:"new_month,omitempty"`
	NewDay   *int   `json:"new_day,omitempty"`
}

// --- Timelines ---

// ExportTimeline captures a timeline with its events, entity groups, and connections.
type ExportTimeline struct {
	Name            string  `json:"name"`
	Description     *string `json:"description,omitempty"`
	DescriptionHTML *string `json:"description_html,omitempty"`
	Color           string  `json:"color"`
	Icon            string  `json:"icon"`
	Visibility      string  `json:"visibility"`
	// VisibilityRules is the per-player allow/deny list, as stored (additive).
	VisibilityRules *string                 `json:"visibility_rules,omitempty"`
	SortOrder       int                     `json:"sort_order"`
	ZoomDefault     string                  `json:"zoom_default"`
	Events          []ExportTimelineEvent   `json:"events,omitempty"`
	EntityGroups    []ExportEntityGroup     `json:"entity_groups,omitempty"`
	Connections     []ExportEventConnection `json:"connections,omitempty"`
	// CalendarRef names the calendar the timeline draws on (its
	// ExportCalendarData.Ref); NoCalendar marks a timeline with none.
	// CalendarEventLinks are the calendar events shown on it. All additive:
	// a file with neither field binds the timeline to the default calendar,
	// as imports always did.
	CalendarRef        *string                   `json:"calendar_ref,omitempty"`
	NoCalendar         bool                      `json:"no_calendar,omitempty"`
	CalendarEventLinks []ExportTimelineEventLink `json:"calendar_event_links,omitempty"`
}

// ExportTimelineEventLink is a calendar event shown on a timeline, with the
// timeline's own overrides for it. EventRef is the event's
// ExportCalendarEvent.Ref.
type ExportTimelineEventLink struct {
	EventRef           string  `json:"event_ref"`
	Label              *string `json:"label,omitempty"`
	ColorOverride      *string `json:"color_override,omitempty"`
	VisibilityOverride *string `json:"visibility_override,omitempty"`
	VisibilityRules    *string `json:"visibility_rules,omitempty"`
}

// ExportTimelineEvent captures a standalone timeline event.
type ExportTimelineEvent struct {
	Name            string  `json:"name"`
	Description     *string `json:"description,omitempty"`
	DescriptionHTML *string `json:"description_html,omitempty"`
	EntitySlug      *string `json:"entity_slug,omitempty"`
	Year            int     `json:"year"`
	Month           int     `json:"month"`
	Day             int     `json:"day"`
	StartHour       *int    `json:"start_hour,omitempty"`
	StartMinute     *int    `json:"start_minute,omitempty"`
	EndYear         *int    `json:"end_year,omitempty"`
	EndMonth        *int    `json:"end_month,omitempty"`
	EndDay          *int    `json:"end_day,omitempty"`
	EndHour         *int    `json:"end_hour,omitempty"`
	EndMinute       *int    `json:"end_minute,omitempty"`
	IsRecurring     bool    `json:"is_recurring"`
	RecurrenceType  *string `json:"recurrence_type,omitempty"`
	Category        *string `json:"category,omitempty"`
	Visibility      string  `json:"visibility"`
	// VisibilityRules is the per-player allow/deny list, as stored (additive).
	VisibilityRules *string `json:"visibility_rules,omitempty"`
	DisplayOrder    int     `json:"display_order"`
	Label           *string `json:"label,omitempty"`
	Color           *string `json:"color,omitempty"`
}

// ExportEntityGroup captures a timeline entity group (swim lane).
type ExportEntityGroup struct {
	Name      string   `json:"name"`
	Color     string   `json:"color"`
	SortOrder int      `json:"sort_order"`
	Members   []string `json:"members,omitempty"` // Entity slugs.
}

// ExportEventConnection captures a connection between two timeline events.
// Source and target are identified by event index within the same timeline export.
type ExportEventConnection struct {
	SourceIndex int     `json:"source_index"` // Index into the timeline's Events slice.
	TargetIndex int     `json:"target_index"` // Index into the timeline's Events slice.
	Label       *string `json:"label,omitempty"`
	Color       *string `json:"color,omitempty"`
	Style       string  `json:"style"`
}

// --- Sessions ---

// ExportSession captures a game session.
type ExportSession struct {
	Name      string  `json:"name"`
	Summary   *string `json:"summary,omitempty"`
	Notes     *string `json:"notes,omitempty"`
	NotesHTML *string `json:"notes_html,omitempty"`
	Recap     *string `json:"recap,omitempty"`
	RecapHTML *string `json:"recap_html,omitempty"`
	// PictureID is the media id of the picture that opens the night in the logbook.
	PictureID string `json:"picture_id,omitempty"`
	// NightRecaps are a series' recaps for dates other than ScheduledDate.
	NightRecaps        []ExportNightRecap `json:"night_recaps,omitempty"`
	ScheduledDate      *string            `json:"scheduled_date,omitempty"`
	ScheduledTime      *string            `json:"scheduled_time,omitempty"`
	CalendarYear       *int               `json:"calendar_year,omitempty"`
	CalendarMonth      *int               `json:"calendar_month,omitempty"`
	CalendarDay        *int               `json:"calendar_day,omitempty"`
	Status             string             `json:"status"`
	IsRecurring        bool               `json:"is_recurring"`
	RecurrenceType     *string            `json:"recurrence_type,omitempty"`
	RecurrenceInterval int                `json:"recurrence_interval,omitempty"`
	// RecurrenceDayOfWeek and RecurrenceEndDate are when a series falls and
	// when it stops.
	RecurrenceDayOfWeek *int    `json:"recurrence_day_of_week,omitempty"`
	RecurrenceEndDate   *string `json:"recurrence_end_date,omitempty"`
	// RecurrenceDayOfMonth is a monthly series' own day of the month, which
	// differs from ScheduledDate's day when the night falls in a short month.
	RecurrenceDayOfMonth *int                  `json:"recurrence_day_of_month,omitempty"`
	SortOrder            int                   `json:"sort_order"`
	Entities             []ExportSessionEntity `json:"entities,omitempty"`
	Attendees            []ExportAttendee      `json:"attendees,omitempty"`
	// Presence corrects who was at a night where the answers were wrong.
	Presence []ExportNightPresence `json:"presence,omitempty"`
}

// ExportNightRecap is the recap and picture of one later night of a series.
type ExportNightRecap struct {
	Date      string  `json:"date"` // YYYY-MM-DD
	Recap     *string `json:"recap,omitempty"`
	RecapHTML *string `json:"recap_html,omitempty"`
	PictureID string  `json:"picture_id,omitempty"`
}

// ExportSessionEntity captures an entity linked to a session.
type ExportSessionEntity struct {
	EntitySlug string `json:"entity_slug"`
	Role       string `json:"role"`
}

// ExportNightPresence is one correction to who was at a night.
type ExportNightPresence struct {
	Date     string `json:"date"`
	UserID   string `json:"user_id"`
	WasThere bool   `json:"was_there"`
}

// ExportAttendee captures a session attendee's RSVP status.
type ExportAttendee struct {
	UserID string `json:"user_id"`
	Status string `json:"status"` // invited, accepted, declined, tentative
}

// --- Maps ---

// ExportMap captures a map with markers, drawings, layers, tokens, and fog.
// Ref is the map's id in the exporting campaign, so a marker that opens this
// map (ExportMarker.LinkedMapRef) can be pointed at its copy on import.
type ExportMap struct {
	Ref         string            `json:"ref,omitempty"`
	Name        string            `json:"name"`
	Description *string           `json:"description,omitempty"`
	ImageID     *string           `json:"image_id,omitempty"`
	ImageWidth  int               `json:"image_width"`
	ImageHeight int               `json:"image_height"`
	SortOrder   int               `json:"sort_order"`
	Markers     []ExportMarker    `json:"markers,omitempty"`
	Drawings    []ExportDrawing   `json:"drawings,omitempty"`
	Layers      []ExportLayer     `json:"layers,omitempty"`
	Tokens      []ExportToken     `json:"tokens,omitempty"`
	FogRegions  []ExportFogRegion `json:"fog_regions,omitempty"`
	// BackgroundColor and Display are the map's look: frame, pins, grid,
	// opening view, who may draw, hex art and scale.
	BackgroundColor *string         `json:"background_color,omitempty"`
	Display         json.RawMessage `json:"display_settings,omitempty"`
	Hex             *ExportHexLayer `json:"hex,omitempty"`
}

// ExportHexLayer is a map's hex layer: its settings and every stored hex.
type ExportHexLayer struct {
	// AnchorRef is the Ref of the picture drawing the hexes cover.
	AnchorRef   *string `json:"anchor_ref,omitempty"`
	FogEnabled  bool    `json:"fog_enabled"`
	PartyCol    *int    `json:"party_col,omitempty"`
	PartyRow    *int    `json:"party_row,omitempty"`
	MilesPerHex int     `json:"miles_per_hex"`
	MilesPerDay int     `json:"miles_per_day"`
	// StormRegionID is the place page whose weather drives the sandstorm.
	StormRegionID *string         `json:"storm_region_id,omitempty"`
	Cells         []ExportHexCell `json:"cells,omitempty"`
}

// ExportHexCell is one painted, annotated or explored hex.
type ExportHexCell struct {
	Col      int     `json:"col"`
	Row      int     `json:"row"`
	Terrain  *string `json:"terrain,omitempty"`
	Piece    *int    `json:"piece,omitempty"`
	Road     *int    `json:"road,omitempty"`
	River    *int    `json:"river,omitempty"`
	Trail    *int    `json:"trail,omitempty"`
	Name     string  `json:"name,omitempty"`
	Notes    *string `json:"notes,omitempty"`
	Explored bool    `json:"explored,omitempty"`
}

// ExportMarker captures a map marker.
type ExportMarker struct {
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	Icon        string  `json:"icon"`
	Color       string  `json:"color"`
	EntitySlug  *string `json:"entity_slug,omitempty"`
	Visibility  string  `json:"visibility"`
	// VisibilityRules is the pin's per-player allow/deny list, as stored
	// (user ids). An import keeps it only when every id names a user of the
	// target site; otherwise the pin becomes Director-only.
	VisibilityRules *string `json:"visibility_rules,omitempty"`
	// LinkedMapRef is the Ref of the exported map this marker opens.
	LinkedMapRef *string `json:"linked_map_ref,omitempty"`
	PinCategory  *string `json:"pin_category,omitempty"`
}

// ExportDrawing captures a map drawing.
type ExportDrawing struct {
	DrawingType string          `json:"drawing_type"`
	LayerName   *string         `json:"layer_name,omitempty"`
	Points      json.RawMessage `json:"points"`
	StrokeColor string          `json:"stroke_color"`
	StrokeWidth float64         `json:"stroke_width"`
	FillColor   *string         `json:"fill_color,omitempty"`
	FillAlpha   float64         `json:"fill_alpha"`
	TextContent *string         `json:"text_content,omitempty"`
	FontSize    *int            `json:"font_size,omitempty"`
	Rotation    float64         `json:"rotation"`
	Visibility  string          `json:"visibility"`
	// VisibilityRules follows the same rule on import as a pin's.
	VisibilityRules *string `json:"visibility_rules,omitempty"`
	// Ref is the drawing's id in the exporting campaign, for the hex anchor.
	Ref      string `json:"ref,omitempty"`
	LayerRef string `json:"layer_ref,omitempty"`
	// ImageID, Crop and SortOrder are a picture drawing's.
	ImageID   *string         `json:"image_id,omitempty"`
	Crop      json.RawMessage `json:"crop,omitempty"`
	SortOrder int             `json:"sort_order,omitempty"`
}

// ExportLayer captures a map layer.
type ExportLayer struct {
	// Ref tells two layers of one name apart.
	Ref       string  `json:"ref,omitempty"`
	Name      string  `json:"name"`
	LayerType string  `json:"layer_type"`
	Visible   bool    `json:"visible"`
	Locked    bool    `json:"locked"`
	Opacity   float64 `json:"opacity"`
	SortOrder int     `json:"sort_order"`
}

// ExportToken captures a map token.
type ExportToken struct {
	Name           string          `json:"name"`
	EntitySlug     *string         `json:"entity_slug,omitempty"`
	ImagePath      *string         `json:"image_path,omitempty"`
	LayerName      *string         `json:"layer_name,omitempty"`
	X              float64         `json:"x"`
	Y              float64         `json:"y"`
	Width          float64         `json:"width"`
	Height         float64         `json:"height"`
	Rotation       float64         `json:"rotation"`
	Scale          float64         `json:"scale"`
	IsHidden       bool            `json:"is_hidden"`
	IsLocked       bool            `json:"is_locked"`
	Bar1Value      *int            `json:"bar1_value,omitempty"`
	Bar1Max        *int            `json:"bar1_max,omitempty"`
	Bar2Value      *int            `json:"bar2_value,omitempty"`
	Bar2Max        *int            `json:"bar2_max,omitempty"`
	AuraRadius     *float64        `json:"aura_radius,omitempty"`
	AuraColor      *string         `json:"aura_color,omitempty"`
	LightRadius    *float64        `json:"light_radius,omitempty"`
	LightDimRadius *float64        `json:"light_dim_radius,omitempty"`
	LightColor     *string         `json:"light_color,omitempty"`
	VisionEnabled  bool            `json:"vision_enabled"`
	VisionRange    *float64        `json:"vision_range,omitempty"`
	Elevation      int             `json:"elevation"`
	StatusEffects  json.RawMessage `json:"status_effects,omitempty"`
	Flags          json.RawMessage `json:"flags,omitempty"`
}

// ExportFogRegion captures a fog of war region.
type ExportFogRegion struct {
	Points     json.RawMessage `json:"points"`
	IsExplored bool            `json:"is_explored"`
}

// --- Notes ---

// ExportNote captures a note. Only shared notes are exported since
// personal notes are user-specific.
type ExportNote struct {
	Title      string  `json:"title"`
	Entry      *string `json:"entry,omitempty"`
	EntryHTML  *string `json:"entry_html,omitempty"`
	EntitySlug *string `json:"entity_slug,omitempty"`
	Color      string  `json:"color"`
	Pinned     bool    `json:"pinned"`

	// IsFolder marks a note that is a container for other notes rather
	// than content itself.
	IsFolder bool `json:"is_folder,omitempty"`

	// Content is the legacy block content (text + checklists). Checklists
	// live only here, never in Entry, so an export that drops this loses
	// every checkbox in the campaign.
	Content json.RawMessage `json:"content,omitempty"`

	// ParentIndex is the index into the export's Notes slice of this
	// note's containing folder, or nil for a top-level note. Index rather
	// than ID for the same reason ExportEventConnection uses indices: note
	// IDs are not stable across instances.
	ParentIndex *int `json:"parent_index,omitempty"`
}

// --- Addons ---

// ExportAddon captures a per-campaign addon configuration.
type ExportAddon struct {
	Slug    string          `json:"slug"`
	Enabled bool            `json:"enabled"`
	Config  json.RawMessage `json:"config,omitempty"`
}

// --- Groups ---

// ExportGroup captures a campaign group with its member user IDs.
// Member IDs are user UUIDs; they are only meaningful if the same users
// exist on the import target instance.
type ExportGroup struct {
	Name        string   `json:"name"`
	Description *string  `json:"description,omitempty"`
	MemberIDs   []string `json:"member_ids,omitempty"`
}

// --- Entity Permissions ---

// ExportEntityPermission captures a single permission grant on an entity.
type ExportEntityPermission struct {
	SubjectType string `json:"subject_type"` // "role", "user", "group"
	SubjectID   string `json:"subject_id"`
	Permission  string `json:"permission"` // "view", "edit"
}

// --- Posts ---

// ExportPost captures an entity sub-note (post).
type ExportPost struct {
	EntitySlug string          `json:"entity_slug"`
	Name       string          `json:"name"`
	Entry      json.RawMessage `json:"entry,omitempty"`
	EntryHTML  *string         `json:"entry_html,omitempty"`
	IsPrivate  bool            `json:"is_private"`
	SortOrder  int             `json:"sort_order"`
}

// --- Media Manifest ---

// ExportMediaFile captures media file metadata for reference remapping.
// The bytes travel only in the ZIP export, as media/<Filename>.
type ExportMediaFile struct {
	OriginalID   string `json:"original_id"`
	OriginalName string `json:"original_name"`
	MimeType     string `json:"mime_type"`
	FileSize     int64  `json:"file_size"`
	UsageType    string `json:"usage_type"`
	// Filename is the file's zip entry name under media/. Additive: a
	// manifest without it is paired by OriginalID, which the stored file
	// is named after.
	Filename string `json:"filename,omitempty"`
}

// --- Quests and crafting ---

// ExportQuest is one page's quest sheet. EntityID is the page's original id;
// Sheet is the stored document, whose page and map references are original ids
// that import rewrites.
type ExportQuest struct {
	EntityID string          `json:"entity_id"`
	Name     string          `json:"name,omitempty"`
	Sheet    json.RawMessage `json:"sheet"`
}

// ExportRecipe is one crafting recipe with its rules, looks and known list.
// Recipe is the crafting plugin's own JSON; item and character references in it
// are original page ids that import rewrites.
type ExportRecipe struct {
	Name   string          `json:"name"`
	Draft  bool            `json:"draft,omitempty"`
	Recipe json.RawMessage `json:"recipe"`
}
