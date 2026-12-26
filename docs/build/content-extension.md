# Build a content extension

A content extension (a "content pack") is a zip a site admin installs once and
each campaign owner turns on for their campaign. Turning it on copies its
content into that campaign. It can also carry widgets and WASM plugins.

## Files

```
my-pack/
  manifest.json          # required, at the zip root (one wrapping folder is fine)
  assets/widgets/*.js    # optional; assets/ is public, so nothing secret in it
  data/*.json            # optional entity packs
  dist/*.wasm            # optional, see wasm-plugin.md
```

A browser fetches widget scripts, theme CSS and icons, and Chronicle serves only
the `assets/` folder. So the `file` of a widget, theme or icon is its path
**inside `assets/`**: `"file": "widgets/hello.js"` is `assets/widgets/hello.js` in
the ZIP. The `file` of an entity pack or a WASM plugin is its path from the pack's
root.

Allowed file types: `.json .css .svg .png .webp .jpg .jpeg .txt .md .js .wasm`.
No dotfiles. Limits: 50 MB upload, 1000 files, 20 MB per file, 100 MB unpacked.
CSS may not `@import` or load remote `url()`; SVGs may not contain scripts.

## Minimal manifest

```json
{
  "manifest_version": 1,
  "id": "my-pack",
  "name": "My Pack",
  "version": "1.0.0",
  "description": "Factions and tags for my setting.",
  "contributes": {
    "entity_type_templates": [
      { "slug": "faction", "name": "Faction", "name_plural": "Factions",
        "icon": "fa-flag", "color": "#7c3aed" }
    ],
    "tag_collections": [
      { "slug": "moods", "name": "Moods",
        "tags": [{ "name": "Hostile", "color": "#ef4444" }, { "name": "Friendly" }] }
    ]
  }
}
```

- Required: `manifest_version` (`1`), `id` (`^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$`),
  `name`, `version` (`X.Y.Z`), `description`.
- Optional: `author {name}`, `license`, `homepage`, `repository`, `keywords`,
  `icon`, `requires_addons`, `dependencies`, `conflicts`.
- `requires_addons`, `dependencies` and `conflicts` are shown to the admin and not
  enforced.
- File paths are relative and may not contain `..`. Missing files are not
  caught at install.
- Validation: `internal/extensions/manifest.go` (`ValidateManifest`).

## What each `contributes` key does today

| Key | Effect when a campaign turns the pack on |
|---|---|
| `entity_type_templates` | Creates entity types (name, plural, icon, colour, `category`) with their `fields`: `key`, `label`, `type`, and optional `group` and `options`. A field with no key, or a repeated one, is left out. |
| `entity_packs` | Creates the pages in each pack file. See "Entity packs" below. |
| `tag_collections` | Creates the tags. `parent` is ignored. |
| `widgets` | Loads the scripts on that campaign's pages and adds them to the layout palette. See [widget.md](widget.md). |
| `wasm_plugins` | Loads the plugins. See [wasm-plugin.md](wasm-plugin.md). |
| `marker_icon_packs`, `themes` | Stored and listed by JSON endpoints only; no page uses them yet. |
| `calendar_presets`, `relation_types`, `reference_data` | Accepted and shown in the preview, not applied. |

An apply error is logged and the pack still shows as on. Content is copied
once per campaign: turning the pack off, or uninstalling it, does not delete it,
and turning it on again does not create entity types or pack pages a second time.
After you upload a new version, the Owner turns the pack off and on to get its new
widgets and content.

## Entity packs

```json
"entity_packs": [
  { "slug": "monsters", "name": "Monsters", "entity_type_slug": "monster",
    "file": "data/monsters.json" }
]
```

`entity_type_slug` is the `slug` of one of this pack's `entity_type_templates`,
or else the slug of a category the campaign already has (`character`, say). A
pack whose category can't be found is skipped. The file is a JSON array of
pages, at most 10,000:

```json
[
  { "name": "Goblin", "type_label": "Humanoid",
    "entry": "Small, **mean** and always in a hurry.",
    "fields": { "cr": "1/4" } },
  { "name": "Owlbear", "private": false }
]
```

- `name` is required (up to 200 characters).
- `entry` is the page's text in Markdown; raw HTML is not kept.
- `fields` sets custom field values by key.
- Pages start GM-only, since a pack may hold spoilers; `"private": false` makes
  one visible to players from the start.
- A page that fails (a duplicate is fine, a blank name is not) is skipped and
  logged; the rest of the pack still goes in.

A pack cannot bring its own database tables: the upload refuses `.sql` files
([#2552](https://github.com/keyxmakerx/Chronicle/issues/2552)). A WASM plugin can
keep values in the key-value store.

## Install and test

1. Zip the folder.
2. Admin > Extensions (`/admin/extensions`) > upload the zip, confirm your
   password. Or, on a server you run, copy the folder into `EXTENSIONS_PATH`
   (`/app/data/extensions` in the Docker image, else `./extensions`), named after
   the pack's `id`, and press Rescan.
3. In a campaign, as owner: Campaign settings > Game & features
   (`/campaigns/:id/extensions`) > Content Packs > turn it on.

Working: the new entity types appear in the sidebar and the tags in the tag
picker. Broken: the upload is refused with the failing rule, or the pack turns
on with nothing new (check the server log for the apply error).

Examples: `extensions/harptos-calendar/` (tags; its calendar preset is not
applied) and `extensions/dice-roller/` (a widget).
