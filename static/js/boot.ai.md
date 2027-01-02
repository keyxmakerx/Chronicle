# boot.js

Creates `window.Chronicle`, mounts widgets, and holds what every page needs: CSRF,
htmx settings and guards, unsaved changes, and the shared helpers. The comments in
the file explain each part; this is the map.

## Widgets

- `Chronicle.register(name, {init(el, config), destroy(el), update})` registers one.
  Only `init` is required. `page_live.js` calls `update` when a live refresh brings
  the same mount again.
- Every `[data-widget]` element is mounted once: at load, after
  `htmx:afterSettle`, and on `htmx:historyRestore`. `destroy` runs on
  `htmx:beforeSwap`, and for widgets Back or Forward removed.
- **Config comes from the mount's `data-*` attributes**, in camelCase. `"true"`,
  `"false"` and anything that reads as a number are converted, so an id made only of
  digits arrives as a number.
- **Scripts load on sight (ADR-063).** A mount whose widget is not registered gets
  its scripts from `#chronicle-widget-scripts`, built by `buildWidgetManifest`
  (`internal/app/plugins.go`). Only `/static/` files and the installed game system's
  own may load this way. A mount no list knows logs one console warning.
- `Chronicle.widgetReady(name)` waits for another widget's scripts,
  `Chronicle.widgetExtras(name)` for what a game system adds to one.
- `Chronicle.firstPaint(el)` hands over the content the page sent with a mount (once,
  then it is gone). A widget that draws it calls `Chronicle.drawn(el)`, or its frame
  stays unseen until the 1.5 s wait runs out.
- A mount holding Alpine markup renders with `x-data x-ignore`, and its `init` calls
  `Chronicle.startAlpine(el)`.
- `Chronicle.dice`, `Chronicle.tokenMaker` and `Chronicle.heroStage` are stubs that
  load their files on first use.

## htmx

- **Hardened:** same-origin requests only, no `<script>` in swapped content, no
  `eval` (so no `hx-on`), no pages cached in `localStorage`.
- The CSRF token goes on every htmx request. The cookie is
  `__Host-chronicle_csrf` over HTTPS and `chronicle_csrf` over HTTP.
- `body.is-loading` drives the progress bar while a request is out.
- A 403 with `HX-Trigger: reauth-required` opens the password box and is sent again
  once confirmed. `hx-confirm` asks at the button (`Chronicle.askHere`).
- A page from another build (`X-Chronicle-Build`) loads in full, so new markup never
  runs on old scripts. So does a boosted answer with no `#main-content`.
- The page scrolls inside `#main-content`. A boosted page opens at the top, and Back
  restores the offset kept in `sessionStorage`.
- A lazy slot marked `data-drop-if-empty` removes its whole `[data-block]` when the
  answer is empty.

## Unsaved changes

- `Chronicle.markDirty(id, {carried})`, `markClean(id)`, `isDirty({refresh})` and
  `discardChanges()`. `carried` means the source brings its words through a refresh
  itself, so only closing or reloading asks.
- A form with `data-track-changes="<id>"` marks itself.
- A boosted link or GET form is held while something is unsaved, and asks on the
  dirty form (`Chronicle.askSlip`). With no such form on screen the page loads in
  full, so the browser's own prompt asks.

## Helpers

| Function | What it does |
|----------|--------------|
| `escapeHtml(str)`, `escapeAttr(str)` | The same function: escapes for text or an attribute |
| `apiFetch(url, opts)` | `fetch` with JSON, CSRF and cookies. In an outside app's frame a `/campaigns/…` address goes to `/api/notes-app/campaigns/…` with the frame's token |
| `apiAction(url, opts)` | `apiFetch` for a button: resolves with the JSON, rejects with the server's message, handles the password box |
| `getCsrf()`, `gmTerm()` | The token; the campaign's word for its GM, escaped |
| `go(url)` | Goes to a Chronicle address; in an outside app's frame `Chronicle.embed.go` decides |
| `backCloses(name, close)` | On phones and touch tablets, makes Back close an open sheet. Returns `release()`, to call when it closes by itself |
| `cameFrom()` | The page this one was reached from. Boosted links leave `document.referrer` behind |
| `signingOut` | True from pressing Log out until someone types again. Log out also clears the unsaved recap words this tab keeps, so nothing puts more by meanwhile |
| `sameReader()` | Whether the browser is still signed in as the page's reader. `chronicle:reader-changed` fires on `document` when not |
| `localWords(campaignId, entityId)`, `localName(words, text)` | A page's local names for words |

`Chronicle.embed` (`{token, go}`) is set by `notes_embed.js` and absent on the site.
`chronicle:navigated` fires on `window` when a boosted link has pushed its address,
after the sidebar's active row is updated. Validation messages show as
`.field-error` below an invalid field.

Tests: `test/js/boot_*_browser.test.mjs`.
