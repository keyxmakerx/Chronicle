# timeline_viz.js

The D3 chart of one time line, drawn in dashboard and entity-page blocks. It shows a zoomable ruler, event markers that gather into counted badges when crowded, range bars, era bands, entity swim lanes, connections, a filter box and a mini-map. The time line page itself uses the River (`timeline_river.js`).

## Mount

`data-widget="timeline-viz"` in `blocks.templ` (the embed and the bound entity-page block), loaded on sight by the timeline plugin's `Widgets` registration (ADR-063). It needs D3 v7 and loads `/static/vendor/d3.min.js` itself when D3 is missing.

| Attribute | Meaning |
|-----------|-------------|
| `data-api-url` | Required. `/campaigns/:id/timelines/:tid/data` |
| `data-timeline-color` | Accent colour, indigo by default. No mount passes it |
| `data-campaign-id`, `data-timeline-id`, `data-height`, `data-compact` | Passed by the mounts and parsed, but nothing reads them |

## Data

One response holds `timeline`, `groups` (lane membership by `entity_id`), `eras`, `connections` and `events`. Events without a usable `event_year` are dropped; a missing month or day counts as 1.

## How it works

- `_render()` builds the SVG and draws in order: era bands, grid, ruler ticks, events, connections, mini-map. `_onZoom()` redraws the ruler, grid, bands and connections and moves the events, which are rebuilt only when the zoom level changes.
- There are six zoom levels (`era`, `century`, `decade`, `year`, `month`, `day`), picked from the d3-zoom scale against `zoomThresholds`. Events cluster at `era` and `century`.
- Double-clicking empty space fills and opens `#standalone-event-modal` when the page has one.
