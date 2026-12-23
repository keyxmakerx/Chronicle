---
name: effects-forge
description: Making, changing or reviewing a visual effect on Chronicle's effects engine (static/js/fx): a cut scene layer, a spell or ability effect, a crit, an item's light, a scene change. Use before writing a recipe or a score, and before showing an effect to anyone.
---

# Making an effect with the forge

This skill is the order to work in. The engine is `static/js/fx/`; its guide,
`static/js/fx/fx.ai.md`, holds the rules. The tools are in `tools/forge/`
(`README.md` lists every switch). `ui-and-motion` still applies to anything
around the effect (buttons, panels, text).

## 1. Say what it is before drawing

Write down four things. If one is missing, the effect is not ready to build.

- **What happened** in the game that this shows (a heal, a critical hit, a
  door opening), and so which rule plays it.
- **Its shape:** on one token, between two, an area on the ground, or the
  whole screen.
- **Its beats:** gather, hit, linger, fade. Which does it have, and how long
  is each? A hit is short: most of an effect's time is linger and fade.
- **Its stand-in:** what shows under Off, under Calm, and where the engine
  cannot run.

## 2. Pick how each piece is drawn

| The piece | Draw it as |
|---|---|
| Something that flows: fire, smoke, water, mist | A baked plate; live only if a dial must move while it plays |
| Lines, rings, seals, beams, anything that must stay sharp | A live recipe drawn from distances |
| A picture that already exists (an item, a token, a scene) | That picture, lit with its surface directions, or with the finish over it |
| Something that must answer the pointer or another effect | The living air |
| Things that fall or land | `FXBodies`, drawn as instanced sprites |

Reuse before writing: a new spell is usually an existing recipe with a new
tint and score.

## 3. Build it in the lab

Add the recipe as one file in `tools/forge/lab/` and a line in
`lab/index.html`'s `MAKE`. A recipe is `new Thing(fx, w, h)` with
`frame(t, dt)`. Keep to the engine's rules: linear light into a float
target, `fx.finish` once and last, time only from `t`, chance from a seed.

Write the timing as a score (`FXScore`), not as arithmetic on `t` spread
through the shader. The shader shows what the notes say, so a later change to
the timing edits only the notes.

## 4. Record it, measure it, look at it

    node tools/forge/forge.cjs frames "tools/forge/lab/index.html?demo=<name>" --n 150 --fps 30 --every 5 --out out/<name>
    python3 tools/forge/check.py out/<name> --fps 6 --sheet out/<name>.png

Saving every 5th frame of 30 a second makes a 6 frames a second clip, hence
`--fps 6`. Leave `--every` out (and pass `--fps 30`) to count flashes: skipped
frames can hide one.

Then open the contact sheet and at least three single frames: the first
frame of the hit, the brightest frame, and one from the fade. Numbers do not
see a beam that starts as a stripe or a ring with a seam at the left.

It passes when:

- flashes are 3 a second or fewer (the checker counts these), and no
  full-screen flash goes above a tenth of full white (the checker does not
  measure this: judge it from the brightest frame)
- under 2% of the picture is burnt out to white
- its fine detail is higher than what it replaces
- a loop's seam is under 1.5
- the hit reads at a glance with the sound off
- it still makes sense as its stand-in

## 5. Show it

A decision about motion is shown as playable clips, never stills. Record six
seconds at 30 frames a second, encode it as WebM with a WebP poster, and put
one clip beside each option on the Sign-offs card. Say what was not checked:
recordings here are drawn in software, so speed on a real device is unknown
until someone measures it.

## 6. Move it into the app

A recipe moves from the lab into `static/js/fx/` when a feature first uses it,
with a test beside the others (`test/js/fx_*.test.mjs`).

- The feature asks `FX.can()` and `FX.mode()` first and plays the stand-in
  when it must.
- The Foundry module copies the scripts in `static/js/fx/`. A new or changed
  one needs its hash updated and the module's copy refreshed (see "Foundry" in
  the guide).
- Anything left for later goes on the checklist in the engine's tracking issue
  (#3064), not in a new issue.
