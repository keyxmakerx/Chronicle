// Package calendar - service.go holds the calendar plugin's business logic
// over the repositories (CalendarRepository, EventRepository,
// EventKindRepository, WeatherRepository). It never imports Echo — the
// handler binds requests and the service decides what happens.
//
// Every read that a Player, Scribe or public visitor can reach goes through
// a permissions.Viewer (ADR-049): an anonymous request can never be mistaken
// for a trusted system caller, and dm_only content / hidden moons / per-user
// visibility_rules are resolved the same way for every viewer weaker than
// Owner. Structural resources (event kinds, eras, the moon hidden flag) are
// authorized entirely at the route — listing event kinds Owner only, every
// other write CanAuthorDmOnly (Owner or a granted co-Director) — so they
// carry no viewer parameter at all.
package calendar

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/sanitize"
)

// slugPattern validates an event kind's slug: lowercase, digits and hyphens,
// no leading/trailing hyphen. Mirrors the shape other plugins use for
// user-authored slugs referenced by other rows.
var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// faIconPattern and hexColorPattern restrict an icon or color value to a
// closed character class: icons and colors are interpolated into class and
// style attributes by the clients that render them, so a quote or an angle
// bracket in either must be structurally unrepresentable rather than merely
// discouraged. faIconPattern accepts only a Font Awesome class name (fa- +
// lowercase letters/digits/hyphens); hexColorPattern is the same #rgb/
// #rrggbb pattern internal/plugins/entities/service.go and
// internal/plugins/timeline/service.go already use for their own color
// fields. Kept as its own local copy per this plugin's isolation (cross-
// plugin reuse goes through a service interface, never a shared regex
// imported across the boundary).
var (
	faIconPattern   = regexp.MustCompile(`^fa-[a-z0-9-]+$`)
	hexColorPattern = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)
)

// Column-width limits: a value that doesn't fit its column must fail as a
// clean apperror, never reach the driver and come back as a raw "data too
// long" error. These match the LIVE schema (calendar_events.color/icon were
// widened to VARCHAR(20)/VARCHAR(50) in migration 002, superseding their
// original 001 definition) rather than any one migration file in isolation.
const (
	maxEventColorLength    = 20    // calendar_events.color VARCHAR(20)
	maxEventIconLength     = 50    // calendar_events.icon VARCHAR(50)
	maxEventTierLength     = 64    // calendar_events.tier VARCHAR(64)
	maxEpochNameLength     = 100   // calendars.epoch_name VARCHAR(100)
	maxRealTimeZoneLength  = 64    // calendars.real_time_zone VARCHAR(64)
	maxEventKindSlugLength = 50    // calendar_event_kinds.slug VARCHAR(50)
	maxEventKindNameLength = 100   // calendar_event_kinds.name VARCHAR(100)
	maxTextColumnBytes     = 65535 // a TEXT column's byte capacity (description, description_html)
)

// generateID creates a random UUID v4 string. Duplicated per-package by
// convention (see timeline.generateID) rather than shared across the plugin
// boundary.
func generateID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// EntityVisibilityGate resolves which of a set of entity IDs a viewer (role
// + user id) may actually see — the same seam maps.MapService uses
// (maps/service.go's EntityVisibilityGate). An event's entity_id join reads
// straight from the entities table with no visibility filter of its own
// (unlike the entity_event_links ties in entity_ties_repository.go, which
// already replicate entities' own filter), so this is the one place that
// closes it for the single linked-entity fields on Event.
type EntityVisibilityGate interface {
	FilterViewableEntityIDs(ctx context.Context, campaignID string, entityIDs []string, role int, userID string) (map[string]bool, error)
}

// GameNightsAffectedByAnchorMove is satisfied by the sessions plugin and
// injected from internal/app/routes.go (plugins reach each other only
// through service interfaces, never direct repo access) — the same
// cross-plugin seam EntityVisibilityGate above uses. It lets
// PreviewAnchorMove name the sessions/game-nights an anchor move would
// re-date without this plugin importing internal/plugins/sessions directly.
//
// Wired optionally, like EntityVisibilityGate: nil-safe, so a build that
// hasn't wired the sessions side yet still returns a preview — just with no
// affected sessions listed, rather than failing the whole preview.
type GameNightsAffectedByAnchorMove interface {
	// SessionsInWorldDateRange returns up to `limit` sessions/game-nights in
	// campaignID dated on calendarID (a month/day is a position in one
	// calendar, so another calendar's nights do not count) whose in-world
	// date falls within [fromYMD, toYMD]
	// (inclusive, by the OLD anchor mapping), for previewing an anchor
	// move's blast radius. Ordered soonest-first. limit<=0 means no cap.
	SessionsInWorldDateRange(ctx context.Context, campaignID, calendarID string, fromYear, fromMonth, fromDay, toYear, toMonth, toDay, limit int) ([]AffectedSession, error)
}

// MonthRemapper is satisfied by the sessions and timeline plugins together and
// injected from internal/app/routes.go, the same seam as
// GameNightsAffectedByAnchorMove. After a structure edit reorders months it
// moves the game nights and timeline events dated on that calendar with their
// month. Optional and nil-safe: unwired, a save still succeeds and they keep
// their stored month positions.
type MonthRemapper interface {
	// RemapMonthPositions maps each old 1-based month position to its new
	// one; only months that moved are present.
	RemapMonthPositions(ctx context.Context, campaignID, calendarID string, remap map[int]int) error
}

// AffectedSession is one session/game-night SessionsInWorldDateRange returns:
// its display name and its in-world date under the OLD anchor mapping.
type AffectedSession struct {
	Name                                     string
	OldWorldYear, OldWorldMonth, OldWorldDay int
}

// maxAnchorMovePreviewAffected caps how many affected sessions
// PreviewAnchorMove reports — a future warning box names a few examples, not
// every session in the campaign.
const maxAnchorMovePreviewAffected = 3

// AnchorMovePreview is PreviewAnchorMove's read-only result: how many days
// later/earlier the proposed anchor move shifts every in-world date, plus up
// to maxAnchorMovePreviewAffected sessions/game-nights it would re-date, so a
// future UI can render the operator's warning box before the real anchor
// write is submitted.
type AnchorMovePreview struct {
	// DeltaDays is positive when the move is later, negative when earlier.
	// Zero for a calendar's first-time anchor set (see PreviewAnchorMove's
	// doc comment) — there is no prior mapping to shift away from.
	DeltaDays int `json:"delta_days"`
	// FirstTimeSet is true when the calendar has no anchor yet: there is
	// nothing to warn about moving, since nothing was ever mapped before.
	// Affected is always empty in this case.
	FirstTimeSet bool                     `json:"first_time_set"`
	Affected     []AffectedSessionPreview `json:"affected,omitempty"`
}

// AffectedSessionPreview is one session's date under the current anchor and
// what it would become under the proposed one.
type AffectedSessionPreview struct {
	Name     string `json:"name"`
	OldYear  int    `json:"old_year"`
	OldMonth int    `json:"old_month"`
	OldDay   int    `json:"old_day"`
	NewYear  int    `json:"new_year"`
	NewMonth int    `json:"new_month"`
	NewDay   int    `json:"new_day"`
}

// CalendarService defines the calendar plugin's business logic. Handlers
// call it; it never imports Echo.
type CalendarService interface {
	// Calendars.
	CreateCalendar(ctx context.Context, campaignID string, input CreateCalendarInput) (*Calendar, error)
	// GetCalendarForViewer returns a calendar only if it belongs to
	// campaignID and v may see it (ADR-049); both failure modes collapse to
	// the same NotFound. Eager-loads every sub-resource; EventKinds are
	// stripped, and Eras and Moons are filtered, for a viewer that does not
	// skip the per-user layer.
	GetCalendarForViewer(ctx context.Context, calendarID, campaignID string, v permissions.Viewer) (*Calendar, error)
	// GetDefaultCalendarForViewer returns the campaign's default calendar
	// (Calendar.IsDefault), gated exactly like GetCalendarForViewer, for
	// callers that want "the campaign's calendar" without already knowing its
	// id — e.g. the skybox dashboard/template block, which is campaign-level
	// and binds to no specific calendar. Returns apperror.NotFound both when
	// the campaign has no default calendar and when it has one the viewer may
	// not see, the same collapse GetCalendarForViewer uses.
	GetDefaultCalendarForViewer(ctx context.Context, campaignID string, v permissions.Viewer) (*Calendar, error)
	// ListCalendars returns a campaign's calendars, role- and per-user
	// visibility-filtered. No sub-resources are eager-loaded (list view).
	ListCalendars(ctx context.Context, campaignID string, v permissions.Viewer) ([]Calendar, error)
	UpdateCalendar(ctx context.Context, calendarID, campaignID string, input UpdateCalendarInput) error
	// SetCurrentDate moves calendarID's current date and time, for a caller
	// that only knows the date (the Foundry sync). A real-time calendar's date
	// follows the wall clock, so it refuses with a validation error (422); a
	// date or time outside the calendar's own months, days, hours or minutes
	// is a bad request (400), so a caller can tell the two apart.
	SetCurrentDate(ctx context.Context, calendarID, campaignID string, year, month, day, hour, minute int) error
	// AdvanceCurrent steps the current date and time forward by hours and
	// whole days of the calendar's own length (advance.go). Same refusals as
	// SetCurrentDate; the caller decides who may.
	AdvanceCurrent(ctx context.Context, calendarID, campaignID string, hours, days int) error
	DeleteCalendar(ctx context.Context, calendarID, campaignID string) error
	SetDefaultCalendar(ctx context.Context, campaignID, calendarID string) error

	// Import / presets (the calendar-creation wizard, #741). PreviewImport
	// and PreviewPreset are pure parses — no DB write — so the wizard's
	// Review step can show what a file/preset contains before anything is
	// created. CreateCalendarFromImport does the actual write: see its own
	// doc comment for the current-date and event-kind-slug rules.
	PreviewImport(ctx context.Context, data []byte) (*ImportResult, error)
	PreviewPreset(ctx context.Context, name string) (*ImportResult, error)
	// PreviewRealWorld is the real-world calendar's fixed structure for the
	// wizard; it is built here, never taken from the browser.
	PreviewRealWorld(ctx context.Context) (*ImportResult, error)
	// TodayInZone is today's date on the wall clock of an IANA zone, for a
	// real-world calendar whose date follows the real one.
	TodayInZone(zone string) (year, month, day int, err error)
	CreateCalendarFromImport(ctx context.Context, campaignID string, ir *ImportResult, opts CreateCalendarFromImportOptions) (*Calendar, error)
	// GetPrimaryCalendarForViewer is "the campaign's calendar" for a caller
	// that can only follow one: the default, or when no calendar is marked
	// default, the first by sort order. Gated like GetCalendarForViewer, and
	// NotFound when the campaign has none or the viewer may not see it. The
	// fallback never picks a different calendar for a viewer who can't see
	// the default.
	GetPrimaryCalendarForViewer(ctx context.Context, campaignID string, v permissions.Viewer) (*Calendar, error)

	// Events. CreateEvent has no stored row to weigh a viewer against, so it
	// takes no Viewer: authorization for its one viewer-dependent decision
	// (may this caller author dm_only content) travels pre-resolved on
	// CreateEventInput.CanAuthorDmOnly, set by the handler from the request
	// viewer — see that field's doc comment. Every method below THIS point
	// takes a permissions.Viewer: an event on a calendar the viewer cannot
	// see, or an event the viewer cannot see itself, must answer identically
	// to one that doesn't exist — a write is not an exception to that (a
	// caller who cannot GET an event must not be able to PUT it either).
	// Visibility writes are further gated by who may AUTHOR dm_only content:
	// v.SkipsPerUserRules() is exactly campaigns.CanAuthorDmOnly()'s
	// condition when the caller's Viewer was built from cc.VisibilityRole()
	// (see handler.go's viewerFrom) — an Owner or a granted co-DM, never a
	// plain Scribe. visibility_rules and announced are gated the same way.
	CreateEvent(ctx context.Context, calendarID, campaignID string, input CreateEventInput) (*Event, error)
	// GetEventForViewer is GetEvent's viewer-aware sibling: it returns
	// NotFound (never the event) unless the event belongs to calendarID,
	// calendarID belongs to campaignID AND is itself visible to v, AND the
	// event is visible to v. Like ListEventsForMonth, a future event not yet
	// announced (dropUnannouncedFutureEvents) is not found for a player.
	GetEventForViewer(ctx context.Context, eventID, calendarID, campaignID string, v permissions.Viewer) (*Event, error)
	// EventPages lists the pages tied to an event (entity_event_links) that v
	// may see, by name. The event must pass GetEventForViewer's gates or this
	// answers NotFound; a page v may not see is left out.
	EventPages(ctx context.Context, eventID, calendarID, campaignID string, v permissions.Viewer) ([]EntityTieRef, error)
	// LinkEventPage ties a page of the same campaign to an event, and
	// UnlinkEventPage removes the tie (a no-op when there is none). Both are
	// gated like UpdateEvent: the calendar and the event must be visible to v.
	LinkEventPage(ctx context.Context, eventID, calendarID, campaignID, entityID string, v permissions.Viewer) error
	UnlinkEventPage(ctx context.Context, eventID, calendarID, campaignID, entityID string, v permissions.Viewer) error
	// ListEventsByIDsForViewer is GetEventForViewer for many ids in one
	// round of queries: the same calendar gate, event visibility, unannounced
	// and linked-entity redaction rules, with an event the viewer may not
	// see (or an unknown id, or one on another calendar) simply absent.
	// Results follow the order of eventIDs, duplicates collapsed. An
	// unreadable calendar is NotFound, as for the single read.
	ListEventsByIDsForViewer(ctx context.Context, calendarID, campaignID string, eventIDs []string, v permissions.Viewer) ([]Event, error)
	// GetCalendarNameForViewer returns just the calendar's name, gated like
	// GetCalendarForViewer but without eager-loading its sub-resources, for
	// display-only callers.
	GetCalendarNameForViewer(ctx context.Context, calendarID, campaignID string, v permissions.Viewer) (string, error)
	// ListEventsForMonth applies the same player filtering as
	// ListUpcomingEvents, including dropping future events not yet announced.
	ListEventsForMonth(ctx context.Context, calendarID, campaignID string, year, month int, v permissions.Viewer) ([]Event, error)
	// ListEraEventsForViewer returns the events dated within one era, as the
	// viewer may see that era (its end may be cleared, or the era withheld
	// entirely, by erasForPlayer) and filtered like ListEventsForMonth.
	// Oldest first, at most maxEraEvents; total counts every match.
	ListEraEventsForViewer(ctx context.Context, eraID int, calendarID, campaignID string, v permissions.Viewer) (events []Event, total int, err error)
	// ListEventIndexForViewer returns a compact calendar-wide event list
	// (id, name, date) for pickers that need events outside the loaded
	// months. It is filtered exactly like ListEraEventsForViewer: role and
	// per-user rules, unannounced future events and secret-era events are
	// dropped for a non-author. q narrows by case-insensitive name match;
	// the list is date-ordered and capped at maxEventIndex, truncated says
	// whether matches were left out.
	ListEventIndexForViewer(ctx context.Context, calendarID, campaignID, q string, v permissions.Viewer) (entries []EventIndexEntry, truncated bool, err error)
	// ListUpcomingEvents returns up to limit events on or after the
	// calendar's current date, chronological, viewer-filtered exactly like
	// ListEventsForMonth (SQL role filter + per-user visibility_rules +
	// hidden-entity-link redaction). Powers the "what's coming up" dashboard
	// and category-dashboard preview blocks (campaigns.dashCalendarPreview/
	// dashCalendarFull, entities.catCalendarPreview) and the calendar
	// preview's "Coming up" list — none of them are scoped to a single
	// month, unlike ListEventsForMonth. A repeating event appears once, at
	// its next date (withNextRepeats), never once per occurrence.
	ListUpcomingEvents(ctx context.Context, calendarID, campaignID string, limit int, v permissions.Viewer) ([]Event, error)
	UpdateEvent(ctx context.Context, eventID, calendarID, campaignID string, input UpdateEventInput, v permissions.Viewer) error
	DeleteEvent(ctx context.Context, eventID, calendarID, campaignID string, v permissions.Viewer) error
	// SetEventVisibility is the dm_only toggle's dedicated action endpoint;
	// its route already requires campaigns.CanAuthorDmOnly, but the check
	// is repeated here (v.SkipsPerUserRules()) rather than trusted blindly.
	SetEventVisibility(ctx context.Context, eventID, calendarID, campaignID string, input UpdateEventVisibilityInput, v permissions.Viewer) error
	// ListLookBack lists the rung events waiting to be answered
	// (look_back.go), filtered for v like a month read.
	ListLookBack(ctx context.Context, calendarID, campaignID string, v permissions.Viewer) (*LookBack, error)
	// SetLookedBack records the day the Director has looked back up to.
	SetLookedBack(ctx context.Context, calendarID, campaignID string, day DayDate) error
	// SetLookBackSettings turns that asking on or off for the calendar, and
	// chooses between as days pass and once a game night ends.
	SetLookBackSettings(ctx context.Context, calendarID, campaignID string, ask, atNightEnd bool) error
	// NightPlayed hears that a game night was marked played.
	NightPlayed(ctx context.Context, campaignID string) error

	// Repeat rules and "this one only" (service_recurrence.go). The override
	// writes are gated like editing the event (Scribe+ at the route, the
	// event visible to v); the preview is gated like a read and writes
	// nothing. ListOccurrenceOverrides is system-only, for the export.
	SetOccurrenceOverride(ctx context.Context, eventID, calendarID, campaignID string, occ DayDate, input OccurrenceOverrideInput, v permissions.Viewer) (*OccurrenceOverride, error)
	DeleteOccurrenceOverride(ctx context.Context, eventID, calendarID, campaignID string, occ DayDate, v permissions.Viewer) error
	PreviewRecurrence(ctx context.Context, calendarID, campaignID string, input RecurrencePreviewInput, v permissions.Viewer) (*RecurrencePreview, error)
	ListOccurrenceOverrides(ctx context.Context, calendarID, campaignID string, v permissions.Viewer) (map[string][]OccurrenceOverride, error)

	// Event kinds. Campaign-scoped (shared by every calendar in the
	// campaign, see EventKind's doc comment) — calendar structure, not
	// content a Player ever reads directly. Listing is Owner only;
	// creating, editing and deleting are CanAuthorDmOnly (Owner or a
	// granted co-Director), gated at the route (routes.go).
	ListEventKinds(ctx context.Context, campaignID string) ([]EventKind, error)
	CreateEventKind(ctx context.Context, campaignID string, input EventKindInput) (*EventKind, error)
	UpdateEventKind(ctx context.Context, kindID int, campaignID string, input UpdateEventKindInput) error
	DeleteEventKind(ctx context.Context, kindID int, campaignID string) error

	// Eras. Calendar structure, gated CanAuthorDmOnly (Owner or a granted
	// co-Director) at the route (routes.go), resolved through the calendar
	// the caller reached (GetEraByID itself is not calendar-scoped; this
	// service never calls it with an untrusted id without also checking the
	// result's CalendarID — see eraInCalendar).
	CreateEra(ctx context.Context, calendarID, campaignID string, input EraInput) (*Era, error)
	UpdateEra(ctx context.Context, eraID int, calendarID, campaignID string, input UpdateEraInput) error
	DeleteEra(ctx context.Context, eraID int, calendarID, campaignID string) error
	// SaveEraLook writes the calendar's era look and its eras' colours,
	// styles and feels at once (the Era look part of the calendar settings).
	// Owner only at the route, like the rest of the calendar settings.
	SaveEraLook(ctx context.Context, calendarID, campaignID string, look EraLook, eras []EraLookEra) error
	// SaveSunLook writes the calendar's sun: its kind of star and an
	// optional exact colour. Owner only, like the rest of the settings.
	SaveSunLook(ctx context.Context, calendarID, campaignID string, look SunLook) error

	// Moon. Calendar structure; the hidden flag is gated CanAuthorDmOnly
	// (Owner or a granted co-Director) at the route (routes.go).
	SetMoonHidden(ctx context.Context, moonID int, calendarID, campaignID string, hidden bool) error
	// SetMoonStrength sets how strongly the sky shows a moon's colour, 0 to
	// 1; nil returns it to the sky's default.
	SetMoonStrength(ctx context.Context, moonID int, calendarID, campaignID string, strength *float64) error
	// SetMoonLook sets a moon's colour and how strongly the sky shows it, as
	// the sky's hand controls save them. Owner only at the route, like the
	// sun's look.
	SetMoonLook(ctx context.Context, moonID int, calendarID, campaignID, color string, strength *float64) error
	// SetMoonPhase sets an existing moon's phase offset and colour, the two
	// a structure save leaves as stored. A real-time calendar's moons follow
	// the real sky, so they are refused.
	SetMoonPhase(ctx context.Context, moonID int, calendarID, campaignID string, offset float64, color string) error
	// MoonsForEntity lists the moons whose lore page is entityID, in every
	// calendar v may open and, for anyone who does not skip the per-user
	// layer, without hidden moons, each with tonight's phase name on its
	// calendar's current date. It does not judge whether v may see the
	// entity itself; the entity page asking has already shown it to them.
	MoonsForEntity(ctx context.Context, campaignID, entityID string, v permissions.Viewer) ([]EntityMoonRef, error)
	// PageTimeline lays the events that belong to entityID (its linked
	// events and its ties) on the campaign's calendar: the default one, else
	// the first. Each event passes every filter a month read applies for v,
	// so a player's line never holds what their calendar would not show;
	// hideDMOnly also drops Director-only events for everyone (the block's
	// own setting). NotFound when the campaign has no calendar v may open.
	// Like MoonsForEntity it does not judge whether v may see the page.
	PageTimeline(ctx context.Context, campaignID, entityID string, hideDMOnly bool, v permissions.Viewer) (*PageTimeline, error)

	// PreviewAnchorMove is a READ-ONLY preview of moving a real-anchored
	// calendar's anchor: it computes the day shift and up to three affected
	// sessions but writes nothing. Owner-only (see routes.go). No endpoint
	// writes the anchor.
	PreviewAnchorMove(ctx context.Context, calendarID, campaignID string, newAnchorYear, newAnchorMonth, newAnchorDay int, newRealDate time.Time) (*AnchorMovePreview, error)

	// PreviewStructureEdit and ApplyStructureEdit are the owner's structure
	// editor for an existing calendar (structure_edit.go): months, weekdays,
	// the leap rule, moons and seasons. Preview writes nothing; Apply
	// recomputes the same plan, refuses a stale fingerprint with a
	// Conflict (returning the fresh preview), and writes everything in one
	// transaction. Owner-only at the route. A calendar that follows the
	// real-world date is refused (its months are the Gregorian ones).
	PreviewStructureEdit(ctx context.Context, calendarID, campaignID string, edit StructureEdit) (*StructurePreview, error)
	ApplyStructureEdit(ctx context.Context, calendarID, campaignID, fingerprint string, edit StructureEdit) (*StructurePreview, error)

	// --- Bulk structure writers ---
	//
	// SetMonths/SetWeekdays/SetMoons/SetSeasons replace a calendar's whole
	// list for that sub-resource in one call. They exist for the campaign
	// import path (calendarImportAdapter, internal/app/export_adapters.go),
	// which has no stored row per item to update the way
	// CreateEra/CreateEventKind do. A calendar file or preset goes through
	// CalendarRepository.ApplyImport instead, and the owner's structure
	// editor through ApplyStructureEdit above. No HTTP route calls these; a
	// handler that starts to must gate them itself.
	SetMonths(ctx context.Context, calendarID, campaignID string, months []MonthInput) error
	SetWeekdays(ctx context.Context, calendarID, campaignID string, weekdays []WeekdayInput) error
	SetMoons(ctx context.Context, calendarID, campaignID string, moons []MoonInput) error
	SetSeasons(ctx context.Context, calendarID, campaignID string, seasons []Season) error
	// SetCycles/SetFestivals/SetWeather are the same bulk-replace shape as
	// the four above, giving the campaign-backup importer a service-level
	// caller for the repository side (CalendarRepository.SetCycles/
	// SetFestivals, WeatherRepository.Set) from outside this package.
	SetCycles(ctx context.Context, calendarID, campaignID string, cycles []CycleInput) error
	SetFestivals(ctx context.Context, calendarID, campaignID string, festivals []FestivalInput) error
	SetWeather(ctx context.Context, calendarID, campaignID string, input WeatherInput) error

	// Day weather: one reading per calendar day. ListDayWeather gives a
	// Player only days up to the calendar's today (future weather is the
	// Director's alone); an Owner or co-Director sees every day. The writes
	// are gated CanAuthorDmOnly at the route (routes.go).
	ListDayWeather(ctx context.Context, calendarID, campaignID string, year, month int, v permissions.Viewer) ([]DayWeather, error)
	SetDayWeather(ctx context.Context, calendarID, campaignID string, days []DayWeatherInput) error
	ClearDayWeather(ctx context.Context, calendarID, campaignID string, dates []DayDate) error
	// LockDayWeather sets or clears the lock on days that already hold a
	// reading and returns how many changed. A locked day is skipped by
	// generated writes; a painted write clears the lock.
	LockDayWeather(ctx context.Context, calendarID, campaignID string, dates []DayDate, locked bool) (int, error)
	// The sky the Director shows everyone for a while (sky_show.go).
	SkyShowChoices(ctx context.Context, calendarID, campaignID string) (*SkyShowChoices, error)
	StartSkyShow(ctx context.Context, calendarID, campaignID string, in SkyShowInput) (string, *SkyNow, error)
	KeepSkyShow(ctx context.Context, calendarID, campaignID, id string) error
	StopSkyShow(ctx context.Context, calendarID, campaignID, id string) error
	// ListWeatherForecast is the blurred outlook players are shown for the
	// days after the calendar's today. Empty when forecasts are off.
	ListWeatherForecast(ctx context.Context, calendarID, campaignID string, v permissions.Viewer) ([]ForecastEntry, error)

	// Weather settings: the world's climate and how long weather lasts.
	// Get never returns nil (defaults when unset); Set validates and
	// stores.
	GetWeatherSettings(ctx context.Context, calendarID, campaignID string, v permissions.Viewer) (*WeatherSettings, error)
	SetWeatherSettings(ctx context.Context, calendarID, campaignID string, s WeatherSettings) error

	// ListAllEventsForCalendar returns every event for a calendar with no
	// role or per-user visibility filter — a bulk, unredacted read for
	// SYSTEM-ONLY callers that apply their own gating afterward: the
	// campaign export walk (calendarExportAdapter) and the Director-only AI
	// export (aiexport.CalendarLister). v must be a permissions.SystemViewer
	// (ADR-049); any other viewer is refused, since nothing here re-checks
	// per-event visibility the way ListEventsForMonth's SQL role filter +
	// filterEventsByUser do — a caller that isn't declaring system trust
	// must not get the unfiltered list.
	ListAllEventsForCalendar(ctx context.Context, calendarID, campaignID string, v permissions.Viewer) ([]Event, error)

	// SearchCalendarEvents implements entities.CalendarSearcher (wired from
	// internal/app/routes.go): campaign-wide calendar-event search results
	// for the global quick-search popup. Role-only picker convention,
	// matching CalendarEventLister's shape in
	// internal/plugins/timeline/service.go: the interface carries no
	// per-request user id, so a calendar's own visibility_rules allow/deny
	// list is not evaluated — only role-level dm_only gating, at both the
	// calendar (ListCalendars already filters those out) and each event
	// (EventRepository.SearchEvents' own SQL role filter).
	SearchCalendarEvents(ctx context.Context, campaignID, query string, role int) ([]map[string]string, error)

	// ListEventsForCalendar and ListErasForCalendar back timeline's calendar
	// selector, event picker and era bands (internal/app/routes.go's
	// calendarEventListerAdapter/calendarEraListerAdapter). Both are
	// campaign-scoped: a calendar id from a different campaign, or one the
	// role cannot see, answers with an empty slice, never an error.
	// ListEventsForCalendar filters dm_only events like every other
	// role-only read here. ListErasForCalendar answers only an Owner or
	// co-DM, because it returns eras unfiltered: a secret era and the
	// Director's notes are in it. The calendar read filters them instead.
	ListEventsForCalendar(ctx context.Context, campaignID, calendarID string, role int) ([]Event, error)
	ListErasForCalendar(ctx context.Context, campaignID, calendarID string, role int) ([]Era, error)
}

