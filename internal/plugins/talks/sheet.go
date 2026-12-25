package talks

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// What an argument leaned on besides a motivation or a pitfall.
const (
	pickPlain = "none"
	pickRead  = "read"
)

// What a pick turns out to be for this NPC.
const (
	kindAppeal  = "appeal"
	kindReused  = "reused"
	kindPitfall = "pitfall"
	kindPlain   = "none"
	kindRead    = "read"
	kindLie     = "lie"
	kindHand    = "hand"
)

// How much of a talk is kept. Together they keep the document well under the
// system state's 16 KiB half.
const (
	keepTurns = 20
	keepUndo  = 12
	keepLog   = 20
	nameMax   = 40
)

// Sheet is an NPC's negotiation as stored: the document the game system's own
// negotiation box has always kept, plus Talk, so there is one record and no
// second tracker. A field the system's box writes keeps its name and meaning.
type Sheet struct {
	Attitude        string    `json:"attitude"`
	Interest        int       `json:"interest"`
	Patience        int       `json:"patience"`
	Impression      *int      `json:"impression"`
	Motivations     []string  `json:"motivations"`
	Pitfalls        []string  `json:"pitfalls"`
	Found           Found     `json:"found"`
	Used            []string  `json:"used"`
	Speakers        int       `json:"speakers"`
	LanguageApplied int       `json:"languageApplied"`
	Shown           bool      `json:"shown"`
	Over            bool      `json:"over"`
	Log             []LogLine `json:"log"`
	Talk            Talk      `json:"talk"`
}

// Found is what the players have been told.
type Found struct {
	Motivations []string `json:"motivations"`
	Pitfalls    []string `json:"pitfalls"`
}

// LogLine is one line of the system box's log.
type LogLine struct {
	At   string `json:"at"`
	Text string `json:"text"`
}

// Talk is the part of the document only this package writes.
type Talk struct {
	// Rev counts changes. An edit names the one it was made against, so the
	// same press sent twice, or two Directors at once, counts once.
	Rev int `json:"rev"`
	// Plain is set once an argument leaned on nothing, which is when "the same
	// argument again" means something. Read is set until the next argument.
	Plain bool   `json:"plain,omitempty"`
	Read  bool   `json:"read,omitempty"`
	Turns []Turn `json:"turns,omitempty"`
	Undo  []Step `json:"undo,omitempty"`
	Ask   *Ask   `json:"ask,omitempty"`
}

// Turn is one thing that moved the talk, with the meters before and after.
type Turn struct {
	Kind     string `json:"k"`
	Hero     string `json:"h,omitempty"`
	HeroName string `json:"n,omitempty"`
	Pick     string `json:"m,omitempty"`
	Tier     int    `json:"t,omitempty"`
	Great    bool   `json:"g,omitempty"`
	Same     bool   `json:"s,omitempty"`
	Natural  bool   `json:"nat,omitempty"`
	Roll     *Roll  `json:"r,omitempty"`
	From     Delta  `json:"a"`
	To       Delta  `json:"b"`
}

// Roll is a roll the server made for a hero.
type Roll struct {
	Dice       []int  `json:"dice"`
	Stat       string `json:"stat"`
	StatValue  int    `json:"statValue"`
	Skill      string `json:"skill,omitempty"`
	SkillValue int    `json:"skillValue,omitempty"`
	Total      int    `json:"total"`
}

// Step is everything a change can alter, as it was before it.
type Step struct {
	Attitude        string   `json:"at"`
	Interest        int      `json:"i"`
	Patience        int      `json:"p"`
	Motivations     []string `json:"m,omitempty"`
	Pitfalls        []string `json:"x,omitempty"`
	Found           Found    `json:"f"`
	Used            []string `json:"u,omitempty"`
	Speakers        int      `json:"s,omitempty"`
	LanguageApplied int      `json:"l,omitempty"`
	Plain           bool     `json:"pl,omitempty"`
	Read            bool     `json:"rd,omitempty"`
	// Turns is how many turns the change added, which undoing it takes away.
	Turns int `json:"n,omitempty"`
}

// Ask is a roll a hero has been asked for. Its id is spent by the first roll.
type Ask struct {
	ID       string `json:"id"`
	Hero     string `json:"hero"`
	HeroName string `json:"heroName"`
	Owner    string `json:"owner"`
	Pick     string `json:"pick"`
	// Rolling is when a roll for it began; until it ends or goes stale nobody
	// else can roll.
	Rolling *time.Time `json:"rolling,omitempty"`
	Claim   string     `json:"claim,omitempty"`
}

