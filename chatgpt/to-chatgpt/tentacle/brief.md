# Animated tentacle: show us you can beat ours

A test of moving art. Chronicle has two tentacles and neither works well. Make
better ones. The bar is "clearly better than ours, side by side".

## 1. The shop counter tentacle (the one that's broken)

Issue keyxmakerx/Chronicle#2755 describes it: at the shop counter, one big
purple tentacle stands on the counter's right end, cuts through the scales and
the counter front, floats loose from the wall, and doesn't read as part of the
room.

How it's drawn now: `PROPS.tentacle` in
`static/js/widgets/shop_room_parts_strange.js` builds one SVG path in code,
placed by `PROP_AT.tentacle = { at: 'tallR' }` and drawn in the front layer
(`CM_LAYER.front`). The room is one SVG scene, 1200×700, built from parts
(`static/js/widgets/shop_room_counter.js`, header comment). Existing motion in
the room is small CSS keyframes, for example `src-sway`, a gentle ±3° rotate.

What we want:

- It belongs in the scene: curling round the counter's edge or the window
  frame, coming from somewhere (behind the counter, out of a crate, through the
  window), at a size that fits the other props, behind the goods on the counter.
- It moves like something alive: a slow curl and uncurl of the tip, or a
  ripple along its length, looping without a visible jump. Calm, not busy:
  it's background while people shop.
- With reduced motion it holds one good still pose.
- Literal colours, no text, no outside images; one SVG you can open in a browser.

Send back in `chatgpt/from-chatgpt/tentacle/`:
`counter-tentacle.svg` (animated, 1200×700, the tentacle alone on a
transparent background, positioned where it would sit), `counter-tentacle.webm`
or `.gif` (a short loop of it over a plain counter, so it can be judged without
opening code), and `notes.md` (where it sits, how the loop works, what the
still pose is).

## 2. The moving tentacle item picture

Item pictures that move are a strip of 64 frames that loops. Ours barely moves:
compare the eight frames in `examples/item-tentacle-frames-1-8.webp`; they are
almost the same. `examples/item-tentacle-still.webp` is its still picture, for
the look. How these are made: `tools/made-items/README.md`.

Make a loop where the tentacle visibly coils and uncoils, in the same dark
painted look and framing. Send `item-tentacle-loop.webm` (or `.gif`) and eight
sample frames as one strip, like the example. The file layout for Chronicle
can come later, once the motion is approved.

## Checks before you send

- Watch the loop three times: no jump at the seam.
- At the counter, the tentacle never crosses in front of the scales or goods.
- Put your clip beside our current one and ask: is it clearly better? If not,
  say so in `notes.md`.
