# header_motion.js: the header's moving background

Mounts on `data-widget="header-motion"`. Two places render it:

- `Topbar()` in `internal/templates/layouts/app.templ`, when the campaign's
  header background is "moving". The element is a strip three bars long in the
  owner's two colours (`data-axis` "x" or "y"), and the widget slides it one bar
  length in a slow loop, moving only a transform.
- The site look's own bars and sign-in pages (`site_look.templ`,
  `site_doors.templ`). With `data-pan="1"` it drifts a picture there and back
  instead, since a picture has no seam to repeat.

Rules:

- The playback rate follows the shared `MotionRest` clock and pauses once that is
  still.
- It never plays under prefers-reduced-motion, `html[data-cz-reduce]` or
  `html[data-view-motion="calm"]`. `Chronicle.headerMotion.reduced()` is the one
  test for that.
- The Customize and Site look examples use the same slide,
  `Chronicle.headerMotion.drive`.
- After a Save the Customize page replaces `#topbar-bg` and mounts the widget
  again (`swapFrom` in `customize_look.js`), so `destroy` must cancel the
  animation and its wake hook.
