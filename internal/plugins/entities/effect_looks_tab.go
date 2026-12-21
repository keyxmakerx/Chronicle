package entities

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"sort"
	"strings"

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

// heroStyleRow is one hero in the tab's "Who uses what" list: the hero's
// name, class and the style they picked for every ability ("" when they
// follow the campaign's).
type heroStyleRow struct {
	Name  string `json:"name"`
	Class string `json:"class,omitempty"`
	Style string `json:"style,omitempty"`
}

// heroStylesJSON lists the campaign's heroes and their styles, by name, for
// the owner's tab; "[]" when there are none or they can't be read.
func heroStylesJSON(ctx context.Context, heroes func(context.Context, string) ([]Entity, error), campaignID string) string {
	rows := []heroStyleRow{}
	if heroes != nil {
		list, err := heroes(ctx, campaignID)
		if err != nil {
			slog.Warn("listing heroes for their styles failed", slog.String("campaign_id", campaignID), slog.Any("error", err))
		}
		for _, e := range list {
			row := heroStyleRow{Name: e.Name}
			if c, ok := e.FieldsData["class"].(string); ok {
				row.Class = strings.TrimSpace(c)
			}
			row.Style = tokenEffectsOf(e.FieldsData[TokenEffectsFieldKey])[campaigns.EveryAbilityKey][campaigns.StyleLookKey]
			rows = append(rows, row)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return strings.ToLower(rows[i].Name) < strings.ToLower(rows[j].Name) })
	b, err := json.Marshal(rows)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// EffectLooksTabFactory contributes the "Tokens and effects" tab: how each
// condition looks on a token unless something closer says otherwise, which
// looks players may pick for their heroes, and looks set on an ability by
// name wherever it is used. A creature's or hero's own looks are set on its
// page, in the Hero stage's Effects tab. heroes lists the campaign's heroes
// for the Hero styles' "Who uses what"; nil lists none.
func EffectLooksTabFactory(heroes func(ctx context.Context, campaignID string) ([]Entity, error)) func(*campaigns.CampaignContext) campaigns.CustomizeTab {
	return func(cc *campaigns.CampaignContext) campaigns.CustomizeTab {
		return campaigns.CustomizeTab{
			ID:        EffectLooksTabID,
			Label:     "Tokens and effects",
			Icon:      "fa-solid fa-wand-sparkles",
			SortOrder: 32,
			Section:   EffectLooksSection,
			Content: templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
				return effectLooksSection(cc.Campaign.ID, effectLooksJSON(cc), heroStylesJSON(ctx, heroes, cc.Campaign.ID)).Render(ctx, w)
			}),
			Here:  "How effects look on tokens",
			Blurb: "The campaign style heroes play in, the styles and shapes they may pick, and how bleeding, dazed, restrained and the other conditions look on tokens in Foundry.",
			Finds: []campaigns.CustomizeFind{
				{Label: "Hero styles", Words: "style styles ember hallowed grave wild void shape shapes hero heroes healing ward judgment blade"},
				{Label: "Condition looks", Words: "effect effects condition conditions animation token bleeding dazed frightened restrained slowed weakened"},
				{Label: "Ability looks", Words: "ability abilities action actions monster creature boss look"},
			},
		}
	}
}
