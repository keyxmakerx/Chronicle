package encounters

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A run is a fight the DM team is playing out on the DM Screen's Fight tab,
// for a table that isn't using Foundry: the turn order, each creature's hit
// points and conditions. There is one per campaign. It copies the encounter's
// heroes and creature rows when it starts, so changing or deleting the
// encounter later doesn't touch a fight in progress.

// Kinds of line in a run.
const (
	LineHero     = "hero"
	LineCreature = "creature"
)

// Run limits. They bound the stored document; the widget keeps to them too.
const (
	MaxRunLines      = 60
	MaxRunConds      = 12
	MaxCondChars     = 40
	MaxLineNameChars = 80
	MaxRound         = 9999
	MinInit, MaxInit = -99, 999
	MaxHitPoints     = 99999
	// MaxPool bounds a fight pool (Malice, hero tokens).
	MaxPool = 9999
	// MaxPoolLabelChars bounds a pool's label.
	MaxPoolLabelChars = 40
	// MaxRunBodyBytes is well above the largest legal run.
	MaxRunBodyBytes = 128 << 10
)

// Run is the fight as stored and as the Fight tab edits it.
type Run struct {
	EncounterID string `json:"encounterId"`
	// Name is the encounter's name when the fight started.
	Name  string `json:"name"`
	Round int    `json:"round"`
	// Turn is the id of the line whose turn it is; empty before the first
	// turn, while the DM types initiative.
	Turn  string    `json:"turn"`
	Lines []RunLine `json:"lines"`
	// HiddenMarked says the lines' Hidden marks were set when the fight was
	// laid out. Without it nothing says which creatures players may not know
	// of, so they are shown none. Kept from the stored run.
	HiddenMarked bool `json:"hiddenMarked,omitempty"`
	// StartedAt is when the fight was started, for the fight log. It is kept
	// from the stored run on every save and is nil on a fight begun before
	// it was kept.
	StartedAt *time.Time `json:"startedAt,omitempty"`
	// PlayedAt is when the fight was last changed. The gap to the next fight
	// is measured from it, so a fight left open overnight and ended the next
	// evening still counts as last night's.
	PlayedAt *time.Time `json:"playedAt,omitempty"`
	// Kind is "scene" for a scene, empty for a fight. A scene has no lines;
	// its Shows are copied from the encounter when it starts.
	Kind  string    `json:"kind,omitempty"`
	Shows []RunShow `json:"shows,omitempty"`

	// Turns is "sides" when the game's sides take turns (FightRules.Sides):
	// there is no initiative, each line is marked Acted, and First is the
	// side that goes first every round while Side is whose pick it is now.
	// Empty Side is before the first round, while the DM says who goes
	// first. Turns and the labels are copied from the rules at the start,
	// and kept from the stored run on every save.
	Turns string `json:"turns,omitempty"`
	First string `json:"first,omitempty"`
	Side  string `json:"side,omitempty"`
	// Last is the line that took the latest turn of the round, so a creature
	// with two turns is never offered them back to back.
	Last string `json:"last,omitempty"`
	// Director and Party are the two sides' pools (Malice, hero tokens);
	// nil when the game has none.
	Director      *int   `json:"director,omitempty"`
	DirectorLabel string `json:"directorLabel,omitempty"`
	DirectorGrows bool   `json:"directorGrows,omitempty"`
	// DirectorMax is the most the Director's pool holds, 0 for no limit, and
	// DirectorLasts says the next fight opens with what this one left.
	DirectorMax   int    `json:"directorMax,omitempty"`
	DirectorLasts bool   `json:"directorLasts,omitempty"`
	Party         *int   `json:"party,omitempty"`
	PartyLabel    string `json:"partyLabel,omitempty"`
	// PartyLeft is what the pool stood at before a new session's first fight
	// filled it, so the DM can put that number back. It is nil when nothing
	// was filled, and once the DM has changed the pool or moved on a round.
	PartyLeft *int `json:"partyLeft,omitempty"`
	// AwardLabel names the control that adds a win to each hero once the
	// fight is over; empty when the game has none.
	AwardLabel string `json:"awardLabel,omitempty"`
}

