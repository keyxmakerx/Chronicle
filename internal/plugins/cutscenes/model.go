package cutscenes

import (
	"time"
)

// The kinds a scene may use. The browser engine (static/js/cutscene_engine.js)
// draws each of these; a Go test greps the engine for every one so the two
// lists cannot drift apart. The engine draws nothing for a kind it does not
// know, so an older client never breaks on a newer scene.
const (
	BackgroundFallAsleep  = "fall-asleep"
	BackgroundBlack       = "black"
	BackgroundFadeToBlack = "fade-to-black"
	BackgroundNone        = "none"

	OverlayEye       = "eye"
	OverlayEmbers    = "embers"
	OverlayLetterbox = "letterbox"
	OverlayRain      = "rain"
	OverlayLightning = "lightning"
	OverlaySnow      = "snow"
	OverlayFog       = "fog"
	OverlayStars     = "stars"
	OverlaySigil     = "sigil"
	OverlayFirelight = "firelight"
	OverlayDust      = "dust"
	OverlayFilm      = "film"

	StyleWhisper = "whisper"
	StyleTitle   = "title"
	StylePlain   = "plain"
	StyleCaption = "caption"

	// How a black background arrives, chosen apart from what it is. The scene
	// still carries one kind name for both (KindFor), which every copy of the
	// engine knows.
	ArriveCut        = "cut"
	ArriveFade       = "fade"
	ArriveFallAsleep = "fall-asleep"

	// Where a line sits, and how it arrives and leaves. Blank is the default
	// for each (the middle, the style's own arrival, a soft blur upwards),
	// and only a choice that differs is stored.
	LayoutMiddle = "middle"
	LayoutCorner = "corner"
	TextFade     = "fade"
	TextRise     = "rise"
	TextSettle   = "settle"
	TextSlide    = "slide"
	TextSink     = "sink"
	// Arrivals and leavings that act on the letters themselves; the engine
	// draws their ink, sparks, stars, ash and water around the line.
	TextInk   = "ink"
	TextStars = "stars"
	TextBurn  = "burn"
	TextAsh   = "ash"
	TextWater = "water"

	EndingTap  = "tap"
	EndingAuto = "auto"

	// Ways a moment can be answered, and who answers it. Blank To is each
	// person watching; only "one" is stored.
	WayWrite    = "write"
	WayDirector = "director"
	// WayRoll is a moment that asks for a Draw Steel test: the server rolls
	// the viewer's own hero. It is a moment's only way.
	WayRoll = "roll"
	ToEach  = "each"
	ToOne   = "one"

	// Whose line a roll's result shows: each player's own tier, or the line
	// of the party's best roll once the Director goes on.
	PicksOwn   = "own"
	PicksParty = "party"
)

// Kind is one choice a layer offers, with the plain words the editor and the
// AI use for it.
type Kind struct {
	Key   string
	Name  string // what the editor's picker says
	Looks string // what it looks like on screen, for the AI and the editor's hint
}

