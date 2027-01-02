# System packages: manifest reference and install flow

A game system lives in its own GitHub repository and reaches Chronicle as a
package. Core holds no game's rules, field names or numbers: it reads them all
from the package's `manifest.json` and data files. No Go code is needed for any
system.

To build your first package, start with
[build/game-system.md](build/game-system.md). This file is the reference for the
manifest keys, then for how a package is submitted, installed and turned on.

Related: [system-package-rendering.md](system-package-rendering.md) (sheets and
panels), [system-rulebook-book.md](system-rulebook-book.md) (the `book/`
folder), [system-card-borders.md](system-card-borders.md) (hero creator cards).

## Rules and footguns

- A bad part is handled in one of two ways. A bad `play`, `creator`,
  `foundry_entry_*`, `designs` or `companion_follows_hero` part is dropped and
  the system still loads. Anything else that fails validation refuses the whole
  manifest.
- Dropped `play`, `foundry_entry_*` and `designs` parts are listed on
  `/campaigns/:id/systems/status`; dropped `creator` parts only in the server
  log.
- Unknown keys are ignored, so a package can carry a key an older Chronicle does
  not know. A known key with a value an older Chronicle refuses still fails there.
- Manifest text is stored as written and escaped wherever it is shown. Do not
  escape it yourself.
- `/campaigns/:id/systems/:mod/data/<file>.json` serves any data file to anyone
  who may view the campaign. Mark Director content with `director` or
  `director_data`.

## Manifest keys

`ValidateManifest` in `internal/systems/manifest.go` is the authority. The JSON
Schema in `docs/repo-templates/chronicle-systems/schema/` lags behind it and
refuses some keys below.

| Key | Meaning |
|---|---|
| `id` (required) | Unique id: `^[a-z0-9][a-z0-9_-]*$`. Every slug below follows the same pattern |
| `name` (required) | Display name |
| `api_version` (required) | `"1"` |
| `status` | `available` or `coming_soon`. Missing means `coming_soon`, which is listed but never loaded |
| `version` | Leave it out: installing sets it from the release tag. Missing loads as `0.0.0` |
| `description`, `author`, `license`, `icon` | Shown in pickers; `icon` is a Font Awesome class |
| `foundry_system_id` | Foundry's `game.system.id`, so the module can find this system |
| `foundry_item_prefer` | Which of several same-named Foundry items sync takes when the game ships two editions side by side: `{"system.source.rules": "2024"}` |
| `categories` | Up to 40 kinds of reference content (see "Categories and data files") |
| `director_data` | Data files with no category, such as `"role-templates.json"`, that only Directors may read raw |
| `entity_presets` | Up to 10 page types with fields (see "Entity presets") |
| `relation_presets` | Up to 20. Read, but no relation types are made from them, so leave the key out |
| `widgets`, `text_renderers` | Up to 10 and 5 scripts (see "Widgets") |
| `renderers`, `entity_panels` | Up to 10 each: which widget draws a page type, or adds a panel to NPC or monster pages (`system-package-rendering.md`) |
| `terms` | `{"gm": "Director"}`: the game's word for the game master, up to 24 letters |
| `dm_screen` | What the DM Screen shows for each hero (`internal/systems/manifest_dm_screen.go`) |
| `rules`, `crafting`, `crits` | The game's rolls (own sections below) |
| `shop_tests`, `goods`, `designs` | Shop dice, what shops stock, shipped designs ([build/game-system.md](build/game-system.md)) |
| `creator_features` | `{file, field, class_field, subclass_field, kinds, abilities_property?}`: the data file listing class features by level, the sheet field they are written to, the sheet fields (and item properties) naming class and subclass, and which `kind` values are written. `abilities_property` names the item property listing, by slug, the abilities a feature gives. An incomplete one is ignored |
| `companion_follows_hero` | Rules that make a tied companion page show its hero's numbers (below) |

`companion_follows_hero` is a list of `{hero_class_field, hero_class_value,
copies: [{hero_field, companion_field, half?}]}`. When the hero's class field
equals the value (any case), the companion is served each `companion_field`
from the hero's `hero_field`; `half` halves it, rounded down. The stored page is
never changed.

### Categories and data files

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

