# put_on_page.js

The "Put on a page" chooser. A `[data-put-block="<block type>"]` button inside an
element with `data-widget="put-on-page"` and `data-campaign-id` opens a list of the
campaign's categories. Choosing one adds the block at the end of that category's page
layouts.

- **Owner only.** The routes check it, and a caller draws the button only for the
  owner.
- It asks `GET /campaigns/:id/entity-types/placement?block=` for the categories. The
  server decides the suggested one, puts it first, and says which already hold the
  block. No category rule lives here.
- It writes `POST /campaigns/:id/entity-types/:etid/layout/blocks` with `{type}`. The
  answer is `added` or `already_there`, and the toast says which.
- Three categories show, then "Another category…" for the rest.
- `NOUN` holds the words for each block; add one there for a new block.
- The Game & features page (`extensions_hub.templ`) and the DM Screen
  (`homebrew_drawer.js`) use it.

The pure helpers are on `window.PutOnPage`. Test: `test/js/put_on_page.test.mjs`.
