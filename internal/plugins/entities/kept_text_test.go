package entities

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

const (
	keptWords = "KEPTWORDS"
	dmOnly    = `"config":{"visibility":"dm_only"}`
)

// keptLayout is a one-column layout holding blocks, given as stored JSON.
func keptLayout(t *testing.T, blocks string) EntityTypeLayout {
	t.Helper()
	var l EntityTypeLayout
	if err := json.Unmarshal([]byte(`{"rows":[{"id":"r","columns":[{"id":"c","width":12,"blocks":[`+blocks+`]}]}]}`), &l); err != nil {
		t.Fatal(err)
	}
	return l
}

var (
	entryForAll   = `{"id":"b1","type":"entry"}`
	entryForDM    = `{"id":"b2","type":"entry",` + dmOnly + `}`
	entryInDMArea = `{"id":"box","type":"two_column","config":{"visibility":"dm_only","left":[{"id":"b3","type":"entry"}],"right":[]}}`
)

func TestBlockKeptFromPlayers(t *testing.T) {
	for _, tt := range []struct {
		name, blocks string
		want         bool
	}{
		{"shown to everyone", entryForAll, false},
		{"for the Director", entryForDM, true},
		{"inside an area for the Director", entryInDMArea, true},
		{"for the Director and for everyone", entryForDM + "," + entryForAll, false},
		{"for the Director, beside a character sheet that shows it", entryForDM + `,{"id":"s","type":"character_surface"}`, false},
		{"only in a character sheet for the Director", `{"id":"s","type":"character_surface",` + dmOnly + `}`, true},
		{"another block for the Director", entryForAll + `,{"id":"p","type":"posts",` + dmOnly + `}`, false},
		{"not placed", `{"id":"t","type":"title"}`, false},
	} {
		if got := blockKeptFromPlayers(nil, keptLayout(t, tt.blocks), entryBlock); got != tt.want {
			t.Errorf("%s: kept = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// keptLayouts stores one category's named layouts and which page chose which.
type keptLayouts struct {
	PageLayoutRepository
	doc  PageLayouts
	keys map[string]string
}

func (r keptLayouts) TypeLayouts(context.Context, int) (PageLayouts, error) { return r.doc, nil }
func (r keptLayouts) CampaignTypeLayouts(context.Context, string) (map[int]PageLayouts, error) {
	return map[int]PageLayouts{7: r.doc}, nil
}
func (r keptLayouts) PageKey(_ context.Context, id string) (string, error) { return r.keys[id], nil }

func TestKeptFromPlayers_WornLayout(t *testing.T) {
	ctx := context.Background()
	player := "p1"
	open, closed := keptLayout(t, entryForAll), keptLayout(t, entryInDMArea)
	types := &mockEntityTypeRepo{
		findByIDFn: func(_ context.Context, id int) (*EntityType, error) {
			if id != 7 {
				return nil, errors.New("down")
			}
			return &EntityType{ID: 7, Layout: open}, nil
		},
		listByCampaignFn: func(context.Context, string) ([]EntityType, error) {
			return []EntityType{{ID: 7, Layout: open}, {ID: 8, Layout: closed}, {ID: 9, Layout: open}}, nil
		},
	}
	svc := newTestService(&mockEntityRepo{}, types).(*entityService)
	svc.SetPageLayoutStore(NewPageLayoutService(keptLayouts{
		doc:  PageLayouts{Claimed: "hero", Extra: []PageLayout{{Key: "plot", Name: "Plot", Layout: closed}, {Key: "hero", Name: "Hero", Layout: closed}}},
		keys: map[string]string{"chose-plot": "plot"},
	}))
	kept := svc.KeptFromPlayers(ctx, entryBlock,
		&Entity{ID: "main", EntityTypeID: 7},
		&Entity{ID: "chose-plot", EntityTypeID: 7},
		&Entity{ID: "claimed", EntityTypeID: 7, OwnerUserID: &player},
		&Entity{ID: "unreadable", EntityTypeID: 70},
	)
	for id, want := range map[string]bool{"main": false, "chose-plot": true, "claimed": true, "unreadable": true} {
		if kept[id] != want {
			t.Errorf("%s kept = %v, want %v", id, kept[id], want)
		}
	}
	// Any layout that keeps the text closes the category's text to search.
	got, err := svc.categoriesKeepingText(ctx, "c1", permissions.RoleScribe)
	if err != nil || len(got) != 2 || got[0] != 7 || got[1] != 8 {
		t.Errorf("closed to a scribe's search: %v, %v; want [7 8]", got, err)
	}
	if got, _ := svc.categoriesKeepingText(ctx, "c1", permissions.RoleOwner); got != nil {
		t.Errorf("closed to the owner's search: %v", got)
	}
}

// keptReader is one kind of reader, as the campaign middleware names them.
type keptReader struct {
	name    string
	role    campaigns.Role
	granted bool
	sees    bool
}

var keptReaders = []keptReader{
	{"owner", campaigns.RoleOwner, false, true},
	{"co-DM", campaigns.RolePlayer, true, true},
	{"scribe", campaigns.RoleScribe, false, false},
	{"player", campaigns.RolePlayer, false, false},
	{"visitor", campaigns.RoleNone, false, false},
}

// keptHarness is a real service over one page whose text holds keptWords and
// links page "e2" and a note, in a category wearing blocks.
func keptHarness(t *testing.T, blocks string) (*Handler, *Entity) {
	t.Helper()
	html := `<p>` + keptWords + ` <a data-mention-id="e2" href="/e/e2">@Two</a> <a data-note-id="n1" href="/rule">x</a></p>`
	doc := `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"` + keptWords + `"}]}]}`
	picture := "2026/03/keptpicture.jpg"
	page := &Entity{
		ID: "e1", CampaignID: "c1", EntityTypeID: 7, Name: "Duke Varrin", Entry: &doc, EntryHTML: &html, ImagePath: &picture,
		FieldsData: map[string]any{"race": "KEPTFIELD"},
	}
	two := &Entity{ID: "e2", CampaignID: "c1", EntityTypeID: 7, Name: "Two"}
	et := &EntityType{ID: 7, CampaignID: "c1", Name: "NPC", Layout: keptLayout(t, blocks), Fields: []FieldDefinition{{Key: "race", Label: "Race"}}}
	one := func() []Entity { return []Entity{*page} }
	repo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, id string) (*Entity, error) {
			e := *map[string]*Entity{"e1": page, "e2": two}[id]
			return &e, nil
		},
		findBacklinksFn: func(context.Context, string, string, int, string) ([]Entity, error) { return one(), nil },
		pagesLinkingNoteFn: func(context.Context, string, string, int, string) ([]Entity, error) {
			return one(), nil
		},
		pagesLinkingHrefFn: func(context.Context, string, []string, int, string, int) ([]Entity, error) {
			return one(), nil
		},
		listRecentFn: func(context.Context, string, int, string, int) ([]Entity, error) { return one(), nil },
		findMentionSourcesFn: func(context.Context, string, int, string) ([]MentionSource, error) {
			return []MentionSource{{ID: "e1", EntryHTML: html, EntityTypeID: 7}}, nil
		},
		findMentionPagesFn: func(context.Context, string, []string, int, string) (map[string]MentionPage, error) {
			return map[string]MentionPage{"e1": {ID: "e1", Name: keptWords}, "e2": {ID: "e2"}}, nil
		},
		filterViewableFn: func(ids []string) (map[string]bool, error) {
			out := map[string]bool{}
			for _, id := range ids {
				out[id] = true
			}
			return out, nil
		},
	}
	types := &mockEntityTypeRepo{findByIDFn: func(context.Context, int) (*EntityType, error) { return et, nil }}
	return NewHandler(newTestService(repo, types)), page
}

func keptContext(r keptReader, method, target, body string) (*echo.Context, *campaigns.CampaignContext, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(method, target, strings.NewReader(body)), rec)
	c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}, {Name: "eid", Value: "e1"}})
	cc := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: r.role, IsDmGranted: r.granted, IsMember: r.role > campaigns.RoleNone}
	c.Set("campaign_context", cc)
	if r.role > campaigns.RoleNone {
		auth.SetSession(c, &auth.Session{UserID: "u1"})
	}
	return c, cc, rec
}

