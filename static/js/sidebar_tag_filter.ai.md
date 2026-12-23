# sidebar_tag_filter.js

The tag filter in the sidebar's category panel: an icon in the search box opens a
list of the campaign's tags and the member's saved filters.

- `injectTagFilter()` adds it to `#sidebar-cat-content .nav-drill-search` after htmx
  brings the panel in.
- Picking tags rewrites the search box's `hx-get` with `&tags=slug1,slug2` and asks
  again. A page must carry **all** picked tags.
- The entities plugin answers it (`SearchAPI`, `tagFilterClause`). A GM-only tag
  matches nothing for anyone without DM access, just like a tag that does not exist,
  so guessing its name never tells which pages carry it.
- "Save as filter" keeps the picked tags under a name (`/saved-filters`, one member's
  own). Only a member's page asks for them (`html[data-campaign-member]`).
  Right-clicking one deletes it, with Undo.
- Tags are fetched once per page load.
