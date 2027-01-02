package systems

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/tilegrid"
)

// SystemManifest describes a module's metadata, capabilities, and content
// structure. Each module declares its manifest in a manifest.json file
// in its directory root. The manifest is the single source of truth for
// what a module provides.
type SystemManifest struct {
	// PlayWarnings lists play blocks dropped at load. Never serialized: it is
	// kept across repeat validations (a dropped block is gone, so a second pass
	// finds nothing new) so the diagnostics report can show it.
	PlayWarnings []string `json:"-"`

	// DesignWarnings lists designs entries dropped at load (package_designs.go),
	// kept for the diagnostics report like PlayWarnings. Never serialized.
	DesignWarnings []string `json:"-"`

	// EntryFieldWarnings lists foundry_entry_fields mappings dropped at load
	// (entry_fields.go), kept for the diagnostics report. Never serialized.
	EntryFieldWarnings []string `json:"-"`

	// HeroPictureWarnings lists hero_pictures entries dropped at load
	// (hero_pictures.go), kept for the diagnostics report. Never serialized.
	HeroPictureWarnings []string `json:"-"`

	// CreatorBuildWarnings lists creator_build parts dropped at load
	// (creator_build.go), kept for the diagnostics report. Never serialized.
	CreatorBuildWarnings []string `json:"-"`

	// ID is the unique machine-readable identifier (e.g., "dnd5e").
	ID string `json:"id"`

	// Name is the human-readable display name.
	Name string `json:"name"`

	// Description is a short summary of what the module provides.
	Description string `json:"description"`

	// Version is the semantic version string (e.g., "0.1.0").
	Version string `json:"version"`

	// Author is the module creator's name or organization.
	Author string `json:"author"`

	// License identifies the content license (e.g., "OGL-1.0a", "ORC", "CC-BY-4.0").
	License string `json:"license"`

	// Icon is the Font Awesome icon class (e.g., "fa-dragon").
	Icon string `json:"icon"`

	// APIVersion is the system framework API version this manifest targets.
	// Used for forward compatibility checks (e.g., "1").
	APIVersion string `json:"api_version"`

	// Status indicates whether the module is available or coming soon.
	Status Status `json:"status"`

	// Categories lists the types of reference content this module provides.
	Categories []CategoryDef `json:"categories"`

	// DirectorData names data files with no category (read only by the
	// package's widgets) that SystemDataAPI keeps to Directors, as a
	// category's Director flag does for its own file.
	DirectorData []string `json:"director_data,omitempty"`

	// EntityPresets are entity type templates that campaigns can adopt when
	// enabling this module (e.g., "D&D Character" with predefined fields).
	EntityPresets []EntityPresetDef `json:"entity_presets,omitempty"`

	// RelationPresets are relation type templates (e.g., "has-item"). They are
	// read and counted against the limit, but no relation types are made from
	// them.
	RelationPresets []RelationPresetDef `json:"relation_presets,omitempty"`

	// FoundrySystemID is the Foundry VTT game.system.id that this system
	// corresponds to (e.g., "dnd5e", "pf2e"). When set, the Foundry module
	// can automatically match this Chronicle system to the running Foundry
	// game system, enabling character sync for custom-uploaded systems.
	FoundrySystemID string `json:"foundry_system_id,omitempty"`

	// FoundryItemPrefer says which of several same-named Foundry items the
	// module takes, as item path to value, for a game system that ships two
	// editions side by side ({"system.source.rules": "2024"}). A bad entry is
	// dropped at load (added_items.go).
	FoundryItemPrefer map[string]any `json:"foundry_item_prefer,omitempty"`

	// TooltipTemplate is read from the manifest but not used: the tooltip is
	// drawn from the category's fields.
	TooltipTemplate string `json:"tooltip_template,omitempty"`

	// Widgets declares JS widgets provided by this system that can be added
	// to entity page layouts in the Customizer. Each widget is a
	// self-contained JS file that registers via Chronicle.register().
	Widgets []WidgetDef `json:"widgets,omitempty"`

	// TextRenderers declares JS text renderers that define global utility
	// classes for processing text content. Loaded before widget scripts
	// so widgets can depend on them (e.g., DrawSteelRefRenderer).
	TextRenderers []TextRendererDef `json:"text_renderers,omitempty"`

	// Renderers declares page-level entity-show renderers. Each entry binds
	// an entity_type slug owned by this manifest to a widget that renders
	// the entity's show page in place of the standard layout-block dispatch.
	// The host auto-registers each entry into the EntityShowRendererRegistry
	// at system-load time so JSON-only system packages don't need a
	// Chronicle Go release to ship a custom renderer.
	Renderers []RendererDef `json:"renderers,omitempty"`

	// DMScreen tells the DM Screen which character-sheet numbers to show for
	// each hero and where this system's conditions live. Optional: without it
	// the screen shows hero names only and hides the rules tab.
	DMScreen *DMScreenDef `json:"dm_screen,omitempty"`

	// CompanionFollowsHero is the raw companion_follows_hero value: rules that
	// make a companion page's served numbers follow its hero's (a Beastheart's
	// companion shares its Stamina). Kept raw and read through
	// CompanionFollowRules so a malformed block can never fail the manifest.
	CompanionFollowsHero json.RawMessage `json:"companion_follows_hero,omitempty"`

	// EntityPanels declares widgets the host mounts under the title of
	// matching entity pages, on top of whatever page renderer or layout the
	// page already uses. Unlike Renderers it adds to a page instead of
	// replacing it, and it is not tied to an entity type of this manifest.
	EntityPanels []EntityPanelDef `json:"entity_panels,omitempty"`

	// FightPractice says which of this manifest's widgets can run inside a
	// practice fight, where nothing may reach the table. Nil means none can,
	// so a practice shows a creature's numbers without its stat block and a
	// hero without abilities. An older Chronicle ignores the key.
	FightPractice *FightPracticeDef `json:"fight_practice,omitempty"`

	// Terms are the words the system uses for Chronicle's own roles, so a
	// campaign reads in its game's language.
	Terms *ManifestTerms `json:"terms,omitempty"`

	// CreatorFeatures names the package file that lists class and subclass
	// features by level (creator_features.go). Nil means the system has none.
	CreatorFeatures *CreatorFeatures `json:"creator_features,omitempty"`

	// HeroPictures are the pictures a hero without one of their own shows,
	// by class or the like (hero_pictures.go). Nil means the system has none.
	HeroPictures *HeroPicturesDef `json:"hero_pictures,omitempty"`

	// Rules is the single home of the system's core roll numbers (dice,
	// tiers, crit, edge and bane, characteristics; rules_block.go). Crafting
	// and the power roll line read from it where the crafting block is silent.
	Rules *RulesBlock `json:"rules,omitempty"`

	// Crafting is how the system rolls and counts a crafting project
	// (crafting.go). What it leaves out comes from Rules, then from
	// DefaultCraftingRules.
	Crafting *CraftingRules `json:"crafting,omitempty"`

	// Crits are the dice faces or totals the system counts as critical
	// successes and failures (crits.go). Nil means DefaultCritRules; a
	// present empty list means the system has no crits.
	Crits *[]CritRule `json:"crits,omitempty"`

	// ShopTests is how a player's haggle or closer look at a shop counter is
	// thrown (shop_tests.go). Nil falls back to the crafting and rules blocks,
	// then to a d20 against a DC.
	ShopTests *ShopTestsDef `json:"shop_tests,omitempty"`

	// Goods names the categories a shop may stock, and the fields that say
	// each entry's kind, rarity and price (shop_goods.go). Absent: a shop's
	// fill offers none of this system's entries.
	Goods []GoodsDef `json:"goods,omitempty"`

	// Designs are saved designs the package ships (room themes, crafting
	// designs). Campaigns on this system see them read-only under "From
	// <system>" in the design library. See package_designs.go.
	Designs []DesignDef `json:"designs,omitempty"`
}

// ManifestTerms are a system's names for Chronicle's roles. An empty field
// means the host's default.
type ManifestTerms struct {
	// GM is what the game calls its game master, as a capitalised noun
	// ("Director" in Draw Steel, "DM" in D&D). The host uses it as is, so it
	// is also the badge on GM-only things and takes a plain "s" for plurals.
	GM string `json:"gm,omitempty"`
}

// maxTermLen bounds a manifest term: it lands in badges and sentences.
const maxTermLen = 24

// termPattern is a word or two of letters, with spaces, hyphens or full stops
// between: no markup or quotes, so a term is safe in any text the host builds.
var termPattern = regexp.MustCompile(`^\pL[\pL .-]*$`)

// validateTerms rejects a term the host could not drop into its text.
func validateTerms(t *ManifestTerms) error {
	if t == nil || t.GM == "" {
		return nil
	}
	if strings.TrimSpace(t.GM) != t.GM || len([]rune(t.GM)) > maxTermLen || !termPattern.MatchString(t.GM) {
		return fmt.Errorf("gm %q must be up to %d letters, spaces, hyphens or full stops, starting with a letter", t.GM, maxTermLen)
	}
	return nil
}

// GMTerm is the system's name for the game master, or "" for the default.
func (m *SystemManifest) GMTerm() string {
	if m == nil || m.Terms == nil {
		return ""
	}
	return m.Terms.GM
}

// The audiences an entity panel can target.
const (
	// EntityPanelAppliesNPC is pages whose type the owner listed as NPCs,
	// with their sub-types.
	EntityPanelAppliesNPC = "npc"
	// EntityPanelAppliesCreature is pages of a creature type (the "creature"
	// preset category, or a slug of "creature" or "*-monster"), with their
	// sub-types, so a bestiary page gets its stat block without being an NPC.
	EntityPanelAppliesCreature = "creature"
)

