# dynamic_surface.js (`Chronicle.surface`)

The frame for dynamic sheets: motion presets, an overlay stack, boxes that fold, a
shared data provider, and a mount that builds a sheet from a schema. It knows no
game system. `layouts/base.templ` loads it right after `boot.js`.

**The frame builds the boxes; a system only paints what is inside them.**
`character_surface.js` registers plain box bodies, so the `character_surface` page
block works with no system installed. The Draw Steel package registers its own `ds-*`
boxes. The Design Lab's sample is `surface_demo.js`.

## API

| Member | What it does |
|---|---|
| `mount(container, schema)` | Builds a sheet and returns its provider |
| `registerBox(name, fn)` | Supplies a box body: `fn(boxDef, data)` returns HTML or an element. A box built before its renderer registered is painted when it does |
| `overlay.push(content, opts)`, `pop()`, `popAll()` | Stacked dialogs. `opts`: `transition`, `origin`, `fromRect`, `panelClass`, `label`, `dismissable`. Escape and the backdrop close; focus is held inside and given back |
| `launch(fromEl, content, opts)` | An overlay that grows out of `fromEl` |
| `box(el)` | Makes a `[data-box-toggle]` + `[data-box-body]` element fold. Also mounted as `data-widget="surface-box"` |
| `provider(key, fetcher, opts)` | One fetch per `key`, shared by every subscriber: `subscribe`, `push`, `current`, `refresh`, `onError`. `opts.seed` adopts data the page sent and fetches nothing. It goes when the last subscriber leaves |
| `play(name, el, opts)`, `transitions` | Runs a named preset; the preset map |
| `reducedMotion()`, `cssVar(name, fallback)` | Helpers |

Presets: `container-transform`, `scale-fade` (overlays use it unless told otherwise),
`lift`, `slide`, `fade`, `flip`, `deal`, `expand`, `none`. They read the site's
`--dur-*`, `--ease-*` and `--elev-*` tokens. Under Calm, Off or the device's setting
each is a quick fade or nothing. A system names a preset and never writes motion.

## Schema

```jsonc
{
  "provider": { "key": "entity:123", "endpoint": "/…" },   // or "seed" in place of endpoint
  "rows": [ { "columns": [ { "width": 8, "boxes": [
    { "id": "vitals", "title": "Vitals", "block": "ds-vitals",
      "expand": "expanded", "transition": "expand", "pinned": false,
      "lazy": true, "endpoint": "/…",
      "actions": [ { "label": "Roll", "on": "overlay", "endpoint": "/…" } ] }
  ] } ] } ]
}
```

- `data-widget="dynamic-surface"` reads it from `data-surface-schema`. An inline JSON
  `<script data-surface-schema>` works too, but a boosted swap strips it.
- `block` is the registered box body. `lazy` with `endpoint` fetches the body's HTML
  on first opening.
- `actions[].on` is `overlay` (shows `endpoint` or `html`) or `api` (`target` is
  `"POST /url"`, then the provider refreshes).
- A box with an `id` remembers open or folded in `localStorage`.

`internal/plugins/entities/character_surface.go` builds the schema for the page block.
Test: `test/js/dynamic_surface_late_box_browser.test.mjs`.
