package dmscreen

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// The player's side of a level-up: a story of cards told from the class
// table's row for the level the Director offered, the choices it asks, and
// what Finish writes. Everything here is checked in the service, never the
// handler, because only the hero's own player may read or answer it.

// LevelUpPicks is what a player chose: answers keyed by the table's ask id,
// and the names of the extras taken.
type LevelUpPicks struct {
	Asks   map[string][]string `json:"asks"`
	Extras []string            `json:"extras"`
}

// LevelUpRecord is a level-up row with what the player flow needs from its
// night. Picks is nil until the player has answered.
type LevelUpRecord struct {
	LevelUpItem
	CampaignID string
	NightID    string
	Extras     []LevelUpExtra
	CheckPicks bool
	Picks      *LevelUpPicks
	ReviewNote string
	LaterAt    *time.Time
}

// LevelUpHero is the sheet a level-up writes to.
type LevelUpHero struct {
	ID          string
	Name        string
	OwnerUserID string
	Fields      map[string]any
}

// LevelUpSheet reads and writes the hero's page through the entities
// service, so this plugin never reaches that plugin's tables. Apply writes
// one partial patch: the page must still be claimed by ownerID, and the
// change is recorded as actorID's, which is the player on their own finish
// and the Director when they allow a checked one.
type LevelUpSheet interface {
	Hero(ctx context.Context, campaignID, entityID string) (*LevelUpHero, error)
	Apply(ctx context.Context, campaignID, entityID, ownerID, actorID string, patch map[string]any) error
}

// LevelGive is something a level gives. Kind is feature, ability or increase.
type LevelGive struct {
	ID          string
	Kind        string
	Name        string
	Description string
	Stat        string
	// Label is what the sheet calls Stat; empty makes one from its key.
	Label  string
	Amount int
	// Quiet marks an increase that only follows another, kept off the story.
	Quiet   bool
	Ability map[string]any
	// Printed marks an ability from the system's own book, which the sheet
	// keeps by name alone, as the hero creator does.
	Printed bool
	// Level, when set, is written on a feature so the sheet shows when it
	// was gained.
	Level int
}

// LevelOption is one choice of a feature or ability ask. A skill, language or
// perk ask may carry them too, for the words' text and groups.
type LevelOption struct {
	Name        string
	Description string
	Ability     map[string]any
	// Printed is LevelGive.Printed for this option's ability.
	Printed bool
	// Group is the heading the option is listed under, if any.
	Group string
	// Gives is what a feature option brings with it.
	Gives []LevelGive
}

// LevelAsk is a choice a level asks. Skill, language and perk asks choose
// from words (From); feature and ability asks from Options. A raise ask
// chooses which numbers go up by Amount: From holds their labels and Stats
// the sheet field behind each, and no number goes past Max when it is set. A
// pick ask chooses one of Options as the text of the sheet field Field.
type LevelAsk struct {
	ID   string
	Kind string
	// Verb is the choice's own words, over the ones its kind has.
	Verb    string
	Count   int
	Amount  int
	Max     int
	Field   string
	From    []string
	Stats   []string
	Options []LevelOption
	// Distinct marks a choice whose picks may not repeat another Distinct
	// choice's of its kind: a hero gains nothing from the same perk twice.
	Distinct bool
}

// LevelRow is one level of a class table.
type LevelRow struct {
	Level int
	Gives []LevelGive
	Asks  []LevelAsk
	// Follows move other numbers after the raises a player chose.
	Follows []LevelFollow
	// Sums are kept in step with the sheet as the level leaves it.
	Sums []LevelSum
}

// LevelSum is a total the sheet's Fields start with, worked out from its
// other fields; false when it can't be known.
type LevelSum struct {
	Fields []string
	Total  func(fields map[string]any) (int, bool)
}

// LevelFollow keeps Field in step with Of: Moves is what Field, now at cur,
// gains when Of goes from was to total.
type LevelFollow struct {
	Field, Of string
	Moves     func(was, total, cur int) int
}

// SkillCatalog names the campaign system's skill ids. The sheet keeps skills
// as those ids, so a word the table writes ("Pick Lock") is matched to one.
// A nil catalog, or one that returns none, leaves words as typed.
type SkillCatalog interface {
	SkillIDs(ctx context.Context, campaignID string) []string
}

// PerkCatalog finds one of the campaign system's own perks by name, however
// the table's word is cased or spaced, and gives the system's spelling and
// its text. A nil catalog, or a word the system does not have, leaves the
// perk as the name typed.
type PerkCatalog interface {
	Perk(ctx context.Context, campaignID, word string) (name, description string, ok bool)
}

// LevelTable finds the class table's row for a level, as the player is
// allowed to see the class (Director-only entries stay hidden). It returns
// nil, nil when the hero has no class entry with a table or no row for that
// level; the story then tells only the level and the extras.
type LevelTable interface {
	Row(ctx context.Context, campaignID string, hero LevelUpHero, userID string, level int) (*LevelRow, error)
}

