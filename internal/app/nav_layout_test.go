package app

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/addons"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/crafting"
	"github.com/keyxmakerx/chronicle/internal/plugins/decks"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
)

// nav_layout_test.go pins the sidebar pipeline end to end: which apps a
// campaign offers, the categories with their sub-category rows, and above all
// that a row hidden from players never reaches a player — not in the sidebar
// HTML, not in the command palette's data.

func navTestTypes() []layouts.SidebarEntityType {
	parent := 1
	return []layouts.SidebarEntityType{
		{ID: 1, Slug: "locations", Name: "Location", NamePlural: "Locations", Icon: "fa-map-pin", Color: "#f87171"},
		{ID: 11, Slug: "cities", Name: "City", NamePlural: "Cities", Color: "#f87171", SortOrder: 1, ParentTypeID: &parent},
		{ID: 12, Slug: "regions", Name: "Region", NamePlural: "Regions", Color: "#f87171", SortOrder: 0, ParentTypeID: &parent},
		{ID: 2, Slug: "factions", Name: "Faction", NamePlural: "Factions", Icon: `fa-x" onmouseover="alert(1)`, Color: "#fbbf24"},
	}
}

func navTestEnabled() map[string]bool {
	return map[string]bool{"notes": true, calendar.PluginSlug: true, "sessions": true, "maps": true, "npcs": true}
}

var navTestSystem = layouts.EnabledSystem{Slug: "drawsteel", Name: "Draw Steel", Icon: "fa-dragon"}

func navTestContext(items []campaigns.SidebarItem, role campaigns.Role, member, anonymous bool) *campaigns.CampaignContext {
	raw, _ := json.Marshal(campaigns.SidebarConfig{Items: items})
	return &campaigns.CampaignContext{
		Campaign:    &campaigns.Campaign{ID: "camp-1", SidebarConfig: string(raw)},
		MemberRole:  role,
		IsMember:    member,
		IsAnonymous: anonymous,
	}
}

// hiddenTestItems hides Maps, the Factions category and a link in the owner's
// own section from players.
func hiddenTestItems() []campaigns.SidebarItem {
	return []campaigns.SidebarItem{
		{Type: "app", Slug: "maps", Section: "apps", Visible: false},
		{Type: "category", TypeID: 2, Visible: false},
		{Type: "section", ID: "sec_gm", Label: "Prep", Visible: true},
		{Type: "link", ID: "lnk_1", Label: "Secret Tunnel", URL: "/campaigns/camp-1/tunnel", Section: "sec_gm", Visible: false},
	}
}

func rowsByKey(secs []layouts.NavSectionView) map[string]layouts.NavRowView {
	out := map[string]layouts.NavRowView{}
	for _, s := range secs {
		for _, r := range s.Rows {
			out[r.Key] = r
		}
	}
	return out
}

func TestNavAppsFor(t *testing.T) {
	apps := navAppsFor("camp-1", navTestEnabled(), navTestSystem)
	got := map[string]campaigns.NavApp{}
	for _, a := range apps {
		got[a.Slug] = a
	}
	// Every other app in the catalog has none of its addons on, so it is off.
	wantOn := map[string]bool{
		"notes": true, calendar.PluginSlug: true, "sessions": true, "logbook": true, "maps": true,
		"characters": true, "rulebook": true, "homebrew": true,
	}
	for _, a := range apps {
		if a.Enabled != wantOn[a.Slug] {
			t.Errorf("%s enabled = %v, want %v", a.Slug, a.Enabled, wantOn[a.Slug])
		}
	}
	if got["characters"].Caption != "Party & NPCs" {
		t.Errorf("Characters caption = %q", got["characters"].Caption)
	}
	rb := got["rulebook"]
	if rb.URL != "/campaigns/camp-1/systems/drawsteel" || rb.Label != "Draw Steel" || rb.Icon != "fa-dragon" {
		t.Errorf("rulebook = %+v", rb)
	}
	for _, a := range apps {
		if strings.HasSuffix(a.URL, "/npcs") {
			t.Errorf("no app may link to the NPC gallery; Characters lists NPCs: %+v", a)
		}
	}
	badIcon := navAppsFor("camp-1", nil, layouts.EnabledSystem{Slug: "x", Icon: `"><b>`})
	for _, a := range badIcon {
		if a.Slug == "rulebook" && a.Icon != "fa-book" {
			t.Errorf("a system icon that is not a Font Awesome name must fall back, got %q", a.Icon)
		}
	}
}

// Game nights follow their own switch, and need the calendar as well.
func TestNavAppsFor_GameNightsNeedTheirSwitchAndTheCalendar(t *testing.T) {
	tests := []struct {
		name    string
		enabled map[string]bool
		want    bool
	}{
		{"both on", map[string]bool{"sessions": true, calendar.PluginSlug: true}, true},
		{"switch off", map[string]bool{calendar.PluginSlug: true}, false},
		{"calendar off", map[string]bool{"sessions": true}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, a := range navAppsFor("camp-1", tt.enabled, layouts.EnabledSystem{}) {
				if a.Slug == "sessions" && a.Enabled != tt.want {
					t.Errorf("Game nights enabled = %v, want %v", a.Enabled, tt.want)
				}
			}
		})
	}
}

