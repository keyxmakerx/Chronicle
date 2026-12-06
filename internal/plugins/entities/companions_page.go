package entities

import (
	"context"
	"strings"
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
	// CanTie is true when the Director's "Companion of…" word is offered.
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

// closeCompanionPanel empties the panel's slot and returns focus to the word
// that opened it. It lives on the button rather than in page_header.js so the
// Director-only panel adds nothing to the script every page loads.
var closeCompanionPanel = inlineHandler("companion_close",
	`(function(){var s=document.getElementById('companion-slot'),o=document.querySelector('[data-companion-open]');if(s)s.innerHTML='';if(o)o.focus();})()`)
