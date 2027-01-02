// Package calendar provides a custom fantasy calendar system for campaigns.
// Supports non-Gregorian months, named weekdays, moons with phase tracking,
// named seasons, and events linked to entities. Each campaign can have
// multiple calendars (one marked as default); the addon must be enabled
// per-campaign.
package calendar

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// VisibilityRules defines per-user visibility overrides for calendar events.
// If AllowedUsers is set, only those users can see the item (whitelist).
// If DeniedUsers is set, those users cannot see the item (blacklist).
// AllowedUsers takes precedence: if set, DeniedUsers is ignored.
type VisibilityRules struct {
	AllowedUsers []string `json:"allowed_users,omitempty"`
	DeniedUsers  []string `json:"denied_users,omitempty"`
}

// ParseVisibilityRules parses raw JSON (Calendar.VisibilityRules or
// Event.VisibilityRules) into a *VisibilityRules, or nil when unset. Shared
// by both owners of a visibility_rules column so the parse can't drift
// between them; Event additionally exposes it as a method (below) for
// existing callers.
func ParseVisibilityRules(raw *string) *VisibilityRules {
	if raw == nil || *raw == "" {
		return nil
	}
	var rules VisibilityRules
	if err := json.Unmarshal([]byte(*raw), &rules); err != nil {
		return nil
	}
	return &rules
}

// Allows reports whether userID may see an item carrying these rules — a
// nil receiver (no rules stored) allows everyone. This is a VERBATIM MIRROR
// of maps.VisibilityRules.Allows (internal/plugins/maps/model.go) and the
// allow/deny half of timeline's canUserView: cross-plugin repo/model access
// is forbidden (plugins reach each other only through service interfaces),
// so the policy is replicated rather than imported.
//
// SECURITY-SENSITIVE: keep in lockstep with maps' and timeline's twins,
// including the ADR-049 DeniesAnonymous check — a logged-out viewer can't be
// proven not to be the specific player a deny list names, so a non-empty
// DeniedUsers excludes them too, even though they match no literal entry.
func (v *VisibilityRules) Allows(userID string) bool {
	if v == nil {
		return true
	}
	if permissions.DeniesAnonymous(v.DeniedUsers, userID) {
		return false
	}
	for _, id := range v.DeniedUsers {
		if id == userID {
			return false
		}
	}
	if len(v.AllowedUsers) == 0 {
		return true
	}
	for _, id := range v.AllowedUsers {
		if id == userID {
			return true
		}
	}
	return false
}

// UpdateEventVisibilityInput is the validated input for updating event
// visibility. Visibility stays a plain string: this is a "set visibility"
// action, not a general settings save, so the caller always states the new
// visibility outright — there is no absent-preserves case for it (see
// governedFieldExceptions in internal/patch/partial_update_contract_test.go).
// VisibilityRules is patch.Field so a visibility-only call (flip
// everyone/dm_only) can leave an existing per-user rules blob untouched:
// absent preserves it, explicit null clears it, a value replaces it.
// Announced is "" to leave the stored setting alone, or AnnouncedAhead /
// AnnouncedOnDay to set it in the same write as the visibility, so a reveal
// is never half applied (shown, but still under the wrong announce rule).
type UpdateEventVisibilityInput struct {
	Visibility      string
	VisibilityRules patch.Field[string]
	Announced       string
}

// CalendarEventDate is a lightweight (calendar, date, name) tuple from the
// batch upcoming read — kept minimal so the cross-calendar query stays cheap.
type CalendarEventDate struct {
	CalendarID string
	Year       int
	Month      int
	Day        int
	Name       string
}

// Calendar mode constants.
const (
	// ModeFantasy indicates a fully custom fantasy calendar.
	ModeFantasy = "fantasy"
	// ModeRealLife indicates a Gregorian calendar synced to real-world time.
	ModeRealLife = "reallife"
)