// EntityPanelDef mounts one of this manifest's widgets on matching pages of
// campaigns that have the system enabled.
// FightPracticeDef is the manifest's fight_practice block. A widget listed
// here promises that, mounted inside an element carrying data-practice, it
// rolls only for the person looking and writes nothing: no roll log, chat,
// sheet or used ability. Chronicle trusts that promise only for widgets the
// manifest lists; every other stat block stays out of a practice.
type FightPracticeDef struct {
	// PrivateRolls are entity_panels widgets that keep to the promise.
	PrivateRolls []string `json:"private_rolls,omitempty"`
	// HeroView is a widget that draws one hero's numbers and abilities in a
	// practice fight's line. It keeps the same promise.
	HeroView string `json:"hero_view,omitempty"`
	// HeroStamina and HeroStaminaNow are the hero page fields that fill a
	// practice hero line's Stamina: its most, and what it stands at.
	HeroStamina    string `json:"hero_stamina,omitempty"`
	HeroStaminaNow string `json:"hero_stamina_now,omitempty"`
}

type EntityPanelDef struct {
	// Widget is the slug of a widget declared in this manifest's widgets list.
	Widget string `json:"widget"`

	// AppliesTo names which pages get the panel: "npc" or "creature". Any
	// other value is rejected at load so a typo is loud, not a silently
	// missing panel.
	AppliesTo string `json:"applies_to"`
}

// RendererDef binds an entity_type slug to the widget that should render
// its show page. The slug must match a slug declared in this manifest's
// entity_presets list, and the widget must be declared in this manifest's
// widgets list — these constraints keep a manifest's renderers contained
// to its own contributions and prevent silent drift if a preset or widget
// is renamed.
type RendererDef struct {
	// Slug is the entity_type slug whose show page this renderer takes
	// over. Must equal one of the entity_presets[].slug values declared
	// in the same manifest. Exactly one of Slug or PresetCategory is set.
	Slug string `json:"slug,omitempty"`

	// PresetCategory binds this renderer by entity-type preset_category
	// instead of by slug — the system-agnostic seam. The widget then renders
	// ANY type carrying that preset (e.g. the player-character addon's category,
	// whose slug Chronicle owns), not just one bespoke slug. Must equal one of
	// the entity_presets[].category values in this manifest. Exactly one of
	// Slug or PresetCategory is set.
	PresetCategory string `json:"preset_category,omitempty"`

	// Widget is the slug of the JS widget that should mount when an
	// entity of the matching type is rendered. Must equal one of the
	// widgets[].slug values declared in the same manifest.
	Widget string `json:"widget"`

	// Description is an optional human-readable note (shown in admin UI
	// or debug logs only — does not affect runtime behavior).
	Description string `json:"description,omitempty"`
}

// WidgetDef describes a JS widget provided by a game system module.
// Widgets are self-contained scripts that register via Chronicle.register()
// and can be placed on entity pages from the Customizer's palette.
type WidgetDef struct {
	// Slug is the widget registration name (e.g., "dnd5e-stat-block").
	// Must be unique and match the name passed to Chronicle.register().
	Slug string `json:"slug"`

	// Name is the display name shown in the Customizer's palette.
	Name string `json:"name"`

	// Icon is the Font Awesome icon class (e.g., "fa-shield-halved").
	Icon string `json:"icon"`

	// Description is tooltip text shown in the Customizer's palette.
	Description string `json:"description"`

	// ScriptFile is the relative path to the JS file within the system
	// directory (e.g., "widgets/stat-block.js").
	ScriptFile string `json:"script_file"`

	// File is an alias for ScriptFile for backward compatibility.
	File string `json:"file"`

	// TileSizes are the "WxH" sizes the widget supports in a tile section on
	// a 4-column grid; the first is its default. Empty means it cannot be a
	// tile. The widget is told its current size by data-tile-w / data-tile-h.
	TileSizes []string `json:"tile_sizes,omitempty"`

	// HostMounted marks a widget Chronicle mounts itself somewhere other
	// than an entity page (the encounter builder's budget panel), so the
	// Customizer never offers it as a block.
	HostMounted bool `json:"host_mounted,omitempty"`

	// OnSight loads the script only on pages that show the widget (ADR-063).
	// Without it the script loads on every campaign page, which a script
	// needs when it does more than mount its own widget.
	OnSight bool `json:"on_sight,omitempty"`

	// Needs lists the package's other widgets and text renderers, by slug,
	// that an on-sight script uses; they load with it, in manifest order.
	Needs []string `json:"needs,omitempty"`

	// LoadsWith lists Chronicle widgets, by data-widget name, that the script
	// adds to; an on-sight script also loads on pages that show one of them.
	LoadsWith []string `json:"loads_with,omitempty"`

	// Makes says the widget makes and edits pages of a kind on its own, so an
	// outside app's window can show it: "creature" for a monster maker. It is
	// then mounted with data-app-frame.
	Makes string `json:"makes,omitempty"`
}

// TextRendererDef describes a JS text renderer provided by a game system.
// Text renderers define global classes/functions that process text content
// (e.g., resolving rule references to tooltips). They load before widgets
// so widgets can depend on them.
type TextRendererDef struct {
	// Slug is the unique identifier for the text renderer.
	Slug string `json:"slug"`

	// Name is the display name.
	Name string `json:"name"`

	// File is the relative path to the JS file within the system directory.
	File string `json:"file"`

	// EntryPoint is the global variable/class name exported by the script.
	EntryPoint string `json:"entry_point,omitempty"`

	// OnSight loads the script only with a widget that lists it in Needs.
	OnSight bool `json:"on_sight,omitempty"`

	// Description is a short summary of what the renderer does.
	Description string `json:"description,omitempty"`
}

// CategoryDef describes one category of reference content within a module.
type CategoryDef struct {
	// Slug is the URL-safe identifier (e.g., "spells", "monsters").
	Slug string `json:"slug"`

	// Name is the human-readable display name (e.g., "Spells", "Monsters").
	Name string `json:"name"`

	// Icon is an optional Font Awesome icon class for this category.
	Icon string `json:"icon,omitempty"`

	// Fields defines the schema for Properties keys on ReferenceItems
	// in this category. Used for structured display and filtering.
	Fields []FieldDef `json:"fields,omitempty"`

	// Director keeps the category to the campaign's Directors: its reference
	// pages, search hits, tooltips and raw data/<slug>.json file. It is for
	// content the system's book keeps in a Director-only chapter, so the
	// data cannot show players what the book hides.
	Director bool `json:"director,omitempty"`
}

// DirectorOnly reports whether the category slug is marked Director-only,
// or data/<slug>.json is listed in DirectorData.
func (m *SystemManifest) DirectorOnly(slug string) bool {
	for i := range m.Categories {
		if m.Categories[i].Slug == slug && m.Categories[i].Director {
			return true
		}
	}
	for _, f := range m.DirectorData {
		if f == slug+".json" {
			return true
		}
	}
	return false
}

