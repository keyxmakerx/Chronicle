package entities

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// hero_creator.go is the logic behind the hero creator: which page type a new
// hero becomes, who may make one, and turning the creator's picks into the
// hero's fields. The steps themselves come from the game system through
// HeroPlanner, wired at the composition root, so this plugin never reads
// system packages.

// HeroChoice is one entry a step offers. Description and Properties are the
// entry's own text and data for the creator's leaf; Source is "package" for
// the system's entries and "campaign" for the Directors' own.
type HeroChoice struct {
	// Key is what a hero-choice rule names the entry by (a package entry's
	// slug, a campaign entry's id), so a client can match a rule's entry
	// without relying on a name that may be renamed.
	Key         string         `json:"key,omitempty"`
	Slug        string         `json:"slug"`
	Name        string         `json:"name"`
	Summary     string         `json:"summary"`
	Source      string         `json:"source"`
	Description string         `json:"description,omitempty"`
	Properties  map[string]any `json:"properties,omitempty"`
	// Look is the card border and colour the entry names, set only when it
	// names a border in the library. The two properties it comes from are
	// left out of Properties, so neither creator shows them as facts.
	Look *HeroLook `json:"look,omitempty"`
	// StandsFor is the printed name of the system's own entry this campaign
	// entry replaces, which the system's suggestions go by.
	StandsFor string `json:"standsFor,omitempty"`
	// SystemLook is the look the game system itself gives the entry, and
	// LookChanged says the campaign's owner has chosen another (or none) over
	// it. Both are set only on a Director's plan: the Customizer needs them to
	// show what a reset gives back; players never see them. SystemLook is nil
	// when the game system gives the entry no border.
	SystemLook  *HeroLook `json:"systemLook,omitempty"`
	LookChanged bool      `json:"lookChanged,omitempty"`
	// Status is "draft" or "sent" for a player's own entry a Director has
	// not accepted yet; Mine and EntryID are set for the player who wrote it.
	Status  string `json:"status,omitempty"`
	Mine    bool   `json:"mine,omitempty"`
	EntryID int64  `json:"entryId,omitempty"`
	// State is HeroChoiceStateAskFirst on an entry the player may pick only
	// with a Director's yes; empty for an entry they may simply pick.
	State string `json:"state,omitempty"`
	// Parent is the name of the parent-step entry this one belongs to, set
	// on entries of a step whose list lives inside another step's entries
	// (a subclass inside its class).
	Parent string `json:"parent,omitempty"`
	// At is the level the entry is picked at when that isn't level 1: the
	// creator doesn't offer it, and the level-up asks for it.
	At int `json:"at,omitempty"`
	// Pinned marks an entry the Director team put at the top of the list;
	// pinned entries come first, in pin order, and the creator sets them
	// apart from the rest.
	Pinned bool `json:"pinned,omitempty"`
	// PlayersOff marks, on a Director team plan only, an entry the rules
	// keep off players' lists, with the rule's reason.
	PlayersOff       bool   `json:"playersOff,omitempty"`
	PlayersOffReason string `json:"playersOffReason,omitempty"`
	// Held marks an entry the rules took off the player's list, carried only
	// so a hero that already holds it stays editable. Never served, and never
	// a valid new pick.
	Held bool `json:"-"`
	// Everyone says any reader of the campaign may see the entry, so its name
	// can be shown to the other players. A player's own draft, an entry kept to
	// the Directors or to one hero, and one inside such an entry never have it.
	Everyone bool `json:"everyone,omitempty"`
}

// HeroLook is the border a card is drawn in (a key of the cardborders
// library) and the colour its coloured parts take (#rrggbb, lower-case).
type HeroLook struct {
	Border string `json:"border"`
	Colour string `json:"colour"`
}

