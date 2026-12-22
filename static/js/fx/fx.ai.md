# The effects engine (`static/js/fx/`)

One engine for everything in Chronicle that glows, burns, falls or strikes:
cut scene layers, spell and ability effects on tokens, crit effects, item
looks, the shop shelf, and a finish over pictures other code already draws.
Cut scenes are the first feature on it (`cutscene_fx.js`); the Hero stage's
Effects tab also loads it, to play the Foundry module's ability looks
(`static/js/condition_looks/stage_play.js`). The build order, and
which thread is doing what, is in the engine's tracking issue (#3064).

## Purpose

Chronicle's effects were each drawn their own way, mostly as soft dots on a
flat 2D canvas, with no shared light, glow or timing. The engine gives every
effect the same four ways to draw, one finish, one clock and one set of rules
for when to play, so an effect made for a cut scene also works on a token and
inside Foundry.

## Files

| File | Global | What it is | Tested by |
|---|---|---|---|
| `core.js` | `FX` | The WebGL2 core: programs, float render targets, ping-pong pairs, multi-level bloom, the film finish, shared noise (`FX.NOISE`), `FX.can()` and `FX.mode()` | `test/js/fx_lab_browser.test.mjs`, `fx_score.test.mjs` |
| `score.js` | `FXScore`, `FXPlayer`, `FXCues` | Timing and rules: a score of notes, a player whose clock a note can hold, and the rules that pick a score when something happens. No DOM | `test/js/fx_score.test.mjs` |
| `bodies.js` | `FXBodies` | Things with weight: round bodies that fall, bounce, roll and rest, and report their knocks. No DOM | `test/js/fx_bodies.test.mjs` |
| `sound.js` | `FXSound` | Sounds built from tones and hiss, so there are no sound files. Silent until switched on | by ear, in the lab |
| `stage.js` | `FXStage` | The one shared context: lends the engine to an effect for a frame and copies the picture into the effect's own 2D canvas. Uses `SharedGL`'s canvas when the page has it | `test/js/fx_lab_browser.test.mjs` |
| `cutscene_fx.js` | `ChronicleCutsceneFX` | Cut scenes: the dark, every layer and the scene changes on one canvas under the words, from pictures in `cut_tex/` and live recipes, through the finish with alpha so the page shows through. It owns one context for the scene rather than `FXStage`'s, since a scene fills the screen. Plain 2D where it cannot run | `test/js/cutscene_fx_browser.test.mjs`; clips from `tools/forge/lab/cutscene/` |
| `ladder.js` | `FXLadder`, `FXMeter` | The stand-ins: which step an effect plays on (full, plain, still), Calm and Off, and the meter that steps a slow device down | `test/js/fx_ladder.test.mjs` |

The recipes that draw with these (fire three ways, a healing spell, the cue
stage, the lit shelf, the falling coins, scene changes, the spell shapes in every element) live in
`tools/forge/lab/` beside the asset maker that records and checks them. A
recipe moves into this folder when a feature starts to use it.

## The four ways to draw

An effect picks per piece; one effect can mix them.

1. **A finish over an old drawing.** `FX.prototype.finish` takes any picture,
   including a 2D canvas another script drew (`tools/forge/lab/finish_pass.js`),
   and adds bloom, a film curve, a soft lens edge and moving grain. It adds no
   detail that was never drawn.
2. **A baked plate.** The asset maker simulates fire, smoke or water far finer
   than a device could, and saves a looping atlas of heat, smoke and movement.
   The plate player (`lab/plates.js`) blends between frames along the saved
   movement and colours the heat with a ramp, so one bake is any colour at any
   speed. Most detail for the least work on the device; its motion is fixed.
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
  note with `for` reports how far through it is (`k`) and its `age` each
  step; a note without is handed to `player.fire` once. `do: 'hold'` stops
  the score's clock for `for` seconds, which is what makes a blow land; the
  caller's own clock, and so a shake or a sound, carries on.
- **A rule** picks a score when something happens: `{ when, if, play, tint }`.
  The first rule that fits wins, so the particular goes above the general.
  A player's choice for one ability is a rule:
  `{ when: 'cast', if: { ability: id }, play: 'smite', tint: '#7fd0ff' }`.
- **A style** is a named list of rules (a signature look for one character):
  the rules for a character are their own per-ability rules, then their
  style's, then the campaign's.
- **A shape** says where an effect plays and so what it can be offered for:
  `on` one token, `between` caster and target, an `area` on the ground, or
  the whole `screen`.
- **A stand-in** is what plays where the engine cannot: a still frame, or the
  number alone. In code it is the bottom step of the ladder below.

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
- `FXMeter` watches real frame times (skipping the first six, where shaders
  compile) and steps down when over half a 30-frame window ran slow for its step (28 ms on full, 57 ms on plain). A display that only gives 30 frames a second therefore reads as slow on full. A
  step down from full also calls `SharedGL.markSlow()`, so the sky and the
  benches go plain too.
- A restored context makes a new engine (`FXStage.gen()` changes); the runner
  rebuilds the effect then.

## Rules

- Ask `FX.can()` before building anything, and `FX.mode(el, reduce)` before
  playing: `off` shows the stand-in, `calm` waits to be asked, `full` plays.
- Everything is drawn in linear light into float targets and goes through
  `finish` once, last. A recipe never applies its own gamma or tone curve.
  Over a page, make the canvas with `{ alpha: true }` and finish with
  `alpha: true`: the target holds premultiplied colour and coverage, and the
  finish keeps it.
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

- `new FX(canvas)` makes a WebGL2 context per canvas. Browsers allow only a
  handful; a page with more than one small effect draws through `FXStage`
  (one context, on `SharedGL`'s canvas when the page has one) and never
  constructs `FX` itself. The lab does, because it runs one recipe at a time.
- A recipe built on the stage lives in the shared context: its targets are
  lost when the context is, and it must not leave GL state (blend, bound
  framebuffer) set for the next user.
- A float texture read with `texelFetch` needs `NEAREST` filtering.
- `--jump` in the recorder draws a single frame out of order; a recipe that
  keeps state between frames (the fluid, the bodies, the cue stage) must be
  stepped from frame 0.
- The first frame of a beam or a ring is where artefacts hide; look at it on
  the contact sheet.
- Software WebGL in headless Chromium is exact but slow, and says nothing
  about speed on a real device.

## Not built yet

Tracked as the checklist in #3064: bodies with corners, per-character rule
storage, the shared words for what happened, and moving each feature's
effects onto the engine. Nothing has run on a real phone, Safari or Firefox.

## Foundry

The module keeps unchanged copies of every file here
(`internal/plugins/foundry_vtt/vendored-assets.txt`, under its own `effects` engine), guarded by
`tools/check-foundry-vendored.sh`. Change a file here and the guard fails
until the hash is updated and the module's copy is refreshed on a module
branch of the same name.
