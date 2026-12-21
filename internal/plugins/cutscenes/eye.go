package cutscenes

import (
	"fmt"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
)

// EyeKind is one eye a scene can open, with the colours, power and sparks it
// has when the layer names none.
type EyeKind struct {
	Kind
	Color  string
	Glow   string
	Power  string
	Sparks string
}

// EyeOriginal is the eye a layer that names none opens.
const EyeOriginal = "original"

// Eyes lists the eyes in the engine's order. Ids, names and own values mirror
// the engine's ChronicleCutscene.eyes table; a Go test reads the engine to
// keep them equal.
var Eyes = []EyeKind{
	{Kind{EyeOriginal, "The original", "a living eye in the dark: a wet, veined ball, an iris of lit fibres set back in it, and lids of light; it wakes, finds the viewer, glances away and back, and blinks"}, DefaultEyeColor, "#d8ff6a", "steady", "none"},
	{Kind{"sky", "Night sky", "the same living eye with a galaxy for an iris, turning slowly round the pupil"}, "#6a6cff", "#ffd9a0", "steady", "none"},
	{Kind{"god", "Dragon god", "a vast scaled eye, molten to the core, its hide cracked with light, with four lesser eyes opening round it"}, "#ff3a12", "#ffb52e", "steady", "few"},
	{Kind{"remnant", "Dragon remnant", "what is left of a dragon: one side cold scales and a ghostly iris, the other turning to char and embers"}, "#5fe0ff", "#ff6a1f", "steady", "few"},
	{Kind{"plain", "Just an eye", "a lifelike eye with smooth lids and no scales"}, "#d8a13a", "#ffb52e", "none", "none"},
}

// eyeKind is the eye with this key, or the original for a blank or unknown one.
func eyeKind(key string) EyeKind {
	for _, e := range Eyes {
		if e.Key == key {
			return e
		}
	}
	return Eyes[0]
}

// eyeKinds is Eyes as plain kinds, for lists that only name them.
func eyeKinds() []Kind {
	out := make([]Kind, len(Eyes))
	for i, e := range Eyes {
		out[i] = e.Kind
	}
	return out
}

// EyeSetting is one more choice an eye layer has. The first choice is what an
// eye plays when it names none, except where EyesOwn says each eye has its
// own. Quiet ones sit behind More in the editor.
type EyeSetting struct {
	Key     string // the param, and the AI's key
	Label   string
	Choices []Kind
	EyesOwn bool
	Quiet   bool
}

// EyeSettings lists the choices in the order the editor shows them. They
// mirror the engine's ChronicleCutscene.eyes table; a Go test keeps them equal.
var EyeSettings = []EyeSetting{
	{Key: "eye", Label: "Which eye", Choices: eyeKinds()},
	{Key: "power", Label: "Power", EyesOwn: true, Choices: []Kind{
		{"none", "None", "an eye and nothing more"},
		{"steady", "Steady", "light leaves the lids and moves over them"},
		{"overwhelming", "Overwhelming", "more light than the lids can hold: rays through the dark, surging every few seconds"},
	}},
	{Key: "size", Label: "Size", Choices: []Kind{
		{"normal", "Normal", "in the middle of the screen"},
		{"large", "Large", "a big eye with the dark round it"},
		{"full", "Fills the screen", "takes the whole screen, its lids just inside the edges"},
		{"small", "Far off", "small, a long way away in the dark"},
	}},
	{Key: "life", Label: "How lively", Quiet: true, Choices: []Kind{
		{"awake", "Awake", "watches, glances away now and then, and blinks"},
		{"calm", "Calm", "holds the viewer's gaze a long time and seldom blinks"},
		{"restless", "Restless", "darts about, blinks often, and its pupil will not settle"},
	}},
	{Key: "lids", Label: "Lids", Quiet: true, Choices: []Kind{
		{"wide", "Wide open", "the lids open all the way"},
		{"narrowed", "Narrowed", "the lids stay half closed, as if it is judging you"},
	}},
	{Key: "sparks", Label: "Sparks", EyesOwn: true, Quiet: true, Choices: []Kind{
		{"none", "None", "nothing drifts round it"},
		{"few", "A few", "a few sparks in its power colour drift up past it"},
		{"many", "Many", "sparks in its power colour pour up past it"},
	}},
}

// eyeParam is where p keeps the setting, or nil for a key that is none.
func (p *Params) eyeParam(key string) *string {
	switch key {
	case "eye":
		return &p.Eye
	case "size":
		return &p.Size
	case "power":
		return &p.Power
	case "life":
		return &p.Life
	case "lids":
		return &p.Lids
	case "sparks":
		return &p.Sparks
	}
	return nil
}

// eyeOwn is the choice an eye plays when the layer names none.
func eyeOwn(s EyeSetting, e EyeKind) string {
	switch s.Key {
	case "power":
		return e.Power
	case "sparks":
		return e.Sparks
	}
	return s.Choices[0].Key
}

func choiceOf(list []Kind, key string) (Kind, bool) {
	for _, k := range list {
		if k.Key == key {
			return k, true
		}
	}
	return Kind{}, false
}