func TestNavCategoriesFor(t *testing.T) {
	cats := navCategoriesFor("camp-1", navTestTypes(), map[int]int{1: 9, 11: 4, 12: 5, 2: 3})
	if len(cats) != 2 {
		t.Fatalf("top-level categories = %d, want 2 (sub-categories nest under their parent)", len(cats))
	}
	loc := cats[0]
	if loc.URL != "/campaigns/camp-1/locations" || loc.Count != 9 {
		t.Errorf("Locations = %+v", loc)
	}
	if len(loc.Subs) != 2 || loc.Subs[0].Label != "Regions" || loc.Subs[1].Label != "Cities" {
		t.Errorf("sub-categories must follow their own order: %+v", loc.Subs)
	}
	if loc.Subs[1].URL != "/campaigns/camp-1/cities" || loc.Subs[1].Count != 4 {
		t.Errorf("Cities = %+v", loc.Subs[1])
	}
	if cats[1].Icon != "" {
		t.Errorf("an icon that is not a Font Awesome name must be dropped, got %q", cats[1].Icon)
	}
	if loc.Color != "#f87171" || loc.Subs[1].Color != "#f87171" || cats[1].Color != "#fbbf24" {
		t.Errorf("a category's saved colour must reach its row for the Category icon theme: %+v", cats)
	}
}

// The saved colour travels from the category to the view the sidebar draws,
// and only a category's row carries one.
func TestNavSectionViews_CarryTheCategoryColour(t *testing.T) {
	cats := navCategoriesFor("camp-1", navTestTypes(), nil)
	byID := map[int]campaigns.NavCategory{}
	for _, c := range cats {
		byID[c.TypeID] = c
	}
	rows := navSectionViews([]campaigns.NavSection{{ID: "categories", Kind: "categories", Rows: []campaigns.NavRow{
		{Key: "cat:1", Kind: campaigns.NavRowCategory, Label: "Locations", Color: byID[1].Color, Subs: byID[1].Subs},
		{Key: "app:maps", Kind: "app", Label: "Maps"},
	}}})[0].Rows
	if rows[0].Color != "#f87171" || rows[0].Subs[0].Color != "#f87171" {
		t.Errorf("the category's row and its sub-category lose the colour: %+v", rows[0])
	}
	if rows[1].Color != "" {
		t.Errorf("an app row carries a category colour: %+v", rows[1])
	}
}

func TestBuildNavSections_HiddenRowsReachOnlyTheOwner(t *testing.T) {
	hiddenKeys := []string{"app:maps", "cat:2", "link:lnk_1"}
	tests := []struct {
		name       string
		role       campaigns.Role
		owner      bool // effective: false for an owner viewing as a player
		wantHidden bool
	}{
		{name: "the owner sees hidden rows, marked", role: campaigns.RoleOwner, owner: true, wantHidden: true},
		{name: "a player never gets them", role: campaigns.RolePlayer, owner: false},
		{name: "a scribe never gets them", role: campaigns.RoleScribe, owner: false},
		{name: "an owner viewing as a player does not get them", role: campaigns.RoleOwner, owner: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cc := navTestContext(hiddenTestItems(), tt.role, true, false)
			rows := rowsByKey(buildNavSections(cc, tt.owner, nil, navTestTypes(), nil, navTestEnabled(), navTestSystem))
			for _, key := range hiddenKeys {
				row, shown := rows[key]
				if tt.wantHidden && (!shown || !row.Hidden) {
					t.Errorf("%s: shown=%v hidden=%v, want it shown and marked", key, shown, row.Hidden)
				}
				if !tt.wantHidden && shown {
					t.Errorf("%s reached a viewer it is hidden from", key)
				}
			}
		})
	}
}

