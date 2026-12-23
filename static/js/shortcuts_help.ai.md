# shortcuts_help.js

The "?" overlay that lists the app's keyboard shortcuts. It binds none of them, so
**when a shortcut is added, removed or changed, edit the `shortcuts` array here
too.** Nothing derives it.

- `?` toggles it, except while typing in a field. Escape, Close or a click on the
  backdrop closes it.
- The command palette opens it by sending a `keydown` with `key: '?'` to `document`,
  so that path must keep working.

| Shown | Bound in |
|---|---|
| Mod+K | `search_modal.js`, which opens the top bar's search in a campaign and the modal elsewhere |
| Mod+Shift+P | `command_palette.js` |
| Mod+N, Mod+E, Mod+S | `keyboard_shortcuts.js` |
| Mod+Shift+N | `quick_capture.js` |
| T, R | `internal/plugins/rolls/static/js/table.js` |
| `/` in the editor | `widgets/editor_slash.js` |
| Mod+Shift+S | `widgets/editor_secret.js` |

`/` on a Manage page presses its Find button (`keyboard_shortcuts.js`); the overlay
does not list it. The overlay does not hold focus and does not give it back on close.
