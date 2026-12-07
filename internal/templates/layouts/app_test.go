package layouts

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"
)

// ctxWithTopbarStyle builds a context carrying the given topbar style, mirroring
// what the LayoutInjector does at request time.
func ctxWithTopbarStyle(s *TopbarStyleData) context.Context {
	return SetTopbarStyle(context.Background(), s)
}

// ctxForNotes builds a context for the notesWidgetVisible / notes-button render
// tests: an authenticated user in campaign campaignID, at request path
// activePath, with the "notes" addon enabled or not.
func ctxForNotes(authed bool, campaignID string, notesEnabled bool, activePath string) context.Context {
	ctx := context.Background()
	ctx = SetIsAuthenticated(ctx, authed)
	ctx = SetCampaignID(ctx, campaignID)
	// The Journal is on throughout, so these cases also show its switch is
	// not the Jot notes one.
	ctx = SetEnabledAddons(ctx, map[string]bool{"notes": true, "jot-notes": notesEnabled})
	ctx = SetActivePath(ctx, activePath)
	if authed {
		ctx = SetCampaignRole(ctx, 1)
	}
	return ctx
}

// TestTopbarInlineStyle pins the contract that the helper emits the correct
// background CSS for each mode — in particular that gradient mode produces a
// linear-gradient and image mode produces a background-image url(), the two
// modes that previously rendered nothing on the topbar.
func TestTopbarInlineStyle(t *testing.T) {
	tests := []struct {
		name      string
		style     *TopbarStyleData
		want      string // required substring; ignored when wantEmpty is true
		wantEmpty bool
	}{
		{name: "nil style falls back to default", style: nil, wantEmpty: true},
		{name: "empty mode falls back to default", style: &TopbarStyleData{}, wantEmpty: true},
		{
			name:  "solid emits background-color",
			style: &TopbarStyleData{Mode: "solid", Color: "#6366f1"},
			want:  "background-color: #6366f1;",
		},
		{
			name:  "gradient emits linear-gradient with mapped direction",
			style: &TopbarStyleData{Mode: "gradient", GradientFrom: "#6366f1", GradientTo: "#ec4899", GradientDir: "to-br"},
			want:  "background: linear-gradient(to bottom right, #6366f1, #ec4899);",
		},
		{
			name:  "gradient defaults direction to right",
			style: &TopbarStyleData{Mode: "gradient", GradientFrom: "#111111", GradientTo: "#222222"},
			want:  "linear-gradient(to right, #111111, #222222)",
		},
		{
			name:  "image emits background-image url",
			style: &TopbarStyleData{Mode: "image", ImagePath: "bg.png"},
			want:  "background-image: url('/media/bg.png');",
		},
		{
			name:  "sky emits the still night it is drawn over",
			style: &TopbarStyleData{Mode: "sky"},
			want:  "background: " + topbarSkyNight + ";",
		},
		{
			name:      "gradient missing a color falls back to default",
			style:     &TopbarStyleData{Mode: "gradient", GradientFrom: "#111111"},
			wantEmpty: true,
		},
		{
			name:      "image missing path falls back to default",
			style:     &TopbarStyleData{Mode: "image"},
			wantEmpty: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := topbarInlineStyle(ctxWithTopbarStyle(tt.style))
			if tt.wantEmpty {
				if got != "" {
					t.Fatalf("expected empty style, got %q", got)
				}
				return
			}
			if !strings.Contains(got, tt.want) {
				t.Fatalf("style %q does not contain %q", got, tt.want)
			}
		})
	}
}

// TestTopbarStyleIsImage verifies the scrim-gating predicate.
func TestTopbarStyleIsImage(t *testing.T) {
	if !topbarStyleIsImage(ctxWithTopbarStyle(&TopbarStyleData{Mode: "image", ImagePath: "x.png"})) {
		t.Fatal("image mode with a path should be reported as image")
	}
	if topbarStyleIsImage(ctxWithTopbarStyle(&TopbarStyleData{Mode: "image"})) {
		t.Fatal("image mode without a path should not be reported as image")
	}
	if topbarStyleIsImage(ctxWithTopbarStyle(&TopbarStyleData{Mode: "gradient", GradientFrom: "#111", GradientTo: "#222"})) {
		t.Fatal("gradient mode should not be reported as image")
	}
	if topbarStyleIsImage(ctxWithTopbarStyle(nil)) {
		t.Fatal("nil style should not be reported as image")
	}
}