func TestBuildNavSections_AppsFollowAccess(t *testing.T) {
	tests := []struct {
		name string
		cc   *campaigns.CampaignContext
		want map[string]bool
	}{
		{
			name: "a public visitor",
			cc:   navTestContext(nil, campaigns.RoleNone, false, true),
			want: map[string]bool{"app:notes": false, "app:" + calendar.PluginSlug: false, "app:maps": true, "app:characters": true, "app:rulebook": false, "app:sessions": false, "app:logbook": false},
		},
		{
			// /apps/calendar and /systems/:mod sit behind RequireCampaignAccess,
			// which turns a signed-in non-member away.
			name: "a signed-in visitor who is not a member",
			cc:   navTestContext(nil, campaigns.RoleNone, false, false),
			want: map[string]bool{"app:notes": false, "app:" + calendar.PluginSlug: false, "app:maps": true, "app:characters": true, "app:rulebook": false},
		},
		{
			// ...but lets a site admin in, while RequireRole(RolePlayer) does not.
			name: "a site admin looking in",
			cc: func() *campaigns.CampaignContext {
				cc := navTestContext(nil, campaigns.RoleNone, false, false)
				cc.IsSiteAdmin = true
				return cc
			}(),
			want: map[string]bool{"app:notes": false, "app:" + calendar.PluginSlug: true, "app:maps": true, "app:characters": true, "app:rulebook": true},
		},
		{
			name: "a player",
			cc:   navTestContext(nil, campaigns.RolePlayer, true, false),
			want: map[string]bool{"app:notes": true, "app:" + calendar.PluginSlug: true, "app:maps": true, "app:characters": true, "app:rulebook": true, "app:logbook": true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := rowsByKey(buildNavSections(tt.cc, false, nil, navTestTypes(), nil, navTestEnabled(), navTestSystem))
			for key, want := range tt.want {
				if _, got := rows[key]; got != want {
					t.Errorf("%s shown = %v, want %v", key, got, want)
				}
			}
		})
	}
}

func TestBuildNavSections_DefaultsForANewCampaign(t *testing.T) {
	cc := navTestContext(nil, campaigns.RolePlayer, true, false)
	secs := buildNavSections(cc, false, nil, navTestTypes(), nil, navTestEnabled(), navTestSystem)
	keys := map[string][]string{}
	for _, s := range secs {
		for _, r := range s.Rows {
			keys[s.ID] = append(keys[s.ID], r.Key)
		}
	}
	if got := strings.Join(keys["pinned"], ","); got != "app:notes,app:"+calendar.PluginSlug {
		t.Errorf("pinned = %s", got)
	}
	if got := strings.Join(keys["apps"], ","); got != "app:sessions,app:logbook,app:maps,app:characters,app:rulebook" {
		t.Errorf("apps = %s", got)
	}
	if got := strings.Join(keys["categories"], ","); got != "cat:1,cat:2" {
		t.Errorf("categories = %s", got)
	}
}

// navTestLayoutCtx is the template context the LayoutInjector would build for
// this viewer.
func navTestLayoutCtx(secs []layouts.NavSectionView, role int) context.Context {
	ctx := context.Background()
	ctx = layouts.SetIsAuthenticated(ctx, true)
	ctx = layouts.SetCampaignID(ctx, "camp-1")
	ctx = layouts.SetCampaignRole(ctx, role)
	ctx = layouts.SetEntityTypes(ctx, navTestTypes())
	ctx = layouts.SetNavSections(ctx, secs)
	return ctx
}

func TestNavCommandsJSON_OffersOnlyTheViewersRows(t *testing.T) {
	iconRe := regexp.MustCompile(`^fa-[a-z0-9-]{1,40}$`)
	decode := func(raw string) map[string]string {
		var list []struct{ Label, Href, Icon string }
		if err := json.Unmarshal([]byte(raw), &list); err != nil {
			t.Fatalf("palette data is not JSON: %v\n%s", err, raw)
		}
		out := map[string]string{}
		for _, c := range list {
			if c.Icon != "" && !iconRe.MatchString(c.Icon) {
				t.Errorf("palette icon %q is not a Font Awesome name", c.Icon)
			}
			out[c.Label] = c.Href
		}
		return out
	}

	player := navTestContext(hiddenTestItems(), campaigns.RolePlayer, true, false)
	playerCmds := decode(layouts.NavCommandsJSON(navTestLayoutCtx(
		buildNavSections(player, false, nil, navTestTypes(), nil, navTestEnabled(), navTestSystem), int(campaigns.RolePlayer))))
	for _, hidden := range []string{"Maps", "Factions", "Secret Tunnel"} {
		if _, ok := playerCmds[hidden]; ok {
			t.Errorf("a player's palette offers %q, which is hidden from players", hidden)
		}
	}
	for _, want := range []string{"Home", "Journal", "Locations", "Cities", "All pages"} {
		if _, ok := playerCmds[want]; !ok {
			t.Errorf("a player's palette is missing %q: %v", want, playerCmds)
		}
	}
	for _, manage := range []string{"Customize", "Game & features", "Settings", "Overview", "People", "Campaign settings", "Details and data", "Export a copy", "Preview as a player or guest", "Archive or delete this campaign", "Invite someone"} {
		if _, ok := playerCmds[manage]; ok {
			t.Errorf("a player's palette offers the owner's %q", manage)
		}
	}

	owner := navTestContext(hiddenTestItems(), campaigns.RoleOwner, true, false)
	ownerCmds := decode(layouts.NavCommandsJSON(navTestLayoutCtx(
		buildNavSections(owner, true, nil, navTestTypes(), nil, navTestEnabled(), navTestSystem), int(campaigns.RoleOwner))))
	for _, want := range []string{"Maps", "Factions", "Secret Tunnel", "People", "Campaign settings", "Customize", "Export a copy", "Preview as a player or guest", "Archive or delete this campaign"} {
		if _, ok := ownerCmds[want]; !ok {
			t.Errorf("the owner's palette is missing %q", want)
		}
	}
}