- Each field needs `key`, `label` and `type`: `string`, `number`, `boolean`,
  `list`, `markdown`, `enum` or `url`. At most 100 fields per category.
- The fields decide what the item page and hover card show, in this order.
- `"director": true` keeps the category to Directors: its pages, search hits,
  hover cards and raw data file answer 404 to everyone else.

The category's items are in `data/<slug>.json`:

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

An item needs an `id` or a `slug`; a missing `id` is taken from the `slug`. A
field reads `properties[key]`.

## Entity presets

A preset is a page type a campaign gets with your system. Up to 100 fields.

| Key | Meaning |
|---|---|
| `slug`, `name` (required), `name_plural`, `icon`, `color` | The type itself |
| `category` | What the page is: `character`, `creature` or `item` |
| `foundry_actor_type` | The Foundry actor type (`hero`). Missing means `character` |
| `foundry_item_type` | The Foundry item type an item page becomes when a hero carries it |
| `foundry_pull_fields` | The only fields Foundry may send back. Missing means every mapped field syncs both ways |
| `switch` | `{label, summary?, set_aside?, reuse?}` for a category every campaign already has, such as Items: the preset's fields reach it only when the Owner accepts. `set_aside` fields come off the pages with their values kept for the GM; `reuse` lists shared keys whose old value is set aside when it is not one of the new field's options |
| `creator_order`, `creator_hides`, `creator_numbers` | The hero creator (below) |

The character preset needs `"category": "character"` and a slug ending in
`-character`. Foundry sync and level-ups look for the slug, the character page
and the hero creator for the category.

### Field keys

| Key | Meaning |
|---|---|
| `gm_only` | Only Directors get the value. It is never mapped to Foundry |
| `owner_only` | Only Directors and the page's claimed owner get the value |
| `choices` | Data file the value is picked from, without `.json`. Missing: the plural of the key (`ancestry` reads `ancestries.json`) |
| `options` | The values an `enum` field offers |
| `section` | Groups the field on the page |
| `format` | How the value is written when it is not plain text or a number. AI Import shows it beside the field |
| `min`, `max` | The lowest and highest number AI Import accepts. A value typed by hand is not checked |
| `json_list` | The text holds a JSON list; AI Import flags text that is not one |
| `formula` | The system works this number out. AI Import's review may add it to a page whose AI left it out, with the figure your sheet check proposes (`Chronicle.sheetChecks` in `system-package-rendering.md`). It never adds any other key |
| `play` | Who may change it during play (below) |
| `creator` | How the hero creator asks it (below) |

### Foundry mapping

```json
{ "key": "str", "label": "Strength", "type": "number",
  "foundry_path": "system.abilities.str.value", "foundry_writable": true }
```

| Key | Meaning |
|---|---|
| `foundry_path` | Dotted path on the Foundry actor |
| `foundry_writable` | Whether Chronicle may write it. Missing means yes, except for a list of items, which needs an explicit `true`. Set `false` for values Foundry works out |
| `foundry_choices` | A list in the game system's `CONFIG` whose keys Foundry stores |
| `foundry_format` | How the module converts the value, such as `set`, `integer` or `size`. The module skips a format it does not know |
| `foundry_collection`, `foundry_item_type` | Read the actor's `items` (or `effects`) of these types instead of a path |
| `foundry_item_fields` | Which item paths fill each entry: `{"name": "name", "keywords": "system.keywords"}` |
| `foundry_item_added` | On a list with `foundry_writable: true`: values an item starts with when sync adds it, `{"system.prepared": {"value": 1, "when": "system.level"}}`. `when` names a path that must hold something other than 0, empty text or false. An item already on the hero is never touched |
| `foundry_item_single` | Take the first matching item's name instead of a list (a class, a kit) |
| `foundry_item_join` | With `foundry_item_single`, take every matching item's name, joined with `", "` |

Who sees what in Foundry:

- Foundry shows a document's fields to every player who can open it, so a
  `gm_only` field is sent with `gm_only: true` and no mapping. Its declared path
  goes out as `foundry_clear_path`, which the module empties when it still holds
  the GM-only value.
- An `owner_only` field keeps its mapping and is sent with `owner_only: true`.
- A field the campaign's own category (or a sub-category) marks GM-only or
  owner-only is sent the same way, even when the manifest leaves it open. If the
  categories cannot be read, the endpoint answers an error.

