/**
 * page_live.js — an open page fetches itself again when someone else changes it.
 * Mounted by an empty `page-live` widget on the page (data-campaign-id,
 * data-entity-id), so it loads only where it is used and ends with the page.
 *
 * The server sends a content-free `page.changed` message for a page everyone
 * may read. This reloads the page's own markup through the same boosted swap
 * the sidebar uses, so what a reader sees is still filtered per reader on the
 * server; when the page's arrangement came back the same, only the parts that
 * changed are replaced (see "Updating in place"). A refresh never replaces
 * something a person is working on: it waits while a page editor is open, a
 * form has unsaved changes, focus is in a field or a dialog is open, drops one
 * that lands after such work began, and tries again until the moment is quiet.
 *
 * Widgets on the fresh markup often draw themselves only after their own
 * data arrives, so for a moment the page is shorter than it was. The old
 * height is held by an empty block under the content while they draw, and the
 * reader's scroll position is put back each frame until they scroll
 * themselves, the page has grown back, or HOLD_MS has passed.
 */
(function () {
  'use strict';

  // True when a refresh would not take work away from the reader.
  function isQuiet(s) {
    return !(s.dirty || s.editing || s.fieldFocused || s.dialogOpen);
  }

  // The held height that keeps the page as tall as it was: what the content
  // now lacks of the old height, never negative.
  function holdFor(oldHeight, natural) {
    return Math.max(0, Math.round(oldHeight - natural));
  }

  var api = { isQuiet: isQuiet, holdFor: holdFor };
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  if (typeof document === 'undefined') return;

  var DEBOUNCE = 1200;  // a quick burst of saves is one refresh
  var RETRY = 4000;
  var HOLD_MS = 4000;
  var SETTLED_FRAMES = 20;

  function main() { return document.getElementById('main-content'); }

  // A refresh's request carries the page it refreshes, so its events can be
  // told from those of a link the reader clicked meanwhile.
  function liveFrom(e) {
    var c = e.detail && e.detail.requestConfig;
    return (c && c.headers && c.headers['X-Page-Live']) || '';
  }
  function ours(e, m) { return !!liveFrom(e) && e.detail.target === m; }

  // Closed dialogs stay in the page marked hidden, so only a shown one counts.
  function openDialog() {
    var all = document.querySelectorAll('dialog[open], [role="dialog"][aria-modal="true"]');
    for (var i = 0; i < all.length; i++) {
      if (all[i].getClientRects().length > 0) return true;
    }
    return false;
  }

  // Where the content of m ends, measured at `mark`, an empty block after it,
  // or at a scratch one: scrollHeight can't say, since it never reads less
  // than the scroller's own height and it counts any hold in place.
  function contentEnd(m, mark) {
    var scratch = !mark;
    if (scratch) {
      mark = document.createElement('div');
      mark.style.cssText = 'display:block;height:0;margin:0;padding:0;border:0';
      m.appendChild(mark);
    }
    var y = mark.getBoundingClientRect().top - m.getBoundingClientRect().top - m.clientTop +
      m.scrollTop + (parseFloat(getComputedStyle(m).paddingBottom) || 0);
    if (scratch) m.removeChild(mark);
    return y;
  }

  // The hold of the refresh in progress, so a refresh that comes while the
  // last one still holds the page takes it over rather than measuring it.
  var active = null;

  // Keeps the content of m as tall as it was and its scroll at `top` while
  // the swapped-in widgets draw: follow() starts after the swap, end() lets
  // go. The height is held by an empty block after the new content.
  function holdPlace(m, top) {
    var prev = active && active.m === m ? active : null;
    var height = prev ? Math.max(prev.height, contentEnd(m, prev.spacer())) : contentEnd(m, null);
    // The last hold's block stays until this refresh's markup replaces it;
    // dropping it now would let the page shrink, and the reader be pulled
    // up, for as long as the request is on its way.
    var spacer = active ? active.end(!!prev) : null;
    var moved = false, done = false, still = 0, landed = false;
    var start = 0;
    // The browser's own scroll anchoring would move the page when a widget
    // grows above the reader; the position is kept here instead.
    var anchor = m.style.overflowAnchor;
    m.style.overflowAnchor = 'none';
    // A reader within a screen of the bottom also gets that much room under
    // the held height, so a widget folding away between two frames cannot
    // pull them up; the room goes with the hold. A reader at the top cannot
    // be pulled up, so a page that fits its window never grows a scrollbar.
    var room = top > 0 ? Math.max(0, top + 2 * m.clientHeight - height) : 0;
    // Returns what the content still lacks of the old height.
    function size() {
      if (!spacer) return 0;
      if (spacer.parentNode !== m) m.appendChild(spacer);
      var natural = contentEnd(m, spacer);
      spacer.style.height = holdFor(height + room, natural) + 'px';
      return holdFor(height, natural);
    }
    function touched() { moved = true; }
    var evs = ['wheel', 'touchstart', 'keydown', 'pointerdown'];
    evs.forEach(function (t) { m.addEventListener(t, touched, { passive: true }); });
    // In before the new markup is painted, so the reader never sees the page
    // shrink under them.
    // Called with no event when the refresh updated the page in place.
    function swapped(e) {
      if (done || (e && !ours(e, m))) return;
      if (!spacer || spacer.parentNode !== m) {
        spacer = document.createElement('div');
        spacer.setAttribute('aria-hidden', 'true');
        spacer.setAttribute('data-page-live-hold', '');
        spacer.style.cssText = 'display:block;height:0;margin:0;padding:0;border:0;pointer-events:none';
      }
      m.appendChild(spacer);
      // Until the swap settles the new markup can still shrink by any amount
      // (htmx puts its settled attributes back), so a reader who could be
      // pulled up gets the whole old height then.
      if (top > 0) spacer.style.height = (height + room) + 'px';
      else size();
      if (!moved) m.scrollTop = top;
    }
    // htmx scrolls the target to the top when the swap settles; put it back
    // before anything is painted.
    function settled(e) {
      if (done || (e && !ours(e, m))) return;
      landed = true;
      size();
      if (!moved) m.scrollTop = top;
    }
    document.addEventListener('htmx:afterSwap', swapped);
    document.addEventListener('htmx:afterSettle', settled);
    // Lets go; with `keep` the block stays where it is and is returned.
    function end(keep) {
      if (done) return null;
      done = true;
      if (active === self) active = null;
      document.removeEventListener('htmx:afterSwap', swapped);
      document.removeEventListener('htmx:afterSettle', settled);
      evs.forEach(function (t) { m.removeEventListener(t, touched); });
      var kept = keep ? spacer : null;
      if (!kept && spacer && spacer.parentNode) spacer.parentNode.removeChild(spacer);
      spacer = null;
      m.style.overflowAnchor = anchor;
      return kept;
    }
    function frame() {
      if (done) return;
      var h = landed ? size() : height;
      var off = m.scrollTop !== top;
      if (!moved && off) m.scrollTop = top;
      // Watched for a moment after the page has grown back too, since the
      // settle comes a frame or two after the swap.
      still = landed && !h && !off ? still + 1 : 0;
      if (moved || still >= SETTLED_FRAMES || Date.now() - start > HOLD_MS) { end(); return; }
      requestAnimationFrame(frame);
    }
    var self = {
      m: m,
      height: height,
      spacer: function () { return spacer; },
      land: function () { swapped(); settled(); },
      follow: function () { start = Date.now(); requestAnimationFrame(frame); },
      end: end
    };
    active = self;
    return self;
  }

  // A refresh redraws the page the reader is already on, so it is not an
  // arrival: from its request to its settle the scroller is marked (input.css
  // turns the fade-in off under the mark), and the frame that waits unseen
  // for its widgets is shown as soon as the swap lands. Kept per request,
  // since htmx can queue one request behind another and resolve its promise
  // before it has even been sent.
  var inFlight = [];
  function track(e, step) {
    var from = liveFrom(e), m = e.detail.target, xhr = e.detail.xhr;
    if (!from || !m || !xhr) return;
    var i = inFlight.indexOf(xhr);
    if (step === 'send') {
      if (i < 0) inFlight.push(xhr);
      m.setAttribute('data-page-live-swap', '');
    } else if (i < 0) {
      return;
    } else if (step === 'swap') {
      // A refresh that lands after the reader went to another page must not
      // put the old page back over the new one.
      if (from !== location.pathname + location.search) e.detail.shouldSwap = false;
    } else if (step === 'swapped') {
      xhr._liveSwapped = true;
      Array.prototype.forEach.call(m.querySelectorAll('[data-whole]'), function (f) { f.setAttribute('data-whole-ready', ''); });
    } else if (step === 'settled' || !xhr._liveSwapped) {
      inFlight.splice(i, 1);
      if (!inFlight.length) m.removeAttribute('data-page-live-swap');
    }
  }
  var STEPS = { 'htmx:beforeSend': 'send', 'htmx:beforeSwap': 'swap', 'htmx:afterSwap': 'swapped', 'htmx:afterRequest': 'ended', 'htmx:afterSettle': 'settled' };
  Object.keys(STEPS).forEach(function (n) { document.addEventListener(n, function (e) { track(e, STEPS[n]); }); });

  // ---- Updating in place ----
  // A refresh compares the page as the server sent it last (Chronicle.served,
  // kept by boot.js and here) with the fresh copy, part by part. The parts are
  // the children of #main-content, going down through the page frame, its
  // rows and its columns. When that arrangement is the same, only the parts
  // whose markup changed are replaced, and a widget that can take a fresh
  // copy of its mount (update) keeps its drawing; anything else is the whole
  // swap. Comparing server copy with server copy means nothing a widget drew
  // is ever mistaken for a change.
  var CONTAINERS = '[data-page-frame], [data-page-row], [data-page-col]';
  function mainOf(html) {
    var doc = new DOMParser().parseFromString(html, 'text/html');
    return { root: doc.getElementById('main-content') || doc.body, title: doc.querySelector('title') };
  }
  // The arrangement of root as a string, with its parts pushed in order.
  function arrangement(root, parts) {
    var out = [];
    Array.prototype.forEach.call(root.children, function (c) {
      if (c.hasAttribute('data-page-live-hold') || c.tagName === 'SCRIPT') return;
      if (c.matches(CONTAINERS)) { out.push('[' + arrangement(c, parts) + ']'); return; }
      parts.push(c);
      out.push(c.tagName + '|' + (c.getAttribute('data-block') || '') + '|' + (c.getAttribute('data-widget') || '') + '|' + c.id);
    });
    return out.join(',');
  }
  function widgetsIn(el) {
    var all = Array.prototype.slice.call(el.querySelectorAll('[data-widget]'));
    if (el.hasAttribute('data-widget')) all.unshift(el);
    return all.filter(function (w) { return w.getAttribute('data-widget') !== 'page-live'; });
  }
  // Returns the element now in the page.
  function replacePart(live, fresh) {
    var n = document.importNode(fresh, true);
    Array.prototype.forEach.call(n.querySelectorAll('script'), function (s) { s.remove(); });
    widgetsIn(live).forEach(function (w) { Chronicle.destroyWidget(w); });
    // Nothing is arriving, so a frame inside waits for no widget to draw.
    if (n.matches('[data-whole]')) n.setAttribute('data-whole-ready', '');
    Array.prototype.forEach.call(n.querySelectorAll('[data-whole]'), function (f) { f.setAttribute('data-whole-ready', ''); });
    live.replaceWith(n);
    if (window.htmx.process) window.htmx.process(n);
    if (n.hasAttribute('data-widget')) Chronicle.mountWidget(n);
    Chronicle.mountWidgets(n);
    return n;
  }
  // A mounted widget that can take a fresh copy of its mount keeps its
  // drawing; false when it can't.
  function updateWidget(el, fresh) {
    var impl = Chronicle.isMounted(el) && Chronicle.widgets[el.getAttribute('data-widget')];
    if (!impl || typeof impl.update !== 'function') return false;
    impl.update(el, fresh);
    return true;
  }
  function sameWidget(a, b) { return a.getAttribute('data-widget') === b.getAttribute('data-widget'); }
  function pathTo(el, root) {
    var p = [];
    for (; el !== root; el = el.parentElement) p.unshift(Array.prototype.indexOf.call(el.parentElement.children, el));
    return p;
  }
  function at(root, p) {
    for (var i = 0; root && i < p.length; i++) root = root.children[p[i]];
    return root;
  }
  // Brings one part up to date. A part whose markup changed is replaced,
  // unless it is one widget that can take its fresh mount (update). A part
  // whose markup is the same keeps it, but widgets fetch their own data, so
  // one whose mount reads the same may still have changed: each widget in it
  // updates itself or is mounted afresh, one by one. Returns the part's
  // element now in the page.
  function updatePart(live, before, fresh) {
    var ws = widgetsIn(fresh);
    if (before.outerHTML !== fresh.outerHTML) {
      if (fresh.hasAttribute('data-widget') && ws.length === 1 && sameWidget(live, fresh) && updateWidget(live, fresh)) return live;
      return replacePart(live, fresh);
    }
    var pairs = ws.map(function (w) { return [at(live, pathTo(w, fresh)), w]; });
    if (pairs.some(function (p) { return !p[0] || !p[0].hasAttribute('data-widget') || !sameWidget(p[0], p[1]); })) return replacePart(live, fresh);
    pairs.forEach(function (p) {
      // A widget inside one mounted afresh went with it.
      if (!p[0].isConnected || updateWidget(p[0], p[1])) return;
      var n = replacePart(p[0], p[1]);
      if (p[0] === live) live = n;
    });
    return live;
  }
  // The live element of each part of the served copy: boot.js kept the
  // page's elements as served, in document order, and the parsed copy holds
  // the same elements in the same order. After an update in place the parts
  // are known from it. A part no longer in the page (a mount that removed
  // itself, having nothing for this reader) is null.
  var known = null;
  function liveParts(m, root, before) {
    var els = known && known.html === Chronicle.served ? null : Chronicle.servedEls || [];
    var all = els && Array.prototype.slice.call(root.querySelectorAll('*'));
    if (els && all.length !== els.length) return null;
    return before.map(function (p, i) {
      var e = els ? els[all.indexOf(p)] : known.parts[i];
      return e && e.isConnected && m.contains(e) ? e : null;
    });
  }
  // Returns false, having changed nothing, when the page needs the whole swap.
  function updateInPlace(m, html) {
    if (typeof Chronicle.served !== 'string' || !Chronicle.widgets || !Chronicle.isMounted || !Chronicle.mountWidgets || !Chronicle.destroyWidget) return false;
    var was = mainOf(Chronicle.served), now = mainOf(html);
    var before = [], after = [], i;
    if (arrangement(was.root, before) !== arrangement(now.root, after)) return false;
    var live = liveParts(m, was.root, before);
    if (!live || (after.length && !live.some(Boolean))) return false;
    // A part that removed itself stays gone while its markup is the same;
    // changed, there is no place left to put it back, so the page takes the
    // whole swap.
    for (i = 0; i < after.length; i++) if (!live[i] && before[i].outerHTML !== after[i].outerHTML) return false;
    // Widgets that moved their own nodes elsewhere on the page (the page
    // tabs docked in a sheet) put them back on refreshing and take them again
    // on refreshed, so each part is compared as it was served.
    m.dispatchEvent(new CustomEvent('chronicle:page-refreshing', { bubbles: true }));
    try {
      for (i = 0; i < after.length; i++) if (live[i]) live[i] = updatePart(live[i], before[i], after[i]);
    } finally {
      m.dispatchEvent(new CustomEvent('chronicle:page-refreshed', { bubbles: true }));
    }
    if (now.title && now.title.textContent) document.title = now.title.textContent;
    Chronicle.served = html;
    known = { html: html, parts: live };
    if (active && active.m === m) active.land();
    return true;
  }
  // The watcher's way to try again later, for a refresh dropped on landing.
  var again = null;
  document.addEventListener('htmx:beforeOnLoad', function (e) {
    var d = e.detail, m = main(), from = liveFrom(e);
    if (!from || !m || d.target !== m || !d.xhr || d.xhr.status !== 200) return;
    if (from !== location.pathname + location.search) return;
    // The reader started work while the page was on its way: nothing they
    // are typing in is replaced, and the refresh comes again once it's quiet.
    if (!isQuiet(state())) {
      e.preventDefault();
      if (active && active.m === m) active.end();
      if (again) again();
      return;
    }
    var done = false;
    try { done = updateInPlace(m, d.xhr.responseText); } catch (err) { done = false; }
    // htmx then neither swaps nor tears the page down; the request still ends.
    if (done) e.preventDefault();
  });

  // One refresh at a time across every watcher on the page.
  var refreshing = false;

  function state() {
    var m = main();
    var a = document.activeElement;
    var field = !!(a && m && m.contains(a) &&
      (/^(INPUT|TEXTAREA|SELECT)$/.test(a.tagName) || a.isContentEditable));
    return {
      dirty: !!(window.Chronicle && Chronicle.isDirty && Chronicle.isDirty({ refresh: true })),
      editing: !!document.querySelector('.chronicle-editor--editing'),
      fieldFocused: field,
      dialogOpen: openDialog()
    };
  }

  Chronicle.register('page-live', {
    init: function (el, config) {
      var campaignId = config.campaignId || '';
      var entityId = config.entityId || '';
      var url = location.pathname + location.search;
      var ws = null, wsTimer = null, wsDelay = 2000, pending = null;
      var destroyed = false;
      if (!campaignId || !entityId || typeof window.WebSocket !== 'function') return;

      function schedule(delay) {
        if (pending) clearTimeout(pending);
        pending = setTimeout(attempt, delay);
      }

      function attempt() {
        pending = null;
        if (destroyed || location.pathname + location.search !== url) return;
        if (refreshing) { schedule(DEBOUNCE); return; }
        if (document.visibilityState === 'hidden' || !isQuiet(state())) { schedule(RETRY); return; }
        var m = main();
        if (!m || !window.htmx || typeof window.htmx.ajax !== 'function') return;
        refreshing = true;
        var top = m.scrollTop;
        var place = holdPlace(m, top);
        // A whole swap replaces this widget, which ends this connection and
        // starts a new one on the fresh markup; an update in place keeps it.
        window.htmx.ajax('GET', url, {
          target: m,
          select: '#main-content > *',
          swap: 'innerHTML',
          headers: { 'HX-Boosted': 'true', 'X-Page-Live': url }
        }).then(function () {
          if (main() === m && location.pathname + location.search === url) place.follow();
          else place.end();
        }, function () { place.end(); }).then(function () { refreshing = false; });
      }

      again = function () { schedule(RETRY); };

      var dropped = false, ever = false;
      function connect() {
        if (destroyed) return;
        try {
          var proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
          var sock = new WebSocket(proto + '//' + location.host + '/ws?campaign=' + encodeURIComponent(campaignId));
          ws = sock;
          sock.addEventListener('open', function () {
            ever = true;
            wsDelay = 2000;
            // A save while the connection was down sent its nudge to nobody
            // (the server drops a reader's sockets when their access is lowered),
            // so a reconnect looks once.
            if (dropped) { dropped = false; schedule(DEBOUNCE); }
          });
          sock.addEventListener('message', function (ev) {
            var msg;
            try { msg = JSON.parse(ev.data); } catch (e) { return; }
            if (msg && msg.type === 'page.changed' && msg.campaignId === campaignId && msg.resourceId === entityId) schedule(DEBOUNCE);
          });
          sock.addEventListener('error', function (e) { if (e.preventDefault) e.preventDefault(); });
          sock.addEventListener('close', function () {
            if (ws !== sock) return;
            ws = null;
            // The first socket never opening means not signed in: nothing to
            // follow. Once one has opened, a retry that fails (the server
            // restarting, the network gone) keeps retrying with the backoff.
            if (destroyed || !ever) return;
            dropped = true;
            wsTimer = setTimeout(connect, wsDelay);
            wsDelay = Math.min(wsDelay * 2, 60000);
          });
        } catch (e) { ws = null; }
      }

      connect();

      // boot.js calls the widget's destroy when a refresh swaps this mount
      // out; a connection left open would refresh the page once more for
      // every refresh before it.
      el._pageLive = function () {
        destroyed = true;
        again = null;
        if (pending) clearTimeout(pending);
        if (wsTimer) clearTimeout(wsTimer);
        if (ws) { var s = ws; ws = null; try { s.close(); } catch (e) { /* already closed */ } }
      };
    },
    destroy: function (el) {
      if (el._pageLive) el._pageLive();
      el._pageLive = null;
    }
  });
})();
