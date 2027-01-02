/**
 * levelup_arrival.js - a level-up arriving on its player's screen.
 * Mounted once per campaign page by the layout, outside #main-content so it
 * outlives boosted navigation, for campaign members.
 *
 * `levelup.ready` on the campaign's socket (or, for a page that opened after
 * it, GET /campaigns/:id/level-ups/mine) draws a ring round the player's own
 * picture in the top bar and a small number on it. The pill "Level N · Tap to
 * open" slides out next to the picture once the player has not typed for two
 * seconds, and tapping it grows into the story. It never opens by itself and
 * never takes the cursor or a keystroke: nothing here calls focus() or
 * preventDefault() on a key. "Later" puts the pill away for the session and
 * leaves the card on the hero's page.
 *
 * With several heroes waiting there is one pill and a count; it opens the
 * oldest, and the rest are still there when the player comes back.
 *
 * Calm shows the ring whole and fades the pill and the story in; Off and a
 * device asking for reduced motion show the end states and navigate at once.
 */
(function () {
  'use strict';

  // The player must have stopped typing this long before the pill appears.
  var IDLE_MS = 2000;
  // What a story's address looks like; anything else is rebuilt from the id.
  var STORY_PATH = /^\/campaigns\/[^\/?#]+\/level-ups\/[A-Za-z0-9-]{1,64}$/;
  var ID_RE = /^[A-Za-z0-9-]{1,64}$/;
  var BLOOM_KEY = 'chronicle.levelup.bloom';
  var GLOW_MS = 1200;
  var RING_MS = 900;
  // How long a page may still be here after being told to leave.
  var LEAVE_MS = 4000;

  function rowsOf(body) {
    if (Array.isArray(body)) return body;
    return body && Array.isArray(body.data) ? body.data : [];
  }

  // arrival turns one row of the catch-up list or one socket payload into
  // {id, to}, or null when it is not a usable level-up.
  function arrival(r) {
    if (!r) return null;
    var id = r.id != null ? r.id : r.levelUpId;
    var to = Number(r.to);
    if (typeof id !== 'string' || !ID_RE.test(id) || !isFinite(to) || to < 1 || to > 999) return null;
    return { id: id, to: Math.floor(to) };
  }

  // fromMessage reads a socket message, or null when it is for something else
  // or another campaign.
  function fromMessage(msg, campaignId) {
    if (!msg || msg.type !== 'levelup.ready' || String(msg.campaignId) !== String(campaignId) || !msg.payload) return null;
    return arrival(msg.payload);
  }

  function storyURL(campaignId, id) {
    return '/campaigns/' + encodeURIComponent(campaignId) + '/level-ups/' + encodeURIComponent(id);
  }

  // label is what the badge and the pill say for the waiting level-ups.
  function label(list) {
    if (list.length === 1) return { badge: String(list[0].to), text: 'Level ' + list[0].to, hint: 'Tap to open' };
    return { badge: String(list.length), text: list.length + ' level-ups', hint: 'Tap to open' };
  }

  // isEditable says whether keys typed now go into something the player is
  // writing in.
  function isEditable(el) {
    if (!el || el.nodeType !== 1) return false;
    var tag = el.tagName;
    if (tag === 'TEXTAREA') return true;
    if (tag === 'INPUT') {
      var t = (el.getAttribute('type') || 'text').toLowerCase();
      return ['button', 'submit', 'reset', 'checkbox', 'radio', 'range', 'color', 'file', 'image'].indexOf(t) < 0;
    }
    return !!el.isContentEditable;
  }

  // motionLevel is full, calm or off, from html[data-motion] and the device.
  function motionLevel(html, matches) {
    if (matches || html.getAttribute('data-motion') === 'off') return 'off';
    if (html.getAttribute('data-motion') === 'calm' || html.getAttribute('data-view-motion') === 'calm' || html.hasAttribute('data-cz-reduce')) return 'calm';
    return 'full';
  }

  var api = { rowsOf: rowsOf, arrival: arrival, fromMessage: fromMessage, storyURL: storyURL, label: label, isEditable: isEditable, motionLevel: motionLevel, IDLE_MS: IDLE_MS, STORY_PATH: STORY_PATH };
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  if (typeof document === 'undefined') return;

  var W = window;
  var C = W.Chronicle;

  function stored(id) {
    try { return W.sessionStorage.getItem('chronicle.levelup.put-away.' + id) === '1'; } catch (e) { return false; }
  }
  function remember(id) {
    try { W.sessionStorage.setItem('chronicle.levelup.put-away.' + id, '1'); } catch (e) { /* private window */ }
  }
  function forget(id) {
    try { W.sessionStorage.removeItem('chronicle.levelup.put-away.' + id); } catch (e) { /* private window */ }
  }

  // The stylesheet comes in with the first arrival, so a page with nothing to
  // show never pays for it. Only the version token is read from the page.
  var CSS_PATH = '/static/css/levelup_arrival.css';
  var cssLoad = null;
  function loadCSS(attr) {
    if (cssLoad) return cssLoad;
    var m = /\?v=([A-Za-z0-9._-]{1,80})$/.exec(attr || '');
    cssLoad = new Promise(function (resolve) {
      var l = document.createElement('link');
      l.rel = 'stylesheet';
      l.href = CSS_PATH + (m ? '?v=' + encodeURIComponent(m[1]) : '');
      l.onload = l.onerror = function () { resolve(); };
      document.head.appendChild(l);
    });
    return cssLoad;
  }

  function level() {
    var mq = W.matchMedia && W.matchMedia('(prefers-reduced-motion: reduce)').matches;
    return motionLevel(document.documentElement, !!mq);
  }

  // ms reads a duration token when the move plays, so the owner's Motion speed
  // applies.
  function ms(name, fallback) {
    return C && C.motionMs ? C.motionMs(name, fallback) : fallback;
  }

  // move plays one element's change under the person's Motion level. Full
  // plays the keyframes; Calm keeps only the opacity, a fade of at most the
  // standard duration; Off jumps to the last frame. It resolves when done.
  function move(node, full, o) {
    o = o || {};
    var lv = level();
    var dur = o.dur || ms('--dur-standard', 200);
    var kf = full;
    if (lv === 'calm' && !o.same) {
      kf = o.calm || full.map(function (f) { return { opacity: f.opacity != null ? f.opacity : 1 }; });
      dur = Math.min(dur, ms('--dur-standard', 200));
    }
    if (lv === 'off') { kf = [full[full.length - 1], full[full.length - 1]]; dur = 0; }
    if (!node.animate) {
      var last = full[full.length - 1];
      if (last.opacity != null) node.style.opacity = last.opacity;
      return Promise.resolve();
    }
    var a = node.animate(kf, { duration: dur, easing: o.ease || 'ease-out', delay: lv === 'off' ? 0 : (o.delay || 0), fill: 'both' });
    return a.finished.then(function () {}, function () {});
  }

  function token(name, fallback) {
    try {
      var v = W.getComputedStyle(document.documentElement).getPropertyValue(name).trim();
      if (v) return v;
    } catch (e) { /* the fallback stands */ }
    return fallback;
  }
  var EASE_SLIDE = 'cubic-bezier(0.22, 0.8, 0.24, 1)';
  var EASE_INOUT = 'cubic-bezier(0.4, 0, 0.2, 1)';

  function el(tag, cls, text) {
    var e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text != null) e.textContent = text;
    return e;
  }

  // The player's own picture in the top bar, or a corner of the window where
  // that bar has none, so the ring always has somewhere to be.
  function anchorRect() {
    var a = document.getElementById('pk-top-av');
    var r = a ? a.getBoundingClientRect() : null;
    if (r && r.width > 0 && r.height > 0) return { x: r.left, y: r.top, w: r.width, h: r.height, node: a };
    return { x: Math.max(0, (W.innerWidth || 360) - 48), y: 10, w: 36, h: 36, node: null };
  }

  Chronicle.register('levelup-arrival', {
    init: function (host, config) {
      // Ids can look like numbers to boot.js's config parser.
      var campaignId = String(config.campaignId || '');
      var userId = String(config.userId || '');
      if (!campaignId || !userId) return;
      // The story page is the thing being announced.
      if (STORY_PATH.test(W.location.pathname)) return;
      var cssAttr = host.getAttribute('data-css-src') || '';
      var alive = true, ws = null, wsTimer = null, wsDelay = 0, ever = false;
      var pending = [];
      var ui = null;
      var stage = 'idle';
      var lastKey = -Infinity;
      var idleTimer = null;
      var opening = false;
      var placeFrame = 0;
      var leaving = null;
      var leaveTimer = null;

      // Keys only note the time; nothing here cancels, stops or redirects one.
      function noteKey(e) {
        if (e.isComposing || isEditable(e.target) || isEditable(document.activeElement)) lastKey = Date.now();
      }
      document.addEventListener('keydown', noteKey, { capture: true, passive: true });
      document.addEventListener('input', noteKey, { capture: true, passive: true });
      document.addEventListener('compositionupdate', noteKey, { capture: true, passive: true });

      function add(a) {
        if (!a || stored(a.id)) return false;
        for (var i = 0; i < pending.length; i++) if (pending[i].id === a.id) { pending[i] = a; return true; }
        pending.push(a);
        return true;
      }

      function build() {
        var root = el('div', 'lua');
        var halo = el('div', 'lua-halo');
        var ring = el('div', 'lua-ring');
        var badge = el('div', 'lua-badge');
        var pill = el('div', 'lua-pill');
        pill.setAttribute('role', 'group');
        var open = el('button', 'lua-open');
        open.type = 'button';
        var later = el('button', 'lua-later', 'Later');
        later.type = 'button';
        var live = el('span', 'lua-live');
        live.setAttribute('role', 'status');
        pill.appendChild(open);
        pill.appendChild(later);
        [halo, ring, badge, pill, live].forEach(function (n) { root.appendChild(n); });
        open.addEventListener('click', function () { openStory(); });
        later.addEventListener('click', function () { putAway(); });
        // Escape on the pill puts it away; the key is not otherwise touched.
        pill.addEventListener('keydown', function (e) { if (e.key === 'Escape') putAway(); });
        document.body.appendChild(root);
        return { root: root, halo: halo, ring: ring, badge: badge, pill: pill, open: open, later: later, live: live };
      }

      function words() {
        var l = label(pending);
        ui.badge.textContent = l.badge;
        ui.open.textContent = '';
        var b = el('b', null, l.text);
        var s = el('small', null, '· ' + l.hint);
        ui.open.appendChild(b);
        // A real space, so the button's name reads "Level 4 · Tap to open".
        ui.open.appendChild(document.createTextNode(' '));
        ui.open.appendChild(s);
        ui.pill.setAttribute('aria-label', l.text + ' ready');
        return l;
      }

      // place puts the ring, badge and halo on the picture and the pill just
      // left of it, so the pieces follow a resize.
      function place() {
        if (!ui) return;
        var a = anchorRect();
        [ui.halo, ui.ring].forEach(function (n) {
          var grow = n === ui.ring ? 5 : 0;
          n.style.left = (a.x - grow) + 'px';
          n.style.top = (a.y - grow) + 'px';
          n.style.width = (a.w + grow * 2) + 'px';
          n.style.height = (a.h + grow * 2) + 'px';
        });
        ui.badge.style.left = (a.x + a.w - 10) + 'px';
        ui.badge.style.top = (a.y + a.h - 10) + 'px';
        ui.pill.style.right = Math.max(8, (W.innerWidth || 0) - a.x + 8) + 'px';
        ui.pill.style.top = Math.max(4, a.y + a.h / 2 - 22) + 'px';
        ui.anchor = a;
      }
      function placeSoon() {
        if (placeFrame) return;
        placeFrame = W.requestAnimationFrame(function () { placeFrame = 0; place(); });
      }
      W.addEventListener('resize', placeSoon);
      W.addEventListener('scroll', placeSoon, { passive: true });
      // A boosted link can land on the story without a page load; the pill
      // has done its job then.
      function onNav() {
        if (!STORY_PATH.test(W.location.pathname)) return;
        pending = [];
        clear(false);
      }
      document.addEventListener('htmx:afterSettle', onNav);

      // The ring draws round the picture and glows; the number appears on it.
      function showRing() {
        var speed = ms('--dur-large', 280) / 280;
        var lv = level();
        var drew;
        if (lv === 'full') {
          drew = ui.ring.animate([{ opacity: 1, '--lua-p': 0 }, { opacity: 1, '--lua-p': 1 }],
            { duration: RING_MS * speed, easing: EASE_INOUT, fill: 'both' }).finished.then(function () {}, function () {});
        } else {
          ui.ring.style.setProperty('--lua-p', '1');
          drew = move(ui.ring, [{ opacity: 0 }, { opacity: 1 }], { dur: ms('--dur-standard', 200), same: lv === 'off' });
        }
        // Glow is the same under Calm; Off shows none.
        if (lv !== 'off' && ui.halo.animate) {
          var c = token('--color-accent', '#6366f1');
          ui.halo.animate([
            { opacity: 1, boxShadow: '0 0 0 0 transparent' },
            { opacity: 1, boxShadow: '0 0 26px 8px ' + c, offset: 0.15 },
            { opacity: 1, boxShadow: '0 0 0 0 transparent' }
          ], { duration: GLOW_MS * speed, easing: 'cubic-bezier(0.16, 1, 0.3, 1)', fill: 'both' });
        }
        move(ui.badge, [{ opacity: 0, transform: 'scale(0.7)' }, { opacity: 1, transform: 'none' }], { dur: ms('--dur-standard', 200) });
        return drew;
      }

      // The pill comes out from beside the picture, toward the middle of the
      // bar; Calm fades it in place.
      function showPill() {
        var l = words();
        ui.live.textContent = l.text + ' is ready. ' + l.hint + '.';
        var w = ui.pill.offsetWidth;
        var from = 'inset(0 0 0 ' + Math.max(0, w - 44) + 'px round 22px)';
        var to = 'inset(0 0 0 0 round 22px)';
        stage = 'pill';
        return move(ui.pill, [{ clipPath: from, opacity: 1 }, { clipPath: to, opacity: 1 }],
          { dur: ms('--dur-large', 280), ease: token('--ease-slide', EASE_SLIDE), calm: [{ opacity: 0 }, { opacity: 1 }] });
      }

      // The pill waits for two seconds without a keystroke in something the
      // player is writing in. The check repeats rather than trusting one timer.
      function whenIdle(then) {
        clearTimeout(idleTimer);
        var left = IDLE_MS - (Date.now() - lastKey);
        if (left <= 0) { then(); return; }
        idleTimer = setTimeout(function () { whenIdle(then); }, left + 15);
      }

      function arrive() {
        // On the story itself there is nothing to announce.
        if (STORY_PATH.test(W.location.pathname)) { pending = []; return; }
        if (!alive || !pending.length || opening) return;
        loadCSS(cssAttr).then(function () {
          if (!alive || !pending.length) return;
          if (!ui) ui = build();
          words();
          place();
          if (stage === 'idle') {
            stage = 'ring';
            showRing().then(function () {
              if (!alive || !ui) return;
              stage = 'ringed';
              whenIdle(function () { if (alive && ui && stage === 'ringed') showPill(); });
            });
          } else {
            words();
            if (stage === 'pill') ui.live.textContent = label(pending).text + ' is ready.';
          }
        });
      }

      function clear(fade) {
        clearTimeout(idleTimer);
        var u = ui;
        ui = null;
        stage = 'idle';
        if (!u) return Promise.resolve();
        var parts = [u.halo, u.ring, u.badge, u.pill];
        var done = Promise.all(parts.map(function (n) {
          return fade ? move(n, [{ opacity: 1 }, { opacity: 0 }], { dur: ms('--dur-standard', 200), ease: token('--ease-in', 'ease-in'), same: true }) : Promise.resolve();
        }));
        return done.then(function () { if (u.root.parentNode) u.root.parentNode.removeChild(u.root); });
      }

      // Later puts the pill away for this session. The card on the hero's page
      // stays, and the story is still there to open from it.
      function putAway() {
        pending.forEach(function (a) { remember(a.id); });
        pending = [];
        clear(true);
      }

      // navigate goes to the story; a plain load, so the browser's own leave
      // prompt still guards anything unsaved.
      function navigate(url) {
        try { W.sessionStorage.setItem(BLOOM_KEY, url.split('/').pop()); } catch (e) { /* private window */ }
        W.location.assign(url);
        // The player can refuse to leave unsaved work, and the browser tells
        // no one; a page still here after this long is given back.
        clearTimeout(leaveTimer);
        leaveTimer = setTimeout(stay, LEAVE_MS);
      }

      // stay undoes a leave that did not happen (refused, or this page shown
      // again by Back): the cover goes and the pill works again.
      function stay() {
        clearTimeout(leaveTimer);
        (leaving || []).forEach(function (n) { if (n.parentNode) n.parentNode.removeChild(n); });
        leaving = null;
        if (!opening) return;
        opening = false;
        try { W.sessionStorage.removeItem(BLOOM_KEY); } catch (e) { /* private window */ }
        clear(false).then(function () { if (alive && pending.length) arrive(); });
      }
      function onShow(e) { if (e.persisted) stay(); }
      W.addEventListener('pageshow', onShow);

      // The player's picture, as the story's title will show it.
      function portraitClone(a) {
        var p = el('div', 'lua-portrait');
        p.style.left = a.x + 'px';
        p.style.top = a.y + 'px';
        p.style.width = a.w + 'px';
        p.style.height = a.h + 'px';
        var src = a.node;
        if (src) {
          var img = src.querySelector('img');
          if (img) { var c = img.cloneNode(false); c.alt = ''; p.appendChild(c); }
          else p.textContent = (src.textContent || '').trim();
        }
        p.style.fontSize = Math.max(10, a.w * 0.36) + 'px';
        return p;
      }

      // Where the story puts the picture: centred, above its title, 3.5rem
      // across, under the progress bar and the stage's own top margin
      // (level_up_story.css). The story page draws it there itself.
      function portraitSpot() {
        var rem = parseFloat(W.getComputedStyle(document.documentElement).fontSize) || 16;
        var size = 3.5 * rem;
        var top = 1.25 * rem + 3 + 2 * rem + 0.06 * (W.innerHeight || 800);
        return { x: (W.innerWidth || 0) / 2 - size / 2, y: top, size: size };
      }

      // The pill grows into the story: the story's dark opens out of the pill
      // to the whole window while the picture travels to the title, then the
      // story page loads under it. Unsaved work, Calm and Off skip the travel.
      function openStory() {
        if (opening || !pending.length || !ui) return;
        opening = true;
        clearTimeout(idleTimer);
        // The Director may have taken it back since the pill came up.
        stillOffered().then(function (ids) {
          if (!alive) return;
          if (ids) pending = pending.filter(function (p) { return ids.indexOf(p.id) >= 0; });
          if (pending.length) { grow(); return; }
          opening = false;
          if (ui) ui.live.textContent = 'That level-up is no longer offered.';
          clear(true);
        });
      }

      // The ids still on offer, or null when that could not be read (the
      // story page then says so itself).
      function stillOffered() {
        return C.apiFetch('/campaigns/' + encodeURIComponent(campaignId) + '/level-ups/mine').then(function (res) {
          if (!res.ok) return null;
          return res.json().then(function (body) {
            return rowsOf(body).map(arrival).filter(Boolean).map(function (r) { return r.id; });
          });
        }).catch(function () { return null; });
      }

      function grow() {
        if (!ui) { opening = false; return; }
        var a = pending[0];
        var url = storyURL(campaignId, a.id);
        var dirty = !!(C && C.isDirty && C.isDirty());
        if (dirty || level() === 'off') { navigate(url); return; }
        var u = ui;
        var r = u.pill.getBoundingClientRect();
        var vw = W.innerWidth, vh = W.innerHeight;
        var cover = el('div', 'lua-grow');
        cover.setAttribute('aria-hidden', 'true');
        document.body.appendChild(cover);
        var dur = ms('--dur-bloom', 360);
        var ease = token('--ease-bloom', EASE_SLIDE);
        var start = 'inset(' + r.top + 'px ' + (vw - r.right) + 'px ' + (vh - r.bottom) + 'px ' + r.left + 'px round 22px)';
        var end = 'inset(0px 0px 0px 0px round 0px)';
        var moves = [
          move(cover, [{ clipPath: start, opacity: 1 }, { clipPath: end, opacity: 1 }], { dur: dur, ease: ease, calm: [{ opacity: 0 }, { opacity: 1 }] }),
          move(u.pill, [{ opacity: 1 }, { opacity: 0 }], { dur: ms('--dur-standard', 200), same: true })
        ];
        [u.ring, u.halo, u.badge].forEach(function (n) { n.style.visibility = 'hidden'; });
        var anchor = u.anchor || anchorRect();
        var por = portraitClone(anchor);
        document.body.appendChild(por);
        leaving = [cover, por];
        var spot = portraitSpot();
        var size = spot.size;
        if (level() === 'full' && por.animate) {
          var s = size / anchor.w;
          var dx = spot.x + size / 2 - (anchor.x + anchor.w / 2);
          var dy = spot.y + size / 2 - (anchor.y + anchor.h / 2);
          moves.push(move(por, [{ opacity: 1, transform: 'none' }, { opacity: 1, transform: 'translate(' + dx + 'px,' + dy + 'px) scale(' + s + ')' }], { dur: dur, ease: ease }));
        } else {
          por.style.left = spot.x + 'px';
          por.style.top = spot.y + 'px';
          por.style.width = por.style.height = size + 'px';
          por.style.fontSize = size * 0.36 + 'px';
          moves.push(move(por, [{ opacity: 0 }, { opacity: 1 }], { dur: ms('--dur-standard', 200) }));
        }
        Promise.all(moves).then(function () { navigate(url); });
      }

      function catchUp() {
        C.apiFetch('/campaigns/' + encodeURIComponent(campaignId) + '/level-ups/mine').then(function (res) {
          if (!res.ok) throw new Error('status ' + res.status);
          return res.json();
        }).then(function (body) {
          var any = false;
          rowsOf(body).forEach(function (r) { if (add(arrival(r))) any = true; });
          if (any) arrive();
        }).catch(function () { /* the next message or reconnect tries again */ });
      }

      function connect() {
        if (!alive || typeof W.WebSocket !== 'function') return;
        var url = (W.location.protocol === 'https:' ? 'wss:' : 'ws:') + '//' + W.location.host + '/ws?campaign=' + encodeURIComponent(campaignId);
        var sock;
        try { sock = new W.WebSocket(url); } catch (e) { return; }
        ws = sock;
        sock.addEventListener('open', function () {
          // A reconnect asks what it missed; the first open was covered at load.
          if (wsDelay) catchUp();
          ever = true;
          wsDelay = 0;
        });
        sock.addEventListener('message', function (ev) {
          var msg;
          try { msg = JSON.parse(ev.data); } catch (e) { return; }
          var a = fromMessage(msg, campaignId);
          // Sent again (the Director asked for a change): Later no longer holds.
          if (a) forget(a.id);
          if (add(a)) arrive();
        });
        sock.addEventListener('error', function (e) { if (e.preventDefault) e.preventDefault(); });
        sock.addEventListener('close', function () {
          if (ws !== sock) return;
          ws = null;
          // The first socket never opening means not signed in: nothing to
          // follow. Once one has opened, a retry that fails (the server
          // restarting, the network gone) keeps retrying with the backoff.
          if (!alive || !ever) return;
          wsDelay = Math.min(60000, (wsDelay || 1000) * 2);
          wsTimer = setTimeout(connect, wsDelay);
        });
      }

      connect();
      catchUp();

      host._luArrival = function () {
        alive = false;
        clearTimeout(wsTimer);
        clearTimeout(idleTimer);
        clearTimeout(leaveTimer);
        W.removeEventListener('pageshow', onShow);
        document.removeEventListener('keydown', noteKey, true);
        document.removeEventListener('input', noteKey, true);
        document.removeEventListener('compositionupdate', noteKey, true);
        document.removeEventListener('htmx:afterSettle', onNav);
        W.removeEventListener('resize', placeSoon);
        W.removeEventListener('scroll', placeSoon);
        if (ws) { var s = ws; ws = null; try { s.close(); } catch (e) { /* already closed */ } }
        clear(false);
      };
    },
    destroy: function (host) {
      if (host._luArrival) host._luArrival();
      host._luArrival = null;
    }
  });
})();
