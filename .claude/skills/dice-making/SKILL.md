---
name: dice-making
description: Making or changing a Chronicle dice set or crit effect, including how to check it looks right; use before writing any file under static/js/dice/sets or static/js/dice/crits.
---

# Making dice sets and crit effects

Read `static/js/dice.ai.md` first: how the engine loads, the quality levels and what
`Chronicle.dice` offers. Dice are painted in code. Pictures are used by the painted crits
(`dice/tex/grim/`), the 3D crits (`dice/tex/fx3d/`), the crit stills on the Dice tab
(`dice/tex/stills/`) and the painted stones (`dice/tex/stone/`).

## Where things live

- A set is one file, `static/js/dice/sets/<key>.js`. It imports helpers from `../engine.js` and
  calls `registerSet(def)` once. Jewelled, Confetti glass and Acrylic are built into `engine.js`.
- A crit is one file, `static/js/dice/crits/<key>.js`. It calls `registerCrit`. What crits share is
  in `crits/kit.js` (`critScene`, `numeral`, `pictures`, `paint`). The 3D crits build on
  `crits/stage3d.js` and `crits/fx3d.js`, and their key files only import the file that registers
  them (`twenties.js`, `ones.js`, `feybloom.js`).
- Every crit has a still, `static/js/dice/tex/stills/<key>.webp`: a 192 px square of the crit at
  its height, cut from a recording of it on the board. The Dice tab's shelf shows it.
- **A new key goes in three places:**
  1. `SET_KEYS` or `CRIT_KEYS` in `engine.js`.
  2. `DiceSetKeys` or the crit lists in `internal/plugins/rolls/model.go`.
     `TestDiceKeysMatchEngine` fails if they differ.
  3. The Foundry module's `scripts/_dice-engine.mjs` (`DICE_SET_FILES`, `DICE_CRIT_FILES`, and the
     picture lists), then refresh its copied files. Skip this and the set can't be thrown in
     Foundry.

## Building a set

1. Copy the closest set. `sets/bone.js` is simple; `sets/kintsugi.js` is a full example with a
   shader.
