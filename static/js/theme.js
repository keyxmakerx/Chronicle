/**
 * Theme Toggle
 *
 * Manages dark/light mode. The first-paint inline script in base.templ picks
 * the theme: a signed-in person's account choice (html[data-view-theme]) wins,
 * "device" follows the OS, and a signed-out visitor gets this browser's saved
 * theme (localStorage) or the OS. This module then toggles it.
 *
 * Signed in, a toggle saves to the account (PUT /account/view-prefs) so the
 * choice follows the person to every device, and localStorage is left alone;
 * signed out, it is saved in localStorage as before.
 *
 * Usage: window.Chronicle.toggleTheme() or click [data-theme-toggle]
 */
(function () {
  'use strict';

  /** True when the server rendered the signed-in person's own view choices. */
  function signedIn() {
    return document.documentElement.hasAttribute('data-view-theme');
  }

  /** Put the theme on <html> and the toggle icons without saving anywhere. */
  function paintTheme(theme) {
    var html = document.documentElement;
    // Site admin is always dark: a saved choice still applies everywhere else.
    if (html.hasAttribute('data-site-admin')) theme = 'dark';
    if (theme === 'dark') {
      html.classList.add('dark');
    } else {
      html.classList.remove('dark');
    }
    updateIcons(theme);
  }

  /** Apply the given theme ('dark' or 'light') to <html> and persist. */
  function setTheme(theme) {
    var html = document.documentElement;
    paintTheme(theme);
    if (signedIn()) {
      var prev = html.getAttribute('data-view-theme');
      html.setAttribute('data-view-theme', theme);
      if (window.Chronicle && Chronicle.apiFetch) {
        Chronicle.apiFetch('/account/view-prefs', { method: 'PUT', body: { theme: theme } })
          .then(function (r) { if (!r.ok) throw new Error('save failed'); })
          .catch(function () {
            // Not saved: put the old choice back so the page does not claim one.
            window.Chronicle.applyViewPref('theme', prev);
            if (window.Chronicle && Chronicle.notify) Chronicle.notify('Could not save your theme choice', 'error');
          });
      }
      return;
    }
    try { localStorage.setItem('chronicle-theme', theme); } catch (e) { /* noop */ }
  }

  /** Get the current active theme. */
  function getTheme() {
    return document.documentElement.classList.contains('dark') ? 'dark' : 'light';
  }

  /** Toggle between dark and light. */
  function toggleTheme() {
    setTheme(getTheme() === 'dark' ? 'light' : 'dark');
  }

  /** Update sun/moon icons on all toggle buttons. */
  function updateIcons(theme) {
    document.querySelectorAll('[data-theme-toggle]').forEach(function (btn) {
      var sun = btn.querySelector('.theme-icon-light');
      var moon = btn.querySelector('.theme-icon-dark');
      if (sun && moon) {
        if (theme === 'dark') {
          sun.classList.remove('hidden');
          moon.classList.add('hidden');
        } else {
          sun.classList.add('hidden');
          moon.classList.remove('hidden');
        }
      }
    });
  }

  // Bind click handlers once DOM is ready.
  document.addEventListener('DOMContentLoaded', function () {
    updateIcons(getTheme());
    document.querySelectorAll('[data-theme-toggle]').forEach(function (btn) {
      btn.addEventListener('click', toggleTheme);
    });
  });

  // Expose for programmatic use.
  window.Chronicle = window.Chronicle || {};
  window.Chronicle.toggleTheme = toggleTheme;
  window.Chronicle.getTheme = getTheme;
  window.Chronicle.setTheme = setTheme;

  /**
   * Apply one My view choice to this page at once (the account page calls it
   * on a tap, before the save lands), using the same attributes the layout
   * writes on load. Only per-viewer attributes are touched.
   */
  window.Chronicle.applyViewPref = function (key, value) {
    var html = document.documentElement;
    if (key === 'theme') {
      html.setAttribute('data-view-theme', value);
      if (value === 'device') {
        paintTheme(window.matchMedia && window.matchMedia('(prefers-color-scheme:dark)').matches ? 'dark' : 'light');
      } else {
        paintTheme(value);
      }
      return;
    }
    if (key === 'motion') {
      // Calm and Off both write data-view-motion="calm" (the "wants less
      // motion" flag scripts check); data-motion says how much less.
      if (value === 'calm' || value === 'off') html.setAttribute('data-view-motion', 'calm');
      else html.removeAttribute('data-view-motion');
      window.Chronicle.syncMotion(value);
      return;
    }
    var attr = { textSize: 'data-view-text', contrast: 'data-view-contrast' }[key];
    if (!attr) return;
    if (value === 'standard') html.removeAttribute(attr); else html.setAttribute(attr, value);
  };

  /**
   * Re-work html[data-motion] and nav-rm, matching MotionLevel on the
   * server: the device's reduced-motion setting or an Off pick give "off",
   * Calm or the owner's switch give "calm". pick is the person's new My view
   * choice; without it (after a Customize save) an existing "off" stands,
   * since only the device or the person can set it.
   */
  window.Chronicle.syncMotion = function (pick) {
    var html = document.documentElement;
    var device = !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
    var off = device || (pick ? pick === 'off' : html.getAttribute('data-motion') === 'off');
    var calm = html.hasAttribute('data-cz-reduce') || html.getAttribute('data-view-motion') === 'calm';
    if (off || calm) html.setAttribute('data-motion', off ? 'off' : 'calm');
    else html.removeAttribute('data-motion');
    // nav-rm is how the menu's script hears a reduce switch.
    html.classList.toggle('nav-rm', off || calm);
  };

  /**
   * A duration token as a number of milliseconds, for scripted animations:
   * motionMs('--dur-everyday', 120). Reads the custom property from <html>
   * (or el) at the moment of the move so the owner's Motion speed applies,
   * accepts "120ms" and "0.12s", and returns fallback when the token is
   * missing or not a duration.
   */
  window.Chronicle.motionMs = function (name, fallback, el) {
    try {
      var v = window.getComputedStyle(el || document.documentElement).getPropertyValue(name).trim();
      var m = /^(-?[\d.]+)(ms|s)$/.exec(v);
      if (m) {
        var n = parseFloat(m[1]) * (m[2] === 's' ? 1000 : 1);
        if (isFinite(n)) return n;
      }
    } catch (e) { /* the fallback stands */ }
    return fallback;
  };

  /**
   * True when moves should not travel: the device asks for reduced motion,
   * or the page is Calm or Off (html[data-motion], or the older nav-rm and
   * data-view-motion flags the first-paint script and syncMotion also set).
   * Read at the moment of the move, so a My view change applies at once.
   */
  window.Chronicle.reducedMotion = function () {
    var html = document.documentElement;
    return !!(html.getAttribute('data-motion') || html.classList.contains('nav-rm') ||
      html.getAttribute('data-view-motion') === 'calm' ||
      (window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches));
  };

})();

