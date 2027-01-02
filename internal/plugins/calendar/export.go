// Package calendar — export.go provides JSON export of calendar configurations.
// Exports include all sub-resources (months, weekdays, moons, seasons, eras,
// cycles, festivals, weather) in Chronicle's native format. Events are
// optionally included in the export and read back on import (#779, see
// ImportResult.Events and parseChronicle in import.go) — a Chronicle
// export/import round-trip covers events as well as calendar structure.
package calendar

import "encoding/json"

// ChronicleExport is the top-level JSON envelope for calendar export.
// This is Chronicle's native format — a superset of what can be imported
// from external sources (Simple Calendar, Calendaria).
type ChronicleExport struct {
	Format   string         `json:"format"`  // "chronicle-calendar-v1"
	Version  int            `json:"version"` // schema version (2)
	Calendar ExportCalendar `json:"calendar"`
	// Events is written by BuildExport and read back by parseChronicle into
	// ImportResult.Events (#779), then recreated by
	// CalendarService.CreateCalendarFromImport.
	Events []ExportEvent `json:"events,omitempty"`
}

// ExportCalendar holds the calendar configuration for export.
type ExportCalendar struct {
	Name             string  `json:"name"`
	Description      *string `json:"description,omitempty"`
	Mode             string  `json:"mode"` // "fantasy" or "reallife"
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
	// Preserves whether the calendar is wall-clock authoritative and which
	// IANA zone anchors it, so export/re-import round-trips it. RealTimeZone is
	// omitted when unset (manual).
	TracksRealTime     bool    `json:"tracks_real_time"`
	RealTimeZone       *string `json:"real_time_zone,omitempty"`
	Hemisphere         *string `json:"hemisphere,omitempty"`
	ForecastsEnabled   bool    `json:"forecasts_enabled"`
	MonthStartsNewWeek bool    `json:"month_starts_new_week"`
	// EraLook is nil in a file written before era looks existed; the import
	// then keeps the defaults.
	EraLook *EraLook `json:"era_look,omitempty"`
	// Sun is nil in a file written before suns had a kind.
	Sun       *SunLook         `json:"sun,omitempty"`
	Months    []ExportMonth    `json:"months"`
	Weekdays  []ExportWeekday  `json:"weekdays"`
	Moons     []ExportMoon     `json:"moons,omitempty"`
	Seasons   []ExportSeason   `json:"seasons,omitempty"`
	Eras      []ExportEra      `json:"eras,omitempty"`
	Cycles    []ExportCycle    `json:"cycles,omitempty"`
	Festivals []ExportFestival `json:"festivals,omitempty"`
	Weather   *WeatherInput    `json:"weather,omitempty"`
}

// ExportMonth is a month definition for export.
type ExportMonth struct {
	Name          string `json:"name"`
	Days          int    `json:"days"`
	SortOrder     int    `json:"sort_order"`
	IsIntercalary bool   `json:"is_intercalary"`
	LeapYearDays  int    `json:"leap_year_days"`
}

// ExportWeekday is a weekday definition for export.
type ExportWeekday struct {
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
	IsRestDay bool   `json:"is_rest_day"`
}

// ExportMoon is a moon definition for export. It carries no lore page: a
// page id means nothing in another campaign (campaign export carries the
// page by slug instead).
type ExportMoon struct {
	Name              string  `json:"name"`
	CycleDays         float64 `json:"cycle_days"`
	PhaseOffset       float64 `json:"phase_offset"`
	Color             string  `json:"color"`
	HiddenFromPlayers bool    `json:"hidden_from_players,omitempty"`
	// Strength is how strongly the sky shows the moon's colour, 0 to 1;
	// absent when the moon uses the sky's default.
	Strength *float64 `json:"strength,omitempty"`
	// Ref is the moon's id in the exporting calendar, so a repeat rule that
	// names it can be pointed at the re-created moon on import.
	Ref int `json:"ref,omitempty"`
}

// ExportSeason is a season definition for export.
type ExportSeason struct {
	Name          string  `json:"name"`
	StartMonth    int     `json:"start_month"`
	StartDay      int     `json:"start_day"`
	EndMonth      int     `json:"end_month"`
	EndDay        int     `json:"end_day"`
	Description   *string `json:"description,omitempty"`
	Color         string  `json:"color"`
	WeatherEffect *string `json:"weather_effect,omitempty"`
	// Ref is the season's id in the exporting calendar, for the same reason
	// as ExportMoon.Ref.
	Ref int `json:"ref,omitempty"`
}

