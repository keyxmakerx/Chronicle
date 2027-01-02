// show_renderer_registry.go — slug-keyed extension point for entity-show
// rendering. Layered above BlockRegistry: when an entity's entity_type
// slug has a registered renderer, that renderer owns the page contents;
// otherwise layout-block dispatch runs unchanged.
//
// Audience: system package authors (Draw Steel, D&D 5.5e, etc.) who want
// to render character / monster / item entities with system-specific
// layout the generic block system can't express. See
// docs/system-package-rendering.md for the external-facing contract.
package entities

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"sync/atomic"

	"github.com/a-h/templ"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
)

// EntityShowRenderContext is everything a registered renderer receives
// when handling an entity-show request. The fields mirror the args of
// the EntityShowPage templ exactly, so a registered renderer has the
// same inputs as the block-dispatch fallback; keep it that way when the
// templ signature grows.
type EntityShowRenderContext struct {
	CC             *campaigns.CampaignContext
	Entity         *Entity
	EntityType     *EntityType
	Ancestors      []Entity
	Children       []Entity
	ShowAttributes bool
	ShowCalendar   bool
	CSRFToken      string
	// UserID is the viewing user's id, used to gate owner-only field
	// visibility. Empty for an anonymous viewer.
	UserID string
	// OwnerName is the claimant's display name, empty when unclaimed or unresolved.
	OwnerName string
	// NPCPage is an unclaimed page of a type on the NPC list. A renderer bound
	// to the character preset draws a hero's sheet, so it skips these pages
	// and they keep their layout.
	NPCPage bool
	// System is the campaign's game system (its module id). A renderer bound
	// to a preset belongs to the system that declared it, so a Draw Steel
	// sheet never takes over a D&D campaign's characters.
	System string
	// NamedLayout is a page that wears one of its category's named layouts.
	// The layout draws it, so no renderer takes the page over; the
	// renderer's sheet is the game_system_sheet block the layout can place.
	NamedLayout bool
}

// EntityShowRenderer renders the inner contents of an entity show page
// when the entity_type slug matches a registered system package. The
// returned component is rendered inside the layouts.App wrapper that
// already provides the page chrome (sidebar, breadcrumb, claim banner);
// the renderer's job is the area that the layout-block iteration would
// otherwise fill.
type EntityShowRenderer func(ctx EntityShowRenderContext) templ.Component

// EntityShowRendererRegistry maps entity_type slugs to renderers. One
// renderer per slug; a system package registers each character-shaped
// slug it ships (drawsteel-character, drawsteel-monster, etc.). The
// mutex makes Register / Lookup safe under concurrent access.
type EntityShowRendererRegistry struct {
	mu        sync.RWMutex
	renderers map[string]EntityShowRenderer
	// presetRenderers binds by entity-type preset_category (e.g. "character") —
	// the system-agnostic seam. A system maps its widget to a PRESET so it
	// renders any type carrying that preset (e.g. the addon's Player Characters
	// category), not just one bespoke slug. Slug wins over preset at lookup.
	// Keyed by system id, then category: a preset is shared by every system,
	// so the binding is only that system's. "" holds a binding for any system.
	presetRenderers map[string]map[string]EntityShowRenderer
}

// NewEntityShowRendererRegistry returns an empty registry ready for
// startup-time registration calls.
func NewEntityShowRendererRegistry() *EntityShowRendererRegistry {
	return &EntityShowRendererRegistry{
		renderers:       map[string]EntityShowRenderer{},
		presetRenderers: map[string]map[string]EntityShowRenderer{},
	}
}

// Register adds a renderer for the given entity_type slug. A second
// Register call for the same slug REPLACES the prior one — the last
// registration wins. This matches the BlockRegistry's behavior and
// gives system packages a way to override each other deterministically
// if their order is wired explicitly in routes.go. Empty slug is a
// no-op (defensive — silently dropping a typo is better than panicking
// on a configuration mistake at startup).
func (r *EntityShowRendererRegistry) Register(slug string, renderer EntityShowRenderer) {
	if slug == "" || renderer == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.renderers[slug] = renderer
}