// readSheet reads a stored document, dropping what the rules don't know, so a
// record from an older box or another version never breaks a talk.
func readSheet(r *Rules, raw json.RawMessage) Sheet {
	var s Sheet
	att := r.attitude("")
	s.Interest, s.Patience = att.Interest, att.Patience
	if len(raw) > 0 && string(raw) != "{}" {
		var in Sheet
		in.Interest, in.Patience = s.Interest, s.Patience
		if json.Unmarshal(raw, &in) == nil {
			s = in
		}
	}
	s.Attitude = r.attitude(s.Attitude).Slug
	s.Interest, s.Patience = r.clamp(s.Interest), r.clamp(s.Patience)
	known := func(in []string) []string {
		out := []string{}
		for _, v := range in {
			if _, ok := r.motivation(v); ok && !slices.Contains(out, v) {
				out = append(out, v)
			}
		}
		return out
	}
	s.Motivations, s.Pitfalls, s.Used = known(s.Motivations), known(s.Pitfalls), known(s.Used)
	s.Found.Motivations, s.Found.Pitfalls = known(s.Found.Motivations), known(s.Found.Pitfalls)
	s.Over = s.ended(r)
	if s.Log == nil {
		s.Log = []LogLine{}
	}
	return s
}

// begun is true once anyone has argued.
func (s *Sheet) begun() bool {
	return slices.ContainsFunc(s.Talk.Turns, func(t Turn) bool { return t.Kind != kindHand })
}

func (s *Sheet) ended(r *Rules) bool {
	return s.Interest <= r.Min || s.Interest >= r.Max || s.Patience <= r.Min
}

// public is the half any viewer of the page may read: what was found, in
// names. The meters are never in it.
func (s *Sheet) public(r *Rules) map[string]any {
	names := func(in []string) []string {
		out := []string{}
		for _, v := range in {
			if m, ok := r.motivation(v); ok {
				out = append(out, m.Name)
			}
		}
		return out
	}
	return map[string]any{"shown": false, "motivationsFound": names(s.Found.Motivations), "pitfallsFound": names(s.Found.Pitfalls)}
}

// kindOf is what a pick is for this NPC now, and false for one that is
// neither set on them nor one of the two that always are.
func (s *Sheet) kindOf(pick string) (string, bool) {
	switch {
	case pick == pickPlain:
		return kindPlain, true
	case pick == pickRead:
		return kindRead, true
	case slices.Contains(s.Pitfalls, pick):
		return kindPitfall, true
	case slices.Contains(s.Motivations, pick):
		if slices.Contains(s.Used, pick) {
			return kindReused, true
		}
		return kindAppeal, true
	}
	return "", false
}

func needsRoll(kind string) bool {
	return kind == kindAppeal || kind == kindPlain || kind == kindRead
}

// effect is what an argument of this kind does.
func (r *Rules) effect(kind string, tier int, natural bool) Delta {
	i := min(max(tier, 1), 3) - 1
	switch kind {
	case kindAppeal:
		return r.Appeal[i]
	case kindRead:
		return r.Read[i]
	case kindReused:
		return r.Reused
	case kindPitfall:
		return r.Pitfall
	case kindLie:
		return r.Lie
	case kindPlain:
		d := r.Plain[i]
		if natural {
			d.Patience = r.NaturalPatience
		}
		return d
	}
	return Delta{}
}

// remember stores what a change is about to alter, so it can be undone.
func (s *Sheet) remember(turns int) {
	s.Talk.Undo = append(s.Talk.Undo, Step{Attitude: s.Attitude, Interest: s.Interest, Patience: s.Patience,
		Motivations: slices.Clone(s.Motivations), Pitfalls: slices.Clone(s.Pitfalls),
		Found: Found{Motivations: slices.Clone(s.Found.Motivations), Pitfalls: slices.Clone(s.Found.Pitfalls)},
		Used:  slices.Clone(s.Used), Speakers: s.Speakers, LanguageApplied: s.LanguageApplied, Plain: s.Talk.Plain, Read: s.Talk.Read, Turns: turns})
	if n := len(s.Talk.Undo); n > keepUndo {
		s.Talk.Undo = s.Talk.Undo[n-keepUndo:]
	}
}

