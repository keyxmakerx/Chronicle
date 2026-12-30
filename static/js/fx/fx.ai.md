# The effects engine (`static/js/fx/`)

One engine for effects that glow, burn, fall or strike. Every effect draws
with the same four methods, one finish, one clock and one set of rules for
when to play, so an effect made for a cut scene also works on a token and
inside Foundry.

## Who uses it

- **Cut scenes** (`cutscene_fx.js`), in Chronicle and in Foundry.
- **The Hero stage's Effects tab**, which plays the Foundry module's ability
  looks (`static/js/condition_looks/stage_play.js`). It loads `core.js` alone.
- **The Foundry module's spell effects**, with `core.js` and `score.js`.

`stage.js`, `ladder.js`, `bodies.js` and `sound.js` are built and shipped, but
only the lab uses them. Token frames, dice, the sky, item looks and the shop
still draw their own way.

## Files

| File | Global | What it is | Tested by (`test/js/`) |
|---|---|---|---|
| `core.js` | `FX` | The WebGL2 core: programs, float render targets, ping-pong pairs, multi-level bloom, the film finish, shared noise (`FX.NOISE`), `FX.can()` and `FX.mode()` | `fx_lab_browser.test.mjs`, `fx_score.test.mjs` |
| `score.js` | `FXScore`, `FXPlayer`, `FXCues` | Timing and rules: a score of notes, a player whose clock a note can hold, and the rules that pick a score. No DOM | `fx_score.test.mjs` |
| `bodies.js` | `FXBodies` | Round bodies that fall, bounce, roll and rest, and report their knocks. No DOM | `fx_bodies.test.mjs` |
| `sound.js` | `FXSound` | Sounds built from tones and hiss, so there are no sound files. Silent until switched on | nothing |
| `stage.js` | `FXStage` | The one shared context: lends the engine to an effect for a frame and copies the picture into the effect's own 2D canvas. Uses `SharedGL`'s canvas when the page has it | `fx_lab_browser.test.mjs` |
| `ladder.js` | `FXLadder`, `FXMeter` | The stand-ins: which step an effect plays on, Calm and Off, and the meter that steps a slow device down | `fx_ladder.test.mjs`, `fx_lab_browser.test.mjs` |
| `cutscene_fx.js` | `ChronicleCutsceneFX` | Cut scenes: the dark, every layer and the scene changes on one canvas under the words, from the pictures in `cut_tex/` and live recipes. It owns its context instead of using `FXStage`, since a scene fills the screen. `attach` answers null where the engine cannot run or motion is reduced, and the scene engine then draws everything in 2D | `cutscene_fx_browser.test.mjs` |

The recipes that draw with these live in `tools/forge/lab/`, beside the asset
maker that records and checks them (`tools/forge/README.md` lists them). A
recipe moves into this folder when a feature starts to use it.

## The four ways to draw

An effect picks per piece; one effect can mix them.

1. **A finish over an old drawing.** Copy any picture, such as a 2D canvas
   another script drew, into a float target and call `FX.prototype.finish`
   (`lab/finish_pass.js`). It adds bloom, a film curve, a soft lens edge and
   moving grain. It adds no detail that was never drawn.
2. **A baked plate.** The asset maker simulates fire, smoke or water far finer
   than a device could, and saves a looping atlas of heat, smoke and movement.
   The player (`lab/plates.js`) blends between frames along the saved movement
   and colours the heat, so one bake is any colour at any speed. It costs the
   device least; its motion is fixed.
3. **A live recipe.** A fragment shader worked out each frame (`lab/heal.js`,
   `lab/fire_live.js`). Lines are drawn from distances, so they stay sharp at
   any size, and every dial can move while it plays.
4. **The living air.** A small fluid simulation (`lab/fluid.js`) that fire and
   smoke are poured into; a pointer, a die or a spell can push it. The
   heaviest, and the hardest to direct exactly.

## How an effect is described

- **Beats, in order:** gather, hit, linger, fade. An effect may leave beats
  out, but never reorders them.
- **A score** is the effect as data: `[{ at, for, do, ... }]` in seconds. A
  note with `for` reports how far through it is (`k`) and its `age` each step;
  a note without is handed to `player.fire` once.
- **`do: 'hold'`** stops the score's clock for `for` seconds, which is what
  makes a blow land. The caller's own clock, and so a shake or a sound,
  carries on.
- **A rule** picks a score when something happens: `{ when, if, play }`. `if`
  matches the event's fields exactly, or by `{ min, max }`. The first rule that
  fits wins, so the particular goes above the general.
- **A shape** says where an effect plays: on one token, between caster and
  target, an area on the ground, or the whole screen.
- **A stand-in** is what plays where the engine cannot: a still picture, or
  the number alone. It is the bottom step of the ladder below.

## The ladder: full, plain, still

