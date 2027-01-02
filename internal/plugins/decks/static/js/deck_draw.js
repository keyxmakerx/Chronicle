/**
 * Deck draw
 *
 * The card draw overlay and what opens it (internal/plugins/decks, option "Pull
 * from the fan"). One script, loaded only where it is used (the Table's
 * script loads it on the first press of a Draw button, when the DM Screen
 * shows its Card decks section, or when a dealt card is waiting):
 *
 *   DeckDraw.open({campaignId, deckId, from, viewer, heroId, startCopy})
 *       the overlay: the pile fans out as backs, the person pulls one, the card
 *       waits face down until they turn it.
 *   DeckDraw.arrive({campaignId, card})
 *       the pop-up for a card a Director dealt: one face-down card.
 *   A Director's ask to draw opens DeckDraw.open with the asked hero; the
 *   draw-view's "asked" heading stands in for the deck's name.
 *       An ask that offers cards opens on those cards, face up, to pick one.
 *   [data-dkd-screen]  the DM Screen's Card decks section (self-mounting).
 *
 * The server draws every fragment; this file sends the person's moves to the
 * deck routes and shows what the server then says. A face is asked for only
 * when the person turns the card, through the turn the deck has chosen
 * (DeckCards.turnOver). Nothing about a card (id, name, words, picture) is on
 * a player's screen before that answer: a pulled back is only a copy id the
 * server handed over. Text from the server reaches the page as its own markup
 * or through textContent.
 */
