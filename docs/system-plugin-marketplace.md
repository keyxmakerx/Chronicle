# System Plugin Marketplace - Architecture & Specification

## 1. Summary

Game systems are developed, submitted, reviewed, installed and activated per
campaign independently of Chronicle core. Core provides a generic runtime
(system loader, tooltip renderer, entity presets, Foundry sync); all
system-specific behavior lives in the package, driven by its manifest. No
custom Go code is needed for any system.

Packages are GitHub repositories with tagged releases. Admins install them via
the package manager, campaign owners enable them as addons, and the Foundry
module detects the active system and syncs characters from the manifest's field
annotations.

## 2. System Package Format

A system package is a directory (or ZIP archive) containing:

```
<system-id>/
  manifest.json          # Required: system metadata, categories, entity presets
  data/
    <category-slug>.json # One file per category (array of ReferenceItem objects)
  widgets/
    <widget-slug>.js     # Optional: custom JS widgets
```

### manifest.json Schema

See `docs/repo-templates/chronicle-systems/schema/manifest.schema.json` for the full JSON Schema.

**Required fields:**
| Field | Type | Description |
|-------|------|-------------|
| `id` | string | Unique identifier (lowercase, no spaces) |
| `name` | string | Display name |
| `api_version` | string | Must be "1" |

**Optional fields:**
| Field | Type | Description |
|-------|------|-------------|
| `version` | string | Leave it out: the package manager sets it from the GitHub release tag on install (a manifest without one loads as "0.0.0") |
| `description` | string | Short summary |
| `author` | string | Creator name |
| `license` | string | Content license (OGL-1.0a, CC-BY-4.0, ORC, etc.) |
| `icon` | string | Font Awesome icon class |
| `status` | string | "available" or "coming_soon" |
| `foundry_system_id` | string | Foundry VTT game.system.id for auto-detection |
| `tooltip_template` | string | Custom Go text/template for tooltips |
| `categories` | array | Reference content types with field schemas |
| `entity_presets` | array | Entity type templates |
| `relation_presets` | array | Relation type templates |
| `widgets` | array | JS widgets the package ships (`slug`, `name`, `script_file`) |
| `text_renderers` | array | JS text renderers the package ships |
| `renderers` | array | Binds one of this manifest's widgets to one of its entity presets (see `docs/system-package-rendering.md`) |
| `dm_screen` | object | Which character fields the DM Screen shows for each hero |
| `companion_follows_hero` | array | Rules that make a tied companion page's served numbers follow its hero's: `{hero_class_field, hero_class_value, copies: [{hero_field, companion_field, half?}]}`. A companion whose hero's class field equals the value (case-insensitive) is served each `companion_field` from the hero's `hero_field` (`half` serves it halved, rounded down). Only served values change; the stored page is untouched. Bad entries are ignored, not rejected |
| `entity_panels` | array | Extra panels one of this manifest's widgets adds to NPC pages |
| `director_data` | array | Data file names with no category (for example `"role-templates.json"`) that the raw data route keeps to the campaign's Directors |

### Category Fields

Category fields control tooltip rendering and reference page display:

```json
{
  "slug": "spells",
  "name": "Spells",
  "icon": "fa-wand-sparkles",
  "fields": [
    { "key": "level", "label": "Level", "type": "number" },
    { "key": "school", "label": "School", "type": "string" }
  ]
}
```

Valid field types: `string`, `number`, `boolean`, `list`, `markdown`, `enum`, `url`.

A category with `"director": true` is Director-only: its reference pages, search hits, tooltips and raw `data/<slug>.json` answer 404 below Director. Use it for content the system's book keeps in a Director-only chapter.

### Entity Preset Fields with Foundry Annotations

Character presets can include `foundry_path` for automatic VTT sync:

```json
{
  "slug": "dnd5e-character",
  "foundry_actor_type": "character",
  "fields": [
    {
      "key": "str",
      "label": "Strength",
      "type": "number",
      "foundry_path": "system.abilities.str.value",
      "foundry_writable": true
    }
  ]
}
```

