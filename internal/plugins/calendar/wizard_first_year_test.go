// wizard_first_year_test.go covers the Generate step's first year: the
// weather the browser posts is untrusted and checked before Review and again
// at Create, then written to the saved calendar, and only the Generate step's
// events keep who may see them. What the year holds is covered by
// test/js/calendar_first_year.test.mjs.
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
)

const goodFirstYear = `{"climate":"temperate","days":[{"year":100,"month":1,"day":1,"preset_id":"rain","preset_label":"Rain"},{"year":100,"month":1,"day":2,"preset_id":"clear","preset_label":"Clear"}]}`

func TestParseAndValidateFirstYear(t *testing.T) {
	day := `{"year":100,"month":1,"day":1,"preset_id":"rain","preset_label":"Rain"}`
	tests := []struct{ name, raw, wantErr string }{
		{"blank is none", "", ""},
		{"a good year", goodFirstYear, ""},
		{"not JSON", "{", "couldn't be read"},
		{"a field it does not have", `{"climate":"temperate","days":[],"owner":1}`, "couldn't be read"},
		{"too large", `{"climate":"` + strings.Repeat("x", maxFirstYearSize) + `"}`, "too large"},
		{"a month the calendar lacks", `{"climate":"temperate","days":[{"year":100,"month":9,"day":1,"preset_id":"rain","preset_label":"Rain"}]}`, "month"},
		{"a day the month lacks", `{"climate":"temperate","days":[{"year":100,"month":1,"day":31,"preset_id":"rain","preset_label":"Rain"}]}`, "day"},
		{"a climate that is not one", `{"climate":"Not A Climate!","days":[` + day + `]}`, "climate"},
		{"too many days", `{"climate":"temperate","days":[` + strings.Repeat(day+",", maxDayWeatherBatch) + day + `]}`, "at most"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ir, err := parseGeneratedCalendarJSON(context.Background(), NewCalendarService(&fakeCalendarRepo{}, &fakeEventRepo{}, &fakeEventKindRepo{}, &fakeWeatherRepo{}), hiddenMoonCalendar(t, "Umbra"))
			if err != nil {
				t.Fatal(err)
			}
			if ir.FirstYear, err = parseFirstYear(tt.raw); err == nil {
				err = validateFirstYear(ir)
			}
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), tt.wantErr) {
				t.Fatalf("err = %v, want it to mention %q", err, tt.wantErr)
			}
		})
	}
}

// firstYearCalendar is hiddenMoonCalendar with the moons' places as refs and
// a rule event for the second moon that everyone may see.
func firstYearCalendar(t *testing.T) string {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(hiddenMoonCalendar(t, "Umbra")), &doc); err != nil {
		t.Fatal(err)
	}
	moons := doc["calendar"].(map[string]any)["moons"].([]any)
	for i := range moons {
		moons[i].(map[string]any)["ref"] = i + 1
	}
	delete(moons[1].(map[string]any), "hidden_from_players")
	doc["events"] = append(doc["events"].([]any), map[string]any{
		"name": "The Blood Umbra", "year": 100, "month": 1, "day": 1, "all_day": true, "is_recurring": true,
		"recurrence_type": "rule", "visibility": "everyone", "announced": "ahead", "payload": `{"type":"blood","moons":[2]}`,
		"recurrence_rule": map[string]any{"match": []map[string]any{{"kind": "moon_phase", "moon_id": 2, "phase": "full"}}, "every": 3},
	})
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func previewFirstYear(t *testing.T, e *echo.Echo, weather string) string {
	t.Helper()
	form := url.Values{}
	form.Set("generated_json", firstYearCalendar(t))
	form.Set("first_year_json", weather)
	rec := doHTMXFormRequest(e, "/campaigns/camp-gen/calendars/wizard/generate/preview", "u-owner", form)
	_, rest, ok := strings.Cut(rec.Body.String(), `name="import_json" value="`)
	if !ok {
		t.Fatalf("no Review step: %d %s", rec.Code, rec.Body.String())
	}
	raw, _, _ := strings.Cut(rest, `"`)
	return unescapeHTMLAttrForTest(raw)
}

func TestWizardGenerate_FirstYearIsSaved(t *testing.T) {
	rig, e := newWizardHiddenMoonRig(t, false)
	var days []DayWeatherInput
	climate := ""
	rig.weather.setDaysFn = func(_ context.Context, _ string, d []DayWeatherInput) error { days = d; return nil }
	rig.weather.setSettingsFn = func(_ context.Context, _ string, s WeatherSettings) error { climate = s.Climate; return nil }

	code, redirect := createFromImport(t, e, previewFirstYear(t, e, goodFirstYear))
	if code != http.StatusNoContent || strings.Contains(redirect, "note=") {
		t.Fatalf("got %d %q", code, redirect)
	}
	if climate != "temperate" || len(days) != 2 || days[0].Source != WeatherSourceGenerated {
		t.Errorf("weather not saved as generated: climate %q, days %+v", climate, days)
	}
	for _, ev := range rig.events {
		switch ev.Name {
		case "The Blood Umbra":
			if ev.Visibility != "everyone" || ev.Payload == nil || !strings.Contains(*ev.Payload, "41") {
				t.Errorf("the moon's nights must be everyone's and name the saved moon: %q %v", ev.Visibility, ev.Payload)
			}
		case "Umbra rises":
			if ev.Visibility != "dm_only" {
				t.Errorf("a Director-only event became %q", ev.Visibility)
			}
		}
	}
}

func TestWizardGenerate_WeatherFailureKeepsTheCalendarAndSaysSo(t *testing.T) {
	rig, e := newWizardHiddenMoonRig(t, false)
	rig.weather.setDaysFn = func(context.Context, string, []DayWeatherInput) error { return errors.New("store down") }
	code, redirect := createFromImport(t, e, previewFirstYear(t, e, goodFirstYear))
	if code != http.StatusNoContent || rig.created != 1 || !strings.Contains(redirect, "note=weather") {
		t.Errorf("got %d %q, created %d", code, redirect, rig.created)
	}
}

// The same JSON sent as an uploaded file gains no weather, and its events
// are the Director's until they say otherwise.
func TestWizardCreate_OtherSourcesIgnoreTheFirstYear(t *testing.T) {
	rig, e := newWizardHiddenMoonRig(t, false)
	rig.weather.setDaysFn = func(context.Context, string, []DayWeatherInput) error {
		t.Error("an import must not gain weather")
		return nil
	}
	form := url.Values{}
	for k, v := range map[string]string{"source": "import", "import_json": previewFirstYear(t, e, goodFirstYear), "name": "Imported", "current_year": "100", "current_month": "1", "current_day": "1"} {
		form.Set(k, v)
	}
	if rec := doHTMXFormRequest(e, "/campaigns/camp-gen/calendars/wizard/create", "u-owner", form); rec.Code != http.StatusNoContent {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	for _, ev := range rig.events {
		if ev.Visibility != "dm_only" {
			t.Errorf("%s was imported as %q", ev.Name, ev.Visibility)
		}
	}
}
