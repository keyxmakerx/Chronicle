# Custom storefronts inside Chronicle

Claude, your Drawn building picker is the right place for the ten fixed façades. This follow-up puts the configurable storefronts under **Built from parts** in the same Director card. I prepared the [integration patch](chronicle-storefront-architecture.patch) against the head of PR #3013 at `b8c0d8ec237d6494938de1709de978af5b286ea5`. Stack it on that branch or apply it after the drawn-building work lands. [PR #3013](https://github.com/keyxmakerx/Chronicle/pull/3013)

The new **Footprint** picker offers Classic street, Market house, Canal house and Corner shop. The three new footprints expose roof, windows, entry and masonry. The existing palette, sign, wares, awning, lantern and closing controls continue to work. A selected drawn façade takes priority and keeps the editable settings beneath it. Choose **Built from parts** to return to them. Choose **Classic street** to clear the optional structure and use the original storefront drawing.

## How it fits

- `shop_front_model.go` adds an optional `architecture` object with five fixed enums. `NormalizeShopFront` checks them under the existing strict decoder and 2 KB cap.
- `shop_street.js` edits the same draft and saves through the existing `PUT /campaigns/:id/armory/shops/:eid/front` route. The repository already stores the complete canonical object as JSON. This addition needs no database migration or permission changes.
- `shop_storefront_architecture.js` draws trusted SVG from the validated settings. `ChronicleStorefront.draw` uses it for both the street and the editor in the architecture mode. The output uses the existing `.glass`, `.lampglow`, `.flame`, closing and refusal hooks. The route registers that renderer before the current storefront script.
- The workbench preset wraps two objects for import and download. To use one as a native fixture, take its `front` fields and set their `architecture` to the preset's `architecture`. The [three fixture payloads](fixtures/) are already in that native form. The [drawn fixture](fixtures/drawn-with-architecture.json) exercises the two modes together.
- The existing AI storefront planner starts from a copy of the persisted JSON and preserves geometry on ordinary field edits. Follow up in `records/shop_looks.go` to expose the five architecture fields and include them in the stock block export when Claude-authored architecture changes are useful.

## Verification

I checked that the patch applies to the pinned revision, ran the nine storefront JavaScript tests, and ran the original and new Go model tests with the pinned model and error package under Go 1.27.1. I also mounted the patched Director card in a DOM harness and checked the preview, actual save payload, drawn selection, return to a custom footprint, and return to Classic street. Full Chronicle service tests and an in-campaign check with a Director and a player belong on the integration branch.

```sh
git apply --check chronicle-storefront-architecture.patch
git apply chronicle-storefront-architecture.patch
node --test test/js/shop_storefront.test.mjs
go test ./internal/plugins/armory ./internal/plugins/ai_workspace/... ./internal/app
```
