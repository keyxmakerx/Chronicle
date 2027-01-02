// export_import_links_integration_test.go round-trips what a campaign says
// about its own pages, by id, through the real export and import handlers:
// links in the text of pages and recaps, link fields and the category they
// name, homebrew rules, local words and the pages linked to a game night.
//
// Skipped under -short. Run with `make test-int-local`.
package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"reflect"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/fieldrules"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
)

// nightsHarness is the round-trip harness with the calendar, game nights and
// homebrew rules wired in as well.
type nightsHarness struct {
	*roundTripHarness
	calendars calendar.CalendarService
	nights    sessions.SessionService
	rules     fieldrules.Service
}

func newNightsHarness(t *testing.T) *nightsHarness {
	t.Helper()
	h := newRoundTripHarness(t)
	var schemas []database.PluginSchema
	for _, p := range []struct {
		slug string
		fs   fs.FS
	}{
		{calendar.PluginSlug, calendar.MigrationsFS},
		{sessions.PluginSlug, sessions.MigrationsFS},
		{fieldrules.PluginSlug, fieldrules.MigrationsFS},
	} {
		sub, err := fs.Sub(p.fs, database.PluginMigrationsSubdir)
		if err != nil {
			t.Fatalf("%s sub-FS: %v", p.slug, err)
		}
		schemas = append(schemas, database.PluginSchema{Slug: p.slug, MigrationsFS: sub})
	}
	for _, res := range database.RunPluginMigrations(h.db, schemas) {
		if !res.Healthy {
			t.Fatalf("%s plugin migrations did not apply: %v", res.Slug, res.Error)
		}
	}
	calSvc := calendar.NewCalendarService(calendar.NewCalendarRepository(h.db), calendar.NewEventRepository(h.db),
		calendar.NewEventKindRepository(h.db), calendar.NewWeatherRepository(h.db))
	eras := calendar.NewEraVersionService(calendar.NewEraVersionRepository(h.db), calSvc)
	nights := sessions.NewSessionService(sessions.NewSessionRepository(h.db), &entityCampaignCheckerAdapter{svc: h.entities}, nil)
	rules := fieldrules.NewService(fieldrules.NewRepository(h.db),
		&fieldRulesWorld{pages: h.entities, calendars: calSvc, eras: eras})
	h.entities.(interface{ SetFieldWords(entities.FieldWords) }).SetFieldWords(fieldWordsAdapter{svc: rules})

	h.exports.SetCalendarExporter(&calendarExportAdapter{svc: calSvc, versions: eras})
	h.exports.SetCalendarImporter(&calendarImportAdapter{svc: calSvc, versions: eras})
	h.exports.SetSessionExporter(&sessionExportAdapter{svc: nights})
	h.exports.SetSessionImporter(&sessionImportAdapter{svc: nights})
	h.exports.SetFieldRuleExporter(&fieldRuleExportAdapter{svc: rules})
	h.exports.SetFieldRuleImporter(&fieldRuleImportAdapter{svc: rules})
	return &nightsHarness{roundTripHarness: h, calendars: calSvc, nights: nights, rules: rules}
}

// pageID returns the id of a campaign's page by name.
func (h *roundTripHarness) pageID(campaignID, name string) string {
	h.t.Helper()
	var id string
	if err := h.db.QueryRow(`SELECT id FROM entities WHERE campaign_id = ? AND name = ?`, campaignID, name).Scan(&id); err != nil {
		h.t.Fatalf("find page %q: %v", name, err)
	}
	return id
}

func pageAddress(campaignID, pageID string) string {
	return "/campaigns/" + campaignID + "/entities/" + pageID
}

func mentionText(campaignID, pageID string) (doc, html string) {
	url := pageAddress(campaignID, pageID)
	return `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"mention","attrs":{"id":"` + pageID + `","name":"Town","url":"` + url + `"}}]}]}`,
		`<p><a data-mention-id="` + pageID + `" href="` + url + `">@Town</a></p>`
}