// Turn modes and sides.
const (
	TurnsSides  = "sides"
	SideHeroes  = "heroes"
	SideEnemies = "enemies"
)

// RunShow is one row of a running scene and when it was last shown.
type RunShow struct {
	Show
	ShownAt *time.Time `json:"shownAt"`
}

// ShownItem is one thing shown to players, as the shown log keeps it and as
// a player's Table receives it. Scene is the scene's name; To is empty for
// everyone.
type ShownItem struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	Label    string    `json:"label"`
	Text     string    `json:"text,omitempty"`
	EntityID string    `json:"entityId,omitempty"`
	To       string    `json:"to,omitempty"`
	Scene    string    `json:"scene"`
	ShownAt  time.Time `json:"shownAt"`
}

// ShowPublisher sends a shown item to the players' live connections:
// everyone, or only item.To (and the DM team). It is implemented in
// internal/app over the WebSocket hub.
type ShowPublisher interface {
	Shown(campaignID string, item ShownItem)
}

// RunLine is one hero, or one creature row with a box of hit points for
// each copy.
type RunLine struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	// EntityID is the line's page, kept from the encounter. The service
	// never takes one from a save, so a run can't be made to point at a page
	// the encounter didn't name.
	EntityID string `json:"entityId"`
	Group    string `json:"group"`
	// Init is the initiative the DM typed; nil until then.
	Init *int `json:"init"`
	// Max is the line's full hit points; nil until the DM types it.
	Max *int `json:"max"`
	// HP holds each copy's current hit points; nil means full.
	HP []*int `json:"hp"`
	// Conds are the line's conditions, by name.
	Conds []string `json:"conds"`
	// Waiting is a creature that starts "later": listed, but out of the
	// turn order until the DM brings it in.
	Waiting bool `json:"waiting"`
	// Hidden is a creature that starts hidden from the players; it stays out
	// of what they are sent. Kept from the stored run.
	Hidden bool `json:"hidden,omitempty"`
	// Acted marks a line that has taken its turn this round, in a fight
	// whose sides take turns.
	Acted bool `json:"acted,omitempty"`
	// Twice is a creature with two turns a round, kept from the stored run,
	// and Took how many it has taken; Acted then means both.
	Twice bool `json:"twice,omitempty"`
	Took  int  `json:"took,omitempty"`
	// Squad is a creature row whose copies share one Stamina box (Draw
	// Steel's minions): Pool is that box, nil while full, and its full
	// number is Max times the copies. HP is kept, one entry a copy, so the
	// count stays what it was. Squad is kept from the stored run.
	Squad bool `json:"squad,omitempty"`
	Pool  *int `json:"pool,omitempty"`
	// VillainMax is how many villain actions the creature has; Villain how
	// many are used. VillainMax is kept from the stored run.
	Villain    int `json:"villain,omitempty"`
	VillainMax int `json:"villainMax,omitempty"`
}

// RunView is what the Fight tab receives. Run is nil when no fight is on;
// Ready lists the encounters the DM can start; Planned lists every other
// one, newest change first, up to the search cap, and PlannedTotal counts
// them all so the card can say how many more there are.
type RunView struct {
	Run          *Run        `json:"run"`
	Version      int         `json:"version"`
	Ready        []Summary   `json:"ready"`
	Planned      []Summary   `json:"planned"`
	PlannedTotal int         `json:"plannedTotal"`
	StatBlocks   []StatBlock `json:"statBlocks"`
	// Leaves says, by page, what a creature will leave when the fight ends
	// ("Has a drop list"), as the fight listener tells it; empty without one.
	Leaves map[string]string `json:"leaves,omitempty"`
	// Players names who a scene row goes to; set only while a scene runs.
	Players []Player `json:"players,omitempty"`
	// HeroView is how a practice draws a hero's line; set only for a
	// practice whose game system has one.
	HeroView *StatBlock `json:"heroView,omitempty"`
	// Practice marks a practice's view, so the Fight tab never mistakes it
	// for the real fight.
	Practice bool `json:"practice,omitempty"`
	// Conditions are the game system's condition names, sent with a
	// practice for a mount that has no list of its own.
	Conditions []string `json:"conditions,omitempty"`
}

