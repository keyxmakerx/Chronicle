/**
 * npc_talk.js - puts a talk with an NPC on this person's screen.
 * Mounted once per campaign page by the layout, outside #main-content so it
 * outlives boosted navigation, for members of a campaign whose game system has
 * rules for a negotiation.
 *
 * `talk.changed` on the campaign's socket carries nothing: each page asks
 * GET /campaigns/:id/talk for what its own viewer may see, on load, on every
 * change and after a reconnect. The drawing (npc_talk_view.js) and its
 * stylesheet are fetched with the first talk, so other pages never pay for it.
 *
 * Going to another page steps the viewer away from the talk; a pill leads
 * back, and being asked to roll brings the talk back by itself.
 */
(function () {
  'use strict';

  var W = window, C = W.Chronicle;
  if (!C || !C.register) return;

  var CSS_PATH = '/static/css/npc_talk.css';
  var cssLoad = null;
  // Only the version token is read from the page.
  C.talkStyles = function () {
    if (cssLoad) return cssLoad;
    var mount = document.querySelector('[data-widget="npc-talk"]');
    var m = /\?v=([A-Za-z0-9._-]{1,80})$/.exec((mount && mount.getAttribute('data-css-src')) || '');
    cssLoad = new Promise(function (resolve) {
      var l = document.createElement('link');
      l.rel = 'stylesheet';
      l.href = CSS_PATH + (m ? '?v=' + encodeURIComponent(m[1]) : '');
      l.onload = l.onerror = function () { resolve(); };
      document.head.appendChild(l);
    });
    return cssLoad;
  };

  Chronicle.register('npc-talk', {
    init: function (el) {
      var cid = el.getAttribute('data-campaign-id');
      if (!cid) return;
      var base = '/campaigns/' + encodeURIComponent(cid) + '/talk';
      var AWAY = 'chronicle.talk.away.' + cid;
      var alive = true, asked = 0, stage = null, side = '', pill = null, ws = null, ever = false, delay = 0, timer = 0, now = null;

      function awayFrom() { try { return W.sessionStorage.getItem(AWAY) || ''; } catch (e) { return ''; } }
      function setAway(v) {
        try { if (v) W.sessionStorage.setItem(AWAY, v); else W.sessionStorage.removeItem(AWAY); } catch (e) { /* private window */ }
      }
      // Which talk, and which roll in it, the viewer stepped away from.
      function mark(m) { return (m.entityId || m.name || '') + '|' + (m.ask ? m.ask.id : ''); }
      function isAway(m) {
        var was = awayFrom();
        if (!was) return false;
        var is = mark(m).split('|');
        was = was.split('|');
        return was[0] === is[0] && (!is[1] || is[1] === was[1]);
      }

      function dropPill() { if (pill) pill.remove(); pill = null; }
      function dropStage() { if (stage) stage.destroy(); stage = null; side = ''; }

      function stepAway() {
        if (!now) return;
        setAway(mark(now));
        dropStage();
        showPill();
      }
      function showPill() {
        dropPill();
        C.talkStyles().then(function () {
          if (!alive || pill || stage || !now || !isAway(now)) return;
          pill = document.createElement('button');
          pill.type = 'button';
          pill.className = 'tks-pill';
          pill.textContent = 'Back to the talk';
          pill.addEventListener('click', function () { setAway(''); refresh(); });
          document.body.appendChild(pill);
        });
      }

      function refresh() {
        var mine = ++asked;
        return C.apiFetch(base).then(function (res) {
          if (!res.ok) throw new Error('status ' + res.status);
          return res.json();
        }).then(function (m) {
          if (!alive || mine !== asked) return null;
          if (!m || (!m.on && !m.entityId)) {
            now = null;
            setAway('');
            dropPill();
            // A roll still on show stays until its player closes it.
            if (stage && stage.ended) stage.ended(dropStage); else dropStage();
            return null;
          }
          now = m;
          if (isAway(m)) { dropStage(); showPill(); return null; }
          setAway('');
          dropPill();
          return Promise.all([C.widgetReady('npc-talk-box'), C.talkStyles()]).then(function () {
            if (!alive || mine !== asked || !C.talkView) return;
            var want = m.director && m.entityId ? 'director:' + m.entityId : 'player';
            if (side !== want) {
              dropStage();
              side = want;
              stage = want === 'player' ? C.talkView.player(cid, stepAway) : C.talkView.director(cid, m.entityId, { away: stepAway });
            }
            stage.show(m);
          });
        }).catch(function () { /* the next change or reconnect tries again */ });
      }

      function connect() {
        if (!alive || typeof W.WebSocket !== 'function') return;
        var url = (W.location.protocol === 'https:' ? 'wss:' : 'ws:') + '//' + W.location.host + '/ws?campaign=' + encodeURIComponent(cid);
        var sock;
        try { sock = new W.WebSocket(url); } catch (e) { return; }
        ws = sock;
        sock.addEventListener('open', function () {
          if (delay) changed();
          ever = true;
          delay = 0;
        });
        sock.addEventListener('message', function (ev) {
          var msg;
          try { msg = JSON.parse(ev.data); } catch (e) { return; }
          if (msg && msg.type === 'talk.changed' && msg.campaignId === cid) changed();
        });
        sock.addEventListener('error', function (e) { if (e.preventDefault) e.preventDefault(); });
        sock.addEventListener('close', function () {
          if (ws !== sock) return;
          ws = null;
          // The first socket never opening means not signed in: nothing to
          // follow. Once one has opened, a retry that fails (the server
          // restarting, the network gone) keeps retrying with the backoff.
          if (!alive || !ever) return;
          delay = Math.min(60000, (delay || 1000) * 2);
          timer = setTimeout(connect, delay);
        });
      }
      function changed() {
        refresh();
        // The box on the NPC's page listens for this.
        W.dispatchEvent(new CustomEvent('chronicle:talk-changed'));
      }

      // Leaving for another page is leaving the talk's screen, not the talk.
      function onNavigated() { if (stage) stepAway(); }
      function onLink(e) {
        var a = e.target && e.target.closest ? e.target.closest('a[href]') : null;
        if (!stage || !a || e.defaultPrevented || e.button || e.metaKey || e.ctrlKey || e.shiftKey || a.target === '_blank') return;
        if ((a.getAttribute('href') || '').charAt(0) !== '#') stepAway();
      }
      W.addEventListener('chronicle:talk-did', refresh);
      W.addEventListener('chronicle:navigated', onNavigated);
      document.addEventListener('click', onLink);

      connect();
      refresh();

      el._npcTalk = function () {
        alive = false;
        clearTimeout(timer);
        if (ws) { var s = ws; ws = null; try { s.close(); } catch (e) { /* already closed */ } }
        dropStage();
        dropPill();
        W.removeEventListener('chronicle:talk-did', refresh);
        W.removeEventListener('chronicle:navigated', onNavigated);
        document.removeEventListener('click', onLink);
      };
    },
    destroy: function (el) {
      if (el._npcTalk) el._npcTalk();
      el._npcTalk = null;
    }
  });
})();
