/**
 * customize_look.js -- the Customize page's look editor (data-widget="customize-look").
 *
 * The owner edits a draft; the example site beside the controls shows it,
 * and one Save sends the whole draft to PUT /campaigns/:id/appearance.
 * Pictures upload to POST /campaigns/:id/appearance/picture and are only
 * used once a draft holding them is saved; ones the draft and the saved look
 * no longer name are deleted again (DELETE on the same path). The colour rules (readable(),
 * fillFor(), tame()) match internal/colour, which the server applies again.
 *
 * Everything lives inside mount() so a boosted navigation away can tear the
 * editor down cleanly: listeners on document and window go through on() and
 * are removed by the returned destroy function.
 */
(function () {
  'use strict';

  // The campaign's own word for its game master.
  function gm() { return typeof Chronicle !== 'undefined' && Chronicle.gmTerm ? Chronicle.gmTerm() : 'GM'; }

  var SPRITE = "<svg width=\"0\" height=\"0\" style=\"position:absolute\" aria-hidden=\"true\" focusable=\"false\"><defs><symbol id=\"cz-i-home\" viewBox=\"0 0 24 24\"><path d=\"M3.5 11.5 12 4.5l8.5 7\"/><path d=\"M5.5 10v9.5h13V10\"/><path d=\"M10 19.5v-5h4v5\"/></symbol><symbol id=\"cz-i-journal\" viewBox=\"0 0 24 24\"><path d=\"M12 6.5C10.3 5 7.4 4.5 4 5v13.5c3.4-.5 6.3 0 8 1.5 1.7-1.5 4.6-2 8-1.5V5c-3.4-.5-6.3 0-8 1.5z\"/><path d=\"M12 6.5V20\"/></symbol><symbol id=\"cz-i-cal\" viewBox=\"0 0 24 24\"><rect x=\"4\" y=\"5.5\" width=\"16\" height=\"14.5\" rx=\"2\"/><path d=\"M4 10h16M8.5 3.5v4M15.5 3.5v4M8 14h2M14 14h2M8 17h2\"/></symbol><symbol id=\"cz-i-d20\" viewBox=\"0 0 24 24\"><path d=\"M12 3 20 7.5v9L12 21l-8-4.5v-9z\"/><path d=\"M12 3 7.5 13.5h9zM4 7.5l3.5 6M20 7.5l-3.5 6M7.5 13.5 12 21l4.5-7.5\"/></symbol><symbol id=\"cz-i-map\" viewBox=\"0 0 24 24\"><path d=\"M9 4.5 3.5 6.5v13L9 17.5l6 2 5.5-2v-13L15 6.5z\"/><path d=\"M9 4.5v13M15 6.5v13\"/></symbol><symbol id=\"cz-i-users\" viewBox=\"0 0 24 24\"><circle cx=\"9\" cy=\"8.5\" r=\"3.2\"/><path d=\"M3.5 19c.6-3.2 2.8-5 5.5-5s4.9 1.8 5.5 5\"/><circle cx=\"16.5\" cy=\"9.5\" r=\"2.6\"/><path d=\"M16 14.2c2.4.1 4 1.7 4.5 4.3\"/></symbol><symbol id=\"cz-i-layers\" viewBox=\"0 0 24 24\"><path d=\"M12 4 20.5 8.5 12 13 3.5 8.5z\"/><path d=\"m3.5 12.5 8.5 4.5 8.5-4.5M3.5 16.5 12 21l8.5-4.5\"/></symbol><symbol id=\"cz-i-mappin\" viewBox=\"0 0 24 24\"><path d=\"M12 21s-6.5-5.6-6.5-11a6.5 6.5 0 0 1 13 0c0 5.4-6.5 11-6.5 11z\"/><circle cx=\"12\" cy=\"10\" r=\"2.3\"/></symbol><symbol id=\"cz-i-banner\" viewBox=\"0 0 24 24\"><path d=\"M6.5 3.5v17M6.5 4.5h11v10.5l-5.5-3-5.5 3\"/></symbol><symbol id=\"cz-i-gem\" viewBox=\"0 0 24 24\"><path d=\"M7 4.5h10l3.5 5-8.5 10-8.5-10z\"/><path d=\"M3.5 9.5h17M9.5 4.5 8 9.5l4 10 4-10-1.5-5\"/></symbol><symbol id=\"cz-i-scroll\" viewBox=\"0 0 24 24\"><path d=\"M8 4h9.5a2 2 0 0 1 0 4H17v10a2 2 0 0 1-2 2H6.5a2 2 0 0 1 0-4H8z\"/><path d=\"M8 16V6a2 2 0 0 0-4 0v1M11 9h3M11 12.5h3\"/></symbol><symbol id=\"cz-i-tack\" viewBox=\"0 0 24 24\"><path d=\"M9.5 3.5h5l-.8 5.3 3.3 3.2H7l3.3-3.2z\"/><path d=\"M12 12v8.5\"/></symbol><symbol id=\"cz-i-pencil\" viewBox=\"0 0 24 24\"><path d=\"M16.9 4.5a2.1 2.1 0 1 1 3 3L8 19.3l-4 1 1-4z\"/><path d=\"M14.5 7l2.5 2.5\"/></symbol><symbol id=\"cz-i-chev\" viewBox=\"0 0 24 24\"><path d=\"m6 9 6 6 6-6\"/></symbol><symbol id=\"cz-i-chev-r\" viewBox=\"0 0 24 24\"><path d=\"m9 6 6 6-6 6\"/></symbol><symbol id=\"cz-i-search\" viewBox=\"0 0 24 24\"><circle cx=\"11\" cy=\"11\" r=\"6.5\"/><path d=\"m20 20-4.2-4.2\"/></symbol><symbol id=\"cz-i-mask\" viewBox=\"0 0 24 24\"><path d=\"M4 5h8v7c0 3-2 6-4 6s-4-3-4-6zM12 5h8v7c0 3-2 6-4 6s-4-3-4-6z\"/></symbol><symbol id=\"cz-i-bell\" viewBox=\"0 0 24 24\"><path d=\"M6 16V11a6 6 0 0 1 12 0v5l1.5 2h-15z\"/><path d=\"M10 21h4\"/></symbol><symbol id=\"cz-i-note\" viewBox=\"0 0 24 24\"><path d=\"M5 4h14v11l-5 5H5z\"/><path d=\"M14 20v-5h5\"/></symbol><symbol id=\"cz-i-mail\" viewBox=\"0 0 24 24\"><rect x=\"3.5\" y=\"5.5\" width=\"17\" height=\"13\" rx=\"2\"/><path d=\"m4.5 7 7.5 6 7.5-6\"/></symbol><symbol id=\"cz-i-flame\" viewBox=\"0 0 24 24\"><path d=\"M12 21c-3.6 0-6-2.4-6-5.6 0-3.6 3.2-5.2 3.7-9.4 2.2 1.3 3.4 3.4 3.3 5.6 1-.5 1.7-1.5 2-2.8 1.7 1.5 3 3.6 3 6.4 0 3.4-2.4 5.8-6 5.8z\"/></symbol><symbol id=\"cz-i-check\" viewBox=\"0 0 24 24\"><path d=\"M5 12.5 10 17.5 19.5 7\"/></symbol><symbol id=\"cz-i-plus\" viewBox=\"0 0 24 24\"><path d=\"M12 5.5v13M5.5 12h13\"/></symbol><symbol id=\"cz-i-x\" viewBox=\"0 0 24 24\"><path d=\"M6.5 6.5l11 11M17.5 6.5l-11 11\"/></symbol><symbol id=\"cz-i-up\" viewBox=\"0 0 24 24\"><path d=\"M12 19V5M6 11l6-6 6 6\"/></symbol><symbol id=\"cz-i-down\" viewBox=\"0 0 24 24\"><path d=\"M12 5v14M6 13l6 6 6-6\"/></symbol><symbol id=\"cz-i-gear\" viewBox=\"0 0 24 24\"><circle cx=\"12\" cy=\"12\" r=\"3\"/><path d=\"M12 2.5v3M12 18.5v3M2.5 12h3M18.5 12h3M5.3 5.3l2.1 2.1M16.6 16.6l2.1 2.1M5.3 18.7l2.1-2.1M16.6 7.4l2.1-2.1\"/></symbol><symbol id=\"cz-i-undo\" viewBox=\"0 0 24 24\"><path d=\"M9 6.5 4.5 11 9 15.5\"/><path d=\"M4.5 11H14a5 5 0 0 1 0 10h-2.5\"/></symbol><symbol id=\"cz-i-info\" viewBox=\"0 0 24 24\"><circle cx=\"12\" cy=\"12\" r=\"8.5\"/><path d=\"M12 11v5M12 8v.01\"/></symbol><symbol id=\"cz-i-upload\" viewBox=\"0 0 24 24\"><path d=\"M12 15.5V4.5M7.5 9 12 4.5 16.5 9\"/><path d=\"M4.5 15v3.5A1.5 1.5 0 0 0 6 20h12a1.5 1.5 0 0 0 1.5-1.5V15\"/></symbol><symbol id=\"cz-i-trash\" viewBox=\"0 0 24 24\"><path d=\"M4.5 7h15M9.5 7V4.5h5V7M6.5 7l1 13h9l1-13\"/></symbol><symbol id=\"cz-i-image\" viewBox=\"0 0 24 24\"><rect x=\"3.5\" y=\"5\" width=\"17\" height=\"14\" rx=\"2\"/><circle cx=\"9\" cy=\"10\" r=\"1.6\"/><path d=\"m5 17 4.5-4.5 3 3 2.5-2.5 4 4\"/></symbol><symbol id=\"cz-i-link\" viewBox=\"0 0 24 24\"><path d=\"M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1\"/><path d=\"M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1\"/></symbol><symbol id=\"cz-i-spark\" viewBox=\"0 0 24 24\"><path d=\"M11 3.5l1.9 5.1 5.1 1.9-5.1 1.9L11 17.5l-1.9-5.1L4 10.5l5.1-1.9z\"/><path d=\"M18.5 15.5v5M16 18h5\"/></symbol><symbol id=\"cz-i-tag\" viewBox=\"0 0 24 24\"><path d=\"M3.5 12V4h8l9 9-8 8z\"/><circle cx=\"7.8\" cy=\"8.2\" r=\"1.3\"/></symbol><symbol id=\"cz-i-topbar\" viewBox=\"0 0 24 24\"><rect x=\"3.5\" y=\"4.5\" width=\"17\" height=\"15\" rx=\"2\"/><path d=\"M3.5 9.5h17M6.5 7h4\"/></symbol><symbol id=\"cz-i-sidebar\" viewBox=\"0 0 24 24\"><rect x=\"3.5\" y=\"4.5\" width=\"17\" height=\"15\" rx=\"2\"/><path d=\"M5.5 4.5H9.5v15H5.5a2 2 0 0 1-2-2v-11a2 2 0 0 1 2-2z\" fill=\"currentColor\" fill-opacity=\".4\"/></symbol><symbol id=\"cz-i-nav\" viewBox=\"0 0 24 24\"><rect x=\"3.5\" y=\"4.5\" width=\"17\" height=\"15\" rx=\"2\"/><path d=\"M9.5 4.5v15M5.8 8.5h1.6M5.8 12h1.6M5.8 15.5h1.6\"/></symbol><symbol id=\"cz-i-palette\" viewBox=\"0 0 24 24\"><path d=\"M12 3.5a8.5 8.5 0 1 0 0 17c1 0 1.7-.8 1.7-1.7 0-.5-.2-.9-.5-1.2-.3-.3-.5-.7-.5-1.2 0-.9.8-1.7 1.7-1.7h2c2.3 0 4.1-1.8 4.1-4.1 0-4-3.8-7.1-8.5-7.1z\"/><circle cx=\"7.8\" cy=\"11\" r=\"1.1\"/><circle cx=\"10.5\" cy=\"7.6\" r=\"1.1\"/><circle cx=\"15\" cy=\"8\" r=\"1.1\"/></symbol><symbol id=\"cz-i-type\" viewBox=\"0 0 24 24\"><path d=\"M3.5 18.5 8 6h1.5L14 18.5M5.2 14h7.1\"/><path d=\"M20.5 18.5v-5a2.5 2.5 0 0 0-4.7-1.2M20.5 15.2c-3-.4-4.9.3-4.9 1.8 0 1.4 1.8 1.9 3.3 1.1\"/></symbol><symbol id=\"cz-i-cursor\" viewBox=\"0 0 24 24\"><path d=\"M6 3.5 18.5 12l-5.3 1.3 2.9 5.9-2.3 1.1-2.8-5.9L7 17.5z\"/></symbol><symbol id=\"cz-i-depth\" viewBox=\"0 0 24 24\"><rect x=\"8.5\" y=\"8.5\" width=\"12\" height=\"12\" rx=\"2\"/><path d=\"M15.5 5.5H6A2.5 2.5 0 0 0 3.5 8v9.5\"/></symbol><symbol id=\"cz-i-icons\" viewBox=\"0 0 24 24\"><rect x=\"4\" y=\"4\" width=\"6.5\" height=\"6.5\" rx=\"1.5\"/><circle cx=\"16.5\" cy=\"7.25\" r=\"3.25\"/><path d=\"M7.25 14l3.25 5.5H4z\"/><path d=\"M13.5 16.5h6M16.5 13.5v6\"/></symbol><symbol id=\"cz-i-moon\" viewBox=\"0 0 24 24\"><path d=\"M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5z\"/></symbol><symbol id=\"cz-i-lock\" viewBox=\"0 0 24 24\"><rect x=\"5\" y=\"10.5\" width=\"14\" height=\"10\" rx=\"2\"/><path d=\"M8 10.5V8a4 4 0 0 1 8 0v2.5\"/></symbol><symbol id=\"cz-i-eyeoff\" viewBox=\"0 0 24 24\"><path d=\"M3.5 3.5l17 17M10.6 10.6a2 2 0 0 0 2.8 2.8M9.9 5.7A9.5 9.5 0 0 1 12 5.5c6 0 9.5 6.5 9.5 6.5a15 15 0 0 1-3.1 3.8M6.4 6.9C4 8.6 2.5 12 2.5 12S6 18.5 12 18.5a9 9 0 0 0 4-1\"/></symbol></defs></svg>";

  // refreshTopbar() redraws the live header's background, centre content
  // and name from a fresh server render of this page. The header sits
  // outside #main-content, so boosted navigation never redraws it and a
  // saved change would otherwise only show after a full reload. Swapping
  // the server's own markup keeps link sanitising and image URLs in one
  // place (Topbar()).
  function swapFrom(doc) {
    ['topbar-bg', 'topbar-content'].forEach(function (id) {
      var fresh = doc.getElementById(id), live = document.getElementById(id);
      if (!fresh || !live) return;
      // Widgets inside (the moving background) are torn down and mounted
      // again, since boot.js only scans on page load and htmx swaps.
      if (Chronicle.destroyWidget) Array.prototype.forEach.call(live.querySelectorAll('[data-widget]'), Chronicle.destroyWidget);
      live.innerHTML = fresh.innerHTML;
      if (Chronicle.mountWidgets) Chronicle.mountWidgets(live);
    });
    // The header's word colour follows its background.
    var freshBar = doc.getElementById('app-topbar'), liveBar = document.getElementById('app-topbar');
    if (freshBar && liveBar) liveBar.classList.toggle('cz-hdr-light', freshBar.classList.contains('cz-hdr-light'));
    var name = doc.querySelector('[data-topbar-name]');
    document.querySelectorAll('[data-topbar-name]').forEach(function (el) { if (name) el.textContent = name.textContent; });
  }
  function fetchPage() {
    return fetch(window.location.href, { credentials: 'same-origin', headers: { 'Accept': 'text/html' } })
      .then(function (res) { return res.ok ? res.text() : Promise.reject(res.status); })
      .then(function (html) { return new DOMParser().parseFromString(html, 'text/html'); });
  }
  function refreshTopbar() {
    return fetchPage().then(swapFrom).catch(function () { /* the next full load shows it; the save itself succeeded */ });
  }
  Chronicle.refreshTopbar = refreshTopbar;

  // refreshSite() brings the whole page in line with a fresh save: the
  // campaign's own style blocks, the look's attributes on <html>, the
  // header, and the menu's logo and name.
  function refreshSite() {
    return fetchPage().then(function (doc) {
      var head = document.head;
      head.querySelectorAll('style[data-campaign-style]').forEach(function (el) { el.remove(); });
      doc.head.querySelectorAll('style[data-campaign-style]').forEach(function (el) { head.appendChild(document.importNode(el, true)); });
      var html = document.documentElement;
      Array.prototype.slice.call(html.attributes).forEach(function (a) { if (a.name.indexOf('data-cz-') === 0) html.removeAttribute(a.name); });
      Array.prototype.slice.call(doc.documentElement.attributes).forEach(function (a) { if (a.name.indexOf('data-cz-') === 0) html.setAttribute(a.name, a.value); });
      // The reduce switch may have changed: re-work data-motion and nav-rm.
      if (window.Chronicle && window.Chronicle.syncMotion) window.Chronicle.syncMotion();
      else html.classList.toggle('nav-rm', html.hasAttribute('data-cz-reduce'));
      swapFrom(doc);
      var brand = doc.querySelector('.nav-brand-link'), liveBrand = document.querySelector('.nav-brand-link');
      if (brand && liveBrand) liveBrand.innerHTML = brand.innerHTML;
      // The banner picture lives beside the link, not in it.
      var bg = doc.querySelector('.nav-brand-bg'), liveBg = document.querySelector('.nav-brand-bg');
      if (bg && liveBg) liveBg.innerHTML = bg.innerHTML;
    }).catch(function () { /* the next full load shows it; the save itself succeeded */ });
  }

  function mount(ROOT, STATE, CID, CSRF) {
    var alive = true;
    var listeners = [];
    function on(target, type, fn, opts) { target.addEventListener(type, fn, opts); listeners.push([target, type, fn, opts]); }

    /* ---------- Helpers ---------- */
    var $ = function(s, r){ return (r || ROOT).querySelector(s); };
    var $$ = function(s, r){ return Array.prototype.slice.call((r || ROOT).querySelectorAll(s)); };
    function esc(s) { return Chronicle.escapeHtml(s); }
    function IC(id, cls){ return '<svg class="i' + (cls ? ' ' + cls : '') + '" aria-hidden="true"><use href="#cz-' + id + '"/></svg>'; }
    function clone(o){ return JSON.parse(JSON.stringify(o)); }
    function same(a, b){ return JSON.stringify(a) === JSON.stringify(b); }
    function getP(o, path){ return path.split('.').reduce(function(x, k){ return x == null ? x : x[k]; }, o); }
    function setP(o, path, v){ var ks = path.split('.'), last = ks.pop(); ks.reduce(function(x, k){ return x[k]; }, o)[last] = v; }
    function clamp(v, a, b){ return Math.max(a, Math.min(b, v)); }
    var root = document.documentElement;
    // Less motion asked for by the device. The campaign's saved switch also
    // stills the page, but in here the draft's switch decides.
    var mqRM = window.matchMedia ? matchMedia('(prefers-reduced-motion: reduce)') : null;
    function reducedDevice(){ return !!(mqRM && mqRM.matches); }

    /* ---------- Colour ----------
       OKLab / OKLCH for mixing and taming, WCAG contrast for readability. */
    function hexToRgb(h){
      h = String(h).replace('#', '');
      if (h.length === 3) h = h.split('').map(function(c){ return c + c; }).join('');
      return [0, 2, 4].map(function(i){ return parseInt(h.slice(i, i + 2), 16) / 255; });
    }
    function rgbToHex(c){
      return '#' + c.map(function(v){ var n = Math.round(clamp(v, 0, 1) * 255); return (n < 16 ? '0' : '') + n.toString(16); }).join('');
    }
    function lin(c){ return c <= 0.04045 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4); }
    function delin(c){ return c <= 0.0031308 ? 12.92 * c : 1.055 * Math.pow(c, 1 / 2.4) - 0.055; }
    function luminance(hex){ var c = hexToRgb(hex).map(lin); return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2]; }
    function contrast(a, b){ var A = luminance(a), B = luminance(b); return (Math.max(A, B) + 0.05) / (Math.min(A, B) + 0.05); }
    function toLab(rgb){
      var r = lin(rgb[0]), g = lin(rgb[1]), b = lin(rgb[2]);
      var l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
      var m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
      var s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
      return [0.2104542553 * l + 0.7936177850 * m - 0.0040720468 * s, 1.9779984951 * l - 2.4285922050 * m + 0.4505937099 * s, 0.0259040371 * l + 0.7827717662 * m - 0.8086757660 * s];
    }
    function fromLab(lab){
      var l = Math.pow(lab[0] + 0.3963377774 * lab[1] + 0.2158037573 * lab[2], 3);
      var m = Math.pow(lab[0] - 0.1055613458 * lab[1] - 0.0638541728 * lab[2], 3);
      var s = Math.pow(lab[0] - 0.0894841775 * lab[1] - 1.2914855480 * lab[2], 3);
      return [delin(4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s), delin(-1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s), delin(-0.0041960863 * l - 0.7034186147 * m + 1.7076147010 * s)];
    }
    function oklch(hex){ var L = toLab(hexToRgb(hex)); return [L[0], Math.hypot(L[1], L[2]), (Math.atan2(L[2], L[1]) * 180 / Math.PI + 360) % 360]; }
    function lchRgb(L, C, h){ var r = h * Math.PI / 180; return fromLab([L, C * Math.cos(r), C * Math.sin(r)]); }
    function inGamut(c){ return c.every(function(v){ return v >= -0.0005 && v <= 1.0005; }); }
    // Keeps lightness and hue, gives up chroma until the colour exists in sRGB.
    function lchHex(L, C, h){
      var c = lchRgb(L, C, h);
      if (inGamut(c)) return rgbToHex(c);
      var lo = 0, hi = C;
      for (var i = 0; i < 24; i++){ var mid = (lo + hi) / 2; if (inGamut(lchRgb(L, mid, h))) lo = mid; else hi = mid; }
      return rgbToHex(lchRgb(L, lo, h));
    }
    function deltaE(a, b){ var A = toLab(hexToRgb(a)), B = toLab(hexToRgb(b)); return Math.hypot(A[0] - B[0], A[1] - B[1], A[2] - B[2]); }
    function mix(a, b, t){ var A = toLab(hexToRgb(a)), B = toLab(hexToRgb(b)); return rgbToHex(fromLab([A[0] + (B[0] - A[0]) * t, A[1] + (B[1] - A[1]) * t, A[2] + (B[2] - A[2]) * t])); }
    function rgbCh(hex){ return hexToRgb(hex).map(function(v){ return Math.round(v * 255); }).join(' '); }
    var INK = '#111827';
    // Moves a colour's lightness (never its hue) until text built on it reaches
    // the target contrast against every background given.
    function readable(hex, bgs, target, dir){
      function worst(h){ return Math.min.apply(null, bgs.map(function(b){ return contrast(h, b); })); }
      if (worst(hex) >= target) return { hex:hex, de:0 };
      var c = oklch(hex), L = c[0], step = dir === 'darker' ? -0.004 : 0.004, out = hex;
      for (var i = 0; i < 240; i++){
        L += step; if (L <= 0.02 || L >= 0.995) break;
        out = lchHex(L, c[1], c[2]);
        if (worst(out) >= target) break;
      }
      return { hex:out, de:deltaE(hex, out) };
    }
    // A colour used as a fill with words on it: white words when a small
    // deepening allows it, otherwise dark words on the colour as chosen.
    function fillFor(hex){
      if (contrast(hex, '#ffffff') >= 4.5) return { fill:hex, on:'#ffffff', de:0, flip:false };
      var dk = readable(hex, ['#ffffff'], 4.5, 'darker');
      if (dk.de <= 0.06) return { fill:dk.hex, on:'#ffffff', de:dk.de, flip:false };
      if (contrast(hex, INK) >= 4.5) return { fill:hex, on:INK, de:0, flip:true };
      var lt = readable(hex, [INK], 4.5, 'lighter');
      return lt.de < dk.de ? { fill:lt.hex, on:INK, de:lt.de, flip:true } : { fill:dk.hex, on:'#ffffff', de:dk.de, flip:false };
    }
    // No neon: lightness stays between 0.30 and 0.80, and bright colours lose
    // chroma first. Every preset already sits inside these limits.
    // Header backgrounds may go deeper than colours that carry words.
    function chromaCap(L){ return 0.25 - Math.max(0, L - 0.72) * 1.625; }
    function floorL(deep){ return deep ? 0.14 : 0.30; }
    function tame(hex, deep){
      var c = oklch(hex), L = clamp(c[0], floorL(deep), 0.80), C = Math.min(c[1], chromaCap(L));
      var out = (L === c[0] && C === c[1]) ? hex.toLowerCase() : lchHex(L, C, c[2]);
      return { hex:out, toned:deltaE(hex, out) > 0.02 };
    }
    // Mirrors colour.NearAmber, colour.OffState and colour.AccentTame.
    function hslOf(hex){
      var c = hexToRgb(hex), mx = Math.max(c[0], c[1], c[2]), mn = Math.min(c[0], c[1], c[2]), l = (mx + mn) / 2, d = mx - mn, h = 0, s = 0;
      if (d){
        s = d / (1 - Math.abs(2 * l - 1));
        h = mx === c[0] ? ((c[1] - c[2]) / d + 6) % 6 : mx === c[1] ? (c[2] - c[0]) / d + 2 : (c[0] - c[1]) / d + 4;
      }
      return { h:h * 60, s:s, l:l };
    }
    function nearAmber(hex){ var c = hslOf(hex); return c.h >= 22 && c.h <= 58 && c.s > 0.45 && c.l > 0.30; }
    function hueGap(a, b){ var d = Math.abs(a - b); return Math.min(d, 360 - d); }
    function offState(hex){
      var h = hslOf(hex).h, near;
      if (hueGap(h, 0) <= 12) near = ['#dc2626', '#f87171'];
      else if (hueGap(h, 142) <= 12) near = ['#16a34a', '#4ade80'];
      else return { hex:hex.toLowerCase(), moved:false };
      function apart(c){ return deltaE(c, near[0]) >= 0.10 && deltaE(c, near[1]) >= 0.10; }
      var out = hex.toLowerCase();
      if (apart(out)) return { hex:out, moved:false };
      var c = oklch(out);
      for (var f = 0.9; f >= 0; f -= 0.1){
        var cand = lchHex(c[0], c[1] * f, c[2]);
        if (apart(cand)) return { hex:cand, moved:cand !== out };
      }
      return { hex:lchHex(c[0], 0, c[2]), moved:true };
    }
    function accentTame(hex){
      var t = tame(hex, false), o = offState(t.hex);
      return { hex:o.hex, toned:t.toned || o.moved, moved:o.moved };
    }
    // The pages and paper each style kit is drawn on (mirrors czKits in
    // style_kits.go); Material reads against the chosen page tone.
    var KIT_PAGES = {
      sharp:{ page:['#fbfaf7', '#0e0e0e'], paper:['#fbfaf7', '#0e0e0e'] },
      ornate:{ page:['#f6efe2', '#1b1510'], paper:['#fbf5e8', '#241c15'] },
      flowing:{ page:['#f1f6f4', '#101918'], paper:['#fbfdfc', '#162221'] },
      lumen:{ page:['#f4f4fa', '#0c0e1c'], paper:['#ffffff', '#141830'] },
      sketchbook:{ page:['#f7f4ec', '#1d2220'], paper:['#fffdf6', '#252b28'] }
    };
    // What the pages will actually use for the campaign colour as words and
    // edges, in light and dark, when the kit's contrast check moves it.
    function kitAccent(d){
      var acc = d.colours.accent, kit = d.page && d.page.kit, K = KIT_PAGES[kit], out = { light:null, dark:null };
      if (!acc) return out;
      var lp = K ? [K.page[0], K.paper[0]] : [tones(d, 'light').bg, tones(d, 'light').card];
      var dp = K ? [K.page[1], K.paper[1]] : [tones(d, 'dark').bg, tones(d, 'dark').card];
      var l0 = mix(acc, '#000000', 0.12), n0 = mix(acc, '#ffffff', 0.45);
      var l1 = readable(l0, lp, 4.5, 'darker'), n1 = readable(n0, dp, 4.5, 'lighter');
      if (l1.de > 0.03) out.light = l1.hex;
      if (n1.de > 0.03) out.dark = n1.hex;
      return out;
    }
    function toneSpan(deep){ return 0.80 - (deep ? 0.16 : 0.36); }
    function fromPicker(h, t, deep){ var L = 0.80 - t / 100 * toneSpan(deep); return lchHex(L, Math.min(deep ? 0.14 : 0.19, chromaCap(L)), h); }
    function toPicker(hex, deep){ var c = oklch(hex); return { h:Math.round(c[2]) % 360, t:Math.round(clamp((0.80 - c[0]) / toneSpan(deep) * 100, 0, 100)) }; }

    // The menu keeps white words at 7:1 and its grey secondary words at 4.5:1
    // on any colour it is given, by moving the colour toward black. Mirrors
    // colour.MenuDark and colour.MenuTinted.
    function menuDark(hex){
      var out = String(hex).toLowerCase();
      for (var i = 0; i < 24 && (contrast(out, '#ffffff') < 7 || contrast(out, '#8b93a1') < 4.5); i++) out = mix(out, '#000000', 0.12);
      return out;
    }
    function menuTinted(accent){ return menuDark(mix(accent, '#0b0b12', 0.72)); }

    /* ---------- Data ---------- */
    var PRESETS = [['Indigo', '#6366f1'], ['Blue', '#3b82f6'], ['Cyan', '#06b6d4'], ['Emerald', '#10b981'], ['Amber', '#f59e0b'], ['Rose', '#f43f5e'], ['Purple', '#a855f7'], ['Orange', '#f97316']];
    // The campaign colour never sits in the Director's amber or beside the
    // state red and green, so its swatches leave those ranges out.
    var ACCENT_PRESETS = [['Indigo', '#6366f1'], ['Blue', '#3b82f6'], ['Sky', '#0ea5e9'], ['Cyan', '#06b6d4'], ['Teal', '#0d9488'], ['Emerald', '#10b981'], ['Purple', '#a855f7'], ['Pink', '#ec4899']];
    var HDR_COLOURS = [['Night', '#0f172a'], ['Deep blue', '#1e2a5a'], ['Slate', '#1f2937'], ['Umber', '#3b2a1c'], ['Pine', '#14352a'], ['Moss', '#2f4a2c'], ['Oxblood', '#4a1512'], ['Plum', '#3b1d5e']];
    var LOOK_COLOUR_NAMES = { '#9a4a26':'Sienna', '#8f2d2d':'Wax red', '#8a6a1f':'Ochre', '#5b6be0':'Moonlit blue', '#2563eb':'Blue', '#64748b':'Slate', '#2f7d4f':'Moss green', '#a16207':'Lantern', '#4d7c0f':'Fern', '#c2410c':'Ember', '#b91c1c':'Garnet', '#b45309':'Brass', '#0e7490':'Glacier', '#7c3aed':'Violet', '#a21caf':'Orchid', '#94651b':'Candle gold', '#0f766e':'Console teal', '#0369a1':'Signal blue' };
    function colourName(hex){
      if (!hex) return '';
      var h = hex.toLowerCase(), p = PRESETS.concat(ACCENT_PRESETS, HDR_COLOURS).filter(function(x){ return x[1] === h; })[0];
      return p ? p[0] : (LOOK_COLOUR_NAMES[h] || 'Your colour');
    }

    // Page tones, light and dark. Cool is Chronicle's own grey scale.
    var TONES = {
      cool:  { light:{ bg:'#f9fafb', card:'#ffffff', alt:'#f3f4f6', line:'#e5e7eb', line2:'#d1d5db', text:'#111827', body:'#374151', muted:'#6b7280' },
               dark: { bg:'#111827', card:'#1f2937', alt:'#273244', line:'#374151', line2:'#4b5563', text:'#f9fafb', body:'#d1d5db', muted:'#9ca3af' } },
      warm:  { light:{ bg:'#faf8f5', card:'#ffffff', alt:'#f4f0ea', line:'#e8e1d8', line2:'#d6cdc1', text:'#1c1917', body:'#44403c', muted:'#78716c' },
               dark: { bg:'#171311', card:'#231e1b', alt:'#2e2824', line:'#3d3530', line2:'#534943', text:'#faf7f2', body:'#d6d0c8', muted:'#a8a097' } },
      paper: { light:{ bg:'#f4eddd', card:'#fbf6ea', alt:'#ece2cc', line:'#dccfb3', line2:'#c9b995', text:'#2a2118', body:'#43372a', muted:'#75654f' },
               dark: { bg:'#1a1610', card:'#25201a', alt:'#2f2920', line:'#43392b', line2:'#5a4d3a', text:'#f5ecd9', body:'#dccfb8', muted:'#a89a80' } }
    };
    var HIGH = { light:{ body:'text', muted:'body', line2:1 }, dark:{ body:'text', muted:'body', line2:1 } };
    var SIDEBARS = {
      charcoal:{ bg:'#1a1c23', text:'#cbd5e1', text2:'#8b93a1', text3:'#6b7385' },
      ink:     { bg:'#0e1424', text:'#cdd5e3', text2:'#8a95aa', text3:'#66728a' }
    };

    var BODY_FONTS = [
      ['inter', 'Inter', "'Inter', system-ui, -apple-system, sans-serif", 'Clean sans'],
      ['sourcesans', 'Source Sans 3', "'Source Sans 3', 'Segoe UI', sans-serif", 'Friendly sans'],
      ['atkinson', 'Atkinson Hyperlegible', "'Atkinson Hyperlegible', Verdana, sans-serif", 'Easiest to read'],
      ['literata', 'Literata', "'Literata', Georgia, serif", 'Book serif'],
      ['sourceserif', 'Source Serif 4', "'Source Serif 4', Georgia, serif", 'Classic serif'],
      ['lora', 'Lora', "'Lora', Georgia, serif", 'Calligraphic serif'],
      ['alegreya', 'Alegreya', "'Alegreya', Georgia, serif", 'Storybook serif'],
      ['merriweather', 'Merriweather', "'Merriweather', Georgia, serif", 'Sturdy serif']
    ];
    // Heading faces: weight 400 where the face has no bolder cut, a size nudge
    // where a face runs small or large, and letter-spacing for capitals.
    var HEAD_FONTS = [
      ['same', 'Same as text', null, 'Matches the text', 650, 1, '-.01em'],
      ['cinzel', 'Cinzel', "'Cinzel', 'Trajan Pro', Georgia, serif", 'Carved capitals', 600, .9, '.02em'],
      ['marcellus', 'Marcellus', "'Marcellus', Georgia, serif", 'Flared Roman', 400, 1, '.01em'],
      ['imfell', 'IM Fell English', "'IM Fell English', Georgia, serif", 'Old print', 400, 1.06, '0'],
      ['cormorant', 'Cormorant Garamond', "'Cormorant Garamond', Garamond, Georgia, serif", 'Elegant', 600, 1.14, '0'],
      ['fraunces', 'Fraunces', "'Fraunces', Georgia, serif", 'Soft and warm', 600, 1, '-.01em'],
      ['playfair', 'Playfair Display', "'Playfair Display', Georgia, serif", 'High contrast', 600, 1, '0'],
      ['josefin', 'Josefin Sans', "'Josefin Sans', 'Century Gothic', sans-serif", 'Art deco', 600, 1.02, '.01em'],
      ['chakra', 'Chakra Petch', "'Chakra Petch', 'Segoe UI', sans-serif", 'Starship console', 600, 1, '0']
    ];
    function bodyFont(id){ return BODY_FONTS.filter(function(f){ return f[0] === id; })[0] || BODY_FONTS[0]; }
    function headFont(id){ return HEAD_FONTS.filter(function(f){ return f[0] === id; })[0] || HEAD_FONTS[0]; }
    var SCALES = { compact:[13, 'Compact'], standard:[14, 'Standard'], roomy:[15.5, 'Roomy'] };

    var NAV_STYLES = [
      ['ring', 'Living ring', 'moving', 'Two traces of light circle the page you are on, changing length and pace on long, slow cycles.'],
      ['comet', 'Comet', 'moving', 'One bright point with a fading tail rides the border, a lap every twelve seconds.'],
      ['breathe', 'Breathing', 'moving', 'A soft wash from the right deepens and eases every few seconds. The quietest moving style.'],
      ['tide', 'Tide', 'moving', 'A band of light passes over the row now and then, like a lamp swinging past.'],
      ['rail', 'Rail and tint', 'still', 'A lit bar on the left and a tint. The clearest at a glance.'],
      ['tab', 'Folder tab', 'still', 'The row takes the page colour and joins the page, like a folder tab.'],
      ['edge', 'Edge-lit', 'still', 'Two hairlines, bright at the left and fading to the right.'],
      ['icon', 'Solid icon', 'still', 'The icon fills in and the words turn white. Nothing else changes.']
    ];
    var STILL_OF = { ring:'rail', comet:'edge', breathe:'rail', tide:'rail' };
    // Classic's highlight, and what a campaign that saved no highlight shows.
    var DEFAULT_NAV = 'rail';
    function navName(id){ return NAV_STYLES.filter(function(s){ return s[0] === id; })[0][1]; }
    var BTN_STYLES = [
      ['lift', 'Lift', 'Rises to meet the pointer and settles when pressed. Rounded corners.'],
      ['press', 'Press', 'A tactile key: it sinks onto its base when pressed.'],
      ['glow', 'Glow', 'A pill that gathers a soft light around itself on hover.'],
      ['ink', 'Ink', 'Crisp square corners. Ink spreads from wherever you press.'],
      ['keystone', 'Keystone', 'Soft, raised and rounded. Presses deep with an inner shadow and lets go slowly.']
    ];
    var BTN_RADIUS = { lift:'8px', press:'6px', glow:'999px', ink:'3px', keystone:'12px' };
    var ELEVATION = {
      flat:     { name:'Flat', lift:0, rest:{ light:'none', dark:'none' }, hover:{ light:'0 0 0 1.5px rgb(ACC / .35)', dark:'0 0 0 1.5px rgb(ACC / .45)' } },
      standard: { name:'Standard', lift:2, rest:{ light:'0 1px 2px 0 rgb(0 0 0 / .05)', dark:'0 1px 2px 0 rgb(0 0 0 / .3)' }, hover:{ light:'0 6px 16px -4px rgb(0 0 0 / .12), 0 2px 6px -2px rgb(0 0 0 / .08)', dark:'0 8px 20px -6px rgb(0 0 0 / .5), 0 2px 6px -2px rgb(0 0 0 / .35)' } },
      dramatic: { name:'Dramatic', lift:4, rest:{ light:'0 2px 6px -1px rgb(0 0 0 / .10), 0 10px 22px -12px rgb(0 0 0 / .28)', dark:'0 2px 6px -1px rgb(0 0 0 / .4), 0 12px 26px -12px rgb(0 0 0 / .7)' }, hover:{ light:'0 22px 44px -14px rgb(0 0 0 / .38), 0 6px 14px -6px rgb(0 0 0 / .18)', dark:'0 24px 48px -14px rgb(0 0 0 / .85), 0 6px 14px -6px rgb(0 0 0 / .5)' } },
      // Ambient tints its shadows with the accent; keep in step with czElevation.
      ambient:  { name:'Ambient', lift:3, rest:{ light:'0 1px 2px rgb(16 24 40 / .05), 0 6px 18px -8px rgb(ACC / .28)', dark:'0 1px 2px rgb(0 0 0 / .4), 0 8px 20px -8px rgb(ACC / .32)' }, hover:{ light:'0 2px 4px rgb(16 24 40 / .06), 0 18px 36px -12px rgb(ACC / .42), 0 0 0 1px rgb(ACC / .12)', dark:'0 2px 4px rgb(0 0 0 / .45), 0 20px 40px -12px rgb(ACC / .5), 0 0 0 1px rgb(ACC / .2)' } }
    };
    var SPEEDS = {
      snappy:    { name:'Snappy', d:110, d2:170, ease:'cubic-bezier(.3,.9,.3,1)' },
      standard:  { name:'Standard', d:180, d2:260, ease:'cubic-bezier(.16,1,.3,1)' },
      leisurely: { name:'Leisurely', d:300, d2:440, ease:'cubic-bezier(.22,.8,.3,1)' }
    };
    var HDR_MODES = [['solid', 'Solid'], ['gradient', 'Gradient'], ['moving', 'Moving colour'], ['image', 'Image'], ['sky', 'Sky']];
    var HDR_HEIGHTS = [['slim', 'Slim'], ['tall', 'Tall']];
    // Corners of the menu and the choices that go with them.
    var CORNERS = [['plain', 'Logo and name', 'As today'], ['subtitle', 'Logo, name and a subtitle', 'A short line under the name'], ['banner', 'Banner picture', 'A picture behind the name']];
    var MENU_COLOURS = [['charcoal', 'Charcoal', 'Chronicle as it is today'], ['ink', 'Ink', 'A deep blue-black'], ['tinted', 'Tinted', 'A dark shade of your menus and links colour'], ['own', 'Your own colour', 'Kept dark enough to read']];
    var GLOWS = [['accent', 'Follow the accent colour', 'Changes with the look'], ['own', 'Its own colour', 'Pick any colour']];
    var HDR_DIRS = { r:['to right', 'Left to right'], br:['to bottom right', 'Diagonal'], b:['to bottom', 'Top to bottom'] };
    var SCRIMS = { light:[.32, 'Light'], medium:[.5, 'Medium'], strong:[.68, 'Strong'] };

    // A look sets every style setting at once: header background, menu
    // highlight, colours, type, buttons, depth and motion. It never touches the
    // brand, the header's widgets or the reduce-motion switch.
    var LOOKS = [
      { id:'classic', name:'Classic', blurb:'Chronicle as it ships',
        header:{ bg:'solid', solid:'page', from:'#0f172a', to:'#1e2a5a', dir:'r' }, nav:{ style:'rail', strength:'calm' },
        colours:{ accent:'#6366f1', s1:null, s2:null, sidebar:'charcoal', page:'cool', contrast:'standard' },
        type:{ body:'inter', heading:'same', scale:'standard' }, buttons:{ style:'lift' }, motion:{ elevation:'standard', speed:'standard' } },
      { id:'parchment', name:'Parchment', blurb:'Sepia ink on old paper',
        header:{ bg:'solid', solid:'#3b2a1c', from:'#3b2a1c', to:'#4a1512', dir:'r' }, nav:{ style:'tab', strength:'calm' },
        colours:{ accent:'#9a4a26', s1:'#8f2d2d', s2:'#8a6a1f', sidebar:'tinted', page:'paper', contrast:'standard' },
        type:{ body:'literata', heading:'imfell', scale:'roomy' }, buttons:{ style:'press' }, motion:{ elevation:'flat', speed:'leisurely' } },
      { id:'midnight', name:'Midnight', blurb:'Moonlight on deep blue',
        header:{ bg:'gradient', solid:'#0f172a', from:'#0f172a', to:'#1e2a5a', dir:'r' }, nav:{ style:'ring', strength:'calm' },
        colours:{ accent:'#5b6be0', s1:'#2563eb', s2:'#64748b', sidebar:'ink', page:'cool', contrast:'standard' },
        type:{ body:'inter', heading:'cormorant', scale:'standard' }, buttons:{ style:'glow' }, motion:{ elevation:'dramatic', speed:'standard' } },
      { id:'forest', name:'Forest', blurb:'Moss, bark and lantern light',
        header:{ bg:'gradient', solid:'#14352a', from:'#14352a', to:'#2f4a2c', dir:'r' }, nav:{ style:'breathe', strength:'calm' },
        colours:{ accent:'#2f7d4f', s1:'#a16207', s2:'#4d7c0f', sidebar:'tinted', page:'warm', contrast:'standard' },
        type:{ body:'sourceserif', heading:'marcellus', scale:'standard' }, buttons:{ style:'lift' }, motion:{ elevation:'standard', speed:'leisurely' } },
      { id:'ember', name:'Ember', blurb:'Forge-warm, glowing coals',
        header:{ bg:'gradient', solid:'#1f2937', from:'#1f2937', to:'#4a1512', dir:'br' }, nav:{ style:'comet', strength:'calm' },
        colours:{ accent:'#c2410c', s1:'#b91c1c', s2:'#b45309', sidebar:'charcoal', page:'warm', contrast:'standard' },
        type:{ body:'merriweather', heading:'cinzel', scale:'standard' }, buttons:{ style:'press' }, motion:{ elevation:'dramatic', speed:'snappy' } },
      { id:'frost', name:'Frost', blurb:'Crisp, cold and clear',
        header:{ bg:'solid', solid:'page', from:'#0f172a', to:'#1e2a5a', dir:'r' }, nav:{ style:'edge', strength:'calm' },
        colours:{ accent:'#0e7490', s1:'#2563eb', s2:'#64748b', sidebar:'ink', page:'cool', contrast:'high' },
        type:{ body:'sourcesans', heading:'josefin', scale:'standard' }, buttons:{ style:'ink' }, motion:{ elevation:'flat', speed:'snappy' } },
      { id:'arcane', name:'Arcane', blurb:'Violet runes, candle gold',
        header:{ bg:'gradient', solid:'#3b1d5e', from:'#0f172a', to:'#3b1d5e', dir:'r' }, nav:{ style:'tide', strength:'calm' },
        colours:{ accent:'#7c3aed', s1:'#a21caf', s2:'#94651b', sidebar:'tinted', page:'cool', contrast:'standard' },
        type:{ body:'lora', heading:'fraunces', scale:'standard' }, buttons:{ style:'glow' }, motion:{ elevation:'dramatic', speed:'leisurely' } },
      { id:'starship', name:'Starship', blurb:'Clean consoles, cool light',
        header:{ bg:'solid', solid:'#0f172a', from:'#0f172a', to:'#1f2937', dir:'r' }, nav:{ style:'rail', strength:'lively' },
        colours:{ accent:'#0f766e', s1:'#b45309', s2:'#0369a1', sidebar:'ink', page:'cool', contrast:'standard' },
        type:{ body:'atkinson', heading:'chakra', scale:'compact' }, buttons:{ style:'ink' }, motion:{ elevation:'standard', speed:'snappy' } }
    ];
    function look(id){ return LOOKS.filter(function(l){ return l.id === id; })[0]; }
    var LOOK_KEYS = ['header.bg', 'header.solid', 'header.from', 'header.to', 'header.dir', 'nav.style', 'nav.strength',
      'colours.accent', 'colours.s1', 'colours.s2', 'colours.sidebar', 'colours.page', 'colours.contrast',
      'type.body', 'type.heading', 'type.scale', 'buttons.style', 'motion.elevation', 'motion.speed'];

    // The header holds up to WIDGET_SLOTS of these, in the owner's order. The
    // "later" ones are shown as coming, never offered.
    var WIDGETS = {
      links:  { name:'Quick links', desc:'' },
      text:   { name:'A line of text', desc:'One line your table sees' },
      note:   { name:'Quick note', desc:'Jot a note without leaving the page' },
      search: { name:'Search box', desc:'A wide search box instead of the icon' },
      date:    { name:'In-world date', desc:'Today in your world, from the calendar' },
      weather: { name:'Weather', desc:'Today’s weather from the calendar' },
      moon:    { name:'Moon', desc:'Tonight’s moon phase' },
      era:     { name:'Era', desc:'The age your world is in, from the calendar' },
      session: { name:'Next game night', desc:'Counts down to the next game night' }
    };
    var WIDGET_ORDER = ['links', 'text', 'note', 'search', 'date', 'weather', 'moon', 'era', 'session'];
    // Sample text the preview shows for the data-backed widgets; the live
    // header reads the real calendar and sessions, and a widget with nothing
    // to show there simply does not appear.
    var WIDGET_SAMPLE = {
      date:    ['Date', '14 Frostfall 1203'],
      weather: ['Weather', 'Clear, 4°'],
      moon:    ['Moon', 'Selûne waxing crescent'],
      era:     ['Era', 'Age of Ash'],
      session: ['Next', 'Fri 7 pm']
    };
    // The sky header's calendar, and the still night it is drawn over (the
    // same colours as the real header's, topbarSkyNight).
    var SKY = { calendarId:ROOT.getAttribute('data-sky-calendar') || '' };
    var SKY_NIGHT = 'linear-gradient(to bottom, #04061a, #141d45 65%, #2a3768)';
    var WIDGET_SLOTS = 4;

    var SECTIONS = [
      { id:'brand', name:'Brand', icon:'i-tag', desc:'Your campaign’s name, logo, welcome message and backdrop. Looks never change these.' },
      { id:'header', name:'Header', icon:'i-topbar', desc:'The bar across the top of every page: its background and the widgets in it.' },
      { id:'sidebar', name:'Sidebar', icon:'i-sidebar', desc:'The menu down the left of every page: its colour, what fills its top-left corner, and the glow that shows when it is hidden.' },
      { id:'nav', name:'Navigation', icon:'i-nav', desc:'How the menu shows the page you are on.' },
      { id:'colours', name:'Colours', icon:'i-palette', desc:'Three colours, each named for what it paints, and the tones behind them.' },
      { id:'type', name:'Type', icon:'i-type', desc:'The fonts for text and headings, and how large everything reads.' },
      { id:'buttons', name:'Buttons', icon:'i-cursor', desc:'The shape of buttons and how they move when you point at them and press.' },
      { id:'icons', name:'Icons', icon:'i-icons', desc:'Chronicle shows few icons. Bring more back for this campaign here.' },
      { id:'motion', name:'Motion and depth', icon:'i-depth', desc:'How far cards lift, how quickly things move, and a calmer option for everyone.' },
      { id:'page', name:'Pages', icon:'i-scroll', desc:'How every page in the campaign draws its sections. Workshops like this one keep their own look.' },
      { id:'hover', name:'Hover cards', icon:'i-note', desc:'The card that opens when someone points at a linked page, a rule word or an event on a time line. One look for the whole campaign.' },
      { id:'sheet', name:'Character sheets', icon:'i-journal', desc:'How character sheets look for everyone in this campaign.' },
      { id:'email', name:'Emails', icon:'i-mail', desc:'How the campaign’s emails look: game night invites, reminders, date polls and campaign invites. One layout for everyone who gets them.' }
    ];
    // The rooms group the sections; the tabs are rooms. A room opens on its
    // first section and shows the example page that fits it. People has no
    // section of its own: it lists the parts others may pick.
    var ROOMS = [
      ['frame', 'Site frame', 'i-sidebar', ['brand', 'header', 'sidebar', 'nav'], 'dash', 'The parts around every page.'],
      ['style', 'Colours and type', 'i-palette', ['colours', 'type', 'buttons', 'icons', 'motion'], 'dash', 'Colour, fonts, buttons and depth. Click a part, or pick one below.'],
      ['pages', 'Pages and sheets', 'i-scroll', ['page', 'hover', 'sheet', 'email'], 'city', 'A page, a hover card, a character sheet and the campaign’s emails.'],
      ['people', 'People', 'i-users', [], 'city', 'Everything others may change for themselves, in one list.']
    ];
    // The parts a person can pick for themselves, with the section that holds each.
    var SHARE_SECS = ['sheet', 'page', 'hover'];
    var ROOM_OF = {};
    ROOMS.forEach(function(r){ r[3].forEach(function(s){ ROOM_OF[s] = r[0]; }); });
    // A section or room name in the address opens that room and section. The old
    // "access" section now lives in People.
    function hashTarget(h){
      h = String(h || '').replace(/^#/, '');
      if (h === 'access') return { room:'people', sec:null };
      if (ROOM_OF[h]) return { room:ROOM_OF[h], sec:h };
      for (var i = 0; i < ROOMS.length; i++) if (ROOMS[i][0] === h) return { room:h, sec:null };
      return null;
    }
    // Same ids as the server's LookParts: who may change each part for themselves.
    // The DM Screen never offers Everyone; the server refuses it too.
    var ACCESS_LEVELS = [['owner', 'Only me'], ['codm', 'Me and co-' + gm() + 's'], ['everyone', 'Everyone']];
    var ACCESS_PARTS = [['sheet', 'Character sheet', ['owner', 'codm', 'everyone']], ['page', 'Pages', ['owner', 'codm', 'everyone']], ['hover', 'Hover cards', ['owner', 'codm', 'everyone']], ['dmscreen', gm() + ' Screen', ['owner', 'codm']]];
    // The defaults the server uses while the owner has set nothing.
    var ACCESS_DEFAULT = { sheet:'everyone', page:'owner', hover:'owner', dmscreen:'codm' };
    // One tap sets every row; each part is then still adjustable on its own.
    var QUICK = [
      ['locked', 'Locked', 'Only you change anything.', { sheet:'owner', page:'owner', hover:'owner', dmscreen:'owner' }],
      ['table', 'Table', 'Players pick their sheet. Co-' + gm() + 's also pick pages and the ' + gm() + ' Screen.', { sheet:'everyone', page:'codm', hover:'owner', dmscreen:'codm' }],
      ['open', 'Open', 'Everyone picks sheets, pages and hover cards. Co-' + gm() + 's pick the ' + gm() + ' Screen.', { sheet:'everyone', page:'everyone', hover:'everyone', dmscreen:'codm' }]
    ];
    var VIEW_AS = [['owner', 'Owner'], ['codm', 'Co-' + gm()], ['player', 'Player']];
    // Same rule as the server: a co-DM is a member the owner gave DM access;
    // anyone else, a plain Scribe included, picks only what Everyone may.
    function mayPickAs(role, setting){
      if (role === 'owner') return false;
      return setting === 'everyone' || (setting === 'codm' && role === 'codm');
    }
    // Same ids as the server's AppearanceSheetStyles, in that order.
    var SHEET_STYLES = [['modern', 'Modern'], ['parchment', 'Parchment'], ['ledger', 'Ledger'], ['journal', 'Field journal'], ['vellum', 'Vellum'], ['night', 'Night'],
      ['deck', 'Card deck'], ['pencil', 'Pencil'], ['starship', 'Starship'], ['neon', 'Neon terminal'], ['runes', 'Rune slate'], ['brass', 'Brass gauges']];
    // Same ids as the server's AppearanceCraftArts, in that order.
    var CRAFT_ARTS = [['painted', 'Dark painted'], ['lifelike', 'Lifelike'], ['illustrated', 'Illustrated']];
    // Same ids as the server's AppearancePageLooks, in that order. Annals is
    // the Material page look in the UI standard, so the owner sees that name.
    var PAGE_LOOKS = [['standard', 'Standard'], ['annals', 'Material']];
    // Same ids as the server's AppearanceStyleKits, in that order.
    var ENTRANCES = [['grow', 'Grow'], ['bloom', 'Bloom'], ['unfold', 'Unfold'], ['drop', 'Drop']];
    var STYLE_KITS = [['material', 'Material'], ['sharp', 'Sharp'], ['ornate', 'Ornate'], ['flowing', 'Flowing'], ['lumen', 'Lumen'], ['sketchbook', 'Sketchbook']];
    var SEC_KEYS = {
      brand:['brand.name', 'brand.logo', 'brand.welcome', 'brand.backdrop'],
      header:['header.bg', 'header.height', 'header.solid', 'header.from', 'header.to', 'header.dir', 'header.image', 'header.scrim', 'header.widgets', 'header.links', 'header.text'],
      sidebar:['colours.sidebar', 'sidebar.own', 'sidebar.corner', 'sidebar.subtitle', 'sidebar.banner', 'sidebar.glow', 'sidebar.glowColour'],
      nav:['nav.style', 'nav.strength', 'nav.pageName'],
      colours:['colours.accent', 'colours.s1', 'colours.s2', 'colours.page', 'colours.contrast'],
      type:['type.body', 'type.heading', 'type.scale'],
      buttons:['buttons.style'],
      icons:['icons.amount', 'icons.colour'],
      motion:['motion.elevation', 'motion.speed', 'motion.reduceAll', 'motion.entrance', 'motion.sheen', 'motion.cascade', 'motion.spark'],
      page:['page.look', 'page.kit', 'page.dmKit', 'access.page', 'access.dmscreen'],
      hover:['hover.look', 'hover.timelinePopup', 'access.hover'],
      sheet:['sheet.style', 'sheet.craftArt', 'builder.look', 'access.sheet'],
      email:['email.layout']
    };

    /* ---------- Sample pictures, painted once so the page needs no files ---------- */
    function rng(seed){ return function(){ seed |= 0; seed = seed + 0x6D2B79F5 | 0; var t = Math.imul(seed ^ seed >>> 15, 1 | seed); t = t + Math.imul(t ^ t >>> 7, 61 | t) ^ t; return ((t ^ t >>> 14) >>> 0) / 4294967296; }; }
    function ridge(x, w, h, base, amp, rough, fill, r){
      x.beginPath(); x.moveTo(0, h);
      var y = base;
      for (var i = 0; i <= w; i += 6){ y = clamp(y + (r() - 0.5) * rough, base - amp, base + amp); x.lineTo(i, y); }
      x.lineTo(w, h); x.closePath(); x.fillStyle = fill; x.fill();
    }
    function paintDusk(){
      var c = document.createElement('canvas'); c.width = 1200; c.height = 420;
      var x = c.getContext('2d'), r = rng(7), i;
      var g = x.createLinearGradient(0, 0, 0, 420);
      g.addColorStop(0, '#1b1230'); g.addColorStop(0.42, '#4a2344'); g.addColorStop(0.72, '#b24a37'); g.addColorStop(1, '#f2a35c');
      x.fillStyle = g; x.fillRect(0, 0, 1200, 420);
      var s = x.createRadialGradient(780, 300, 10, 780, 300, 210);
      s.addColorStop(0, 'rgba(255,214,150,.95)'); s.addColorStop(0.25, 'rgba(255,170,100,.5)'); s.addColorStop(1, 'rgba(255,140,80,0)');
      x.fillStyle = s; x.fillRect(0, 0, 1200, 420);
      ridge(x, 1200, 420, 282, 55, 16, '#6e3446', r); ridge(x, 1200, 420, 318, 40, 14, '#4a2336', r); ridge(x, 1200, 420, 350, 26, 10, '#2c1526', r);
      x.fillStyle = '#170b16';
      for (var bx = 150; bx < 1050;){
        var bw = 18 + r() * 42, bh = 26 + r() * 70, top = 420 - 38 - bh;
        x.fillRect(bx, top, bw, bh + 38);
        if (r() > 0.7){ x.beginPath(); x.moveTo(bx, top); x.lineTo(bx + bw / 2, top - 22 - r() * 26); x.lineTo(bx + bw, top); x.fill(); }
        bx += bw + 2 + r() * 10;
      }
      x.fillRect(0, 382, 1200, 38);
      for (i = 0; i < 70; i++){ x.fillStyle = 'rgba(255,190,120,' + (0.35 + r() * 0.5).toFixed(2) + ')'; x.fillRect(160 + r() * 880, 330 + r() * 50, 2, 3); }
      for (i = 0; i < 90; i++){ x.fillStyle = 'rgba(255,220,190,' + (r() * 0.35).toFixed(2) + ')'; x.beginPath(); x.arc(r() * 1200, r() * 300, r() * 1.6, 0, 7); x.fill(); }
      return c.toDataURL('image/jpeg', 0.86);
    }
    var IMG = { dusk:'' };
    // Pictures are stored names; PICS maps each to a URL the page can show.
    var PICS = STATE.pictures || {};
    function imgURL(v){ return v && v !== 'none' ? (PICS[v] || '') : ''; }

    /* ---------- State ----------
       saved is what everyone sees; draft is what the preview shows. Save copies
       the draft over saved, Discard copies saved back over the draft. */
    function applyLook(d, id){
      var L = look(id);
      LOOK_KEYS.forEach(function(k){ setP(d, k, clone(getP(L, k))); });
      d.look = id;
      return d;
    }
    // Rows the header's quick links editor always offers; empty ones are
    // dropped on save.
    var LINK_ROWS = 4;
    // The page asks for a short welcome; one saved longer before keeps its room.
    // Matches the server's limit for the one stored welcome message.
    function welcomeMax(){ return 500; }
    function fromServer(d){
      d = clone(d);
      ['logo', 'backdrop'].forEach(function(k){ if (!d.brand[k]) d.brand[k] = 'none'; });
      if (!d.header.image) d.header.image = 'none';
      if (!d.sidebar.banner) d.sidebar.banner = 'none';
      if (!d.hover) d.hover = { look:'paper' };
      if (!d.sheet) d.sheet = { style:'modern' };
      if (!d.sheet.craftArt) d.sheet.craftArt = 'painted';
      d.access = Object.assign({}, ACCESS_DEFAULT, d.access || {});
      if (!d.page) d.page = { look:'', kit:'material' };
      if (!d.page.kit) d.page.kit = 'material';
      if (!d.page.dmKit) d.page.dmKit = 'same';
      if (!d.motion.entrance) d.motion.entrance = 'grow';
      d.icons = Object.assign({ amount:'few', colour:'ink' }, d.icons || {});
      if (!d.hover.timelinePopup) d.hover.timelinePopup = 'classic';
      if (!d.email || !d.email.layout) d.email = { layout:'note' };
      if (!d.builder || !d.builder.look) d.builder = { look:'plain' };
      d.header.links = (d.header.links || []).map(function(l){ return { label:l.label || '', url:l.url || '', icon:l.icon || '' }; });
      while (d.header.links.length < LINK_ROWS) d.header.links.push({ label:'', url:'', icon:'' });
      return d;
    }
    var CAMPAIGN = STATE.campaign || 'Your campaign';
    var saved = fromServer(STATE.draft);
    var BASE = clone(saved);
    var draft = clone(saved);
    // Inside Customize's frame the draft is the frame's one draft: the look
    // starts from its "look" section and every change goes back into it, and
    // the frame's save bar saves it (customize_shell.js).
    var SHELL = ROOT.closest('[data-widget="customize-shell"]');
    var shellSent = 'null';
    function shellDraft(){
      if (Chronicle.customizeDraft) return Chronicle.customizeDraft();
      try { return JSON.parse(SHELL.getAttribute('data-draft') || '{}') || {}; } catch (e) { return {}; }
    }
    function shellSet(v){
      if (Chronicle.customizeSet) Chronicle.customizeSet('look', v);
      else (Chronicle._customizeQueue = Chronicle._customizeQueue || []).push(['look', v]);
    }
    if (SHELL){
      var held = shellDraft().look;
      if (held && held.draft) draft = fromServer(held.draft);
    }
    var memo = {};          // custom colours picked during this visit, per swatch group
    var undoDraft = null;   // what Discard threw away, for its Undo
    var uploaded = {};      // picture names stored during this visit, not yet known to be in use
    // panel: the settings panel is out; looks: it shows the starting looks instead
    // of a part's settings; held: the example shows what is saved.
    var ui = { room:'frame', section:'brand', last:{}, viewAs:'owner', zoom:'site', page:'dash', ptheme:null, pageAuto:true, panel:false, looks:false, held:false };

    // Colours compare without regard to case, as the server's own check of a
    // saved look does, so a colour stored as #9A4A26 still reads as the look's
    // #9a4a26 and the row does not call a saved starter look Custom.
    function sameLook(a, b){ return same(a, b) || (typeof a === 'string' && typeof b === 'string' && a.toLowerCase() === b.toLowerCase()); }
    function matchesLook(d, id){ var L = look(id); return LOOK_KEYS.every(function(k){ return sameLook(getP(d, k), getP(L, k)); }); }
    function currentLook(d){
      if (matchesLook(d, d.look)) return d.look;
      var m = LOOKS.filter(function(l){ return matchesLook(d, l.id); })[0];
      return m ? m.id : null;
    }
    function lookChanges(d){ var L = look(d.look); return LOOK_KEYS.filter(function(k){ return !sameLook(getP(d, k), getP(L, k)); }).length; }
    function changedSections(){ return SECTIONS.filter(function(s){ return SEC_KEYS[s.id].some(function(k){ return !same(getP(draft, k), getP(saved, k)); }); }).map(function(s){ return s.id; }); }
    // Reset puts a section back: style settings to the look you started from,
    // your own words, pictures and widgets to what is saved.
    function resetTarget(sec){
      var t = {};
      SEC_KEYS[sec].forEach(function(k){ t[k] = LOOK_KEYS.indexOf(k) >= 0 ? clone(getP(look(draft.look), k)) : clone(getP(saved, k)); });
      return t;
    }
    function sectionAtTarget(sec){ var t = resetTarget(sec); return Object.keys(t).every(function(k){ return same(getP(draft, k), t[k]); }); }

    /* ---------- From draft to preview tokens ---------- */
    function pageTheme(){ return root.classList.contains('dark') ? 'dark' : 'light'; }
    function previewTheme(){ return ui.ptheme || pageTheme(); }
    function tones(d, theme){
      var T = clone(TONES[d.colours.page][theme]);
      // Same steps as the server's tones(): nearer the heading ink, still apart.
      if (d.colours.contrast === 'high'){ T.muted = mix(T.muted, T.body, 0.5); T.body = mix(T.body, T.text, 0.45); T.line = T.line2; T.line2 = mix(T.line2, T.text, 0.3); }
      return T;
    }
    // The menu: Charcoal, Ink, a dark shade of the accent, or the owner's own
    // colour. Tinted and own colours are darkened until white words keep 7:1,
    // the same rule the real menu applies (colour.MenuDark).
    function sidebarTone(d){
      var mode = d.colours.sidebar, s = clone(mode === 'ink' ? SIDEBARS.ink : SIDEBARS.charcoal);
      if (mode === 'tinted') s.bg = menuTinted(d.colours.accent);
      else if (mode === 'own') s.bg = menuDark(d.sidebar.own);
      if (d.colours.contrast === 'high'){ s.text = mix(s.text, '#ffffff', 0.55); s.text2 = mix(s.text2, '#ffffff', 0.4); s.text3 = mix(s.text3, '#ffffff', 0.35); }
      return s;
    }
    // The header picks light or dark words from its own background.
    function headerLook(d, T){
      var h = d.header, mode = h.bg;
      function col(c){ return c === 'page' ? T.card : c; }
      function words(cols){
        var w = Math.min.apply(null, cols.map(function(c){ return contrast(c, '#ffffff'); }));
        var k = Math.min.apply(null, cols.map(function(c){ return contrast(c, T.text); }));
        return w >= k;
      }
      var bg, light, rep = 'none';
      if (mode === 'solid'){ bg = col(h.solid); light = words([bg]); }
      else if (mode === 'image'){ bg = '#0b0f1a'; light = true; }
      else if (mode === 'sky'){ bg = SKY_NIGHT; light = true; }
      else {
        var a = col(h.from), b = col(h.to);
        bg = 'linear-gradient(' + HDR_DIRS[h.dir][0] + ', ' + a + ', ' + b + ')';
        light = words([a, b]);
        if (mode === 'moving') rep = 'repeating-linear-gradient(' + (h.dir === 'b' ? '180deg' : '90deg') + ', ' + a + ' 0%, ' + b + ' 16.6667%, ' + a + ' 33.3333%)';
      }
      return light
        ? { bg:bg, rep:rep, text:'#f9fafb', text2:'#c9d1dd', chip:'rgb(255 255 255 / .07)', line:'rgb(255 255 255 / .13)' }
        : { bg:bg, rep:rep, text:T.text, text2:T.muted, chip:T.alt, line:T.line };
    }
    function derive(d, theme){
      var T = tones(d, theme), sb = sidebarTone(d), dir = theme === 'dark' ? 'lighter' : 'darker';
      var acc = d.colours.accent, s1 = d.colours.s1 || acc, s2 = d.colours.s2 || acc;
      var f = fillFor(acc), f1 = fillFor(s1);
      var link = readable(acc, [T.bg, T.card], 4.5, dir).hex;
      // The server's ink for Headers and events, on the same three fills.
      var s1t = readable(s1, [T.bg, T.card, T.alt], 4.5, dir).hex;
      // Tags stand for new tags, which wear Tags and marks; painted exactly
      // as a real chip is (chip_ink.js), with the words for this theme.
      var chip = window.ChronicleChip ? window.ChronicleChip.ink(s2) : { light:s2, dark:s2 };
      var accL = mix(acc, '#ffffff', 0.45);
      var sbAcc = readable(mix(acc, '#ffffff', 0.3), [sb.bg], 4.5, 'lighter').hex;
      var B = bodyFont(d.type.body), H = headFont(d.type.heading), fs = SCALES[d.type.scale][0];
      var same_ = H[0] === 'same', hz = same_ ? 1 : H[5];
      var E = ELEVATION[d.motion.elevation], S = SPEEDS[d.motion.speed], lively = d.nav.strength === 'lively';
      var hd = headerLook(d, T);
      return {
        '--p-bg':T.bg, '--p-card':T.card, '--p-alt':T.alt, '--p-line':T.line, '--p-line2':T.line2, '--p-text':T.text, '--p-body':T.body, '--p-muted':T.muted,
        '--p-accent':acc, '--p-accent-rgb':rgbCh(acc), '--p-accent-l-rgb':rgbCh(accL), '--p-link':link,
        '--p-fill':f.fill, '--p-fill-rgb':rgbCh(f.fill), '--p-on-fill':f.on, '--p-fill-deep':mix(f.fill, '#000000', 0.3),
        '--p-s1-rgb':rgbCh(s1), '--p-s1-fill':f1.fill, '--p-s1-text':s1t,
        '--p-s2-rgb':rgbCh(s2), '--p-tag-bg':s2.toLowerCase() + '22', '--p-tag-ink':theme === 'dark' ? chip.dark : chip.light,
        '--p-sb':sb.bg, '--p-sb-text':sb.text, '--p-sb-text-2':sb.text2, '--p-sb-text-3':sb.text3, '--p-sb-hi':'#ffffff', '--p-sb-line':'rgb(255 255 255 / .07)', '--p-sb-accent':sbAcc,
        '--p-font':B[2], '--p-font-h':same_ ? B[2] : H[2], '--p-hw':same_ ? '700' : String(H[4]), '--p-hw-b':same_ ? '700' : String(H[4]), '--p-hls':H[6],
        '--p-fs':fs + 'px', '--p-h1':(fs * 1.8 * hz).toFixed(2) + 'px', '--p-h2':(fs * 1.38 * hz).toFixed(2) + 'px', '--p-h3':(fs * 1.16 * hz).toFixed(2) + 'px',
        '--p-elev-rest':E.rest[theme].replace(/ACC/g, rgbCh(acc)), '--p-elev-hover':E.hover[theme].replace(/ACC/g, rgbCh(acc)), '--p-lift':E.lift + 'px',
        '--p-dur':S.d + 'ms', '--p-dur2':S.d2 + 'ms', '--p-ease':S.ease, '--p-shadow-rgb':theme === 'dark' ? '0 0 0' : '15 23 42',
        '--p-br':BTN_RADIUS[d.buttons.style],
        '--p-tint-a':lively ? '.26' : '.15', '--p-rail-w':lively ? '3px' : '2px', '--p-edge-w':lively ? '2px' : '1px', '--p-trace-a':lively ? '1' : '.85', '--p-band-a':lively ? '.28' : '.16',
        '--p-breath':lively ? '3.2s' : '5s', '--p-tide':lively ? '6s' : '9s',
        '--p-hdr-bg':hd.bg, '--p-hdr-rep':hd.rep, '--p-hdr-text':hd.text, '--p-hdr-text-2':hd.text2, '--p-hdr-chip':hd.chip, '--p-hdr-line':hd.line,
        '--p-scrim':String(SCRIMS[d.header.scrim][0])
      };
    }
    // Quiet notes for the Colours section, measured on light pages, where a
    // colour has to work hardest as words.
    function guardNote(which, d){
      var T = tones(d, 'light'), hex = d.colours[which], parts = [];
      if (!hex) return '';
      var f = fillFor(hex), name = colourName(hex);
      if (which === 'accent'){
        var link = readable(hex, [T.bg, T.card], 4.5, 'darker');
        if (f.flip) parts.push('buttons on it use dark words');
        else if (f.de > 0.03) parts.push('buttons use a slightly deeper shade');
        if (link.de > 0.03) parts.push('links use a deeper shade on light pages');
      } else if (which === 's1'){
        // Tags and marks needs no note: a tag chip shades its own words.
        var t1 = readable(hex, [T.bg, T.card, T.alt], 4.5, 'darker');
        if (f.flip) parts.push('event dots on it use dark marks');
        else if (f.de > 0.03) parts.push('event dots use a slightly deeper shade');
        if (t1.de > 0.03) parts.push('event words use a deeper shade');
      }
      if (!parts.length) return '';
      var list = parts.length === 1 ? parts[0] : parts.slice(0, -1).join(', ') + ' and ' + parts[parts.length - 1];
      return 'To keep words readable on ' + (name === 'Your colour' ? 'your colour' : name) + ', ' + list + '.';
    }

    /* ---------- Building the controls ---------- */
    // Swatch groups: which setting each writes, its list, and its extra option.
    var GROUPS = {
      accent:{ k:'colours.accent', list:ACCENT_PRESETS, label:'Menus and links' },
      s1:    { k:'colours.s1', list:PRESETS, follow:true, label:'Headers and events' },
      s2:    { k:'colours.s2', list:PRESETS, follow:true, label:'Tags and marks' },
      hsolid:{ k:'header.solid', list:HDR_COLOURS, page:true, label:'Header colour', deep:true },
      hfrom: { k:'header.from', list:HDR_COLOURS, label:'Gradient start', deep:true },
      hto:   { k:'header.to', list:HDR_COLOURS, label:'Gradient end', deep:true },
      sbown: { k:'sidebar.own', list:HDR_COLOURS, label:'Menu colour', deep:true },
      glow:  { k:'sidebar.glowColour', list:PRESETS, label:'Glow colour' }
    };
    function inList(g, v){ return GROUPS[g].list.some(function(x){ return x[1] === v; }); }
    function fld(id, label, sub, body){
      return '<div class="fld"><div class="lab" id="' + id + '-l">' + esc(label) + (sub ? '<small>' + esc(sub) + '</small>' : '') + '</div><div class="ctl">' + body + '</div></div>';
    }
    // A campaign colour's row: named for what it paints, with one line on
    // where it shows, the swatches beside it and a hairline between rows.
    function crow(id, label, line, body){
      return '<div class="fld crow"><div class="lab" id="' + id + '-l">' + esc(label) + '<small>' + esc(line) + '</small></div><div class="ctl">' + body + '</div></div>';
    }
    // A choice shown as words, each with a small sample of what it looks like
    // when `kind` names one (SMP below): the options become little cards.
    function opts(name, k, labelledby, items, kind){
      var withSmp = !!(kind && SMP[kind]);
      return '<div class="opts' + (withSmp ? ' smp-opts' : '') + '" role="radiogroup" aria-labelledby="' + labelledby + '">' + items.map(function(it){
        return '<label class="opt"' + (it[4] ? ' data-hc="' + it[4] + '"' : '') + '><input type="radio" name="' + name + '" value="' + it[0] + '" data-k="' + k + '"' + (it[3] ? ' disabled' : '') + '><span>' +
          (withSmp ? SMP[kind](it[0], it) : '') + (it[2] ? '<i class="chip" style="--c:' + it[2] + '"></i>' : '') +
          '<b class="ot">' + esc(it[1]) + '</b>' + (it[5] ? '<em class="soon">' + esc(it[5]) + '</em>' : '') + '</span></label>';
      }).join('') + '</div>';
    }
    // Samples for the choices that are words. Each is a few shapes: the part
    // of the site the choice changes, drawn the way that choice draws it. They
    // wear the draft's own colours and type (class pv) where the choice leaves
    // those alone, and fixed ones where the choice is the colour.
    function sm(cls, inner, style){ return '<i class="smp pv ' + cls + '"' + (style ? ' style="' + style + '"' : '') + ' aria-hidden="true">' + (inner || '') + '</i>'; }
    function easePath(ease){
      var m = /cubic-bezier\(([^)]+)\)/.exec(ease), v = m ? m[1].split(',').map(parseFloat) : [.2, .8, .2, 1];
      return '<svg class="smp-curve" viewBox="0 0 32 20" aria-hidden="true"><path d="M2 18 C ' + (2 + v[0] * 28).toFixed(1) + ' ' + (18 - v[1] * 16).toFixed(1) + ', ' + (2 + v[2] * 28).toFixed(1) + ' ' + (18 - v[3] * 16).toFixed(1) + ', 30 2"/></svg>';
    }
    // Light-page paper and ink of each sheet style, for its sample card.
    var SHEET_SMP = {
      modern:['#ffffff', '#111827', '#6366f1'], parchment:['#f1e4c3', '#4a3520', '#8f2d2d'], ledger:['#f4f1e6', '#1f2d24', '#2f7d4f'], journal:['#ece3cf', '#3b2f1f', '#9a4a26'],
      vellum:['#f7efdc', '#33281a', '#8a6a1f'], night:['#141830', '#e8e6f5', '#facc15'], deck:['#fdf8ee', '#7f1d1d', '#b45309'], pencil:['#f7f7f4', '#4b5563', '#6b7280'],
      starship:['#0b1624', '#9ee6ff', '#22d3ee'], neon:['#0a0a12', '#7cff9f', '#ff4fd8'], runes:['#2a2e36', '#d6d3c8', '#94a3b8'], brass:['#2b2118', '#e9c987', '#b7791f']
    };
    var SMP = {
      hbar:function(v){
        var h = { solid:'#1f2937', gradient:'linear-gradient(90deg, #0f172a, #3b1d5e)', moving:'repeating-linear-gradient(90deg, #0f172a 0 10px, #3b1d5e 10px 20px)', image:'var(--smp-dusk) center / cover', sky:SKY_NIGHT }[v];
        return sm('smp-page', '<b class="smp-h" style="background:' + h + '"></b><b class="smp-l"></b><b class="smp-l s"></b>');
      },
      hdir:function(v){
        return sm('smp-page', '<b class="smp-h t" style="background:linear-gradient(' + HDR_DIRS[v][0] + ', #0f172a, #3b1d5e)"></b>');
      },
      hscrim:function(v){
        return sm('smp-page', '<b class="smp-h t" style="background:var(--smp-dusk) center / cover"><b class="smp-sc" style="opacity:' + SCRIMS[v][0] + '"></b></b>');
      },
      hheight:function(v){ return sm('smp-page', '<b class="smp-h" style="background:#1f2937;height:' + (v === 'tall' ? 15 : 7) + 'px"></b><b class="smp-l"></b>'); },
      corner:function(v){
        var bn = v === 'banner';
        return sm('smp-sb', '<b class="smp-cn' + (bn ? ' b' : '') + '">' + (bn ? '' : '<b class="smp-lg"></b>') + '<b class="smp-nm"></b>' + (v === 'subtitle' ? '<b class="smp-su"></b>' : '') + '</b><b class="smp-l"></b><b class="smp-l"></b>');
      },
      glow:function(v){ return sm('smp-sb smp-glow', '<b class="smp-gl" style="--g:' + (v === 'own' ? '#ec4899' : 'var(--p-accent)') + '"></b>'); },
      strength:function(v){ return sm('smp-sb', '<b class="smp-row ' + v + '"><b class="smp-rail"></b></b><b class="smp-l"></b>'); },
      pagename:function(v){ return sm('smp-sb', '<b class="smp-row on"><b class="smp-nm"></b>' + (v === 'row' ? '<b class="smp-pn"></b>' : '') + '</b><b class="smp-l"></b>'); },
      contrast:function(v){ return sm('smp-aa', 'Aa<small>small print</small>', v === 'high' ? '--ink:var(--p-text);--ink2:var(--p-body)' : '--ink:var(--p-body);--ink2:var(--p-muted)'); },
      scale:function(v){ return sm('smp-aa', 'Aa', 'font-size:' + (SCALES[v][0] * 1.25).toFixed(1) + 'px'); },
      iconAmount:function(v){
        var ic = '<b class="smp-ic"></b>';
        return sm('smp-page', '<b class="smp-r">' + (v === 'few' ? '' : ic) + '<b class="smp-l"></b></b><b class="smp-r"><b class="smp-btn">' + (v === 'all' ? ic : '') + '</b></b>');
      },
      speed:function(v){ return sm('smp-curvebox', easePath(SPEEDS[v].ease) + '<small>' + SPEEDS[v].d + ' ms</small>'); },
      pageLook:function(v){
        return v === 'annals' ? sm('smp-page smp-mat', '<b class="smp-hd"></b><b class="smp-rule"></b><b class="smp-r"><b class="smp-l"></b></b><b class="smp-r"><b class="smp-l s"></b></b>')
          : sm('smp-page smp-std', '<b class="smp-card"><b class="smp-hd"></b><b class="smp-l"></b><b class="smp-l s"></b></b>');
      },
      kit:function(v){
        if (v === 'same') return sm('smp-same', 'As pages');
        var K = KIT_PAGES[v], page = K ? K.page[0] : '#f9fafb', paper = K ? K.paper[0] : '#ffffff';
        return '<i class="smp pv smp-kit" data-kit="' + v + '" style="--kp:' + page + ';--kq:' + paper + '" aria-hidden="true"><b class="smp-kc"><b class="smp-kh">Aa</b><b class="smp-l"></b></b></i>';
      },
      entrance:function(v){ return sm('smp-ent smp-ent-' + v, '<b class="smp-eb"></b>'); },
      sheet:function(v){
        var c = SHEET_SMP[v] || SHEET_SMP.modern;
        return '<i class="smp smp-sheet" style="--sp:' + c[0] + ';--si:' + c[1] + ';--sa:' + c[2] + '" aria-hidden="true"><b class="smp-sh">Aa</b><b class="smp-sl"></b><b class="smp-sl s"></b></i>';
      },
      craft:function(v){ return '<i class="smp smp-craft smp-craft-' + v + '" aria-hidden="true"><b></b><b></b><b></b></i>'; },
      builder:function(v){ return '<i class="smp smp-bld smp-bld-' + v + '" aria-hidden="true"><b class="smp-bt"></b><b class="smp-l"></b><b class="smp-l s"></b></i>'; },
      tone:function(){ return ''; },
      menu:function(){ return ''; },
      access:function(v){ return '<i class="smp smp-acc" aria-hidden="true">' + IC({ owner:'i-lock', codm:'i-mask', everyone:'i-users' }[v]) + '</i>'; }
    };
    // The two Icons choices. Ids match the server's AppearanceIconAmounts and
    // AppearanceIconColours, in that order.
    var ICON_AMOUNTS = [['few', 'Few'], ['names', 'Beside names'], ['all', 'Everywhere']];
    // Each colour choice shows what it draws: Category shows three of the
    // category colours the example uses.
    var ICON_COLOURS = [['ink', 'Ink', ['ink']], ['accent', 'Accent', ['acc']], ['category', 'Category', ['#f87171', '#fbbf24', '#a78bfa']]];
    function iconColourOpts(){
      return '<div class="opts" role="radiogroup" aria-labelledby="i-colour-l">' + ICON_COLOURS.map(function(c){
        return '<label class="opt"><input type="radio" name="i-colour" value="' + c[0] + '" data-k="icons.colour"><span><i class="dots" aria-hidden="true">' + c[2].map(function(d){
          return d === 'ink' ? '<i class="dotc ink"></i>' : d === 'acc' ? '<i class="dotc acc"></i>' : '<i class="dotc" style="--c:' + d + '"></i>';
        }).join('') + '</i>' + esc(c[1]) + '</span></label>';
      }).join('') + '</div>';
    }
    function swatches(g, labelledby){
      var G = GROUPS[g], name = 'sw-' + g, h = '<div class="sws" role="radiogroup" aria-labelledby="' + labelledby + '" data-swg="' + g + '">';
      if (G.follow) h += '<label class="sw" data-hc="sw:' + g + ':follow"><input type="radio" name="' + name + '" value="__follow" data-k="' + G.k + '" data-g="' + g + '" aria-label="Same as menus and links"><span class="sw-follow">' + IC('i-link') + '</span></label>';
      if (G.page) h += '<label class="sw page" data-hc="sw:' + g + ':page"><input type="radio" name="' + name + '" value="page" data-k="' + G.k + '" data-g="' + g + '" aria-label="Match the page"><span class="sw-page"></span></label>';
      G.list.forEach(function(p){
        h += '<label class="sw" data-hc="sw:' + g + ':' + p[1] + '"><input type="radio" name="' + name + '" value="' + p[1] + '" data-k="' + G.k + '" data-g="' + g + '" aria-label="' + esc(p[0]) + '"><span style="--c:' + p[1] + '"></span></label>';
      });
      h += '<label class="sw sw-cus" data-hc="sw:' + g + ':custom" hidden><input type="radio" name="' + name + '" value="__custom" data-k="' + G.k + '" data-g="' + g + '" aria-label="Your own colour"><span></span></label>';
      h += '<button type="button" class="sw-add" data-pick="' + g + '" aria-haspopup="dialog" aria-expanded="false" aria-label="Choose your own colour for ' + esc(G.label) + '">' + IC('i-plus') + '</button>';
      h += '<span class="sw-name" id="' + g + '-name"></span>';
      if (g === 'accent') h += '<span class="sw-adj" id="accent-adj" hidden><span class="sw-adj-l">Pages use</span><i class="chip" id="accent-adj-l"></i><i class="chip" id="accent-adj-d"></i></span>';
      h += '</div>';
      if (g === 'accent' || g === 's1' || g === 's2') h += '<p class="note" id="' + g + '-note" hidden><svg class="i" aria-hidden="true"><use href="#cz-i-info"/></svg><span></span></p>';
      return h;
    }
    var HL = '<span class="hl" aria-hidden="true"><span class="hl-tint"></span><span class="hl-rail"></span><span class="hl-wash"></span><span class="hl-band"></span><span class="hl-edge"></span>' +
      ['t', 'r', 'b', 'l'].map(function(s){ return '<span class="hl-trk ' + s + '"><i class="a"></i><i class="b"></i></span>'; }).join('') + '</span>';
    function tilesNav(kind){
      return NAV_STYLES.filter(function(s){ return s[2] === kind; }).map(function(s){
        return '<label class="tile nav-tile" data-hc="nav:' + s[0] + '"><input type="radio" name="t-nav" value="' + s[0] + '" data-k="nav.style"><span class="tb">' +
          '<span class="nt-s pv" data-nav="' + s[0] + '" data-own="' + s[0] + '" aria-hidden="true"><span class="s-row on" style="--c:#f87171"><span class="ic">' + IC('i-mappin') + '</span><span class="lb">Cities</span><span class="pn">Emberfall</span>' + HL + '</span></span>' +
          '<span class="tn">' + esc(s[1]) + '<span class="tck">' + IC('i-check') + '</span></span>' + (s[0] === DEFAULT_NAV ? '<span class="tbadge">Default</span>' : '') + '</span></label>';
      }).join('');
    }
    function tilesBody(){
      return BODY_FONTS.map(function(f){
        return '<label class="tile ft"><input type="radio" name="t-body" value="' + f[0] + '" data-k="type.body"><span class="tb"><span class="tck">' + IC('i-check') + '</span>' +
          '<span class="ft-aa" style="font-family:' + esc(f[2]) + '" aria-hidden="true">Aa</span><span class="tn" style="font-family:' + esc(f[2]) + '">' + esc(f[1]) + '</span><span class="tk">' + esc(f[3]) + '</span></span></label>';
      }).join('');
    }
    function tilesHead(){
      return HEAD_FONTS.map(function(f){
        return '<label class="tile ft' + (f[0] === 'same' ? ' wide' : '') + '"><input type="radio" name="t-head" value="' + f[0] + '" data-k="type.heading"><span class="tb"><span class="tck">' + IC('i-check') + '</span>' +
          '<span class="ft-aa"' + (f[2] ? ' style="font-family:' + esc(f[2]) + ';font-weight:' + f[4] + '"' : ' data-samefont') + ' aria-hidden="true">Aa</span><span class="tn"' + (f[2] ? ' style="font-family:' + esc(f[2]) + ';font-weight:' + f[4] + '"' : ' data-samefont') + '>' + esc(f[1]) + '</span><span class="tk">' + esc(f[3]) + '</span></span></label>';
      }).join('');
    }
    function tilesBtn(){
      return BTN_STYLES.map(function(b){
        return '<label class="tile btn-tile" data-hc="btn:' + b[0] + '"><input type="radio" name="t-btn" value="' + b[0] + '" data-k="buttons.style"><span class="tb">' +
          '<span class="bt-s pv" data-btn="' + b[0] + '" data-own-br="' + b[0] + '" aria-hidden="true"><span class="pbtn pri"><span class="f">Save page</span></span></span>' +
          '<span class="tn">' + esc(b[1]) + '<span class="tck">' + IC('i-check') + '</span></span><span class="tk">' + esc(b[2]) + '</span></span></label>';
      }).join('');
    }
    // Each tile is a real hover card (hovercard.js markup, paper.css looks),
    // so what the owner picks is exactly what readers see.
    var HOVER_LOOKS = [
      ['paper', 'Paper', 'A page from the book. Stays paper in dark mode.'],
      ['plain', 'Plain', 'Your site’s own colours and fonts, light and dark.'],
      ['night', 'Night', 'The book’s dark page, with gold.'],
      ['compact', 'Compact', 'Just the name and a line or two.']
    ];
    function tilesHover(){
      var hc = window.Chronicle && Chronicle.hovercard;
      var sample = hc ? hc.html({ kind:'Condition', title:'Grabbed', text:'A grabbed creature’s speed is 0. The grabber can move the grabbed creature with them when they move.', foot:CAMPAIGN }) : '';
      return HOVER_LOOKS.map(function(h){
        return '<label class="tile hc-tile"><input type="radio" name="t-hover" value="' + h[0] + '" data-k="hover.look"><span class="tb">' +
          (sample ? '<span class="hc-sample" aria-hidden="true"><span class="chc" data-look="' + h[0] + '"><span class="chc__in">' + sample + '</span></span></span>' : '') +
          '<span class="tn">' + esc(h[1]) + '<span class="tck">' + IC('i-check') + '</span></span><span class="tk">' + esc(h[2]) + '</span></span></label>';
      }).join('');
    }
    // Same ids as the server's AppearanceTimelinePopups. Each tile holds a
    // stretch of time line with its popup held open over a bead, drawn by the
    // real hover card, so what the owner picks is what readers see. The
    // classic card takes the hover card look chosen above (syncControls).
    var TL_POPUPS = [
      ['classic', 'Classic card', 'A small card with an edge and a shadow, in your hover card look.'],
      ['corner', 'Fading corner', 'No box. An edge in the corner nearest the event, fading away, over a soft background.']
    ];
    function tilesTlPop(){
      var hc = window.Chronicle && Chronicle.hovercard;
      var sample = hc ? hc.html({ kind:'Battle', title:'The Siege of Emberfall', facts:[['Date', 'Thaw 9, 1388']] }) : '';
      return TL_POPUPS.map(function(p){
        return '<label class="tile tlp-tile"><input type="radio" name="t-tlpop" value="' + p[0] + '" data-k="hover.timelinePopup"><span class="tb">' +
          (sample ? '<span class="tlp-sample tlp-' + p[0] + '" aria-hidden="true"><span class="tlp-line"></span><span class="tlp-bead"></span>' +
            '<span class="chc chc--show" data-look="' + (p[0] === 'corner' ? 'corner' : 'paper') + '"><i class="chc__stem"></i><span class="chc__in">' + sample + '</span></span></span>' : '') +
          '<span class="tn">' + esc(p[1]) + '<span class="tck">' + IC('i-check') + '</span></span><span class="tk">' + esc(p[2]) + '</span></span></label>';
      }).join('');
    }
    // Same ids as the server's AppearanceBuilderLooks, in that order. The
    // dataset name is what the builder's data-skin takes.
    var BUILDER_LOOKS = [['plain', 'Plain'], ['paper', 'Paper'], ['ornate', 'Ornate']];
    // Same ids as the server's AppearanceEmailLayouts, in that order. Each tile
    // holds a small game night invite drawn the way that layout draws it, in
    // the draft's colour (syncControls), so what the owner picks is what
    // players get.
    var EMAIL_LAYOUTS = [
      ['note', 'Note', 'Just text in a narrow column, with the answers as links. The quietest.'],
      ['poster', 'Poster', 'Dark, with a band of your colour across the top and the name in large type.'],
      ['ticket', 'Ticket', 'The date on a stub in your colour, beside the name and square buttons.'],
      ['chat', 'Chat', 'Reads like a message from the person who sent it, with reply chips.']
    ];
    function emailSample(id){
      var ans = '<span class="em-a on">Going</span><span class="em-a">Maybe</span><span class="em-a">Can’t make it</span>';
      if (id === 'poster') return '<span class="em em-poster"><span class="em-art"></span><span class="em-c">' + esc(CAMPAIGN) + '</span><span class="em-h">The Ferryman’s Toll</span><span class="em-l">Friday 7 November, 7pm</span><span class="em-as">' + ans + '</span></span>';
      if (id === 'ticket') return '<span class="em em-ticket"><span class="em-stub"><b>FRI</b><i>7</i><b>NOV</b></span><span class="em-in"><span class="em-c">' + esc(CAMPAIGN) + '</span><span class="em-h">The Ferryman’s Toll</span><span class="em-as">' + ans + '</span></span></span>';
      if (id === 'chat') return '<span class="em em-chat"><span class="em-who"><span class="em-av">K</span>Kara, your ' + gm() + '</span><span class="em-bub">Friday 7 November, 7pm. Can you make it?<span class="em-card">The Ferryman’s Toll</span></span><span class="em-as">' + ans + '</span></span>';
      return '<span class="em em-note"><span class="em-c">' + esc(CAMPAIGN) + '</span><span class="em-h">The Ferryman’s Toll</span><span class="em-l">Friday 7 November, 7pm. Can you make it?</span><span class="em-as">' + ans + '</span></span>';
    }
    function tilesEmail(){
      return EMAIL_LAYOUTS.map(function(l){
        return '<label class="tile em-tile"><input type="radio" name="t-email" value="' + l[0] + '" data-k="email.layout"><span class="tb">' +
          '<span class="em-sample" aria-hidden="true">' + emailSample(l[0]) + '</span>' +
          '<span class="tn">' + esc(l[1]) + '<span class="tck">' + IC('i-check') + '</span></span><span class="tk">' + esc(l[2]) + '</span></span></label>';
      }).join('');
    }
    // The email's colour: the draft's accent when it reads on white at 4.5:1,
    // otherwise the fallback, as internal/email's linkAccent decides.
    function emailAccent(hex){ return /^#[0-9a-f]{6}$/i.test(hex || '') && contrast(hex, '#ffffff') >= 4.5 ? hex : '#4f46e5'; }
    function tilesElev(){
      return Object.keys(ELEVATION).map(function(id){
        var E = ELEVATION[id], k = { flat:'Cards sit on the page, with an outline on hover.', standard:'A soft shadow; cards lift a little on hover.', dramatic:'Deep shadows; cards rise clearly off the page.', ambient:'Shadows tinted with your accent and a faint light from the top corner.' }[id];
        return '<label class="tile el"><input type="radio" name="t-elev" value="' + id + '" data-k="motion.elevation"><span class="tb">' +
          '<span class="el-s pv" aria-hidden="true"><i data-elev-sample="' + id + '"></i></span><span class="tn">' + E.name + '<span class="tck">' + IC('i-check') + '</span></span><span class="tk">' + k + '</span></span></label>';
      }).join('');
    }
    function imgSlot(k, thumbCls, upLabel, hint){
      var id = k.replace('.', '-');
      return '<div class="img-row"><span class="thumb' + (thumbCls ? ' ' + thumbCls : '') + '" id="' + id + '-t" role="img" aria-label="Current picture"></span>' +
        '<button type="button" class="czb czb-s czb-sm" data-up="' + k + '">' + IC('i-upload') + esc(upLabel) + '</button>' +
        '<button type="button" class="czb czb-g czb-sm" data-rm="' + k + '">' + IC('i-trash') + 'Remove</button></div>' +
        '<p class="hint">' + hint + '</p><p class="err" id="' + id + '-e" role="alert" hidden></p>';
    }
    // Charcoal and Ink are fixed colours; Tinted and the owner's own are
    // painted into their chips as the draft changes (syncControls).
    function menuColourOpts(){
      return opts('sb-col', 'colours.sidebar', 'sb-col-l', MENU_COLOURS.map(function(c){
        return [c[0], c[1], c[0] === 'charcoal' ? SIDEBARS.charcoal.bg : c[0] === 'ink' ? SIDEBARS.ink.bg : '#2a2e3a', null, 'menu:' + c[0]];
      }), 'menu');
    }
    function panelBody(id){
      if (id === 'brand') return (
        fld('b-name', 'Name', 'Up to 40 characters',
          '<input class="inp" id="b-name" type="text" maxlength="40" data-k="brand.name" placeholder="' + esc(CAMPAIGN) + '" aria-labelledby="b-name-l" aria-describedby="b-name-h">' +
          '<div class="row-h"><span class="hint" id="b-name-h">Shown at the top of the menu. Leave it empty to use the campaign’s name.</span><span class="cnt" id="b-name-c"></span></div>') +
        fld('brand-logo', 'Logo', 'Square works best', imgSlot('brand.logo', 'sq', 'Upload', 'Up to 1 MB. Without a logo, the menu shows your first letter on your menus and links colour.')) +
        fld('b-welcome', 'Welcome message', 'Up to 500 characters',
          '<textarea class="inp" id="b-welcome" rows="3" maxlength="' + welcomeMax() + '" data-k="brand.welcome" aria-labelledby="b-welcome-l" aria-describedby="b-welcome-h"></textarea>' +
          '<div class="row-h"><span class="hint" id="b-welcome-h">Shown over the backdrop at the top of the campaign home.</span><span class="cnt" id="b-welcome-c"></span></div>') +
        fld('brand-backdrop', 'Backdrop', 'Behind the welcome', imgSlot('brand.backdrop', '', 'Upload', 'A soft shade keeps the welcome message readable over any picture. Up to 4 MB.')));
      if (id === 'header') return (
        fld('h-bg', 'Background', null,
          opts('h-bg', 'header.bg', 'h-bg-l', HDR_MODES.map(function(m){ return [m[0], m[1]]; }), 'hbar') +
          '<div class="ctl" id="h-solid"><span class="hint" id="h-solid-l">Colour</span>' + swatches('hsolid', 'h-solid-l') + '</div>' +
          '<div class="ctl" id="h-grad"><span class="hint" id="h-from-l">From</span>' + swatches('hfrom', 'h-from-l') + '<span class="hint" id="h-to-l">To</span>' + swatches('hto', 'h-to-l') +
            '<span class="hint" id="h-dir-l">Direction</span>' + opts('h-dir', 'header.dir', 'h-dir-l', Object.keys(HDR_DIRS).map(function(k){ return [k, HDR_DIRS[k][1]]; }), 'hdir') +
            '<p class="hint" id="h-anim-h">The two colours drift slowly from side to side. They slow to a stop when nobody is using the page, and hold still for anyone who asks for less motion.</p></div>' +
          '<div class="ctl" id="h-img">' + imgSlot('header.image', '', 'Replace', 'Still or animated, 1.5 MB at most. The shade keeps the header’s words readable.') +
            '<span class="hint" id="h-scrim-l">Shade</span>' + opts('h-scrim', 'header.scrim', 'h-scrim-l', Object.keys(SCRIMS).map(function(k){ return [k, SCRIMS[k][1]]; }), 'hscrim') + '</div>' +
          '<div class="ctl" id="h-sky"><p class="hint">The animated sky from your calendar, the same one that sits over the month. It follows the world’s date, time of day and weather by itself, so there is nothing to set. Slow devices get the basic sky.</p>' +
            (SKY.calendarId ? '' : '<p class="note"><svg class="i" aria-hidden="true"><use href="#cz-i-info"/></svg><span>Your campaign has no calendar yet, so the header shows a still night sky until it has one.</span></p>') + '</div>' +
          '<p class="hint">Words and buttons switch to white on dark backgrounds and pictures by themselves.</p>') +
        fld('h-height', 'Height', 'How tall the bar is', opts('h-height', 'header.height', 'h-height-l', HDR_HEIGHTS, 'hheight') +
          '<p class="hint">Slim is today’s bar. Tall gives pictures and moving colour more room.</p>') +
        fld('h-w', 'Widgets', 'Up to ' + WIDGET_SLOTS, '<p class="hint" id="w-full" aria-live="polite"></p><div class="wl" id="wl" aria-labelledby="h-w-l"></div>' +
          '<p class="hint">On a phone the bar shows the first widget and a +N button that opens the rest.</p>' +
          '<p class="hint">The date, weather and moon widgets only ever show today in your world, never days ahead, and stay out of the bar when your calendar has nothing for today.</p>'));
      if (id === 'sidebar') return (
        fld('sb-col', 'Colour', 'The menu stays dark', menuColourOpts() +
          '<div class="ctl" id="sb-own"><span class="hint" id="sb-own-l">Your colour</span>' + swatches('sbown', 'sb-own-l') + '<p class="note" id="sb-own-note" hidden><svg class="i" aria-hidden="true"><use href="#cz-i-info"/></svg><span></span></p></div>' +
          '<p class="hint">The words in the menu pick their own shade. A whole look from the top of the page sets this too; changing it here makes the look Custom.</p>') +
        fld('sb-corner', 'Top-left corner', 'Above the menu', opts('sb-corner', 'sidebar.corner', 'sb-corner-l', CORNERS.map(function(c){ return [c[0], c[1]]; }), 'corner') +
          '<div class="ctl" id="sb-sub-wrap"><label class="hint" for="sb-sub">Subtitle</label><input class="inp" id="sb-sub" type="text" maxlength="40" data-k="sidebar.subtitle" placeholder="The Drowned Crown, session 23" aria-describedby="sb-sub-c">' +
            '<div class="row-h"><span class="hint">One short line under the name. Up to 40 characters.</span><span class="cnt" id="sb-sub-c"></span></div></div>' +
          '<div class="ctl" id="sb-bnr-wrap">' + imgSlot('sidebar.banner', '', 'Upload', 'A picture behind the name, up to 1.5 MB. A soft shade keeps the name readable.') + '</div>' +
          '<p class="hint">Clicking the corner still goes to the dashboard. When the menu peeks out, only the logo shows.</p>') +
        fld('sb-glow', 'Peek glow', 'When the menu is hidden', opts('sb-glow', 'sidebar.glow', 'sb-glow-l', GLOWS.map(function(g){ return [g[0], g[1]]; }), 'glow') +
          '<div class="ctl" id="sb-glow-own"><span class="hint" id="sb-glowc-l">Glow colour</span>' + swatches('glow', 'sb-glowc-l') + '</div>' +
          '<div class="glow-demo" aria-hidden="true"><i id="sb-glow-bar"></i><span>The light that grows when you rest the pointer on the left edge</span></div>' +
          '<p class="hint">Hide the menu with the arrow at its foot, then rest the pointer on the window’s left edge to see it.</p>'));
      if (id === 'nav') return (
        fld('n-style', 'Highlight', 'On the page you are on',
          '<div role="radiogroup" aria-labelledby="n-style-l" class="ctl"><p class="grp-l">Moving</p><div class="tiles two">' + tilesNav('moving') + '</div>' +
          '<p class="grp-l">Still</p><div class="tiles two">' + tilesNav('still') + '</div></div>' +
          '<p class="hint">Moving styles play in the preview; the samples here play when you point at them.</p>') +
        fld('n-str', 'Strength', null, opts('n-str', 'nav.strength', 'n-str-l', [['calm', 'Calm'], ['lively', 'Lively']], 'strength') +
          '<p class="hint">Calm is slower and softer. Lively is brighter and a little quicker.</p>') +
        fld('n-pn', 'Page name', null, opts('n-pn', 'nav.pageName', 'n-pn-l', [['hidden', 'Hidden'], ['row', 'In the row']], 'pagename') +
          '<p class="hint">Shows the page you are on beside its menu entry, like Emberfall beside Cities.</p>') +
        fld('n-edit', 'Menu items', null, '<button type="button" class="lnk" id="n-edit">' + IC('i-pencil') + 'Edit the menu’s items</button>' +
          '<p class="hint">Reorder, pin, hide and group them with the pencil beside your campaign’s name at the top of the menu.</p>') +
        '<p class="note"><svg class="i" aria-hidden="true"><use href="#cz-i-info"/></svg><span>Members who ask their device for less motion always see the matching still style.</span></p>');
      if (id === 'colours') return (
        '<div class="crows">' +
        crow('accent', GROUPS.accent.label, 'The menu highlight, links, buttons, anything selected', swatches('accent', 'accent-l')) +
        crow('s1', GROUPS.s1.label, 'Page title rules, and calendar events without their own colour', swatches('s1', 's1-l')) +
        crow('s2', GROUPS.s2.label, 'Tags without a colour of their own, timeline marks', swatches('s2', 's2-l')) +
        '</div>' +
        fld('c-page', 'Page tone', null, opts('c-page', 'colours.page', 'c-page-l', [['cool', 'Cool', '#eef0f4'], ['warm', 'Warm', '#f1ebe3'], ['paper', 'Paper', '#eadfc6']], 'tone')) +
        fld('c-con', 'Text contrast', null, opts('c-con', 'colours.contrast', 'c-con-l', [['standard', 'Standard'], ['high', 'High']], 'contrast') +
          '<p class="hint">High makes body text and small print darker, and borders firmer.</p>') +
        '<p class="hint">Every colour keeps its words readable: Chronicle deepens or lightens a shade where words sit on it, and says so here. On dark pages and in the menu, links always use a lighter shade.</p>');
      if (id === 'type') return (
        fld('t-body', 'Text', 'For reading', '<div class="tiles two" role="radiogroup" aria-labelledby="t-body-l">' + tilesBody() + '</div>') +
        fld('t-head', 'Headings', 'Titles and names', '<div class="tiles two" role="radiogroup" aria-labelledby="t-head-l">' + tilesHead() + '</div>') +
        fld('t-scale', 'Size', null, opts('t-scale', 'type.scale', 't-scale-l', Object.keys(SCALES).map(function(k){ return [k, SCALES[k][1]]; }), 'scale') +
          '<p class="hint">Compact fits more on a screen. Roomy is easier on tired eyes. Headings grow with the text.</p>'));
      if (id === 'buttons') return (
        fld('b-style', 'Style', 'Shape and motion', '<div class="tiles two" role="radiogroup" aria-labelledby="b-style-l">' + tilesBtn() + '</div>' +
          '<p class="hint">Point at a sample and press it. The buttons in the preview use your choice.</p>'));
      if (id === 'icons') return (
        fld('i-amount', 'How many icons', null, opts('i-amount', 'icons.amount', 'i-amount-l', ICON_AMOUNTS, 'iconAmount') +
          '<p class="hint">Few is how Chronicle looks today. Beside names adds each category’s icon in front of a page’s name. Everywhere also keeps the icon on buttons and menu rows that have a word.</p>') +
        fld('i-colour', 'Icon colour', null, iconColourOpts() +
          '<p class="hint">One choice colours every icon that stands for a category.</p>'));
      if (id === 'motion') return (
        fld('m-elev', 'Elevation', 'How far cards lift', '<div class="tiles rows" role="radiogroup" aria-labelledby="m-elev-l">' + tilesElev() + '</div>') +
        fld('m-speed', 'Motion', 'How quickly things move', opts('m-speed', 'motion.speed', 'm-speed-l', Object.keys(SPEEDS).map(function(k){ return [k, SPEEDS[k].name]; }), 'speed') +
          '<p class="hint">Point at the cards and buttons in the preview to feel it.</p>') +
        fld('m-mom', 'Moments', 'Small flourishes, each off until you turn it on',
          [['sheen', 'Page sheen', 'An accent sweep crosses a page’s header as it opens.'], ['cascade', 'List cascade', 'The cards in a list come in one after another.'], ['spark', 'Save spark', 'A few dots in the accent fly out when something saves.']].map(function(m){
            return '<label class="switch"><input type="checkbox" id="m-' + m[0] + '" data-k="motion.' + m[0] + '"><span class="trk"><span class="knob"></span></span><span class="sw-t"><b>' + m[1] + '</b>' + m[2] + '</span></label>';
          }).join('') + '<p class="hint">Calm and Off turn all three off.</p>') +
        fld('m-red', 'For everyone', null, '<label class="switch"><input type="checkbox" id="m-reduce" data-k="motion.reduceAll"><span class="trk"><span class="knob"></span></span>' +
          '<span class="sw-t"><b>Reduce motion for everyone in this campaign</b>Things fade instead of moving, the header holds still and the menu highlight stays still.</span></label>'));
      if (id === 'page') return (
        fld('pg-look', 'Page look', 'Every page in the campaign', opts('pg-look', 'page.look', 'pg-look-l', PAGE_LOOKS, 'pageLook') +
          '<p class="hint">Material draws sections without boxes or borders: headings over a rule, rows on hairlines, and an edge only on fact panels and tools. Standard puts a bordered card around each section. Nothing moves on the page either way.</p>') +
        fld('pg-kit', 'Style kit', 'The character of pages drawn in Material', opts('pg-kit', 'page.kit', 'pg-kit-l', STYLE_KITS, 'kit') +
          '<p class="hint">A kit changes the header, dividers, boxes, faces and how rows answer the pointer, in light and dark mode. Sharp is a broadsheet, Ornate a bound volume, Flowing watercolour, Lumen soft light and Sketchbook pen on paper. Your campaign colour and any fonts you picked still win. Kits only dress pages in the Material look. The example shows one of your own pages in the kit you press.' + kfBrushHint() + '</p>') +
        fld('pg-open', 'How cards open', 'Cards and panels that come out of something you click', '<div id="pg-open-pick">' + opts('pg-open', 'motion.entrance', 'pg-open-l', ENTRANCES, 'entrance') +
          '<p class="hint">Grow is the base. Bloom comes into focus from a soft blur, Unfold is revealed downward from its top edge and Drop is set down with weight. Menus, pickers and dialogs keep their quick moves, and Calm turns each into a short fade.</p></div>' +
          '<p class="hint" id="pg-open-kit" hidden></p>') +
        fld('pg-dmkit', gm() + ' Screen look', 'What the ' + gm() + ' Screen wears for you and your co-' + gm() + 's', opts('pg-dmkit', 'page.dmKit', 'pg-dmkit-l', [['same', 'Same as pages']].concat(STYLE_KITS), 'kit') +
          '<p class="hint">Give the ' + gm() + ' Screen its own kit so it stands apart from the pages at the table. Players never see the ' + gm() + ' Screen.</p>'));
      if (id === 'hover') return (
        fld('h-look', 'Look', 'Every hover card in the campaign', '<div class="tiles two" role="radiogroup" aria-labelledby="h-look-l">' + tilesHover() + '</div>' +
          '<p class="hint">Point at a linked page or a rule word anywhere in the campaign to see it. What a card shows comes from each page’s own settings.</p>') +
        fld('h-tl', 'Popups on time lines', 'What opens over an event on a time line', '<div class="tiles two" role="radiogroup" aria-labelledby="h-tl-l">' + tilesTlPop() + '</div>' +
          '<p class="hint">Used on the time line page and on the time line under a page’s title. A click still opens the event.</p>'));
      if (id === 'email') return (
        fld('em-layout', 'Layout', 'Every email the campaign sends', '<div class="tiles two" role="radiogroup" aria-labelledby="em-layout-l">' + tilesEmail() + '</div>' +
          '<p class="hint">Each layout fills a phone screen, with its answers as rows big enough to tap. Mail apps don’t follow your site’s theme, so every layout keeps its own colours and takes only your campaign colour.</p>') +
        fld('em-test', 'Send me a test', 'A sample game night invite', '<div class="img-row"><button type="button" class="czb czb-s czb-sm" id="em-test-btn">' + IC('i-mail') + 'Send me a test</button></div>' +
          '<p class="hint" id="em-test-h">Sends a sample invite in the layout and colour picked here to your own email address, before you save. Its answer links go nowhere.</p><p class="err" id="em-test-e" role="alert" hidden></p>'));
      if (id === 'sheet') return (
        fld('sh-style', 'Style', 'Every character sheet in the campaign', opts('sh-style', 'sheet.style', 'sh-style-l', SHEET_STYLES, 'sheet') +
          '<p class="hint">How character sheets look for everyone in this campaign. Modern matches the rest of Chronicle; the others are optional paper and screen styles.</p>') +
        fld('sh-craft', 'Made items', 'Crafted items on sheets and in the Crafting block', opts('sh-craft', 'sheet.craftArt', 'sh-craft-l', CRAFT_ARTS, 'craft') +
          '<p class="hint">Dark painted shows each made item as an oil-painted object in its recipe\'s colours. Lifelike draws it the way the crafting bench draws its glass and brass; Illustrated is the softer drawn set.</p>') +
        fld('sh-builder', 'Hero builder look', 'The step-by-step builder players make heroes in', opts('sh-builder', 'builder.look', 'sh-builder-l', BUILDER_LOOKS, 'builder') +
          '<p class="hint">How the hero builder looks to your players.</p>'));
      return '';
    }
    // "Who else may pick their own?" for one part, written to the draft's
    // access object like every other setting.
    function accessFld(key, sub, label, hint){
      var p = ACCESS_PARTS.filter(function(x){ return x[0] === key; })[0];
      return fld('ac-' + key, label || 'Who else may pick their own?', sub, opts('ac-' + key, 'access.' + key, 'ac-' + key + '-l',
        ACCESS_LEVELS.filter(function(l){ return p[2].indexOf(l[0]) >= 0; }), 'access') +
        '<p class="hint">' + (hint || 'Their pick changes only what they see. The campaign’s look above stays the starting point.') + '</p>');
    }
    function withAccess(id, html){
      if (id === 'sheet') return html + accessFld('sheet', 'Character sheet style');
      if (id === 'page') return html + accessFld('page', 'Style kit') +
        accessFld('dmscreen', gm() + ' Screen style kit', 'Who may pick the ' + gm() + ' Screen’s kit?', 'The kit shows only on the ' + gm() + ' Screen, which stays with the ' + gm() + ' team, so Everyone is not offered.');
      if (id === 'hover') return html + accessFld('hover', 'Hover card look');
      return html;
    }
    function buildUI(){
      $('#lk-row').innerHTML = LOOKS.map(function(L){
        return '<label class="lk" data-hc="look:' + L.id + '"><input type="radio" name="look" value="' + L.id + '" aria-describedby="lk-d-' + L.id + '"><span class="lk-b">' +
          '<span class="lk-scene" id="lk-s-' + L.id + '" aria-hidden="true"><span class="lk-sb"><i></i><i class="on"></i><i></i><i></i></span><span class="lk-pg"><span class="lk-hdr"></span><span class="lk-h">Aa</span><span class="lk-card"></span><span class="lk-btn"></span></span></span>' +
          '<span class="lk-n">' + esc(L.name) + '</span><span class="lk-d" id="lk-d-' + L.id + '">' + esc(L.blurb) + '</span><span class="lk-ck">' + IC('i-check') + '</span></span></label>';
      }).join('') +
      '<div class="lk lk-custom" id="lk-custom"><span class="lk-b"><span class="lk-scene" aria-hidden="true">' + IC('i-spark') + '</span><span class="lk-n">Custom</span>' +
        '<span class="lk-d" id="lk-custom-d">Change anything below and the look becomes your own.</span><span class="lk-ck">' + IC('i-check') + '</span></span></div>';
      $('#tl').innerHTML = ROOMS.map(function(r, i){
        return '<button type="button" role="tab" class="tab" id="tab-' + r[0] + '" aria-controls="room-' + r[0] + '" aria-selected="' + (i === 0) + '" tabindex="' + (i === 0 ? 0 : -1) + '">' +
          IC(r[2]) + '<span>' + esc(r[1]) + '</span><span class="chg" aria-hidden="true"></span><span class="sr chg-t"></span></button>';
      }).join('');
      $('#panels').innerHTML = ROOMS.map(function(r, i){
        var chips = r[3].length ? '<div class="parts parts-row" role="group" aria-label="Parts in ' + esc(r[1]) + '">' + r[3].map(function(id){
          return '<button type="button" class="part" data-sec="' + id + '" aria-pressed="' + (id === ui.section) + '">' + esc(sectionName(id)) + '<span class="chg" aria-hidden="true"></span><span class="sr chg-t"></span></button>';
        }).join('') + '</div>' : '';
        var body = r[3].length ? r[3].map(function(id){
          var s = SECTIONS.filter(function(x){ return x.id === id; })[0];
          return '<section class="sec" id="panel-' + id + '" aria-labelledby="sec-h-' + id + '"' + (id === ui.section ? '' : ' hidden') + '>' +
            '<header class="sec-h"><div class="sec-t"><h2 id="sec-h-' + id + '">' + esc(s.name) + '</h2><p>' + esc(s.desc) + '</p></div>' +
            '<div class="sec-r"><button type="button" class="reset" data-reset="' + id + '" aria-describedby="reset-c-' + id + '">' + IC('i-undo') + 'Reset this section</button><span class="reset-c" id="reset-c-' + id + '"></span></div></header>' +
            '<div class="sec-b">' + withAccess(id, panelBody(id)) + '</div></section>';
        }).join('') : peopleHTML();
        return '<section class="room" role="tabpanel" id="room-' + r[0] + '" aria-labelledby="tab-' + r[0] + '"' + (i === 0 ? '' : ' hidden') + '>' +
          '<p class="room-h">' + esc(r[5]) + '</p>' + chips + body + '</section>';
      }).join('');
    }
    // The People room's frame; the rows are filled by syncPeople.
    function peopleHTML(){
      return '<section class="sec" id="panel-people" aria-labelledby="sec-h-people"><header class="sec-h"><div class="sec-t"><h2 id="sec-h-people">Who can change</h2>' +
        '<p>People change these for themselves only. Nobody else sees their choice, and the campaign’s look stays the starting point.</p></div></header>' +
        '<div class="sec-b">' +
        fld('pp-quick', 'Quick setups', 'One tap sets every row', '<div class="parts" role="group" aria-labelledby="pp-quick-l">' + QUICK.map(function(q){
          return '<button type="button" class="part" data-quick="' + q[0] + '" aria-pressed="false" title="' + esc(q[2]) + '">' + esc(q[1]) + '</button>';
        }).join('') + '</div><p class="hint" id="pp-quick-d"></p>') +
        fld('pp-as', 'Viewing as', 'Who is looking', '<div class="parts" role="group" aria-labelledby="pp-as-l">' + VIEW_AS.map(function(v){
          return '<button type="button" class="part" data-viewas="' + v[0] + '" aria-pressed="' + (v[0] === ui.viewAs) + '">' + esc(v[1]) + '</button>';
        }).join('') + '</div><p class="hint" id="pp-as-d" aria-live="polite"></p>') +
        '<div class="pp-rows" id="pp-rows"></div>' +
        '<p class="hint">A co-' + gm() + ' is a member you gave ' + gm() + ' access. Scribes pick what players pick. The owner’s own choice is the campaign’s look.</p></div></section>';
    }
    /* ---------- Building the preview ----------
       Real chrome at a small size: the navigation (pinned rows and folding
       sections), the header, a dashboard, a city page and a character
       sheet. Nothing here is a picture of the site. */
    function srow(id, icon, label, count, colour, withHL){
      return '<div class="s-row" data-row="' + id + '"' + (colour ? ' style="--c:' + colour + '"' : '') + '><span class="ic' + (colour ? ' kic' : '') + '">' + IC(icon) + '</span><span class="lb">' + label + '</span>' +
        (count != null ? '<span class="ct">' + count + '</span>' : '') + (withHL ? '<span class="pn"></span>' + HL : '') + '</div>';
    }
    function ssub(id, label, count, withHL){
      return '<div class="s-row sub" data-row="' + id + '" style="--c:#f87171"><span class="dot kic"></span><span class="lb">' + label + '</span><span class="ct">' + count + '</span>' + (withHL ? '<span class="pn"></span>' + HL : '') + '</div>';
    }
    // A page in a list: its category's icon (drawn only when the draft asks
    // for icons beside names), its name, and its kind as a quiet word at the end.
    function prow(icon, colour, name, kind){
      return '<span class="prow"><span class="pv-ic" style="--c:' + colour + '">' + IC(icon) + '</span><span class="p-link">' + name + '</span><span class="pk">' + kind + '</span></span>';
    }
    // A button's icon is drawn only while the Icons part is on Everywhere
    // (.wic, as .word-ic on the real pages), so that step of the choice shows.
    function pbtn(kind, label, real, icon){
      var f = '<span class="f">' + (icon ? IC(icon, 'wic') : '') + label + '</span>';
      return real ? '<button type="button" class="pbtn ' + kind + '">' + f + '</button>' : '<span class="pbtn ' + kind + '">' + f + '</span>';
    }
    function siteHTML(){
      var sb = '<div class="s-sb"><div class="s-brand"><span class="s-bnr" id="d-bnr"></span><span class="s-logo" id="d-logo"></span><span class="s-btext"><span class="s-bname" id="d-bname"></span><span class="s-bsub" id="d-bsub"></span></span><span class="s-bchev">' + IC('i-chev') + '</span><span class="s-pen" id="d-pen">' + IC('i-pencil') + '</span></div><div class="s-list">' +
        srow('dash', 'i-home', 'Home', null, null, true) +
        '<div class="s-gh">' + IC('i-tack') + 'Pinned</div>' +
        srow('journal', 'i-journal', 'Journal') + srow('calendar', 'i-cal', 'Calendar') + srow('sessions', 'i-d20', 'Game nights') + srow('maps', 'i-map', 'Maps') +
        '<div class="s-gh folded">Apps <span class="n">6</span>' + IC('i-chev', 'chev') + '</div>' +
        '<div class="s-gh">Categories <span class="n">8</span>' + IC('i-chev', 'chev') + '</div>' +
        srow('all', 'i-layers', 'All pages', 226) + srow('locations', 'i-mappin', 'Locations', 64, '#f87171') +
        '<div class="s-subs">' + ssub('regions', 'Regions', 6) + ssub('cities', 'Cities', 14, true) + ssub('dungeons', 'Dungeons', 11) + '</div>' +
        srow('factions', 'i-banner', 'Factions', 18, '#fbbf24') + srow('items', 'i-gem', 'Items', 53, '#a78bfa') + srow('lore', 'i-scroll', 'Lore', 29, '#34d399') +
        '</div></div>';
      var hdr = '<div class="s-hdr"><div class="s-hdr-bg"><div class="s-hdr-drift" id="d-drift"></div><div class="s-hdr-img" id="d-himg"></div><div class="s-hdr-scrim"></div>' +
        '<div class="s-hdr-sky" id="d-sky"><canvas></canvas></div><div class="s-hdr-skyscrim"></div></div>' +
        '<div class="s-path" id="d-path"></div><div class="s-rail" id="d-rail"></div><div class="s-tools" id="d-tools"></div></div>';
      var dash = '<div class="s-page" data-page="dash"><div class="d-banner" id="d-banner"><div class="d-img" id="d-img"></div><div class="d-scrim"></div><p class="d-welcome" id="d-welcome"></p></div>' +
        '<div class="d-title"><div class="h1" id="d-title"></div><div class="d-act">' + pbtn('pri', 'New page', false, 'i-plus') + pbtn('sec', 'Invite players', false, 'i-users') + '</div></div>' +
        '<div class="d-grid">' +
          '<div class="pcard lifts"><p class="c-h">The party</p><div class="band"><b>Sera Windrose</b><span class="czbadge">Level 6 · Ranger</span></div>' +
            '<div class="who"><span class="av">KV</span>Kaelen Voss<span>Rogue</span></div><div class="who"><span class="av b">BA</span>Brother Aldric<span>Cleric</span></div></div>' +
          '<div class="pcard lifts"><p class="c-h">Next game night</p><div class="day"><span class="day-n">12</span><div class="day-t"><b>Harvestwane, Starday</b><span class="chipe a">Game night 14 · The Warm Ash</span><span class="chipe b">Festival of Embers</span></div></div></div>' +
          '<div class="pcard lifts"><p class="c-h">Recent pages</p><div class="links">' + prow('i-mappin', '#f87171', 'Emberfall', 'Locations') + prow('i-banner', '#fbbf24', 'Ashwright Guild', 'Factions') + prow('i-gem', '#a78bfa', 'Cinder Ring', 'Items') + prow('i-scroll', '#34d399', 'Salt Road Annals', 'Lore') + '</div><div class="tags"><span class="tag">#emberfall</span><span class="tag">#guild</span></div></div>' +
        '</div>' +
        '<div class="pcard"><p class="c-h">Timeline · Age of Ash</p><div class="tline">' +
          '<div class="tev"><span class="y">398 AF</span><span class="t">The Glass Wastes burn</span></div><div class="tev"><span class="y">406 AF</span><span class="t">Ashwright charter</span></div>' +
          '<div class="tev now"><span class="y">412 AF</span><span class="t">The Warm Ash opens</span></div><div class="tev"><span class="y">414 AF</span><span class="t">The salt caravan</span></div></div></div></div>';
      var city = '<div class="s-page" data-page="city" hidden><div class="e-banner" id="d-ebanner"></div>' +
        '<div class="e-head"><span class="kind">' + IC('i-mappin') + 'City</span><div class="h1">Emberfall</div><p class="lede">Capital of the Cinder Reach, built in the lee of Mount Varn where the ash falls warm.</p></div>' +
        '<div class="e-grid"><div class="e-body"><p>Emberfall grew from a waystation on the old salt road into the largest city north of the Glass Wastes. Its walls are cut from black basalt.</p>' +
          '<p>Margravine Ysolde Vane rules from <span class="p-link">Cinder Keep</span>. Her treaty with the <span class="p-link">Ashwright Guild</span> keeps the forges lit.</p>' +
          '<div class="d-act">' + pbtn('pri', 'Edit page', false, 'i-pencil') + pbtn('sec', 'Share with players', false, 'i-users') + '</div></div>' +
          '<div class="pcard lifts e-info"><p class="c-h">At a glance</p><dl><dt>Population</dt><dd>18,400</dd><dt>Ruler</dt><dd>Ysolde Vane</dd><dt>Founded</dt><dd>212 AF</dd></dl>' +
          '<div class="tags"><span class="tag">#cinder-reach</span><span class="tag">#capital</span></div></div></div>' + hoverSampleHTML() + '</div>';
      return '<div class="site" aria-hidden="true">' + sb + '<div class="s-main">' + hdr + dash + city + sheetHTML() + '</div></div>';
    }
    // A hover card held open over the city page, drawn by the real hover card
    // so the Hover cards section has a part to click.
    function hoverSampleHTML(){
      var hc = window.Chronicle && Chronicle.hovercard;
      if (!hc) return '';
      var sample = hc.html({ kind:'City', title:'Cinder Keep', text:'The Margravine’s seat, a basalt fortress above the forges of Emberfall.', foot:CAMPAIGN });
      return '<div class="e-hc"><span class="chc chc--show" data-look="paper"><span class="chc__in">' + sample + '</span></span></div>';
    }
    // A sample hero on a real sheet root built from the pieces a system's sheet
    // uses (paper.css), so sheet_styles.css draws it in the draft's style exactly
    // as it draws the campaign's own sheets. data-sheet-preview keeps the saved
    // style from overriding the draft.
    function sheetHTML(){
      function stat(k, v){ return '<span class="ps-stat"><span class="paper-kind">' + k + '</span><b>' + v + '</b></span>'; }
      function ab(k, score, mod){ return '<span class="ps-ab"><span>' + k + '</span><b>' + mod + '</b><small>' + score + '</small></span>'; }
      function line(name, note){ return '<li><b>' + name + '</b><span>' + note + '</span></li>'; }
      return '<div class="s-page" data-page="sheet" hidden><div class="pv-sheet" id="d-sheet" data-sheet data-sheet-preview data-sheet-style="modern">' +
        '<div class="paper-stack"><div class="paper ps">' +
          '<div class="ps-head"><span class="ps-por">SW</span><span class="ps-id"><span class="paper-kind">Ranger · Level 6</span><span class="paper-title">Sera Windrose</span></span>' +
            '<span class="ps-stats">' + stat('Armour', '15') + stat('Speed', '30 ft') + '</span></div>' +
          '<div class="ps-body"><div class="ps-col">' +
            '<div class="paper-pull ps-sec"><span class="paper-kind">Health</span><span class="ps-hp"><b>38</b>/ 52</span><span class="ps-bar"><i></i></span></div>' +
            '<div class="paper-pull ps-sec"><span class="paper-kind">Abilities</span><span class="ps-abs">' +
              ab('Str', 10, '+0') + ab('Dex', 18, '+4') + ab('Con', 14, '+2') + ab('Int', 12, '+1') + ab('Wis', 16, '+3') + ab('Cha', 8, '−1') + '</span></div>' +
          '</div><div class="ps-col">' +
            '<div class="paper-pull ps-sec"><span class="paper-kind">Features</span><ul class="ps-list">' + line('Hunter’s Mark', '1 hour') + line('Favoured Foe', '3 a day') + line('Natural Explorer', 'Forest') + '</ul></div>' +
            '<div class="paper-pull ps-sec"><span class="paper-kind">Items</span><ul class="ps-list">' + line('Longbow', '1d8 + 4') + line('Cloak of Embers', 'Attuned') + '</ul></div>' +
            '<div class="paper-slip ps-slip">Owes Old Brannoc three silver for the room at the Warm Ash.</div>' +
          '</div></div>' +
        '</div></div></div></div>';
    }
    function piecesHTML(){
      function pc(label, body){ return '<div class="pc"><div class="pc-l">' + label + '</div>' + body + '</div>'; }
      return '<div class="pieces">' +
        pc('Card · point at it', '<div class="pcard lifts pc-card" tabindex="0" role="group" aria-label="Sample card"><div class="h3">The Warm Ash</div><p>A tavern in the lower wards of Emberfall, linked from <span class="p-link">Cinder Keep</span>.</p><div class="tags"><span class="tag">#tavern</span><span class="tag">#emberfall</span></div></div>') +
        pc('Calendar day', '<div class="day big"><span class="day-n">12</span><div class="day-t"><b>Harvestwane, Starday</b><span class="chipe a">Game night 14 · The Warm Ash</span><span class="chipe b">Festival of Embers</span></div></div>') +
        pc('Buttons · point and press', '<div class="pc-btns" id="pc-btns">' + pbtn('pri', 'Save page', true, 'i-check') + pbtn('sec', 'Share', true, 'i-users') + pbtn('qui', 'Cancel', true) + '</div>') +
        pc('Timeline event', '<div class="tl-ev"><span class="mk-dot"></span><div><span class="y">412 AF · Age of Ash</span><div class="h3">The Warm Ash opens</div><p>Old Brannoc pours the first ale.</p></div></div>') +
        '<div class="pc wide"><div class="pc-l">Menu rows · rest, hover, the page you are on</div><div class="mini-sb" aria-hidden="true">' +
          '<div class="s-row"><span class="ic">' + IC('i-map') + '</span><span class="lb">Maps</span></div>' +
          '<div class="s-row is-hover"><span class="ic">' + IC('i-journal') + '</span><span class="lb">Journal</span></div>' +
          '<div class="s-row on" data-mini="1" style="--c:#f87171"><span class="ic">' + IC('i-mappin') + '</span><span class="lb">Cities</span><span class="pn">Emberfall</span><span class="ct">14</span>' + HL + '</div></div></div>' +
        '</div>';
    }
    function typeHTML(){
      return '<div class="typeset"><div class="ts-meta" id="ts-meta"></div>' +
        '<div class="h1">Emberfall</div><p class="lede">Capital of the Cinder Reach, built in the lee of Mount Varn.</p>' +
        '<div class="h2">The salt road</div><p>Emberfall grew from a waystation on the old salt road into the largest city north of the Glass Wastes. Its walls are cut from black basalt, and its roofs are pitched steep so the ashfall slides off before it can settle.</p>' +
        '<div class="h3">Founding of the city</div><p>The first forge was lit in 212 AF. Within a generation the Ashwright Guild had turned a caravan stop into a market that never closes.</p></div>';
    }
    function buildPreview(){
      $('#preview').innerHTML =
        '<div class="zp" data-z="site"><div class="site-wrap" id="site-wrap">' + siteHTML() + '</div></div>' +
        '<div class="zp off" data-z="pieces" inert>' + piecesHTML() + '</div>' +
        '<div class="zp off" data-z="type" inert>' + typeHTML() + '</div>';
    }

    /* ---------- Rendering the draft ---------- */
    function setVars(el, vars){ for (var k in vars) el.style.setProperty(k, vars[k]); }
    function setBg(el, url){ var v = url ? 'url("' + url + '")' : 'none'; if (el && el._bg !== v){ el.style.backgroundImage = v; el._bg = v; } }
    function setHTML(el, html){ if (el && el._h !== html){ el.innerHTML = html; el._h = html; } }
    function setText(el, t){ if (el && el.textContent !== t) el.textContent = t; }
    function reduceAll(){ return !!draft.motion.reduceAll || reducedDevice(); }
    function effNav(style, reduce){ return reduce && STILL_OF[style] ? STILL_OF[style] : style; }
    function brandName(d){ return d.brand.name.trim() || CAMPAIGN; }
    function logoHTML(d){
      var url = imgURL(d.brand.logo);
      if (!url) return ['s-logo mono', esc(brandName(d).charAt(0).toUpperCase())];
      return ['s-logo', '<img alt="" src="' + esc(url) + '">'];
    }
    function railHTML(d){
      var h = d.header.widgets.map(function(w){
        if (w === 'links') return '<div class="rw"><span class="k">Links</span><span class="v">' + esc(d.header.links.map(function(l){ return l.label.trim(); }).filter(Boolean).join(' · ') || 'No links yet') + '</span></div>';
        if (w === 'text') return '<div class="rw q"><span class="k">Note</span><span class="v">' + esc(d.header.text.trim() || 'Nothing written yet') + '</span></div>';
        if (w === 'search') return '<div class="rw srch">' + IC('i-search') + '<span>Search ' + esc(CAMPAIGN) + '…</span></div>';
        if (w === 'note') return '<div class="rw srch nt">' + IC('i-note') + '<span>Quick note</span></div>';
        if (WIDGET_SAMPLE[w]) return '<div class="rw"><span class="k">' + esc(WIDGET_SAMPLE[w][0]) + '</span><span class="v">' + esc(WIDGET_SAMPLE[w][1]) + '</span></div>';
        return '';
      }).join('');
      return h;
    }
    function toolsHTML(d){
      var w = d.header.widgets, h = '';
      if (w.indexOf('search') < 0) h += '<span class="s-tool">' + IC('i-search') + '</span>';
      return h + '<span class="s-tool">' + IC('i-mask') + '</span><span class="s-tool">' + IC('i-bell') + '<span class="s-badge">2</span></span><span class="s-av">' + (window.Chronicle && Chronicle.gmTerm ? Chronicle.gmTerm() : 'GM') + '</span>';
    }
    function renderPreview(theme){
      var d = draft, pv = $('#preview'), reduce = reduceAll();
      pv.dataset.nav = effNav(d.nav.style, reduce);
      pv.dataset.navChosen = d.nav.style;
      pv.dataset.strength = d.nav.strength;
      pv.dataset.btn = d.buttons.style;
      pv.dataset.icons = d.icons.amount;
      pv.dataset.icolour = d.icons.colour;
      pv.dataset.hdr = d.header.bg;
      pv.dataset.hdrh = d.header.height;
      pv.dataset.corner = d.sidebar.corner;
      pv.dataset.reduce = reduce ? '1' : '0';
      pv.dataset.theme = theme;
      pv.dataset.elev = d.motion.elevation;
      pv.dataset.speed = d.motion.speed;
      pv.dataset.pagename = d.nav.pageName;
      pv.dataset.page = ui.page;
      setText($('#d-bname'), brandName(d));
      setText($('#d-title'), brandName(d));
      var lg = logoHTML(d), le = $('#d-logo');
      if (le.className !== lg[0]) le.className = lg[0];
      setHTML(le, lg[1]);
      var burl = imgURL(d.brand.backdrop);
      setBg($('#d-img'), burl);
      $('#d-banner').classList.toggle('noimg', !burl);
      setText($('#d-welcome'), d.brand.welcome.trim());
      setBg($('#d-ebanner'), IMG.dusk);
      setBg($('#d-bnr'), d.sidebar.corner === 'banner' ? imgURL(d.sidebar.banner) : '');
      setText($('#d-bsub'), d.sidebar.corner === 'subtitle' ? d.sidebar.subtitle.trim() : '');
      setBg($('#d-himg'), imgURL(d.header.image));
      setHTML($('#d-path'), {
        dash:'<b>Home</b>',
        city:'<span>Locations</span>' + IC('i-chev-r') + '<span>Cities</span>' + IC('i-chev-r') + '<b>Emberfall</b>',
        sheet:'<span>Characters</span>' + IC('i-chev-r') + '<b>Sera Windrose</b>'
      }[ui.page]);
      setHTML($('#d-rail'), railHTML(d));
      setHTML($('#d-tools'), toolsHTML(d));
      $$('.s-page', pv).forEach(function(p){ p.hidden = p.dataset.page !== ui.page; });
      var act = { dash:'dash', city:'cities', sheet:'' }[ui.page];
      $$('.site .s-row[data-row]', pv).forEach(function(r){ r.classList.toggle('on', r.dataset.row === act); });
      // The page name sits in the active row when it names a page inside it.
      $$('.s-row .pn').forEach(function(pn){
        var row = pn.parentElement, name = '';
        if (d.nav.pageName === 'row' && row.classList.contains('on') && row.dataset.row !== 'dash') name = 'Emberfall';
        setText(pn, name);
        var ct = $('.ct', row); if (ct) ct.hidden = !!name;
      });
      // The engine loads the style's fonts and textures; it may arrive after the first render.
      var sh = $('#d-sheet'), SM = window.Chronicle && Chronicle.sheetMotion;
      if (sh.getAttribute('data-sheet-style') !== d.sheet.style) sh.setAttribute('data-sheet-style', d.sheet.style);
      if (SM && SM.style && sh._st !== d.sheet.style){ SM.style(sh); sh._st = d.sheet.style; }
      var H = headFont(d.type.heading), B = bodyFont(d.type.body), sc = SCALES[d.type.scale];
      setHTML($('#ts-meta'), '<span>Headings <b>' + esc(H[0] === 'same' ? B[1] : H[1]) + '</b></span><span>Text <b>' + esc(B[1]) + '</b></span><span><b>' + sc[1] + '</b> size, ' + sc[0] + ' px text</span>');
    }
    function syncText(sel, v){ var el = $(sel); if (el && el.value !== v && document.activeElement !== el) el.value = v; }
    function customValue(g){ var v = getP(draft, GROUPS[g].k); return (v && v !== 'page' && !inList(g, v)) ? v : memo[g]; }
    function syncControls(theme){
      var d = draft, T = tones(d, theme);
      $$('input[type="radio"][data-k]').forEach(function(inp){
        var v = getP(d, inp.dataset.k), val = inp.value, on;
        if (val === '__follow') on = v == null;
        else if (val === '__custom') on = v != null && v !== 'page' && !inList(inp.dataset.g, v);
        // An unset page look draws as Standard, so it shows as Standard.
        else on = v === val || (!v && inp.dataset.k === 'page.look' && val === 'standard');
        if (inp.checked !== on) inp.checked = on;
      });
      $$('.dotc.acc').forEach(function(x){ x.style.setProperty('--c', d.colours.accent); });
      $('#m-reduce').checked = !!d.motion.reduceAll;
      ['sheen', 'cascade', 'spark'].forEach(function(m){ var c = $('#m-' + m); if (c) c.checked = !!d.motion[m]; });
      var kitName = (STYLE_KITS.filter(function(k){ return k[0] === d.page.kit; })[0] || [])[1], underMaterial = d.page.kit === 'material';
      $('#pg-open-pick').hidden = !underMaterial;
      var openNote = $('#pg-open-kit');
      openNote.hidden = underMaterial;
      setText(openNote, kitName ? kitName + ' opens cards its own way, so the choice here is kept and applies if you go back to Material.' : '');
      $$('.tlp-classic .chc, .e-hc .chc').forEach(function(c){ if (c.dataset.look !== d.hover.look) c.dataset.look = d.hover.look; });
      $$('.em-sample').forEach(function(e){ e.style.setProperty('--em-ac', emailAccent(d.colours.accent)); });
      syncText('#b-name', d.brand.name); syncText('#b-welcome', d.brand.welcome);
      setText($('#b-name-c'), d.brand.name.length + ' / 40');
      setText($('#b-welcome-c'), d.brand.welcome.length + ' / ' + welcomeMax());
      Object.keys(GROUPS).forEach(function(g){
        var G = GROUPS[g], v = getP(d, G.k), wrap = $('[data-swg="' + g + '"]'), cus = $('.sw-cus', wrap), cv = customValue(g);
        cus.hidden = !cv;
        if (cv){ $('span', cus).style.setProperty('--c', cv); cus.dataset.hc = 'sw:' + g + ':' + cv; $('input', cus).setAttribute('aria-label', 'Your own colour, ' + cv.toUpperCase()); }
        if (G.follow) $('.sw-follow', wrap).style.setProperty('--c', d.colours.accent);
        if (G.page){ var pg = $('.sw-page', wrap); pg.style.setProperty('--c', T.card); pg.style.setProperty('--c2', T.line2); }
        setText($('#' + g + '-name'), v == null ? 'Same as menus and links' : v === 'page' ? 'Matches the page' : colourName(v) + (inList(g, v) ? '' : ' · ' + v.toUpperCase()));
      });
      var adj = kitAccent(d), adjEl = $('#accent-adj');
      adjEl.hidden = !(adj.light || adj.dark);
      $('#accent-adj-l').hidden = !adj.light; $('#accent-adj-d').hidden = !adj.dark;
      if (adj.light){ $('#accent-adj-l').style.setProperty('--c', adj.light); $('#accent-adj-l').title = 'On light pages'; }
      if (adj.dark){ $('#accent-adj-d').style.setProperty('--c', adj.dark); $('#accent-adj-d').title = 'On dark pages'; }
      ['accent', 's1', 's2'].forEach(function(g){ var n = guardNote(g, d), el = $('#' + g + '-note'); el.hidden = !n; setText($('span', el), n); });
      var bg = d.header.bg;
      $('#h-solid').hidden = bg !== 'solid';
      $('#h-grad').hidden = bg !== 'gradient' && bg !== 'moving';
      $('#h-anim-h').hidden = bg !== 'moving';
      $('#h-img').hidden = bg !== 'image';
      $('#h-sky').hidden = bg !== 'sky';
      var lg = logoHTML(d), lt = $('#brand-logo-t');
      if (!imgURL(d.brand.logo)){ lt.className = 'thumb sq'; setHTML(lt, IC('i-image')); lt.style.backgroundImage = ''; lt._bg = ''; }
      else { lt.className = 'thumb sq'; setHTML(lt, '<span class="' + lg[0] + '" style="width:44px;height:44px;border-radius:9px">' + lg[1] + '</span>'); }
      $('#brand-logo-t').setAttribute('aria-label', imgURL(d.brand.logo) ? 'Current logo' : 'No logo');
      // Sidebar section: the choices that go with each selection.
      var sbc = d.colours.sidebar, sbOwn = menuDark(d.sidebar.own);
      $('#sb-own').hidden = sbc !== 'own';
      $('#sb-sub-wrap').hidden = d.sidebar.corner !== 'subtitle';
      $('#sb-bnr-wrap').hidden = d.sidebar.corner !== 'banner';
      $('#sb-glow-own').hidden = d.sidebar.glow !== 'own';
      setText($('#sb-sub-c'), d.sidebar.subtitle.length + ' / 40');
      syncText('#sb-sub', d.sidebar.subtitle);
      $$('input[name="sb-col"]').forEach(function(i){
        var chip = $('.chip', i.parentNode);
        if (i.value === 'tinted') chip.style.setProperty('--c', menuTinted(d.colours.accent));
        else if (i.value === 'own') chip.style.setProperty('--c', sbOwn);
      });
      var ownNote = $('#sb-own-note'), darkened = sbOwn !== d.sidebar.own.toLowerCase();
      ownNote.hidden = !(sbc === 'own' && darkened);
      setText($('span', ownNote), 'Darkened a little so the menu stays readable.');
      $('#sb-glow-bar').style.setProperty('--g', d.sidebar.glow === 'own' ? d.sidebar.glowColour : d.colours.accent);
      [['brand.backdrop'], ['header.image'], ['sidebar.banner']].forEach(function(x){
        var id = x[0].replace('.', '-'), url = imgURL(getP(d, x[0])), t = $('#' + id + '-t');
        setBg(t, url); setHTML(t, url ? '' : IC('i-image')); t.setAttribute('aria-label', url ? 'Current picture' : 'No picture');
      });
      $$('[data-rm]').forEach(function(b){ b.disabled = getP(d, b.dataset.rm) === 'none'; });
      renderWidgets();
      var red = reducedDevice();
      $$('.nt-s').forEach(function(s){ s.dataset.nav = effNav(s.dataset.own, red); s.dataset.strength = d.nav.strength; });
      $$('.bt-s').forEach(function(s){ s.style.setProperty('--p-br', BTN_RADIUS[s.dataset.ownBr]); });
      $$('[data-elev-sample]').forEach(function(i){
        var E = ELEVATION[i.dataset.elevSample];
        i.style.boxShadow = E.hover[theme].replace(/ACC/g, rgbCh(d.colours.accent));
        i.style.transform = 'translateY(' + (-E.lift) + 'px)';
      });
      $$('[data-samefont]').forEach(function(s){ s.style.fontFamily = bodyFont(d.type.body)[2]; s.style.fontWeight = '700'; });
    }
    var lookTileTheme = null;
    function syncLookTiles(theme){
      if (lookTileTheme === theme) return;
      lookTileTheme = theme;
      LOOKS.forEach(function(L){
        var v = derive(applyLook(clone(BASE), L.id), theme), s = $('#lk-s-' + L.id);
        setVars(s, { '--t-sb':v['--p-sb'], '--t-bg':v['--p-bg'], '--t-ac':L.colours.accent, '--t-fill':v['--p-fill'], '--t-s1':v['--p-s1-fill'],
          '--t-hf':v['--p-font-h'], '--t-hw':v['--p-hw'], '--t-text':v['--p-text'], '--t-br':BTN_RADIUS[L.buttons.style], '--t-hdr':L.header.bg === 'image' ? '#0b0f1a' : v['--p-hdr-bg'] });
      });
    }
    function sectionName(id){ return SECTIONS.filter(function(s){ return s.id === id; })[0].name; }
    function listNames(ids){
      var n = ids.map(sectionName);
      return n.length === 1 ? n[0] : n.slice(0, -1).join(', ') + ' and ' + n[n.length - 1];
    }
    function resetCaption(sec){
      var L = look(draft.look).name;
      if (sec === 'brand' || sec === 'email') return 'Back to what is saved';
      if (sec === 'header') return 'Background to ' + L + ', height and widgets as saved';
      if (sec === 'sidebar') return 'Colour to ' + L + ', corner and glow as saved';
      return 'Back to the ' + L + ' look';
    }
    // The row of looks scrolls sideways, and Custom (the look the moment
    // anything is changed) is its last tile, so the tile in use is brought
    // into view when the selection changes, not on every edit, which would
    // fight a person scrolling the row by hand.
    var lookShown = null;
    function keepLookInView(id){
      if (id === lookShown) return;
      lookShown = id;
      var row = $('#lk-row'), tile = id === 'custom' ? $('#lk-custom') : (row.querySelector('input[value="' + id + '"]') || {}).parentNode;
      if (tile) rowShow(row, tile);
    }
    // Scrolls a sideways row just far enough to show one of its items.
    function rowShow(row, item){
      if (row.scrollWidth <= row.clientWidth) return;
      var r = row.getBoundingClientRect(), t = item.getBoundingClientRect();
      if (t.left < r.left) row.scrollLeft -= r.left - t.left + 6;
      else if (t.right > r.right) row.scrollLeft += t.right - r.right + 6;
    }
    function syncStatus(){
      var cur = currentLook(draft), n = lookChanges(draft);
      $$('input[name="look"]').forEach(function(i){ if (i.checked !== (i.value === cur)) i.checked = i.value === cur; });
      $('#lk-custom').classList.toggle('on', !cur);
      keepLookInView(cur || 'custom');
      setText($('#lk-custom-d'), cur ? 'Change anything below and the look becomes your own.' : 'Started from ' + look(draft.look).name + ', ' + n + ' change' + (n === 1 ? '' : 's'));
      var ch = changedSections();
      SECTIONS.forEach(function(s){
        var t = $('[data-sec="' + s.id + '"]'), on = ch.indexOf(s.id) >= 0;
        t.classList.toggle('changed', on); setText($('.chg-t', t), on ? ', changed' : '');
        var b = $('[data-reset="' + s.id + '"]'); b.disabled = sectionAtTarget(s.id);
        setText($('#reset-c-' + s.id), resetCaption(s.id));
      });
      ROOMS.forEach(function(r){
        var t = $('#tab-' + r[0]), on = r[0] === 'people' ? ['sheet', 'page', 'hover'].some(function(x){ return ch.indexOf(x) >= 0; }) : r[3].some(function(x){ return ch.indexOf(x) >= 0; });
        t.classList.toggle('changed', on); setText($('.chg-t', t), on ? ', changed' : '');
      });
      tellShell();
      var dirty = ch.length > 0;
      if (dirty) ui.saved = false;
      $('#save').classList.toggle('dirty', dirty);
      $('#savebtn').disabled = !dirty; $('#discard').disabled = !dirty;
      setText($('#sv-t'), dirty ? 'Unsaved changes' : ui.saved ? 'All changes saved' : 'No unsaved changes');
      setText($('#sv-d'), dirty ? 'in ' + listNames(ch) : ui.saved ? 'Everyone in ' + CAMPAIGN + ' now sees this look.' : 'The preview matches what everyone sees.');
      setHTML($('#pv-cap'),
        '<span class="pill">' + IC('i-spark') + esc(cur ? look(cur).name + ' look' : 'Custom, from ' + look(draft.look).name) + '</span>' +
        (draft.motion.reduceAll ? '<span class="pill">' + IC('i-depth') + 'Reduced motion for everyone</span>' : '') +
        '<span>Click any part of the example site to change it. Save changes to show your draft to everyone.</span>');
    }
    function update(){
      if (ui.held){ paintSaved(); return; }
      var theme = previewTheme(), vars = derive(draft, theme);
      fzQueue();
      $$('.pv').forEach(function(el){ setVars(el, vars); });
      renderPreview(theme);
      syncControls(theme);
      syncPeople();
      syncLookTiles(theme);
      syncStatus();
      if (SHELL) toShell();
      kitFrame();
      runMotion();
    }

    /* ---------- The living ring and the comet ----------
       Each trace is four bars, one per edge, each clipped by its own 2px track.
       A bar only ever moves by transform (translate plus a scale for its
       length), sampled from one path function so the four pieces join into a
       single trace that bends round the corners. */
    var ringAnims = new Map();
    function ringStop(hl){ var a = ringAnims.get(hl); if (a){ a.forEach(function(x){ x.cancel(); }); ringAnims.delete(hl); } hl._key = ''; }
    function ringStart(hl, kind, strength){
      ringStop(hl);
      var W = hl.offsetWidth, H = hl.offsetHeight;
      if (!W || !H) return;
      var P = 2 * (W + H), lively = strength === 'lively', TAU = Math.PI * 2, anims = [];
      var traces = kind === 'comet'
        ? [{ c:'a', T:lively ? 8000 : 12000, L0:0.16, Lv:0, pace:0, fp:1, fl:1, ph:0, at:0.3 }]
        : [{ c:'a', T:lively ? 9500 : 14000, L0:0.16, Lv:0.45, pace:0.35, fp:2, fl:3, ph:0, at:0.12 },
           { c:'b', T:lively ? 12500 : 19000, L0:0.12, Lv:0.5, pace:0.4, fp:3, fl:2, ph:0.37, at:0.58 }];
      var tracks = [{ s:'t', o:0, len:W, x:true, fwd:true }, { s:'r', o:W, len:H, x:false, fwd:true }, { s:'b', o:W + H, len:W, x:true, fwd:false }, { s:'l', o:2 * W + H, len:H, x:false, fwd:false }];
      traces.forEach(function(tr){
        function S(p){ return P * (p + tr.pace * Math.sin(TAU * tr.fp * p) / (TAU * tr.fp)); }
        function Lf(p){ return P * tr.L0 * (1 + tr.Lv * Math.sin(TAU * (tr.fl * p + tr.ph))); }
        var Lmax = P * tr.L0 * (1 + tr.Lv);
        tracks.forEach(function(tk){
          var bar = hl.querySelector('.hl-trk.' + tk.s + ' i.' + tr.c);
          if (!bar) return;
          bar.style.setProperty('--lm', Lmax.toFixed(1) + 'px');
          var lo = 0, hi = 1;
          for (var i = 0; i < 40; i++){ var m = (lo + hi) / 2; if (S(m) < tk.o) lo = m; else hi = m; }
          var pe = (lo + hi) / 2, N = 72, kf = [];
          for (var n = 0; n <= N; n++){
            var p = pe + n / N, u = S(p) - tk.o, L = Lf(p), pos = Math.min(u - L, tk.len);
            var off = tk.fwd ? pos : tk.len - pos - L;
            kf.push({ transform:(tk.x ? 'translateX(' : 'translateY(') + off.toFixed(2) + 'px) ' + (tk.x ? 'scaleX(' : 'scaleY(') + (L / Lmax).toFixed(4) + ')' });
          }
          anims.push(bar.animate(kf, { duration:tr.T, iterations:Infinity, iterationStart:((tr.at - pe) % 1 + 1) % 1, easing:'linear' }));
        });
      });
      ringAnims.set(hl, anims);
    }
    // on: play; still: show one paused frame (the option samples at rest).
    function hlMotion(hl, on, still){
      var host = hl.closest('[data-nav]'), eff = host.dataset.nav, row = hl.parentElement;
      var run = on && row.classList.contains('on');
      var key = eff + '|' + host.dataset.strength + '|' + hl.offsetWidth + 'x' + hl.offsetHeight + '|' + (run ? 'run' : 'still');
      if ((run || still) && (eff === 'ring' || eff === 'comet')){
        if (hl._key !== key){
          ringStart(hl, eff, host.dataset.strength); hl._key = key;
          if (!run) (ringAnims.get(hl) || []).forEach(function(a){ a.pause(); a.currentTime = 0; });
        }
      }
      else if (hl._key) ringStop(hl);
      $('.hl-wash', hl).classList.toggle('run', run && eff === 'breathe');
      $('.hl-band', hl).classList.toggle('run', run && eff === 'tide');
    }
    function runMotion(){
      var reduce = reduceAll();
      $$('#preview .hl').forEach(function(hl){ hlMotion(hl, !reduce && !hl.closest('.zp.off') && hl.offsetParent !== null); });
      $$('.nt-s .hl').forEach(function(hl){ var vis = hl.offsetParent !== null; hlMotion(hl, vis && !reducedDevice() && !!hl.closest('.nav-tile.play'), vis && !reducedDevice()); });
      driftSync();
      skySync();
    }

    /* ---------- The moving header, in the example ----------
       The same slide the real header makes (header_motion.js), on the shared
       MotionRest clock, so it rests when nobody is using the page. */
    var drift = null;
    /* ---------- The sky header, in the example ----------
       The campaign's own sky (header_sky.js) when it has a calendar; the
       still night colours behind it otherwise. Its scripts are asked for the
       first time Sky is chosen. Held still under either reduce choice, as the
       real header is. */
    var sky = null, skyAsked = false;
    function skyStop(){ if (sky){ if (sky.run) sky.run.destroy(); sky = null; } $('#d-sky').classList.remove('is-ready'); }
    function skySync(){
      var want = draft.header.bg === 'sky' && !!SKY.calendarId && !!window.Chronicle;
      if (!want){ skyStop(); return; }
      if (!Chronicle.headerSky){
        if (skyAsked || !Chronicle.widgetReady) return;
        skyAsked = true;
        Chronicle.widgetReady('header-sky').then(function(){ if (alive && Chronicle.headerSky) skySync(); });
        return;
      }
      var still = reduceAll();
      if (sky && sky.still === still) return;
      skyStop();
      sky = { run:Chronicle.headerSky.mount($('#d-sky'), { campaignId:CID, calendarId:SKY.calendarId, still:still }), still:still };
    }
    function driftStop(){ if (drift){ if (drift.run) drift.run.destroy(); drift = null; } }
    function driftSync(){
      var el = $('#d-drift'), vertical = draft.header.dir === 'b';
      el.classList.toggle('v', vertical);
      var want = draft.header.bg === 'moving' && !reduceAll() && !!(window.Chronicle && Chronicle.headerMotion);
      if (!want){ driftStop(); return; }
      if (drift && drift.vertical === vertical) return;
      driftStop();
      drift = { run:Chronicle.headerMotion.drive(el, vertical), vertical:vertical };
    }

    /* ---------- One-shot plays: show a motion setting without a pointer ---------- */
    var playTimers = [], playUntil = 0;
    function visibleIn(el){ return el.offsetParent !== null; }
    function play(what){
      playTimers.forEach(clearTimeout); playTimers = [];
      playUntil = Date.now() + 1200;
      var zone = $('#preview .zp:not(.off)');
      if (!zone) return;
      if (what === 'btn'){
        var b = $$('.pbtn.pri', zone).filter(visibleIn).slice(0, 2);
        b.forEach(function(x){ x.classList.add('hov'); });
        playTimers.push(setTimeout(function(){ b.forEach(function(x){ x.classList.add('prs'); inkBloom(x); }); }, 440));
        playTimers.push(setTimeout(function(){ b.forEach(function(x){ x.classList.remove('prs'); }); }, 660));
        playTimers.push(setTimeout(function(){ b.forEach(function(x){ x.classList.remove('hov'); }); }, 1080));
      } else {
        var c = $$('.pcard.lifts', zone).filter(visibleIn).slice(0, 1);
        c.forEach(function(x){ x.classList.add('hov'); });
        playTimers.push(setTimeout(function(){ c.forEach(function(x){ x.classList.remove('hov'); }); }, 950));
      }
    }
    function inkBloom(btn, cx, cy){
      var host = btn.closest('[data-btn]');
      if (!host || host.dataset.btn !== 'ink') return;
      var f = $('.f', btn), ink = $('.ink', f);
      if (!ink){ ink = document.createElement('span'); ink.className = 'ink'; f.insertBefore(ink, f.firstChild); }
      var r = f.getBoundingClientRect(), k = r.width / (f.offsetWidth || 1);
      var x = cx == null ? f.offsetWidth / 2 : (cx - r.left) / k, y = cy == null ? f.offsetHeight / 2 : (cy - r.top) / k;
      var dm = 2 * Math.hypot(Math.max(x, f.offsetWidth - x), Math.max(y, f.offsetHeight - y));
      ink.style.left = x + 'px'; ink.style.top = y + 'px'; ink.style.width = dm + 'px'; ink.style.height = dm + 'px';
      var still = reducedDevice() || (host.closest('#preview') && reduceAll());
      ink.animate(still
        ? [{ opacity:0.24, transform:'translate(-50%, -50%) scale(1)' }, { opacity:0, transform:'translate(-50%, -50%) scale(1)' }]
        : [{ opacity:0.3, transform:'translate(-50%, -50%) scale(0)' }, { opacity:0, transform:'translate(-50%, -50%) scale(1)' }],
        { duration:still ? 380 : 600, easing:'cubic-bezier(.2,.7,.3,1)' });
    }

    /* ---------- Header widgets ----------
       header.widgets is the enabled widgets in order. The list shows those
       first, then the ones that are off; the header holds WIDGET_SLOTS, and a
       full header disables the switches of the rest. */
    var openW = null;
    function widgetDesc(w, d){
      if (w === 'links') return d.header.links.map(function(l){ return l.label.trim(); }).filter(Boolean).join(' · ') || 'No links yet';
      if (w === 'text') return d.header.text.trim() || 'Nothing written yet';
      return WIDGETS[w].desc;
    }
    function wsetBody(w){
      if (w === 'links') return '<span class="wset-l">Links</span>' + draft.header.links.map(function(l, i){
        return '<div class="lrow"><input class="inp" id="wl-' + i + '-label" data-link="' + i + '.label" maxlength="30" placeholder="Name" aria-label="Link ' + (i + 1) + ' name">' +
          '<input class="inp" id="wl-' + i + '-url" data-link="' + i + '.url" maxlength="500" placeholder="/campaigns/… or https://…" aria-label="Link ' + (i + 1) + ' address"></div>';
      }).join('') + '<p class="hint">Everyone who can view the campaign sees these links.</p>';
      return '<label class="wset-l" for="wt-text">Text</label><input class="inp" id="wt-text" maxlength="80" data-wtext="1"><p class="hint">One line, up to 80 characters.</p>';
    }
    function renderWidgets(){
      var d = draft, on = d.header.widgets, full = on.length >= WIDGET_SLOTS, wl = $('#wl');
      var rows = on.concat(WIDGET_ORDER.filter(function(w){ return on.indexOf(w) < 0; }));
      if (openW && on.indexOf(openW) < 0){ openW = null; dropLayer('wset'); }
      var sig = on.join(',') + '|' + openW;
      if (wl._sig !== sig){
        wl._sig = sig;
        wl.innerHTML = rows.map(function(w){
          var W = WIDGETS[w], i = on.indexOf(w), isOn = i >= 0, set = isOn && (w === 'links' || w === 'text');
          return '<div class="wr' + (isOn ? '' : ' off') + '" data-w="' + w + '">' +
            '<input type="checkbox" class="wtog" id="wtog-' + w + '" data-wtog="' + w + '" aria-label="Show ' + W.name + ' in the header"' + (isOn ? ' checked' : '') + (!isOn && full ? ' disabled' : '') + '>' +
            '<label class="wr-t" for="wtog-' + w + '"><b>' + W.name + '</b><span data-wdesc="' + w + '"></span></label>' +
            '<button type="button" class="ib" data-wact="up" data-w="' + w + '" aria-label="Move ' + W.name + ' up"' + (i <= 0 ? ' disabled' : '') + '>' + IC('i-up') + '</button>' +
            '<button type="button" class="ib" data-wact="down" data-w="' + w + '" aria-label="Move ' + W.name + ' down"' + (!isOn || i === on.length - 1 ? ' disabled' : '') + '>' + IC('i-down') + '</button>' +
            (set ? '<button type="button" class="ib" data-wact="set" data-w="' + w + '" aria-expanded="' + (openW === w) + '" aria-controls="wset-' + w + '" aria-label="' + W.name + ' settings">' + IC('i-gear') + '</button>' : '') +
            '</div>' +
            (set ? '<div class="wset" id="wset-' + w + '"' + (openW === w ? '' : ' hidden') + '>' + wsetBody(w) + '</div>' : '');
        }).join('');
      }
      var fullEl = $('#w-full');
      fullEl.classList.toggle('is-full', full);
      setHTML(fullEl, full ? '<b>The header is full: ' + on.length + ' of ' + WIDGET_SLOTS + '.</b> Switch one off to add another.' : 'Showing <b>' + on.length + ' of ' + WIDGET_SLOTS + '</b>. Switch widgets on, and use the arrows to put them in order.');
      rows.forEach(function(w){ setText($('[data-wdesc="' + w + '"]'), widgetDesc(w, d)); });
      d.header.links.forEach(function(l, i){ syncText('#wl-' + i + '-label', l.label); syncText('#wl-' + i + '-url', l.url); });
      syncText('#wt-text', d.header.text);
    }
    function focusW(sel){ var b = $(sel); if (b && !b.disabled){ b.focus(); return true; } return false; }
    // A switch changes the list; the list's sig changes, so the rows are
    // rebuilt and focus is put back on the same switch.
    function widgetToggle(w, want){
      var list = draft.header.widgets.slice(), i = list.indexOf(w), name = WIDGETS[w].name;
      if (want && i < 0){
        if (list.length >= WIDGET_SLOTS){ update(); announce('The header is full: ' + WIDGET_SLOTS + ' of ' + WIDGET_SLOTS + '.'); return; }
        list.push(w);
      } else if (!want && i >= 0){
        list.splice(i, 1);
        if (openW === w){ openW = null; dropLayer('wset'); }
      } else return;
      draft.header.widgets = list;
      update();
      focusW('#wtog-' + w);
      announce(name + (want ? ' added to the header, place ' + list.length + ' of ' + WIDGET_SLOTS + '.' : ' removed from the header.'));
    }
    function widgetAct(act, w){
      if (act === 'set'){ toggleWset(w); return; }
      var list = draft.header.widgets.slice(), i = list.indexOf(w), name = WIDGETS[w].name;
      if (act === 'up' && i > 0){ list.splice(i, 1); list.splice(i - 1, 0, w); }
      else if (act === 'down' && i >= 0 && i < list.length - 1){ list.splice(i, 1); list.splice(i + 1, 0, w); }
      else return;
      draft.header.widgets = list;
      update();
      focusW('[data-wact="' + act + '"][data-w="' + w + '"]') || focusW('[data-wact="' + (act === 'up' ? 'down' : 'up') + '"][data-w="' + w + '"]');
      announce(name + ' moved to place ' + (list.indexOf(w) + 1) + '.');
    }
    function toggleWset(w){
      if (openW === w){ closeWset(true); return; }
      openW = w; renderWidgets();
      pushLayer({ id:'wset', close:closeWset });
      var first = $('#wset-' + w + ' input'); if (first) first.focus();
    }
    function closeWset(restore){
      var w = openW; if (!w) return;
      openW = null; dropLayer('wset'); renderWidgets();
      if (restore) focusW('[data-wact="set"][data-w="' + w + '"]');
    }

    /* ---------- Layers: Escape closes the topmost and returns focus ---------- */
    var layers = [];
    function pushLayer(l){ dropLayer(l.id); layers.push(l); }
    function dropLayer(id){ layers = layers.filter(function(x){ return x.id !== id; }); }

    /* ---------- Your own colour: a hue and a tone, never neon ---------- */
    var pick = null;
    function pickDeep(){ return !!(pick && GROUPS[pick.g].deep); }
    function paintPicker(hex){
      $('#pop-sw').style.setProperty('--c', hex);
      setText($('#pop-hexl'), hex.toUpperCase() + (colourName(hex) !== 'Your colour' ? ' · ' + colourName(hex) : ''));
      var h = +$('#pop-hue').value, t = +$('#pop-tone').value, deep = pickDeep(), hs = [];
      for (var i = 0; i <= 12; i++) hs.push(fromPicker(i * 30, t, deep) + ' ' + (i * 100 / 12).toFixed(1) + '%');
      $('#pop-hue').style.setProperty('--track', 'linear-gradient(to right, ' + hs.join(', ') + ')');
      $('#pop-tone').style.setProperty('--track', 'linear-gradient(to right, ' + fromPicker(h, 0, deep) + ', ' + fromPicker(h, 50, deep) + ', ' + fromPicker(h, 100, deep) + ')');
    }
    function placePop(btn){
      var pop = $('#pop'), r = btn.getBoundingClientRect(), w = pop.offsetWidth, h = pop.offsetHeight, vw = document.documentElement.clientWidth;
      var left = clamp(r.left - 8, 16, vw - w - 16), top = r.bottom + 8;
      if (top + h > window.innerHeight - 72 && r.top - h - 8 > 8) top = r.top - h - 8;
      pop.style.left = left + 'px'; pop.style.top = top + 'px';
    }
    function openPicker(btn){
      var g = btn.dataset.pick, G = GROUPS[g], cur = getP(draft, G.k);
      var start = cur && cur !== 'page' ? cur : (G.follow ? draft.colours.accent : '#1e2a5a');
      pick = { g:g, btn:btn };
      var pp = toPicker(start, pickDeep());
      $('#pop-hue').value = pp.h; $('#pop-tone').value = pp.t; $('#pop-hex').value = start.toUpperCase();
      setText($('#pop-t'), 'Your own colour: ' + G.label);
      paintPicker(start);
      $('#pop-note').hidden = true;
      var pop = $('#pop');
      pop.hidden = false; placePop(btn); void pop.offsetWidth; pop.classList.add('on');
      btn.setAttribute('aria-expanded', 'true');
      pushLayer({ id:'pop', close:closePicker });
      $('#pop-hue').focus();
    }
    function closePicker(restore){
      if (!pick) return;
      var btn = pick.btn, pop = $('#pop');
      pop.classList.remove('on'); btn.setAttribute('aria-expanded', 'false');
      dropLayer('pop'); pick = null;
      setTimeout(function(){ if (!pop.classList.contains('on')) pop.hidden = true; }, 220);
      if (restore) btn.focus();
    }
    function applyPick(hex, typed){
      if (!pick) return;
      var G = GROUPS[pick.g];
      if (pick.g === 'accent' && nearAmber(hex)){
        var keep = getP(draft, G.k), amberNote = $('#pop-note');
        if (typed && keep){ $('#pop-hex').value = keep.toUpperCase(); }
        amberNote.hidden = false;
        setText($('span', amberNote), 'That colour is too close to amber, which marks what only the Director sees. Your previous colour is kept; pick another.');
        return;
      }
      var t = pick.g === 'accent' ? accentTame(hex) : tame(hex, G.deep);
      memo[pick.g] = t.hex; setP(draft, G.k, t.hex);
      update();
      if (typed){ var pp = toPicker(t.hex, G.deep); $('#pop-hue').value = pp.h; $('#pop-tone').value = pp.t; }
      paintPicker(t.hex);
      if (document.activeElement !== $('#pop-hex') || typed) $('#pop-hex').value = t.hex.toUpperCase();
      var note = $('#pop-note');
      note.hidden = !(typed && t.toned);
      if (typed && t.toned) setText($('span', note), t.moved ? 'Moved off the red and green Chronicle uses for warnings and success, so they stay easy to tell apart. This is the closest colour.' : 'Toned down from ' + typed.toUpperCase() + ' so it won’t glare. This is the closest calm colour.');
    }
    function useHex(){
      var v = $('#pop-hex').value.trim(); if (v.charAt(0) !== '#') v = '#' + v;
      if (!/^#[0-9a-f]{6}$/i.test(v)){ var n = $('#pop-note'); n.hidden = false; setText($('span', n), 'Type six letters or numbers after the #, like #5B6BE0.'); return; }
      applyPick(v.toLowerCase(), v);
    }

    /* ---------- Hover cards: only after the pointer rests, gone on leave ---------- */
    var hc = $('#hc'), hcFor = null, hcTimer = 0, hcX = 0, hcY = 0, hcOn = false;
    function btnName(id){ return BTN_STYLES.filter(function(b){ return b[0] === id; })[0][1]; }
    function hcText(key){
      var p = key.split(':'), t = p[0];
      if (t === 'look'){
        var L = look(p[1]), H = headFont(L.type.heading), B = bodyFont(L.type.body);
        return '<b>' + esc(L.name) + '</b><span>' + esc(L.blurb) + '. ' + esc(H[0] === 'same' ? B[1] + ' throughout' : H[1] + ' headings on ' + B[1] + ' text') + ', ' + btnName(L.buttons.style) + ' buttons, ' +
          ELEVATION[L.motion.elevation].name.toLowerCase() + ' depth, ' + SPEEDS[L.motion.speed].name.toLowerCase() + ' motion and the ' + navName(L.nav.style).toLowerCase() + ' highlight.</span>';
      }
      if (t === 'sw'){
        var g = p[1], v = p.slice(2).join(':');
        if (v === 'follow') return '<b>Same as menus and links</b><span>Changes whenever that colour does.</span>';
        if (v === 'page') return '<b>Match the page</b><span>A light header on light pages and a dark one on dark pages.</span>';
        if (v === 'custom') return '';
        var n = '';
        if (g === 'accent' || g === 's1' || g === 's2'){ var d2 = clone(draft); d2.colours[g] = v; n = guardNote(g, d2); }
        return '<b>' + esc(colourName(v)) + ' · ' + v.toUpperCase() + '</b>' + (n ? '<span>' + esc(n) + '</span>' : '');
      }
      if (t === 'nav'){
        var s = NAV_STYLES.filter(function(x){ return x[0] === p[1]; })[0];
        return '<b>' + esc(s[1]) + '</b><span>' + esc(s[3]) + (STILL_OF[s[0]] ? ' With less motion it shows as ' + navName(STILL_OF[s[0]]).toLowerCase() + '.' : '') + '</span>';
      }
      if (t === 'btn'){ var b = BTN_STYLES.filter(function(x){ return x[0] === p[1]; })[0]; return '<b>' + esc(b[1]) + '</b><span>' + esc(b[2]) + '</span>'; }
      if (t === 'menu'){ var mc = MENU_COLOURS.filter(function(x){ return x[0] === p[1]; })[0]; return '<b>' + esc(mc[1]) + '</b><span>' + esc(mc[2]) + '</span>'; }
      return '';
    }
    function hcCtl(el){ return el.matches('input, button') ? el : ($('input, button', el) || el); }
    function hcArm(el, delay){ clearTimeout(hcTimer); hcTimer = setTimeout(function(){ hcShow(el); }, delay); }
    function hcShow(el){
      var html = el.dataset.hc ? hcText(el.dataset.hc) : '';
      if (!html || !document.contains(el) || el.offsetParent === null) return;
      hc.innerHTML = html; hc.hidden = false; hc.classList.remove('now');
      var r = el.getBoundingClientRect(), w = hc.offsetWidth, h = hc.offsetHeight, vw = document.documentElement.clientWidth;
      var left = clamp(r.left + r.width / 2 - w / 2, 12, vw - w - 12), top = r.bottom + 8;
      if (top + h > window.innerHeight - 8) top = r.top - h - 8;
      hc.style.left = left + 'px'; hc.style.top = top + 'px';
      void hc.offsetWidth; hc.classList.add('on'); hcOn = true;
      var c = hcCtl(el); c.setAttribute('aria-describedby', ((c.getAttribute('aria-describedby') || '').replace(/\bhc\b/g, '') + ' hc').trim());
    }
    function hcHide(){
      clearTimeout(hcTimer);
      if (hcOn){ hc.classList.add('now'); hc.classList.remove('on'); hc.hidden = true; hcOn = false; }
      if (hcFor){ var c = hcCtl(hcFor), a = (c.getAttribute('aria-describedby') || '').replace(/\bhc\b/g, '').trim(); if (a) c.setAttribute('aria-describedby', a); else c.removeAttribute('aria-describedby'); }
      hcFor = null;
    }
    on(ROOT, 'pointerover', function(e){
      if (e.pointerType === 'touch') return;
      var el = e.target.closest ? e.target.closest('[data-hc]') : null;
      if (el === hcFor) return;
      hcHide();
      if (!el) return;
      hcFor = el; hcX = e.clientX; hcY = e.clientY; hcArm(el, 520);
    });
    on(ROOT, 'pointermove', function(e){
      if (!hcFor || hcOn || e.pointerType === 'touch') return;
      if (Math.abs(e.clientX - hcX) + Math.abs(e.clientY - hcY) > 4){ hcX = e.clientX; hcY = e.clientY; hcArm(hcFor, 520); }
    });
    on(ROOT, 'pointerout', function(e){ if (hcFor && !(e.relatedTarget && hcFor.contains(e.relatedTarget))) hcHide(); });
    on(document, 'pointerdown', function(){ hcHide(); }, true);
    on(document, 'scroll', function(){ if (hcOn || hcFor) hcHide(); if (pick) placePop(pick.btn); }, { passive:true, capture:true });
    on(ROOT, 'focusin', function(e){
      var el = e.target.closest ? e.target.closest('[data-hc]') : null;
      if (!el || !e.target.matches(':focus-visible')) return;
      hcHide(); hcFor = el; hcArm(el, 700);
    });
    on(ROOT, 'focusout', function(e){ if (hcFor && !(e.relatedTarget && hcFor.contains(e.relatedTarget))) hcHide(); });

    /* ---------- Sections, zoom, page, looks ---------- */
    function announce(msg){ var el = $('#live'); if (!el) return; el.textContent = ''; setTimeout(function(){ el.textContent = msg; }, 30); }
    function settle(){ var f = $('#preview'); f.classList.remove('settle'); void f.offsetWidth; f.classList.add('settle'); }
    function setPage(p){ ui.page = p; $('#dp-' + p).checked = true; update(); }
    function setZoom(z){
      ui.zoom = z; $('#z-' + z).checked = true;
      $$('#preview .zp').forEach(function(p){ var on = p.dataset.z === z; p.classList.toggle('off', !on); p.inert = !on; });
      $('#preview').dataset.zoom = z;
      $$('input[name="dpage"]').forEach(function(i){ i.disabled = z !== 'site'; });
      if (z !== 'site'){ fzHover(null); fzSet(null); }
      kitFrame();
      runMotion();
    }
    function clearErrors(){ $$('.err').forEach(function(e){ e.hidden = true; }); }
    // The example page that suits a section; the others leave the page alone.
    var PAGE_OF = { nav:'city', brand:'dash', sheet:'sheet', page:'city', hover:'city' };
    function selectRoom(id, focus){
      var R = ROOMS.filter(function(r){ return r[0] === id; })[0];
      if (!R) return;
      if (ui.room !== id){
        clearErrors();
        ui.room = id;
        ROOMS.forEach(function(r){
          var on = r[0] === id, t = $('#tab-' + r[0]);
          t.setAttribute('aria-selected', String(on)); t.tabIndex = on ? 0 : -1;
          var p = $('#room-' + r[0]); p.hidden = !on;
          if (on){ p.classList.remove('enter'); void p.offsetWidth; p.classList.add('enter'); }
        });
        if (pick) closePicker(false);
        if (openW) closeWset(false);
        if (ui.zoom !== 'site') setZoom('site');
        var tl = $('#tl'), tab = $('#tab-' + id);
        if (tl.scrollWidth > tl.clientWidth + 1) tl.scrollLeft = tab.offsetLeft - tl.offsetLeft - (tl.clientWidth - tab.offsetWidth) / 2;
        var sec = R[3].length ? (ui.last[id] || R[3][0]) : null;
        if (sec) showSection(sec);
        var pg = (sec && PAGE_OF[sec]) || R[4];
        if (ui.page !== pg) setPage(pg); else update();
        fzQueue();
      }
      setLooks(false);
      syncZoomRow();
      openPanel();
      syncTitle();
      if (focus && $('#tab-' + id).offsetParent) $('#tab-' + id).focus();
      tellShell();
    }
    // tellShell names the open room to Customize's Look tab, and the rooms
    // with unsaved changes for its drawer, since inside the frame the rooms
    // are that drawer rather than tabs here.
    function tellShell(){
      if (!SHELL) return;
      var ch = changedSections(), changed = ROOMS.filter(function(r){
        return r[0] === 'people' ? SHARE_SECS.some(function(x){ return ch.indexOf(x) >= 0; }) : r[3].some(function(x){ return ch.indexOf(x) >= 0; });
      }).map(function(r){ return r[0]; });
      var R = ROOMS.filter(function(r){ return r[0] === ui.room; })[0];
      document.dispatchEvent(new CustomEvent('chronicle:customize-part', { detail:{ area:'look', key:ui.room, label:R ? R[1] : '', changed:changed } }));
    }
    function showSection(id){
      ui.section = id; ui.last[ROOM_OF[id]] = id;
      SECTIONS.forEach(function(s){
        var on = s.id === id, p = $('#panel-' + s.id), c = $('[data-sec="' + s.id + '"]');
        if (p.hidden === on){ p.hidden = !on; if (on){ p.classList.remove('enter'); void p.offsetWidth; p.classList.add('enter'); } }
        c.setAttribute('aria-pressed', String(on));
        if (on && c.parentNode.classList.contains('parts-row')) rowShow(c.parentNode, c);
      });
    }
    function selectSection(id, focus){
      var room = ROOM_OF[id];
      if (!room) return;
      if (ui.room !== room){ ui.last[room] = id; selectRoom(room); }
      if (ui.section !== id){
        clearErrors();
        showSection(id);
        if (pick) closePicker(false);
        if (openW) closeWset(false);
        if (PAGE_OF[id] && ui.page !== PAGE_OF[id]) setPage(PAGE_OF[id]);
        else update();
        fzQueue();
      }
      setLooks(false);
      openPanel();
      if (focus) $('#tab-' + room).focus();
      fzSection(id);
      roomDraw();
    }
    // A pencil mark opens its part as a click on the part does. From the
    // keyboard, focus stays on the mark when it is still drawn, and otherwise
    // moves into the part's settings.
    function openMark(sec, fromKeys){
      selectSection(sec);
      if (!fromKeys) return;
      var m = $('#rm-brush [data-mark="' + sec + '"]');
      if (m){ m.focus({ preventScroll:true }); return; }
      var p = $('#panel-' + sec), f = p && $('button, input, select, textarea, [tabindex="0"]', p);
      if (f) f.focus({ preventScroll:true });
    }
    function chooseLook(id){
      applyLook(draft, id); settle(); update(); fzFlash('*');
      announce('Previewing the ' + look(id).name + ' look. Save changes to use it.');
    }
    function resetSection(sec){
      var t = resetTarget(sec);
      Object.keys(t).forEach(function(k){ setP(draft, k, clone(t[k])); });
      update(); settle(); tidyPictures();
      $('#tab-' + ROOM_OF[sec]).focus();
      toast((sec === 'email' ? 'The email layout' : sectionName(sec)) + (sec === 'brand' || sec === 'email' ? ' is back to what is saved.' : ' is back to the ' + look(draft.look).name + ' look.'));
    }

    /* ---------- The settings panel and the tools at the foot ----------
       The panel is Page layout's slide-out: it comes in from the right edge
       (a sheet from the foot on a phone) when a part is pressed, a room is
       chosen, Looks is pressed or Find lands on a setting. Done and Escape
       put it away. It shows the open part's settings, or the starting looks. */
    // Settings that dress the whole site: the example is not blurred for them.
    var WHOLE = { colours:1, type:1 };
    // The part open on the example: set only while the panel shows a part of a room that has parts.
    function openSec(){
      var r = ROOMS.filter(function(x){ return x[0] === ui.room; })[0];
      return ui.panel && !ui.looks && r && r[3].length ? ui.section : null;
    }
    function fade(el){ if (!el) return; el.classList.remove('enter'); void el.offsetWidth; el.classList.add('enter'); }
    function syncPanel(){
      var p = $('#lk-panel'), ws = $('#lk-ws');
      if (p.classList.contains('open') !== ui.panel){ void p.offsetWidth; p.classList.toggle('open', ui.panel); }
      p.inert = !ui.panel;
      ws.classList.toggle('panel-open', ui.panel);
      if (p.dataset.mode !== (ui.looks ? 'looks' : 'part')){
        p.dataset.mode = ui.looks ? 'looks' : 'part';
        $('#panels').hidden = ui.looks; $('#lk-looks').hidden = !ui.looks;
        fade(ui.looks ? $('#lk-looks') : $('#panels'));
      }
      $('#lk-open').setAttribute('aria-expanded', String(ui.panel && !ui.looks));
      $('#lk-looks-btn').setAttribute('aria-pressed', String(ui.panel && ui.looks));
      syncTitle();
      measure();
      roomDraw();
    }
    // Inside the frame the rooms are the frame's tabs, so the panel names the
    // open room instead of repeating them.
    function syncTitle(){
      var R = ROOMS.filter(function(r){ return r[0] === ui.room; })[0];
      $('#lk-ptitle').textContent = ui.looks ? 'Looks' : (R ? R[1] : '');
    }
    function openPanel(){ if (ui.panel) return; ui.panel = true; syncPanel(); }
    function closePanel(){
      if (!ui.panel) return;
      var had = $('#lk-panel').contains(document.activeElement);
      if (pick) closePicker(false);
      if (openW) closeWset(false);
      ui.panel = false; syncPanel();
      if (had) $('#lk-open').focus();
    }
    function setLooks(on){ if (ui.looks === on) return; ui.looks = on; syncPanel(); }
    // Settings in the dock opens (or puts away) the room's settings; Looks shows the starting looks.
    function toggleSettings(){
      if (ui.panel && !ui.looks){ closePanel(); return; }
      setLooks(false); openPanel(); syncPanel();
      var t = $('#tab-' + ui.room); if (t && t.offsetParent && !phone()) t.focus();
    }
    function toggleLooks(){
      if (ui.panel && ui.looks){ closePanel(); return; }
      setLooks(true); openPanel(); syncPanel();
      var c = $('#lk-row input:checked') || $('#lk-row input'); if (c && !phone()) c.focus();
    }
    // Pieces and Type only mean something for colours, type and buttons.
    function syncZoomRow(){ $('#lk-zoom').hidden = ui.room !== 'style'; }
    // A swipe down on the sheet's grab line puts it away, on a phone.
    function sheetSwipe(e){
      var strip = e.target.closest && e.target.closest('.lk-ph');
      if (!strip || e.pointerType === 'mouse' || !phone()) return;
      var y0 = e.clientY, moved = false;
      function end(ev){
        document.removeEventListener('pointermove', mv);
        document.removeEventListener('pointerup', end);
        document.removeEventListener('pointercancel', end);
        if (!moved || ev.clientY - y0 < 40) return;
        closePanel();
        // The press that ended the swipe must not also click a tab.
        var stop = function(c){ c.stopPropagation(); c.preventDefault(); };
        document.addEventListener('click', stop, true);
        setTimeout(function(){ document.removeEventListener('click', stop, true); }, 0);
      }
      function mv(ev){ if (Math.abs(ev.clientY - y0) > 8) moved = true; }
      document.addEventListener('pointermove', mv);
      document.addEventListener('pointerup', end);
      document.addEventListener('pointercancel', end);
    }
    // Hold to see saved: while the button is held the example shows the saved
    // look; the draft and its controls are untouched, and release returns.
    function paintSaved(){
      var keep = draft, theme = previewTheme();
      draft = saved;
      try {
        var vars = derive(saved, theme);
        $$('.pv').forEach(function(el){ setVars(el, vars); });
        renderPreview(theme);
        runMotion();
        if (kf) kf.set({ on:kf.active(), kit:saved.page.kit, saved:saved.page.kit, theme:theme, unsaved:false });
      } finally { draft = keep; }
    }
    function holdStart(){
      if (ui.held) return;
      ui.held = true;
      $('#lk-hold').setAttribute('aria-pressed', 'true');
      $('#lk-held').hidden = false;
      paintSaved();
      announce('Showing the look as it is saved. Let go to come back to your draft.');
    }
    function holdEnd(){
      if (!ui.held) return;
      ui.held = false;
      $('#lk-hold').setAttribute('aria-pressed', 'false');
      $('#lk-held').hidden = true;
      update();
      announce('Back to your draft.');
    }
    function holdWire(){
      var b = $('#lk-hold');
      b.addEventListener('pointerdown', function(e){
        if (e.button) return;
        try { b.setPointerCapture(e.pointerId); } catch (x) { /* a release outside still ends it below */ }
        holdStart();
      });
      ['pointerup', 'pointercancel', 'lostpointercapture'].forEach(function(n){ b.addEventListener(n, holdEnd); });
      b.addEventListener('keydown', function(e){ if ((e.key === ' ' || e.key === 'Enter') && !e.repeat){ e.preventDefault(); holdStart(); } });
      b.addEventListener('keyup', function(e){ if (e.key === ' ' || e.key === 'Enter'){ e.preventDefault(); holdEnd(); } });
      b.addEventListener('blur', holdEnd);
      b.addEventListener('contextmenu', function(e){ e.preventDefault(); });
    }

    /* ---------- Inside Customize's frame ---------- */
    // The look's section of the one draft: the editor's own state, the
    // shape PUT /appearance takes (what Save applies), and the save bar's
    // lines. Absent while the draft matches what is saved.
    function shellValue(){
      var ch = changedSections();
      if (!ch.length) return null;
      var base = '/campaigns/' + encodeURIComponent(CID) + '/customize/look#';
      var lines = ch.map(function(id){ return { label:'Look: ' + sectionName(id), href:base + id }; });
      // Picking a whole look sets many sections at once; until something is
      // changed by hand it is one change, named for the look.
      if (draft.look !== saved.look && matchesLook(draft, draft.look)){
        var own = ch.filter(function(id){ return SEC_KEYS[id].some(function(k){ return LOOK_KEYS.indexOf(k) >= 0; }); });
        if (own.length){
          lines = [{ label:'the ' + look(draft.look).name + ' look', href:base + own[0] }].concat(lines.filter(function(l, i){ return own.indexOf(ch[i]) < 0; }));
        }
      }
      return { draft:draft, input:toInput(draft), _changes:lines };
    }
    function toShell(){
      var v = shellValue(), sig = JSON.stringify(v);
      if (sig === shellSent) return;
      shellSent = sig;
      shellSet(v);
    }
    // The frame changed the draft (Undo, Redo, Discard, Save): show it.
    function fromShell(e){
      var d = e.detail || {};
      if (!alive) return;
      if (d.reason === 'publish'){
        if ((d.applied || []).indexOf('look') < 0) return;
        // A change made while the Save was on its way is still in the draft,
        // so what was saved is the look as it was sent.
        var sent = d.sent && d.sent.look && d.sent.look.draft;
        saved = sent ? fromServer(sent) : clone(draft); BASE = clone(saved); lookTileTheme = null; ui.saved = true;
        shellSent = JSON.stringify((d.draft && d.draft.look) || null); update();
        refreshSite();
        return;
      }
      var held = d.draft && d.draft.look;
      clearErrors();
      if (pick) closePicker(false);
      draft = held && held.draft ? fromServer(held.draft) : clone(saved);
      shellSent = JSON.stringify(shellValue());
      update(); settle();
    }
    function sectionFromHash(){
      var t = hashTarget(location.hash);
      if (!t) return;
      if (t.sec) selectSection(t.sec, true); else selectRoom(t.room, true);
    }

    /* ---------- Save, Discard, Undo ---------- */
    var toastT = 0;
    function toast(msg, undo){
      var el = $('#toast');
      setText($('#toast-t'), msg); $('#toast-undo').hidden = !undo;
      el.classList.add('on'); clearTimeout(toastT);
      toastT = setTimeout(function(){ el.classList.remove('on'); }, undo ? 6500 : 3400);
    }
    // The draft in the shape PUT /campaigns/:id/appearance takes.
    function pic(v){ return v && v !== 'none' ? v : ''; }
    function toInput(d){
      var h = d.header, bg = h.bg === 'solid' ? (h.solid === 'page' ? '' : 'solid') : h.bg;
      var drift = bg === 'gradient' || bg === 'moving', sb = d.sidebar;
      return {
        look:d.look,
        brand:{ name:d.brand.name.trim(), logo:pic(d.brand.logo), welcome:d.brand.welcome, backdrop:pic(d.brand.backdrop) },
        header:{ bg:bg, height:h.height, color:bg === 'solid' ? h.solid : '', from:drift ? h.from : '', to:drift ? h.to : '',
          dir:drift ? 'to-' + h.dir : '', image:bg === 'image' ? pic(h.image) : '', scrim:h.scrim,
          widgets:h.widgets.slice(), links:h.links.filter(function(l){ return l.label.trim() || l.url.trim(); }), text:h.text },
        colours:{ accent:d.colours.accent, s1:d.colours.s1 || '', s2:d.colours.s2 || '', page:d.colours.page, contrast:d.colours.contrast },
        nav:clone(d.nav), type:clone(d.type), buttons:clone(d.buttons), icons:clone(d.icons), motion:clone(d.motion), hover:clone(d.hover), sheet:clone(d.sheet), page:clone(d.page), access:clone(d.access),
        email:clone(d.email),
        builder:clone(d.builder),
        // The companion of each choice is sent only while that choice is
        // selected, so nothing stale is stored.
        sidebar:{ colour:d.colours.sidebar, own:d.colours.sidebar === 'own' ? sb.own : '', corner:sb.corner,
          subtitle:sb.corner === 'subtitle' ? sb.subtitle.trim() : '', banner:sb.corner === 'banner' ? pic(sb.banner) : '',
          glow:sb.glow, glowColour:sb.glow === 'own' ? sb.glowColour : '' }
      };
    }
    // A problem the page can name before asking the server: it opens the
    // section and says what is missing, next to the setting.
    function preSaveProblem(d){
      if (d.header.bg === 'image' && !pic(d.header.image)) return ['header', 'header-image-e', 'Choose a picture for the header, or pick another background.'];
      if (d.sidebar.corner === 'banner' && !pic(d.sidebar.banner)) return ['sidebar', 'sidebar-banner-e', 'Choose a picture for the banner, or pick another corner.'];
      var bad = d.header.links.filter(function(l){ return l.label.trim() && !l.url.trim(); })[0];
      if (bad && d.header.widgets.indexOf('links') >= 0) return ['header', null, 'The link “' + bad.label.trim() + '” needs an address.'];
      return null;
    }
    // Pictures uploaded on this page but used by no state worth keeping are
    // deleted from the media library. The server re-checks everything
    // (ownership, and the saved look still using it), so this only tidies;
    // failures are ignored and the file simply stays.
    function pictureNames(d){ return d ? [d.brand.logo, d.brand.backdrop, d.header.image, d.sidebar.banner] : []; }
    function tidyPictures(){
      // A kept draft can bring any picture back later (Undo, another visit),
      // so inside the frame nothing is tidied. TODO(#1361): tidy once the
      // frame can say which pictures no draft or Undo step still holds.
      if (SHELL) return;
      var keep = {};
      [draft, saved, undoDraft].forEach(function(d){ pictureNames(d).forEach(function(n){ keep[n] = true; }); });
      Object.keys(uploaded).forEach(function(n){
        if (keep[n]) return;
        delete uploaded[n];
        try {
          Chronicle.apiFetch('/campaigns/' + encodeURIComponent(CID) + '/appearance/picture?name=' + encodeURIComponent(n), { method:'DELETE', csrfToken:CSRF })
            .catch(function(){});
        } catch (_) { /* tidying is best effort */ }
      });
    }
    // Send me a test: the server renders a sample invite in the picked layout
    // and the draft's colour, and sends it to the owner's own address.
    var testing = false;
    function sendTestEmail(btn){
      if (testing) return;
      var err = $('#em-test-e');
      err.hidden = true; testing = true; btn.disabled = true; btn.setAttribute('aria-busy', 'true');
      setText($('#em-test-h'), 'Sending…');
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(CID) + '/appearance/email-test', { method:'POST', body:{ layout:draft.email.layout, accent:draft.colours.accent }, csrfToken:CSRF })
        .then(function(res){
          return res.json().then(function(b){ return { ok:res.ok, b:b || {} }; }, function(){ return { ok:res.ok, b:{} }; });
        })
        .catch(function(){ return { ok:false, b:{ message:'Chronicle could not be reached. Try again in a moment.' } }; })
        .then(function(r){
          testing = false; btn.disabled = false; btn.removeAttribute('aria-busy');
          if (!alive) return;
          setText($('#em-test-h'), 'Sends a sample invite in the layout and colour picked here to your own email address, before you save. Its answer links go nowhere.');
          if (r.ok){ toast('Test sent to ' + (r.b.to || 'your email address') + '.'); return; }
          err.hidden = false; err.textContent = r.b.message || r.b.error || 'The test could not be sent.';
        });
    }
    var saving = false;
    function doSave(){
      if (saving) return;
      clearErrors();
      var p = preSaveProblem(draft);
      if (p){
        selectSection(p[0]);
        if (p[1]){ var e = $('#' + p[1]); e.hidden = false; e.textContent = p[2]; }
        toast(p[2]);
        return;
      }
      var sent = clone(draft);
      saving = true; $('#savebtn').disabled = true; setText($('#sv-t'), 'Saving…');
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(CID) + '/appearance', { method:'PUT', body:toInput(sent), csrfToken:CSRF })
        .then(function(res){
          if (res.ok) return null;
          return res.json().then(function(b){ return (b && (b.message || b.error)) || 'Saving failed.'; }, function(){ return 'Saving failed.'; });
        })
        .catch(function(){ return 'Chronicle could not be reached. Your draft is still here.'; })
        .then(function(problem){
          saving = false;
          if (!alive) return;
          if (problem){ update(); toast('Not saved: ' + problem); return; }
          saved = sent; BASE = clone(sent); lookTileTheme = null;
          ui.saved = true; undoDraft = null; update(); tidyPictures();
          toast('Saved. Everyone in ' + CAMPAIGN + ' now sees this look.');
          refreshSite();
        });
    }
    // The thrown-away draft stays restorable while the Undo toast shows, so
    // its pictures are only tidied once that window has closed.
    var discardT = 0;
    function doDiscard(){
      clearErrors(); undoDraft = clone(draft); draft = clone(saved); if (pick) closePicker(false); update(); settle(); toast('Changes thrown away.', true); $('#tab-' + ui.room).focus();
      var mine = undoDraft; clearTimeout(discardT);
      discardT = setTimeout(function(){ if (undoDraft === mine){ undoDraft = null; tidyPictures(); } }, 7000);
    }
    function doUndo(){ if (!undoDraft) return; clearTimeout(discardT); draft = undoDraft; undoDraft = null; update(); settle(); toast('Your changes are back.'); }

    /* ---------- Pictures ---------- */
    var UPLOAD_KIND = { 'brand.logo':'logo', 'brand.backdrop':'backdrop', 'header.image':'header', 'sidebar.banner':'menu' };
    var upKey = null, LIMITS = { 'brand.logo':[1, 'The logo'], 'brand.backdrop':[4, 'The backdrop'], 'header.image':[1.5, 'The header'], 'sidebar.banner':[1.5, 'The banner'] };
    function onFile(input){
      var f = input.files && input.files[0], k = upKey;
      if (!f || !k) return;
      var err = $('#' + k.replace('.', '-') + '-e'), lim = LIMITS[k];
      if (!/^image\//.test(f.type)){ err.hidden = false; err.textContent = 'That file is not a picture. Choose a PNG, JPG, GIF or WebP.'; return; }
      if (f.size > lim[0] * 1048576){ err.hidden = false; err.textContent = 'That picture is ' + (f.size / 1048576).toFixed(1) + ' MB. ' + lim[1] + ' takes pictures up to ' + lim[0] + ' MB.'; return; }
      err.hidden = true;
      // Stored now so the preview can show it; the campaign only uses it once
      // the draft holding it is saved.
      var fd = new FormData();
      fd.append('kind', UPLOAD_KIND[k]); fd.append('file', f);
      var btn = $('[data-up="' + k + '"]'); btn.disabled = true;
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(CID) + '/appearance/picture', { method:'POST', body:fd, csrfToken:CSRF })
        .then(function(res){
          return res.json().then(function(b){ return { ok:res.ok, b:b }; }, function(){ return { ok:false, b:null }; });
        })
        .catch(function(){ return { ok:false, b:{ message:'Chronicle could not be reached.' } }; })
        .then(function(r){
          if (!alive) return;
          btn.disabled = false;
          if (!r.ok || !r.b || !r.b.name){ err.hidden = false; err.textContent = (r.b && (r.b.message || r.b.error)) || 'That picture could not be uploaded.'; return; }
          PICS[r.b.name] = r.b.url; uploaded[r.b.name] = true;
          setP(draft, k, r.b.name); update(); announce('Picture added to your draft.'); tidyPictures();
        });
    }
    function showPencil(){
      setZoom('site');
      var p = $('#d-pen'); p.classList.remove('pulse'); void p.offsetWidth; p.classList.add('pulse');
      clearTimeout(p._t); p._t = setTimeout(function(){ p.classList.remove('pulse'); }, 3800);
      toast('Use the pencil beside your campaign’s name at the top of the menu.');
    }

    /* ---------- Events ---------- */
    on(ROOT, 'change', function(e){
      var t = e.target;
      if (t.name === 'look'){ if (t.checked) chooseLook(t.value); return; }
      if (t.name === 'zoom'){ setZoom(t.value); return; }
      if (t.name === 'dpage'){ setPage(t.value); return; }
      if (t.name === 'ptheme'){ ui.ptheme = t.value; update(); return; }
      if (t.id === 'file'){ onFile(t); return; }
      if (t.dataset.wtog){ widgetToggle(t.dataset.wtog, t.checked); return; }
      var k = t.dataset.k, v;
      if (!k) return;
      if (t.type === 'checkbox') v = t.checked;
      else if (t.type === 'radio'){ if (!t.checked) return; v = t.value === '__follow' ? null : t.value === '__custom' ? customValue(t.dataset.g) : t.value; }
      else return;
      setP(draft, k, v);
      update();
      fzFlash(k);
      if (k === 'buttons.style') play('btn');
      else if (k === 'motion.elevation' || k === 'motion.speed') play('card');
    });
    on(ROOT, 'input', function(e){
      var t = e.target;
      if (t.dataset.k && (t.type === 'text' || t.tagName === 'TEXTAREA')){ setP(draft, t.dataset.k, t.value); update(); fzFlash(t.dataset.k); }
      else if (t.dataset.link){ var p = t.dataset.link.split('.'); draft.header.links[+p[0]][p[1]] = t.value; update(); }
      else if (t.dataset.wtext){ draft.header.text = t.value; update(); }
      else if (t.id === 'pop-hue' || t.id === 'pop-tone') applyPick(fromPicker(+$('#pop-hue').value, +$('#pop-tone').value, pickDeep()));
    });
    on(ROOT, 'click', function(e){
      var t = e.target.closest ? e.target.closest('button') : null;
      if (!t) return;
      if (t.getAttribute('role') === 'tab'){ setLooks(false); selectRoom(t.id.slice(4)); return; }
      if (t.dataset.sec){ selectSection(t.dataset.sec); return; }
      if (t.dataset.mark){ openMark(t.dataset.mark, e.detail === 0); return; }
      if (t.dataset.quick){ quickSetup(t.dataset.quick); return; }
      if (t.dataset.viewas){ ui.viewAs = t.dataset.viewas; update(); return; }
      if (t.dataset.open){
        // A People row opens the part that holds its setting; say so, since the
        // room changes under the pointer.
        var to = t.dataset.open, rm = ROOMS.filter(function(r){ return r[0] === ROOM_OF[to]; })[0];
        selectSection(to, true);
        if (rm) toast('Opened ' + sectionName(to) + ' in ' + rm[1] + '.');
        return;
      }
      if (t.dataset.reset){ resetSection(t.dataset.reset); return; }
      if (t.dataset.pick){ if (pick && pick.btn === t) closePicker(true); else { if (pick) closePicker(false); openPicker(t); } return; }
      if (t.dataset.up){ upKey = t.dataset.up; $('#file').value = ''; $('#file').click(); return; }
      if (t.dataset.rm){ setP(draft, t.dataset.rm, 'none'); $('#' + t.dataset.rm.replace('.', '-') + '-e').hidden = true; update(); tidyPictures(); announce('Picture removed from your draft.'); return; }
      if (t.dataset.wact){ widgetAct(t.dataset.wact, t.dataset.w); return; }
      switch (t.id){
        case 'savebtn': doSave(); break;
        case 'discard': doDiscard(); break;
        case 'toast-undo': doUndo(); break;
        case 'n-edit': showPencil(); break;
        case 'pop-done': closePicker(true); break;
        case 'pop-use': useHex(); break;
        case 'fz-all': fzSet(null); $('#tab-' + ui.room).focus(); break;
        case 'em-test-btn': sendTestEmail(t); break;
        case 'lk-open': toggleSettings(); break;
        case 'lk-looks-btn': toggleLooks(); break;
        case 'lk-x': closePanel(); break;
      }
    });
    // Escape anywhere in the workshop closes the topmost thing: a hover card or
    // a picker first, then a zoom, then the panel. Escape in a text field is
    // the field's own, and a menu or dialog of the frame's (Find, a drawer)
    // closes itself first.
    on(document, 'keydown', function(e){
      if (e.key !== 'Escape' || e.defaultPrevented || !ROOT.isConnected) return;
      var t = e.target;
      if (t && t.closest && !ROOT.contains(t) && t.closest('[role="dialog"], [role="menu"], .czs-drawer')) return;
      if (document.querySelector('.czs-drawer:not([hidden])')) return;
      if (hcOn){ hcHide(); e.preventDefault(); return; }
      var top = layers[layers.length - 1];
      if (top){ e.preventDefault(); top.close(true); return; }
      if (t && t.matches && t.matches('textarea, select, [contenteditable="true"], input:not([type="radio"]):not([type="checkbox"]):not([type="range"]):not([type="button"])')) return;
      if (ui.focus){ e.preventDefault(); fzSet(null); return; }
      if (ui.panel){ e.preventDefault(); closePanel(); }
    });
    on(ROOT, 'keydown', function(e){
      if (e.target.id === 'pop-hex' && e.key === 'Enter'){ e.preventDefault(); useHex(); return; }
      if (e.target.getAttribute && e.target.getAttribute('role') === 'tab'){
        var ids = ROOMS.map(function(r){ return r[0]; }), i = ids.indexOf(e.target.id.slice(4)), n = null;
        if (e.key === 'ArrowDown' || e.key === 'ArrowRight') n = (i + 1) % ids.length;
        else if (e.key === 'ArrowUp' || e.key === 'ArrowLeft') n = (i - 1 + ids.length) % ids.length;
        else if (e.key === 'Home') n = 0;
        else if (e.key === 'End') n = ids.length - 1;
        if (n != null){ e.preventDefault(); selectRoom(ids[n], true); }
      }
    });
    on(document, 'pointerdown', function(e){
      if (pick && !$('#pop').contains(e.target) && !pick.btn.contains(e.target)) closePicker(false);
    });
    $('#pop').addEventListener('focusout', function(e){
      var to = e.relatedTarget;
      if (pick && to && !$('#pop').contains(to) && to !== pick.btn) closePicker(false);
    });

    /* ---------- Sizes: the workshop and the example's scale ----------
       The workshop fills the window below Customize's bar. The example is
       the largest 880 by 520 site that fits left of the panel (or above the
       sheet on a phone), with room kept at the foot for the tools and the
       save bar, so it never jumps when the save bar appears. */
    var mqPhone = window.matchMedia ? matchMedia('(max-width: 640px)') : null;
    function phone(){ return mqPhone ? mqPhone.matches : window.innerWidth <= 640; }
    function measure(){
      var ws = $('#lk-ws'), work = $('#pv-col'), wrap = $('#site-wrap');
      if (!ws || !work || !wrap) return;
      var top = ws.getBoundingClientRect().top + window.scrollY;
      var h = Math.max(440, window.innerHeight - top);
      ws.style.setProperty('--lk-h', h.toFixed(0) + 'px');
      var cs = getComputedStyle(work), px = parseFloat(cs.paddingLeft) + parseFloat(cs.paddingRight), py = parseFloat(cs.paddingTop) + parseFloat(cs.paddingBottom);
      // The caption under the example, and the kit frame's label and links, need a line or two.
      var aw = work.clientWidth - px, ah = work.clientHeight - py - 44;
      var k = clamp(Math.min(aw / 880, ah / 520), 0.3, 1.3);
      if (!isFinite(k)) return;
      var kv = k.toFixed(4);
      work.style.setProperty('--k', kv);
      wrap.style.setProperty('--k', kv);
      fzQueue();
    }

    /* ---------- Style kits on one of your own pages ----------
       While the Pages part is open and the page look is Material, the
       example is one of the owner's pages in a frame wearing the draft's kit
       (look_kit_frame.js); everywhere else the example site stays. The
       frame is made the first time it is wanted and kept. */
    var kf = null;
    function kitFrame(){
      var on = ui.room === 'pages' && ui.section === 'page' && ui.zoom === 'site' && draft.page.look === 'annals';
      if (!kf){
        if (!on || !Chronicle.lookKitFrame || !Chronicle.kitTry) return;
        kf = Chronicle.lookKitFrame({ pvw:$('#pv-col .pvw'), preview:$('#preview'), cid:CID });
      }
      var ch = changedSections();
      kf.set({ on:on, kit:draft.page.kit, saved:saved.page.kit, theme:previewTheme(), unsaved:ch.indexOf('colours') >= 0 || ch.indexOf('type') >= 0 });
      if (on){ fzHover(null); fzSet(null); }
      $$('input[name="dpage"]').forEach(function(i){ i.disabled = ui.zoom !== 'site' || on; });
    }
    // The hint names the brush's try-out only while the owner's brush is on.
    function kfBrushHint(){
      return document.querySelector('#app-topbar [data-widget="customize-brush"]') ?
        ' To walk your pages in a kit, use Try a style kit here on the brush at the top of any page.' : '';
    }

    /* ---------- Click to focus ----------
       Each section owns some parts of the example site. Pointing outlines
       them, a click opens the section and zooms in, Whole site zooms out.
       A changed setting flashes the parts it touched. */
    var FZ = {
      brand:  { dash:['.s-brand', '#d-banner'], city:['.s-brand'], tip:'Your name, logo, welcome and backdrop' },
      header: { all:['.s-hdr'], tip:'The bar across the top' },
      sidebar:{ all:['.s-sb'], tip:'The menu’s colour and top-left corner' },
      nav:    { all:['.s-list'], tip:'How the menu shows where you are' },
      colours:{ all:['.p-link', '.chipe', '.tag', '.tev'], tip:'Links, events, tags and timeline marks' },
      type:   { dash:['.d-title .h1', '.c-h'], city:['.e-head', '.e-body p'], tip:'Headings and text' },
      buttons:{ all:['.pbtn'], tip:'Every button' },
      icons:  { all:['.s-row .ic.kic', '.s-row .dot.kic', '.pv-ic'], tip:'Category icons' },
      motion: { all:['.pcard'], tip:'Cards and how they lift' },
      sheet:  { all:['#d-sheet'], tip:'Every character sheet' },
      page:   { all:['.e-body', '.d-grid'], tip:'How pages draw their sections' },
      hover:  { all:['.e-hc'], tip:'The card that opens when you point at a link' }
    };
    // Most specific first: a button inside a card is a button.
    var FZ_HIT = [['.pbtn', 'buttons'], ['.s-row .ic.kic, .s-row .dot.kic, .pv-ic', 'icons'], ['.e-hc', 'hover'], ['.p-link, .chipe, .tag, .tev', 'colours'],
      ['.h1, .c-h, .e-head, .e-body p', 'type'], ['.s-bnr, .s-bsub', 'sidebar'], ['.s-brand, #d-banner', 'brand'], ['.s-hdr', 'header'], ['.s-list', 'nav'], ['.s-sb', 'sidebar'],
      ['.pcard', 'motion'], ['[data-sheet]', 'sheet'], ['.e-body, .d-grid', 'page'], ['.s-page', 'colours']];
    var FZ_OF = { brand:'brand', header:'header', sidebar:'sidebar', nav:'nav', colours:'colours', type:'type', buttons:'buttons', icons:'icons', motion:'motion', sheet:'sheet', page:'page', hover:'hover' };
    var fzLock = false, fzLastFlash = {}, fzRaf = 0, fzHovSec = null;
    function fzSite(){ return $('#site-wrap .site'); }
    function fzRects(sec){
      // A section with no parts on the example (People, Hover tiles on some
      // pages) has nothing to outline.
      var site = fzSite(), F = FZ[sec], sel = F && (F[ui.page] || F.all), out = [];
      if (!site || !sel) return out;
      var sr = site.getBoundingClientRect(), s = sr.width / 880;
      if (!s) return out;
      sel.forEach(function(q){
        $$(q, site).forEach(function(el){
          if (el.offsetParent === null || el.closest('.s-page[hidden]')) return;
          var r = el.getBoundingClientRect(); if (!r.width || !r.height) return;
          var x = (r.left - sr.left) / s, y = (r.top - sr.top) / s, w = r.width / s, h = r.height / s;
          var x2 = Math.min(880, x + w), y2 = Math.min(520, y + h); x = Math.max(0, x); y = Math.max(0, y);
          if (x2 - x > 1 && y2 - y > 1) out.push({ x:x, y:y, w:x2 - x, h:y2 - y });
        });
      });
      return out;
    }
    function fzUnion(rs){
      var x = Infinity, y = Infinity, X = -Infinity, Y = -Infinity;
      rs.forEach(function(r){ x = Math.min(x, r.x); y = Math.min(y, r.y); X = Math.max(X, r.x + r.w); Y = Math.max(Y, r.y + r.h); });
      return { x:x, y:y, w:X - x, h:Y - y };
    }
    function fzRectsSVG(rs, pad, rad){
      return rs.map(function(r){
        return '<rect x="' + (r.x - pad).toFixed(1) + '" y="' + (r.y - pad).toFixed(1) + '" width="' + (r.w + pad * 2).toFixed(1) + '" height="' + (r.h + pad * 2).toFixed(1) + '" rx="' + rad + '"/>';
      }).join('');
    }
    function fzHoles(rs, pad){
      return 'M0 0H880V520H0Z' + rs.map(function(r){
        var x = r.x - pad, y = r.y - pad, w = r.w + pad * 2, h = r.h + pad * 2;
        return 'M' + x.toFixed(1) + ' ' + y.toFixed(1) + 'h' + w.toFixed(1) + 'v' + h.toFixed(1) + 'h' + (-w).toFixed(1) + 'Z';
      }).join('');
    }
    function fzK(){ return parseFloat($('#site-wrap').style.getPropertyValue('--k')) || 0.6; }
    // The example zooms only when the parts are small enough to be worth it.
    function fzZoom(rs){
      var site = fzSite(), k = fzK();
      if (!rs || !rs.length){ site.style.transform = ''; return; }
      var u = fzUnion(rs), pad = 22, f = Math.min(880 / (u.w + pad * 2), 520 / (u.h + pad * 2), 1.8);
      if (f < 1.12){ site.style.transform = ''; return; }
      var tx = clamp(440 - (u.x + u.w / 2) * f, 880 - 880 * f, 0), ty = clamp(260 - (u.y + u.h / 2) * f, 520 - 520 * f, 0);
      site.style.transform = 'scale(' + k + ') translate(' + tx.toFixed(1) + 'px, ' + ty.toFixed(1) + 'px) scale(' + f.toFixed(3) + ')';
    }
    // Rects are measured with no zoom applied, so a redraw never chases its own transform.
    // fzBare runs a batch of measuring with the zoom lifted. It touches the
    // transform only when there is one, and once per batch, because each lift
    // and restore costs a layout of the whole page; on a slow machine a layout
    // per part kept the page too busy to answer clicks.
    function fzBare(fn){
      var site = fzSite(), t = site.style.transform, tr = site.style.transition;
      if (!t) return fn();
      site.style.transition = 'none'; site.style.transform = '';
      try { return fn(); }
      finally { site.style.transform = t; void site.offsetWidth; site.style.transition = tr; }
    }
    function fzMeasure(sec){ return fzBare(function(){ return fzRects(sec); }); }
    function fzDraw(){
      var svg = $('#fz'), sec = ui.focus;
      if (!svg) return;
      if (!sec || ui.zoom !== 'site'){ svg.classList.remove('on'); $('#fz-bar').classList.remove('on'); $('#fz-bar').inert = true; fzZoom(null); return; }
      var rs = fzMeasure(sec);
      $('.fz-dim', svg).setAttribute('d', fzHoles(rs, 4));
      setHTML($('.fz-ring', svg), fzRectsSVG(rs, 4, 6));
      svg.classList.add('on');
      setText($('#fz-name'), sectionName(sec));
      $('#fz-bar').classList.add('on'); $('#fz-bar').inert = false;
      fzZoom(rs);
    }
    function fzQueue(){ cancelAnimationFrame(fzRaf); fzRaf = requestAnimationFrame(function(){ fzDraw(); roomDraw(); if (fzHovSec) fzHover(fzHovSec, true); }); }
    function fzSet(sec){
      ui.focus = sec;
      if (sec && ui.section !== sec){ fzLock = true; selectSection(sec); fzLock = false; }
      fzDraw();
      if (sec) announce('Showing ' + sectionName(sec) + ' in the example site. Press Escape for the whole site.');
    }
    // Opening a section from its tab keeps a focus going, or briefly shows its parts.
    function fzSection(id){
      if (fzLock) return;
      if (ui.focus){ ui.focus = FZ[id] ? id : null; fzQueue(); }
      else if (ui.zoom === 'site') fzFlash(id + '.');
    }
    function fzFlash(k){
      if (ui.zoom !== 'site' || reduceAll()) return;
      var secs = k === '*' ? [] : [k === 'colours.sidebar' ? 'sidebar' : FZ_OF[String(k).split('.')[0]]];
      secs.forEach(function(sec){
        if (!sec || Date.now() - (fzLastFlash[sec] || 0) < 900) return;
        fzLastFlash[sec] = Date.now();
        requestAnimationFrame(function(){
          var g = $('#fz .fz-flash'), rs = fzMeasure(sec);
          g.innerHTML = fzRectsSVG(rs, 4, 6);
          clearTimeout(g._t); g._t = setTimeout(function(){ g.innerHTML = ''; }, 1050);
        });
      });
    }
    function fzSecAt(el){
      if (!el || !el.closest) return null;
      for (var i = 0; i < FZ_HIT.length; i++) if (el.closest(FZ_HIT[i][0])) return FZ_HIT[i][1];
      return null;
    }
    function fzHover(sec, keep){
      var g = $('#fz .fz-hov'), tip = $('#fz-tip');
      if (!g) return;
      fzHovSec = sec;
      if (!sec || sec === ui.focus || (sec === openSec() && !WHOLE[sec])){ g.innerHTML = ''; tip.classList.remove('on'); return; }
      if (!keep) setHTML(tip, '<b>' + esc(sectionName(sec)) + '</b><span>' + esc(FZ[sec].tip) + ' · click to change</span>');
      g.innerHTML = fzRectsSVG(fzMeasure(sec), 4, 6);
      tip.classList.add('on');
    }
    /* ---------- Rooms: brush the room's parts, soften the rest ----------
       The parts a room owns stay sharp; a blurred, slightly dimmed layer
       covers the rest of the example site. The layer is clipped with holes at
       the room's parts, so nothing selected is ever blurred. It works in
       screen pixels (see .rm-blur), so its clip is scaled by the site's k. */
    function roomSecs(){ var r = ROOMS.filter(function(x){ return x[0] === ui.room; })[0]; return r[3].length ? r[3] : SHARE_SECS; }
    // The site minus the parts: cut along every part edge and keep the cells no
    // part covers. The cells never overlap, so one filled path draws them all.
    function roomClip(rs, k){
      var pad = 4, R = rs.map(function(r){ return [Math.max(0, r.x - pad), Math.max(0, r.y - pad), Math.min(880, r.x + r.w + pad), Math.min(520, r.y + r.h + pad)]; });
      function edges(i, max){ var e = [0, max]; R.forEach(function(r){ e.push(r[i], r[i + 2]); }); return e.sort(function(a, b){ return a - b; }).filter(function(v, n, all){ return !n || v !== all[n - 1]; }); }
      var xs = edges(0, 880), ys = edges(1, 520), d = '';
      for (var j = 0; j < ys.length - 1; j++){
        var run = null, cy = (ys[j] + ys[j + 1]) / 2;
        for (var i = 0; i <= xs.length - 1; i++){
          var out = false;
          if (i < xs.length - 1){
            var cx = (xs[i] + xs[i + 1]) / 2;
            out = !R.some(function(r){ return cx > r[0] && cx < r[2] && cy > r[1] && cy < r[3]; });
          }
          if (out){ if (run === null) run = xs[i]; }
          else if (run !== null){
            d += 'M' + (run * k).toFixed(1) + ' ' + (ys[j] * k).toFixed(1) + 'H' + (xs[i] * k).toFixed(1) + 'V' + (ys[j + 1] * k).toFixed(1) + 'H' + (run * k).toFixed(1) + 'Z';
            run = null;
          }
        }
      }
      return d;
    }
    // The part's name for the access mark: only shareable parts carry one.
    function sectionOpen(sec){ return SHARE_SECS.indexOf(sec) >= 0 && draft.access[sec] !== 'owner'; }
    // Every run of words on the example, in the site's own 880 by 520 units,
    // measured unzoomed like fzRects, so a mark can be placed clear of them.
    function fzTextBoxes(){
      var site = fzSite(), out = [];
      var sr = site.getBoundingClientRect(), s = sr.width / 880;
      if (s){
        var walk = document.createTreeWalker(site, NodeFilter.SHOW_TEXT, null), rg = document.createRange(), n;
        while ((n = walk.nextNode())){
          var el = n.parentNode;
          if (!n.nodeValue.trim() || !el.offsetParent || el.closest('.rm-blur, .rm-brush, svg, [hidden]')) continue;
          rg.selectNodeContents(n);
          Array.prototype.forEach.call(rg.getClientRects(), function(r){
            if (r.width && r.height) out.push({ x:(r.left - sr.left) / s, y:(r.top - sr.top) / s, w:r.width / s, h:r.height / s });
          });
        }
      }
      // A button's icon (Icons > Everywhere) is as much content as its word,
      // and a sample button is read as a whole, not only its word.
      if (s) Array.prototype.forEach.call(site.querySelectorAll('.wic, .pbtn'), function(el){
        var r = el.getBoundingClientRect();
        if (r.width && r.height) out.push({ x:(r.left - sr.left) / s, y:(r.top - sr.top) / s, w:r.width / s, h:r.height / s });
      });
      return out;
    }
    // Where a part's pencil mark sits: outside the part, on the first side
    // where it covers no words and no other mark (right, left, above, below).
    // When every side would cover words it shrinks to a pencil alone at the
    // part's corner, or the nearest clear spot further out; never over words
    // by choice.
    function markSpot(r, k, mw, mh, words, taken, ww){
      var L = r.x * k, R = (r.x + r.w) * k, T = r.y * k, B = (r.y + r.h) * k, H = 520 * k;
      function cover(c, w, h){
        var a = 0;
        words.concat(taken).forEach(function(b){
          var cw = Math.min(c[0] + w, b.x + b.w) - Math.max(c[0], b.x), ch = Math.min(c[1] + h, b.y + b.h) - Math.max(c[1], b.y);
          if (cw > 0 && ch > 0) a += cw * ch;
        });
        return a;
      }
      function best(list, w, h){
        var ok = list.filter(function(c){ return c[0] >= 0 && c[0] + w <= ww && c[1] >= 0 && c[1] + h <= H; }), pick = null, pc = 0;
        for (var i = 0; i < ok.length; i++){
          var c = cover(ok[i], w, h);
          if (!pick || c < pc){ pick = ok[i]; pc = c; }
          if (!pc) break;
        }
        return pick && { x:pick[0], y:pick[1], w:w, h:h, c:pc };
      }
      var full = best([[R + 3, T + 3], [L - 3 - mw, T + 3], [R - mw, T - mh - 2], [R + 3, T - mh - 2], [L - 3 - mw, T - mh - 2], [R - mw, B + 2], [L, B + 2]], mw, mh);
      if (full && !full.c) return full;
      var sm = 15, corners = [[R - sm / 2, T - sm / 2], [L - sm / 2, T - sm / 2], [R - sm / 2, B - sm / 2], [L - sm / 2, B - sm / 2], [R + 2, T - sm - 1]];
      // A part that fills the example's edge has no outside; the small mark then
      // goes along its inside edges, wherever no word is.
      for (var x = R - sm - 2; x >= L + 2; x -= 10){ corners.push([x, T + 2]); corners.push([x, B - sm - 2]); }
      var small = best(corners, sm, sm);
      // Still on words: look further out, ring by ring, for the nearest clear spot.
      for (var d = 6; (!small || small.c) && d <= 48; d += 6){
        var ring = [];
        for (var rx = L - d - sm; rx <= R + d; rx += 6){ ring.push([rx, T - d - sm]); ring.push([rx, B + d]); }
        for (var ry = T - d; ry <= B + d - sm; ry += 6){ ring.push([L - d - sm, ry]); ring.push([R + d, ry]); }
        var far = best(ring, sm, sm);
        if (far && (!small || far.c < small.c)) small = far;
      }
      if (small) small.small = true;
      if (small && (!full || small.c <= full.c)) return small;
      return full || { x:clamp(R - sm, 0, ww - sm), y:clamp(T - sm / 2, 0, H - sm), w:sm, h:sm, small:true };
    }
    // The pressed part gets a ring and the rest of the example softens; a
    // setting that dresses the whole site leaves the example sharp so the
    // owner sees what they picked. With nothing open the room's parts wear
    // their pencil marks and nothing is blurred.
    function roomDraw(){
      var blur = $('#rm-blur'), brush = $('#rm-brush'), ring = $('#fz .fz-open');
      if (!blur || !brush) return;
      var all = [], marks = '', k = fzK(), ww = $('#site-wrap').clientWidth, sec0 = openSec();
      var picking = !!sec0 && !WHOLE[sec0] && ui.zoom === 'site' && !ui.focus && !(kf && kf.active());
      var ringRects = [], ae = document.activeElement, keep = ae && ae.getAttribute && ae.getAttribute('data-mark');
      // A style kit's frame over the example hides the marks, so they go too.
      if (ui.zoom === 'site' && !ui.focus && !(kf && kf.active())){
        // Words keep a little room around them, so a mark never touches a
        // word or a link's underline and reads as part of it.
        // Every read first, in one unzoomed batch, then the marks are placed.
        var secs = picking ? [sec0] : roomSecs(), got = fzBare(function(){
          return { words:fzTextBoxes(), rects:secs.map(fzRects) };
        });
        var words = got.words.map(function(b){ return { x:b.x * k - 4, y:b.y * k - 3, w:b.w * k + 8, h:b.h * k + 6 }; }), taken = [];
        secs.forEach(function(sec, i){
          var rs = got.rects[i];
          if (!rs.length) return;
          if (picking){ all = all.concat(rs); ringRects = rs; }
          var open = sectionOpen(sec), at = markSpot(rs[0], k, open ? 44 : 30, 17, words, taken, ww);
          taken.push({ x:at.x, y:at.y, w:at.w, h:at.h });
          var lab = 'Change the ' + sectionName(sec).toLowerCase();
          marks += '<button type="button" class="rb' + (at.small ? ' sm' : open ? ' open' : '') + '" data-mark="' + sec + '" aria-label="' + esc(lab) + '" title="' + esc(lab) + '" style="left:' + at.x.toFixed(0) + 'px;top:' + at.y.toFixed(0) + 'px">' +
            IC('i-pencil') + (open && !at.small ? IC('i-users') : '') + '</button>';
        });
      }
      // Leaving for a zoomed part, the layer goes at once: its undoing of the
      // scale does not follow the zoom, so a fade would show mirrored copies.
      blur.classList.toggle('cut', !!ui.focus || ui.zoom !== 'site');
      if (all.length){ blur.style.clipPath = 'path("' + roomClip(all, k) + '")'; blur.classList.add('on'); }
      else blur.classList.remove('on');
      if (ring){
        setHTML(ring, fzRectsSVG(ringRects, 4, 6));
        ring.parentNode.classList.toggle('open', picking);
      }
      setHTML(brush, marks);
      // A redraw keeps keyboard focus on the mark it was on.
      if (keep && !brush.contains(document.activeElement)){ var m = $('[data-mark="' + keep + '"]', brush); if (m) m.focus({ preventScroll:true }); }
    }
    function syncPeople(){
      var rows = $('#pp-rows');
      if (!rows) return;
      var a = draft.access, role = ui.viewAs, cur = null;
      $$('[data-viewas]').forEach(function(b){ b.setAttribute('aria-pressed', String(b.dataset.viewas === role)); });
      QUICK.forEach(function(q){
        var m = ACCESS_PARTS.every(function(p){ return a[p[0]] === q[3][p[0]]; });
        $('[data-quick="' + q[0] + '"]').setAttribute('aria-pressed', String(m));
        if (m) cur = q;
      });
      setText($('#pp-quick-d'), cur ? cur[2] : 'Custom: the rows were set one by one.');
      var list = ACCESS_PARTS.filter(function(p){ return role === 'owner' || mayPickAs(role, a[p[0]]); });
      setText($('#pp-as-d'), role === 'owner' ? 'The owner sets these. Each row shows who else may pick their own.' :
        (role === 'codm' ? 'A co-' + gm() : 'A player, or a Scribe,') + ' can pick these for themselves:');
      setHTML(rows, list.length ? list.map(function(p){
        var lv = ACCESS_LEVELS.filter(function(l){ return l[0] === a[p[0]]; })[0][1];
        return '<button type="button" class="pp-row" data-open="' + (p[0] === 'dmscreen' ? 'page' : p[0]) + '"><span>' + esc(p[1]) + '</span><span class="pp-tag">' +
          (role === 'owner' ? esc(lv) : IC('i-pencil') + 'Theirs to pick') + '</span></button>';
      }).join('') : '<p class="hint">Nothing yet. Open a part to others in its own panel or with a quick setup.</p>');
    }
    function quickSetup(id){
      var q = QUICK.filter(function(x){ return x[0] === id; })[0];
      if (!q) return;
      ACCESS_PARTS.forEach(function(p){ setP(draft, 'access.' + p[0], q[3][p[0]]); });
      update();
      announce(q[1] + ' set. ' + q[2]);
    }
    function fzInit(){
      var site = fzSite(), wrap = $('#site-wrap');
      site.insertAdjacentHTML('beforeend', '<div class="rm-blur" id="rm-blur" aria-hidden="true"></div><svg class="fz" id="fz" viewBox="0 0 880 520" aria-hidden="true"><path class="fz-dim" fill-rule="evenodd" d="M0 0H880V520H0Z"/><g class="fz-ring"></g><g class="fz-open"></g><g class="fz-hov"></g><g class="fz-flash"></g></svg>');
      wrap.insertAdjacentHTML('beforeend', '<div class="fz-tip" id="fz-tip"></div><div class="rm-brush" id="rm-brush"></div>');
      wrap.classList.add('fz-ok');
      $('[data-z="site"]').insertAdjacentHTML('beforeend', '<div class="fz-bar" id="fz-bar"><span>Showing <b id="fz-name"></b></span><button type="button" class="czb czb-s czb-sm" id="fz-all">Whole site</button></div>');
      // Hidden until a part is zoomed in on, and out of reach while hidden.
      $('#fz-bar').inert = true;
      on(wrap, 'pointermove', function(e){
        if (e.pointerType === 'touch' || ui.zoom !== 'site') return;
        var sec = fzSecAt(e.target);
        if (sec !== fzHovSec) fzHover(sec);
        var tip = $('#fz-tip'), wr = wrap.getBoundingClientRect();
        tip.style.transform = 'translate(' + clamp(e.clientX - wr.left + 14, 4, wr.width - tip.offsetWidth - 4).toFixed(0) + 'px, ' + clamp(e.clientY - wr.top + 16, 4, wr.height - tip.offsetHeight - 4).toFixed(0) + 'px)';
      });
      on(wrap, 'pointerleave', function(){ fzHover(null); });
      on(wrap, 'click', function(e){
        if (ui.zoom !== 'site') return;
        var sec = fzSecAt(e.target);
        if (!sec) return;
        e.preventDefault();
        fzHover(null);
        selectSection(sec);
      });
    }

    /* ---------- Start ---------- */
    function init(){
      IMG.dusk = paintDusk();
      ROOT.style.setProperty('--smp-dusk', 'url("' + IMG.dusk + '")');
      ROOT.insertAdjacentHTML('afterbegin', SPRITE);
      var live = document.createElement('div'); live.id = 'live'; live.className = 'sr'; live.setAttribute('aria-live', 'polite'); ROOT.appendChild(live);
      buildUI(); buildPreview();
      $$('.nav-tile').forEach(function(t){
        var inp = $('input', t);
        function playOn(){ t.classList.add('play'); runMotion(); }
        function playOff(){ t.classList.remove('play'); runMotion(); }
        t.addEventListener('pointerenter', playOn); t.addEventListener('pointerleave', playOff);
        inp.addEventListener('focus', function(){ if (inp.matches(':focus-visible')) playOn(); });
        inp.addEventListener('blur', playOff);
      });
      $$('.btn-tile').forEach(function(t){
        var b = $('.pbtn', t), inp = $('input', t);
        t.addEventListener('pointerenter', function(){ b.classList.add('hov'); });
        t.addEventListener('pointerleave', function(){ b.classList.remove('hov', 'prs'); });
        t.addEventListener('pointerdown', function(e){ b.classList.add('prs'); inkBloom(b, e.clientX, e.clientY); });
        t.addEventListener('pointerup', function(){ b.classList.remove('prs'); });
        inp.addEventListener('focus', function(){ if (inp.matches(':focus-visible')) b.classList.add('hov'); });
        inp.addEventListener('blur', function(){ b.classList.remove('hov', 'prs'); });
      });
      var pv = $('#preview');
      pv.addEventListener('pointerdown', function(e){ var b = e.target.closest('.pbtn'); if (b) inkBloom(b, e.clientX, e.clientY); });
      pv.addEventListener('keydown', function(e){ var b = e.target.closest ? e.target.closest('button.pbtn') : null; if (b && (e.key === 'Enter' || e.key === ' ') && !e.repeat){ b.classList.add('prs'); inkBloom(b); } });
      pv.addEventListener('keyup', function(e){ var b = e.target.closest ? e.target.closest('button.pbtn') : null; if (b) b.classList.remove('prs'); });
      pv.addEventListener('focusout', function(e){ var b = e.target.closest ? e.target.closest('button.pbtn') : null; if (b) b.classList.remove('prs'); });
      applyRM(); syncThemeRadio();
      fzInit(); holdWire();
      on(ROOT, 'pointerdown', sheetSwipe);
      syncZoomRow(); syncPanel();
      update(); setZoom('site'); measure();
      if (window.ResizeObserver){ ro = new ResizeObserver(function(){ measure(); runMotion(); }); ro.observe($('#site-wrap')); ro.observe($('#pv-col')); }
      on(window, 'resize', measure);
      if (mqRM && mqRM.addEventListener) on(mqRM, 'change', function(){ applyRM(); update(); });
      // Chronicle's theme toggle flips the dark class; the preview follows it
      // until the owner picks Light or Dark for the preview themselves.
      if (window.MutationObserver){ mo = new MutationObserver(themeChanged); mo.observe(root, { attributes:true, attributeFilter:['class'] }); }
      if (SHELL){
        $('#lk-panel').classList.add('in-shell');
        syncTitle();
        shellSent = JSON.stringify(shellValue());
        on(document, 'chronicle:customize-draft', fromShell);
        on(window, 'hashchange', sectionFromHash);
        sectionFromHash();
      }
    }

    /* ---------- Device motion and Chronicle's theme ---------- */
    var ro = null, mo = null, lastTheme = pageTheme();
    function applyRM(){ ROOT.classList.toggle('rm', reducedDevice()); }
    function syncThemeRadio(){ var pt = previewTheme(), r = $('#pt-' + pt); if (r && !r.checked) r.checked = true; }
    function themeChanged(){
      var th = pageTheme();
      applyRM();
      if (th === lastTheme) return;
      lastTheme = th; ui.ptheme = null; lookTileTheme = null; update(); syncThemeRadio();
    }

    init();
    return function destroy() {
      alive = false;
      listeners.forEach(function (l) { l[0].removeEventListener(l[1], l[2], l[3]); });
      if (ro) ro.disconnect();
      if (mo) mo.disconnect();
      ringAnims.forEach(function (a) { a.forEach(function (x) { x.cancel(); }); });
      driftStop();
      skyStop();
      clearTimeout(toastT); clearTimeout(hcTimer);
      cancelAnimationFrame(fzRaf); clearTimeout(discardT);
      playTimers.forEach(clearTimeout);
    };
  }

  Chronicle.register('customize-look', {
    init: function (el) {
      var state;
      try { state = JSON.parse(el.getAttribute('data-state') || '{}'); } catch (e) { state = null; }
      if (!state || !state.draft) { console.error('[customize-look] missing data-state'); return; }
      el._czDestroy = mount(el, state, el.getAttribute('data-campaign-id'), el.getAttribute('data-csrf'));
    },
    destroy: function (el) {
      if (el._czDestroy) el._czDestroy();
      el._czDestroy = null;
    }
  });
})();
