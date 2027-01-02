/**
 * notifications.js -- the notices Chronicle shows over a page
 *
 * Where one shows follows who did the thing it tells of:
 *
 *   Chronicle.notify(...)  what the reader did ("Page saved"). Small, at the
 *                          bottom, clear of the Table bar, the Jot notes
 *                          button and the line being written.
 *   Chronicle.arrive(...)  what someone else did for the reader (arrivals.js,
 *                          loaded with the bell). It slides
 *                          out at the top, in the empty part of the bar by the
 *                          bell, or just under the bar where there's no room.
 *
 * Both look the same. Passing notices show one at a time and the next waits
 * its turn. A notice to act on (an error, an Undo, a button) shows at once
 * and never waits behind another; an error stays until it is closed. F8 moves
 * the keyboard to the newest one that has a button.
 *
 * Usage:
 *   Chronicle.notify('Entity saved successfully', 'success');
 *   Chronicle.notify('Failed to save', 'error');
 *   Chronicle.notify('Unsaved changes', 'warning', { duration: 10000 });
 *   Chronicle.arrive({ text: 'The GM gave you a rope', href: '/…', action: 'See it' });
 *
 * Also shows a notice for a server's chronicle:notify trigger, for a
 * data-notice element in a rendered page, and for an HTMX request that failed
 * without one.
 */
