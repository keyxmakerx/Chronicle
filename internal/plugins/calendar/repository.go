// Package calendar - repository.go is the calendar aggregate's persistence:
// the calendar row itself and its structural sub-resources (months,
// weekdays, moons, seasons, eras, cycles, festivals). Hand-written SQL, one
// repository per aggregate root, per the project convention. Events, event
// kinds and weather are separate aggregate roots with their own files.
package calendar

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// CalendarRepository defines persistence for calendars and their structure.
type CalendarRepository interface {
	// Calendar CRUD.
	Create(ctx context.Context, cal *Calendar) error
	GetByID(ctx context.Context, id string) (*Calendar, error)
	GetDefaultByCampaignID(ctx context.Context, campaignID string) (*Calendar, error)
	ListByCampaignID(ctx context.Context, campaignID string) ([]Calendar, error)
	SetDefault(ctx context.Context, campaignID, calendarID string) error
	Update(ctx context.Context, cal *Calendar) error
	Delete(ctx context.Context, id string) error
	// UpdateVisibility sets the per-calendar visibility + rules, the
	// calendar-level mirror of EventRepository.UpdateEventVisibility.
	UpdateVisibility(ctx context.Context, calendarID string, visibility string, visRules *string) error

	// Months.
	SetMonths(ctx context.Context, calendarID string, months []MonthInput) error
	GetMonths(ctx context.Context, calendarID string) ([]Month, error)

	// Weekdays.
	SetWeekdays(ctx context.Context, calendarID string, weekdays []WeekdayInput) error
	GetWeekdays(ctx context.Context, calendarID string) ([]Weekday, error)

	// Moons.
	SetMoons(ctx context.Context, calendarID string, moons []MoonInput) error
	GetMoons(ctx context.Context, calendarID string) ([]Moon, error)
	// SetMoonHidden toggles one moon's HiddenFromPlayers flag without
	// disturbing the rest of the moon set (a bulk SetMoons replace-all would
	// otherwise force every caller to resend the whole list for a one-flag
	// change). Scoped to calendarID so a moon id from another calendar can't
	// be toggled; returns apperror.NewNotFound when no row matches both ids.
	SetMoonHidden(ctx context.Context, calendarID string, moonID int, hidden bool) error
	// SetMoonTint writes one moon's colour strength (nil for the sky's
	// default), scoped like SetMoonHidden.
	SetMoonTint(ctx context.Context, calendarID string, moonID int, tint *string) error
	// SetMoonLook writes one moon's colour and colour strength together,
	// scoped like SetMoonHidden.
	SetMoonLook(ctx context.Context, calendarID string, moonID int, color string, tint *string) error
	// SetMoonPhase writes one moon's phase offset and colour, scoped like
	// SetMoonHidden.
	SetMoonPhase(ctx context.Context, calendarID string, moonID int, offset float64, color string) error

	// Seasons.
	SetSeasons(ctx context.Context, calendarID string, seasons []Season) error
	GetSeasons(ctx context.Context, calendarID string) ([]Season, error)

	// Eras (day-granular start/end; see Era's doc comment).
	SetEras(ctx context.Context, calendarID string, eras []EraInput) error
	CreateEra(ctx context.Context, calendarID string, input EraInput) (*Era, error)
	// UpdateEra and DeleteEra are scoped to calendarID so an era id can't be
	// reached through the wrong calendar.
	UpdateEra(ctx context.Context, calendarID string, eraID int, input EraInput) error
	DeleteEra(ctx context.Context, calendarID string, eraID int) error
	GetEraByID(ctx context.Context, eraID int) (*Era, error)
	GetEras(ctx context.Context, calendarID string) ([]Era, error)
	// SaveEraLook writes the calendar's era look and the listed eras' look
	// fields together; see its doc comment.
	SaveEraLook(ctx context.Context, calendarID string, look EraLook, eras []EraLookWrite) error
	// SaveSunLook writes the calendar's sun.
	SaveSunLook(ctx context.Context, calendarID string, look SunLook) error
	// SetLookBackSettings writes whether rung events ask what became of
	// them, and whether they wait for a game night to end.
	SetLookBackSettings(ctx context.Context, calendarID string, ask, atNightEnd bool) error
	// SetLookedBack writes the day the Director has looked back up to.
	SetLookedBack(ctx context.Context, calendarID string, day DayDate) error
	// MarkNightEnd lets the campaign's calendars that ask once a night is
	// over ask about everything up to their today.
	MarkNightEnd(ctx context.Context, campaignID string) error

	// Cycles (with their entries).
	SetCycles(ctx context.Context, calendarID string, cycles []CycleInput) error
	GetCycles(ctx context.Context, calendarID string) ([]Cycle, error)

	// Festivals.
	SetFestivals(ctx context.Context, calendarID string, festivals []FestivalInput) error
	GetFestivals(ctx context.Context, calendarID string) ([]Festival, error)

	// ApplyImport runs the calendar-import write workflow (calendar fields +
	// months/weekdays/moons/seasons/eras/cycles/festivals) in one
	// transaction, so a partial failure can't leave a calendar in a mixed
	// state. The caller validates inputs before calling this; validation
	// after BeginTx defeats the point of validating upfront.
	// result.Events is deliberately NOT written by this method: an
	// event's kind slug must be resolved against the target campaign's
	// calendar_event_kinds, which is a cross-aggregate lookup this
	// single-aggregate repository has no business making — see
	// CalendarService.CreateCalendarFromImport, which calls this first and
	// then recreates the events itself via EventRepository.
	ApplyImport(ctx context.Context, cal *Calendar, result *ImportResult) error

	// GetStructureState reads everything a structure save is planned from
	// (structure_edit.go): the calendar row with its months, weekdays,
	// moons, seasons and eras, every event's dates and every day-weather
	// reading's date.
	GetStructureState(ctx context.Context, calendarID string) (*StructureState, error)
	// ApplyStructure is the owner's structure save in one transaction. It
	// locks the calendar row, reads the same state GetStructureState does
	// through the transaction, and hands it to plan; an error from plan
	// rolls back with nothing written and is returned as is. Otherwise it
	// writes plan's StructureWrite: see structure_repository.go for exactly
	// which columns an existing moon or season keeps.
	ApplyStructure(ctx context.Context, calendarID string, plan func(*StructureState) (*StructureWrite, error)) error
}

// calendarRepo is the MariaDB implementation of CalendarRepository.
type calendarRepo struct {
	db *sql.DB
}

// NewCalendarRepository creates a new MariaDB-backed calendar repository.
func NewCalendarRepository(db *sql.DB) CalendarRepository {
	return &calendarRepo{db: db}
}

// calendarCols is the column list for calendar queries. scanCalendar reads
// this list POSITIONALLY, so a new column is appended here, never inserted
// mid-list.
const calendarCols = `id, campaign_id, mode, name, description, epoch_name, current_year,
        current_month, current_day, hours_per_day, minutes_per_hour, seconds_per_minute,
        current_hour, current_minute, leap_year_every, leap_year_offset,
        sort_order, is_default, created_at, updated_at,
        hemisphere, forecasts_enabled, month_starts_new_week,
        visibility, visibility_rules,
        tracks_real_time, real_time_zone,
        anchor_year, anchor_month, anchor_day, anchor_real_date,
        era_colors_on, era_feel, era_intensity, era_speed,
        sun_kind, sun_color, sun_style, ask_when_day_passes,
        ask_at_night_end, looked_back_year, looked_back_month, looked_back_day,
        look_back_to_year, look_back_to_month, look_back_to_day`