### A campaign's own entry on a Foundry hero

A hero may pick an entry the campaign wrote, which has no Foundry item to copy.
These three maps, on a single-item field (`foundry_collection: "items"` with
`foundry_item_single`), say what the item sync makes carries. Each key is an
entry property, at most 32 per map.

| Key | Value | Effect |
|---|---|---|
| `foundry_entry_fields` | `{"path", "format", "once"?}` | Fills the item's own data. `number` writes a number (`"+2"` reads as 2, other text is left out), `text` writes plain text, `tiers` splits `"+2/+2/+4"` into `path.tier1` to `path.tier3` |
| `foundry_entry_effects` | `{"path", "type", "format"}` | Changes the hero through one Active Effect on the item, so removing the item removes it. `type` is `upgrade` (raise to at least), `add` or `override`. `format` is `number`, or `size`, which writes `"1M"` to `path.value` and `path.letter` and is only an `override` |
| `foundry_entry_items` | `{"type"}` | Makes each named object of a list property its own Foundry item of that type, removed with the entry's item |

- Paths are `system.` plus at most eight parts, each starting with a letter.
- `"once": true` writes the value only when the item is made. Use it for a value
  the game adds to the hero when the item arrives and takes back when it goes
  (Draw Steel's career renown): a rewrite would take back a different amount.
- An item type may not be one that a single-item field syncs (an ancestry, a
  kit), since the second one would be read as the hero's own. The module also
  requires the type to exist in the game system.
- A bad mapping, or one on a GM-only field, is dropped with a warning. The item
  is then made with its description only.

```json
"foundry_entry_fields": { "stamina_bonus": {"path": "system.bonuses.stamina", "format": "number"} },
"foundry_entry_effects": { "speed": {"path": "system.movement.value", "type": "upgrade", "format": "number"} },
"foundry_entry_items": { "signature_traits": {"type": "ancestryTrait"} }
```

### Play Controls (`play`)

A `play` object on a preset field says it can be changed during play, and by
whom. The page's write check and the sheet's controls read it.

```json
{
  "key": "stamina_current", "label": "Stamina", "type": "number",
  "play": { "edit": "owner", "kind": "counter", "min": 0, "max_field": "stamina_max", "step": 1 }
}
```

| Key | Meaning |
|-----|---------|
| `edit` (required) | Who may change it: `owner` (the claimed owner, or Scribe and above), `gm` (Scribe and above), `none` (nobody through play) |
| `kind` (required) | `counter`, `resource`, `conditions`, `choice`, `text` or `names` |
| `min`, `max` | Bounds for `counter` and `resource` |
| `max_field` | Another `number` field of the preset whose value is the upper bound; wins over `max` |
| `step` | Size of one +/- nudge |
| `options` | Allowed values, at most 50 of 1 to 64 characters; required for `conditions` and `choice` |
| `max_length` | Length bound for `text` and `choice` |
| `to_foundry` | Whether a play edit is written to Foundry. Missing follows `foundry_writable` |
| `combat_authority` | `foundry` or `chronicle`: which side wins during combat. Missing leaves it undecided |
| `bell` | `true` rings the Directors' bell when the hero's player changes the value, here or in Foundry. For numbers a table awards, such as Victories |

What the claimed owner may write with `edit: owner`:

- `counter` and `resource`: a whole number, or null to clear it, within `min`
  and the bound. A new `max_field` value in the same write counts only when the
  owner may set that field too and it passes its own check.
- `conditions`: a list of its `options`, each once and in any case, or empty to
  clear it. Any other value is refused whole.
- `names`: a JSON list as text, up to 200 different names of up to 100 characters.
  An entry the hero already holds (an object Foundry sent) may stay as it is, but
  the owner can write no object of their own.
- Other kinds keep their own checks.

A `play` block is dropped, leaving an ordinary field, when:

- `edit`, `kind` or `combat_authority` is unknown, or `options` breaks its rules;
- `max_field` names the field itself, a missing field or one that is not a number;
- `min` is above `max`, or `step` or `max_length` is negative;
- the field is `gm_only` with `edit: owner`, which would let a player write
  blind over a secret.

A page type does not record its system. When two installed systems declare the
same category and field key with different `play` blocks, neither is copied onto
existing types.

### Hero Creator Steps (`creator_order`, `creator`)

The hero creator, the builder sentence on the Characters page, practice heroes
and the try-out ask one step per text field of the character preset that has a
list of entries, up to 12. By default they come in field order and every step is
optional. `creator_order` on the preset names the steps asked first; the rest
follow, and unknown keys are ignored. `creator_hides` names entry properties the
creator never prints, for values only its sums read (a die's average, a score's
key); they still reach the browser, so nothing secret belongs there.

On a field, `creator` may carry:

| Key | Meaning |
|---|---|
| `needed` | The rules expect this pick: no "Optional", no Skip, and the review lists it under "Still to choose". A hero without it is still accepted; only a Director's hero-choice rule refuses |
| `from` `{step, property, at_property}` | The entries are the items in `property` of the entry chosen at `step`: names, or objects with a `name`. The step waits for its parent, is cleared when the parent changes, and is not asked when the parent lists none. `at_property` names a number on the parent entry, the level its own pick is made at (a Cleric's domain at 1, a Fighter's archetype at 3): it takes the place of `at` for that entry, so the creator asks at 1 and the level-up asks for the rest |
| `count_from` `[{step, property, note}]` | How many of this step the chosen entry allows, read from a number. A later list item with a number overrides an earlier one. `note` names a text property shown in the step. `0` means not asked, and the server refuses a new hero that sends a pick; `1` or more makes it needed |
| `at` | The level the pick is made at. Above 1 the creator leaves the step out, and the level-up to that level asks for it, bringing the class features and numbers a subclass gives. A hero who reaches a later level without one is asked then |
| `multi` | The step takes as many picks as `count_from` gives, stored joined with `", "`. The server refuses too many, a name twice, or an Ask first entry beside others. Pair it with `foundry_item_join` |
| `levels` `{max, stats, lists}` | Entries may carry a level table under `levels`, for levels 1 to `max` |
| `grants` `{property, field, fields}` | Entries say which skills, languages, perks and abilities they give |

`levels`:

- `stats` names the number fields a level may raise, in the order offered.
  Missing offers every number field but `level`. A name that is not a number
  field is dropped, and a table that raises any other stat is refused.
- `lists` names the data file for each kind of word a level asks for:
  `{"skill": "skills", "perk": "perks"}`. A picked skill is saved as the file's
  id, a picked perk under the file's name with its description. A word the file
  lacks is allowed and saved as typed. Without `lists`, skills come from `skills`
  and perks are saved by name only.

`grants`:

- `property` holds a list of `{label, kind, short, gives: [{name, value}]}` for
  what is given outright, or `{label, kind, short, count, options: [{name, value,
  group, description, ability}]}` for a choice. `kind` is `skill` (the default),
  `language`, `perk` or `ability`. A choice may carry `noun`, its own words for one
  and for several (`["cantrip", "cantrips"]`), where the kind's word is not the
  game's.
- A skill lands in `field`; each other kind in the field `fields` names for it. A
  kind with no field is neither asked nor stored. `field` must be a string field
  of the preset, or the hint is dropped.
- Each choice is its own step after the pick. An answer must hold exactly `count`
  names from its list or the hero is refused. An unanswered choice stays for the
  sheet. Something the hero already holds cannot be chosen again.
- On create, the server adds each `value` to its field, a text field holding a
  JSON list. An entry still waiting on a Director gives nothing yet.

`from` or `count_from` is dropped, and the field kept, when it names a step that
is not another string field of the preset, when a property is not a plain
identifier, or when `from` steps depend on each other in a loop.

### Hero Starting Numbers (`creator_numbers`)

On the character preset, `creator_numbers` fills a new hero's numbers from the
picked entries. Only the preset's own `number` fields are written, and never over
a field a pick already wrote. Without it every number is left for the sheet.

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

- **`characteristics`** adds a step after the picks. The entry picked at `step`
  fixes the fields its `fixed_property` names (key or label, any case) at
  `fixed_value`. Its `arrays_property` lists arrays as text (`"2, 1, 0, −1"`) for
  the rest; only arrays as long as the rest are offered. Practice heroes and the
  try-out are not asked.
- The server takes every characteristic or none, and refuses a changed fixed value
  or numbers that are not one of the arrays.
- An entry with one array has it placed at once, in the order of `fields`, so a
  package can put each class's numbers where they suit it. The player can still
  move them.
- `raises` `{step, property, spreads, fixed_property, max}` lets the entry picked at another step
  raise placed numbers: its `property` names the fields (a list, or text with
  commas), `spreads` the ways to do it (`["2, 1", "1, 1, 1"]`), and `max` the most
  a number may be. The server refuses any other raise. The creator places the way
  that lifts the modifiers most and says so in one line; Change offers the rest.
  `fixed_property` names the property with the numbers an entry always raises, each
  with its amount (`"Constitution 2, Wisdom 1"`). They are added without a question
  and never offered; an entry may give both kinds, and the choice is then among the
  others.
- **`modifier`** `{base, per}` says how a score reads as a modifier: `(score - base)
  / per`, rounded down. The creator then shows it under each score.
- **`sums`** sets each of `fields` to the total of `parts`: a `property` of the pick
  at `step`, the modifier of the score in `modifier_of`, or a fixed `value`. A
  property with no pick or no number adds nothing, and a sum that reads properties
  but finds none sets nothing. Neither does one whose `modifier_of` score is not
  placed. `half` halves the total, rounded down. An Ask first pick adds nothing.
  With `modifier: true` a part's `property` names a score field (a class whose
  heroes add Wisdom to Armor Class); its modifier is added, never taken off, and a
  pick without the property adds nothing. `keep: true` moves the fields with the
  sum at a level-up while the sheet still holds exactly what the sum gave, so a
  number somebody set stays.