// Calendar is the top-level calendar definition for a campaign.
type Calendar struct {
	ID               string  `json:"id"`
	CampaignID       string  `json:"campaign_id"`
	Mode             string  `json:"mode"` // "fantasy" or "reallife"
	Name             string  `json:"name"`
	Description      *string `json:"description,omitempty"`
	EpochName        *string `json:"epoch_name,omitempty"`
	CurrentYear      int     `json:"current_year"`
	CurrentMonth     int     `json:"current_month"`
	CurrentDay       int     `json:"current_day"`
	HoursPerDay      int     `json:"hours_per_day"`
	MinutesPerHour   int     `json:"minutes_per_hour"`
	SecondsPerMinute int     `json:"seconds_per_minute"`
	CurrentHour      int     `json:"current_hour"`
	CurrentMinute    int     `json:"current_minute"`
	LeapYearEvery    int     `json:"leap_year_every"`
	LeapYearOffset   int     `json:"leap_year_offset"`
	SortOrder        int     `json:"sort_order"`
	IsDefault        bool    `json:"is_default"`
	// Hemisphere flips how a real-world calendar's seasons read (winter in
	// the north is summer in the south); nil means unset (every fantasy
	// calendar, and a real-world one whose owner hasn't chosen yet).
	Hemisphere *string `json:"hemisphere,omitempty"`
	// ForecastsEnabled gates the one exception to "players never learn a
	// future day's weather before it happens": off by default, and even on,
	// a forecast only ever describes days ahead of the current one.
	ForecastsEnabled bool `json:"forecasts_enabled"`
	// MonthStartsNewWeek makes day 1 of every month the first weekday, with
	// intercalary festival days belonging to no week, so a festival never
	// shifts the weekdays that follow it (a Harptos-style calendar: ten-day
	// "tendays" that reset every month, with 1-day festivals between months
	// belonging to no week at all). WeekdayIndex is the single reader of this
	// switch for placing a day in its week; week-based repeats follow the
	// same weeks (occursOnGridWeek), so the two can never disagree.
	MonthStartsNewWeek bool `json:"month_starts_new_week"`
	// AskWhenDayPasses lets the events whose bell is rung (Event.AskAfter)
	// wait to be answered once today moves past them (look_back.go). On by
	// default; the owner turns it off in Calendar settings.
	AskWhenDayPasses bool `json:"ask_when_day_passes"`
	// AskAtNightEnd holds those events back until a game night is marked
	// played, and then asks about them all at once.
	AskAtNightEnd bool `json:"ask_at_night_end"`
	// LookedBack* is the day the Director has looked back up to, nil until
	// today first moves forward. LookBackTo* is today as it stood when a
	// game night was last marked played. Server-side bookkeeping only.
	LookedBackYear  *int `json:"-"`
	LookedBackMonth *int `json:"-"`
	LookedBackDay   *int `json:"-"`
	LookBackToYear  *int `json:"-"`
	LookBackToMonth *int `json:"-"`
	LookBackToDay   *int `json:"-"`
	// Per-calendar visibility, mirroring the event model: Visibility is
	// "everyone" | "dm_only"; VisibilityRules is the optional
	// {allowed_users,denied_users} JSON allow/deny override. Resolved by
	// canUserView / filterCalendarsByUser.
	Visibility      string  `json:"visibility"`
	VisibilityRules *string `json:"visibility_rules,omitempty"`
	// Real-time (wall-clock) mode: a flag on `reallife` mode, not a separate
	// mode. TracksRealTime=1 makes the loader compute Current* from the wall
	// clock in RealTimeZone and the date-writers reject manual changes; =0 is
	// stored-not-computed. RealTimeZone is the IANA anchor, required at enable.
	// TracksRealTime is wire-exposed (UsesRealTime gates MonthDays/absDayIndex/
	// WeekdayIndex on it, not on Mode alone, so the browser's CalDate/SkyWorld
	// mirrors need it to pick the same branch). RealTimeZone stays off the
	// wire; the calendar page hands it to members alone, for game-night
	// times (CalendarViewData.Zone).
	TracksRealTime bool    `json:"tracks_real_time"`
	RealTimeZone   *string `json:"-"`
	// The real-date anchor: one in-world date and the Gregorian date it
	// equals, from which every other day follows by AbsoluteDay arithmetic.
	//
	// All four or none: a partial anchor maps nothing, so HasRealAnchor()
	// requires the set. No code sets them; PreviewAnchorMove only reads them.
	// The real date carries no zone and no time.
	AnchorYear     *int       `json:"anchor_year,omitempty"`
	AnchorMonth    *int       `json:"anchor_month,omitempty"`
	AnchorDay      *int       `json:"anchor_day,omitempty"`
	AnchorRealDate *time.Time `json:"anchor_real_date,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	// SkyLand is the painted land behind the sky pane for the viewer who
	// asked: one of SkyLands. Worked out per request, never stored.
	SkyLand string `json:"sky_land,omitempty"`
	// SkySeasons is when that land wears its autumn and its winter, for
	// whatever day the sky shows. Empty where it is always warm. Worked out
	// per request.
	SkySeasons []SkySeasonSpan `json:"sky_seasons,omitempty"`
	// SkyPlace is the sky the party's place always has, nil for the world's
	// own. It changes what the sky draws, never the weather or the date.
	SkyPlace *PlaceSky `json:"sky_place,omitempty"`
	// SkyNow is the sky the Director is showing everyone for a while, in
	// place of the day's own (sky_show.go). Never stored.
	SkyNow *SkyNow `json:"sky_now,omitempty"`

	// EraLook is how the eras look behind the month (migration 024).
	EraLook EraLook `json:"era_look"`

	// Sun is the kind of star the sky draws (migration 030).
	Sun SunLook `json:"sun"`

	// Eager-loaded sub-resources (populated by service, not by every query).
	Months   []Month   `json:"months,omitempty"`
	Weekdays []Weekday `json:"weekdays,omitempty"`
	Moons    []Moon    `json:"moons,omitempty"`
	Seasons  []Season  `json:"seasons,omitempty"`
	Eras     []Era     `json:"eras,omitempty"`
	// EventKinds is the campaign's shared kind list (see EventKind), not this
	// calendar's own — every calendar in a campaign sees the same kinds.
	EventKinds []EventKind `json:"event_kinds,omitempty"`
	Cycles     []Cycle     `json:"cycles,omitempty"`
	Festivals  []Festival  `json:"festivals,omitempty"`
	// Weather is nil when no row exists in calendar_weather for this
	// calendar, so the settings page can render current state without a
	// second handler-side fetch.
	Weather *Weather `json:"weather,omitempty"`
}

// GetCampaignID returns the campaign ID this calendar belongs to.
// Implements middleware.CampaignScoped for IDOR protection.
func (c *Calendar) GetCampaignID() string {
	return c.CampaignID
}

// IsRealLife returns true if this calendar syncs to real-world time.
func (c *Calendar) IsRealLife() bool {
	return c.Mode == ModeRealLife
}

// UsesRealTime reports whether this calendar computes its current date from
// the wall clock (and rejects manual date changes). It is the single
// predicate gating the real-time seam, the manual-date-write guard, and the
// stdlib month geometry, so all three agree. Keyed on the flag, not just the
// mode, so a `reallife`-but-manual calendar (TracksRealTime=0) behaves exactly
// as before real-time support existed. A nil/blank RealTimeZone is handled by
// the loader's fail-safe (serve the stored date, never 500).
func (c *Calendar) UsesRealTime() bool {
	return c.Mode == ModeRealLife && c.TracksRealTime
}

// gregorianLeapOffset is the leap offset a real-world calendar is created
// with. A plain "every 4 years" cannot say which century years are common, so
// the pair (4, this) stands for the whole Gregorian rule. Calendars made
// without it keep the count they were made with.
const gregorianLeapOffset = 2000

// countsGregorian reports whether days are counted by the real calendar: one
// that follows the clock, or a real-world one with the Gregorian leap pair and
// the real months still in place.
func (c *Calendar) countsGregorian() bool {
	if c.UsesRealTime() {
		return true
	}
	if c.Mode != ModeRealLife || c.LeapYearEvery != 4 || c.LeapYearOffset != gregorianLeapOffset || len(c.Months) != len(gregorianMonthDefs) {
		return false
	}
	for i, m := range gregorianMonthDefs {
		if c.Months[i].Days != m.days || c.Months[i].LeapYearDays != m.leapYearDays {
			return false
		}
	}
	return true
}

// LeapRule is the leap interval and offset for a reader that does its own day
// count: (4, gregorianLeapOffset) when, and only when, the real calendar rules.
func (c *Calendar) LeapRule() (every, offset int) {
	if c.countsGregorian() {
		return 4, gregorianLeapOffset
	}
	if c.LeapYearEvery == 4 && c.LeapYearOffset == gregorianLeapOffset {
		return 4, 0 // the same years, without the pair's meaning
	}
	return c.LeapYearEvery, c.LeapYearOffset
}

// followRealClock sets a real-time calendar's current date and time from now
// in its zone. The stored date is only what the calendar held when it was
// created or last saved, so every read takes the clock instead. A missing or
// unknown zone keeps the stored date rather than failing the read.
func (c *Calendar) followRealClock(now time.Time) {
	if !c.UsesRealTime() || c.RealTimeZone == nil || *c.RealTimeZone == "" {
		return
	}
	loc, err := time.LoadLocation(*c.RealTimeZone)
	if err != nil {
		return
	}
	t := now.In(loc)
	c.CurrentYear, c.CurrentMonth, c.CurrentDay = t.Year(), int(t.Month()), t.Day()
	c.CurrentHour, c.CurrentMinute = t.Hour(), t.Minute()
}

// IsLeapYear returns true if the given year is a leap year according to
// the calendar's leap year configuration. LeapYearEvery=0 means no leap years.
func (c *Calendar) IsLeapYear(year int) bool {
	if c.LeapYearEvery <= 0 {
		return false
	}
	return (year-c.LeapYearOffset)%c.LeapYearEvery == 0
}

// YearLength returns the total number of days in a year by summing all month
// lengths. Does not account for leap year — use YearLengthForYear for that.
func (c *Calendar) YearLength() int {
	total := 0
	for _, m := range c.Months {
		total += m.Days
	}
	return total
}

// YearLengthForYear returns the total days in a specific year, including
// leap year extra days if applicable.
func (c *Calendar) YearLengthForYear(year int) int {
	total := 0
	isLeap := c.IsLeapYear(year)
	for _, m := range c.Months {
		total += m.Days
		if isLeap {
			total += m.LeapYearDays
		}
	}
	return total
}

// MonthDays returns the number of days in a month for a given year,
// accounting for leap year extra days.
//
// Calendars on the real count (countsGregorian) derive month length from the proleptic
// Gregorian stdlib (daysInGregorianMonth — correct 4/100/400 leap rule)
// instead of the configurable LeapYearEvery/IsLeapYear fields, which cannot
// express Gregorian (with LeapYearEvery=4 they render Feb 2100 as 29). Every
// other calendar keeps its configured geometry unchanged.
func (c *Calendar) MonthDays(monthIdx int, year int) int {
	if monthIdx < 0 || monthIdx >= len(c.Months) {
		return 0
	}
	if c.countsGregorian() {
		return daysInGregorianMonth(year, monthIdx+1)
	}
	days := c.Months[monthIdx].Days
	if c.IsLeapYear(year) {
		days += c.Months[monthIdx].LeapYearDays
	}
	// Every consumer reads a month's length from here, so bounding it here
	// keeps any per-day loop finite whatever a stored row holds.
	return min(days, maxCalendarMonthDays)
}

// WeekLength returns the number of days in a week (number of weekdays).
func (c *Calendar) WeekLength() int {
	return len(c.Weekdays)
}

// GridFirstWeekday is the weekday index a month grid starts each row on. A
// real-world calendar keeps its weekdays Monday to Sunday (WeekdayIndex's
// real-time branch depends on that order), but its grid starts on Sunday like
// a wall calendar. Every other calendar starts on its own first weekday. Only
// the grid layout reads this; weekday rules and recurrences keep the stored
// order.
func (c *Calendar) GridFirstWeekday(weekLen int) int {
	if weekLen != 7 || !c.IsRealLife() {
		return 0
	}
	if c.UsesRealTime() || (len(c.Weekdays) == 7 && c.Weekdays[6].Name == "Sunday") {
		return 6
	}
	return 0
}

// Recurrence type constants. The first five mirror the sessions plugin's
// vocabulary (internal/plugins/sessions/model.go) so the two share semantics;
// RecurrenceByRule is the calendar's own. Any other or empty recurrence_type
// renders once at its stored date.
//
// This block is the accepted set, stated exactly once. CreateEventAPI /
// UpdateEventAPI validate an inbound recurrence_type against these
// constants plus the empty string and reject anything else with a 400.
// Adding a member here widens what the API accepts, so a new constant is a
// wire-contract change, not a rename.
const (
	RecurrenceWeekly   = "weekly"   // every week, on the base date's weekday
	RecurrenceBiWeekly = "biweekly" // every 2 weeks
	RecurrenceMonthly  = "monthly"  // same day-of-month each month
	RecurrenceCustom   = "custom"   // every N weeks (RecurrenceInterval)
	RecurrenceYearly   = "yearly"   // same month + day-of-month each year
	RecurrenceByRule   = "rule"     // every day the event's RecurrenceRule matches
)

// RecurrenceTypes is the accepted set as data, for the handlers' input
// validation. It is derived from the constants above rather than re-typed,
// so the handler stays the one validator for one set.
var RecurrenceTypes = []string{
	RecurrenceWeekly, RecurrenceBiWeekly, RecurrenceMonthly,
	RecurrenceCustom, RecurrenceYearly, RecurrenceByRule,
}

// IsSupportedRecurrenceType reports whether t is a recurrence_type the engine
// actually expands. The empty string is accepted and means "not recurring".
//
// The comparison is exact and case-sensitive by design: a case-different
// "WEEKLY" from an integration is rejected loudly rather than coerced, since
// coercion would turn an undocumented spelling into a supported one.
func IsSupportedRecurrenceType(t string) bool {
	if t == "" {
		return true
	}
	for _, ok := range RecurrenceTypes {
		if t == ok {
			return true
		}
	}
	return false
}

// absDayIndex returns a calendar-absolute day number for (year, month, day).
// It is the single place the day-counter choice is made; recurrence expansion
// (OccursOn) and WeekdayIndex's continuous-week branch both consume it, so a
// weekly event and the weekday column it renders on can never disagree.
// month is 1-based.
//
// Real-time (Gregorian) calendars use the proleptic-Gregorian Julian Day
// Number, a true day counter that advances by exactly one across a leap day.
// Every other calendar uses AbsoluteDay, the same leap-aware closed-form
// counter moon-phase math already uses, so recurrence, weekday placement and
// moon phase cannot drift apart. It advances by exactly one per day across
// year 0 and through negative years too, so no two days share an index (a
// leap-unaware count gave a leap year's leap day and the day after it one
// index, and so one weekday).
func (c *Calendar) absDayIndex(year, month, day int) int {
	if c.countsGregorian() {
		return gregorianJDN(year, month, day)
	}
	return c.AbsoluteDay(year, month, day)
}

// monthIsIntercalary reports whether the 1-based month index refers to an
// intercalary (festival) month. Out-of-range indices are not intercalary —
// callers that pass a bad month get "not intercalary" rather than a panic.
func (c *Calendar) monthIsIntercalary(month int) bool {
	i := month - 1
	if i < 0 || i >= len(c.Months) {
		return false
	}
	return c.Months[i].IsIntercalary
}

// WeekdayIndex returns the 0-based index into c.Weekdays that (year, month,
// day) falls on. It is the single function any weekday renderer (grid column,
// list badge) calls to place a day in its week — never absDayIndex's modulo
// directly, so MonthStartsNewWeek's reset/no-week rules apply everywhere or
// nowhere.
//
// OccursOn's week-based recurrence (weekly/biweekly/custom) reads the same
// switch through weekRowIndex, so a repeating event keeps its column in the
// month grid.
//
// Real-time calendars ignore MonthStartsNewWeek entirely: Gregorian weeks are
// always continuous, matching this method's own MonthStartsNewWeek=false
// branch below.
//
// When MonthStartsNewWeek is true, day 1 of every month is always the week's
// first day (a month never inherits a stray offset from the one before it),
// and a day inside an INTERCALARY month belongs to no week at all — it is a
// festival day outside the weekday cycle, so a caller must render it in its
// own between-week band rather than a weekday column. -1 signals that case.
//
// When MonthStartsNewWeek is false (the default), weeks run continuously
// across month boundaries via the reconciled absDayIndex, guarded against a
// negative modulo for a year before the calendar's epoch.
func (c *Calendar) WeekdayIndex(year, month, day int) int {
	if c.WeekLength() <= 0 {
		return 0
	}
	if c.MonthStartsNewWeek && !c.UsesRealTime() {
		return c.weekdayAt(month, day, 0)
	}
	return c.weekdayAt(month, day, c.absDayIndex(year, month, day))
}

// weekdayAt is WeekdayIndex for a caller that already holds the day's
// absDayIndex (a day-by-day walk), so both answer from the same rules.
func (c *Calendar) weekdayAt(month, day, abs int) int {
	wl := c.WeekLength()
	if wl <= 0 {
		return 0
	}
	if c.MonthStartsNewWeek && !c.UsesRealTime() {
		if c.monthIsIntercalary(month) {
			return -1
		}
		return (day - 1) % wl
	}
	return ((abs % wl) + wl) % wl
}

// OccursOn reports whether the event lands on (year, month, day) for cal.
// The single recurrence-expansion predicate; every grid/list projection
// routes through it.
//
// Non-recurring (or legacy/unknown recurrence_type) events match only their
// stored date. Recurring types expand forward from the base date:
//   - weekly/biweekly/custom: every (interval × week) days, base-anchored.
//   - monthly: same day-of-month every interval months, skipped (not
//     clamped) when the month is too short (leap-aware via MonthDays).
//   - yearly: same month/day every interval years, skipped when the year's
//     month is too short for that day.
//
// Recurrence stops at the recurrence-end date (inclusive) and/or after
// RecurrenceMaxOccurrences.
//
// RecurrenceByRule events answer for their base date only here: a rule can
// depend on another event's dates, which this predicate has no way to see.
// Their dates come from the occurrence expander (occurrences.go), which
// every month read goes through.
//
// Multi-day events are not expanded here — OccursOn answers only "does the
// rule put an instance here", not "is this day inside the stored window";
// each consumer decides that separately. The calendar page marks every day
// of the window (_occurringOn, calendar_view.js).
func (e Event) OccursOn(cal *Calendar, year, month, day int) bool {
	onBase := e.Year == year && e.Month == month && e.Day == day
	if !e.IsRecurring || e.RecurrenceType == nil || cal == nil {
		return onBase
	}
	switch *e.RecurrenceType {
	case RecurrenceWeekly, RecurrenceBiWeekly, RecurrenceMonthly, RecurrenceCustom, RecurrenceYearly:
		// expanded below
	default:
		return onBase // legacy / unknown type → single occurrence
	}

	base := cal.absDayIndex(e.Year, e.Month, e.Day)
	target := cal.absDayIndex(year, month, day)
	if target < base {
		return false // recurrence only moves forward from the base date
	}
	if e.RecurrenceEndYear != nil && e.RecurrenceEndMonth != nil && e.RecurrenceEndDay != nil {
		if target > cal.absDayIndex(*e.RecurrenceEndYear, *e.RecurrenceEndMonth, *e.RecurrenceEndDay) {
			return false // past the recurrence-end date
		}
	}

	// YEARLY — the festival branch.
	//
	// A missing day is skipped, never clamped: where the base day does not
	// exist in a later year (a leap day, an intercalary day a cycle omits),
	// the occurrence simply does not happen, rather than silently landing on
	// the wrong day. MonthDays already answers "does this day exist in this
	// year", so this is a lookup, not new arithmetic.
	if *e.RecurrenceType == RecurrenceYearly {
		if month != e.Month || day != e.Day || day > cal.MonthDays(month-1, year) {
			return false
		}
		step := 1
		if e.RecurrenceInterval != nil && *e.RecurrenceInterval > 1 {
			step = *e.RecurrenceInterval
		}
		n := year - e.Year
		if n < 0 || n%step != 0 {
			return false
		}
		// The cap counts occurrences, not years — n/step is the 0-based
		// occurrence index, the same quantity the monthly and week-based
		// branches compare.
		if e.RecurrenceMaxOccurrences != nil && n/step >= *e.RecurrenceMaxOccurrences {
			return false
		}
		return true
	}

	if *e.RecurrenceType == RecurrenceMonthly {
		if day != e.Day || day > cal.MonthDays(month-1, year) {
			return false
		}
		// Monthly honours recurrence_interval the same way the week-based
		// branch below applies its interval through recurrenceWeeks — counted
		// in months rather than weeks.
		// A monthly event with no interval, a zero, or a negative one does not
		// move; only a stored interval of 2 or more changes the expansion.
		step := 1
		if e.RecurrenceInterval != nil && *e.RecurrenceInterval > 1 {
			step = *e.RecurrenceInterval
		}
		n := monthsBetween(cal, e.Year, e.Month, year, month)
		if n < 0 || n%step != 0 {
			return false
		}
		// The cap counts occurrences, not months: n is the whole-month offset
		// from the base date, so with an interval it must be divided by step
		// to get the 0-based occurrence index — the same quantity `diff/stride`
		// is in the week-based branch below.
		if e.RecurrenceMaxOccurrences != nil && n/step >= *e.RecurrenceMaxOccurrences {
			return false
		}
		return true
	}

	// Week-based (weekly / biweekly / custom).
	wl := cal.WeekLength()
	weeks := recurrenceWeeks(*e.RecurrenceType, e.RecurrenceInterval)
	if cal.MonthStartsNewWeek && !cal.UsesRealTime() && wl > 0 {
		return e.occursOnGridWeek(cal, year, month, day, weeks)
	}
	stride := wl * weeks
	if stride <= 0 {
		return onBase
	}
	diff := target - base
	if diff%stride != 0 {
		return false
	}
	if e.RecurrenceMaxOccurrences != nil && diff/stride >= *e.RecurrenceMaxOccurrences {
		return false // occurrence index (0-based) past the cap
	}
	return true
}

// occursOnGridWeek is the week-based expansion for a MonthStartsNewWeek
// calendar: an occurrence is a day in the base date's weekday column, every
// `weeks` grid rows from the base row. Counting rows (not days) is what keeps
// the event in one column when months are not a whole number of weeks long.
// The caller has already applied the forward-only and end-date checks.
func (e Event) occursOnGridWeek(cal *Calendar, year, month, day, weeks int) bool {
	baseCol := cal.WeekdayIndex(e.Year, e.Month, e.Day)
	if baseCol < 0 {
		// A festival day has no weekday to repeat on.
		return e.Year == year && e.Month == month && e.Day == day
	}
	if cal.WeekdayIndex(year, month, day) != baseCol {
		return false
	}
	diff := cal.weekRowIndex(year, month, day) - cal.weekRowIndex(e.Year, e.Month, e.Day)
	if diff < 0 || diff%weeks != 0 {
		return false
	}
	return e.RecurrenceMaxOccurrences == nil || diff/weeks < *e.RecurrenceMaxOccurrences
}

// configuredMonthDays is a month's length in a leap or common year, before any
// real-time override. Bounded here for the same reason MonthDays is.
func (c *Calendar) configuredMonthDays(monthIdx int, leap bool) int {
	days := c.Months[monthIdx].Days
	if leap {
		days += c.Months[monthIdx].LeapYearDays
	}
	return min(days, maxCalendarMonthDays)
}

// monthRows is how many week rows the month grid draws for a month of days
// days; an intercalary month draws none (its days belong to no week).
func (c *Calendar) monthRows(monthIdx, days int) int {
	if c.Months[monthIdx].IsIntercalary || c.WeekLength() <= 0 {
		return 0
	}
	return (days + c.WeekLength() - 1) / c.WeekLength()
}

// weekRowIndex numbers the grid's week rows continuously across months and
// years, for a MonthStartsNewWeek calendar. Only differences are meaningful.
//
// The whole-year part is closed form like AbsoluteDay (a common year's rows
// plus the extra rows of each leap year before it) so a far-future date costs
// the same as a near one; only the months of the date's own year are summed.
// A leap day can lengthen a month past a row boundary, so rows per year differ
// between common and leap years. A negative year counts back the same way,
// taking off the extra rows of each leap year from it to year 0, so rows stay
// consecutive through year 0 as absDayIndex's days do.
func (c *Calendar) weekRowIndex(year, month, day int) int {
	common, leap := 0, 0
	for i := range c.Months {
		common += c.monthRows(i, c.configuredMonthDays(i, false))
		leap += c.monthRows(i, c.configuredMonthDays(i, true))
	}
	total := year * common
	if year > 0 {
		total += (leap - common) * c.leapYearsBefore(year)
	} else if year < 0 {
		total -= (leap - common) * c.leapYearsFrom(year)
	}
	for i := 0; i < month-1 && i < len(c.Months); i++ {
		total += c.monthRows(i, c.MonthDays(i, year))
	}
	return total + (day-1)/c.WeekLength()
}

// recurrenceWeeks maps a week-based recurrence type to its week interval.
func recurrenceWeeks(rtype string, interval *int) int {
	switch rtype {
	case RecurrenceBiWeekly:
		return 2
	case RecurrenceCustom:
		if interval != nil && *interval > 0 {
			return *interval
		}
	}
	return 1 // weekly (and custom with no/invalid interval)
}

// monthsBetween returns the whole-month offset from (y1,m1) to (y2,m2) using the
// calendar's (constant) month count. Negative when (y2,m2) precedes (y1,m1).
func monthsBetween(cal *Calendar, y1, m1, y2, m2 int) int {
	mc := len(cal.Months)
	if mc == 0 {
		return 0
	}
	return (y2-y1)*mc + (m2 - m1)
}

// MonthName returns the name of the given 1-based month, or a numeric
// fallback ("Month N") when Months isn't loaded far enough (a list read that
// didn't eager-load sub-resources, or a month index outside the calendar's
// own range).
func (c *Calendar) MonthName(month int) string {
	idx := month - 1
	if idx >= 0 && idx < len(c.Months) {
		return c.Months[idx].Name
	}
	return fmt.Sprintf("Month %d", month)
}

// CurrentMonthName is MonthName for the calendar's own current month.
func (c *Calendar) CurrentMonthName() string {
	return c.MonthName(c.CurrentMonth)
}

// FullDateLabel formats the calendar's current date as "<Month> <Day>,
// <Year>" (e.g. "Deepwinter 12, 1024") — the calendars list card and preview
// panel's one-line "world date".
func (c *Calendar) FullDateLabel() string {
	return fmt.Sprintf("%s %d, %d", c.CurrentMonthName(), c.CurrentDay, c.CurrentYear)
}

// FormatCurrentTime returns the current time formatted as "HH:MM".
// Pads hours/minutes with leading zeros based on the max values
// (e.g. a 24-hour system uses 2 digits, a 100-hour system uses 3).
func (c *Calendar) FormatCurrentTime() string {
	return fmt.Sprintf("%02d:%02d", c.CurrentHour, c.CurrentMinute)
}

// CurrentSeason returns the season for the current date, or nil if none match.
func (c *Calendar) CurrentSeason() *Season {
	return c.SeasonForDate(c.CurrentMonth, c.CurrentDay)
}

// SeasonForDate returns the season containing the given month+day, or nil.
func (c *Calendar) SeasonForDate(month, day int) *Season {
	for i := range c.Seasons {
		s := &c.Seasons[i]
		if s.ContainsDate(month, day) {
			return s
		}
	}
	return nil
}

// CurrentEra returns the era containing the current date, or nil if none
// match. Day-granular (EraForDate), since the current date is always known to
// full precision.
func (c *Calendar) CurrentEra() *Era {
	return c.EraForDate(c.CurrentYear, c.CurrentMonth, c.CurrentDay)
}

// EraForYear returns the era containing the given year, or nil if none match,
// ignoring month/day — for callers that only have a year (e.g. legacy data
// with no finer precision). An era with nil EndYear is ongoing (matches every
// year >= StartYear). Prefer EraForDate when month/day are known: a year-only
// check can misplace a date that falls before an era's start day or after its
// end day within the boundary years.
func (c *Calendar) EraForYear(year int) *Era {
	for i := range c.Eras {
		e := &c.Eras[i]
		if year >= e.StartYear && (e.EndYear == nil || year <= *e.EndYear) {
			return e
		}
	}
	return nil
}

// EraForDate returns the era containing the given date, or nil if none match.
// Comparisons are lexicographic over (year, month, day) so an era's start/end
// day within its boundary years is honoured, not just the year.
func (c *Calendar) EraForDate(year, month, day int) *Era {
	for i := range c.Eras {
		e := &c.Eras[i]
		if e.ContainsDate(year, month, day) {
			return e
		}
	}
	return nil
}

// EraIsSecret reports whether e is hidden from players right now: flagged
// HiddenUntilBegins and starting after the calendar's current date. Every
// player-facing read asks this one question (finishCalendarForViewer,
// dropSecretEraEvents, the AI export's Safe mode).
func (c *Calendar) EraIsSecret(e *Era) bool {
	return e.HiddenUntilBegins && dateLess(c.CurrentYear, c.CurrentMonth, c.CurrentDay, e.StartYear, e.StartMonth, e.StartDay)
}

// InSecretEra reports whether a date falls inside an era that is still
// secret (EraIsSecret). Needs c.Eras loaded, unfiltered.
func (c *Calendar) InSecretEra(year, month, day int) bool {
	for i := range c.Eras {
		e := &c.Eras[i]
		if c.EraIsSecret(e) && e.ContainsDate(year, month, day) {
			return true
		}
	}
	return false
}

// AbsoluteDay returns the total number of days from year 0 day 0 to the given
// date (year, month 1-indexed, day). Used for moon phase calculation.
//
// The year term MUST stay closed-form: `year` reaches this from unauthenticated
// query strings on public seed routes, and a per-year summation loop is an
// O(year) denial-of-service (TestAbsoluteDayClosedFormIsNotLinear). Do not
// reintroduce a bound on the input instead — a fantasy calendar's year number
// is authored data, so the fix belongs in the algorithm.
//
// The arithmetic is exactly the loop's, term for term, so no stored date moves:
//
//	Σ_{y=0}^{year-1} YearLengthForYear(y)
//	  = Σ (YearLength() + leapExtraDays if IsLeapYear(y))
//	  = year·YearLength() + leapExtraDays·|{y ∈ [0,year) : IsLeapYear(y)}|
//
// and leapYearsBefore counts that set in O(1). Year 0 contributes nothing.
// A negative year counts backwards the same way, subtracting the years in
// [year, 0), so dates keep their order through year 0 and before it:
//
//	-Σ_{y=year}^{-1} YearLengthForYear(y)
//	  = year·YearLength() - leapExtraDays·|{y ∈ [year,0) : IsLeapYear(y)}|
func (c *Calendar) AbsoluteDay(year, month, day int) int {
	total := 0
	// Add full years — closed form, see the function comment.
	if year > 0 {
		total = year * c.YearLength()
		if extra := c.leapExtraDays(); extra != 0 {
			total += extra * c.leapYearsBefore(year)
		}
	} else if year < 0 {
		total = year * c.YearLength()
		if extra := c.leapExtraDays(); extra != 0 {
			total -= extra * c.leapYearsFrom(year)
		}
	}
	// Add full months in the current year.
	for i := 0; i < month-1 && i < len(c.Months); i++ {
		total += c.MonthDays(i, year)
	}
	total += day
	return total
}

// leapExtraDays is the number of days a leap year adds over a common one: the
// sum of every month's LeapYearDays, which is exactly the difference between
// YearLengthForYear(leap) and YearLength().
func (c *Calendar) leapExtraDays() int {
	total := 0
	for _, m := range c.Months {
		total += m.LeapYearDays
	}
	return total
}

// leapYearsBefore counts the leap years in [0, year) in O(1) — the counting
// half of AbsoluteDay's closed form.
//
// IsLeapYear(y) is `(y-LeapYearOffset) % LeapYearEvery == 0`, and a Go
// remainder of zero means exact divisibility for either sign, so the predicate
// is plain congruence: y ≡ LeapYearOffset (mod LeapYearEvery). Reducing the
// offset to its least non-negative residue r turns the count into "how many
// members of the arithmetic progression r, r+e, r+2e, … are below year", which
// is (year-1-r)/e + 1 once year exceeds r, and 0 otherwise. Every division here
// is on non-negative operands, so Go's truncating integer division is floor
// division and the formula is exact.
func (c *Calendar) leapYearsBefore(year int) int {
	e := c.LeapYearEvery
	if e <= 0 || year <= 0 {
		return 0 // IsLeapYear is unconditionally false with no modulus
	}
	r := c.LeapYearOffset % e
	if r < 0 {
		r += e
	}
	if year <= r {
		return 0
	}
	return (year-1-r)/e + 1
}

// leapYearsFrom counts the leap years in [year, 0) for a negative year, in
// O(1), the negative-year half of AbsoluteDay's closed form. Mirroring y to
// -y turns it into counting members of a residue class in [1, -year], where
// every division is on non-negative operands.
func (c *Calendar) leapYearsFrom(year int) int {
	e := c.LeapYearEvery
	if e <= 0 || year >= 0 {
		return 0
	}
	r := c.LeapYearOffset % e
	if r < 0 {
		r += e
	}
	// y ≡ r (mod e) is -y ≡ s (mod e).
	s := (e - r) % e
	n := -year
	if s == 0 {
		return n / e
	}
	if n < s {
		return 0
	}
	return (n-s)/e + 1
}

// CurrentAbsoluteDay returns AbsoluteDay for the current date.
func (c *Calendar) CurrentAbsoluteDay() int {
	return c.AbsoluteDay(c.CurrentYear, c.CurrentMonth, c.CurrentDay)
}

// CurrentDayIndex is today on the day counter weekdays use (absDayIndex).
// Moon phases read this one: a real-time calendar's real Moon is anchored to
// the Julian Day Number, which AbsoluteDay drifts from by a day each leap
// year.
func (c *Calendar) CurrentDayIndex() int {
	return c.absDayIndex(c.CurrentYear, c.CurrentMonth, c.CurrentDay)
}

// HasRealAnchor reports whether this calendar's real-date anchor is fully
// set — see AnchorYear's doc comment for why it is all four fields or none.
func (c *Calendar) HasRealAnchor() bool {
	return c.AnchorYear != nil && c.AnchorMonth != nil && c.AnchorDay != nil && c.AnchorRealDate != nil
}

// Month is a named period in the calendar with a configurable number of days.
type Month struct {
	ID            int    `json:"id"`
	CalendarID    string `json:"calendar_id"`
	Name          string `json:"name"`
	Days          int    `json:"days"`
	SortOrder     int    `json:"sort_order"`
	IsIntercalary bool   `json:"is_intercalary"`
	LeapYearDays  int    `json:"leap_year_days"`
}

// Weekday is a named day in the repeating weekly cycle.
type Weekday struct {
	ID         int    `json:"id"`
	CalendarID string `json:"calendar_id"`
	Name       string `json:"name"`
	SortOrder  int    `json:"sort_order"`
	IsRestDay  bool   `json:"is_rest_day"`
}

// Moon is a celestial body with a phase cycle used for moon phase display.
//
// BaseDesign / Tint / PhaseSource / Size / OrbitSpeed are render params, kept
// per moon so its appearance can be authored rather than hardcoded in JS.
type Moon struct {
	ID          int     `json:"id"`
	CalendarID  string  `json:"calendar_id"`
	Name        string  `json:"name"`
	CycleDays   float64 `json:"cycle_days"`
	PhaseOffset float64 `json:"phase_offset"`
	Color       string  `json:"color"`
	BaseDesign  string  `json:"base_design"`
	Tint        *string `json:"tint,omitempty"`
	PhaseSource string  `json:"phase_source"`
	Size        float64 `json:"size"`
	OrbitSpeed  float64 `json:"orbit_speed"`
	// HiddenFromPlayers lets the Director hide a moon from players entirely
	// (undiscovered, or secret world lore) while it still renders for the GM.
	HiddenFromPlayers bool `json:"hidden_from_players"`
	// LoreEntityID links a page about the moon. LoreEntityName is read with
	// it, scoped to the calendar's campaign; both are blanked for a viewer
	// who may not see that page, exactly as an era's are.
	LoreEntityID   *string `json:"lore_entity_id,omitempty"`
	LoreEntityName string  `json:"lore_entity_name,omitempty"`
	// PhaseMode is MoonCycle or MoonManual. A manual moon has no cycle: it
	// holds the state of its latest mark (moon_marks.go). CycleDays and
	// PhaseOffset are kept, so switching back restores the cycle.
	PhaseMode string `json:"phase_mode"`
	// StateNames are the Director's words for a manual moon's states, by
	// state; a state not named reads its default.
	StateNames map[string]string `json:"state_names,omitempty"`
	// Marks are a manual moon's marks, oldest first, once loaded and
	// indexed (Calendar.indexMoonMarks). A player's copy holds only the
	// marks they were shown.
	Marks []MoonMark `json:"marks,omitempty"`
	// Reveals are the days a hidden moon is shown to players (moon_reveals.go).
	// The Director's copy holds them as stored; a player's holds only
	// resolved day ranges up to today.
	Reveals []MoonReveal `json:"reveals,omitempty"`
	// RevealedOnly marks a player's copy of a hidden moon: players are shown
	// it only on the days in Reveals, so anything that names moons day by
	// day must check Calendar.MoonNamedOn.
	RevealedOnly bool `json:"revealed_only,omitempty"`
	// marksIndexed says Marks carry their day counters.
	marksIndexed bool
	// revealSpans are Reveals as sorted, merged runs of days.
	revealSpans []revealSpan
}

// MoonPhase returns the phase (0.0–1.0) of this moon on a given absolute day
// number (days since year 0 day 0). 0=new, 0.25=first quarter, 0.5=full,
// 0.75=last quarter.
func (m *Moon) MoonPhase(absoluteDay int) float64 {
	if m.Manual() {
		mk := m.markOn(absoluteDay)
		if mk == nil {
			return 0
		}
		return moonStatePhase[mk.State]
	}
	if m.CycleDays <= 0 {
		return 0
	}
	raw := (float64(absoluteDay) + m.PhaseOffset) / m.CycleDays
	phase := raw - float64(int(raw))
	if phase < 0 {
		phase += 1
	}
	return phase
}

// MoonPhaseName returns the nearest named phase, centered on its turning
// point. A manual moon reads its state's word instead.
func (m *Moon) MoonPhaseName(absoluteDay int) string {
	if m.Manual() {
		return m.StateWordOn(absoluteDay)
	}
	phase := m.MoonPhase(absoluteDay)
	switch {
	case phase < 0.0625 || phase >= 0.9375:
		return "New Moon"
	case phase < 0.1875:
		return "Waxing Crescent"
	case phase < 0.3125:
		return "First Quarter"
	case phase < 0.4375:
		return "Waxing Gibbous"
	case phase < 0.5625:
		return "Full Moon"
	case phase < 0.6875:
		return "Waning Gibbous"
	case phase < 0.8125:
		return "Last Quarter"
	default:
		return "Waning Crescent"
	}
}

// MoonPhaseIcon returns the icon for the same centered phase as MoonPhaseName.
func (m *Moon) MoonPhaseIcon(absoluteDay int) string {
	phase := m.MoonPhase(absoluteDay)
	switch {
	case phase < 0.0625 || phase >= 0.9375:
		return "circle-dot"
	case phase < 0.1875:
		return "moon-waxing-crescent"
	case phase < 0.3125:
		return "moon-first-quarter"
	case phase < 0.4375:
		return "moon-waxing-gibbous"
	case phase < 0.5625:
		return "moon"
	case phase < 0.6875:
		return "moon-waning-gibbous"
	case phase < 0.8125:
		return "moon-last-quarter"
	default:
		return "moon-waning-crescent"
	}
}

// Season is a named period spanning a range of month+day to month+day.
type Season struct {
	ID            int     `json:"id"`
	CalendarID    string  `json:"calendar_id"`
	Name          string  `json:"name"`
	StartMonth    int     `json:"start_month"`
	StartDay      int     `json:"start_day"`
	EndMonth      int     `json:"end_month"`
	EndDay        int     `json:"end_day"`
	Description   *string `json:"description,omitempty"`
	Color         string  `json:"color"`
	WeatherEffect *string `json:"weather_effect,omitempty"`
}

// monthDayKey orders month+day pairs within a year. The month's weight is
// above the longest month a calendar may have (maxCalendarMonthDays), so a
// late day of one month never sorts after an early day of the next.
func monthDayKey(month, day int) int {
	return month*10000 + day
}

// ContainsDate returns true if the given month+day falls within this season.
// Handles wrap-around (e.g. Winter: month 11 day 1 → month 2 day 28).
func (s *Season) ContainsDate(month, day int) bool {
	startVal := monthDayKey(s.StartMonth, s.StartDay)
	endVal := monthDayKey(s.EndMonth, s.EndDay)
	dateVal := monthDayKey(month, day)

	if startVal <= endVal {
		// Normal range (e.g. Spring: 3/1 → 5/31).
		return dateVal >= startVal && dateVal <= endVal
	}
	// Wrap-around (e.g. Winter: 11/1 → 2/28).
	return dateVal >= startVal || dateVal <= endVal
}

// Era is a named time period spanning a range of dates (e.g. "First Age",
// "Age of Fire"). An era begins on a day, not just a year: StartMonth/
// StartDay give that day within StartYear. EndYear nil means ongoing;
// EndMonth/EndDay are set together with EndYear (all three or none — the
// same all-or-nothing shape Calendar's real-date anchor uses).
type Era struct {
	ID          int     `json:"id"`
	CalendarID  string  `json:"calendar_id"`
	Name        string  `json:"name"`
	StartYear   int     `json:"start_year"`
	StartMonth  int     `json:"start_month"`
	StartDay    int     `json:"start_day"`
	EndYear     *int    `json:"end_year,omitempty"` // nil = ongoing
	EndMonth    *int    `json:"end_month,omitempty"`
	EndDay      *int    `json:"end_day,omitempty"`
	Description *string `json:"description,omitempty"`
	Color       string  `json:"color"`
	SortOrder   int     `json:"sort_order"`
	// Color2 is the era's second colour; nil draws it in Color alone.
	Color2 *string `json:"color_2,omitempty"`
	// Style is how the two colours mix behind the days (EraStyleGas or
	// EraStyleInk). Where two eras meet, the entered era's style shapes it.
	Style string `json:"style"`
	// Feel is the era's own feel (EraFeelStill/Subtle/Lively); nil follows
	// the calendar's EraLook.
	Feel *string `json:"feel,omitempty"`
	// LoreEntityID links a page about the era. LoreEntityName is read with
	// it, scoped to the calendar's campaign; both are blanked for a viewer
	// who may not see that page.
	LoreEntityID   *string `json:"lore_entity_id,omitempty"`
	LoreEntityName string  `json:"lore_entity_name,omitempty"`
	// DMNote is the Director's private note. Only a viewer who skips the
	// per-user layer (Owner, granted co-Director, system) ever receives it.
	DMNote *string `json:"dm_note,omitempty"`
	// HiddenUntilBegins keeps the whole era from players until the
	// calendar's current date reaches its start: see Calendar.EraIsSecret.
	HiddenUntilBegins bool `json:"hidden_until_begins"`
}

// Era styles and feels. A feel names an intensity and speed pair; "custom"
// is only ever the calendar's own feel, when the owner fine-tuned it.
const (
	EraStyleGas = "gas"
	EraStyleInk = "ink"

	EraFeelStill  = "still"
	EraFeelSubtle = "subtle"
	EraFeelLively = "lively"
	EraFeelCustom = "custom"
)

// eraFeelPresets is the intensity and speed each named feel stands for.
// calendar_era_blend.js's PRESETS mirrors it.
var eraFeelPresets = map[string][2]float64{
	EraFeelStill:  {1, 0},
	EraFeelSubtle: {1, 1},
	EraFeelLively: {1.7, 1.9},
}

// EraFeelNumbers is the intensity and speed a preset feel stands for, so a
// caller that picks a feel by name stores the same numbers the era look
// screen does; ok is false for "custom" and anything unknown.
func EraFeelNumbers(feel string) (intensity, speed float64, ok bool) {
	p, ok := eraFeelPresets[feel]
	return p[0], p[1], ok
}

// isEraPresetFeel reports whether f names a preset feel (not "custom").
func isEraPresetFeel(f string) bool {
	_, ok := eraFeelPresets[f]
	return ok
}

// DefaultEraLook is a calendar's era look until its owner changes it, the
// same values migration 024's column defaults hold.
func DefaultEraLook() EraLook {
	return EraLook{ColorsOn: true, Feel: EraFeelSubtle, Intensity: 1, Speed: 1}
}

// EraLook is the whole calendar's era colours: ColorsOn switches the tint
// behind the days off; Feel names the feel, and Intensity/Speed are what it
// stands for (a custom feel is just numbers no preset matches).
type EraLook struct {
	ColorsOn  bool    `json:"colors_on"`
	Feel      string  `json:"feel"`
	Intensity float64 `json:"intensity"`
	Speed     float64 `json:"speed"`
}

// Bounds of the fine-tune sliders; the presets sit inside them.
const (
	minEraIntensity = 0.5
	maxEraIntensity = 3
	minEraSpeed     = 0
	maxEraSpeed     = 2.5
)

// IsOngoing returns true if this era has no end year (still in progress).
func (e *Era) IsOngoing() bool {
	return e.EndYear == nil
}

// ContainsYear returns true if the given year falls within this era,
// ignoring month/day — see EraForYear's doc comment for when to prefer this
// over ContainsDate.
func (e *Era) ContainsYear(year int) bool {
	return year >= e.StartYear && (e.EndYear == nil || year <= *e.EndYear)
}

// ContainsDate returns true if the given date falls within this era, honoring
// its start/end day rather than just the boundary years. Comparisons are
// lexicographic over (year, month, day). An end year with no end month/day
// (an era imported without day-level bounds) includes its whole end year,
// rather than only its first day.
func (e *Era) ContainsDate(year, month, day int) bool {
	if dateLess(year, month, day, e.StartYear, e.StartMonth, e.StartDay) {
		return false
	}
	if e.EndYear == nil {
		return true
	}
	if e.EndMonth == nil || e.EndDay == nil {
		return year <= *e.EndYear
	}
	return !dateLess(*e.EndYear, *e.EndMonth, *e.EndDay, year, month, day)
}

// dateLess reports whether (y1,m1,d1) sorts strictly before (y2,m2,d2).
func dateLess(y1, m1, d1, y2, m2, d2 int) bool {
	if y1 != y2 {
		return y1 < y2
	}
	if m1 != m2 {
		return m1 < m2
	}
	return d1 < d2
}

// Event is a calendar entry on a specific date, optionally linked to an entity.
// Description stores ProseMirror JSON for rich text editing; DescriptionHTML
// stores pre-rendered sanitized HTML for display (same pattern as entity entries).
type Event struct {
	ID                       string  `json:"id"`
	CalendarID               string  `json:"calendar_id"`
	EntityID                 *string `json:"entity_id,omitempty"`
	Name                     string  `json:"name"`
	Description              *string `json:"description,omitempty"`
	DescriptionHTML          *string `json:"description_html,omitempty"`
	Year                     int     `json:"year"`
	Month                    int     `json:"month"`
	Day                      int     `json:"day"`
	StartHour                *int    `json:"start_hour,omitempty"`
	StartMinute              *int    `json:"start_minute,omitempty"`
	EndYear                  *int    `json:"end_year,omitempty"`
	EndMonth                 *int    `json:"end_month,omitempty"`
	EndDay                   *int    `json:"end_day,omitempty"`
	EndHour                  *int    `json:"end_hour,omitempty"`
	EndMinute                *int    `json:"end_minute,omitempty"`
	IsRecurring              bool    `json:"is_recurring"`
	RecurrenceType           *string `json:"recurrence_type,omitempty"`
	RecurrenceInterval       *int    `json:"recurrence_interval,omitempty"`
	RecurrenceEndYear        *int    `json:"recurrence_end_year,omitempty"`
	RecurrenceEndMonth       *int    `json:"recurrence_end_month,omitempty"`
	RecurrenceEndDay         *int    `json:"recurrence_end_day,omitempty"`
	RecurrenceMaxOccurrences *int    `json:"recurrence_max_occurrences,omitempty"`
	RecurrenceDayOfWeek      *int    `json:"recurrence_day_of_week,omitempty"`
	// RecurrenceRule is the rule a RecurrenceByRule event repeats by; nil for
	// every other event. An edit that changes the type away from "rule"
	// drops it.
	RecurrenceRule  *RecurrenceRule `json:"recurrence_rule,omitempty"`
	Visibility      string          `json:"visibility"`
	VisibilityRules *string         `json:"visibility_rules,omitempty"`
	// KindID references one of the campaign's calendar_event_kinds by id.
	// Nil means no kind assigned.
	KindID *int `json:"kind_id,omitempty"`
	// Announced is this event's override of its kind's DefaultAnnounced
	// ("ahead" or "on_day" — see EventKind). Nil means "use the kind's
	// default", falling back to "on_day" when the event has no kind, the same
	// nil-means-inherit shape Tier already uses on this struct.
	Announced *string `json:"announced,omitempty"`
	// Tier references one of the campaign's event_tier_definitions by slug.
	// Nil means "use platform default" (render-time fallback).
	Tier   *string `json:"tier,omitempty"`
	Color  *string `json:"color,omitempty"`
	Icon   *string `json:"icon,omitempty"`
	AllDay bool    `json:"all_day"`
	// Payload is one small nullable JSON slot for typed extras that vary by
	// event — a moon night, a sky event — so a new one doesn't need another
	// migration. Raw JSON text, parsed on demand; nil means no payload. A
	// sky event (SkyEventPayload, read by SkyEvent) is the one shape checked
	// field by field on write; MoonNightPayload is its moon-night subset.
	Payload *string `json:"payload,omitempty"`
	// Status is what became of the event (EventStatus*): planned until
	// someone says otherwise, and an unanswered past event reads as
	// happened. It belongs to a one-off event; a repeating event answers
	// each date with a skip or move override instead.
	Status string `json:"status"`
	// Outcome is the line on what happened, plain text; nil for none. It is
	// part of the event, so whoever sees the event sees it.
	Outcome *string `json:"outcome,omitempty"`
	// MovedFrom* is the day a moved event was planned for, so the calendar
	// keeps a dashed mark there; nil unless Status is EventStatusMoved.
	MovedFromYear  *int `json:"moved_from_year,omitempty"`
	MovedFromMonth *int `json:"moved_from_month,omitempty"`
	MovedFromDay   *int `json:"moved_from_day,omitempty"`
	// AskAfter is the event's bell: once its day passes, the calendar asks
	// the Director what became of it. Off is silent. Players are never told
	// (redactHiddenEntityLinks clears it).
	AskAfter  bool      `json:"ask_after,omitempty"`
	CreatedBy *string   `json:"created_by,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Joined fields for display (populated by some queries).
	EntityName  string `json:"entity_name,omitempty"`
	EntityIcon  string `json:"entity_icon,omitempty"`
	EntityColor string `json:"entity_color,omitempty"`
	// KindName/KindIcon/KindColor/KindSlug are joined from calendar_event_kinds
	// when KindID is set; empty when it is nil.
	KindName  string `json:"kind_name,omitempty"`
	KindSlug  string `json:"kind_slug,omitempty"`
	KindIcon  string `json:"kind_icon,omitempty"`
	KindColor string `json:"kind_color,omitempty"`

	// Occurrences are the dates a repeating event lands on within the range
	// a month read asked for, after skips and moves, worked out on the
	// server so a client never re-implements the rule math. Only month reads
	// fill it; OccurrencesTruncated says a scan bound or the request's
	// budget stopped it before the range was covered, so the list may be
	// short or empty. omitzero, not omitempty: a truncated event still sends
	// "occurrences": [] so a client can tell "unknown" from "not a month read".
	Occurrences          []Occurrence `json:"occurrences,omitzero"`
	OccurrencesTruncated bool         `json:"occurrences_truncated,omitempty"`
}