// FieldDef describes a single field in a category's reference item schema.
// For entity preset fields, the optional FoundryPath and FoundryWritable
// annotations enable automatic Foundry VTT character sync without needing
// a hardcoded system adapter.
type FieldDef struct {
	// Key is the property map key (e.g., "level", "school", "cr").
	Key string `json:"key"`

	// Label is the human-readable name (e.g., "Spell Level", "School").
	Label string `json:"label"`

	// Type is the field data type: "string", "number", "boolean", "list",
	// "markdown", "enum" or "url".
	Type string `json:"type"`

	// GMOnly marks a field as GM-only: its VALUE is stripped from entity API
	// responses served to non-GM (player / public) callers, so GM secrets
	// like a statblock's director notes never reach a player's browser.
	// Absent/false = player-visible. The systems tier only DECLARES this;
	// core enforces it at egress via preset application + the field-metadata
	// reconciler.
	GMOnly bool `json:"gm_only,omitempty"`

	// OwnerOnly marks a field as visible only to GM-tier callers AND the
	// entity's own claimed owner: its VALUE is stripped from responses served
	// to every other player, so player-private content like a backstory
	// isn't shared with the rest of the party. Absent/false = party-visible.
	// Enforced the same way as GMOnly.
	OwnerOnly bool `json:"owner_only,omitempty"`

	// Choices names a data file (data/<name>.json) listing the values this
	// field can be picked from. Absent: the character field picker falls back
	// to the plural of the field key (ancestry -> ancestries.json).
	Choices string `json:"choices,omitempty"`

	// Format says how the value is written when it is not plain text or a
	// number, such as the shape of one entry in a JSON list. AI Import shows
	// it beside the field so an AI writes what the system's widgets read.
	Format string `json:"format,omitempty"`

	// Options are the values an "enum" field is picked from; the page's
	// field becomes a pick list of them.
	Options []string `json:"options,omitempty"`

	// Section groups the field on a page ("Basics", "Making it"). Absent:
	// the page's single default group.
	Section string `json:"section,omitempty"`

	// Min and Max bound a number field's value when AI Import writes it.
	// Absent means no bound; a hand-typed sheet value is not checked.
	Min *float64 `json:"min,omitempty"`
	Max *float64 `json:"max,omitempty"`

	// JSONList marks a text field that holds a JSON list (a stat block's
	// abilities), so AI Import refuses text that does not parse as one.
	JSONList bool `json:"json_list,omitempty"`

	// Formula marks a number the system works out from other fields (a
	// stat block's EV or Stamina). AI Import's review may then fill it in on
	// a page where the AI left it out, with the figure the system's sheet
	// check proposes; any other key is still never added by the review.
	Formula bool `json:"formula,omitempty"`

	// FoundryPath is the dot-notation path to the corresponding field in
	// a Foundry VTT Actor's system data (e.g., "system.abilities.str.value").
	// Used by the generic Foundry adapter to auto-generate field mappings.
	// Only meaningful on entity preset fields, not category reference fields.
	FoundryPath string `json:"foundry_path,omitempty"`

	// FoundryWritable indicates whether the generic adapter should write
	// this field back to Foundry when syncing Chronicle → Foundry.
	// Fields that are derived/calculated in Foundry (e.g., PF2e ability mods)
	// should set this to false. Defaults to true when FoundryPath is set. A
	// collection of several items is written only when it is explicitly true.
	FoundryWritable *bool `json:"foundry_writable,omitempty"`

	// FoundryChoices names a list in the Foundry system's CONFIG (e.g.
	// "DRAW_STEEL.monsters.roles") whose keys this field's values become in
	// Foundry, so a label like "Leader" is stored as the key "leader". Core
	// only passes it to the Foundry module.
	FoundryChoices string `json:"foundry_choices,omitempty"`

	// FoundryFormat names how the module converts the value between Chronicle
	// and Foundry ("set", "integer", "size"). Core only passes it on; the
	// module skips a field whose format it doesn't know.
	FoundryFormat string `json:"foundry_format,omitempty"`

	// --- Collection mapping (abilities/inventory/features that live in an
	// embedded actor collection like actor.items[], which a dot-path cannot
	// reach). When FoundryCollection is set the generic adapter extracts &
	// serializes the collection instead of reading FoundryPath. See the
	// Foundry module's generic-adapter.mjs. ---

	// FoundryCollection names the actor collection to read ("items", "effects").
	FoundryCollection string `json:"foundry_collection,omitempty"`

	// FoundryItemType optionally filters the collection by Foundry item type(s)
	// (e.g. ["ability"], ["equipment","consumable"]).
	FoundryItemType []string `json:"foundry_item_type,omitempty"`

	// FoundryItemFields projects each collection entry to a Chronicle-side shape:
	// outKey -> dot-path on the item (e.g. {"name":"name","keywords":"system.keywords"}).
	// Omit for a default {id,name,type} projection.
	FoundryItemFields map[string]string `json:"foundry_item_fields,omitempty"`

	// FoundryItemAdded gives the values an item starts with when the module
	// adds it from this list, as item path to value: a spell picked in
	// Chronicle comes out prepared. An item already on the hero is never
	// touched. Only for a list with foundry_writable (added_items.go).
	FoundryItemAdded map[string]AddedValueDef `json:"foundry_item_added,omitempty"`

	// FoundryItemSingle, when true, collapses a collection mapping to the FIRST
	// matching item's name (a scalar string) instead of a JSON array — for the
	// "exactly one X item" shape (e.g. a hero's class/ancestry/kit, which live as
	// embedded items rather than a system.* path). Ignored unless
	// FoundryCollection is set.
	FoundryItemSingle bool `json:"foundry_item_single,omitempty"`

	// FoundryItemJoin, with FoundryItemSingle, takes every matching item's
	// name joined with MultiPickSeparator instead of the first: a field that
	// holds several picks (a creator Multi step, such as two kits).
	FoundryItemJoin bool `json:"foundry_item_join,omitempty"`

	// FoundryEntryFields, on a single-item field, says which properties of a
	// campaign's own entry fill which fields of the Foundry item sync makes
	// for it (entry_fields.go). A bad mapping is dropped at load.
	FoundryEntryFields map[string]EntryFieldDef `json:"foundry_entry_fields,omitempty"`

	// FoundryEntryEffects, on the same kind of field, says which properties
	// of a campaign's own entry change the hero who has its item, as Active
	// Effect changes (entry_effects.go). A bad mapping is dropped at load.
	FoundryEntryEffects map[string]EntryEffectDef `json:"foundry_entry_effects,omitempty"`

	// FoundryEntryItems, on the same kind of field, says which list
	// properties of a campaign's own entry become Foundry items of their own
	// beside its item (entry_items.go). A bad mapping is dropped at load.
	FoundryEntryItems map[string]EntryItemDef `json:"foundry_entry_items,omitempty"`

	// Play declares that this field may be changed during play and how, so
	// core never needs to know a system's field names. Optional; a block that
	// fails validation is dropped at load (see sanitizePlayBlocks) and the
	// rest of the field survives.
	Play *PlayDef `json:"play,omitempty"`

	// Creator declares how the hero creator treats this field as a step:
	// whether the rules expect it, where its list comes from and how many
	// the chosen parent allows. Optional; a part that fails validation is
	// dropped at load (see sanitizeCreatorBlocks) and the field survives.
	Creator *CreatorDef `json:"creator,omitempty"`
}

// CreatorDef is a preset field's declaration for the hero creator. It only
// DECLARES: the plan builder and the creator act on it, so core keeps no
// game system's step names.
type CreatorDef struct {
	// Needed marks a pick the system's rules expect. The creator doesn't
	// call the step optional, but the server still accepts a hero without
	// it; only a Director's rule refuses.
	Needed bool `json:"needed,omitempty"`

	// From makes the step's entries the items of a property of the entry
	// chosen at another step (subclasses inside a class entry).
	From *CreatorFrom `json:"from,omitempty"`

	// CountFrom says how many of this step the chosen parent entries allow,
	// read from a number in their property. Later entries override earlier.
	CountFrom []CreatorCount `json:"count_from,omitempty"`

	// Multi lets the step take several picks: as many as CountFrom gives,
	// one when nothing gives a number. The field keeps them joined with
	// MultiPickSeparator, so a reader that wants one name still gets text.
	Multi bool `json:"multi,omitempty"`

	// At is the level the pick is made at. Above 1 the creator leaves the
	// step out and the level-up to that level asks for it.
	At int `json:"at,omitempty"`

	// Levels says the entries of this step may carry a level table (the
	// detail EntryLevelsKey) and how many levels the system has, so the
	// creator knows to read it. Optional.
	Levels *CreatorLevelsDef `json:"levels,omitempty"`

	// Grants names the property on this step's entries that lists the skills
	// an entry gives, and the list field they land in, so the creator asks
	// the ones a player chooses right after the pick. Optional.
	Grants *CreatorGrantsDef `json:"grants,omitempty"`
}

// CreatorGrantsDef is the grants hint on a creator step. Each entry's
// Property is a list of grants: {label, kind?, short?, gives: [{name,
// value}]} for what the entry gives outright, or {label, kind?, short?,
// count, options: [{name, value, group?, description?}]} for a choice. value
// is what the kind's field stores.
type CreatorGrantsDef struct {
	Property string `json:"property"`
	Field    string `json:"field"`
	// Fields names, per grant kind other than skill (language, perk,
	// ability), the list field that kind lands in. A grant names its kind;
	// one with none is a skill and lands in Field.
	Fields map[string]string `json:"fields,omitempty"`
}

// GrantKinds are the kinds a grant may name besides skill.
var GrantKinds = map[string]bool{"language": true, "perk": true, "ability": true}

// CreatorLevelsDef is the levels hint on a creator step.
type CreatorLevelsDef struct {
	Max int `json:"max"`
	// Stats names the number fields a level may raise, in the order to
	// offer them. Empty offers every number field but the level itself.
	Stats []string `json:"stats,omitempty"`
	// Lists names, per kind of thing a level gives or asks the hero to choose
	// (skill, language, perk, ability), the data file that lists the system's
	// own, by its base name ("perks"). A word found there is saved the way the system
	// spells it and with its text; any other word is saved as typed.
	Lists map[string]string `json:"lists,omitempty"`
}

// LevelWordList is the data file base name the levels hint of the first
// step that has one gives for a kind of word, or "" when it names none or
// the name is not a plain file base name.
func (p *EntityPresetDef) LevelWordList(kind string) string {
	if p == nil {
		return ""
	}
	for _, f := range p.Fields {
		if f.Creator == nil || f.Creator.Levels == nil {
			continue
		}
		if base := f.Creator.Levels.Lists[kind]; choiceBasenamePattern.MatchString(base) {
			return base
		}
		return ""
	}
	return ""
}

// MultiPickSeparator joins the picks of a Multi step in its field.
const MultiPickSeparator = ", "

// AddPick adds name to a Multi step's joined picks, once (letter case
// ignored), keeping the picks already there in their order.
func AddPick(current, name string) string {
	name = strings.TrimSpace(name)
	var picks []string
	for _, p := range strings.Split(current, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.EqualFold(p, name) {
			name = ""
		}
		picks = append(picks, p)
	}
	if name != "" {
		picks = append(picks, name)
	}
	return strings.Join(picks, MultiPickSeparator)
}

// CreatorFrom names the step and the entry property a dependent step reads.
type CreatorFrom struct {
	Step     string `json:"step"`
	Property string `json:"property"`
	// AtProperty names a number on the entry chosen at Step: the level its
	// own pick is made at, in place of the field's CreatorDef.At.
	AtProperty string `json:"at_property,omitempty"`
}

// CreatorCount names a step and a number property that sets how many of
// this step the entry chosen there allows; Note names a text property on the
// same entry that explains it to the player.
type CreatorCount struct {
	Step     string `json:"step"`
	Property string `json:"property"`
	Note     string `json:"note,omitempty"`
}

// Play edit modes: who may change a field during play.
const (
	PlayEditOwner = "owner" // the claimed owner, or Scribe and above
	PlayEditGM    = "gm"    // Scribe and above only
	PlayEditNone  = "none"  // nobody through the play door
)

// Play kinds: the control shape and the value check a field gets.
const (
	PlayKindCounter    = "counter"
	PlayKindResource   = "resource"
	PlayKindConditions = "conditions"
	PlayKindChoice     = "choice"
	PlayKindText       = "text"
	PlayKindNames      = "names"
)

// Combat authority values: which side wins when Chronicle and Foundry disagree
// about a field during combat.
const (
	PlayAuthorityFoundry   = "foundry"
	PlayAuthorityChronicle = "chronicle"
)