- `foundry_path`: Dot-notation path in Foundry Actor system data
- `foundry_writable`: Whether Chronicle can write this field back (default: true)
- A `gm_only` field is never mapped to Foundry, whatever its `foundry_path` says: Foundry shows a document's fields to every player who can open it. The `character-fields`, `creature-fields` and `item-fields` endpoints send it with `gm_only: true` and no mapping; its declared path goes out as `foundry_clear_path`, which the module empties when it still holds the GM-only value. An `owner_only` field keeps its mapping and is sent with `owner_only: true`. A field the campaign's own category (or a sub-category) marks GM-only or owner-only is sent the same way, even when the manifest leaves it open; if the categories can't be read, the endpoint answers an error rather than the manifest's marks alone
- `foundry_entry_fields` (optional, a single-item field: `foundry_collection: "items"` with `foundry_item_single`): when a hero picks a campaign's own entry, which has no Foundry item to copy, which of the entry's properties fill which fields of the item sync makes for it. Each key is an entry property and each value is `{"path": "system.…", "format": "number" | "text" | "tiers"}`. `number` writes a number (text such as `"+2"` is read as one; anything else is left out), `text` writes plain text, and `tiers` splits `"+2/+2/+4"` (or one number for all three) into `path.tier1`, `path.tier2` and `path.tier3`. The path must be under the item's `system` data, at most eight parts after `system`, each starting with a letter; `constructor` and `prototype` are refused. A bad mapping, or one on a field that is not a single item or is GM-only, is dropped at load with a warning on the system's diagnostics; the item is then made with its description only. A mapping may add `"once": true` to write its value only when the item is made, never when the entry changes later: for a value the game system counts into the hero when the item arrives and takes back when it goes (Draw Steel adds a career's renown and wealth to the hero on create and subtracts them on delete), since a rewrite would take back a different amount than it gave. Example: `"stamina_bonus": {"path": "system.bonuses.stamina", "format": "number"}`
- `foundry_entry_effects` (optional, on the same kind of field): which of a campaign's own entry's properties change the hero who has its item. The module puts them on one Active Effect carried by the item sync makes, so taking the item off takes the changes with it, and rebuilds that effect when the entry changes. Each key is an entry property and each value is `{"path": "system.…", "type": "override" | "add" | "upgrade", "format": "number" | "size"}`. The path is under the hero's `system` data, with the same rules as `foundry_entry_fields`. `type` is the Active Effect change: `upgrade` raises the value to at least the entry's, `add` adds to it, `override` replaces it. `number` reads a number as `foundry_entry_fields` does; `size` reads a size such as `"1M"` or `"2"`, writing the number to `path.value` and a size-1 letter to `path.letter`, and is only an `override`. A bad mapping is dropped at load with a warning, as above. Example: `"speed": {"path": "system.movement.value", "type": "upgrade", "format": "number"}`
- `foundry_entry_items` (optional, on the same kind of field): which list properties of a campaign's own entry become Foundry items of their own beside its item. Each key is a list property and each value is `{"type": "<Foundry item type>"}`; each named object in the list (`{"name", "description"}`) becomes one item of that type with its description, rebuilt when it changes and removed when the entry's item is swapped away or the object leaves the list. The type is a plain identifier (letters and digits, starting with a letter, at most 32), and the module also requires it to be one the game system defines. It may not be a type any single-item field syncs (an ancestry, a kit), since a second one would be read as the hero's own. A bad mapping is dropped at load with a warning, as above. Example: `"signature_traits": {"type": "ancestryTrait"}`
- `format` (optional, any preset field): how the value is written when it is not plain text or a number, such as the shape of one entry in a JSON list. AI Import's brief shows it beside the field
- `min` / `max` (optional, number preset fields): the lowest and highest value AI Import accepts. Absent means no bound; a number must always be finite. A hand-typed sheet value is not checked
- `json_list` (optional, text preset fields): the field holds a JSON list; AI Import flags text that does not parse as one
- `formula` (optional, number preset fields): the system works this number out from other fields. AI Import's review may add it to a page whose AI left it out, with the figure the system's sheet check proposes (see `Chronicle.sheetChecks` in `system-package-rendering.md`). No other key the AI left out is ever added

### Play Controls (`play`)

An entity preset field may carry a `play` object declaring it can be changed during play, so core never needs a system's field names. It applies to preset fields only (category fields are reference data) and is copied onto the entity type's stored field definition, like `gm_only`.

```json
{
  "key": "stamina_current",
  "label": "Stamina",
  "type": "number",
  "play": { "edit": "owner", "kind": "counter", "min": 0, "max_field": "stamina_max", "step": 1 }
}
```

| Key | Meaning |
|-----|---------|
| `edit` (required) | Who may change it: `owner` (the claimed owner, or Scribe and above), `gm` (Scribe and above), `none` (nobody through play) |
| `kind` (required) | `counter`, `resource`, `conditions`, `choice` or `text` |
| `min`, `max` | Bounds for `counter` and `resource` |
| `max_field` | Key of another `number` field in the same preset whose value is the upper bound; wins over `max` |
| `step` | Size of one +/- nudge |
| `options` | Allowed values, at most 50, each 1 to 64 characters; required and non-empty for `conditions` and `choice` |
| `max_length` | Length bound for `text` and `choice` |
| `to_foundry` | Whether a play edit is written to Foundry; absent means follow the field's `foundry_writable` |
| `combat_authority` | `foundry` or `chronicle`: which side wins during combat; absent leaves it undecided |
| `bell` | `true` rings the campaign Directors' bell when the hero's player changes the value ("Victories: 2 → 3"), from the sheet or from Foundry; for numbers a table awards, not ones that move every turn |

The claimed owner may write a `counter` or `resource` field with `edit: owner` through the page's fields route: a whole number (or null to clear it) within `min`, and `max_field`'s current value or `max`. The same write's `max_field` value counts only when the owner may set that field too and it passes its own check, so a write the door holds back in part can't lift the bound; anything else is refused with the field's name. A `conditions` field with `edit: owner` takes a JSON list (as text, as the sheet stores it, or as a list) of its `options`, each once and in any case, or empty or null to clear it; any other value is refused whole. Other kinds keep their own checks (identity text, builder picks).

A `play` block is dropped at load, leaving an ordinary field, when: `edit`, `kind` or `combat_authority` is unknown; `max_field` names a missing field, the field itself or a non-number field; `options` is empty for `conditions`/`choice`, has over 50 entries, or holds an empty or over-64-character value; `min` > `max`; `step` or `max_length` is negative; or the field is `gm_only` with `edit: owner`. The rest of the system still loads. Each drop is logged and listed in the system's validation warnings (diagnostics page, install preview).

Entity types do not record their source system, so when two installed systems declare the same category and field key with different `play` blocks, neither is copied onto existing types.

`play` is only a declaration; the play-edit guard and sheet controls read it.

### Hero Creator Steps (`creator_order`, `creator`)

The hero creator, the builder sentence on the Characters page, practice heroes and the try-out ask one step per text field of the character preset that has a list of entries. By default they come in field order and every step is optional. A system shapes them with manifest declarations; core holds none of a system's field names. A system that declares nothing behaves as before.

On the preset, `creator_order` names the step keys asked first, in order; any other step follows in field order, and unknown keys are ignored.

On a preset field, `creator` may carry:

| Key | Meaning |
|---|---|
| `needed` | The rules expect this pick. The step does not read "Optional", has no Skip, and the review lists it under "Still to choose". A hero without it is still accepted; only a Director's hero-choice rule refuses. |
| `from` `{step, property}` | The step's entries are the items in `property` of the entry chosen at `step`: names, or objects with a `name` (plus optional `summary`, `description`, and other keys that become the entry's properties). The step offers nothing until the parent is chosen, is cleared when the parent changes, and is not asked when the chosen parent lists none. |
| `count_from` `[{step, property, note}]` | How many of this step the chosen entry allows, read from a number in `property`. A later list item whose chosen entry defines the number overrides an earlier one. `note` names a text property on the same entry, shown in the step. `0` means the step is not asked (the creator says so with the note, the builder leaves the blank out, and the server refuses a new hero that sends a pick there); `1` or more makes it needed. Only one pick is stored unless `multi` is set. No chosen entry defining the number leaves the step as it was. |
| `multi` `true` | The step takes as many picks as `count_from` gives (one when nothing gives a number): a pick toggles, the creator and builder keep the step open until it is full, and the field stores the names joined with `", "` ("Life, War"). The server refuses more than the count, a name twice, or an Ask first entry beside others. Pair it with the field's `foundry_item_join` so a Foundry push carries every matching item. |
| `levels` `{max, stats, lists}` | The step's entries may carry a level table (the entry detail `levels`), with levels 1 to `max`. `stats` names the number fields a level may raise, in the order the level editor offers them; leave it out to offer every number field but `level`. A name that is not one of the preset's number fields is dropped. Saving a table whose increase names any other stat is refused, because levelling up would skip it. `lists` names, per kind of word a level asks the hero to choose (`skill`, `language`, `perk`), the data file that holds the system's own, by base name (`{"skill": "skills", "perk": "perks"}`): the level editor then names any typed word the file lacks, and a picked skill is saved as the file's id and a picked perk under the file's name with its description. A word the file lacks is still allowed and is saved as typed. Without `lists`, skills are read from a file called `skills` and perks are saved by name only. |
| `grants` `{property, field, fields}` | The step's entries say what they give, in `property`: a list of `{label, kind, short, gives: [{name, value}]}` for what is given outright, or `{label, kind, short, count, options: [{name, value, group, description, ability}]}` for a choice. `kind` is `skill` (the default), `language`, `perk` or `ability`. A skill lands in `field`; each other kind lands in the field `fields` names for it (`{"language": "languages_json", "ability": "abilities_json"}`), and a kind with no field there is neither asked nor stored. Each choice is asked as a step of its own right after the pick, named "Choose a <short> <kind>" (`short` falls back to `label`); an option's `group` shows on its card's top line and an `ability` object shows as the ability's parts. What is given outright shows in "Your hero so far". Something the hero already holds from another pick can't be chosen again. These steps read as needed: the review names any left open and says the hero can be made now and finished later. On create, the server adds every `value` given and chosen to its field, a string field holding a JSON list, once each by name (an ability as `{"name": value}`). An answer must hold exactly `count` names from its own list, or the hero is refused; a choice left unanswered stays for the sheet. An entry waiting on a Director gives nothing yet. A hint whose `field` is not one of the preset's string fields is dropped. |

