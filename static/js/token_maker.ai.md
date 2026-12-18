# token_maker.js, token_frames.js and token_cutout.js

The token maker (`window.Chronicle.tokenMaker`): a creature's map token made
from its picture, in one of forty-four frames drawn in code, in any colour.

**Where it opens.** Chronicle's own screens no longer open it: the page
picture's Editor plate, the hero sheet's portrait menu and Draw Steel's
creature editor all open the Hero stage (`hero_stage.js`), whose Fine-tune
drawer carries the maker's finer tools
(shape, picture size, Flip, clearing the background at a strength, the smart
cutout, Erase and Restore). The stage draws and saves through this file's
`kit`, so the maker stays loaded behind it. A `[data-token-maker]` control
(none is rendered now) and a Draw Steel package on an older Chronicle still
open it directly:

```js
Chronicle.tokenMaker.open({
  campaignId, entityId, name,  // whose token
  art,      // same-origin URL of the picture to start from, or ''
  from,     // the element it grows out of and hands focus back to
  save,     // 'field', or function(mediaId, info) for a caller that keeps it itself
  onClose   // optional, called after it closes, saved or not
});
```

**Loading (ADR-063).** `boot.js` puts a stub `Chronicle.tokenMaker` on every
page and opens it for any `[data-token-maker]` control; the Hero stage's stub
loads it before the stage. The first open fetches
`token_maker.js` from the layout's `#chronicle-token-maker-src`, and that file
fetches the frames (`token_frames.js`, about 400 KB), its styles
(`static/css/token_maker.css`), the picker's previews
(`static/img/token_frames.webp`) and the background remover
(`token_cutout.js`, once the picture is up) from the same element. A page pays
for none of it until someone makes a token.

**Previews are stills.** The picker never draws forty-four frames live: each tile
is one 128 px cell of the previews sprite, in the engine's design order, eight
to a row. Only the frame being edited is drawn live, plus a moving frame the
pointer rests on (250 ms), which plays in its tile with this picture and colour.
After adding, removing, reordering or restyling a design, run
`node tools/token_frames_previews.mjs`. `test/js/token_maker_browser.test.mjs`
fails when the sprite's size or tile order no longer matches the engine; it
compares each tile with a fresh drawing, so a small restyle can slip past it.

**Background.** Art tools asked for "no background" often paint a checkerboard
instead, so the token would not be see-through on the map. Once the picture is
up, `ChronicleTokenCutout.detect` looks at a copy of it (at most 1600 px across)
and, for a painted checkerboard or flat backdrop, a note over the stage offers
"Remove it / Keep it", then "Background removed" with Undo and Adjust. It is
offered only when Medium would leave a clean cut, so a dark painted scene is
not. The answer is kept per picture in `localStorage`
(`chronicle.tokenMaker.bg`, newest hundred): Keep is not asked again, and
Remove clears it again on the next open and says so, without counting as an
unsaved change. The wand on the stage's corner opens a drawer with the same
clearing by hand: Clear, Light / Medium / Strong, Erase and Restore brushes
(the drawer folds to the brushes while one is out) and "Put it all back".
Clearing takes what touches the edge and is near the backdrop's colours; a
checkerboard also shows through gaps inside the figure, so an enclosed patch
that sits on the checkerboard's own squares is cleared too (a bright glow is
not). The cleared copy is drawn with `clear: true`, so the frames put no dark
backing behind it. `test/js/token_cutout.test.mjs` pins the pixel work.

**Smart cutout.** "Cut out the figure" in the drawer finds the creature in any
picture, painted scene included, with IS-Net (Apache-2.0) run in the browser by
onnxruntime-web (MIT, single-threaded WASM, since the page is not cross-origin
isolated). Nothing leaves the browser and nothing is fetched from outside
Chronicle (`connect-src 'self'`). The first press downloads the model (about
46 MB) and the runtime (about 13 MB) from `/static/vendor/cutout/`, with a
progress bar; `token_cutout_worker.js` opens the model off the page's thread
and turns a 1024 px copy into a mask, which Erase and Restore then touch up.
The files are not in git: the Docker build's `cutout` stage runs
`tools/fetch_cutout.py`, which downloads pinned copies, checks their SHA-256,
quantises the model to int8 and checks the result's SHA-256 too. For a local
checkout run `make cutout`. The layout names the files only when all four are
on disk (`layouts.CutoutReady`), so without them the button is simply absent.
`test/js/token_maker_browser.test.mjs` drives it with a stand-in worker.

