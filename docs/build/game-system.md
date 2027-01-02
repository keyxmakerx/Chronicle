# Build a game system package

A game system package is a folder of JSON (plus optional JS and YAML) that
teaches Chronicle one game: reference data with tooltips, entity type presets,
character fields, widgets and a rulebook. No Go code. Chronicle installs it
from a GitHub release and runs it through a generic loader.

## Files

```
my-game/
  manifest.json          # required
  data/<category>.json   # one per category; the filename is the category slug
  widgets/<slug>.js      # optional, see widget.md
  book/book.yaml         # optional rulebook, see ../system-rulebook-book.md
  book/chapters/*.yaml
```

Executables, scripts such as `.sh`, `.py`, `.ps1` and `.bat`, and symlinks are
refused at install while **Scan the files** is on (Site admin > Package rules;
on by default). `.js` is allowed.

## Minimal manifest

```json
{
  "id": "mygame",
  "name": "My Game",
  "api_version": "1",
  "status": "available",
  "categories": [
    {
      "slug": "spells",
      "name": "Spells",
      "fields": [{ "key": "level", "label": "Level", "type": "number" }]
    }
  ]
}
```

- Required: `id`, `name`, `api_version` (use `"1"`).
- Set `"status": "available"`. A missing status means `coming_soon`: Chronicle
  lists the package but never loads it, so no campaign can turn it on.
- `id` and every slug match `^[a-z0-9][a-z0-9_-]*$`. The `id` becomes the
  campaign add-on slug and the URL segment (`/campaigns/:id/systems/mygame`).
- Leave `version` out. Install sets it from the release tag.
- Field `type` is one of `string`, `number`, `boolean`, `list`, `markdown`,
  `enum`, `url`.
- `"director": true` on a category keeps it to the campaign's Directors: its
  pages, search hits, tooltips and raw `data/<slug>.json`. Use it for content
  your book keeps in a Director-only chapter, so players can't read it there.
- Caps: 40 categories, 10 entity presets, 100 fields on each, 20 relation
  presets, 10 widgets.

Validation lives in `internal/systems/manifest.go` (`ValidateManifest`).

## Minimal data file

`data/spells.json` is an array of reference items:

```json
[
  {
    "slug": "fire-bolt",
    "name": "Fire Bolt",
    "summary": "A mote of fire.",
    "description": "You hurl a mote of fire at a creature or object.",
    "properties": { "level": 0 },
    "tags": ["evocation"],
    "source": "custom"
  }
]
```

- An item needs a `slug` (or `id`), unique in its file; an item without one, or
  a repeat, is skipped. Give every item a `name`: it is what people see.
- A manifest field `key` reads `properties[key]` and prints it with Go's
  `%v`. Keep displayed properties scalar: a nested object prints as
  `map[...]`.
- A data file whose category isn't in the manifest is loaded but never shown.
- `docs/repo-templates/chronicle-systems/schema/` has JSON Schemas for both files
  (`manifest.schema.json`, `reference-item.schema.json`), so an editor can spot
  typos. Chronicle's own checks are stricter in places: what `/admin/systems`
  says after install is the answer that counts.
- Working on Chronicle itself: a manifest key the loader learns goes in the
  schema too (`TestManifestSchemaNamesEveryKey`).
- Widgets can read any data file raw at
  `GET /campaigns/:id/systems/<id>/data/<file>.json`.

## Optional manifest sections