2. Write the colours. Each has `key`, `name`, `note`, `ink` (the number's colour), `burn` and
   `base: { grad: [light, dark], rough }`. `burn` is the colour the landed number glows. Pick one
   that stands out against the face, or the glow washes out to white.
3. Call `registerSet` with `key`, `name`, `note`, `show`, `bev`, `see`, `colours` and the hooks
   below. `show` is how the landed number lights up: `molten`, `gather`, `enamel`, `inscribe`,
   `kindle` or `overgrow`.
4. Write `paint(g, lay, c, seed)`, which draws the face with the number in it. Fill the gradient,
   add texture with `mulberry(seed)`, then draw the number with `paintNumeral(g, lay, lay.style, w)`
   where `w` starts from `strokeW(lay)`. Call it a few times: a wide dark pass for the cut, then the
   ink, then a thin highlight.
5. Add the hooks you need. The full list is in the comment above `registerSet` in `engine.js`:
   `surface` (roughness in green, metalness in blue), `height` (white is high), `rim(c)`,
   `physical(c, q)`, `shader(s, c)`, `build(T, die, q)` and `cover(c)`.
6. Give a light face a `cover(c)` (use `isLight(c)`), so the show's light doesn't burn the number
   out.
7. Never paint a pattern that crosses edges face by face. Kintsugi's shader reads the vertex
   position in the die's own space, so a seam carries on across an edge. The face image's alpha
   marks where a seam may show, so none runs over the number.

Trimmed from `sets/kintsugi.js`, the number brushed on under the glaze:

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

### Stones

- **Cut stone** (`sets/gem.js`): `cut: { edge, corner }` and `see: 'crystal'`. Paint the face with
  alpha under 0.3 (clear stone) and the number opaque. Give each colour a `tint` (seen through the
  middle) and, for a pale ink, an `inkBack` (the ink seen from inside).
- **Something inside** (`sets/spellglass.js`, `sets/stones.js`): give a colour `inner` (GLSL), and
  `tex` for a picture it reads. Check Basic too, which draws `inner` once per pixel. Use a `burn`
  that contrasts with the magic behind it, and the `enamel` show, whose solid number stands clear of
  a bright flame.
- **Held in metal**: `setting: { kind, ...options }` on the set or a colour. The kinds are in
  `dice/settings.js`. Take materials from the kit it passes in (`kit.metal(o)`, `kit.stone(o)`);
  one you make yourself falls back to the flat studio look.
- **Daylight glow**, like a ruby's: `fluor`, from 0 to about 0.3. More turns the stone pink candy.

## Making it look real

Dice that look drawn instead of photographed nearly always have one of these faults.

- **What the metal reflects.** Polished metal shows the room, so a soft grey room makes gold read as
  yellow paint. Jewellery is shot in a near-black tent with a few softboxes far brighter than the
  room, one warm and one cool. `jewelEnv` is that tent, plus a white one with black cards for stones.
  Don't take it past about 15 times the room: a long rail that lines up with a softbox flashes white
  for a frame.
- **One even finish.** Real metal is never uniform, and a single roughness reads as plastic.
  `kit.metal` adds soft patches of polish and fine swirls.
- **Light in the stone.** Stones need a bright, contrasty surround or their facets go dark. A dark
  `tint` turns murky over a long path.
- **Camera, table and glow.** A real throw has perspective, a soft shadow and, in HD, bloom. A test
  page without them looks flat even when the materials are right. Judge looks in a real throw.

## Making a crit

```js
registerCrit('rot', { name, kind: 'fail', what, fx: fxRot,
  beat: 1.8, peak: 3.0, echo: fxRotEcho, echoWhat });
```

- `kind` is `'succ'` or `'fail'`. `name`, `what` and `echoWhat` are the picker's text.
- `fx(st, die, fi, th, o)` plays the grand crit and returns `{ update(dt) }`, which returns true
  while it runs. Start from `critScene(st, die, fi)`: it clips the die, collects the crit's objects
  and puts the die back with its number lit (`x.end`). A skipped crit takes the same way out.
- `beat` is seconds to the big moment (default 1.2). Echoes on other dice of the same kind begin
  there, a tenth of a second apart. `peak` is when the crit is past its height (default
  `beat + 0.8`). Echoes of the other kind start then.
- `echo(st, die, fi, th, e)` is the smaller twin played on the other dice.
- Crits are painted pictures laid on the table. The canvas is see-through over the page, so light
  must add colour and never write alpha, or the picture's square shows as a black box.
  `paint(..., 'add')` does this.

## The quality bar

- [ ] The number reads at tray size: make a portrait at `px: 24` and at the default 96.
- [ ] It reads in Basic, which has no glow, contact shadows or gems. A `physical` or `shader` hook
      must still look right when `q.detail` is `'basic'`.
- [ ] The landed number is legible while it burns, on a light face and a dark one.
- [ ] It looks right on a light page and a dark page, in portraits and in a throw.
- [ ] All motion is inside `show`, `build` and `tick`, never in `paint`, so Calm and motion off work
      without extra code.
- [ ] Every colour draws with no console error, and `portrait` gives a picture for the picker.
- [ ] Nothing flashes: `flash_ok` is true and `blown` stays under about 0.01 (see below).
- [ ] Metal comes from `kit.metal` and reads as metal in a real throw.

## Checking it

- `node --test test/js/dice.test.mjs`: values, crit rules, numbering and landing.
- `node --test test/js/dice_browser.test.mjs` (Chromium): throws, every set, portraits.
- `node --test test/js/dice_crits_succ_browser.test.mjs` and `dice_crits_fail_browser.test.mjs`:
  every crit. These skip locally without Chromium and fail under CI.
- `go test ./internal/plugins/rolls -run TestDiceKeysMatchEngine`: the key lists agree.
- `NODE_PATH="$(npm root -g)" node --test test/e2e/dice_customize.spec.mjs`: the Dice tab shows a
  tile for every set.
- **Stills:** `Chronicle.dice.portrait({ set, colour, value, px })` gives a PNG data URL. The
  engine's own `portrait` takes `kind` in place of `set`. Make one per colour and compare them.
- **Motion:** record a page that throws the die, then check it:
  `node tools/forge/forge.cjs frames <page> --clock --n <frames> --fps 30 --out <dir>`, then
  `python3 tools/forge/check.py <dir> --fps 30 --sheet sheet.png`. It counts flashes per second (more
  than 3 is unsafe) and burnt-out white, and writes a contact sheet.

## Outside references

- https://dev.to/mdenda/procedurally-generating-marble-dice-textures-with-simplex-noise-23pp:
  veined marble by bending a pattern with noise.
- https://tympanus.net/codrops/2023/01/25/crafting-a-dice-roller-with-three-js-and-cannon-es/:
  how die geometry, physics and reading the landed face fit together.
- https://docs.dddice.com/docs/guides/creating-themes/editor/: how a theme splits into body, numbers
  and finish.
