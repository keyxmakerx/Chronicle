package entities

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

func forDM(typ string) string { return `{"id":"dm-` + typ + `","type":"` + typ + `",` + dmOnly + `}` }
func forAll(typ string) string {
	return `{"id":"all-` + typ + `","type":"` + typ + `"}`
}

// Each kind of block, beside the blocks that show the same thing.
func TestBlockKeptFromPlayers_Parts(t *testing.T) {
	creature := "creature"
	for _, tt := range []struct {
		block, beside string
		et            *EntityType
		want          bool
	}{
		{fieldsBlock, "entry", nil, true},
		{fieldsBlock, "character_surface", nil, false},
		{fieldsBlock, BlockGameSystemSheet, nil, false},
		{fieldsBlock, "ext_widget", nil, false},
		{fieldsBlock, BlockSystemPanels, &EntityType{Slug: "place"}, true},
		{fieldsBlock, BlockSystemPanels, &EntityType{PresetCategory: &creature}, false},
		{imageBlock, "attributes", nil, true},
		{imageBlock, "character_surface", nil, false},
		{imageBlock, BlockGameSystemSheet, nil, false},
		{coverBlock, "image", nil, true},
		{NotesBlock, "posts", nil, true},
		{PostsBlock, "entity_notes", nil, true},
	} {
		if got := blockKeptFromPlayers(tt.et, keptLayout(t, forDM(tt.block)+","+forAll(tt.beside)), tt.block); got != tt.want {
			t.Errorf("%s for the Director beside %s: kept = %v, want %v", tt.block, tt.beside, got, tt.want)
		}
	}
}

// A page the game system draws with its own sheet shows what the layout under
// it keeps, except its text; an NPC keeps its layout.
func TestKeptFromPlayers_SystemSheet(t *testing.T) {
	character := "character"
	reg := NewEntityShowRendererRegistry()
	reg.RegisterByPresetCategory(character, func(EntityShowRenderContext) templ.Component { return templ.NopComponent })
	SetGlobalEntityShowRendererRegistry(reg)
	t.Cleanup(func() { SetGlobalEntityShowRendererRegistry(nil) })

	layout := keptLayout(t, forDM(fieldsBlock)+","+forDM(entryBlock)+","+forDM(coverBlock))
	types := &mockEntityTypeRepo{findByIDFn: func(_ context.Context, id int) (*EntityType, error) {
		return &EntityType{ID: id, CampaignID: "c1", PresetCategory: &character, Layout: layout}, nil
	}}
	svc := newTestService(&mockEntityRepo{}, types).(*entityService)
	svc.SetNPCTypes(func(context.Context, string) ([]int, error) { return []int{8}, nil })
	hero, npc, played := &Entity{ID: "hero", EntityTypeID: 7}, &Entity{ID: "npc", EntityTypeID: 8}, &Entity{ID: "played", EntityTypeID: 8, Playable: true}
	for block, want := range map[string][3]bool{
		fieldsBlock: {false, true, false},
		entryBlock:  {true, true, true},
		coverBlock:  {true, true, true},
	} {
		got := svc.KeptFromPlayers(context.Background(), block, hero, npc, played)
		if [3]bool{got["hero"], got["npc"], got["played"]} != want {
			t.Errorf("%s: kept %v, want hero, npc, played = %v", block, got, want)
		}
	}
}

const (
	keptField   = "KEPTFIELD"
	keptPicture = "keptpicture"
	keptNotes   = "KEPTNOTES"
)

func withKeptNotes(page *Entity) {
	html := "<p>" + keptNotes + "</p>"
	page.PlayerNotesHTML = &html
}

func withEra(h *Handler) *PageEraVersion {
	v := &PageEraVersion{FieldsData: map[string]any{"race": keptField}}
	h.eraPages = &fakeEraPages{set: &PageEraSet{CurrentID: 2, Eras: []PageEra{{ID: 2}}}, versions: map[int]*PageEraVersion{2: v}}
	return v
}

func eraPath(c *echo.Context) {
	c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}, {Name: "eid", Value: "e1"}, {Name: "eraID", Value: "2"}})
}

