/**
 * Map viewer widget
 *
 * The live Leaflet map: pins, drawings, layers, search, zoom/fit, and for
 * Scribe+ the tool rail and settings sheet. One implementation serves both
 * hosts: the dedicated map page (mounted by boot.js from data-widget="map-viewer"
 * on #map-config) and the focus view that unfolds over an entity page
 * (entity_map.js calls ChronicleMapViewer.open on a fragment it fetched).
 *
 * The server renders the markup and a #map-config element carrying the map's
 * data, already filtered for the viewer's role (see Handler.Show); this file
 * never decides who may see what. Libraries (Leaflet, MarkerCluster, the drawing
 * module) are loaded here on demand, not by a page <script src>, because htmx
 * drops script tags from swapped-in pages and from fetched fragments.
 *
 * Ids inside the markup (#map-wrap, #map-container, #marker-modal, ...) are
 * unique per page, so only one viewer may be mounted at a time.
 */
(function () {
  // ---- Library loading ----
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

  // Leaflet first, then the cluster plugin that extends it (it is optional: the
  // viewer falls back to plain markers if it never arrives), then the drawing
  // module, which reads window.chronicleMap and so must come after mount.
  function ensureLeaflet(cfg) {
    var p = window.L ? Promise.resolve() : loadScript(cfg.leafletSrc);
    return p.then(function () {
      if (typeof L.markerClusterGroup === 'function' || !cfg.clusterSrc) return;
      return loadScript(cfg.clusterSrc).catch(function () { /* clustering is a nicety */ });
    });
  }
  // The shadow module must be in before the drawing module starts, because the
  // drawing module looks for it when it renders a shadow. Optional like the
  // drawing module itself.
  function ensureShadow(cfg) {
    if (window.ChronicleMapShadow) return Promise.resolve();
    return loadScript(cfg.shadowSrc).catch(function () { /* shadows simply do not render */ });
  }
  // Pictures on the map need their module before the drawing module renders one;
  // it is optional too, and without it pictures are simply not drawn.
  function ensurePictures(cfg) {
    if (window.ChronicleMapPictures) return Promise.resolve();
    return loadScript(cfg.picturesSrc).catch(function () { /* pictures simply do not render */ });
  }
  // Arrows, the highlighter, numbered steps and speech bubbles, plus the
  // in-map text editor and delete confirm. Optional: without it those four are
  // not drawn.
  function ensureAnnotations(cfg) {
    if (window.ChronicleMapAnnotations || !cfg.annotationsSrc) return Promise.resolve();
    return loadScript(cfg.annotationsSrc).catch(function () { /* annotations simply do not render */ });
  }
  // Rooms, areas, water, walls and the select/move/resize behaviour for them
  // and for arrows and bubbles. Optional: without it those shapes are not drawn
  // and cannot be picked up.
  function ensureShapes(cfg) {
    if (window.ChronicleMapShapes || !cfg.shapesSrc) return Promise.resolve();
    return loadScript(cfg.shapesSrc).catch(function () { /* shapes simply do not render */ });
  }
  // Roads through places. Optional: without it roads are not drawn.
  function ensureRoads(cfg) {
    if (window.ChronicleMapRoads || !cfg.roadsSrc) return Promise.resolve();
    return loadScript(cfg.roadsSrc).catch(function () { /* roads simply do not render */ });
  }
  // The live-refresh core is optional too: without it the page simply keeps
  // showing what it loaded until it is reloaded.
  function ensureLive(cfg) {
    if (window.ChronicleMapLive) return Promise.resolve();
    return loadScript(cfg.liveSrc).catch(function () { /* live refresh simply stays off */ });
  }
  // Pin finishes (tiny pieces, enamel, medallion, stamp, metal). Optional:
  // without it every pin is drawn flat.
  function ensurePinLooks(cfg) {
    if (window.ChronicleMapPinLooks || !cfg.pinLooksSrc) return Promise.resolve();
    return loadScript(cfg.pinLooksSrc).catch(function () { /* pins simply stay flat */ });
  }
  // Pins that open other maps (badges, trail, tree). Optional: without it a
  // linking pin is an ordinary pin.
  function ensureLinks(cfg) {
    if (window.ChronicleMapLinks) return Promise.resolve();
    return loadScript(cfg.linksSrc).catch(function () { /* links simply do not render */ });
  }
  function ensureDrawing(cfg) {
    if (window.ChronicleMapDrawing) return Promise.resolve();
    return loadScript(cfg.drawSrc).catch(function () { /* drawings simply do not render */ });
  }

  // mountViewer builds the viewer on the #map-config element cfgEl. Its body is
  // the viewer proper; opts.onReload replaces the page reload after a save.
  function mountViewer(cfgEl, opts) {
    var cfg = cfgEl;
	// cfg is the #map-config element this viewer is mounted on. The campaign id
	// is read from it so the viewer works on any page URL (the map page and the
	// focus view over an entity page); the path is only a fallback.
	opts = opts || {};
	var campaignID = cfg.dataset.campaignId || window.location.pathname.split('/')[2];
	// After a save that needs fresh server-rendered state (frame, pins) the map
	// page reloads; the focus view passes its own refresh so the person stays on
	// the page the map was unfolded over.
	var reloadView = opts.onReload || function() { window.location.reload(); };
	// Document-level listeners this mount owns, undone by destroy().
	var cleanups = [];
	var destroyed = false;
	function listen(target, evt, fn) { target.addEventListener(evt, fn); cleanups.push(function() { target.removeEventListener(evt, fn); }); }
	var mapID = cfg.dataset.mapId;
	var mapImageURL = cfg.dataset.imageUrl;
	var imageW = cfg.dataset.imageWidth;
	var imageH = cfg.dataset.imageHeight;
	var isScribe = cfg.dataset.isScribe === 'true';
	var isOwner = cfg.dataset.isOwner === 'true';
	var canDmOnly = cfg.dataset.canDmOnly === 'true';
	// canDraw is what the viewer is OFFERED; the server enforces the
	// map's "who can draw" setting on every drawing write regardless.
	var canDraw = cfg.dataset.canDraw === 'true';
	// canPaintHexes mirrors the hex service's own writer rule (owner or DM
	// grant, or a scribe where the draw policy allows), which is not the same
	// as canDraw: a DM-granted player may paint hexes without being a scribe.
	var canPaintHexes = cfg.dataset.canPaintHexes === 'true';
	// canFog (reveal and hide hexes) is for owners and DM grants; canMoveParty
	// follows the map's "who can move the party" setting. Both only decide what
	// is offered: the server refuses everyone else.
	var canFog = cfg.dataset.canFog === 'true';
	var canMoveParty = cfg.dataset.canMoveParty === 'true';
	// Shadows decide what players may know, so the tool is for the owner and
	// co-DMs only; the server refuses everyone else regardless.
	var canShadow = cfg.dataset.canShadow === 'true';
	// The Measure tool's scale may be set by the owner and members with DM
	// access; the server refuses everyone else (MapService.SetMeasureScale).
	var canSetScale = cfg.dataset.canSetScale === 'true';
	var userID = cfg.dataset.userId || '';
	// The map's display settings, resolved server-side with every
	// default filled in, so the defaults live in one place (Go).
	var D;
	try { D = JSON.parse(cfg.dataset.display || '{}'); } catch (e) { D = {}; }
	if (!D || typeof D !== 'object') D = {};
	var savedD = JSON.parse(JSON.stringify(D));
	if (window.ChronicleMapPinLooks) window.ChronicleMapPinLooks.ensureDefs();
	// Coerce defensively: JSON.parse('null') returns null and would
	// crash on every markers.length / markers.forEach below. Server
	// now returns "[]" for empty (mustMarshalMarkers), but keep this
	// belt-and-braces so a stale deploy or a freshly-created map
	// doesn't take the page down.
	var markers;
	try { markers = JSON.parse(cfg.dataset.markers || '[]'); } catch (e) { markers = []; }
	if (!Array.isArray(markers)) markers = [];

	var w = parseInt(imageW) || 1000;
	var h = parseInt(imageH) || 1000;

	// Create Leaflet map with CRS.Simple for image overlay.
	var map = L.map('map-container', {
		crs: L.CRS.Simple,
		minZoom: -3,
		maxZoom: 3,
		zoomSnap: 0.25,
		// Twice Leaflet's default scroll distance per zoom level: one wheel
		// flick shouldn't jump from the whole map to a close-up.
		wheelPxPerZoomLevel: 120,
		attributionControl: false,
		// Zoom lives in the bottom-right control cluster; Leaflet's own
		// top-left control would sit under the search box and tool rail.
		zoomControl: false,
		zoomAnimation: !(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches),
		fadeAnimation: !(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches),
		markerZoomAnimation: !(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches),
		// Double-click is repurposed for inline pin creation (Scribe+),
		// so disable Leaflet's default double-click-to-zoom — otherwise
		// the create gesture would also zoom the map underneath it.
		doubleClickZoom: false,
	});

	// Set image bounds and add overlay if image exists. The address is the
	// original's for the owner and the player copy's for everyone the shadows hide
	// it from, so presence of the address, not of an image id, is the test.
	var bounds = [[0, 0], [h, w]];
	// The map picture gets its own pane under everything drawn on it. In
	// Leaflet's overlay pane (z 400) it would cover the placed pictures (380),
	// the hexes (390) and the shadow outlines (390).
	map.createPane('mpBase').style.zIndex = 350;
	var imageLayer = null;
	if (mapImageURL) {
		imageLayer = L.imageOverlay(mapImageURL, bounds, { pane: 'mpBase' }).addTo(map);
	}
	// A map with no picture (drawn from nothing) is a blank sheet the size of the
	// coordinate space, so its edges show and the grid and shapes have something
	// to sit on. A picture set later goes over it.
	if (!mapImageURL) {
		L.rectangle(bounds, { pane: 'mpBase', className: 'mp-sheet', interactive: false, weight: 1, fill: true }).addTo(map);
	}
	// The hex layer swaps the picture for the server's fogged copy when land is
	// explored or covered, so the address can change while the map is open.
	function setMapImage(url) {
		if (!url) return;
		mapImageURL = url;
		if (imageLayer) imageLayer.setUrl(url);
		else imageLayer = L.imageOverlay(url, bounds, { pane: 'mpBase' }).addTo(map);
	}

	// ---- Opening view: the whole map, where this person left off, or a
	// spot the owner chose. "Left off" is stored in this browser per
	// user and map, never on the server. A stored spot is percent of the
	// image plus a zoom relative to the whole-map view, so it means the
	// same on any screen. ----
	var viewKey = 'chronicle.mapview.' + (userID || 'anon') + '.' + mapID;
	var viewReady = false;
	var viewTimer = null;
	function savedView() {
		try {
			var v = JSON.parse(localStorage.getItem(viewKey));
			if (v && isFinite(v.x) && isFinite(v.y) && isFinite(v.z)) return v;
		} catch (e) { /* storage blocked or corrupt: open on the whole map */ }
		return null;
	}
	function applyOpening() {
		var v = null;
		if (D.open_mode === 'last') v = savedView();
		else if (D.open_mode === 'spot') v = { x: D.open_x, y: D.open_y, z: D.open_zoom };
		if (!v) { map.fitBounds(bounds); return; }
		map.setView(pinLatLng(v.x, v.y), fitZoom() + v.z, { animate: false });
	}
	// Remember where the person is, once layout has settled (before that
	// the view is a pre-layout guess and must not overwrite a good one).
	map.on('moveend', function() {
		if (!viewReady) return;
		clearTimeout(viewTimer);
		viewTimer = setTimeout(function() {
			var c = latLngToPercent(map.getCenter());
			try { localStorage.setItem(viewKey, JSON.stringify({ x: c.x, y: c.y, z: map.getZoom() - fitZoom() })); } catch (e) { /* not worth failing for */ }
		}, 300);
	});
	applyOpening();

	// Re-measure once layout settles. This inline IIFE runs during
	// parse, before the flex-sized container (dedicated page) or a
	// freshly-shown embed has its final height — so Leaflet reads the
	// wrong size at construction: the image overlay paints into the
	// wrong box (the container's bg-surface-alt shows through as a
	// pale rectangle) and markers land at wrong pixels (piling near
	// the top-left, under the toolbar). invalidateSize + a re-fit fix
	// both — the same guard the dashboard map widget already uses
	// (map_widget.js). Harmless when the size was already correct.
	setTimeout(function () {
		if (destroyed) return;
		map.invalidateSize();
		applyOpening();
		viewReady = true;
	}, 100);

	// Track placed Leaflet markers by ID for removal/update.
	var leafletMarkers = {};
	// The live-refresh scheduler (map_live.js), created once the viewer context
	// exists; null when the module is missing.
	var live = null;

	// Pins that open another map. The server sent link data only on pins this
	// viewer may see, the member names only to owners and co-DMs, and the maps a
	// pin may open only to scribes.
	function jsonAttr(v, fallback) {
		try { var x = JSON.parse(v || ''); return x == null ? fallback : x; } catch (e) { return fallback; }
	}
	var links = null;
	if (window.ChronicleMapLinks && window.ChronicleMapLinks.attach) {
		links = window.ChronicleMapLinks.attach({
			wrap: document.getElementById('map-wrap'),
			container: map.getContainer(),
			campaignID: campaignID,
			mapID: mapID,
			mapName: cfg.dataset.mapName || '',
			canTree: cfg.dataset.linkTree === 'true',
			staff: canDmOnly,
			members: jsonAttr(cfg.dataset.members, {}),
			trail: jsonAttr(cfg.dataset.trail, []),
			linkMaps: jsonAttr(cfg.dataset.linkMaps, []),
			pinPoint: function(mk) { return map.latLngToContainerPoint(pinLatLng(mk.x, mk.y)); }
		});
		cleanups.push(function() { links.destroy(); });
	}

	// Escape helpers to prevent XSS when building HTML strings from
	// user-supplied marker data (name, description, icon, color).
	function escapeHtml(s) { return Chronicle.escapeHtml(s); }
	function escapeAttr(s) { return Chronicle.escapeHtml(s); }

	// Use marker clustering when there are many markers.
	var clusterGroup = null;
	if (typeof L.markerClusterGroup === 'function' && markers.length > 5) {
		clusterGroup = L.markerClusterGroup({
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
	}

	// Pin kinds. The ids are the server's pin_category set (and the Foundry
	// module's pin types); 'other' is the client-only bucket for markers that
	// have none. Labels, colours and icons come from this map's resolved
	// display settings (the server's KindDefaults, renamed and recoloured in
	// Map settings), and a pin given a kind takes its colour and icon.
	var KINDS = (D.kinds && D.kinds.length ? D.kinds : [
		{ id: 'location', label: 'Places', color: '#1d4ed8', icon: 'fa-location-dot' },
		{ id: 'city', label: 'Cities', color: '#334155', icon: 'fa-chess-rook' },
		{ id: 'town', label: 'Towns', color: '#166534', icon: 'fa-house' },
		{ id: 'party', label: 'The party', color: '#9a3412', icon: 'fa-flag' },
		{ id: 'danger', label: 'Danger', color: '#991b1b', icon: 'fa-skull' },
		{ id: 'treasure', label: 'Treasure', color: '#9d174d', icon: 'fa-gem' },
		{ id: 'quest', label: 'Quests', color: '#5b21b6', icon: 'fa-book-open' },
		{ id: 'note', label: 'Notes', color: '#115e59', icon: 'fa-map-pin' }
	]).map(function(k) { return { id: k.id, label: k.label, one: k.label, color: k.color, icon: k.icon || 'fa-map-pin' }; });
	var OTHER_KIND = { id: 'other', label: 'Other', one: 'Other', color: '#6b7280', icon: 'fa-map-pin' };
	function kindInfo(id) {
		for (var i = 0; i < KINDS.length; i++) if (KINDS[i].id === id) return KINDS[i];
		return OTHER_KIND;
	}
	// A stored legacy value outside the set reads as "other"; it is only
	// ever rewritten if the person picks a different kind.
	function kindOf(mk) { return kindInfo(mk.pin_category).id; }
	// Changing a pin's kind brings the new kind's colour and icon, but only
	// where the pin still wears the old kind's: a colour or icon someone
	// picked by hand stays. Returns just the fields that change.
	function kindSwap(fromKind, toKind, icon, color) {
		var a = kindInfo(fromKind), b = kindInfo(toKind), out = {};
		if (!toKind || toKind === 'other') return out;
		if (!color || String(color).toLowerCase() === String(a.color).toLowerCase()) out.color = b.color;
		if (!icon || icon === a.icon || icon === 'fa-map-pin') out.icon = b.icon;
		return out;
	}

	var reduceMotion = !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
	var kindOn = { other: true };
	KINDS.forEach(function(k) { kindOn[k.id] = true; });
	var showDrawings = true;
	var showHiddenPins = true;

	// Pin visibility is client-side only: filters never touch the server.
	function pinShown(mk) {
		if (!kindOn[kindOf(mk)]) return false;
		if (mk.visibility === 'dm_only' && !(isScribe && showHiddenPins)) return false;
		return true;
	}

	// ---- Pin shape, size and name. The shape is drawn around the marker's
	// own Font Awesome icon; the colour is the marker's. Metrics are per
	// style because each shape's tip (the point on the map) is elsewhere. ----
	var PIN_SCALE = { s: 0.75, m: 1, l: 1.35 };
	// cx, cy: where the icon sits in the 30x38 box; fs: icon size; ax, ay: the
	// map point (the tip of a drop, the foot of a flag, the middle of a dot).
	var PIN_SHAPE = {
		drop: { cx: 15, cy: 15, fs: 12, ax: 15, ay: 37 },
		seal: { cx: 15, cy: 22, fs: 12, ax: 15, ay: 37 },
		flag: { cx: 17, cy: 11, fs: 8, ax: 8, ay: 37 },
		dot: { cx: 15, cy: 19, fs: 11, ax: 15, ay: 19 },
		shield: { cx: 15, cy: 15, fs: 11, ax: 15, ay: 37 },
		tack: { cx: 15, cy: 11, fs: 10, ax: 15, ay: 37 },
		diamond: { cx: 15, cy: 19, fs: 10, ax: 15, ay: 19 },
		plaque: { cx: 15, cy: 15, fs: 12, ax: 15, ay: 37 }
	};
	function pinMetrics() {
		var k = PIN_SCALE[D.pin_size] || 1;
		var sh = PIN_SHAPE[D.pin_style] || PIN_SHAPE.drop;
		return { k: k, sh: sh, w: 30 * k, h: 38 * k, ax: sh.ax * k, ay: sh.ay * k };
	}
	function pinShapeSvg(style, color, dashed) {
		var c = escapeAttr(color);
		var dash = dashed ? ' stroke-dasharray="3 2"' : '';
		if (style === 'seal') return '<svg viewBox="0 0 30 38" aria-hidden="true"><path d="M15 34v4" stroke="' + c + '" stroke-width="2"/><circle cx="15" cy="22" r="12" fill="' + c + '" stroke="#fff" stroke-width="2"' + dash + '/><circle cx="15" cy="22" r="8" fill="none" stroke="rgba(255,255,255,.55)" stroke-width="1.2"/></svg>';
		if (style === 'flag') return '<svg viewBox="0 0 30 38" aria-hidden="true"><path d="M8 37V4" stroke="#3b2f1e" stroke-width="2.4"/><path d="M9 5h17l-4 6 4 6H9z" fill="' + c + '" stroke="#fff" stroke-width="1.5"' + dash + '/></svg>';
		if (style === 'shield') return '<svg viewBox="0 0 30 38" aria-hidden="true"><path d="M3 4h24v13c0 9.5-6.5 15.5-12 20-5.5-4.5-12-10.5-12-20z" fill="' + c + '" stroke="#fff" stroke-width="2" stroke-linejoin="round"' + dash + '/><path d="M6.5 7.5h17v9.5c0 7-4.5 11.5-8.5 15-4-3.5-8.5-8-8.5-15z" fill="none" stroke="rgba(255,255,255,.5)" stroke-width="1.1"/></svg>';
		if (style === 'tack') return '<svg viewBox="0 0 30 38" aria-hidden="true"><path d="M15 20v17" stroke="#4b5563" stroke-width="2.2" stroke-linecap="round"/><circle cx="15" cy="11" r="10" fill="' + c + '" stroke="#fff" stroke-width="2"' + dash + '/><path d="M8.5 8a7.5 7.5 0 016-4.2" fill="none" stroke="rgba(255,255,255,.6)" stroke-width="1.6" stroke-linecap="round"/></svg>';
		if (style === 'diamond') return '<svg viewBox="0 0 30 38" aria-hidden="true"><path d="M15 6l13 13-13 13L2 19z" fill="' + c + '" stroke="#fff" stroke-width="2.2" stroke-linejoin="round"' + dash + '/></svg>';
		if (style === 'plaque') return '<svg viewBox="0 0 30 38" aria-hidden="true"><path d="M7 3h16a4 4 0 014 4v16a4 4 0 01-4 4h-3.5L15 37l-4.5-10H7a4 4 0 01-4-4V7a4 4 0 014-4z" fill="' + c + '" stroke="#fff" stroke-width="2" stroke-linejoin="round"' + dash + '/></svg>';
		if (style === 'dot') return '<svg viewBox="0 0 30 38" aria-hidden="true"><circle cx="15" cy="19" r="10" fill="' + c + '" stroke="#fff" stroke-width="2.5"' + dash + '/></svg>';
		return '<svg viewBox="0 0 30 38" aria-hidden="true"><path d="M15 37s-12-12.5-12-22a12 12 0 0124 0c0 9.5-12 22-12 22z" fill="' + c + '" stroke="#fff" stroke-width="2"' + dash + '/></svg>';
	}
	// A finish other than flat comes from map_pin_looks.js; without that
	// module the pins are simply flat.
	function finishLook(mk) {
		var looks = window.ChronicleMapPinLooks;
		return looks && D.pin_finish && D.pin_finish !== 'flat' ? looks.look(D.pin_finish, mk.icon, mk.color) : null;
	}
	function markerIcon(mk) {
		var m = pinMetrics();
		var lk = finishLook(mk);
		if (lk) { m.ax = lk.ax * m.k; m.ay = lk.ay * m.k; }
		var hidden = mk.visibility === 'dm_only';
		// A pin that opens a map wears the link badge, which also says when only
		// DMs can follow it, so it takes the place of the hidden mark.
		var linkBadge = links && mk.linked_map_id ? links.badge(mk) : null;
		var badge = hidden && !linkBadge
			? '<span class="mp-pin-badge" title="Hidden from players"><i class="fa-solid fa-eye-slash"></i></span>' : '';
		var at = lk ? lk.ico : m.sh;
		var ico = at ? '<i class="fa-solid ' + escapeAttr(mk.icon) + ' mp-pin-ico" style="left:' + (at.cx * m.k) + 'px;top:' + (at.cy * m.k) + 'px;font-size:' + (at.fs * m.k) + 'px' + (at.color ? ';color:' + at.color : '') + '"></i>' : '';
		// A name shown always sits under the pin; otherwise it appears above.
		var below = D.pin_labels === 'always';
		var shape = lk ? lk.svg : pinShapeSvg(D.pin_style, mk.color, hidden);
		var html = '<div class="mp-pin' + (lk && hidden ? ' mp-pin-dim' : '') + '" style="width:' + m.w + 'px;height:' + m.h + 'px">' + shape + ico + badge + '</div>';
		// The badge carries a map name, so it is built as elements (textContent),
		// never spliced into the markup string.
		if (linkBadge) {
			var holder = document.createElement('div');
			holder.innerHTML = html;
			html = holder.firstChild;
			html.appendChild(linkBadge);
		}
		return L.divIcon({
			className: 'chronicle-marker',
			html: html,
			iconSize: [m.w, m.h],
			iconAnchor: [m.ax, m.ay],
			tooltipAnchor: [m.w / 2 - m.ax, below ? m.h - m.ay + 2 : -m.ay]
		});
	}
	// The name shown on the map: always, when pointed at, or never.
	function bindLabel(lm, mk) {
		lm.unbindTooltip();
		if (D.pin_labels === 'never') return;
		var always = D.pin_labels === 'always';
		lm.bindTooltip(escapeHtml(mk.name), { direction: always ? 'bottom' : 'top', permanent: always, className: 'mp-name' });
	}
	// Re-draw every pin after a style, size, name or kind change.
	function refreshPins() {
		markers.forEach(function(mk) {
			var lm = leafletMarkers[mk.id];
			if (!lm) return;
			lm.setIcon(markerIcon(mk));
			bindLabel(lm, mk);
		});
	}

	// Render all existing markers.
	markers.forEach(function(mk) { addMarkerToMap(mk); });

	// Add cluster group to map if used.
	if (clusterGroup) {
		map.addLayer(clusterGroup);
	}

	function addMarkerToMap(mk) {
		// Convert percentage coords (0-100) to pixel coords.
		var lat = h - (mk.y / 100) * h;
		var lng = (mk.x / 100) * w;

		var lm = L.marker([lat, lng], { icon: markerIcon(mk), draggable: isScribe });
		if (pinShown(mk)) (clusterGroup || map).addLayer(lm);

		// The name on the map (escaped to prevent HTML injection).
		bindLabel(lm, mk);

		// A click opens the read card; scribes reach editing from there. While
		// measuring, a pin is a turn of the path instead.
		lm.on('click', function() {
			if (tool === 'measure' && measureTool()) { measureTool().addPoint(lm.getLatLng()); return; }
			// While a road is being clicked out, a pin is its next stop.
			if (tool === 'draw' && drawShape === 'road' && draw() && draw().roadAddPoint) { draw().roadAddPoint(lm.getLatLng()); return; }
			openCard(mk, 'read');
		});

		if (isScribe) {
			lm.on('dragstart', function() { draggingMarkerID = mk.id; });
			lm.on('dragend', function(e) {
				var pos = e.target.getLatLng();
				var newX = (pos.lng / w) * 100;
				var newY = ((h - pos.lat) / h) * 100;
				// Clamp to 0-100.
				newX = Math.max(0, Math.min(100, newX));
				newY = Math.max(0, Math.min(100, newY));
				var oldX = mk.x, oldY = mk.y;
				mk.x = newX;
				mk.y = newY;
				// Hold the guard until the save settles, so a refetch cannot
				// snap the pin back to the old spot mid-save. A refused save
				// puts the pin back where the server still has it.
				updateMarkerPosition(mk).then(function(saved) {
					if (!saved) {
						mk.x = oldX;
						mk.y = oldY;
						lm.setLatLng(pinLatLng(oldX, oldY));
					}
					draggingMarkerID = null;
					releaseMarkerGuard();
				});
			});
		}

		leafletMarkers[mk.id] = lm;
	}

	// Show or hide one marker to match the current filters.
	function syncMarkerVisibility(mk) {
		var lm = leafletMarkers[mk.id];
		if (!lm) return;
		var target = clusterGroup || map;
		var want = pinShown(mk);
		var has = target.hasLayer(lm);
		if (want && !has) target.addLayer(lm);
		if (!want && has) target.removeLayer(lm);
	}
	function applyFilters() {
		markers.forEach(syncMarkerVisibility);
		renderPanel();
	}

	// ---- Live pin refresh ----
	// A live refresh hands back the pins this viewer may see (the server has
	// applied DM-only, shadow and hex-fog rules). Pins are matched by id and
	// changed in place, because the click and drag handlers hold the objects.
	function markerGuarded(id) { return id === editingMarkerID || id === draggingMarkerID; }
	function fetchMarkers() {
		return Chronicle.apiFetch('/campaigns/' + campaignID + '/maps/' + mapID + '/markers')
			.then(function(resp) {
				if (!resp.ok) throw new Error('HTTP ' + resp.status);
				return resp.json();
			});
	}
	function reconcileMarkers(list) {
		var seen = {};
		var byID = {};
		markers.forEach(function(mk) { byID[mk.id] = mk; });
		list.forEach(function(next) {
			if (!next || !next.id) return;
			seen[next.id] = true;
			var cur = byID[next.id];
			if (!cur) {
				markers.push(next);
				addMarkerToMap(next);
				syncMarkerVisibility(next);
				return;
			}
			if (markerGuarded(cur.id)) { markersStale = true; return; }
			if (JSON.stringify(cur) === JSON.stringify(next)) return;
			Object.keys(cur).forEach(function(k) { delete cur[k]; });
			Object.keys(next).forEach(function(k) { cur[k] = next[k]; });
			var lm = leafletMarkers[cur.id];
			if (lm) {
				lm.setLatLng(pinLatLng(cur.x, cur.y));
				lm.setIcon(markerIcon(cur));
				bindLabel(lm, cur);
			}
			syncMarkerVisibility(cur);
		});
		markers.slice().forEach(function(mk) {
			if (seen[mk.id]) return;
			if (markerGuarded(mk.id)) { markersStale = true; return; }
			var lm = leafletMarkers[mk.id];
			if (lm) { (clusterGroup || map).removeLayer(lm); delete leafletMarkers[mk.id]; }
			var at = markers.indexOf(mk);
			if (at >= 0) markers.splice(at, 1);
		});
		renderPanel();
	}
	// When the edit or drag that held a refresh back ends, catch up.
	function releaseMarkerGuard() {
		if (!markersStale) return;
		markersStale = false;
		if (live) live.notify('markers');
	}

	// ---- Small DOM builder for cards: user text only ever goes through
	// textContent, so nothing a person typed can become markup. ----
	function el(tag, cls, text) {
		var e = document.createElement(tag);
		if (cls) e.className = cls;
		if (text != null) e.textContent = text;
		return e;
	}
	function field(label, control) {
		var l = el('label', 'mp-field');
		l.appendChild(el('span', null, label));
		l.appendChild(control);
		return l;
	}

	// ---- Pin cards (Leaflet popups restyled as cards) ----
	var draft = null;      // a pin being placed, not yet saved
	var draftPopup = null;
	// The pin whose edit card is open, and the pin being dragged. A live refresh
	// leaves exactly these alone so it cannot overwrite what the person is
	// typing or moving.
	var editPopup = null;
	var editingMarkerID = null;
	var draggingMarkerID = null;
	var markersStale = false;

	function cardOptions() {
		return { className: 'mp-card-popup', minWidth: 230, maxWidth: 270, autoPanPadding: L.point(70, 70), closeOnClick: true };
	}
	function showPopup(latlng, node) {
		var pop = L.popup(cardOptions()).setLatLng(latlng).setContent(node);
		pop.openOn(map);
		return pop;
	}
	function pinLatLng(x, y) { return L.latLng(h - (y / 100) * h, (x / 100) * w).clone(); }
	// The popup sits above the pin's tip, not on top of it.
	function popupAnchor(x, y) {
		var ll = pinLatLng(x, y);
		var pt = map.latLngToContainerPoint(ll).subtract([0, 26]);
		return map.containerPointToLatLng(pt);
	}

	function openCard(mk, mode) {
		removeDraft();
		var node = mode === 'edit' ? editCard(mk, null) : readCard(mk);
		var pop = showPopup(popupAnchor(mk.x, mk.y), node);
		// Opening replaces any earlier card, whose popupclose has already run.
		editPopup = mode === 'edit' ? pop : null;
		editingMarkerID = mode === 'edit' ? mk.id : null;
		var first = node.querySelector('input');
		if (first && mode === 'edit') { first.focus(); first.select(); }
	}

	function readCard(mk) {
		var k = kindInfo(mk.pin_category);
		var card = el('div', 'mp-card');
		var title = el('div', 'mp-card-title');
		var dot = el('span', 'mp-dot');
		dot.style.background = k.color;
		title.appendChild(dot);
		title.appendChild(el('strong', null, mk.name));
		card.appendChild(title);
		var meta = el('div', 'mp-card-meta', k.one);
		var link = links ? links.cardBits(mk) : null;
		if (mk.visibility === 'dm_only') {
			var badge = el('span', 'mp-badge');
			badge.appendChild(el('i', 'fa-solid fa-eye-slash'));
			badge.appendChild(document.createTextNode(' Hidden from players'));
			meta.appendChild(badge);
		}
		if (link) meta.appendChild(link.meta);
		card.appendChild(meta);
		if (mk.description) card.appendChild(el('div', 'mp-card-desc', mk.description));
		if (mk.entity_name && mk.entity_id) {
			var a = el('a', 'mp-card-link', mk.entity_name);
			a.href = '/campaigns/' + encodeURIComponent(campaignID) + '/entities/' + encodeURIComponent(mk.entity_id);
			card.appendChild(a);
		}
		if (isScribe || link) {
			var row = el('div', 'mp-card-row');
			if (link) row.appendChild(link.open);
			if (isScribe) {
				var edit = el('button', 'mp-cbtn', 'Edit');
				edit.type = 'button';
				edit.addEventListener('click', function() { openCard(mk, 'edit'); });
				row.appendChild(edit);
			}
			card.appendChild(row);
		}
		if (link && link.line) card.appendChild(link.line);
		return card;
	}

	// editCard builds the quick form. `mk` is a saved marker, or a draft
	// ({x, y, isDraft}) for a pin that does not exist yet.
	function editCard(mk, draftState) {
		var isNew = !!draftState;
		var origKind = isNew ? 'location' : (kindOf(mk) === 'other' ? '' : kindOf(mk));
		var origVis = isNew ? 'everyone' : (mk.visibility || 'everyone');
		var card = el('div', 'mp-card');
		card.appendChild(el('div', 'mp-card-title', isNew ? 'New pin' : 'Edit pin'));

		var name = el('input', 'mp-input');
		name.type = 'text';
		name.maxLength = 255;
		name.value = isNew ? '' : (mk.name || '');
		name.placeholder = 'Pin name';
		card.appendChild(field('Name', name));

		var kind = el('select', 'mp-input');
		if (origKind === '') kind.appendChild(new Option('Other', ''));
		// A map holds one party pin (the server refuses a second), so the
		// party is offered only while no other pin is it.
		var partyTaken = markers.some(function(m) { return m.pin_category === 'party' && (isNew || m.id !== mk.id); });
		KINDS.forEach(function(k) { if (k.id !== 'party' || !partyTaken) kind.appendChild(new Option(k.one, k.id)); });
		kind.value = origKind;
		card.appendChild(field('Kind', kind));

		// Hiding a pin from players is an owner-level power on the server, so
		// only offer it to someone who can use it.
		var vis = null;
		if (canDmOnly) {
			vis = el('select', 'mp-input');
			vis.appendChild(new Option('Everyone', 'everyone'));
			vis.appendChild(new Option('Only owners and co-' + (Chronicle.gmTerm ? Chronicle.gmTerm() : 'GM') + 's', 'dm_only'));
			vis.value = origVis;
			card.appendChild(field('Who can see it', vis));
		}

		// "Opens map": the pin's link, with who can follow it in words, which is
		// whoever can see the pin.
		var opens = links ? links.chooser(isNew ? null : mk, function() {
			return ChronicleMapLinks.audience(curVis(), isNew ? null : mk.visibility_rules);
		}) : null;
		if (opens) {
			card.appendChild(opens.el);
			if (vis) vis.addEventListener('change', function() { opens.refresh(); });
		}

		var row = el('div', 'mp-card-row');
		var save = el('button', 'mp-cbtn mp-cbtn-primary', 'Save');
		save.type = 'button';
		row.appendChild(save);
		// The server allows a scribe to remove only pins they created
		// (created_by is the server's own field), owners any pin.
		if (isNew || isOwner || (isScribe && userID && mk.created_by === userID)) {
			var rm = el('button', 'mp-cbtn', 'Remove');
			rm.type = 'button';
			row.appendChild(rm);
			rm.addEventListener('click', function() {
				if (isNew) { map.closePopup(); return; }
				Chronicle.askHere(rm, { ask: 'Remove this pin?', yes: 'Remove the pin', onYes: function() { deletePin(mk); } });
			});
		}
		card.appendChild(row);

		var more = el('button', 'mp-card-more', 'More options');
		more.type = 'button';
		card.appendChild(more);

		function curVis() { return vis ? vis.value : origVis; }
		save.addEventListener('click', function() {
			var nm = name.value.trim();
			if (!nm) { name.focus(); Chronicle.notify('Give the pin a name', 'error'); return; }
			if (isNew) createPin(draftState, nm, kind.value, curVis(), opens ? opens.value() : '', save);
			else updatePin(mk, nm, kind.value, origKind, curVis(), opens && opens.changed() ? { id: opens.value(), name: opens.nameOf(opens.value()) } : null, save);
		});
		name.addEventListener('keydown', function(e) { if (e.key === 'Enter') { e.preventDefault(); save.click(); } });
		more.addEventListener('click', function() {
			var carry = { name: name.value.trim(), kind: kind.value, vis: curVis() };
			map.closePopup();
			leaveFullscreen();
			if (isNew) openCreateMarker(draftState.x, draftState.y); else openEditMarker(mk);
			if (carry.name) document.getElementById('mk-name').value = carry.name;
			document.getElementById('mk-kind').value = carry.kind;
			// A new pin starts in its kind's colour, as the quick card's does.
			if (isNew && carry.kind) {
				document.getElementById('mk-color').value = kindInfo(carry.kind).color;
				document.getElementById('mk-icon').value = kindInfo(carry.kind).icon;
			}
			document.getElementById('mk-visibility').value = carry.vis;
		});
		return card;
	}

	// ---- Quick-card writes. Each sends only what the person changed. ----
	function createPin(d, nm, kind, visibility, linkedMapID, btn) {
		var body = { name: nm, x: d.x, y: d.y, visibility: visibility };
		if (linkedMapID) body.linked_map_id = linkedMapID;
		if (kind) { body.pin_category = kind; body.color = kindInfo(kind).color; body.icon = kindInfo(kind).icon; }
		btn.disabled = true;
		Chronicle.apiFetch('/campaigns/' + campaignID + '/maps/' + mapID + '/markers', { method: 'POST', body: body })
			.then(function(resp) {
				if (!resp.ok) return resp.json().catch(function() { return {}; }).then(function(e) {
					btn.disabled = false;
					Chronicle.notify(e.message || 'Failed to save pin', 'error');
				});
				return resp.json().then(function(mk) {
					removeDraft();
					// A live refetch can land before this response and already
					// draw the pin; reuse it rather than drawing it twice.
					var drawn = markers.filter(function(m) { return m.id === mk.id; })[0];
					if (drawn) {
						mk = drawn;
					} else {
						markers.push(mk);
						addMarkerToMap(mk);
					}
					if (kind) kindOn[kind] = true;
					syncMarkerVisibility(mk);
					renderPanel();
					openCard(mk, 'read');
				});
			})
			.catch(function(err) { btn.disabled = false; Chronicle.notify('Network error: ' + err.message, 'error'); });
	}

	// link is null when the pin's link is untouched, else { id, name } with an
	// empty id for "Nothing, just a pin" (sent as null, which clears it).
	function updatePin(mk, nm, kind, origKind, visibility, link, btn) {
		var body = {};
		if (nm !== mk.name) body.name = nm;
		if (kind !== origKind) {
			body.pin_category = kind || null;
			var swap = kindSwap(origKind, kind, mk.icon, mk.color);
			if (swap.color) body.color = swap.color;
			if (swap.icon) body.icon = swap.icon;
		}
		if (visibility !== (mk.visibility || 'everyone')) body.visibility = visibility;
		if (link) body.linked_map_id = link.id || null;
		if (!Object.keys(body).length) { openCard(mk, 'read'); return; }
		btn.disabled = true;
		Chronicle.apiFetch('/campaigns/' + campaignID + '/maps/' + mapID + '/markers/' + mk.id, { method: 'PUT', body: body })
			.then(function(resp) {
				if (!resp.ok) return resp.json().catch(function() { return {}; }).then(function(e) {
					btn.disabled = false;
					Chronicle.notify(e.message || 'Failed to save pin', 'error');
				});
				if ('name' in body) mk.name = body.name;
				if ('pin_category' in body) { if (body.pin_category) mk.pin_category = body.pin_category; else delete mk.pin_category; }
				if (body.color) mk.color = body.color;
				if (body.icon) mk.icon = body.icon;
				if ('visibility' in body) mk.visibility = body.visibility;
				if ('linked_map_id' in body) {
					if (link.id) { mk.linked_map_id = link.id; mk.linked_map_name = link.name; }
					else { delete mk.linked_map_id; delete mk.linked_map_name; }
				}
				var lm = leafletMarkers[mk.id];
				if (lm) { lm.setIcon(markerIcon(mk)); bindLabel(lm, mk); }
				syncMarkerVisibility(mk);
				renderPanel();
				openCard(mk, 'read');
			})
			.catch(function(err) { btn.disabled = false; Chronicle.notify('Network error: ' + err.message, 'error'); });
	}

	function deletePin(mk) {
		Chronicle.apiFetch('/campaigns/' + campaignID + '/maps/' + mapID + '/markers/' + mk.id, { method: 'DELETE' })
			.then(function(resp) {
				if (!resp.ok) return resp.json().catch(function() { return {}; }).then(function(e) {
					Chronicle.notify(e.message || 'Failed to remove pin', 'error');
				});
				var lm = leafletMarkers[mk.id];
				if (lm) { (clusterGroup || map).removeLayer(lm); delete leafletMarkers[mk.id]; }
				var at = markers.indexOf(mk);
				if (at >= 0) markers.splice(at, 1);
				map.closePopup();
				renderPanel();
			})
			.catch(function(err) { Chronicle.notify('Network error: ' + err.message, 'error'); });
	}

	// ---- Dropping a pin: a draft marker plus the quick card. Closing the
	// card without saving discards the draft. ----
	function startDraft(x, y) {
		removeDraft();
		var ll = pinLatLng(x, y);
		var marker = L.marker(ll, {
			icon: markerIcon({ icon: 'fa-map-pin', color: KINDS[0].color, visibility: 'everyone' }),
			interactive: false, keyboard: false
		}).addTo(map);
		draft = { x: x, y: y, marker: marker };
		var node = editCard(null, draft);
		draftPopup = showPopup(popupAnchor(x, y), node);
		var first = node.querySelector('input');
		if (first) first.focus();
	}
	function removeDraft() {
		if (!draft) return;
		var d = draft;
		draft = null;
		draftPopup = null;
		map.removeLayer(d.marker);
	}
	map.on('popupclose', function(e) {
		if (draft && e.popup === draftPopup) removeDraft();
		if (editPopup && e.popup === editPopup) {
			editPopup = null;
			editingMarkerID = null;
			releaseMarkerGuard();
		}
	});

	// ---- Fly to a pin and open its card (search results, pin list) ----
	function flyToMarker(mk) {
		var lm = leafletMarkers[mk.id];
		if (!lm) return;
		var done = false;
		function show() { if (done) return; done = true; openCard(mk, 'read'); }
		if (clusterGroup && clusterGroup.hasLayer(lm)) {
			clusterGroup.zoomToShowLayer(lm, show);
			return;
		}
		var ll = lm.getLatLng();
		var z = Math.min(map.getMaxZoom(), Math.max(map.getZoom(), fitZoom() + 1.5));
		if (reduceMotion) {
			map.setView(ll, z, { animate: false });
			show();
			return;
		}
		map.once('moveend', show);
		map.flyTo(ll, z, { duration: 0.6 });
		setTimeout(show, 900);
	}

	// ===== Floating controls =====
	var wrap = document.getElementById('map-wrap');
	function $id(id) { return document.getElementById(id); }
	var tool = 'move';
	var drawShape = 'freehand';
	var drawColor = '#2563eb';
	var drawWidth = 4;
	// Until a colour is picked the highlighter stays yellow (the drawing module
	// reads this through setStyle).
	var colorPicked = false;
	var SHADOW_HINT = 'Drag a box over what players should not make out';
	var SHAPE_HINT = {
		freehand: 'Drag to draw a line',
		arrow: 'Drag from the tail to the tip',
		rectangle: 'Click one corner, then the opposite corner',
		ellipse: 'Click the centre, then click the edge',
		polygon: 'Click each corner, double-click to finish',
		highlight: 'Drag over what matters',
		callout: 'Click where the speech bubble goes',
		text: 'Click where the label goes',
		road: 'Click each place in order; click the last one again or press Enter to finish · Backspace takes back a stop'
	};
	// The step hint names the number the next click places.
	function isPaletteShape(s) { return typeof s === 'string' && s.indexOf('pal:') === 0; }
	function shapeHint(shape) {
		if (isPaletteShape(shape)) {
			var S = window.ChronicleMapShapes;
			var k = S && S.kindOf(shape.slice(4));
			return (k ? k.hint : 'Place a shape') + ' · Alt skips the grid';
		}
		if (shape === 'step') {
			var A = window.ChronicleMapAnnotations;
			var n = draw() && draw().nextStep ? draw().nextStep() : 1;
			return A ? A.stepHint(n) : 'Click to place a numbered step';
		}
		return SHAPE_HINT[shape];
	}
	function draw() { return window.chronicleMap && window.chronicleMap.draw; }

	// Zoom: 100% is the whole map fitted to the view, so the number means
	// the same thing on every map regardless of image size.
	function fitZoom() { return map.getBoundsZoom(bounds, false); }
	// The Futuristic frame's live readout shares the zoom figure and the
	// pointer position (percent of the image in thousandths, so it reads
	// 000-1000 on any map). Both elements only exist inside that frame.
	var frameEl = document.getElementById('mp-frame');
	var hudZoom = frameEl && frameEl.querySelector('.mp-hudzoom');
	var hudPos = frameEl && frameEl.querySelector('.mp-hudpos');
	function pad3(n) { n = Math.round(n); return (n < 100 ? (n < 10 ? '00' : '0') : '') + n; }
	if (hudPos) map.on('mousemove', function(e) {
		var p = latLngToPercent(e.latlng);
		hudPos.textContent = 'X ' + pad3(p.x * 10) + '  Y ' + pad3(p.y * 10);
	});
	function updateZoomLabel() {
		var pct = Math.round(Math.pow(2, map.getZoom() - fitZoom()) * 100);
		$id('mp-zoom-level').textContent = pct + '%';
		if (hudZoom) hudZoom.textContent = 'ZOOM ' + pct + '%';
	}
	map.on('zoom zoomend resize', updateZoomLabel);
	updateZoomLabel();
	setTimeout(updateZoomLabel, 150);
	$id('mp-zoom-in').addEventListener('click', function() { map.zoomIn(); });
	$id('mp-zoom-out').addEventListener('click', function() { map.zoomOut(); });
	$id('mp-fit').addEventListener('click', function() { map.fitBounds(bounds, { animate: !reduceMotion }); });

	// Full screen on the map wrapper (popups and controls live inside it).
	var fsBtn = $id('mp-fullscreen');
	var fsSupported = !!(document.fullscreenEnabled && wrap.requestFullscreen);
	if (!fsSupported) {
		fsBtn.hidden = true;
	} else {
		fsBtn.addEventListener('click', function() {
			if (document.fullscreenElement) document.exitFullscreen().catch(function() {});
			else wrap.requestFullscreen().catch(function() {});
		});
		listen(document, 'fullscreenchange', function() {
			// The wrapper's size changed under Leaflet; re-measure.
			setTimeout(function() { if (!destroyed) { map.invalidateSize(); updateZoomLabel(); } }, 100);
		});
	}
	function leaveFullscreen() {
		if (document.fullscreenElement && document.exitFullscreen) document.exitFullscreen().catch(function() {});
	}

	// Hint bar.
	var hintEl = $id('mp-hint');
	function setHint(msg) {
		if (!msg) { hintEl.hidden = true; return; }
		hintEl.textContent = msg + ' · Esc to stop';
		hintEl.hidden = false;
	}

	// Popovers beside the tool rail (draw shapes, colour and line).
	var flyDraw = $id('mp-fly-draw');
	var flyStyle = $id('mp-fly-style');
	var flyShadow = $id('mp-fly-shadow');
	var flyShapes = $id('mp-fly-shapes');
	var flyHex = $id('mp-fly-hex');
	var makeHexBtn = $id('mp-make-hex');
	function closePopovers() {
		var any = false;
		[flyDraw, flyStyle, flyShadow, flyShapes, flyHex].forEach(function(f) {
			if (f && !f.hidden) { f.hidden = true; any = true; }
		});
		if (makeHexBtn) makeHexBtn.setAttribute('aria-expanded', 'false');
		document.querySelectorAll('[data-tool="draw"], [data-tool="shadow"], [data-tool="shapes"]').forEach(function(b) {
			b.setAttribute('aria-expanded', 'false');
		});
		var sb = $id('mp-style-btn');
		if (sb) sb.setAttribute('aria-expanded', 'false');
		return any;
	}
	function openPopover(f, btn) {
		var wasOpen = !f.hidden;
		closePopovers();
		if (wasOpen) return;
		f.hidden = false;
		btn.setAttribute('aria-expanded', 'true');
	}

	function syncRail() {
		var placing = tool === 'draw' && isPaletteShape(drawShape);
		document.querySelectorAll('[data-tool]').forEach(function(b) {
			var on = b.dataset.tool === tool;
			// Draw and Shapes both run the drawing module's tool state.
			if (b.dataset.tool === 'draw') on = tool === 'draw' && !placing;
			if (b.dataset.tool === 'shapes') on = placing;
			b.setAttribute('aria-pressed', on ? 'true' : 'false');
		});
		document.querySelectorAll('[data-pshape]').forEach(function(b) {
			b.setAttribute('aria-pressed', placing && drawShape === 'pal:' + b.dataset.pshape ? 'true' : 'false');
		});
		// The Draw button wears the chosen shape's icon, copied from the picker.
		var db = document.querySelector('[data-tool="draw"]');
		var src = isPaletteShape(drawShape) ? null : document.querySelector('[data-shape="' + drawShape + '"]');
		var srcIcon = src && src.querySelector('i, svg');
		var dbIcon = db && db.querySelector('i, svg');
		if (srcIcon && dbIcon && dbIcon.getAttribute('data-shape-icon') !== drawShape) {
			var copy = srcIcon.cloneNode(true);
			copy.setAttribute('data-shape-icon', drawShape);
			db.replaceChild(copy, dbIcon);
		}
		document.querySelectorAll('[data-shape]').forEach(function(b) {
			b.setAttribute('aria-pressed', (tool === 'draw' && b.dataset.shape === drawShape) ? 'true' : 'false');
		});
		// Pictures can be picked only under the move tool.
		if (draw() && draw().pictureSelectMode) draw().pictureSelectMode(tool === 'move');
		// The drawing module sets its own crosshair while a shape tool runs.
		if (tool === 'pin') map.getContainer().style.cursor = 'crosshair';
		else if (tool === 'move') map.getContainer().style.cursor = '';
	}

	// measureTool is the Measure module once it has loaded.
	function measureTool() { return viewerCtx && viewerCtx.measure; }
	function setTool(t) {
		// Move, Hexes and Measure are everyone's; the rest are scribes'.
		if (!isScribe && t !== 'hex' && t !== 'measure') t = 'move';
		if (t === 'hex' && !hexesOn()) t = 'move';
		if (t === 'measure' && !measureTool()) t = 'move';
		closePopovers();
		if (t !== 'draw' && t !== 'shadow' && draw()) draw().cancel();
		tool = t;
		if (t === 'pin') setHint('Click the map to drop a pin');
		else if (t === 'draw') setHint(shapeHint(drawShape));
		else if (t === 'shadow') setHint(SHADOW_HINT);
		else if (t !== 'hex' && t !== 'measure') setHint('');
		syncRail();
		// The hex and measure modules set their own hints, so they run after
		// the one above; the one being put down goes first.
		if (t !== 'measure' && measureTool()) measureTool().setActive(false);
		if (viewerCtx && viewerCtx.hexes) viewerCtx.hexes.setActive(t === 'hex');
		if (t === 'measure') measureTool().setActive(true);
	}
	function startShape(shape) {
		if (!draw()) { Chronicle.notify('Drawing tools are still loading', 'error'); return; }
		closePopovers();
		drawShape = shape;
		tool = 'draw';
		if (viewerCtx && viewerCtx.hexes) viewerCtx.hexes.setActive(false);
		if (measureTool()) measureTool().setActive(false);
		draw().setStyle({ color: drawColor, width: drawWidth, picked: colorPicked });
		draw().start(shape);
		setHint(shapeHint(shape));
		syncRail();
	}

	// Hide under shadow: the strength is chosen in the flyout, which then
	// starts the drag-a-box tool in the drawing module.
	function startShadow(strength) {
		if (!draw()) { Chronicle.notify('Drawing tools are still loading', 'error'); return; }
		closePopovers();
		draw().setShadowStrength(strength);
		tool = 'shadow';
		if (viewerCtx && viewerCtx.hexes) viewerCtx.hexes.setActive(false);
		if (measureTool()) measureTool().setActive(false);
		draw().start('shadow');
		setHint(SHADOW_HINT);
		syncRail();
	}
	// Everyone's rail holds Move, Measure and (on a hex map) Hexes; the rest
	// exist only for scribes.
	document.querySelectorAll('[data-tool]').forEach(function(b) {
		b.addEventListener('click', function() {
			var t = b.dataset.tool;
			if (t === 'draw') { openPopover(flyDraw, b); return; }
			if (t === 'shapes') { openPopover(flyShapes, b); return; }
			if (t === 'shadow') { openPopover(flyShadow, b); return; }
			setTool(tool === t && t !== 'move' ? 'move' : t);
		});
	});
	if (canShadow) {
		document.querySelectorAll('[data-shadow-strength]').forEach(function(b) {
			b.addEventListener('click', function() { startShadow(parseFloat(b.dataset.shadowStrength)); });
		});
	}
	// Drawing tools exist only when the viewer may draw on this map.
	if (canDraw) {
		document.querySelectorAll('[data-shape]').forEach(function(b) {
			b.addEventListener('click', function() { startShape(b.dataset.shape); });
		});
		document.querySelectorAll('[data-pshape]').forEach(function(b) {
			b.addEventListener('click', function() { startShape('pal:' + b.dataset.pshape); });
		});
		// Add a picture: the campaign media picker (a widget on this button)
		// reports the choice, which the drawing module drops on the view.
		var pictureBtn = $id('mp-add-picture');
		if (pictureBtn) {
			// The picker's slide-out lives outside the full-screen element.
			pictureBtn.addEventListener('click', leaveFullscreen);
			pictureBtn.addEventListener('media-picker:select', function(ev) {
				var d = ev.detail || {};
				if (!d.id) return;
				if (!draw() || !draw().addPicture) { Chronicle.notify('Drawing tools are still loading', 'error'); return; }
				setTool('move');
				draw().addPicture({ id: d.id, url: d.url });
			});
		}
		var styleBtn = $id('mp-style-btn');
		styleBtn.addEventListener('click', function() { openPopover(flyStyle, styleBtn); });
		function syncStyle() {
			$id('mp-style-swatch').style.background = drawColor;
			flyStyle.querySelectorAll('[data-color]').forEach(function(b) {
				b.setAttribute('aria-pressed', b.dataset.color === drawColor ? 'true' : 'false');
			});
			flyStyle.querySelectorAll('[data-width]').forEach(function(b) {
				b.setAttribute('aria-pressed', parseInt(b.dataset.width, 10) === drawWidth ? 'true' : 'false');
			});
		}
		flyStyle.querySelectorAll('[data-color]').forEach(function(b) {
			b.addEventListener('click', function() {
				drawColor = b.dataset.color;
				colorPicked = true;
				if (draw()) draw().setStyle({ color: drawColor, picked: true });
				syncStyle();
			});
		});
		flyStyle.querySelectorAll('[data-width]').forEach(function(b) {
			b.addEventListener('click', function() {
				drawWidth = parseInt(b.dataset.width, 10);
				if (draw()) draw().setStyle({ width: drawWidth });
				syncStyle();
			});
		});
		syncStyle();
		var undoBtn = $id('mp-undo');
		undoBtn.addEventListener('click', function() { if (draw()) draw().undo(); });
		undoBtn.disabled = true;
		window.__mpUndoChange = function(n) { undoBtn.disabled = n === 0; };
		syncRail();
	}

	// ---- Pins & layers panel ----
	var panel = $id('mp-layers');
	var layersBtn = $id('mp-layers-btn');
	var drawingCount = 0;
	// nopicGone: the no-picture card has been answered, or the map has
	// content, so it must not come back on this page view.
	var nopicGone = false;
	var nopicChecked = false;
	function nopicContentChanged(fromCheck) {
		var card = document.getElementById('mp-nopic');
		if (!card) return;
		if (markers.length || drawingCount) nopicGone = true;
		if (fromCheck !== false) nopicChecked = true;
		card.hidden = nopicGone || !nopicChecked;
	}
	function dot(color) { return '<span class="mp-dot" style="background:' + escapeAttr(color) + '"></span>'; }
	function renderPanel() {
		nopicContentChanged(false);
		if (!panel) return;
		var focusKey = document.activeElement && panel.contains(document.activeElement)
			? document.activeElement.getAttribute('data-key') : null;
		var counts = {};
		var hiddenCount = 0;
		markers.forEach(function(mk) {
			var k = kindOf(mk);
			counts[k] = (counts[k] || 0) + 1;
			if (mk.visibility === 'dm_only') hiddenCount++;
		});
		var html = '<div class="mp-sec"><h3>Show on map</h3>';
		KINDS.concat(counts.other ? [OTHER_KIND] : []).forEach(function(k) {
			html += '<button type="button" class="mp-tg" data-key="kind-' + k.id + '" data-kind="' + k.id + '" aria-pressed="' + kindOn[k.id] + '">'
				+ dot(k.color) + '<span>' + escapeHtml(k.label) + '</span><span class="mp-n">' + (counts[k.id] || 0) + '</span></button>';
		});
		html += '<button type="button" class="mp-tg" data-key="drawings" data-toggle="drawings" aria-pressed="' + showDrawings + '">'
			+ '<i class="fa-solid fa-pen mp-eye"></i><span>Drawings</span><span class="mp-n">' + drawingCount + '</span></button>';
		if (isScribe && (canDmOnly || hiddenCount > 0)) {
			html += '<button type="button" class="mp-tg" data-key="hidden" data-toggle="hidden" aria-pressed="' + showHiddenPins + '">'
				+ '<i class="fa-solid fa-eye-slash mp-eye"></i><span>Pins hidden from players</span><span class="mp-n">' + hiddenCount + '</span></button>';
		}
		html += '</div><div class="mp-sec"><h3>All pins</h3>';
		var list = markers.filter(pinShown).sort(function(a, b) { return (a.name || '').localeCompare(b.name || ''); });
		if (!list.length) html += '<p class="mp-empty">No pins to show</p>';
		list.forEach(function(mk) {
			html += '<button type="button" class="mp-pl" data-key="pin-' + escapeAttr(mk.id) + '" data-id="' + escapeAttr(mk.id) + '">'
				+ dot(kindInfo(mk.pin_category).color) + '<span class="mp-pl-name">' + escapeHtml(mk.name) + '</span>'
				+ (mk.visibility === 'dm_only' ? '<em>hidden</em>' : '') + '</button>';
		});
		html += '</div>';
		panel.innerHTML = html;
		if (focusKey) {
			var again = panel.querySelector('[data-key="' + focusKey.replace(/"/g, '') + '"]');
			if (again) again.focus();
		}
	}
	panel.addEventListener('click', function(e) {
		var b = e.target.closest('button');
		if (!b) return;
		if (b.dataset.kind) { kindOn[b.dataset.kind] = !kindOn[b.dataset.kind]; applyFilters(); return; }
		if (b.dataset.toggle === 'drawings') {
			showDrawings = !showDrawings;
			if (draw()) draw().setVisible(showDrawings);
			renderPanel();
			return;
		}
		if (b.dataset.toggle === 'hidden') { showHiddenPins = !showHiddenPins; applyFilters(); return; }
		if (b.dataset.id) {
			var mk = markers.filter(function(m) { return m.id === b.dataset.id; })[0];
			if (mk) flyToMarker(mk);
		}
	});
	layersBtn.addEventListener('click', function() {
		var open = panel.hidden;
		if (open && window.__mpCloseSheet) window.__mpCloseSheet();
		panel.hidden = !open;
		layersBtn.setAttribute('aria-expanded', open ? 'true' : 'false');
		if (open) renderPanel();
	});
	function closePanel() {
		if (panel.hidden) return false;
		panel.hidden = true;
		layersBtn.setAttribute('aria-expanded', 'false');
		return true;
	}

	// ---- Grid overlay: an SVG laid over the map picture in map
	// coordinates (a Leaflet layer, not CSS), so it scales and pans with
	// the map. Size is measured as if the map were 1000 wide, so the same
	// number looks the same on any picture. The line keeps a constant
	// 1px width at every zoom (non-scaling stroke). ----
	var gridLayer = null;
	var gridPending = null;
	// True while the hex module draws the hex lines itself, so there is one set
	// of lines, not two. If that module never loads this stays false and the
	// plain grid below keeps drawing.
	var hexLinesOwned = false;
	var viewerCtx = null;
	map.createPane('mpGrid');
	map.getPane('mpGrid').style.zIndex = 405;
	map.getPane('mpGrid').style.pointerEvents = 'none';
	function gridPath(kind, cell) {
		var d = '', x, y;
		if (kind === 'square') {
			for (x = 0; x <= w; x += cell) d += 'M' + x.toFixed(1) + ' 0V' + h;
			for (y = 0; y <= h; y += cell) d += 'M0 ' + y.toFixed(1) + 'H' + w;
			return d;
		}
		var r = cell / 2, hw = Math.sqrt(3) * r;
		for (var row = 0; row * 1.5 * r < h + r; row++) {
			for (var col = 0; col * hw < w + hw; col++) {
				var cx = col * hw + (row % 2 ? hw / 2 : 0), cy = row * 1.5 * r;
				d += 'M' + cx.toFixed(1) + ' ' + (cy - r).toFixed(1);
				for (var i = 1; i <= 6; i++) {
					var a = Math.PI / 3 * i - Math.PI / 2;
					d += 'L' + (cx + r * Math.cos(a)).toFixed(1) + ' ' + (cy + r * Math.sin(a)).toFixed(1);
				}
			}
		}
		return d;
	}
	function drawGrid() {
		if (gridLayer) { map.removeLayer(gridLayer); gridLayer = null; }
		if (D.grid_type !== 'square' && D.grid_type !== 'hex') return;
		if (D.grid_type === 'hex' && hexLinesOwned) return;
		var cell = D.grid_size * w / 1000;
		// A guard against a degenerate picture shape making millions of cells.
		var cells = (w / cell + 2) * (h / (cell * (D.grid_type === 'hex' ? 0.75 : 1)) + 2);
		if (!(cell >= 2) || cells > 60000) return;
		var ns = 'http://www.w3.org/2000/svg';
		var svg = document.createElementNS(ns, 'svg');
		svg.setAttribute('xmlns', ns);
		svg.setAttribute('viewBox', '0 0 ' + w + ' ' + h);
		svg.setAttribute('preserveAspectRatio', 'none');
		var path = document.createElementNS(ns, 'path');
		path.setAttribute('d', gridPath(D.grid_type, cell));
		path.setAttribute('fill', 'none');
		path.setAttribute('stroke', '#241c10');
		path.setAttribute('stroke-opacity', String(D.grid_strength / 100));
		path.setAttribute('stroke-width', '1');
		path.setAttribute('vector-effect', 'non-scaling-stroke');
		svg.appendChild(path);
		gridLayer = L.svgOverlay(svg, bounds, { pane: 'mpGrid', interactive: false, className: 'mp-grid' }).addTo(map);
	}
	// Slider drags redraw at most once a frame.
	function drawGridSoon() {
		if (gridPending) return;
		gridPending = requestAnimationFrame(function() { gridPending = null; drawGrid(); syncHexes(); });
	}
	drawGrid();

	// The hex layer is its own module, loaded the first time a map has hexes
	// (including when the owner switches the grid to hex in the settings
	// sheet). Once loaded it follows the display settings through refresh().
	var hexesLoading = false;
	var pendingHexOpen = null;
	function hexesOn() { return !!(viewerCtx && viewerCtx.hexes && viewerCtx.hexes.isOn()); }
	function syncHexes() {
		if (destroyed || !viewerCtx) return;
		if (viewerCtx.hexes) { if (D.grid_type === 'hex') startLiveSocket(); viewerCtx.hexes.refresh(); return; }
		if (D.grid_type !== 'hex' || hexesLoading) return;
		startLiveSocket();
		hexesLoading = true;
		// The terrain art is optional: without it every map draws Simple.
		var art = cfg.dataset.hexArtSrc ? loadScript(cfg.dataset.hexArtSrc).catch(function() {}) : Promise.resolve();
		Promise.all([art, loadScript(cfg.dataset.hexLookSrc)]).then(function() { return loadScript(cfg.dataset.hexesSrc); }).then(function() {
			hexesLoading = false;
			if (destroyed || !window.ChronicleMapHexes || !viewerCtx) return;
			try { window.ChronicleMapHexes.init(viewerCtx); } catch (err) { console.error('[map-viewer] hexes failed:', err); }
			if (pendingHexOpen && viewerCtx.hexes) { var m = pendingHexOpen; pendingHexOpen = null; viewerCtx.hexes.open(m); }
		}).catch(function() {
			// Hexes are an add-on: without the module the plain grid still shows.
			hexesLoading = false;
		});
	}

	// ---- What the hexes cover: the whole map, or one picture ----
	// The layer's picture lives on the hex layer (not in display settings), so
	// it is changed through its own endpoint. Every route in goes through
	// setHexCover so the grid type, the grid size, the confirm and the picture
	// are decided in one place: the rail flyout, the picture bar and Take the
	// hexes off apply at once; the settings sheet stages the choice in
	// D.hex_anchor and applies it on Save.
	var hexBase = '/campaigns/' + campaignID + '/maps/' + mapID + '/hexes';
	// The picture the server says the layer covers; null is the whole map.
	var hexAnchor = null;
	// The layer's saved fog switch; the settings sheet stages a change in D.hex_fog.
	var hexFog = false;
	// The layer's saved travel figures; the settings sheet stages changes in
	// D.hex_miles and D.hex_speed.
	var hexMiles = 6, hexSpeed = 24;
	// The map's saved terrain art; the settings sheet stages a change in D.hex_art.
	var hexArt = 'detailed';
	// The live hex connection's state (see startLiveSocket); declared up here
	// because syncHexes can run before the connection code below does.
	var liveSocket = null, liveSocketTries = 0, liveSocketTimer = null, liveSocketLost = false;
	var hexCoverSubs = [];
	var savedMapName = '';
	// About twenty hexes across a picture, whatever its size; the Hexes tool's
	// Size steps go larger and smaller from there.
	var PICTURE_GRID_SIZE = 58;
	var RELAY_CONFIRM = { ask: 'Lay the painted hexes out again?', detail: 'Painted hexes stay where they are in the grid, so they may land on different spots.', yes: 'Go ahead', danger: false };
	function hexCoverNotify() { hexCoverSubs.slice().forEach(function(fn) { fn(); }); }
	function hexPictureList() { return viewerCtx && viewerCtx.pictures ? viewerCtx.pictures.list() : []; }
	// Pictures have no name of their own, so people meet them as Picture 1, 2,
	// ... in stacking order.
	function pictureName(i) { return 'Picture ' + (i + 1); }

	// Whether the layer holds painted hexes. The loaded module knows; without
	// it the answer comes from the server, and a failed lookup counts as "has
	// hexes" so the re-lay warning is never skipped on a guess.
	async function hexHasCells() {
		if (viewerCtx && viewerCtx.hexes && viewerCtx.hexes.hasCells) return viewerCtx.hexes.hasCells();
		try {
			var res = await Chronicle.apiFetch(hexBase);
			if (!res.ok) return true;
			var data = await res.json();
			return !data || !data.cells || data.cells.length > 0;
		} catch (err) { return true; }
	}
	var HIDDEN_PICTURE_CONFIRM = { ask: 'Show these hexes to players?', detail: 'Hexes painted on this hidden picture will become visible to players.', yes: 'Show them' };
	var TAKE_OFF_CONFIRM = { ask: 'Take the hexes off this map?', detail: 'Painted hexes are kept, so making it a hex map again brings them back.', yes: 'Take them off' };
	// ask asks at the control just pressed (Chronicle.askFirst), never in the
	// browser's own pop-up; resolves true on the go-ahead.
	function ask(q) { return Chronicle.askFirst(null, q); }
	// Moving the hexes off a dm_only picture onto something players can see
	// would publish whatever was painted while it was hidden.
	function hexCoverReveals(newId) {
		if (hexAnchor === null || newId === hexAnchor) return false;
		var cur = hexPictureList().filter(function(p) { return p.id === hexAnchor; })[0];
		if (!cur || cur.visibility !== 'dm_only') return false;
		var next = newId === null ? null : hexPictureList().filter(function(p) { return p.id === newId; })[0];
		return !next || next.visibility !== 'dm_only';
	}
	function apiPut(url, body) {
		return Chronicle.apiFetch(url, { method: 'PUT', body: body }).then(function(res) {
			if (res.ok) return true;
			return res.json().catch(function() { return {}; }).then(function(err) {
				Chronicle.notify(err.message || 'Could not save that change', 'error');
				return false;
			});
		}).catch(function() { Chronicle.notify('Could not save that change', 'error'); return false; });
	}
	// putDisplay saves display_settings groups on their own. The name is
	// required by the endpoint and may have been renamed since the page
	// loaded, so the current one is read just before writing; the stamp
	// makes a rename that lands in between a conflict instead of a revert.
	function putGrid(type, size) {
		return putDisplay({ grid: { type: type, size: size, strength: savedD.grid_strength } });
	}
	async function putDisplay(groups) {
		var body = { name: savedMapName, display_settings: groups };
		try {
			var res = await Chronicle.apiFetch('/campaigns/' + campaignID + '/maps/' + mapID + '/meta');
			if (res.ok) {
				var meta = await res.json();
				if (meta && meta.name) body.name = meta.name;
				if (meta && meta.updated_at) body.expected_updated_at = meta.updated_at;
			}
		} catch (err) { /* fall back to the name this page loaded with */ }
		return apiPut('/campaigns/' + campaignID + '/maps/' + mapID, body);
	}
	// openHexes shows the Hexes tool, now if the module is up, else once it is.
	function openHexes(mode) {
		if (viewerCtx && viewerCtx.hexes) viewerCtx.hexes.open(mode);
		else pendingHexOpen = mode;
	}
	function adoptGrid(type, size) {
		[D, savedD].forEach(function(o) { o.grid_type = type; o.grid_size = size; delete o.hex_anchor; });
	}

	// setHexCover makes the map a hex map covering the whole map (id null) or
	// the picture id, and resolves true once it is saved. Painted hexes are
	// keyed by position, so a different cover or size lays them out on
	// different spots; that is confirmed first when any exist.
	async function setHexCover(id, mode) {
		// Only the owner can change the grid; a DM who may pin the hexes keeps the size.
		var newSize = !isOwner ? savedD.grid_size : id ? PICTURE_GRID_SIZE : Math.max(savedD.grid_size, 60);
		var wasHex = savedD.grid_type === 'hex';
		if (!wasHex && !isOwner) { Chronicle.notify('Only the campaign owner can turn the hex grid on', 'error'); return false; }
		var coverChanges = id !== hexAnchor;
		var sizeChanges = newSize !== savedD.grid_size;
		if ((coverChanges || sizeChanges) && await hexHasCells() && !(await ask(RELAY_CONFIRM))) return false;
		if (hexCoverReveals(id) && !(await ask(HIDDEN_PICTURE_CONFIRM))) return false;
		// The picture first: if it is refused nothing else has changed.
		if (coverChanges && !await apiPut(hexBase + '/layer', { anchor_drawing_id: id })) return false;
		if ((!wasHex || sizeChanges) && !await putGrid('hex', newSize)) return false;
		hexAnchor = id;
		adoptGrid('hex', newSize);
		// The server turned the picture upright; show it so without a reload.
		if (id && viewerCtx && viewerCtx.pictures) viewerCtx.pictures.straighten(id);
		applyDisplay();
		if (viewerCtx && viewerCtx.hexes) viewerCtx.hexes.reloadLayer();
		openHexes(mode || 'look');
		hexCoverNotify();
		return true;
	}

	// takeHexesOff puts the layer back on the whole map and turns the grid off.
	// The painted hexes stay stored, so turning hexes back on finds them.
	async function takeHexesOff() {
		if (!isOwner) return false;
		if (!(await ask(hexCoverReveals(null) ? HIDDEN_PICTURE_CONFIRM : TAKE_OFF_CONFIRM))) return false;
		if (hexAnchor !== null && !await apiPut(hexBase + '/layer', { anchor_drawing_id: null })) return false;
		if (!await putGrid('none', savedD.grid_size)) return false;
		hexAnchor = null;
		adoptGrid('none', savedD.grid_size);
		applyDisplay();
		hexCoverNotify();
		return true;
	}

	var hexCover = {
		carries: function(id) { return D.grid_type === 'hex' && hexAnchor === id; },
		// Owner or DM access may pin hexes to a picture; turning the grid on is
		// the owner's alone, so a DM sees the button only on a hex map.
		canTurn: function() { return canDmOnly && (isOwner || savedD.grid_type === 'hex'); },
		canTakeOff: function() { return isOwner; },
		turnInto: function(id) { return setHexCover(id, 'paint'); },
		open: function() { openHexes('look'); },
		takeOff: function() { return takeHexesOff(); },
		onChange: function(fn) { hexCoverSubs.push(fn); },
		// The grid size is the owner's, as in the settings sheet. The Hexes
		// tool previews a size while its slider moves and saves it on release.
		canResize: function() { return isOwner && savedD.grid_type === 'hex'; },
		size: function() { return D.grid_size; },
		previewSize: function(size) { D.grid_size = size; applyDisplay(); },
		saveSize: function(size) { return saveHexSize(size); }
	};

	// saveHexSize keeps a size the Hexes tool previewed, after the usual
	// re-lay confirm; a refusal puts the saved size back on screen.
	async function saveHexSize(size) {
		if (size === savedD.grid_size) return true;
		var ok = !(await hexHasCells()) || await ask(RELAY_CONFIRM);
		if (ok) ok = await putGrid('hex', size);
		if (ok) savedD.grid_size = size;
		// A step taken while this one saved stays on screen; its own save follows.
		else D.grid_size = savedD.grid_size;
		applyDisplay();
		window.__mpSyncFog && window.__mpSyncFog();
		return ok;
	}

	// The rail's "Make a hex map" button, shown while the grid is not hexes.
	function syncMakeHex() { if (makeHexBtn) makeHexBtn.hidden = D.grid_type === 'hex'; }
	function buildHexFlyout() {
		flyHex.textContent = '';
		var label = document.createElement('div');
		label.className = 'mp-fly-label';
		label.textContent = 'Make a hex map';
		flyHex.appendChild(label);
		var HEX_PATH = 'M12 3l8 4.5v9L12 21l-8-4.5v-9z';
		function item(title, sub, id, mode) {
			var b = document.createElement('button');
			b.type = 'button';
			b.className = 'mp-mrow';
			var ico = document.createElement('span');
			ico.className = 'mp-mrow-ico';
			ico.innerHTML = '<svg class="mp-hexico" viewBox="0 0 24 24" aria-hidden="true"><path d="' + HEX_PATH + '"/></svg>';
			var txt = document.createElement('span');
			txt.className = 'mp-mrow-txt';
			var t = document.createElement('b');
			t.textContent = title;
			t.title = title;
			var s = document.createElement('small');
			s.textContent = sub;
			txt.appendChild(t);
			txt.appendChild(s);
			b.appendChild(ico);
			b.appendChild(txt);
			b.addEventListener('click', function() { closePopovers(); setHexCover(id, mode); });
			flyHex.appendChild(b);
		}
		var pics = hexPictureList();
		item('Whole map', 'Hexes cover everything', null, 'look');
		pics.forEach(function(p, i) { item(pictureName(i), 'Hexes cover just this picture', p.id, 'paint'); });
		var help = document.createElement('div');
		help.className = 'mp-fly-help';
		help.textContent = pics.length
			? 'You can also click any picture and choose Turn into a hex map.'
			: 'Add a picture first to turn just that picture into a hex map.';
		flyHex.appendChild(help);
	}
	if (makeHexBtn && flyHex) {
		makeHexBtn.addEventListener('click', function() { buildHexFlyout(); openPopover(flyHex, makeHexBtn); });
	}
	syncMakeHex();

	// ---- Map settings sheet (owners). Every change previews on the map
	// behind it straight away; Save sends the changed groups in one PUT
	// (display_settings is partial per group), Cancel puts the map back. ----
	var sheet = $id('mp-sheet');
	var gear = $id('mp-settings-btn');
	var mapContainerEl = $id('map-container');
	var themeBg = mapContainerEl.style.backgroundColor;
	function cloneD(o) { return JSON.parse(JSON.stringify(o)); }

	// What each display_settings group looks like for a given resolved state.
	// Values equal to the default are stored as nothing by the server, so
	// these send the person's choice as it is.
	function groupsOf(R) {
		return {
			frame: { style: R.frame_source === 'map' ? R.frame : '', tint: R.tint },
			pins: { finish: R.pin_finish, style: R.pin_style, size: R.pin_size, labels: R.pin_labels },
			kinds: (function() {
				var o = {};
				R.kinds.forEach(function(k) { o[k.id] = { label: k.label, color: k.color }; });
				return o;
			})(),
			grid: { type: R.grid_type, size: R.grid_size, strength: R.grid_strength },
			open: R.open_mode === 'spot'
				? { mode: 'spot', x: R.open_x, y: R.open_y, zoom: R.open_zoom }
				: { mode: R.open_mode },
			draw: { who: R.draw_who },
			hexes: { party_who: R.party_who }
		};
	}

	function syncKindSelects() {
		var sel = document.getElementById('mk-kind');
		if (!sel) return;
		KINDS.forEach(function(k) {
			for (var i = 0; i < sel.options.length; i++) {
				if (sel.options[i].value === k.id) sel.options[i].textContent = k.label;
			}
		});
	}
	syncKindSelects();

	// Push D onto the live map: frame, tint, pins, kinds and grid.
	function applyDisplay() {
		if (frameEl) {
			frameEl.setAttribute('data-frame', D.frame);
			frameEl.setAttribute('data-tint', D.tint ? '1' : '0');
		}
		refreshPins();
		syncKindSelects();
		renderPanel();
		syncMakeHex();
		drawGridSoon();
	}

	if (sheet) {
		var sInputs = {
			name: $id('ms-name'), desc: $id('ms-description'),
			tint: $id('ms-tint'), gridSize: $id('ms-grid-size'), gridStrength: $id('ms-grid-strength')
		};
		var bgPicker = $id('ms-background-color');
		var bgFlag = $id('ms-background-color-set');
		var imgChanged = false;
		var origName = sInputs.name.value;
		savedMapName = origName;
		var origDesc = sInputs.desc.value;

		function viewNow() {
			var c = latLngToPercent(map.getCenter());
			return { x: c.x, y: c.y, zoom: map.getZoom() - fitZoom() };
		}
		function useCurrentView() {
			var v = viewNow();
			D.open_x = v.x; D.open_y = v.y; D.open_zoom = v.zoom;
			syncSheet();
		}

		// Reflect D into the controls.
		// "Hexes cover" has a chip for the whole map and one per picture. The
		// choice is staged in D.hex_anchor (the hex module previews it) and saved
		// with the rest; Cancel drops it with the other previews.
		function renderHexCover() {
			var row = $id('ms-hex');
			var box = $id('ms-hexcover');
			if (!row || !box) return;
			row.hidden = D.grid_type !== 'hex';
			box.textContent = '';
			var cur = Object.prototype.hasOwnProperty.call(D, 'hex_anchor') ? D.hex_anchor : hexAnchor;
			function chip(text, id) {
				var b = document.createElement('button');
				b.type = 'button';
				b.className = 'mp-chip';
				b.dataset.hc = id === null ? 'whole' : id;
				b.setAttribute('aria-pressed', cur === id ? 'true' : 'false');
				b.textContent = text;
				box.appendChild(b);
			}
			chip('The whole map', null);
			hexPictureList().forEach(function(p, i) { chip('Just “' + pictureName(i) + '”', p.id); });
		}
		hexCoverSubs.push(function() { if (!sheet.hidden) renderHexCover(); });

		function syncSheet() {
			sheet.querySelectorAll('.mp-chip').forEach(function(b) {
				if (b.dataset.hc !== undefined) return;
				var cur = b.dataset.k === 'hex_art' && !Object.prototype.hasOwnProperty.call(D, 'hex_art') ? hexArt : D[b.dataset.k];
				b.setAttribute('aria-pressed', String(cur) === b.dataset.v ? 'true' : 'false');
			});
			renderHexCover();
			var fogBox = $id('ms-fog');
			if (fogBox) fogBox.checked = Object.prototype.hasOwnProperty.call(D, 'hex_fog') ? !!D.hex_fog : hexFog;
			var miBox = $id('ms-mi'), spBox = $id('ms-sp');
			if (miBox && document.activeElement !== miBox) miBox.value = Object.prototype.hasOwnProperty.call(D, 'hex_miles') ? D.hex_miles : hexMiles;
			if (spBox && document.activeElement !== spBox) spBox.value = Object.prototype.hasOwnProperty.call(D, 'hex_speed') ? D.hex_speed : hexSpeed;
			// The shape only applies to flat pins.
			var shapeRow = $id('ms-pin-shape');
			if (shapeRow) shapeRow.hidden = D.pin_finish !== 'flat';
			$id('ms-frame-pick').hidden = D.frame_source !== 'map';
			$id('ms-frame-note').hidden = D.frame_source === 'map';
			sInputs.tint.checked = !!D.tint;
			sInputs.gridSize.value = D.grid_size;
			sInputs.gridStrength.value = D.grid_strength;
			var noGrid = D.grid_type === 'none';
			sInputs.gridSize.disabled = noGrid;
			sInputs.gridStrength.disabled = noGrid;
			D.kinds.forEach(function(k) {
				var c = sheet.querySelector('[data-kc="' + k.id + '"]');
				var n = sheet.querySelector('[data-kn="' + k.id + '"]');
				if (c && c.value !== k.color) c.value = k.color;
				if (n && n.value !== k.label && document.activeElement !== n) n.value = k.label;
			});
			$id('ms-spot').hidden = D.open_mode !== 'spot';
			$id('ms-spot-note').textContent = 'Centre ' + Math.round(D.open_x) + '% across, ' + Math.round(D.open_y) + '% down, at '
				+ Math.round(Math.pow(2, D.open_zoom) * 100) + '% zoom.';
		}

		// Segmented controls.
		sheet.addEventListener('click', function(e) {
			var b = e.target.closest ? e.target.closest('.mp-chip') : null;
			if (!b || !sheet.contains(b)) return;
			if (b.dataset.hc !== undefined) {
				D.hex_anchor = b.dataset.hc === 'whole' ? null : b.dataset.hc;
				syncSheet();
				applyDisplay();
				return;
			}
			var k = b.dataset.k, v = b.dataset.v;
			if (k === 'frame_source') {
				D.frame_source = v;
				if (v === 'campaign') D.frame = D.campaign_frame;
			} else if (k === 'frame') {
				D.frame = v;
				D.frame_source = 'map';
			} else if (k === 'open_mode') {
				// Choosing a spot starts from where the map is now.
				var wasSpot = D.open_mode === 'spot';
				D.open_mode = v;
				if (v === 'spot' && !wasSpot) { var vw = viewNow(); D.open_x = vw.x; D.open_y = vw.y; D.open_zoom = vw.zoom; }
			} else {
				D[k] = v;
			}
			syncSheet();
			applyDisplay();
		});
		sInputs.tint.addEventListener('change', function() { D.tint = this.checked; applyDisplay(); });
		// Fog of war is a layer setting, saved with the sheet and previewed live.
		var fogSwitch = $id('ms-fog');
		if (fogSwitch) fogSwitch.addEventListener('change', function() { D.hex_fog = this.checked; applyDisplay(); });
		// Travel figures are staged like the fog switch and saved with the sheet.
		// Whatever is typed that is not a whole number from 1 to 1000 is ignored
		// until the box is left, when it snaps back to the last good figure.
		[['ms-mi', 'hex_miles'], ['ms-sp', 'hex_speed']].forEach(function(f) {
			var box = $id(f[0]);
			if (!box) return;
			box.addEventListener('input', function() {
				var n = parseInt(this.value, 10);
				if (n >= 1) D[f[1]] = Math.min(1000, n);
			});
			box.addEventListener('change', function() {
				this.value = Object.prototype.hasOwnProperty.call(D, f[1]) ? D[f[1]] : (f[1] === 'hex_miles' ? hexMiles : hexSpeed);
			});
		});
		window.__mpSyncFog = function() { if (!sheet.hidden) syncSheet(); };
		cleanups.push(function() { window.__mpSyncFog = null; });
		sInputs.gridSize.addEventListener('input', function() {
			D.grid_size = parseInt(this.value, 10);
			if (D.grid_type === 'none') { D.grid_type = 'square'; syncSheet(); }
			applyDisplay();
		});
		sInputs.gridStrength.addEventListener('input', function() {
			D.grid_strength = parseInt(this.value, 10);
			if (D.grid_type === 'none') { D.grid_type = 'square'; syncSheet(); }
			applyDisplay();
		});
		sheet.querySelectorAll('[data-kc]').forEach(function(i) {
			i.addEventListener('input', function() {
				D.kinds.forEach(function(k) { if (k.id === i.dataset.kc) k.color = i.value; });
				applyDisplay();
			});
		});
		sheet.querySelectorAll('[data-kn]').forEach(function(i) {
			i.addEventListener('input', function() {
				D.kinds.forEach(function(k) {
					if (k.id === i.dataset.kn) { k.label = i.value.trim() || savedLabel(k.id); k.one = k.label; }
				});
				KINDS.forEach(function(k) { if (k.id === i.dataset.kn) { k.label = i.value.trim() || savedLabel(k.id); k.one = k.label; } });
				applyDisplay();
			});
		});
		// A blank name falls back to the last saved one, never to nothing.
		function savedLabel(id) {
			var out = id;
			savedD.kinds.forEach(function(k) { if (k.id === id) out = k.label; });
			return out;
		}
		$id('ms-use-view').addEventListener('click', useCurrentView);

		// Background colour: untouched / chosen / reset to theme.
		bgPicker.addEventListener('input', function() { bgFlag.value = 'true'; mapContainerEl.style.backgroundColor = bgPicker.value; });
		$id('ms-bg-reset').addEventListener('click', function() { bgFlag.value = 'false'; mapContainerEl.style.backgroundColor = ''; });

		// Picture: an upload, or one already in the campaign (media picker).
		function setPicture(id, url) {
			$id('ms-image-id').value = id;
			var preview = $id('ms-image-preview');
			preview.src = url;
			preview.hidden = false;
			imgChanged = true;
			var img = new Image();
			img.onload = function() {
				$id('ms-image-width').value = img.naturalWidth;
				$id('ms-image-height').value = img.naturalHeight;
			};
			img.src = url;
		}
		sheet.addEventListener('media-picker:select', function(ev) {
			var d = ev.detail || {};
			if (!d.id || !d.url) return;
			setPicture(d.id, d.url);
			Chronicle.notify('Picture chosen. Save to apply it.', 'success');
		});
		// The picker's slide-out lives outside the full-screen element.
		$id('ms-pick-existing').addEventListener('click', leaveFullscreen);
		$id('ms-image-file').addEventListener('change', async function() {
			if (!this.files || !this.files[0]) return;
			var fd = new FormData();
			fd.append('file', this.files[0]);
			fd.append('campaign_id', campaignID);
			fd.append('usage_type', 'attachment');
			try {
				var resp = await Chronicle.apiFetch('/media/upload', { method: 'POST', body: fd });
				if (resp.ok) {
					var data = await resp.json();
					setPicture(data.id, data.url);
					Chronicle.notify('Picture uploaded. Save to apply it.', 'success');
				} else {
					// Surface the server's specific reason (too large, type not
					// allowed, quota) instead of a generic failure.
					var errData = await resp.json().catch(function() { return {}; });
					Chronicle.notify(errData.message || ('Upload failed (HTTP ' + resp.status + ')'), 'error');
				}
			} catch (err) {
				Chronicle.notify('Network error during upload: ' + err.message, 'error');
			}
		});

		// Save: only what changed. name is required by the endpoint (it
		// rejects a blank one) so it always travels; everything else is
		// sent only if the person touched it.
		async function saveSheet() {
			var name = sInputs.name.value.trim();
			if (!name) { sInputs.name.focus(); Chronicle.notify('Give the map a name', 'error'); return; }
			var body = { name: name };
			if (sInputs.desc.value !== origDesc) body.description = sInputs.desc.value || null;
			if (imgChanged) {
				body.image_id = $id('ms-image-id').value;
				body.image_width = parseInt($id('ms-image-width').value, 10) || 0;
				body.image_height = parseInt($id('ms-image-height').value, 10) || 0;
			}
			if (bgFlag.value === 'true') body.background_color = bgPicker.value;
			else if (bgFlag.value === 'false') body.background_color = '';
			var now = groupsOf(D), was = groupsOf(savedD), ds = {}, any = false;
			Object.keys(now).forEach(function(g) {
				if (JSON.stringify(now[g]) !== JSON.stringify(was[g])) { ds[g] = now[g]; any = true; }
			});
			if (any) body.display_settings = ds;
			// A different cover or grid size lays painted hexes out on different
			// spots, so ask before saving that over a map that has some.
			var stagedAnchor = Object.prototype.hasOwnProperty.call(D, 'hex_anchor');
			var anchorChanges = D.grid_type === 'hex' && stagedAnchor && D.hex_anchor !== hexAnchor;
			if (D.grid_type === 'hex' && (anchorChanges || D.grid_size !== savedD.grid_size) && await hexHasCells() && !(await ask(RELAY_CONFIRM))) return;
			if (anchorChanges && hexCoverReveals(D.hex_anchor) && !(await ask(HIDDEN_PICTURE_CONFIRM))) return;
			var btn = $id('ms-save');
			btn.disabled = true;
			try {
				var resp = await Chronicle.apiFetch('/campaigns/' + campaignID + '/maps/' + mapID, { method: 'PUT', body: body });
				if (resp.ok && anchorChanges) {
					if (!await apiPut(hexBase + '/layer', { anchor_drawing_id: D.hex_anchor })) { btn.disabled = false; return; }
				}
				// Only what changed travels: the layer's cover is not touched here,
				// and a fog change leaves the travel figures alone and the reverse.
				var layerBody = {};
				if (D.grid_type === 'hex') {
					if (Object.prototype.hasOwnProperty.call(D, 'hex_fog') && D.hex_fog !== hexFog) layerBody.fog_enabled = D.hex_fog;
					if (Object.prototype.hasOwnProperty.call(D, 'hex_miles') && D.hex_miles !== hexMiles) layerBody.miles_per_hex = D.hex_miles;
					if (Object.prototype.hasOwnProperty.call(D, 'hex_speed') && D.hex_speed !== hexSpeed) layerBody.miles_per_day = D.hex_speed;
					// The art goes through the layer so every open map redraws with it.
					if (Object.prototype.hasOwnProperty.call(D, 'hex_art') && D.hex_art !== hexArt) layerBody.art = D.hex_art;
				}
				if (resp.ok && Object.keys(layerBody).length) {
					if (!await apiPut(hexBase + '/layer', layerBody)) { btn.disabled = false; return; }
				}
				if (resp.ok) { reloadView(); return; }
				var data = await resp.json().catch(function() { return {}; });
				Chronicle.notify(data.message || 'Failed to save settings', 'error');
			} catch (err) {
				Chronicle.notify('Network error: ' + err.message, 'error');
			}
			btn.disabled = false;
		}
		$id('ms-save').addEventListener('click', saveSheet);

		$id('ms-delete').addEventListener('click', async function() {
			// The map goes to the Trash; the maps list offers Undo.
			try {
				var resp = await Chronicle.apiFetch('/campaigns/' + campaignID + '/maps/' + mapID, { method: 'DELETE' });
				if (resp.ok) { window.location.href = '/campaigns/' + campaignID + '/maps?trashed=' + encodeURIComponent(mapID) + '&kind=map'; return; }
				var delData = await resp.json().catch(function() { return {}; });
				Chronicle.notify(delData.message || ('Failed to delete map (HTTP ' + resp.status + ')'), 'error');
			} catch (err) {
				Chronicle.notify('Network error during delete: ' + err.message, 'error');
			}
		});

		// Open and close. Closing without saving puts every previewed
		// change back, including the map picture's background colour.
		function openSheet() {
			leaveFullscreen();
			closePanel();
			D = cloneD(savedD);
			KINDS.forEach(function(k) { D.kinds.forEach(function(d) { if (d.id === k.id) { k.label = d.label; k.one = d.label; k.color = d.color; } }); });
			syncSheet();
			sheet.hidden = false;
			gear.setAttribute('aria-expanded', 'true');
			sInputs.name.focus();
		}
		function closeSheet(revert) {
			if (sheet.hidden) return false;
			sheet.hidden = true;
			gear.setAttribute('aria-expanded', 'false');
			if (revert) {
				D = cloneD(savedD);
				KINDS.forEach(function(k) { D.kinds.forEach(function(d) { if (d.id === k.id) { k.label = d.label; k.one = d.label; k.color = d.color; } }); });
				applyDisplay();
				sInputs.name.value = origName;
				sInputs.desc.value = origDesc;
				mapContainerEl.style.backgroundColor = themeBg;
				bgFlag.value = bgFlag.defaultValue;
				bgPicker.value = bgPicker.defaultValue;
			}
			return true;
		}
		window.__mpCloseSheet = function() { return closeSheet(true); };
		gear.addEventListener('click', function() { if (sheet.hidden) openSheet(); else closeSheet(true); });
		$id('mp-sheet-x').addEventListener('click', function() { closeSheet(true); });
		$id('ms-cancel').addEventListener('click', function() { closeSheet(true); });
		syncSheet();

		// The no-picture card: Add opens the sheet at its Picture field. The
		// card is for an empty map only, so it waits for the hex check and
		// goes for good once a pin or drawing exists (nopicContentChanged).
		// Not now, the close button and Escape save the answer with the map,
		// so it does not ask again on another device.
		var nopic = $id('mp-nopic');
		if (nopic) {
			// Before the answer was saved with the map it lived in this
			// browser; carry an old answer over once.
			var oldKey = 'chronicle.mapnopic.' + mapID;
			var keptHere = false;
			try { keptHere = localStorage.getItem(oldKey) === '1'; } catch (e) { /* storage blocked: ask */ }
			var dismissNopic = function() {
				if (nopicGone) return false;
				nopicGone = true;
				nopic.hidden = true;
				putDisplay({ picture: { blank: true } }).then(function(ok) {
					if (ok) { try { localStorage.removeItem(oldKey); } catch (e) { /* nothing to tidy */ } }
				});
				return true;
			};
			if (keptHere) {
				dismissNopic();
			} else {
				hexHasCells().then(function(has) {
					if (has) nopicGone = true;
					nopicContentChanged();
				});
			}
			window.__mpCloseNopic = function() { return !nopic.hidden && dismissNopic(); };
			$id('mp-nopic-add').addEventListener('click', function() {
				nopic.hidden = true;
				nopicGone = true;
				openSheet();
				var file = $id('ms-image-file');
				file.scrollIntoView({ block: 'nearest' });
				file.focus();
			});
			$id('mp-nopic-x').addEventListener('click', dismissNopic);
			$id('mp-nopic-close').addEventListener('click', dismissNopic);
		}
	}

	// ---- Search ----
	(function() {
		var input = $id('marker-search');
		var results = $id('mp-results');
		function hideResults() { results.hidden = true; }
		function showResults() {
			var q = input.value.toLowerCase().trim();
			// Dim non-matches on the map as the person types.
			markers.forEach(function(mk) {
				var lm = leafletMarkers[mk.id];
				if (!lm) return;
				var match = !q || (mk.name || '').toLowerCase().indexOf(q) !== -1 || (mk.description || '').toLowerCase().indexOf(q) !== -1;
				lm.setOpacity(match ? 1 : 0.15);
			});
			if (!q) { hideResults(); return; }
			var hits = markers.filter(function(mk) {
				return pinShown(mk) && ((mk.name || '').toLowerCase().indexOf(q) !== -1 || (mk.description || '').toLowerCase().indexOf(q) !== -1);
			}).slice(0, 8);
			var html = '';
			hits.forEach(function(mk) {
				var k = kindInfo(mk.pin_category);
				html += '<button type="button" data-id="' + escapeAttr(mk.id) + '">' + dot(k.color) + '<span class="mp-pl-name">' + escapeHtml(mk.name) + '</span><small>' + escapeHtml(k.one) + '</small></button>';
			});
			results.innerHTML = html || '<p class="mp-empty">No pin called that</p>';
			results.hidden = false;
		}
		function pick(id) {
			var mk = markers.filter(function(m) { return m.id === id; })[0];
			if (!mk) return;
			input.value = mk.name;
			showResults();
			hideResults();
			flyToMarker(mk);
		}
		input.addEventListener('input', showResults);
		input.addEventListener('keydown', function(e) {
			if (e.key === 'Enter') {
				var first = results.querySelector('button');
				if (first) { e.preventDefault(); pick(first.dataset.id); }
			}
		});
		results.addEventListener('click', function(e) {
			var b = e.target.closest('button');
			if (b) pick(b.dataset.id);
		});
		listen(document, 'pointerdown', function(e) {
			if (!e.target.closest || !e.target.closest('.mp-search')) hideResults();
		});
		window.__mpCloseResults = function() {
			if (results.hidden) return false;
			hideResults();
			return true;
		};
	})();

	// ---- Pin placement ----
	// Coordinate helper: Leaflet latlng (CRS.Simple, origin bottom-left)
	// → marker percentage coords (origin top-left), clamped to 0-100.
	function latLngToPercent(latlng) {
		var x = Math.max(0, Math.min(100, (latlng.lng / w) * 100));
		var y = Math.max(0, Math.min(100, ((h - latlng.lat) / h) * 100));
		return { x: x, y: y };
	}

	// The Pin tool: click the map to drop a pin and name it in a card.
	map.on('click', function(e) {
		if (tool !== 'pin' || !isScribe) return;
		var p = latLngToPercent(e.latlng);
		startDraft(p.x, p.y);
	});

	// Double-click drops a pin without picking the tool (Scribe+). Skipped
	// while a drawing tool is active: the polygon tool finishes on
	// double-click and must not also leave a pin behind.
	map.on('dblclick', function(e) {
		if (!isScribe || tool === 'draw' || tool === 'shadow' || tool === 'hex' || tool === 'measure') return;
		var p = latLngToPercent(e.latlng);
		startDraft(p.x, p.y);
	});

	// ---- Keys: V move, M measure, P pin, D draw, B hide under shadow, I add a picture, Delete removes the selected picture, Backspace drops a measured point, Esc steps back ----
	function typing(t) {
		if (!t || !t.tagName) return false;
		var n = t.tagName;
		return n === 'INPUT' || n === 'TEXTAREA' || n === 'SELECT' || t.isContentEditable;
	}
	function modalOpen() {
		var m = document.getElementById('marker-modal');
		return m && !m.classList.contains('hidden');
	}
	function onKey(e) {
		// The page may have been swapped away; stop listening if so.
		if (!map.getContainer().isConnected) { document.removeEventListener('keydown', onKey); return; }
		if (destroyed) return;
		if (e.ctrlKey || e.metaKey || e.altKey) return;
		// The pin pop-up owns every key while it is open; Escape closes it
		// (Chronicle.modal), and the map must not also step back or close a host.
		if (modalOpen()) { if (e.key === 'Escape') e.mpConsumed = true; return; }
		if (e.key === 'Escape') {
			// Close the nearest thing first: results, popover, panel, card, then the tool.
			// mpConsumed tells a host that wraps the viewer (the focus view) that
			// this Esc closed something inside the map, so it must not also close
			// itself.
			e.mpConsumed = true;
			if (window.__mpCloseResults && window.__mpCloseResults()) return;
			if (window.__mpCloseNopic && window.__mpCloseNopic()) return;
			if (links && links.escape()) return;
			if (closePopovers()) return;
			if (window.__mpCloseSheet && window.__mpCloseSheet()) return;
			if (closePanel()) return;
			if (map._popup && map._popup.isOpen && map._popup.isOpen()) { map.closePopup(); return; }
			// A selected picture (or cropping) steps back before the tool does.
			if (draw() && draw().escape && draw().escape()) return;
			// An open hex card steps back before the Hexes tool does.
			if (viewerCtx && viewerCtx.hexes && viewerCtx.hexes.escape()) return;
			// Measuring: Esc finishes the path, a second Esc clears it.
			if (tool === 'measure' && measureTool() && measureTool().escape()) return;
			if (tool !== 'move') { setTool('move'); return; }
			e.mpConsumed = false;
			return;
		}
		// H toggles the Hexes tool for everyone, whenever the map has hexes.
		if (e.key.toLowerCase() === 'h' && hexesOn() && !typing(e.target) && !(e.target.closest && e.target.closest('#mp-sheet'))) {
			setTool(tool === 'hex' ? 'move' : 'hex');
			e.preventDefault();
			return;
		}
		// Letters inside the settings sheet and the scale box belong to their controls.
		if (typing(e.target) || (e.target.closest && e.target.closest('#mp-sheet, .mp-ms-pop'))) return;
		// Backspace drops the last point of the path being measured.
		if (tool === 'measure' && measureTool() && measureTool().key(e)) return;
		// M (Measure) and V (Move) are everyone's.
		var lk = e.key.toLowerCase();
		if (lk === 'm' && measureTool()) { setTool(tool === 'measure' ? 'move' : 'measure'); e.preventDefault(); return; }
		if (lk === 'v') { setTool('move'); e.preventDefault(); return; }
		if (!isScribe) return;
		// Enter and Backspace belong to a road being clicked out.
		if (tool === 'draw' && drawShape === 'road' && (e.key === 'Enter' || e.key === 'Backspace')) { if (draw() && draw().roadKey && draw().roadKey(e)) e.preventDefault(); return; }
		// Delete (or Backspace) removes the selected shape or picture, after the
		// usual confirm.
		if ((e.key === 'Delete' || e.key === 'Backspace') && canDraw && draw() && draw().deleteSelected) {
			if (draw().deleteSelected()) e.preventDefault();
			return;
		}
		var k = lk;
		if (k === 'p') { setTool('pin'); e.preventDefault(); }
		else if (k === 'd' && canDraw) { openPopover(flyDraw, document.querySelector('[data-tool="draw"]')); e.preventDefault(); }
		else if (k === 's' && canDraw && flyShapes) { openPopover(flyShapes, document.querySelector('[data-tool="shapes"]')); e.preventDefault(); }
		else if (k === 'b' && canShadow) { openPopover(flyShadow, document.querySelector('[data-tool="shadow"]')); e.preventDefault(); }
		else if (k === 'i' && canDraw) { var pb = $id('mp-add-picture'); if (pb) pb.click(); e.preventDefault(); }
	}
	listen(document, 'keydown', onKey);

	// Create marker modal handlers (the full editor behind "More options").
	window.openCreateMarker = function(x, y) {
		resetMarkerModal();
		document.getElementById('mk-x').value = x.toFixed(2);
		document.getElementById('mk-y').value = y.toFixed(2);
		showMarkerModal();
	};

	window.openEditMarker = function(mk) {
		resetMarkerModal();
		document.getElementById('mk-id').value = mk.id;
		document.getElementById('mk-name').value = mk.name || '';
		document.getElementById('mk-description').value = mk.description || '';
		document.getElementById('mk-x').value = mk.x.toFixed(2);
		document.getElementById('mk-y').value = mk.y.toFixed(2);
		document.getElementById('mk-icon').value = mk.icon || 'fa-map-pin';
		document.getElementById('mk-color').value = mk.color || '#3b82f6';
		document.getElementById('mk-visibility').value = mk.visibility || 'everyone';
		var kindSel = document.getElementById('mk-kind');
		// A stored value outside the kinds shows as "Other" and is only
		// rewritten if the person picks something else.
		syncPartyOption(mk.id);
		kindSel.value = KINDS.some(function(k) { return k.id === mk.pin_category; }) ? mk.pin_category : '';
		kindSel.dataset.original = kindSel.value;
		var entityInput = document.getElementById('mk-entity-id');
		entityInput.dataset.original = mk.entity_id || '';
		setPagePick(mk.entity_id || '', mk.entity_name || '');

		document.getElementById('mk-modal-title').textContent = 'Edit pin';
		document.getElementById('mk-submit-icon').className = 'fa-solid fa-check mr-1';
		document.getElementById('mk-submit-text').textContent = 'Save changes';
		// Same rule as the pin card's Remove: owners any marker, a scribe
		// only their own; the server enforces it either way.
		var canRemove = isOwner || (isScribe && userID && mk.created_by === userID);
		document.getElementById('mk-delete-zone').classList.toggle('hidden', !canRemove);
		showMarkerModal();
	};

	// Shows the pin pop-up as a modal: focus moves in, Tab stays inside, Escape
	// closes it and focus goes back to where it was.
	function showMarkerModal() {
		var m = document.getElementById('marker-modal');
		m.classList.remove('hidden');
		if (window.Chronicle && Chronicle.modal) Chronicle.modal(m, { opener: document.activeElement, onClose: window.closeMarkerModal });
	}

	window.closeMarkerModal = function() {
		document.getElementById('marker-modal').classList.add('hidden');
		hideMarkerDeleteConfirm();
	};

	// The full editor offers the party only while no other pin is it, as the
	// quick card does; the server refuses a second either way.
	function syncPartyOption(exceptID) {
		var opt = document.querySelector('#mk-kind option[value="party"]');
		if (!opt) return;
		opt.hidden = opt.disabled = markers.some(function(m) { return m.pin_category === 'party' && m.id !== exceptID; });
	}

	function resetMarkerModal() {
		var form = document.getElementById('marker-form');
		form.reset();
		document.getElementById('mk-id').value = '';
		document.getElementById('mk-icon').value = 'fa-map-pin';
		document.getElementById('mk-color').value = '#3b82f6';
		document.getElementById('mk-kind').dataset.original = '';
		delete document.getElementById('mk-kind').dataset.shown;
		syncPartyOption(null);
		document.getElementById('mk-entity-id').dataset.original = '';
		setPagePick('', '');
		document.getElementById('mk-modal-title').textContent = 'New pin';
		document.getElementById('mk-submit-icon').className = 'fa-solid fa-plus mr-1';
		document.getElementById('mk-submit-text').textContent = 'Create pin';
		document.getElementById('mk-delete-zone').classList.add('hidden');
		hideMarkerDeleteConfirm();
	}

	// ---- The full editor's linked-page picker. ----
	// It shows the linked page by name, or a search box over the campaign's
	// pages. The id the form submits is the hidden #mk-entity-id. A link to a
	// page this viewer can't see arrives with an id and no name; it shows as
	// "Linked page" and stays linked unless the person changes it.
	function setPagePick(id, name) {
		var idInput = document.getElementById('mk-entity-id');
		if (!idInput) return;
		idInput.value = id;
		document.getElementById('mk-entity-name').textContent = name || 'Linked page';
		document.getElementById('mk-entity-cur').hidden = !id;
		document.getElementById('mk-entity-search').hidden = !!id;
		var q = document.getElementById('mk-entity-q');
		q.value = '';
		showPageResults(null);
	}

	function showPageResults(pages) {
		var res = document.getElementById('mk-entity-res');
		var q = document.getElementById('mk-entity-q');
		res.textContent = '';
		if (!pages) {
			res.hidden = true;
			q.setAttribute('aria-expanded', 'false');
			return;
		}
		if (!pages.length) {
			res.appendChild(document.getElementById('mk-entity-none').content.cloneNode(true));
		}
		var tpl = document.getElementById('mk-entity-opt');
		pages.forEach(function(r) {
			var li = tpl.content.cloneNode(true);
			li.querySelector('[data-name]').textContent = r.name;
			li.querySelector('[data-type]').textContent = r.type_name || '';
			li.querySelector('button').addEventListener('click', function() { setPagePick(r.id, r.name); });
			res.appendChild(li);
		});
		res.hidden = false;
		q.setAttribute('aria-expanded', 'true');
	}

	var pageSearchSeq = 0, pageSearchTimer = null;
	function searchPages(text) {
		var seq = ++pageSearchSeq;
		if (text.length < 2) { showPageResults(null); return; }
		Chronicle.apiFetch('/campaigns/' + encodeURIComponent(campaignID) + '/entities/search?q=' + encodeURIComponent(text))
			.then(function(resp) { return resp.ok ? resp.json() : { results: [] }; })
			.then(function(body) {
				if (seq !== pageSearchSeq) return;
				// Only pages: the search also returns other kinds of result.
				showPageResults((body.results || []).filter(function(r) {
					return r.id && /\/entities\//.test(r.url || '');
				}).slice(0, 8));
			})
			.catch(function() { if (seq === pageSearchSeq) showPageResults([]); });
	}

	var pageQ = document.getElementById('mk-entity-q');
	if (pageQ) {
		pageQ.addEventListener('input', function() {
			var text = pageQ.value.trim();
			clearTimeout(pageSearchTimer);
			pageSearchTimer = setTimeout(function() { searchPages(text); }, 200);
		});
		pageQ.addEventListener('keydown', function(e) {
			// Enter would submit the whole form; Escape closes only the list.
			if (e.key === 'Enter') {
				e.preventDefault();
				var first = document.querySelector('#mk-entity-res button');
				if (first) first.click();
			} else if (e.key === 'Escape' && !document.getElementById('mk-entity-res').hidden) {
				e.stopPropagation();
				showPageResults(null);
			} else if (e.key === 'ArrowDown') {
				var opt = document.querySelector('#mk-entity-res button');
				if (opt) { e.preventDefault(); opt.focus(); }
			}
		});
		// Up and down walk the results; up from the first goes back to the box.
		document.getElementById('mk-entity-res').addEventListener('keydown', function(e) {
			if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
			var opts = Array.prototype.slice.call(this.querySelectorAll('button'));
			var i = opts.indexOf(document.activeElement);
			if (i < 0) return;
			e.preventDefault();
			if (e.key === 'ArrowDown') { if (opts[i + 1]) opts[i + 1].focus(); }
			else if (i === 0) pageQ.focus();
			else opts[i - 1].focus();
		});
		['mk-entity-change', 'mk-entity-clear'].forEach(function(id) {
			document.getElementById(id).addEventListener('click', function() {
				setPagePick('', '');
				pageQ.focus();
			});
		});
	}

	// Choosing a kind in the full editor brings its colour and icon, unless
	// the person already picked their own (kindSwap). Kept as the last kind
	// chosen so a second change compares against what is showing now.
	var kindSel = document.getElementById('mk-kind');
	if (kindSel) {
		kindSel.addEventListener('focus', function() { this.dataset.shown = this.value; });
		kindSel.addEventListener('change', function() {
			var iconSel = document.getElementById('mk-icon'), colorIn = document.getElementById('mk-color');
			var from = this.dataset.shown !== undefined ? this.dataset.shown : (this.dataset.original || '');
			var swap = kindSwap(from, this.value, iconSel.value, colorIn.value);
			// A new pin has no colour of its own yet, only the form's starting one.
			if (this.value && !document.getElementById('mk-id').value) swap.color = kindInfo(this.value).color;
			if (swap.color) colorIn.value = swap.color;
			if (swap.icon) iconSel.value = swap.icon;
			this.dataset.shown = this.value;
		});
	}

	// Form submit — create or update.
	// The modal markup is Scribe+ only; players have no form to wire, and a
	// throw here would skip publishing chronicleMap below.
	var markerForm = document.getElementById('marker-form');
	if (markerForm) markerForm.addEventListener('submit', async function(e) {
		e.preventDefault();
		var fd = new FormData(e.target);
		var body = {
			name: fd.get('name'),
			x: parseFloat(fd.get('x')),
			y: parseFloat(fd.get('y')),
			icon: fd.get('icon') || 'fa-map-pin',
			color: fd.get('color') || '#3b82f6',
			visibility: fd.get('visibility') || 'everyone',
		};
		// Send an explicit null when the operator EMPTIED a field.
		// Under the partial-update contract null clears and absent
		// preserves, so omitting an emptied description or entity
		// link would silently bring the old value back. Everything
		// the form does not own — pin_category, visibility_rules and
		// the Foundry pairing key foundry_id — stays absent, which
		// now preserves it instead of erasing it.
		body.description = fd.get('description') || null;

		var markerID = fd.get('marker_id');
		// Kind (pin_category): a new marker sends it when chosen; an edit
		// sends it only when it changed, with null for "Other" (clear).
		var kindVal = fd.get('pin_category') || '';
		var kindOriginal = document.getElementById('mk-kind').dataset.original || '';
		if (!markerID ? kindVal !== '' : kindVal !== kindOriginal) {
			body.pin_category = kindVal || null;
		}
		// An edit sends the entity link only when it changed: a link
		// to a page this viewer can't see arrives blank, and echoing
		// that blank back as null would unlink it.
		var entityVal = fd.get('entity_id') || '';
		var entityOriginal = document.getElementById('mk-entity-id').dataset.original || '';
		if (!markerID || entityVal !== entityOriginal) {
			body.entity_id = entityVal || null;
		}
		var url, method;
		if (markerID) {
			url = '/campaigns/' + campaignID + '/maps/' + mapID + '/markers/' + markerID;
			method = 'PUT';
		} else {
			url = '/campaigns/' + campaignID + '/maps/' + mapID + '/markers';
			method = 'POST';
		}

		try {
			var resp = await Chronicle.apiFetch(url, {
				method: method, body: body,
			});
			if (resp.ok) {
				closeMarkerModal();
				reloadView();
			} else {
				var data = await resp.json().catch(function() { return {}; });
				Chronicle.notify(data.message || 'Failed to save the pin', 'error');
			}
		} catch (err) {
			Chronicle.notify('Network error: ' + err.message, 'error');
		}
	});

	// Drag-end position update (silent PUT).
	// updateMarkerPosition saves a dragged pin's spot and reports whether
	// the server kept it.
	async function updateMarkerPosition(mk) {
		try {
			// A drag only moves the marker. Updates are partial (absent
			// keys are preserved), so the body carries just {x, y} and
			// never echoes fields this page may hold stale copies of.
			var res = await Chronicle.apiFetch('/campaigns/' + campaignID + '/maps/' + mapID + '/markers/' + mk.id, {
				method: 'PUT',
				body: { x: mk.x, y: mk.y },
			});
			if (!res.ok) throw new Error('The server answered ' + res.status);
			return true;
		} catch (err) {
			console.error('Failed to save marker position:', err);
			Chronicle.notify('Could not move the pin. It is back where it was.', 'error');
			return false;
		}
	}

	// Delete confirmation.
	window.showMarkerDeleteConfirm = function() {
		document.getElementById('mk-delete-confirm').classList.remove('hidden');
		document.getElementById('marker-form').classList.add('hidden');
	};

	window.hideMarkerDeleteConfirm = function() {
		document.getElementById('mk-delete-confirm').classList.add('hidden');
		document.getElementById('marker-form').classList.remove('hidden');
	};

	window.deleteMarker = async function() {
		var markerID = document.getElementById('mk-id').value;
		if (!markerID) return;

		try {
			var resp = await Chronicle.apiFetch('/campaigns/' + campaignID + '/maps/' + mapID + '/markers/' + markerID, {
				method: 'DELETE',
			});
			if (resp.ok) {
				closeMarkerModal();
				reloadView();
			} else {
				var data = await resp.json().catch(function() { return {}; });
				Chronicle.notify(data.message || 'Failed to delete marker', 'error');
			}
		} catch (err) {
			Chronicle.notify('Network error: ' + err.message, 'error');
		}
	};

	// Expose map context for drawing tools.
	window.chronicleMap = {
		map: map,
		campaignID: campaignID,
		mapID: mapID,
		imageW: w,
		imageH: h,
		isScribe: isScribe,
		// canDraw is what the drawing module builds its tools from; the
		// server enforces the map's "who can draw" rule regardless.
		canDraw: canDraw,
		canPaintHexes: canPaintHexes,
		canFog: canFog,
		canMoveParty: canMoveParty,
		canShadow: canShadow,
		canSetScale: canSetScale,
		mapName: cfg.dataset.mapName || '',
		isOwner: isOwner,
		canDmOnly: canDmOnly,
		userID: userID,
		// Callbacks the drawing module calls so the panel counts and the
		// undo button stay in step with what is on the map.
		onDrawingsChange: function(n) {
			drawingCount = n;
			if (!showDrawings && draw()) draw().setVisible(false);
			renderPanel();
		},
		onUndoChange: function(n) { if (window.__mpUndoChange) window.__mpUndoChange(n); },
		// What the hex module needs from the viewer: the live display settings,
		// a way to hand the hex lines over, and the tool rail and hint bar.
		getDisplay: function() { return D; },
		// The pins this viewer sees, for roads: a stop snaps to one and a road
		// names the places it passes.
		places: function() {
			return markers.filter(pinShown).map(function(mk) { return { x: mk.x, y: mk.y, name: mk.name || '' }; });
		},
		hexCover: hexCover,
		onHexAnchor: function(id) { hexAnchor = id; hexCoverNotify(); },
		onHexFog: function(on) { hexFog = !!on; if (window.__mpSyncFog) window.__mpSyncFog(); },
		// onHexArt hears the map's art; fromPanel means the Paint panel chose it,
		// which replaces anything staged in the sheet.
		onHexArt: function(art, fromPanel) {
			hexArt = art;
			if (fromPanel) delete D.hex_art;
			if (window.__mpSyncFog) window.__mpSyncFog();
		},
		onHexTravel: function(perHex, perDay) { hexMiles = perHex; hexSpeed = perDay; if (window.__mpSyncFog) window.__mpSyncFog(); if (measureTool()) measureTool().refresh(); },
		getMapImage: function() { return mapImageURL; },
		setMapImage: setMapImage,
		onHexLines: function(on) { hexLinesOwned = !!on; drawGrid(); if (measureTool()) measureTool().refresh(); },
		// onMeasureScale hears a newly saved scale. It goes into the saved copy
		// too, so closing the settings sheet without saving cannot drop it.
		onMeasureScale: function(sc) {
			D.measure = sc;
			savedD.measure = sc ? JSON.parse(JSON.stringify(sc)) : null;
		},
		setTool: function(t) { setTool(t); },
		setHint: function(msg) { setHint(msg); }
	};
	viewerCtx = window.chronicleMap;
	syncHexes();

	// The Measure tool is everyone's. It is small and loads beside the viewer;
	// it needs the hex module's maths only on a hex map, read when used.
	if (cfg.dataset.measureSrc) {
		loadScript(cfg.dataset.measureSrc).then(function() {
			if (destroyed || !window.ChronicleMapMeasure || !viewerCtx) return;
			try { window.ChronicleMapMeasure.init(viewerCtx); } catch (err) { console.error('[map-viewer] measure failed:', err); }
		}).catch(function() {
			// Without the module the button would do nothing; take it away.
			var mb = document.querySelector('[data-tool="measure"]');
			if (mb) mb.hidden = true;
		});
	}

	// ---- Live changes ----
	// The server announces every hex write as "hex.changed" with a version (and,
	// when it is safe for this viewer, the party's path), and every pin, drawing,
	// shadow or token write as "map.items.changed" with a map id and a kind.
	// Neither carries content: the viewer refetches the read filtered for it, so
	// what a person learns is what their own read returns.
	// Without a socket the map still works; changes then show on reload.
	live = window.ChronicleMapLive ? window.ChronicleMapLive.create({
		kinds: {
			markers: { fetch: fetchMarkers, apply: reconcileMarkers, busy: function() { return false; } },
			drawings: {
				fetch: function() { return viewerCtx && viewerCtx.liveDrawings ? viewerCtx.liveDrawings.fetch() : Promise.reject(new Error('no drawing layer')); },
				apply: function(list) { if (viewerCtx && viewerCtx.liveDrawings) viewerCtx.liveDrawings.apply(list); },
				busy: function() { return !!(viewerCtx && viewerCtx.liveDrawings && viewerCtx.liveDrawings.busy()); }
			}
		}
	}) : null;
	cleanups.push(function() { if (live) live.destroy(); });
	function startLiveSocket() {
		if (destroyed || liveSocket || liveSocketTimer || typeof window.WebSocket !== 'function') return;
		try {
			var proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
			liveSocket = new WebSocket(proto + '//' + window.location.host + '/ws?campaign=' + encodeURIComponent(campaignID));
			liveSocket.addEventListener('open', function() {
				liveSocketTries = 0;
				// Events missed while disconnected: read the layer again.
				if (liveSocketLost) {
					if (viewerCtx && viewerCtx.hexes && viewerCtx.hexes.resync) viewerCtx.hexes.resync();
					if (live) { live.notify('markers'); live.notify('drawings'); }
				}
				liveSocketLost = false;
			});
			liveSocket.addEventListener('message', function(ev) {
				var msg;
				try { msg = JSON.parse(ev.data); } catch (e) { return; }
				if (!msg || msg.campaignId !== campaignID) return;
				if (msg.type === 'hex.changed') {
					if (viewerCtx && viewerCtx.hexes && viewerCtx.hexes.onChanged) viewerCtx.hexes.onChanged(msg.payload);
					// Fog decides which pins and drawings a player may see, so a
					// hex change can reveal or hide them.
					if (live) { live.notify('markers'); live.notify('drawings'); }
				} else if (msg.type === 'map.items.changed') {
					// Only this map's notices count; the socket carries the whole campaign.
					if (live && msg.payload && msg.payload.map_id === mapID) {
						window.ChronicleMapLive.kindsFor(msg.payload.kind).forEach(function(k) { live.notify(k); });
					}
				}
			});
			liveSocket.addEventListener('close', function() {
				liveSocket = null;
				liveSocketLost = true;
				// A quiet, bounded retry: a proxy that never upgrades must not be hammered.
				if (!destroyed && liveSocketTries < 8) {
					liveSocketTries++;
					liveSocketTimer = setTimeout(function() { liveSocketTimer = null; startLiveSocket(); }, Math.min(30000, 2000 * liveSocketTries) + Math.random() * 1000);
				}
			});
			liveSocket.addEventListener('error', function(e) { if (e && e.preventDefault) e.preventDefault(); });
		} catch (e) { /* live updates are a nicety */ }
	}
	startLiveSocket();
	cleanups.push(function() {
		clearTimeout(liveSocketTimer);
		if (liveSocket) { var ws = liveSocket; liveSocket = null; try { ws.close(); } catch (e) { /* already closed */ } }
	});

	// Tear down a mount so a host that re-creates the viewer (the focus view,
	// opened and closed over a page that stays loaded) leaks nothing: Leaflet's
	// own listeners and layers, this mount's document listeners, and the
	// context the drawing module reads.
	var ctx = window.chronicleMap;
	return {
		map: map,
		ctx: ctx,
		destroy: function() {
			if (destroyed) return;
			destroyed = true;
			clearTimeout(viewTimer);
			if (ctx.hexes) { try { ctx.hexes.destroy(); } catch (e) { /* hex module already gone */ } }
			if (ctx.measure) { try { ctx.measure.destroy(); } catch (e) { /* measure module already gone */ } }
			if (typeof ctx.onDestroy === 'function') { try { ctx.onDestroy(); } catch (e) { /* drawing add-on already gone */ } }
			cleanups.forEach(function(fn) { fn(); });
			leaveFullscreen();
			try { map.remove(); } catch (e) { /* container already gone */ }
			if (window.chronicleMap === ctx) window.chronicleMap = null;
		}
	};

  }

  // open resolves to a handle with destroy(), once the libraries are in and the
  // viewer is built. Mounting twice on one element returns the first handle.
  function open(cfgEl, opts) {
    if (cfgEl.__mapViewer) return cfgEl.__mapViewer;
    var d = cfgEl.dataset;
    var p = ensureLeaflet({ leafletSrc: d.leafletSrc, clusterSrc: d.clusterSrc })
      .then(function () { return ensureLive({ liveSrc: d.liveSrc }); })
      .then(function () {
        // The pin badges and finishes are drawn as the pins are, so they come first.
        return Promise.all([ensureLinks({ linksSrc: d.linksSrc }), ensurePinLooks({ pinLooksSrc: d.pinLooksSrc })]);
      })
      .then(function () {
        if (cfgEl.__mapViewerDestroyed) return null;
        var handle = mountViewer(cfgEl, opts);
        cfgEl.__mapViewerHandle = handle;
        return ensureShadow({ shadowSrc: d.shadowSrc }).then(function () {
          // The hex layer may have started first; its fog smoke needs this module.
          if (handle.ctx && handle.ctx.hexes && handle.ctx.hexes.shadowReady) handle.ctx.hexes.shadowReady();
          return ensurePictures({ picturesSrc: d.picturesSrc });
        }).then(function () {
          return ensureAnnotations({ annotationsSrc: d.annotationsSrc });
        }).then(function () {
          return ensureShapes({ shapesSrc: d.shapesSrc });
        }).then(function () {
          return ensureRoads({ roadsSrc: d.roadsSrc });
        }).then(function () {
          return ensureDrawing({ drawSrc: d.drawSrc });
        }).then(function () {
          // The drawing module only polls once, at load; later mounts are
          // started explicitly.
          if (!cfgEl.__mapViewerDestroyed && window.ChronicleMapDrawing && handle.ctx) {
            // Drawings are an add-on: if they fail the map still works.
            try { window.ChronicleMapDrawing.init(handle.ctx); } catch (err) { console.error('[map-viewer] drawing tools failed:', err); }
          }
          return handle;
        });
      });
    cfgEl.__mapViewer = p;
    return p;
  }

  function destroy(cfgEl) {
    cfgEl.__mapViewerDestroyed = true;
    if (cfgEl.__mapViewerHandle) cfgEl.__mapViewerHandle.destroy();
    cfgEl.__mapViewerHandle = null;
    cfgEl.__mapViewer = null;
  }

  window.ChronicleMapViewer = { open: open, destroy: destroy };

  if (window.Chronicle && Chronicle.register) {
    Chronicle.register('map-viewer', {
      init: function (el) {
        open(el).catch(function (err) {
          console.error('[map-viewer] failed to start:', err);
          if (Chronicle.notify) Chronicle.notify('The map could not be loaded.', 'error');
        });
      },
      destroy: function (el) { destroy(el); },
    });
  }
})();
