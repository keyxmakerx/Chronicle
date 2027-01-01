package entities

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

type fakeHeroPictures struct{}

func (fakeHeroPictures) HeroPictures(context.Context, string) HeroPictureSet { return fakeHeroPictures{} }
func (fakeHeroPictures) Field() string                                       { return "class" }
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
		{"a class without a picture", Entity{FieldsData: map[string]any{"class": "Tinker"}}, hero, false, ""},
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
			if p := heroPictureOf(fakeHeroPictures{}, &tt.e, tt.t, tt.gm, false); p != nil {
				got = p.URL
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
	if heroPictureOf(nil, &Entity{}, hero, true, true) != nil {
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