// PlayDef is the manifest's per-field play-controls declaration. It only
// DECLARES; the write guard and sheet controls that act on it live elsewhere.
type PlayDef struct {
	// Edit is who may change the field during play: owner, gm or none.
	Edit string `json:"edit"`

	// Kind is counter, resource, conditions, choice or text.
	Kind string `json:"kind"`

	// Min and Max bound counter and resource values. Pointers so an explicit
	// 0 is distinguishable from absent.
	Min *float64 `json:"min,omitempty"`
	Max *float64 `json:"max,omitempty"`

	// MaxField names another number field in the same preset whose current
	// value is the upper bound; it wins over Max.
	MaxField string `json:"max_field,omitempty"`

	// Step is the size of one +/- nudge in the sheet.
	Step float64 `json:"step,omitempty"`

	// Options lists the allowed values for conditions and choice.
	Options []string `json:"options,omitempty"`

	// MaxLength bounds text and choice values.
	MaxLength int `json:"max_length,omitempty"`

	// ToFoundry overrides whether a play edit is written to Foundry. Nil
	// means follow the field's foundry_writable.
	ToFoundry *bool `json:"to_foundry,omitempty"`

	// CombatAuthority is foundry or chronicle; empty leaves it undecided.
	CombatAuthority string `json:"combat_authority,omitempty"`

	// Bell rings the campaign Directors' bell when the hero's player changes
	// the field, for numbers a table awards (Victories, XP) rather than ones
	// that move every turn.
	Bell bool `json:"bell,omitempty"`
}

// IsFoundryWritable returns whether this field should be written back to
// Foundry. Returns true if foundry_writable is nil (default) or explicitly true.
func (f FieldDef) IsFoundryWritable() bool {
	if f.FoundryWritable == nil {
		return true
	}
	return *f.FoundryWritable
}

// EntityPresetDef describes an entity type template that a module provides.
// When a campaign enables the module, these presets become available as
// entity type starting points.
type EntityPresetDef struct {
	// Slug is the URL-safe identifier (e.g., "dnd5e-character").
	Slug string `json:"slug"`

	// Name is the display name (e.g., "D&D Character").
	Name string `json:"name"`

	// NamePlural is the plural display name (e.g., "D&D Characters").
	NamePlural string `json:"name_plural"`

	// Icon is the Font Awesome icon class.
	Icon string `json:"icon"`

	// Color is the hex color for the entity type badge.
	Color string `json:"color"`

	// Category classifies the preset for feature gating (e.g., "character",
	// "item", "creature"). Used to identify which entity types belong to
	// specific features like the Armory (items) or NPC gallery (characters).
	Category string `json:"category,omitempty"`

	// FoundryItemType is the Foundry Item type an item preset's pages become
	// when a hero carries them (Draw Steel's "treasure"). Only the Foundry
	// module reads it.
	FoundryItemType string `json:"foundry_item_type,omitempty"`

	// Switch, on a preset whose category a campaign already has (the Items
	// every campaign starts with), says the preset's fields reach that
	// category only when the owner accepts a one-time switch, never by
	// themselves on enable or on a package update. Nil: the fields are added
	// as for any other preset.
	Switch *PresetSwitchDef `json:"switch,omitempty"`

	// FoundryActorType is the Foundry VTT Actor type string that corresponds
	// to this preset (e.g., "character", "hero", "npc"). Different game
	// systems use different actor types — D&D 5e uses "character", Draw Steel
	// uses "hero". The Foundry module reads this from the API to create and
	// filter actors of the correct type. Defaults to "character" if omitted.
	FoundryActorType string `json:"foundry_actor_type,omitempty"`

	// FoundryPullFields, when set, are the only field keys Foundry may send
	// back for this preset; Chronicle owns the rest. Absent means every
	// mapped field syncs both ways, as for heroes.
	FoundryPullFields []string `json:"foundry_pull_fields,omitempty"`

	// Fields are the default field definitions for entities of this type.
	Fields []FieldDef `json:"fields,omitempty"`

	// CreatorOrder names the character fields the hero creator asks first,
	// in this order; any other step follows in field order. Unknown keys are
	// ignored, so a system can name a step a campaign has no list for.
	CreatorOrder []string `json:"creator_order,omitempty"`

	// CreatorHides names entry properties the hero creator never prints:
	// numbers and keys only its sums read. They still reach the browser, so
	// nothing secret belongs here.
	CreatorHides []string `json:"creator_hides,omitempty"`

	// CreatorBuild asks the hero creator for its hands-on look, with what each
	// piece brings along (creator_build.go). Absent: the creator keeps its steps.
	CreatorBuild *CreatorBuildDef `json:"creator_build,omitempty"`

	// CreatorNumbers lets the hero creator fill in a new hero's starting
	// numbers from the entries picked at its steps. Absent: the creator
	// leaves every number for the sheet.
	CreatorNumbers *CreatorNumbersDef `json:"creator_numbers,omitempty"`
}

// CreatorNumbersDef is how a system's starting numbers come from the picked
// entries. Core keeps no game system's field or property names: the package
// names them here.
type CreatorNumbersDef struct {
	// Characteristics, when set, adds a creator step where the player puts
	// one of the picked entry's arrays on the fields it does not fix.
	Characteristics *CreatorCharacteristicsDef `json:"characteristics,omitempty"`

	// Sums set fields to the total of numbers read from picked entries
	// (Stamina from a class and a kit).
	Sums []CreatorSumDef `json:"sums,omitempty"`

	// Levels says what those numbers gain as the hero levels up.
	Levels *LevelNumbersDef `json:"levels,omitempty"`

	// Modifier says how a score turns into the number its parts use
	// (modifier_of). Absent, the score is used as it is.
	Modifier *CreatorModifierDef `json:"modifier,omitempty"`

	// Figures are the numbers the creator shows on the hero as the player
	// picks. Absent, it shows the ones it knows that some entry carries.
	Figures []CreatorFigureDef `json:"figures,omitempty"`
}

// CreatorModifierDef is (score - Base) / Per, rounded down.
type CreatorModifierDef struct {
	Base int `json:"base,omitempty"`
	Per  int `json:"per,omitempty"`
}

// Of is the modifier a score gives.
func (d *CreatorModifierDef) Of(score int) int {
	if d == nil {
		return score
	}
	return int(math.Floor(float64(score-d.Base) / float64(max(d.Per, 1))))
}

// CreatorFigureDef is one figure: a number a sum sets (Field), or a property
// of the entry picked at Step as it is written.
type CreatorFigureDef struct {
	Label    string `json:"label"`
	Field    string `json:"field,omitempty"`
	Step     string `json:"step,omitempty"`
	Property string `json:"property,omitempty"`
}

// CreatorRaisesDef lets the entry picked at Step raise the placed scores its
// Property names, by one of Spreads ("2, 1"), each to at most Max. The entry's
// FixedProperty names scores it always raises, each with its amount
// ("Constitution 2, Wisdom 1"); those aren't offered to the player.
type CreatorRaisesDef struct {
	Step          string   `json:"step"`
	Property      string   `json:"property,omitempty"`
	Spreads       []string `json:"spreads,omitempty"`
	FixedProperty string   `json:"fixed_property,omitempty"`
	Max           int      `json:"max,omitempty"`
}

// CreatorCharacteristicsDef names the fields an array is placed on and the
// properties of the entry picked at Step that fix some of them and list the
// arrays. An array entry is text such as "2, 1, 0, −1".
type CreatorCharacteristicsDef struct {
	Label          string   `json:"label,omitempty"`
	Step           string   `json:"step"`
	Fields         []string `json:"fields"`
	FixedProperty  string   `json:"fixed_property,omitempty"`
	FixedValue     int      `json:"fixed_value,omitempty"`
	ArraysProperty string   `json:"arrays_property"`
	// Raises, when set, is asked once the array is placed.
	Raises *CreatorRaisesDef `json:"raises,omitempty"`
}

// CreatorSumDef sets each of Fields to the sum of Parts. A part whose step
// has no pick, or whose entry lacks the number, adds nothing; a sum with no
// part found sets nothing, and neither does one that needs the modifier of a
// score the hero does not have yet: a total missing a part would be wrong.
type CreatorSumDef struct {
	Fields []string         `json:"fields"`
	Parts  []CreatorSumPart `json:"parts"`
	// Half sets the fields to half the sum, rounded down (a winded value).
	Half bool `json:"half,omitempty"`
	// Keep moves the fields along with the sum at a level-up, but only while
	// the sheet still holds exactly what the sum gave: any other number is
	// one somebody set (worn armor).
	Keep bool `json:"keep,omitempty"`
}

// CreatorSumPart is a number property of the entry picked at Step, the
// modifier of the score in the field ModifierOf, or the fixed number Value.
// With Modifier the property names a score field instead (a class that adds
// Wisdom to Armor Class), whose modifier is added when it raises the sum.
type CreatorSumPart struct {
	Step       string `json:"step,omitempty"`
	Property   string `json:"property,omitempty"`
	ModifierOf string `json:"modifier_of,omitempty"`
	Value      int    `json:"value,omitempty"`
	Modifier   bool   `json:"modifier,omitempty"`
}

// PresetSwitchDef is how a preset takes over a category the campaign already
// has. Core keeps no game system's field names: the package lists them.
type PresetSwitchDef struct {
	// Label names the fields in the owner's offer ("treasure fields").
	Label string `json:"label"`

	// Summary says in a few words what the switch adds, for the offer's
	// first line ("Type, Kind, Echelon, ..."). Absent: the field labels.
	Summary string `json:"summary,omitempty"`

	// SetAside are the category's own field keys the switch takes off every
	// page. Their values are kept, shown only to the GM, and come back if the
	// owner switches back.
	SetAside []string `json:"set_aside,omitempty"`

	// Reuse are keys the category and the preset share whose old values may
	// not fit the preset's field (a free-text Type becoming a pick list): a
	// value that isn't one of the preset field's options is set aside too.
	Reuse []string `json:"reuse,omitempty"`
}

