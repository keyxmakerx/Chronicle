package systems

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

const libGlossary = `[
 {"slug":"bleeding","name":"Bleeding","summary":"Lose Stamina.","description":"Lose Stamina each turn. See {@condition slowed}.","properties":{"category":"condition"}},
 {"slug":"slowed","name":"Slowed","summary":"Speed drops to 2.","description":"Speed drops to 2.","properties":{"category":"condition"}},
 {"slug":"save-ends","name":"Save Ends","summary":"Roll to end it.","description":"Roll at the end of each turn.","properties":{"category":"duration"}},
 {"slug":"trap-lore","name":"Trap Lore","summary":"Only Directors know.","description":"Only Directors know.","properties":{"category":"secret"}}
]`

const libAbilities = `[
 {"slug":"hemorrhage","name":"Hemorrhage","summary":"Cut.","properties":{"class":"Fury","level":3,"cost":"5 Ferocity","effect":"The target is {@condition bleeding|bleeds} {@duration save-ends}."}},
 {"slug":"slow-hex","name":"Slow Hex","summary":"Hex.","properties":{"class":"Null","level":1,"effect":"{@condition SLOWED|slows} and {@condition  slowed }","secret":"if it fails, {@condition bleeding}"}},
 {"slug":"plain","name":"Plain","summary":"Nothing here.","properties":{"effect":"{@condition unknown-word} and {@combat echelon}"}}
]`

const libMonsters = `[
 {"slug":"goblin","name":"Goblin","summary":"Small.","properties":{"organization":"Minion","level":1,"traits":[{"name":"Bite","description":"{@condition bleeding}"}]}}
]`

func libFiles() map[string]string {
	return map[string]string{
		"book/book.yaml": "title: Rulebook\nglossary: rules-glossary.json\nparts:\n  - title: Player's book\n    chapters: [combat]\n",
		"book/chapters/combat.yaml": `title: Combat
pages:
  - title: Basics
    blocks:
      - text: Hits happen. A [[Save Ends]] roll ends some effects.
  - title: Conditions
    blocks:
      - type: flaps
        items:
          - entry: rules-glossary/bleeding
            title: Bleeding
            text: Lose Stamina.
`,
		"data/rules-glossary.json": libGlossary,
		"data/abilities.json":      libAbilities,
		"data/monsters.json":       libMonsters,
	}
}

func libManifest() *SystemManifest {
	return &SystemManifest{ID: "customds", Name: "Draw Steel",
		Categories: []CategoryDef{
			{Slug: "abilities", Name: "Abilities", Fields: []FieldDef{{Key: "class"}, {Key: "secret", GMOnly: true}}},
			{Slug: "monsters", Name: "Monsters", Director: true},
			{Slug: "rules-glossary", Name: "Rules Glossary"},
		},
		DirectorData: []string{"secret.json"},
	}
}

func libDir(t *testing.T) string {
	t.Helper()
	return writeBook(t, libFiles())
}

func TestScanItemRefs(t *testing.T) {
	tests := []struct {
		name      string
		item      ReferenceItem
		gm        []string
		open, all []string
	}{
		{"words and slug are one key", ReferenceItem{Description: "{@duration Save Ends} then {@duration save-ends}"}, nil,
			[]string{"save-ends"}, []string{"save-ends"}},
		{"shown form names the term, not the shown words", ReferenceItem{Summary: "{@condition bleeding|bleeds}"}, nil,
			[]string{"bleeding"}, []string{"bleeding"}},
		{"case and padding are ignored", ReferenceItem{Description: "{@condition SLOWED|x} {@condition  slowed }"}, nil,
			[]string{"slowed"}, []string{"slowed"}},
		{"nested values are read", ReferenceItem{Properties: map[string]any{"traits": []any{map[string]any{"d": "{@condition prone}"}}}}, nil,
			[]string{"prone"}, []string{"prone"}},
		{"a Director-only field counts only for Directors", ReferenceItem{Properties: map[string]any{"effect": "{@condition prone}", "secret": "{@condition bleeding}"}},
			[]string{"secret"}, []string{"prone"}, []string{"prone", "bleeding"}},
		{"plain text names nothing", ReferenceItem{Description: "bleeding and {slowed}"}, nil, nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ie := &indexEntries{}
			for _, k := range tc.gm {
				ie.fields = append(ie.fields, FieldDef{Key: k, GMOnly: true})
			}
			got := scanItemRefs(tc.item, ie)
			if !reflect.DeepEqual(got.open, tc.open) || !reflect.DeepEqual(got.all, tc.all) {
				t.Errorf("open=%v all=%v, want open=%v all=%v", got.open, got.all, tc.open, tc.all)
			}
		})
	}
}

