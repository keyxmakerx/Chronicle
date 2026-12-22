// settings_campaign.go builds Campaign settings' Campaign tab: the campaign's
// name and description, who can see it, where new pages start, how it looks
// (with the way into the Customizer and a line per Customize area), and the
// card people see on My campaigns. Each setting reuses the desk's blank for
// it, so the tab, the board's flips and the old links save through the same
// routes with the same words.

package campaigns

// CampaignTab is the Campaign tab's page.
type CampaignTab struct {
	Campaign *Campaign
	// Name and Description are typed into fields that save when left.
	Name, Description *DeskBlank
	// Access and Pages are two-way choices that save when pressed.
	Access, Pages *DeskBlank
	// Preview opens Home as a player or a guest sees it.
	Preview DeskLine
	Look    LookSummary
	// CustomizerHref opens the Customizer at its front page and PicturesHref
	// at Look, where the emblem and the cover are chosen; Customize are the
	// other Customize areas, the header brush and the Store icon, one row each.
	CustomizerHref, PicturesHref string
	Customize                    []DeskLine
	// Card is what the campaign's card on My campaigns shows.
	Card CampaignCardView
}

// campaignTabOf builds the tab from the desk's inputs. The Look row is the
// strip at the top of Look, so the Customize list starts after it.
func campaignTabOf(c *Campaign, in DeskInputs) CampaignTab {
	t := CampaignTab{
		Campaign:       c,
		Name:           nameLine(c).Values[0].Blank,
		Description:    descriptionLine(c).Values[0].Blank,
		Access:         publicLine(c).Values[0].Blank,
		Pages:          pagesLine(c).Values[0].Blank,
		Preview:        previewLine(c),
		Look:           in.Look,
		CustomizerHref: deskHref(c.ID, "/customize"),
		PicturesHref:   deskHref(c.ID, "/customize/look"),
		Card:           campaignCardOf(c, in.Members),
	}
	if lines := customizeLines(c, in); len(lines) > 1 {
		t.Customize = lines[1:]
	}
	return t
}

// choiceOn reports whether a choice's option is the one stored.
func choiceOn(b *DeskBlank, o DeskOption) bool { return b != nil && b.Value == o.Value }