// RelationPresetDef describes a relation type template that a module provides
// (e.g., "has-item" for inventory).
type RelationPresetDef struct {
	// Slug is the URL-safe identifier (e.g., "has-item").
	Slug string `json:"slug"`

	// Name is the display name (e.g., "Has Item").
	Name string `json:"name"`

	// ReverseName is the reverse direction label (e.g., "In Inventory Of").
	ReverseName string `json:"reverse_name"`

	// MetadataSchema defines the JSON metadata fields for this relation.
	// Keys are field names, values describe type and default value.
	MetadataSchema map[string]RelationFieldSchema `json:"metadata_schema,omitempty"`
}

// RelationFieldSchema defines a single metadata field on a relation preset.
type RelationFieldSchema struct {
	Type    string `json:"type"`    // "number", "boolean", "string"
	Default any    `json:"default"` // Default value for new relations.
}

// CharacterPreset returns the first entity preset whose slug ends with
// "-character", or nil if no character preset is defined. Used by the
// sync API to expose character field templates for actor sync.
func (m *SystemManifest) CharacterPreset() *EntityPresetDef {
	for i := range m.EntityPresets {
		if strings.HasSuffix(m.EntityPresets[i].Slug, "-character") {
			return &m.EntityPresets[i]
		}
	}
	return nil
}

// CharacterPresetByCategory returns the first entity preset with category
// "character", or nil. Preferred over CharacterPreset (slug-suffix heuristic)
// for player-character field adoption: category is the explicit marker a system
// declares, mirroring ItemPreset.
func (m *SystemManifest) CharacterPresetByCategory() *EntityPresetDef {
	for i := range m.EntityPresets {
		if m.EntityPresets[i].Category == "character" {
			return &m.EntityPresets[i]
		}
	}
	return nil
}

// HasWidget reports whether this manifest declares a widget with the given
// slug. Lets callers gate an optional page mount on "does the enabled
// system actually provide this widget" instead of hardcoding a check
// against one specific system package.
func (m *SystemManifest) HasWidget(slug string) bool {
	for i := range m.Widgets {
		if m.Widgets[i].Slug == slug {
			return true
		}
	}
	return false
}

// HasCharacterSheet reports whether the system draws character pages itself:
// a renderer bound to the "character" category, or to the slug of one of its
// character presets. Only such a page carries a sheet for the sheet styles to
// dress, so without one a sheet style picks nothing a player can see.
func (m *SystemManifest) HasCharacterSheet() bool {
	if m == nil {
		return false
	}
	for _, r := range m.Renderers {
		if r.PresetCategory == "character" {
			return true
		}
		for i := range m.EntityPresets {
			if r.Slug != "" && r.Slug == m.EntityPresets[i].Slug && m.EntityPresets[i].Category == "character" {
				return true
			}
		}
	}
	return false
}

// ItemPreset returns the first entity preset with category "item", or nil
// if no item preset is defined. Used by the Armory plugin and item sync.
func (m *SystemManifest) ItemPreset() *EntityPresetDef {
	for i := range m.EntityPresets {
		if m.EntityPresets[i].Category == "item" {
			return &m.EntityPresets[i]
		}
	}
	return nil
}

// ItemFieldsForAPI builds the API response for item preset fields.
// Returns nil if no item preset exists.
func (m *SystemManifest) ItemFieldsForAPI() *CharacterFieldsResponse {
	return m.presetFieldsForAPI(m.ItemPreset())
}

// CreaturePreset returns the first entity preset with category "creature",
// or nil. Used by creature sync to Foundry NPC actors.
func (m *SystemManifest) CreaturePreset() *EntityPresetDef {
	for i := range m.EntityPresets {
		if m.EntityPresets[i].Category == "creature" {
			return &m.EntityPresets[i]
		}
	}
	return nil
}

// CreatureFieldsForAPI builds the API response for creature preset fields.
// Returns nil if no creature preset exists.
func (m *SystemManifest) CreatureFieldsForAPI() *CharacterFieldsResponse {
	return m.presetFieldsForAPI(m.CreaturePreset())
}

// presetFieldsForAPI exports one preset's fields with their Foundry
// annotations for the Foundry module. Returns nil for a nil preset.
//
// A GM-only field goes out with no Foundry mapping at all, whatever the
// manifest declares: Foundry sends a document to every player who can see
// it and system sheets show its fields, so a GM-only value written onto an
// actor or item reaches players. Leaving the mapping out also stops a
// player's edit of that Foundry field from flowing back into the GM-only
// value. The declared path goes out as foundry_clear_path only, so the
// module can clear a copy an earlier sync left there.
func (m *SystemManifest) presetFieldsForAPI(preset *EntityPresetDef) *CharacterFieldsResponse {
	if preset == nil {
		return nil
	}

	fields := make([]CharacterFieldExport, len(preset.Fields))
	for i, f := range preset.Fields {
		if f.GMOnly {
			fields[i] = CharacterFieldExport{
				Key:              f.Key,
				Label:            f.Label,
				Type:             f.Type,
				GMOnly:           true,
				FoundryClearPath: f.FoundryPath,
			}
			continue
		}
		fields[i] = CharacterFieldExport{
			Key:               f.Key,
			Label:             f.Label,
			Type:              f.Type,
			OwnerOnly:         f.OwnerOnly,
			FoundryPath:       f.FoundryPath,
			FoundryWritable:   exportWritable(f),
			FoundryChoices:    f.FoundryChoices,
			FoundryFormat:     f.FoundryFormat,
			FoundryCollection: f.FoundryCollection,
			FoundryItemType:   f.FoundryItemType,
			FoundryItemFields: f.FoundryItemFields,
			FoundryItemAdded:  f.FoundryItemAdded,
			FoundryItemSingle: f.FoundryItemSingle,
			FoundryItemJoin:   f.FoundryItemJoin,

			FoundryEntryFields:  f.FoundryEntryFields,
			FoundryEntryEffects: f.FoundryEntryEffects,
			FoundryEntryItems:   f.FoundryEntryItems,
		}
	}

	return &CharacterFieldsResponse{
		SystemID:          m.ID,
		PresetSlug:        preset.Slug,
		PresetName:        preset.Name,
		FoundrySystemID:   m.FoundrySystemID,
		FoundryItemPrefer: m.FoundryItemPrefer,
		FoundryActorType:  preset.FoundryActorType,
		FoundryItemType:   preset.FoundryItemType,
		FoundryPullFields: preset.FoundryPullFields,
		Fields:            fields,
	}
}

// exportWritable is the foundry_writable the module is sent. A path field
// is writable unless the system says not. An item collection field (perks,
// bought traits) is written as items only when the system asks for it in so
// many words: the module would otherwise make items for lists Foundry leads,
// such as features. Sent false, a written list never reaches Foundry, and
// the module's next push sends Foundry's copy back over Chronicle's.
func exportWritable(f FieldDef) bool {
	if f.FoundryCollection != "" {
		return f.FoundryWritable != nil && *f.FoundryWritable
	}
	return f.FoundryPath != "" && f.IsFoundryWritable()
}

// Restrict applies restrictions a campaign added to the preset's fields: a
// key in gmOnly goes out as a GM-only field (no Foundry mapping, as in
// presetFieldsForAPI) and a key in ownerOnly is marked owner-only. A campaign
// can only add restrictions here, never lift the manifest's.
func (r *CharacterFieldsResponse) Restrict(gmOnly, ownerOnly map[string]bool) {
	if r == nil {
		return
	}
	for i, f := range r.Fields {
		switch {
		case f.GMOnly:
			continue
		case gmOnly[f.Key]:
			r.Fields[i] = CharacterFieldExport{
				Key:              f.Key,
				Label:            f.Label,
				Type:             f.Type,
				GMOnly:           true,
				FoundryClearPath: f.FoundryPath,
			}
		case ownerOnly[f.Key]:
			r.Fields[i].OwnerOnly = true
		}
	}
}

// CharacterFieldsResponse is the API response shape for the character
// fields endpoint, containing field definitions with Foundry annotations.
type CharacterFieldsResponse struct {
	SystemID         string `json:"system_id"`
	PresetSlug       string `json:"preset_slug"`
	PresetName       string `json:"preset_name"`
	FoundrySystemID  string `json:"foundry_system_id,omitempty"`
	FoundryActorType string `json:"foundry_actor_type,omitempty"`
	// FoundryItemPrefer: see SystemManifest.FoundryItemPrefer.
	FoundryItemPrefer map[string]any `json:"foundry_item_prefer,omitempty"`
	// FoundryItemType is the Foundry Item type an item preset's pages
	// become; empty for actor presets.
	FoundryItemType string `json:"foundry_item_type,omitempty"`
	// FoundryPullFields lists the only keys Foundry may send back; absent
	// means all mapped fields sync both ways.
	FoundryPullFields []string               `json:"foundry_pull_fields,omitempty"`
	Fields            []CharacterFieldExport `json:"fields"`
}