func TestCampaignCopy_LinksRulesAndNights(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	h := newNightsHarness(t)
	ctx := context.Background()
	must := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	owner := h.newUser("owner")
	dm := ruleOwner(owner)
	src, err := h.campaigns.Create(ctx, owner, campaigns.CreateCampaignInput{Name: "Links Source"})
	must("create campaign", err)
	must("turn on player characters", h.addons.EnableForCampaignBySlug(ctx, src.ID, entities.AddonPlayerCharacterClaiming, owner))

	// A homebrew rule, a category with a field that follows it and one that
	// links to another category, and pages that use them.
	rule, err := h.rules.SaveRule(ctx, src.ID, fieldrules.RuleInput{Name: "Rank", Follows: "level",
		Rows: []fieldrules.RuleRow{{Is: "3", Gives: "Captain"}}}, dm)
	must("save rule", err)
	loc, char := h.typeID(src.ID, "location"), h.typeID(src.ID, "character")
	charType, err := h.entities.GetEntityTypeByID(ctx, char)
	must("read category", err)
	fields := append(append([]entities.FieldDefinition{}, charType.Fields...),
		entities.FieldDefinition{Key: "home", Label: "Home", Type: entities.FieldTypeLink, LinkTo: loc, Section: "Basics"},
		entities.FieldDefinition{Key: "rank", Label: "Rank", Type: entities.FieldTypeRule, RuleID: rule.ID, Section: "Basics"})
	_, err = h.entities.UpdateEntityType(ctx, char, entities.UpdateEntityTypeInput{Fields: fields, NewPagesHidden: patch.Of(true)})
	must("add fields", err)

	hero, err := h.entities.Create(ctx, src.ID, owner, entities.CreateEntityInput{Name: "Hero", EntityTypeID: char})
	must("create hero", err)
	town, err := h.entities.Create(ctx, src.ID, owner, entities.CreateEntityInput{Name: "Town", EntityTypeID: loc})
	must("create town", err)
	must("page's own link field", h.entities.UpdateFieldOverrides(ctx, hero.ID, &entities.FieldOverrides{
		Added: []entities.FieldDefinition{{Key: "birthplace", Label: "Birthplace", Type: entities.FieldTypeLink, LinkTo: loc}}}))
	must("fill link fields", h.entities.UpdateFields(ctx, hero.ID, map[string]any{"home": town.ID, "birthplace": town.ID, "level": "3"}))
	doc, html := mentionText(src.ID, town.ID)
	must("write hero", h.entities.UpdateEntry(ctx, hero.ID, doc, html))
	must("other names", h.entities.SetAliases(ctx, hero.ID, []string{"The Bold"}))
	_, err = h.entities.SetPlayable(ctx, src.ID, hero.ID, true)
	must("mark playable", err)

	// A calendar with a rest day, an era and the owner's own weather.
	cal, err := h.calendars.CreateCalendar(ctx, src.ID, calendar.CreateCalendarInput{Name: "Reckoning", CurrentYear: 10, Visibility: "everyone"})
	must("create calendar", err)
	must("set months", h.calendars.SetMonths(ctx, cal.ID, src.ID, []calendar.MonthInput{{Name: "First", Days: 30}, {Name: "Second", Days: 30, SortOrder: 1}}))
	must("set weekdays", h.calendars.SetWeekdays(ctx, cal.ID, src.ID, []calendar.WeekdayInput{{Name: "Work"}, {Name: "Rest", SortOrder: 1, IsRestDay: true}}))
	_, err = h.calendars.CreateEra(ctx, cal.ID, src.ID, calendar.EraInput{Name: "Old Age", StartYear: 1, StartMonth: 1, StartDay: 1, Color: "#888888"})
	must("add era", err)
	must("make main", h.calendars.SetDefaultCalendar(ctx, src.ID, cal.ID))
	weather := calendar.WeatherSettings{Climate: "desert", Continuity: 0.4, ForecastDays: 3, Kinds: []calendar.WeatherKind{
		{ID: "ash-fall", Name: "Ash fall", Icon: "fog", Color: "#777777", Like: "fog",
			Seasons: calendar.WeatherKindSeasons{Winter: "rare", Spring: "off", Summer: "often", Autumn: "normal"}}}}
	must("set weather", h.calendars.SetWeatherSettings(ctx, cal.ID, src.ID, weather))
	must("ask at a night's end", h.calendars.SetLookBackSettings(ctx, cal.ID, src.ID, true, true))

	// Local words: one on a place, one on an era.
	_, err = h.rules.SaveWord(ctx, src.ID, fieldrules.WordInput{Word: "gold", Local: "crowns", PlaceID: town.ID, DMOnly: true}, dm)
	must("place word", err)
	var eraID int
	for id := range h.rules.Eras(ctx, src.ID, dm) {
		eraID = id
	}
	_, err = h.rules.SaveWord(ctx, src.ID, fieldrules.WordInput{Word: "king", Local: "archon", EraID: eraID}, dm)
	must("era word", err)

	// A weekly night with an end, a recap naming a page, and a linked page.
	day, end, weekly, weekday := "2028-03-08", "2028-06-28", sessions.RecurrenceWeekly, 3
	night, err := h.nights.CreateSession(ctx, src.ID, sessions.CreateSessionInput{Name: "The Duke's Ball", ScheduledDate: &day,
		IsRecurring: true, RecurrenceType: &weekly, RecurrenceInterval: 1, RecurrenceDayOfWeek: &weekday, RecurrenceEndDate: &end, CreatedBy: owner})
	must("create night", err)
	must("write recap", h.nights.UpdateSessionRecap(ctx, night.ID, &doc, &html))
	must("link page", h.nights.LinkEntity(ctx, night.ID, town.ID, "key", src.ID))

	home := func(page string, category int) string {
		return fmt.Sprintf(`{"director":{"rows":[{"id":"r1","columns":[{"id":"c1","width":12,"blocks":[`+
			`{"id":"b1","type":"start_here","config":{"entity_id":"%s"}},{"id":"b2","type":"entity_list","config":{"entity_type_id":%d}}]}]}]}}`, page, category)
	}
	srcHome := home(town.ID, loc)
	must("set home", h.campaigns.UpdateDashboardLayoutRaw(ctx, src.ID, &srcHome))

	newOwner := h.newUser("importer")
	newID, body := h.importBlob(newOwner, "campaign.json", h.export(src, owner, "", "application/json"))
	if strings.Contains(body, "Imported with losses") {
		t.Fatalf("round trip reported losses:\n%s", body)
	}

	newTown, newHero := h.pageID(newID, "Town"), h.pageID(newID, "Hero")
	noOldIDs := func(where, text string) {
		t.Helper()
		if !strings.Contains(text, pageAddress(newID, newTown)) {
			t.Errorf("%s does not link to the restored page: %s", where, text)
		}
		if strings.Contains(text, src.ID) || strings.Contains(text, town.ID) {
			t.Errorf("%s still names the campaign it was copied from: %s", where, text)
		}
	}

	copied, err := h.campaigns.GetByID(ctx, newID)
	must("read imported campaign", err)
	var gotHome, wantHome campaigns.RoleDashboardLayouts
	must("decode wanted home", json.Unmarshal([]byte(home(newTown, h.typeID(newID, "location"))), &wantHome))
	if copied.DashboardLayout == nil {
		t.Fatal("the campaign home was lost")
	}
	must("decode home", json.Unmarshal([]byte(*copied.DashboardLayout), &gotHome))
	if !reflect.DeepEqual(gotHome, wantHome) {
		t.Errorf("home = %s, want the restored page and category", *copied.DashboardLayout)
	}

	got, err := h.entities.GetByID(ctx, newHero)
	must("read imported hero", err)
	if got.Entry == nil || got.EntryHTML == nil {
		t.Fatal("imported hero has no text")
	}
	noOldIDs("page text", *got.Entry)
	noOldIDs("page html", *got.EntryHTML)
	for _, key := range []string{"home", "birthplace"} {
		if got.FieldsData[key] != newTown {
			t.Errorf("link field %s = %v, want the restored page %s", key, got.FieldsData[key], newTown)
		}
	}
	if !got.Playable {
		t.Error("playable mark was lost")
	}
	names, err := h.entities.GetAliases(ctx, newHero)
	must("read other names", err)
	if len(names) != 1 || names[0].Alias != "The Bold" {
		t.Errorf("other names = %+v, want The Bold", names)
	}

	rules, err := h.rules.Rules(ctx, newID, dm)
	must("read rules", err)
	if len(rules) != 1 || rules[0].Name != "Rank" || !reflect.DeepEqual(rules[0].Rows, rule.Rows) {
		t.Fatalf("restored rules = %+v, want %+v", rules, rule)
	}
	newChar, err := h.entities.GetEntityTypeByID(ctx, h.typeID(newID, "character"))
	must("read imported category", err)
	if newChar.NewPagesHiddenSetting == nil || !*newChar.NewPagesHiddenSetting {
		t.Error("new pages no longer start hidden")
	}
	for _, f := range newChar.Fields {
		switch f.Key {
		case "home":
			if f.Type != entities.FieldTypeLink || f.LinkTo != h.typeID(newID, "location") {
				t.Errorf("home field = %+v, want a link to the restored Location category", f)
			}
		case "rank":
			if f.Type != entities.FieldTypeRule || f.RuleID != rules[0].ID {
				t.Errorf("rank field = %+v, want the restored rule %d", f, rules[0].ID)
			}
		}
	}
	// A restored category must still save; one naming an old id would not.
	_, err = h.entities.UpdateEntityType(ctx, newChar.ID, entities.UpdateEntityTypeInput{Fields: newChar.Fields})
	must("save the restored category", err)

	words, err := h.rules.Words(ctx, newID, dm)
	must("read local words", err)
	byWord := map[string]fieldrules.LocalWord{}
	for _, w := range words {
		byWord[w.Word] = w
	}
	if w := byWord["gold"]; w.Local != "crowns" || w.PlaceID != newTown || !w.DMOnly {
		t.Errorf("place word = %+v", w)
	}
	if w := byWord["king"]; w.Local != "archon" || w.EraName != "Old Age" {
		t.Errorf("era word = %+v", w)
	}

	owned := permissions.SystemViewer(int(campaigns.RoleOwner))
	newCal, err := h.calendars.GetDefaultCalendarForViewer(ctx, newID, owned)
	must("read imported calendar", err)
	if len(newCal.Weekdays) != 2 || newCal.Weekdays[0].IsRestDay || !newCal.Weekdays[1].IsRestDay {
		t.Errorf("weekdays = %+v, want the second a rest day", newCal.Weekdays)
	}
	if !newCal.AskWhenDayPasses || !newCal.AskAtNightEnd {
		t.Error("asking at a night's end was lost")
	}
	gotWeather, err := h.calendars.GetWeatherSettings(ctx, newCal.ID, newID, owned)
	must("read weather settings", err)
	if gotWeather.Climate != "desert" || gotWeather.Continuity != 0.4 || gotWeather.ForecastDays != 3 ||
		len(gotWeather.Kinds) != 1 || gotWeather.Kinds[0].Name != "Ash fall" {
		t.Errorf("weather settings = %+v, want %+v", gotWeather, weather)
	}

	nights, err := h.nights.ListSessions(ctx, newID)
	must("list nights", err)
	if len(nights) != 1 {
		t.Fatalf("restored %d nights, want 1", len(nights))
	}
	gotNight, err := h.nights.GetSession(ctx, nights[0].ID)
	must("read night", err)
	if gotNight.Recap == nil || gotNight.RecapHTML == nil {
		t.Fatal("the recap was lost")
	}
	noOldIDs("recap", *gotNight.Recap)
	noOldIDs("recap html", *gotNight.RecapHTML)
	if len(gotNight.Entities) != 1 || gotNight.Entities[0].EntityID != newTown || gotNight.Entities[0].Role != "key" {
		t.Errorf("linked pages = %+v, want Town as key", gotNight.Entities)
	}
	if gotNight.RecurrenceEndDate == nil || !strings.HasPrefix(*gotNight.RecurrenceEndDate, end) {
		t.Errorf("series end = %v, want %s", gotNight.RecurrenceEndDate, end)
	}
	if gotNight.RecurrenceDayOfWeek == nil || *gotNight.RecurrenceDayOfWeek != weekday {
		t.Errorf("series weekday = %v, want %d", gotNight.RecurrenceDayOfWeek, weekday)
	}
}

