package sessions

// A hidden page's name in what players wrote. Reading the party's margin, the
// Director's team sees it underlined and can reveal the page from there. No
// other reader gets the mark, since it would say the page exists.

import (
	"context"
	"html"
	"log/slog"
	"strings"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// HiddenPage is a page no player can open yet.
type HiddenPage struct{ ID, Name string }

// HiddenPageSource lists a campaign's hidden pages that revealing would open
// to every player, longest name first. Ask only for the Director's team.
type HiddenPageSource interface {
	HiddenPages(ctx context.Context, campaignID string) ([]HiddenPage, error)
}

// SetHiddenPages wires the marks. Unset, no name is underlined.
func (h *Handler) SetHiddenPages(s HiddenPageSource) { h.hiddenPages = s }

// markKnown underlines hidden pages' names in the margins' lines. Each margin
// already holds only what this reader may read, so a line its writer kept to
// themselves is never looked at.
func (r *logbookRead) markKnown(view *logbookView, members []campaigns.CampaignMember) {
	if r.h.hiddenPages == nil || !r.cc.CanAuthorDmOnly() {
		return
	}
	players, names := playersOf(r.cc.Campaign, members)
	var lines []*NightItem
	for i := range view.Nights {
		for j := range view.Nights[i].Margin {
			if it := &view.Nights[i].Margin[j]; it.Kind == "line" && players[it.AuthorID] {
				lines = append(lines, it)
			}
		}
	}
	if len(lines) == 0 {
		return
	}
	pages, err := r.h.hiddenPages.HiddenPages(r.c.Request().Context(), r.cc.Campaign.ID)
	if err != nil {
		slog.Warn("sessions: the logbook's hidden names failed", slog.String("campaign_id", r.cc.Campaign.ID), slog.Any("error", err))
		return
	}
	for _, it := range lines {
		it.marked = markNames(it.HTML, pages)
	}
	view.WhoSees = whoSees(names, r.cc.Campaign.IsPublic)
}

// playersOf is everyone in the campaign who is not on the Director's team, by
// id and by name.
func playersOf(c *campaigns.Campaign, members []campaigns.CampaignMember) (map[string]bool, []string) {
	team := map[string]bool{}
	for _, id := range c.ParseSettings().DmGrantIDs {
		team[id] = true
	}
	ids := map[string]bool{}
	var names []string
	for _, m := range members {
		if m.Role < campaigns.RoleOwner && !team[m.UserID] {
			ids[m.UserID] = true
			names = append(names, m.DisplayName)
		}
	}
	return ids, names
}

// whoSees says who a revealed page opens to.
func whoSees(players []string, public bool) string {
	who := "Everyone who joins the campaign"
	if n := len(players); n == 1 {
		who = players[0]
	} else if n > 1 {
		who = strings.Join(players[:n-1], ", ") + " and " + players[n-1]
	}
	if public {
		return who + " will be able to open the page, and so will anyone with the campaign’s link, because the campaign is public."
	}
	return who + " will be able to open the page."
}

// lineWords is a margin line's text as this reader sees it.
func lineWords(it NightItem) string {
	if it.marked != "" {
		return it.marked
	}
	return it.HTML
}

// markNames wraps the first mention of each page's name in a line's stored
// HTML, whole words only. Everything else passes through as it was, and words
// inside a link are left alone: they already lead somewhere. It answers ""
// when nothing was marked.
func markNames(body string, pages []HiddenPage) string {
	var b strings.Builder
	z := xhtml.NewTokenizer(strings.NewReader(body))
	inLink, done := 0, map[string]bool{}
	for {
		switch z.Next() {
		case xhtml.ErrorToken:
			if len(done) == 0 {
				return ""
			}
			return b.String()
		case xhtml.TextToken:
			raw := string(z.Raw())
			if inLink > 0 {
				b.WriteString(raw)
				continue
			}
			markText(&b, html.UnescapeString(raw), raw, pages, done)
		case xhtml.StartTagToken:
			b.Write(z.Raw())
			if name, _ := z.TagName(); atom.Lookup(name) == atom.A {
				inLink++
			}
		case xhtml.EndTagToken:
			b.Write(z.Raw())
			if name, _ := z.TagName(); atom.Lookup(name) == atom.A && inLink > 0 {
				inLink--
			}
		default:
			b.Write(z.Raw())
		}
	}
}

// nameAt is where a page's name stands in text, or -1. A leading article may
// be written small, as it is mid-sentence: "and the Pale Admiral".
func nameAt(text, name string) int {
	at := wordAt(text, name)
	for _, article := range []string{"The ", "A ", "An "} {
		rest, ok := strings.CutPrefix(name, article)
		if !ok {
			continue
		}
		if small := wordAt(text, strings.ToLower(article)+rest); small >= 0 && (at < 0 || small < at) {
			at = small
		}
	}
	return at
}

// markText writes one run of text, splitting it at the first page named. Pages
// come longest name first, so "Ilse Varn" is not taken for "Ilse".
func markText(b *strings.Builder, text, raw string, pages []HiddenPage, done map[string]bool) {
	for i, p := range pages {
		at := -1
		if !done[p.ID] {
			at = nameAt(text, p.Name)
		}
		if at < 0 {
			continue
		}
		done[p.ID] = true
		before, after := text[:at], text[at+len(p.Name):]
		markText(b, before, html.EscapeString(before), pages[i+1:], done)
		name := html.EscapeString(text[at : at+len(p.Name)])
		b.WriteString(`<span class="lb-known" role="button" tabindex="0" aria-haspopup="dialog" title="Players can’t open this page yet" data-lb-known="` + html.EscapeString(p.ID) + `">` + name + `</span>`)
		markText(b, after, html.EscapeString(after), pages[i+1:], done)
		return
	}
	b.WriteString(raw)
}
