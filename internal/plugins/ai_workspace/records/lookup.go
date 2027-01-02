package records

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/aiexport"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/importer"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/systems"
	"github.com/keyxmakerx/chronicle/internal/widgets/relations"
	"github.com/keyxmakerx/chronicle/internal/widgets/tags"

	"gopkg.in/yaml.v3"
)

// KindLookup is the front-matter kind of a read-only question an AI asks
// Chronicle ("which events fall in Deepwinter?"). Lookups never reach a
// Kind: they are answered, not reviewed, and nothing is written.
const KindLookup = "lookup"

// Answers are size-capped so a lookup can never paste the whole world back:
// each answer, all answers together, and the lines in one list.
const (
	maxLookups      = 20
	maxAnswerBytes  = aiplug.MaxAnswerBytes
	maxAnswersBytes = 120 * 1024
	maxAnswerLines  = aiplug.MaxAnswerLines
	maxPagesWalk    = 50 // pages of 100, as the AI export walks them
)

// PagesAPI lists campaign pages as a viewer of the given role sees them
// (entities.EntityService).
type PagesAPI interface {
	entities.LayoutAudience
	List(ctx context.Context, campaignID string, typeID int, role int, userID string, opts entities.ListOptions) ([]entities.Entity, int, error)
	GetEntityTypes(ctx context.Context, campaignID string) ([]entities.EntityType, error)
}

// CompanionsAPI reads which pages are companions tied to a hero
// (entities.CompanionService): every tie, companion id to hero id.
type CompanionsAPI interface {
	CompanionLinks(ctx context.Context, campaignID string) (map[string]string, error)
}

// AliasesAPI reads a page's other names (entities.EntityService).
type AliasesAPI interface {
	GetAliases(ctx context.Context, entityID string) ([]entities.EntityAlias, error)
}

// PageLayoutsAPI is a campaign's named page layouts and the layout each page
// chose (entities.PageLayoutService).
type PageLayoutsAPI interface {
	ForCampaign(ctx context.Context, campaignID string) map[int]entities.PageLayouts
	PageKeys(ctx context.Context, campaignID string) map[string]string
}

// SystemEntry is one game-system pick-list entry (an ancestry, a kit…).
// Status is "" for an accepted entry, or "draft"/"sent" for a player's entry
// no Director has accepted, which only a Director's lookup lists.
// Border and Colour are the card border and colour the entry names, empty when
// it names no border in the library.
type SystemEntry struct {
	Name, Slug, Source, Summary, Status, Border, Colour string
	// Mark is what the campaign's hero-choice rules make the entry for every
	// player (systems.RuleNotOffered and the rest, or "left_out" when a short
	// list leaves it off); "" when it is open. Only a Director's lookup
	// fills the marks, so an AI that reads what players see never learns
	// what a Director took off the list.
	Mark       string
	MarkReason string
	// MarkFromGroup says the mark is the one on every entry of its source.
	MarkFromGroup bool
	// PlayerMarks counts the marks on the entry for single players.
	PlayerMarks int
}

// SystemEntriesAPI lists the campaign system's entries for one character
// field, package and campaign-made alike. director includes entries kept
// from players.
type SystemEntriesAPI interface {
	Entries(ctx context.Context, campaignID, field string, director bool) (system string, list []SystemEntry, err error)
	// Fields lists the character fields that have entries to pick from, which
	// are the keys `entry:` and `field:` take.
	Fields(ctx context.Context, campaignID string, director bool) (system string, fields []SystemEntryField, err error)
}

// SystemEntryField is one character field with pick-list entries.
type SystemEntryField struct {
	Key, Label string
	Count      int
}

// PartyAPI is the party as the DM Screen shows it, plus the next game night.
type PartyAPI interface {
	Party(ctx context.Context, campaignID string, a Actor) (Party, error)
}

// Party is the claimed player characters right now.
type Party struct {
	Heroes []PartyHero
	Night  *PartyNight
}

// PartyHero is one claimed character with the meters its system declares.
type PartyHero struct {
	ID, Name, Player, Subtitle string
	// Level is "" when the sheet has none.
	Level      string
	Meters     []PartyMeter
	Conditions []string
}

// PartyMeter is one number on a hero; Max is "" when it has none.
type PartyMeter struct{ Label, Current, Max string }

// PartyNight is the next game night and each player's answer, keyed by the
// player's name ("yes", "maybe", "no", or "" for no answer yet).
type PartyNight struct {
	Name, When string
	Answers    map[string]string
}

// Lookups answers `kind: lookup` blocks. Every answer is read as the Actor
// sees it, so the caller picks the privacy: Safe passes a player-role Actor
// (as the export does), which drops hidden pages, events, pins, tables and
// Director-only entries. Notes are what the Actor can open in the Journal,
// and never in Safe. Any service may be nil; its lookups then say so.
type Lookups struct {
	Tables  RollTablesAPI
	Maps    MapsAPI
	Pages   PagesAPI
	Rels    RelationsAPI
	Notes   NotesAPI
	Journal JournalAPI
	// NoteAccess says which shared notes the AI may change, so a shared
	// note's answer can say so. Nil reads every shared note as read-only.
	NoteAccess NoteAccessAPI
	Rules      *HouseRuleKind
	Entries    SystemEntriesAPI
	Party      PartyAPI
	// Tags answers the tag lookups and shows each page's tags; nil leaves
	// them out.
	Tags TagsAPI
	// Hexes adds a hex map's hexes to its `pins` answer; nil leaves them out.
	Hexes HexMapAPI
	// Roads adds a map's roads to its `pins` answer; nil leaves them out.
	Roads RoadAPI
	// Plugged are the lookups features register themselves (aiplug),
	// answered after the built-in ones; a `what:` both know is the
	// built-in one's.
	Plugged []aiplug.Lookup
	// PageMaps adds a page's map lines to the `page` answer; nil leaves
	// them out.
	PageMaps PageMapsAPI
	// Kinds answers `what: format` with a kind's own doc.
	Kinds *Registry
	// Folders names the sidebar folders so pages show which one holds them;
	// nil leaves folders out.
	Folders aiexport.FolderNamer
	// FolderTree answers `what: folders`, adds every folder to a Director's
	// page index and names the category of a folder a page sits in when it
	// is not the page's own; nil says folders can't be looked up.
	FolderTree FoldersAPI
	// Aliases adds a page's other names to the `page` answer; nil leaves
	// them out.
	Aliases AliasesAPI
	// Companions adds "Companion of" and "Companions" lines to a page; nil
	// leaves them out.
	Companions CompanionsAPI
	// Quests adds a page's quest notice and notice boards to the `page`
	// answer for a Director; nil leaves them out.
	Quests QuestsAPI
	// Layouts names the layout each page wears, for a Director, where its
	// category has more than one; nil leaves layouts out.
	Layouts PageLayoutsAPI
	// Menu gives the owner's AI the sidebar menu's category order; nil
	// leaves it out.
	Menu MenuAPI
	// Encounters answers `what: encounters`; Tests `what: tests`; Monsters
	// `what: foundry-monsters`. Each nil says it can't be looked up.
	Encounters EncountersAPI
	Tests      TestsAPI
	Monsters   FoundryMonstersAPI
	// Trackers answers `what: trackers`; nil says it can't be looked up.
	Trackers TrackersAPI
	// Waiting answers `what: waiting`: what waits on a Director's review.
	// Nil says it can't be looked up.
	Waiting WaitingAPI
	// Scenes answers `what: scenes` from what Foundry last reported; nil
	// says it can't be looked up.
	Scenes FoundryScenesAPI
	// Looks answers `what: crafting`'s item looks and adds a page's look to
	// the `page` answer; nil says looks can't be looked up.
	Looks ItemLooksAPI
	// Crafting answers the rest of `what: crafting`; nil says crafting
	// can't be looked up.
	Crafting CraftingAPI
	// Shops adds a shop's room and storefront to the `stock` answer, as
	// blocks; nil leaves them out.
	Shops ShopLooksAPI
	// Copies adds what a character's remembered copies are (fine, marked,
	// enchanted, who made them) to the `inventory` and `players` answers;
	// nil leaves every count plain.
	Copies CopiesAPI
	// Pay says whether the campaign's heroes pay by Wealth, so the `stock`
	// answer names a price as the Wealth level it is; nil reads coins.
	Pay ShopPayAPI
	// Homes answers `what: home`, for the campaign's owner only; nil says it
	// can't be looked up.
	Homes *HomeKind
	// Now is the clock for answers that say how old something is; nil reads
	// the real one. Tests set it so an age doesn't drift.
	Now func() time.Time
}

// now is the lookup's clock.
func (run *lookupRun) now() time.Time {
	if run.l.Now != nil {
		return run.l.Now()
	}
	return time.Now()
}

// ShopShelfAPI is today's shelf of a shop, which a ShopLooksAPI may also
// offer: goods flagged `today` turn up on only some days.
type ShopShelfAPI interface {
	// Shelf is the shop's shelf as a may see it, or nil when the campaign
	// can't work one out.
	Shelf(ctx context.Context, campaignID, shopID string, a Actor) (*ShopShelf, error)
}

// ShopShelf is one shop's shelf today, keyed by "sells" relation id.
type ShopShelf struct {
	Places      int // how many places change at dawn
	HoursToDawn int // -1 when there is no calendar the viewer may see
	Pool, Today map[int]bool
}

// CopiesAPI reads the Armory's remembered copies of what a character
// carries, as a may see them. Implemented in internal/app.
type CopiesAPI interface {
	// Remembered says, per item id, what the character's remembered copies
	// of it are, in words ("1 Fine, Moonlit (Made by Orrin, 3 Frostmoot)").
	// An item with only plain copies is absent; a character the Armory
	// doesn't keep, or a may not look at, gives an empty map.
	Remembered(ctx context.Context, campaignID string, a Actor, characterID string) (map[string]string, error)
}

