/**
 * map_hexes.js -- hexes as a layer on a Chronicle map.
 *
 * When a map's grid type is "hex" the viewer hands this module its context and
 * the module draws the whole hex layer itself: the hex lines, the painted
 * terrain, the names, and the Hexes tool (Look and Paint) with its panel. It
 * owns the lines because one set is enough: while it is running the viewer
 * does not draw its plain hex grid underneath (ctx.onHexLines).
 *
 * The layer is one SVG laid over the map in a Leaflet pane at z-index 390,
 * above pictures (380) and below the vector drawings (400). Each map picks its
 * terrain art (display_settings hexes.art), and everyone sees that one:
 *  - Simple draws one path per terrain kind (a flat colour plus a repeating
 *    icon pattern), never one element per hex.
 *  - Detailed and Realistic draw tiles from map_hex_art.js onto one canvas at
 *    the bottom of the same pane, so the hatch, party, trip and hover in the
 *    SVG stay on top. Only hexes in view are drawn, the canvas is redrawn when
 *    a pan or zoom ends (not every frame), and tiles are cached per terrain,
 *    piece and zoom step in a bounded cache. Realistic tiles are costly, so
 *    they are painted in workers and kept in the browser between visits
 *    (TilePool), or, where workers cannot run, a few at a time between frames;
 *    a flat colour or a nearby size stands in until they are ready.
 * In Realistic each terrain has a dozen pieces; a hex's piece is the one it was
 * painted with, or, for Mix (null), one picked from where it sits, so it never
 * changes on a redraw. The art uses only the cells this viewer was sent, so it
 * cannot show fogged land. Only a hex that is changing right now gets its own
 * short-lived elements, to cross-fade the old art into the new.
 *
 * Hex maths are pointy-top with odd rows shifted right, the same layout as the
 * viewer's plain grid and the server (hex.go). The pure parts are at the top
 * and exported for test/js/map_hexes.test.mjs; the browser part needs Leaflet
 * and window.chronicleMap.
 *
 * By default the field covers the whole map. When the layer is pinned to a
 * picture (layer.anchor_drawing_id) the field is laid inside that picture's box
 * and follows it live as it is moved or resized: the geometry is built once in
 * a box 1000 wide, and the picture's position and size only change one
 * transform, so cell keys never change with the picture's size.
 *
 * Data comes from, and is saved to, the REST API:
 *   GET   /campaigns/:id/maps/:mid/hexes          layer + the cells this viewer may see
 *   PATCH /campaigns/:id/maps/:mid/hexes/cells    { cells: [{col,row,terrain?,piece?,road?,river?,trail?,name?,notes?}] }
 *   PUT   /campaigns/:id/maps/:mid/hexes/layer    { anchor_drawing_id?, fog_enabled?, miles_per_hex?, miles_per_day?, art?, storm_test_id?, storm_region_id? } (owner or DM)
 *   POST  /campaigns/:id/maps/:mid/hexes/fog      { cells: [{col,row}], explored } or { reset: true } (DM)
 *   PUT   /campaigns/:id/maps/:mid/hexes/party    { col, row } -> { version, path }
 *   GET   /campaigns/:id/maps/:mid/hexes/storm    the sandstorm this viewer sees (also in the GET above)
 *   GET   /campaigns/:id/maps/:mid/hexes/storm/choices   tests and places the DM may link (owner or DM)
 * PATCH is partial: a stroke sends only terrain, an edit of a name sends only
 * the name. A line (road, river, trail) is a number 0..63 whose bit i is the
 * exit through side i (east first, clockwise), or null to take it off the hex.
 * The server decides who may write; ctx.canPaintHexes (the same rule as
 * HexService.requireWriter) only decides what is offered.
 *
 * Fog of war. A viewer who cannot see DM-only content is sent explored cells
 * only, so "unexplored" on their side is simply every field hex without a
 * cell; the DM is sent every cell with its explored flag. Unexplored hexes are
 * drawn as part of the shared smoke (map_shadow.js, one union mask, so overlaps
 * never darken) for players and faintly hatched for the DM. The server tells
 * every client "hex.changed" with a version (and, when safe, the party's path);
 * the client refetches the filtered read, never trusting the event for data.
 *
 * Trips. Plan a trip is open to everyone who can see the layer. The destination
 * is the viewer's own: it lives in localStorage, per person and map, and is
 * never sent anywhere, so a plan cannot tell the table where someone is
 * heading. The readout uses only what the filtered read already sent; land a
 * fogged viewer has not been shown reads as "unexplored land". Only the miles
 * per hex and per day travel to the server (owner or DM).
 */
