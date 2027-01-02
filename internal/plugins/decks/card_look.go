package decks

import (
	"strconv"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
)

// CardSize is how big a card is drawn. A smaller size shows fewer lines of
// words, never smaller type, and the hand size thins every frame.
type CardSize string

const (
	// SizeRow is a card in a list or a row.
	SizeRow CardSize = "row"
	// SizeHand is a card in a player's hand, about 92px wide.
	SizeHand CardSize = "hand"
	// SizeOpen is a card opened to be read, with its leaf beside it.
	SizeOpen CardSize = "open"
)

// CardState is what a card shows. It is built only by FaceDown and FaceUp, so
// a face-down card cannot carry a name, words, kind, picture or id: FaceDown
// takes nothing, and the components draw a face only from a FaceUp state.
type CardState struct {
	up      bool
	face    Face
	picture string
	// deferPicture holds the picture back for the motion widget to fetch once a
	// turn is under way, so a face that has not been asked for never loads.
	deferPicture bool
}

// FaceDown is a card showing its back, drawn from the deck's look alone.
func FaceDown() CardState { return CardState{} }

// FaceUp is a card showing its face. picture is an optional picture address;
// without one the face shows its material and the kind's sign.
func FaceUp(f Face, picture string) CardState { return CardState{up: true, face: f, picture: picture} }

// FaceUpDeferred is FaceUp for the markup a turn-over fetches: the picture is
// named but loaded by the widget once the turn is under way.
func FaceUpDeferred(f Face, picture string) CardState {
	return CardState{up: true, face: f, picture: picture, deferPicture: true}
}

// Up reports whether the state shows a face.
func (s CardState) Up() bool { return s.up }

// CardOpts are the parts of a card that are not its look or its state.
type CardOpts struct {
	Size CardSize
	// DeckName and Position name which card of which deck a face-down card is,
	// for the turn-over button ("card 3 of 5", "Orrin"). Neither is card data.
	DeckName string
	Position string
	// Turnable draws the turn-over button on a face-down card.
	Turnable bool
	// FaceSrc is the address the widget fetches the face from when the card is
	// turned. It is never requested before. It must name a copy, never a card:
	// the address sits in the markup of a face-down card, so one that named the
	// card (by id, or by anything that identifies it) would tell the page which
	// card it is before it is turned.
	FaceSrc string
	// Foot is a quiet last line on the leaf (a card's fate, say).
	Foot string
	// NoLeaf draws a tall card's plate alone at the open size, for a caller
	// that sets the leaf somewhere else on the screen.
	NoLeaf bool
}