// scanCalendar reads a row into a Calendar struct. Returns (nil, nil) when
// the row doesn't exist, so callers that treat "no default calendar yet" as
// a legitimate state (GetDefaultByCampaignID) don't need a sentinel error;
// GetByID -- where a nil id genuinely means not-found -- converts that nil
// into apperror.NewNotFound itself rather than propagating it.
func scanCalendar(scanner interface{ Scan(...any) error }) (*Calendar, error) {
	cal := &Calendar{}
	err := scanner.Scan(&cal.ID, &cal.CampaignID, &cal.Mode,
		&cal.Name, &cal.Description, &cal.EpochName,
		&cal.CurrentYear, &cal.CurrentMonth, &cal.CurrentDay,
		&cal.HoursPerDay, &cal.MinutesPerHour, &cal.SecondsPerMinute,
		&cal.CurrentHour, &cal.CurrentMinute,
		&cal.LeapYearEvery, &cal.LeapYearOffset,
		&cal.SortOrder, &cal.IsDefault,
		&cal.CreatedAt, &cal.UpdatedAt,
		&cal.Hemisphere, &cal.ForecastsEnabled, &cal.MonthStartsNewWeek,
		&cal.Visibility, &cal.VisibilityRules,
		&cal.TracksRealTime, &cal.RealTimeZone,
		&cal.AnchorYear, &cal.AnchorMonth, &cal.AnchorDay, &cal.AnchorRealDate,
		&cal.EraLook.ColorsOn, &cal.EraLook.Feel, &cal.EraLook.Intensity, &cal.EraLook.Speed,
		&cal.Sun.Kind, &cal.Sun.Color, &cal.Sun.Style, &cal.AskWhenDayPasses,
		&cal.AskAtNightEnd, &cal.LookedBackYear, &cal.LookedBackMonth, &cal.LookedBackDay,
		&cal.LookBackToYear, &cal.LookBackToMonth, &cal.LookBackToDay)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	cal.followRealClock(time.Now())
	return cal, nil
}

// Create inserts a new calendar.
func (r *calendarRepo) Create(ctx context.Context, cal *Calendar) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO calendars (id, campaign_id, mode, name, description, epoch_name,
		        current_year, current_month, current_day,
		        hours_per_day, minutes_per_hour, seconds_per_minute,
		        current_hour, current_minute,
		        leap_year_every, leap_year_offset,
		        sort_order, is_default,
		        hemisphere, forecasts_enabled, month_starts_new_week,
		        visibility, visibility_rules,
		        tracks_real_time, real_time_zone)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		cal.ID, cal.CampaignID, cal.Mode, cal.Name, cal.Description, cal.EpochName,
		cal.CurrentYear, cal.CurrentMonth, cal.CurrentDay,
		cal.HoursPerDay, cal.MinutesPerHour, cal.SecondsPerMinute,
		cal.CurrentHour, cal.CurrentMinute,
		cal.LeapYearEvery, cal.LeapYearOffset,
		cal.SortOrder, cal.IsDefault,
		cal.Hemisphere, cal.ForecastsEnabled, cal.MonthStartsNewWeek,
		cal.Visibility, cal.VisibilityRules,
		cal.TracksRealTime, cal.RealTimeZone,
	)
	return err
}

// GetByID returns a calendar by its ID. Returns apperror.NewNotFound when it
// doesn't exist: middleware.RequireInCampaign calls a method on the result,
// which would panic on a bare nil pointer. Campaign ownership is still the
// caller's job (RequireInCampaign against Calendar.GetCampaignID); this only
// answers "does this id exist".
func (r *calendarRepo) GetByID(ctx context.Context, id string) (*Calendar, error) {
	cal, err := scanCalendar(r.db.QueryRowContext(ctx,
		`SELECT `+calendarCols+` FROM calendars WHERE id = ?`, id))
	if err != nil {
		return nil, err
	}
	if cal == nil {
		return nil, apperror.NewNotFound("calendar not found")
	}
	return cal, nil
}

// GetDefaultByCampaignID returns the default calendar for a campaign, or nil.
func (r *calendarRepo) GetDefaultByCampaignID(ctx context.Context, campaignID string) (*Calendar, error) {
	return scanCalendar(r.db.QueryRowContext(ctx,
		`SELECT `+calendarCols+` FROM calendars WHERE campaign_id = ? AND is_default = 1`, campaignID))
}

// ListByCampaignID returns all calendars for a campaign, ordered by sort_order.
func (r *calendarRepo) ListByCampaignID(ctx context.Context, campaignID string) ([]Calendar, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+calendarCols+` FROM calendars WHERE campaign_id = ? ORDER BY sort_order, name`, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var calendars []Calendar
	for rows.Next() {
		cal, err := scanCalendar(rows)
		if err != nil {
			return nil, err
		}
		if cal != nil {
			calendars = append(calendars, *cal)
		}
	}
	return calendars, rows.Err()
}

// SetDefault marks one calendar as the default for its campaign, unsetting
// the default flag on all other calendars in the same campaign. Both
// statements run in one transaction so a crash between them can never leave
// a campaign with two defaults or none. The blanket first UPDATE always
// clears calendarID's own flag too (if it belongs to campaignID), so the
// second UPDATE's row -- when it matches -- is always a real 0-to-1 change;
// RowsAffected != 1 therefore means calendarID doesn't exist in this
// campaign, and the transaction rolls back via the deferred Rollback.
func (r *calendarRepo) SetDefault(ctx context.Context, campaignID, calendarID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx,
		`UPDATE calendars SET is_default = 0 WHERE campaign_id = ?`, campaignID); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE calendars SET is_default = 1 WHERE id = ? AND campaign_id = ?`, calendarID, campaignID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return apperror.NewNotFound("calendar not found in campaign")
	}
	return tx.Commit()
}

// Update modifies an existing calendar's settings, current date/time and
// switches. The caller loads the current row, applies a partial update's
// changes onto it and passes the merged result, as UpdateEvent does.
func (r *calendarRepo) Update(ctx context.Context, cal *Calendar) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE calendars SET name = ?, description = ?, epoch_name = ?, mode = ?,
		        current_year = ?, current_month = ?, current_day = ?,
		        hours_per_day = ?, minutes_per_hour = ?, seconds_per_minute = ?,
		        current_hour = ?, current_minute = ?,
		        leap_year_every = ?, leap_year_offset = ?,
		        hemisphere = ?, forecasts_enabled = ?, month_starts_new_week = ?,
		        visibility = ?, visibility_rules = ?,
		        tracks_real_time = ?, real_time_zone = ?,
		        anchor_year = ?, anchor_month = ?, anchor_day = ?, anchor_real_date = ?,
		        looked_back_year = ?, looked_back_month = ?, looked_back_day = ?,
		        look_back_to_year = ?, look_back_to_month = ?, look_back_to_day = ?
		 WHERE id = ?`,
		cal.Name, cal.Description, cal.EpochName, cal.Mode,
		cal.CurrentYear, cal.CurrentMonth, cal.CurrentDay,
		cal.HoursPerDay, cal.MinutesPerHour, cal.SecondsPerMinute,
		cal.CurrentHour, cal.CurrentMinute,
		cal.LeapYearEvery, cal.LeapYearOffset,
		cal.Hemisphere, cal.ForecastsEnabled, cal.MonthStartsNewWeek,
		cal.Visibility, cal.VisibilityRules,
		cal.TracksRealTime, cal.RealTimeZone,
		cal.AnchorYear, cal.AnchorMonth, cal.AnchorDay, cal.AnchorRealDate,
		cal.LookedBackYear, cal.LookedBackMonth, cal.LookedBackDay,
		cal.LookBackToYear, cal.LookBackToMonth, cal.LookBackToDay,
		cal.ID,
	)
	return err
}