// Lookup returns the renderer registered for slug, or (nil, false) if
// none. The boolean second return mirrors map-lookup convention so
// callers can branch cleanly on the miss case.
func (r *EntityShowRendererRegistry) Lookup(slug string) (EntityShowRenderer, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rend, ok := r.renderers[slug]
	return rend, ok
}

// RegisterByPresetCategory adds a renderer bound to an entity-type
// preset_category. Last registration wins (mirrors Register); empty category is
// a no-op. This is how a system fills a Chronicle-owned category (e.g. the
// addon's player-character type) without owning its slug.
func (r *EntityShowRendererRegistry) RegisterByPresetCategory(category string, renderer EntityShowRenderer) {
	r.RegisterByPresetCategoryFor("", category, renderer)
}

// RegisterByPresetCategoryFor binds a renderer to a preset_category for one
// game system: it draws that category's pages only in campaigns running that
// system.
func (r *EntityShowRendererRegistry) RegisterByPresetCategoryFor(system, category string, renderer EntityShowRenderer) {
	if category == "" || renderer == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.presetRenderers[system] == nil {
		r.presetRenderers[system] = map[string]EntityShowRenderer{}
	}
	r.presetRenderers[system][category] = renderer
}

// PresetSystems lists the systems that bind a renderer to a preset_category;
// "" stands for a binding made for any system.
func (r *EntityShowRendererRegistry) PresetSystems(category string) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []string
	for sys, byCat := range r.presetRenderers {
		if _, ok := byCat[category]; ok {
			out = append(out, sys)
		}
	}
	return out
}

// LookupByPresetCategoryFor returns the renderer the given system binds to a
// preset_category, or one bound for any system, or (nil, false). Consulted
// only after a slug miss — slug is more specific.
func (r *EntityShowRendererRegistry) LookupByPresetCategoryFor(system, category string) (EntityShowRenderer, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if system == anySystem {
		for _, byCat := range r.presetRenderers {
			if rend, ok := byCat[category]; ok {
				return rend, true
			}
		}
		return nil, false
	}
	if system != "" {
		if rend, ok := r.presetRenderers[system][category]; ok {
			return rend, true
		}
	}
	rend, ok := r.presetRenderers[""][category]
	return rend, ok
}

// globalEntityShowRendererRegistry is the singleton consumed by
// show.templ via lookupEntityShowRenderer. Installed at boot and
// hot-swapped on package install; an atomic.Pointer keeps that
// race-free against request goroutines reading it concurrently. Nil
// before the first install.
var globalEntityShowRendererRegistry atomic.Pointer[EntityShowRendererRegistry]

// SetGlobalEntityShowRendererRegistry installs (or hot-swaps) the registry that
// show.templ consults at request time. Called from internal/app/routes.go at boot
// and from the package-install hook. Atomic — safe to call while requests read.
func SetGlobalEntityShowRendererRegistry(r *EntityShowRendererRegistry) {
	globalEntityShowRendererRegistry.Store(r)
}

