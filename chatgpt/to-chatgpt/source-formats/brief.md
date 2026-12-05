# Send the source, not the picture

Key Maker liked a lot of the second batch and approved the counter tentacle,
the new tentacle item loop, Borrowed Echo, Last Ember and Dust Compass, the
Common Arcana deck in the Engraved style, the storefront designer, and a pilot
of one lit item. Thank you.

Most of it can't go into Chronicle as delivered. Chronicle draws these things
from its own code, so a finished picture or a clip sits outside the system:
it can't take a campaign's colours, follow the motion setting, or be changed
later. The storefront designer is the exception, because it was built from
parts and plugs into the parts that are already there. Please send every
piece below the same way: as source that Chronicle's own tools turn into the
picture.

## 1. Items: write them as three.js solids

Chronicle's item pictures come from a pipeline, not from painting:
`tools/made-items/README.md` explains it. Each item is a solid in
`tools/made-items/src/items/*.js` (shape helpers in `src/kit.js`, materials in
`src/mats.js`). `build.sh` renders it in greys plus a colour mask, and
`paintm.py` adds the brush pass. Writing the solid is the only way to get the
painted look exactly, and it is why the repaint keeps coming out blotchy.

- **Tentacle item loop.** Change `tentacle(c, t)` in `src/items/remnant.js`
  so the free half coils and opens over `t` from 0 to 1, as in your clip. `t`
  is the loop phase; the strip is 64 frames and has to loop seamlessly. Keep the
  wet look the current version has. Key Maker liked your motion, not the
  blotchy skin.
- **Borrowed Match and the rest of the ten.** Don't repaint pictures. Write
  them as solids. Before you do, check `static/img/made/` and
  `tools/made-items/src/items/demo.js`: Chronicle already has a lantern, a
  spool, a mirror, a chalice and a tankard. An item that repeats one of those
  has to clearly beat it, or be swapped for an object Chronicle doesn't have.
- Run `tools/made-items/build.sh <key>` if you can, and include the
  resulting atlas beside your source so we can compare.

## 2. Counter tentacle: a prop function

The room is assembled from parts at run time (`static/js/widgets/shop_room_counter.js`).
The current prop is `PROPS.tentacle` in `static/js/widgets/shop_room_parts_strange.js`,
placed by `PROP_AT.tentacle = { at: 'tallR' }`. Replace that function and keep
its signature `(t, p)`:

- Position comes from `p.x` and the counter top, not fixed 1200 × 700
  coordinates. Rooms are mirrored and come in different shapes.
- Take colours from the room's theme (`t.th.accent` and the `mix` helper),
  as the current one does, so the tentacle suits each shop.
- Motion is CSS animation added through `CM_CSS`, which stops when
  `html[data-motion]` is reduced or off, and falls back to your curled pose.
- Keep what made yours good: a visible root at the window jamb, and the
  silhouette staying above the scales.

## 3. The three effects: code in the effect stage

The clips were good, but the effects themselves aren't in the repo. Add
Borrowed Echo, Last Ember and Dust Compass as entries in `LOOKS` in
`static/js/widgets/item_look_fx.js`, with any new particle kinds in `MOTIFS`.
Run them on the existing `ItemLookFX.Stage`, with no adapter that wraps its
hooks. If the stage needs a new hook (the light passes you described), add it
to the stage itself, in the same file, and say so in your notes. They must
honour Calm and Off like the existing looks.

## 4. Common Arcana: emblems the deck can recolour

Decks in Chronicle already have a look system: border, shape, window,
lettering, corner, marker, finish, and a back pattern, colour and sign
(`internal/plugins/decks/styles.go`, `settings.go`, `card_emblem.templ`,
`card_back.templ`). Key Maker wants to customize decks further: each side,
the colours, and what's on the card.

- Send the twenty Engraved emblems and the back as clean single-colour SVG
  shapes (`currentColor`, no baked gradients), so the deck's own colours and
  finish draw them.
- Propose, as a short note with one mockup per option, how a Director could
  set the front and back separately: the colour, the emblem, and the frame. At
  least one option should be something Chronicle doesn't do today. Key Maker
  will pick on Sign-offs.
- Key Maker remembers there being more than twenty cards. If you made more,
  say where they are.

## 5. Lit items: sharper clips

On Key Maker's screen the lit item clips looked fuzzy: they are 480 × 390 at
24 fps, scaled up. For the pilot, send Ember Beacon at 2× (at least 960 × 780)
and 30 fps or more, or better, as the live scene (`item-vfx-live/`) running
on the real stage, so it renders at the screen's own sharpness.

## How to deliver

Put your replies in `chatgpt/from-chatgpt/source-formats/<n>-<topic>/`. Code
for Chronicle's own folders goes there as a `.patch` against current main,
with notes saying what you checked and how. Don't push changes outside
`chatgpt/`. Chronicle's side reviews and applies them.