// calendarService is the concrete CalendarService.
type calendarService struct {
	calRepo     CalendarRepository
	eventRepo   EventRepository
	kindRepo    EventKindRepository
	weatherRepo WeatherRepository
	entityGate  EntityVisibilityGate
	gameNights  GameNightsAffectedByAnchorMove
	publisher   CalendarEventPublisher
	monthRemap  MonthRemapper
	rollRepo    EventRollRepository
	batchRepo   EventBatchRepository
	markRepo    MoonMarkRepository
	revealRepo  MoonRevealRepository
	rollTables  RollTableSource
	// placeRepo and places give each place with a climate its own weather
	// (place_weather.go); both nil leaves the calendar one weather.
	placeRepo PlaceWeatherRepository
	places    PlaceDirectory
	// dayMoves hears the main calendar's day move on (day_moves.go).
	dayMoves DayMoveListener
	// forecastKey keys the players' weather forecast blur; see
	// weather_forecast.go.
	forecastKey []byte
	// skyShows is what "Show it now" has on (sky_show.go).
	skyShows *skyShows
}

// NewCalendarService constructs a CalendarService over the four
// repositories.
func NewCalendarService(calRepo CalendarRepository, eventRepo EventRepository, kindRepo EventKindRepository, weatherRepo WeatherRepository) CalendarService {
	return &calendarService{calRepo: calRepo, eventRepo: eventRepo, kindRepo: kindRepo, weatherRepo: weatherRepo,
		forecastKey: randomForecastKey(), skyShows: newSkyShows()}
}

// SetForecastSecret keys the players' weather forecast from the site secret,
// so forecasts stay the same across restarts. Reached via a type assertion
// like the setters below. An empty secret, or one the key derivation
// refuses, keeps the random key the service started with.
func (s *calendarService) SetForecastSecret(siteSecret string) {
	if siteSecret == "" {
		return
	}
	if k, err := deriveForecastKey(siteSecret); err == nil {
		s.forecastKey = k
	}
}

// SetEntityVisibilityGate injects the entity-visibility check used to blank
// an event's linked-entity fields for a viewer who cannot separately see
// that entity (ADR-055 rule 3). Reached via a type assertion at wiring time
// (see app/routes.go), the same pattern maps.MapService's
// SetEntityVisibilityGate uses, so the CalendarService interface itself
// stays unchanged for callers that don't need it (tests, mocks).
func (s *calendarService) SetEntityVisibilityGate(g EntityVisibilityGate) { s.entityGate = g }

// SetGameNightsAffectedByAnchorMove injects the sessions-plugin lookup
// PreviewAnchorMove uses to name affected game nights. Same optional,
// nil-safe wiring pattern as SetEntityVisibilityGate above: unset, the
// preview still works, just with an empty Affected list. Production wiring
// (internal/app/routes.go) always sets it; a preview with it unset would
// understate the warning, so the anchor-move write must not run unwired.
func (s *calendarService) SetGameNightsAffectedByAnchorMove(g GameNightsAffectedByAnchorMove) {
	s.gameNights = g
}

// SetMonthRemapper injects the call ApplyStructureEdit makes after a
// successful save, which moves the game nights and timeline events that hold
// dates of this calendar. Optional wiring like the setters above.
func (s *calendarService) SetMonthRemapper(r MonthRemapper) { s.monthRemap = r }

// --- Cross-campaign / cross-calendar scoping (no cross-tenant reach) ---

// calendarInCampaign loads a calendar and confirms it belongs to campaignID,
// collapsing "doesn't exist" and "exists in a different campaign" into the
// exact same NotFound message — a wrong-campaign id must look identical to a
// missing one, or its existence becomes an oracle for a prober. This is the
// one gate every calendar-, event-, era- and moon-scoped method below calls
// first. It does NOT check visibility — see calendarVisibleToViewer for
// that; callers that reach content through a Viewer must check both.
func (s *calendarService) calendarInCampaign(ctx context.Context, calendarID, campaignID string) (*Calendar, error) {
	cal, err := s.calRepo.GetByID(ctx, calendarID)
	if err != nil {
		// CalendarRepository.GetByID already returns apperror.NewNotFound
		// when the row is missing; anything else is a real infra error.
		return nil, err
	}
	if cal.CampaignID != campaignID {
		return nil, apperror.NewNotFound("calendar not found")
	}
	return cal, nil
}

// calendarInCampaignForViewer is calendarInCampaign plus the visibility
// check: a calendar the viewer cannot see (dm_only, or excluded by its own
// visibility_rules) answers exactly like a missing one, for every event/era
// read or write reached through it — a hidden calendar's events must never
// be reachable just because the calendar id and campaign id are otherwise
// valid.
func (s *calendarService) calendarInCampaignForViewer(ctx context.Context, calendarID, campaignID string, v permissions.Viewer) (*Calendar, error) {
	cal, err := s.calendarInCampaign(ctx, calendarID, campaignID)
	if err != nil {
		return nil, err
	}
	if !calendarVisibleToViewer(*cal, v) {
		return nil, apperror.NewNotFound("calendar not found")
	}
	return cal, nil
}

// --- Visibility (ADR-049): the one predicate behind every calendar/event
// decision in this package, mirroring timeline's canUserView/
// timelineVisibleToViewer so list and single-item reads can't drift apart. ---

// canUserView resolves a visibility ("everyone"/"dm_only") + optional
// per-user rules JSON against v. Callers that already know v skips the
// per-user layer (SkipsPerUserRules) should short-circuit before calling
// this; it re-derives the dm_only half itself too, since some callers (a
// direct by-id fetch with no SQL role filter) reach it without that
// short-circuit.
func canUserView(visibility string, visRulesJSON *string, v permissions.Viewer) bool {
	if visibility == "dm_only" && !permissions.CanSeeDmOnly(v.Role()) {
		return false
	}
	return ParseVisibilityRules(visRulesJSON).Allows(v.UserID())
}

// calendarVisibleToViewer is the one predicate behind every calendar
// visibility decision. filterCalendarsByUser's per-row filter and every
// single-item lookup both call it.
func calendarVisibleToViewer(cal Calendar, v permissions.Viewer) bool {
	if v.SkipsPerUserRules() {
		return true
	}
	return canUserView(cal.Visibility, cal.VisibilityRules, v)
}

// filterCalendarsByUser applies the per-user visibility layer to a calendar
// slice. Compacts in place (cals[:0]) — the caller's backing array is
// mutated and must not be read again.
func filterCalendarsByUser(cals []Calendar, v permissions.Viewer) []Calendar {
	filtered := cals[:0]
	for _, c := range cals {
		if calendarVisibleToViewer(c, v) {
			if !permissions.ReadsAudience(v.Role(), v.UserID()) {
				c.VisibilityRules = nil
			}
			filtered = append(filtered, c)
		}
	}
	return filtered
}

// eventVisibleToViewer is the one predicate behind every event visibility
// decision, mirroring calendarVisibleToViewer.
func eventVisibleToViewer(evt Event, v permissions.Viewer) bool {
	if v.SkipsPerUserRules() {
		return true
	}
	return canUserView(evt.Visibility, evt.VisibilityRules, v)
}

// filterEventsByUser applies the per-user visibility layer to an event
// slice already SQL-role-filtered for dm_only (see ListEventsForMonth):
// this only needs to catch the per-user visibility_rules layer SQL can't
// see, but re-checks dm_only too since it costs nothing and keeps the
// predicate identical to the single-item path.
func filterEventsByUser(events []Event, v permissions.Viewer) []Event {
	if v.SkipsPerUserRules() {
		return events
	}
	filtered := events[:0]
	for _, e := range events {
		if eventVisibleToViewer(e, v) {
			filtered = append(filtered, e)
		}
	}
	return filtered
}

// filterMoonsForViewer cuts cal's moons to what a viewer that does not skip
// the per-user layer may see: a hidden moon only if a reveal has begun (as
// Calendar.moonForPlayer), and a manual moon's marks only as shown. GetMoons
// returns every moon regardless of caller (see its doc comment); this is
// the one place that narrows it for players. cal supplies the current date.
func filterMoonsForViewer(cal *Calendar, moons []Moon, v permissions.Viewer) []Moon {
	if v.SkipsPerUserRules() {
		return moons
	}
	filtered := moons[:0]
	for _, m := range moons {
		if pm, ok := cal.moonForPlayer(m); ok {
			filtered = append(filtered, pm)
		}
	}
	return filtered
}

// redactHiddenEntityLinks clears the Director's bell (AskAfter) on every
// event, and blanks EntityID/EntityName/EntityIcon/EntityColor on any event
// whose linked entity the viewer isn't separately permitted to
// see, mirroring maps.ListMarkers's identical treatment of a marker's linked
// entity. Owners/co-DMs/system callers are unfiltered. If the gate was never
// wired (a construction bug, not a policy outcome), this fails CLOSED —
// every linked entity is blanked — rather than leaking a name because
// nothing was configured to check it.
func (s *calendarService) redactHiddenEntityLinks(ctx context.Context, campaignID string, events []Event, v permissions.Viewer) error {
	if v.SkipsPerUserRules() {
		return nil
	}
	for i := range events {
		events[i].AskAfter = false
	}
	ids := make([]string, 0, len(events))
	seen := make(map[string]bool, len(events))
	for _, e := range events {
		if e.EntityID == nil || *e.EntityID == "" || seen[*e.EntityID] {
			continue
		}
		seen[*e.EntityID] = true
		ids = append(ids, *e.EntityID)
	}
	if len(ids) == 0 {
		return nil
	}

	var viewable map[string]bool
	if s.entityGate == nil {
		slog.Error("calendar: entity visibility gate not configured; blanking all linked entity names",
			slog.String("campaign_id", campaignID))
		viewable = map[string]bool{}
	} else {
		var err error
		viewable, err = s.entityGate.FilterViewableEntityIDs(ctx, campaignID, ids, v.Role(), v.UserID())
		if err != nil {
			return fmt.Errorf("filter viewable event entities: %w", err)
		}
	}

	for i := range events {
		e := &events[i]
		if e.EntityID == nil || *e.EntityID == "" {
			continue
		}
		if !viewable[*e.EntityID] {
			// Blank the ID too, not just the name/icon: a bare id still
			// tells the viewer a specific hidden entity exists.
			e.EntityID = nil
			e.EntityName = ""
			e.EntityIcon = ""
			e.EntityColor = ""
		}
	}
	return nil
}

// canChangeVisibility decides whether a present visibility write may
// proceed: an author (v.SkipsPerUserRules(), see the CalendarService doc
// comment on why that's the correct test) may set it to anything; anyone
// else may only "change" it to the value already stored — which is not a
// change at all, so it is silently treated as a no-op rather than either
// rewritten or refused. Anything else — a genuine attempted change by a
// non-author — is a 403, never a silent rewrite.
//
// visibility_rules (the per-user allow/deny list) and announced are the
// Director's too: buildValidatedEvent refuses them on create and
// UpdateEvent on edit, so a Scribe's event reaches every player.
func canChangeVisibility(v permissions.Viewer, newVisibility, storedVisibility string) error {
	if v.SkipsPerUserRules() || newVisibility == storedVisibility {
		return nil
	}
	return apperror.NewForbidden("only the campaign owner or a granted co-DM may change this event's visibility")
}

// --- Calendars ---

// CreateCalendar creates a bare calendar with no months, weekdays or moons;
// CreateCalendarFromImport creates one with its structure. Mode defaults to
// fantasy; the day/hour/minute/second geometry defaults to a standard
// 24/60/60 day when the caller leaves it zero.
func (s *calendarService) CreateCalendar(ctx context.Context, campaignID string, input CreateCalendarInput) (*Calendar, error) {
	if err := apperror.ValidateRequired("name", input.Name); err != nil {
		return nil, err
	}
	if err := apperror.ValidateStringLength("name", input.Name, apperror.MaxNameLength); err != nil {
		return nil, err
	}
	mode := input.Mode
	if mode == "" {
		mode = ModeFantasy
	}
	if mode != ModeFantasy && mode != ModeRealLife {
		return nil, apperror.NewValidation("mode must be \"" + ModeFantasy + "\" or \"" + ModeRealLife + "\"")
	}
	hoursPerDay := input.HoursPerDay
	if hoursPerDay == 0 {
		hoursPerDay = 24
	}
	minutesPerHour := input.MinutesPerHour
	if minutesPerHour == 0 {
		minutesPerHour = 60
	}
	secondsPerMinute := input.SecondsPerMinute
	if secondsPerMinute == 0 {
		secondsPerMinute = 60
	}
	if hoursPerDay < 0 || minutesPerHour < 0 || secondsPerMinute < 0 {
		return nil, apperror.NewValidation("hours_per_day, minutes_per_hour and seconds_per_minute must not be negative")
	}
	if err := validateOptionalText("description", input.Description, apperror.MaxDescriptionLength); err != nil {
		return nil, err
	}
	if err := validateOptionalText("epoch_name", input.EpochName, maxEpochNameLength); err != nil {
		return nil, err
	}
	visibility := input.Visibility
	if visibility == "" {
		visibility = "everyone"
	}
	if visibility != "everyone" && visibility != "dm_only" {
		return nil, apperror.NewValidation("visibility must be \"everyone\" or \"dm_only\"")
	}
	if err := validateVisibilityRulesJSON(input.VisibilityRules); err != nil {
		return nil, err
	}

	cal := &Calendar{
		ID:               generateID(),
		CampaignID:       campaignID,
		Mode:             mode,
		Name:             input.Name,
		Description:      input.Description,
		EpochName:        input.EpochName,
		CurrentYear:      input.CurrentYear,
		HoursPerDay:      hoursPerDay,
		MinutesPerHour:   minutesPerHour,
		SecondsPerMinute: secondsPerMinute,
		LeapYearEvery:    input.LeapYearEvery,
		LeapYearOffset:   input.LeapYearOffset,
		Visibility:       visibility,
		VisibilityRules:  input.VisibilityRules,
	}
	// A campaign's first calendar is its default: the readers that follow
	// "the campaign's calendar" (header clock, Coming up, skybox) find
	// nothing until one is marked, and a new owner has no reason to look
	// for the "Make default" button.
	existing, err := s.calRepo.GetDefaultByCampaignID(ctx, campaignID)
	if err != nil {
		return nil, fmt.Errorf("create calendar: find default: %w", err)
	}
	cal.IsDefault = existing == nil
	if err := s.calRepo.Create(ctx, cal); err != nil {
		return nil, fmt.Errorf("create calendar: %w", err)
	}
	return cal, nil
}

// GetCalendarForViewer returns a calendar with its sub-resources, gated by
// campaign membership and visibility (see the interface doc comment).
func (s *calendarService) GetCalendarForViewer(ctx context.Context, calendarID, campaignID string, v permissions.Viewer) (*Calendar, error) {
	cal, err := s.calendarInCampaignForViewer(ctx, calendarID, campaignID, v)
	if err != nil {
		return nil, err
	}
	return s.finishCalendarForViewer(ctx, cal, v)
}