// remembered is Copies.Remembered for one character, empty when it can't be
// read: the count is still worth answering without it.
func (run *lookupRun) remembered(characterID string) map[string]string {
	if run.l.Copies == nil {
		return nil
	}
	m, err := run.l.Copies.Remembered(run.ctx, run.campaignID, run.a, characterID)
	if err != nil {
		return nil
	}
	return m
}

// shelf is the shop's shelf today, or nil when there is none to read.
func (run *lookupRun) shelf(e *entities.Entity) *ShopShelf {
	sh, ok := run.l.Shops.(ShopShelfAPI)
	if !ok || e.TypeSlug != "shop" {
		return nil
	}
	v, err := sh.Shelf(run.ctx, run.campaignID, e.ID, run.a)
	if err != nil {
		return nil
	}
	return v
}

// shelfHead says how today's shelf works, above the stock list.
func shelfHead(s *ShopShelf) string {
	w := fmt.Sprintf("Today's shelf: goods marked \"some days\" turn up on only some days, %d of them at a time, and change at dawn", s.Places)
	if s.HoursToDawn >= 0 {
		w += fmt.Sprintf(" (in %d hours)", s.HoursToDawn)
	}
	return w + ". Players can buy only the ones out today. In a `shop-stock` block, `today: true` makes a good one of these, `today: false` sells it every day.\n\n"
}

// shelfNote is a stock line's place on today's shelf, or "" for a good sold
// every day.
func shelfNote(s *ShopShelf, relationID int) string {
	switch {
	case s == nil || !s.Pool[relationID]:
		return ""
	case s.Today[relationID]:
		return " · some days: out today"
	default:
		return " · some days: not out today"
	}
}

// copiesNote is an inventory line's remembered copies, " — remembered: …",
// or "".
func copiesNote(rem map[string]string, itemID string) string {
	if w := rem[itemID]; w != "" {
		return " — remembered: " + w
	}
	return ""
}

// LookupAnswer is one lookup's result: the chip shown on screen and the
// markdown handed back to the AI. Error replaces Text when it failed.
type LookupAnswer struct {
	Chip  string
	Text  string
	Error string
}

// lookupWhats is every `what:` a lookup may ask, in the prompt's order, with
// its keys for the prompt's description.
var lookupWhats = []struct{ what, keys, brief string }{
	{"pages", "optional `type` (e.g. Character), `tag` (a tag's name) and `missing` (picture, token, portrait or art)", "page names with their tags, by type or tag; with `missing`, only pages without that art, each saying what art it has (token and portrait only count on pages whose sheet takes a token)"},
	{"folders", "optional `category` (one category's name)", "each category's sidebar folders as a nested tree, empty ones included, with how many pages each holds: the names a `folder` block and a page's `folder:` take"},
	{"tags", "none", "every tag with how many pages carry it, colour and whether it is Directors only"},
	{"search", "`query` (words to find), optional `type` (a kind of page)", "the pages whose name, other names or text hold the words, with a short quote from each, as far as you can see them; `piece` steps to the next hits"},
	{"page", "`name`", "one page: its text, tags and links, whether it has a picture, cover, token (still or moving) and framed portrait, its item look, and for a Director its quest notice and notice boards"},
	{"table", "optional `name`", "rolling tables, or one table's entries"},
	{"pins", "optional `map`, and `rows` (like 0-19) for part of a big hex map", "maps, or one map's pins and, on a hex map, its hexes"},
	{"hex-tiles", "optional `land` (one kind of land, like forest)", "the tiles each kind of land offers on a hex map, by name: a `hex-map` land line takes one in quotes to paint that tile"},
	{"scenes", "optional `name` (part of a scene's name or folder)", "the scenes in the campaign's Foundry world, as Foundry last reported them, which says which maps already exist there (owner and co-DM only)"},
	{"stock", "`shop`", "what a shop sells, with its room and storefront as blocks"},
	{"inventory", "`character`", "what a character carries"},
	{"notes", "none", "my Journal notes, my jots on pages and the notes other members shared with me (game night entries among them): titles, folders, nights and who they are shared with, then my Journal folders"},
	{"note", "`name` (its title); optional `page` (for a jot), `by` (the writer), `folder`, `night` and `pick` (newest or oldest) when titles repeat", "one note's full text"},
	{"house-rules", "optional `name` (one chapter's title)", "the house-rules chapters, whole while they fit in one answer; a longer rulebook lists every title, and `name` reads any one chapter"},
	{"system-entries", "optional `field` (e.g. ancestry, kit, race) and `name` (part of an entry's name)", "the game system's entries for a character field, narrowed to those whose name holds `name`; without `field`, the fields that have entries"},
	{"encounters", "optional `page`", "the fights planned on pages, written as encounter blocks, with the version that plays now, any creature Foundry can't place and the creatures' EV added up, from their pages or from Foundry (owner and co-DM only)"},
	{"tests", "optional `page`", "the montages and other tests on pages, their results and the one recorded, which pick encounter versions (owner and co-DM only)"},
	{"trackers", "optional `page`", "the counters, steps and clocks kept on pages, hidden ones included: each one's value, what it means now and its latest changes (owner and co-DM only)"},
	{"foundry-monsters", "optional `name` (part of a name), `level` and `role`", "the monsters Foundry can place: its world's actors and its compendiums', with level, role and EV (owner and co-DM only)"},
	{"waiting", "optional `older` (days back to start from, like 7)", "what is waiting for a Director's review: the changes this AI asked for (and every answer the owner gave in the last 7 days, newest first; `older: 7` pages to the 7 days before), entries players wrote and handed in, and players' stash moves and requests to buy (owner and co-DM only)"},
	{"crafting", "optional `part` (recipes, materials, drops, benches or looks) and `name` (one recipe, material, bench or page)", "crafting: the system's rules, every recipe, material (with the pages that drop it and the recipes that use it), drop list, the spoils tray, heroes' projects and benches; a `part` writes that part as blocks to send back changed, and `looks` lists every item look. A connection that sees what players see reads the recipe book"},
	{"players", "none", "each player's character right now: level and class, meters, conditions, what they carry, and whether they are coming to the next game night"},
	{"home", "optional `audience` (everyone, players, scribes, directors or guests)", "the home page each audience sees, written as `home` blocks to send back changed: its rows, columns and blocks, the words in its Text, Table agreement and Making a hero blocks and its Where we play address; says which audiences use the Everyone home instead of their own and which are arranged in Customize and can't be written back (owner only)"},
	{lookupWhatFormat, "`block`, the kind to explain (e.g. `block: calendar`)", "how to write one kind of block: every key, the rules and an example"},
}

// LookupDoc is the prompt's description of lookup blocks: the built-in
// ones, with the plugged ones before `format`, which closes the list.
func (l *Lookups) LookupDoc() string {
	var b strings.Builder
	for _, w := range lookupWhats {
		if w.what == lookupWhatFormat {
			for _, p := range l.plugged() {
				in := p.LookupInfo()
				fmt.Fprintf(&b, "- `what: %s`: %s. Keys: %s.\n", in.What, in.Brief, in.Keys)
			}
		}
		fmt.Fprintf(&b, "- `what: %s`: %s. Keys: %s.\n", w.what, w.brief, w.keys)
	}
	return b.String()
}

// plugged is the registered lookups; none on a nil Lookups.
func (l *Lookups) plugged() []aiplug.Lookup {
	if l == nil {
		return nil
	}
	return l.Plugged
}

// WorldToday is the in-world date for the prompt's opening line, from the
// first plugged lookup that knows one (aiplug.Dated); "" without one.
func (l *Lookups) WorldToday(ctx context.Context, campaignID string, a Actor) string {
	for _, p := range l.plugged() {
		if d, ok := p.(aiplug.Dated); ok {
			if s := d.WorldToday(ctx, campaignID, a); s != "" {
				return s
			}
		}
	}
	return ""
}

// pluggedFor is the registered lookup answering what, or nil.
func (l *Lookups) pluggedFor(what string) aiplug.Lookup {
	for _, p := range l.plugged() {
		in := p.LookupInfo()
		if normKind(in.What) == what {
			return p
		}
		for _, a := range in.Aliases {
			if normKind(a) == what {
				return p
			}
		}
	}
	return nil
}

// lookupRun carries one paste's answers, caching the page walk they share.
type lookupRun struct {
	l          *Lookups
	ctx        context.Context
	campaignID string
	a          Actor
	pages      []entities.Entity
	pagesErr   error
	pagesRead  bool
	// pagesCut is true when the walk stopped at maxPagesWalk with pages
	// left; answers that read pages then say so.
	pagesCut bool
	// The Journal, read once per paste (journal.go).
	journalNotes []JournalNote
	journalErr   error
	journalRead  bool
	// editable caches, per writer, whether their shared notes may change.
	editable map[string]NoteWriter
	access   *NoteAccess
	// layouts caches layoutNames.
	layouts     map[string]string
	layoutsRead bool
	// monsters caches foundryReport.
	monsters     FoundryMonsterReport
	monstersRead bool
	// piece is the piece of a long answer or list the current lookup asked
	// for (1 by default); linesPaged is set when a list already cut itself
	// to that piece, so the byte cap does not cut it a second time.
	piece      int
	linesPaged bool
}