// Every address that sends a page's text keeps it from a reader whose layout
// keeps it, and sends it to everyone when the layout shows it as well.
func TestKeptText_EveryAddress(t *testing.T) {
	routes := map[string]func(t *testing.T, h *Handler, page *Entity, r keptReader) string{
		"entry": func(t *testing.T, h *Handler, _ *Entity, r keptReader) string {
			c, _, rec := keptContext(r, http.MethodGet, "/", "")
			if err := h.GetEntry(c); err != nil {
				t.Fatal(err)
			}
			return rec.Body.String()
		},
		"hover preview": func(t *testing.T, h *Handler, _ *Entity, r keptReader) string {
			c, _, rec := keptContext(r, http.MethodGet, "/", "")
			if err := h.PreviewAPI(c); err != nil {
				t.Fatal(err)
			}
			if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "no-store") {
				t.Errorf("a browser may keep the answer: %q", got)
			}
			return rec.Body.String()
		},
		"peek": func(t *testing.T, h *Handler, _ *Entity, r keptReader) string {
			c, _, rec := keptContext(r, http.MethodGet, "/", "")
			if err := h.Peek(c); err != nil {
				t.Fatal(err)
			}
			return rec.Body.String()
		},
		"start here": func(t *testing.T, h *Handler, _ *Entity, r keptReader) string {
			c, cc, _ := keptContext(r, http.MethodGet, "/", "")
			return h.loadHomePage(c, cc, "e1").HTML
		},
		"gallery": func(t *testing.T, h *Handler, page *Entity, r keptReader) string {
			c, cc, _ := keptContext(r, http.MethodGet, "/", "")
			p := *page
			p.ImagePath = nil
			list := []Entity{p}
			h.addOpenings(c.Request().Context(), cc, "u1", list)
			return list[0].Opening
		},
		"a save's answer": func(t *testing.T, h *Handler, page *Entity, r keptReader) string {
			c, cc, _ := keptContext(r, http.MethodGet, "/", "")
			raw, _ := json.Marshal(h.servedReply(c, cc, page))
			return string(raw)
		},
		"backlinks": func(t *testing.T, h *Handler, _ *Entity, r keptReader) string {
			c, _, rec := keptContext(r, http.MethodGet, "/", "")
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}, {Name: "eid", Value: "e2"}})
			if err := h.BacklinksFragment(c); err != nil {
				t.Fatal(err)
			}
			return rec.Body.String()
		},
		// Quick search's line for the page itself.
		"quick search": func(t *testing.T, h *Handler, _ *Entity, r keptReader) string {
			c, _, rec := keptContext(r, http.MethodGet, "/", "")
			if err := h.TiesAPI(c); err != nil {
				t.Fatal(err)
			}
			return rec.Body.String()
		},
		// Its line for a page another one is tied to, and whether it names a
		// page whose mention sits in kept text.
		"quick search, from another page": func(t *testing.T, h *Handler, _ *Entity, r keptReader) string {
			c, _, rec := keptContext(r, http.MethodGet, "/", "")
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}, {Name: "eid", Value: "e2"}})
			if err := h.TiesAPI(c); err != nil {
				t.Fatal(err)
			}
			return rec.Body.String()
		},
		"what's next, from the page beside it": func(t *testing.T, h *Handler, _ *Entity, r keptReader) string {
			h.SetMenuRows(menuRowStub{{ID: "e2", Name: "a"}, {ID: "e1", Name: "b"}})
			c, _, rec := keptContext(r, http.MethodGet, "/", "")
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}, {Name: "eid", Value: "e2"}})
			if err := h.WhatsNextFragment(c); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(rec.Body.String(), "Duke Varrin") {
				t.Fatalf("the page beside it is gone: %s", rec.Body)
			}
			return rec.Body.String()
		},
		"glimpse": func(t *testing.T, h *Handler, _ *Entity, r keptReader) string {
			c, _, rec := keptContext(r, http.MethodGet, "/", "")
			if err := h.GlimpseAPI(c); err != nil {
				t.Fatal(err)
			}
			return rec.Body.String()
		},
		"links to a note": func(t *testing.T, h *Handler, _ *Entity, r keptReader) string {
			_, cc, _ := keptContext(r, http.MethodGet, "/", "")
			pages, err := h.service.PagesLinkingNote(context.Background(), "c1", "n1", int(cc.VisibilityRole()), "u1", cc.CanAuthorDmOnly())
			if err != nil {
				t.Fatal(err)
			}
			if len(pages) > 0 {
				return keptWords
			}
			return ""
		},
		"links to a rule": func(t *testing.T, h *Handler, _ *Entity, r keptReader) string {
			_, cc, _ := keptContext(r, http.MethodGet, "/", "")
			pages, _, err := h.service.PagesLinkingHref(context.Background(), "c1", []string{"/rule"}, int(cc.VisibilityRole()), "u1", cc.CanAuthorDmOnly(), 5)
			if err != nil {
				t.Fatal(err)
			}
			if len(pages) > 0 {
				return keptWords
			}
			return ""
		},
		"connections graph": func(t *testing.T, h *Handler, _ *Entity, r keptReader) string {
			_, cc, _ := keptContext(r, http.MethodGet, "/", "")
			g, err := h.service.GetMentionGraph(context.Background(), "c1", int(cc.VisibilityRole()), "u1", cc.CanAuthorDmOnly())
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(g.Pages)
			return string(raw)
		},
		"era version": func(t *testing.T, h *Handler, page *Entity, r keptReader) string {
			h.eraPages = &fakeEraPages{
				set:      &PageEraSet{CurrentID: 2, Eras: []PageEra{{ID: 2}}},
				versions: map[int]*PageEraVersion{2: {Entry: page.Entry, EntryHTML: page.EntryHTML}},
			}
			c, _, rec := keptContext(r, http.MethodGet, "/", "")
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}, {Name: "eid", Value: "e1"}, {Name: "eraID", Value: "2"}})
			if err := h.GetEraEntryAPI(c); err != nil {
				t.Fatal(err)
			}
			return rec.Body.String()
		},
		"history": func(t *testing.T, h *Handler, page *Entity, r keptReader) string {
			c, cc, _ := keptContext(r, http.MethodGet, "/", "")
			v := &EntityVersion{Entry: page.Entry, EntryHTML: page.EntryHTML}
			if redact := (&PageSafetyHandler{entities: h.service}).redactFor(c, cc, page); redact != nil {
				redact(v)
			}
			return deref(v.Entry) + deref(v.EntryHTML)
		},
	}
	layouts := []struct {
		name, blocks string
		kept         bool
	}{
		{"for the Director", entryForDM, true},
		{"inside an area for the Director", entryInDMArea, true},
		{"also shown to everyone", entryInDMArea + "," + entryForAll, false},
	}
	for route, ask := range routes {
		for _, l := range layouts {
			for _, r := range keptReaders {
				t.Run(route+"/"+l.name+"/"+r.name, func(t *testing.T) {
					h, page := keptHarness(t, l.blocks)
					want := r.sees || !l.kept
					if got := strings.Contains(ask(t, h, page, r), keptWords); got != want {
						t.Errorf("sent the text = %v, want %v", got, want)
					}
				})
			}
		}
	}
}

