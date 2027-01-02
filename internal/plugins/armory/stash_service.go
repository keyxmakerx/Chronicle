// stash_service.go holds the business rules for stashes: who can see one, who
// can change one, and the queries behind the stashes page and the character
// panel. Moving things between holders lives in stash_moves.go.
//
// The service never imports Echo or another plugin. Everything it needs from
// the entities and relations plugins arrives through the small interfaces
// below, wired in internal/app/routes.go.
package armory

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// noMoneyMessage is shown when a character's game system has no money field.
const noMoneyMessage = "This game system has no money field on characters."

// StashDirectory answers the entity questions the stash rules need.
// Implemented by an adapter over entities.EntityService.
type StashDirectory interface {
	// GetEntity returns the entity, or nil (and no error) when it does not
	// exist in campaignID, so a foreign id and a missing id look the same.
	GetEntity(ctx context.Context, campaignID, entityID string) (*EntityRef, error)
	// ListCharacters returns the character-family entities in the campaign
	// that the viewer may see.
	ListCharacters(ctx context.Context, campaignID string, role int, userID string) ([]EntityRef, error)
	// ListCharactersChecked is ListCharacters plus whether a safety bound cut
	// the walk short, for callers (the Share box) that must not drop players
	// silently.
	ListCharactersChecked(ctx context.Context, campaignID string, role int, userID string) (chars []EntityRef, truncated bool, err error)
	// ListItems returns up to limit item entities the viewer may see.
	ListItems(ctx context.Context, campaignID string, role int, userID string, limit int) ([]EntityRef, error)
	// OwnedCharacterIDs returns the entities the user has claimed.
	OwnedCharacterIDs(ctx context.Context, campaignID, userID string) (map[string]bool, error)
}

// HasItemRelation is one "Has Item" relation from a character to an item.
type HasItemRelation struct {
	ID           int
	ItemEntityID string
	ItemName     string
	Metadata     []byte
	DmOnly       bool
	// CreatedBy is the user who made the line; a map handout counts as given
	// only on a line the Director made.
	CreatedBy string
}

// HasItemStore reads and writes the "Has Item" relations that hold a
// character's inventory. Implemented over the relations widget service.
type HasItemStore interface {
	// ListByCharacter returns the character's "Has Item" relations.
	ListByCharacter(ctx context.Context, campaignID, characterID string) ([]HasItemRelation, error)
	// Create adds a Has Item relation (and its In Inventory Of reverse).
	Create(ctx context.Context, campaignID, characterID, itemID, createdBy string, metadata []byte) (int, error)
	// UpdateMetadata overwrites a relation's metadata.
	UpdateMetadata(ctx context.Context, id int, metadata []byte) error
	// UpdateMetadataIf overwrites metadata only while it still equals expected.
	UpdateMetadataIf(ctx context.Context, id int, expected, metadata []byte) (bool, error)
	// Delete removes a relation and its reverse.
	Delete(ctx context.Context, id int) error
}

// UserNamer resolves campaign members' display names.
type UserNamer interface {
	DisplayNames(ctx context.Context, campaignID string, userIDs []string) (map[string]string, error)
}

// StashDeps are the collaborators a stash service needs.
type StashDeps struct {
	Repo       StashRepository
	Directory  StashDirectory
	Visibility EntityVisibilityFilter
	// Items says whether a hero's layout keeps what they carry; nil keeps
	// nothing back.
	Items ItemKeeper
	// Actor says whether a user may act as (move things out of) a character.
	Actor     BuyerAccessChecker
	Fields    EntityFieldUpdater
	Relations HasItemStore
	UserNames UserNamer
	// Events announces finished moves and downtime changes; optional.
	Events StashEventPublisher
	// Handouts lets the GM give a map; without it only items can be given.
	Handouts HandoutStore
	// Notifier tells a player their character was given something; optional.
	Notifier GiveNotifier
	// Shares records the grants players add by sharing a hidden item; nil
	// (the armory plugin's own table did not migrate) turns sharing off.
	Shares ShareStore
	// Auditor writes shares to the campaign's activity log; optional.
	Auditor ShareAuditor
	// Copies keeps what single copies remember (copies.go); nil (the armory
	// plugin's own table did not migrate) leaves every item plain.
	Copies CopyStore
	// Places keeps which container a hero carries each item in (places.go);
	// nil leaves everything in the backpack and the page can't rearrange.
	Places PlaceStore
	// Members re-checks that a waiting request's author is still in the
	// campaign when it is finally settled; nil skips that check.
	Members MemberDirectory
}

// ItemKeeper says which heroes keep the list of what they carry from a reader
// below the Director's team, because their page's layout does. The hero's own
// player is never kept out.
type ItemKeeper interface {
	KeptItemHolders(ctx context.Context, campaignID, userID string, heroIDs []string) (map[string]bool, error)
}

