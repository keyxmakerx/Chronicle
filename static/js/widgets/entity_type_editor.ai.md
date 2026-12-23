# entity_type_editor.js

The editor for a category's custom fields: label, type, section and order.

## Mount

`data-widget="entity-type-editor"`, loaded on sight. Mounted by `attributesTab` in the
entities plugin's `entity_type_customize_tab.templ` (Customize's Fields tab), with
`data-fields-only="true"` and `data-draft="true"`.

| Attribute | Meaning |
|---|---|
| `data-endpoint` | `PUT /campaigns/:id/entity-types/:etid` |
| `data-entity-type-id` | The category, for the Customizer's draft |
| `data-name`, `data-name-plural`, `data-icon`, `data-color` | Current values |
| `data-fields` | JSON array of the field definitions |
| `data-fields-only` | `"true"` hides the name, icon and colour. Nothing mounts the full mode |
| `data-draft` | `"true"` in the Customizer: there is no Save button here, and edits go into its draft |

## Rules and footguns

- Outside the draft it saves everything with one `PUT`: `{name, name_plural, icon,
  color, fields}`. Fields without a key or label are dropped first.
- **Editing a field's label changes its key**, which is made from the label on every
  keystroke.
- Without the draft, the name, icon and colour go back as they were at mount, so a
  rename made elsewhere meanwhile is overwritten.
- Field types: text, number, textarea, select, checkbox, URL, calendar date, climate,
  terrain.