// The front page for visitors opens on no kept line.
func TestKeptText_VisitorPages(t *testing.T) {
	for blocks, want := range map[string]bool{entryInDMArea: false, entryForAll: true} {
		h, _ := keptHarness(t, blocks)
		pages, err := (&VisitorPages{h: h}).Newest(context.Background(), "c1", 3)
		if err != nil || len(pages) != 1 {
			t.Fatalf("pages %v, %v", pages, err)
		}
		if got := strings.Contains(pages[0].Line, keptWords); got != want {
			t.Errorf("a visitor reads the line = %v, want %v", got, want)
		}
	}
}

// The hover preview and the peek also leave out a picture and field values
// whose own blocks are the Director's.
func TestKeptBlocks_PreviewParts(t *testing.T) {
	blocks := entryForAll + `,{"id":"i","type":"image",` + dmOnly + `},{"id":"a","type":"attributes",` + dmOnly + `}`
	for _, r := range keptReaders {
		h, _ := keptHarness(t, blocks)
		c, _, rec := keptContext(r, http.MethodGet, "/", "")
		if err := h.PreviewAPI(c); err != nil {
			t.Fatal(err)
		}
		for _, w := range []string{"keptpicture", "KEPTFIELD"} {
			if got := strings.Contains(rec.Body.String(), w); got != r.sees {
				t.Errorf("%s: the preview says %s = %v, want %v", r.name, w, got, r.sees)
			}
		}
		if !strings.Contains(rec.Body.String(), keptWords) {
			t.Errorf("%s: the preview lost the text everyone may read", r.name)
		}
		c, _, rec = keptContext(r, http.MethodGet, "/", "")
		if err := h.Peek(c); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(rec.Body.String(), "KEPTFIELD"); got != r.sees {
			t.Errorf("%s: the peek says the field = %v, want %v", r.name, got, r.sees)
		}
	}
}

