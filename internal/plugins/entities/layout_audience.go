package entities

// What a page's layout keeps for the Director's team. A layout can place a
// block for the Director only; every route that sends what such a block shows
// asks here, so a page never tells a reader by another way what it does not
// show them.

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// entryBlock is the block type that shows a page's text.
const entryBlock = "entry"

// The kinds of block whose content is also served at an address of its own.
const (
	fieldsBlock = "attributes"
	imageBlock  = "image"
	coverBlock  = "cover_image"
	// NotesBlock shows the page's player notes, and PostsBlock its posts.
	NotesBlock = "entity_notes"
	PostsBlock = "posts"
	// TrackersBlock shows the page's trackers, and RecipeBlock the trackers
	// of the one homebrew recipe its config names.
	TrackersBlock = "trackers"
	RecipeBlock   = "homebrew_recipe"
	recipeIDKey   = "recipe_id"
)

// RecipeTrackers is the kind of block that shows one homebrew recipe's
// trackers on a page: the recipe's own block where the layout places it, else
// the Trackers block, which lists every tracker.
func RecipeTrackers(recipeID string) string { return RecipeBlock + ":" + recipeID }

// characterSheetBlock is the core sheet, which shows the page's text, picture
// and fields together.
const characterSheetBlock = "character_surface"

// extWidgetBlock is an add-on's own widget. What it reads can't be told, so
// it counts as showing the page's fields.
const extWidgetBlock = "ext_widget"

// LayoutAudience says which pages keep a kind of block for the Director's
// team. EntityService is one.
type LayoutAudience interface {
	KeptFromPlayers(ctx context.Context, block string, pages ...*Entity) map[string]bool
}

// KeptFromPlayers returns, by page id, the pages whose worn layout places this
// kind of block only where the Director's team sees it. A page whose category
// can't be read counts as keeping it. Callers serving the owner or a Co-DM
// have no need to ask.
func (s *entityService) KeptFromPlayers(ctx context.Context, block string, pages ...*Entity) map[string]bool {
	kept := map[string]bool{}
	categories := map[int]*blockAudience{}
	for _, e := range pages {
		if e == nil {
			continue
		}
		a, ok := categories[e.EntityTypeID]
		if !ok {
			a = s.audienceOf(ctx, e.EntityTypeID, block)
			categories[e.EntityTypeID] = a
		}
		layout, onMain := a.main, true
		if a.differs || (a.main && a.drawsOver() && len(a.named) > 0) {
			_, key := s.pageLayouts.Worn(ctx, e, a.et)
			if k, named := a.named[key]; named {
				layout, onMain = k, false
			}
		}
		if layout && (!onMain || !a.drawsOver() || !s.systemDrawsPage(ctx, a, e)) {
			kept[e.ID] = true
		}
	}
	return kept
}

// drawsOver reports whether a game system may draw a page of the category in
// place of its main layout, with a sheet that shows this kind of block. Its
// sheet shows no text of the page, so the layout still decides the text.
func (a *blockAudience) drawsOver() bool {
	return a.block != entryBlock && a.block != coverBlock && (a.heroes || a.npcs)
}

func (s *entityService) systemDrawsPage(ctx context.Context, a *blockAudience, e *Entity) bool {
	if a.heroes == a.npcs || isPlayersCharacter(e) {
		return a.heroes
	}
	if s.npcTypes == nil {
		return a.heroes
	}
	ids, err := s.npcTypes(ctx, a.et.CampaignID)
	if err != nil {
		slog.Warn("reading the NPC list failed; the page counts as a hero's",
			slog.String("entity_id", e.ID), slog.Any("error", err))
		return a.heroes
	}
	if slices.Contains(ids, a.et.ID) {
		return a.npcs
	}
	return a.heroes
}

// NPCTypeLister names the categories on a campaign's NPC list, whose pages a
// game system does not draw as heroes.
type NPCTypeLister func(ctx context.Context, campaignID string) ([]int, error)

// SetNPCTypes wires the campaign's NPC list.
func (s *entityService) SetNPCTypes(f NPCTypeLister) { s.npcTypes = f }

// withoutKeptText drops the pages whose text is kept for the Director's team,
// for an answer that says what a page's text holds.
func (s *entityService) withoutKeptText(ctx context.Context, pages []Entity) []Entity {
	ptrs := make([]*Entity, len(pages))
	for i := range pages {
		ptrs[i] = &pages[i]
	}
	kept := s.KeptFromPlayers(ctx, entryBlock, ptrs...)
	out := make([]Entity, 0, len(pages))
	for _, p := range pages {
		if !kept[p.ID] {
			out = append(out, p)
		}
	}
	return out
}