// A link whose category did not come back leaves the page and its other
// fields in place and says so, rather than dropping the page.
func TestCampaignCopy_LinkToMissingCategoryKeepsThePage(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	h := newRoundTripHarness(t)
	ctx := context.Background()
	file := []byte(`{"format":"chronicle-campaign-v1","version":1,"campaign":{"name":"Broken Links"},
		"entity_types":[{"original_id":5,"slug":"envoy","name":"Envoy","name_plural":"Envoys",
			"fields":[{"key":"home","label":"Home","type":"link","link_to":99},{"key":"job","label":"Job","type":"text"}]}],
		"entities":[{"original_id":"11111111-1111-4111-8111-111111111111","name":"Sela","slug":"sela","entity_type_slug":"envoy",
			"fields_data":{"home":"22222222-2222-4222-8222-222222222222","job":"Courier"}}]}`)
	newID, body := h.importBlob(h.newUser("importer"), "campaign.json", file)
	if !strings.Contains(body, "Imported with losses") || !strings.Contains(body, "Home") {
		t.Errorf("the lost link was not reported:\n%s", body)
	}
	page, err := h.entities.GetByID(ctx, h.pageID(newID, "Sela"))
	if err != nil {
		t.Fatalf("read page: %v", err)
	}
	if page.FieldsData["job"] != "Courier" {
		t.Errorf("job = %v, want Courier", page.FieldsData["job"])
	}
}

