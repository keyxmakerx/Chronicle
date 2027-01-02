/**
 * Map Widget
 *
 * Embedded Leaflet map viewer for dashboard and page embeds. Shows a map
 * with its markers in a compact, read-only view. Clicking markers shows
 * tooltip popups. Full editing stays on the dedicated map page.
 *
 * Each widget instance fetches its own data independently — multiple
 * instances of the same map on different pages have no shared state.
 * The source of truth is always the database.
 *
 * Mount: data-widget="map-widget"
 * Config:
 *   data-campaign-id  - Campaign UUID (required)
 *   data-map-id       - Specific map UUID (optional; empty shows a link to the maps page)
 */
(function () {
  'use strict';

  Chronicle.register('map-widget', {
    init: function (el, config) {
      this.el = el;
      this.campaignId = config.campaignId;
      this.mapId = config.mapId;
      this.showDrawings = config.showDrawings === true;
      this.showTokens = config.showTokens === true;
      this.customHeight = parseInt(config.height, 10) || 0;
      this._leafletMap = null;

      if (this.mapId) {
        this._fetchMapData(this.mapId);
      } else {
        this._loadMapPicker();
      }
    },

    /**
     * Fetch the map (with markers) from the JSON API and render Leaflet.
     * Role filtering and per-player marker visibility are applied by the
     * server, so nothing here decides who sees a pin.
     */
    _fetchMapData: function (mapId) {
      var self = this;
      // Public-capable web endpoint, not /api/v1 (API-key/Foundry auth only,
      // no public-campaign path). /meta returns image + dimensions +
      // visibility-filtered markers.
      var url = '/campaigns/' + encodeURIComponent(this.campaignId) +
        '/maps/' + encodeURIComponent(mapId) + '/meta';

      Chronicle.apiFetch(url, { headers: { 'Accept': 'application/json' } })
        .then(function (res) {
          if (!res.ok) throw new Error('HTTP ' + res.status);
          return res.json();
        })
        .then(function (m) {
          if (!m) {
            self._renderEmpty(mapId);
            return;
          }
          var markers = Array.isArray(m.markers) ? m.markers : [];
          // A map with no picture is a blank sheet to draw shapes on, the same
          // 1000-unit square the full viewer uses.
          if (!(m.image_id || m.image_url)) {
            self._renderLeaflet('', m.image_width || 1000, m.image_height || 1000, markers, mapId);
            return;
          }
          if (!m.image_width || !m.image_height) {
            self._renderEmpty(mapId);
            return;
          }
          // image_url stands in for image_id when the server will not hand this
          // viewer the original (a map with shadowed areas).
          var imageUrl = m.image_url || ('/media/' + encodeURIComponent(m.image_id));
          self._renderLeaflet(imageUrl, m.image_width, m.image_height, markers, mapId);
        })
        .catch(function (err) {
          console.error('[map-widget] Failed to load map:', err);
          self._renderError('Failed to load map');
        });
    },

    /**
     * Initialize Leaflet map in the widget container.
     */
    _renderLeaflet: function (imageUrl, imageW, imageH, markers, mapId) {
      var self = this;
      var container = this.el.querySelector('.card') || this.el;

      // Clear loading text.
      container.innerHTML = '';
      var height = self.customHeight || 250;
      container.style.minHeight = height + 'px';
      container.style.position = 'relative';

      // Create map div.
      var mapDiv = document.createElement('div');
      mapDiv.style.cssText = 'width:100%;height:' + height + 'px;';
      container.appendChild(mapDiv);

      // Check if Leaflet is loaded.
      if (typeof L === 'undefined') {
        this._loadLeafletCSS();
        this._loadLeafletJS(function () {
          self._initLeaflet(mapDiv, imageUrl, imageW, imageH, markers, mapId);
        });
        return;
      }

      this._initLeaflet(mapDiv, imageUrl, imageW, imageH, markers, mapId);
    },

    /**
     * Actually create the Leaflet map instance.
     */
    _initLeaflet: function (mapDiv, imageUrl, imageW, imageH, markers, mapId) {
      var self = this;
      var bounds = [[0, 0], [imageH, imageW]];

      var map = L.map(mapDiv, {
        crs: L.CRS.Simple,
        minZoom: -3,
        maxZoom: 3,
        zoomSnap: 0.25,
        wheelPxPerZoomLevel: 120, // Matches the full viewer's gentler scroll zoom.
        zoomControl: false, // Compact view — hide zoom controls.
        attributionControl: false,
        dragging: true,
        scrollWheelZoom: true,
      });

      this._leafletMap = map;

      if (imageUrl) {
        L.imageOverlay(imageUrl, bounds).addTo(map);
      } else {
        if (window.ChronicleMapShapes) window.ChronicleMapShapes.ensureStyle();
        L.rectangle(bounds, { className: 'mp-sheet', interactive: false, weight: 1, fill: true }).addTo(map);
      }
      map.fitBounds(bounds);

      // Add markers with optional clustering for dense maps.
      var markerTarget = map;
      if (typeof L.markerClusterGroup === 'function' && markers.length > 5) {
        var clusterGroup = L.markerClusterGroup({
          maxClusterRadius: 40,
          spiderfyOnMaxZoom: true,
          showCoverageOnHover: false,
          iconCreateFunction: function(cluster) {
            var count = cluster.getChildCount();
            return L.divIcon({
              className: 'chronicle-cluster',
              html: '<div class="chronicle-cluster-icon">' + count + '</div>',
              iconSize: [32, 32],
              iconAnchor: [16, 16],
            });
          }
        });
        markerTarget = clusterGroup;
      }

      markers.forEach(function (mk) {
        var icon = L.divIcon({
          className: 'chronicle-marker',
          html: '<div style="color:' + Chronicle.escapeHtml(mk.color || '#ef4444') +
            ';font-size:16px;text-shadow:0 1px 2px rgba(0,0,0,0.4);">' +
            '<i class="fa-solid ' + Chronicle.escapeHtml(mk.icon || 'fa-map-pin') + '"></i></div>',
          iconSize: [20, 20],
          iconAnchor: [10, 10],
        });

        // Markers are stored as percentages (0-100). Convert to pixel coords
        // for Leaflet's CRS.Simple, with Y flipped because the simple CRS
        // origin is bottom-left while marker coordinates are top-left.
        // Mirrors the conversion the full map page does in map_viewer.js.
        var lat = imageH - (mk.y / 100) * imageH;
        var lng = (mk.x / 100) * imageW;
        var marker = L.marker([lat, lng], { icon: icon }).addTo(markerTarget);

        var popupContent = '<div class="text-xs">' +
          '<strong>' + Chronicle.escapeHtml(mk.name) + '</strong>';
        if (mk.description) {
          popupContent += '<br/>' + Chronicle.escapeHtml(mk.description);
        }
        popupContent += '</div>';
        marker.bindPopup(popupContent, { maxWidth: 200 });
      });

      if (markerTarget !== map) {
        map.addLayer(markerTarget);
      }

      // Load drawings and tokens if enabled.
      if (self.showDrawings || self.showTokens) {
        self._loadPhase2Objects(map, imageW, imageH, mapId);
      }

      // Add "Open map" overlay link.
      var overlay = document.createElement('a');
      overlay.href = '/campaigns/' + encodeURIComponent(this.campaignId) +
        '/maps/' + encodeURIComponent(mapId);
      overlay.className = 'absolute bottom-2 right-2 z-[1000] bg-surface/90 text-xs ' +
        'text-accent hover:underline px-2 py-1 rounded shadow';
      overlay.innerHTML = '<i class="fa-solid fa-expand mr-1"></i>Full map';
      mapDiv.style.position = 'relative';
      // isolation:isolate creates a stacking context for mapDiv so the
      // overlay's z-[1000] is contained within it and cannot out-paint
      // the notes panel (z-50) in the root stacking context.
      mapDiv.style.isolation = 'isolate';
      mapDiv.appendChild(overlay);

      // Invalidate size after render.
      setTimeout(function () { map.invalidateSize(); }, 100);
    },

    /**
     * Render empty state when no map image is set.
     */
    _renderEmpty: function (mapId) {
      var container = this.el.querySelector('.card') || this.el;
      container.innerHTML =
        '<div class="flex flex-col items-center justify-center py-8 text-fg-muted">' +
          '<i class="fa-solid fa-map text-2xl mb-2"></i>' +
          '<p class="text-sm">No map image uploaded yet.</p>' +
          '<a href="/campaigns/' + encodeURIComponent(this.campaignId) +
            '/maps/' + encodeURIComponent(mapId) + '" ' +
            'class="text-xs text-accent hover:underline mt-1">' +
            'Open map editor' +
          '</a>' +
        '</div>';
    },

    /**
     * Render error state.
     */
    _renderError: function (msg) {
      var container = this.el.querySelector('.card') || this.el;
      container.innerHTML =
        '<div class="flex flex-col items-center justify-center py-8 text-fg-muted">' +
          '<i class="fa-solid fa-triangle-exclamation text-2xl mb-2"></i>' +
          '<p class="text-sm">' + Chronicle.escapeHtml(msg) + '</p>' +
        '</div>';
    },

    /**
     * Show a prompt linking to the maps page when no map is configured. The
     * map list is fetched only to tell a failure from an unset map.
     */
    _loadMapPicker: function () {
      var self = this;
      var container = this.el.querySelector('.card') || this.el;
      var url = '/campaigns/' + encodeURIComponent(this.campaignId) + '/maps';

      Chronicle.apiFetch(url, {
        headers: { 'Accept': 'application/json' }
      })
        .then(function (res) {
          if (!res.ok) throw new Error('HTTP ' + res.status);
          return res.text();
        })
        .then(function (html) {
          container.innerHTML =
            '<div class="flex flex-col items-center justify-center py-8 text-fg-muted">' +
              '<i class="fa-solid fa-map text-2xl mb-2"></i>' +
              '<p class="text-sm mb-2">Configure a map for this block.</p>' +
              '<a href="/campaigns/' + encodeURIComponent(self.campaignId) + '/maps" ' +
                'class="text-xs text-accent hover:underline">' +
                'View all maps' +
              '</a>' +
            '</div>';
        })
        .catch(function () {
          self._renderError('Failed to load maps');
        });
    },

    /**
     * Dynamically load Leaflet CSS and MarkerCluster CSS if not already present.
     */
    _loadLeafletCSS: function () {
      if (!document.querySelector('link[href*="leaflet.css"]')) {
        var link = document.createElement('link');
        link.rel = 'stylesheet';
        link.href = '/static/vendor/leaflet.css';
        document.head.appendChild(link);
      }
      // MarkerCluster CSS.
      if (!document.querySelector('link[href*="MarkerCluster"]')) {
        var mcLink = document.createElement('link');
        mcLink.rel = 'stylesheet';
        mcLink.href = '/static/vendor/MarkerCluster.css';
        document.head.appendChild(mcLink);
      }
    },

    /**
     * Dynamically load Leaflet JS and MarkerCluster JS if not already present.
     */
    _loadLeafletJS: function (callback) {
      var self = this;
      if (typeof L !== 'undefined') {
        self._loadMarkerClusterJS(callback);
        return;
      }
      if (document.querySelector('script[src*="leaflet.js"]')) {
        var interval = setInterval(function () {
          if (typeof L !== 'undefined') {
            clearInterval(interval);
            self._loadMarkerClusterJS(callback);
          }
        }, 50);
        return;
      }
      var script = document.createElement('script');
      script.src = '/static/vendor/leaflet.js';
      script.onload = function () {
        self._loadMarkerClusterJS(callback);
      };
      document.head.appendChild(script);
    },

    /**
     * Load MarkerCluster plugin after Leaflet is available.
     */
    _loadMarkerClusterJS: function (callback) {
      if (typeof L.markerClusterGroup === 'function') {
        callback();
        return;
      }
      if (document.querySelector('script[src*="leaflet.markercluster"]')) {
        var interval = setInterval(function () {
          if (typeof L.markerClusterGroup === 'function') {
            clearInterval(interval);
            callback();
          }
        }, 50);
        return;
      }
      var script = document.createElement('script');
      script.src = '/static/vendor/leaflet.markercluster.js';
      script.onload = callback;
      document.head.appendChild(script);
    },

    /**
     * Load drawings and tokens from the API.
     */
    _loadPhase2Objects: function (map, imageW, imageH, mapId) {
      var self = this;
      var baseUrl = '/campaigns/' + encodeURIComponent(this.campaignId) +
        '/maps/' + encodeURIComponent(mapId);

      if (this.showDrawings) {
        Chronicle.apiFetch(baseUrl + '/drawings')
          .then(function (res) { return res.ok ? res.json() : []; })
          .then(function (drawings) {
            self._renderDrawings(map, drawings, imageW, imageH);
          })
          .catch(function () { /* Graceful degradation */ });
      }

      if (this.showTokens) {
        Chronicle.apiFetch(baseUrl + '/tokens')
          .then(function (res) { return res.ok ? res.json() : []; })
          .then(function (tokens) {
            self._renderTokens(map, tokens, imageW, imageH);
          })
          .catch(function () { /* Graceful degradation */ });
      }
    },

    /**
     * Render drawings as SVG overlays on the Leaflet map.
     */
    _renderDrawings: function (map, drawings, imageW, imageH) {
      if (!drawings || !Array.isArray(drawings)) return;

      drawings.forEach(function (d) {
        if (!d.points) return;
        var points;
        try {
          points = typeof d.points === 'string' ? JSON.parse(d.points) : d.points;
        } catch (e) { return; }
        if (!Array.isArray(points)) return;

        // Arrows, highlighter strokes, steps and bubbles come from the shared
        // annotation module (loaded with this widget); without
        // it they are left out rather than drawn as plain lines.
        var A = window.ChronicleMapAnnotations;
        if (A && A.TYPES.indexOf(d.drawing_type) !== -1) {
          var layer = A.render(Object.assign({}, d, { points: points }), {
            map: map,
            toLatLng: function (p) { return L.latLng(imageH - (p.y / 100) * imageH, (p.x / 100) * imageW); }
          });
          if (layer) layer.addTo(map);
          return;
        }
        // Rooms, areas, water, walls and danger zones come from the shapes module, drawn
        // read-only; without it they are left out rather than drawn as lines.
        var S = window.ChronicleMapShapes;
        if (S && S.isBoxType(d.drawing_type)) {
          var box = S.renderBox(Object.assign({}, d, { points: points }), {
            map: map,
            interactive: false,
            toLatLng: function (p) { return L.latLng(imageH - (p.y / 100) * imageH, (p.x / 100) * imageW); }
          });
          if (box) box.addTo(map);
          return;
        }
        // Roads come from the roads module, drawn read-only as curves.
        var R = window.ChronicleMapRoads;
        if (R && R.isRoadType(d.drawing_type)) {
          var road = R.render(Object.assign({}, d, { points: points }), {
            map: map,
            interactive: false,
            toLatLng: function (p) { return L.latLng(imageH - (p.y / 100) * imageH, (p.x / 100) * imageW); }
          });
          if (road) road.addTo(map);
          return;
        }
        if (points.length < 2) return;
        // Shadows and pictures are drawn only by the full map page; as lines
        // here they would be misleading.
        if (d.drawing_type === 'shadow' || d.drawing_type === 'image' || d.drawing_type === 'arrow' ||
            d.drawing_type === 'highlight' || d.drawing_type === 'step' || d.drawing_type === 'callout' ||
            d.drawing_type === 'room' || d.drawing_type === 'area' || d.drawing_type === 'water' || d.drawing_type === 'wall' || d.drawing_type === 'danger') return;

        // Convert percentage coords to pixel coords for Leaflet CRS.Simple.
        var latlngs = points.map(function (p) {
          return [imageH - (p.y / 100) * imageH, (p.x / 100) * imageW];
        });

        var opts = {
          color: d.stroke_color || '#000',
          weight: d.stroke_width || 2,
          opacity: 0.8,
          interactive: false
        };

        if (d.fill_color) {
          opts.fillColor = d.fill_color;
          opts.fillOpacity = d.fill_alpha || 0.3;
          opts.fill = true;
        }

        switch (d.drawing_type) {
          case 'rectangle':
            if (latlngs.length >= 2) {
              L.rectangle([latlngs[0], latlngs[1]], opts).addTo(map);
            }
            break;
          case 'ellipse':
            if (latlngs.length >= 2) {
              // Approximate ellipse as a circle centered between two points.
              var cx = (latlngs[0][0] + latlngs[1][0]) / 2;
              var cy = (latlngs[0][1] + latlngs[1][1]) / 2;
              var rx = Math.abs(latlngs[1][1] - latlngs[0][1]) / 2;
              L.circle([cx, cy], { radius: rx, ...opts }).addTo(map);
            }
            break;
          case 'polygon':
            L.polygon(latlngs, opts).addTo(map);
            break;
          default:
            // freehand, line
            L.polyline(latlngs, opts).addTo(map);
            break;
        }
      });
    },

    /**
     * Render tokens as icon markers on the Leaflet map.
     */
    _renderTokens: function (map, tokens, imageW, imageH) {
      if (!tokens || !Array.isArray(tokens)) return;

      tokens.forEach(function (t) {
        if (t.is_hidden) return; // Skip GM-only tokens.

        var lat = imageH - (t.y / 100) * imageH;
        var lng = (t.x / 100) * imageW;

        var letter = L.divIcon({
          className: 'chronicle-token',
          html: '<div style="width:28px;height:28px;border-radius:50%;background:var(--color-accent,#3b82f6);' +
            'display:flex;align-items:center;justify-content:center;color:#fff;font-size:11px;font-weight:600;' +
            'border:2px solid rgba(255,255,255,0.8);box-shadow:0 1px 3px rgba(0,0,0,0.4);">' +
            Chronicle.escapeHtml((t.name || '?').charAt(0).toUpperCase()) + '</div>',
          iconSize: [28, 28],
          iconAnchor: [14, 14]
        });
        var icon = letter;
        if (t.image_path) {
          icon = L.icon({
            iconUrl: t.image_path,
            iconSize: [32, 32],
            iconAnchor: [16, 16],
            className: 'chronicle-token'
          });
        }

        var marker = L.marker([lat, lng], { icon: icon, interactive: true, alt: t.name || 'Token' }).addTo(map);

        // A picture this reader may not open, or that is gone, leaves the
        // letter. It stays unseen until it loads, so no broken icon shows.
        if (t.image_path) {
          var img = marker.getElement();
          img.style.visibility = 'hidden';
          img.addEventListener('load', function () { img.style.visibility = ''; }, { once: true });
          img.addEventListener('error', function () { marker.setIcon(letter); }, { once: true });
        }

        // Tooltip with token name.
        var tooltip = '<div class="text-xs"><strong>' + Chronicle.escapeHtml(t.name || 'Token') + '</strong>';
        if (t.bar1_value !== null && t.bar1_max !== null) {
          tooltip += '<br/>HP: ' + t.bar1_value + '/' + t.bar1_max;
        }
        tooltip += '</div>';
        marker.bindPopup(tooltip, { maxWidth: 150 });
      });
    },

    destroy: function (el) {
      if (this._leafletMap) {
        this._leafletMap.remove();
        this._leafletMap = null;
      }
    }
  });
})();
