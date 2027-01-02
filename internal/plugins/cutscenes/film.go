package cutscenes

import "fmt"

// Film is what the server knows of a film layer's look, beside its Looks
// entry: how long its story takes, and what the Director is told before
// showing it to anyone.
type Film struct {
	Seconds float64
	Warning string
}

// Films is every film by its look. Seconds mirrors the engine's `secs`
// (TestEngineFilmsMatchTheServer): a film's layer always builds for exactly
// that long, so Close and the ending wait for the story to finish.
var Films = map[string]Film{
	"flesh":    {7.5, "“Look closer” is body horror: raw flesh, and an eye full of smaller eyes. Check that everyone you show it to is fine with that."},
	"horror":   {12, "“The wrong face” is body horror: eyes in black slime where no eyes should be. Check that everyone you show it to is fine with that."},
	"glass":    {8.4, ""},
	"time":     {8, ""},
	"step":     {9, "“The teleport” moves fast, which can make some people queasy. Anyone whose device asks for less motion gets a still picture."},
	"slime":    {7.6, ""},
	"deep":     {9.2, ""},
	"tear":     {8.6, ""},
	"sun":      {7, ""},
	"book":     {7.2, ""},
	"letter":   {4.4, ""},
	"secret":   {11, ""},
	"doors":    {7.8, ""},
	"window":   {6.8, ""},
	"fallen":   {6.4, ""},
	"treasure": {6.8, ""},
	"mimic":    {7.6, ""},
	"demon":    {10, "“The alchemist turns” is bloody body horror: a man coughs up blood, his skin splits and horns tear out of his head. Check that everyone you show it to is fine with that."},
	"wolf":     {12.7, "“The wolf rises” is body horror with an animal: a wolf's body breaks, and bone and new limbs tear out of it. Check that everyone you show it to is fine with that."},
}

// filmOf is the film a layer's look plays.
func filmOf(look string) Film { return Films[LookKey(OverlayFilm, look)] }

// filmWarnings are the warnings of the films a scene plays, each once.
func filmWarnings(s Scene) []string {
	var out []string
	seen := map[string]bool{}
	for _, o := range s.Overlays {
		if o.Kind != OverlayFilm {
			continue
		}
		if w := filmOf(o.Params.Look).Warning; w != "" && !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out
}

// takesColor says whether a kind of layer has a colour of its own to pick:
// film bars are always black, and a film keeps the colours it was made in.
func takesColor(kind string) bool { return kind != OverlayLetterbox && kind != OverlayFilm }

// filmDoc names the films for the AI, each with how long it takes.
func filmDoc() string {
	out := ""
	for i, l := range Looks[OverlayFilm] {
		if i > 0 {
			out += "; "
		}
		out += fmt.Sprintf("`%s` (%s), %s: %s", l.Key, l.Name, Secs(Films[l.Key].Seconds), l.Looks)
	}
	return out
}
