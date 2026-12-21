/**
 * hero_stage.js -- the Hero stage (Chronicle.heroStage): one scene where a
 * character's token, portrait and look are changed together, opened over the
 * page from its picture or token and folded back into it on Done or close.
 * It never leaves the page.
 *
 * boot.js holds a stub that loads the token maker first and then this file:
 * the stage draws with the token maker's frames (token_frames.js) and saves
 * through its kit, so a token made here is uploaded, recorded as a loop and
 * written to the page exactly as one made in the maker.
 *
 * The scene is a rehearsal stage: a dark floor, the character's token, a foe,
 * and the character's card in the corner. The tray under the scene has three
 * tabs: Token (six looks made from the picture's colours with a die for six
 * more, then every frame, colours, Moving or Still, real size and the
 * Fine-tune drawer), Picture (the page picture with the card's cut) and
 * Effects. On the Token tab the token is big, and a drag or the wheel on it
 * moves and sizes its picture.
 *
 * Who may open it is the caller's check: the page shows the control only to
 * whoever may change the page's picture, and the fields API checks again.
 *
 *   Chronicle.heroStage.open({
 *     campaignId, entityId, name,
 *     art,      // same-origin URL of the page picture
 *     subtitle, // a short line under the name on the card ('Conduit · Level 1')
 *     press,    // the tab it opens on: 'portrait' for Picture, else Token
 *     from,     // the element it grows out of and hands focus back to
 *     save,     // optional function(mediaId, info) for a caller that keeps
 *               // the token itself (the creature editor); info is the upload
 *               // reply plus {loopId, motion, framing, patch}. The stage then
 *               // shows the token alone and writes nothing to the page.
 *     framing, motion, // with save: what to reopen with
 *     onClose   // optional, after it closes, saved or not
 *   });
 */