// Delete removes a calendar and all its structural sub-resources (cascaded
// by FK: months, weekdays, moons, seasons, eras -- and, through eras,
// entity_era_links; through events, entity_event_links; weather).
func (r *calendarRepo) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM calendars WHERE id = ?`, id)
	return err
}

// UpdateVisibility sets the per-calendar visibility + rules. Bulk-replace:
// visibility_rules is written wholesale, mirroring
// EventRepository.UpdateEventVisibility.
func (r *calendarRepo) UpdateVisibility(ctx context.Context, calendarID string, visibility string, visRules *string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE calendars SET visibility = ?, visibility_rules = ? WHERE id = ?`,
		visibility, visRules, calendarID,
	)
	return err
}

// --- Months ---

// monthCols is the column list for month queries; scanMonth reads it
// positionally, see calendarCols' doc comment for why appends are safe and
// insertions are not.
const monthCols = `id, calendar_id, name, days, sort_order, is_intercalary, leap_year_days`

func scanMonth(scanner interface{ Scan(...any) error }) (*Month, error) {
	var m Month
	err := scanner.Scan(&m.ID, &m.CalendarID, &m.Name, &m.Days, &m.SortOrder, &m.IsIntercalary, &m.LeapYearDays)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// SetMonths replaces all months for a calendar (delete + bulk insert).
func (r *calendarRepo) SetMonths(ctx context.Context, calendarID string, months []MonthInput) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM calendar_months WHERE calendar_id = ?`, calendarID); err != nil {
		return err
	}
	for _, m := range months {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO calendar_months (calendar_id, name, days, sort_order, is_intercalary, leap_year_days)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			calendarID, m.Name, m.Days, m.SortOrder, m.IsIntercalary, m.LeapYearDays,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// GetMonths returns all months for a calendar ordered by sort_order.
func (r *calendarRepo) GetMonths(ctx context.Context, calendarID string) ([]Month, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+monthCols+` FROM calendar_months WHERE calendar_id = ? ORDER BY sort_order`, calendarID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var months []Month
	for rows.Next() {
		m, err := scanMonth(rows)
		if err != nil {
			return nil, err
		}
		months = append(months, *m)
	}
	return months, rows.Err()
}

// --- Weekdays ---

// weekdayCols is the column list for weekday queries; scanWeekday reads it
// positionally, see calendarCols' doc comment for why appends are safe and
// insertions are not.
const weekdayCols = `id, calendar_id, name, sort_order, is_rest_day`

func scanWeekday(scanner interface{ Scan(...any) error }) (*Weekday, error) {
	var w Weekday
	err := scanner.Scan(&w.ID, &w.CalendarID, &w.Name, &w.SortOrder, &w.IsRestDay)
	if err != nil {
		return nil, err
	}
	return &w, nil
}

// SetWeekdays replaces all weekdays for a calendar.
func (r *calendarRepo) SetWeekdays(ctx context.Context, calendarID string, weekdays []WeekdayInput) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM calendar_weekdays WHERE calendar_id = ?`, calendarID); err != nil {
		return err
	}
	for _, w := range weekdays {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO calendar_weekdays (calendar_id, name, sort_order, is_rest_day)
			 VALUES (?, ?, ?, ?)`,
			calendarID, w.Name, w.SortOrder, w.IsRestDay,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// GetWeekdays returns all weekdays for a calendar ordered by sort_order.
func (r *calendarRepo) GetWeekdays(ctx context.Context, calendarID string) ([]Weekday, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+weekdayCols+` FROM calendar_weekdays WHERE calendar_id = ? ORDER BY sort_order`, calendarID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var weekdays []Weekday
	for rows.Next() {
		w, err := scanWeekday(rows)
		if err != nil {
			return nil, err
		}
		weekdays = append(weekdays, *w)
	}
	return weekdays, rows.Err()
}

// --- Shared upsert-by-id plumbing (moons, eras) ---
//
// SetMoons/SetEras and ApplyImport all need the same shape: replace a
// calendar's child rows from a caller-supplied list while an id shared
// between the existing rows and the input is updated in place rather than
// deleted and reinserted, so anything keyed to that row's id (a hidden
// flag, an entity link) survives a re-save. dbExecutor lets the same
// upsert code run inside SetMoons/SetEras' own transaction or inside
// ApplyImport's shared one.

// dbExecutor is the subset of *sql.DB and *sql.Tx the upsert helpers need.
type dbExecutor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// existingIDs returns the ids currently in table for calendarID. table is
// always a package-controlled literal (never caller input), so building the
// query string with it carries no injection risk.
func existingIDs(ctx context.Context, ex dbExecutor, table, calendarID string) (map[int]bool, error) {
	rows, err := ex.QueryContext(ctx, `SELECT id FROM `+table+` WHERE calendar_id = ?`, calendarID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := map[int]bool{}
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids[id] = true
	}
	return ids, rows.Err()
}

// deleteUnkept removes every id in existing that the upsert didn't keep,
// scoped to calendarID so it can never reach another calendar's rows.
func deleteUnkept(ctx context.Context, ex dbExecutor, table, calendarID string, existing, keep map[int]bool) error {
	for id := range existing {
		if keep[id] {
			continue
		}
		if _, err := ex.ExecContext(ctx,
			`DELETE FROM `+table+` WHERE id = ? AND calendar_id = ?`, id, calendarID,
		); err != nil {
			return err
		}
	}
	return nil
}

// --- Moons ---

// moonCols is the column list for moon queries. scanMoon reads it
// positionally; see calendarCols' doc comment for why appends are safe and
// insertions are not.
const moonCols = `id, calendar_id, name, cycle_days, phase_offset, color,
        base_design, tint, phase_source, size, orbit_speed, hidden_from_players, lore_entity_id,
        phase_mode, state_names`

// moonColsQualified is moonCols under the alias `mo`, for GetMoons, whose
// join to calendars and entities shares column names with it.
const moonColsQualified = `mo.id, mo.calendar_id, mo.name, mo.cycle_days, mo.phase_offset, mo.color,
        mo.base_design, mo.tint, mo.phase_source, mo.size, mo.orbit_speed, mo.hidden_from_players, mo.lore_entity_id,
        mo.phase_mode, mo.state_names`

// moonDests is the Scan destination list for moonCols/moonColsQualified, so
// scanMoon and GetMoons (which appends the lore page's name) cannot drift.
func moonDests(m *Moon) []any {
	return []any{&m.ID, &m.CalendarID, &m.Name, &m.CycleDays, &m.PhaseOffset, &m.Color,
		&m.BaseDesign, &m.Tint, &m.PhaseSource, &m.Size, &m.OrbitSpeed, &m.HiddenFromPlayers, &m.LoreEntityID,
		&m.PhaseMode, (*moonStateNamesDest)(&m.StateNames)}
}

// moonStateNamesDest scans calendar_moons.state_names (JSON or NULL) into a
// moon's StateNames. Words that do not decode read as the defaults rather
// than failing the whole calendar.
type moonStateNamesDest map[string]string

func (d *moonStateNamesDest) Scan(src any) error {
	*d = nil
	var b []byte
	switch v := src.(type) {
	case nil:
		return nil
	case []byte:
		b = v
	case string:
		b = []byte(v)
	default:
		return nil
	}
	var names map[string]string
	if json.Unmarshal(b, &names) == nil && len(names) > 0 {
		*d = names
	}
	return nil
}

func scanMoon(scanner interface{ Scan(...any) error }) (*Moon, error) {
	var m Moon
	if err := scanner.Scan(moonDests(&m)...); err != nil {
		return nil, err
	}
	return &m, nil
}

// moonBaseDesignOrDefault, moonPhaseSourceOrDefault, moonSizeOrDefault and
// moonOrbitSpeedOrDefault mirror calendar_moons' own column DEFAULTs
// (migrations/020_calv5_schema.up.sql) exactly. A plain INSERT with a Go
// zero value ("" / 0) would write that zero literally rather than letting
// MySQL's DEFAULT apply — it only applies when the column is omitted from
// the statement, not when it's given an explicit empty/zero — so every
// MoonInput builder that leaves the render params unset (every import
// format, the wizard's build step) gets the sensible look a hand-created
// moon gets, instead of an invalid empty design/phase-source and a zero
// size. Tint has no default (NULL is a normal "no tint" value) and needs
// no such fallback.
func moonBaseDesignOrDefault(v string) string {
	if v == "" {
		return "moon-realistic-selene"
	}
	return v
}

func moonPhaseSourceOrDefault(v string) string {
	if v == "" {
		return "css-clip"
	}
	return v
}

func moonSizeOrDefault(v float64) float64 {
	if v == 0 {
		return 1
	}
	return v
}

func moonOrbitSpeedOrDefault(v float64) float64 {
	if v == 0 {
		return 1
	}
	return v
}

// upsertMoons applies a MoonInput list against calendar_moons by id: a
// matched id is updated in place, never touching HiddenFromPlayers or the
// render params; an id absent from the input is deleted; an entry with no id,
// or an id that isn't actually in this calendar, is inserted fresh with
// HiddenFromPlayers and the render params from the input (insertMoon).
func upsertMoons(ctx context.Context, ex dbExecutor, calendarID string, moons []MoonInput) error {
	existing, err := existingIDs(ctx, ex, "calendar_moons", calendarID)
	if err != nil {
		return err
	}

	keep := make(map[int]bool, len(moons))
	for _, m := range moons {
		if m.ID != nil && existing[*m.ID] {
			if _, err := ex.ExecContext(ctx,
				`UPDATE calendar_moons SET name = ?, cycle_days = ?, phase_offset = ?, color = ?
				 WHERE id = ? AND calendar_id = ?`,
				m.Name, m.CycleDays, m.PhaseOffset, m.Color, *m.ID, calendarID,
			); err != nil {
				return err
			}
			if err := setMoonLore(ctx, ex, calendarID, *m.ID, m); err != nil {
				return err
			}
			keep[*m.ID] = true
			continue
		}
		id, err := insertMoon(ctx, ex, calendarID, m)
		if err != nil {
			return err
		}
		keep[id] = true
	}
	return deleteUnkept(ctx, ex, "calendar_moons", calendarID, existing, keep)
}

// insertMoon inserts m as a new moon of calendarID and returns its id.
func insertMoon(ctx context.Context, ex dbExecutor, calendarID string, m MoonInput) (int, error) {
	res, err := ex.ExecContext(ctx,
		`INSERT INTO calendar_moons (calendar_id, name, cycle_days, phase_offset, color, hidden_from_players,
		        base_design, tint, phase_source, size, orbit_speed, lore_entity_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		calendarID, m.Name, m.CycleDays, m.PhaseOffset, m.Color, m.HiddenFromPlayers,
		moonBaseDesignOrDefault(m.BaseDesign), m.Tint, moonPhaseSourceOrDefault(m.PhaseSource),
		moonSizeOrDefault(m.Size), moonOrbitSpeedOrDefault(m.OrbitSpeed), m.LoreEntityID,
	)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return int(id), nil
}

