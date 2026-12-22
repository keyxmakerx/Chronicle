# entity_posts.js

## Purpose

Entity "posts" (sub-notes): named, collapsible content sections shown below an
entity's main entry. Scribes can create, rename, edit (rich text), toggle
private, delete and drag-reorder them; players see the visible ones.

## Mount

`data-widget="entity-posts"`, loaded on sight from
`coreWidgets` in `internal/app/routes.go` (ADR-063). Mounted by `blockPosts` in `plugins/entities/show.templ`.

| Attribute | Meaning |
|---|---|
| `data-endpoint` | `/campaigns/:id/entities/:eid/posts` |
| `data-entity-id`, `data-campaign-id` | IDs |
| `data-editable` | Set when the viewer is Scribe or above |

## Data it calls

All in `routes_snapshot.txt` (posts widget routes; reads are public-capable,
writes need Scribe):

- `GET <endpoint>`; the text editor reads `GET <endpoint>/:pid`
- `POST <endpoint>` (`{name, isPrivate}`), `PUT <endpoint>/:pid`,
  `DELETE <endpoint>/:pid`
- `PUT <endpoint>/reorder` (`{postIds}`)

## Composition

An open post a writer may edit holds a child `data-widget="editor"` (endpoint
`<endpoint>/:pid`), made once per post and moved back into place on every
redraw, so folding or renaming never drops words being typed. A reader sees
the post's HTML, or a read-only editor when a post has a document but no HTML.
If `Chronicle.hydrateNoteLinks` exists it is applied to the mount.

A private post's card carries `data-dm-only` and its lock badge `cb-dm`, so a
Director in player view sees it folded away; the heading and count carry the
shared `cb-head` and `cb-count` classes the page looks style.

## Events

None emitted or listened to beyond DOM clicks and native drag events.
A document click listener closes the per-post menu; `destroy()` removes it and
the note-link hydration.

## Gotchas

- Post HTML (`entryHtml`) is inserted unescaped, so it must be sanitised
  server-side.
- A failed reorder puts the old order back and says so.
