# How Chronicle uses this package

A game system package is a folder: `manifest.json`, one `data/<category>.json`
per reference category, and optionally JavaScript widgets and a YAML rulebook.
Chronicle reads the files and runs every package through the same loader, so
there is no code to register.

## From release to campaign

1. A site admin adds this repository under **Site admin > Game systems &
   modules**. Chronicle downloads the release's first `.zip` file, or the tag's
   source ZIP when the release has none. A single top-level folder is unwrapped.
2. Files are scanned. Executables, scripts such as `.sh` and `.py`, and symlinks
   refuse the package, unless the site turned **Scan the files** off.
3. The manifest is checked. A bad `id`, an unknown field type or a value past a
   limit refuses it. `status` must be `available` for the system to load.
4. Each `data/*.json` is read. The file name without `.json` is the category. A
   file that is not a list of items is skipped, and widgets can still read it raw.
5. The campaign's Owner picks the system under **Game & features**, and the
   campaign gets its page types.

`/campaigns/<id>/systems/status` then shows item counts and warnings, and
`/admin/systems` (site admin) shows which files were skipped and why.

## Manifest

| Key | Meaning |
|---|---|
| `id`, `name`, `api_version` | Required. `id` matches `^[a-z0-9][a-z0-9_-]*$` and is the address segment: `/campaigns/<id>/systems/<system id>`. Use `"1"` for `api_version` |
| `status` | `available`. Missing means `coming_soon`, which is listed but never loaded |
| `description`, `author`, `license`, `icon` | Shown with the system. `icon` is a Font Awesome class such as `fa-dice-d20` |
| `categories` | Reference sections, up to 40 |
| `entity_presets` | Page types a campaign gets, up to 10 |
| `foundry_system_id` | The game's `game.system.id` in Foundry, such as `dnd5e` or `draw-steel` |

A **category** has `slug`, `name`, `icon` and `fields`. `"director": true` keeps
its pages, search hits, tooltips and data file to the campaign's Directors.

A **field** has `key`, `label` and `type`: `string`, `number`, `boolean`, `list`,
`markdown`, `enum` or `url`. At most 100 per category or preset.

A **preset** has `slug`, `name`, `name_plural`, `icon`, `color`, `category`
(`character`, `creature` or `item`), `foundry_actor_type` and `fields`. The
character preset needs both `"category": "character"` and a slug ending in
`-character`: Foundry sync looks for the slug, the character page for the
category.

Everything else (dice rules, crafting, shops, the hero creator, play controls,
sheets and widgets) is in Chronicle's docs:

- [Build a game system package](https://github.com/keyxmakerx/Chronicle/blob/main/docs/build/game-system.md)
- [Manifest reference](https://github.com/keyxmakerx/Chronicle/blob/main/docs/system-plugin-marketplace.md)
- [Character sheets and page panels](https://github.com/keyxmakerx/Chronicle/blob/main/docs/system-package-rendering.md)
- [The rulebook format](https://github.com/keyxmakerx/Chronicle/blob/main/docs/system-rulebook-book.md)

`schema/manifest.schema.json` helps an editor spot typos, but it refuses some
keys Chronicle accepts. What `/admin/systems` says after install is the answer
that counts.

## Data files

```json
[
  {
    "id": "acid-splash",
    "name": "Acid Splash",
    "summary": "You hurl a bubble of acid at a creature.",
    "description": "Full spell text.",
    "properties": { "level": 0, "school": "Conjuration", "range": "60 feet" },
    "tags": ["cantrip", "acid"],
    "source": "SRD 5.1"
  }
]
```

- Each item needs an `id`, or a `slug` used in its place, unique in its file. An
  item with neither, or a repeat, is skipped.
- A manifest field with key `level` shows `properties.level`. The value must be
  text, a number or true/false: an object or a list prints as raw code.
- Chronicle fills in `category` and `system_id`. Leave them out.

## Foundry sync

The Foundry module holds no game's field names. It asks Chronicle for this
package's fields and builds the sync from them:

- `foundry_system_id` on the manifest matches the Foundry world's game.
- `foundry_actor_type` on a preset names the actor type (`character` if missing).
- `foundry_path` on a preset field is the dotted path on the actor, such as
  `system.abilities.str.value`. A field with no mapping stays in Chronicle.
- `"foundry_writable": false` marks a value Foundry works out, such as armour
  class. Chronicle reads it and never writes it. Missing means Chronicle may write.
- `foundry_pull_fields` on a preset lists the only fields Foundry may send back.
  Missing means every mapped field goes both ways.

Mark a secret field `"gm_only": true`. Foundry shows an actor's data to every
player who can open it, so such a field is never mapped to Foundry.