// setMoonLore writes an existing moon's lore page only when the writer said
// so (MoonInput.LoreSet): a write that does not mention the page keeps it.
func setMoonLore(ctx context.Context, ex dbExecutor, calendarID string, moonID int, m MoonInput) error {
	if !m.LoreSet {
		return nil
	}
	_, err := ex.ExecContext(ctx,
		`UPDATE calendar_moons SET lore_entity_id = ? WHERE id = ? AND calendar_id = ?`,
		m.LoreEntityID, moonID, calendarID)
	return err
}

// SetMoons upserts a calendar's moons; see upsertMoons for the exact
// per-row rule.
func (r *calendarRepo) SetMoons(ctx context.Context, calendarID string, moons []MoonInput) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := upsertMoons(ctx, tx, calendarID, moons); err != nil {
		return err
	}
	return tx.Commit()
}

// GetMoons returns all moons for a calendar, including the render params,
// HiddenFromPlayers and the lore page's name. A read path serving players
// (rather than the GM) must filter out hidden moons itself and redact the
// lore page (redactMoonLore); this method returns every moon regardless of
// caller. The page is joined only within the calendar's own campaign, so a
// stray id from elsewhere reads as no name.
func (r *calendarRepo) GetMoons(ctx context.Context, calendarID string) ([]Moon, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+moonColsQualified+`, COALESCE(ent.name, '')
		 FROM calendar_moons mo
		 JOIN calendars c ON c.id = mo.calendar_id
		 LEFT JOIN entities ent ON ent.id = mo.lore_entity_id AND ent.campaign_id = c.campaign_id
		 WHERE mo.calendar_id = ?`, calendarID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var moons []Moon
	for rows.Next() {
		var m Moon
		if err := rows.Scan(append(moonDests(&m), &m.LoreEntityName)...); err != nil {
			return nil, err
		}
		moons = append(moons, m)
	}
	return moons, rows.Err()
}

