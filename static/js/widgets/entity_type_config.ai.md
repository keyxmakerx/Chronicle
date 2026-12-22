# entity_type_config.js

A list for reordering, hiding and recolouring the sidebar's categories. **Nothing
mounts it.** `layouts/base.templ` loads the script on every page and it registers
`entity-type-config`, but no template holds that widget. The Customizer does this
work.
