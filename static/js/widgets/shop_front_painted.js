/**
 * shop_front_painted.js: draws a shop's painted building for the Shops street.
 *
 * A building is a grid: a row of squares at street level, up to three floors
 * above, a roof, and what stands on it. Each square is one painted picture
 * from static/img/shop/front. Beside each picture lies its mask, whose red
 * says where the woodwork is painted, green where there is plaster, and blue
 * where there is glass, so one picture serves every colour, lit or dark, open
 * or shut. Only the pictures the street in view needs are read.
 *
 * The choices must match internal/plugins/armory/shop_front_building.go. A
 * front saved before painted buildings existed, or never dressed, gets one
 * worked out from its own settings (usual), so no shop loses its colours.
 */
(function () {
  'use strict';
  var STREET = { g_bottles: 'Bottle window', g_curios: 'Curio window', g_maps: 'Map window', g_arms: 'Armour window', g_bread: 'Bread window', g_tools: 'Tool window', g_doorplain: 'Plank door', g_doorgreen: 'Arched door', g_doorblue: 'Panel door', g_armsdoor: 'Studded door', g_forge: 'Double doors', w_plaster: 'Plaster wall', w_brick: 'Brick wall', w_stone: 'Stone wall' };
  var UPPER = { u_timber: 'Low timber', u_timberlow: 'Tall timber', u_ochre: 'Wide window', u_white: 'Leaded window', u_bars: 'Barred window', u_slit: 'Stone slit', u_round: 'Round window', w_plaster: 'Plaster wall', w_brick: 'Brick wall', w_stone: 'Stone wall' };
  var ROOF = { r_slate: 'Slate', r_battle: 'Battlements', '': 'Flat' }, TOP = { '': 'Nothing', r_gable: 'Pointed gable', r_step: 'Stepped gable', r_turret: 'Turret', x_chimney: 'Chimney' };
  var MAX = { bays: 5, floors: 3 };
  // Whole buildings to start from. words picks the one a new shop gets from its name.
  var SETS = [
    { id: 'apothecary', ware: 'bottle', name: 'Apothecary', words: /apoth|potion|herb|heal|flask|elixir|alchem|remed|physic/i, b: { street: ['g_bottles', 'g_doorplain'], upper: [['u_timberlow', 'u_timberlow'], ['u_timber', 'u_timber']], roof: 'r_slate', top: ['x_chimney', ''] } },
    { id: 'smithy', ware: 'hammer', name: 'Smithy', words: /smith|forge|anvil|hammer|iron|steel|tool|metal/i, b: { street: ['g_forge', 'g_tools', 'w_brick'], upper: [['u_bars', 'u_bars', 'u_bars']], roof: 'r_slate', top: ['x_chimney', '', 'r_step'] } },
    { id: 'bakery', ware: 'bread', name: 'Bakery', words: /bak|bread|crust|pie|cake|tavern|inn|food|grocer|butcher|cook/i, awning: '#8a3a30', b: { street: ['w_plaster', 'g_bread', 'g_doorplain'], upper: [['u_ochre', 'u_ochre', 'u_ochre']], roof: 'r_slate', top: ['x_chimney', '', ''] } },
    { id: 'maps', ware: 'scroll', name: 'Map seller', words: /map|book|scroll|ink|quill|vellum|library|chart|scribe|paper/i, b: { street: ['g_maps', 'g_doorblue'], upper: [['u_white', 'u_white']], roof: 'r_slate', top: ['r_gable', ''] } },
    { id: 'armourer', ware: 'shield', name: 'Armourer', words: /arm|sword|blade|shield|bastion|weapon|bow|fletch|guard/i, b: { street: ['g_armsdoor', 'g_arms'], upper: [['u_slit', 'u_slit']], roof: 'r_battle', top: ['', ''] } },
    { id: 'curios', ware: 'gem', name: 'Curios', words: /curio|odd|magic|arcane|wand|jewel|gem|trinket|antique/i, b: { street: ['g_curios', 'g_doorgreen'], upper: [['u_round', 'u_timberlow']], roof: 'r_slate', top: ['', 'r_turret'] } }
  ];
  var WARE_SET = { bottle: 'apothecary', herb: 'apothecary', sword: 'armourer', shield: 'armourer', scroll: 'maps', gem: 'curios', bread: 'bakery', hammer: 'smithy' };
  // The front every undressed shop is served with (DefaultShopFront); its colours are nobody's choice.
  var PLAIN = '#d7b98f';
  var HEX = /^#[0-9a-f]{6}$/;
  // One square's size and the board the name hangs on, in the drawing's own units.
  var U = { w: 236, g: 236, u: 158, sign: 44, side: 34 }, HIGH = { r_gable: 168, r_step: 176, r_turret: 236, x_chimney: 170 };

  function has(o, k) { return Object.prototype.hasOwnProperty.call(o, k); }
  function copy(o) { return JSON.parse(JSON.stringify(o)); }
  function col(v) { v = String(v || '').toLowerCase(); return HEX.test(v) ? v : ''; }
  function setOf(id) { return SETS.filter(function (s) { return s.id === id; })[0]; }
  function seed(t) { var h = 7, i; t = String(t || ''); for (i = 0; i < t.length; i++) h = (h * 31 + t.charCodeAt(i)) | 0; return Math.abs(h); }

  /* A saved building through the server's own rules, so an odd value never
     reaches the drawing; null when it is not one. */
  function clean(b) {
    if (!b || typeof b !== 'object' || !Array.isArray(b.street) || !b.street.length) return null;
    var n = Math.min(MAX.bays, b.street.length), i, out = { street: [], upper: [], roof: has(ROOF, b.roof) ? b.roof : 'r_slate', top: [] };
    for (i = 0; i < n; i++) { out.street.push(has(STREET, b.street[i]) ? b.street[i] : 'w_plaster'); out.top.push(has(TOP, (b.top || [])[i]) ? b.top[i] : ''); }
    (Array.isArray(b.upper) ? b.upper : []).slice(0, MAX.floors).forEach(function (f) { out.upper.push(out.street.map(function (_, j) { return has(UPPER, (f || [])[j]) ? f[j] : 'w_plaster'; })); });
    if (col(b.paint)) out.paint = col(b.paint);
    if (col(b.wall)) out.wall = col(b.wall);
    var own = {}; Object.keys(b.own || {}).forEach(function (k) {
      var o = b.own[k] || {}, v = {}; if (!/^(g[0-4]|u[0-2]-[0-4]|t[0-4])$/.test(k)) return;
      if (col(o.paint)) v.paint = col(o.paint); if (col(o.wall)) v.wall = col(o.wall); if (Object.keys(v).length) own[k] = v;
    });
    if (Object.keys(own).length) out.own = own;
    if (b.noSign) out.noSign = true;
    return out;
  }
  /* The building a front without one gets: by the first ware in its window or
     its name, else one of them by its name, so a street is never one house
     over and over. Colours its owner chose carry over. */
  function usual(front, name) { return copy(startOf(front, name).b); }
  /* The whole front to draw: checked, with a building. A shop nobody has
     dressed also takes its building's own awning and sign picture. */
  function ready(front, name) {
    var f = window.ChronicleStorefront.clean(front), s; if (f.building) return f;
    s = startOf(front, name); f.building = copy(s.b); if (s.dressed) return f;
    f.awning = s.awning ? 'plain' : 'none'; f.awningColour = s.awning || ''; f.icon = s.ware; f.trim = ''; return f;
  }
  function startOf(front, name) {
    front = front || {}; name = String(front.words || name || front.name || '');
    var dressed = front.colour && front.colour !== PLAIN, s = SETS.filter(function (x) { return x.words.test(name); })[0];
    if (!s && dressed && (front.wares || []).length) s = setOf(WARE_SET[front.wares[0]]);
    s = s || SETS[seed(name) % SETS.length];
    var b = copy(s.b);
    if (dressed) { b.wall = col(front.colour); if (front.trim) b.paint = col(front.trim); if (front.style === 'stone') b.street = b.street.map(function (k) { return k === 'w_plaster' ? 'w_stone' : k; }); }
    return { b: b, dressed: !!dressed, awning: s.awning, ware: s.ware };
  }

  // ---- Pictures ----
  var PICS = {}, waiting = [];
  function pic(n) {
    var p = PICS[n]; if (p) return p.done ? p.im : undefined;
    p = PICS[n] = { im: new Image(), done: false };
    p.im.onload = function () { p.done = true; wake(); };
    // A picture that can't be read leaves its square a plain wall rather than holding up the street.
    p.im.onerror = function () { p.done = true; p.im = null; wake(); };
    p.im.src = window.ShopFrontPainted.base + n + '.webp';
    return undefined;
  }
  function wake() { waiting = waiting.filter(function (f) { return !f(); }); }
  // Runs draw once every named picture has been read.
  function when(names, draw) {
    function go() { var wait = names.filter(function (n) { return (n.indexOf('ware:') ? pic(n) : glyph(n.slice(5))) === undefined; }); if (wait.length) return false; draw(); return true; }
    if (!go()) waiting.push(go);
  }
  function rgb(h) { return [1, 3, 5].map(function (i) { return parseInt(h.slice(i, i + 2), 16); }); }
  var DYED = {}, dyed = 0;
  /* One picture in the chosen colours. glass is what its windows show: 'lit',
     'dark', or a colour drawn across them (curtains). */
  function piece(n, paint, wall, glass) {
    var key = [n, paint, wall, glass].join(), im = pic(n), m = pic(n + '_m'); if (DYED[key]) return DYED[key]; if (!im) return null;
    var c = document.createElement('canvas'), w = c.width = im.naturalWidth, h = c.height = im.naturalHeight, x = c.getContext('2d', { willReadFrequently: true }); x.drawImage(im, 0, 0);
    var d = x.getImageData(0, 0, w, h), p = d.data, q = null, i, j, v, l, a, b, g, k, P = paint && rgb(paint), W = wall && rgb(wall), pale = n === 'g_bread' || n === 'x_awning', C = HEX.test(glass) && rgb(glass), LIT = [255, 172, 86];
    if (m) { var y = document.createElement('canvas'); y.width = w; y.height = h; y = y.getContext('2d', { willReadFrequently: true }); y.drawImage(m, 0, 0, w, h); q = y.getImageData(0, 0, w, h).data; }
    for (i = 0; i < p.length; i += 4) {
      for (j = 0; j < 3; j++) p[i + j] = Math.min(255, p[i + j] * 1.28);
      if (!q) continue;
      l = (p[i] * .3 + p[i + 1] * .59 + p[i + 2] * .11) / 255; a = P ? q[i] / 255 : 0; b = W ? q[i + 1] / 255 : 0; g = q[i + 2] / 255; k = i / 4 % w / w;
      if (!(a || b || g)) continue;
      for (j = 0; j < 3; j++) {
        v = p[i + j];
        if (a) v += (P[j] * Math.min(1.5, l * (pale ? 2.4 : 3)) - v) * a;
        if (b) v += (W[j] * Math.min(1.25, l * 1.55) - v) * b;
        if (g) {
          if (glass === 'lit') v += (LIT[j] * Math.min(1.1, .16 + l * 5.2) * (.72 + .38 * Math.sin(k * 3.14)) - v) * g * .86;
          // Curtains hang in folds and still catch a little of the street's light.
          else if (C) v += (C[j] * (.5 + .22 * Math.sin(k * 60) + l * .5) - v) * g * .92;
          else v += (v * .45 - v) * g;
        }
        p[i + j] = v;
      }
    }
    x.putImageData(d, 0, 0); if (++dyed > 200) { DYED = {}; dyed = 0; } DYED[key] = c; return c;
  }

  // ---- The building ----
  function headroom(b) { return Math.max.apply(null, [b.roof ? 92 : 24].concat(b.top.map(function (t) { return HIGH[t] || 0; }))); }
  // How big a building is, so the street can lay out its lots before anything is drawn.
  function size(b) { return { w: b.street.length * U.w + U.side * 2, h: headroom(b) + b.upper.length * U.u + U.sign + U.g + 6 }; }
  function selling(k) { return /^g_(?!door|armsdoor|forge)/.test(k); }
  // The light a place or an hour throws over the stone.
  var CAST = { far: ['#3a6a52', .22], sea: ['#1c6a78', .42], fey: ['#5a4a90', .2], burning: ['#a03a14', .26], astral: ['#4a3a9a', .26], shadow: ['#0c0e14', .4], clock: ['#a07a40', .2], day: ['#e8ecee', .1], dusk: ['#a8607a', .08], night: ['#101a3c', .3] };
  /* Draws front f into canvas cv. o: name, shut (its closed look), place, hour,
     weather, mark (a square to ring). Returns where each square is, in shares
     of the canvas, and where smoke rises. */
  function paint(cv, f, o) {
    var b = f.building, s = size(b), x = cv.getContext('2d'), z = cv.width / s.w, n = b.street.length, bw = n * U.w, X0 = U.side, G = s.h, hits = [], smoke = [], y, i, r;
    var shut = !!o.shut, look = shut ? f.closed || 'shutters' : '', lit = !shut && f.lamp !== false;
    var glass = lit ? 'lit' : look === 'curtains' ? col(f.curtainColour) || '#6d2338' : 'dark';
    x.setTransform(z, 0, 0, z, 0, 0); x.clearRect(0, 0, s.w, s.h); x.imageSmoothingQuality = 'high';
    function own(id) { return Object.assign({ paint: b.paint || '', wall: b.wall || '' }, (b.own || {})[id]); }
    function part(k, id, g) { var q = own(id); return piece(k, q.paint, q.wall, g); }
    function wall(im, X, Y, w, h) {
      var tw = 208, th = 160, a = Math.floor((X - X0) / tw), c, y0 = Math.floor((Y - G) / th); x.save(); x.beginPath(); x.rect(X, Y, w, h); x.clip();
      // Laid from one corner of the building, so the courses run on from square to square.
      for (; X0 + a * tw < X + w; a++) for (c = y0; G + c * th < Y + h; c++) x.drawImage(im, X0 + a * tw, G + c * th, tw + .5, th + .5);
      x.restore();
    }
    function put(k, id, X, Y, w, h, g) {
      var im = part(k, id, g); if (!im) { x.fillStyle = '#4a4440'; x.fillRect(X, Y, w, h); } else if (k.charAt(0) === 'w') wall(im, X, Y, w, h); else x.drawImage(im, X, Y, w, h);
      hits.push([id, X / s.w, Y / s.h, w / s.w, h / s.h]);
    }
    var plank = pic('x_sign');
    function beam(X, Y, w, h, up) {
      if (plank) { x.save(); x.translate(X, Y); if (up) { x.rotate(Math.PI / 2); x.drawImage(plank, 60, 24, 400, 30, 0, -w, h, w); } else x.drawImage(plank, 60, 24, 400, 30, 0, 0, w, h); x.restore(); }
      x.fillStyle = 'rgba(8,8,10,.55)'; x.fillRect(X, Y, w, h);
    }
    y = G - U.g; b.street.forEach(function (k, j) { put(k, 'g' + j, X0 + j * U.w, y, U.w, U.g, glass); });
    y -= U.sign; beam(X0 - 5, y, bw + 10, U.sign); var top = y;
    b.upper.forEach(function (fl, u) {
      y -= U.u; fl.forEach(function (k, j) { put(k, 'u' + u + '-' + j, X0 + j * U.w, y, U.w, U.u, glass === 'lit' && !((j * 3 + u) % 3) ? 'dark' : glass); });
      if (u) beam(X0 - 3, y + U.u - 5, bw + 6, 10);
    });
    for (i = 0; i <= n; i++) beam(X0 + i * U.w - 8, y, 16, G - y, true);
    var eave = y;
    if (!b.roof) beam(X0 - 8, eave - 22, bw + 16, 24);
    else if ((r = pic(b.roof))) {
      var h = b.roof === 'r_battle' ? 66 : 92, tw = 330, a = b.roof === 'r_slate' ? 34 : 8; r = piece(b.roof, '', '', 'dark');
      x.save(); x.beginPath(); x.moveTo(X0 - 14, eave + 4); x.lineTo(X0 - 14 + a, eave - h); x.lineTo(X0 + bw + 14 - a, eave - h); x.lineTo(X0 + bw + 14, eave + 4); x.clip();
      if (b.roof === 'r_slate') for (i = 0; i * 304 < bw + 28; i++) x.drawImage(r, X0 - 14 + i * 304, eave - h, 304.5, 133);
      else for (i = 0; i * tw < bw + 28; i++) { x.save(); x.translate(X0 - 14 + i * tw + (i % 2 ? tw : 0), eave - h); x.scale(i % 2 ? -1 : 1, 1); x.drawImage(r, 0, 0, tw + .5, h + 6); x.restore(); }
      x.restore();
    }
    b.top.forEach(function (k, j) {
      var X = X0 + (j + .5) * U.w, q = { r_gable: [236, 168, 0], r_step: [236, 176, 2], r_turret: [118, 236, 0], x_chimney: [66, 100, -70] }[k], im = q && part(k, 't' + j, glass);
      hits.push(['t' + j, (X - U.w / 2) / s.w, 0, U.w / s.w, Math.max(0, eave - 4) / s.h]); if (!im) return;
      if (k === 'x_chimney') smoke.push([(X + 40) / s.w, (eave - 172) / s.h]);
      x.drawImage(im, X - q[0] / 2 + (k === 'x_chimney' ? 40 : 0), eave - q[1] + q[2] + 4, q[0], q[1]);
    });
    // The hour and the place colour the whole front; snow lies along the roof.
    x.save(); x.globalCompositeOperation = 'source-atop'; r = CAST[o.place] || CAST[o.hour] || CAST.dusk; x.globalAlpha = r[1]; x.fillStyle = r[0]; x.fillRect(0, 0, s.w, G);
    if (o.weather === 'snow' && b.roof) {
      x.beginPath(); x.moveTo(X0 - 14, eave + 4); for (i = 0; i <= 24; i++) x.lineTo(X0 - 14 + i * (bw + 28) / 24, eave - 10 - 12 * Math.abs(Math.sin(i * 1.9))); x.lineTo(X0 + bw + 14, eave - 120); x.lineTo(X0 - 14, eave - 120);
      x.globalAlpha = .6; x.fillStyle = o.hour === 'night' ? '#8a98ba' : '#e2e8f0'; x.fill();
    }
    x.restore();
    r = x.createLinearGradient(0, eave, 0, eave + 34); r.addColorStop(0, 'rgba(0,0,0,.55)'); r.addColorStop(1, 'rgba(0,0,0,0)'); x.fillStyle = r; x.fillRect(X0, eave + 3, bw, 34);
    if (shut) closedLook(x, f, b, look, X0, G);
    if (f.awning && f.awning !== 'none') b.street.forEach(function (k, j) {
      if (!selling(k)) return; var X = X0 + j * U.w - 6, w = U.w + 12, im = piece('x_awning', col(f.awningColour) || '#8a3a30', '', 'dark'), t, q; if (!im) return;
      x.fillStyle = 'rgba(0,0,0,.35)'; x.fillRect(X + 14, G - U.g + 40, w - 28, 16); x.drawImage(im, X, G - U.g - 6, w, 52);
      // Stripes are the same cloth undyed, cut into it.
      if (f.awning === 'stripe' && (q = piece('x_awning', '#e6dcc4', '', 'dark'))) for (t = 0; t < 9; t += 2) x.drawImage(q, t * q.width / 9, 0, q.width / 9, q.height, X + t * w / 9, G - U.g - 6, w / 9, 52);
    });
    if (!b.noSign && plank) sign();
    function sign() {
      var sw = Math.min(bw - 24, 430), sx = X0 + (bw - sw) / 2, words = String(f.words || o.name || ''), fs = 32, kind = SIGN[f.sign] || 'board', cloth = col(f.trim) || '#7a1f2b';
      if (kind === 'banner') { x.fillStyle = cloth; x.beginPath(); x.moveTo(sx, top - 4); x.lineTo(sx + sw, top - 4); x.lineTo(sx + sw - 16, top + 20); x.lineTo(sx + sw, top + 46); x.lineTo(sx, top + 46); x.lineTo(sx + 16, top + 20); x.fill(); r = x.createLinearGradient(0, top - 4, 0, top + 46); r.addColorStop(0, 'rgba(255,255,255,.14)'); r.addColorStop(1, 'rgba(0,0,0,.4)'); x.fillStyle = r; x.fill(); }
      else if (kind !== 'letters') x.drawImage(plank, sx, top - 6, sw, U.sign + 8);
      if (kind === 'hang' && f.icon) hanging(X0 + bw - 6, top + 40);
      x.fillStyle = kind === 'letters' ? '#f0cf7a' : '#e2c896'; x.textAlign = 'center'; x.textBaseline = 'middle';
      do { x.font = fs + 'px "IM Fell English",Georgia,serif'; fs -= 2; } while (fs > 12 && x.measureText(words).width > sw - 44);
      while (words.length > 4 && x.measureText(words).width > sw - 36) words = words.replace(/\u2026$/, '').slice(0, -1) + '\u2026';
      x.shadowColor = '#000'; x.shadowBlur = 3; x.fillText(words, X0 + bw / 2, top + U.sign / 2 - 1); x.shadowBlur = 0;
    }
    // A small board on an iron arm at the corner, with the trade's picture on it.
    function hanging(X, Y) {
      var im = glyph(f.icon); x.fillStyle = '#17110c'; x.fillRect(X - 74, Y, 78, 5); x.fillRect(X - 64, Y, 3, 16); x.fillRect(X - 14, Y, 3, 16);
      x.drawImage(plank, 60, 20, 200, 44, X - 74, Y + 14, 72, 66); x.strokeStyle = '#120c07'; x.lineWidth = 3; x.strokeRect(X - 74, Y + 14, 72, 66); if (im) x.drawImage(im, X - 68, Y + 17, 60, 60);
    }
    if (o.mark) hits.forEach(function (q) { if (q[0] !== o.mark) return; x.strokeStyle = '#7fd6df'; x.lineWidth = 5; x.strokeRect(q[1] * s.w + 3, Math.max(3, q[2] * s.h + 3), q[3] * s.w - 6, q[4] * s.h - 6); });
    return { hits: hits, smoke: smoke, lit: lit ? b.street.map(selling) : [] };
  }
  // What a shut shop puts over its windows, and the note on its board.
  function closedLook(x, f, b, look, X0, G) {
    b.street.forEach(function (k, j) {
      if (!selling(k)) return; var X = X0 + j * U.w + 26, Y = G - U.g + 58, w = U.w - 52, h = 120, i, c;
      if (look === 'shutters') {
        c = col(f.shutterColour) || '#5b6b5a'; x.fillStyle = 'rgba(0,0,0,.5)'; x.fillRect(X - 4, Y - 4, w + 8, h + 10);
        for (i = 0; i < 2; i++) {
          var L = X + i * w / 2 + 1, lw = w / 2 - 2; x.fillStyle = c; x.fillRect(L, Y, lw, h);
          for (var q = 0; q < 11; q++) { x.fillStyle = 'rgba(0,0,0,.42)'; x.fillRect(L + 9, Y + 9 + q * 9.4, lw - 18, 4); x.fillStyle = 'rgba(255,255,255,.1)'; x.fillRect(L + 9, Y + 13 + q * 9.4, lw - 18, 1.5); }
          x.strokeStyle = 'rgba(0,0,0,.6)'; x.lineWidth = 2; x.strokeRect(L, Y, lw, h);
        }
      } else if (look === 'boards') [[-.12, 20], [.09, 58], [-.05, 96]].forEach(function (q) {
        var p = pic('x_sign'); x.save(); x.translate(X + w / 2, Y + q[1]); x.rotate(q[0]); x.fillStyle = 'rgba(0,0,0,.5)'; x.fillRect(-w / 2 - 14, -6, w + 28, 24); if (p) x.drawImage(p, 40, 20, 440, 40, -w / 2 - 14, -11, w + 28, 22); x.restore();
      });
    });
    if (look !== 'board') return;
    var at = b.street.map(function (k, j) { return /door|forge/.test(k) ? j : -1; }).filter(function (j) { return j >= 0; })[0], cx = X0 + ((at === undefined ? 0 : at) + .5) * U.w, note = f.closedNote || 'Closed', p = pic('x_sign'), fs = 26;
    x.strokeStyle = '#1a120a'; x.lineWidth = 2; x.beginPath(); x.moveTo(cx - 60, G - 132); x.lineTo(cx, G - 160); x.lineTo(cx + 60, G - 132); x.stroke();
    if (p) x.drawImage(p, cx - 88, G - 134, 176, 40); x.fillStyle = '#e8dcc0'; x.textAlign = 'center'; x.textBaseline = 'middle';
    do { x.font = fs + 'px "IM Fell English",Georgia,serif'; fs -= 1; } while (fs > 9 && x.measureText(note).width > 158); x.fillText(note, cx, G - 114);
  }
  // How each sign a front can have is hung here; the ones made for the drawn fronts take their nearest.
  var SIGN = { hang: 'hang', trade: 'hang', board: 'board', carved: 'board', banner: 'banner', lettered: 'letters', window: 'letters' };
  // The trade's picture for a hanging sign, drawn by the storefront.
  function glyph(k) {
    var S = window.ChronicleStorefront, n = 'ware:' + k; if (!S || !S.ware || !S.ware(k)) return null; if (PICS[n]) return PICS[n].done ? PICS[n].im : undefined;
    var p = PICS[n] = { im: new Image(), done: false }; p.im.onload = p.im.onerror = function () { p.done = true; wake(); };
    p.im.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" width="120" height="120" viewBox="-22 -36 44 44"><g fill="#e2c896" color="#e2c896">' + S.ware(k) + '</g></svg>'); return undefined;
  }
  // Every picture a front is made of.
  function needs(b) {
    var n = { x_sign: 1, x_sign_m: 1, x_awning: 1, x_awning_m: 1 };
    [].concat(b.street, [].concat.apply([], b.upper), b.top, [b.roof]).forEach(function (k) { if (k) { n[k] = 1; n[k + '_m'] = 1; } });
    return Object.keys(n);
  }
  /* Draws front f (with a building) into canvas cv as soon as its pictures are
     there, then calls done with paint's answer. */
  function draw(cv, f, o, done) {
    var turn = cv._turn = (cv._turn || 0) + 1, fonts = document.fonts && document.fonts.load ? document.fonts.load('30px "IM Fell English"').catch(function () {}) : Promise.resolve();
    fonts.then(function () { when(needs(f.building).concat(f.icon ? ['ware:' + f.icon] : []), function () { if (cv._turn === turn) { var r = paint(cv, f, o || {}); if (done) done(r); } }); });
  }

  window.ShopFrontPainted = {
    base: '/static/img/shop/front/', clean: clean, usual: usual, ready: ready, size: size, draw: draw, SETS: SETS, MAX: MAX,
    LISTS: { street: STREET, upper: UPPER, roof: ROOF, top: TOP }
  };
})();