// CharacterFieldExport is a single field definition exported for the
// Foundry module's generic adapter.
type CharacterFieldExport struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Type  string `json:"type"`
	// GMOnly marks a field whose value players never see; it carries no
	// Foundry mapping (see presetFieldsForAPI).
	GMOnly bool `json:"gm_only,omitempty"`
	// OwnerOnly marks a field only the GM and the page's own player see.
	OwnerOnly bool `json:"owner_only,omitempty"`
	// FoundryClearPath is where the manifest maps a GM-only field. Sync never
	// writes there; the module empties it when it still holds the GM-only value.
	FoundryClearPath  string            `json:"foundry_clear_path,omitempty"`
	FoundryPath       string            `json:"foundry_path,omitempty"`
	FoundryWritable   bool              `json:"foundry_writable"`
	FoundryChoices    string            `json:"foundry_choices,omitempty"`
	FoundryFormat     string            `json:"foundry_format,omitempty"`
	FoundryCollection string            `json:"foundry_collection,omitempty"`
	FoundryItemType   []string          `json:"foundry_item_type,omitempty"`
	FoundryItemFields map[string]string `json:"foundry_item_fields,omitempty"`
	FoundryItemSingle bool              `json:"foundry_item_single,omitempty"`
	FoundryItemJoin   bool              `json:"foundry_item_join,omitempty"`
	// FoundryItemAdded: see FieldDef.FoundryItemAdded.
	FoundryItemAdded map[string]AddedValueDef `json:"foundry_item_added,omitempty"`
	// FoundryEntryFields: see FieldDef.FoundryEntryFields.
	FoundryEntryFields map[string]EntryFieldDef `json:"foundry_entry_fields,omitempty"`
	// FoundryEntryEffects: see FieldDef.FoundryEntryEffects.
	FoundryEntryEffects map[string]EntryEffectDef `json:"foundry_entry_effects,omitempty"`
	// FoundryEntryItems: see FieldDef.FoundryEntryItems.
	FoundryEntryItems map[string]EntryItemDef `json:"foundry_entry_items,omitempty"`
}

// CharacterFieldsForAPI builds the API response for character preset fields.
// Returns nil if no character preset exists.
func (m *SystemManifest) CharacterFieldsForAPI() *CharacterFieldsResponse {
	return m.presetFieldsForAPI(m.CharacterPreset())
}

// ValidationReport summarizes a system manifest's capabilities and readiness.
// Used to give campaign owners clear feedback after uploading a custom system.
type ValidationReport struct {
	// CategoryCount is the number of reference data categories.
	CategoryCount int `json:"category_count"`

	// TotalFields is the total number of fields across all categories.
	TotalFields int `json:"total_fields"`

	// PresetCount is the number of entity presets defined.
	PresetCount int `json:"preset_count"`

	// HasCharacterPreset indicates a character preset was found.
	HasCharacterPreset bool `json:"has_character_preset"`

	// CharacterFieldCount is the number of fields on the character preset.
	CharacterFieldCount int `json:"character_field_count"`

	// HasItemPreset indicates an item-category preset was found.
	HasItemPreset bool `json:"has_item_preset"`

	// ItemFieldCount is the number of fields on the item preset.
	ItemFieldCount int `json:"item_field_count"`

	// FoundryCompatible indicates foundry_system_id is set.
	FoundryCompatible bool `json:"foundry_compatible"`

	// FoundrySystemID is the declared Foundry system ID (if any).
	FoundrySystemID string `json:"foundry_system_id,omitempty"`

	// FoundryMappedFields is how many character fields have foundry_path set.
	FoundryMappedFields int `json:"foundry_mapped_fields"`

	// FoundryWritableFields is how many mapped fields are writable to Foundry.
	FoundryWritableFields int `json:"foundry_writable_fields"`

	// WidgetCount is the number of JS widgets provided by this system.
	WidgetCount int `json:"widget_count"`

	// Warnings lists non-fatal issues the owner should be aware of.
	Warnings []string `json:"warnings,omitempty"`
}

// BuildValidationReport analyzes the manifest and produces a summary of
// capabilities, Foundry compatibility, and any warnings.
func (m *SystemManifest) BuildValidationReport() *ValidationReport {
	r := &ValidationReport{
		CategoryCount:     len(m.Categories),
		PresetCount:       len(m.EntityPresets),
		WidgetCount:       len(m.Widgets),
		FoundrySystemID:   m.FoundrySystemID,
		FoundryCompatible: m.FoundrySystemID != "",
	}

	// Count category fields.
	for _, cat := range m.Categories {
		r.TotalFields += len(cat.Fields)
	}

	// Analyze character preset.
	if preset := m.CharacterPreset(); preset != nil {
		r.HasCharacterPreset = true
		r.CharacterFieldCount = len(preset.Fields)

		for _, f := range preset.Fields {
			if f.FoundryPath != "" {
				r.FoundryMappedFields++
				if f.IsFoundryWritable() {
					r.FoundryWritableFields++
				}
			}
		}
	}

	// Analyze item preset.
	if itemPreset := m.ItemPreset(); itemPreset != nil {
		r.HasItemPreset = true
		r.ItemFieldCount = len(itemPreset.Fields)
	}

	// Play blocks dropped at load.
	r.Warnings = append(r.Warnings, m.PlayWarnings...)
	r.Warnings = append(r.Warnings, m.DesignWarnings...)
	r.Warnings = append(r.Warnings, m.EntryFieldWarnings...)
	r.Warnings = append(r.Warnings, m.HeroPictureWarnings...)
	r.Warnings = append(r.Warnings, m.CreatorBuildWarnings...)

	// Generate warnings.
	if r.CategoryCount == 0 {
		r.Warnings = append(r.Warnings, "No reference data categories defined")
	}
	if r.PresetCount == 0 {
		r.Warnings = append(r.Warnings, "No entity presets defined — campaigns won't get auto-created entity types")
	}
	if !r.HasCharacterPreset {
		r.Warnings = append(r.Warnings, "No character preset found (slug ending in '-character') — Foundry character sync won't work")
	}
	if r.HasCharacterPreset && !r.FoundryCompatible {
		r.Warnings = append(r.Warnings, "Character preset exists but no foundry_system_id set — Foundry auto-detection disabled")
	}
	if r.HasCharacterPreset && r.FoundryCompatible && r.FoundryMappedFields == 0 {
		r.Warnings = append(r.Warnings, "foundry_system_id is set but no fields have foundry_path — character sync will be name-only")
	}

	return r
}

// CategoryNames returns a flat list of category display names.
// Convenience method for backward-compatible display on admin pages.
func (m *SystemManifest) CategoryNames() []string {
	names := make([]string, len(m.Categories))
	for i, c := range m.Categories {
		names[i] = c.Name
	}
	return names
}

// LoadManifest reads a manifest.json file from disk, unmarshals it, and
// validates required fields. Returns the parsed manifest or an error.
func LoadManifest(path string) (*SystemManifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading manifest %s: %w", path, err)
	}

	var m SystemManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parsing manifest %s: %w", path, err)
	}

	if err := ValidateManifest(&m); err != nil {
		return nil, fmt.Errorf("validating manifest %s: %w", path, err)
	}

	return &m, nil
}

// ValidFieldTypes is the whitelist of accepted field type values.
// Manifests with unknown field types are rejected during validation.
var ValidFieldTypes = map[string]bool{
	"string":   true,
	"number":   true,
	"boolean":  true,
	"list":     true,
	"markdown": true,
	"enum":     true,
	"url":      true,
}

// Manifest content limits to prevent resource exhaustion.
const (
	// maxCategories leaves room for a rulebook's full set of reference lists;
	// a three-book game system needs more than twenty.
	maxCategories        = 40
	maxFieldsPerCategory = 100
	// maxFieldsPerPreset bounds the field count of a single entity preset.
	// It matches maxFieldsPerCategory (100): both are abuse/resource-exhaustion
	// guards on third-party manifests, and there is no structural reason a
	// preset should tolerate fewer fields than a category. A data-rich game
	// system (e.g. a Draw Steel hero sheet) can legitimately approach this.
	maxFieldsPerPreset = 100
	maxEntityPresets   = 10
	maxRelationPresets = 20
	maxWidgets         = 10
	maxTextRenderers   = 5
	maxRenderers       = 10
	maxEntityPanels    = 10
	// A play block's options become controls on a character page, so a
	// package cannot flood one with an unbounded list or long labels.
	maxPlayOptions      = 50
	maxPlayOptionLength = 64
)