**Saving.** Save draws the token 512 px square as a PNG and uploads it
(`POST /media/upload`, `usage_type=entity_image`, with `campaign_id` and
`entity_id`): the media sanitiser keeps a PNG's transparency, while a WebP comes
back as a JPEG with dark corners. With `save: 'field'` it then writes one
`fields_patch` to the page: `token_image` (which the hover card shows on the
picture's corner and the Foundry module uses as the creature's token),
`token_motion`, `token_loop` when there is one, and `token_framing`. The page
picture itself is never changed. It fires `chronicle:token-saved`
(`{ entityId, mediaId, url, field, loopId, motion, framedId, patch }`, `field`
and `patch` empty for a caller's own `save`) on the control that opened it; the
page's Attributes form takes the new `token_image` in from it, since that form
saves every field at once. A caller's own `save` gets `(mediaId, info)`, where
`info` is the upload reply plus `{ loopId, motion, framing, framedId, patch }`,
where `patch` is exactly the fields a field save would write, so the caller can
write them with its own save; a Picture save passes a null `mediaId`. It
remembers the frame, colour and shape in `localStorage` for the next token.

**Moving tokens.** For a frame that moves, a quiet Still / Moving choice sits
under the frame's note (default Still; the page's saved `token_motion` is shown
on reopening). Moving needs a recorder that keeps transparency, which only
Chromium's `MediaRecorder` does: other browsers hide the choice, say so, and
save the still only. With Moving, Save records one loop beside the still: the
chosen frame drawn on a fixed clock (24 fps, 3 s, WebM VP9 or VP8, no audio) at
512 px and 1.8 Mbit/s, via `canvas.captureStream(0)` and `requestFrame`. The
frame is rendered half a second past the loop's end and blended over its start,
so the last frame runs into the first. Over 2 MiB it is tried again at 256 px
and 0.7 Mbit/s; failing that, or on a machine too slow to keep the clock, the
token is saved as its still with a plain note and `token_loop` cleared (an old
loop would no longer match). The loop uploads as `usage_type=token_loop` and its
id goes into the same patch as `token_image`. A save that makes no new loop
always writes `token_motion: 'still'` beside the new still (so Foundry never
plays an old loop over a different picture), including Still on a moving frame
and a browser that cannot record; the old loop id is left alone there, and a
frame that no longer moves clears it. The preview holds
still under Calm, Off and reduced motion, but a Moving save still records,
since Foundry has its own motion setting.

**Remembered framing.** `token_framing` (`v: 1`: frame, colour, shape, flip, the
placement of picture and frame, and the Picture tab's own) is read from the
page when the maker opens (`GET .../entities/:id/fields`, or the `framing` and
`motion` options when a caller has them) and used instead of the starting
placement. The picture's scale is saved in the original picture's units, so a
cutout on or off does not change it. A placement that is missing, malformed, or
no longer under the picture (a picture of another size) starts fresh.

**The Picture tab.** A second tab beside Token frames the whole page picture as
Portrait (3:4), Square or Wide (4:3) in only the frames that suit a rectangle
that holds still (`ChronicleTokenFrames.fits(id, 'picture')`). Each tab keeps its
own frame, colour and placement. Save there draws the framed picture at 1024 px
on its long side, uploads it as `entity_image` and writes `framed_image` and
`token_framing.picture`. A tab's save writes its own state into `token_framing`
and keeps the other's last saved state, so an unsaved change on one tab never
lands through the other. The two tabs control one `role="tabpanel"`
(`#tkm-panel`, labelled by the selected tab); a switch fades it over 90 ms
(`--dur-page`), off under reduced motion and Off.

**The frames.** `token_frames.js` draws one token into a canvas it is handed
(`ChronicleTokenFrames.render(ctx, w, h, o)`) and touches nothing else. It is
built from the signed demo's parts; each design names its own main colour, so
the colour control can turn any of them to the creature's colour. Materials are
worked out once at a master size and cached, so the first drawing of each takes
a moment.

**Motion.** Moving frames play at up to 30 frames a second (the map tokens and
the hovered tile at 15), drawing at most half the time, and rest with
`MotionRest`. Calm fades the maker in and holds frames still; Off and a device
asking for less motion show it at once, still.

**Waiting.** Until the frames load, only closing works; the picture tools
(size, Fill, Flip) wait for a picture as well.

**Closing.** Close, Cancel or Escape. Unsaved work asks in place first
(`Chronicle.askSlip`); a second Escape goes back to the work. The page behind is
`inert` while it is open, and focus returns to `from` (or `onClose` places it).