A part is dropped at load, with a log line and the field kept, when `from` or `count_from` names a step that is not another string field of the same preset, a property or note is not a plain identifier, or `from` steps depend on each other in a loop.

### Hero Starting Numbers (`creator_numbers`)

On the character preset, `creator_numbers` lets the hero creator fill in a new hero's numbers from the entries picked at its steps. Core keeps none of a system's field or property names; a system that declares nothing leaves every number for the sheet. Only the preset's own `number` fields are written; any other key is dropped when the plan is built. A number never overwrites a field a pick already wrote.

```json
"creator_numbers": {
  "characteristics": {
    "label": "Characteristics", "step": "class",
    "fields": ["might", "agility", "reason", "intuition", "presence"],
    "fixed_property": "primary_characteristics", "fixed_value": 2,
    "arrays_property": "characteristic_arrays"
  },
  "sums": [
    {"fields": ["stamina_max", "stamina_current"], "parts": [{"step": "class", "property": "starting_stamina"}, {"step": "kit", "property": "stamina_bonus"}]},
    {"fields": ["winded"], "parts": [{"step": "class", "property": "starting_stamina"}, {"step": "kit", "property": "stamina_bonus"}], "half": true}
  ],
  "levels": {
    "max": 10,
    "parts": [
      {"field": "stamina_max", "step": "class", "property": "stamina_per_level", "from": 2},
      {"field": "stamina_max", "step": "kit", "property": "stamina_bonus", "at": [4, 7, 10]}
    ],
    "feature_kinds": ["feature", "characteristic increase"],
    "traits": [{"step": "ancestry", "property": "purchased_traits"}],
    "follow": [{"field": "stamina_current", "of": "stamina_max"}, {"field": "winded", "of": "stamina_max", "half": true}]
  }
}
```

