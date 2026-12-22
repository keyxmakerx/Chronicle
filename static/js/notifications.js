/**
 * notifications.js -- Chronicle Toast Notification System
 *
 * Provides a global toast notification API for showing brief success, error,
 * info, and warning messages. Toasts appear at the bottom of the window and
 * auto-dismiss after three seconds. An error stays until it is dismissed.
 *
 * Usage:
 *   Chronicle.notify('Entity saved successfully', 'success');
 *   Chronicle.notify('Failed to save', 'error');
 *   Chronicle.notify('New relation added', 'info');
 *   Chronicle.notify('Unsaved changes', 'warning', { duration: 10000 });
 *
 * Also listens for HTMX `afterRequest` events to show success/error toasts
 * based on HTTP response status when HTMX requests complete.
 */
(function () {
  'use strict';

  // Ensure global namespace exists.
  window.Chronicle = window.Chronicle || {};

  // Container element for toast notifications.
  var container = null;
  var toasts = [];
  var nextId = 0;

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

  // Toast type configuration: icon, colors.
  var typeConfig = {
    success: {
      icon: 'fa-check-circle',
      bg: 'var(--color-card-bg, #fff)',
      border: '#22c55e',
      text: '#16a34a',
      darkText: '#4ade80',
    },
    error: {
      icon: 'fa-exclamation-circle',
      bg: 'var(--color-card-bg, #fff)',
      border: '#ef4444',
      text: '#dc2626',
      darkText: '#f87171',
    },
    info: {
      icon: 'fa-info-circle',
      bg: 'var(--color-card-bg, #fff)',
      border: '#3b82f6',
      text: '#2563eb',
      darkText: '#60a5fa',
    },
    warning: {
      icon: 'fa-exclamation-triangle',
      bg: 'var(--color-card-bg, #fff)',
      border: '#f59e0b',
      text: '#d97706',
      darkText: '#fbbf24',
    },
  };

  /**
   * Ensure the toast container exists in the DOM.
   */
  function ensureContainer() {
    if (container && document.body.contains(container)) return;

    // Inject the count badge's bump-on-repeat animation once. A transition,
    // not a hand-rolled transform in JS, so prefers-reduced-motion is
    // handled by simply never adding the class that triggers it.
    if (!document.getElementById('chronicle-toast-styles')) {
      var style = document.createElement('style');
      style.id = 'chronicle-toast-styles';
      style.textContent = [
        '.chronicle-toast-badge { transform: scale(1); transition: transform 0.15s ease; }',
        '.chronicle-toast-badge-bump { transform: scale(1.35); }',
        // Calm fades in place and Off appears at once; nothing travels.
        'html[data-motion] .chronicle-toast { transform: none !important; }',
        'html[data-motion="off"] .chronicle-toast { transition: none !important; }',
      ].join(' ');
      document.head.appendChild(style);
    }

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
      'width: min(380px, calc(100vw - 32px))',
    ].join(';');
    document.body.appendChild(container);
  }

  // A dialog that closes with the toasts inside it would hide them too, so
  // they move back to the page, or to the next open dialog down, as it closes.
  // The close event doesn't bubble, hence the capture listener.
  document.addEventListener('close', function (e) {
    if (!container || !e.target || container.parentNode !== e.target) return;
    var host = Chronicle.layerHost ? Chronicle.layerHost() : document.body;
    (host && host !== e.target ? host : document.body).appendChild(container);
  }, true);

  /**
   * Show a toast notification.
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
   */
  Chronicle.notify = function (message, type, opts) {
    type = type || 'info';
    opts = opts || {};
    var duration = opts.duration !== undefined ? opts.duration : (type === 'error' ? 0 : 3000);
    if (typeof opts.undo === 'function' && !opts.action) {
      var undo = opts.undo;
      opts = Object.assign({}, opts, { action: { label: 'Undo', dismiss: true, onClick: function () { undo(); } } });
    }

    ensureContainer();
    // Inside an open modal dialog everything outside it is inert, so the
    // container goes in the topmost one (or back in the body when none is).
    var host = Chronicle.layerHost ? Chronicle.layerHost() : document.body;
    if (container.parentNode !== host) host.appendChild(container);

    // A repeat of an on-screen toast (same message and type) reuses it --
    // a count badge and a restarted timer -- instead of stacking a copy
    // underneath it. Everything else about toasts stays the same. A toast
    // with its own button (Undo) is about one thing and is never merged, or
    // the second Undo would be lost.
    var existing = opts.action ? null : findActiveToast(message, type);
    if (existing) {
      bumpToast(existing, duration);
      return;
    }

    var config = typeConfig[type] || typeConfig.info;
    var id = ++nextId;

    var toast = document.createElement('div');
    toast.className = 'chronicle-toast';
    toast.dataset.toastId = id;
    // An error interrupts; everything else waits for a pause.
    if (type === 'error') toast.setAttribute('role', 'alert');
    toast.style.cssText = [
      'pointer-events: auto',
      'display: flex',
      'align-items: flex-start',
      'gap: 10px',
      'padding: 12px 14px',
      'background: ' + config.bg,
      'border: 1px solid var(--color-border, #e5e7eb)',
      'border-left: 4px solid ' + config.border,
      'border-radius: 8px',
      'box-shadow: 0 4px 12px rgba(0,0,0,0.1)',
      'font-size: 13px',
      'line-height: 1.4',
      'color: var(--color-text-body, #374151)',
      'transform: translateY(6px)',
      'opacity: 0',
      'transition: transform var(--dur-standard, 200ms) var(--ease-out, ease-out), opacity var(--dur-standard, 200ms) var(--ease-out, ease-out)',
    ].join(';');

    // Icon.
    var icon = document.createElement('i');
    icon.className = 'fa-solid ' + config.icon;
    icon.style.cssText = 'color:' + config.text + ';font-size:16px;margin-top:1px;flex-shrink:0;';
    toast.appendChild(icon);

    // Message. Always text: a toast never parses its message as HTML, so no
    // caller's text can carry markup into the page. Links and buttons go in
    // opts.action and are built as nodes.
    var msg = document.createElement('span');
    msg.style.cssText = 'flex:1;';
    msg.textContent = message;
    if (opts.action && (opts.action.href || typeof opts.action.onClick === 'function')) {
      var act = document.createElement(opts.action.href ? 'a' : 'button');
      if (opts.action.href) {
        act.href = opts.action.href;
      } else {
        act.type = 'button';
        act.addEventListener('click', function () {
          opts.action.onClick(act);
          if (opts.action.dismiss) dismissToast(toast, id);
        });
      }
      act.className = 'underline font-medium ml-1';
      act.style.color = 'inherit';
      act.textContent = opts.action.label || 'Undo';
      msg.appendChild(document.createTextNode(' '));
      msg.appendChild(act);
    }
    toast.appendChild(msg);

    var record = { id: id, el: toast, message: message, type: type, count: 1, msgEl: msg, badgeEl: null, timer: null, duration: duration };

    // Close button.
    var close = document.createElement('button');
    close.type = 'button';
    close.style.cssText = 'border:none;background:none;color:var(--color-text-muted,#9ca3af);cursor:pointer;padding:0;font-size:14px;flex-shrink:0;line-height:1;position:relative;';
    close.innerHTML = '&times;';
    // A 44 by 44 hit area around the small glyph.
    var hit = document.createElement('span');
    hit.setAttribute('aria-hidden', 'true');
    hit.style.cssText = 'position:absolute;top:50%;left:50%;width:44px;height:44px;transform:translate(-50%,-50%);';
    close.appendChild(hit);
    close.setAttribute('aria-label', 'Dismiss');
    close.addEventListener('click', function () {
      if (record.timer) clearTimeout(record.timer);
      dismissToast(toast, id);
    });
    toast.appendChild(close);

    container.appendChild(toast);
    toasts.push(record);
    if (opts.forReader) document.addEventListener('chronicle:reader-changed', function () { dismissToast(toast, id); }, { once: true });

    // Animate in.
    requestAnimationFrame(function () {
      toast.style.transform = 'none';
      toast.style.opacity = '1';
    });

    restartTimer(record);
  };

  /**
   * (Re)start a toast's auto-dismiss timer, clearing any timer already
   * running. Shared by the initial show and every repeat, so a repeat
   * genuinely restarts the countdown instead of leaving the old one armed
   * alongside a new one.
   */
  function restartTimer(record) {
    if (record.timer) {
      clearTimeout(record.timer);
      record.timer = null;
    }
    if (record.duration > 0) {
      record.timer = setTimeout(function () {
        dismissToast(record.el, record.id);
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

    if (!record.badgeEl) {
      var badge = document.createElement('span');
      badge.className = 'chronicle-toast-badge';
      badge.style.cssText = [
        'display: inline-flex',
        'align-items: center',
        'justify-content: center',
        'min-width: 16px',
        'height: 16px',
        'padding: 0 5px',
        'margin-left: 6px',
        'border-radius: 999px',
        'background: var(--color-accent-light, #a5b4fc)',
        'color: var(--color-accent-hover, #4f46e5)',
        'font-size: 11px',
        'font-weight: 700',
        'vertical-align: 1px',
      ].join(';');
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

    restartTimer(record);
  }

  /**
   * Dismiss a toast with animation.
   */
  function dismissToast(toast, id) {
    // Avoid double-dismiss.
    if (!toast.parentNode || toast.dataset.dismissing) return;
    toast.dataset.dismissing = 'true';

    toast.style.transform = 'translateY(6px)';
    toast.style.opacity = '0';

    setTimeout(function () {
      if (toast.parentNode) toast.parentNode.removeChild(toast);
      toasts = toasts.filter(function (t) { return t.id !== id; });
    }, 200);
  }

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
 * for eight seconds. The request is held back until the message leaves, so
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
    h.timer = setTimeout(function () { settle(h, false); }, WAIT);
    var undo = function () {
      var i = held.indexOf(h);
      if (i === -1) return;
      held.splice(i, 1);
      clearTimeout(h.timer);
      if (o.restore) o.restore();
    };
    if (C.notify) C.notify(o.message || 'Deleted', 'info', { duration: WAIT, undo: undo });
    return { undo: undo, now: function () { settle(h, false); } };
  };

  // Closing or reloading the page sends what is held rather than lose it.
  if (window.addEventListener) {
    window.addEventListener('pagehide', function () {
      held.slice().forEach(function (h) { settle(h, true); });
    });
  }
})();
