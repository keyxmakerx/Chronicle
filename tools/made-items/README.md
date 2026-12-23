# Made-item pictures

The pictures `static/js/widgets/made_items.js` shows for made items and shop goods, in the "Dark
painted" style, and the tools that make them.

`./build.sh` rebuilds them all into `static/img/made/`; `./build.sh sword candle` rebuilds some.
It needs node, Playwright's Chromium, and python3 with numpy and Pillow. The whole set takes about
an hour.

## How a picture is made

1. `src/` builds each item as a solid in three.js: `kit.js` has the shape helpers, `mats.js` the
   materials (each driven by one colour), `stage.js` the picture room, `items/` the items.
   `items/demo.js` has their names and own colours.
2. `render.js` renders jobs in headless Chromium; `jobs.js` writes the jobs. Each item is rendered
   twice: in greys (`greys.js` picks one grey per colour role, as light as the item's own colour),
   and as a mask that shows how strongly each surface takes a recipe's colour (`maskItem`).
3. `pack.py` runs both through the paint pass (`paintm.py`, the same brush strokes for each) and
   writes a four-tile atlas: the grey picture, then the body, trim and detail masks. The browser
   multiplies the greys by a recipe's colours.

## Rules

- `internal/madeitems` and `made_items.js` list the same items in the same order with the same
  colours (`TestKeysMatchTheScript`). After adding an item, `node gen.mjs` writes both tables from
  `items/demo.js` to `gen-js.txt` and `gen-go.txt`, to copy in.
- An item whose row in `made_items.js` ends in 1 moves: 64 frames that must loop.
- A part that keeps its own colour whatever the recipe (the orb's wooden base, the crossbow's prod)
  is built with a fixed colour, never one that depends on the recipe matching a value.

## Pictures for the effects engine

`node jobs.js lit out/jl.json <items>`, then `node render.js out/jl.json`, renders an item once in
its own colours and once as the way each surface faces (`normalItem`), both with no table under it.
`tools/forge/lit_atlas.py` packs them. `build.sh` doesn't run this, and nothing in the app loads
these pictures.