- **`figures`** are the numbers shown on the hero while the player picks: a `label`
  and either the `field` a sum sets, or a `step` and `property` shown as written.
  Without it the creator shows Stamina, Speed, Size, Stability and Recoveries,
  each only when some entry carries it.
- **`levels`** says what each level up to `max` adds, for a level-up and for a
  hero made above level 1:
  - `parts` add a number property of a pick at the levels in `at`, or at every
    level from `from`. Several picks at one step count once, at the highest. In
    place of `step` and `property` a part may name `modifier_of`, the modifier of a
    score, or `by`, a fixed number.
  - `feature_kinds` are the kinds of `creator_features` items every hero of the
    class has. Another kind counts only when the hero's own list names it.
  - `traits` are the lists a hero buys from, read for the ones they bought.
  - `follow` fields move by the same amount as another, or sit at half of it. With
    `modifier` they move by what its modifier moved, and with `per_level` that once
    for each level the hero has. They follow the scores a player raises too.
  - A hero synced to a Foundry actor is left alone, since Foundry works its
    numbers out. A stat the sheet holds no number for is never started.

A feature (in its `properties`) or a bought trait may carry `increases`: a list
of `{fields, by, to, max, choose, from, at}`. It raises each of `fields` by `by`
(to at most `max`) or to `to`, at the levels in `at`, at every level from `from`,
or else at the feature's own level. With `choose` the player picks that many.