// Every address that sends a page's fields, player notes or picture keeps it
// from a reader whose layout keeps it, and sends it when the layout, or a
// sheet on it, shows it to everyone.
func TestKeptParts_EveryAddress(t *testing.T) {
	get := func(call func(*Handler, *echo.Context) error) func(*testing.T, *Handler, *Entity, keptReader) string {
		return func(t *testing.T, h *Handler, _ *Entity, r keptReader) string {
			c, _, rec := keptContext(r, http.MethodGet, "/", "")
			if err := call(h, c); err != nil {
				t.Fatal(err)
			}
			return rec.Body.String()
		}
	}
	list := func(call func(EntityService, *campaigns.CampaignContext) ([]Entity, error)) func(*testing.T, *Handler, *Entity, keptReader) string {
		return func(t *testing.T, h *Handler, _ *Entity, r keptReader) string {
			_, cc, _ := keptContext(r, http.MethodGet, "/", "")
			pages, err := call(h.service, cc)
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(pages)
			return string(raw)
		}
	}
	answer := func(t *testing.T, h *Handler, page *Entity, r keptReader) string {
		c, cc, _ := keptContext(r, http.MethodGet, "/", "")
		raw, _ := json.Marshal(h.servedReply(c, cc, page))
		return string(raw)
	}
	handedOut := func(t *testing.T, h *Handler, page *Entity, r keptReader) string {
		_, cc, _ := keptContext(r, http.MethodGet, "/", "")
		et, _ := h.service.GetEntityTypeByID(context.Background(), 7)
		p := *page
		ServePages(context.Background(), h.service, "c1", int(cc.VisibilityRole()), "u1", []EntityType{*et}, &p)
		raw, _ := json.Marshal(p)
		return string(raw)
	}
	for _, tt := range []struct {
		route, block, word string
		ask                func(*testing.T, *Handler, *Entity, keptReader) string
	}{
		{"fields", fieldsBlock, keptField, get((*Handler).GetFieldsAPI)},
		{"era fields", fieldsBlock, keptField, func(t *testing.T, h *Handler, _ *Entity, r keptReader) string {
			withEra(h)
			c, _, rec := keptContext(r, http.MethodGet, "/", "")
			eraPath(c)
			if err := h.GetEraFieldsAPI(c); err != nil {
				t.Fatal(err)
			}
			return rec.Body.String()
		}},
		{"a save's answer", fieldsBlock, keptField, answer},
		{"handed to another feature", fieldsBlock, keptField, handedOut},
		{"player notes", NotesBlock, keptNotes, get((*Handler).GetPlayerNotes)},
		{"a save's answer", NotesBlock, keptNotes, answer},
		{"handed to another feature", NotesBlock, keptNotes, handedOut},
		{"a save's answer", imageBlock, keptPicture, answer},
		{"handed to another feature", imageBlock, keptPicture, handedOut},
		{"glimpse", imageBlock, keptPicture, get((*Handler).GlimpseAPI)},
		{"recent pages", imageBlock, keptPicture, list(func(s EntityService, cc *campaigns.CampaignContext) ([]Entity, error) {
			return s.ListRecent(context.Background(), "c1", int(cc.VisibilityRole()), "u1", 5)
		})},
	} {
		for _, l := range []struct {
			name, blocks string
			kept         bool
		}{
			{"for the Director", forDM(tt.block), true},
			{"also shown to everyone", forDM(tt.block) + "," + forAll(tt.block), false},
			{"shown by a character sheet", forDM(tt.block) + "," + forAll(characterSheetBlock), tt.block == NotesBlock},
			{"not placed", forAll("title"), false},
		} {
			for _, r := range keptReaders {
				t.Run(tt.block+"/"+tt.route+"/"+l.name+"/"+r.name, func(t *testing.T) {
					h, page := keptHarness(t, l.blocks)
					withKeptNotes(page)
					if got, want := strings.Contains(tt.ask(t, h, page, r), tt.word), r.sees || !l.kept; got != want {
						t.Errorf("sent it = %v, want %v", got, want)
					}
				})
			}
		}
	}
}

// The player who claimed a page still gets its fields and picture.
func TestKeptParts_OwnHero(t *testing.T) {
	for who, want := range map[string]bool{"u1": true, "someone-else": false} {
		h, page := keptHarness(t, forDM(fieldsBlock)+","+forDM(imageBlock))
		page.OwnerUserID = &who
		c, cc, _ := keptContext(keptReader{role: campaigns.RolePlayer}, http.MethodGet, "/", "")
		raw, _ := json.Marshal(h.servedReply(c, cc, page))
		for _, w := range []string{keptField, keptPicture} {
			if got := strings.Contains(string(raw), w); got != want {
				t.Errorf("claimed by %s: sent %s = %v, want %v", who, w, got, want)
			}
		}
	}
}