// EndedFight is a fight as it stood when the DM ended it.
type EndedFight struct {
	Name string
	// EncounterID is the planned encounter the fight ran, so a listener can
	// tell this fight from the same one ended again in Foundry.
	EncounterID string
	// Key names this report of the fight and no other. Also names the other
	// program's reports of the same one: a table can run its fight in the
	// Fight tab and in Foundry at once, and both say it is over.
	Key       string
	Also      []string
	Creatures []EndedCreature
}

// EndedCreature is one creature row of an ended fight: its page ("" for a
// row with none), how many copies it had and how many were at 0 hit points
// or less, read as the Fight tab draws a box down (an untouched copy is at
// its full hit points). A creature still waiting to come in was never down.
type EndedCreature struct {
	EntityID string
	Name     string
	Copies   int
	Down     int
}

// OverListener hears that a fight is over, whether it was run on the Fight tab
// or reported by Foundry, each fight once. It is called while a request is
// being answered, so it does its work elsewhere.
type OverListener interface {
	FightOver(campaignID string, f EndedFight)
}

// EndReport is what the Fight tab shows once a fight is over: a line per
// creature from the fight listener, and where to go to see what was left.
type EndReport struct {
	Name     string   `json:"name"`
	Lines    []string `json:"lines"`
	Link     string   `json:"link,omitempty"`
	LinkText string   `json:"linkText,omitempty"`
	Note     string   `json:"note,omitempty"`
}

// FightListener hears about fights for another app: what each creature's
// page will leave, and a fight that ended. It is implemented in
// internal/app, so encounters never imports the app that listens.
type FightListener interface {
	// Leaves gives a short note per page, nil when there is nothing to
	// say. A note beginning "No " says the page leaves nothing, and the tab
	// draws it plain rather than marked.
	Leaves(ctx context.Context, campaignID string, v Viewer, pageIDs []string) (map[string]string, error)
	FightEnded(ctx context.Context, campaignID string, v Viewer, f EndedFight) (*EndReport, error)
}

// StartListener hears that a fight has started and which hero pages are in it.
// It is told after the fight is stored, off the request, and its failure never
// fails the start. It is implemented in internal/app (the card decks deal a
// hand to each hero), so encounters never imports the plugin that listens.
type StartListener interface {
	// RunStarted is told once per started fight. v is the Director who pressed
	// Start; encounterID names the encounter the fight was laid out from (a
	// campaign has one fight at a time, so the fight has no id of its own).
	RunStarted(ctx context.Context, campaignID, encounterID string, v Viewer, heroPageIDs []string)
}

// endedFight reads which creatures were down when the fight ended.
func endedFight(run *Run) EndedFight {
	f := EndedFight{Name: run.Name, EncounterID: run.EncounterID, Creatures: []EndedCreature{}}
	for _, l := range run.Lines {
		if l.Kind != LineCreature {
			continue
		}
		f.Creatures = append(f.Creatures, EndedCreature{EntityID: l.EntityID, Name: l.Name, Copies: len(l.HP), Down: downCopies(l)})
	}
	return f
}

// downCopies is how many of a line's copies were at 0 hit points or less when
// the fight ended, read as the Fight tab draws a box down: an untouched copy
// is at its full hit points, and a line still waiting to come in was never down.
func downCopies(l RunLine) int {
	if l.Waiting {
		return 0
	}
	if l.Squad {
		return squadDown(l)
	}
	down := 0
	for _, hp := range l.HP {
		if hp == nil {
			hp = l.Max
		}
		if hp != nil && *hp <= 0 {
			down++
		}
	}
	return down
}

