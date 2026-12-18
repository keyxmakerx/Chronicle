/**
 * token_maker.js -- the token maker (Chronicle.tokenMaker): a creature's map
 * token made from its picture, in one of forty-four frames and any colour.
 *
 * boot.js holds a stub that loads this file on the first open, and this file
 * loads the frames (token_frames.js) and its styles the same way, so a page
 * pays for them only when someone makes a token. The maker pops out over the
 * page from the control that opened it and gives focus back to it on close.
 * The picker shows still previews made ahead of time (one sprite), so only the
 * frame being edited is drawn live.
 *
 * A picture with a painted checkerboard or flat backdrop behind it (what art
 * tools often give for "no background") is noticed on open, and the maker
 * offers to clear it (token_cutout.js does the pixel work). The wand on the
 * stage holds the same clearing by hand: a strength and Erase and Restore
 * brushes, and the smart cutout: a small model, served by Chronicle and run in
 * the browser (token_cutout_worker.js), that finds the figure in any picture.
 * It is downloaded only when someone asks for a cutout. The cleared copy is
 * what the token is drawn from.
 *
 * Save draws the token at TOKEN_PX as a PNG: the media sanitiser keeps a PNG's
 * transparency, while a WebP comes back as a JPEG with dark corners. A moving
 * frame is always saved as its still picture; when the person chose Moving and
 * the browser can record a see-through WebM (Chromium), one seamless loop is
 * saved beside it. The page's own picture is never changed, so the token can be
 * made again from it at any time.
 *
 * The Picture tab frames the whole page picture (portrait, square or wide) in
 * the frames that suit a rectangle, and saves that copy as framed_image.
 *
 * Where each frame was placed is remembered on the page (token_framing), so the
 * maker reopens where it was left.
 *
 *   Chronicle.tokenMaker.open({
 *     campaignId, entityId, name,  // whose token
 *     art,   // URL of the picture to start from (same origin), or ''
 *     from,  // the element it grows out of and hands focus back to
 *     save,  // 'field': write the page's fields here; or a
 *            // function(mediaId, info) for a caller that saves it itself;
 *            // info: the upload reply plus {loopId, motion, framing, framedId,
 *            // patch}, patch being the fields a field save would write;
 *            // a Picture save passes a null mediaId
 *     framing, motion // optional: what to reopen with, when the caller has
 *            // them; a 'field' save reads them from the page itself
 *     onClose // optional, after it closes, saved or not: a caller whose
 *            // redraw replaced `from` puts focus back itself
 *   });
 */
