package dmscreen

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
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
// one partial patch as the player, the way their own edit would be recorded.
type LevelUpSheet interface {
	Hero(ctx context.Context, campaignID, entityID string) (*LevelUpHero, error)
	Apply(ctx context.Context, campaignID, entityID, userID string, patch map[string]any) error
}

// LevelGive is something a level gives. Kind is feature, ability or increase.
type LevelGive struct {
	ID          string
	Kind        string
	Name        string
	Description string
	Stat        string
	Amount      int
	Ability     map[string]any
}

// LevelOption is one choice of a feature or ability ask.
type LevelOption struct {
	Name        string
	Description string
	Ability     map[string]any
}

// LevelAsk is a choice a level asks. Skill, language and perk asks choose
// from words (From); feature and ability asks from Options.
type LevelAsk struct {
	ID      string
	Kind    string
	Count   int
	From    []string
	Options []LevelOption
}

// LevelRow is one level of a class table.
type LevelRow struct {
	Level int
	Gives []LevelGive
	Asks  []LevelAsk
}

// LevelTable finds the class table's row for a level, as the player is
// allowed to see the class (Director-only entries stay hidden). It returns
// nil, nil when the hero has no class entry with a table or no row for that
// level; the story then tells only the level and the extras.
type LevelTable interface {
	Row(ctx context.Context, campaignID string, hero LevelUpHero, userID string, level int) (*LevelRow, error)
}

// LevelUpHold keeps a hero's level-up in one window at a time: the web story
// and the Foundry module each take it before they edit. Hold returns ok false
// and who holds it when another window has it; asking again while holding it
// renews it.
type LevelUpHold interface {
	Hold(ctx context.Context, campaignID, entityID, userID string) (heldBy string, ok bool, err error)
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
}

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
	Cards      []StoryCard
}

// LevelUpOpened says whether the story may be edited here: Held is true when
// another window has the level-up, and HeldBy names it.
type LevelUpOpened struct {
	Held   bool
	HeldBy string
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
}

var askVerbs = map[string]string{
	"skill": "Learn a skill", "language": "Learn a language", "perk": "Take a perk",
	"feature": "Choose a feature", "ability": "Learn an ability",
}

// the sheet keeps each kind of list as JSON text in one of these fields.
var listFields = map[string]string{
	"skill": "skills_json", "language": "languages_json", "perk": "perks_json",
	"feature": "features_json", "ability": "abilities_json",
}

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
	return rec, hero, nil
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

// offeredExtras are the extras this player may take: those for everyone and
// those naming them. The rest are never part of any response.
func offeredExtras(all []LevelUpExtra, userID string) []LevelUpExtra {
	var out []LevelUpExtra
	for _, e := range all {
		if e.Audience.Kind == audienceEveryone || slices.Contains(e.Audience.UserIDs, userID) {
			out = append(out, e)
		}
	}
	return out
}

// LevelUpStory implements Service.
func (s *service) LevelUpStory(ctx context.Context, campaignID string, v Viewer, id string) (*LevelUpStory, error) {
	rec, hero, err := s.ownedLevelUp(ctx, campaignID, v, id)
	if err != nil {
		return nil, err
	}
	row := s.tableRow(ctx, campaignID, hero, v.UserID, rec.To)
	st := &LevelUpStory{ID: rec.ID, HeroID: hero.ID, HeroName: hero.Name, From: rec.From, To: rec.To, CheckPicks: rec.CheckPicks}
	st.Cards = append(st.Cards, StoryCard{Kind: CardRecap})
	if row != nil {
		if nums := storyNumbers(row, hero); len(nums) > 0 {
			st.Cards = append(st.Cards, StoryCard{Kind: CardNumbers, Numbers: nums})
		}
		for i, a := range row.Asks {
			st.Cards = append(st.Cards, StoryCard{Kind: CardAsk, Ask: storyAsk(a, i+1, len(row.Asks))})
		}
		if gv := storyGives(row); len(gv) > 0 {
			st.Cards = append(st.Cards, StoryCard{Kind: CardGives, Gives: gv})
		}
	}
	if ex := offeredExtras(rec.Extras, v.UserID); len(ex) > 0 {
		c := StoryCard{Kind: CardExtras}
		for _, e := range ex {
			c.Extras = append(c.Extras, StoryOption{Name: e.Name, Description: e.Description})
		}
		st.Cards = append(st.Cards, c)
	}
	st.Cards = append(st.Cards, StoryCard{Kind: CardFinish})
	return st, nil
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
		if g.Kind != "increase" {
			continue
		}
		n := StoryNumber{Label: statLabel(g.Stat), Amount: g.Amount}
		if cur, ok := sheetNumber(hero.Fields[g.Stat]); ok {
			n.Before, n.After = fmtNumber(cur), fmtNumber(cur+float64(g.Amount))
		}
		out = append(out, n)
	}
	return out
}