| Key | Meaning |
|---|---|
| `characteristics` | Adds a creator step after the pick steps. The entry picked at `step` fixes the fields its `fixed_property` names (by field key or label, any case) at `fixed_value`, and its `arrays_property` lists arrays as text (`"2, 1, 0, −1"`; a minus sign, en dash or hyphen for negatives) for the rest. Only arrays as long as the rest are offered. The player chooses an array, which is placed in field order, swaps any two numbers, or deals one at random. The server takes every characteristic or none, and refuses a fixed one off its value or numbers that are not one of the entry's arrays. Practice heroes and the try-out are not asked. |
| `sums` | Sets each of `fields` to the total of `parts`, each a number property of the entry picked at a step (a JSON number or numeric text). A part with no pick, or no number, adds nothing; a sum with no part found sets nothing. `half` sets half the total, rounded down. An Ask first pick isn't the hero's yet, so it adds nothing. |
| `levels` | What a hero's numbers gain at each level up to `max`, for a level-up in Chronicle and for a hero made above level 1. `parts` add a number property of a pick to `field`, at the levels in `at` or at every level from `from`; several picks at one step count once, at the highest. `feature_kinds` are the kinds of `creator_features` items every hero of the class has; an item of another kind counts only when the hero's own feature list names it. `traits` are the lists a hero buys from, read for the ones they bought. `follow` fields move by the same amount as another, or sit at half of it. A hero synced to a Foundry actor is left alone, since Foundry works its numbers out, and a stat the sheet holds no number for is never started. |

A feature item (in its `properties`) or a bought trait may carry `increases`, a list of `{fields, by, to, max, choose, from, at}`: raise each of `fields` by `by` (to at most `max`) or to `to`, at the levels in `at`, at every level from `from`, or else at the feature's own level. With `choose`, the player picks that many of `fields`.

### Rules (`rules`)

