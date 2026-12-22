---
name: dice-making
description: Making or changing a Chronicle dice set or crit effect, including how to check it looks right; use before writing any file under static/js/dice/sets or static/js/dice/crits.
---

# Making dice sets and crit effects

Dice are painted in code, with two exceptions that use pictures: the crits
(`dice/tex/grim/`) and the painted stones (`dice/tex/stone/`). Read `static/js/dice.ai.md`
first: it says how the engine loads, what quality levels exist and what
`Chronicle.dice` offers. This guide covers how to make a new set or crit.

## What a set is and where it lives

- A set is one file, `static/js/dice/sets/<key>.js`. It imports helpers from
  `../engine.js` and calls `registerSet(def)` once.
- Jewelled, Confetti glass and Acrylic are built into `static/js/dice/engine.js`
  (the `THEMES`, `GLASS` and `ACRYLIC` lists). Every other set has its own file.
- A set has colours. Each colour object carries at least `key`, `name`, `note`,
  `burn`, `ink` and `base: { grad: [light, dark], rough }`.
- A crit is `static/js/dice/crits/<key>.js`. It calls `registerCrit`. What
  several crits share is in `crits/kit.js` (`critScene`, `numeral`, `picture`).
- A new key must be added in three places: `SET_KEYS` or `CRIT_KEYS` in
  `engine.js`, `DiceSetKeys` or the crit lists in `internal/plugins/rolls/model.go`
  (`TestDiceKeysMatchEngine` fails if they differ), and the Foundry module's
  `scripts/_dice-engine.mjs` (`DICE_SET_FILES`, `DICE_CRIT_FILES`), then refresh its vendored copy.

## Building a set

1. Copy the closest existing set. `sets/kintsugi.js` is a full example with a
   shader; `sets/bone.js` is a simpler one.
2. Write the colours. Each colour has a base gradient `base.grad`
   (`[light, dark]`), a `rough` value, the number's colour (`ink`) and `burn`.
   `burn` is not a function: it is the colour the landed number glows. Pick one
   that stands out against the face, or the glow washes out to white.
3. Call `registerSet` with `key`, `name`, `note`, `show`, `bev`, `see`, `colours`
   and the hooks below. `show` names the landed-number effect (a `SHOWS` key in
   the engine, such as `molten`, `gather`, `enamel` or `inscribe`). If you omit
   `highlight` and `highlightWhat` they are copied from the show.
4. Write `paint(g, lay, c, seed)`: it draws the face image with the number in
   it. Fill the base gradient, add texture with the seeded `mulberry(seed)`,
   then draw the number with `paintNumeral(g, lay, lay.style, w)` where
   `w = strokeW(lay)`. Call it several times with different widths: a wide dark
   pass for the cut, then the ink, then a thin highlight.
5. Add the optional hooks you need: `surface` (roughness in green, metalness in
   blue), `height` (white is high), `rim(c)`, `physical(c, q)`, `shader(s, c)`,
   `build(T, die, q)` and `cover(c)`. The list is in the comment above
   `registerSet` in `engine.js`.
6. Set `cover(c)` for a light face (use `isLight(c)`), so the show's light does
   not burn the number out.
7. For a cut stone, give the set `cut: { edge, corner }` and `see: 'crystal'`:
   paint the face body with alpha under 0.3 (clear stone) and the number opaque
   (ink), and give each colour a `tint` (the colour seen through the middle) and,
   for a pale ink, an `inkBack` (the ink seen from inside). `sets/gem.js` is the
   example.
   For something alive or painted inside the stone, give a colour `inner` (GLSL),
   and `tex` for a picture it reads. `sets/spellglass.js` and `sets/stones.js` are
   the examples. Check Basic too: it draws `inner` once per pixel. Give the
   landed number a `burn` that contrasts with the magic behind it, and the
   `enamel` show, whose solid number stands clear of a bright flame.