// lineDown is whether every copy of a line was down, for the fight log.
func lineDown(l RunLine) bool {
	return len(l.HP) > 0 && downCopies(l) == len(l.HP)
}

// squadDown is how many of a squad's copies its shared box has taken down:
// every full copy's worth of Stamina lost is one minion gone. Without a full
// number only an empty box says anything, and then they all are.
func squadDown(l RunLine) int {
	n := len(l.HP)
	if l.Pool == nil {
		return 0
	}
	if l.Max == nil || *l.Max <= 0 {
		if *l.Pool <= 0 {
			return n
		}
		return 0
	}
	if *l.Pool <= 0 {
		return n
	}
	left := (*l.Pool + *l.Max - 1) / *l.Max
	return max(0, n-left)
}

// RunSave is a save body: the whole run and the version it was read at.
type RunSave struct {
	Version int  `json:"version"`
	Run     *Run `json:"run"`
}

// RunStart is a start body.
type RunStart struct {
	EncounterID string `json:"encounterId"`
}

func inRange(field string, p *int, lo, hi int) error {
	if p != nil && (*p < lo || *p > hi) {
		return errInvalid(fmt.Sprintf("%s must be between %d and %d", field, lo, hi))
	}
	return nil
}

// validateRun checks a run's shape and returns it cleaned. Whether a line's
// page may be named is the service's check, since it compares with the
// stored run.
func validateRun(in *Run) (*Run, error) {
	if in == nil {
		return nil, errInvalid("a fight is required")
	}
	out := *in
	var err error
	if out.EncounterID != "" && !validToken(out.EncounterID) {
		return nil, errInvalid("the encounter id is not valid")
	}
	if out.Name, err = cleanLine("name", out.Name, MaxNameChars); err != nil {
		return nil, err
	}
	if out.Round < 1 || out.Round > MaxRound {
		return nil, errInvalid(fmt.Sprintf("the round must be between 1 and %d", MaxRound))
	}
	if len(out.Lines) > MaxRunLines {
		return nil, errInvalid(fmt.Sprintf("a fight holds at most %d lines", MaxRunLines))
	}
	ids := map[string]bool{}
	out.Lines = make([]RunLine, 0, len(in.Lines))
	for _, l := range in.Lines {
		c, err := validateLine(l)
		if err != nil {
			return nil, err
		}
		if ids[c.ID] {
			return nil, errInvalid("two lines share an id")
		}
		ids[c.ID] = true
		out.Lines = append(out.Lines, c)
	}
	if out.Turn != "" && !ids[out.Turn] {
		return nil, errInvalid("the turn names a line that isn't in the fight")
	}
	if out.Last != "" && !ids[out.Last] {
		return nil, errInvalid("the last turn names a line that isn't in the fight")
	}
	for _, sd := range []string{out.First, out.Side} {
		if sd != "" && sd != SideHeroes && sd != SideEnemies {
			return nil, errInvalid("a side must be the heroes or the enemies")
		}
	}
	if err := inRange("the director's pool", out.Director, 0, MaxPool); err != nil {
		return nil, err
	}
	if err := inRange("the party's pool", out.Party, 0, MaxPool); err != nil {
		return nil, err
	}
	return &out, nil
}

