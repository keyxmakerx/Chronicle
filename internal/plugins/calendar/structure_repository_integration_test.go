package calendar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestApplyStructure_Integration runs a structure save against MariaDB:
// moons and seasons keep their rows (and what the editor doesn't show),
// month positions are remapped on events and eras including a swap, the
// current date and leap rule change and nothing else on the calendar row
// does, and a failure part-way writes nothing.
func TestApplyStructure_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openTestDB(t)
	ctx := context.Background()
	repo := NewCalendarRepository(db)
	events := NewEventRepository(db)
	fix := newTestCampaign(t, db, "structure")

	fixed := func(w StructureWrite) func(*StructureState) (*StructureWrite, error) {
		return func(*StructureState) (*StructureWrite, error) { return &w, nil }
	}

	setup := func(t *testing.T) (*Calendar, int, int) {
		t.Helper()
		cal := newTestCalendar(testUUID(t), fix.CampaignID, "Structure")
		cal.CurrentYear, cal.CurrentMonth, cal.CurrentDay = 5, 3, 7
		cal.LeapYearEvery = 4
		desc := "keep me"
		cal.Description = &desc
		if err := repo.Create(ctx, cal); err != nil {
			t.Fatalf("Create: %v", err)
		}
		if err := repo.SetMonths(ctx, cal.ID, []MonthInput{
			{Name: "Alpha", Days: 30, SortOrder: 0}, {Name: "Beta", Days: 30, SortOrder: 1}, {Name: "Gamma", Days: 30, SortOrder: 2},
		}); err != nil {
			t.Fatalf("SetMonths: %v", err)
		}
		tint := "#ff0000"
		if err := repo.SetMoons(ctx, cal.ID, []MoonInput{{Name: "Luna", CycleDays: 28, PhaseOffset: 3, Color: "#123456", Tint: &tint, HiddenFromPlayers: true}}); err != nil {
			t.Fatalf("SetMoons: %v", err)
		}
		moons, _ := repo.GetMoons(ctx, cal.ID)
		weather := "rain"
		if err := repo.SetSeasons(ctx, cal.ID, []Season{{Name: "Warm", StartMonth: 1, StartDay: 1, EndMonth: 2, EndDay: 30, Color: "#00ff00", WeatherEffect: &weather}}); err != nil {
			t.Fatalf("SetSeasons: %v", err)
		}
		seasons, _ := repo.GetSeasons(ctx, cal.ID)
		return cal, moons[0].ID, seasons[0].ID
	}

	t.Run("a save stores the week switch with the rest of the structure", func(t *testing.T) {
		cal, _, _ := setup(t)
		w := StructureWrite{
			Months:             []MonthInput{{Name: "Alpha", Days: 30, SortOrder: 0}},
			Weekdays:           []WeekdayInput{{Name: "One", SortOrder: 0}},
			MonthStartsNewWeek: true,
			CurrentMonth:       1, CurrentDay: 1,
		}
		if err := repo.ApplyStructure(ctx, cal.ID, fixed(w)); err != nil {
			t.Fatalf("ApplyStructure: %v", err)
		}
		got, _ := repo.GetByID(ctx, cal.ID)
		if !got.MonthStartsNewWeek {
			t.Error("month_starts_new_week was not saved")
		}
		w.MonthStartsNewWeek = false
		if err := repo.ApplyStructure(ctx, cal.ID, fixed(w)); err != nil {
			t.Fatalf("ApplyStructure: %v", err)
		}
		if got, _ = repo.GetByID(ctx, cal.ID); got.MonthStartsNewWeek {
			t.Error("month_starts_new_week was not cleared")
		}
	})

	t.Run("a save keeps moon and season rows, remaps positions and sets today", func(t *testing.T) {
		cal, moonID, seasonID := setup(t)
		end := 3
		endY, endD := 5, 2
		mk := func(name string, month int) *Event {
			return &Event{ID: testUUID(t), CalendarID: cal.ID, Name: name, Year: 5, Month: month, Day: 2, Visibility: "everyone", AllDay: true}
		}
		inAlpha, inGamma, spanning := mk("in alpha", 1), mk("in gamma", 3), mk("spanning", 1)
		spanning.EndYear, spanning.EndMonth, spanning.EndDay = &endY, &end, &endD
		for _, e := range []*Event{inAlpha, inGamma, spanning} {
			if err := events.CreateEvent(ctx, e); err != nil {
				t.Fatalf("CreateEvent: %v", err)
			}
		}
		era, err := repo.CreateEra(ctx, cal.ID, EraInput{Name: "Age", StartYear: 1, StartMonth: 3, StartDay: 1, Color: "#6366f1"})
		if err != nil {
			t.Fatalf("CreateEra: %v", err)
		}

		// Gamma and Alpha swap places; Beta stays second.
		w := StructureWrite{
			Months:        []MonthInput{{Name: "Gamma", Days: 30, SortOrder: 0}, {Name: "Beta", Days: 30, SortOrder: 1}, {Name: "Alpha", Days: 30, SortOrder: 2}},
			Weekdays:      []WeekdayInput{{Name: "One", SortOrder: 0}, {Name: "Two", SortOrder: 1, IsRestDay: true}},
			Moons:         []MoonInput{{ID: &moonID, Name: "Selene", CycleDays: 30, Color: "#808080"}, {Name: "Second", CycleDays: 9, Color: "#c0c0c0"}},
			Seasons:       []Season{{ID: seasonID, Name: "Summer", StartMonth: 3, StartDay: 1, EndMonth: 2, EndDay: 30, Color: "#808080"}},
			LeapYearEvery: 0,
			CurrentMonth:  1, CurrentDay: 7,
			MonthRemap: map[int]int{1: 3, 3: 1},
		}
		if err := repo.ApplyStructure(ctx, cal.ID, fixed(w)); err != nil {
			t.Fatalf("ApplyStructure: %v", err)
		}

		got, _ := repo.GetByID(ctx, cal.ID)
		if got.CurrentYear != 5 || got.CurrentMonth != 1 || got.CurrentDay != 7 || got.LeapYearEvery != 0 {
			t.Errorf("calendar = year %d month %d day %d leap %d, want 5/1/7 leap 0", got.CurrentYear, got.CurrentMonth, got.CurrentDay, got.LeapYearEvery)
		}
		if got.Description == nil || *got.Description != "keep me" || got.Name != "Structure" {
			t.Errorf("a structure save must not touch other calendar columns, got name %q description %v", got.Name, got.Description)
		}

		months, _ := repo.GetMonths(ctx, cal.ID)
		if len(months) != 3 || months[0].Name != "Gamma" || months[2].Name != "Alpha" {
			t.Errorf("months = %+v", months)
		}
		weekdays, _ := repo.GetWeekdays(ctx, cal.ID)
		if len(weekdays) != 2 || !weekdays[1].IsRestDay {
			t.Errorf("weekdays = %+v", weekdays)
		}

		moons, _ := repo.GetMoons(ctx, cal.ID)
		var kept *Moon
		for i := range moons {
			if moons[i].ID == moonID {
				kept = &moons[i]
			}
		}
		if len(moons) != 2 || kept == nil {
			t.Fatalf("moons = %+v, want moon %d kept plus one new", moons, moonID)
		}
		if kept.Name != "Selene" || kept.CycleDays != 30 {
			t.Errorf("kept moon = %+v, want name and cycle updated", kept)
		}
		if !kept.HiddenFromPlayers || kept.Color != "#123456" || kept.PhaseOffset != 3 || kept.Tint == nil || *kept.Tint != "#ff0000" {
			t.Errorf("kept moon lost what the editor doesn't show: %+v", kept)
		}

		seasons, _ := repo.GetSeasons(ctx, cal.ID)
		if len(seasons) != 1 || seasons[0].ID != seasonID || seasons[0].Name != "Summer" || seasons[0].StartMonth != 3 {
			t.Errorf("seasons = %+v, want season %d updated in place", seasons, seasonID)
		}
		if seasons[0].Color != "#00ff00" || seasons[0].WeatherEffect == nil || *seasons[0].WeatherEffect != "rain" {
			t.Errorf("kept season lost its colour or weather: %+v", seasons[0])
		}

		check := func(id string, wantMonth int, wantEnd *int) {
			t.Helper()
			e, err := events.GetEvent(ctx, id)
			if err != nil {
				t.Fatalf("GetEvent: %v", err)
			}
			if e.Month != wantMonth {
				t.Errorf("event %s month = %d, want %d", e.Name, e.Month, wantMonth)
			}
			if wantEnd != nil && (e.EndMonth == nil || *e.EndMonth != *wantEnd) {
				t.Errorf("event %s end month = %v, want %d", e.Name, e.EndMonth, *wantEnd)
			}
		}
		one := 1
		check(inAlpha.ID, 3, nil)
		check(inGamma.ID, 1, nil)
		check(spanning.ID, 3, &one)

		gotEra, _ := repo.GetEraByID(ctx, era.ID)
		if gotEra.StartMonth != 1 {
			t.Errorf("era start month = %d, want 1 (Gamma's new place)", gotEra.StartMonth)
		}
	})

	t.Run("a failure part-way writes nothing", func(t *testing.T) {
		cal, moonID, _ := setup(t)
		w := StructureWrite{
			Months:   []MonthInput{{Name: "Only", Days: 10}},
			Weekdays: []WeekdayInput{{Name: "One"}},
			// A season name past its column fails the season write after the
			// calendar row, months, weekdays and moons have been written.
			Moons:        []MoonInput{{ID: &moonID, Name: "Changed", CycleDays: 5}},
			Seasons:      []Season{{Name: strings.Repeat("x", 300), StartMonth: 1, StartDay: 1, EndMonth: 1, EndDay: 1, Color: "#808080"}},
			CurrentMonth: 1, CurrentDay: 1,
		}
		err := repo.ApplyStructure(ctx, cal.ID, fixed(w))
		if err == nil {
			t.Fatal("expected the oversized season name to fail")
		}
		got, _ := repo.GetByID(ctx, cal.ID)
		if got.CurrentMonth != 3 || got.CurrentDay != 7 || got.LeapYearEvery != 4 {
			t.Errorf("calendar row changed despite the rollback: %+v", got)
		}
		months, _ := repo.GetMonths(ctx, cal.ID)
		if len(months) != 3 {
			t.Errorf("months = %d, want the original 3", len(months))
		}
		moons, _ := repo.GetMoons(ctx, cal.ID)
		if len(moons) != 1 || moons[0].Name != "Luna" {
			t.Errorf("moons changed despite the rollback: %+v", moons)
		}
	})

	t.Run("day weather follows a month swap, and a displaced reading gives way", func(t *testing.T) {
		cal, moonID, seasonID := setup(t)
		mustExec(t, db, `INSERT INTO calendar_weather_days (calendar_id, year, month, day, preset_label) VALUES
			(?, 5, 1, 5, 'alpha'), (?, 5, 3, 5, 'gamma'), (?, 5, 2, 7, 'beta'), (?, 5, 2, 5, 'beta-displaced')`,
			cal.ID, cal.ID, cal.ID, cal.ID)
		// Gamma moves to 1st and Alpha to 2nd; Beta has no counterpart, so
		// its readings stay at position 2, except Beta 5, whose day Alpha 5
		// now claims.
		w := StructureWrite{
			Months:       []MonthInput{{Name: "Gamma", Days: 30}, {Name: "Alpha", Days: 30}, {Name: "New", Days: 30}},
			Weekdays:     []WeekdayInput{{Name: "One"}},
			Moons:        []MoonInput{{ID: &moonID, Name: "Luna", CycleDays: 28}},
			Seasons:      []Season{{ID: seasonID, Name: "Warm", StartMonth: 1, StartDay: 1, EndMonth: 2, EndDay: 30}},
			CurrentMonth: 1, CurrentDay: 7,
			MonthRemap: map[int]int{1: 2, 3: 1},
		}
		if err := repo.ApplyStructure(ctx, cal.ID, fixed(w)); err != nil {
			t.Fatalf("ApplyStructure: %v", err)
		}
		rows, err := db.Query(`SELECT month, day, preset_label FROM calendar_weather_days WHERE calendar_id = ? ORDER BY month, day`, cal.ID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var got []string
		for rows.Next() {
			var m, d int
			var label string
			if err := rows.Scan(&m, &d, &label); err != nil {
				t.Fatal(err)
			}
			got = append(got, fmt.Sprintf("%d/%d %s", m, d, label))
		}
		want := []string{"1/5 gamma", "2/5 alpha", "2/7 beta"}
		if strings.Join(got, ", ") != strings.Join(want, ", ") {
			t.Errorf("weather = %v, want %v (alpha moved onto Beta 5's day, which gave way)", got, want)
		}
	})

	// realSave saves edit through the real planner, so the rewritten rules and
	// the override moves come from the same code a user's save runs.
	realSave := func(t *testing.T, cal *Calendar, edit StructureEdit) *StructurePreview {
		t.Helper()
		var preview *StructurePreview
		err := repo.ApplyStructure(ctx, cal.ID, func(st *StructureState) (*StructureWrite, error) {
			plan := planStructureEdit(st.Calendar, st.Events, st.WeatherDays, st.Rules, st.Overrides, edit)
			preview = &plan.preview
			return structureWriteFor(edit, plan), nil
		})
		if err != nil {
			t.Fatalf("ApplyStructure: %v", err)
		}
		return preview
	}
	editOf := func(t *testing.T, cal *Calendar, months ...string) StructureEdit {
		t.Helper()
		moons, _ := repo.GetMoons(ctx, cal.ID)
		seasons, _ := repo.GetSeasons(ctx, cal.ID)
		e := StructureEdit{Weekdays: []WeekdayInput{{Name: "One"}}, Seasons: seasons, LeapYearEvery: cal.LeapYearEvery}
		for _, m := range moons {
			id := m.ID
			e.Moons = append(e.Moons, MoonInput{ID: &id, Name: m.Name, CycleDays: m.CycleDays})
		}
		for _, n := range months {
			e.Months = append(e.Months, MonthInput{Name: n, Days: 30})
		}
		return e
	}
	ruleEvent := func(t *testing.T, cal *Calendar, name, rule string) *Event {
		t.Helper()
		typ := RecurrenceByRule
		e := &Event{ID: testUUID(t), CalendarID: cal.ID, Name: name, Year: 5, Month: 1, Day: 2, Visibility: "everyone", AllDay: true,
			IsRecurring: true, RecurrenceType: &typ}
		parsed, err := ParseRecurrenceRule([]byte(rule))
		if err != nil {
			t.Fatalf("ParseRecurrenceRule: %v", err)
		}
		e.RecurrenceRule = parsed
		if err := events.CreateEvent(ctx, e); err != nil {
			t.Fatalf("CreateEvent: %v", err)
		}
		return e
	}
	storedRule := func(t *testing.T, id string) string {
		t.Helper()
		e, err := events.GetEvent(ctx, id)
		if err != nil {
			t.Fatalf("GetEvent: %v", err)
		}
		b, _ := json.Marshal(e.RecurrenceRule)
		return string(b)
	}
	overrideRows := func(t *testing.T, calID string) string {
		t.Helper()
		rows, err := db.Query(`SELECT o.event_id, o.occurrence_month, o.occurrence_day, o.action, COALESCE(o.new_month, 0)
			FROM calendar_event_overrides o JOIN calendar_events e ON e.id = o.event_id
			WHERE e.calendar_id = ? ORDER BY o.occurrence_month, o.occurrence_day`, calID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var id, action string
			var m, d, nm int
			if err := rows.Scan(&id, &m, &d, &action, &nm); err != nil {
				t.Fatal(err)
			}
			out = append(out, fmt.Sprintf("%d/%d %s->%d", m, d, action, nm))
		}
		return strings.Join(out, ", ")
	}

	t.Run("moon reveals, moon marks and kept rolls follow their month", func(t *testing.T) {
		cal, moonID, _ := setup(t)
		mustExec(t, db, `UPDATE calendar_moons SET phase_mode = 'manual' WHERE id = ?`, moonID)
		bell := ruleEvent(t, cal, "bell", `{"match":[{"kind":"month","month":1}]}`)
		mustExec(t, db, `INSERT INTO calendar_moon_reveals (calendar_id, moon_id, kind, start_year, start_month, start_day, end_year, end_month, end_day) VALUES
			(?, ?, 'days', 5, 1, 3, 5, 1, 4), (?, ?, 'days', 5, 3, 6, NULL, NULL, NULL), (?, ?, 'days', 5, 2, 9, 5, 2, 9)`,
			cal.ID, moonID, cal.ID, moonID, cal.ID, moonID)
		mustExec(t, db, `INSERT INTO calendar_moon_marks (moon_id, year, month, day, state) VALUES (?, 5, 1, 3, 'full'), (?, 5, 3, 3, 'new'), (?, 5, 2, 3, 'gone')`, moonID, moonID, moonID)
		mustExec(t, db, `INSERT INTO calendar_event_roll_nights (event_id, year, month, day, entry) VALUES (?, 5, 1, 8, 'one'), (?, 5, 3, 8, 'three')`, bell.ID, bell.ID)

		// Gamma first, Alpha second, Beta gone: its reveal must not land on
		// Alpha, which now holds its place.
		p := realSave(t, cal, editOf(t, cal, "Gamma", "Alpha"))
		notes := strings.Join(p.OtherNotes, " ")
		for _, want := range []string{"2 times when players are shown Luna will follow", "1 time when players are shown Luna will be deleted"} {
			if !strings.Contains(notes, want) {
				t.Errorf("notes %q lack %q", notes, want)
			}
		}
		read := func(query string, id any) string {
			t.Helper()
			var got string
			if err := db.QueryRow(query, id).Scan(&got); err != nil {
				t.Fatal(err)
			}
			return got
		}
		for _, c := range []struct {
			name, query string
			id          any
			want        string
		}{
			{"reveals", `SELECT GROUP_CONCAT(CONCAT_WS('-', start_month, start_day, end_month) ORDER BY start_month) FROM calendar_moon_reveals WHERE moon_id = ?`, moonID, "1-6,2-3-2"},
			{"marks", `SELECT GROUP_CONCAT(CONCAT_WS('-', month, state) ORDER BY month) FROM calendar_moon_marks WHERE moon_id = ?`, moonID, "1-new,2-full"},
			{"rolls", `SELECT GROUP_CONCAT(CONCAT_WS('-', month, entry) ORDER BY month) FROM calendar_event_roll_nights WHERE event_id = ?`, bell.ID, "1-three,2-one"},
		} {
			if got := read(c.query, c.id); got != c.want {
				t.Errorf("%s = %s, want %s", c.name, got, c.want)
			}
		}
	})

	t.Run("festivals follow their month, and stay put when it is removed", func(t *testing.T) {
		cal, _, _ := setup(t)
		mustExec(t, db, `INSERT INTO calendar_festivals (calendar_id, name, month, day, after_month, sort_order) VALUES
			(?, 'Alphafest', 1, 5, NULL, 0), (?, 'Betafest', 2, 6, NULL, 1), (?, 'Gammafest', 3, 7, NULL, 2),
			(?, 'After Alpha', NULL, NULL, 1, 3), (?, 'After Beta', NULL, NULL, 2, 4), (?, 'Before the year', NULL, NULL, 0, 5)`,
			cal.ID, cal.ID, cal.ID, cal.ID, cal.ID, cal.ID)
		read := func() string {
			t.Helper()
			var got string
			if err := db.QueryRow(`SELECT GROUP_CONCAT(CONCAT_WS(' ', name, COALESCE(month, '-'), COALESCE(day, '-'), COALESCE(after_month, '-')) ORDER BY sort_order SEPARATOR ', ')
				FROM calendar_festivals WHERE calendar_id = ?`, cal.ID).Scan(&got); err != nil {
				t.Fatal(err)
			}
			return got
		}
		state, err := loadStructureState(ctx, db, cal.ID, false)
		if err != nil {
			t.Fatal(err)
		}
		hash := func() string { return structureFingerprint(state.Calendar, nil, nil, nil, nil) }
		before := hash()
		state.Calendar.Festivals[0].Month = nil
		if hash() == before {
			t.Error("a festival changed after the preview goes unnoticed")
		}
		p := realSave(t, cal, editOf(t, cal, "Gamma", "Alpha"))
		if got, want := read(), "Alphafest 2 5 -, Betafest 2 6 -, Gammafest 1 7 -, After Alpha - - 2, After Beta - - 2, Before the year - - 0"; got != want {
			t.Errorf("festivals = %s\nwant %s", got, want)
		}
		notes := strings.Join(p.OtherNotes, " ")
		for _, want := range []string{"3 festivals will follow their month", "2 festivals are in a removed month"} {
			if !strings.Contains(notes, want) {
				t.Errorf("notes %q lack %q", notes, want)
			}
		}
	})

	t.Run("a swapped pair of months carries a month rule and its overrides", func(t *testing.T) {
		cal, _, _ := setup(t)
		withMonth := ruleEvent(t, cal, "harvest", `{"match":[{"kind":"month","month":1},{"kind":"weekday","weekday":0}]}`)
		withList := ruleEvent(t, cal, "list", `{"match":[{"kind":"months","months":[1,2]}]}`)
		// Alpha 2 is skipped; Gamma 4 moves to Alpha 9.
		mustExec(t, db, `INSERT INTO calendar_event_overrides (event_id, occurrence_year, occurrence_month, occurrence_day, action, new_year, new_month, new_day) VALUES
			(?, 5, 1, 2, 'skip', NULL, NULL, NULL), (?, 5, 3, 4, 'move', 5, 1, 9)`, withMonth.ID, withMonth.ID)

		p := realSave(t, cal, editOf(t, cal, "Gamma", "Beta", "Alpha"))
		if p.RulesUpdated != 2 || p.OverridesMoved != 2 {
			t.Errorf("preview = %d rules updated, %d overrides moved; want 2 and 2", p.RulesUpdated, p.OverridesMoved)
		}
		if got, want := storedRule(t, withMonth.ID), `{"match":[{"kind":"month","month":3},{"kind":"weekday","weekday":0}]}`; got != want {
			t.Errorf("month rule = %s, want %s", got, want)
		}
		if got, want := storedRule(t, withList.ID), `{"match":[{"kind":"months","months":[3,2]}]}`; got != want {
			t.Errorf("months rule = %s, want %s", got, want)
		}
		if got, want := overrideRows(t, cal.ID), "1/4 move->3, 3/2 skip->0"; got != want {
			t.Errorf("overrides = %q, want %q (keys swapped, the move's target follows Alpha)", got, want)
		}
	})

	t.Run("a removed month leaves its rule and overrides as they are", func(t *testing.T) {
		cal, _, _ := setup(t)
		inBeta := ruleEvent(t, cal, "in beta", `{"match":[{"kind":"month","month":2}]}`)
		inGamma := ruleEvent(t, cal, "in gamma", `{"match":[{"kind":"month","month":3}]}`)
		// Beta 9 is skipped (Beta goes); Gamma 5 is skipped and follows Gamma.
		mustExec(t, db, `INSERT INTO calendar_event_overrides (event_id, occurrence_year, occurrence_month, occurrence_day, action) VALUES
			(?, 5, 2, 9, 'skip'), (?, 5, 3, 5, 'skip')`, inBeta.ID, inGamma.ID)

		p := realSave(t, cal, editOf(t, cal, "Alpha", "Gamma"))
		if p.RulesRemovedMonth != 1 || p.OverridesRemoved != 1 || p.OverridesMoved != 1 {
			t.Errorf("preview = %d rules naming a removed month, %d overrides removed, %d moved; want 1, 1, 1",
				p.RulesRemovedMonth, p.OverridesRemoved, p.OverridesMoved)
		}
		if got, want := storedRule(t, inBeta.ID), `{"match":[{"kind":"month","month":2}]}`; got != want {
			t.Errorf("removed month's rule = %s, want it left as %s", got, want)
		}
		if got, want := storedRule(t, inGamma.ID), `{"match":[{"kind":"month","month":2}]}`; got != want {
			t.Errorf("Gamma's rule = %s, want %s", got, want)
		}
		if got, want := overrideRows(t, cal.ID), "2/5 skip->0, 2/9 skip->0"; got != want {
			t.Errorf("overrides = %q, want %q", got, want)
		}
	})

	t.Run("a moved override takes the date of one left in a removed month", func(t *testing.T) {
		cal, _, _ := setup(t)
		e := ruleEvent(t, cal, "weekly", `{"match":[{"kind":"weekday","weekday":0}]}`)
		mustExec(t, db, `INSERT INTO calendar_event_overrides (event_id, occurrence_year, occurrence_month, occurrence_day, action) VALUES
			(?, 5, 2, 5, 'skip'), (?, 5, 3, 5, 'skip')`, e.ID, e.ID)
		p := realSave(t, cal, editOf(t, cal, "Alpha", "Gamma"))
		if p.OverridesReplaced != 1 {
			t.Errorf("replaced = %d, want 1", p.OverridesReplaced)
		}
		if got, want := overrideRows(t, cal.ID), "2/5 skip->0"; got != want {
			t.Errorf("overrides = %q, want %q", got, want)
		}
	})

	t.Run("a removed moon is named and its rule is kept untouched", func(t *testing.T) {
		cal, _, _ := setup(t)
		moons, _ := repo.GetMoons(ctx, cal.ID)
		rule := fmt.Sprintf(`{"match":[{"kind":"moon_phase","moon_id":%d,"phase":"full"}]}`, moons[0].ID)
		e := ruleEvent(t, cal, "full moon", rule)
		edit := editOf(t, cal, "Alpha", "Beta", "Gamma")
		edit.Moons = nil
		p := realSave(t, cal, edit)
		if p.RulesRemovedRef != 1 || !strings.Contains(strings.Join(p.OtherNotes, "\n"), `"full moon" repeats by the moon Luna you're removing`) {
			t.Errorf("preview = %d rules on a removed moon, notes %q", p.RulesRemovedRef, p.OtherNotes)
		}
		if got := storedRule(t, e.ID); got != rule {
			t.Errorf("rule = %s, want it kept as %s", got, rule)
		}
	})

	t.Run("a plan error writes nothing", func(t *testing.T) {
		cal, _, _ := setup(t)
		sentinel := errors.New("stale")
		err := repo.ApplyStructure(ctx, cal.ID, func(*StructureState) (*StructureWrite, error) { return nil, sentinel })
		if !errors.Is(err, sentinel) {
			t.Fatalf("err = %v, want the plan's own error", err)
		}
		months, _ := repo.GetMonths(ctx, cal.ID)
		if len(months) != 3 {
			t.Errorf("months = %d, want 3", len(months))
		}
	})

	t.Run("a second save waits for the first and plans from its result", func(t *testing.T) {
		cal, moonID, seasonID := setup(t)
		w := StructureWrite{
			Months:       []MonthInput{{Name: "Alpha", Days: 30}, {Name: "Beta", Days: 30}, {Name: "Gamma", Days: 30}},
			Weekdays:     []WeekdayInput{{Name: "One"}},
			Moons:        []MoonInput{{ID: &moonID, Name: "Luna", CycleDays: 28}},
			Seasons:      []Season{{ID: seasonID, Name: "Warm", StartMonth: 1, StartDay: 1, EndMonth: 2, EndDay: 30}},
			CurrentMonth: 3, CurrentDay: 20,
		}
		inside := make(chan struct{})
		release := make(chan struct{})
		firstDone := make(chan error, 1)
		go func() {
			firstDone <- repo.ApplyStructure(ctx, cal.ID, func(*StructureState) (*StructureWrite, error) {
				close(inside)
				<-release
				return &w, nil
			})
		}()
		<-inside

		var secondSaw atomic.Int64
		secondDone := make(chan error, 1)
		go func() {
			secondDone <- repo.ApplyStructure(ctx, cal.ID, func(st *StructureState) (*StructureWrite, error) {
				secondSaw.Store(int64(st.Calendar.CurrentDay))
				return nil, errors.New("stop")
			})
		}()
		time.Sleep(300 * time.Millisecond)
		if secondSaw.Load() != 0 {
			t.Fatal("the second save planned while the first still held the calendar")
		}
		close(release)
		if err := <-firstDone; err != nil {
			t.Fatalf("first save: %v", err)
		}
		<-secondDone
		if secondSaw.Load() != 20 {
			t.Errorf("the second save planned from current day %d, want the first save's 20", secondSaw.Load())
		}
	})
}