// HasTime returns true if this event has a specific start time (not all-day).
func (e *Event) HasTime() bool {
	return e.StartHour != nil && e.StartMinute != nil
}

// FormatTime returns the event's start time as "HH:MM", or empty for all-day events.
func (e *Event) FormatTime() string {
	if !e.HasTime() {
		return ""
	}
	return fmt.Sprintf("%02d:%02d", *e.StartHour, *e.StartMinute)
}

// FormatEndTime returns the event's end time as "HH:MM", or empty if not set.
func (e *Event) FormatEndTime() string {
	if e.EndHour == nil || e.EndMinute == nil {
		return ""
	}
	return fmt.Sprintf("%02d:%02d", *e.EndHour, *e.EndMinute)
}

// FormatTimeRange returns "HH:MM - HH:MM" or just "HH:MM" if no end time.
func (e *Event) FormatTimeRange() string {
	start := e.FormatTime()
	if start == "" {
		return ""
	}
	end := e.FormatEndTime()
	if end == "" {
		return start
	}
	return start + " – " + end
}

// IsMultiDay returns true if this event spans more than one day.
func (e *Event) IsMultiDay() bool {
	return e.EndYear != nil && e.EndMonth != nil && e.EndDay != nil
}

// ParseVisibilityRules parses the JSON visibility rules into a VisibilityRules struct.
// Returns nil if no rules are set.
func (e *Event) ParseVisibilityRules() *VisibilityRules {
	return ParseVisibilityRules(e.VisibilityRules)
}

