package entities

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// The picture's Change chip must be drawn for people who can edit, on the
// picture itself rather than behind a hover, and not drawn for everyone else.
func TestBlockImage_ChangeChip(t *testing.T) {
	path := "media/pic.png"
	tests := []struct {
		name     string
		role     campaigns.Role
		image    *string
		wantChip bool
		wantAdd  bool
	}{
		{"scribe with picture sees the chip", campaigns.RoleScribe, &path, true, false},
		{"player with picture sees none", campaigns.RolePlayer, &path, false, false},
		{"scribe without picture sees Add image", campaigns.RoleScribe, nil, false, true},
		{"player without picture sees none", campaigns.RolePlayer, nil, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cc := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: tt.role}
			var buf bytes.Buffer
			if err := blockImage(cc, &Entity{ID: "e1", Name: "Tyne", ImagePath: tt.image}, nil, "csrf").Render(context.Background(), &buf); err != nil {
				t.Fatal(err)
			}
			out := buf.String()
			if got := strings.Contains(out, `aria-label="Change image"`); got != tt.wantChip {
				t.Errorf("chip present = %v, want %v\n%s", got, tt.wantChip, out)
			}
			if got := strings.Contains(out, "Add image"); got != tt.wantAdd {
				t.Errorf("Add image present = %v, want %v", got, tt.wantAdd)
			}
			// Add image is a real button, so Tab and Enter reach it.
			if tt.wantAdd && !strings.Contains(out, `<button type="button" data-pick`) {
				t.Errorf("Add image is not a button\n%s", out)
			}
			if strings.Contains(out, "group-hover") {
				t.Error("the upload control must not be hover-only")
			}
		})
	}
}

// The Editor plate (the Hero stage) is offered only where the token has somewhere to go: a page
// with a picture whose type, or the page itself, declares the token field,
// and only to people who can edit it.
func TestBlockImage_MakeTokenChip(t *testing.T) {
	path := "media/pic.png"
	creature := &EntityType{Fields: []FieldDefinition{{Key: "stamina"}, {Key: TokenFieldKey}}}
	plain := &EntityType{Fields: []FieldDefinition{{Key: "stamina"}}}
	tests := []struct {
		name   string
		role   campaigns.Role
		image  *string
		et     *EntityType
		over   *FieldOverrides
		wantMk bool
	}{
		{"scribe, creature with picture", campaigns.RoleScribe, &path, creature, nil, true},
		{"player, creature with picture", campaigns.RolePlayer, &path, creature, nil, false},
		{"scribe, creature without picture", campaigns.RoleScribe, nil, creature, nil, false},
		{"scribe, type without the field", campaigns.RoleScribe, &path, plain, nil, false},
		{"scribe, no type", campaigns.RoleScribe, &path, nil, nil, false},
		{"scribe, field added on the page", campaigns.RoleScribe, &path, plain, &FieldOverrides{Added: []FieldDefinition{{Key: TokenFieldKey}}}, true},
		{"scribe, field hidden on the page", campaigns.RoleScribe, &path, creature, &FieldOverrides{Hidden: []string{TokenFieldKey}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cc := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: tt.role}
			var buf bytes.Buffer
			e := &Entity{ID: "e1", Name: "Tyne", ImagePath: tt.image, FieldOverrides: tt.over}
			if err := blockImage(cc, e, tt.et, "csrf").Render(context.Background(), &buf); err != nil {
				t.Fatal(err)
			}
			out := buf.String()
			if got := strings.Contains(out, "data-hero-stage"); got != tt.wantMk {
				t.Errorf("Editor tab present = %v, want %v\n%s", got, tt.wantMk, out)
			}
			// None of these types is a hero's, so the stage shows every look.
			if strings.Contains(out, "data-hero=") {
				t.Errorf("a creature page is marked a hero\n%s", out)
			}
			// With the Editor there, the picture is changed in it: no chip.
			if tt.wantMk && strings.Contains(out, "data-pick") {
				t.Errorf("a page with the Editor still has a Change chip\n%s", out)
			}
			if tt.wantMk {
				for _, want := range []string{`data-campaign-id="camp-1"`, `data-entity-id="e1"`, `data-name="Tyne"`, "data-art=", `class="fx-edtab"`, ">Editor</button>"} {
					if !strings.Contains(out, want) {
						t.Errorf("missing %s\n%s", want, out)
					}
				}
			}
		})
	}
}

// A page with no picture wears its tag's picture. Whoever may change the
// picture is told where it comes from, warned when later tags have pictures
// too, and offered a way to add the page's own; a player sees only the picture.
func TestBlockImage_StandIn(t *testing.T) {
	si := &StandIn{ImagePath: "0b0c5a4e-1111-4222-8333-444455556666", Tag: "Guard", Others: []string{"Soldier"}}
	tests := []struct {
		name     string
		role     campaigns.Role
		standIn  *StandIn
		wantPic  bool
		wantMark bool
		wantWarn bool
	}{
		{"scribe sees the mark and warning", campaigns.RoleScribe, si, true, true, true},
		{"player sees the picture only", campaigns.RolePlayer, si, true, false, false},
		{"one tag picture, no warning", campaigns.RoleScribe, &StandIn{ImagePath: si.ImagePath, Tag: "Guard"}, true, true, false},
		{"no stand-in, player sees nothing", campaigns.RolePlayer, nil, false, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cc := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: tt.role}
			var buf bytes.Buffer
			if err := blockImage(cc, &Entity{ID: "e1", Name: "Maric", StandIn: tt.standIn}, nil, "csrf").Render(context.Background(), &buf); err != nil {
				t.Fatal(err)
			}
			out := buf.String()
			if got := strings.Contains(out, si.ImagePath); got != tt.wantPic {
				t.Errorf("picture shown = %v, want %v\n%s", got, tt.wantPic, out)
			}
			if got := strings.Contains(out, "From the tag Guard"); got != tt.wantMark {
				t.Errorf("mark shown = %v, want %v", got, tt.wantMark)
			}
			if got := strings.Contains(out, "standin-warn"); got != tt.wantWarn {
				t.Errorf("warning shown = %v, want %v", got, tt.wantWarn)
			}
			if tt.wantMark && !strings.Contains(out, "Add its own") {
				t.Error("an editor must be offered a picture of the page's own")
			}
		})
	}
}
