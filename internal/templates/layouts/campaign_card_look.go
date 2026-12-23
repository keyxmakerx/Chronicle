package layouts

import (
	"fmt"
	"strings"

	"github.com/a-h/templ"

	"github.com/keyxmakerx/chronicle/internal/colour"
)

// CampaignCardLook dresses one campaign's card on a page outside that
// campaign (My campaigns, Discover) in the campaign's own colour and heading face, as
// inline custom properties holding what AccentColorCSS and AppearanceCSS give
// its own pages. An inline style cannot choose by theme, so the readable link
// shade is written twice and settings_board.css picks the one that fits. A
// campaign with no colour wears Chronicle's, not the site look's.
func CampaignCardLook(accent string, a *AppearanceData) templ.SafeCSS {
	if a == nil {
		a = &AppearanceData{}
	}
	if !colour.ValidHex(accent) {
		accent = czDefaultAccent
	}
	light, night := czTones["cool"][0], czTones["cool"][1]
	var b strings.Builder
	fill := colour.FillFor(accent)
	fmt.Fprintf(&b, "--color-accent:%s;--color-accent-rgb:%s;--color-accent-hover:%s;--color-accent-on-fill:%s;",
		accent, colour.RGBChannels(accent), colour.Mix(accent, "#000000", 0.12), fill.On)
	fmt.Fprintf(&b, "--color-accent-fill:%s;--color-accent-fill-hover:%s;", fill.Fill, colour.Mix(fill.Fill, "#000000", 0.12))
	fmt.Fprintf(&b, "--card-link-light:%s;--card-link-dark:%s;",
		colour.Readable(accent, []string{light.bg, light.card}, 4.5, true).Hex,
		colour.Readable(accent, []string{night.bg, night.card}, 4.5, false).Hex)
	// A style attribute's quotes are escaped twice, and none of these names
	// needs any: each is made of plain words.
	_, stack, letterCase := cardHeadingFace(a)
	stack = strings.ReplaceAll(stack, "'", "")
	fmt.Fprintf(&b, "--annals-head:%s;--annals-hcase:%s;", stack, letterCase)
	return templ.SafeCSS(b.String())
}

// cardHeadingFace is the face a campaign's name is set in: the owner's heading
// face, else Material's tall capitals, else the text face, which every page
// already loads (an empty id).
func cardHeadingFace(a *AppearanceData) (id, stack, letterCase string) {
	if _, ok := czHeadingFaces[a.HeadingFont]; ok {
		return a.HeadingFont, czFontStacks[a.HeadingFont], "none"
	}
	if _, kit := czKits[a.StyleKit]; a.PageLook == "annals" && !kit {
		return "oswald", "'Oswald', 'Arial Narrow', sans-serif", "uppercase"
	}
	return "", czFontStacks["inter"], "none"
}

// CampaignCardFontsCSS is the @font-face rules for the heading faces these
// campaigns' cards use, each once. A browser fetches a face only when a card
// on the page is set in it.
func CampaignCardFontsCSS(looks []*AppearanceData) string {
	var b strings.Builder
	seen := map[string]bool{}
	for _, a := range looks {
		if a == nil {
			continue
		}
		id, _, _ := cardHeadingFace(a)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		b.WriteString(fontFaceCSS(id))
	}
	return b.String()
}
