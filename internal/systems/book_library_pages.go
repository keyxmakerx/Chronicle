package systems

import (
	"context"
	"log/slog"
	"net/url"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// yourPagesLimit bounds the campaign pages listed under one rule. The query
// asks for one more so the list can say "and more" instead of walking every
// page of a large campaign.
const yourPagesLimit = 50

// YourPagesCategory is the Used by group that holds a campaign's own pages.
// It is not a manifest category, so it cannot clash with one.
const YourPagesCategory = "your_pages"

// RulePage is a campaign page that links a rule: its name and kind, never
// its body.
type RulePage struct {
	ID       string
	Name     string
	TypeName string
}

// RulePageLinks finds the pages of a campaign that link a rule. The entities
// plugin implements it behind an adapter, so this package never reads
// another plugin's tables. The reader's role and account are what decide
// which pages come back; a page they may not open is never in the answer.
type RulePageLinks interface {
	PagesLinkingRule(ctx context.Context, campaignID string, hrefs []string, r RulesReader, seesSecrets bool, limit int) (pages []RulePage, more bool, err error)
}

// SetRulePageLinks wires the lookup of campaign pages that link a rule.
// Without it a rule's Used by lists package data only.
func (h *SystemHandler) SetRulePageLinks(l RulePageLinks) {
	h.rulePages = l
}

// ruleLinkHrefs are the targets a link to a rule can hold in a page body:
// the current form and the older slash form.
func ruleLinkHrefs(root, cat, slug string) []string {
	c, s := url.PathEscape(cat), url.PathEscape(slug)
	return []string{root + "#library__" + c + "__" + s, root + "#library/" + c + "/" + s}
}

// yourPages is the "Your pages" group of one rule, or nil when no page
// the reader may open links it. A failed lookup drops the group and logs: the
// rule itself still opens.
func (h *SystemHandler) yourPages(c *echo.Context, director bool, cat, slug string) *LibraryUseGroup {
	cc := campaigns.GetCampaignContext(c)
	if h.rulePages == nil || cc == nil {
		return nil
	}
	r := rulesReader(c, cc)
	r.Actor.UserID = auth.GetUserID(c)
	r.Actor.IsDirector = director
	// A Director previewing the player view reads as a player, so the list
	// is the one a player would get.
	preview := bookViewerIsDirector(cc) && !director
	if preview {
		r.Role = int(campaigns.RolePlayer)
	}
	seesSecrets := !preview && r.Role >= int(campaigns.RoleScribe)

	root := rulesRoot(c)
	pages, more, err := h.rulePages.PagesLinkingRule(c.Request().Context(), cc.Campaign.ID,
		ruleLinkHrefs(root, cat, slug), r, seesSecrets, yourPagesLimit)
	if err != nil {
		slog.Warn("rule pages lookup failed", slog.String("campaign_id", cc.Campaign.ID), slog.Any("error", err))
		return nil
	}
	if len(pages) == 0 {
		return nil
	}
	base := "/campaigns/" + url.PathEscape(cc.Campaign.ID) + "/entities/"
	items := make([]LibraryUse, 0, len(pages))
	for _, p := range pages {
		items = append(items, LibraryUse{Name: p.Name, Meta: p.TypeName, URL: base + url.PathEscape(p.ID)})
	}
	return &LibraryUseGroup{Category: YourPagesCategory, Label: "Your pages", Count: len(items), Items: items, More: more}
}