// HoldResult is what asking for the hold came to. Granted and Renewed are both
// ours, but only a Granted hold is the asker's to give back: a Renewed one was
// already standing for someone's earlier request.
type HoldResult int

const (
	HoldDenied HoldResult = iota
	HoldGranted
	HoldRenewed
)

// LevelUpHold keeps a hero's level-up in one window at a time: the web story
// and the Foundry module each take it before they edit. Hold returns
// HoldDenied when another window has it, and heldSide names the side that does
// ("foundry") or is empty when that is not known; asking again while holding
// it renews it.
type LevelUpHold interface {
	Hold(ctx context.Context, campaignID, entityID, userID string) (heldSide string, got HoldResult, err error)
	Release(ctx context.Context, campaignID, entityID, userID string) error
}

// Story card kinds, in the order they are told.
const (
	CardRecap   = "recap"
	CardNumbers = "numbers"
	CardAsk     = "ask"
	CardGives   = "gives"
	CardExtras  = "extras"
	CardFinish  = "finish"
)

// StoryNumber is one stat an increase raises. Before and After are empty
// when the sheet holds no number for the stat: Chronicle never invents one.
type StoryNumber struct {
	Label  string
	Amount int
	Before string
	After  string
}

// StoryLine is a labelled line of an ability.
type StoryLine struct {
	Label string
	Text  string
}

// StoryOption is something to pick or read: a skill word, a feature or an
// ability with its lines.
type StoryOption struct {
	Name        string
	Description string
	Lines       []StoryLine
	Group       string
	// Chosen pre-selects an option the player picked before the Director
	// asked for a change.
	Chosen bool
}

// StoryAsk is one choice of the table. Of and Total number it among the
// level's asks.
type StoryAsk struct {
	ID      string
	Verb    string
	Count   int
	Of      int
	Total   int
	Options []StoryOption
	// Distinct is the kind whose other choices may not repeat this one's
	// picks, or empty.
	Distinct string
}

// Long says there are enough options that Next must stay in view.
func (a *StoryAsk) Long() bool { return len(a.Options) > longAsk }

const longAsk = 6

// StoryCard is one card of the story; only the part its Kind names is set.
type StoryCard struct {
	Kind    string
	Numbers []StoryNumber
	Ask     *StoryAsk
	Gives   []StoryOption
	Extras  []StoryOption
}

// LevelUpStory is the whole story for one hero's level-up.
type LevelUpStory struct {
	ID         string
	HeroID     string
	HeroName   string
	From, To   int
	CheckPicks bool
	// Note is the Director's reason for asking for a change, empty on a
	// first telling.
	Note  string
	Cards []StoryCard
}

// LevelUpOpened says whether the story may be edited here: Held is true when
// another window has the level-up, and HeldSide names its side when known.
type LevelUpOpened struct {
	Held     bool
	HeldSide string
}

// heldMessage says where the level-up is open. It names Foundry only when the
// hold says so, and never guesses a side it was not told.
func heldMessage(side string) string {
	if side == "foundry" {
		return "This level-up is open in Foundry right now."
	}
	return "This level-up is open somewhere else right now."
}

// LevelUpPicksInput is the body of a pick.
type LevelUpPicksInput struct {
	Asks   map[string][]string `json:"asks"`
	Extras []string            `json:"extras"`
}

// LevelUpResult is what a pick did: done (the sheet is written) or waiting
// (the picks are with the Director).
type LevelUpResult struct {
	Status string `json:"status"`
}

// LevelUpCardView is the away card on the hero's page.
type LevelUpCardView struct {
	ID      string
	To      int
	Waiting bool
	// Changed is true when the Director sent the picks back; Note is why.
	Changed bool
	Note    string
}

var askVerbs = map[string]string{
	"skill": "Learn a skill", "language": "Learn a language", "perk": "Take a perk",
	"feature": "Choose a feature", "ability": "Learn an ability", "raise": "Raise a score",
}

// the sheet keeps each kind of list as JSON text in one of these fields.
var listFields = map[string]string{
	"skill": "skills_json", "language": "languages_json", "perk": "perks_json",
	"feature": "features_json", "ability": "abilities_json",
}

// ListField is the sheet field that keeps a kind of thing a level gives.
func ListField(kind string) string { return listFields[kind] }

