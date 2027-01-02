/*
 * dm_sizes.js — the new screen: one DM Screen (and players' screen) in three
 * sizes. A slim bar under the top bar, a panel at the side that can also sit
 * loose on the page, and a full screen.
 *
 * It owns no content. Every panel is the very card the server drew for the
 * docked screen (dm_screen.js), moved into a slot here and sent home again,
 * so each card works the same in both and nothing is drawn twice. What it
 * draws itself is the frame: the date over the sky, the bar's pieces, the
 * faces and the tools.
 *
 * dm_screen.js fetches this file only for a person who chose the new screen,
 * and takes the old one back if anything here throws (api.broke). destroy()
 * must therefore undo everything: listeners, attributes on <html>, and every
 * card back in its column.
 *
 * What a person chose (size, pieces, order, full screen) is kept in their
 * browser, per campaign, under api.key.
 */
(function (root) {
  'use strict';

  var SIZES = ['bar', 'side', 'win', 'full'];
  var FULLS = [['dial', 'Dial'], ['horizon', 'Horizon'], ['folding', 'Folding screen']];
  var FILLS = [['auto', 'Fills itself', 'Shows what matters right now.'], ['tpl', 'Template', 'A ready-made set.'], ['hand', 'By hand', 'You choose every piece.']];
  // 'hurt' is the hero with the least left; every other piece is a card.
  var TEMPLATES = {
    dm: [['At the table', ['world', 'hurt', 'fight', 'decks', 'tray', 'rules']], ['Between scenes', ['world', 'worldturn', 'mysteries', 'reveal', 'notes', 'adventures']]],
    player: [['At the table', ['hero', 'hand', 'tray', 'rolls', 'rules']], ['Between scenes', ['hero', 'world', 'tonight', 'party', 'notes']]]
  };
  var AUTO = {
    dm: ['world', 'hurt', 'fight', 'decks', 'tray', 'reveal', 'notes', 'rules', 'adventures', 'worldturn', 'mysteries', 'homebrew'],
    player: ['hero', 'world', 'hand', 'tonight', 'tray', 'rolls', 'party', 'rules', 'notes']
  };
  var AUTO_MAX = 6;
  // Short names for the bar and the tabs; a card not listed keeps its title.
  var SHORT = { decks: 'Cards', tray: 'Dice', world: 'The world', hero: 'My hero' };

  function ids(v) {
    var out = [];
    (Array.isArray(v) ? v : []).forEach(function (x) { if (typeof x === 'string' && /^[a-z][a-z0-9_-]{0,31}$/.test(x) && out.indexOf(x) < 0) out.push(x); });
    return out.slice(0, 32);
  }

  // cleanChoice reads what the browser kept, in the one shape this file writes.
  function cleanChoice(v) {
    v = v && typeof v === 'object' ? v : {};
    var pos = v.pos && isFinite(v.pos.x) && isFinite(v.pos.y) ? { x: Number(v.pos.x), y: Number(v.pos.y) } : null;
    return {
      size: SIZES.indexOf(v.size) >= 0 ? v.size : 'side',
      last: SIZES.indexOf(v.last) >= 0 && v.last !== 'full' ? v.last : 'side',
      full: FULLS.some(function (f) { return f[0] === v.full; }) ? v.full : 'dial',
      fill: v.fill === 'tpl' || v.fill === 'hand' ? v.fill : 'auto',
      tpl: v.tpl === 1 ? 1 : 0,
      bar: ids(v.bar), order: ids(v.order), hide: ids(v.hide), pos: pos,
      tab: typeof v.tab === 'string' ? v.tab : '', face: v.face === 'act' ? 'act' : 'turns'
    };
  }

  // ordered puts the cards the screen has in the person's order; a card new to
  // them keeps its place at the end.
  function ordered(have, order) {
    return order.filter(function (id) { return have.indexOf(id) >= 0; })
      .concat(have.filter(function (id) { return order.indexOf(id) < 0; }));
  }

  // moved returns the list with id one place up (-1) or down (1).
  function moved(list, id, by) {
    var i = list.indexOf(id), to = i + by, out = list.slice();
    if (i < 0 || to < 0 || to >= out.length) return out;
    out.splice(i, 1);
    out.splice(to, 0, id);
    return out;
  }

  // barPieces is which pieces the bar holds, before the ones that do not fit
  // are left out. has says whether a piece has anything to show.
  function barPieces(z, who, has) {
    var list = z.fill === 'hand' ? z.bar : z.fill === 'tpl' ? TEMPLATES[who][z.tpl][1] : AUTO[who];
    list = list.filter(has);
    return z.fill === 'auto' ? list.slice(0, AUTO_MAX) : list;
  }

  // worst is the hero with the least left, and only once somebody is hurt.
  function worst(heroes) {
    var out = null;
    heroes.forEach(function (h) { if (h.pct !== null && h.pct < 100 && (!out || h.pct < out.pct)) out = h; });
    return out;
  }

  // places spreads n faces round the dial, four of them at its corners. Each
  // is a point on a circle of radius 1.
  function places(n) {
    var out = [];
    for (var i = 0; i < n; i++) {
      var a = (-90 - 180 / n + i * 360 / n) * Math.PI / 180;
      out.push({ x: Math.round(Math.cos(a) * 1000) / 1000, y: Math.round(Math.sin(a) * 1000) / 1000 });
    }
    return out;
  }

  // lineLeft is how much of a fight's line is still standing, 0 to 100, or
  // null when it has no number to go by.
  function lineLeft(l) {
    if (l.max === null || l.max <= 0) return null;
    var full = l.max * l.hp.length, now = 0;
    if (l.pool !== null && l.pool !== undefined) now = l.pool;
    else l.hp.forEach(function (v) { now += v === null ? l.max : Math.max(0, v); });
    return Math.max(0, Math.min(100, Math.round(now * 100 / full)));
  }

  var pure = { cleanChoice: cleanChoice, ordered: ordered, moved: moved, barPieces: barPieces, worst: worst, places: places, lineLeft: lineLeft, TEMPLATES: TEMPLATES, AUTO: AUTO };
  if (typeof module !== 'undefined' && module.exports) module.exports = pure;
  if (!root || !root.Chronicle) return;

  function esc(s) { return root.Chronicle.escapeHtml(s === null || s === undefined ? '' : String(s)); }
  function fa(name) { return '<i class="fa-solid fa-' + name + '" aria-hidden="true"></i>'; }

  // The three sizes as small outlines, which no icon font draws alike.
  var GLYPH = {
    bar: '<svg viewBox="0 0 16 16" aria-hidden="true"><rect x="1.5" y="5" width="13" height="5" rx="1.2"/></svg>',
    side: '<svg viewBox="0 0 16 16" aria-hidden="true"><rect x="1.5" y="2.5" width="13" height="11" rx="1.2"/><path d="M10 2.5v11"/></svg>',
    full: '<svg viewBox="0 0 16 16" aria-hidden="true"><rect x="1.5" y="2.5" width="13" height="11" rx="1.2"/></svg>'
  };

  root.Chronicle.dmsSizes = function (api) {
    var C = root.Chronicle, dock = api.dock, html = document.documentElement;
    var who = api.player ? 'player' : 'dm';
    var z = cleanChoice(api.read(api.key, null));
    var pop = null;      // the open fold-out: a card's id, 'edit' or 'look'
    var popAt = null;    // data-z of what opened it, which it hangs from
    var edit = false;
    var frame = null, first = null, sky = null, skyFor = '', drag = null, tick = 0, ate = false;
    var offs = [];

    function on(target, type, fn, opts) {
      var safe = function (e) { try { fn(e); } catch (err) { api.broke(err); } };
      target.addEventListener(type, safe, opts);
      offs.push(function () { target.removeEventListener(type, safe, opts); });
    }

    function save() { api.write(api.key, z); }

    // ---- What the cards say ------------------------------------------

    function have() {
      var r = api.root(), out = [];
      if (r) r.querySelectorAll('[data-dms-open]').forEach(function (b) { out.push(b.getAttribute('data-dms-open')); });
      return out;
    }
    function shownIds() { return ordered(have(), z.order).filter(function (id) { return z.hide.indexOf(id) < 0; }); }
    function title(id) {
      if (SHORT[id]) return SHORT[id];
      if (id === 'dice') return 'My dice';
      var s = api.sectionEl(id), t = s && s.querySelector('[id^="dms-h-"]');
      return t ? t.textContent.trim() : id;
    }
    function summary(id) {
      var f = id === 'fight' && fight();
      if (f) return 'Round ' + f.round + ', ' + f.name;
      var s = api.sectionEl(id), t = s && s.querySelector('.dms-sec-sum');
      return t ? t.textContent.trim() : '';
    }
    function badge(id) {
      var s = api.sectionEl(id), t = s && s.querySelector('.dms-sec-badge');
      return t ? t.textContent.trim() : '';
    }
    function icon(id) {
      var s = api.sectionEl(id), i = s && s.querySelector('.dms-sec-t > i');
      return i ? '<i class="' + esc(i.className) + '" aria-hidden="true"></i>' : '';
    }

    function world() {
      var r = api.root();
      if (!r || !r.getAttribute('data-calendar')) return null;
      return { cal: r.getAttribute('data-calendar'), campaign: r.getAttribute('data-campaign'), date: r.getAttribute('data-date') || '', time: r.getAttribute('data-time') || '', weather: r.getAttribute('data-weather') || '' };
    }

    function textOf(n) { return n ? n.textContent.replace(/\s+/g, ' ').trim() : ''; }

    // barOf reads a hero's first meter: its numbers, how full it is and
    // whether the system calls that low.
    function barOf(box) {
      var fill = box.querySelector('.dms-bar > span'), num = box.querySelector('.dms-num, .pls-num');
      if (!fill || !num) return { num: '', pct: null, low: false };
      var copy = num.cloneNode(true), sr = copy.querySelector('.sr-only');
      if (sr) sr.remove();
      return { num: textOf(copy).replace(/\s*\/\s*/, '/'), pct: parseInt(fill.style.width, 10) || 0, low: fill.classList.contains('dms-low') };
    }

    function mine() {
      var r = api.root(), b = r && r.querySelector('.pls-hero');
      if (!b) return null;
      var out = barOf(b), chip = b.querySelector('.pls-res > span');
      out.id = 'mine'; out.name = b.getAttribute('data-hero') || ''; out.face = b.getAttribute('data-portrait') || '';
      out.chip = chip ? textOf(chip.querySelector('.dms-lbl')) + ' ' + textOf(chip.querySelector('b')) : '';
      return out;
    }

    function party() {
      var r = api.root(), out = [];
      if (!r) return out;
      r.querySelectorAll('[data-dms-hero]').forEach(function (b) {
        var h = barOf(b), n = b.querySelector('.dms-hero-name'), c = b.querySelector('.dms-cdot'), chip = b.querySelector('.dms-chip');
        h.id = b.getAttribute('data-dms-hero');
        h.name = n && n.firstChild ? n.firstChild.textContent.trim() : '';
        h.face = b.getAttribute('data-portrait') || '';
        h.conds = c ? c.getAttribute('title') || '' : '';
        h.chip = chip ? textOf(chip) : '';
        out.push(h);
      });
      return out;
    }

    // everyone is who stands round the full screen: a player's own hero first.
    function everyone() {
      var me = api.player ? mine() : null;
      return (me ? [me] : []).concat(party());
    }

    // fight is the running fight as the Fight card holds it, or null. Players
    // have no such card, so they never get one here.
    function fight() {
      var s = api.sectionEl('fight'), w = s && s.querySelector('.erun'), S = w && w._erun, H = root.EncounterRunHelpers;
      if (!S || !S.run || !H || (S.mode !== 'run' && S.mode !== 'sides')) return null;
      var run = S.run, faces = {}, next = null;
      party().forEach(function (h) { faces[h.id] = h.face; });
      w.querySelectorAll('[data-act="next"], [data-act="next-round"]').forEach(function (b) { if (!b.hidden) next = b; });
      return {
        name: run.name, round: run.round, next: next,
        pools: [[run.partyLabel, run.party], [run.directorLabel, run.director]].filter(function (p) { return p[0] && p[1] !== null && p[1] !== undefined; }),
        lines: H.shown(run).map(function (l) {
          return { id: l.id, name: l.name, foe: l.kind !== 'hero', face: faces[l.entityId] || '', pct: lineLeft(l), now: run.turn === l.id, done: !!l.acted, conds: l.conds.join(', ') };
        })
      };
    }

    // ---- Small pieces of markup --------------------------------------

    function face(h, cls) {
      var words = (h.name || '?').split(/\s+/).map(function (w) { return w.charAt(0); }).join('').slice(0, 2).toUpperCase();
      return '<span class="dmz-face ' + (cls || '') + '" aria-hidden="true">' + (h.face ? '<img src="' + esc(h.face) + '" alt="" loading="lazy">' : esc(words)) + '</span>';
    }
    function meter(h) {
      if (h.pct === null) return '';
      var low = h.low !== undefined ? h.low : h.pct <= 50;
      return '<span class="dmz-meter" aria-hidden="true"><span class="' + (low ? 'is-low' : '') + '" style="width:' + h.pct + '%"></span></span>';
    }

    function tools() {
      function size(id, name) {
        var is = z.size === id || (id === 'side' && z.size === 'win');
        var words = id === 'side' && z.size === 'win' ? 'Put it back at the side' : name;
        return '<button type="button" class="dmz-ic" data-z="size:' + id + '" aria-pressed="' + is + '" aria-label="' + words + '" title="' + words + '">' + GLYPH[id] + '</button>';
      }
      var hand = C.raisedHand && !edit ? C.raisedHand.html('dmz-ic') : '';
      return hand +
        (edit ? '<button type="button" class="dmz-ic" data-z="look" aria-pressed="' + (pop === 'look') + '" aria-label="Change the look" title="Change the look">' + fa('palette') + '</button>' : '') +
        '<button type="button" class="dmz-ic" data-z="edit" aria-pressed="' + edit + '" aria-label="' + (edit ? 'Done changing this screen' : 'Change this screen') + '" title="' + (edit ? 'Done' : 'Change this screen') + '">' + fa(edit ? 'check' : 'pencil') + '</button>' +
        size('bar', 'As a bar') + size('side', 'At the side') + size('full', 'Full screen') +
        '<button type="button" class="dmz-ic" data-dms-tuck aria-label="Fold the screen away" title="Fold away">' + fa('minus') + '</button>';
    }

    function when(w, cls) {
      if (!w) return '';
      return '<div class="dmz-when ' + (cls || '') + '"><b>' + esc(w.date) + (w.time ? ', ' + esc(w.time) : '') + '</b>' + (w.weather ? '<span>' + esc(w.weather) + '</span>' : '') + '</div>';
    }

    // The time chips on the world card do the work; these press them.
    function steps() {
      var s = api.sectionEl('world');
      if (!s) return '';
      var out = '';
      s.querySelectorAll('[data-step]').forEach(function (b) {
        out += '<button type="button" class="dmz-word" data-z="step:' + esc(b.getAttribute('data-step')) + '">' + esc(textOf(b)) + '</button>';
      });
      return out && '<div class="dmz-steps" role="group" aria-label="Move the date forward">' + out + '</div>';
    }

    // ---- Drawing ------------------------------------------------------

    // faces gives each hero's row its picture; leave() takes them off again.
    function faces() {
      var r = api.root();
      party().forEach(function (h) {
        var row = r.querySelector('[data-dms-hero="' + h.id + '"] .dms-hrow');
        if (row && !row.querySelector('.dmz-face')) row.insertAdjacentHTML('afterbegin', face(h));
      });
      var me = mine(), av = me && me.face && r.querySelector('.pls-av:not(:has(img))');
      if (av) av.insertAdjacentHTML('beforeend', '<img src="' + esc(me.face) + '" alt="">');
    }

    // put writes markup only when it changed, so a redraw never takes the
    // focus or a half-typed word away.
    function put(node, markup) {
      if (node._dmz === markup) return;
      var at = node.contains(document.activeElement) && document.activeElement.closest('[data-z]');
      var key = at && at.getAttribute('data-z');
      node._dmz = markup;
      node.innerHTML = markup;
      if (!key) return;
      var same = Array.prototype.filter.call(node.querySelectorAll('[data-z]'), function (b) { return b.getAttribute('data-z') === key; })[0];
      if (same) same.focus({ preventScroll: true });
    }

    function part(name) { return frame.querySelector('[data-part="' + name + '"]'); }

    function build(r) {
      first = Array.prototype.map.call(r.querySelectorAll('[data-dms-sec]'), function (s) { return s.getAttribute('data-dms-sec'); });
      frame = document.createElement('div');
      frame.className = 'dmz';
      var parts = ['strip', 'head', 'steps', 'left', 'mid', 'main', 'rows', 'tabs', 'right'];
      frame.innerHTML = parts.map(function (p) { return '<div class="dmz-' + p + '" data-part="' + p + '"></div>'; }).join('') +
        '<div class="dmz-pop" data-part="pop" role="region" hidden><div class="dmz-pop-h" data-part="poph"></div><div class="dmz-pop-x" data-part="popx"></div><div class="dmz-pop-b" data-part="popb"></div></div>';
      part('strip').innerHTML = '<div class="dmz-faces" data-part="faces"></div><div class="dmz-tools" data-part="bartools"></div>';
      part('head').innerHTML = '<div class="dmz-sky" data-part="sky" aria-hidden="true"></div><div data-part="when"></div><div class="dmz-tools" data-part="headtools"></div>';
      r.appendChild(frame);
      // The Fight card's own widget holds the fight, so it starts with the
      // screen rather than when the card is first opened.
      var f = api.sectionEl('fight');
      if (f && C.mountWidgets) C.mountWidgets(f);
    }

    // skyInto keeps one painted sky and moves it to where it is shown now.
    function skyInto(box) {
      var w = world(), key = w ? w.campaign + '/' + w.cal : '';
      if (!box || !key) { if (sky) sky.remove(); return; }
      if (!sky || skyFor !== key) {
        if (sky) { if (C.destroyWidget) C.destroyWidget(sky); sky.remove(); }
        sky = document.createElement('div');
        sky.className = 'header-sky';
        sky.setAttribute('data-widget', 'header-sky');
        sky.setAttribute('data-campaign-id', w.campaign);
        sky.setAttribute('data-calendar-id', w.cal);
        sky.innerHTML = '<canvas></canvas>';
        skyFor = key;
      }
      if (sky.parentNode === box) return;
      box.appendChild(sky);
      if (C.mountWidgets) C.mountWidgets(box);
    }

    function has(list) {
      var w = world(), low = worst(everyone());
      return function (id) {
        if (id === 'hurt') return !api.player && !!low;
        if (id === 'world') return !!w && list.indexOf(id) >= 0;
        if (id === 'hero') return !!mine() && list.indexOf(id) >= 0;
        return list.indexOf(id) >= 0;
      };
    }

    function piece(id) {
      var inner, name, to = id, w = world();
      if (id === 'hurt' || id === 'hero') {
        var h = id === 'hero' ? mine() : worst(party());
        if (id === 'hurt') to = 'party';
        name = h.name + ' ' + h.num;
        inner = face(h, 'is-s') + '<span>' + (id === 'hurt' ? esc(h.name) + ' ' : '') + '<b class="' + (h.low ? 'is-low' : '') + '">' + esc(h.num) + '</b>' + (id === 'hero' && h.chip ? ' ' + esc(h.chip) : '') + '</span>';
      } else if (id === 'world' && w) {
        name = 'The world: ' + w.date + ' ' + w.time;
        inner = '<span class="dmz-thumb" data-part="thumb"></span><span><b>' + esc(w.time) + '</b> ' + esc(w.date) + '</span>';
      } else {
        var f = id === 'fight' ? fight() : null, n = badge(id);
        name = title(id) + (f ? ': ' + f.name : n ? ', ' + n : '');
        inner = icon(id) + '<span>' + esc(f ? f.name || 'The fight' : title(id)) + (n ? ' <b>' + esc(n) + '</b>' : '') + '</span>';
      }
      if (id === 'world' && badge('world')) inner += '<b class="dmz-n">' + esc(badge('world')) + '</b>';
      return '<button type="button" class="dmz-pc" data-z="' + (edit ? 'rm:' : 'pc:') + id + '" data-to="' + to + '" aria-label="' + esc(edit ? 'Take ' + name + ' off the bar' : name) + '"' +
        (edit ? '' : ' aria-expanded="' + (pop === to && popAt === 'pc:' + id) + '"') + '>' + inner + (edit ? '<span class="dmz-rm" aria-hidden="true">×</span>' : '') + '</button>';
    }

    // turnFace is the bar during a fight: whose turn it is, everyone in order,
    // the pools and the one button that moves the fight on.
    function turnFace(f) {
      var cur = f.lines.filter(function (l) { return l.now; })[0];
      return '<div class="dmz-round"><b>Round ' + f.round + '</b><span>' + esc(cur ? cur.name : f.name) + '</span></div>' +
        '<div class="dmz-order" role="group" aria-label="Turn order">' + f.lines.map(function (l) {
          var say = l.name + (l.now ? ', acting now' : l.done ? ', has acted' : '') + (l.pct !== null ? ', ' + l.pct + '% left' : '') + (l.conds ? ', ' + l.conds : '');
          return '<button type="button" class="dmz-who' + (l.now ? ' is-now' : '') + (l.done ? ' is-done' : '') + (l.foe ? ' is-foe' : '') + '" data-z="line:' + esc(l.id) + '" aria-label="' + esc(say) + '" title="' + esc(say) + '">' +
            face(l) + (l.conds ? '<span class="dmz-dot" aria-hidden="true"></span>' : '') + '<span class="dmz-nm">' + esc(l.name) + '</span>' + meter({ pct: l.pct }) + '</button>';
        }).join('') + '</div>' +
        '<div class="dmz-pools">' + f.pools.map(function (p) { return '<span>' + esc(p[0]) + ' <b>' + esc(p[1]) + '</b></span>'; }).join('') + '</div>' + goButton(f);
    }
    function goButton(f) {
      var words = f.next ? textOf(f.next) : 'Open the fight';
      return '<button type="button" class="dmz-go" data-z="' + (f.next ? 'next' : 'to:fight') + '">' + esc(words) + '</button>';
    }

    function drawBar(f) {
      var turns = f && z.face === 'turns' && !edit;
      // A piece picked by hand stays, even when its panel is hidden.
      var list = z.fill === 'hand' ? have() : shownIds();
      dock.setAttribute('data-dmz-face', turns ? 'turns' : 'act');
      var was = part('faces').getAttribute('data-face'), is = turns ? 'turns' : 'act';
      skyInto(null);
      put(part('faces'), turns ? turnFace(f) : barPieces(z, who, has(list)).map(piece).join('') || '<span class="dmz-none">Nothing on the bar yet. Add pieces below.</span>');
      skyInto(part('thumb'));
      part('faces').setAttribute('data-face', is);
      if (was && was !== is && !api.reduce() && part('faces').animate) {
        part('faces').animate([{ transform: 'translateY(' + (turns ? '-' : '') + '60%)', opacity: 0 }, { transform: 'none', opacity: 1 }], { duration: api.ms(), easing: 'cubic-bezier(.2,.8,.2,1)' });
      }
      put(part('bartools'), (f && !edit ? '<span class="dmz-swap"><button type="button" class="dmz-ic" data-z="face:act" ' + (turns ? '' : 'disabled') + ' aria-label="Show the bar" title="Show the bar">' + fa('chevron-up') + '</button>' +
        '<button type="button" class="dmz-ic" data-z="face:turns" ' + (turns ? 'disabled' : '') + ' aria-label="Show the turn order" title="Show the turn order">' + fa('chevron-down') + '</button></span>' : '') + tools());
      fit();
    }

    // fit leaves out the last pieces when the window has no room for them. A
    // person who chose by hand can scroll the strip to the rest instead.
    function fit() {
      var box = part('faces');
      if (!box || z.fill === 'hand' || box.getAttribute('data-face') === 'turns') return;
      var all = Array.prototype.slice.call(box.children);
      all.forEach(function (c) { c.hidden = false; });
      for (var i = all.length - 1; i > 0 && box.scrollWidth > box.clientWidth + 1; i--) all[i].hidden = true;
    }

    // slots says where each card goes at this size: a box for the ones on
    // show, nothing for the ones at home.
    function slots(list) {
      var out = {};
      if (z.size === 'side' || z.size === 'win') {
        (api.player ? ['hero'] : ['party']).forEach(function (id) { if (list.indexOf(id) >= 0) out[id] = 'main'; });
      }
      if (z.size === 'full') {
        var left = (api.player ? ['hero', 'rolls'] : ['fight', 'reveal']).filter(function (id) { return list.indexOf(id) >= 0; });
        left.forEach(function (id) { out[id] = 'left'; });
        if (z.full === 'folding' && list.indexOf('party') >= 0) out.party = 'main';
        var tabs = list.filter(function (id) { return !out[id]; });
        if (tabs.length) {
          if (tabs.indexOf(z.tab) < 0) z.tab = tabs.indexOf('rules') >= 0 ? 'rules' : tabs[0];
          out[z.tab] = 'right';
        }
        out._tabs = tabs;
      }
      if (pop && pop !== 'edit' && pop !== 'look' && !out[pop]) out[pop] = 'popb';
      return out;
    }

    function place(list, at) {
      have().forEach(function (id) {
        var s = api.sectionEl(id), box = at[id] ? part(at[id]) : null;
        if (!s) return;
        if (!box) { api.homeCard(s); s.hidden = true; return; }
        if (s.parentNode !== box) box.appendChild(s);
        // A card with a place of its own folds as it always did; one that was
        // just opened is shown whole.
        var whole = at[id] === 'popb' || at[id] === 'right' || !api.isFolded(id);
        s.hidden = false;
        s.style.order = String(list.indexOf(id));
        s.classList.toggle('dms-folded', !whole);
        var fold = s.querySelector('[data-dms-fold]'), body = s.querySelector('.dms-sec-b');
        if (fold) fold.setAttribute('aria-expanded', String(whole));
        if (body) body.hidden = !whole;
        if (whole && C.mountWidgets) C.mountWidgets(s);
      });
    }

    function rows(list, at) {
      return list.filter(function (id) { return at[id] !== 'main' && !(id === 'world' && !summary(id)); }).map(function (id) {
        var n = badge(id);
        return '<button type="button" class="dmz-row" data-z="row:' + id + '" aria-expanded="' + (pop === id) + '"><b>' + esc(title(id)) + (n ? ' <em class="dmz-n">' + esc(n) + '</em>' : '') + '</b><span>' + esc(summary(id)) + '</span>' + fa('chevron-left') + '</button>';
      }).join('');
    }

    // mid is the middle of the full screen: the date over the sky with
    // everyone round it, or the fight while one is on.
    function mid(f) {
      var w = world(), people = (f ? f.lines : everyone()).slice(0, 14), at = z.full === 'dial' ? places(people.length) : [];
      var cur = f && f.lines.filter(function (l) { return l.now; })[0];
      var faces = people.map(function (h, i) {
        var pos = at[i] ? ' style="--x:' + at[i].x + ';--y:' + at[i].y + '"' : '';
        return '<button type="button" class="dmz-p' + (h.now ? ' is-now' : '') + (h.done ? ' is-done' : '') + (h.foe ? ' is-foe' : '') + '"' + pos + ' data-z="' + (f ? 'line:' : 'hero:') + esc(h.id) + '">' + face(h, 'is-l') +
          '<b>' + esc(h.name) + '</b>' + (z.full === 'horizon' ? meter(h) : '') + '<span class="' + (h.low ? 'is-low' : '') + '">' + esc(f ? (h.pct === null ? '' : h.pct + '%') : h.num) + '</span>' + (h.conds ? '<em>' + esc(h.conds) + '</em>' : '') + '</button>';
      }).join('');
      var words = f ? '<div class="dmz-when"><b>Round ' + f.round + '</b><span>' + esc(cur ? cur.name : f.name) + '</span></div><div class="dmz-pools">' +
        f.pools.map(function (p) { return '<span>' + esc(p[0]) + ' <b>' + esc(p[1]) + '</b></span>'; }).join('') + '</div>' + goButton(f) : when(w) + steps();
      return '<div class="dmz-disc" data-part="disc" aria-hidden="true"></div><div class="dmz-say">' + words + '</div><div class="dmz-ring' + (people.length > 8 ? ' is-many' : '') + '" role="group" aria-label="' + (f ? 'Turn order' : 'The party') + '">' + faces + '</div>';
    }

    function pieceName(id) { return id === 'hurt' ? 'Whoever is hurt most' : title(id); }

    function editHTML() {
      var all = ordered(have(), z.order), out = '';
      if (z.size === 'bar') {
        var can = has(have()), on = barPieces(z, who, can), left = AUTO[who].concat(all).filter(function (id, i, a) { return a.indexOf(id) === i && can(id) && on.indexOf(id) < 0; });
        out += '<div class="dmz-e"><p class="dmz-lbl">Add to the bar</p><div class="dmz-adds">' + (left.map(function (id) {
          return '<button type="button" class="dmz-add" data-z="add:' + id + '">' + fa('plus') + ' ' + esc(pieceName(id)) + '</button>';
        }).join('') || '<span class="dmz-hint">Everything is on it.</span>') + '</div></div>';
      }
      out += '<div class="dmz-e"><p class="dmz-lbl">Panels</p>' + all.map(function (id, i) {
        var off = z.hide.indexOf(id) >= 0, name = esc(title(id));
        return '<div class="dmz-erow"><label><input type="checkbox" data-z="show:' + id + '"' + (off ? '' : ' checked') + '> ' + name + '</label>' +
          '<button type="button" class="dmz-ic" data-z="up:' + id + '" aria-label="Move ' + name + ' up"' + (i ? '' : ' disabled') + '>' + fa('chevron-up') + '</button>' +
          '<button type="button" class="dmz-ic" data-z="down:' + id + '" aria-label="Move ' + name + ' down"' + (i < all.length - 1 ? '' : ' disabled') + '>' + fa('chevron-down') + '</button></div>';
      }).join('') + '</div>';
      return out + foot();
    }

    function foot() {
      return '<div class="dmz-foot"><span class="dmz-hint">Only your own screen changes.</span><button type="button" class="dmz-word" data-z="old">Go back to the old screen</button></div>';
    }

    function lookHTML() {
      return '<div class="dmz-e" role="radiogroup" aria-label="The bar"><p class="dmz-lbl">The bar</p>' + FILLS.map(function (f) {
        return '<button type="button" class="dmz-pick" role="radio" data-z="fill:' + f[0] + '" aria-checked="' + (z.fill === f[0]) + '"><b>' + f[1] + '</b><span>' + f[2] + '</span></button>';
      }).join('') + (z.fill === 'tpl' ? '<div class="dmz-adds">' + TEMPLATES[who].map(function (t, i) {
        return '<button type="button" class="dmz-add" data-z="tpl:' + i + '" aria-pressed="' + (z.tpl === i) + '">' + t[0] + '</button>';
      }).join('') + '</div>' : '') + '</div>' +
      '<div class="dmz-e" role="radiogroup" aria-label="Full screen"><p class="dmz-lbl">Full screen</p><div class="dmz-thumbs">' + FULLS.map(function (f) {
        return '<button type="button" class="dmz-pickf" role="radio" data-z="full:' + f[0] + '" aria-checked="' + (z.full === f[0]) + '"><span class="dmz-mini is-' + f[0] + '" aria-hidden="true"><i></i><i></i><i></i></span>' + f[1] + '</button>';
      }).join('') + '</div></div>' +
      '<div class="dmz-e"><p class="dmz-lbl">Colours</p><p class="dmz-hint">They follow your site style.</p></div>' + foot();
    }

    function draw() {
      var r = api.root();
      if (!r) return;
      if (!frame || !r.contains(frame)) build(r);
      if (html.getAttribute('data-dmz') !== z.size) { html.setAttribute('data-dmz', z.size); measure(); }
      dock.setAttribute('data-dmz', z.size);
      if (z.size === 'full') dock.setAttribute('data-dmz-full', z.full); else dock.removeAttribute('data-dmz-full');
      dock.toggleAttribute('data-dmz-edit', edit);
      var list = shownIds();
      if (pop && pop !== 'edit' && pop !== 'look' && have().indexOf(pop) < 0) pop = popAt = null;
      var f = fight(), at = slots(list);
      dock.toggleAttribute('data-dmz-fight', !!f);
      if (z.size === 'bar') drawBar(f);
      else {
        put(part('when'), z.size === 'full' && z.full === 'dial' ? '' : when(world()) || '<div class="dmz-when"><b>' + (api.player ? 'My screen' : esc(gm()) + ' Screen') + '</b></div>');
        put(part('headtools'), tools());
        put(part('steps'), z.size === 'full' && z.full === 'dial' ? '' : steps());
        put(part('rows'), z.size === 'full' ? '' : rows(list, at));
        put(part('mid'), z.size === 'full' && z.full !== 'folding' ? mid(f) : z.size === 'full' && f ? '<div class="dmz-say"><div class="dmz-when"><b>Round ' + f.round + '</b></div>' + goButton(f) + '</div>' : '');
        put(part('tabs'), z.size === 'full' ? (at._tabs || []).map(function (id) {
          return '<button type="button" role="tab" data-z="tab:' + id + '" aria-selected="' + (id === z.tab) + '">' + esc(title(id)) + (badge(id) ? ' <em class="dmz-n">' + esc(badge(id)) + '</em>' : '') + '</button>';
        }).join('') : '');
        part('tabs').setAttribute('role', 'tablist');
        skyInto(z.size === 'full' && z.full === 'dial' ? part('disc') : part('sky'));
      }
      faces();
      place(list, at);
      drawPop();
      api.refreshParty();
    }

    function gm() { return C.gmTerm ? C.gmTerm() : 'GM'; }

    function drawPop() {
      var box = part('pop'), is = !!pop && (pop === 'edit' || pop === 'look' || slotOf(pop) === 'popb');
      var was = box.getAttribute('data-for');
      box.hidden = !is;
      if (!is) { box.removeAttribute('data-for'); put(part('popx'), ''); return; }
      var own = pop === 'edit' || pop === 'look';
      box.setAttribute('data-for', pop);
      box.setAttribute('aria-label', pop === 'edit' ? 'Change this screen' : pop === 'look' ? 'The look of this screen' : title(pop));
      put(part('poph'), '<b>' + esc(pop === 'edit' ? 'Change this screen' : pop === 'look' ? 'The look' : title(pop)) + '</b><button type="button" class="dmz-ic" data-z="close" aria-label="Close" title="Close">' + fa('xmark') + '</button>');
      put(part('popx'), own ? (pop === 'edit' ? editHTML() : lookHTML()) : '');
      hang(box);
      if (was !== pop) follow();
      if (was !== pop && !api.reduce() && box.animate) {
        box.animate([{ opacity: 0, transform: z.size === 'bar' || z.size === 'full' ? 'translateY(-8px)' : 'translateX(12px)' }, { opacity: 1, transform: 'none' }], { duration: api.ms(), easing: 'cubic-bezier(.2,.8,.2,1)' });
      }
    }
    function slotOf(id) { var s = api.sectionEl(id), p = s && s.parentNode; return p && p.getAttribute ? p.getAttribute('data-part') : null; }

    // hang puts the fold-out under the piece it came from on the bar, and
    // beside its row at the side, always inside the window.
    function hang(box) {
      var d = dock.getBoundingClientRect(), from = null;
      box.style.left = box.style.right = box.style.top = box.style.maxHeight = box.style.width = '';
      if (popAt) from = Array.prototype.filter.call(frame.querySelectorAll('[data-z]'), function (b) { return b.getAttribute('data-z') === popAt; })[0];
      if (z.size === 'full') return;
      var f = from ? from.getBoundingClientRect() : null, want = pop === 'fight' || pop === 'decks' || pop === 'look' ? 460 : 360;
      if (z.size === 'bar') {
        var w = Math.min(want, d.width - 16), left = f ? f.left - d.left : d.width - w - 8;
        box.style.width = w + 'px';
        box.style.left = Math.round(Math.max(8, Math.min(left, d.width - w - 8))) + 'px';
        box.style.maxHeight = Math.round(root.innerHeight - d.bottom - 24) + 'px';
        return;
      }
      // Loose, it opens on whichever side has the room.
      var right = z.size === 'win' && d.left < root.innerWidth - d.right, room = (right ? root.innerWidth - d.right : d.left) - 16;
      box.style.width = Math.max(240, Math.min(want, room)) + 'px';
      box.style[right ? 'left' : 'right'] = '100%';
      var h = Math.min(box.scrollHeight, root.innerHeight - 24), top = f ? f.top - 8 : d.top;
      top = Math.max(z.size === 'side' ? d.top : 8, Math.min(top, root.innerHeight - h - 12));
      box.style.top = Math.round(top - d.top) + 'px';
      box.style.maxHeight = Math.round(root.innerHeight - top - 12) + 'px';
    }

    // ---- What a press does -------------------------------------------

    function setPop(id, from) {
      if (pop === id && id !== 'edit' && id !== 'look') { pop = popAt = null; } else { pop = id; popAt = from || null; }
    }

    function resize(to) {
      if (to === 'side' && z.size === 'side') return;
      if (z.size !== 'full') z.last = z.size;
      z.size = to;
      if (to !== 'full') z.last = to;
      edit = false;
      pop = popAt = null;
      save();
      draw();
      // The button pressed is redrawn with the size; the keyboard stays on it.
      var b = frame.querySelector('.dmz-tools [data-z="size:' + (to === 'win' ? 'side' : to) + '"]');
      Array.prototype.some.call(frame.querySelectorAll('.dmz-tools [data-z="size:' + (to === 'win' ? 'side' : to) + '"]'), function (x) { if (x.offsetParent) { b = x; return true; } return false; });
      if (b && dock.contains(document.activeElement) || document.activeElement === document.body) { if (b) b.focus({ preventScroll: true }); }
      if (!api.reduce() && frame.animate) frame.animate([{ opacity: 0 }, { opacity: 1 }], { duration: api.ms() });
    }

    // open brings one card up: its tab on the full screen, its fold-out
    // otherwise. A card with a place of its own is unfolded there.
    function open(id, from) {
      if (have().indexOf(id) < 0) return;
      var at = slots(shownIds());
      if (z.size === 'full' && at._tabs.indexOf(id) >= 0) { z.tab = id; pop = popAt = null; save(); }
      else if (at[id] && at[id] !== 'popb') api.setFolded(id, false);
      else { pop = id; popAt = from || (z.size === 'bar' ? 'pc:' + id : 'row:' + id); }
      draw();
      var s = api.sectionEl(id);
      if (s && s.scrollIntoView) s.scrollIntoView({ block: 'nearest' });
    }

    // startHand turns what the bar shows now into the person's own list.
    function startHand() {
      if (z.fill !== 'hand') { z.bar = barPieces(z, who, has(have())); z.fill = 'hand'; }
    }

    function act(key, b) {
      var i = key.indexOf(':'), k = i < 0 ? key : key.slice(0, i), v = i < 0 ? '' : key.slice(i + 1);
      if (k === 'size') { resize(v); return; }
      if (k === 'close') { var back = popAt; pop = popAt = null; if (edit) edit = false; draw(); focusOn(back || 'edit'); return; }
      if (k === 'edit') { edit = !edit; pop = edit ? 'edit' : null; popAt = null; draw(); return; }
      if (k === 'look') { pop = pop === 'look' ? 'edit' : 'look'; popAt = null; draw(); return; }
      if (k === 'old') { api.off(); return; }
      if (k === 'pc') { setPop(b.getAttribute('data-to'), key); draw(); return; }
      if (k === 'row') { setPop(v, key); draw(); return; }
      if (k === 'to') { open(v, key); return; }
      if (k === 'tab') { z.tab = v; save(); draw(); return; }
      if (k === 'face') { z.face = v; pop = popAt = null; save(); draw(); focusOn('face:' + (v === 'act' ? 'turns' : 'act')); return; }
      if (k === 'step') { press(api.sectionEl('world'), '[data-step="' + v + '"]'); return; }
      if (k === 'next') { var f = fight(); if (f && f.next) f.next.click(); return; }
      if (k === 'line') { if (z.size === 'bar' && pop === 'fight' && popAt === key) { pop = popAt = null; draw(); return; } open('fight', key); toLine(v); return; }
      if (k === 'hero') {
        if (v === 'mine') { open('hero', key); return; }
        open('party', key);
        var h = api.root().querySelector('[data-dms-hero="' + v + '"] [data-dms-hrow]');
        if (h) api.heroOpen(h);
        return;
      }
      if (k === 'fill') { if (v === 'hand') startHand(); else z.fill = v; }
      if (k === 'tpl') z.tpl = v === '1' ? 1 : 0;
      if (k === 'full') z.full = v;
      if (k === 'rm') { startHand(); z.bar = z.bar.filter(function (x) { return x !== v; }); }
      if (k === 'add') { startHand(); if (z.bar.indexOf(v) < 0) z.bar.push(v); }
      if (k === 'up' || k === 'down') z.order = moved(ordered(have(), z.order), v, k === 'up' ? -1 : 1);
      if (k === 'show') z.hide = z.hide.indexOf(v) >= 0 ? z.hide.filter(function (x) { return x !== v; }) : z.hide.concat([v]);
      save();
      draw();
      if (k === 'rm' || k === 'add') focusOn('edit');
    }

    function press(box, sel) { var b = box && box.querySelector(sel); if (b && !b.disabled) b.click(); }
    function focusOn(key) {
      Array.prototype.some.call(frame.querySelectorAll('[data-z]'), function (b) {
        if (b.getAttribute('data-z') !== key || !b.offsetParent || b.disabled) return false;
        b.focus({ preventScroll: true });
        return true;
      });
    }
    // toLine brings a fighter's own line into view on the Fight card.
    function toLine(id) {
      var S = api.sectionEl('fight').querySelector('.erun'), n = S && S._erun && S._erun.nodes[id];
      if (n && n.scrollIntoView) n.scrollIntoView({ block: 'nearest' });
    }

    // ---- Where the dock sits -----------------------------------------

    // measure keeps the bar under the top bar whatever the sidebar does, and a
    // loose panel inside the window.
    function measure() {
      var bar = document.getElementById('app-topbar'), b = bar ? bar.getBoundingClientRect() : { left: 0 };
      html.style.setProperty('--dmz-l', Math.round(Math.max(0, b.left)) + 'px');
      if (z.size !== 'win') return;
      var p = z.pos || { x: root.innerWidth - 328 - 72, y: 84 }, w = dock.offsetWidth || 328;
      p = { x: Math.max(8, Math.min(p.x, root.innerWidth - w - 8)), y: Math.max(8, Math.min(p.y, root.innerHeight - 160)) };
      dock.style.setProperty('--dmz-x', Math.round(p.x) + 'px');
      dock.style.setProperty('--dmz-y', Math.round(p.y) + 'px');
    }

    // The date's row drags: out of the side it comes loose, and loose it goes
    // back when let go at the window's right edge.
    function down(e) {
      if (e.button !== 0 || (z.size !== 'side' && z.size !== 'win')) return;
      var h = e.target.closest && e.target.closest('[data-part="head"]');
      if (!h || e.target.closest('button, a, input')) return;
      var r = dock.getBoundingClientRect();
      drag = { id: e.pointerId, x: e.clientX, y: e.clientY, dx: e.clientX - r.left, dy: e.clientY - r.top, on: false };
    }
    function move(e) {
      if (!drag || e.pointerId !== drag.id) return;
      if (!drag.on && Math.abs(e.clientX - drag.x) + Math.abs(e.clientY - drag.y) < 6) return;
      if (!drag.on) {
        drag.on = true;
        if (z.size === 'side') { z.size = 'win'; z.last = 'win'; pop = popAt = null; draw(); drag.dx = Math.min(drag.dx, 300); }
        html.classList.add('dmz-dragging');
      }
      e.preventDefault();
      z.pos = { x: e.clientX - drag.dx, y: e.clientY - drag.dy };
      measure();
      dock.toggleAttribute('data-dmz-home', e.clientX > root.innerWidth - 28);
    }
    function up(e) {
      if (!drag || e.pointerId !== drag.id) return;
      var was = drag;
      drag = null;
      html.classList.remove('dmz-dragging');
      if (!was.on) return;
      ate = true;
      setTimeout(function () { ate = false; }, 0);
      dock.removeAttribute('data-dmz-home');
      if (e.type === 'pointerup' && e.clientX > root.innerWidth - 28) { z.size = z.last = 'side'; }
      else { var r = dock.getBoundingClientRect(); z.pos = { x: r.left, y: r.top }; }
      save();
      draw();
    }

    // ---- Listening ----------------------------------------------------

    on(dock, 'click', function (e) {
      var b = e.target.closest && e.target.closest('[data-z]');
      if (!b || b.type === 'checkbox' || ate) return;
      act(b.getAttribute('data-z'), b);
    });
    on(dock, 'change', function (e) {
      if (e.target.type === 'checkbox' && e.target.hasAttribute('data-z')) act(e.target.getAttribute('data-z'), e.target);
    });
    // The page is for reading: a press on it puts the fold-out away, but
    // never while something typed in it has the keyboard.
    on(document, 'pointerdown', function (e) {
      if (!pop || edit || !e.target.closest || dock.contains(e.target) || e.target.closest('dialog, [role="dialog"], .dms-sheet, .rh-box')) return;
      var a = document.activeElement;
      if (a && part('pop').contains(a) && /^(TEXTAREA|INPUT)$/.test(a.tagName) && a.value) return;
      pop = popAt = null;
      draw();
    });
    on(dock, 'pointerdown', down);
    on(root, 'pointermove', move, { passive: false });
    on(root, 'pointerup', up);
    on(root, 'pointercancel', up);
    on(root, 'resize', function () { if (html.hasAttribute('data-dmz')) { measure(); later(); } });
    on(dock, 'encounter-run:drawn', function () { later(); });
    // The server's fresh markup replaces every card; the painted sky is kept
    // out of the way so it does not start again.
    on(dock, 'htmx:beforeSwap', function (e) { if (e.target === api.root() && sky) sky.remove(); });

    // later draws once for a burst of news.
    function later() {
      if (tick) return;
      tick = root.requestAnimationFrame(function () {
        tick = 0;
        if (!frame || !html.hasAttribute('data-dmz')) return;
        try { draw(); } catch (err) { api.broke(err); }
      });
    }
    var watch = null, top = document.getElementById('app-topbar');
    if (root.ResizeObserver && top) { watch = new root.ResizeObserver(function () { if (html.hasAttribute('data-dmz')) { measure(); if (z.size === 'bar' && frame) fit(); } }); watch.observe(top); }

    // A card may fetch what it holds after it opened, so the fold-out finds its
    // place again when its card grows.
    var grown = root.ResizeObserver ? new root.ResizeObserver(function () { if (pop && frame && !part('pop').hidden) hang(part('pop')); }) : null;
    function follow() {
      if (!grown) return;
      grown.disconnect();
      var s = pop && part('popb').firstElementChild;
      if (s) grown.observe(s);
    }

    // leave puts every card back in its column and the page as it was; the
    // choice is kept, so draw() brings the new screen up again.
    function leave() {
      pop = popAt = null;
      edit = false;
      // Home in the order the server drew them, which the keyboard follows.
      (first || have()).forEach(function (id) {
        var s = api.sectionEl(id);
        if (!s) return;
        s.style.order = '';
        api.homeCard(s);
        s.parentNode.appendChild(s);
      });
      first = null;
      dock.querySelectorAll('.dms-hrow > .dmz-face, .pls-av > img').forEach(function (n) { n.remove(); });
      if (sky) sky.remove();
      if (frame) frame.remove();
      frame = null;
      html.removeAttribute('data-dmz');
      html.classList.remove('dmz-dragging');
      html.style.removeProperty('--dmz-l');
      ['data-dmz', 'data-dmz-full', 'data-dmz-face', 'data-dmz-edit', 'data-dmz-fight', 'data-dmz-home'].forEach(function (a) { dock.removeAttribute(a); });
      dock.style.removeProperty('--dmz-x');
      dock.style.removeProperty('--dmz-y');
    }

    return {
      draw: draw,
      open: open,
      leave: leave,
      docked: function (out) {
        // Tucked, the page gets its whole room back.
        if (!out) { html.removeAttribute('data-dmz'); return; }
        html.setAttribute('data-dmz', z.size);
        dock.setAttribute('data-dmz', z.size);
        measure();
        if (frame) later();
      },
      // away is where the dock goes as it folds away at this size.
      away: function () {
        return z.size === 'bar' ? { transform: 'translateY(-100%)', opacity: 1 } : z.size === 'side' ? { transform: 'translateX(100%)', opacity: 1 } : { transform: 'none', opacity: 0 };
      },
      // escape closes the nearest thing first: the fold-out, then the full
      // screen. inside says whether the keyboard is on the screen.
      escape: function (inside) {
        if (pop && inside) { act('close'); return true; }
        if (z.size === 'full') { resize(z.last); return true; }
        return false;
      },
      destroy: function () {
        if (tick) root.cancelAnimationFrame(tick);
        tick = 0;
        offs.forEach(function (off) { off(); });
        offs = [];
        if (watch) watch.disconnect();
        if (grown) grown.disconnect();
        if (sky && C.destroyWidget) C.destroyWidget(sky);
        leave();
        sky = null;
      }
    };
  };
})(typeof window !== 'undefined' ? window : null);