(function () {
  'use strict';
  if (window.DeckDraw) return;

  var C = (window.Chronicle = window.Chronicle || {});
  var LIVE_EVENT = 'chronicle:decks-changed';
  // Said when an overlay has closed, so a dealt card that waited behind it can pop up.
  var CLOSED_EVENT = 'chronicle:deck-draw-closed';
  var MAX_SHOWN = 5;
  var OFFLINE = 'That did not go through. Check your connection and try again.';
  var DRAW_FAILED = 'The draw failed. Pull again to try again.';
  var GONE = 'That card is not here any more.';
  var CLOSE_SVG = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18"></path></svg>';
  var HEADERS = { 'Accept': 'application/json, text/html' };

  // ---- Small helpers ----

  function $(sel, root) { return (root || document).querySelector(sel); }
  function $$(sel, root) { return Array.prototype.slice.call((root || document).querySelectorAll(sel)); }
  function el(html) { var t = document.createElement('template'); t.innerHTML = html.trim(); return t.content.firstElementChild; }
  function wait(ms) { return new Promise(function (r) { setTimeout(r, ms); }); }
  function esc(s) { return window.Chronicle.escapeHtml(s); }
  function enc(s) { return encodeURIComponent(s); }
  // The campaign's own word for its game master, plural, as the Table drawer says it.
  function gmPlural() { return (C.gmTerm ? C.gmTerm() : 'GM') + 's'; }

  /** cap: a server refusal as a sentence (it starts in lower case on the wire). */
  function cap(m) {
    m = m ? String(m) : '';
    if (!m) return '';
    m = m.charAt(0).toUpperCase() + m.slice(1);
    return /[.!?]$/.test(m) ? m : m + '.';
  }

  /** level: how much motion the page allows ('full' | 'calm' | 'off'); a device asking for less is Off. */
  function level() {
    var reduced = !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
    var attr = document.documentElement.getAttribute('data-motion');
    if (window.DeckCards && window.DeckCards.levelOf) return window.DeckCards.levelOf(attr, reduced);
    if (reduced) return 'off';
    return attr === 'calm' || attr === 'off' ? attr : 'full';
  }

  /** tok: a CSS custom property's value from the page, or the fallback. */
  function tok(name, fallback) {
    var v = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
    return v || fallback;
  }

  /** speed: the owner's Motion speed retimes --dur-standard; every move here scales with it. */
  function speed() {
    var v = parseFloat(tok('--dur-standard', '200'));
    return v > 0 ? v / 200 : 1;
  }
  function ms(n) { return Math.round(n * speed()); }

  function anim(node, frames, dur, easing, extra) {
    if (!node || !node.animate) return Promise.resolve();
    var a = node.animate(frames, Object.assign({ duration: ms(dur), easing: easing || 'linear', fill: 'both' }, extra || {}));
    return a.finished.then(function () { return a; }, function () { return a; });
  }
  function settle(a) { try { if (a && a.cancel) a.cancel(); } catch (e) { /* gone */ } }
  var OUT = function () { return tok('--ease-out', 'ease-out'); };
  var IN = function () { return tok('--ease-in', 'ease-in'); };

  /** fade: opacity only, what Calm does for everything that would travel. */
  function fade(node, from, to, dur, easing) {
    if (level() === 'off') return Promise.resolve();
    return anim(node, [{ opacity: from }, { opacity: to }], dur, easing || OUT()).then(function (a) { if (to === 1) settle(a); });
  }
  function center(r) { return { x: r.left + r.width / 2, y: r.top + r.height / 2 }; }

  /** flyIn: a card already at its place arrives from another rectangle (placed, no turn, under 500ms). */
  function flyIn(node, from, dur) {
    var lv = level();
    if (lv === 'off' || !node) return Promise.resolve();
    if (lv === 'calm') return fade(node, 0, 1, 200);
    var to = node.getBoundingClientRect(), a = center(from), b = center(to);
    var s = Math.max(0.15, Math.min(1.5, from.width / (to.width || 1)));
    return anim(node, [
      { transform: 'translate(' + (a.x - b.x) + 'px,' + (a.y - b.y) + 'px) scale(' + s + ')', opacity: 0 },
      { opacity: 1, offset: 0.25 },
      { transform: 'none', opacity: 1 }
    ], dur || 420, OUT()).then(settle);
  }

  /** flyOut: a card at its place leaves toward another rectangle. */
  function flyOut(node, toRect, dur) {
    var lv = level();
    if (lv === 'off') return Promise.resolve();
    if (lv === 'calm') return fade(node, 1, 0, 200, IN()).then(function () { node.style.opacity = '0'; });
    var from = node.getBoundingClientRect(), a = center(from), b = center(toRect);
    var s = Math.max(0.15, Math.min(1.5, toRect.width / (from.width || 1)));
    return anim(node, [
      { transform: 'none', opacity: 1 },
      { opacity: 1, offset: 0.7 },
      { transform: 'translate(' + (b.x - a.x) + 'px,' + (b.y - a.y) + 'px) scale(' + s + ')', opacity: 0 }
    ], dur || 380, tok('--ease-in-out', 'ease-in-out'));
  }

  /** peek: a fade and a 4px rise. Calm fades only. */
  function peek(node) {
    var lv = level();
    if (lv === 'off') return Promise.resolve();
    var frames = lv === 'calm' ? [{ opacity: 0 }, { opacity: 1 }] : [{ opacity: 0, transform: 'translateY(4px)' }, { opacity: 1, transform: 'none' }];
    return anim(node, frames, lv === 'calm' ? 200 : 120, OUT()).then(settle);
  }

  /** fold: to the content's measured height; 200ms open, 150ms closed. Calm fades, Off jumps. */
  function fold(box, open) {
    var lv = level();
    if (open) {
      box.hidden = false;
      if (lv === 'off') return Promise.resolve();
      if (lv === 'calm') return fade(box, 0, 1, 200);
      var h = box.scrollHeight;
      box.style.overflow = 'hidden';
      return anim(box, [{ height: '0px', opacity: 0 }, { height: h + 'px', opacity: 1 }], 200, OUT()).then(function (a) { settle(a); box.style.overflow = ''; });
    }
    if (lv === 'off') { box.hidden = true; return Promise.resolve(); }
    if (lv === 'calm') return fade(box, 1, 0, 150, IN()).then(function () { box.hidden = true; });
    var h2 = box.getBoundingClientRect().height;
    box.style.overflow = 'hidden';
    return anim(box, [{ height: h2 + 'px', opacity: 1 }, { height: '0px', opacity: 0 }], 150, IN()).then(function (a) { box.hidden = true; settle(a); box.style.overflow = ''; });
  }

  /** grow: a small picker grows out of what opened it (120ms). */
  function grow(menu) {
    var lv = level();
    if (lv === 'off') return Promise.resolve();
    var frames = lv === 'calm' ? [{ opacity: 0 }, { opacity: 1 }] : [{ opacity: 0, transform: 'scale(.96)' }, { opacity: 1, transform: 'none' }];
    return anim(menu, frames, 120, OUT()).then(settle);
  }

  /** deckMove: a fixed move from DeckCards ('play', 'deal') on a real card. */
  function deckMove(card, name, dx, dy) {
    if (!window.DeckCards || !window.DeckCards.move) return Promise.resolve();
    return window.DeckCards.move(card, name, { dx: dx, dy: dy });
  }

  // ---- The network ----

  /**
   * send: one request. A refusal carries the server's own sentence, a lost
   * connection is marked offline so each screen can say it in its own words.
   */
  function send(method, url, body) {
    var opts = { method: method, headers: HEADERS };
    if (body !== undefined) opts.body = body;
    var call = C.apiFetch ? C.apiFetch(url, opts) : fetch(url, { method: method, credentials: 'same-origin', headers: HEADERS, body: body === undefined ? undefined : JSON.stringify(body) });
    return Promise.resolve(call).then(function (res) {
      if (res.ok) return res;
      return res.text().then(function (text) {
        var data = {};
        try { data = JSON.parse(text); } catch (e) { data = {}; }
        var e = new Error((data && (data.message || data.error)) || '');
        e.status = res.status;
        e.words = res.status === 404 ? GONE : (cap(e.message) || 'That did not go through. Try again.');
        throw e;
      });
    }, function () {
      var e = new Error('offline');
      e.offline = true;
      e.words = OFFLINE;
      throw e;
    });
  }
  function textOf(res) { return res.text(); }
  function jsonOf(res) { return res.text().then(function (t) { try { return JSON.parse(t); } catch (e) { return {}; } }); }

  function baseOf(campaignId) { return '/campaigns/' + enc(campaignId) + '/decks'; }

  /** compact: a face-up card's markup at another size, without its leaf and without a widget to mount. */
  function resize(html, size) {
    var t = document.createElement('template');
    t.innerHTML = html;
    $$('.dk-leaf', t.content).forEach(function (n) { n.parentNode.removeChild(n); });
    var w = $('.dk-wrap', t.content);
    var out = w || t.content.firstElementChild;
    if (!out) return null;
    out.removeAttribute('data-widget');
    out.removeAttribute('data-dk-card');
    out.removeAttribute('tabindex');
    out.classList.remove('dk-open');
    var s = out.outerHTML.replace(/dk-sz-(open|row|hand)/g, 'dk-sz-' + size);
    return el(s);
  }
  function labelOf(node) {
    var c = node && node.querySelector('.dk-card');
    return (c && c.getAttribute('aria-label')) || '';
  }
  /** leafOf: the leaf's markup out of a face-up open card, '' when it has none. */
  function leafOf(html) {
    var t = document.createElement('template');
    t.innerHTML = html;
    var l = $('.dk-leaf', t.content);
    return l ? l.outerHTML : '';
  }

  /** heroesIn: the party's heroes as the DM Screen section lists them, for Deal to. */
  function heroesIn() {
    return $$('[data-dkd-screen] [data-dkd-who][data-name]').map(function (b) { return { id: b.getAttribute('data-dkd-who'), name: b.getAttribute('data-name') }; });
  }

  // ---- The overlay shell ----

  var current = null;

  function tabbables(box) {
    return $$('a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])', box)
      .filter(function (n) { return n.tabIndex >= 0 && (n.offsetParent !== null || n === document.activeElement); });
  }
  function isPhone() { return !!(window.matchMedia && window.matchMedia('(max-width: 700px)').matches); }
  function topBarBottom() { var h = $('#app-topbar'); return h ? Math.round(h.getBoundingClientRect().bottom) : 56; }

  /**
   * shell: scrim, panel, head and close mark; modal with a focus trap, Escape,
   * scroll lock and focus back to the opener. A press on the scrim does not
   * close it. Placed on the body because the Table drawer clips fixed layers.
   * Returns the ctx the content mounts into.
   */
  function shell(o) {
    var phone = isPhone();
    var node = el('<div class="dkd-ov" data-dkd-ov' + (phone ? ' data-phone' : '') + (o.arrive ? ' data-arrive' : '') + '>' +
      '<div class="dkd-scrim" data-dkd-scrim></div>' +
      '<section class="dkd-panel" role="dialog" aria-modal="true" aria-labelledby="dkd-title" aria-describedby="dkd-sub" tabindex="-1">' +
      '<header class="dkd-head"><h2 class="dkd-title" id="dkd-title" tabindex="-1"></h2><p class="dkd-subhead" id="dkd-sub"></p>' +
      '<button type="button" class="dkd-x" data-dkd-close aria-label="Close">' + CLOSE_SVG + '</button></header>' +
      '<div class="dkd-body" data-dkd-body></div>' +
      '<p class="dkd-live" role="status" aria-live="polite" data-dkd-live></p></section></div>');
    var panel = $('.dkd-panel', node), scrim = $('.dkd-scrim', node), body = $('[data-dkd-body]', node);
    var sub = $('.dkd-subhead', node), live = $('[data-dkd-live]', node);
    $('.dkd-title', node).textContent = o.title || '';
    sub.textContent = o.sub || '';
    if (phone) node.style.setProperty('--dkd-top', topBarBottom() + 'px');
    var from = o.from;
    var opener = from && from.isConnected ? from : document.activeElement;
    var fromRect = from && from.isConnected ? from.getBoundingClientRect() : { left: innerWidth / 2 - 60, top: innerHeight / 2 - 20, width: 120, height: 40 };
    document.body.appendChild(node);
    document.documentElement.classList.add('dkd-locked');
    var inerted = [];
    $$('body > *').forEach(function (n) { if (n !== node && !n.hasAttribute('inert')) { n.setAttribute('inert', ''); inerted.push(n); } });

    var escapes = [], closing = null, instance = null, readyResolve;
    var ctx = {
      node: node, panel: panel, body: body, phone: phone,
      setSub: function (t) { sub.textContent = t || ''; },
      say: function (t) { live.textContent = ''; setTimeout(function () { live.textContent = t || ''; }, 30); },
      onEscape: function (fn) { escapes.push(fn); return function () { escapes = escapes.filter(function (f) { return f !== fn; }); }; },
      close: function () { return close(); }
    };
    ctx.ready = new Promise(function (r) { readyResolve = r; });

    function onKey(e) {
      if (e.key === 'Escape') {
        e.preventDefault(); e.stopPropagation();
        if (escapes.length && escapes[escapes.length - 1]() === true) return;
        close();
        return;
      }
      if (e.key === 'Tab') {
        var t = tabbables(panel);
        if (!t.length) { e.preventDefault(); panel.focus(); return; }
        var first = t[0], last = t[t.length - 1], a = document.activeElement;
        if (!panel.contains(a)) { e.preventDefault(); first.focus(); }
        else if (e.shiftKey && (a === first || a === panel)) { e.preventDefault(); last.focus(); }
        else if (!e.shiftKey && a === last) { e.preventDefault(); first.focus(); }
      }
    }
    function onFocusIn(e) { if (!panel.contains(e.target)) { var t = tabbables(panel); (t[0] || panel).focus(); } }
    document.addEventListener('keydown', onKey, true);
    document.addEventListener('focusin', onFocusIn, true);
    $('[data-dkd-close]', node).addEventListener('click', function () { close(); });

    // Open: grow out of the pressed thing (~200ms); Calm fades; Off at once.
    var lv = level(), opening;
    if (lv === 'off') opening = Promise.resolve();
    else if (lv === 'calm') opening = Promise.all([fade(panel, 0, 1, 200), fade(scrim, 0, 1, 200)]);
    else {
      var to = panel.getBoundingClientRect();
      var sx = fromRect.width / to.width, sy = fromRect.height / to.height;
      opening = Promise.all([
        anim(panel, [{ transform: 'translate(' + (fromRect.left - to.left) + 'px,' + (fromRect.top - to.top) + 'px) scale(' + sx + ',' + sy + ')', opacity: 0 }, { opacity: 1, offset: 0.55 }, { transform: 'none', opacity: 1 }], 200, OUT()),
        anim(scrim, [{ opacity: 0 }, { opacity: 1 }], 200, OUT())
      ]).then(function (as) { as.forEach(settle); });
    }
    instance = o.mount(ctx) || {};
    opening.then(function () { panel.focus({ preventScroll: true }); readyResolve(); });

    function close() {
      if (closing) return closing;
      var lv2 = level();
      var back = from && from.isConnected ? from.getBoundingClientRect() : fromRect;
      var out;
      if (lv2 === 'off') out = Promise.resolve();
      else if (lv2 === 'calm') out = Promise.all([fade(panel, 1, 0, 150, IN()), fade(scrim, 1, 0, 150, IN())]);
      else {
        var cur = panel.getBoundingClientRect();
        out = Promise.all([
          anim(panel, [{ transform: 'none', opacity: 1 }, { opacity: 1, offset: 0.45 }, { transform: 'translate(' + (back.left - cur.left) + 'px,' + (back.top - cur.top) + 'px) scale(' + (back.width / cur.width) + ',' + (back.height / cur.height) + ')', opacity: 0 }], 150, IN()),
          anim(scrim, [{ opacity: 1 }, { opacity: 0 }], 150, IN())
        ]);
      }
      closing = out.then(function () {
        document.removeEventListener('keydown', onKey, true);
        document.removeEventListener('focusin', onFocusIn, true);
        try { if (instance.destroy) instance.destroy(); } catch (e) { /* the content is gone either way */ }
        node.remove();
        document.documentElement.classList.remove('dkd-locked');
        inerted.forEach(function (n) { n.removeAttribute('inert'); });
        current = null;
        var back2 = (opener && opener.isConnected) ? opener : (from && from.isConnected ? from : null);
        if (back2 && back2.focus) back2.focus({ preventScroll: true });
        if (o.onClose) o.onClose();
        window.dispatchEvent(new CustomEvent(CLOSED_EVENT));
      });
      return closing;
    }
    ctx.instance = function () { return instance; };
    return ctx;
  }

  // ---- The draw overlay: the fan, the stage and the drawn row ----

  /**
   * mountDraw: the content of the overlay. `view` is the server's draw-view
   * answer; every number and refusal on screen comes from it, read again after
   * each move. Moves run one at a time.
   */
  function mountDraw(ctx, o, view) {
    // A preview is a Director seeing a player's draw: the player's overlay,
    // with a pull that moves nothing and a face the server picks as a draw would.
    var preview = !!o.preview;
    var phone = ctx.phone, isDir = o.viewer === 'director' && !preview;
    var base = baseOf(o.campaignId), did = o.deckId;
    var tall = view.shape === 'tall';
    var heroes = isDir ? heroesIn() : [];
    var items = [];            // cards held in this visit: { id, turned, up, leaf, label }
    var cur = null, cardEl = null;
    var busy = false, dead = false, again = false, idleP = Promise.resolve();
    var drewOnce = false, closers = [], timer = 0, previews = 0;

    // Fan geometry: backs overlap and swing about a pivot well below them.
    var NMAX = phone ? 5 : 7, STEP = phone ? 12.4 : 6.3, RAD = phone ? 300 : 520, BW = 92;
    var BH = Math.round(BW * (tall ? 12 / 7 : 7 / 5));
    var AMAX = (NMAX - 1) / 2 * STEP * Math.PI / 180;
    var FULLH = Math.round(14 + BH + RAD * (1 - Math.cos(AMAX)) + 10);
    var FANH = phone ? 120 : FULLH;

    // ---- the server ----
    var api = {
      view: function () { return send('GET', base + '/' + enc(did) + '/draw-view' + (preview ? '?preview=1' : '')).then(jsonOf); },
      draw: function () {
        if (preview) return Promise.resolve('preview-' + (++previews));
        var body = isDir ? { count: 1 } : { heroId: view.heroId || o.heroId, count: 1 };
        return send('POST', base + '/' + enc(did) + '/draw', body).then(jsonOf).then(function (j) {
          var id = (j && j.copyIds && j.copyIds[0]) || (j && j.copyId);
          if (!id) { var e = new Error('no card'); e.words = DRAW_FAILED; throw e; }
          return id;
        });
      },
      face: function (id) {
        if (preview) return send('GET', base + '/' + enc(did) + '/preview-face' + (o.previewCard ? '?card=' + enc(o.previewCard) : '')).then(textOf);
        if (isDir) return send('GET', base + '/' + enc(did) + '/copies/' + enc(id) + '/face').then(textOf);
        return send('POST', base + '/hand/' + enc(did) + '/copies/' + enc(id) + '/turn?size=open').then(textOf);
      },
      verb: function (id, verb, body) { return send('POST', base + '/' + enc(did) + '/copies/' + enc(id) + '/' + verb, body || {}).then(jsonOf); }
    };

    // ---- structure ----
    var root = el(
      '<div class="dko" data-dko' + (phone ? ' data-phone' : '') + (tall ? '' : ' data-noleaf') + '>' +
        '<div class="dko-main"><div class="dko-stagefan" data-dko-stagefan></div><div class="dko-group"><div class="dko-centre">' +
          '<div class="dko-slot" data-dko-slot><span class="dko-ground" aria-hidden="true"></span></div>' +
          '<div class="dko-leafcol" data-dko-leaf aria-live="off"></div>' +
        '</div></div></div>' +
        '<div class="dko-foot"><p class="dko-line" role="status" data-dko-line></p><div class="dko-acts" data-dko-acts></div></div>' +
        '<div class="dko-band" data-dko-band><div class="dko-bandfan" data-dko-bandfan>' +
          '<div class="dko-fanpane" data-dko-fanpane><div class="dko-fan" role="group" data-dko-fan><div class="dko-fanbox" data-dko-fanbox></div></div>' +
            '<p class="dko-hint" role="status" data-dko-hint></p></div></div>' +
          '<div class="dko-tray" data-dko-tray><p class="dko-tray-none" data-dko-trayline>Cards you set aside wait here.</p>' +
            '<div class="dko-tray-body" data-dko-traybody hidden><p class="dko-tray-lab" data-dko-traylab></p><div class="dko-tray-row" role="list" aria-label="Cards set aside" data-dko-row></div></div></div>' +
        '</div>' +
      '</div>');
    var bottom = null, scrollEl = null, band = null;
    if (phone) {
      // One scroll region (card, leaf, drawn row); the fan, then the line and actions, pinned below it.
      var ce = $('.dko-centre', root), lc = $('.dko-leafcol', root), tr = $('.dko-tray', root), fp = $('.dko-fanpane', root), ft = $('.dko-foot', root);
      scrollEl = el('<div class="dko-scroll" data-dko-scroll></div>');
      bottom = el('<div class="dko-bottom"></div>');
      ce.removeChild(lc);
      scrollEl.appendChild(el('<div class="dko-stagefan" data-dko-stagefan></div>'));
      scrollEl.appendChild(ce); scrollEl.appendChild(lc); scrollEl.appendChild(tr);
      bottom.appendChild(fp); bottom.appendChild(ft);
      root.textContent = '';
      root.appendChild(scrollEl); root.appendChild(bottom);
    } else {
      band = $('[data-dko-band]', root);
    }
    ctx.body.appendChild(root);
    root.style.setProperty('--dko-bw', BW + 'px'); root.style.setProperty('--dko-bh', BH + 'px');
    root.style.setProperty('--dko-R', RAD + 'px'); root.style.setProperty('--dko-fanh', FANH + 'px'); root.style.setProperty('--dko-fullh', FULLH + 'px');
    var slot = $('[data-dko-slot]', root), leafBox = $('[data-dko-leaf]', root);
    var line = $('[data-dko-line]', root), acts = $('[data-dko-acts]', root), row = $('[data-dko-row]', root), lab = $('[data-dko-traylab]', root);
    var trayLine = $('[data-dko-trayline]', root), trayBody = $('[data-dko-traybody]', root);
    var stageHost = $('[data-dko-stagefan]', root), bandHost = $('[data-dko-bandfan]', root), fanpane = $('[data-dko-fanpane]', root);
    var ground = $('.dko-ground', root);
    var fan = $('[data-dko-fan]', root), fanbox = $('[data-dko-fanbox]', root), hint = $('[data-dko-hint]', root);

    // Before the first pull the fan is the stage, centred; a pull moves it down into the lower band.
    var stageMode = !o.startCopy;
    function applyMode() {
      if (stageMode) { stageHost.appendChild(fanpane); root.setAttribute('data-stage', ''); if (band) band.setAttribute('data-nofan', ''); }
      else {
        if (phone) bottom.insertBefore(fanpane, bottom.firstChild); else bandHost.appendChild(fanpane);
        root.removeAttribute('data-stage'); if (band) band.removeAttribute('data-nofan');
      }
    }
    applyMode();
    /** The fan's one move between the stage and the band (Settle, 280ms); Calm fades, Off jumps. */
    function moveFan(toStage) {
      if (stageMode === toStage) return Promise.resolve();
      var r0 = fanbox.getBoundingClientRect();
      stageMode = toStage; applyMode();
      var lv = level();
      if (lv === 'off') return Promise.resolve();
      if (lv === 'calm') return fade(fan, 0, 1, 200);
      var r1 = fanbox.getBoundingClientRect(), S = phone ? 1 : r0.height / Math.max(1, r1.height);
      fan.style.transformOrigin = '50% 0';
      return anim(fan, [{ transform: 'translate(' + (r0.left + r0.width / 2 - r1.left - r1.width / 2) + 'px,' + (r0.top - r1.top) + 'px) scale(' + S + ')' }, { transform: 'none' }], 280, OUT()).then(settle);
    }
    fan.setAttribute('aria-label', 'The shuffled ' + view.name + ' deck, face down');

    function setLine(t, tone) { line.textContent = t || ''; if (tone) line.setAttribute('data-tone', tone); else line.removeAttribute('data-tone'); }

    // ---- the fan ----
    var backs = [], activeIdx = 0, fanMsg = null;
    function targetN() { return view.pile > 0 ? Math.min(NMAX, view.pile) : 0; }
    function angleOf(i, n) { return (i - (n - 1) / 2) * STEP; }
    function fanOff() { return !view.canDraw || view.pile <= 0; }
    function backNode() { return el(view.backHtml); }
    function makeBack() {
      var b = el('<button type="button" class="dko-back" data-dko-back tabindex="-1"></button>');
      b.appendChild(backNode());
      var bo = { el: b, a: 0 };
      b.addEventListener('click', function () { pull(bo); });
      b.addEventListener('focus', function () { var i = backs.indexOf(bo); if (i >= 0) { activeIdx = i; rove(); } });
      return bo;
    }
    function put(bo, a, i) { bo.a = a; bo.el.style.setProperty('--a', a + 'deg'); bo.el.style.zIndex = String(i + 1); }
    function rove() { backs.forEach(function (bo, i) { bo.el.tabIndex = i === activeIdx ? 0 : -1; }); }
    function labelBacks() {
      var n = backs.length;
      backs.forEach(function (bo, i) { bo.el.setAttribute('aria-label', 'Face-down card ' + (i + 1) + ' of ' + n + ', ' + view.name); });
      if (activeIdx >= n) activeIdx = Math.max(0, n - 1);
      var off = fanOff();
      backs.forEach(function (bo) { bo.el.disabled = off; });
      if (off) fan.setAttribute('data-off', ''); else fan.removeAttribute('data-off');
      if (!stageMode && !off && (cur || items.length)) fan.setAttribute('data-dim', ''); else fan.removeAttribute('data-dim');
      rove();
    }
    /** Every back to its angle for n backs; those already out Settle, new ones deal out. */
    function layout(opts) {
      opts = opts || {};
      var n = backs.length, lv = level(), ps = [];
      backs.forEach(function (bo, i) {
        var a = angleOf(i, n), old = bo.a, fresh = bo.fresh;
        put(bo, a, i);
        if (fresh) {
          bo.fresh = false;
          var d = opts.stagger ? i * 60 : (opts.delay || 0);
          if (lv === 'full') ps.push(anim(bo.el, [{ transform: 'rotate(0deg)', opacity: 0 }, { opacity: 1, offset: 0.25 }, { transform: 'rotate(' + a + 'deg)', opacity: 1 }], 360, OUT(), { delay: d }).then(settle));
          else if (lv === 'calm') ps.push(anim(bo.el, [{ opacity: 0 }, { opacity: 1 }], 200, OUT(), { delay: opts.stagger ? i * 40 : (opts.delay || 0) }).then(settle));
        } else if (old !== a && lv === 'full') {
          ps.push(anim(bo.el, [{ transform: 'rotate(' + old + 'deg)' }, { transform: 'rotate(' + a + 'deg)' }], 200, OUT()).then(settle));
        }
      });
      labelBacks();
      return Promise.all(ps);
    }
    function addBack(at, hidden) {
      var bo = makeBack(); bo.fresh = true;
      if (hidden) bo.el.style.visibility = 'hidden';
      backs.splice(at == null ? backs.length : at, 0, bo);
      fanbox.appendChild(bo.el);
      return bo;
    }
    function removeBack(bo, fadeIt) {
      var i = backs.indexOf(bo); if (i < 0) return Promise.resolve();
      backs.splice(i, 1);
      if (fadeIt && level() !== 'off') return fade(bo.el, 1, 0, 150, IN()).then(function () { bo.el.remove(); });
      bo.el.remove(); return Promise.resolve();
    }
    /** Bring the number of backs to what the pile holds, up to the fan's room. */
    function syncFan(opts) {
      var n = targetN(), ps = [];
      while (backs.length > n) ps.push(removeBack(backs[backs.length - 1], true));
      while (backs.length < n) addBack(null, false);
      ps.push(layout(opts));
      renderHint();
      return Promise.all(ps);
    }
    function hintBase() {
      var shown = targetN(), s = 'Shuffled: every back is the same draw. Pull one.';
      if (view.pile > shown) s += ' ' + shown + ' of ' + view.pile + ' shown.';
      if (view.asked) s += ' Close this to draw later from your Hand.';
      // The count is said once: "Draw another · 2 left" carries it whenever that word shows.
      if (!isDir && view.drawsLeft != null && !$('[data-dko-another]', acts)) s += ' ' + (view.drawsLeft === 1 ? '1 draw left' : view.drawsLeft + ' draws left') + '.';
      return s;
    }
    function refusalText() { return view.pile <= 0 ? 'Nothing left in this deck.' : cap(view.refusal); }
    function renderHint() {
      if (fanMsg) { hint.textContent = fanMsg.t; if (fanMsg.quiet) hint.removeAttribute('data-tone'); else hint.setAttribute('data-tone', 'refuse'); return; }
      var r = fanOff() ? refusalText() : '';
      if (r) { hint.textContent = r; hint.setAttribute('data-tone', 'refuse'); }
      else { hint.textContent = hintBase(); hint.removeAttribute('data-tone'); }
    }
    function say(t, quiet) { fanMsg = t ? { t: t, quiet: !!quiet } : null; renderHint(); }
    function fanKeys(e) {
      var i = -1;
      backs.forEach(function (bo, k) { if (bo.el === document.activeElement) i = k; });
      if (i < 0) return;
      var j = i;
      if (e.key === 'ArrowRight' || e.key === 'ArrowDown') j = Math.min(backs.length - 1, i + 1);
      else if (e.key === 'ArrowLeft' || e.key === 'ArrowUp') j = Math.max(0, i - 1);
      else if (e.key === 'Home') j = 0; else if (e.key === 'End') j = backs.length - 1; else return;
      e.preventDefault(); backs[j].el.focus({ preventScroll: true });
    }
    fanbox.addEventListener('keydown', fanKeys);
    function focusFan() {
      var bo = backs[Math.min(activeIdx, backs.length - 1)];
      if (bo && !bo.el.disabled) bo.el.focus({ preventScroll: true });
    }

    // ---- the drawn row: one quiet line until a card is set aside, then it opens with the Fold ----
    var trayOpen = false, trayInit = false;
    function trayItems() { return items.filter(function (i) { return i !== cur; }); }
    function trayLabel(it) { return it.turned ? (it.label || 'A card from ' + view.name) : 'A face-down card from ' + view.name; }
    function trayCardEl(it) {
      var b = el('<button type="button" class="dko-tcard" role="listitem"></button>');
      b.setAttribute('data-copy', it.id);
      b.setAttribute('aria-label', trayLabel(it) + '. Press to bring it back to the stage.');
      var c = it.turned && it.up ? resize(it.up, 'hand') : backNode();
      if (c) b.appendChild(c);
      var cp = el('<span class="dko-tcap" aria-hidden="true"></span>');
      cp.textContent = it.turned ? trayLabel(it).split(',')[0] : 'Face down';
      b.appendChild(cp);
      b.addEventListener('click', function () { bringBack(it, b); });
      return b;
    }
    function trayCardOf(id) {
      return $$('.dko-tcard', row).filter(function (b) { return b.getAttribute('data-copy') === id; })[0] || null;
    }
    function renderTrayCount() {
      var n = items.length;
      lab.textContent = (isDir ? 'Drawn' : 'Drawn now') + ' ';
      var s = document.createElement('span');
      s.textContent = isDir ? n + ' of ' + MAX_SHOWN : String(n);
      lab.appendChild(s);
    }
    function setTray(open) {
      if (open === trayOpen && trayInit) return Promise.resolve();
      var first = !trayInit; trayOpen = open; trayInit = true;
      if (band) { if (open) band.setAttribute('data-tray', ''); else band.removeAttribute('data-tray'); }
      if (open) root.setAttribute('data-hastray', ''); else root.removeAttribute('data-hastray');
      if (first) { trayBody.hidden = !open; trayLine.hidden = open; return Promise.resolve(); }
      if (open) { trayLine.hidden = true; return fold(trayBody, true); }
      return fold(trayBody, false).then(function () { trayLine.hidden = false; });
    }
    function renderTray(skipId) {
      var t = trayItems();
      row.textContent = '';
      t.forEach(function (it) { var b = trayCardEl(it); if (skipId === it.id) b.style.visibility = 'hidden'; row.appendChild(b); });
      renderTrayCount();
      return setTray(t.length > 0);
    }

    // ---- sizes on a phone: the largest open size that fits the scroll region ----
    function fit() {
      if (!phone || !scrollEl) return;
      var availH = scrollEl.clientHeight - 28 - (tall ? 120 : 0), availW = scrollEl.clientWidth - 32;
      var w = Math.max(132, Math.min(availW, availH * (tall ? 7 / 12 : 5 / 7), 230));
      root.style.setProperty('--dko-w', Math.floor(w) + 'px');
    }
    function more() {
      if (!scrollEl) return;
      var left = scrollEl.scrollHeight - scrollEl.scrollTop - scrollEl.clientHeight;
      if (left > 6) scrollEl.setAttribute('data-more', ''); else scrollEl.removeAttribute('data-more');
    }
    var ro = window.ResizeObserver ? new ResizeObserver(function () { fit(); more(); }) : null;
    if (ro && phone) { ro.observe(scrollEl); Array.prototype.forEach.call(scrollEl.children, function (c) { ro.observe(c); }); }
    if (scrollEl) scrollEl.addEventListener('scroll', more, { passive: true });

    // ---- the stage card ----
    function makeDown(it) {
      var shape = window.DeckCards ? window.DeckCards.shapeOf(view.shape) : view.shape;
      var tn = window.DeckCards ? window.DeckCards.turnOf(view.turn) : view.turn;
      var w = el('<div class="dk-wrap dk-sz-open dk-s-' + esc(shape) + ' dk-t-' + esc(tn) + '" data-dk-card data-turn="' + esc(tn) + '" data-shape="' + esc(shape) + '" data-state="down">' +
        '<span class="dk-turner">' + view.backHtml.replace(/dk-sz-hand/g, 'dk-sz-open') + '<span class="dk-faceslot"></span></span>' +
        '<button type="button" class="dk-turn" data-dko-cardturn></button>' +
        '<span class="dk-sr dk-live" role="status" aria-live="polite"></span></div>');
      var tb = $('.dk-turn', w);
      tb.setAttribute('aria-label', 'Turn over the card you pulled from ' + view.name);
      tb.addEventListener('click', function (e) { e.preventDefault(); turnIt(); });
      w.setAttribute('data-copy', it.id);
      return w;
    }
    // The stage shows the leaf in its own column, so the card keeps the plate only.
    function makeUp(it) {
      var w = it.up ? resize(it.up, 'open') : null;
      if (!w) return makeDown(it);
      w.setAttribute('data-copy', it.id);
      return w;
    }
    function showLeaf(it, animate) {
      leafBox.textContent = '';
      if (!tall || !it.leaf) return;
      var leaf = el(it.leaf);
      leafBox.appendChild(leaf);
      if (animate) peek(leaf);
    }
    function clearLeaf() { leafBox.textContent = ''; }
    function fadeLeaf() {
      var l = leafBox.firstElementChild; if (!l) return Promise.resolve();
      return fade(l, 1, 0, level() === 'full' ? 120 : 150, IN()).then(function () { l.remove(); });
    }
    function slotCard(w) { w.classList.add('dko-card'); slot.insertBefore(w, ground); slot.setAttribute('data-has', ''); }
    function emptySlot() { slot.removeAttribute('data-has'); }
    function topOfScroll() { if (scrollEl) scrollEl.scrollTop = 0; }

    // ---- the actions under the card ----
    function btn(text, cls, handler, attrs) {
      var b = el('<button type="button" class="' + cls + '"></button>');
      b.textContent = text;
      if (attrs) Object.keys(attrs).forEach(function (a) { b.setAttribute(a, attrs[a]); });
      b.addEventListener('click', handler);
      return b;
    }
    function anotherLabel() {
      if (isDir || view.drawsLeft == null) return 'Draw another';
      return view.drawsLeft > 0 ? 'Draw another · ' + view.drawsLeft + ' left' : 'Draw another';
    }
    function anotherBtn() {
      var b = btn(anotherLabel(), 'dkd-word', function () { drawAnother(); }, { 'data-dko-another': '' });
      if (fanOff()) b.disabled = true;
      return b;
    }
    function renderActions(phase, keepFocus) {
      var hadFocus = acts.contains(document.activeElement);
      acts.textContent = '';
      var list = [];
      if (phase === 'down') {
        list.push(btn('Turn it over', 'dkd-word', function () { turnIt(); }, { 'data-dko-turn': '' }));
      } else if (phase === 'up') {
        if (preview) {
          list.push(btn('Done', 'btn-primary dkd-btn', function () { ctx.close(); }, { 'data-dko-primary': '' }));
        } else if (isDir) {
          list.push(btn('Show everyone', 'btn-primary dkd-btn', function () { leave('show'); }, { 'data-dko-primary': '' }));
          list.push(btn('Deal to…', 'dkd-btn dkd-btn-quiet', function (e) { openDeal(e.currentTarget); }, { 'aria-haspopup': 'menu', 'aria-expanded': 'false', 'data-dko-deal': '' }));
          list.push(btn('Put it back', 'dkd-btn dkd-btn-quiet', function () { putBack(); }, { 'data-dko-putback': '' }));
        } else {
          list.push(btn('Play it', 'btn-primary dkd-btn', function () { leave('play'); }, { 'data-dko-primary': '' }));
          if (view.canShow) list.push(btn('Show the others with this deck', 'dkd-btn dkd-btn-quiet', function () { leave('show'); }, { 'data-dko-show': '' }));
          list.push(btn('Keep it', 'dkd-btn dkd-btn-quiet', function () { ctx.close(); }, { 'data-dko-keep': '' }));
        }
        list.push(anotherBtn());
      } else if (phase === 'none' && drewOnce && !stageMode) {
        list.push(anotherBtn());
      }
      list.forEach(function (b) { acts.appendChild(b); });
      if (phase === 'up') list.forEach(peek);
      renderHint();
      if (keepFocus && hadFocus) { var f = $('[data-dko-primary]', acts) || list[0] || (backs[0] && backs[0].el); if (f) f.focus({ preventScroll: true }); }
    }
    function stateLine() {
      if (!cur) { setLine(''); return; }
      if (!cur.turned) { setLine('Face down. Turn it over to read it.'); return; }
      setLine(preview ? 'A preview. Nothing was drawn, and the card stays in the pile.' : isDir ? 'Drawn. Only ' + gmPlural() + ' can see it.' : 'In your hand.');
    }

    // ---- sequences: one at a time ----
    function run(fn) {
      if (busy || dead) return idleP;
      busy = true;
      var p = Promise.resolve().then(fn).catch(function () { /* each move says its own failure */ }).then(function () {
        busy = false;
        if (again && !dead) { again = false; refreshView(); }
      });
      idleP = p;
      return p;
    }

    /** Pull a back: it lifts at once and rings; when the draw answers it rises to the stage face down and the fan settles. */
    function pull(bo) {
      if (busy || dead || bo.el.disabled) return idleP;
      return run(function () {
        var from = bo.el.getBoundingClientRect();
        bo.el.setAttribute('data-working', '');
        setLine('');
        say('Pulling…', true);
        return api.draw().then(function (id) {
          var it = { id: id, turned: false };
          var stageP = moveFan(false);
          var old = cur, oldEl = cardEl, oldFrom = oldEl ? oldEl.getBoundingClientRect() : null;
          var ps = [];
          view.pile = Math.max(0, view.pile - 1);
          if (!isDir && view.drawsLeft != null) view.drawsLeft = Math.max(0, view.drawsLeft - 1);
          // The card already on the stage goes to the drawn row as a real compact card.
          if (old) {
            var tb = trayCardEl(old);
            if (!trayOpen) row.textContent = '';
            tb.style.visibility = 'hidden'; row.appendChild(tb);
            items.push(it); cur = it;
            renderTrayCount();
            ps.push(setTray(true));
            row.scrollLeft = row.scrollWidth;
            tb.style.visibility = '';
            ps.push(flyIn(tb, oldFrom, 420));
            oldEl.remove(); emptySlot(); fadeLeaf();
          } else { items.push(it); cur = it; }
          drewOnce = true;
          cardEl = makeDown(it); topOfScroll();
          slotCard(cardEl); fade(ground, 0, 1, 200);
          ps.push(stageP);
          ps.push(flyIn(cardEl, from, 420));
          backs.splice(backs.indexOf(bo), 1); bo.el.remove();
          fanMsg = null;
          var refill = targetN() > backs.length ? (addBack(null, false), true) : false;
          ps.push(layout({ delay: refill ? 120 : 0 }));
          renderHint();
          ctx.setSub(subLine());
          renderActions('down'); stateLine();
          again = true;
          return Promise.all(ps).then(function () {
            var b = $('[data-dko-cardturn]', cardEl); if (b) b.focus({ preventScroll: true });
            ctx.say('A card is face down. Turn it over to read it.');
          });
        }, function (err) {
          bo.el.removeAttribute('data-working');
          fanMsg = { t: err.offline || !err.words ? DRAW_FAILED : err.words };
          again = !err.offline;
          return syncFan().then(function () { renderHint(); if (err.offline) bo.el.focus({ preventScroll: true }); });
        });
      });
    }

    /** Turn the card over: the deck's own turn, and the face is asked for only now. */
    function turnIt() {
      if (!cur || cur.turned || busy || dead) return idleP;
      var it = cur, w = cardEl;
      return run(function () {
        setLine('Turning…');
        var bn = $('[data-dko-turn]', acts); if (bn) bn.disabled = true;
        var failed = null;
        function loadFace() {
          return api.face(it.id).then(function (html) {
            var t = document.createElement('template');
            t.innerHTML = html;
            var wrap = $('.dk-wrap', t.content), src = wrap || t.content;
            var lf = $('.dk-leaf', src);
            it.leaf = lf ? lf.outerHTML : '';
            if (lf) lf.parentNode.removeChild(lf);
            if (wrap) return wrap.innerHTML;
            var d = document.createElement('div');
            d.appendChild(t.content.cloneNode(true));
            return d.innerHTML;
          }, function (e) { failed = e; throw e; });
        }
        return window.DeckCards.turnOver(w, loadFace).then(function () {
          if (failed) {
            setLine(failed.words || OFFLINE, 'refuse');
            var b2 = $('[data-dko-turn]', acts); if (b2) b2.disabled = false;
            return;
          }
          it.turned = true; it.up = w.outerHTML; it.label = labelOf(w);
          topOfScroll();
          showLeaf(it, true);
          renderActions('up', false);
          stateLine();
          var f = $('[data-dko-primary]', acts); if (f) f.focus({ preventScroll: true });
          again = true;
        });
      });
    }

    /** bringBack: a drawn card returns to the stage; the one that was there takes its place in the row. */
    function bringBack(it, tb) {
      if (busy || dead || it === cur) return;
      run(function () {
        var oldCur = cur, oldEl = cardEl;
        var trayFrom = tb.getBoundingClientRect();
        var curFrom = oldEl ? oldEl.getBoundingClientRect() : null;
        var newTb = null;
        if (oldCur) { newTb = trayCardEl(oldCur); tb.replaceWith(newTb); newTb.style.visibility = 'hidden'; }
        else { tb.remove(); }
        cur = it;
        var stageP = moveFan(false);
        var nw = it.turned ? makeUp(it) : makeDown(it);
        fadeLeaf();
        if (oldEl) { oldEl.remove(); }
        slotCard(nw); cardEl = nw; topOfScroll();
        var ps = [flyIn(nw, trayFrom, 420), stageP];
        if (newTb) { newTb.style.visibility = ''; ps.push(flyIn(newTb, curFrom, 420)); }
        renderTrayCount();
        if (!newTb) ps.push(setTray(trayItems().length > 0));
        return Promise.all(ps).then(function () {
          if (it.turned) { showLeaf(it, true); renderActions('up'); }
          else { clearLeaf(); renderActions('down'); var b = $('[data-dko-cardturn]', nw); if (b) b.focus({ preventScroll: true }); }
          stateLine();
          labelBacks();
          if (!newTb) renderTray();
        });
      });
    }

    /**
     * drawAnother: the card on the stage is set aside into the drawn row and the
     * fan lifts back to the middle, ready to pull. It draws nothing itself.
     */
    function drawAnother() {
      if (busy || dead || fanOff()) return idleP;
      return run(function () {
        var old = cur, oldEl = cardEl, ps = [];
        if (old && oldEl) {
          var from = oldEl.getBoundingClientRect();
          cur = null; cardEl = null;
          var trayP = renderTray(old.id);
          var tb = trayCardOf(old.id);
          if (tb) { tb.style.visibility = ''; ps.push(flyIn(tb, from, 420)); }
          ps.push(trayP);
          oldEl.remove(); emptySlot(); fadeLeaf();
        }
        ps.push(moveFan(true));
        setLine('');
        renderActions('none');
        labelBacks();
        say('Pull one.', true);
        return Promise.all(ps).then(function () {
          labelBacks();
          ctx.say('Pull one.');
          focusFan();
        });
      });
    }

    function subLine() { return view.asked ? view.asked.sub : view.sub; }

    function dropCurrent(thenLine, actionP, how) {
      var it = cur, w = cardEl;
      return actionP.then(function () {
        items = items.filter(function (x) { return x !== it; });
        cur = null; cardEl = null;
        fadeLeaf();
        var lv = level();
        var leaveP = lv === 'off' ? Promise.resolve()
          : lv === 'calm' ? fade(w, 1, 0, 200, IN())
          : how === 'deal' ? deckMove(w, 'deal', Math.max(160, root.getBoundingClientRect().right - w.getBoundingClientRect().left + 20), 24)
          : deckMove(w, 'play', 0, -(w.getBoundingClientRect().height + 80));
        return leaveP;
      }).then(function () {
        w.remove(); emptySlot(); fanMsg = null;
        renderTray(); labelBacks(); renderHint(); ctx.setSub(subLine());
        setLine(thenLine);
        renderActions('none', true);
        ctx.say(thenLine);
        again = true;
      }, function (err) {
        setLine(err.words || OFFLINE, 'refuse');
        throw err;
      });
    }
    function leave(verb) {
      if (busy || dead || !cur) return idleP;
      return run(function () {
        // A Director's drawn card is in nobody's hand, so it is dealt to everyone; a player shows one from their own.
        var sent = verb === 'show' && isDir ? api.verb(cur.id, 'deal', { to: 'table' }) : api.verb(cur.id, verb);
        return dropCurrent(verb !== 'show' ? 'Played.' : isDir ? 'Everyone sees it.' : 'The others with this deck see it.', sent, 'play');
      });
    }
    function dealTo(hero) {
      if (busy || dead || !cur) return;
      run(function () { return dropCurrent('Dealt to ' + hero.name + '.', api.verb(cur.id, 'deal', { to: 'hand', heroId: hero.id }), 'deal'); });
    }
    /** Put it back: face down at once, then it slides into the fan, which opens a gap for it. */
    function putBack() {
      if (busy || dead || !cur) return idleP;
      return run(function () {
        var it = cur, w = cardEl;
        return api.verb(it.id, 'put-back').then(function () {
          items = items.filter(function (x) { return x !== it; });
          cur = null; cardEl = null; fadeLeaf();
          view.pile += 1;
          var down = makeDown(it);
          var tb0 = $('.dk-turn', down); if (tb0) tb0.remove();
          w.replaceWith(down); slot.insertBefore(down, ground);
          var gap = null;
          if (targetN() > backs.length) gap = addBack(Math.floor(backs.length / 2), true);
          var settled = layout();
          var lv = level();
          var to = gap ? gap.el.getBoundingClientRect() : fanbox.getBoundingClientRect();
          var flight;
          if (lv === 'full') flight = flyOut(down, gap ? to : { left: to.left + to.width / 2 - BW / 2, top: to.top, width: BW, height: BH, right: 0, bottom: 0 }, 380);
          else if (lv === 'calm') flight = fade(down, 1, 0, 200, IN());
          else flight = Promise.resolve();
          return Promise.all([settled, flight]).then(function () {
            down.remove(); emptySlot();
            if (gap) { gap.el.style.visibility = ''; if (lv !== 'off') fade(gap.el, 0, 1, 120); }
            fanMsg = null; labelBacks(); renderHint(); ctx.setSub(subLine()); renderTray();
            setLine('Back in the deck.');
            renderActions('none', true);
            ctx.say('Back in the deck.');
            again = true;
          });
        }, function (err) { setLine(err.words || OFFLINE, 'refuse'); });
      });
    }

    // ---- Deal to…: a small list of the party's heroes ----
    var dealMenu = null;
    function closeDeal() {
      if (!dealMenu) return;
      var m = dealMenu; dealMenu = null;
      var b = $('[data-dko-deal]', acts); if (b) b.setAttribute('aria-expanded', 'false');
      if (level() === 'off') m.remove(); else anim(m, [{ opacity: 1 }, { opacity: 0 }], 80, IN()).then(function () { m.remove(); });
    }
    function openDeal(btnEl) {
      if (dealMenu) { closeDeal(); return; }
      var m = el('<div class="dkd-menu" role="menu" aria-label="Deal to"><p class="dkd-menu-t">Deal to</p></div>');
      if (!heroes.length) { var none = el('<p class="dkd-menu-t"></p>'); none.textContent = 'No heroes in the party yet.'; m.appendChild(none); }
      heroes.forEach(function (h) {
        var b = el('<button type="button" role="menuitem" class="dkd-mi"></button>'); b.textContent = h.name;
        b.setAttribute('data-hero', h.id);
        b.addEventListener('click', function () { closeDeal(); dealTo(h); });
        m.appendChild(b);
      });
      acts.appendChild(m);
      var r = btnEl.getBoundingClientRect(), ar = acts.getBoundingClientRect(), pr = ctx.panel.getBoundingClientRect();
      var mh = m.offsetHeight, below = !phone && (pr.bottom - r.bottom - 12) >= mh;
      m.style.left = Math.max(0, r.left - ar.left) + 'px';
      if (below) { m.style.bottom = 'auto'; m.style.top = (r.bottom - ar.top + 6) + 'px'; }
      else { m.style.top = 'auto'; m.style.bottom = (ar.bottom - r.top + 6) + 'px'; }
      btnEl.setAttribute('aria-expanded', 'true');
      dealMenu = m; grow(m);
      var first = $('.dkd-mi', m); if (first) first.focus({ preventScroll: true });
      m.addEventListener('keydown', function (e) {
        var its = $$('.dkd-mi', m), i = its.indexOf(document.activeElement);
        if (!its.length) return;
        if (e.key === 'ArrowDown') { e.preventDefault(); its[(i + 1) % its.length].focus(); }
        else if (e.key === 'ArrowUp') { e.preventDefault(); its[(i - 1 + its.length) % its.length].focus(); }
        else if (e.key === 'Tab') { closeDeal(); }
      });
    }
    function onDocClick(e) { if (dealMenu && !dealMenu.contains(e.target) && !e.target.closest('[data-dko-deal]')) closeDeal(); }
    document.addEventListener('click', onDocClick, true);
    closers.push(ctx.onEscape(function () {
      if (!dealMenu) return false;
      closeDeal();
      var b = $('[data-dko-deal]', acts); if (b) b.focus();
      return true;
    }));

    // ---- reading the server again ----
    function itemOf(s) {
      var up = resize(s.html, 'open');
      return { id: s.copyId, turned: true, up: up ? up.outerHTML : '', leaf: leafOf(s.html), label: up ? labelOf(up) : '' };
    }
    /** applyView: the server's numbers and words, and (Director) cards shown elsewhere or taken away. */
    function applyView(v) {
      view = Object.assign({}, view, v);
      if (isDir && v.shown) {
        var ids = v.shown.map(function (s) { return s.copyId; });
        items.filter(function (it) { return ids.indexOf(it.id) < 0; }).forEach(function (it) {
          items = items.filter(function (x) { return x !== it; });
          if (it === cur) {
            var w = cardEl; cur = null; cardEl = null;
            fadeLeaf(); emptySlot();
            if (w) fade(w, 1, 0, 150, IN()).then(function () { w.remove(); });
            setLine('That card was taken away.');
            ctx.say('That card was taken away.');
          }
        });
        v.shown.forEach(function (s) {
          if (items.some(function (it) { return it.id === s.copyId; })) return;
          items.push(itemOf(s));
          drewOnce = true;
        });
      }
      ctx.setSub(subLine());
      renderTray();
      if (cur) renderActions(cur.turned ? 'up' : 'down');
      else if (!stageMode) renderActions('none');
      return syncFan();
    }
    function refreshView() {
      if (dead) return Promise.resolve();
      if (busy) { again = true; return idleP; }
      return api.view().then(function (v) {
        if (dead) return undefined;
        if (busy) { again = true; return undefined; }
        return applyView(v);
      }, function (e) {
        if (e && e.status === 404 && !dead) setLine(GONE, 'refuse');
      });
    }
    function onLive() { clearTimeout(timer); timer = setTimeout(refreshView, 150); }
    window.addEventListener(LIVE_EVENT, onLive);

    // ---- start ----
    if (isDir) (view.shown || []).forEach(function (s) { items.push(itemOf(s)); });
    if (items.length) drewOnce = true;
    ctx.setSub(subLine());
    if (o.startCopy) {
      var start = items.filter(function (it) { return it.id === o.startCopy; })[0];
      if (start) {
        cur = start;
        cardEl = makeUp(start); slotCard(cardEl); showLeaf(start, false);
        renderActions('up'); stateLine();
      } else { stageMode = true; applyMode(); renderActions('none'); }
    } else {
      renderActions('none');
    }
    renderTray();
    fit(); more();
    renderHint();
    // The fan deals out once the panel has grown (60ms apart, at most seven), then waits for a pull.
    idleP = ctx.ready.then(function () { return wait(level() === 'off' ? 0 : ms(200)); }).then(function () {
      if (dead) return undefined;
      busy = true;
      var n = targetN();
      for (var i = 0; i < n; i++) addBack(null, false);
      return layout({ stagger: true }).then(function () {
        busy = false;
        renderHint();
        if (!cur) { var f = backs[Math.floor(backs.length / 2)]; if (f) { activeIdx = backs.indexOf(f); rove(); if (!f.el.disabled) f.el.focus({ preventScroll: true }); } }
        else { var p = $('[data-dko-primary]', acts); if (p) p.focus({ preventScroll: true }); }
        if (again) { again = false; refreshView(); }
      });
    });

    return {
      whenIdle: function () { return idleP; },
      destroy: function () {
        dead = true; clearTimeout(timer);
        document.removeEventListener('click', onDocClick, true);
        window.removeEventListener(LIVE_EVENT, onLive);
        closers.forEach(function (f) { f(); });
        if (ro) ro.disconnect();
      }
    };
  }

  // ---- One of three ----

  /**
   * mountPick: a Director laid a few cards in front of this player, face up.
   * They turn over one after another, a press raises one to read it, and
   * "Take this one" puts it in the hero's hand; the others go back.
   */
  function mountPick(ctx, o, view) {
    var phone = ctx.phone, base = baseOf(o.campaignId), dead = false, busy = false, picked = null, done = false;
    var root = el('<div class="dko dkp" data-dkp' + (phone ? ' data-phone' : '') + '>' +
      '<div class="dkp-row" role="radiogroup" data-dkp-row></div><div class="dkp-read" data-dkp-read aria-live="polite"></div>' +
      '<div class="dko-foot"><p class="dko-line" role="status" data-dko-line></p><div class="dko-acts"></div></div></div>');
    ctx.body.appendChild(root);
    var row = $('[data-dkp-row]', root), read = $('[data-dkp-read]', root), line = $('[data-dko-line]', root), acts = $('.dko-acts', root);
    row.setAttribute('aria-label', 'Cards from ' + view.name);
    function word(text, cls, fn, attr) { var b = el('<button type="button" class="' + cls + '"></button>'); b.textContent = text; b.setAttribute(attr, ''); b.addEventListener('click', fn); acts.appendChild(b); return b; }
    var take = word('Take this one', 'btn-primary dkd-btn', function () { choose(); }, 'data-dkp-take');
    take.hidden = true;
    var later = word('Later', 'dkd-word', function () { ctx.close(); }, 'data-dkp-later');
    line.textContent = 'Press a card to read it.';

    var cards = view.offer.map(function (c, i) {
      var b = el('<button type="button" class="dkp-card" role="radio" aria-checked="false"><span class="dkp-in"></span></button>');
      var inner = $('.dkp-in', b), up = c.gone ? null : resize(c.html, phone ? 'hand' : 'open');
      var it = { place: c.place, el: b, inner: inner, up: up, name: '', html: c.html };
      if (!up) {
        b.disabled = true; b.setAttribute('data-gone', '');
        b.setAttribute('aria-label', 'Card ' + (i + 1) + ' is not in the pile any more');
        inner.textContent = 'Not in the pile any more';
      } else {
        it.name = labelOf(up) || 'Card ' + (i + 1);
        b.setAttribute('aria-label', it.name);
        inner.appendChild(level() === 'off' ? up : el(view.backHtml.replace(/dk-sz-hand/g, phone ? 'dk-sz-hand' : 'dk-sz-open')));
        b.addEventListener('click', function () { raise(it); });
      }
      row.appendChild(b);
      return it;
    });
    var live = cards.filter(function (c) { return c.up; });
    function rove() { live.forEach(function (c, i) { c.el.tabIndex = picked ? (c === picked ? 0 : -1) : (i ? -1 : 0); }); }
    rove();
    row.addEventListener('keydown', function (e) {
      var i = live.map(function (c) { return c.el; }).indexOf(document.activeElement), d = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 0;
      if (i < 0 || !d || busy) return;
      e.preventDefault();
      var n = live[(i + d + live.length) % live.length];
      n.el.focus({ preventScroll: true }); raise(n);
    });

    /** flip: one side goes edge on and the other comes round; Calm fades. */
    function flip(it, node, delay) {
      var lv = level();
      function put() { it.inner.textContent = ''; it.inner.appendChild(node); }
      if (lv === 'off') { put(); return Promise.resolve(); }
      var a = lv === 'calm' ? [{ opacity: 1 }, { opacity: 0 }] : [{ transform: 'perspective(900px) rotateY(0deg)' }, { transform: 'perspective(900px) rotateY(90deg)' }];
      var b = lv === 'calm' ? [{ opacity: 0 }, { opacity: 1 }] : [{ transform: 'perspective(900px) rotateY(-90deg)' }, { transform: 'perspective(900px) rotateY(0deg)' }];
      return wait(delay || 0).then(function () { return anim(it.inner, a, 150, IN()); }).then(function (x) { put(); settle(x); return anim(it.inner, b, 240, OUT()); }).then(settle);
    }
    function wordsOf(it) {
      var leaf = leafOf(it.html);
      if (leaf) return el(leaf);
      if (!phone) return null;
      var t = document.createElement('template');
      t.innerHTML = it.html;
      var w = $('.dk-words', t.content);
      if (!w) return null;
      var out = el('<div class="dk-leaf"><span class="dk-lfi"><b class="dk-dn"></b></span></div>');
      $('.dk-dn', out).textContent = it.name.split(',')[0];
      $('.dk-lfi', out).appendChild(w);
      return out;
    }
    function raise(it) {
      if (busy || done || picked === it) return;
      picked = it;
      cards.forEach(function (c) { c.el.setAttribute('aria-checked', c === it ? 'true' : 'false'); });
      row.setAttribute('data-picked', '');
      read.textContent = '';
      var w = wordsOf(it);
      if (w) { read.appendChild(w); peek(w); }
      line.textContent = ''; line.removeAttribute('data-tone');
      take.hidden = false;
      rove();
    }
    function choose() {
      if (!picked || busy) return;
      busy = true; take.disabled = true; take.setAttribute('data-working', '');
      send('POST', base + '/' + enc(o.deckId) + '/draw', { heroId: view.heroId || o.heroId, count: 1, pick: picked.place, askKey: view.askKey }).then(function () {
        done = true;
        row.setAttribute('data-done', '');
        var rest = live.filter(function (c) { return c !== picked; });
        return Promise.all(rest.map(function (c, i) {
          return flip(c, el(view.backHtml.replace(/dk-sz-hand/g, phone ? 'dk-sz-hand' : 'dk-sz-open')), i * 70).then(function () {
            return level() === 'full' ? anim(c.el, [{ transform: 'none', opacity: 1 }, { transform: 'translateY(60px) scale(.9)', opacity: 0 }], 240, IN()) : fade(c.el, 1, 0, 150, IN());
          }).then(function () { c.el.style.visibility = 'hidden'; });
        }));
      }).then(function () {
        if (dead) return;
        line.textContent = 'In your hand. The others are back in the deck.';
        ctx.say(line.textContent);
        take.remove(); later.textContent = 'Close'; later.className = 'btn-primary dkd-btn';
        later.focus({ preventScroll: true });
        if (level() === 'full') {
          var r = picked.el.getBoundingClientRect(), p = row.getBoundingClientRect();
          anim(picked.el, [{ transform: 'none' }, { transform: 'translateX(' + (p.left + p.width / 2 - r.left - r.width / 2) + 'px)' }], 280, OUT());
        }
      }, function (e) {
        busy = false; take.disabled = false; take.removeAttribute('data-working');
        line.textContent = e.words || OFFLINE; line.setAttribute('data-tone', 'refuse');
      });
    }

    ctx.ready.then(function () {
      if (level() === 'off') return undefined;
      return Promise.all(live.map(function (c, i) { return flip(c, c.up, 260 + i * 170); }));
    }).then(function () {
      if (dead) return;
      if (!picked && live[0] && (document.activeElement === ctx.panel || document.activeElement === document.body)) live[0].el.focus({ preventScroll: true });
      ctx.say(cards.length + ' cards to pick from.');
    });
    return { destroy: function () { dead = true; } };
  }

  /**
   * open: read the deck's draw-view, then show the overlay. The returned
   * promise rejects with the server's words when the deck cannot be opened.
   */
  function open(o) {
    if (current) return Promise.resolve(current);
    o = o || {};
    var from = o.from;
    current = {};
    if (from && C.working) C.working(from, true);
    return send('GET', baseOf(o.campaignId) + '/' + enc(o.deckId) + '/draw-view' + (o.preview ? '?preview=1' : '')).then(jsonOf).then(function (view) {
      if (from && C.working) C.working(from, false);
      current = shell({
        title: view.asked ? view.asked.title : view.name, sub: view.asked ? view.asked.sub : view.sub, from: from, onClose: o.onClose,
        mount: function (c) { return view.offer && view.offer.length ? mountPick(c, o, view) : mountDraw(c, o, view); }
      });
      return current;
    }, function (e) {
      if (from && C.working) C.working(from, false);
      current = null;
      throw e;
    });
  }

  // ---- The dealt-card pop-up ----

  /**
   * arrive: a card a Director dealt, face down and centred, on whatever campaign
   * page the player has open. It is marked seen as it opens, so a reload or a
   * second device does not show it again. The face is asked for only when the
   * player turns it. Resolves false when another overlay is already open.
   */
  function arrive(o) {
    var card = o && o.card;
    if (!card || current) return Promise.resolve(false);
    var base = baseOf(o.campaignId);
    send('POST', base + '/hand/fresh/' + enc(card.copyId) + '/seen').catch(function () { /* told again next time */ });
    current = {};
    var ctx = shell({
      arrive: true, title: card.deckName, sub: card.sub || '',
      mount: function (c) {
        var tall = card.shape === 'tall';
        var root = el('<div class="dko dko-arrive" data-dko-arrive>' +
          '<div class="dko-slot" data-dko-slot><span class="dko-ground" aria-hidden="true"></span></div>' +
          '<div class="dko-leafcol" data-dko-leaf aria-live="off"></div>' +
          '<p class="dko-line" role="status" data-dko-line>Face down. Turn it over to read it.</p>' +
          '<div class="dko-acts" data-dko-acts></div></div>');
        if (!tall) root.setAttribute('data-noleaf', '');
        c.body.appendChild(root);
        var slot = $('[data-dko-slot]', root), leafBox = $('[data-dko-leaf]', root), line = $('[data-dko-line]', root), acts = $('[data-dko-acts]', root);
        var shape = window.DeckCards ? window.DeckCards.shapeOf(card.shape) : card.shape;
        var tn = window.DeckCards ? window.DeckCards.turnOf(card.turn) : card.turn;
        var w = el('<div class="dk-wrap dko-card dk-sz-open dk-s-' + esc(shape) + ' dk-t-' + esc(tn) + '" data-dk-card data-turn="' + esc(tn) + '" data-shape="' + esc(shape) + '" data-state="down">' +
          '<span class="dk-turner">' + String(card.backHtml).replace(/dk-sz-hand/g, 'dk-sz-open') + '<span class="dk-faceslot"></span></span>' +
          '<button type="button" class="dk-turn" data-dko-cardturn></button>' +
          '<span class="dk-sr dk-live" role="status" aria-live="polite"></span></div>');
        w.setAttribute('data-copy', card.copyId);
        $('.dk-turn', w).setAttribute('aria-label', 'Turn over the card dealt to you from ' + card.deckName);
        slot.insertBefore(w, $('.dko-ground', slot));
        slot.setAttribute('data-has', '');
        var busy = false, turned = false;
        function later() { return btn('Later', 'dkd-word', function () { ctx.close(); }, { 'data-dko-later': '' }); }
        function btn(text, cls, fn, attrs) {
          var b = el('<button type="button" class="' + cls + '"></button>');
          b.textContent = text;
          Object.keys(attrs || {}).forEach(function (k) { b.setAttribute(k, attrs[k]); });
          b.addEventListener('click', fn);
          return b;
        }
        function turnIt() {
          if (busy || turned) return;
          busy = true;
          line.textContent = 'Turning…';
          var failed = null;
          var go = $('[data-dko-turn]', acts); if (go) go.disabled = true;
          function loadFace() {
            return send('POST', base + '/hand/' + enc(card.deckId) + '/copies/' + enc(card.copyId) + '/turn?size=open').then(textOf).then(function (html) {
              var t = document.createElement('template');
              t.innerHTML = html;
              var wrap = $('.dk-wrap', t.content), src = wrap || t.content;
              var lf = $('.dk-leaf', src);
              var leaf = lf ? lf.outerHTML : '';
              if (lf) lf.parentNode.removeChild(lf);
              if (tall && leaf) { var l = el(leaf); leafBox.appendChild(l); l.style.visibility = 'hidden'; w.__leaf = l; }
              if (wrap) return wrap.innerHTML;
              var d = document.createElement('div');
              d.appendChild(t.content.cloneNode(true));
              return d.innerHTML;
            }, function (e) { failed = e; throw e; });
          }
          window.DeckCards.turnOver(w, loadFace).then(function () {
            busy = false;
            if (failed) {
              line.textContent = failed.words || OFFLINE; line.setAttribute('data-tone', 'refuse');
              if (go) go.disabled = false;
              var tb = $('.dk-turn', w); if (tb) tb.disabled = false;
              return;
            }
            turned = true;
            line.textContent = 'In your hand.'; line.removeAttribute('data-tone');
            if (w.__leaf) { w.__leaf.style.visibility = ''; peek(w.__leaf); }
            acts.textContent = '';
            var close = btn('Close', 'btn-primary dkd-btn', function () { ctx.close(); }, { 'data-dko-later': '' });
            acts.appendChild(close);
            close.focus({ preventScroll: true });
            c.say('In your hand.');
          });
        }
        $('.dk-turn', w).addEventListener('click', function (e) { e.preventDefault(); turnIt(); });
        acts.appendChild(btn('Turn it over', 'btn-primary dkd-btn', turnIt, { 'data-dko-turn': '' }));
        acts.appendChild(later());
        c.ready.then(function () { var b = $('.dk-turn', w); if (b && !turned) b.focus({ preventScroll: true }); c.say('A card was dealt to you. Face down.'); });
        return { destroy: function () { /* nothing outside the panel */ } };
      },
      onClose: function () { current = null; if (o.onClose) o.onClose(); }
    });
    current = ctx;
    return Promise.resolve(ctx);
  }

  // ---- The DM Screen section: Card decks ----

  // What a Director has picked in the section, kept per campaign so a redraw of
  // the DM Screen or a live change puts the same deck, person and card back.
  var picked = {};
  function freshPick() { return { deck: '', who: 'me', how: 'any', card: '', cardName: '', sel: '', held: '', more: false, news: '' }; }

  /** flyTo: a copy of a card travels from where it lies to another place on the page. */
  function flyTo(node, rect) {
    if (!node || !rect || !rect.width || level() !== 'full') return Promise.resolve();
    var r = node.getBoundingClientRect();
    if (!r.width) return Promise.resolve();
    var box = el('<div class="dkd-fly" aria-hidden="true"></div>');
    box.appendChild(node.cloneNode(true));
    box.style.cssText = 'left:' + r.left + 'px;top:' + r.top + 'px;width:' + r.width + 'px;height:' + r.height + 'px';
    document.body.appendChild(box);
    var a = center(r), b = center(rect), s = Math.max(0.2, Math.min(1.2, rect.height / r.height));
    return anim(box, [
      { transform: 'none', opacity: 1 },
      { opacity: 1, offset: 0.75 },
      { transform: 'translate(' + (b.x - a.x) + 'px,' + (b.y - a.y) + 'px) scale(' + s + ')', opacity: 0 }
    ], 420, tok('--ease-in-out', 'ease-in-out')).then(function () { box.remove(); });
  }

  /**
   * read: one card opened for a Director, as large as the window lets it be,
   * with its words and where it has been. Reading turns nothing over.
   */
  function read(o) {
    if (current) return current.ready.then(function () { return current; });
    var token = { ready: null };
    current = token;
    token.ready = send('GET', baseOf(o.campaignId) + '/hand/' + enc(o.deckId) + '/copies/' + enc(o.copyId)).then(textOf).then(function (html) {
      var t = document.createElement('template');
      t.innerHTML = html;
      var card = $('[data-dkh-front] .dk-wrap', t.content), words = $('[data-dkh-read]', t.content), story = $('[data-dkh-story]', t.content);
      if (!card) { var e = new Error('no card'); e.words = GONE; throw e; }
      card.removeAttribute('data-widget');
      var ctx = shell({
        title: o.name, sub: o.deckName, from: o.from,
        mount: function (c) {
          var root = el('<div class="dkr"><div class="dkr-card"></div><div class="dkr-side"></div></div>');
          $('.dkr-card', root).appendChild(card);
          var side = $('.dkr-side', root);
          if (words && !words.textContent.trim()) { var w = $('.dk-words', card); if (w) words.appendChild(w.cloneNode(true)); }
          if (words) side.appendChild(words);
          if (story) { story.hidden = false; side.appendChild(story); }
          c.body.appendChild(root);
          return {};
        },
        onClose: o.onClose
      });
      current = ctx;
      return ctx;
    });
    token.ready.catch(function () { if (current === token) current = null; });
    return token.ready;
  }

  /**
   * mountScreen: wire one server-drawn section. The server owns the markup and
   * every count; this keeps what is picked, puts it back on the markup (paint)
   * and sends the one move the button names. After each move, and on a live
   * change, the section is read again.
   */
  function mountScreen(root) {
    if (root.__dkd) return;
    root.__dkd = true;
    var cid = root.getAttribute('data-campaign'), base = baseOf(cid);
    var st = picked[cid] || (picked[cid] = freshPick());
    var plays = false, busy = false, syncing = null, again = false, timer = 0, drag = null, sure = false;
    var grids = {};            // deck id -> the chooser's markup, until the next move

    function by(attr, val, box) { return $$('[' + attr + ']', box || root).filter(function (n) { return n.getAttribute(attr) === val; })[0] || null; }
    function deckBtn() { return by('data-dkd-deck', st.deck); }
    function nameOf(n) { return (n && n.getAttribute('data-name')) || ''; }
    function whoBtn(id) { return by('data-dkd-who', id || st.who); }
    function heroBtns() { return $$('[data-dkd-who]', root).filter(function (b) { var w = b.getAttribute('data-dkd-who'); return w !== 'me' && w !== 'all' && !b.disabled; }); }
    function url(deck, rest) { return base + '/' + enc(deck) + rest; }
    function post(deck, rest, body) { return send('POST', url(deck, rest), body || {}).then(jsonOf); }
    function copyAct(deck, copy, verb, body) { return post(deck, '/copies/' + enc(copy) + '/' + verb, body); }

    /** setErr: the line under the part that was pressed; '' clears them all. */
    function setErr(where, text) {
      ['err', 'mineerr', 'outerr'].forEach(function (k) {
        var p = $('[data-dkd-' + k + ']', root);
        if (p) { p.textContent = k === where ? text || '' : ''; p.hidden = !(k === where && text); }
      });
      // The part it belongs to may be gone by now; the news line always is there.
      if (text && !$('[data-dkd-' + where + ']', root)) setNews(text);
    }
    function setNews(text) {
      st.news = text || '';
      var n = $('[data-dkd-news]', root);
      if (n && n.textContent !== st.news) n.textContent = st.news;
    }

    // ---- what is picked, on the markup ----
    function radio(nodes, on) {
      nodes.forEach(function (b) { b.setAttribute('aria-checked', b === on ? 'true' : 'false'); });
      var live = nodes.filter(function (b) { return !b.hidden && !b.disabled; });
      live.forEach(function (b) { b.tabIndex = b === on || (live.indexOf(on) < 0 && b === live[0]) ? 0 : -1; });
    }
    function paint() {
      var decks = $$('[data-dkd-deck]', root);
      if (!decks.length) return;
      if (!deckBtn()) { st.deck = decks[0].getAttribute('data-dkd-deck'); st.card = ''; }
      var deck = deckBtn(), only = deck.getAttribute('data-only') || '';
      decks.forEach(function (b) {
        b.setAttribute('aria-pressed', b === deck ? 'true' : 'false');
        if (b.hasAttribute('data-dkd-rest')) b.hidden = !st.more && b !== deck;
      });
      var more = $('[data-dkd-more]', root);
      if (more) { more.setAttribute('aria-expanded', st.more ? 'true' : 'false'); more.textContent = st.more ? 'Fewer decks' : 'All decks · ' + decks.length; }
      $('[data-dkd-edit]', root).setAttribute('href', base + '/workshop/' + enc(st.deck));
      $('[data-dkd-gather]', root).disabled = deck.getAttribute('data-out') === '0';
      $('[data-dkd-sure]', root).hidden = !sure;
      setNews(st.news);

      var whos = $$('[data-dkd-who]', root);
      whos.forEach(function (b) {
        var w = b.getAttribute('data-dkd-who');
        b.disabled = !!only && w !== 'me' && w !== only;
        b.title = b.disabled ? 'This deck belongs to one hero' : '';
      });
      if (!whoBtn() || whoBtn().disabled) st.who = 'me';
      radio(whos, whoBtn());
      var me = st.who === 'me', all = st.who === 'all', who = nameOf(whoBtn());
      plays = all ? heroBtns().some(function (b) { return b.hasAttribute('data-player'); }) : !me && whoBtn().hasAttribute('data-player');
      if ((st.how === 'three' && !plays) || (st.how === 'one' && all)) { st.how = 'any'; st.card = ''; }
      $$('[data-dkd-how]', root).forEach(function (b) {
        var h = b.getAttribute('data-dkd-how');
        b.hidden = (h === 'three' && !plays) || (h === 'one' && all);
      });
      radio($$('[data-dkd-how]', root), by('data-dkd-how', st.how));
      chooser();

      var one = st.how === 'one', wait4 = one && !st.card, card = st.cardName;
      var go = $('[data-dkd-go]', root), give = $('[data-dkd-justgive]', root), hint = $('[data-dkd-hint]', root), fan = $('[data-dkd-fan]', root);
      var them = all ? 'everyone' : who;
      go.textContent = me ? (one && card ? 'Take ' + card : 'Draw')
        : !plays ? 'Give ' + (one && card ? card + ' to ' + them : them + (all ? ' a card' : ' one'))
        : st.how === 'three' ? 'Ask ' + them + ' to pick' : 'Ask ' + them + ' to draw';
      go.disabled = wait4 || busy;
      give.hidden = me || !plays || st.how === 'three';
      give.textContent = one && card ? 'Just give it to ' + them : 'Just give ' + them + (all ? ' a card' : ' one');
      give.disabled = wait4 || busy;
      fan.hidden = !me || st.how !== 'any';
      hint.textContent = wait4 ? 'Press a card.'
        : me ? (one ? 'Comes straight to you. The deck stays shuffled.' : 'Only you see it first.')
        : !plays ? (all ? 'Nobody plays these heroes yet, so nobody can be asked.' : 'Nobody plays ' + who + ' yet, so nobody can be asked.')
        : st.how === 'three' ? (all ? 'Each player sees three cards and keeps one.' : who + ' sees three cards face up and keeps one.')
        : one ? who + ' draws as usual and is not told you chose it.'
        : all ? 'Each player draws one on their own screen.' : who + ' draws on their own screen.';

      var mine = $$('[data-dkd-copy]', root);
      if (mine.length) {
        if (!by('data-dkd-copy', st.sel)) st.sel = mine[mine.length - 1].getAttribute('data-dkd-copy');
        mine.forEach(function (b) { b.setAttribute('aria-pressed', b.getAttribute('data-dkd-copy') === st.sel ? 'true' : 'false'); });
        $$('[data-dkd-words]', root).forEach(function (w) { w.hidden = w.getAttribute('data-dkd-words') !== st.sel; });
        var lone = by('data-dkd-copy', st.sel).getAttribute('data-only') || '';
        $$('[data-dkd-give]', root).forEach(function (b) { b.disabled = !!lone && b.getAttribute('data-dkd-give') !== lone; });
      }
      $$('[data-dkd-held]', root).forEach(function (b) {
        var id = b.getAttribute('data-dkd-held'), open = id === st.held;
        b.setAttribute('aria-expanded', open ? 'true' : 'false');
        by('data-dkd-heldacts', id).hidden = !open;
      });
    }

    /** chooser: the deck face up, read only when a Director wants to choose from it. */
    function chooser() {
      var box = $('[data-dkd-chooser]', root), deck = st.deck;
      if (st.how !== 'one') { box.hidden = true; return; }
      box.hidden = false;
      if (grids[deck] === undefined) {
        if (!$('[data-dkd-grid]', box) || $('[data-dkd-grid]', box).getAttribute('data-dkd-grid') !== deck) box.innerHTML = '<p class="dkd-hint">Opening the deck…</p>';
        grids[deck] = null;
        send('GET', url(deck, '/chooser')).then(textOf).then(function (html) { grids[deck] = html; if (root.isConnected) paint(); }, function (e) {
          delete grids[deck];
          st.how = 'any';
          paint(); setErr('err', e.words);
        });
        return;
      }
      if (grids[deck] === null) return;
      if (box.__html !== grids[deck]) {
        var top = $('[data-dkd-grid]', box) ? $('[data-dkd-grid]', box).scrollTop : 0;
        box.innerHTML = box.__html = grids[deck];
        $('[data-dkd-grid]', box).scrollTop = top;
      }
      var cards = $$('[data-dkd-card]', box), on = by('data-dkd-card', st.card, box);
      if (st.card && (!on || on.disabled)) { st.card = st.cardName = ''; on = null; }
      radio(cards, on);
    }

    // ---- reading the section again ----
    /** keyOf: what had focus, named by its own attribute, so the same thing gets it back. */
    function keyOf() {
      var a = document.activeElement;
      if (!a || !root.contains(a)) return null;
      var at = Array.prototype.filter.call(a.attributes, function (x) { return /^data-dkd-/.test(x.name); })[0];
      var li = a.closest('[data-dkd-heldacts]');
      return at ? { name: at.name, val: at.value, held: li && li.getAttribute('data-dkd-heldacts') } : null;
    }
    function refocus(k) {
      if (!k) return;
      var box = k.held ? by('data-dkd-heldacts', k.held) : root;
      var t = (box && by(k.name, k.val, box)) || $('[data-dkd-go]', root);
      if (t && t.focus) t.focus({ preventScroll: true });
    }
    function resync() {
      if (!root.isConnected) return Promise.resolve();
      if (syncing) { again = true; return syncing; }
      syncing = send('GET', base + '/screen').then(textOf).then(function (html) {
        var t = document.createElement('template');
        t.innerHTML = html;
        var fresh = $('[data-dkd-screen]', t.content);
        if (!fresh || drag) { again = again || !!drag; return; }
        var was = $$('[data-dkd-held]', root).map(function (b) { return b.getAttribute('data-dkd-held'); });
        var wasAsks = $$('[data-dkd-takeback]', root).length, first = !root.__read;
        var k = keyOf(), pk = $('[data-dkd-picker]', root), picker = pk && !pk.hidden ? pk : null;
        var grid = $('[data-dkd-grid]', root), top = grid ? grid.scrollTop : 0, box = $('[data-dkd-chooser]', root), kept = box ? box.innerHTML : '';
        root.innerHTML = fresh.innerHTML;
        root.__read = true;
        // A half-made choice of decks stays as it was being made.
        if (picker) { $('[data-dkd-picker]', root).replaceWith(picker); $('[data-dkd-choose]', root).setAttribute('aria-expanded', 'true'); }
        // The old grid stays up while the new one is read, so nothing jumps.
        if (kept) { $('[data-dkd-chooser]', root).innerHTML = kept; if ($('[data-dkd-grid]', root)) $('[data-dkd-grid]', root).scrollTop = top; }
        grids = {};
        paint();
        refocus(k);
        if (!first || wasAsks) {
          $$('[data-dkd-held]', root).forEach(function (b) { if (was.indexOf(b.getAttribute('data-dkd-held')) < 0) peek(b); });
        }
      }, function () { /* the section keeps what it shows */ }).then(function () {
        syncing = null;
        if (again) { again = false; return resync(); }
        return undefined;
      });
      return syncing;
    }
    // The DM Screen redraws its sections, so a section that has left the page
    // lets go of its page-wide listener the next time one fires.
    function onLive() {
      if (!root.isConnected) { window.removeEventListener(LIVE_EVENT, onLive); clearTimeout(timer); return; }
      clearTimeout(timer);
      timer = setTimeout(function () { if (!busy) resync(); else again = true; }, 300);
    }
    window.addEventListener(LIVE_EVENT, onLive);

    /**
     * run: one move at a time. fn does it and answers the news line; whatever
     * happens, the section is read again, and a refusal is said where it was pressed.
     */
    function run(where, b, fn) {
      if (busy) return Promise.resolve();
      busy = true; sure = false;
      setErr('', ''); setNews('');
      if (b) { b.setAttribute('data-working', ''); b.disabled = true; }
      return Promise.resolve().then(fn).then(function (news) { return { news: news || '' }; }, function (e) { return { err: e.offline ? OFFLINE : e.words || OFFLINE }; }).then(function (r) {
        return resync().then(function () {
          busy = false;
          if (b && b.isConnected) b.removeAttribute('data-working');
          paint();
          if (r.err) setErr(where, r.err); else setNews(r.news);
        });
      });
    }
    function drawOne(deck) {
      return post(deck, '/draw', { count: 1 }).then(function (j) {
        var id = (j.copyIds && j.copyIds[0]) || j.copyId;
        if (!id) { var e = new Error('no card'); e.words = DRAW_FAILED; throw e; }
        return id;
      });
    }
    /** toHero: a card by name, or any card, into a hero's hand without asking. */
    function toHero(deck, hero, card) {
      if (card) return post(deck, '/deal-card', { cardId: card, to: 'hand', heroId: hero });
      return drawOne(deck).then(function (id) { return copyAct(deck, id, 'deal', { to: 'hand', heroId: hero }); });
    }
    function reset() { st.how = 'any'; st.card = st.cardName = ''; }
    function names(list) { return list.length < 2 ? list.join('') : list.slice(0, -1).join(', ') + ' and ' + list[list.length - 1]; }

    /** each: the same move for every hero in turn; the first refusal stops it, and who was reached is said. */
    function each(heroes, move, done) {
      var got = [];
      return heroes.reduce(function (p, b) {
        return p.then(function () { return move(b.getAttribute('data-dkd-who')); }).then(function () { got.push(nameOf(b)); });
      }, Promise.resolve()).then(function () { return done(got); }, function (e) {
        if (got.length) e.words = done(got) + ' Then it stopped: ' + (e.offline ? OFFLINE : e.words);
        e.offline = e.offline && !got.length;
        throw e;
      });
    }
    function startRect() {
      var c = st.card && by('data-dkd-card', st.card), d = deckBtn();
      var n = (c && $('.dk-wrap', c)) || (d && $('.dkd-back', d));
      return n;
    }
    function go(b, asking) {
      var deck = st.deck, who = st.who, how = st.how, card = how === 'one' ? st.card : '', me = who === 'me';
      var from = startRect(), fromRect = from && from.getBoundingClientRect();
      if (me) {
        run('err', b, function () {
          return (card ? post(deck, '/deal-card', { cardId: card, to: 'me' }).then(function (j) { return j.copyIds && j.copyIds[0]; }) : drawOne(deck)).then(function (id) { st.sel = id || ''; reset(); });
        }).then(function () {
          var c = by('data-dkd-copy', st.sel);
          if (c && fromRect && fromRect.width) flyIn(c, fromRect, 420);
        });
        return;
      }
      var heroes = who === 'all' ? heroBtns() : [whoBtn()];
      if (asking) {
        var body = function (h) { var o = { heroId: h }; if (card) o.cardId = card; if (how === 'three') o.offer = 3; return o; };
        var able = heroes.filter(function (h) { return h.hasAttribute('data-player'); });
        run('err', b, function () {
          return each(able, function (h) { return post(deck, '/ask', body(h)); }, function (got) {
            reset();
            return able.length < heroes.length && got.length === able.length ? names(got) + (got.length > 1 ? ' are asked.' : ' is asked.') + ' Nobody plays the others yet.' : who === 'all' ? names(got) + (got.length > 1 ? ' are asked.' : ' is asked.') : '';
          });
        });
        return;
      }
      run('err', b, function () {
        return each(heroes, function (h) {
          return toHero(deck, h, card).then(function () { return flyTo(from, $('.dkd-face', whoBtn(h)).getBoundingClientRect()); });
        }, function (got) { reset(); return names(got) + (got.length > 1 ? ' have a card each, face down.' : ' has a new card.'); });
      });
    }

    // ---- the cards the Director holds ----
    function mineOf(id) { var c = by('data-dkd-copy', id || st.sel); return c && { node: c, id: c.getAttribute('data-dkd-copy'), deck: c.getAttribute('data-deck'), name: nameOf(c) }; }
    function giveMine(m, hero, b) {
      if (!m) return Promise.resolve();
      return run('mineerr', b, function () {
        return copyAct(m.deck, m.id, 'deal', { to: 'hand', heroId: hero }).then(function () {
          var f = by('data-dkd-give', hero);
          return flyTo($('.dk-wrap', m.node), f && $('.dkd-face', f).getBoundingClientRect());
        }).then(function () { return nameOf(by('data-dkd-give', hero)) + ' has ' + m.name + ' now.'; });
      });
    }
    function mineAct(act, b) {
      var m = mineOf();
      if (!m) return;
      if (act === 'open') { openCard(m, m.node, 'mineerr'); return; }
      run('mineerr', b, function () {
        return (act === 'show' ? copyAct(m.deck, m.id, 'deal', { to: 'table' }) : copyAct(m.deck, m.id, act)).then(function () {
          if (act === 'show') return 'Everyone sees ' + m.name + '.';
          var d = by('data-dkd-deck', m.deck);
          return flyTo($('.dk-wrap', m.node), d && !d.hidden && $('.dkd-back', d).getBoundingClientRect()).then(function () { return m.name + ' is back in the deck.'; });
        });
      });
    }
    function openCard(m, from, where) {
      setErr('', '');
      read({ campaignId: cid, deckId: m.deck, copyId: m.id, name: m.name, deckName: nameOf(by('data-dkd-deck', m.deck)), from: from }).catch(function (e) { setErr(where, e.offline ? OFFLINE : e.words); });
    }

    // ---- the cards that are out ----
    function heldAct(act, b) {
      var id = b.closest('[data-dkd-heldacts]').getAttribute('data-dkd-heldacts'), h = by('data-dkd-held', id);
      var m = { id: id, deck: h.getAttribute('data-deck'), name: nameOf(h) };
      if (act === 'open') { openCard(m, h, 'outerr'); return; }
      run('outerr', b, function () {
        return copyAct(m.deck, m.id, act).then(function () {
          if (act === 'reveal') { st.held = ''; return 'Everyone sees ' + m.name + '.'; }
          return m.name + ' is back in the deck.';
        });
      });
    }
    function revealAll(b) {
      var list = $$('[data-dkd-held][data-hidden]', root).map(function (h) { return { id: h.getAttribute('data-dkd-held'), deck: h.getAttribute('data-deck') }; });
      run('outerr', b, function () {
        var bad = null;
        // Together, so the cards turn at the same moment on every screen.
        return Promise.all(list.map(function (c) { return copyAct(c.deck, c.id, 'reveal').catch(function (e) { bad = bad || e; }); })).then(function () {
          if (bad) throw bad;
          return list.length + ' cards turned over at once.';
        });
      });
    }

    // ---- Choose decks ----
    function savePicks(b) {
      var picker = $('[data-dkd-picker]', root);
      var ids = $$('input[type="checkbox"]', picker).filter(function (i) { return i.checked; }).map(function (i) { return i.value; });
      var say = $('[data-dkd-picks-err]', picker);
      if (!say) { say = el('<p class="dkd-err" role="alert" data-dkd-picks-err hidden></p>'); picker.appendChild(say); }
      say.hidden = true; say.textContent = '';
      b.setAttribute('data-working', ''); b.disabled = true;
      send('PUT', base + '/screen/picks', { deckIds: ids }).then(function () {
        picker.hidden = true; st.more = false;
        return resync().then(function () { var c = $('[data-dkd-choose]', root); if (c) c.focus({ preventScroll: true }); });
      }, function (e) {
        b.removeAttribute('data-working'); b.disabled = false;
        say.textContent = e.offline ? OFFLINE : e.words; say.hidden = false;
      });
    }

    // ---- We're in the same room: no deck offers a peek ----
    root.addEventListener('change', function (e) {
      var t = e.target;
      if (!t.hasAttribute || !t.hasAttribute('data-dkd-room')) return;
      var want = t.checked;
      t.disabled = true;
      send('PUT', base + '/screen/room', { sameRoom: want }).then(function () {
        return resync().then(function () { var n = $('[data-dkd-room]', root); if (n) n.focus({ preventScroll: true }); });
      }, function (er) {
        t.disabled = false; t.checked = !want;
        var n = $('[data-dkd-err]', root);
        if (n) { n.textContent = er.offline ? OFFLINE : er.words; n.hidden = false; }
      });
    });

    root.addEventListener('click', function (e) {
      var t = e.target, b;
      if (!t.closest || root.__dragged) return;
      function hit(a) { b = t.closest('[' + a + ']'); return b && root.contains(b) && !b.disabled ? b.getAttribute(a) : null; }
      var v;
      if ((v = hit('data-dkd-deck')) !== null) { if (v !== st.deck) { st.deck = v; st.card = st.cardName = ''; } sure = false; setErr('', ''); paint(); return; }
      if ((v = hit('data-dkd-who')) !== null) { st.who = v; setErr('', ''); setNews(''); paint(); return; }
      if ((v = hit('data-dkd-how')) !== null) { st.how = v; st.card = st.cardName = ''; setErr('', ''); setNews(''); paint(); return; }
      if ((v = hit('data-dkd-card')) !== null) { st.card = v; st.cardName = nameOf(b); setErr('', ''); paint(); return; }
      if (hit('data-dkd-go') !== null) { go(b, st.who !== 'me' && plays); return; }
      if (hit('data-dkd-justgive') !== null) { go(b, false); return; }
      if (hit('data-dkd-fan') !== null) {
        setErr('', '');
        open({ campaignId: cid, deckId: st.deck, from: b, viewer: 'director', onClose: function () { resync(); } }).catch(function (er) { setErr('err', er.offline ? OFFLINE : er.words); });
        return;
      }
      if ((v = hit('data-dkd-copy')) !== null) { if (st.sel === v) openCard(mineOf(v), b, 'mineerr'); else { st.sel = v; paint(); peek(by('data-dkd-words', v)); } return; }
      if ((v = hit('data-dkd-give')) !== null) { giveMine(mineOf(), v, b); return; }
      if ((v = hit('data-dkd-mineact')) !== null) { mineAct(v, b); return; }
      if ((v = hit('data-dkd-held')) !== null) { st.held = st.held === v ? '' : v; paint(); if (st.held) peek(by('data-dkd-heldacts', v)); return; }
      if ((v = hit('data-dkd-heldact')) !== null) { heldAct(v, b); return; }
      if (hit('data-dkd-revealall') !== null) { revealAll(b); return; }
      if ((v = hit('data-dkd-takeback')) !== null) { var dk = b.getAttribute('data-deck'); run('outerr', b, function () { return send('DELETE', url(dk, '/ask/' + enc(v))).then(function () { return ''; }); }); return; }
      if (hit('data-dkd-more') !== null) { st.more = !st.more; paint(); return; }
      if (hit('data-dkd-gather') !== null) { sure = !sure; paint(); if (sure) { var box = $('[data-dkd-sure]', root); peek(box); $('[data-dkd-gathergo]', box).focus({ preventScroll: true }); } return; }
      if (hit('data-dkd-gatherno') !== null) { sure = false; paint(); $('[data-dkd-gather]', root).focus({ preventScroll: true }); return; }
      if (hit('data-dkd-gathergo') !== null) { var d = st.deck, n = nameOf(deckBtn()); run('err', b, function () { return post(d, '/gather').then(function () { return n + ' is whole again and shuffled.'; }); }); return; }
      if (hit('data-dkd-choose') !== null) {
        var pk = $('[data-dkd-picker]', root), show = pk.hidden;
        b.setAttribute('aria-expanded', show ? 'true' : 'false'); fold(pk, show);
        return;
      }
      if (hit('data-dkd-picks-save') !== null) savePicks(b);
    });
    root.addEventListener('keydown', function (e) {
      var g = e.target.closest && e.target.closest('[role="radiogroup"]');
      var d = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 0;
      if (!g || !d) return;
      var list = $$('[role="radio"]', g).filter(function (b) { return !b.hidden && !b.disabled; }), i = list.indexOf(e.target);
      if (i < 0) return;
      e.preventDefault();
      var n = list[(i + d + list.length) % list.length];
      n.click(); n.focus();
    });

    // ---- Dragging a card of yours to a face ----
    root.addEventListener('dragstart', function (e) { if (e.target.closest('[data-dkd-copy]')) e.preventDefault(); });
    root.addEventListener('pointerdown', function (e) {
      var c = e.target.closest && e.target.closest('[data-dkd-copy]');
      if (!c || e.button || busy) return;
      // By touch only the large card is picked up; the others scroll the row.
      if (e.pointerType === 'touch' && c.getAttribute('aria-pressed') !== 'true') return;
      var x0 = e.clientX, y0 = e.clientY, id = e.pointerId, m = mineOf(c.getAttribute('data-dkd-copy')), box = null, hot = null;
      function spot(x, y) {
        var n = document.elementFromPoint(x, y), f = n && n.closest && n.closest('[data-dkd-give], [data-dkd-who]');
        if (!f || !root.contains(f) || f.disabled) return null;
        var h = f.getAttribute('data-dkd-give') || f.getAttribute('data-dkd-who');
        return h === 'me' || h === 'all' ? null : { node: f, hero: h };
      }
      function light(s) { if (hot) hot.removeAttribute('data-hot'); hot = s && s.node; if (hot) hot.setAttribute('data-hot', ''); }
      function move(ev) {
        if (ev.pointerId !== id) return;
        var dx = ev.clientX - x0, dy = ev.clientY - y0;
        if (!box) {
          if (Math.abs(dx) + Math.abs(dy) < 8) return;
          var r = c.getBoundingClientRect();
          box = drag = el('<div class="dkd-fly dkd-held-up" aria-hidden="true"></div>');
          box.appendChild($('.dk-wrap', c).cloneNode(true));
          box.style.cssText = 'left:' + r.left + 'px;top:' + r.top + 'px;width:' + r.width + 'px;height:' + r.height + 'px';
          document.body.appendChild(box);
          c.style.opacity = '.3';
          root.__dragged = true;
        }
        box.style.transform = 'translate(' + dx + 'px,' + dy + 'px)';
        light(spot(ev.clientX, ev.clientY));
      }
      function end(ev, no) {
        window.removeEventListener('pointermove', move); window.removeEventListener('pointerup', up); window.removeEventListener('pointercancel', stop); document.removeEventListener('keydown', key, true);
        if (!box) return;
        var s = no ? null : spot(ev.clientX, ev.clientY);
        light(null);
        box.remove(); drag = null; c.style.opacity = '';
        // The press that ends a drag must not also press what is under it.
        setTimeout(function () { root.__dragged = false; }, 0);
        if (s) { st.sel = m.id; giveMine(m, s.hero, null); } else if (again) { again = false; resync(); }
      }
      function up(ev) { if (ev.pointerId === id) end(ev); }
      function stop(ev) { if (ev.pointerId === id) end(ev, true); }
      function key(ev) { if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); end(ev, true); } }
      window.addEventListener('pointermove', move); window.addEventListener('pointerup', up); window.addEventListener('pointercancel', stop); document.addEventListener('keydown', key, true);
    });

    paint();
  }

  /** scan: mount every Card decks section on the page, now and whenever one is added. */
  function scan(rootNode) {
    $$('[data-dkd-screen]', rootNode || document).forEach(mountScreen);
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', function () { scan(); });
  else scan();
  document.addEventListener('htmx:load', function (e) { scan(e.detail && e.detail.elt && e.detail.elt.querySelectorAll ? e.detail.elt : document); });
  if (window.MutationObserver) {
    var pending = false;
    new MutationObserver(function () {
      if (pending) return;
      pending = true;
      (window.requestAnimationFrame || setTimeout)(function () { pending = false; scan(); });
    }).observe(document.documentElement, { childList: true, subtree: true });
  }

  window.DeckDraw = {
    open: open, arrive: arrive, scan: scan,
    close: function () { return current && current.panel ? current.close() : Promise.resolve(); },
    isOpen: function () { return !!(current && current.panel); },
    cap: cap, resize: resize
  };
})();