// ownedLevelUp finds the open level-up and its hero for the one player who
// plays that hero. Anyone else, and every row that is not open, is "not
// found": a stranger must not learn a level-up exists.
func (s *service) ownedLevelUp(ctx context.Context, campaignID string, v Viewer, id string) (*LevelUpRecord, *LevelUpHero, error) {
	notFound := apperror.NewNotFound("that level-up is not open")
	if s.src.LevelUps == nil || s.src.LevelUpSheet == nil || v.UserID == "" {
		return nil, nil, notFound
	}
	rec, err := s.src.LevelUps.Get(ctx, campaignID, id)
	if err != nil {
		return nil, nil, err
	}
	if rec == nil || rec.CampaignID != campaignID || rec.Status != LevelUpOpen {
		return nil, nil, notFound
	}
	hero, err := s.src.LevelUpSheet.Hero(ctx, campaignID, rec.EntityID)
	if err != nil {
		return nil, nil, err
	}
	if hero == nil || hero.OwnerUserID != v.UserID {
		return nil, nil, notFound
	}
	if cur, done := s.supersede(ctx, campaignID, rec, hero); done {
		return nil, nil, apperror.NewConflict(fmt.Sprintf("Already at level %d.", cur))
	}
	return rec, hero, nil
}

// supersede clears a level-up whose hero is already at or past its level, so
// a card that could never be finished does not stay. The row is withdrawn
// (the status for "no longer offered"; nothing was written by this flow). It
// reports the hero's level and true when the row is superseded, whether this
// call or a racing one withdrew it.
func (s *service) supersede(ctx context.Context, campaignID string, rec *LevelUpRecord, hero *LevelUpHero) (int, bool) {
	cur := sheetLevel(hero.Fields["level"])
	if cur <= 0 || cur < rec.To {
		return cur, false
	}
	if _, err := s.src.LevelUps.Settle(ctx, campaignID, rec.ID, rec.Status, LevelUpWithdrawn, nil); err != nil {
		slog.Warn("superseded level-up not cleared", "level_up", rec.ID, "error", err)
	}
	return cur, true
}

// tableRow reads the row for the level. A missing table, row or a failed read
// all leave the story with the level and the extras: an unreadable table must
// never stop a player from levelling.
func (s *service) tableRow(ctx context.Context, campaignID string, hero *LevelUpHero, userID string, level int) *LevelRow {
	if s.src.LevelTable == nil {
		return nil
	}
	row, err := s.src.LevelTable.Row(ctx, campaignID, *hero, userID, level)
	if err != nil {
		slog.Warn("level-up table unreadable", "campaign", campaignID, "hero", hero.ID, "error", err)
		return nil
	}
	return row
}

// levelRow is everything the hero gains between the level on their sheet and
// to, as one row: a level-up of more than one level gives every level it
// passes. Each level is read as the hero stands after the ones before it. A
// sheet with no level gives only the level offered.
func (s *service) levelRow(ctx context.Context, campaignID string, hero *LevelUpHero, userID string, to int) *LevelRow {
	from := sheetLevel(hero.Fields["level"]) + 1
	if from < 2 || from > to {
		from = to
	}
	from = max(from, to-maxStartLevel)
	at := *hero
	at.Fields = maps.Clone(hero.Fields)
	var out *LevelRow
	raised := map[string]int{}
	asked := map[string]bool{}
	for lv := from; lv <= to; lv++ {
		row := s.tableRow(ctx, campaignID, &at, userID, lv)
		if row == nil {
			continue
		}
		if out == nil {
			out = &LevelRow{Level: to}
		}
		for _, g := range row.Gives {
			if g.Kind != "increase" {
				out.Gives = append(out.Gives, g)
				continue
			}
			if cur, ok := sheetNumber(at.Fields[g.Stat]); ok {
				at.Fields[g.Stat] = cur + float64(g.Amount)
			}
			if i, ok := raised[g.Stat]; ok {
				out.Gives[i].Amount += g.Amount
				continue
			}
			raised[g.Stat] = len(out.Gives)
			out.Gives = append(out.Gives, g)
		}
		if len(row.Follows) > 0 {
			out.Follows = row.Follows
		}
		if len(row.Sums) > 0 {
			out.Sums = row.Sums
		}
		for _, a := range row.Asks {
			// A field still empty is asked for at every level passed; the last
			// asking offers what all of them give.
			if i := slices.IndexFunc(out.Asks, func(b LevelAsk) bool { return a.Kind == "pick" && b.ID == a.ID }); i >= 0 {
				out.Asks[i] = a
				continue
			}
			// A repeated id would make two choices share one answer.
			if asked[a.ID] {
				a.ID = fmt.Sprintf("%s-%d", a.ID, lv)
			}
			asked[a.ID] = true
			out.Asks = append(out.Asks, a)
		}
	}
	return out
}

// offeredExtras are the extras this player may take: those for everyone,
// those naming them, and those for a group they are in right now. The rest
// are never part of any response. A group extra is offered only when the
// group resolved and holds the player, so a deleted group, an unreadable one
// and one the player is not in all offer nothing (fail closed).
func (s *service) offeredExtras(ctx context.Context, campaignID string, all []LevelUpExtra, userID string) []LevelUpExtra {
	var out []LevelUpExtra
	resolved := map[string][]string{}
	for _, e := range all {
		switch e.Audience.Kind {
		case audienceEveryone:
			out = append(out, e)
		case audienceGroup:
			id := e.Audience.GroupID
			members, ok := resolved[id]
			if !ok {
				members = s.groupMembers(ctx, campaignID, id)
				resolved[id] = members
			}
			if slices.Contains(members, userID) {
				out = append(out, e)
			}
		default:
			if slices.Contains(e.Audience.UserIDs, userID) {
				out = append(out, e)
			}
		}
	}
	return out
}