// Announced setting constants: separate from Visibility (who can ever see an
// event) and from an event's date (when it happens). AnnouncedAhead means
// players may know about an event before it happens (a festival's date is
// common knowledge); AnnouncedOnDay means it only becomes knowable on the
// day itself.
const (
	AnnouncedAhead = "ahead"
	AnnouncedOnDay = "on_day"
)

// AnnouncedValues is the accepted set, for input validation — mirrors the
// RecurrenceTypes pattern above.
var AnnouncedValues = []string{AnnouncedAhead, AnnouncedOnDay}

// IsSupportedAnnounced reports whether a is a recognized Announced value.
func IsSupportedAnnounced(a string) bool {
	for _, ok := range AnnouncedValues {
		if a == ok {
			return true
		}
	}
	return false
}

// EffectiveAnnounced resolves this event's announced setting, in order:
// the event's own override; "ahead" if the event repeats yearly (a yearly
// festival is expected knowledge regardless of its kind); its kind's
// default, only when kind actually matches e.KindID (a caller must not pass
// an unrelated kind and have it apply); otherwise "on_day".
func (e *Event) EffectiveAnnounced(kind *EventKind) string {
	if e.Announced != nil && *e.Announced != "" {
		return *e.Announced
	}
	if e.IsRecurring && e.RecurrenceType != nil && *e.RecurrenceType == RecurrenceYearly {
		return AnnouncedAhead
	}
	if kind != nil && e.KindID != nil && kind.ID == *e.KindID && kind.DefaultAnnounced != "" {
		return kind.DefaultAnnounced
	}
	return AnnouncedOnDay
}