// ExportEra is an era definition for export. Field order matches EraInput's
// creatable fields exactly: import.go converts between the two with a direct
// type conversion (EraInput(e)), which requires identical field name/type/
// order on both sides.
type ExportEra struct {
	ID          *int    `json:"id,omitempty"`
	Name        string  `json:"name"`
	StartYear   int     `json:"start_year"`
	StartMonth  int     `json:"start_month"`
	StartDay    int     `json:"start_day"`
	EndYear     *int    `json:"end_year,omitempty"`
	EndMonth    *int    `json:"end_month,omitempty"`
	EndDay      *int    `json:"end_day,omitempty"`
	Description *string `json:"description,omitempty"`
	Color       string  `json:"color"`
	SortOrder   int     `json:"sort_order"`
	// The era's look and lore (see Era). LoreEntityID is never written: a
	// page id means nothing in another campaign, and parseChronicle drops
	// one a file carries anyway.
	Color2            *string `json:"color_2,omitempty"`
	Style             string  `json:"style,omitempty"`
	Feel              *string `json:"feel,omitempty"`
	LoreEntityID      *string `json:"lore_entity_id,omitempty"`
	DMNote            *string `json:"dm_note,omitempty"`
	HiddenUntilBegins bool    `json:"hidden_until_begins,omitempty"`
}

// ExportCycle is a cycle definition for export.
type ExportCycle struct {
	Name        string             `json:"name"`
	CycleLength int                `json:"cycle_length"`
	Type        string             `json:"type"`
	SortOrder   int                `json:"sort_order"`
	Entries     []ExportCycleEntry `json:"entries,omitempty"`
}

// ExportCycleEntry is a cycle entry for export.
type ExportCycleEntry struct {
	Name       string  `json:"name"`
	Icon       *string `json:"icon,omitempty"`
	YearOffset int     `json:"year_offset"`
	SortOrder  int     `json:"sort_order"`
}

// ExportFestival is a festival definition for export.
type ExportFestival struct {
	Name        string  `json:"name"`
	Month       *int    `json:"month,omitempty"`
	Day         *int    `json:"day,omitempty"`
	AfterMonth  *int    `json:"after_month,omitempty"`
	Description *string `json:"description,omitempty"`
	Color       *string `json:"color,omitempty"`
	Icon        *string `json:"icon,omitempty"`
	SortOrder   int     `json:"sort_order"`
}

// ExportEvent is a calendar event for export.
type ExportEvent struct {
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
	Visibility               string  `json:"visibility"`
	// Kind is the event's kind SLUG, not its numeric id: an id only means
	// something within the campaign that minted it, while a slug can be
	// looked up or recreated by slug in the target campaign on re-import.
	Kind      *string `json:"kind,omitempty"`
	Announced *string `json:"announced,omitempty"`
	Color     *string `json:"color,omitempty"`
	Icon      *string `json:"icon,omitempty"`
	AllDay    bool    `json:"all_day"`
	Payload   *string `json:"payload,omitempty"`
	// Ref is the event's id in the exporting calendar, which another event's
	// rule may name; RecurrenceRule is carried only for a "rule" event, with
	// the exporting calendar's moon, season and event ids.
	Ref            string          `json:"ref,omitempty"`
	RecurrenceRule json.RawMessage `json:"recurrence_rule,omitempty"`
	// Status, Outcome and MovedFrom* carry what became of the event; a file
	// without them reads as planned.
	Status         string  `json:"status,omitempty"`
	Outcome        *string `json:"outcome,omitempty"`
	MovedFromYear  *int    `json:"moved_from_year,omitempty"`
	MovedFromMonth *int    `json:"moved_from_month,omitempty"`
	MovedFromDay   *int    `json:"moved_from_day,omitempty"`
	// AskAfter is the event's bell; a file without it reads as silent.
	AskAfter bool `json:"ask_after,omitempty"`
}

