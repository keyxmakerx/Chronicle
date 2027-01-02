// wizard_hidden_moon_test.go covers the Generate step's optional hidden moon:
// the plan the browser posts beside the calendar is read and checked as
// untrusted input (before Review, and again at Create), and a valid one ends
// as reveals on the saved calendar's moon, written through the moon reveal
// service after the moons and events have ids. The generator that makes the
// plan is covered by test/js/chronicle_gen.test.mjs.
package calendar

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	emw "github.com/labstack/echo/v5/middleware"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// hiddenMoonCalendar is a generated-calendar payload the way the browser
// posts it with the option on: a visible and a hidden moon, and one yearly
// Directors-only event named for the hidden moon. Three 30-day months, so
// day 31 does not exist.
func hiddenMoonCalendar(t *testing.T, hiddenName string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"format": "chronicle-calendar-v1", "version": 2,
		"events": []map[string]any{{
			"name": hiddenName + " rises", "year": 100, "month": 2, "day": 12, "is_recurring": true,
			"recurrence_type": "yearly", "recurrence_interval": 1, "visibility": "dm_only", "all_day": true,
		}},
		"calendar": map[string]any{
			"name": "Hidden Moon Test", "mode": "fantasy", "current_year": 100, "current_month": 1, "current_day": 1,
			"hours_per_day": 24, "minutes_per_hour": 60, "seconds_per_minute": 60,
			"leap_year_every": 0, "leap_year_offset": 0, "tracks_real_time": false,
			"months": []map[string]any{
				{"name": "One", "days": 30, "sort_order": 0}, {"name": "Two", "days": 30, "sort_order": 1}, {"name": "Three", "days": 30, "sort_order": 2},
			},
			"weekdays": []map[string]any{{"name": "A", "sort_order": 0}, {"name": "B", "sort_order": 1}},
			"moons": []map[string]any{
				{"name": "Vantre", "cycle_days": 29.5, "phase_offset": 3, "color": "#dddddd"},
				{"name": hiddenName, "cycle_days": 41, "phase_offset": 7, "color": "#8899cc", "hidden_from_players": true},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func planJSON(t *testing.T, p ImportMoonReveals) string {
	t.Helper()
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func goodPlan() ImportMoonReveals {
	return ImportMoonReveals{
		Moon: "Umbra",
		Days: []ImportRevealDays{
			{Start: DayDate{Year: 100, Month: 1, Day: 5}, End: DayDate{Year: 100, Month: 1, Day: 6}},
			{Start: DayDate{Year: 100, Month: 3, Day: 29}, End: DayDate{Year: 100, Month: 3, Day: 30}},
		},
		Event: "Umbra rises",
	}
}

func TestParseHiddenMoonPlan(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    int
		wantErr bool
	}{
		{"blank is no plan", "", 0, false},
		{"a plan", planJSON(t, goodPlan()), 1, false},
		{"not JSON", "{nope", 0, true},
		{"an unknown key", `{"moon":"Umbra","days":[],"event":"x","extra":1}`, 0, true},
		{"a list of plans is not one plan", `[{"moon":"Umbra"}]`, 0, true},
		{"over the size cap", `{"moon":"` + strings.Repeat("a", maxHiddenMoonPlanSize) + `"}`, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseHiddenMoonPlan(tt.raw)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if len(got) != tt.want {
				t.Errorf("got %d plans, want %d", len(got), tt.want)
			}
		})
	}
}

func TestValidateMoonRevealPlans(t *testing.T) {
	svc := NewCalendarService(&fakeCalendarRepo{}, &fakeEventRepo{}, &fakeEventKindRepo{}, &fakeWeatherRepo{})
	preview := func(name string) *ImportResult {
		ir, err := svc.PreviewImport(context.Background(), []byte(hiddenMoonCalendar(t, name)))
		if err != nil {
			t.Fatalf("preview: %v", err)
		}
		return ir
	}
	manyDays := func(n int) []ImportRevealDays {
		out := make([]ImportRevealDays, n)
		for i := range out {
			out[i] = ImportRevealDays{Start: DayDate{Year: 100, Month: 1, Day: 1}, End: DayDate{Year: 100, Month: 1, Day: 1}}
		}
		return out
	}
	tests := []struct {
		name    string
		edit    func(p *ImportMoonReveals, ir *ImportResult)
		wantErr string
	}{
		{"a good plan", func(*ImportMoonReveals, *ImportResult) {}, ""},
		{"days only", func(p *ImportMoonReveals, _ *ImportResult) { p.Event = "" }, ""},
		{"event only", func(p *ImportMoonReveals, _ *ImportResult) { p.Days = nil }, ""},
		{"no days and no event", func(p *ImportMoonReveals, _ *ImportResult) { p.Days, p.Event = nil, "" }, "no days"},
		{"a moon the calendar lacks", func(p *ImportMoonReveals, _ *ImportResult) { p.Moon = "Nowhere" }, "not one hidden moon"},
		{"a moon that is not hidden", func(p *ImportMoonReveals, _ *ImportResult) { p.Moon = "Vantre" }, "not one hidden moon"},
		{"two moons of that name", func(_ *ImportMoonReveals, ir *ImportResult) {
			ir.Moons = append(ir.Moons, MoonInput{Name: "Umbra", CycleDays: 9, HiddenFromPlayers: true})
		}, "not one hidden moon"},
		{"a day the month lacks", func(p *ImportMoonReveals, _ *ImportResult) { p.Days[0].End.Day = 31 }, "range 1"},
		{"a month the calendar lacks", func(p *ImportMoonReveals, _ *ImportResult) { p.Days[1].Start.Month = 4 }, "range 2"},
		{"a range that ends first", func(p *ImportMoonReveals, _ *ImportResult) {
			p.Days[0].Start, p.Days[0].End = p.Days[0].End, p.Days[0].Start
		}, "cannot end before"},
		{"too many ranges", func(p *ImportMoonReveals, _ *ImportResult) { p.Days = manyDays(maxPlanRevealDays + 1) }, "at most"},
		{"an event the calendar lacks", func(p *ImportMoonReveals, _ *ImportResult) { p.Event = "Umbra sets" }, "not one event"},
		{"an event twice", func(_ *ImportMoonReveals, ir *ImportResult) { ir.Events = append(ir.Events, ir.Events[0]) }, "not one event"},
		{"an event on a day the calendar lacks", func(_ *ImportMoonReveals, ir *ImportResult) { ir.Events[0].Day = 45 }, "doesn't have"},
		{"the same moon planned twice", func(p *ImportMoonReveals, ir *ImportResult) { ir.MoonReveals = append(ir.MoonReveals, *p) }, "twice"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ir := preview("Umbra")
			p := goodPlan()
			ir.MoonReveals = []ImportMoonReveals{p}
			tt.edit(&p, ir)
			ir.MoonReveals[0] = p
			if tt.name == "the same moon planned twice" {
				ir.MoonReveals = []ImportMoonReveals{p, p}
			}
			err := validateMoonRevealPlans(ir)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want it to mention %q", err, tt.wantErr)
			}
		})
	}
}