// Hemisphere constants for Calendar.Hemisphere.
const (
	HemisphereNorth = "north"
	HemisphereSouth = "south"
)

// Moon night payload: the "type" a calendar_events.payload JSON blob carries
// for a moon-themed night, e.g. `{"type":"blood","moons":[3]}`. moons holds
// the ids of the calendar_moons rows the night applies to.
const (
	MoonNightBlood       = "blood"
	MoonNightMagic       = "magic"
	MoonNightConjunction = "conjunction"
	MoonNightEclipse     = "eclipse"
	MoonNightHarvest     = "harvest"
)

// MoonNightPayload is the moon-night subset of SkyEventPayload: just the
// type and moons, for callers that only mark moon nights.
type MoonNightPayload struct {
	Type  string `json:"type"`
	Moons []int  `json:"moons,omitempty"`
}

// IsMoonNightType reports whether t is one of the five recognized moon-night
// types.
func IsMoonNightType(t string) bool {
	switch t {
	case MoonNightBlood, MoonNightMagic, MoonNightConjunction, MoonNightEclipse, MoonNightHarvest:
		return true
	}
	return false
}

// ParsePayload parses Event.Payload as a MoonNightPayload. Returns nil when
// there is no payload, it isn't valid JSON, or its type is not one of the
// MoonNight* constants (any other sky event type, or JSON "null", which
// unmarshals into a zero-value, untyped struct) — callers that need to tell
// those apart should parse e.Payload themselves instead.
func (e *Event) ParsePayload() *MoonNightPayload {
	if e.Payload == nil || *e.Payload == "" {
		return nil
	}
	var p MoonNightPayload
	if err := json.Unmarshal([]byte(*e.Payload), &p); err != nil {
		return nil
	}
	if !IsMoonNightType(p.Type) {
		return nil
	}
	return &p
}

