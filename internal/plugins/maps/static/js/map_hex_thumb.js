/**
 * Map hex thumb: a picture-less hex map drawn small.
 *
 * Wherever a map stands as a small picture (a page's map block, the Maps
 * list, the map picker), a hex map with no picture draws its painted hexes
 * from what this viewer may see. With nothing painted, or on any failure,
 * the [data-mp-blank] stand-in stays. It draws only once it comes into view,
 * so a long list reads and paints no more than is looked at.
 *
 * Mount: data-widget="map-hex-thumb" around canvas[data-hexes-url]
 * (mapHexCanvas in entity_map_block.templ) and its [data-mp-blank].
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

  if (typeof module !== 'undefined' && module.exports) {
    module.exports = { hexPictureData: hexPictureData };
    return;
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
      .catch(function (err) { console.warn('[map-hex-thumb] hex map not drawn:', err); });
  }

  Chronicle.register('map-hex-thumb', {
    init: function (el) {
      if (!('IntersectionObserver' in window)) { drawHexPreview(el); return; }
      var self = this;
      this.seen = new IntersectionObserver(function (entries) {
        if (!entries.some(function (e) { return e.isIntersecting; })) return;
        self.destroy();
        drawHexPreview(el);
      }, { rootMargin: '200px' });
      this.seen.observe(el);
    },

    destroy: function () {
      if (this.seen) { this.seen.disconnect(); this.seen = null; }
    },
  });
})();