// Answer answers each lookup in order. A failing lookup gets an Error and
// the rest still run; answers past the total cap are refused, not cut.
func (l *Lookups) Answer(ctx context.Context, campaignID string, a Actor, recs []Record) []LookupAnswer {
	run := &lookupRun{l: l, ctx: ctx, campaignID: campaignID, a: a}
	out := make([]LookupAnswer, 0, len(recs))
	total := 0
	for i, r := range recs {
		what := normKind(r.Str("what"))
		if i >= maxLookups {
			out = append(out, LookupAnswer{Chip: oneLine(what, 80), Error: fmt.Sprintf("only %d lookups are answered at once; ask again for the rest", maxLookups)})
			continue
		}
		piece, perr := readPiece(r)
		run.piece, run.linesPaged = piece, false
		var ans LookupAnswer
		if perr != nil {
			ans = LookupAnswer{Chip: oneLine(what, 80), Error: planError(perr)}
		} else {
			ans = run.one(what, r)
		}
		ans.Chip = oneLine(ans.Chip, 80)
		ans.Error = oneLine(ans.Error, 300)
		if ans.Error == "" && run.pagesCut && ans.Text != "" {
			ans.Text += fmt.Sprintf("\n(Only the first %d pages were read; this answer may miss some.)\n", maxPagesWalk*100)
		}
		if ans.Error == "" && !run.linesPaged {
			// A long answer is stepped through by `piece`, never cut off
			// with the rest out of reach.
			paged, err := pageAnswer(ans.Text, piece)
			if err != nil {
				ans.Text, ans.Error = "", oneLine(planError(err), 300)
			} else {
				ans.Text = paged
			}
		}
		if ans.Error == "" {
			ans.Text = capText(ans.Text, maxAnswerBytes)
			if total+len(ans.Text) > maxAnswersBytes {
				ans = LookupAnswer{Chip: ans.Chip, Error: "the answers are already long; ask for this one on its own"}
			}
			total += len(ans.Text)
		}
		out = append(out, ans)
	}
	return out
}

// Markdown joins the answers into the text the operator copies back.
func Markdown(ans []LookupAnswer) string {
	var b strings.Builder
	for _, a := range ans {
		if a.Error != "" {
			fmt.Fprintf(&b, "## %s\n\nNot answered: %s.\n\n", a.Chip, strings.TrimRight(a.Error, "."))
			continue
		}
		b.WriteString(strings.TrimSpace(a.Text))
		b.WriteString("\n\n")
	}
	return strings.TrimSpace(b.String()) + "\n"
}

func (run *lookupRun) one(what string, r Record) LookupAnswer {
	var ans LookupAnswer
	var err error
	switch what {
	case "pages":
		ans, err = run.pagesIndex(r.Str("type"), r.Str("tag"), r.Str("missing"))
	case "folders", "folder":
		ans, err = run.foldersLookup(firstNonEmpty(r.Str("category"), r.Str("type"), r.Name))
	case "search", "find":
		ans, err = run.search(firstNonEmpty(r.Str("query"), r.Name), r.Str("type"))
	case "page":
		ans, err = run.page(firstNonEmpty(r.Name, r.Str("page")))
	case "picture":
		ans, err = run.picture(firstNonEmpty(r.Name, r.Str("page")), r.Str("which"))
	case "table", "tables":
		ans, err = run.table(r.Name)
	case "pins", "map", "maps":
		ans, err = run.pins(firstNonEmpty(r.Str("map"), r.Name), r.Str("rows"))
	case "hex-tiles", "tiles", "hex-pieces":
		ans, err = run.hexTiles(firstNonEmpty(r.Str("land"), r.Name))
	case "scenes", "scene", "foundry-scenes":
		ans, err = run.scenes(firstNonEmpty(r.Name, r.Str("scene")))
	case "stock", "shop":
		ans, err = run.links(firstNonEmpty(r.Str("shop"), r.Name), "sells", "Stock")
	case "inventory":
		ans, err = run.links(firstNonEmpty(r.Str("character"), r.Name), "Has Item", "Inventory")
	case "notes":
		ans, err = run.notes()
	case "note":
		ans, err = run.note(r)
	case "house-rules", "house-rule":
		ans, err = run.houseRules(firstNonEmpty(r.Name, r.Str("chapter")))
	case "system-entries", "entries":
		ans, err = run.systemEntries(firstNonEmpty(r.Str("field"), r.Str("category")), r.Name)
	case "tags":
		ans, err = run.tagsLookup()
	case "encounters", "encounter":
		ans, err = run.encountersLookup(firstNonEmpty(r.Str("page"), r.Name))
	case "tests", "test":
		ans, err = run.testsLookup(firstNonEmpty(r.Str("page"), r.Name))
	case "trackers", "tracker", "counters", "clocks":
		ans, err = run.trackersLookup(firstNonEmpty(r.Str("page"), r.Name))
	case "foundry-monsters", "monsters", "foundry-monster":
		ans, err = run.foundryMonsters(r)
	case "waiting", "pending", "queue", "review":
		ans, err = run.waiting(r)
	case "players", "party":
		ans, err = run.players()
	case "home", "homes", "home-page", "home-pages":
		ans, err = run.home(r.Str("audience"))
	case "crafting", "recipes", "materials", "drops", "drop-lists", "benches", "item-looks", "looks":
		part := r.Str("part")
		switch what {
		case "recipes", "materials", "drops", "benches", "looks":
			part = what
		case "drop-lists":
			part = "drops"
		case "item-looks":
			part = "looks"
		}
		ans, err = run.crafting(part, firstNonEmpty(r.Name, r.Str("recipe"), r.Str("page"), r.Str("bench")))
	case lookupWhatFormat, "formats", "how-to":
		ans, err = run.format(firstNonEmpty(r.Str("block"), r.Name))
	case "":
		return LookupAnswer{Chip: "Lookup", Error: "it needs `what:`"}
	default:
		p := run.l.pluggedFor(what)
		if p == nil {
			return LookupAnswer{Chip: what, Error: fmt.Sprintf("`what: %s` is not something Chronicle can look up", what)}
		}
		if _, ok := p.(aiplug.Pieced); ok {
			run.linesPaged = true
		}
		ans.Chip, ans.Text, err = p.Answer(run.ctx, run.campaignID, run.a, r)
	}
	if err != nil {
		if ans.Chip == "" {
			ans.Chip = what
		}
		ans.Error = planError(err)
		ans.Text = ""
	}
	return ans
}

// director reports whether answers may include what players can't see.
func (run *lookupRun) director() bool { return run.a.CanAuthorDmOnly() }

// visiblePages walks every page the Actor can see, once per paste.
func (run *lookupRun) visiblePages() ([]entities.Entity, error) {
	if run.pagesRead {
		return run.pages, run.pagesErr
	}
	run.pagesRead = true
	if run.l.Pages == nil {
		run.pagesErr = badRequestf("pages can't be looked up on this server")
		return nil, run.pagesErr
	}
	seen := map[string]bool{}
	for p := 1; p <= maxPagesWalk; p++ {
		ents, _, err := run.l.Pages.List(run.ctx, run.campaignID, 0, run.a.Role, run.a.UserID, entities.ListOptions{Page: p, PerPage: 100})
		if err != nil {
			run.pagesErr = err
			return nil, err
		}
		added := 0
		for _, e := range ents {
			if seen[e.ID] || e.CampaignID != run.campaignID {
				continue
			}
			seen[e.ID] = true
			run.pages = append(run.pages, e)
			added++
		}
		if len(ents) < 100 || added == 0 {
			break
		}
		if p == maxPagesWalk {
			run.pagesCut = true
		}
	}
	return run.pages, nil
}

// findPage is the visible page called name, or a refusal that does not say
// whether a hidden one exists.
func (run *lookupRun) findPage(name string) (*entities.Entity, error) {
	if strings.TrimSpace(name) == "" {
		return nil, badRequestf("it needs the page's name")
	}
	pages, err := run.visiblePages()
	if err != nil {
		return nil, err
	}
	slug := entities.Slugify(name)
	for i := range pages {
		if sameName(pages[i].Name, name) || pages[i].Slug == slug {
			return &pages[i], nil
		}
	}
	return nil, badRequestf("no page called %s", quote(name))
}

// parentNames maps every visible page id to its name, so a parent is only
// ever named when the Actor can see it.
func (run *lookupRun) parentNames() map[string]string {
	pages, _ := run.visiblePages()
	names := make(map[string]string, len(pages))
	for _, p := range pages {
		names[p.ID] = p.Name
	}
	return names
}

// folderNames maps folder ids to names; empty when folders are not wired.
func (run *lookupRun) folderNames() map[string]string {
	if run.l.Folders == nil {
		return nil
	}
	names, err := run.l.Folders.FolderNames(run.ctx, run.campaignID)
	if err != nil {
		return nil
	}
	return names
}

// withParent labels a page "Name (in Parent)" when its parent is visible, or
// "Name (in folder Gods)" when it is filed in a folder. A folder of another
// category reads "in folder Gods of Lore" when its category is known, since
// a folder block must name the folder's own category, not the page's.
func withParent(p entities.Entity, names map[string]string, folders map[string]folderPlace) string {
	if p.ParentID != nil {
		if parent := names[*p.ParentID]; parent != "" {
			return p.Name + " (in " + parent + ")"
		}
	}
	if p.ParentNodeID != nil {
		if f := folders[*p.ParentNodeID]; f.name != "" {
			if f.category != "" && f.categoryID != p.EntityTypeID {
				return p.Name + " (in folder " + f.name + " of " + f.category + ")"
			}
			return p.Name + " (in folder " + f.name + ")"
		}
	}
	return p.Name
}

// layoutNames maps each visible page whose category has named layouts to
// the name of the one it wears. Only a Director gets them: layout names are
// the Director's own words, and players never see which layout a page wears.
func (run *lookupRun) layoutNames() map[string]string {
	if run.layoutsRead {
		return run.layouts
	}
	run.layoutsRead = true
	if run.l.Layouts == nil || run.l.Pages == nil || !run.director() {
		return nil
	}
	byType := run.l.Layouts.ForCampaign(run.ctx, run.campaignID)
	if len(byType) == 0 {
		return nil
	}
	types, err := run.l.Pages.GetEntityTypes(run.ctx, run.campaignID)
	if err != nil {
		return nil
	}
	typeByID := make(map[int]*entities.EntityType, len(types))
	for i := range types {
		typeByID[types[i].ID] = &types[i]
	}
	chosen := run.l.Layouts.PageKeys(run.ctx, run.campaignID)
	pages, _ := run.visiblePages()
	out := map[string]string{}
	for i := range pages {
		p := &pages[i]
		pl, ok := byType[p.EntityTypeID]
		if !ok || len(pl.Extra) == 0 {
			continue
		}
		out[p.ID] = pl.Label(typeByID[p.EntityTypeID], pl.WornKey(p, chosen[p.ID]))
	}
	run.layouts = out
	return out
}