// A writer who isn't served the fields can't change them, and a save of what
// they were served leaves the stored ones as they are.
func TestKeptParts_FieldSaves(t *testing.T) {
	for _, tt := range []struct {
		name, blocks string
		reader       keptReader
		body         string
		want         any
	}{
		{"scribe saves the whole map", forDM(fieldsBlock), keptReaders[2], `{"fields_data":{}}`, keptField},
		{"scribe overwrites a value", forDM(fieldsBlock), keptReaders[2], `{"fields_data":{"race":"x"}}`, keptField},
		{"scribe patches a value", forDM(fieldsBlock), keptReaders[2], `{"fields_patch":{"race":"x"}}`, keptField},
		{"co-DM patches a value", forDM(fieldsBlock), keptReader{role: campaigns.RoleScribe, granted: true}, `{"fields_patch":{"race":"x"}}`, "x"},
		{"scribe, on fields everyone sees", forAll(fieldsBlock), keptReaders[2], `{"fields_patch":{"race":"x"}}`, "x"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, page := keptHarness(t, tt.blocks)
			stored := page.FieldsData["race"]
			h.service.(*entityService).entities.(*mockEntityRepo).updateFieldsFn = func(_ context.Context, _ string, f map[string]any, _ string) error {
				stored = f["race"]
				return nil
			}
			c, _, _ := keptContext(tt.reader, http.MethodPut, "/", tt.body)
			if err := h.UpdateFieldsAPI(c); err != nil {
				t.Fatal(err)
			}
			if stored != tt.want {
				t.Errorf("stored %v, want %v", stored, tt.want)
			}
		})
	}
}

// Player notes and pictures are replaced whole, so a writer who isn't shown
// one is refused.
func TestKeptParts_RefusedSaves(t *testing.T) {
	for name, tt := range map[string]struct {
		block, body string
		save        func(*Handler, *echo.Context) error
	}{
		"player notes": {NotesBlock, `{"entry":"{}","entry_html":"<p>x</p>"}`, (*Handler).UpdatePlayerNotesAPI},
		"picture":      {imageBlock, `{"image_path":""}`, (*Handler).UpdateImageAPI},
		"cover":        {coverBlock, `{"image_path":""}`, (*Handler).UpdateCoverImageAPI},
		"era picture": {imageBlock, `{"image_path":""}`, func(h *Handler, c *echo.Context) error {
			withEra(h)
			eraPath(c)
			return h.UpdateEraImageAPI(c)
		}},
		"copy": {imageBlock, ``, func(h *Handler, c *echo.Context) error {
			h.service.(*entityService).SetPageLayoutStore(NewPageLayoutService(keptLayouts{
				doc:  PageLayouts{Extra: []PageLayout{{Key: "plot", Name: "Plot", Layout: keptLayout(t, forDM(imageBlock))}}},
				keys: map[string]string{"e1": "plot"},
			}))
			return h.Clone(c)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			blocks := forDM(tt.block)
			if name == "copy" {
				blocks = forAll(tt.block)
			}
			h, _ := keptHarness(t, blocks)
			c, _, _ := keptContext(keptReader{role: campaigns.RoleScribe}, http.MethodPut, "/", tt.body)
			var ae *apperror.AppError
			if err := tt.save(h, c); !errors.As(err, &ae) || ae.Code != http.StatusForbidden {
				t.Errorf("a scribe's save: %v, want refused", err)
			}
		})
	}
}

// A Scribe can't uncover a page's parts by moving it to a category that shows
// them.
func TestKeptParts_Move(t *testing.T) {
	for _, tt := range []struct {
		name, target string
		reader       keptReader
		moves        bool
	}{
		{"scribe, to one that shows them", forAll(fieldsBlock), keptReaders[2], false},
		{"scribe, to one that keeps them too", forDM(fieldsBlock), keptReaders[2], true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := keptHarness(t, forDM(fieldsBlock))
			types := h.service.(*entityService).types.(*mockEntityTypeRepo)
			from, _ := types.findByIDFn(context.Background(), 7)
			to := &EntityType{ID: 8, CampaignID: "c1", Layout: keptLayout(t, tt.target), Fields: from.Fields}
			types.findByIDFn = func(_ context.Context, id int) (*EntityType, error) {
				if id == 8 {
					return to, nil
				}
				return from, nil
			}
			c, _, _ := keptContext(tt.reader, http.MethodPut, "/", "")
			if got := h.keepHiddenOnMove(c, []string{"e1"}, to); (len(got) == 1) != tt.moves {
				t.Errorf("moved %v, want %v", got, tt.moves)
			}
		})
	}
}