// memReveals is a reveal store over any moon, optionally refusing writes.
type memReveals struct {
	next    int
	failing bool
	got     map[int][]MoonReveal
}

func (m *memReveals) RevealsFor(context.Context, string) (map[int][]MoonReveal, error) {
	return m.got, nil
}
func (m *memReveals) AddReveal(_ context.Context, _ string, moonID int, r MoonReveal) (int, bool, error) {
	if m.failing {
		return 0, false, errors.New("store down")
	}
	if m.got == nil {
		m.got = map[int][]MoonReveal{}
	}
	m.next++
	r.ID = m.next
	m.got[moonID] = append(m.got[moonID], r)
	return r.ID, true, nil
}
func (m *memReveals) DeleteReveal(context.Context, string, int, int) (bool, error) { return false, nil }

// wizardHiddenMoonRig is the real service over in-memory stores that keep
// what the wizard writes: the moons with ids, the events with ids, the
// reveals. created counts calendars made, so a refusal can show none were.
type wizardHiddenMoonRig struct {
	created int
	cal     *Calendar
	moons   []Moon
	months  []Month
	events  []Event
	reveals *memReveals
	weather *fakeWeatherRepo
}

func newWizardHiddenMoonRig(t *testing.T, failing bool) (*wizardHiddenMoonRig, *echo.Echo) {
	t.Helper()
	rig := &wizardHiddenMoonRig{reveals: &memReveals{failing: failing}, weather: &fakeWeatherRepo{}}
	calRepo := &fakeCalendarRepo{
		createFn: func(_ context.Context, cal *Calendar) error {
			rig.created++
			cal.ID = "cal-new"
			cal.CampaignID = "camp-gen"
			rig.cal = cal
			return nil
		},
		applyImportFn: func(_ context.Context, _ *Calendar, ir *ImportResult) error {
			for i, m := range ir.Months {
				rig.months = append(rig.months, Month{ID: 1 + i, Name: m.Name, Days: m.Days, SortOrder: m.SortOrder})
			}
			for i, m := range ir.Moons {
				rig.moons = append(rig.moons, Moon{ID: 40 + i, Name: m.Name, CycleDays: m.CycleDays, HiddenFromPlayers: m.HiddenFromPlayers})
			}
			return nil
		},
		getByIDFn: func(_ context.Context, id string) (*Calendar, error) {
			if rig.cal == nil || id != rig.cal.ID {
				return nil, apperror.NewNotFound("calendar not found")
			}
			cp := *rig.cal
			return &cp, nil
		},
		getMonthsFn: func(context.Context, string) ([]Month, error) { return append([]Month(nil), rig.months...), nil },
		getMoonsFn:  func(context.Context, string) ([]Moon, error) { return append([]Moon(nil), rig.moons...), nil },
	}
	evRepo := &fakeEventRepo{
		createEventFn: func(_ context.Context, e *Event) error { rig.events = append(rig.events, *e); return nil },
		listAllFn:     func(context.Context, string) ([]Event, error) { return append([]Event(nil), rig.events...), nil },
		getEventsByIDsFn: func(_ context.Context, _ string, ids []string) ([]Event, error) {
			var out []Event
			for _, e := range rig.events {
				for _, id := range ids {
					if e.ID == id {
						out = append(out, e)
					}
				}
			}
			return out, nil
		},
	}
	svc := NewCalendarService(calRepo, evRepo, &fakeEventKindRepo{}, rig.weather)
	svc.(*calendarService).SetMoonRevealRepository(rig.reveals)
	e := echo.New()
	e.Use(emw.Recover())
	e.HTTPErrorHandler = func(c *echo.Context, err error) {
		if c.Response().(*echo.Response).Committed {
			return
		}
		if ae, ok := err.(*apperror.AppError); ok {
			_ = c.JSON(ae.Code, map[string]string{"error": ae.Type, "message": ae.Message})
			return
		}
		_ = c.NoContent(http.StatusInternalServerError)
	}
	roles := map[string]campaigns.Role{"u-owner": campaigns.RoleOwner}
	RegisterRoutes(e, NewHandler(svc), guardCampaignSvc{roles: roles}, guardAuthSvc{}, guardAddonSvc{enabled: true})
	return rig, e
}

