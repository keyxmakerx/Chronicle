# motion_rest.js

One clock for every looping animation on the page (`window.MotionRest`). Loops ease
to a standstill when the viewer steps away, which saves battery, and come back
together. One-shot transitions (a drawer, a fold, a card opening) do not use it.

## When the viewer counts as away

- The tab is hidden. This rests at once, since nothing is drawn.
- The window loses focus.
- The mouse leaves the window. A lifted finger does not count.
- 8 seconds pass without pointer, key, wheel, touch or scroll input.

Speed eases to 0 over 2 seconds, and any input eases it back to 1 over 1 second.

**Under a reduce switch the clock never runs.** With the campaign's
`html[data-cz-reduce]` or a person's own `html[data-view-motion="calm"]` it starts at
0 and input does not wake it. A change to either attribute takes effect at once.

## API

- `now()`: rest time in seconds. A loop reads it in place of
  `performance.now() / 1000`, so motion slows and resumes exactly where it stopped.
- `speed()`: 1 normally, 0 at rest, in between while easing.
- `still()`: true once fully at rest. Stop asking for frames then, and leave the last
  one up.
- `onWake(fn)`, `offWake(fn)`: `fn` runs when motion starts again, to restart a loop.
- `simulate(away)`: for mockups and tests. `false` hands back to the real signals.

`base.templ` loads it before anything that loops. Tests:
`test/js/motion_rest.test.mjs`.
