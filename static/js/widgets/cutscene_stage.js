/**
 * cutscene_stage.js — plays the Cut scenes the Director shows to this player.
 * Mounted once per campaign page by the layout (outside #main-content, so it
 * outlives boosted navigation) when the Cut scenes add-on is on.
 *
 * It listens on the campaign's socket: `cutscene.show` takes over the screen
 * with the engine, `cutscene.stop` ends it. At a moment the player's answer
 * goes to the answer route; `cutscene.moment_answering` says who else is
 * answering and `cutscene.moment_go` lets the moment go with the lines that
 * joined the story. On the Director's own screens `cutscene.moment_answer`
 * raises `cutscene-moment` on the body, which redraws the scene page's
 * moments panel. The socket replays nothing, so on load and after a dropped
 * connection it asks for this player's showings once and plays one shown in
 * the last two minutes that they have not watched (they opened the page, or
 * changed page, mid-scene), or one still holding on a moment, with what
 * they already answered there.
 *
 * A live showing that ends by waiting folds into the header's Table tab
 * (the engine's foldTo), and after any close of a live showing a small note
 * under that tab says where to watch it again. A replay from the Tonight list
 * has neither: that player already knows where it is.
 *
 * The engine (cutscene_engine.js) loads on first use. Chronicle.cutscenes.watch
 * lets the Table's Tonight list play a showing again.
 */