// blockAudience is which of a category's layouts keep one kind of block.
type blockAudience struct {
	block string
	et    *EntityType
	main  bool
	named map[string]bool
	// differs is set when the page's own choice of layout decides.
	differs bool
	// heroes and npcs: a game system draws such pages of the category itself.
	heroes, npcs bool
}

// audienceMemo holds the categories read while several kinds of block are
// asked about at once.
type audienceMemo map[int]*memoType

type memoType struct {
	et *EntityType
	pl PageLayouts
}

type audienceMemoKey struct{}

func (s *entityService) audienceOf(ctx context.Context, typeID int, block string) *blockAudience {
	memo, _ := ctx.Value(audienceMemoKey{}).(audienceMemo)
	t, ok := memo[typeID]
	if !ok {
		et, err := s.types.FindByID(ctx, typeID)
		if err != nil || et == nil {
			slog.Warn("reading a category's layout failed; its pages' blocks are kept for the Director",
				slog.Int("entity_type_id", typeID), slog.Any("error", err))
			return &blockAudience{main: true}
		}
		t = &memoType{et: et}
		if s.pageLayouts != nil {
			t.pl = s.pageLayouts.ForType(ctx, et)
		}
		if memo != nil {
			memo[typeID] = t
		}
	}
	return newBlockAudience(ctx, t.et, t.pl, block)
}

func newBlockAudience(ctx context.Context, et *EntityType, pl PageLayouts, block string) *blockAudience {
	a := &blockAudience{block: block, et: et, main: blockKeptFromPlayers(et, et.Layout, block), named: map[string]bool{},
		heroes: systemDraws(ctx, et, false), npcs: systemDraws(ctx, et, true)}
	for _, l := range pl.Extra {
		a.named[l.Key] = blockKeptFromPlayers(et, l.Layout, block)
		a.differs = a.differs || a.named[l.Key] != a.main
	}
	return a
}

// categoriesKeepingText lists the categories where a page may keep its text or
// its fields for the Director's team. Search matches one column that holds
// both for every reader, so below the Director's team it leaves these
// categories' words out whole.
func (s *entityService) categoriesKeepingText(ctx context.Context, campaignID string, role int) ([]int, error) {
	if role >= permissions.RoleOwner {
		return nil, nil
	}
	types, err := s.types.ListByCampaign(ctx, campaignID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("reading categories for a search: %w", err))
	}
	var named map[int]PageLayouts
	if s.pageLayouts != nil {
		named = s.pageLayouts.ForCampaign(ctx, campaignID)
	}
	var out []int
	for i := range types {
		for _, block := range []string{entryBlock, fieldsBlock} {
			a := newBlockAudience(ctx, &types[i], named[types[i].ID], block)
			if (a.main && (!a.heroes || !a.npcs || !a.drawsOver())) || a.differs {
				out = append(out, types[i].ID)
				break
			}
		}
	}
	return out, nil
}

// blockKeptFromPlayers reports whether a layout shows what a kind of block
// shows only where the Director's team sees it.
func blockKeptFromPlayers(et *EntityType, l EntityTypeLayout, block string) bool {
	if id, ok := strings.CutPrefix(block, RecipeBlock+":"); ok {
		shown, hidden := findBlocks(l, func(b map[string]any) bool {
			cfg, _ := b["config"].(map[string]any)
			return b["type"] == RecipeBlock && cfg[recipeIDKey] == id
		})
		if shown || hidden {
			return !shown
		}
		block = TrackersBlock
	}
	shown, hidden := findBlocks(l, func(b map[string]any) bool {
		typ, _ := b["type"].(string)
		return showsSame(et, block, typ)
	})
	return hidden && !shown
}

// showsSame reports whether a block of type typ shows what this kind of block
// shows. The game system's panels show a creature's fields as its stat block;
// on other pages they read nothing the page declares.
func showsSame(et *EntityType, block, typ string) bool {
	if typ == block {
		return true
	}
	switch block {
	case entryBlock:
		return typ == characterSheetBlock
	case imageBlock:
		return typ == characterSheetBlock || typ == BlockGameSystemSheet
	case fieldsBlock:
		return typ == characterSheetBlock || typ == BlockGameSystemSheet || typ == extWidgetBlock ||
			(typ == BlockSystemPanels && et != nil && isCreatureType(*et))
	case BlockCharacterItems:
		return typ == blockInventoryLegacy
	}
	return false
}

