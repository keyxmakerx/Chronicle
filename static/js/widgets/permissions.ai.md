# permissions.js

Who can see a page: the Everyone, GM only or Custom choice and, in Custom, a grant per
role, member and group. It also shows, read only, the access that tags give, so the
Owner sees when a tag has widened a page.

## Mount

`data-widget="permissions"`, loaded on sight. Its routes answer only the Owner and
members with DM access.

One place mounts it: the page's corner (`effectiveVisibilityBadge`,
`visibility_glance.templ`), with `data-layout="corner"`, `data-endpoint` and
`data-editable`. The server-drawn chip is the trigger, and the editor unfolds from it.
The New page form doesn't mount it: it says who sees a new page in one sentence.

- Without `data-layout` it is a card sliding in from the right edge.
- `data-editable` must be `"true"` to save.
- `data-category-dm-only="true"` makes the corner chip read GM only whatever the
  page's own choice, because its category already hides it.

## Data

- `GET <endpoint>`: `visibility`, `is_private`, `members`, `groups`, `permissions`,
  `tag_grants`.
- `PUT <endpoint>`: `{visibility, is_private, permissions: [{subject_type, subject_id,
  permission}]}`, where `subject_type` is `role`, `user` or `group`. A new save aborts
  one still in flight.

## Footguns

- **A failed load must never look like "Everyone".** `loadFailed` is checked before
  `getMode()`, because the defaults read as Everyone.
- Role grants use the role's number, and `ROLE_OWNER` (3) must match Go. Owners are
  listed apart and cannot be restricted.
- The corner editor asks before it closes on an unsaved change (`Chronicle.askSlip`).
- Styles are the `.perm-*` rules in `static/css/input.css`.