// HeroStep is one question: a character field and the entries it offers.
type HeroStep struct {
	FieldKey string       `json:"fieldKey"`
	Label    string       `json:"label"`
	Choices  []HeroChoice `json:"choices"`
	// CanMake: a Director let this player write their own entry here.
	CanMake bool `json:"canMake,omitempty"`
	// Rules says what the hero-choice rules did to the step for this player;
	// nil when none applies.
	Rules *HeroStepRules `json:"rules,omitempty"`
	// Held is what the rules took off the list, kept server-side so a hero
	// that holds one stays editable. Never served.
	Held []HeroChoice `json:"-"`
	// Needed: the system's rules expect this pick. The step reads as not
	// optional, but only a Director's rule makes the server refuse a hero
	// without it.
	Needed bool `json:"needed,omitempty"`
	// Parent is the field key of the step this step's entries live inside.
	Parent string `json:"parent,omitempty"`
	// CountFrom says how many of this step the chosen parent entries allow.
	CountFrom []HeroCount `json:"countFrom,omitempty"`
	// Multi: the step takes up to its allowance of picks, stored in the one
	// field joined with heroMultiSeparator.
	Multi bool `json:"multi,omitempty"`
	// Levels: the step's entries may carry a level table; the entry editor
	// shows its Levels section only then. Nil when the system gives none.
	Levels *HeroLevels `json:"levels,omitempty"`
	// Grants: this step's entries list what they give (skills, languages,
	// perks, abilities), in Property; each kind lands in its own list field.
	// Nil when the system says none.
	Grants *HeroGrants `json:"grants,omitempty"`
}

// HeroGrants is a step's grants hint, as the system declared it.
type HeroGrants struct {
	Property string `json:"property"`
	Field    string `json:"field"`
	// Fields is the list field for each kind other than skill.
	Fields map[string]string `json:"fields,omitempty"`
}

// HeroLevels is what the level table's editor needs from the system: how
// many levels there are, the sheet's numbers a level may raise, and the
// words the system has for each kind of choice.
type HeroLevels struct {
	Max   int                 `json:"max"`
	Stats []HeroLevelStat     `json:"stats"`
	Known map[string][]string `json:"known,omitempty"`
}

// HeroLevelStat is one number field a level may raise.
type HeroLevelStat struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// heroMultiSeparator joins a multi step's picks in its field; it matches
// systems.MultiPickSeparator, which this plugin may not import.
const heroMultiSeparator = ", "