// Lookup tables: a stored key becomes a class only through one of these, one
// per list in settings.go. A key with no entry draws as the list's first value,
// and card_look_test.go fails a list value that has no entry or no rule.
var (
	shapeClass = map[string]string{"tall": "dk-s-tall", "standard": "dk-s-standard", "small": "dk-s-small"}
	// A border is its class and, for the five forged ones, the shared material class.
	borderClass = map[string]string{
		"double": "dk-b-double", "line": "dk-b-line", "kit": "dk-b-kit", "none": "dk-b-none",
		"metal": "dk-b-metal dk-mat", "brass": "dk-b-brass dk-mat", "steel": "dk-b-steel dk-mat",
		"bound": "dk-b-bound dk-mat", "stone": "dk-b-stone dk-mat",
	}
	turnClass = map[string]string{
		"flip": "dk-t-flip", "slow": "dk-t-slow", "toss": "dk-t-toss", "slam": "dk-t-slam", "sweep": "dk-t-sweep",
		"burn": "dk-t-burn", "ink": "dk-t-ink", "seal": "dk-t-seal", "bolt": "dk-t-bolt", "forge": "dk-t-forge",
	}
	windowClass    = map[string]string{"arch": "dk-w-arch", "square": "dk-w-square", "pointed": "dk-w-pointed", "round": "dk-w-round", "full": "dk-w-full"}
	nameClass      = map[string]string{"below": "dk-n-below", "over": "dk-n-over"}
	letteringClass = map[string]string{"plain": "dk-l-plain", "carved": "dk-l-carved", "classic": "dk-l-classic", "condensed": "dk-l-condensed", "hand": "dk-l-hand"}
	cornerClass    = map[string]string{"roman": "dk-c-roman", "number": "dk-c-number", "suit": "dk-c-suit", "pips": "dk-c-pips", "none": "dk-c-none"}
	markerClass    = map[string]string{"gem": "dk-m-gem", "banner": "dk-m-banner", "tab": "dk-m-tab", "ribbon": "dk-m-ribbon", "line": "dk-m-line"}
	finishClass    = map[string]string{"matte": "dk-f-matte", "glow": "dk-f-glow", "sheen": "dk-f-sheen", "foil": "dk-f-foil"}
	patternClass   = map[string]string{
		"lattice": "dk-p-lattice", "rays": "dk-p-rays", "waves": "dk-p-waves", "stars": "dk-p-stars",
		"check": "dk-p-check", "plain": "dk-p-plain", "iron": "dk-p-iron",
	}
	paletteClass = map[string]string{
		"violet": "dk-pal-violet", "indigo": "dk-pal-indigo", "blue": "dk-pal-blue", "cyan": "dk-pal-cyan", "teal": "dk-pal-teal",
		"moss": "dk-pal-moss", "plum": "dk-pal-plum", "rose": "dk-pal-rose", "umber": "dk-pal-umber", "slate": "dk-pal-slate",
	}
	sizeClass = map[CardSize]string{SizeRow: "dk-sz-row", SizeHand: "dk-sz-hand", SizeOpen: "dk-sz-open"}

	// kindSignPath is the drawn shape of each kind sign, on a 20 by 20 box.
	kindSignPath = map[string]string{
		"round":    "M10 2a8 8 0 1 1 0 16a8 8 0 1 1 0-16z",
		"diamond":  "M10 1l8 9-8 9-8-9z",
		"point":    "M2 3h16L10 18z",
		"square":   "M3 3h14v14H3z",
		"star":     "M10 1l2.6 6 6.4.6-4.9 4.3 1.5 6.3L10 15l-5.6 3.2 1.5-6.3L1 7.6l6.4-.6z",
		"cross":    "M7 2h6v5h5v6h-5v5H7v-5H2V7h5z",
		"crescent": "M12 1.5a8.6 8.6 0 1 0 6.5 14A7 7 0 0 1 12 1.5z",
		"drop":     "M10 1c3 5 6.5 8 6.5 12a6.5 6.5 0 0 1-13 0C3.5 9 7 6 10 1z",
		// The four Common Arcana runes are engraved lines, kept here as their filled
		// outlines so they take a kind's colour like every other sign.
		"ember":  "M11 1.7 11.2 2.5 11.7 3.3 13.8 6.5 14.8 8.2 15.1 9 15.4 9.9 15.5 10.8 15.5 11.8 15.4 12.8 15.1 13.9 14.6 14.9 13.9 16 12.9 17.1 11.8 18.1 10.6 18.9 10.4 19 9.9 19 9.5 18.8 9 18.6 7.6 17.5 6.5 16.5 5.7 15.5 5.1 14.4 4.7 13.4 4.5 12.3 4.5 11.2 4.6 10 5.1 8.8 5.7 7.7 7.2 5.5 8 4.3 8.6 3.1 9.3 1.4 9.6 1.1 9.9 1 10.3 1 10.8 1.3ZM10.1 4.4 9.1 6.2 7.2 9 6.6 10.1 6.4 11 6.4 11.9 6.6 12.8 6.9 13.7 6.7 12.7 6.7 12.1 6.8 11.4 7 10.8 7.3 10 8.6 7.8 9.2 6.2 9.4 6 9.8 5.8 10.1 5.8 10.6 5.9 10.9 6.3 11 6.5 11 7 10.4 8.5 10.8 8.3 11.2 8.2 11.7 8.4 12.1 8.7 12.5 9.2 13 10 13.4 10.7 13.6 11.5 13.6 10.8 13.5 10.1 13 8.8 12.2 7.5ZM10.1 9.3 10.1 9.1 9 11.1 8.7 11.7 8.6 12.2 8.8 13.2 9 13.9 9.5 14.6 10 15.1 10.8 14.4 11.4 13.7 11.7 13.1 11.8 12.5 11.7 11.7 11.4 10.9 10.9 10.3 10.3 9.7Z",
		"tide":   "M8.8 2.4 9.1 1.5 9.5 1.2 10 1 10.3 1.1 10.7 1.3 10.9 1.6 11.4 2.9 12.7 4.8 13.1 5.7 13.2 6.4 13.2 7.3 12.9 8.1 12.4 8.8 11.9 9.3 11.1 9.8 10.4 9.9 9.5 9.9 10.2 10.7 11.4 12.2 12.1 13 12.7 13.4 13.3 13.8 13.8 13.9 14.3 13.9 15 13.7 15.7 13.2 16.4 12.5 17.3 11.3 17.5 11.2 18 11.1 18.3 11.1 18.8 11.4 19 11.9 19 12.2 18.8 12.7 18.2 13.6 17.6 14.2 17.6 14.6 17.6 14.8 17.1 15.5 16.3 16.3 15.7 16.9 15.2 17.5 14.7 18 14 18.5 13.2 18.9 12.6 19 12 18.9 11.5 18.8 11 18.6 10.5 18.3 9.9 17.8 8.5 16.3 8.1 15.9 7.7 15.8 7.3 15.8 6.9 16 6.4 16.5 5.8 17.2 5.6 17.3 5.1 17.4 4.6 17.2 4.2 16.8 4.2 16.2 4.4 15.7 5.1 14.9 5.8 14.3 6.5 13.9 7.3 13.8 8 13.8 7.6 13.5 7.2 13.3 6.9 13.2 6.5 13.2 6.1 13.3 5.8 13.5 5.1 14 4.2 15 3.8 15.4 3.3 15.5 2.8 15.3 2.6 15.1 2.4 14.6 2.4 14.3 2.6 13.8 3.5 12.7 4.5 11.9 5.3 11.4 6.3 11.2 7.2 11.2 8.1 11.4 7.5 10.9 7 10.5 6.5 10.3 6 10.2 5.5 10.3 5 10.5 4.5 10.8 4 11.3 2.7 12.9 2.2 13.1 1.7 13.1 1.4 12.9 1.2 12.8 1 12.3 1.1 11.8 1.8 10.6 2.7 9.6 3.7 8.9 4.5 8.5 5.4 8.2 6.3 8.2 7.2 8.4 7 7.8 6.8 7.2 6.8 6.6 6.9 5.9 7.2 5 8.5 3.1ZM10 4.5 9.1 6 8.9 6.3 8.8 6.7 8.9 7.2 9.2 7.6 9.6 7.8 10 7.9 10.4 7.8 10.8 7.6 11.1 7.2 11.2 6.7 11.1 6.3 10.9 6Z",
		"stone":  "M6.4 2.2 6.5 2.8 6.5 4.1 8.8 5.5 8.9 1.9 9.2 1.3 9.7 1 10.3 1 10.6 1.2 11 1.6 11.1 1.9 11.2 5.5 13.5 4.1 13.5 2.5 13.8 2 14 1.8 14.6 1.6 14.9 1.7 15.2 1.8 15.6 2.2 15.8 2.8 15.8 4.4 18 7.5 18.2 8 18.1 8.6 17.8 9.1 17.5 9.2 16.9 9.3 16.6 9.2 16.1 8.8 14.3 6.3 11.2 8.2 11.2 10.9 14.2 13.2 17.6 13.4 17.9 13.5 18.3 13.9 18.4 14.2 18.3 14.8 18.2 15.1 17.8 15.5 17.2 15.6 15.9 15.6 16.7 17 16.8 17.5 16.7 18.1 16.3 18.5 15.7 18.7 15.1 18.5 14.9 18.4 13 15.1 11.2 13.8 11.2 14.6 12.9 17.5 13 17.8 12.9 18.4 12.5 18.8 11.9 19 11.6 19 11.1 18.7 10.7 18.3 10.3 18.5 10 18.5 9.7 18.5 9.3 18.3 8.9 18.7 8.4 19 7.8 18.9 7.3 18.6 7 18.1 7.1 17.5 8.8 14.6 8.8 13.8 7 15.1 5.1 18.4 4.9 18.5 4.3 18.7 3.7 18.5 3.3 18.1 3.2 17.5 3.2 17.2 4.1 15.6 2.5 15.6 2 15.3 1.8 15.1 1.6 14.5 1.7 13.9 1.9 13.7 2.1 13.5 2.7 13.3 5.8 13.2 8.8 10.9 8.8 8.2 5.7 6.3 3.9 8.8 3.4 9.2 2.8 9.3 2.2 9.1 2 8.9 1.8 8.3 1.8 8 2 7.5 4.2 4.4 4.2 2.8 4.4 2.2 4.8 1.8 5.4 1.6 6 1.8Z",
		"aether": "M4.8 1.8 6.2 1.9 7.3 2.1 8.3 2.5 9.2 3.1 10 2.9 11.1 2.8 12.2 2.8 13.2 3 14.1 3.3 14.9 3.7 15.7 4.3 16.3 4.9 16.7 5.5 17 6 17.1 6.7 17 7.5 16.7 8.3 16.1 9.2 15.7 9.6 15.2 9.8 14.9 9.8 14.4 9.6 14 9.1 14 8.8 14.1 8.2 14.6 7.5 14.8 7 14.8 6.6 14.5 6.2 13.8 5.6 12.8 5.2 11.7 5 10.6 5.1 10.7 5.7 10.8 6.4 10.8 7.1 10.6 7.8 10.4 8.4 10.1 9.1 9 10.5 8.5 11.3 8.3 12.3 8.2 13.2 8.4 14 8.8 14.8 9.3 15.4 10 15.9 10.8 16.3 11.5 16.5 12.4 16.6 13.4 16.5 12.8 16.3 12.2 16.1 11.9 15.8 11.5 15.2 11.4 14.6 11.3 13.9 11.4 13.2 11.7 12.5 12.1 12 12.6 11.5 13.1 11.2 13.9 10.9 14.5 10.7 15.4 10.7 16 10.8 16.6 11 17.5 11.6 18.3 12.3 18.8 13.1 19 14 18.9 14.9 18.7 15.7 18.2 16.4 17.4 17.2 16.4 17.8 15.1 18.4 13.6 18.7 12 18.8 10.6 18.6 9.3 18.1 8.2 17.4 7.3 16.5 6.7 15.6 6.2 14.5 6 13.5 6 12.2 6.2 11.1 6.6 10.1 7.2 9.2 8.1 8.1 8.4 7.3 8.6 6.9 8.6 6.4 8.5 6 8.4 5.5 7.9 4.9 7.3 4.5 6.5 4.2 5.5 4.1 4.6 4.1 3.5 4.3 3.1 5.4 2.6 5.8 2.4 5.9 1.8 5.9 1.5 5.8 1.1 5.4 1 5.1 1 4.5 1.5 3 1.6 2.7 1.8 2.5 3 1.5 3.5 1.2 4.1 1.2 4.4 1.4ZM16.4 14.3 16.5 14.6 16.5 15 16.7 14.5 16.8 14.2 16.7 13.9 16.4 13.6 16.1 13.2 15.4 13 14.8 13 14.1 13.2 13.7 13.5 13.5 13.9 13.6 14.3 14 14.3 14.4 14.2 14.9 13.8 15.5 13.7 16 13.9ZM3.7 10.6 4.2 9.8 4.4 9.7 5 9.5 5.5 9.7 5.8 9.9 6 10.4 6 11 5.5 12 5.2 12.7 5.1 13.2 5 13.8 5.2 14.7 5.6 15.3 6.2 16 7 16.8 7.2 17.1 7.2 17.4 7.2 17.9 7 18.2 6.6 18.5 6.3 18.6 5.7 18.5 4.8 17.8 4.2 17.2 3.7 16.6 3.3 15.9 3.1 15.4 2.8 14.2 2.8 13.1 3.1 11.9Z",
	}
	// emblemPath is the drawn shape of each back sign, on a 40 by 40 box. The
	// anchor's stroked ring and bar are added by the component.
	emblemPath = map[string]string{
		"star":   "M20 3l4.2 12.8L37 20l-12.8 4.2L20 37l-4.2-12.8L3 20l12.8-4.2z",
		"sun":    "M20 12a8 8 0 1 1 0 16a8 8 0 1 1 0-16zM20 1l3 8h-6zM20 39l-3-8h6zM1 20l8-3v6zM39 20l-8 3v-6zM6.6 6.6l7.8 3.6-4.2 4.2zM33.4 33.4l-7.8-3.6 4.2-4.2zM33.4 6.6l-3.6 7.8-4.2-4.2zM6.6 33.4l3.6-7.8 4.2 4.2z",
		"moon":   "M25 3a17 17 0 1 0 12 25A14 14 0 0 1 25 3z",
		"eye":    "M1 20C8 8 32 8 39 20C32 32 8 32 1 20zM20 12a8 8 0 1 0 0 16a8 8 0 1 0 0-16zM20 16.5a3.5 3.5 0 1 1 0 7a3.5 3.5 0 1 1 0-7z",
		"crown":  "M5 29L3 10l9 8 8-13 8 13 9-8-2 19zM5 32h30v4H5z",
		"anchor": "M2 26l3-6 4 5zM38 26l-3-6-4 5z",
		"flame":  "M20 2c3 7 12 11 12 22a12 12 0 0 1-24 0c0-6 4-9 5-14 2 3 2 6 4 7 2-4 3-9 3-15z",
		"sword":  "M18.5 2h3l1.5 23h-6zM11 25h18v3.5H11zM18.2 28.5h3.6v6h-3.6zM16.5 34.5h7v3.5h-7z",
		// The Common Arcana runes, as the filled outlines of their engraved lines.
		"ember":  "M21.2 3.7 21.8 5.3 22.6 6.9 27 13.5 28.8 16.7 29.5 18.3 29.9 19.9 30.2 21.6 30.2 23 30 24.9 29.5 27 28.7 28.9 27.6 30.7 26.1 32.6 24.3 34.3 21.8 36.2 20.8 36.8 20.3 37 19.2 36.7 16.1 34.6 14 32.6 12.4 30.7 11.1 28.7 10.4 26.8 9.9 24.8 9.8 22.7 10.1 20.2 11 17.9 12.1 15.9 15.1 11.5 16.6 9.1 17.8 6.7 19.1 3.6 19.5 3.1 20.2 3 20.8 3.2ZM20.1 7.7 19 9.9 17.9 11.9 14.4 17 13.3 18.7 12.6 20.8 12.3 23.2 12.4 24.5 12.7 26 13.4 27.5 14.2 29 15.3 30.3 16.8 31.9 18.3 33 20.1 34.3 21.8 33.1 23.4 31.7 24.7 30.4 25.7 29 26.6 27.5 27.2 25.9 27.6 24.1 27.7 22.6 27.6 21.2 27.3 19.8 26.2 17.1 24.9 14.8 21.4 9.8ZM19.1 12.9 19.3 12.7 19.8 12.4 20.5 12.4 20.8 12.5 21.2 13 21.4 13.3 21.3 13.9 20.5 16.3 19.5 18.3 17.4 21.8 16.8 23.6 16.7 24.7 17.1 26.7 17.5 27.9 18.3 29.2 19.1 30.1 20 30.8 21.5 29.6 22.8 28.2 23.5 27.1 24.1 25.9 24.2 25.2 24.1 24.2 23.5 22.1 22.7 20.7 21 18.8 20.9 18.2 21 17.9 21.4 17.4 22 17.1 22.7 17.2 23.6 18 24.7 19.2 25.4 20.3 26 21.5 26.5 23.1 26.7 24.3 26.7 25.4 26.4 26.9 25.9 28 25 29.4 23.9 30.8 22.4 32.2 21.1 33.1 20.1 33.4 19.3 33.2 18.2 32.5 16.9 31.5 16 30.4 15.4 29.3 14.9 28.1 14.5 26.9 14.2 24.9 14.3 23.2 14.8 21.4 17.7 16.4Z",
		"tide":   "M18.3 5.3 18.8 3.7 19.3 3.2 20 3.1 20.4 3.1 20.9 3.4 21.2 3.8 22.2 6.4 24.9 10.6 25.6 12.5 25.7 13.9 25.5 15 25.1 16 24.6 16.9 23.9 17.7 23.1 18.3 22.1 18.8 21.1 19.1 20.1 19.3 18.9 19.1 17.9 18.8 16.9 18.3 16.1 17.7 15.4 16.9 14.7 15.6 14.4 14.6 14.4 12.9 14.8 11.3 15.6 9.8 17.6 6.7ZM20 7.9 17.7 11.5 17.2 12.6 17 13.5 17.3 14.9 18 15.8 18.9 16.4 20 16.6 21.1 16.4 22 15.8 22.7 14.9 23 13.5 22.9 12.8 22.4 11.8ZM5.2 25.1 4.6 25.4 4.2 25.5 3.6 25.2 3.1 24.7 3 24.4 3.1 23.7 3.9 22.4 5.5 20.5 6.9 19.1 8.3 18.2 9.4 17.6 10.9 17.2 12.2 17.1 13.4 17.2 14.5 17.6 16 18.2 17.1 19 19.2 21 22.2 24.7 23.4 26.1 25.1 27.5 26.7 28.2 27.7 28.4 28.6 28.4 29.6 28.1 30.6 27.6 32.5 25.9 34.5 23.4 35.1 22.9 35.8 22.8 36.4 23 36.9 23.5 37 24.2 36.8 24.9 36.1 25.8 34.2 28.1 34.3 28.9 34 29.5 32.3 31.6 30.7 33 29.4 34.6 28.3 35.6 27.2 36.4 25.9 36.8 24.8 36.9 23.2 36.7 21.5 35.8 19.9 34.4 17.6 31.8 16.8 31.2 15.8 30.8 14.7 30.8 13.8 31.1 12.8 32 11.6 33.3 11.1 33.7 10.4 33.8 9.7 33.6 9.5 33.3 9.2 32.7 9.2 32.3 9.3 32 9.8 31.2 11.6 29.4 13.3 28.4 14.7 28.1 16.1 28.1 17.4 28.5 18.8 29.4 16.8 27.1 16 26.5 15 25.9 13.5 25.6 12.1 25.9 11 26.5 10.2 27.1 7.9 29.8 7.6 29.9 6.9 30 6.2 29.8 6 29.5 5.7 28.9 5.7 28.5 6 27.9 7.4 26.2 8.8 24.8 9.9 24 11.4 23.3 12.6 23 13.9 22.9 14.8 23 15.9 23.4 17.9 24.5 19.7 26.2 22.6 29.7 23.4 30.5 24.5 31.3 25.5 31.7 26.7 31.8 27.7 31.6 28.7 31.1 27.4 31.1 25.9 30.8 24.4 30.2 22.9 29.2 21.8 28.3 20.5 26.9 17.2 22.8 15.2 20.9 14.1 20.3 13.1 19.9 12.1 19.8 10.9 20 9.7 20.5 8.6 21.2 7.5 22.3ZM22.4 33.1 23 33.6 23.5 33.9 24.7 34.2 23.6 33.8Z",
		"stone":  "M12.2 5 12.4 5.7 12.4 8.8 18.5 12.5 18.5 4.1 18.9 3.4 19.6 3.1 20.4 3.1 21.1 3.4 21.5 4.1 21.5 4.5 21.5 12.5 27.6 8.8 27.6 5.7 27.8 5 28 4.7 28.7 4.3 29.5 4.3 30.2 4.7 30.4 5 30.6 5.7 30.6 9.2 35.2 15.5 35.5 16.2 35.4 17 34.9 17.6 34.1 17.9 33.3 17.7 33 17.5 28.7 11.7 21.5 16 21.5 22.3 28.1 27 34.3 27.3 34.7 27.4 35.4 27.8 35.6 28.1 35.8 28.9 35.5 29.6 35 30.2 34.2 30.3 30.3 30.1 32.7 34.5 32.8 34.9 32.5 35.6 32 36.2 31.2 36.4 30.5 36.2 30.2 35.9 26.4 29.5 21.5 26 21.5 29.3 25.1 35 25.1 35.8 24.8 36.5 24.5 36.8 23.7 37 22.9 36.8 22.4 36.3 21.5 34.9 21.1 35.6 20.4 36 20 36.1 19.6 36 18.9 35.6 18.5 34.9 17.4 36.6 16.7 37 16.3 37 15.5 36.8 15 36.2 14.8 35.4 15.1 34.7 18.5 29.3 18.5 26 13.6 29.5 9.8 35.9 9.2 36.3 8.4 36.3 7.7 36 7.5 35.6 7.2 34.9 7.4 34.1 9.7 30.1 5.8 30.3 5 30.2 4.5 29.6 4.3 29.3 4.2 28.5 4.6 27.8 4.9 27.5 5.7 27.3 11.9 27 18.5 22.3 18.5 16 11.3 11.7 7 17.5 6.7 17.7 5.9 17.9 5.1 17.6 4.6 17 4.5 16.2 4.8 15.5 9.4 9.2 9.4 5.7 9.6 5 10.1 4.4 10.9 4.2 11.7 4.4Z",
		"aether": "M9.1 4.7 10.8 4.6 12.5 4.7 14.6 5.2 16.5 6 18.4 7.4 19.1 6.9 21.7 6.5 24.1 6.6 26 6.9 27.9 7.6 29.2 8.2 30.8 9.3 31.9 10.4 32.6 11.4 33.1 12.8 33.2 13.8 33 15 32.5 16.5 31.1 18.4 30.5 18.8 29.8 18.9 29.1 18.6 28.6 18 28.5 17.6 28.7 16.8 29.9 15.1 30.3 14 30.1 13 29.2 11.8 28.2 11 27.1 10.4 24.9 9.7 22.6 9.4 20.1 9.7 20.6 11.1 20.9 12.4 20.9 13.8 20.7 15.2 20.2 16.5 19.6 17.7 17.5 20.5 16.5 22.3 15.8 24.4 15.8 26.5 16.2 28.1 17 29.9 18.4 31.5 19.9 32.5 21.7 33.2 23.7 33.6 25.6 33.7 28 33.3 29.3 32.9 31 32.2 32 31.6 33.1 30.6 33.8 29.6 34 28.7 34 27.8 33.6 27.1 32.9 26.3 32.3 25.8 31.7 25.4 30.7 25.1 29 25.1 28 25.4 27.3 25.9 26.7 26.5 26.3 27.3 26.2 28 26.5 29 27.3 29.2 28.2 29.1 29.1 28.8 29.9 28.2 30.7 28 31.1 28.1 31.7 28.5 31.9 28.9 32.1 29.6 32 30 31.5 30.6 30.1 31.5 28.4 32.1 27 32.1 25.9 31.9 25.1 31.5 24.3 30.8 23.9 30.2 23.5 29.5 23.3 28.3 23.3 27.1 23.6 26 24.1 25.1 25 23.9 26 23.2 27.3 22.6 28.4 22.3 30 22.1 31.2 22.2 32.4 22.6 34 23.4 35.4 24.6 36.4 26 36.9 27.5 37 29 36.6 30.5 35.9 31.8 34.5 33.3 32.4 34.8 29.8 35.9 27.5 36.4 24.6 36.6 21.9 36.3 19.4 35.5 17.3 34.3 15.5 32.7 14.3 31.1 13.4 29 12.9 26.8 12.8 24.9 13.2 22.5 14 20.6 15.1 18.8 16.8 16.6 17.7 14.7 17.9 13.8 17.9 12.7 17.8 11.9 17.4 10.8 16.4 9.5 15.1 8.6 13.3 7.9 11.2 7.6 8.7 7.7 6.5 8.1 5.7 10.6 5.5 10.9 4.8 11.3 4.4 11.3 3.7 11.1 3.2 10.5 3 10.2 3.1 9.4 4 6.4 4.3 5.8 6.7 3.7 7.4 3.4 8.2 3.4 8.5 3.6 9 4.2ZM8.2 21.5 9 20.2 9.7 19.8 10.1 19.8 10.8 20 11.1 20.3 11.5 20.9 11.5 21.7 10.4 23.7 9.8 25.2 9.5 26.6 9.5 27.9 9.9 29.4 10.6 30.9 11.6 32.1 13.3 33.6 13.8 34.2 13.8 34.6 13.7 35.3 13.3 35.9 12.9 36.1 12.6 36.2 11.8 36.1 10.7 35.3 9.5 34.2 8 32.2 7 30 6.6 28.1 6.7 25.8 7.2 23.9Z",
	}
)

