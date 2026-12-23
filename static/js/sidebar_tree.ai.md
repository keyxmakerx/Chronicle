# sidebar_tree.js

Turns the flat page list in the sidebar's category panel into a tree that folds, sorted
list by list, with moves for lists kept by hand.

- The server draws the flat list (`SidebarEntityList`,
  `internal/plugins/entities/sidebar_list.templ`). `sidebar_drill.js` slides the panel
  open, and this script rebuilds the list as a tree after every htmx swap of it.
- `sidebar_row_menu.js` acts on rows through `Chronicle.sidebarTree`: `rename`,
  `refresh`, `step`, `canStep`, `listOrder`, `setOrder`.
- `chronicle:sidebar-tree` fires on `document` when the tree has been drawn.

## Rows

- A page is a link with `data-entity-id`. A folder is a `div` with `data-node-id`, from
  `sidebar_nodes`.
- A row's parent is `data-parent-node-id` (a folder), else `data-parent-id`. A row whose
  parent is not in the list becomes a top row.
- **An extra listing** (`data-place-key`, `page~parent`) is the same page shown under a
  second parent, with an "also here" label. It has no `data-entity-id`, never moves and
  is not counted. It is added from the page's own "Add a place" picker.
- Which rows are folded is kept in `localStorage`, per campaign.

## Order

- Each list has its own order: `az`, `hand` or `new`. The top level reads
  `data-root-order`, a folder or page reads `data-child-order` on its row.
- `sortChildren` puts pinned pages first, then folders, then pages. A pinned page never
  moves and is never stepped over.
- In a list kept by hand, someone who may edit gets up and down arrows and Alt+Up/Down.
  A folder steps among folders and a page among pages.
- `stepRow` moves the neighbour round the row, because taking the focused row out of the
  page would lose its focus. Saves are queued, so quick clicks land in order.
- Dragging does the same between siblings of one kind. Dropping on a folder files the
  row inside it, whatever the list's order.
- Touch uses the arrows and the row menu, since a long press opens the menu.
- A save that fails says so and draws the saved order again.

## Loading more

The first answer holds 50 pages. A "Load more" row fetches the next page when it scrolls
into view or is pressed, and the tree is built again from all rows.

## Routes it calls

Under `/campaigns/:id`:

| Route | For |
|---|---|
| `PUT /sidebar-order` | A list's order, `{kind, id, mode}` |
| `PUT /sidebar-order/move` | One step or drop, `{kind, id, next_to, after}` |
| `PUT /entities/:eid/reorder`, `PUT /sidebar-nodes/:nid/reorder` | A drop onto a folder |
| `PUT /entities/:eid/metadata`, `PUT /sidebar-nodes/:nid` | Renaming |

"Pin to top" in the row menu is `PUT /sidebar-pins`, for the owner and co-DMs only
(`data-can-pin` on the tree).