`FXLadder.run(el, canvas, effect, opts)` plays one effect on one canvas.
`effect` is `{ make(fx, tier, w, h) -> { frame(t, dt), destroy? }, still(g2d, w, h), length? }`.

| Step | Draws | When |
|---|---|---|
| full | the recipe at the canvas size, 60 frames a second, the whole finish | the default |
| plain | half the pixels, 30 a second, bloom lower, no grain or fringe | the page already found the device slow (`SharedGL.isSlow()`), or the meter did |
| still | `effect.still`, one picture drawn with 2D (or the number alone); nothing runs | no WebGL2 or only software, Off, Calm until asked, a draw that threw, or plain still too slow |

- Off never plays, even when asked. Calm shows the still and plays one pass of
  `effect.length` seconds (default 2) when `handle.ask()` is called, then
  returns to the still.
- `make` receives the step's `tier` (`scale`, `fps`, `finish`) and builds
  targets at the `w`, `h` given; the recipe ends with
  `fx.finish(hdr, Object.assign({ t: t }, tier.finish))` into the default
  framebuffer. It never reaches for its own context: `FXStage` lends the
  shared one for the frame.
- `FXMeter` watches real frame times. It skips the first six frames, where
  shaders compile, then steps down when over half of a 30-frame window ran
  slow: over 28 ms on full, about 57 ms on plain. A display that only gives 30
  frames a second therefore reads as slow on full.
- A step down from full also calls `SharedGL.markSlow()`, so the sky and the
  crafting benches go plain too.
- A restored context makes a new engine (`FXStage.gen()` changes); the runner
  rebuilds the effect then.

## Rules

- Ask `FX.can()` before building anything, and `FX.mode(el, reduce)` before
  playing: `off` shows the stand-in, `calm` waits to be asked, `full` plays.
- Everything is drawn in linear light into float targets and goes through
  `finish` once, last. A recipe never applies its own gamma or tone curve.
- Over a page, make the canvas with `{ alpha: true }` and finish with
  `alpha: true`: the target holds premultiplied colour and coverage, and the
  finish keeps it. Add `hue: true` for coloured glows, or their faint edges
  turn green or grey.
- No more than three flashes a second anywhere on screen; `tools/forge/check.py`
  counts them. A full-screen flash stays under a tenth of full white; nothing
  measures that, so look at the brightest frame on the contact sheet.
- A recipe takes its time from the `t` it is given, never from the clock, so
  the recorder can step it and a held frame stays held.
- A recipe that needs chance uses a seeded sequence, so a recording repeats.
- Light an item with its own surface directions (`tools/made-items`, the
  `lit` jobs), not a guess from its picture.
- Sound stays off until the person switches it on, and never starts without
  a press.

## Footguns

- `new FX(canvas)` makes a WebGL2 context, and browsers allow only a handful.
  A page with more than one small effect draws through `FXStage` and never
  constructs `FX` itself. Something that owns its context gives it back with
  `WEBGL_lose_context` when it is done.
- A recipe on the stage lives in the shared context: its targets are lost when
  the context is. The stage resets the framebuffer and blending after each
  draw; the recipe must put back any other GL state it changes.
- A 32-bit float texture (`lab/weight.js`) needs `NEAREST` filtering, or it can
  read as empty.
- `--jump` in the recorder draws a single frame out of order; a recipe that
  keeps state between frames (the fluid, the bodies, the cue stage) must be
  stepped from frame 0.
- The first frame of a beam or a ring is where artefacts hide; look at it on
  the contact sheet.
- The tests and the recorder draw in software in headless Chromium. That says
  nothing about speed on a phone, or about Safari and Firefox: check those by
  hand.

## Not built yet

Bodies with corners, rules stored for a campaign or a character, one set of
words for what happened in Chronicle and Foundry, and the other features'
effects on the engine. The checklist is #3064.

## Foundry

The module keeps unchanged copies of every script here and of the pictures in
`cut_tex/`.

- The scripts are listed in `internal/plugins/foundry_vtt/vendored-assets.txt`
  (as `effects`) and guarded by `tools/check-foundry-vendored.sh`. Change one
  and the guard fails until its hash is updated and the module's copy is
  refreshed on a module branch of the same name.
- The pictures are not in that list, so no Chronicle check notices a changed
  one. The module's `tools/test-fx-engine.mjs` compares them when
  `CHRONICLE_DIR` is set. A new picture also goes in the module's two `CUT_TEX`
  lists (that test and `tools/refresh-vendor.mjs`).

The `paint_*` pictures are grey paintings the cut scene shader colours and
lights: `PAINTS` in `cutscene_fx.js` names them. All are 1024 px square with a
512 px `_s` copy for small screens, because they are slices of one texture.
`wall.webp` is a simulated dust front as 36 grey pictures (0 is clear air, .15
and up is dust, brighter where lit) and `wall_m.png` its movement between them.