// EyePick is the choice the editor's picker shows selected: the layer's own,
// or what its eye plays without one.
func EyePick(p Params, s EyeSetting) string {
	if v := *p.eyeParam(s.Key); v != "" {
		return v
	}
	return eyeOwn(s, eyeKind(p.Eye))
}

// EyeGlow is the power colour the editor shows: the layer's own or its eye's.
func EyeGlow(p Params) string { return colorOr(p.Glow, eyeKind(p.Eye).Glow) }

// eyeLayer checks an overlay's eye settings. Any other kind loses them, an
// unknown choice is dropped like an unknown look, and one that is what the
// eye plays anyway is stored blank, so a scene says only what was chosen.
func eyeLayer(kind string, in Params) (Params, error) {
	var out Params
	if kind != OverlayEye {
		return out, nil
	}
	e := eyeKind(strings.ToLower(strings.TrimSpace(in.Eye)))
	for _, s := range EyeSettings {
		v := strings.ToLower(strings.TrimSpace(*in.eyeParam(s.Key)))
		if _, ok := choiceOf(s.Choices, v); ok && v != eyeOwn(s, e) {
			*out.eyeParam(s.Key) = v
		}
	}
	g, err := color(in.Glow, e.Glow)
	if err != nil {
		return out, fmt.Errorf("the power colour: %w", err)
	}
	if g != e.Glow {
		out.Glow = g
	}
	return out, nil
}

// EyeWords names an eye's settings, the eye always and the rest when they are
// not what that eye plays anyway: `, eye "Dragon god", size "Far off"`.
func EyeWords(o Overlay) string {
	if o.Kind != OverlayEye {
		return ""
	}
	var b strings.Builder
	for _, s := range EyeSettings {
		v := *o.Params.eyeParam(s.Key)
		if k, ok := choiceOf(s.Choices, v); ok {
			fmt.Fprintf(&b, ", %s %q", s.Key, k.Name)
		} else if s.Key == "eye" {
			fmt.Fprintf(&b, ", eye %q (the default)", Eyes[0].Name)
		}
	}
	if g := o.Params.Glow; g != "" {
		fmt.Fprintf(&b, ", power colour %s", ColorName(g))
	}
	return b.String()
}

// aiEye checks the eye settings an AI wrote. Unlike a saved scene, an unknown
// choice or one on another kind is refused by name, because the review would
// never show that it was dropped.
func aiEye(kind string, in Params, where string) error {
	for _, s := range EyeSettings {
		v := strings.ToLower(strings.TrimSpace(*in.eyeParam(s.Key)))
		if v == "" {
			continue
		}
		if kind != OverlayEye {
			return aiplug.BadRequestf("%s: %q has no %s; only %s does", where, kind, s.Key, OverlayEye)
		}
		if _, ok := choiceOf(s.Choices, v); !ok {
			return aiplug.BadRequestf("%s: %q is not one of the choices for %s: %s", where, v, s.Key, keys(s.Choices))
		}
	}
	if in.Glow != "" && kind != OverlayEye {
		return aiplug.BadRequestf("%s: %q has no glow; only %s does", where, kind, OverlayEye)
	}
	return nil
}

// eyeBlockKeys writes an eye's settings the way a block does.
func eyeBlockKeys(p Params) string {
	var b strings.Builder
	for _, s := range EyeSettings {
		if v := *p.eyeParam(s.Key); v != "" {
			fmt.Fprintf(&b, ", %s: %s", s.Key, v)
		}
	}
	if p.Glow != "" {
		fmt.Fprintf(&b, ", glow: %q", p.Glow)
	}
	return b.String()
}

// eyeDoc describes the settings for the block's description.
func eyeDoc() string {
	parts := make([]string, 0, len(EyeSettings))
	for _, s := range EyeSettings {
		names := make([]string, len(s.Choices))
		for i, k := range s.Choices {
			names[i] = fmt.Sprintf("`%s` (%s)", k.Key, k.Name)
		}
		def := "left out, the first"
		if s.EyesOwn {
			def = "left out, the eye's own"
		}
		parts = append(parts, fmt.Sprintf("`%s` one of %s, %s", s.Key, strings.Join(names, ", "), def))
	}
	return strings.Join(parts, "; ")
}

// writeEyes lists every eye setting with what it looks like.
func writeEyes(b *strings.Builder) {
	for _, s := range EyeSettings {
		def := "the first"
		if s.EyesOwn {
			def = "the eye's own"
		}
		fmt.Fprintf(b, "%s of the eye (`overlays[].%s`); left out, %s:\n", s.Label, s.Key, def)
		for _, k := range s.Choices {
			own := ""
			if s.Key == "eye" {
				e := eyeKind(k.Key)
				own = fmt.Sprintf("; its own colour %s, power colour %s, power %s, sparks %s", e.Color, e.Glow, e.Power, e.Sparks)
			}
			fmt.Fprintf(b, "- `%s` (%s): %s%s\n", k.Key, k.Name, k.Looks, own)
		}
		b.WriteString("\n")
	}
	b.WriteString("Power colour of the eye (`overlays[].glow`), #rrggbb: the light round the pupil, off the lids and in the sparks; left out, the eye's own.\n\n")
}