// groupMembers is a group's current members, or nobody when it is gone or
// cannot be read.
func (s *service) groupMembers(ctx context.Context, campaignID, groupID string) []string {
	if s.src.PlayerGroups == nil || groupID == "" {
		return nil
	}
	ids, found, err := s.src.PlayerGroups.Members(ctx, campaignID, groupID)
	if err != nil {
		slog.Warn("player group unreadable", "campaign", campaignID, "group", groupID, "error", err)
		return nil
	}
	if !found {
		return nil
	}
	return ids
}

// LevelUpStory implements Service.
func (s *service) LevelUpStory(ctx context.Context, campaignID string, v Viewer, id string) (*LevelUpStory, error) {
	rec, hero, err := s.ownedLevelUp(ctx, campaignID, v, id)
	if err != nil {
		return nil, err
	}
	row := s.levelRow(ctx, campaignID, hero, v.UserID, rec.To)
	st := &LevelUpStory{ID: rec.ID, HeroID: hero.ID, HeroName: hero.Name, From: rec.From, To: rec.To, CheckPicks: rec.CheckPicks, Note: rec.ReviewNote}
	st.Cards = append(st.Cards, StoryCard{Kind: CardRecap})
	if row != nil {
		if nums := storyNumbers(row, hero); len(nums) > 0 {
			st.Cards = append(st.Cards, StoryCard{Kind: CardNumbers, Numbers: nums})
		}
		for i, a := range row.Asks {
			ask := storyAsk(a, i+1, len(row.Asks))
			if rec.Picks != nil {
				markChosen(ask.Options, rec.Picks.Asks[a.ID])
			}
			st.Cards = append(st.Cards, StoryCard{Kind: CardAsk, Ask: ask})
		}
		if gv := storyGives(row); len(gv) > 0 {
			st.Cards = append(st.Cards, StoryCard{Kind: CardGives, Gives: gv})
		}
	}
	if ex := s.offeredExtras(ctx, campaignID, rec.Extras, v.UserID); len(ex) > 0 {
		c := StoryCard{Kind: CardExtras}
		for _, e := range ex {
			c.Extras = append(c.Extras, StoryOption{Name: e.Name, Description: e.Description})
		}
		if rec.Picks != nil {
			markChosen(c.Extras, rec.Picks.Extras)
		}
		st.Cards = append(st.Cards, c)
	}
	st.Cards = append(st.Cards, StoryCard{Kind: CardFinish})
	return st, nil
}

// markChosen pre-selects the options a player picked earlier. Names that are
// no longer offered are ignored, so a changed table never breaks the story.
func markChosen(opts []StoryOption, names []string) {
	for i := range opts {
		opts[i].Chosen = slices.Contains(names, opts[i].Name)
	}
}

func statLabel(stat string) string {
	w := strings.ReplaceAll(stat, "_", " ")
	if w == "" {
		return w
	}
	return strings.ToUpper(w[:1]) + w[1:]
}

// sheetNumber reads a sheet value that is a number, however it was stored.
func sheetNumber(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f, err == nil && strings.TrimSpace(n) != ""
	}
	return 0, false
}

// sheetLevel reads the hero's level as a number or as text like "Level 3";
// 0 means it is not set.
func sheetLevel(v any) int {
	if n, ok := sheetNumber(v); ok {
		return int(n)
	}
	if s, ok := v.(string); ok {
		return heroLevelNum(s)
	}
	return 0
}