// heroMultiNames splits a multi step's value into its picks, trimmed, with
// empty parts dropped.
func heroMultiNames(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// heroMultiMax is how many picks a multi step takes: the allowance its chosen
// parents give, else one.
func heroMultiMax(a heroStepAllowance) int {
	if a.Known && a.Count > 1 {
		return a.Count
	}
	return 1
}

// HeroCount names a step and a number property that sets how many of this
// step the entry chosen there allows. Note names a text property on the same
// entry that tells the player why.
type HeroCount struct {
	Step     string `json:"step"`
	Property string `json:"property"`
	Note     string `json:"note,omitempty"`
}

// heroStepAllowance is what the chosen parent entries say about a step:
// how many it takes, and from which entry. Known is false when no chosen
// entry defines the number, and the step then behaves as it always did.
type heroStepAllowance struct {
	Count int
	Known bool
	By    string
	Note  string
}

// heroAllowance walks the step's CountFrom in order, so a later step whose
// chosen entry defines the number (a subclass) overrides an earlier one (its
// class). chosen returns the entry picked at a step, nil when none.
func heroAllowance(step *HeroStep, chosen func(stepKey string) *HeroChoice) heroStepAllowance {
	var out heroStepAllowance
	for _, cf := range step.CountFrom {
		ch := chosen(cf.Step)
		if ch == nil {
			continue
		}
		n, ok := ch.Properties[cf.Property].(float64)
		if !ok || n < 0 {
			continue
		}
		out = heroStepAllowance{Count: int(n), Known: true, By: ch.Name}
		if cf.Note != "" {
			out.Note, _ = ch.Properties[cf.Note].(string)
		}
	}
	return out
}

// heroNotUsed is the refusal for a pick on a step the chosen parent does not
// use, in the words a player reads.
func heroNotUsed(parentName, label string) error {
	article := "A"
	if r := []rune(strings.ToLower(strings.TrimSpace(parentName))); len(r) > 0 && strings.ContainsRune("aeiou", r[0]) {
		article = "An"
	}
	return apperror.NewBadRequest(fmt.Sprintf("%s %s doesn't use a %s", article, strings.TrimSpace(parentName), strings.ToLower(label)))
}

// HeroPlan is every step for one campaign, in the order the system declares
// its character fields.
type HeroPlan struct {
	SystemID   string     `json:"systemId,omitempty"`
	SystemName string     `json:"systemName"`
	Steps      []HeroStep `json:"steps"`
	// About is the creator's optional "About your hero" step, set only for
	// the new-hero creator: the hero's own words, never a pick.
	About []HeroAboutField `json:"about,omitempty"`
	// Practice marks the plan a practice hero is made from: every entry the
	// rules keep from this player is back in the lists, labelled, and no rule
	// locks or forces a step.
	Practice bool `json:"practice,omitempty"`
	// Tryout marks the plan a look-around visitor builds from: only what a
	// public reader may read, no rules, no reasons, nothing kept to a player.
	Tryout bool `json:"tryout,omitempty"`
	// CanPin says the viewer is on the Director team and sees the creator as
	// themselves, so it offers the pin control. The server checks again on
	// every pin; this only decides what is shown.
	CanPin bool `json:"canPin,omitempty"`
	// Numbers is how the hero's starting numbers come from the picks; nil
	// when the game system declares none.
	Numbers *HeroNumbers `json:"numbers,omitempty"`
	// Hides names entry properties the creator never prints, because only
	// its sums read them.
	Hides []string `json:"hides,omitempty"`
	// LevelAsks is what picking an entry makes the creator ask next: the
	// choices its level table asks at level 1, by step field key and then
	// entry name in lower case. Set only for the new-hero creator.
	LevelAsks map[string]map[string][]HeroLevelAsk `json:"levelAsks,omitempty"`
	// Build is set when the system asks for the hands-on look: the hero in the
	// middle, pieces dragged onto it. Nil keeps the steps.
	Build *HeroBuild `json:"build,omitempty"`
}

// HeroBuild is how the creator's hands-on look is dressed: the package widget
// that draws the sheet so far, and what each entry suggests, by step, entry and
// the step or grant kind it fills. Suggestions are only filled in on the page;
// every pick sent is checked like any other.
type HeroBuild struct {
	Sheet   string                                    `json:"sheet,omitempty"`
	Suggest map[string]map[string]map[string][]string `json:"suggest,omitempty"`
	// Icons is an icon for an entry without a picture, by step and entry.
	Icons map[string]map[string]string `json:"icons,omitempty"`
	// Picture is the class picture's field and pictures, when the system ships
	// them (hero_pictures.go).
	Picture *HeroBuildPictures `json:"picture,omitempty"`
}

// HeroBuildPictures is the picture each value of Field gives a hero.
type HeroBuildPictures struct {
	Field string                  `json:"field"`
	None  *HeroPicture            `json:"none,omitempty"`
	Of    map[string]*HeroPicture `json:"of,omitempty"`
}

// HeroPlanner supplies a campaign's creator steps. director says whether the
// viewer may see entries the Directors kept from players; userID lets a
// player see the entries kept to a character they play.
type HeroPlanner interface {
	HeroPlan(ctx context.Context, campaignID, userID string, director bool) (*HeroPlan, error)
}

// VisitorPlanner supplies the creator's steps for a look-around visitor: the
// list a new player with no rules of their own would be offered, built from
// what the public can read. Wired beside the HeroPlanner at the composition
// root; without it the try-out routes answer not found.
type VisitorPlanner interface {
	VisitorPlan(ctx context.Context, campaignID string) (*HeroPlan, error)
}

// HeroPick is what the creator sends for one step: the chosen entry's name
// and, when the entry has a list to buy from, the names bought.
type HeroPick struct {
	Name    string   `json:"name"`
	Options []string `json:"options,omitempty"`
}

// HeroRequest is the creator's finished hero.
type HeroRequest struct {
	Name  string              `json:"name"`
	Picks map[string]HeroPick `json:"picks"`
	// About is the "About your hero" step's boxes, by field key.
	About map[string]string `json:"about,omitempty"`
	// Characteristics is where the player put the picked entry's array, by
	// field key, fixed ones included; absent leaves them for the sheet.
	Characteristics map[string]int `json:"characteristics,omitempty"`
	// Raises is what another pick adds to those, by field key.
	Raises map[string]int `json:"raises,omitempty"`
	// LevelPicks answers the choices the class asks at level 1, by ask id.
	LevelPicks map[string][]string `json:"levelPicks,omitempty"`
	// GrantPicks answers the choices the picked entries leave open,
	// by "grant:<field>:<n>" (see addHeroGrants).
	GrantPicks map[string][]string `json:"grantPicks,omitempty"`
	// Dropped is what the player took off a hero opened in the creator, by
	// grant kind and stored value, so a swapped ability leaves its list.
	Dropped map[string][]string `json:"dropped,omitempty"`
	// Seen is the preload's mark of the hero as it was opened; Anyway saves
	// over a change made since.
	Seen   string `json:"seen,omitempty"`
	Anyway bool   `json:"anyway,omitempty"`
}

// heroAccess says whether the viewer may use the creator and, if so, whether
// the hero becomes theirs. Scribes and above make heroes for the table;
// a player may make their own when the owner switched on character claiming,
// the hero's page type is one players may claim, and they do not already own
// a character: one hero at a time, so a slip cannot fill the party list.
type heroAccess struct {
	Allowed bool
	ForSelf bool
	// HasHero marks a refusal whose one reason is that the player already
	// owns a hero, so the page can say so instead of "not allowed".
	HasHero bool
	// OwnHero is that hero, set by the handler for the link.
	OwnHero *Entity
}

func heroAccessFor(role campaigns.Role, claimingOn bool, target *EntityType, ownsCharacter bool) heroAccess {
	if target == nil {
		return heroAccess{}
	}
	if role >= campaigns.RoleScribe {
		return heroAccess{Allowed: true}
	}
	if role >= campaigns.RolePlayer && claimingOn && isClaimableType(target) {
		if ownsCharacter {
			return heroAccess{HasHero: true}
		}
		return heroAccess{Allowed: true, ForSelf: true}
	}
	return heroAccess{}
}

// refusalMessage is why the creator is closed to this viewer: one hero at a
// time when that is the reason, otherwise the campaign does not offer it.
func (a heroAccess) refusalMessage() string {
	if a.HasHero {
		return "you already have a hero in this campaign; players have one hero at a time"
	}
	return "you can't create a hero in this campaign"
}

// pickHeroType chooses the page type a new hero becomes, from the types the
// owner listed as characters (charTypeIDs, already resolved). It prefers the
// game system's character type, then the player-character type, then the
// first listed. A player's hero must be a type players may claim.
func pickHeroType(types []EntityType, charTypeIDs []int, claimableOnly bool) *EntityType {
	byID := make(map[int]*EntityType, len(types))
	for i := range types {
		byID[types[i].ID] = &types[i]
	}
	var listed []*EntityType
	for _, id := range charTypeIDs {
		if t := byID[id]; t != nil && t.Enabled && (!claimableOnly || isClaimableType(t)) {
			listed = append(listed, t)
		}
	}
	for _, t := range listed {
		if t.PresetCategory != nil && *t.PresetCategory == "character" {
			return t
		}
	}
	for _, t := range listed {
		if isPCType(*t) {
			return t
		}
	}
	if len(listed) > 0 {
		return listed[0]
	}
	return nil
}

// heroOptionsSuffix names the field that keeps what a hero bought from an
// entry's list, next to the field holding the entry: ancestry and
// ancestry_choices_json. A JSON array of names, like the system's other
// *_json text fields.
const heroOptionsSuffix = "_choices_json"

// heroBuyList finds the list an entry lets a hero buy from: the first
// property that is a list of named items with a numeric cost, with the budget
// in a numeric property ending in "_points". Without a budget nothing can be
// bought, and the creator only shows the list.
func heroBuyList(props map[string]any) (costs map[string]float64, budget float64, ok bool) {
	keys := sortedKeys(props)
	for _, k := range keys {
		if n, isNum := props[k].(float64); isNum && n > 0 && strings.HasSuffix(k, "_points") {
			budget = n
			break
		}
	}
	if budget == 0 {
		return nil, 0, false
	}
	for _, k := range keys {
		items, isList := props[k].([]any)
		if !isList || len(items) == 0 {
			continue
		}
		found := map[string]float64{}
		for _, it := range items {
			m, isObj := it.(map[string]any)
			name, _ := m["name"].(string)
			cost, hasCost := m["cost"].(float64)
			if !isObj || strings.TrimSpace(name) == "" || !hasCost || cost < 0 {
				found = nil
				break
			}
			found[strings.ToLower(strings.TrimSpace(name))] = cost
		}
		if found != nil {
			return found, budget, true
		}
	}
	return nil, 0, false
}

// heroPickResult is one step's pick after it has been checked against the
// plan: the entry it names (as the plan spells it) and the options bought.
type heroPickResult struct {
	choice *HeroChoice
	bought []string
	// choices is every pick of a multi step, in the order sent; choice is
	// its first. Nil for a single step.
	choices []*HeroChoice
}

// value is what the step's field stores: the entry's name, or a multi
// step's names joined.
func (r heroPickResult) value() string {
	if len(r.choices) == 0 {
		return r.choice.Name
	}
	names := make([]string, len(r.choices))
	for i, c := range r.choices {
		names[i] = c.Name
	}
	return strings.Join(names, heroMultiSeparator)
}

// resolveHeroPicks checks every pick against the plan and returns, by step
// key, the entry each names and the options bought from it, normalised to the
// plan's spelling. Unknown steps and entries, options the entry does not
// offer, duplicates and overspending are refused. A step sent with no name is
// skipped. Both the real hero and a practice hero are checked here, so the
// two cannot drift on what a valid pick is.
//
// An ask-first entry's options are checked only when checkAsked is set: the
// real hero never stores an ask-first pick, so what was bought beside it is
// dropped with it, while a practice hero stores the pick as it is.
func resolveHeroPicks(plan *HeroPlan, picks map[string]HeroPick, checkAsked bool) (map[string]heroPickResult, error) {
	steps := map[string]*HeroStep{}
	if plan != nil {
		for i := range plan.Steps {
			steps[plan.Steps[i].FieldKey] = &plan.Steps[i]
		}
	}
	// First every pick is matched to its entry, so a step's parent and count
	// can be read whatever order the picks arrive in. Steps without a parent
	// go first: two parents can list a child of the same name, and the
	// dependent pick must match the entry under the parent actually picked.
	found := make(map[string]*HeroChoice, len(picks))
	multi := map[string][]*HeroChoice{}
	match := func(step *HeroStep, name string, dependent bool) *HeroChoice {
		var choice *HeroChoice
		for i := range step.Choices {
			if !strings.EqualFold(step.Choices[i].Name, name) {
				continue
			}
			if choice == nil {
				choice = &step.Choices[i]
			}
			if p := found[step.Parent]; dependent && p != nil && strings.EqualFold(step.Choices[i].Parent, p.Name) {
				return &step.Choices[i]
			}
		}
		return choice
	}
	for _, dependent := range []bool{false, true} {
		for key, pick := range picks {
			step := steps[key]
			if step == nil {
				return nil, apperror.NewBadRequest("the creator has no step for " + key)
			}
			if (step.Parent != "") != dependent {
				continue
			}
			name := strings.TrimSpace(pick.Name)
			if name == "" {
				if len(pick.Options) > 0 {
					return nil, apperror.NewBadRequest("choose the " + strings.ToLower(step.Label) + " before its options")
				}
				continue
			}
			if step.Multi {
				if len(pick.Options) > 0 {
					return nil, apperror.NewBadRequest("the " + strings.ToLower(step.Label) + " has nothing to choose from")
				}
				seen := map[string]bool{}
				for _, n := range heroMultiNames(name) {
					c := match(step, n, dependent)
					if c == nil {
						return nil, apperror.NewBadRequest(fmt.Sprintf("%q is not on the %s list", n, strings.ToLower(step.Label)))
					}
					if seen[strings.ToLower(c.Name)] {
						return nil, apperror.NewBadRequest(fmt.Sprintf("%s is chosen twice", c.Name))
					}
					seen[strings.ToLower(c.Name)] = true
					multi[key] = append(multi[key], c)
				}
				found[key] = multi[key][0]
				continue
			}
			choice := match(step, name, dependent)
			if choice == nil {
				return nil, apperror.NewBadRequest(fmt.Sprintf("%q is not on the %s list", name, strings.ToLower(step.Label)))
			}
			found[key] = choice
		}
	}
	chosen := func(k string) *HeroChoice { return found[k] }
	out := make(map[string]heroPickResult, len(picks))
	for key, pick := range picks {
		choice := found[key]
		if choice == nil {
			continue
		}
		step := steps[key]
		if step.Multi {
			all := multi[key]
			if max := heroMultiMax(heroAllowance(step, chosen)); len(all) > max {
				return nil, apperror.NewBadRequest(fmt.Sprintf("choose up to %d for the %s", max, strings.ToLower(step.Label)))
			}
			for _, c := range all {
				if err := checkHeroStepFit(step, steps, c, chosen); err != nil {
					return nil, err
				}
				// An ask-first entry waits for a Director as a request that
				// fills the whole field, which would drop the other picks.
				if c.State == HeroChoiceStateAskFirst && len(all) > 1 && !checkAsked {
					return nil, apperror.NewBadRequest(fmt.Sprintf("%s needs your Director's yes first; choose it on its own and add the rest after", c.Name))
				}
			}
			out[key] = heroPickResult{choice: choice, choices: all}
			continue
		}
		if err := checkHeroStepFit(step, steps, choice, chosen); err != nil {
			return nil, err
		}
		res := heroPickResult{choice: choice}
		if len(pick.Options) > 0 && (checkAsked || choice.State != HeroChoiceStateAskFirst) {
			costs, budget, ok := heroBuyList(choice.Properties)
			if !ok {
				return nil, apperror.NewBadRequest(choice.Name + " has nothing to choose from")
			}
			seen := map[string]bool{}
			spent := 0.0
			res.bought = make([]string, 0, len(pick.Options))
			for _, o := range pick.Options {
				k := strings.ToLower(strings.TrimSpace(o))
				cost, known := costs[k]
				if !known || seen[k] {
					return nil, apperror.NewBadRequest(fmt.Sprintf("%q can't be chosen for %s", o, choice.Name))
				}
				seen[k] = true
				spent += cost
				res.bought = append(res.bought, strings.TrimSpace(o))
			}
			if spent > budget {
				return nil, apperror.NewBadRequest(fmt.Sprintf("those choices cost %g points; %s has %g", spent, choice.Name, budget))
			}
		}
		out[key] = res
	}
	return out, nil
}

// checkHeroStepFit refuses a pick the chosen parent does not allow: an entry
// of a dependent step must belong to the entry picked at its parent step
// (and the parent must be picked), and a step the chosen entries allow none
// of takes no pick.
func checkHeroStepFit(step *HeroStep, steps map[string]*HeroStep, choice *HeroChoice, chosen func(string) *HeroChoice) error {
	if step.Parent != "" {
		parent := chosen(step.Parent)
		if parent == nil {
			parentLabel := step.Parent
			if ps := steps[step.Parent]; ps != nil {
				parentLabel = ps.Label
			}
			return apperror.NewBadRequest(fmt.Sprintf("choose the %s before the %s", strings.ToLower(parentLabel), strings.ToLower(step.Label)))
		}
		if !heroParentHasEntries(step, parent.Name) {
			return heroNotUsed(parent.Name, step.Label)
		}
		if !strings.EqualFold(choice.Parent, parent.Name) {
			return apperror.NewBadRequest(fmt.Sprintf("%q is not a %s of %s", choice.Name, strings.ToLower(step.Label), parent.Name))
		}
		if choice.At > 1 {
			return apperror.NewBadRequest(fmt.Sprintf("%s picks the %s at level %d", parent.Name, strings.ToLower(step.Label), choice.At))
		}
	}
	if a := heroAllowance(step, chosen); a.Known && a.Count == 0 {
		return heroNotUsed(a.By, step.Label)
	}
	return nil
}

// heroParentHasEntries reports whether the dependent step offers anything
// for this parent entry. A parent with nothing listed (a class with no
// subclasses) leaves the step unasked rather than unfinished.
func heroParentHasEntries(step *HeroStep, parentName string) bool {
	for _, c := range step.Choices {
		if strings.EqualFold(c.Parent, parentName) {
			return true
		}
	}
	return false
}

// buildHeroFields checks every pick against the plan and returns the hero's
// fields: each step's field holds the chosen entry's name, as the sheet and
// the Foundry module expect, and bought options sit in the field beside it.
//
// A pick of an ask-first entry is not stored: it comes back in asks, to be
// recorded as a request once the hero exists. A step the rules require can't
// be skipped; when it is left with one entry that entry is filled in, so the
// hero never rests on the client having sent it.
func buildHeroFields(plan *HeroPlan, picks map[string]HeroPick) (fields map[string]any, asks []HeroAsk, err error) {
	return heroFieldsFrom(plan, picks, true)
}

// heroFieldsFrom is buildHeroFields; whole false leaves a required step that
// is still empty out, for a hero half made.
func heroFieldsFrom(plan *HeroPlan, picks map[string]HeroPick, whole bool) (fields map[string]any, asks []HeroAsk, err error) {
	resolved, err := resolveHeroPicks(plan, picks, false)
	if err != nil {
		return nil, nil, err
	}
	fields = map[string]any{}
	asked := map[string]bool{}
	for key, r := range resolved {
		if r.choice.State == HeroChoiceStateAskFirst {
			asks = append(asks, HeroAsk{FieldKey: key, EntryName: r.choice.Name})
			asked[key] = true
			continue
		}
		fields[key] = r.value()
		if len(r.bought) == 0 {
			continue
		}
		raw, err := json.Marshal(r.bought)
		if err != nil {
			return nil, nil, apperror.NewInternal(err)
		}
		fields[key+heroOptionsSuffix] = string(raw)
	}
	if plan != nil {
		for i := range plan.Steps {
			step := &plan.Steps[i]
			if step.Rules == nil || !step.Rules.Required || asked[step.FieldKey] {
				continue
			}
			if _, has := fields[step.FieldKey]; has {
				continue
			}
			if step.Rules.Prefilled != "" {
				fields[step.FieldKey] = step.Rules.Prefilled
				continue
			}
			if !whole {
				continue
			}
			return nil, nil, apperror.NewBadRequest(fmt.Sprintf("choose the %s; it can't be skipped", strings.ToLower(step.Label)))
		}
	}
	sort.Slice(asks, func(i, j int) bool { return asks[i].FieldKey < asks[j].FieldKey })
	return fields, asks, nil
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