An optional top-level block that is the single home of a game's core roll numbers, so no copy of them lives in Chronicle or in a widget. It is generic: Chronicle reads dice, bands, a natural-total crit, edge and bane and a list of characteristics, and knows no game's numbers itself.

```json
"rules": {
  "roll": {
    "dice": "2d10",
    "tiers": [{"tier": 1, "max": 11}, {"tier": 2, "min": 12, "max": 16}, {"tier": 3, "min": 17}],
    "crit": {"natural_min": 19, "tier": 3},
    "edge": 2,
    "bane": -2,
    "double_shifts_tier": true
  },
  "characteristics": [{"key": "might", "label": "Might"}, {"key": "agility", "label": "Agility"}]
}
```

| Key | Meaning |
|-----|---------|
| `roll.dice` | The core roll, written like `2d10` |
| `roll.tiers` | 2 to 6 bands of the total, numbered from 1, lowest first. The lowest has no `min`, the highest no `max`, and each `min` is the one below's `max` plus 1 |
| `roll.crit` | `natural_min`: the dice's own total, before modifiers, at or above which the roll is a critical hit (within the dice's range). Optional `tier`: the band such a total always lands on |
| `roll.edge`, `roll.bane` | What one edge (0 to 10) and one bane (0 to -10) add to the total |
| `roll.double_shifts_tier` | Two edges (or two banes) add nothing but move the outcome one band |
| `characteristics` | Up to 12 sheet fields a roll may add, each a field `key` and the `label` shown |

Where the `crafting` block is silent, Chronicle's crafting, the Table's power roll line and shop tests take their dice, characteristics, edge and bane from here, and their two tier breaks from a three-band `tiers` (the highest total of bands 1 and 2). What a `crafting` block says wins, so a package written before this block keeps its numbers. A widget reads the block, with `{}` for a system that has none, from `GET /campaigns/:id/systems/:mod/rules-block`. A block that breaks these rules fails manifest validation, so the system does not load; a Chronicle older than this block ignores the key.

### Crafting (`crafting`)

An optional top-level block saying how the game rolls and counts a crafting project in the Crafting app. Recipes, benches and steps are each campaign's own and work under any system; this is only the arithmetic and the words.

```json
"crafting": {
  "dice": "2d10",
  "characteristics": [{"key": "might", "label": "Might"}, {"key": "reason", "label": "Reason"}],
  "edge": 2,
  "bane": -2,
  "tiers": [11, 16],
  "labels": {"goal": "Project goal", "prerequisite": "Item prerequisite", "source": "Project source"},
  "goals": [{"echelon": 1, "for": "consumable", "goal": 45}, {"echelon": 1, "goal": 90}]
}
```

| Key | Meaning |
|-----|---------|
| `dice` | The project roll: one to four d4, d6, d8, d10, d12 or d20, like `2d10` |
| `characteristics` | Up to 12 sheet fields a recipe may add to the roll, each a field `key` and the `label` the editor shows. None means the Director writes one in |
| `edge`, `bane` | What clean and botched work add to the roll, -10 to 10 |
| `tiers` | The highest totals of the first and second outcome of a tiered test such as harvesting, rising: `[11, 16]` makes 11 or less the first tier, 12 to 16 the second, 17 or more the third |
| `labels` | The game's words for a project's `goal`, the item it needs first (`prerequisite`) and where the knowledge comes from (`source`), each up to 40 plain characters |
| `goals` | The project goals the game publishes, up to 64, each an `echelon` (1 to 4), a `goal` (1 to 999) and optionally `for`, what is made (`consumable`, `weapon`, `gear`). The recipe generator uses them, the entry for what it makes first, then the one with no `for`; with none it leaves goals to the Director |

Every key is optional; a missing one, or a system with no block, takes the default (2d10, no characteristic, +2 and -2, `[11, 16]`, "Goal", "Item prerequisite", "Project source"). A block that breaks these rules fails manifest validation, so the system does not load.

### Crits (`crits`)

An optional top-level list saying which dice results the game counts as a critical success or failure. Chronicle's server applies it to every roll it records, so the Table's dice (both looks), the log and Foundry's rolls agree; a browser never decides a crit.

```json
"crits": [
  {"dice": "2d10", "judge": "total", "succ": [19, 20], "when": "main-action"}
]
```

| Key | Meaning |
|-----|---------|
| `dice` | The dice the rule covers: `d4`, `d6`, `d8`, `d10`, `d12` or `d20` (every such die), or with a count of one to four, like `2d10` |
| `judge` | `each` (default): every die by its own face. `total`: a group of exactly `dice`'s count is judged by its sum, and every die of the group is a crit of that kind. A `total` rule needs the count written |
| `succ`, `fail` | The faces (for `each`) or sums (for `total`) that count, at most 20 values each, each one the dice can show; a rule lists at least one of them |
| `when` | Optional crit tag (lowercase letters, digits and dashes, starting with a letter, at most 32 characters). The rule only covers a roll whose request carried this tag in `critTags` (at most four tags); on any other roll the rule is skipped, so a later rule or no crit decides. Without `when` the rule covers every roll |

