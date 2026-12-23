# header_sky.js: the header's Sky background

Mounts on `data-widget="header-sky"`, rendered by `Topbar()` in
`internal/templates/layouts/app.templ` when the header background is "sky" and
the viewer may see a campaign calendar. It loads with the sky's scripts, only on
pages that show it (ADR-063).

- It reads that calendar, the day's events and the day's own weather, then paints
  with `SkyPane.Scene` (`sky_pane.js`), so it matches the sky over the calendar's
  month. Slow devices get the basic sky.
- The canvas fades in over still night colours the server puts behind it. With no
  calendar, or when a read fails, those colours are all there is.
- The painter's canvas sits behind this one's own and is lent to a sky pane on the
  same page (`glYields`).
- Time is the shared `MotionRest` clock: full rate while something visibly moves,
  12 frames a second while only clouds drift, none while still, hidden or out of
  sight.
- Under prefers-reduced-motion, `html[data-cz-reduce]` or
  `html[data-view-motion="calm"]` it paints once and holds.
- The header outlives boosted navigation, so on a wake it reads the calendar again
  once the last read is over five minutes old.
- `Chronicle.headerSky.mount(el, {campaignId, calendarId, still})` draws the same
  sky in the Customize page's example header and a shop's window. Inside an SVG the
  picture is copied in, because browsers place stacked elements there unreliably.
- The Customize page mounts it again after a Save, so `destroy` must stop its
  frames and remove its wake hook.
