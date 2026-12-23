# sheet_motion.js

The motion engine for a game system's character sheet
(`window.Chronicle.sheetMotion`). It does nothing on a page with no `[data-sheet]`.

For each `[data-sheet]` root it:

- sets `data-sheet-style` (from `html[data-cz-sheet]`, else `modern`), loads that
  style's Google Fonts once, and bakes its textures into a bitmap;
- pulls panels out from behind a part (`[data-sheet-open]` opens
  `<template data-sheet-panel>`), opens folds (`<details data-sheet-fold>`), and shows
  a changed value the style's way (`land(el, oldText)`).

## Where the look lives

Shared pieces are in `static/css/paper.css`, the twelve styles in
`static/css/sheet_styles.css`, the moves in `static/css/sheet_motion.css`. The
attributes a system author writes are in `docs/system-package-rendering.md` ("Sheet
styles and motion") and in the header of the script.

## Rules it keeps

- Everything is scoped under `[data-sheet]`. `data-move` elsewhere is untouched.
- No timing is written here. Moves read the site's `--dur-*` tokens, and `tms()` reads
  the real transition time before a timer is set.
- Calm fades and opens folds at once, and Off jumps to the end. They come from
  `html[data-motion]`, `data-view-motion="calm"` and `data-cz-reduce`.
- Only transform, opacity and clip-path move. A layer carries `.is-moving`
  (`will-change`) only while it moves.

Tests: `test/js/sheet_motion.test.mjs`.