// TestTopbarHasCustomStyle verifies the layer-gating predicate tracks
// topbarInlineStyle exactly.
func TestTopbarHasCustomStyle(t *testing.T) {
	if topbarHasCustomStyle(ctxWithTopbarStyle(nil)) {
		t.Fatal("nil style should report no custom style")
	}
	if topbarHasCustomStyle(ctxWithTopbarStyle(&TopbarStyleData{})) {
		t.Fatal("empty mode should report no custom style")
	}
	if !topbarHasCustomStyle(ctxWithTopbarStyle(&TopbarStyleData{Mode: "solid", Color: "#ffffff"})) {
		t.Fatal("solid with a color should report a custom style")
	}
}

// TestTopbarHeaderIsolate pins that <header> carries "isolate" (CSS
// isolation:isolate) so it forms its own stacking context. Without it,
// z-index:-1 brand layers escape to the nearest ancestor stacking context and
// paint before the header's surface, hiding any custom topbar color or image.
func TestTopbarHeaderIsolate(t *testing.T) {
	ctx := ctxWithTopbarStyle(&TopbarStyleData{Mode: "solid", Color: "#6366f1"})
	var buf bytes.Buffer
	if err := Topbar().Render(ctx, &buf); err != nil {
		t.Fatalf("render Topbar: %v", err)
	}
	html := buf.String()
	headerIdx := strings.Index(html, "<header ")
	if headerIdx == -1 {
		t.Fatal("<header> element not found in rendered output")
	}
	openTag := html[headerIdx:]
	closeIdx := strings.Index(openTag, ">")
	if closeIdx == -1 {
		t.Fatal("opening <header> tag has no closing '>'")
	}
	openTag = openTag[:closeIdx+1]
	classStart := strings.Index(openTag, ` class="`)
	if classStart == -1 {
		t.Fatal("no class attribute on <header>")
	}
	classVal := openTag[classStart+8:]
	classVal = classVal[:strings.Index(classVal, `"`)]
	for _, c := range strings.Fields(classVal) {
		if c == "isolate" {
			return
		}
	}
	t.Fatalf("<header> classes %q must include \"isolate\" — without it z-index:-1 brand layers escape the stacking context and paint behind the header surface", classVal)
}

// TestTopbarSwapTargetsAlwaysRender pins the background swap target the
// Customize page fills after a save. It must exist with and without a custom
// style: a campaign
// going from the default header to a coloured one has nothing to swap into
// otherwise, and the change would only show after a reload.
func TestTopbarSwapTargetsAlwaysRender(t *testing.T) {
	cases := []struct {
		name  string
		style *TopbarStyleData
	}{
		{"default header", nil},
		{"solid colour", &TopbarStyleData{Mode: "solid", Color: "#1e2a5a"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := Topbar().Render(ctxWithTopbarStyle(tc.style), &buf); err != nil {
				t.Fatalf("render Topbar: %v", err)
			}
			html := buf.String()
			if !strings.Contains(html, `id="topbar-bg"`) {
				t.Fatal(`Topbar() is missing id="topbar-bg"`)
			}
			bg := html[strings.Index(html, `id="topbar-bg"`):]
			bg = bg[:strings.Index(bg, "<!--")]
			if hasLayer := strings.Contains(bg, "background-color: #1e2a5a"); hasLayer != (tc.style != nil) {
				t.Errorf("background layer inside #topbar-bg = %v, want %v", hasLayer, tc.style != nil)
			}
		})
	}
}