// fittingsFor are the rivets, chains, lock and keystone each forged border
// wears, as empty spans the stylesheet draws. Only the stud (g) is the kind's.
var fittingsFor = map[string][]string{
	"metal": {"dk-rv dk-rv-a", "dk-rv dk-rv-b", "dk-rv dk-rv-c", "dk-rv dk-rv-d", "dk-rv dk-rv-g"},
	"brass": {"dk-rv dk-rv-g"},
	"steel": {"dk-rv dk-rv-g"},
	"bound": {"dk-rv dk-rv-a", "dk-rv dk-rv-b", "dk-rv dk-rv-c", "dk-rv dk-rv-d", "dk-ch dk-ch-l", "dk-ch dk-ch-r", "dk-lk"},
	"stone": {"dk-ks"},
}

// classOf looks key up, falling back to the list's first value.
func classOf(table map[string]string, list []string, key string) string {
	if c, ok := table[key]; ok {
		return c
	}
	return table[list[0]]
}

// lookClasses are the classes every part of a card shares, from the deck's look
// alone: shape, border, window, lettering and so on. It reads no card data.
func lookClasses(l Look) string {
	parts := []string{
		classOf(shapeClass, shapeValues, l.Shape),
		classOf(borderClass, borderValues, l.Border),
		classOf(windowClass, windowValues, l.Window),
		classOf(nameClass, nameValues, l.Name),
		classOf(letteringClass, letteringValues, l.Lettering),
		classOf(cornerClass, cornerValues, l.Corner),
		classOf(markerClass, markerValues, l.Marker),
		classOf(finishClass, finishValues, effectiveFinish(l)),
	}
	return strings.Join(parts, " ")
}

