package app

import (
	"context"
	"encoding/json"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// customizeSectionEffectLooks is the draft key for how conditions look on
// tokens (the "Tokens and effects" tab, entities.EffectLooksTabFactory).
const customizeSectionEffectLooks = "effectlooks"

// effectLooksSaver is the slice of the campaign service the section needs.
type effectLooksSaver interface {
	UpdateEffectLooks(ctx context.Context, campaignID string, looks *campaigns.EffectLooks) error
}

// newEffectLooksSection builds the "effectlooks" Customize section. The draft
// holds the whole setting as the owner left it (keys starting "_" are the
// save bar's and ignored), so saving replaces what was there; the service
// checks and trims it, and an empty one clears the setting. Owner only, and
// always the request's own campaign.
func newEffectLooksSection(svc effectLooksSaver) campaigns.CustomizeSection {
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
			return nil, svc.UpdateEffectLooks(ctx, cc.Campaign.ID, &looks)
		},
	}
}
