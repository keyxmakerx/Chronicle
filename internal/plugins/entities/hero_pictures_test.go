package entities

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

type fakeHeroPictures struct{}

func (fakeHeroPictures) HeroPictures(context.Context, string) HeroPictureSet {
	return fakeHeroPictures{}
}
func (fakeHeroPictures) Field() string { return "class" }
func (fakeHeroPictures) For(v string) *HeroPicture {
	switch v {
	case "":
		return &HeroPicture{URL: "/none", Small: "/none-s"}
	case "Fury":
		return &HeroPicture{URL: "/fury", Small: "/fury-s", Motion: []byte(`{"sparks":1}`)}
	}
	return nil
}

func TestHeroPictureOf(t *testing.T) {
	pc := PresetCategoryPlayerCharacter
	char := "character"
	owner := "u1"
	own := "img"
	hero := &EntityType{ID: 1, PresetCategory: &pc, Fields: []FieldDefinition{{Key: "class"}}}
	hidden := &EntityType{ID: 1, PresetCategory: &pc, Fields: []FieldDefinition{{Key: "class", GMOnly: true}}}
	people := &EntityType{ID: 2, PresetCategory: &char, Fields: []FieldDefinition{{Key: "class"}}}
	fury := map[string]any{"class": "Fury"}
	tests := []struct {
		name string
		e    Entity
		t    *EntityType
		gm   bool
		want string
	}{
		{"by class", Entity{FieldsData: fury}, hero, false, "/fury"},
		{"no class yet", Entity{}, hero, false, "/none"},
		{"a homemade class wears the plain one", Entity{FieldsData: map[string]any{"class": "Tinker"}}, hero, false, "/none"},
		{"a picture of their own wins", Entity{FieldsData: fury, ImagePath: &own}, hero, false, ""},
		{"a hidden class says nothing, not even that there is one", Entity{FieldsData: fury}, hidden, false, ""},
		{"a hidden class shows to who may see it", Entity{FieldsData: fury}, hidden, true, "/fury"},
		{"an NPC keeps its figure", Entity{FieldsData: fury}, people, false, ""},
		{"a played character page is a hero", Entity{FieldsData: fury, OwnerUserID: &owner}, people, false, "/fury"},
		{"no type", Entity{FieldsData: fury}, nil, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ""
			if p := heroPictureOf(fakeHeroPictures{}, &tt.e, tt.t, KeptParts{}, tt.gm, ""); p != nil {
				got = p.URL
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
	if heroPictureOf(nil, &Entity{}, hero, KeptParts{}, true, "") != nil {
		t.Error("no source should mean no picture")
	}
}

func TestHeroPictureReachesTheSheetEscaped(t *testing.T) {
	attr := heroPictureAttr(&HeroPicture{URL: `/a"><script>`, Small: "/s"})
	if strings.Contains(attr, "<script>") || !strings.HasPrefix(attr, ` data-hero-picture="{`) {
		t.Errorf("attr = %s", attr)
	}
	if heroPictureAttr(nil) != "" {
		t.Error("no picture should add no attribute")
	}
	var b strings.Builder
	e := &Entity{ID: "e", Name: "Tamsin", StandIn: &StandIn{Hero: &HeroPicture{URL: "/fury", Small: "/fury-s"}}}
	if err := standInPicture(&campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c"}}, e, false, "").Render(context.Background(), &b); err != nil {
		t.Fatal(err)
	}
	if h := b.String(); !strings.Contains(h, `data-widget="hero-portrait"`) || !strings.Contains(h, `src="/fury"`) {
		t.Errorf("page picture = %s", h)
	}
}

type noTags struct{ EntityTagFetcher }

func (noTags) GetEntityTags(context.Context, string, bool) ([]EntityTagInfo, error) { return nil, nil }

// The system's picture tells a hero's class, so it goes where the page's
// fields and picture go, at every place that shows it. The player who claimed
// the hero keeps it.
func TestKeptParts_HeroPicture(t *testing.T) {
	for _, l := range []struct {
		name, blocks string
		kept         bool
	}{
		{"fields for the Director", forDM(fieldsBlock), true},
		{"picture for the Director", forDM(imageBlock), true},
		{"fields also shown to everyone", forDM(fieldsBlock) + "," + forAll(fieldsBlock), false},
		{"shown by a character sheet", forDM(fieldsBlock) + "," + forDM(imageBlock) + "," + forAll(characterSheetBlock), false},
		{"not placed", forAll("title"), false},
	} {
		for _, r := range keptReaders {
			for _, claimedBy := range []string{"someone", "u1"} {
				t.Run(l.name+"/"+r.name+"/claimed by "+claimedBy, func(t *testing.T) {
					h, page := keptHarness(t, l.blocks)
					h.heroPictures, h.tagFetcher = fakeHeroPictures{}, noTags{}
					types := h.service.(*entityService).types.(*mockEntityTypeRepo)
					et, _ := types.findByIDFn(context.Background(), 7)
					pc := PresetCategoryPlayerCharacter
					et.PresetCategory = &pc
					et.Fields = append(et.Fields, FieldDefinition{Key: "class"})
					types.listByCampaignFn = func(context.Context, string) ([]EntityType, error) { return []EntityType{*et}, nil }
					page.ImagePath, page.OwnerUserID, page.FieldsData["class"] = nil, &claimedBy, "Fury"

					c, cc, rec := keptContext(r, http.MethodGet, "/", "")
					reader := auth.GetUserID(c)
					want := r.sees || !l.kept || claimedBy == reader
					// The hover preview keeps a picture from its own player too.
					onHover := want && (r.sees || !strings.Contains(l.name, "picture"))
					if err := h.PreviewAPI(c); err != nil {
						t.Fatal(err)
					}
					if got := strings.Contains(rec.Body.String(), "/fury"); got != onHover {
						t.Errorf("hover preview has it = %v, want %v", got, onHover)
					}
					onPage := *page
					h.fillStandIn(context.Background(), cc, &onPage, et, reader)
					if got := onPage.StandIn != nil && onPage.StandIn.Hero != nil; got != want {
						t.Errorf("its page has it = %v, want %v", got, want)
					}
					cast := []CastMember{{Entity: *page}}
					h.fillCastPictures(context.Background(), cc, reader, cast)
					if got := cast[0].Picture != nil; got != want {
						t.Errorf("the Characters page has it = %v, want %v", got, want)
					}
				})
			}
		}
	}
}

// The drawn figure is picked by a creature's keywords, so it reads them only
// where the page shows them to this reader.
func TestKeptParts_DrawnFigure(t *testing.T) {
	for blocks, kept := range map[string]bool{forDM(fieldsBlock): true, forDM(fieldsBlock) + "," + forAll(fieldsBlock): false} {
		for _, r := range keptReaders {
			h, page := keptHarness(t, blocks)
			h.tagFetcher = noTags{}
			types := h.service.(*entityService).types.(*mockEntityTypeRepo)
			et, _ := types.findByIDFn(context.Background(), 7)
			et.Slug, et.Fields = "creature", []FieldDefinition{{Key: "keywords"}}
			page.Name, page.ImagePath, page.FieldsData = "The pale one", nil, map[string]any{"keywords": "Undead"}
			c, cc, _ := keptContext(r, http.MethodGet, "/", "")
			h.fillStandIn(context.Background(), cc, page, et, auth.GetUserID(c))
			want := "undead"
			if kept && !r.sees {
				want = "monstrous"
			}
			if page.StandIn == nil || page.StandIn.Figure != want {
				t.Errorf("%s, fields kept %v: %+v, want %s", r.name, kept, page.StandIn, want)
			}
		}
	}
}
