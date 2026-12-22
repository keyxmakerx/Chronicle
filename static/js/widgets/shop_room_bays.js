/**
 * shop_room_bays.js: the builder for the long shop room, for the shop's owner
 * in the room's Arrange panel (the "Bays" section, shown while the long room
 * is the look). It edits the `bays` field of the room layout: which bays
 * stand in which order, what each one holds, and what lies outside.
 *
 * What the whole room shares (its shape, colours, light, the owner's picture)
 * stays with the counter room builder (shop_room_builder.js); a bay follows
 * that until the owner sets a part for that bay alone. The widget hands over
 * an api:
 *   bays()        the bays in force: the saved ones, else the usual ones
 *   custom()      whether the owner has saved bays of their own
 *   set(bays, soft)  draw and keep them, or null for the usual ones; soft waits, for colour pickers
 *   theme()       the room's counter theme, normalised
 *   its()         the goods, icons() the ware drawings, image() the shop's picture
 *   show(id)      mark a bay in the room and walk to it
 * Players never load this file's UI; the choices come from ShopRoomLong.options.
 */
(function () {
  'use strict';
  var L = null, C = null, cur = null, picked = 0, prop = '', past = [], openGroups = {}, armed = 0;
  // The parts a bay may set for itself, and the bays each shows in.
  var PARTS = [['shape', 'Back wall'], ['wall', 'Surface'], ['display', 'Display', 'shelves'], ['counter', 'Counter', 'keeper'], ['opening', 'Opening', 'window'], ['scene', 'Drawn view', 'window'], ['light', 'Light']];
  var COLS = [['wood', 'Wood'], ['trim', 'Trim'], ['cloth', 'Cloth', 'keeper'], ['accent', 'Accent', 'keeper']];
  var FLOOR = { boards: 'Boards', flagstones: 'Flagstones', earth: 'Packed earth' };
  var CSS = [
    '.srb{display:grid;gap:12px}.srb[hidden]{display:none}.srb p{margin:0}',
    '.srb-strip{display:flex;flex-wrap:wrap;gap:6px;list-style:none;margin:0;padding:0}',
    '.srb-strip button{display:inline-flex;align-items:center;gap:6px;min-height:36px;padding:0 10px;border:1px solid var(--color-border,#e5e7eb);border-radius:8px;background:var(--color-card-bg,#fff);color:var(--color-text-body,#374151);font:inherit;font-size:.78rem;cursor:grab}',
    '.srb-strip small{color:var(--color-text-secondary,#6b7280);font-variant-numeric:tabular-nums}',
    '.srb-strip button[aria-pressed=true]{border-color:var(--shr-acc);box-shadow:inset 0 0 0 1px var(--shr-acc);color:var(--color-text-primary,#111827);font-weight:600}',
    '.srb-strip li.into button{box-shadow:-4px 0 0 var(--shr-acc)}',
    '.srb-row{display:flex;flex-wrap:wrap;gap:4px 14px;align-items:center}.srb .shr-link{min-height:32px}.srb .shr-link:disabled{opacity:.45;cursor:default}',
    '.srb-bay{display:grid;gap:10px;padding-top:10px;border-top:1px solid var(--color-border,#e5e7eb)}.srb-bay h4{margin:0;font-size:.92rem;font-weight:600;color:var(--color-text-primary,#111827)}',
    '.srb details{border-top:1px solid var(--color-border,#e5e7eb);padding-top:4px}.srb summary{cursor:pointer;min-height:32px;display:flex;align-items:center;gap:8px;font-size:.8rem;font-weight:600;color:var(--color-text-body,#374151)}.srb summary small{font-weight:400;color:var(--color-text-secondary,#6b7280)}',
    '.srb details>*+*{margin-top:8px}',
    '.srb-check{display:grid;grid-template-columns:1fr 1fr;gap:2px 8px}.srb-check label,.srb-one{display:flex;gap:6px;align-items:center;min-height:32px;font-size:.8rem;color:var(--color-text-body,#374151)}',
    '.srb-things{list-style:none;margin:0;padding:0}.srb-things li{display:grid;gap:4px;padding:6px 0;border-top:1px solid var(--color-border,#e5e7eb);font-size:.8rem;color:var(--color-text-body,#374151)}.srb-things li:first-child{border-top:0}',
    '.srb-things .srb-row{justify-content:space-between}',
    '.srb-col{display:flex;align-items:center;gap:8px;font-size:.8rem;color:var(--color-text-body,#374151)}.srb-col>span{flex:1}.srb-col input{width:34px;height:30px;padding:0;border:1px solid var(--color-input-border,#d1d5db);border-radius:6px;background:none;cursor:pointer}',
    '.srb button:focus-visible,.srb select:focus-visible,.srb input:focus-visible,.srb summary:focus-visible{outline:2px solid var(--shr-acc);outline-offset:2px}',
    '@media (pointer:coarse){.srb-strip button,.srb .shr-link,.srb summary,.srb-check label,.srb-one{min-height:44px}}'
  ].join('\n');

  function esc(t) { return window.Chronicle.escapeHtml(String(t == null ? '' : t)); }
  function copy(o) { return JSON.parse(JSON.stringify(o)); }
  function nice(v) { v = String(v).replace(/-/g, ' '); return v.charAt(0).toUpperCase() + v.slice(1); }
  function lbl(group, v) { var B = window.ShopRoomBuilder; return B && B.label ? B.label(group, v) : nice(v); }
  function all(sel) { return Array.prototype.slice.call(cur.box.querySelectorAll(sel)); }
  function bayIn(r, id) { return r.list.filter(function (b) { return b.id === id; })[0]; }
  function room() { return cur.api.bays(); }
  function say(t) { var e = cur && cur.box.querySelector('[data-b-say]'); if (e) e.textContent = t || ''; }

  /* ---- Changing the room ---- */
  // A run of the same soft change (a colour being dragged) is one step to undo.
  var softKey = '';
  function change(fn, words, soft) {
    var r = room(), was = cur.api.custom() ? copy(r) : null;
    r = copy(r); if (fn(r) === false) return;
    if (!soft || soft !== softKey) { past.push(was); if (past.length > 40) past.shift(); }
    softKey = soft || '';
    cur.api.set(L.normalise(r), !!soft);
    if (!soft) draw(); else sync();
    say(words ? words + ' Save room to keep it.' : '');
  }
  function here(fn, words, soft) { change(function (r) { var b = bayIn(r, picked); return b ? fn(b, r) : false; }, words, soft); }
  function add(kind, at) {
    var id = 0;
    change(function (r) {
      if (r.list.length >= L.options.maxBays) return false;
      r.list.forEach(function (b) { id = Math.max(id, b.id); }); id++;
      r.list.splice(at, 0, { id: id, kind: kind }); picked = id; prop = '';
    }, 'Added: ' + L.options.kinds[kind].toLowerCase() + '.');
    if (id) cur.api.show(id);
  }
  function move(id, to) {
    var name = '';
    change(function (r) {
      var i = r.list.map(function (b) { return b.id; }).indexOf(id); if (i < 0) return false;
      to = Math.max(0, Math.min(r.list.length - 1, to)); if (to === i) return false;
      var b = r.list.splice(i, 1)[0]; r.list.splice(to, 0, b); name = L.options.kinds[b.kind]; picked = id;
    }, 'Moved.');
    if (name) { cur.api.show(id); say(name + ' is now number ' + (to + 1) + '. Save room to keep it.'); }
  }
  // The keeper is where players buy and a door is how they leave, so the room always has one of each.
  function needed(r, b) { return b.kind === 'keeper' || (b.kind === 'door' && r.list.filter(function (x) { return x.kind === 'door'; }).length < 2); }
  function setProp(p, on) {
    here(function (b) {
      b.props = b.props || []; var i = b.props.indexOf(p);
      if (on && i < 0) { if (b.props.length >= L.options.maxProps) { say('A bay holds up to ' + L.options.maxProps + ' things. Take one out first.'); return false; } b.props.push(p); prop = p; }
      else if (!on && i >= 0) { b.props.splice(i, 1); if (b.moves) delete b.moves[p]; if (prop === p) prop = ''; }
    }, lbl('prop', p) + (on ? ' added.' : ' taken out.'));
  }
  // Keeps a good in the bay being changed, wherever it was kept before; without one, lets it find its own place.
  function keep(g, on) {
    var it = cur.api.its().filter(function (x) { return String(x.id) === String(g); })[0];
    here(function (b, r) {
      if (on && (b.goods || []).length >= L.options.capOf(b.kind)) { say('This bay is full. Let one of its goods go first.'); return false; }
      r.list.forEach(function (x) { if (x.goods) x.goods = x.goods.filter(function (k) { return k !== String(g); }); });
      if (on) b.goods = (b.goods || []).concat(String(g));
    }, (it ? it.n : 'It') + (on ? ' stays in this bay.' : ' finds its own place again.'));
  }
  function setMove(id, p, v, soft) {
    picked = id; prop = p;
    here(function (b) { b.moves = b.moves || {}; b.moves[p] = v; }, soft ? '' : lbl('prop', p) + ' moved.', soft ? 'size:' + id + p : '');
  }

  /* ---- The controls ---- */
  function select(attr, label, list, now) {
    return '<label class="shr-field"><span>' + label + '</span><select ' + attr + '>' + list.map(function (o) { return '<option value="' + esc(o[0]) + '"' + (o[0] === now ? ' selected' : '') + '>' + esc(o[1]) + '</option>'; }).join('') + '</select></label>';
  }
  function pairs(o) { return Object.keys(o).map(function (k) { return [k, o[k]]; }); }
  function fold(id, title, sum, body) { return '<details data-b-fold="' + id + '"' + (openGroups[id] ? ' open' : '') + '><summary>' + title + (sum ? '<small>' + esc(sum) + '</small>' : '') + '</summary>' + body + '</details>'; }
  function link(act, label, off) { return '<button type="button" class="shr-link" data-b="' + act + '"' + (off ? ' disabled' : '') + '>' + label + '</button>'; }
  function fits(row, kind) { return !row[2] || row[2] === kind; }
  // A bay looks out through a door or a window, and everywhere when the room has no walls.
  function looksOut(b) { return b.kind === 'window' || !!C.drawBay({ kind: b.kind, theme: L.themeOf(b, cur.api.theme()), goods: [] }, cur.api.icons(), '').sky; }
  function propRow(b, p) {
    var m = (b.moves && b.moves[p]) || [0, 0, 1], moved = m[0] || m[1] || m[2] !== 1;
    return '<li><div class="srb-row"><span>' + esc(lbl('prop', p)) + '</span><span class="srb-row">' + (prop === p ? '' : link('size:' + p, 'Size')) + link('out:' + p, 'Take out') + '</span></div>' +
      (prop === p ? '<label class="shr-rng"><span>Size</span><input type="range" min="0.5" max="2" step="0.05" value="' + m[2] + '" data-b-size="' + p + '" aria-label="Size of the ' + esc(lbl('prop', p).toLowerCase()) + '"><output>' + Math.round(m[2] * 100) + '%</output></label>' + (moved ? link('home:' + p, 'Put it back where it was') : '') : '') + '</li>';
  }
  function bayHtml(r, b) {
    var O = C.options, K = L.options, i = r.list.indexOf(b), props = b.props || [], own = b.own || {}, life = b.life || [], n = Object.keys(own).length, t = cur.api.theme(), h = '';
    var kinds = pairs(K.kinds).filter(function (k) { return k[0] !== 'keeper'; });
    h += '<h4>' + (i + 1) + '. ' + K.kinds[b.kind] + '</h4><div class="srb-row">' + link('left', 'Move left', !i) + link('right', 'Move right', i === r.list.length - 1) + link('remove', 'Remove', needed(r, b)) + '</div>';
    if (b.kind !== 'keeper') h += select('data-b-kind', 'What stands here', kinds, b.kind) + (needed(r, b) ? '<p class="shr-note">The room keeps at least one door.</p>' : '');
    h += '<ul class="srb-things">' + props.map(function (p) { return propRow(b, p); }).join('') + '</ul>';
    if (props.length) h += '<p class="shr-note">Drag a thing in the room to move it, or press it and use the arrow keys.</p>';
    h += fold('props', 'Add things', props.length ? props.length + ' of ' + K.maxProps : '', '<div class="shr-cbtiles" role="group" aria-label="Things to add">' + O.floorProps.concat(O.props).map(function (p) {
      return '<button type="button" class="shr-cbtile" data-b-prop="' + p + '" aria-pressed="' + (props.indexOf(p) >= 0) + '"><img alt=""><span>' + esc(lbl('prop', p)) + '</span></button>'; }).join('') + '</div>');
    var cap = K.capOf(b.kind), its = cur.api.its();
    if (cap && its.length) {
      var kept = (b.goods || []).filter(function (g) { return its.some(function (x) { return String(x.id) === g; }); }), now = L.stock(r.list, its)[b.id] || [];
      h += fold('goods', 'Goods here', now.length + ' of ' + cap, '<ul class="srb-things">' + now.map(function (g) {
        var on = kept.indexOf(String(g.id)) >= 0; return '<li><div class="srb-row"><span>' + esc(g.n) + '</span>' + link((on ? 'free:' : 'keep:') + g.id, on ? 'Let it move' : 'Keep it here') + '</div></li>'; }).join('') + '</ul>' +
        select('data-b-good', 'Bring a good here', [['', 'Pick a good…']].concat(its.filter(function (g) { return !now.some(function (x) { return x.id === g.id; }); }).map(function (g) { return [String(g.id), g.n]; })), '') +
        '<p class="shr-note">Goods find their own places. One you keep here stays in this bay.</p>');
    }
    h += fold('own', 'This bay’s own look', n ? n + ' set' : 'Same as the room', PARTS.filter(function (p) { return fits(p, b.kind); }).map(function (p) {
      var now = t[K.own[p[0]]][p[0]] || O[K.own[p[0]]][p[0]][0];
      return select('data-b-own="' + p[0] + '"', p[1], [['', 'Same as the room (' + lbl(p[0], now).toLowerCase() + ')']].concat(O[K.own[p[0]]][p[0]].map(function (v) { return [v, lbl(p[0], v)]; })), own[p[0]] || '');
    }).join('') + COLS.filter(function (c) { return fits(c, b.kind); }).map(function (c) {
      return '<div class="srb-col"><span>' + c[1] + '</span>' + (own[c[0]] ? link('same:' + c[0], 'Same as the room') : '') + '<input type="color" data-b-col="' + c[0] + '" value="' + (own[c[0]] || t.theme[c[0]]) + '" aria-label="' + c[1] + ' colour of this bay"></div>';
    }).join('') + (n ? link('match', 'Match the room again') : ''));
    h += fold('life', 'Creatures', life.map(function (l) { return K.life[l]; }).join(', '), '<div class="srb-check">' + pairs(K.life).map(function (l) {
      return '<label><input type="checkbox" data-b-life="' + l[0] + '"' + (life.indexOf(l[0]) >= 0 ? ' checked' : '') + '><span>' + l[1] + '</span></label>'; }).join('') + '</div>');
    if (looksOut(b)) h += select('data-b-view', 'What this bay looks out on', [['', 'Same as the rest (' + K.places[r.world.place].toLowerCase() + ')']].concat(pairs(K.places)), b.view || '');
    return h;
  }
  function draw() {
    if (!cur || !cur.box.isConnected) return;
    var r = room(), K = L.options, b = bayIn(r, picked), w = r.world, a = document.activeElement, back = cur.box.contains(a) ? keyOf(a) : '', more = L.stock(r.list, cur.api.its()).more.length, full = r.list.length >= K.maxBays;
    if (!b) { b = r.list.filter(function (x) { return x.kind === 'keeper'; })[0]; picked = b.id; prop = ''; }
    if (prop && (b.props || []).indexOf(prop) < 0) prop = '';
    cur.box.innerHTML = '<p class="shr-note">The room is a row of bays. Press one here or in the room to change it. Drag them here to put them in another order.</p>' +
      '<ol class="srb-strip" aria-label="Bays, from left to right">' + r.list.map(function (x, i) {
        return '<li><button type="button" draggable="true" data-b-bay="' + x.id + '" aria-pressed="' + (x.id === picked) + '"><small>' + (i + 1) + '</small>' + K.kinds[x.kind] + '</button></li>'; }).join('') + '</ol>' +
      select('data-b-add' + (full ? ' disabled' : ''), 'Add a bay', [['', full ? 'The room is full' : 'After number ' + (r.list.indexOf(b) + 1) + '…']].concat(pairs(K.kinds).filter(function (k) { return k[0] !== 'keeper'; })), '') +
      (more ? '<p class="shr-note">' + more + (more === 1 ? ' good has' : ' goods have') + ' no place on the shelves.</p>' + link('shelve', 'Add shelves for ' + (more === 1 ? 'it' : 'them'), full) : '') +
      '<div class="srb-row">' + link('undo', 'Undo', !past.length) + link('usual', 'Back to the usual bays', !cur.api.custom()) + '</div>' +
      '<div class="srb-bay">' + bayHtml(r, b) + '</div>' +
      '<div class="srb-bay"><h4>Outside, floor and air</h4>' +
      fold('place', 'Outside the shop', K.places[w.place], '<div class="shr-cbtiles" role="group" aria-label="Outside the shop">' + pairs(K.places).map(function (p) {
        return '<button type="button" class="shr-cbtile" data-b-place="' + p[0] + '" aria-pressed="' + (p[0] === w.place) + '"><img alt=""><span>' + p[1] + '</span></button>'; }).join('') + '</div>') +
      (w.place === 'drawn' ? '' : '<label class="srb-one"><input type="checkbox" data-b-world="follow"' + (w.follow ? ' checked' : '') + '><span>Match the calendar’s weather and hour</span></label>' +
        (w.follow ? '<p class="shr-note">Until the calendar says, or without one, the choices below are used.</p>' : '') + select('data-b-world="weather"', 'Weather', pairs(K.weathers), w.weather) + select('data-b-world="hour"', 'Hour', pairs(K.hours), w.hour)) +
      select('data-b-room="floor"', 'Floor', pairs(FLOOR), r.floor) + select('data-b-room="air"', 'In the air', pairs(K.airs), r.air) + '</div>' +
      '<p class="shr-note" role="status" aria-live="polite" data-b-say></p>';
    var sm = cur.box.closest('.shr-sec'), sh = sm && sm.querySelector('.shr-sh small'); if (sh) sh.textContent = r.list.length + ' bays';
    if (back) { var f = cur.box.querySelector(back); if (f && !f.disabled) f.focus({ preventScroll: true }); }
    pictures(r, b);
  }
  // Finds a control again after the section is drawn anew, so the keyboard keeps its place.
  function keyOf(e) {
    for (var i = 0; i < e.attributes.length; i++) { var a = e.attributes[i]; if (/^data-b/.test(a.name)) return '[' + a.name + '="' + a.value.replace(/["\\]/g, '') + '"]'; }
    return e.tagName === 'SUMMARY' && e.parentNode.hasAttribute('data-b-fold') ? '[data-b-fold="' + e.parentNode.getAttribute('data-b-fold') + '"]>summary' : '';
  }
  // While a slider or a colour is being dragged its control stays put; only the numbers beside it follow.
  function sync() { all('[data-b-size]').forEach(function (e) { e.nextElementSibling.textContent = Math.round(e.value * 100) + '%'; }); }

  // The choices' pictures are drawn as they come into sight, so opening a long list costs nothing at once.
  var watch = null;
  function pictures(r, b) {
    if (watch) watch.disconnect(); if (!window.IntersectionObserver) return;
    var th = L.themeOf(b, cur.api.theme()), w = r.world;
    watch = new IntersectionObserver(function (es) {
      es.forEach(function (e) {
        if (!e.isIntersecting) return;
        var el = e.target, img = el.querySelector('img'), p = el.getAttribute('data-b-prop'), pl = el.getAttribute('data-b-place'); watch.unobserve(el);
        function put(u) { if (u && img.isConnected) img.src = u; }
        if (p) L.thumb({ kind: 'wall', theme: th, goods: [], props: [p], seed: 5 }, cur.api.icons(), '', p, put, function () { return img.isConnected; });
        else if (pl === 'drawn') L.thumb({ kind: 'window', theme: th, goods: [], seed: 5 }, cur.api.icons(), cur.api.image(), null, put, function () { return img.isConnected; });
        else if (pl && window.ShopRoomLive) window.ShopRoomLive.still(pl, w.weather, w.hour, put);
      });
    }, { rootMargin: '80px' });
    all('.shr-cbtile').forEach(function (e) { watch.observe(e); });
  }

  /* ---- Listening ---- */
  function onClick(e) {
    var b = e.target.closest && e.target.closest('button'); if (!b) return;
    var id = +b.getAttribute('data-b-bay'), p = b.getAttribute('data-b-prop'), pl = b.getAttribute('data-b-place'), a = (b.getAttribute('data-b') || '').split(':');
    if (id) { picked = id; prop = ''; draw(); cur.api.show(id); return; }
    if (p) { setProp(p, b.getAttribute('aria-pressed') !== 'true'); return; }
    if (pl) { change(function (r) { r.world.place = pl; }, 'Outside: ' + L.options.places[pl].toLowerCase() + '.'); return; }
    var r = room(), at = r.list.map(function (x) { return x.id; }).indexOf(picked);
    if (a[0] === 'left') move(picked, at - 1);
    else if (a[0] === 'right') move(picked, at + 1);
    else if (a[0] === 'remove') { change(function (n) { n.list.splice(at, 1); picked = n.list[Math.min(at, n.list.length - 1)].id; prop = ''; }, 'Removed. Undo puts it back.'); cur.api.show(picked); }
    else if (a[0] === 'undo' && past.length) { softKey = ''; cur.api.set(past.pop()); draw(); say('Undone.'); }
    else if (a[0] === 'usual') { past.push(copy(r)); cur.api.set(null); draw(); say('Back to the usual bays for these goods. Undo brings yours back.'); }
    else if (a[0] === 'shelve') shelve();
    else if (a[0] === 'size') { prop = a[1]; draw(); }
    else if (a[0] === 'out') setProp(a[1], false);
    else if (a[0] === 'keep' || a[0] === 'free') keep(a[1], a[0] === 'keep');
    else if (a[0] === 'home') here(function (x) { if (x.moves) delete x.moves[a[1]]; }, 'Back where it was.');
    else if (a[0] === 'same') here(function (x) { if (x.own) delete x.own[a[1]]; }, 'Same as the room again.');
    else if (a[0] === 'match') here(function (x) { delete x.own; }, 'This bay matches the room again.');
  }
  // As many shelves, cabinets and barrels as the goods without a place need, set after the last bay of their kind.
  function shelve() {
    change(function (r) {
      for (var guard = 0; guard < 40 && r.list.length < L.options.maxBays; guard++) {
        var more = L.stock(r.list, cur.api.its()).more; if (!more.length) return;
        var n = 0, last = r.list.length; r.list.forEach(function (b, i) { n = Math.max(n, b.id); if (b.kind === 'shelves') last = i + 1; });
        r.list.splice(last, 0, { id: n + 1, kind: 'shelves' });
      }
    }, 'Shelves added.');
  }
  function onInput(e) {
    var t = e.target, g = function (a) { return t.getAttribute && t.getAttribute(a); }, v = t.value, k;
    if ((k = g('data-b-size'))) { var b = bayIn(room(), picked), m = ((b && b.moves && b.moves[k]) || [0, 0, 1]).slice(); m[2] = +v; if (e.type === 'input') setMove(picked, k, m, true); else draw(); return; }
    if ((k = g('data-b-col'))) { if (e.type === 'input') here(function (x) { x.own = x.own || {}; x.own[k] = v; }, '', 'col:' + picked + k); else draw(); return; }
    if (e.type !== 'change') return;
    if (t.hasAttribute('data-b-add')) { if (v) add(v, room().list.map(function (x) { return x.id; }).indexOf(picked) + 1); return; }
    if (t.hasAttribute('data-b-good')) { if (v) keep(v, true); return; }
    if (t.hasAttribute('data-b-kind')) { here(function (x, r) { if (needed(r, x)) return false; x.kind = v; }, 'Now: ' + L.options.kinds[v].toLowerCase() + '.'); draw(); return; }
    if ((k = g('data-b-own'))) { here(function (x) { x.own = x.own || {}; if (v) x.own[k] = v; else delete x.own[k]; }, 'Changed.'); return; }
    if ((k = g('data-b-life'))) { here(function (x) { x.life = (x.life || []).filter(function (l) { return l !== k; }); if (t.checked) x.life.push(k); }, L.options.life[k] + (t.checked ? ' let in.' : ' gone.')); return; }
    if (t.hasAttribute('data-b-view')) { here(function (x) { if (v) x.view = v; else delete x.view; }, 'Changed.'); return; }
    if ((k = g('data-b-world'))) { change(function (r) { r.world[k] = k === 'follow' ? t.checked : v; }, 'Changed.'); return; }
    if ((k = g('data-b-room'))) change(function (r) { r[k] = v; }, 'Changed.');
  }
  // Dragging a bay's chip onto another puts it in that place.
  function chip(e) { return e.target.closest && e.target.closest('[data-b-bay]'); }
  function onDrag(e) {
    var c = chip(e);
    if (e.type === 'dragstart') { armed = c ? +c.getAttribute('data-b-bay') : 0; try { e.dataTransfer.setData('text/plain', String(armed)); e.dataTransfer.effectAllowed = 'move'; } catch (x) { /* a synthetic drag has no data */ } return; }
    all('.srb-strip li').forEach(function (l) { l.classList.toggle('into', e.type === 'dragover' && !!armed && !!c && l === c.parentNode); });
    if (e.type === 'dragover' && armed && c) e.preventDefault();
    if (e.type === 'drop' && armed && c) { e.preventDefault(); move(armed, room().list.map(function (b) { return b.id; }).indexOf(+c.getAttribute('data-b-bay'))); }
    if (e.type === 'drop' || e.type === 'dragend') armed = 0;
  }

  function mount(box, api) {
    L = window.ShopRoomLong; C = window.ShopRoomCounter;
    if (!document.getElementById('srb-style')) { var st = document.createElement('style'); st.id = 'srb-style'; st.textContent = CSS; document.head.appendChild(st); }
    cur = { box: box, api: api }; box.className = 'srb';
    box.addEventListener('click', onClick); box.addEventListener('input', onInput); box.addEventListener('change', onInput);
    ['dragstart', 'dragover', 'drop', 'dragend'].forEach(function (n) { box.addEventListener(n, onDrag); });
    box.addEventListener('toggle', function (e) { var id = e.target.getAttribute && e.target.getAttribute('data-b-fold'); if (id) openGroups[id] = e.target.open; }, true);
    draw();
  }
  window.ShopRoomBays = {
    mount: mount,
    // The bay being changed, for the room to mark.
    picked: function () { return picked; },
    // A bay was pressed in the room.
    pick: function (id) { if (!cur) return; picked = id; prop = ''; draw(); },
    // A thing was dragged or nudged in the room to [right, down, size].
    move: function (id, p, v) { if (cur) setMove(id, p, v); },
    // The room's shared look, or its goods, changed.
    refresh: function () { if (cur && cur.box.isConnected) draw(); },
    // Arrange was opened or thrown away: earlier steps no longer lead anywhere.
    forget: function () { past = []; softKey = ''; }
  };
})();
