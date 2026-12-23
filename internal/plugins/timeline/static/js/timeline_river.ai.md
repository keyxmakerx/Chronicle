# timeline_river.js

The time line page's River view: one line through history that drags, zooms and coasts. Events are beads on it, durations are curves off it, cause and effect are arcs under it, and the calendar's own month folds down below. Styles: `../css/timeline_river.css`, scoped to `.tlr`.

## Mount

`data-widget="timeline-river"` in `timelineShowContent` (`timeline.templ`), loaded on sight by the timeline plugin's `Widgets` registration. That registration loads `calendar_view.js` first, because the River uses its `Chronicle.calendarDate`. The page also links `calendar-view.css` for the folded month.

| Attribute | Meaning |
|---|---|
| `data-campaign-id` | Campaign id, for links and the calendar calls |
| `data-api-url` | `/campaigns/:id/timelines/:tid/data` |
| `data-calendar-id` | Only when the time line follows a calendar. Turns on real calendar dates, Today and the month fold |

The page's `?event=<source>:<id>` (for example `calendar:<event id>`) opens that event when it is on this line. The calendar page's time line block links here that way.

## Data it calls

- `GET /campaigns/:id/timelines/:tid/data`: `events`, `eras` (owner and co-DMs only), `connections`. The server has already filtered them for this viewer; draw only what arrives.
- `GET /campaigns/:id/calendars/:calid`: months, weekdays and today.
- `GET /campaigns/:id/calendars/:calid/events?year=&month=`: the folded month's events, cached per month.

## Rules and footguns

- A date becomes a fractional year through `Chronicle.calendarDate`, so days land where the calendar puts them. Without a calendar, a year is twelve thirty-day months.
- An event's kind is its free-text category, "Event" when empty. Its colour is the link's `color_override` or the next `--tlr-k0` to `--tlr-k7`, in the order kinds first appear.
- Colours from data go into a style attribute, so only plain hex passes.
- boot.js shares one implementation across mounts, so state is kept per mount, and gradient and mask ids are random per mount.
- The line's gradient is set in pixels on every draw, so the blend at today and the edge fades hold still while the line moves.
- The month fold builds the calendar page's own markup (`.cal-v5 .cal`) and asks `calendarDate` which events fall on each day.
- Nothing closes by accident: only Close, Escape (last opened first) or clicking the open event again.
- Motion is read from `html[data-motion]` on every frame: Full eases and coasts, Calm drops travel, Off jumps.
- Hover names follow the owner's choice in `html[data-cz-tlpop="corner"]`: a small card, or a fading corner.
- The document listeners (`/`, Escape, arrows, pointerdown) and the ResizeObserver are removed in `destroy()`. The widget emits no events.