func TestLibraryTermIndex_NameWinsSlugClash(t *testing.T) {
	rules := []libraryRule{
		{slug: "slow", e: glossaryEntry{Name: "Slow Down"}},
		{slug: "x", e: glossaryEntry{Name: "Slow"}},
	}
	idx := libraryTermIndex(rules)
	if idx["slow"] != 1 || idx["slow-down"] != 0 || idx["x"] != 1 {
		t.Errorf("index = %v", idx)
	}
}

func TestBuildLibrary(t *testing.T) {
	counts := func(l *library) map[string]int {
		out := map[string]int{}
		for _, k := range l.kinds {
			for _, e := range k.Entries {
				out[k.Slug+"/"+e.Slug] = e.Count
			}
		}
		return out
	}
	tests := []struct {
		name     string
		director bool
		want     map[string]int
		kinds    []string
	}{
		// Hemorrhage and the goblin name bleeding; Slow Hex's Director-only
		// field does too, but only for a Director.
		{"director", true, map[string]int{"condition/bleeding": 3, "condition/slowed": 1, "duration/save-ends": 1, "secret/trap-lore": 0},
			[]string{"condition", "duration", "secret"}},
		{"player", false, map[string]int{"condition/bleeding": 1, "condition/slowed": 1, "duration/save-ends": 1},
			[]string{"condition", "duration"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l, err := buildLibrary(libraryInput{sysDir: libDir(t), manifest: libManifest(), director: tc.director})
			if err != nil {
				t.Fatalf("buildLibrary: %v", err)
			}
			if got := counts(l); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("counts = %v, want %v", got, tc.want)
			}
			var kinds []string
			for _, k := range l.kinds {
				kinds = append(kinds, k.Slug)
			}
			if !reflect.DeepEqual(kinds, tc.kinds) {
				t.Errorf("kinds = %v, want %v", kinds, tc.kinds)
			}
		})
	}
}

func TestBuildLibrary_UsedByGroups(t *testing.T) {
	l, err := buildLibrary(libraryInput{sysDir: libDir(t), manifest: libManifest(), director: true})
	if err != nil {
		t.Fatal(err)
	}
	i, ok := l.find("condition", "bleeding")
	if !ok {
		t.Fatal("no bleeding")
	}
	d := l.detail(i)
	var got []string
	for _, g := range d.UsedBy {
		for _, it := range g.Items {
			got = append(got, g.Category+":"+it.Name+":"+it.Meta)
		}
	}
	want := []string{"abilities:Hemorrhage:Fury · level 3 · 5 Ferocity", "abilities:Slow Hex:Null · level 1", "monsters:Goblin:Minion · level 1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("used by = %v, want %v", got, want)
	}
	if d.Entry.Text != "Lose Stamina each turn. See [[slowed|slowed]]." {
		t.Errorf("text = %q", d.Entry.Text)
	}
	if d.UsedBy[0].Label != "Abilities" || d.UsedBy[0].Count != 2 {
		t.Errorf("first group = %+v", d.UsedBy[0])
	}
}

