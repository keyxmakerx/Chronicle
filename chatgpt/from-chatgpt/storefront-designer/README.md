# Storefront designer handoff

Field Notes now has a working storefront designer for Market Bakery, Canal Apothecary, and Corner Ironmonger. Each template sets the building footprint, entrance and window bays. Roof, glazing, door, masonry, palette, sign, awning, lantern and closed treatment can then be adjusted. The preview draws from plain data and exports a transparent 240 × 236 SVG.

## Save and render

- Keep Chronicle's existing `ShopFront` fields as the common settings. The demo exports that object through **Export Chronicle JSON**, keeping only keys from `internal/plugins/armory/shop_front_model.go`. Current Chronicle renders those settings using its existing front geometry.
- Add an optional `architecture` object to `ShopFront` for the structural settings below. Absent architecture keeps the current renderer and old shop data compatible. For a supplied object, validate every enum on the server, mirror the enum lists in JavaScript and keep the existing strict unknown-field decoding and request limit.
- Extend the existing storefront editor to group these controls under **Architecture**. Use the same normalized settings to draw the editor preview and the Shops street through `static/js/widgets/shop_storefront.js`. Port the parameterized geometry and colour treatments from the prototype. Preserve the street's `.glass`, `.lampglow`, `.flame`, `.closer.c-*` and `.c-bar` state hooks. The prototype previews open and closed by rendering each directly. Chronicle also needs to preserve the barred/refusal state and the street's existing CSS animations.
- Keep the workbench wrapper for import and export. In an editor import, move the validated `architecture` into the native ShopFront object after native support lands. The workbench's current `schema` and `version` belong to the portable file. Shop open, closed, or refusing remains a runtime shop state.

| Draft field | Values |
| --- | --- |
| `layout` | `market`, `canal`, `corner` |
| `roof` | `hipped`, `gable`, `parapet` |
| `windows` | `sash`, `leaded`, `plate` |
| `entry` | `arch`, `square`, `double` |
| `masonry` | `sandstone`, `brick`, `limewash`, `timber` |

The component files in the Field Notes Site are `dist/current/storefront/presets.js` for the portable model, `render.js` for the pure SVG renderer, and `storefront.js` for the controls. The workbench export examples use two shapes of JSON. `*-preset.json` preserves geometry for reopening in the designer. `*-chronicle.json` contains the current native fields. Each project keeps its own SVG ID namespace and escapes sign copy before inserting it into SVG. Never accept an uploaded SVG as a storefront save payload.

## Integration checks

Cover the native settings plus the optional geometry enums in `test/js/shop_storefront.test.mjs` and the armory normalization and round-trip tests. Compare a saved front rendered on the Shops street with the same settings rendered in the editor. Check all footprints with a different roof, window and entry, closed treatment and refusal, and a 24-character sign including markup-like text. Verify an unmodified saved storefront renders as before.

[Try the workbench prototype](https://chronicle-field-notes.echo-6366.chatgpt.site/compare#shops). The JavaScript and CSS are in [prototype/](prototype/). The three presets, native exports, and rendered SVGs are in [examples/](examples/).