| Key | What it does | Read by |
|---|---|---|
| `entity_presets` | Entity types (with fields) a campaign gets when it adopts the system. The character preset needs both `"category": "character"` and a slug ending `-character`: Foundry sync and level-ups find it by the slug, the character page and hero creator by the category. | `internal/systems/manifest.go` |
| `relation_presets` | Relation types with reverse names. Chronicle reads the key but makes no relation types from it, so leave it out | same |
| `widgets`, `text_renderers` | Browser JS; renderers load first | `internal/systems/handler.go` |
| widget `on_sight`, `needs`, `loads_with` | `on_sight: true` loads the widget's script only on pages that show it, instead of on every campaign page. `needs` names the package's other widgets and text renderers it uses (list indirect ones too). `loads_with` names Chronicle widgets it adds to: `import-sheet-check` for `Chronicle.sheetChecks`, `homebrew-drawer` for `Chronicle.homebrewActions`, `encounters` for a budget panel. A text renderer takes `on_sight: true` too, and then loads only with a widget that needs it. Leave them out when anything else on the page uses the script. | `internal/systems/widget_scripts.go` |
| widget `makes` | `"creature"` marks the widget that makes and edits monsters without a page around it. Foundry's "Build a monster" window mounts it with `data-app-frame="true"`, `data-campaign-id` and, for an existing monster, `data-entity-id`. In that frame only the routes of `/build/` answer, the sheet's own state, and the package's scripts and data. `/api/v1/…/entity-types` and `/api/v1/…/entities` calls are sent to them. A save sends only changed stat block fields, the name, and `expected_updated_at`; anything else is refused. Load further scripts with `Chronicle.loadScript(url)`. The widget tells the window what happened with the document events `chronicle:built` (`{kind, entityId, name}`), `chronicle:build-dirty` (`{dirty}`), `chronicle:build-close` and `chronicle:piece` (a part dragged out). It hears `chronicle:build-ask` (`{key, act, …}`; `save` is the one every builder needs) and answers each with `chronicle:build-answer` (`{key, ok, text}`). `data-view="pieces"` asks for the list of parts alone. | `internal/systems/build_handler.go`, `internal/plugins/syncapi/build_handler.go`, `static/js/notes_embed.js` |
| `renderers`, `entity_panels` | Widgets Chronicle mounts itself on entity pages (see [../system-package-rendering.md](../system-package-rendering.md)) | `registerManifestRenderers` in `internal/app/routes.go`, `internal/app/system_panels.go` |
| widget `host_mounted` | `true` for a widget Chronicle mounts itself elsewhere (the encounter builder's budget panel); the Customizer doesn't offer it. A widget the package's book places is left out the same way. | `internal/systems/handler.go` |
| `dm_screen` | Party tracker and conditions on the DM Screen; `fight` says how the Fight tab runs a round (sides that take turns, the two sides' pools, minion squads, villain actions, creatures with two turns); `respite` is one rest for the whole party (numbers refilled, one banked into another, the calendar step); `award` is the number a won fight adds one to | `internal/systems/manifest_dm_screen.go` |
| `fight_practice` | Which of the package's widgets roll privately in a practice fight (`private_rolls`; the widget is mounted with `data-practice` and must not send the roll to the table), the widget that shows a hero in the fight line (`hero_view`), and the sheet fields holding a hero's Stamina (`hero_stamina`, `hero_stamina_now`). Leave it out and practices show no stat blocks and say why there is no Roll. An older Chronicle ignores the key | `internal/systems/manifest.go` |
| `terms.gm` | The game's name for the game master ("Director"), used across the campaign; default "GM" | `internal/systems/manifest.go` |
| `rules`, `crafting`, `crits` | The game's core roll, the crafting project roll and which dice are critical | [../system-plugin-marketplace.md](../system-plugin-marketplace.md) has every key |
| `goods` | The categories a shop's Fill the shelves may stock, and the properties holding each entry's kind, rarity and price (see "Goods" below) | `internal/systems/shop_goods.go` |
| `shop_tests` | The dice a player throws to haggle or look closer at a shop counter (see "Shop tests" below) | `internal/systems/shop_tests.go` |
| `designs` | Saved designs the package ships (see "Shipping designs" below) | `internal/systems/package_designs.go` |
| `foundry_system_id` | Matches Foundry's `game.system.id` for character sync | Foundry module |
| field `choices` | Names the data file a character field picks from, without `.json`. Leave it out when the file is the plural of the field key (`ancestry` reads `ancestries.json`) | `internal/systems/character_choices.go` |

## Goods

`goods` lists the categories a Director's shop may stock with Fill the shelves.
Chronicle never guesses what is for sale: name the category, and the
properties that say each entry's kind, rarity and price.

```json
"goods": [
  {"category": "treasures", "kind_key": "type", "kinds": ["Consumable", "Trinket"],
   "rarity_key": "echelon", "rarity_label": "echelon", "price_key": "price"}
]
```

`kinds` keeps only entries whose `kind_key` property matches. `rarity_key` is
read as an ordinal ("2nd", "3"); an entry without one counts as the commonest.
`price_key` is a number in the campaign's main coin. An entry with no price is
drafted marked "Set a price" and cannot be bought until the Director sets one.

## Shop tests

At a shop's counter a player can **Haggle** over a good or **Look closer** at
it. Chronicle throws the dice on the server; `shop_tests` says which dice, what
the character's sheet adds, and how the total reads. Every part is optional,
and the shop's owner can change the stat, the keeper's stubbornness and the
price changes for their own shop.

```json
"shop_tests": {
  "dice": "1d20",
  "style": "dc",
  "stats": [{ "key": "cha", "label": "Charisma", "score": true },
            { "key": "int", "label": "Intelligence", "score": true }],
  "haggle": "cha",
  "look": "int",
  "tiers": [11, 16],
  "edge": 2,
  "bane": -2,
  "dc": { "easy": 10, "usual": 15, "hard": 20 }
}
```

- `dice` is one to four d4, d6, d8, d10, d12 or d20, written like `2d10`.
  Absent: `1d20`.
- `style` is `"dc"` or `"tiers"`. With `dc`, a total that meets the difficulty
  is the middle outcome and one that beats it by 5 is the best; anything lower
  is the worst. With `tiers`, a total up to `tiers[0]` is the worst, up to
  `tiers[1]` the middle, anything higher the best. Absent: `dc`.
- `stats` lists the character sheet fields a test may add, each with the
  field `key`, a plain-words `label` (up to 40 characters) and `score`. At most
  12 stats. A sheet field with no number adds 0 and the player is told.
- A `score: true` stat is a D&D ability score and adds its modifier,
  `floor((value - 10) / 2)`. Otherwise the field's number is added as it is.
- `haggle` and `look` are the default stat keys for each action and must be
  keys from `stats`. Absent: the stat `presence` (haggle) or `reason` (look)
  if listed, else the first stat, else nothing is added.
- `tiers` (style `tiers`): two rising totals. Absent: `[11, 16]`.
- `edge` and `bane` (style `tiers`): what an easy or a hard keeper adds to the
  total, -10 to 10. Absent: +2 and -2. A usual keeper adds nothing.
- `dc` (style `dc`): the three difficulties an easy, usual or hard keeper sets,
  1 to 40, rising. Absent: 10, 15, 20.

With no `shop_tests` block, Chronicle uses your `crafting` and `rules` blocks
(their dice, `characteristics` as stats, `edge`, `bane` and tiers, in the
`tiers` style). With none of the three, a test is a d20 against a DC that adds
nothing from the sheet. A bad
`shop_tests` block fails the manifest with a message naming `shop_tests`.

## Shipping designs

`designs` lists saved designs (a shop counter room) that every campaign on your system sees under **From <your system>** in the
design library, read only. An Owner picks one to use it, or uses **Save as my
design** to keep their own copy; the copy never follows later releases.

```json
"designs": [
  { "kind": "room-theme", "name": "Ashgate Forge", "note": "Warm oak and iron",
    "maker": "Your Name", "file": "designs/ashgate-forge.json" }
]
```

- `kind` is a design kind the server knows. Use `room-theme`, a shop counter
  room. `name` is up to 60 characters, `note` 140, `maker` 100 (both optional).
- `file` is a `.json` file in the package: a relative path, no `..`, not
  absolute, at most 16 KB, holding the design's data. Keep it outside `data/`,
  which is served raw. Use at most 100 designs.
- The data must pass the kind's own checks. Any entry that fails is skipped and
  named in `/campaigns/:id/systems/status` and Admin > Health & diagnostics;
  the rest of the package still loads.
- Designs are read from a loaded package, not from a campaign's uploaded custom
  system.

Owners can send you designs: in the library, **Suggest for <your system>**
downloads one JSON file:

```json
{ "format": "chronicle-design-suggestion:v1", "system": "yourgame",
  "designs": [ { "kind": "room-theme", "name": "...", "note": "...", "maker": "...", "file": "designs/name.json" } ],
  "data": { "designs/name.json": { } },
  "messageForMaintainer": "optional note, up to 240 characters" }
```

Paste each `designs` entry into your manifest, save each `data` value as the
file named by its key, and release. `maker` is present only if the Owner chose
to be credited.

## Install and test

1. Push the folder to a GitHub repo and publish a **release** (the tag is the
   version, a leading `v` is dropped). Chronicle downloads the release's first
   `.zip` asset, or the tag's source zipball if there is none. A single
   top-level folder in the zip is unwrapped.
2. Admin > Game systems & modules (`/admin/packages`) > Add package, paste
   `https://github.com/you/my-game`, confirm your password. The latest
   non-prerelease installs.
3. In a campaign, as owner: Campaign settings > Game & features
   (`/campaigns/:id/extensions`) > Game system > pick My Game.
4. Check it: `/campaigns/:id/systems/mygame` lists your categories, and
   `/campaigns/:id/systems/status` shows item counts and validation warnings.

Working: your categories and items appear and tooltips open. Broken: the
system is missing from the picker. Open Admin > Health & diagnostics
(`/admin/systems`); its load events name the skipped manifest or item and why.

Faster loop on a dev checkout: put the folder at `internal/systems/mygame/` and
restart; the server scans that folder at startup. Do not commit it. A folder
copied under `MEDIA_PATH` by hand is not picked up, because only packages in
the catalog are loaded from there.

## Further reading

- [../system-package-rendering.md](../system-package-rendering.md): character sheets, page panels, sheet styles and the hero creator.
- [../system-rulebook-book.md](../system-rulebook-book.md): the `book/` format.
- [../system-card-borders.md](../system-card-borders.md): `card_border` and `card_colour`, the hero creator's card borders.
- [../system-plugin-marketplace.md](../system-plugin-marketplace.md): every manifest key, the hero creator's blocks, and the submission and review flow.
