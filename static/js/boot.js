/**
 * boot.js -- Chronicle Widget Auto-Mounter
 *
 * Scans the DOM for `data-widget` elements and mounts registered widget
 * implementations (Chronicle.register(name, { init, destroy })), e.g.:
 *   <div data-widget="editor" data-endpoint="..." data-editable="true"></div>
 *
 * Re-mounts new widgets after HTMX swaps via the htmx:afterSettle event.
 */
(function () {
  'use strict';

  // Global namespace for Chronicle's widget system.
  window.Chronicle = window.Chronicle || {};

  // Registry of widget implementations keyed by name.
  var widgets = {};

  // WeakMap tracking mounted widget instances to prevent double-init
  // and enable cleanup on destroy.
  var mounted = new WeakMap();
  // The same elements as a Set, because a WeakMap can't be listed: Back and
  // Forward replace the page without a beforeSwap, so the widgets they
  // removed are found here and destroyed.
  var mountedEls = new Set();

  /**
   * Register a widget implementation.
   *
   * @param {string} name - Widget name (matches data-widget attribute).
   * @param {Object} impl - Implementation with init(el, config) and optional destroy(el).
   */
  Chronicle.register = function (name, impl) {
    if (!name || !impl || typeof impl.init !== 'function') {
      console.error('[Chronicle] Invalid widget registration:', name);
      return;
    }
    widgets[name] = impl;

    // If DOM is already loaded, mount any existing elements for this widget.
    if (document.readyState !== 'loading') {
      mountWidgets(document, name);
    }
  };

  // Widget names we have already complained about, so a page carrying twenty
  // mounts of one dead widget logs one line, not twenty.
  var warnedUnmatched = {};

  // --- On-sight widget scripts (ADR-063) ---
  // The layout lists, per widget name, the scripts that implement it
  // (#chronicle-widget-scripts). A mount whose widget is not registered
  // fetches them, and register() then mounts it, so a feature's code is only
  // downloaded on pages that show it. The scripts are created here rather
  // than swapped in, which is why htmx's allowScriptTags=false leaves them be.
  var widgetScripts = null;
  var requestedScripts = {};
  // Only Chronicle's own static files and the campaign's installed game system
  // may be loaded this way, whatever the list says: a same-origin path with an
  // optional ?v= version.
  var WIDGET_SCRIPT_URL = /^\/(static\/[A-Za-z0-9_.\-\/]+|campaigns\/[A-Za-z0-9\-]+\/systems\/[A-Za-z0-9_\-]+\/widgets\/[A-Za-z0-9_\-]+)\.js(\?v=[A-Za-z0-9._\-+%]+)?$/;
  var requestedWidgets = {};

  function readList(id) {
    var el = document.getElementById(id);
    if (!el) return {};
    try {
      return JSON.parse(el.textContent) || {};
    } catch (err) {
      console.error('[Chronicle] Unreadable widget script list:', err);
      return {};
    }
  }

  function listFor(lists, name) {
    var list = Object.prototype.hasOwnProperty.call(lists, name) ? lists[name] : null;
    return Array.isArray(list) && list.length ? list : null;
  }

  function widgetScriptList(name) {
    if (widgetScripts === null) widgetScripts = readList('chronicle-widget-scripts');
    return listFor(widgetScripts, name);
  }

  function appendWidgetScript(name, url, isLast) {
    if (!WIDGET_SCRIPT_URL.test(url) || url.indexOf('..') !== -1) {
      console.warn('[Chronicle] Refused widget script ' + url + ' for data-widget="' +
        name + '" — not a Chronicle static path.');
      return Promise.resolve();
    }
    if (Chronicle.embed && url.indexOf('/campaigns/') === 0) return runGrantScript(name, url, isLast);
    var settle, settled = new Promise(function (resolve) { settle = resolve; });
    var s = document.createElement('script');
    s.src = url;
    // Inserted scripts run in arrival order unless async is off; off keeps
    // helpers ahead of the script that registers the widget.
    s.async = false;
    s.onerror = function () {
      console.warn('[Chronicle] Could not load ' + url + ' for data-widget="' +
        name + '" — this mount will stay empty.');
      // Forgotten, so the next mount of a widget that needs it asks again.
      delete requestedScripts[url];
      Object.keys(requestedWidgets).forEach(function (w) {
        if ((widgetScriptList(w) || []).indexOf(url) !== -1) delete requestedWidgets[w];
      });
      settle();
    };
    s.onload = function () {
      if (isLast && !widgets[name]) {
        console.warn('[Chronicle] ' + url + ' loaded but did not register ' +
          'data-widget="' + name + '" — check its Chronicle.register name.');
      }
      settle();
    };
    document.head.appendChild(s);
    return settled;
  }

  // In an outside app's frame a script tag can't show the grant the game
  // system's scripts sit behind, so each is fetched with it and run in place,
  // one after another to keep the order the list gives.
  var grantScripts = Promise.resolve();
  function runGrantScript(name, url, isLast) {
    var text = Chronicle.apiFetch(url, { headers: { Accept: 'application/javascript' } }).then(function (r) {
      if (!r.ok) throw new Error('status ' + r.status);
      return r.text();
    });
    // The queue below reports a failure; this only keeps it from being
    // reported as unhandled while an earlier script is still on its way.
    text.catch(function () {});
    grantScripts = grantScripts.then(function () { return text; }).then(function (js) {
      var s = document.createElement('script');
      s.textContent = js + '\n//# sourceURL=' + url;
      document.head.appendChild(s);
      if (isLast && !widgets[name]) console.warn('[Chronicle] ' + url + ' loaded but did not register data-widget="' + name + '".');
    }).catch(function (err) {
      console.warn('[Chronicle] Could not load ' + url + ' for data-widget="' + name + '".', err);
      delete requestedScripts[url];
      delete requestedWidgets[name];
    });
    return grantScripts;
  }

  /**
   * Load one of the game system's scripts by its address, for a widget that
   * brings in another only when it is needed. Works on the site and in an
   * outside app's frame, and resolves once it has run or failed.
   */
  Chronicle.loadScript = function (url) {
    if (!requestedScripts[url]) requestedScripts[url] = appendWidgetScript('', url, false);
    return requestedScripts[url];
  };

  /**
   * Add a game system's script lists to a page that was served before its
   * campaign was known (an outside app's frame).
   *
   * @param {{every: string[], onSight: Object, with: Object}} lists
   * @returns {Promise} resolves once the scripts every page loads have run.
   */
  Chronicle.addWidgetScripts = function (lists) {
    if (widgetScripts === null) widgetScripts = readList('chronicle-widget-scripts');
    if (widgetExtras === null) widgetExtras = readList('chronicle-widget-extras');
    Object.keys(lists.onSight || {}).forEach(function (n) { if (!listFor(widgetScripts, n)) widgetScripts[n] = lists.onSight[n]; });
    Object.keys(lists.with || {}).forEach(function (n) { widgetExtras[n] = (listFor(widgetExtras, n) || []).concat(lists.with[n]); });
    return Promise.all((lists.every || []).map(function (url) { return Chronicle.loadScript(url); }));
  };

  /**
   * Fetch the scripts the layout lists for a widget, once per page.
   *
   * @param {string} name - Widget name (data-widget value).
   * @returns {boolean} true when the widget is listed (its scripts are
   *   loading or loaded), false when nothing is known about it.
   */
  function loadWidgetScripts(name) {
    if (requestedWidgets[name]) return true;
    var list = widgetScriptList(name);
    if (!list) return false;
    requestedWidgets[name] = true;
    for (var i = 0; i < list.length; i++) {
      if (requestedScripts[list[i]]) continue;
      requestedScripts[list[i]] = appendWidgetScript(name, list[i], i === list.length - 1);
    }
    return true;
  }

  // True while a registered widget has listed scripts that were not asked for
  // on its own behalf, or are still on their way for a mount that waits.
  var borrowing = new WeakSet(), waiting = {};
  function borrowed(name) {
    if (waiting[name]) return true;
    if (requestedWidgets[name]) return false;
    var missing = (widgetScriptList(name) || []).some(function (url) { return !requestedScripts[url]; });
    if (!missing) return false;
    waiting[name] = true;
    Chronicle.widgetReady(name).then(function () { delete waiting[name]; });
    return true;
  }

  // For code that borrows another widget's scripts: resolves once they have
  // loaded or failed, at once when nothing lists them. It never rejects.
  Chronicle.widgetReady = function (name) {
    loadWidgetScripts(name);
    return Promise.all((widgetScriptList(name) || []).map(function (url) { return requestedScripts[url]; }));
  };

  // Ask for the page's on-sight scripts now, while the rest of the page's own
  // still run. They must run after those, so they are only fetched here;
  // mounting adds them.
  if (document.readyState === 'interactive') {
    var asked = {};
    document.querySelectorAll('[data-widget]').forEach(function (el) {
      (widgetScriptList(el.getAttribute('data-widget')) || []).forEach(function (url) {
        if (asked[url] || !WIDGET_SCRIPT_URL.test(url) || url.indexOf('..') !== -1) return;
        asked[url] = true;
        var l = document.createElement('link');
        l.rel = 'preload';
        l.as = 'script';
        l.href = url;
        document.head.appendChild(l);
      });
    });
  }

  // A game system's widget can add to one of Chronicle's (a check on the AI
  // review, a panel in the encounter builder). It loads when that widget
  // appears, and widgetExtras(name) resolves once it has loaded or failed, for
  // a widget that has to ask it something. It never rejects.
  var widgetExtras = null;
  Chronicle.widgetExtras = function (name) {
    if (widgetExtras === null) widgetExtras = readList('chronicle-widget-extras');
    var waits = [];
    (listFor(widgetExtras, name) || []).forEach(function (extra) {
      if (!widgets[extra]) loadWidgetScripts(extra);
      (widgetScriptList(extra) || []).forEach(function (url) { waits.push(requestedScripts[url]); });
    });
    return Promise.all(waits);
  };

  // --- Thrown dice on first use (ADR-063) ---
  // A stub until its first call loads dice.js (#chronicle-dice-src), which
  // replaces it. A load fails after 10 s; a stop() before then still stops
  // the rolls asked for.
  var diceLoading = null, diceStops = 0;
  function viaDice(fn) {
    return function () {
      var args = arguments, at = diceStops;
      diceLoading = diceLoading || new Promise(function (resolve, reject) {
        var src = document.getElementById('chronicle-dice-src'), url = src && src.getAttribute('data-src');
        var s = document.createElement('script');
        function fail() { if (s.onerror && Chronicle.dice === diceStub) diceLoading = null; s.onerror = null; reject(new Error('could not load dice.js')); }
        if (!WIDGET_SCRIPT_URL.test(url) || url.indexOf('..') !== -1) return fail();
        s.src = url;
        s.onload = function () { if (Chronicle.dice === diceStub) fail(); else resolve(); };
        s.onerror = fail;
        setTimeout(fail, 10000);
        document.head.appendChild(s);
      });
      return diceLoading.then(function () {
        var d = Chronicle.dice, r = d[fn].apply(d, args);
        if (diceStops !== at) d.stop();
        return r;
      });
    };
  }
  var diceStub = { roll: viaDice('roll'), catalogue: viaDice('catalogue'), stop: function () { diceStops++; } };
  if (!Chronicle.dice) Chronicle.dice = diceStub;

  // --- The token maker on first use ---
  // A stub until its first open loads token_maker.js (#chronicle-token-maker-src),
  // which replaces it. A [data-token-maker] control opens it for its page.
  var tmLoad = null, tmStub = { open: function (o) {
    return tmStub.ready().then(function (tm) { return tm.open(o); }, function () {
      if (Chronicle.notify) Chronicle.notify('The token maker could not be loaded. Try again.', 'error');
    });
  }, ready: function () {
    tmLoad = tmLoad || new Promise(function (resolve, reject) {
      var src = document.getElementById('chronicle-token-maker-src'), url = (src && src.getAttribute('data-src')) || '', s = document.createElement('script');
      function fail() { if (Chronicle.tokenMaker === tmStub) tmLoad = null; reject(); }
      if (!WIDGET_SCRIPT_URL.test(url) || url.indexOf('..') !== -1) return fail();
      s.src = url;
      s.onload = function () { if (Chronicle.tokenMaker === tmStub) fail(); else resolve(); };
      s.onerror = fail;
      document.head.appendChild(s);
    });
    return tmLoad.then(function () { return Chronicle.tokenMaker; });
  } };
  if (!Chronicle.tokenMaker) Chronicle.tokenMaker = tmStub;

  // --- The Hero stage on first use ---
  // It saves through the token maker, so its stub loads that first, then
  // hero_stage.js (the same template's data-stage), which replaces the stub.
  var hsLoad = null, hsStub = { open: function (o) {
    hsLoad = hsLoad || Chronicle.tokenMaker.ready().then(function () {
      return new Promise(function (resolve, reject) {
        var src = document.getElementById('chronicle-token-maker-src'), url = (src && src.getAttribute('data-stage')) || '', s = document.createElement('script');
        if (!WIDGET_SCRIPT_URL.test(url) || url.indexOf('..') !== -1) { reject(); return; }
        s.src = url;
        s.onload = function () { if (Chronicle.heroStage === hsStub) reject(); else resolve(); };
        s.onerror = reject;
        document.head.appendChild(s);
      });
    });
    hsLoad.catch(function () { hsLoad = null; });
    return hsLoad.then(function () { return Chronicle.heroStage.open(o); }, function () {
      if (o && o.from && o.from.removeAttribute) o.from.removeAttribute('aria-busy');
      if (Chronicle.notify) Chronicle.notify('The Hero stage could not be loaded. Try again.', 'error');
    });
  } };
  if (!Chronicle.heroStage) Chronicle.heroStage = hsStub;
  document.addEventListener('click', function (e) {
    var b = e.target.closest && e.target.closest('[data-token-maker], [data-hero-stage]'), d = b && b.dataset;
    if (!d) return;
    e.preventDefault();
    var o = { campaignId: d.campaignId, entityId: d.entityId, name: d.name, art: d.art, from: b, save: 'field' };
    if (b.hasAttribute('data-hero-stage')) {
      o.press = d.press || ''; o.subtitle = d.subtitle || ''; o.hero = d.hero === '1';
      // The stage's files may take a moment; the button says so until it opens.
      b.setAttribute('aria-busy', 'true');
      setTimeout(function () { b.removeAttribute('aria-busy'); }, 15000);
      Chronicle.heroStage.open(o);
    } else Chronicle.tokenMaker.open(o);
  });
  // After the Editor changed the page's picture the page was drawn again, so
  // the Editor opens once more on its Picture tab, where the person was.
  function reopenStage() {
    var id = '';
    try { id = sessionStorage.getItem('chronicle.heroStage.reopen') || ''; sessionStorage.removeItem('chronicle.heroStage.reopen'); } catch (e) { return; }
    if (!id) return;
    var b = Array.prototype.filter.call(document.querySelectorAll('[data-hero-stage]'), function (x) { return x.dataset.entityId === id; })[0];
    if (!b) return;
    var was = b.dataset.press;
    b.dataset.press = 'portrait';
    b.click();
    if (was === undefined) delete b.dataset.press; else b.dataset.press = was;
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', reopenStage); else reopenStage();

  /**
   * Report `data-widget` names that are mounted in the DOM but have no
   * registered implementation, once per name per page.
   *
   * mountElement() bails silently on an unknown name because registration
   * legitimately races the scan (a widget script that has not run yet mounts
   * itself on register()). Without this check a widget missing its
   * <script src> entirely looks identical to one that just hasn't registered
   * yet: an empty div, an empty console. Called only after the load has
   * settled, when "not yet" is no longer a live explanation.
   *
   * @param {Element|Document} root - Root element to scan.
   */
  function warnUnmatchedWidgets(root) {
    var elements = root.querySelectorAll('[data-widget]');
    for (var i = 0; i < elements.length; i++) {
      var name = elements[i].getAttribute('data-widget');
      // A listed widget reports its own failure when its scripts load, and one
      // not asked for yet is waiting to be shown (a closed card).
      if (!name || widgets[name] || warnedUnmatched[name] || widgetScriptList(name)) continue;
      warnedUnmatched[name] = true;
      console.warn(
        '[Chronicle] No implementation registered for data-widget="' + name +
        '" — this mount will stay empty. Its script is probably not loaded on ' +
        'this page (internal/templates/layouts/base.templ, the plugin ' +
        'body-script registry, or a plugin\'s Widgets in internal/app/routes.go).'
      );
    }
  }

  /**
   * Run the unmatched-widget scan once the current turn of script execution
   * has drained, so widgets that register after the mount pass (a deferred
   * script later in document order, an extension bundle) are counted as
   * present rather than reported as missing.
   *
   * @param {Element|Document} root - Root element to scan.
   */
  function scheduleUnmatchedWidgetScan(root) {
    setTimeout(function () {
      warnUnmatchedWidgets(root);
    }, 0);
  }

  /**
   * The first content a page sent with a widget's mount, or null when it sent
   * none. The server puts it inside the mount as an inert <template> (a
   * <script> would be stripped from a boosted swap). Reading it removes it, so
   * a widget takes the page's words once and then owns its own box.
   *
   * @param {Element} el - The widget's mount.
   * @returns {*} The parsed JSON the widget's endpoint would have answered.
   */
  Chronicle.firstPaint = function (el) {
    var t = el.querySelector(':scope > template[data-first-paint-data]');
    if (!t) return null;
    var data = null;
    try { data = JSON.parse(t.content.textContent); } catch (e) { data = null; }
    t.parentNode.removeChild(t);
    return data;
  };

  /**
   * A widget says its first content is on screen. A page that sent first
   * content with its widgets stays unseen until each has said so, so nothing
   * it shows then moves (see holdWhole).
   *
   * @param {Element} el - The widget's mount.
   */
  Chronicle.drawn = function (el) {
    el.setAttribute('data-drawn', '');
  };

  /**
   * Show a page that arrives whole once its widgets have drawn. CSS keeps a
   * [data-whole] frame unseen until data-whole-ready, with its own timed
   * release in case this never runs; here that is set as soon as every mount
   * the server filled has drawn, or after a short wait when one never does.
   * The frame keeps its room the whole time, so the reveal is a fade, not a
   * move.
   *
   * @param {Element|Document} root - Where to look for frames.
   */
  var WHOLE_WAIT = 1500;
  // A block that fills itself from the server the moment the page arrives
  // (hx-trigger="load") is as much a part of arriving whole as a widget the
  // server filled, so a frame waits for those too. Tracked from htmx's own
  // request events, so a block that is slow keeps its room unseen rather
  // than landing and pushing the page.
  var loadingBlocks = [];
  document.addEventListener('htmx:beforeRequest', function (event) {
    var elt = event.detail && event.detail.elt;
    if (elt && elt.closest && elt.closest('[data-whole]') && /(^|[\s,])load([\s,]|$)/.test(elt.getAttribute('hx-trigger') || '')) {
      loadingBlocks.push(elt);
    }
  });
  document.addEventListener('htmx:afterRequest', function (event) {
    var i = loadingBlocks.indexOf(event.detail && event.detail.elt);
    if (i !== -1) loadingBlocks.splice(i, 1);
  });
  function holdWhole(root) {
    if (!root || !root.querySelectorAll) return;
    var frames = root.querySelectorAll('[data-whole]');
    Array.prototype.forEach.call(frames, function (frame) {
      if (frame.hasAttribute('data-whole-ready')) return;
      var t0 = Date.now();
      (function check() {
        if (!frame.isConnected) return;
        var undrawn = Array.prototype.some.call(frame.querySelectorAll('[data-first-paint]'), function (m) {
          return !m.hasAttribute('data-drawn');
        });
        var waiting = undrawn || loadingBlocks.some(function (b) { return frame.contains(b); });
        if (!waiting || Date.now() - t0 > WHOLE_WAIT) {
          frame.setAttribute('data-whole-ready', '');
          return;
        }
        setTimeout(check, 16);
      })();
    });
  }

  /**
   * Mount all widget elements within a root element.
   * If widgetName is provided, only mount widgets of that type.
   *
   * @param {Element} root - Root element to scan.
   * @param {string} [widgetName] - Optional: only mount this widget type.
   */
  function mountWidgets(root, widgetName) {
    var selector = widgetName
      ? '[data-widget="' + widgetName + '"]'
      : '[data-widget]';

    var elements = root.querySelectorAll(selector);
    for (var i = 0; i < elements.length; i++) {
      mountElement(elements[i]);
    }
  }

  /**
   * Mount a single widget element.
   *
   * @param {Element} el - DOM element with data-widget attribute.
   * @param {boolean} [settled] - Its scripts were already waited for.
   */
  function mountElement(el, settled) {
    // Skip if already mounted.
    if (mounted.has(el)) {
      return;
    }

    var name = el.getAttribute('data-widget');
    var impl = widgets[name];
    Chronicle.widgetExtras(name);
    if (!impl) {
      // Widget not yet registered -- will be mounted when register() is
      // called, which its on-sight scripts do once they arrive.
      loadWidgetScripts(name);
      return;
    }
    // Another widget's list brought this one's main script without the rest
    // (a timeline borrows the calendar's dates): fetch the rest first. Where
    // everything is here already this waits for nothing.
    if (!settled && borrowed(name)) {
      if (borrowing.has(el)) return;
      borrowing.add(el);
      Chronicle.widgetReady(name).then(function () {
        borrowing.delete(el);
        if (el.isConnected !== false) mountElement(el, true);
      });
      return;
    }

    // Collect all data-* attributes as a config object.
    // data-endpoint="/foo" -> config.endpoint = "/foo"
    // data-auto-save="30" -> config.autoSave = "30"
    var config = {};
    for (var j = 0; j < el.attributes.length; j++) {
      var attr = el.attributes[j];
      if (attr.name.startsWith('data-') && attr.name !== 'data-widget') {
        var key = attr.name
          .slice(5) // Remove 'data-'
          .replace(/-([a-z])/g, function (_, c) {
            return c.toUpperCase();
          }); // kebab-case to camelCase
        config[key] = attr.value;
      }
    }

    // Parse boolean and numeric values.
    for (var k in config) {
      if (config[k] === 'true') config[k] = true;
      else if (config[k] === 'false') config[k] = false;
      else if (config[k] !== '' && !isNaN(Number(config[k])))
        config[k] = Number(config[k]);
    }

    try {
      impl.init(el, config);
      mounted.set(el, name);
      mountedEls.add(el);
    } catch (err) {
      console.error('[Chronicle] Failed to mount widget "' + name + '":', err);
    }
  }

  /**
   * Destroy a mounted widget and clean up.
   *
   * @param {Element} el - DOM element with a mounted widget.
   */
  function destroyElement(el) {
    var name = mounted.get(el);
    if (!name) return;

    var impl = widgets[name];
    if (impl && typeof impl.destroy === 'function') {
      try {
        impl.destroy(el);
      } catch (err) {
        console.error(
          '[Chronicle] Failed to destroy widget "' + name + '":',
          err
        );
      }
    }
    mounted.delete(el);
    mountedEls.delete(el);
  }

  // --- CSRF Integration ---
  // Automatically attach the CSRF token to all HTMX mutating requests.
  // The CSRF middleware uses __Host-chronicle_csrf over HTTPS (prevents
  // subdomain cookie injection) and falls back to chronicle_csrf over
  // plain HTTP (development).
  document.addEventListener('htmx:configRequest', function (evt) {
    var token = Chronicle.getCsrf();
    if (token) {
      evt.detail.headers['X-CSRF-Token'] = token;
    }
  });

  // --- Password re-confirmation retry ---
  // A guarded admin write answers 403 with HX-Trigger: reauth-required and the
  // password modal opens. The refused request is remembered so a confirmed
  // password re-sends it from the same element (same target, swap and form
  // values) instead of making the admin click again. Its hx-confirm question
  // was already answered, so the re-send skips it.
  var reauthPending = null;
  var reauthRetrying = null;
  Chronicle.isReauthResponse = function (xhr) {
    var t = xhr && xhr.getResponseHeader && xhr.getResponseHeader('HX-Trigger');
    return xhr && xhr.status === 403 && !!t && t.indexOf('reauth-required') !== -1;
  };
  document.addEventListener('htmx:responseError', function (evt) {
    var d = evt.detail;
    var elt = d.requestConfig && d.requestConfig.elt;
    if (Chronicle.isReauthResponse(d.xhr) && elt) {
      reauthPending = { verb: d.requestConfig.verb, path: d.requestConfig.path, elt: elt };
    }
  });
  document.addEventListener('htmx:confirm', function (evt) {
    if (reauthRetrying && evt.detail.elt === reauthRetrying) {
      reauthRetrying = null;
      evt.preventDefault();
      evt.detail.issueRequest(true);
    }
  });
  window.addEventListener('reauth-confirmed', function () {
    var p = reauthPending;
    reauthPending = null;
    if (!p || !p.elt.isConnected) return;
    reauthRetrying = p.elt;
    htmx.ajax(p.verb, p.path, { source: p.elt });
  });
  window.addEventListener('reauth-cancelled', function () { reauthPending = null; });

  // --- Lazy blocks with nothing for this viewer ---
  // A lazy block's fragment comes back empty when the plugin serving it has
  // nothing this viewer may see. A slot marked data-drop-if-empty then
  // removes its whole block (the nearest [data-block]), heading included,
  // rather than leave a heading over an empty card.
  document.addEventListener('htmx:afterSwap', function (evt) {
    var slot = evt.detail && evt.detail.target;
    if (!slot || !slot.hasAttribute || !slot.hasAttribute('data-drop-if-empty')) return;
    if (slot.textContent.trim() || slot.querySelector('img, svg, canvas, iframe')) return;
    var block = slot.closest('[data-block]');
    if (block) block.remove();
  });

  // --- HTMX Security Hardening ---
  // Restrict HTMX to same-origin requests only, preventing injected hx-get/hx-post
  // attributes from making cross-origin requests.
  htmx.config.selfRequestsOnly = true;
  // Do not execute <script> tags found in HTMX-swapped content.
  htmx.config.allowScriptTags = false;
  // Do not cache pages in localStorage (prevents sensitive data leakage on shared browsers).
  htmx.config.historyCacheSize = 0;
  // Disable eval()-based features (hx-on attribute expressions). Reduces XSS surface
  // independently of CSP, which still allows unsafe-eval for Alpine.js.
  htmx.config.allowEval = false;

  // --- HTMX Loading Indicator ---
  // Toggle body.is-loading to show/hide the global progress bar. Not htmx's
  // own htmx-request class: on body, htmx's ".htmx-request .htmx-indicator"
  // rule would light every inline spinner on the page during any request.
  // Each request is counted by its own XHR and ends on the XHR's loadend
  // (done, failed, aborted or timed out). htmx fires afterRequest on the
  // element that asked, and an element removed mid-request (a lazy block when
  // the page is swapped or refreshed) never lets it reach document, which
  // would leave the bar running until a reload. beforeSend, not beforeRequest, so a
  // request cancelled before it is sent is never counted.
  var activeRequests = new Set();
  document.addEventListener('htmx:beforeSend', function (event) {
    var xhr = event.detail && event.detail.xhr;
    if (!xhr || activeRequests.has(xhr)) return;
    activeRequests.add(xhr);
    document.body.classList.add('is-loading');
    xhr.addEventListener('loadend', function () {
      activeRequests.delete(xhr);
      if (activeRequests.size === 0) document.body.classList.remove('is-loading');
    });
  });

  // --- Form Validation Feedback ---
  // On invalid submit, show inline .field-error hints below invalid fields
  // and add .input-error class for red border styling.
  document.addEventListener('invalid', function (e) {
    var el = e.target;
    if (!el.classList.contains('input')) return;
    el.classList.add('input-error');
    // Remove existing hint if any.
    var next = el.nextElementSibling;
    if (next && next.classList.contains('field-error')) next.remove();
    // Insert validation message.
    if (el.validationMessage) {
      var hint = document.createElement('div');
      hint.className = 'field-error';
      hint.textContent = el.validationMessage;
      el.parentNode.insertBefore(hint, el.nextSibling);
    }
  }, true);
  // Clear error state on input.
  document.addEventListener('input', function (e) {
    var el = e.target;
    if (!el.classList.contains('input-error')) return;
    el.classList.remove('input-error');
    var next = el.nextElementSibling;
    if (next && next.classList.contains('field-error')) next.remove();
  }, true);

  // --- Lifecycle ---

  // The page as served and its elements then, before anything draws, for
  // page_live.js: kept here and as a swap of #main-content lands.
  function keepServed(m, html) { Chronicle.served = html; Chronicle.servedEls = [].slice.call(m.querySelectorAll('*')); }
  var servedMain = document.getElementById('main-content');
  if (servedMain) keepServed(servedMain, servedMain.outerHTML);

  // Mount all widgets on initial page load, then (once the load has settled)
  // report any mount whose implementation never showed up.
  document.addEventListener('DOMContentLoaded', function () {
    mountWidgets(document);
    holdWhole(document);
    scheduleUnmatchedWidgetScan(document);
  });

  // --- Button/nav press linger effect ---
  // Adds .btn-pressed on mousedown and removes it 300ms after mouseup,
  // so the click glow animation lingers instead of snapping back instantly.
  // Applies to .btn elements and .sidebar-nav-glow nav items.
  document.addEventListener('mousedown', function (e) {
    var btn = e.target.closest('.btn') || e.target.closest('.sidebar-nav-glow');
    if (!btn) return;
    btn.classList.add('btn-pressed');
    function onUp() {
      document.removeEventListener('mouseup', onUp);
      setTimeout(function () { btn.classList.remove('btn-pressed'); }, 300);
    }
    document.removeEventListener('mouseup', onUp);
    document.addEventListener('mouseup', onUp);
  });

  // Re-mount widgets after HTMX content swaps.
  // htmx:afterSettle fires after new content is settled in the DOM.
  // An outerHTML swap settles on the old, already-detached target, so its new
  // content is found from the live document instead; mounting there is safe
  // because already-mounted elements are skipped.
  document.addEventListener('htmx:afterSettle', function (event) {
    if (event.detail && event.detail.target) {
      var root = event.detail.target.isConnected === false ? document.body : event.detail.target;
      mountWidgets(root);
      holdWhole(root);
      scheduleUnmatchedWidgetScan(root);
    }
  });

  // Back and Forward fetch the page without a beforeSwap and cannot be
  // stopped, so one that brings another build's page reloads it in full; the
  // restored markup is hidden and left unmounted until the reload lands.
  var buildReload = false;
  document.addEventListener('htmx:historyCacheMissLoad', function (event) {
    // The page being left is replaced whole (abortRequestsIn, retire).
    var left = document.querySelector('[hx-history-elt],[data-hx-history-elt]') || document.body;
    abortRequestsIn(left);
    retire(left.children);
    if (!otherBuild(event.detail && event.detail.xhr)) return;
    buildReload = true;
    document.documentElement.style.visibility = 'hidden';
    window.location.reload();
  });
  // --- The page this one was reached from ---
  // A boosted link swaps the page in place, so document.referrer still names
  // the last page loaded in full, not the one the reader just left. htmx
  // pushes the new address before it swaps the page in, so the address
  // read just before the push is the page left; a page loaded in full has
  // the browser's referrer. null means "loaded in full".
  var cameFrom = null;
  document.addEventListener('htmx:beforeHistoryUpdate', function (event) {
    var h = event.detail && event.detail.history;
    if (h && h.type === 'push') cameFrom = location.href;
  });
  Chronicle.cameFrom = function () { return cameFrom === null ? document.referrer : cameFrom; };

  // Back and Forward fetch the page and swap in a whole new body without a
  // beforeSwap or an afterSettle, so the widgets of the page that was left
  // are destroyed here and the restored page's are mounted.
  document.addEventListener('htmx:historyRestore', function (event) {
    if (buildReload) return;
    // A page brought back by Back or Forward was not reached from the one
    // shown before it, so the restored widgets are told nothing (cameFrom).
    cameFrom = '';
    mountedEls.forEach(function (el) {
      if (!el.isConnected) destroyElement(el);
    });
    mountWidgets(document.body);
    holdWhole(document.body);
    scheduleUnmatchedWidgetScan(document.body);
    // The form of the page that was left is gone with it, and so is what it
    // had marked unsaved.
    dirtySources = {};
    restoreMainScroll(event.detail && event.detail.path);
  });

  // --- Where you were on the page ---
  // The page scrolls inside #main-content, not the window. A boosted link
  // would otherwise open the next page at the old offset (the swap's
  // show:window:top scrolls the body, which never moves), and Back, which
  // re-fetches (historyCacheSize is 0), would open at the top. So a new page
  // starts at the top, and each page's offset is remembered by its address
  // for Back. It is kept here rather than in history.state because htmx
  // rewrites that state right after beforeHistorySave. Only numbers are
  // stored, in this tab's sessionStorage.
  var SCROLL_KEY = 'chronicle-main-scroll';
  var SCROLL_MAX = 40;
  var scrollMem = null;
  function scrollStore() {
    if (scrollMem) return scrollMem;
    scrollMem = {};
    try { scrollMem = JSON.parse(sessionStorage.getItem(SCROLL_KEY)) || {}; } catch (e) { scrollMem = {}; }
    return scrollMem;
  }
  function rememberMainScroll(path) {
    var main = document.getElementById('main-content');
    if (!main || !path) return;
    var m = scrollStore();
    delete m[path];
    m[path] = Math.round(main.scrollTop);
    var keys = Object.keys(m);
    while (keys.length > SCROLL_MAX) delete m[keys.shift()];
    try { sessionStorage.setItem(SCROLL_KEY, JSON.stringify(m)); } catch (e) { /* the offset is only a convenience */ }
  }
  function restoreMainScroll(path) {
    var want = path && scrollStore()[path];
    if (!want) return;
    var main = document.getElementById('main-content');
    if (!main) return;
    // Late widgets can grow the page after the first try; a second try
    // follows them unless the person has already started scrolling.
    var touched = false;
    var stop = function () { touched = true; };
    ['wheel', 'touchstart', 'keydown', 'pointerdown'].forEach(function (n) { main.addEventListener(n, stop, { once: true, passive: true }); });
    requestAnimationFrame(function () {
      if (!touched) main.scrollTop = want;
      setTimeout(function () { if (!touched && main.isConnected) main.scrollTop = want; }, 400);
    });
  }
  var here = function () { return location.pathname + location.search; };
  document.addEventListener('htmx:beforeHistorySave', function (event) {
    rememberMainScroll((event.detail && event.detail.path) || here());
  });
  // A page that opts out of history saving never fires the event above.
  document.addEventListener('htmx:beforeRequest', function (event) {
    var d = event.detail || {}, cfg = d.requestConfig || {};
    if ((d.boosted || cfg.boosted) && (!cfg.verb || cfg.verb === 'get')) rememberMainScroll(here());
  });
  document.addEventListener('htmx:afterSwap', function (event) {
    var d = event.detail || {}, cfg = d.requestConfig || {};
    var main = document.getElementById('main-content');
    if (main && d.target === main && d.xhr) keepServed(main, d.xhr.responseText);
    if (!main || d.target !== main || !(d.boosted || cfg.boosted) || (cfg.verb && cfg.verb !== 'get')) return;
    main.scrollTop = 0;
  });

  // After a deploy, an open tab still runs the scripts it first loaded,
  // while a boosted link swaps in the new build's markup and CSS, and so does
  // a live refresh of the page (it targets #main-content, and the restart
  // drops its socket, whose reconnect fetches the page). New markup run by
  // old scripts leaves widgets on their loading state. When such a response
  // comes from a different build than this page's meta names, load it in
  // full instead, so its scripts match. It is checked on beforeOnLoad, ahead
  // of the live refresh's update in place (which stops the swap there), and
  // stopped before any later listener sees it.
  var pageBuild = (document.querySelector('meta[name="chronicle-build"]') || {}).content || '';
  function otherBuild(xhr) {
    var build = pageBuild && xhr && xhr.getResponseHeader('X-Chronicle-Build');
    return !!build && build !== pageBuild && xhr.status < 400;
  }
  document.addEventListener('htmx:beforeOnLoad', function (event) {
    var d = event.detail || {}, xhr = d.xhr, cfg = d.requestConfig || {};
    var main = document.getElementById('main-content');
    var whole = d.boosted || cfg.boosted || (main && d.target === main);
    if (!whole || (cfg.verb && cfg.verb !== 'get') || !otherBuild(xhr)) return;
    var url = (d.pathInfo && (d.pathInfo.responsePath || d.pathInfo.finalRequestPath || d.pathInfo.requestPath)) || xhr.responseURL;
    if (!url) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    window.location.assign(url);
  });

  // A link followed in place must answer with a page that has a
  // #main-content to take. A file, a bare view or a different frame would
  // swap in as an empty page, so those load in full instead.
  document.addEventListener('htmx:beforeSwap', function (event) {
    var d = event.detail || {}, xhr = d.xhr, cfg = d.requestConfig || {};
    if (!xhr || d.shouldSwap === false || !(d.boosted || cfg.boosted) || (cfg.verb && cfg.verb !== 'get')) return;
    var main = document.getElementById('main-content');
    if (!main || d.target !== main || xhr.status >= 400 || xhr.status === 204) return;
    var type = xhr.getResponseHeader('Content-Type') || '';
    var disp = xhr.getResponseHeader('Content-Disposition') || '';
    var whole = /text\/html/i.test(type) && !/attachment/i.test(disp) && /id=["']main-content["']/.test(xhr.responseText || '');
    if (whole) return;
    var url = (d.pathInfo && (d.pathInfo.responsePath || d.pathInfo.finalRequestPath || d.pathInfo.requestPath)) || xhr.responseURL;
    if (!url) return;
    d.shouldSwap = false;
    window.location.assign(url);
  });

  // Destroy widgets before HTMX removes content.
  // htmx:beforeSwap fires before old content is removed.
  // htmx fires beforeSwap for error and empty responses too, then leaves the
  // old content in place; only a swap that will happen may destroy it.
  document.addEventListener('htmx:beforeSwap', function (event) {
    if (event.detail && event.detail.target && event.detail.shouldSwap !== false) {
      var elements = event.detail.target.querySelectorAll('[data-widget]');
      for (var i = 0; i < elements.length; i++) {
        destroyElement(elements[i]);
      }
    }
  });

  // On window, so it runs after every document listener: one may still
  // cancel the swap (page_live.js drops a stale refresh), and the page then
  // shown must stay live.
  window.addEventListener('htmx:beforeSwap', function (event) {
    var d = event.detail;
    if (!d || !d.target || d.shouldSwap === false || !replacesContent(d)) return;
    abortRequestsIn(d.target);
    if (d.target.id === 'main-content') retire(d.target.children);
  });

  // Whether the swap removes what the target holds, rather than adding to it.
  function replacesContent(d) {
    var from = d.elt && d.elt.closest && d.elt.closest('[hx-swap],[data-hx-swap]');
    var spec = d.swapOverride || (from && (from.getAttribute('hx-swap') || from.getAttribute('data-hx-swap'))) || htmx.config.defaultSwapStyle;
    var style = String(spec).split(/\s+/)[0];
    return style === 'innerHTML' || style === 'outerHTML';
  }

  // A part that loads itself and answers after the reader left would be
  // swapped into the removed page and wired up there, and a "from:body"
  // trigger's listener on <body> then keeps that whole page alive. So reads
  // still in flight inside replaced content are aborted; saves are left to
  // finish, and so is a finished request, whose headers htmx still reads.
  function abortRequestsIn(root) {
    var all = Array.prototype.slice.call(root.querySelectorAll('[hx-get],[data-hx-get]'));
    if (root.matches && root.matches('[hx-get],[data-hx-get]')) all.push(root);
    for (var j = 0; j < all.length; j++) {
      var data = all[j]['htmx-internal-data'];
      if (data && data.xhr && data.xhr.readyState !== 4) htmx.trigger(all[j], 'htmx:abort');
    }
  }

  // An answer already in is wired up ~20ms later (htmx's settle), possibly
  // after its page was removed. htmx skips anything inside [hx-disable], so
  // a page being replaced whole is marked with it.
  function retire(children) {
    for (var i = 0; i < children.length; i++) children[i].setAttribute('hx-disable', '');
  }

  // --- Sidebar Active Link Highlighting (for hx-boost navigation) ---
  // When hx-boost swaps only #main-content, the sidebar is NOT re-rendered.
  // Active/inactive CSS classes on sidebar links must be updated client-side
  // after the URL changes. Uses longest-prefix-match to highlight the most
  // specific matching link.
  //
  // The active-only / inactive-only class tokens are read from #sidebar's
  // data-nav-active-classes / data-nav-inactive-classes attributes, which the
  // server populates from the SAME Go string constants used to build every nav
  // link's class list (sidebarNavActive / sidebarNavInactive in
  // layouts/app.templ) -- the single source of truth, so a hardcoded copy here
  // can't drift from a server-side class change. FALLBACK_* below only covers
  // a #sidebar missing the data attributes (e.g. very old cached HTML
  // mid-deploy) and must be kept in sync by hand if that path is ever
  // actually exercised.
  var FALLBACK_ACTIVE_CLASSES = ['sidebar-nav-active', 'text-sidebar-active', 'border-accent'];
  var FALLBACK_INACTIVE_CLASSES = ['text-sidebar-text', 'hover:text-sidebar-active'];

  var _navActiveClasses = null;
  var _navInactiveClasses = null;

  /**
   * Resolve (and cache) the active-only / inactive-only nav link class lists
   * from #sidebar's data attributes. Cached after first resolution since the
   * attributes never change for the life of the page (the sidebar itself is
   * never re-rendered by a boosted nav).
   *
   * @param {Element} sidebar - The #sidebar element.
   * @returns {{active: string[], inactive: string[]}}
   */
  function getNavClassVocabulary(sidebar) {
    if (!_navActiveClasses || !_navInactiveClasses) {
      var activeAttr = sidebar.getAttribute('data-nav-active-classes');
      var inactiveAttr = sidebar.getAttribute('data-nav-inactive-classes');
      _navActiveClasses = activeAttr ? activeAttr.split(/\s+/).filter(Boolean) : FALLBACK_ACTIVE_CLASSES;
      _navInactiveClasses = inactiveAttr ? inactiveAttr.split(/\s+/).filter(Boolean) : FALLBACK_INACTIVE_CLASSES;
    }
    return { active: _navActiveClasses, inactive: _navInactiveClasses };
  }

  /**
   * True if the element carries any class from the given vocabulary list. Used
   * to identify sidebar nav links from the parsed active/inactive vocabulary
   * rather than a hardcoded copy of the marker tokens.
   *
   * @param {Element} el
   * @param {string[]} classes
   * @returns {boolean}
   */
  function hasAnyClass(el, classes) {
    for (var i = 0; i < classes.length; i++) {
      if (el.classList.contains(classes[i])) return true;
    }
    return false;
  }

  /**
   * Update sidebar navigation link active/inactive CSS classes
   * based on the current URL path.
   */
  function updateSidebarActiveLinks() {
    var path = window.location.pathname;
    var sidebar = document.getElementById('sidebar');
    if (!sidebar) return;

    var navClasses = getNavClassVocabulary(sidebar);
    var ACTIVE_CLASSES = navClasses.active;
    var INACTIVE_CLASSES = navClasses.inactive;

    // Collect all nav links (skip category drill-down links).
    var links = sidebar.querySelectorAll('a');
    var candidates = [];

    for (var i = 0; i < links.length; i++) {
      var link = links[i];
      var href = link.getAttribute('href');
      if (!href) continue;
      // Only process styled nav links — those carrying the active OR inactive
      // vocabulary. Derived from the same parsed #sidebar vocabulary the
      // highlighter applies below, so it can't drift from server classes.
      if (!hasAnyClass(link, ACTIVE_CLASSES) && !hasAnyClass(link, INACTIVE_CLASSES)) continue;
      // Skip category drill-down links (handled by sidebar_drill.js).
      if (link.classList.contains('sidebar-category-link')) continue;

      candidates.push({ el: link, href: href });
    }

    // Find the longest matching href (most specific match wins).
    var bestHref = null;
    var bestLen = -1;
    for (var j = 0; j < candidates.length; j++) {
      var h = candidates[j].href;
      if (path === h || path.indexOf(h + '/') === 0) {
        if (h.length > bestLen) {
          bestLen = h.length;
          bestHref = h;
        }
      }
    }

    // Apply active/inactive classes.
    for (var k = 0; k < candidates.length; k++) {
      var c = candidates[k];
      var isActive = (c.href === bestHref);
      var m;

      if (isActive) {
        for (m = 0; m < INACTIVE_CLASSES.length; m++) c.el.classList.remove(INACTIVE_CLASSES[m]);
        for (m = 0; m < ACTIVE_CLASSES.length; m++) c.el.classList.add(ACTIVE_CLASSES[m]);
      } else {
        for (m = 0; m < ACTIVE_CLASSES.length; m++) c.el.classList.remove(ACTIVE_CLASSES[m]);
        for (m = 0; m < INACTIVE_CLASSES.length; m++) c.el.classList.add(INACTIVE_CLASSES[m]);
      }
    }
  }

  // Update sidebar active links after hx-boost pushes a new URL.
  // Also close mobile sidebar and notify Alpine.js components.
  document.addEventListener('htmx:pushedIntoHistory', function () {
    updateSidebarActiveLinks();
    window.dispatchEvent(new CustomEvent('chronicle:navigated'));
  });

  // Also handle browser back/forward navigation.
  window.addEventListener('popstate', function () {
    requestAnimationFrame(updateSidebarActiveLinks);
  });

  // --- Back closes an open sheet or drawer ---
  // Chronicle.backCloses(name, close) -> release()
  // Call when a sheet or drawer opens. On a phone or touch tablet it pushes a
  // history step (same address) so the Back gesture closes the sheet instead
  // of leaving the page: close() is called once when that step is popped.
  // Elsewhere it does nothing and returns a no-op. The opener calls release()
  // when the sheet closes by its own control or Escape; that drops the extra
  // step again if it is still the current one. Calling release() twice is
  // harmless.
  //
  // A popstate that closes a sheet, or lands on a sheet step with no sheet
  // behind it, is stopped here in the capture phase, before htmx's history
  // restore and the other popstate listeners see it, so a sheet never
  // triggers a page restore.
  var SHEET_QUERY = '(max-width: 639.98px), (pointer: coarse) and (max-width: 899.98px)';
  var sheetStack = [];
  var sheetSkipNext = false;
  var sheetAfterPop = null;
  function noop() {}
  Chronicle.backCloses = function (name, close) {
    if (!window.matchMedia || !window.matchMedia(SHEET_QUERY).matches || !window.history || !history.pushState) return noop;
    var entry = { name: name, close: close, released: false };
    try {
      history.pushState(Object.assign({}, history.state, { sheet: name }), '');
    } catch (e) { return noop; }
    sheetStack.push(entry);
    return function release() {
      if (entry.released) return;
      entry.released = true;
      var i = sheetStack.indexOf(entry);
      if (i !== -1) sheetStack.splice(i, 1);
      if (history.state && history.state.sheet === name && i === sheetStack.length) {
        sheetSkipNext = true;
        history.back();
      }
    };
  };
  window.addEventListener('popstate', function (e) {
    if (sheetSkipNext) {
      sheetSkipNext = false;
      e.stopImmediatePropagation();
      if (sheetAfterPop) { var then = sheetAfterPop; sheetAfterPop = null; then(); }
      return;
    }
    var now = e.state && e.state.sheet;
    var top = sheetStack[sheetStack.length - 1];
    if (top && top.name !== now) {
      sheetStack.pop();
      top.released = true;
      e.stopImmediatePropagation();
      if (top.close) top.close();
      return;
    }
    if (now && !sheetStack.some(function (x) { return x.name === now; })) {
      // Forward onto a step whose sheet is gone: step back off it again.
      e.stopImmediatePropagation();
      sheetSkipNext = true;
      history.back();
    }
  }, true);

  // Back onto a step a calendar card made, after a reload dropped the script
  // that knows how to redraw it (calendar_open.js): load the address instead.
  window.addEventListener('popstate', function (e) {
    var st = e.state || {};
    if ((st.calv5Open || st.calv5List) && !Chronicle.calendarOpen) window.location.reload();
  });

  // leaveSheets(then): a link followed from inside an open sheet first steps
  // back off the sheet's history step, closing the sheet, and only then goes.
  // Going straight on would stack the new page on top of that step, and htmx
  // rewrites the step as a copy of the page underneath, so Back would need two
  // presses to get past it. With no sheet step current, then() runs at once.
  function leaveSheets(then) {
    if (!sheetStack.length || !(history.state && history.state.sheet)) { then(); return; }
    var open = sheetStack.splice(0);
    open.forEach(function (x) { x.released = true; });
    var done = false;
    function go() {
      if (done) return;
      done = true;
      for (var i = open.length - 1; i >= 0; i--) {
        try { if (open[i].close) open[i].close(); } catch (err) { /* the page still goes */ }
      }
      then();
    }
    sheetAfterPop = go;
    sheetSkipNext = true;
    history.go(-open.length);
    // A step back that never reports must not strand the link.
    setTimeout(function () {
      if (sheetAfterPop !== go) return;
      sheetAfterPop = null;
      sheetSkipNext = false;
      go();
    }, 1000);
  }

  // --- "Go back" on a page with nowhere else to go ---
  // An error page's "Go back" is drawn hidden and a plain link, so with no
  // history (a link pasted into a new tab) it never shows and never does
  // nothing. It appears when there is a step back or the visitor came from
  // this site, and then steps back instead of following the link.
  function revealGoBack(root) {
    var links = (root || document).querySelectorAll('[data-go-back]');
    if (!links.length) return;
    var fromHere = false;
    try { fromHere = !!document.referrer && new URL(document.referrer).origin === location.origin; } catch (e) { fromHere = false; }
    if (!(window.history && history.length > 1) && !fromHere) return;
    for (var i = 0; i < links.length; i++) links[i].classList.remove('hidden');
  }
  document.addEventListener('DOMContentLoaded', function () { revealGoBack(document); });
  document.addEventListener('htmx:afterSettle', function (event) {
    if (event.detail && event.detail.target) revealGoBack(event.detail.target.isConnected === false ? document : event.detail.target);
  });
  document.addEventListener('click', function (e) {
    var a = e.target.closest && e.target.closest('[data-go-back]');
    if (!a || e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    history.back();
  });

  // --- Alpine inside on-sight widgets ---
  // A page whose Alpine components are defined by its widget's script, not by
  // a page <script> (htmx strips those from swapped content), renders the
  // widget's mount with `x-data x-ignore`: x-data makes the mount an Alpine
  // root, so Alpine reads x-ignore and skips what is inside until the script
  // is in. The widget's init calls startAlpine to hand the inside over.
  var alpineStarted = false;
  document.addEventListener('alpine:initialized', function () { alpineStarted = true; });
  function startAlpine(el) {
    var go = function () {
      if (!el.isConnected || !el.hasAttribute('x-ignore') || !window.Alpine) return;
      el.removeAttribute('x-ignore');
      // Alpine keeps its own flag until its observer sees the removal.
      delete el._x_ignore;
      // The children, not el: el's own x-data has already run.
      Array.prototype.slice.call(el.children).forEach(function (child) {
        window.Alpine.initTree(child);
      });
    };
    if (alpineStarted) go();
    else document.addEventListener('alpine:initialized', go, { once: true });
  }
  Chronicle.startAlpine = startAlpine;

  // Expose mount/destroy for manual use if needed.
  // The registry, read by page_live.js for a widget's update hook.
  Chronicle.widgets = widgets;
  Chronicle.mountWidgets = mountWidgets;
  Chronicle.mountWidget = mountElement;
  Chronicle.destroyWidget = destroyElement;
  // Whether a mount has its widget running yet (its script may still be on
  // the way), for a script that waits until a swapped-in page has drawn.
  Chronicle.isMounted = function (el) { return mounted.has(el); };

  // --- Unsaved Changes Warning ---
  // Global dirty state tracker. Widgets and forms register themselves as
  // dirty sources. A single beforeunload listener warns the user when
  // navigating away with unsaved changes.

  var dirtySources = {};

  /**
   * Mark a source as having unsaved changes.
   * @param {string} id - Unique source identifier (e.g. 'editor', 'form:entity-edit').
   * @param {{carried: boolean}} [opts] - carried: the source brings its unsaved
   *   words through a refresh or a boosted link and back itself, so only
   *   closing or reloading the page needs asking.
   */
  Chronicle.markDirty = function (id, opts) {
    dirtySources[id] = opts && opts.carried ? 'carried' : true;
  };

  /**
   * Mark a source as clean (changes saved or discarded).
   * @param {string} id - Source identifier to clear.
   */
  Chronicle.markClean = function (id) {
    delete dirtySources[id];
  };

  /**
   * Check if any source has unsaved changes.
   * @param {{refresh: boolean}} [opts] - refresh: would a page refresh lose any?
   * @returns {boolean}
   */
  Chronicle.isDirty = function (opts) {
    for (var k in dirtySources) {
      if (dirtySources.hasOwnProperty(k) && !(opts && opts.refresh && dirtySources[k] === 'carried')) return true;
    }
    return false;
  };

  /**
   * Forget every unsaved change, when the person chose to leave without
   * saving, so the browser's own "Leave site?" doesn't ask a second time.
   */
  Chronicle.discardChanges = function () {
    dirtySources = {};
  };

  // --- Who is signed in ---
  // Tabs share one sign-in, but an open tab isn't told when it ends or passes
  // to someone else. Each full page load notes who it was served to, and the
  // other tabs hear it. The login page is only served to a signed-out browser;
  // any other page that doesn't name a reader says nothing either way.

  var SIGNED_IN_KEY = 'chronicle-signed-in';
  var reader = document.documentElement.getAttribute('data-signed-in') || '';

  /**
   * Is the browser still signed in as the person this page was served to?
   * Words a widget holds on to for its reader must not be used once it isn't.
   * @returns {boolean}
   */
  Chronicle.sameReader = function () {
    if (!reader) return true;
    try {
      var now = localStorage.getItem(SIGNED_IN_KEY);
      return now === null || now === reader;
    } catch (e) { return true; }
  };

  function checkReader() {
    if (!Chronicle.sameReader()) document.dispatchEvent(new CustomEvent('chronicle:reader-changed'));
  }

  // Back and forward can show an old copy of a page, served before the sign-in
  // changed, so only a fresh visit says who is signed in now.
  function freshVisit() {
    var nav = window.performance && performance.getEntriesByType && performance.getEntriesByType('navigation')[0];
    return !nav || nav.type !== 'back_forward';
  }

  try {
    if (freshVisit() && (reader || window.location.pathname === '/login')) localStorage.setItem(SIGNED_IN_KEY, reader);
  } catch (e) { /* storage refused: each tab stands alone */ }
  window.addEventListener('storage', function (e) { if (e.key === SIGNED_IN_KEY) checkReader(); });

  // Signing out takes the unsaved words kept in this tab with it, and nothing
  // more is put by until someone types again. An expired session never comes
  // through here, so its words are still there after signing back in.
  Chronicle.signingOut = false;
  document.addEventListener('submit', function (e) {
    var form = e.target;
    if (!form || !form.getAttribute || form.getAttribute('action') !== '/logout') return;
    Chronicle.signingOut = true;
    document.addEventListener('input', function () { Chronicle.signingOut = false; }, { once: true });
    try {
      Object.keys(sessionStorage).forEach(function (key) {
        if (key.indexOf('chronicle-draft:') === 0) sessionStorage.removeItem(key);
      });
    } catch (err) { /* storage refused: nothing was kept */ }
  });
  // The back button can bring this page back from memory after a logout.
  window.addEventListener('pageshow', function (e) { if (e.persisted) checkReader(); });

  // A boosted link or GET form changes the page without unloading it, so
  // beforeunload never runs for it. The request is held here when something
  // is unsaved. The ask sits on the dirty form when it is on screen; with no
  // such box, the link is followed as a full page load so the browser's own
  // leave prompt (the beforeunload below) asks instead.
  function visibleDirtyForm() {
    var forms = document.querySelectorAll('form[data-track-changes]');
    var h = window.innerHeight || document.documentElement.clientHeight;
    for (var i = 0; i < forms.length; i++) {
      var id = forms[i].getAttribute('data-track-changes');
      if (!id || !dirtySources['form:' + id]) continue;
      var r = forms[i].getBoundingClientRect();
      if (r.width > 0 && r.height > 0 && r.bottom > 0 && r.top < h) return forms[i];
    }
    return null;
  }
  document.addEventListener('htmx:confirm', function (evt) {
    var d = evt.detail || {}, elt = d.elt;
    if (!elt || d.verb !== 'get' || !Chronicle.isDirty({ refresh: true })) return;
    var nav = (elt.tagName === 'A' || elt.tagName === 'FORM') && !elt.hasAttribute('hx-get');
    if (!nav) return;
    evt.preventDefault();
    var box = visibleDirtyForm();
    if (!box || !Chronicle.askSlip) {
      var to = elt.href || d.path;
      if (elt.tagName === 'FORM') {
        var q = new URLSearchParams(new FormData(elt)).toString();
        if (q) to += (to.indexOf('?') === -1 ? '?' : '&') + q;
      }
      window.location.assign(to);
      return;
    }
    Chronicle.askSlip(box, {
      ask: 'Leave without saving?',
      detail: 'What you changed on this page hasn’t been saved.',
      discard: 'Discard and leave',
      onDiscard: function () {
        dirtySources = {};
        leaveSheets(function () { d.issueRequest(true); });
      }
    });
  });

  // A page link followed from inside an open sheet (the phone menu, a peek)
  // leaves the sheet's history step first; see leaveSheets. Registered after
  // the unsaved-changes guard so a link that guard is asking about waits.
  document.addEventListener('htmx:confirm', function (evt) {
    if (evt.defaultPrevented || !sheetStack.length) return;
    var d = evt.detail || {}, elt = d.elt;
    if (!elt || d.verb !== 'get') return;
    if (!((elt.tagName === 'A' || elt.tagName === 'FORM') && !elt.hasAttribute('hx-get'))) return;
    if (!(history.state && history.state.sheet)) return;
    evt.preventDefault();
    leaveSheets(function () { d.issueRequest(true); });
  });

  // An hx-confirm question asks at the button (Chronicle.askHere), never in
  // the browser's own pop-up. Registered last, so a request another guard
  // has already taken over is left alone.
  Chronicle.confirmParts = confirmParts;
  document.addEventListener('htmx:confirm', function (evt) {
    var d = evt.detail || {};
    if (evt.defaultPrevented || !d.question || !Chronicle.askHere) return;
    evt.preventDefault();
    var elt = d.elt;
    var trig = d.triggeringEvent || (d.requestConfig && d.requestConfig.triggeringEvent);
    var anchor = (trig && trig.submitter) ||
      (elt.tagName === 'FORM' && elt.querySelector('[type="submit"],button:not([type])')) || elt;
    var parts = confirmParts(d.question, elt.getAttribute('hx-confirm-yes') || anchor.getAttribute('aria-label') || anchor.textContent);
    Chronicle.askHere(anchor, {
      ask: parts.ask, detail: parts.detail, yes: parts.yes, danger: parts.danger,
      onYes: function () { d.issueRequest(true); }
    });
  });

  // confirmParts splits "Delete X? This cannot be undone." into the question
  // and what goes, and names the button from the pressed control's own words
  // when they are short ("Delete", "Revoke"), else a plain "Go ahead". A
  // question about losing something gets the red button.
  function confirmParts(question, label) {
    var q = String(question || '').trim();
    var m = q.match(/^([\s\S]*?\?)\s+([\s\S]+)$/);
    var name = String(label || '').replace(/\s+/g, ' ').trim();
    var danger = /\b(delete|remove|revoke|uninstall|empty|terminate|sign out|decline|retire|unblock|replace|reset|clear|discard|forget|deprecate|cover)\b/i.test(q);
    return {
      ask: m ? m[1] : q,
      detail: m ? m[2] : '',
      yes: name && name.length <= 28 ? name : (danger ? 'Yes, go ahead' : 'Go ahead'),
      danger: danger
    };
  }

  // Warn user before leaving the page with unsaved changes.
  window.addEventListener('beforeunload', function (e) {
    if (Chronicle.isDirty()) {
      e.preventDefault();
      e.returnValue = '';
    }
  });

  // Clear all dirty sources when HTMX triggers a redirect (HX-Redirect).
  // This prevents false "unsaved changes" warnings on successful form
  // submissions that redirect to a new page.
  document.addEventListener('htmx:beforeRedirect', function () {
    dirtySources = {};
  });

  // Also clear dirty state when any HTMX request completes with a
  // redirect header. This catches cases where htmx:beforeRedirect
  // doesn't fire due to timing or response handling differences.
  document.addEventListener('htmx:afterRequest', function (event) {
    if (event.detail && event.detail.xhr) {
      var redirect = event.detail.xhr.getResponseHeader('HX-Redirect');
      if (redirect) {
        dirtySources = {};
      }
    }
  });

  // Clear form dirty state as soon as a tracked form submits via HTMX.
  // The user is explicitly saving, so the form is clean from this point.
  // This prevents the beforeunload dialog from firing during the redirect
  // that follows a successful HTMX form submission (e.g. entity creation).
  document.addEventListener('htmx:beforeRequest', function (event) {
    var el = event.detail && event.detail.elt;
    if (!el) return;
    var form = el.closest ? el.closest('form[data-track-changes]') : null;
    if (!form) return;
    var formId = form.getAttribute('data-track-changes');
    if (formId) Chronicle.markClean('form:' + formId);
  });

  // Clear form dirty sources when HTMX swaps out tracked forms: a form's own
  // request replacing itself. A boosted link is a navigation, which the
  // guard below has already held and asked about, so it never marks the
  // leaving form clean on the way out.
  document.addEventListener('htmx:beforeSwap', function (event) {
    var d = event.detail || {}, cfg = d.requestConfig || {};
    if ((d.boosted || cfg.boosted) && (!cfg.verb || cfg.verb === 'get')) return;
    if (d.target) {
      var forms = event.detail.target.querySelectorAll('form[data-track-changes]');
      for (var i = 0; i < forms.length; i++) {
        var formId = forms[i].getAttribute('data-track-changes');
        if (formId) Chronicle.markClean('form:' + formId);
      }
    }
  });

  // --- Form Change Tracking ---
  // Forms with data-track-changes="<id>" are auto-tracked. Any input/change
  // event marks the form dirty. Successful HTMX submission clears it.

  function trackFormChanges(form) {
    var formId = form.getAttribute('data-track-changes');
    if (!formId || form._trackingChanges) return;
    form._trackingChanges = true;

    var dirtyKey = 'form:' + formId;

    function onInput() { Chronicle.markDirty(dirtyKey); }

    form.addEventListener('input', onInput);
    form.addEventListener('change', onInput);

    // Clear dirty state after successful HTMX request from this form.
    form.addEventListener('htmx:afterRequest', function (evt) {
      if (evt.detail && evt.detail.successful) {
        Chronicle.markClean(dirtyKey);
      }
    });
  }

  function initFormTracking(root) {
    var forms = root.querySelectorAll('form[data-track-changes]');
    for (var i = 0; i < forms.length; i++) {
      trackFormChanges(forms[i]);
    }
  }
  // A form put in the page by script (the new-page sheet) is tracked the same way.
  Chronicle.initFormTracking = initFormTracking;

  document.addEventListener('DOMContentLoaded', function () {
    initFormTracking(document);
  });

  document.addEventListener('htmx:afterSettle', function (event) {
    if (event.detail && event.detail.target) {
      initFormTracking(event.detail.target);
    }
  });

  // --- Shared Utilities ---
  // Centralized utility functions used by multiple widgets. Widgets should
  // call Chronicle.escapeHtml() etc. instead of defining their own copies.

  /**
   * Escape a string for safe insertion into an HTML attribute value.
   *
   * @param {string} str - Raw string to escape.
   * @returns {string} Attribute-safe string.
   */
  // null, undefined and false print as nothing; 0 and other values print as
  // themselves, so a count of 0 still shows.
  Chronicle.escapeAttr = function (str) {
    return String(str == null || str === false ? '' : str)
      .replace(/&/g, '&amp;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;');
  };

  /**
   * Escape a string for safe insertion into HTML content or an attribute
   * value. Same as escapeAttr; in element content the entities render as the
   * original characters.
   *
   * @param {string} str - Raw string to escape.
   * @returns {string} HTML-safe string.
   */
  Chronicle.escapeHtml = Chronicle.escapeAttr;

  // The campaign's word for its game master ("Director"), plural with a plain
  // "s". The server allows only letters, so escaping changes nothing; it keeps
  // the term safe in the HTML strings widgets build even if that check slips.
  Chronicle.gmTerm = function () {
    return Chronicle.escapeHtml(document.documentElement.getAttribute('data-gm-term') || 'GM');
  };

  /**
   * A category's icon for in front of a page's name in a list. The site's CSS
   * hides it unless the campaign shows icons beside names, so by default every
   * name starts its row. Icon and colour are checked because both land in
   * markup; a bad icon draws nothing.
   *
   * @param {string} icon - A Font Awesome name such as "fa-gem".
   * @param {string} [colour] - The category's #rrggbb.
   * @returns {string} HTML, or "".
   */
  Chronicle.kindIcon = function (icon, colour) {
    if (!/^fa-[a-z0-9-]{1,40}$/.test(icon || '')) return '';
    return '<i class="fa-solid ' + icon + ' kind-ic"' +
      (/^#[0-9a-fA-F]{6}$/.test(colour || '') ? ' style="--kind-colour:' + colour.toLowerCase() + '"' : '') +
      ' aria-hidden="true"></i>';
  };

  /**
   * Read the CSRF token from the CSRF cookie.
   * Checks __Host-chronicle_csrf first (HTTPS), then chronicle_csrf (HTTP dev).
   *
   * @returns {string} CSRF token value or empty string.
   */
  Chronicle.getCsrf = function () {
    var m = document.cookie.match('(?:^|; )__Host-chronicle_csrf=([^;]*)');
    if (!m) m = document.cookie.match('(?:^|; )chronicle_csrf=([^;]*)');
    return m ? decodeURIComponent(m[1]) : '';
  };

  /**
   * fetch() wrapper for API calls: sets Accept: application/json, adds
   * X-CSRF-Token on mutating requests (POST/PUT/DELETE), JSON-serializes
   * plain-object bodies, and sets credentials: same-origin.
   *
   * @param {string} url - Request URL.
   * @param {Object} [opts] - Options forwarded to fetch().
   * @param {string} [opts.method] - HTTP method (default GET).
   * @param {Object|FormData|string} [opts.body] - Request body. Plain objects are JSON-serialized.
   * @param {Object} [opts.headers] - Extra headers (merged with defaults).
   * @param {AbortSignal} [opts.signal] - AbortController signal.
   * @param {string} [opts.csrfToken] - Explicit CSRF token; falls back to cookie.
   * @returns {Promise<Response>} The fetch Response (caller handles .json() / .ok).
   */
  Chronicle.apiFetch = function (url, opts) {
    opts = opts || {};
    var method = (opts.method || 'GET').toUpperCase();
    var headers = {};

    // Merge caller-supplied headers first.
    if (opts.headers) {
      for (var k in opts.headers) {
        headers[k] = opts.headers[k];
      }
    }

    // Default Accept header.
    if (!headers['Accept']) {
      headers['Accept'] = 'application/json';
    }

    // Auto-attach CSRF token on mutating requests.
    if (method !== 'GET' && method !== 'HEAD' && !headers['X-CSRF-Token']) {
      var csrf = opts.csrfToken || Chronicle.getCsrf();
      if (csrf) {
        headers['X-CSRF-Token'] = csrf;
      }
    }

    // Serialize plain objects as JSON.
    var body = opts.body;
    if (body && typeof body === 'object' && !(body instanceof FormData)) {
      headers['Content-Type'] = 'application/json';
      body = JSON.stringify(body);
    }

    var fetchOpts = {
      method: method,
      headers: headers,
      credentials: 'same-origin'
    };
    if (body !== undefined) fetchOpts.body = body;
    if (opts.signal) fetchOpts.signal = opts.signal;
    if (opts.keepalive) fetchOpts.keepalive = true;

    // Inside an outside app's frame (notes_embed.js) there is no session
    // cookie: campaign routes go to the notes grant's routes with its token.
    var embed = Chronicle.embed;
    if (embed && embed.token && typeof url === 'string' && url.indexOf('/campaigns/') === 0) {
      url = '/api/notes-app' + url;
      headers['Authorization'] = 'Bearer ' + embed.token;
      fetchOpts.credentials = 'omit';
    }

    return fetch(url, fetchOpts).then(function (res) { return signedOutAsFailure(url, res); });
  };

  // A session that has ended answers a site route with a redirect to the login
  // page, which fetch follows to a 200. Left so, every caller would read it as
  // success, so it is handed on as the 401 it stands for. Signing in and out
  // lead there on purpose.
  function signedOutAsFailure(url, res) {
    if (!res.redirected || /^\/(login|logout)(\?|$)/.test(url)) return res;
    if (new URL(res.url, window.location.href).pathname !== '/login') return res;
    return new Response(JSON.stringify({
      error: 'unauthorized',
      message: 'Your session has ended. Please reload the page and sign in again.'
    }), { status: 401, headers: { 'Content-Type': 'application/json' } });
  }

  /**
   * apiAction sends a write through apiFetch and settles on its outcome, for
   * buttons that report a result: it resolves with the JSON body ({} when there
   * is none) on a 2xx and rejects with the server's message otherwise. A 403
   * asking for the password opens the password modal and re-sends the request
   * once the password is confirmed; cancelling rejects.
   *
   * @param {string} url - Request URL.
   * @param {Object} [opts] - apiFetch options.
   * @returns {Promise<Object>} The parsed response body.
   */
  Chronicle.apiAction = function (url, opts) {
    return Chronicle.apiFetch(url, opts).then(function (resp) {
      var trigger = (resp.headers && resp.headers.get('HX-Trigger')) || '';
      if (resp.status === 403 && trigger.indexOf('reauth-required') !== -1) {
        return new Promise(function (resolve, reject) {
          function stop() {
            window.removeEventListener('reauth-confirmed', onConfirmed);
            window.removeEventListener('reauth-cancelled', onCancelled);
          }
          function onConfirmed() { stop(); resolve(Chronicle.apiAction(url, opts)); }
          function onCancelled() { stop(); reject(new Error('password not confirmed')); }
          window.addEventListener('reauth-confirmed', onConfirmed);
          window.addEventListener('reauth-cancelled', onCancelled);
          window.dispatchEvent(new CustomEvent('reauth-required'));
        });
      }
      return resp.text().then(function (text) {
        var data = {};
        if (text) {
          try { data = JSON.parse(text); } catch (e) { data = {}; }
        }
        if (!resp.ok) {
          throw new Error((data && (data.message || data.error)) || ('request failed (' + resp.status + ')'));
        }
        return data;
      });
    });
  };

  // Local words for one page, per visit: what the page's place or the
  // current era calls a word (a coin, a rank). Keyed by the lower-cased usual
  // word; {} when there are none or the read fails.
  var localWordsCache = {};
  Chronicle.localWords = function (campaignId, entityId) {
    if (!campaignId || !entityId) return Promise.resolve({});
    var key = campaignId + '/' + entityId;
    if (!localWordsCache[key]) {
      localWordsCache[key] = Chronicle.apiFetch('/campaigns/' + encodeURIComponent(campaignId) +
        '/entities/' + encodeURIComponent(entityId) + '/local-words')
        .then(function (r) { return r.ok ? r.json() : {}; })
        .then(function (d) { return (d && d.words) || {}; })
        .catch(function () { return {}; });
    }
    return localWordsCache[key];
  };

  /**
   * The local name for text, or text itself. Matches the server's rule: the
   * word ignoring case, or its plural made with a trailing "s".
   * @returns {{text: string, usual: string}} usual is '' when nothing changed.
   */
  Chronicle.localName = function (words, text) {
    var t = String(text == null ? '' : text);
    var k = t.trim().toLowerCase();
    if (!words || !k) return { text: t, usual: '' };
    var l = Object.prototype.hasOwnProperty.call(words, k) ? words[k] : null;
    if (l == null && k.slice(-1) === 's' && Object.prototype.hasOwnProperty.call(words, k.slice(0, -1))) l = words[k.slice(0, -1)];
    return l == null || l === t ? { text: t, usual: '' } : { text: l, usual: t };
  };

  /**
   * Go to a Chronicle address. On the site this is a plain navigation;
   * inside an outside app's frame, Chronicle.embed.go decides (a page opens
   * in a new tab, a Journal note in the app's notebook).
   * @param {string} url
   */
  Chronicle.go = function (url) {
    if (Chronicle.embed && Chronicle.embed.go) {
      Chronicle.embed.go(url);
      return;
    }
    window.location.href = url;
  };
})();