func TestSidebar_PlayerHTMLHasNoHiddenRow(t *testing.T) {
	render := func(cc *campaigns.CampaignContext, owner bool, role campaigns.Role) string {
		secs := buildNavSections(cc, owner, nil, navTestTypes(), nil, navTestEnabled(), navTestSystem)
		var buf bytes.Buffer
		if err := layouts.Sidebar().Render(navTestLayoutCtx(secs, int(role)), &buf); err != nil {
			t.Fatalf("render Sidebar: %v", err)
		}
		return buf.String()
	}

	playerHTML := render(navTestContext(hiddenTestItems(), campaigns.RolePlayer, true, false), false, campaigns.RolePlayer)
	for _, leak := range []string{"Secret Tunnel", "/campaigns/camp-1/tunnel", "/campaigns/camp-1/maps", "/campaigns/camp-1/factions", "hidden from players"} {
		if strings.Contains(playerHTML, leak) {
			t.Errorf("a player's sidebar HTML contains %q", leak)
		}
	}

	ownerHTML := render(navTestContext(hiddenTestItems(), campaigns.RoleOwner, true, false), true, campaigns.RoleOwner)
	for _, want := range []string{"Secret Tunnel", "/campaigns/camp-1/maps", "/campaigns/camp-1/factions"} {
		if !strings.Contains(ownerHTML, want) {
			t.Errorf("the owner's sidebar is missing %q", want)
		}
	}
	// The mark says hiding is about the sidebar only.
	if got := strings.Count(ownerHTML, "(hidden from players' sidebar)"); got != 3 {
		t.Errorf("the owner's sidebar marks %d rows hidden, want 3", got)
	}
}

func TestBuildNavEdit_KeepsTheWholeArrangementForTheOwner(t *testing.T) {
	enabled := navTestEnabled()
	delete(enabled, "maps") // turned off in Extensions, but arranged: it keeps its place
	items := append(hiddenTestItems(), campaigns.SidebarItem{Type: "app", Slug: "notes", Section: "pinned", Visible: true})
	cc := navTestContext(items, campaigns.RoleOwner, true, false)
	edit := buildNavEdit(navInputsFor(cc, navTestTypes(), map[int]int{1: 9}, enabled, navTestSystem))

	rows := map[string]layouts.NavEditRow{}
	kinds := map[string]string{}
	for _, s := range edit.Sections {
		kinds[s.ID] = s.Kind
		for _, r := range s.Items {
			rows[r.Key] = r
		}
	}
	if kinds["pinned"] != "pinned" || kinds["apps"] != "apps" || kinds["categories"] != "categories" || kinds["sec_gm"] != "custom" {
		t.Fatalf("section kinds = %v", kinds)
	}
	if r := rows["app:maps"]; !r.Off || !r.Hidden || r.Label != "Maps" {
		t.Errorf("a turned-off, hidden app must keep its place, marked: %+v", r)
	}
	if r := rows["cat:2"]; !r.Hidden || r.Icon != "" || r.Label != "Factions" {
		t.Errorf("a hidden category keeps its place and loses a poisoned icon: %+v", r)
	}
	if r := rows["link:lnk_1"]; !r.Hidden || r.URL != "/campaigns/camp-1/tunnel" || r.Kind != "link" {
		t.Errorf("a hidden link keeps its target: %+v", r)
	}
	if _, ok := rows["cat:11"]; ok {
		t.Errorf("sub-categories move with their parent and have no row of their own in the editor")
	}
	off := map[string]bool{}
	for _, r := range edit.Off {
		off[r.Key] = r.Off
	}
	if !off["app:maps"] || off["app:notes"] {
		t.Errorf("the tray lists the apps turned off, and only those: %v", off)
	}
}

func TestSidebar_EditorDataReachesOnlyTheOwner(t *testing.T) {
	cc := navTestContext(hiddenTestItems(), campaigns.RoleOwner, true, false)
	in := navInputsFor(cc, navTestTypes(), nil, navTestEnabled(), navTestSystem)
	edit := buildNavEdit(in)
	render := func(role int, viewingAsPlayer bool) string {
		ctx := navTestLayoutCtx(viewNavSections(cc, in, role >= 3, nil), role)
		ctx = layouts.SetViewingAsPlayer(ctx, viewingAsPlayer)
		ctx = layouts.SetNavEdit(ctx, edit) // even if it were set, only an owner's page carries it
		var buf bytes.Buffer
		if err := layouts.Sidebar().Render(ctx, &buf); err != nil {
			t.Fatalf("render Sidebar: %v", err)
		}
		return buf.String()
	}
	owner := render(int(campaigns.RoleOwner), false)
	if !strings.Contains(owner, "data-nav-edit=") || !strings.Contains(owner, "Secret Tunnel") {
		t.Fatalf("the owner's sidebar must carry the editor's arrangement")
	}
	for name, html := range map[string]string{
		"player":                  render(int(campaigns.RolePlayer), false),
		"scribe":                  render(int(campaigns.RoleScribe), false),
		"owner viewing as player": render(int(campaigns.RolePlayer), true),
	} {
		if strings.Contains(html, "data-nav-edit") || strings.Contains(html, "data-sidebar-edit-toggle") {
			t.Errorf("%s: the sidebar carries the editor or its pencil", name)
		}
		if strings.Contains(html, "Secret Tunnel") || strings.Contains(html, "&#34;hidden&#34;") {
			t.Errorf("%s: the sidebar leaks a row hidden from players", name)
		}
	}
}

