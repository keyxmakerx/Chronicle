# Player-eyes crawl

Proves that hidden things stay hidden. `run.mjs` registers an owner, two players
and a scribe on a scratch server and fills one campaign. Everything a viewer must
not see carries its own marker text. It then asks for every campaign GET route
(from `internal/wire/routes_snapshot.txt`), as a page, as JSON and as an HTMX
fragment, for each viewer, signed-out visitors included, and fails if a marker
comes back. Each viewer also holds a live connection open while the owner edits
hidden things.

Each of them also allows building from an outside app once, and the walk asks the
`/api/notes-app/` routes with that grant and no cookie.

`talk.mjs` runs last: it starts a talk with the hidden NPC and asks for it as each
viewer. The numbers, what moves the NPC and its page stay the Director's. It also
asks for a pause: a player's talk and roll must be the same before and after.

Two checks keep a clean result honest: the owner must see every marker, and every
viewer must see the text that is meant to be seen. A walk that cannot see what it
should is called blind and fails.

```
make player-crawl CRAWL_BASE=http://localhost:8080   # scratch server only
```

For each new access bug, add a seed in `seed.mjs` before you fix it: one
`m('KEY', 'what it is')`. Things a Scribe may see by design pass `{ scribe: true }`.
