# System Package Rendering Contract

How a game system package (Draw Steel, D&D 5.5e, ...) draws character, monster
and item pages. A package ships JSON and JavaScript, and may ship pictures for
heroes without one ([system-hero-pictures.md](system-hero-pictures.md)). Chronicle draws the
page around it and holds no game's layout.

- To replace a page's content, bind a widget to a page type with `renderers`.
- To add to an NPC or monster page, declare the widget in `entity_panels`.
- For a building block the owner places in the Customizer, just ship the widget
  ([build/widget.md](build/widget.md)).

Host code: `internal/plugins/entities/show_renderer_registry.go` (the registry
and the mount), `registerManifestRenderers` in `internal/app/routes.go`,
`internal/app/system_panels.go`.

## Declaring renderers in `manifest.json`

```json
{
  "id": "drawsteel",
  "name": "Draw Steel",
  "api_version": "1",
  "status": "available",
  "entity_presets": [
    { "slug": "drawsteel-character", "name": "Hero", "category": "character",
      "fields": [ { "key": "stamina", "label": "Stamina", "type": "number" } ] }
  ],
  "widgets": [
    { "slug": "character-sheet", "name": "Character Sheet",
      "script_file": "widgets/character-sheet.js" }
  ],
  "renderers": [
    { "slug": "drawsteel-character", "widget": "character-sheet" },
    { "preset_category": "character", "widget": "character-sheet" }
  ]
}
```

- A renderer binds by `slug` (a page type your package owns) or by
  `preset_category`, never both. Each must match one of this manifest's own
  `entity_presets`, and `widget` one of its own `widgets`. At most 10. An invalid
  entry refuses the package.
- The slug binding wins over the category binding.
- A `preset_category` binding applies only in campaigns that run your system. A
  `slug` binding is shared by the whole site: if two packages bind the same slug,
  the last one loaded wins, so start your slugs with your system id.
- A `preset_category` binding draws a hero's sheet, so it skips NPC pages: an
  unclaimed page whose type is on the campaign's NPC list keeps its layout. A
  claimed page, or one marked playable, gets the renderer whatever its type.
- A new or updated renderer applies to the next page view. No restart is needed.

### When the page does not use your renderer

A page wearing one of its category's named layouts (a "Hero" layout beside an
"NPC" one) is drawn from that layout. The owner can place your sheet in it with
the **Game system sheet** block. With no renderer for a type, the page shows its
category's layout.

### Player-character sheet

Ship a preset with `"category": "character"` (and a slug ending in
`-character`), its fields, and a renderer. When a campaign with your system turns
on Player Character Claiming, your fields and sheet go onto its existing
**Characters** category. No second category is made. Core never names a system.

## What your widget gets

Chronicle draws one mount, `<div data-widget="character-sheet"
data-entity-id="…" data-campaign-id="…">`, and `boot.js` calls the widget's
`init(el, config)`. Attributes become `config` keys (`data-entity-id` is
`config.entityId`). All are `"true"` or `"false"` except the visibility, the name
and the last two:

| Attribute | Meaning |
|---|---|
| `data-is-gm` | Viewer can see GM-only content |
| `data-is-owner` | Viewer is this page's claimed owner |
| `data-visibility` | The page's visibility mode |
| `data-can-edit-identity` | Viewer may rename the page and set the fields a claimed owner may write (ancestry, kit, pronouns, backstory and the like): Scribe and up, or the claimed owner |
| `data-can-change-image` | Viewer may replace the picture: Scribe and up, or the claimed owner |
| `data-armory-items` | The Items and money panel draws on this page for this viewer, so leave your own item list out |
| `data-foundry-linked` | A Foundry world syncs with this campaign, so the sheet may say a value is set in Foundry |
| `data-sheet-history` | Viewer may use the page's sheet history. Offer quick one-step changes only then, since each lands in that history and the campaign log |
| `data-claimed`, `data-claimed-by-me` | Someone has claimed the page; the viewer is that someone |
| `data-claimed-name` | The claimant's name (`a player` when it can't be resolved), empty when unclaimed |
| `data-fields-data` | Only for a visitor who is not a member: the page as JSON (`id`, `name`, `visibility`, `fields_data`, `image_path`), already filtered. A visitor cannot read the entity API, so draw from this |
| `data-standin-image` | The picture to use when the page has none of its own |