/**
 * The "Ask in place" slip (Chronicle.askSlip).
 *
 * A box holding unsaved work never closes behind the person's back and never
 * shakes. When they try to leave it (Escape, or the thing that opened it),
 * a slip slides out from under the box's foot and asks: what would be thrown
 * away, with "Keep editing" and a red button that names the loss. The box
 * grows to hold it; nothing else on the page moves.
 *
 *   Chronicle.askSlip(box, {
 *     ask:       'Discard the new name?',            // the question
 *     detail:    '"Brother Ansel" hasn’t been saved.', // what goes, plain text
 *     discard:   'Discard',                           // the red button
 *     onDiscard: function () { ... },                 // throw it away and close
 *     onKeep:    function () { ... }                  // optional
 *   });
 *   Chronicle.askSlip.isOpen(box)   // true while the slip is out
 *   Chronicle.askSlip.close(box)    // put it back (the work is kept)
 *
 * Asking again while the slip is out means "never mind" and puts it back, so
 * a second Escape returns to the work. The slip is the box's last child; a
 * box near the foot of the window scrolls just enough to show it. Under Calm
 * it fades in place; under Off it simply appears.
 */
(function () {
  'use strict';

  var C = (window.Chronicle = window.Chronicle || {});
  var KEY = '_askSlip';

  function reduced() {
    if (C.reducedMotion) return C.reducedMotion();
    return !!(window.matchMedia && matchMedia('(prefers-reduced-motion: reduce)').matches);
  }

  function build(box) {
    var slip = document.createElement('div');
    slip.className = 'ask-slip';
    slip.setAttribute('aria-hidden', 'true');
    slip.innerHTML =
      '<div class="ask-slip-clip"><div class="ask-slip-in">' +
      '<p class="ask-slip-q" role="alert"><i class="fa-solid fa-circle-exclamation" aria-hidden="true"></i>' +
      '<span><b data-ask></b><span data-detail></span></span></p>' +
      '<button type="button" class="btn-secondary btn-sm" data-keep>Keep editing</button>' +
      '<button type="button" class="btn-danger btn-sm" data-drop>Discard</button>' +
      '</div></div>';
    slip.addEventListener('click', function (e) {
      var st = box[KEY];
      if (!st) return;
      if (e.target.closest('[data-keep]')) { e.stopPropagation(); keep(box); }
      else if (e.target.closest('[data-drop]')) {
        e.stopPropagation();
        var fn = st.onDiscard;
        hide(box, false);
        if (fn) fn();
      }
    });
    box.appendChild(slip);
    return slip;
  }

  // hide puts the slip back. refocus returns focus to where the person was.
  function hide(box, refocus) {
    var st = box && box[KEY];
    if (!st || !st.open) return;
    st.open = false;
    st.slip.classList.remove('is-on');
    st.slip.setAttribute('aria-hidden', 'true');
    var back = st.back;
    st.back = null;
    if (refocus && back && back.isConnected) back.focus({ preventScroll: true });
  }

  function keep(box) {
    var st = box[KEY];
    var fn = st && st.onKeep;
    hide(box, true);
    if (fn) fn();
  }

  // reveal scrolls only as far as needed to show the slip, once it is out.
  function reveal(slip) {
    var r = slip.getBoundingClientRect();
    var h = window.innerHeight || document.documentElement.clientHeight;
    if (r.bottom <= h && r.top >= 0) return;
    slip.scrollIntoView({ block: 'nearest', behavior: reduced() ? 'auto' : 'smooth' });
  }

  function ask(box, o) {
    if (!box) return;
    o = o || {};
    var st = box[KEY];
    // A redraw of the box can take the slip with it; start again then.
    var gone = !st || st.slip.parentNode !== box;
    if (st && st.open && !gone) { keep(box); return; }
    if (gone) {
      st = box[KEY] = { slip: null, open: false };
      st.slip = build(box);
    } else if (st.slip !== box.lastElementChild) {
      box.appendChild(st.slip);
    }
    var slip = st.slip;
    slip.querySelector('[data-ask]').textContent = o.ask || 'Discard your changes?';
    slip.querySelector('[data-detail]').textContent = o.detail || '';
    slip.querySelector('[data-drop]').textContent = o.discard || 'Discard';
    st.onDiscard = o.onDiscard || null;
    st.onKeep = o.onKeep || null;
    var active = document.activeElement;
    st.back = active && active !== document.body && !slip.contains(active) ? active : null;
    st.open = true;
    slip.setAttribute('aria-hidden', 'false');
    void slip.offsetHeight;
    slip.classList.add('is-on');
    var wait = reduced() ? 0 : 380;
    setTimeout(function () {
      if (!st.open) return;
      var k = slip.querySelector('[data-keep]');
      if (k) k.focus({ preventScroll: true });
      reveal(slip);
    }, wait);
  }

  ask.isOpen = function (box) { var st = box && box[KEY]; return !!(st && st.open && st.slip.parentNode === box); };
  ask.close = function (box) { hide(box, false); };

  C.askSlip = ask;

  // --- Pop-up layers and the shared modal helper -------------------------
  (function () {
    /**
     * layerHost: where a floating layer (toast, sheet, password check) must be
     * mounted to be usable. Everything outside an open modal <dialog> is inert,
     * so a layer raised while one is open goes inside the topmost.
     */
    C.layerHost = function () {
      var open = document.querySelectorAll('dialog[open]');
      for (var i = open.length - 1; i >= 0; i--) {
        if (open[i].matches(':modal')) return open[i];
      }
      return document.body;
    };

    var FOCUSABLE = 'a[href],button:not([disabled]),input:not([disabled]):not([type="hidden"]),select:not([disabled]),textarea:not([disabled]),summary,[tabindex]:not([tabindex="-1"])';
    var MKEY = '_chronicleModal';
    var stack = [];

    function shown(el) {
      if (!el.isConnected || el.hidden || el.classList.contains('hidden')) return false;
      return el.getClientRects().length > 0;
    }

    function focusables(el) {
      var out = [];
      var all = el.querySelectorAll(FOCUSABLE);
      for (var i = 0; i < all.length; i++) {
        var n = all[i];
        if (n.closest('[hidden],[inert]') || n.getClientRects().length === 0) continue;
        if (getComputedStyle(n).visibility === 'hidden') continue;
        out.push(n);
      }
      return out;
    }

    // Drops pop-ups that were removed or hidden by something that never told us.
    function purge() {
      while (stack.length && !shown(stack[stack.length - 1].el)) stack[stack.length - 1].release(false);
    }

    function onKey(e) {
      purge();
      var m = stack[stack.length - 1];
      if (!m) return;
      if (e.key === 'Escape') {
        if (m.opts.escape === false || e.defaultPrevented) return;
        e.preventDefault();
        m.close();
      } else if (e.key === 'Tab') {
        var f = focusables(m.el);
        if (!f.length) { e.preventDefault(); return; }
        var a = document.activeElement;
        if (!m.el.contains(a)) {
          // A layer the pop-up opened, living elsewhere in the page, keeps its own Tab.
          if (m.opts.allow && a && a.closest && a.closest(m.opts.allow)) return;
          e.preventDefault(); f[e.shiftKey ? f.length - 1 : 0].focus();
        }
        else if (e.shiftKey && a === f[0]) { e.preventDefault(); f[f.length - 1].focus(); }
        else if (!e.shiftKey && a === f[f.length - 1]) { e.preventDefault(); f[0].focus(); }
      }
    }

    /**
     * Chronicle.modal(el, {opener, onClose, escape, focus}): treat a shown pop-up
     * as a modal. Gives it role="dialog" and aria-modal when missing, moves focus
     * in ([autofocus], else the first control), keeps Tab and Shift+Tab inside,
     * closes on Escape (not when something already handled the key) and puts
     * focus back on the opener when it closes, whoever closes it. onClose runs
     * only when the helper closes it (Escape or close()); without one the helper
     * hides the pop-up with the "hidden" class. escape:false leaves Escape to the
     * pop-up's own guarded close; focus:false leaves the opening focus to it;
     * opener:null skips returning focus; watch names an ancestor whose hiding
     * also ends the modal; aria:false leaves the roles to markup that has them;
     * allow is a selector for a layer opened from the pop-up that lives outside
     * it and keeps its own Tab.
     * Returns {close}. Calling it again on a managed pop-up returns the same one.
     */
    C.modal = function (el, opts) {
      if (!el) return { close: function () {} };
      purge();
      if (el[MKEY]) return el[MKEY].handle;
      opts = opts || {};
      var opener = ('opener' in opts) ? opts.opener : document.activeElement;
      if (opts.aria !== false) {
        if (!el.hasAttribute('role')) el.setAttribute('role', 'dialog');
        if (!el.hasAttribute('aria-modal')) el.setAttribute('aria-modal', 'true');
      }
      var obs = null;
      var m = { el: el, opts: opts };
      m.release = function (restore) {
        var at = stack.indexOf(m);
        if (at < 0) return;
        stack.splice(at, 1);
        if (!stack.length) document.removeEventListener('keydown', onKey);
        if (obs) obs.disconnect();
        delete el[MKEY];
        if (restore !== false && opener && opener.isConnected && opener.focus) opener.focus();
      };
      m.close = function () {
        if (stack.indexOf(m) < 0) return;
        if (typeof opts.onClose === 'function') opts.onClose();
        else el.classList.add('hidden');
        m.release(true);
      };
      m.handle = { close: m.close };
      el[MKEY] = m;
      if (!stack.length) document.addEventListener('keydown', onKey);
      stack.push(m);
      // The owner hiding it (a Cancel button, a save) ends the modal too.
      if (window.MutationObserver) {
        obs = new MutationObserver(function () { if (!shown(el)) m.release(true); });
        var seen = { attributes: true, attributeFilter: ['class', 'hidden', 'style'] };
        obs.observe(el, seen);
        // A pop-up shown by an ancestor (a reader around its sheet) names it.
        if (opts.watch && opts.watch !== el) obs.observe(opts.watch, seen);
      }
      if (opts.focus !== false) {
        var f = el.querySelector('[autofocus]') || focusables(el)[0];
        if (f) f.focus();
        else { if (!el.hasAttribute('tabindex')) el.setAttribute('tabindex', '-1'); el.focus(); }
      }
      return m.handle;
    };

    // A button with data-opens="<id>" shows that pop-up and opens it as a modal.
    // Inline on* handlers can't be written from Go (templ refuses them), so the
    // app openings' create buttons name their pop-up here instead.
    // data-opener-global="<name>" records the button on window for pop-ups
    // that return focus themselves (the calendar wizard, loaded by htmx).
    document.addEventListener('click', function (e) {
      var b = e.target && e.target.closest && e.target.closest('[data-opens],[data-opener-global]');
      if (!b) return;
      var g = b.getAttribute('data-opener-global');
      if (g) window[g] = b;
      var id = b.getAttribute('data-opens');
      var target = id && document.getElementById(id);
      if (!target) return;
      target.classList.remove('hidden');
      target.hidden = false;
      C.modal(target, { opener: b });
    });
  })();

  /**
   * Working state for a button (ui-standard.md, "Waiting and feedback"): a
   * spinner after 0.3 s, an optional "…ing" label from data-working-label,
   * and no second press while it runs. An htmx request started by a button,
   * or by the form it submits, sets and clears it on its own; other code
   * calls Chronicle.working(button, true) and (button, false).
   */
  var working = function (btn, on) {
    if (!btn || !btn.setAttribute) return;
    if (on) {
      if (btn.hasAttribute('data-working')) return;
      btn.setAttribute('data-working', '');
      btn.setAttribute('aria-busy', 'true');
      var label = btn.getAttribute('data-working-label');
      if (label) { btn._label = btn.textContent; btn.textContent = label; }
    } else {
      if (!btn.hasAttribute('data-working')) return;
      btn.removeAttribute('data-working');
      btn.removeAttribute('aria-busy');
      if (btn._label != null) { btn.textContent = btn._label; btn._label = null; }
    }
  };
  C.working = working;

  /**
   * Put a fixed menu beside the caret and inside the window: under the caret
   * when a full-height menu fits there, above it when it does not, and 8px
   * clear of the window's sides. On a phone the window is what the keyboard
   * leaves showing (visualViewport).
   *
   * The side is chosen for the menu's full height (its CSS max-height, read
   * once), so it doesn't jump as a filter shortens the list.
   *
   * @param {HTMLElement} menuEl - the menu; position:fixed.
   * @param {Object} caretRect - {left, top, bottom} of the caret, in viewport px.
   */
  C.placeAtCaret = function (menuEl, caretRect) {
    if (!menuEl || !caretRect) return;
    // On a phone the writing row holds it (editor_phone.js).
    if (C.phoneRow && C.phoneRow.dock(menuEl)) return;
    var GAP = 4, EDGE = 8, MIN = 96;
    if (menuEl._placeCap == null) {
      var cs = window.getComputedStyle ? window.getComputedStyle(menuEl) : null;
      menuEl._placeCap = (cs && parseFloat(cs.maxHeight)) || 300;
    }
    var cap = menuEl._placeCap;
    var vv = window.visualViewport;
    var winTop = vv ? vv.offsetTop : 0;
    var winLeft = vv ? vv.offsetLeft : 0;
    var winH = vv ? vv.height : window.innerHeight;
    var winW = vv ? vv.width : window.innerWidth;
    var roomBelow = winTop + winH - EDGE - (caretRect.bottom + GAP);
    var roomAbove = caretRect.top - GAP - (winTop + EDGE);
    var below = roomBelow >= cap || roomBelow >= roomAbove;
    menuEl.style.maxHeight = Math.max(MIN, Math.min(cap, below ? roomBelow : roomAbove)) + 'px';
    menuEl.style.top = (below ? caretRect.bottom + GAP : caretRect.top - GAP - menuEl.offsetHeight) + 'px';
    var maxLeft = winLeft + winW - menuEl.offsetWidth - EDGE;
    menuEl.style.left = Math.max(winLeft + EDGE, Math.min(caretRect.left, maxLeft)) + 'px';
  };

  // The button classes. A coloured button carries only its own class in the
  // page (its CSS takes in .btn's rules), so asking for .btn alone misses it.
  var BTN = ['.btn', '.btn-primary', '.btn-secondary', '.btn-danger', '.btn-ghost'];
  var ANY_BTN = BTN.join(',');
  var SUBMIT_BTN = BTN.map(function (b) { return '[type="submit"]' + b; }).join(',');
  var WORKING_BTN = BTN.map(function (b) { return b + '[data-working]'; }).join(',');

  function requestButton(e) {
    var d = e.detail || {}, el = d.elt;
    if (!el || !el.matches) return null;
    if (el.matches(ANY_BTN)) return el;
    var sub = d.requestConfig && d.requestConfig.triggeringEvent && d.requestConfig.triggeringEvent.submitter;
    if (sub && sub.matches && sub.matches(ANY_BTN)) return sub;
    return el.tagName === 'FORM' ? el.querySelector(SUBMIT_BTN) : null;
  }
  document.addEventListener('htmx:beforeRequest', function (e) { working(requestButton(e), true); });
  document.addEventListener('htmx:afterRequest', function (e) { working(requestButton(e), false); });
  // A button that is working can't be pressed again, even by keyboard.
  document.addEventListener('click', function (e) {
    var b = e.target && e.target.closest && e.target.closest(WORKING_BTN);
    if (b) { e.preventDefault(); e.stopPropagation(); }
  }, true);
})();

