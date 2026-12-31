/**
 * arrivals.js -- what someone else did for the reader (Chronicle.arrive)
 *
 * The notice slides out at the top, in the empty part of the bar beside the
 * tools, or just under the bar on a narrow window and a phone, so Search is
 * never covered. notifications.js holds the look and the notices for what the
 * reader did. Loaded with the notification bell, its first user.
 */
(function () {
  'use strict';

  var Chronicle = (window.Chronicle = window.Chronicle || {});
  var P = Chronicle.noticeParts;
  if (!P || Chronicle.arrive) return;

  var CSS = [
    // The top place: a slot that clips, so the notice comes out from behind
    // the tools, or from under the bar.
    '#chronicle-arrivals{position:fixed;overflow:hidden;pointer-events:none;display:flex;justify-content:flex-end;align-items:center;box-sizing:border-box}',
    '#chronicle-arrivals .chronicle-toast{white-space:nowrap;padding:6px 10px;cursor:pointer;transform:translateX(calc(100% + 20px))}',
    '#chronicle-arrivals .nt-words{overflow:hidden;text-overflow:ellipsis}',
    '#chronicle-arrivals .chronicle-toast:hover{box-shadow:var(--elev-dragged,0 16px 36px -8px rgb(0 0 0/.22))}',
    '#chronicle-arrivals.nt-under{align-items:flex-start}',
    '#chronicle-arrivals.nt-under .chronicle-toast{white-space:normal;padding:9px 12px;transform:translateY(calc(-100% - 20px))}',
    '#chronicle-arrivals.nt-phone .chronicle-toast{width:100%}',
    '#chronicle-arrivals .chronicle-toast.nt-in{transform:none;transition:transform var(--dur-slide,360ms) var(--ease-slide,ease-out)}',
    '#chronicle-arrivals .chronicle-toast.nt-out{transition:transform var(--dur-standard,200ms) var(--ease-in,ease-in)}',
    // Calm fades in place; Off is in notifications.js.
    'html[data-motion] #chronicle-arrivals .chronicle-toast{transform:none;opacity:0;transition:opacity var(--dur-standard,200ms) linear}',
    'html[data-motion] #chronicle-arrivals .chronicle-toast.nt-in{opacity:1}',
    '@media (prefers-reduced-motion:reduce){#chronicle-arrivals .chronicle-toast{transform:none;opacity:0;transition:opacity 120ms linear}#chronicle-arrivals .chronicle-toast.nt-in{opacity:1}}'
  ].join('');

  function ensureStyles() {
    if (document.getElementById('chronicle-arrival-styles')) return;
    var style = document.createElement('style');
    style.id = 'chronicle-arrival-styles';
    style.textContent = CSS;
    document.head.appendChild(style);
  }

  // A screen reader only hears a live region that was there before its words,
  // so it is made at once and stays.
  var top = document.createElement('div');
  top.id = 'chronicle-arrivals';
  top.setAttribute('role', 'status');
  top.setAttribute('aria-live', 'polite');
  function region() { if (!document.body.contains(top)) document.body.appendChild(top); }
  region();

  var arrivals = [];
  var current = null;
  var retry = null;

  function bar() { return document.getElementById('app-topbar'); }

  /**
   * The empty part of the top bar, between the campaign's name and the tools,
   * as {left, right} in window pixels, or null when the page has no bar. The
   * Table's roll notice uses it too, so Search is never covered.
   */
  Chronicle.barGap = function () {
    var b = bar(), r = P.rectOf(b);
    if (!r) return null;
    var search = P.rectOf(document.getElementById('topbar-search-trigger'));
    var left = r.left, right = search ? search.left : r.right;
    Array.prototype.forEach.call(b.querySelectorAll('.tb-left, #topbar-content > *'), function (el) {
      var k = P.rectOf(el);
      if (k && k.right <= right + 1) left = Math.max(left, k.right);
    });
    return { left: left, right: right };
  };

  // Everything that must not be covered, or that a notice would interrupt: an
  // open menu, a question, a story playing. A screen being shown to the whole
  // table (fullscreen) gets no one's private notice either.
  var BUSY = 'dialog[open], [data-notif-panel]:not([hidden]), #app-topbar [aria-expanded="true"], [role="alertdialog"], [aria-modal="true"], .tt-island, .cs-cut:not(.cs-cut-boxed)';

  function interrupts(slot) {
    if (document.hidden || document.fullscreenElement || P.keyboardUp()) return true;
    var open = document.querySelectorAll(BUSY);
    for (var i = 0; i < open.length; i++) if (P.rectOf(open[i])) return true;
    var c = P.caretRect();
    return !!c && P.crosses(slot, c);
  }

  /**
   * Shows something another person did for this reader. It waits its turn, and
   * waits while the reader is in a menu, a question or a story.
   *
   * @param {Object} o
   * @param {string} o.text - The words. Always shown as text.
   * @param {string} [o.icon] - A Font Awesome name; a bell by default.
   * @param {string} [o.href] - Where a tap goes.
   * @param {string} [o.action] - A word for that place ("See it").
   * @param {function} [o.onOpen] - Called when it is tapped, before href.
   * @param {boolean} [o.dm] - Marks something only a Director is told.
   */
  Chronicle.arrive = function (o) {
    if (!o || !o.text) return;
    arrivals.push(o);
    nextArrival();
  };

  function nextArrival() {
    clearTimeout(retry);
    if (current || !arrivals.length) return;
    var gap = Chronicle.barGap(), under = P.barBottom();
    var phone = window.innerWidth < 640;
    if (interrupts({ left: phone ? 0 : window.innerWidth - 420, right: window.innerWidth, top: under, bottom: under + 60 })) {
      retry = setTimeout(nextArrival, 500);
      return;
    }
    // Many at once would take a minute to pass, so they become one.
    if (arrivals.length > 3) {
      var n = arrivals.length;
      arrivals = [{ text: n + ' new in your notifications', action: 'See them', bell: true }];
    }
    showArrival(arrivals.shift(), gap, under, phone);
  }

  function showArrival(o, gap, under, phone) {
    P.ensureStyles();
    ensureStyles();
    region();
    var el = document.createElement(o.href ? 'a' : 'button');
    if (o.href) el.href = o.href; else el.type = 'button';
    el.className = 'chronicle-toast' + (o.dm ? ' nt-dm' : '');
    if (o.dm) el.setAttribute('data-dm-only', '');
    el.setAttribute('aria-keyshortcuts', 'F8');
    el.appendChild(P.iconEl('info', o.icon || 'fa-bell'));
    var words = document.createElement('span');
    words.className = 'nt-words';
    words.textContent = o.text;
    el.appendChild(words);
    if (o.action) {
      var act = document.createElement('span');
      act.className = 'nt-act';
      act.style.margin = '0';
      act.textContent = o.action;
      el.appendChild(act);
    }
    top.appendChild(el);

    // In the bar when the words fit there, or nearly; else just under it.
    var room = gap ? gap.right - gap.left - 24 : 0;
    var inBar = !phone && gap && room >= Math.min(el.scrollWidth + 4, 420);
    top.className = inBar ? '' : 'nt-under' + (phone ? ' nt-phone' : '');
    top.style.cssText = inBar
      ? 'z-index:calc(var(--z-chrome,20) + 1);padding:0 8px 0 12px;top:' + Math.round(P.barBottom() - P.rectOf(bar()).height) + 'px;height:' + Math.round(P.rectOf(bar()).height) + 'px;left:' + Math.round(gap.left) + 'px;width:' + Math.round(gap.right - gap.left) + 'px'
      : 'z-index:calc(var(--z-chrome,20) + 1);top:' + Math.round(under) + 'px;right:0;padding:6px 12px 20px;width:' + (phone ? '100%' : 'min(440px, 100%)');

    var me = { el: el, timer: 0, leave: function () { leave(me); } };
    current = P.current = me;
    el.addEventListener('click', function () {
      if (o.onOpen) o.onOpen();
      if (o.bell) { var b = document.querySelector('[data-notif-toggle]'); if (b) setTimeout(function () { b.click(); }, 0); }
      leave(me);
    });
    requestAnimationFrame(function () { requestAnimationFrame(function () { el.classList.add('nt-in'); }); });
    me.timer = setTimeout(function fire() {
      if (P.held(el)) { me.timer = setTimeout(fire, 1000); return; }
      leave(me);
    }, o.duration || 7000);
  }

  function leave(me) {
    if (me.left) return;
    me.left = true;
    P.current = null;
    clearTimeout(me.timer);
    me.el.classList.remove('nt-in');
    me.el.classList.add('nt-out');
    setTimeout(function () {
      if (me.el.parentNode) me.el.parentNode.removeChild(me.el);
      if (current === me) current = null;
      document.dispatchEvent(new CustomEvent('chronicle:bar-free'));
      nextArrival();
    }, 240);
  }

  // Whether a notice stands in the bar now, so the Table's waits its turn.
  Chronicle.arriving = function () { return !!current; };
})();