// itemsKept reports whether the hero's list is kept from a. Acting for a hero
// is not enough to read it: a Scribe sees what players see.
func (s *stashService) itemsKept(ctx context.Context, campaignID string, a Actor, heroID string) (bool, error) {
	if a.IsOwner() || s.Items == nil {
		return false, nil
	}
	kept, err := s.Items.KeptItemHolders(ctx, campaignID, a.UserID, []string{heroID})
	return kept[heroID], err
}

// Actor is the calling user as the service sees them. Role is the campaign's
// VisibilityRole (a DM-granted co-DM counts as Owner), so every rule below is
// the same promotion the entity paths apply.
type Actor struct {
	UserID string
	Role   int
}

// IsGM reports Owner or Scribe, who may act for heroes that aren't theirs. It
// says nothing about what they see: stashes and other people's requests need
// IsOwner, because a Scribe sees only what players see.
func (a Actor) IsGM() bool { return a.Role >= permissions.RoleScribe }

// IsOwner reports Owner visibility: the Owner or a DM-granted co-DM. Only
// these answer requests; a Scribe does not.
func (a Actor) IsOwner() bool { return a.Role >= permissions.RoleOwner }

// SeesDmOnly reports whether the actor may see and move DM-only inventory
// lines. It follows Chronicle's DM-only rule (Owner or co-DM), not IsGM: a
// Scribe does not see DM-only content anywhere else.
func (a Actor) SeesDmOnly() bool { return permissions.CanSeeDmOnly(a.Role) }

// StashService defines the contract the handlers call.
type StashService interface {
	// MapGivesFor is the map a Director's give recorded on each of these
	// Has Item lines, by line id (stash_give.go). It is what shows a Player
	// a map.
	MapGivesFor(ctx context.Context, campaignID string, relationIDs []int) (map[int]string, error)

	StashesPage(ctx context.Context, campaignID string, a Actor) (*StashesPageView, error)
	CreateStash(ctx context.Context, campaignID string, a Actor, in CreateStashInput) (*Stash, error)
	UpdateStash(ctx context.Context, campaignID string, a Actor, id int, in UpdateStashInput) error
	DeleteStash(ctx context.Context, campaignID string, a Actor, id int) error
	SetStashViewers(ctx context.Context, campaignID string, a Actor, id int, characterIDs []string) error
	AddStashItem(ctx context.Context, campaignID string, a Actor, id int, itemID string, quantity int) error

	MoveDialog(ctx context.Context, campaignID string, a Actor, kind string, from Endpoint, itemID string) (*MoveDialogView, error)
	Move(ctx context.Context, campaignID string, a Actor, in MoveInput) (*MoveOutcome, error)
	Approve(ctx context.Context, campaignID string, a Actor, moveID int64) (*Move, error)
	Decline(ctx context.Context, campaignID string, a Actor, moveID int64) (*Move, error)

	// GiveDialog feeds the Give box. Owner visibility only.
	GiveDialog(ctx context.Context, campaignID string, a Actor, characterID, itemID, query string) (*GiveDialogView, error)
	// Give hands a character an Armory item or a map. Owner visibility only.
	Give(ctx context.Context, campaignID string, a Actor, in GiveInput) (*GiveOutcome, error)
	// CanShareMaps, MapShare, SetMapShare and ShareMapWithAll are the map
	// page's Share list (map_share.go).
	CanShareMaps(a Actor) bool
	MapShare(ctx context.Context, campaignID string, a Actor, mapID string) (*MapShareView, error)
	SetMapShare(ctx context.Context, campaignID string, a Actor, mapID, characterID string, on bool) (string, error)
	ShareMapWithAll(ctx context.Context, campaignID string, a Actor, mapID string) (string, error)
	// SetCarried sets how many of an Armory item a character carries, as a
	// give or a take with its history line. Owner visibility only.
	SetCarried(ctx context.Context, campaignID string, a Actor, characterID, itemID string, qty int) (*CarriedCount, error)
	// Pay adds coins to a character's sheet. Owner visibility only.
	Pay(ctx context.Context, campaignID string, a Actor, in PayInput) (*PayOutcome, error)

	// ShareBox feeds the "Who else can see <item>?" box for an item the
	// character holds. The holder's player or Owner visibility only.
	ShareBox(ctx context.Context, campaignID string, a Actor, characterID, itemID string) (*ShareBoxView, error)
	// Share lets exactly userIDs (other players of the campaign) see the
	// item, adding and taking back only grants sharing made.
	Share(ctx context.Context, campaignID string, a Actor, characterID, itemID string, userIDs []string) (*ShareOutcome, error)

	// Destinations lists the places the actor may send a move to from `from`.
	Destinations(ctx context.Context, campaignID string, a Actor, kind string, from Endpoint) ([]MoveDestination, error)
	// PendingRequests lists the requests waiting for an answer, with names
	// redacted for the actor. Only Owner visibility may ask.
	PendingRequests(ctx context.Context, campaignID string, a Actor) ([]MoveLine, error)

	IsDowntimeOpen(ctx context.Context, campaignID string) (bool, error)
	SetDowntime(ctx context.Context, campaignID string, a Actor, open bool) (DowntimeResult, error)

	// CharacterPanel returns nil when the viewer has no business with the
	// character's items and money (not a character, or not theirs).
	CharacterPanel(ctx context.Context, campaignID string, a Actor, characterID string) (*CharacterPanelView, error)
	CharacterHistory(ctx context.Context, campaignID string, a Actor, characterID string) ([]MoveLine, error)
	AddLogNote(ctx context.Context, campaignID string, a Actor, characterID string, in LogNoteInput) error
	DeleteLogNote(ctx context.Context, campaignID string, a Actor, characterID string, lineID string) error
	// SetPlace puts an item the character holds in one of their containers.
	// The character's player or a GM only; it changes no count.
	SetPlace(ctx context.Context, campaignID string, a Actor, characterID, itemID string, p Place) error
	StashHistory(ctx context.Context, campaignID string, a Actor, stashID int) ([]MoveLine, error)

	// CraftPack reads what a character carries and how they pay, for a
	// crafting project. The character's player or a GM only.
	CraftPack(ctx context.Context, campaignID string, a Actor, characterID string) (*CraftPack, error)
	// CraftSpend takes a project's materials and cost, all or nothing.
	CraftSpend(ctx context.Context, campaignID string, a Actor, in CraftSpendInput) (*CraftSpendOutcome, error)
	// CraftGive puts a finished project's item in the character's pack.
	CraftGive(ctx context.Context, campaignID string, a Actor, characterID, itemID string, qty int, label string, m Memory) error
	// CraftGiveFor puts an item in a character's pack for a hero the actor
	// may act for, with the history line given.
	CraftGiveFor(ctx context.Context, campaignID string, a Actor, actingFor, characterID, itemID string, qty int, why string, m Memory) error
	// SpoilGive puts what a hero took or harvested from the spoils tray in
	// their pack.
	SpoilGive(ctx context.Context, campaignID string, a Actor, characterID, itemID string, qty int, harvested bool, m Memory) error
	// GoOff turns the remembered copies due by day into what they become.
	GoOff(ctx context.Context, campaignID string, a Actor, day int64) (int, error)
}

