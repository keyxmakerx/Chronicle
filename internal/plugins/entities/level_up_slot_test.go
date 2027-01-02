package entities

import (
	"bytes"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// The level-up card slot is drawn only for the player who claimed the page.
// What it loads answers empty for anyone else, but the slot itself must not
// invite the request from a viewer who cannot use it.
func TestLevelUpCardSlotOnlyForTheOwner(t *testing.T) {
	owner := "u-p"
	tests := []struct {
		name   string
		owner  *string
		viewer string
		want   bool
	}{
		{"the claimed player", &owner, "u-p", true},
		{"another member", &owner, "u-o", false},
		{"unclaimed page", nil, "u-p", false},
		{"signed out", &owner, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ent := &Entity{ID: "e1", CampaignID: "c1", Name: "Wren", OwnerUserID: tt.owner}
			var buf bytes.Buffer
			c := withFullPage(entityPageBody(foldTestCC(campaigns.RoleOwner), ent, &EntityType{Slug: "character"}, nil, nil, false, false, false, "", "tok", tt.viewer))
			if err := c.Render(annalsCtx("u-o"), &buf); err != nil {
				t.Fatal(err)
			}
			got := strings.Contains(buf.String(), `hx-get="/campaigns/c1/level-ups/card?hero=e1"`)
			if got != tt.want {
				t.Errorf("slot present = %v, want %v", got, tt.want)
			}
		})
	}
}

// The crafting turn's slot is for the player who claimed the page and for a
// Director; another player's page view never asks for it.
func TestCraftTurnSlotForThePlayerAndDirectors(t *testing.T) {
	owner := "u-p"
	tests := []struct {
		name   string
		owner  *string
		viewer string
		role   campaigns.Role
		want   bool
	}{
		{"the claimed player", &owner, "u-p", campaigns.RolePlayer, true},
		{"a Director", &owner, "u-o", campaigns.RoleOwner, true},
		{"another player", &owner, "u-x", campaigns.RolePlayer, false},
		{"a Scribe", &owner, "u-s", campaigns.RoleScribe, false},
		{"a Director on an unclaimed page", nil, "u-o", campaigns.RoleOwner, false},
		{"signed out", &owner, "", campaigns.RolePlayer, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ent := &Entity{ID: "e1", CampaignID: "c1", Name: "Wren", OwnerUserID: tt.owner}
			var buf bytes.Buffer
			c := withFullPage(entityPageBody(foldTestCC(tt.role), ent, &EntityType{Slug: "character"}, nil, nil, false, false, false, "", "tok", tt.viewer))
			if err := c.Render(annalsCtx("u-o"), &buf); err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(buf.String(), `hx-get="/campaigns/c1/crafting/turn?hero=e1"`); got != tt.want {
				t.Errorf("slot present = %v, want %v", got, tt.want)
			}
		})
	}
}