// GetDefaultCalendarForViewer returns the campaign's default calendar with
// its sub-resources, gated the same way as GetCalendarForViewer (see the
// interface doc comment). Shares finishCalendarForViewer with it so the two
// entry points — "this calendar id" and "whichever calendar is default" —
// can never load or filter sub-resources differently.
func (s *calendarService) GetDefaultCalendarForViewer(ctx context.Context, campaignID string, v permissions.Viewer) (*Calendar, error) {
	cal, err := s.calRepo.GetDefaultByCampaignID(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	if cal == nil || cal.CampaignID != campaignID || !calendarVisibleToViewer(*cal, v) {
		return nil, apperror.NewNotFound("calendar not found")
	}
	return s.finishCalendarForViewer(ctx, cal, v)
}

// finishCalendarForViewer eager-loads cal's sub-resources and applies the
// viewer-gated filtering (event kinds removed, hidden moons and secret eras
// taken out) that every "one calendar, for this viewer" read needs. Callers
// have already resolved cal and checked visibility.
func (s *calendarService) finishCalendarForViewer(ctx context.Context, cal *Calendar, v permissions.Viewer) (*Calendar, error) {
	if err := s.loadSubresources(ctx, cal); err != nil {
		return nil, err
	}
	// Event reveals are worked out before the player copy is cut from them.
	if err := s.resolveMoonReveals(ctx, cal); err != nil {
		return nil, err
	}
	if !v.SkipsPerUserRules() {
		// Event kinds are calendar STRUCTURE (see .ai/conventions.md's
		// permission table); a Player never learns of them through the
		// calendar read either. Moons and eras are content:
		// only hidden moons, eras still hidden until they begin, and the
		// Director's own era notes are taken out.
		cal.EventKinds = nil
		cal.Moons = filterMoonsForViewer(cal, cal.Moons, v)
		cal.Eras = erasForPlayer(cal)
		s.partyCurrentWeather(ctx, cal)
	}
	if !permissions.ReadsAudience(v.Role(), v.UserID()) {
		cal.VisibilityRules = nil
	}
	if err := s.redactEraLore(ctx, cal.CampaignID, cal.Eras, v); err != nil {
		return nil, err
	}
	if err := s.redactMoonLore(ctx, cal.CampaignID, cal.Moons, v); err != nil {
		return nil, err
	}
	land, climate := s.skyLand(ctx, cal, v)
	cal.SkyLand, cal.SkySeasons = land, cal.skySeasons(climate)
	cal.SkyPlace = s.skyPlace(ctx, cal, v)
	cal.SkyNow = s.skyShows.get(cal.ID)
	return cal, nil
}

// erasForPlayer is what a viewer below the Director sees of cal.Eras
// (loaded unfiltered, Months too): an era still secret (Calendar.
// EraIsSecret) is left out whole, every Director's note is dropped, and an
// era that ends where a secret one begins has its end cleared, so the
// player sees it carry on through the secret era's months rather than a
// gap that gives the secret away.
func erasForPlayer(cal *Calendar) []Era {
	var secret []Era
	out := make([]Era, 0, len(cal.Eras))
	for _, e := range cal.Eras {
		if cal.EraIsSecret(&e) {
			secret = append(secret, e)
			continue
		}
		e.DMNote = nil
		out = append(out, e)
	}
	for i := range out {
		e := &out[i]
		if e.EndYear == nil {
			continue
		}
		end := eraEndDay(cal, e)
		for j := range secret {
			sec := &secret[j]
			start := cal.AbsoluteDay(sec.StartYear, sec.StartMonth, sec.StartDay)
			if end >= start-1 && (sec.EndYear == nil || end <= eraEndDay(cal, sec)) {
				e.EndYear, e.EndMonth, e.EndDay = nil, nil, nil
				break
			}
		}
	}
	return out
}

// eraEndDay is an ended era's last day on the AbsoluteDay counter; an end
// year with no month/day is the whole year (Era.ContainsDate's reading).
func eraEndDay(cal *Calendar, e *Era) int {
	if e.EndMonth == nil || e.EndDay == nil {
		return cal.AbsoluteDay(*e.EndYear+1, 1, 1) - 1
	}
	return cal.AbsoluteDay(*e.EndYear, *e.EndMonth, *e.EndDay)
}

// redactEraLore blanks an era's lore page (id and name) for a viewer who
// may not see that page, the same treatment redactHiddenEntityLinks gives
// an event's page, and fails closed the same way when no gate is wired.
func (s *calendarService) redactEraLore(ctx context.Context, campaignID string, eras []Era, v permissions.Viewer) error {
	var ids []string
	for _, e := range eras {
		if e.LoreEntityID != nil && *e.LoreEntityID != "" {
			ids = append(ids, *e.LoreEntityID)
		}
	}
	viewable, err := s.viewableLorePages(ctx, campaignID, ids, v, "era")
	if err != nil || viewable == nil {
		return err
	}
	for i := range eras {
		e := &eras[i]
		if e.LoreEntityID != nil && !viewable[*e.LoreEntityID] {
			e.LoreEntityID = nil
			e.LoreEntityName = ""
		}
	}
	return nil
}

// redactMoonLore is redactEraLore for a moon's lore page: a moon the viewer
// may see can still point at a page they may not.
func (s *calendarService) redactMoonLore(ctx context.Context, campaignID string, moons []Moon, v permissions.Viewer) error {
	var ids []string
	for _, m := range moons {
		if m.LoreEntityID != nil && *m.LoreEntityID != "" {
			ids = append(ids, *m.LoreEntityID)
		}
	}
	viewable, err := s.viewableLorePages(ctx, campaignID, ids, v, "moon")
	if err != nil || viewable == nil {
		return err
	}
	for i := range moons {
		m := &moons[i]
		if m.LoreEntityID != nil && !viewable[*m.LoreEntityID] {
			m.LoreEntityID = nil
			m.LoreEntityName = ""
		}
	}
	return nil
}

// viewableLorePages answers which of the lore page ids this viewer may see.
// A nil map means nothing needs blanking (the viewer skips the per-user
// layer, or there are no ids); a non-nil map is the allow-list, empty when
// no entity gate is wired so the pages fail closed. kind only names the
// owner of the pages in the log line.
func (s *calendarService) viewableLorePages(ctx context.Context, campaignID string, ids []string, v permissions.Viewer, kind string) (map[string]bool, error) {
	if v.SkipsPerUserRules() || len(ids) == 0 {
		return nil, nil
	}
	if s.entityGate == nil {
		slog.Error("calendar: entity visibility gate not configured; blanking all "+kind+" lore pages",
			slog.String("campaign_id", campaignID))
		return map[string]bool{}, nil
	}
	viewable, err := s.entityGate.FilterViewableEntityIDs(ctx, campaignID, ids, v.Role(), v.UserID())
	if err != nil {
		return nil, fmt.Errorf("filter viewable %s lore pages: %w", kind, err)
	}
	if viewable == nil {
		viewable = map[string]bool{}
	}
	return viewable, nil
}

// dropSecretEraEvents removes events dated inside an era still hidden from
// players (Calendar.EraIsSecret), so a player cannot learn of the era from
// what happens in it. An event is judged by its own date: a repeating event
// that began before the era keeps its dates, as the era's predecessor
// seems to carry on. Callers that skip per-user rules never call this.
func (s *calendarService) dropSecretEraEvents(ctx context.Context, cal *Calendar, events []Event) ([]Event, error) {
	if len(events) == 0 {
		return events, nil
	}
	eras, err := s.calRepo.GetEras(ctx, cal.ID)
	if err != nil {
		return nil, fmt.Errorf("load eras: %w", err)
	}
	probe := *cal
	probe.Eras = eras
	kept := events[:0]
	for _, e := range events {
		if !probe.InSecretEra(e.Year, e.Month, e.Day) {
			kept = append(kept, e)
		}
	}
	return kept, nil
}

// errDateUnusable is the only thing a refused write says. It must not mention
// eras or hiding: the refusal would otherwise confirm to a Scribe that a
// hidden era covers the date.
const errDateUnusable = "That date can't be used."

// refuseSecretEraDate refuses a save dated inside an era still hidden from
// players when the writer is subject to per-user rules (a Scribe). Such a
// writer could never read the event back (dropSecretEraEvents), so accepting
// it would both strand their own event and hint at the hidden era. Authors
// (SkipsPerUserRules) are unaffected. The zero Viewer is subject to the rule,
// so callers must pass the real writer.
func (s *calendarService) refuseSecretEraDate(ctx context.Context, cal *Calendar, evt *Event, v permissions.Viewer) error {
	if v.SkipsPerUserRules() {
		return nil
	}
	eras, err := s.calRepo.GetEras(ctx, cal.ID)
	if err != nil {
		return fmt.Errorf("load eras: %w", err)
	}
	probe := *cal
	probe.Eras = eras
	if probe.InSecretEra(evt.Year, evt.Month, evt.Day) {
		return apperror.NewValidation(errDateUnusable)
	}
	return nil
}

// hideFromPlayer is every "not yet knowable" filter an event read applies
// for v: unannounced future events, then events in a secret era. Authors
// (v.SkipsPerUserRules) get events back unchanged. It is the only place
// those filters are composed, so a read cannot apply one and forget the
// other; TestEventReads_HideNotYetKnowableEvents pins every read to it.
func (s *calendarService) hideFromPlayer(ctx context.Context, cal *Calendar, campaignID string, events []Event, v permissions.Viewer) ([]Event, error) {
	if v.SkipsPerUserRules() {
		return events, nil
	}
	events, err := s.dropUnannouncedFutureEvents(ctx, cal, campaignID, events, canEditEvents(v))
	if err != nil {
		return nil, err
	}
	events, err = s.dropSecretEraEvents(ctx, cal, events)
	if err != nil {
		return nil, err
	}
	if !permissions.ReadsAudience(v.Role(), v.UserID()) {
		for i := range events {
			events[i].VisibilityRules = nil
		}
	}
	return s.dropHiddenMoonIDs(ctx, cal, events)
}

// dropHiddenMoonIDs takes the ids of moons hidden from players out of each
// event payload's moons list. The id alone tells a player the moon exists, so
// it goes even though no name travels with it. It stays only where a reveal
// has already shown players that moon on one of the event's own days: they
// have seen what the event does to it, and without the id their sky would
// draw the revealed moon as an ordinary one. Events are copied, never
// edited in place, and a payload with no moons is returned as it was.
func (s *calendarService) dropHiddenMoonIDs(ctx context.Context, cal *Calendar, events []Event) ([]Event, error) {
	named := false
	for _, e := range events {
		if e.Payload != nil && strings.Contains(*e.Payload, `"moons"`) {
			named = true
			break
		}
	}
	if !named {
		return events, nil
	}
	// Some readers pass a bare calendar; reveals and repeats can't be counted
	// without its months, weekdays and seasons.
	probe := *cal
	if err := s.loadRuleGeometry(ctx, &probe); err != nil {
		return nil, err
	}
	visible := make(map[int]bool, len(probe.Moons))
	revealed := false
	for i := range probe.Moons {
		visible[probe.Moons[i].ID] = !probe.Moons[i].HiddenFromPlayers
		revealed = revealed || (probe.Moons[i].HiddenFromPlayers && len(probe.Moons[i].Reveals) > 0)
	}
	var seen map[string]map[int]bool
	if revealed && probe.hasCurrentDate() {
		var err error
		if seen, err = s.moonsSeenOnEvents(ctx, &probe, events, visible); err != nil {
			return nil, err
		}
	}
	out := make([]Event, len(events))
	copy(out, events)
	for i := range out {
		if out[i].Payload == nil {
			continue
		}
		keep := visible
		if more := seen[out[i].ID]; len(more) > 0 {
			keep = make(map[int]bool, len(visible))
			for id, ok := range visible {
				keep[id] = ok || more[id]
			}
		}
		out[i].Payload = payloadKeepingMoons(out[i].Payload, keep)
	}
	return out, nil
}

// moonsSeenOnEvents finds, by event id, the hidden moons an event's payload
// names that a reveal has already shown players on a day of that event, up to
// the calendar's current date. cal carries its moons with their reveals.
func (s *calendarService) moonsSeenOnEvents(ctx context.Context, cal *Calendar, events []Event, visible map[int]bool) (map[string]map[int]bool, error) {
	var asked []Event
	for _, e := range events {
		for _, id := range payloadMoons(e.Payload) {
			if !visible[id] {
				asked = append(asked, e)
				break
			}
		}
	}
	if len(asked) == 0 {
		return nil, nil
	}
	if err := s.resolveMoonReveals(ctx, cal); err != nil {
		return nil, err
	}
	x, err := s.expanderFor(ctx, cal, asked)
	if err != nil {
		return nil, err
	}
	today, todayAbs := cal.currentDate(), cal.CurrentDayIndex()
	out := map[string]map[int]bool{}
	for i := range asked {
		days, _ := eventRevealSpans(x, &asked[i], today)
		for _, id := range payloadMoons(asked[i].Payload) {
			for m := range cal.Moons {
				if cal.Moons[m].ID != id || !spansMeetBy(cal.Moons[m].revealSpans, days, todayAbs) {
					continue
				}
				if out[asked[i].ID] == nil {
					out[asked[i].ID] = map[int]bool{}
				}
				out[asked[i].ID][id] = true
			}
		}
	}
	return out, nil
}

// loadSubresources eager-loads every sub-resource onto cal, unfiltered.
// Viewer-gating (filtering Eras and Moons, stripping EventKinds) is the
// caller's job — see GetCalendarForViewer.
func (s *calendarService) loadSubresources(ctx context.Context, cal *Calendar) error {
	var err error
	if cal.Months, err = s.calRepo.GetMonths(ctx, cal.ID); err != nil {
		return fmt.Errorf("load months: %w", err)
	}
	if cal.Weekdays, err = s.calRepo.GetWeekdays(ctx, cal.ID); err != nil {
		return fmt.Errorf("load weekdays: %w", err)
	}
	if err = s.loadMoons(ctx, cal); err != nil {
		return fmt.Errorf("load moons: %w", err)
	}
	if cal.Seasons, err = s.calRepo.GetSeasons(ctx, cal.ID); err != nil {
		return fmt.Errorf("load seasons: %w", err)
	}
	if cal.Eras, err = s.calRepo.GetEras(ctx, cal.ID); err != nil {
		return fmt.Errorf("load eras: %w", err)
	}
	if cal.EventKinds, err = s.kindRepo.List(ctx, cal.CampaignID); err != nil {
		return fmt.Errorf("load event kinds: %w", err)
	}
	if cal.Cycles, err = s.calRepo.GetCycles(ctx, cal.ID); err != nil {
		return fmt.Errorf("load cycles: %w", err)
	}
	if cal.Festivals, err = s.calRepo.GetFestivals(ctx, cal.ID); err != nil {
		return fmt.Errorf("load festivals: %w", err)
	}
	weather, err := s.weatherRepo.Get(ctx, cal.ID)
	if err != nil {
		return fmt.Errorf("load weather: %w", err)
	}
	cal.Weather = weather
	if weather != nil && ownKind(weather.PresetID) {
		weather.Look = s.kindLooks(ctx, cal.ID)[*weather.PresetID]
	}
	return nil
}

// loadCalendarGeometry loads just enough of a calendar to drive
// Event.OccursOn / MonthDays / WeekLength (Months + Weekdays), for
// ListEventsForMonth's recurrence placement — cheaper than
// loadSubresources's full eager-load, which this doesn't need.
func (s *calendarService) loadCalendarGeometry(ctx context.Context, cal *Calendar) error {
	var err error
	if cal.Months, err = s.calRepo.GetMonths(ctx, cal.ID); err != nil {
		return fmt.Errorf("load months: %w", err)
	}
	if cal.Weekdays, err = s.calRepo.GetWeekdays(ctx, cal.ID); err != nil {
		return fmt.Errorf("load weekdays: %w", err)
	}
	return nil
}

// ListCalendars returns a campaign's calendars, role- and per-user
// visibility-filtered. No sub-resources are loaded (see the interface doc).
func (s *calendarService) ListCalendars(ctx context.Context, campaignID string, v permissions.Viewer) ([]Calendar, error) {
	cals, err := s.calRepo.ListByCampaignID(ctx, campaignID)
	if err != nil {
		return nil, fmt.Errorf("list calendars: %w", err)
	}
	return filterCalendarsByUser(cals, v), nil
}

// UpdateCalendar applies a partial settings update (load-merge-write, see
// UpdateCalendarInput's doc comment).
func (s *calendarService) UpdateCalendar(ctx context.Context, calendarID, campaignID string, input UpdateCalendarInput) error {
	cal, err := s.calendarInCampaign(ctx, calendarID, campaignID)
	if err != nil {
		return err
	}
	// Captured before Hemisphere is merged below, so the hemisphere-seeding
	// check afterward can tell "first choice / a changed choice" from
	// "resending the value already stored" (a no-op re-save must not reseed).
	previousHemisphere := cal.Hemisphere
	previousDay := calToday(cal)

	name := input.Name
	if name == "" {
		return apperror.NewValidation("calendar name is required")
	}
	if err := apperror.ValidateStringLength("name", name, apperror.MaxNameLength); err != nil {
		return err
	}
	mode := input.Mode.Val(cal.Mode)
	if mode != ModeFantasy && mode != ModeRealLife {
		return apperror.NewValidation("mode must be \"" + ModeFantasy + "\" or \"" + ModeRealLife + "\"")
	}
	hoursPerDay := input.HoursPerDay.Val(cal.HoursPerDay)
	minutesPerHour := input.MinutesPerHour.Val(cal.MinutesPerHour)
	secondsPerMinute := input.SecondsPerMinute.Val(cal.SecondsPerMinute)
	if hoursPerDay <= 0 || minutesPerHour <= 0 || secondsPerMinute <= 0 {
		return apperror.NewValidation("hours_per_day, minutes_per_hour and seconds_per_minute must be positive")
	}
	description := input.Description.Ptr(cal.Description)
	if err := validateOptionalText("description", description, apperror.MaxDescriptionLength); err != nil {
		return err
	}
	epochName := input.EpochName.Ptr(cal.EpochName)
	if err := validateOptionalText("epoch_name", epochName, maxEpochNameLength); err != nil {
		return err
	}
	hemisphere := input.Hemisphere.Ptr(cal.Hemisphere)
	if hemisphere != nil && *hemisphere != HemisphereNorth && *hemisphere != HemisphereSouth {
		return apperror.NewValidation("hemisphere must be \"" + HemisphereNorth + "\" or \"" + HemisphereSouth + "\"")
	}

	cal.Name = name
	cal.Description = description
	cal.EpochName = epochName
	cal.Mode = mode
	wasToday := DayDate{Year: cal.CurrentYear, Month: cal.CurrentMonth, Day: cal.CurrentDay}
	cal.CurrentYear = input.CurrentYear.Val(cal.CurrentYear)
	cal.CurrentMonth = input.CurrentMonth.Val(cal.CurrentMonth)
	cal.CurrentDay = input.CurrentDay.Val(cal.CurrentDay)
	cal.CurrentHour = input.CurrentHour.Val(cal.CurrentHour)
	cal.CurrentMinute = input.CurrentMinute.Val(cal.CurrentMinute)
	cal.HoursPerDay = hoursPerDay
	cal.MinutesPerHour = minutesPerHour
	cal.SecondsPerMinute = secondsPerMinute
	cal.LeapYearEvery = input.LeapYearEvery.Val(cal.LeapYearEvery)
	cal.LeapYearOffset = input.LeapYearOffset.Val(cal.LeapYearOffset)
	cal.Hemisphere = hemisphere
	cal.ForecastsEnabled = input.ForecastsEnabled.Val(cal.ForecastsEnabled)
	cal.MonthStartsNewWeek = input.MonthStartsNewWeek.Val(cal.MonthStartsNewWeek)

	// SetRealTime is nil for every caller that does not manage the flag —
	// see UpdateCalendarInput's doc comment.
	if input.SetRealTime != nil {
		if *input.SetRealTime {
			if input.RealTimeZone == nil || *input.RealTimeZone == "" {
				return apperror.NewValidation("real_time_zone is required to enable real-time tracking")
			}
			if err := apperror.ValidateStringLength("real_time_zone", *input.RealTimeZone, maxRealTimeZoneLength); err != nil {
				return err
			}
			if _, err := time.LoadLocation(*input.RealTimeZone); err != nil {
				return apperror.NewBadRequest("real_time_zone must be a valid IANA time zone name")
			}
			cal.TracksRealTime = true
			cal.RealTimeZone = input.RealTimeZone
		} else {
			cal.TracksRealTime = false
			cal.RealTimeZone = nil
		}
	}

	if wasToday != cal.today() {
		cal.keepLookedBack(wasToday, s.nothingWaits(ctx, cal, wasToday))
	}

	if err := s.calRepo.Update(ctx, cal); err != nil {
		return fmt.Errorf("update calendar: %w", err)
	}

	// Auto-seed the four default seasons on a real-life calendar's first (or
	// changed) hemisphere choice — the operator's signed answer to "what a
	// new real-world calendar starts with" (see defaultRealLifeSeasons).
	// Gated on the hemisphere actually changing, so resending the value
	// already stored (e.g. a plain settings re-save) never reseeds.
	if input.Hemisphere.Present() && hemisphere != nil && cal.Mode == ModeRealLife &&
		(previousHemisphere == nil || *previousHemisphere != *hemisphere) {
		if err := s.seedHemisphereSeasonsIfEmpty(ctx, cal.ID, *hemisphere); err != nil {
			return err
		}
	}
	if input.CurrentYear.Present() || input.CurrentMonth.Present() || input.CurrentDay.Present() ||
		input.CurrentHour.Present() || input.CurrentMinute.Present() {
		// The payload names no calendar and the Foundry module applies it to
		// the campaign's primary calendar, so only that calendar's date moves
		// may be announced.
		if primary, err := s.primaryCalendarID(ctx, campaignID); err == nil && primary == calendarID {
			s.publish(PubDateAdvanced, campaignID, calendarID, DatePayload{
				Year: cal.CurrentYear, Month: cal.CurrentMonth, Day: cal.CurrentDay,
				Hour: cal.CurrentHour, Minute: cal.CurrentMinute,
			})
			s.tellDayMoved(cal, campaignID, previousDay)
		}
	}
	return nil
}

// SetCurrentDate validates the date against the calendar's own geometry and
// writes it through UpdateCalendar, so the write path stays the one the
// settings page uses. See the interface doc comment for the error split.
func (s *calendarService) SetCurrentDate(ctx context.Context, calendarID, campaignID string, year, month, day, hour, minute int) error {
	cal, err := s.calendarInCampaign(ctx, calendarID, campaignID)
	if err != nil {
		return err
	}
	if cal.UsesRealTime() {
		return apperror.NewValidation("this calendar tracks real-world time; its date cannot be set by hand")
	}
	if err := s.loadCalendarGeometry(ctx, cal); err != nil {
		return err
	}
	if year < -maxDayWeatherYear || year > maxDayWeatherYear {
		return apperror.NewBadRequest(fmt.Sprintf("year must be between %d and %d", -maxDayWeatherYear, maxDayWeatherYear))
	}
	if month < 1 || month > len(cal.Months) {
		return apperror.NewBadRequest(fmt.Sprintf("month must be between 1 and %d", len(cal.Months)))
	}
	if days := cal.MonthDays(month-1, year); day < 1 || day > days {
		return apperror.NewBadRequest(fmt.Sprintf("day must be between 1 and %d for that month", days))
	}
	if hour < 0 || hour >= cal.HoursPerDay || minute < 0 || minute >= cal.MinutesPerHour {
		return apperror.NewBadRequest("hour or minute is outside this calendar's day")
	}
	return s.UpdateCalendar(ctx, calendarID, campaignID, UpdateCalendarInput{
		Name:          cal.Name,
		CurrentYear:   patch.Of(year),
		CurrentMonth:  patch.Of(month),
		CurrentDay:    patch.Of(day),
		CurrentHour:   patch.Of(hour),
		CurrentMinute: patch.Of(minute),
	})
}

// seedHemisphereSeasonsIfEmpty seeds the four default real-life seasons for
// hemisphere onto calendarID, but ONLY when it currently has none — a
// calendar with any authored or previously-seeded season is never
// overwritten. Re-labeling seasons on a later hemisphere flip for a calendar
// that already has some is a deliberate scope limit, not built here.
func (s *calendarService) seedHemisphereSeasonsIfEmpty(ctx context.Context, calendarID, hemisphere string) error {
	existing, err := s.calRepo.GetSeasons(ctx, calendarID)
	if err != nil {
		return fmt.Errorf("check existing seasons before hemisphere seeding: %w", err)
	}
	if len(existing) > 0 {
		return nil
	}
	if err := s.calRepo.SetSeasons(ctx, calendarID, defaultRealLifeSeasons(hemisphere)); err != nil {
		return fmt.Errorf("seed hemisphere seasons: %w", err)
	}
	return nil
}

// DeleteCalendar removes a calendar and its structural sub-resources
// (cascaded by FK, see CalendarRepository.Delete's doc comment).
func (s *calendarService) DeleteCalendar(ctx context.Context, calendarID, campaignID string) error {
	cal, err := s.calendarInCampaign(ctx, calendarID, campaignID)
	if err != nil {
		return err
	}
	if err := s.calRepo.Delete(ctx, calendarID); err != nil {
		return fmt.Errorf("delete calendar: %w", err)
	}
	// Deleting the default hands the mark to the next calendar, so the
	// campaign keeps one while it has any.
	if cal.IsDefault {
		if err := ensureDefaultCalendar(ctx, s.calRepo, campaignID); err != nil {
			slog.Warn("calendar: could not mark a new default after delete",
				slog.String("campaign_id", campaignID), slog.Any("error", err))
		}
	}
	return nil
}

// SetDefaultCalendar marks one calendar as the campaign's default.
// CalendarRepository.SetDefault is itself campaign-scoped in SQL (WHERE
// id = ? AND campaign_id = ?), so this is a thin pass-through.
func (s *calendarService) SetDefaultCalendar(ctx context.Context, campaignID, calendarID string) error {
	if err := s.calRepo.SetDefault(ctx, campaignID, calendarID); err != nil {
		return fmt.Errorf("set default calendar: %w", err)
	}
	return nil
}

// --- Import / presets (the calendar-creation wizard, #741) ---

// PreviewImport parses raw uploaded calendar data through the shared,
// auto-detecting importer without writing anything, so the wizard's
// Import/Review step can show what a file contains before the owner
// confirms creating a calendar from it. A parse failure is reported as a
// BadRequest (the file's problem, not the server's).
func (s *calendarService) PreviewImport(ctx context.Context, data []byte) (*ImportResult, error) {
	ir, err := DetectAndParse(data)
	if err != nil {
		return nil, apperror.NewBadRequest(err.Error())
	}
	return ir, nil
}

// PreviewPreset is PreviewImport's sibling for a shipped preset by name. A
// preset IS an export (presets.go's own doc comment) — LoadPreset goes
// through the exact same DetectAndParse an upload does — so this returns
// the identical *ImportResult shape and a caller cannot (and need not) tell
// the two apart.
func (s *calendarService) PreviewPreset(ctx context.Context, name string) (*ImportResult, error) {
	ir, err := LoadPreset(name)
	if err != nil {
		return nil, apperror.NewNotFound("unknown preset")
	}
	return ir, nil
}

// PreviewRealWorld returns the Gregorian calendar the wizard's real-world
// path creates. It is PreviewPreset's sibling for a calendar with no preset
// file: the same *ImportResult shape, built fresh on every call.
func (s *calendarService) PreviewRealWorld(_ context.Context) (*ImportResult, error) {
	ir, err := GregorianImportResult()
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	return ir, nil
}

// TodayInZone returns today's date in zone. The instant is taken first and
// then converted, so the date is the zone's own, not the server's.
func (s *calendarService) TodayInZone(zone string) (int, int, int, error) {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return 0, 0, 0, apperror.NewValidation("unknown time zone")
	}
	y, m, d := time.Now().In(loc).Date()
	return y, int(m), d, nil
}

