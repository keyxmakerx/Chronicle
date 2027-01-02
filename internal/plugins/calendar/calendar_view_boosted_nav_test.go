package calendar

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// calendar_view_boosted_nav_test.go pins that the calendar's own page
// survives a boosted sidebar navigation the same way every other page must
// (internal/plugins/entities/characters_boosted_nav_test.go carries the full
// explanation): every sidebar link is hx-boost with hx-target="#main-content",
// boot.js sets htmx.config.allowScriptTags=false, and under that setting htmx
// REMOVES any <script> tag inside the swapped fragment rather than just
// declining to execute it. calendar_view.js and calendar_editor.js must
// therefore load on sight (internal/app/routes.go's calendarViewScripts),
// never from a `<script src>` inside the page body itself.

// castSwappedRegion returns the substring htmx would keep on a boosted
// sidebar navigation: the contents of <main id="main-content">. Both bounds
// are checked before use, so a layout rename fails loudly here instead of
// silently reducing the assertion to a scan of the empty string.
func castSwappedRegion(t *testing.T, page string) string {
	t.Helper()
	const marker = `id="main-content"`
	at := strings.Index(page, marker)
	if at < 0 {
		t.Fatalf("no %s in the rendered page — the App layout's swap target was renamed and this "+
			"boosted-navigation assertion just stopped reading anything", marker)
	}
	open := strings.Index(page[at:], ">")
	if open < 0 {
		t.Fatal("unterminated <main> open tag in the rendered page")
	}
	rest := page[at+open+1:]
	end := strings.Index(rest, "</main>")
	if end < 0 {
		t.Fatal("no </main> in the rendered page")
	}
	return rest[:end]
}

// renderCalendarViewPage renders CalendarViewPage with a minimal but valid
// fixture. calendarViewContent dereferences data.Calendar.Name directly (the
// page's second breadcrumb), so, unlike every other CalendarViewData field,
// the fixture cannot leave Calendar nil.
func renderCalendarViewPage(t *testing.T) string {
	t.Helper()
	cc := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp1", Name: "Test Campaign"}}
	data := CalendarViewData{
		CampaignID: "camp1",
		CalendarID: "cal1",
		Calendar:   &Calendar{ID: "cal1", CampaignID: "camp1", Name: "Test Calendar"},
		CanEdit:    true,
	}
	var sb strings.Builder
	if err := CalendarViewPage(cc, data).Render(context.Background(), &sb); err != nil {
		t.Fatalf("render CalendarViewPage: %v", err)
	}
	return sb.String()
}

// TestCalendarViewPageMountsNoScriptInsideTheSwappedRegion checks the
// swapped region only (inside <main>), not the whole document: the shell's
// own script tags sit outside it and a boosted navigation is meant to keep
// those.
func TestCalendarViewPageMountsNoScriptInsideTheSwappedRegion(t *testing.T) {
	swapped := castSwappedRegion(t, renderCalendarViewPage(t))
	if n := strings.Count(swapped, "<script"); n != 0 {
		t.Errorf("the calendar view page emits %d <script> tag(s) inside #main-content; htmx DELETES "+
			"every one of them on a boosted sidebar navigation (allowScriptTags=false), so "+
			"calendar_view.js/calendar_editor.js would wire up on a direct load and silently not "+
			"through the sidebar. List them for the widget in internal/app/routes.go "+
			"instead.", n)
	}
}

// TestCalendarScriptsLoadOnSight pins that each calendar script is listed for
// the widget that needs it, not in a `<script src>` inside the page body;
// without this, the previous test would pass trivially by deleting the tag
// and orphaning the scripts. It reads the source since the lists are startup
// wiring with nothing exported to assert against.
func TestCalendarScriptsLoadOnSight(t *testing.T) {
	b, err := os.ReadFile("../../app/routes.go")
	if err != nil {
		t.Fatalf("read the widget lists: %v", err)
	}
	src := string(b)

	const head = "var calendarViewScripts = []string{"
	_, rest, ok := strings.Cut(src, head)
	if !ok {
		t.Fatalf("no %q in internal/app/routes.go: the list was renamed and this guard stopped reading anything", head)
	}
	list, _, _ := strings.Cut(rest, "\n}")
	last := -1
	// In this order: the editor reads what the view publishes as it runs.
	for _, script := range []string{"calendar_era_blend", "calendar_game_night", "calendar_rule", "calendar_event_sky", "calendar_event_drawer", "calendar_weather_sheet", "calendar_view", "calendar_editor"} {
		at := strings.Index(list, `"/static/js/widgets/`+script+`.js"`)
		if at <= last {
			t.Errorf("calendarViewScripts lacks %s.js or lists it too early", script)
		}
		last = at
	}
	for _, want := range []string{
		`{Name: "calendar_view", Scripts: calendarViewScripts}`,
		`{Name: "calendar_open", Scripts: append(slices.Clone(calendarViewScripts), "/static/js/calendar_open.js")}`,
		`{Name: "calendar_era_look", Scripts: []string{"/static/js/widgets/calendar_era_blend.js", "/static/js/widgets/calendar_era_look.js"}}`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("internal/app/routes.go lacks %s: that mount would stay empty", want)
		}
	}
}
