# Repaint the ten items to match Chronicle

Key Maker liked the ten item ideas and their shapes, but the pictures are plain
grey clay renders. Chronicle's items look like small dark oil paintings. This
brief is to redo them in that look, keeping your shapes, names and colours.

**Do one item first:** Borrowed Match. Key Maker checks it, and only then do
the other nine. One right picture is worth more than ten close ones.

## Look at these before you start

Open every file in `examples/`. These are real Chronicle item pictures, the
first tile of each atlas, which is what players see:

- `chronicle-lantern.webp`, `chronicle-candle.webp`, `chronicle-spool.webp`,
  `chronicle-compass.webp`, `chronicle-mirror.webp`, `chronicle-chalice.webp`,
  `chronicle-hourglass.webp`, `chronicle-key.webp`: the target look.
- `chronicle-lantern-full-atlas.webp`: the whole file, four tiles. Top left is
  the picture; the other three are the body, trim and detail masks (white
  where that colour goes). Yours were laid out correctly; keep doing that.
- `not-this-flat-grey-render.webp`: your Borrowed Match as delivered. It's the
  right shape and layout, but the wrong finish.

## What makes the Chronicle look

Match these exactly; they are what makes ten items sit together on a shelf.

| | Chronicle look | Your first pass |
|---|---|---|
| Background | Near-black warm brown, darkest at the corners (about `#0d0606` at the edges, `#2a1e1c` behind the object), soft vignette | Flat mid grey studio |
| Light | One warm key light from the upper left, a faint cool rim on the right edge, deep shadows | Even grey light |
| Finish | Painterly: soft brush texture over the render, edges slightly softened, no hard CG look | Smooth clay |
| Materials | Real materials: glossy black iron, worn brass, wax, glass that reflects | One grey material |
| Glow | Flames, gems and magic glow and light their surroundings | None |
| Framing | Three-quarter view from slightly above, object centred, filling about two thirds of the tile, a soft contact shadow under it | Similar; keep it |
| Detail | Wear, drips, scratches, small imperfections | Very clean |

The picture tile is still shown recoloured by the three masks, so keep the
picture's own colour mostly neutral where a mask covers it (body, trim,
detail), and let the lighting, wear and background carry the mood. Masks stay
hard white on black, as before.

## What to send back

Into `chatgpt/from-chatgpt/item-repaint/`:

1. `borrowed-match/` with `l/`, `s/` and `shelf/` atlases in the same sizes as
   before (1024, 512, and the shelf size), and `recipe.json` unchanged unless a
   colour had to move.
2. `compare.png`: your new Borrowed Match tile next to `chronicle-lantern.webp`,
   same size, so the match can be judged at a glance.
3. `notes.md`: what you changed, and anything you could not match.

## Checks before you send

- Put your tile beside three of the examples at 128 px. It should not stand out.
- Background corners are within a few shades of `#0d0606`.
- Light comes from the upper left on every item.
- No text, logos or signatures in any tile.