// BackgroundKinds, OverlayKinds and TextStyles are every choice in the order
// the editor offers them; the first background and style are the defaults.
var (
	BackgroundKinds = []Kind{
		{BackgroundFallAsleep, "Falling asleep", "darkness creeps in from the edges in soft, blurred patches until the screen is black, like eyes closing"},
		{BackgroundFadeToBlack, "Fade to black", "the whole screen dims evenly to black"},
		{BackgroundBlack, "Black", "the screen is black at once"},
		{BackgroundNone, "Nothing", "no background of its own; only the layers on top and the words are drawn"},
	}
	OverlayKinds = []Kind{
		{OverlayEye, "An eye opens", "a single living eye opens in the middle of the screen, its iris lit from within in its colour, and blinks now and then"},
		{OverlayEmbers, "Embers", "glowing sparks drift up from the bottom of the screen in its colour"},
		{OverlayLetterbox, "Film bars", "black bars slide in from the top and bottom and stay, framing the screen like a widescreen film"},
		{OverlayRain, "Rain", "slanting rain falls at two depths under a darkened, overcast sky, with a mist where it lands"},
		{OverlayLightning, "Lightning", "the clouds gather and glow, then a forked bolt strikes with one flash once it has built, and strikes again every seven to eleven seconds; under Calm and Off there is no flash"},
		{OverlaySnow, "Snow", "flakes drift down at three depths and sway on a light wind"},
		{OverlayFog, "Fog", "banks of mist roll in from below and drift across the lower screen at different speeds"},
		{OverlayStars, "Night sky", "a night sky comes out one star at a time over the band of the Milky Way, twinkles, and now and then a star falls"},
		{OverlaySigil, "Magic circle", "a glowing circle draws itself in the middle of the screen, then a seven-pointed star and a ring of made-up runes that turns slowly"},
		{OverlayFirelight, "Firelight", "a campfire burning low in the dark, or only the warm, flickering light of a fire out of sight, by its look"},
		{OverlayDust, "Dust storm", "a dust storm blows across the screen: the light turns dim and amber, banks of dust roll past at three depths and grains streak by on the wind"},
		{OverlayFilm, "Filmed scene", "a few seconds of film fill the screen in their own colours, with the words under them; which one is its look"},
	}
	TextStyles = []Kind{
		{StyleWhisper, "Whisper", "small, spaced italic letters that fade in softly"},
		{StyleTitle, "Title", "large display letters, like a chapter heading"},
		{StylePlain, "Plain", "ordinary reading text"},
		{StyleCaption, "Caption", "small, widely spaced capitals, for a chapter number or the line under a place"},
	}
	// Backdrops and Arrivals are the background split the way the editor
	// offers it: what the background is, then how it arrives.
	Backdrops = []Kind{
		{BackgroundBlack, "Black", "the screen goes black"},
		{BackgroundNone, "Nothing", "no background of its own; only the layers on top and the words are drawn"},
	}
	Arrivals = []Kind{
		{ArriveCut, "At once", "the background is there from the first moment"},
		{ArriveFade, "Fades in", "the whole screen dims evenly"},
		{ArriveFallAsleep, "Falling asleep", "darkness creeps in from the edges in soft, blurred patches, like eyes closing"},
	}
	TextLayouts = []Kind{
		{LayoutMiddle, "In the middle", "centred on the screen, under the eye when there is one"},
		{LayoutCorner, "Corner card", "small, at the bottom left, like a film's place and time line"},
	}
	TextArrivals = []Kind{
		{TextFade, "Fades in", "the line fades in where it stands"},
		{TextRise, "Rises", "the line rises a little as it fades in"},
		{TextSettle, "Settles", "the letters start blurred and wide apart and draw together into place"},
		{TextSlide, "Slides in", "the line slides in from the left"},
		{TextInk, "Written in ink", "the line is written left to right as if by a pen, the ink wet and spreading a little before it dries"},
		{TextStars, "Drawn in stars", "stars come out along the letters one by one, joined by faint lines like a constellation, then the line shines through them"},
		{TextBurn, "Burns in", "the letters glow like embers, throw off sparks and cool to their colour"},
	}
	TextLeavings = []Kind{
		{TextFade, "Fades", "the line fades away where it stands"},
		{TextSink, "Sinks", "the line sinks a little as it fades"},
		{TextSlide, "Slides away", "the line slides back out to the left"},
		{TextAsh, "Blows away as ash", "the line crumbles from the left into glowing ash that drifts away on the wind"},
		{TextWater, "Sinks into water", "the line sinks below a dark water line, its reflection rippling away beneath it"},
	}
	// WayKinds are the ways a moment offers, in the order they are stored
	// and drawn; the first is the default for a moment that names none.
	WayKinds = []Kind{
		{WayWrite, "Write it", "the player writes the answer in their own words"},
		{WayDirector, "Leave it to the Director", "the Director answers it for them"},
		{WayRoll, "Roll a test", "the player's own hero makes a Draw Steel test, rolled by the server; it is the moment's only way, and needs a `roll` saying which test"},
	}
	// RollTests are the characteristics a moment can ask for, the keys of the
	// game system's power roll.
	RollTests = []Kind{
		{"might", "Might", "a test of strength and endurance"},
		{"agility", "Agility", "a test of speed, balance and reflexes"},
		{"reason", "Reason", "a test of knowledge and logic"},
		{"intuition", "Intuition", "a test of instinct and perception"},
		{"presence", "Presence", "a test of force of personality"},
	}
	RollDifficulties = []Kind{
		{"easy", "Easy", "an easy test"},
		{"medium", "Medium", "an ordinary test"},
		{"hard", "Hard", "a hard test"},
	}
	RollPicks = []Kind{
		{PicksOwn, "Each player sees their own line", "each player's own roll picks the line they read"},
		{PicksParty, "The party's best roll picks the line", "no one sees a line until you go on; then everyone reads the line of the best roll among them"},
	}
	Answerers = []Kind{
		{ToEach, "Each person watching", "everyone the scene is shown to answers"},
		{ToOne, "One person", "one person answers: whoever answers first"},
	}
	EndingKinds = []Kind{
		{EndingTap, "When they tap", "a quiet Close appears once the last layer has finished; a tap, click or Esc closes it, and if nobody does it closes by itself after a wait (20 seconds unless `wait` says)"},
		{EndingAuto, "By itself", "it closes on its own a few seconds after the last layer has finished"},
	}
)