(function () {
  'use strict';

  // Ensure global namespace exists.
  window.Chronicle = window.Chronicle || {};

  // Container element for the reader's own notices, at the bottom.
  var container = null;
  var toasts = [];
  var waiting = [];
  var nextId = 0;

  // How long a passing notice stays, and the least it stays once another waits.
  var STAY = 3000;
  var LEAST = 1200;

  /**
   * Whether the visitor asked the OS/browser for reduced motion. Checked live
   * (not cached) since it can change mid-session and toasts are short-lived.
   */
  function prefersReducedMotion() {
    return typeof window !== 'undefined' && typeof window.matchMedia === 'function' &&
      window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  }

  /**
   * Find an on-screen toast with the same message and type, so a repeat can
   * reuse it (count badge + restarted timer) instead of stacking a copy.
   */
  function findActiveToast(message, type) {
    for (var i = 0; i < toasts.length; i++) {
      var t = toasts[i];
      // A toast mid fade-out is on its way off screen; a repeat gets a new one.
      if (t.message === message && t.type === type && t.el.parentNode && !t.el.dataset.dismissing) return t;
    }
    return null;
  }

  // Each type's icon and its colour token.
  var typeConfig = {
    success: { icon: 'fa-circle-check', color: 'rgb(var(--color-ok-rgb, 22 163 74))' },
    error: { icon: 'fa-circle-exclamation', color: 'var(--color-danger, #ef4444)' },
    info: { icon: 'fa-circle-info', color: 'var(--color-text-muted, #6b7280)' },
    warning: { icon: 'fa-triangle-exclamation', color: 'rgb(var(--color-warn-rgb, 217 119 6))' }
  };

  // The one look, for both places. It lives here and not in the stylesheet so
  // a page that has this script always has it.
  var CSS = [
    '.chronicle-toast{--nt-r:10px;pointer-events:auto;box-sizing:border-box;display:flex;align-items:center;gap:9px;max-width:100%;padding:8px 12px;',
    'background:var(--color-bg-secondary,#fff);color:var(--color-text-primary,#1f2937);border:1px solid var(--color-border,#e5e7eb);border-radius:var(--nt-r);',
    'box-shadow:var(--elev-hover,0 6px 16px -4px rgb(0 0 0/.12));font-size:13px;line-height:1.4;text-align:left;text-decoration:none}',
    '[data-cz-kit="sharp"] .chronicle-toast{--nt-r:2px;border-color:var(--color-text-primary);border-bottom:3px double var(--color-text-primary);box-shadow:var(--elev-resting)}',
    '[data-cz-kit="ornate"] .chronicle-toast{border:3px double var(--color-border)}',
    '.chronicle-toast>i{font-size:14px;flex-shrink:0}',
    '.nt-words{flex:1;min-width:0;overflow-wrap:anywhere}',
    '.nt-act{margin-left:6px;padding:0;border:0;background:none;font:inherit;font-weight:600;color:var(--color-accent-link,var(--color-accent,#4f46e5));cursor:pointer;text-decoration:none}',
    '.nt-act:hover{text-decoration:underline}',
    '.nt-x{position:relative;border:0;background:none;color:var(--color-text-muted,#9ca3af);cursor:pointer;padding:0;font-size:14px;line-height:1;flex-shrink:0}',
    '.nt-x:hover{color:var(--color-text-primary,#1f2937)}',
    '#chronicle-toasts .chronicle-toast{opacity:0;transform:translateY(6px);transition:transform var(--dur-standard,200ms) var(--ease-out,ease-out),opacity var(--dur-standard,200ms) var(--ease-out,ease-out)}',
    '#chronicle-toasts .chronicle-toast.nt-in{opacity:1;transform:none}',
    '.chronicle-toast-badge{display:inline-flex;align-items:center;justify-content:center;min-width:16px;height:16px;padding:0 5px;margin-left:6px;border-radius:999px;',
    'background:var(--color-accent-light,#a5b4fc);color:var(--color-accent-link,var(--color-accent,#4f46e5));font-size:11px;font-weight:700;vertical-align:1px;transform:scale(1);transition:transform .15s ease}',
    '.chronicle-toast-badge-bump{transform:scale(1.35)}',
    '.chronicle-toast.nt-dm{box-shadow:var(--elev-hover),inset 3px 0 0 rgb(var(--color-warn-rgb,217 119 6))}',
    // Calm fades in place and Off appears at once; nothing travels.
    'html[data-motion] #chronicle-toasts .chronicle-toast{transform:none}',
    'html[data-motion="off"] .chronicle-toast{transition:none!important}',
    '@media (prefers-reduced-motion:reduce){#chronicle-toasts .chronicle-toast{transform:none}}'
  ].join('');

  function ensureStyles() {
    if (document.getElementById('chronicle-toast-styles')) return;
    var style = document.createElement('style');
    style.id = 'chronicle-toast-styles';
    style.textContent = CSS;
    document.head.appendChild(style);
  }

  /** The topmost open modal, outside which everything is inert, or the body. */
  function layer() {
    return (Chronicle.layerHost && Chronicle.layerHost()) || document.body;
  }

  function rectOf(el) {
    if (!el || !el.getBoundingClientRect) return null;
    var r = el.getBoundingClientRect();
    return r.width && r.height ? r : null;
  }

  // The line being written, or null when nothing is.
  function caretRect() {
    var a = document.activeElement;
    if (!a || !(a.isContentEditable || a.tagName === 'TEXTAREA' || a.tagName === 'INPUT')) return null;
    if (a.isContentEditable && window.getSelection) {
      var sel = window.getSelection();
      var r = sel && sel.rangeCount ? sel.getRangeAt(0).getBoundingClientRect() : null;
      if (r && r.height) return { left: r.left - 200, right: r.right + 200, top: r.top - 6, bottom: r.bottom + 6 };
      var n = sel && sel.anchorNode;
      if (n && n.nodeType === 3) n = n.parentNode;
      return n && n !== a ? rectOf(n) : null;
    }
    return a.tagName === 'INPUT' ? rectOf(a) : null;
  }

  // Whether a phone's keyboard covers the bottom of the window.
  function keyboardUp() {
    var v = window.visualViewport;
    return !!v && window.innerHeight - v.height * (v.scale || 1) > 150;
  }

  function crosses(a, b) {
    return a.left < b.right && a.right > b.left && a.top < b.bottom && a.bottom > b.top;
  }

  /**
   * Ensure the toast container exists in the DOM.
   */
  function ensureContainer() {
    if (container && document.body.contains(container)) return;
    ensureStyles();
    container = document.createElement('div');
    container.id = 'chronicle-toasts';
    // A live region, so a screen reader reads each message as it arrives.
    container.setAttribute('role', 'status');
    container.setAttribute('aria-live', 'polite');
    container.style.cssText = [
      'position: fixed',
      'bottom: 16px',
      'left: 50%',
      'transform: translateX(-50%)',
      'align-items: center',
      'z-index: var(--z-toast, 10000)',
      'display: flex',
      'flex-direction: column',
      'gap: 8px',
      'pointer-events: none',
      'width: max-content',
      'max-width: min(380px, calc(100vw - 32px))'
    ].join(';');
    document.body.appendChild(container);
  }

  // What the bottom notices stay clear of.
  var CLEAR = '.jot-tab, .bulk-action-bar';

  /**
   * Puts the bottom notices in the middle of the reading area, above the
   * Table bar. On a narrow window they keep to the left, beside the Jot notes
   * button; with a phone's keyboard up they go under the top bar instead.
   * Whatever they would still cover, they rise above.
   */
  function place() {
    if (!container || !container.getBoundingClientRect || !window.innerWidth) return;
    var st = container.style, vw = window.innerWidth;
    var inLayer = container.parentNode !== document.body;
    var kb = keyboardUp();
    var narrow = vw < 640;
    var main = inLayer ? null : rectOf(document.getElementById('main-content'));
    var jot = narrow && !inLayer && !kb ? rectOf(document.querySelector('.jot-tab')) : null;
    if (narrow) {
      st.left = '16px';
      st.transform = 'none';
      st.alignItems = 'flex-start';
      st.maxWidth = Math.min(380, vw - 32 - (jot ? vw - jot.left - 4 : 0)) + 'px';
    } else {
      st.left = main ? Math.round((main.left + Math.min(main.right, vw)) / 2) + 'px' : '50%';
      st.transform = 'translateX(-50%)';
      st.alignItems = 'center';
      st.maxWidth = '380px';
    }
    if (kb) {
      st.bottom = 'auto';
      st.top = Math.round(window.visualViewport.offsetTop + 8 + (inLayer ? 0 : barBottom())) + 'px';
      return;
    }
    st.top = 'auto';
    st.bottom = 'calc(var(--bottom-bar, 0px) + 16px)';
    var hits = Array.prototype.slice.call(document.querySelectorAll(CLEAR)).map(rectOf);
    hits.push(caretRect());
    var lift = 0;
    for (var pass = 0; pass < hits.length; pass++) {
      var me = rectOf(container);
      if (!me) return;
      var hit = hits.filter(function (r) { return r && crosses(me, r); })[0];
      if (!hit || lift > window.innerHeight / 2) return;
      lift += me.bottom - hit.top + 8;
      st.bottom = 'calc(var(--bottom-bar, 0px) + ' + Math.round(16 + lift) + 'px)';
    }
  }

  // A dialog that closes with the toasts inside it would hide them too, so
  // they move back to the page, or to the next open dialog down, as it closes.
  // The close event doesn't bubble, hence the capture listener.
  document.addEventListener('close', function (e) {
    if (!container || !e.target || container.parentNode !== e.target) return;
    var host = layer();
    (host !== e.target ? host : document.body).appendChild(container);
    place();
  }, true);

  /**
   * Show what the reader's own action did.
   *
   * @param {string} message - The notification message.
   * @param {string} [type='info'] - Type: 'success', 'error', 'info', 'warning'.
   * @param {Object} [opts] - Options.
   * @param {number} [opts.duration=3000] - Auto-dismiss duration in ms. 0 = manual.
   *   An error defaults to manual, since it stays until dismissed.
   * @param {boolean} [opts.forReader] - Takes the toast away when the browser is
   *   signed out or signed in as someone else; use it when the toast holds the
   *   reader's own words.
   * @param {function} [opts.undo] - Adds an Undo button that calls it and then
   *   dismisses the toast; use it when the action can be undone.
   * @param {Object} [opts.action] - After the text: a button {label, onClick(button)}
   *   or a link {label, href}.
   * @returns {{dismiss: function(), busy: function(): boolean}} dismiss takes the
   *   notice away; busy says whether the pointer or the keyboard is on it.
   */
  Chronicle.notify = function (message, type, opts) {
    type = type || 'info';
    opts = opts || {};
    var duration = opts.duration !== undefined ? opts.duration : (type === 'error' ? 0 : STAY);
    if (typeof opts.undo === 'function' && !opts.action) {
      var undo = opts.undo;
      opts = Object.assign({}, opts, { action: { label: 'Undo', dismiss: true, onClick: function () { undo(); } } });
    }

    // A repeat of an on-screen toast (same message and type) reuses it --
    // a count badge and a restarted timer -- instead of stacking a copy
    // underneath it. A toast with its own button (Undo) is about one thing
    // and is never merged, or the second Undo would be lost.
    var existing = opts.action ? null : findActiveToast(message, type);
    if (existing) {
      bumpToast(existing, duration);
      return existing.handle;
    }

    var record = { id: ++nextId, message: message, type: type, count: 1, duration: duration, opts: opts, timer: null, el: null };
    record.passing = duration > 0 && !opts.action && type !== 'error';
    record.handle = {
      dismiss: function () {
        waiting = waiting.filter(function (w) { return w !== record; });
        if (record.el) dismissToast(record);
      },
      busy: function () { return held(record.el); }
    };
    var before = record.passing ? showingPassing() : null;
    if (before) {
      if (!waiting.some(function (w) { return w.message === message && w.type === type; })) waiting.push(record);
      // The one on screen leaves early, but not before it can be read.
      before.duration = Math.max(0, LEAST - (Date.now() - before.at));
      armTimer(before);
      return record.handle;
    }
    show(record);
    return record.handle;
  };

  function showingPassing() {
    return toasts.filter(function (t) { return t.passing; })[0] || null;
  }

  // Whether the pointer or the keyboard is on a notice, so it must not leave.
  function held(el) {
    if (!el || !el.contains || !el.matches) return false;
    var a = document.activeElement;
    return (!!a && a !== document.body && el.contains(a)) || 
      (window.matchMedia('(hover: hover)').matches && el.matches(':hover'));
  }

  function show(record) {
    var opts = record.opts;
    ensureContainer();
    // Inside an open modal dialog everything outside it is inert, so the
    // container goes in the topmost one (or back in the body when none is).
    var host = layer();
    if (container.parentNode !== host) host.appendChild(container);

    var toast = document.createElement('div');
    toast.className = 'chronicle-toast';
    toast.dataset.toastId = record.id;
    // An error interrupts; everything else waits for a pause.
    if (record.type === 'error') toast.setAttribute('role', 'alert');
    record.el = toast;
    record.at = Date.now();

    toast.appendChild(iconEl(record.type));

    // Message. Always text: a toast never parses its message as HTML, so no
    // caller's text can carry markup into the page. Links and buttons go in
    // opts.action and are built as nodes.
    var msg = document.createElement('span');
    msg.className = 'nt-words';
    msg.textContent = record.message;
    if (opts.action && (opts.action.href || typeof opts.action.onClick === 'function')) {
      var act = document.createElement(opts.action.href ? 'a' : 'button');
      if (opts.action.href) {
        act.href = opts.action.href;
      } else {
        act.type = 'button';
        act.addEventListener('click', function () {
          opts.action.onClick(act);
          if (opts.action.dismiss) dismissToast(record);
        });
      }
      act.className = 'nt-act';
      act.setAttribute('aria-keyshortcuts', 'F8');
      act.textContent = opts.action.label || 'Undo';
      msg.appendChild(document.createTextNode(' '));
      msg.appendChild(act);
    }
    record.msgEl = msg;
    toast.appendChild(msg);

    // Close button.
    var close = document.createElement('button');
    close.type = 'button';
    close.className = 'nt-x';
    close.innerHTML = '&times;';
    // A 44 by 44 hit area around the small glyph.
    var hit = document.createElement('span');
    hit.setAttribute('aria-hidden', 'true');
    hit.style.cssText = 'position:absolute;top:50%;left:50%;width:44px;height:44px;transform:translate(-50%,-50%);';
    close.appendChild(hit);
    close.setAttribute('aria-label', 'Dismiss');
    close.addEventListener('click', function () { dismissToast(record); });
    toast.appendChild(close);

    container.appendChild(toast);
    toasts.push(record);
    place();
    if (opts.forReader) document.addEventListener('chronicle:reader-changed', function () { dismissToast(record); }, { once: true });

    // Animate in.
    requestAnimationFrame(function () { toast.classList.add('nt-in'); });

    armTimer(record);
  }

  function iconEl(type, icon) {
    var config = typeConfig[type] || typeConfig.info;
    var i = document.createElement('i');
    i.className = 'fa-solid ' + (icon || config.icon);
    i.style.cssText = 'color:' + (icon ? 'var(--color-accent-link, var(--color-accent, #6366f1))' : config.color);
    i.setAttribute('aria-hidden', 'true');
    return i;
  }

  /**
   * (Re)start a toast's auto-dismiss timer, clearing any timer already
   * running. Shared by the initial show and every repeat, so a repeat
   * genuinely restarts the countdown instead of leaving the old one armed
   * alongside a new one. A notice being used waits until it is let go.
   */
  function armTimer(record) {
    if (record.timer) {
      clearTimeout(record.timer);
      record.timer = null;
    }
    if (record.duration > 0 || record.passing) {
      record.timer = setTimeout(function fire() {
        // An Undo timed by its caller leaves on time: later it would do nothing.
        var waits = !record.opts.undo || record.opts.waits;
        if (waits && held(record.el)) { record.timer = setTimeout(fire, 1000); return; }
        dismissToast(record);
      }, record.duration);
    }
  }

  /**
   * Reuse an on-screen toast for a repeat: bump its count badge and restart
   * its timer. The badge's "grow" animation is skipped under
   * prefers-reduced-motion; the count itself always updates.
   */
  function bumpToast(record, duration) {
    record.count += 1;
    record.duration = duration;
    record.at = Date.now();

    if (!record.badgeEl) {
      var badge = document.createElement('span');
      badge.className = 'chronicle-toast-badge';
      record.msgEl.appendChild(badge);
      record.badgeEl = badge;
    }
    record.badgeEl.textContent = '×' + record.count;

    if (!prefersReducedMotion()) {
      record.badgeEl.classList.add('chronicle-toast-badge-bump');
      setTimeout(function () {
        record.badgeEl.classList.remove('chronicle-toast-badge-bump');
      }, 200);
    }

    armTimer(record);
  }

  /**
   * Dismiss a toast with animation, and show the next one waiting.
   */
  function dismissToast(record) {
    var toast = record.el;
    if (record.timer) clearTimeout(record.timer);
    // Avoid double-dismiss.
    if (!toast.parentNode || toast.dataset.dismissing) return;
    toast.dataset.dismissing = 'true';
    toast.classList.remove('nt-in');

    setTimeout(function () {
      if (toast.parentNode) toast.parentNode.removeChild(toast);
      toasts = toasts.filter(function (t) { return t !== record; });
      if (waiting.length && !showingPassing()) show(waiting.shift());
      else place();
    }, 200);
  }

  if (window.addEventListener) window.addEventListener('resize', function () { if (toasts.length) place(); });
  if (window.visualViewport && window.visualViewport.addEventListener) {
    window.visualViewport.addEventListener('resize', function () { if (toasts.length) place(); });
  }

  // What arrivals.js, the notices at the top, shares with these; current is
  // the one it has on screen, as {el, leave}.
  function barBottom() { var r = rectOf(document.getElementById('app-topbar')); return r ? Math.max(0, r.bottom) : 0; }
  var parts = Chronicle.noticeParts = {
    ensureStyles: ensureStyles, iconEl: iconEl, held: held, rectOf: rectOf, caretRect: caretRect,
    crosses: crosses, keyboardUp: keyboardUp, barBottom: barBottom, current: null
  };

  // F8 goes to the newest notice that can be answered; Escape there closes it
  // and gives the keyboard back.
  var cameFrom = null;
  document.addEventListener('keydown', function (e) {
    var a = document.activeElement;
    if (e.key === 'F8' && !e.ctrlKey && !e.altKey && !e.metaKey && !e.shiftKey) {
      var standing = toasts.filter(function (t) { return !t.el.dataset.dismissing; });
      var withButton = standing.filter(function (t) { return !t.passing; });
      var t = withButton.pop() || parts.current || standing.pop();
      if (!t) return;
      e.preventDefault();
      if (!held(t.el)) cameFrom = a;
      (t.el.querySelector('.nt-act[href], button') || t.el).focus();
      return;
    }
    if (e.key !== 'Escape' || !a) return;
    var on = toasts.filter(function (x) { return x.el.contains(a); })[0];
    var up = parts.current && parts.current.el === a ? parts.current : null;
    if (!on && !up) return;
    e.preventDefault();
    e.stopPropagation();
    if (on) dismissToast(on); else up.leave();
    if (cameFrom && cameFrom.isConnected && cameFrom.focus) cameFrom.focus(); else if (a.blur) a.blur();
    cameFrom = null;
  }, true);

  // A page or fragment the server renders with <div hidden data-notice="Saved">
  // says it as a notice; data-notice-type picks the type.
  function readRendered() {
    if (!document.querySelectorAll) return;
    Array.prototype.forEach.call(document.querySelectorAll('[data-notice]'), function (el) {
      var words = el.getAttribute('data-notice');
      if (el.parentNode) el.parentNode.removeChild(el);
      if (words) Chronicle.notify(words, el.getAttribute('data-notice-type') || 'success');
    });
  }
  document.addEventListener('DOMContentLoaded', readRendered);
  document.addEventListener('htmx:afterSettle', readRendered);

  // --- HTMX Integration ---
  // Listen for server-triggered notifications via HX-Trigger header.
  // Servers can send: HX-Trigger: {"chronicle:notify":{"message":"...","type":"error"}}
  document.addEventListener('chronicle:notify', function (evt) {
    var detail = evt.detail || {};
    if (detail.message) {
      Chronicle.notify(detail.message, detail.type || 'info', { duration: detail.duration });
    }
  });

  // Show toasts for HTMX request errors automatically.
  // Note: 4xx errors from HTMX are handled server-side via HX-Trigger
  // (chronicle:notify event), so this only fires for unhandled errors.
  document.addEventListener('htmx:responseError', function (evt) {
    var xhr = evt.detail.xhr;
    var status = xhr ? xhr.status : 0;
    // The password modal is the answer to a reauth 403, not an error toast.
    if (Chronicle.isReauthResponse && Chronicle.isReauthResponse(xhr)) return;
    // Skip if server already sent a chronicle:notify via HX-Trigger.
    if (xhr && xhr.getResponseHeader && xhr.getResponseHeader('HX-Trigger')) {
      try {
        var trigger = JSON.parse(xhr.getResponseHeader('HX-Trigger'));
        if (trigger['chronicle:notify']) return;
      } catch (e) { /* not JSON, continue */ }
    }
    var msg = 'Request failed';
    if (status === 400) msg = 'Invalid request';
    else if (status === 403) msg = 'Permission denied';
    else if (status === 404) msg = 'Not found';
    else if (status >= 500) msg = 'Server error. Please try again.';
    Chronicle.notify(msg, 'error');
  });

  // Show toast for HTMX connection errors.
  document.addEventListener('htmx:sendError', function () {
    Chronicle.notify('Connection error. Please check your network.', 'error', { duration: 6000 });
  });
})();