func fmtNumber(f float64) string {
	if f == math.Trunc(f) {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// storyNumbers lists the table's own increases. An increase of a stat the
// sheet holds as text is shown as "+N" alone.
func storyNumbers(row *LevelRow, hero *LevelUpHero) []StoryNumber {
	var out []StoryNumber
	for _, g := range row.Gives {
		if g.Kind != "increase" || g.Quiet {
			continue
		}
		n := StoryNumber{Label: cmp.Or(g.Label, statLabel(g.Stat)), Amount: g.Amount}
		if cur, ok := sheetNumber(hero.Fields[g.Stat]); ok {
			n.Before, n.After = fmtNumber(cur), fmtNumber(cur+float64(g.Amount))
		}
		out = append(out, n)
	}
	return out
}

func storyAsk(a LevelAsk, of, total int) *StoryAsk {
	out := &StoryAsk{ID: a.ID, Verb: cmp.Or(a.Verb, askVerbs[a.Kind]), Count: a.Count, Of: of, Total: total}
	if a.Distinct {
		out.Distinct = a.Kind
	}
	if len(a.Options) == 0 && (a.Kind == "skill" || a.Kind == "language" || a.Kind == "perk" || a.Kind == "raise") {
		for _, w := range a.From {
			out.Options = append(out.Options, StoryOption{Name: w})
		}
		return out
	}
	for _, o := range a.Options {
		out.Options = append(out.Options, StoryOption{Name: o.Name, Description: o.Description, Lines: abilityLines(o.Ability), Group: o.Group})
	}
	return out
}

func storyGives(row *LevelRow) []StoryOption {
	var out []StoryOption
	for _, g := range row.Gives {
		switch g.Kind {
		case "feature":
			out = append(out, StoryOption{Name: g.Name, Description: g.Description})
		case "ability":
			out = append(out, StoryOption{Name: g.Name, Lines: abilityLines(g.Ability)})
		}
	}
	return out
}

// abilityOrder is the order an ability's parts read, as the table stores them.
var abilityOrder = []string{"flavor", "type", "action_type", "cost", "keywords", "distance", "target",
	"trigger", "power_roll", "tier1", "tier2", "tier3", "effect", "special"}

var abilityLabels = map[string]string{
	"action_type": "Action", "power_roll": "Power roll", "tier1": "11 or less", "tier2": "12 to 16", "tier3": "17 or more",
}

func abilityLines(a map[string]any) []StoryLine {
	var out []StoryLine
	for _, k := range abilityOrder {
		var text string
		switch t := a[k].(type) {
		case string:
			text = strings.TrimSpace(t)
		case []any:
			var ws []string
			for _, w := range t {
				if s, ok := w.(string); ok {
					ws = append(ws, s)
				}
			}
			text = strings.Join(ws, ", ")
		case float64:
			text = fmtNumber(t)
		}
		if text == "" {
			continue
		}
		label, ok := abilityLabels[k]
		if !ok {
			label = statLabel(k)
		}
		out = append(out, StoryLine{Label: label, Text: text})
	}
	return out
}

// OpenLevelUp implements Service. It takes the hold; when another window
// has the level-up the story is shown without picks.
func (s *service) OpenLevelUp(ctx context.Context, campaignID string, v Viewer, id string) (LevelUpOpened, error) {
	rec, _, err := s.ownedLevelUp(ctx, campaignID, v, id)
	if err != nil {
		return LevelUpOpened{}, err
	}
	return s.takeHold(ctx, campaignID, rec, v.UserID)
}

// takeHold is a no-op while the hold is not wired.
func (s *service) takeHold(ctx context.Context, campaignID string, rec *LevelUpRecord, userID string) (LevelUpOpened, error) {
	if s.src.LevelUpHold == nil {
		return LevelUpOpened{}, nil
	}
	side, got, err := s.src.LevelUpHold.Hold(ctx, campaignID, rec.EntityID, userID)
	if err != nil {
		return LevelUpOpened{}, err
	}
	return LevelUpOpened{Held: got == HoldDenied, HeldSide: side}, nil
}

func (s *service) releaseHold(ctx context.Context, campaignID string, rec *LevelUpRecord, userID string) {
	if s.src.LevelUpHold == nil {
		return
	}
	if err := s.src.LevelUpHold.Release(ctx, campaignID, rec.EntityID, userID); err != nil {
		slog.Warn("level-up hold not released", "campaign", campaignID, "hero", rec.EntityID, "error", err)
	}
}

// LaterLevelUp implements Service: the story is put away, the row stays open
// and the card keeps offering it.
func (s *service) LaterLevelUp(ctx context.Context, campaignID string, v Viewer, id string) error {
	rec, _, err := s.ownedLevelUp(ctx, campaignID, v, id)
	if err != nil {
		return err
	}
	if err := s.src.LevelUps.MarkLater(ctx, campaignID, rec.ID); err != nil {
		return err
	}
	s.releaseHold(ctx, campaignID, rec, v.UserID)
	return nil
}

// LevelUpCard implements Service. It is nil for anyone but the hero's own
// player and for a level-up that is not live, so the page shows nothing.
func (s *service) LevelUpCard(ctx context.Context, campaignID string, v Viewer, heroID string) (*LevelUpCardView, error) {
	if s.src.LevelUps == nil || s.src.LevelUpSheet == nil || v.UserID == "" {
		return nil, nil
	}
	hero, err := s.src.LevelUpSheet.Hero(ctx, campaignID, heroID)
	if err != nil || hero == nil || hero.OwnerUserID != v.UserID {
		return nil, err
	}
	rec, err := s.src.LevelUps.LiveForHero(ctx, campaignID, heroID)
	if err != nil || rec == nil {
		return nil, err
	}
	if _, done := s.supersede(ctx, campaignID, rec, hero); done {
		return nil, nil
	}
	return &LevelUpCardView{
		ID: rec.ID, To: rec.To, Waiting: rec.Status == LevelUpWaiting,
		Changed: rec.Status == LevelUpOpen && rec.ReviewNote != "", Note: rec.ReviewNote,
	}, nil
}

// PickLevelUp implements Service. The answers are checked against the row the
// player was shown, and the patch is built before anything moves, so a sheet
// that cannot be merged into changes nothing. The record then moves out of
// open first, so a double submit writes once, and goes back to open with the
// player's picks kept if the sheet write fails.
func (s *service) PickLevelUp(ctx context.Context, campaignID string, v Viewer, id string, in LevelUpPicksInput) (*LevelUpResult, error) {
	rec, hero, err := s.ownedLevelUp(ctx, campaignID, v, id)
	if err != nil {
		return nil, err
	}
	row := s.levelRow(ctx, campaignID, hero, v.UserID, rec.To)
	picks, err := validatePicks(row, s.offeredExtras(ctx, campaignID, rec.Extras, v.UserID), in)
	if err != nil {
		return nil, err
	}
	if err := checkRaises(row, hero, picks); err != nil {
		return nil, err
	}
	if held, err := s.takeHold(ctx, campaignID, rec, v.UserID); err != nil {
		return nil, err
	} else if held.Held {
		return nil, apperror.NewConflict(heldMessage(held.HeldSide))
	}

	if rec.CheckPicks {
		// The picks wait for the Director's Allow or Change (levelup_review.go);
		// nothing reaches the sheet until then.
		ok, err := s.src.LevelUps.Settle(ctx, campaignID, rec.ID, LevelUpOpen, LevelUpWaiting, picks)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, apperror.NewConflict("that level-up already changed")
		}
		s.releaseHold(ctx, campaignID, rec, v.UserID)
		return &LevelUpResult{Status: LevelUpWaiting}, nil
	}

	patch, err := buildPatch(rec.To, row, hero, picks, s.skillIDs(ctx, campaignID), s.perkOf(ctx, campaignID))
	if err != nil {
		return nil, err
	}
	ok, err := s.src.LevelUps.Settle(ctx, campaignID, rec.ID, LevelUpOpen, LevelUpDone, picks)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperror.NewConflict("that level-up already changed")
	}
	if err := s.src.LevelUpSheet.Apply(ctx, campaignID, hero.ID, v.UserID, v.UserID, patch); err != nil {
		if _, rerr := s.src.LevelUps.Settle(ctx, campaignID, rec.ID, LevelUpDone, LevelUpOpen, picks); rerr != nil {
			slog.Error("level-up not reopened after a failed write", "level_up", rec.ID, "error", rerr)
		}
		return nil, err
	}
	s.releaseHold(ctx, campaignID, rec, v.UserID)
	return &LevelUpResult{Status: LevelUpDone}, nil
}