- These flags only say what to offer. The server checks every write again.
- In the Director's "view as player" preview, `data-is-gm`, `data-is-owner` and
  the edit flags are false.
- Chronicle draws the page header above the widget: name, favorite, claim marker,
  Edit name, history and the More menu. Below it Chronicle draws a tabbed panel
  with the page's own pieces (Notes, Items, Files, Posts, Links and more). Do not
  draw those.

Events:

- To change the picture, dispatch the bubbling event `chronicle:change-image`
  with `detail: { entityId }`. The page opens its upload, and does nothing for a
  viewer who may not change it.
- After a rename from the header, the page dispatches `chronicle:page-renamed`
  with `detail: { entityId, name }`.

## Adding a panel to NPC pages (`entity_panels`)

```json
"widgets": [
  { "slug": "drawsteel-negotiation", "name": "Negotiation",
    "script_file": "widgets/negotiation.js" }
],
"entity_panels": [
  { "widget": "drawsteel-negotiation", "applies_to": "npc" }
]
```

- `widget` must match one of this manifest's `widgets`. At most 10 panels.
- `applies_to` is `"npc"` or `"creature"`; anything else is refused.
  - `"npc"`: the page types the owner listed as NPCs on the Characters page. A
    system's creature types are not NPCs until the owner lists them.
  - `"creature"`: preset category `creature`, or a slug of `creature` or
    `*-monster`, listed as NPCs or not.
  - Neither matches a page a player has claimed. A widget aimed at both mounts
    once.
- Panels show where the owner places the **Game system panels** block, and above
  a renderer's page, which has no layout to place it in.
- The mount carries `data-campaign-id`, `data-entity-id`, `data-system-id`,
  `data-is-gm` and `data-is-owner`. Use the flags for what to show, never to
  protect data: anything the script receives, its reader can see.

### Panel state

A panel stores what it needs per page:

- `GET|PUT /campaigns/:id/entities/:eid/system-state/:system/:key`. `PUT` takes
  `{"public": {…}?, "gm": {…}?}`. A missing half keeps what is stored, a present
  half replaces it, and any other key is refused. Each half is a JSON object of
  at most 16 KiB.
- `GET` returns `{systemId, key, public, gm?, isGm, updatedAt}`. Anyone who can
  view the page reads the public half. Only the Director team gets `gm` and may
  write.
- `system` is your manifest `id` and must be on in the campaign to write.
  `system` and `key` match `^[a-z0-9][a-z0-9_-]{0,63}$`.
- A write sends `system_state.updated` (`{systemId, key}`, no content) to the
  Director team only.
- `GET /campaigns/:id/system-state/:system/:key` lists every page holding the
  key, both halves, up to 200. Director team only.
- `GET|PUT /campaigns/:id/campaign-system-state/:system/:key` keeps one document
  for the whole campaign under the same rules, except that every member may read
  the public half and a write sends nothing.

## Theming contract

Use the site's variables so a campaign's theme reaches your widget. Do not
define brand colours of your own.

- Colours: `--color-accent`, `--color-accent-hover` and `--color-accent-light`.
  Each also has an `-rgb` form holding three space-separated numbers, for
  `rgb(var(--color-accent-rgb) / 0.2)`. Font: `--font-campaign`.
- Tailwind classes: `bg-surface`, `bg-surface-alt`, `bg-surface-raised`,
  `bg-page`, `text-fg`, `text-fg-body`, `text-fg-secondary`, `text-fg-muted`,
  `text-fg-faint`, `border-edge`, `border-edge-light`, `bg-accent`,
  `bg-accent-hover`, `text-accent`.

## Sheet styles and motion (`data-sheet`)