// SetMoonHidden toggles a single moon's visibility to players, scoped to
// calendarID. A production DSN without clientFoundRows counts changed rows,
// not matched rows, so re-setting the same value already stored reports
// zero rows too; an existence check tells that apart from a genuine
// not-found (wrong id, or an id from another calendar) before erroring.
func (r *calendarRepo) SetMoonHidden(ctx context.Context, calendarID string, moonID int, hidden bool) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE calendar_moons SET hidden_from_players = ? WHERE id = ? AND calendar_id = ?`,
		hidden, moonID, calendarID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		var exists bool
		if err := r.db.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM calendar_moons WHERE id = ? AND calendar_id = ?)`,
			moonID, calendarID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return apperror.NewNotFound("moon not found in calendar")
		}
	}
	return nil
}

// SetMoonTint writes one moon's colour strength, scoped to calendarID.
// Zero changed rows is a not-found only when the moon is missing, for the
// same reason as in SetMoonHidden.
func (r *calendarRepo) SetMoonTint(ctx context.Context, calendarID string, moonID int, tint *string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE calendar_moons SET tint = ? WHERE id = ? AND calendar_id = ?`,
		tint, moonID, calendarID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	var exists bool
	if err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM calendar_moons WHERE id = ? AND calendar_id = ?)`,
		moonID, calendarID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return apperror.NewNotFound("moon not found in calendar")
	}
	return nil
}

// SetMoonLook writes one moon's colour and colour strength, scoped to
// calendarID. Zero changed rows is a not-found only when the moon is
// missing, for the same reason as in SetMoonHidden.
func (r *calendarRepo) SetMoonLook(ctx context.Context, calendarID string, moonID int, color string, tint *string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE calendar_moons SET color = ?, tint = ? WHERE id = ? AND calendar_id = ?`,
		color, tint, moonID, calendarID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	var exists bool
	if err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM calendar_moons WHERE id = ? AND calendar_id = ?)`,
		moonID, calendarID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return apperror.NewNotFound("moon not found in calendar")
	}
	return nil
}

// SetMoonPhase writes one moon's phase offset and colour, scoped to
// calendarID. Zero changed rows is a not-found only when the moon is
// missing, for the same reason as in SetMoonHidden.
func (r *calendarRepo) SetMoonPhase(ctx context.Context, calendarID string, moonID int, offset float64, color string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE calendar_moons SET phase_offset = ?, color = ? WHERE id = ? AND calendar_id = ?`,
		offset, color, moonID, calendarID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	var exists bool
	if err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM calendar_moons WHERE id = ? AND calendar_id = ?)`,
		moonID, calendarID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return apperror.NewNotFound("moon not found in calendar")
	}
	return nil
}

// --- Seasons ---

// seasonCols is the column list for season queries; scanSeason reads it
// positionally, see calendarCols' doc comment for why appends are safe and
// insertions are not.
const seasonCols = `id, calendar_id, name, start_month, start_day, end_month, end_day, description, color, weather_effect`

func scanSeason(scanner interface{ Scan(...any) error }) (*Season, error) {
	var s Season
	err := scanner.Scan(&s.ID, &s.CalendarID, &s.Name, &s.StartMonth, &s.StartDay, &s.EndMonth, &s.EndDay,
		&s.Description, &s.Color, &s.WeatherEffect)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// SetSeasons replaces all seasons for a calendar.
func (r *calendarRepo) SetSeasons(ctx context.Context, calendarID string, seasons []Season) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM calendar_seasons WHERE calendar_id = ?`, calendarID); err != nil {
		return err
	}
	for _, s := range seasons {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO calendar_seasons (calendar_id, name, start_month, start_day, end_month, end_day, description, color, weather_effect)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			calendarID, s.Name, s.StartMonth, s.StartDay, s.EndMonth, s.EndDay, s.Description, s.Color, s.WeatherEffect,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// GetSeasons returns all seasons for a calendar.
func (r *calendarRepo) GetSeasons(ctx context.Context, calendarID string) ([]Season, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+seasonCols+` FROM calendar_seasons WHERE calendar_id = ?`, calendarID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var seasons []Season
	for rows.Next() {
		s, err := scanSeason(rows)
		if err != nil {
			return nil, err
		}
		seasons = append(seasons, *s)
	}
	return seasons, rows.Err()
}

// --- Eras ---

// eraCols is the column list for era queries.
const eraCols = `id, calendar_id, name, start_year, start_month, start_day,
        end_year, end_month, end_day, description, color, sort_order,
        color_2, style, feel, lore_entity_id, dm_note, hidden_until_begins`

// eraColsQualified is eraCols qualified with the calendar_eras alias `er`,
// for a query that also joins another table sharing a column name with it
// (calendars has its own name/description too) and would otherwise get
// "ambiguous column" from the database. Same order, so eraDests still
// applies; used by ErasForEntity in entity_ties_repository.go.
const eraColsQualified = `er.id, er.calendar_id, er.name, er.start_year, er.start_month, er.start_day,
        er.end_year, er.end_month, er.end_day, er.description, er.color, er.sort_order,
        er.color_2, er.style, er.feel, er.lore_entity_id, er.dm_note, er.hidden_until_begins`

// eraDests returns the Scan destination list for eraCols/eraColsQualified,
// in the same order, so scanEra and ErasForEntity's scan (which appends one
// trailing extra destination) read the exact same list and can't drift apart.
func eraDests(e *Era) []any {
	return []any{&e.ID, &e.CalendarID, &e.Name, &e.StartYear, &e.StartMonth, &e.StartDay,
		&e.EndYear, &e.EndMonth, &e.EndDay, &e.Description, &e.Color, &e.SortOrder,
		&e.Color2, &e.Style, &e.Feel, &e.LoreEntityID, &e.DMNote, &e.HiddenUntilBegins}
}

func scanEra(scanner interface{ Scan(...any) error }) (*Era, error) {
	var e Era
	if err := scanner.Scan(eraDests(&e)...); err != nil {
		return nil, err
	}
	return &e, nil
}

// upsertEras applies an EraInput list against calendar_eras by id: a
// matched id is updated in place, preserving entity_era_links (which
// cascade-delete only when the era row itself is deleted); an id absent
// from the input is deleted; an entry with no id, or an id that isn't
// actually in this calendar, is inserted fresh.
func upsertEras(ctx context.Context, ex dbExecutor, calendarID string, eras []EraInput) error {
	existing, err := existingIDs(ctx, ex, "calendar_eras", calendarID)
	if err != nil {
		return err
	}

	keep := make(map[int]bool, len(eras))
	for _, e := range eras {
		if e.ID != nil && existing[*e.ID] {
			if _, err := ex.ExecContext(ctx,
				`UPDATE calendar_eras SET name = ?, start_year = ?, start_month = ?, start_day = ?,
				        end_year = ?, end_month = ?, end_day = ?, description = ?, color = ?, sort_order = ?,
				        color_2 = ?, style = ?, feel = ?, lore_entity_id = ?, dm_note = ?, hidden_until_begins = ?
				 WHERE id = ? AND calendar_id = ?`,
				e.Name, e.StartYear, e.StartMonth, e.StartDay, e.EndYear, e.EndMonth, e.EndDay,
				e.Description, e.Color, e.SortOrder,
				e.Color2, eraStyleOrDefault(e.Style), e.Feel, e.LoreEntityID, e.DMNote, e.HiddenUntilBegins,
				*e.ID, calendarID,
			); err != nil {
				return err
			}
			keep[*e.ID] = true
			continue
		}
		res, err := ex.ExecContext(ctx, insertEraSQL, insertEraArgs(calendarID, e)...)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		keep[int(id)] = true
	}
	return deleteUnkept(ctx, ex, "calendar_eras", calendarID, existing, keep)
}

// SetEras upserts a calendar's eras; see upsertEras for the exact per-row
// rule. A caller that sends GetEras' ids back in EraInput.ID keeps each era's
// entity_era_links; an entry without an id replaces the era and drops them.
func (r *calendarRepo) SetEras(ctx context.Context, calendarID string, eras []EraInput) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := upsertEras(ctx, tx, calendarID, eras); err != nil {
		return err
	}
	return tx.Commit()
}

// CreateEra inserts a single era and returns the persisted row (with ID).
// Auto-assigns sort_order to len(existing) when the input leaves it at zero,
// so a new era sorts after existing ones by default.
func (r *calendarRepo) CreateEra(ctx context.Context, calendarID string, input EraInput) (*Era, error) {
	if input.SortOrder == 0 {
		var maxSort sql.NullInt64
		if err := r.db.QueryRowContext(ctx,
			`SELECT MAX(sort_order) FROM calendar_eras WHERE calendar_id = ?`,
			calendarID).Scan(&maxSort); err != nil {
			return nil, err
		}
		if maxSort.Valid {
			input.SortOrder = int(maxSort.Int64) + 1
		}
	}
	res, err := r.db.ExecContext(ctx, insertEraSQL, insertEraArgs(calendarID, input)...)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return r.GetEraByID(ctx, int(id))
}

// UpdateEra updates a single era by ID, scoped to calendarID so a caller
// can't update an era belonging to another calendar. Every EraInput field
// is applied; there is no nil-preserve semantics, the caller supplies the
// full intended shape. Returns apperror.NewNotFound if the era doesn't
// exist in this calendar. A production DSN without clientFoundRows counts
// changed rows, not matched rows, so a save with no actual changes also
// reports zero rows; an existence check tells that apart from a genuine
// not-found before returning an error.
func (r *calendarRepo) UpdateEra(ctx context.Context, calendarID string, eraID int, input EraInput) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE calendar_eras
		   SET name = ?, start_year = ?, start_month = ?, start_day = ?,
		       end_year = ?, end_month = ?, end_day = ?,
		       description = ?, color = ?, sort_order = ?,
		       color_2 = ?, style = ?, feel = ?, lore_entity_id = ?, dm_note = ?, hidden_until_begins = ?
		 WHERE id = ? AND calendar_id = ?`,
		input.Name, input.StartYear, input.StartMonth, input.StartDay,
		input.EndYear, input.EndMonth, input.EndDay,
		input.Description, input.Color, input.SortOrder,
		input.Color2, eraStyleOrDefault(input.Style), input.Feel, input.LoreEntityID, input.DMNote, input.HiddenUntilBegins,
		eraID, calendarID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		var exists bool
		if err := r.db.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM calendar_eras WHERE id = ? AND calendar_id = ?)`,
			eraID, calendarID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return apperror.NewNotFound("era not found in calendar")
		}
	}
	return nil
}

// DeleteEra removes a single era, scoped to calendarID, and re-sorts the
// remaining eras of the same calendar so sort_order stays contiguous
// (0..N-1), in one transaction so a partial reorder can't strand the
// calendar's eras out of order. Returns apperror.NewNotFound if the era
// doesn't exist in this calendar.
func (r *calendarRepo) DeleteEra(ctx context.Context, calendarID string, eraID int) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx,
		`DELETE FROM calendar_eras WHERE id = ? AND calendar_id = ?`, eraID, calendarID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return apperror.NewNotFound("era not found in calendar")
	}

	// Re-sort remaining eras to be contiguous, emulating ROW_NUMBER() via a
	// session variable; a calendar's eras are a handful of rows, so the
	// linear-scan reorder is cheap.
	if _, err := tx.ExecContext(ctx, `SET @i := -1`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE calendar_eras SET sort_order = (@i := @i + 1)
		 WHERE calendar_id = ? ORDER BY sort_order, start_year, start_month, start_day`, calendarID); err != nil {
		return err
	}

	return tx.Commit()
}

