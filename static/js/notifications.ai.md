# notifications.js

Toasts: `Chronicle.notify(message, type, opts)`. It also turns server `HX-Trigger`
events and failed htmx requests into toasts, and holds `Chronicle.holdForUndo`. The
notification inbox at `/notifications` belongs to the sessions plugin.

`layouts/base.templ` loads it before `boot.js` and Alpine, so it creates
`window.Chronicle` when needed.

## Chronicle.notify

| Argument | Meaning |
|---|---|
| `type` | `success`, `error`, `info` or `warning`; `info` when missing or unknown |
| `opts.duration` | Milliseconds, 3000 by default. `0` keeps it until closed. **An error stays until closed** unless a duration is given |
| `opts.undo` | Adds Undo, which calls it and closes the toast |
| `opts.action` | A button `{label, onClick(button)}` or link `{label, href}` after the text |
| `opts.forReader` | Takes the toast away when the browser is signed out or signed in as someone else. Use it when the toast holds the reader's own words |

- The message is always text, never HTML.
- A repeat of a toast still on screen adds a `×N` badge and restarts the timer. A
  toast with its own button is never merged, or the second Undo would be lost.
- Toasts stand at the bottom centre, in a live region. While a modal dialog is open
  they move into it (`Chronicle.layerHost`), because everything outside is inert.

## Chronicle.holdForUndo

`holdForUndo({message, hide, restore, commit})` is the pattern for deleting one thing
without asking. The thing leaves the page at once and Undo shows for eight seconds.
`commit` runs once when that ends, or as the page closes, unless Undo was pressed.

## Events it listens to

| Event | Effect |
|---|---|
| `chronicle:notify` | `{message, type, duration}` becomes a toast. A server sends it as `HX-Trigger: {"chronicle:notify": {...}}` |
| `htmx:responseError` | A plain message by status. Skipped when the answer carries `chronicle:notify`, or asks for the password (`Chronicle.isReauthResponse`) |
| `htmx:sendError` | "Connection error", 6 s |

A failed `fetch` shows nothing by itself.