// fakeNavEntities and fakeNavAddons stand in for the entity and addon
// services behind navSectionsSource.
type fakeNavEntities struct{ types []entities.EntityType }

func (f fakeNavEntities) GetEntityTypes(context.Context, string) ([]entities.EntityType, error) {
	return f.types, nil
}

type fakeNavAddons struct{ list []addons.CampaignAddon }

func (f fakeNavAddons) ListForCampaign(context.Context, string) ([]addons.CampaignAddon, error) {
	return f.list, nil
}

func TestNavSectionsSource_OffersOnlyWhatThePlayerSees(t *testing.T) {
	var etypes []entities.EntityType
	for _, st := range navTestTypes() {
		etypes = append(etypes, entities.EntityType{ID: st.ID, Slug: st.Slug, Name: st.Name, NamePlural: st.NamePlural,
			Icon: st.Icon, Color: st.Color, SortOrder: st.SortOrder, ParentTypeID: st.ParentTypeID, Enabled: true})
	}
	var list []addons.CampaignAddon
	for slug := range navTestEnabled() {
		list = append(list, addons.CampaignAddon{AddonSlug: slug, Enabled: true})
	}
	src := &navSectionsSource{entities: fakeNavEntities{types: etypes}, addons: fakeNavAddons{list: list}}
	cc := navTestContext(hiddenTestItems(), campaigns.RolePlayer, true, false)
	secs, err := src.NavSectionsFor(context.Background(), cc)
	if err != nil {
		t.Fatalf("NavSectionsFor: %v", err)
	}
	pinnable := campaigns.PinnableNavKeys(secs)
	for _, hidden := range []string{"app:maps", "cat:2", "link:lnk_1"} {
		if pinnable[hidden] {
			t.Errorf("%s is hidden from players and must not be pinnable", hidden)
		}
	}
	if !pinnable["cat:1"] || !pinnable["app:characters"] {
		t.Errorf("rows the player sees must be pinnable: %v", pinnable)
	}
}

func TestSidebar_OwnPinsReachOnlyTheirMember(t *testing.T) {
	cc := navTestContext(nil, campaigns.RolePlayer, true, false)
	in := navInputsFor(cc, navTestTypes(), nil, navTestEnabled(), navTestSystem)
	render := func(role int, pins []string, viewingAsPlayer bool) string {
		ctx := navTestLayoutCtx(viewNavSections(cc, in, role >= 3, pins), role)
		ctx = layouts.SetViewingAsPlayer(ctx, viewingAsPlayer)
		var buf bytes.Buffer
		if err := layouts.Sidebar().Render(ctx, &buf); err != nil {
			t.Fatalf("render Sidebar: %v", err)
		}
		return buf.String()
	}

	player := render(int(campaigns.RolePlayer), []string{"cat:2"}, false)
	pinned := player[strings.Index(player, `data-nav-section="pinned"`):]
	pinned = pinned[:strings.Index(pinned, `data-nav-section="apps"`)]
	if !strings.Contains(pinned, `data-nav-key="cat:2"`) || !strings.Contains(pinned, `data-nav-pin="cat:2" aria-pressed="true"`) {
		t.Errorf("a player's own pin must sit in Pinned, pressed: %s", pinned)
	}
	if strings.Contains(pinned, `data-nav-pin="app:notes"`) {
		t.Errorf("the campaign's own pins are not the player's to unpin")
	}
	if !strings.Contains(player, `data-nav-pin="cat:1" aria-pressed="false"`) {
		t.Errorf("a row the player sees must offer their pin")
	}
	if !strings.Contains(render(int(campaigns.RoleScribe), nil, false), `data-nav-pin=`) {
		t.Errorf("a scribe pins for themselves too")
	}
	for name, html := range map[string]string{
		"owner":                   render(int(campaigns.RoleOwner), nil, false),
		"owner viewing as player": render(int(campaigns.RolePlayer), nil, true),
		"visitor":                 render(0, nil, false),
	} {
		if strings.Contains(html, "data-nav-pin") {
			t.Errorf("%s: gets member pins, which only a non-owner member has", name)
		}
	}
}