// KeptParts says, by page id, which parts of several pages their layouts keep
// for the Director's team.
type KeptParts struct {
	text, notes, fields, image, cover map[string]bool
}

// KeptPartsOf reads KeptParts for pages. Callers serving the owner or a Co-DM
// use the zero KeptParts, which keeps nothing.
func KeptPartsOf(ctx context.Context, svc LayoutAudience, pages ...*Entity) KeptParts {
	if len(pages) == 0 {
		return KeptParts{}
	}
	ctx = context.WithValue(ctx, audienceMemoKey{}, audienceMemo{})
	return KeptParts{
		text:   svc.KeptFromPlayers(ctx, entryBlock, pages...),
		notes:  svc.KeptFromPlayers(ctx, NotesBlock, pages...),
		fields: svc.KeptFromPlayers(ctx, fieldsBlock, pages...),
		image:  svc.KeptFromPlayers(ctx, imageBlock, pages...),
		cover:  svc.KeptFromPlayers(ctx, coverBlock, pages...),
	}
}

// Text reports whether the page's own text is kept.
func (k KeptParts) Text(e *Entity) bool { return k.text[e.ID] }

// Fields reports whether the page's fields are kept.
func (k KeptParts) Fields(e *Entity) bool { return k.fields[e.ID] }

// Picture reports whether the page's picture is kept from this reader. The
// player who claimed a page keeps its picture and fields: they play it.
func (k KeptParts) Picture(e *Entity, userID string) bool {
	return k.image[e.ID] && !e.IsOwnedBy(userID)
}

// Names lists the parts of a page kept from players, for the Director's own
// tools that copy pages where players can read them. Never nil. A client that
// meets a name it does not know must treat the whole page as kept, so a name
// added here is a change of contract.
func (k KeptParts) Names(e *Entity) []string {
	out := []string{}
	for _, p := range []struct {
		name string
		kept map[string]bool
	}{{"picture", k.image}, {"words", k.text}, {"notes", k.notes}, {"fields", k.fields}} {
		if p.kept[e.ID] {
			out = append(out, p.name)
		}
	}
	return out
}

// KeptPage is a page with parts kept from players.
type KeptPage struct {
	ID    string   `json:"id"`
	Parts []string `json:"parts"`
}

// keptPagesBatch is how many pages KeptPages reads at a time.
const keptPagesBatch = 500

// KeptPages lists a campaign's pages that keep a part from players. Changing a
// layout does not change its pages, so a client that copied them asks here.
func (s *entityService) KeptPages(ctx context.Context, campaignID string) ([]KeptPage, error) {
	types, err := s.types.ListByCampaign(ctx, campaignID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("reading categories for kept pages: %w", err))
	}
	var named map[int]PageLayouts
	if s.pageLayouts != nil {
		named = s.pageLayouts.ForCampaign(ctx, campaignID)
	}
	var ids []int
	for i := range types {
		for _, block := range []string{imageBlock, entryBlock, NotesBlock, fieldsBlock} {
			if a := newBlockAudience(ctx, &types[i], named[types[i].ID], block); a.main || a.differs {
				ids = append(ids, types[i].ID)
				break
			}
		}
	}
	out := []KeptPage{}
	if len(ids) == 0 {
		return out, nil
	}
	for n := 1; ; n++ {
		pages, total, err := s.entities.ListByCampaign(ctx, campaignID, ids, permissions.RoleOwner, "",
			ListOptions{Page: n, PerPage: keptPagesBatch, ShopGoods: ShopGoodsInclude})
		if err != nil {
			return nil, apperror.NewInternal(fmt.Errorf("reading pages that keep parts: %w", err))
		}
		ptrs := make([]*Entity, len(pages))
		for i := range pages {
			ptrs[i] = &pages[i]
		}
		kept := KeptPartsOf(ctx, s, ptrs...)
		for _, e := range ptrs {
			if parts := kept.Names(e); len(parts) > 0 {
				out = append(out, KeptPage{ID: e.ID, Parts: parts})
			}
		}
		if len(pages) == 0 || n*keptPagesBatch >= total {
			return out, nil
		}
	}
}

