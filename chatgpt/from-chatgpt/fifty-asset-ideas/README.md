# Fifty Chronicle assets

This set builds the fifty ideas in [ideas.md](ideas.md). The production files are in [assets/](assets/). See the playable [Field Notes workshop](https://chronicle-field-notes.echo-6366.chatgpt.site/workshop).

## Items

Every item folder includes a transparent 640 × 640 cutout, a recipe, and Chronicle’s three four-tile WebP atlases. The tiles are the neutral render, body mask, trim mask, and detail mask. The shelf atlas has alpha on the neutral image. Import `cutout.png` as campaign media, or register the recipe in the browser and server made-item catalogues and place the three atlases under `static/img/made/{l,s,shelf}/`. The included Blender script recreates the models and renders.

## Animations

The module exports `itemEffects` and `attachItemEffect(stage, key, thing, options)`. It uses the native ItemLookFX stage for the base timing and lighting with a separate drawn treatment for each effect. Play `idle`, `use`, or `made` on that stage. The adapter returns a disposer. The optional `reducedMotion` callback holds a readable end pose. Register saved choices separately if adding these effects to the gallery.

## Buildings

Every folder has a `facade.svg` in the storefront 240 × 236 coordinate system, a transparent rendered `facade.png`, and a separate `room-prop.svg` in the 1200 × 700 room coordinate system. Use the PNG as location media or import the named vector group into a room part. The SVG can be opened in a browser or edited directly. The private storefront picker’s built-in options require registration to expose the new façades.

## Cards

Every folder has a finished 1000 × 1400 `face.png` and a JSON recipe with deck look and card fields. Upload the face to a campaign and assign its media ID in the deck editor. Backs use Chronicle’s existing signs and patterns. `One More Chair` depicts someone offering a bowl to a rain-soaked guest.

## Dice

Copy `chronicle-fifty.js` to `static/js/dice/sets/`. The module registers ten individual painters and thirty colourways. Import it once after loading the engine. To show the sets in Customize, add their keys in `SET_KEYS` and mirror the permitted keys and colours in the rolls plugin. The standalone flat preview draws the same face treatment when WebGL is unavailable.

The exchange files are ready to review and use as media or source. The actual Chronicle app must register new catalogue entries before they are available in its built-in pickers.