// MakeWidgetMountRenderer returns an EntityShowRenderer that emits a single
// <div data-widget="…" data-entity-id="…" data-campaign-id="…"> element.
// The standard boot.js auto-mounter (static/js/boot.js) picks the element
// up at page load (and after htmx:afterSettle) and runs the registered
// widget's init(el, config) against it; the widget owns the rest of the
// page from there.
//
// This is the bridge that lets system-package authors declare a renderer
// in their manifest's `renderers` field — `{slug, widget}` — without
// shipping any Go code. Auto-registration walks the manifest at boot,
// calls this helper for each entry, and registers the returned function
// under the entry's slug.
func MakeWidgetMountRenderer(widget string) EntityShowRenderer {
	return func(ctx EntityShowRenderContext) templ.Component {
		m := widgetMount{widget: widget}
		if ctx.Entity != nil {
			m.entityID = ctx.Entity.ID
			m.visibility = string(ctx.Entity.Visibility)
			// Gates owner-only widget UI (e.g. the Draw Steel sheet's Background
			// box) safely server-side — mirrors the isGM gate below, but for
			// "this viewer is the entity's claimed owner" instead of GM-tier.
			m.isOwner = ctx.Entity.IsOwnedBy(ctx.UserID)
			m.claimed = ctx.Entity.OwnerUserID != nil
			m.claimedName = ctx.OwnerName
		}
		if ctx.CC != nil {
			if ctx.CC.Campaign != nil {
				m.campaignID = ctx.CC.Campaign.ID
			}
			// GM == can see dm_only content (Owner or a DM-grantee). Gates GM-only
			// widget UI (e.g. the Draw Steel sheet's GM Lore box) safely server-side.
			m.isGM = ctx.CC.VisibilityRole() >= int(campaigns.RoleOwner)
			// The same rule the server applies to the identity writes, so a
			// widget never offers an edit the server would refuse.
			m.canEditIdentity = ctx.Entity != nil && CanEditIdentity(ctx.CC.MemberRole, ctx.Entity, ctx.UserID)
			// The same rule the picture route applies: Scribes and the player
			// who claimed the page.
			m.canChangeImage = ctx.Entity != nil && CanEditOwnPage(ctx.CC.MemberRole, ctx.Entity, ctx.UserID)
			// A visitor (a look-around pass, a public campaign) can't read the
			// entity API a widget would fetch, so the page hands over what they
			// may read of it, filtered as the fields read filters it.
			if !ctx.CC.IsMember && ctx.Entity != nil {
				m.seed = visitorSeed(ctx)
			}
			if ctx.Entity != nil && ctx.Entity.StandIn != nil {
				m.standIn = ctx.Entity.StandIn.ImagePath
				m.heroPicture = ctx.Entity.StandIn.Hero
			}
		}
		return m
	}
}

// widgetMount is a tiny templ.Component that renders one boot.js mount
// point, implemented directly rather than via a generated templ file
// since it's a handful of attributes on a single div.
type widgetMount struct {
	widget          string
	entityID        string
	campaignID      string
	isGM            bool         // viewer can see dm_only content (gates GM-only widget UI)
	isOwner         bool         // viewer is this entity's claimed owner (gates owner-only widget UI)
	visibility      string       // entity visibility mode (drives a header pill)
	claimed         bool         // someone has claimed this entity
	claimedName     string       // the claimant's display name, when known
	canEditIdentity bool         // viewer may edit identity fields and rename (Scribe+ or the claimed owner)
	canChangeImage  bool         // viewer may replace the picture (Scribe+ or the claimed owner)
	seed            string       // the entity as JSON, for a visitor who can't fetch it; "" for members
	heroPicture     *HeroPicture // the game system's picture for a hero with neither
	standIn         string       // the tag picture (a media id) a page with no picture shows, or ""
}

// visitorSeed is the entity as a visitor may read it: name, visibility, the
// page picture and the field values left after GM-only and owner-only ones
// are taken out, including fields added to just this page (RestrictionDefs).
// Without the category nothing says which values are restricted, so none
// are sent.
func visitorSeed(ctx EntityShowRenderContext) string {
	var fields map[string]any
	if ctx.EntityType != nil {
		defs := RestrictionDefs(ctx.EntityType.Fields, ctx.Entity.FieldOverrides)
		fields = FilterRestrictedFields(ctx.Entity.FieldsData, defs, ctx.CC.CanAuthorDmOnly(), ctx.Entity.IsOwnedBy(ctx.UserID))
	}
	if fields == nil {
		fields = map[string]any{}
	}
	b, err := json.Marshal(map[string]any{
		"id":          ctx.Entity.ID,
		"name":        ctx.Entity.Name,
		"visibility":  string(ctx.Entity.Visibility),
		"fields_data": fields,
		"image_path":  visitorImagePath(ctx.Entity),
	})
	if err != nil {
		return ""
	}
	return string(b)
}