// layoutSaved tells open clients a category's layout changed, and with it
// what its pages keep.
func (s *entityService) layoutSaved(ctx context.Context, typeID int) {
	et, err := s.types.FindByID(ctx, typeID)
	if err != nil || et == nil {
		return
	}
	s.events.PublishEntityTypeEvent("updated", et.CampaignID, et)
}

// PageLayoutChosen tells open clients a page wears another layout now.
func (s *entityService) PageLayoutChosen(e *Entity) {
	s.events.PublishEntityEvent("updated", e.CampaignID, e.ID, e)
}

// KeptItemHolders returns, by page id, which pages keep what they carry from
// this reader below the Director's team: those whose layout places the items
// only where that team sees them. It is the one place that decides it. The
// player who claimed a page keeps its items, as its picture and fields.
func KeptItemHolders(ctx context.Context, svc LayoutAudience, userID string, pages ...*Entity) map[string]bool {
	asked := make([]*Entity, 0, len(pages))
	for _, e := range pages {
		if e != nil && !e.IsOwnedBy(userID) {
			asked = append(asked, e)
		}
	}
	if len(asked) == 0 {
		return nil
	}
	return svc.KeptFromPlayers(ctx, BlockCharacterItems, asked...)
}

// Withhold clears, in place, the kept text, player notes and pictures of each
// page. Its fields are left to FieldRules.
func (k KeptParts) Withhold(userID string, pages ...*Entity) {
	for _, e := range pages {
		if e == nil {
			continue
		}
		if k.text[e.ID] {
			e.Entry, e.EntryHTML = nil, nil
		}
		if k.notes[e.ID] {
			e.PlayerNotes, e.PlayerNotesHTML = nil, nil
		}
		if k.Picture(e, userID) {
			e.ImagePath, e.StandIn = nil, nil
		}
		if k.cover[e.ID] && !e.IsOwnedBy(userID) {
			e.CoverImagePath = nil
		}
	}
}

// FieldRules is RestrictionDefs for one reader below the Director's team:
// every declared field reads as GM-only when the layout keeps the fields, and
// so do the token's pictures when it keeps the picture. A value under a key
// the page does not declare is on no block of the layout and is left alone.
func (k KeptParts) FieldRules(e *Entity, typeFields []FieldDefinition, userID string) []FieldDefinition {
	defs := RestrictionDefs(typeFields, e.FieldOverrides)
	fields, image := k.fields[e.ID], k.image[e.ID]
	if (!fields && !image) || e.IsOwnedBy(userID) {
		return defs
	}
	out := make([]FieldDefinition, 0, 2*len(defs)+len(tokenFieldKeys))
	for _, d := range defs {
		token := tokenFieldKeys[d.Key]
		if (token && image) || (!token && fields) {
			d.GMOnly = true
		}
		out = append(out, d)
		if !token && fields {
			out = append(out, FieldDefinition{Key: HeroOptionsKey(d.Key), GMOnly: true})
		}
	}
	if image {
		for key := range tokenFieldKeys {
			out = append(out, FieldDefinition{Key: key, GMOnly: true})
		}
	}
	return out
}

// uncoveredBy reports whether a page would show players something it keeps
// for the Director's team now, once it is as after: in another category, or a
// copy that wears the category's main layout.
func uncoveredBy(ctx context.Context, svc LayoutAudience, now, after *Entity) bool {
	for _, block := range []string{entryBlock, fieldsBlock, imageBlock, coverBlock, NotesBlock, PostsBlock, TrackersBlock, BlockCharacterItems} {
		if svc.KeptFromPlayers(ctx, block, now)[now.ID] && !svc.KeptFromPlayers(ctx, block, after)[after.ID] {
			return true
		}
	}
	return false
}

// withoutKeptPictures takes the picture off each listed page that keeps it
// for the Director's team, in place, for a reader below it.
func (s *entityService) withoutKeptPictures(ctx context.Context, pages []Entity, role int, userID string) {
	if role >= permissions.RoleOwner {
		return
	}
	withPicture := make([]*Entity, 0, len(pages))
	for i := range pages {
		if pages[i].HasPicture() && !pages[i].IsOwnedBy(userID) {
			withPicture = append(withPicture, &pages[i])
		}
	}
	kept := s.KeptFromPlayers(ctx, imageBlock, withPicture...)
	for _, e := range withPicture {
		if kept[e.ID] {
			e.ImagePath = nil
		}
	}
}
