package encounters

import "context"

// PageDirectory is owned by this plugin and implemented in internal/app over
// the entities service, so encounters never imports another plugin.
type PageDirectory interface {
	// Access answers what the viewer may do with a page, using the page's
	// own rules. A page that is missing or in another campaign comes back
	// with Exists false.
	Access(ctx context.Context, campaignID, entityID string, v Viewer) (PageAccess, error)
	// Names returns the names of the pages among ids that are live pages of
	// campaignID the viewer may see, keyed by id. Every other id is absent.
	Names(ctx context.Context, campaignID string, ids []string, v Viewer) (map[string]string, error)
	// PickerTypes returns the page types the builder offers: heroes from
	// the campaign's character list, creatures from its creature types and
	// NPC list. Sub-types are included.
	PickerTypes(ctx context.Context, campaignID string) (PickerTypes, error)
	// Heroes lists the hero pages of typeIDs the viewer may see, by name:
	// a player has the page, it is marked playable, or it names a class or
	// hero choice. NPCs on the same types are left out.
	Heroes(ctx context.Context, campaignID string, typeIDs []int, v Viewer) ([]HeroPage, error)
	// Fields reads the named fields of the pages among ids the viewer may
	// see, as text, keyed by page id then field key. A field that is empty
	// or unset is absent; so is a page the viewer may not see.
	Fields(ctx context.Context, campaignID string, ids, keys []string, v Viewer) (map[string]map[string]string, error)
}

// HeroPage is one page the hero picker offers.
type HeroPage struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PickerTypes is which page types the builder's pickers search, and the
// game system's stat blocks for creature pages.
type PickerTypes struct {
	Heroes     []int
	Creatures  []int
	StatBlocks []StatBlock
	// Fight is the game system's rules for running a fight; nil for the
	// typed-initiative list.
	Fight *FightRules
	// Practice is what the game system lets a practice fight use; nil for
	// nothing beyond the fight itself.
	Practice *PracticeRules
	// Conditions are the game system's condition names, offered as a
	// practice drawer's suggestions (the Fight tab gets them from its mount).
	Conditions []string
}

// PracticeRules is the game system's fight_practice block, copied from its
// package.
type PracticeRules struct {
	// PrivateRolls are the stat block widgets that roll only for the viewer
	// when mounted in a practice. No other stat block is mounted there.
	PrivateRolls []string
	// HeroView is the widget that draws a hero in a practice line; empty for
	// none. HeroTypes are the hero page types it draws.
	HeroView  string
	HeroTypes []int
	// HeroStamina and HeroStaminaNow are the hero fields a practice line's
	// Stamina is filled from.
	HeroStamina, HeroStaminaNow string
	// SystemID is the game system the widgets belong to.
	SystemID string
}

// FightRules is how the game system runs a fight on the Fight tab, copied
// from its package. Encounters keeps its own type so it never imports the
// systems package.
type FightRules struct {
	// Sides makes the two sides take turns, each line marked when it acts.
	Sides bool
	// Director and Party are the two sides' pools; nil for none.
	Director *FightPool
	Party    *FightPool
	// Stamina is the creature field holding a copy's full number.
	Stamina string
	// Organization is the creature field read for Squads, Villains and
	// TwoTurns.
	Organization   string
	Squads         []string
	Villains       []string
	VillainActions int
	// TwoTurns are the organizations that take two turns a round.
	TwoTurns []string
	// Award labels the end-of-fight control that adds a win to each hero
	// in it ("Award a victory"); empty for none.
	Award string
}

// FightPool is one side's resource: its label, where it starts and whether
// it grows each round.
type FightPool struct {
	Label string
	// StartHeroes starts it at the number of heroes; AverageOf, when set,
	// at the heroes' average of that field, rounded down. Neither is 0.
	StartHeroes bool
	AverageOf   string
	// GrowHeroesPlusRound adds the heroes plus the round number at the
	// start of every round, the first included.
	GrowHeroesPlusRound bool
	// Max is the most it holds, 0 for no limit.
	Max int
	// Lasts carries it from fight to fight for the whole campaign.
	Lasts bool
}

// limit is the most the pool may hold.
func (p *FightPool) limit() int {
	if p.Max > 0 {
		return min(p.Max, MaxPool)
	}
	return MaxPool
}

// StatBlock is a game-system widget that draws a creature's stat block, and
// the page types it draws for. A creature row folds it out in place; a page
// of no listed type folds out its own fields instead.
type StatBlock struct {
	Widget   string `json:"widget"`
	SystemID string `json:"systemId"`
	TypeIDs  []int  `json:"typeIds"`
	// Practice is set on a practice's stat blocks: the fold mounts the widget
	// marked as a practice, and only widgets that roll privately are sent.
	Practice bool `json:"practice,omitempty"`
}

// PageAccess is one viewer's standing on one page.
type PageAccess struct {
	Exists  bool
	CanView bool
	CanEdit bool
}

// ResultDirectory is how an encounter reads the tests that pick its
// versions. It is implemented in internal/app over the Tests block, so
// encounters never imports that plugin; it is nil when the Tests block is
// unavailable, and every pick then reads as unknown.
type ResultDirectory interface {
	// Outcomes returns, for the tests among ids the viewer may see, their
	// name, results (id to label) and recorded result id, keyed by id.
	Outcomes(ctx context.Context, campaignID string, ids []string, v Viewer) (map[string]TestOutcome, error)
}

// TestOutcome is one test as a version's pick needs it.
type TestOutcome struct {
	Name     string
	Results  map[string]string
	Recorded string
}

// SceneDirectory is what a scene needs beyond pages: the campaign's players,
// whether a player may open a page, and un-hiding an NPC or creature page.
// It is implemented in internal/app; while it is nil a scene can show notes
// to everyone but nothing that needs a page or a player.
type SceneDirectory interface {
	// Players lists the campaign's members who play (not the DM team).
	Players(ctx context.Context, campaignID string) ([]Player, error)
	// PlayerCanView reports whether a player may open the page. userID ""
	// asks about a player with no access granted to them by name.
	PlayerCanView(ctx context.Context, campaignID, entityID, userID string) (bool, error)
	// Reveal un-hides an NPC or creature page of the campaign and returns
	// its name; any other page is not found.
	Reveal(ctx context.Context, campaignID, entityID string) (string, error)
	// PlayersHere counts the players with one of the campaign's pages open.
	PlayersHere(ctx context.Context, campaignID string) (int, error)
}

// MonsterDirectory is what the campaign's Foundry world last said of its own
// monsters. It is implemented in internal/app; while it is nil no monster is
// known, and a creature typed by name has no figures.
type MonsterDirectory interface {
	// Monsters returns the monster Foundry would place for each name, keyed
	// by the name in lower case, and the one each creature page is matched
	// to, keyed by the page's ID. One it does not have is absent; a match
	// only suggested doesn't count.
	Monsters(ctx context.Context, campaignID string, names, pageIDs []string) (map[string]MonsterFigures, error)
}

// MonsterFigures is what a game system's encounter budget needs of one of
// Foundry's monsters, in the system's own words; empty when it has no such
// figure.
type MonsterFigures struct {
	Level        string `json:"level"`
	Organization string `json:"organization"`
	EV           string `json:"ev"`
}
