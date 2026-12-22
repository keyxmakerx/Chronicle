/**
 * shop_room_long.js: the shop room as one long room you walk along.
 *
 * The wall is made of bays (a door, shelves, the keeper's counter, a window,
 * a workbench), saved in the room layout's `bays` field in the order they
 * stand. A shop without any gets the usual ones, laid out from its counter
 * theme with enough shelves for its goods, so a room dressed before bays
 * existed keeps its look. Each bay follows the counter theme and may set
 * parts of its own.
 *
 * A bay is drawn by shop_room_counter.js (drawBay) and kept as a still
 * picture, nearest to the viewer first, so walking only moves pictures. The
 * things that move are few and drawn over it by shop_room_live.js, when that
 * file is loaded: the view behind the glass, creatures, drifting air.
 *
 * shop_room.js mounts it in place of the counter look through the same calls
 * (render, sync, bought, escape, act, turn, refit, pause, destroy) and hooks;
 * without this file it falls back to the counter look. The choices here must
 * match internal/plugins/armory/shop_room_bays_validate.go.
 */
(function () {
  'use strict';
  var H = 700, CAP = { shelves: 12, cabinet: 6, barrels: 2, keeper: 8 };
  var KINDS = { door: 'Door', shelves: 'Shelves', keeper: 'Keeper’s counter', window: 'Window', cabinet: 'Glass cabinet', barrels: 'Barrels', table: 'Display table', rack: 'Weapon rack', crates: 'Crates and sacks', books: 'Bookcase', plinth: 'Jeweller’s steps', bench: 'Workbench', nook: 'Reading corner', stove: 'Stove', wall: 'Plain wall' };
  function capOf(kind) { var S = counter().stands; return CAP[kind] || (S && S[kind] ? S[kind].slots.length : 0); }
  /* What each piece of furniture is asked to hold first, by a good's family or
     its picture. The rest of the goods fill the places left. */
  var LIKES = {
    rack: function (it, f) { return f === 'blade' || f === 'shield' || /hammer|gavel|axe|crosshairs|staff|wand|bow|vest/.test(it.ic); },
    books: function (it, f) { return f === 'book' || f === 'scroll'; },
    plinth: function (it, f) { return f === 'trinket'; },
    crates: function (it, f) { return it.qty === null || it.qty >= 10 || f === 'crate' || f === 'box'; },
    table: function (it, f) { return f === 'jar' || f === 'cloth' || f === 'bundle' || f === 'box'; }
  };
  /* The room each kind of shop starts with, left to right, and the things
     standing in it. Shelves are added for the goods that find no place, and a
     piece nothing stands on is left out. */
  var USUAL = {
    general: { bays: ['door', 'crates', 'shelves', 'keeper', 'table', 'window', 'barrels', 'stove', 'cabinet'], things: { door: ['canes'], barrels: ['bucket'], window: ['trunks', 'fern'] } },
    forge: { bays: ['door', 'rack', 'keeper', 'shelves', 'bench', 'window', 'crates', 'barrels'], things: { door: ['bucket'], window: ['barrel', 'stool'], bench: ['anvil'] }, floor: 'flagstones' },
    apothecary: { bays: ['door', 'shelves', 'keeper', 'bench', 'table', 'window', 'cabinet', 'barrels'], things: { door: ['fern'], keeper: ['herbs'], bench: ['alembic', 'jars'], window: ['stool', 'fern'] } },
    library: { bays: ['door', 'books', 'keeper', 'nook', 'shelves', 'window', 'books', 'bench', 'cabinet'], things: { door: ['canes'], bench: ['orrery', 'crystal'], window: ['carpet', 'trunks'] } },
    jeweler: { bays: ['door', 'plinth', 'keeper', 'cabinet', 'window', 'shelves', 'nook'], things: { door: ['fern'], window: ['fern', 'stool'] } },
    market: { bays: ['door', 'barrels', 'table', 'keeper', 'crates', 'shelves', 'window'], things: { door: ['sack'], window: ['barrel', 'sack'], barrels: ['carpet'] }, floor: 'earth' }
  };
  var FLOORS = ['boards', 'flagstones', 'earth'];
  var AIRS = { none: 'Nothing', dust: 'Dust in the light', embers: 'Embers', flies: 'Fireflies', magic: 'Wild magic', bubbles: 'Bubbles', spores: 'Spores' };
  var LIFE = { tent: 'Tentacles', drake: 'Sleeping drake', mimic: 'Chest that bites', eye: 'Watching eye', jelly: 'Drifting jellies', moths: 'Butterflies', ghost: 'Restless spirits' };
  var PLACES = { drawn: 'Drawn view', city: 'City', market: 'Night market', coast: 'Coast', desert: 'Desert', forest: 'Forest', mountains: 'Mountains', swamp: 'Swamp', far: 'Far realm', sea: 'Under the sea', fey: 'Fey twilight', clock: 'Clockwork plane', astral: 'Astral sea', burning: 'Burning plain', shadow: 'Shadow land' };
  var WEATHERS = { clear: 'Clear', cloudy: 'Cloudy', rain: 'Rain', storm: 'Storm', snow: 'Snow', fog: 'Fog', aurora: 'Northern lights', dust: 'Sandstorm', leaves: 'Blowing leaves', petals: 'Falling petals', ash: 'Ash and embers', magic: 'Wild magic' };
  var HOURS = { day: 'Day', dusk: 'Dusk', night: 'Night' };
  // Where each part a bay may set for itself lives in the counter theme.
  var OWN = { shape: 'skeleton', opening: 'skeleton', display: 'skeleton', counter: 'skeleton', wall: 'theme', light: 'theme', outside: 'theme', scene: 'theme', wood: 'theme', cloth: 'theme', accent: 'theme', trim: 'theme' };
  var MAX_BAYS = 40, MAX_PROPS = 8;
  // Where the keeper stands and lays a good down, in the keeper bay's own units.
  var KEEPER = { x: 311, y: 250 }, CLOTH = { x: 270, y: 492 };

  function counter() { return window.ShopRoomCounter; }
  function esc(t) { return window.Chronicle.escapeHtml(String(t == null ? '' : t)); }
  function copy(o) { return JSON.parse(JSON.stringify(o)); }
  function has(o, k) { return Object.prototype.hasOwnProperty.call(o, k); }
  function pick(v, set, or) { return has(set, v) ? v : or; }

  // ---- The bays ----
  /* A saved room through the same rules as the server, so an odd value never
     reaches the drawing; null for anything that is not a room. */
  function normalise(raw) {
    if (!raw || typeof raw !== 'object' || !Array.isArray(raw.list)) return null;
    var O = counter().options, w = raw.world || {}, ids = {}, goodAt = {}, n = 0, keeper = false;
    var out = { version: 1, floor: FLOORS.indexOf(raw.floor) >= 0 ? raw.floor : 'boards', air: pick(raw.air, AIRS, 'none'),
      world: { place: pick(w.place, PLACES, 'drawn'), weather: pick(w.weather, WEATHERS, 'clear'), hour: pick(w.hour, HOURS, 'day'), follow: !!w.follow }, list: [] };
    raw.list.forEach(function (b) { n = Math.max(n, +b.id || 0); });
    raw.list.slice(0, MAX_BAYS).forEach(function (b) {
      if (!b || !has(KINDS, b.kind) || (b.kind === 'keeper' && keeper)) return;
      if (b.kind === 'keeper') keeper = true;
      var id = +b.id; if (!(id >= 1) || id % 1 || ids[id]) id = ++n; ids[id] = 1;
      var o = { id: id, kind: b.kind }, once = function (list, ok, max) { return (Array.isArray(list) ? list : []).filter(function (v, i, a) { return ok(v) && a.indexOf(v) === i; }).slice(0, max); };
      var props = once(b.props, function (p) { return O.props.indexOf(p) >= 0 || O.floorProps.indexOf(p) >= 0; }, MAX_PROPS), life = once(b.life, function (l) { return has(LIFE, l); }, 7), own = {};
      if (props.length) o.props = props;
      var mv = movesOf(b.moves, props); if (mv) o.moves = mv;
      // Goods the owner keeps in this bay; one good stands in one bay.
      var kept = once((Array.isArray(b.goods) ? b.goods : []).map(String), function (g) { return /^[1-9]\d{0,9}$/.test(g) && !goodAt[g]; }, capOf(b.kind)); kept.forEach(function (g) { goodAt[g] = 1; });
      if (kept.length) o.goods = kept;
      if (life.length) o.life = life;
      if (b.view && has(PLACES, b.view)) o.view = b.view;
      Object.keys(b.own || {}).forEach(function (k) {
        if (!has(OWN, k)) return;
        var v = b.own[k], list = O[OWN[k]][k];
        if (list ? list.indexOf(v) >= 0 : /^#[0-9a-f]{6}$/i.test(v)) own[k] = list ? v : v.toLowerCase();
      });
      if (Object.keys(own).length) o.own = own;
      out.list.push(o);
    });
    // Without a keeper nobody could buy, and without a door nobody could leave.
    if (!keeper) out.list.splice(Math.min(1, out.list.length), 0, { id: ++n, kind: 'keeper' });
    if (!out.list.some(function (b) { return b.kind === 'door'; })) out.list.unshift({ id: ++n, kind: 'door' });
    return out;
  }
  // Where the owner moved a bay's props, [right, down, size], clamped as the server does.
  function movesOf(m, props) {
    var L = counter().options.move, out = {}, n = 0;
    Object.keys(m && typeof m === 'object' ? m : {}).forEach(function (k) {
      var v = m[k]; if (props.indexOf(k) < 0 || !Array.isArray(v) || v.length !== 3 || !v.every(function (q) { return isFinite(q); })) return;
      v = [Math.round(Math.max(-L.x, Math.min(L.x, v[0]))) + 0, Math.round(Math.max(-L.y, Math.min(L.y, v[1]))) + 0, Math.round(Math.max(L.min, Math.min(L.max, v[2])) * 100) / 100];
      if (v[0] || v[1] || v[2] !== 1) { out[k] = v; n++; }
    });
    return n ? out : null;
  }
  // The bay a prop of the counter room moves to: benches take what stands on a counter, the keeper what hangs over it.
  var PROP_BAY = { cL: 'bench', tallR: 'bench', piece: 'bench', ladder: 'shelves', wallR: 'window', ceil: 'keeper', air: 'keeper', lane: 'window', ground: 'window' };
  function placeProps(list, props) {
    var A = counter().options.propAt;
    (props || []).forEach(function (p) {
      var want = PROP_BAY[(A[p] || {}).at] || 'keeper', b = list.filter(function (x) { return x.kind === want; })[0] || list[list.length - 1];
      b.props = b.props || []; if (b.props.indexOf(p) < 0 && b.props.length < MAX_PROPS) b.props.push(p);
    });
  }
  // The room a shop has before its owner arranges one: a start they can change, never a fixed room.
  function usual(theme, its, type) {
    var t = counter().normalise(theme), P = USUAL[type] || USUAL.general, n = 0, first = {}, more, at;
    its = its || [];
    var list = P.bays.filter(function (k) { return k !== 'window' || t.skeleton.opening !== 'none'; }).map(function (kind) {
      var b = { id: ++n, kind: kind }; if (!first[kind] && P.things[kind]) b.props = P.things[kind].slice(); first[kind] = 1; return b;
    });
    while (list.length < MAX_BAYS && stock(list, its).more.length) {
      at = list.map(function (b) { return b.kind; }).lastIndexOf('shelves'); list.splice(at < 0 ? list.length : at + 1, 0, { id: ++n, kind: 'shelves' });
    }
    more = stock(list, its);
    var held = list.filter(function (b) { return more[b.id].length; }).length;
    list = list.filter(function (b) { return b.kind === 'keeper' || !capOf(b.kind) || more[b.id].length || (!held && b.kind === 'shelves'); });
    placeProps(list, t.props);
    // The town outside is a painted one; any other scene keeps its drawing. A shop that used the campaign's own sky follows the calendar.
    var o = t.theme.outside, air = t.skeleton.shape === 'open-air';
    return { version: 1, floor: P.floor || 'boards', air: 'none', world: { place: (t.theme.scene || 'town') === 'town' ? (air ? 'market' : 'city') : 'drawn', weather: o === 'rain' ? 'rain' : 'clear', hour: o === 'day' || o === 'night' ? o : air ? 'night' : 'dusk', follow: o === 'live' }, list: list };
  }
  function themeOf(b, room) {
    var t = copy(room), o = b.own || {}; t.props = [];
    Object.keys(o).forEach(function (k) { if (has(OWN, k)) t[OWN[k]][k] = o[k]; });
    return t;
  }
  /* Which good stands in which bay: { bay id: [goods], more: [those with no
     place] }. A good its owner set in a bay stands there; furniture made for
     one kind of good takes that kind next, and the rest go where the counter
     room would put them, then wherever there is still a place. */
  function stock(list, its) {
    var out = { more: [] }, room = {}, C = counter(), taken = {}, left;
    var free = function (kind) { return list.filter(function (b) { return b.kind === kind && room[b.id] > 0; }); };
    function set(b, it) { out[b.id].push(it); room[b.id]--; taken[it.id] = 1; }
    function fill(kind, goods) {
      goods.forEach(function (it) { if (taken[it.id]) return; var b = free(kind)[0]; if (b) set(b, it); });
    }
    list.forEach(function (b) { out[b.id] = []; room[b.id] = capOf(b.kind); });
    list.forEach(function (b) { (b.goods || []).forEach(function (id) { var it = its.filter(function (g) { return String(g.id) === String(id); })[0]; if (it && !taken[it.id] && room[b.id] > 0) set(b, it); }); });
    Object.keys(LIKES).forEach(function (kind) { if (free(kind).length) fill(kind, its.filter(function (it) { return LIKES[kind](it, C.family(it.ic)); })); });
    left = its.filter(function (it) { return !taken[it.id]; });
    var n = {}; ['shelves', 'cabinet', 'barrels', 'keeper'].forEach(function (k) { n[k] = free(k).reduce(function (a, b) { return a + room[b.id]; }, 0); });
    var w = C.layout(left, { shelf: n.shelves, 'case': n.keeper, cabinet: n.cabinet, barrel: n.barrels });
    fill('barrels', w.barrel); fill('cabinet', w.cabinet); fill('keeper', w['case']); fill('shelves', w.shelf);
    w.more.forEach(function (it) { var b = list.filter(function (x) { return LIKES[x.kind] && room[x.id] > 0; })[0]; if (b) set(b, it); else out.more.push(it); });
    return out;
  }

  // ---- Pictures ----
  /* A drawing kept as a picture has only its own styles, so the few the parts
     need travel with it. */
  var INNER = '<style>.src-dof{filter:url(#src-dof)}.srcf-chalk{font-family:Georgia,serif;font-size:16px;fill:#eae6da}.src-chalk{font-family:Georgia,serif;font-size:17px;fill:#eae6da}.src-chalk2{font-size:13px}.src-tag{font-family:Georgia,serif;font-size:10px;fill:#3a2a1a}.src-todayt{font-family:Georgia,serif;font-size:11px;fill:#6a2a1a}.cm-spark{opacity:.8}</style>';
  function raster(svg, box, w, h, cb) {
    var im = new Image();
    im.onload = function () { var cv = document.createElement('canvas'); cv.width = w; cv.height = h; try { cv.getContext('2d').drawImage(im, 0, 0, w, h); cb(cv); } catch (e) { cb(null); } };
    im.onerror = function () { cb(null); };
    im.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" viewBox="' + box.join(' ') + '" width="' + w + '" height="' + h + '" preserveAspectRatio="xMidYMid slice">' + INNER + svg + '</svg>');
  }
  /* A drawing inside a picture may not fetch another picture, so the owner's
     pictures are read first and carried inside it. One that cannot be read
     (another site that doesn't allow it) is left out. */
  var READ = {};
  function readPicture(url, cb) {
    if (has(READ, url)) { if (READ[url] instanceof Array) READ[url].push(cb); else cb(READ[url]); return; }
    READ[url] = [cb];
    function done(d) { var q = READ[url]; READ[url] = d; q.forEach(function (f) { f(d); }); }
    try {
      window.fetch(url, { credentials: 'same-origin' }).then(function (r) { return r.ok ? r.blob() : Promise.reject(); }).then(function (b) {
        var fr = new FileReader(); fr.onload = function () { done(String(fr.result)); }; fr.onerror = function () { done(''); }; fr.readAsDataURL(b);
      })['catch'](function () { done(''); });
    } catch (e) { done(''); }
  }
  function withPictures(svg, urls, cb) {
    var left = urls.length; if (!left) { cb(svg); return; }
    urls.forEach(function (u) { readPicture(u, function (d) { svg = svg.split('href="' + esc(u) + '"').join(d ? 'href="' + d + '"' : ''); if (!--left) cb(svg); }); });
  }
  /* The bay's drawing and every picture it carries: cb gets the drawing and
     its urls. When a painting of ours cannot be read the bay is drawn without
     any, so a wall is never left bare. */
  function ready(spec, icons, image, cb) {
    var C = counter(), v = C.drawBay(spec, icons, image), left = v.pics.length, bad = false;
    function done() {
      if (bad) { spec = Object.assign({}, spec, { plain: true }); v = C.drawBay(spec, icons, image); }
      cb(v, spec, [image, (spec.theme.theme.picture || {}).url].filter(function (u, i, a) { return u && a.indexOf(u) === i; }).concat(v.pics));
    }
    if (!left) { done(); return; }
    v.pics.forEach(function (u) { readPicture(u, function (d) { if (!d) bad = true; if (!--left) done(); }); });
  }
  /* The glass of a bay, made truly see-through: the same bay drawn on white
     and on black differs only where its sky shows, and by how much says how
     clear each spot is, tint and leading and all. Returns the picture with
     its sky cut out and the box the sky fills, in shares of the bay. */
  function cutSky(A, B) {
    var w = A.width, h = A.height, x = A.getContext('2d'), im = x.getImageData(0, 0, w, h), p = im.data, b = B.getContext('2d').getImageData(0, 0, w, h).data, x0 = w, y0 = h, x1 = 0, y1 = 0;
    for (var i = 0; i < p.length; i += 4) {
      var d = Math.max(0, (p[i] - b[i] + p[i + 1] - b[i + 1] + p[i + 2] - b[i + 2]) / 765);
      if (d < .02) { p[i] = b[i]; p[i + 1] = b[i + 1]; p[i + 2] = b[i + 2]; p[i + 3] = 255; continue; }
      var q = 1 - d; for (var j = 0; j < 3; j++) p[i + j] = q > .02 ? Math.min(255, b[i + j] / q) : 0;
      p[i + 3] = q * 255;
      if (d > .1) { var X = (i >> 2) % w, Y = (i >> 2) / w | 0; if (X < x0) x0 = X; if (X > x1) x1 = X; if (Y < y0) y0 = Y; if (Y > y1) y1 = Y; }
    }
    if (x1 <= x0) return null;
    x.putImageData(im, 0, 0);
    return { cv: A, box: [x0 / w, y0 / h, (x1 - x0 + 1) / w, (y1 - y0 + 1) / h] };
  }
  /* Draws one bay: cb gets { cv, box, v } (box when its sky was cut out), or
     null when the browser would not draw it. */
  function drawPicture(spec, icons, image, w, h, open, cb) {
    ready(spec, icons, image, function (v, spec, urls) {
      var C = counter(), box = [v.x, 0, v.w, H];
      function one(sky, done) { withPictures(sky ? C.drawBay(Object.assign({}, spec, { sky: sky }), icons, image).svg : v.svg, urls, function (s) { raster(s, box, w, h, done); }); }
      if (!open || !v.sky) { one('', function (cv) { cb(cv && { cv: cv, box: null, v: v }); }); return; }
      one('#ffffff', function (A) {
        if (!A) { cb(null); return; }
        one('#000000', function (B) {
          var cut = null; try { cut = B && cutSky(A, B); } catch (e) { cut = null; }
          if (cut) cb({ cv: cut.cv, box: cut.box, v: v }); else one('', function (cv) { cb(cv && { cv: cv, box: null, v: v }); });
        });
      });
    });
  }
  /* A small picture of one bay, for the builder's choices: spec as drawBay
     takes it, crop the name of the prop to frame, or null for the bay's usual framing. */
  var SMALL = {}, FRAME = { keeper: [60, 620], door: [40, 470], cabinet: [40, 470], barrels: [250, 310], bench: [220, 420], table: [200, 430], rack: [260, 380], crates: [180, 450], books: [120, 470], plinth: [320, 310], nook: [270, 370], stove: [160, 460] };
  function thumb(spec, icons, image, crop, cb, alive) {
    var key = JSON.stringify([spec, crop, image]); if (SMALL[key]) { cb(SMALL[key]); return; }
    queue({ near: function () { return 1e6; }, alive: alive || function () { return true; }, run: function (done) {
      ready(spec, icons, image, function (v, spec, urls) {
          var f = FRAME[spec.kind] || [40, 430], h = f[1], w = h * 12 / 7;
        if (w > v.w) { w = v.w; h = w * 7 / 12; f = [f[0] + (f[1] - h) / 2, h]; }
        var pr = crop && v.props.filter(function (p) { return p.prop === crop; })[0], ph = pr && Math.max(pr.h, pr.w * 7 / 12) * 1.15;
        var box = pr ? [v.x + pr.x - ph * 6 / 7, pr.y - ph / 2, ph * 12 / 7, ph] : [v.x + (v.w - w) / 2, f[0], w, h];
        withPictures(v.svg, urls, function (s) { raster(s, box, 288, 168, function (cv) { var u = ''; try { u = cv ? cv.toDataURL('image/webp', .82) : ''; } catch (e) { u = ''; } if (u) SMALL[key] = u; cb(u); done(); }); });
      });
    } });
  }
  // One picture at a time, the nearest first, giving the page a breath between.
  var jobs = [], busy = false;
  function queue(j) { jobs.push(j); if (!busy) next(); }
  function next() {
    var best = -1; jobs = jobs.filter(function (j) { return j.alive(); });
    jobs.forEach(function (j, i) { if (best < 0 || j.near() < jobs[best].near()) best = i; });
    if (best < 0) { busy = false; return; }
    busy = true; var j = jobs.splice(best, 1)[0], done = false;
    function on() { if (!done) { done = true; setTimeout(next, 0); } }
    try { j.run(on); } catch (e) { if (window.console) console.error('[shop_room] bay', e); on(); }
  }

  var CSS = [
    '.srl-walk{position:absolute;inset:0;overflow-x:auto;overflow-y:hidden;scrollbar-width:none;cursor:grab;outline-offset:-3px}.srl-walk::-webkit-scrollbar{display:none}.srl-walk.drag{cursor:grabbing}',
    '.srl-walk:focus-visible{outline:2px solid #ffd28a}',
    '.srl-room{position:relative;display:flex;height:100%;width:max-content;min-width:100%;background:#0a0705}',
    '.srl-bay{position:relative;height:100%;flex:none;background:#120c08}.srl-bay>canvas{position:absolute;inset:0;width:100%;height:100%;pointer-events:none}',
    '.srl-pic{opacity:0;transition:opacity var(--dur-standard,200ms) ease-out}.srl-bay.on .srl-pic{opacity:1}',
    '.srl-seam{position:absolute;top:0;height:100%;z-index:1;pointer-events:none}',
    '.srl-post{position:absolute;top:0;height:100%;z-index:2;pointer-events:none}',
    '.srl-spots{position:absolute;inset:0;z-index:3}',
    '.srl-glow{position:absolute;border-radius:50%;pointer-events:none;mix-blend-mode:screen;transform:translate(-50%,-50%)}',
    '.srl-hot{position:absolute;padding:0;border:0;background:none;border-radius:10px;transform:translate(-50%,-100%);cursor:pointer;min-width:44px;min-height:44px}',
    // Only a pointer that can hover lights a thing up; a tap would leave it lit.
    '@media (hover:hover){.srl-hot:hover:not(:disabled){background:radial-gradient(closest-side,rgb(255 220 140/.3),transparent)}}',
    '.srl-hot.sel{background:radial-gradient(closest-side,rgb(255 220 140/.42),transparent)}.srl-hot:focus-visible{outline:2px solid #ffd28a;outline-offset:-2px}.srl-hot:disabled{cursor:default;background:none}',
    '.srl-pick{position:absolute;inset:0;border:3px solid transparent;background:none;cursor:pointer;padding:0}.srl-pick:hover{border-color:rgb(255 255 255/.4)}.srl-pick.cur{border-color:#ffd28a}.srl-pick:focus-visible{outline:2px solid #fff;outline-offset:-6px}',
    '.srl-prop{position:absolute;transform:translate(-50%,-50%);min-width:44px;min-height:44px;border:1.5px dashed rgb(255 220 150/.75);border-radius:8px;background:none;cursor:move;touch-action:none;padding:0}.srl-prop:hover,.srl-prop:focus-visible{background:rgb(255 220 150/.12);outline:none;border-style:solid}',
    // The panel covers the right of the window while arranging, or its lower half on a phone, so the room keeps to the rest.
    '.shr.arr .srl{right:min(340px,100%)}@media (max-width:640px){.shr.arr .srl{right:0;bottom:56%}}',
    '.srl-out{position:absolute;z-index:4;transform:translate(-50%,-100%);padding:0;border:0;background:none;cursor:grab;touch-action:none}.srl-out svg,.srl-pile svg,.srl-good svg{display:block;width:100%;height:100%;overflow:visible;pointer-events:none}.srl-out.drag{cursor:grabbing;transition:none}',
    '.srl-out.down{animation:srl-down var(--dur-move,320ms) var(--ease-out,ease-out)}@keyframes srl-down{from{transform:translate(-50%,-140%);opacity:0}}',
    '.srl-pile{position:absolute;pointer-events:none;transform:translate(-50%,-100%)}',
    '.srl-case{position:absolute;left:50%;bottom:74px;transform:translateX(-50%);z-index:7;width:min(560px,calc(100% - 24px));box-sizing:border-box;padding:14px;border-radius:12px;background:#2a140e;border:6px solid #3a2415;box-shadow:0 14px 40px rgb(0 0 0/.6),inset 0 0 40px rgb(0 0 0/.55);color:#f3e6cc;font:500 13px/1.35 Inter,system-ui,sans-serif}',
    '.srl-case h3{margin:0 40px 10px 0;font:400 18px/1.2 "IM Fell English",Georgia,serif;color:#ffe2a8}.srl-goods{display:grid;grid-template-columns:repeat(auto-fill,minmax(112px,1fr));gap:8px;max-height:46vh;overflow:auto}',
    '.srl-good{display:flex;flex-direction:column;align-items:center;gap:4px;padding:10px 6px;border:0;border-radius:8px;background:radial-gradient(closest-side,rgb(120 32 36/.75),rgb(70 16 20/.75));color:inherit;font:inherit;cursor:pointer;text-align:center;overflow-wrap:anywhere}.srl-good:hover{filter:brightness(1.2)}.srl-good:focus-visible,.srl-x:focus-visible{outline:2px solid #ffd28a}.srl-good:disabled{opacity:.5;cursor:default}.srl-good i{display:block;width:48px;height:52px}.srl-good small{color:#d8c29a}',
    '.srl-x{position:absolute;right:4px;top:4px;width:44px;height:44px;border:0;background:none;color:#f3e6cc;font-size:22px;cursor:pointer}',
    '.srl .src-hint{z-index:6}.srl .src-hint b{font-weight:600}.srl .src-turn{z-index:5}.srl .src-turn[hidden]{display:none}',
    '.srm .srl-walk{overflow:visible;cursor:default}.srm .srl-case{position:fixed;bottom:calc(120px + env(safe-area-inset-bottom,0px))}',
    '@media (prefers-reduced-motion:reduce){.srl-pic{transition:none}.srl-out.down{animation:none}}',
    'html[data-motion="calm"] .srl-out.down,html[data-motion="off"] .srl-out.down{animation:none}html[data-motion="off"] .srl-pic{transition:none}'
  ].join('\n');
  function still() {
    try { if (matchMedia('(prefers-reduced-motion: reduce)').matches) return true; } catch (e) { /* no matchMedia: assume motion is fine */ }
    var mr = window.MotionRest;
    return /^(calm|off)$/.test(document.documentElement.getAttribute('data-motion') || '') || !!(mr && mr.still && mr.still());
  }
  function seedOf(t) { var h = 7; t = String(t || ''); for (var i = 0; i < t.length; i++) h = (h * 31 + t.charCodeAt(i)) | 0; return Math.abs(h) % 1000; }
  // Rooms without squared timber have no posts; a dark fold hides the join between their bays.
  var SOFT = /cave|hollow|void|ribs|grotto|tree|coral|ice|shell|round|burrow|mush/;

  // ---- One shop's long room, mounted in a host element ----
  function Long(host, model, hooks) {
    var C = counter(), M = null, B = null, T = null, ST = null, made = {}, order = [], k = 0, total = 0, dead = false, paused = false, live = null, postKey = '', postCv = null;
    // looking: the good last named. held: the good out on the counter. sold: how many the keeper last wrapped.
    var looking = null, held = null, fresh = false, placed = false, caseBox = null, caseFrom = null, sayT = 0, dragged = false;
    host.innerHTML = '<div class="src-stage srl src-baking"><div class="srl-walk" tabindex="0" role="group"><div class="srl-room"></div></div>' +
      '<button type="button" class="src-turn src-turn-left" data-walk="-1" aria-label="Walk left"><span aria-hidden="true">‹</span></button><button type="button" class="src-turn src-turn-right" data-walk="1" aria-label="Walk right"><span aria-hidden="true">›</span></button><div class="src-hint" aria-live="polite"></div></div>';
    var stage = host.firstChild, walkEl = stage.firstChild, room = walkEl.firstChild, hintEl = stage.querySelector('.src-hint'), navs = stage.querySelectorAll('[data-walk]');
    var veil = setTimeout(function () { stage.classList.add('src-veil'); }, 60);

    function phone() { return (hooks.phone && hooks.phone()) || null; }
    function good(id) { return M.its.filter(function (it) { return String(it.id) === String(id); })[0] || null; }
    function inBasket(id) { return +M.basket[String(id)] || 0; }
    function left(it) { return it.qty === null || it.qty === undefined ? null : Math.max(0, it.qty - inBasket(it.id)); }
    function gone(it) { return !!it.out || left(it) === 0; }
    function bay(id) { return B.list.filter(function (b) { return b.id === id; })[0]; }
    function keeperBay() { return B.list.filter(function (b) { return b.kind === 'keeper'; })[0]; }
    function setModel(m) {
      M = { its: m.its || [], basket: m.basket || {}, icons: m.icons || window.ShopRoomIcons || {}, image: m.image || '', name: m.name || 'Shop', roomType: m.roomType || 'general', today: m.today && m.today.line ? m.today : null, lines: !!m.lines, campaignId: m.campaignId ? String(m.campaignId) : '', arr: !!m.arr, cur: m.cur || 0 };
      T = C.normalise(m.counter || C.starterFor(M.roomType));
      B = normalise(m.bays) || usual(T, M.its, M.roomType); ST = stock(B.list, M.its);
      if (held && !good(held)) held = null;
      if (looking && !good(looking)) looking = null;
    }
    // Where a bay looks out; 'drawn' is the picture's own sky.
    function viewOf(b) { return b.view || B.world.place; }

    // ---- Drawing ----
    function view() { var r = host.getBoundingClientRect(), s = phone() ? room.getBoundingClientRect() : walkEl.firstChild.getBoundingClientRect(); return { at: Math.max(0, (Math.max(r.left, 0) - s.left)), w: Math.min(r.width, window.innerWidth) }; }
    function draw() {
      if (dead) return;
      k = walkEl.clientHeight / H; if (!k) return;
      var keep = {}, at = 0, dpr = Math.min(2, Math.max(1, window.devicePixelRatio || 1)), base = seedOf(M.name);
      order = B.list.map(function (b, i) {
        var th = themeOf(b, T), w = C.bayWidth(b.kind, th), el = made[b.id];
        var goods = ST[b.id].map(function (it) { var n = left(it); return { id: it.id, n: it.n, price: it.price, ic: it.ic, c: it.c, qty: it.qty, out: !!it.out, today: !!it.today, left: n === null || n > 1 ? null : n }; });
        var spec = { kind: b.kind, theme: th, goods: goods, props: b.props || [], moves: b.moves || {}, floor: B.floor, at: at, seed: base + b.id * 7 };
        if (!el) { el = document.createElement('div'); el.className = 'srl-bay'; el.setAttribute('data-bay', b.id); el.innerHTML = '<canvas class="srl-pic"></canvas><div class="srl-spots"></div>'; }
        if (room.children[i] !== el) room.insertBefore(el, room.children[i] || null);
        el.style.width = Math.round(w * k) + 'px'; el._at = at; el._w = w; el._b = b;
        var open = !!live && viewOf(b) !== 'drawn', key = JSON.stringify([spec, open, M.image, Math.round(k * dpr * 60)]);
        if (el._key !== key) { el._key = key; el._spec = spec; el._open = open; el._due = true; }
        keep[b.id] = el; at += w; return el;
      });
      Object.keys(made).forEach(function (id) { if (!keep[id]) made[id].remove(); });
      made = keep; if (total !== at) { total = at; if (hooks.sized) hooks.sized(); } posts();
      if (!placed && walkEl.clientWidth) { placed = true; if (!phone()) toBay(keeperBay().id, true, .62); }
      if (live) live.room(B);
      ask(); spotsAll(); walkable();
    }
    // Asks for the pictures of the bays in reach; ones far behind give theirs back, so a very long room stays light.
    function ask() {
      if (dead || paused || !k) return;
      var v = view(), dpr = Math.min(2, Math.max(1, window.devicePixelRatio || 1));
      order.forEach(function (el) {
        var gap = Math.max(el._at * k - (v.at + v.w), v.at - (el._at + el._w) * k, 0);
        if (gap > v.w * 5 && el._v && !el._due) { el._due = true; el.classList.remove('on'); var c = el.querySelector('.srl-pic'); c.width = c.height = 1; return; }
        if (!el._due || gap > v.w * 2) return;
        el._due = false; var key = el._key;
        queue({
          near: function () { var n = view(); return Math.abs((el._at + el._w / 2) * k - (n.at + n.w / 2)); },
          alive: function () { return !dead && el.isConnected && el._key === key; },
          run: function (done) {
            drawPicture(el._spec, M.icons, M.image, Math.round(el._w * k * dpr), Math.round(H * k * dpr), el._open, function (r) {
              if (!dead && el._key === key) {
                if (r) { r.cv.className = 'srl-pic'; el.replaceChild(r.cv, el.querySelector('.srl-pic')); el._v = r.v; el._box = r.box; el._edge = edgesOf(r.cv); seams(); spots(el); if (live) live.dress(el, k); }
                requestAnimationFrame(function () { el.classList.add('on'); });
                ready();
              }
              done();
            });
          }
        });
      });
    }
    // The dark lifts once what is in view is drawn, so nothing shows half made.
    function ready() {
      if (!stage.classList.contains('src-baking')) return;
      var v = view(), wait = order.some(function (el) { return !el._v && el._at * k < v.at + v.w - 4 && (el._at + el._w) * k > v.at + 4; });
      if (!wait) { clearTimeout(veil); stage.classList.remove('src-baking', 'src-veil'); }
    }
    /* Bays are lit each for itself, so where two meet one can be brighter.
       The brighter side is shaded down to the other at the join and let go a
       little way in, height by height. */
    function seams() {
      [].forEach.call(room.querySelectorAll('.srl-seam'), function (p) { p.remove(); });
      order.forEach(function (el, i) {
        var was = order[i - 1]; if (!was || !was._edge || !el._edge) return;
        [[was, was._edge[1], el._edge[0], 0], [el, el._edge[0], was._edge[1], 1]].forEach(function (q) {
          var a = q[1], b = q[2], w = Math.round(Math.min(240, q[0]._w * .5) * k), n = a.length, c = document.createElement('canvas'), x = c.getContext('2d'), d, X, Y, u, some = false;
          c.width = 32; c.height = n; d = x.createImageData(32, n);
          for (Y = 0; Y < n; Y++) { u = Math.max(0, Math.min(.8, 1 - (b[Y] + 3) / (a[Y] + 3))); if (u > .04) some = true; for (X = 0; X < 32; X++) { var s = (q[3] ? 31 - X : X) / 31; d.data[(Y * 32 + X) * 4 + 3] = 255 * u * s * s * (3 - 2 * s); } }
          if (!some) return;
          x.putImageData(d, 0, 0); c.className = 'srl-seam'; c.style.cssText = 'left:' + (q[3] ? el.offsetLeft : el.offsetLeft - w) + 'px;width:' + w + 'px'; room.appendChild(c);
        });
      });
    }
    // How bright a drawn bay is down its left and right edges, in 28 smoothed steps.
    function edgesOf(cv) {
      var N = 28, w = Math.max(2, Math.round(cv.width * .03)), c = document.createElement('canvas'), x, d, i;
      c.width = 4; c.height = N * 4; x = c.getContext('2d', { willReadFrequently: true });
      try {
        return [0, cv.width - w].map(function (at) {
          var o = []; x.fillStyle = '#000'; x.fillRect(0, 0, 4, N * 4); x.imageSmoothingQuality = 'high'; x.drawImage(cv, at, 0, w, cv.height, 0, 0, 4, N * 4); d = x.getImageData(0, 0, 4, N * 4).data;
          for (i = 0; i < N; i++) { for (var j = 0, s = 0; j < 64; j += 4) s += d[i * 64 + j] * .3 + d[i * 64 + j + 1] * .59 + d[i * 64 + j + 2] * .11; o.push(s / 16); }
          return o.map(function (v, i) { return (v * 2 + (i ? o[i - 1] : v) + (i < N - 1 ? o[i + 1] : v)) / 4; });
        });
      } catch (e) { return null; }
    }
    function posts() {
      var wood = T.theme.wood, soft = SOFT.test(T.skeleton.shape), key = wood + soft + Math.round(k * 60), w = Math.round(60 * k);
      function stand() {
        [].forEach.call(room.querySelectorAll('.srl-post'), function (p) { p.remove(); }); if (!postCv) return;
        order.forEach(function (el, i) { if (!i) return; var c = document.createElement('canvas'); c.className = 'srl-post'; c.width = postCv.width; c.height = postCv.height; c.getContext('2d').drawImage(postCv, 0, 0); c.style.cssText = 'left:' + (el.offsetLeft - w / 2) + 'px;width:' + w + 'px'; room.appendChild(c); });
      }
      seams();
      if (key === postKey) { stand(); return; }
      postKey = key; readPicture(C.postArt(), function (pic) { raster(C.drawPost(wood, soft, !!pic).replace(C.postArt(), pic), [0, 0, 60, H], Math.max(1, w * 2), Math.round(H * k * 2), function (cv) { if (!dead && postKey === key) { postCv = cv; stand(); } }); });
    }

    // ---- What can be pressed ----
    function spotsAll() { order.forEach(function (el) { if (el._v) { spots(el); if (live) live.dress(el, k); } }); }
    function spots(el) {
      var b = el._b, v = el._v, box = el.querySelector('.srl-spots'), had = box.contains(document.activeElement) ? document.activeElement.getAttribute('data-k') || document.activeElement.getAttribute('data-prop') : '', h = '';
      // While the owner arranges, a press picks a bay, and the picked one's things can be dragged about.
      if (M.arr) {
        h = '<button type="button" class="srl-pick' + (M.cur === b.id ? ' cur' : '') + '" data-pick="' + b.id + '" aria-pressed="' + (M.cur === b.id) + '" aria-label="Change this bay: ' + KINDS[b.kind].toLowerCase() + '"></button>';
        if (M.cur === b.id) v.props.forEach(function (p) { h += '<button type="button" class="srl-prop" data-prop="' + esc(p.prop) + '" aria-label="Move the ' + esc(p.prop.replace(/-/g, ' ')) + '. Drag it, or use the arrow keys" style="left:' + p.x * k + 'px;top:' + p.y * k + 'px;width:' + p.w * k + 'px;height:' + p.h * k + 'px"></button>'; });
        box.innerHTML = h; if (had) { var hf = box.querySelector('[data-prop="' + had + '"]'); if (hf) hf.focus({ preventScroll: true }); }
        return;
      }
      function hot(key, x, y, w, hh, label, off) { h += '<button type="button" class="srl-hot' + (looking && key === 'ware:' + looking ? ' sel' : '') + '" data-k="' + esc(key) + '" style="left:' + x * k + 'px;top:' + y * k + 'px;width:' + w * k + 'px;height:' + hh * k + 'px" aria-label="' + esc(label) + '"' + (off ? ' disabled' : '') + '></button>'; }
      if (b.kind === 'keeper' || b.kind === 'window') {
        // The keeper's portrait hangs in front of the lamp's glow, so the glow is cut out where it hangs.
        var r = (b.kind === 'keeper' ? 420 : 240) * k, hole = v.who ? 'radial-gradient(' + 106 * k + 'px ' + 140 * k + 'px at ' + ((v.who - v.light[0]) * k + r / 2) + 'px ' + ((211 - v.light[1]) * k + r / 2) + 'px,transparent 88%,#000)' : 'none';
        h += '<span class="srl-glow" style="left:' + v.light[0] * k + 'px;top:' + v.light[1] * k + 'px;width:' + r + 'px;height:' + r + 'px;background:radial-gradient(closest-side,' + v.light[2] + '55,transparent);-webkit-mask-image:' + hole + ';mask-image:' + hole + '"></span>';
      }
      if (b.kind === 'door') hot('door', v.w > 400 ? v.w / 2 : 136, 476, 200, v.w > 400 ? 290 : 370, 'The door. Leave the shop');
      if (b.kind === 'keeper') {
        hot('keeper', v.who || KEEPER.x, 345, 190, 190, M.name + ', the keeper' + (M.lines ? '. Press to talk' : ''));
        if (ST[b.id].length) hot('case', 500, 492, 100, 60, 'The keeper’s case of finer goods');
        // What is on your pile waits by the scales.
        var pile = []; M.its.forEach(function (it) { for (var i = 0; i < inBasket(it.id) && pile.length < 5; i++) pile.push(it); });
        pile.forEach(function (it, i) { h += '<span class="srl-pile" style="left:' + (392 + i * 26) * k + 'px;top:' + (500 + (i % 2) * 7) * k + 'px;width:' + 62 * k + 'px;height:' + 68 * k + 'px">' + C.drawWare(it, M.icons) + '</span>'; });
        if (held) { var g = good(held); h += '<button type="button" class="srl-out' + (fresh ? ' down' : '') + '" data-k="held" aria-label="' + esc(g.n + ', on the counter. Drag it to your basket, or use the buttons below') + '" style="left:' + CLOTH.x * k + 'px;top:' + CLOTH.y * k + 'px;width:' + 126 * k + 'px;height:' + 138 * k + 'px">' + C.drawWare(g, M.icons) + '</button>'; fresh = false; }
      } else v.spots.forEach(function (s) { var it = good(s[0]); if (it) hot('ware:' + it.id, s[1], s[2], 62 * s[3], 74 * s[3], it.n + ', ' + it.price + (it.out ? ', sold out' : left(it) === 0 ? ', all on your pile' : ''), false); });
      box.innerHTML = h;
      if (live) live.spots(el, box, k);
      if (had) { var f = [].filter.call(box.querySelectorAll('[data-k]'), function (e) { return e.getAttribute('data-k') === had; })[0]; if (f) f.focus({ preventScroll: true }); }
    }
    function lines(it) {
      var n = left(it), inb = inBasket(it.id);
      return [it.k || '', it.out ? 'Sold out' : n === null ? 'Plenty in stock' : n + ' left', inb ? inb + ' on your pile' : '', it.today ? 'Only today' : ''].filter(Boolean).join(' · ');
    }
    function btn(act, label, main) { return '<button type="button" class="src-btn' + (main ? ' primary' : '') + '" data-act="' + act + '">' + label + '</button>'; }
    function movedOf(p) { var b = bay(M.cur); return ((b && b.moves && b.moves[p]) || [0, 0, 1]).slice(); }
    // The bar at the bottom (a phone's card): the good on the counter, else the one last named, else what to do.
    function say() {
      if (M.arr) { hintEl.hidden = true; return; }
      var it = good(held || looking), P = phone(), acts = '', why = '';
      if (it) {
        why = hooks.canAdd(it.id) ? '' : (hooks.why && hooks.why(it.id)) || '';
        if (held) acts = (why ? '' : btn('take', 'Add to my pile', true)) + ((hooks.rollActs && hooks.rollActs(it.id)) || '') + btn('back', 'Put it back');
        else if (!gone(it)) acts = btn('ask', 'Ask for it', true) + (why ? '' : btn('take', 'Add to my pile'));
      }
      if (P) { hintEl.hidden = true; P.card(it ? { title: it.n, price: it.price, note: [lines(it), why].filter(Boolean).join(' · '), acts: acts } : null, M.its.length); return; }
      var h = it ? '<span>' + (held ? 'The keeper lays the ' : '') + '<b>' + esc(it.n) + '</b>' + (held ? ' on the counter' : '') + ' · ' + esc(it.price) + ' · ' + esc(lines(it)) + (why ? '. ' + esc(why) : '') + '</span><span class="src-acts">' + acts + '</span>' : '';
      if (!it) {
        h = '<span>' + (!M.its.length ? 'Nothing for sale right now.' : ST.more.length ? ST.more.length + ' more goods have no place on the shelves.' : M.today ? esc(M.today.line) : 'Drag or use the arrows to walk along. Press a good to look at it.') + '</span>';
        if (ST.more.length) h += '<span class="src-acts">' + btn('list', 'See the list') + '</span>'; else if (M.today) h += '<span class="src-acts">' + btn('today', 'Ask about today’s goods') + '</span>';
      }
      hintEl.innerHTML = h; hintEl.hidden = false;
    }
    // A line of the room's own, shown for a moment.
    function tell(title, words) {
      var P = phone(); clearTimeout(sayT);
      if (P) P.card({ title: title, note: words }, M.its.length); else { hintEl.innerHTML = '<span><b>' + esc(title) + '.</b> ' + esc(words) + '</span>'; hintEl.hidden = false; }
      sayT = setTimeout(function () { if (!dead && !held && !looking) say(); }, 3200);
    }
    function name(id) { looking = id === null ? null : String(id); held = null; spotsAll(); say(); }
    function fetchGood(id) {
      var it = good(id); if (!it || gone(it)) return;
      closeCase(); looking = null; held = String(it.id); fresh = true; spotsAll(); say(); toBay(keeperBay().id);
    }
    function putBack() { held = null; spotsAll(); say(); }
    function take(id) {
      if (!hooks.canAdd(id)) { say(); return false; }
      if (hooks.add(id) === false) return false;
      held = null; looking = null; spotsAll();
      tell(good(id).n, 'On your pile now.');
      if (live) live.puff(made[keeperBay().id], CLOTH.x, CLOTH.y - 20, 18);
      return true;
    }
    function openCase(from) {
      var its = ST[keeperBay().id]; closeCase(); looking = null; held = null; say(); caseFrom = from || null;
      caseBox = document.createElement('div'); caseBox.className = 'srl-case'; caseBox.setAttribute('role', 'dialog'); caseBox.setAttribute('aria-label', 'The keeper’s case');
      caseBox.innerHTML = '<h3>Finer goods, kept shut and out of the dust</h3><button type="button" class="srl-x" aria-label="Close the case">×</button><div class="srl-goods">' + its.map(function (it) {
        return '<button type="button" class="srl-good" data-good="' + esc(it.id) + '"' + (gone(it) ? ' disabled' : '') + '><i>' + C.drawWare(it, M.icons) + '</i><span>' + esc(it.n) + '</span><small>' + esc(it.out ? 'Sold out' : it.price) + '</small></button>';
      }).join('') + '</div>';
      stage.appendChild(caseBox); var f = caseBox.querySelector('.srl-good:not(:disabled)'); if (f) f.focus({ preventScroll: true });
    }
    function closeCase(back) { if (!caseBox) return false; caseBox.remove(); caseBox = null; if (back) { var f = room.querySelector('[data-k="case"]'); if (f) f.focus({ preventScroll: true }); } return true; }
    function press(key, el) {
      if (/^ware:/.test(key)) { var id = key.slice(5); if (looking === id && !held) fetchGood(id); else name(id); return; }
      if (key === 'door') { if (hooks.leave) hooks.leave(); return; }
      if (key === 'keeper') { if (hooks.talk) hooks.talk(el); return; }
      if (key === 'case') { openCase(el); return; }
      if (live) live.press(key, el);
    }
    function act(b) {
      var a = b.getAttribute('data-act'), rm = /^roll:(haggle|look):(.+)$/.exec(a), id = held || looking;
      if (rm) { if (hooks.roll) hooks.roll(rm[1], rm[2], b); return; }
      if (a === 'ask' && id) fetchGood(id); else if (a === 'take' && id) take(id); else if (a === 'back') putBack();
      else if (a === 'list') { if (hooks.openList) hooks.openList(); }
      else if (a === 'today' && M.today && hooks.talk) { toBay(keeperBay().id); hooks.talk(room.querySelector('[data-k="keeper"]'), M.today.said); }
    }
    function onClick(e) {
      if (dragged) { dragged = false; e.preventDefault(); return; }
      var t = e.target, q = function (s) { var f = t.closest && t.closest(s); return f && stage.contains(f) ? f : null; }, b;
      if ((b = q('[data-pick]'))) { if (hooks.pickBay) hooks.pickBay(+b.getAttribute('data-pick')); return; }
      if (q('[data-prop]')) return;
      if ((b = q('[data-act]'))) act(b);
      else if ((b = q('[data-walk]'))) step(+b.getAttribute('data-walk'));
      else if ((b = q('.srl-x'))) closeCase(true);
      else if ((b = q('[data-good]'))) fetchGood(b.getAttribute('data-good'));
      else if (q('.srl-case')) return;
      else if ((b = q('[data-k]'))) { if (b.getAttribute('data-k') !== 'case') closeCase(); if (b.getAttribute('data-k') !== 'held') press(b.getAttribute('data-k'), b); }
      else if (!q('.src-hint')) { closeCase(); if (looking) name(null); }
    }

    // ---- Walking ----
    function scroller() { return phone() ? host.closest('.shr-stage') || walkEl : walkEl; }
    function step(d) { var s = scroller(); s.scrollBy({ left: d * s.clientWidth * .6, behavior: still() ? 'auto' : 'smooth' }); }
    // Brings a bay into view, its middle at share f of the width.
    function toBay(id, now, f) {
      var el = made[id], s = scroller(); if (!el) return;
      s.scrollTo({ left: el.offsetLeft + el.offsetWidth / 2 - s.clientWidth * (f || .5), behavior: now || still() ? 'auto' : 'smooth' });
    }
    function walkable() { var max = walkEl.scrollWidth - walkEl.clientWidth, at = walkEl.scrollLeft, off = !!phone(); navs[0].hidden = off || at < 4; navs[1].hidden = off || at > max - 4; }
    var askT = 0;
    function onScroll() { walkable(); if (!askT) askT = setTimeout(function () { askT = 0; ask(); }, 80); }
    function onWheel(e) { if (phone() || !e.deltaY || Math.abs(e.deltaX) > Math.abs(e.deltaY) || e.ctrlKey || (e.target.closest && e.target.closest('.srl-case'))) return; e.preventDefault(); walkEl.scrollLeft += e.deltaY * (e.deltaMode ? 30 : 1); }
    // The arrow keys walk while the shop is open, except in a field or the wares list.
    function onKey(e) {
      if (paused || !host.isConnected || !host.offsetParent || e.ctrlKey || e.metaKey || e.altKey) return;
      var t = e.target; if (t && (/^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName) || t.isContentEditable || (t.closest && t.closest('.shr-menu')))) return;
      var pr = t && t.getAttribute && t.getAttribute('data-prop'), dir = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[e.key];
      if (pr && dir) { e.preventDefault(); var m = movedOf(pr), by = e.shiftKey ? 40 : 10; if (hooks.moveProp) hooks.moveProp(M.cur, pr, [m[0] + dir[0] * by, m[1] + dir[1] * by, m[2]]); return; }
      if (M.arr && t && t.closest && t.closest('.shr-panel')) return;
      if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') { e.preventDefault(); step(e.key === 'ArrowLeft' ? -1 : 1); }
    }
    // A mouse drags the room along; dragging the good on the counter carries it to the basket. Fingers scroll natively.
    var drag = null;
    function onDown(e) {
      if (e.button > 0) return;
      dragged = false;
      var h = e.target.closest && e.target.closest('.srl-out');
      var pr = e.target.closest && e.target.closest('[data-prop]');
      if (pr) { drag = { prop: pr, x: e.clientX, y: e.clientY }; e.preventDefault(); pr.focus({ preventScroll: true }); }
      else if (h) { drag = { good: h, x: e.clientX, y: e.clientY, to: hooks.basketEl && hooks.basketEl() }; e.preventDefault(); }
      else if (e.pointerType === 'mouse' && !phone() && walkEl.contains(e.target)) drag = { x: e.clientX, at: walkEl.scrollLeft };
      if (drag) { document.addEventListener('pointermove', onMove); document.addEventListener('pointerup', onUp); document.addEventListener('pointercancel', onUp); }
    }
    function over(e) { var r = drag.to && drag.to.getBoundingClientRect(); return !!r && r.width > 0 && e.clientX > r.left - 24 && e.clientX < r.right + 24 && e.clientY > r.top - 24 && e.clientY < r.bottom + 24; }
    function onMove(e) {
      if (!drag) return;
      var dx = e.clientX - drag.x, dy = e.clientY - drag.y;
      if (!dragged && Math.abs(dx) + (drag.good || drag.prop ? Math.abs(dy) : 0) < 6) return;
      dragged = true;
      if (drag.prop) drag.prop.style.transform = 'translate(calc(-50% + ' + dx + 'px),calc(-50% + ' + dy + 'px))';
      else if (drag.good) { drag.good.classList.add('drag'); drag.good.style.transform = 'translate(calc(-50% + ' + dx + 'px),calc(-100% + ' + dy + 'px))'; if (drag.to) drag.to.classList.toggle('src-hot', over(e)); }
      else { walkEl.classList.add('drag'); walkEl.scrollLeft = drag.at - dx; }
    }
    function onUp(e) {
      var d = drag, hit = d && d.good && dragged && e.type === 'pointerup' && over(e); drag = null;
      document.removeEventListener('pointermove', onMove); document.removeEventListener('pointerup', onUp); document.removeEventListener('pointercancel', onUp);
      walkEl.classList.remove('drag'); if (!d) return;
      if (d.to) d.to.classList.remove('src-hot');
      if (d.prop && dragged && e.type === 'pointerup' && hooks.moveProp) { var pn = d.prop.getAttribute('data-prop'), mv = movedOf(pn); hooks.moveProp(M.cur, pn, [mv[0] + (e.clientX - d.x) / k, mv[1] + (e.clientY - d.y) / k, mv[2]]); }
      else if (d.prop) d.prop.style.transform = '';
      if (hit && take(held)) return;
      if (d.good) { d.good.classList.remove('drag'); d.good.style.transform = ''; }
      // The click a drag ends with is swallowed; a browser that sends none must not swallow the next.
      setTimeout(function () { dragged = false; }, 0);
    }
    stage.addEventListener('click', onClick); stage.addEventListener('pointerdown', onDown); walkEl.addEventListener('scroll', onScroll, { passive: true }); stage.addEventListener('wheel', onWheel, { passive: false });
    document.addEventListener('keydown', onKey);
    var outer = host.closest && host.closest('.shr-stage'); if (outer) outer.addEventListener('scroll', onScroll, { passive: true });
    var sizeT = 0, ro = window.ResizeObserver ? new ResizeObserver(function () { clearTimeout(sizeT); sizeT = setTimeout(function () { if (Math.abs(walkEl.clientHeight / H - k) > .001) resized(); else onScroll(); }, 120); }) : null;
    // A new size keeps the same part of the room in the middle.
    function resized() { if (dead) return; var mid = k ? (walkEl.scrollLeft + walkEl.clientWidth / 2) / k : 0, on = !phone() && placed; draw(); if (on) walkEl.scrollLeft = mid * k - walkEl.clientWidth / 2; }

    setModel(model);
    walkEl.setAttribute('aria-label', M.name + ', one long room. Arrow keys walk along it.');
    if (window.ShopRoomLive) live = window.ShopRoomLive.attach({ stage: stage, room: room, scroller: scroller, bays: function () { return order; }, viewOf: viewOf, themeOf: function (b) { return themeOf(b, T); }, still: still, H: H, campaignId: function () { return M.campaignId; }, say: tell });
    if (ro) ro.observe(host);
    draw(); say();
    return {
      update: function (m) { setModel(m); if (caseBox && !ST[keeperBay().id].length) closeCase(); draw(); say(); },
      refit: function () { looking = null; placed = false; draw(); say(); },
      act: act,
      turn: function () { toBay(keeperBay().id); },
      escape: function () { if (closeCase(true)) return true; if (held) { putBack(); return true; } if (looking) { name(null); return true; } return false; },
      bought: function (n) {
        held = null; looking = null; spotsAll();
        tell('Sold', 'The keeper wraps ' + (n === 1 ? 'it' : 'them') + ' for you.');
      },
      pause: function (on) { paused = !!on; if (live) live.pause(paused); if (!paused) { ask(); } },
      toBay: toBay,
      // How the phone layout sizes the room: its width for its height, and where the keeper stands.
      shape: function () { var el = made[keeperBay().id]; return { ratio: (total || 1200) / H, keeper: el && total ? (el._at + el._w / 2) / total : .5 }; },
      destroy: function () {
        dead = true; if (live) live.destroy(); if (ro) ro.disconnect(); clearTimeout(veil); clearTimeout(sayT); clearTimeout(askT); clearTimeout(sizeT);
        document.removeEventListener('keydown', onKey); if (outer) outer.removeEventListener('scroll', onScroll);
        if (drag) onUp({ type: 'pointercancel' });
        host.innerHTML = '';
      }
    };
  }

  function render(host, model, hooks) {
    if (!document.getElementById('srl-style')) { var st = document.createElement('style'); st.id = 'srl-style'; st.textContent = CSS; document.head.appendChild(st); counter().injectStyle(); }
    if (host._long) host._long.update(model); else host._long = Long(host, model, hooks || {});
    return host._long;
  }
  function call(host, fn, a) { var c = host && host._long; return c ? c[fn](a) : false; }
  window.ShopRoomLong = {
    render: render, normalise: normalise, usual: usual, stock: stock, themeOf: themeOf, placeProps: placeProps, thumb: thumb,
    options: { kinds: KINDS, floors: FLOORS, airs: AIRS, life: LIFE, places: PLACES, weathers: WEATHERS, hours: HOURS, own: OWN, maxBays: MAX_BAYS, maxProps: MAX_PROPS, cap: CAP, capOf: capOf },
    sync: function (host, model) { call(host, 'update', model); },
    escape: function (host) { return !!call(host, 'escape'); },
    pause: function (host, on) { call(host, 'pause', on); },
    bought: function (host, n) { call(host, 'bought', n); },
    refit: function (host) { call(host, 'refit'); }, act: function (host, b) { call(host, 'act', b); }, turn: function (host) { call(host, 'turn'); },
    toBay: function (host, id) { call(host, 'toBay', id); },
    shape: function (host) { return call(host, 'shape') || null; },
    destroy: function (host) { if (host && host._long) { host._long.destroy(); delete host._long; } }
  };
})();