/**
 * Undo instead of asking (Chronicle.holdForUndo).
 *
 * A delete that only touches one thing doesn't ask first. The thing leaves
 * the page at once and a message at the bottom says what went, with Undo,
 * for eight seconds (longer while the pointer or the keyboard is on it). The request is held back until the message leaves, so
 * Undo needs nothing from the server; leaving the page sends every held
 * request at once (with keepalive, so the browser finishes it).
 *
 *   Chronicle.holdForUndo({
 *     message: 'Jot “Grey Chapel” deleted',
 *     hide:    function () { ... },          // take it off the page now
 *     restore: function () { ... },          // Undo: put it back
 *     commit:  function (leaving) { ... }    // send the delete; leaving is
 *   });                                      // true when the page is closing
 *
 * commit runs exactly once unless Undo was pressed. A commit that fails
 * should restore the thing and say so, as any failed save does.
 */
(function () {
  'use strict';

  var C = (window.Chronicle = window.Chronicle || {});
  var WAIT = 8000;
  var held = [];

  function settle(h, leaving) {
    var i = held.indexOf(h);
    if (i === -1) return;
    held.splice(i, 1);
    clearTimeout(h.timer);
    if (h.commit) h.commit(!!leaving);
  }

  C.holdForUndo = function (o) {
    o = o || {};
    var h = { commit: o.commit, timer: null };
    held.push(h);
    if (o.hide) o.hide();
    // Someone on the Undo button keeps the time they need to press it.
    h.timer = setTimeout(function due() {
      if (h.notice && h.notice.busy && h.notice.busy()) { h.timer = setTimeout(due, 1000); return; }
      settle(h, false);
      if (h.notice && h.notice.dismiss) h.notice.dismiss();
    }, WAIT);
    var undo = function () {
      var i = held.indexOf(h);
      if (i === -1) return;
      held.splice(i, 1);
      clearTimeout(h.timer);
      if (o.restore) o.restore();
    };
    if (C.notify) h.notice = C.notify(o.message || 'Deleted', 'info', { duration: WAIT, undo: undo, waits: true });
    return { undo: undo, now: function () { settle(h, false); } };
  };

  // Closing or reloading the page sends what is held rather than lose it.
  if (window.addEventListener) {
    window.addEventListener('pagehide', function () {
      held.slice().forEach(function (h) { settle(h, true); });
    });
  }
})();