// slugPattern matches valid manifest IDs and preset slugs.
var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// ValidateManifest checks that a manifest has all required fields and
// valid values. Returns a descriptive error for the first violation found.
func ValidateManifest(m *SystemManifest) error {
	if m.ID == "" {
		return fmt.Errorf("id is required")
	}
	if m.Name == "" {
		return fmt.Errorf("name is required")
	}
	// Default version when omitted — the package manager overwrites this
	// with the GitHub release tag during install. This prevents validation
	// failures for manifests that rely on external version management.
	if m.Version == "" {
		m.Version = "0.0.0"
	}
	if m.APIVersion == "" {
		return fmt.Errorf("api_version is required")
	}

	// Validate status if provided (default to coming_soon if empty).
	if m.Status == "" {
		m.Status = StatusComingSoon
	}
	if m.Status != StatusAvailable && m.Status != StatusComingSoon {
		return fmt.Errorf("invalid status %q (must be %q or %q)", m.Status, StatusAvailable, StatusComingSoon)
	}

	// Validate ID format.
	if !slugPattern.MatchString(m.ID) {
		return fmt.Errorf("id %q must contain only lowercase letters, numbers, hyphens, and underscores", m.ID)
	}

	// Enforce content limits.
	if len(m.Categories) > maxCategories {
		return fmt.Errorf("too many categories (%d, max %d)", len(m.Categories), maxCategories)
	}
	if len(m.EntityPresets) > maxEntityPresets {
		return fmt.Errorf("too many entity presets (%d, max %d)", len(m.EntityPresets), maxEntityPresets)
	}
	if len(m.RelationPresets) > maxRelationPresets {
		return fmt.Errorf("too many relation presets (%d, max %d)", len(m.RelationPresets), maxRelationPresets)
	}

	// Validate categories.
	for i, cat := range m.Categories {
		if cat.Slug == "" {
			return fmt.Errorf("category %d: slug is required", i)
		}
		if !slugPattern.MatchString(cat.Slug) {
			return fmt.Errorf("category %d: slug %q must contain only lowercase letters, numbers, hyphens, and underscores", i, cat.Slug)
		}
		if cat.Name == "" {
			return fmt.Errorf("category %d (%s): name is required", i, cat.Slug)
		}
		if len(cat.Fields) > maxFieldsPerCategory {
			return fmt.Errorf("category %q: too many fields (%d, max %d)", cat.Slug, len(cat.Fields), maxFieldsPerCategory)
		}
		for j, f := range cat.Fields {
			if err := validateFieldDef(f, fmt.Sprintf("category %q field %d", cat.Slug, j)); err != nil {
				return err
			}
		}
	}

	// Validate entity presets.
	for i, preset := range m.EntityPresets {
		if preset.Slug == "" {
			return fmt.Errorf("entity preset %d: slug is required", i)
		}
		if !slugPattern.MatchString(preset.Slug) {
			return fmt.Errorf("entity preset %d: slug %q must contain only lowercase letters, numbers, hyphens, and underscores", i, preset.Slug)
		}
		if preset.Name == "" {
			return fmt.Errorf("entity preset %d (%s): name is required", i, preset.Slug)
		}
		if len(preset.Fields) > maxFieldsPerPreset {
			return fmt.Errorf("entity preset %q: too many fields (%d, max %d)", preset.Slug, len(preset.Fields), maxFieldsPerPreset)
		}
		for j, f := range preset.Fields {
			if err := validateFieldDef(f, fmt.Sprintf("preset %q field %d", preset.Slug, j)); err != nil {
				return err
			}
		}
	}

	m.sanitizePlayBlocks()
	m.sanitizeCreatorBlocks()
	m.sanitizeCreatorBuild()
	m.sanitizeEntryFields()
	m.sanitizeHeroPictures()
	m.sanitizeEntryEffects()
	m.sanitizeEntryItems()
	m.sanitizeAddedItems()

	// Validate widgets.
	if len(m.Widgets) > maxWidgets {
		return fmt.Errorf("too many widgets (%d, max %d)", len(m.Widgets), maxWidgets)
	}
	for i, w := range m.Widgets {
		if w.Slug == "" {
			return fmt.Errorf("widget %d: slug is required", i)
		}
		if !slugPattern.MatchString(w.Slug) {
			return fmt.Errorf("widget %d: slug %q must contain only lowercase letters, numbers, hyphens, and underscores", i, w.Slug)
		}
		if w.Name == "" {
			return fmt.Errorf("widget %d (%s): name is required", i, w.Slug)
		}
		// Accept "file" as an alias for "script_file" (backward compatibility).
		if w.ScriptFile == "" && w.File != "" {
			m.Widgets[i].ScriptFile = w.File
			w.ScriptFile = w.File
		}
		if w.ScriptFile == "" {
			return fmt.Errorf("widget %d (%s): script_file is required", i, w.Slug)
		}
		if !strings.HasSuffix(w.ScriptFile, ".js") {
			return fmt.Errorf("widget %d (%s): script_file must end in .js", i, w.Slug)
		}
		if strings.Contains(w.ScriptFile, "..") {
			return fmt.Errorf("widget %d (%s): script_file must not contain path traversal", i, w.Slug)
		}
		if err := tilegrid.ValidateSizeList(w.TileSizes); err != nil {
			return fmt.Errorf("widget %d (%s): tile_sizes: %w", i, w.Slug, err)
		}
	}

	// Validate text renderers.
	if len(m.TextRenderers) > maxTextRenderers {
		return fmt.Errorf("too many text_renderers (%d, max %d)", len(m.TextRenderers), maxTextRenderers)
	}
	for i, tr := range m.TextRenderers {
		if tr.Slug == "" {
			return fmt.Errorf("text_renderer %d: slug is required", i)
		}
		if !slugPattern.MatchString(tr.Slug) {
			return fmt.Errorf("text_renderer %d: slug %q must contain only lowercase letters, numbers, hyphens, and underscores", i, tr.Slug)
		}
		if tr.File == "" {
			return fmt.Errorf("text_renderer %d (%s): file is required", i, tr.Slug)
		}
		if !strings.HasSuffix(tr.File, ".js") {
			return fmt.Errorf("text_renderer %d (%s): file must end in .js", i, tr.Slug)
		}
		if strings.Contains(tr.File, "..") {
			return fmt.Errorf("text_renderer %d (%s): file must not contain path traversal", i, tr.Slug)
		}
	}

	if err := validateWidgetLoading(m); err != nil {
		return err
	}

	if err := validateDMScreen(m.DMScreen); err != nil {
		return fmt.Errorf("dm_screen: %w", err)
	}

	// Validate renderers. Each renderer.slug must reference an entity preset
	// declared in this same manifest, and renderer.widget must reference a
	// widget declared in this manifest. Cross-manifest references are
	// forbidden — a manifest must own everything it claims to render.
	if len(m.Renderers) > maxRenderers {
		return fmt.Errorf("too many renderers (%d, max %d)", len(m.Renderers), maxRenderers)
	}
	if len(m.Renderers) > 0 {
		presetSlugs := make(map[string]struct{}, len(m.EntityPresets))
		presetCategories := make(map[string]struct{}, len(m.EntityPresets))
		for _, p := range m.EntityPresets {
			presetSlugs[p.Slug] = struct{}{}
			if p.Category != "" {
				presetCategories[p.Category] = struct{}{}
			}
		}
		widgetSlugs := make(map[string]struct{}, len(m.Widgets))
		for _, w := range m.Widgets {
			widgetSlugs[w.Slug] = struct{}{}
		}
		for i, r := range m.Renderers {
			// Exactly one of slug or preset_category binds the renderer.
			if (r.Slug == "") == (r.PresetCategory == "") {
				return fmt.Errorf("renderer %d: exactly one of slug or preset_category must be set", i)
			}
			if r.Widget == "" {
				return fmt.Errorf("renderer %d: widget is required", i)
			}
			if !slugPattern.MatchString(r.Widget) {
				return fmt.Errorf("renderer %d: widget %q must contain only lowercase letters, numbers, hyphens, and underscores", i, r.Widget)
			}
			if _, ok := widgetSlugs[r.Widget]; !ok {
				return fmt.Errorf("renderer %d: widget %q must match a widgets[].slug declared in this manifest", i, r.Widget)
			}
			if r.Slug != "" {
				if !slugPattern.MatchString(r.Slug) {
					return fmt.Errorf("renderer %d: slug %q must contain only lowercase letters, numbers, hyphens, and underscores", i, r.Slug)
				}
				if _, ok := presetSlugs[r.Slug]; !ok {
					return fmt.Errorf("renderer %d (%s): slug must match an entity_presets[].slug declared in this manifest", i, r.Slug)
				}
				continue
			}
			// preset_category binding.
			if !slugPattern.MatchString(r.PresetCategory) {
				return fmt.Errorf("renderer %d: preset_category %q must contain only lowercase letters, numbers, hyphens, and underscores", i, r.PresetCategory)
			}
			if _, ok := presetCategories[r.PresetCategory]; !ok {
				return fmt.Errorf("renderer %d (preset %s): preset_category must match an entity_presets[].category declared in this manifest", i, r.PresetCategory)
			}
		}
	}

	if err := validateEntityPanels(m); err != nil {
		return fmt.Errorf("entity_panels: %w", err)
	}

	if err := validateFightPractice(m); err != nil {
		return fmt.Errorf("fight_practice: %w", err)
	}

	if err := validateTerms(m.Terms); err != nil {
		return fmt.Errorf("terms: %w", err)
	}

	if err := validateRules(m.Rules); err != nil {
		return fmt.Errorf("rules: %w", err)
	}

	if err := validateCrafting(m.Crafting); err != nil {
		return fmt.Errorf("crafting: %w", err)
	}

	if err := validateCrits(m.Crits); err != nil {
		return fmt.Errorf("crits: %w", err)
	}

	if err := validateShopTests(m.ShopTests); err != nil {
		return fmt.Errorf("shop_tests: %w", err)
	}

	if err := validateGoods(m); err != nil {
		return fmt.Errorf("goods: %w", err)
	}

	m.sanitizeDesigns()

	// Text stays as written. Every place it is shown escapes it on output
	// (templ, escapeHtml, textContent); escaping here as well showed players
	// "D&amp;D", and a system's own widgets are trusted script anyway.
	return nil
}

// validateEntityPanels checks that each panel names a widget this manifest
// ships and a supported audience. Like renderers, a manifest may only mount its
// own widgets, so a rename cannot leave a panel pointing at nothing.
func validateEntityPanels(m *SystemManifest) error {
	if len(m.EntityPanels) > maxEntityPanels {
		return fmt.Errorf("too many entity panels (%d, max %d)", len(m.EntityPanels), maxEntityPanels)
	}
	widgetSlugs := make(map[string]struct{}, len(m.Widgets))
	for _, w := range m.Widgets {
		widgetSlugs[w.Slug] = struct{}{}
	}
	for i, p := range m.EntityPanels {
		if p.Widget == "" {
			return fmt.Errorf("panel %d: widget is required", i)
		}
		if !slugPattern.MatchString(p.Widget) {
			return fmt.Errorf("panel %d: widget %q must contain only lowercase letters, numbers, hyphens, and underscores", i, p.Widget)
		}
		if _, ok := widgetSlugs[p.Widget]; !ok {
			return fmt.Errorf("panel %d: widget %q must match a widgets[].slug declared in this manifest", i, p.Widget)
		}
		if p.AppliesTo != EntityPanelAppliesNPC && p.AppliesTo != EntityPanelAppliesCreature {
			return fmt.Errorf("panel %d: applies_to %q is not supported (only %q or %q)", i, p.AppliesTo, EntityPanelAppliesNPC, EntityPanelAppliesCreature)
		}
	}
	return nil
}