func (s *service) perkOf(ctx context.Context, campaignID string) func(string) (string, string, bool) {
	if s.src.PerkCatalog == nil {
		return nil
	}
	return func(word string) (string, string, bool) { return s.src.PerkCatalog.Perk(ctx, campaignID, word) }
}

func (s *service) skillIDs(ctx context.Context, campaignID string) []string {
	if s.src.SkillCatalog == nil {
		return nil
	}
	return s.src.SkillCatalog.SkillIDs(ctx, campaignID)
}

// validatePicks checks every answer against the row's asks and the extras
// against what was offered. Every ask must be answered, with exactly its
// count of distinct choices from its list; an id the row does not have is
// refused rather than ignored.
func validatePicks(row *LevelRow, offered []LevelUpExtra, in LevelUpPicksInput) (*LevelUpPicks, error) {
	out := &LevelUpPicks{Asks: map[string][]string{}, Extras: []string{}}
	known := map[string]bool{}
	taken := map[string]bool{}
	if row != nil {
		for _, a := range row.Asks {
			known[a.ID] = true
			names := in.Asks[a.ID]
			if len(names) != a.Count {
				return nil, apperror.NewBadRequest(fmt.Sprintf("pick %d for each choice", a.Count))
			}
			allowed := a.From
			if a.Kind == "feature" || a.Kind == "ability" || a.Kind == "pick" {
				allowed = nil
				for _, o := range a.Options {
					allowed = append(allowed, o.Name)
				}
			}
			seen := map[string]bool{}
			for _, n := range names {
				if !slices.Contains(allowed, n) || seen[n] {
					return nil, apperror.NewBadRequest("that is not one of this choice's options")
				}
				seen[n] = true
				if a.Distinct {
					if taken[a.Kind+"\n"+n] {
						return nil, apperror.NewBadRequest(fmt.Sprintf("%s is picked twice; choose something else for one of them", n))
					}
					taken[a.Kind+"\n"+n] = true
				}
			}
			out.Asks[a.ID] = slices.Clone(names)
		}
	}
	for id := range in.Asks {
		if !known[id] {
			return nil, apperror.NewBadRequest("that choice is not part of this level")
		}
	}
	seen := map[string]bool{}
	for _, n := range in.Extras {
		ok := false
		for _, e := range offered {
			ok = ok || e.Name == n
		}
		if !ok || seen[n] {
			return nil, apperror.NewBadRequest("that extra is not on offer")
		}
		seen[n] = true
		out.Extras = append(out.Extras, n)
	}
	return out, nil
}

