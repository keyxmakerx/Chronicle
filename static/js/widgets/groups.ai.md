# groups.js

The Owner's screen for campaign groups: create, rename and delete them, and add or
remove members. A group can be given access to a page (`permissions.js`).

`data-widget="groups"`, loaded on sight, drawn by `groups.templ` in the campaigns plugin
(`GET /campaigns/:id/groups/manage`), which the People page links to.

| Attribute | Meaning |
|---|---|
| `data-campaign-id` | As named |
| `data-groups-endpoint` | `/campaigns/:id/groups` |
| `data-members-json` | The campaign's members (`user_id`, `display_name`, `email`, `role`) for the add-member list |

- Every route it calls is Owner only.
- The add-member list leaves out people already in the group. It works from the members
  the page was drawn with, so someone who joined since is missing until a reload.
- A cleared description is sent as `null` on rename and left out on create.
- The API gives a group member's role as a number. The name shown comes from
  `data-members-json`.
- Delete asks at the button (`Chronicle.askHere`).
