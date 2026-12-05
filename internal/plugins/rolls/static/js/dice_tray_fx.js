/**
 * dice_tray_fx.js: the small touches drawn over a dice tray's surface (Chronicle.diceTrayFx).
 *
 *   var fx = Chronicle.diceTrayFx.create(el);   // a 2D canvas laid over el, under the name tags
 *   fx.set({ surface: 'pool', touch: true, glow: true, living: true });
 *   fx.land(x, y, size, strength);   // a die hits the surface (screen px inside el)
 *   fx.settle(x, y, size, colour);   // a die comes to rest
 *   fx.destroy();
 *
 * Art only: nothing here changes a roll, its value or who sees it. Each touch is a few hundred
 * milliseconds of fading marks in the surface's own material (dust off felt, a ripple on water, sparks
 * off the forge). The living surfaces move slowly on their own and stop while the page is hidden.
 * Motion settings win: under Off nothing is drawn, under Calm only the settle glow shows, at rest and
 * without movement. Only the canvas's pixels change, so the page never re-lays out.
 */
(function () {
  'use strict';
  var W = typeof window !== 'undefined' ? window : globalThis;
  W.Chronicle = W.Chronicle || {};

  function rgba(hex, a) { var n = parseInt(hex.slice(1), 16); return 'rgba(' + (n >> 16) + ',' + (n >> 8 & 255) + ',' + (n & 255) + ',' + a + ')'; }
  function ease(t) { return 1 - Math.pow(1 - t, 3); }

  // What a die kicks up on each surface, and what the surface does by itself.
  var TOUCH = {
    felt: { kind: 'dust', col: '#d6e8df' }, leather: { kind: 'dust', col: '#e0a58a' }, walnut: { kind: 'dust', col: '#d8b07a' },
    slate: { kind: 'chips', col: '#c3ccd6' }, parchment: { kind: 'dust', col: '#7a5a32' }, seachart: { kind: 'ripple', col: '#2f4f5e' },
    vellum: { kind: 'sigil', col: '#e2c36e' }, tavern: { kind: 'dust', col: '#d8a868' }, starfield: { kind: 'twinkle', col: '#dfe6ff' },
    pool: { kind: 'ripple', col: '#c8f5ef' }, forge: { kind: 'sparks', col: '#ffb25a' }, moss: { kind: 'dust', col: '#b7d27a' }
  };
  var LIVING = { starfield: 'stars', pool: 'shimmer', forge: 'embers', moss: 'fireflies' };

  function motionNow() {
    var m = document.documentElement.getAttribute('data-motion');
    if (m === 'off' || m === 'calm') return m;
    if (W.matchMedia && W.matchMedia('(prefers-reduced-motion: reduce)').matches) return 'off';
    return 'full';
  }

  function create(host, o) {
    o = o || {};
    var c = document.createElement('canvas'), g = c.getContext('2d');
    c.className = 'dtr-fx'; c.setAttribute('aria-hidden', 'true');
    c.style.cssText = 'position:absolute;inset:0;width:100%;height:100%;pointer-events:none';
    host.appendChild(c);
    var st = { surface: null, touch: false, glow: false, living: false }, marks = [], ambient = [], raf = 0, last = 0, dpr = 1, w = 0, h = 0, dead = false;
    var motion = o.motion || motionNow;

    function size() {
      dpr = Math.min(2, W.devicePixelRatio || 1); w = host.clientWidth; h = host.clientHeight;
      c.width = Math.max(2, Math.round(w * dpr)); c.height = Math.max(2, Math.round(h * dpr));
    }
    function kick() { if (!raf && !dead) { last = performance.now(); raf = requestAnimationFrame(tick); } }
    function livingOn() { return st.living && LIVING[st.surface] && motion() === 'full' && !document.hidden; }

    // ---------- One touch ----------
    function land(x, y, s, k) {
      if (!st.touch || motion() !== 'full') return;
      var T = TOUCH[st.surface] || TOUCH.felt, n, i, a;
      k = Math.max(0.3, Math.min(1, k == null ? 1 : k));
      if (T.kind === 'ripple') { for (i = 0; i < 3; i++) marks.push({ t: -i * 0.12, life: 1.1, kind: 'ring', x: x, y: y, r0: s * 0.5, r1: s * (1.6 + k), col: T.col, a: 0.55 * k }); }
      else if (T.kind === 'sigil') marks.push({ t: 0, life: 0.9, kind: 'sigil', x: x, y: y, r: s * 1.1, col: T.col, a: 0.7 * k });
      else {
        n = Math.round((T.kind === 'sparks' ? 14 : T.kind === 'twinkle' ? 8 : 10) * k);
        for (i = 0; i < n; i++) {
          a = Math.random() * 6.283;
          var sp = s * (T.kind === 'sparks' ? 2.6 + Math.random() * 2.4 : 0.9 + Math.random() * 1.2);
          marks.push({ t: 0, life: T.kind === 'sparks' ? 0.5 + Math.random() * 0.3 : 0.7 + Math.random() * 0.4, kind: T.kind, x: x, y: y, vx: Math.cos(a) * sp, vy: Math.sin(a) * sp, r: s * (0.04 + Math.random() * 0.06), col: T.col, a: 0.7 * k });
        }
      }
      kick();
    }
    function settle(x, y, s, col) {
      if (!st.glow) return;
      var m = motion();
      if (m === 'off') return;
      marks.push({ t: 0, life: m === 'calm' ? 1.2 : 1.1, kind: m === 'calm' ? 'still' : 'glow', x: x, y: y, r: s * 0.95, col: col || '#ffd27a', a: 0.6 });
      kick();
    }

    // ---------- Living surfaces ----------
    function seedAmbient() {
      ambient = [];
      var kind = LIVING[st.surface], i, n = kind === 'stars' ? 26 : kind === 'embers' ? 18 : kind === 'fireflies' ? 9 : 5;
      for (i = 0; i < n; i++) ambient.push({ x: Math.random(), y: Math.random(), p: Math.random() * 6.283, sp: 0.4 + Math.random() * 0.8 });
    }
    function drawAmbient(dt, now) {
      var kind = LIVING[st.surface], t = now / 1000;
      ambient.forEach(function (q) {
        q.p += dt * q.sp;
        if (kind === 'stars') {
          var tw = Math.max(0, Math.sin(q.p * 1.3)); if (tw < 0.6) return;
          var sx = q.x * w, sy = q.y * h, rr = (tw - 0.6) * 9;
          g.strokeStyle = 'rgba(230,236,255,' + (tw - 0.6) * 1.6 + ')'; g.lineWidth = 1;
          g.beginPath(); g.moveTo(sx - rr, sy); g.lineTo(sx + rr, sy); g.moveTo(sx, sy - rr); g.lineTo(sx, sy + rr); g.stroke();
        } else if (kind === 'embers') {
          q.y -= dt * 0.035 * q.sp; q.x += Math.sin(q.p) * dt * 0.01;
          if (q.y < -0.05) { q.y = 1.05; q.x = Math.random(); }
          var fl = 0.4 + 0.4 * Math.sin(q.p * 3);
          g.fillStyle = 'rgba(255,170,80,' + fl + ')'; g.beginPath(); g.arc(q.x * w, q.y * h, 1.6, 0, 6.3); g.fill();
        } else if (kind === 'fireflies') {
          var fx = (q.x + Math.sin(q.p * 0.7) * 0.03) * w, fy = (q.y + Math.cos(q.p * 0.5) * 0.03) * h, gl = Math.max(0, Math.sin(q.p * 1.7));
          var gr = g.createRadialGradient(fx, fy, 0, fx, fy, 9); gr.addColorStop(0, 'rgba(220,255,140,' + gl * 0.8 + ')'); gr.addColorStop(1, 'rgba(220,255,140,0)');
          g.fillStyle = gr; g.fillRect(fx - 9, fy - 9, 18, 18);
        } else if (kind === 'shimmer') {
          // Slow bands of light drifting across the water.
          var bx = ((q.x + t * 0.02 * q.sp) % 1.4 - 0.2) * w, lg = g.createLinearGradient(bx - w * 0.12, 0, bx + w * 0.12, 0);
          lg.addColorStop(0, 'rgba(200,245,240,0)'); lg.addColorStop(0.5, 'rgba(200,245,240,0.07)'); lg.addColorStop(1, 'rgba(200,245,240,0)');
          g.save(); g.translate(0, 0); g.transform(1, 0, -0.35, 1, 0, 0); g.fillStyle = lg; g.fillRect(bx - w * 0.12, 0, w * 0.24 + h, h); g.restore();
        }
      });
    }

    // ---------- Each frame ----------
    function drawMark(m) {
      var p = Math.max(0, m.t / m.life), e = ease(p), fade = 1 - p;
      if (m.t < 0) return;
      if (m.kind === 'ring') { g.strokeStyle = rgba(m.col, m.a * fade); g.lineWidth = 1.5; g.beginPath(); g.ellipse(m.x, m.y, m.r0 + (m.r1 - m.r0) * e, (m.r0 + (m.r1 - m.r0) * e) * 0.92, 0, 0, 6.3); g.stroke(); }
      else if (m.kind === 'sigil') {
        g.strokeStyle = rgba(m.col, m.a * fade); g.lineWidth = 1.4; g.beginPath(); g.arc(m.x, m.y, m.r, -1.57, -1.57 + 6.283 * Math.min(1, e * 1.6)); g.stroke();
        g.beginPath(); g.arc(m.x, m.y, m.r * 0.82, 1.57, 1.57 + 6.283 * Math.min(1, e * 1.6)); g.stroke();
      } else if (m.kind === 'glow' || m.kind === 'still') {
        var sw = m.kind === 'still' ? 1 : 0.7 + 0.5 * Math.sin(Math.min(1, p * 1.4) * 3.14), al = m.a * (m.kind === 'still' ? (p < 0.8 ? 1 : (1 - p) * 5) : fade);
        var gr = g.createRadialGradient(m.x, m.y, m.r * 0.5 * sw, m.x, m.y, m.r * 1.5 * sw); gr.addColorStop(0, rgba(m.col, 0)); gr.addColorStop(0.45, rgba(m.col, al * 0.55)); gr.addColorStop(1, rgba(m.col, 0));
        g.fillStyle = gr; g.beginPath(); g.arc(m.x, m.y, m.r * 1.6 * sw, 0, 6.3); g.fill();
      } else {
        var dx = m.vx * e * 0.35, dy = m.vy * e * 0.35;
        if (m.kind === 'sparks') { g.strokeStyle = rgba(m.col, Math.min(1, m.a * 1.4) * fade); g.lineWidth = 2; g.lineCap = 'round'; g.beginPath(); g.moveTo(m.x + dx * 0.55, m.y + dy * 0.55); g.lineTo(m.x + dx, m.y + dy); g.stroke(); }
        else if (m.kind === 'twinkle') { var rr = m.r * 3 * fade; g.strokeStyle = rgba(m.col, m.a * fade); g.lineWidth = 1; g.beginPath(); g.moveTo(m.x + dx - rr, m.y + dy); g.lineTo(m.x + dx + rr, m.y + dy); g.moveTo(m.x + dx, m.y + dy - rr); g.lineTo(m.x + dx, m.y + dy + rr); g.stroke(); }
        else { g.fillStyle = rgba(m.col, m.a * fade * (m.kind === 'chips' ? 1 : 0.6)); g.beginPath(); g.arc(m.x + dx, m.y + dy, m.r * (m.kind === 'dust' ? 1 + e : 1), 0, 6.3); g.fill(); }
      }
    }
    function tick(now) {
      raf = 0; if (dead) return;
      var dt = Math.min(0.05, (now - last) / 1000); last = now;
      if (c.width !== Math.round(host.clientWidth * dpr)) size();
      g.setTransform(dpr, 0, 0, dpr, 0, 0); g.clearRect(0, 0, w, h);
      var live = livingOn();
      if (live) drawAmbient(dt, now);
      marks = marks.filter(function (m) { m.t += dt; if (m.t >= m.life) return false; drawMark(m); return true; });
      if (marks.length || live) raf = requestAnimationFrame(tick);
    }
    function onVis() { if (!document.hidden) kick(); }
    document.addEventListener('visibilitychange', onVis);
    size();

    return {
      el: c,
      set: function (v) {
        var was = st.surface;
        Object.keys(v || {}).forEach(function (k) { if (k in st) st[k] = v[k]; });
        if (st.surface !== was || !ambient.length) seedAmbient();
        size(); kick();
      },
      land: land, settle: settle,
      destroy: function () { dead = true; if (raf) cancelAnimationFrame(raf); document.removeEventListener('visibilitychange', onVis); if (c.parentNode) c.parentNode.removeChild(c); }
    };
  }

  W.Chronicle.diceTrayFx = { create: create, TOUCH: TOUCH, LIVING: LIVING };
})();