func validateLine(l RunLine) (RunLine, error) {
	var err error
	if !validToken(l.ID) {
		return RunLine{}, errInvalid("a line id is not valid")
	}
	if l.Kind != LineHero && l.Kind != LineCreature {
		return RunLine{}, errInvalid("a line must be a hero or a creature")
	}
	if l.Name, err = cleanLine("a name", l.Name, MaxLineNameChars); err != nil {
		return RunLine{}, err
	}
	if l.Name == "" {
		return RunLine{}, errInvalid("every line needs a name")
	}
	l.Group = strings.ToUpper(strings.TrimSpace(l.Group))
	if l.Group != "" && !groups[l.Group] {
		return RunLine{}, errInvalid("a group must be A to H")
	}
	if err := inRange("initiative", l.Init, MinInit, MaxInit); err != nil {
		return RunLine{}, err
	}
	if err := inRange("hit points", l.Max, 0, MaxHitPoints); err != nil {
		return RunLine{}, err
	}
	if len(l.HP) < 1 || len(l.HP) > MaxCreatureCount {
		return RunLine{}, errInvalid(fmt.Sprintf("a line has 1 to %d hit point boxes", MaxCreatureCount))
	}
	if l.Kind == LineHero && len(l.HP) != 1 {
		return RunLine{}, errInvalid("a hero has one hit point box")
	}
	for _, hp := range l.HP {
		if err := inRange("hit points", hp, -MaxHitPoints, MaxHitPoints); err != nil {
			return RunLine{}, err
		}
	}
	if len(l.Conds) > MaxRunConds {
		return RunLine{}, errInvalid(fmt.Sprintf("a line holds at most %d conditions", MaxRunConds))
	}
	conds := make([]string, 0, len(l.Conds))
	for _, c := range l.Conds {
		c, err := cleanLine("a condition", c, MaxCondChars)
		if err != nil {
			return RunLine{}, err
		}
		if c != "" && !slices.Contains(conds, c) {
			conds = append(conds, c)
		}
	}
	l.Conds = conds
	if err := inRange("the squad's Stamina", l.Pool, -MaxHitPoints, MaxHitPoints*MaxCreatureCount); err != nil {
		return RunLine{}, err
	}
	if l.Villain < 0 || l.Villain > MaxVillainActions {
		return RunLine{}, errInvalid(fmt.Sprintf("villain actions used must be between 0 and %d", MaxVillainActions))
	}
	return l, nil
}

// MaxVillainActions bounds a creature's villain actions.
const MaxVillainActions = 9

// playedRows is the creature rows the fight plays: the version the recorded
// results pick, or the base rows when none does.
func playedRows(e *Encounter) []Creature {
	if e.Picked == nil || e.Picked.Version == "" {
		return e.Creatures
	}
	var v *Version
	for i := range e.Versions {
		if e.Versions[i].ID == e.Picked.Version {
			v = &e.Versions[i]
		}
	}
	if v == nil {
		return e.Creatures
	}
	counts := map[string]int{}
	for _, c := range v.Counts {
		counts[c.Row] = c.Count
	}
	var out []Creature
	for _, c := range e.Creatures {
		if slices.Contains(v.Remove, c.ID) {
			continue
		}
		if n, ok := counts[c.ID]; ok {
			c.Count = n
		}
		out = append(out, c)
	}
	return append(out, v.Add...)
}

// newRun lays out a fight from an encounter: its heroes, then its creature
// rows, each with a full hit point box per copy. "Later" rows wait.
// applyRules then lays it out the game's way.
func newRun(e *Encounter) *Run {
	r := &Run{EncounterID: e.ID, Name: e.Name, Round: 1, Lines: []RunLine{}, HiddenMarked: true}
	if e.Kind == KindScene {
		r.Kind = KindScene
		r.Shows = make([]RunShow, 0, len(e.Shows))
		for _, sh := range e.Shows {
			r.Shows = append(r.Shows, RunShow{Show: sh})
		}
		return r
	}
	for _, h := range e.Heroes {
		r.Lines = append(r.Lines, RunLine{
			ID: "h-" + h.ID, Kind: LineHero, Name: h.Name, EntityID: h.ID,
			HP: []*int{nil}, Conds: []string{},
		})
	}
	for _, c := range playedRows(e) {
		n := min(max(c.Count, 1), MaxCreatureCount)
		r.Lines = append(r.Lines, RunLine{
			ID: c.ID, Kind: LineCreature, Name: c.Name, EntityID: c.EntityID, Group: c.Group,
			HP: make([]*int, n), Conds: []string{}, Waiting: c.Start == StartLater, Hidden: c.Start == StartHidden,
		})
	}
	if len(r.Lines) > MaxRunLines {
		r.Lines = r.Lines[:MaxRunLines]
	}
	return r
}

