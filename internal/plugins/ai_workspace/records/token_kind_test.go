package records

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

type tokenPages struct {
	pages   map[string]*entities.Entity
	types   []entities.EntityType
	patched map[string]any
	patchOn string
}

func (f *tokenPages) GetBySlug(_ context.Context, _, slug string) (*entities.Entity, error) {
	if e, ok := f.pages[slug]; ok {
		return e, nil
	}
	return nil, nil
}
func (f *tokenPages) GetEntityTypes(context.Context, string) ([]entities.EntityType, error) {
	return f.types, nil
}
func (f *tokenPages) MergeFields(_ context.Context, id string, patch map[string]any) error {
	f.patchOn, f.patched = id, patch
	return nil
}

func newTokenPages() *tokenPages {
	pic := "11111111-1111-1111-1111-111111111111"
	return &tokenPages{
		types: []entities.EntityType{{ID: 1, Slug: "creatures"}, {ID: 2, Slug: "location"}},
		pages: map[string]*entities.Entity{
			"goblin-sneak": {ID: "e1", CampaignID: "c1", Name: "Goblin Sneak", EntityTypeID: 1, ImagePath: &pic},
			"dire-wolf":    {ID: "e2", CampaignID: "c1", Name: "Dire Wolf", EntityTypeID: 1},
			"the-mill":     {ID: "e3", CampaignID: "c1", Name: "The Mill", EntityTypeID: 2, ImagePath: &pic},
			"old-goblin": {ID: "e4", CampaignID: "c1", Name: "Old Goblin", EntityTypeID: 1, ImagePath: &pic,
				FieldsData: map[string]any{entities.TokenFieldKey: "22222222-2222-2222-2222-222222222222"}},
		},
	}
}

func tokenRec(fields map[string]any) Record {
	return Record{Kind: "token", Action: ActionCreate, Fields: fields}
}

var director = Actor{UserID: "u1", Role: permissions.RoleOwner}

func TestTokenKind_Plan(t *testing.T) {
	tests := []struct {
		name    string
		a       Actor
		fields  map[string]any
		action  string
		wantErr string
		want    string
	}{
		{"frame by id and colour by name", director, map[string]any{"page": "Goblin Sneak", "frame": "rustiron", "colour": "green"}, "", "", "Make a token for Goblin Sneak from its picture: Rusted iron frame, green."},
		{"frame by its picker name, hex colour, square", director, map[string]any{"page": "Goblin Sneak", "frame": "Weathered bronze", "colour": "#AABBCC", "shape": "square"}, "", "", "Weathered bronze frame, #aabbcc, square."},
		{"a player's key", Actor{UserID: "u2", Role: permissions.RolePlayer}, map[string]any{"page": "Goblin Sneak", "frame": "bone"}, "", "only the Director", ""},
		{"no such page", director, map[string]any{"page": "Nobody", "frame": "bone"}, "", "no page called", ""},
		{"a place has no token", director, map[string]any{"page": "The Mill", "frame": "bone"}, "", "not a character or creature page", ""},
		{"no picture yet", director, map[string]any{"page": "Dire Wolf", "frame": "bone"}, "", "has no picture yet", ""},
		{"no frame", director, map[string]any{"page": "Goblin Sneak"}, "", "frame: pick one", ""},
		{"unknown frame", director, map[string]any{"page": "Goblin Sneak", "frame": "glitter"}, "", "is not a frame", ""},
		{"unknown colour", director, map[string]any{"page": "Goblin Sneak", "frame": "bone", "colour": "chartreuse-ish"}, "", "is not a colour", ""},
		{"square on a round-only frame", director, map[string]any{"page": "Goblin Sneak", "frame": "fire", "shape": "square"}, "", "round only", ""},
		{"removing", director, map[string]any{"page": "Goblin Sneak", "frame": "bone"}, ActionDelete, "can't be removed", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			k := TokenKind{Pages: newTokenPages()}
			r := tokenRec(tt.fields)
			if tt.action != "" {
				r.Action = tt.action
			}
			p := k.Plan(context.Background(), "c1", tt.a, r)
			if tt.wantErr != "" {
				if !strings.Contains(p.Error, tt.wantErr) {
					t.Fatalf("error = %q, want it to say %q", p.Error, tt.wantErr)
				}
				return
			}
			if p.Error != "" {
				t.Fatalf("unexpected error %q", p.Error)
			}
			if !strings.HasSuffix(p.Summary, tt.want) {
				t.Errorf("summary = %q, want it to end %q", p.Summary, tt.want)
			}
			if TokenClientPicture(p.Client) != "11111111-1111-1111-1111-111111111111" {
				t.Errorf("client plan %q does not name the page's picture", p.Client)
			}
		})
	}
}