// validateFightPractice checks that fight_practice names only widgets this
// manifest ships and field keys shaped like keys.
func validateFightPractice(m *SystemManifest) error {
	fp := m.FightPractice
	if fp == nil {
		return nil
	}
	shipped := map[string]bool{}
	for _, w := range m.Widgets {
		shipped[w.Slug] = true
	}
	if len(fp.PrivateRolls) > maxEntityPanels {
		return fmt.Errorf("private_rolls: at most %d widgets", maxEntityPanels)
	}
	for i, w := range fp.PrivateRolls {
		if !shipped[w] {
			return fmt.Errorf("private_rolls %d: widget %q must match a widgets[].slug declared in this manifest", i, w)
		}
	}
	if fp.HeroView != "" && !shipped[fp.HeroView] {
		return fmt.Errorf("hero_view: widget %q must match a widgets[].slug declared in this manifest", fp.HeroView)
	}
	for name, k := range map[string]string{"hero_stamina": fp.HeroStamina, "hero_stamina_now": fp.HeroStaminaNow} {
		if k != "" && !slugPattern.MatchString(k) {
			return fmt.Errorf("%s: %q must contain only lowercase letters, numbers, hyphens, and underscores", name, k)
		}
	}
	return nil
}

// validateFieldDef checks a single field definition for required fields
// and valid type values.
func validateFieldDef(f FieldDef, context string) error {
	if f.Key == "" {
		return fmt.Errorf("%s: key is required", context)
	}
	if f.Label == "" {
		return fmt.Errorf("%s (%s): label is required", context, f.Key)
	}
	if f.Type == "" {
		return fmt.Errorf("%s (%s): type is required", context, f.Key)
	}
	if !ValidFieldTypes[f.Type] {
		return fmt.Errorf("%s (%s): unknown field type %q (valid: string, number, boolean, list, markdown, enum, url)", context, f.Key, f.Type)
	}
	return nil
}

// sanitizePlayBlocks validates every preset field's play block and drops the
// ones that fail, recording a warning for each. A bad block must not refuse
// the whole system: the field still works as an ordinary field, it just has no
// play controls. Only presets are checked because only they become entity
// fields; category fields describe reference data.
func (m *SystemManifest) sanitizePlayBlocks() {
	for i := range m.EntityPresets {
		preset := &m.EntityPresets[i]
		for j := range preset.Fields {
			f := &preset.Fields[j]
			if f.Play == nil {
				continue
			}
			reason := validatePlayDef(*f, preset.Fields)
			if reason == "" {
				continue
			}
			f.Play = nil
			msg := fmt.Sprintf("Preset %q field %q: play block ignored: %s", preset.Slug, f.Key, reason)
			m.PlayWarnings = append(m.PlayWarnings, msg)
			slog.Warn("system manifest: play block dropped",
				slog.String("system", m.ID),
				slog.String("preset", preset.Slug),
				slog.String("field", f.Key),
				slog.String("reason", reason))
		}
	}
}

// validatePlayDef returns why f's play block is unusable, or "" when it is
// fine. siblings is the whole field list of the same preset, which max_field
// is resolved against.
func validatePlayDef(f FieldDef, siblings []FieldDef) string {
	p := f.Play
	switch p.Edit {
	case PlayEditOwner, PlayEditGM, PlayEditNone:
	default:
		return fmt.Sprintf("unknown edit %q (valid: owner, gm, none)", p.Edit)
	}
	switch p.Kind {
	case PlayKindCounter, PlayKindResource, PlayKindConditions, PlayKindChoice, PlayKindText, PlayKindNames:
	default:
		return fmt.Sprintf("unknown kind %q (valid: counter, resource, conditions, choice, text, names)", p.Kind)
	}
	switch p.CombatAuthority {
	case "", PlayAuthorityFoundry, PlayAuthorityChronicle:
	default:
		return fmt.Sprintf("unknown combat_authority %q (valid: foundry, chronicle)", p.CombatAuthority)
	}
	// A GM-only value is hidden from players, so letting a player write it
	// would be a blind write to a secret.
	if f.GMOnly && p.Edit == PlayEditOwner {
		return "a gm_only field cannot be owner-editable"
	}
	if (p.Kind == PlayKindConditions || p.Kind == PlayKindChoice) && len(p.Options) == 0 {
		return fmt.Sprintf("kind %q needs a non-empty options list", p.Kind)
	}
	if len(p.Options) > maxPlayOptions {
		return fmt.Sprintf("options has %d entries (max %d)", len(p.Options), maxPlayOptions)
	}
	for _, o := range p.Options {
		if o == "" || utf8.RuneCountInString(o) > maxPlayOptionLength {
			return fmt.Sprintf("each option must be 1 to %d characters", maxPlayOptionLength)
		}
	}
	if p.Min != nil && p.Max != nil && *p.Min > *p.Max {
		return fmt.Sprintf("min %v is greater than max %v", *p.Min, *p.Max)
	}
	if p.Step < 0 {
		return "step must not be negative"
	}
	if p.MaxLength < 0 {
		return "max_length must not be negative"
	}
	if p.MaxField != "" {
		if p.MaxField == f.Key {
			return "max_field names the field itself"
		}
		var target *FieldDef
		for k := range siblings {
			if siblings[k].Key == p.MaxField {
				target = &siblings[k]
				break
			}
		}
		if target == nil {
			return fmt.Sprintf("max_field %q is not a field of this preset", p.MaxField)
		}
		if target.Type != "number" {
			return fmt.Sprintf("max_field %q is a %s field, not a number", p.MaxField, target.Type)
		}
	}
	return ""
}

// sanitizeCreatorBlocks drops the parts of a field's creator block that do
// not hold together, logging each. A bad part must not refuse the system or
// the field: the step then behaves as if the part were never declared.
func (m *SystemManifest) sanitizeCreatorBlocks() {
	for i := range m.EntityPresets {
		preset := &m.EntityPresets[i]
		textField := map[string]bool{}
		for _, f := range preset.Fields {
			if f.Type == "string" {
				textField[f.Key] = true
			}
		}
		drop := func(f *FieldDef, part, reason string) {
			slog.Warn("system manifest: creator part dropped",
				slog.String("system", m.ID),
				slog.String("preset", preset.Slug),
				slog.String("field", f.Key),
				slog.String("part", part),
				slog.String("reason", reason))
		}
		for j := range preset.Fields {
			f := &preset.Fields[j]
			c := f.Creator
			if c == nil {
				continue
			}
			if c.From != nil {
				switch {
				case !textField[c.From.Step] || c.From.Step == f.Key:
					drop(f, "from", "step is not another string field of this preset")
					c.From = nil
				case !ValidChoiceFieldKey(c.From.Property):
					drop(f, "from", "property is not a plain identifier")
					c.From = nil
				case c.From.AtProperty != "" && !ValidChoiceFieldKey(c.From.AtProperty):
					drop(f, "from", "at_property is not a plain identifier")
					c.From.AtProperty = ""
				}
			}
			kept := c.CountFrom[:0:0]
			for _, cf := range c.CountFrom {
				switch {
				case !textField[cf.Step] || cf.Step == f.Key:
					drop(f, "count_from", "step is not another string field of this preset")
				case !ValidChoiceFieldKey(cf.Property):
					drop(f, "count_from", "property is not a plain identifier")
				case cf.Note != "" && !ValidChoiceFieldKey(cf.Note):
					drop(f, "count_from", "note is not a plain identifier")
				default:
					kept = append(kept, cf)
				}
			}
			c.CountFrom = kept
		}
		// A chain of from steps that loops would never finish building its
		// lists, so the step that closes the loop loses its from.
		for j := range preset.Fields {
			f := &preset.Fields[j]
			if f.Creator == nil || f.Creator.From == nil {
				continue
			}
			seen := map[string]bool{f.Key: true}
			cur := f.Creator.From.Step
			for cur != "" {
				if seen[cur] {
					drop(f, "from", "steps depend on each other in a loop")
					f.Creator.From = nil
					break
				}
				seen[cur] = true
				cur = creatorParentOf(preset, cur)
			}
		}
	}
}

// creatorParentOf returns the step a field's list is read from, "" when it
// has none.
func creatorParentOf(p *EntityPresetDef, key string) string {
	for i := range p.Fields {
		if p.Fields[i].Key == key && p.Fields[i].Creator != nil && p.Fields[i].Creator.From != nil {
			return p.Fields[i].Creator.From.Step
		}
	}
	return ""
}

// HeroPickKeys names the character fields whose value marks a page as a
// hero's: the class (the first field mapped to the system's class item, else
// "class") and each single-item hero choice mapped to one concrete item type
// (ancestry, culture, career, kit), leaving out subclass and the class item's
// read-outs (level, heroic resource). It matches how the Foundry module reads
// the same mapping to tell heroes from NPCs.
func (p *EntityPresetDef) HeroPickKeys() []string {
	classKey := ""
	var picks []string
	if p != nil {
		for _, f := range p.Fields {
			if f.Key == "" || f.Key == "level" || !f.FoundryItemSingle {
				continue
			}
			if classKey == "" && len(f.FoundryItemFields) == 0 && slices.Contains(f.FoundryItemType, "class") {
				classKey = f.Key
				continue
			}
			if f.FoundryCollection == "" || f.Key == "heroic_resource_name" || len(f.FoundryItemType) != 1 {
				continue
			}
			if t := f.FoundryItemType[0]; t != "" && t != "class" && t != "subclass" {
				picks = append(picks, f.Key)
			}
		}
	}
	if classKey == "" {
		classKey = "class"
	}
	return append([]string{classKey}, picks...)
}

// CompanionFollowRules is the manifest's validated companion_follows_hero
// rules; entries that do not parse are left out.
func (m *SystemManifest) CompanionFollowRules() []CompanionFollowRule {
	if m == nil {
		return nil
	}
	return ParseCompanionFollowRules(m.CompanionFollowsHero)
}