// fightFieldKeys is the page fields applyRules reads: the heroes' for the
// pools, the creatures' for Stamina and organization.
func fightFieldKeys(r *FightRules) (heroes, creatures []string) {
	for _, p := range []*FightPool{r.Director, r.Party} {
		if p != nil && p.AverageOf != "" && !slices.Contains(heroes, p.AverageOf) {
			heroes = append(heroes, p.AverageOf)
		}
	}
	for _, k := range []string{r.Stamina, r.Organization} {
		if k != "" {
			creatures = append(creatures, k)
		}
	}
	return heroes, creatures
}

// applyRules lays a new fight out the way the game runs it: sides that take
// turns, the two pools at their start (the first round's growth included,
// since the fight opens on round 1), each creature's full Stamina from its
// page, squads sharing one box, and villain actions to mark. fields is the
// pages' fields by id (PageDirectory.Fields); a value that isn't a whole
// number is left for the DM, never guessed.
func applyRules(run *Run, r *FightRules, fields map[string]map[string]string) {
	if r == nil || run.Kind == KindScene {
		return
	}
	run.AwardLabel = clipLabel(r.Award)
	if r.Sides {
		run.Turns = TurnsSides
	}
	heroes := 0
	for _, l := range run.Lines {
		if l.Kind == LineHero {
			heroes++
		}
	}
	pool := func(p *FightPool) *int {
		n := 0
		switch {
		case p.StartHeroes:
			n = heroes
		case p.AverageOf != "":
			n = averageOf(run, fields, p.AverageOf)
		}
		if p.GrowHeroesPlusRound {
			n += heroes + run.Round
		}
		n = min(max(n, 0), p.limit())
		return &n
	}
	if p := r.Director; p != nil {
		run.Director, run.DirectorLabel, run.DirectorGrows = pool(p), clipLabel(p.Label), p.GrowHeroesPlusRound
		run.DirectorMax, run.DirectorLasts = p.Max, p.Lasts
	}
	if p := r.Party; p != nil {
		run.Party, run.PartyLabel = pool(p), clipLabel(p.Label)
	}
	for i, l := range run.Lines {
		if l.Kind != LineCreature || l.EntityID == "" {
			continue
		}
		f := fields[l.EntityID]
		if n, ok := wholeNumber(f[r.Stamina]); ok && n >= 0 && n <= MaxHitPoints {
			run.Lines[i].Max = &n
		}
		org := strings.ToLower(strings.TrimSpace(f[r.Organization]))
		if org == "" {
			continue
		}
		if slices.Contains(r.Squads, org) && len(l.HP) > 1 {
			run.Lines[i].Squad = true
		}
		if slices.Contains(r.Villains, org) {
			run.Lines[i].VillainMax = min(max(r.VillainActions, 0), MaxVillainActions)
		}
		if r.Sides && slices.Contains(r.TwoTurns, org) {
			run.Lines[i].Twice = true
		}
	}
}

// partyBreak is how long after a fight was last played the next one counts as
// a new session.
const partyBreak = 12 * time.Hour

// carryParty opens the heroes' pool where the last fight left it, since hero
// tokens last a whole session. After partyBreak it stays filled, as applyRules
// laid it out, and the number left over is kept beside it for the DM to put
// back. A pool of another name, or that doesn't start at the number of heroes,
// is left as laid out.
func carryParty(run *Run, r *FightRules, last PartyLeft, now time.Time) {
	if run.Party == nil || r == nil || r.Party == nil || !r.Party.StartHeroes || last.Label != run.PartyLabel {
		return
	}
	left := min(max(last.Amount, 0), MaxPool)
	if now.Sub(last.PlayedAt) < partyBreak {
		run.Party = &left
		return
	}
	run.PartyLeft = &left
}

