package app

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/dmscreen"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

// dmHandsAdapter names the players behind the raised hands.
type dmHandsAdapter struct {
	entities entities.EntityService
	members  campaigns.CampaignService
}

// HandOwners lists everyone who plays: all members but the owner and the
// co-DMs, each with their first hero by name, when the viewer may see it.
func (a *dmHandsAdapter) HandOwners(ctx context.Context, campaignID string, v dmscreen.Viewer) (map[string]dmscreen.HandOwner, error) {
	members, err := a.members.ListMembers(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]dmscreen.HandOwner, len(members))
	for _, m := range members {
		if m.Role == campaigns.RoleOwner {
			continue
		}
		granted, err := a.members.IsUserDmGranted(ctx, campaignID, m.UserID)
		if err != nil {
			return nil, err
		}
		if !granted {
			out[m.UserID] = dmscreen.HandOwner{Name: m.DisplayName}
		}
	}
	heroes, err := a.entities.ListClaimed(ctx, campaignID, v.Role, v.UserID)
	if err != nil {
		return nil, err
	}
	for i := range heroes {
		e := &heroes[i]
		if e.OwnerUserID == nil {
			continue
		}
		who, ok := out[*e.OwnerUserID]
		if !ok || (who.Hero != "" && who.Hero <= e.Name) {
			continue
		}
		who.Hero, who.HeroID, who.Portrait = e.Name, e.ID, heroPortrait(ctx, e.ImagePath)
		out[*e.OwnerUserID] = who
	}
	return out, nil
}

// heroPortrait is the small picture of a hero's page, empty without one.
func heroPortrait(ctx context.Context, imagePath *string) string {
	if imagePath == nil || *imagePath == "" {
		return ""
	}
	return layouts.MediaThumbURL(ctx, *imagePath, layouts.AvatarThumbSize)
}

// handLivePublisher puts a raised hand on the Directors' screens, the
// player's own tabs and the GM's Foundry module. bus is bound once the event
// bus exists.
type handLivePublisher struct {
	bus ws.EventBus
}

func (p *handLivePublisher) HandChanged(campaignID string, c dmscreen.HandChange) {
	if p.bus == nil || c.UserID == "" {
		return
	}
	msg := ws.NewMessage(ws.MsgHandChanged, campaignID, c.UserID, c)
	msg.AllowedUsers = []string{c.UserID}
	p.bus.Publish(msg)
}