// CreateCalendarFromImport creates a new calendar from a previously-parsed
// ImportResult (an uploaded file or a shipped preset — see PreviewImport/
// PreviewPreset). It creates the bare calendar row through the same
// validation CreateCalendar applies, writes the import's full structure
// (months/weekdays/moons/seasons/eras) in one transaction via
// CalendarRepository.ApplyImport, then recreates any events the import
// carried (#779) via applyImportedEvents.
//
// The created calendar's current date is either what the import file
// itself specified (ir.Today) or an explicit override in opts — never a
// silent, unexplained default (#741): when the import left Month or Day
// unspecified and opts doesn't supply it either, this returns a validation
// error instead of guessing day 1.
//
// ir is mutated in place: applyImportedEvents appends to ir.Warnings for
// anything discovered only at apply time (an event's kind slug not
// existing in this campaign), so the caller should read ir.Warnings AFTER
// this returns for the complete set — parse-time and apply-time combined —
// not just what PreviewImport/PreviewPreset returned earlier.
func (s *calendarService) CreateCalendarFromImport(ctx context.Context, campaignID string, ir *ImportResult, opts CreateCalendarFromImportOptions) (*Calendar, error) {
	if ir == nil {
		return nil, apperror.NewValidation("import result is required")
	}

	// Uploads and the wizard carry no page ids; a caller that does (AI
	// Import's calendar block) has them checked against this campaign before
	// anything is created.
	for i := range ir.Moons {
		if err := s.checkLoreEntity(ctx, campaignID, ir.Moons[i].LoreEntityID); err != nil {
			return nil, err
		}
	}
	for i := range ir.Eras {
		if err := s.checkLoreEntity(ctx, campaignID, ir.Eras[i].LoreEntityID); err != nil {
			return nil, err
		}
	}

	name := ir.CalendarName
	if name == "" {
		name = "Imported Calendar"
	}

	year := ir.Today.Year
	if opts.CurrentYear != nil {
		year = *opts.CurrentYear
	}
	month := ir.Today.Month
	if opts.CurrentMonth != nil {
		month = opts.CurrentMonth
	}
	if month == nil {
		return nil, apperror.NewValidation("current_month is required: this import did not specify a current month; confirm one")
	}
	day := ir.Today.Day
	if opts.CurrentDay != nil {
		day = opts.CurrentDay
	}
	if day == nil {
		return nil, apperror.NewValidation("current_day is required: this import did not specify a current day; confirm one")
	}
	// The month/day above came from either the import file or an explicit
	// caller override — either way, nothing upstream has checked it against
	// THIS calendar's own month structure yet. Without this, a bad value
	// (an out-of-range month, or a day beyond that month's length) would
	// land in current_month/current_day unchecked, and every date
	// computation downstream (MonthDays, the preview grid) reads
	// those columns as already-valid.
	if err := validateImportCurrentDate(ir, year, *month, *day); err != nil {
		return nil, err
	}
	if err := validateImportCurrentTime(ir); err != nil {
		return nil, err
	}

	cal, err := s.CreateCalendar(ctx, campaignID, CreateCalendarInput{
		Mode:             ir.Settings.Mode,
		Name:             name,
		Description:      ir.Settings.Description,
		EpochName:        ir.Settings.EpochName,
		CurrentYear:      year,
		HoursPerDay:      ir.Settings.HoursPerDay,
		MinutesPerHour:   ir.Settings.MinutesPerHour,
		SecondsPerMinute: ir.Settings.SecondsPerMinute,
		LeapYearEvery:    ir.Settings.LeapYearEvery,
		LeapYearOffset:   ir.Settings.LeapYearOffset,
	})
	if err != nil {
		return nil, err
	}

	// From here on cal.ID is a real, committed row. Every step below can
	// still fail (a bad real_time_zone, a malformed payload on an imported
	// event, ApplyImport's own transaction), and none of them roll the bare
	// calendar back on their own, so without this a failure would leave a
	// calendar with no structure behind, and a retried Create would
	// pile up another one alongside it. cleanupOnFailure deletes that row
	// (cascading its as-yet-empty sub-resources) before propagating the
	// original error, so the caller sees exactly one failed attempt and no
	// residue. The delete is best-effort: if IT fails too, that's logged,
	// not swallowed, but the original cause is still what the caller gets.
	cleanupOnFailure := func(cause error) error {
		if delErr := s.calRepo.Delete(ctx, cal.ID); delErr != nil {
			slog.Error("calendar: failed to clean up partially-created calendar after import failure",
				"calendar_id", cal.ID, "campaign_id", campaignID, "cause", cause, "cleanup_error", delErr)
		}
		return cause
	}

	cal.CurrentMonth = *month
	cal.CurrentDay = *day
	cal.CurrentHour = ir.Today.Hour
	cal.CurrentMinute = ir.Today.Minute
	// Chronicle-only settings CreateCalendarInput has no field for: carried
	// onto the row here (rather than lost) so re-importing a Chronicle
	// export restores them — the same fields UpdateCalendar lets an owner
	// manage after the fact.
	cal.Hemisphere = ir.Settings.Hemisphere
	cal.ForecastsEnabled = ir.Settings.ForecastsEnabled
	cal.MonthStartsNewWeek = ir.Settings.MonthStartsNewWeek != nil && *ir.Settings.MonthStartsNewWeek
	if ir.Settings.TracksRealTime {
		if ir.Settings.RealTimeZone == nil || *ir.Settings.RealTimeZone == "" {
			return nil, cleanupOnFailure(apperror.NewValidation("real_time_zone is required when tracks_real_time is set"))
		}
		if _, err := time.LoadLocation(*ir.Settings.RealTimeZone); err != nil {
			return nil, cleanupOnFailure(apperror.NewBadRequest("real_time_zone must be a valid IANA time zone name"))
		}
		cal.TracksRealTime = true
		cal.RealTimeZone = ir.Settings.RealTimeZone
	}

	if err := s.calRepo.ApplyImport(ctx, cal, ir); err != nil {
		return nil, cleanupOnFailure(fmt.Errorf("apply import: %w", err))
	}

	if err := s.applyImportedEvents(ctx, cal.ID, campaignID, ir); err != nil {
		return nil, cleanupOnFailure(fmt.Errorf("apply imported events: %w", err))
	}
	if err := s.applyImportedFestivals(ctx, cal.ID, campaignID, year, ir); err != nil {
		return nil, cleanupOnFailure(fmt.Errorf("apply imported festivals: %w", err))
	}

	// A failure past this point is a read of data already fully and validly
	// committed (structure + events both succeeded above) — not a partial
	// write — so it is NOT run through cleanupOnFailure: the calendar is
	// genuinely complete, and deleting a good calendar because reading it
	// back once failed would be the wrong tradeoff.
	if err := s.loadSubresources(ctx, cal); err != nil {
		return nil, err
	}
	return cal, nil
}

// primaryCalendarID is the campaign's primary calendar (the default, else
// the first), unfiltered: "" when the campaign has none.
func (s *calendarService) primaryCalendarID(ctx context.Context, campaignID string) (string, error) {
	cal, err := s.calRepo.GetDefaultByCampaignID(ctx, campaignID)
	if err != nil {
		return "", err
	}
	if cal != nil {
		return cal.ID, nil
	}
	all, err := s.calRepo.ListByCampaignID(ctx, campaignID)
	if err != nil || len(all) == 0 {
		return "", err
	}
	return all[0].ID, nil
}

