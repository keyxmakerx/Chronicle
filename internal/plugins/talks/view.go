package talks

import (
	"context"
	"log/slog"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// PlayerView is everything a player, a Scribe or a Director previewing as a
// player is ever sent. It is a list of allowed things: how the NPC seems, how
// far the candle has burned and what the Director has made known. The meters,
// what moves the NPC and what an argument touched have no field here, so no
// code can send them by mistake.
type PlayerView struct {
	On   bool   `json:"on"`
	Name string `json:"name,omitempty"`
	// Short is the name as a sentence uses it.
	Short string `json:"short,omitempty"`
	// Link is the page, only for someone who can open it.
	Link    string `json:"link,omitempty"`
	Picture string `json:"picture,omitempty"`
	// Near is how close the NPC stands and Candle how much is left of it, both
	// 0 to 5.
	Near   int     `json:"near"`
	Candle int     `json:"candle"`
	Manner string  `json:"manner,omitempty"`
	Over   bool    `json:"over,omitempty"`
	Known  []Known `json:"known,omitempty"`
	// Heroes are the viewer's own.
	Heroes []OwnHero `json:"heroes,omitempty"`
	Ask    *AskView  `json:"ask,omitempty"`
	Paused bool      `json:"paused,omitempty"`
}

// Known is one thing the Director told the players.
type Known struct {
	Name    string `json:"name"`
	Offends bool   `json:"offends,omitempty"`
	Text    string `json:"text"`
}

// OwnHero is the viewer's hero and whether their hand is up.
type OwnHero struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Hand bool   `json:"hand"`
}

// AskView is the roll the viewer has been asked for.
type AskView struct {
	ID   string `json:"id"`
	Hero string `json:"hero"`
	// Reading is true when the hero tries to work the NPC out, which the
	// player chose, rather than argue.
	Reading    bool        `json:"reading,omitempty"`
	Stats      []HeroStat  `json:"stats"`
	Skills     []HeroSkill `json:"skills,omitempty"`
	SkillValue int         `json:"skillValue,omitempty"`
	Rows       []Row       `json:"rows"`
}

// Row is one row of a roll as a player reads it. The words are the same
// whatever was argued, so they never say that a motivation was touched.
type Row struct {
	Range string `json:"range"`
	Words string `json:"words"`
}

// RollView is what the player who rolled is told.
type RollView struct {
	Roll  Roll       `json:"roll"`
	Row   int        `json:"row"`
	Words string     `json:"words"`
	Talk  PlayerView `json:"talk"`
}

var rowWords = [3]string{"It goes badly", "It could go either way", "It goes well"}

// ranges are the totals of the three rows, in words.
func (r *Rules) ranges() [3]string {
	a, b := strconv.Itoa(r.Tiers[0]), strconv.Itoa(r.Tiers[1])
	return [3]string{a + " or lower", strconv.Itoa(r.Tiers[0]+1) + " to " + b, strconv.Itoa(r.Tiers[1]+1) + " or higher"}
}

// step scales a meter to the six steps a picture can show. Only an empty meter
// is 0 and only a full one is 5.
func (r *Rules) step(n int) int {
	span := r.Max - r.Min
	at := n - r.Min
	if at <= 0 {
		return 0
	}
	if at >= span {
		return 5
	}
	return min(max((at*5+span/2)/span, 1), 4)
}

var manners = [6]string{" has stopped listening.", " is about to send you away.", " is wary of you.", " is listening.", " wants to help.", " is with you."}
var tempers = [6]string{"", " One more word is all you get.", " Their patience is wearing thin.", " They have time for you.", " They have time for you.", " They are in no hurry."}

func manner(r *Rules, name string, sh Sheet) string {
	near := r.step(sh.Interest)
	switch {
	case near == 0:
		return name + manners[0]
	case sh.Over:
		return name + " is making a final offer."
	}
	return name + manners[near] + tempers[r.step(sh.Patience)]
}

