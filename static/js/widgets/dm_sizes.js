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
 * dm_screen.js fetches this file when the screen is first out, and puts the
 * old one in its place if anything here throws (api.broke). destroy()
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
    player: [['At the table', ['hero', 'fight', 'trackers', 'hand', 'tray', 'rolls', 'rules']], ['Between scenes', ['hero', 'world', 'tonight', 'party', 'notes']]]
  };
  var AUTO = {
    dm: ['world', 'hurt', 'fight', 'decks', 'tray', 'reveal', 'notes', 'rules', 'adventures', 'worldturn', 'mysteries', 'homebrew'],
    player: ['hero', 'fight', 'world', 'hand', 'trackers', 'tonight', 'tray', 'rolls', 'party', 'rules', 'notes']
  };
  var ON_SHEET = ['tonight', 'rolls', 'hand', 'dice', 'tray'];
  var AUTO_MAX = 6;
  // The full screen's own tabs; every other card is under More.
  var TABS = { dm: ['rules', 'decks', 'tray', 'notes'], player: ['rules', 'hand', 'tray', 'notes'] };
  // The Horizon's three sets of columns. A card named nowhere joins the last.
  var COLS = {
    dm: { now: [['fight'], ['reveal', 'notes'], ['rules'], ['worldturn']], play: [['decks'], ['tray']], world: [['world'], ['adventures'], ['mysteries'], ['party', 'homebrew']] },
    player: { now: [['hero', 'fight'], ['rules'], ['tonight', 'trackers'], ['notes']], play: [['hand'], ['tray'], ['rolls'], ['dice']], world: [['world'], ['party']] }
  };
  var SETS = [['now', 'Tonight'], ['play', 'Cards and dice'], ['world', 'The world']];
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
      bar: ids(v.bar), keep: ids(v.keep), never: ids(v.never), order: ids(v.order), hide: ids(v.hide), pin: ids(v.pin), off: ids(v.off), pos: pos,
      set: COLS.dm[v.set] ? v.set : 'now',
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
    if (z.fill === 'hand') return z.bar.filter(has);
    if (z.fill === 'tpl') return TEMPLATES[who][z.tpl][1].filter(has);
    // Filling itself: what the person keeps always shows, what they took off
    // never does, and the rest take the room that is left.
    var kept = z.keep.filter(has), room = Math.max(0, AUTO_MAX - kept.length);
    var auto = AUTO[who].filter(function (id) { return has(id) && (kept.indexOf(id) >= 0 || (z.never.indexOf(id) < 0 && room-- > 0)); });
    return auto.concat(kept.filter(function (id) { return auto.indexOf(id) < 0; }));
  }

  // columns is where the Horizon puts the cards it has: the set each belongs
  // to, and its column in that set.
  function columns(who, list) {
    var out = {}, sets = COLS[who];
    Object.keys(sets).forEach(function (k) { sets[k].forEach(function (col, i) { col.forEach(function (id) { if (list.indexOf(id) >= 0) out[id] = { set: k, col: i + 1 }; }); }); });
    list.forEach(function (id) { if (!out[id]) out[id] = { set: 'world', col: 4 }; });
    return out;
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

  var pure = { cleanChoice: cleanChoice, ordered: ordered, moved: moved, barPieces: barPieces, worst: worst, places: places, columns: columns, lineLeft: lineLeft, TEMPLATES: TEMPLATES, AUTO: AUTO };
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
    var frame = null, first = null, sky = null, skyFor = '', drag = null, lift = null, tick = 0, ate = false, spare = [];
    var offs = [];

    function on(target, type, fn, opts) {
      var safe = function (e) { try { fn(e); } catch (err) { api.broke(err); } };
      target.addEventListener(type, safe, opts);
      offs.push(function () { target.removeEventListener(type, safe, opts); });
    }

    function save() { api.write(api.key, z); }

    // A phone has one size, the list over the whole page; the size kept for a
    // wider window waits. input.css and dm_sizes.css draw the same line.
    var small = root.matchMedia('(max-width: 700px)');
    function sizeNow() { return small.matches ? 'phone' : z.size; }

    // ---- What the cards say ------------------------------------------

    function have() {
      var r = api.root(), out = [];
      if (r) r.querySelectorAll('[data-dms-open]').forEach(function (b) { out.push(b.getAttribute('data-dms-open')); });
      // A player's phone has these on the Table's sheet, at its foot.
      if (api.player && html.hasAttribute('data-tt-sheet')) out = out.filter(function (id) { return ON_SHEET.indexOf(id) < 0; });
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
      if (f) {
        // A player is told who is up; the fight has no name for them.
        var up = api.player ? (f.lines.filter(function (l) { return l.now; })[0] || {}).name : f.name;
        return 'Round ' + f.round + (up ? ', ' + up : '');
      }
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

    // turns is the fight as a player's own card was sent it: no numbers but
    // the ones their heroes already show on this screen.
    function turns() {
      var s = api.sectionEl('fight'), b = s && s.querySelector('[data-pls-fight][data-on="true"]');
      if (!b) return null;
      var known = {}, me = mine(), pool = b.getAttribute('data-pool');
      party().forEach(function (h) { known[h.id] = h; });
      return {
        name: 'The fight', round: b.getAttribute('data-round'), next: null,
        pools: pool ? [[b.getAttribute('data-pool-label'), pool]] : [],
        lines: Array.prototype.map.call(b.querySelectorAll('[data-pf-line]'), function (l) {
          var name = l.getAttribute('data-name') || '', foe = l.getAttribute('data-foe') === 'true';
          var h = foe ? {} : known[l.getAttribute('data-entity')] || (me && me.name === name ? me : {});
          return { id: l.getAttribute('data-pf-line'), name: name, foe: foe, face: h.face || '', num: h.num || '', low: !!h.low, pct: h.pct === undefined ? null : h.pct, now: l.getAttribute('data-now') === 'true', done: l.getAttribute('data-done') === 'true', conds: h.conds || '' };
        })
      };
    }

    // fight is the running fight as the Fight card holds it, or null.
    function fight() {
      if (api.player) return turns();
      var s = api.sectionEl('fight'), w = s && s.querySelector('.erun'), S = w && w._erun, H = root.EncounterRunHelpers;
      if (!S || !S.run || !H || (S.mode !== 'run' && S.mode !== 'sides')) return null;
      var run = S.run, known = {}, next = null;
      party().forEach(function (h) { known[h.id] = h; });
      w.querySelectorAll('[data-act="next"], [data-act="next-round"]').forEach(function (b) { if (!b.hidden) next = b; });
      return {
        name: run.name, round: run.round, next: next,
        pools: [[run.partyLabel, run.party], [run.directorLabel, run.director]].filter(function (p) { return p[0] && p[1] !== null && p[1] !== undefined; }),
        lines: H.shown(run).map(function (l) {
          var h = known[l.entityId] || {};
          return { id: l.id, name: l.name, foe: l.kind !== 'hero', face: h.face || '', num: h.num || '', low: !!h.low, pct: lineLeft(l), now: run.turn === l.id, done: !!l.acted, conds: l.conds.join(', ') };
        })
      };
    }

    // ---- Small pieces of markup --------------------------------------

    function face(h, cls) {
      // First and last word, so "River ogre A" and "River ogre B" differ.
      var all = (h.name || '?').trim().split(/\s+/), words = (all[0].charAt(0) + (all.length > 1 ? all[all.length - 1].charAt(0) : '')).toUpperCase();
      return '<span class="dmz-face ' + (cls || '') + '" aria-hidden="true">' + (h.face ? '<img src="' + esc(h.face) + '" alt="" loading="lazy">' : esc(words)) + '</span>';
    }
    function meter(h) {
      if (h.pct === null) return '';
      var low = h.low !== undefined && !h.foe ? h.low : h.pct <= 50;
      return '<span class="dmz-meter" aria-hidden="true"><span class="' + (low ? 'is-low' : '') + '" style="width:' + h.pct + '%"></span></span>';
    }

    function tools() {
      function size(id, name) {
        var is = sizeNow() === id || (id === 'side' && sizeNow() === 'win');
        var words = id === 'side' && sizeNow() === 'win' ? 'Put it back at the side' : name;
        return '<button type="button" class="dmz-ic" data-z="size:' + id + '" aria-pressed="' + is + '" aria-label="' + words + '" title="' + words + '">' + GLYPH[id] + '</button>';
      }
      var hand = C.raisedHand && !edit ? C.raisedHand.html('dmz-ic') : '', one = sizeNow() === 'phone';
      return hand +
        (edit && !one ? '<button type="button" class="dmz-ic" data-z="look" aria-pressed="' + (pop === 'look') + '" aria-label="Change the look" title="Change the look">' + fa('palette') + '</button>' : '') +
        '<button type="button" class="dmz-ic" data-z="edit" aria-pressed="' + edit + '" aria-label="' + (edit ? 'Done changing this screen' : 'Change this screen') + '" title="' + (edit ? 'Done' : 'Change this screen') + '">' + fa(edit ? 'check' : 'pencil') + '</button>' +
        (one ? '' : size('bar', 'As a bar') + size('side', 'At the side') + size('full', 'Full screen')) +
        '<button type="button" class="dmz-ic" data-dms-tuck aria-label="Fold the screen away" title="Fold away">' + fa('minus') + '</button>';
    }

    function when(w, cls) {
      if (!w) return '';
      // In the dial the time has a line of its own, so a long date never breaks.
      var apart = cls === 'is-two', under = (apart ? [w.time, w.weather] : [w.weather]).filter(Boolean).join(', ');
      return '<div class="dmz-when ' + (cls || '') + '"><b>' + esc(w.date) + (w.time && !apart ? ', ' + esc(w.time) : '') + '</b>' + (under ? '<span>' + esc(under) + '</span>' : '') + '</div>';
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
      var box = function (p) { return '<div class="dmz-' + p + '" data-part="' + p + '"></div>'; };
      frame.innerHTML = ['strip', 'head', 'steps', 'left', 'mid'].map(box).join('') + '<div class="dmz-scroll">' + box('main') + box('rows') + '</div>' + box('tabs') + box('right') +
        '<div class="dmz-cols">' + ['c1', 'c2', 'c3', 'c4'].map(box).join('') + '</div>' + box('add') +
        '<div class="dmz-pop" data-part="pop" role="region" hidden><div class="dmz-pop-h" data-part="poph"></div><div class="dmz-pop-x" data-part="popx"></div><div class="dmz-pop-b" data-part="popb"></div></div>';
      part('strip').innerHTML = '<div class="dmz-faces" data-part="faces"></div><div class="dmz-tools" data-part="bartools"></div>';
      part('head').innerHTML = '<div class="dmz-sky" data-part="sky" aria-hidden="true"></div><div data-part="when"></div><div class="dmz-tools" data-part="headtools"></div>';
      r.appendChild(frame);
      // The Fight card's own widget holds the fight (a player's keeps their
      // turn order fresh), so it starts with the screen rather than when the
      // card is first opened.
      var f = api.sectionEl('fight');
      if (f && C.mountWidgets) C.mountWidgets(f);
    }

    // skyInto keeps one painted sky and moves it to where it is shown now.
    function skyInto(box) {
      var w = world(), key = w ? [w.campaign, w.cal, w.date, w.time].join('/') : '';
      if (!box || !key) { if (sky) sky.remove(); return; }
      if (!sky || skyFor !== key) {
        // The sky reads its hour once, so a new hour is a new sky. The old one
        // stays underneath until the new one has painted.
        var was = sky, gone = function () { if (!was) return; if (C.destroyWidget) C.destroyWidget(was); was.remove(); was = null; };
        sky = document.createElement('div');
        sky.className = 'header-sky';
        sky.setAttribute('data-widget', 'header-sky');
        sky.setAttribute('data-campaign-id', w.campaign);
        sky.setAttribute('data-calendar-id', w.cal);
        sky.innerHTML = '<canvas></canvas>';
        skyFor = key;
        sky.addEventListener('chronicle:sky', gone, { once: true });
        setTimeout(gone, 2500);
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
        // A player's empty cards wait in the list, not on the bar.
        if (api.player && id === 'fight') return !!fight() && list.indexOf(id) >= 0;
        if (api.player && id === 'trackers') return list.indexOf(id) >= 0 && !!api.sectionEl(id).querySelector('[data-pls-trackers] li');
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
      if (api.player) return '';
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
      put(part('faces'), turns ? turnFace(f) : barPieces(z, who, has(list)).map(piece).join('') +
        (edit ? '' : '<button type="button" class="dmz-pc dmz-more" data-z="pc:more" data-to="more" aria-expanded="' + (pop === 'more') + '" hidden></button>') || '<span class="dmz-none">Nothing on the bar yet. Add pieces below.</span>');
      skyInto(part('thumb'));
      part('faces').setAttribute('data-face', is);
      if (was && was !== is && !api.reduce() && part('faces').animate) {
        part('faces').animate([{ transform: 'translateY(' + (turns ? '-' : '') + '60%)', opacity: 0 }, { transform: 'none', opacity: 1 }], { duration: api.ms(), easing: 'cubic-bezier(.2,.8,.2,1)' });
      }
      put(part('bartools'), (f && !edit ? '<span class="dmz-swap"><button type="button" class="dmz-ic" data-z="face:act" ' + (turns ? '' : 'disabled') + ' aria-label="Show the bar" title="Show the bar">' + fa('chevron-up') + '</button>' +
        '<button type="button" class="dmz-ic" data-z="face:turns" ' + (turns ? 'disabled' : '') + ' aria-label="Show the turn order" title="Show the turn order">' + fa('chevron-down') + '</button></span>' : '') + tools());
      fit();
    }

    // fit gives the strip what it has room for. Between fights the last pieces
    // step aside under "+2", the ones the person keeps going last. In a fight
    // everyone stays: smaller, then on a row of their own, then faces alone.
    function fit() {
      var box = part('faces');
      if (!box) return;
      dock.removeAttribute('data-dmz-tight');
      if (box.getAttribute('data-face') === 'turns') {
        var row = box.querySelector('.dmz-order'), over = function () { return row && row.scrollWidth > row.clientWidth + 1; };
        for (var t = 1; t < 4 && over(); t++) dock.setAttribute('data-dmz-tight', String(t));
        var cur = over() && row.querySelector('.is-now');
        if (cur) row.scrollLeft = cur.offsetLeft - row.offsetLeft - (row.clientWidth - cur.offsetWidth) / 2;
        return;
      }
      var more = box.querySelector('.dmz-more'), idOf = function (c) { return c.getAttribute('data-z').replace(/^\w+:/, ''); };
      var all = Array.prototype.filter.call(box.children, function (c) { return c !== more && c.hasAttribute('data-z'); });
      all.forEach(function (c) { c.hidden = false; });
      spare = [];
      if (!more) return;
      more.hidden = true;
      var last = all.slice().reverse(), kept = function (c) { return z.fill === 'hand' || z.keep.indexOf(idOf(c)) >= 0; };
      last = last.filter(function (c) { return !kept(c); }).concat(last.filter(kept));
      for (var i = 0; i < last.length - 1 && box.scrollWidth > box.clientWidth + 1; i++) {
        last[i].hidden = true;
        spare.push(last[i].getAttribute('data-to'));
        more.hidden = false;
        more.innerHTML = '<b>+' + spare.length + '</b>';
        more.setAttribute('aria-label', spare.length + ' more');
      }
      spare.reverse();
    }

    // slots says where each card goes at this size: a box for the ones on
    // show, nothing for the ones at home.
    function slots(list) {
      var out = {}, seen = function (id) { return list.indexOf(id) >= 0; };
      if (wide() && !edit) {
        [api.player ? 'hero' : 'party'].concat(z.pin).filter(seen).forEach(function (id) { out[id] = 'main'; });
      }
      if (sizeNow() === 'full') {
        var on = list.filter(function (id) { return z.off.indexOf(id) < 0; });
        if (z.full === 'horizon') {
          var at = columns(who, on);
          on.forEach(function (id) { if (at[id].set === z.set) out[id] = 'c' + at[id].col; });
        } else {
          (api.player ? ['hero', 'rolls'] : ['fight', 'reveal']).forEach(function (id) { if (on.indexOf(id) >= 0) out[id] = 'left'; });
          if (z.full === 'folding' && on.indexOf('party') >= 0) out.party = 'main';
          var rest = list.filter(function (id) { return !out[id]; }), tabs = TABS[who].filter(function (id) { return rest.indexOf(id) >= 0; });
          if (rest.indexOf(z.tab) < 0) z.tab = tabs[0] || rest[0] || '';
          if (z.tab && tabs.indexOf(z.tab) < 0) tabs.push(z.tab);
          if (z.tab) out[z.tab] = 'right';
          out._tabs = tabs;
          out._more = rest.filter(function (id) { return tabs.indexOf(id) < 0; });
        }
      }
      if (isCard(pop) && !out[pop]) out[pop] = 'popb';
      return out;
    }
    function wide() { var n = sizeNow(); return n === 'side' || n === 'win' || n === 'phone'; }
    function isCard(id) { return !!id && id !== 'edit' && id !== 'look' && id !== 'more'; }

    function place(list, at) {
      have().forEach(function (id) {
        var s = api.sectionEl(id), box = at[id] ? part(at[id]) : null;
        if (!s) return;
        var off = s.querySelector('.dmz-off');
        var key = box && ((edit && sizeNow() === 'full' && at[id] !== 'right' && at[id] !== 'popb' && 'off') || (wide() && at[id] === 'main' && z.pin.indexOf(id) >= 0 && 'unpin'));
        if (off && off.getAttribute('data-z') !== key + ':' + id) { off.remove(); off = null; }
        if (key && !off) {
          var say = key === 'off' ? 'Take ' + title(id) + ' off' : 'Back to the list';
          s.querySelector('.dms-sec-h').insertAdjacentHTML('beforeend', '<button type="button" class="dmz-ic dmz-off" data-z="' + key + ':' + id + '" aria-label="' + esc(say) + '" title="' + esc(say) + '">' + fa('xmark') + '</button>');
        }
        if (!box) { api.homeCard(s); s.hidden = true; return; }
        if (s.parentNode !== box) box.appendChild(s);
        // A card with a place of its own folds as it always did; one that was
        // just opened is shown whole.
        var whole = at[id] === 'popb' || at[id] === 'right' || /^c\d$/.test(at[id]) || !api.isFolded(id);
        s.hidden = false;
        s.style.order = String(list.indexOf(id));
        s.classList.toggle('dms-folded', !whole);
        var fold = s.querySelector('[data-dms-fold]'), body = s.querySelector('.dms-sec-b');
        if (fold) fold.setAttribute('aria-expanded', String(whole));
        if (body) body.hidden = !whole;
        if (whole && C.mountWidgets) C.mountWidgets(s);
      });
    }

    function word(key, words) { return '<button type="button" class="dmz-word" data-z="' + key + '">' + esc(words) + '</button>'; }
    function rowHTML(key, id, open) {
      var n = badge(id);
      return '<button type="button" class="dmz-row" data-z="' + key + ':' + id + '" aria-expanded="' + !!open + '"><b>' + esc(title(id)) + (n ? ' <em class="dmz-n">' + esc(n) + '</em>' : '') + '</b><span>' + esc(summary(id)) + '</span>' + fa('chevron-left') + '</button>';
    }

    // rows is the list at the side. The pencil edits it where it is: a grip to
    // move each line, a cross to take it off, and what is off to add again.
    function rows(list, at) {
      var off = have().filter(function (id) { return list.indexOf(id) < 0; });
      if (!edit) {
        return list.filter(function (id) { return at[id] !== 'main' && !(id === 'world' && !summary(id)); }).map(function (id) { return rowHTML('row', id, pop === id); }).join('') +
          (off.length ? '<button type="button" class="dmz-row" data-z="row:more" aria-expanded="' + (pop === 'more') + '"><b>More</b><span>' + off.length + ' not in the list</span>' + fa('chevron-left') + '</button>' : '');
      }
      return '<div data-list>' + list.map(function (id) {
        var name = esc(title(id));
        return '<div class="dmz-row is-ed" data-ed="' + id + '"><button type="button" class="dmz-grip" data-z="grip:' + id + '" aria-label="Move ' + name + ' with the arrow keys" title="Drag to move">' + fa('grip-vertical') + '</button><b>' + name + '</b>' +
          '<button type="button" class="dmz-ic" data-z="hide:' + id + '" aria-label="Take ' + name + ' off" title="Take it off">' + fa('xmark') + '</button></div>';
      }).join('') + '</div><div class="dmz-addl"><p class="dmz-lbl">Add</p><div class="dmz-words">' +
        (off.map(function (id) { return word('unhide:' + id, title(id)); }).join('') || '<span class="dmz-hint">Everything is in the list.</span>') + '</div>' + foot() + '</div>';
    }

    // mid is the middle of the full screen: the date over the sky with
    // everyone round it, or the fight while one is on.
    function mid(f) {
      var w = world(), people = (f ? f.lines : everyone()).slice(0, 14), at = z.full === 'dial' ? places(people.length) : [];
      var cur = f && f.lines.filter(function (l) { return l.now; })[0];
      var faces = people.map(function (h, i) {
        var pos = at[i] ? ' style="--x:' + at[i].x + ';--y:' + at[i].y + '"' : '';
        return '<button type="button" class="dmz-p' + (h.now ? ' is-now' : '') + (h.done ? ' is-done' : '') + (h.foe ? ' is-foe' : '') + '"' + pos + ' data-z="' + (f ? 'line:' : 'hero:') + esc(h.id) + '">' + face(h, 'is-l') +
          '<b>' + esc(h.name) + '</b>' + (z.full === 'horizon' ? meter(h) : '') + '<span class="' + (h.low ? 'is-low' : '') + '">' + esc(h.num) + '</span>' + (h.conds ? '<em>' + esc(h.conds) + '</em>' : '') + '</button>';
      }).join('');
      var words = f ? '<div class="dmz-when"><b>Round ' + f.round + '</b><span>' + esc(cur ? cur.name : f.name) + '</span></div><div class="dmz-pools">' +
        f.pools.map(function (p) { return '<span>' + esc(p[0]) + ' <b>' + esc(p[1]) + '</b></span>'; }).join('') + '</div>' + goButton(f) : when(w, z.full === 'dial' ? 'is-two' : '') + steps();
      return '<div class="dmz-disc" data-part="disc" aria-hidden="true"></div><div class="dmz-say">' + words + '</div><div class="dmz-ring' + (people.length > 8 ? ' is-many' : '') + '" role="group" aria-label="' + (f ? 'Turn order' : 'The party') + '">' + faces + '</div>';
    }

    function pieceName(id) { return id === 'hurt' ? 'Whoever is hurt most' : title(id); }

    // editHTML hangs under the bar: what is not on it yet, as words.
    function editHTML() {
      var can = has(have()), on = barPieces(z, who, can);
      var left = AUTO[who].concat(ordered(have(), z.order)).filter(function (id, i, a) { return a.indexOf(id) === i && can(id) && on.indexOf(id) < 0; });
      return (z.fill === 'auto' ? '<p class="dmz-hint">This bar fills itself. Add a piece and it always shows. Take one off and it stays off.</p>' : '') +
        '<div class="dmz-words">' + (left.map(function (id) { return word('add:' + id, pieceName(id)); }).join('') || '<span class="dmz-hint">Everything is on the bar.</span>') + '</div>' + foot();
    }

    // moreHTML lists the cards that have no place of their own just now.
    function moreHTML(list, at) {
      var l = sizeNow() === 'bar' ? spare : sizeNow() === 'full' ? at._more || [] : have().filter(function (id) { return list.indexOf(id) < 0; });
      return l.map(function (id) { return rowHTML('to', id); }).join('');
    }

    function foot() {
      return '<div class="dmz-foot"><span class="dmz-hint">Only your own screen changes.</span></div>';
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
      var now = sizeNow();
      if (html.getAttribute('data-dmz') !== now) { html.setAttribute('data-dmz', now); measure(); }
      dock.setAttribute('data-dmz', now);
      if (sizeNow() === 'full') dock.setAttribute('data-dmz-full', z.full); else dock.removeAttribute('data-dmz-full');
      dock.toggleAttribute('data-dmz-edit', edit);
      var list = shownIds();
      if (isCard(pop) && have().indexOf(pop) < 0) pop = popAt = null;
      var f = fight(), at = slots(list);
      dock.toggleAttribute('data-dmz-fight', !!f);
      if (sizeNow() === 'bar') drawBar(f);
      else {
        put(part('when'), sizeNow() === 'full' && z.full === 'dial' ? '' : when(world()) || '<div class="dmz-when"><b>' + (api.player ? 'My screen' : esc(gm()) + ' Screen') + '</b></div>');
        put(part('headtools'), tools());
        put(part('steps'), (sizeNow() === 'full' && z.full === 'dial') || (edit && wide()) ? '' : steps());
        put(part('rows'), sizeNow() === 'full' ? '' : rows(list, at));
        put(part('mid'), sizeNow() === 'full' && z.full !== 'folding' ? mid(f) : sizeNow() === 'full' && f ? '<div class="dmz-say is-line"><b>Round ' + f.round + '</b>' + goButton(f) + '</div>' : '');
        put(part('tabs'), sizeNow() === 'full' ? tabs(at) : '');
        put(part('add'), sizeNow() === 'full' && edit ? '<b>Add</b><div class="dmz-words">' + (z.off.filter(function (id) { return list.indexOf(id) >= 0; }).map(function (id) { return word('on:' + id, title(id)); }).join('') ||
          '<span class="dmz-hint">Everything is here. Press × on what you don’t want.</span>') + '</div>' : '');
        part('tabs').setAttribute('role', 'tablist');
        skyInto(sizeNow() === 'full' && z.full === 'dial' ? part('disc') : part('sky'));
      }
      faces();
      place(list, at);
      drawPop(list, at);
      api.refreshParty();
    }

    function gm() { return C.gmTerm ? C.gmTerm() : 'GM'; }

    function tabs(at) {
      if (z.full === 'horizon') {
        return SETS.map(function (t) { return '<button type="button" role="tab" data-z="set:' + t[0] + '" aria-selected="' + (t[0] === z.set) + '">' + t[1] + '</button>'; }).join('');
      }
      return at._tabs.map(function (id) {
        return '<button type="button" role="tab" data-z="tab:' + id + '" aria-selected="' + (id === z.tab) + '">' + esc(title(id)) + (badge(id) ? ' <em class="dmz-n">' + esc(badge(id)) + '</em>' : '') + '</button>';
      }).join('') + (at._more.length ? '<button type="button" data-z="tabs" aria-expanded="' + (pop === 'more') + '">More ' + fa('chevron-down') + '</button>' : '');
    }

    function drawPop(list, at) {
      if (pop === 'more' && !moreHTML(list, at)) pop = popAt = null;
      var box = part('pop'), is = !!pop && (!isCard(pop) || slotOf(pop) === 'popb');
      var was = box.getAttribute('data-for');
      box.hidden = !is;
      if (!is) { box.removeAttribute('data-for'); put(part('popx'), ''); return; }
      var name = pop === 'edit' ? 'Add to the bar' : pop === 'look' ? 'The look' : pop === 'more' ? 'More' : title(pop);
      box.setAttribute('data-for', pop);
      box.setAttribute('aria-label', name);
      var stay = wide() && isCard(pop) && pop !== 'tray' && list.indexOf(pop) >= 0;
      put(part('poph'), pop === 'edit' ? '' : '<b>' + esc(name) + '</b>' + (stay ? word('pin:' + pop, 'Keep in the list') : '') + '<button type="button" class="dmz-ic" data-z="close" aria-label="Close" title="Close">' + fa('xmark') + '</button>');
      put(part('popx'), pop === 'edit' ? editHTML() : pop === 'look' ? lookHTML() : pop === 'more' ? moreHTML(list, at) : '');
      hang(box);
      if (was !== pop) follow();
      if (was !== pop && !api.reduce() && box.animate) {
        box.animate([{ opacity: 0, transform: sizeNow() === 'bar' || sizeNow() === 'full' ? 'translateY(-8px)' : 'translateX(12px)' }, { opacity: 1, transform: 'none' }], { duration: api.ms(), easing: 'cubic-bezier(.2,.8,.2,1)' });
      }
    }
    function slotOf(id) { var s = api.sectionEl(id), p = s && s.parentNode; return p && p.getAttribute ? p.getAttribute('data-part') : null; }

    // hang puts the fold-out under the piece it came from on the bar, and
    // beside its row at the side, always inside the window.
    function hang(box) {
      var d = dock.getBoundingClientRect(), from = null;
      box.style.left = box.style.right = box.style.top = box.style.maxHeight = box.style.width = '';
      if (sizeNow() === 'phone') return; // it covers the list
      if (popAt) from = Array.prototype.filter.call(frame.querySelectorAll('[data-z]'), function (b) { return b.getAttribute('data-z') === popAt; })[0];
      if (sizeNow() === 'full') {
        var t = pop === 'more' && from && from.getBoundingClientRect();
        if (t) { box.style.width = '300px'; box.style.top = Math.round(t.bottom + 6) + 'px'; box.style.right = Math.round(Math.max(16, root.innerWidth - t.right - 120)) + 'px'; }
        return;
      }
      if (pop === 'edit') { box.style.left = '14px'; box.style.width = 'max-content'; return; }
      var f = from ? from.getBoundingClientRect() : null, want = pop === 'fight' || pop === 'decks' || pop === 'look' ? 460 : 360;
      if (sizeNow() === 'bar') {
        var w = Math.min(want, d.width - 16), left = f ? f.left - d.left : d.width - w - 8;
        box.style.width = w + 'px';
        box.style.left = Math.round(Math.max(8, Math.min(left, d.width - w - 8))) + 'px';
        box.style.maxHeight = Math.round(root.innerHeight - d.bottom - 24) + 'px';
        return;
      }
      // Loose, it opens on whichever side has the room.
      var right = sizeNow() === 'win' && d.left < root.innerWidth - d.right, room = (right ? root.innerWidth - d.right : d.left) - 16;
      box.style.width = Math.max(240, Math.min(want, room)) + 'px';
      box.style[right ? 'left' : 'right'] = '100%';
      var h = Math.min(box.scrollHeight, root.innerHeight - 24), top = f ? f.top - 8 : d.top;
      top = Math.max(sizeNow() === 'side' ? d.top : 8, Math.min(top, root.innerHeight - h - 12));
      box.style.top = Math.round(top - d.top) + 'px';
      box.style.maxHeight = Math.round(root.innerHeight - top - 12) + 'px';
    }

    // ---- What a press does -------------------------------------------

    function setPop(id, from) {
      if (pop === id && id !== 'edit' && id !== 'look') { pop = popAt = null; } else { pop = id; popAt = from || null; }
    }

    function resize(to) {
      if (to === 'side' && sizeNow() === 'side') return;
      if (sizeNow() !== 'full') z.last = z.size;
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
      if (sizeNow() === 'full' && z.full === 'horizon' && z.off.indexOf(id) < 0) { z.set = columns(who, shownIds())[id].set; pop = popAt = null; save(); }
      else if (sizeNow() === 'full' && (at._tabs || []).concat(at._more || []).indexOf(id) >= 0) { z.tab = id; pop = popAt = null; save(); }
      else if (at[id] && at[id] !== 'popb') api.setFolded(id, false);
      else { pop = id; popAt = from || (sizeNow() === 'bar' ? 'pc:' + id : 'row:' + id); }
      draw();
      var s = api.sectionEl(id);
      if (s && s.scrollIntoView) s.scrollIntoView({ block: 'nearest' });
    }

    function without(list, v) { return list.filter(function (x) { return x !== v; }); }
    // startHand turns what the bar shows now into the person's own list.
    function startHand() {
      if (z.fill !== 'hand') { z.bar = barPieces(z, who, has(have())); z.fill = 'hand'; }
    }

    function act(key, b) {
      var i = key.indexOf(':'), k = i < 0 ? key : key.slice(0, i), v = i < 0 ? '' : key.slice(i + 1);
      if (k === 'size') { resize(v); return; }
      if (k === 'close') { var back = popAt; if (pop === 'look') { act('look'); return; } pop = popAt = null; draw(); focusOn(back || 'edit'); return; }
      if (k === 'edit') { edit = !edit; pop = edit && sizeNow() === 'bar' ? 'edit' : null; popAt = null; draw(); return; }
      if (k === 'look') { pop = pop === 'look' ? (sizeNow() === 'bar' ? 'edit' : null) : 'look'; popAt = null; draw(); return; }
      if (k === 'pc') { setPop(b.getAttribute('data-to'), key); draw(); return; }
      if (k === 'row') { setPop(v, key); draw(); return; }
      if (k === 'to') { open(v, pop === 'more' ? popAt : key); return; }
      if (k === 'tabs') { setPop('more', key); draw(); return; }
      if (k === 'set') { z.set = v; save(); draw(); return; }
      if (k === 'tab') { z.tab = v; save(); draw(); return; }
      if (k === 'face') { z.face = v; pop = popAt = null; save(); draw(); focusOn('face:' + (v === 'act' ? 'turns' : 'act')); return; }
      if (k === 'step') { press(api.sectionEl('world'), '[data-step="' + v + '"]'); return; }
      if (k === 'next') { var f = fight(); if (f && f.next) f.next.click(); return; }
      if (k === 'line') { if (sizeNow() === 'bar' && pop === 'fight' && popAt === key) { pop = popAt = null; draw(); return; } open('fight', key); toLine(v); return; }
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
      if (k === 'rm' || k === 'add') {
        if (z.fill === 'auto') { z.keep = without(z.keep, v); z.never = without(z.never, v); (k === 'add' ? z.keep : z.never).push(v); }
        else { startHand(); z.bar = without(z.bar, v); if (k === 'add') z.bar.push(v); }
      }
      if (k === 'hide') z.hide = without(z.hide, v).concat([v]);
      if (k === 'unhide') z.hide = without(z.hide, v);
      if (k === 'off') z.off = without(z.off, v).concat([v]);
      if (k === 'on') z.off = without(z.off, v);
      if (k === 'pin') { z.pin = without(z.pin, v).concat([v]); pop = popAt = null; api.setFolded(v, false); }
      if (k === 'unpin') z.pin = without(z.pin, v);
      save();
      draw();
      if (/^(rm|add|hide|unhide|off|on)$/.test(k)) focusOn('edit');
      if (k === 'pin') focusOn('unpin:' + v);
      if (k === 'unpin') focusOn('row:' + v);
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
      var s = api.sectionEl('fight'), S = s.querySelector('.erun'), n = api.player ? s.querySelector('[data-pf-line="' + id + '"]') : S && S._erun && S._erun.nodes[id];
      if (n && n.scrollIntoView) n.scrollIntoView({ block: 'nearest' });
    }

    // ---- Where the dock sits -----------------------------------------

    // measure keeps the bar under the top bar whatever the sidebar does, and a
    // loose panel inside the window.
    function measure() {
      var bar = document.getElementById('app-topbar'), b = bar ? bar.getBoundingClientRect() : { left: 0 };
      html.style.setProperty('--dmz-l', Math.round(Math.max(0, b.left)) + 'px');
      if (sizeNow() !== 'win') return;
      var p = z.pos || { x: root.innerWidth - 328 - 72, y: 84 }, w = dock.offsetWidth || 328;
      p = { x: Math.max(8, Math.min(p.x, root.innerWidth - w - 8)), y: Math.max(8, Math.min(p.y, root.innerHeight - 160)) };
      dock.style.setProperty('--dmz-x', Math.round(p.x) + 'px');
      dock.style.setProperty('--dmz-y', Math.round(p.y) + 'px');
    }

    // The date's row drags: out of the side it comes loose, and loose it goes
    // back when let go at the window's right edge.
    function down(e) {
      if (e.button !== 0 || (sizeNow() !== 'side' && sizeNow() !== 'win')) return;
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
        if (sizeNow() === 'side') { z.size = 'win'; z.last = 'win'; pop = popAt = null; draw(); drag.dx = Math.min(drag.dx, 300); }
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

    // A line in the edited list moves by its grip: dragged, or with the arrows.
    function liftRow(e) {
      var g = e.button === 0 && e.target.closest && e.target.closest('.dmz-grip');
      if (!g) return;
      e.preventDefault();
      g.focus({ preventScroll: true });
      lift = { id: e.pointerId, row: g.closest('[data-ed]') };
      lift.row.classList.add('is-up');
      html.classList.add('dmz-dragging');
    }
    function moveRow(e) {
      if (!lift || e.pointerId !== lift.id) return;
      e.preventDefault();
      var box = lift.row.parentNode, before = Array.prototype.filter.call(box.children, function (r) {
        if (r === lift.row) return false;
        var b = r.getBoundingClientRect();
        return e.clientY < b.top + b.height / 2;
      })[0] || null;
      if (before !== lift.row.nextElementSibling) box.insertBefore(lift.row, before);
    }
    function dropRow(e) {
      if (!lift || e.pointerId !== lift.id) return;
      var box = lift.row.parentNode;
      html.classList.remove('dmz-dragging');
      lift = null;
      setOrder(Array.prototype.map.call(box.children, function (r) { return r.getAttribute('data-ed'); }));
    }
    function setOrder(list) {
      z.order = list.concat(have().filter(function (id) { return list.indexOf(id) < 0; }));
      save();
      part('rows')._dmz = null;
      draw();
    }

    // ---- Listening ----------------------------------------------------

    on(dock, 'click', function (e) {
      var b = e.target.closest && e.target.closest('[data-z]');
      if (!b || ate) return;
      act(b.getAttribute('data-z'), b);
    });
    // onPage is the page itself. Questions, toasts and menus lie over it,
    // and a card in the fold-out may have put them there.
    function onPage(t) {
      return t === html || t === document.body || (!!t.closest('#main-content, #sidebar, #app-topbar') && !t.closest('dialog, [role="dialog"]'));
    }
    // The page is for reading: a press on it puts the fold-out away, but
    // never while something typed in it has the keyboard.
    on(document, 'pointerdown', function (e) {
      if ((!pop && !edit) || (sizeNow() === 'full') || !e.target.closest || dock.contains(e.target) || !onPage(e.target)) return;
      var a = document.activeElement;
      if (a && part('pop').contains(a) && /^(TEXTAREA|INPUT)$/.test(a.tagName) && a.value) return;
      pop = popAt = null;
      edit = false;
      draw();
    });
    on(dock, 'pointerdown', liftRow);
    on(root, 'pointermove', moveRow, { passive: false });
    on(root, 'pointerup', dropRow);
    on(root, 'pointercancel', dropRow);
    on(dock, 'keydown', function (e) {
      var g = e.target.closest && e.target.closest('.dmz-grip');
      if (!g || (e.key !== 'ArrowUp' && e.key !== 'ArrowDown')) return;
      e.preventDefault();
      setOrder(moved(shownIds(), g.getAttribute('data-z').slice(5), e.key === 'ArrowUp' ? -1 : 1));
      focusOn(g.getAttribute('data-z'));
    });
    on(dock, 'pointerdown', down);
    on(root, 'pointermove', move, { passive: false });
    on(root, 'pointerup', up);
    on(root, 'pointercancel', up);
    on(root, 'resize', function () { if (html.hasAttribute('data-dmz')) { measure(); later(); } });
    on(dock, 'encounter-run:drawn', function () { later(); });
    on(dock, 'dms:card-changed', function () { later(); });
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
    if (root.ResizeObserver && top) { watch = new root.ResizeObserver(function () { if (html.hasAttribute('data-dmz')) { measure(); if (sizeNow() === 'bar' && frame) fit(); } }); watch.observe(top); }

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
      dock.querySelectorAll('.dms-hrow > .dmz-face, .pls-av > img, .dmz-off').forEach(function (n) { n.remove(); });
      if (sky) sky.remove();
      if (frame) frame.remove();
      frame = null;
      html.removeAttribute('data-dmz');
      html.classList.remove('dmz-dragging');
      html.style.removeProperty('--dmz-l');
      ['data-dmz', 'data-dmz-full', 'data-dmz-face', 'data-dmz-edit', 'data-dmz-fight', 'data-dmz-tight', 'data-dmz-home'].forEach(function (a) { dock.removeAttribute(a); });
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
        html.setAttribute('data-dmz', sizeNow());
        dock.setAttribute('data-dmz', sizeNow());
        measure();
        if (frame) later();
      },
      // away is where the dock goes as it folds away at this size.
      away: function () {
        return sizeNow() === 'bar' ? { transform: 'translateY(-100%)', opacity: 1 } : sizeNow() === 'side' ? { transform: 'translateX(100%)', opacity: 1 } : { transform: 'none', opacity: 0 };
      },
      // escape closes the nearest thing first: the fold-out, then the full
      // screen. inside says whether the keyboard is on the screen.
      escape: function (inside) {
        if (pop && inside && pop !== 'edit') { act('close'); return true; }
        if (edit && inside) { act('edit'); return true; }
        if (sizeNow() === 'full') { resize(z.last); return true; }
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