// GetPrimaryCalendarForViewer implements CalendarService (see the interface
// doc).
func (s *calendarService) GetPrimaryCalendarForViewer(ctx context.Context, campaignID string, v permissions.Viewer) (*Calendar, error) {
	cal, err := s.calRepo.GetDefaultByCampaignID(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	if cal == nil {
		all, err := s.calRepo.ListByCampaignID(ctx, campaignID)
		if err != nil {
			return nil, err
		}
		if len(all) == 0 {
			return nil, apperror.NewNotFound("calendar not found")
		}
		cal = &all[0]
	}
	if cal.CampaignID != campaignID || !calendarVisibleToViewer(*cal, v) {
		return nil, apperror.NewNotFound("calendar not found")
	}
	return s.finishCalendarForViewer(ctx, cal, v)
}

// applyImportedEvents recreates ir.Events (Chronicle-only, #779) on the
// freshly-created calendarID. An event's Kind slug is resolved against
// THIS campaign's event kinds (never the source campaign's numeric ids,
// which mean nothing here — see ExportEvent.Kind's doc comment); a slug
// that doesn't resolve gets the event created WITHOUT a kind rather than
// dropped or failing the whole import (#741: warn, never refuse), and
// ir.Warnings records which ones so the caller can tell the owner.
//
// Every recreated event is forced to visibility="dm_only", ignoring
// ee.Visibility: fail closed. The export carries the base Visibility but not
// VisibilityRules (per-event allow-lists), so an event restricted to a few
// players would otherwise reimport as plain "everyone". The owner loosens
// events after review; one summary warning covers the whole import.
//
// Building and inserting goes through buildValidatedEvent, the same
// validation and description_html sanitization as CreateEvent, so imported
// markup cannot reach storage unsanitized. An event that fails validation
// is skipped with its own warning (#741: warn, don't abort); a genuine DB
// error aborts the import.
func (s *calendarService) applyImportedEvents(ctx context.Context, calendarID, campaignID string, ir *ImportResult) error {
	if len(ir.Events) == 0 {
		return nil
	}
	kinds, err := s.kindRepo.List(ctx, campaignID)
	if err != nil {
		return fmt.Errorf("list event kinds: %w", err)
	}
	slugToID := make(map[string]int, len(kinds))
	for _, k := range kinds {
		slugToID[k.Slug] = k.ID
	}

	rules, err := s.newImportedRules(ctx, calendarID, ir)
	if err != nil {
		return err
	}

	// Events another event's rule names go first, so the rule can point at
	// the re-created one; an anchor never itself repeats relative to another,
	// so two passes always suffice.
	created := 0
	for pass := 0; pass < 2; pass++ {
		for _, ee := range ir.Events {
			if rules.hasAnchor(ee) != (pass == 1) {
				continue
			}
			ok, err := s.applyImportedEvent(ctx, calendarID, ee, slugToID, rules, ir)
			if err != nil {
				return err
			}
			if ok {
				created++
			}
		}
	}

	if created > 0 && !ir.OwnEvents {
		ir.Warnings = append(ir.Warnings,
			"Imported events default to Director-only visibility; share individually if players should see them.")
	}
	return nil
}

// applyImportedEvent creates one imported event (see applyImportedEvents),
// reporting whether it was created. A validation failure is a warning on
// ir; only a storage error is returned.
func (s *calendarService) applyImportedEvent(ctx context.Context, calendarID string, ee ExportEvent, slugToID map[string]int, rules *importedRules, ir *ImportResult) (bool, error) {
	var kindID *int
	if ee.Kind != nil && *ee.Kind != "" {
		if id, ok := slugToID[*ee.Kind]; ok {
			kindID = &id
		} else {
			ir.Warnings = append(ir.Warnings, fmt.Sprintf(
				"event %q referenced kind %q, which does not exist in this campaign; imported without a kind",
				ee.Name, *ee.Kind))
		}
	}

	// normalizeColor: the same defensive clamp import.go applies to
	// month/season/moon/era colors, so a color value that doesn't
	// survive the round-trip fails validation cleanly below rather than
	// crashing the DB write under strict SQL mode. An absent or blank
	// color is left alone (nil/"" means "inherit from kind").
	color := ee.Color
	if color != nil && *color != "" {
		normalized := normalizeColor(*color)
		color = &normalized
	}

	input := CreateEventInput{
		Name:                     ee.Name,
		Description:              publicDescription(ee.Description),
		DescriptionHTML:          sanitizeDescriptionHTML(ee.DescriptionHTML),
		Year:                     ee.Year,
		Month:                    ee.Month,
		Day:                      ee.Day,
		StartHour:                ee.StartHour,
		StartMinute:              ee.StartMinute,
		EndYear:                  ee.EndYear,
		EndMonth:                 ee.EndMonth,
		EndDay:                   ee.EndDay,
		EndHour:                  ee.EndHour,
		EndMinute:                ee.EndMinute,
		IsRecurring:              ee.IsRecurring,
		RecurrenceType:           ee.RecurrenceType,
		RecurrenceInterval:       ee.RecurrenceInterval,
		RecurrenceEndYear:        ee.RecurrenceEndYear,
		RecurrenceEndMonth:       ee.RecurrenceEndMonth,
		RecurrenceEndDay:         ee.RecurrenceEndDay,
		RecurrenceMaxOccurrences: ee.RecurrenceMaxOccurrences,
		Visibility:               "dm_only", // fail closed — see doc comment above
		CanAuthorDmOnly:          true,      // the fixed import default, not a per-event author escalation
		KindID:                   kindID,
		Announced:                ee.Announced,
		Color:                    color,
		Icon:                     ee.Icon,
		AllDay:                   ee.AllDay,
		Status:                   ee.Status,
		Outcome:                  ee.Outcome,
		AskAfter:                 ee.AskAfter,
	}
	if ee.MovedFromYear != nil && ee.MovedFromMonth != nil && ee.MovedFromDay != nil {
		input.MovedFrom = &DayDate{Year: *ee.MovedFromYear, Month: *ee.MovedFromMonth, Day: *ee.MovedFromDay}
	}

	if ir.OwnEvents && ee.Visibility == "everyone" {
		input.Visibility = "everyone"
	}

	var skyNote string
	input.Payload, skyNote = ImportedEventPayload(ee.Payload, rules.moons)
	if skyNote != "" {
		ir.Warnings = append(ir.Warnings, fmt.Sprintf("event %q: %s", ee.Name, skyNote))
	}
	rules.prepare(&input, ee, ir)
	evt, err := buildValidatedEvent(calendarID, input)
	if err != nil {
		ir.Warnings = append(ir.Warnings, fmt.Sprintf(
			"event %q failed validation and was skipped: %v", ee.Name, err))
		return false, nil
	}
	rules.check(evt, ee, ir)
	if err := s.eventRepo.CreateEvent(ctx, evt); err != nil {
		return false, fmt.Errorf("create imported event %q: %w", ee.Name, err)
	}
	rules.created(ee, evt)
	return true, nil
}

// --- Events ---

// CreateEvent creates an event on calendarID. input.CanAuthorDmOnly decides
// whether the request may set visibility=dm_only (there is no stored value
// to compare against on create, so any attempt by a non-author is refused
// outright rather than silently downgraded — see canChangeVisibility's doc
// comment for why a downgrade is the wrong fix). visibility_rules and
// announced are refused the same way.
func (s *calendarService) CreateEvent(ctx context.Context, calendarID, campaignID string, input CreateEventInput) (*Event, error) {
	cal, err := s.calendarInCampaign(ctx, calendarID, campaignID)
	if err != nil {
		return nil, err
	}
	evt, err := buildValidatedEvent(calendarID, input)
	if err != nil {
		return nil, err
	}
	if err := s.loadCalendarGeometry(ctx, cal); err != nil {
		return nil, err
	}
	if err := s.checkNewEvent(ctx, cal, campaignID, evt, input.Author); err != nil {
		return nil, err
	}
	if evt.EntityID != nil && *evt.EntityID != "" && !input.CanAuthorDmOnly {
		if err := s.pageForTieEdit(ctx, campaignID, *evt.EntityID, input.Author); err != nil {
			return nil, err
		}
	}
	if err := s.eventRepo.CreateEvent(ctx, evt); err != nil {
		return nil, fmt.Errorf("create event: %w", err)
	}
	s.publish(PubEventCreated, campaignID, calendarID, evt)
	return evt, nil
}

// checkNewEvent is the calendar-dependent half of CreateEvent's checks (the
// dates against cal's geometry, the secret-era refusal, a sky event's moons,
// the repeat rule).
// cal must already carry its months and weekdays, so a batch loads them once
// and not once per event.
func (s *calendarService) checkNewEvent(ctx context.Context, cal *Calendar, campaignID string, evt *Event, author permissions.Viewer) error {
	if err := validateEventDates(cal, evt); err != nil {
		return err
	}
	if err := s.refuseSecretEraDate(ctx, cal, evt, author); err != nil {
		return err
	}
	if err := s.checkSkyEventMoons(ctx, cal, evt.Payload); err != nil {
		return err
	}
	return s.validateEventRule(ctx, cal.ID, campaignID, "", evt, true, author)
}

// checkSkyEventMoons refuses a sky event naming a moon that is not one of
// cal's: the sky would have nothing to draw it on, and an id from another
// calendar must not be stored as if it meant something here. The moons are
// read only when the payload names some.
func (s *calendarService) checkSkyEventMoons(ctx context.Context, cal *Calendar, payload *string) error {
	if payload == nil {
		return nil
	}
	p, err := ParseSkyEventPayload(*payload)
	if err != nil || p == nil || len(p.Moons) == 0 {
		return err
	}
	moons, err := s.calRepo.GetMoons(ctx, cal.ID)
	if err != nil {
		return fmt.Errorf("load moons: %w", err)
	}
	if id, bad := skyEventMoonsUnknown(p, moons); bad {
		return skyError("moon %d is not a moon of this calendar", id)
	}
	return nil
}

// validateEventDates refuses an event the calendar cannot show: a start,
// end or repeat-until date that is not a day of the calendar, a year outside
// the stored range, an hour or minute outside the calendar's day, an end
// before the start, or a repeat interval or count below one. Without these a
// bad date is stored and never shows, or fails as a server error. A calendar
// with no months has nothing to hold dates against, so only the field checks
// that need no geometry run there.
func validateEventDates(cal *Calendar, evt *Event) error {
	checkDay := func(what string, y, m, d int) error {
		if y < -maxDayWeatherYear || y > maxDayWeatherYear {
			return apperror.NewValidation(fmt.Sprintf("%s year must be between %d and %d", what, -maxDayWeatherYear, maxDayWeatherYear))
		}
		if len(cal.Months) == 0 {
			return nil
		}
		return validDate(cal, DayDate{Year: y, Month: m, Day: d}, what+" date")
	}
	checkTime := func(what string, h, m *int) error {
		if h != nil && (*h < 0 || (cal.HoursPerDay > 0 && *h >= cal.HoursPerDay)) {
			return apperror.NewValidation(what + " hour is outside this calendar's day")
		}
		if m != nil && (*m < 0 || (cal.MinutesPerHour > 0 && *m >= cal.MinutesPerHour)) {
			return apperror.NewValidation(what + " minute is outside this calendar's hour")
		}
		return nil
	}

	if err := checkDay("start", evt.Year, evt.Month, evt.Day); err != nil {
		return err
	}
	if err := checkTime("start", evt.StartHour, evt.StartMinute); err != nil {
		return err
	}
	if err := checkTime("end", evt.EndHour, evt.EndMinute); err != nil {
		return err
	}
	endY, endM, endD := evt.Year, evt.Month, evt.Day
	if evt.EndYear != nil && evt.EndMonth != nil && evt.EndDay != nil {
		endY, endM, endD = *evt.EndYear, *evt.EndMonth, *evt.EndDay
		if err := checkDay("end", endY, endM, endD); err != nil {
			return err
		}
		if dateLess(endY, endM, endD, evt.Year, evt.Month, evt.Day) {
			return apperror.NewValidation("the event ends before it starts")
		}
	}
	// On the start day, an end time before the start time is backwards.
	if endY == evt.Year && endM == evt.Month && endD == evt.Day && evt.StartHour != nil && evt.EndHour != nil {
		minute := func(m *int) int {
			if m == nil {
				return 0
			}
			return *m
		}
		// Hours first, then minutes: an hour here may not be sixty minutes.
		sh, eh := *evt.StartHour, *evt.EndHour
		if eh < sh || (eh == sh && minute(evt.EndMinute) < minute(evt.StartMinute)) {
			return apperror.NewValidation("the event ends before it starts")
		}
	}
	if evt.RecurrenceEndYear != nil && evt.RecurrenceEndMonth != nil && evt.RecurrenceEndDay != nil {
		if err := checkDay("repeat-until", *evt.RecurrenceEndYear, *evt.RecurrenceEndMonth, *evt.RecurrenceEndDay); err != nil {
			return err
		}
	}
	if evt.RecurrenceInterval != nil && *evt.RecurrenceInterval < 1 {
		return apperror.NewValidation("recurrence_interval must be at least 1")
	}
	if evt.RecurrenceMaxOccurrences != nil && *evt.RecurrenceMaxOccurrences < 1 {
		return apperror.NewValidation("recurrence_max_occurrences must be at least 1")
	}
	return nil
}

// anyPresent reports whether an update sends any of fields. UpdateEvent
// runs validateEventDates only when a date field is sent, so an edit that
// leaves them alone is not refused over a date stored before these checks.
func anyPresent(fields ...interface{ Present() bool }) bool {
	for _, f := range fields {
		if f.Present() {
			return true
		}
	}
	return false
}

// buildValidatedEvent runs every check CreateEvent applies to a new event
// (name, visibility, recurrence type, announced, payload, color/icon/tier
// lengths, description sizes) and sanitizes description_html, returning a
// ready-to-insert *Event — or the same validation error CreateEvent would
// return. It touches no DB.
//
// This is the ONE path both CreateEvent and applyImportedEvents (recreating
// events from an import, #779) go through, so an imported event gets
// exactly the same sanitization and validation a hand-created one does —
// see applyImportedEvents' doc comment for why that matters (an
// unsanitized description_html from an untrusted upload is a stored-XSS
// risk, not just a data-quality one).
func buildValidatedEvent(calendarID string, input CreateEventInput) (*Event, error) {
	if err := apperror.ValidateRequired("name", input.Name); err != nil {
		return nil, err
	}
	if err := apperror.ValidateStringLength("name", input.Name, apperror.MaxNameLength); err != nil {
		return nil, err
	}
	visibility := input.Visibility
	if visibility == "" {
		visibility = "everyone"
	}
	if visibility != "everyone" && visibility != "dm_only" {
		return nil, apperror.NewValidation("visibility must be \"everyone\" or \"dm_only\"")
	}
	if visibility == "dm_only" && !input.CanAuthorDmOnly {
		return nil, apperror.NewForbidden("only the campaign owner or a granted co-DM may create a dm_only event")
	}
	if err := validateVisibilityRulesJSON(input.VisibilityRules); err != nil {
		return nil, err
	}
	if !IsSupportedRecurrenceType(derefString(input.RecurrenceType)) {
		return nil, apperror.NewValidation("unsupported recurrence_type")
	}
	// A rule is kept only on an event that repeats by it. One sent with any
	// other type is dropped, never stored dormant: a dormant rule would be
	// judged again on a later save or an import, long after what it names
	// may be gone, and refuse an event that does not even use it.
	var rule *RecurrenceRule
	if derefString(input.RecurrenceType) == RecurrenceByRule {
		var err error
		if rule, err = ParseRecurrenceRule(input.RecurrenceRule); err != nil {
			return nil, err
		}
	}
	announced := derefString(input.Announced)
	if announced != "" && !IsSupportedAnnounced(announced) {
		return nil, apperror.NewValidation("announced must be \"" + AnnouncedAhead + "\" or \"" + AnnouncedOnDay + "\"")
	}
	// Who sees an event and holding it back until its day are the Director's
	// on create as on edit, so a Scribe's new event is open to every player.
	// Announcing ahead hides nothing, so anyone may ask for it.
	if !input.CanAuthorDmOnly && (hasVisibilityRules(input.VisibilityRules) || derefString(input.Announced) == AnnouncedOnDay) {
		return nil, apperror.NewForbidden("only the campaign owner or a granted co-DM may choose who sees an event or when players learn of it")
	}
	if err := validEventPayload(input.Payload); err != nil {
		return nil, err
	}
	if err := validateEventCosmeticLengths(input.Color, input.Icon, input.Tier); err != nil {
		return nil, err
	}
	if err := validateOptionalText("description", input.Description, maxTextColumnBytes); err != nil {
		return nil, err
	}
	if err := validateOptionalText("description_html", input.DescriptionHTML, maxTextColumnBytes); err != nil {
		return nil, err
	}

	descHTML := sanitizeDescriptionHTML(input.DescriptionHTML)

	// CreatedBy is nil, not a pointer to "", for a caller that has no
	// Chronicle user to attribute (applyImportedEvents: an imported event
	// wasn't authored by anyone in this campaign) — the handler path always
	// passes a real user id from auth.GetUserID.
	var createdBy *string
	if input.CreatedBy != "" {
		v := input.CreatedBy
		createdBy = &v
	}

	evt := &Event{
		ID:                       generateID(),
		CalendarID:               calendarID,
		EntityID:                 input.EntityID,
		Name:                     input.Name,
		Description:              publicDescription(input.Description),
		DescriptionHTML:          descHTML,
		Year:                     input.Year,
		Month:                    input.Month,
		Day:                      input.Day,
		StartHour:                input.StartHour,
		StartMinute:              input.StartMinute,
		EndYear:                  input.EndYear,
		EndMonth:                 input.EndMonth,
		EndDay:                   input.EndDay,
		EndHour:                  input.EndHour,
		EndMinute:                input.EndMinute,
		IsRecurring:              input.IsRecurring,
		RecurrenceType:           input.RecurrenceType,
		RecurrenceInterval:       input.RecurrenceInterval,
		RecurrenceEndYear:        input.RecurrenceEndYear,
		RecurrenceEndMonth:       input.RecurrenceEndMonth,
		RecurrenceEndDay:         input.RecurrenceEndDay,
		RecurrenceMaxOccurrences: input.RecurrenceMaxOccurrences,
		RecurrenceRule:           rule,
		Visibility:               visibility,
		VisibilityRules:          input.VisibilityRules,
		KindID:                   input.KindID,
		Announced:                input.Announced,
		Tier:                     input.Tier,
		Color:                    input.Color,
		Icon:                     input.Icon,
		AllDay:                   input.AllDay,
		Payload:                  input.Payload,
		CreatedBy:                createdBy,
		AskAfter:                 input.AskAfter && input.CanAuthorDmOnly,
	}
	if err := buildEventStatus(evt, input); err != nil {
		return nil, err
	}
	return evt, nil
}

// GetEventForViewer returns an event only if it belongs to calendarID,
// calendarID belongs to campaignID AND is itself visible to v, and the
// event is visible to v. Every failure mode collapses to the same NotFound.
// The linked entity's name/icon/color are blanked (and the id nilled) for
// any viewer not permitted to see that entity separately.
func (s *calendarService) GetEventForViewer(ctx context.Context, eventID, calendarID, campaignID string, v permissions.Viewer) (*Event, error) {
	cal, err := s.calendarInCampaignForViewer(ctx, calendarID, campaignID, v)
	if err != nil {
		return nil, err
	}
	evt, err := s.eventRepo.GetEvent(ctx, eventID)
	if err != nil {
		return nil, fmt.Errorf("get event: %w", err)
	}
	if evt == nil || evt.CalendarID != calendarID || !eventVisibleToViewer(*evt, v) {
		return nil, apperror.NewNotFound("event not found")
	}
	events := []Event{*evt}
	if events, err = s.hideFromPlayer(ctx, cal, campaignID, events, v); err != nil {
		return nil, err
	}
	if len(events) == 0 {
		return nil, apperror.NewNotFound("event not found")
	}
	if err := s.redactHiddenEntityLinks(ctx, campaignID, events, v); err != nil {
		return nil, err
	}
	if err := s.redactRuleRefs(ctx, cal, campaignID, events, v); err != nil {
		return nil, err
	}
	result := events[0]
	return &result, nil
}

// ListEventsByIDsForViewer applies GetEventForViewer's gates to a whole id
// set: the calendar is resolved and checked once, the events come back in one
// query, and the unannounced/entity-redaction steps (already batch-shaped)
// run once over the survivors.
func (s *calendarService) ListEventsByIDsForViewer(ctx context.Context, calendarID, campaignID string, eventIDs []string, v permissions.Viewer) ([]Event, error) {
	cal, err := s.calendarInCampaignForViewer(ctx, calendarID, campaignID, v)
	if err != nil {
		return nil, err
	}
	if len(eventIDs) == 0 {
		return nil, nil
	}
	unique := make([]string, 0, len(eventIDs))
	seen := make(map[string]bool, len(eventIDs))
	for _, id := range eventIDs {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	stored, err := s.eventRepo.GetEventsByIDs(ctx, calendarID, unique)
	if err != nil {
		return nil, fmt.Errorf("get events by ids: %w", err)
	}
	byID := make(map[string]Event, len(stored))
	for _, e := range stored {
		if e.CalendarID == calendarID && eventVisibleToViewer(e, v) {
			byID[e.ID] = e
		}
	}
	events := make([]Event, 0, len(byID))
	for _, id := range unique {
		if e, ok := byID[id]; ok {
			events = append(events, e)
		}
	}
	if events, err = s.hideFromPlayer(ctx, cal, campaignID, events, v); err != nil {
		return nil, err
	}
	if err := s.redactHiddenEntityLinks(ctx, campaignID, events, v); err != nil {
		return nil, err
	}
	if err := s.redactRuleRefs(ctx, cal, campaignID, events, v); err != nil {
		return nil, err
	}
	return events, nil
}

// GetCalendarNameForViewer reads only the calendar row, through the same
// campaign-scope and visibility gate every other viewer read uses.
func (s *calendarService) GetCalendarNameForViewer(ctx context.Context, calendarID, campaignID string, v permissions.Viewer) (string, error) {
	cal, err := s.calendarInCampaignForViewer(ctx, calendarID, campaignID, v)
	if err != nil {
		return "", err
	}
	return cal.Name, nil
}

// ListEventsForMonth returns a calendar's events for (year, month),
// role-filtered by SQL (dm_only) and per-user-filtered in Go
// (visibility_rules) on top, then narrowed to the events that actually
// OCCUR in this month: the repository widens in every recurring candidate
// from anywhere in the calendar (recurringCandidateClause) so the
// occurrence expander can decide exact placement in Go — this is that
// placement step, so a weekly event recurring into a DIFFERENT month never
// appears here as a false positive. Each repeating event carries its
// Occurrences in the month, skips and moves applied (see expandMonth).
func (s *calendarService) ListEventsForMonth(ctx context.Context, calendarID, campaignID string, year, month int, v permissions.Viewer) ([]Event, error) {
	cal, err := s.calendarInCampaignForViewer(ctx, calendarID, campaignID, v)
	if err != nil {
		return nil, err
	}
	events, err := s.eventRepo.ListEventsForMonth(ctx, calendarID, year, month, v.Role())
	if err != nil {
		return nil, fmt.Errorf("list events for month: %w", err)
	}
	events = filterEventsByUser(events, v)
	if err := s.loadCalendarGeometry(ctx, cal); err != nil {
		return nil, err
	}
	if events, err = s.expandMonth(ctx, cal, events, year, month, v); err != nil {
		return nil, err
	}
	if events, err = s.hideFromPlayer(ctx, cal, campaignID, events, v); err != nil {
		return nil, err
	}
	if err := s.redactHiddenEntityLinks(ctx, campaignID, events, v); err != nil {
		return nil, err
	}
	if err := s.redactRuleRefs(ctx, cal, campaignID, events, v); err != nil {
		return nil, err
	}
	return events, nil
}

// maxEventIndex caps the calendar-wide event index so a very large calendar
// cannot make a picker read heavy; the picker narrows with q instead.
const maxEventIndex = 500

// EventIndexEntry is one row of the event index: just enough to name and
// place an event, never its description or links.
type EventIndexEntry struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Year  int    `json:"year"`
	Month int    `json:"month"`
	Day   int    `json:"day"`
	// Anchorable is false for an event that itself repeats relative to
	// another event: the rule check refuses it as an anchor, so a picker
	// must not offer it.
	Anchorable bool `json:"anchorable"`
	// PhaseOnly marks an event that only names a moon phase ("Full moon of
	// Selune") and says nothing more: the month already shows every moon's
	// phase, so the Moons panel offers these to an owner for removal.
	PhaseOnly bool `json:"phaseOnly,omitempty"`
}

// phaseOnlyName matches an event name that is just a moon phase.
var phaseOnlyName = regexp.MustCompile(`(?i)\b(full|new|half|crescent|gibbous)\s+moons?\b|\b(first|last|third)\s+quarter\b`)

// phaseOnly reports whether e only marks a moon phase: its name is a phase
// and it carries no description of its own.
func phaseOnly(e Event) bool {
	if e.Description != nil && strings.TrimSpace(*e.Description) != "" {
		return false
	}
	if e.DescriptionHTML != nil && strings.TrimSpace(*e.DescriptionHTML) != "" {
		return false
	}
	return phaseOnlyName.MatchString(e.Name)
}

// ListEventIndexForViewer: see the interface doc comment. The visibility
// steps mirror ListEraEventsForViewer so the index can never name an event a
// month read would withhold.
func (s *calendarService) ListEventIndexForViewer(ctx context.Context, calendarID, campaignID, q string, v permissions.Viewer) ([]EventIndexEntry, bool, error) {
	cal, err := s.calendarInCampaignForViewer(ctx, calendarID, campaignID, v)
	if err != nil {
		return nil, false, err
	}
	events, err := s.eventRepo.ListAllEvents(ctx, calendarID)
	if err != nil {
		return nil, false, fmt.Errorf("list event index: %w", err)
	}
	events = filterEventsByUser(events, v)
	if events, err = s.hideFromPlayer(ctx, cal, campaignID, events, v); err != nil {
		return nil, false, err
	}
	needle := strings.ToLower(strings.TrimSpace(q))
	entries := make([]EventIndexEntry, 0, len(events))
	truncated := false
	for _, e := range events {
		if needle != "" && !strings.Contains(strings.ToLower(e.Name), needle) {
			continue
		}
		if len(entries) == maxEventIndex {
			truncated = true
			break
		}
		entries = append(entries, EventIndexEntry{
			ID: e.ID, Name: e.Name, Year: e.Year, Month: e.Month, Day: e.Day,
			Anchorable: e.RecurrenceType == nil || *e.RecurrenceType != RecurrenceByRule || e.RecurrenceRule == nil || !e.RecurrenceRule.hasAfterEvent(),
			PhaseOnly:  phaseOnly(e),
		})
	}
	return entries, truncated, nil
}

// maxEraEvents caps one era's event list: the era panel shows a handful of
// key events and offers the rest, so a long era cannot make the read heavy.
const maxEraEvents = 500

// ListEraEventsForViewer: see the interface doc comment. An era the viewer
// may not see is NotFound, exactly like one in another calendar.
func (s *calendarService) ListEraEventsForViewer(ctx context.Context, eraID int, calendarID, campaignID string, v permissions.Viewer) ([]Event, int, error) {
	cal, err := s.calendarInCampaignForViewer(ctx, calendarID, campaignID, v)
	if err != nil {
		return nil, 0, err
	}
	if err := s.loadCalendarGeometry(ctx, cal); err != nil {
		return nil, 0, err
	}
	if cal.Eras, err = s.calRepo.GetEras(ctx, cal.ID); err != nil {
		return nil, 0, fmt.Errorf("load eras: %w", err)
	}
	eras := cal.Eras
	if !v.SkipsPerUserRules() {
		eras = erasForPlayer(cal)
	}
	sort.SliceStable(eras, func(i, j int) bool {
		return cal.AbsoluteDay(eras[i].StartYear, eras[i].StartMonth, eras[i].StartDay) <
			cal.AbsoluteDay(eras[j].StartYear, eras[j].StartMonth, eras[j].StartDay)
	})
	idx := -1
	for i := range eras {
		if eras[i].ID == eraID {
			idx = i
		}
	}
	if idx < 0 {
		return nil, 0, apperror.NewNotFound("era not found in calendar")
	}
	era := &eras[idx]
	from := cal.AbsoluteDay(era.StartYear, era.StartMonth, era.StartDay)
	to := math.MaxInt
	switch {
	case era.EndYear != nil:
		to = eraEndDay(cal, era)
	case idx+1 < len(eras):
		// An open era runs until the next one the viewer can see begins.
		next := &eras[idx+1]
		to = cal.AbsoluteDay(next.StartYear, next.StartMonth, next.StartDay) - 1
	}

	events, err := s.eventRepo.ListAllEvents(ctx, calendarID)
	if err != nil {
		return nil, 0, fmt.Errorf("list events for era: %w", err)
	}
	events = filterEventsByUser(events, v)
	if events, err = s.hideFromPlayer(ctx, cal, campaignID, events, v); err != nil {
		return nil, 0, err
	}
	inEra := make([]Event, 0, len(events))
	for _, e := range events {
		if d := cal.AbsoluteDay(e.Year, e.Month, e.Day); d >= from && d <= to {
			inEra = append(inEra, e)
		}
	}
	sort.SliceStable(inEra, func(i, j int) bool {
		return cal.AbsoluteDay(inEra[i].Year, inEra[i].Month, inEra[i].Day) < cal.AbsoluteDay(inEra[j].Year, inEra[j].Month, inEra[j].Day)
	})
	total := len(inEra)
	if total > maxEraEvents {
		inEra = inEra[:maxEraEvents]
	}
	if err := s.redactHiddenEntityLinks(ctx, campaignID, inEra, v); err != nil {
		return nil, 0, err
	}
	if err := s.redactRuleRefs(ctx, cal, campaignID, inEra, v); err != nil {
		return nil, 0, err
	}
	return inEra, total, nil
}

// upcomingEventsOverfetchFactor/upcomingEventsMaxFetch: see
// ListUpcomingEvents for why it over-fetches before filtering rather than
// trusting the repository's own LIMIT.
const (
	upcomingEventsOverfetchFactor = 5
	upcomingEventsMaxFetch        = 200
)

// ListUpcomingEvents is the "what's coming up" preview read — see the
// interface doc comment.
//
// The repository's SQL LIMIT applies only the role-level (dm_only) filter;
// the per-user visibility_rules and the unannounced-future-event rule run
// afterward, in Go. Passing limit straight through would truncate before
// those filters, so a viewer could see "nothing upcoming" while visible
// events exist further down. It fetches a wider page, filters, then trims.
func (s *calendarService) ListUpcomingEvents(ctx context.Context, calendarID, campaignID string, limit int, v permissions.Viewer) ([]Event, error) {
	cal, err := s.calendarInCampaignForViewer(ctx, calendarID, campaignID, v)
	if err != nil {
		return nil, err
	}
	fetchLimit := limit
	if limit > 0 {
		fetchLimit = limit * upcomingEventsOverfetchFactor
		if fetchLimit <= 0 || fetchLimit > upcomingEventsMaxFetch {
			fetchLimit = upcomingEventsMaxFetch
		}
	}
	events, err := s.eventRepo.ListUpcomingEvents(ctx, calendarID, cal.CurrentYear, cal.CurrentMonth, cal.CurrentDay, v.Role(), fetchLimit)
	if err != nil {
		return nil, fmt.Errorf("list upcoming events: %w", err)
	}
	if events, err = s.withNextRepeats(ctx, cal, events, v); err != nil {
		return nil, err
	}
	events = filterEventsByUser(events, v)
	if events, err = s.hideFromPlayer(ctx, cal, campaignID, events, v); err != nil {
		return nil, err
	}
	if limit > 0 && len(events) > limit {
		events = events[:limit]
	}
	if err := s.redactHiddenEntityLinks(ctx, campaignID, events, v); err != nil {
		return nil, err
	}
	if err := s.redactRuleRefs(ctx, cal, campaignID, events, v); err != nil {
		return nil, err
	}
	return events, nil
}

// dropUnannouncedFutureEvents removes events a non-author viewer cannot yet
// know about, mirroring aiexport's RenderCalendarEvents Safe-mode filter
// (ai_workspace/aiexport/renderer.go): a future event (strictly after the
// calendar's current date) whose EffectiveAnnounced resolves to
// AnnouncedOnDay ("only knowable on the day itself") stays secret until that
// day arrives. An AnnouncedAhead event (a yearly festival, or one explicitly
// marked ahead) is common knowledge regardless of date and is never dropped.
// A repeating AnnouncedOnDay event keeps only the dates that have arrived, and
// its repeat with them (onlyArrivedDates), as the repeat tells the rest.
// Reads reach it only through hideFromPlayer, which skips it for authors
// (Owner/co-DM/system): they already know their own unannounced events.
func (s *calendarService) dropUnannouncedFutureEvents(ctx context.Context, cal *Calendar, campaignID string, events []Event, editor bool) ([]Event, error) {
	if len(events) == 0 {
		return events, nil
	}
	// The day counter needs the calendar's month lengths; calendarInCampaignForViewer
	// (this method's caller) returns a bare calendar row with no sub-resources
	// loaded, so they're fetched here rather than assumed present.
	months, err := s.calRepo.GetMonths(ctx, cal.ID)
	if err != nil {
		return nil, fmt.Errorf("load months: %w", err)
	}
	cal.Months = months
	kinds, err := s.kindRepo.List(ctx, campaignID)
	if err != nil {
		return nil, fmt.Errorf("list event kinds: %w", err)
	}
	kindByID := make(map[int]*EventKind, len(kinds))
	for i := range kinds {
		kindByID[kinds[i].ID] = &kinds[i]
	}
	currentAbsDay := cal.CurrentDayIndex()

	visible := events[:0]
	for _, e := range events {
		var kind *EventKind
		if e.KindID != nil {
			kind = kindByID[*e.KindID]
		}
		announced := e.EffectiveAnnounced(kind)
		eventAbsDay := cal.absDayIndex(e.Year, e.Month, e.Day)
		if announced == AnnouncedOnDay && eventAbsDay > currentAbsDay {
			continue // hasn't happened yet, and this viewer has no advance word
		}
		if announced == AnnouncedOnDay && e.IsRecurring && !e.onlyArrivedDates(cal, editor) {
			continue
		}
		visible = append(visible, e)
	}
	return visible, nil
}

// eventInCalendar loads an event and confirms it belongs to calendarID
// (which the caller has already confirmed belongs to campaignID), collapsing
// "doesn't exist" and "belongs to a different calendar" into one NotFound.
// It does not check visibility — see eventInCalendarForViewer.
func (s *calendarService) eventInCalendar(ctx context.Context, eventID, calendarID string) (*Event, error) {
	evt, err := s.eventRepo.GetEvent(ctx, eventID)
	if err != nil {
		return nil, fmt.Errorf("get event: %w", err)
	}
	if evt == nil || evt.CalendarID != calendarID {
		return nil, apperror.NewNotFound("event not found")
	}
	return evt, nil
}

// eventInCalendarForViewer is eventInCalendar plus the visibility check: an
// event the viewer cannot see must answer NotFound on a write just as it
// does on a read — a caller who cannot GET an event must not be able to
// PUT/DELETE it either by knowing (or guessing) its id.
func (s *calendarService) eventInCalendarForViewer(ctx context.Context, eventID, calendarID string, v permissions.Viewer) (*Event, error) {
	evt, err := s.eventInCalendar(ctx, eventID, calendarID)
	if err != nil {
		return nil, err
	}
	if !eventVisibleToViewer(*evt, v) {
		return nil, apperror.NewNotFound("event not found")
	}
	if !v.SkipsPerUserRules() {
		// Reads also hide what a player cannot know yet (an unannounced
		// future event, a secret era), so a write by id must too.
		cal, err := s.calRepo.GetByID(ctx, calendarID)
		if err != nil {
			return nil, err
		}
		known, err := s.hideFromPlayer(ctx, cal, cal.CampaignID, []Event{*evt}, v)
		if err != nil {
			return nil, err
		}
		if len(known) == 0 {
			return nil, apperror.NewNotFound("event not found")
		}
	}
	return evt, nil
}

// UpdateEvent applies a partial update to an event (load-merge-write; see
// UpdateEventInput's doc comment). The event (and its calendar) must be
// visible to v or this answers NotFound, closing the blind-write hole a
// caller who cannot GET the event would otherwise have through PUT.
// Visibility/visibility_rules are only ever changed for an author
// (v.SkipsPerUserRules()); anyone else re-sending the stored value is a
// no-op, and any other attempted value is a 403 — never a silent rewrite.
func (s *calendarService) UpdateEvent(ctx context.Context, eventID, calendarID, campaignID string, input UpdateEventInput, v permissions.Viewer) error {
	cal, err := s.calendarInCampaignForViewer(ctx, calendarID, campaignID, v)
	if err != nil {
		return err
	}
	evt, err := s.eventInCalendarForViewer(ctx, eventID, calendarID, v)
	if err != nil {
		return err
	}
	if err := s.mergeEventUpdate(ctx, cal, evt, campaignID, input, v); err != nil {
		return err
	}
	if err := s.eventRepo.UpdateEvent(ctx, evt); err != nil {
		return fmt.Errorf("update event: %w", err)
	}
	s.publish(PubEventUpdated, campaignID, calendarID, evt)
	return nil
}

// mergeEventUpdate validates input against the stored evt and merges it into
// evt in place (load-merge-write's first two steps), writing nothing. The
// batch endpoint runs it for each update item and writes them all in one
// transaction.
func (s *calendarService) mergeEventUpdate(ctx context.Context, cal *Calendar, evt *Event, campaignID string, input UpdateEventInput, v permissions.Viewer) error {
	calendarID := cal.ID
	var err error
	was := DayDate{Year: evt.Year, Month: evt.Month, Day: evt.Day}

	name := input.Name.Val(evt.Name)
	if name == "" {
		return apperror.NewValidation("event name is required")
	}
	if err := apperror.ValidateStringLength("name", name, apperror.MaxNameLength); err != nil {
		return err
	}
	visibility := input.Visibility.Val(evt.Visibility)
	if visibility != "everyone" && visibility != "dm_only" {
		return apperror.NewValidation("visibility must be \"everyone\" or \"dm_only\"")
	}
	if err := canChangeVisibility(v, visibility, evt.Visibility); err != nil {
		return err
	}
	visRules := input.VisibilityRules.Ptr(evt.VisibilityRules)
	if err := validateVisibilityRulesJSON(visRules); err != nil {
		return err
	}
	recurrenceType := input.RecurrenceType.Ptr(evt.RecurrenceType)
	if !IsSupportedRecurrenceType(derefString(recurrenceType)) {
		return apperror.NewValidation("unsupported recurrence_type")
	}
	// recurrence_rule follows the partial-update contract like every other
	// field, with one rule on top: it lives only on an event that repeats by
	// it. Leaving the "rule" type drops it, and one sent with another type is
	// neither parsed nor stored, as on create. A rule is checked against the
	// calendar when it is sent, or when the type switches to "rule" and so
	// starts using a stored one; an untouched stored rule is not re-judged
	// by an unrelated edit.
	rule, recheckRule := evt.RecurrenceRule, false
	if derefString(recurrenceType) != RecurrenceByRule {
		rule = nil
	} else {
		if raw, ok := input.RecurrenceRule.Get(); ok {
			if rule, err = ParseRecurrenceRule(raw); err != nil {
				return err
			}
		} else if input.RecurrenceRule.IsNull() {
			rule = nil
		}
		becameRule := derefString(evt.RecurrenceType) != RecurrenceByRule
		recheckRule = (input.RecurrenceRule.Present() && rule != nil) || becameRule
	}
	announced := input.Announced.Ptr(evt.Announced)
	if a := derefString(announced); a != "" && !IsSupportedAnnounced(a) {
		return apperror.NewValidation("announced must be \"" + AnnouncedAhead + "\" or \"" + AnnouncedOnDay + "\"")
	}
	// Who may see an event and when players learn of it are the Director's;
	// re-sending the stored value is a no-op, anything else is refused, as on
	// the dedicated visibility route.
	if !v.SkipsPerUserRules() &&
		(derefString(visRules) != derefString(evt.VisibilityRules) || derefString(announced) != derefString(evt.Announced)) {
		return apperror.NewForbidden("only the campaign owner or a granted co-DM may change who sees an event or when players learn of it")
	}
	// A payload is checked when it is sent, like recurrence_rule above: an
	// untouched stored one is not re-judged by an unrelated edit.
	payload := input.Payload.Ptr(evt.Payload)
	if input.Payload.Present() {
		if err := validEventPayload(payload); err != nil {
			return err
		}
		if err := s.checkSkyEventMoons(ctx, cal, payload); err != nil {
			return err
		}
	}
	color := input.Color.Ptr(evt.Color)
	icon := input.Icon.Ptr(evt.Icon)
	tier := input.Tier.Ptr(evt.Tier)
	if err := validateEventCosmeticLengths(color, icon, tier); err != nil {
		return err
	}
	description := input.Description.Ptr(evt.Description)
	if err := validateOptionalText("description", description, maxTextColumnBytes); err != nil {
		return err
	}

	// An ABSENT description_html preserves the stored (already-sanitized)
	// HTML; a present value (including empty) is re-sanitized on write, the
	// same rule entities/timeline apply to rich text.
	descHTML := evt.DescriptionHTML
	if input.DescriptionHTML.Present() {
		if htmlVal, ok := input.DescriptionHTML.Get(); ok {
			if err := apperror.ValidateStringLength("description_html", htmlVal, maxTextColumnBytes); err != nil {
				return err
			}
		}
		descHTML = sanitizeDescriptionHTMLField(input.DescriptionHTML)
	}

	evt.Name = name
	evt.Description = publicDescription(description)
	evt.DescriptionHTML = descHTML
	if input.EntityID.Present() {
		if err := s.eventPageChange(ctx, campaignID, evt.EntityID, input.EntityID, v); err != nil {
			return err
		}
	}
	evt.EntityID = input.EntityID.Ptr(evt.EntityID)
	evt.Year = input.Year.Val(evt.Year)
	evt.Month = input.Month.Val(evt.Month)
	evt.Day = input.Day.Val(evt.Day)
	evt.StartHour = input.StartHour.Ptr(evt.StartHour)
	evt.StartMinute = input.StartMinute.Ptr(evt.StartMinute)
	evt.EndYear = input.EndYear.Ptr(evt.EndYear)
	evt.EndMonth = input.EndMonth.Ptr(evt.EndMonth)
	evt.EndDay = input.EndDay.Ptr(evt.EndDay)
	evt.EndHour = input.EndHour.Ptr(evt.EndHour)
	evt.EndMinute = input.EndMinute.Ptr(evt.EndMinute)
	evt.IsRecurring = input.IsRecurring.Val(evt.IsRecurring)
	evt.RecurrenceType = recurrenceType
	evt.RecurrenceInterval = input.RecurrenceInterval.Ptr(evt.RecurrenceInterval)
	evt.RecurrenceEndYear = input.RecurrenceEndYear.Ptr(evt.RecurrenceEndYear)
	evt.RecurrenceEndMonth = input.RecurrenceEndMonth.Ptr(evt.RecurrenceEndMonth)
	evt.RecurrenceEndDay = input.RecurrenceEndDay.Ptr(evt.RecurrenceEndDay)
	evt.RecurrenceMaxOccurrences = input.RecurrenceMaxOccurrences.Ptr(evt.RecurrenceMaxOccurrences)
	evt.RecurrenceRule = rule
	if anyPresent(input.Year, input.Month, input.Day,
		input.StartHour, input.StartMinute, input.EndYear, input.EndMonth, input.EndDay,
		input.EndHour, input.EndMinute, input.RecurrenceInterval, input.RecurrenceMaxOccurrences,
		input.RecurrenceEndYear, input.RecurrenceEndMonth, input.RecurrenceEndDay) {
		if err := s.loadCalendarGeometry(ctx, cal); err != nil {
			return err
		}
		if err := validateEventDates(cal, evt); err != nil {
			return err
		}
	}
	if err := s.refuseSecretEraDate(ctx, cal, evt, v); err != nil {
		return err
	}
	if err := s.validateEventRule(ctx, calendarID, campaignID, evt.ID, evt, recheckRule, v); err != nil {
		return err
	}
	if err := mergeEventStatus(evt, was, input); err != nil {
		return err
	}
	if ask := input.AskAfter.Val(evt.AskAfter); ask != evt.AskAfter {
		if !v.SkipsPerUserRules() {
			return apperror.NewForbidden("only the people running the game choose which events ask what became of them")
		}
		evt.AskAfter = ask
	}
	evt.Visibility = visibility
	evt.VisibilityRules = visRules
	evt.KindID = input.KindID.Ptr(evt.KindID)
	evt.Announced = announced
	evt.Tier = tier
	evt.Color = color
	evt.Icon = icon
	evt.AllDay = input.AllDay.Val(evt.AllDay)
	evt.Payload = payload
	return nil
}

// DeleteEvent removes an event, scoped to calendarID/campaignID and visible
// to v (see eventInCalendarForViewer's doc comment on why a write checks
// visibility the same way a read does).
func (s *calendarService) DeleteEvent(ctx context.Context, eventID, calendarID, campaignID string, v permissions.Viewer) error {
	if _, err := s.calendarInCampaignForViewer(ctx, calendarID, campaignID, v); err != nil {
		return err
	}
	if _, err := s.eventInCalendarForViewer(ctx, eventID, calendarID, v); err != nil {
		return err
	}
	if err := s.eventRepo.DeleteEvent(ctx, eventID); err != nil {
		return fmt.Errorf("delete event: %w", err)
	}
	s.publish(PubEventDeleted, campaignID, calendarID, map[string]string{"id": eventID})
	return nil
}

// SetEventVisibility is the dm_only toggle's dedicated action endpoint. Its
// route already requires campaigns.CanAuthorDmOnly (v.SkipsPerUserRules()
// here), but that is re-checked rather than trusted blindly, matching every
// other defense-in-depth check in this file.
func (s *calendarService) SetEventVisibility(ctx context.Context, eventID, calendarID, campaignID string, input UpdateEventVisibilityInput, v permissions.Viewer) error {
	if _, err := s.calendarInCampaignForViewer(ctx, calendarID, campaignID, v); err != nil {
		return err
	}
	evt, err := s.eventInCalendarForViewer(ctx, eventID, calendarID, v)
	if err != nil {
		return err
	}
	if input.Visibility != "everyone" && input.Visibility != "dm_only" {
		return apperror.NewValidation("visibility must be \"everyone\" or \"dm_only\"")
	}
	if err := canChangeVisibility(v, input.Visibility, evt.Visibility); err != nil {
		return err
	}
	if input.Announced != "" && !v.SkipsPerUserRules() {
		return apperror.NewForbidden("only the campaign owner or a granted co-DM may change when players learn of an event")
	}
	if input.Announced != "" && !IsSupportedAnnounced(input.Announced) {
		return apperror.NewValidation("announced must be \"" + AnnouncedAhead + "\" or \"" + AnnouncedOnDay + "\"")
	}
	visRules := input.VisibilityRules.Ptr(evt.VisibilityRules)
	if err := validateVisibilityRulesJSON(visRules); err != nil {
		return err
	}
	var announced *string
	if input.Announced != "" {
		announced = &input.Announced
	}
	if err := s.eventRepo.UpdateEventVisibility(ctx, eventID, input.Visibility, visRules, announced); err != nil {
		return fmt.Errorf("set event visibility: %w", err)
	}
	updated := *evt
	updated.Visibility = input.Visibility
	updated.VisibilityRules = visRules
	if announced != nil {
		updated.Announced = announced
	}
	s.publish(PubEventUpdated, campaignID, calendarID, &updated)
	return nil
}

// --- Event kinds (campaign-scoped; list Owner only, writes CanAuthorDmOnly) ---

// validateEventKindShape checks the fields the repository's own
// validateEventKindInput does not (Slug/Name shape + length limits, plus
// Icon/Color against a closed character class); the repository still
// re-validates DefaultAnnounced and the slug uniqueness constraint, so this
// is defense in depth, not the only check.
func validateEventKindShape(input EventKindInput) error {
	if err := apperror.ValidateRequired("name", input.Name); err != nil {
		return err
	}
	if err := apperror.ValidateStringLength("name", input.Name, maxEventKindNameLength); err != nil {
		return err
	}
	if err := apperror.ValidateRequired("slug", input.Slug); err != nil {
		return err
	}
	if err := apperror.ValidateStringLength("slug", input.Slug, maxEventKindSlugLength); err != nil {
		return err
	}
	if !slugPattern.MatchString(input.Slug) {
		return apperror.NewValidation("slug must be lowercase letters, digits and hyphens")
	}
	if err := validateIconAndColor(input.Icon, input.Color); err != nil {
		return err
	}
	if input.DefaultAnnounced != "" && !IsSupportedAnnounced(input.DefaultAnnounced) {
		return apperror.NewValidation("default_announced must be \"" + AnnouncedAhead + "\" or \"" + AnnouncedOnDay + "\"")
	}
	return nil
}

// validateIconAndColor checks icon/color length THEN pattern, as two
// independent rules: a value can fail either one without the other (a
// too-long-but-well-formed icon, or a short-but-invalid one).
func validateIconAndColor(icon, color string) error {
	if err := apperror.ValidateStringLength("icon", icon, maxEventKindIconLength); err != nil {
		return err
	}
	if !faIconPattern.MatchString(icon) {
		return apperror.NewBadRequest("icon must be a Font Awesome class name (fa-lowercase-with-hyphens)")
	}
	if err := apperror.ValidateStringLength("color", color, apperror.MaxColorLength); err != nil {
		return err
	}
	if !hexColorPattern.MatchString(color) {
		return apperror.NewBadRequest("color must be a hex color (#rgb or #rrggbb)")
	}
	return nil
}

// maxEventKindIconLength is calendar_event_kinds.icon's own width — matches
// apperror.MaxIconLength today, named separately so the two can diverge
// without a caller silently picking up an unrelated column's limit.
const maxEventKindIconLength = apperror.MaxIconLength

func (s *calendarService) ListEventKinds(ctx context.Context, campaignID string) ([]EventKind, error) {
	kinds, err := s.kindRepo.List(ctx, campaignID)
	if err != nil {
		return nil, fmt.Errorf("list event kinds: %w", err)
	}
	return kinds, nil
}

func (s *calendarService) CreateEventKind(ctx context.Context, campaignID string, input EventKindInput) (*EventKind, error) {
	if input.DefaultAnnounced == "" {
		input.DefaultAnnounced = AnnouncedOnDay
	}
	if err := validateEventKindShape(input); err != nil {
		return nil, err
	}
	kind, err := s.kindRepo.Create(ctx, campaignID, input)
	if err != nil {
		return nil, err // apperror.NewConflict on duplicate slug, propagated as-is
	}
	return kind, nil
}

// UpdateEventKind applies a partial update to an event kind (load-merge-
// write, see UpdateEventKindInput's doc comment). GetByID is already
// campaign-scoped (returns nil for a kind belonging to another campaign),
// so this can't reach across tenants by guessing a numeric id.
func (s *calendarService) UpdateEventKind(ctx context.Context, kindID int, campaignID string, input UpdateEventKindInput) error {
	kind, err := s.kindRepo.GetByID(ctx, kindID, campaignID)
	if err != nil {
		return fmt.Errorf("get event kind for update: %w", err)
	}
	if kind == nil {
		return apperror.NewNotFound("event kind not found")
	}

	name := input.Name
	if name == "" {
		return apperror.NewValidation("event kind name is required")
	}
	if err := apperror.ValidateStringLength("name", name, maxEventKindNameLength); err != nil {
		return err
	}
	slug := input.Slug.Val(kind.Slug)
	if err := apperror.ValidateRequired("slug", slug); err != nil {
		return err
	}
	if err := apperror.ValidateStringLength("slug", slug, maxEventKindSlugLength); err != nil {
		return err
	}
	if !slugPattern.MatchString(slug) {
		return apperror.NewValidation("slug must be lowercase letters, digits and hyphens")
	}
	icon := input.Icon.Val(kind.Icon)
	color := input.Color.Val(kind.Color)
	if err := validateIconAndColor(icon, color); err != nil {
		return err
	}
	defaultAnnounced := input.DefaultAnnounced.Val(kind.DefaultAnnounced)
	if defaultAnnounced != "" && !IsSupportedAnnounced(defaultAnnounced) {
		return apperror.NewValidation("default_announced must be \"" + AnnouncedAhead + "\" or \"" + AnnouncedOnDay + "\"")
	}

	merged := EventKindInput{
		Slug:             slug,
		Name:             name,
		Icon:             icon,
		Color:            color,
		SortOrder:        input.SortOrder.Val(kind.SortOrder),
		DefaultAnnounced: defaultAnnounced,
	}
	if err := s.kindRepo.Update(ctx, kindID, campaignID, merged); err != nil {
		return err
	}
	return nil
}

func (s *calendarService) DeleteEventKind(ctx context.Context, kindID int, campaignID string) error {
	return s.kindRepo.Delete(ctx, kindID, campaignID)
}

// --- Eras (per-calendar, CanAuthorDmOnly — Owner or a granted co-Director) ---

func (s *calendarService) CreateEra(ctx context.Context, calendarID, campaignID string, input EraInput) (*Era, error) {
	if _, err := s.calendarInCampaign(ctx, calendarID, campaignID); err != nil {
		return nil, err
	}
	if err := validateEraShape(input.Name, input.Description, input.Color, input.StartYear, input.StartMonth, input.StartDay, input.EndYear, input.EndMonth, input.EndDay); err != nil {
		return nil, err
	}
	input.Style = eraStyleOrDefault(input.Style)
	if err := validateEraLookFields(input.Color2, input.Style, input.Feel); err != nil {
		return nil, err
	}
	if err := validateOptionalText("dm_note", input.DMNote, apperror.MaxDescriptionLength); err != nil {
		return nil, err
	}
	if err := s.checkLoreEntity(ctx, campaignID, input.LoreEntityID); err != nil {
		return nil, err
	}
	era, err := s.calRepo.CreateEra(ctx, calendarID, input)
	if err != nil {
		return nil, fmt.Errorf("create era: %w", err)
	}
	s.publish(PubStructureUpdated, campaignID, calendarID, nil)
	return era, nil
}

// eraInCalendar loads an era via the UNSCOPED GetEraByID and confirms it
// belongs to calendarID (which the caller has already confirmed belongs to
// campaignID) — GetEraByID's own doc comment warns it must never be called
// with an untrusted id without this check; this is that check.
func (s *calendarService) eraInCalendar(ctx context.Context, eraID int, calendarID string) (*Era, error) {
	era, err := s.calRepo.GetEraByID(ctx, eraID)
	if err != nil {
		return nil, fmt.Errorf("get era: %w", err)
	}
	if era == nil || era.CalendarID != calendarID {
		return nil, apperror.NewNotFound("era not found in calendar")
	}
	return era, nil
}

// UpdateEra applies a partial update to an era (load-merge-write, see
// UpdateEraInput's doc comment).
func (s *calendarService) UpdateEra(ctx context.Context, eraID int, calendarID, campaignID string, input UpdateEraInput) error {
	if _, err := s.calendarInCampaign(ctx, calendarID, campaignID); err != nil {
		return err
	}
	era, err := s.eraInCalendar(ctx, eraID, calendarID)
	if err != nil {
		return err
	}

	name := input.Name
	if name == "" {
		return apperror.NewValidation("era name is required")
	}
	startYear := input.StartYear.Val(era.StartYear)
	startMonth := input.StartMonth.Val(era.StartMonth)
	startDay := input.StartDay.Val(era.StartDay)
	endYear := input.EndYear.Ptr(era.EndYear)
	endMonth := input.EndMonth.Ptr(era.EndMonth)
	endDay := input.EndDay.Ptr(era.EndDay)
	description := input.Description.Ptr(era.Description)
	color := input.Color.Val(era.Color)
	if err := validateEraShape(name, description, color, startYear, startMonth, startDay, endYear, endMonth, endDay); err != nil {
		return err
	}

	merged := EraInput{
		Name:              name,
		StartYear:         startYear,
		StartMonth:        startMonth,
		StartDay:          startDay,
		EndYear:           endYear,
		EndMonth:          endMonth,
		EndDay:            endDay,
		Description:       description,
		Color:             color,
		SortOrder:         input.SortOrder.Val(era.SortOrder),
		Color2:            input.Color2.Ptr(era.Color2),
		Style:             eraStyleOrDefault(input.Style.Val(era.Style)),
		Feel:              input.Feel.Ptr(era.Feel),
		LoreEntityID:      input.LoreEntityID.Ptr(era.LoreEntityID),
		DMNote:            input.DMNote.Ptr(era.DMNote),
		HiddenUntilBegins: input.HiddenUntilBegins.Val(era.HiddenUntilBegins),
	}
	if err := validateEraLookFields(merged.Color2, merged.Style, merged.Feel); err != nil {
		return err
	}
	if err := validateOptionalText("dm_note", merged.DMNote, apperror.MaxDescriptionLength); err != nil {
		return err
	}
	// Only a newly chosen page is checked: one already linked stays valid
	// even if the page has since been hidden from the writer.
	if input.LoreEntityID.Present() {
		if err := s.checkLoreEntity(ctx, campaignID, merged.LoreEntityID); err != nil {
			return err
		}
	}
	// UpdateEra is itself scoped to calendarID (WHERE id = ? AND
	// calendar_id = ?) and returns apperror.NewNotFound on no match.
	if err := s.calRepo.UpdateEra(ctx, calendarID, eraID, merged); err != nil {
		return err
	}
	s.publish(PubStructureUpdated, campaignID, calendarID, nil)
	return nil
}

func (s *calendarService) DeleteEra(ctx context.Context, eraID int, calendarID, campaignID string) error {
	if _, err := s.calendarInCampaign(ctx, calendarID, campaignID); err != nil {
		return err
	}
	if err := s.calRepo.DeleteEra(ctx, calendarID, eraID); err != nil {
		return err
	}
	s.publish(PubStructureUpdated, campaignID, calendarID, nil)
	return nil
}

// validateEraLookFields checks an era's second colour, style and own feel.
func validateEraLookFields(color2 *string, style string, feel *string) error {
	if color2 != nil && !hexColorPattern.MatchString(*color2) {
		return apperror.NewBadRequest("color_2 must be a hex color (#rgb or #rrggbb)")
	}
	if style != EraStyleGas && style != EraStyleInk {
		return apperror.NewBadRequest("style must be gas or ink")
	}
	if feel != nil && !isEraPresetFeel(*feel) {
		return apperror.NewBadRequest("feel must be still, subtle or lively")
	}
	return nil
}

// checkLoreEntity confirms a lore page id names a page in this campaign.
// It asks as the Owner (every era writer is the Owner or a co-Director),
// and refuses when no gate is wired rather than store an unchecked id.
func (s *calendarService) checkLoreEntity(ctx context.Context, campaignID string, id *string) error {
	if id == nil {
		return nil
	}
	if s.entityGate != nil {
		ok, err := s.entityGate.FilterViewableEntityIDs(ctx, campaignID, []string{*id}, permissions.RoleOwner, "")
		if err != nil {
			return fmt.Errorf("check lore page: %w", err)
		}
		if ok[*id] {
			return nil
		}
	}
	return apperror.NewBadRequest("lore page not found in this campaign")
}

// SaveEraLook validates and writes the era look in one transaction. Each
// era's fields are partial: an absent one keeps what is stored.
func (s *calendarService) SaveEraLook(ctx context.Context, calendarID, campaignID string, look EraLook, eras []EraLookEra) error {
	if _, err := s.calendarInCampaign(ctx, calendarID, campaignID); err != nil {
		return err
	}
	if err := validateEraLook(look); err != nil {
		return err
	}
	stored, err := s.calRepo.GetEras(ctx, calendarID)
	if err != nil {
		return fmt.Errorf("load eras: %w", err)
	}
	byID := make(map[int]*Era, len(stored))
	for i := range stored {
		byID[stored[i].ID] = &stored[i]
	}
	writes := make([]EraLookWrite, 0, len(eras))
	for _, in := range eras {
		e, ok := byID[in.ID]
		if !ok {
			return apperror.NewNotFound("era not found in calendar")
		}
		w := EraLookWrite{
			ID:     in.ID,
			Color:  in.Color.Val(e.Color),
			Color2: in.Color2.Ptr(e.Color2),
			Style:  eraStyleOrDefault(in.Style.Val(e.Style)),
			Feel:   in.Feel.Ptr(e.Feel),
		}
		if !hexColorPattern.MatchString(w.Color) {
			return apperror.NewBadRequest("color must be a hex color (#rgb or #rrggbb)")
		}
		if err := validateEraLookFields(w.Color2, w.Style, w.Feel); err != nil {
			return err
		}
		writes = append(writes, w)
	}
	return s.publishAfter(s.calRepo.SaveEraLook(ctx, calendarID, look, writes), PubStructureUpdated, campaignID, calendarID)
}

// ValidateEraLook is the check SaveEraLook runs, for a caller that must
// refuse a bad look before it saves one.
func ValidateEraLook(l EraLook) error { return validateEraLook(l) }

// validateEraLook checks the calendar-wide era look: a known feel and
// numbers inside the fine-tune sliders' range.
func validateEraLook(l EraLook) error {
	if l.Feel != EraFeelCustom && !isEraPresetFeel(l.Feel) {
		return apperror.NewBadRequest("feel must be still, subtle, lively or custom")
	}
	if math.IsNaN(l.Intensity) || l.Intensity < minEraIntensity || l.Intensity > maxEraIntensity {
		return apperror.NewBadRequest(fmt.Sprintf("intensity must be between %g and %g", float64(minEraIntensity), float64(maxEraIntensity)))
	}
	if math.IsNaN(l.Speed) || l.Speed < minEraSpeed || l.Speed > maxEraSpeed {
		return apperror.NewBadRequest(fmt.Sprintf("speed must be between %g and %g", float64(minEraSpeed), float64(maxEraSpeed)))
	}
	return nil
}

// validateEraShape checks the era fields shared by create and (merged)
// update. color is checked against the same closed character class as an
// event kind's — an era's color renders the same way.
func validateEraShape(name string, description *string, color string, startYear, startMonth, startDay int, endYear, endMonth, endDay *int) error {
	if err := apperror.ValidateRequired("name", name); err != nil {
		return err
	}
	if err := apperror.ValidateStringLength("name", name, apperror.MaxNameLength); err != nil {
		return err
	}
	if err := validateOptionalText("description", description, apperror.MaxDescriptionLength); err != nil {
		return err
	}
	if color != "" {
		if err := apperror.ValidateStringLength("color", color, apperror.MaxColorLength); err != nil {
			return err
		}
		if !hexColorPattern.MatchString(color) {
			return apperror.NewBadRequest("color must be a hex color (#rgb or #rrggbb)")
		}
	}
	if endYear != nil {
		em, ed := 1, 1
		if endMonth != nil {
			em = *endMonth
		}
		if endDay != nil {
			ed = *endDay
		}
		if dateLess(*endYear, em, ed, startYear, startMonth, startDay) {
			return apperror.NewValidation("era end date must not be before its start date")
		}
	}
	return nil
}

// --- Moon ---

// SetMoonHidden toggles a moon's visibility to players. CanAuthorDmOnly —
// Owner or a granted co-Director — end to end (the route gates it);
// CalendarRepository.SetMoonHidden is itself scoped to calendarID, so a
// moon belonging to a sibling calendar in the SAME campaign is rejected
// exactly like one from another campaign.
func (s *calendarService) SetMoonHidden(ctx context.Context, moonID int, calendarID, campaignID string, hidden bool) error {
	if _, err := s.calendarInCampaign(ctx, calendarID, campaignID); err != nil {
		return err
	}
	if err := s.calRepo.SetMoonHidden(ctx, calendarID, moonID, hidden); err != nil {
		return err
	}
	s.publish(PubStructureUpdated, campaignID, calendarID, nil)
	return nil
}

// SetMoonStrength sets how strongly the sky shows one moon's colour.
func (s *calendarService) SetMoonStrength(ctx context.Context, moonID int, calendarID, campaignID string, strength *float64) error {
	if _, err := s.calendarInCampaign(ctx, calendarID, campaignID); err != nil {
		return err
	}
	var tint *string
	if strength != nil {
		t, err := MoonStrengthTint(*strength)
		if err != nil {
			return err
		}
		tint = &t
	}
	if err := s.calRepo.SetMoonTint(ctx, calendarID, moonID, tint); err != nil {
		return err
	}
	s.publish(PubStructureUpdated, campaignID, calendarID, nil)
	return nil
}

// SetMoonLook sets a moon's colour and colour strength together.
func (s *calendarService) SetMoonLook(ctx context.Context, moonID int, calendarID, campaignID, color string, strength *float64) error {
	if _, err := s.calendarInCampaign(ctx, calendarID, campaignID); err != nil {
		return err
	}
	color = strings.TrimSpace(color)
	if !hexColorPattern.MatchString(color) {
		return apperror.NewBadRequest("color must be a hex color (#rgb or #rrggbb)")
	}
	var tint *string
	if strength != nil {
		t, err := MoonStrengthTint(*strength)
		if err != nil {
			return err
		}
		tint = &t
	}
	if err := s.calRepo.SetMoonLook(ctx, calendarID, moonID, color, tint); err != nil {
		return err
	}
	s.publish(PubStructureUpdated, campaignID, calendarID, nil)
	return nil
}

// SetMoonPhase sets an existing moon's phase offset and colour.
func (s *calendarService) SetMoonPhase(ctx context.Context, moonID int, calendarID, campaignID string, offset float64, color string) error {
	cal, err := s.calendarInCampaign(ctx, calendarID, campaignID)
	if err != nil {
		return err
	}
	if err := refuseRealTime(cal); err != nil {
		return err
	}
	if math.IsNaN(offset) || math.IsInf(offset, 0) {
		return apperror.NewBadRequest("a moon's phase offset must be a number of days")
	}
	if err := s.calRepo.SetMoonPhase(ctx, calendarID, moonID, offset, normalizeColor(color)); err != nil {
		return err
	}
	s.publish(PubStructureUpdated, campaignID, calendarID, nil)
	return nil
}

// SaveSunLook validates and writes the calendar's sun.
func (s *calendarService) SaveSunLook(ctx context.Context, calendarID, campaignID string, look SunLook) error {
	if _, err := s.calendarInCampaign(ctx, calendarID, campaignID); err != nil {
		return err
	}
	look, err := normalizeSunLook(look)
	if err != nil {
		return err
	}
	return s.publishAfter(s.calRepo.SaveSunLook(ctx, calendarID, look), PubStructureUpdated, campaignID, calendarID)
}

// --- Real-date anchor (preview only; no endpoint writes the anchor) ---

// anchorPreviewWindowYears bounds how far into a calendar's future
// PreviewAnchorMove asks the sessions plugin about: enough to surface "the
// next several sessions" as examples without querying the calendar's entire
// unbounded future.
const anchorPreviewWindowYears = 5

// daysBetween returns the whole-day difference b-a for two DATE-granular
// (no time-of-day) real dates, normalizing away any time-of-day or zone on
// the inputs first — anchor_real_date is a DATE column, so there is never a
// genuine partial-day component to round, but a *time.Time value can still
// carry a non-UTC Location whose wall-clock day would otherwise disagree
// with a plain Sub.
func daysBetween(a, b time.Time) int {
	da := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)
	db := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
	return int(db.Sub(da).Hours() / 24)
}