Up to 8 rules; the first rule that covers a die decides it, so a die no rule covers is never a crit. A roll made at the Table groups dice by the terms of its formula (the `2d10` in `2d10+1d20` is one group). A roll another app reports has no terms, so consecutive dice of one size are taken as a group.

With no `crits` block, or no system, a natural 20 on a d20 is a success and a natural 1 a failure. `"crits": []` means the game has no crits at all. Draw Steel's power roll is the example above: a total of 19 or 20 on 2d10, no failure, and only on a roll tagged `main-action`. A block that breaks these rules fails manifest validation, so the system does not load.

Each person can turn crit animations off for themselves in the Table's My dice leaf; the dice stay marked, only the effects stop.

### Data Files

Each category has a `data/<slug>.json` file. Items are keyed by `id` or `slug` (the loader fills `id` from `slug`):

```json
[
  {
    "id": "fireball",
    "name": "Fireball",
    "summary": "20-foot radius sphere of flame.",
    "description": "Full markdown description...",
    "properties": { "level": 3, "school": "Evocation" },
    "tags": ["evocation", "damage", "fire"],
    "source": "SRD 5.1"
  }
]
```

### Validation Rules

`ValidateManifest` in `internal/systems/manifest.go`:

- `id`, `name` and `api_version` are required. `id`, category, preset, widget and text-renderer slugs match `^[a-z0-9][a-z0-9_-]*$`. `status` is `available` or `coming_soon` (default `coming_soon`).
- Limits: 40 categories, 100 fields per category, 10 entity presets, 100 fields per preset, 20 relation presets, 10 widgets, 5 text renderers, 10 renderers, 10 entity panels.
- `script_file` and text-renderer `file` end in `.js` and contain no path traversal. Field types are limited to the list above.
- Warnings, not errors: no categories, no entity presets, no preset slug ending in `-character` (Foundry character sync won't work), no `foundry_system_id`, no field with `foundry_path`.

## 3. Installation & Loading Flow

1. Submit a GitHub repo URL: `PackageService.SubmitPackage()` in `internal/plugins/packages/service.go`.
2. Admin approves or rejects with notes: `ReviewPackage()`.
3. `CheckForUpdates()` polls the GitHub Releases API.
4. `InstallVersion()` downloads the ZIP, extracts it to `media/packages/systems/<slug>/<version>/` and validates the manifest.
5. `systems.LoadAdditionalDir()` (`internal/systems/registry.go`) discovers the manifest and instantiates a `GenericSystem`.
6. `systems.AddonInfos()` returns every discovered system so it registers as an addon.
7. A campaign owner enables the addon.

## 4. Per-Campaign Activation

Systems are exposed to campaigns through the addon system:

1. **Auto-registration**: at startup the addons plugin calls `RegisterSystemAddon()` for each system from `AddonInfos()`, so each has an addon row.
2. **Campaign toggle**: Campaign owners turn a system on or off under **Game & features** (`/campaigns/:id/extensions`).
3. **Middleware gating**: `requireSystemAddon()` middleware checks that the system addon is enabled before serving system routes.
4. **Entity presets**: once enabled, the manifest's entity type templates are available for new entities.

## 5. Character Sheet Rendering

Character sheets use the entity system:

1. System manifest declares `entity_presets` with field definitions
2. When a campaign enables the system, entity types are created from presets
3. Fields render on entity pages via existing widgets (attributes, title, tags, etc.)
4. Custom widgets can be declared in the manifest's `widgets` array for richer rendering

### Custom Widgets

System packages can provide custom JS widgets:

```json
"widgets": [
  {
    "slug": "stat-block",
    "name": "Stat Block",
    "icon": "fa-shield-halved",
    "script_file": "widgets/stat-block.js",
    "tile_sizes": ["2x2", "4x2"]
  }
]
```

`script_file` is the canonical key (`file` is accepted as an alias).
`tile_sizes` lists the `WxH` sizes the widget fits in a tile section, the first
being its default; without it the widget cannot be a tile. `host_mounted: true`
marks a widget Chronicle mounts itself outside entity pages, which the
Customizer never offers as a block. Widgets are served from `/campaigns/:id/systems/:mod/widgets/:slug` and auto-mounted by `boot.js` via `data-widget` attributes.

## 6. Card Popup / Stat Block System

Reference items support hover tooltips and card popups:

### Tooltip Rendering

`GenericTooltipRenderer` (`internal/systems/generic_tooltip.go`) renders tooltip HTML from the manifest's category field definitions.

1. User hovers over an @mention referencing a system item
2. Handler calls `TooltipRenderer().RenderTooltip(item)`
3. GenericTooltipRenderer reads field definitions from the manifest's category
4. Renders: header (name + category badge), property rows, summary, source

### Custom Tooltip Templates

Systems can override the default tooltip with a Go `text/template` string:

```json
"tooltip_template": "<div class=\"tooltip\">{{.Name}} ({{.Properties.level}})</div>"
```

For interactive stat-block popups, mount a custom widget in the entity sidebar or as an overlay card (§5) instead.

## 7. VTT Sync Integration

The Foundry module uses one generic adapter for all systems.

### Detection Flow
1. On module load, `SyncManager._detectSystem()` queries `/systems` API
2. Each system's `foundry_system_id` is compared against `game.system.id`
3. Matched system stored in `detectedSystem` setting

### Field Sync Flow
1. `ActorSync._loadAdapter()` creates a generic adapter via `createGenericAdapter()`
2. The adapter fetches field definitions from the `character-fields` endpoint (§10)
3. Fields with `foundry_path` annotations are auto-mapped
4. `toChronicleFields(actor)` reads actor data at each `foundry_path` into Chronicle field keys.
5. `fromChronicleFields(entity)` writes Chronicle values to the actor at each `foundry_path`, respecting `foundry_writable`.

### Requirements for VTT Sync
- System manifest must include `foundry_system_id`
- Character entity preset must include `foundry_actor_type`
- Character fields must include `foundry_path` annotations
- Fields that are derived in Foundry should set `foundry_writable: false`

## 8. Rules Engine (WASM Extensions)

WASM extensions give a sandboxed environment for computed fields, validation and dice rolling.

### Architecture
- `PluginManager` (`internal/extensions/wasm_manager.go`) manages WASM lifecycles.
- Plugins declare capabilities upfront; the host exposes only matching functions.
- Memory limits and execution timeouts are enforced per plugin.

### Capabilities
Each unlocks a group of host functions:
- `log` — `chronicle_log`
- `entity_read` — `get_entity`, `search_entities`, `list_entity_types`
- `entity_write` — `update_entity_fields`
- `calendar_read` — `get_calendar`, `list_events`
- `calendar_write` — `create_event` (the calendar functions always error until the rebuild lands, #778)
- `tag_read` — `list_tags`
- `tag_write` — `set_entity_tags`, `get_entity_tags`
- `relation_write` — `create_relation`
- `kv_store` — `kv_get`, `kv_set`, `kv_delete` (per-plugin storage)
- `message` — `send_message` (plugin-to-plugin)

### WASM plugin manifest
```json
"contributes": {
  "wasm_plugins": [{
    "slug": "ac-calculator",
    "name": "AC calculator",
    "file": "plugins/ac-calculator.wasm",
    "capabilities": ["entity_read", "log"],
    "memory_limit_mb": 16,
    "timeout_secs": 5
  }]
}
```

## 9. Security Model

### Content Scanning
- ZIP extraction rejects path traversal.
- System packages: with **Scan the files** on (Site admin > Package rules, on by
  default), executables, scripts other than `.js` and symlinks are refused, and
  every file is held to the size limit set there.
- Content extensions: only JSON, CSS, SVG, PNG, WebP, JPEG, TXT, Markdown, JS
  and WASM files are accepted, with per-file and total size limits. SVG and CSS
  are sanitized.

### Manifest Validation
- Required fields, slug format and content limits (see Validation Rules).
- Manifest strings are HTML-sanitized.

### WASM Sandboxing
- Host functions are limited to the declared capabilities.
- Memory limits and execution timeouts.
- No direct filesystem or network access.

### Approval Workflow
- `owner_upload_policy`: auto_approve, require_approval, or disabled
- `repository_policy`: github_only, any_git, or allow_all
- Admin review with approve/reject and notes
- Package lifecycle: `pending`, `approved`, `rejected`, `deprecated`, `archived`

## 10. API Endpoints

### System Reference
| Method | Path | Description |
|--------|------|-------------|
| GET | `/campaigns/:id/systems/status` | Diagnostics for the campaign's enabled system |
| GET | `/campaigns/:id/systems/:mod` | System reference home |
| GET | `/campaigns/:id/systems/:mod/search` | Full-text search |
| GET | `/campaigns/:id/systems/:mod/:cat` | Category listing |
| GET | `/campaigns/:id/systems/:mod/:cat/:item` | Item detail |
| GET | `/campaigns/:id/systems/:mod/:cat/:item/tooltip` | Tooltip HTML |
| GET | `/campaigns/:id/systems/:mod/widgets/:slug` | Widget JS file |
| GET | `/campaigns/:id/systems/:mod/rules-glossary` | Raw rules glossary, for client-side reference renderers |
| GET | `/campaigns/:id/systems/:mod/data/:file` | A bundled `data/<file>.json`, served verbatim for widgets |

### Rulebook book
Every route sits under `/campaigns/:id/systems/:mod`, behind the same campaign
access and system addon checks as the reference routes. Reads are sliced to the
viewer's own book; every editing route checks the editor rule itself (campaign
owner or co-Director). Format: `docs/system-rulebook-book.md`.

| Method | Path | Description |
|--------|------|-------------|
| GET | `/book` | The book, filtered for this viewer |
| GET | `/book/index/:cat`, `/book/find` | Rules-index pages and book search |
| GET | `/book/library`, `/book/library/:cat/:slug` | The rules library: each glossary rule and where the data uses it |
| GET | `/book/edit` | The book editor page (editors only) |
| GET | `/book/source` | The editor's starting state: the campaign's edition with each page's state (editors only) |
| GET | `/book/export` | Download the campaign's edition in the package's own book format (editors only) |
| POST, PUT, DELETE | `/book/chapters[/:chapter]` | Add, change or remove a chapter (editors only) |
| POST, PUT, DELETE | `/book/chapters/:chapter/pages[/:key]` | Add, save or remove a page (editors only) |
| POST | `/book/chapters/:chapter/pages/:key/keep` | Keep the campaign's copy of a page the package changed after it was edited (editors only) |

### System Management (Campaign Owner)
| Method | Path | Description |
|--------|------|-------------|
| GET | `/campaigns/:id/systems/status` | System status |
| POST | `/campaigns/:id/systems/upload` | Upload custom system ZIP |
| POST | `/campaigns/:id/systems/preview` | Preview before install |
| DELETE | `/campaigns/:id/systems/custom` | Remove custom system |

### Character Fields API (Foundry module)
Registered in `internal/plugins/syncapi/routes.go` under `/api/v1/campaigns/:id`, with read permission. Paths below are relative to that.

| Method | Path | Description |
|--------|------|-------------|
| GET | `/systems/:systemId/character-fields` | Character field definitions with foundry_path |
| GET | `/systems/:systemId/item-fields` | Item field definitions |
| GET | `/systems/:systemId/creature-fields` | Creature field definitions, with the fields Foundry may send back |
| GET | `/systems/:systemId/rules-glossary` | The system's rules glossary as shipped, for rule help on Foundry sheets |
| GET | `/systems/:systemId/data/:file` | A system's raw data file for Foundry; Director-only files answer 404 unless the key's user is the owner or a Co-DM |

### Package Management (Admin)
| Method | Path | Description |
|--------|------|-------------|
| GET | `/admin/packages` | List all packages |
| POST | `/admin/packages` | Register new repo |
| DELETE | `/admin/packages/:id` | Remove package |
| PUT | `/admin/packages/:id/version` | Install specific version |
| PUT | `/admin/packages/:id/auto-update` | Set update policy |
| POST | `/admin/packages/:id/check` | Check for updates |
| GET | `/admin/packages/pending` | List pending submissions |
| POST | `/admin/packages/:id/review` | Approve/reject submission |

Other `/admin/packages` routes (versions, pin, retention, usage, per-campaign hold/move, prune, deprecate, archive, settings) are in `internal/plugins/packages/routes.go`.

### Owner Submission
| Method | Path | Description |
|--------|------|-------------|
| GET | `/systems/browse` | Browse available systems |
| POST | `/systems/submit` | Submit repo for review |
| GET | `/systems/my-submissions` | View own submissions |

## 11. System Independence

No system-specific Go code lives in core. D&D 5e and Draw Steel are standalone
repos; the Foundry module uses the generic adapter only, and system detection is
API-driven. Open work: #740.

### Adding a New Game System

No core changes required:

1. Create a GitHub repo with `manifest.json` + `data/*.json`
2. Tag a release (e.g., `v1.0.0`)
3. Submit the repo URL through Chronicle's package submission flow
4. Admin approves, package manager downloads and installs
5. Campaign owners enable the system addon

See `docs/repo-templates/chronicle-systems/.ai/creating-a-system.md` for the step-by-step guide.