// KindFor is the background kind stored for a backdrop and an arrival: a
// black backdrop is named by its arrival.
func KindFor(backdrop, arrival string) string {
	if backdrop == BackgroundNone {
		return BackgroundNone
	}
	switch arrival {
	case ArriveCut:
		return BackgroundBlack
	case ArriveFade:
		return BackgroundFadeToBlack
	}
	return BackgroundFallAsleep
}

// BackdropOf and ArrivalOf split a stored background kind back into the
// editor's two choices.
func BackdropOf(kind string) string {
	if kind == BackgroundNone {
		return BackgroundNone
	}
	return BackgroundBlack
}

func ArrivalOf(kind string) string {
	switch kind {
	case BackgroundBlack, BackgroundNone:
		return ArriveCut
	case BackgroundFadeToBlack:
		return ArriveFade
	}
	return ArriveFallAsleep
}

// Look is one way a kind can be drawn. The ids and names mirror the engine's
// ChronicleCutscene.looks table, in its order, the first being the one the
// engine plays when a scene names none; a Go test reads the engine to keep
// them equal.
type Look struct {
	Key   string
	Name  string
	Looks string
	Pupil string // an eye look's own pupil, drawn when the layer names none
}

// Looks lists the looks of each kind that has them. A look on any other kind,
// or one not listed here, is dropped, and the engine plays the default.
var Looks = map[string][]Look{
	BackgroundFallAsleep: {
		{"ink", "Ink in water", "darkness bleeds in from the edges like ink spreading through water, in curling soft tendrils that meet in the middle", ""},
		{"eyelids", "Heavy eyelids", "soft dark patches breathe in from the edges while eyelids droop and flutter open twice before they give in", ""},
		{"drift", "The page drifts off", "the screen itself blurs, loses its colour and sinks while darkness closes in like tunnel vision and soft dark spots float across it", ""},
	},
	// The fade's other looks are scene changes drawn by the effects engine; a
	// player without it plays them as the even fade.
	BackgroundFadeToBlack: {
		{"fade", "Even fade", "the whole screen dims evenly", ""},
		{"burn", "Burns away", "the page burns away from one side, its edge glowing like an ember and charring what it has not reached yet", ""},
		{"spill", "Ink spills", "ink spills from the middle, pushed out of round by a slow swirl, with a wet stain spreading ahead of it", ""},
		{"sweep", "Light sweeps", "a band of warm light crosses the screen and leaves the dark behind it", ""},
		{"dust", "Dust storm rolls in", "a wall of dust rolls across from one side, its billowing front lit amber, and leaves the dark behind it", ""},
	},
	OverlayEye: {
		{"rift", "Burning seam", "a burning seam runs along the closed lids, then they part on a living eye with a round pupil that narrows onto you, lit from within in its colour", PupilRound},
		{"almond", "Lids part", "the closed lids part on a living eye with a slit pupil, its iris lit from within; it watches, and now and then it blinks", PupilSlit},
		{"gather", "Sparks gather", "sparks drift up out of the dark and gather, and the open eye shows through them", PupilSlit},
	},
	OverlayFirelight: {
		{"campfire", "Campfire", "a campfire burns low in the middle of the screen, its light flickering over the ground and up into the smoke; under Calm and Off only its light shows", ""},
		{"glow", "Only its light", "the warm, flickering light of a fire just out of sight below, with the dark gathering above it", ""},
	},
	OverlayFilm: {
		{"tear", "A tear in the air", "the air splits open on a violet sky over ruins, and something horned walks up to the other side", ""},
		{"sun", "The black sun", "the sun goes black over a bare ridge and red fire crawls out around its edge", ""},
		{"deep", "The deep", "under dark water a tentacle uncurls towards the light, and then the rest of it moves", ""},
		{"slime", "The slime", "black slime in the dark; one eye opens in it, then another, until it is full of them", ""},
		{"flesh", "Look closer", "raw red lids draw back from one great eye, and its pupil turns out to be a cluster of smaller eyes, all looking at the player; body horror, so only for a table that is fine with it", ""},
		{"horror", "The wrong face", "black, then one ordinary eye opens, and a second beside it, a little too low and tilted; the first blinks sideways, and all at once many more kinds of eyes open round them; body horror, so only for a table that is fine with it", ""},
		{"glass", "The broken world", "a lone cottage on a hill; the world round it cracks like glass, each piece shows a different adventure, and the edges burn out to white, with the words dark on it", ""},
		{"time", "Time turns back", "a great clock slows and stops, its sand hangs in the air and the colour drains away, and then the same moment runs backwards", ""},
		{"step", "The teleport", "through the traveller's own eyes: light climbs out of the floor, the hall comes apart, and they are pulled through a tunnel into the dark, so the next words can say where they are; fast movement", ""},
		{"book", "The land stands up", "a book opens on a table and a painted land folds up out of its pages: mountains, a castle, a village and a paper sea; then night falls and the windows light, so the next words can name the place the party has reached", ""},
		{"letter", "The sealed letter", "by candlelight a wax seal cracks and a letter unfolds, and the scene's words are written on its paper by hand, one line after another, as a letter the players read; a caption is its signature, at the right", ""},
		{"secret", "The letter and the flame", "the same letter, but after nine seconds the candle leans in close; a line that starts then and burns in is a hidden one the heat brings up", ""},
		{"doors", "The great doors", "two blows on tall bronze doors, light in the crack, the torches blow out, and a horned dragon with burning eyes is already standing there", ""},
		{"window", "A great deed", "broken panes rise in a dark chapel and lock together into a stained glass window of a hero over a sea wyrm, and the sun comes through, for a deed worth remembering", ""},
		{"fallen", "A hero falls", "the same stained glass window breaks, the candles go out one by one, and one piece stays lit, for a hero's death", ""},
		{"treasure", "The treasure chest", "a chest opens, gold leaps out and a shining sword rises, turning", ""},
		{"mimic", "The mimic", "the same chest and the same gold, until the gold sinks and it opens its eyes, licks its teeth and snaps shut", ""},
		{"demon", "The alchemist turns", "an alchemist drinks a glowing green vial, the magic tears him open and horns rip out of his brow, and it ends on the dark outline of a demon with red eyes, for anyone who becomes a demon or something worse; body horror with a lot of blood", ""},
		{"wolf", "The wolf rises", "a starving wolf drinks from a pool of raw magic, new limbs and bone tear out of it as it grows huge, and it ends on a dark outline with seven glowing eyes, for a monster made or woken by magic; body horror with some blood", ""},
	},
}

