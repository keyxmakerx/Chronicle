package entities

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// The drawn stand-in follows what the page is: a creature's keyword first,
// then words in its name and tags, then the kind's default. Heroes, places
// and items get none.
func TestDrawnStandInFigure(t *testing.T) {
	creature := &EntityType{Slug: "creature"}
	npc := &EntityType{Slug: "character"}
	pc := &EntityType{Slug: SlugPlayerCharacter}
	place := &EntityType{Slug: "location"}
	owner := "u1"
	tests := []struct {
		name   string
		e      *Entity
		t      *EntityType
		fields map[string]any
		tags   []EntityTagInfo
		want   string
	}{
		{"creature keyword", &Entity{Name: "Rotting thing"}, creature, map[string]any{"keywords": "Humanoid, Undead"}, nil, "undead"},
		{"keyword list", &Entity{Name: "X"}, creature, map[string]any{"keywords": []any{"Infernal"}}, nil, "devil"},
		{"keyword without a figure borrows one", &Entity{Name: "X"}, creature, map[string]any{"keywords": "Dragon"}, nil, "beast"},
		{"creature by name", &Entity{Name: "Dire wolf"}, creature, map[string]any{"keywords": "Humanoid"}, nil, "animal"},
		{"creature default", &Entity{Name: "Thing in the well"}, creature, nil, nil, "monstrous"},
		{"npc by name", &Entity{Name: "Town guard Maric"}, npc, nil, nil, "guard"},
		{"npc by tag", &Entity{Name: "Maric"}, npc, nil, []EntityTagInfo{{Name: "Innkeeper"}}, "keeper"},
		{"veteran before guard", &Entity{Name: "Captain of the guard"}, npc, nil, nil, "veteran"},
		{"npc default", &Entity{Name: "Maric"}, npc, nil, nil, "townsfolk"},
		{"a person named Wolf stays a person", &Entity{Name: "Bren Wolf"}, npc, nil, nil, "townsfolk"},
		{"surname Smith is not a merchant", &Entity{Name: "John Smith"}, npc, nil, nil, "townsfolk"},
		{"a word inside a word is not a match", &Entity{Name: "Lordana"}, npc, nil, nil, "townsfolk"},
		{"player character type", &Entity{Name: "Guard"}, pc, nil, nil, ""},
		{"playable npc-type page", &Entity{Name: "Guard", Playable: true}, npc, nil, nil, ""},
		{"claimed page", &Entity{Name: "Guard", OwnerUserID: &owner}, npc, nil, nil, ""},
		{"place", &Entity{Name: "Guard tower"}, place, nil, nil, ""},
		{"no type", &Entity{Name: "Guard"}, nil, nil, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := drawnStandInFigure(tt.e, tt.t, tt.fields, tt.tags); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// Every figure the picker can name has its drawing on disk, and every
// drawing has a name, so no page asks for a picture that isn't there.
func TestDrawnStandInFiguresExist(t *testing.T) {
	named := map[string]bool{}
	for id := range standInFigures {
		named[id] = true
		if _, err := os.Stat("../../../static/img/standins/" + id + ".svg"); err != nil {
			t.Errorf("figure %q has no drawing: %v", id, err)
		}
	}
	for _, f := range keywordFigures {
		if !named[f] {
			t.Errorf("keyword maps to unknown figure %q", f)
		}
	}
	for _, w := range wordFigures {
		if !named[w.figure] {
			t.Errorf("words map to unknown figure %q", w.figure)
		}
	}
	files, _ := os.ReadDir("../../../static/img/standins")
	for _, f := range files {
		if id := strings.TrimSuffix(f.Name(), ".svg"); !named[id] {
			t.Errorf("drawing %s has no name", f.Name())
		}
	}
}

// A drawn stand-in shows on the page with its own mark, never the tag's.
func TestBlockImage_DrawnStandIn(t *testing.T) {
	cc := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: campaigns.RoleScribe}
	var buf bytes.Buffer
	if err := blockImage(cc, &Entity{ID: "e1", Name: "Maric", StandIn: &StandIn{Figure: "guard"}}, nil, "csrf").Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"/static/img/standins/guard.svg", "Stand-in: Guard", "Add its own"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, "From the tag") {
		t.Error("a drawn stand-in must not claim to come from a tag")
	}
}