8. To carry a pattern across edges, do not paint it per face. Kintsugi's
   `shader` reads the vertex `position` in the die's own space (`vKtP`), so a
   seam that leaves one face carries on across the edge onto the next. A face
   image marks where a seam may show with its alpha, so a seam never runs over
   the number.

9. To hold a stone in metal (claws, caps, pavé, chain and the rest), give the
   set or a colour `setting: { kind, ...options }`. The kinds live in
   `settings.js` (`registerSetting`). Each one builds over the plain die's
   corners and edges from the kit the engine passes in. `kit.metal(o)` and
   `kit.stone(o)` see the jeweller's tents and carry wear. Never make a
   setting's materials yourself, or it falls back to the flat studio look.
10. A colour can glow in daylight the way a ruby does, with `fluor` (0 to
   about 0.3). Too much turns the stone pink candy.

## Making it look real

Dice that look drawn rather than photographed nearly always have one of these
faults. They are why the early gem settings looked flat.

- **What the metal reflects.** Polished metal shows the room around it, so a
  soft grey room makes gold read as yellow paint. Jewellery is shot in a
  near-black tent with a few softboxes many times brighter than the room, one
  warm and one cool. `jewelEnv` is that tent (metal) plus a white tent with
  black cards (stones). Don't brighten it past about 15 times the room: a long
  rail that lines up with a softbox flashes white across the die for a frame.
- **One even finish.** Real metal is never uniform. `kit.metal` adds soft
  patches of polish at two scales and fine swirls (`wear`). A surface with one
  roughness reads as plastic.
- **Light in the stone.** Stones need a bright, contrasty surround, or their
  facets go dark. A colour's `tint` sets how deep it goes: a dark tint, like the
  old ruby's `#f0506a`, turns murky over a long path.
- **Camera, table and glow.** The throw already has these: perspective, a soft
  shadow on the table and bloom in HD. A lab page or a clip that leaves them out
  (an orthographic camera looking straight down, no shadow, no bloom) will look
  flat even when the materials are right. Judge looks in a real throw or with
  the same camera.

Trimmed from `sets/kintsugi.js` (the number, brushed on under the glaze):

```js
registerSet({
  key: 'kintsugi', show: 'inscribe', bev: 0.09, see: null, colours: KINTSUGI,
  paint: function (g, lay, c, seed) {
    var cv = lay.cv, k = cv / 256, w = strokeW(lay), rnd = mulberry(seed);
    // ...glaze gradient and pools drawn first...
    g.fillStyle = g.strokeStyle = hexA(c.num, 0.4); paintNumeral(g, lay, lay.style, w * 1.5);
    g.fillStyle = g.strokeStyle = c.num; paintNumeral(g, lay, lay.style, w * 1.06);
  },
  shader: kintsugiShader, // the seams, from vertex position
  cover: function (c) { return isLight(c) ? 0.65 : 0; }
});
```

## The quality bar

- [ ] The number reads at tray size. Make a portrait at `px: 24` and at the
      default `px` (96) and read it.
- [ ] The number reads in the Basic quality level. Basic is `detail: 'basic'`
      with the glow, contact shadows and gems off (`qualityPreset('basic')`).
      A `physical` or `shader` hook must still look right when `q.detail` is
      `'basic'` (Kintsugi drops its clearcoat and its crazing there).
- [ ] The landed number is still legible when it burns, on a light face and a
      dark one. Check `burn` against the face, and `cover`.
- [ ] The set looks right on a light page and a dark page. The die is drawn over
      the page, so view portraits and a throw on both.
- [ ] Reduce-motion is respected without extra work from the set. `dice.js`
      (`motion()`) reads `html[data-motion]` and `prefers-reduced-motion`: Calm
      sets the dice down still with the decided face up and no crits; Off, or
      the device setting, draws nothing. Keep any motion inside `show`, `build`
      and `tick`, never in `paint`.
- [ ] A still picture exists for the picker: `Chronicle.dice.portrait` draws it
      from the set's own code, so the picker needs no image file.
