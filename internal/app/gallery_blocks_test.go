package app

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/armory"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/npcs"
)

// The two gallery blocks must ask as the reader: asked as nobody, they leave
// out a page shared with only that player.
func TestGalleryBlocksAskAsTheReader(t *testing.T) {
	type asked struct {
		campaign string
		role     int
		user     string
		limit    int
	}
	bctx := entities.BlockRenderContext{
		CC:     &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RolePlayer, IsMember: true},
		UserID: "pat",
	}
	want := asked{"c1", int(permissions.RolePlayer), "pat", 8}

	var got asked
	npcGalleryBlock(func(_ context.Context, c string, role int, u string, n int) ([]npcs.NPCCard, error) {
		got = asked{c, role, u, n}
		return nil, nil
	})(bctx)
	if got != want {
		t.Errorf("NPC gallery asked %+v, want %+v", got, want)
	}

	got = asked{}
	armoryPreviewBlock(func(_ context.Context, c string, role int, u string, n int) ([]armory.ItemCard, error) {
		got = asked{c, role, u, n}
		return nil, nil
	})(bctx)
	if got != want {
		t.Errorf("Armory preview asked %+v, want %+v", got, want)
	}
}