// Pupils an eye can be drawn with, whatever its look. Ids and names mirror
// the engine's ChronicleCutscene.pupils table, in its order; a Go test reads
// the engine to keep them equal. A layer naming none gets its look's own.
const (
	PupilRound = "round"
	PupilSlit  = "slit"
)

var Pupils = []Kind{
	{PupilRound, "Round", "a round black pupil that widens and narrows"},
	{PupilSlit, "Dragon slit", "a tall reptilian slit that narrows and flares with the fire, in a scaled, veined iris"},
}

// pupilOf returns the pupil's entry, or false for an unknown one.
func pupilOf(key string) (Kind, bool) {
	for _, p := range Pupils {
		if p.Key == key {
			return p, true
		}
	}
	return Kind{}, false
}

// lookOf returns the look's entry for kind, or false when kind has no such
// look.
func lookOf(kind, key string) (Look, bool) {
	for _, l := range Looks[kind] {
		if l.Key == key {
			return l, true
		}
	}
	return Look{}, false
}

// Limits on a scene. Numbers outside them are clamped, never refused; counts
// and text lengths over them are refused with a plain sentence.
const (
	MaxNameChars = 120
	MaxOverlays  = 8
	MaxTextLines = 12
	MaxSayChars  = 280
	MaxMoments   = 6
	MaxAskChars  = 200
	MaxNoteChars = 500
	MaxRollChars = 200
	RollTiers    = 3
	MinSeconds   = 0.5
	MaxSeconds   = 60.0
	MaxAt        = 120.0
	MaxAfter     = 60.0
	DefaultAfter = 3.0
	// A tap scene nobody taps ends by itself this long after its last layer;
	// 0 waits for a tap for ever. The wait counts only while the scene is
	// not holding on a moment.
	DefaultWait    = 20.0
	MaxWait        = 600.0
	DefaultSeconds = 5.0
	// MaxBodyBytes caps a scene sent as JSON or a form; a full scene is a few
	// kilobytes.
	MaxBodyBytes = 64 << 10
)