// wordsFor is what the roll's own player is told. It says only what the
// picture then shows: whether the NPC came closer, and whether the candle
// burned.
func wordsFor(r *Rules, name string, t Turn) string {
	near := r.step(t.To.Interest) - r.step(t.From.Interest)
	burned := r.step(t.To.Patience) < r.step(t.From.Patience)
	switch {
	case t.Kind == kindRead && t.Tier == 3:
		return "You see through " + name + "."
	case t.Kind == kindRead && burned:
		return name + " noticed you trying to read them."
	case t.Kind == kindRead:
		return "You can’t tell what " + name + " wants."
	case near > 0 && burned:
		return name + " is moved, but it took some of their patience."
	case near > 0:
		return name + " is moved, and still has time for you."
	case near < 0:
		return "You lost ground with " + name + "."
	case burned:
		return name + " isn’t moved, and is getting tired of this."
	}
	return name + " isn’t moved."
}

// short is a name as people say it: the first name, or all of a name that
// starts with a title or an article.
func short(name string) string {
	first, rest, ok := strings.Cut(strings.TrimSpace(name), " ")
	if !ok || rest == "" {
		return first
	}
	switch strings.ToLower(strings.TrimSuffix(first, ".")) {
	case "the", "a", "an", "lord", "lady", "sir", "dame", "king", "queen", "prince", "princess", "duke", "duchess", "count", "countess",
		"baron", "baroness", "captain", "master", "mistress", "father", "mother", "brother", "sister", "old", "young", "dr", "mr", "mrs", "ms",
		"general", "high", "elder", "saint", "st", "emperor", "empress", "professor", "commander", "sergeant", "chief", "uncle", "aunt":
		return strings.TrimSpace(name)
	}
	if len([]rune(first)) < 3 {
		return strings.TrimSpace(name)
	}
	return strings.TrimRight(first, ",")
}

// Player is the talk as this member may see it. A campaign with no talk, no
// rules for one or an unreadable page is simply not in a talk.
func (s *Service) Player(ctx context.Context, campaignID string, v Viewer) (*PlayerView, error) {
	r, ok := s.d.Rules.Rules(ctx, campaignID)
	if !ok || r == nil {
		return &PlayerView{}, nil
	}
	l, err := s.live(ctx, campaignID, r)
	if err != nil {
		return nil, err
	}
	if l == nil {
		return &PlayerView{}, nil
	}
	sh, err := s.sheet(ctx, campaignID, l.EntityID, r)
	if err != nil {
		return nil, err
	}
	return s.playerView(ctx, campaignID, v, r, l, sh)
}

func (s *Service) playerView(ctx context.Context, campaignID string, v Viewer, r *Rules, l *Live, sh Sheet) (*PlayerView, error) {
	p, ok := s.shown(ctx, campaignID, l)
	if !ok {
		return &PlayerView{}, nil
	}
	name := short(p.Name)
	out := &PlayerView{On: true, Name: p.Name, Short: name, Near: r.step(sh.Interest), Candle: r.step(sh.Patience),
		Manner: manner(r, name, sh), Over: sh.Over, Paused: s.paused(ctx, campaignID)}
	if p.Picture != "" {
		out.Picture = pictureURL(campaignID, p.Picture)
	}
	if s.d.Pages.MayOpen(ctx, campaignID, p.ID, v) {
		out.Link = "/campaigns/" + campaignID + "/entities/" + p.ID
	}
	for _, slug := range sh.Found.Motivations {
		if m, ok := r.motivation(slug); ok {
			out.Known = append(out.Known, Known{Name: m.Name, Text: m.Cares})
		}
	}
	for _, slug := range sh.Found.Pitfalls {
		if m, ok := r.motivation(slug); ok {
			out.Known = append(out.Known, Known{Name: m.Name, Offends: true, Text: m.Offends})
		}
	}
	heroes, err := s.d.Heroes.List(ctx, campaignID)
	if err != nil {
		slog.Warn("talks: cannot read the heroes", slog.String("campaign_id", campaignID), slog.Any("error", err))
		heroes = nil
	}
	for _, h := range heroes {
		if v.UserID != "" && h.Owner == v.UserID {
			out.Heroes = append(out.Heroes, OwnHero{ID: h.ID, Name: h.Name, Hand: l.Hands[h.ID]})
		}
	}
	if a := sh.Talk.Ask; a != nil && v.UserID != "" && a.Owner == v.UserID && !sh.Over {
		av := &AskView{ID: a.ID, Hero: a.HeroName, Reading: a.Pick == pickRead, SkillValue: r.Skill}
		for i, rg := range r.ranges() {
			av.Rows = append(av.Rows, Row{Range: rg, Words: rowWords[i]})
		}
		stats, skills, err := s.d.Heroes.Sheet(ctx, campaignID, v.UserID, a.Hero)
		if err != nil {
			return nil, err
		}
		for _, want := range r.Stats {
			st := HeroStat{Key: want.Key, Label: want.Label}
			if i := slices.IndexFunc(stats, func(x HeroStat) bool { return x.Key == want.Key }); i >= 0 {
				st.Value = stats[i].Value
			}
			av.Stats = append(av.Stats, st)
		}
		if r.Skill != 0 {
			av.Skills = skills
		}
		out.Ask = av
	}
	return out, nil
}

