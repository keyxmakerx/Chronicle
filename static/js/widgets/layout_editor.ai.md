# layout_editor.js

A drag-and-drop editor for dashboard and page layouts. The Customizer's
`customize_page_editor.js` does this work everywhere a link leads. What still mounts
this one is `EntityTypeCustomizeFragmentTmpl` (`entity_type_config.templ`), for the
owner's unlinked `GET /campaigns/:id/entity-types/:etid/customize`: a category's
dashboard, with no feature flags.

## Mount

| Attribute | Meaning |
|-----------|---------|
| `data-endpoint` | Where the layout is read (GET), saved (PUT) and reset (DELETE) |
| `data-campaign-id`, `data-csrf-token` | As named |
| `data-context` | `dashboard` or `template`: which blocks the palette offers |
| `data-scope` | `category` on a category dashboard, which adds the blocks only a category page can draw |
| `data-layout` | The starting layout; without it the endpoint is read |
| `data-fields` | The category's fields, for the previews |
| `data-role` | Which role's dashboard is edited (`?role=` on the endpoint) |
| `data-features` | Comma-separated flags: `containers`, `visibility`, `height`, `presets`, `preview`, `roles` |

With `roles`, the widget listens for a `role-change` event on its element.

## Rules

- The palette comes from `GET /campaigns/:id/entity-types/block-types?context=`
  (`dashboard`, `category` or `template`). `FALLBACK_DASHBOARD_BLOCKS` and
  `FALLBACK_TEMPLATE_BLOCKS` stand in only when that fails, under the registry's own
  names; `block_pictures_test.go` in the entities plugin pins them.
- A block with `config_fields` gets a settings dialog built from them: `number`,
  `text`, `textarea`, `select`, `entity_type`, `map`.
- A row with `kind: "tiles"` is shown as a note and saved untouched.
- Ctrl+S or Cmd+S saves.

The server's side is `block_registry.go` and `block_registry_core.go` in the entities
plugin. Tests: `test/js/layout_editor_save.test.mjs`,
`test/js/layout_editor_entity_type_picker.test.mjs`.