// GetEraByID returns one era by ID, or nil if not found. Unscoped by
// calendar: a caller that got the id from GetEras (already campaign- and
// calendar-scoped) can look it up directly; a caller taking an id from an
// untrusted source must not use this to establish that the era belongs to
// a given calendar.
func (r *calendarRepo) GetEraByID(ctx context.Context, eraID int) (*Era, error) {
	e, err := scanEra(r.db.QueryRowContext(ctx, `SELECT `+eraCols+` FROM calendar_eras WHERE id = ?`, eraID))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return e, err
}

// GetEras returns all eras for a calendar ordered by sort_order, each with
// its lore page's name. The page is joined only within the calendar's own
// campaign, so a stray id from elsewhere reads as no name. Who may see the
// page is the service's question (redactEraLore), not this query's.
func (r *calendarRepo) GetEras(ctx context.Context, calendarID string) ([]Era, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+eraColsQualified+`, COALESCE(ent.name, '')
		 FROM calendar_eras er
		 JOIN calendars c ON c.id = er.calendar_id
		 LEFT JOIN entities ent ON ent.id = er.lore_entity_id AND ent.campaign_id = c.campaign_id
		 WHERE er.calendar_id = ?
		 ORDER BY er.sort_order, er.start_year, er.start_month, er.start_day`, calendarID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var eras []Era
	for rows.Next() {
		var e Era
		if err := rows.Scan(append(eraDests(&e), &e.LoreEntityName)...); err != nil {
			return nil, err
		}
		eras = append(eras, e)
	}
	return eras, rows.Err()
}

// SaveSunLook writes the calendar's sun.
func (r *calendarRepo) SaveSunLook(ctx context.Context, calendarID string, look SunLook) error {
	_, err := r.db.ExecContext(ctx, `UPDATE calendars SET sun_kind = ?, sun_color = ?, sun_style = COALESCE(NULLIF(?, ''), sun_style) WHERE id = ?`,
		look.Kind, look.Color, look.Style, calendarID)
	return err
}

// SetLookBackSettings writes the two switches together. Turning the
// game-night one on leaves the last night's reach alone, so nothing is asked
// before the next night ends.
func (r *calendarRepo) SetLookBackSettings(ctx context.Context, calendarID string, ask, atNightEnd bool) error {
	_, err := r.db.ExecContext(ctx, `UPDATE calendars SET ask_when_day_passes = ?, ask_at_night_end = ? WHERE id = ?`,
		ask, atNightEnd, calendarID)
	return err
}

// SetLookedBack writes the day the Director has looked back up to.
func (r *calendarRepo) SetLookedBack(ctx context.Context, calendarID string, day DayDate) error {
	_, err := r.db.ExecContext(ctx, `UPDATE calendars SET looked_back_year = ?, looked_back_month = ?, looked_back_day = ? WHERE id = ?`,
		day.Year, day.Month, day.Day, calendarID)
	return err
}