// carryDirector opens a lasting Director's pool where the campaign left it. A
// pool of another name is another game's, so it starts afresh.
func carryDirector(run *Run, r *FightRules, last DirectorLeft) {
	if run.Director == nil || r == nil || r.Director == nil || !r.Director.Lasts || last.Label != run.DirectorLabel {
		return
	}
	left := min(max(last.Amount, 0), r.Director.limit())
	run.Director = &left
}

// averageOf is the heroes' average of a field, rounded down, over every
// hero in the fight: a hero whose field is unset, unreadable or who has no
// page counts as 0, since a fresh sheet stores no Victories at all.
func averageOf(run *Run, fields map[string]map[string]string, key string) int {
	sum, n := 0, 0
	for _, l := range run.Lines {
		if l.Kind != LineHero {
			continue
		}
		n++
		if v, ok := wholeNumber(fields[l.EntityID][key]); ok && v > 0 {
			sum += v
		}
	}
	if n == 0 {
		return 0
	}
	return sum / n
}

func wholeNumber(s string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	return n, err == nil
}

func clipLabel(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > MaxPoolLabelChars {
		s = string(r[:MaxPoolLabelChars])
	}
	return s
}

// keepRules puts back what the game's rules decided when the fight started,
// whatever a save says: how turns go, the pools' labels and whether they
// exist, which lines are squads or take two turns, and how many villain
// actions each has. A
// pool the fight never had stays absent, and a used count stays under the
// line's villain actions.
func keepRules(run, stored *Run) {
	run.Turns, run.DirectorLabel, run.PartyLabel, run.DirectorGrows = stored.Turns, stored.DirectorLabel, stored.PartyLabel, stored.DirectorGrows
	run.AwardLabel = stored.AwardLabel
	run.HiddenMarked = stored.HiddenMarked
	run.DirectorMax, run.DirectorLasts = stored.DirectorMax, stored.DirectorLasts
	if stored.Director == nil {
		run.Director = nil
	} else if run.Director == nil {
		run.Director = stored.Director
	} else if run.DirectorMax > 0 && *run.Director > run.DirectorMax {
		full := run.DirectorMax
		run.Director = &full
	}
	if stored.Party == nil {
		run.Party = nil
	} else if run.Party == nil {
		run.Party = stored.Party
	}
	// A save may drop the number left over, never bring one or change it.
	if run.PartyLeft != nil {
		run.PartyLeft = stored.PartyLeft
	}
	if run.Turns != TurnsSides {
		run.First, run.Side, run.Last = "", "", ""
	}
	type kept struct {
		squad  bool
		vmax   int
		twice  bool
		hidden bool
	}
	byID := make(map[string]kept, len(stored.Lines))
	for _, l := range stored.Lines {
		byID[l.ID] = kept{l.Squad, l.VillainMax, l.Twice, l.Hidden}
	}
	for i := range run.Lines {
		k := byID[run.Lines[i].ID]
		l := &run.Lines[i]
		l.Squad, l.VillainMax, l.Twice, l.Hidden = k.squad, k.vmax, k.twice, k.hidden
		if !l.Squad {
			l.Pool = nil
		}
		l.Villain = min(l.Villain, l.VillainMax)
		if run.Turns != TurnsSides {
			l.Acted = false
		}
		if !l.Twice {
			l.Took = 0
			continue
		}
		// A page opened before two turns were kept says only that it acted.
		if l.Acted && l.Took == 0 {
			l.Took = 2
		}
		l.Took = min(max(l.Took, 0), 2)
		l.Acted = l.Took == 2
	}
}