// Default colours, used when a layer comes without one.
const (
	DefaultEyeColor    = "#3dff7a"
	DefaultEmbersColor = "#ff9a3c"
)

// DefaultColors is each coloured kind's own colour, mirroring the engine's
// ChronicleCutscene.colors (TestEngineColorsMatchTheServer). Film bars take
// none.
var DefaultColors = map[string]string{
	OverlayEye:       DefaultEyeColor,
	OverlayEmbers:    DefaultEmbersColor,
	OverlayRain:      "#9fb4c8",
	OverlayLightning: "#cfe0ff",
	OverlaySnow:      "#f2f6ff",
	OverlayFog:       "#8c96a0",
	OverlayStars:     "#fff3dc",
	OverlaySigil:     "#b47cff",
	OverlayFirelight: "#ffa04a",
	OverlayDust:      "#c8955a",
}

// Scene is a cut scene, in the shape the engine reads and the database keeps
// (one JSON column per layer).
type Scene struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Background Background `json:"background"`
	Overlays   []Overlay  `json:"overlays"`
	Text       []TextLine `json:"text"`
	Moments    []Moment   `json:"moments,omitempty"`
	Ending     Ending     `json:"ending"`
	UpdatedAt  time.Time  `json:"-"`
}

// Moment is a beat on the timeline where the scene stops and asks one
// question, holding until the Director lets it go on. Note is the
// Director's own text: PlayerScene drops it before a scene leaves the
// editor, so it never reaches a player or a Foundry client.
type Moment struct {
	At   float64 `json:"at"`
	Ask  string  `json:"ask"`
	Ways []Way   `json:"ways"`
	To   string  `json:"to,omitempty"`
	Note string  `json:"note,omitempty"`
	Roll *Roll   `json:"roll,omitempty"`
}

// Roll is the test a moment asks for. Lines holds what each tier reads (tier
// 1, 2, 3): the Director's own text, so PlayerScene drops it and a player's
// screen only learns which test is rolled.
type Roll struct {
	Test       string   `json:"test"`
	Difficulty string   `json:"difficulty"`
	Picks      string   `json:"picks"`
	Lines      []string `json:"lines,omitempty"`
}

// Way is one way to answer a moment.
type Way struct {
	Kind string `json:"kind"`
}

// PlayerScene is the scene as it may leave the editor: every moment without
// the Director's note and without the lines a roll's tiers read. The moments list is copied, so the caller's scene
// keeps its notes.
func PlayerScene(sc Scene) Scene {
	if len(sc.Moments) == 0 {
		return sc
	}
	ms := make([]Moment, len(sc.Moments))
	for i, m := range sc.Moments {
		m.Note = ""
		if m.Roll != nil {
			r := *m.Roll
			r.Lines = nil
			m.Roll = &r
		}
		ms[i] = m
	}
	sc.Moments = ms
	return sc
}