// MarkNightEnd records today as how far the night's list reaches, on each of
// the campaign's calendars that asks once a night is over.
func (r *calendarRepo) MarkNightEnd(ctx context.Context, campaignID string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE calendars SET look_back_to_year = current_year, look_back_to_month = current_month, look_back_to_day = current_day
		 WHERE campaign_id = ? AND ask_when_day_passes = 1 AND ask_at_night_end = 1`, campaignID)
	return err
}

// SaveEraLook writes the calendar's era look and each listed era's look
// fields in one transaction, so Save in the settings either keeps all of
// it or none. Every era update is scoped to calendarID, so an id from
// another calendar matches no row (the service refuses one before this).
func (r *calendarRepo) SaveEraLook(ctx context.Context, calendarID string, look EraLook, eras []EraLookWrite) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx,
		`UPDATE calendars SET era_colors_on = ?, era_feel = ?, era_intensity = ?, era_speed = ? WHERE id = ?`,
		look.ColorsOn, look.Feel, look.Intensity, look.Speed, calendarID); err != nil {
		return err
	}
	for _, e := range eras {
		if _, err := tx.ExecContext(ctx,
			`UPDATE calendar_eras SET color = ?, color_2 = ?, style = ?, feel = ? WHERE id = ? AND calendar_id = ?`,
			e.Color, e.Color2, eraStyleOrDefault(e.Style), e.Feel, e.ID, calendarID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// insertEraSQL/insertEraArgs are the one INSERT every era write path
// (CreateEra, SetEras, ApplyImport) shares, so a new column can't be
// written by one and forgotten by another.
const insertEraSQL = `INSERT INTO calendar_eras (calendar_id, name, start_year, start_month, start_day,
        end_year, end_month, end_day, description, color, sort_order,
        color_2, style, feel, lore_entity_id, dm_note, hidden_until_begins)
	 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

func insertEraArgs(calendarID string, e EraInput) []any {
	return []any{calendarID, e.Name, e.StartYear, e.StartMonth, e.StartDay,
		e.EndYear, e.EndMonth, e.EndDay, e.Description, e.Color, e.SortOrder,
		e.Color2, eraStyleOrDefault(e.Style), e.Feel, e.LoreEntityID, e.DMNote, e.HiddenUntilBegins}
}

// eraStyleOrDefault stores an unset style as the column's own default.
func eraStyleOrDefault(style string) string {
	if style == "" {
		return EraStyleGas
	}
	return style
}

// --- Cycles ---

// cycleCols and cycleEntryCols are the column lists for cycle/cycle-entry
// queries; scanCycle/scanCycleEntry read them positionally, see
// calendarCols' doc comment for why appends are safe and insertions are not.
const cycleCols = `id, calendar_id, name, cycle_length, type, sort_order`
const cycleEntryCols = `id, cycle_id, name, icon, year_offset, sort_order`

func scanCycle(scanner interface{ Scan(...any) error }) (*Cycle, error) {
	var c Cycle
	err := scanner.Scan(&c.ID, &c.CalendarID, &c.Name, &c.CycleLength, &c.Type, &c.SortOrder)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func scanCycleEntry(scanner interface{ Scan(...any) error }) (*CycleEntry, error) {
	var e CycleEntry
	err := scanner.Scan(&e.ID, &e.CycleID, &e.Name, &e.Icon, &e.YearOffset, &e.SortOrder)
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// SetCycles replaces all cycles and their entries for a calendar.
func (r *calendarRepo) SetCycles(ctx context.Context, calendarID string, cycles []CycleInput) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Entries cascade via FK when their cycle is deleted.
	if _, err := tx.ExecContext(ctx, `DELETE FROM calendar_cycles WHERE calendar_id = ?`, calendarID); err != nil {
		return err
	}
	for _, c := range cycles {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO calendar_cycles (calendar_id, name, cycle_length, type, sort_order)
			 VALUES (?, ?, ?, ?, ?)`,
			calendarID, c.Name, c.CycleLength, c.Type, c.SortOrder)
		if err != nil {
			return err
		}
		cycleID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		for _, e := range c.Entries {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO calendar_cycle_entries (cycle_id, name, icon, year_offset, sort_order)
				 VALUES (?, ?, ?, ?, ?)`,
				cycleID, e.Name, e.Icon, e.YearOffset, e.SortOrder,
			); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// GetCycles returns all cycles with their entries for a calendar.
func (r *calendarRepo) GetCycles(ctx context.Context, calendarID string) ([]Cycle, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+cycleCols+` FROM calendar_cycles WHERE calendar_id = ? ORDER BY sort_order`, calendarID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cycles []Cycle
	for rows.Next() {
		c, err := scanCycle(rows)
		if err != nil {
			return nil, err
		}
		cycles = append(cycles, *c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range cycles {
		entryRows, err := r.db.QueryContext(ctx,
			`SELECT `+cycleEntryCols+` FROM calendar_cycle_entries WHERE cycle_id = ? ORDER BY sort_order`, cycles[i].ID)
		if err != nil {
			return nil, err
		}
		for entryRows.Next() {
			e, err := scanCycleEntry(entryRows)
			if err != nil {
				entryRows.Close()
				return nil, err
			}
			cycles[i].Entries = append(cycles[i].Entries, *e)
		}
		entryRows.Close()
		if err := entryRows.Err(); err != nil {
			return nil, err
		}
	}
	return cycles, nil
}

// --- Festivals ---

// festivalCols is the column list for festival queries; scanFestival reads
// it positionally, see calendarCols' doc comment for why appends are safe
// and insertions are not.
const festivalCols = `id, calendar_id, name, month, day, after_month, description, color, icon, sort_order`

func scanFestival(scanner interface{ Scan(...any) error }) (*Festival, error) {
	var f Festival
	err := scanner.Scan(&f.ID, &f.CalendarID, &f.Name, &f.Month, &f.Day, &f.AfterMonth,
		&f.Description, &f.Color, &f.Icon, &f.SortOrder)
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// SetFestivals replaces all festivals for a calendar.
func (r *calendarRepo) SetFestivals(ctx context.Context, calendarID string, festivals []FestivalInput) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM calendar_festivals WHERE calendar_id = ?`, calendarID); err != nil {
		return err
	}
	for _, f := range festivals {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO calendar_festivals (calendar_id, name, month, day, after_month, description, color, icon, sort_order)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			calendarID, f.Name, f.Month, f.Day, f.AfterMonth, f.Description, f.Color, f.Icon, f.SortOrder,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// GetFestivals returns all festivals for a calendar.
func (r *calendarRepo) GetFestivals(ctx context.Context, calendarID string) ([]Festival, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+festivalCols+` FROM calendar_festivals WHERE calendar_id = ? ORDER BY sort_order`, calendarID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var festivals []Festival
	for rows.Next() {
		f, err := scanFestival(rows)
		if err != nil {
			return nil, err
		}
		festivals = append(festivals, *f)
	}
	return festivals, rows.Err()
}

// --- Import ---

// ApplyImport runs the entire calendar-import write workflow within one
// transaction. SQL is duplicated from the corresponding Set* methods (moons
// and eras share the upsert helpers instead) rather than calling them
// directly, so those methods' own transaction boundaries and tests are
// untouched by this one; a future sub-resource added to ImportResult needs
// the same treatment here.
func (r *calendarRepo) ApplyImport(ctx context.Context, cal *Calendar, result *ImportResult) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin import tx: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx,
		`UPDATE calendars SET name = ?, description = ?, epoch_name = ?, mode = ?,
		        current_year = ?, current_month = ?, current_day = ?,
		        hours_per_day = ?, minutes_per_hour = ?, seconds_per_minute = ?,
		        current_hour = ?, current_minute = ?,
		        leap_year_every = ?, leap_year_offset = ?,
		        hemisphere = ?, forecasts_enabled = ?, month_starts_new_week = ?,
		        tracks_real_time = ?, real_time_zone = ?,
		        looked_back_year = NULL, looked_back_month = NULL, looked_back_day = NULL,
		        look_back_to_year = NULL, look_back_to_month = NULL, look_back_to_day = NULL
		 WHERE id = ?`,
		cal.Name, cal.Description, cal.EpochName, cal.Mode,
		cal.CurrentYear, cal.CurrentMonth, cal.CurrentDay,
		cal.HoursPerDay, cal.MinutesPerHour, cal.SecondsPerMinute,
		cal.CurrentHour, cal.CurrentMinute,
		cal.LeapYearEvery, cal.LeapYearOffset,
		cal.Hemisphere, cal.ForecastsEnabled, cal.MonthStartsNewWeek,
		cal.TracksRealTime, cal.RealTimeZone, cal.ID,
	); err != nil {
		return fmt.Errorf("update calendar: %w", err)
	}
	if l := result.Settings.EraLook; l != nil {
		if _, err := tx.ExecContext(ctx,
			`UPDATE calendars SET era_colors_on = ?, era_feel = ?, era_intensity = ?, era_speed = ? WHERE id = ?`,
			l.ColorsOn, l.Feel, l.Intensity, l.Speed, cal.ID); err != nil {
			return fmt.Errorf("update era look: %w", err)
		}
	}
	if l := result.Settings.Sun; l != nil {
		if _, err := tx.ExecContext(ctx,
			`UPDATE calendars SET sun_kind = ?, sun_color = ?, sun_style = COALESCE(NULLIF(?, ''), sun_style) WHERE id = ?`,
			l.Kind, l.Color, l.Style, cal.ID); err != nil {
			return fmt.Errorf("update sun: %w", err)
		}
	}

	if len(result.Months) > 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM calendar_months WHERE calendar_id = ?`, cal.ID); err != nil {
			return fmt.Errorf("delete months: %w", err)
		}
		for _, m := range result.Months {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO calendar_months (calendar_id, name, days, sort_order, is_intercalary, leap_year_days)
				 VALUES (?, ?, ?, ?, ?, ?)`,
				cal.ID, m.Name, m.Days, m.SortOrder, m.IsIntercalary, m.LeapYearDays,
			); err != nil {
				return fmt.Errorf("insert month %q: %w", m.Name, err)
			}
		}
	}

	if len(result.Weekdays) > 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM calendar_weekdays WHERE calendar_id = ?`, cal.ID); err != nil {
			return fmt.Errorf("delete weekdays: %w", err)
		}
		for _, w := range result.Weekdays {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO calendar_weekdays (calendar_id, name, sort_order, is_rest_day)
				 VALUES (?, ?, ?, ?)`,
				cal.ID, w.Name, w.SortOrder, w.IsRestDay,
			); err != nil {
				return fmt.Errorf("insert weekday %q: %w", w.Name, err)
			}
		}
	}

	// Moons upsert by id, preserving HiddenFromPlayers and the render params
	// for any moon the import re-describes by id; an import with an empty
	// moon list clears the calendar's moons.
	if err := upsertMoons(ctx, tx, cal.ID, result.Moons); err != nil {
		return fmt.Errorf("apply moons: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM calendar_seasons WHERE calendar_id = ?`, cal.ID); err != nil {
		return fmt.Errorf("delete seasons: %w", err)
	}
	for _, s := range result.Seasons {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO calendar_seasons (calendar_id, name, start_month, start_day, end_month, end_day, description, color, weather_effect)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			cal.ID, s.Name, s.StartMonth, s.StartDay, s.EndMonth, s.EndDay, s.Description, s.Color, s.WeatherEffect,
		); err != nil {
			return fmt.Errorf("insert season %q: %w", s.Name, err)
		}
	}

	// Eras upsert by id (no import format supplies ids today, so this still
	// inserts every era fresh when the import carries any); skip entirely
	// when the import carries none, so a format with no era concept can't
	// wipe out eras the campaign already has, matching months and weekdays
	// above.
	if len(result.Eras) > 0 {
		if err := upsertEras(ctx, tx, cal.ID, result.Eras); err != nil {
			return fmt.Errorf("apply eras: %w", err)
		}
	}

	// Cycles (with their entries) and festivals: same skip-when-empty rule
	// as eras above, and the same replace-all SQL SetCycles/SetFestivals
	// use (duplicated per this method's own doc comment, not called
	// directly, so their transaction boundaries stay untouched by this one).
	if len(result.Cycles) > 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM calendar_cycles WHERE calendar_id = ?`, cal.ID); err != nil {
			return fmt.Errorf("delete cycles: %w", err)
		}
		for _, c := range result.Cycles {
			res, err := tx.ExecContext(ctx,
				`INSERT INTO calendar_cycles (calendar_id, name, cycle_length, type, sort_order)
				 VALUES (?, ?, ?, ?, ?)`,
				cal.ID, c.Name, c.CycleLength, c.Type, c.SortOrder)
			if err != nil {
				return fmt.Errorf("insert cycle %q: %w", c.Name, err)
			}
			cycleID, err := res.LastInsertId()
			if err != nil {
				return fmt.Errorf("insert cycle %q: %w", c.Name, err)
			}
			for _, e := range c.Entries {
				if _, err := tx.ExecContext(ctx,
					`INSERT INTO calendar_cycle_entries (cycle_id, name, icon, year_offset, sort_order)
					 VALUES (?, ?, ?, ?, ?)`,
					cycleID, e.Name, e.Icon, e.YearOffset, e.SortOrder,
				); err != nil {
					return fmt.Errorf("insert cycle %q entry %q: %w", c.Name, e.Name, err)
				}
			}
		}
	}

	if len(result.Festivals) > 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM calendar_festivals WHERE calendar_id = ?`, cal.ID); err != nil {
			return fmt.Errorf("delete festivals: %w", err)
		}
		for _, f := range result.Festivals {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO calendar_festivals (calendar_id, name, month, day, after_month, description, color, icon, sort_order)
				 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				cal.ID, f.Name, f.Month, f.Day, f.AfterMonth, f.Description, f.Color, f.Icon, f.SortOrder,
			); err != nil {
				return fmt.Errorf("insert festival %q: %w", f.Name, err)
			}
		}
	}

	return tx.Commit()
}