// A link the new campaign refuses, such as one to a page of another category
// that the source kept from before its field changed, costs only itself.
func TestCampaignCopy_ARefusedLinkKeepsTheOthers(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	h := newRoundTripHarness(t)
	const sela, inn = "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"
	file := []byte(`{"format":"chronicle-campaign-v1","version":1,"campaign":{"name":"Stale Link"},
		"entity_types":[{"original_id":5,"slug":"envoy","name":"Envoy","name_plural":"Envoys",
			"fields":[{"key":"boss","label":"Boss","type":"link","link_to":5},{"key":"home","label":"Home","type":"link","link_to":6}]},
			{"original_id":6,"slug":"inn","name":"Inn","name_plural":"Inns"}],
		"entities":[{"original_id":"` + sela + `","name":"Sela","slug":"sela","entity_type_slug":"envoy","fields_data":{"boss":"` + inn + `","home":"` + inn + `"}},
			{"original_id":"` + inn + `","name":"The Inn","slug":"the-inn","entity_type_slug":"inn"}]}`)
	newID, body := h.importBlob(h.newUser("importer"), "campaign.json", file)
	if !strings.Contains(body, "boss: ") {
		t.Errorf("the refused link was not named:\n%s", body)
	}
	page, err := h.entities.GetByID(context.Background(), h.pageID(newID, "Sela"))
	if err != nil {
		t.Fatalf("read page: %v", err)
	}
	if page.FieldsData["home"] != h.pageID(newID, "The Inn") || page.FieldsData["boss"] != nil {
		t.Errorf("fields = %v, want only home linked", page.FieldsData)
	}
}