// Params are a layer's settings beyond kind and timing: an overlay's colour,
// the look of a kind that has several (falling asleep, the eye), and what an
// eye is. An
// unknown param is dropped when the layer is read.
type Params struct {
	Color string `json:"color,omitempty"`
	Look  string `json:"look,omitempty"`
	Pupil string `json:"pupil,omitempty"` // eye only; empty draws its look's own

	// Eye only, see EyeSettings; empty plays what the eye does without it.
	Eye    string `json:"eye,omitempty"`
	Size   string `json:"size,omitempty"`
	Power  string `json:"power,omitempty"`
	Glow   string `json:"glow,omitempty"` // the power's colour
	Life   string `json:"life,omitempty"`
	Lids   string `json:"lids,omitempty"`
	Sparks string `json:"sparks,omitempty"`
}

// Background is the bottom layer: how the screen goes dark.
//
// In is how it arrives when written apart from Kind; Normalize folds it into
// Kind's name and stores it empty.
type Background struct {
	Kind    string  `json:"kind"`
	In      string  `json:"in,omitempty"`
	Seconds float64 `json:"seconds"`
	Params  Params  `json:"params"`
}

// Overlay is one animation drawn on top of the background, in list order.
type Overlay struct {
	Kind    string  `json:"kind"`
	At      float64 `json:"at"`
	Seconds float64 `json:"seconds"`
	Params  Params  `json:"params"`
}

// TextLine is one line of words. Say is plain text, never HTML. Layout, In
// and Out are stored only when they differ from the defaults.
type TextLine struct {
	Say     string  `json:"say"`
	At      float64 `json:"at"`
	Seconds float64 `json:"seconds"`
	Style   string  `json:"style"`
	Layout  string  `json:"layout,omitempty"`
	In      string  `json:"in,omitempty"`
	Out     string  `json:"out,omitempty"`
}

// Ending says how the scene closes. After (auto only) is seconds after the
// last layer has finished. Wait (tap only) is how long a tap scene nobody
// taps waits after its last layer before it ends by itself; nil is
// DefaultWait, so only a wait that differs is stored, and 0 means never.
type Ending struct {
	Kind  string   `json:"kind"`
	After *float64 `json:"after,omitempty"`
	Wait  *float64 `json:"wait,omitempty"`
}

// Rewatch windows the Show sheet offers, by their form value.
var RewatchChoices = []struct {
	Key   string
	Name  string
	Hours int
}{
	{"1h", "1 hour", 1},
	{"12h", "Tonight (12 hours)", 12},
	{"72h", "3 days", 72},
}

// DefaultRewatch is the Show sheet's preselected window.
const DefaultRewatch = "12h"

// MaxViewers caps how many people one showing names.
const MaxViewers = 100

// LiveFor is how long after it starts a showing that was not stopped still
// counts as playing: longer than the longest scene the limits allow.
const LiveFor = 5 * time.Minute

// Showing is one play of a scene to named people.
type Showing struct {
	ID           string
	CampaignID   string
	SceneID      string // "" once the scene is deleted
	Scene        Scene  // the scene as it was shown
	ShownBy      string
	ShownAt      time.Time
	RewatchUntil time.Time
	StoppedAt    *time.Time
	Released     int // a bit per moment the Director let go
	Viewers      []ShowingViewer
}

// ShowingViewer is one person a showing was for.
type ShowingViewer struct {
	UserID    string
	Name      string // filled by the service from the member list
	WatchedAt *time.Time
}

// Live reports whether the showing was put on screens moments ago, or still
// holds on a moment, which is when the editor lists it as showing.
func (s Showing) Live(now time.Time) bool {
	return s.StoppedAt == nil && (now.Sub(s.ShownAt) < LiveFor || s.Holding(now))
}

// Stoppable reports whether Stop still means something: a scene that waits
// for a tap can stay up long after Live, and a player may be rewatching it,
// so Stop stays until the showing is stopped or its window closes. A stop
// with nothing on screen is harmless.
func (s Showing) Stoppable(now time.Time) bool {
	return s.StoppedAt == nil && now.Before(s.RewatchUntil)
}

// Viewer is the person asking, as the service needs them. Director is the
// campaign owner or a member with DM access (CanAuthorDmOnly).
type Viewer struct {
	UserID   string
	Director bool
	// Name is who the roll log shows for a roll made on their behalf; the
	// service fills it from the member list, never from a request.
	Name string
}

