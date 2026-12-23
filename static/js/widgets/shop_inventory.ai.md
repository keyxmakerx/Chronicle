# shop_inventory.js

The list of goods on a shop's page: price, quantity, in stock or not. Scribes
add existing pages or make a new item page on the spot, and it shows recent
transactions.

## Mount

`data-widget="shop_inventory"` (underscore, unlike most widget names). It loads
on sight with `shop_stock_gen.js` and `shop_stock_fill.js` (`coreWidgets` in
`internal/app/routes.go`). `plugins/entities/show.templ` mounts it for the
`shop_inventory` block, next to the shop room. Its `.shop-inv*` styles live in
`static/css/input.css`.

| Attribute | Meaning |
|---|---|
| `data-relations-endpoint` | `/campaigns/:id/entities/:eid/relations` |
| `data-entity-search-endpoint` | `/campaigns/:id/entities/search` |
| `data-quick-create-endpoint` | `/campaigns/:id/entities/quick-create` |
| `data-campaign-url` | `/campaigns/:id`, base for armory calls |
| `data-editable` | Set for Scribe or above |
| `data-director` | Set for the Director (Owner or co-DM): Fill the shelves, the Shop good tag, and the Kept line with Undo |
| `data-owner` | Set for the campaign Owner, who sets the places on today's shelf |
| `data-csrf-token` | Unused; `apiFetch` attaches the header |

These attributes only choose what is drawn. The routes check the role again.

## Data it calls

- `GET <relations>`; keeps only `relationType === 'sells'`. Field names match
  `widgets/relations/model.go`.
- `POST <relations>` with `{targetEntityId, relationType: 'sells',
  reverseRelationType: 'sold by', metadata: {price, quantity, in_stock}}`.
- `PUT <relations>/:rid/metadata`, `DELETE <relations>/:rid`.
- `GET <search>?q=`, `POST <quick-create>`, and the page types at the
  quick-create URL with `/quick-create` replaced by `/types`.
- `GET <campaign-url>/armory/transactions?shop=<eid>&per_page=20`. The entity id
  is parsed from the relations URL.
- `GET <campaign-url>/armory/shops/<eid>/today`, and `PUT` of `{spots}` from the
  Owner's places field. When the read fails (armory off), every good shows.
- `POST <campaign-url>/armory/shops/<eid>/stock/undo` for the Kept line. Filling
  the shelves is in `shop_stock_fill.ai.md`.

## Gotchas

- A good's data lives in the relation's `metadata`: `price`, `quantity`,
  `in_stock`, and `today: true` for one that only turns up on today's shelf. A
  custom good with no page stores its name there too.
- A reader's list waits for today's shelf and hides goods that are not out
  today. Editors see every good, with a note saying which.
- A failed load shows an error with Try again, never the empty "no items" state.
- A good with no price is flagged "Set a price" for editors; the server refuses
  to sell it until one is set.
