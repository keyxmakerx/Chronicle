# token_maker.js, token_frames.js and token_cutout.js

The token maker (`Chronicle.tokenMaker`): a creature's map token made from its
picture, in one of forty-four frames drawn in code, in any colour.

## Where it opens

Chronicle's own screens open the Hero stage (`hero_stage.js`) instead, which draws
and saves through this file's `kit`. The maker still opens on its own from a
`[data-token-maker]` control (none is rendered now) and from a Draw Steel package
when there is no Hero stage.

`Chronicle.tokenMaker.open({campaignId, entityId, name, art, from, save, onClose})`:
the header of `token_maker.js` says what each option is.

## Loading (ADR-063)

- `boot.js` puts a stub on every page. The first open fetches `token_maker.js` from
  the layout's `#chronicle-token-maker-src`, and that file fetches the frames
  (`token_frames.js`, about 400 KB), `static/css/token_maker.css`, the previews and,
  once the picture is up, `token_cutout.js`. No page pays for it before that.
- **Previews are stills.** Each tile is a 128 px cell of
  `static/img/token_frames.webp`, eight to a row, in the engine's design order. Only
  the frame being edited is drawn live, and a moving frame the pointer rests on.
- **After adding, removing, reordering or restyling a design, run
  `node tools/token_frames_previews.mjs`.** The browser test fails on a wrong sprite
  size or order, but a small restyle can slip past it.

## Clearing the background

- Art tools often paint a checkerboard where "no background" was asked for.
  `ChronicleTokenCutout.detect` spots that, or a flat backdrop, on a copy at most
  1600 px across, and a note offers "Remove it / Keep it". It is offered only when
  Medium would leave a clean cut.
- The answer is kept per picture in `localStorage` (`chronicle.tokenMaker.bg`, the
  newest hundred).
- Clearing takes what touches the edge and is near the backdrop's colours, plus
  enclosed patches that sit on the checkerboard's own squares. The wand on the stage
  holds the same clearing by hand, with Erase and Restore brushes.
- A cleared copy is drawn with `clear: true`, so the frames put no dark backing
  behind it.

## Smart cutout

"Cut out the figure" finds the creature in any picture with IS-Net (Apache-2.0),
run by onnxruntime-web (MIT) in `token_cutout_worker.js`.

- Nothing leaves the browser and nothing comes from outside Chronicle. The first
  press downloads the model (about 46 MB) and the runtime (about 13 MB) from
  `/static/vendor/cutout/`.
- The files are not in git. The Docker build's `cutout` stage runs
  `tools/fetch_cutout.py`, which pins and checks each by SHA-256. For a local
  checkout run `make cutout`. When any is missing (`layouts.CutoutReady`), the button
  is not drawn.

## Saving

- The token is a 512 px PNG uploaded with `usage_type=entity_image`. The media
  sanitiser keeps a PNG's transparency, while a WebP comes back as a JPEG with dark
  corners.
- `save: 'field'` writes one `fields_patch`: `token_image`, `token_motion`,
  `token_framing`, and `token_loop` when there is one. A caller's own `save` gets
  `(mediaId, info)`, where `info.patch` holds those same fields.
- The page picture itself never changes.
- It fires `chronicle:token-saved` on the control that opened it. The page's
  Attributes form takes the new `token_image` in from it, so its next save does not
  count the old value as a change.

## Moving tokens

- A frame that moves offers Still or Moving. Moving needs a recorder that keeps
  transparency, which only Chromium has. Other browsers say so and save the still.
- Moving saves one WebM loop beside the still: 3 s at 24 fps without sound, its end
  blended over its start. The server refuses more than 2 MiB or 4 s, so a loop that
  is too big is tried again smaller, then given up with a plain note.
- **A save that makes no new loop always writes `token_motion: 'still'`**, so Foundry
  never plays an old loop over a different picture.
- A Moving save records even under reduced motion, since Foundry has its own motion
  setting.

## Framing and the Picture tab

- `token_framing` remembers frame, colour, shape, flip and placement, and the maker
  reopens from it. The picture's scale is kept in the original picture's units, so
  clearing the background does not change it. A placement that is malformed or no
  longer over the picture starts fresh.
- The Picture tab frames the whole page picture (3:4, square or 4:3) in the frames
  that suit a rectangle (`ChronicleTokenFrames.fits`), and saves it as
  `framed_image`.
- Each tab saves its own state and keeps the other's last saved state, so an unsaved
  change on one tab never lands through the other.

## Drawing and closing

- `ChronicleTokenFrames.render(ctx, w, h, o)` draws one token into a canvas it is
  handed and touches nothing else. Materials are worked out once and cached, so the
  first drawing of each takes a moment.
- Moving frames rest with `MotionRest`. Reduced motion, Calm and Off hold them still.
- Unsaved work asks in place (`Chronicle.askSlip`); a second Escape goes back to it.
  The page behind is `inert` while the maker is open.

Tests: `test/js/token_maker_browser.test.mjs`, `test/js/token_cutout.test.mjs` (the
pixel work).
