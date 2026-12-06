package records

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

const (
	artPic  = "11111111-1111-1111-1111-111111111111"
	artLoop = "22222222-2222-2222-2222-222222222222"
)

// artWorld is a campaign with creatures (whose sheet takes a token, one of
// them GM-only), and places (no token).
func artWorld() *Lookups {
	creature := entities.EntityType{ID: 101, Name: "Creature", Fields: []entities.FieldDefinition{{Key: entities.TokenFieldKey, Type: "image"}}}
	secret := entities.EntityType{ID: 102, Name: "Secret", Fields: []entities.FieldDefinition{{Key: entities.TokenFieldKey, Type: "image", GMOnly: true}}}
	place := entities.EntityType{ID: 103, Name: "Place"}

	pic := "/media/x/goblin.png"
	goblin := page("goblin", "Goblin", "Creature", false)
	goblin.EntityTypeID, goblin.ImagePath = creature.ID, &pic
	goblin.FieldsData = map[string]any{entities.TokenFieldKey: artPic, entities.TokenLoopFieldKey: artLoop, entities.TokenMotionFieldKey: "moving", entities.FramedImageFieldKey: artPic}
	ogre := page("ogre", "Ogre", "Creature", false)
	ogre.EntityTypeID = creature.ID
	ogre.FieldsData = map[string]any{entities.TokenFieldKey: artPic, entities.TokenLoopFieldKey: artLoop, entities.TokenMotionFieldKey: "still"}
	wraith := page("wraith", "Wraith", "Creature", false)
	wraith.EntityTypeID = creature.ID
	spy := page("spy", "The Spy", "Secret", false)
	spy.EntityTypeID = secret.ID
	spy.FieldsData = map[string]any{entities.TokenFieldKey: artPic}
	inn := page("inn", "The Inn", "Place", false)
	inn.EntityTypeID = place.ID

	l := world()
	l.Pages = &fakePages{all: []entities.Entity{goblin, ogre, wraith, spy, inn}, types: []entities.EntityType{creature, secret, place}}
	return l
}

// read_page says what art a page has without ever naming a file, and says
// nothing about a token the reader may not see.
func TestLookups_PageArt(t *testing.T) {
	l := artWorld()
	tests := []struct {
		name, page string
		a          Actor
		want, not  []string
	}{
		{"moving token and portrait", "Goblin", owner, []string{"Picture: yes", "Token: yes, moving", "Framed portrait: yes"}, []string{artLoop, "goblin.png"}},
		{"a loop that is switched off reads as still", "Ogre", owner, []string{"Picture: no", "Token: yes, still", "Framed portrait: no"}, nil},
		{"no token yet", "Wraith", player, []string{"Token: no"}, nil},
		{"a page that takes no token says nothing of one", "The Inn", owner, []string{"Picture: no"}, []string{"Token", "Framed portrait"}},
		{"a Director sees a GM-only token", "The Spy", owner, []string{"Token: yes, still"}, nil},
		{"a player's AI learns nothing of a GM-only token", "The Spy", player, []string{"Picture: no"}, []string{"Token", "Framed portrait"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ans := l.Answer(context.Background(), camp, tt.a, []Record{lookup("page", map[string]any{"name": tt.page})})
			if ans[0].Error != "" {
				t.Fatalf("error = %q", ans[0].Error)
			}
			for _, w := range tt.want {
				if !strings.Contains(ans[0].Text, w) {
					t.Errorf("answer lacks %q:\n%s", w, ans[0].Text)
				}
			}
			for _, w := range tt.not {
				if strings.Contains(ans[0].Text, w) {
					t.Errorf("answer leaks %q:\n%s", w, ans[0].Text)
				}
			}
		})
	}
}

// list_pages' missing filter finds pages without art, counts tokens only on
// pages that take one, and refuses a word it does not know.
func TestLookups_PagesMissingArt(t *testing.T) {
	l := artWorld()
	tests := []struct {
		name, missing string
		a             Actor
		want, not     []string
		wantErr       bool
	}{
		{"no token", "token", owner, []string{"Wraith (no art)"}, []string{"Goblin", "Ogre", "The Inn", "The Spy"}, false},
		{"no picture", "pictures", owner, []string{"Ogre (has token)", "Wraith", "The Inn (no art)", "The Spy"}, []string{"Goblin"}, false},
		{"no portrait", "portrait", owner, []string{"Ogre", "Wraith", "The Spy"}, []string{"Goblin", "The Inn"}, false},
		{"any art", "art", owner, []string{"Ogre", "Wraith", "The Inn"}, []string{"Goblin ("}, false},
		{"a GM-only token never counts for a player", "token", player, []string{"Wraith"}, []string{"The Spy"}, false},
		{"an unknown word", "sound", owner, nil, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ans := l.Answer(context.Background(), camp, tt.a, []Record{lookup("pages", map[string]any{"missing": tt.missing})})
			if (ans[0].Error != "") != tt.wantErr {
				t.Fatalf("error = %q", ans[0].Error)
			}
			for _, w := range tt.want {
				if !strings.Contains(ans[0].Text, w) {
					t.Errorf("answer lacks %q:\n%s", w, ans[0].Text)
				}
			}
			for _, w := range tt.not {
				if strings.Contains(ans[0].Text, w) {
					t.Errorf("answer has %q:\n%s", w, ans[0].Text)
				}
			}
		})
	}
	ans := l.Answer(context.Background(), camp, owner, []Record{lookup("pages", map[string]any{"missing": "token", "type": "Place"})})
	if !strings.Contains(ans[0].Text, "No page here is missing its token") {
		t.Errorf("an empty filtered list should say so, got %q / %q", ans[0].Text, ans[0].Error)
	}
}