/**
 * Asking at the button (Chronicle.askHere, Chronicle.askName).
 *
 * Chronicle never uses the browser's own confirm or prompt pop-ups. A loss
 * that can be undone doesn't ask at all (Chronicle.holdForUndo); one that
 * can't asks here: a small card grows out of the button that was pressed,
 * says what goes, and offers Keep (focused, so Enter never destroys) and a
 * red button naming the loss. askName is the same card with a field, for
 * anything that needs a name or a link.
 *
 *   Chronicle.askHere(button, {
 *     ask: 'Delete “Saltreach”?',     // the question
 *     detail: 'This can’t be undone.',  // what goes, plain text, optional
 *     yes: 'Delete the calendar',      // the button that acts
 *     danger: true,                    // red (default); false for a plain go-ahead
 *     onYes: function () { ... },
 *     onKeep: function () { ... }      // optional
 *   });
 *   Chronicle.askName(button, {
 *     ask: 'Name this filter', value: '', placeholder: 'Filter name',
 *     yes: 'Save', type: 'text',       // 'url' for a link
 *     onSave: function (value) { ... } // only with a non-empty value
 *   });
 *   Chronicle.askHere.close();         // put away any open card (Keep)
 *
 * Escape, a press outside, or scrolling the page away means Keep. Only one
 * card is out at a time, and focus goes back to the button when it closes.
 */