// checkRaises refuses raises that together put a number past its choice's Max.
func checkRaises(row *LevelRow, hero *LevelUpHero, picks *LevelUpPicks) error {
	if row == nil {
		return nil
	}
	at := map[string]float64{}
	for _, g := range row.Gives {
		if g.Kind == "increase" {
			at[g.Stat] += float64(g.Amount)
		}
	}
	for _, a := range row.Asks {
		if a.Kind != "raise" {
			continue
		}
		for _, n := range picks.Asks[a.ID] {
			i := slices.Index(a.From, n)
			if i < 0 || i >= len(a.Stats) {
				continue
			}
			base, _ := sheetNumber(hero.Fields[a.Stats[i]])
			at[a.Stats[i]] += float64(a.Amount)
			if a.Max > 0 && base+at[a.Stats[i]] > float64(a.Max) {
				return apperror.NewBadRequest(fmt.Sprintf("%s can't go past %d. Choose another score for one of them.", n, a.Max))
			}
		}
	}
	return nil
}

// buildPatch is the one write Finish makes: the level, the table's increases
// added to the sheet's own numbers, and each list the hero gained from
// merged into what the sheet already holds. A stat the sheet does not hold as
// a number is left alone (never started from 0), and a list nothing was added
// to is not rewritten. A list the sheet holds in a form that cannot be read
// is an error: it is never overwritten. skillIDs, when known, turn a table's
// skill word into the id the sheet keeps; perk, when given, finds a perk the
// system has, so it is saved under the system's spelling with its text.
func buildPatch(level int, row *LevelRow, hero *LevelUpHero, picks *LevelUpPicks, skillIDs []string, perk func(word string) (string, string, bool)) (map[string]any, error) {
	patch := map[string]any{"level": level}
	if row == nil {
		return patch, nil
	}
	adds := map[string][]any{}
	raise := func(stat string, by int) {
		base, ok := sheetNumber(hero.Fields[stat])
		if prev, did := patch[stat].(float64); did {
			base, ok = prev, true
		}
		if ok {
			patch[stat] = base + float64(by)
		}
	}
	ability := func(name string, full map[string]any, printed bool) {
		if printed {
			full = map[string]any{"name": name}
		}
		adds["ability"] = append(adds["ability"], full)
	}
	give := func(g LevelGive) {
		switch g.Kind {
		case "increase":
			raise(g.Stat, g.Amount)
		case "feature":
			it := namedItem(g.Name, g.Description)
			if g.Level > 0 {
				it["level"] = g.Level
			}
			adds["feature"] = append(adds["feature"], it)
		case "ability":
			ability(g.Name, g.Ability, g.Printed)
		}
	}
	for _, g := range row.Gives {
		give(g)
	}
	for _, a := range row.Asks {
		for _, n := range picks.Asks[a.ID] {
			switch a.Kind {
			case "pick":
				patch[a.Field] = n
				for _, o := range a.Options {
					if o.Name == n {
						for _, g := range o.Gives {
							give(g)
						}
					}
				}
			case "skill":
				adds[a.Kind] = append(adds[a.Kind], skillWord(n, skillIDs))
			case "language":
				adds[a.Kind] = append(adds[a.Kind], n)
			case "perk":
				name, text := n, ""
				if perk != nil {
					if found, desc, ok := perk(n); ok {
						name, text = found, PlainRefs(desc)
					}
				}
				adds[a.Kind] = append(adds[a.Kind], namedItem(name, text))
			case "feature":
				for _, o := range a.Options {
					if o.Name == n {
						adds[a.Kind] = append(adds[a.Kind], namedItem(o.Name, o.Description))
						for _, g := range o.Gives {
							give(g)
						}
					}
				}
			case "ability":
				for _, o := range a.Options {
					if o.Name == n {
						ability(o.Name, o.Ability, o.Printed)
					}
				}
			}
		}
	}
	// The raises a player chose come last, so the numbers that follow them
	// move from where everything else left them.
	number := func(stat string) (int, bool) {
		if v, ok := patch[stat].(float64); ok {
			return int(v), true
		}
		v, ok := sheetNumber(hero.Fields[stat])
		return int(v), ok
	}
	was := map[string]int{}
	for _, f := range row.Follows {
		for _, stat := range []string{f.Of, f.Field} {
			if v, ok := number(stat); ok {
				was[stat] = v
			}
		}
	}
	for _, a := range row.Asks {
		if a.Kind != "raise" {
			continue
		}
		for _, n := range picks.Asks[a.ID] {
			if i := slices.Index(a.From, n); i >= 0 && i < len(a.Stats) {
				raise(a.Stats[i], a.Amount)
			}
		}
	}
	for _, f := range row.Follows {
		total, ok := number(f.Of)
		cur, held := number(f.Field)
		if ok && held && total != was[f.Of] {
			if n := f.Moves(was[f.Of], total, cur); n != 0 {
				raise(f.Field, n)
			}
		}
	}
	if len(row.Sums) > 0 {
		after := map[string]any{}
		maps.Copy(after, hero.Fields)
		maps.Copy(after, patch)
		for _, s := range row.Sums {
			old, ok := s.Total(hero.Fields)
			now, known := s.Total(after)
			if !ok || !known || now == old {
				continue
			}
			for _, f := range s.Fields {
				// Any other number is one somebody set, like worn armor.
				if v, held := sheetNumber(hero.Fields[f]); held && v == float64(old) && patch[f] == nil {
					patch[f] = float64(now)
				}
			}
		}
	}
	for kind, items := range adds {
		key := listFields[kind]
		keyOf := itemName
		if kind == "ability" {
			// The sheet reads Foundry's ability keys, not the entry's.
			var shaped []any
			for _, it := range items {
				if m, ok := it.(map[string]any); ok {
					if sa := sheetAbility(m); sa != nil {
						shaped = append(shaped, sa)
					}
				}
			}
			items = shaped
		}
		if kind == "skill" {
			keyOf = skillKey
		}
		merged, changed, err := mergeList(hero.Fields[key], kind == "language", items, keyOf)
		if err != nil {
			return nil, apperror.NewConflict(fmt.Sprintf("The %s on this sheet can't be read, so nothing was saved. Ask your Director to look at it.", listNoun[kind]))
		}
		if changed {
			patch[key] = merged
		}
	}
	return patch, nil
}