// visibleIDs is the set of page ids the Actor can see.
func (run *lookupRun) visibleIDs() map[string]bool {
	pages, _ := run.visiblePages()
	ids := make(map[string]bool, len(pages))
	for _, p := range pages {
		ids[p.ID] = true
	}
	return ids
}

// relationsOf lists a page's own links the Actor may see: Director-only
// links and links to hidden pages are dropped unless the Actor is a Director.
func (run *lookupRun) relationsOf(e *entities.Entity) ([]relations.Relation, error) {
	if run.l.Rels == nil {
		return nil, nil
	}
	rels, err := run.l.Rels.ListByEntity(run.ctx, run.campaignID, e.ID)
	if err != nil {
		return nil, err
	}
	ids := run.visibleIDs()
	out := rels[:0:0]
	for _, r := range rels {
		if r.SourceEntityID != e.ID || !ids[r.TargetEntityID] {
			continue
		}
		if r.DmOnly && !run.director() {
			continue
		}
		out = append(out, r)
	}
	if run.director() {
		return out, nil
	}
	return relations.WithoutKeptItems(run.ctx, run, run.campaignID, run.a.UserID, out)
}

// KeptItemHolders implements relations.ItemKeeper over the pages the Actor
// can see.
func (run *lookupRun) KeptItemHolders(ctx context.Context, _, userID string, ids []string) (map[string]bool, error) {
	pages, err := run.visiblePages()
	if err != nil {
		return nil, err
	}
	var holders []*entities.Entity
	kept := map[string]bool{}
	for _, id := range ids {
		kept[id] = true
	}
	for i := range pages {
		if kept[pages[i].ID] {
			delete(kept, pages[i].ID)
			holders = append(holders, &pages[i])
		}
	}
	for id := range entities.KeptItemHolders(ctx, run.l.Pages, userID, holders...) {
		kept[id] = true
	}
	return kept, nil
}

// ---- pages ----

func (run *lookupRun) pagesIndex(typeName, tagName, missingArt string) (LookupAnswer, error) {
	missing, ok := normMissing(missingArt)
	if !ok {
		return LookupAnswer{Chip: "Pages"}, badRequestf("missing takes picture, token, portrait or art, not %s", quote(missingArt))
	}
	pages, err := run.visiblePages()
	if err != nil {
		return LookupAnswer{Chip: "Pages"}, err
	}
	var types []entities.EntityType
	if missing != "" {
		if types, err = run.l.Pages.GetEntityTypes(run.ctx, run.campaignID); err != nil {
			return LookupAnswer{Chip: "Pages"}, err
		}
	}
	// Tags are read as the Actor sees them, so a player never learns a
	// Directors-only tag exists, not even through a filter.
	var byPage map[string][]tags.Tag
	if run.l.Tags != nil {
		if by, err := pageTags(run.ctx, run.l.Tags, pages, run.director()); err == nil {
			byPage = by
		}
	}
	tagSlug := importer.TagSlug(tagName)
	if tagName != "" && run.l.Tags == nil {
		return LookupAnswer{Chip: "Pages"}, badRequestf("tags can't be looked up on this server")
	}
	groups, order := map[string][]string{}, []string{}
	parents, folders := run.parentNames(), run.folderPlaces()
	director := run.director()
	var kept entities.KeptParts
	if missing != "" {
		listed := make([]*entities.Entity, len(pages))
		for i := range pages {
			listed[i] = &pages[i]
		}
		kept = run.kept(listed...)
	}
	kindMark, marked := map[string]string{}, false
	for _, p := range pages {
		label := firstNonEmpty(p.TypeNamePlural, p.TypeName, "Pages")
		if typeName != "" && !sameName(p.TypeName, typeName) && !sameName(p.TypeNamePlural, typeName) && !sameName(p.TypeSlug, typeName) {
			continue
		}
		if tagName != "" && !hasTag(byPage[p.ID], tagSlug) {
			continue
		}
		var art pageArt
		if missing != "" {
			art = artOf(&p, types, kept, director, run.a.UserID, p.OwnerUserID != nil && *p.OwnerUserID == run.a.UserID)
			if !art.lacks(missing) {
				continue
			}
		}
		if _, ok := groups[label]; !ok {
			order = append(order, label)
		}
		line := withParent(p, parents, folders)
		if director {
			if m := pageSightMark(&p); m != "" {
				line, marked = line+m, true
			}
			if m := kindSightMark(&p); m != "" {
				kindMark[label], marked = m, true
			}
		}
		if names := pageTagNames(byPage[p.ID]); len(names) > 0 {
			line += " [" + strings.Join(names, ", ") + "]"
		}
		if missing != "" {
			line += " (" + art.has() + ")"
		}
		groups[label] = append(groups[label], line)
	}
	n := 0
	for _, g := range groups {
		n += len(g)
	}
	chip := "Pages · " + strconv.Itoa(n)
	switch {
	case typeName != "" && tagName != "":
		chip = typeName + " tagged " + tagName + " · " + strconv.Itoa(n)
	case typeName != "":
		chip = typeName + " · " + strconv.Itoa(n)
	case tagName != "":
		chip = "Tagged " + tagName + " · " + strconv.Itoa(n)
	}
	if missing != "" {
		chip = "Missing " + missing + " · " + strconv.Itoa(n)
		if n == 0 {
			return LookupAnswer{Chip: chip, Text: "## Pages (0)\n\nNo page here is missing its " + missing + "."}, nil
		}
	}
	if n == 0 && (typeName != "" || tagName != "") {
		switch {
		case typeName != "" && tagName != "":
			return LookupAnswer{Chip: chip}, badRequestf("no pages of type %s tagged %s", quote(typeName), quote(tagName))
		case tagName != "":
			return LookupAnswer{Chip: chip}, badRequestf("no pages tagged %s", quote(tagName))
		}
		return LookupAnswer{Chip: chip}, badRequestf("no pages of type %s", quote(typeName))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "## Pages (%d)\n\n", n)
	if marked {
		b.WriteString(sightLegend + "\n")
	}
	// The list is cut into pieces by count and by size, a piece paying for
	// the heading of each group it shows; a group's heading is written once
	// its first line in the piece is.
	var items []groupedLine
	for _, label := range order {
		head := fmt.Sprintf("### %s (%d)%s\n\n", label, len(groups[label]), kindMark[label])
		for _, name := range groups[label] {
			items = append(items, groupedLine{group: label, head: head, line: "- " + name})
		}
	}
	starts := groupedPieces(items, aiplug.PieceBudget(b.Len()))
	piece := max(run.piece, 1)
	start, end, ok := aiplug.PieceRange(starts, n, piece)
	if !ok {
		return LookupAnswer{Chip: chip}, badRequestf("there is no piece %d: this list has %d lines (%s)", piece, n, plural(len(starts), "piece", "pieces"))
	}
	if len(starts) > 1 {
		run.linesPaged = true
		fmt.Fprintf(&b, "Lines %d to %d of %d (piece %d of %d).\n\n", start+1, end, n, piece, len(starts))
	}
	for i := start; i < end; i++ {
		it := items[i]
		if i == start || items[i-1].group != it.group {
			b.WriteString(it.head)
		}
		b.WriteString(it.line + "\n")
		if i == end-1 || items[i+1].group != it.group {
			b.WriteString("\n")
		}
	}
	if end < n {
		fmt.Fprintf(&b, "…%d more; ask again with `piece: %d` for the next, or with `type:` or `tag:` to narrow it.\n", n-end, piece+1)
	}
	return LookupAnswer{Chip: chip, Text: b.String()}, nil
}

// hasTag reports whether any of ts has the slug.
func hasTag(ts []tags.Tag, slug string) bool {
	for _, t := range ts {
		if t.Slug == slug {
			return true
		}
	}
	return false
}

// PageIndex is the prompt's compact list of page names per type, capped,
// so the AI knows what it can ask about without the whole world. A
// sub-page reads "Name (in Parent)" so the AI can place new pages with
// `parent:` or `folder:`; a parent the reader cannot see is not named. A
// Director's index ends with every folder, empty ones included.
func (l *Lookups) PageIndex(ctx context.Context, campaignID string, a Actor) string {
	if l == nil || l.Pages == nil {
		return ""
	}
	run := &lookupRun{l: l, ctx: ctx, campaignID: campaignID, a: a}
	pages, err := run.visiblePages()
	if err != nil || len(pages) == 0 {
		return ""
	}
	const perType = 40
	groups, order := map[string][]string{}, []string{}
	// A category with named layouts lists its pages by the layout they
	// wear, so the AI can tell a hero from an NPC in one Characters list.
	worn := run.layoutNames()
	byLayout, layoutOrder := map[string]map[string][]string{}, map[string][]string{}
	parents, folders := run.parentNames(), run.folderPlaces()
	director := run.director()
	kindMark, marked := map[string]string{}, false
	for _, p := range pages {
		label := firstNonEmpty(p.TypeNamePlural, p.TypeName, "Pages")
		if _, ok := groups[label]; !ok {
			order = append(order, label)
		}
		name := withParent(p, parents, folders)
		if director {
			if m := pageSightMark(&p); m != "" {
				name, marked = name+m, true
			}
			if m := kindSightMark(&p); m != "" {
				kindMark[label], marked = m, true
			}
		}
		groups[label] = append(groups[label], name)
		if lay, ok := worn[p.ID]; ok {
			if byLayout[label] == nil {
				byLayout[label] = map[string][]string{}
			}
			if _, seen := byLayout[label][lay]; !seen {
				layoutOrder[label] = append(layoutOrder[label], lay)
			}
			byLayout[label][lay] = append(byLayout[label][lay], name)
		}
	}
	list := func(names []string) string {
		line := names
		if len(line) > perType {
			line = line[:perType]
		}
		out := strings.Join(line, ", ")
		if len(names) > perType {
			out += fmt.Sprintf(", and %d more", len(names)-perType)
		}
		return out
	}
	var b strings.Builder
	if marked {
		// First, so the cap on a long index never cuts the explanation off.
		b.WriteString(sightLegend + "\n")
	}
	for _, label := range order {
		names := groups[label]
		if lays := layoutOrder[label]; len(lays) > 0 && len(byLayout[label]) > 0 {
			fmt.Fprintf(&b, "- **%s** (%d)%s, by layout:", label, len(names), kindMark[label])
			for _, lay := range lays {
				in := byLayout[label][lay]
				fmt.Fprintf(&b, " %s layout (%d): %s;", lay, len(in), list(in))
			}
			b.WriteString("\n")
			continue
		}
		fmt.Fprintf(&b, "- **%s** (%d)%s: %s\n", label, len(names), kindMark[label], list(names))
	}
	// The folders go last but are kept out of the cap on the pages, so a
	// long index never cuts them off.
	outline := run.folderOutline()
	return capText(b.String(), 8*1024-len(outline)) + outline
}