// TestTopbarSky pins the Sky header: the night colours and the edge shade
// always, and the sky itself only when there is a campaign calendar to draw.
func TestTopbarSky(t *testing.T) {
	cases := []struct {
		name       string
		campaignID string
		calendarID string
		wantSky    bool
	}{
		{"with a calendar", "camp1", "cal1", true},
		{"no calendar this viewer may see", "camp1", "", false},
		{"outside a campaign", "", "cal1", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := ctxWithTopbarStyle(&TopbarStyleData{Mode: "sky"})
			ctx = SetCampaignID(ctx, tc.campaignID)
			ctx = SetSkyCalendarID(ctx, tc.calendarID)
			var buf bytes.Buffer
			if err := Topbar().Render(ctx, &buf); err != nil {
				t.Fatalf("render Topbar: %v", err)
			}
			html := buf.String()
			bg := html[strings.Index(html, `id="topbar-bg"`):]
			bg = bg[:strings.Index(bg, "<!--")]
			if !strings.Contains(bg, "#04061a") || !strings.Contains(bg, "rgba(0,0,0,.18)") {
				t.Errorf("want the night colours and the edge shade, got %s", bg)
			}
			mount := `data-widget="header-sky" data-campaign-id="camp1" data-calendar-id="cal1"`
			if got := strings.Contains(bg, mount); got != tc.wantSky {
				t.Errorf("sky mounted = %v, want %v: %s", got, tc.wantSky, bg)
			}
			if !tc.wantSky && strings.Contains(bg, "header-sky") {
				t.Errorf("no sky may mount here: %s", bg)
			}
		})
	}
}

// TestNotesWidgetVisible pins the notesWidgetVisible predicate that gates the
// Jot notes tab and panel.
func TestNotesWidgetVisible(t *testing.T) {
	tests := []struct {
		name         string
		authed       bool
		campaignID   string
		notesEnabled bool
		activePath   string
		want         bool
	}{
		{
			name: "authed, in campaign, addon on, dashboard page", authed: true,
			campaignID: "camp1", notesEnabled: true, activePath: "/campaigns/camp1/dashboard",
			want: true,
		},
		{
			// Jots and Journal notes are different rows, so the tab stays.
			name: "authed, in campaign, addon on, journal page itself", authed: true,
			campaignID: "camp1", notesEnabled: true, activePath: "/campaigns/camp1/journal",
			want: true,
		},
		{
			name: "authed, in campaign, addon on, journal note", authed: true,
			campaignID: "camp1", notesEnabled: true, activePath: "/campaigns/camp1/journal/5",
			want: true,
		},
		{
			name: "addon disabled", authed: true,
			campaignID: "camp1", notesEnabled: false, activePath: "/campaigns/camp1/dashboard",
			want: false,
		},
		{
			name: "not authenticated", authed: false,
			campaignID: "camp1", notesEnabled: true, activePath: "/campaigns/camp1/dashboard",
			want: false,
		},
		{
			name: "not in a campaign", authed: true,
			campaignID: "", notesEnabled: true, activePath: "/campaigns",
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := notesWidgetVisible(ctxForNotes(tt.authed, tt.campaignID, tt.notesEnabled, tt.activePath))
			if got != tt.want {
				t.Fatalf("notesWidgetVisible() = %v, want %v", got, tt.want)
			}
		})
	}

	// A signed-in visitor (a look-around pass, a public campaign) has no jots.
	visitor := SetCampaignRole(ctxForNotes(true, "camp1", true, "/campaigns/camp1/dashboard"), 0)
	if notesWidgetVisible(visitor) {
		t.Fatal("a visitor with no membership was given the Jot notes tab")
	}
}

// TestTopbarHasNoNotesButton: the Jot notes tab is the one way in, so the
// topbar carries no second notes button on any page.
func TestTopbarHasNoNotesButton(t *testing.T) {
	for _, path := range []string{"/campaigns/camp1/dashboard", "/campaigns/camp1/journal", "/campaigns/camp1/entities/e1"} {
		ctx := ctxForNotes(true, "camp1", true, path)
		var buf bytes.Buffer
		if err := Topbar().Render(ctx, &buf); err != nil {
			t.Fatalf("render Topbar: %v", err)
		}
		html := buf.String()
		if strings.Contains(html, "topbar-notes-trigger") || strings.Contains(html, "toggleNotes") {
			t.Fatalf("the topbar must not carry a notes button (path %q)", path)
		}
	}
}

