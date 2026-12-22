/**
 * Entity Map widget
 *
 * Draws the preview of a hex map that has no picture, from the hexes this
 * viewer may see. For Scribe+ it also handles entity-map-pick and
 * entity-map-change buttons (PUT /campaigns/:id/entities/:eid/map, then a
 * reload); no template renders those buttons, since the block picks a map
 * through map_block_picker.js. Opening the framed preview is not handled here:
 * it carries its own inline handler (see map_focus.js).
 *
 * Mount: data-widget="entity-map" with data-entity-id, data-campaign-id,
 * data-map-id, data-is-scribe.
 */
(function () {
  'use strict';

  var scriptLoads = {};
  function loadScript(src) {
    if (!src) return Promise.reject(new Error('missing script url'));
    if (!scriptLoads[src]) {
      scriptLoads[src] = new Promise(function (resolve, reject) {
        var s = document.createElement('script');
        s.src = src;
        s.onload = function () { resolve(); };
        s.onerror = function () { delete scriptLoads[src]; reject(new Error('failed to load ' + src)); };
        document.head.appendChild(s);
      });
    }
    return scriptLoads[src];
  }

  // hexPictureData turns the hex read into the picture's data, cut to the
  // painted area. Rows move by an even count so odd rows keep their offset.
  // Null when nothing is painted.
  function hexPictureData(view) {
    if (!view || view.hidden || !Array.isArray(view.cells)) return null;
    var cells = view.cells.filter(function (c) { return c && (c.terrain || c.road || c.river || c.trail || c.name); });
    if (!cells.length) return null;
    var minC = Infinity, minR = Infinity, maxC = -Infinity, maxR = -Infinity;
    cells.forEach(function (c) {
      minC = Math.min(minC, c.col); maxC = Math.max(maxC, c.col);
      minR = Math.min(minR, c.row); maxR = Math.max(maxR, c.row);
    });
    var dr = minR - (((minR % 2) + 2) % 2);
    var byKey = {};
    cells.forEach(function (c) {
      var col = c.col - minC, row = c.row - dr;
      byKey[col + ',' + row] = { col: col, row: row, terrain: c.terrain || '', road: c.road || 0, river: c.river || 0, trail: c.trail || 0, name: c.name || '' };
    });
    return { cols: maxC - minC + 1, rows: maxR - dr + 1, art: view.art || 'detailed', update: false, before: byKey, after: byKey, ring: [] };
  }

  function drawHexPreview(root) {
    var cv = root.querySelector('canvas[data-hexes-url]');
    if (!cv) return;
    var d = cv.dataset;
    loadScript(d.hexLookSrc)
      .then(function () { return loadScript(d.hexArtSrc); })
      .then(function () { return loadScript(d.hexPreviewSrc); })
      .then(function () { return fetch(d.hexesUrl, { credentials: 'same-origin', headers: { Accept: 'application/json' } }); })
      .then(function (resp) { if (!resp.ok) throw new Error('HTTP ' + resp.status); return resp.json(); })
      .then(function (view) {
        var data = hexPictureData(view);
        var HP = window.ChronicleHexPreview;
        if (!data || !HP || !HP.Picture) return null;
        // Sized by width, so a tall, narrow painted strip is drawn narrower to
        // keep its height (about 2000 CSS px at most) inside canvas limits.
        var w = cv.parentElement.clientWidth || 600;
        w = Math.max(40, Math.min(w, 2000 * (data.cols + 0.5) * Math.sqrt(3) / (1.5 * data.rows + 0.5)));
        return new HP.Picture(data, w).render('after');
      })
      .then(function (master) {
        if (!master || !cv.isConnected) return;
        cv.width = master.width;
        cv.height = master.height;
        cv.getContext('2d').drawImage(master, 0, 0);
        cv.hidden = false;
        var blank = root.querySelector('[data-mp-blank]');
        if (blank) blank.hidden = true;
      })
      .catch(function (err) { console.warn('[entity-map] hex preview not drawn:', err); });
  }


  Chronicle.register('entity-map', {
    init: function (el, config) {
      this.el = el;
      drawHexPreview(el);
      this.entityId = config.entityId || '';
      this.campaignId = config.campaignId || '';
      // boot.js auto-converts data-is-scribe="true" / "false" to a JS
      // boolean before passing config to the widget — compare to the
      // boolean, not the string 'true'.
      this.isScribe = config.isScribe === true;
      // No-op for non-Scribe viewers — they have no actions to bind.
      // (The empty state has no widget mount, but defensive anyway.)
      if (!this.isScribe) return;

      this._bindActions();
    },

    /**
     * Wire click handlers for both pick and change-map actions. Uses
     * delegation so re-renders (after a successful pick) don't need
     * to re-bind — but we also tear down on destroy() to avoid leaks
     * if the widget is detached from the DOM by HTMX.
     */
    _bindActions: function () {
      var self = this;
      this._clickHandler = function (e) {
        var pickBtn = e.target.closest('[data-action="entity-map-pick"]');
        if (pickBtn) {
          e.preventDefault();
          self._assign(pickBtn.getAttribute('data-map-id'));
          return;
        }
        var changeBtn = e.target.closest('[data-action="entity-map-change"]');
        if (changeBtn) {
          e.preventDefault();
          // Clearing the map_id (null) drops the entity back to the
          // picker render branch on next page load. Confirm first since
          // it momentarily looks like a destructive action — though no
          // map data is actually deleted.
          Chronicle.askHere(changeBtn, {
            ask: 'Switch to a different map?',
            detail: 'This page lets go of its current map. The map itself is kept.',
            yes: 'Choose another map',
            danger: false,
            onYes: function () { self._assign(null); }
          });
          return;
        }
      };
      this.el.addEventListener('click', this._clickHandler);
    },

    /**
     * PUT the new map_id (or null to clear). On success, reload the
     * page so the block re-renders with the new render branch (embed
     * vs. picker). On failure, surface the server's error message via
     * the existing toast system rather than swallowing it.
     */
    _assign: function (mapId) {
      var url = '/campaigns/' + encodeURIComponent(this.campaignId) +
        '/entities/' + encodeURIComponent(this.entityId) + '/map';
      Chronicle.apiFetch(url, {
        method: 'PUT',
        body: { map_id: mapId },
      })
        .then(function (resp) {
          if (!resp.ok) {
            return resp.json().then(
              function (body) { throw new Error((body && body.message) || ('HTTP ' + resp.status)); },
              function () { throw new Error('HTTP ' + resp.status); }
            );
          }
          // Hard reload: the block's render branch swaps (picker
          // → preview or vice versa) and the page needs a fresh
          // load anyway.
          window.location.reload();
        })
        .catch(function (err) {
          console.error('[entity-map] Assign failed:', err);
          if (Chronicle.notify) {
            Chronicle.notify(err.message || 'Failed to assign map', 'error');
          }
        });
    },

    destroy: function () {
      if (this._clickHandler) {
        this.el.removeEventListener('click', this._clickHandler);
        this._clickHandler = null;
      }
    },
  });
})();