// MenuOrder is the sidebar menu's categories in order, for the owner only
// (see MenuOrderKind.isOwner); "" otherwise or when it can't be read.
func (l *Lookups) MenuOrder(ctx context.Context, campaignID string, a Actor) string {
	if l == nil || l.Menu == nil {
		return ""
	}
	k := MenuOrderKind{Svc: l.Menu}
	if owner, err := k.isOwner(ctx, campaignID, a); err != nil || !owner {
		return ""
	}
	menu, err := l.Menu.MenuCategories(ctx, campaignID)
	if err != nil {
		return ""
	}
	return menuNames(menu)
}

// NewPages says, for the owner's AI, how a new page starts in each category
// (hidden from players or visible), as the owner set it. A page block that
// leaves `visibility:` out takes this; "" for anyone else or when unreadable.
func (l *Lookups) NewPages(ctx context.Context, campaignID string, a Actor) string {
	if l == nil || l.Menu == nil {
		return ""
	}
	k := MenuOrderKind{Svc: l.Menu}
	if owner, err := k.isOwner(ctx, campaignID, a); err != nil || !owner {
		return ""
	}
	menu, err := l.Menu.MenuCategories(ctx, campaignID)
	if err != nil || len(menu) == 0 {
		return ""
	}
	parts := make([]string, len(menu))
	for i, c := range menu {
		parts[i] = menuName(c) + " start visible to players"
		if c.NewPagesHidden {
			parts[i] = menuName(c) + " start hidden from players"
		}
	}
	return strings.Join(parts, "; ")
}

func (run *lookupRun) page(name string) (LookupAnswer, error) {
	e, err := run.findPage(name)
	if err != nil {
		return LookupAnswer{Chip: "Page · " + name}, err
	}
	return run.pageOf(e)
}

// PageByID is one page, read as a lookup reads it, for the AI button's
// "Copy this page". ok is false when a has no sight of the page, so a
// hidden page reads the same as a missing one.
func (l *Lookups) PageByID(ctx context.Context, campaignID string, a Actor, id string) (text string, ok bool, err error) {
	if l == nil || l.Pages == nil || id == "" {
		return "", false, nil
	}
	run := &lookupRun{l: l, ctx: ctx, campaignID: campaignID, a: a}
	pages, err := run.visiblePages()
	if err != nil {
		return "", false, err
	}
	for i := range pages {
		if pages[i].ID == id {
			ans, err := run.pageOf(&pages[i])
			if err != nil {
				return "", false, err
			}
			return capText(ans.Text, maxAnswerBytes), true, nil
		}
	}
	return "", false, nil
}

// kept is what the pages' layouts keep from the Actor; nothing for a
// director.
func (run *lookupRun) kept(pages ...*entities.Entity) entities.KeptParts {
	if run.director() || run.l.Pages == nil {
		return entities.KeptParts{}
	}
	return entities.KeptPartsOf(run.ctx, run.l.Pages, pages...)
}

// pageOf is the lookup answer for one page the Actor can see.
func (run *lookupRun) pageOf(e *entities.Entity) (LookupAnswer, error) {
	ans := LookupAnswer{Chip: "Page · " + e.Name}
	rels, err := run.relationsOf(e)
	if err != nil {
		return ans, err
	}
	var types []entities.EntityType
	if run.l.Pages != nil {
		types, _ = run.l.Pages.GetEntityTypes(run.ctx, run.campaignID)
	}
	opts := aiexport.Options{Privacy: aiexport.PrivacyModeSafe}
	if run.director() {
		opts.Privacy = aiexport.PrivacyModePermitted
	} else {
		opts.VisiblePages = run.visibleIDs()
		opts.Kept = run.kept(e)
	}
	opts.SheetReadOnly = run.a.ReadsOwnNotes
	opts.ParentNames = run.parentNames()
	var pageTagMap map[string][]tags.Tag
	if run.l.Tags != nil {
		pageTagMap, _ = run.l.Tags.GetEntityTagsBatch(run.ctx, []string{e.ID}, run.director())
	}
	opts.FolderNames = run.folderNames()
	opts.LayoutNames = run.layoutNames()
	if run.director() && run.l.Tables != nil {
		if doc, err := run.l.Tables.Get(run.ctx, run.campaignID); err == nil {
			opts.RollTableNames = TableNames(doc)
		}
	}
	md, err := aiexport.RenderEntities(run.ctx, []entities.Entity{*e}, types, pageTagMap, map[string][]relations.Relation{e.ID: rels}, opts)
	if err != nil {
		return ans, err
	}
	// RenderEntities opens with the export's own headings; one page needs none.
	md = strings.TrimPrefix(md, "# Entities\n\n")
	if i := strings.Index(md, "### "); i > 0 {
		md = md[i:]
	}
	md = strings.Replace(md, "### ", "## Page: ", 1)
	md = strings.Replace(md, " {#"+anchorOf(md)+"}", "", 1)
	md = strings.TrimSuffix(strings.TrimSpace(md), "---")
	if run.director() {
		// Read before the extras below, whose blocks may quote text that
		// looks like a marker; the body's own markers are the only real ones.
		if note := pageSecretsNote(e, types, md); note != "" {
			head, rest, _ := strings.Cut(md, "\n\n")
			md = head + "\n\n" + note + "\n\n" + rest
		}
	}
	// A companion hidden after its tie is not its player's here either.
	isOwner := entities.PlayerHolds(run.ctx, run.l.Pages, e, run.a.UserID)
	md += artOf(e, types, opts.Kept, run.director(), run.a.UserID, isOwner).text() + run.pageAliasText(e) + run.pageCompanionText(e)
	md += sheetFieldsText(e, types, opts.Kept, run.director(), run.a.UserID, isOwner)
	md += pageMapText(run.ctx, run.l.PageMaps, run.campaignID, e, run.a)
	md += run.pageQuestText(e)
	md += run.pageLookText(e)
	md += run.pageDropsText(e)
	ans.Chip = "Page · " + e.Name
	ans.Text = md
	return ans, nil
}

// pageAliasText lists the page's other names. It runs only for a page the
// Actor can already see, so an alias never outlives the page's own sight rule.
func (run *lookupRun) pageAliasText(e *entities.Entity) string {
	if run.l.Aliases == nil {
		return ""
	}
	list, err := run.l.Aliases.GetAliases(run.ctx, e.ID)
	if err != nil || len(list) == 0 {
		return ""
	}
	names := make([]string, 0, len(list))
	for _, a := range list {
		names = append(names, oneLine(a.Alias, 80))
	}
	return "\nOther names: " + strings.Join(names, ", ")
}

// pageCompanionText says whose companion the page is, or which companions
// it has. A page on the other end is named only when the Actor can see it,
// so a tie never reveals a page kept from them.
func (run *lookupRun) pageCompanionText(e *entities.Entity) string {
	if run.l.Companions == nil {
		return ""
	}
	links, err := run.l.Companions.CompanionLinks(run.ctx, run.campaignID)
	if err != nil || len(links) == 0 {
		return ""
	}
	names := run.parentNames()
	if hero, ok := links[e.ID]; ok {
		if n := names[hero]; n != "" {
			return "\nCompanion of: " + n
		}
		return ""
	}
	var list []string
	for companion, hero := range links {
		if hero == e.ID && names[companion] != "" {
			list = append(list, names[companion])
		}
	}
	if len(list) == 0 {
		return ""
	}
	sort.Strings(list)
	return "\nCompanions: " + strings.Join(list, ", ")
}

// pageQuestText is the page's quest notice and the notice boards hanging on
// it, as the blocks that change them. Only a Director reads them: both carry
// steps and notes players never see, and the kinds only export to Directors.
func (run *lookupRun) pageQuestText(e *entities.Entity) string {
	if run.l.Quests == nil || !run.director() {
		return ""
	}
	var b strings.Builder
	if list, err := run.l.Quests.Quests(run.ctx, run.campaignID, run.a); err == nil {
		for _, q := range list {
			if q.PageID == e.ID {
				b.WriteString("\n\n### Quest notice\n\nSend this back as it is, changed, to update the notice.\n\n```\n" + questBlock(q) + "```\n")
				break
			}
		}
	}
	if boards, err := run.l.Quests.Boards(run.ctx, run.campaignID, run.a); err == nil {
		var blocks []string
		for _, bd := range boards {
			if bd.Home.CategoryID == 0 && bd.Home.PageID == e.ID {
				blocks = append(blocks, boardBlock(bd))
			}
		}
		if len(blocks) > 0 {
			b.WriteString("\n\n### Notice boards\n\nSend a board back, changed, to update it.\n\n```\n" + strings.Join(blocks, "\n") + "```\n")
		}
	}
	return b.String()
}