// pictureURL names the picture through the talk, never by its own address.
func pictureURL(campaignID, picture string) string {
	return "/campaigns/" + campaignID + "/talk/picture" + pictureTag(picture)
}

// pictureTag gives a new picture a new address, from the media id's start.
func pictureTag(picture string) string {
	if len(picture) > 8 {
		picture = picture[:8]
	}
	return "?v=" + url.QueryEscape(picture)
}

// DirectorView is the whole talk, for the owner and co-DMs only.
type DirectorView struct {
	EntityID string `json:"entityId"`
	Name     string `json:"name"`
	Short    string `json:"short"`
	Picture  string `json:"picture,omitempty"`
	Link     string `json:"link"`
	// Live is true while this NPC is on players' screens; Elsewhere names
	// another NPC who is.
	Live      bool   `json:"live"`
	Elsewhere string `json:"elsewhere,omitempty"`
	// Hidden is true when players can't open the page.
	Hidden   bool          `json:"hidden,omitempty"`
	Rev      int           `json:"rev"`
	Interest int           `json:"interest"`
	Patience int           `json:"patience"`
	Min      int           `json:"min"`
	Max      int           `json:"max"`
	Near     int           `json:"near"`
	Candle   int           `json:"candle"`
	Manner   string        `json:"manner"`
	Over     bool          `json:"over"`
	Attitude Attitude      `json:"attitude"`
	Offer    Offer         `json:"offer"`
	Options  []Option      `json:"options"`
	Turns    []Turn        `json:"turns"`
	LieFits  bool          `json:"lieFits"`
	CanUndo  bool          `json:"canUndo"`
	Repeat   bool          `json:"repeat"`
	Speakers int           `json:"speakers"`
	Ask      *DirectorAsk  `json:"ask,omitempty"`
	Heroes   []TableHero   `json:"heroes"`
	Paused   bool          `json:"paused,omitempty"`
	Rules    DirectorRules `json:"rules"`
}

