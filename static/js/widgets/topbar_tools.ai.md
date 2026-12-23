# topbar_tools.js

The Tools tab on a phone's top bar, and the shelf it opens. `topbarToolsTab()`
(`internal/templates/layouts/topbar_tools.templ`) draws it only when
`topbarShowsToolsShelf` holds: two or more of the AI, the Customize brush, the Table,
the DM Screen, the eye, the bell and the Store.

- **Who has which tool is decided once**, in
  `internal/templates/layouts/topbar_tools.go`. The bar and the shelf both read it, so
  the shelf never lists a tool the bar would not draw.
- A member's AI starts hidden until its plugin allows it, so it does not count towards
  the shelf. Its entry shows when the real one does.
- The brush's entry is drawn even while its owner has put the brush away, and hides
  until it is back (`chronicle:brush` refreshes the shelf).
- **The real buttons stay in the page.** Under 768 px `phone_shell.css` hides them with
  `visibility`, never `display: none` on their hosts, because the AI bubble, the bell's
  list and the Table hang inside them. An entry presses the real button, so the tool
  opens as it does from the bar.
- Counts are mirrored from the real badges, and the tab shows their sum.
- "Choose what stays on the bar" keeps up to two tools, per browser
  (`chronicle-topbar-kept` in `localStorage`).
- The shelf closes on a tap outside, on Escape (focus goes to the tab), on a boosted
  navigation, and when the window grows past a phone.

Tests: `test/js/topbar_tools.test.mjs`,
`internal/templates/layouts/topbar_tools_test.go` (who sees which entry),
`test/live/shell_phone.spec.mjs`.