A feature may also carry `asks`, the choices a level-up puts to the player at the
feature's own level: a list of `{kind, count?, from?, groups?, pool?}`.

- `kind` is `skill`, `language`, `perk`, `ability` or `feature`. The words and
  abilities come from the files the class step's `creator.levels.lists` names;
  features come from this same file.
- `from` lists what is on offer by slug. An ability choice without it offers what
  the feature's `abilities_property` lists. `groups` keeps only entries whose own
  `group` is one of those.
- Items with the same `pool` at one level are one choice between them, such as a
  hero's two domains.
- What the hero already has is not offered. Level 1 is the hero creator's, so asks
  there are not read. A hero synced to Foundry is not asked, and a class table that
  asks its own choices at the level takes the place of these.

## Rules (`rules`)

The one home of a game's core roll. State it here and no widget or Chronicle
feature needs its own copy.

```json
"rules": {
  "roll": {
    "dice": "2d10",
    "tiers": [{"tier": 1, "max": 11}, {"tier": 2, "min": 12, "max": 16}, {"tier": 3, "min": 17}],
    "crit": {"natural_min": 19, "tier": 3},
    "edge": 2, "bane": -2, "double_shifts_tier": true
  },
  "characteristics": [{"key": "might", "label": "Might"}, {"key": "agility", "label": "Agility"}]
}
```