// BuildExport creates a ChronicleExport from a fully-loaded Calendar and
// optional events. The calendar must have sub-resources eager-loaded.
func BuildExport(cal *Calendar, events []Event, includeEvents bool) *ChronicleExport {
	look, sun := cal.EraLook, cal.Sun
	export := &ChronicleExport{
		Format:  "chronicle-calendar-v1",
		Version: 2,
		Calendar: ExportCalendar{
			Name:               cal.Name,
			Description:        cal.Description,
			Mode:               cal.Mode,
			EpochName:          cal.EpochName,
			CurrentYear:        cal.CurrentYear,
			CurrentMonth:       cal.CurrentMonth,
			CurrentDay:         cal.CurrentDay,
			CurrentHour:        cal.CurrentHour,
			CurrentMinute:      cal.CurrentMinute,
			HoursPerDay:        cal.HoursPerDay,
			MinutesPerHour:     cal.MinutesPerHour,
			SecondsPerMinute:   cal.SecondsPerMinute,
			LeapYearEvery:      cal.LeapYearEvery,
			LeapYearOffset:     cal.LeapYearOffset,
			TracksRealTime:     cal.TracksRealTime,
			RealTimeZone:       cal.RealTimeZone,
			Hemisphere:         cal.Hemisphere,
			ForecastsEnabled:   cal.ForecastsEnabled,
			MonthStartsNewWeek: cal.MonthStartsNewWeek,
			EraLook:            &look,
			Sun:                &sun,
		},
	}

	// Months.
	for _, m := range cal.Months {
		export.Calendar.Months = append(export.Calendar.Months, ExportMonth{
			Name:          m.Name,
			Days:          m.Days,
			SortOrder:     m.SortOrder,
			IsIntercalary: m.IsIntercalary,
			LeapYearDays:  m.LeapYearDays,
		})
	}

	// Weekdays.
	for _, w := range cal.Weekdays {
		export.Calendar.Weekdays = append(export.Calendar.Weekdays, ExportWeekday{
			Name:      w.Name,
			SortOrder: w.SortOrder,
			IsRestDay: w.IsRestDay,
		})
	}

	// Moons.
	for _, m := range cal.Moons {
		export.Calendar.Moons = append(export.Calendar.Moons, ExportMoon{
			Name:              m.Name,
			CycleDays:         m.CycleDays,
			PhaseOffset:       m.PhaseOffset,
			Color:             m.Color,
			HiddenFromPlayers: m.HiddenFromPlayers,
			Strength:          moonStrengthPtr(m.Tint),
			Ref:               m.ID,
		})
	}

	// Seasons.
	for _, s := range cal.Seasons {
		export.Calendar.Seasons = append(export.Calendar.Seasons, ExportSeason{
			Name:          s.Name,
			StartMonth:    s.StartMonth,
			StartDay:      s.StartDay,
			EndMonth:      s.EndMonth,
			EndDay:        s.EndDay,
			Description:   s.Description,
			Color:         s.Color,
			WeatherEffect: s.WeatherEffect,
			Ref:           s.ID,
		})
	}

	// Eras.
	for _, e := range cal.Eras {
		export.Calendar.Eras = append(export.Calendar.Eras, ExportEra{
			Name:              e.Name,
			StartYear:         e.StartYear,
			StartMonth:        e.StartMonth,
			StartDay:          e.StartDay,
			EndYear:           e.EndYear,
			EndMonth:          e.EndMonth,
			EndDay:            e.EndDay,
			Description:       e.Description,
			Color:             e.Color,
			SortOrder:         e.SortOrder,
			Color2:            e.Color2,
			Style:             e.Style,
			Feel:              e.Feel,
			DMNote:            e.DMNote,
			HiddenUntilBegins: e.HiddenUntilBegins,
		})
	}

	// Cycles.
	for _, c := range cal.Cycles {
		ec := ExportCycle{
			Name:        c.Name,
			CycleLength: c.CycleLength,
			Type:        c.Type,
			SortOrder:   c.SortOrder,
		}
		for _, entry := range c.Entries {
			ec.Entries = append(ec.Entries, ExportCycleEntry{
				Name:       entry.Name,
				Icon:       entry.Icon,
				YearOffset: entry.YearOffset,
				SortOrder:  entry.SortOrder,
			})
		}
		export.Calendar.Cycles = append(export.Calendar.Cycles, ec)
	}

	// Festivals.
	for _, f := range cal.Festivals {
		export.Calendar.Festivals = append(export.Calendar.Festivals, ExportFestival{
			Name:        f.Name,
			Month:       f.Month,
			Day:         f.Day,
			AfterMonth:  f.AfterMonth,
			Description: f.Description,
			Color:       f.Color,
			Icon:        f.Icon,
			SortOrder:   f.SortOrder,
		})
	}

	// Events (optional).
	if includeEvents && len(events) > 0 {
		for _, evt := range events {
			var rule json.RawMessage
			if evt.usesRuleType() && evt.RecurrenceRule != nil {
				rule, _ = json.Marshal(evt.RecurrenceRule) // plain structs: cannot fail
			}
			export.Events = append(export.Events, ExportEvent{
				Name:                     evt.Name,
				Description:              evt.Description,
				DescriptionHTML:          evt.DescriptionHTML,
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
				Visibility:               evt.Visibility,
				Kind:                     nonEmptyPtr(evt.KindSlug),
				Announced:                evt.Announced,
				Color:                    evt.Color,
				Icon:                     evt.Icon,
				AllDay:                   evt.AllDay,
				Payload:                  evt.Payload,
				Ref:                      evt.ID,
				RecurrenceRule:           rule,
				Status:                   exportedStatus(evt.Status),
				Outcome:                  evt.Outcome,
				MovedFromYear:            evt.MovedFromYear,
				MovedFromMonth:           evt.MovedFromMonth,
				MovedFromDay:             evt.MovedFromDay,
				AskAfter:                 evt.AskAfter,
			})
		}
	}

	return export
}

// nonEmptyPtr returns nil for "", else a pointer to s: the empty string and
// "no value at all" are the same thing for a joined display field like
// Event.KindSlug, so the exported JSON omits the key rather than emitting "".
func nonEmptyPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// exportedStatus leaves a planned event's status out of the file, so an
// export of a calendar nobody has answered reads as it always did.
func exportedStatus(s string) string {
	if storedStatus(s) == EventStatusPlanned {
		return ""
	}
	return s
}
