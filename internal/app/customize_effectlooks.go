package app

import (
	"context"
	"encoding/json"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

// customizeSectionEffectLooks is the draft key for how conditions look on
// tokens (the "Tokens and effects" tab, entities.EffectLooksTabFactory).
const customizeSectionEffectLooks = "effectlooks"

// effectLooksSaver is the slice of the campaign service the section needs.
type effectLooksSaver interface {
	UpdateEffectLooks(ctx context.Context, campaignID string, looks *campaigns.EffectLooks) error
}

// effectLooksLive tells a connected Foundry world that the looks were saved,
// so tokens follow without a reconnect. Its bus is set once the sync socket
// exists; until then, and with none, saving tells nobody.
type effectLooksLive struct {
	bus ws.EventBus
}

// Changed publishes the campaign id alone, to Directors only: the module reads
// the looks again through its own campaign request.
func (l *effectLooksLive) Changed(campaignID string) {
	if l == nil || l.bus == nil || campaignID == "" {
		return
	}
	msg := ws.NewMessage(ws.MsgEffectLooksChanged, campaignID, "", map[string]string{"campaignId": campaignID})
	msg.RequiresDM = true
	l.bus.Publish(msg)
}

// TableRulesChanged publishes the campaign id alone, to Directors only, when
// the table rules are saved on Game & features: the module reads them again
// through its own campaign request. Same bus and timing as the looks.
func (l *effectLooksLive) TableRulesChanged(campaignID string) {
	if l == nil || l.bus == nil || campaignID == "" {
		return
	}
	msg := ws.NewMessage(ws.MsgTableRulesChanged, campaignID, "", map[string]string{"campaignId": campaignID})
	msg.RequiresDM = true
	l.bus.Publish(msg)
}

// newEffectLooksSection builds the "effectlooks" Customize section. The draft
// holds the whole setting as the owner left it (keys starting "_" are the
// save bar's and ignored), so saving replaces what was there; the service
// checks and trims it, and an empty one clears the setting. Owner only, and
// always the request's own campaign.
func newEffectLooksSection(svc effectLooksSaver, live *effectLooksLive) campaigns.CustomizeSection {
	return campaigns.CustomizeSection{
		Key: customizeSectionEffectLooks,
		Apply: func(ctx context.Context, cc *campaigns.CampaignContext, _ string, raw json.RawMessage) (json.RawMessage, error) {
			if cc.MemberRole < campaigns.RoleOwner {
				return nil, apperror.NewForbidden("only campaign owners can change how effects look")
			}
			var looks campaigns.EffectLooks
			if err := json.Unmarshal(raw, &looks); err != nil {
				return nil, apperror.NewBadRequest("the effect looks in the draft are not valid")
			}
			if err := svc.UpdateEffectLooks(ctx, cc.Campaign.ID, &looks); err != nil {
				return nil, err
			}
			live.Changed(cc.Campaign.ID)
			return nil, nil
		},
	}
}