| Key | Meaning |
|-----|---------|
| `roll.dice` | One to four d4, d6, d8, d10, d12 or d20, written like `2d10` |
| `roll.tiers` | 2 to 6 bands of the total, numbered from 1, lowest first. The lowest has no `min`, the highest no `max`, and each `min` is the `max` below plus 1 |
| `roll.crit` | `natural_min`: the dice's own total at or above which the roll is a critical hit. Optional `tier`: the band it always lands on |
| `roll.edge`, `roll.bane` | What one edge (0 to 10) and one bane (0 to -10) add |
| `roll.double_shifts_tier` | Two edges or two banes add nothing but move the outcome one band |
| `characteristics` | Up to 12 sheet fields a roll may add, each a `key` and a `label` |
| `pair` | A roll of two dice that mean different things (below) |

`pair` is for a game where the higher of two dice decides something besides the
total:

```json
"pair": {
  "dice": "2d12", "when": "fate",
  "first": {"key": "light", "label": "Light die", "outcome": "With light"},
  "second": {"key": "shadow", "label": "Shadow die", "outcome": "With shadow"},
  "match": {"outcome": "Balance", "crit": true}
}
```

- A roll is read as a pair only when its `critTags` carry `when`. The same dice in
  an ordinary roll, such as damage, are left alone.
- The first two dice are the pair, in the order `first`, `second`, whatever their
  sizes. Each carries its `key` as `role` in the log, and the higher one's
  `outcome` (up to 60 characters) is the roll's result.
- `match` is what equal dice give; with `crit` both are a critical success. The
  pair's verdict replaces what `crits` says about those two dice.
- At the Table a pair roll may take later dice away (`2d12-1d6+2`). No other
  formula may.

What a `crafting` block leaves out is taken from here. Its two tier breaks come
only from a roll with exactly three bands. A widget reads the block from
`GET /campaigns/:id/systems/:mod/rules-block`, which answers `{}` when there is
none.

## Crafting (`crafting`)

How the game rolls a crafting project. Recipes, benches and steps are each
campaign's own.

```json
"crafting": {
  "dice": "2d10",
  "characteristics": [{"key": "might", "label": "Might"}, {"key": "reason", "label": "Reason"}],
  "edge": 2,
  "bane": -2,
  "tiers": [11, 16],
  "labels": {"goal": "Project goal", "prerequisite": "Item prerequisite", "source": "Project source"},
  "goals": [{"echelon": 1, "for": "consumable", "goal": 45}, {"echelon": 1, "goal": 90}],
  "tests": {"skill": 2, "critical": [19, 20], "difficulties": [
    {"key": "easy", "label": "Easy", "outcomes": ["success_cost", "success", "success_reward"]}
  ]}
}
```

| Key | Meaning |
|-----|---------|
| `dice` | The project roll. Default `2d10` |
| `characteristics` | Up to 12 sheet fields a recipe may add. With none the Director writes one in |
| `edge`, `bane` | What clean and botched work add, -10 to 10. A block that leaves both out takes them from `rules`, else 0 |
| `tiers` | The highest totals of the first and second outcome of a tiered test, rising. Default `[11, 16]` |
| `labels` | The game's words for a project's `goal`, the item needed first (`prerequisite`) and where the knowledge comes from (`source`), each up to 40 plain characters |
| `goals` | Up to 64 published project goals: `echelon` 1 to 4, `goal` 1 to 999 and optional `for` (what is made). The recipe generator uses the entry for what it makes, then the one with no `for`; with none it leaves goals to the Director |
| `tests` | How a test to study or work something out is judged: `skill` (0 to 10) is what a skill that applies adds, `critical` (up to 6) the dice totals that always succeed with a reward, and `difficulties` (up to 6) what each of the three tiers comes to, lowest first: `fail_cost`, `fail`, `success_cost`, `success` or `success_reward`. Without it the lowest tier fails and the others succeed |

A system with neither `crafting` nor `rules` rolls 2d10 with +2 and -2. The
Table's power roll line shows only for a system that names characteristics and
rolls 2d10.

## Crits (`crits`)

Which dice results are a critical success or failure. The server applies the
rules to every roll it records, so the Table, the log and Foundry's rolls agree.

