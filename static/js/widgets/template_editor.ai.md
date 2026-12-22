# template_editor.js

The older drag-and-drop editor for a category's page layout. **Nothing mounts it.**
It is still registered on sight (`coreWidgets` in `internal/app/routes.go`), but the
two templates that hold it, `TemplateEditorPage` and `EntityTypeConfigPage`, are never
rendered: their routes redirect to the category's page layout in the Customizer
(`customize_page_editor.js`).

- `internal/plugins/entities/entity_page_block_guard_test.go` reads this file and
  checks that it asks for `block-types?context=template`.
- Layouts keep the shape it edits: `rows`, each with `columns` (`width` out of 12),
  each with `blocks` (`id`, `type`, `config`). Container blocks (`two_column`,
  `three_column`, `tabs`, `section`) hold sub-blocks inside `config`, one level deep.
- A row with `kind: "tiles"` is shown as a note and saved untouched.
- Keys starting with `_` are screen state and are dropped on save.
