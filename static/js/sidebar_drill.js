/**
 * sidebar_drill.js -- the category drill panel (nav.templ's .nav-drill)
 *
 * Clicking a category row slides a panel over the categories area only
 * (transform on .nav-drill; .nav-top above is never touched). In the phone
 * drawer it takes the list's place in the sidebar's one scroll. The panel's
 * own content comes from GET /campaigns/:id/sidebar/drill/:slug
 * (SidebarDrillPanel), fetched with htmx.ajax so its hx-get search box and
 * lazy-loaded tree keep working exactly as the fragment declares them.
 *
 * While it is open, everything above the categories stands aside as a strip
 * of icons (input.css), and this file shows an icon's name on pointing,
 * focusing or holding it. It also runs the panel's search and order icons.
 *
 * A full page load on a category's own page (or a sub-category's) already
 * has the panel open and filled — NavActiveDrillSlug, rendered server-side
 * — so this only has to handle opening, switching straight from one
 * category to another, and closing. Closing (or never opening) puts the
 * panel out of the tab order and hidden from assistive tech via `inert`,
 * the same way the drawer already does.
 */
(function () {
  'use strict';

  var lastOpener = null;

  function panel() { return document.getElementById('sidebar-drill'); }

  function cssEscape(s) {
    return window.CSS && CSS.escape ? CSS.escape(s) : String(s).replace(/["\\]/g, '\\$&');
  }

  function isOpen(p) { return !!p && p.classList.contains('is-open'); }

  /** The category button a freshly-opened-by-the-server panel belongs to:
   *  whichever row (a category itself, or one sitting under a current
   *  sub-category) the server already marked current — so Back, on a page
   *  never clicked into from this session, still returns focus somewhere
   *  sensible. */
  function initialOpener() {
    var direct = document.querySelector('#sidebar-nav-list [data-drill-open][aria-current="page"]');
    if (direct) return direct;
    var curSub = document.querySelector('#sidebar-nav-list .nav-row.nav-sub[aria-current="page"]');
    var rw = curSub && curSub.closest('.nav-rw');
    return (rw && rw.querySelector('[data-drill-open]')) || null;
  }

  /** The category button a sidebar row key belongs to: itself, when the row
   *  IS a category button, else its parent category's button when it is one
   *  of that category's sub-category rows. */
  function openerForKey(key) {
    var row = key && document.querySelector('#sidebar-nav-list [data-nav-key="' + cssEscape(key) + '"]');
    if (!row) return null;
    if (row.hasAttribute('data-drill-open')) return row;
    var rw = row.closest('.nav-rw');
    return rw ? rw.querySelector('[data-drill-open]') : null;
  }

  // In the phone drawer the sidebar is the one scroller (phone_shell.css,
  // whose scroll-padding clears the brand row and foot): an opened panel
  // starts in view, and so does the row Back returns to.
  function reveal(el, top) {
    var sb = document.getElementById('sidebar');
    if (!el || !sb || getComputedStyle(sb).overflowY === 'visible') return;
    if (!top) el.scrollIntoView({ block: 'nearest' });
    else if (el.getBoundingClientRect().top < sb.getBoundingClientRect().top + parseFloat(getComputedStyle(sb).scrollPaddingTop)) el.scrollIntoView();
  }

  function setInert(p, on) {
    if (!p) return;
    if (on) p.setAttribute('inert', ''); else p.removeAttribute('inert');
  }

  /** Opens the panel to url, or — already open — just swaps its content, so
   *  clicking a second category never plays a close-then-open. */
  function openDrill(url, opener) {
    var p = panel();
    if (!p || !url) return;
    lastOpener = opener || lastOpener;
    setInert(p, false);
    if (!isOpen(p)) stripIn();
    p.classList.add('is-open');
    reveal(p.parentElement, true);
    if (window.htmx && htmx.ajax) {
      htmx.ajax('GET', url, { target: '#sidebar-cat-content', swap: 'innerHTML' });
    }
  }

  // The sidebar's ring (sidebar_nav.js) follows the panel: onto its header
  // while it is open, back to the current page's row once it closes.
  function announce() { document.dispatchEvent(new CustomEvent('chronicle:drill')); }

  function closeDrill() {
    var p = panel();
    if (!isOpen(p)) return;
    p.classList.remove('is-open');
    setInert(p, true);
    if (lastOpener && lastOpener.isConnected) {
      lastOpener.focus({ preventScroll: true });
      reveal(lastOpener);
    }
    lastOpener = null;
    announce();
  }

  // --- The strip of icons ------------------------------------------------------
  // While a category is open, everything above it is a strip of icons down the
  // side (input.css, "The strip"). The rows are the same rows, so their menus,
  // pins and current mark need nothing here but a name to show.

  function stripIn() {
    var sb = document.getElementById('sidebar');
    if (!sb) return;
    sb.classList.add('nav-strip-in');
    setTimeout(function () { sb.classList.remove('nav-strip-in'); }, 400);
  }

  var name = null, nameTimer = 0;
  function hideName() { clearTimeout(nameTimer); if (name) name.hidden = true; }
  function showName(row, wait) {
    clearTimeout(nameTimer);
    // Moving along the strip, the next name is there at once.
    nameTimer = setTimeout(function () {
      var lb = row.querySelector('.nav-lb');
      var sb = document.getElementById('sidebar');
      if (!lb || !sb || !row.isConnected) return;
      if (!name || !sb.contains(name)) {
        name = document.createElement('span');
        name.className = 'nav-strip-name';
        name.setAttribute('aria-hidden', 'true');
        sb.appendChild(name);
      }
      var r = row.getBoundingClientRect(), s = sb.getBoundingClientRect();
      name.textContent = lb.textContent;
      name.style.left = Math.round(r.right - s.left + 8) + 'px';
      name.style.top = Math.round(r.top - s.top + r.height / 2) + 'px';
      name.hidden = false;
    }, name && !name.hidden ? 0 : wait);
  }
  function stripRow(t) {
    var row = t && t.closest && t.closest('#sidebar .nav-top .nav-row, #sidebar .nav-manage .nav-row, #sidebar .site-admin-row .nav-row');
    return row && isOpen(panel()) && !row.closest('.sidebar-collapsed') && !document.body.classList.contains('nav-editing') ? row : null;
  }
  document.addEventListener('pointerover', function (e) {
    var row = stripRow(e.target);
    if (row) showName(row, e.pointerType === 'mouse' ? 120 : 200); else hideName();
  });
  document.addEventListener('focusin', function (e) {
    var row = stripRow(e.target);
    if (row && row.matches(':focus-visible')) showName(row, 0); else hideName();
  });
  ['pointerup', 'pointercancel', 'click', 'wheel'].forEach(function (t) { document.addEventListener(t, hideName, { passive: true, capture: true }); });

  // --- The panel's own tools ----------------------------------------------------

  // The search box waits behind its icon and closes empty, never on a search
  // still filtering the list.
  function openSearch(on) {
    var box = document.getElementById('nav-drill-search'), btn = document.querySelector('[data-drill-search]');
    if (!box || !btn) return;
    var input = box.querySelector('input');
    box.hidden = !on;
    btn.setAttribute('aria-expanded', String(on));
    if (on) { input.focus(); return; }
    if (input.value) { input.value = ''; input.dispatchEvent(new Event('search', { bubbles: true })); }
    btn.focus({ preventScroll: true });
  }

  /** The tree arrives with its order picker; it belongs beside the name. */
  function settleTree(results) {
    var slot = document.querySelector('[data-drill-order]'), order = results.querySelector('.tree-order');
    if (slot && order) { slot.textContent = ''; slot.appendChild(order); }
  }

  // Opened deep in a long category, the menu starts at the page being read.
  document.addEventListener('chronicle:sidebar-tree', function () {
    var box = document.getElementById('sidebar-cat-content'), row = box && box.querySelector('.tree-row[aria-current="page"]');
    var head = box && box.querySelector('.nav-drill-top');
    // Once for each panel: a redraw after a move or a rename keeps the place.
    if (!row || !row.offsetParent || !head || head.hasAttribute('data-settled')) return;
    head.setAttribute('data-settled', '');
    var r = row.getBoundingClientRect(), b = box.getBoundingClientRect();
    if (r.top < b.top + head.offsetHeight || r.bottom > b.bottom) box.scrollTop += r.top - b.top - b.height / 2;
  });

  // --- Wiring ----------------------------------------------------------------

  document.addEventListener('click', function (e) {
    var t = e.target;
    if (!t || !t.closest) return;
    var opener = t.closest('[data-drill-open]');
    if (opener) {
      e.preventDefault();
      var url = opener.getAttribute('data-drill-open');
      if (url) openDrill(url, opener);
      return;
    }
    if (t.closest('[data-drill-back]')) {
      e.preventDefault();
      closeDrill();
      return;
    }
    var find = t.closest('[data-drill-search]');
    if (find) openSearch(find.getAttribute('aria-expanded') !== 'true');
  });

  document.addEventListener('keydown', function (e) {
    if (e.key !== 'Escape') return;
    var p = panel();
    if (isOpen(p) && p.contains(document.activeElement)) closeDrill();
  });

  // In the search box Escape puts the search away, and nothing behind it: a
  // phone's drawer would close too.
  document.addEventListener('keydown', function (e) {
    if (e.key !== 'Escape' || !e.target.closest || !e.target.closest('#nav-drill-search')) return;
    e.preventDefault();
    e.stopPropagation();
    openSearch(false);
  }, true);

  // Focus lands on Back once the fetched panel has actually settled in.
  document.addEventListener('htmx:afterSwap', function (e) {
    var target = e.detail && e.detail.target;
    if (target && target.id === 'sidebar-cat-results') settleTree(target);
    if (!target || target.id !== 'sidebar-cat-content') return;
    var p = panel();
    if (!isOpen(p)) return;
    var back = target.querySelector('[data-drill-back]');
    if (back) back.focus({ preventScroll: true });
    announce();
  });

  // Boosted navigation never re-renders the sidebar (only #main-content), so
  // an open panel stays as it was through in-category browsing; leaving the
  // category entirely (Dashboard, a different category's own page, Manage…)
  // closes it rather than leaving it open over whatever is now current.
  document.addEventListener('htmx:afterSettle', function (e) {
    var target = e.detail && e.detail.target;
    if (!target || target.id !== 'main-content') return;
    var p = panel();
    if (!isOpen(p)) return;
    var marker = document.querySelector('#main-content [data-nav-current]');
    var key = marker ? marker.getAttribute('data-nav-current') || '' : '';
    var rowOpener = openerForKey(key);
    if (!rowOpener || rowOpener !== lastOpener) closeDrill();
  });

  // The hover peek (sidebar_cat_peek.js) loads the first time a mouse reaches a
  // category, so it costs nothing on pages where nobody points at one.
  var peekLoading = false;
  document.addEventListener('pointerover', function (e) {
    if (peekLoading || e.pointerType !== 'mouse' || !e.target.closest || !e.target.closest('#sidebar-nav-list [data-nav-peek]')) return;
    peekLoading = true;
    var src = document.getElementById('chronicle-nav-peek-src'), url = (src && src.getAttribute('data-src')) || '';
    if (!/^\/static\/js\/sidebar_cat_peek\.js(\?v=[A-Za-z0-9._-]+)?$/.test(url)) return;
    var sc = document.createElement('script');
    sc.src = url;
    document.head.appendChild(sc);
  });

  // Arranging the menu needs the whole of it in view.
  window.addEventListener('chronicle:nav-editing', function (e) { if (e.detail) closeDrill(); });

  function init() {
    var p = panel();
    if (!p) return;
    if (isOpen(p)) lastOpener = initialOpener();
    else setInert(p, true);
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();

  // Back and Forward restore a whole new sidebar; its own inert state is
  // whatever the restored HTML says, so just re-read it.
  document.addEventListener('htmx:historyRestore', init);
})();
