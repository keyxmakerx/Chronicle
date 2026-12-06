/**
 * map_roads.js -- roads on a Chronicle map that has no hexes: a named route
 * clicked through its places, drawn as a smooth curve, with its length from
 * the map's scale and the days it takes on foot.
 *
 * Every road is an ordinary drawing (see internal/plugins/maps/drawing_road.go):
 *   road | trail | river_route | sea_lane   points are the stops in order, in
 *                                           map percent; text_content is the name
 * The server validates and withholds roads like any drawing (a road hidden
 * from players never reaches them), so this file is only what is on screen.
 * What a kind looks like is decided here, from theme tokens, so it follows
 * the light and dark themes; the stored colour is not used. User text is only
 * ever set with textContent.
 *
 * The drawing module (map_drawing_tools.js) owns the layers, the API calls and
 * the Road tool; map_shapes.js makes a road selectable, with a handle on each
 * stop, and shows the bar. The pure parts are at the top and exported for
 * test/js/map_roads.test.mjs.
 */
(function () {
  'use strict';

  // The kinds, in the order the bar offers them. type is the drawing_type.
  var KINDS = [
    { type: 'road', label: 'Road' },
    { type: 'trail', label: 'Trail' },
    { type: 'river_route', label: 'River route' },
    { type: 'sea_lane', label: 'Sea lane' }
  ];
  var TYPES = KINDS.map(function (k) { return k.type; });
  // Mirror MinRoadStops, MaxRoadStops and MaxRoadNameRunes on the server.
  var MIN_STOPS = 2;
  var MAX_STOPS = 100;
  var MAX_NAME = 80;
  // A day's walk at a normal pace: 3 miles an hour for 8 hours, the figure
  // the hex layer's own default uses. Water routes say only how far.
  var MILES_PER_DAY = 24;
  // How many miles one of each scale unit is (map_measure.js's units).
  var MILES_PER_UNIT = { miles: 1, km: 0.621371, feet: 1 / 5280, leagues: 3 };
  var UNIT_WORD = { miles: ['mile', 'miles'], km: ['km', 'km'], feet: ['foot', 'feet'], leagues: ['league', 'leagues'] };
  // A click this close to a pin, on screen, lands on the pin.
  var SNAP_PX = 16;
  // A stop this close to a pin, in map percent, takes the pin's name.
  var NAME_NEAR = 1.2;
  // Points sampled per leg of the curve.
  var SEGMENTS = 12;

  function isNum(v) { return typeof v === 'number' && isFinite(v); }
  function round3(v) { return Math.round(v * 1000) / 1000; }
  function clamp(v, lo, hi) { return Math.min(hi, Math.max(lo, v)); }

  function isRoadType(t) { return TYPES.indexOf(t) !== -1; }
  function kindLabel(t) {
    for (var i = 0; i < KINDS.length; i++) if (KINDS[i].type === t) return KINDS[i].label;
    return 'Road';
  }
  function onFoot(t) { return t === 'road' || t === 'trail'; }

  // stopsOf reads a road's usable stops.
  function stopsOf(points) {
    if (!Array.isArray(points)) return [];
    return points.filter(function (p) { return p && isNum(p.x) && isNum(p.y); });
  }

  // curve samples a Catmull-Rom spline through every point, in whatever units
  // the points are in. It passes through each stop, so a road meets its
  // places; two points are a straight line.
  function curve(points, segments) {
    var n = points.length;
    if (n < 3) return points.slice();
    var seg = segments || SEGMENTS;
    var out = [points[0]];
    for (var i = 0; i < n - 1; i++) {
      var p0 = points[i - 1] || points[i], p1 = points[i], p2 = points[i + 1], p3 = points[i + 2] || points[i + 1];
      for (var s = 1; s <= seg; s++) {
        var t = s / seg, t2 = t * t, t3 = t2 * t;
        out.push({
          x: 0.5 * (2 * p1.x + (-p0.x + p2.x) * t + (2 * p0.x - 5 * p1.x + 4 * p2.x - p3.x) * t2 + (-p0.x + 3 * p1.x - 3 * p2.x + p3.x) * t3),
          y: 0.5 * (2 * p1.y + (-p0.y + p2.y) * t + (2 * p0.y - 5 * p1.y + 4 * p2.y - p3.y) * t2 + (-p0.y + 3 * p1.y - 3 * p2.y + p3.y) * t3)
        });
      }
    }
    return out;
  }

  // pathLength is the length of a polyline, in its own units.
  function pathLength(pts) {
    var t = 0;
    for (var i = 1; i < pts.length; i++) t += Math.hypot(pts[i].x - pts[i - 1].x, pts[i].y - pts[i - 1].y);
    return t;
  }

  // toPixels turns map-percent points into map pixels.
  function toPixels(points, mapW, mapH) {
    return points.map(function (p) { return { x: p.x / 100 * mapW, y: p.y / 100 * mapH }; });
  }

  // unitsPerPixel is how many of the scale's units one map pixel covers, or
  // null with no usable scale. It reads the scale exactly as map_measure.js
  // does (the test pins the two together).
  function unitsPerPixel(scale, mapW, mapH) {
    if (!scale || !scale.a || !scale.b || !MILES_PER_UNIT[scale.unit]) return null;
    var len = Number(scale.length);
    if (!(len > 0) || !isFinite(len)) return null;
    var px = Math.hypot((scale.b.x - scale.a.x) / 100 * mapW, (scale.b.y - scale.a.y) / 100 * mapH);
    if (!(px > 0)) return null;
    return len / px;
  }

  // fmt is a distance as people read it: whole numbers from 10 up, one
  // decimal below (as the Measure tool writes them).
  function fmt(n) {
    if (n >= 100) return Math.round(n).toLocaleString('en-US');
    if (n >= 10) return String(Math.round(n));
    return String(Math.round(n * 10) / 10);
  }

  // daysText is the time on foot, in half days: "about 3 days on foot",
  // "about 1½ days on foot", "under a day on foot".
  function daysText(miles) {
    if (!(miles > 0)) return '';
    var halves = Math.round(miles / MILES_PER_DAY * 2);
    if (halves < 2) return 'under a day on foot';
    var whole = Math.floor(halves / 2), half = halves % 2 === 1;
    var n = whole + (half ? '½' : '');
    return 'about ' + n + (halves === 2 ? ' day' : ' days') + ' on foot';
  }

  // nearestPlace is the named place within NAME_NEAR of a stop, or null.
  // Distances are in pixels, so a wide map does not stretch the reach.
  function nearestPlace(stop, places, mapW, mapH) {
    var best = null, bestD = Infinity;
    var reach = NAME_NEAR / 100 * Math.max(mapW, mapH);
    (places || []).forEach(function (pl) {
      if (!pl || !pl.name || !isNum(pl.x) || !isNum(pl.y)) return;
      var d = Math.hypot((pl.x - stop.x) / 100 * mapW, (pl.y - stop.y) / 100 * mapH);
      if (d <= reach && d < bestD) { best = pl; bestD = d; }
    });
    return best;
  }

  // via is the names of the places a road passes through, in order, with a
  // place named twice in a row said once.
  function via(points, places, mapW, mapH) {
    var out = [];
    stopsOf(points).forEach(function (s) {
      var pl = nearestPlace(s, places, mapW, mapH);
      if (pl && out[out.length - 1] !== pl.name) out.push(pl.name);
    });
    return out;
  }

  // readout is what the bar and the label say about a road. distance and days
  // are empty without a scale; days only for roads and trails.
  function readout(d, env) {
    var pts = stopsOf(d && d.points);
    var w = env.mapW > 0 ? env.mapW : 1000, h = env.mapH > 0 ? env.mapH : 1000;
    var out = { name: (d && d.text_content) || '', kind: kindLabel(d && d.drawing_type), via: via(pts, env.places, w, h), distance: '', days: '', miles: 0 };
    var per = unitsPerPixel(env.scale, w, h);
    if (per && pts.length >= 2) {
      var n = pathLength(curve(toPixels(pts, w, h))) * per;
      var unit = env.scale.unit;
      out.distance = fmt(n) + ' ' + (UNIT_WORD[unit][fmt(n) === '1' ? 0 : 1]);
      out.miles = n * MILES_PER_UNIT[unit];
      if (onFoot(d.drawing_type)) out.days = daysText(out.miles);
    }
    return out;
  }

  // summary is the readout as one line: "King's Road · Oakhold → Millbrook
  // → Harbor · 74 miles · about 3 days on foot".
  function summary(r) {
    var parts = [r.name || r.kind];
    if (r.via.length >= 2) parts.push(r.via.join(' → '));
    if (r.distance) parts.push(r.distance);
    if (r.days) parts.push(r.days);
    return parts.join(' · ');
  }

  // moveStop drags one stop to a map point (kept on the map). It returns null
  // when the stop would land on a neighbour, which the server refuses.
  function moveStop(points, i, p) {
    if (!Array.isArray(points) || i < 0 || i >= points.length) return null;
    var q = { x: round3(clamp(p.x, 0, 100)), y: round3(clamp(p.y, 0, 100)) };
    var prev = points[i - 1], next = points[i + 1];
    if ((prev && Math.hypot(prev.x - q.x, prev.y - q.y) < 0.05) || (next && Math.hypot(next.x - q.x, next.y - q.y) < 0.05)) return null;
    var out = points.slice();
    out[i] = q;
    return out;
  }

  // middleOf is the point halfway along a curve, and the direction there in
  // degrees, so a name can sit on the road reading left to right.
  function middleOf(pts) {
    var total = pathLength(pts);
    if (!(total > 0)) return null;
    var half = total / 2, t = 0;
    for (var i = 1; i < pts.length; i++) {
      var a = pts[i - 1], b = pts[i];
      var seg = Math.hypot(b.x - a.x, b.y - a.y);
      if (t + seg >= half) {
        var f = seg > 0 ? (half - t) / seg : 0;
        var deg = Math.atan2(b.y - a.y, b.x - a.x) * 180 / Math.PI;
        if (deg > 90) deg -= 180;
        if (deg < -90) deg += 180;
        return { x: a.x + (b.x - a.x) * f, y: a.y + (b.y - a.y) * f, angle: deg };
      }
      t += seg;
    }
    return null;
  }

  // longestLeg is the stretch of a sampled curve (from curve(), SEGMENTS per
  // leg) between the two stops that are furthest apart along it. The name goes
  // in its middle, so it never sits on a stop's pin.
  function longestLeg(pts, stops) {
    if (stops < 3) return pts;
    var best = null, bestLen = -1;
    for (var i = 0; i < stops - 1; i++) {
      var leg = pts.slice(i * SEGMENTS, (i + 1) * SEGMENTS + 1);
      var len = pathLength(leg);
      if (len > bestLen) { best = leg; bestLen = len; }
    }
    return best || pts;
  }

  var pure = {
    KINDS: KINDS, TYPES: TYPES, MIN_STOPS: MIN_STOPS, MAX_STOPS: MAX_STOPS, MAX_NAME: MAX_NAME,
    MILES_PER_DAY: MILES_PER_DAY, SNAP_PX: SNAP_PX,
    isRoadType: isRoadType, kindLabel: kindLabel, stopsOf: stopsOf, curve: curve, pathLength: pathLength,
    toPixels: toPixels, unitsPerPixel: unitsPerPixel, fmt: fmt, daysText: daysText, nearestPlace: nearestPlace,
    via: via, readout: readout, summary: summary, moveStop: moveStop, middleOf: middleOf, longestLeg: longestLeg
  };

  // ---- Browser-only part ----

  if (typeof window === 'undefined' || typeof document === 'undefined') {
    if (typeof module !== 'undefined' && module.exports) module.exports = pure;
    return;
  }


  var styleAdded = false;
  function addStyle() {
    if (styleAdded || document.getElementById('mp-roads-style')) { styleAdded = true; return; }
    styleAdded = true;
    var s = document.createElement('style');
    s.id = 'mp-roads-style';
    // Each kind is a token with a fallback, so a theme can restyle roads; the
    // casing is the sheet colour, which lifts the line off any map picture.
    s.textContent = [
      '.mp-road, .mp-road-case { fill: none; stroke-linecap: round; stroke-linejoin: round; vector-effect: non-scaling-stroke; }',
      '.mp-road-case { stroke: var(--color-card-bg, #fff); stroke-opacity: 0.75; }',
      '.mp-road-road { stroke: var(--mp-road-color, #8a5a2c); stroke-width: 4px; }',
      '.mp-road-case-road { stroke-width: 7px; }',
      '.mp-road-trail { stroke: var(--mp-trail-color, #9a7b4f); stroke-width: 2.5px; stroke-dasharray: 7 5; }',
      '.mp-road-case-trail { stroke-width: 5px; stroke-opacity: 0.55; }',
      '.mp-road-river_route { stroke: var(--mp-river-route-color, rgb(59 130 246)); stroke-width: 4px; }',
      '.mp-road-case-river_route { stroke-width: 7px; }',
      '.mp-road-sea_lane { stroke: var(--mp-sea-lane-color, rgb(37 99 235)); stroke-width: 2.5px; stroke-dasharray: 2 7; }',
      '.mp-road-case-sea_lane { stroke-width: 5px; stroke-opacity: 0.5; }',
      '.mp-road-hit { stroke-linecap: round; }',
      '.mp-road-hidden { opacity: 0.55; }',
      '.mp-road-lbl-icon { background: none; border: 0; pointer-events: none; }',
      '.mp-road-lbl { position: absolute; left: 0; top: 0; transform-origin: 0 0; white-space: nowrap; font: italic 600 12px/1.2 system-ui, sans-serif; color: var(--color-text-primary, #111827); text-shadow: 0 0 3px var(--color-card-bg, #fff), 0 0 3px var(--color-card-bg, #fff), 0 0 2px var(--color-card-bg, #fff); pointer-events: none; }',
      '.mp-road-draft { fill: none; stroke: var(--mp-accent, #6366f1); stroke-width: 3px; stroke-dasharray: 6 4; stroke-linecap: round; vector-effect: non-scaling-stroke; pointer-events: none; }',
      '.mp-road-stop-icon { background: none; border: 0; pointer-events: none; }',
      '.mp-road-stop { box-sizing: border-box; width: 10px; height: 10px; border-radius: 50%; background: var(--color-card-bg, #fff); border: 2px solid var(--mp-accent, #6366f1); }',
      '@keyframes mp-road-fade { from { opacity: 0; } to { opacity: 1; } }',
      '.mp-road-in { animation: mp-road-fade var(--dur-standard, 200ms) var(--ease-out, cubic-bezier(0.16, 1, 0.3, 1)) both; }',
      '@media (prefers-reduced-motion: reduce) { .mp-road-in { animation: none; } }'
    ].join('\n');
    document.head.appendChild(s);
  }

  // labelPane is the shapes module's name pane, so road and shape names share
  // one layer above the drawings; without it the names sit with the lines.
  function labelPane(map) {
    if (!map.getPane('mpShapeLabels') && window.ChronicleMapShapes && window.ChronicleMapShapes.labelPane) {
      window.ChronicleMapShapes.labelPane(map);
    }
    return map.getPane('mpShapeLabels') ? 'mpShapeLabels' : 'overlayPane';
  }

  // render returns the Leaflet layer for a road: its casing, its line, a wide
  // invisible line to pick it by, and its name along the middle. env: { map,
  // toLatLng, interactive, animate }. Returns null for a road too damaged to
  // draw.
  function render(d, env) {
    addStyle();
    var stops = stopsOf(d.points);
    if (stops.length < 2 || !isRoadType(d.drawing_type)) return null;
    var map = env.map;
    // The curve is computed in map percent and drawn through the viewer's own
    // conversion, so it lands where the stops do at any zoom.
    var pts = curve(stops);
    var lls = pts.map(env.toLatLng);
    var t = d.drawing_type;
    var hidden = d.visibility === 'dm_only' ? ' mp-road-hidden' : '';
    var anim = env.animate ? ' mp-road-in' : '';
    var group = L.featureGroup();
    group.addLayer(L.polyline(lls, { className: 'mp-road-case mp-road-case-' + t + hidden + anim, interactive: false, smoothFactor: 0.5 }));
    var line = L.polyline(lls, { className: 'mp-road mp-road-' + t + hidden + anim, interactive: !!env.interactive, smoothFactor: 0.5 });
    group.addLayer(line);
    if (env.interactive) {
      group.addLayer(L.polyline(lls, { className: 'mp-road-hit', weight: 16, opacity: 0, interactive: true, smoothFactor: 0.5 }));
    }
    if (d.text_content) {
      var lbl = L.marker(lls[0], {
        pane: labelPane(map), interactive: false, keyboard: false,
        icon: L.divIcon({ className: 'mp-road-lbl-icon', html: '', iconSize: [0, 0] })
      });
      lbl._mpSkip = true;
      var place = function () {
        var e = lbl.getElement();
        if (!e || !lbl._map) return;
        var px = lls.map(function (ll) { return map.latLngToLayerPoint(ll); });
        var mid = middleOf(longestLeg(px, stops.length));
        if (!mid) return;
        lbl.setLatLng(map.layerPointToLatLng(L.point(mid.x, mid.y)));
        var span = e.firstChild;
        if (!span) { span = document.createElement('span'); span.className = 'mp-road-lbl'; e.appendChild(span); }
        span.textContent = d.text_content;
        // Centred on the road and lifted just above it, turned to follow it.
        span.style.transform = 'rotate(' + mid.angle.toFixed(1) + 'deg) translate(-50%, -130%)';
      };
      lbl.on('add', function () { place(); map.on('zoomend', place); });
      lbl.on('remove', function () { map.off('zoomend', place); });
      group.addLayer(lbl);
    }
    return group;
  }

  // snap moves a click onto a place when one is within SNAP_PX on screen.
  // places are { x, y, name } in map percent. Returns { pt, place }.
  function snap(map, latlng, places, toLatLng, toPercent) {
    var at = map.latLngToContainerPoint(latlng);
    var best = null, bestD = SNAP_PX;
    (places || []).forEach(function (pl) {
      if (!pl || !isNum(pl.x) || !isNum(pl.y)) return;
      var c = map.latLngToContainerPoint(toLatLng(pl));
      var dd = Math.hypot(c.x - at.x, c.y - at.y);
      if (dd <= bestD) { best = pl; bestD = dd; }
    });
    if (best) return { pt: { x: round3(best.x), y: round3(best.y) }, place: best };
    var p = toPercent(latlng);
    return { pt: { x: round3(p.x), y: round3(p.y) }, place: null };
  }

  window.ChronicleMapRoads = Object.assign({ render: render, snap: snap, ensureStyle: addStyle }, pure);
})();