func TestTokenKind_PlanWarnsBeforeReplacing(t *testing.T) {
	p := TokenKind{Pages: newTokenPages()}.Plan(context.Background(), "c1", director, tokenRec(map[string]any{"page": "Old Goblin", "frame": "bone"}))
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "replaces the token") {
		t.Fatalf("warnings = %v", p.Warnings)
	}
}

func TestTokenKind_Apply(t *testing.T) {
	rec := tokenRec(map[string]any{"page": "Goblin Sneak", "frame": "rustiron", "colour": "green"})

	t.Run("nothing drawn changes nothing", func(t *testing.T) {
		f := newTokenPages()
		if err := (TokenKind{Pages: f}).Apply(context.Background(), "c1", director, rec); err == nil || !strings.Contains(err.Error(), "could not be drawn") {
			t.Fatalf("err = %v", err)
		}
		if f.patched != nil {
			t.Fatal("wrote fields without a drawn token")
		}
	})

	t.Run("a bad id changes nothing", func(t *testing.T) {
		f := newTokenPages()
		r := rec
		r.Generated = `{"token":"../etc/passwd"}`
		if err := (TokenKind{Pages: f}).Apply(context.Background(), "c1", director, r); err == nil {
			t.Fatal("accepted a token that is not a media id")
		}
		if f.patched != nil {
			t.Fatal("wrote fields for a bad id")
		}
	})

	t.Run("the drawn token is written with its look, still", func(t *testing.T) {
		f := newTokenPages()
		r := rec
		r.Generated = `{"token":"33333333-3333-3333-3333-333333333333","place":{"img":{"x":550,"y":550,"s":1.2},"fr":{"x":0,"y":0,"w":1100,"h":1100}}}`
		if err := (TokenKind{Pages: f}).Apply(context.Background(), "c1", director, r); err != nil {
			t.Fatal(err)
		}
		if f.patchOn != "e1" {
			t.Fatalf("patched %q, want e1", f.patchOn)
		}
		if f.patched[entities.TokenFieldKey] != "33333333-3333-3333-3333-333333333333" {
			t.Errorf("token_image = %v", f.patched[entities.TokenFieldKey])
		}
		if v, ok := f.patched[entities.TokenLoopFieldKey]; !ok || v != nil {
			t.Errorf("token_loop = %v, want cleared", v)
		}
		if f.patched[entities.TokenMotionFieldKey] != entities.TokenMotionStill {
			t.Errorf("token_motion = %v", f.patched[entities.TokenMotionFieldKey])
		}
		b, _ := json.Marshal(f.patched[entities.TokenFramingFieldKey])
		for _, want := range []string{`"frame":"rustiron"`, `"colour":"#3c9a4a"`, `"shape":"round"`, `"place"`} {
			if !strings.Contains(string(b), want) {
				t.Errorf("framing %s lacks %s", b, want)
			}
		}
	})

	t.Run("a page that lost its picture since review is refused", func(t *testing.T) {
		f := newTokenPages()
		f.pages["goblin-sneak"].ImagePath = nil
		r := rec
		r.Generated = `{"token":"33333333-3333-3333-3333-333333333333"}`
		if err := (TokenKind{Pages: f}).Apply(context.Background(), "c1", director, r); err == nil {
			t.Fatal("applied to a page with no picture")
		}
	})
}