// undo puts back everything as it was before the last change.
func (s *Sheet) undo(r *Rules) error {
	n := len(s.Talk.Undo)
	if n == 0 {
		return apperror.NewConflict("There is nothing left to undo.")
	}
	b := s.Talk.Undo[n-1]
	s.Talk.Undo = s.Talk.Undo[:n-1]
	s.Attitude, s.Interest, s.Patience = b.Attitude, b.Interest, b.Patience
	s.Motivations, s.Pitfalls, s.Found, s.Used = orEmpty(b.Motivations), orEmpty(b.Pitfalls), Found{Motivations: orEmpty(b.Found.Motivations), Pitfalls: orEmpty(b.Found.Pitfalls)}, orEmpty(b.Used)
	s.Speakers, s.LanguageApplied, s.Talk.Plain, s.Talk.Read = b.Speakers, b.LanguageApplied, b.Plain, b.Read
	s.Talk.Turns = s.Talk.Turns[:max(len(s.Talk.Turns)-b.Turns, 0)]
	s.Log = s.Log[:max(len(s.Log)-b.Turns, 0)]
	s.Over = s.ended(r)
	return nil
}

func orEmpty(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

// argument is one argument to apply.
type argument struct {
	hero, heroName, pick string
	tier                 int
	natural, same, great bool
	roll                 *Roll
}

// argue applies an argument.
func (s *Sheet) argue(r *Rules, a argument, now time.Time) error {
	if s.Over {
		return apperror.NewConflict("The talk has already ended. Undo the last argument, or start over.")
	}
	kind, ok := s.kindOf(a.pick)
	if !ok {
		return apperror.NewValidation("Pick what the hero brought up.")
	}
	if kind == kindRead && s.Talk.Read {
		return apperror.NewConflict("They have to make an argument before anyone can try to read them again.")
	}
	if a.same && (kind != kindPlain || !s.Talk.Plain || r.RepeatTier == 0) {
		return apperror.NewValidation("Only an argument that touched nothing can be the same one again.")
	}
	switch {
	case !needsRoll(kind):
		a.tier, a.natural, a.great, a.roll = 0, false, false, nil
	case a.same:
		a.tier, a.natural, a.great, a.roll = r.RepeatTier, false, false, nil
	case a.great:
		if kind == kindRead {
			return apperror.NewValidation("Trying to read them always takes a roll.")
		}
		a.tier, a.natural = 3, false
	case a.tier < 1 || a.tier > 3:
		return apperror.NewValidation("Pick the row the roll landed on.")
	}
	a.natural = a.natural && kind == kindPlain
	s.remember(1)
	s.move(r, Turn{Kind: kind, Hero: a.hero, HeroName: clip(a.heroName, nameMax), Pick: a.pick, Tier: a.tier, Great: a.great, Same: a.same,
		Natural: a.natural, Roll: a.roll}, r.effect(kind, a.tier, a.natural), now)
	switch kind {
	case kindAppeal:
		s.Used = append(s.Used, a.pick)
	case kindPlain:
		s.Talk.Plain = true
	}
	s.Talk.Read = kind == kindRead
	return nil
}

// move adds the turn and changes the meters.
func (s *Sheet) move(r *Rules, t Turn, d Delta, now time.Time) {
	t.From = Delta{s.Interest, s.Patience}
	s.Interest, s.Patience = r.clamp(s.Interest+d.Interest), r.clamp(s.Patience+d.Patience)
	t.To = Delta{s.Interest, s.Patience}
	s.Over = s.ended(r)
	s.Talk.Turns = append(s.Talk.Turns, t)
	if n := len(s.Talk.Turns); n > keepTurns {
		s.Talk.Turns = s.Talk.Turns[n-keepTurns:]
	}
	s.Log = append(s.Log, LogLine{At: now.UTC().Format(time.RFC3339), Text: logText(r, t)})
	if n := len(s.Log); n > keepLog {
		s.Log = s.Log[n-keepLog:]
	}
}

// lie takes back interest for an argument that was a lie and won nothing.
func (s *Sheet) lie(r *Rules, now time.Time) error {
	n := len(s.Talk.Turns)
	if n == 0 || !s.Talk.Turns[n-1].lieFits() || s.Interest <= r.Min {
		return apperror.NewConflict("Only the last argument can be a lie, and only when it didn't win them over.")
	}
	s.remember(1)
	last := s.Talk.Turns[n-1]
	s.move(r, Turn{Kind: kindLie, Hero: last.Hero, HeroName: last.HeroName}, r.Lie, now)
	return nil
}

func (t Turn) lieFits() bool {
	return t.Kind != kindRead && t.Kind != kindLie && t.Kind != kindHand && t.To.Interest <= t.From.Interest
}

// tell lets the players know about one motivation or pitfall, or takes it
// back.
func (s *Sheet) tell(pick string, known bool) error {
	list := &s.Found.Motivations
	switch {
	case slices.Contains(s.Pitfalls, pick):
		list = &s.Found.Pitfalls
	case !slices.Contains(s.Motivations, pick):
		return apperror.NewValidation("That isn't set on this NPC.")
	}
	if slices.Contains(*list, pick) == known {
		return nil
	}
	s.remember(0)
	if known {
		*list = append(*list, pick)
	} else {
		*list = without(*list, pick)
	}
	return nil
}

// set makes a motivation something the NPC cares about, is offended by, or
// neither. Its use and whether players know it go with it.
func (s *Sheet) set(r *Rules, pick, as string) error {
	if _, ok := r.motivation(pick); !ok {
		return apperror.NewValidation("The game system has no such motivation.")
	}
	s.remember(0)
	for _, l := range []*[]string{&s.Motivations, &s.Pitfalls, &s.Used, &s.Found.Motivations, &s.Found.Pitfalls} {
		*l = without(*l, pick)
	}
	switch as {
	case "cares":
		s.Motivations = append(s.Motivations, pick)
	case "offends":
		s.Pitfalls = append(s.Pitfalls, pick)
	case "":
	default:
		return apperror.NewValidation("A motivation is something they care about, are offended by, or neither.")
	}
	return nil
}

// start puts the meters where an attitude starts them and forgets how the
// talk went, but not who the NPC is.
func (s *Sheet) start(r *Rules, slug string, speakers int) {
	s.remember(0)
	att := r.attitude(slug)
	s.Attitude, s.Speakers = att.Slug, speakers
	s.Interest = r.clamp(att.Interest)
	s.Patience = r.clamp(att.Patience + r.languageBonus(speakers))
	s.LanguageApplied = s.Patience - r.clamp(att.Patience)
	s.Used, s.Log, s.Talk.Turns, s.Talk.Plain, s.Talk.Read = []string{}, []LogLine{}, nil, false, false
	s.Over = s.ended(r)
}

// speak changes how many heroes speak the NPC's language, moving patience only
// by what that changes.
func (s *Sheet) speak(r *Rules, speakers int, now time.Time) error {
	if speakers < 0 || speakers > 99 {
		return apperror.NewValidation("Say how many heroes speak their language.")
	}
	base := s.Patience - s.LanguageApplied
	after := r.clamp(base + r.languageBonus(speakers))
	if after == s.Patience {
		s.remember(0)
	} else {
		s.remember(1)
		s.move(r, Turn{Kind: kindHand, Pick: "language"}, Delta{Patience: after - s.Patience}, now)
	}
	s.Speakers, s.LanguageApplied = speakers, after-base
	return nil
}

// byHand sets one meter to a number the Director chose.
func (s *Sheet) byHand(r *Rules, meter string, to int, now time.Time) error {
	to = r.clamp(to)
	d := Delta{Interest: to - s.Interest}
	if meter == "patience" {
		d = Delta{Patience: to - s.Patience}
	} else if meter != "interest" {
		return apperror.NewValidation("Interest and patience are the two meters.")
	}
	if d == (Delta{}) {
		return nil
	}
	s.remember(1)
	s.move(r, Turn{Kind: kindHand}, d, now)
	return nil
}

func without(in []string, v string) []string {
	out := []string{}
	for _, x := range in {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}

// logText is a turn as the game system's own box lists it.
func logText(r *Rules, t Turn) string {
	m, _ := r.motivation(t.Pick)
	what := map[string]string{kindAppeal: "Appealed to " + m.Name, kindReused: "Appealed to " + m.Name + " again", kindPitfall: "Touched a pitfall, " + m.Name,
		kindPlain: "Argument with no motivation", kindRead: "Tried to read them", kindLie: "Caught in a lie", kindHand: "Set by hand"}[t.Kind]
	var b strings.Builder
	b.WriteString(what)
	b.WriteString(": interest ")
	b.WriteString(change(t.From.Interest, t.To.Interest))
	b.WriteString(", patience ")
	b.WriteString(change(t.From.Patience, t.To.Patience))
	b.WriteString(".")
	return b.String()
}

func change(from, to int) string {
	if from == to {
		return "stays " + strconv.Itoa(to)
	}
	return strconv.Itoa(from) + " to " + strconv.Itoa(to)
}
