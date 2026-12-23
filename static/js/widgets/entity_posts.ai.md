# entity_posts.js

A page's posts: named, foldable sections below its main text. Scribes create, rename,
edit, delete and reorder them. The server's rules are in
`internal/widgets/posts/.ai.md`.

## Mount

`data-widget="entity-posts"`, loaded on sight, drawn by `blockPosts` in the entities
plugin's `show.templ`.

| Attribute | Meaning |
|---|---|
| `data-endpoint` | `/campaigns/:id/entities/:eid/posts` |
| `data-entity-id`, `data-campaign-id` | As named |
| `data-editable` | `"true"` for Scribe and up |
| `data-can-hide` | `"true"` for someone who may make a post GM-only |

## Rules and footguns

- An open post holds a child `editor` widget on `<endpoint>/:pid`. It is made once per
  post and moved back into place on every redraw, so folding or renaming never drops
  words being typed.
- **Post HTML goes in as it comes**, so it must be sanitised on the server.
- A delete shows Undo and is sent when that runs out. A reorder that fails puts the old
  order back and says so.
- A GM-only post's card carries `data-dm-only`, so "view as player" folds it away. The
  heading, count and lock use the shared `cb-head`, `cb-count` and `cb-dm` classes the
  page looks style.