func TestSidebar_HiddenLegacyHeadingReachesNobody(t *testing.T) {
	items := []campaigns.SidebarItem{
		{Type: "section", ID: "sec_party", Label: "The party", Visible: true},
		{Type: "section", ID: "sec_lair", Label: "Villain lair (spoilers)", Visible: false},
		{Type: "link", ID: "lnk_map", Label: "Lair map", URL: "/campaigns/camp-1/lair", Visible: true},
	}
	for _, v := range []struct {
		who       string
		role      campaigns.Role
		member    bool
		anonymous bool
	}{
		{"player", campaigns.RolePlayer, true, false},
		{"scribe", campaigns.RoleScribe, true, false},
		{"public visitor", campaigns.RoleNone, false, true},
		{"owner", campaigns.RoleOwner, true, false},
	} {
		cc := navTestContext(items, v.role, v.member, v.anonymous)
		in := navInputsFor(cc, navTestTypes(), nil, navTestEnabled(), navTestSystem)
		owner := v.role >= campaigns.RoleOwner
		ctx := navTestLayoutCtx(viewNavSections(cc, in, owner, nil), int(v.role))
		if owner {
			ctx = layouts.SetNavEdit(ctx, buildNavEdit(in))
		}
		var buf bytes.Buffer
		if err := layouts.Sidebar().Render(ctx, &buf); err != nil {
			t.Fatalf("%s: render Sidebar: %v", v.who, err)
		}
		html := buf.String()
		if strings.Contains(html, "Villain lair") || strings.Contains(html, "sec_lair") {
			t.Errorf("%s: the sidebar (or the editor's data) carries the hidden heading", v.who)
		}
		if !strings.Contains(html, "Lair map") {
			t.Errorf("%s: the row after the hidden heading must stay, under the heading before it", v.who)
		}
	}
}

// TestMarkEmptyApps flags only the named apps.
func TestMarkEmptyApps(t *testing.T) {
	apps := []campaigns.NavApp{{Slug: calendar.PluginSlug}, {Slug: "forge"}}
	markEmptyApps(apps, map[string]bool{calendar.PluginSlug: true})
	if !apps[0].Empty || apps[1].Empty {
		t.Errorf("Empty = %v, %v; want true, false", apps[0].Empty, apps[1].Empty)
	}
}