// visitorImagePath is the page picture a visitor's sheet draws as the
// portrait, the same picture the page shows them everywhere else.
func visitorImagePath(e *Entity) string {
	if e.ImagePath == nil || *e.ImagePath == "" {
		if e.StandIn != nil {
			return e.StandIn.ImagePath
		}
		return ""
	}
	return *e.ImagePath
}

// FoundryLinkChecker reports whether a campaign has a Foundry world syncing
// with it, so a sheet only says a value is "set in Foundry" when one is.
type FoundryLinkChecker func(ctx context.Context, campaignID string) bool

var foundryLinkChecker atomic.Pointer[FoundryLinkChecker]

// SetFoundryLinkChecker wires the check, once at boot. Without it no
// campaign reads as linked.
func SetFoundryLinkChecker(f FoundryLinkChecker) { foundryLinkChecker.Store(&f) }

func foundryLinked(ctx context.Context, campaignID string) bool {
	f := foundryLinkChecker.Load()
	return f != nil && campaignID != "" && (*f)(ctx, campaignID)
}

// Render writes the mount div. data-armory-items is true when the
// items-and-money panel draws on this same page, so the widget can leave its
// own item list out instead of showing two inventories. data-sheet-history
// is true when this viewer may use the page's sheet history, the Director's
// access setting; a sheet offers its quick one-step changes only then,
// because each one lands in that history and the campaign log.
func (w widgetMount) Render(ctx context.Context, out io.Writer) error {
	// The Director's "view as player" preview draws the sheet a player who
	// doesn't own it would get: no GM-only or owner-only boxes, no edits.
	// The preview only lowers what is shown; a real player's flags come from
	// their own role above.
	if layouts.IsViewingAsPlayer(ctx) {
		w.isGM, w.isOwner, w.canEditIdentity, w.canChangeImage = false, false, false, false
	}
	claimedName := w.claimedName
	if w.claimed && claimedName == "" {
		claimedName = "a player"
	}
	_, err := fmt.Fprintf(
		out,
		`<div data-widget="%s" data-entity-id="%s" data-campaign-id="%s" data-is-gm="%t" data-is-owner="%t" data-visibility="%s"`+
			` data-can-edit-identity="%t" data-can-change-image="%t" data-armory-items="%t" data-foundry-linked="%t" data-sheet-history="%t"`+
			` data-claimed="%t" data-claimed-by-me="%t" data-claimed-name="%s"%s%s%s></div>`,
		templ.EscapeString(w.widget),
		templ.EscapeString(w.entityID),
		templ.EscapeString(w.campaignID),
		w.isGM,
		w.isOwner,
		templ.EscapeString(w.visibility),
		w.canEditIdentity,
		w.canChangeImage,
		autoPagePanel(ctx),
		foundryLinked(ctx, w.campaignID),
		sheetHistoryOn(ctx) && !layouts.IsViewingAsPlayer(ctx),
		w.claimed,
		w.claimed && w.isOwner,
		templ.EscapeString(claimedName),
		seedAttr(w.seed),
		standInAttr(w.standIn),
		heroPictureAttr(w.heroPicture),
	)
	return err
}

// standInAttr hands a sheet the picture to draw as the portrait of a page
// with none of its own; the sheet reads it as data-standin-image.
func standInAttr(mediaID string) string {
	if mediaID == "" {
		return ""
	}
	return ` data-standin-image="` + templ.EscapeString(mediaID) + `"`
}

func seedAttr(seed string) string {
	if seed == "" {
		return ""
	}
	return ` data-fields-data="` + templ.EscapeString(seed) + `"`
}

