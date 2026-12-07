package app

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/dmscreen"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

// dmLevelUpCampaigns is the slice of the campaigns service the DM Screen's
// level-up fold needs, so the screen never reads another plugin's tables.
type dmLevelUpCampaigns interface {
	GetByID(ctx context.Context, id string) (*campaigns.Campaign, error)
	UpdateLevelUpSelfServe(ctx context.Context, campaignID string, on bool) error
	ListMembers(ctx context.Context, campaignID string) ([]campaigns.CampaignMember, error)
}

// dmLevelUpSettingsAdapter keeps the self-serve switch in the campaign's
// settings and names the members an extra can be offered to.
type dmLevelUpSettingsAdapter struct {
	camps dmLevelUpCampaigns
}

func (a dmLevelUpSettingsAdapter) SelfServe(ctx context.Context, campaignID string) (bool, error) {
	c, err := a.camps.GetByID(ctx, campaignID)
	if err != nil {
		return false, err
	}
	if c == nil {
		return false, apperror.NewNotFound("campaign not found")
	}
	return c.ParseSettings().LevelUpSelfServe, nil
}

func (a dmLevelUpSettingsAdapter) SetSelfServe(ctx context.Context, campaignID string, on bool) error {
	return a.camps.UpdateLevelUpSelfServe(ctx, campaignID, on)
}

func (a dmLevelUpSettingsAdapter) Members(ctx context.Context, campaignID string) ([]dmscreen.LevelUpMember, error) {
	list, err := a.camps.ListMembers(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	out := make([]dmscreen.LevelUpMember, 0, len(list))
	for _, m := range list {
		out = append(out, dmscreen.LevelUpMember{UserID: m.UserID, Name: m.DisplayName})
	}
	return out, nil
}

// dmPlayerGroups is the slice of the campaigns player-group service the DM
// Screen's level-up extras need.
type dmPlayerGroups interface {
	ListResolved(ctx context.Context, campaignID string) ([]campaigns.PlayerGroup, error)
	ResolveMembers(ctx context.Context, campaignID, groupID string) ([]string, bool, error)
}

// dmPlayerGroupsAdapter hands the screen the campaign's player groups without
// it importing the campaigns plugin's types or tables.
type dmPlayerGroupsAdapter struct {
	groups dmPlayerGroups
}

func (a dmPlayerGroupsAdapter) List(ctx context.Context, campaignID string) ([]dmscreen.LevelUpGroup, error) {
	list, err := a.groups.ListResolved(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	out := make([]dmscreen.LevelUpGroup, 0, len(list))
	for _, g := range list {
		out = append(out, dmscreen.LevelUpGroup{ID: g.ID, Name: g.Name, UserIDs: g.UserIDs})
	}
	return out, nil
}

func (a dmPlayerGroupsAdapter) Members(ctx context.Context, campaignID, groupID string) ([]string, bool, error) {
	return a.groups.ResolveMembers(ctx, campaignID, groupID)
}

// levelUpLivePublisher puts a ready level-up on its player's browser tabs over
// the hub. bus is bound once the event bus exists; until then the level-up is
// only stored, and the player finds it on the hero's page.
type levelUpLivePublisher struct {
	bus ws.EventBus
}

// Ready sends the player, and only the player, the level-up's id, hero, level
// and story address. StrictAudience keeps it from a Director's tab even when
// the Director runs the campaign, and the browser source keeps it from the
// Foundry module, which has no use for it.
func (p *levelUpLivePublisher) Ready(campaignID, userID string, r dmscreen.LevelUpReady) {
	if p.bus == nil || userID == "" {
		return
	}
	msg := ws.NewMessage(ws.MsgLevelUpReady, campaignID, r.LevelUpID, r)
	msg.AllowedUsers, msg.StrictAudience = []string{userID}, true
	msg.Sources = []string{ws.BrowserSource}
	p.bus.Publish(msg)
}