// anchorPreviewWindowEnd is the far end of the world-date range
// PreviewAnchorMove queries: the calendar's current in-world date out
// anchorPreviewWindowYears years.
func anchorPreviewWindowEnd(cal *Calendar) (year, month, day int) {
	year = cal.CurrentYear + anchorPreviewWindowYears
	month = len(cal.Months)
	if month == 0 {
		return year, 12, 31
	}
	day = cal.MonthDays(month-1, year)
	if day == 0 {
		day = 28
	}
	return year, month, day
}

// PreviewAnchorMove computes, WITHOUT WRITING ANYTHING, what moving
// calendarID's real-date anchor to (newAnchorYear, newAnchorMonth,
// newAnchorDay) <-> newRealDate would do: the day shift every session
// scheduled at a fixed in-world date would see in the REAL (Gregorian) date
// it now lands on, plus up to maxAnchorMovePreviewAffected named examples —
// see AnchorMovePreview's doc comment for the exact shape a future warning
// UI renders from this.
//
// A calendar with no anchor yet needs no warning: nothing was ever mapped,
// so there is nothing to move away from. That case returns
// AnchorMovePreview{FirstTimeSet: true} rather than a delta.
//
// The day-shift math: for a calendar day D, its mapped real date is
// AnchorRealDate + (AbsoluteDay(D) - AbsoluteDay(anchor)) days. Holding a
// session's own in-world date fixed and solving for how its real date
// changes between the old and new anchor collapses to one constant —
// DeltaDays — independent of which in-world day the session falls on: move
// both ends of the anchor by the same amount and nothing downstream moves
// at all, which is exactly what falls out when realDeltaDays equals the
// world-date shift.
func (s *calendarService) PreviewAnchorMove(ctx context.Context, calendarID, campaignID string, newAnchorYear, newAnchorMonth, newAnchorDay int, newRealDate time.Time) (*AnchorMovePreview, error) {
	cal, err := s.calendarInCampaign(ctx, calendarID, campaignID)
	if err != nil {
		return nil, err
	}
	if !cal.HasRealAnchor() {
		return &AnchorMovePreview{FirstTimeSet: true}, nil
	}
	if err := s.loadCalendarGeometry(ctx, cal); err != nil {
		return nil, err
	}

	oldWorldAbs := cal.AbsoluteDay(*cal.AnchorYear, *cal.AnchorMonth, *cal.AnchorDay)
	newWorldAbs := cal.AbsoluteDay(newAnchorYear, newAnchorMonth, newAnchorDay)
	realDeltaDays := daysBetween(*cal.AnchorRealDate, newRealDate)
	deltaDays := realDeltaDays - (newWorldAbs - oldWorldAbs)

	preview := &AnchorMovePreview{DeltaDays: deltaDays}
	if s.gameNights == nil || deltaDays == 0 {
		// No configured lookup, or a no-op move (both ends shifted by the
		// same amount): either way there is nothing to list.
		return preview, nil
	}

	fromYear, fromMonth, fromDay := cal.CurrentYear, cal.CurrentMonth, cal.CurrentDay
	toYear, toMonth, toDay := anchorPreviewWindowEnd(cal)
	sessions, err := s.gameNights.SessionsInWorldDateRange(ctx, campaignID, calendarID,
		fromYear, fromMonth, fromDay, toYear, toMonth, toDay, maxAnchorMovePreviewAffected)
	if err != nil {
		return nil, fmt.Errorf("list sessions affected by anchor move: %w", err)
	}

	anchorReal := time.Date(cal.AnchorRealDate.Year(), cal.AnchorRealDate.Month(), cal.AnchorRealDate.Day(), 0, 0, 0, 0, time.UTC)
	for _, sess := range sessions {
		// The session's own in-world date never moves — what moves is the
		// real date it maps to. oldReal is that mapping under the anchor as
		// it stands today; newReal is the same session shifted by the one
		// constant every session shifts by (see the method doc comment).
		oldReal := anchorReal.AddDate(0, 0, cal.AbsoluteDay(sess.OldWorldYear, sess.OldWorldMonth, sess.OldWorldDay)-oldWorldAbs)
		newReal := oldReal.AddDate(0, 0, deltaDays)
		preview.Affected = append(preview.Affected, AffectedSessionPreview{
			Name:     sess.Name,
			OldYear:  oldReal.Year(),
			OldMonth: int(oldReal.Month()),
			OldDay:   oldReal.Day(),
			NewYear:  newReal.Year(),
			NewMonth: int(newReal.Month()),
			NewDay:   newReal.Day(),
		})
	}
	return preview, nil
}

