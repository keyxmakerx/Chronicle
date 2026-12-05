# Redo three item effects, built from light

Key Maker kept **Lantern Breath** (it's coming into Chronicle) and said the
complex effects "do not meet the quality standards I expect". The simple ones
were nice. `why-the-first-ones-fell-short.md` beside this file explains why,
each point traced to your `item-effects.js`. Read it first.

One fault was ours: every clip showed "undefined" over the item while it was
made. That came from our test page, not your code.

## Look at these

Frames every 1.5 s from the clips Key Maker watched (idle, use on the dummy,
then made):

- `examples/lantern-breath.webp`: kept. This is the house example to match.
- `examples/stone-settling.webp`, `examples/paper-shelter.webp`: turned down.
  Flat opaque shapes, bigger than the item, frozen mid-air.

## What to redo

**Borrowed Echo, Last Ember and Dust Compass**, which were closest. Leave
Stone Settling and Thread Stitch alone.

## Rules

- **Light, not objects.** Glows, rings, short arcs, motes, sparks and thin
  lines, drawn as light (`globalCompositeOperation = 'lighter'`). If an object
  must appear, it's a faint glowing outline under 50% opacity, never a flat fill.
- **Smaller than the item.** The main shape is at most the item's size (about
  60 px). Nothing covers the item or the target's head for more than a moment.
- **Three beats, under 1.2 s:** a short gather on the item, travel to the
  target, a hit that fades into an afterglow and then fully away. Ease every
  beat. Never hold a frozen pose.
- **Positions from the stage.** Use the stage's anchor and target
  (`stage.anchor()`, `stage.targetPos()`), never fixed pixel spots.
- **Colour from the look,** so an owner's tint carries through. One accent at most.
- **Calm and Off.** Calm shows a soft end state with no travel; Off draws
  nothing. Follow Chronicle's own motion setting (`html[data-motion]`), not
  only the browser's.
- Game item effects that read well small (Hades, Hearthstone, Diablo procs) are
  mostly additive glows and particles with a clear wind-up, hit and fade.

## Send back

Into `chatgpt/from-chatgpt/item-effects-redo/`, **clips first, code second**:

1. One short clip per effect (`.webm` or `.gif`), drawn on Chronicle's own
   stage, `ItemLookFX.Stage` in `static/js/widgets/item_look_fx.js`: idle, then
   use, then made, the same order as the frames above.
2. One frame strip per effect, frames every 0.15 s through use, so the three
   beats can be checked at a glance.
3. The code, as before, only after the clips. Key Maker approves the clips
   before any code comes into Chronicle.
4. `notes.md`: for each rule, one line on how the effect meets it.

## Check before you send

Put each clip beside the Lantern Breath frames. If it isn't as clean, say so
in `notes.md` rather than sending it as finished.