func storyAsk(a LevelAsk, of, total int) *StoryAsk {
	out := &StoryAsk{ID: a.ID, Verb: askVerbs[a.Kind], Count: a.Count, Of: of, Total: total}
	if a.Kind == "skill" || a.Kind == "language" || a.Kind == "perk" {
		for _, w := range a.From {
			out.Options = append(out.Options, StoryOption{Name: w})
		}
		return out
	}
	for _, o := range a.Options {
		out.Options = append(out.Options, StoryOption{Name: o.Name, Description: o.Description, Lines: abilityLines(o.Ability)})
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
// TODO(#3018): wire LevelUpHold in internal/app once the hold lands.
func (s *service) takeHold(ctx context.Context, campaignID string, rec *LevelUpRecord, userID string) (LevelUpOpened, error) {
	if s.src.LevelUpHold == nil {
		return LevelUpOpened{}, nil
	}
	by, ok, err := s.src.LevelUpHold.Hold(ctx, campaignID, rec.EntityID, userID)
	if err != nil {
		return LevelUpOpened{}, err
	}
	return LevelUpOpened{Held: !ok, HeldBy: by}, nil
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
	return &LevelUpCardView{ID: rec.ID, To: rec.To, Waiting: rec.Status == LevelUpWaiting}, nil
}

// PickLevelUp implements Service. The answers are checked against the row the
// player was shown; the record moves out of open first, so a double submit
// writes once, and goes back to open if the sheet write fails.
func (s *service) PickLevelUp(ctx context.Context, campaignID string, v Viewer, id string, in LevelUpPicksInput) (*LevelUpResult, error) {
	rec, hero, err := s.ownedLevelUp(ctx, campaignID, v, id)
	if err != nil {
		return nil, err
	}
	row := s.tableRow(ctx, campaignID, hero, v.UserID, rec.To)
	picks, err := validatePicks(row, offeredExtras(rec.Extras, v.UserID), in)
	if err != nil {
		return nil, err
	}
	if held, err := s.takeHold(ctx, campaignID, rec, v.UserID); err != nil {
		return nil, err
	} else if held.Held {
		return nil, apperror.NewConflict("This level-up is open in Foundry right now.")
	}

	if rec.CheckPicks {
		// TODO(#3025): the Director's Allow and Change on a waiting level-up.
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

	if cur := sheetLevel(hero.Fields["level"]); cur >= rec.To {
		return nil, apperror.NewConflict(fmt.Sprintf("%s is already level %d.", hero.Name, cur))
	}
	ok, err := s.src.LevelUps.Settle(ctx, campaignID, rec.ID, LevelUpOpen, LevelUpDone, picks)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperror.NewConflict("that level-up already changed")
	}
	if err := s.src.LevelUpSheet.Apply(ctx, campaignID, hero.ID, v.UserID, buildPatch(rec.To, row, hero, picks)); err != nil {
		if _, rerr := s.src.LevelUps.Settle(ctx, campaignID, rec.ID, LevelUpDone, LevelUpOpen, nil); rerr != nil {
			slog.Error("level-up not reopened after a failed write", "level_up", rec.ID, "error", rerr)
		}
		return nil, err
	}
	s.releaseHold(ctx, campaignID, rec, v.UserID)
	return &LevelUpResult{Status: LevelUpDone}, nil
}

// validatePicks checks every answer against the row's asks and the extras
// against what was offered. Every ask must be answered, with exactly its
// count of distinct choices from its list; an id the row does not have is
// refused rather than ignored.
func validatePicks(row *LevelRow, offered []LevelUpExtra, in LevelUpPicksInput) (*LevelUpPicks, error) {
	out := &LevelUpPicks{Asks: map[string][]string{}, Extras: []string{}}
	known := map[string]bool{}
	if row != nil {
		for _, a := range row.Asks {
			known[a.ID] = true
			names := in.Asks[a.ID]
			if len(names) != a.Count {
				return nil, apperror.NewBadRequest(fmt.Sprintf("pick %d for each choice", a.Count))
			}
			allowed := a.From
			if a.Kind == "feature" || a.Kind == "ability" {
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

// buildPatch is the one write Finish makes: the level, the table's increases
// added to the sheet's own numbers, and each list the hero gained from
// merged into what the sheet already holds. A stat the sheet holds as text is
// left alone, and a list nothing was added to is not rewritten.
func buildPatch(level int, row *LevelRow, hero *LevelUpHero, picks *LevelUpPicks) map[string]any {
	patch := map[string]any{"level": level}
	if row == nil {
		return patch
	}
	adds := map[string][]any{}
	for _, g := range row.Gives {
		switch g.Kind {
		case "increase":
			base, ok := sheetNumber(hero.Fields[g.Stat])
			if prev, did := patch[g.Stat].(float64); did {
				base, ok = prev, true
			}
			if _, present := hero.Fields[g.Stat]; present && !ok {
				continue
			}
			patch[g.Stat] = base + float64(g.Amount)
		case "feature":
			adds["feature"] = append(adds["feature"], namedItem(g.Name, g.Description))
		case "ability":
			adds["ability"] = append(adds["ability"], g.Ability)
		}
	}
	for _, a := range row.Asks {
		for _, n := range picks.Asks[a.ID] {
			switch a.Kind {
			case "skill", "language":
				adds[a.Kind] = append(adds[a.Kind], n)
			case "perk":
				adds[a.Kind] = append(adds[a.Kind], namedItem(n, ""))
			case "feature":
				for _, o := range a.Options {
					if o.Name == n {
						adds[a.Kind] = append(adds[a.Kind], namedItem(o.Name, o.Description))
					}
				}
			case "ability":
				for _, o := range a.Options {
					if o.Name == n {
						adds[a.Kind] = append(adds[a.Kind], o.Ability)
					}
				}
			}
		}
	}
	for kind, items := range adds {
		key := listFields[kind]
		if merged, changed := mergeList(hero.Fields[key], items); changed {
			patch[key] = merged
		}
	}
	return patch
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

// mergeList adds items to the list a sheet field holds as JSON text (or as
// an array), skipping any whose name is already there. The sheet's own
// entries keep their shape and order. changed is false when nothing was new.
func mergeList(cur any, items []any) (string, bool) {
	var list []any
	switch t := cur.(type) {
	case string:
		if strings.TrimSpace(t) != "" {
			_ = json.Unmarshal([]byte(t), &list)
		}
	case []any:
		list = slices.Clone(t)
	}
	have := map[string]bool{}
	for _, e := range list {
		have[itemName(e)] = true
	}
	changed := false
	for _, it := range items {
		n := itemName(it)
		if n == "" || have[n] {
			continue
		}
		have[n] = true
		list = append(list, it)
		changed = true
	}
	b, err := json.Marshal(list)
	if err != nil {
		return "", false
	}
	return string(b), changed
}