// TestSidebarTypesFrom_LeavesOutDisabledTypes pins that a disabled category,
// such as a system's Heroes left empty after its pages moved into
// Characters, gets no sidebar row while every enabled one keeps its own.
func TestSidebarTypesFrom_LeavesOutDisabledTypes(t *testing.T) {
	chars := 1
	tests := []struct {
		name  string
		types []entities.EntityType
		want  []int
	}{
		{"disabled sub-category dropped", []entities.EntityType{
			{ID: 1, Name: "Character", Enabled: true},
			{ID: 2, Name: "Hero", Enabled: false, ParentTypeID: &chars},
			{ID: 3, Name: "Location", Enabled: true},
		}, []int{1, 3}},
		{"all enabled", []entities.EntityType{{ID: 1, Enabled: true}, {ID: 2, Enabled: true, ParentTypeID: &chars}}, []int{1, 2}},
		{"none", nil, []int{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := []int{}
			for _, st := range sidebarTypesFrom(tc.types) {
				got = append(got, st.ID)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// navTestAddonIDs gives every addon behind the catalog an id, except
// Crafting's own, so one app is not installed and cannot be turned on from
// the drawer.
func navTestAddonIDs() map[string]int {
	ids := map[string]int{}
	for _, d := range navAppCatalog {
		for _, a := range append(append([]string{}, d.addons...), d.needs...) {
			if _, ok := ids[a]; !ok && a != crafting.AddonSlug {
				ids[a] = len(ids) + 1
			}
		}
	}
	return ids
}

// navTestAddonOf is the first addon of the catalog app with this key.
func navTestAddonOf(key string) string {
	for _, d := range navAppCatalog {
		if campaigns.NavAppKey(d.slug) == key && len(d.addons) > 0 {
			return d.addons[0]
		}
	}
	return ""
}

// drawerTiles flattens a drawer to key → tile.
func drawerTiles(v *layouts.NavDrawerView) map[string]layouts.NavDrawerTile {
	out := map[string]layouts.NavDrawerTile{}
	for _, g := range v.Groups {
		for _, t := range g.Tiles {
			out[t.Key] = t
		}
	}
	return out
}

func TestBuildNavDrawer_ListsWhatTheViewerMayOpen(t *testing.T) {
	items := []campaigns.SidebarItem{
		{Type: "app", Slug: "maps", Section: "drawer", Visible: false},
		{Type: "app", Slug: "characters", Section: "drawer", Visible: true},
	}
	ids := navTestAddonIDs()
	draw := func(role campaigns.Role, owner bool, pins []string) *layouts.NavDrawerView {
		cc := navTestContext(items, role, true, false)
		in := navInputsFor(cc, navTestTypes(), nil, navTestEnabled(), navTestSystem)
		viewer := campaigns.NavViewer{Owner: owner, Access: navAccessFor(cc), Pins: pins}
		secs := campaigns.ViewNav(in.layout, in.apps, in.cats, viewer)
		return buildNavDrawer(in, secs, campaigns.NavDrawerRows(in.layout, in.apps, viewer), owner, ids)
	}

	owner := draw(campaigns.RoleOwner, true, nil)
	tiles := drawerTiles(owner)
	if tiles["app:maps"].InSidebar || !tiles["app:maps"].Hidden {
		t.Errorf("the owner's Maps tile = %+v: in the drawer only, hidden from players", tiles["app:maps"])
	}
	// An arranged sidebar puts every app not stored elsewhere in Apps.
	if n := tiles["app:notes"]; !n.InSidebar || n.Pinned {
		t.Errorf("Journal is in the sidebar's Apps: %+v", n)
	}
	if !reflect.DeepEqual(tiles["app:maps"].TurnOff, []int{ids[navTestAddonOf("app:maps")]}) {
		t.Errorf("Maps turns off with its own addon: %v", tiles["app:maps"].TurnOff)
	}
	var off []string
	for _, o := range owner.Off {
		off = append(off, o.Key)
	}
	if !reflect.DeepEqual(off, []string{"app:armory", "app:crafting", "app:decks", "app:cutscenes", "app:timeline"}) {
		t.Errorf("the owner's turned-off apps = %v", off)
	}
	for _, o := range owner.Off {
		if o.Key == "app:crafting" && o.TurnOn != nil {
			t.Errorf("Crafting's own addon is not on this site, so the drawer cannot turn it on: %v", o.TurnOn)
		}
		if o.Key == "app:armory" && !reflect.DeepEqual(o.TurnOn, []int{ids[navTestAddonOf("app:armory")]}) {
			t.Errorf("Armory turns on with its addon: %v", o.TurnOn)
		}
	}
	var groups []string
	for _, g := range owner.Groups {
		groups = append(groups, g.ID)
	}
	if !reflect.DeepEqual(groups, []string{"table", "world", "make"}) {
		t.Errorf("groups = %v: empty groups are left out", groups)
	}
	if h := tiles["app:homebrew"]; h.URL != "/campaigns/camp-1/homebrew" || h.TurnOff != nil {
		t.Errorf("the Homebrew tile = %+v: open to the owner, with nothing to turn off", h)
	}

	player := draw(campaigns.RolePlayer, false, nil)
	pt := drawerTiles(player)
	if _, ok := pt["app:maps"]; ok {
		t.Errorf("Maps is hidden from players; a player's drawer must not list it")
	}
	if _, ok := pt["app:homebrew"]; ok {
		t.Errorf("the Workshop turns players away, so their drawer must not list it")
	}
	if len(player.Off) != 0 {
		t.Errorf("a player never sees the turned-off apps")
	}
	for k, tile := range pt {
		if tile.TurnOn != nil || tile.TurnOff != nil || tile.Hidden {
			t.Errorf("%s: a player's tile carries the owner's switches or marks: %+v", k, tile)
		}
	}
	if pt["app:characters"].InSidebar {
		t.Errorf("Characters is in the drawer only")
	}

	pinned := drawerTiles(draw(campaigns.RolePlayer, false, []string{"app:characters"}))
	if c := pinned["app:characters"]; !c.InSidebar || !c.Pinned || !c.Personal {
		t.Errorf("a player's own pin from the drawer puts it in their Pinned: %+v", c)
	}
}

func TestSidebar_DrawerSwitchesReachOnlyTheOwner(t *testing.T) {
	cc := navTestContext(nil, campaigns.RoleOwner, true, false)
	in := navInputsFor(cc, navTestTypes(), nil, navTestEnabled(), navTestSystem)
	ids := navTestAddonIDs()
	render := func(role int, owner bool) string {
		viewer := campaigns.NavViewer{Owner: owner, Access: campaigns.NavAccessMember}
		secs := campaigns.ViewNav(in.layout, in.apps, in.cats, viewer)
		ctx := navTestLayoutCtx(navSectionViews(secs), role)
		ctx = layouts.SetNavDrawer(ctx, buildNavDrawer(in, secs, nil, owner, ids))
		var buf bytes.Buffer
		if err := layouts.AppDrawer().Render(ctx, &buf); err != nil {
			t.Fatalf("render AppDrawer: %v", err)
		}
		return buf.String()
	}
	owner := render(int(campaigns.RoleOwner), true)
	if !strings.Contains(owner, `id="app-drawer"`) || !strings.Contains(owner, "data-apd-off-ids") || !strings.Contains(owner, "Turned off") {
		t.Fatalf("the owner's drawer must carry its switches:\n%s", owner)
	}
	player := render(int(campaigns.RolePlayer), false)
	if !strings.Contains(player, `id="app-drawer"`) {
		t.Fatalf("a player gets the drawer too")
	}
	if strings.Contains(player, "data-apd-off-ids") || strings.Contains(player, "data-apd-on-ids") || strings.Contains(player, "Turned off") || strings.Contains(player, "data-apd-owner") {
		t.Errorf("a player's drawer carries the owner's switches")
	}
}

// Card decks is a Director's page: its sidebar row is offered to the owner and
// a co-Director with the add-on on, never to a player or a scribe, who would
// only be told the page is not there.
func TestNavAccessFor_CardDecksIsForDirectors(t *testing.T) {
	enabled := navTestEnabled()
	enabled[decks.AddonSlug] = true
	rows := func(cc *campaigns.CampaignContext) map[string]layouts.NavRowView {
		in := navInputsFor(cc, navTestTypes(), nil, enabled, navTestSystem)
		viewer := campaigns.NavViewer{Owner: cc.IsMember && cc.MemberRole >= campaigns.RoleOwner, Access: navAccessFor(cc)}
		return rowsByKey(navSectionViews(campaigns.ViewNav(in.layout, in.apps, in.cats, viewer)))
	}
	owner := navTestContext(nil, campaigns.RoleOwner, true, false)
	granted := navTestContext(nil, campaigns.RolePlayer, true, false)
	granted.IsDmGranted = true
	scribe := navTestContext(nil, campaigns.RoleScribe, true, false)
	player := navTestContext(nil, campaigns.RolePlayer, true, false)
	if _, ok := rows(owner)["app:decks"]; !ok {
		t.Error("the owner's sidebar lists Card decks")
	}
	if _, ok := rows(granted)["app:decks"]; !ok {
		t.Error("a co-Director's sidebar lists Card decks")
	}
	for name, cc := range map[string]*campaigns.CampaignContext{"scribe": scribe, "player": player} {
		if _, ok := rows(cc)["app:decks"]; ok {
			t.Errorf("a %s is never offered Card decks", name)
		}
	}
	off := navTestEnabled()
	if _, ok := rowsByKeyFor(owner, off)["app:decks"]; ok {
		t.Error("with the add-on off the row is not offered")
	}
}

func rowsByKeyFor(cc *campaigns.CampaignContext, enabled map[string]bool) map[string]layouts.NavRowView {
	in := navInputsFor(cc, navTestTypes(), nil, enabled, navTestSystem)
	viewer := campaigns.NavViewer{Owner: true, Access: navAccessFor(cc)}
	return rowsByKey(navSectionViews(campaigns.ViewNav(in.layout, in.apps, in.cats, viewer)))
}

// The logbook is Game nights' second page: a sidebar arranged before it
// existed gains it at the end of Apps, its page lights its row, and only Game
// nights' own tile carries the switch both share.
func TestSidebar_LogbookRow(t *testing.T) {
	items := []campaigns.SidebarItem{
		{Type: "app", Slug: "sessions", Section: "pinned", Visible: true},
		{Type: "app", Slug: "maps", Section: "apps", Visible: true},
	}
	cc := navTestContext(items, campaigns.RoleOwner, true, false)
	in := navInputsFor(cc, navTestTypes(), nil, navTestEnabled(), navTestSystem)
	var apps []string
	for _, s := range in.layout.Sections {
		if s.ID == campaigns.NavSectionApps {
			for _, it := range s.Items {
				apps = append(apps, it.Key)
			}
		}
	}
	if len(apps) < 2 || apps[0] != "app:maps" || !slices.Contains(apps, "app:logbook") {
		t.Errorf("an arranged sidebar's Apps = %v", apps)
	}

	ctx := navTestLayoutCtx(viewNavSections(cc, in, true, nil), int(campaigns.RoleOwner))
	ctx = layouts.SetActivePath(ctx, "/campaigns/camp-1/logbook")
	ctx = layouts.ResolveNavState(ctx)
	if !layouts.NavIsCurrent(ctx, "app:logbook") || layouts.NavIsCurrent(ctx, "app:sessions") {
		t.Errorf("the logbook page must light its own row and no other")
	}

	viewer := campaigns.NavViewer{Owner: true, Access: navAccessFor(cc)}
	secs := campaigns.ViewNav(in.layout, in.apps, in.cats, viewer)
	tiles := drawerTiles(buildNavDrawer(in, secs, campaigns.NavDrawerRows(in.layout, in.apps, viewer), true, navTestAddonIDs()))
	if len(tiles["app:logbook"].TurnOff) != 0 || len(tiles["app:sessions"].TurnOff) == 0 {
		t.Errorf("TurnOff: logbook %v, game nights %v", tiles["app:logbook"].TurnOff, tiles["app:sessions"].TurnOff)
	}
}