// TestSidebarEmitsNavClassVocabulary pins that #sidebar exposes
// data-nav-active-classes / data-nav-inactive-classes carrying the same class
// vocabulary the server renders on every nav link. boot.js's boosted-nav
// highlighter reads these as its single source of truth; without them,
// production would silently fall back to boot.js's hardcoded FALLBACK_* literals.
func TestSidebarEmitsNavClassVocabulary(t *testing.T) {
	// The attributes render at the top of Sidebar(), before any context getter;
	// a background context is enough (the getters return safe zero values).
	var buf bytes.Buffer
	if err := Sidebar().Render(context.Background(), &buf); err != nil {
		t.Fatalf("render Sidebar: %v", err)
	}
	html := buf.String()

	for _, want := range []string{
		`data-nav-active-classes="` + sidebarNavActive + `"`,
		`data-nav-inactive-classes="` + sidebarNavInactive + `"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("#sidebar must emit %q — boot.js reads it as the nav vocabulary source of truth;"+
				" without it the boosted-nav highlighter falls back to stale hardcoded literals", want)
		}
	}
}

// TestAllPagesRowIsCurrentOnEntitySubpath pins that All Pages matches by
// prefix, so an entity page with no category hint still marks it current on a
// hard server load; an unrelated page must not.
func TestAllPagesRowIsCurrentOnEntitySubpath(t *testing.T) {
	render := func(activePath string) string {
		ctx := SetCampaignID(context.Background(), "camp1")
		ctx = SetActivePath(ctx, activePath)
		ctx = ResolveNavState(ctx)
		var buf bytes.Buffer
		if err := navFixedRow("all", "All pages", "fa-layer-group", "/campaigns/camp1/entities", "").Render(ctx, &buf); err != nil {
			t.Fatalf("render All pages row: %v", err)
		}
		return buf.String()
	}
	if got := render("/campaigns/camp1/entities/42"); !strings.Contains(got, `aria-current="page"`) {
		t.Errorf("All pages must be current on an entity detail sub-path; got %q", got)
	}
	if got := render("/campaigns/camp1/members"); strings.Contains(got, `aria-current`) {
		t.Errorf("All pages must not be current off the entities tree; got %q", got)
	}
}

// TestNotesWidget_EntityIDFromTheRequestPath: an entity page overrides its
// active path to its category for the sidebar; the jot panel must still get
// the page it is on, from the real request path.
func TestNotesWidget_EntityIDFromTheRequestPath(t *testing.T) {
	ctx := ctxForNotes(true, "camp1", true, "/campaigns/camp1/characters")
	ctx = SetRequestPath(ctx, "/campaigns/camp1/entities/0a1b2c3d-0000-4000-8000-000000000001")
	var buf bytes.Buffer
	if err := NotesWidget().Render(ctx, &buf); err != nil {
		t.Fatalf("render NotesWidget: %v", err)
	}
	if !strings.Contains(buf.String(), `data-entity-id="0a1b2c3d-0000-4000-8000-000000000001"`) {
		t.Fatalf("the jot panel must know its page: %s", buf.String())
	}
}

// A level-up arrives on its player's screen through a widget every campaign
// member's pages carry; a visitor, a signed-out page and a guest preview carry
// none, since they own no hero to level.
func TestLevelUpArrivalVisible(t *testing.T) {
	base := func() context.Context {
		ctx := SetIsAuthenticated(context.Background(), true)
		ctx = SetCampaignID(ctx, "camp1")
		return SetCampaignRole(ctx, 1)
	}
	tests := []struct {
		name string
		ctx  context.Context
		want bool
	}{
		{"a player", base(), true},
		{"the owner, who may also have a hero", SetCampaignRole(base(), 4), true},
		{"a visitor with no membership", SetCampaignRole(base(), 0), false},
		{"signed out", SetIsAuthenticated(base(), false), false},
		{"outside a campaign", SetCampaignID(base(), ""), false},
		{"a guest preview", SetPreviewAs(base(), "guest"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := levelUpArrivalVisible(tt.ctx); got != tt.want {
				t.Fatalf("levelUpArrivalVisible() = %v, want %v", got, tt.want)
			}
		})
	}

	// The widget is mounted for a player, carries who and where, and is
	// missing for someone with no membership.
	render := func(ctx context.Context) string {
		var buf bytes.Buffer
		if err := App("Home").Render(templ.WithChildren(ctx, templ.NopComponent), &buf); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	player := SetUserID(base(), "u1")
	html := render(player)
	for _, want := range []string{`data-widget="levelup-arrival"`, `data-campaign-id="camp1"`, `data-user-id="u1"`, `levelup_arrival.css`} {
		if !strings.Contains(html, want) {
			t.Errorf("the layout lacks %s for a player", want)
		}
	}
	if strings.Contains(render(SetCampaignRole(player, 0)), `data-widget="levelup-arrival"`) {
		t.Error("a visitor was given the arrival widget")
	}
}