// Option is something a hero can bring up, with what it would do.
type Option struct {
	Pick string `json:"pick"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	Text string `json:"text"`
	Told bool   `json:"told,omitempty"`
	// Off is set while it can't be picked.
	Off bool `json:"off,omitempty"`
	// Rows are the three outcomes of a roll, or empty when there is no roll
	// and Effect simply happens.
	Rows   []Delta `json:"rows,omitempty"`
	Effect *Delta  `json:"effect,omitempty"`
	// Natural is what a roll of one of Rules.Natural does.
	Natural *Delta `json:"natural,omitempty"`
}

// DirectorAsk is the roll being waited for.
type DirectorAsk struct {
	Hero     string `json:"hero"`
	HeroName string `json:"heroName"`
	Pick     string `json:"pick"`
}

// TableHero is a hero who can speak.
type TableHero struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Hand bool   `json:"hand,omitempty"`
	// Asks is true when a player can be asked to roll for them.
	Asks bool `json:"asks,omitempty"`
}

// DirectorRules are the system's words and choices the screen draws.
type DirectorRules struct {
	Attitudes   []Attitude        `json:"attitudes"`
	Motivations []Motivation      `json:"motivations"`
	Language    []LanguageBonus   `json:"language"`
	Ranges      [3]string         `json:"ranges"`
	Natural     []int             `json:"natural"`
	Words       map[string]string `json:"words"`
	// Effects are the outcomes of each kind of argument: three rows for a
	// roll, one for a kind that needs none.
	Effects map[string][]Delta `json:"effects"`
}

func (r *Rules) effects() map[string][]Delta {
	return map[string][]Delta{kindAppeal: r.Appeal[:], kindPlain: r.Plain[:], kindRead: r.Read[:],
		kindReused: {r.Reused}, kindPitfall: {r.Pitfall}, kindLie: {r.Lie}}
}

// Director is the talk with this NPC as the Director runs it. Everyone else is
// told there is nothing here.
func (s *Service) Director(ctx context.Context, campaignID, entityID string, v Viewer) (*DirectorView, error) {
	r, p, err := s.directorPage(ctx, campaignID, entityID, v)
	if err != nil {
		return nil, err
	}
	sh, err := s.sheet(ctx, campaignID, entityID, r)
	if err != nil {
		return nil, err
	}
	l, err := s.live(ctx, campaignID, r)
	if err != nil {
		return nil, err
	}
	name := short(p.Name)
	out := &DirectorView{EntityID: p.ID, Name: p.Name, Short: name, Link: "/campaigns/" + campaignID + "/entities/" + p.ID, Hidden: !p.Players,
		Rev: sh.Talk.Rev, Interest: sh.Interest, Patience: sh.Patience, Min: r.Min, Max: r.Max, Near: r.step(sh.Interest), Candle: r.step(sh.Patience),
		Manner: manner(r, name, sh), Over: sh.Over, Attitude: r.attitude(sh.Attitude), Offer: r.Offers[sh.Interest], Turns: sh.Talk.Turns,
		CanUndo: len(sh.Talk.Undo) > 0, Repeat: sh.Talk.Plain && r.RepeatTier > 0, Speakers: sh.Speakers, Paused: s.paused(ctx, campaignID),
		Rules: DirectorRules{Attitudes: r.Attitudes, Motivations: r.Motivations, Language: r.Language, Ranges: r.ranges(), Natural: r.Natural, Words: r.Words, Effects: r.effects()}}
	if out.Turns == nil {
		out.Turns = []Turn{}
	}
	if n := len(sh.Talk.Turns); n > 0 {
		out.LieFits = sh.Talk.Turns[n-1].lieFits() && sh.Interest > r.Min
	}
	if p.Picture != "" {
		out.Picture = "/campaigns/" + campaignID + "/talk/npc/" + p.ID + "/picture" + pictureTag(p.Picture)
	}
	var hands map[string]bool
	switch {
	case l == nil:
	case l.EntityID == entityID:
		out.Live, hands = true, l.Hands
	default:
		if other, err := s.d.Pages.Page(ctx, campaignID, l.EntityID); err == nil {
			out.Elsewhere = other.Name
		}
	}
	for _, pick := range append(append(slices.Clone(sh.Motivations), sh.Pitfalls...), pickPlain, pickRead) {
		out.Options = append(out.Options, sh.option(r, pick))
	}
	if a := sh.Talk.Ask; a != nil {
		out.Ask = &DirectorAsk{Hero: a.Hero, HeroName: a.HeroName, Pick: a.Pick}
	}
	heroes, err := s.d.Heroes.List(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	out.Heroes = []TableHero{}
	for _, h := range heroes {
		out.Heroes = append(out.Heroes, TableHero{ID: h.ID, Name: h.Name, Hand: hands[h.ID], Asks: out.Live && h.Owner != "" && !h.Directs})
	}
	return out, nil
}

func (s *Sheet) option(r *Rules, pick string) Option {
	kind, _ := s.kindOf(pick)
	o := Option{Pick: pick, Kind: kind, Off: s.Over || kind == kindRead && s.Talk.Read}
	if m, ok := r.motivation(pick); ok {
		o.Name, o.Text = m.Name, m.Cares
		o.Told = slices.Contains(s.Found.Motivations, pick) || slices.Contains(s.Found.Pitfalls, pick)
		if kind == kindPitfall {
			o.Text = m.Offends
		}
	}
	if !needsRoll(kind) {
		d := r.effect(kind, 0, false)
		o.Effect = &d
		return o
	}
	for t := 1; t <= 3; t++ {
		o.Rows = append(o.Rows, r.effect(kind, t, false))
	}
	if kind == kindPlain && len(r.Natural) > 0 {
		// A natural roll high enough for the rule is always the top row here:
		// it is the best the dice can do.
		d := r.effect(kind, 3, true)
		o.Natural = &d
	}
	return o
}
