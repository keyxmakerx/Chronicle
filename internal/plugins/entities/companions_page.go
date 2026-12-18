package entities

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
)

// companions_page.go carries what a page's header needs to say about a
// companion tie, through the request context like the other header facts, so
// the two header paths (a system renderer's and the claim banner) share one
// answer and neither template signature grows.

// pageCompanion is what the show handler resolved about the page's tie.
type pageCompanion struct {
	// Available is true while ties can be made at all (the schema is healthy
	// and claiming is on); it gates the Director's control.
	Available bool
	// HeroID and HeroName name the hero the page is a companion of; empty
	// when it is none, or when the viewer may not see the hero.
	HeroID   string
	HeroName string
	// Tied is true when the page is a companion, even if the viewer cannot see
	// its hero (the Director's control then still offers Untie).
	Tied bool
	// CanTie is true when the Director's pet word is offered.
	CanTie bool
	// OwnerName is the player who has it through the hero, when known.
	OwnerName string
}

type pageCompanionKey struct{}

func withPageCompanion(ctx context.Context, c pageCompanion) context.Context {
	return context.WithValue(ctx, pageCompanionKey{}, c)
}

func pageCompanionOf(ctx context.Context) pageCompanion {
	c, _ := ctx.Value(pageCompanionKey{}).(pageCompanion)
	return c
}

// possessive words a name's possessive: Tyne’s, Silas’.
func possessive(name string) string {
	if strings.HasSuffix(name, "s") || strings.HasSuffix(name, "S") {
		return name + "’"
	}
	return name + "’s"
}

// companionHiddenNotice is the pet panel's warning on a page some players
// cannot see. It points at the page's visibility control by its look (the
// lock or shield beside Edit page), because the amber label by the title only
// reports the state and cannot be clicked; only the Director's team can change
// it, so a scribe is told to ask.
func companionHiddenNotice(ctx context.Context, state string, canShow bool) string {
	const why = "Players can’t see this page yet, so it can’t be a hero’s pet. "
	if canShow {
		mark := "lock"
		if state == VisStateCustom {
			mark = "shield"
		}
		return why + "Open “Who can see this page” (the " + mark + " beside Edit page), choose Everyone, then pick the hero."
	}
	return why + "Ask the " + layouts.GMTerm(ctx) + " to show it to everyone first."
}

// sentenceCase sets a refusal written for logs and the API ("a companion
// cannot have companions") as a sentence for the panel.
func sentenceCase(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	r, n := utf8.DecodeRuneInString(s)
	s = string(unicode.ToUpper(r)) + s[n:]
	if !strings.ContainsAny(s[len(s)-1:], ".!?") {
		s += "."
	}
	return s
}

// companionClaimText is the claim line for a companion page: who it
// follows and, to a viewer who is not its player, who plays it. "" means the
// page is not a visible companion and the ordinary claim line stands.
func companionClaimText(c pageCompanion, owned bool) string {
	if c.HeroName == "" {
		return ""
	}
	switch {
	case owned:
		return "Your companion, with " + c.HeroName
	case c.OwnerName != "":
		return possessive(c.HeroName) + " companion · played by " + c.OwnerName
	default:
		return possessive(c.HeroName) + " companion"
	}
}

// heroInitials is a hero row's avatar: the first letters of the first two
// words of the name.
func heroInitials(name string) string {
	var out []rune
	for _, w := range strings.Fields(name) {
		r, _ := utf8.DecodeRuneInString(w)
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			out = append(out, unicode.ToUpper(r))
		}
		if len(out) == 2 {
			break
		}
	}
	return string(out)
}

// firstName is how the pet panel's question names a hero: "Tyne" for Tyne
// Ashford, the way a table talks about its heroes.
func firstName(name string) string {
	if f := strings.Fields(name); len(f) > 0 {
		return f[0]
	}
	return name
}

// escapeCompanionPanel closes the pet panel on Escape, like its close button.
var escapeCompanionPanel = inlineHandler("companion_escape",
	`(function(e){if(e.key!=='Escape')return;e.stopPropagation();var s=document.getElementById('companion-slot'),o=document.querySelector('[data-companion-open]');if(o&&!o.offsetParent){var m=o.closest('[role=menu]');o=(m&&m.parentNode.querySelector('[aria-haspopup=menu]'))||o;}if(s)s.innerHTML='';if(o)o.focus();})(event)`)

// closeCompanionPanel empties the panel's slot and returns focus to the entry
// that opened it, or to its menu's button when the menu has closed over it. It lives on the button rather than in page_header.js so the
// Director-only panel adds nothing to the script every page loads.
var closeCompanionPanel = inlineHandler("companion_close",
	`(function(){var s=document.getElementById('companion-slot'),o=document.querySelector('[data-companion-open]');if(o&&!o.offsetParent){var m=o.closest('[role=menu]');o=(m&&m.parentNode.querySelector('[aria-haspopup=menu]'))||o;}if(s)s.innerHTML='';if(o)o.focus();})()`)