// sheetFieldsText is the page's sheet as a `fields:` block the AI can edit
// and send back, in the category's own field order. GM-only and owner-only
// values are left out exactly as the page's API leaves them out for this
// reader.
func sheetFieldsText(e *entities.Entity, types []entities.EntityType, kept entities.KeptParts, canSeeGM bool, userID string, isOwner bool) string {
	var defs []entities.FieldDefinition
	for _, t := range types {
		if t.ID == e.EntityTypeID {
			defs = t.Fields
		}
	}
	vals := entities.FilterRestrictedFields(e.FieldsData, kept.FieldRules(e, defs, userID), canSeeGM, isOwner)
	var b strings.Builder
	for _, d := range defs {
		v, ok := vals[d.Key]
		if !ok || v == nil || v == "" {
			continue
		}
		line, err := yaml.Marshal(map[string]any{d.Key: v})
		if err != nil {
			continue
		}
		b.WriteString("  ")
		b.WriteString(strings.TrimRight(string(line), "\n"))
		b.WriteString("\n")
	}
	if b.Len() == 0 {
		return ""
	}
	return "\n\n### Sheet\n\n```yaml\nfields:\n" + b.String() + "```\n"
}

// anchorOf is the {#slug} anchor on the rendered page's heading, if any.
func anchorOf(md string) string {
	line, _, _ := strings.Cut(md, "\n")
	i := strings.LastIndex(line, " {#")
	if i < 0 || !strings.HasSuffix(line, "}") {
		return ""
	}
	return line[i+3 : len(line)-1]
}

// ---- shop stock and inventories ----

func (run *lookupRun) links(owner, relType, label string) (LookupAnswer, error) {
	ans := LookupAnswer{Chip: label + " · " + owner}
	e, err := run.findPage(owner)
	if err != nil {
		return ans, err
	}
	rels, err := run.relationsOf(e)
	if err != nil {
		return ans, err
	}
	var rem map[string]string
	var shelf *ShopShelf
	if relType == "Has Item" {
		rem = run.remembered(e.ID)
	} else {
		shelf = run.shelf(e)
	}
	wealth := relType == "sells" && run.l.Pay != nil && run.l.Pay.PaysByWealth(run.ctx, run.campaignID)
	var lines []string
	for _, r := range rels {
		if r.RelationType != relType {
			continue
		}
		lines = append(lines, "- "+r.TargetEntityName+linkMeta(r.Metadata, relType == "sells", wealth)+copiesNote(rem, r.TargetEntityID)+shelfNote(shelf, r.ID))
	}
	ans.Chip = fmt.Sprintf("%s · %s · %d", label, e.Name, len(lines))
	var b strings.Builder
	if relType == "sells" {
		fmt.Fprintf(&b, "## What %s sells (%d)\n\n", e.Name, len(lines))
	} else {
		fmt.Fprintf(&b, "## What %s carries (%d)\n\n", e.Name, len(lines))
	}
	if len(lines) == 0 {
		b.WriteString("Nothing yet.\n")
	} else if wealth {
		b.WriteString("Prices are Wealth levels: a hero can buy a good when their Wealth is at least its price, and nothing is spent.\n\n")
	}
	if shelf != nil && len(shelf.Pool) > 0 {
		b.WriteString(shelfHead(shelf))
	}
	run.writeLines(&b, lines)
	if relType == "sells" {
		run.shopLooks(&b, e)
	}
	return LookupAnswer{Chip: ans.Chip, Text: b.String()}, nil
}

// shopLooks adds the shop's room and storefront as blocks the AI can send
// back changed. The room reads as the Actor may see the shop; a part that
// can't be read is left out rather than failing the stock answer.
func (run *lookupRun) shopLooks(b *strings.Builder, e *entities.Entity) {
	if run.l.Shops == nil || e.TypeSlug != "shop" {
		return
	}
	room, err := run.l.Shops.Room(run.ctx, run.campaignID, e.ID, run.a)
	switch {
	case err != nil:
	case room == nil:
		b.WriteString("\n### The shop's room\n\nNobody has arranged it yet, so it opens at the counter as a general shop. A `shop-room` block sets what kind of shop it is, its counter room and what the keeper says.\n")
	default:
		if blk := roomBlock(e.Name, room); blk != "" {
			b.WriteString("\n### The shop's room\n\n```\n" + blk + "```\n")
		}
	}
	front, saved, err := run.l.Shops.Front(run.ctx, run.campaignID, e.ID, run.a)
	if err != nil {
		return
	}
	if blk := frontBlock(e.Name, front, run.dealerPlace()); blk != "" {
		head := "\n### Its storefront on the Shops street\n\n"
		if !saved {
			head += "Not dressed yet, so it shows the street's default front:\n\n"
		}
		b.WriteString(head + "```\n" + blk + "```\n")
	}
}

// dealerPlace names the shop a dealer stands beside, for a Director. It is nil
// for a player, whose street leaves out a dealer who is away and never tells
// of a shop they can't open.
func (run *lookupRun) dealerPlace() func(id string) string {
	if !run.director() {
		return nil
	}
	return func(id string) string {
		pages, _ := run.visiblePages()
		for i := range pages {
			if pages[i].ID != id {
				continue
			}
			// A block finds a shop by its name's slug, which a second shop
			// of the name or a renamed one doesn't have.
			if pages[i].Slug != entities.Slugify(pages[i].Name) {
				return ""
			}
			return pages[i].Name
		}
		return ""
	}
}

// linkMeta renders a stock or inventory link's numbers: ": 1 gp, 5 in
// stock" or " x2 (notes)". wealth names a shop price as the Wealth level it
// is, leaving out the currency the game does not use.
func linkMeta(raw []byte, shop, wealth bool) string {
	m := decodeMeta(raw)
	num := func(k string) (string, bool) {
		v, ok := m[k]
		if !ok || v == nil {
			return "", false
		}
		if f, ok := v.(float64); ok {
			return strconv.FormatFloat(f, 'f', -1, 64), true
		}
		return fmt.Sprint(v), true
	}
	if shop {
		var parts []string
		if p, ok := num("price"); ok && wealth {
			parts = append(parts, "Wealth "+p)
		} else if ok {
			cur := "gp"
			if c, ok := m["currency"].(string); ok && c != "" {
				cur = c
			}
			parts = append(parts, p+" "+cur)
		}
		if q, ok := num("quantity"); ok {
			parts = append(parts, q+" in stock")
		} else {
			parts = append(parts, "unlimited")
		}
		return ": " + strings.Join(parts, ", ")
	}
	s := ""
	if q, ok := num("quantity"); ok && q != "1" {
		s += " x" + q
	}
	if n, ok := m["notes"].(string); ok && strings.TrimSpace(n) != "" {
		s += " (" + strings.TrimSpace(n) + ")"
	}
	return s
}

// ---- notes, house rules, rolling tables, pins ----

// houseRules answers the house-rules chapters whole while they fit in one
// answer. A longer rulebook lists every chapter's title and writes the
// chapters that fit, and `name` reads any one of the rest, so no chapter is
// out of reach behind the size cap.
func (run *lookupRun) houseRules(name string) (LookupAnswer, error) {
	ans := LookupAnswer{Chip: "House rules"}
	if run.l.Rules == nil {
		return ans, badRequestf("the rulebook can't be looked up on this server")
	}
	if !run.director() {
		return ans, badRequestf("house rules are left out while your AI sees what players see; choose \"What you see\" to include them")
	}
	s, err := run.l.Rules.Export(run.ctx, run.campaignID, run.a)
	if err != nil {
		return ans, err
	}
	chapters, tail := splitChapters(s)
	n := len(chapters)
	ans.Chip = fmt.Sprintf("House rules · %s", plural(n, "chapter", "chapters"))
	told := tellChaptersApart(chapters)
	if name = strings.TrimSpace(name); name != "" {
		if labels := told[strings.ToLower(name)]; len(labels) > 1 {
			return ans, badRequestf("%d chapters are called %s; ask for one as %s", len(labels), quote(name), strings.Join(labels, " or "))
		}
		for _, ch := range chapters {
			if sameName(ch.title, name) {
				ans.Chip = "House rules · " + ch.title
				ans.Text = "## House-rules chapter\n\n" + ch.text
				return ans, nil
			}
		}
		titles := make([]string, n)
		for i, ch := range chapters {
			titles[i] = quote(ch.title)
		}
		return ans, badRequestf("there is no house-rules chapter called %s; the chapters are %s", quote(name), firstNonEmpty(strings.Join(titles, ", "), "none yet"))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "## House-rules chapters (%d)\n\n", n)
	if n == 0 && tail == "" {
		b.WriteString("None yet.\n")
	}
	parts := make([]namedPart, n)
	for i, ch := range chapters {
		parts[i] = namedPart{ch.title, ch.text}
	}
	fitParts(&b, parts, tail, "chapter", "chapters")
	ans.Text = b.String()
	return ans, nil
}

// tellChaptersApart renames chapters that share a title to "Title (1 of 2)",
// "Title (2 of 2)", in the listing and in the chapter's own heading, so each
// can be asked for by `name`; the export carries no part name to use instead.
// It returns, per lower-cased shared title, the labels now in use.
func tellChaptersApart(chapters []houseChapter) map[string][]string {
	count := map[string]int{}
	for _, ch := range chapters {
		count[strings.ToLower(ch.title)]++
	}
	seen := map[string]int{}
	shared := map[string][]string{}
	for i, ch := range chapters {
		key := strings.ToLower(ch.title)
		if count[key] < 2 {
			continue
		}
		seen[key]++
		label := fmt.Sprintf("%s (%d of %d)", ch.title, seen[key], count[key])
		chapters[i].text = "### " + label + strings.TrimPrefix(ch.text, "### "+ch.title)
		chapters[i].title = label
		shared[key] = append(shared[key], quote(label))
	}
	return shared
}

