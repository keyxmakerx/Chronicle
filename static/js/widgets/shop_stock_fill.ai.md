# shop_stock_fill.js and shop_stock_gen.js

Fill the shelves: a Director's draft over a shop's stock list. They pick the
kind of shop, how many goods, how dear and from which sources, then pin, leave
out, edit or roll again. Nothing is saved until Keep.

## Pieces

- `shop_stock_gen.js` has no DOM. `ShopStockGen.run(opts)` returns
  `{goods, summary, stats}`, and the same seed gives the same draft.
- `shop_stock_fill.js` draws the sheet: `Chronicle.shopFill.open(host, cfg)`.
  `cfg.onKept` receives `{batch, relations, skipped, unpriced}` for the Undo
  line.
- `static/shop-goods/everyday.json` is the everyday list, priced in days of
  food.

## Calls

All under `/campaigns/:id`. Server side:
`internal/plugins/armory/shop_stock_service.go`.

| Call | For |
|---|---|
| `GET /armory/shops/:eid/fill-sources` | Items, system goods, the price of food. Director only |
| `GET /armory/shops/:eid/room` | The shop's kind |
| `GET /roll-tables` | A table to draw goods from |
| `POST /armory/shops/:eid/stock` | Keep: all or nothing. Director only |
| `POST /armory/shops/:eid/stock/undo` | Undo one Keep. Director only |
| `PUT /armory/food-price` | The price of a day's food. Director only |

## Rules and gotchas

- Prices set on a campaign's items and on system goods are used as they are.
  Only the everyday list scales, by the price of a day's food.
- A good with no known price has `price: null` and the note "Set a price". It
  is never given a made-up one.
- Rare finds (system goods, unpriced items, table lines, flagged everyday goods)
  are marked `today` and go on today's shelf.
- Keep makes a page for a good that has none, marked `entities.shop_good`. Such
  pages stay out of lists, search, Auto-link and sync until "Make it a full
  page".
- Undo removes that Keep's listings only. The pages stay and are reused.
- `render()` must stay safe to re-enter: clearing the sheet drops the focused
  field, and its blur fires a change that renders again.