// SetMonths replaces calendarID's month list. It re-dates nothing: its caller
// (see the interface doc comment) imports into a calendar with no events yet.
// A month edit on a calendar in use goes through ApplyStructureEdit.
func (s *calendarService) SetMonths(ctx context.Context, calendarID, campaignID string, months []MonthInput) error {
	if err := validateMonthInputs(months); err != nil {
		return err
	}
	if _, err := s.calendarInCampaign(ctx, calendarID, campaignID); err != nil {
		return err
	}
	return s.publishAfter(s.calRepo.SetMonths(ctx, calendarID, months), PubStructureUpdated, campaignID, calendarID)
}

// SetWeekdays replaces calendarID's weekday list.
func (s *calendarService) SetWeekdays(ctx context.Context, calendarID, campaignID string, weekdays []WeekdayInput) error {
	if len(weekdays) > maxCalendarWeekdays {
		return apperror.NewBadRequest(fmt.Sprintf("a calendar can have at most %d weekdays", maxCalendarWeekdays))
	}
	for _, w := range weekdays {
		if err := validateStructureName("weekday", w.Name, maxCalendarShortNameLength); err != nil {
			return err
		}
	}
	if _, err := s.calendarInCampaign(ctx, calendarID, campaignID); err != nil {
		return err
	}
	return s.publishAfter(s.calRepo.SetWeekdays(ctx, calendarID, weekdays), PubStructureUpdated, campaignID, calendarID)
}

// SetMoons replaces (upserts by ID, see MoonInput's doc comment)
// calendarID's moon list.
func (s *calendarService) SetMoons(ctx context.Context, calendarID, campaignID string, moons []MoonInput) error {
	if len(moons) > maxCalendarMoons {
		return apperror.NewBadRequest(fmt.Sprintf("a calendar can have at most %d moons", maxCalendarMoons))
	}
	for i := range moons {
		if err := validateStructureName("moon", moons[i].Name, maxCalendarShortNameLength); err != nil {
			return err
		}
		moons[i].Color = normalizeColor(moons[i].Color)
		if err := s.checkLoreEntity(ctx, campaignID, moons[i].LoreEntityID); err != nil {
			return err
		}
	}
	if _, err := s.calendarInCampaign(ctx, calendarID, campaignID); err != nil {
		return err
	}
	return s.publishAfter(s.calRepo.SetMoons(ctx, calendarID, moons), PubStructureUpdated, campaignID, calendarID)
}

// SetSeasons replaces calendarID's season list.
func (s *calendarService) SetSeasons(ctx context.Context, calendarID, campaignID string, seasons []Season) error {
	if len(seasons) > maxCalendarSeasons {
		return apperror.NewBadRequest(fmt.Sprintf("a calendar can have at most %d seasons", maxCalendarSeasons))
	}
	for i := range seasons {
		se := &seasons[i]
		if err := validateStructureName("season", se.Name, maxCalendarShortNameLength); err != nil {
			return err
		}
		if se.WeatherEffect != nil && utf8.RuneCountInString(*se.WeatherEffect) > maxCalendarWeatherEffectLength {
			return apperror.NewBadRequest(fmt.Sprintf("a season's weather effect can be at most %d characters", maxCalendarWeatherEffectLength))
		}
		if se.Description != nil && utf8.RuneCountInString(*se.Description) > apperror.MaxDescriptionLength {
			return apperror.NewBadRequest(fmt.Sprintf("a season's description can be at most %d characters", apperror.MaxDescriptionLength))
		}
		se.Color = normalizeColor(se.Color)
	}
	if _, err := s.calendarInCampaign(ctx, calendarID, campaignID); err != nil {
		return err
	}
	return s.publishAfter(s.calRepo.SetSeasons(ctx, calendarID, seasons), PubStructureUpdated, campaignID, calendarID)
}

// SetCycles replaces calendarID's cycle list, each with its own entries.
func (s *calendarService) SetCycles(ctx context.Context, calendarID, campaignID string, cycles []CycleInput) error {
	if len(cycles) > maxCalendarCycles {
		return apperror.NewBadRequest(fmt.Sprintf("a calendar can have at most %d cycles", maxCalendarCycles))
	}
	for i := range cycles {
		c := &cycles[i]
		if err := validateStructureName("cycle", c.Name, maxCalendarShortNameLength); err != nil {
			return err
		}
		if len(c.Entries) > maxCalendarCycleEntries {
			return apperror.NewBadRequest(fmt.Sprintf("a cycle can have at most %d entries", maxCalendarCycleEntries))
		}
		for _, e := range c.Entries {
			if err := validateStructureName("cycle entry", e.Name, maxCalendarShortNameLength); err != nil {
				return err
			}
		}
	}
	if _, err := s.calendarInCampaign(ctx, calendarID, campaignID); err != nil {
		return err
	}
	return s.publishAfter(s.publishAfter(s.calRepo.SetCycles(ctx, calendarID, cycles), PubCycleChanged, campaignID, calendarID), PubStructureUpdated, campaignID, calendarID)
}

// SetFestivals replaces calendarID's festival list.
func (s *calendarService) SetFestivals(ctx context.Context, calendarID, campaignID string, festivals []FestivalInput) error {
	if len(festivals) > maxCalendarFestivals {
		return apperror.NewBadRequest(fmt.Sprintf("a calendar can have at most %d festivals", maxCalendarFestivals))
	}
	for i := range festivals {
		f := &festivals[i]
		if err := validateStructureName("festival", f.Name, apperror.MaxNameLength); err != nil {
			return err
		}
		if f.Description != nil && utf8.RuneCountInString(*f.Description) > apperror.MaxDescriptionLength {
			return apperror.NewBadRequest(fmt.Sprintf("a festival's description can be at most %d characters", apperror.MaxDescriptionLength))
		}
		f.Color = normalizeOptionalColor(f.Color)
	}
	if _, err := s.calendarInCampaign(ctx, calendarID, campaignID); err != nil {
		return err
	}
	return s.publishAfter(s.publishAfter(s.calRepo.SetFestivals(ctx, calendarID, festivals), PubFestivalChanged, campaignID, calendarID), PubStructureUpdated, campaignID, calendarID)
}

// SetWeather replaces calendarID's current weather reading. Reading it goes
// through weatherRepo.Get inside loadSubresources; SetWeather is only the
// plumbing the campaign-backup importer needs to restore a reading a GM had
// already set before the backup. Per-day readings are SetDayWeather's.
func (s *calendarService) SetWeather(ctx context.Context, calendarID, campaignID string, input WeatherInput) error {
	if _, err := s.calendarInCampaign(ctx, calendarID, campaignID); err != nil {
		return err
	}
	return s.publishAfter(s.weatherRepo.Set(ctx, calendarID, input), PubWeatherChanged, campaignID, calendarID)
}

// --- Day weather ---

// maxDayWeatherBatch caps one day-weather write: a long fantasy year fits,
// an unbounded loop of upserts in one request does not.
const maxDayWeatherBatch = 1000

// Column widths of calendar_weather_days (migration 021).
const (
	maxWeatherPresetIDLength    = 50
	maxWeatherPresetLabelLength = 100
	maxWeatherIconLength        = 50
	maxWeatherColorLength       = 20
	maxWeatherTierLength        = 20
	maxWeatherDirectionLength   = 5
	maxWeatherPrecipTypeLength  = 20
	maxWeatherZoneIDLength      = 50
	maxWeatherZoneNameLength    = 100
	maxWeatherDescriptionLength = 2000
)

// dayOnOrBefore reports whether (y, m, d) is on or before (cy, cm, cd).
// Month numbers are positions in the calendar's month order, so a plain
// tuple comparison is calendar order without loading the months.
func dayOnOrBefore(y, m, d, cy, cm, cd int) bool {
	if y != cy {
		return y < cy
	}
	if m != cm {
		return m < cm
	}
	return d <= cd
}

// ListDayWeather returns a year's (or one month's) day readings for v. A
// viewer who cannot see dm_only content gets only days up to today, and no
// lock state: future days reach players only as a blurred forecast
// (ListWeatherForecast), never as the stored reading. They also get the
// party's weather (place_weather.go): on a day the party was somewhere with
// a climate of its own, that place's reading stands in for the world's. The
// Director gets the stored world readings, which the weather calendar edits.
func (s *calendarService) ListDayWeather(ctx context.Context, calendarID, campaignID string, year, month int, v permissions.Viewer) ([]DayWeather, error) {
	cal, err := s.calendarInCampaignForViewer(ctx, calendarID, campaignID, v)
	if err != nil {
		return nil, err
	}
	out, err := s.listWorldDays(ctx, cal, year, month, v)
	if err == nil && !v.SkipsPerUserRules() {
		out, err = s.overlayParty(ctx, cal, out, year, month, v)
	}
	if err != nil {
		return nil, err
	}
	return s.drawLooks(ctx, cal.ID, out), nil
}

// listWorldDays is the calendar's own readings cut to what v may see.
func (s *calendarService) listWorldDays(ctx context.Context, cal *Calendar, year, month int, v permissions.Viewer) ([]DayWeather, error) {
	director := v.SkipsPerUserRules()
	if !director && year > cal.CurrentYear {
		return []DayWeather{}, nil
	}
	days, err := s.weatherRepo.ListDays(ctx, cal.ID, year, month)
	if err != nil {
		return nil, fmt.Errorf("list day weather: %w", err)
	}
	out := make([]DayWeather, 0, len(days))
	for _, d := range days {
		if director || dayOnOrBefore(d.Year, d.Month, d.Day, cal.CurrentYear, cal.CurrentMonth, cal.CurrentDay) {
			if !director {
				// A player never learns a day is locked.
				d.Locked = nil
			}
			out = append(out, d)
		}
	}
	return out, nil
}

