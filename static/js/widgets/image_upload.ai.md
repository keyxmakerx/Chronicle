# image_upload.js

Changes a page's picture: pick a file, upload it, set it on the page, and draw the
page again.

## Mount

`data-widget="image-upload"` on the "Change" chip's frame or on the empty placeholder.
Templates draw it only for someone who may change the picture. `page_header.js` presses
a hidden mount (`data-image-upload-for="<entity id>"`) for a game system's own sheet.

| Attribute | Meaning |
|-----------|---------|
| `data-endpoint` | `PUT /campaigns/:id/entities/:eid/image` |
| `data-upload-url` | `/media/upload` |
| `data-csrf-token` | Used only when the cookie holds none |

## How it works

1. JPEG, PNG, WebP or GIF, at most 10 MB. Anything else is refused in the amber bar.
2. `POST` to the upload address with `usage_type=entity_image`. The campaign and page
   ids are read from the endpoint, so the campaign's storage limit counts and a player
   may upload for the page they claimed.
3. `PUT {image_path: <media id>}` to the page.
4. The page reloads.

A refusal shows in the amber bar with "Try again" and leaves the current picture alone.