// effectiveFinish is the finish a card actually wears: foil is too much for
// the small shape, so it shows as sheen there.
func effectiveFinish(l Look) string {
	if l.Shape == "small" && l.Finish == "foil" {
		return "sheen"
	}
	return l.Finish
}

func sizeOf(s CardSize) CardSize {
	if _, ok := sizeClass[s]; ok {
		return s
	}
	return SizeRow
}

func sizeClassOf(s CardSize) string { return sizeClass[sizeOf(s)] }

// palette resolves a kind's colour key; "" and an unknown key give "", which
// the stylesheet draws in the campaign's accent.
func paletteOf(key string) string { return paletteClass[key] }

// kindOf finds a face's kind in the deck's look; ok is false for a card with
// no kind or one the look no longer lists.
func kindOf(l Look, key string) (KindDef, bool) {
	if key == "" {
		return KindDef{}, false
	}
	for _, k := range l.Kinds {
		if k.Key == key {
			return k, true
		}
	}
	return KindDef{}, false
}

// kindWord is a card's kind in words, "" when it has none.
func kindWord(l Look, f Face) string {
	if k, ok := kindOf(l, f.KindKey); ok {
		return k.Name
	}
	return ""
}

// accessibleName is the name a screen reader gives a face-up card: the card's
// name and its kind in words, so no kind depends on colour alone.
func accessibleName(l Look, f Face) string {
	if w := kindWord(l, f); w != "" {
		return f.Name + ", " + w
	}
	return f.Name
}

