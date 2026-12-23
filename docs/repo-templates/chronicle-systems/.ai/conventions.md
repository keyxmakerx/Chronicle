# Writing the JSON

## Files

2-space indent, no trailing commas, UTF-8, LF line endings, a final newline.

## Names

| Thing | Form | Example |
|---|---|---|
| System `id` | lowercase, no spaces | `drawsteel` |
| Category slug and its data file | lowercase, plural | `spells`, `data/spells.json` |
| Item `id` | `lowercase-hyphenated` | `acid-splash` |
| Field key | `snake_case` | `casting_time` |
| Preset slug | `<system>-<type>` | `drawsteel-creature` |

- The system `id` is Chronicle's own. The game's Foundry name goes in
  `foundry_system_id` and may differ (`drawsteel` and `draw-steel`).
- Never change a system `id`, a preset slug or an item `id` after a release:
  campaigns and links point at them.

## Versions

The GitHub release tag is the version, so leave `version` out of the manifest.
Use `MAJOR.MINOR.PATCH`: patch for corrections, minor for new content, major when
something people used is renamed or removed.

## Items

- **`summary`**: one plain sentence, about 100 characters. Search results and
  lists show it.
- **`description`**: the full text. Leave it out when the summary says it all.
- **`properties`**: only keys the category declares, or the value is never shown.
  A `number` field holds a number, without quotes. A `list` field holds text with
  commas (`"fire, evocation"`).
- **`tags`**: lowercase words people search for, such as the type or the school.
- **`source`**: on every item, the book or licence it comes from (`"SRD 5.1"`).

## Licences

- Content copied from a published game keeps that publisher's terms. Check them
  before you copy anything.
- `license` in the manifest is one short label (`CC-BY-4.0`, `OGL-1.0a`, `ORC`).
  When the package mixes licences, explain them in `LICENSE`.

## Foundry paths

- `foundry_path` goes on preset fields, never on a category's fields.
- Copy the path from a real actor. A path that does not exist on the actor syncs
  nothing.
- Values the game works out (armour class, speed, a maximum from class and level)
  take `"foundry_writable": false`.