(function () {
  'use strict';

  var NS = 'http://www.w3.org/2000/svg';
  var SQRT3 = Math.sqrt(3);

  // The terrain list, hex outline, centres and line drawing are shared with the
  // AI review's picture of a hex map, so they live in map_hex_look.js.
  var Look = (typeof window !== 'undefined' ? window : globalThis).ChronicleHexLook;
  var TERRAINS = Look.TERRAINS, COLOR = Look.COLOR, SIMPLE = Look.SIMPLE, ICON_SCALE = Look.ICON_SCALE;
  var hexD = Look.hexD, center = Look.center, noise01 = Look.noise01;
  var sideNeighbor = Look.sideNeighbor, sideToward = Look.sideToward, oppositeSide = Look.oppositeSide;
  var linePath = Look.linePath, roadLine = Look.roadLine;

  // Hexes along one axis, one more than the server's MaxHexCoord (hex.go), so
  // the field never offers a position the server would refuse.
  var MAX_HEX_AXIS = 400;
  // A keepalive request body may not exceed 64 KiB in browsers; stay under it.
  var KEEPALIVE_MAX_BYTES = 60000;
  // The server's limit on entries per request.
  var BATCH_MAX = 500;
  // The most hexes one Fill reaches, and the most strokes Undo remembers.
  var FILL_MAX = 4000;
  var UNDO_MAX = 60;
  // A layer this dense is skipped, as the plain grid does, so a tiny grid size
  // on a huge picture cannot freeze the page.
  var MAX_POSITIONS = 60000;
  // How long the old art takes to fade into the new, and how long painting
  // waits for more strokes before it saves.
  var FX_MS = 480;
  var FILL_CHUNK = 16;      // the Simple terrain is drawn in blocks this many hexes across, so an edit rebuilds one block
  var FLUSH_MS = 250;
  var TEXT_FLUSH_MS = 700;
  // How long a new trip line eases in, and the stagger between its hexes.
  var TRIP_EASE_MS = 900;
  var TRIP_STAGGER_MS = 40;

  // ---- Pure maths ----

  function key(col, row) { return col + ',' + row; }

  // geometry lays the hex field over the whole map. gridSize is the stored
  // grid.size, measured as if the map were 1000 wide; hex (0,0) is centred on
  // the map's top-left corner, which is where the plain grid starts too.
  function geometry(gridSize, mapW, mapH) {
    var r = gridSize * mapW / 1000 / 2;
    var w = SQRT3 * r;
    return {
      r: r, w: w, ox: 0, oy: 0,
      cols: Math.min(MAX_HEX_AXIS, Math.ceil(mapW / w) + 1),
      rows: Math.min(MAX_HEX_AXIS, Math.ceil((mapH + r) / (1.5 * r)))
    };
  }

  // gridSizeFor is the grid size that fits about n hexes across.
  function gridSizeFor(n) { return Math.round(2000 / (SQRT3 * n)); }

  // acrossFor is how many hexes across a grid size gives, to the nearest one;
  // a Size step's own grid size reads as that step, since rounding the grid
  // size to a whole number can tip the small hexes one over.
  function acrossFor(size) {
    for (var i = 0; i < SIZE_STEPS.length; i++) if (gridSizeFor(SIZE_STEPS[i]) === size) return SIZE_STEPS[i];
    return size > 0 ? Math.round(2000 / (SQRT3 * size)) : 0;
  }

  // sizeStepFor is the Size step nearest a stored grid size, so a size set
  // in the settings sheet still puts the slider somewhere sensible.
  function sizeStepFor(size) {
    var best = 0, bestD = Infinity, n = acrossFor(size);
    for (var i = 0; i < SIZE_STEPS.length; i++) {
      var d = Math.abs(SIZE_STEPS[i] - n);
      if (d < bestD) { best = i; bestD = d; }
    }
    return best;
  }

  // The width a pinned field is built at. grid.size is measured as if the
  // picture were this wide, so a picture's real size only scales the result.
  var REF_W = 1000;

  function clampAxis(n) { return Math.max(1, Math.min(MAX_HEX_AXIS, n)); }

  // anchoredGeometry lays the field inside a box (boxW by boxH, origin 0,0): hex
  // (0,0) is the first hex that fits whole at the top-left, and the field stops
  // where the next hex would cross the right or bottom edge, so no hex spills
  // off the picture. Mirrors NewAnchoredHexGeometry in hex.go.
  function anchoredGeometry(gridSize, boxW, boxH) {
    var r = gridSize * boxW / 1000 / 2;
    var w = SQRT3 * r;
    if (!(r > 0)) return { r: r, w: w, ox: 0, oy: 0, cols: 0, rows: 0 };
    return {
      r: r, w: w, ox: w / 2, oy: r,
      cols: clampAxis(Math.floor((boxW - 1.5 * w) / w) + 1),
      rows: clampAxis(Math.floor((boxH - 2 * r) / (1.5 * r)) + 1)
    };
  }

  // boxFromPoints turns a picture's two corners (map percentages) into a box in
  // map pixels, or null when they do not make a usable box.
  function boxFromPoints(points, mapW, mapH) {
    if (!Array.isArray(points) || points.length !== 2) return null;
    var a = points[0], b = points[1];
    if (!a || !b || !isFinite(a.x) || !isFinite(a.y) || !isFinite(b.x) || !isFinite(b.y)) return null;
    var box = {
      x: Math.min(a.x, b.x) / 100 * mapW, y: Math.min(a.y, b.y) / 100 * mapH,
      w: Math.abs(b.x - a.x) / 100 * mapW, h: Math.abs(b.y - a.y) / 100 * mapH
    };
    return box.w > 0 && box.h > 0 ? box : null;
  }

  // layoutFor is where the field is and how it sits on the map: the geometry in
  // its own units, and the transform {x, y, s} that carries those units to map
  // pixels. With no box the field covers the whole map and the transform does
  // nothing; with a box the geometry is always built REF_W wide, so moving or
  // resizing the picture changes only the transform.
  function layoutFor(gridSize, box, mapW, mapH) {
    if (!box) return { geo: geometry(gridSize, mapW, mapH), xf: { x: 0, y: 0, s: 1 } };
    var s = box.w / REF_W;
    return { geo: anchoredGeometry(gridSize, REF_W, box.h / s), xf: { x: box.x, y: box.y, s: s } };
  }

  // hexAtMap is the hex under a map point (pixels), or null outside the field.
  function hexAtMap(lay, x, y) {
    return hexAt(lay.geo, (x - lay.xf.x) / lay.xf.s, (y - lay.xf.y) / lay.xf.s);
  }

  function xfAttr(xf) { return 'translate(' + xf.x + ' ' + xf.y + ') scale(' + xf.s + ')'; }

  // hexAt is the hex under a map point, or null outside the field. It rounds in
  // cube space so a point on a border lands in exactly one hex.
  function hexAt(g, x, y) {
    if (!(g.r > 0)) return null;
    x -= g.ox; y -= g.oy;
    var cx = (SQRT3 / 3 * x - y / 3) / g.r;
    var cz = (2 / 3 * y) / g.r;
    var cy = -cx - cz;
    var rx = Math.round(cx), ry = Math.round(cy), rz = Math.round(cz);
    var dx = Math.abs(rx - cx), dy = Math.abs(ry - cy), dz = Math.abs(rz - cz);
    if (dx > dy && dx > dz) rx = -ry - rz;
    else if (dy <= dz) rz = -rx - ry;
    var row = rz + 0; // + 0 turns a -0 into 0
    var col = rx + (row - (row & 1)) / 2;
    if (col < 0 || row < 0 || col >= g.cols || row >= g.rows) return null;
    return { col: col, row: row };
  }

  function cubeOf(col, row) {
    var x = col - (row - (row & 1)) / 2;
    // 0 - x, not -x: negating zero would give -0, which prints and compares oddly.
    return [x, 0 - x - row, row];
  }

  // distance is the number of steps between two hexes.
  function distance(a, b) {
    var p = cubeOf(a.col, a.row), q = cubeOf(b.col, b.row);
    return Math.max(Math.abs(p[0] - q[0]), Math.abs(p[1] - q[1]), Math.abs(p[2] - q[2]));
  }

  // hexLine lists the hexes from a to b inclusive. A fast drag skips hexes
  // between two pointer samples; painting the line between them leaves no gaps.
  function hexLine(a, b) {
    var n = distance(a, b), p = cubeOf(a.col, a.row), q = cubeOf(b.col, b.row), out = [];
    for (var i = 0; i <= n; i++) {
      var t = n ? i / n : 0;
      var x = p[0] + (q[0] - p[0]) * t, y = p[1] + (q[1] - p[1]) * t, z = p[2] + (q[2] - p[2]) * t;
      var rx = Math.round(x), ry = Math.round(y), rz = Math.round(z);
      var dx = Math.abs(rx - x), dy = Math.abs(ry - y), dz = Math.abs(rz - z);
      if (dx > dy && dx > dz) rx = -ry - rz;
      else if (dy <= dz) rz = -rx - ry;
      out.push({ col: rx + (rz - (rz & 1)) / 2, row: rz + 0 });
    }
    return out;
  }

  // cellsPath joins the outlines of many hexes into one path, so a terrain
  // kind is one element however many hexes carry it.
  function cellsPath(g, cells) {
    var d = '';
    for (var i = 0; i < cells.length; i++) {
      var c = center(g, cells[i].col, cells[i].row);
      d += hexD(c[0], c[1], g.r);
    }
    return d;
  }

  // linesPath draws every hex outline of the field as one path.
  function linesPath(g) {
    var d = '';
    for (var row = 0; row < g.rows; row++) {
      for (var col = 0; col < g.cols; col++) {
        var c = center(g, col, row);
        d += hexD(c[0], c[1], g.r);
      }
    }
    return d;
  }

  // roadPath joins each road hex to the road hexes next to it, so a road
  // network of any shape is one path. A road hex with no road neighbour is a
  // dot, so painting one still shows something.
  function roadPath(g, cells) {
    var set = {}, i, d = '';
    for (i = 0; i < cells.length; i++) set[key(cells[i].col, cells[i].row)] = true;
    for (i = 0; i < cells.length; i++) {
      var a = cells[i], ac = center(g, a.col, a.row), linked = false;
      var even = !(a.row & 1);
      // Of each pair of neighbours, only the one to the right or below is
      // drawn from here, so a link is not drawn twice.
      var nb = [
        [a.col + 1, a.row],
        [even ? a.col - 1 : a.col, a.row + 1],
        [even ? a.col : a.col + 1, a.row + 1]
      ];
      var back = [
        [a.col - 1, a.row],
        [even ? a.col - 1 : a.col, a.row - 1],
        [even ? a.col : a.col + 1, a.row - 1]
      ];
      for (var j = 0; j < 3; j++) {
        if (set[key(back[j][0], back[j][1])]) linked = true;
        if (set[key(nb[j][0], nb[j][1])]) {
          var bc = center(g, nb[j][0], nb[j][1]);
          d += 'M' + ac[0].toFixed(1) + ' ' + ac[1].toFixed(1) + 'L' + bc[0].toFixed(1) + ' ' + bc[1].toFixed(1);
          linked = true;
        }
      }
      if (!linked) d += 'M' + ac[0].toFixed(1) + ' ' + ac[1].toFixed(1) + 'h0.01';
    }
    return d;
  }

  // LINES are the three lines a hex can carry, in the order the Lines drawer
  // offers them. A line lies on top of the land, so a hex has any of them
  // beside its terrain.
  var LINES = [['road', 'Road'], ['trail', 'Trail'], ['river', 'River']];

  // FAMILIES is the palette's reading order: like kinds sit together, one
  // family to a row of five. Road is not here: it is a line.
  var FAMILIES = [
    ['Green lands', ['plains', 'farmland', 'forest', 'jungle', 'swamp']],
    ['High and dry', ['hills', 'mountain', 'scrub', 'desert', 'badlands']],
    ['Harsh lands', ['snow', 'ice', 'waste', 'volcanic', 'cavern']],
    ['Water and places', ['coast', 'water', 'deep', 'town']]
  ];

  // SPIRAL lists a hex and the two rings around it as steps east and south-east.
  var SPIRAL = [[0, 0], [1, 0], [0, 1], [-1, 1], [-1, 0], [0, -1], [1, -1],
    [2, 0], [1, 1], [0, 2], [-1, 2], [-2, 2], [-2, 1], [-2, 0], [-1, -1], [0, -2], [1, -2], [2, -2], [2, -1]];
  var STAMP_KEY = { p: 'plains', f: 'forest', h: 'hills', m: 'mountain', w: 'water', s: 'swamp', d: 'desert', n: 'snow', t: 'town',
    J: 'jungle', F: 'farmland', S: 'scrub', B: 'badlands', W: 'waste', V: 'volcanic', C: 'coast', D: 'deep', I: 'ice', K: 'cavern' };
  // STAMPS are ready-made groups of hexes, written along SPIRAL; a dot leaves
  // the hex under it alone.
  var STAMPS = [
    ['Mountain range', 'mmhhmhhmh...hmh...h'],
    ['Lake and shore', 'wwwwwwwpffpsspffppf'],
    ['Island', 'hfpffpfCCCCCCCCCCCC'],
    ['Forest clearing', 'pffffffffhfffffhfff'],
    ['City and farms', 'tFFFFFFFFpffpFFphhp'],
    ['Volcano', 'VVVVVVVWBWWBWWBWWBW'],
    ['Oasis', 'wpSppSpdddddddddddd'],
    ['Marsh delta', 'sswssppswCwCwspfpfp'],
    ['Frozen north', 'IIIIIIInnmnnIDDInnm'],
    ['Canyon lands', 'BBSSBSSBSdddSBSdddS'],
    ['Cursed ruin', 'tWWWWWWWsfWsfWsfWsf'],
    ['Cave system', 'KKKKKKKmhmmhmmhmmhm']
  ];

  // stampCells is where a stamp's hexes land when its middle is on (col,row),
  // turned rot sixths of a circle.
  function stampCells(st, col, row, rot) {
    var c0 = cubeOf(col, row), out = [];
    for (var i = 0; i < st[1].length; i++) {
      var t = STAMP_KEY[st[1].charAt(i)];
      if (!t) continue;
      var q = SPIRAL[i][0], r = SPIRAL[i][1];
      for (var k = 0; k < (rot % 6 + 6) % 6; k++) { var q2 = 0 - r; r = q + r; q = q2; }
      var x = c0[0] + q, z = c0[2] + r;
      out.push({ col: x + (z - (z & 1)) / 2, row: z, terrain: t });
    }
    return out;
  }

  // around lists the hexes within n steps of (col,row).
  function around(col, row, n) {
    var out = [], h = { col: col, row: row };
    for (var r = row - n; r <= row + n; r++) {
      for (var c = col - n - 1; c <= col + n + 1; c++) {
        if (distance(h, { col: c, row: r }) <= n) out.push({ col: c, row: r });
      }
    }
    return out;
  }

  // lineValue reads a line number off the wire, or null for anything else.
  function lineValue(v) {
    return typeof v === 'number' && v >= 0 && v <= 63 && v === Math.floor(v) ? v : null;
  }

  // lineOf is the line of one kind on the hex a getter finds, or null.
  function lineOf(get, kind, h) {
    var c = get(h.col, h.row);
    return c && c[kind] != null ? c[kind] : null;
  }

  // lineDraw is what drawing the line of kind does. With only a it marks the
  // hex (no exits if it had none). With a then b, the next hex of the drag, it
  // also opens the side of a that faces b and the side of b that faces a, so a
  // line joins only where it was drawn through. Returns the changed hexes as
  // { col, row, kind, value }; the cells are not touched.
  function lineDraw(get, kind, a, b) {
    var va = lineOf(get, kind, a), na = va == null ? 0 : va, out = [];
    if (!b) {
      if (va == null) out.push({ col: a.col, row: a.row, kind: kind, value: 0 });
      return out;
    }
    var vb = lineOf(get, kind, b), nb = vb == null ? 0 : vb, s = sideToward(a, b);
    if (s >= 0) { na |= 1 << s; nb |= 1 << oppositeSide(s); }
    if (va !== na) out.push({ col: a.col, row: a.row, kind: kind, value: na });
    if (vb !== nb) out.push({ col: b.col, row: b.row, kind: kind, value: nb });
    return out;
  }

  // lineRubOut takes every line off a hex and, on each neighbour, the exit
  // that pointed at it. A neighbour left with no exit only existed to join the
  // hex, so it loses that line too; one that was already a dot is left alone.
  // Land is not touched. allowed (optional) says which hexes may be changed:
  // a hex that may not be changed is left as it is, and rubbing out a hex that
  // may not be changed does nothing.
  function lineRubOut(get, col, row, allowed) {
    var out = [];
    if (allowed && !allowed(col, row)) return out;
    LINES.forEach(function (l) {
      if (lineOf(get, l[0], { col: col, row: row }) != null) out.push({ col: col, row: row, kind: l[0], value: null });
    });
    for (var i = 0; i < 6; i++) {
      var n = sideNeighbor(col, row, i), bit = 1 << oppositeSide(i);
      if (allowed && !allowed(n.col, n.row)) continue;
      LINES.forEach(function (l) {
        var v = lineOf(get, l[0], n);
        if (v != null && (v & bit)) out.push({ col: n.col, row: n.row, kind: l[0], value: (v & ~bit) || null });
      });
    }
    return out;
  }

  // floodSame lists the hexes that touch h through hexes of the same kind
  // (kindAt gives a hex's terrain or null) and pass within. allowed (optional)
  // names the hexes the flood may enter at all: it neither includes nor passes
  // through any other, and a start hex that is not allowed floods nothing. It
  // stops at max; capped says it did, so the caller can tell the person.
  function floodSame(h, kindAt, within, max, allowed) {
    if (allowed && !allowed(h)) return { list: [], capped: false };
    var want = kindAt(h.col, h.row), seen = {}, todo = [h], out = [];
    seen[key(h.col, h.row)] = true;
    while (todo.length && out.length < max) {
      var c = todo.pop();
      out.push(c);
      neighbors(c.col, c.row).forEach(function (n) {
        var k = key(n.col, n.row);
        if (seen[k] || !within(n) || (allowed && !allowed(n))) return;
        seen[k] = true;
        if (kindAt(n.col, n.row) === want) todo.push(n);
      });
    }
    return { list: out, capped: todo.length > 0 };
  }

  // hexChangeable is whether a writer may change a hex. With fog on, a viewer
  // who is not sent every hex may change only hexes the party has explored (the
  // server refuses a whole batch otherwise); everyone else may change any.
  function hexChangeable(fogOn, seesAll, cell) {
    return !fogOn || seesAll || !!(cell && cell.explored);
  }

  // pushStep adds a step to an undo or redo log, dropping the oldest past the cap.
  function pushStep(log, st) {
    log.push(st);
    while (log.length > UNDO_MAX) log.shift();
  }

  // batches splits queued changes into requests the server accepts. Each entry
  // carries only the fields that changed, which is what keeps a paint stroke
  // from touching a hex's name or notes.
  function batches(entries) {
    var out = [];
    for (var i = 0; i < entries.length; i += BATCH_MAX) out.push({ cells: entries.slice(i, i + BATCH_MAX) });
    return out;
  }

  // mergeEntry folds a later change to the same hex into the queued one. A
  // field set to null stays in the entry, because null is what clears it.
  function mergeEntry(queued, change) {
    var out = { col: queued.col, row: queued.row };
    ['terrain', 'piece', 'road', 'river', 'trail', 'name', 'notes'].forEach(function (f) {
      if (Object.prototype.hasOwnProperty.call(queued, f)) out[f] = queued[f];
      if (Object.prototype.hasOwnProperty.call(change, f)) out[f] = change[f];
    });
    return out;
  }


  // ---- Fog and the party (pure) ----

  var STEP_MS = 170;   // time the party token takes to cross one hex
  var LIFT = 0.12;     // the token's little hop, as a fraction of a hex radius

  // neighbors lists the six hexes around (col,row), odd rows shifted right.
  // Its order is not Go's Neighbors order: anything that names a side of a
  // hex (a line's exits) uses sideNeighbor.
  function neighbors(col, row) {
    var odd = row & 1;
    return [
      { col: col + 1, row: row }, { col: col - 1, row: row },
      { col: col + (odd ? 1 : 0), row: row - 1 }, { col: col + (odd ? 0 : -1), row: row - 1 },
      { col: col + (odd ? 1 : 0), row: row + 1 }, { col: col + (odd ? 0 : -1), row: row + 1 }
    ];
  }

  // unexploredKeys lists every hex of the field that is not in the explored
  // set (an object keyed "col,row"). One definition of "unexplored" for the
  // smoke, the DM's hatch and the click card.
  function unexploredKeys(g, explored) {
    var out = [];
    for (var row = 0; row < g.rows; row++) {
      for (var col = 0; col < g.cols; col++) {
        if (!explored[key(col, row)]) out.push({ col: col, row: row });
      }
    }
    return out;
  }

  // fogPolygons turns hexes into flat corner lists [x0,y0,x1,y1,...] in a
  // canvas whose pixels are sx and sy per map pixel, through the field's
  // transform xf. The shadow module fills them into its mask.
  function fogPolygons(g, xf, list, sx, sy) {
    var out = [];
    for (var i = 0; i < list.length; i++) {
      var c = center(g, list[i].col, list[i].row), poly = [];
      for (var k = 0; k < 6; k++) {
        var a = Math.PI / 3 * k - Math.PI / 2;
        poly.push((xf.x + (c[0] + g.r * Math.cos(a)) * xf.s) * sx, (xf.y + (c[1] + g.r * Math.sin(a)) * xf.s) * sy);
      }
      out.push(poly);
    }
    return out;
  }

  // walkPoint is where the party token is, elapsed ms after it set off along
  // points ([[x,y],...] hex centres). Each hex takes stepMs, eased so the token
  // pauses a beat at every hex, with a small hop of lift pixels between them.
  // done is true once it has arrived.
  function walkPoint(points, elapsed, stepMs, lift) {
    var n = points.length - 1;
    if (n < 1) return { x: points[0][0], y: points[0][1], done: true };
    var e = Math.max(0, elapsed) / stepMs;
    if (e >= n) return { x: points[n][0], y: points[n][1], done: true };
    var i = Math.floor(e), f = e - i;
    f = f * f * (3 - 2 * f);
    var a = points[i], b = points[i + 1];
    return {
      x: a[0] + (b[0] - a[0]) * f,
      y: a[1] + (b[1] - a[1]) * f - Math.sin(f * Math.PI) * lift,
      done: false
    };
  }

  // revealSchedule says when each hex a move reveals should come out of the
  // fog: the hexes around path[i] when the token is half a step into hex i.
  // A hex near several path hexes appears with the first. The field's edge
  // clips it, as the server does. Returns [{col,row,at}] with at in ms.
  function revealSchedule(path, stepMs, g) {
    var seen = {}, out = [];
    function add(c, at) {
      if (c.col < 0 || c.row < 0 || c.col >= g.cols || c.row >= g.rows) return;
      var k = key(c.col, c.row);
      if (seen[k]) return;
      seen[k] = true;
      out.push({ col: c.col, row: c.row, at: at });
    }
    for (var i = 0; i < path.length; i++) {
      var at = i * stepMs + stepMs / 2;
      add(path[i], at);
      neighbors(path[i].col, path[i].row).forEach(function (n) { add(n, at); });
    }
    return out;
  }

  // fogBatches splits a reveal or hide into requests of at most BATCH_MAX
  // hexes, each saying which way it goes (the server refuses a body that does
  // not say). cells is [{col,row}].
  function fogBatches(cells, explored) {
    var out = [];
    for (var i = 0; i < cells.length; i += BATCH_MAX) {
      out.push({ cells: cells.slice(i, i + BATCH_MAX).map(function (c) { return { col: c.col, row: c.row }; }), explored: !!explored });
    }
    return out;
  }

  // partyMoverAllowed mirrors HexService.requirePartyMover, which decides what
  // is offered: a DM always, a scribe unless the map keeps the party to
  // owners, a player never. The server enforces it regardless.
  function partyMoverAllowed(o) {
    if (o.isDM) return true;
    return !!o.isScribe && o.partyWho !== 'owners';
  }

  // isStale is true when an event tells nothing new: its version is not past
  // the state this client last read, or is the version of a write this client
  // made itself (own is an object keyed by version), which echoes back.
  function isStale(known, incoming, own) {
    if (typeof incoming !== 'number' || incoming <= 0) return false;
    return incoming <= known || !!(own && own[incoming]);
  }

  // anyNews is true when one of the events that waited for a save still tells
  // something new. An echo often arrives before the save's own answer does, so
  // it can only be told apart once the answer has named the version; without
  // this every stroke would end in a reload, and a reload forgets Undo.
  function anyNews(known, waiting, own) {
    return (waiting || []).some(function (v) { return !isStale(known, v, own); });
  }

  // The mapped picture a viewer below DM level is shown while fog hides land
  // from them: the server's smudged copy. The version only busts the browser's
  // cache; the server always renders the current state.
  function playerImageURL(campaignID, mapID, version) {
    return '/campaigns/' + campaignID + '/maps/' + mapID + '/player-image?v=' + version;
  }

  // wantsPlayerCopy says whether the map picture must be the server's copy.
  // A layer pinned to a picture leaves the map's own picture alone. A page that
  // was served the copy keeps asking for it, because the original address is
  // not known to the page and the copy is always current.
  function wantsPlayerCopy(o) {
    if (o.dmViewer) return false;
    return (!!o.fogOn && !o.anchored) || !!o.startedWithCopy;
  }

  // ---- Trips (pure) ----

  var DEFAULT_MILES_PER_HEX = 6;
  var DEFAULT_MILES_PER_DAY = 24;
  // The server's bounds on both travel figures (MinTravelMiles..MaxTravelMiles in hex.go).
  var MAX_TRAVEL_MILES = 1000;
  // The Hexes tool's Size steps, as hexes across the map or picture, largest
  // hexes first. A hex is SQRT3/2 of the grid size wide (out of 1000), so
  // each step's grid size is 1000 / (count * SQRT3 / 2), rounded; all stay
  // inside the settings sheet's 10 to 300 range.
  var SIZE_STEPS = [10, 12, 15, 20, 25, 30, 40, 50, 60, 80];
  var TRIP_UNEXPLORED = 'unexplored land';
  var TRIP_OPEN = 'open country';
  var TRIP_KINDS = 3;

  var TERRAIN_NAME = {};
  TERRAINS.forEach(function (t) { TERRAIN_NAME[t[0]] = t[1].toLowerCase(); });

  // clampTravel turns what was typed into a whole number the server accepts,
  // or the fallback when it is not a number at all.
  function clampTravel(v, fallback) {
    if (v === '' || v === null || v === undefined) return fallback;
    var n = Math.floor(Number(v));
    if (!isFinite(n)) return fallback;
    return Math.max(1, Math.min(MAX_TRAVEL_MILES, n));
  }

  // tripPath is the straight hex line from the party to the destination,
  // both ends included, or an empty list when there is nothing to plan: no
  // party, no destination, or a destination under the party's feet.
  function tripPath(from, to) {
    if (!from || !to || (from.col === to.col && from.row === to.row)) return [];
    return hexLine(from, to);
  }

  // travelDays is the trip's length in days, rounded to halves. A trip that
  // goes anywhere is at least half a day, so a short hop never reads "0 days".
  function travelDays(miles, perDay) {
    if (!(miles > 0)) return 0;
    return Math.max(0.5, Math.round(miles / Math.max(1, perDay) * 2) / 2);
  }

  // tripTerrain lists the terrain kinds along a path, most frequent first and
  // at most TRIP_KINDS of them. The start hex is left out: the party is
  // already standing on it. When explored is given (a viewer the fog hides
  // land from) a hex outside it reads as unexplored land and its cell is never
  // looked at, so a stray cell cannot leak what the viewer was not shown.
  function tripTerrain(path, cells, explored) {
    var count = {}, order = [];
    path.slice(1).forEach(function (h) {
      var k = key(h.col, h.row), name;
      if (explored && !explored[k]) name = TRIP_UNEXPLORED;
      else {
        var c = cells && cells[k];
        name = (c && c.terrain && TERRAIN_NAME[c.terrain]) || TRIP_OPEN;
      }
      if (!count[name]) { count[name] = 0; order.push(name); }
      count[name]++;
    });
    return order.sort(function (a, b) { return count[b] - count[a]; }).slice(0, TRIP_KINDS);
  }

  // tripSummary is the readout for a path: o carries the miles per hex and per
  // day, the cells and, for a fogged viewer, the explored set. Null when the
  // path goes nowhere.
  function tripSummary(path, o) {
    if (!path || path.length < 2) return null;
    var n = path.length - 1;
    var miles = n * o.milesPerHex;
    var days = travelDays(miles, o.milesPerDay);
    return {
      hexes: n, miles: miles, days: days,
      head: n + (n === 1 ? ' hex' : ' hexes') + ' · ' + miles + ' miles',
      about: 'About ' + days + (days === 1 ? ' day' : ' days') + ' on foot',
      through: tripTerrain(path, o.cells, o.explored)
    };
  }

  // The plan is kept in this browser only, one per person and map, so it is
  // private by construction.
  function tripStorageKey(userID, mapID) { return 'chronicle.maptrip.' + (userID || 'anon') + '.' + mapID; }

  // parseTrip reads a stored destination back, or null for anything that is
  // not a hex inside the largest possible field.
  function parseTrip(raw) {
    var v;
    try { v = JSON.parse(raw); } catch (e) { return null; }
    if (!v || typeof v !== 'object') return null;
    var ok = function (n) { return typeof n === 'number' && isFinite(n) && Math.floor(n) === n && n >= 0 && n < MAX_HEX_AXIS; };
    return ok(v.col) && ok(v.row) ? { col: v.col, row: v.row } : null;
  }

  // ---- Terrain art (pure) ----

  // The art styles a map can choose (display_settings hexes.art). Anything
  // else reads as Detailed, the default, as Map.HexArt does on the server.
  var ART_STYLES = ['real', 'detailed', 'simple'];
  var DEFAULT_ART = 'detailed';
  var ART_LABELS = { real: 'Realistic', detailed: 'Detailed', simple: 'Simple' };
  // How Realistic lays out hexes left on Mix (display_settings hexes.land):
  // similar land gathered with soft edges, or every hex at random.
  var LAND_LABELS = { gathered: 'Gathered', scattered: 'Scattered' };
  function landOf(v) { return v === 'scattered' ? v : 'gathered'; }

  // pieceFor is the Realistic piece a hex shows: the stored one, or for Mix the
  // one the map's layout gives its place. Nothing else about the hex counts, so
  // naming it or changing its lines never swaps the picture.
  function pieceFor(HA, c, land) {
    if (c.piece != null || land === 'scattered') return HA.pieceOf(c.terrain, key(c.col, c.row), c.piece);
    return HA.landPiece(c.terrain, c.col, c.row);
  }

  function artOf(v) { return ART_STYLES.indexOf(v) >= 0 ? v : DEFAULT_ART; }

  // paintEntry is what one brush stroke writes to a hex: the terrain and, for a
  // terrain with pieces, the chosen piece or null for Mix. A road or a cleared
  // hex has no piece, so it goes back to Mix.
  function paintEntry(terrain, piece, hasPieces) {
    var t = terrain || null;
    return { terrain: t, piece: t && hasPieces && piece !== null && piece !== undefined ? piece : null };
  }

  // lowerRaised says which of a hex's two lower neighbours is a raised
  // Realistic tile too; a tile shows its cut side only where the hex below is
  // not. Water and roads are flat, and a hex the viewer was not sent counts as
  // flat, so the sides never hint at land under the fog.
  function lowerRaised(cells, col, row) {
    var even = !(row & 1);
    function raised(c, r) {
      var x = cells[key(c, r)];
      return !!(x && x.terrain && x.terrain !== 'water' && x.terrain !== 'deep' && x.terrain !== 'road');
    }
    return { bl: raised(even ? col - 1 : col, row + 1), br: raised(even ? col : col + 1, row + 1) };
  }

  // linesOf is the road, trail and river a hex carries, for its Realistic
  // tile to paint into the ground, or null when it carries none.
  function linesOf(c) {
    if (!c || (c.road == null && c.trail == null && c.river == null)) return null;
    return { road: c.road == null ? null : c.road, trail: c.trail == null ? null : c.trail, river: c.river == null ? null : c.river };
  }

  // linesKey tells tiles with different lines apart in the caches; a hex
  // with none keeps the key it always had.
  function linesKey(ln) {
    if (!ln) return '';
    function v(n) { return n == null ? '-' : String(n); }
    return '|L' + v(ln.road) + ',' + v(ln.trail) + ',' + v(ln.river);
  }

  // How far a hex's art reaches past the hex, in hex radii: a Realistic tile
  // stands up to 2.8 above its centre (a great peak) and 1.24 below (its cut
  // side), and the land's soft edges run 1.27 out to every side; Detailed
  // sprites stay near the hex.
  var ART_REACH = { real: { up: 2.9, down: 1.4, side: 1.3 }, detailed: { up: 1.3, down: 1.15, side: 1.05 } };

  // artRange is the block of hexes whose art can touch the field rectangle
  // (x0,y0)-(x1,y1), clamped to the field, or null when none can. reach is an
  // ART_REACH entry.
  function artRange(g, x0, y0, x1, y1, reach) {
    if (!(g.r > 0) || !(g.cols > 0) || !(g.rows > 0)) return null;
    var r0 = Math.max(0, Math.floor((y0 - g.oy - reach.down * g.r) / (1.5 * g.r)));
    var r1 = Math.min(g.rows - 1, Math.ceil((y1 - g.oy + reach.up * g.r) / (1.5 * g.r)));
    var c0 = Math.max(0, Math.floor((x0 - g.ox - reach.side * g.r) / g.w) - 1);
    var c1 = Math.min(g.cols - 1, Math.ceil((x1 - g.ox + reach.side * g.r) / g.w));
    if (r0 > r1 || c0 > c1) return null;
    return { c0: c0, c1: c1, r0: r0, r1: r1 };
  }

  function esc(s) { return Chronicle.escapeHtml(s); }

  // ---- The sandstorm ----
  //
  // The server works the storm out for each viewer (hex_storm.go) and sends
  // only what that viewer may know: on or off, where it comes from, and, when
  // they may follow the montage, the clear ring's size. These are the pure
  // parts of drawing it, tested without a DOM.

  var STORM_POLL_MS = 15000;    // an open viewer re-reads a storm that follows a tally or the calendar
  var STORM_IDLE_MS = 30000;    // with no input this long the sand eases to still
  var STORM_RING_MS = 500;      // the ring eases to a new size over about this long
  var STORM_ENERGY_MS = 900;    // the sand starts and settles over about this long
  var STORM_RING_MIN = 0.6, STORM_RING_MAX = 4.5;
  var STORM_STREAKS = 300;      // light streaks drifting through the haze; enough to read as wind
  var STORM_BUCKETS = 4;        // streak brightnesses, so a frame strokes four paths, not one per streak
  var STORM_FIELDS = 5;         // per streak: x and y (0..1 of the canvas), length (px), speed, brightness bucket
  var STORM_HAZE = { montage: 'rgba(196,150,92,.55)', weather: 'rgba(196,150,92,.42)' };
  var STORM_STREAK_RGBA = ['rgba(244,222,180,.18)', 'rgba(244,222,180,.27)', 'rgba(244,222,180,.36)', 'rgba(244,222,180,.45)'];
  var STORM_RING_RGBA = 'rgba(255,240,210,.7)';

  // stormOf reads the server's storm; anything it does not recognise is calm.
  // ring is the clear ring in hex radii, or null for sand over everything.
  function stormOf(s) {
    var live = !!(s && s.live);
    var src = s && s.on && (s.source === 'montage' || s.source === 'weather') ? s.source : '';
    if (!src) return { on: false, source: '', ring: null, label: '', live: live };
    var r = s.clear_hexes;
    var ring = src === 'montage' && typeof r === 'number' && isFinite(r) ? Math.max(STORM_RING_MIN, Math.min(STORM_RING_MAX, r)) : null;
    return { on: true, source: src, ring: ring, label: src === 'weather' && s.label ? String(s.label) : '', live: live };
  }

  // stormPollWanted is whether an open viewer should read the storm again:
  // only while it follows something no hex event announces, the tab is
  // visible and the layer is up for this viewer.
  function stormPollWanted(o) { return !!(o.live && o.layerOn && o.visible && !o.hidden); }

  // easeToward moves cur a step toward target, the step growing with the
  // frame's time, so the ease looks the same at any frame rate.
  function easeToward(cur, target, dt, ms) { return cur + (target - cur) * Math.min(1, Math.max(0, dt) / ms); }

  // stormIdle is whether the sand should settle: no input for a while, a
  // hidden tab, or a viewer who asked for less motion.
  function stormIdle(o) { return !!(o.reduced || o.hidden || o.now - o.lastInput > STORM_IDLE_MS); }

  // ---- The moving water ----
  //
  // Water on a Realistic map is repainted every frame by one WebGL canvas laid
  // over the art (the shader and the water info it reads are in
  // map_hex_art.js). Like the sand it eases to still and stops drawing when
  // nobody is looking. The overlay also carries magic (glowing runes, motes,
  // fireflies): a tile with magic brings water info too, so everything below
  // that says water holds for it.

  var WATER_SLOW_MS = 70;       // a water frame that took this long is a slow one
  var WATER_SLOW_FRAMES = 12;   // this many slow ones and the water is drawn more cheaply
  var WATER_IDLE_MS = 8000;     // with no input this long the water eases to still
  var WATER_EASE_MS = 650;      // the water starts and settles over about this long, so it is still in about two seconds
  var WATER_FRAME_MS = 33;      // no more than about thirty frames a second

  // waterIdle is whether the water should settle: no input for a while, a
  // pointer that left the map, a hidden tab, or a viewer for whom it holds
  // still (reduced motion, or a phone).
  function waterIdle(o) { return !!(o.still || o.hidden || o.left || o.now - o.lastInput > WATER_IDLE_MS); }

  // seedStreaks fills the streak table once; frames then only move it. rand
  // is Math.random in the page and a fixed sequence in tests. Buckets run in
  // blocks so each brightness is one path.
  function seedStreaks(n, rand) {
    var a = new Float32Array(n * STORM_FIELDS);
    for (var i = 0; i < n; i++) {
      var o = i * STORM_FIELDS;
      a[o] = rand(); a[o + 1] = rand(); a[o + 2] = 8 + rand() * 26; a[o + 3] = 0.6 + rand() * 1.2;
      a[o + 4] = Math.floor(i * STORM_BUCKETS / n);
    }
    return a;
  }

  // stepStreaks drifts the streaks with the wind, in place: a streak blown off
  // the right edge comes back on the left at a new height. energy 0 is still.
  function stepStreaks(a, dt, energy, w, h, rand) {
    if (!(energy > 0) || !(w > 0) || !(h > 0)) return;
    var dx = dt * 0.25 * energy / w, dy = dt * 0.03 * energy / h, pad = 30 / w;
    for (var o = 0; o < a.length; o += STORM_FIELDS) {
      a[o] += a[o + 3] * dx;
      a[o + 1] += a[o + 3] * dy;
      if (a[o] > 1 + pad) { a[o] = -pad; a[o + 1] = rand(); }
      if (a[o + 1] > 1) a[o + 1] -= 1;
    }
  }

  // ringReach is how many hex steps from the party the ring can touch.
  function ringReach(ring) { return Math.ceil(ring / SQRT3) + 1; }

  // ringFogHexes are the hexes the ring reaches that the viewer has not been
  // shown (explored is a set of "col,row"; null means every hex is shown).
  // The sand stays on them and the ring's line skips them, so a clear ring
  // never draws attention to land the fog hides.
  function ringFogHexes(party, ring, cols, rows, explored) {
    if (!party || !explored) return [];
    return around(party.col, party.row, ringReach(ring)).filter(function (h) {
      return h.col >= 0 && h.row >= 0 && h.col < cols && h.row < rows && !explored[key(h.col, h.row)];
    });
  }

  // stormNow is the DM's line under the pickers: what the table sees now.
  // Pass the storm a plain player sees (the server's storm_players), not the
  // DM's own, which also shows a hidden montage's ring.
  function stormNow(st) {
    if (!st.on) return 'No storm on the map now.';
    if (st.source === 'weather') return 'Sand covers every hex: the calendar has a sandstorm there today.';
    if (st.ring == null) return 'Sand covers every hex; the table sees no clear ring.';
    return 'Sand covers every hex but a clear ring around the party.';
  }

  // DRAWERS are the three tabs of Paint, and BRUSH_SIZES the hexes a brush
  // reaches from the pointer: one, seven or nineteen.
  var DRAWERS = [['land', 'Land'], ['lines', 'Lines'], ['stamps', 'Stamps']];
  var SIZE_NAMES = ['One hex', 'Seven hexes', 'Nineteen hexes'];

  if (typeof module !== 'undefined' && module.exports) {
    module.exports = {
      TERRAINS: TERRAINS, SIMPLE: SIMPLE, BATCH_MAX: BATCH_MAX, MAX_HEX_AXIS: MAX_HEX_AXIS, geometry: geometry, center: center,
      anchoredGeometry: anchoredGeometry, boxFromPoints: boxFromPoints, layoutFor: layoutFor, hexAtMap: hexAtMap, xfAttr: xfAttr,
      hexAt: hexAt, cubeOf: cubeOf, distance: distance, hexLine: hexLine, hexD: hexD,
      cellsPath: cellsPath, linesPath: linesPath, roadPath: roadPath, batches: batches, linesOf: linesOf, linesKey: linesKey,
      mergeEntry: mergeEntry,
      STEP_MS: STEP_MS, neighbors: neighbors, unexploredKeys: unexploredKeys, fogPolygons: fogPolygons,
      walkPoint: walkPoint, revealSchedule: revealSchedule, fogBatches: fogBatches,
      partyMoverAllowed: partyMoverAllowed, isStale: isStale, anyNews: anyNews, playerImageURL: playerImageURL,
      wantsPlayerCopy: wantsPlayerCopy,
      DEFAULT_MILES_PER_HEX: DEFAULT_MILES_PER_HEX, DEFAULT_MILES_PER_DAY: DEFAULT_MILES_PER_DAY, MAX_TRAVEL_MILES: MAX_TRAVEL_MILES,
      clampTravel: clampTravel, tripPath: tripPath, travelDays: travelDays, tripTerrain: tripTerrain, tripSummary: tripSummary,
      tripStorageKey: tripStorageKey, parseTrip: parseTrip,
      ART_STYLES: ART_STYLES, DEFAULT_ART: DEFAULT_ART, artOf: artOf, landOf: landOf, pieceFor: pieceFor, paintEntry: paintEntry, lowerRaised: lowerRaised,
      ART_REACH: ART_REACH, artRange: artRange,
      STAMPS: STAMPS, STAMP_KEY: STAMP_KEY, SPIRAL: SPIRAL, FAMILIES: FAMILIES, LINES: LINES, stampCells: stampCells, around: around,
      sideNeighbor: sideNeighbor, sideToward: sideToward, oppositeSide: oppositeSide, lineValue: lineValue,
      lineDraw: lineDraw, lineRubOut: lineRubOut, hexChangeable: hexChangeable, linePath: linePath, roadLine: roadLine, floodSame: floodSame, FILL_MAX: FILL_MAX,
      UNDO_MAX: UNDO_MAX, pushStep: pushStep,
      SIZE_STEPS: SIZE_STEPS, gridSizeFor: gridSizeFor, acrossFor: acrossFor, sizeStepFor: sizeStepFor,
      STORM_POLL_MS: STORM_POLL_MS, STORM_IDLE_MS: STORM_IDLE_MS, STORM_STREAKS: STORM_STREAKS, STORM_FIELDS: STORM_FIELDS,
      STORM_BUCKETS: STORM_BUCKETS, stormOf: stormOf, stormPollWanted: stormPollWanted, easeToward: easeToward,
      stormIdle: stormIdle, seedStreaks: seedStreaks, stepStreaks: stepStreaks, ringReach: ringReach,
      ringFogHexes: ringFogHexes, stormNow: stormNow,
      WATER_IDLE_MS: WATER_IDLE_MS, WATER_EASE_MS: WATER_EASE_MS, WATER_FRAME_MS: WATER_FRAME_MS, waterIdle: waterIdle
    };
  }
  if (typeof window === 'undefined') return;

  // ---- Browser part ----

  var uidCounter = 0;
  var reduceQuery = window.matchMedia ? window.matchMedia('(prefers-reduced-motion: reduce)') : null;
  function reduced() { return !!(reduceQuery && reduceQuery.matches); }
  var coarseQuery = window.matchMedia ? window.matchMedia('(pointer: coarse)') : null;
  // waterStill is whether the water holds still for this viewer: reduced
  // motion, or a touch screen, where a looping canvas is a battery cost.
  function waterStill() { return reduced() || !!(coarseQuery && coarseQuery.matches); }

  function svgEl(name, attrs) {
    var el = document.createElementNS(NS, name);
    Object.keys(attrs || {}).forEach(function (k) { el.setAttribute(k, attrs[k]); });
    return el;
  }

  function attach(ctx) {
    if (!ctx || ctx.hexes || !ctx.map) return ctx && ctx.hexes;
    var map = ctx.map;
    var mapW = ctx.imageW, mapH = ctx.imageH;
    var base = '/campaigns/' + ctx.campaignID + '/maps/' + ctx.mapID + '/hexes';
    var uid = 'mph' + (++uidCounter);

    var layerOn = false;      // grid type is hex and the field is small enough to draw
    var active = false;       // the Hexes tool is the current tool
    var mode = 'look';
    var sizing = false;       // the Size slider is moving; the panel holds still
    var sizeSaving = false, sizeAgain = false, sizeTimer = null;
    var paintTerrain = 'forest';
    var geo = null;
    var layout = null;        // { geo, xf }: where the field sits on the map
    var anchorId = null;      // the picture the server says the layer covers, or null for the whole map
    var hidden = false;       // the server withholds this layer from the viewer
    var loading = false;
    var loadTried = false;
    var placedSig = '';
    var placePending = false;
    var pendingOpen = null;   // 'look' | 'paint': open the tool once the field is up
    var reloadedFor = null;
    var picUnsub = null;
    var root = null;
    var cells = {};           // "col,row" -> { col, row, terrain, piece, road, river, trail, name, notes }
    var fx = {};              // "col,row" -> { prev, next, t }: hexes cross-fading now
    var version = 0;
    var loaded = false;
    var selected = null;      // "col,row" of the hex whose card is open
    var queue = {};           // changes waiting to be saved, by hex
    var flushTimer = null;
    var fxTimer = null;
    var renderPending = false;
    var saving = Promise.resolve();
    var overlay = null;
    var gFills, gLines, gTop, gHover, hoverPath, hoverGhost, defs;
    var gChunks, gLineArt, gFx;   // inside gFills: the Simple terrain, the lines over it, the hexes cross-fading
    var fillMode = null, fillDefs = null, fillLines = null;   // the art style and geometry, defs and lines those groups were last built from
    var fillChunks = {};      // block key -> { el, sig }: the Simple terrain of one block of the field
    var fxNodes = {};         // "col,row" -> { el, sig, wait }: a cross-fading hex's node
    var topShown = null;      // what the top group (names, trip, selection) was last built from
    var dragDisabled = false;
    var stroke = null;        // { last: {col,row} } while the pointer is down in Paint mode
    var canWrite = !!ctx.canPaintHexes;
    var canFog = !!ctx.canFog;                 // DM: reveal and hide hexes (HexService.RevealFog)
    var canParty = !!ctx.canMoveParty;         // offered Party mode; the server decides
    var seesAll = !!ctx.canDmOnly;             // the server sends this viewer every hex
    var fogLayerOn = false;   // the layer's saved fog_enabled
    var lastFog = false;
    var party = null;         // { col, row } or null
    var partyVer = 0;         // version of the last move animated, so one move plays once
    var partyAnim = null;     // { pts, t0 } while the token walks
    var partyRaf = 0;
    var partyBusy = false;
    var revealAt = {};        // "col,row" -> performance.now() time a hex leaves the fog
    var revealTimers = [];
    var fogQ = null;          // { value, cells } reveals or hides waiting to be saved
    var loadedVersion = 0;    // version of the state last read
    var own = {};             // versions of this client's own writes
    var pendingSaves = 0;
    var remoteWaiting = [];   // versions of live events held back while edits were unsaved
    var hatchDirty = true;
    var dest = null;          // { col, row }: where this viewer plans to take the party; never sent to the server
    var tripT = 0;            // Date.now() when the destination was set, for the ease-in
    var milesPerHex = DEFAULT_MILES_PER_HEX;   // the layer's saved travel figures
    var milesPerDay = DEFAULT_MILES_PER_DAY;
    var travelQ = null;       // { miles_per_hex?, miles_per_day? } waiting to be saved
    var gHatch, gParty, partyTok, fieldD = '';
    var art = DEFAULT_ART;    // the map's saved terrain art, from the read
    var land = landOf();      // the map's land layout, from the read
    var lastArtMode = null;
    var paintPiece = null;    // the piece the brush paints, or null for Mix
    var ptab = 'land';        // the open Paint drawer: land, lines or stamps
    var tool = 'brush';       // brush, fill, erase or pick
    var bsize = 0;            // the brush reaches this many hexes from the pointer
    var rough = false;        // a wide brush leaves a broken edge
    var paintLine = 'river';  // the line the Lines drawer draws: road, trail or river
    var stampSel = 0, stampRot = 0;
    var undoLog = [], redoLog = [];   // page-lived: a reload from the server clears them
    var step = null;          // the hexes the open stroke has changed, as they were before it
    var strokeSalt = 0;
    var pfold = null;         // [terrain, folder index] while a piece folder is open
    var artQ = null;          // an art or land layout change waiting to be saved
    var destroyed = false;
    var shadow = null, smokeSet = false;
    var startedWithCopy = null, initialImage = null, copyVer = null;
    var svgTop = null, rootTop = null, overlayTop = null;   // the party, names and hover, above the sandstorm
    var storm = stormOf(null);  // the sandstorm as the server worked it out for this viewer
    var stormPlayers = null;    // the storm a plain player sees, sent to DM-level viewers only
    var stormLinks = null;      // { test_id, region_id }: what it follows, sent to DM-level viewers only
    var stormChoices = null;    // the DM's picker lists, read when the Sandstorm mode first opens
    var stormChoicesBusy = false, stormSaving = false;
    var stormCv = null, stormCx = null, stormMk = null, stormMx = null, stormRc = null, stormRx = null;
    var stormView = null;       // { tl, w, h }: where the storm canvas sits, in layer pixels
    var stormRing = null;       // the ring as drawn, easing toward storm.ring
    var stormEnergy = 0, stormRaf = 0, stormLast = 0, stormInput = 0;
    var stormStreaks = null, stormSig = '', stormMaskDirty = true, stormPollT = 0, stormPolledAt = 0, stormChip = null;

    var pane = map.getPane('mpHexes') || map.createPane('mpHexes');
    pane.style.zIndex = 390;
    pane.style.pointerEvents = 'none';

    var wrap = document.getElementById('map-wrap');
    var panel = document.getElementById('mp-hexpanel');
    var container = map.getContainer();

    function display() { return ctx.getDisplay ? ctx.getDisplay() : {}; }

    // fogOn is whether fog hides land right now: the owner's unsaved choice in
    // the settings sheet while it is open (a live preview), else the layer's.
    function fogOn() {
      var D = display();
      return Object.prototype.hasOwnProperty.call(D, 'hex_fog') ? !!D.hex_fog : fogLayerOn;
    }

    // mayChange is whether Paint may touch a hex: see hexChangeable.
    function mayChange(col, row) { return hexChangeable(fogOn(), seesAll, cells[key(col, row)]); }

    // ---- The trip plan ----

    function tripKey() { return tripStorageKey(ctx.userID, ctx.mapID); }

    function loadDest() {
      try { dest = parseTrip(window.localStorage.getItem(tripKey())); } catch (e) { dest = null; }
    }

    function saveDest() {
      try {
        if (dest) window.localStorage.setItem(tripKey(), JSON.stringify({ col: dest.col, row: dest.row }));
        else window.localStorage.removeItem(tripKey());
      } catch (e) { /* private mode: the plan just lasts until the page closes */ }
    }

    // travel is the figures the trip uses: the owner's unsaved choice in the
    // settings sheet while it is open, else what the layer holds.
    function travel() {
      var D = display();
      return {
        perHex: Object.prototype.hasOwnProperty.call(D, 'hex_miles') ? D.hex_miles : milesPerHex,
        perDay: Object.prototype.hasOwnProperty.call(D, 'hex_speed') ? D.hex_speed : milesPerDay
      };
    }

    // tripFrom is where the party stands as far as this viewer may know: never
    // a hex the fog keeps from them.
    function tripFrom() { return partyShown() ? party : null; }

    // tripLine is the planned hex line, or nothing when there is no plan or the
    // destination no longer lies in the field.
    function tripLine() {
      if (!geo || !dest || dest.col >= geo.cols || dest.row >= geo.rows) return [];
      return tripPath(tripFrom(), dest);
    }

    function setDest(h) {
      var same = party && h.col === party.col && h.row === party.row;
      var next = same ? null : { col: h.col, row: h.row };
      if ((next && dest && next.col === dest.col && next.row === dest.row) || (!next && !dest)) return;
      dest = next;
      tripT = Date.now();
      saveDest();
      renderSoon();
      renderPanel();
    }

    // clearArrived drops a plan the party has reached.
    function clearArrived() {
      if (dest && party && dest.col === party.col && dest.row === party.row) { dest = null; saveDest(); }
    }

    // renderTrip draws the planned hexes and the dashed line through their
    // centres into the top group, easing in when the destination is new.
    // tripKey names the trip line renderTrip would draw now, so the top group
    // is rebuilt when it changes. render() shadows mode with the art style,
    // so this reads the tool mode here.
    function tripKey() {
      if (!active || mode !== 'trip') return '';
      var line = tripLine();
      return line.length < 2 ? '' : line.map(function (h) { return h.col + ',' + h.row; }).join(';');
    }

    function renderTrip() {
      if (!active || mode !== 'trip') return;
      var line = tripLine();
      if (line.length < 2) return;
      var ease = !reduced() && Date.now() - tripT < TRIP_EASE_MS;
      var pts = [];
      line.forEach(function (h, i) {
        var c = center(geo, h.col, h.row);
        pts.push(c[0].toFixed(1) + ',' + c[1].toFixed(1));
        var p = svgEl('path', {
          d: hexD(c[0], c[1], geo.r), fill: '#f59e0b', 'fill-opacity': '.12', stroke: '#f59e0b',
          'stroke-width': '2.5', 'vector-effect': 'non-scaling-stroke'
        });
        if (ease) { p.setAttribute('class', 'mp-hx-fade'); p.style.animationDelay = (i * TRIP_STAGGER_MS) + 'ms'; }
        gTop.appendChild(p);
      });
      var pl = svgEl('polyline', {
        points: pts.join(' '), fill: 'none', stroke: '#b45309', 'stroke-width': '2.5', 'stroke-dasharray': '6 4',
        'stroke-linecap': 'round', 'vector-effect': 'non-scaling-stroke'
      });
      if (ease) pl.setAttribute('class', 'mp-hx-fade');
      gTop.appendChild(pl);
    }

    // ---- Overlay ----

    function removeOverlay() {
      if (overlay) { map.removeLayer(overlay); overlay = null; }
      if (overlayTop) { map.removeLayer(overlayTop); overlayTop = null; }
      root = rootTop = svgTop = null;
      stormDrop();
      placedSig = '';
      dropArtCanvas();
    }

    function applyTransform() {
      if (root && layout) root.setAttribute('transform', xfAttr(layout.xf));
      if (rootTop && layout) rootTop.setAttribute('transform', xfAttr(layout.xf));
      stormMaskDirty = true;
      scheduleArt(true);
    }

    function buildOverlay() {
      removeOverlay();
      var D = display();
      var svg = svgEl('svg', { xmlns: NS, viewBox: '0 0 ' + mapW + ' ' + mapH, preserveAspectRatio: 'none' });
      defs = svgEl('defs');
      gFills = svgEl('g');
      gChunks = svgEl('g');
      gLineArt = svgEl('g');
      gFx = svgEl('g');
      gFills.appendChild(gChunks);
      gFills.appendChild(gLineArt);
      gFills.appendChild(gFx);
      fillMode = fillDefs = fillLines = null;
      fillChunks = {};
      fxNodes = {};
      topShown = null;
      gLines = svgEl('g');
      gTop = svgEl('g');
      gHover = svgEl('g');
      gHatch = svgEl('g');
      gParty = svgEl('g');
      gParty.style.pointerEvents = 'none';
      gHatch.style.pointerEvents = 'none';
      hoverPath = svgEl('path', {
        fill: '#ffffff', 'fill-opacity': '.14', stroke: '#ffffff', 'stroke-width': '2',
        'stroke-linejoin': 'round', 'vector-effect': 'non-scaling-stroke'
      });
      hoverPath.style.display = 'none';
      hoverGhost = svgEl('g');
      hoverGhost.style.pointerEvents = 'none';
      gHover.appendChild(hoverGhost);
      gHover.appendChild(hoverPath);
      // Everything is drawn in the field's own units inside one group; its
      // transform is all that moves when a pinned picture does.
      root = svgEl('g');
      root.appendChild(gFills);
      root.appendChild(gHatch);
      root.appendChild(gLines);
      // Names, the trip, the party and the hover live in a second SVG laid
      // over the first, so the sandstorm's canvas can sit between the land and
      // them in the same pane: sand over terrain and the DM's hatch, never
      // over the party token or a hex's name.
      svgTop = svgEl('svg', { xmlns: NS, viewBox: '0 0 ' + mapW + ' ' + mapH, preserveAspectRatio: 'none' });
      rootTop = svgEl('g');
      rootTop.appendChild(gTop);
      rootTop.appendChild(gParty);
      rootTop.appendChild(gHover);
      svgTop.appendChild(rootTop);
      svg.appendChild(defs);
      svg.appendChild(root);
      applyTransform();
      // The hex lines: one path for the whole field, a constant 1px wide at
      // every zoom, like the plain grid it replaces.
      fieldD = linesPath(geo);
      hatchDirty = true;
      partyTok = null;
      gLines.appendChild(svgEl('path', {
        d: fieldD, fill: 'none', stroke: '#241c10',
        'stroke-opacity': String((D.grid_strength || 30) / 100),
        'stroke-width': '1', 'vector-effect': 'non-scaling-stroke'
      }));
      overlay = L.svgOverlay(svg, [[0, 0], [mapH, mapW]], { pane: 'mpHexes', interactive: false, className: 'mp-hexes' }).addTo(map);
      overlayTop = L.svgOverlay(svgTop, [[0, 0], [mapH, mapW]], { pane: 'mpHexes', interactive: false, className: 'mp-hexes' }).addTo(map);
      stormOrder();
      scheduleArt(true);
    }

    // iconPattern repeats a terrain's icon at every hex centre. The tile is one
    // hex wide and two rows tall: even-row centres sit mid-tile and odd-row
    // centres on its corners, so the corner icons are drawn at all four.
    function iconPattern(t) {
      var g = geo, w = g.w, h = 3 * g.r, s = g.r * ICON_SCALE;
      function at(x, y) { return '<g transform="translate(' + x.toFixed(1) + ' ' + y.toFixed(1) + ') scale(' + s.toFixed(4) + ')">' + SIMPLE[t] + '</g>'; }
      return '<pattern id="' + uid + t + '" patternUnits="userSpaceOnUse" x="' + (g.ox - w / 2).toFixed(1) + '" y="' + (g.oy - 1.5 * g.r).toFixed(1) +
        '" width="' + w.toFixed(2) + '" height="' + h.toFixed(2) + '">' +
        at(w / 2, 1.5 * g.r) + at(0, 0) + at(w, 0) + at(0, h) + at(w, h) + '</pattern>';
    }

    // artFor is the Simple art of one hex of a terrain, used for the hexes
    // that are cross-fading, for the palette swatches and as the stand-in while
    // a Detailed or Realistic tile is still being painted.
    var artFor = Look.simpleArt;

    // fxArt is one hex's art in the current style for the cross-fade, which
    // runs in the SVG so it eases with the same CSS as the Simple art.
    function fxArt(t, piece, k, cx, cy, r, mode) {
      if (!t || t === 'road') return '';
      if (mode === 'simple' || !HA) return artFor(t, cx, cy, r);
      if (mode === 'detailed') return HA.detailedArt(t, cx, cy, r, HA.detailedSeed(t, HA.detailedVariant(k)), uid);
      var p = k.split(',');
      var tile = realTile(t, pieceFor(HA, { col: +p[0], row: +p[1], terrain: t, piece: piece }, land), lowerRaised(cells, +p[0], +p[1]), artBucket('real'), true);
      startJobs();
      if (!tile) return '<path d="' + hexD(cx, cy, r) + '" fill="' + COLOR[t] + '" fill-opacity=".4"/>';
      return '<image href="' + tileURL(tile) + '" x="' + (cx + tile.x * r).toFixed(1) + '" y="' + (cy + tile.y * r).toFixed(1) +
        '" width="' + (tile.w * r).toFixed(1) + '" height="' + (tile.h * r).toFixed(1) + '" preserveAspectRatio="none"/>';
    }

    // ---- Detailed and Realistic art ----
    //
    // Both are drawn on one canvas at the bottom of the hexes pane, under the
    // SVG overlay, so the DM's hatch, the names, the trip, the party and the
    // hover outline stay on top, and the players' smoke (its own pane) covers
    // it. Only hexes whose art can reach the view are drawn, and only when the
    // view settles (pan or zoom end) or hexes change, when just the rectangle
    // around the change is redrawn. Each tile is painted once per terrain,
    // piece (or Detailed seed), lower edges and zoom bucket and then stamped on
    // every hex that matches, so a large field costs one image copy per hex.
    // Painting a tile, and stamping tiles onto the canvas, happen in short
    // slices between frames, cut by the clock rather than by a count, so one
    // costly tile or a field of thousands of hexes never holds the page; until a
    // tile is ready the hex shows its Simple colour or the same tile at another
    // size.

    var HA = window.ChronicleHexArt || null;
    var artCv = null, artCx = null, artView = null, artSig = '';
    var artFull = true, artDirty = {}, artRaf = 0, artKick = 0;
    var artPass = null, artPassTimer = 0, artAgain = false, artBack = null;   // the whole-canvas redraw under way, and its spare canvas
    // The water info (see map_hex_art.js) is drawn beside the art, tile for tile, on canvases that swap when the art's do.
    var infoCv = null, infoBack = null, waterWet = false;   // waterWet: some tile on the visible art has water or magic
    var waterOv = null, waterOff = false, waterShown = false, waterAt = null;   // the WebGL overlay and the view it is laid for; waterOff once WebGL is missing or has failed
    var waterRaf = 0, waterLast = 0, waterT = 0, waterSpeed = 0, waterInput = 0, waterLeft = false;
    var waterRes = 1, waterSlow = 0, waterHeavy = false;   // how sharp the water is drawn, slow frames in a row, and whether this device cannot keep up at all
    var arrived = {}, crowded = false, bigOff = null;   // tiles painted for this view, whether the cache cannot hold them all, and the scale big tiles are off for
    var passMs = 0;           // time the last whole-canvas redraw took to draw
    var pool = null, poolTried = false;   // paints Realistic tiles in workers, started by the first one wanted; null: they are painted here, in slices
    var TILE_PX = 16e6, TILE_PX_POOL = 28e6;
    var tiles = HA ? new HA.TileCache(900, TILE_PX) : null;   // painted tiles, bounded by count and pixels
    var models = HA ? new HA.TileCache(12, 12) : null;     // Realistic models, the costly half of a tile
    var jobs = HA ? new HA.JobQueue(doJob) : null, jobTimer = 0, decoding = 0;
    var edges = HA ? new HA.TileCache(600, 6e6) : null;    // the land's soft edges, cut from painted tiles
    var building = {};        // Realistic models part-built, by model key
    var thumbs = {};          // tile key -> job, for panel swatches waiting on a tile
    var ART_PAD = 0.3;        // the canvas reaches this share of the view past each edge, so a short pan still shows art
    // Tile sizes, as a hex radius in device pixels. Realistic tiles are costly
    // to paint, so on the page they stop at 64 and are scaled up past that;
    // workers paint them up to 128 (bigTiles).
    var REAL_MIN = 12, REAL_MAX = 64, REAL_BIG = 128, DET_MIN = 12, DET_MAX = 192;
    var SLICE_MS = 20;        // longest a stretch of tile painting runs before the page gets a turn (each hand-over has a fixed cost, so shorter slices finish later)
    var PASS_MS = 20;         // the same for drawing the painted tiles onto the canvas
    var KICK_MS = 120;        // least wait before finished tiles are shown while more are coming
    var KICK_MAX = 900, kicks = 0;   // the wait grows by KICK_MS each time up to this: the first tiles show at once, the last few hundred do not each cost a redraw
    var KICK_LOAD = 5;        // ...and at least this many times what drawing them all costs, so redraws stay a small share of the time
    var BIG_AREA = 6.5;       // pixels a big tile takes on average, over its size squared: the picture, plus the water info most seas have
    var DET_R = 26;           // the radius Detailed tiles are drawn at before scaling

    function artMode() {
      var D = display();
      var a = Object.prototype.hasOwnProperty.call(D, 'hex_art') ? artOf(D.hex_art) : art;
      return a !== 'simple' && !HA ? 'simple' : a;
    }

    function ensureArtCanvas() {
      if (artCv) return;
      artCv = document.createElement('canvas');
      artCv.className = 'mp-hexart leaflet-zoom-animated';
      artCv.style.position = 'absolute';
      artCv.style.pointerEvents = 'none';
      pane.insertBefore(artCv, pane.firstChild);
      artCx = artCv.getContext('2d');
      artView = null;
    }

    // A pass still painting into the spare would swap it in over a canvas that
    // is gone, so dropping the canvas always drops the pass with it.
    function dropArtCanvas() {
      cancelPass();
      if (artCv && artCv.parentNode) artCv.parentNode.removeChild(artCv);
      artCv = artCx = artView = null;
      artBack = null;
      artSig = '';
      infoCv = infoBack = null;
      waterWet = false;
      waterHide();
    }

    // ---- Moving water on the art ----
    //
    // The visible art has a twin canvas of water info, drawn tile for tile
    // beside it. When a redraw becomes the visible art its info is uploaded
    // once to the overlay (a WebGL canvas laid just above the art canvas), and
    // frames then only change the time. The pattern is laid out in field
    // units, so it stays put under the map when it is dragged or zoomed. With
    // no WebGL the overlay is never made and the tiles' own still water shows.

    var WATER_WAKE_EVENTS = ['pointermove', 'pointerdown', 'keydown', 'wheel', 'touchstart'];

    // infoTarget returns the cleared context the info of a redraw is drawn on:
    // the visible info canvas for a redraw in place, the spare for a redraw
    // that replaces the visible art whole.
    function infoTarget(inPlace, W, H) {
      var c = inPlace ? (infoCv = infoCv || document.createElement('canvas')) : (infoBack = infoBack || document.createElement('canvas'));
      if (c.width !== W || c.height !== H) { c.width = W; c.height = H; }
      var x = c.getContext('2d');
      // Blending would mix two tiles' look codes at their seam.
      x.imageSmoothingEnabled = false;
      x.setTransform(1, 0, 0, 1, 0, 0);
      x.globalCompositeOperation = 'source-over';
      x.clearRect(0, 0, W, H);
      return x;
    }

    // waterSwap runs when a whole redraw has become the visible art: its info
    // becomes the visible info and the water is laid over it.
    function waterSwap(f, wx, ps, swapped) {
      if (swapped && wx) { var oi = infoCv; infoCv = infoBack; infoBack = oi; }
      waterWet = !!(wx && ps.wet);
      if (!waterWet) { waterHide(); return; }
      // While tiles are still coming the art changes several times a second, and
      // each upload of the info is a whole picture sent to the GPU: the tiles'
      // own still water shows until they are all in. After a pan the water
      // already laid is still in its right place, so it stays meanwhile.
      if (pool && !pool.idle()) { if (!waterAt || !samePlace(waterAt, f)) waterHide(); return; }
      if (!waterEnsure()) return;
      waterPlace(f);
      waterUpload();
    }

    // samePlace says whether two views lay the field at the same spot and size.
    function samePlace(a, b) {
      return a.s === b.s && a.dpr === b.dpr && Math.abs(a.tl.x - b.tl.x + (a.ox - b.ox) / a.dpr) < 0.5 && Math.abs(a.tl.y - b.tl.y + (a.oy - b.oy) / a.dpr) < 0.5;
    }

    function waterEnsure() {
      if (waterOv) return true;
      if (waterOff || destroyed || !HA || !HA.waterOverlay) return false;
      waterOv = HA.waterOverlay();
      if (!waterOv) { waterOff = true; return false; }
      waterOv.setRes(waterRes);
      var c = waterOv.canvas;
      c.className = 'mp-hexwater leaflet-zoom-animated';
      c.style.position = 'absolute';
      c.style.pointerEvents = 'none';
      c.setAttribute('aria-hidden', 'true');
      waterInput = performance.now();
      return true;
    }

    // waterLost drops a lost WebGL context and tries a fresh one a little
    // later, so one lost context (a driver reset, a busy GPU) does not end the
    // water for the session. Meanwhile the tile's still water shows.
    function waterLost() {
      waterOff = true;
      waterDrop();
      setTimeout(function () { if (destroyed) return; waterOff = false; waterUpload(); }, 5000);
    }

    // waterPlace lays the overlay over the art canvas with the art's own box.
    function waterPlace(f) {
      var c = waterOv.canvas;
      c.style.display = '';
      c.style.width = f.cssW + 'px';
      c.style.height = f.cssH + 'px';
      L.DomUtil.setPosition(c, f.tl);
      if (artCv && c.previousSibling !== artCv) pane.insertBefore(c, artCv.nextSibling);
      waterShown = true;
      waterAt = f;
    }

    // waterUpload sends the visible info to the overlay and draws a frame: the
    // only time the picture is uploaded.
    function waterUpload() {
      if (!waterWet || !infoCv || !artView || !waterEnsure()) return;
      waterPlace(artView);
      if (!waterOv.alive()) { waterLost(); return; }
      if (!waterOv.setInfo(infoCv, infoCv.width, infoCv.height)) {
        // Too large for this GPU: the still water shows.
        if (!waterOv.alive()) { waterLost(); } else waterHide();
        return;
      }
      waterOv.setView(artView.ox, artView.oy, artView.s * geo.r / HA.WATER_DESIGN_R);
      waterPaint();
    }

    function waterHide() {
      waterShown = false;
      if (waterRaf) { cancelAnimationFrame(waterRaf); waterRaf = 0; }
      if (waterOv) waterOv.canvas.style.display = 'none';
    }

    function waterDrop() {
      waterHide();
      if (!waterOv) return;
      if (waterOv.canvas.parentNode) waterOv.canvas.parentNode.removeChild(waterOv.canvas);
      waterOv.destroy();
      waterOv = null;
    }

    // waterPaint draws a frame now, and keeps drawing while there is motion.
    function waterPaint() {
      if (!waterOv || !waterShown) return;
      if (!waterOv.draw(waterT)) { if (!waterOv.alive()) { waterLost(); } return; }
      waterKick();
    }

    // waterKick starts the loop if it is not running. A viewer for whom the
    // water holds still gets the one frame and no loop.
    function waterKick() {
      if (waterRaf || !waterOv || !waterShown || destroyed || waterHeavy || waterStill()) return;
      waterLast = performance.now();
      waterSlow = 0;
      waterRaf = requestAnimationFrame(waterFrame);
    }

    // waterView is the part of the water canvas on screen, in its pixels. The
    // canvas reaches well past the view, and moving water nobody can see would
    // more than double what each frame costs.
    function waterView() {
      var v = waterAt, size = map.getSize(), at = map.containerPointToLayerPoint([0, 0]);
      return { x: (at.x - v.tl.x) * v.dpr, y: (at.y - v.tl.y) * v.dpr, w: size.x * v.dpr, h: size.y * v.dpr };
    }

    // waterPace watches how long frames really take. A device that cannot keep
    // up gets the water at half resolution, and if that is still too much the
    // water stands still, rather than dragging the whole page down. False when
    // it has changed the water and this frame is done.
    function waterPace(ms) {
      waterSlow = ms > WATER_SLOW_MS ? waterSlow + 1 : Math.max(0, waterSlow - 1);
      if (waterSlow < WATER_SLOW_FRAMES) return true;
      waterSlow = 0;
      if (waterRes > 0.5) { waterRes = 0.5; waterOv.setRes(waterRes); waterUpload(); return false; }
      waterHeavy = true;
      waterOv.draw(waterT);
      return false;
    }

    function waterFrame(now) {
      waterRaf = 0;
      if (!waterOv || !waterShown || destroyed) return;
      var dt = now - waterLast;
      if (dt < WATER_FRAME_MS - 2) { waterRaf = requestAnimationFrame(waterFrame); return; }
      waterLast = now;
      if (!artPass && !waterPace(dt)) return;
      dt = Math.min(100, dt);
      var idle = waterIdle({ still: waterStill(), hidden: document.hidden, left: waterLeft, now: now, lastInput: waterInput });
      waterSpeed = easeToward(waterSpeed, idle ? 0 : 1, dt, WATER_EASE_MS);
      if (idle && waterSpeed < 0.01) waterSpeed = 0;
      waterT += dt / 1000 * waterSpeed;
      // The last frame before the loop stops covers the whole canvas, so what a
      // later pan brings into view matches.
      waterOv.draw(waterT, waterSpeed > 0 ? waterView() : null);
      // Once still the loop stops; input wakes it.
      if (waterSpeed > 0) waterRaf = requestAnimationFrame(waterFrame);
    }

    function waterWake() {
      waterInput = performance.now();
      waterLeft = false;
      waterKick();
    }
    function waterLeave() { waterLeft = true; }
    function waterVisibility() { if (!document.hidden) waterWake(); }

    WATER_WAKE_EVENTS.forEach(function (n) { container.addEventListener(n, waterWake, { passive: true }); });
    container.addEventListener('pointerleave', waterLeave);
    document.addEventListener('visibilitychange', waterVisibility);
    window.addEventListener('scroll', waterWake, { passive: true, capture: true });

    // artFrame maps the field to the canvas for the current view: device pixels
    // per field unit (s) and where the field's origin lands (ox, oy).
    function artFrame() {
      var size = map.getSize(), dpr = window.devicePixelRatio || 1;
      var padX = Math.round(size.x * ART_PAD), padY = Math.round(size.y * ART_PAD);
      var tl = map.containerPointToLayerPoint([-padX, -padY]);
      var cssW = size.x + 2 * padX, cssH = size.y + 2 * padY;
      // project, not latLngToLayerPoint: that one rounds to whole pixels, which
      // would make one map unit always one pixel at every zoom.
      var z = map.getZoom(), p0 = map.project(L.latLng(mapH, 0), z), p1 = map.project(L.latLng(mapH, mapW), z);
      var a = p0.subtract(map.getPixelOrigin()), k = (p1.x - p0.x) / mapW, xf = layout.xf;
      return {
        tl: tl, cssW: cssW, cssH: cssH, dpr: dpr, s: xf.s * k * dpr,
        ox: (a.x + xf.x * k - tl.x) * dpr, oy: (a.y + xf.y * k - tl.y) * dpr,
        bounds: L.latLngBounds(map.layerPointToLatLng(tl), map.layerPointToLatLng(tl.add([cssW, cssH])))
      };
    }

    // artBucket is the tile size for the current zoom. Tiles are painted a
    // little larger than shown so their edges stay smooth.
    function artBucket(mode, f) {
      f = f || artView;
      var R = geo && f ? geo.r * f.s : 24;
      if (mode !== 'real') return HA.zoomBucket(R * 1.25, DET_MIN, DET_MAX);
      return R > REAL_MAX && bigTiles(R, f) || HA.zoomBucket(R * 1.5, REAL_MIN, REAL_MAX);
    }

    // bigTiles is the size past REAL_MAX for hexes of radius R, or 0 where the
    // view could need more of them than the tile cache holds: tiles that push
    // each other out would be painted again on every redraw.
    function bigTiles(R, f) {
      if (!pool || !f || bigOff === f.s) return 0;
      var b = HA.zoomBucket(R, REAL_MAX, REAL_BIG);
      var hexes = Math.min(Object.keys(cells).length, f.cssW * f.cssH * f.dpr * f.dpr / (2.6 * R * R));
      return hexes * b * b * BIG_AREA <= TILE_PX_POOL ? b : 0;
    }

    function scheduleArt(full) {
      if (full) artFull = true;
      if (artRaf || destroyed) return;
      artRaf = requestAnimationFrame(drawArt);
    }

    // markArt notes a hex whose art changed. The two hexes above it are noted
    // too: a Realistic tile shows its cut side only where the hex below is not
    // raised, so their tiles may change with it.
    function markArt(col, row) {
      artDirty[key(col, row)] = true;
      var odd = row & 1;
      artDirty[key(col + (odd ? 0 : -1), row - 1)] = true;
      artDirty[key(col + (odd ? 1 : 0), row - 1)] = true;
      scheduleArt(false);
    }

    // sizeArtCanvas gives the visible canvas the frame f: its pixel size, its
    // CSS box and its place in the map pane.
    function sizeArtCanvas(f) {
      var W = Math.round(f.cssW * f.dpr), H = Math.round(f.cssH * f.dpr);
      if (artCv.width !== W || artCv.height !== H) { artCv.width = W; artCv.height = H; }
      artCv.style.width = f.cssW + 'px';
      artCv.style.height = f.cssH + 'px';
      L.DomUtil.setPosition(artCv, f.tl);
      artCx.setTransform(1, 0, 0, 1, 0, 0);
      return [W, H];
    }

    // cancelPass drops a whole-canvas redraw that is still being painted.
    function cancelPass() {
      artPassTimer = 0;
      artPass = null;
      artAgain = false;
    }

    function drawArt() {
      artRaf = 0;
      var mode = artMode();
      if (destroyed || !overlay || !geo || !layout || !loaded || hidden || mode === 'simple' || !HA) {
        if (artCv) dropArtCanvas();
        cancelPass();
        artDirty = {};
        artFull = true;
        return;
      }
      ensureArtCanvas();
      if (mode === 'real') startPool();   // before the tile size is chosen
      // Edits that land while a whole-canvas redraw is under way wait for it:
      // the redraw may already have passed their rows, so their blocks are
      // painted over it once it is whole. Starting the redraw again instead
      // would never let it finish while a stroke goes on over a large field.
      if (artPass && !artFull && artView) return;
      var dirty = Object.keys(artDirty);
      artDirty = {};
      if (artFull || !artView) {
        artFull = false;
        cancelPass();
        var f = artFrame();
        // A new view or style drops the tiles queued for the old one; what this
        // view needs is queued again as it is drawn.
        var sig = [mode, f.tl.x, f.tl.y, f.cssW, f.cssH, f.s].join('|');
        if (sig !== artSig) { artSig = sig; kicks = 0; arrived = {}; crowded = false; if (bigOff !== f.s) bigOff = null; clearJobs(); requeueThumbs(); }
        // A whole-canvas redraw is painted in slices. Over a canvas that already
        // shows art it goes to a spare canvas that replaces the visible one when
        // it is whole, so the page never shows half a redraw; over an empty
        // canvas it is painted in place and the art appears as it is drawn.
        var direct = !artView, W = Math.round(f.cssW * f.dpr), H = Math.round(f.cssH * f.dpr), cx, wx = null;
        if (direct) {
          sizeArtCanvas(f);
          artCx.clearRect(0, 0, W, H);
          artView = f;
          cx = artCx;
        } else {
          if (!artBack) artBack = document.createElement('canvas');
          if (artBack.width !== W || artBack.height !== H) { artBack.width = W; artBack.height = H; }
          cx = artBack.getContext('2d');
          cx.setTransform(1, 0, 0, 1, 0, 0);
          cx.clearRect(0, 0, W, H);
        }
        if (mode === 'real') wx = infoTarget(direct, W, H); else infoCv = infoBack = null;
        var ps = artPass = startPaint(f, 0, 0, W, H, mode, cx, wx);
        ps.done = function () {
          if (direct) { waterSwap(f, wx, ps, false); return; }
          if (!artCv || !artBack) return;
          // The spare takes the visible canvas's place and the old one becomes
          // the spare, so showing the redraw copies no pixels.
          var old = artCv, now = artBack;
          now.className = old.className;
          now.style.position = 'absolute';
          now.style.pointerEvents = 'none';
          now.style.width = f.cssW + 'px';
          now.style.height = f.cssH + 'px';
          L.DomUtil.setPosition(now, f.tl);
          pane.replaceChild(now, old);
          artCv = now;
          artCx = now.getContext('2d');
          artBack = old;
          artView = f;
          waterSwap(f, wx, ps, true);
        };
        passLater();
        return;
      }
      if (!dirty.length) return;
      var v = artView, R = geo.r * v.s, reach = ART_REACH[mode];
      var x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
      dirty.forEach(function (k) {
        var p = k.split(','), c = center(geo, +p[0], +p[1]);
        var dx = v.ox + c[0] * v.s, dy = v.oy + c[1] * v.s;
        x0 = Math.min(x0, dx - reach.side * R); x1 = Math.max(x1, dx + reach.side * R);
        y0 = Math.min(y0, dy - reach.up * R); y1 = Math.max(y1, dy + reach.down * R);
      });
      x0 = Math.max(0, Math.floor(x0)); y0 = Math.max(0, Math.floor(y0));
      x1 = Math.min(artCv.width, Math.ceil(x1)); y1 = Math.min(artCv.height, Math.ceil(y1));
      if (x1 <= x0 || y1 <= y0) return;
      // The edited block is small, so it is painted at once.
      artCx.save();
      artCx.beginPath();
      artCx.rect(x0, y0, x1 - x0, y1 - y0);
      artCx.clip();
      artCx.clearRect(x0, y0, x1 - x0, y1 - y0);
      var wx2 = null;
      if (mode === 'real' && infoCv && infoCv.width === artCv.width && infoCv.height === artCv.height) {
        wx2 = infoCv.getContext('2d');
        wx2.imageSmoothingEnabled = false;
        wx2.save();
        wx2.beginPath();
        wx2.rect(x0, y0, x1 - x0, y1 - y0);
        wx2.clip();
        wx2.clearRect(x0, y0, x1 - x0, y1 - y0);
      }
      var bp = startPaint(v, x0, y0, x1, y1, mode, artCx, wx2);
      bp.step(Infinity);
      artCx.restore();
      if (wx2) {
        wx2.restore();
        if (bp.wet) waterWet = true;
        waterUpload();
      }
      startJobs();
    }

    // soon runs fn in a later task. A message, unlike repeated setTimeout(0),
    // is not held back by the browser's 4 ms floor, so a chain of short slices
    // keeps its pace while still letting input and drawing in between.
    // The channel is closed on destroy: an open port with a handler is never
    // collected, and it would keep this whole layer and its map alive.
    var soonQ = [], soonCh = null;
    function soon(fn) {
      if (destroyed) return;
      if (!soonCh) {
        soonCh = new MessageChannel();
        soonCh.port1.onmessage = function () { var f = soonQ.shift(); if (f) f(); };
      }
      soonQ.push(fn);
      soonCh.port2.postMessage(0);
    }

    // passLater comes back to the redraw under way; a redraw that was dropped
    // or replaced in the meantime finds its token stale and does nothing.
    var passTok = 0;
    function passLater() {
      var tok = artPassTimer = ++passTok;
      soon(function () { if (artPassTimer === tok) stepPass(); });
    }

    // stepPass paints the whole-canvas redraw for a short slice and, if it is
    // not whole, comes back after the page has had a turn.
    function stepPass() {
      artPassTimer = 0;
      var p = artPass;
      if (!p || destroyed) return;
      var t0 = performance.now(), finished = p.step(t0 + PASS_MS);
      p.busy = (p.busy || 0) + performance.now() - t0;
      if (finished) artPass = null;
      startJobs();
      if (!finished) { passLater(); return; }
      passMs = p.busy;
      p.done();
      // Tiles that finished while this pass ran are drawn by the next one.
      if (artAgain) { artAgain = false; scheduleArt(true); } else if (Object.keys(artDirty).length) scheduleArt(false);
    }

    // startPaint prepares a redraw of every hex whose art reaches the canvas
    // rectangle, row by row from the top, so a peak can rise over the hex
    // behind it. step(until) draws until the clock reaches `until` and says
    // whether the redraw is whole.
    function startPaint(f, x0, y0, x1, y1, mode, cx, wx) {
      var pass = { rg: null, sparse: null, next: 0, row: 0, line: null, at: 0, edge: 0, memo: {}, standIn: null, step: null, done: null, wet: false };
      var R = geo.r * f.s, bucket = artBucket(mode, f);
      var midX = f.cssW * f.dpr / 2, midY = f.cssH * f.dpr / 2;   // tiles nearest the middle of the view are painted first
      // begin finds the block of hexes to draw. A field with few painted hexes
      // is walked through its painted cells (sorted into drawing order); a
      // crowded one is walked row by row, which needs no sort.
      function begin() {
        pass.rg = artRange(geo, (x0 - f.ox) / f.s, (y0 - f.oy) / f.s, (x1 - f.ox) / f.s, (y1 - f.oy) / f.s, ART_REACH[mode]);
        pass.standIn = new Path2D(hexD(0, 0, R));
        if (!pass.rg) { pass.sparse = []; return; }
        var rg = pass.rg, area = (rg.c1 - rg.c0 + 1) * (rg.r1 - rg.r0 + 1), keys = Object.keys(cells);
        pass.row = rg.r0;
        if (keys.length * 8 >= area) return;
        var list = [], c;
        for (var i = 0; i < keys.length; i++) {
          c = cells[keys[i]];
          if (c.col >= rg.c0 && c.col <= rg.c1 && c.row >= rg.r0 && c.row <= rg.r1) list.push(c);
        }
        list.sort(function (a, b) { return a.row - b.row || a.col - b.col; });
        pass.sparse = list;
      }
      // nextRow fills pass.line with the painted hexes of the next row, or
      // says there is none.
      function nextRow() {
        var rg = pass.rg, line = [], list = pass.sparse;
        pass.at = pass.edge = 0;
        if (list) {
          if (pass.next >= list.length) return false;
          var r = list[pass.next].row;
          while (pass.next < list.length && list[pass.next].row === r) line.push(list[pass.next++]);
          pass.line = line;
          return true;
        }
        if (pass.row > rg.r1) return false;
        for (var col = rg.c0; col <= rg.c1; col++) { var c = cells[key(col, pass.row)]; if (c) line.push(c); }
        pass.row++;
        pass.line = line;
        return true;
      }
      // tileFor looks a tile up once per distinct terrain, piece and edges in
      // this redraw, not once per hex.
      function tileFor(c, k, d) {
        if (mode === 'real') {
          var piece = pieceFor(HA, c, land), nb = lowerRaised(cells, c.col, c.row), ln = linesOf(c);
          var mk = c.terrain + '|' + piece + '|' + (nb.bl ? 1 : 0) + (nb.br ? 1 : 0) + linesKey(ln);
          var had = pass.memo[mk];
          if (had === undefined) had = pass.memo[mk] = { key: realKey(c.terrain, piece, nb, bucket, ln), tile: realTile(c.terrain, piece, nb, bucket, true, ln, d) || null };
          else if (pool) pool.near(had.key, d);
          return had.tile;
        }
        var vr = HA.detailedVariant(k), dk = c.terrain + '|' + vr;
        if (pass.memo[dk] === undefined) pass.memo[dk] = detTile(c.terrain, vr, bucket, true) || null;
        return pass.memo[dk];
      }
      // edgeFor is the picture of one soft edge, or null until its ground is
      // painted. It is cut again when a better tile of that ground arrives.
      function edgeFor(t, side, take, gap) {
        var g = HA.landGround(t), src = pass.memo['g|' + g];
        if (src === undefined) src = pass.memo['g|' + g] = realTile(g, 0, {}, bucket, true, null, 0) || null;
        if (!src) return null;
        var k = [g, side, take, gap ? 1 : 0, bucket].join('|'), had = edges.get(k);
        if (had && had.src === src) return had.cv;
        var cv = HA.landEdge(src, side, take, gap, bucket);
        edges.set(k, { src: src, cv: cv }, cv.width * cv.height);
        return cv;
      }
      // soften lets the land creep over the sides a hex shares with the hexes
      // already drawn: the one to its west and the two above. It runs once the
      // hex's own row is drawn, so what stands on the row below still rises
      // over it.
      function soften(c) {
        if (fx[key(c.col, c.row)]) return;
        for (var side = 3; side < 6; side++) {
          var n = sideNeighbor(c.col, c.row, side), nk = key(n.col, n.row), o = cells[nk];
          var over = o && !fx[nk] ? HA.landOver(c.terrain, o.terrain) : 0;
          if (!over) continue;
          var top = over > 0 ? c : o, out = over > 0 ? side : oppositeSide(side), bit = 1 << side;
          var pic = edgeFor(top.terrain, out, (top.col * 7 + top.row * 3) % HA.EDGE_TAKES, !!((c.road | c.trail | c.river) & bit));
          if (!pic) continue;
          var ct = center(geo, c.col, c.row), a = side * Math.PI / 3, S = HA.EDGE_BOX * R;
          var ex = f.ox + ct[0] * f.s + Math.cos(a) * R * Math.sqrt(3) / 2 - S / 2, ey = f.oy + ct[1] * f.s + Math.sin(a) * R * Math.sqrt(3) / 2 - S / 2;
          cx.drawImage(pic, ex, ey, S, S);
          if (wx && pass.wet) {
            // Water under the edge no longer shows, so it must not move.
            wx.globalCompositeOperation = 'destination-out';
            wx.drawImage(pic, ex, ey, S, S);
            wx.globalCompositeOperation = 'source-over';
          }
        }
      }
      var soft = mode === 'real' && land === 'gathered';
      pass.step = function (until) {
        if (!pass.rg && !pass.sparse) begin();
        var drawn = 0;   // a step always draws a hex, so a redraw cannot stall
        while (true) {
          if (!pass.line && !nextRow()) return true;
          var list = pass.line;
          while (pass.at < list.length) {
            // A tile drawn large costs milliseconds, so the clock is read per hex.
            if (drawn++ && performance.now() > until) return false;
            var c = list[pass.at++], k = key(c.col, c.row);
            if (!c.terrain || c.terrain === 'road' || fx[k]) continue;
            var ct = center(geo, c.col, c.row), dx = f.ox + ct[0] * f.s, dy = f.oy + ct[1] * f.s;
            var tile = tileFor(c, k, Math.abs(dx - midX) + Math.abs(dy - midY));
            if (tile) {
              var tx = dx + tile.x * R, ty = dy + tile.y * R, tw = tile.w * R, th = tile.h * R;
              cx.drawImage(tile.canvas, tx, ty, tw, th);
              if (wx) {
                // The water info goes where the picture goes: a tile drawn
                // over earlier water first clears it where the tile has
                // picture, then lays down its own.
                if (pass.wet) {
                  wx.globalCompositeOperation = 'destination-out';
                  wx.drawImage(tile.canvas, tx, ty, tw, th);
                  wx.globalCompositeOperation = 'source-over';
                }
                if (tile.water) { wx.drawImage(tile.water, tx, ty, tw, th); pass.wet = true; }
              }
            } else {
              // Until its tile is painted a hex shows its flat colour.
              cx.save();
              cx.translate(dx, dy);
              cx.globalAlpha = 0.4;
              cx.fillStyle = COLOR[c.terrain];
              cx.fill(pass.standIn);
              cx.restore();
            }
          }
          while (soft && pass.edge < list.length) {
            if (drawn++ && performance.now() > until) return false;
            soften(list[pass.edge++]);
          }
          pass.line = null;
        }
      };
      return pass;
    }

    function realKey(t, v, nb, bucket, ln) { return 'r|' + t + '|' + v + '|' + (nb.bl ? 1 : 0) + (nb.br ? 1 : 0) + '|' + bucket + linesKey(ln); }
    function detKey(t, v, bucket) { return 'd|' + t + '|' + v + '|' + bucket; }

    // nearTile is the same tile at a neighbouring size, shown scaled while the
    // right size is painted, so a zoom step never flashes empty hexes.
    function nearTile(make, bucket, lo, hi) {
      var steps = [Math.SQRT1_2, Math.SQRT2, 0.5, 2, 0.25, 4];
      for (var i = 0; i < steps.length; i++) {
        var b = HA.zoomBucket(bucket * steps[i], lo, hi);
        if (b === bucket) continue;
        var t = tiles.get(make(b));
        if (t) return t;
      }
      return null;
    }

    function realTile(t, v, nb, bucket, want, ln, d) {
      var k = realKey(t, v, nb, bucket, ln), tile = tiles.get(k);
      if (tile) return tile;
      if (want && !(crowded && arrived[k])) enqueue({ kind: 'r', key: k, t: t, v: v, nb: nb, bucket: bucket, ln: ln }, false, d);
      // While a hex's new lines are painted it shows its tile without them,
      // not an empty hex.
      return nearTile(function (b) { return realKey(t, v, nb, b, ln); }, bucket, REAL_MIN, REAL_BIG) ||
        (ln ? realTile(t, v, nb, bucket, false, null) : null);
    }

    function detTile(t, v, bucket, want) {
      var k = detKey(t, v, bucket), tile = tiles.get(k);
      if (tile) return tile;
      if (want) enqueue({ kind: 'd', key: k, t: t, v: v, bucket: bucket });
      return nearTile(function (b) { return detKey(t, v, b); }, bucket, DET_MIN, DET_MAX);
    }

    // A tile from a worker is a bitmap, which has to be drawn to be read.
    function tileURL(tile) {
      if (tile.url) return tile.url;
      var cv = tile.canvas;
      if (!cv.toDataURL) {
        cv = document.createElement('canvas');
        cv.width = tile.canvas.width; cv.height = tile.canvas.height;
        cv.getContext('2d').drawImage(tile.canvas, 0, 0);
      }
      return (tile.url = cv.toDataURL());
    }

    function modelKey(j) { return j.t + '|' + j.v + '|' + j.bucket + linesKey(j.ln); }

    function enqueue(job, first, d) {
      if (job.kind === 'r') startPool();
      if (pool && job.kind === 'r') { job.mk = modelKey(job); pool.add(job, first ? -1 : d || 0); } else jobs.add(job, first);
    }

    function startPool() {
      if (poolTried || destroyed) return;
      poolTried = true;
      pool = HA.TilePool ? HA.TilePool(gotTile, kickNow, poolFailed) : null;
      if (pool) tiles.maxPx = TILE_PX_POOL;   // workers paint bigger tiles, and more of them are wanted at once
    }

    function clearJobs() { jobs.clear(); if (pool) pool.clear(); }

    // A tile that arrives twice in one view was pushed out of the cache by the
    // others the view needs. Asking again would repaint without end, so the
    // view falls back to smaller tiles, and past that keeps what it has.
    function keepTile(k, tile) {
      if (arrived[k]) {
        if (bigOff === null && artView && artBucket('real', artView) > REAL_MAX) { bigOff = artView.s; arrived = {}; clearJobs(); requeueThumbs(); } else crowded = true;
      }
      arrived[k] = true;
      tiles.set(k, tile, tile.canvas.width * tile.canvas.height * (tile.water ? 2 : 1));
      tileReady(k);
    }

    function gotTile(k, tile) { if (!destroyed) keepTile(k, tile); }

    // poolFailed paints here what the workers could not.
    function poolFailed(owed) {
      pool = null;
      owed.forEach(function (j) { jobs.add(j, j.d < 0); });
      scheduleArt(true);
    }

    function startJobs() {
      // The workers start once a redraw has asked for all it needs, so they take
      // the middle of the view first.
      if (pool && !artPass && !destroyed) pool.feed();
      if (jobTimer || !jobs.length || destroyed) return;
      jobTimer = 1;
      soon(runJobs);
    }

    // runJobs paints queued tiles for a slice of time, then yields to the page.
    function runJobs() {
      jobTimer = 0;
      if (destroyed) return;
      jobs.run(SLICE_MS, function () { return performance.now(); });
      if (jobs.length) startJobs();
    }

    // doJob does one queued tile, as much as fits before the clock reads
    // `until`. A Realistic tile is two steps: the model (the costly one, built a
    // few rows at a time and kept between slices) and the cut of it for this
    // tile's edges. It reports true when the tile is done, false when it ran out
    // of time and 'wait' when it must not start yet.
    function doJob(j, until) {
      if (tiles.has(j.key)) return true;
      if (j.kind === 'd') {
        if (decoding >= 6) return 'wait';
        paintDetailed(j);
        return true;
      }
      var mk = modelKey(j), model = models.get(mk);
      if (!model) {
        var mb = building[mk] || (building[mk] = HA.iso3ModelJob(j.t, j.v, j.bucket / HA.TILE_R, j.ln));
        if (!mb.step(until)) return false;
        delete building[mk];
        model = mb.make;
        models.set(mk, model, 1);
        // Cutting the tile is the second step; leave it for the next slice if
        // this one is spent.
        if (performance.now() >= until) return false;
      }
      keepTile(j.key, model(j.nb));
      return true;
    }

    // paintDetailed rasterises a Detailed tile through the browser's own SVG
    // renderer, so it is the same vector art, drawn once per size.
    function paintDetailed(j) {
      decoding++;
      var P = j.bucket, w = Math.ceil(2 * P), h = Math.ceil(2.35 * P), r = DET_R;
      var svg = '<svg xmlns="' + NS + '" width="' + w + '" height="' + h + '" viewBox="' + (-r) + ' ' + (-1.25 * r) + ' ' + (2 * r) + ' ' + (2.35 * r) + '">' +
        '<defs>' + HA.detailedDefs('t') + '</defs>' + HA.detailedArt(j.t, 0, 0, r, HA.detailedSeed(j.t, j.v), 't') + '</svg>';
      var img = new Image();
      img.onload = function () {
        decoding--;
        if (destroyed) return;
        var cv = document.createElement('canvas');
        cv.width = w; cv.height = h;
        cv.getContext('2d').drawImage(img, 0, 0, w, h);
        tiles.set(j.key, { canvas: cv, x: -1, y: -1.25, w: 2, h: 2.35 }, w * h);
        tileReady(j.key);
        startJobs();
      };
      img.onerror = function () { decoding--; startJobs(); };
      img.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg);
    }

    // tileReady shows a finished tile: on the map at the next redraw (several
    // finished tiles share one), and in any panel swatch waiting on it.
    function tileReady(k) {
      if (thumbs[k]) { delete thumbs[k]; fillThumbs(k); }
      if (!artKick) artKick = setTimeout(kickNow, Math.max(Math.min(KICK_MAX, KICK_MS * ++kicks), KICK_LOAD * passMs));
    }

    // kickNow shows the finished tiles, and is also called when the last one is in.
    function kickNow() {
      clearTimeout(artKick);
      artKick = 0;
      if (destroyed) return;
      if (artPass) artAgain = true; else scheduleArt(true);
    }

    // ---- Panel swatches in Realistic ----

    // The palette and the piece picker draw a hex of radius 13 in a box 36
    // pixels wide for 30 units, as the design does.
    var THUMB_R = 13;
    function thumbBucket() { return HA.zoomBucket(THUMB_R * 1.2 * (window.devicePixelRatio || 1) * 1.5, REAL_MIN, REAL_MAX); }

    function thumbAttrs(tile) {
      return 'href="' + tileURL(tile) + '" x="' + (tile.x * THUMB_R).toFixed(1) + '" y="' + (tile.y * THUMB_R).toFixed(1) +
        '" width="' + (tile.w * THUMB_R).toFixed(1) + '" height="' + (tile.h * THUMB_R).toFixed(1) + '"';
    }

    // thumb is a Realistic swatch of piece v; when the tile is not painted yet
    // the swatch waits empty and is filled in when it is.
    function thumb(t, v) {
      var b = thumbBucket(), nb = {}, k = realKey(t, v, nb, b), tile = tiles.get(k);
      if (tile) return '<image ' + thumbAttrs(tile) + ' preserveAspectRatio="none"/>';
      var job = { kind: 'r', key: k, t: t, v: v, nb: nb, bucket: b };
      thumbs[k] = job;
      enqueue(job, true);
      startJobs();
      return '<image data-tk="' + k + '" preserveAspectRatio="none"/>';
    }

    function requeueThumbs() {
      Object.keys(thumbs).forEach(function (k) { enqueue(thumbs[k], true); });
    }

    function fillThumbs(k) {
      if (!panel) return;
      var tile = tiles.get(k);
      if (!tile) return;
      Array.prototype.forEach.call(panel.querySelectorAll('image[data-tk]'), function (im) {
        if (im.getAttribute('data-tk') !== k) return;
        im.setAttribute('href', tileURL(tile));
        im.setAttribute('x', (tile.x * THUMB_R).toFixed(1));
        im.setAttribute('y', (tile.y * THUMB_R).toFixed(1));
        im.setAttribute('width', (tile.w * THUMB_R).toFixed(1));
        im.setAttribute('height', (tile.h * THUMB_R).toFixed(1));
        im.removeAttribute('data-tk');
      });
    }

    // artChanged follows a change of style: tiles queued for the old style are
    // dropped and the map, the panel and the cross-fades start over.
    function artChanged() {
      clearJobs(); building = {}; thumbs = {};
      fx = {};
      scheduleArt(true);
      renderSoon();
      renderPanel();
    }

    function onArtView() { scheduleArt(true); }

    // During Leaflet's zoom animation the canvas is scaled with the map, as an
    // image overlay is, and redrawn sharp once the zoom ends.
    function onZoomAnim(e) {
      if (!artCv || !artView || !map._latLngBoundsToNewLayerBounds) return;
      var scale = map.getZoomScale(e.zoom);
      function follow(cv, view) { L.DomUtil.setTransform(cv, map._latLngBoundsToNewLayerBounds(view.bounds, e.zoom, e.center).min, scale); }
      follow(artCv, artView);
      if (waterShown) follow(waterOv.canvas, waterAt);
    }

    map.on('moveend resize viewreset', onArtView);
    map.on('zoomanim', onZoomAnim);

    // fillDrop empties the fill groups, for a change of art style or geometry.
    function fillDrop() {
      fillDefs = fillLines = null;
      fillChunks = {};
      fxNodes = {};
      gChunks.textContent = '';
      gLineArt.textContent = '';
      gFx.textContent = '';
    }

    // renderChunks draws the Simple terrain block by block: each block holds a
    // tint and an icon path per terrain in it, and only a block whose hexes
    // changed is rebuilt. Hexes never overlap and the icon patterns are laid
    // out in field units, so splitting a terrain across blocks looks the same.
    function renderChunks(chunks) {
      var ck, seen = {};
      for (ck in chunks) {
        var list = chunks[ck], sig = '', i;
        for (i = 0; i < list.length; i++) sig += list[i].col + ',' + list[i].row + list[i].terrain + ';';
        seen[ck] = true;
        var node = fillChunks[ck];
        if (node && node.sig === sig) continue;
        if (!node) { node = fillChunks[ck] = { el: svgEl('g'), sig: '' }; gChunks.appendChild(node.el); }
        node.sig = sig;
        var by = {}, f = '';
        for (i = 0; i < list.length; i++) (by[list[i].terrain] = by[list[i].terrain] || []).push(list[i]);
        TERRAINS.forEach(function (t) {
          if (!by[t[0]]) return;
          var p = cellsPath(geo, by[t[0]]);
          f += '<path d="' + p + '" fill="' + t[2] + '" fill-opacity=".4"/><path d="' + p + '" fill="url(#' + uid + t[0] + ')"/>';
        });
        node.el.innerHTML = f;
      }
      for (ck in fillChunks) {
        if (seen[ck]) continue;
        gChunks.removeChild(fillChunks[ck].el);
        delete fillChunks[ck];
      }
    }

    // renderFx keeps one node per hex in transition, so its fade plays once
    // from when it was painted. A Realistic hex whose tile was not ready shows
    // a stand-in and is drawn again at the next render.
    function renderFx(mode) {
      var k, seen = {};
      for (k in fx) {
        var e = fx[k], cc = cells[k];
        if (!cc) continue;
        seen[k] = true;
        var sig = e.prev + '|' + e.prevPiece + '|' + e.next + '|' + e.nextPiece + '|' + e.t;
        var node = fxNodes[k];
        if (node && node.sig === sig && !node.wait) continue;
        if (!node) { node = fxNodes[k] = { el: svgEl('g'), sig: '', wait: false }; gFx.appendChild(node.el); }
        var ct = center(geo, cc.col, cc.row), out = '', inn = '';
        if (e.prev && e.prev !== 'road') out = fxArt(e.prev, e.prevPiece, k, ct[0], ct[1], geo.r, mode);
        if (e.next && e.next !== 'road') inn = fxArt(e.next, e.nextPiece, k, ct[0], ct[1], geo.r, mode);
        var wait = mode === 'real' && ((out && out.indexOf('<image') < 0) || (inn && inn.indexOf('<image') < 0));
        var m = (out ? '<g class="mp-hx-out">' + out + '</g>' : '') + (inn ? '<g class="mp-hx-in">' + inn + '</g>' : '');
        if (node.sig !== sig || m !== node.markup) { node.el.innerHTML = m; node.markup = m; }
        node.sig = sig;
        node.wait = wait;
      }
      for (k in fxNodes) {
        if (seen[k]) continue;
        gFx.removeChild(fxNodes[k].el);
        delete fxNodes[k];
      }
    }

    function render() {
      renderPending = false;
      if (!overlay) return;
      var mode = artMode();
      var nameCells = [], roads = [], terrains = {}, chunks = {}, lineKey = '', k, c;
      // One walk over the cells sorts them into what each part of the layer
      // needs; the parts below then rebuild only where their input changed,
      // so a stroke on a large field costs the hexes it touches, not the field.
      for (k in cells) {
        c = cells[k];
        if (c.terrain && !fx[k]) {
          if (c.terrain === 'road') { roads.push(c); lineKey += 'R' + k; } else if (mode === 'simple') {
            var ck = Math.floor(c.col / FILL_CHUNK) + ',' + Math.floor(c.row / FILL_CHUNK);
            (chunks[ck] = chunks[ck] || []).push(c);
            terrains[c.terrain] = true;
          }
        }
        if (c.road != null || c.river != null || c.trail != null) lineKey += k + ':' + c.road + ',' + c.river + ',' + c.trail + (mode === 'real' && linesInTile(c, k) ? '*' : '') + ';';
        if (c.name) nameCells.push(c);
      }
      var d = '', kk0 = geo.r / 26;
      var fk = mode + '|' + geo.r + '|' + geo.ox + '|' + geo.oy;
      if (fk !== fillMode) { fillMode = fk; fillDrop(); }
      // Simple art is SVG, one path per terrain in each block of the field;
      // Detailed and Realistic are on the art canvas below (drawArt).
      if (mode === 'simple') {
        TERRAINS.forEach(function (t) { if (terrains[t[0]]) d += iconPattern(t[0]); });
        renderChunks(chunks);
      } else if (mode === 'detailed') {
        d += HA.detailedDefs(uid);
      }
      if (d !== fillDefs) { fillDefs = d; defs.innerHTML = d; }
      // Lines are drawn over the terrain, with the stroke of the chosen art.
      lineKey += '|' + kk0;
      if (lineKey !== fillLines) {
        fillLines = lineKey;
        gLineArt.innerHTML = linesMarkup(mode, kk0) + (roads.length ? roadMarkup(roadPath(geo, roads), mode, kk0) : '');
      }
      renderFx(mode);

      // The top group is rebuilt from DOM nodes, never from strings, because
      // hex names are typed by people, and only when what it shows changed:
      // putting nodes into the page makes the browser restyle all of it, which
      // on a large field costs more than the frame has.
      var topKey = fk + '|' + (selected && active ? selected : '') + '|' + tripKey();
      nameCells.forEach(function (c2) { topKey += '|' + c2.col + ',' + c2.row + ':' + c2.name; });
      if (topKey !== topShown) { topShown = topKey; renderTop(nameCells); }
      if (hatchDirty) renderHatch();
      renderParty();
      stormSync();
    }

    function renderTop(nameCells) {
      while (gTop.firstChild) gTop.removeChild(gTop.firstChild);
      var kk = geo.r / 26;
      nameCells.forEach(function (c2) {
        var ct2 = center(geo, c2.col, c2.row);
        var tx = svgEl('text', {
          x: ct2[0].toFixed(1), y: (ct2[1] + geo.r * 0.8).toFixed(1), 'text-anchor': 'middle',
          'font-family': 'Georgia,serif', 'font-style': 'italic', 'font-weight': '600',
          'font-size': (9 * kk + 2.5).toFixed(1), fill: '#2b2112', stroke: '#f4ead0',
          'stroke-width': '3', 'stroke-linejoin': 'round'
        });
        tx.style.paintOrder = 'stroke';
        tx.textContent = c2.name;
        gTop.appendChild(tx);
      });
      renderTrip();
      if (selected && active) {
        var sp = selected.split(',');
        var sc = center(geo, +sp[0], +sp[1]);
        gTop.appendChild(svgEl('path', {
          d: hexD(sc[0], sc[1], geo.r), fill: '#2563eb', 'fill-opacity': '.08', stroke: '#2563eb',
          'stroke-width': '3', 'stroke-linejoin': 'round', 'vector-effect': 'non-scaling-stroke'
        }));
      }
    }

    // ---- Fog: what is unexplored, and how each kind of viewer sees it ----

    // heldBack is true while a hex a move just revealed has not been reached by
    // the walking party yet, so land comes out of the fog as the token arrives.
    function heldBack(k) { return revealAt[k] !== undefined && performance.now() < revealAt[k]; }

    function exploredSet() {
      var set = {};
      for (var k in cells) if (cells[k].explored && !heldBack(k)) set[k] = true;
      return set;
    }

    // The DM's view of the fog: unexplored hexes faintly hatched. The hatch is
    // one rectangle masked by the field minus the explored hexes, so a drag
    // costs the explored count, not the field.
    function renderHatch() {
      hatchDirty = false;
      if (!gHatch) return;
      while (gHatch.firstChild) gHatch.removeChild(gHatch.firstChild);
      if (!layerOn || !geo || !fogOn() || !seesAll) return;
      var k = geo.r / 26, exp = [];
      var set = exploredSet();
      for (var c in set) exp.push(cells[c]);
      var bb = { x: geo.ox - geo.w / 2, y: geo.oy - geo.r, w: geo.cols * geo.w + geo.w, h: (geo.rows - 1) * 1.5 * geo.r + 2 * geo.r };
      var defsEl = svgEl('defs');
      var pat = svgEl('pattern', { id: uid + 'hatch', patternUnits: 'userSpaceOnUse', width: (7 * k).toFixed(2), height: (7 * k).toFixed(2), patternTransform: 'rotate(45)' });
      pat.appendChild(svgEl('line', { x1: 0, y1: 0, x2: 0, y2: (7 * k).toFixed(2), stroke: '#1d262d', 'stroke-width': (2.2 * k).toFixed(2) }));
      var mask = svgEl('mask', { id: uid + 'hm', maskUnits: 'userSpaceOnUse', x: bb.x.toFixed(1), y: bb.y.toFixed(1), width: bb.w.toFixed(1), height: bb.h.toFixed(1) });
      mask.appendChild(svgEl('path', { d: fieldD, fill: '#fff' }));
      mask.appendChild(svgEl('path', { d: cellsPath(geo, exp), fill: '#000' }));
      defsEl.appendChild(pat);
      defsEl.appendChild(mask);
      gHatch.appendChild(defsEl);
      gHatch.appendChild(svgEl('rect', {
        x: bb.x.toFixed(1), y: bb.y.toFixed(1), width: bb.w.toFixed(1), height: bb.h.toFixed(1),
        fill: 'url(#' + uid + 'hatch)', mask: 'url(#' + uid + 'hm)', opacity: '.42'
      }));
    }

    // paintSmoke fills the unexplored hexes into the shadow module's mask, so
    // they share one smoke with every shadowed area and overlaps never darken.
    function paintSmoke(g2, cw, ch) {
      if (!layout || !geo) return;
      var polys = fogPolygons(geo, layout.xf, unexploredKeys(geo, exploredSet()), cw / mapW, ch / mapH);
      g2.beginPath();
      polys.forEach(function (p) {
        g2.moveTo(p[0], p[1]);
        for (var i = 2; i < p.length; i += 2) g2.lineTo(p[i], p[i + 1]);
        g2.closePath();
      });
      g2.fill();
      // A hairline stroke closes the seams between neighbouring hexes.
      g2.lineWidth = Math.max(1, cw / mapW * 1.5);
      g2.strokeStyle = '#000';
      g2.stroke();
    }

    function smoke() {
      if (!shadow && window.ChronicleMapShadow && window.L) {
        shadow = window.ChronicleMapShadow.attach(map, {
          toLatLng: function (pt) { return L.latLng(mapH - (pt.y / 100) * mapH, (pt.x / 100) * mapW); }
        });
      }
      return shadow;
    }

    // fogView brings everything fog draws in line with the current state: the
    // players' smoke, the DM's hatch, and the picture players are shown.
    function fogView() {
      var on = layerOn && loaded && !hidden && fogOn();
      // The smoke is only needed by viewers the fog hides land from.
      var sh = (on && !seesAll) || smokeSet ? smoke() : null;
      if (sh) {
        if (on && !seesAll) {
          if (!smokeSet) { sh.setHexFog(paintSmoke); smokeSet = true; } else sh.refreshHexFog();
        } else if (smokeSet) { sh.setHexFog(null); smokeSet = false; }
      }
      hatchDirty = true;
      renderSoon();
      syncImage();
    }

    // The picture a viewer below DM level may see while fog hides land is the
    // server's copy with those hexes smudged. It is asked for by version, so a
    // reveal fetches a fresh one.
    function syncImage() {
      if (!ctx.setMapImage || !ctx.getMapImage || !loaded) return;
      if (startedWithCopy === null) {
        initialImage = ctx.getMapImage() || '';
        startedWithCopy = /\/player-image\?/.test(initialImage);
        if (startedWithCopy) copyVer = version;
      }
      var want = wantsPlayerCopy({ dmViewer: seesAll, fogOn: fogLayerOn && !hidden, anchored: !!anchorId, startedWithCopy: startedWithCopy });
      if (want) {
        if (copyVer !== version) { copyVer = version; ctx.setMapImage(playerImageURL(ctx.campaignID, ctx.mapID, version)); }
      } else if (copyVer !== null && !startedWithCopy) {
        copyVer = null;
        ctx.setMapImage(initialImage);
      }
    }

    // ---- The party ----

    function tokenNode(k) {
      var g2 = svgEl('g');
      g2.appendChild(svgEl('circle', { r: (10 * k + 2).toFixed(2), fill: '#b91c1c', stroke: '#fff', 'stroke-width': (2.5 * k).toFixed(2) }));
      g2.appendChild(svgEl('circle', { r: (10 * k - 1.5).toFixed(2), fill: 'none', stroke: '#fca5a5', 'stroke-width': k.toFixed(2), opacity: '.7' }));
      g2.appendChild(svgEl('path', {
        transform: 'scale(' + k.toFixed(3) + ')', d: 'M-3.5 6V-6M-3.5-6h8l-2.2 3 2.2 3h-8',
        fill: '#fff', stroke: '#fff', 'stroke-width': '1.3', 'stroke-linejoin': 'round'
      }));
      return g2;
    }

    function partyShown() {
      if (!party || !layerOn || hidden) return false;
      // Never draw the party on land the viewer has not been shown, whatever
      // the server sent.
      if (fogOn() && !seesAll && !partyAnim) {
        var c = cells[key(party.col, party.row)];
        return !!(c && c.explored);
      }
      return true;
    }

    function placeToken(x, y) {
      if (partyTok) partyTok.setAttribute('transform', 'translate(' + x.toFixed(1) + ' ' + y.toFixed(1) + ')');
    }

    function renderParty() {
      if (!gParty || !geo) return;
      if (!partyShown()) { while (gParty.firstChild) gParty.removeChild(gParty.firstChild); partyTok = null; return; }
      if (!partyTok) {
        partyTok = svgEl('g');
        partyTok.appendChild(tokenNode(geo.r / 26));
        gParty.appendChild(partyTok);
      }
      if (!partyAnim) { var c = center(geo, party.col, party.row); placeToken(c[0], c[1]); }
    }

    function stopWalk() {
      partyAnim = null;
      if (partyRaf) { cancelAnimationFrame(partyRaf); partyRaf = 0; }
    }

    // walk moves the token along the path hex by hex, easing at each. With
    // reduced motion, or no path to walk, it simply appears at the end.
    function walk(path) {
      stopWalk();
      if (!geo || reduced() || path.length < 2) { renderParty(); return; }
      var pts = path.map(function (p) { return center(geo, p.col, p.row); });
      partyAnim = { pts: pts, t0: performance.now() };
      renderParty();
      (function frame() {
        if (!partyAnim) return;
        var w = walkPoint(partyAnim.pts, performance.now() - partyAnim.t0, STEP_MS, geo.r * LIFT);
        placeToken(w.x, w.y);
        if (w.done) { partyAnim = null; partyRaf = 0; renderParty(); stormSync(); return; }
        partyRaf = requestAnimationFrame(frame);
      })();
    }

    // applyParty plays a move once: the land around the path stays in the fog
    // until the token reaches it, then the token walks. The same move can
    // arrive twice (the write's answer and the live event); the version makes
    // the second a no-op.
    function applyParty(path, ver) {
      if (!geo || !path || !path.length) return;
      if (ver) { if (ver <= partyVer) return; partyVer = ver; }
      if (!reduced() && path.length > 1) {
        var t = performance.now();
        revealSchedule(path, STEP_MS, geo).forEach(function (r) {
          var k = key(r.col, r.row);
          if (cells[k] && cells[k].explored) return;
          revealAt[k] = t + r.at;
          revealTimers.push(setTimeout(function () { hatchDirty = true; if (smokeSet && shadow) shadow.refreshHexFog(); renderSoon(); }, r.at + 20));
        });
      }
      var last = path[path.length - 1];
      party = { col: last.col, row: last.row };
      clearArrived();
      walk(path);
      renderSoon();
      renderPanel();
    }

    function moveParty(h) {
      if (partyBusy || !canParty) return;
      if (party && party.col === h.col && party.row === h.row) return;
      partyBusy = true;
      Chronicle.apiFetch(base + '/party', { method: 'PUT', body: { col: h.col, row: h.row } }).then(function (res) {
        if (res.ok) {
          return res.json().then(function (r) {
            if (r && r.version) { own[r.version] = true; version = Math.max(version, r.version); }
            applyParty((r && r.path) || [], r && r.version);
            return load();
          });
        }
        return res.json().catch(function () { return {}; }).then(function (err) {
          Chronicle.notify(err.message || 'Could not move the party', 'error');
          return load();
        });
      }).catch(function () {
        Chronicle.notify('Could not move the party', 'error');
        return load();
      }).then(function () { partyBusy = false; });
    }

    // ---- The sandstorm ----
    //
    // One canvas in the hexes pane, between the land SVG and the SVG with the
    // names and the party, a little larger than the view and re-laid when a pan
    // or zoom ends, like the art canvas. Each frame fills the amber haze, strokes
    // the drifting streaks (one path per brightness) and keeps only what the
    // mask allows. The mask (sand over the field, the ring cut out, fogged land
    // put back, all blurred) and the ring's dashed line are drawn on their own
    // canvases only when the party, the ring, the view or the fog change, so a
    // frame allocates nothing. After STORM_IDLE_MS without input, on a hidden
    // tab or with reduced motion the sand eases to still and the loop stops.

    var STORM_WAKE_EVENTS = ['pointermove', 'pointerdown', 'keydown', 'wheel'];

    function setStorm(raw, playersRaw) {
      var next = stormOf(raw);
      stormPlayers = playersRaw ? stormOf(playersRaw) : null;
      var was = storm;
      storm = next;
      // A new storm starts its ring where it will be; a running one eases.
      if (!next.ring) stormRing = null;
      else if (stormRing == null || !was.on) stormRing = next.ring;
      stormMaskDirty = true;
      stormChipSync();
      stormSync();
      stormSchedule();
      if (active && mode === 'storm') renderPanel();
    }

    // stormWanted is whether sand is drawn now for this viewer.
    function stormWanted() { return storm.on && layerOn && loaded && !hidden && !!overlay && !!geo && !!layout; }

    function stormCanvas(w, h) {
      var cv = document.createElement('canvas');
      cv.width = w; cv.height = h;
      return cv;
    }

    // stormOrder keeps the storm canvas just under the top SVG; rebuilding
    // the overlays puts them back at the end of the pane.
    // Leaflet's stylesheet lifts every svg in the map above every canvas, so
    // the canvas takes the svgs' own level, read from the page rather than
    // copied, and the order in the pane decides.
    function stormOrder() {
      if (!stormCv || !overlayTop) return;
      var top = overlayTop.getElement();
      if (!top || top.parentNode !== pane) return;
      if (stormCv.nextSibling !== top) pane.insertBefore(stormCv, top);
      var lift = window.getComputedStyle(top).zIndex;
      if (stormCv.style.zIndex !== lift) stormCv.style.zIndex = lift;
    }

    function stormDrop() {
      if (stormRaf) { cancelAnimationFrame(stormRaf); stormRaf = 0; }
      if (stormCv && stormCv.parentNode) stormCv.parentNode.removeChild(stormCv);
      stormCv = stormCx = stormMk = stormMx = stormRc = stormRx = stormView = null;
      stormSig = '';
    }

    // stormPlace lays the canvas over the view with a margin, so a short pan
    // still shows sand, and re-draws the mask for the new view.
    function stormPlace() {
      if (!stormCv) return;
      var size = map.getSize(), pad = 0.1;
      var tl = map.containerPointToLayerPoint([-Math.round(size.x * pad), -Math.round(size.y * pad)]).round();
      var w = Math.max(1, Math.round(size.x * (1 + 2 * pad))), h = Math.max(1, Math.round(size.y * (1 + 2 * pad)));
      if (stormCv.width !== w || stormCv.height !== h) {
        stormCv.width = stormMk.width = stormRc.width = w;
        stormCv.height = stormMk.height = stormRc.height = h;
      }
      stormCv.style.width = w + 'px';
      stormCv.style.height = h + 'px';
      L.DomUtil.setTransform(stormCv, tl, 1);
      stormView = { tl: tl, w: w, h: h, bounds: L.latLngBounds(map.layerPointToLatLng(tl), map.layerPointToLatLng(tl.add([w, h]))) };
      stormMaskDirty = true;
      stormKick();
    }

    function stormPlaceSoon() { if (stormCv) stormPlace(); }

    // During Leaflet's zoom the canvas scales with the map, as the art does.
    function stormZoomAnim(e) {
      if (!stormCv || !stormView || !map._latLngBoundsToNewLayerBounds) return;
      L.DomUtil.setTransform(stormCv, map._latLngBoundsToNewLayerBounds(stormView.bounds, e.zoom, e.center).min, map.getZoomScale(e.zoom));
    }

    map.on('moveend resize viewreset', stormPlaceSoon);
    map.on('zoomanim', stormZoomAnim);

    // stormPt is a point in field units as storm-canvas pixels.
    function stormPt(fx, fy) {
      var X = layout.xf.x + fx * layout.xf.s, Y = layout.xf.y + fy * layout.xf.s;
      var lp = map.latLngToLayerPoint(L.latLng(mapH - Y, X));
      return { x: lp.x - stormView.tl.x, y: lp.y - stormView.tl.y };
    }

    // stormScale is storm-canvas pixels per field unit.
    function stormScale() { return stormPt(geo.w, 0).x - stormPt(0, 0).x; }

    // stormParty is the hex the ring is drawn around: only a party token this
    // viewer is shown. While the token walks the ring already waits where it
    // is going, so the mask is not redrawn every frame of the walk.
    function stormParty() { return storm.ring && partyShown() ? party : null; }

    // stormFog is the set of hexes this viewer was shown, or null when the
    // fog hides nothing from them.
    function stormFog() { return fogOn() && !seesAll ? exploredSet() : null; }

    function hexPathOn(c2, list, s) {
      c2.beginPath();
      list.forEach(function (hh) {
        var ct = center(geo, hh.col, hh.row), p = stormPt(ct[0], ct[1]), r = geo.r * s * 1.04;
        for (var i = 0; i < 6; i++) {
          var a = Math.PI / 3 * i - Math.PI / 2;
          if (i) c2.lineTo(p.x + r * Math.cos(a), p.y + r * Math.sin(a)); else c2.moveTo(p.x + r * Math.cos(a), p.y + r * Math.sin(a));
        }
        c2.closePath();
      });
    }

    // stormMask draws where the sand may lie, and the ring's dashed line.
    function stormMask() {
      stormMaskDirty = false;
      var w = stormView.w, h = stormView.h, m = stormMx, s = stormScale() / geo.w;
      m.setTransform(1, 0, 0, 1, 0, 0);
      m.clearRect(0, 0, w, h);
      stormRx.clearRect(0, 0, w, h);
      var blur = Math.max(3, Math.min(28, geo.r * s * 0.25));
      m.filter = 'blur(' + blur.toFixed(1) + 'px)';
      m.fillStyle = '#000';
      // The field's box: sand covers the hex layer, not the map around it.
      var p0 = stormPt(geo.ox - geo.w / 2, geo.oy - geo.r);
      var p1 = stormPt(geo.ox - geo.w / 2 + geo.cols * geo.w + geo.w, geo.oy - geo.r + (geo.rows - 1) * 1.5 * geo.r + 2 * geo.r);
      m.fillRect(p0.x, p0.y, p1.x - p0.x, p1.y - p0.y);
      var pt = stormParty();
      if (pt && stormRing) {
        var ct = center(geo, pt.col, pt.row), c = stormPt(ct[0], ct[1]), rr = stormRing * geo.r * s;
        m.globalCompositeOperation = 'destination-out';
        m.beginPath();
        m.arc(c.x, c.y, rr, 0, Math.PI * 2);
        m.fill();
        m.globalCompositeOperation = 'source-over';
        var fogged = ringFogHexes(pt, stormRing, geo.cols, geo.rows, stormFog());
        if (fogged.length) { hexPathOn(m, fogged, s); m.fill(); }
        var rx = stormRx;
        rx.strokeStyle = STORM_RING_RGBA;
        rx.lineWidth = 2;
        rx.setLineDash([6, 8]);
        rx.beginPath();
        rx.arc(c.x, c.y, rr, 0, Math.PI * 2);
        rx.stroke();
        rx.setLineDash([]);
        if (fogged.length) {
          rx.globalCompositeOperation = 'destination-out';
          hexPathOn(rx, fogged, s);
          rx.fill();
          rx.globalCompositeOperation = 'source-over';
        }
      }
      m.filter = 'none';
    }

    function stormFrame(now) {
      stormRaf = 0;
      if (!stormCv || !stormView || !stormWanted()) return;
      var dt = Math.min(50, Math.max(0, now - stormLast));
      stormLast = now;
      var calm = reduced();
      var idle = stormIdle({ reduced: calm, hidden: document.hidden, now: now, lastInput: stormInput });
      stormEnergy = calm ? 0 : easeToward(stormEnergy, idle ? 0 : 1, dt, STORM_ENERGY_MS);
      var easing = false;
      if (storm.ring && stormRing != null && stormRing !== storm.ring) {
        var next = calm ? storm.ring : easeToward(stormRing, storm.ring, dt, STORM_RING_MS);
        if (Math.abs(next - storm.ring) < 0.005) next = storm.ring;
        stormRing = next;
        stormMaskDirty = true;
        easing = stormRing !== storm.ring;
      }
      if (stormMaskDirty) stormMask();
      var w = stormView.w, h = stormView.h, x = stormCx, a = stormStreaks;
      stepStreaks(a, dt, stormEnergy, w, h, Math.random);
      x.globalCompositeOperation = 'source-over';
      x.clearRect(0, 0, w, h);
      x.fillStyle = STORM_HAZE[storm.source] || STORM_HAZE.montage;
      x.fillRect(0, 0, w, h);
      x.lineCap = 'round';
      x.lineWidth = 1.4;
      for (var b = 0; b < STORM_BUCKETS; b++) {
        x.strokeStyle = STORM_STREAK_RGBA[b];
        x.beginPath();
        for (var o = 0; o < a.length; o += STORM_FIELDS) {
          if (a[o + 4] !== b) continue;
          var sx = a[o] * w, sy = a[o + 1] * h, l = a[o + 2];
          x.moveTo(sx, sy);
          x.lineTo(sx - l, sy - l * 0.12);
        }
        x.stroke();
      }
      x.globalCompositeOperation = 'destination-in';
      x.drawImage(stormMk, 0, 0);
      x.globalCompositeOperation = 'source-over';
      if (stormParty()) x.drawImage(stormRc, 0, 0);
      if (stormEnergy > 0.01 || easing) stormRaf = requestAnimationFrame(stormFrame);
    }

    // stormKick draws a frame soon, and keeps drawing while there is motion.
    function stormKick() {
      if (stormRaf || !stormCv) return;
      stormLast = performance.now();
      stormRaf = requestAnimationFrame(stormFrame);
    }

    function stormWake() {
      stormInput = performance.now();
      if (storm.on) stormKick();
    }

    // stormSync brings the canvas in line with the storm and the layer. It is
    // called on every render, so it compares a signature before it redraws.
    function stormSync() {
      if (!stormWanted()) { if (stormCv) stormDrop(); return; }
      if (!stormCv) {
        stormCv = stormCanvas(1, 1);
        stormCv.className = 'mp-hexstorm leaflet-zoom-animated';
        stormCv.style.position = 'absolute';
        stormCv.style.pointerEvents = 'none';
        stormCv.setAttribute('aria-hidden', 'true');
        pane.appendChild(stormCv);
        stormCx = stormCv.getContext('2d');
        stormMk = stormCanvas(1, 1); stormMx = stormMk.getContext('2d');
        stormRc = stormCanvas(1, 1); stormRx = stormRc.getContext('2d');
        if (!stormStreaks) stormStreaks = seedStreaks(STORM_STREAKS, Math.random);
        stormInput = performance.now();
        stormOrder();
        stormPlace();
      }
      stormOrder();
      var pt = stormParty(), fog = pt ? ringFogHexes(pt, stormRing || 0, geo.cols, geo.rows, stormFog()) : [];
      var sig = storm.source + '|' + (pt ? pt.col + ',' + pt.row : '') + '|' + xfAttr(layout.xf) + '|' + geo.r + '|' +
        fog.map(function (hh) { return hh.col + ',' + hh.row; }).join(';');
      if (sig !== stormSig) { stormSig = sig; stormMaskDirty = true; }
      if (stormMaskDirty) stormKick();
    }

    // The chip says where a weather storm comes from, so the table does not
    // take it for the DM's hand. It is a Leaflet control, above the map panes.
    var StormChip = window.L && L.Control ? L.Control.extend({
      options: { position: 'bottomleft' },
      onAdd: function () {
        var d = L.DomUtil.create('div', 'mp-storm-chip');
        d.setAttribute('role', 'status');
        return d;
      }
    }) : null;

    function stormChipSync() {
      var want = storm.on && storm.source === 'weather' && storm.label && layerOn && !hidden;
      if (!want) { if (stormChip) { map.removeControl(stormChip); stormChip = null; } return; }
      if (!stormChip && StormChip) stormChip = new StormChip().addTo(map);
      if (stormChip) stormChip.getContainer().textContent = storm.label;
    }

    // stormSchedule re-reads the storm while it follows a tally or the
    // calendar, at most every STORM_POLL_MS: neither raises a hex event.
    function stormSchedule() {
      clearTimeout(stormPollT);
      stormPollT = 0;
      if (!stormPollWanted({ live: storm.live, layerOn: layerOn, visible: !document.hidden, hidden: hidden })) return;
      // Never sooner than STORM_POLL_MS after the last read, whatever asked.
      var since = performance.now() - stormPolledAt;
      stormPollT = setTimeout(stormPoll, since < STORM_POLL_MS ? STORM_POLL_MS - since : STORM_POLL_MS);
    }

    function stormPoll() {
      stormPollT = 0;
      stormPolledAt = performance.now();
      if (destroyed) return;
      Chronicle.apiFetch(base + '/storm').then(function (res) { return res.ok ? res.json() : null; }).then(function (data) {
        if (destroyed) return;
        if (data) setStorm(data, data.storm_players); else stormSchedule();
      }).catch(function () { if (!destroyed) stormSchedule(); });
    }

    // A tab coming back reads the storm at once (it may have changed while
    // hidden) and wakes the sand; a hidden tab stops reading.
    function stormVisibility() {
      if (document.hidden) { clearTimeout(stormPollT); stormPollT = 0; stormKick(); return; }
      stormWake();
      // Read at once only if the last read is old enough; otherwise when it is.
      if (performance.now() - stormPolledAt >= STORM_POLL_MS && stormPollWanted({ live: storm.live, layerOn: layerOn, visible: true, hidden: hidden })) {
        clearTimeout(stormPollT);
        stormPoll();
      } else stormSchedule();
    }

    STORM_WAKE_EVENTS.forEach(function (n) { container.addEventListener(n, stormWake, { passive: true }); });
    document.addEventListener('visibilitychange', stormVisibility);

    // ---- The DM's sandstorm settings ----

    function loadStormChoices() {
      if (stormChoices || stormChoicesBusy) return;
      stormChoicesBusy = true;
      Chronicle.apiFetch(base + '/storm/choices').then(function (res) { return res.ok ? res.json() : null; }).then(function (data) {
        stormChoices = data ? { tests: data.tests || [], regions: data.regions || [] } : { tests: [], regions: [], failed: true };
      }).catch(function () {
        stormChoices = { tests: [], regions: [], failed: true };
      }).then(function () {
        stormChoicesBusy = false;
        if (active && mode === 'storm') renderPanel();
      });
    }

    // stormOptions is a select's options: none, every choice, and a stored
    // link that is no longer offered (deleted, or on a page now hidden), so
    // the select never claims a link is unset when one is stored.
    function stormOptions(list, current, none, gone) {
      var found = false;
      var h = '<option value="">' + esc(none) + '</option>' + list.map(function (c) {
        if (c.id === current) found = true;
        return '<option value="' + esc(c.id) + '"' + (c.id === current ? ' selected' : '') + '>' +
          esc(c.name) + (c.note ? ' (' + esc(c.note) + ')' : '') + '</option>';
      }).join('');
      if (current && !found) h += '<option value="' + esc(current) + '" selected>' + esc(gone) + '</option>';
      return h;
    }

    function stormPanel() {
      loadStormChoices();
      var h = '<p>Sand covers the hexes while a montage runs. Each success clears more land around the party; each failure closes it in.</p>';
      if (!stormChoices) return h + '<p class="mp-hx-dim">Loading the tests and places…</p>';
      if (stormChoices.failed) return h + '<p class="mp-hx-dim">The tests and places could not be loaded. Choose Sandstorm again to try once more.</p>';
      var L2 = stormLinks || {};
      var dis = stormSaving ? ' disabled' : '';
      h += '<label class="mp-hx-field" for="mp-hx-stest">Sandstorm follows a montage' +
        '<select class="mp-input" id="mp-hx-stest"' + dis + '>' + stormOptions(stormChoices.tests, L2.test_id || '', 'No montage', 'A test no longer listed') + '</select></label>';
      // No places means the calendar's weather is not in use; offer no link.
      var weatherOn = stormChoices.regions.length > 0;
      if (weatherOn) {
        h += '<label class="mp-hx-field" for="mp-hx-sregion">Otherwise, weather in' +
          '<select class="mp-input" id="mp-hx-sregion"' + dis + '>' + stormOptions(stormChoices.regions, L2.region_id || '', 'Nowhere', 'A place no longer listed') + '</select></label>';
      }
      if (!stormChoices.tests.length) h += '<p class="mp-hx-dim">No tests yet. Add a montage with the Tests block on a page.</p>';
      if (weatherOn) h += '<p class="mp-hx-dim">The weather is used when no montage is running, and only on days the calendar has a sandstorm there.</p>';
      h += '<p>' + esc(stormNow(stormPlayers || storm)) + (storm.on && storm.source === 'montage' && !storm.ring ? ' Place the party to see the ring.' : '') + '</p>';
      return h;
    }

    function bindStorm() {
      [['mp-hx-stest', 'storm_test_id'], ['mp-hx-sregion', 'storm_region_id']].forEach(function (f) {
        var el = document.getElementById(f[0]);
        if (!el) return;
        el.onchange = function () { saveStormLink(f[1], el.value || null); };
      });
    }

    // saveStormLink saves one link (the layer write is partial) and reads the
    // layer again, so the storm on screen is the server's for the new link.
    function saveStormLink(field, value) {
      if (stormSaving) return;
      stormSaving = true;
      var body = {};
      body[field] = value;
      renderPanel();
      Chronicle.apiFetch(base + '/layer', { method: 'PUT', body: body }).then(function (res) {
        if (res.ok) {
          return res.json().then(function (r) {
            if (r && r.version) { own[r.version] = true; version = Math.max(version, r.version); }
            stormLinks = { test_id: r ? r.storm_test_id : null, region_id: r ? r.storm_region_id : null };
          });
        }
        return res.json().catch(function () { return {}; }).then(function (err) {
          Chronicle.notify(err.message || 'Could not save the sandstorm', 'error');
        });
      }).catch(function () {
        Chronicle.notify('Could not save the sandstorm', 'error');
      }).then(function () {
        stormSaving = false;
        return load();
      });
    }

    // Redraws coalesce to one per frame, so a drag over many hexes paints once
    // per frame rather than once per pointer event.
    function renderSoon() {
      if (renderPending) return;
      renderPending = true;
      requestAnimationFrame(render);
    }

    function endFx() {
      fxTimer = null;
      var now = Date.now(), pending = false, k;
      for (k in fx) {
        if (now - fx[k].t >= FX_MS) {
          delete fx[k];
          var p = k.split(',');
          markArt(+p[0], +p[1]);
        } else pending = true;
      }
      renderSoon();
      if (pending) fxTimer = setTimeout(endFx, FX_MS);
    }

    // ---- Cells ----

    function cellAt(col, row) {
      var k = key(col, row);
      return cells[k] || (cells[k] = { col: col, row: row, terrain: null, piece: null, road: null, river: null, trail: null, name: '', notes: null, explored: false });
    }

    function queueChange(col, row, change) {
      var k = key(col, row);
      var next = { col: col, row: row };
      queue[k] = queue[k] ? mergeEntry(queue[k], change) : mergeEntry(next, change);
    }

    // paintHex paints the brush onto one hex: its terrain and, once the art
    // module is here to say which terrains have pieces, the chosen piece (null
    // is Mix), as the design's brush does.
    // brushEntry is what the brush writes for a terrain; holds says a hex
    // already has it, so painting it again changes nothing.
    function brushEntry(terrain) { return paintEntry(terrain, paintPiece, !!(HA && terrain && HA.terrainHasPieces(terrain))); }
    function holds(c, e) { return c.terrain === e.terrain && (!HA || (c.piece == null ? null : c.piece) === e.piece); }

    function paintHex(col, row) {
      var e = brushEntry(paintTerrain);
      var c = cellAt(col, row);
      var before = c.piece === undefined ? null : c.piece;
      if (holds(c, e)) return;
      logBefore(c);
      var prev = c.terrain;
      c.terrain = e.terrain;
      if (HA) c.piece = e.piece;
      // Roads are a line, not a fill, so only a change in the filled art fades.
      // A new piece fades too where pieces show (Realistic).
      var a = prev === 'road' ? null : prev, b = e.terrain === 'road' ? null : e.terrain;
      var pieceShows = artMode() === 'real' && a && a === b && before !== c.piece;
      if (!reduced() && (a !== b || pieceShows)) {
        fx[key(col, row)] = { prev: prev, next: e.terrain, prevPiece: before, nextPiece: c.piece, t: Date.now() };
        if (!fxTimer) fxTimer = setTimeout(endFx, FX_MS + 60);
      }
      markArt(col, row);
      queueChange(col, row, HA ? { terrain: e.terrain, piece: e.piece } : { terrain: e.terrain });
    }

    function scheduleFlush(ms) {
      clearTimeout(flushTimer);
      flushTimer = setTimeout(flush, ms);
    }

    // flush saves everything queued, one PATCH per 500 hexes. Saves run one
    // after another so a later stroke can never land before an earlier one.
    function flush() {
      clearTimeout(flushTimer);
      flushTimer = null;
      var entries = Object.keys(queue).map(function (k) { return queue[k]; });
      queue = {};
      batches(entries).forEach(function (body) {
        pendingSaves++;
        saving = saving.then(function () { return send(body); }).then(settled);
      });
      // Travel figures name only the field that was typed in, so saving one
      // can never reset the other.
      if (travelQ) {
        var tq = travelQ;
        travelQ = null;
        pendingSaves++;
        saving = saving.then(function () { return sendTravel(tq); }).then(settled);
      }
      if (artQ) {
        var aq = artQ;
        artQ = null;
        pendingSaves++;
        saving = saving.then(function () { return sendArt(aq); }).then(settled);
      }
      // Reveals and hides go the same way, one request per 500 hexes.
      if (fogQ) {
        var q = fogQ;
        fogQ = null;
        fogBatches(Object.keys(q.cells).map(function (k) { return q.cells[k]; }), q.value).forEach(function (body) {
          pendingSaves++;
          saving = saving.then(function () { return sendFog(body); }).then(settled);
        });
      }
      // A flush that sent nothing has no save to follow, so what waited is read now.
      readWaiting();
      return saving;
    }

    // readWaiting reads the layer if an event that waited for unsaved edits
    // still tells something new, once nothing is unsaved or in flight, so it
    // cannot overwrite what is on screen.
    function readWaiting() {
      if (pendingSaves !== 0 || !remoteWaiting.length || stroke || flushTimer || fogQ || travelQ || artQ || Object.keys(queue).length) return;
      var news = anyNews(loadedVersion, remoteWaiting, own);
      remoteWaiting = [];
      if (news) load();
    }

    // settled runs after each save.
    function settled() {
      pendingSaves = Math.max(0, pendingSaves - 1);
      readWaiting();
    }

    function sendFog(body) {
      var keep = new TextEncoder().encode(JSON.stringify(body)).length < KEEPALIVE_MAX_BYTES;
      return Chronicle.apiFetch(base + '/fog', { method: 'POST', body: body, keepalive: keep }).then(function (res) {
        if (res.ok) {
          return res.json().then(function (r) { if (r && r.version) { own[r.version] = true; version = Math.max(version, r.version); } });
        }
        return res.json().catch(function () { return {}; }).then(function (err) {
          Chronicle.notify(err.message || 'Could not save the fog', 'error');
          return load();
        });
      }).catch(function () {
        Chronicle.notify('Could not save the fog', 'error');
        return load();
      });
    }

    // queueFog notes one hex to reveal (value true) or hide (false). A change of
    // direction sends what is waiting first, so order is kept.
    function queueFog(col, row, value) {
      if (fogQ && fogQ.value !== value) flush();
      if (!fogQ) fogQ = { value: value, cells: {} };
      fogQ.cells[key(col, row)] = { col: col, row: row };
    }

    // setExplored flips one hex's fog locally and queues the save.
    function setExplored(col, row, value) {
      var c = cellAt(col, row);
      if (c.explored === value) return false;
      c.explored = value;
      queueFog(col, row, value);
      hatchDirty = true;
      if (smokeSet && shadow) shadow.refreshHexFog();
      return true;
    }

    function send(body) {
      // keepalive lets a save that is in flight when the page closes still
      // finish; browsers cap such a body, so a larger one goes the plain way.
      var keep = new TextEncoder().encode(JSON.stringify(body)).length < KEEPALIVE_MAX_BYTES;
      return Chronicle.apiFetch(base + '/cells', { method: 'PATCH', body: body, keepalive: keep }).then(function (res) {
        if (res.ok) {
          return res.json().then(function (r) { if (r && r.version) { own[r.version] = true; version = Math.max(version, r.version); } });
        }
        return res.json().catch(function () { return {}; }).then(function (err) {
          Chronicle.notify(err.message || 'Could not save those hexes', 'error');
          // What is on screen no longer matches the server; show the server's.
          return load();
        });
      }).catch(function () {
        Chronicle.notify('Could not save those hexes', 'error');
        return load();
      });
    }

    function load() {
      return Chronicle.apiFetch(base).then(function (res) { return res.ok ? res.json() : null; }).then(function (data) {
        if (!data) return;
        cells = {};
        (data.cells || []).forEach(function (c) {
          cells[key(c.col, c.row)] = {
            col: c.col, row: c.row, terrain: c.terrain || null, name: c.name || '', notes: c.notes || null,
            piece: typeof c.piece === 'number' ? c.piece : null, explored: !!c.explored,
            road: lineValue(c.road), river: lineValue(c.river), trail: lineValue(c.trail)
          };
        });
        // Undo snapshots hold hexes as they were last read, so a fresh read drops them.
        undoLog = []; redoLog = [];
        if (step) step = {};
        version = data.version || 0;
        loadedVersion = version;
        var L2 = data.layer || {};
        fogLayerOn = !!L2.fog_enabled;
        party = (L2.party_col != null && L2.party_row != null) ? { col: L2.party_col, row: L2.party_row } : null;
        clearArrived();
        milesPerHex = clampTravel(L2.miles_per_hex, DEFAULT_MILES_PER_HEX);
        milesPerDay = clampTravel(L2.miles_per_day, DEFAULT_MILES_PER_DAY);
        if (ctx.onHexTravel) ctx.onHexTravel(milesPerHex, milesPerDay);
        if (ctx.onHexFog) ctx.onHexFog(fogLayerOn);
        hatchDirty = true;
        anchorId = (data.layer && data.layer.anchor_drawing_id) || null;
        hidden = !!data.hidden;
        stormLinks = data.storm_links || null;
        setStorm(data.storm, data.storm_players);
        if (ctx.onHexAnchor) ctx.onHexAnchor(anchorId);
        loaded = true;
        fx = {};
        // A hidden layer says nothing about its art; keep what the page has.
        if (data.art && artOf(data.art) !== art) art = artOf(data.art);
        if (ctx.onHexArt) ctx.onHexArt(art);
        var am = artMode();
        var wasLand = land;
        if (data.land) land = landOf(data.land);
        if (am !== lastArtMode || land !== wasLand) { lastArtMode = am; artChanged(); }
        scheduleArt(true);
        if (layerOn) fogView(); else syncImage();
        renderSoon();
        renderPanel();
      }).catch(function () { /* the lines still show; painting is just empty */ });
    }

    // ---- Pointer ----

    function pointToHex(e) {
      var ll = map.mouseEventToLatLng(e);
      return hexAtMap(layout, ll.lng, mapH - ll.lat);
    }

    function moveHover(e) {
      if (!active || !geo || !layout) { hoverPath.style.display = 'none'; return; }
      var h = pointToHex(e);
      if (!h) { hoverPath.style.display = 'none'; hoverGhost.innerHTML = ''; return; }
      var list = [h], ghost = '';
      if (mode === 'paint' && ptab === 'stamps') {
        list = stampHexes(h);
        list.forEach(function (c) { var p = center(geo, c.col, c.row); ghost += '<path d="' + hexD(p[0], p[1], geo.r) + '" fill="' + COLOR[c.terrain] + '" fill-opacity=".72"/>'; });
      } else if ((mode === 'paint' && ptab === 'land' && (tool === 'brush' || tool === 'erase')) || mode === 'fog') {
        list = brushHexes(h, true);
      } else if (mode === 'paint' && !(ptab === 'land' && tool === 'pick')) {
        list = list.filter(function (c) { return mayChange(c.col, c.row); });
      }
      hoverGhost.innerHTML = ghost;
      hoverPath.setAttribute('fill-opacity', list.length > 1 ? '.3' : '.14');
      hoverPath.setAttribute('d', cellsPath(geo, list));
      hoverPath.style.display = '';
    }

    function inField(list) {
      return list.filter(function (c) { return c.col >= 0 && c.row >= 0 && c.col < geo.cols && c.row < geo.rows; });
    }

    // brushHexes is what the brush covers with its middle on h. A rough brush
    // drops some of its outer ring, differently on each stroke.
    // In Paint it leaves out hexes the writer may not change.
    function brushHexes(h, preview) {
      if (mode !== 'paint') return bsize ? inField(around(h.col, h.row, bsize)) : [h];
      var list = bsize ? inField(around(h.col, h.row, bsize)) : [h];
      list = list.filter(function (c) { return mayChange(c.col, c.row); });
      if (!bsize || !rough || preview) return list;
      return list.filter(function (c) { return distance(h, c) < bsize || noise01(c.col, c.row, strokeSalt) > 0.45; });
    }

    // fillFrom floods the land that touches h and is the same kind as h, inside
    // the field. A flood that hits the cap stops there and says so.
    // It does nothing where the clicked hex already holds what the brush would
    // paint, and never enters a hex the writer may not change.
    function fillFrom(h) {
      var here = cells[key(h.col, h.row)] || { terrain: null, piece: null };
      if (holds(here, brushEntry(paintTerrain))) return [];
      var fog = fogOn();
      var r = floodSame(h, function (col, row) { var c = cells[key(col, row)]; return c ? c.terrain : null; },
        function (n) { return n.col >= 0 && n.row >= 0 && n.col < geo.cols && n.row < geo.rows; }, FILL_MAX,
        function (n) { return hexChangeable(fog, seesAll, cells[key(n.col, n.row)]); });
      if (r.capped) Chronicle.notify('That area is large, so Fill stopped after ' + FILL_MAX + ' hexes. Fill again to go on.');
      return r.list;
    }

    // ---- Undo ----

    // A snapshot is what one hex held before a step: its land and its lines.
    function snap(c) {
      return { col: c.col, row: c.row, terrain: c.terrain, piece: c.piece == null ? null : c.piece,
        road: c.road == null ? null : c.road, river: c.river == null ? null : c.river, trail: c.trail == null ? null : c.trail };
    }

    function logBefore(c) {
      if (!step) return;
      var k = key(c.col, c.row);
      if (!step[k]) step[k] = snap(c);
    }

    function closeStep() {
      if (step && Object.keys(step).length) { pushStep(undoLog, step); redoLog = []; }
      step = null;
    }

    // swapStep puts the hexes of the last step in `from` back as they were and
    // files what they held in `to`, so Undo and Redo are the same move. Only
    // the fields that differ are saved.
    function swapStep(from, to) {
      if (stroke) return;
      var st = from.pop();
      if (!st) return;
      var back = {};
      Object.keys(st).forEach(function (k) {
        var b = st[k], c = cellAt(b.col, b.row), change = {}, was = snap(c);
        back[k] = was;
        ['terrain', 'piece', 'road', 'river', 'trail'].forEach(function (f) {
          if (was[f] !== b[f]) { c[f] = b[f]; change[f] = b[f]; }
        });
        if (!Object.keys(change).length) return;
        markArt(c.col, c.row);
        queueChange(c.col, c.row, change);
      });
      pushStep(to, back);
      scheduleFlush(FLUSH_MS);
      renderSoon();
      renderPanel();
    }

    function undo() { swapStep(undoLog, redoLog); }
    function redo() { swapStep(redoLog, undoLog); }

    // ---- Lines ----

    function cellGet(col, row) { return cells[key(col, row)]; }

    // applyLines writes the changes the pure line functions worked out, each
    // hex remembered for Undo and queued for saving.
    function applyLines(changes) {
      changes.forEach(function (ch) {
        var c = cellAt(ch.col, ch.row), one = {};
        logBefore(c);
        c[ch.kind] = ch.value;
        one[ch.kind] = ch.value;
        queueChange(ch.col, ch.row, one);
        markArt(ch.col, ch.row);
      });
    }

    function inFieldHex(h) { return h.col >= 0 && h.row >= 0 && h.col < geo.cols && h.row < geo.rows; }

    // drawLineAt is one hex of a line drag: prev is the hex before it in the
    // same drag, or null at the first hex.
    // A hex outside the field or one the writer may not change is skipped, and
    // no exit is opened toward it: the line starts afresh past it.
    function lineOk(h) { return inFieldHex(h) && mayChange(h.col, h.row); }

    function drawLineAt(h, prev) {
      if (!lineOk(h)) return;
      var from = prev && lineOk(prev) ? prev : null;
      applyLines(lineDraw(cellGet, paintLine, from || h, from ? h : null));
    }

    function rubOutLinesAt(h) { applyLines(lineRubOut(cellGet, h.col, h.row, mayChange)); }

    // In Realistic a hex with art carries its lines in its tile, painted into
    // the ground; only the rest (a hex with no terrain, or one cross-fading)
    // keep the drawn line. A drawn line ends at the middle of the side it
    // shares with such a hex, which is where the tile's own line meets it.
    function linesMarkup(amode, kk0) {
      if (amode !== 'real') return Look.linesMarkup(geo, cells, amode, kk0);
      var rest = {};
      for (var k in cells) if (!linesInTile(cells[k], k)) rest[k] = cells[k];
      return Look.linesMarkup(geo, rest, amode, kk0);
    }
    function linesInTile(c, k) { return !!(c.terrain && c.terrain !== 'road' && !fx[k]); }
    var roadMarkup = Look.roadMarkup;

    // ---- Stamps ----

    // stampHexes are the hexes a stamp with its middle on h really paints.
    function stampHexes(h) {
      return inField(stampCells(STAMPS[stampSel], h.col, h.row, stampRot)).filter(function (c) { return mayChange(c.col, c.row); });
    }

    function placeStamp(h) {
      stampHexes(h).forEach(function (c) {
        var keepT = paintTerrain, keepP = paintPiece;
        paintTerrain = c.terrain; paintPiece = null;
        paintHex(c.col, c.row);
        paintTerrain = keepT; paintPiece = keepP;
      });
    }

    function stampThumb(st) {
      var out = '', r = 4.4, w = r * SQRT3;
      for (var i = 0; i < st[1].length; i++) {
        var t = STAMP_KEY[st[1].charAt(i)];
        if (!t) continue;
        var q = SPIRAL[i][0], rr = SPIRAL[i][1];
        out += '<path d="' + hexD((q + rr / 2) * w, rr * 1.5 * r, r - 0.35) + '" fill="' + COLOR[t] + '"/>';
      }
      return '<svg viewBox="-20 -16 40 32" width="60" height="48" aria-hidden="true">' + out + '</svg>';
    }

    function useKind(t) {
      if (paintTerrain !== t) paintPiece = null;
      paintTerrain = t;
    }

    // strokeKind is what a drag does in the current mode: paint terrain, reveal
    // or hide hexes, or nothing (Look, Party and Move pan the map).
    function strokeKind() {
      if (mode === 'paint' && canWrite) return 'paint';
      if (mode === 'fog' && canFog) return 'fog';
      return null;
    }

    // fogStroke applies the stroke's direction to one hex: the first hex
    // decides whether the drag reveals or hides, the rest follow it.
    function fogStroke(h) {
      if (stroke.value === undefined) stroke.value = !cellAt(h.col, h.row).explored;
      setExplored(h.col, h.row, stroke.value);
    }

    function onPointerDown(e) {
      var kind = strokeKind();
      if (!active || !layerOn || !kind || e.button !== 0) return;
      if (e.target.closest && e.target.closest('.leaflet-marker-icon, .leaflet-popup, .leaflet-control')) return;
      var h = pointToHex(e);
      if (!h) return;
      e.preventDefault();
      try { container.setPointerCapture(e.pointerId); } catch (err) { /* capture is a nicety */ }
      stroke = { last: h, kind: kind };
      strokeSalt = (strokeSalt + 1) % 97;
      if (kind === 'fog') brushHexes(h).forEach(fogStroke);
      else { step = {}; paintAt(h, true, null); }
      renderSoon();
    }

    // paintAt is one touch of the open drawer's tool on hex h. prev is the hex
    // before h in the same drag (a line joins them), null for the first.
    function paintAt(h, first, prev) {
      if (ptab === 'stamps') { if (first) placeStamp(h); return; }
      if (ptab === 'lines') { if (tool === 'erase') rubOutLinesAt(h); else drawLineAt(h, prev); return; }
      if (tool === 'pick') {
        var c = cells[key(h.col, h.row)];
        if (first && c && c.terrain && c.terrain !== 'road') { useKind(c.terrain); paintPiece = c.piece == null ? null : c.piece; tool = 'brush'; renderPanel(); }
        return;
      }
      var keepT = paintTerrain;
      if (tool === 'erase') paintTerrain = '';
      (tool === 'fill' ? (first ? fillFrom(h) : []) : brushHexes(h)).forEach(function (p) { paintHex(p.col, p.row); });
      paintTerrain = keepT;
    }

    function onPointerMove(e) {
      moveHover(e);
      if (!stroke) return;
      var h = pointToHex(e);
      if (!h || (h.col === stroke.last.col && h.row === stroke.last.row)) return;
      var prev = stroke.last;
      hexLine(stroke.last, h).slice(1).forEach(function (p) {
        if (stroke.kind === 'fog') brushHexes(p).forEach(fogStroke); else paintAt(p, false, prev);
        prev = p;
      });
      stroke.last = h;
      renderSoon();
    }

    function endStroke() {
      if (!stroke) return;
      stroke = null;
      var had = step && Object.keys(step).length;
      closeStep();
      if (had) renderPanel();
      // One request for the whole drag; a quick second stroke joins it.
      scheduleFlush(FLUSH_MS);
    }

    function onPointerLeave() { if (hoverPath) hoverPath.style.display = 'none'; if (hoverGhost) hoverGhost.innerHTML = ''; }

    // Look mode: a click selects a hex and opens its card. Party mode: a click
    // moves the party there.
    function onMapClick(e) {
      if (!active || !layerOn) return;
      if (mode === 'party') {
        var ph = hexAtMap(layout, e.latlng.lng, mapH - e.latlng.lat);
        if (ph) moveParty(ph);
        return;
      }
      if (mode === 'trip') {
        // Nothing to plan from until the party is on a hex this viewer knows.
        var th = tripFrom() ? hexAtMap(layout, e.latlng.lng, mapH - e.latlng.lat) : null;
        if (th) setDest(th);
        return;
      }
      if (mode !== 'look') return;
      var h = hexAtMap(layout, e.latlng.lng, mapH - e.latlng.lat);
      if (!h) return;
      flush();
      selected = key(h.col, h.row);
      renderSoon();
      renderPanel();
    }

    container.addEventListener('pointerdown', onPointerDown);
    container.addEventListener('pointermove', onPointerMove);
    // Leaving the page (a link, a reload, a closed tab) must not drop edits
    // still waiting on their debounce timer.
    function onPageHide() { flush(); }
    window.addEventListener('pagehide', onPageHide);
    container.addEventListener('pointerup', endStroke);
    container.addEventListener('pointercancel', endStroke);
    container.addEventListener('pointerleave', onPointerLeave);
    map.on('click', onMapClick);

    // Ctrl or Cmd with Z undoes, with Shift (or Ctrl+Y) redoes, while the
    // Hexes tool is painting; typing in a field keeps its own undo.
    function onKey(e) {
      if (!active || !layerOn || mode !== 'paint' || stroke || e.altKey || !(e.ctrlKey || e.metaKey)) return;
      var t = e.target, tag = t && t.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || (t && t.isContentEditable)) return;
      var k = String(e.key || '').toLowerCase();
      if (k === 'z' && !e.shiftKey) undo();
      else if ((k === 'z' && e.shiftKey) || (k === 'y' && !e.shiftKey)) redo();
      else return;
      e.preventDefault();
    }
    document.addEventListener('keydown', onKey);

    // ---- Panel ----

    function swatch(t) {
      return '<path d="' + hexD(0, 0, 13) + '" fill="#efe6cf"/>' + artFor(t, 0, 0, 13);
    }

    // palSwatch is a palette hex in the style the map is drawn in, as the
    // design's palette is: Realistic stands taller to show its relief.
    function palSwatch(t, am) {
      var bg = '<path d="' + hexD(0, 0, 13) + '" fill="#efe6cf"/>';
      if (am === 'real') return bg + thumb(t, HA.pieceOf(t, 'pal' + t));
      if (am === 'detailed') return bg + HA.detailedArt(t, 0, 0, 13, 'pal' + t, uid + 'p');
      return swatch(t);
    }

    function pieceBtn(t, i, label, sel) {
      var art = i < 0 ? '<path d="' + hexD(0, 0, 13) + '" fill="#efe6cf"/><text y="4" text-anchor="middle" font-size="9" font-weight="600" fill="#6b5a3a">Mix</text>' : thumb(t, i);
      return '<button type="button" data-pc="' + i + '" aria-pressed="' + (sel === i) + '" title="' + esc(label) + '"><svg viewBox="-15 -24 30 40" width="36" height="46" aria-hidden="true">' + art + '</svg>' + esc(label) + '</button>';
    }

    // piecePicker offers the brush's terrain's pieces in Realistic, the only
    // style that draws them. Folders keep a dozen pieces scannable; each shows
    // its first piece as the cover. Mix gives every hex its own.
    function piecePicker(am) {
      var t = paintTerrain;
      if (am !== 'real' || !t || !HA.terrainHasPieces(t)) return '';
      var sel = paintPiece == null ? -1 : paintPiece, name = terrainName(t);
      var F = HA.PFOLD[t], open = pfold && pfold[0] === t ? pfold[1] : -1;
      var h = '<div class="mp-hx-pcs-h"><b>' + esc(name) + ' pieces</b><span>Mix gives each hex its own. Open a folder to pick one.</span></div>';
      if (open < 0) {
        return h + '<div class="mp-hx-pal mp-hx-pcs">' + pieceBtn(t, -1, 'Mix', sel) + F.map(function (f, fi) {
          var on = f[1].indexOf(sel) >= 0;
          return '<button type="button" data-pf="' + fi + '" class="mp-hx-pf" aria-pressed="' + on + '" title="' + esc(f[0]) + '"><svg viewBox="-15 -24 30 40" width="36" height="46" aria-hidden="true">' + thumb(t, f[1][0]) + '</svg>' + esc(f[0]) + '<span class="mp-hx-cnt">' + f[1].length + ' pieces</span></button>';
        }).join('') + '</div>';
      }
      return h + '<button type="button" class="mp-chip mp-hx-pfback" data-pf="-1">‹ All ' + esc(name.toLowerCase()) + ' folders</button><div class="mp-hx-pfname">' + esc(F[open][0]) + '</div>' +
        '<div class="mp-hx-pal mp-hx-pcs">' + F[open][1].map(function (i) { return pieceBtn(t, i, HA.PIECES[t][i], sel); }).join('') + '</div>';
    }

    function terrainName(t) {
      for (var i = 0; i < TERRAINS.length; i++) if (TERRAINS[i][0] === t) return TERRAINS[i][1];
      return t;
    }

    function modes() {
      var m = [['look', 'Look']];
      if (canWrite) m.push(['paint', 'Paint']);
      if (canFog) m.push(['fog', 'Fog']);
      if (canFog) m.push(['storm', 'Sandstorm']);
      if (canParty) m.push(['party', 'Party']);
      m.push(['trip', 'Plan a trip']);
      return m;
    }

    // sizeButtons are the three brush sizes, drawn as the hexes they reach.
    function sizeButtons() {
      return [0, 1, 2].map(function (n) {
        var dots = SPIRAL.slice(0, [1, 7, 19][n]).map(function (p) { return '<path d="' + hexD((p[0] + p[1] / 2) * [7, 6.2, 4.5][n], p[1] * [6, 5.4, 3.9][n], [5.2, 3.1, 2.25][n]) + '"/>'; }).join('');
        return '<button type="button" class="mp-hx-ib mp-hx-sz" data-bs="' + n + '" aria-pressed="' + (bsize === n) + '" aria-label="' + SIZE_NAMES[n] + '" title="' + SIZE_NAMES[n] + '"><svg viewBox="-12 -12 24 24" width="22" height="22" aria-hidden="true">' + dots + '</svg></button>';
      }).join('');
    }

    // setTab opens a Paint drawer. Lines draws or rubs out; the land-only
    // tools fall back to the brush there.
    function setTab(t) {
      ptab = t;
      if (t === 'lines' && tool !== 'erase') tool = 'brush';
      onPointerLeave();
    }

    // focusToken names the panel control that has focus, so the same control
    // can take it back after the panel is drawn again.
    function focusToken() {
      var a = document.activeElement;
      if (!a || !panel.contains(a)) return null;
      var names = ['data-hm', 'data-pt', 'data-ptool', 'data-bs', 'data-ln', 'data-st', 'data-ter', 'data-pc', 'data-pf', 'data-art', 'data-land', 'id'];
      for (var i = 0; i < names.length; i++) if (a.hasAttribute(names[i])) return '[' + names[i] + '="' + a.getAttribute(names[i]) + '"]';
      return a.classList.contains('mp-hx-x') ? '.mp-hx-x' : null;
    }

    // sizeWords says what a grid size means on this map.
    function sizeWords(size) { return 'About ' + acrossFor(size) + ' across'; }

    function renderPanel() {
      if (!panel || sizing) return;
      if (!active || !layerOn) { panel.hidden = true; return; }
      var again = focusToken();
      var ms = modes();
      if (!ms.some(function (m) { return m[0] === mode; })) mode = 'look';
      var ur = mode === 'paint' ? '<span class="mp-hx-ur"><button type="button" class="mp-hx-ib" id="mp-hx-undo" aria-label="Undo" title="Undo"' + (undoLog.length ? '' : ' disabled') + '><i class="fa-solid fa-rotate-left" aria-hidden="true"></i></button>' +
        '<button type="button" class="mp-hx-ib" id="mp-hx-redo" aria-label="Redo" title="Redo"' + (redoLog.length ? '' : ' disabled') + '><i class="fa-solid fa-rotate-right" aria-hidden="true"></i></button></span>' : '';
      var h = '<div class="mp-hx-head">Hexes' + ur + '<button type="button" class="mp-hx-x" aria-label="Close hexes" title="Close hexes"><svg class="mp-hexico" viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18"/></svg></button></div>';
      h += '<div class="mp-chips">' + ms.map(function (m) {
        return '<button type="button" class="mp-chip" data-hm="' + m[0] + '" aria-pressed="' + (mode === m[0]) + '">' + m[1] + '</button>';
      }).join('') + '</div>';
      if (mode === 'paint') {
        var am = artMode(), tall = am === 'real';
        // Only those who may change the map's look see the style chips; the
        // style is the map's, so a scribe paints in whatever it is.
        if (canFog && HA) {
          h += '<div class="mp-chips mp-hx-art"><span>Art</span>' + ART_STYLES.map(function (a) {
            return '<button type="button" class="mp-chip" data-art="' + a + '" aria-pressed="' + (am === a) + '">' + ART_LABELS[a] + '</button>';
          }).join('') + '</div>';
          if (tall) h += '<div class="mp-chips mp-hx-art" title="How hexes left on Mix are laid out"><span>Layout</span>' + Object.keys(LAND_LABELS).map(function (l) {
            return '<button type="button" class="mp-chip" data-land="' + l + '" aria-pressed="' + (land === l) + '">' + LAND_LABELS[l] + '</button>';
          }).join('') + '</div>';
        }
        // The Detailed swatches need its shading, defined once per panel.
        if (am === 'detailed') h += '<svg class="mp-hx-defs" width="0" height="0" aria-hidden="true"><defs>' + HA.detailedDefs(uid + 'p') + '</defs></svg>';
        h += '<div class="mp-hx-tabs" role="tablist" aria-label="Paint">' + DRAWERS.map(function (t) {
          return '<button type="button" role="tab" id="mp-hx-tab-' + t[0] + '" data-pt="' + t[0] + '" aria-selected="' + (ptab === t[0]) + '" aria-controls="mp-hx-drawer" tabindex="' + (ptab === t[0] ? 0 : -1) + '">' + t[1] + '</button>';
        }).join('') + '</div><div class="mp-hx-drawer" id="mp-hx-drawer" role="tabpanel" aria-labelledby="mp-hx-tab-' + ptab + '">';
        var sw = function (t, w) {
          return '<svg viewBox="' + (tall ? '-15 -24 30 40' : '-15 -14 30 28') + '" width="' + w + '" height="' + Math.round(w * (tall ? 40 : 28) / 30) + '" aria-hidden="true">' + palSwatch(t, am) + '</svg>';
        };
        var toolRow = function (list, sizes) {
          var icons = { brush: 'fa-paintbrush', fill: 'fa-fill-drip', erase: 'fa-eraser', pick: 'fa-eye-dropper' };
          var names = { brush: 'Brush', fill: 'Fill', erase: 'Rub out', pick: 'Pick up a kind from the map' };
          var r = '<div class="mp-hx-tools">' + list.map(function (t) {
            return '<button type="button" class="mp-hx-ib" data-ptool="' + t + '" aria-pressed="' + (tool === t) + '" aria-label="' + names[t] + '" title="' + names[t] + '"><i class="fa-solid ' + icons[t] + '" aria-hidden="true"></i></button>';
          }).join('');
          if (sizes) r += '<span class="mp-hx-sep" aria-hidden="true"></span>' + sizeButtons();
          return r + '</div>';
        };
        if (ptab === 'land') {
          h += toolRow(['brush', 'fill', 'erase', 'pick'], true);
          if (bsize > 0) h += '<label class="mp-hx-chk"><input type="checkbox" id="mp-hx-rough"' + (rough ? ' checked' : '') + '> Rough edge</label>';
          h += '<div class="mp-hx-now"><b id="mp-hx-nowname">' + esc(terrainName(paintTerrain || 'plains')) + '</b></div>' +
            '<div class="mp-hx-pal mp-hx-pal5">' + FAMILIES.map(function (f) {
              return f[1].map(function (t) {
                return '<button type="button" data-ter="' + t + '" aria-pressed="' + (paintTerrain === t) + '" title="' + esc(terrainName(t)) + '" aria-label="' + esc(terrainName(t)) + '">' + sw(t, 38) + '</button>';
              }).join('') + (f[1].length < 5 ? '<span aria-hidden="true"></span>' : '');
            }).join('') + '</div>';
          h += (HA ? piecePicker(am) : '');
          h += '<p>Click or drag across hexes. The picture still shows through.</p>';
        }
        if (ptab === 'lines') {
          h += toolRow(['brush', 'erase'], false);
          h += '<div class="mp-hx-pal">' + LINES.map(function (l) {
            var art = l[0] === 'road' ? '<path d="M-9 4L1 4Q3.5 4 4.75 1.83L8-3.8" fill="none" stroke="#9a7848" stroke-width="4.4" stroke-linecap="round" stroke-linejoin="round"/><path d="M-9 4L1 4Q3.5 4 4.75 1.83L8-3.8" fill="none" stroke="#d3b98a" stroke-width="3.4" stroke-linecap="round" stroke-linejoin="round"/>' :
              l[0] === 'river' ? '<path d="M-11 6Q-4-7 1 0T11-4" fill="none" stroke="#2f5d86" stroke-width="4.4" stroke-linecap="round"/><path d="M-11 6Q-4-7 1 0T11-4" fill="none" stroke="#5fa3d4" stroke-width="2.8" stroke-linecap="round"/>' :
              '<path d="M-11 4Q-3-7 2 1T11-3" fill="none" stroke="#5a3f22" stroke-width="1.9" stroke-linecap="round" stroke-dasharray="0.1 3.6"/>';
            return '<button type="button" data-ln="' + l[0] + '" aria-pressed="' + (paintLine === l[0] && tool !== 'erase') + '"><svg viewBox="-15 -14 30 28" width="36" height="32" aria-hidden="true"><path d="' + hexD(0, 0, 13) + '" fill="#e8dcc0"/>' + art + '</svg>' + l[1] + '</button>';
          }).join('') + '</div><p>' + (tool === 'erase' ? 'Drag over hexes to take every line off them. The land stays.' :
            'Drag across hexes to draw. A line lies on top of the land, so a river can run through a forest and a road can cross it.') + '</p>';
        }
        if (ptab === 'stamps') {
          h += '<div class="mp-hx-pal mp-hx-stamps">' + STAMPS.map(function (st, i) {
            return '<button type="button" data-st="' + i + '" aria-pressed="' + (stampSel === i) + '">' + stampThumb(st) + esc(st[0]) + '</button>';
          }).join('') + '</div><div class="mp-hx-row"><button type="button" class="mp-hx-ib" id="mp-hx-turn" aria-label="Turn the stamp a sixth" title="Turn the stamp a sixth"><i class="fa-solid fa-rotate" aria-hidden="true"></i></button><span class="mp-hx-dim">Turn it, then click the map to set it down. Undo takes it back.</span></div>';
        }
        h += '</div>';
      }
      if (mode === 'fog') {
        h += '<div class="mp-hx-tools">' + sizeButtons() + '</div>';
        h += '<p>Click or drag to reveal hexes; drag over revealed ones to cover them again. Players see unexplored hexes under a moving shadow.</p>';
        if (!fogOn()) h += '<p>Fog of war is off, so players see every hex. Turn it on in Map settings.</p>';
        h += '<button type="button" class="mp-chip" id="mp-hx-reset">Cover everything again</button>';
      }
      if (mode === 'party') h += '<p>Click a hex to move the party. The hexes around them are revealed for everyone.</p>';
      if (mode === 'storm') h += stormPanel();
      if (mode === 'trip') {
        h += '<div id="mp-hx-tripout"></div>';
        if (canFog) {
          h += '<div class="mp-hx-row">Each hex is <input type="number" class="mp-input" id="mp-hx-mi" min="1" max="' + MAX_TRAVEL_MILES + '" step="1" value="' + travel().perHex + '" aria-label="Miles per hex"> miles</div>' +
            '<div class="mp-hx-row">The party travels <input type="number" class="mp-input" id="mp-hx-sp" min="1" max="' + MAX_TRAVEL_MILES + '" step="1" value="' + travel().perDay + '" aria-label="Miles per day"> miles a day</div>';
        }
      }
      if (mode === 'look') {
        if (selected) h += '<div class="mp-hx-card" id="mp-hx-card"></div>';
        else h += '<p>Click a hex to see ' + (canWrite ? 'or write what’s there.' : 'what the party knows about it.') + '</p>';
      }
      // Taking the hexes off is the owner's, like turning them on; the
      // map settings sheet's Grid row does the same thing less visibly.
      var cover = ctx.hexCover;
      // Size is the owner's, like taking the hexes off: ten steps that
      // re-lay the hexes live and save when the slider is let go.
      if (cover && cover.canResize && cover.canResize()) {
        var gs = cover.size();
        h += '<div class="mp-hx-foot mp-hx-size"><label for="mp-hx-size">Hex size</label>' +
          '<input type="range" id="mp-hx-size" min="0" max="' + (SIZE_STEPS.length - 1) + '" step="1" value="' + sizeStepFor(gs) + '" aria-valuetext="' + sizeWords(gs) + '">' +
          '<span id="mp-hx-sizeout" aria-hidden="true">' + sizeWords(gs) + '</span></div>';
      }
      if (cover && cover.canTakeOff()) h += '<div class="mp-hx-foot"><button type="button" class="mp-hx-off" id="mp-hx-off"><svg class="mp-hexico" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3l8 4.5v9L12 21l-8-4.5v-9zM4 4l16 16"/></svg>Take the hexes off</button></div>';
      panel.innerHTML = h;
      panel.hidden = false;
      panel.querySelector('.mp-hx-x').onclick = function () { if (ctx.setTool) ctx.setTool('move'); };
      Array.prototype.forEach.call(panel.querySelectorAll('[data-hm]'), function (b) {
        b.onclick = function () {
          flush();
          mode = b.dataset.hm;
          if (mode !== 'look') selected = null;
          // The lists are read afresh each time, so a test added since shows.
          if (mode === 'storm' && !stormChoicesBusy) stormChoices = null;
          applyMode();
          renderSoon();
          renderPanel();
        };
      });
      Array.prototype.forEach.call(panel.querySelectorAll('[data-ter]'), function (b) {
        b.onclick = function () {
          useKind(b.dataset.ter);
          if (tool === 'erase' || tool === 'pick') tool = 'brush';
          renderPanel();
        };
        // The name above the swatches follows the pointer and the keyboard.
        var say = function (t) { var n = document.getElementById('mp-hx-nowname'); if (n) n.textContent = terrainName(t); };
        b.onmouseenter = b.onfocus = function () { say(b.dataset.ter); };
        b.onmouseleave = b.onblur = function () { say(paintTerrain || 'plains'); };
      });
      function each(sel, fn) { Array.prototype.forEach.call(panel.querySelectorAll(sel), function (b) { b.onclick = function () { fn(b); renderPanel(); }; }); }
      each('[data-pt]', function (b) { setTab(b.dataset.pt); });
      // Left and Right move between the tabs, as a tab list does.
      Array.prototype.forEach.call(panel.querySelectorAll('[data-pt]'), function (b, i, all) {
        b.onkeydown = function (e) {
          var to = e.key === 'ArrowRight' ? (i + 1) % all.length : e.key === 'ArrowLeft' ? (i + all.length - 1) % all.length :
            e.key === 'Home' ? 0 : e.key === 'End' ? all.length - 1 : -1;
          if (to < 0) return;
          e.preventDefault();
          setTab(all[to].dataset.pt);
          renderPanel();
          var nt = panel.querySelector('[data-pt="' + ptab + '"]');
          if (nt) nt.focus();
        };
      });
      each('[data-ptool]', function (b) { tool = b.dataset.ptool; });
      each('[data-bs]', function (b) { bsize = +b.dataset.bs; });
      each('[data-ln]', function (b) { paintLine = b.dataset.ln; if (tool === 'erase') tool = 'brush'; });
      each('[data-st]', function (b) { stampSel = +b.dataset.st; });
      var rg = document.getElementById('mp-hx-rough');
      if (rg) rg.onchange = function () { rough = rg.checked; };
      var tn = document.getElementById('mp-hx-turn');
      if (tn) tn.onclick = function () { stampRot = (stampRot + 1) % 6; };
      var ud = document.getElementById('mp-hx-undo'), rd2 = document.getElementById('mp-hx-redo');
      if (ud) ud.onclick = undo;
      if (rd2) rd2.onclick = redo;
      Array.prototype.forEach.call(panel.querySelectorAll('[data-pc]'), function (b) {
        b.onclick = function () { var i = +b.dataset.pc; paintPiece = i < 0 ? null : i; renderPanel(); };
      });
      Array.prototype.forEach.call(panel.querySelectorAll('[data-pf]'), function (b) {
        b.onclick = function () { var i = +b.dataset.pf; pfold = i < 0 ? null : [paintTerrain, i]; renderPanel(); };
      });
      Array.prototype.forEach.call(panel.querySelectorAll('[data-art]'), function (b) {
        b.onclick = function () {
          var a = artOf(b.dataset.art);
          if (a === artMode()) return;
          art = a;
          // A staged choice in the open settings sheet would otherwise win.
          if (ctx.onHexArt) ctx.onHexArt(art, true);
          artQ = Object.assign(artQ || {}, { art: art });
          lastArtMode = artMode();
          artChanged();
          flush();
        };
      });
      Array.prototype.forEach.call(panel.querySelectorAll('[data-land]'), function (b) {
        b.onclick = function () {
          var l = landOf(b.dataset.land);
          if (l === land) return;
          land = l;
          artQ = Object.assign(artQ || {}, { land: land });
          artChanged();
          flush();
        };
      });
      var reset = document.getElementById('mp-hx-reset');
      if (reset) reset.onclick = function (e) { resetFog(e.currentTarget); };
      var off = document.getElementById('mp-hx-off');
      if (off) off.onclick = function () { flush(); cover.takeOff(); };
      var sz = document.getElementById('mp-hx-size');
      if (sz) {
        // The size the slider started from: let go on the step it started
        // on, it keeps that size even when the map settings set one between
        // steps.
        var startStep = +sz.value, startSize = cover.size();
        var sizeAt = function () { return +sz.value === startStep ? startSize : gridSizeFor(SIZE_STEPS[+sz.value]); };
        // The re-lay redraws the panel; while the slider moves that would
        // drop the drag, so only its words change until it is let go.
        sz.oninput = function () {
          var size = sizeAt();
          sizing = true;
          clearTimeout(sizeTimer);
          var out = document.getElementById('mp-hx-sizeout');
          if (out) out.textContent = sizeWords(size);
          sz.setAttribute('aria-valuetext', sizeWords(size));
          flush();
          cover.previewSize(size);
        };
        // Saving waits a moment after the last step, so a few arrow presses
        // are one save and one question. A step taken while a save is on its
        // way is saved after it, never dropped.
        var save = function () {
          if (!sizing) return;
          if (sizeSaving) { sizeAgain = true; return; }
          sizeSaving = true;
          Promise.resolve(cover.saveSize(sizeAt())).finally(function () {
            sizeSaving = false;
            if (sizeAgain) { sizeAgain = false; save(); return; }
            sizing = false;
            renderPanel();
          });
        };
        sz.onchange = sz.onpointerup = function () { clearTimeout(sizeTimer); sizeTimer = setTimeout(save, 400); };
        sz.onblur = function () { clearTimeout(sizeTimer); save(); };
      }
      showHint();
      if (again) { var back = panel.querySelector(again); if (back && !back.disabled) back.focus(); }
      if (mode === 'look' && selected) fillCard();
      if (mode === 'trip') { fillTrip(); bindTravel('mp-hx-mi', 'miles_per_hex'); bindTravel('mp-hx-sp', 'miles_per_day'); }
      if (mode === 'storm') bindStorm();
    }

    // fillTrip writes the readout. It is its own element so typing a travel
    // figure can update it without rebuilding the input being typed in.
    function fillTrip() {
      var out = document.getElementById('mp-hx-tripout');
      if (!out) return;
      if (!tripFrom()) { out.innerHTML = '<p>The party isn’t on the map yet, so there is nowhere to plan from.</p>'; return; }
      var line = tripLine();
      if (line.length < 2) { out.innerHTML = '<p>Click where the party wants to go.</p>'; return; }
      var t = travel();
      // A viewer the fog hides land from may name only what they have been shown.
      var sum = tripSummary(line, {
        milesPerHex: t.perHex, milesPerDay: t.perDay, cells: cells,
        explored: fogOn() && !seesAll ? exploredSet() : null
      });
      out.innerHTML = '<div class="mp-hx-trip"><b>' + esc(sum.head) + '</b>' + esc(sum.about) + '. Passes through ' + esc(sum.through.join(', ')) + '.</div>' +
        '<p>Only you see this plan.</p>';
    }

    // bindTravel wires one of the owner's travel inputs: the readout follows
    // every keystroke, the save waits for a pause, and leaving the box puts
    // back a valid figure if the text was not one.
    function bindTravel(id, field) {
      var el = document.getElementById(id);
      if (!el) return;
      el.oninput = function () {
        var n = parseInt(el.value, 10);
        if (!(n >= 1)) return;
        n = clampTravel(n, 1);
        var D = display();
        if (field === 'miles_per_hex') { milesPerHex = n; delete D.hex_miles; } else { milesPerDay = n; delete D.hex_speed; }
        travelQ = travelQ || {};
        travelQ[field] = n;
        if (ctx.onHexTravel) ctx.onHexTravel(milesPerHex, milesPerDay);
        scheduleFlush(TEXT_FLUSH_MS);
        fillTrip();
      };
      el.onchange = function () { el.value = field === 'miles_per_hex' ? travel().perHex : travel().perDay; };
    }

    function sendTravel(body) {
      return Chronicle.apiFetch(base + '/layer', { method: 'PUT', body: body }).then(function (res) {
        if (res.ok) return res.json().then(function (r) { if (r && r.version) { own[r.version] = true; version = Math.max(version, r.version); } });
        return res.json().catch(function () { return {}; }).then(function (err) {
          Chronicle.notify(err.message || 'Could not save the travel figures', 'error');
          return load();
        });
      }).catch(function () {
        Chronicle.notify('Could not save the travel figures', 'error');
        return load();
      });
    }

    // sendArt saves the map's terrain art through the layer, which DM-access
    // members may write; the version it bumps tells every viewer to redraw.
    function sendArt(body) {
      return Chronicle.apiFetch(base + '/layer', { method: 'PUT', body: body }).then(function (res) {
        if (res.ok) return res.json().then(function (r) { if (r && r.version) { own[r.version] = true; version = Math.max(version, r.version); } });
        return res.json().catch(function () { return {}; }).then(function (err) {
          Chronicle.notify(err.message || 'Could not save the terrain art', 'error');
          return load();
        });
      }).catch(function () {
        Chronicle.notify('Could not save the terrain art', 'error');
        return load();
      });
    }

    // resetFog covers every hex again, after asking: it undoes all exploring.
    function resetFog(anchor) {
      Chronicle.askHere(anchor, {
        ask: 'Cover every hex again?',
        detail: 'Players will see them all as unexplored.',
        yes: 'Cover every hex',
        onYes: doResetFog
      });
    }

    function doResetFog() {
      flush();
      saving = saving.then(function () {
        return Chronicle.apiFetch(base + '/fog', { method: 'POST', body: { reset: true } }).then(function (res) {
          if (res.ok) return res.json().then(function (r) { if (r && r.version) { own[r.version] = true; } });
          return res.json().catch(function () { return {}; }).then(function (err) { Chronicle.notify(err.message || 'Could not cover the hexes', 'error'); });
        }).catch(function () { Chronicle.notify('Could not cover the hexes', 'error'); });
      }).then(function () { return load(); });
    }

    // fillCard builds the open hex's card. Names and notes go in as values and
    // text, never as markup, because people type them.
    function fillCard() {
      var card = document.getElementById('mp-hx-card');
      if (!card) return;
      var p = selected.split(',');
      var c = cells[selected] || { col: +p[0], row: +p[1], name: '', notes: null };
      // Unexplored land has no card for people who cannot see it; the server
      // sent them nothing about it either.
      if (fogOn() && !seesAll && !(cells[selected] && cells[selected].explored && !heldBack(selected))) {
        var ut = document.createElement('b');
        ut.textContent = 'Unexplored';
        var ub = document.createElement('span');
        ub.textContent = 'The party hasn’t been here yet.';
        card.appendChild(ut);
        card.appendChild(ub);
        return;
      }
      if (canWrite) {
        var name = document.createElement('input');
        name.className = 'mp-input'; name.id = 'mp-hx-name'; name.maxLength = 120;
        name.placeholder = 'Name this hex'; name.setAttribute('aria-label', 'Hex name'); name.value = c.name || '';
        var notes = document.createElement('textarea');
        notes.className = 'mp-input'; notes.id = 'mp-hx-notes'; notes.rows = 3; notes.maxLength = 2000;
        notes.placeholder = 'What’s here'; notes.setAttribute('aria-label', 'Notes'); notes.value = c.notes || '';
        name.oninput = function () {
          cellAt(+p[0], +p[1]).name = name.value;
          queueChange(+p[0], +p[1], { name: name.value });
          scheduleFlush(TEXT_FLUSH_MS);
          renderSoon();
        };
        notes.oninput = function () {
          cellAt(+p[0], +p[1]).notes = notes.value || null;
          queueChange(+p[0], +p[1], { notes: notes.value || null });
          scheduleFlush(TEXT_FLUSH_MS);
        };
        name.onblur = notes.onblur = function () { flush(); };
        card.appendChild(name);
        card.appendChild(notes);
        var note = document.createElement('small');
        note.className = 'mp-hx-note';
        note.style.cssText = 'display:block;margin-top:4px;color:var(--text-muted,#6b7280);font-size:11px';
        note.textContent = 'Everyone who can see this map can read these notes.';
        card.appendChild(note);
        if (canFog) {
          var lab = document.createElement('label');
          lab.className = 'mp-check';
          var lt = document.createElement('span');
          lt.textContent = 'Explored';
          var cb = document.createElement('input');
          cb.type = 'checkbox'; cb.id = 'mp-hx-ex'; cb.checked = !!c.explored;
          cb.onchange = function () {
            if (setExplored(+p[0], +p[1], cb.checked)) { scheduleFlush(FLUSH_MS); renderSoon(); }
          };
          lab.appendChild(lt);
          lab.appendChild(cb);
          card.appendChild(lab);
        }
      } else {
        var title = document.createElement('b');
        title.textContent = c.name || 'Unnamed hex';
        var body = document.createElement('span');
        body.textContent = c.notes || '';
        card.appendChild(title);
        card.appendChild(body);
      }
    }

    // ---- Tool state ----

    function applyMode() {
      var paintOn = active && layerOn && !!strokeKind();
      // While painting or fogging, a drag paints rather than pans; Look, Party and Move pan.
      if (paintOn && !dragDisabled) { map.dragging.disable(); dragDisabled = true; }
      if (!paintOn && dragDisabled) { map.dragging.enable(); dragDisabled = false; }
      if (active && layerOn) container.style.cursor = paintOn ? 'crosshair' : '';
      showHint();
    }

    // paintHint says what the open Paint drawer does with a click or a drag.
    function paintHint() {
      if (ptab === 'stamps') return 'Click to set the stamp down';
      if (ptab === 'lines') {
        return tool === 'erase' ? 'Drag over hexes to take their lines off' :
          'Drag across hexes to draw a ' + paintLine;
      }
      return {
        brush: 'Click or drag to paint land', fill: 'Click a hex to fill the land around it',
        erase: 'Click or drag to rub out land', pick: 'Click a hex to pick up its land'
      }[tool] || 'Click or drag to paint land';
    }

    function showHint() {
      if (!ctx.setHint || !active) return;
      ctx.setHint(mode === 'paint' ? paintHint() : {
        fog: 'Click or drag to reveal or cover hexes',
        party: 'Click a hex to move the party', trip: 'Click where the party wants to go',
        storm: 'Choose what raises the sandstorm'
      }[mode] || 'Click a hex to see it');
    }

    function setActive(on) {
      on = !!on && layerOn;
      if (on === active) { if (on) renderPanel(); return; }
      active = on;
      if (!active) {
        flush();
        selected = null;
        stroke = null;
        if (dragDisabled) { map.dragging.enable(); dragDisabled = false; }
        if (hoverPath) hoverPath.style.display = 'none';
      }
      applyMode();
      renderSoon();
      renderPanel();
    }

    function showTool(on) {
      if (!wrap) return;
      // Everyone has a rail (Move and Measure at least), so only the button
      // comes and goes with the hexes.
      Array.prototype.forEach.call(wrap.querySelectorAll('[data-tool="hex"]'), function (b) { b.hidden = !on; });
    }

    // wantedAnchor is the picture the field should cover right now: the owner's
    // unsaved choice in the settings sheet while it is open (it previews live),
    // otherwise what the server holds.
    function wantedAnchor() {
      var D = display();
      return Object.prototype.hasOwnProperty.call(D, 'hex_anchor') ? D.hex_anchor : anchorId;
    }

    // off takes the field down. keepLines keeps the viewer's plain grid away as
    // well, for a layer that exists but may not be shown to this viewer: the
    // plain hex grid would give away the very thing being withheld.
    function off(keepLines) {
      var wasActive = active;
      layerOn = false;
      stopWalk();
      setActive(false);
      // The viewer's own tool state must not keep pointing at a tool that is gone.
      if (wasActive && ctx.setTool) ctx.setTool('move');
      removeOverlay();
      showTool(false);
      stormChipSync();
      stormSchedule();
      fogView();
      if (ctx.onHexLines) ctx.onHexLines(!!keepLines);
      renderPanel();
    }

    // placeSoon coalesces picture and settings changes to one placement a frame,
    // so dragging a picture does not rebuild the field on every pointer event.
    function placeSoon() {
      if (placePending) return;
      placePending = true;
      requestAnimationFrame(function () { placePending = false; if (loaded && display().grid_type === 'hex' && !hidden) place(); });
    }

    // place puts the field where it belongs. If only the picture's position or
    // size changed it moves the group; anything else rebuilds the overlay.
    function place() {
      var D = display();
      var aid = wantedAnchor();
      var box = null;
      if (aid) {
        var pic = ctx.pictures ? ctx.pictures.get(aid) : null;
        box = pic ? boxFromPoints(pic.points, mapW, mapH) : null;
        if (!box) {
          // The picture is not known yet (the drawing module is still loading)
          // or it is gone. Once drawings are in, a missing server anchor is
          // re-read once: the server then answers with the whole map.
          off(true);
          if (ctx.pictures && ctx.pictures.ready() && aid === anchorId && reloadedFor !== aid) {
            reloadedFor = aid;
            load().then(function () { if (loaded) refresh(); });
          }
          return;
        }
      }
      var next = layoutFor(D.grid_size || 50, box, mapW, mapH);
      var g = next.geo;
      if (!box && !(g.r >= 1)) { off(); return; }
      if (g.cols * g.rows > MAX_POSITIONS || !(g.cols > 0)) { off(); return; }
      var sig = [D.grid_size, D.grid_strength, g.r, g.cols, g.rows].join('|');
      layout = next;
      geo = g;
      if (overlay && sig === placedSig) { applyTransform(); return; }
      placedSig = sig;
      layerOn = true;
      buildOverlay();
      stormChipSync();
      stormSchedule();
      showTool(true);
      fogView();
      if (ctx.onHexLines) ctx.onHexLines(true);
      renderSoon();
      renderPanel();
      if (pendingOpen) {
        mode = pendingOpen === 'paint' && canWrite ? 'paint' : 'look';
        pendingOpen = null;
        if (ctx.setTool) ctx.setTool('hex');
      }
    }

    // refresh follows the map's display settings: it turns the layer on or off,
    // and re-lays the hexes when the grid size or strength changes (the owner's
    // settings sheet previews them live). The layer is read first, because
    // where it sits depends on which picture it covers.
    function refresh() {
      if (display().grid_type !== 'hex') { off(); return; }
      if (!loaded) {
        // One attempt: if the read fails the viewer's plain grid stays, and
        // the slider does not hammer a server that is not answering.
        if (loading || loadTried) return;
        loading = loadTried = true;
        load().then(function () { loading = false; if (loaded) refresh(); });
        return;
      }
      if (hidden) { off(true); return; }
      bindPictures();
      place();
      // The settings sheet previews the fog switch live.
      var f = fogOn();
      if (f !== lastFog) { lastFog = f; if (layerOn) fogView(); }
      // The settings sheet previews the terrain art live too.
      var am = artMode();
      if (am !== lastArtMode) { lastArtMode = am; artChanged(); }
    }

    // onChanged follows a "hex.changed" live event: a version and maybe the
    // party's path, never hex contents. The path (only sent when it is safe for
    // this viewer) is played; the filtered read is fetched afresh. An event
    // that tells nothing new, or the echo of this client's own write, is
    // ignored; one that lands while edits are unsaved waits for them, so it
    // cannot wipe the screen.
    function onChanged(msg) {
      if (!msg || String(msg.map_id) !== String(ctx.mapID) || !loaded) return;
      if (isStale(loadedVersion, msg.version, own)) return;
      if (msg.party_path && msg.party_path.length) applyParty(msg.party_path, msg.version);
      if (stroke || flushTimer || fogQ || travelQ || artQ || pendingSaves || Object.keys(queue).length) { remoteWaiting.push(msg.version); return; }
      load();
    }

    function bindPictures() {
      if (picUnsub || !ctx.pictures) return;
      picUnsub = ctx.pictures.subscribe(placeSoon);
    }

    var handle = {
      refresh: refresh,
      // bindPictures is called by the drawing module once it has the pictures,
      // which may be after this module started.
      bindPictures: function () { bindPictures(); if (loaded) placeSoon(); },
      anchorId: function () { return anchorId; },
      hasCells: function () { return Object.keys(cells).length > 0; },
      // reloadLayer re-reads the layer (after the cover was changed) and lays
      // the field out again.
      reloadLayer: function () { reloadedFor = null; loadTried = true; return load().then(function () { if (loaded) refresh(); }); },
      // open shows the Hexes tool in the given mode as soon as the field is up.
      open: function (m) {
        pendingOpen = m;
        if (!layerOn) return;
        pendingOpen = null;
        mode = m === 'paint' && canWrite ? 'paint' : 'look';
        if (ctx.setTool) ctx.setTool('hex');
      },
      setActive: setActive,
      isOn: function () { return layerOn; },
      // measureInfo is what the Measure tool needs while the field is up and
      // shown to this viewer: where it sits and the travel figures (the
      // owner's unsaved sheet values while the sheet is open), else null.
      measureInfo: function () {
        if (!layerOn || hidden || !layout || !geo) return null;
        var t = travel();
        return { layout: layout, perHex: t.perHex, perDay: t.perDay };
      },
      onChanged: onChanged,
      // resync reads the layer again, after the live connection was lost and
      // events may have been missed.
      resync: function () { if (loaded && !stroke && !flushTimer && !fogQ && !travelQ && !artQ && !pendingSaves) load(); },
      // shadowReady is called once the shadow module is loaded, which may be
      // after this module started: the smoke can then be set up.
      shadowReady: function () { if (layerOn) fogView(); },
      // escape steps back from an open card; false means nothing was open.
      escape: function () {
        if (active && selected) { selected = null; renderSoon(); renderPanel(); return true; }
        return false;
      },
      destroy: function () {
        window.removeEventListener('pagehide', onPageHide);
        document.removeEventListener('keydown', onKey);
        if (picUnsub) { picUnsub(); picUnsub = null; }
        flush();
        destroyed = true;
        map.off('moveend resize viewreset', onArtView);
        map.off('zoomanim', onZoomAnim);
        map.off('moveend resize viewreset', stormPlaceSoon);
        map.off('zoomanim', stormZoomAnim);
        STORM_WAKE_EVENTS.forEach(function (n) { container.removeEventListener(n, stormWake); });
        document.removeEventListener('visibilitychange', stormVisibility);
        WATER_WAKE_EVENTS.forEach(function (n) { container.removeEventListener(n, waterWake); });
        container.removeEventListener('pointerleave', waterLeave);
        document.removeEventListener('visibilitychange', waterVisibility);
        window.removeEventListener('scroll', waterWake, true);
        waterDrop();
        infoCv = infoBack = null;
        clearTimeout(stormPollT);
        if (stormChip) { map.removeControl(stormChip); stormChip = null; }
        clearTimeout(fxTimer);
        jobTimer = 0;
        clearTimeout(artKick);
        if (artRaf) cancelAnimationFrame(artRaf);
        clearJobs(); building = {}; thumbs = {};
        cancelPass();
        soonQ.length = 0;
        if (pool) pool.destroy();
        if (soonCh) { soonCh.port1.onmessage = null; soonCh.port1.close(); soonCh.port2.close(); soonCh = null; }
        if (tiles) { tiles.clear(); models.clear(); edges.clear(); }
        revealTimers.forEach(clearTimeout);
        stopWalk();
        if (shadow) { if (smokeSet) shadow.setHexFog(null); smokeSet = false; shadow.destroy(); shadow = null; }
        container.removeEventListener('pointerdown', onPointerDown);
        container.removeEventListener('pointermove', onPointerMove);
        container.removeEventListener('pointerup', endStroke);
        container.removeEventListener('pointercancel', endStroke);
        container.removeEventListener('pointerleave', onPointerLeave);
        map.off('click', onMapClick);
        if (dragDisabled) { try { map.dragging.enable(); } catch (e) { /* map already gone */ } }
        removeOverlay();
        if (panel) panel.hidden = true;
      }
    };
    ctx.hexes = handle;
    loadDest();
    refresh();
    return handle;
  }

  // math is the pure hex maths, for the Measure tool (map_measure.js), so it
  // measures with the same hexes and trip wording rather than a copy.
  window.ChronicleMapHexes = {
    init: attach,
    math: {
      hexAtMap: hexAtMap, center: center, distance: distance, hexLine: hexLine, hexD: hexD,
      travelDays: travelDays, tripSummary: tripSummary
    }
  };
})();