// keptAudience keeps the pictures of the pages it names.
type keptAudience map[string]bool

func (k keptAudience) KeptFromPlayers(_ context.Context, _ string, pages ...*Entity) map[string]bool {
	out := map[string]bool{}
	for _, p := range pages {
		if k[p.ID] {
			out[p.ID] = true
		}
	}
	return out
}

func (k keptAudience) FilterViewableEntityIDs(_ context.Context, _ string, ids []string, _ int, _ string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

func TestKeptPictures_FamilyTreeAndPins(t *testing.T) {
	for role, want := range map[int]bool{permissions.RoleOwner: true, permissions.RoleScribe: false, permissions.RolePlayer: false} {
		f := houseFixture()
		f.images = map[string]string{"maud": keptPicture, "tam": "open"}
		tree, err := NewFamilyTreeService(f, f, keptAudience{"maud": true}).Tree(context.Background(), "c1", "maud", role, "u1")
		if err != nil {
			t.Fatal(err)
		}
		if got := tree.person("maud").Image != ""; got != want {
			t.Errorf("family tree, role %d: picture = %v, want %v", role, got, want)
		}
		if tree.person("tam").Image == "" {
			t.Errorf("family tree, role %d: lost a picture everyone sees", role)
		}
		kept, open := keptPicture, "open"
		pins, err := NewPagePinService(pinnedRepo{pages: []PinnedPage{{ID: "a", ImagePath: &kept}, {ID: "b", ImagePath: &open}}}, keptAudience{"a": true}, true).
			ForViewer(context.Background(), PinViewer{CampaignID: "c1", Role: role})
		if err != nil || len(pins.Shared) != 2 {
			t.Fatalf("pins %+v, %v", pins, err)
		}
		if got := pins.Shared[0].ImagePath != nil; got != want || pins.Shared[1].ImagePath == nil {
			t.Errorf("pins, role %d: %+v, kept picture wanted = %v", role, pins.Shared, want)
		}
	}
}

type pinnedRepo struct {
	PagePinRepository
	pages []PinnedPage
}

func (r pinnedRepo) Shared(context.Context, string) ([]PinnedPage, error) {
	return append([]PinnedPage(nil), r.pages...), nil
}

// Search matches one column of a page's words and field values together, so a
// category that keeps its fields is closed to it as one that keeps its text.
func TestCategoriesKeepingText_Fields(t *testing.T) {
	types := &mockEntityTypeRepo{listByCampaignFn: func(context.Context, string) ([]EntityType, error) {
		return []EntityType{
			{ID: 1, Layout: keptLayout(t, forAll(entryBlock)+","+forDM(fieldsBlock))},
			{ID: 2, Layout: keptLayout(t, forAll(entryBlock)+","+forAll(fieldsBlock))},
			{ID: 3, Layout: keptLayout(t, forAll(entryBlock)+","+forDM(imageBlock))},
		}, nil
	}}
	got, err := newTestService(&mockEntityRepo{}, types).(*entityService).categoriesKeepingText(context.Background(), "c1", permissions.RolePlayer)
	if err != nil || len(got) != 1 || got[0] != 1 {
		t.Errorf("closed: %v, %v; want [1]", got, err)
	}
}

func recipeBlock(id string, dm bool) string {
	vis := ""
	if dm {
		vis = `,"visibility":"dm_only"`
	}
	return `{"id":"r-` + id + `","type":"` + RecipeBlock + `","config":{"recipe_id":"` + id + `"` + vis + `}}`
}

// Trackers and carried items follow their own blocks. A recipe's trackers
// follow the recipe's block where there is one, and the Trackers block if not.
func TestBlockKeptFromPlayers_TrackersAndItems(t *testing.T) {
	for _, tt := range []struct {
		name, block, layout string
		want                bool
	}{
		{"trackers kept", TrackersBlock, forDM(TrackersBlock), true},
		{"trackers shown", TrackersBlock, forAll(TrackersBlock), false},
		{"no Trackers block", TrackersBlock, forAll("entry"), false},
		{"trackers kept beside a recipe", TrackersBlock, forDM(TrackersBlock) + "," + recipeBlock("r1", false), true},
		{"recipe kept", RecipeTrackers("r1"), recipeBlock("r1", true) + "," + forAll(TrackersBlock), true},
		{"recipe shown though trackers are kept", RecipeTrackers("r1"), recipeBlock("r1", false) + "," + forDM(TrackersBlock), false},
		{"another recipe's block", RecipeTrackers("r2"), recipeBlock("r1", false) + "," + forDM(TrackersBlock), true},
		{"items kept", BlockCharacterItems, forDM(BlockCharacterItems), true},
		{"items shown in the older block", BlockCharacterItems, forDM(BlockCharacterItems) + "," + forAll("inventory"), false},
		{"the older block kept", BlockCharacterItems, forDM("inventory"), true},
	} {
		if got := blockKeptFromPlayers(nil, keptLayout(t, tt.layout), tt.block); got != tt.want {
			t.Errorf("%s: kept = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestKeptItemHolders(t *testing.T) {
	layout := keptLayout(t, forDM(BlockCharacterItems))
	svc := newTestService(&mockEntityRepo{}, &mockEntityTypeRepo{findByIDFn: func(_ context.Context, id int) (*EntityType, error) {
		return &EntityType{ID: id, CampaignID: "c1", Layout: layout}, nil
	}})
	sam := "sam"
	hero, other := &Entity{ID: "hero", EntityTypeID: 7, OwnerUserID: &sam}, &Entity{ID: "other", EntityTypeID: 7}
	for user, want := range map[string][2]bool{"": {true, true}, "sam": {false, true}, "ilse": {true, true}} {
		got := KeptItemHolders(context.Background(), svc, user, hero, other, nil)
		if [2]bool{got["hero"], got["other"]} != want {
			t.Errorf("%q: kept %v, want hero, other = %v", user, got, want)
		}
	}
}

// Every name a Director's answer can carry, and never nil, so a client can
// tell "nothing kept" from an older Chronicle that doesn't say.
func TestKeptParts_Names(t *testing.T) {
	e := &Entity{ID: "e"}
	on := map[string]bool{"e": true}
	if got := (KeptParts{}).Names(e); got == nil || len(got) != 0 {
		t.Errorf("nothing kept = %#v", got)
	}
	got := KeptParts{text: on, notes: on, fields: on, image: on, cover: on}.Names(e)
	if want := "picture words notes fields"; strings.Join(got, " ") != want {
		t.Errorf("names = %v, want %s", got, want)
	}
}

// The campaign's list of pages that keep a part: only those, each with its
// parts, and a saved or chosen layout is told to open clients.
func TestKeptPages(t *testing.T) {
	kept, open := keptLayout(t, forDM(entryBlock)+","+forDM(imageBlock)), keptLayout(t, forAll(entryBlock))
	types := &mockEntityTypeRepo{
		findByIDFn: func(_ context.Context, id int) (*EntityType, error) {
			return &EntityType{ID: id, CampaignID: "c1", Layout: map[int]EntityTypeLayout{7: kept, 8: open}[id]}, nil
		},
		listByCampaignFn: func(context.Context, string) ([]EntityType, error) {
			return []EntityType{{ID: 7, CampaignID: "c1", Layout: kept}, {ID: 8, CampaignID: "c1", Layout: open}}, nil
		},
	}
	repo := &mockEntityRepo{listByCampaignFn: func(_ context.Context, _ string, ids []int, role int, _ string, _ ListOptions) ([]Entity, int, error) {
		if len(ids) != 1 || ids[0] != 7 || role != permissions.RoleOwner {
			t.Errorf("read categories %v as role %d", ids, role)
		}
		return []Entity{{ID: "a", EntityTypeID: 7}}, 1, nil
	}}
	got, err := newTestService(repo, types).KeptPages(context.Background(), "c1")
	if err != nil || len(got) != 1 || got[0].ID != "a" || strings.Join(got[0].Parts, " ") != "picture words" {
		t.Errorf("%+v %v", got, err)
	}
}