- [ ] Every colour of the set draws with no console error.
- [ ] Nothing flashes. Record a turn of the die (`forge.cjs frames`) and run
      `python3 tools/forge/check.py <dir> --fps 24`: `flash_ok` must be true and
      `blown` (the share of burnt-out white) should stay under about 0.01 on
      every frame. A metal setting that catches a softbox head-on fails this.
- [ ] Metal, if any, comes from `kit.metal` and reads as metal in a real throw,
      not as a flat colour (see "Making it look real").

## Registering a crit effect

```js
registerCrit('rot', { name, kind: 'fail', what, fx: fxRot,
  beat: 1.8, peak: 3.0, echo: fxRotEcho, echoWhat });
```

- `kind` is `'succ'` or `'fail'`. It decides which list (`CRIT_KEYS.succ` or
  `CRIT_KEYS.fail`) the crit belongs to and which picker column shows it.
- `name`, `what` and `echoWhat` are the picker's text.
- `fx(st, die, fi, th, o)` plays the grand crit. It returns
  `{ update(dt) }`; `update` returns true while it runs and false when done.
  Start from `critScene(st, die, fi)` in `kit.js`: it clips the die, collects
  the crit's objects and puts the die back with its number lit (`x.end`). A
  skipped crit takes the same way out.
- `beat` is seconds from the start to the big moment. Echoes (other crit dice of
  the same kind) begin there, a tenth of a second apart. Default 1.2.
- `peak` is when the crit is past its height. Echoes of the other kind start
  then. Default `beat + 0.8`.
- `echo(st, die, fi, th, e)` is the subdued twin played on other dice.
- Rot (`crits/rot.js`) uses `beat: 1.8, peak: 3.0`.
- The crits are painted pictures laid on the table (`pictures` and `paint` in
  `kit.js`; the pictures are in `dice/tex/grim/`). The dice canvas is
  see-through over the page, so anything drawn as light must add colour and
  never write the canvas's cover (alpha): light written as solid shows its
  picture's square as a black box. `paint(..., 'add')` already does this.

## Checking a set or a crit

- `node --test test/js/dice.test.mjs`: values, crit rules, numbering and landing.
- `node --test test/js/dice_browser.test.mjs`: needs Chromium; loading, throws,
  every set playing, and the portrait test.
- `node --test test/js/dice_crits_succ_browser.test.mjs` and
  `node --test test/js/dice_crits_fail_browser.test.mjs`: every crit plays
  with no error. They skip locally without Chromium and fail under CI.
- `go test ./internal/plugins/rolls -run TestDiceKeysMatchEngine`: the key lists
  agree.
- `NODE_PATH="$(npm root -g)" node --test test/e2e/dice_customize.spec.mjs`:
  the Dice tab shows a tile for every set.
- Stills: `Chronicle.dice.portrait({ set, colour, value, px })` resolves a PNG
  data URL. The page API takes `set`; the engine's own `portrait` takes `kind`.
  Make one per colour and look at them side by side.
- Motion needs a recording. The repository's recorder steps a page's clock:
  `node tools/forge/forge.cjs frames <page> --clock --n <frames> --fps 30 --out <dir>`
  saves PNGs. `python3 tools/forge/check.py <dir> --fps 30 --sheet sheet.png`
  counts flashes per second (more than 3 is unsafe), burnt-out white and fine
  detail, and writes a contact sheet. These tools are general: they have
  nothing specific to dice, so you supply a page that throws the die.

## Outside references

- https://dev.to/mdenda/procedurally-generating-marble-dice-textures-with-simplex-noise-23pp:
  how to make veined marble from simplex noise; take the idea of bending a
  pattern with noise.
- https://tympanus.net/codrops/2023/01/25/crafting-a-dice-roller-with-three-js-and-cannon-es/:
  the three.js and cannon-es dice roller; take how die geometry, physics and
  reading the landed face fit together.
- https://docs.dddice.com/docs/guides/creating-themes/editor/: dddice's theme
  editor guide; take how a theme splits into body, numbers and finish.