(function () {
  'use strict';

  // A showing this recent, unwatched and not stopped plays when the page
  // opens; a stopped one is the Director calling it off, so it waits in the
  // Watch again list instead.
  var RECENT_MS = 2 * 60 * 1000;

  // pickRecent returns the showing to play now from the newest-first list of
  // this player's showings, or null. One still holding on a moment waits on
  // this player, so it plays however long ago it began and whether or not
  // they watched it.
  function pickRecent(rows, now) {
    if (!Array.isArray(rows)) return null;
    for (var i = 0; i < rows.length; i++) {
      var r = rows[i];
      if (!r || !r.showingId || r.stopped) continue;
      var shown = Date.parse(r.shownAt), until = Date.parse(r.rewatchUntil);
      if (!isNaN(until) && until <= now) continue;
      if (r.holding) return r;
      if (r.watched) continue;
      if (isNaN(shown) || now - shown > RECENT_MS || now - shown < -RECENT_MS) continue;
      return r;
    }
    return null;
  }

  // whoText is the quiet line under a moment's question: who else is
  // answering. A moment one person answers is theirs once they start; one
  // that asks for a roll says they are rolling.
  function whoText(names, one, rolling) {
    if (!names.length) return '';
    if (one) return names[0] + ' is answering this one.';
    var doing = rolling ? 'rolling' : 'adding to the story';
    if (names.length === 1) return names[0] + ' is ' + doing + '\u2026';
    var last = names[names.length - 1];
    return names.slice(0, -1).join(', ') + ' and ' + last + ' are ' + doing + '\u2026';
  }

  // List responses are a bare array or {data, total}.
  function rowsOf(body) {
    if (Array.isArray(body)) return body;
    return body && Array.isArray(body.data) ? body.data : [];
  }

  // centreOf is the middle of a box, or null for one with no size (a hidden
  // button), which is where a scene can neither fold nor point.
  function centreOf(r) {
    if (!r || !(r.width > 0) || !(r.height > 0)) return null;
    return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
  }

  // hintLayout places the note: its right edge sits a little past the icon's
  // centre so the arrow, which keeps a fixed distance from that edge, points
  // at it; the note is kept inside the window and the arrow follows the icon.
  var HINT_ARROW = 26.5, HINT_EDGE = 8;
  function hintLayout(centre, width, viewport) {
    var left = centre.x + HINT_ARROW - width;
    left = Math.max(HINT_EDGE, Math.min(left, viewport - width - HINT_EDGE));
    var arrow = Math.max(10, Math.min(centre.x - left - 4.5, width - 19));
    return { left: Math.round(left), arrow: Math.round(arrow) };
  }

  var api = { pickRecent: pickRecent, rowsOf: rowsOf, whoText: whoText, RECENT_MS: RECENT_MS, centreOf: centreOf, hintLayout: hintLayout };
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  if (typeof document === 'undefined') return;

  var W = window;
  var C = W.Chronicle;

  // Only the version token is read from the page; the path is fixed here, so
  // a changed attribute can never point the loader at another script.
  var ENGINE_PATH = '/static/js/cutscene_engine.js';
  var engineLoad = null;
  function loadEngine(attr) {
    if (W.ChronicleCutscene) return Promise.resolve(W.ChronicleCutscene);
    if (engineLoad) return engineLoad;
    var m = /\?v=([A-Za-z0-9._-]{1,80})$/.exec(attr || '');
    var src = ENGINE_PATH + (m ? '?v=' + encodeURIComponent(m[1]) : '');
    engineLoad = new Promise(function (resolve, reject) {
      var s = document.createElement('script');
      s.src = src;
      s.onload = function () {
        if (!W.ChronicleCutscene) { reject(new Error('engine missing')); return; }
        loadEffects(m ? '?v=' + encodeURIComponent(m[1]) : '').then(function () { resolve(W.ChronicleCutscene); });
      };
      s.onerror = function () { var e = new Error('The scene could not be loaded. Check the connection and try again.'); e.plain = true; reject(e); };
      document.head.appendChild(s);
    }).catch(function (e) { engineLoad = null; throw e; });
    return engineLoad;
  }

  // The effects engine draws the scene's richer layers. It is optional: a
  // script that fails to load leaves the scene engine drawing everything.
  var FX_PATHS = ['/static/js/fx/core.js', '/static/js/fx/cutscene_fx.js'];
  function loadEffects(ver) {
    if (W.ChronicleCutsceneFX) return Promise.resolve();
    return FX_PATHS.reduce(function (p, path) {
      return p.then(function () {
        return new Promise(function (done) {
          var s = document.createElement('script');
          s.src = path + ver;
          s.onload = done; s.onerror = done;
          document.head.appendChild(s);
        });
      });
    }, Promise.resolve());
  }

  // The note's look is the dark tooltip of the style kit, so it reads the
  // same over any page theme; it sits above the page but under a scene.
  var HINT_CSS = [
    '.cs-hint{position:fixed;z-index:2147482000;box-sizing:border-box;padding:7px 11px;border-radius:8px;background:#111827;border:1px solid rgba(255,255,255,.12);color:#e5e7eb;font:400 12.5px/1.3 system-ui,-apple-system,"Segoe UI",sans-serif;box-shadow:0 8px 24px rgba(0,0,0,.45);white-space:nowrap;pointer-events:none}',
    '.cs-hint b{font-weight:600}',
    '.cs-hint-arrow{position:absolute;top:-5px;width:9px;height:9px;background:#111827;border-left:1px solid rgba(255,255,255,.12);border-top:1px solid rgba(255,255,255,.12);transform:rotate(45deg)}',
    '.cs-hint-ring{position:fixed;z-index:2147482000;box-sizing:border-box;border-radius:50%;box-shadow:0 0 0 2px rgba(165,180,252,.9);pointer-events:none}'
  ].join('');
  function injectHintStyle() {
    if (document.getElementById('cs-hint-style')) return;
    var st = document.createElement('style');
    st.id = 'cs-hint-style';
    st.textContent = HINT_CSS;
    document.head.appendChild(st);
  }

  function emit(name, detail) {
    try { W.dispatchEvent(new CustomEvent(name, { detail: detail })); } catch (e) { /* very old browser */ }
  }

  Chronicle.register('cutscene-stage', {
    init: function (el, config) {
      // Ids can look like numbers to boot.js's config parser.
      var campaignId = String(config.campaignId || '');
      var userId = String(config.userId || '');
      var engineSrc = el.getAttribute('data-engine-src') || '';
      // In an outside app's frame the app plays live scenes itself, so the
      // stage only plays one again from the Tonight list.
      var watchOnly = el.hasAttribute('data-cs-watch-only');
      if (!campaignId || !userId) return;
      injectHintStyle();
      var base = '/campaigns/' + encodeURIComponent(campaignId) + '/cutscenes';
      var alive = true, ws = null, wsTimer = null, wsDelay = 0, ever = false;
      var current = null;
      var marked = {};

      function seen(id) {
        try { return W.sessionStorage.getItem('chronicle.cutscene.' + id) === '1'; } catch (e) { return false; }
      }
      function remember(id) {
        try { W.sessionStorage.setItem('chronicle.cutscene.' + id, '1'); } catch (e) { /* private window */ }
      }

      function markWatched(id) {
        remember(id);
        if (marked[id]) return;
        marked[id] = true;
        C.apiFetch(base + '/showings/' + encodeURIComponent(id) + '/watched', { method: 'POST' }).then(function (res) {
          if (!res.ok) throw new Error('status ' + res.status);
          emit('chronicle:cutscene-watched', { showingId: id });
        }).catch(function () { marked[id] = false; });
      }

      // The Table tab the scene folds into and the note points at; null when
      // the page has none showing (a narrow window, an outside app's frame).
      function tabButton() { return document.querySelector('[data-tt-tab]'); }
      function tabPoint() {
        var b = tabButton();
        return b ? centreOf(b.getBoundingClientRect()) : null;
      }

      // Calm and Off keep the note and drop its movement and the ring.
      function calmMotion() {
        try {
          var m = document.documentElement.getAttribute('data-motion');
          if (m === 'calm' || m === 'off') return true;
          return !!(W.matchMedia && W.matchMedia('(prefers-reduced-motion: reduce)').matches);
        } catch (e) { return false; }
      }

      // The note under the Table tab: where to watch the scene again. It is a
      // status, never takes focus, and any click puts it away. Looks follow
      // the dark tooltip of the style kit (hairline border, small arrow
      // pointing up at the icon).
      var HINT_MS = 4000, hint = null, hintSoon = 0;
      // The note waits for the scene to leave, so it is never seen under it:
      // the fold takes 0.9 s, any other close fades in about half a second.
      function hintLater(folded) {
        clearTimeout(hintSoon);
        hintSoon = setTimeout(function () { hintSoon = 0; if (alive && !current) showHint(folded); }, folded ? 900 : 450);
      }
      function dropHint() {
        clearTimeout(hintSoon);
        hintSoon = 0;
        if (!hint) return;
        var h = hint;
        hint = null;
        clearTimeout(h.timer);
        document.removeEventListener('click', h.onClick, true);
        if (h.el.parentNode) h.el.parentNode.removeChild(h.el);
      }
      function fadeHint(h) {
        if (hint !== h) return;
        document.removeEventListener('click', h.onClick, true);
        h.el.style.opacity = '0';
        setTimeout(function () { if (hint === h) dropHint(); }, 520);
      }
      function showHint(ring) {
        var tab = tabButton();
        var centre = tab ? centreOf(tab.getBoundingClientRect()) : null;
        if (!centre) return;
        dropHint();
        var calm = calmMotion();
        var el = document.createElement('div');
        el.className = 'cs-hint';
        el.setAttribute('role', 'status');
        var arrow = document.createElement('span');
        arrow.className = 'cs-hint-arrow';
        arrow.setAttribute('aria-hidden', 'true');
        el.appendChild(arrow);
        el.appendChild(document.createTextNode('Watch it again any time: '));
        var b1 = document.createElement('b');
        b1.textContent = 'Table';
        var b2 = document.createElement('b');
        b2.textContent = 'Tonight';
        el.appendChild(b1);
        el.appendChild(document.createTextNode(' \u203a '));
        el.appendChild(b2);
        el.style.opacity = '0';
        el.style.transform = calm ? 'none' : 'translateY(4px)';
        el.style.transition = 'opacity .25s ease-out' + (calm ? '' : ',transform .25s ease-out');
        el.style.top = Math.round(tab.getBoundingClientRect().bottom + 9) + 'px';
        document.body.appendChild(el);
        var pos = hintLayout(centre, el.offsetWidth, W.innerWidth || document.documentElement.clientWidth);
        el.style.left = pos.left + 'px';
        arrow.style.left = pos.arrow + 'px';
        var h = { el: el, timer: 0, onClick: null };
        h.onClick = function () { dropHint(); };
        hint = h;
        document.addEventListener('click', h.onClick, true);
        h.timer = setTimeout(function () { fadeHint(h); }, HINT_MS);
        W.requestAnimationFrame(function () {
          if (hint !== h) return;
          el.style.opacity = '1';
          el.style.transform = 'none';
        });
        if (ring && !calm) pulseRing(tab);
      }

      // One 0.6 s ring round the Table icon when the scene ended by waiting;
      // it never loops and is gone afterwards.
      function pulseRing(tab) {
        var r = tab.getBoundingClientRect();
        if (typeof tab.animate !== 'function' || !(r.width > 0)) return;
        var ring = document.createElement('div');
        ring.className = 'cs-hint-ring';
        ring.setAttribute('aria-hidden', 'true');
        ring.style.left = r.left + 'px';
        ring.style.top = r.top + 'px';
        ring.style.width = r.width + 'px';
        ring.style.height = r.height + 'px';
        document.body.appendChild(ring);
        // The owner's Motion speed retimes the ring like every other move.
        var ringMs = C.motionMs ? C.motionMs('--dur-arrive', 600) : 600;
        var a = ring.animate([{ transform: 'scale(1)', opacity: 1 }, { transform: 'scale(1.5)', opacity: 0 }], { duration: ringMs, easing: 'ease-out', fill: 'forwards' });
        var gone = function () { if (ring.parentNode) ring.parentNode.removeChild(ring); };
        a.onfinish = gone;
        setTimeout(gone, ringMs + 200);
      }

      // answer sends this player's answer at moment i of showing id; a
      // refusal rejects with the server's words, which a person may read.
      function answer(id, i, ans) {
        var fd = new FormData();
        fd.append('way', ans.way);
        fd.append('text', ans.text || '');
        return C.apiFetch(base + '/showings/' + encodeURIComponent(id) + '/moments/' + i + '/answer', { method: 'POST', body: fd }).then(function (res) {
          if (res.ok) return res.json();
          return res.json().catch(function () { return null; }).then(function (j) {
            throw plain(j && j.message && res.status < 500 ? j.message : "That didn't send. Try again in a moment.");
          });
        });
      }

      // play takes over the screen with a showing; past (optional) is what
      // a late screen catches up on: the moments let go and its answers.
      function play(id, scene, name, past, live) {
        if (!alive || !scene) return Promise.resolve();
        // A scene taking over from another says nothing about the Table: the
        // new one is already covering the screen.
        if (current) { var was = current; current = null; was.live = false; was.run.stop(); }
        dropHint();
        var mine = { id: id, scene: scene, who: new Map(), live: !!live, run: { stop: function () { mine.cancelled = true; } } };
        current = mine;
        past = past || {};
        return loadEngine(engineSrc).then(function (CS) {
          if (!alive || mine.cancelled || current !== mine) return;
          mine.run = CS.play(document.body, scene, {
            label: name ? 'Cut scene: ' + name : 'Cut scene',
            released: Array.isArray(past.released) ? past.released : [],
            onAnswer: function (i, ans) { return answer(id, i, ans); },
            foldTo: tabPoint,
            onClose: function (why) {
              if (current === mine) current = null;
              if (mine.live && alive) hintLater(why === 'wait');
            }
          });
          (Array.isArray(past.answers) ? past.answers : []).forEach(function (a) {
            if (a && typeof a.moment === 'number' && mine.run.answered) mine.run.answered(a.moment, a);
          });
          markWatched(id);
        }, function (e) {
          if (current === mine) current = null;
          throw e;
        });
      }

      // Errors a person may read carry plain: true.
      function plain(msg) { var e = new Error(msg); e.plain = true; return e; }
      function fetchShowing(id) {
        return C.apiFetch(base + '/showings/' + encodeURIComponent(id)).then(function (res) {
          if (!res.ok) throw plain(res.status === 404 ? 'This scene can no longer be watched.' : 'The scene could not be read. Try again in a moment.');
          return res.json();
        });
      }

      // watch plays a showing again from the Tonight list.
      // live is true for a showing that is happening now (the page opened or
      // reloaded mid-scene), false for the Tonight list's replay.
      function watch(id, live) {
        return fetchShowing(id).then(function (s) {
          return play(String(s.showingId || id), s.scene, s.scene && s.scene.name, { released: s.released, answers: s.answers }, live);
        });
      }

      // A showing that began before this page could hear it.
      function catchUp() {
        C.apiFetch(base + '/mine').then(function (res) {
          if (!res.ok) throw new Error('status ' + res.status);
          return res.json();
        }).then(function (body) {
          var rows = rowsOf(body);
          emit('chronicle:cutscene-list', { rows: rows });
          if (watchOnly) return null;
          var r = pickRecent(rows, Date.now());
          if (!r || current || (!r.holding && seen(r.showingId))) return null;
          return watch(String(r.showingId), true);
        }).catch(function () { /* the next show or reconnect tries again */ });
      }

      // answering puts who else is answering under the question.
      function answering(id, i, uid, name) {
        if (!current || current.id !== id || !current.run.status || !uid) return;
        // Maps, not objects: the ids come off the socket, so a key such as
        // "__proto__" must stay a plain key.
        var who = current.who.get(i);
        if (!who) { who = new Map(); current.who.set(i, who); }
        who.set(String(uid), name || 'Someone');
        var names = Array.from(who.values());
        var m = current.scene && current.scene.moments && current.scene.moments[i];
        var one = !!(m && m.to === 'one');
        var rolling = !!(m && m.roll);
        current.run.status(i, whoText(names, one, rolling), one);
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
          if (!msg || msg.campaignId !== campaignId || !msg.payload) return;
          var p = msg.payload;
          if (msg.type === 'cutscene.show' && p.showingId && p.scene) {
            var id = String(p.showingId);
            emit('chronicle:cutscene-shown', { showingId: id });
            play(id, p.scene, p.scene.name, null, true).catch(function () { /* stays in the Tonight list to watch */ });
          } else if (msg.type === 'cutscene.stop' && p.showingId) {
            if (current && current.id === String(p.showingId)) { var c = current; current = null; c.run.stop(); }
          } else if (msg.type === 'cutscene.moment_answering' && p.showingId && typeof p.moment === 'number') {
            answering(String(p.showingId), p.moment, String(p.userId || ''), String(p.name || ''));
          } else if (msg.type === 'cutscene.moment_go' && p.showingId && typeof p.moment === 'number') {
            if (current && current.id === String(p.showingId) && current.run.go) current.run.go(p.moment, Array.isArray(p.lines) ? p.lines : []);
          } else if (msg.type === 'cutscene.moment_answer' && p.showingId) {
            // The Director's moments panel listens for this on the body.
            try { document.body.dispatchEvent(new CustomEvent('cutscene-moment', { bubbles: true, detail: { showingId: String(p.showingId), sceneId: String(p.sceneId || ''), moment: p.moment } })); } catch (e) { /* very old browser */ }
          }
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

      var replay = function (id) { return watch(id, false); };
      C.cutscenes = { watch: replay };
      if (!watchOnly) connect();
      catchUp();

      el._csStage = function () {
        alive = false;
        if (wsTimer) clearTimeout(wsTimer);
        if (ws) { var s = ws; ws = null; try { s.close(); } catch (e) { /* already closed */ } }
        if (current) { var c = current; current = null; c.run.stop(); }
        dropHint();
        if (C.cutscenes && C.cutscenes.watch === replay) C.cutscenes = null;
      };
    },
    destroy: function (el) {
      if (el._csStage) el._csStage();
      el._csStage = null;
    }
  });
})();
