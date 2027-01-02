/*
 * sky_gl.js: the painter of the realistic sky (window.SkyGL). sky_real.js
 * says which layers a moment has; this draws them with WebGL2, each with its
 * own small program over only the part of the pane it covers, into one
 * half-float picture that a last pass turns into the screen's colours.
 *
 *   - One canvas paints every sky on the page. A sky that gives a host element
 *     (hold.glHost) shows that canvas itself, so nothing is copied; any other
 *     sky is painted beside it on the same canvas and copied out.
 *   - Programs and pictures are asked for when a sky first needs them. Until
 *     the land, the clouds and the first programs are in, paint() returns
 *     false and the caller draws the basic sky (sky_2d.js), so a page never
 *     waits; what arrives later fades in.
 *   - The graphics card's own time is measured, not the time to ask it. A
 *     device that can't keep up is given a smaller picture, twice, and then
 *     the basic sky for the rest of the session.
 */
(function () {
  'use strict';
  /* Without its helpers there is no painted sky: SkyGL stays undefined and every sky draws the basic one, with one
     console line naming what is missing rather than a TypeError. */
  if (!window.SharedGL || !window.SkyReal) { if (window.console) console.error('[sky] gl_shared.js or sky_real.js is not loaded before sky_gl.js, so skies are drawn basic.'); return; }

  var GS = window.SharedGL, REAL = window.SkyReal, clamp = window.SkyWorld.clamp;
  var BASE = ['bake', 'sky', 'plate', 'land', 'sun', 'post'];
  var VERT = { bake: 'bake_vert', star: 'star_vert', sprite: 'sprite_vert', figure: 'sprite_vert' };
  function now() { return performance.now(); }

  /* ── The engine: programs, pictures and the two targets, on the sky's own context. ── */
  function Engine(C, touch) {
    var gl = C.gl, S = { gl: gl, canvas: C.canvas, lost: false };
    var par, progs, pics, small, vaoNone, spriteVao, spriteBuf, spriteLen, starVao, starN, hdr, bakeT, lut, noise, moons, frame = 0;

    function program(name) {
      var P = progs[name];
      if (!P) {
        var SH = window.SkyShaders, vs = '#version 300 es\nprecision highp float;\n' + SH[VERT[name] || 'quad_vert'];
        P = progs[name] = GS.program(gl, '#version 300 es\n' + SH.head + '\n' + SH[name], name, vs);
      }
      return P;
    }
    /* A program that is built and checked, or null while the browser still works on it. Without the extension that can
       say so, one is finished a turn, so the page is never held for all of them at once. */
    function built(name, wait) {
      var P = program(name);
      if (P.U) return P;
      if (par ? !gl.getProgramParameter(P.p, par.COMPLETION_STATUS_KHR) : !wait) return null;
      GS.finish(gl, P);
      return P;
    }
    function texture(filter, wrapS, wrapT) {
      var t = gl.createTexture(); gl.bindTexture(gl.TEXTURE_2D, t);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, filter); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, wrapS || gl.CLAMP_TO_EDGE); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, wrapT || gl.CLAMP_TO_EDGE);
      return t;
    }
    function target(w, h) {
      var t = texture(gl.LINEAR); gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA16F, w, h, 0, gl.RGBA, gl.HALF_FLOAT, null);
      var f = gl.createFramebuffer(); gl.bindFramebuffer(gl.FRAMEBUFFER, f); gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, t, 0);
      var ok = gl.checkFramebufferStatus(gl.FRAMEBUFFER) === gl.FRAMEBUFFER_COMPLETE; gl.bindFramebuffer(gl.FRAMEBUFFER, null);
      if (!ok && !gl.isContextLost()) throw new Error('This device cannot paint into a half-float picture.');
      return { t: t, f: f, w: w, h: h };
    }
    function build() {
      if (!gl.getExtension('EXT_color_buffer_float') && !gl.getExtension('EXT_color_buffer_half_float')) throw new Error('This device cannot paint into a half-float picture.');
      par = gl.getExtension('KHR_parallel_shader_compile');
      progs = {}; pics = {}; small = {}; moons = {}; hdr = null; lut = null; S.lutKey = ''; S.bakeKey = '';
      BASE.forEach(program);
      vaoNone = gl.createVertexArray();
      spriteVao = gl.createVertexArray(); spriteBuf = gl.createBuffer(); spriteLen = 0;
      gl.bindVertexArray(spriteVao); gl.bindBuffer(gl.ARRAY_BUFFER, spriteBuf);
      for (var i = 0; i < 4; i++) { gl.enableVertexAttribArray(i); gl.vertexAttribPointer(i, 4, gl.FLOAT, false, 64, i * 16); gl.vertexAttribDivisor(i, 1); }
      starVao = gl.createVertexArray(); var sb = gl.createBuffer(), stars = starField(); starN = stars.length / 4;
      gl.bindVertexArray(starVao); gl.bindBuffer(gl.ARRAY_BUFFER, sb); gl.bufferData(gl.ARRAY_BUFFER, stars, gl.STATIC_DRAW);
      gl.enableVertexAttribArray(0); gl.vertexAttribPointer(0, 4, gl.FLOAT, false, 0, 0);
      gl.bindVertexArray(null);
      bakeT = target(256, 128);
      noise = texture(gl.LINEAR_MIPMAP_LINEAR, gl.REPEAT, gl.REPEAT); raw(function () { gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, 256, 256, 0, gl.RGBA, gl.UNSIGNED_BYTE, noiseTile()); }); gl.generateMipmap(gl.TEXTURE_2D);
      small.none = texture(gl.LINEAR); raw(function () { gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, 1, 1, 0, gl.RGBA, gl.UNSIGNED_BYTE, new Uint8Array(4)); });
      gl.pixelStorei(gl.UNPACK_ALIGNMENT, 1);
    }
    /* Arrays and pictures go up as they are; a canvas comes with its alpha already multiplied in. */
    function raw(up) { gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, false); gl.pixelStorei(gl.UNPACK_COLORSPACE_CONVERSION_WEBGL, gl.NONE); up(); }

    /* ── Pictures. px is how many pixels across one lap are wanted: a small pane takes a half-size copy of the land, which
       is a quarter of the memory. ── */
    var queue = [], busy = false;
    function picture(name, px) {
      var p = pics[name];
      if (p && (p.full || !p.t || px <= 2800 || p.asked)) { p.used = frame; return p.t ? p : null; }
      if (!p) p = pics[name] = { t: null, at: 0, used: frame, full: true, wide: false };
      var big = !/^land_/.test(name) || px > 2800; p.asked = big; p.full = big;
      load(name, big, p); return p.t ? p : null;
    }
    function load(name, big, p) {
      var gen = C.gen, url = REAL.urlOf(name);
      function arrived(img) { if (C.gen !== gen || S.lost) { if (img.close) img.close(); return; } queue.push([name, img, p]); pump(); }
      function failed(e) {
        if (window.console) console.warn('[sky] picture missing:', name, e && e.message || '');
        /* Asked for again a minute later; without the land's picture the basic sky stands in. */
        setTimeout(function () { if (pics[name] === p && !p.t) delete pics[name]; }, 60000);
      }
      if (window.fetch && window.createImageBitmap) {
        var opt = { premultiplyAlpha: 'none', colorSpaceConversion: 'none' };
        /* Halved, 'low' is already the average of each four pixels; at 'high' Firefox fills the clear parts with colour. */
        fetch(url).then(function (r) { if (!r.ok) throw new Error(String(r.status)); return r.blob(); }).then(function (b) {
          return createImageBitmap(b, big ? opt : Object.assign({ resizeWidth: 2048, resizeQuality: 'low' }, opt)).catch(function () { return createImageBitmap(b); });
        }).then(arrived).catch(failed);
      } else { var im = new Image(); im.onload = function () { arrived(im); }; im.onerror = failed; im.src = url; }
    }
    /* One picture goes up at a time, a turn apart, so a slow device is never held by several. */
    function pump() {
      if (busy || !queue.length) return; busy = true;
      setTimeout(function () {
        busy = false; var q = queue.shift(); if (!q) return;
        if (!S.lost && !gl.isContextLost()) try { upload(q[0], q[1], q[2]); touch(); } catch (e) { if (window.console) console.warn('[sky] picture not uploaded', q[0], e); }
        if (q[1].close) q[1].close();
        pump();
      }, 0);
    }
    function upload(name, img, p) {
      var K = REAL.kindOf(name), t = texture(gl.LINEAR_MIPMAP_LINEAR, K.wrap === 'm' ? gl.MIRRORED_REPEAT : K.wrap === 'r' ? gl.REPEAT : gl.CLAMP_TO_EDGE);
      raw(function () { if (K.grey) gl.texImage2D(gl.TEXTURE_2D, 0, gl.R8, gl.RED, gl.UNSIGNED_BYTE, img); else gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, img); });
      gl.generateMipmap(gl.TEXTURE_2D);
      if (p.t) gl.deleteTexture(p.t); else p.at = now();
      p.t = t;
      /* Pictures of weathers long gone are let go. */
      var names = Object.keys(pics).filter(function (n) { return pics[n].t; });
      if (names.length > 26) { names.sort(function (a, b) { return pics[a].used - pics[b].used; }); if (pics[names[0]].used < frame - 100) { gl.deleteTexture(pics[names[0]].t); delete pics[names[0]]; } }
    }
    /* The sigils are drawn once from their paths: a bright line in a soft light. */
    function sigils() {
      if (small.sigils) return small.sigils;
      var g = REAL.SHEET.sigils, n = 96, cv = document.createElement('canvas'); cv.width = g[0] * n; cv.height = g[1] * n;
      var c = cv.getContext('2d'); c.lineCap = 'round'; c.lineJoin = 'round'; c.strokeStyle = '#fff';
      for (var i = 0; i < 12; i++) { c.setTransform(n / 13, 0, 0, n / 13, (i % g[0]) * n + n * 1.5 / 13, Math.floor(i / g[0]) * n + n * 1.5 / 13); [[1.5, .07], [.9, .14], [.32, 1]].forEach(function (q) { c.lineWidth = q[0]; c.globalAlpha = q[1]; c.stroke(window.SkyFX.sigilPath(i)); }); }
      var t = small.sigils = texture(gl.LINEAR_MIPMAP_LINEAR); gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, false); gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, cv); gl.generateMipmap(gl.TEXTURE_2D);
      return t;
    }
    /* A moon's own picture from the moon view, one for each design and phase. Sizes go up in steps, so a growing sky
       reuses a few. */
    function moonTex(M, dpr) {
      var px = Math.max(8, Math.ceil((M.sr || M.r) * 2 * dpr / 8) * 8), p = M.m.p, spec = M.spec, R = window.MOONR;
      var key = (M.mo.id != null ? M.mo.id : M.mo.name) + ':' + R.key(spec) + ':' + Math.round(((p % 1) + 1) % 1 * 120) % 120 + (M.blood ? ':b' : '') + ':' + px, m = moons[key];
      if (!m) {
        m = moons[key] = { t: texture(gl.LINEAR) };
        gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, true); gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, R.sprite(spec, p, px, { blood: !!M.blood }));
        var keys = Object.keys(moons); if (keys.length > 24) { keys.sort(function (a, b) { return (moons[a].used || 0) - (moons[b].used || 0); }); keys.slice(0, 8).forEach(function (k) { if (k !== key) { gl.deleteTexture(moons[k].t); delete moons[k]; } }); }
      }
      m.used = frame; return m.t;
    }
    try { build(); } catch (e) { throw e; }
    C.onLost(function () { S.lost = true; });
    C.onRestore(function () { S.lost = false; queue = []; try { build(); } catch (e) { S.err = e; } touch(); });

    /* Whether the first sky can be drawn: its programs and the pictures no sky looks right without. Asking also asks for
       them. */
    S.ready = function (F, k) {
      if (S.lost || S.err || gl.isContextLost()) return false;
      var ok = true; S.building = false;
      F.ops.forEach(function (op) { if (op.t && (op.must || op.p === 'plate')) { if (!wanted(op, F, k)) ok = false; } });
      for (var i = 0; i < BASE.length; i++) {
        var had = program(BASE[i]).U;
        if (!built(BASE[i], ok) || (!had && !par)) { S.building = ok; ok = false; break; }
      }
      return ok;
    };
    function wanted(op, F, k) { S.px = F.U.uP[1] * k * 13; return op.t === 'sigils' ? { t: sigils(), at: 0 } : picture(op.t, S.px); }
    S.has = function (name) { return !!picture(name, S.px || 0); };
    S.programs = function () { return progs; };

    var COMMON = ['uP', 'uT', 'uPx', 'uSunDir', 'uSunL', 'uSunHi', 'uSkyAmb', 'uMoonL', 'uMoonD', 'uWx', 'uSun', 'uFlash', 'uFire', 'uFireC'], UNIT = { uSky: 0, uNoise: 1, uTex: 2, uLut: 3 };
    function bind(unit, t) { gl.activeTexture(gl.TEXTURE0 + unit); gl.bindTexture(gl.TEXTURE_2D, t); }
    function use(name, F) {
      var P = built(name, true); if (!P) return null;
      gl.useProgram(P.p);
      if (P.frame !== frame) { P.frame = frame; COMMON.forEach(function (n) { GS.setU(gl, P, n, F.U[n]); }); for (var u in UNIT) GS.setU(gl, P, u, UNIT[u]); }
      return P;
    }
    function setAll(P, u) { for (var n in u) GS.setU(gl, P, n, u[n]); }

    /* One sky, into the canvas at (0, up) from its lower left, w x h pixels, painted at `scale` of that size. The canvas
       only grows. Returns false when it could not be drawn, and sets S.late when a program is still being
       built or a picture is fading in; one still on its way repaints the sky itself when it arrives. */
    S.draw = function (F, dpr, w, h, up, scale) {
      if (S.lost || gl.isContextLost()) return false;
      frame++; S.late = false;
      var U = F.U, sw = Math.max(1, Math.round(w * scale)), sh = Math.max(1, Math.round(h * scale));
      U.uPx = U.uP[0] / sw;
      if (!hdr || hdr.w < sw || hdr.h < sh) { var nw = Math.max(hdr ? hdr.w : 0, sw), nh = Math.max(hdr ? hdr.h : 0, sh); if (hdr) { gl.deleteTexture(hdr.t); gl.deleteFramebuffer(hdr.f); } hdr = target(nw, nh); }
      gl.disable(gl.BLEND); gl.disable(gl.SCISSOR_TEST); gl.bindVertexArray(vaoNone);
      bind(1, noise);
      /* The sky's own colour changes with the hour and the weather, not from frame to frame. */
      var key = U.sky.key + '|' + JSON.stringify(U.bake, short) + JSON.stringify([U.uP, U.uSunDir, U.uWx, U.uSkyAmb], short), P;
      if (key !== S.bakeKey) {
        if (!lut) { lut = texture(gl.LINEAR); S.lutKey = ''; }
        if (S.lutKey !== U.sky.key) { bind(3, lut); raw(function () { gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA16F, U.sky.view.w, U.sky.view.h, 0, gl.RGBA, gl.FLOAT, U.sky.view.data); }); S.lutKey = U.sky.key; }
        bind(0, small.none); bind(3, lut);
        gl.bindFramebuffer(gl.FRAMEBUFFER, bakeT.f); gl.viewport(0, 0, bakeT.w, bakeT.h);
        P = use('bake', F); if (!P) return false; setAll(P, U.bake); gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4); S.bakeKey = key;
      }
      bind(0, bakeT.t);
      gl.bindFramebuffer(gl.FRAMEBUFFER, hdr.f); gl.viewport(0, 0, sw, sh);
      gl.enable(gl.BLEND); gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
      var tNow = now();
      F.ops.forEach(function (op) {
        var pic = null, k = 1;
        if (op.t) { pic = wanted(op, F, w / U.uP[0]); if (!pic) { if (!op.optional) return; } else if (S.shown && pic.at && tNow - pic.at < 700) { k = (tNow - pic.at) / 700; S.late = true; } }
        P = use(op.p, F); if (!P) { S.late = true; return; }
        bind(2, op.moon ? moonTex(op.moon, dpr) : pic ? pic.t : small.none);
        if (op.u) setAll(P, op.u);
        if (op.p === 'sky') GS.setU(gl, P, 'uStars', [op.u.uStars[0], op.u.uStars[1], op.u.uStars[2] * k, pic ? 1 : 0]);
        else if (op.p === 'sun') GS.setU(gl, P, 'uSunS', [op.u.uSunS[0], pic ? 1 : 0, op.u.uSunS[2], op.u.uSunS[3]]);
        else if (op.ramp && k < 1) GS.setU(gl, P, 'uPm', [op.u.uPm[0], op.u.uPm[1], op.u.uPm[2] * k, op.u.uPm[3]]);
        if (op.stars) { gl.bindVertexArray(starVao); gl.drawArrays(gl.POINTS, 0, starN); gl.bindVertexArray(vaoNone); return; }
        if (op.s) {
          var data = op.s.length > spriteLen ? new Float32Array(Math.max(op.s.length, 16 * 256)) : S.sdata; S.sdata = data; data.set(op.s);
          gl.bindVertexArray(spriteVao); gl.bindBuffer(gl.ARRAY_BUFFER, spriteBuf); spriteLen = data.length; gl.bufferData(gl.ARRAY_BUFFER, data, gl.STREAM_DRAW);
          gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, op.s.length / 16); gl.bindVertexArray(vaoNone); return;
        }
        GS.setU(gl, P, 'uQ', op.q); gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
      });
      /* Out to the canvas, through the camera. */
      gl.disable(gl.BLEND); gl.bindFramebuffer(gl.FRAMEBUFFER, null);
      gl.viewport(0, up, w, h); bind(2, hdr.t);
      P = use('post', F); if (!P) return false;
      setAll(P, U.post); GS.setU(gl, P, 'uRes', [sw / w / hdr.w, sh / h / hdr.h, 0, up]); GS.setU(gl, P, 'uQ', [0, 0, U.uP[0], U.uP[1]]);
      gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
      S.shown = true;
      return true;
    };
    function short(k, v) { return typeof v === 'number' ? +v.toPrecision(4) : v; }
    /* How long the graphics card takes: from asking to its own word that it is done. */
    S.fence = function (done) {
      if (S.fencing || S.lost) return; S.fencing = true;
      var f = gl.fenceSync(gl.SYNC_GPU_COMMANDS_COMPLETE, 0), t0 = now(); gl.flush();
      (function poll() {
        setTimeout(function () {
          if (S.lost || gl.isContextLost()) { S.fencing = false; return; }
          var st = gl.clientWaitSync(f, 0, 0), ms = now() - t0;
          if (st === gl.TIMEOUT_EXPIRED && ms < 2000) return poll();
          gl.deleteSync(f); S.fencing = false; done(ms);
        }, 1);
      })();
    };
    return S;
  }

  /* A small tile the weather is made from: rain in red, snow in green, hail in blue, smooth noise in alpha. It repeats
     in both directions. */
  function noiseTile() {
    var N = 256, d = new Uint8Array(N * N * 4), r = window.MOONR.rng(77), i, x, y;
    function put(px, py, ch, v) { var o = ((((py % N) + N) % N) * N + ((px % N) + N) % N) * 4 + ch; d[o] = Math.max(d[o], v); }
    for (i = 0; i < 72; i++) { var rx = Math.floor((i + r()) * N / 72), ry = Math.floor(r() * N), len = 26 + r() * 62, br = .3 + .7 * r(); for (y = 0; y < len; y++) { var e = Math.sin(Math.PI * Math.pow(y / len, .7)) * br * 255; put(rx, ry + y, 0, e); if (br > .75) put(rx + 1, ry + y, 0, e * .45); } }
    for (i = 0; i < 100; i++) { var sx = ((i % 10) + r()) * N / 10, sy = (Math.floor(i / 10) + r()) * N / 10, R = .75 + 1.7 * r() * r() * r(), b = (.45 + .55 * r()) * 255; for (y = -5; y <= 5; y++) for (x = -5; x <= 5; x++) { var fx = Math.floor(sx) + x, fy = Math.floor(sy) + y; put(fx, fy, 1, b * Math.exp(-(Math.pow(fx - sx, 2) + Math.pow(fy - sy, 2)) / (R * R))); } }
    for (i = 0; i < 34; i++) { var hx = r() * N, hy = r() * N, hr = .9 + .9 * r(); for (y = -8; y <= 4; y++) for (x = -3; x <= 3; x++) { var qx = Math.floor(hx) + x, qy = Math.floor(hy) + y, dy = qy - hy; put(qx, qy, 2, 255 * Math.exp(-(Math.pow(qx - hx, 2) + Math.pow(dy < 0 ? dy * .7 : dy, 2)) / (hr * hr))); } }
    var a = new Float32Array(N * N), amp = .55;
    [4, 8, 16, 32].forEach(function (c) {
      var g = []; for (i = 0; i < c * c; i++) g.push(r());
      for (y = 0; y < N; y++) for (x = 0; x < N; x++) {
        var u = x / N * c, v = y / N * c, ix = Math.floor(u), iy = Math.floor(v), tx = u - ix, ty = v - iy; tx = tx * tx * (3 - 2 * tx); ty = ty * ty * (3 - 2 * ty);
        var jx = (ix + 1) % c, jy = (iy + 1) % c; a[y * N + x] += amp * ((g[iy * c + ix] * (1 - tx) + g[iy * c + jx] * tx) * (1 - ty) + (g[jy * c + ix] * (1 - tx) + g[jy * c + jx] * tx) * ty - .5);
      }
      amp *= .55;
    });
    for (i = 0; i < N * N; i++) d[i * 4 + 3] = clamp(.5 + a[i] * 1.35, 0, 1) * 255;
    return d;
  }
  /* The stars: a scatter over the whole turning sky, most of them faint, and a crowd along the Milky Way. */
  function starField() {
    var r = window.MOONR.rng(4242), out = [], i;
    function mag() { return Math.pow(r(), 5.0); }
    for (i = 0; i < 1500; i++) out.push(r() * 360, Math.pow(r(), .8) * 1.25, .12 + .88 * mag(), r());
    for (i = 0; i < 2200; i++) {
      var lon = r() * 360, a = lon * Math.PI / 180, mid = .46 + .3 * Math.sin(a + 1.1) + .05 * Math.sin(a * 2 + .3), wide = .13 + .05 * Math.sin(a * 1.5 + 2);
      var y = mid + (r() + r() + r() - 1.5) * wide * 1.3; if (y > 0) out.push(lon, y, .05 + .3 * Math.pow(r(), 2.2), r());
    }
    return new Float32Array(out);
  }

  /* ── The one painter every sky on the page shares. ── */
  var PAINTER = (function () {
    var P = { S: null, err: null, slow: GS.isSlow(), listeners: [], losses: 0, scale: 1, times: [], owner: null, own: [0, 0] }, wait = 0;
    function touch() { P.listeners.slice().forEach(function (fn) { try { fn(); } catch (e) { /* a gone sky */ } }); }
    P.touch = touch;
    /* The page has one slow-device verdict (gl_shared.js): a bench that found the device slow turns the skies basic too. */
    GS.onSlow(function () { P.slow = true; hide(); touch(); });
    function hide() { if (P.S && P.S.canvas.parentNode) P.S.canvas.parentNode.removeChild(P.S.canvas); P.owner = null; }
    P.hide = hide;
    P.get = function () {
      if (!P.err && !P.slow && !P.S) {
        if (!window.WebGL2RenderingContext || !window.SkyShaders) P.err = 'no-webgl2';
        else {
          var C = GS.open();
          if (!C) P.err = 'no-webgl2';
          else try { P.S = Engine(C, touch); REAL.onReady(P.S.has); C.onLost(lost); }
          catch (e) { P.err = e; if (window.console) console.warn('[sky] ' + (e && e.message || e) + ' The basic sky is drawn instead.'); }
        }
      }
      if (P.S && P.S.err) P.err = P.S.err;
      /* The basic 2D sky keeps its own projection once the painted sky can't run. */
      if (P.err || P.slow) { REAL.painted(false); return null; }
      return P.S.lost ? null : P.S;
    };
    /* Asked again shortly while programs are still being built, so the sky appears as soon as it can. */
    P.soon = function () { if (!wait) wait = setTimeout(function () { wait = 0; touch(); }, 60); };
    function giveUp() { P.slow = true; GS.markSlow(); hide(); touch(); }
    /* A browser short of graphics memory takes the context away; one that does it a second time while the page is in
       view gets the basic sky for the rest of the session rather than rebuilding the painter again and again. A loss in a
       hidden tab (a phone reclaiming a background tab) does not count. */
    function lost() { if (!document.hidden) P.losses++; if (P.losses >= 2) giveUp(); else touch(); }
    P.blank = function () { P.err = 'painted sky copied as empty'; if (window.console) console.warn('Sky: the painted sky came through empty here, so the basic sky is drawn instead.'); hide(); touch(); };
    /* The card's time for a moving sky, the middle one of a handful, so one busy moment doesn't count. Over SLOW_MS the
       picture is painted smaller; at half size and still over GIVE_UP_MS, the basic sky takes over. */
    P.SLOW_MS = 26; P.GIVE_UP_MS = 60; P.SAMPLES = 9;
    P.timed = function (ms) {
      if (P.slow || document.hidden || window.SkyGLAllowSoftware) return;
      P.times.push(ms); if (P.times.length < P.SAMPLES) return;
      var mid = P.times.sort(function (a, b) { return a - b; })[P.SAMPLES >> 1]; P.times = [];
      P.last = mid;
      if (mid <= P.SLOW_MS) return;
      if (P.scale > .5) P.scale = P.scale > .75 ? .75 : .5; else if (mid > P.GIVE_UP_MS) giveUp();
    };
    return P;
  })();

  /* paint(ctx, hold, st, dpr, oy, moving): paints st, the whole sky in the strip [oy, oy + st.H) of the pane (CSS px). With
     hold.glHost, an element behind ctx's canvas, the painter's own canvas is shown there and ctx is left clear for what
     lies over the sky; otherwise the picture is copied into ctx. Returns false when the painter can't yet or can't at
     all, so the caller draws the basic sky. */
  function paint(ctx, hold, st, dpr, oy, moving) {
    try { return painted(ctx, hold, st, dpr, oy, moving); }
    catch (e) {
      /* A program this device won't build, say: the basic sky from here on. A context lost half way comes back by itself. */
      var P = PAINTER;
      clearHost(hold);
      if (P.S && !P.S.lost && !P.S.gl.isContextLost()) { P.err = e; P.hide(); P.get(); if (window.console) console.warn('[sky] ' + (e && e.message || e) + ' The basic sky is drawn instead.'); }
      return false;
    }
  }
  function painted(ctx, hold, st, dpr, oy, moving) {
    var P = PAINTER, S = P.get(); if (!S) { if (hold.glOn) clearHost(hold); return false; }
    var F = REAL.layers(st);
    if (!hold.glOn && !S.ready(F, dpr)) { if (S.building) P.soon(); return false; }
    var w = Math.max(1, Math.round(st.W * dpr)), h = Math.max(1, Math.round(st.H * dpr)), host = hold.glHost;
    if (host && P.owner && P.owner !== hold && (!P.owner.glHost || !P.owner.glHost.isConnected)) P.owner = null;
    /* The header's sky lends the canvas to a pane, which is the bigger picture, and takes it back when the pane goes. */
    if (host && P.owner && P.owner !== hold && P.owner.glYields && !hold.glYields) { P.owner.glCss = null; P.owner = null; setTimeout(P.touch, 0); }
    var direct = !!host && (!P.owner || P.owner === hold), cv = S.canvas, up = 0;
    if (direct) { P.owner = hold; P.own = [Math.max(w, Math.round((hold.W || 0) * dpr)), Math.max(h, Math.round((hold.H || 0) * dpr))]; }
    else if (P.owner) up = P.own[1];
    if (cv.width < w || cv.height < h + up) { cv.width = Math.max(cv.width, w); cv.height = Math.max(cv.height, h + up); if (!direct && P.owner) setTimeout(P.touch, 0); }
    var t0 = now();
    if (!S.draw(F, dpr, w, h, up, P.scale)) return false;
    var y = Math.round((oy || 0) * dpr);
    if (direct) {
      if (cv.parentNode !== host) { cv.setAttribute('aria-hidden', 'true'); host.appendChild(cv); }
      /* The sky is the canvas's lower left corner; the host hides the rest of it. */
      var css = 'position:absolute;inset:auto;left:0;top:' + ((y + h - cv.height) / dpr) + 'px;width:' + cv.width / dpr + 'px;height:' + cv.height / dpr + 'px;display:block;max-width:none';
      if (hold.glCss !== css) cv.style.cssText = hold.glCss = css;
    } else {
      ctx.setTransform(1, 0, 0, 1, 0, 0);
      ctx.drawImage(cv, 0, cv.height - up - h, w, h, 0, y, w, h);
      /* The first copy is checked once: the sky is opaque, so a clear pixel is a failed copy. */
      if (!P.checked) {
        var cx = w >> 1, cy = y + (h >> 2), px = null;
        if (cx < ctx.canvas.width && cy >= 0 && cy < ctx.canvas.height) { P.checked = true; try { px = ctx.getImageData(cx, cy, 1, 1).data; } catch (e) { /* unreadable: trust the copy */ } if (px && px[3] === 0) { P.blank(); return false; } }
      }
    }
    hold.glOn = true; hold.glW = w; hold.glH = h;
    if (moving) S.fence(P.timed); else if (S.late) P.soon();
    P.cpu = now() - t0;
    return true;
  }
  function clearHost(hold) { hold.glOn = false; hold.glCss = null; if (PAINTER.owner === hold) PAINTER.hide(); }
  /* A sky that is going away gives the painter's canvas back. */
  function release(hold) { var had = PAINTER.owner === hold; clearHost(hold); if (had) PAINTER.touch(); }
  /* picture(hold, w, h): the picture just painted for hold as a small 2D canvas, for whoever has to read its colours; null
     when it was copied out and can be read there. Only good in the turn it was painted. */
  function picture(hold, w, h) {
    var P = PAINTER; if (!P.S || P.owner !== hold) return null;
    var c = document.createElement('canvas'), cv = P.S.canvas; c.width = w; c.height = h;
    c.getContext('2d', { willReadFrequently: true }).drawImage(cv, 0, cv.height - hold.glH, hold.glW, hold.glH, 0, 0, w, h);
    return c;
  }

  window.SkyGL = {
    paint: paint, release: release, picture: picture,
    available: function () { return !!PAINTER.get(); },
    onChange: function (fn) { PAINTER.listeners.push(fn); },
    offChange: function (fn) { PAINTER.listeners = PAINTER.listeners.filter(function (f) { return f !== fn; }); },
    /* What one moment is made of: the light and its layers, back to front. */
    _frame: REAL.layers, _painter: PAINTER, _flashAt: REAL._flashAt
  };
})();