(function () {
  'use strict';

  var C = (window.Chronicle = window.Chronicle || {});
  var cur = null;

  function reduced() {
    return C.reducedMotion ? C.reducedMotion() : false;
  }

  // place puts the card under the button, or over it when there is no room
  // below, lined up with whichever edge keeps it on screen. It grows from
  // the corner nearest the button.
  function place(card, anchor) {
    var vw = document.documentElement.clientWidth, vh = window.innerHeight;
    var w = card.offsetWidth, h = card.offsetHeight, gap = 6;
    // With no button to hang from (or one that is off screen), the card sits
    // at the middle of the window's upper third.
    var r = anchor ? anchor.getBoundingClientRect() : null;
    if (!r || r.bottom < 0 || r.top > vh || (r.width === 0 && r.height === 0)) {
      card.style.top = Math.round(Math.max(8, vh / 3 - h / 2)) + 'px';
      card.style.left = Math.round(Math.max(8, (vw - w) / 2)) + 'px';
      card.style.transformOrigin = 'center';
      return;
    }
    var below = r.bottom + gap + h <= vh - 8 || r.top - gap - h < 8;
    var top = below ? r.bottom + gap : r.top - gap - h;
    var left = r.right - w;
    if (left < 8) left = Math.min(r.left, vw - w - 8);
    left = Math.max(8, left);
    // A tall button can leave no room either side: keep the card on screen.
    card.style.top = Math.round(Math.max(8, Math.min(top, vh - h - 8))) + 'px';
    card.style.left = Math.round(left) + 'px';
    var fromRight = left + w - r.right < 24;
    card.style.transformOrigin = (below ? 'top ' : 'bottom ') + (fromRight ? 'right' : 'left');
  }

  function close(acted) {
    var st = cur;
    if (!st) return;
    cur = null;
    document.removeEventListener('pointerdown', st.outside, true);
    document.removeEventListener('keydown', st.key, true);
    window.removeEventListener('scroll', st.away, true);
    window.removeEventListener('resize', st.away);
    var card = st.card;
    card.classList.remove('is-on');
    var gone = function () { if (card.parentNode) card.parentNode.removeChild(card); };
    if (reduced()) gone(); else setTimeout(gone, 160);
    if (st.anchor && st.anchor.isConnected) st.anchor.focus({ preventScroll: true });
    if (!acted && st.onKeep) st.onKeep();
  }

  function open(anchor, o, field) {
    close(false);
    var card = document.createElement('div');
    card.className = 'ask-here';
    card.setAttribute('role', 'alertdialog');
    card.setAttribute('aria-modal', 'false');
    var id = 'ask-here-' + Date.now();
    card.setAttribute('aria-labelledby', id);

    var q = document.createElement('p');
    q.className = 'ask-here-q';
    var b = document.createElement('b');
    b.id = id;
    b.textContent = o.ask || (field ? 'Name' : 'Are you sure?');
    q.appendChild(b);
    if (o.detail) {
      var d = document.createElement('span');
      d.textContent = o.detail;
      q.appendChild(d);
    }
    card.appendChild(q);

    var input = null;
    if (field) {
      input = document.createElement('input');
      input.className = 'ask-here-in';
      input.type = o.type === 'url' ? 'url' : 'text';
      input.value = o.value || '';
      input.placeholder = o.placeholder || '';
      input.setAttribute('aria-labelledby', id);
      input.autocomplete = 'off';
      card.appendChild(input);
    }

    var row = document.createElement('div');
    row.className = 'ask-here-row';
    var keep = document.createElement('button');
    keep.type = 'button';
    keep.className = 'btn-secondary btn-sm';
    keep.textContent = field ? 'Cancel' : (o.keep || 'Keep');
    var yes = document.createElement('button');
    yes.type = 'button';
    yes.className = (field || o.danger === false ? 'btn-primary' : 'btn-danger') + ' btn-sm';
    yes.textContent = o.yes || (field ? 'Save' : 'Yes');
    row.appendChild(keep);
    row.appendChild(yes);
    card.appendChild(row);

    var st = cur = { card: card, anchor: anchor, onKeep: o.onKeep || null };
    function act() {
      var v = null;
      if (input) {
        v = input.value.trim();
        if (!v) { input.focus(); return; }
      }
      close(true);
      if (field) { if (o.onSave) o.onSave(v); }
      else if (o.onYes) o.onYes();
    }
    keep.addEventListener('click', function () { close(false); });
    yes.addEventListener('click', act);
    st.outside = function (e) { if (!card.contains(e.target) && !(anchor && anchor.contains(e.target))) close(false); };
    st.key = function (e) {
      if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); close(false); return; }
      if (e.key === 'Enter' && input && e.target === input) { e.preventDefault(); act(); return; }
      // Tab stays inside the card while it is out.
      if (e.key === 'Tab' && card.contains(document.activeElement)) {
        var f = card.querySelectorAll('input,button');
        var first = f[0], last = f[f.length - 1];
        if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
        else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
      }
    };
    // The card only makes sense beside its button; moving the page away keeps.
    // While its name field is being typed in it follows the button instead:
    // a phone's keyboard opening resizes and scrolls the page, and that must
    // not throw the half-typed name away.
    st.away = function (e) {
      if (e && e.target && e.target.nodeType && card.contains(e.target)) return;
      if (input && document.activeElement === input) { place(card, anchor); return; }
      close(false);
    };

    (C.layerHost ? C.layerHost() : document.body).appendChild(card);
    place(card, anchor);
    void card.offsetWidth;
    card.classList.add('is-on');
    (input || keep).focus({ preventScroll: true });
    if (input) input.select();
    // Listeners go on after this press has finished, so it can't close the card.
    setTimeout(function () {
      if (cur !== st) return;
      document.addEventListener('pointerdown', st.outside, true);
      window.addEventListener('scroll', st.away, true);
      window.addEventListener('resize', st.away);
    }, 0);
    document.addEventListener('keydown', st.key, true);
    return function () { if (cur === st) close(false); };
  }

  C.askHere = function (anchor, o) { return open(anchor || pressed(), o || {}, false); };
  C.askHere.close = function () { close(false); };
  C.askHere.isOpen = function () { return !!cur; };
  C.askName = function (anchor, o) { return open(anchor || pressed(), o || {}, true); };
  // The control pressed last, for callers that have no button to hand.
  // Safari doesn't focus a pressed button, so focus alone can't say.
  var lastPressed = null;
  document.addEventListener('pointerdown', function (e) {
    lastPressed = e.target && e.target.closest ? e.target.closest('button,a,[role="button"],input,select,label') : null;
  }, true);
  function pressed() {
    var f = document.activeElement;
    if (f && f !== document.body && !(cur && cur.card.contains(f))) return f;
    return lastPressed && lastPressed.isConnected ? lastPressed : null;
  }

  // askFirst is askHere for code that waits on the answer: resolves true on
  // the go-ahead, false on Keep. With no anchor it asks at the control just
  // pressed.
  C.askFirst = function (anchor, o) {
    o = o || {};
    var at = anchor || pressed();
    return new Promise(function (resolve) {
      open(at, {
        ask: o.ask, detail: o.detail, yes: o.yes, keep: o.keep, danger: o.danger,
        onYes: function () { resolve(true); },
        onKeep: function () { resolve(false); }
      }, false);
    });
  };
})();
