package records

import (
	"context"
	"encoding/json"
	"errors"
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
	// imaged is the picture UpdateImage set, and order the calls in turn.
	imaged string
	order  []string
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
	f.order = append(f.order, "fields")
	return nil
}
func (f *tokenPages) CheckImagePath(_ context.Context, _, path string) error {
	if path == "99999999-9999-9999-9999-999999999999" {
		return errors.New("not a picture of this campaign")
	}
	return nil
}
func (f *tokenPages) UpdateImage(_ context.Context, _, path string) error {
	f.imaged = path
	f.order = append(f.order, "image")
	return nil
}

// tokenPictures answers TokenPicture from a map of id to source.
type tokenPictures map[string]string

func (p tokenPictures) TokenPicture(_ context.Context, _, id string) (string, error) {
	if src, ok := p[id]; ok {
		return src, nil
	}
	return "", errors.New("not a picture of this campaign")
}

const (
	broughtPic = "44444444-4444-4444-4444-444444444444"
	libraryPic = "55555555-5555-5555-5555-555555555555"
	droppedPic = "66666666-6666-6666-6666-666666666666"
)

var testPictures = tokenPictures{broughtPic: "art.example.com", libraryPic: "", droppedPic: "drop", "11111111-1111-1111-1111-111111111111": ""}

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

func TestTokenKind_NamedPicture(t *testing.T) {
	tests := []struct {
		name, page, picture string
		pictures            TokenPictureAPI
		wantErr, want       string
		wantWarn            string
	}{
		{"brought by link, page had none", "Dire Wolf", broughtPic, testPictures, "", "Give Dire Wolf a picture from art.example.com as its picture, and a token from it: Bone frame.", ""},
		{"sent to a drop link", "Dire Wolf", droppedPic, testPictures, "", "a picture your AI app sent as its picture", ""},
		{"from the library replaces the page's picture", "Goblin Sneak", libraryPic, testPictures, "", "a picture already in the campaign", "replaces the picture"},
		{"the page's own picture by id is just a token", "Goblin Sneak", "11111111-1111-1111-1111-111111111111", testPictures, "", "Make a token for Goblin Sneak from its picture", ""},
		{"an id of no picture here", "Dire Wolf", "77777777-7777-7777-7777-777777777777", testPictures, "no picture of this campaign", "", ""},
		{"not an id", "Dire Wolf", "https://art.example.com/wolf.png", testPictures, "is not a picture id", "", ""},
		{"key off on this site", "Dire Wolf", broughtPic, nil, "isn't available", "", ""},
		{"page without a picture says how to give one", "Dire Wolf", "", testPictures, "give picture", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := map[string]any{"page": tt.page, "frame": "bone"}
			if tt.picture != "" {
				f["picture"] = tt.picture
			}
			p := TokenKind{Pages: newTokenPages(), Pictures: tt.pictures}.Plan(context.Background(), "c1", director, tokenRec(f))
			if tt.wantErr != "" {
				if !strings.Contains(p.Error, tt.wantErr) {
					t.Fatalf("error = %q, want %q", p.Error, tt.wantErr)
				}
				return
			}
			if p.Error != "" {
				t.Fatalf("unexpected error %q", p.Error)
			}
			if !strings.Contains(p.Summary, tt.want) {
				t.Errorf("summary = %q, want %q", p.Summary, tt.want)
			}
			if got := TokenClientPicture(p.Client); got != tt.picture {
				t.Errorf("the browser draws from %q, want %q", got, tt.picture)
			}
			warned := strings.Join(p.Warnings, " ")
			if tt.wantWarn != "" && !strings.Contains(warned, tt.wantWarn) {
				t.Errorf("warnings = %v, want %q", p.Warnings, tt.wantWarn)
			}
			if tt.wantWarn == "" && strings.Contains(warned, "replaces the picture") {
				t.Errorf("warned of replacing a picture: %v", p.Warnings)
			}
		})
	}
}

func TestTokenKind_ApplyNamedPictureSetsItFirst(t *testing.T) {
	f := newTokenPages()
	r := tokenRec(map[string]any{"page": "Dire Wolf", "frame": "bone", "picture": broughtPic})
	r.Generated = `{"token":"33333333-3333-3333-3333-333333333333"}`
	if err := (TokenKind{Pages: f, Pictures: testPictures}).Apply(context.Background(), "c1", director, r); err != nil {
		t.Fatal(err)
	}
	if f.imaged != broughtPic {
		t.Fatalf("page picture = %q, want %q", f.imaged, broughtPic)
	}
	if strings.Join(f.order, ",") != "image,fields" {
		t.Errorf("calls = %v, want the picture before the token", f.order)
	}

	t.Run("nothing drawn changes neither", func(t *testing.T) {
		f := newTokenPages()
		r := r
		r.Generated = ""
		if err := (TokenKind{Pages: f, Pictures: testPictures}).Apply(context.Background(), "c1", director, r); err == nil {
			t.Fatal("applied without a drawn token")
		}
		if len(f.order) != 0 {
			t.Errorf("calls = %v, want none", f.order)
		}
	})

	t.Run("the page's own picture is not set again", func(t *testing.T) {
		f := newTokenPages()
		r := tokenRec(map[string]any{"page": "Goblin Sneak", "frame": "bone", "picture": "11111111-1111-1111-1111-111111111111"})
		r.Generated = `{"token":"33333333-3333-3333-3333-333333333333"}`
		if err := (TokenKind{Pages: f, Pictures: testPictures}).Apply(context.Background(), "c1", director, r); err != nil {
			t.Fatal(err)
		}
		if f.imaged != "" {
			t.Errorf("set the picture again: %q", f.imaged)
		}
	})
}

func TestTokenKind_ApplyChecksBothBeforeWriting(t *testing.T) {
	f := newTokenPages()
	r := tokenRec(map[string]any{"page": "Dire Wolf", "frame": "bone", "picture": broughtPic})
	r.Generated = `{"token":"99999999-9999-9999-9999-999999999999"}`
	if err := (TokenKind{Pages: f, Pictures: testPictures}).Apply(context.Background(), "c1", director, r); err == nil {
		t.Fatal("applied with a token the page may not use")
	}
	if len(f.order) != 0 {
		t.Errorf("calls = %v: the page picture changed though the token was refused", f.order)
	}
}