// lookupEntityShowRenderer is the templ-callable helper that
// EntityShowPage uses to dispatch. Returns the registered renderer
// applied to the supplied context, or nil if the page wears a named layout or
// no renderer is registered for the entity type's slug or preset category —
// the templ branches on nil to fall through to block-dispatch.
func lookupEntityShowRenderer(ctx EntityShowRenderContext) templ.Component {
	if ctx.EntityType == nil || ctx.NamedLayout {
		return nil
	}
	reg := globalEntityShowRendererRegistry.Load()
	if reg == nil {
		return nil
	}
	// Slug binding wins (most specific — a system's own bespoke type); fall back
	// to a preset_category binding (the system-agnostic seam) so a system's
	// widget can render the addon's Player Characters category.
	rend, ok := reg.Lookup(ctx.EntityType.Slug)
	if !ok && ctx.EntityType.PresetCategory != nil && !ctx.NPCPage {
		rend, ok = reg.LookupByPresetCategoryFor(ctx.System, *ctx.EntityType.PresetCategory)
	}
	if !ok {
		return nil
	}
	return rend(ctx)
}

type npcPageKey struct{}

// withNPCPage records whether the page being drawn is an NPC's (see
// EntityShowRenderContext.NPCPage), so every check of who draws it agrees.
func withNPCPage(ctx context.Context, npc bool) context.Context {
	return context.WithValue(ctx, npcPageKey{}, npc)
}

// isNPCPageCtx reports what withNPCPage recorded; false when nothing did.
func isNPCPageCtx(ctx context.Context) bool {
	npc, _ := ctx.Value(npcPageKey{}).(bool)
	return npc
}

// hasEntityShowRenderer reports whether a game-system renderer owns this
// page in place of the layout, by the same slug-then-category lookup
// lookupEntityShowRenderer uses, NPC pages included.
func hasEntityShowRenderer(ctx context.Context, et *EntityType) bool {
	return !wearsNamedLayout(ctx) && systemDraws(ctx, et, isNPCPageCtx(ctx))
}

// systemDraws is hasEntityShowRenderer for any page on the category's main
// layout, whatever page is being drawn.
func systemDraws(ctx context.Context, et *EntityType, npc bool) bool {
	if et == nil {
		return false
	}
	reg := globalEntityShowRendererRegistry.Load()
	if reg == nil {
		return false
	}
	if _, ok := reg.Lookup(et.Slug); ok {
		return true
	}
	if et.PresetCategory != nil && !npc {
		_, ok := reg.LookupByPresetCategoryFor(systemFor(ctx, et), *et.PresetCategory)
		return ok
	}
	return false
}

// SystemDrawsHeroes reports whether a game system draws a player's character
// of this category in place of the category's layout. A page wearing a named
// layout is still drawn from that layout, which a caller outside a page
// render cannot see.
func SystemDrawsHeroes(ctx context.Context, et *EntityType) bool {
	return hasEntityShowRenderer(withNPCPage(ctx, false), et)
}

// CampaignSystemResolver names the game system a campaign runs (its module
// id), "" for none.
type CampaignSystemResolver func(ctx context.Context, campaignID string) string

var campaignSystemResolver atomic.Pointer[CampaignSystemResolver]

// SetCampaignSystemResolver wires the lookup, once at boot. Without it a
// check made outside a page render can't tell the systems apart and takes a
// renderer any system binds.
func SetCampaignSystemResolver(f CampaignSystemResolver) { campaignSystemResolver.Store(&f) }

// anySystem stands for "the campaign's system is not known here".
const anySystem = "*"

// systemFor is the game system of the campaign a type belongs to. A page
// render already carries it; elsewhere (a handler deciding how to draw) it is
// looked up.
func systemFor(ctx context.Context, et *EntityType) string {
	if layouts.InCampaign(ctx) {
		sys, _ := layouts.GetEnabledSystem(ctx)
		return sys.Slug
	}
	if f := campaignSystemResolver.Load(); f != nil && et != nil && et.CampaignID != "" {
		return (*f)(ctx, et.CampaignID)
	}
	return anySystem
}
