# entity_tooltip.js

Previews of linked pages. Any element with `data-entity-preview="<url>"` opens the
shared hover card with the page's picture, type, name, up to five fields and its first
lines, as the page's `popup_config` allows. How the card behaves and looks belongs to
`static/js/hovercard.js`; this file fetches the preview and turns it into content.

```js
Chronicle.tooltip.attach(element, previewURL)
Chronicle.tooltip.detach(element)
Chronicle.tooltip.show(element, previewURL)
Chronicle.tooltip.hide()
Chronicle.tooltip.clearCache()   // after changing a page's popup settings
```

- One binding on the document does the work. `data-widget="entity-tooltip"` only marks
  a container that holds such links.
- The preview answers `name`, `type_name`, `type_icon`, `type_label`, `image_path`,
  `token_path`, `is_private`, `attributes`, `entry_excerpt`, and sometimes `link_label`
  (the card's link says "Open page" without it).
- `token_path` is the page's token picture, only when the viewer may see that field.
  With both pictures the card shows the art with the token on its corner.
- Previews are cached (the last 100 used). A failed fetch closes the card quietly.