Put `data-sheet` on your sheet's root and Chronicle supplies its look and
movement in twelve styles. The package ships markup only: no colours, fonts,
shadows or durations. The root must be a block element that is not transformed.
Nothing outside a `[data-sheet]` root is restyled.

Chronicle sets `data-sheet-style` from the campaign's choice (`modern` when none)
and loads the style's fonts. The styles are `modern`, `parchment`, `ledger`,
`journal`, `vellum`, `night`, `deck`, `pencil`, `starship`, `neon`, `runes` and
`brass`. Read the `--paper-*` tokens (`--paper-ink`, `--paper-edge`,
`--paper-accent`, `--paper-font`, `--ts` for the type scale, ...) and the shared
classes in `static/css/paper.css` (`.paper`, `.paper-stack`, `.paper-kind`,
`.paper-title`, `.paper-pull`, `.paper-slip`, `.paper-pin`).

| Attribute / class | Meaning |
|---|---|
| `data-sheet-folio` | Optional wrapper that slides left when a panel opens beside the sheet. Give it `width: var(--sheet-width, 920px); max-width: 100%; margin-inline: auto`, never a fixed width, so it lines up with the tabbed panel below |
| `data-sheet-wide` on the root | The sheet can use more room: from 1480px of screen, `--sheet-width` is 1160px |
| `data-sheet-names-page` on the root | Set only while the sheet prints the page's name as its own heading; the page header then keeps its name for screen readers only. Left on when the name is not shown, the page shows no name at all |
| `.paper-stack > .paper` | The sheet itself |
| `data-sheet-section="id"` on a `.paper-pull` | A part with paper behind it. Pressing it presses its button |
| `data-sheet-open="panel-id"` | The button in a part that opens a panel |
| `<template data-sheet-panel="panel-id" data-title data-kind>` | The panel's body. `data-size="tall"` makes it a full-height reading panel |
| `<details data-sheet-fold>` with `.fold-body > .fold-in[data-move="fold"]` | A fold that opens to its real height |
| `data-v` / `data-pv` | A number that can change. Call `Chronicle.sheetMotion.land(el, oldText)` after changing it; with no old text it shows a new value arriving |
| `data-move` | The standard move of a moving element: `slide-out`, `grow`, `fold`, or `settle` (add `.paper-settle` to play it once) |

Events on the root: `sheet:panel-ready` (`detail.body` is the panel's body, for
wiring widgets inside it), `sheet:open`, `sheet:close`, and `sheet:close-blocked`
when a panel marked unsaved is asked to close. Mark one with
`Chronicle.sheetMotion.mount(root).setDirty(true)`.

Full, Calm and Off motion are handled for you.

## The sheet's dock (page pieces in the sheet's tab row)

A sheet with its own tab row can take Chronicle's tabs (Trackers, Notes, Items,
Files, Posts, Links, and any a plugin adds) into it, so the page has one row of
tabs. Without a dock they stay in the panel below. Who sees and changes each
piece is the same either way.

Markup, inside the `[data-sheet]` root:

| Markup | Meaning |
|---|---|
| `[data-sheet-dock-tabs]` | An empty element inside your `role="tablist"`, after your tabs. Chronicle moves its tab buttons in, with their ARIA and a count. Style them as your own and keep `[hidden]` ones hidden |
| `[data-sheet-dock-panes]` | An empty element in your pane area. Chronicle moves its panes in, in one `.pt-docked` block. Show it only while one of Chronicle's tabs is open |
| `[data-sheet-dock-piece="key"]` | Optional, in one of your own panes: the piece with that key (`items`) goes here with no tab. The slot has `data-docked` while it is there |
| `data-sheet-dock="open"` on the root | Set while the slots are on screen and the tab row shows |

Events, all bubbling:

- `chronicle:sheet-dock`, from your root when the dock opens.
- `chronicle:sheet-undock`, from your root, synchronously, just before the slots
  go: before every redraw, when the tab row stops showing, and on `destroy`.
  Chronicle takes every node back before the listener returns; without this
  event a redraw deletes them. A root already off the page sends it from the
  mount. After a redraw, open the dock again in the same task.
