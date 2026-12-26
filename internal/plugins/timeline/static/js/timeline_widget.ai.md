# timeline_widget.js

Adds a preview button beside each time line link on a summary card. Clicking it opens a small popup with the first five events; everything else happens on the time line page.

## Mount

`data-widget="timeline-widget"`, loaded on sight by the timeline plugin's `Widgets` registration (ADR-063). Mounted from `blocks.templ` (when no time line is bound), `internal/plugins/entities/category_blocks.templ` and `internal/plugins/campaigns/dashboard_blocks.templ`.

The widget does not render the list. The mount holds an `hx-get` of `/campaigns/:id/timelines/preview?limit=N`, and that server-side `limit` sets the length. The script stores `data-campaign-id` and `data-limit` but does not use them.

## How it works

- A `MutationObserver` watches the mount for `a[href*="/timelines/"]` links, which arrive with the HTMX swap, and puts a button after each. Any such link added to the card later gets one too.
- The popup reads `events[].name` and `events[].display_date` from `<link href>/data`.
- One popup exists at a time. It is centred on the mount, so the script forces `position: relative` there.
- `destroy()` disconnects the observer. The widget emits no events.