// romanNumeral writes 1 to 3999 in roman numerals; "" for anything else.
func romanNumeral(n int) string {
	if n < 1 || n > 3999 {
		return ""
	}
	vals := []int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	syms := []string{"M", "CM", "D", "CD", "C", "XC", "L", "XL", "X", "IX", "V", "IV", "I"}
	var b strings.Builder
	for i, v := range vals {
		for n >= v {
			b.WriteString(syms[i])
			n -= v
		}
	}
	return b.String()
}

// wholeNumber reads text as a whole number with no sign, spaces or decimals.
func wholeNumber(s string) (int, bool) {
	if s == "" || len(s) > 6 {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

// cornerMark is what the corner shows for a card's corner text under the
// deck's corner style: text for roman, number and suit, and a dot count for
// pips. Pips need a whole number from 1 to 10 and fall back to the number
// style (text) otherwise; roman falls back to the text as typed.
func cornerMark(style, text string) (shown string, pips int) {
	text = strings.TrimSpace(text)
	if text == "" || style == "none" {
		return "", 0
	}
	n, whole := wholeNumber(text)
	switch style {
	case "pips":
		if whole && n >= 1 && n <= 10 {
			return text, n
		}
		return text, 0
	case "roman":
		if whole {
			if r := romanNumeral(n); r != "" {
				return r, 0
			}
		}
	}
	return text, 0
}

// turnButtonLabel says which card of which deck the turn-over button turns,
// without naming the card, which is still face down.
func turnButtonLabel(o CardOpts) string {
	label := "Turn over this card"
	if o.Position != "" {
		label = "Turn over card " + o.Position
	}
	if o.DeckName != "" {
		label += ", " + o.DeckName
	}
	return label
}

// backLabel is the accessible name of a face-down card.
func backLabel(o CardOpts) string {
	label := "Face-down card"
	if o.DeckName != "" {
		label += ", " + o.DeckName
	}
	return label
}

// cardStylesheet is the card's stylesheet address, versioned by the asset
// hash so a change reaches viewers at once.
func cardStylesheet() string { return layouts.AssetURL("/static/css/decks_card.css") }

// moveNames are the fixed moves, the same for every deck; deck_cards.js plays
// exactly these and a test pins the two lists together.
func moveNames() []string {
	return []string{"draw", "deal", "shuffle", "play", "used", "gone", "ready"}
}
