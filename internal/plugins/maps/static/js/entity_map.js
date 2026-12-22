/**
 * Entity Map widget
 *
 * Mounted where a page shows a map or a handout's "Open map" button. It does
 * nothing itself: its place in the widget script list is what loads the map
 * viewer and map_focus.js, which the mount's inline handlers open.
 */
(function () {
  'use strict';

  Chronicle.register('entity-map', { init: function () {} });
})();