// listNoun is how a list is named to a player in a message.
var listNoun = map[string]string{
	"skill": "skills", "language": "languages", "perk": "perks", "feature": "features", "ability": "abilities",
}

// skillKey is a skill word with case and spacing taken out, so "Pick Lock",
// "pick lock" and the id "pickLock" are one skill.
func skillKey(v any) string {
	var w string
	switch t := v.(type) {
	case string:
		w = t
	case map[string]any:
		w, _ = t["name"].(string)
	}
	return strings.NewReplacer(" ", "", "-", "", "_", "").Replace(strings.ToLower(strings.TrimSpace(w)))
}

// skillWord turns a table's skill word into the catalog's id when it matches
// one, and otherwise leaves it as typed.
func skillWord(word string, ids []string) string {
	k := skillKey(word)
	for _, id := range ids {
		if skillKey(id) == k {
			return id
		}
	}
	return word
}

func namedItem(name, description string) map[string]any {
	it := map[string]any{"name": name}
	if description != "" {
		it["description"] = description
	}
	return it
}

func itemName(v any) string {
	switch t := v.(type) {
	case string:
		return strings.ToLower(strings.TrimSpace(t))
	case map[string]any:
		n, _ := t["name"].(string)
		return strings.ToLower(strings.TrimSpace(n))
	}
	return ""
}

// readList reads a list the way the sheet does: an array, JSON text of an
// array, or, only where plainText is set, plain text split at commas and
// semicolons. The sheet's list reader accepts plain text for languages alone,
// so any other field holding it is one the sheet reads differently from here.
// A value that is none of those, or JSON that does not parse as an array, is
// an error, so the caller never replaces what it could not read.
func readList(cur any, plainText bool) ([]any, error) {
	switch t := cur.(type) {
	case nil:
		return nil, nil
	case []any:
		return slices.Clone(t), nil
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return nil, nil
		}
		if s[0] == '[' {
			var list []any
			if err := json.Unmarshal([]byte(s), &list); err != nil {
				return nil, fmt.Errorf("a list that is not valid JSON: %w", err)
			}
			return list, nil
		}
		if !plainText || s[0] == '{' || s[0] == '"' {
			return nil, fmt.Errorf("text that is not a list")
		}
		var list []any
		for _, w := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' }) {
			if w = strings.TrimSpace(w); w != "" {
				list = append(list, w)
			}
		}
		return list, nil
	}
	return nil, fmt.Errorf("a list held as %T", cur)
}

// mergeList adds items to the list a sheet field holds, skipping any whose
// key is already there. The sheet's own entries keep their shape and order;
// the result is JSON text, which is what the sheet's fields hold. changed is
// false when nothing was new.
func mergeList(cur any, plainText bool, items []any, keyOf func(any) string) (string, bool, error) {
	list, err := readList(cur, plainText)
	if err != nil {
		return "", false, err
	}
	have := map[string]bool{}
	for _, e := range list {
		have[keyOf(e)] = true
	}
	changed := false
	for _, it := range items {
		n := keyOf(it)
		if n == "" || have[n] {
			continue
		}
		have[n] = true
		list = append(list, it)
		changed = true
	}
	b, err := json.Marshal(list)
	if err != nil {
		return "", false, err
	}
	return string(b), changed, nil
}