(function () {
  'use strict';

  var C = (window.Chronicle = window.Chronicle || {});
  var TM = C.tokenMaker, K = TM && TM.kit;
  if (!K) return;

  // Frames that read as a whole look. The plain carved and cast bands are left
  // to the full list so a made-for-you look never starts plain. Each carries
  // the hue its own art sits at, so looks follow the picture's colours.
  var MOODS = [
    ['fire', 22], ['lava', 12], ['divine', 46], ['acid', 88], ['poison', 112], ['whirlpool', 188],
    ['blizzard', 200], ['storm', 222], ['astral', 248], ['arcane', 276], ['prismatic', -1], ['stainedglass', -1],
    ['scales', -2], ['chain', -2], ['rope', -2], ['leather', -2], ['shadow', -3], ['ghost', -3], ['inkring', -2], ['snowflake', 205]
  ];
  var PORTRAIT = 3 / 4;
  var TILE = 88;
  var FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]), [tabindex]:not([tabindex="-1"])';

  var F = null;    // ChronicleTokenFrames
  var cur = null;  // the open stage

  function esc(s) { return C.escapeHtml ? C.escapeHtml(String(s == null ? '' : s)) : String(s == null ? '' : s).replace(/[&<>"']/g, function (c) { return '&#' + c.charCodeAt(0) + ';'; }); }
  function known(id) { return !!F && F.designs.some(function (d) { return d.id === id; }); }
  function design(id) {
    for (var i = 0; i < F.designs.length; i++) if (F.designs[i].id === id) return F.designs[i];
    return F.designs[F.designs.length - 1];
  }
  function clock() { return window.MotionRest ? window.MotionRest.now() : performance.now() / 1000; }
  function dpr() { return Math.min(2, window.devicePixelRatio || 1); }
  function iw(img) { return img.naturalWidth || img.width; }
  function ih(img) { return img.naturalHeight || img.height; }
  function copyPlace(p) { return { img: { x: p.img.x, y: p.img.y, s: p.img.s }, fr: { x: p.fr.x, y: p.fr.y, w: p.fr.w, h: p.fr.h } }; }
  function hex2(n) { n = Math.max(0, Math.min(255, Math.round(n))); return (n < 16 ? '0' : '') + n.toString(16); }
  function toHex(rgb) { return '#' + hex2(rgb[0]) + hex2(rgb[1]) + hex2(rgb[2]); }

  /* ---------- Colours from the picture ---------- */

  function hsl(r, g, b) {
    r /= 255; g /= 255; b /= 255;
    var mx = Math.max(r, g, b), mn = Math.min(r, g, b), l = (mx + mn) / 2, h = 0, s = 0, d = mx - mn;
    if (d) {
      s = l > 0.5 ? d / (2 - mx - mn) : d / (mx + mn);
      h = mx === r ? (g - b) / d + (g < b ? 6 : 0) : mx === g ? (b - r) / d + 2 : (r - g) / d + 4;
      h *= 60;
    }
    return [h, s, l];
  }
  // A few strong colours from the picture, most of the picture first: hue
  // buckets of a small copy, weighted by how much colour each pixel carries,
  // so a grey backdrop does not crowd out the figure's cloak.
  function paletteOf(img) {
    var n = 48, c = document.createElement('canvas'), px;
    c.width = c.height = n;
    try { var g = c.getContext('2d', { willReadFrequently: true }); g.drawImage(img, 0, 0, n, n); px = g.getImageData(0, 0, n, n).data; } catch (e) { return []; }
    var buckets = [];
    for (var b = 0; b < 12; b++) buckets.push({ w: 0, r: 0, g: 0, b: 0 });
    for (var i = 0; i < px.length; i += 4) {
      if (px[i + 3] < 128) continue;
      var x = hsl(px[i], px[i + 1], px[i + 2]), w = x[1] * (1 - Math.abs(x[2] - 0.5) * 2);
      if (w < 0.12) continue;
      var k = buckets[Math.floor(x[0] / 30) % 12];
      k.w += w; k.r += px[i] * w; k.g += px[i + 1] * w; k.b += px[i + 2] * w;
    }
    return buckets.filter(function (k) { return k.w > 0.6; }).sort(function (a, z) { return z.w - a.w; }).slice(0, 4).map(function (k) {
      var rgb = [k.r / k.w, k.g / k.w, k.b / k.w], x = hsl(rgb[0], rgb[1], rgb[2]);
      return { hex: toHex(rgb), hue: x[0] };
    });
  }

  /* ---------- Whole looks ---------- */

  function hueGap(a, b) { var d = Math.abs(a - b) % 360; return d > 180 ? 360 - d : d; }
  function moodName(id) { return design(id).name; }
  // Six looks: the mood frames nearest the picture's colours, one made frame
  // in the picture's main colour, and one magic frame, never two the same.
  // rnd, when given, shuffles for the die.
  function makeLooks(pal, rnd) {
    var have = MOODS.filter(function (m) { return known(m[0]); }), out = [], used = {};
    function add(id, colour) {
      if (used[id] || out.length >= 6) return;
      used[id] = true;
      out.push({ frame: id, colour: colour || '', name: moodName(id) });
    }
    if (rnd) {
      var pool = have.slice();
      for (var i = pool.length - 1; i > 0; i--) { var j = Math.floor(rnd() * (i + 1)), t = pool[i]; pool[i] = pool[j]; pool[j] = t; }
      pool.forEach(function (m, n) {
        var c = m[1] === -2 && pal.length ? pal[n % pal.length].hex : '';
        add(m[0], c);
      });
      return out;
    }
    // Every picture colour gets one look before any gets a second, and the
    // made and magic frames keep their places.
    var hues = have.filter(function (m) { return m[1] >= 0; });
    var near = pal.slice(0, 4).map(function (p) {
      return hues.slice().sort(function (a, z) { return hueGap(a[1], p.hue) - hueGap(z[1], p.hue); });
    });
    near.forEach(function (list) { for (var k = 0; k < list.length; k++) if (!used[list[k][0]]) { add(list[k][0], ''); return; } });
    var made = have.filter(function (m) { return m[1] === -2; });
    if (made.length) add(made[0][0], pal.length ? pal[0].hex : '');
    add(known('prismatic') ? 'prismatic' : 'astral', '');
    near.forEach(function (list) { for (var k = 0; k < list.length; k++) if (!used[list[k][0]]) { add(list[k][0], ''); return; } });
    add('astral', '');
    ['fire', 'storm', 'divine', 'arcane', 'blizzard', 'chain'].forEach(function (id) { if (known(id)) add(id, ''); });
    return out;
  }

  /* ---------- Rendering ---------- */

  // The token is cut from a picture of its own when the player chose one;
  // the page picture stays the profile picture either way.
  function timg(st) { return st.timg || st.img; }
  function picOf(st, which) { return which === 'token' ? timg(st) : st.img; }

  // Render options for the token: the cleared copy when the page's own
  // answer was to remove the backdrop, with the placement in its units.
  function tokenOpts(st, t, still) {
    var tk = st.token, img = st.cut || timg(st), pl = copyPlace(tk.place);
    if (st.cut) pl.img.s = tk.place.img.s / st.cutK;
    return { img: img, place: pl, frame: tk.frame, colour: tk.colour, shape: tk.shape, flip: tk.flip, name: st.o.name || '', t: t, still: still, clear: !!st.cut, mode: 'token', aspect: 1 };
  }
  function pictureOpts(st) {
    var p = st.picture;
    return { img: st.img, place: p.place, frame: p.frame, colour: p.colour, t: 0, still: true, mode: 'picture', aspect: PORTRAIT };
  }
  function sized(c, w, h) {
    var d = dpr(), W = Math.max(1, Math.round(w * d)), H = Math.max(1, Math.round(h * d));
    if (c.width !== W || c.height !== H) { c.width = W; c.height = H; }
    return c;
  }
  function drawToken(st, c, t, still) {
    F.render(c.getContext('2d'), c.width, c.height, tokenOpts(st, t, still));
  }
  // The scene shows what will be saved: a moving frame plays only when the
  // token will be saved moving.
  function moving(st) { return st.playing && !!design(st.token.frame).anim && st.motion === 'moving'; }
  // A moving frame is saved moving where this browser can record it, unless
  // the person chose Still.
  function motionFor(st, id) { return design(id).anim && K.loopCapable() && !st.wantStill ? 'moving' : 'still'; }

  /* ---------- Build ---------- */

  function build(o) {
    var el = document.createElement('div');
    el.className = 'hs';
    el.setAttribute('role', 'dialog');
    el.setAttribute('aria-modal', 'true');
    el.setAttribute('aria-labelledby', 'hs-title');
    var name = esc(o.name || 'This page');
    el.innerHTML =
      '<div class="hs-bg"></div>' +
      '<div class="hs-p" tabindex="-1">' +
        '<header class="hs-top">' +
          '<h2 class="hs-title" id="hs-title">' + name + '</h2>' +
          '<p class="hs-msg" data-hs-msg role="status" aria-live="polite"></p>' +
          '<button type="button" class="hs-word" data-hs-reset disabled>Start over</button>' +
          '<button type="button" class="hs-ic" data-hs-undo disabled aria-label="Undo" title="Undo"><i class="fa-solid fa-rotate-left" aria-hidden="true"></i></button>' +
          '<button type="button" class="hs-ic" data-hs-close aria-label="Close" title="Close"><i class="fa-solid fa-xmark" aria-hidden="true"></i></button>' +
          '<button type="button" class="btn-primary hs-done" data-hs-done disabled>Done</button>' +
        '</header>' +
        '<div class="hs-scene" data-hs-scene>' +
          '<span class="hs-tag">How it looks in play</span>' +
          '<div class="hs-floor" aria-hidden="true"></div>' +
          '<div class="hs-foe" aria-hidden="true"><canvas></canvas></div>' +
          '<button type="button" class="hs-token" data-hs-press="token" aria-label="Token"><canvas></canvas><span class="hs-pen" aria-hidden="true"><i class="fa-solid fa-pen"></i></span></button>' +
          // Says how the big token is handled until the person has done it once.
          '<span class="hs-hint" data-hs-hint aria-hidden="true" hidden><span><i class="fa-solid fa-hand"></i>Drag to move</span>' +
            '<span><i class="fa-solid fa-magnifying-glass-plus"></i>' + (window.matchMedia && window.matchMedia('(pointer: coarse)').matches ? 'Pinch to size' : 'Scroll to size') + '</span></span>' +
          '<span class="hs-ring" data-hs-ring aria-hidden="true" hidden></span>' +
          '<div class="hs-card">' +
            '<button type="button" class="hs-portrait" data-hs-press="portrait" aria-label="Picture"><canvas></canvas><span class="hs-pen" aria-hidden="true"><i class="fa-solid fa-pen"></i></span></button>' +
            '<div class="hs-who"><b>' + name + '</b>' + (o.subtitle ? '<span>' + esc(o.subtitle) + '</span>' : '') + '</div>' +
          '</div>' +
          '<div class="hs-pic" data-hs-pic hidden>' +
            '<div class="hs-pic-frame" data-hs-mframe><img alt="" draggable="false">' +
              '<button type="button" class="hs-cut is-portrait" data-hs-cut="picture" aria-label="The card\u2019s picture. Drag to move, drag the corner to resize, or use the arrow keys; plus and minus resize."><span class="hs-cut-h" aria-hidden="true"></span></button>' +
            '</div>' +
          '</div>' +
          '<input type="file" accept="image/png,image/jpeg,image/webp,image/gif" data-hs-tfile hidden>' +
          '<input type="file" accept="image/png,image/jpeg,image/webp,image/gif" data-hs-pfile hidden>' +
          '<div class="hs-tune" id="hs-tune" data-hs-tune role="group" aria-label="Fine-tune" aria-hidden="true" inert></div>' +
          '<div class="hs-reveal" data-hs-reveal hidden></div>' +
          '<p class="hs-wait" data-hs-wait>Loading the frames…</p>' +
        '</div>' +
        '<div class="hs-tray" data-hs-tray>' +
          '<div class="hs-tray-top">' +
            '<div class="hs-tabs" role="tablist" aria-label="Choices">' +
              '<button type="button" class="hs-tab" role="tab" data-hs-tab="token" aria-selected="true">Token</button>' +
              // A caller that takes the token itself gets the token alone: the
              // picture and the effects belong to the page.
              (typeof o.save === 'function' ? '' :
              '<button type="button" class="hs-tab" role="tab" data-hs-tab="portrait" aria-selected="false" tabindex="-1">Picture</button>' +
              '<button type="button" class="hs-tab" role="tab" data-hs-tab="effects" aria-selected="false" tabindex="-1">Effects</button>') +
            '</div>' +
            '<span class="hs-tray-tools" data-hs-tools></span>' +
          '</div>' +
          '<div class="hs-states" data-hs-statelist hidden></div>' +
          '<div class="hs-tiles" data-hs-tiles></div>' +
          '<div class="hs-fx" data-hs-fx hidden></div>' +
          '<div class="hs-dots" data-hs-dots hidden></div>' +
        '</div>' +
      '</div>';
    return el;
  }

  /* ---------- Opening ---------- */

  var stylesLoad = null;
  function loadStyles() {
    stylesLoad = stylesLoad || new Promise(function (resolve) {
      var url = K.assets()['stage-css'];
      if (!url) { resolve(); return; }
      var l = document.createElement('link');
      l.rel = 'stylesheet'; l.href = url; l.setAttribute('data-hero-stage-css', '');
      l.onload = l.onerror = function () { resolve(); };
      setTimeout(resolve, 8000);
      document.head.appendChild(l);
    });
    return stylesLoad;
  }

  // The page's token fields; a page that cannot be read opens as a fresh one.
  function loadFields(o) {
    // A caller that saves the token itself (the creature editor) holds the
    // framing it was last given, which may not be on the page yet.
    if (typeof o.save === 'function') return Promise.resolve({ data: { token_framing: o.framing || null, token_motion: o.motion || '' }, src: '' });
    if (!o.campaignId || !o.entityId) return Promise.resolve({ data: {}, src: '' });
    // null means the page could not be read, which is not the same as a page
    // with no token: the stage then saves only what the person changes.
    var url = '/campaigns/' + encodeURIComponent(o.campaignId) + '/entities/' + encodeURIComponent(o.entityId) + '/fields';
    var read = C.apiFetch(url).then(function (r) { return r.ok ? r.json() : null; }).then(function (j) { return j ? { data: j.fields_data || {}, src: j.token_source_url || '', lookUrls: j.token_look_urls || {} } : null; }).catch(function () { return null; });
    return Promise.race([read, new Promise(function (resolve) { setTimeout(function () { resolve(null); }, 10000); })]);
  }

  function q(st, sel) { return st.el.querySelector(sel); }
  function msg(st, text, kind) {
    var m = q(st, '[data-hs-msg]');
    m.textContent = text || '';
    m.className = 'hs-msg' + (kind ? ' is-' + kind : '');
  }

  function onKey(e) {
    var st = cur;
    if (!st || e.defaultPrevented) return;
    if (e.key === 'Escape') {
      e.preventDefault(); e.stopImmediatePropagation();
      // A second Escape puts the discard question away and keeps the work.
      if (st.el.querySelector('.ask-slip.is-on')) { if (C.askSlip && C.askSlip.close) C.askSlip.close(st.panel); return; }
      // The drawer lies over everything else, so it goes first.
      if (st.tune) { setTune(st, false); return; }
      if (st.wall) { setWall(st, false); return; }
      if (st.tray === 'portrait' && !st.revealed) { showTab(st, 'token'); return; }
      if (st.lk && !st.saving && !st.dirtyToken) { leaveLook(st); return; }
      close();
      return;
    }
    // One-key shortcuts never fire while typing.
    var t = e.target, typing = t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName));
    if (typing || e.altKey) return;
    if ((e.ctrlKey || e.metaKey) && !e.shiftKey && (e.key === 'z' || e.key === 'Z') && !st.revealed) { e.preventDefault(); undo(st); return; }
    if (e.ctrlKey || e.metaKey) return;
    if ((e.key === 'e' || e.key === 'E') && !st.revealed) { st.el.classList.add('is-hints'); clearTimeout(st.hintTimer); st.hintTimer = setTimeout(function () { st.el.classList.remove('is-hints'); }, 1600); }
    if ((e.key === 'z' || e.key === 'Z') && !st.revealed) undo(st);
  }
  function onFocusIn(e) {
    if (cur && !cur.el.contains(e.target)) cur.panel.focus({ preventScroll: true });
  }

  var opening = false;
  function open(o) {
    o = o || {};
    // A second click while open is ignored; its busy mark is not left behind.
    if (cur || opening) { if (cur && o.from && o.from.removeAttribute) o.from.removeAttribute('aria-busy'); return; }
    opening = true;
    var from = o.from || document.activeElement;
    Promise.all([loadStyles(), K.loadEngine().catch(function () { return null; })]).then(function (r) {
      opening = false;
      if (cur) return;
      F = r[1];
      var el = build(o), panel = el.querySelector('.hs-p');
      var st = cur = {
        o: o, el: el, panel: panel, from: from, inert: [], ready: false, saving: false, closing: false, revealed: false,
        img: null, cut: null, cutK: 1, token: null, picture: null, motion: 'still', looks: [], look: -1, pal: [], pressed: '', tray: 'token',
        wall: false, real: false, history: [], saved: null, fields: {}, dirtyToken: false, dirtyPicture: false, firstVisit: false,
        playing: K.motionLevel() === 'full', raf: 0, hot: null, hintTimer: 0, tiles: [], brush: '', brushPx: BRUSH_PX, tokenRaf: 0
      };
      if (from && from.removeAttribute) from.removeAttribute('aria-busy');
      document.body.appendChild(el);
      Array.prototype.forEach.call(document.body.children, function (n) {
        // Toasts stay reachable while the stage is open.
        if (n !== el && !n.inert && n.tagName !== 'SCRIPT' && !n.hasAttribute('aria-live') && n.getAttribute('role') !== 'status') { n.inert = true; st.inert.push(n); }
      });
      document.documentElement.classList.add('hs-lock');
      var lvl = K.motionLevel();
      if (lvl === 'full' && K.setOrigin(panel, from)) {
        requestAnimationFrame(function () { requestAnimationFrame(function () { el.classList.add('is-open'); }); });
      } else if (lvl === 'calm') {
        el.classList.add('is-calm');
        requestAnimationFrame(function () { requestAnimationFrame(function () { el.classList.add('is-open'); }); });
      } else el.classList.add('is-open', 'is-still');
      window.addEventListener('keydown', onKey, true);
      document.addEventListener('focusin', onFocusIn);
      bind(st);
      panel.focus({ preventScroll: true });
      if (!F) { wait(st, 'The frames could not be loaded. Close this and try again.'); return; }
      var art = K.sameOrigin(o.art) ? o.art : '';
      Promise.all([K.loadPicture(art).catch(function () { return null; }), loadFields(o)]).then(function (res) {
        if (cur !== st) return;
        if (!res[0]) {
          wait(st, art ? 'The page picture could not be opened. Close this and try again.' : o.art ? 'This picture comes from another site, so it cannot be used here. Choose another picture on the page.' : 'This page has no picture yet. Add one on the page, then open this again.');
          return;
        }
        var fr = res[1], own = fr && fr.data && fr.data.token_source && K.sameOrigin(fr.src) ? fr.src : '';
        var go = function (tp) {
          if (cur !== st) return;
          if (tp) { st.timg = tp; st.tsrc = { id: fr.data.token_source, key: K.pictureKey(own) }; }
          st.lookUrls = (fr && fr.lookUrls) || {};
          ready(st, res[0], fr ? fr.data : null, K.pictureKey(art));
          if (own && !tp) msg(st, 'The token\u2019s own picture could not be opened, so it is shown cut from the page picture.', 'error');
        };
        if (!own) { go(null); return; }
        K.loadPicture(own).then(go, function () { go(null); });
      });
    });
  }

  function wait(st, text) {
    var w = q(st, '[data-hs-wait]');
    w.textContent = text; w.hidden = false;
    q(st, '[data-hs-tray]').hidden = true;
    q(st, '[data-hs-reset]').hidden = true;
    q(st, '[data-hs-undo]').hidden = true;
    var d = q(st, '[data-hs-done]');
    d.disabled = false; d.textContent = 'Close'; st.failed = true;
  }

  // Everything that needs the picture, the frames and the page's fields.
  function ready(st, img, fields, key) {
    st.img = img; st.unread = fields === null; st.fields = fields || {};
    st.saved = K.readFraming(st.fields.token_framing);
    st.motion = st.fields.token_motion === 'moving' ? 'moving' : 'still';
    st.firstVisit = !st.unread && !st.fields.token_image;
    var sv = st.saved, mem = K.remembered();
    var frame = sv && known(sv.frame) ? sv.frame : known(mem.frame) ? mem.frame : 'fire';
    st.token = {
      frame: known(frame) ? frame : F.designs[0].id,
      colour: sv ? sv.colour : /^#[0-9a-f]{6}$/i.test(mem.colour || '') ? mem.colour : '',
      shape: sv ? sv.shape : mem.shape === 'square' ? 'square' : 'round',
      flip: sv ? sv.flip : false,
      place: (sv && K.readPlace(sv.place, timg(st), 1)) || F.place(timg(st), 'token', 1)
    };
    var sp = sv && sv.picture;
    st.picture = {
      frame: sp && known(sp.frame) && F.fits(sp.frame, 'picture') ? sp.frame : 'none',
      colour: sp ? sp.colour : '',
      place: (sp && sp.aspect === 'portrait' && K.readPlace(sp.place, img, PORTRAIT)) || F.place(img, 'picture', PORTRAIT)
    };
    st.needToken = st.firstVisit;
    st.wantStill = !st.firstVisit && st.motion === 'still';
    st.motion = st.firstVisit ? motionFor(st, st.token.frame) : st.motion;
    st.start = { token: copyLook(st.token), picture: copyLook(st.picture), motion: st.motion, wantStill: st.wantStill, timg: st.timg || null, tsrc: st.tsrc || null };
    st.pal = paletteOf(timg(st));
    st.looks = makeLooks(st.pal);
    st.look = lookIndex(st);
    F.motion(st.playing);
    q(st, '[data-hs-wait]').hidden = true;
    q(st, '[data-hs-mframe] img').src = img.src;
    st.ready = true;
    q(st, '[data-hs-done]').disabled = false;
    st.pageKey = key;
    clearBackdrop(st, st.tsrc ? st.tsrc.key : key);
    markEffects(st);
    drawStatic(st);
    press(st, st.o.press === 'portrait' ? 'portrait' : 'token');
    if (st.firstVisit) firstCut(st);
    if (st.unread) msg(st, 'The saved look could not be read, so only what you change here is saved.', 'error');
    play(st);
  }

  // The token maker remembers, per picture, that the person cleared its
  // painted backdrop; the stage repeats that answer so a token saved here
  // never brings the backdrop back.
  function clearBackdrop(st, key) {
    var was = key && K.bgAnswer && K.bgAnswer(key);
    st.bgKey = key;
    var forImg = timg(st);
    K.loadCutout().then(function (T) {
      if (cur !== st || timg(st) !== forImg) return;
      var W = workOf(st, T);
      syncTune(st);
      if (!W || W.bg.kind === 'clear' || (was && was.a === 'keep')) return;
      var c = composeCut(st, { auto: true, mode: 'edge', strength: was && T.strengths.indexOf(was.s) >= 0 ? was.s : 'medium', smart: null, paint: null });
      st.cleared = c; st.cutK = W.k;
      // A picture with a painted backdrop and no answer yet keeps it until
      // the person clears it in Fine-tune; an earlier "remove" is repeated.
      st.bgOffer = !was;
      if (was) { st.cut = c; drawToken(st, q(st, '.hs-token canvas'), clock(), !moving(st)); redrawTiles(st); }
      syncTune(st);
    }).catch(function () { /* the token is drawn from the picture as it is */ });
  }

  // The Effects tab is greyed when the page's own fields already show there
  // is nothing to choose: not a hero (who always has a style) and no
  // abilities at all. Whether an ability causes a looked condition is the
  // effects module's call, so a page with abilities keeps the tab as it is.
  function listLen(v) {
    if (Array.isArray(v)) return v.length;
    if (typeof v !== 'string' || !v.trim()) return 0;
    try { var j = JSON.parse(v); return Array.isArray(j) ? j.length : 0; } catch (e) { return 0; }
  }
  function markEffects(st) {
    var b = q(st, '[data-hs-tab="effects"]');
    if (!b) return;
    st.fxNone = !st.unread && !st.o.hero && !listLen(st.fields.abilities_json) && !listLen(st.fields.villain_actions_json);
    if (st.fxNone) { b.setAttribute('aria-disabled', 'true'); b.title = 'Nothing to choose here: this page has no abilities.'; }
  }

  /* ---------- The scene ---------- */

  function lookIndex(st) {
    for (var i = 0; i < st.looks.length; i++) if (st.looks[i].frame === st.token.frame && st.looks[i].colour === st.token.colour) return i;
    return -1;
  }
  // The look's colour reaches the card's trim and the light on the floor.
  function trim(st) {
    var c = st.token.colour || (st.pal[0] && st.pal[0].hex) || '';
    if (c) st.el.style.setProperty('--hs-trim', c); else st.el.style.removeProperty('--hs-trim');
  }
  function tokenSize(st) {
    if (st.real) return 56;
    var sc = q(st, '[data-hs-scene]').getBoundingClientRect();
    // The Fine-tune drawer hangs over the scene's side, so it never changes this.
    var n = st.pressed === 'token' ? Math.max(140, Math.min(360, sc.height - 120, sc.width * 0.42)) : Math.max(96, Math.min(150, sc.height * 0.34));
    // While the Fine-tune drawer is open the token keeps clear of it, so the
    // brush reaches every edge: beside it, or above it where it is a sheet.
    if (st.tune && st.pressed === 'token') n = Math.min(n, window.matchMedia('(max-width: 640px)').matches ? sc.height * 0.54 - 16 : Math.max(140, sc.width - 592));
    // Never taller than the scene, as on a phone held sideways.
    return Math.max(48, Math.min(n, sc.height - 16));
  }
  function sizeToken(st) {
    var b = q(st, '.hs-token'), n = tokenSize(st);
    b.style.setProperty('--hs-tk', n + 'px');
    q(st, '[data-hs-scene]').style.setProperty('--hs-tk', n + 'px');
    sized(b.querySelector('canvas'), n, n);
  }
  // The big token on the Token tab takes a drag and the wheel.
  function handles(st) { return st.ready && !st.revealed && !st.saving && st.pressed === 'token' && !st.real; }
  var HINT_KEY = 'chronicle.heroStage.handled';
  function hintSeen() { try { return localStorage.getItem(HINT_KEY) === '1'; } catch (e) { return true; } }
  function syncHint(st) {
    var h = q(st, '[data-hs-hint]');
    // It stays out of the way of an open drawer or the wall, which crowd the scene.
    h.hidden = !handles(st) || !!st.handled || !!st.tune || st.wall || hintSeen();
  }
  function handled(st) {
    if (st.handled) return;
    st.handled = true;
    try { localStorage.setItem(HINT_KEY, '1'); } catch (e) { /* private window */ }
    syncHint(st);
  }
  function drawPortrait(st) {
    var c = sized(q(st, '.hs-portrait canvas'), 84, 112);
    F.render(c.getContext('2d'), c.width, c.height, pictureOpts(st));
  }
  // The foe never changes, so it is drawn again only when its canvas is
  // resized (a move to a denser screen).
  function drawFoe(st) {
    var c = q(st, '.hs-foe canvas'), w = c.width;
    sized(c, 110, 110);
    if (st.foeDrawn && c.width === w) return;
    var art = F.sample && F.sample();
    if (!art) return;
    st.foeArt = st.foeArt || { img: art, place: F.place(art, 'token', 1) };
    F.render(c.getContext('2d'), c.width, c.height, { img: art, place: st.foeArt.place, frame: known('chain') ? 'chain' : 'none', colour: '#8a2f2f', t: 0, still: true, mode: 'token', aspect: 1 });
    st.foeDrawn = true;
  }
  // what: 'token' redraws only the token, 'picture' only the card; nothing
  // redraws the whole scene.
  function drawStatic(st, what) {
    if (!st.ready) return;
    if (what !== 'picture') {
      trim(st);
      sizeToken(st);
      drawToken(st, q(st, '.hs-token canvas'), clock(), !moving(st));
      syncHint(st);
    }
    if (what !== 'token') { drawPortrait(st); syncPic(st); }
    if (!what) drawFoe(st);
  }
  // A drag or a wheel turn draws the token at most once a frame.
  function drawSoon(st) {
    if (st.tokenRaf) return;
    st.tokenRaf = requestAnimationFrame(function () {
      st.tokenRaf = 0;
      if (cur === st) drawToken(st, q(st, '.hs-token canvas'), clock(), !moving(st));
    });
  }

  // Moving frames play on the token and on the tile the pointer rests on, at
  // most 24 times a second; Calm, Off and reduced motion hold them still.
  function tick() {
    var st = cur;
    if (!st || st.closing) return;
    st.raf = 0;
    var now = performance.now();
    if (!st.nextDraw || now >= st.nextDraw) {
      st.nextDraw = now + 1000 / 24;
      var t = clock();
      if (moving(st)) drawToken(st, q(st, '.hs-token canvas'), t, false);
      if (st.hot && st.playing) drawTile(st, st.hot, t, false);
    }
    // Still tiles are drawn on every frame, so a strip fills quickly.
    if (st.queue && st.queue.length) drainTiles(st);
    if (moving(st) || (st.hot && st.playing) || (st.queue && st.queue.length)) st.raf = requestAnimationFrame(tick);
  }
  function play(st) { if (st && !st.raf && !st.closing) st.raf = requestAnimationFrame(tick); }

  // The first visit: the token is cut from the picture and set down on its
  // square. Calm fades it in; Off shows it in place.
  function firstCut(st) {
    var lvl = K.motionLevel(), tk = q(st, '.hs-token');
    if (lvl === 'off') return;
    tk.classList.add(lvl === 'full' ? 'is-cutting' : 'is-fading');
    var clean = function () { tk.classList.remove('is-cutting', 'is-fading', 'is-set'); };
    // The cut starts once the stage has finished opening; the clean-up waits
    // for the last transition, with a timer behind it for a slow device.
    setTimeout(function () {
      requestAnimationFrame(function () {
        tk.classList.add('is-set');
        tk.addEventListener('transitionend', function te(e) {
          if (e.target !== tk || (e.propertyName !== 'transform' && e.propertyName !== 'opacity')) return;
          tk.removeEventListener('transitionend', te); clean();
        });
        setTimeout(clean, 1400);
      });
    }, lvl === 'full' ? 220 : 0);
  }

  /* ---------- Pressing a thing ---------- */

  function press(st, what) {
    if (!st.ready || st.revealed) return;
    if (what !== 'token' && st.tune) setTune(st, false, true);
    st.pressed = what;
    st.wall = false;
    if (what !== 'token') st.real = false;
    var el = st.el;
    el.classList.toggle('is-token', what === 'token');
    el.classList.toggle('is-portrait', what === 'portrait');
    el.classList.toggle('is-real', st.real);
    Array.prototype.forEach.call(el.querySelectorAll('[data-hs-press]'), function (b) {
      b.setAttribute('aria-pressed', String(b.getAttribute('data-hs-press') === what));
    });
    var tk = q(st, '.hs-token');
    tk.setAttribute('aria-label', what === 'token' ? 'Token. Drag or use the arrow keys to move its picture; scroll, or plus and minus, to size it.' : 'Token');
    q(st, '[data-hs-pic]').hidden = what !== 'portrait';
    if (what) showTray(st, what);
    drawStatic(st);
    play(st);
  }

  /* ---------- The tray ---------- */

  // Rebuilding the strip keeps keyboard focus on the same control.
  function focusKey(st) {
    var a = document.activeElement;
    if (!a || !st.el.contains(a) || !a.closest('[data-hs-tray]')) return '';
    var attrs = ['data-hs-tab', 'data-hs-colour', 'data-hs-motion', 'data-hs-tile'];
    for (var i = 0; i < attrs.length; i++) if (a.hasAttribute(attrs[i])) return '[' + attrs[i] + '="' + a.getAttribute(attrs[i]) + '"]';
    var flags = ['data-hs-roll', 'data-hs-real', 'data-hs-wall', 'data-hs-finetune', 'data-hs-tpick', 'data-hs-tpage', 'data-hs-ppick', 'data-hs-states', 'data-hs-lookname', 'data-hs-every', 'data-hs-unlook'];
    for (var j = 0; j < flags.length; j++) if (a.hasAttribute(flags[j])) return '[' + flags[j] + ']';
    return '';
  }
  function showTray(st, tray) {
    var keep = focusKey(st);
    st.tray = tray;
    st.hot = null;
    var tiles = q(st, '[data-hs-tiles]'), tools = q(st, '[data-hs-tools]'), dots = q(st, '[data-hs-dots]'), fx = q(st, '[data-hs-fx]');
    Array.prototype.forEach.call(st.el.querySelectorAll('[data-hs-tab]'), function (b) {
      var on = b.getAttribute('data-hs-tab') === tray;
      b.setAttribute('aria-selected', String(on));
      b.tabIndex = on ? 0 : -1;
    });
    st.el.classList.toggle('is-effects', tray === 'effects');
    tiles.hidden = tray === 'effects';
    fx.hidden = tray !== 'effects';
    if (st.fx && tray !== 'effects') st.fx.leave();
    if (tray === 'effects') {
      tools.innerHTML = ''; dots.hidden = true; st.tiles = []; st.queue = [];
      if (st.io) { st.io.disconnect(); st.io = null; }
      showEffects(st, fx);
      if (st.fx) st.fx.enter();
      if (keep) { var fk = q(st, '[data-hs-tray] ' + keep); if (fk) fk.focus({ preventScroll: true }); }
      return;
    }
    tiles.classList.toggle('is-wall', st.wall);
    tiles.classList.toggle('is-picture', tray === 'portrait');
    st.tiles = []; st.queue = [];
    var n = 0;
    function group(list, cap, extra) {
      var id = cap ? 'hs-cap-' + n : '';
      var h = '<div class="hs-tgroup">' + (cap ? '<div class="hs-tcap"><span id="' + id + '">' + cap + '</span>' + (extra || '') + '</div>' : '') +
        '<div class="hs-tgrid" role="listbox" ' + (cap ? 'aria-labelledby="' + id + '"' : 'aria-label="Frames for the picture"') + '>' + list.map(function (it) {
          it.n = n++;
          return '<button type="button" class="hs-tile" role="option" tabindex="-1" data-hs-tile="' + it.n + '" title="' + esc(it.name) + '"><canvas aria-hidden="true"></canvas><span class="hs-tile-name">' + esc(it.name) + '</span></button>';
        }).join('') + '</div></div>';
      st.tiles = st.tiles.concat(list);
      return h;
    }
    // The Token tab: the six looks made from the picture, then every frame.
    if (tray === 'token') {
      tiles.innerHTML = group(st.looks.map(function (l, i) { return { kind: 'look', i: i, frame: l.frame, colour: l.colour, name: l.name }; }), 'Suggested for this picture',
        '<button type="button" class="hs-ic hs-die" data-hs-roll aria-label="Six more looks" title="Six more"><i class="fa-solid fa-dice" aria-hidden="true"></i></button>') +
        (st.wall ? families().map(function (g) { return group(g.list, g.name); }).join('') :
          group(F.designs.map(function (d) { return { kind: 'frame', frame: d.id, name: d.name }; }), 'All frames'));
    } else tiles.innerHTML = group(pictureFrames().map(function (id) { return { kind: 'pframe', frame: id, name: id === 'none' ? 'Plain' : design(id).name }; }), '');
    st.tiles.forEach(function (it) {
      it.el = tiles.querySelector('[data-hs-tile="' + it.n + '"]'); it.canvas = it.el.querySelector('canvas');
      if (tray === 'portrait') sized(it.canvas, TILE * PORTRAIT, TILE); else sized(it.canvas, TILE, TILE);
    });
    tools.innerHTML = trayTools(st, tray);
    dots.hidden = tray !== 'token';
    dots.innerHTML = tray === 'token' ? colourDots(st) : '';
    syncTiles(st);
    syncTools(st);
    if (keep) { var f = q(st, '[data-hs-tray] ' + keep); if (f) f.focus({ preventScroll: true }); }
    watchTiles(st);
  }

  // Tiles are drawn as they come near the strip's view (and a little past
  // it), a few each frame, so a long strip fills quickly and a frame that is
  // never scrolled to is never drawn.
  function watchTiles(st) {
    if (st.io) st.io.disconnect();
    st.io = null;
    var list = st.tiles;
    if (!('IntersectionObserver' in window)) { st.queue = list.filter(function (it) { return !it.drawn; }); play(st); return; }
    var io = st.io = new IntersectionObserver(function (es) {
      if (cur !== st || st.io !== io) return;
      es.forEach(function (e) {
        if (!e.isIntersecting) return;
        io.unobserve(e.target);
        var it = list[+e.target.getAttribute('data-hs-tile')];
        if (it && !it.drawn && st.queue.indexOf(it) === -1) st.queue.push(it);
      });
      play(st);
    }, { root: q(st, '[data-hs-tiles]'), rootMargin: '240px 480px' });
    list.forEach(function (it) { if (!it.drawn) io.observe(it.el); });
  }
  // The tiles show the token's picture as placed, so they are drawn again
  // after the placement or the backdrop changes.
  function redrawTiles(st, kind) {
    if (!st.tiles.length || st.tray === 'effects') return;
    st.tiles.forEach(function (it) { if (!kind || it.kind === kind) it.drawn = false; });
    st.queue = [];
    watchTiles(st);
  }
  function pictureFrames() {
    return ['none'].concat(F.designs.filter(function (d) { return d.id !== 'none' && F.fits(d.id, 'picture'); }).map(function (d) { return d.id; }));
  }

  // A caller that keeps the token itself has no Picture tab.
  function pictureTab(st) { return typeof st.o.save !== 'function'; }
  function tokenPictureWords(st, which) {
    return '<button type="button" class="hs-word" data-hs-tpick>' + which + '</button>' +
      (st.timg ? '<button type="button" class="hs-word" data-hs-tpage>Back to the page picture</button>' : '');
  }
  function trayTools(st, tray) {
    var lk = st.lk ? lookTools(st) : '';
    if (tray === 'token') {
      var h = lk;
      // The token's own picture is chosen on the Picture tab; where that tab
      // is not shown (a look, or a caller's token) it is chosen here.
      if (st.lk || !pictureTab(st)) h += tokenPictureWords(st, 'Use another picture');
      if (K.loopCapable() && !st.lk) h += '<span class="hs-seg" role="group" aria-label="Motion" title="A moving token plays on the Foundry map"><button type="button" data-hs-motion="moving">Moving</button><button type="button" data-hs-motion="still">Still</button></span>';
      if (!K.loopCapable() && !st.lk) h += '<span class="hs-note" data-hs-nomove>Saved still: this browser cannot record a moving token.</span>';
      h += '<button type="button" class="hs-ic" data-hs-real aria-pressed="false" aria-label="Real size on the map" title="Real size on the map"><i class="fa-solid fa-chess-board" aria-hidden="true"></i></button>';
      var all = 'All ' + F.designs.length + ' frames';
      h += '<button type="button" class="hs-ic" data-hs-wall aria-pressed="false" aria-label="' + all + '" title="' + all + '"><i class="fa-solid fa-table-cells" aria-hidden="true"></i></button>';
      if (!st.lk) h += '<button type="button" class="hs-tab hs-ftab" data-hs-finetune aria-controls="hs-tune" aria-expanded="' + String(!!st.tune) + '">Fine-tune</button>';
      return h;
    }
    if (tray === 'portrait') return (canChangePage(st) ? '<button type="button" class="hs-word" data-hs-ppick>Change picture</button>' : '') + tokenPictureWords(st, 'Use another picture for the token');
    return '';
  }
  // A row that scrolls sideways (the phone tray) is marked while more of it
  // lies past its right edge; the stylesheet fades that edge.
  function markMore(el) {
    if (el) el.classList.toggle('is-more', el.scrollWidth - el.scrollLeft - el.clientWidth > 2);
  }
  function syncTools(st) {
    markMore(q(st, '[data-hs-tools]')); markMore(q(st, '[data-hs-dots]'));
    var d = design(st.token.frame), seg = q(st, '.hs-seg');
    var nm = q(st, '[data-hs-nomove]'); if (nm) nm.hidden = !d.anim;
    if (seg) {
      seg.hidden = !d.anim;
      Array.prototype.forEach.call(seg.querySelectorAll('[data-hs-motion]'), function (b) { b.setAttribute('aria-pressed', String(b.getAttribute('data-hs-motion') === st.motion)); });
    }
    var real = q(st, '[data-hs-real]'); if (real) real.setAttribute('aria-pressed', String(st.real));
    var wall = q(st, '[data-hs-wall]'); if (wall) wall.setAttribute('aria-pressed', String(st.wall));
    var undoB = q(st, '[data-hs-undo]'); undoB.disabled = !st.history.length || st.saving;
    q(st, '[data-hs-reset]').disabled = !st.ready || st.saving || !(st.dirtyToken || st.dirtyPicture || st.history.length || st.rolled);
  }
  function colourDots(st) {
    var seen = {}, list = [['', 'The frame’s own colours']];
    st.pal.forEach(function (p, i) { list.push([p.hex, 'From the picture ' + (i + 1)]); });
    K.COLOURS.forEach(function (c) { if (c[0]) list.push(c); });
    return list.filter(function (c) { if (seen[c[0]]) return false; seen[c[0]] = true; return true; }).map(function (c) {
      return '<button type="button" class="hs-dot' + (c[0] ? '' : ' is-orig') + '" data-hs-colour="' + c[0] + '" aria-label="' + esc(c[1]) + '" title="' + esc(c[1]) + '"' + (c[0] ? ' style="--c:' + c[0] + '"' : '') + '></button>';
    }).join('') +
      // Looks for states belong to the page, so a caller's token has none.
      (st.lk || !pictureTab(st) ? '' : '<button type="button" class="hs-word hs-states-w" data-hs-states aria-expanded="' + String(!!st.statesOpen) + '">Looks for states</button>');
  }

  // Each row is its own list, so a suggested look and its frame among all
  // frames are both marked when the token wears them.
  function tileSelected(st, it) {
    if (it.kind === 'look') return it.i === st.look;
    if (it.kind === 'frame') return it.frame === st.token.frame;
    return it.frame === st.picture.frame;
  }
  function syncTiles(st) {
    st.tiles.forEach(function (it) {
      var on = tileSelected(st, it);
      it.el.setAttribute('aria-selected', String(on));
      it.el.classList.toggle('is-on', on);
    });
    // One tab stop for the whole strip: the chosen tile, or the first.
    var stop = st.tiles.filter(function (it) { return tileSelected(st, it); })[0] || st.tiles[0];
    st.tiles.forEach(function (it) { it.el.tabIndex = it === stop ? 0 : -1; });
    Array.prototype.forEach.call(st.el.querySelectorAll('[data-hs-colour]'), function (b) {
      b.setAttribute('aria-pressed', String(b.getAttribute('data-hs-colour') === st.token.colour));
    });
  }
  function drawTile(st, it, t, still) {
    var g = it.canvas.getContext('2d'), w = it.canvas.width, h = it.canvas.height;
    if (it.kind === 'pframe') {
      F.render(g, w, h, { img: st.img, place: st.picture.place, frame: it.frame, colour: st.picture.colour, t: 0, still: true, mode: 'picture', aspect: PORTRAIT, quick: true });
      return;
    }
    var o = tokenOpts(st, t, still);
    o.frame = it.frame;
    // A tile is a small preview, so it need not make the frame at stage size.
    o.quick = true;
    if (it.kind === 'look') o.colour = it.colour;
    F.render(g, w, h, o);
  }
  // Tiles are drawn a few at a time, so the first drawing of each frame's
  // materials never holds the page up.
  function drainTiles(st) {
    var t0 = performance.now();
    while (st.queue.length && performance.now() - t0 < 12) { var it = st.queue.shift(); drawTile(st, it, 0, true); it.drawn = true; }
  }

  /* ---------- Changes ---------- */

  function copyLook(x) { return { frame: x.frame, colour: x.colour, shape: x.shape, flip: x.flip, place: copyPlace(x.place) }; }
  function snap(st) {
    st.history.push({ token: copyLook(st.token), picture: copyLook(st.picture), motion: st.motion, ws: st.wantStill, cut: st.cut, dt: st.dirtyToken, dp: st.dirtyPicture,
      timg: st.timg || null, tsrc: st.tsrc || null, cleared: st.cleared || null, cutK: st.cutK, bgOffer: st.bgOffer,
      bgKey: st.bgKey, pal: st.pal, looks: st.looks, rolled: st.rolled });
    // A step that holds a cleared copy of the picture is large, so fewer are kept.
    if (st.history.length > (st.cut && st.cut.hsCut ? 20 : 60)) st.history.shift();
  }
  function changed(st, what, quiet) {
    if (what === 'token') st.dirtyToken = true; else st.dirtyPicture = true;
    if (C.markDirty) C.markDirty('hero-stage');
    msg(st, '');
    st.look = lookIndex(st);
    drawStatic(st, what);
    syncTiles(st); syncTools(st);
    if (!quiet) glow(st, what === 'token' ? '.hs-token' : '.hs-portrait');
    play(st);
  }
  // The token's picture was moved, sized or painted by a gesture: only the
  // token is drawn again, at most once a frame, and the tiles catch up when
  // the gesture ends (settled).
  function placed(st) {
    if (!st.dirtyToken) { st.dirtyToken = true; if (C.markDirty) C.markDirty('hero-stage'); msg(st, ''); syncTools(st); }
    handled(st);
    drawSoon(st);
  }
  function settled(st) {
    syncTools(st);
    redrawTiles(st);
    var z = q(st, '[data-hs-zoom]'); if (z) z.value = zoomOf(st);
  }
  // The changed thing glows once, so the eye finds it.
  function glow(st, sel) {
    if (K.motionLevel() === 'off') return;
    var b = q(st, sel);
    b.classList.remove('is-glow'); void b.offsetWidth; b.classList.add('is-glow');
  }
  function undo(st) {
    if (st.saving || st.revealed) return;
    var h = st.history.pop();
    if (!h) return;
    st.stepKind = '';
    st.token = h.token; st.picture = h.picture; st.motion = h.motion; st.wantStill = h.ws; st.cut = h.cut; st.dirtyToken = h.dt; st.dirtyPicture = h.dp;
    st.timg = h.timg; st.tsrc = h.tsrc; st.cleared = h.cleared; st.cutK = h.cutK; st.bgOffer = h.bgOffer;
    st.bgKey = h.bgKey; st.pal = h.pal; st.looks = h.looks; st.rolled = h.rolled;
    if (!st.dirtyToken && !st.dirtyPicture) { if (C.markClean) C.markClean('hero-stage'); }
    else if (C.markDirty) C.markDirty('hero-stage');
    st.look = lookIndex(st);
    drawStatic(st);
    showTray(st, st.tray);
    syncTune(st);
    play(st);
  }

  function pickLook(st, i) {
    var l = st.looks[i];
    if (!l || i === st.look) return;
    snap(st);
    st.token.frame = l.frame; st.token.colour = l.colour;
    st.motion = motionFor(st, l.frame);
    changed(st, 'token');
  }
  function pickFrame(st, id) {
    if (id === st.token.frame) return;
    snap(st);
    st.token.frame = id;
    st.motion = motionFor(st, id);
    changed(st, 'token');
    // An open drawer shows the new frame's shapes (some are round only).
    syncTune(st);
  }
  function pickColour(st, hex) {
    if (hex === st.token.colour) return;
    snap(st);
    st.token.colour = hex;
    changed(st, 'token');
    // The frames wear the colour; the suggested looks keep their own.
    redrawTiles(st, 'frame');
  }
  function pickPictureFrame(st, id) {
    if (id === st.picture.frame) return;
    snap(st);
    st.picture.frame = id;
    changed(st, 'picture');
  }
  function setMotion(st, m) {
    if (m === st.motion) return;
    snap(st);
    st.motion = m;
    st.wantStill = m === 'still';
    changed(st, 'token');
  }
  // The wall shows every frame under its family's name, so forty-odd frames
  // read as a few short rows; a frame in no family leads under a plain name.
  function families() {
    var known = {}, seen = {};
    F.designs.forEach(function (d) { known[d.id] = true; });
    var out = (F.groups || []).map(function (g) {
      return { name: g.name, list: g.ids.filter(function (id) { return known[id] && !seen[id]; }).map(function (id) { seen[id] = true; return { kind: 'frame', frame: id, name: design(id).name }; }) };
    });
    var rest = F.designs.filter(function (d) { return !seen[d.id]; }).map(function (d) { return { kind: 'frame', frame: d.id, name: d.name }; });
    if (rest.length) out.unshift({ name: 'Plain', list: rest });
    return out.filter(function (g) { return g.list.length; });
  }
  function setWall(st, on) {
    st.wall = !!on;
    showTray(st, 'token');
    syncHint(st);
    // The wall opens on the family of the frame the token wears.
    var box = q(st, '[data-hs-tiles]'), mine = on && st.tiles.filter(function (it) { return it.kind === 'frame' && it.frame === st.token.frame; })[0];
    var fam = mine && mine.el.closest('.hs-tgroup');
    if (fam && fam.offsetTop + fam.offsetHeight > box.scrollTop + box.clientHeight) box.scrollTop = fam.offsetTop - 4;
    sizeToken(st); drawSoon(st);
    var first = q(st, '.hs-tile'); if (first && on) first.focus({ preventScroll: true });
  }
  function roll(st) {
    st.looks = makeLooks(st.pal, Math.random);
    st.rolled = true;
    st.look = lookIndex(st);
    showTray(st, 'token');
  }

  /* ---------- The token's picture and the card's cut ---------- */

  // The token's picture: another one the player chose, or back to the page
  // picture (img null). The token is cut afresh from it and its backdrop is
  // worked out again; the portrait is untouched. One undo step.
  function keyFor(st) { return st.tsrc ? st.tsrc.key : st.pageKey; }
  // The page picture is changed from here, since the page itself shows only
  // the picture and the Editor tab. Not in caller-save mode, which edits a
  // token for its caller and has no page picture.
  function canChangePage(st) { return typeof st.o.save !== 'function' && !!st.o.campaignId && !!st.o.entityId; }
  var PAGE_TYPES = ['image/jpeg', 'image/png', 'image/webp', 'image/gif'];
  function changePagePicture(st, file) {
    if (PAGE_TYPES.indexOf(file.type) === -1) { msg(st, 'Please choose a JPEG, PNG, WebP or GIF picture.', 'error'); return; }
    if (file.size > 10 * 1024 * 1024) { msg(st, 'That picture is over 10 MB. Choose a smaller one.', 'error'); return; }
    var o = st.o, fd = new FormData();
    fd.append('file', file);
    fd.append('usage_type', 'entity_image');
    fd.append('campaign_id', o.campaignId);
    fd.append('entity_id', o.entityId);
    st.saving = true;
    msg(st, 'Uploading the new picture…');
    Chronicle.apiFetch('/media/upload', { method: 'POST', body: fd }).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (b) {
        if (!r.ok || !b.id) throw new Error(b.message || 'The upload did not go through.');
        return Chronicle.apiFetch('/campaigns/' + encodeURIComponent(o.campaignId) + '/entities/' + encodeURIComponent(o.entityId) + '/image', { method: 'PUT', body: { image_path: b.id } });
      });
    }).then(function (r) {
      if (!r.ok) return r.json().catch(function () { return {}; }).then(function (b) { throw new Error(b.message || 'The picture could not be saved.'); });
      msg(st, 'Picture changed.');
      // The page draws the new picture, and the Editor opens again on it.
      try { sessionStorage.setItem('chronicle.heroStage.reopen', o.entityId); } catch (e) { /* the page still reloads */ }
      setTimeout(function () { window.location.reload(); }, 500);
    }).catch(function (err) {
      if (cur !== st) return;
      st.saving = false;
      msg(st, (err && err.message) || 'The upload did not go through.', 'error');
    });
  }

  function useTokenPicture(st, img, src) {
    snap(st);
    st.timg = img; st.tsrc = src;
    st.cut = null; st.cleared = null; st.cutK = 1; st.bgOffer = false;
    st.token.place = F.place(timg(st), 'token', 1);
    st.token.flip = false;
    st.pal = paletteOf(timg(st));
    st.looks = makeLooks(st.pal);
    st.rolled = false;
    st.look = lookIndex(st);
    changed(st, 'token');
    showTray(st, st.tray);
    clearBackdrop(st, keyFor(st));
  }
  function pickTokenPicture(st, f) {
    if (!/^image\/(png|jpeg|webp|gif)$/.test(f.type)) { msg(st, 'That file is not a picture. Choose a PNG, JPEG, WebP or GIF.', 'error'); return; }
    var url = URL.createObjectURL(f);
    K.loadPicture(url).then(function (img) {
      // Done already decided what to save; a late picture would change the
      // token without being saved with it.
      if (cur !== st || st.saving || st.revealed) { URL.revokeObjectURL(url); return; }
      (st.turls = st.turls || []).push(url);
      useTokenPicture(st, img, { file: f, key: 'file:' + f.name + ':' + f.size + ':' + f.lastModified });
      msg(st, '');
    }, function () {
      URL.revokeObjectURL(url);
      msg(st, 'That picture could not be opened. Try another one.', 'error');
    });
  }

  // A cut is a rectangle in the picture's own pixels; a placement is the
  // frame on the maker's work surface with the picture under it. Each can be
  // turned into the other, so the token maker reopens on what was cut here.
  function cutOf(st, which) {
    var p = which === 'token' ? st.token.place : st.picture.place, flip = which === 'token' && st.token.flip, s = p.img.s;
    var dx = (p.fr.x - p.img.x) / s;
    var im = picOf(st, which);
    return { cx: (flip ? -dx : dx) + iw(im) / 2, cy: (p.fr.y - p.img.y) / s + ih(im) / 2, w: p.fr.w / s, h: p.fr.h / s };
  }
  function applyCut(st, which, c) {
    var p = which === 'token' ? st.token.place : st.picture.place, flip = which === 'token' && st.token.flip;
    var im = picOf(st, which), s = p.fr.w / c.w, dx = c.cx - iw(im) / 2;
    p.img.s = s;
    p.img.x = p.fr.x - (flip ? -dx : dx) * s;
    p.img.y = p.fr.y - (c.cy - ih(im) / 2) * s;
  }
  // A cut stays inside the picture and no smaller than a tenth of it.
  function clampCut(st, which, c) {
    var im = picOf(st, which), W = iw(im), H = ih(im), a = which === 'token' ? 1 : PORTRAIT;
    var maxW = Math.min(W, H * a), w = Math.max(maxW * 0.1, Math.min(maxW, c.w)), h = w / a;
    return { cx: Math.max(w / 2, Math.min(W - w / 2, c.cx)), cy: Math.max(h / 2, Math.min(H - h / 2, c.cy)), w: w, h: h };
  }
  // The Picture tab shows the page picture with the card's cut only; the
  // token's picture is placed on the token itself.
  function syncPic(st) {
    if (st.pressed !== 'portrait' || !st.img) return;
    var im = st.img, W = iw(im), H = ih(im), c = cutOf(st, 'picture'), b = q(st, '[data-hs-cut="picture"]');
    q(st, '[data-hs-mframe]').style.setProperty('--hs-ar', String(W / H));
    b.style.left = ((c.cx - c.w / 2) / W * 100) + '%';
    b.style.top = ((c.cy - c.h / 2) / H * 100) + '%';
    b.style.width = (c.w / W * 100) + '%';
    b.style.height = (c.h / H * 100) + '%';
  }
  function moveCut(st, which, dx, dy, k) {
    var c = cutOf(st, which);
    c.cx += dx; c.cy += dy;
    if (k) { c.w *= k; c.h *= k; }
    applyCut(st, which, clampCut(st, which, c));
  }
  function bindCuts(st) {
    var drag = null;
    Array.prototype.forEach.call(st.el.querySelectorAll('[data-hs-cut]'), function (b) {
      var which = b.getAttribute('data-hs-cut');
      b.addEventListener('pointerdown', function (e) {
        if (e.button !== 0) return;
        e.preventDefault();
        b.setPointerCapture(e.pointerId);
        b.focus({ preventScroll: true });
        drag = { which: which, x: e.clientX, y: e.clientY, k: iw(picOf(st, which)) / b.parentNode.getBoundingClientRect().width, moved: false,
          resize: !!(e.target.classList && e.target.classList.contains('hs-cut-h')) };
      });
      b.addEventListener('pointermove', function (e) {
        if (!drag || drag.which !== which) return;
        if (!drag.moved) { snap(st); drag.moved = true; }
        var dx = (e.clientX - drag.x) * drag.k, dy = (e.clientY - drag.y) * drag.k;
        // The corner handle resizes about the centre; anywhere else moves.
        if (drag.resize) { var w = cutOf(st, which).w; moveCut(st, which, 0, 0, Math.max(0.2, (w + dx + dy) / w)); }
        else moveCut(st, which, dx, dy, 0);
        drag.x = e.clientX; drag.y = e.clientY;
        changed(st, which, true);
      });
      b.addEventListener('pointerup', function () {
        if (drag && drag.moved) { glow(st, '.hs-portrait'); redrawTiles(st); }
        drag = null;
      });
      b.addEventListener('pointercancel', function () { drag = null; });
      b.addEventListener('wheel', function (e) {
        e.preventDefault();
        // One undo step for a whole turn of the wheel.
        var now = performance.now();
        if (!st.wheelAt || now - st.wheelAt > 500) snap(st);
        st.wheelAt = now;
        moveCut(st, which, 0, 0, e.deltaY > 0 ? 1.05 : 1 / 1.05);
        changed(st, which, true);
      }, { passive: false });
      b.addEventListener('keydown', function (e) {
        var step = iw(picOf(st, which)) * (e.shiftKey ? 0.05 : 0.01), dx = 0, dy = 0, k = 0;
        if (e.key === 'ArrowLeft') dx = -step; else if (e.key === 'ArrowRight') dx = step;
        else if (e.key === 'ArrowUp') dy = -step; else if (e.key === 'ArrowDown') dy = step;
        else if (e.key === '+' || e.key === '=') k = 1 / 1.05; else if (e.key === '-') k = 1.05;
        else return;
        e.preventDefault();
        snap(st);
        moveCut(st, which, dx, dy, k);
        changed(st, which);
      });
    });
  }

  /* ---------- Looks for states ---------- */

  // A player's look for a state: while a transformation that their page shows
  // them is on, the token shows this look instead (the server decides which
  // states count, so a hidden one never changes a token). A look is made here
  // with the same tools as the everyday token, as a still, and saved on its
  // own; the everyday token and the portrait are never touched by it.
  function stateKey(source, name) {
    source = String(source || '').trim();
    return source || 'name:' + String(name || '').trim().toLowerCase();
  }
  function savedLooks(st) { return Array.isArray(st.fields.token_looks) ? st.fields.token_looks : []; }
  function lookFor(st, key) {
    var l = savedLooks(st);
    for (var i = 0; i < l.length; i++) if (l[i] && l[i].state === key) return l[i];
    return null;
  }
  function lookTools(st) {
    return '<label class="hs-lookname"><span>Look</span><input type="text" maxlength="60" data-hs-lookname value="' + esc(st.lk.name) + '"></label>' +
      '<button type="button" class="hs-word" data-hs-every>Back to the everyday token</button>' +
      (st.lk.had ? '<button type="button" class="hs-word" data-hs-unlook>Remove this look</button>' : '');
  }
  function toggleStates(st) {
    st.statesOpen = !st.statesOpen;
    var box = q(st, '[data-hs-statelist]'), b = q(st, '[data-hs-states]');
    if (b) b.setAttribute('aria-expanded', String(st.statesOpen));
    box.hidden = !st.statesOpen;
    if (!st.statesOpen) return;
    box.innerHTML = '<p class="hs-states-note">Reading what is on ' + esc(st.o.name || 'this page') + '…</p>';
    var o = st.o, url = '/campaigns/' + encodeURIComponent(o.campaignId) + '/pages/' + encodeURIComponent(o.entityId) + '/layers';
    C.apiFetch(url).then(function (r) { return r.ok ? r.json() : { layers: [] }; }).catch(function () { return null; }).then(function (j) {
      if (cur !== st || !st.statesOpen) return;
      if (!j) { box.innerHTML = '<p class="hs-states-note">What is on this page could not be read. Try again in a moment.</p>'; return; }
      st.layers = (j.layers || []).map(function (l) { return { key: stateKey(l.source, l.name), layer: String(l.name || '') }; });
      renderStates(st);
    });
  }
  function renderStates(st) {
    var box = q(st, '[data-hs-statelist]');
    var rows = '<li class="hs-state is-on"><b>Everyday</b><span>always</span></li>';
    var seen = {};
    (st.layers || []).forEach(function (l, i) {
      if (seen[l.key]) return;
      seen[l.key] = true;
      var have = lookFor(st, l.key);
      rows += '<li class="hs-state"><b>' + esc(have ? have.name : l.layer) + '</b><span>' + (have ? 'while ' + esc(l.layer) + ' is on' : 'on now, no look yet') + '</span>' +
        '<button type="button" class="hs-word" data-hs-lookfor="' + i + '">' + (have ? 'Change' : 'Add a look') + '</button></li>';
    });
    var none = !(st.layers || []).length;
    box.innerHTML = '<ul class="hs-state-list">' + rows + '</ul>' +
      '<p class="hs-states-note">' + (none ? 'Nothing is changing ' + esc(st.o.name || 'this hero') + ' right now. When a transformation is put on this page, you can give it a look here.'
        : 'The token shows a look only while its state is on and you can see it on this page.') + '</p>';
  }
  function enterLook(st, i) {
    var l = (st.layers || [])[i];
    if (!l || st.saving || st.revealed) return;
    // Looks are saved as one list; without the stored list a save would drop
    // every other look.
    if (st.unread) { msg(st, 'The saved looks could not be read, so a look cannot be made now. Close this and try again.', 'error'); return; }
    if (st.dirtyToken || st.dirtyPicture) { msg(st, 'Press Done to save these changes first, then make the look.', 'error'); return; }
    var have = lookFor(st, l.key);
    st.every = { token: copyLook(st.token), timg: st.timg || null, tsrc: st.tsrc || null, cut: st.cut, cleared: st.cleared, cutK: st.cutK, bgOffer: st.bgOffer,
      bgKey: st.bgKey, pal: st.pal, looks: st.looks, motion: st.motion, wantStill: st.wantStill, start: st.start, needToken: st.needToken };
    st.lk = { key: l.key, layer: l.layer, name: have ? have.name : l.layer.slice(0, 60), had: !!have };
    setTune(st, false, true);
    st.statesOpen = false;
    q(st, '[data-hs-statelist]').hidden = true;
    var mine = st.lk;
    var go = function (img, src) {
      if (cur !== st || st.lk !== mine) return;
      var sv = have ? K.readFraming(have.token_framing) : null;
      st.timg = img; st.tsrc = src;
      st.cut = null; st.cleared = null; st.cutK = 1; st.bgOffer = false;
      if (sv) st.token = { frame: known(sv.frame) ? sv.frame : st.token.frame, colour: sv.colour, shape: sv.shape, flip: sv.flip, place: K.readPlace(sv.place, timg(st), 1) || F.place(timg(st), 'token', 1) };
      st.motion = 'still'; st.wantStill = true;
      st.pal = paletteOf(timg(st)); st.looks = makeLooks(st.pal); st.look = lookIndex(st);
      st.history = []; st.dirtyToken = false; st.needToken = !have;
      st.start = { token: copyLook(st.token), picture: copyLook(st.picture), motion: st.motion, wantStill: st.wantStill, timg: st.timg || null, tsrc: st.tsrc || null };
      mine.ready = true;
      st.el.classList.add('is-lookmode');
      q(st, '.hs-title').textContent = (st.o.name || 'This page') + ' \u00b7 ' + st.lk.name;
      clearBackdrop(st, keyFor(st));
      press(st, 'token');
      msg(st, 'Making the look for while ' + l.layer + ' is on. Done saves it; the everyday token stays as it is.');
    };
    // A look keeps the picture it was cut from; a new one starts from the
    // everyday token's picture.
    var srcId = have && have.token_source, url = srcId && st.lookUrls && st.lookUrls[srcId];
    if (have && !srcId) { go(null, null); return; }
    if (!have) { go(st.timg || null, st.tsrc || null); return; }
    if (!url || !K.sameOrigin(url)) { go(null, null); msg(st, 'The look\u2019s own picture could not be opened, so it starts from the page picture.', 'error'); return; }
    K.loadPicture(url).then(function (img) { go(img, { id: srcId, key: K.pictureKey(url) }); }, function () {
      go(null, null);
      msg(st, 'The look\u2019s own picture could not be opened, so it starts from the page picture.', 'error');
    });
  }
  function leaveLook(st, note) {
    var e = st.every;
    if (!st.lk || !e) return;
    st.lk = null; st.every = null;
    st.token = e.token; st.timg = e.timg; st.tsrc = e.tsrc; st.cut = e.cut; st.cleared = e.cleared; st.cutK = e.cutK; st.bgOffer = e.bgOffer;
    st.bgKey = e.bgKey; st.pal = e.pal; st.looks = e.looks; st.motion = e.motion; st.wantStill = e.wantStill; st.start = e.start; st.needToken = e.needToken;
    st.look = lookIndex(st);
    st.history = []; st.dirtyToken = false;
    if (C.markClean) C.markClean('hero-stage');
    st.el.classList.remove('is-lookmode');
    q(st, '.hs-title').textContent = st.o.name || 'This page';
    press(st, 'token');
    msg(st, note || '');
  }
  function lookList(st, without) {
    return savedLooks(st).filter(function (l) { return l && l.state !== without; });
  }
  function saveLook(st) {
    var o = st.o, lk = st.lk, srcId = '', work = Promise.resolve();
    if (st.tsrc && st.tsrc.file) {
      var file = st.tsrc.file;
      work = work.then(function () {
        return K.upload(o, file, file.name || 'token-picture.png', 'entity_image', 'The look\u2019s picture did not upload. Check your connection and try again.');
      }).then(function (m) { st.tsrc = { id: m.id, key: '/media/' + m.id }; srcId = m.id; });
    } else if (st.tsrc && st.tsrc.id) srcId = st.tsrc.id;
    // The picture already on screen reopens the look in this visit.
    var shown = timg(st) && timg(st).src;
    return work.then(function () {
      var c = document.createElement('canvas');
      c.width = c.height = K.TOKEN_PX;
      F.render(c.getContext('2d'), c.width, c.height, tokenOpts(st, 0, true));
      return drawn(c, 'token');
    }).then(function (blob) {
      return K.upload(o, blob, 'token.png', 'entity_image', 'The look did not upload. Check your connection and try again.');
    }).then(function (m) {
      var tk = st.token, look = { state: lk.key, name: lk.name, token_image: m.id, token_framing: { v: 1, frame: tk.frame, colour: tk.colour, shape: tk.shape, flip: tk.flip, place: placeOut(tk.place) } };
      if (srcId) { look.token_source = srcId; st.lookUrls = st.lookUrls || {}; if (!st.lookUrls[srcId] && shown) st.lookUrls[srcId] = shown; }
      var list = lookList(st, lk.key).concat([look]);
      return K.putFields(o, { token_looks: list }).then(function () { return { patch: { token_looks: list }, look: true }; });
    });
  }
  function removeLook(st) {
    if (!st.lk || st.saving || st.unread) return;
    var lk = st.lk, list = lookList(st, lk.key), btn = q(st, '[data-hs-done]');
    st.saving = true; btn.disabled = true; syncTools(st);
    K.putFields(st.o, { token_looks: list.length ? list : null }).then(function () {
      st.saving = false;
      if (cur !== st) return;
      st.fields.token_looks = list;
      btn.disabled = false;
      leaveLook(st, 'The look for ' + lk.layer + ' is removed. The token stays as it is while that state is on.');
    }, function () {
      st.saving = false;
      if (cur !== st) return;
      btn.disabled = false; syncTools(st);
      msg(st, 'The look was not removed. Check your connection and try again.', 'error');
    });
  }

  /* ---------- Done: save, then show where the look appears ---------- */

  function placeOut(p) { return K.packPlace(p, 1); }
  function framingOut(st) {
    // The half that did not change keeps what was saved, so a picture-only
    // save never describes a token that was not made here.
    var tk = st.token, sv = st.saved, f = { v: 1 };
    if (st.dirtyToken || st.needToken) { f.frame = tk.frame; f.colour = tk.colour; f.shape = tk.shape; f.flip = tk.flip; f.place = placeOut(tk.place); }
    else if (sv) ['frame', 'colour', 'shape', 'flip', 'place'].forEach(function (k) { if (sv[k] !== undefined && sv[k] !== null) f[k] = sv[k]; });
    if (st.dirtyPicture) f.picture = { frame: st.picture.frame, colour: st.picture.colour, aspect: 'portrait', place: placeOut(st.picture.place) };
    else if (st.saved && st.saved.picture) f.picture = st.saved.picture;
    return f;
  }
  function drawn(canvas, what) {
    return K.toBlob(canvas).catch(function (e) {
      throw new Error(e && e.name === 'SecurityError' ? 'This picture comes from another site, so it cannot be used here. Choose another picture on the page.' : 'The ' + what + ' could not be drawn. Try again.');
    });
  }

  // The token (its still always, a loop when Moving was chosen and this
  // browser can record one) and the framed portrait when its cut changed, in
  // one patch to the page, with the same rules as the token maker: a new
  // still never goes out beside a loop that does not match it.
  function save(st) {
    if (st.lk) return saveLook(st);
    var o = st.o, d = design(st.token.frame), patch = {}, why = '', still = null, loopId = '';
    var tok = st.dirtyToken || st.needToken;
    var wantLoop = tok && !!d.anim && st.motion === 'moving' && K.loopCapable() && !!o.entityId;
    var work = Promise.resolve();
    if (tok && st.tsrc && st.tsrc.file) {
      var file = st.tsrc.file;
      work = work.then(function () {
        return K.upload(o, file, file.name || 'token-picture.png', 'entity_image', 'The token\u2019s picture did not upload. Check your connection and try again.');
      }).then(function (m) {
        // From here the picture is the stored file: a retry after a failed
        // save does not upload it again, and the backdrop answer is kept under
        // the key the stage finds when it reopens on it.
        var key = '/media/' + m.id;
        if (st.bgKey === st.tsrc.key) st.bgKey = key;
        st.tsrc = { id: m.id, key: key };
        patch.token_source = m.id;
      });
    } else if (tok && st.tsrc && st.tsrc.id && st.tsrc.id !== st.fields.token_source) patch.token_source = st.tsrc.id;
    else if (tok && !st.tsrc && st.fields.token_source) patch.token_source = null;
    if (tok) {
      work = work.then(function () {
        var c = document.createElement('canvas');
        c.width = c.height = K.TOKEN_PX;
        F.render(c.getContext('2d'), c.width, c.height, tokenOpts(st, 0, true));
        return drawn(c, 'token');
      }).then(function (blob) {
        return K.upload(o, blob, 'token.png', 'entity_image', 'The token did not upload. Check your connection and try again.');
      }).then(function (m) {
        still = m;
        if (!wantLoop) return null;
        msg(st, 'Recording the moving token…');
        return K.recordLoop(function (t) { return tokenOpts(st, t, false); }, st.playing).then(function (r) {
          if (!r.blob) { why = r.why; return null; }
          return K.upload(o, r.blob, 'token.webm', 'token_loop', 'The moving token did not upload.').then(function (lm) { loopId = lm.id; }, function (e) {
            why = e && e.message ? e.message : 'The moving token did not upload.';
          });
        }, function () { why = 'The browser could not record the moving token.'; });
      }).then(function () {
        patch.token_image = still.id;
        if (!d.anim) { patch.token_loop = null; patch.token_motion = 'still'; }
        else if (wantLoop) {
          if (loopId) { patch.token_loop = loopId; patch.token_motion = 'moving'; }
          else { patch.token_loop = null; patch.token_motion = 'still'; }
        } else patch.token_motion = 'still';
      });
    }
    if (st.dirtyPicture) {
      work = work.then(function () {
        var c = document.createElement('canvas');
        c.width = Math.round(K.PICTURE_PX * PORTRAIT); c.height = K.PICTURE_PX;
        F.render(c.getContext('2d'), c.width, c.height, pictureOpts(st));
        return drawn(c, 'card\u2019s picture');
      }).then(function (blob) {
        return K.upload(o, blob, 'framed.png', 'entity_image', 'The card\u2019s picture did not upload. Check your connection and try again.');
      }).then(function (m) { patch.framed_image = m.id; });
    }
    return work.then(function () {
      patch.token_framing = framingOut(st);
      if (typeof o.save !== 'function') return K.putFields(o, patch);
      return o.save(still ? still.id : null, Object.assign({}, still || {}, { loopId: loopId, motion: patch.token_motion || 'still', framing: patch.token_framing, framedId: '', patch: patch }));
    }).then(function () {
      return { still: still, loopId: loopId, patch: patch, why: why };
    });
  }

  function done(st) {
    if (st.failed) { close(true); return; }
    if (!st.ready || st.saving) return;
    // A first visit always saves a token, even when the opening look is kept.
    if (st.lk && !st.lk.ready) return;
    if (st.lk && !st.dirtyToken && !st.needToken) { leaveLook(st); return; }
    if (st.revealed || (!st.dirtyToken && !st.dirtyPicture && !st.needToken)) { close(true); return; }
    if (!st.o.campaignId || !st.o.entityId) { msg(st, 'This look has nowhere to go. Close this and open it again from the page.', 'error'); return; }
    var btn = q(st, '[data-hs-done]');
    st.saving = true;
    btn.disabled = true;
    btn.innerHTML = '<i class="fa-solid fa-circle-notch fa-spin" aria-hidden="true"></i> Saving…';
    syncTools(st);
    msg(st, '');
    save(st).then(function (r) {
      st.saving = false;
      if (cur !== st) return;
      if (r.look) {
        var lk = st.lk;
        st.fields.token_looks = r.patch.token_looks;
        btn.disabled = false;
        btn.textContent = 'Done';
        leaveLook(st, 'Saved. While ' + lk.layer + ' is on, the token shows ' + lk.name + '.');
        return;
      }
      K.remember({ frame: st.token.frame, colour: st.token.colour, shape: st.token.shape });
      if (st.bgTouched && K.bgSet) K.bgSet(st.bgKey, st.cut ? 'remove' : 'keep');
      if (C.markClean) C.markClean('hero-stage');
      var p = r.patch, d = { entityId: st.o.entityId, mediaId: r.still ? r.still.id : '', url: r.still ? r.still.url || '' : '', field: r.still ? 'token_image' : '',
        loopId: r.loopId || '', motion: p.token_motion || st.fields.token_motion || 'still', framedId: p.framed_image || '', patch: p };
      (st.from && st.from.isConnected ? st.from : document).dispatchEvent(new CustomEvent('chronicle:token-saved', { bubbles: true, detail: d }));
      st.saved = r.patch.token_framing;
      if (p.token_source !== undefined) st.fields.token_source = p.token_source;
      st.dirtyToken = st.dirtyPicture = st.needToken = false;
      st.history = [];
      // Where the token shows is shown once a browser; after that Done goes
      // straight back to the page, which says it is saved.
      if (!revealSeen()) { reveal(st, r.why); return; }
      var who = st.o.name || 'This page', what = p.token_image ? 'token' : 'picture';
      close(true);
      if (C.notify) C.notify(who + '\u2019s ' + what + ' is saved.' + (r.why ? ' It was saved as a still picture. ' + r.why : ''), r.why ? 'warning' : 'success');
    }).catch(function (e) {
      st.saving = false;
      if (cur !== st) return;
      btn.disabled = false;
      btn.textContent = 'Done';
      syncTools(st);
      msg(st, e instanceof TypeError || !(e && e.message) ? 'It was not saved. Check your connection and try again.' : e.message, 'error');
    });
  }

  // After a save: the two places the look shows today, the campaign's hover
  // card and the Foundry map, drawn from what was just saved.
  var REVEAL_KEY = 'chronicle.heroStage.revealed';
  function revealSeen() { try { return localStorage.getItem(REVEAL_KEY) === '1'; } catch (e) { return false; } }
  function reveal(st, why) {
    try { localStorage.setItem(REVEAL_KEY, '1'); } catch (e) { /* private window */ }
    var el = st.el, name = esc(st.o.name || 'This character'), box = q(st, '[data-hs-reveal]');
    press(st, '');
    st.revealed = true;
    el.classList.add('is-revealed');
    box.innerHTML =
      '<p class="hs-rv-title">' + name + '’s look is saved. It shows here:</p>' +
      '<div class="hs-rv-row">' +
        '<figure class="hs-rv"><div class="hs-rv-card"><canvas data-hs-rv-portrait></canvas><canvas class="hs-rv-tok" data-hs-rv-token></canvas><b>' + name + '</b></div><figcaption>The hover card</figcaption></figure>' +
        '<figure class="hs-rv"><div class="hs-rv-map"><canvas data-hs-rv-map></canvas></div><figcaption>The Foundry map</figcaption></figure>' +
      '</div>' +
      (why ? '<p class="hs-rv-note">Saved as a still picture. ' + esc(why) + '</p>' : '') +
      '<button type="button" class="hs-word hs-rv-again" data-hs-again>Change it again</button>';
    box.hidden = false;
    var pc = sized(box.querySelector('[data-hs-rv-portrait]'), 120, 160);
    F.render(pc.getContext('2d'), pc.width, pc.height, pictureOpts(st));
    var tc = sized(box.querySelector('[data-hs-rv-token]'), 56, 56);
    drawToken(st, tc, 0, true);
    var mc = sized(box.querySelector('[data-hs-rv-map]'), 240, 160);
    drawMap(st, mc);
    q(st, '[data-hs-tray]').hidden = true;
    q(st, '[data-hs-undo]').hidden = true;
    q(st, '[data-hs-reset]').hidden = true;
    var btn = q(st, '[data-hs-done]');
    btn.disabled = false;
    btn.textContent = 'Back to the page';
    btn.focus({ preventScroll: true });
    msg(st, '');
  }
  // A few squares of a battle map, the token standing on one at table size.
  function drawMap(st, c) {
    var g = c.getContext('2d'), w = c.width, h = c.height, cell = Math.round(40 * dpr());
    g.fillStyle = '#3b3a33'; g.fillRect(0, 0, w, h);
    g.strokeStyle = 'rgba(0,0,0,.35)'; g.lineWidth = 1;
    for (var x = 0; x <= w; x += cell) { g.beginPath(); g.moveTo(x + 0.5, 0); g.lineTo(x + 0.5, h); g.stroke(); }
    for (var y = 0; y <= h; y += cell) { g.beginPath(); g.moveTo(0, y + 0.5); g.lineTo(w, y + 0.5); g.stroke(); }
    var t = document.createElement('canvas');
    t.width = t.height = cell;
    drawToken(st, t, 0, true);
    g.drawImage(t, cell * 2, cell);
  }

  /* ---------- Starting over and closing ---------- */

  // Start over puts back what the page had when the stage opened (or the
  // automatic cut for a first visit), closes every open view, and can itself
  // be undone, so nobody gets stuck in a state they cannot find their way out of.
  function startOver(st) {
    if (!st.ready || st.saving || st.revealed) return;
    snap(st);
    st.token = copyLook(st.start.token);
    st.picture = copyLook(st.start.picture);
    st.motion = st.start.motion;
    st.wantStill = st.start.wantStill;
    if (st.timg !== st.start.timg) {
      st.timg = st.start.timg; st.tsrc = st.start.tsrc;
      st.cleared = null; st.cut = null; st.cutK = 1; st.bgOffer = false;
      st.pal = paletteOf(timg(st));
      clearBackdrop(st, keyFor(st));
    }
    st.cut = st.bgOffer ? null : st.cleared || null;
    st.looks = makeLooks(st.pal);
    st.rolled = false;
    st.look = lookIndex(st);
    st.dirtyToken = st.dirtyPicture = false;
    if (C.markClean) C.markClean('hero-stage');
    st.real = false;
    press(st, 'token');
    msg(st, 'Back to where you started. Press undo to return to your changes.');
  }

  // Closing with unsaved work asks in place first; force closes as it is.
  function close(force) {
    var st = cur;
    if (!st || st.closing) return;
    if (!force && st.saving) return;
    if (!force && (st.dirtyToken || st.dirtyPicture)) {
      if (C.askSlip) {
        C.askSlip(st.panel, { ask: 'Discard these changes?', detail: 'The look you chose has not been saved.', discard: 'Discard the changes', onDiscard: function () { close(true); } });
        return;
      }
      if (!window.confirm('Discard these changes? The look you chose has not been saved.')) return;
    }
    st.closing = true;
    cur = null;
    clearTimeout(st.hintTimer);
    if (st.raf) cancelAnimationFrame(st.raf);
    if (st.tokenRaf) cancelAnimationFrame(st.tokenRaf);
    if (st.io) st.io.disconnect();
    document.removeEventListener('pointerdown', st.onOutside, true);
    if (C.markClean) C.markClean('hero-stage');
    window.removeEventListener('keydown', onKey, true);
    window.removeEventListener('resize', st.onResize);
    document.removeEventListener('focusin', onFocusIn);
    st.inert.forEach(function (n) { n.inert = false; });
    document.documentElement.classList.remove('hs-lock');
    var fin = function () {
      if (st.turls) st.turls.forEach(function (u) { URL.revokeObjectURL(u); });
      st.el.remove();
      if (st.from && st.from.isConnected && st.from.focus) st.from.focus({ preventScroll: true });
      if (typeof st.o.onClose === 'function') st.o.onClose();
    };
    if (st.el.classList.contains('is-still') || !st.el.classList.contains('is-open')) { fin(); return; }
    st.el.classList.remove('is-open');
    setTimeout(fin, 200);
  }

  // Back from the saved view to the stage, to change the look again.
  function again(st) {
    st.revealed = false;
    st.el.classList.remove('is-revealed');
    q(st, '[data-hs-reveal]').hidden = true;
    q(st, '[data-hs-tray]').hidden = false;
    q(st, '[data-hs-undo]').hidden = false;
    q(st, '[data-hs-reset]').hidden = false;
    q(st, '[data-hs-done]').textContent = 'Done';
    st.start = { token: copyLook(st.token), picture: copyLook(st.picture), motion: st.motion, wantStill: st.wantStill, timg: st.timg || null, tsrc: st.tsrc || null };
    press(st, 'token');
    syncTools(st);
    q(st, '[data-hs-tab="token"]').focus({ preventScroll: true });
  }

  function showTab(st, t) {
    if (t === st.tray) return;
    if (t === 'effects') {
      if (!st.ready || st.revealed || st.fxNone) return;
      if (st.pressed) press(st, '');
      showTray(st, 'effects');
      return;
    }
    press(st, t);
  }

  /* ---------- Fine-tune ----------
   * A drawer that hangs over the scene's right side from the Fine-tune tab,
   * with the token's finer tools: its shape, the picture's size and side, and
   * the background (cleared at a strength, cut out by the smart cutout,
   * touched up with an eraser and a restorer at a brush size). It lies beside
   * the token, so the token keeps its place, and a drag on the token paints
   * while a brush is on. Changes apply as they are made, so a click off the
   * drawer closes it with nothing lost; Done saves it all with the rest.
   * A cleared copy carries how it was made (hsCut), so Undo and a new stroke
   * start from it; each change makes a new copy, which keeps Undo exact. */

  // The brush's radius on screen, in CSS pixels.
  var BRUSH_PX = 14;

  // The token picture's pixels at the cutout's size, read once per picture.
  function workOf(st, T) {
    var img = timg(st);
    if (st.work && st.work.img === img) return st.work;
    var w0 = iw(img), h0 = ih(img), k = Math.min(1, K.CUT_PX / Math.max(w0, h0));
    var w = Math.max(1, Math.round(w0 * k)), h = Math.max(1, Math.round(h0 * k)), c = document.createElement('canvas'), px;
    c.width = w; c.height = h;
    try { var g = c.getContext('2d', { willReadFrequently: true }); g.drawImage(img, 0, 0, w, h); px = g.getImageData(0, 0, w, h); } catch (e) { return null; }
    st.work = { img: img, px: px, k: w / w0, T: T, bg: T.detect(px), edge: {} };
    return st.work;
  }
  // The pixels read for the token picture now showing, or null.
  function work(st) { return st.work && st.work.img === timg(st) ? st.work : null; }
  function edgeMask(W, strength) { return W.edge[strength] || (W.edge[strength] = W.T.mask(W.px, W.bg, strength)); }
  // A cleared copy of the token picture made as info says; null when info
  // clears nothing.
  function composeCut(st, info) {
    var W = work(st);
    if (!W || !(info.auto || info.paint)) return null;
    var w = W.px.width, h = W.px.height, c = document.createElement('canvas');
    c.width = w; c.height = h;
    c.hsCut = info;
    recut(st, c, 0, 0, w, h);
    // History keeps every copy, so a copy no longer being painted keeps
    // only its pixels; recut makes the working buffer again for a stroke.
    c.hsOut = null;
    return c;
  }
  function recut(st, c, x0, y0, x1, y1) {
    var W = st.work, info = c.hsCut, smart = info.auto && info.mode === 'smart';
    if (!c.hsOut) c.hsOut = c.getContext('2d').getImageData(0, 0, c.width, c.height);
    var auto = !info.auto ? null : smart ? info.smart : edgeMask(W, info.strength);
    W.T.compose(W.px, smart ? null : W.bg, auto, info.paint, c.hsOut, x0, y0, x1, y1);
    c.getContext('2d').putImageData(c.hsOut, 0, 0, x0, y0, x1 - x0, y1 - y0);
  }
  function cutInfo(st) { return (st.cut && st.cut.hsCut) || null; }
  function useCut(st, info) {
    snap(st);
    st.cut = composeCut(st, info);
    if (st.cut) { st.cleared = st.cut; st.cutK = st.work.k; }
    st.bgTouched = true; st.bgOffer = false;
    changed(st, 'token');
    syncTune(st);
    redrawTiles(st);
  }

  function tuneSeg(attr, label, list, on, off) {
    return '<span class="hs-seg" role="group" aria-label="' + label + '">' + list.map(function (v) {
      return '<button type="button" ' + attr + '="' + v[0] + '" aria-pressed="' + String(v[0] === on) + '"' + (off && off(v[0]) ? ' disabled' : '') + '>' + v[1] + '</button>';
    }).join('') + '</span>';
  }
  function maxCut(st) { var im = timg(st); return Math.min(iw(im), ih(im)); }
  function zoomOf(st) { return Math.round(Math.max(0, Math.min(100, Math.log(maxCut(st) / cutOf(st, 'token').w) / Math.LN10 * 100))); }

  function renderTune(st) {
    var box = q(st, '[data-hs-tune]'), W = work(st), info = cutInfo(st), d = design(st.token.frame);
    var h = '<h4>Shape</h4>' + tuneSeg('data-hs-shape', 'Shape', [['round', 'Round'], ['square', 'Square']], d.roundOnly ? 'round' : st.token.shape, function (v) { return v === 'square' && d.roundOnly; }) +
      (d.roundOnly ? '<p class="hs-tune-n">This frame is round only.</p>' : '');
    h += '<h4>Picture</h4><div class="hs-tune-z"><i class="fa-solid fa-image" aria-hidden="true"></i>' +
      '<input type="range" min="0" max="100" step="1" value="' + zoomOf(st) + '" data-hs-zoom aria-label="Picture size, from the whole picture to close up">' +
      '<i class="fa-solid fa-image" aria-hidden="true"></i></div>' +
      '<div class="hs-tune-w"><button type="button" class="hs-word" data-hs-fill>Fill the frame</button>' +
      '<button type="button" class="hs-word" data-hs-flip aria-pressed="' + String(!!st.token.flip) + '">Flip</button></div>';
    h += '<h4>Background</h4>';
    if (!W) h += '<p class="hs-tune-n">Getting the background tools ready…</p>';
    else {
      h += '<div class="hs-tune-w">';
      if (W.bg.kind !== 'clear' || st.cut) h += '<button type="button" class="hs-word" data-hs-bgclear>' + (st.cut ? 'Put it back' : 'Clear it') + '</button>';
      if (K.smartAvailable && K.smartAvailable()) h += '<button type="button" class="hs-word" data-hs-smart' + (st.smartBusy ? ' disabled' : '') + '><i class="fa-solid fa-wand-magic-sparkles word-ic" aria-hidden="true"></i> Cut out the figure</button>';
      h += '</div>';
      if (info && info.auto && info.mode === 'edge') h += '<div class="hs-tune-r"><span class="hs-tune-k">Strength</span>' + tuneSeg('data-hs-strength', 'Strength', [['light', 'Light'], ['medium', 'Medium'], ['strong', 'Strong']], info.strength) + '</div>';
      // A brush is on or off; with neither, a drag on the token moves its picture.
      h += '<div class="hs-tune-r">' + tuneSeg('data-hs-brush', 'Brush', [['erase', 'Erase'], ['restore', 'Restore']], st.brush) + '</div>' +
        '<label class="hs-tune-r"><span class="hs-tune-k">Brush</span><input type="range" min="4" max="60" step="1" value="' + st.brushPx + '" data-hs-brushpx aria-label="Brush size"></label>';
    }
    h += '<p class="hs-tune-line" data-hs-tune-line role="status" aria-live="polite">' + esc(st.tuneLine || tuneHint(st)) + '</p>';
    // On a phone the drawer is a sheet over the scene and says how to put it away.
    h += '<button type="button" class="hs-ic hs-tune-x" data-hs-tuneclose aria-label="Close fine-tune" title="Close"><i class="fa-solid fa-xmark" aria-hidden="true"></i></button>';
    // Redrawing keeps keyboard focus on the same control.
    var a = document.activeElement, keep = '';
    if (a && box.contains(a)) {
      ['data-hs-shape', 'data-hs-brush', 'data-hs-strength'].forEach(function (k) { if (a.hasAttribute(k)) keep = '[' + k + '="' + a.getAttribute(k) + '"]'; });
      if (!keep) ['data-hs-zoom', 'data-hs-brushpx', 'data-hs-fill', 'data-hs-flip', 'data-hs-bgclear', 'data-hs-smart', 'data-hs-tuneclose'].forEach(function (k) { if (a.hasAttribute(k)) keep = '[' + k + ']'; });
    }
    box.innerHTML = h;
    if (keep) { var f = box.querySelector(keep); if (f) f.focus({ preventScroll: true }); }
    if (!W) ensureWork(st);
    st.el.classList.toggle('is-brush', !!(st.tune && st.brush));
  }
  function tuneHint(st) {
    var info = cutInfo(st);
    if (st.brush === 'erase') return 'Drag on the token to erase what should be see-through.';
    if (st.brush === 'restore') return 'Drag on the token to bring the picture back.';
    if (info && info.mode === 'smart') return 'Cut out by the smart cutout. Erase or Restore touch up the edge.';
    return '';
  }
  function syncTune(st) { if (st.tune) renderTune(st); }
  // The drawer needs the pixels of the token picture now showing; after an
  // Undo or a new picture they are read again, once per picture.
  function ensureWork(st) {
    var img = timg(st);
    if (work(st) || st.workFor === img) return;
    st.workFor = img;
    K.loadCutout().then(function (T) { if (cur === st && timg(st) === img) { workOf(st, T); syncTune(st); } }).catch(function () { /* the background tools stay off */ });
  }

  // quiet: closed by a click elsewhere, which keeps focus where it went.
  function setTune(st, on, quiet) {
    on = !!on && st.ready && !st.revealed && !st.lk;
    if (on === !!st.tune) return;
    st.tune = on; st.tuneLine = '';
    if (!on) { st.brush = ''; ringAt(st, null); st.el.classList.remove('is-brush'); }
    if (on && st.pressed !== 'token') press(st, 'token');
    st.el.classList.toggle('is-tune', on);
    sizeToken(st); drawSoon(st);
    syncHint(st);
    var box = q(st, '[data-hs-tune]');
    box.setAttribute('aria-hidden', String(!on));
    if ('inert' in box) box.inert = !on;
    var ft = q(st, '[data-hs-finetune]'); if (ft) ft.setAttribute('aria-expanded', String(on));
    if (on) {
      renderTune(st);
      K.loadCutout().then(function (T) { if (cur === st && st.tune && !work(st)) { workOf(st, T); syncTune(st); } }).catch(function () {
        if (cur === st) { st.tuneLine = 'The background tools could not be loaded.'; syncTune(st); }
      });
    }
    if (quiet) return;
    if (on) { var first = box.querySelector('button:not([disabled]), input'); if (first) first.focus({ preventScroll: true }); }
    else if (ft) ft.focus({ preventScroll: true });
  }

  // Steps of one gesture (a turn of the wheel, a run of arrow presses) are
  // one Undo step.
  function snapOnce(st, kind) {
    var now = performance.now();
    if (st.stepKind !== kind || now - st.stepAt > 500) snap(st);
    st.stepKind = kind; st.stepAt = now;
  }
  function setZoom(st, z) {
    snapOnce(st, 'zoom');
    var c = cutOf(st, 'token'), w = maxCut(st) / Math.pow(10, Math.max(0, Math.min(100, z)) / 100);
    c.w = w; c.h = w;
    applyCut(st, 'token', clampCut(st, 'token', c));
    placed(st);
  }
  // Moves the token's picture by a distance on screen, so it follows the pointer.
  function nudge(st, dx, dy) {
    var r = q(st, '.hs-token canvas').getBoundingClientRect(), k = cutOf(st, 'token').w / (r.width || 1), f = st.token.flip ? 1 : -1;
    moveCut(st, 'token', dx * k * f, -dy * k, 0);
  }
  function settleSoon(st) {
    clearTimeout(st.settleT);
    st.settleT = setTimeout(function () { if (cur === st) settled(st); }, 250);
  }
  // The brush's ring follows the pointer at the brush's size; null hides it.
  function ringAt(st, x, y) {
    var ring = q(st, '[data-hs-ring]');
    if (x == null) { ring.hidden = true; return; }
    var sc = q(st, '[data-hs-scene]').getBoundingClientRect(), d = st.brushPx * 2;
    ring.style.width = ring.style.height = d + 'px';
    ring.style.transform = 'translate(' + (x - sc.left - d / 2) + 'px,' + (y - sc.top - d / 2) + 'px)';
    ring.hidden = false;
  }

  function smartCut(st) {
    var W = work(st);
    if (!W || st.smartBusy || !K.smartWorker) return;
    st.smartBusy = true;
    st.tuneLine = 'Getting the cutout tool ready… Downloading once, about 60 MB.';
    syncTune(st);
    K.smartWorker(function (got, total) {
      if (cur !== st || !st.smartBusy) return;
      var line = q(st, '[data-hs-tune-line]');
      if (line && total) line.textContent = 'Getting the cutout tool ready… ' + Math.round(got / 1048576) + ' of ' + Math.round(total / 1048576) + ' MB';
    }).then(function (w) {
      if (cur !== st) return null;
      st.tuneLine = 'Cutting out… This takes a few seconds.'; syncTune(st);
      var S = 1024, c = document.createElement('canvas');
      c.width = c.height = S;
      var g = c.getContext('2d', { willReadFrequently: true });
      g.drawImage(W.img, 0, 0, S, S);
      var px = g.getImageData(0, 0, S, S).data;
      return new Promise(function (resolve, reject) {
        w.onmessage = function (e) { var m = e.data || {}; w.onmessage = null; if (m.type === 'mask') resolve(m.mask); else reject(new Error('run')); };
        w.postMessage({ type: 'run', pixels: px }, [px.buffer]);
      });
    }).then(function (mask) {
      st.smartBusy = false;
      if (cur !== st || !mask || work(st) !== W) { st.tuneLine = ''; syncTune(st); return; }
      st.tuneLine = '';
      var was = cutInfo(st);
      useCut(st, { auto: true, mode: 'smart', strength: was ? was.strength : 'medium', smart: K.maskToWork(mask, W.px.width, W.px.height), paint: was && was.paint ? was.paint : null });
    }).catch(function (e) {
      st.smartBusy = false;
      if (cur !== st) return;
      st.tuneLine = e && e.message === 'run' ? 'The cutout did not work on this picture. Clear the background or use the brushes instead.' :
        'The cutout tool could not be downloaded. Check your connection and try again.';
      syncTune(st);
    });
  }

  function onTuneClick(st, b) {
    var info = cutInfo(st);
    if (b.hasAttribute('data-hs-tuneclose')) setTune(st, false);
    else if (b.hasAttribute('data-hs-shape')) { snap(st); st.token.shape = b.getAttribute('data-hs-shape'); changed(st, 'token'); syncTune(st); }
    else if (b.hasAttribute('data-hs-flip')) { snap(st); st.token.flip = !st.token.flip; changed(st, 'token'); syncTune(st); }
    else if (b.hasAttribute('data-hs-fill')) { snap(st); var c = cutOf(st, 'token'); c.w = c.h = maxCut(st); applyCut(st, 'token', clampCut(st, 'token', c)); changed(st, 'token'); syncTune(st); }
    else if (b.hasAttribute('data-hs-bgclear')) {
      if (st.cut) { snap(st); st.cut = null; st.bgTouched = true; st.bgOffer = false; changed(st, 'token'); syncTune(st); }
      else useCut(st, { auto: true, mode: 'edge', strength: 'medium', smart: null, paint: null });
    }
    else if (b.hasAttribute('data-hs-strength')) useCut(st, { auto: true, mode: 'edge', strength: b.getAttribute('data-hs-strength'), smart: null, paint: info && info.paint });
    else if (b.hasAttribute('data-hs-smart')) smartCut(st);
    else if (b.hasAttribute('data-hs-brush')) {
      var br = b.getAttribute('data-hs-brush');
      st.brush = st.brush === br ? '' : br; st.tuneLine = '';
      if (!st.brush) ringAt(st, null);
      syncTune(st);
    }
    else return false;
    // The tiles wear the token's shape, side and background.
    if (!b.hasAttribute('data-hs-tuneclose') && !b.hasAttribute('data-hs-brush') && !b.hasAttribute('data-hs-smart')) redrawTiles(st);
    return true;
  }

  // A point under the pointer in the token picture's own pixels.
  function picPoint(st, e) {
    var r = q(st, '.hs-token canvas').getBoundingClientRect(), p = st.token.place, im = timg(st);
    var wx = p.fr.x - p.fr.w / 2 + (e.clientX - r.left) / r.width * p.fr.w, wy = p.fr.y - p.fr.h / 2 + (e.clientY - r.top) / r.height * p.fr.h;
    var dx = (wx - p.img.x) / p.img.s;
    return { x: (st.token.flip ? -dx : dx) + iw(im) / 2, y: (wy - p.img.y) / p.img.s + ih(im) / 2 };
  }
  function paintAlong(st, a, b) {
    var W = st.work, c = st.cut, w = W.px.width, h = W.px.height, paint = c.hsCut.paint, v = st.brush === 'erase' ? 1 : 2;
    var r = Math.max(1, st.brushPx / q(st, '.hs-token canvas').getBoundingClientRect().width * cutOf(st, 'token').w * W.k);
    var A = { x: a.x * W.k, y: a.y * W.k }, B = { x: b.x * W.k, y: b.y * W.k }, n = Math.max(1, Math.ceil(Math.hypot(B.x - A.x, B.y - A.y) / (r / 3)));
    var x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
    for (var k = 0; k <= n; k++) {
      var cx = A.x + (B.x - A.x) * k / n, cy = A.y + (B.y - A.y) * k / n;
      var ya = Math.max(0, Math.floor(cy - r)), yb = Math.min(h - 1, Math.ceil(cy + r)), xa = Math.max(0, Math.floor(cx - r)), xb = Math.min(w - 1, Math.ceil(cx + r));
      for (var y = ya; y <= yb; y++) for (var x = xa; x <= xb; x++) {
        var ddx = x + 0.5 - cx, ddy = y + 0.5 - cy;
        if (ddx * ddx + ddy * ddy <= r * r) paint[y * w + x] = v;
      }
      if (xa <= xb && ya <= yb) { x0 = Math.min(x0, xa); y0 = Math.min(y0, ya); x1 = Math.max(x1, xb + 1); y1 = Math.max(y1, yb + 1); }
    }
    if (x1 > x0) recut(st, c, x0, y0, x1, y1);
  }
  // The big token takes a drag (or, with a brush on in Fine-tune, a stroke),
  // the wheel, a pinch, and the arrow and plus and minus keys, whether or not
  // the drawer is open. A press alone changes nothing.
  function bindToken(st) {
    var tk = q(st, '.hs-token'), drag = null, pinch = null, pts = {};
    function two() { var ids = Object.keys(pts); return ids.length === 2 ? [pts[ids[0]], pts[ids[1]]] : null; }
    tk.addEventListener('pointerdown', function (e) {
      if (!handles(st) || (e.pointerType === 'mouse' && e.button !== 0)) return;
      e.preventDefault();
      // The keys follow the pointer: after a drag, arrows and +/- work at once.
      tk.focus({ preventScroll: true });
      tk.setPointerCapture(e.pointerId);
      pts[e.pointerId] = { x: e.clientX, y: e.clientY };
      var p2 = two();
      // A second finger turns the drag into a pinch.
      if (p2) {
        if (drag && drag.began) settled(st);
        drag = null;
        pinch = { d: Math.hypot(p2[0].x - p2[1].x, p2[0].y - p2[1].y) || 1, z: zoomOf(st) };
        return;
      }
      if (pinch || drag) return;
      var brush = st.tune ? st.brush : '';
      if (brush && !work(st)) return;
      drag = { id: e.pointerId, x: e.clientX, y: e.clientY, pt: brush ? picPoint(st, e) : null, brush: brush, began: false };
    });
    // The Undo step is taken on the first real move, so a tap changes nothing.
    function begin() {
      if (drag.began) return;
      drag.began = true;
      snap(st);
      if (!drag.brush) return;
      var W = work(st), was = cutInfo(st);
      st.cut = composeCut(st, { auto: was ? was.auto : false, mode: was ? was.mode : 'edge', strength: was ? was.strength : 'medium', smart: was ? was.smart : null,
        paint: was && was.paint ? was.paint.slice() : new Uint8Array(W.px.width * W.px.height) });
      st.cleared = st.cut; st.cutK = W.k; st.bgTouched = true; st.bgOffer = false;
      paintAlong(st, drag.pt, drag.pt);
    }
    tk.addEventListener('pointermove', function (e) {
      if (st.tune && st.brush && handles(st)) ringAt(st, e.clientX, e.clientY);
      if (!pts[e.pointerId]) return;
      pts[e.pointerId] = { x: e.clientX, y: e.clientY };
      if (pinch) {
        var p2 = two();
        if (p2) setZoom(st, pinch.z + Math.log(Math.hypot(p2[0].x - p2[1].x, p2[0].y - p2[1].y) / pinch.d) / Math.LN10 * 100);
        return;
      }
      if (!drag || e.pointerId !== drag.id) return;
      // A tab or the drawer changed under the pointer: the gesture ends there.
      if (!handles(st) || !!drag.brush !== !!(st.tune && st.brush)) { var gone = drag; drag = null; if (gone.began) settled(st); return; }
      if (!drag.began && Math.abs(e.clientX - drag.x) + Math.abs(e.clientY - drag.y) < 3) return;
      begin();
      if (!drag.brush) nudge(st, e.clientX - drag.x, e.clientY - drag.y);
      else {
        var pt = picPoint(st, e);
        paintAlong(st, drag.pt, pt);
        drag.pt = pt;
      }
      drag.x = e.clientX; drag.y = e.clientY;
      placed(st);
    });
    function end(e) {
      if (!pts[e.pointerId]) return;
      delete pts[e.pointerId];
      if (pinch) { if (!Object.keys(pts).length) { pinch = null; settled(st); } return; }
      if (!drag || e.pointerId !== drag.id) return;
      // A tap with a brush paints one dab.
      if (!drag.began && drag.brush) { begin(); placed(st); }
      var was = drag;
      drag = null;
      if (!was.began) return;
      settled(st);
      if (was.brush) syncTune(st);
    }
    tk.addEventListener('pointerup', end);
    tk.addEventListener('pointercancel', end);
    tk.addEventListener('pointerleave', function () { ringAt(st, null); });
    tk.addEventListener('wheel', function (e) {
      if (!handles(st)) return;
      e.preventDefault();
      // A wheel notch is a full step; a trackpad's many small moves add up to one.
      var dy = e.deltaY * (e.deltaMode === 1 ? 33 : e.deltaMode === 2 ? 100 : 1);
      st.wheelLeft = (st.wheelLeft || 0) - Math.max(-4, Math.min(4, dy * 0.04));
      var whole = st.wheelLeft < 0 ? Math.ceil(st.wheelLeft) : Math.floor(st.wheelLeft);
      if (!whole) return;
      st.wheelLeft -= whole;
      setZoom(st, zoomOf(st) + whole);
      settleSoon(st);
    }, { passive: false });
    tk.addEventListener('keydown', function (e) {
      if (!handles(st) || e.altKey || e.ctrlKey || e.metaKey) return;
      var px = e.shiftKey ? 20 : 4, dx = 0, dy = 0, dz = 0;
      if (e.key === 'ArrowLeft') dx = -px; else if (e.key === 'ArrowRight') dx = px;
      else if (e.key === 'ArrowUp') dy = -px; else if (e.key === 'ArrowDown') dy = px;
      else if (e.key === '+' || e.key === '=') dz = 4; else if (e.key === '-') dz = -4;
      else return;
      e.preventDefault();
      if (dz) setZoom(st, zoomOf(st) + dz);
      else { snapOnce(st, 'nudge'); nudge(st, dx, dy); placed(st); }
      settleSoon(st);
    });
    var box = q(st, '[data-hs-tune]');
    box.addEventListener('input', function (e) {
      if (e.target.hasAttribute('data-hs-zoom')) setZoom(st, +e.target.value);
      else if (e.target.hasAttribute('data-hs-brushpx')) {
        st.brushPx = Math.max(4, Math.min(60, +e.target.value || BRUSH_PX));
        // While the slider moves, the ring shows its size on the token.
        var r = tk.getBoundingClientRect();
        ringAt(st, r.left + r.width / 2, r.top + r.height / 2);
      }
    });
    box.addEventListener('change', function (e) {
      if (e.target.hasAttribute('data-hs-zoom')) settled(st);
      else if (e.target.hasAttribute('data-hs-brushpx') && !st.brush) ringAt(st, null);
    });
    // A click anywhere off the drawer closes it; its changes are already made.
    // The token is where the drawer's brushes work, so it does not count.
    st.onOutside = function (e) {
      var t = e.target;
      if (!st.tune || !t || !t.closest || box.contains(t) || t.closest('.hs-token, [data-hs-finetune], [data-hs-undo], .ask-slip')) return;
      setTune(st, false, true);
    };
    document.addEventListener('pointerdown', st.onOutside, true);
  }

  /* ---------- Effects ----------
   * The hero's style for its abilities (on a hero) and how the conditions
   * this page's abilities cause look on their targets.
   * The tab is its own module (condition_looks/stage_effects.js, with the
   * Foundry module's drawing beside it), fetched the first time it opens. Its
   * picks save to the page's token_effects as they are made, apart from Done,
   * as they change nothing about the token. */
  var fxLoad = null;
  function showEffects(st, host) {
    if (st.fxMounted) return;
    st.fxMounted = true;
    host.innerHTML = '<p class="hs-fx-wait">Loading the effects\u2026</p>';
    var url = K.assets().effects;
    fxLoad = fxLoad || (url ? import(url) : Promise.reject(new Error('no effects source')));
    fxLoad.then(function (E) {
      if (cur !== st) return;
      st.fx = E.mount(host, {
        campaignId: st.o.campaignId, entityId: st.o.entityId, hero: !!st.o.hero, fields: st.fields, name: st.o.name || '',
        scene: q(st, '[data-hs-scene]'), foe: q(st, '.hs-foe'),
        save: function (patch) { return K.putFields(st.o, patch).then(function () { Object.assign(st.fields, patch); }); },
        say: function (text, kind) { msg(st, text, kind); }
      });
      if (st.tray !== 'effects') st.fx.leave();
    }).catch(function () {
      fxLoad = null; st.fxMounted = false;
      if (cur === st) host.innerHTML = '<p class="hs-fx-wait">The effects could not be loaded. Close this and try again.</p>';
    });
  }
  // Arrow keys move along the tabs and along the tiles, so each is one tab stop.
  function onArrows(st, e) {
    var dir = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 0;
    var home = e.key === 'Home', end = e.key === 'End';
    if (!dir && !home && !end) return;
    var b = e.target, list, sel;
    if (b.hasAttribute('data-hs-tab')) sel = '[data-hs-tab]';
    else if (b.hasAttribute('data-hs-tile')) sel = '[data-hs-tile]';
    else return;
    list = Array.prototype.slice.call(st.el.querySelectorAll(sel));
    if (sel === '[data-hs-tab]') list = list.filter(function (x) { var t = x.getAttribute('data-hs-tab'); return x.getAttribute('aria-disabled') !== 'true' && (!st.lk || (t !== 'portrait' && t !== 'effects')); });
    var i = list.indexOf(b), n = home ? 0 : end ? list.length - 1 : (i + dir + list.length) % list.length;
    e.preventDefault();
    if (sel === '[data-hs-tab]') { showTab(st, list[n].getAttribute('data-hs-tab')); var tb = q(st, '[data-hs-tab="' + st.tray + '"]'); if (tb) tb.focus({ preventScroll: true }); return; }
    list.forEach(function (x, k) { x.tabIndex = k === n ? 0 : -1; });
    list[n].focus({ preventScroll: true });
  }

  function bind(st) {
    var el = st.el;
    q(st, '[data-hs-pfile]').addEventListener('change', function (e) {
      var f = e.target.files && e.target.files[0];
      e.target.value = '';
      if (f) changePagePicture(st, f);
    });
    q(st, '[data-hs-tfile]').addEventListener('change', function (e) {
      var f = e.target.files && e.target.files[0];
      e.target.value = '';
      if (f) pickTokenPicture(st, f);
    });
    el.addEventListener('click', function (e) {
      var b = e.target.closest('button');
      if (!b || !el.contains(b) || b.disabled) return;
      // A press on the big token is a drag or a stroke, never a way out of the tab.
      if (b.classList.contains('hs-token') && st.pressed === 'token') return;
      if (b.getAttribute('aria-disabled') === 'true') return;
      if (b.closest('[data-hs-tune]') && onTuneClick(st, b)) return;
      if (b.hasAttribute('data-hs-close')) close();
      else if (b.hasAttribute('data-hs-done')) done(st);
      else if (b.hasAttribute('data-hs-undo')) undo(st);
      else if (b.hasAttribute('data-hs-reset')) startOver(st);
      else if (b.hasAttribute('data-hs-tpick')) { if (st.ready && !st.saving && !st.revealed) q(st, '[data-hs-tfile]').click(); }
      else if (b.hasAttribute('data-hs-ppick')) {
        if (!st.ready || st.saving || st.revealed) return;
        // A new page picture reloads the page, which would drop unsaved work.
        if (st.dirtyToken || st.dirtyPicture) msg(st, 'Press Done or Start over first: a new picture opens the Editor afresh.', 'error');
        else q(st, '[data-hs-pfile]').click();
      }
      else if (b.hasAttribute('data-hs-tpage')) { if (st.ready && !st.saving && !st.revealed && st.timg) useTokenPicture(st, null, null); }
      else if (b.hasAttribute('data-hs-press')) press(st, b.getAttribute('data-hs-press'));
      else if (b.hasAttribute('data-hs-tab')) showTab(st, b.getAttribute('data-hs-tab'));
      else if (b.hasAttribute('data-hs-tile')) {
        var it = st.tiles[+b.getAttribute('data-hs-tile')];
        if (!it) return;
        if (it.kind === 'look') pickLook(st, it.i);
        else if (it.kind === 'frame') pickFrame(st, it.frame);
        else pickPictureFrame(st, it.frame);
      }
      else if (b.hasAttribute('data-hs-colour')) pickColour(st, b.getAttribute('data-hs-colour'));
      else if (b.hasAttribute('data-hs-motion')) setMotion(st, b.getAttribute('data-hs-motion'));
      else if (b.hasAttribute('data-hs-real')) { st.real = !st.real; el.classList.toggle('is-real', st.real); syncTools(st); drawStatic(st, 'token'); }
      else if (b.hasAttribute('data-hs-wall')) setWall(st, !st.wall);
      else if (b.hasAttribute('data-hs-roll')) roll(st);
      else if (b.hasAttribute('data-hs-finetune')) setTune(st, !st.tune);
      else if (b.hasAttribute('data-hs-again')) again(st);
      else if (b.hasAttribute('data-hs-states')) toggleStates(st);
      else if (b.hasAttribute('data-hs-lookfor')) enterLook(st, +b.getAttribute('data-hs-lookfor'));
      else if (b.hasAttribute('data-hs-every')) { if (!st.saving) leaveLook(st); }
      else if (b.hasAttribute('data-hs-unlook')) removeLook(st);
    });
    // The look's name is kept as it is typed; the tray is redrawn often.
    el.addEventListener('input', function (e) {
      if (st.lk && e.target.hasAttribute && e.target.hasAttribute('data-hs-lookname')) {
        var v = String(e.target.value || '').trim();
        if (v) { st.lk.name = v.slice(0, 60); if (st.lk.had) changed(st, 'token', true); }
        q(st, '.hs-title').textContent = (st.o.name || 'This page') + ' \u00b7 ' + (v || st.lk.layer);
      }
    });
    el.addEventListener('keydown', function (e) { if (!e.defaultPrevented && !e.altKey && !e.ctrlKey && !e.metaKey) onArrows(st, e); });
    // A moving frame plays on the tile the pointer rests on.
    el.addEventListener('pointerover', function (e) {
      var b = e.target.closest && e.target.closest('.hs-tile');
      var it = b ? st.tiles[+b.getAttribute('data-hs-tile')] : null;
      if (it && it.kind !== 'pframe' && design(it.frame).anim) { st.hot = it; play(st); }
    });
    el.addEventListener('pointerout', function (e) {
      if (!st.hot || !e.target.closest) return;
      var b = e.target.closest('.hs-tile');
      if (b && b === st.hot.el && !b.contains(e.relatedTarget)) {
        var it = st.hot; st.hot = null;
        drawTile(st, it, 0, true);
      }
    });
    bindCuts(st);
    bindToken(st);
    ['[data-hs-tools]', '[data-hs-dots]'].forEach(function (s) {
      var row = q(st, s);
      row.addEventListener('scroll', function () { markMore(row); }, { passive: true });
    });
    var t = 0;
    st.onResize = function () { clearTimeout(t); t = setTimeout(function () { if (cur === st) { drawStatic(st); if (st.ready) syncTools(st); } }, 120); };
    window.addEventListener('resize', st.onResize);
  }


  C.heroStage = { open: open, close: function () { close(); } };
})();