// A writer who isn't shown the text is told it is locked, and their save is
// refused before anything is written.
func TestKeptText_ScribeCannotSave(t *testing.T) {
	scribe := keptReader{role: campaigns.RoleScribe}
	h, _ := keptHarness(t, entryInDMArea)
	c, _, rec := keptContext(scribe, http.MethodGet, "/", "")
	if err := h.GetEntry(c); err != nil || !strings.Contains(rec.Body.String(), `"locked":true`) {
		t.Errorf("the editor isn't told: %v %s", err, rec.Body)
	}
	c, _, _ = keptContext(scribe, http.MethodPut, "/", `{"entry":"{}","entry_html":"<p>x</p>"}`)
	if err := h.UpdateEntryAPI(c); err == nil || !strings.Contains(err.Error(), entryLockedMessage) {
		t.Errorf("save: %v, want the locked answer", err)
	}
}

// The owner viewing as a player reads the start page as a player does.
func TestKeptText_StartHereViewedAsPlayer(t *testing.T) {
	h, _ := keptHarness(t, entryInDMArea)
	c, cc, _ := keptContext(keptReaders[0], http.MethodGet, "/", "")
	c.Request().AddCookie(&http.Cookie{Name: "chronicle_view_as_player", Value: "c1"})
	if !campaigns.ViewingAsPlayer(c, cc) {
		t.Fatal("fixture: the owner is not viewing as a player")
	}
	if got := h.loadHomePage(c, cc, "e1"); got.Entity == nil || strings.Contains(got.HTML, keptWords) {
		t.Errorf("start page as a player: %+v", got)
	}
}

// The owner viewing as a player gets a player's line in quick search.
func TestKeptText_QuickSearchViewedAsPlayer(t *testing.T) {
	h, _ := keptHarness(t, entryInDMArea)
	c, _, rec := keptContext(keptReaders[0], http.MethodGet, "/", "")
	c.Request().AddCookie(&http.Cookie{Name: "chronicle_view_as_player", Value: "c1"})
	if err := h.TiesAPI(c); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rec.Body.String(), keptWords) {
		t.Errorf("the line as a player: %s", rec.Body)
	}
}