// HasRichText returns true if this event has a rich text description (ProseMirror JSON
// with pre-rendered HTML), as opposed to a legacy plain text description.
func (e *Event) HasRichText() bool {
	return e.DescriptionHTML != nil && *e.DescriptionHTML != ""
}

// PlainDescription returns a plain text version of the description for tooltips.
// For rich text events, returns empty (tooltip should not show raw JSON).
// For legacy plain text events, returns the description as-is.
func (e *Event) PlainDescription() string {
	if e.Description == nil || *e.Description == "" {
		return ""
	}
	// If there's no HTML version, description is plain text (legacy).
	if !e.HasRichText() {
		return *e.Description
	}
	// Rich text event: description is ProseMirror JSON, not displayable as text.
	return ""
}

// --- Request DTOs ---

// CreateCalendarInput is the validated input for creating a calendar.
//
// Visibility/VisibilityRules default to "everyone" when left blank (the
// ordinary create-a-calendar route never sets them), mirroring
// CreateEventInput's own default. The route that exposes calendar creation
// is Owner-only, so no separate CanAuthorDmOnly gate is needed the way
// CreateEvent needs one for Scribes.
type CreateCalendarInput struct {
	Mode             string // "fantasy" or "reallife"
	Name             string
	Description      *string
	EpochName        *string
	CurrentYear      int
	HoursPerDay      int
	MinutesPerHour   int
	SecondsPerMinute int
	LeapYearEvery    int
	LeapYearOffset   int
	Visibility       string
	VisibilityRules  *string
}

// CreateCalendarFromImportOptions carries the caller's explicit choice for
// the calendar CreateCalendarFromImport is about to create's current
// ("today") date. CreateCalendarFromImport never falls back to an
// undocumented default (#741 — "an import never silently resets the
// calendar's current date"): when the import itself left a field of
// ImportResult.Today unspecified (Month/Day nil — Calendaria only ever
// determines a year), the matching field here MUST be set or
// CreateCalendarFromImport returns a validation error instead of silently
// picking day 1. CurrentYear is optional even then — the import always
// determines a year, and this only overrides it when the caller wants the
// calendar to start somewhere else than the source file did.
type CreateCalendarFromImportOptions struct {
	CurrentYear  *int
	CurrentMonth *int
	CurrentDay   *int
}

// UpdateCalendarInput is the validated input for updating calendar settings.
// Partial update (internal/patch's Field type): an absent field preserves
// the stored value, an explicit null clears it, a present value replaces it.
// Name stays a plain string: UpdateCalendar rejects a blank merged name with
// 400, so an absent name fails loudly instead of silently overwriting — the
// same governedFieldExceptions shape as maps.UpdateMapInput.Name and
// timeline.UpdateTimelineInput.Name. Mode, when present, must be one of the
// calendar Mode constants (ModeFantasy / ModeRealLife).
type UpdateCalendarInput struct {
	Name             string
	Description      patch.Field[string]
	EpochName        patch.Field[string]
	Mode             patch.Field[string]
	CurrentYear      patch.Field[int]
	CurrentMonth     patch.Field[int]
	CurrentDay       patch.Field[int]
	CurrentHour      patch.Field[int]
	CurrentMinute    patch.Field[int]
	HoursPerDay      patch.Field[int]
	MinutesPerHour   patch.Field[int]
	SecondsPerMinute patch.Field[int]
	LeapYearEvery    patch.Field[int]
	LeapYearOffset   patch.Field[int]
	// Hemisphere flips how a real-world calendar's seasons read (see
	// Calendar.Hemisphere's doc comment). When present, must be
	// HemisphereNorth or HemisphereSouth. Setting it for the first time on a
	// real-life calendar with no seasons yet auto-seeds the four default
	// seasons for that hemisphere (see UpdateCalendar and
	// defaultRealLifeSeasons) — a calendar that already has any seasons is
	// never touched by this field.
	Hemisphere patch.Field[string]
	// ForecastsEnabled/MonthStartsNewWeek mirror the two Calendar fields of
	// the same name, so the campaign-backup importer can restore them:
	// CreateCalendarInput has no field for either, the same reason
	// CreateCalendarFromImport patches Hemisphere/ForecastsEnabled/
	// MonthStartsNewWeek onto the row directly after CreateCalendar.
	ForecastsEnabled   patch.Field[bool]
	MonthStartsNewWeek patch.Field[bool]
	// SetRealTime is nil for every caller that does not manage the flag, so
	// their update preserves the stored TracksRealTime/RealTimeZone — a *bool
	// so "absent" (leave unchanged) is distinct from "false" (disable).
	// RealTimeZone is the IANA anchor, required and validated when enabling;
	// ignored and cleared when disabling.
	SetRealTime  *bool
	RealTimeZone *string
}