// houseChapter is one chapter of the house-rules export: its title and its
// whole section, heading included.
type houseChapter struct{ title, text string }

// splitChapters cuts the house-rules export at each "### " heading; tail is
// what follows the last chapter's block (the note on Director-only parts).
func splitChapters(s string) (chapters []houseChapter, tail string) {
	rest := s
	for strings.HasPrefix(rest, "### ") {
		// The closing fence is the only unindented one; YAML inside is
		// indented.
		end := strings.Index(rest, "\n```\n\n")
		if end < 0 {
			break
		}
		end += len("\n```\n\n")
		sec := rest[:end]
		title := strings.TrimPrefix(sec[:strings.Index(sec, "\n")], "### ")
		chapters = append(chapters, houseChapter{title: title, text: sec})
		rest = rest[end:]
	}
	return chapters, rest
}

func (run *lookupRun) table(name string) (LookupAnswer, error) {
	ans := LookupAnswer{Chip: "Rolling tables"}
	if run.l.Tables == nil {
		return ans, badRequestf("rolling tables can't be looked up on this server")
	}
	if !run.director() {
		return ans, badRequestf("rolling tables are left out while your AI sees what players see; choose \"What you see\" to include them")
	}
	doc, err := run.l.Tables.Get(run.ctx, run.campaignID)
	if err != nil {
		return ans, err
	}
	var b strings.Builder
	if name == "" {
		ans.Chip = fmt.Sprintf("Rolling tables · %d", len(doc.Tables))
		fmt.Fprintf(&b, "## Rolling tables (%d)\n\n", len(doc.Tables))
		var lines []string
		for _, t := range doc.Tables {
			lines = append(lines, fmt.Sprintf("- %s (%d entries)", t.Name, len(t.Entries)))
		}
		run.writeLines(&b, lines)
		ans.Text = b.String()
		return ans, nil
	}
	for _, t := range doc.Tables {
		if !sameName(t.Name, name) {
			continue
		}
		ans.Chip = fmt.Sprintf("Table · %s · %d", t.Name, len(t.Entries))
		fmt.Fprintf(&b, "## Rolling table: %s (%d entries)\n\n", t.Name, len(t.Entries))
		var lines []string
		for _, e := range t.Entries {
			line := "- " + e.Name
			if e.Brief != "" {
				line += ": " + e.Brief
			}
			lines = append(lines, line)
		}
		run.writeLines(&b, lines)
		ans.Text = b.String()
		return ans, nil
	}
	ans.Chip = "Table · " + name
	return ans, badRequestf("no rolling table called %s", quote(name))
}

func (run *lookupRun) pins(mapName, rows string) (LookupAnswer, error) {
	ans := LookupAnswer{Chip: "Maps"}
	if run.l.Maps == nil {
		return ans, badRequestf("maps can't be looked up on this server")
	}
	ms, err := run.l.Maps.ListMaps(run.ctx, run.campaignID)
	if err != nil {
		return ans, err
	}
	seen, err := run.l.Maps.SeenMaps(run.ctx, run.campaignID, run.a.Role, run.a.UserID)
	if err != nil {
		return ans, err
	}
	kept := ms[:0:0]
	for _, m := range ms {
		if seen(m.ID) {
			kept = append(kept, m)
		}
	}
	ms = kept
	var b strings.Builder
	if mapName == "" {
		ans.Chip = fmt.Sprintf("Maps · %d", len(ms))
		fmt.Fprintf(&b, "## Maps (%d)\n\n", len(ms))
		var lines []string
		for _, m := range ms {
			if m.CampaignID == run.campaignID {
				lines = append(lines, "- "+m.Name)
			}
		}
		run.writeLines(&b, lines)
		ans.Text = b.String()
		return ans, nil
	}
	for _, m := range ms {
		if !sameName(m.Name, mapName) || m.CampaignID != run.campaignID {
			continue
		}
		pins, err := run.l.Maps.ListPins(run.ctx, run.campaignID, m.ID, run.a.Role, run.a.UserID)
		if err != nil {
			return ans, err
		}
		ans.Chip = fmt.Sprintf("Pins · %s · %d", m.Name, len(pins))
		fmt.Fprintf(&b, "## Pins on %s (%d)\n\n", m.Name, len(pins))
		var lines []string
		for _, p := range pins {
			// The service already drops hidden pins for a player; this keeps
			// the rule even if a map service were to hand one back.
			if p.DMOnly && !run.director() {
				continue
			}
			lines = append(lines, pinLine(p, run.director()))
		}
		run.writeLines(&b, lines)
		hexes, err := run.hexes(m, rows)
		if err != nil {
			return ans, err
		}
		b.WriteString(hexes)
		if run.l.Roads != nil {
			roads, err := run.l.Roads.ListRoads(run.ctx, m.ID, run.a)
			if err != nil {
				return ans, err
			}
			b.WriteString(roadsText(m.Name, roads, pins, run.director()))
		}
		ans.Text = b.String()
		return ans, nil
	}
	ans.Chip = "Pins · " + mapName
	return ans, badRequestf("no map called %s", quote(mapName))
}

// maxPinNote is how much of a pin's description one line carries.
const maxPinNote = 240

// pinLine is one pin as a list line. Visibility words use the writer's own
// values (`visibility: dm_only`) so the AI can send a pin back as it read it.
// Who a pin is hidden from is a Director's knowledge, so a player's line never
// carries it.
func pinLine(p PinRef, director bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "- %s (x %.1f, y %.1f)", p.Name, p.X, p.Y)
	if p.Category != "" {
		b.WriteString(" · category: " + p.Category)
	}
	if p.PageName != "" {
		b.WriteString(" · page: " + p.PageName)
	}
	if director {
		if p.DMOnly {
			b.WriteString(" · hidden from players (visibility: dm_only)")
		} else {
			b.WriteString(" · visibility: everyone")
		}
		if p.OnlyFor > 0 {
			b.WriteString(" · only " + plural(p.OnlyFor, "chosen player", "chosen players") + " see it")
		}
		if p.HiddenFrom > 0 {
			b.WriteString(" · hidden from " + plural(p.HiddenFrom, "chosen player", "chosen players"))
		}
	}
	if note := oneLine(p.Description, maxPinNote); note != "" {
		b.WriteString(" — " + note)
	}
	return b.String()
}

// hexes is the hex part of a map's answer: what the reader may see of its hex
// layer, written as a `hex-map` block. "" for a map on a square grid, one with
// no hexes painted, or a server without the hex lookup. The layer is read as
// the reader, so fog and a hidden picture's layer follow the map page's rules.
func (run *lookupRun) hexes(m MapRef, rows string) (string, error) {
	if run.l.Hexes == nil {
		return "", nil
	}
	if ok, err := run.l.Hexes.UsesHexGrid(run.ctx, m.ID); err != nil || !ok {
		return "", err
	}
	var band *hexRows
	if strings.TrimSpace(rows) != "" {
		r, ok := parseHexRows(rows)
		if !ok {
			return "", badRequestf("`rows` should be two row numbers, like 0-19")
		}
		band = &r
	}
	st, err := run.l.Hexes.Read(run.ctx, run.campaignID, m.ID, run.a)
	if err != nil {
		return "", err
	}
	text, shown, _ := hexMapRead(m.Name, st, band)
	settings := hexSettingsText(st)
	if text == "" {
		return "\n## Hexes on " + m.Name + "\n\nIt uses a hex grid and no hex is painted that you can see.\n" + settings, nil
	}
	return fmt.Sprintf("\n## Hexes on %s (%d)\n\nThe hexes you can see, as a `hex-map` block. Send back only the lines you want to add or change, not the whole block; `#` lines are notes for you.\n\n", m.Name, shown) + text + settings, nil
}

// ---- game-system entries and players ----

// systemEntries lists a field's entries. name keeps the entries whose name
// or slug holds it. A list too long for one answer is written as names and
// slugs only, with how to narrow it, rather than cut partway.
func (run *lookupRun) systemEntries(field, name string) (LookupAnswer, error) {
	ans := LookupAnswer{Chip: "Game-system entries"}
	if field == "" {
		return run.systemEntryFields()
	}
	ans.Chip = strings.ToUpper(field[:1]) + field[1:]
	if run.l.Entries == nil {
		return ans, badRequestf("game-system entries can't be looked up on this server yet")
	}
	system, list, err := run.l.Entries.Entries(run.ctx, run.campaignID, field, run.director())
	if err != nil {
		return ans, err
	}
	if q := strings.ToLower(strings.TrimSpace(name)); q != "" {
		var keep []SystemEntry
		for _, e := range list {
			if strings.Contains(strings.ToLower(e.Name), q) || strings.Contains(strings.ToLower(e.Slug), q) {
				keep = append(keep, e)
			}
		}
		if len(keep) == 0 {
			return ans, badRequestf("no %s entry's name holds %s; leave out `name` to list them all", field, quote(name))
		}
		list = keep
	}
	ans.Chip = fmt.Sprintf("%s · %d", ans.Chip, len(list))
	var b strings.Builder
	head := ans.Chip[:strings.Index(ans.Chip, " · ")]
	if system != "" {
		head += " (" + system + ")"
	}
	fmt.Fprintf(&b, "## %s, %d entries\n\n", head, len(list))
	for _, e := range list {
		if e.Mark != "" || e.PlayerMarks > 0 {
			b.WriteString(entryMarksNote + "\n\n")
			break
		}
	}
	var lines []string
	size := 0
	for _, e := range list {
		line := fmt.Sprintf("- %s (%s), %s", e.Name, e.Slug, firstNonEmpty(e.Source, "package"))
		switch e.Status {
		case "sent":
			line += ", a player's entry handed in and not accepted yet"
		case "draft":
			line += ", a player's draft, not accepted yet"
		}
		if e.Border != "" {
			line += ", card border " + e.Border + " in " + e.Colour
		}
		line += entryMarkText(e)
		if s := strings.TrimSpace(e.Summary); s != "" {
			line += ": " + oneLine(s, 140)
		}
		lines = append(lines, line)
		size += len(line) + 1
	}
	if len(lines) == 0 {
		b.WriteString("None listed.\n")
	}
	if size > maxAnswerBytes-2048 || len(lines) > maxAnswerLines {
		b.WriteString("Too many to describe in one answer, so these are names and slugs only. Ask again with `name` (part of an entry's name) for their sources and summaries.\n\n")
		lines = lines[:0]
		for _, e := range list {
			lines = append(lines, "- "+e.Name+" ("+e.Slug+")"+entryMarkText(e))
		}
		for i, l := range lines {
			if b.Len()+len(l) > maxAnswerBytes-256 {
				fmt.Fprintf(&b, "…and %d more; ask with `name` to narrow the list.\n", len(lines)-i)
				break
			}
			b.WriteString(l + "\n")
		}
		ans.Text = b.String()
		return ans, nil
	}
	run.writeLines(&b, lines)
	ans.Text = b.String()
	return ans, nil
}