func TestBuildLibrary_CacheIsReusedAndFollowsTheFile(t *testing.T) {
	// Start from an empty file cache: files other tests left there count
	// toward its bound, and an eviction would look like a missed hit.
	bookIndexCache.Lock()
	bookIndexCache.m = map[string]bookIndexCacheEntry{}
	bookIndexCache.Unlock()
	dir := libDir(t)
	in := libraryInput{sysDir: dir, manifest: libManifest(), director: true}
	if _, err := buildLibrary(in); err != nil {
		t.Fatal(err)
	}
	before := indexFileParses.Load()
	if _, err := buildLibrary(in); err != nil {
		t.Fatal(err)
	}
	if n := indexFileParses.Load() - before; n != 0 {
		t.Errorf("second build parsed %d files, want 0", n)
	}
	// A package update changes the file: the counts follow it.
	p := filepath.Join(dir, "data", "abilities.json")
	if err := os.WriteFile(p, []byte(`[{"slug":"x","name":"X","properties":{"effect":"{@condition slowed}"}}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := buildLibrary(in)
	if err != nil {
		t.Fatal(err)
	}
	i, _ := l.find("condition", "slowed")
	if l.total(i) != 1 {
		t.Errorf("slowed count after update = %d, want 1", l.total(i))
	}
}

func TestBookPlace(t *testing.T) {
	dir := libDir(t)
	b, err := LoadBook(dir, libManifest())
	if err != nil {
		t.Fatal(err)
	}
	rules, glossCat, err := libraryRules(dir, libManifest(), true)
	if err != nil {
		t.Fatal(err)
	}
	if glossCat != "rules-glossary" {
		t.Fatalf("glossCat = %q", glossCat)
	}
	byslug := map[string]libraryRule{}
	for _, r := range rules {
		byslug[r.slug] = r
	}
	tests := []struct {
		slug string
		want *LibraryPlace
	}{
		{"bleeding", &LibraryPlace{Chapter: "combat", ChapterTitle: "Combat", Page: 1, PageTitle: "Conditions"}},
		{"save-ends", &LibraryPlace{Chapter: "combat", ChapterTitle: "Combat", Page: 0, PageTitle: "Basics"}},
		{"slowed", nil},
	}
	for _, tc := range tests {
		t.Run(tc.slug, func(t *testing.T) {
			got := bookPlace(b, glossCat, byslug[tc.slug], func() (*indexEntries, error) { return nil, nil })
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("place = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// libHarness serves the library routes over a fixture package installed as
// the campaign's own system.
func libHarness(t *testing.T) *echo.Echo { return libHarnessWith(t, nil) }

// libHarnessWith is libHarness with the lookup of campaign pages that link a
// rule wired in.
func libHarnessWith(t *testing.T, pages RulePageLinks) *echo.Echo {
	t.Helper()
	base := writeBook(t, nil)
	sysDir := filepath.Join(base, testCampaign)
	for name, body := range libFiles() {
		p := filepath.Join(sysDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m := libManifest()
	mgr := &CampaignSystemManager{
		baseDir:   base,
		modules:   map[string]*GenericSystem{testCampaign: {manifest: m}},
		manifests: map[string]*SystemManifest{testCampaign: m},
	}
	h := NewSystemHandler()
	h.SetCampaignSystems(mgr)
	if pages != nil {
		h.SetRulePageLinks(pages)
	}
	e := echo.New()
	e.HTTPErrorHandler = func(c *echo.Context, err error) {
		_ = c.JSON(apperror.SafeCode(err), map[string]string{"error": apperror.SafeMessage(err)})
	}
	mg := e.Group("/campaigns/:id/systems/:mod", func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			cc := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: c.Param("id"), Name: "Test"}}
			switch c.Request().Header.Get("X-Test-Role") {
			case "owner":
				cc.MemberRole = campaigns.RoleOwner
			case "player":
				cc.MemberRole = campaigns.RolePlayer
			}
			c.Set("campaign_context", cc)
			return next(c)
		}
	})
	mg.GET("/book/library", h.BookLibraryAPI)
	mg.GET("/book/library/find", h.BookLibraryFindAPI)
	mg.GET("/book/library/:cat/:slug", h.BookLibraryEntryAPI)
	mg.GET("/book/library/:cat/:slug/preview", h.BookLibraryPreviewAPI)
	return e
}

func libGet(e *echo.Echo, role, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/campaigns/"+testCampaign+"/systems/customds/book/library"+path, nil)
	req.Header.Set("X-Test-Role", role)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestBookLibraryAPI_Access(t *testing.T) {
	e := libHarness(t)
	tests := []struct {
		name, role, path string
		status           int
		has, hasNot      []string
	}{
		{"director lists the secret kind", "owner", "", 200, []string{`"slug":"secret"`, `"Bleeding"`}, nil},
		{"player never lists it", "player", "", 200, []string{`"Bleeding"`}, []string{"secret", "Trap Lore", "Only Directors"}},
		{"player may read a public rule", "player", "/condition/bleeding", 200, []string{`"count":1`, `"Hemorrhage"`, `"chapterTitle":"Combat"`}, []string{"Goblin", "monsters"}},
		{"director sees the Director-only uses", "owner", "/condition/bleeding", 200, []string{"Goblin", "Slow Hex"}, nil},
		{"player is told a Director-only rule is not there", "player", "/secret/trap-lore", 404, nil, []string{"Only Directors"}},
		{"director reads it", "owner", "/secret/trap-lore", 200, []string{"Only Directors"}, nil},
		{"unknown rule", "owner", "/condition/nope", 404, nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := libGet(e, tc.role, tc.path)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
			}
			body := rec.Body.String()
			for _, s := range tc.has {
				if !strings.Contains(body, s) {
					t.Errorf("body lacks %q: %s", s, body)
				}
			}
			for _, s := range tc.hasNot {
				if strings.Contains(body, s) {
					t.Errorf("body has %q: %s", s, body)
				}
			}
		})
	}
	var list struct {
		Kinds []LibraryKind `json:"kinds"`
	}
	if err := json.Unmarshal(libGet(e, "player", "").Body.Bytes(), &list); err != nil || len(list.Kinds) != 2 {
		t.Errorf("player kinds = %+v, err %v", list.Kinds, err)
	}
}

func TestBookLibraryFindAndPreview(t *testing.T) {
	e := libHarness(t)
	root := "/campaigns/" + testCampaign + "/systems/customds"
	tests := []struct {
		name, role, path string
		status           int
		has, hasNot      []string
	}{
		{"name match carries kind and both addresses", "player", "/find?q=bleed", 200,
			[]string{`"name":"Bleeding"`, `"type_name":"Condition"`, `"url":"` + root + `#library__condition__bleeding"`, `"preview":"` + root + `/book/library/condition/bleeding/preview"`, `"same":"` + root + `/rules-glossary/bleeding"`}, nil},
		{"match is case blind", "player", "/find?q=SLOW", 200, []string{`"Slowed"`}, nil},
		{"one letter finds nothing", "player", "/find?q=b", 200, []string{`"results":[]`}, []string{"Bleeding"}},
		{"nothing matching", "player", "/find?q=zzzz", 200, []string{`"results":[]`}, nil},
		{"player is never offered a Director-only rule", "player", "/find?q=trap", 200, []string{`"results":[]`}, []string{"Trap Lore"}},
		{"director is", "owner", "/find?q=trap", 200, []string{`"Trap Lore"`, `"type_name":"Secret"`}, nil},
		{"someone with no role is sliced like a player", "", "/find?q=trap", 200, []string{`"results":[]`}, []string{"Trap Lore"}},
		{"preview has the card's fields", "player", "/condition/bleeding/preview", 200,
			[]string{`"name":"Bleeding"`, `"type_name":"Condition"`, `"entry_excerpt":"Lose Stamina each turn. See slowed."`, `"label":"In the book"`, `"value":"Combat`, `"attributes":[`, `"is_private":false`, `"link_label":"Open in Rules"`}, []string{"{@"}},
		{"preview of a rule the book never treats has no attributes", "player", "/condition/slowed/preview", 200, []string{`"attributes":[]`}, nil},
		{"player cannot preview a Director-only rule", "player", "/secret/trap-lore/preview", 404, nil, []string{"Only Directors"}},
		{"director can", "owner", "/secret/trap-lore/preview", 200, []string{"Only Directors"}, nil},
		{"unknown rule", "owner", "/condition/nope/preview", 404, nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := libGet(e, tc.role, tc.path)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
			}
			body := rec.Body.String()
			for _, s := range tc.has {
				if !strings.Contains(body, s) {
					t.Errorf("body lacks %q: %s", s, body)
				}
			}
			for _, s := range tc.hasNot {
				if strings.Contains(body, s) {
					t.Errorf("body has %q: %s", s, body)
				}
			}
		})
	}
}

