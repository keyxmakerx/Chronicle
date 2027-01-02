# map_widget.js

A compact, read-only Leaflet map: the "Full map" block on homes and dashboards.
It shows the picture with its pins, and drawings and tokens when asked. Editing
stays on the map page. Each instance fetches its own data.

## Mount
`data-widget="map-widget"`, from `dashMapFull` in
`internal/plugins/campaigns/dashboard_blocks.templ`. Loaded on sight after
`map_annotations.js`, `map_shapes.js` and `map_roads.js`, which draw their own
drawing types (the `Widgets` registration in `internal/app/routes.go`, ADR-063).

| Attribute | Meaning |
|---|---|
| `data-campaign-id` | Campaign ID (required) |
| `data-map-id` | Map to show; empty shows a prompt that links to the maps page |
| `data-height` | Height in pixels, default 250 |
| `data-show-drawings`, `data-show-tokens` | `"true"` also loads drawings or tokens |

## Data
Paths are relative to `/campaigns/:id`. The web routes are used because they also
work for visitors of a public campaign; `/api/v1` does not.
- `GET /maps/:mid/meta`: picture, size and the pins this viewer may see.
- `GET /maps/:mid/drawings` and `/tokens`: only with the matching flag. Failures are
  ignored.
- `GET /maps`: only when no map is set. The answer is not used beyond telling a
  failure from an unset map.
- The picture comes from `image_url` when the server sends one, else
  `/media/:image_id`. `image_url` is the players' copy of a map with a shadow or fog,
  so it must win. A map with no picture is a blank sheet.

## Gotchas
- Positions are percent from the top-left. The widget flips Y for Leaflet's
  bottom-left origin.
- It loads Leaflet and MarkerCluster itself; `base.templ` does not. Pins cluster above
  5.
- An ellipse is drawn as a circle sized from its width.
- A token's picture stays unseen until it loads. One that fails, because this reader
  may not open it or it is gone, leaves the letter a token without a picture has.
- `destroy()` removes the Leaflet map.
