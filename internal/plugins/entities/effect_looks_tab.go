package entities

import (
	"context"
	"encoding/json"
	"io"

	"github.com/a-h/templ"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// EffectLooksTabID is the Customize tab's id and EffectLooksSection the draft
// section its changes live in; the section's owner is
// internal/app/customize_effectlooks.go.
const (
	EffectLooksTabID   = "tokens-effects"
	EffectLooksSection = "effectlooks"
)

// effectLooksJSON is the campaign's saved effect looks as the tab starts from:
// "{}" when the owner has chosen nothing.
func effectLooksJSON(cc *campaigns.CampaignContext) string {
	looks := cc.Campaign.ParseSettings().EffectLooks
	if looks == nil {
		return "{}"
	}
	b, err := json.Marshal(looks)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// EffectLooksTabFactory contributes the "Tokens and effects" tab: how each
// condition looks on a token unless something closer says otherwise, which
// looks players may pick for their heroes, and looks set on an ability by
// name wherever it is used. A creature's or hero's own looks are set on its
// page, in the Hero stage's Effects tab.
func EffectLooksTabFactory() func(*campaigns.CampaignContext) campaigns.CustomizeTab {
	return func(cc *campaigns.CampaignContext) campaigns.CustomizeTab {
		return campaigns.CustomizeTab{
			ID:        EffectLooksTabID,
			Label:     "Tokens and effects",
			Icon:      "fa-solid fa-wand-sparkles",
			SortOrder: 32,
			Section:   EffectLooksSection,
			Content: templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
				return effectLooksSection(cc.Campaign.ID, effectLooksJSON(cc)).Render(ctx, w)
			}),
			Here:  "How conditions look on tokens",
			Blurb: "How bleeding, dazed, restrained and the other conditions look on tokens in Foundry, per campaign and per ability.",
			Finds: []campaigns.CustomizeFind{
				{Label: "Condition looks", Words: "effect effects condition conditions animation token bleeding dazed frightened restrained slowed weakened"},
				{Label: "Ability looks", Words: "ability abilities action actions monster creature boss look"},
			},
		}
	}
}