// DowntimeResult counts what opening downtime did to waiting requests.
type DowntimeResult struct {
	Applied int
	Failed  int
}

type stashService struct {
	StashDeps
	locks campaignLocks
	// purchases is set by NewShopBuyService. It is how opening downtime reaches
	// waiting purchase requests, and how the stashes page and character history
	// show them. Nil when buying is not wired (tests, a bus-less setup).
	purchases purchaseRequests
	// crafts says whether the hero page carries the crafting bench; set by
	// SetCraftGate once the crafting plugin is built, nil while it is off.
	crafts CraftGate
	// notes and nights feed the hero's log (hero_log.go); nil while off.
	notes  HeroLogStore
	nights NightLister
	// nightLog is nil until the sessions plugin is wired.
	nightLog HeroNightLog
}

// CraftGate answers whether the viewer may work crafting for a character and
// the campaign has crafting on. It keeps the armory from importing the
// crafting plugin; the answer is the Crafting block's own rule.
type CraftGate interface {
	CanCraft(ctx context.Context, campaignID, characterID string, a Actor) bool
}

// SetCraftGate turns the "On the bench" container on for character panels.
func (s *stashService) SetCraftGate(g CraftGate) { s.crafts = g }

// purchaseRequests is the stash service's view of the shop-buy side. The
// sweep runs with the campaign lock already held by the caller.
type purchaseRequests interface {
	// sweepRequests applies every waiting request, oldest first, and reports
	// how many went through and how many did not.
	sweepRequests(ctx context.Context, campaignID, decidedBy string) (applied, failed int)
	// pendingLines lists waiting requests for the Owner's page.
	pendingLines(ctx context.Context, campaignID string, a Actor) ([]PurchaseRequestLine, error)
	// buyerHistory lists a character's requests as history lines the actor may see.
	buyerHistory(ctx context.Context, campaignID string, a Actor, buyerID string, limit int) ([]MoveLine, error)
}