func TestLibrarySearch_RanksPrefixFirstAndCaps(t *testing.T) {
	l := &library{}
	for _, n := range []string{"Slowed", "Unslowed", "Slow Hex", "A", "B", "C", "D", "E", "Slowpoke"} {
		l.rules = append(l.rules, libraryRule{e: glossaryEntry{Name: n}, slug: strings.ToLower(n), cat: "condition"})
	}
	got := l.search("slow", "/r")
	var names []string
	for _, h := range got {
		names = append(names, h.Name)
	}
	if want := "Slow Hex,Slowed,Slowpoke,Unslowed"; strings.Join(names, ",") != want {
		t.Errorf("order = %v, want %s", names, want)
	}
	for i := 0; i < 10; i++ {
		l.rules = append(l.rules, libraryRule{e: glossaryEntry{Name: "Slow" + string(rune('a'+i))}, slug: "s" + string(rune('a'+i)), cat: "condition"})
	}
	if n := len(l.search("slow", "/r")); n != maxLibraryHits {
		t.Errorf("hits = %d, want the cap %d", n, maxLibraryHits)
	}
}

// stubRulePages answers as the entities plugin would: a page marked
// directorOnly is returned only to a reader whose role reaches the owner's.
type stubRulePages struct {
	pages []stubRulePage
	more  bool
	err   error
	got   struct {
		campaign string
		hrefs    []string
		role     int
		secrets  bool
		limit    int
		calls    int
	}
}