- `chronicle:sheet-tab` (`detail.tab`), from your root when you open one of your
  own tabs.
- `chronicle:sheet-dock-open`, from Chronicle when the reader picks one of its
  tabs: hide your panes, unselect your tabs and show `[data-sheet-dock-panes]`.

Your tab row handles arrow keys, Home and End across every tab in it, docked
ones included, and calls `click()` on a docked tab before focusing it.

While a live refresh compares the page with the server's copy, Chronicle takes
its pieces back between `chronicle:page-refreshing` and
`chronicle:page-refreshed`.

## Hero creator

The hero creator (Characters > Create hero) needs nothing beyond the sheet. It
asks one question per text field of your character preset that has entries to
pick from: your data file for that field, plus the campaign's own entries. The
field's `label` names the step. `creator_order`, `creator_hides`, `creator` and
`creator_numbers` shape it ([system-plugin-marketplace.md](system-plugin-marketplace.md)).

Each entry opens into a page drawn only from what it carries:

- `summary` and `description` make the overview. `{@category term}` markers become
  terms with a hover card when your rules glossary has them, plain words when not.
- Scalar `properties` show as facts. Keys ending `_display` are skipped, since
  they repeat a structured value.
- Lists of named items (`[{ "name": …, "description": … }]`) and nested objects
  become sections, titled from the key (`signature_traits` is "Signature traits").
- When every item of a list has a numeric `cost` and the entry has a positive
  number under a key ending `_points` (`ancestry_points: 3`), the hero buys items
  up to that budget. A `quick_build` list of names offers a suggested set.

The chosen entry's name is saved in the field. Bought items are saved beside it
as a JSON list of names in `<field>_choices_json`
(`ancestry_choices_json: "[\"Grounded\"]"`). Declare that key as a `string` field
if the sheet should show it.

## Checking the AI's numbers (`Chronicle.sheetChecks`)

When the campaign's AI writes a page with sheet fields, the AI Import review can
set each number beside what your published formulas give. Chronicle does no
arithmetic: your package adds the check, by sheet kind, from any script loaded for
the campaign. An `on_sight` widget names `import-sheet-check` in `loads_with`.

```js
(Chronicle.sheetChecks = Chronicle.sheetChecks || {}).creature = {
  check: function (fields, env) {
    // fields: the sheet as the row would save it, by field key.
    // env.campaignId, env.written: the campaign, and the keys the AI wrote.
    // env.stored: the page's own fields before the change ({} on a new page).
    return Promise.resolve({
      note: 'Level 1 Platoon Harrier',            // optional line above the tiles
      items: [
        { id: 'stamina', label: 'Stamina', ai: '20', formula: '30', matches: false }
      ],
      patch: function (ids) { return { stamina: 30 }; }
    });
  }
};
```

- The kind is `creature` for a creature category or its sub-types, otherwise the
  category's preset `category` (`character`, ...).
- Report only numbers a published formula covers. Return nothing, or no items, to
  leave the row as it is.
- `ai` and `formula` are display text, never read as HTML. An item needs an `id`
  and a `label`, and one that differs needs a `formula`; others are left out. At
  most 200.
- `patch(ids)` gets the ids the Director took and returns the values to save.
  Chronicle replaces keys the AI wrote, and adds a key the AI left out only when
  the preset field is marked `"formula": true`. Any other key is dropped, and the
  result is checked like any other fields.
- A check that throws or rejects shows one line on the row. The import goes on.

An item may also carry:

| Key | Meaning |
|---|---|
| `start: "used"` | The formula's figure is taken from the start and a press puts the old one back. Only for a number nothing was written for, or one that followed the formula before; never for a number the Director or the AI chose |
| `blank: true`, `from: "stored"` | What shows when the figure is not taken: "blank", or the page's stored figure (given in `ai`) |
| `taken`, `kept` | Text for the tile's second line when the figure is taken or not |
| `said` | A plain line for a number no formula covers, with no `formula`. It is not pressable |