// entryMarksNote explains the marks once, above a list that carries any.
const entryMarksNote = "Marks are this campaign's hero-choice rules, the same ones a Director sets on the Own entries page. " +
	"\"Not here\" takes an entry out of players' hero maker, the game system's own entries included; Directors still see it. " +
	"Change a mark for every player with `kind: hero-choice-rule`."

// entryMarkText is an entry's mark as the lookup words it, "" for an open
// entry with no marks for single players.
func entryMarkText(e SystemEntry) string {
	var s string
	switch e.Mark {
	case systems.RuleNotOffered:
		s = ", marked Not here: players' hero maker leaves it out"
	case systems.RuleAskFirst:
		s = ", marked Ask first: players need a Director's yes to pick it"
	case systems.RuleRequired:
		s = ", marked Everyone takes it"
	case "left_out":
		s = ", left off the short list the marks make"
	}
	if s != "" && e.MarkFromGroup {
		s += " (from the mark on every entry of its source)"
	}
	if s != "" && e.MarkReason != "" {
		s += ", reason " + quote(oneLine(e.MarkReason, 140))
	}
	switch {
	case e.PlayerMarks == 1:
		s += ", 1 mark for a single player"
	case e.PlayerMarks > 1:
		s += fmt.Sprintf(", %d marks for single players", e.PlayerMarks)
	}
	return s
}

// systemEntryFields is `what: system-entries` with no `field`: the keys it
// and `kind: system-entry`'s `entry:` take, so the AI need not guess them.
func (run *lookupRun) systemEntryFields() (LookupAnswer, error) {
	ans := LookupAnswer{Chip: "Game-system entry fields"}
	if run.l.Entries == nil {
		return ans, badRequestf("game-system entries can't be looked up on this server yet")
	}
	system, fields, err := run.l.Entries.Fields(run.ctx, run.campaignID, run.director())
	if err != nil {
		return ans, err
	}
	ans.Chip = fmt.Sprintf("%s · %d", ans.Chip, len(fields))
	var b strings.Builder
	head := "Character fields with entries"
	if system != "" {
		head += " (" + system + ")"
	}
	fmt.Fprintf(&b, "## %s\n\nUse the key as `field:` here and as `entry:` on `kind: system-entry`.\n\n", head)
	var lines []string
	for _, f := range fields {
		line := fmt.Sprintf("- %s", f.Key)
		if f.Label != "" && !sameName(f.Label, f.Key) {
			line += " (" + f.Label + ")"
		}
		lines = append(lines, line+fmt.Sprintf(", %d entries", f.Count))
	}
	if len(lines) == 0 {
		b.WriteString("None listed. A campaign can still add entries for any character field key.\n")
	}
	run.writeLines(&b, lines)
	ans.Text = b.String()
	return ans, nil
}

func (run *lookupRun) players() (LookupAnswer, error) {
	ans := LookupAnswer{Chip: "Players"}
	if run.l.Party == nil {
		return ans, badRequestf("the party can't be looked up on this server")
	}
	party, err := run.l.Party.Party(run.ctx, run.campaignID, run.a)
	if err != nil {
		return ans, err
	}
	ids := run.visibleIDs()
	var lines []string
	for _, h := range party.Heroes {
		if !ids[h.ID] {
			continue // a character hidden from players stays out unless the Actor sees it
		}
		line := "- " + h.Name
		if h.Player != "" {
			line += " (" + h.Player + ")"
		}
		var parts []string
		if h.Level != "" {
			parts = append(parts, "Level "+h.Level)
		}
		if h.Subtitle != "" {
			parts = append(parts, h.Subtitle)
		}
		// The party source builds meters, subtitle and conditions from what
		// this view may see: in a player's view, without GM-only and
		// owner-only sheet values.
		var meters []string
		for _, m := range h.Meters {
			if m.Max != "" {
				meters = append(meters, fmt.Sprintf("%s %s of %s", m.Label, m.Current, m.Max))
			} else {
				meters = append(meters, m.Label+" "+m.Current)
			}
		}
		if len(meters) > 0 {
			parts = append(parts, strings.Join(meters, ", "))
		}
		if len(h.Conditions) > 0 {
			parts = append(parts, "Conditions: "+strings.Join(h.Conditions, ", "))
		}
		if carried := run.carried(h.ID); carried != "" {
			parts = append(parts, "Carries "+carried)
		}
		if party.Night != nil {
			parts = append(parts, nightAnswer(party.Night.Answers[h.Player]))
		}
		if len(parts) > 0 {
			line += ": " + strings.Join(parts, ". ")
		}
		lines = append(lines, line+".")
	}
	ans.Chip = fmt.Sprintf("Players · %d, live", len(lines))
	var b strings.Builder
	fmt.Fprintf(&b, "## Players, right now (%d)\n\n", len(lines))
	if party.Night != nil {
		fmt.Fprintf(&b, "Next game night: %s, %s.\n\n", party.Night.Name, party.Night.When)
	}
	if len(lines) == 0 {
		b.WriteString("No player has claimed a character yet.\n")
	}
	run.writeLines(&b, lines)
	ans.Text = b.String()
	return ans, nil
}

// carried is a hero's inventory on one line, or "" when it can't be read.
func (run *lookupRun) carried(id string) string {
	pages, _ := run.visiblePages()
	for i := range pages {
		if pages[i].ID != id {
			continue
		}
		rels, err := run.relationsOf(&pages[i])
		if err != nil {
			return ""
		}
		rem := run.remembered(id)
		var items []string
		for _, r := range rels {
			if r.RelationType == "Has Item" {
				items = append(items, r.TargetEntityName+linkMeta(r.Metadata, false, false)+copiesNote(rem, r.TargetEntityID))
			}
		}
		if len(items) > 12 {
			items = append(items[:12], fmt.Sprintf("and %d more", len(items)-12))
		}
		return strings.Join(items, ", ")
	}
	return ""
}

func nightAnswer(a string) string {
	switch a {
	case "yes":
		return "Coming to the next game night"
	case "maybe":
		return "Maybe coming to the next game night"
	case "no":
		return "Can't come to the next game night"
	}
	return "Not answered for the next game night yet"
}

// ---- helpers ----

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// writeLines writes up to maxAnswerLines lines, then says how many more.
func writeLines(b *strings.Builder, lines []string) { aiplug.WriteLines(b, lines) }

// namedPart is one item of a long answer: the name `name` reads it by, and
// its whole text.
type namedPart struct{ name, text string }

// fitParts writes the parts whole while they and tail fit in one answer
// after what b holds. When they don't, it lists every name first, writes
// whole parts while they fit, and names the rest to ask for one by one with
// `name`, so no part is out of reach behind the size cap. noun is what a
// part is ("recipe", "chapter").
func fitParts(b *strings.Builder, parts []namedPart, tail, noun, plural string) {
	total := b.Len() + len(tail)
	for _, p := range parts {
		total += len(p.text)
	}
	if total <= maxAnswerBytes {
		for _, p := range parts {
			b.WriteString(p.text)
		}
		b.WriteString(tail)
		return
	}
	names := 0
	fmt.Fprintf(b, "Every %s, by name:\n", noun)
	for _, p := range parts {
		b.WriteString("- " + p.name + "\n")
		names += len(p.name) + 4
	}
	b.WriteString("\n")
	// Room for the closing line, which may name every part.
	room := maxAnswerBytes - b.Len() - len(tail) - names - 512
	var left []string
	for _, p := range parts {
		if len(left) == 0 && len(p.text) <= room {
			b.WriteString(p.text)
			room -= len(p.text)
			continue
		}
		left = append(left, quote(p.name))
	}
	b.WriteString(tail)
	n := len(left)
	word := noun
	if n != 1 {
		word = plural
	}
	fmt.Fprintf(b, "\nThis is too long for one answer, so %d %s %s left out above: %s. Ask again with `name` for each.\n",
		n, word, wereWas(n), strings.Join(left, ", "))
}

// capText cuts s at a line boundary under n bytes and says it was cut.
func capText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := strings.LastIndex(s[:n], "\n")
	if cut < 0 {
		cut = runeStart(s, n)
	}
	return s[:cut] + "\n…cut here; ask a narrower lookup for the rest.\n"
}

// oneLine flattens whitespace and shortens s to about n bytes.
func oneLine(s string, n int) string { return aiplug.OneLine(s, n) }

// runeStart backs i up to the start of a UTF-8 character, so a cut never
// splits one.
func runeStart(s string, i int) int {
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return i
}