// Member is one person in the campaign, from the member list.
type Member struct {
	UserID   string
	Name     string
	Director bool // the owner or a co-DM
}

// Place says where a member is now. Both false is away.
type Place struct {
	Chronicle bool
	Foundry   bool
}

// Words is how the Show sheet says a place.
func (p Place) Words() string {
	switch {
	case p.Chronicle && p.Foundry:
		return "Both"
	case p.Chronicle:
		return "In Chronicle"
	case p.Foundry:
		return "In Foundry"
	}
	return "Away"
}

// Here is true when the member has Chronicle or Foundry open.
func (p Place) Here() bool { return p.Chronicle || p.Foundry }

// AudienceRow is one person on the Show sheet.
type AudienceRow struct {
	Member
	Place Place
	You   bool
}

// ShowInput is what the Show sheet posts.
type ShowInput struct {
	To      []string
	Rewatch string // a RewatchChoices key; "" is the default
}

// MineItem is one of the caller's own showings still inside its window, in
// the shape GET /cutscenes/mine sends. Stopped tells the stage not to play a
// showing the Director called off when the page opens; it can still be
// watched again by choice.
type MineItem struct {
	ShowingID    string    `json:"showingId"`
	Name         string    `json:"name"`
	ShownAt      time.Time `json:"shownAt"`
	RewatchUntil time.Time `json:"rewatchUntil"`
	Watched      bool      `json:"watched"`
	Stopped      bool      `json:"stopped"`
	// Holding is a showing still waiting on the Director at a moment: the
	// stage puts it back on a screen that opens, watched or not.
	Holding bool `json:"holding,omitempty"`
}

// ShowingRead is one showing as a viewer reads it to play it.
type ShowingRead struct {
	ShowingID    string    `json:"showingId"`
	RewatchUntil time.Time `json:"rewatchUntil"`
	Scene        Scene     `json:"scene"`
	// Released lists the moments the Director let go and Answers the
	// caller's own, so a screen that opens mid-hold lands on the beat with
	// what they already sent. Both are left out when empty.
	Released []int      `json:"released,omitempty"`
	Answers  []MyAnswer `json:"answers,omitempty"`
}

// MemberShowing is one showing as the sync API hands it to the Foundry GM
// client, with the scene to play.
type MemberShowing struct {
	ShowingID    string     `json:"showingId"`
	Name         string     `json:"name"`
	ShownAt      time.Time  `json:"shownAt"`
	RewatchUntil time.Time  `json:"rewatchUntil"`
	Scene        Scene      `json:"scene"`
	Holding      bool       `json:"holding,omitempty"`
	Released     []int      `json:"released,omitempty"`
	Answers      []MyAnswer `json:"answers,omitempty"`
}

// ShowingReport is one showing on the Director's recent list.
type ShowingReport struct {
	ShowingID    string         `json:"showingId"`
	SceneID      string         `json:"sceneId,omitempty"`
	Name         string         `json:"name"`
	ShownAt      time.Time      `json:"shownAt"`
	RewatchUntil time.Time      `json:"rewatchUntil"`
	Stopped      bool           `json:"stopped"`
	Live         bool           `json:"live"`
	CanStop      bool           `json:"canStop"`
	Viewers      []ReportViewer `json:"viewers"`
}

// ReportOf is a showing as the Director's recent list shows it. Viewers'
// names are the caller's to fill first.
func ReportOf(sh Showing, now time.Time) ShowingReport {
	r := ShowingReport{ShowingID: sh.ID, SceneID: sh.SceneID, Name: sh.Scene.Name, ShownAt: sh.ShownAt, RewatchUntil: sh.RewatchUntil,
		Stopped: sh.StoppedAt != nil, Live: sh.Live(now), CanStop: sh.Stoppable(now), Viewers: []ReportViewer{}}
	for _, vw := range sh.Viewers {
		r.Viewers = append(r.Viewers, ReportViewer{UserID: vw.UserID, Name: vw.Name, Watched: vw.WatchedAt != nil})
	}
	return r
}

// ReportViewer is one person on a showing report.
type ReportViewer struct {
	UserID  string `json:"userId"`
	Name    string `json:"name"`
	Watched bool   `json:"watched"`
}
