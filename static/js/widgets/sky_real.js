/*
 * sky_real.js: the realistic sky (window.SkyReal). Load it before sky_gl.js and the painted sky draws this way;
 * without it the painted sky keeps its procedural look, which is what the Foundry module's copy of the sky draws.
 *   - a sky-view table of single Rayleigh + Mie scattering with ozone, worked out here once per sun height
 *     (an Earth-sized planet, spherical, so twilight, the blue hour and the Earth's shadow come out of it);
 *   - land from pictures (far range, hills, a wood edge), two copies of each at different scales so no
 *     campaign shows a repeat, hazed by distance through the same air (aerial perspective);
 *   - clouds from side-view pictures laid on layers of the curved sky and lit from it;
 *   - moons from a picture of a moon's face, lit as a ball by the phase; the Milky Way from a picture.
 * The land is the state's `land` (the calendar's `sky_land`: mountains, coast, desert, forest, city or swamp).
 * A picture that hasn't arrived leaves that part to the procedural drawing, so the sky is never empty.
 */
(function () {
  'use strict';
  var SW = window.SkyWorld; if (!SW) return;
  var clamp = SW.clamp, smooth01 = SW.smooth01, D2R = SW.D2R;
  var BASE = (function () {
    var s = document.currentScript && document.currentScript.src;
    /* Beside this script wherever it is served from: Chronicle's widgets folder, or a copy kept by the Foundry module. */
    return s ? s.replace(/[^\/]*$/, '') + 'sky_tex/' : '/static/js/widgets/sky_tex/';
  })();
  var LANDK = { mountains: 0, coast: 1, desert: 2, forest: 3, city: 4, swamp: 5 };
  function landOf(st) { var l = st && st.land; return Object.prototype.hasOwnProperty.call(LANDK, l) ? l : 'mountains'; }
  /* A gamma of .55 stretches the low sky, so a far range stands 3 to 8 degrees high (as real ranges do) and dusk's
     band of colour shows above it. The pane, sun, moons and events all read PROJ.GAM; the basic 2D sky keeps .8. */
  var GAM_REAL = .55, ON = false;
  function setProj(on) { ON = !!on; SW.PROJ.GAM = ON ? GAM_REAL : .8; }
  setProj(!!window.WebGL2RenderingContext);

  /* ── Pictures. Loaded the first time the painted sky needs them, uploaded as they are (no colour conversion), with
     mipmaps. unit: the texture unit each is bound to; %s is the land's name. ── */
  var FILES = {
    land:  { f: 'land_%s.webp',  unit: 5,  wrap: 'rx' },
    landm: { f: 'landm_%s.webp', unit: 6,  wrap: 'rx' },
    cloud: { f: 'cloud_real.webp', unit: 7,  wrap: 'r' },
    moon:  { f: 'moon.webp',     unit: 8,  wrap: 'c' },
    milky: { f: 'milky_real.webp', unit: 9,  wrap: 'rx' },
    /* One atlas for the fantasy weathers: R flames, G smoke (repeating across), B the rift (left quarter) and the
       eruption's plume (third quarter), so the sky stays inside WebGL2's 16 texture units. */
    fx:    { f: 'fx_atlas.webp', unit: 10, wrap: 'rx' },
    side:  { f: 'cloudside_real.webp', unit: 13, wrap: 'rx' },
    deck:  { f: 'clouddeck.webp', unit: 14, wrap: 'r' }
  };
  var NAMES = { land: 'uLandTex', landm: 'uLandM', cloud: 'uCloudTex', moon: 'uMoonTex', milky: 'uMilky', fx: 'uFxTex', side: 'uCloudSide', deck: 'uDeckTex' };
  /* land: the land being drawn. A new one is drawn only once its pictures have arrived, so travelling never flashes
     the procedural land. */
  var T = { gl: null, tex: {}, pending: {}, json: {}, jsonPending: {}, dummy: null, lut: null, lutKey: '', listeners: [], land: null };
  function touch() { T.listeners.forEach(function (fn) { try { fn(); } catch (e) { /* a gone sky */ } }); }
  function fileOf(name, land) { return FILES[name].f.replace('%s', land || T.land || 'mountains'); }

  function reset(gl) { T.gl = gl; T.tex = {}; T.pending = {}; T.dummy = null; T.land = null; T.lut = null; T.lutKey = ''; }
  function upload(gl, img, F) {
    var t = gl.createTexture(); gl.bindTexture(gl.TEXTURE_2D, t);
    gl.pixelStorei(gl.UNPACK_COLORSPACE_CONVERSION_WEBGL, gl.NONE);
    gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, false);
    try { gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, img); }
    finally { gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, true); gl.pixelStorei(gl.UNPACK_COLORSPACE_CONVERSION_WEBGL, gl.BROWSER_DEFAULT_WEBGL); }
    gl.generateMipmap(gl.TEXTURE_2D);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);
    var rs = F.wrap === 'r' || F.wrap === 'rx';
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, rs ? gl.REPEAT : gl.CLAMP_TO_EDGE);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, F.wrap === 'r' ? gl.REPEAT : gl.CLAMP_TO_EDGE);
    return t;
  }
  /* The picture for name (and land), or null while it is on its way. */
  function need(gl, name, land) {
    var file = fileOf(name, land);
    if (T.tex[file] || T.pending[file]) return T.tex[file] || null;
    T.pending[file] = true;
    var img = new Image(), g = gl;
    img.onload = function () {
      if (T.gl !== g || g.isContextLost()) return;
      T.pending[file] = false;
      try { T.tex[file] = upload(g, img, FILES[name]); touch(); } catch (e) { if (window.console) console.warn('[sky] picture not uploaded', file, e); }
    };
    /* A failed picture is asked for again a minute later; meanwhile the procedural sky stands in. */
    img.onerror = function () {
      if (window.console) console.warn('[sky] picture missing, the procedural sky stands in:', file);
      setTimeout(function () { if (T.gl === g) T.pending[file] = false; }, 60000);
    };
    img.src = BASE + file;
    return null;
  }
  function needJSON(file) {
    if (T.json[file] || T.jsonPending[file]) return T.json[file] || null;
    T.jsonPending[file] = true;
    fetch(BASE + file).then(function (r) { return r.ok ? r.json() : null; }).then(function (j) { if (j) { T.json[file] = j; touch(); } })
      .catch(function () { /* no profile: the procedural ridges stand in */ })
      .then(function () { if (!T.json[file]) setTimeout(function () { T.jsonPending[file] = false; }, 60000); });
    return null;
  }
  function dummy(gl) {
    if (T.dummy) return T.dummy;
    var t = gl.createTexture(); gl.bindTexture(gl.TEXTURE_2D, t);
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, 1, 1, 0, gl.RGBA, gl.UNSIGNED_BYTE, new Uint8Array(4));
    return (T.dummy = t);
  }
  /* The land to draw: the state's, once its pictures and ridge profile are in; until then the one already drawn. */
  function pickLand(gl, st) {
    var want = landOf(st);
    if (T.land === want) return want;
    var a = need(gl, 'land', want), b = need(gl, 'landm', want), j = needJSON('land_' + want + '.json');
    if (T.land === null || (a && b && j)) { T.land = want; LANDR.clear(); }
    return T.land;
  }

  /* ── The air. Single scattering through a spherical atmosphere (Earth's numbers, km), Rayleigh and Mie with an ozone
     layer; a transmittance table once, then a sky-view table per sun height: x the azimuth from the sun (0..pi),
     y the square root of the elevation (so the horizon, where the colour changes fastest, gets most rows). A small
     isotropic share stands in for the light scattered more than once, which lifts twilight and the shade. ── */
  var ATM = (function () {
    /* TURB: a hazier air than the clean standard, so noon's horizon goes milky white as it does over real land. */
    var TURB = 2.4;
    var Rg = 6360, Rt = 6460, HR = 8, HM = 1.2, BR = [5.802e-3, 13.558e-3, 33.1e-3], BMs = 3.996e-3 * TURB, BMe = 4.44e-3 * TURB, BO = [.65e-3, 1.881e-3, .085e-3];
    var OBS = .25, E = 20, MS = .22, G = .78;
    function ozone(h) { return Math.max(0, 1 - Math.abs(h - 25) / 15); }
    function far(r, mu, R) { var b = r * mu, c = r * r - R * R, d = b * b - c; return d < 0 ? -1 : -b + Math.sqrt(d); }
    function ground(r, mu) { if (mu >= 0) return -1; var b = r * mu, d = b * b - (r * r - Rg * Rg); return d < 0 ? -1 : -b - Math.sqrt(d); }
    var TH = 48, TM = 96, TL = null;
    function hOf(i) { var u = i / (TH - 1); return u * u * (Rt - Rg); }
    function buildT() {
      TL = new Float32Array(TH * TM * 3);
      for (var i = 0; i < TH; i++) for (var j = 0; j < TM; j++) {
        var h = hOf(i), r = Rg + h, mu = -1 + 2 * j / (TM - 1), o = (i * TM + j) * 3;
        if (ground(r, mu) > 0) { TL[o] = TL[o + 1] = TL[o + 2] = 0; continue; }
        var L = far(r, mu, Rt), n = 40, dt = L / n, tr = 0, tm = 0, to = 0;
        for (var k = 0; k < n; k++) {
          var t = (k + .5) * dt, rr = Math.sqrt(r * r + t * t + 2 * r * t * mu), hh = rr - Rg;
          tr += Math.exp(-hh / HR) * dt; tm += Math.exp(-hh / HM) * dt; to += ozone(hh) * dt;
        }
        for (var c = 0; c < 3; c++) TL[o + c] = Math.exp(-(BR[c] * tr + BMe * tm + BO[c] * to));
      }
    }
    function trans(h, mu, out) {
      if (!TL) buildT();
      var fi = Math.sqrt(clamp(h / (Rt - Rg), 0, 1)) * (TH - 1), fj = (clamp(mu, -1, 1) + 1) / 2 * (TM - 1);
      var i0 = Math.min(TH - 2, Math.floor(fi)), j0 = Math.min(TM - 2, Math.floor(fj)), a = fi - i0, b = fj - j0;
      for (var c = 0; c < 3; c++) {
        var v00 = TL[(i0 * TM + j0) * 3 + c], v01 = TL[(i0 * TM + j0 + 1) * 3 + c], v10 = TL[((i0 + 1) * TM + j0) * 3 + c], v11 = TL[((i0 + 1) * TM + j0 + 1) * 3 + c];
        out[c] = (v00 * (1 - b) + v01 * b) * (1 - a) + (v10 * (1 - b) + v11 * b) * a;
      }
      return out;
    }
    var NA = 32, NE = 32;
    /* The sky-view table for a sun at altDeg: radiance per unit sun irradiance times E, rgb in a Float32Array. */
    function skyView(altDeg) {
      var out = new Float32Array(NA * NE * 4), as = altDeg * D2R, S = [0, Math.sin(as), Math.cos(as)], ts = [0, 0, 0], r0 = Rg + OBS;
      var avg = [0, 0, 0], wsum = 0;
      for (var y = 0; y < NE; y++) {
        var u = (y + .5) / NE, e = u * u * Math.PI / 2, ce = Math.cos(e), se = Math.sin(e);
        for (var x = 0; x < NA; x++) {
          var ph = (x + .5) / NA * Math.PI, V = [ce * Math.sin(ph), se, ce * Math.cos(ph)];
          var cosT = V[1] * S[1] + V[2] * S[2], pR = 3 / (16 * Math.PI) * (1 + cosT * cosT);
          var g2 = G * G, pM = 3 / (8 * Math.PI) * (1 - g2) * (1 + cosT * cosT) / ((2 + g2) * Math.pow(1 + g2 - 2 * G * cosT, 1.5));
          var L = far(r0, se, Rt), n = 24, tr = 0, tm = 0, to = 0, acc = [0, 0, 0], tPrev = 0;
          for (var k = 0; k < n; k++) {
            var t1 = L * Math.pow((k + 1) / n, 2), dt = t1 - tPrev, t = tPrev + dt / 2; tPrev = t1;
            var Px = V[0] * t, Py = r0 + V[1] * t, Pz = V[2] * t, rr = Math.sqrt(Px * Px + Py * Py + Pz * Pz), hh = rr - Rg;
            var dR = Math.exp(-hh / HR), dM = Math.exp(-hh / HM), dO = ozone(hh);
            var mus = (Px * S[0] + Py * S[1] + Pz * S[2]) / rr;
            trans(hh, mus, ts);
            for (var c = 0; c < 3; c++) {
              var tau = BR[c] * (tr + dR * dt / 2) + BMe * (tm + dM * dt / 2) + BO[c] * (to + dO * dt / 2);
              var sR = BR[c] * dR, sM = BMs * dM;
              acc[c] += Math.exp(-tau) * ts[c] * (sR * pR + sM * pM + (sR + sM) * MS / (4 * Math.PI)) * dt;
            }
            tr += dR * dt; tm += dM * dt; to += dO * dt;
          }
          var o = (y * NA + x) * 4;
          out[o] = acc[0] * E; out[o + 1] = acc[1] * E; out[o + 2] = acc[2] * E; out[o + 3] = 1;
          var w = ce * se + .02; avg[0] += out[o] * w; avg[1] += out[o + 1] * w; avg[2] += out[o + 2] * w; wsum += w;
        }
      }
      var sun = trans(OBS, Math.sin(as), [0, 0, 0]).map(function (v) { return v * E / Math.PI; });
      return { data: out, w: NA, h: NE, avg: avg.map(function (v) { return v / wsum; }), sun: sun };
    }
    /* What the air does to light over a horizontal distance (km) near the ground: extinction per km, rgb. */
    function ext(hazeK) { return [BR[0] + BMe * hazeK, BR[1] + BMe * hazeK, BR[2] + BMe * hazeK]; }
    return { skyView: skyView, ext: ext, trans: trans };
  })();

  /* ── The land from pictures. Each of the four layers is two copies of a picture at different scales and offsets
     (the campaign's seed picks them), the farther copy behind; the wood thins into clearings here and there. Their
     ridge lines go into the painter's land table, so what stands on a ridge (fire on tree crowns, an eruption on a
     peak) stands on the pictures' ridges. Sizes are shares of the sky's height; aniso is how much flatter than the
     picture a layer is drawn (a wide panorama reads lower than the photograph it came from). ── */
  /* Per land kind (the calendar's sky_land): four layers far to near. ch picks the picture's channel; km is the layer's
     distance for the haze; off hides a layer the land has no use for; alb is its albedo by day. */
  function L4(a, b, c, d) { return [a, b, c, d]; }
  var LANDS = {
    mountains: L4(
      { ch: 0, key: 'far',  y: .80,  relief: .2,  aniso: .5,  b: { s: .72, y: .815 }, km: 18, wood: 0, alb: [.062, .061, .062] },
      { ch: 1, key: 'mid',  y: .905, relief: .12, aniso: .42, b: { s: .64, y: .9 },   km: 8,  wood: 0, alb: [.042, .046, .034] },
      { ch: 2, key: 'near', y: .96,  relief: .2,  aniso: .62, b: { s: .66, y: .945 }, km: 1.4, wood: 1, alb: [.018, .024, .019] },
      { ch: 1, key: 'mid',  y: 1.04, relief: .07, aniso: .3,  b: { s: .8, y: 1.05 },  km: .3, wood: 0, alb: [.03, .031, .023] }),
    /* A bay seen from its beach: far islets on the horizon, a cliffed headland placed once at each side of the view
       (once: joined to the land off the pane's edge, never repeated), and the shingle at our feet. */
    coast: L4(
      { ch: 0, key: 'far',  y: .822, relief: .035, aniso: .5, b: { s: .7, y: .822 }, km: 25, wood: 0, alb: [.05, .05, .05] },
      { ch: 1, key: 'mid',  y: .82,  relief: .36, aniso: .62, b: { s: .85, y: .82 }, km: 2.5, wood: 0, alb: [.045, .045, .04], once: 1 },
      { ch: 2, key: 'near', y: .955, relief: .05, aniso: .7, b: { s: 1, y: .955 }, km: .1, wood: 0, alb: [.085, .08, .07] },
      { off: 1 }),
    desert: L4(
      { ch: 0, key: 'far',  y: .815, relief: .1,  aniso: .45, b: { s: .7, y: .82 },   km: 14, wood: 0, alb: [.16, .11, .075] },
      { ch: 1, key: 'mid',  y: .9,   relief: .15, aniso: .5,  b: { s: .7, y: .885 },  km: 6, wood: 0, alb: [.2, .14, .09] },
      { ch: 2, key: 'near', y: .99,  relief: .12, aniso: .55, b: { s: .8, y: .985 },  km: .7, wood: 0, alb: [.21, .15, .1] },
      { ch: 2, key: 'near', y: 1.08, relief: .06, aniso: .4,  b: { s: .7, y: 1.09 },  km: .2, wood: 0, alb: [.19, .135, .09] }),
    /* Forest: rolling far hills, a tree-lined ridge nearer, the wood edge, a dark near rise; each farther one paler. */
    forest: L4(
      { ch: 0, key: 'far',  y: .80,  relief: .26, aniso: .9,  b: { s: .75, y: .81 },  km: 22, wood: 0, alb: [.028, .036, .026] },
      { ch: 1, key: 'mid',  y: .875, relief: .2,  aniso: .9,  b: { s: .8, y: .865 },  km: 5, wood: 0, alb: [.022, .032, .02] },
      { ch: 2, key: 'near', y: .97,  relief: .16, aniso: .6,  b: { s: .7, y: .955 },  km: 1.2, wood: 1, alb: [.018, .026, .017] },
      { ch: 1, key: 'mid',  y: 1.06, relief: .07, aniso: .35, b: { s: .8, y: 1.07 },  km: .3, wood: 0, alb: [.02, .026, .017] }),
    city: L4(
      { ch: 0, key: 'far',  y: .815, relief: .06, aniso: .5,  b: { s: .7, y: .815 },  km: 18, wood: 0, alb: [.04, .045, .034] },
      { ch: 1, key: 'mid',  y: .9,   relief: .3,  aniso: .55, b: { s: .5, y: .86 },   km: 2.5, wood: 0, alb: [.06, .058, .055], town: 1 },
      { ch: 2, key: 'near', y: 1.0,  relief: .07, aniso: .5,  b: { s: .8, y: 1.0 },   km: .5, wood: 1, alb: [.03, .036, .024] },
      { off: 1 }),
    /* A drowned wood: a flat far shore, dead trees standing apart in open water, reed clumps at our feet; the
       water between them mirrors the sky and the trees. */
    swamp: L4(
      { ch: 0, key: 'far',  y: .823, relief: .05, aniso: .5, b: { s: .8, y: .823 },  km: 12, wood: 0, alb: [.035, .038, .03] },
      { ch: 1, key: 'mid',  y: .862, relief: .3,  aniso: .8,  b: { s: .7, y: .848 },   km: 1.2, wood: 0, alb: [.03, .032, .026] },
      { ch: 2, key: 'near', y: 1.0,  relief: .17, aniso: .7,  b: { s: .8, y: .975 },   km: .15, wood: 0, alb: [.026, .03, .02] },
      { off: 1 })
  };
  function hashN(n) { var x = Math.sin(n * 127.1 + 311.7) * 43758.5453; return x - Math.floor(x); }
  function interp(a, u) { var n = a.length, f = ((u % n) + n) % n, i = Math.floor(f), t = f - i; return a[i] * (1 - t) + a[(i + 1) % n] * t; }
  var LANDR = (function () {
    var CACHE = [], last = null;
    function clear() { CACHE = []; last = null; }
    function copyOf(P, cfg, H, sc, yAt, seed, n) {
      var top = P.top, rmin = Infinity, rmax = -Infinity, gsum = 0, gn = 0;
      for (var j = 0; j < top.length; j++) { rmin = Math.min(rmin, top[j]); rmax = Math.max(rmax, top[j]); if (P.ground[j] < P.rows) { gsum += P.ground[j]; gn++; } }
      var gmean = gsum / Math.max(1, gn);
      /* The wood is anchored by its ground and sized by its tallest tree; the rest by their ridge's lowest point. */
      /* A layer with gaps (a headland over open sea) stands on its waterline, not on its lowest ridge point. */
      if (P.base != null) rmax = P.base;
      else if (P.partial) { rmax = -Infinity; for (j = 0; j < top.length; j++) if (top[j] < P.rows) rmax = Math.max(rmax, top[j]); }
      var nW = top.length;
      var sv = cfg.relief * H * sc / Math.max(1, (cfg.wood ? gmean : rmax) - rmin), sh = sv / cfg.aniso;
      var yTop = yAt * H - (cfg.wood ? gmean : rmax) * sv, off = Math.floor(hashN(seed * 13.1 + n * 7.7) * nW);
      return { sv: sv, sh: sh, yTop: yTop, off: off, P: P, U: [1 / (sh * nW), off / nW, 1 / (sv * P.rows), -yTop / (sv * P.rows)] };
    }
    /* A layer placed once: copy 1 stands at the left edge, copy 2 mirrored at the right; the seed picks which
       picture goes where. Its cliff runs off the pane's edge, so it reads as joined to land out of view. */
    function onceOf(P, cfg, H, W, n, seed) {
      var swap = hashN(seed * 5.3 + 1) > .5, pic = (n === 1) !== swap ? 0 : 1, nW = P.top.length;
      var hr = P.horizon[pic], sv = cfg.relief * H / Math.max(1, hr - P.rmin[pic]) * (n === 1 ? 1 : cfg.b.s), sh = sv / cfg.aniso;
      var yTop = cfg.y * H - hr * sv, u0 = pic * .5, edge = -.03 * W, ax, ay;
      if (n === 1) { ax = 1 / (sh * nW); ay = u0 - edge * ax; } else { ax = -1 / (sh * nW); ay = u0 - (W - edge) * ax; }
      return { sv: sv, sh: sh, yTop: yTop, off: 0, once: [u0, u0 + .5 * P.span[pic]], P: P, U: [ax, ay, 1 / (sv * P.rows), -yTop / (sv * P.rows)] };
    }
    function at(c, arr, x) {
      if (c.once) { var u = c.U[0] * x + c.U[1]; if (u < c.once[0] || u > c.once[1]) return 1e5; return c.yTop + interp(arr, u * arr.length) * c.sv; }
      return c.yTop + interp(arr, x / c.sh + c.off) * c.sv;
    }
    function clearing(x, W, seed) { return smooth01(.78, .92, n1(x / W * 4 + seed * 3.3)); }
    function n1(x) { var i = Math.floor(x), f = x - i, u = f * f * (3 - 2 * f); return hashN(i) * (1 - u) + hashN(i + 1) * u; }
    /* The layers for one size and land, or null while the profile is on its way. volc: an eruption's strength; its cone rises out of the far range, a broad slope with a notched crater. */
    function cone(x, W, H) { var xc = W * .7, d = Math.abs(x - xc), cr = H * .05; return d < cr ? H * .5 + H * .014 * Math.cos(d / cr * 1.5708) : H * .5 + (d - cr) * .5 + H * .012 * n1(x * .2); }
    function get(W, H, dpr, land, seed, volc) {
      var J = T.json['land_' + land + '.json']; if (!J) return null;
      seed = (seed || 1) % 1000; volc = Math.round((volc || 0) * 20) / 20;
      var LAYERS = LANDS[land];
      var key = W.toFixed(2) + 'x' + H.toFixed(2) + '@' + dpr + ':' + seed + ':' + volc + ':' + land;
      for (var c = 0; c < CACHE.length; c++) if (CACHE[c].key === key) return (last = CACHE[c]);
      var L = LAYERS.map(function (cfg, i) {
        if (cfg.off) return { cfg: cfg, off: 1 };
        var P = J[cfg.key];
        if (cfg.once && P.once) return { cfg: cfg, A: onceOf(P, cfg, H, W, 1, seed + i), B: onceOf(P, cfg, H, W, 2, seed + i) };
        var A = copyOf(P, cfg, H, 1, cfg.y, seed + i, 1), B = copyOf(P, cfg, H, cfg.b.s, cfg.b.y, seed + i, 2);
        return { cfg: cfg, A: A, B: B };
      });
      var w = Math.max(2, Math.round(W * dpr)), data = new Float32Array(w * 3 * 4), tops = [[], [], [], []], grounds = [[], [], [], []];
      for (var j = 0; j < w; j++) {
        var x = (j + .5) / w * W;
        for (var i = 0; i < 4; i++) {
          var l = L[i];
          if (l.off) { data[j * 4 + i] = 2; data[(w + j) * 4 + i] = 2; data[(2 * w + j) * 4 + i] = 0; tops[i].push(2 * H); grounds[i].push(2 * H); continue; }
          var ta = at(l.A, l.A.P.top, x), tb = at(l.B, l.B.P.top, x), top = Math.min(ta, tb), gr = top, cl = 0;
          if (i === 0 && volc > 0) { var cy = cone(x, W, H); if (cy < top) top = gr = top + (cy - top) * volc; }
          if (l.cfg.wood) {
            gr = Math.min(at(l.A, l.A.P.ground, x), at(l.B, l.B.P.ground, x));
            cl = clearing(x, W, seed);
            if (cl > .5) top = top + (gr - top) * smooth01(.5, 1, cl);
          }
          data[j * 4 + i] = top / H; data[(w + j) * 4 + i] = gr / H; data[(2 * w + j) * 4 + i] = cl;
          tops[i].push(top); grounds[i].push(gr);
        }
      }
      /* The wood's ground line is smoothed: fog pools along it and must not follow every trunk. */
      var gw = grounds[2], sm = [], R = Math.max(2, Math.round(w * .025)), acc = 0, cnt = 0;
      for (j = -R; j < w + R; j++) {
        if (j + R < w) { acc += gw[Math.min(w - 1, Math.max(0, j + R))]; cnt++; }
        if (j - R - 1 >= 0) { acc -= gw[j - R - 1]; cnt--; }
        if (j >= 0 && j < w) sm[j] = acc / cnt;
      }
      for (j = 0; j < w; j++) { var gg = Math.max(sm[j], tops[2][j]); grounds[2][j] = gg; data[(w + j) * 4 + 2] = gg / H; }
      var UA = [], UB = [], UK = [], UO = [], UW = [];
      var UAL = [];
      L.forEach(function (l) {
        if (l.off) { UA.push(0, 0, 0, 0); UB.push(0, 0, 0, 0); UK.push(0, 0, 0, 0); UAL.push(0, 0, 0); UO.push(0, 0, 0, 0); UW.push(0); return; }
        UA.push.apply(UA, l.A.U); UB.push.apply(UB, l.B.U); UK.push(l.cfg.ch, l.cfg.km, l.cfg.town ? 1 : 0, l.cfg.wood); UAL.push.apply(UAL, l.cfg.alb);
        UO.push.apply(UO, l.A.once ? l.A.once.concat(l.B.once) : [0, 0, 0, 0]);
        /* The waterline a layer stands on, where the water mirrors it. */
        UW.push(l.A.P.partial || l.A.once ? l.cfg.y * H : H * .82);
      });
      var out = { key: key, data: data, w: w, W: W, H: H, tops: tops, grounds: grounds, UA: UA, UB: UB, UK: UK, UAL: UAL, UO: UO, UW: UW };
      CACHE.unshift(out); if (CACHE.length > 6) CACHE.pop();
      return (last = out);
    }
    function sample(arr, x, W) { var n = arr.length, f = clamp(x / W * n - .5, 0, n - 1), i = Math.floor(f), t = f - i; return arr[i] * (1 - t) + arr[Math.min(i + 1, n - 1)] * t; }
    /* Ridge i's top at x (the wood's ground line when asked), from the layers last drawn at this size. */
    function ridgeAt(i, x, W, H, groundOnly) {
      var l = last && Math.abs(last.W - W) < .5 && Math.abs(last.H - H) < .5 ? last : null;
      if (!l) return null;
      return sample(groundOnly ? l.grounds[i] : l.tops[i], x, W);
    }
    function crowns(W, H) {
      var l = last && Math.abs(last.W - W) < .5 && Math.abs(last.H - H) < .5 ? last : null;
      if (!l) return null;
      var pts = [], t = l.tops[2], g = l.grounds[2], f = l.tops[3], n = t.length, step = W / n;
      for (var j = 2; j < n - 2; j++) {
        if (t[j] < t[j - 1] && t[j] <= t[j + 1] && t[j] < t[j - 2] && t[j] <= t[j + 2] && g[j] - t[j] > 1.2 && f[j] > t[j] + 2) pts.push([(j + .5) * step, t[j]]);
      }
      return pts;
    }
    return { get: get, clear: clear, ridgeAt: ridgeAt, crowns: crowns };
  })();

  /* ── The fantasy weathers the realistic sky draws itself (the rift, holy light, witchfire, a firestorm, an eruption):
     their clip-art shapes, rays and balloon particles are left out, and the shader paints them from masks, lit by the
     scene. Strength comes from the weather's look, so a change of weather fades them like any other layer. ── */
  var OWN = { rift: 1, divine: 1, witchfire: 1, firestorm: 1, volcano: 1 };
  function adapt(st) {
    var lk = st.look, k = { rift: 0, divine: 0, witchfire: 0, firestorm: 0, volcano: 0 };
    st.magic = k;
    if (!lk) return;
    lk.shapes.forEach(function (q) { if (q.s === 'rift') k.rift = Math.max(k.rift, q.k / .95); if (q.s === 'eruption') k.volcano = Math.max(k.volcano, q.k); });

    lk.parts.forEach(function (p) { if (p.fx === 'witchfire') k.witchfire = Math.max(k.witchfire, p.a); if (p.fx === 'firestorm') k.firestorm = Math.max(k.firestorm, p.a); });
    /* The picture clouds are solid where the drawn ones were thin: a black sun and a rainbow need open sky to be seen. */
    var open = (lk.sun && lk.sun['void'] > 0) || lk.shapes.some(function (q) { return q.s === 'rainbow'; });
    if (open) st.wx = Object.assign({}, st.wx, { cloud: Math.min(st.wx.cloud, .15) });
    var o = Object.assign({}, lk);
    o.parts = lk.parts.filter(function (p) { return !(OWN[p.fx] && p.fx !== 'volcano'); });
    o.air = lk.air.filter(function (a) { return !(a.fx === 'firestorm' && a.t === 'plume'); });
    o.shapes = lk.shapes.filter(function (q) { return q.s !== 'rift' && q.s !== 'eruption'; });
    st.look = o;
    st.fxItems = (st.fxItems || []).filter(function (f) { return !(f.shape === 'doorway' || f.shape === 'eruption' || (f.shape === 'glow' && f.seed === 9)); });
  }

  function lum(c) { return .2126 * c[0] + .7152 * c[1] + .0722 * c[2]; }
  function ratio(a, b) { return [0, 1, 2].map(function (i) { return clamp(a[i] / Math.max(b[i], 1e-4), 0, 2.5); }); }
  /* The weather's own colour (a fantasy sky's tint, the grey of cloud) carried onto the physical sky as a ratio per
     height: the procedural palette for this weather over the procedural palette for a clear sky at the same hour. */
  function tints(st) {
    var P0 = SW.PAL.sample(SW.PAL.PAINTED, st.altEff, st.eve != null ? st.eve : 1), P = st.P, lk = st.look;
    /* Cloud's veil only dims (the shader greys the sky by cover itself); a weather's own sky colour carries its hue. */
    var hueK = lk && lk.sky ? clamp(lk.sky[1] * 1.6, 0, 1) : 0, lmax = 2.5;
    /* Holy light is drawn as light from the sun, not as a gold wash over the whole sky. */
    if (st.magic && st.magic.divine) { hueK *= 1 - Math.min(st.magic.divine, 1); lmax = 1.1; }
    function one(a, b) { var r = ratio(a, b), l = clamp(lum(a) / Math.max(lum(b), 1e-4), 0, lmax); return r.map(function (v) { return l + (v - l) * hueK; }); }
    return { z: one(P.zen, P0.zen), m: one(P.mid, P0.mid), h: one(P.hor, P0.hor) };
  }
  function lutTex(gl, sv) {
    if (!T.lut) {
      T.lut = gl.createTexture(); gl.bindTexture(gl.TEXTURE_2D, T.lut);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
    }
    gl.bindTexture(gl.TEXTURE_2D, T.lut);
    gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, false);
    try { gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA16F, sv.w, sv.h, 0, gl.RGBA, gl.FLOAT, sv.data); }
    finally { gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, true); }
  }
  var SVC = { key: '', sv: null };
  function skyFor(alt) {
    var key = (Math.round(alt * 10) / 10).toFixed(1);
    if (SVC.key !== key) { SVC.sv = ATM.skyView(Math.round(alt * 10) / 10); SVC.key = key; SVC.up = false; }
    return SVC;
  }

  /* The realistic sky's uniforms, added to the procedural ones (sky_gl.js uniforms). Returns the land layers for the land
     table, or null to keep the procedural ridges. */
  function uniforms(st, U, dpr, gl) {
    setProj(true);
    U.uLook = [1, 1 / GAM_REAL, 1, 0];
    if (T.gl !== gl) reset(gl);
    var land = pickLand(gl, st);
    var ready = {};
    Object.keys(FILES).forEach(function (n) { ready[n] = need(gl, n, land) ? 1 : 0; });
    var alt = st.altSun != null ? st.altSun : st.altEff, W = st.W, H = st.H, wx = st.wx;
    /* An eclipse or a black sun darkens the day as if the sun had set: the table follows the darkened sky's height. */
    var altSky = Math.min(alt, st.altEff);
    var S = skyFor(clamp(altSky, -18, 90)), sv = S.sv;
    if (!S.up || T.lutKey !== S.key) { lutTex(gl, sv); T.lutKey = S.key; S.up = true; }
    /* Exposure: the eye adapts most, not all, of the way to the light; a dusk sky stays darker than noon. */
    var La = lum(sv.avg), expo = .2 / Math.pow(La + 2e-4, .84);
    var nightK = smooth01(-2.5, -11, altSky);
    var sunVis = (1 - wx.cloud * .9) * (1 - wx.fog * .6) * (1 - wx.dark * .5) * (1 - clamp(wx.rain, 0, 1) * .7);
    var hue = st.sunHue ? st.sunHue.mul : [1, 1, 1];
    U.uSunL = sv.sun.map(function (v, i) { return v * expo * hue[i] * sunVis; });
    U.uSkyAmb = sv.avg.map(function (v, i) { return v * expo * (1 - wx.cloud * .35 - wx.dark * .4); });
    U.uSunDir = [((st.sp.x / W) - .5) * 270 * D2R, alt * D2R, expo, nightK];
    var Tn = tints(st); U.uTintZ = Tn.z; U.uTintM = Tn.m; U.uTintH = Tn.h;
    /* Moonlight on land and cloud: the brightest moon up, its colour, how lit; night exposure makes it count. */
    var best = null;
    st.moons.forEach(function (M) { if (M.up && M.m.alt > 0 && M.i >= 0) { var s = M.m.lit * (M.mo.size || 1) * smooth01(0, 10, M.m.alt / D2R); if (!best || s > best.s) best = { s: s, M: M }; } });
    var mc = best ? SW.PAL.hexLin(/^#[0-9a-fA-F]{6}$/.test(best.M.spec && best.M.spec.color || '') ? best.M.spec.color : '#d9e1ec') : [0, 0, 0], ml = lum(mc) || 1;
    var mk = best ? best.s * nightK * (1 - wx.cloud * .6) : 0;
    U.uMoonL = mc.map(function (v) { return (.55 + .45 * v / ml) * mk * .1; });
    U.uMoonD = best ? [((best.M.x / W) - .5) * 270 * D2R, best.M.m.alt, mk, 0] : [0, 0, 0, 0];
    var mp = [];
    for (var i = 0; i < 4; i++) {
      var Mi = st.moons.filter(function (q) { return q.i === i; })[0];
      mp.push(Mi ? ((Mi.m.p % 1) + 1) % 1 : 0, Mi ? hashN((Mi.mo.id || i) * 3.7 + 1) * 6.283 : 0, Mi && Mi.blood ? 1 : 0, 0);
    }
    U.uMoonP = mp;
    /* The fantasy weathers. */
    var k = st.magic || {}, sl = st.sl, LK = window.SkyLooks;
    U.uMagic = [k.rift || 0, k.divine || 0, k.witchfire || 0, k.firestorm || 0];
    U.uMagic2 = [k.volcano || 0, smooth01(.25, .75, st.dark), 0, 0];
    U.uMagicC0 = LK.lit('#b48cff', 'glow', sl); U.uMagicC1 = LK.lit('#2affc4', 'glow', sl); U.uMagicC2 = LK.lit('#ff6a1a', 'glow', sl);
    var lr = LANDR.get(W, H, dpr, land, st.landSeed, k.volcano);
    if (lr) { U.uLandA = lr.UA; U.uLandB = lr.UB; U.uLandK = lr.UK; U.uLandAlb = lr.UAL; U.uLandO = lr.UO; U.uLandWl = lr.UW; }
    U.uReady = [ready.land && ready.landm && lr ? 1 : 0, ready.cloud, ready.moon, ready.milky];
    U.uReady2 = [ready.fx, ready.fx, ready.fx, 0];
    var storm = wx.storm > .3 || (wx.rain > .5 && wx.dark > .5);
    U.uSideReady = ready.side && ready.deck ? 1 : 0;
    /* The cloud strips, far to near on one layer, so they stand in perspective: toward the horizon many small, flat
       clouds crowded together; overhead fewer, larger ones, spread apart and showing their shaded bases. The
       stratocumulus picture takes over as cover grows, the storm one in a storm. Their place on the pane is worked
       out here once a frame, not per pixel. */
    var SA = [], SB = [], cov = wx.cloud, ns = 0, hor = U.uView[0], top = U.uView[1], seedL = ((st.landSeed || 1) % 997) / 997;
    function yOf(e) { return hor - Math.pow(Math.max(e, 0) / (Math.PI / 2), GAM_REAL) * (hor - top); }
    function elevAt(h, d) { return Math.atan((h - d * d / (2 * 6371)) / d); }
    for (var r = 0; r < 9; r++) {
      /* Under a broken deck only the far rows show, as lower cloud against the horizon's light; a full deck hides them. */
      if (cov > .62 && (r > 1 || cov > .85)) break;
      /* Light cover keeps the sky open: every other row, so far rows read as a band and overhead stays clear. */
      if (cov < .5 && (r % 2 === 1 || r > 6)) continue;
      var near = r / 8, d = 40 / Math.pow(1.7, r), pic = cov > .62 ? 0 : r % 2;
      if (storm && r < 2) pic = 3;
      var hb = (cov > .62 ? .7 : 1.5) * (1 + .12 * Math.sin(r * 2.3 + seedL * 6)), hc = pic > 2.5 ? 7 : pic > 1.5 ? 1.4 : 1.9 + .7 * near;
      var yb = yOf(elevAt(hb, d)), yt = yOf(elevAt(hb + hc, d)), hp = (yb - yt) / .8;
      SA.push(yb - .8 * hp, hp, d, pic); SB.push(cov * (.88 - .4 * near) * (.78 + .22 * smooth01(.3, .62, cov)) * (1 - .35 * near * (1 - smooth01(.4, .62, cov))), 1 + .45 * near * near, near * near, r * .37 + seedL * .13); ns++;
    }
    while (SA.length < 36) { SA.push(0, 0, 1, 0); SB.push(0, 0, 0, 0); }
    U.uStripA = SA; U.uStripB = SB; U.uStripN = ns;
    U.uLand2 = [LANDK[land], ((st.landSeed || 1) % 997) / 997, land === 'desert' ? smooth01(8, 30, alt) * (1 - wx.cloud) : 0, 0];
    var th = ATM.trans(2.5, Math.sin(alt * D2R), [0, 0, 0]);
    U.uSunHi = th.map(function (v, i) { return v * 20 / Math.PI * expo * hue[i] * (1 - wx.cloud * .45) * (1 - wx.dark * .5); });
    /* The grade lowers the exposure and pulls colour toward steel; a low sun keeps more of its colour, so golden hour and
       the afterglow read warm even in the grim grade. */
    var gold = smooth01(-10, -1, altSky) * (1 - smooth01(6, 16, altSky)) * (1 - wx.cloud * .7);
    U.uGradeR = [.6 + .3 * gold, .92, .55 * (1 - .6 * gold), 0];
    /* A weather with a colour of its own lends it to the whole picture; a grey one (the grey of cloud) lends nothing. */
    var wk = st.look && st.look.sky, wh = [1, 1, 1], wa = 0;
    if (wk) {
      /* How coloured the weather is, judged as the eye sees it (sRGB), not in linear light, which exaggerates it. */
      var n = parseInt(wk[0].slice(1), 16), sr = [(n >> 16) & 255, (n >> 8) & 255, n & 255], mx = Math.max.apply(null, sr), mn = Math.min.apply(null, sr);
      var c = SW.PAL.hexLin(wk[0]), cl = lum(c) || 1e-3;
      wh = c.map(function (v) { return 1 + (clamp(v / cl, 0, 3) - 1) * .6; });
      wa = clamp(wk[1] * 1.1, 0, .5) * smooth01(.12, .4, mx > 0 ? (mx - mn) / mx : 0) * (st.magic && st.magic.divine ? 1 - Math.min(st.magic.divine, 1) : 1);
    }
    U.uWxHue = [wh[0], wh[1], wh[2], wa];
    return lr && U.uReady[0] ? lr : null;
  }
  /* Binds the pictures to their units (an empty one where a picture hasn't arrived). */
  function bind(gl, P, setU) {
    gl.activeTexture(gl.TEXTURE4); gl.bindTexture(gl.TEXTURE_2D, T.lut || dummy(gl)); setU(gl, P, 'uSkyLut', 4);
    Object.keys(FILES).forEach(function (n) {
      var F = FILES[n], t = T.tex[fileOf(n)] || dummy(gl);
      gl.activeTexture(gl.TEXTURE0 + F.unit); gl.bindTexture(gl.TEXTURE_2D, t); setU(gl, P, NAMES[n], F.unit);
    });
    gl.activeTexture(gl.TEXTURE0);
  }

  window.SkyReal = {
    adapt: adapt, uniforms: uniforms, bind: bind, reset: function () { reset(null); },
    /* The basic 2D sky keeps its own projection; the painted one, when it runs, uses the realistic one. */
    painted: setProj,
    active: function () { return ON; },
    onChange: function (fn) { T.listeners.push(fn); },
    ridgeAt: function (i, x, W, H, g) { return LANDR.ridgeAt(i, x, W, H, g); },
    crowns: function (W, H) { return LANDR.crowns(W, H); },
    landOf: landOf,
    _atm: ATM, _land: LANDR
  };
})();