// previewImportJSON runs the Generate preview and returns the Review step's
// round-tripped import_json, or the response when it did not get there.
func previewImportJSON(t *testing.T, e *echo.Echo, generated, plan string) (string, string) {
	t.Helper()
	form := url.Values{}
	form.Set("generated_json", generated)
	form.Set("hidden_moon_json", plan)
	rec := doHTMXFormRequest(e, "/campaigns/camp-gen/calendars/wizard/generate/preview", "u-owner", form)
	if rec.Code != http.StatusOK {
		t.Fatalf("preview: got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	const marker = `name="import_json" value="`
	start := strings.Index(body, marker)
	if start < 0 {
		return "", body
	}
	start += len(marker)
	end := strings.Index(body[start:], `"`)
	return unescapeHTMLAttrForTest(body[start : start+end]), body
}

func createFromImport(t *testing.T, e *echo.Echo, importJSON string) (int, string) {
	t.Helper()
	form := url.Values{}
	form.Set("source", "generate")
	form.Set("import_json", importJSON)
	form.Set("name", "Generated Calendar")
	form.Set("current_year", "100")
	form.Set("current_month", "1")
	form.Set("current_day", "1")
	rec := doHTMXFormRequest(e, "/campaigns/camp-gen/calendars/wizard/create", "u-owner", form)
	return rec.Code, rec.Header().Get("HX-Redirect")
}

func TestWizardGenerate_HiddenMoonEndsAsRevealsOnTheSavedMoon(t *testing.T) {
	rig, e := newWizardHiddenMoonRig(t, false)
	importJSON, body := previewImportJSON(t, e, hiddenMoonCalendar(t, "Umbra"), planJSON(t, goodPlan()))
	if importJSON == "" {
		t.Fatalf("a valid plan must reach the Review step, body:\n%s", body)
	}
	code, redirect := createFromImport(t, e, importJSON)
	if code != http.StatusNoContent || redirect == "" {
		t.Fatalf("expected a redirect, got %d", code)
	}
	if strings.Contains(redirect, "note=") {
		t.Errorf("a clean save must carry no note, got %q", redirect)
	}
	if rig.created != 1 {
		t.Fatalf("calendars created = %d, want 1", rig.created)
	}
	if len(rig.events) != 1 || rig.events[0].Visibility != "dm_only" || rig.events[0].RecurrenceType == nil || *rig.events[0].RecurrenceType != RecurrenceYearly {
		t.Fatalf("want one yearly Directors-only event, got %+v", rig.events)
	}
	got := rig.reveals.got[41]
	if len(got) != 3 {
		t.Fatalf("the hidden moon (id 41) should hold 2 day reveals and 1 event reveal, got %+v (all: %+v)", got, rig.reveals.got)
	}
	if len(rig.reveals.got[40]) != 0 {
		t.Errorf("the visible moon must get no reveals, got %+v", rig.reveals.got[40])
	}
	var events int
	for _, r := range got {
		if r.Kind == RevealEvent {
			events++
			if r.EventID == nil || *r.EventID != rig.events[0].ID {
				t.Errorf("event reveal points at %v, want the created event %q", r.EventID, rig.events[0].ID)
			}
		}
	}
	if events != 1 {
		t.Errorf("want one event reveal, got %d", events)
	}
}

func TestWizardGenerate_BadPlansWriteNothing(t *testing.T) {
	bad := goodPlan()
	bad.Days[0].End.Day = 31
	tests := []struct {
		name string
		plan string
	}{
		{"a day the calendar lacks", planJSON(t, bad)},
		{"unreadable plan", "{nope"},
		{"a moon that is not hidden", planJSON(t, ImportMoonReveals{Moon: "Vantre", Event: "Umbra rises"})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rig, e := newWizardHiddenMoonRig(t, false)
			importJSON, body := previewImportJSON(t, e, hiddenMoonCalendar(t, "Umbra"), tt.plan)
			if importJSON != "" {
				t.Fatalf("a bad plan must not reach Review, body:\n%s", body)
			}
			if !strings.Contains(body, "Generate a calendar") || !strings.Contains(body, "calv5-err") {
				t.Errorf("expected the Generate step back with an error, body:\n%s", body)
			}
			if rig.created != 0 || len(rig.reveals.got) != 0 {
				t.Errorf("nothing may be written: created=%d reveals=%v", rig.created, rig.reveals.got)
			}
		})
	}
}

// A tampered Review field is judged again at Create, before anything is made.
func TestWizardCreate_Generate_TamperedPlanIsRefusedBeforeAnythingIsWritten(t *testing.T) {
	rig, e := newWizardHiddenMoonRig(t, false)
	importJSON, _ := previewImportJSON(t, e, hiddenMoonCalendar(t, "Umbra"), planJSON(t, goodPlan()))
	var m map[string]any
	if err := json.Unmarshal([]byte(importJSON), &m); err != nil {
		t.Fatal(err)
	}
	m["moon_reveals"] = []map[string]any{{"moon": "Umbra", "days": []map[string]any{{
		"start": map[string]int{"year": 100, "month": 9, "day": 1}, "end": map[string]int{"year": 100, "month": 9, "day": 2}}}}}
	forged, _ := json.Marshal(m)
	code, _ := createFromImport(t, e, string(forged))
	if code != http.StatusBadRequest {
		t.Fatalf("got %d, want 400", code)
	}
	if rig.created != 0 {
		t.Errorf("calendars created = %d, want 0", rig.created)
	}
}

// Reveals the store refuses never undo a complete calendar; the owner is told.
func TestWizardCreate_Generate_RevealFailureKeepsTheCalendarAndSaysSo(t *testing.T) {
	rig, e := newWizardHiddenMoonRig(t, true)
	importJSON, _ := previewImportJSON(t, e, hiddenMoonCalendar(t, "Umbra"), planJSON(t, goodPlan()))
	code, redirect := createFromImport(t, e, importJSON)
	if code != http.StatusNoContent {
		t.Fatalf("got %d, want a redirect", code)
	}
	if rig.created != 1 {
		t.Errorf("the calendar must still be saved, created=%d", rig.created)
	}
	if !strings.Contains(redirect, "note=reveals") {
		t.Errorf("redirect %q must carry note=reveals", redirect)
	}
}

// A plan on any source but Generate is dropped, not applied.
func TestWizardCreate_OtherSourcesIgnoreReveals(t *testing.T) {
	rig, e := newWizardHiddenMoonRig(t, false)
	importJSON, _ := previewImportJSON(t, e, hiddenMoonCalendar(t, "Umbra"), planJSON(t, goodPlan()))
	form := url.Values{}
	form.Set("source", "import")
	form.Set("import_json", importJSON)
	form.Set("name", "Imported")
	form.Set("current_year", "100")
	form.Set("current_month", "1")
	form.Set("current_day", "1")
	rec := doHTMXFormRequest(e, "/campaigns/camp-gen/calendars/wizard/create", "u-owner", form)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if len(rig.reveals.got) != 0 {
		t.Errorf("an import must not gain reveals, got %v", rig.reveals.got)
	}
}