type stubRulePage struct {
	RulePage
	directorOnly bool
}

func (s *stubRulePages) PagesLinkingRule(_ context.Context, campaignID string, hrefs []string, r RulesReader, seesSecrets bool, limit int) ([]RulePage, bool, error) {
	s.got.calls++
	s.got.campaign, s.got.hrefs, s.got.role, s.got.secrets, s.got.limit = campaignID, hrefs, r.Role, seesSecrets, limit
	var out []RulePage
	for _, p := range s.pages {
		if p.directorOnly && r.Role < int(campaigns.RoleOwner) {
			continue
		}
		out = append(out, p.RulePage)
	}
	return out, s.more, s.err
}

func TestBookLibraryEntryAPI_YourPages(t *testing.T) {
	root := "/campaigns/" + testCampaign + "/systems/customds"
	open := stubRulePage{RulePage: RulePage{ID: "p-open", Name: "Ambush at Gull Rock", TypeName: "Location"}}
	secret := stubRulePage{RulePage: RulePage{ID: "p-dm", Name: "Director Notes", TypeName: "Note"}, directorOnly: true}
	tests := []struct {
		name, role, path string
		pages            []stubRulePage
		more             bool
		err              error
		wantTab          bool
		has, hasNot      []string
		wantRole         int
		wantSecrets      bool
	}{
		{"owner sees both pages, first in the list", "owner", "/condition/bleeding", []stubRulePage{open, secret}, false, nil, true,
			[]string{`"category":"your_pages"`, `"label":"Your pages"`, `"count":2`, `"url":"/campaigns/camp-1/entities/p-open"`, "Director Notes", `"meta":"Location"`}, nil, int(campaigns.RoleOwner), true},
		{"player never gets the Director-only page", "player", "/condition/bleeding", []stubRulePage{open, secret}, false, nil, true,
			[]string{"Ambush at Gull Rock", `"count":1`}, []string{"Director Notes", "p-dm"}, int(campaigns.RolePlayer), false},
		{"a Director previewing as a player gets the player's list", "owner", "/condition/bleeding?view=player", []stubRulePage{open, secret}, false, nil, true,
			[]string{"Ambush at Gull Rock"}, []string{"Director Notes", "p-dm"}, int(campaigns.RolePlayer), false},
		{"no page, no tab", "player", "/condition/bleeding", []stubRulePage{secret}, false, nil, false,
			nil, []string{"your_pages", "Your pages"}, int(campaigns.RolePlayer), false},
		{"a cut-short list says so", "owner", "/condition/bleeding", []stubRulePage{open}, true, nil, true,
			[]string{`"more":true`}, nil, int(campaigns.RoleOwner), true},
		{"a failed lookup leaves the package data", "owner", "/condition/bleeding", []stubRulePage{open}, false, errors.New("db down"), false,
			[]string{"Hemorrhage"}, []string{"your_pages"}, int(campaigns.RoleOwner), true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := &stubRulePages{pages: tc.pages, more: tc.more, err: tc.err}
			e := libHarnessWith(t, stub)
			rec := libGet(e, tc.role, tc.path)
			if rec.Code != 200 {
				t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
			}
			body := rec.Body.String()
			for _, s := range tc.has {
				if !strings.Contains(body, s) {
					t.Errorf("body lacks %q: %s", s, body)
				}
			}
			for _, s := range tc.hasNot {
				if strings.Contains(body, s) {
					t.Errorf("body has %q: %s", s, body)
				}
			}
			if stub.got.role != tc.wantRole || stub.got.secrets != tc.wantSecrets {
				t.Errorf("reader = role %d secrets %v, want %d %v", stub.got.role, stub.got.secrets, tc.wantRole, tc.wantSecrets)
			}
			if stub.got.campaign != testCampaign || stub.got.limit != yourPagesLimit {
				t.Errorf("asked %q limit %d", stub.got.campaign, stub.got.limit)
			}
			want := []string{root + "#library__condition__bleeding", root + "#library/condition/bleeding"}
			if !reflect.DeepEqual(stub.got.hrefs, want) {
				t.Errorf("hrefs = %v, want %v", stub.got.hrefs, want)
			}
			var out LibraryDetail
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
			if tc.wantTab && (len(out.UsedBy) == 0 || out.UsedBy[0].Category != YourPagesCategory) {
				t.Errorf("Your pages is not the first group: %+v", out.UsedBy)
			}
		})
	}

	t.Run("only the per-rule request asks", func(t *testing.T) {
		stub := &stubRulePages{pages: []stubRulePage{open}}
		e := libHarnessWith(t, stub)
		libGet(e, "owner", "")
		libGet(e, "owner", "/find?q=bleed")
		libGet(e, "owner", "/condition/bleeding/preview")
		if stub.got.calls != 0 {
			t.Errorf("the list, find and preview made %d page lookups", stub.got.calls)
		}
		libGet(e, "owner", "/condition/bleeding")
		if stub.got.calls != 1 {
			t.Errorf("the rule request made %d page lookups, want 1", stub.got.calls)
		}
	})
}
