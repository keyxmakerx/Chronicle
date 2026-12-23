# relation_graph.js

The force-directed graph of a campaign's pages. Nodes are pages, coloured by category.
Edges are relations and @mentions. It draws the full page with filters, two dashboard
blocks, and the small graph around one page.

## Mount

`data-widget="relation-graph"`, loaded on sight. Mounted by
`internal/widgets/relations/graph.templ` (full page), `blockLocalGraph` in the entities
plugin's `show.templ`, and `dashboard_blocks.templ` in the campaigns plugin.

| Attribute | Meaning |
|---|---|
| `data-campaign-id`, `data-api-url` | The campaign; `/campaigns/:id/relations-graph` |
| `data-height` | Pixels, 500 by default |
| `data-show-filters` | `"true"` draws the filter bar |
| `data-entity-types` | JSON (`slug`, `name`, `icon`, `color`) for the Types filter |
| `data-focus-entity`, `data-hops` | Only the pages within `hops` steps of one page, 2 by default |

## Behaviour

- It asks the graph route again on every filter change, 300 ms after typing in the
  search. What the viewer may not see is left out by the server
  (`internal/widgets/relations/.ai.md`).
- D3 is not on every page. The first mount loads `/static/vendor/d3.min.js`, and other
  mounts wait for it.
- Clicking a node opens its page. Zoom, reset and PNG export are built in.
- Under Calm, Off or the device's reduce-motion setting the graph is drawn already
  settled.

## Footguns

- The marker ids `arrowhead` and `arrowhead-mention` are shared by every graph on the
  page.
- A filter change rebuilds the toolbar from its saved HTML, so its listeners are
  attached again after each load.