(function () {
  'use strict';

  var C = (window.Chronicle = window.Chronicle || {});
  var TOKEN_PX = 512, TOKEN_FIELD = 'token_image', PICTURE_PX = 1024, STORE = 'chronicle.tokenMaker', STORE_BG = 'chronicle.tokenMaker.bg';
  // The background is worked out on a copy at most this many pixels across;
  // the token is 512, so nothing it needs is lost.
  var CUT_PX = 1600;
  var STATIC_URL = /^\/static\/[A-Za-z0-9_.\-\/]+\.(js|mjs|css|webp|png|wasm|onnx)(\?v=[A-Za-z0-9._\-]+)?$/;
  var FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), [tabindex]:not([tabindex="-1"])';
  var COLOURS = [['', 'Original'], ['#b02a24', 'Red'], ['#e07a1c', 'Orange'], ['#d4a62a', 'Gold'], ['#3c9a4a', 'Green'], ['#2a8f9a', 'Teal'],
    ['#2f5fc8', 'Blue'], ['#7a3fb8', 'Purple'], ['#c8408a', 'Pink'], ['#ecebe6', 'White'], ['#26262a', 'Black']];
  var HINT = 'Inside the frame: move it. Frame corners: resize it. Outside: move the picture. Picture corners or the wheel: resize the picture.';
  // Picture frames: width over height.
  var ASPECTS = { portrait: 3 / 4, square: 1, wide: 4 / 3 };
  // The moving token: one loop of LOOP_S seconds at LOOP_FPS, drawn on a fixed
  // clock and rendered LOOP_FADE seconds past its end, which is blended over
  // the start so the last frame runs straight into the first. The server
  // refuses a loop over 2 MiB or 4 s.
  var LOOP_S = 3, LOOP_FADE = 0.5, LOOP_FPS = 24, LOOP_MAX = 2 * 1024 * 1024;
  var LOOP_TRIES = [{ px: 512, bps: 1800000 }, { px: 256, bps: 700000 }];
  var LOOP_TYPES = ['video/webm;codecs=vp9', 'video/webm;codecs=vp8'];
  // The previews sprite: tiles of PV_TILE pixels, PV_COLS to a row, in the engine's design order.
  var PV_COLS = 8;

  var F = null;    // window.ChronicleTokenFrames once loaded
  var cur = null;  // the open maker, or null

  function assets() {
    var t = document.getElementById('chronicle-token-maker-src'), a = {};
    ['engine', 'css', 'stage', 'stage-css', 'effects', 'previews', 'cutout', 'smart-worker', 'smart-ort', 'smart-mjs', 'smart-wasm', 'smart-model'].forEach(function (k) {
      var v = t && t.getAttribute('data-' + k);
      a[k] = v && STATIC_URL.test(v) && v.indexOf('..') === -1 ? v : '';
    });
    return a;
  }

  var engineLoad = null;
  function loadEngine() {
    if (window.ChronicleTokenFrames) { F = window.ChronicleTokenFrames; return Promise.resolve(); }
    engineLoad = engineLoad || new Promise(function (resolve, reject) {
      var url = assets().engine, s = document.createElement('script');
      if (!url) { reject(new Error('no frames source')); return; }
      s.src = url;
      s.onload = function () { if (window.ChronicleTokenFrames) { F = window.ChronicleTokenFrames; resolve(); } else reject(new Error('frames did not register')); };
      s.onerror = function () { reject(new Error('could not load the frames')); };
      document.head.appendChild(s);
    });
    engineLoad.catch(function () { engineLoad = null; });
    return engineLoad;
  }

  var cutoutLoad = null;
  function loadCutout() {
    if (window.ChronicleTokenCutout) return Promise.resolve(window.ChronicleTokenCutout);
    cutoutLoad = cutoutLoad || new Promise(function (resolve, reject) {
      var url = assets().cutout, s = document.createElement('script');
      if (!url) { reject(new Error('no cutout source')); return; }
      s.src = url;
      s.onload = function () { if (window.ChronicleTokenCutout) resolve(window.ChronicleTokenCutout); else reject(new Error('cutout did not register')); };
      s.onerror = function () { reject(new Error('could not load the cutout')); };
      document.head.appendChild(s);
    });
    cutoutLoad.catch(function () { cutoutLoad = null; });
    return cutoutLoad;
  }

  // The maker opens once its styles are in, so it never shows unstyled; a
  // stylesheet that fails to load still lets it open.
  var stylesLoad = null;
  function loadStyles() {
    stylesLoad = stylesLoad || new Promise(function (resolve) {
      var url = assets().css;
      if (!url) { resolve(); return; }
      var l = document.createElement('link');
      l.rel = 'stylesheet'; l.href = url; l.setAttribute('data-token-maker-css', '');
      l.onload = l.onerror = function () { resolve(); };
      setTimeout(resolve, 8000);
      document.head.appendChild(l);
    });
    return stylesLoad;
  }

  function loadPicture(url) {
    return new Promise(function (resolve, reject) {
      if (!url) { resolve(null); return; }
      var img = new Image();
      img.onload = function () { resolve(img); };
      img.onerror = function () { reject(new Error('picture')); };
      img.src = url;
    });
  }

  function remembered() {
    try { return JSON.parse(localStorage.getItem(STORE) || '{}') || {}; } catch (e) { return {}; }
  }
  function remember(st) {
    try { localStorage.setItem(STORE, JSON.stringify({ frame: st.frame, colour: st.colour, shape: st.shape })); } catch (e) { /* private window */ }
  }

  function motionOK() { return !(C.reducedMotion && C.reducedMotion()); }
  function clock() { return window.MotionRest ? window.MotionRest.now() : performance.now() / 1000; }
  function resting() { return !!(window.MotionRest && window.MotionRest.still()); }

  function esc(s) { return Chronicle.escapeHtml(s); }
  function design(id) {
    for (var i = 0; i < F.designs.length; i++) if (F.designs[i].id === id) return F.designs[i];
    return F.designs[F.designs.length - 1];
  }
  function groupOf(id) {
    for (var i = 0; i < F.groups.length; i++) if (F.groups[i].ids.indexOf(id) !== -1) return F.groups[i].id;
    return '';
  }

  /* ---------- The sheet ---------- */

  function build(o) {
    var el = document.createElement('div');
    el.className = 'tkm';
    el.setAttribute('role', 'dialog');
    el.setAttribute('aria-modal', 'true');
    el.setAttribute('aria-labelledby', 'tkm-title');
    var sw = COLOURS.map(function (c) {
      return '<button type="button" class="tkm-sw' + (c[0] ? '' : ' is-original') + '" data-tkm-colour="' + c[0] + '" data-n="' + c[1] + '"' +
        (c[0] ? ' style="--sw:' + c[0] + '"' : '') + ' aria-label="' + c[1] + '" aria-pressed="false"></button>';
    }).join('') + '<label class="tkm-sw is-any" title="Any colour"><input type="color" value="#2d6f86" data-tkm-any aria-label="Any colour"></label>';
    el.innerHTML =
      '<div class="tkm-bg"></div>' +
      '<div class="tkm-p" tabindex="-1">' +
        '<div class="tkm-top">' +
          '<h2 class="tkm-title" id="tkm-title">Token for ' + esc(o.name || 'this page') + '</h2>' +
          '<div class="tkm-tabs" role="tablist" aria-label="What to make">' +
            '<button type="button" role="tab" class="tkm-tab" id="tkm-tab-token" aria-controls="tkm-panel" data-tkm-tab="token" aria-selected="true">Token</button>' +
            '<button type="button" role="tab" class="tkm-tab" id="tkm-tab-picture" aria-controls="tkm-panel" data-tkm-tab="picture" aria-selected="false" tabindex="-1" disabled>Picture</button>' +
          '</div>' +
          '<button type="button" class="tkm-x" data-tkm-close aria-label="Close the token maker"><i class="fa-solid fa-xmark" aria-hidden="true"></i></button>' +
        '</div>' +
        '<div class="tkm-body" id="tkm-panel" role="tabpanel" aria-labelledby="tkm-tab-token">' +
          '<div class="tkm-work">' +
            '<div class="tkm-stage">' +
              '<canvas class="tkm-surface" width="1100" height="1100" tabindex="0" aria-label="Work surface. Drag the frame or the picture; arrow keys move the frame, plus and minus resize it."></canvas>' +
              '<p class="tkm-wait" data-tkm-wait><i class="fa-solid fa-circle-notch fa-spin" aria-hidden="true"></i> Getting the frames ready…</p>' +
              '<button type="button" class="tkm-wand" data-tkm-wand aria-expanded="false" aria-controls="tkm-bgd" aria-label="Background: clear it or touch it up" title="Background" hidden>' +
                '<i class="fa-solid fa-wand-magic-sparkles" aria-hidden="true"></i></button>' +
              '<div class="tkm-bgd" id="tkm-bgd" role="group" aria-labelledby="tkm-bgd-l" data-tkm-bgd hidden>' +
                '<div class="tkm-bgd-top"><p class="tkm-bgd-l" id="tkm-bgd-l">Background</p>' +
                  '<button type="button" class="tkm-ico" data-tkm-bgd-close aria-label="Close the background tools"><i class="fa-solid fa-xmark" aria-hidden="true"></i></button></div>' +
                '<p class="tkm-bgd-s" data-tkm-bgs></p>' +
                '<div class="tkm-bgd-row"><button type="button" class="tkm-nb is-go" data-tkm-bgrm>Clear the background</button>' +
                  '<button type="button" class="tkm-nq" data-tkm-bgback hidden>Put it all back</button></div>' +
                '<div class="tkm-smart" data-tkm-smart hidden>' +
                  '<button type="button" class="tkm-nb" data-tkm-smart-go><i class="fa-solid fa-circle-notch fa-spin" aria-hidden="true" data-tkm-smart-spin hidden></i> <span data-tkm-smart-l>Cut out the figure</span></button>' +
                  '<p class="tkm-bgd-n" data-tkm-smart-n>Finds the creature in any picture. The first time, it downloads the cutout tool from Chronicle, about 60 MB.</p>' +
                  '<div class="tkm-bar" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow="0" data-tkm-bar hidden><i></i></div>' +
                '</div>' +
                '<p class="tkm-bgd-k" id="tkm-str-l">Strength</p>' +
                '<div class="tkm-dseg" role="group" aria-labelledby="tkm-str-l" data-tkm-str>' +
                  '<button type="button" data-v="light" aria-pressed="false">Light</button><button type="button" data-v="medium" aria-pressed="true">Medium</button><button type="button" data-v="strong" aria-pressed="false">Strong</button></div>' +
                '<p class="tkm-bgd-k" id="tkm-brush-l">Touch up</p>' +
                '<div class="tkm-dseg" role="group" aria-labelledby="tkm-brush-l" data-tkm-brush>' +
                  '<button type="button" data-v="" aria-pressed="true">Move</button><button type="button" data-v="erase" aria-pressed="false">Erase</button><button type="button" data-v="restore" aria-pressed="false">Restore</button></div>' +
                '<label class="tkm-dsize">Brush size <input type="range" min="8" max="90" step="1" value="26" data-tkm-bsize disabled></label>' +
              '</div>' +
              '<div class="tkm-offer" role="group" aria-label="Background" data-tkm-offer hidden>' +
                '<p class="tkm-offer-t" data-tkm-offer-t></p>' +
                '<div class="tkm-offer-b" data-tkm-ask><button type="button" class="tkm-nb is-go" data-tkm-yes>Remove it</button><button type="button" class="tkm-nb" data-tkm-no>Keep it</button></div>' +
                '<div class="tkm-offer-b" data-tkm-did hidden><button type="button" class="tkm-nq" data-tkm-undo>Undo</button><button type="button" class="tkm-nq" data-tkm-adjust>Adjust</button>' +
                  '<button type="button" class="tkm-ico" data-tkm-offer-x aria-label="Hide this note"><i class="fa-solid fa-xmark" aria-hidden="true"></i></button></div>' +
              '</div>' +
            '</div>' +
            '<p class="tkm-hint" data-tkm-hint>' + HINT + '</p>' +
            '<div class="tkm-tools">' +
              '<label class="tkm-slide">Picture <input type="range" min="10" max="400" step="1" value="100" data-tkm-zoom data-tkm-pic disabled></label>' +
              '<button type="button" class="btn-secondary btn-sm" data-tkm-fill data-tkm-pic disabled>Fill the frame</button>' +
              '<button type="button" class="btn-secondary btn-sm" data-tkm-flip data-tkm-pic data-tkm-tokenonly aria-pressed="false" disabled>Flip</button>' +
              '<label class="btn-secondary btn-sm tkm-file" data-tkm-tokenonly><span data-tkm-filel>Another picture</span><input type="file" accept="image/png,image/jpeg,image/webp" data-tkm-file disabled></label>' +
            '</div>' +
          '</div>' +
          '<div class="tkm-side">' +
            '<section class="tkm-sec" data-tkm-tokenonly><p class="tkm-label" id="tkm-shape-l">Shape</p>' +
              '<div class="tkm-seg" role="group" aria-labelledby="tkm-shape-l" data-tkm-shape>' +
                '<button type="button" data-v="round" aria-pressed="true">Round</button><button type="button" data-v="square" aria-pressed="false">Square</button>' +
              '</div></section>' +
            '<section class="tkm-sec" data-tkm-pictureonly><p class="tkm-label" id="tkm-aspect-l">Picture shape</p>' +
              '<div class="tkm-seg" role="group" aria-labelledby="tkm-aspect-l" data-tkm-aspect>' +
                '<button type="button" data-v="portrait" aria-pressed="true">Portrait</button><button type="button" data-v="square" aria-pressed="false">Square</button><button type="button" data-v="wide" aria-pressed="false">Wide</button>' +
              '</div><p class="tkm-note">Frames the whole page picture. The page keeps its own picture.</p></section>' +
            '<section class="tkm-sec"><p class="tkm-label" id="tkm-frame-l">Frame</p>' +
              '<div class="tkm-groups" role="group" aria-labelledby="tkm-frame-l" data-tkm-groups></div>' +
              '<div class="tkm-frames" data-tkm-frames></div>' +
              '<p class="tkm-note" data-tkm-note></p>' +
              '<button type="button" class="tkm-quiet" data-tkm-motion hidden>Pause motion</button>' +
              '<div class="tkm-pick" data-tkm-motionpick hidden><span class="tkm-pick-l" id="tkm-mo-l">Saved as</span>' +
                '<span class="tkm-pair" role="group" aria-labelledby="tkm-mo-l"><button type="button" data-v="still" aria-pressed="true">Still</button><button type="button" data-v="moving" aria-pressed="false">Moving</button></span></div>' +
            '</section>' +
            '<section class="tkm-sec" data-tkm-colours><p class="tkm-label" id="tkm-colour-l">Colour</p>' +
              '<div class="tkm-swatches" role="group" aria-labelledby="tkm-colour-l">' + sw + '</div>' +
              '<p class="tkm-note" data-tkm-cname>Original: each frame in its own colours.</p></section>' +
            '<section class="tkm-sec" data-tkm-tokenonly><p class="tkm-label">On the map</p>' +
              '<div class="tkm-map" data-tkm-map></div>' +
              '<p class="tkm-note">One, two and three squares.</p></section>' +
          '</div>' +
        '</div>' +
        '<div class="tkm-foot">' +
          '<p class="tkm-msg" role="status" aria-live="polite" data-tkm-msg></p>' +
          '<button type="button" class="btn-secondary" data-tkm-close>Cancel</button>' +
          '<button type="button" class="btn-primary" data-tkm-save disabled>Save as the token</button>' +
        '</div>' +
      '</div>';
    var map = el.querySelector('[data-tkm-map]');
    [50, 100, 150].forEach(function (px) {
      var c = document.createElement('canvas'), d = Math.min(2, window.devicePixelRatio || 1);
      c.width = c.height = Math.round(px * d); c.style.width = c.style.height = px + 'px';
      c.setAttribute('aria-label', 'The token at ' + (px / 50) + (px === 50 ? ' square' : ' squares'));
      c.setAttribute('role', 'img');
      map.appendChild(c);
    });
    return el;
  }

  // The panel grows out of the control that opened it, as dm_sheet.js does.
  function setOrigin(panel, from) {
    var p = panel.getBoundingClientRect();
    if (!from || !from.getBoundingClientRect || !p.width || !p.height) return false;
    var r = from.getBoundingClientRect();
    panel.style.setProperty('--ct', Math.max(0, r.top - p.top) + 'px');
    panel.style.setProperty('--cl', Math.max(0, r.left - p.left) + 'px');
    panel.style.setProperty('--cr', Math.max(0, p.right - r.right) + 'px');
    panel.style.setProperty('--cb', Math.max(0, p.bottom - r.bottom) + 'px');
    return true;
  }

  function q(sel) { return cur && cur.el.querySelector(sel); }
  function msg(text, kind) {
    var m = q('[data-tkm-msg]');
    if (!m) return;
    m.textContent = text || '';
    m.className = 'tkm-msg' + (kind ? ' is-' + kind : '');
  }

  /* ---------- Work surface: the crop-tool look of the signed design ---------- */

  var HANDLE = 22;
  function iw(st) { return st.img.naturalWidth || st.img.width; }
  function ih(st) { return st.img.naturalHeight || st.img.height; }
  function picRect(st) { var i = st.place.img; return { x: i.x - iw(st) * i.s / 2, y: i.y - ih(st) * i.s / 2, w: iw(st) * i.s, h: ih(st) * i.s }; }
  function frRect(st) { var f = st.place.fr; return { x: f.x - f.w / 2, y: f.y - f.h / 2, w: f.w, h: f.h }; }
  function corners(r) { return [[r.x, r.y], [r.x + r.w, r.y], [r.x, r.y + r.h], [r.x + r.w, r.y + r.h]]; }
  // The frame keeps its shape (width over height: 1 for a token) and stays on the surface.
  function keepFrameIn(st) {
    var W = F.W, fr = st.place.fr, a = st.aspect || 1, k = Math.min(1, W * 0.98 / fr.w, W * 0.98 / (fr.w / a));
    fr.w = Math.max(60, fr.w * k); fr.h = fr.w / a;
    fr.x = Math.min(W - fr.w / 2, Math.max(fr.w / 2, fr.x));
    fr.y = Math.min(W - fr.h / 2, Math.max(fr.h / 2, fr.y));
  }
  function baseScale(st) { return Math.min(F.W * 0.9 / iw(st), F.W * 0.9 / ih(st)); }

  function opts(st, t, still) {
    return { img: st.img, place: st.place, frame: st.frame, colour: st.colour, shape: st.shape, flip: st.flip, name: st.name, t: t, still: still,
      clear: st.tab === 'token' && st.img !== st.orig, mode: st.tab, aspect: st.aspect };
  }
  function still(st) { return !st.playing || !design(st.frame).anim; }

  function drawWork(st) {
    var c = st.surface, g = c.getContext('2d'), W = c.width, pr = picRect(st), fr = frRect(st), L = 34, t = clock();
    g.clearRect(0, 0, W, W);
    g.save(); g.translate(st.place.img.x, st.place.img.y); if (st.flip) g.scale(-1, 1);
    g.drawImage(st.img, -pr.w / 2, -pr.h / 2, pr.w, pr.h); g.restore();
    g.save(); g.beginPath(); g.rect(0, 0, W, W); g.rect(fr.x, fr.y, fr.w, fr.h);
    g.fillStyle = 'rgba(10,10,14,.62)'; g.fill('evenodd'); g.restore();
    var tk = Math.min(1, F.MASTER / fr.w), tw = Math.max(1, Math.round(fr.w * tk)), th = Math.max(1, Math.round(fr.h * tk));
    if (st.tmp.width !== tw || st.tmp.height !== th) { st.tmp.width = tw; st.tmp.height = th; } // resizing reallocates; render clears it anyway
    F.render(st.tmp.getContext('2d'), tw, th, opts(st, t, still(st)));
    g.drawImage(st.tmp, fr.x, fr.y, fr.w, fr.h);
    g.save(); g.strokeStyle = 'rgba(255,255,255,.28)'; g.lineWidth = 1.5; g.beginPath();
    for (var k = 1; k < 3; k++) {
      g.moveTo(fr.x + fr.w * k / 3, fr.y); g.lineTo(fr.x + fr.w * k / 3, fr.y + fr.h);
      g.moveTo(fr.x, fr.y + fr.h * k / 3); g.lineTo(fr.x + fr.w, fr.y + fr.h * k / 3);
    }
    g.stroke();
    g.strokeStyle = 'rgba(255,255,255,.7)'; g.strokeRect(fr.x, fr.y, fr.w, fr.h);
    g.strokeStyle = '#fff'; g.lineWidth = 6; g.lineCap = 'square'; g.beginPath();
    corners(fr).forEach(function (p, i) {
      var sx = i % 2 ? -1 : 1, sy = i > 1 ? -1 : 1;
      g.moveTo(p[0] + sx * L, p[1]); g.lineTo(p[0], p[1]); g.lineTo(p[0], p[1] + sy * L);
    });
    g.stroke(); g.restore();
    g.save(); g.setLineDash([6, 8]); g.strokeStyle = 'rgba(255,255,255,.45)'; g.lineWidth = 1.5; g.strokeRect(pr.x, pr.y, pr.w, pr.h); g.restore();
    corners(pr).forEach(function (p) {
      g.beginPath(); g.arc(p[0], p[1], 9, 0, Math.PI * 2); g.fillStyle = '#fff'; g.fill();
      g.lineWidth = 2; g.strokeStyle = 'rgba(0,0,0,.5)'; g.stroke();
    });
    if (st.brush && st.brushAt) {
      g.save(); g.beginPath(); g.arc(st.brushAt.x, st.brushAt.y, st.brushR, 0, Math.PI * 2);
      g.lineWidth = 4; g.strokeStyle = 'rgba(0,0,0,.55)'; g.stroke();
      g.lineWidth = 2; g.strokeStyle = st.brush === 'erase' ? '#fff' : 'rgba(170,220,255,.95)'; g.stroke(); g.restore();
    }
  }
  function drawMap(st) {
    if (st.tab !== 'token') return;
    var t = clock(), s = still(st);
    Array.prototype.forEach.call(st.el.querySelectorAll('[data-tkm-map] canvas'), function (c) {
      F.render(c.getContext('2d'), c.width, c.height, opts(st, t, s));
    });
  }
  function draw(st) {
    if (!st.img) return;
    drawWork(st); drawMap(st); syncZoom(st);
  }
  function syncZoom(st) {
    var z = st.el.querySelector('[data-tkm-zoom]');
    if (z) z.value = Math.round(st.place.img.s / baseScale(st) * 100);
  }
  function changed(st) {
    if (!st.dirty) { st.dirty = true; if (C.markDirty) C.markDirty('token-maker'); }
    draw(st); play(st);
  }
  // Pointer and wheel input can arrive more than once a frame (a fast mouse,
  // a trackpad's wheel), so a drag redraws at most once a frame: full is the whole token and its map sizes, otherwise only the work
  // surface (the brush ring following the pointer).
  function redrawSoon(st, full) {
    if (full && !st.dirty) { st.dirty = true; if (C.markDirty) C.markDirty('token-maker'); }
    st.pend = Math.max(st.pend || 0, full ? 2 : 1);
    if (st.pendRaf) return;
    st.pendRaf = requestAnimationFrame(function () {
      var k = st.pend; st.pend = 0; st.pendRaf = 0;
      if (st.closing || !st.img) return;
      if (k === 2) { draw(st); play(st); } else drawWork(st);
    });
  }

  // The frame under the pointer in the picker is drawn live with this picture,
  // over its still preview; every other preview stays a still.
  function drawHot(st) {
    if (!st.hot || !st.img) return;
    var c = st.hot.canvas, o = opts(st, clock(), !st.playing);
    o.frame = st.hot.id;
    F.render(c.getContext('2d'), c.width, c.height, o);
  }
  function moving(st) {
    return !!(st.img && st.playing && (design(st.frame).anim || (st.hot && design(st.hot.id).anim)));
  }

  // A moving frame plays at up to thirty frames a second and the map tokens and
  // the hovered preview at fifteen, and drawing never takes more than about half
  // the time, so the page stays responsive on a slow machine. The loop rests
  // with MotionRest and starts again on its wake.
  function tick(ts) {
    var st = cur;
    if (!st || st.closing) return;
    st.raf = 0;
    if (!moving(st) || resting()) return;
    if (ts >= st.nextTick) {
      var t0 = performance.now(), work = design(st.frame).anim;
      if (work) drawWork(st);
      if (++st.ticks % 2) { if (work) drawMap(st); if (st.hot && design(st.hot.id).anim) drawHot(st); }
      st.nextTick = ts + Math.max(30, (performance.now() - t0) * 2);
    }
    st.raf = requestAnimationFrame(tick);
  }
  function play(st) { if (st && !st.raf && !st.closing && moving(st)) st.raf = requestAnimationFrame(tick); }
  if (window.MotionRest) window.MotionRest.onWake(function () { play(cur); });

  /* ---------- Pointer: what was grabbed decides what moves ---------- */

  function toWork(st, e) { var r = st.surface.getBoundingClientRect(); return { x: (e.clientX - r.left) * F.W / r.width, y: (e.clientY - r.top) * F.W / r.height }; }
  function hitCorner(r, pt) {
    var c = corners(r);
    for (var i = 0; i < 4; i++) if (Math.abs(pt.x - c[i][0]) <= HANDLE && Math.abs(pt.y - c[i][1]) <= HANDLE) return true;
    return false;
  }
  function inside(r, pt) { return pt.x >= r.x && pt.x <= r.x + r.w && pt.y >= r.y && pt.y <= r.y + r.h; }
  function grab(st, pt) {
    var fr = frRect(st), pr = picRect(st);
    if (hitCorner(fr, pt)) return 'frame-size';
    if (hitCorner(pr, pt)) return 'pic-size';
    if (inside(fr, pt)) return 'frame-move';
    return 'pic-move';
  }
  var CURSOR = { 'frame-size': 'nwse-resize', 'pic-size': 'nwse-resize', 'frame-move': 'move', 'pic-move': 'grab' };

  function bindSurface(st) {
    var c = st.surface, drag = null, pinch = null, pts = new Map();
    c.addEventListener('pointermove', function (e) {
      if (!st.img) return;
      var pt = toWork(st, e);
      if (st.brush && !pinch) {
        if (drag) pts.set(e.pointerId, pt);
        st.brushAt = pt;
        if (drag && drag.kind === 'paint') { paintStroke(st, drag.last, pt); drag.last = pt; redrawSoon(st, true); }
        else { c.style.cursor = 'none'; redrawSoon(st, false); }
        return;
      }
      if (!drag) { c.style.cursor = CURSOR[grab(st, pt)]; return; }
      pts.set(e.pointerId, pt);
      var p = st.place;
      if (pts.size === 2 && pinch) {
        var a = Array.from(pts.values()), d = Math.hypot(a[0].x - a[1].x, a[0].y - a[1].y);
        p.img.s = Math.max(0.02, pinch.s * d / pinch.d); redrawSoon(st, true); return;
      }
      var dx = pt.x - drag.last.x, dy = pt.y - drag.last.y; drag.last = pt;
      if (drag.kind === 'frame-move') { p.fr.x += dx; p.fr.y += dy; keepFrameIn(st); }
      else if (drag.kind === 'pic-move') { p.img.x += dx; p.img.y += dy; }
      else if (drag.kind === 'frame-size') { p.fr.w = Math.max(60, 2 * Math.max(Math.abs(pt.x - p.fr.x), Math.abs(pt.y - p.fr.y))); keepFrameIn(st); }
      else if (drag.kind === 'pic-size') { p.img.s = Math.max(0.02, Math.hypot(pt.x - p.img.x, pt.y - p.img.y) / (Math.hypot(iw(st), ih(st)) / 2)); }
      redrawSoon(st, true);
    });
    c.addEventListener('pointerdown', function (e) {
      if (!st.img) return;
      c.setPointerCapture(e.pointerId);
      var pt = toWork(st, e); pts.set(e.pointerId, pt);
      if (pts.size === 2) { var a = Array.from(pts.values()); pinch = { d: Math.hypot(a[0].x - a[1].x, a[0].y - a[1].y), s: st.place.img.s }; return; }
      hideDone(st);
      if (st.brush && st.work) {
        drag = { kind: 'paint', last: pt }; st.brushAt = pt;
        paintStroke(st, pt, pt); changed(st);
        return;
      }
      drag = { kind: grab(st, pt), last: pt };
      if (drag.kind === 'pic-move') c.style.cursor = 'grabbing';
    });
    function up(e) { pts.delete(e.pointerId); if (pts.size < 2) pinch = null; if (!pts.size) drag = null; }
    c.addEventListener('pointerup', up); c.addEventListener('pointercancel', up);
    c.addEventListener('pointerleave', function () { if (st.brushAt && !drag) { st.brushAt = null; drawWork(st); } });
    // Zoom is gentle: one wheel tick is a small step.
    c.addEventListener('wheel', function (e) {
      if (!st.img) return;
      e.preventDefault(); var i = st.place.img; i.s = Math.max(0.02, i.s * (e.deltaY < 0 ? 1.05 : 1 / 1.05)); redrawSoon(st, true);
    }, { passive: false });
    c.addEventListener('keydown', function (e) {
      if (!st.img) return;
      var fr = st.place.fr, step = e.shiftKey ? 40 : 10, used = true;
      if (e.key === 'ArrowLeft') fr.x -= step; else if (e.key === 'ArrowRight') fr.x += step;
      else if (e.key === 'ArrowUp') fr.y -= step; else if (e.key === 'ArrowDown') fr.y += step;
      else if (e.key === '+' || e.key === '=') fr.w *= 1.05;
      else if (e.key === '-') fr.w /= 1.05; else used = false;
      if (used) { e.preventDefault(); keepFrameIn(st); changed(st); }
    });
  }

  /* ---------- The picker: a group, then one of its frames ---------- */

  // A frame's still preview is one tile of the sprite, in the engine's design order.
  function sprite(el, id) {
    var url = assets().previews, i = -1, rows = Math.ceil(F.designs.length / PV_COLS);
    for (var k = 0; k < F.designs.length; k++) if (F.designs[k].id === id) i = k;
    if (!url || i < 0) return;
    el.style.backgroundImage = 'url("' + url + '")';
    el.style.backgroundSize = (PV_COLS * 100) + '% ' + (rows * 100) + '%';
    el.style.backgroundPosition = ((i % PV_COLS) / (PV_COLS - 1) * 100) + '% ' + (rows > 1 ? Math.floor(i / PV_COLS) / (rows - 1) * 100 : 0) + '%';
  }
  function known(id) { return F.designs.some(function (d) { return d.id === id; }); }
  // The Picture tab offers only the frames that suit a rectangle that holds still.
  function offered(st, id) { return known(id) && (st.tab !== 'picture' || F.fits(id, 'picture')); }
  function groupsFor(st) {
    var gs = F.groups.filter(function (g) { return g.ids.some(function (id) { return offered(st, id); }); });
    return gs.length ? gs : F.groups;
  }

  function buildGroups(st) {
    st.el.querySelector('[data-tkm-groups]').innerHTML = groupsFor(st).map(function (g) {
      return '<button type="button" class="tkm-chip" data-g="' + esc(g.id) + '" title="' + esc(g.line) + '" aria-pressed="false">' + esc(g.name) + '</button>';
    }).join('');
  }
  function showGroup(st, gid) {
    var gs = groupsFor(st), g = gs.filter(function (x) { return x.id === gid; })[0] || gs[0];
    st.group = g.id;
    Array.prototype.forEach.call(st.el.querySelectorAll('[data-tkm-groups] button'), function (b) { b.setAttribute('aria-pressed', String(b.getAttribute('data-g') === g.id)); });
    var box = st.el.querySelector('[data-tkm-frames]');
    unhot(st);
    box.innerHTML = g.ids.filter(function (id) { return offered(st, id); }).concat(['none']).map(function (id) {
      return '<button type="button" class="tkm-fr" data-v="' + esc(id) + '" aria-pressed="' + (id === st.frame) + '">' +
        '<span class="tkm-pv" aria-hidden="true"></span><span class="tkm-fr-n">' + esc(design(id).name) + '</span></button>';
    }).join('');
    Array.prototype.forEach.call(box.querySelectorAll('.tkm-fr'), function (b) { sprite(b.firstChild, b.getAttribute('data-v')); });
  }
  function chooseFrame(st, id) {
    st.frame = offered(st, id) ? id : 'none';
    var g = groupOf(st.frame);
    if (g && g !== st.group) showGroup(st, g);
    Array.prototype.forEach.call(st.el.querySelectorAll('[data-tkm-frames] .tkm-fr'), function (b) { b.setAttribute('aria-pressed', String(b.getAttribute('data-v') === st.frame)); });
    syncFrame(st);
  }
  function syncFrame(st) {
    var d = design(st.frame), note = d.blurb, mb = st.el.querySelector('[data-tkm-motion]');
    var token = st.tab === 'token', pick = st.el.querySelector('[data-tkm-motionpick]'), can = token && d.anim && loopOK(st);
    if (d.roundOnly && st.shape === 'square' && token) note += ' Round only.';
    if (token && d.anim) {
      if (!loopCapable()) note += ' This browser cannot record a see-through loop, so the token is saved as its still picture. Chrome and Edge can make it move.';
      else if (!st.o.entityId) note += ' A moving token can be made once the page is saved; for now it is saved as its still picture.';
      else if (st.motion === 'moving') note += ' Saving also records a ' + LOOP_S + '-second loop that plays on the map in Foundry, with the still picture as its fallback.' +
        (motionOK() ? '' : ' The preview holds still while motion is set to Calm or Off; the saved token still moves in Foundry, which has its own motion setting.');
      else note += ' Saved as its still picture. Choose Moving to save a loop too.' + (motionOK() ? '' : ' The preview holds still while motion is set to Calm or Off.');
    }
    st.el.querySelector('[data-tkm-note]').textContent = note;
    pick.hidden = !can;
    Array.prototype.forEach.call(pick.querySelectorAll('button'), function (b) { b.setAttribute('aria-pressed', String(b.getAttribute('data-v') === st.motion)); });
    mb.hidden = !d.anim || !motionOK() || !token;
    mb.textContent = st.playing ? 'Pause motion' : 'Play motion';
    st.el.querySelector('[data-tkm-colours]').hidden = d.id === 'none';
  }

  // A moving frame that the pointer rests on (or keyboard focus reaches) plays
  // in its tile with this picture and colour; the still frames keep their
  // previews, which already show them as they are. Resting first, as a peek
  // does, means sweeping across the picker starts nothing.
  var HOT_MS = 250;
  function hot(st, btn) {
    var id = btn && btn.getAttribute('data-v');
    if (st.hot && st.hot.id === id) return;
    unhot(st);
    if (!st.img || !id || !design(id).anim || !st.playing) return;
    st.hotTimer = setTimeout(function () {
      if (cur !== st || !btn.isConnected) return;
      btn.querySelector('.tkm-pv').appendChild(st.hotCanvas);
      st.hot = { id: id, canvas: st.hotCanvas };
      drawHot(st); play(st);
    }, HOT_MS);
  }
  function unhot(st) {
    clearTimeout(st.hotTimer);
    st.hot = null;
    if (st.hotCanvas.parentNode) st.hotCanvas.parentNode.removeChild(st.hotCanvas);
  }

  /* ---------- Background: noticed, cleared and touched up ---------- */

  // Whether each picture's offer was answered, so it is asked once: the
  // newest hundred, by picture.
  function bgAnswers() {
    try { var v = JSON.parse(localStorage.getItem(STORE_BG) || '[]'); return Array.isArray(v) ? v : []; } catch (e) { return []; }
  }
  function bgAnswer(key) {
    var all = bgAnswers();
    for (var i = 0; i < all.length; i++) if (all[i] && all[i].k === key) return all[i];
    return null;
  }
  // The stage records the same per-picture answer, so either tool repeats it.
  function bgSet(key, answer) {
    if (!key) return;
    var all = bgAnswers().filter(function (a) { return a && a.k !== key; });
    all.unshift(answer === 'remove' ? { k: key, a: 'remove', s: 'medium' } : { k: key, a: 'keep' });
    try { localStorage.setItem(STORE_BG, JSON.stringify(all.slice(0, 100))); } catch (e) { /* private window */ }
  }
  function bgRemember(st) {
    if (!st.bgKey) return;
    var all = bgAnswers().filter(function (a) { return a && a.k !== st.bgKey; });
    // A smart cutout is not repeated on open (it needs the download), so it
    // counts as an answer that stops the offer.
    all.unshift(st.cut.auto && st.cut.mode === 'edge' ? { k: st.bgKey, a: 'remove', s: st.cut.strength } : { k: st.bgKey, a: 'keep' });
    try { localStorage.setItem(STORE_BG, JSON.stringify(all.slice(0, 100))); } catch (e) { /* private window */ }
  }
  function pictureKey(url) {
    try { var u = new URL(url, location.href); return u.pathname; } catch (e) { return ''; }
  }

  function freshCut() { return { auto: false, mode: 'edge', strength: 'medium', smart: null, paint: null, painted: false, canvas: null, out: null }; }

  // The maker draws whichever picture is current; swapping keeps the framing,
  // since the copy may be smaller than the picture.
  function swapImg(st, img, k) {
    if (st.img === img) return;
    st.place.img.s *= st.imgK / k;
    st.img = img; st.imgK = k;
  }

  // A working copy of the picture, read once, for the cutout to look at. A
  // picture whose pixels cannot be read leaves the wand off.
  function prepCutout(st, img, key) {
    loadCutout().then(function (T) {
      if (cur !== st || st.orig !== img) return;
      var w0 = img.naturalWidth || img.width, h0 = img.naturalHeight || img.height, k = Math.min(1, CUT_PX / Math.max(w0, h0));
      var c = document.createElement('canvas'), w = Math.max(1, Math.round(w0 * k)), h = Math.max(1, Math.round(h0 * k)), px;
      c.width = w; c.height = h;
      try { var g = c.getContext('2d', { willReadFrequently: true }); g.drawImage(img, 0, 0, w, h); px = g.getImageData(0, 0, w, h); } catch (e) { return; }
      st.work = { px: px, k: w / w0, T: T };
      st.bg = T.detect(px);
      st.bgKey = key || '';
      st.el.querySelector('[data-tkm-wand]').hidden = false;
      var was = key ? bgAnswer(key) : null;
      if (was && was.a === 'remove' && st.bg.kind !== 'clear') {
        setAuto(st, true, T.strengths.indexOf(was.s) >= 0 ? was.s : 'medium', true);
        showOffer(st, 'again');
      } else if (!was && st.bg.sure) {
        showOffer(st, 'ask');
      }
      syncBg(st);
    }).catch(function () { /* the wand stays off; the maker works as before */ });
  }

  function cutActive(st) { return st.cut.auto || st.cut.painted; }

  // Draws the cleared copy for a rectangle of it (all of it by default) and
  // makes it, or the untouched picture, the one the token is drawn from.
  function recompose(st, x0, y0, x1, y1) {
    var W = st.work, cut = st.cut;
    // The cutout belongs to the token view; it is drawn again on return to it.
    if (!W || st.tab !== 'token') return;
    if (!cutActive(st)) { swapImg(st, st.orig, 1); return; }
    var w = W.px.width, h = W.px.height;
    if (!cut.canvas) {
      cut.canvas = document.createElement('canvas'); cut.canvas.width = w; cut.canvas.height = h;
      cut.out = cut.canvas.getContext('2d').createImageData(w, h);
      x0 = undefined;
    }
    if (x0 === undefined) { x0 = 0; y0 = 0; x1 = w; y1 = h; }
    x0 = Math.max(0, x0); y0 = Math.max(0, y0); x1 = Math.min(w, x1); y1 = Math.min(h, y1);
    if (x1 <= x0 || y1 <= y0) return;
    var smart = cut.auto && cut.mode === 'smart', auto = !cut.auto ? null : smart ? cut.smart : W.T.mask(W.px, st.bg, cut.strength);
    W.T.compose(W.px, smart ? null : st.bg, auto, cut.paint, cut.out, x0, y0, x1, y1);
    cut.canvas.getContext('2d').putImageData(cut.out, 0, 0, x0, y0, x1 - x0, y1 - y0);
    swapImg(st, cut.canvas, W.k);
  }

  // A change to the whole picture fades in over the old one, unless motion is Off.
  function fadeFrom(st) {
    if (st.el.classList.contains('is-still') || motionLevel() === 'off') return;
    var c = st.surface, ghost = document.createElement('canvas');
    ghost.width = c.width; ghost.height = c.height; ghost.className = 'tkm-ghost';
    ghost.getContext('2d').drawImage(c, 0, 0);
    c.parentNode.insertBefore(ghost, c.nextSibling);
    requestAnimationFrame(function () { requestAnimationFrame(function () { ghost.classList.add('is-gone'); }); });
    setTimeout(function () { ghost.remove(); }, 400);
  }

  // Clears the backdrop (or puts it back) at a strength. quiet is for
  // repeating the person's earlier answer on open, which is not a new edit.
  function setAuto(st, on, strength, quiet) {
    if (!st.work || st.bg.kind === 'clear') return;
    if (!quiet) fadeFrom(st);
    st.cut.auto = !!on; st.cut.mode = 'edge';
    if (strength) st.cut.strength = strength;
    recompose(st);
    syncBg(st);
    if (quiet) draw(st); else { bgRemember(st); changed(st); }
  }
  function putBack(st) {
    fadeFrom(st);
    st.cut.auto = false; st.cut.mode = 'edge'; st.cut.paint = null; st.cut.painted = false;
    recompose(st);
    syncBg(st); bgRemember(st); changed(st);
  }

  // Erase or Restore along a stroke, in the copy's pixels.
  function paintStroke(st, a, b) {
    var W = st.work, cut = st.cut;
    if (!W) return;
    var w = W.px.width, h = W.px.height;
    if (!cut.paint) cut.paint = new Uint8Array(w * h);
    if (!cut.painted) { cut.painted = true; recompose(st); syncBg(st); }
    var p = st.place.img, s = p.s, v = st.brush === 'erase' ? 1 : 2, r = Math.max(1, st.brushR / s);
    function src(pt) { var dx = (pt.x - p.x) / s; return { x: (st.flip ? -dx : dx) + w / 2, y: (pt.y - p.y) / s + h / 2 }; }
    var A = src(a), B = src(b), len = Math.hypot(B.x - A.x, B.y - A.y), n = Math.max(1, Math.ceil(len / (r / 3)));
    var x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
    for (var k = 0; k <= n; k++) {
      var cx = A.x + (B.x - A.x) * k / n, cy = A.y + (B.y - A.y) * k / n;
      var ya = Math.max(0, Math.floor(cy - r)), yb = Math.min(h - 1, Math.ceil(cy + r)), xa = Math.max(0, Math.floor(cx - r)), xb = Math.min(w - 1, Math.ceil(cx + r));
      for (var y = ya; y <= yb; y++) for (var x = xa; x <= xb; x++) {
        var dx = x + 0.5 - cx, dy = y + 0.5 - cy;
        if (dx * dx + dy * dy <= r * r) cut.paint[y * w + x] = v;
      }
      if (xa <= xb && ya <= yb) { x0 = Math.min(x0, xa); y0 = Math.min(y0, ya); x1 = Math.max(x1, xb + 1); y1 = Math.max(y1, yb + 1); }
    }
    if (x1 > x0) recompose(st, x0, y0, x1, y1);
  }

  /* The smart cutout: downloaded once per page, on first use, then run in a worker. */

  // Fetches a file, reporting bytes as they arrive.
  function fetchCounted(url, tally) {
    return fetch(url, { credentials: 'same-origin' }).then(function (r) {
      if (!r.ok || !r.body) throw new Error('download');
      var total = Number(r.headers.get('Content-Length')) || 0, got = 0, parts = [], reader = r.body.getReader();
      tally(url, 0, total);
      function pump() {
        return reader.read().then(function (c) {
          if (c.done) {
            var all = new Uint8Array(got), at = 0;
            parts.forEach(function (p) { all.set(p, at); at += p.length; });
            return all.buffer;
          }
          parts.push(c.value); got += c.value.length; tally(url, got, total);
          return pump();
        });
      }
      return pump();
    });
  }

  var smartLoad = null, smartTick = null;
  function smartWorker() {
    if (smartLoad) return smartLoad;
    var a = assets(), seen = {}, load;
    // A failed download's other file can still be arriving; it must not
    // move the bar of a later try.
    function tally(url, got, total) {
      if (smartLoad !== load) return;
      seen[url] = [got, total];
      var g = 0, t = 0;
      Object.keys(seen).forEach(function (k) { g += seen[k][0]; t += seen[k][1]; });
      if (smartTick) smartTick(g, t);
    }
    load = smartLoad = Promise.all([fetchCounted(a['smart-model'], tally), fetchCounted(a['smart-wasm'], tally)]).then(function (r) {
      return new Promise(function (resolve, reject) {
        var w = new Worker(a['smart-worker']);
        w.onmessage = function (e) {
          var m = e.data || {};
          if (m.type === 'ready') { w.onmessage = null; resolve(w); }
          else if (m.type === 'error') { w.terminate(); reject(new Error('start')); }
        };
        w.onerror = function () { w.terminate(); reject(new Error('start')); };
        w.postMessage({ type: 'init', ort: a['smart-ort'], mjs: a['smart-mjs'], wasm: r[1], model: r[0] }, [r[0], r[1]]);
      });
    });
    smartLoad.catch(function () { smartLoad = null; });
    return smartLoad;
  }
  function smartAvailable() {
    var a = assets();
    return !!(a['smart-worker'] && a['smart-ort'] && a['smart-mjs'] && a['smart-wasm'] && a['smart-model'] && window.Worker && window.fetch);
  }

  // The model's mask, 1024 square, scaled to the working copy and given a
  // firmer edge, since the model leaves a faint haze where it is unsure.
  function maskToWork(mask, w, h) {
    var S = 1024, a = document.createElement('canvas'), b = document.createElement('canvas');
    a.width = a.height = S; b.width = w; b.height = h;
    var ga = a.getContext('2d'), id = ga.createImageData(S, S);
    for (var i = 0; i < S * S; i++) id.data[i * 4 + 3] = mask[i];
    ga.putImageData(id, 0, 0);
    var gb = b.getContext('2d', { willReadFrequently: true });
    gb.imageSmoothingQuality = 'high'; gb.drawImage(a, 0, 0, w, h);
    var d = gb.getImageData(0, 0, w, h).data, out = new Uint8Array(w * h);
    for (var k = 0; k < out.length; k++) out[k] = Math.max(0, Math.min(255, Math.round((d[k * 4 + 3] - 24) * 255 / 206)));
    return out;
  }

  function smartUI(st, state, got, total) {
    var el = st.el, btn = el.querySelector('[data-tkm-smart-go]'), label = el.querySelector('[data-tkm-smart-l]'), bar = el.querySelector('[data-tkm-bar]');
    btn.disabled = state !== 'idle';
    btn.classList.toggle('is-busy', state !== 'idle');
    label.textContent = state === 'download' ? 'Getting the cutout tool ready\u2026' : state === 'run' ? 'Cutting out\u2026' : 'Cut out the figure';
    bar.hidden = state !== 'download';
    el.querySelector('[data-tkm-smart-spin]').hidden = state === 'idle';
    if (state === 'download') {
      var f = total ? got / total : 0;
      bar.firstChild.style.width = Math.round(f * 100) + '%';
      bar.setAttribute('aria-valuenow', String(Math.round(f * 100)));
      bar.setAttribute('aria-valuetext', total ? Math.round(got / 1048576) + ' of ' + Math.round(total / 1048576) + ' MB' : 'Starting');
    }
    if (state === 'idle') el.querySelector('[data-tkm-smart-n]').hidden = !!smartLoad;
    else el.querySelector('[data-tkm-smart-n]').textContent = state === 'run' ? 'This takes a few seconds.' : 'Downloading once, about 60 MB.';
  }

  function smartRun(st) {
    var W = st.work;
    if (!W || st.smartBusy) return;
    st.smartBusy = true; st.smartError = '';
    smartTick = function (g, t) { if (cur === st && st.smartBusy) smartUI(st, 'download', g, t); };
    smartUI(st, smartLoad ? 'run' : 'download', 0, 0);
    syncBg(st);
    smartWorker().then(function (w) {
      if (cur !== st) return null;
      smartUI(st, 'run');
      var S = 1024, c = document.createElement('canvas');
      c.width = c.height = S;
      var g = c.getContext('2d', { willReadFrequently: true });
      g.drawImage(st.orig, 0, 0, S, S);
      var px = g.getImageData(0, 0, S, S).data;
      return new Promise(function (resolve, reject) {
        w.onmessage = function (e) {
          var m = e.data || {};
          w.onmessage = null;
          if (m.type === 'mask') resolve(m.mask); else reject(new Error('run'));
        };
        w.postMessage({ type: 'run', pixels: px }, [px.buffer]);
      }).catch(function () { throw new Error('run'); });
    }).then(function (mask) {
      st.smartBusy = false;
      if (cur !== st) return;
      if (!mask || st.work !== W) { smartUI(st, 'idle'); syncBg(st); return; }
      fadeFrom(st);
      st.cut.smart = maskToWork(mask, W.px.width, W.px.height);
      st.cut.auto = true; st.cut.mode = 'smart';
      recompose(st);
      smartUI(st, 'idle'); syncBg(st); bgRemember(st); changed(st);
    }).catch(function (e) {
      st.smartBusy = false;
      if (cur !== st) return;
      st.smartError = e && e.message === 'run' ? 'The cutout did not work on this picture. Clear the background or use the brushes instead.' :
        'The cutout tool could not be downloaded. Check your connection and try again.';
      smartUI(st, 'idle'); syncBg(st);
    });
  }

  var OFFER_TEXT = {
    checker: 'This picture has a painted checkerboard behind it, so it won’t be see-through on the map.',
    flat: 'This picture has a plain backdrop behind it, so it won’t be see-through on the map.',
    done: 'Background removed.',
    again: 'Background removed, as you chose last time.'
  };
  // The note over the stage: the offer, then what was done with Undo, which
  // stays until the person moves on to framing or opens the wand.
  function showOffer(st, mode) {
    var box = st.el.querySelector('[data-tkm-offer]');
    st.offer = mode;
    if (!mode) { box.classList.remove('is-on'); box.hidden = true; return; }
    st.el.querySelector('[data-tkm-offer-t]').textContent = mode === 'ask' ? OFFER_TEXT[st.bg.kind] || OFFER_TEXT.flat : OFFER_TEXT[mode];
    st.el.querySelector('[data-tkm-ask]').hidden = mode !== 'ask';
    st.el.querySelector('[data-tkm-did]').hidden = mode === 'ask';
    if (box.hidden) {
      box.hidden = false;
      requestAnimationFrame(function () { requestAnimationFrame(function () { box.classList.add('is-on'); }); });
    }
  }
  function hideDone(st) { if (st.offer === 'done' || st.offer === 'again') showOffer(st, ''); }

  var KIND_NAME = { checker: 'the painted checkerboard', flat: 'the plain backdrop', busy: 'the colour round the edge' };
  function syncBg(st) {
    var el = st.el, cut = st.cut, bg = st.bg || { kind: 'busy' }, line;
    if (st.smartError) line = st.smartError;
    else if (cut.auto && cut.mode === 'smart') line = 'Cut out by the smart cutout. Erase or Restore to touch up the edge.';
    else if (cut.auto) line = 'Cleared ' + (KIND_NAME[bg.kind] || KIND_NAME.busy) + '. Erase or Restore to touch up the edge.';
    else if (bg.kind === 'clear') line = 'This picture is already see-through round its edge. Erase paints away anything else.';
    else if (bg.sure && bg.kind === 'checker') line = 'There is a painted checkerboard behind this picture.';
    else if (bg.sure) line = 'There is a plain backdrop behind this picture.';
    else if (st.smartOK) line = 'No plain backdrop was found. Cut out the figure finds the creature in any picture; Clear takes only what matches the colour round the edge.';
    else line = 'No plain backdrop was found. Clearing takes what matches the colour round the edge.';
    var sl = el.querySelector('[data-tkm-bgs]');
    sl.textContent = line;
    sl.classList.toggle('is-error', !!st.smartError);
    el.querySelector('[data-tkm-smart]').hidden = !st.smartOK || (cut.auto && cut.mode === 'smart');
    var rm = el.querySelector('[data-tkm-bgrm]');
    rm.hidden = cut.auto || bg.kind === 'clear';
    rm.disabled = !!st.smartBusy;
    el.querySelector('[data-tkm-bgback]').hidden = !cutActive(st);
    Array.prototype.forEach.call(el.querySelectorAll('[data-tkm-str] button'), function (b) {
      b.disabled = !cut.auto || !!st.smartBusy; b.setAttribute('aria-pressed', String(cut.mode === 'edge' && b.getAttribute('data-v') === cut.strength));
    });
    Array.prototype.forEach.call(el.querySelectorAll('[data-tkm-brush] button'), function (b) { b.setAttribute('aria-pressed', String(b.getAttribute('data-v') === st.brush)); });
    el.querySelector('[data-tkm-bsize]').disabled = !st.brush;
    el.querySelector('[data-tkm-bgd]').classList.toggle('is-brushing', !!st.brush);
    el.querySelector('[data-tkm-wand]').classList.toggle('is-on', cutActive(st));
    el.querySelector('[data-tkm-hint]').textContent = st.brush ?
      (st.brush === 'erase' ? 'Paint over what should go. ' : 'Paint over what should come back. ') + 'Choose Move to frame the token again.' : HINT;
    st.surface.style.cursor = st.brush ? 'none' : '';
  }
  function setBrush(st, v) {
    st.brush = v === 'erase' || v === 'restore' ? v : '';
    if (!st.brush) st.brushAt = null;
    syncBg(st); if (st.img) drawWork(st);
  }

  // The wand's drawer hangs from the wand, over the top of the stage.
  function bgDrawer(st, open) {
    var d = st.el.querySelector('[data-tkm-bgd]'), wand = st.el.querySelector('[data-tkm-wand]');
    if (open === !d.hidden) return;
    wand.setAttribute('aria-expanded', String(open));
    if (open) {
      hideDone(st);
      d.hidden = false;
      requestAnimationFrame(function () { requestAnimationFrame(function () { d.classList.add('is-on'); }); });
      var f = d.querySelector('button:not([hidden]):not([disabled])');
      if (f) f.focus({ preventScroll: true });
    } else {
      d.classList.remove('is-on'); d.hidden = true;
      setBrush(st, '');
    }
  }

  /* ---------- The two tabs, and what is remembered on the page ---------- */

  // Each tab has its own frame, colour, placement, picture and flip. The tab not
  // showing keeps its view in st.alt, and switching swaps the two, so every
  // drawing and pointer function reads the one view in front of it.
  var VIEW = ['frame', 'colour', 'place', 'img', 'imgK', 'flip', 'aspect', 'aspName'];
  function swapView(st) {
    var other = st.alt || {};
    st.alt = {};
    VIEW.forEach(function (k) { st.alt[k] = st[k]; st[k] = other[k]; });
  }
  function aspectName(a) { return a && ASPECTS[a] ? a : 'portrait'; }

  function num(v) { return typeof v === 'number' && isFinite(v); }
  function r2(v) { return Math.round(v * 100) / 100; }
  // A placement as saved: numbers only, and the picture's scale in the
  // original picture's units so a cutout on or off does not change it.
  function packPlace(p, k) {
    return { img: { x: r2(p.img.x), y: r2(p.img.y), s: Math.round(p.img.s * k * 10000) / 10000 }, fr: { x: r2(p.fr.x), y: r2(p.fr.y), w: r2(p.fr.w), h: r2(p.fr.h) } };
  }
  // A saved placement, if it still makes sense for this picture: sane numbers,
  // a frame on the surface, and the picture still under most of it. A picture
  // that was swapped for another size fails this and starts fresh.
  function readPlace(raw, img, a) {
    var i = raw && raw.img, f = raw && raw.fr, W = F.W;
    if (!i || !f || !num(i.x) || !num(i.y) || !num(i.s) || !num(f.x) || !num(f.y) || !num(f.w) || !num(f.h)) return null;
    if (i.s < 0.01 || i.s > 50 || f.w < 60 || f.w > W || f.h < 40 || f.h > W) return null;
    if (Math.abs(f.w / f.h - a) > 0.05) return null;
    if (f.x < f.w / 2 - 1 || f.x > W - f.w / 2 + 1 || f.y < f.h / 2 - 1 || f.y > W - f.h / 2 + 1) return null;
    var pw = (img.naturalWidth || img.width) * i.s, ph = (img.naturalHeight || img.height) * i.s;
    var ox = Math.min(f.x + f.w / 2, i.x + pw / 2) - Math.max(f.x - f.w / 2, i.x - pw / 2);
    var oy = Math.min(f.y + f.h / 2, i.y + ph / 2) - Math.max(f.y - f.h / 2, i.y - ph / 2);
    if (ox <= 0 || oy <= 0 || ox * oy < 0.4 * f.w * f.h) return null;
    return { img: { x: i.x, y: i.y, s: i.s }, fr: { x: f.x, y: f.y, w: f.w, h: f.h } };
  }
  // The page's token_framing, trimmed to what is understood; null when it is
  // missing or bad.
  function readFraming(raw) {
    if (typeof raw === 'string') { try { raw = JSON.parse(raw); } catch (e) { return null; } }
    if (!raw || typeof raw !== 'object' || raw.v !== 1 || typeof raw.frame !== 'string') return null;
    var out = { v: 1, frame: raw.frame, colour: /^#[0-9a-f]{6}$/i.test(raw.colour || '') ? raw.colour : '', shape: raw.shape === 'square' ? 'square' : 'round', flip: raw.flip === true, place: raw.place || null };
    var p = raw.picture;
    if (p && typeof p === 'object' && typeof p.frame === 'string') {
      out.picture = { frame: p.frame, colour: /^#[0-9a-f]{6}$/i.test(p.colour || '') ? p.colour : '', aspect: aspectName(p.aspect), place: p.place || null };
    }
    return out;
  }

  // The view of one tab, whichever is in front.
  function viewOf(st, tab) { return st.tab === tab ? st : st.alt; }
  function tokenPart(st) {
    var v = viewOf(st, 'token');
    return { frame: v.frame, colour: v.colour, shape: st.shape, flip: !!v.flip, place: packPlace(v.place, v.imgK) };
  }
  function picturePart(st) {
    var v = viewOf(st, 'picture');
    return { frame: v.frame, colour: v.colour, aspect: v.aspName, place: packPlace(v.place, 1) };
  }
  // What a save writes as token_framing. The tab saved brings its own current
  // state; the other tab keeps what was last saved, so an unsaved change on one
  // tab never lands in the page through the other's save.
  function framingFor(st, tab) {
    var kept = st.saved, f = { v: 1 };
    var tk = tab === 'token' ? tokenPart(st) : kept ? { frame: kept.frame, colour: kept.colour, shape: kept.shape, flip: kept.flip, place: kept.place } : tokenPart(st);
    Object.keys(tk).forEach(function (k) { f[k] = tk[k]; });
    var pic = tab === 'picture' ? picturePart(st) : kept && kept.picture;
    if (pic) f.picture = pic;
    return f;
  }

  // The Picture tab's first view: the whole page picture, from what was saved
  // when it still fits, or fresh.
  function pictureView(st) {
    var img = st.pageImg, sv = st.saved && st.saved.picture, name = sv ? sv.aspect : 'portrait', a = ASPECTS[name];
    var pl = sv && readPlace(sv.place, img, a);
    var first = F.designs.filter(function (d) { return F.fits(d.id, 'picture'); })[0];
    return {
      frame: sv && known(sv.frame) && F.fits(sv.frame, 'picture') ? sv.frame : first ? first.id : 'none', colour: sv ? sv.colour : '',
      place: pl || F.place(img, 'picture', a), img: img, imgK: 1, flip: false, aspect: a, aspName: name
    };
  }

  function setTab(st, tab) {
    if (st.tab === tab || !st.ready || st.saving) return;
    if (tab === 'picture' && !st.pageImg) return;
    if (!st.alt) st.alt = pictureView(st); // the other view, ready to swap in
    var d = st.el.querySelector('[data-tkm-bgd]');
    if (!d.hidden) bgDrawer(st, false);
    swapView(st);
    st.tab = tab;
    var el = st.el;
    el.classList.toggle('is-picture', tab === 'picture');
    // The panel is whichever tab is selected; the fade is CSS and is off under
    // reduced motion and Off, so only the class needs re-arming here.
    var panel = el.querySelector('.tkm-body');
    panel.setAttribute('aria-labelledby', 'tkm-tab-' + tab);
    panel.classList.remove('is-tabfade'); void panel.offsetWidth; panel.classList.add('is-tabfade');
    document.getElementById('tkm-title').textContent = (tab === 'picture' ? 'Picture for ' : 'Token for ') + (st.o.name || 'this page');
    Array.prototype.forEach.call(el.querySelectorAll('[data-tkm-tab]'), function (b) {
      var on = b.getAttribute('data-tkm-tab') === tab;
      b.setAttribute('aria-selected', String(on)); b.tabIndex = on ? 0 : -1;
    });
    el.querySelector('[data-tkm-save]').textContent = tab === 'picture' ? 'Save the framed picture' : 'Save as the token';
    unhot(st);
    buildGroups(st);
    showGroup(st, groupOf(st.frame));
    chooseFrame(st, st.frame);
    setColour(st, st.colour, nameOf(st.colour));
    syncAspect(st);
    if (tab === 'token' && st.work) recompose(st);
    msg('');
    draw(st); play(st);
  }
  function syncAspect(st) {
    Array.prototype.forEach.call(st.el.querySelectorAll('[data-tkm-aspect] button'), function (b) { b.setAttribute('aria-pressed', String(b.getAttribute('data-v') === st.aspName)); });
  }
  function setAspect(st, name) {
    if (st.tab !== 'picture' || !ASPECTS[name]) return;
    var fr = st.place.fr;
    st.aspName = name; st.aspect = ASPECTS[name];
    fr.h = fr.w / st.aspect;
    keepFrameIn(st);
    syncAspect(st);
  }

  /* ---------- Controls ---------- */

  function setColour(st, value, name) {
    st.colour = value;
    Array.prototype.forEach.call(st.el.querySelectorAll('[data-tkm-colour]'), function (b) { b.setAttribute('aria-pressed', String(name !== '' && b.getAttribute('data-tkm-colour') === value)); });
    st.el.querySelector('[data-tkm-cname]').textContent = value ? (name || 'Your colour') : 'Original: each frame in its own colours.';
  }
  function setShape(st, v) {
    st.shape = v === 'square' ? 'square' : 'round';
    Array.prototype.forEach.call(st.el.querySelectorAll('[data-tkm-shape] button'), function (b) { b.setAttribute('aria-pressed', String(b.getAttribute('data-v') === st.shape)); });
  }
  function fill(st) {
    var fr = st.place.fr;
    st.place.img = { x: fr.x, y: fr.y, s: Math.max(fr.w / iw(st), fr.h / ih(st)) };
  }

  function bindControls(st) {
    var el = st.el;
    el.addEventListener('click', function (e) {
      var t = e.target, b;
      if (t.closest('[data-tkm-close]')) { close(); return; }
      if (t.closest('[data-tkm-save]')) { save(); return; }
      if (!st.ready) return;
      if ((b = t.closest('[data-tkm-tab]'))) { setTab(st, b.getAttribute('data-tkm-tab')); return; }
      if ((b = t.closest('[data-tkm-aspect] button'))) { setAspect(st, b.getAttribute('data-v')); changed(st); return; }
      if ((b = t.closest('[data-tkm-motionpick] button'))) {
        st.motion = b.getAttribute('data-v') === 'moving' ? 'moving' : 'still'; syncFrame(st);
        if (!st.dirty) { st.dirty = true; if (C.markDirty) C.markDirty('token-maker'); }
        return;
      }
      if ((b = t.closest('[data-tkm-groups] button'))) {
        showGroup(st, b.getAttribute('data-g'));
        var first = el.querySelector('[data-tkm-frames] .tkm-fr');
        if (first && groupOf(st.frame) !== st.group) { chooseFrame(st, first.getAttribute('data-v')); changed(st); }
        return;
      }
      if ((b = t.closest('.tkm-fr'))) { chooseFrame(st, b.getAttribute('data-v')); changed(st); return; }
      if ((b = t.closest('[data-tkm-shape] button'))) { setShape(st, b.getAttribute('data-v')); syncFrame(st); changed(st); return; }
      if ((b = t.closest('[data-tkm-colour]'))) { setColour(st, b.getAttribute('data-tkm-colour'), b.getAttribute('data-n')); changed(st); return; }
      if (!st.img) return;
      if (t.closest('[data-tkm-yes]')) { setAuto(st, true); showOffer(st, 'done'); return; }
      if (t.closest('[data-tkm-no]')) { showOffer(st, ''); bgRemember(st); st.surface.focus({ preventScroll: true }); return; }
      if (t.closest('[data-tkm-undo]')) { putBack(st); showOffer(st, ''); st.surface.focus({ preventScroll: true }); return; }
      if (t.closest('[data-tkm-adjust]')) { bgDrawer(st, true); return; }
      if (t.closest('[data-tkm-offer-x]')) { showOffer(st, ''); st.surface.focus({ preventScroll: true }); return; }
      if (t.closest('[data-tkm-wand]')) { bgDrawer(st, st.el.querySelector('[data-tkm-bgd]').hidden); return; }
      if (t.closest('[data-tkm-bgd-close]')) { bgDrawer(st, false); st.el.querySelector('[data-tkm-wand]').focus({ preventScroll: true }); return; }
      if (t.closest('[data-tkm-bgrm]')) { st.smartError = ''; setAuto(st, true); return; }
      if (t.closest('[data-tkm-smart-go]')) { smartRun(st); return; }
      if (t.closest('[data-tkm-bgback]')) { putBack(st); return; }
      if ((b = t.closest('[data-tkm-str] button'))) { st.smartError = ''; setAuto(st, true, b.getAttribute('data-v')); return; }
      if ((b = t.closest('[data-tkm-brush] button'))) { setBrush(st, b.getAttribute('data-v')); return; }
      if (t.closest('[data-tkm-fill]')) { fill(st); changed(st); return; }
      if ((b = t.closest('[data-tkm-flip]'))) { st.flip = !st.flip; b.setAttribute('aria-pressed', String(st.flip)); changed(st); return; }
      if (t.closest('[data-tkm-motion]')) {
        st.playing = !st.playing; F.motion(st.playing); if (!st.playing) unhot(st); syncFrame(st); draw(st); play(st);
      }
    });
    el.querySelector('[data-tkm-any]').addEventListener('input', function (e) {
      if (st.ready && /^#[0-9a-f]{6}$/i.test(e.target.value)) { setColour(st, e.target.value, ''); changed(st); }
    });
    el.querySelector('[data-tkm-zoom]').addEventListener('input', function (e) {
      if (!st.img) return;
      st.place.img.s = baseScale(st) * Number(e.target.value) / 100; changed(st);
    });
    el.querySelector('[data-tkm-bsize]').addEventListener('input', function (e) {
      st.brushR = Number(e.target.value) || 26;
      var c = st.surface;
      if (st.img) { st.brushAt = st.brushAt || { x: c.width / 2, y: c.height / 2 }; drawWork(st); }
    });
    el.querySelector('[data-tkm-file]').addEventListener('change', function (e) {
      var f = e.target.files && e.target.files[0];
      e.target.value = '';
      if (!f) return;
      if (!/^image\/(png|jpeg|webp|gif)$/.test(f.type)) { msg('That file is not a picture. Choose a PNG, JPEG or WebP.', 'error'); return; }
      var url = URL.createObjectURL(f);
      loadPicture(url).then(function (img) {
        if (cur !== st) { URL.revokeObjectURL(url); return; }
        if (st.url) URL.revokeObjectURL(st.url);
        st.url = url;
        usePicture(st, img, 'file:' + f.name + ':' + f.size + ':' + f.lastModified); changed(st);
        msg('');
      }).catch(function () {
        URL.revokeObjectURL(url);
        msg('That picture could not be opened. Try another one.', 'error');
      });
    });
    var frames = el.querySelector('[data-tkm-frames]');
    frames.addEventListener('pointerover', function (e) { hot(st, e.target.closest('.tkm-fr')); });
    frames.addEventListener('focusin', function (e) { hot(st, e.target.closest('.tkm-fr')); });
    frames.addEventListener('pointerleave', function () { unhot(st); });
    frames.addEventListener('focusout', function (e) { if (!frames.contains(e.relatedTarget)) unhot(st); });
    el.querySelector('.tkm-tabs').addEventListener('keydown', function (e) {
      if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
      var tabs = Array.prototype.filter.call(el.querySelectorAll('[data-tkm-tab]'), function (b) { return !b.disabled; }), i = tabs.indexOf(document.activeElement);
      if (i < 0 || tabs.length < 2) return;
      e.preventDefault();
      var n = tabs[(i + (e.key === 'ArrowRight' ? 1 : tabs.length - 1)) % tabs.length];
      n.focus(); setTab(st, n.getAttribute('data-tkm-tab'));
    });
    el.addEventListener('keydown', function (e) {
      if (e.key !== 'Tab') return;
      var f = Array.prototype.filter.call(el.querySelectorAll(FOCUSABLE), function (n) { return !n.closest('[hidden]') && n.getClientRects().length && getComputedStyle(n).visibility !== 'hidden'; });
      if (!f.length) { e.preventDefault(); st.panel.focus(); return; }
      var first = f[0], last = f[f.length - 1], a = document.activeElement;
      if (e.shiftKey && (a === first || a === st.panel)) { e.preventDefault(); last.focus(); }
      else if (!e.shiftKey && a === last) { e.preventDefault(); first.focus(); }
    });
  }

  // The first drawing of a material works it out at full size, which takes a
  // moment, so the wait note is painted before it starts.
  function usePicture(st, img, key) {
    st.img = st.orig = img; st.imgK = 1;
    st.work = null; st.bg = null; st.bgKey = ''; st.cut = freshCut(); st.brush = ''; st.brushAt = null; st.smartError = '';
    showOffer(st, '');
    if (!st.el.querySelector('[data-tkm-bgd]').hidden) bgDrawer(st, false);
    st.el.querySelector('[data-tkm-wand]').hidden = true;
    // The page's remembered placement is used once, for the page's own picture.
    var kept = st.framing && st.framing.place && readPlace(st.framing.place, img, 1);
    st.framing = null;
    st.place = kept || F.place(img);
    keepFrameIn(st);
    st.el.querySelector('[data-tkm-filel]').textContent = 'Another picture';
    Array.prototype.forEach.call(st.el.querySelectorAll('[data-tkm-pic]'), function (n) { n.disabled = false; });
    setTimeout(function () {
      if (cur !== st || st.img !== img) return;
      draw(st);
      st.el.querySelector('[data-tkm-wait]').hidden = true;
      st.el.querySelector('[data-tkm-save]').disabled = false;
      play(st);
      prepCutout(st, img, key);
    }, 30);
  }
  function noPicture(st, text) {
    var w = st.el.querySelector('[data-tkm-wait]');
    w.hidden = false;
    w.textContent = text;
    st.el.querySelector('[data-tkm-filel]').textContent = 'Choose a picture';
  }

  /* ---------- Opening and closing ---------- */

  // Calm fades the maker in; Off and a device asking for less motion show it at once.
  function motionLevel() {
    var h = document.documentElement;
    if (h.getAttribute('data-motion') === 'off' || (window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches)) return 'off';
    return motionOK() ? 'full' : 'calm';
  }
  function sameOrigin(url) {
    try { return !!url && new URL(url, location.href).origin === location.origin; } catch (e) { return false; }
  }

  function onEscape(e) {
    if (e.key !== 'Escape' || !cur || e.defaultPrevented) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    var d = cur.el.querySelector('[data-tkm-bgd]');
    if (d && !d.hidden && !cur.el.querySelector('.ask-slip.is-on')) {
      bgDrawer(cur, false);
      cur.el.querySelector('[data-tkm-wand]').focus({ preventScroll: true });
      return;
    }
    close();
  }
  function onFocusIn(e) {
    if (cur && !cur.el.contains(e.target)) cur.panel.focus({ preventScroll: true });
  }

  var opening = false;
  function open(o) {
    o = o || {};
    if (cur || opening) return;
    opening = true;
    var from = o.from || document.activeElement;
    loadStyles().then(function () {
      opening = false;
      if (cur) return;
      var el = build(o), panel = el.querySelector('.tkm-p'), mem = remembered();
      var hc = document.createElement('canvas'), d = Math.min(2, window.devicePixelRatio || 1);
      hc.width = hc.height = Math.round(64 * d);
      hc.className = 'tkm-hot';
      var st = cur = {
        o: o, el: el, panel: panel, from: from, surface: el.querySelector('.tkm-surface'), tmp: document.createElement('canvas'), hotCanvas: hc,
        img: null, orig: null, imgK: 1, work: null, smartOK: smartAvailable(), smartBusy: false, smartError: '', bg: null, bgKey: '', cut: freshCut(), offer: '', brush: '', brushAt: null, brushR: 26,
        place: null, url: '', group: '', hot: null, hotTimer: 0, frame: 'none', colour: '', shape: 'round', flip: false, name: o.name || '',
        tab: 'token', aspect: 1, aspName: 'portrait', alt: null, pageImg: null, saved: null, framing: null, motion: 'still', pageMotion: 'still',
        playing: motionOK(), ready: false, dirty: false, saving: false, closing: false, raf: 0, ticks: 0, nextTick: 0, inert: []
      };
      document.body.appendChild(el);
      // The page underneath keeps its place but leaves the tab order and the reader's tree.
      Array.prototype.forEach.call(document.body.children, function (n) {
        if (n !== el && !n.inert && n.tagName !== 'SCRIPT') { n.inert = true; st.inert.push(n); }
      });
      document.documentElement.classList.add('tkm-lock');
      var lvl = motionLevel();
      if (lvl === 'full' && setOrigin(panel, from)) {
        requestAnimationFrame(function () { requestAnimationFrame(function () { el.classList.add('is-open'); }); });
      } else if (lvl === 'calm') {
        el.classList.add('is-calm');
        requestAnimationFrame(function () { requestAnimationFrame(function () { el.classList.add('is-open'); }); });
      } else {
        el.classList.add('is-open', 'is-still');
      }
      window.addEventListener('keydown', onEscape, true);
      document.addEventListener('focusin', onFocusIn);
      bindControls(st);
      panel.focus({ preventScroll: true });

      var art = sameOrigin(o.art) ? o.art : '';
      Promise.all([loadEngine(), loadPicture(art).catch(function () { return null; }), loadSaved(o)]).then(function (r) {
        if (cur !== st) return;
        st.ready = true;
        // What the page remembers wins over what this browser used last.
        st.saved = readFraming(r[2].framing);
        st.motion = r[2].motion === 'moving' ? 'moving' : 'still';
        st.pageMotion = st.motion;
        var sv = st.saved && known(st.saved.frame) ? st.saved : null;
        if (sv) { mem = { frame: sv.frame, colour: sv.colour, shape: sv.shape }; st.flip = sv.flip; st.framing = sv; }
        st.el.querySelector('[data-tkm-file]').disabled = false;
        F.motion(st.playing);
        buildGroups(st);
        bindSurface(st);
        setShape(st, mem.shape);
        setColour(st, /^#[0-9a-f]{6}$/i.test(mem.colour || '') ? mem.colour : '', nameOf(mem.colour));
        var first = F.designs[0] ? F.designs[0].id : 'none';
        chooseFrame(st, known(mem.frame) ? mem.frame : first);
        if (!st.group) showGroup(st, F.groups[0].id);
        if (r[1]) {
          st.pageImg = r[1];
          var pt = el.querySelector('[data-tkm-tab="picture"]'); pt.disabled = false;
          usePicture(st, r[1], pictureKey(art));
          if (st.flip) el.querySelector('[data-tkm-flip]').setAttribute('aria-pressed', 'true');
        } else noPicture(st, art ? 'The page picture could not be opened. Choose a picture to make the token from.' : 'This page has no picture yet. Choose one to make the token from.');
      }).catch(function () {
        if (cur !== st) return;
        noPicture(st, 'The frames could not be loaded. Close this and try again.');
      });
    });
  }
  // The page's saved token fields, from the caller when it has them and
  // otherwise from the page; a page that cannot be read opens as a fresh one.
  function loadSaved(o) {
    if (o.framing !== undefined || o.motion !== undefined || !o.campaignId || !o.entityId) return Promise.resolve({ framing: o.framing, motion: o.motion });
    var url = '/campaigns/' + encodeURIComponent(o.campaignId) + '/entities/' + encodeURIComponent(o.entityId) + '/fields';
    return C.apiFetch(url).then(function (r) { return r.ok ? r.json() : {}; }).then(function (j) {
      var d = (j && j.fields_data) || {};
      return { framing: d.token_framing, motion: d.token_motion };
    }).catch(function () { return {}; });
  }
  function nameOf(hex) {
    for (var i = 0; i < COLOURS.length; i++) if (COLOURS[i][0] === hex) return COLOURS[i][1];
    return '';
  }

  // Closing with unsaved work asks in place first; force closes as it is.
  function close(force) {
    var st = cur;
    if (!st || st.closing) return;
    if (!force && st.saving) return;
    if (!force && st.dirty) {
      if (C.askSlip) {
        C.askSlip(st.panel, { ask: 'Discard this token?', detail: 'The frame and framing you chose have not been saved.', discard: 'Discard the token', onDiscard: function () { close(true); } });
        return;
      }
      if (!window.confirm('Discard this token? The frame and framing you chose have not been saved.')) return;
    }
    st.closing = true;
    cur = null;
    clearTimeout(st.hotTimer);
    if (st.raf) cancelAnimationFrame(st.raf);
    if (st.pendRaf) cancelAnimationFrame(st.pendRaf);
    if (C.markClean) C.markClean('token-maker');
    window.removeEventListener('keydown', onEscape, true);
    document.removeEventListener('focusin', onFocusIn);
    st.inert.forEach(function (n) { n.inert = false; });
    document.documentElement.classList.remove('tkm-lock');
    if (st.url) URL.revokeObjectURL(st.url);
    var done = function () {
      st.el.remove();
      if (st.from && st.from.isConnected && st.from.focus) st.from.focus({ preventScroll: true });
      if (typeof st.o.onClose === 'function') st.o.onClose();
    };
    if (st.el.classList.contains('is-still') || !st.el.classList.contains('is-open')) { done(); return; }
    st.el.classList.remove('is-open');
    setTimeout(done, 180);
  }

  /* ---------- Saving ---------- */

  function toBlob(canvas) {
    return new Promise(function (resolve, reject) {
      try { canvas.toBlob(function (b) { if (b) resolve(b); else reject(new Error('blank')); }, 'image/png'); } catch (e) { reject(e); }
    });
  }
  function refused(r, fallback) {
    if (r.ok) return r.json().catch(function () { return {}; });
    return r.json().catch(function () { return {}; }).then(function (b) { throw new Error((b && b.message) || fallback); });
  }
  function upload(o, blob, name, usage, fallback) {
    var fd = new FormData();
    fd.append('file', blob, name);
    fd.append('usage_type', usage);
    if (o.campaignId) fd.append('campaign_id', o.campaignId);
    if (o.entityId) fd.append('entity_id', o.entityId);
    return C.apiFetch('/media/upload', { method: 'POST', body: fd }).then(function (r) { return refused(r, fallback); }).then(function (m) {
      if (!m || !m.id) throw new Error(fallback);
      return m;
    });
  }
  function putFields(o, patch) {
    var url = '/campaigns/' + encodeURIComponent(o.campaignId) + '/entities/' + encodeURIComponent(o.entityId) + '/fields';
    return C.apiFetch(url, { method: 'PUT', body: { fields_patch: patch } })
      .then(function (r) { return refused(r, 'It uploaded but could not be put on the page. Try again.'); });
  }

  /* ---------- The moving token: one seamless loop, recorded in the browser ---------- */

  // Only Chromium's recorder keeps a canvas's transparency in a WebM; Firefox
  // and Safari would put a black square behind the token, so they save the
  // still picture only.
  function recorderType() {
    if (typeof MediaRecorder === 'undefined' || !MediaRecorder.isTypeSupported || !HTMLCanvasElement.prototype.captureStream) return '';
    var ua = navigator.userAgent || '';
    if (!/(Chrome|Chromium|Edg)\//.test(ua) || /Firefox|FxiOS/.test(ua)) return '';
    for (var i = 0; i < LOOP_TYPES.length; i++) if (MediaRecorder.isTypeSupported(LOOP_TYPES[i])) return LOOP_TYPES[i];
    return '';
  }
  function loopCapable() { return !!recorderType(); }
  // Moving needs a recorder and a saved page to attach the loop to.
  function loopOK(st) { return loopCapable() && !!st.o.entityId; }

  // Frame i of the loop at t = i / fps. The last LOOP_FADE seconds are drawn
  // past the loop's end and blended over its first LOOP_FADE seconds, so the
  // last frame leads straight into the first without a jump.
  function loopFrame(optsAt, g, a, b, i) {
    var t = i / LOOP_FPS, n = g.canvas.width, o = optsAt(t);
    o.mode = 'token'; o.aspect = 1;
    g.clearRect(0, 0, n, n);
    if (t >= LOOP_FADE) { F.render(g, n, n, o); return; }
    var w = t / LOOP_FADE, o2 = optsAt(t + LOOP_S);
    o2.mode = 'token'; o2.aspect = 1;
    F.render(a.getContext('2d'), n, n, o);
    F.render(b.getContext('2d'), n, n, o2);
    g.globalAlpha = w; g.drawImage(a, 0, 0);
    g.globalCompositeOperation = 'lighter'; g.globalAlpha = 1 - w; g.drawImage(b, 0, 0); // premultiplied, so a true blend
    g.globalCompositeOperation = 'source-over'; g.globalAlpha = 1;
  }

  // Records one try at a size; resolves a Blob, or rejects with why.
  function recordOnce(optsAt, type, px, bps) {
    return new Promise(function (resolve, reject) {
      var c = document.createElement('canvas'), sa = document.createElement('canvas'), sb = document.createElement('canvas');
      c.width = c.height = sa.width = sa.height = sb.width = sb.height = px;
      var g = c.getContext('2d'), stream, rec, parts = [], total = LOOP_S * LOOP_FPS, i = 0, t0 = 0, dead = false;
      try {
        stream = c.captureStream(0);
        rec = new MediaRecorder(stream, { mimeType: type, videoBitsPerSecond: bps });
      } catch (e) { reject(new Error('record')); return; }
      var track = stream.getVideoTracks()[0];
      rec.ondataavailable = function (e) { if (e.data && e.data.size) parts.push(e.data); };
      rec.onerror = function () { dead = true; reject(new Error('record')); };
      rec.onstop = function () {
        if (dead) return;
        var blob = new Blob(parts, { type: 'video/webm' });
        if (blob.size > 0) resolve(blob); else reject(new Error('record'));
      };
      function step() {
        if (dead) return;
        try {
          if (i >= total) { rec.stop(); return; }
          loopFrame(optsAt, g, sa, sb, i);
          if (track && track.requestFrame) track.requestFrame();
        } catch (e) { dead = true; try { rec.stop(); } catch (x) { /* already stopped */ } reject(new Error('record')); return; }
        i++;
        // Frames go in at the real clock; a machine too slow to keep it would
        // stretch the loop, so one that runs well over gives up for a smaller try.
        var due = t0 + i * 1000 / LOOP_FPS, now = performance.now();
        if (now - t0 > (LOOP_S + 0.8) * 1000) { dead = true; try { rec.stop(); } catch (x) { /* already stopped */ } reject(new Error('slow')); return; }
        setTimeout(step, Math.max(0, due - now));
      }
      rec.start();
      t0 = performance.now();
      step();
    });
  }

  // The loop, or null with a plain reason. optsAt(t) gives the render options
  // at t seconds; keep is the preview's own motion, put back afterwards. The
  // frame animates on its own clock here, whatever Calm or Off says.
  function recordLoopWith(optsAt, keep) {
    var type = recorderType(), k = 0;
    F.motion(true);
    function next(why) {
      if (k >= LOOP_TRIES.length) return Promise.resolve({ blob: null, why: why });
      var tr = LOOP_TRIES[k++];
      return recordOnce(optsAt, type, tr.px, tr.bps).then(function (blob) {
        if (blob.size <= LOOP_MAX) return { blob: blob };
        return next('The moving token came out too large (over 2 MB).');
      }, function (e) {
        return next(e && e.message === 'slow' ? 'This computer was too slow to record the moving token.' : 'The browser could not record the moving token.');
      });
    }
    return next('').then(function (r) { F.motion(keep); return r; }, function (e) { F.motion(keep); throw e; });
  }
  function recordLoop(st) { return recordLoopWith(function (t) { return opts(st, t, false); }, st.playing); }

  /* ---------- Save ---------- */

  // The token: its still PNG always, a loop when Moving was chosen and can be
  // made, and the framing, in one patch to the page.
  function saveToken(st, btn) {
    var o = st.o, toField = typeof o.save !== 'function', d = design(st.frame);
    var c = document.createElement('canvas');
    c.width = c.height = TOKEN_PX;
    var made;
    try {
      F.render(c.getContext('2d'), TOKEN_PX, TOKEN_PX, opts(st, 0, true));
      made = toBlob(c);
    } catch (e) { made = Promise.reject(e); }
    var wantLoop = !!d.anim && st.motion === 'moving' && loopOK(st), still = null, loopId = '', why = '';
    return made.catch(function (e) {
      // A picture from another site leaves the canvas unreadable.
      throw new Error(e && e.name === 'SecurityError' ? 'This picture comes from another site, so it cannot be made into a token. Choose another picture.' : 'The token could not be drawn. Try again.');
    }).then(function (blob) {
      return upload(o, blob, 'token.png', 'entity_image', 'The token did not upload. Check your connection and try again.');
    }).then(function (m) {
      still = m;
      if (!wantLoop) return null;
      msg('Recording the moving token…');
      return recordLoop(st).then(function (r) {
        if (!r.blob) { why = r.why; return null; }
        return upload(o, r.blob, 'token.webm', 'token_loop', 'The moving token did not upload.').then(function (lm) { loopId = lm.id; }, function (e) {
          why = e && e.message ? e.message : 'The moving token did not upload.';
        });
      }, function () { why = 'The browser could not record the moving token.'; });
    }).then(function () {
      // A new still never goes out beside a loop that does not match it, so
      // the motion is Still whenever no new loop was made. The old loop id
      // stays while the frame still moves and Still was chosen, or this
      // browser cannot record; it goes when the frame no longer moves, or
      // Moving was asked for and failed.
      var patch = {}, motion = 'still';
      patch[TOKEN_FIELD] = still.id;
      if (!d.anim) { patch.token_loop = null; patch.token_motion = 'still'; }
      else if (wantLoop) {
        if (loopId) { patch.token_loop = loopId; patch.token_motion = motion = 'moving'; }
        else { patch.token_loop = null; patch.token_motion = 'still'; }
      } else patch.token_motion = 'still';
      var framing = framingFor(st, 'token');
      patch.token_framing = framing;
      var info = { loopId: loopId, motion: motion, framing: framing, framedId: '' };
      if (toField) return putFields(o, patch).then(function () { return { m: still, info: info, patch: patch, why: why }; });
      return Promise.resolve(o.save(still.id, Object.assign({}, still, info, { patch: patch }))).then(function () { return { m: still, info: info, patch: patch, why: why }; });
    });
  }

  // The Picture tab: the whole page picture framed, at PICTURE_PX on its long
  // side, as framed_image. The page's own picture and token are left alone.
  function savePicture(st) {
    var o = st.o, toField = typeof o.save !== 'function', a = st.aspect;
    var c = document.createElement('canvas');
    c.width = Math.round(a >= 1 ? PICTURE_PX : PICTURE_PX * a); c.height = Math.round(a >= 1 ? PICTURE_PX / a : PICTURE_PX);
    var made;
    try {
      F.render(c.getContext('2d'), c.width, c.height, opts(st, 0, true));
      made = toBlob(c);
    } catch (e) { made = Promise.reject(e); }
    return made.catch(function (e) {
      throw new Error(e && e.name === 'SecurityError' ? 'This picture comes from another site, so it cannot be framed. Choose another picture on the page.' : 'The picture could not be drawn. Try again.');
    }).then(function (blob) {
      return upload(o, blob, 'framed.png', 'entity_image', 'The picture did not upload. Check your connection and try again.');
    }).then(function (m) {
      var framing = framingFor(st, 'picture'), patch = { framed_image: m.id, token_framing: framing };
      var info = { loopId: '', motion: st.pageMotion, framing: framing, framedId: m.id };
      if (toField) return putFields(o, patch).then(function () { return { m: m, info: info, patch: patch, why: '', picture: true }; });
      return Promise.resolve(o.save(null, Object.assign({}, m, info, { patch: patch }))).then(function () { return { m: m, info: info, patch: patch, why: '', picture: true }; });
    });
  }

  function save() {
    var st = cur;
    if (!st || !st.img || st.saving) return;
    var o = st.o, btn = st.el.querySelector('[data-tkm-save]'), label = btn.textContent, pic = st.tab === 'picture';
    var toField = typeof o.save !== 'function';
    if (toField && (!o.campaignId || !o.entityId)) { msg('This ' + (pic ? 'picture' : 'token') + ' has nowhere to go. Close the maker and open it again from the page.', 'error'); return; }
    st.saving = true;
    btn.disabled = true;
    btn.innerHTML = '<i class="fa-solid fa-circle-notch fa-spin" aria-hidden="true"></i> Saving…';
    msg('');
    (pic ? savePicture(st) : saveToken(st)).then(function (r) {
      if (!pic) { remember(st); st.pageMotion = r.info.motion; }
      st.saved = readFraming(r.info.framing) || st.saved;
      st.dirty = false;
      var d = { entityId: o.entityId || '', mediaId: pic ? '' : r.m.id, url: pic ? '' : r.m.url || '', field: !pic && toField ? TOKEN_FIELD : '',
        loopId: r.info.loopId || '', motion: r.info.motion, framedId: r.info.framedId || '', patch: toField ? r.patch : {} };
      var ev = new CustomEvent('chronicle:token-saved', { bubbles: true, detail: d });
      (st.from && st.from.isConnected ? st.from : document).dispatchEvent(ev);
      st.saving = false;
      close(true);
      if (C.notify) {
        if (r.why) C.notify('Token saved as a still picture. ' + r.why, 'info');
        else C.notify(pic ? 'Framed picture saved.' : 'Token saved.', 'success');
      }
    }).catch(function (e) {
      st.saving = false;
      if (cur !== st) return;
      btn.disabled = false;
      btn.textContent = label;
      msg(e instanceof TypeError || !(e && e.message) ? 'It was not saved. Check your connection and try again.' : e.message, 'error');
    });
  }

  // kit is the save path and the parts the Hero stage shares, so a token made
  // there is uploaded, recorded and written exactly as one made here.
  C.tokenMaker = {
    open: open,
    ready: function () { return Promise.resolve(C.tokenMaker); },
    kit: {
      TOKEN_PX: TOKEN_PX, PICTURE_PX: PICTURE_PX, ASPECTS: ASPECTS, COLOURS: COLOURS,
      assets: assets, loadEngine: function () { return loadEngine().then(function () { return F; }); }, loadCutout: loadCutout, loadPicture: loadPicture,
      toBlob: toBlob, upload: upload, putFields: putFields, loopCapable: loopCapable, recordLoop: recordLoopWith,
      readFraming: readFraming, readPlace: readPlace, packPlace: packPlace, loadSaved: loadSaved,
      bgAnswer: bgAnswer, bgSet: bgSet, smartAvailable: smartAvailable, smartWorker: function (tick) { smartTick = tick || null; return smartWorker(); }, maskToWork: maskToWork, pictureKey: pictureKey, sameOrigin: sameOrigin, motionLevel: motionLevel, setOrigin: setOrigin, CUT_PX: CUT_PX, remember: function (st) { remember(st); }, remembered: remembered
    }
  };
})();