// mergeHistory interleaves two newest-first history lists, keeping the order.
func mergeHistory(moves, extra []MoveLine) []MoveLine {
	if len(extra) == 0 {
		return moves
	}
	out := append(append([]MoveLine(nil), moves...), extra...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

// NewStashService creates the stash service. It returns the concrete type so
// the shop-buy service can take the same per-campaign lock as the stash moves.
func NewStashService(deps StashDeps) *stashService {
	return &stashService{StashDeps: deps}
}

// campaignLocks serializes balance changes per campaign. The deployment is a
// single instance, so an in-process lock is enough to stop two applies from
// both spending the same item; the conditional SQL debits are the second line.
type campaignLocks struct {
	m sync.Map // campaign id -> *sync.Mutex
}

func (l *campaignLocks) lock(campaignID string) func() {
	v, _ := l.m.LoadOrStore(campaignID, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// --- access helpers ---

func forbidden() error { return apperror.NewForbidden("You can't do that.") }

// notFound hides whether an id exists in another campaign. The message is
// shown to the user as it is, so it is a whole sentence, never a bare noun.
func notFound(what string) error {
	return apperror.NewNotFound(fmt.Sprintf("That %s couldn't be found. It may have been deleted; refresh the page and try again.", what))
}

// loadCharacter returns a character-family entity in the campaign, else NotFound.
func (s *stashService) loadCharacter(ctx context.Context, campaignID, id string) (*EntityRef, error) {
	ref, err := s.Directory.GetEntity(ctx, campaignID, id)
	if err != nil {
		return nil, err
	}
	if ref == nil || !ref.IsCharacter {
		return nil, notFound("character")
	}
	return ref, nil
}

// canAct reports whether the actor may move things out of the character. A
// Scribe acts for any hero they can see; a hero page hidden from them is
// neither readable nor changeable through its belongings (ADR-070).
func (s *stashService) canAct(ctx context.Context, campaignID string, a Actor, characterID string) (bool, error) {
	if a.IsOwner() {
		return true, nil
	}
	if a.IsGM() {
		return s.viewable(ctx, campaignID, a, characterID)
	}
	if s.Actor == nil {
		return false, nil
	}
	return s.Actor.CanUserActAsBuyer(ctx, campaignID, characterID, a.UserID, a.Role)
}

// viewable reports whether the actor may see the entity.
func (s *stashService) viewable(ctx context.Context, campaignID string, a Actor, id string) (bool, error) {
	if a.IsOwner() {
		return true, nil
	}
	m, err := s.Visibility.FilterViewableEntityIDs(ctx, campaignID, []string{id}, a.Role, a.UserID)
	if err != nil {
		return false, err
	}
	return m[id], nil
}

// playersSee reports whether a page's name may go into text other people read:
// only when every player may open the page. It answers no when it can't tell.
func (s *stashService) playersSee(ctx context.Context, campaignID, id string) bool {
	if s.Visibility == nil {
		return false
	}
	m, err := s.Visibility.FilterViewableEntityIDs(ctx, campaignID, []string{id}, permissions.RolePlayer, "")
	if err != nil {
		slog.Warn("armory: checking who sees a page failed; it is not named",
			slog.String("campaign_id", campaignID), slog.Any("error", err))
		return false
	}
	return m[id]
}

// markReadable sets CanRead on the items whose pages the viewer may open.
// A failure only costs the links; the panel still shows.
func (s *stashService) markReadable(ctx context.Context, campaignID string, a Actor, held []HeldItem) {
	if len(held) == 0 {
		return
	}
	if a.IsOwner() {
		for i := range held {
			held[i].CanRead = true
		}
		return
	}
	if s.Visibility == nil {
		return
	}
	ids := make([]string, len(held))
	for i := range held {
		ids[i] = held[i].ItemID
	}
	seen, err := s.Visibility.FilterViewableEntityIDs(ctx, campaignID, ids, a.Role, a.UserID)
	if err != nil {
		slog.Warn("panel: could not check which items can be read", slog.Any("error", err))
		return
	}
	for i := range held {
		held[i].CanRead = seen[held[i].ItemID]
	}
}

// stashVisible reports whether the actor sees the stash: the owner and co-DMs
// always do, anyone else when they own (claimed) one of its viewer characters.
func (s *stashService) stashVisible(ctx context.Context, campaignID string, a Actor, viewers []string) (bool, error) {
	if a.IsOwner() {
		return true, nil
	}
	if len(viewers) == 0 {
		return false, nil
	}
	owned, err := s.Directory.OwnedCharacterIDs(ctx, campaignID, a.UserID)
	if err != nil {
		return false, err
	}
	for _, v := range viewers {
		if owned[v] {
			return true, nil
		}
	}
	return false, nil
}

// visibleStash loads a stash the actor can see, else NotFound — an unseen
// stash looks exactly like a missing one.
func (s *stashService) visibleStash(ctx context.Context, campaignID string, a Actor, id int) (*Stash, error) {
	st, err := s.Repo.GetStash(ctx, campaignID, id)
	if err != nil {
		return nil, err
	}
	if a.IsOwner() {
		return st, nil
	}
	all, err := s.Repo.ListViewers(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	ok, err := s.stashVisible(ctx, campaignID, a, all[id])
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, notFound("stash")
	}
	return st, nil
}

// --- GM management ---

func cleanName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", apperror.NewBadRequest("Give the stash a name.")
	}
	if utf8.RuneCountInString(s) > maxStashName {
		return "", apperror.NewBadRequest("The stash name is too long.")
	}
	return s, nil
}

func cleanLocation(s string) (string, error) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > maxStashLocation {
		return "", apperror.NewBadRequest("The location is too long.")
	}
	return s, nil
}

func (s *stashService) CreateStash(ctx context.Context, campaignID string, a Actor, in CreateStashInput) (*Stash, error) {
	if err := s.requireOwner(a); err != nil {
		return nil, err
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return nil, err
	}
	loc, err := cleanLocation(in.Location)
	if err != nil {
		return nil, err
	}
	st := &Stash{CampaignID: campaignID, Name: name, Location: loc, CreatedBy: a.UserID}
	if err := s.Repo.CreateStash(ctx, st); err != nil {
		return nil, err
	}
	return st, nil
}

func (s *stashService) UpdateStash(ctx context.Context, campaignID string, a Actor, id int, in UpdateStashInput) error {
	if err := s.requireOwner(a); err != nil {
		return err
	}
	cur, err := s.Repo.GetStash(ctx, campaignID, id)
	if err != nil {
		return err
	}
	// Absent keeps, null clears (location only: a name can't be empty), a
	// value replaces. Merging onto the stored row is what lets a rename-only
	// push leave the location alone.
	name, err := cleanName(in.Name.Val(cur.Name))
	if err != nil {
		return err
	}
	var curLoc *string
	if cur.Location != "" {
		curLoc = &cur.Location
	}
	loc := ""
	if p := in.Location.Ptr(curLoc); p != nil {
		loc = *p
	}
	loc, err = cleanLocation(loc)
	if err != nil {
		return err
	}
	cur.Name, cur.Location = name, loc
	return s.Repo.UpdateStash(ctx, cur)
}

func (s *stashService) DeleteStash(ctx context.Context, campaignID string, a Actor, id int) error {
	if err := s.requireOwner(a); err != nil {
		return err
	}
	unlock := s.locks.lock(campaignID)
	defer unlock()
	return s.Repo.DeleteStash(ctx, campaignID, id)
}

func (s *stashService) SetStashViewers(ctx context.Context, campaignID string, a Actor, id int, characterIDs []string) error {
	if err := s.requireOwner(a); err != nil {
		return err
	}
	if _, err := s.Repo.GetStash(ctx, campaignID, id); err != nil {
		return err
	}
	seen := map[string]bool{}
	clean := make([]string, 0, len(characterIDs))
	for _, cid := range characterIDs {
		cid = strings.TrimSpace(cid)
		if cid == "" || seen[cid] {
			continue
		}
		seen[cid] = true
		// Only characters of this campaign can see a stash.
		if _, err := s.loadCharacter(ctx, campaignID, cid); err != nil {
			return err
		}
		clean = append(clean, cid)
	}
	return s.Repo.SetViewers(ctx, campaignID, id, clean)
}

func (s *stashService) AddStashItem(ctx context.Context, campaignID string, a Actor, id int, itemID string, quantity int) error {
	if err := s.requireOwner(a); err != nil {
		return err
	}
	if quantity < 1 || quantity > maxMoveQuantity {
		return apperror.NewBadRequest("Enter a quantity of at least 1.")
	}
	if _, err := s.Repo.GetStash(ctx, campaignID, id); err != nil {
		return err
	}
	ref, err := s.Directory.GetEntity(ctx, campaignID, itemID)
	if err != nil {
		return err
	}
	if ref == nil || !ref.IsItem {
		return notFound("item")
	}
	unlock := s.locks.lock(campaignID)
	defer unlock()
	return s.Repo.CreditItem(ctx, campaignID, id, itemID, quantity)
}

// --- stashes page ---

func (s *stashService) IsDowntimeOpen(ctx context.Context, campaignID string) (bool, error) {
	d, err := s.Repo.GetDowntime(ctx, campaignID)
	if err != nil {
		return false, err
	}
	return d.IsOpen, nil
}

func (s *stashService) StashesPage(ctx context.Context, campaignID string, a Actor) (*StashesPageView, error) {
	open, err := s.IsDowntimeOpen(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	stashes, err := s.Repo.ListStashes(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	viewers, err := s.Repo.ListViewers(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	items, err := s.Repo.ListItems(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	chars, err := s.Directory.ListCharacters(ctx, campaignID, a.Role, a.UserID)
	if err != nil {
		return nil, err
	}
	charName := map[string]string{}
	for _, c := range chars {
		charName[c.ID] = c.Name
	}

	var owned map[string]bool
	if !a.IsOwner() {
		if owned, err = s.Directory.OwnedCharacterIDs(ctx, campaignID, a.UserID); err != nil {
			return nil, err
		}
	}

	// Items a player can't see are left out, so the page never offers a Move
	// the service would refuse, and a GM-secret item never leaks by name.
	itemNames := map[string]string{}
	var visibleItems map[string]bool
	if !a.IsOwner() {
		ids := map[string]bool{}
		for _, rows := range items {
			for _, r := range rows {
				ids[r.ItemEntityID] = true
			}
		}
		if len(ids) > 0 {
			list := make([]string, 0, len(ids))
			for id := range ids {
				list = append(list, id)
			}
			if visibleItems, err = s.Visibility.FilterViewableEntityIDs(ctx, campaignID, list, a.Role, a.UserID); err != nil {
				return nil, err
			}
		}
	}
	itemName := func(id string) (string, bool) {
		if n, ok := itemNames[id]; ok {
			return n, n != ""
		}
		ref, err := s.Directory.GetEntity(ctx, campaignID, id)
		name := ""
		if err == nil && ref != nil {
			name = ref.Name
		}
		itemNames[id] = name
		return name, name != ""
	}

	view := &StashesPageView{
		CampaignID:   campaignID,
		DowntimeOpen: open,
		CanManage:    a.IsOwner(),
		CanApprove:   a.IsOwner(),
	}
	for _, st := range stashes {
		if !a.IsOwner() {
			seen := false
			for _, v := range viewers[st.ID] {
				if owned[v] {
					seen = true
					break
				}
			}
			if !seen {
				continue
			}
		}
		sv := StashView{Stash: st}
		for _, cid := range viewers[st.ID] {
			name, ok := charName[cid]
			if !ok {
				name = "another character"
			}
			sv.Viewers = append(sv.Viewers, NamedRef{ID: cid, Name: name})
		}
		// One read of the stash's remembered copies, fitted per item below.
		remembered := map[string][]Copy{}
		if s.Copies != nil {
			cs, err := s.Copies.List(ctx, campaignID, HolderStash, StashEndpoint(st.ID).ID, "")
			if err != nil {
				return nil, err
			}
			for _, c := range cs {
				remembered[c.ItemID] = append(remembered[c.ItemID], c)
			}
		}
		for _, r := range items[st.ID] {
			if visibleItems != nil && !visibleItems[r.ItemEntityID] {
				continue
			}
			name, ok := itemName(r.ItemEntityID)
			if !ok {
				continue
			}
			sv.Items = append(sv.Items, StashItemView{ItemID: r.ItemEntityID, Name: name, Quantity: r.Quantity, Copies: fitCopies(remembered[r.ItemEntityID], r.Quantity)})
		}
		sort.Slice(sv.Items, func(i, j int) bool { return strings.ToLower(sv.Items[i].Name) < strings.ToLower(sv.Items[j].Name) })
		view.Stashes = append(view.Stashes, sv)
	}

	if a.IsOwner() {
		for _, c := range chars {
			view.Characters = append(view.Characters, NamedRef{ID: c.ID, Name: c.Name})
		}
		cat, err := s.Directory.ListItems(ctx, campaignID, a.Role, a.UserID, 500)
		if err != nil {
			return nil, err
		}
		for _, it := range cat {
			view.Items = append(view.Items, NamedRef{ID: it.ID, Name: it.Name})
		}
	}

	if a.IsOwner() {
		pending, err := s.Repo.ListPending(ctx, campaignID)
		if err != nil {
			return nil, err
		}
		if view.Pending, err = s.lines(ctx, campaignID, a, pending); err != nil {
			return nil, err
		}
		if s.purchases != nil {
			if view.PendingPurchases, err = s.purchases.pendingLines(ctx, campaignID, a); err != nil {
				return nil, err
			}
		}
	}
	return view, nil
}

// --- history ---

// hiddenItemName stands for an item whose page the reader can't open.
const hiddenItemName = "an item you haven't seen"

// lines resolves names for a set of moves. Names of entities the actor can't
// see, and of stashes they can't see, are replaced rather than leaked.
func (s *stashService) lines(ctx context.Context, campaignID string, a Actor, moves []Move) ([]MoveLine, error) {
	if len(moves) == 0 {
		return nil, nil
	}
	ids := map[string]bool{}
	users := map[string]bool{}
	for _, m := range moves {
		if m.ItemEntityID != "" {
			ids[m.ItemEntityID] = true
		}
		for _, e := range []Endpoint{m.From, m.To} {
			if e.Kind == EndpointCharacter {
				ids[e.ID] = true
			}
		}
		users[m.RequestedBy] = true
	}
	var viewable map[string]bool
	if !a.IsOwner() && len(ids) > 0 {
		list := make([]string, 0, len(ids))
		for id := range ids {
			list = append(list, id)
		}
		var err error
		if viewable, err = s.Visibility.FilterViewableEntityIDs(ctx, campaignID, list, a.Role, a.UserID); err != nil {
			return nil, err
		}
	}
	entityName := func(id string) string {
		if viewable != nil && !viewable[id] {
			return "someone"
		}
		ref, err := s.Directory.GetEntity(ctx, campaignID, id)
		if err != nil || ref == nil {
			return "something that was removed"
		}
		return ref.Name
	}

	stashNames := map[string]string{}
	if sl, err := s.Repo.ListStashes(ctx, campaignID); err == nil {
		var vs map[int][]string
		if !a.IsOwner() {
			vs, _ = s.Repo.ListViewers(ctx, campaignID)
		}
		for _, st := range sl {
			if !a.IsOwner() {
				if ok, _ := s.stashVisible(ctx, campaignID, a, vs[st.ID]); !ok {
					continue
				}
			}
			stashNames[StashEndpoint(st.ID).ID] = st.Name
		}
	}
	endpointName := func(e Endpoint) string {
		if e.Kind == EndpointStash {
			if n, ok := stashNames[e.ID]; ok {
				return n
			}
			return "a stash"
		}
		return entityName(e.ID)
	}

	userList := make([]string, 0, len(users))
	for u := range users {
		userList = append(userList, u)
	}
	var userNames map[string]string
	if s.UserNames != nil {
		userNames, _ = s.UserNames.DisplayNames(ctx, campaignID, userList)
	}

	out := make([]MoveLine, 0, len(moves))
	for _, m := range moves {
		l := MoveLine{Move: m, FromName: endpointName(m.From), ToName: endpointName(m.To)}
		if m.ItemEntityID != "" {
			l.ItemName = entityName(m.ItemEntityID)
		}
		l.RequesterName = userNames[m.RequestedBy]
		if viewable != nil && m.ItemEntityID != "" && !viewable[m.ItemEntityID] {
			// A stored line names the item as it was written, so a reader who
			// can't open the item's page gets a line without it. A deleted
			// page may have been a hidden one, so it is not named either.
			l.ItemName = hiddenItemName
			if ref, err := s.Directory.GetEntity(ctx, campaignID, m.ItemEntityID); err == nil && ref == nil {
				l.ItemName = "an item that was removed"
			}
			if m.IsGive() && m.Reason != "" {
				l.Reason = unnamedReason(m.Reason, m.Quantity, l.ItemName)
			}
		}
		if m.IsGive() && m.Reason != "" {
			l.Summary = l.Reason
		} else if m.IsGive() {
			recipient := false
			if !a.IsGM() {
				if c, err := s.Directory.GetEntity(ctx, campaignID, m.To.ID); err == nil && c != nil {
					recipient = c.OwnerUserID != "" && c.OwnerUserID == a.UserID
				}
			}
			l.Summary = giveSummary(l, a.IsGM(), recipient, a.UserID, l.RequesterName)
		}
		if l.RequesterName == "" {
			l.RequesterName = "A player"
		}
		out = append(out, l)
	}
	return out, nil
}

// giveVerbs start the history lines sync, crafting and the GM's own changes
// write. Each is followed by how many and which item.
var giveVerbs = []string{"Used", "Made", "Enchanted", "Harvested", "Took", "Got", "The GM took away"}

// unnamedReason retells a stored line without the names in it, keeping only
// whether the item was gained or lost.
func unnamedReason(reason string, qty int, item string) string {
	for _, v := range giveVerbs {
		if rest, ok := strings.CutPrefix(reason, v+" "); ok && rest != "" && rest[0] >= '0' && rest[0] <= '9' {
			return fmt.Sprintf("%s %d × %s", v, qty, item)
		}
	}
	return fmt.Sprintf("%d × %s came or went", qty, item)
}

// ownPending drops other people's pending requests for viewers who may not
// answer them; applied, declined and failed rows stay.
func ownPending(a Actor, moves []Move) []Move {
	if a.IsOwner() {
		return moves
	}
	out := moves[:0:0]
	for _, m := range moves {
		if m.Status == MovePending && m.RequestedBy != a.UserID {
			continue
		}
		out = append(out, m)
	}
	return out
}

func (s *stashService) PendingRequests(ctx context.Context, campaignID string, a Actor) ([]MoveLine, error) {
	if !a.IsOwner() {
		return nil, forbidden()
	}
	pending, err := s.Repo.ListPending(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	return s.lines(ctx, campaignID, a, pending)
}

func (s *stashService) CharacterHistory(ctx context.Context, campaignID string, a Actor, characterID string) ([]MoveLine, error) {
	ref, err := s.loadCharacter(ctx, campaignID, characterID)
	if err != nil {
		return nil, err
	}
	ok, err := s.canAct(ctx, campaignID, a, ref.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, notFound("character")
	}
	if kept, err := s.itemsKept(ctx, campaignID, a, ref.ID); err != nil {
		return nil, err
	} else if kept {
		return nil, notFound("character")
	}
	ep := Endpoint{Kind: EndpointCharacter, ID: ref.ID}
	moves, err := s.Repo.ListMoves(ctx, campaignID, MoveFilter{Endpoint: &ep, Limit: historyPageSize})
	if err != nil {
		return nil, err
	}
	lines, err := s.lines(ctx, campaignID, a, ownPending(a, moves))
	if err != nil {
		return nil, err
	}
	extra, err := s.buyerHistory(ctx, campaignID, a, ref.ID, historyPageSize)
	if err != nil {
		return nil, err
	}
	if lines = mergeHistory(lines, extra); len(lines) > historyPageSize {
		lines = lines[:historyPageSize]
	}
	return lines, nil
}

// buyerHistory is the purchase-request part of a character's history.
func (s *stashService) buyerHistory(ctx context.Context, campaignID string, a Actor, buyerID string, limit int) ([]MoveLine, error) {
	if s.purchases == nil {
		return nil, nil
	}
	return s.purchases.buyerHistory(ctx, campaignID, a, buyerID, limit)
}

func (s *stashService) StashHistory(ctx context.Context, campaignID string, a Actor, stashID int) ([]MoveLine, error) {
	if _, err := s.visibleStash(ctx, campaignID, a, stashID); err != nil {
		return nil, err
	}
	ep := StashEndpoint(stashID)
	moves, err := s.Repo.ListMoves(ctx, campaignID, MoveFilter{Endpoint: &ep, Limit: historyPageSize})
	if err != nil {
		return nil, err
	}
	return s.lines(ctx, campaignID, a, ownPending(a, moves))
}

// --- character panel ---

func (s *stashService) CharacterPanel(ctx context.Context, campaignID string, a Actor, characterID string) (*CharacterPanelView, error) {
	ref, err := s.Directory.GetEntity(ctx, campaignID, characterID)
	if err != nil {
		return nil, err
	}
	if ref == nil {
		return nil, notFound("character")
	}
	if !ref.IsCharacter {
		return nil, nil
	}
	ok, err := s.canAct(ctx, campaignID, a, ref.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	// Acting for a hero is not seeing it: a page hidden from the viewer
	// shows no panel, so its name and log never reach them.
	seen, err := s.viewable(ctx, campaignID, a, ref.ID)
	if err != nil {
		return nil, err
	}
	if !seen {
		return nil, nil
	}
	if kept, err := s.itemsKept(ctx, campaignID, a, ref.ID); err != nil || kept {
		return nil, err
	}
	open, err := s.IsDowntimeOpen(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	view := &CharacterPanelView{CampaignID: campaignID, Character: *ref, DowntimeOpen: open, CanGive: a.IsOwner()}

	held, err := s.carried(ctx, campaignID, a, ref.ID)
	if err != nil {
		return nil, err
	}
	s.markMaps(ctx, campaignID, held)
	s.markShares(ctx, campaignID, a, ref, held)
	s.markReadable(ctx, campaignID, a, held)
	if s.Places != nil {
		placed, err := s.Places.List(ctx, campaignID, ref.ID)
		if err != nil {
			return nil, err
		}
		for i := range held {
			if p, ok := placed[held[i].ItemID]; ok {
				held[i].Place = p
			}
		}
		view.CanPlace = true
	}
	for i := range held {
		if held[i].Place == "" {
			held[i].Place = PlacePack
		}
	}
	view.Items = held
	view.CanCraft = s.crafts != nil && s.crafts.CanCraft(ctx, campaignID, ref.ID, a)
	if s.notes != nil {
		view.HasLog, view.CanDirect = true, a.SeesDmOnly()
		if view.Log, err = s.heroLog(ctx, campaignID, a, ref); err != nil {
			return nil, err
		}
		if view.Write, err = s.heroWrite(ctx, campaignID, a, ref); err != nil {
			return nil, err
		}
	}

	if ref.MoneyKey != "" {
		bal, err := s.characterMoney(ctx, ref)
		if err != nil {
			return nil, err
		}
		view.HasMoney, view.Money = true, bal
	}

	ep := Endpoint{Kind: EndpointCharacter, ID: ref.ID}
	moves, err := s.Repo.ListMoves(ctx, campaignID, MoveFilter{Endpoint: &ep, Limit: panelHistorySize + 1})
	if err != nil {
		return nil, err
	}
	lines, err := s.lines(ctx, campaignID, a, ownPending(a, moves))
	if err != nil {
		return nil, err
	}
	extra, err := s.buyerHistory(ctx, campaignID, a, ref.ID, panelHistorySize+1)
	if err != nil {
		return nil, err
	}
	// Moves and purchase requests share one newest-first list; "more" is
	// decided after merging so a long run of either kind is not cut silently.
	lines = mergeHistory(lines, extra)
	if len(lines) > panelHistorySize {
		view.HistoryMore = true
		lines = lines[:panelHistorySize]
	}
	if view.HasLog {
		// The log carries the item facts; money edits, purchase requests and
		// anything not yet applied stay here.
		kept := lines[:0:0]
		for _, l := range lines {
			if l.Purchase || l.Kind == MoveKindMoney || l.Status != MoveApplied {
				kept = append(kept, l)
			}
		}
		lines = kept
	}
	view.History = lines
	return view, nil
}

// SetPlace puts a held item in one of the character's containers.
func (s *stashService) SetPlace(ctx context.Context, campaignID string, a Actor, characterID, itemID string, p Place) error {
	if s.Places == nil {
		return apperror.NewBadRequest("Items can't be rearranged right now.")
	}
	ok, err := s.canAct(ctx, campaignID, a, characterID)
	if err != nil {
		return err
	}
	if !ok {
		return forbidden()
	}
	rel, err := s.hasItem(ctx, campaignID, characterID, itemID, a.SeesDmOnly())
	if err != nil {
		return err
	}
	if rel == nil {
		return notFound("item")
	}
	return s.Places.Set(ctx, campaignID, characterID, itemID, p)
}