// CreateEventInput is the validated input for creating a calendar event.
type CreateEventInput struct {
	Name                     string
	Description              *string
	DescriptionHTML          *string
	EntityID                 *string
	Year                     int
	Month                    int
	Day                      int
	StartHour                *int
	StartMinute              *int
	EndYear                  *int
	EndMonth                 *int
	EndDay                   *int
	EndHour                  *int
	EndMinute                *int
	IsRecurring              bool
	RecurrenceType           *string
	RecurrenceInterval       *int
	RecurrenceEndYear        *int
	RecurrenceEndMonth       *int
	RecurrenceEndDay         *int
	RecurrenceMaxOccurrences *int
	// RecurrenceRule is the raw rule JSON (nil or "null" for none), parsed
	// and validated by the service so a bad rule gets a precise 400.
	RecurrenceRule  json.RawMessage
	Visibility      string
	VisibilityRules *string
	// KindID references calendar_event_kinds.id; nil = no kind.
	KindID *int
	// Announced: nil = inherit from the kind's default (see
	// Event.EffectiveAnnounced).
	Announced *string
	// Tier — campaign tier definition slug; nil = use platform default
	// at render.
	Tier      *string
	Color     *string
	Icon      *string
	AllDay    bool
	Payload   *string
	CreatedBy string
	// Status, Outcome and MovedFrom restore what became of an event from a
	// campaign backup; every other caller leaves them zero (planned).
	Status    string
	Outcome   *string
	MovedFrom *DayDate
	// AskAfter rings the event's bell. Ignored from an author who may not
	// write Director-only content.
	AskAfter bool
	// CanAuthorDmOnly is set by the handler from the request viewer
	// (v.SkipsPerUserRules(), true for an Owner or a granted co-DM) before
	// this reaches the service: CreateEvent has no stored row to compare a
	// visibility change against the way UpdateEvent does, so a create with
	// Visibility "dm_only" (or a non-empty VisibilityRules) is refused
	// outright for a caller this is false for, rather than silently
	// downgraded. Zero value (false) is "not authorized" — a caller that
	// never sets it is never trusted by default.
	CanAuthorDmOnly bool
	// Author is the creating viewer, used only to resolve what a
	// recurrence_rule may reference: a moon or anchor event this viewer
	// cannot see answers as unknown. The zero Viewer sees nothing hidden.
	Author permissions.Viewer
}

// UpdateEventInput is the validated input for updating an event.
//
// Partial update: an absent key preserves the stored value, an explicit null
// clears it, a present value replaces it (internal/patch's Field type). Every
// field uses patch.Field, including EntityID: a plain nil-preserving pointer
// would have made the link impossible to clear, so it needs the three-way
// absent/null/value distinction like the rest.
type UpdateEventInput struct {
	Name                     patch.Field[string]
	Description              patch.Field[string]
	DescriptionHTML          patch.Field[string]
	EntityID                 patch.Field[string]
	Year                     patch.Field[int]
	Month                    patch.Field[int]
	Day                      patch.Field[int]
	StartHour                patch.Field[int]
	StartMinute              patch.Field[int]
	EndYear                  patch.Field[int]
	EndMonth                 patch.Field[int]
	EndDay                   patch.Field[int]
	EndHour                  patch.Field[int]
	EndMinute                patch.Field[int]
	IsRecurring              patch.Field[bool]
	RecurrenceType           patch.Field[string]
	RecurrenceInterval       patch.Field[int]
	RecurrenceEndYear        patch.Field[int]
	RecurrenceEndMonth       patch.Field[int]
	RecurrenceEndDay         patch.Field[int]
	RecurrenceMaxOccurrences patch.Field[int]
	// RecurrenceRule carries raw rule JSON; see CreateEventInput.
	RecurrenceRule  patch.Field[json.RawMessage]
	Visibility      patch.Field[string]
	VisibilityRules patch.Field[string]
	KindID          patch.Field[int]
	Announced       patch.Field[string]
	// Tier — see CreateEventInput.Tier doc.
	Tier    patch.Field[string]
	Color   patch.Field[string]
	Icon    patch.Field[string]
	AllDay  patch.Field[bool]
	Payload patch.Field[string]
	// Status and Outcome say what became of the event; see
	// mergeEventStatus for how a move keeps the day it was planned for.
	Status  patch.Field[string]
	Outcome patch.Field[string]
	// AskAfter rings or silences the event's bell; Directors only.
	AskAfter patch.Field[bool]
}

// MonthInput is the input for creating/updating a month.
type MonthInput struct {
	Name          string `json:"name"`
	Days          int    `json:"days"`
	SortOrder     int    `json:"sort_order"`
	IsIntercalary bool   `json:"is_intercalary"`
	LeapYearDays  int    `json:"leap_year_days"`
}

// WeekdayInput is the input for creating/updating a weekday.
type WeekdayInput struct {
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
	IsRestDay bool   `json:"is_rest_day"`
}

// MoonInput is the input for creating/updating a moon.
//
// BaseDesign/Tint/PhaseSource/Size/OrbitSpeed are the sky-pane render
// params (mirroring Moon's own doc comment); an input built by a caller
// that doesn't set them (the calendar-native and campaign importers) is
// zero-valued for these fields, and upsertMoons falls back through to the
// same DB column defaults a hand-created moon gets, never an empty/invalid
// render.
type MoonInput struct {
	// ID is nil for a new moon, or an existing calendar_moons id to update in
	// place. SetMoons upserts on it, so an id present in the calendar but
	// absent from the input list is deleted, and one present in both is
	// updated rather than replaced. An update never touches
	// HiddenFromPlayers or the render parameters; a fresh insert sets both
	// from this input, which is how an imported hidden or custom-look moon
	// keeps that on arrival.
	ID                *int    `json:"id,omitempty"`
	Name              string  `json:"name"`
	CycleDays         float64 `json:"cycle_days"`
	PhaseOffset       float64 `json:"phase_offset"`
	Color             string  `json:"color"`
	HiddenFromPlayers bool    `json:"hidden_from_players,omitempty"`
	BaseDesign        string  `json:"base_design,omitempty"`
	Tint              *string `json:"tint,omitempty"`
	PhaseSource       string  `json:"phase_source,omitempty"`
	Size              float64 `json:"size,omitempty"`
	OrbitSpeed        float64 `json:"orbit_speed,omitempty"`
	// LoreEntityID is the moon's lore page. A plain pointer cannot tell an
	// absent key from an explicit null, so LoreSet says whether the writer
	// means it: an update with LoreSet false keeps the stored page, with
	// LoreSet true replaces it (nil clears). A fresh insert always stores
	// it. A file or a wizard round trip never reaches the database with
	// either (a page id names a page in some other campaign, if any).
	LoreEntityID *string `json:"lore_entity_id,omitempty"`
	LoreSet      bool    `json:"lore_set,omitempty"`
}

// EraInput is the input for creating/updating an era. Field order matches
// ExportEra, which converts directly to/from this type via a Go type
// conversion in import.go; keep the two in lockstep.
type EraInput struct {
	// ID is nil for a new era, or an existing calendar_eras id to update in
	// place. SetEras upserts on it, so an id present in the calendar but
	// absent from the input list is deleted, and one present in both is
	// updated rather than replaced (preserving entity_era_links, which
	// cascade-delete when the era row itself is deleted and reinserted).
	// Always nil coming from an import file, which has no Chronicle ids.
	ID          *int    `json:"id,omitempty"`
	Name        string  `json:"name"`
	StartYear   int     `json:"start_year"`
	StartMonth  int     `json:"start_month"`
	StartDay    int     `json:"start_day"`
	EndYear     *int    `json:"end_year"`
	EndMonth    *int    `json:"end_month"`
	EndDay      *int    `json:"end_day"`
	Description *string `json:"description"`
	Color       string  `json:"color"`
	SortOrder   int     `json:"sort_order"`
	// Color2/Style/Feel/LoreEntityID/DMNote/HiddenUntilBegins: see Era. An
	// empty Style is read as EraStyleGas.
	Color2            *string `json:"color_2"`
	Style             string  `json:"style"`
	Feel              *string `json:"feel"`
	LoreEntityID      *string `json:"lore_entity_id"`
	DMNote            *string `json:"dm_note"`
	HiddenUntilBegins bool    `json:"hidden_until_begins"`
}

// UpdateEraInput is the validated PARTIAL-update input for an existing era:
// an absent field preserves the stored value, an explicit null clears it, a
// present value replaces it. Name stays a plain string — UpdateEra rejects a
// blank merged name with 400, so an absent name fails loudly instead of
// silently overwriting (the same governedFieldExceptions shape as
// calendar.UpdateCalendarInput.Name).
type UpdateEraInput struct {
	Name              string
	StartYear         patch.Field[int]
	StartMonth        patch.Field[int]
	StartDay          patch.Field[int]
	EndYear           patch.Field[int]
	EndMonth          patch.Field[int]
	EndDay            patch.Field[int]
	Description       patch.Field[string]
	Color             patch.Field[string]
	SortOrder         patch.Field[int]
	Color2            patch.Field[string]
	Style             patch.Field[string]
	Feel              patch.Field[string]
	LoreEntityID      patch.Field[string]
	DMNote            patch.Field[string]
	HiddenUntilBegins patch.Field[bool]
}

// EraLookWrite is one era's resolved look, as SaveEraLook stores it.
type EraLookWrite struct {
	ID     int
	Color  string
	Color2 *string
	Style  string
	Feel   *string
}

// EraLookEra is one era's part of a SaveEraLook: only the look fields, each
// a partial-update field like UpdateEraInput's.
type EraLookEra struct {
	ID     int
	Color  patch.Field[string]
	Color2 patch.Field[string]
	Style  patch.Field[string]
	Feel   patch.Field[string]
}

// EventKind is a campaign-defined event kind (category) for calendar events.
// Kinds are shared by every calendar in a campaign — keyed by CampaignID, not
// a single calendar — and carry a slug (referenced by events), display name,
// icon (a Font Awesome class name), color, and the default Announced setting
// new events of this kind get unless overridden (see Event.EffectiveAnnounced).
type EventKind struct {
	ID               int    `json:"id"`
	CampaignID       string `json:"campaign_id"`
	Slug             string `json:"slug"`
	Name             string `json:"name"`
	Icon             string `json:"icon"`
	Color            string `json:"color"`
	SortOrder        int    `json:"sort_order"`
	DefaultAnnounced string `json:"default_announced"`
}

// GetCampaignID implements middleware.CampaignScoped for IDOR protection.
func (k *EventKind) GetCampaignID() string {
	return k.CampaignID
}

// EventKindInput is the input for creating/updating an event kind.
type EventKindInput struct {
	Slug             string `json:"slug"`
	Name             string `json:"name"`
	Icon             string `json:"icon"`
	Color            string `json:"color"`
	SortOrder        int    `json:"sort_order"`
	DefaultAnnounced string `json:"default_announced"`
}

// UpdateEventKindInput is the validated PARTIAL-update input for an
// existing event kind: an absent field preserves the stored value, an
// explicit null clears it, a present value replaces it. Name stays a plain
// string for the same reason UpdateCalendarInput.Name does (a blank merged
// name fails loudly rather than silently overwriting).
type UpdateEventKindInput struct {
	Slug             patch.Field[string]
	Name             string
	Icon             patch.Field[string]
	Color            patch.Field[string]
	SortOrder        patch.Field[int]
	DefaultAnnounced patch.Field[string]
}