```json
"crits": [
  {"dice": "2d10", "judge": "total", "succ": [19, 20], "when": "main-action"}
]
```

| Key | Meaning |
|-----|---------|
| `dice` | `d20` (every such die) or, with a count of one to four, `2d10` |
| `judge` | `each` (default): every die by its own face. `total`: a group of exactly that many dice is judged by its sum, so the count must be written |
| `succ`, `fail` | The faces or sums that count, at most 20 each and at least one in all |
| `when` | A crit tag (lowercase letters, digits and dashes, at most 32). The rule covers only a roll sent with this tag in `critTags`, which holds at most four. Without it the rule covers every roll |

- At most 8 rules. The first rule that covers a die decides it; a die no rule
  covers is never a crit.
- A roll made at the Table groups dice by the terms of its formula. A roll from
  another app has no terms, so consecutive dice of one size are one group.
- With no `crits` block, a natural 20 on a d20 is a success and a natural 1 a
  failure. `"crits": []` means the game has no crits.

## Widgets

[build/widget.md](build/widget.md) shows how to write one.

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

- `script_file` ends in `.js` and may not contain `..`. `file` is an older name
  for the same key.
- `tile_sizes` lists the sizes the widget fits in a tile section, its default
  first. Without it the widget cannot be a tile.
- `host_mounted: true` marks a widget Chronicle mounts itself, which the
  Customizer never offers.
- `on_sight`, `needs` and `loads_with` say when the script loads (see
  [build/game-system.md](build/game-system.md)).
- `makes: "creature"` names the widget that makes and edits monsters by itself,
  which Foundry's "Build a monster" window shows (see
  [build/game-system.md](build/game-system.md)).
- A `text_renderers` entry has `slug`, `name` and `file`, and loads before the
  widgets. `entry_point` names the global it sets, for readers only.

## How a package is submitted and installed

1. An Admin adds a repository at `/admin/packages`, or a user submits one at
   `/systems/submit`. A submission always waits for an Admin to approve it.
2. Chronicle reads the repository's GitHub releases. The version is the release
   tag without a leading `v`. Package rules may allow other git hosts, but only a
   GitHub repository can be installed.
3. Installing downloads the release's ZIP, unpacks it under
   `<MEDIA_PATH>/packages/systems/<slug>/<version>/` and checks it.
4. The installed folder replaces the loaded system at once, and every page
   renderer is rebuilt. No restart is needed.
5. The system appears in every campaign's **Game & features**
   (`/campaigns/:id/extensions`). It does nothing in a campaign until the Owner
   turns it on, and its routes answer only where it is on.

What an install refuses, set under Site admin > Package rules:

- A ZIP entry that would unpack outside its folder (always).
- With **Scan the files** on, the default: executables, shell and similar
  scripts, symlinks, and any file over the size limit.
- A repository address the policy does not allow: GitHub only, known git hosts,
  or any HTTPS address. An address that resolves to a private or loopback IP is
  refused under every policy.

One campaign can also hold its own system, sent as a ZIP by its Owner to
`POST /campaigns/:id/systems/upload`, unless Package rules say **Not allowed**. It
is data only: no `.js`, no widgets, no text renderers. No page opens the upload
form, so publish a release instead.

A package's status is `pending`, `approved`, `rejected`, `deprecated` or
`archived`. Server side of all this: `internal/plugins/packages/.ai.md`.

## Foundry sync

The Foundry module holds no game's field names. It asks Chronicle for them:

1. The module compares each system's `foundry_system_id` with Foundry's own and
   takes the one that matches and is on in the campaign.
2. It reads the field list from `character-fields`, `creature-fields` and
   `item-fields`, under `/api/v1/campaigns/:id/systems/:systemId/`.
3. It copies each mapped field, honouring `foundry_writable` and the GM-only
   rules above.

For hero sync a package needs `foundry_system_id`, a character preset with the
right `foundry_actor_type`, and `foundry_path` (or a collection) on each field.
The same API serves `rules-glossary` and `data/:file`; a Director-only file
answers 404 unless the key's user is the Owner or a Co-DM.

## Code-running extensions

A package cannot run code on the server. A WASM extension can: see
[build/wasm-plugin.md](build/wasm-plugin.md) and `.ai/plugin-development.md`.