// GetWeatherSettings returns the calendar's climate settings, or the
// defaults when none were stored, so a caller never handles nil.
func (s *calendarService) GetWeatherSettings(ctx context.Context, calendarID, campaignID string, v permissions.Viewer) (*WeatherSettings, error) {
	cal, err := s.calendarInCampaignForViewer(ctx, calendarID, campaignID, v)
	if err != nil {
		return nil, err
	}
	got, err := s.weatherRepo.GetSettings(ctx, calendarID)
	if err != nil {
		return nil, fmt.Errorf("get weather settings: %w", err)
	}
	// ForecastsEnabled lives on the calendar row, not the settings row.
	defaults := WeatherSettings{
		Climate: DefaultWeatherClimate, Continuity: DefaultWeatherContinuity, Kinds: []WeatherKind{},
		ForecastDays: DefaultForecastDays, ForecastsEnabled: cal.ForecastsEnabled,
	}
	if got == nil {
		return &defaults, nil
	}
	got.ForecastsEnabled = cal.ForecastsEnabled
	if got.ForecastDays < 1 || got.ForecastDays > MaxForecastDays {
		got.ForecastDays = DefaultForecastDays
	}
	// Kinds that no longer validate are dropped, not an error: a built-in
	// added since they were saved must not break the page.
	kinds := keepValidWeatherKinds(got.Kinds)
	if !validClimate(got.Climate) {
		// A stored id this build no longer lists falls back rather than
		// handing the generator an id it can't resolve.
		defaults.Kinds = kinds
		defaults.ForecastDays = got.ForecastDays
		return &defaults, nil
	}
	got.Kinds = kinds
	return got, nil
}

// SetWeatherSettings validates and stores the calendar's climate settings.
// Continuity is rounded to the two decimals the column keeps.
func (s *calendarService) SetWeatherSettings(ctx context.Context, calendarID, campaignID string, in WeatherSettings) error {
	if err := validateWeatherSettings(in); err != nil {
		return err
	}
	cal, err := s.calendarInCampaign(ctx, calendarID, campaignID)
	if err != nil {
		return err
	}
	in.Continuity = roundContinuity(in.Continuity)
	in.Kinds, _ = validateWeatherKinds(in.Kinds) // checked above; this is the cleaned copy
	if err := s.weatherRepo.SetSettings(ctx, calendarID, in); err != nil {
		return fmt.Errorf("set weather settings: %w", err)
	}
	// The forecast switch is a calendar setting, so it goes through the same
	// partial update the settings page uses; sending only this field keeps
	// every other calendar field as stored.
	if in.ForecastsEnabled != cal.ForecastsEnabled {
		return s.UpdateCalendar(ctx, calendarID, campaignID, UpdateCalendarInput{
			Name:             cal.Name,
			ForecastsEnabled: patch.Of(in.ForecastsEnabled),
		})
	}
	return nil
}

// LockDayWeather sets or clears the lock on days that already hold a
// reading. Dates are checked like a clear's; a day with no reading is
// skipped by the repository, never created.
func (s *calendarService) LockDayWeather(ctx context.Context, calendarID, campaignID string, dates []DayDate, locked bool) (int, error) {
	if len(dates) > maxDayWeatherBatch {
		return 0, apperror.NewBadRequest(fmt.Sprintf("at most %d days can be locked at once", maxDayWeatherBatch))
	}
	cal, err := s.calendarInCampaign(ctx, calendarID, campaignID)
	if err != nil {
		return 0, err
	}
	if err := s.loadCalendarGeometry(ctx, cal); err != nil {
		return 0, err
	}
	for _, d := range dates {
		if err := validateDayDate(cal, d.Year, d.Month, d.Day); err != nil {
			return 0, err
		}
	}
	n, err := s.weatherRepo.LockDays(ctx, calendarID, dates, locked)
	if err != nil {
		return 0, fmt.Errorf("lock day weather: %w", err)
	}
	return n, nil
}

// ListWeatherForecast returns the forecast for the days after the calendar's
// today, as many as the calendar's forecast setting allows. It is empty when
// forecasts are off or today is not a real day of the calendar. A day with no
// stored reading has nothing to forecast and is skipped. Anyone who can see
// the calendar gets the same entries; the Director's real readings come from
// ListDayWeather and are never replaced by these.
func (s *calendarService) ListWeatherForecast(ctx context.Context, calendarID, campaignID string, v permissions.Viewer) ([]ForecastEntry, error) {
	cal, err := s.calendarInCampaignForViewer(ctx, calendarID, campaignID, v)
	if err != nil {
		return nil, err
	}
	out := []ForecastEntry{}
	if !cal.ForecastsEnabled {
		return out, nil
	}
	if err := s.loadCalendarGeometry(ctx, cal); err != nil {
		return nil, err
	}
	today := DayDate{Year: cal.CurrentYear, Month: cal.CurrentMonth, Day: cal.CurrentDay}
	if validateDayDate(cal, today.Year, today.Month, today.Day) != nil {
		return out, nil
	}
	settings, err := s.weatherRepo.GetSettings(ctx, calendarID)
	if err != nil {
		return nil, fmt.Errorf("get weather settings: %w", err)
	}
	horizon := DefaultForecastDays
	if settings != nil && settings.ForecastDays >= 1 && settings.ForecastDays <= MaxForecastDays {
		horizon = settings.ForecastDays
	}

	// The forecast follows the party: every day ahead is read from the
	// region the party is in today, never from a mark still to come.
	region, err := s.forecastRegion(ctx, cal, today)
	if err != nil {
		return nil, err
	}
	// A month's readings are fetched once however many forecast days land in it.
	type monthKey struct{ year, month int }
	byMonth := map[monthKey]map[int]DayWeather{}
	for lead := 1; lead <= horizon; lead++ {
		date, ok := cal.addDays(today, lead)
		if !ok {
			break
		}
		key := monthKey{date.Year, date.Month}
		days, seen := byMonth[key]
		if !seen {
			rows, err := s.forecastRows(ctx, cal, region, date.Year, date.Month)
			if err != nil {
				return nil, err
			}
			days = make(map[int]DayWeather, len(rows))
			for _, r := range rows {
				days[r.Day] = r
			}
			byMonth[key] = days
		}
		if real, ok := days[date.Day]; ok {
			out = append(out, buildForecastEntry(s.forecastKey, calendarID, date, lead, real))
		}
	}
	return out, nil
}

// SetDayWeather validates and stores day readings. Every date must be a real
// day of this calendar; a generated reading never replaces a manual one
// (WeatherRepository.SetDays).
func (s *calendarService) SetDayWeather(ctx context.Context, calendarID, campaignID string, days []DayWeatherInput) error {
	if len(days) > maxDayWeatherBatch {
		return apperror.NewBadRequest(fmt.Sprintf("at most %d days can be set at once", maxDayWeatherBatch))
	}
	cal, err := s.calendarInCampaign(ctx, calendarID, campaignID)
	if err != nil {
		return err
	}
	if err := s.loadCalendarGeometry(ctx, cal); err != nil {
		return err
	}
	if err := checkDayWeather(cal, days); err != nil {
		return err
	}
	return s.publishAfter(s.weatherRepo.SetDays(ctx, calendarID, days), PubWeatherChanged, campaignID, calendarID)
}

// checkDayWeather validates readings to be stored against cal (geometry
// loaded) and defaults an empty source to manual, in place. SetDayWeather
// and the year-track batch share it so a day is judged the same way on both.
func checkDayWeather(cal *Calendar, days []DayWeatherInput) error {
	seen := make(map[DayDate]bool, len(days))
	for i := range days {
		d := &days[i]
		if err := validateDayDate(cal, d.Year, d.Month, d.Day); err != nil {
			return err
		}
		key := DayDate{d.Year, d.Month, d.Day}
		if seen[key] {
			return apperror.NewBadRequest("a day can appear only once")
		}
		seen[key] = true
		switch d.Source {
		case "":
			d.Source = WeatherSourceManual
		case WeatherSourceManual, WeatherSourceGenerated:
		default:
			return apperror.NewBadRequest("source must be manual or generated")
		}
		if err := validateWeatherInput(d.WeatherInput); err != nil {
			return err
		}
	}
	return nil
}

// ClearDayWeather removes the readings on the given days.
func (s *calendarService) ClearDayWeather(ctx context.Context, calendarID, campaignID string, dates []DayDate) error {
	if len(dates) > maxDayWeatherBatch {
		return apperror.NewBadRequest(fmt.Sprintf("at most %d days can be cleared at once", maxDayWeatherBatch))
	}
	cal, err := s.calendarInCampaign(ctx, calendarID, campaignID)
	if err != nil {
		return err
	}
	if err := s.loadCalendarGeometry(ctx, cal); err != nil {
		return err
	}
	for _, d := range dates {
		if err := validateDayDate(cal, d.Year, d.Month, d.Day); err != nil {
			return err
		}
	}
	return s.publishAfter(s.weatherRepo.ClearDays(ctx, calendarID, dates), PubWeatherChanged, campaignID, calendarID)
}

// maxDayWeatherYear bounds a day reading's year well inside the INT column,
// so an absurd year fails as a 400 rather than a driver error.
const maxDayWeatherYear = 1_000_000

// validateDayDate rejects a date that is not a day of cal (geometry loaded).
func validateDayDate(cal *Calendar, year, month, day int) error {
	if year < -maxDayWeatherYear || year > maxDayWeatherYear {
		return apperror.NewBadRequest(fmt.Sprintf("year must be between %d and %d", -maxDayWeatherYear, maxDayWeatherYear))
	}
	if month < 1 || month > len(cal.Months) {
		return apperror.NewBadRequest(fmt.Sprintf("month %d is not a month of this calendar", month))
	}
	if day < 1 || day > cal.MonthDays(month-1, year) {
		return apperror.NewBadRequest(fmt.Sprintf("day %d is not a day of month %d in year %d", day, month, year))
	}
	return nil
}

// validateWeatherInput holds a reading to its columns' widths and to
// physically sensible numbers, so bad input fails as a clean 400.
func validateWeatherInput(in WeatherInput) error {
	for _, f := range []struct {
		name string
		v    *string
		max  int
	}{
		{"preset_id", in.PresetID, maxWeatherPresetIDLength},
		{"preset_label", in.PresetLabel, maxWeatherPresetLabelLength},
		{"icon", in.Icon, maxWeatherIconLength},
		{"color", in.Color, maxWeatherColorLength},
		{"wind_speed_tier", in.WindSpeedTier, maxWeatherTierLength},
		{"wind_direction", in.WindDirection, maxWeatherDirectionLength},
		{"precipitation_type", in.PrecipitationType, maxWeatherPrecipTypeLength},
		{"zone_id", in.ZoneID, maxWeatherZoneIDLength},
		{"zone_name", in.ZoneName, maxWeatherZoneNameLength},
		{"description", in.Description, maxWeatherDescriptionLength},
	} {
		if err := validateOptionalText(f.name, f.v, f.max); err != nil {
			return err
		}
	}
	if in.Color != nil && *in.Color != "" && !hexColorPattern.MatchString(*in.Color) {
		return apperror.NewBadRequest("color must be a hex color (#rgb or #rrggbb)")
	}
	if t := in.TemperatureCelsius; t != nil && (math.IsNaN(*t) || *t < -100 || *t > 100) {
		return apperror.NewBadRequest("temperature_celsius must be between -100 and 100")
	}
	if w := in.WindSpeedKPH; w != nil && (math.IsNaN(*w) || *w < 0 || *w > 1000) {
		return apperror.NewBadRequest("wind_speed_kph must be between 0 and 1000")
	}
	if d := in.WindDirectionDeg; d != nil && (*d < 0 || *d > 359) {
		return apperror.NewBadRequest("wind_direction_degrees must be between 0 and 359")
	}
	if p := in.PrecipitationIntensity; p != nil && (math.IsNaN(*p) || *p < 0 || *p > 1) {
		return apperror.NewBadRequest("precipitation_intensity must be between 0 and 1")
	}
	return nil
}

// validateMonthInputs holds a whole-list month write to the limits an
// uploaded calendar file gets. The campaign backup import writes through
// SetMonths without going through the import parsers.
func validateMonthInputs(months []MonthInput) error {
	if len(months) > maxCalendarMonths {
		return apperror.NewBadRequest(fmt.Sprintf("a calendar can have at most %d months", maxCalendarMonths))
	}
	for _, m := range months {
		if m.Days < 1 || m.Days > maxCalendarMonthDays || m.LeapYearDays > maxCalendarMonthDays {
			return apperror.NewBadRequest(fmt.Sprintf("month %q must have between 1 and %d days", m.Name, maxCalendarMonthDays))
		}
		if err := validateStructureName("month", m.Name, maxCalendarShortNameLength); err != nil {
			return err
		}
	}
	return nil
}

// validateStructureName refuses a month, weekday, moon or season name longer
// than its column, with a clear message rather than a database error.
func validateStructureName(kind, name string, maxLen int) error {
	if utf8.RuneCountInString(name) > maxLen {
		return apperror.NewBadRequest(fmt.Sprintf("a %s name can be at most %d characters", kind, maxLen))
	}
	return nil
}

// ListAllEventsForCalendar is the unfiltered bulk event read for system
// callers — see the interface doc comment for the trust boundary.
func (s *calendarService) ListAllEventsForCalendar(ctx context.Context, calendarID, campaignID string, v permissions.Viewer) ([]Event, error) {
	if !v.IsSystem() {
		return nil, apperror.NewForbidden("ListAllEventsForCalendar is system-only")
	}
	if _, err := s.calendarInCampaign(ctx, calendarID, campaignID); err != nil {
		return nil, err
	}
	return s.eventRepo.ListAllEvents(ctx, calendarID)
}

// SearchCalendarEvents implements entities.CalendarSearcher — see the
// interface doc comment for the role-only shape and what it does and does
// not filter. Every candidate calendar comes from ListCalendars (role +
// per-user visibility filtered), so a dm_only or otherwise-hidden
// calendar's events are never even searched; within a visible calendar,
// EventRepository.SearchEvents applies the same SQL dm_only filter
// ListEventsForMonth's own read does, and the per-user layer and the
// not-yet-knowable filters (hideFromPlayer) run after it as they do for the
// pages. The searcher is told only a role, not who is
// asking, so an event with its own allow or deny list stays out of a
// non-GM search; the calendar page, which knows the viewer, still shows it
// to whoever may see it. Capped at 10 events per calendar by that same
// query (a search result list, not a full export).
func (s *calendarService) SearchCalendarEvents(ctx context.Context, campaignID, query string, role int) ([]map[string]string, error) {
	v := permissions.RequestViewer(role, "")
	cals, err := s.ListCalendars(ctx, campaignID, v)
	if err != nil {
		return nil, fmt.Errorf("search calendar events: list calendars: %w", err)
	}

	var results []map[string]string
	for _, cal := range cals {
		events, err := s.eventRepo.SearchEvents(ctx, cal.ID, query, role)
		if err != nil {
			return nil, fmt.Errorf("search calendar events: search calendar %s: %w", cal.ID, err)
		}
		events = filterEventsByUser(events, v)
		if events, err = s.hideFromPlayer(ctx, &cal, campaignID, events, v); err != nil {
			return nil, fmt.Errorf("search calendar events: %w", err)
		}
		for _, evt := range events {
			icon := evt.KindIcon
			if icon == "" {
				icon = "fa-calendar-day"
			}
			results = append(results, map[string]string{
				"id":         evt.ID,
				"name":       evt.Name,
				"type_name":  "Calendar Event",
				"type_icon":  icon,
				"type_color": evt.KindColor,
				"url":        fmt.Sprintf("/campaigns/%s/calendars/%s/view", campaignID, cal.ID),
			})
		}
	}
	return results, nil
}

// ListEventsForCalendar implements timeline.CalendarEventLister — see the
// interface doc comment. calendarInCampaignForViewer folds "wrong campaign"
// and "role can't see it" into the same NotFound, which becomes an empty
// slice here rather than an error. Events the role cannot know about yet are
// dropped, and linked pages it can't see are blanked, the same way every
// other event read here does.
func (s *calendarService) ListEventsForCalendar(ctx context.Context, campaignID, calendarID string, role int) ([]Event, error) {
	v := permissions.RequestViewer(role, "")
	cal, err := s.calendarInCampaignForViewer(ctx, calendarID, campaignID, v)
	if err != nil {
		if isCalendarNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	events, err := s.eventRepo.ListAllEvents(ctx, calendarID)
	if err != nil {
		return nil, fmt.Errorf("list events for calendar: %w", err)
	}
	events = filterEventsByUser(events, v)
	if events, err = s.hideFromPlayer(ctx, cal, campaignID, events, v); err != nil {
		return nil, err
	}
	if err := s.redactHiddenEntityLinks(ctx, campaignID, events, v); err != nil {
		return nil, err
	}
	return events, nil
}

// ListErasForCalendar implements timeline.CalendarEraLister — see the
// interface doc comment for why this gates on role alone rather than the
// calendar's own visibility.
func (s *calendarService) ListErasForCalendar(ctx context.Context, campaignID, calendarID string, role int) ([]Era, error) {
	if !permissions.CanSeeDmOnly(role) {
		return nil, nil
	}
	if _, err := s.calendarInCampaign(ctx, calendarID, campaignID); err != nil {
		if isCalendarNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return s.calRepo.GetEras(ctx, calendarID)
}

// --- Shared validation helpers ---

// validateImportCurrentTime checks the imported time of day against the day
// length the calendar will be created with (CreateCalendar's own 24/60
// defaults when the import leaves them 0).
func validateImportCurrentTime(ir *ImportResult) error {
	hours, minutes := ir.Settings.HoursPerDay, ir.Settings.MinutesPerHour
	if hours <= 0 {
		hours = 24
	}
	if minutes <= 0 {
		minutes = 60
	}
	if ir.Today.Hour < 0 || ir.Today.Hour >= hours {
		return apperror.NewValidation(fmt.Sprintf("current_hour must be between 0 and %d", hours-1))
	}
	if ir.Today.Minute < 0 || ir.Today.Minute >= minutes {
		return apperror.NewValidation(fmt.Sprintf("current_minute must be between 0 and %d", minutes-1))
	}
	return nil
}

// validateImportCurrentDate checks month/day (already resolved from either
// the import file or a caller override — see CreateCalendarFromImport)
// against the import's OWN month structure (ir.Months), the same shape
// CalendarRepository.ApplyImport is about to write.
//
// A month/day pair that looks fine to the human confirming it in the wizard
// but doesn't fit the structure that same import describes (an off-by-one
// in a hand-edited file, or a malicious upload) is rejected here rather
// than silently landing in current_month/current_day, where every later
// date computation trusts it unchecked.
func validateImportCurrentDate(ir *ImportResult, year, month, day int) error {
	n := len(ir.Months)
	if n == 0 {
		// No month structure to check against yet — CalendarRepository.
		// ApplyImport / the wizard surface a months-less import as its own,
		// separate problem; nothing for this check to compare against.
		return nil
	}
	if month < 1 || month > n {
		return apperror.NewValidation(fmt.Sprintf(
			"current_month must be between 1 and %d for this calendar's %d months", n, n))
	}
	m := ir.Months[month-1]
	// MonthDays is the count the saved calendar will use, leap rule included.
	cal := &Calendar{Mode: ir.Settings.Mode, TracksRealTime: ir.Settings.TracksRealTime,
		LeapYearEvery: ir.Settings.LeapYearEvery, LeapYearOffset: ir.Settings.LeapYearOffset}
	for _, im := range ir.Months {
		cal.Months = append(cal.Months, Month{Days: im.Days, LeapYearDays: im.LeapYearDays})
	}
	days := cal.MonthDays(month-1, year)
	if days < 1 {
		days = 1
	}
	if day < 1 || day > days {
		return apperror.NewValidation(fmt.Sprintf(
			"current_day must be between 1 and %d for month %q", days, m.Name))
	}
	return nil
}

// validateEventCosmeticLengths enforces calendar_events' own color/icon/tier
// column widths and, for color/icon, the same closed character class an
// event kind's own values go through. All three are optional overrides of
// the event's kind (nil/empty means "inherit"), so an absent or blank value
// is not checked.
func validateEventCosmeticLengths(color, icon, tier *string) error {
	if color != nil && *color != "" {
		if err := apperror.ValidateStringLength("color", *color, maxEventColorLength); err != nil {
			return err
		}
		if !hexColorPattern.MatchString(*color) {
			return apperror.NewBadRequest("color must be a hex color (#rgb or #rrggbb)")
		}
	}
	if icon != nil && *icon != "" {
		if err := apperror.ValidateStringLength("icon", *icon, maxEventIconLength); err != nil {
			return err
		}
		if !faIconPattern.MatchString(*icon) {
			return apperror.NewBadRequest("icon must be a Font Awesome class name (fa-lowercase-with-hyphens)")
		}
	}
	if tier != nil {
		if err := apperror.ValidateStringLength("tier", *tier, maxEventTierLength); err != nil {
			return err
		}
	}
	return nil
}

// validateOptionalText checks an optional field against maxLen when it is
// present, so a value that doesn't fit its column fails as a clean
// apperror rather than reaching the driver as a raw "data too long" error.
func validateOptionalText(field string, value *string, maxLen int) error {
	if value == nil {
		return nil
	}
	return apperror.ValidateStringLength(field, *value, maxLen)
}

// validateVisibilityRulesJSON rejects a malformed visibility_rules blob
// before it reaches storage, mirroring timeline's validateVisibilityRules.
func validateVisibilityRulesJSON(rulesJSON *string) error {
	if rulesJSON == nil || *rulesJSON == "" {
		return nil
	}
	var rules VisibilityRules
	if err := json.Unmarshal([]byte(*rulesJSON), &rules); err != nil {
		return apperror.NewValidation("visibility_rules must be valid JSON: " + err.Error())
	}
	return nil
}

// hasVisibilityRules reports whether rulesJSON names any player to allow or deny.
func hasVisibilityRules(rulesJSON *string) bool {
	r := ParseVisibilityRules(rulesJSON)
	return r != nil && (len(r.AllowedUsers) > 0 || len(r.DeniedUsers) > 0)
}

// derefString returns "" for a nil pointer, the pointee otherwise — used for
// validating an optional *string against a fixed accepted set.
func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// sanitizeDescriptionHTML sanitizes an optional incoming description_html on
// CREATE, mirroring timeline.CreateStandaloneEvent's rich-text handling: nil
// or empty input carries no HTML forward. A description is served as stored
// to everyone who sees its event (the event's visibility is what hides it),
// so GM-only parts that arrive through the API or an import are dropped.
func sanitizeDescriptionHTML(html *string) *string {
	if html == nil || *html == "" {
		return nil
	}
	sanitized := sanitize.StripSecretsHTML(sanitize.HTML(*html))
	return &sanitized
}

// publicDescription drops GM-only parts from an event's ProseMirror
// description, for the same reason as sanitizeDescriptionHTML. Plain text
// comes back as it is.
func publicDescription(desc *string) *string {
	if desc == nil || !sanitize.HasSecrets(*desc, "") {
		return desc
	}
	s := sanitize.StripSecretsJSON(*desc)
	return &s
}

// sanitizeDescriptionHTMLField sanitizes a PRESENT patch.Field[string] on
// UPDATE: a present-but-empty or explicit-null field clears the stored HTML,
// a present non-empty value is sanitized. Callers must check
// field.Present() themselves first (an absent field must preserve the
// stored HTML untouched, never reach this function).
func sanitizeDescriptionHTMLField(field patch.Field[string]) *string {
	v, ok := field.Get()
	if !ok || v == "" {
		return nil
	}
	sanitized := sanitize.StripSecretsHTML(sanitize.HTML(v))
	return &sanitized
}