// Weather represents the current weather state for a calendar.
// Set manually by the GM or synced from external tools (Calendaria).
type Weather struct {
	ID                 int            `json:"id"`
	CalendarID         string         `json:"calendar_id"`
	PresetID           *string        `json:"preset_id,omitempty"`
	PresetLabel        *string        `json:"preset_label,omitempty"`
	Icon               *string        `json:"icon,omitempty"`
	Color              *string        `json:"color,omitempty"`
	TemperatureCelsius *float64       `json:"temperature_celsius,omitempty"`
	Wind               *Wind          `json:"wind,omitempty"`
	Precipitation      *Precipitation `json:"precipitation,omitempty"`
	ZoneID             *string        `json:"zone_id,omitempty"`
	ZoneName           *string        `json:"zone_name,omitempty"`
	Description        *string        `json:"description,omitempty"`
	// Look is how the sky draws an owner's kind; see DayWeather.Look.
	Look      *WeatherLook `json:"look,omitempty"`
	UpdatedAt time.Time    `json:"updated_at"`
}

// Wind describes wind speed and direction.
type Wind struct {
	SpeedKPH         *float64 `json:"speed_kph,omitempty"`
	SpeedTier        *string  `json:"speed_tier,omitempty"`
	Direction        *string  `json:"direction,omitempty"`
	DirectionDegrees *int     `json:"direction_degrees,omitempty"`
}

// Precipitation describes the type and intensity of precipitation.
type Precipitation struct {
	Type      *string  `json:"type,omitempty"`
	Intensity *float64 `json:"intensity,omitempty"`
}

// WeatherInput is the input for setting weather state.
type WeatherInput struct {
	PresetID               *string  `json:"preset_id"`
	PresetLabel            *string  `json:"preset_label"`
	Icon                   *string  `json:"icon"`
	Color                  *string  `json:"color"`
	TemperatureCelsius     *float64 `json:"temperature_celsius"`
	WindSpeedKPH           *float64 `json:"wind_speed_kph"`
	WindSpeedTier          *string  `json:"wind_speed_tier"`
	WindDirection          *string  `json:"wind_direction"`
	WindDirectionDeg       *int     `json:"wind_direction_degrees"`
	PrecipitationType      *string  `json:"precipitation_type"`
	PrecipitationIntensity *float64 `json:"precipitation_intensity"`
	ZoneID                 *string  `json:"zone_id"`
	ZoneName               *string  `json:"zone_name"`
	Description            *string  `json:"description"`
}

// Weather sources: who wrote a day's reading. A generated write never
// replaces a manual one, so regenerating a range keeps what was painted.
const (
	WeatherSourceManual    = "manual"
	WeatherSourceGenerated = "generated"
)

// DayWeather is the weather reading for one calendar day. Players see a day
// only once it is today or past (see CalendarService.ListDayWeather).
type DayWeather struct {
	Year               int            `json:"year"`
	Month              int            `json:"month"`
	Day                int            `json:"day"`
	PresetID           *string        `json:"preset_id,omitempty"`
	PresetLabel        *string        `json:"preset_label,omitempty"`
	Icon               *string        `json:"icon,omitempty"`
	Color              *string        `json:"color,omitempty"`
	TemperatureCelsius *float64       `json:"temperature_celsius,omitempty"`
	Wind               *Wind          `json:"wind,omitempty"`
	Precipitation      *Precipitation `json:"precipitation,omitempty"`
	ZoneID             *string        `json:"zone_id,omitempty"`
	ZoneName           *string        `json:"zone_name,omitempty"`
	Description        *string        `json:"description,omitempty"`
	Source             string         `json:"source"`
	// Locked is set only for a viewer who can author Director-only content;
	// a player's reading omits the key so they never learn a day is locked.
	Locked *bool `json:"locked,omitempty"`
	// Place names the place whose weather this is, when it is the party's
	// weather from a place with its own climate and the viewer may open
	// that page.
	Place *string `json:"place,omitempty"`
	// Look is how the sky draws a day of one of the owner's kinds, read from
	// the kind at every read so a changed kind changes its past days too.
	// Absent for a built-in weather, which the sky knows by its id.
	Look *WeatherLook `json:"look,omitempty"`
	// Extras is what the day's kind of weather adds on maps (lightning, a
	// darker frame); set only on the place-weather read the module uses.
	Extras    *WeatherExtras `json:"extras,omitempty"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// WeatherLook is what the sky needs to draw an owner's kind of weather: the
// built-in weather it is like, and the effect and colour picked for it.
type WeatherLook struct {
	Like   string `json:"like"`
	Effect string `json:"effect,omitempty"`
	Tint   string `json:"tint,omitempty"`
}

// WeatherExtras is what an owner's kind of weather adds on Foundry maps.
type WeatherExtras struct {
	Lightning bool `json:"lightning,omitempty"`
	Dark      bool `json:"dark,omitempty"`
}

// DayWeatherInput sets one day's reading: the date, the same flat fields
// WeatherInput takes, and the source ("manual" when empty).
type DayWeatherInput struct {
	Year   int    `json:"year"`
	Month  int    `json:"month"`
	Day    int    `json:"day"`
	Source string `json:"source"`
	WeatherInput
}

// WeatherSettings is a calendar's world climate and how long weather lasts
// (0 changes every day, 1 settles into long spells). The weather calendar
// starts from these. Kinds are the owner's own kinds of weather.
type WeatherSettings struct {
	Climate    string        `json:"climate"`
	Continuity float64       `json:"continuity"`
	Kinds      []WeatherKind `json:"kinds"`
	// ForecastDays is how many days ahead a player's forecast reaches
	// (1..MaxForecastDays). ForecastsEnabled mirrors calendars.forecasts_enabled:
	// the service fills it on read and writes it through UpdateCalendar, so
	// the switch has one home and the repository never owns it.
	ForecastDays     int  `json:"forecast_days"`
	ForecastsEnabled bool `json:"forecasts_enabled"`
}

// MarshalJSON writes Kinds as [] rather than null when there are none, so a
// client can always iterate it.
func (s WeatherSettings) MarshalJSON() ([]byte, error) {
	type plain WeatherSettings
	if s.Kinds == nil {
		s.Kinds = []WeatherKind{}
	}
	return json.Marshal(plain(s))
}

// DayDate names one calendar day.
type DayDate struct {
	Year  int `json:"year"`
	Month int `json:"month"`
	Day   int `json:"day"`
}

// WeatherZone is a per-calendar climate region definition (e.g.
// "temperate", "tropical", "arctic"), with its presets and per-season
// overrides as opaque JSON. Nothing reads or writes it: a place's climate is
// a page field (see .ai.md "Weather by place").
type WeatherZone struct {
	CalendarID string         `json:"calendar_id"`
	ZoneID     string         `json:"zone_id"`
	Name       string         `json:"name"`
	Payload    map[string]any `json:"payload"`
	CreatedAt  time.Time      `json:"created_at,omitempty"`
	UpdatedAt  time.Time      `json:"updated_at,omitempty"`
}

// Cycle is a periodic named cycle (zodiac, elemental, seasonal, etc.).
// Entries rotate based on cycle_length (number of years per full rotation).
type Cycle struct {
	ID          int          `json:"id"`
	CalendarID  string       `json:"calendar_id"`
	Name        string       `json:"name"`
	CycleLength int          `json:"cycle_length"`
	Type        string       `json:"type"` // "yearly", "monthly", etc.
	SortOrder   int          `json:"sort_order"`
	Entries     []CycleEntry `json:"entries,omitempty"`
}

// CycleEntry is a single entry within a cycle.
type CycleEntry struct {
	ID         int     `json:"id"`
	CycleID    int     `json:"cycle_id"`
	Name       string  `json:"name"`
	Icon       *string `json:"icon,omitempty"`
	YearOffset int     `json:"year_offset"`
	SortOrder  int     `json:"sort_order"`
}

// CycleInput is the input for creating/updating a cycle with its entries.
type CycleInput struct {
	Name        string            `json:"name"`
	CycleLength int               `json:"cycle_length"`
	Type        string            `json:"type"`
	SortOrder   int               `json:"sort_order"`
	Entries     []CycleEntryInput `json:"entries"`
}

// CycleEntryInput is the input for a single cycle entry.
type CycleEntryInput struct {
	Name       string  `json:"name"`
	Icon       *string `json:"icon"`
	YearOffset int     `json:"year_offset"`
	SortOrder  int     `json:"sort_order"`
}

// Festival is a fixed calendar entry (holiday) that is part of the calendar
// structure rather than a recurring event. month+day specifies the date;
// after_month is used for intercalary festivals that fall between months.
type Festival struct {
	ID          int     `json:"id"`
	CalendarID  string  `json:"calendar_id"`
	Name        string  `json:"name"`
	Month       *int    `json:"month,omitempty"`
	Day         *int    `json:"day,omitempty"`
	AfterMonth  *int    `json:"after_month,omitempty"`
	Description *string `json:"description,omitempty"`
	Color       *string `json:"color,omitempty"`
	Icon        *string `json:"icon,omitempty"`
	SortOrder   int     `json:"sort_order"`
}

// FestivalInput is the input for creating/updating a festival.
type FestivalInput struct {
	Name        string  `json:"name"`
	Month       *int    `json:"month"`
	Day         *int    `json:"day"`
	AfterMonth  *int    `json:"after_month"`
	Description *string `json:"description"`
	Color       *string `json:"color"`
	Icon        *string `json:"icon"`
	SortOrder   int     `json:"sort_order"`
}

// defaultRealLifeSeasons returns the four seasons a new real-world calendar
// starts with, per the operator's signed decision: the same four Gregorian
// reference dates (Mar 20 / Jun 21 / Sep 23 / Dec 21) every real-world
// calendar uses, with the season NAMES flipped between hemispheres — a
// northern Spring lands on the same dates as a southern Autumn. An unknown
// hemisphere value returns the northern set (UpdateCalendar validates
// Hemisphere against HemisphereNorth/HemisphereSouth before this is ever
// called, so that case is unreached in practice).
//
// Season.ContainsDate's wrap-around logic (start > end) already handles
// Winter/Summer spanning the Dec 21 → Mar 19 year boundary — see
// TestDefaultRealLifeSeasonsContainsDate.
func defaultRealLifeSeasons(hemisphere string) []Season {
	names := [4]string{"Spring", "Summer", "Autumn", "Winter"}
	if hemisphere == HemisphereSouth {
		names = [4]string{"Autumn", "Winter", "Spring", "Summer"}
	}
	return []Season{
		{Name: names[0], StartMonth: 3, StartDay: 20, EndMonth: 6, EndDay: 20, Color: "#22c55e"},
		{Name: names[1], StartMonth: 6, StartDay: 21, EndMonth: 9, EndDay: 22, Color: "#eab308"},
		{Name: names[2], StartMonth: 9, StartDay: 23, EndMonth: 12, EndDay: 20, Color: "#f97316"},
		{Name: names[3], StartMonth: 12, StartDay: 21, EndMonth: 3, EndDay: 19, Color: "#38bdf8"},
	}
}
