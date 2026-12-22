// campaign_card.go builds a campaign's card: the one people see on My
// campaigns, which the Campaign tab in Campaign settings previews.

package campaigns

import (
	"strings"

	"github.com/a-h/templ"
	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
)

// CampaignCardView is the campaign as its card shows it to people.
type CampaignCardView struct {
	Name, Description string
	// Cover and Emblem are media paths; empty draws them from the colour and
	// the name's first letter, as the settings banner does.
	Cover, Emblem string
	Public        bool
	Faces         []DeskFace
	// Visitor is the card on Discover, read by people outside the campaign:
	// it leaves out the row of faces and the word Public, true of every one.
	Visitor bool
}

// campaignCardFaces is how many faces the card's row has room for.
const campaignCardFaces = 5

// campaignCardOf builds the card from the campaign and its members, who come
// in the order they are listed (the owner first). Only members the viewer may
// see belong in the list; an address they may not see must already be gone,
// since a face with no name takes its letter from it.
func campaignCardOf(c *Campaign, members []CampaignMember) CampaignCardView {
	v := CampaignCardView{
		Name:   c.Name,
		Emblem: strings.TrimSpace(c.ParseSettings().BrandLogo),
		Public: c.IsPublic,
	}
	if c.Description != nil {
		v.Description = strings.TrimSpace(*c.Description)
	}
	if c.BackdropPath != nil {
		v.Cover = strings.TrimSpace(*c.BackdropPath)
	}
	for _, m := range members {
		if len(v.Faces) == campaignCardFaces {
			break
		}
		f := DeskFace{Name: memberShownName(m), Hue: faceHue(m.UserID)}
		if m.AvatarPath != nil {
			f.Avatar = strings.TrimSpace(*m.AvatarPath)
		}
		v.Faces = append(v.Faces, f)
	}
	return v
}

// campaignCardLook is the campaign's own colour and heading face for its card
// on My campaigns, which belongs to no campaign itself.
func campaignCardLook(c *Campaign) templ.SafeCSS {
	return layouts.CampaignCardLook(c.ParseSettings().AccentColor, campaignCardFont(c))
}

// campaignCardFonts is the @font-face rules those cards need.
func campaignCardFonts(list []Campaign) string {
	looks := make([]*layouts.AppearanceData, 0, len(list))
	for i := range list {
		looks = append(looks, campaignCardFont(&list[i]))
	}
	return layouts.CampaignCardFontsCSS(looks)
}

// campaignCardFont is the part of the campaign's look that decides the face
// its name is set in; nil when the owner has never opened Customize.
func campaignCardFont(c *Campaign) *layouts.AppearanceData {
	ap := c.ParseSettings().Appearance
	if ap == nil {
		return nil
	}
	return &layouts.AppearanceData{HeadingFont: ap.HeadingFont, PageLook: ap.PageLook, StyleKit: ap.StyleKit}
}
