/**
 * shop_room_phone.js: the shop room's counter look on a phone held upright.
 *
 * The room is a wide picture, and fitted to a narrow screen its goods are too
 * small to press. Here it is laid out as tall as the screen allows inside an
 * ordinary scrolling box: a finger drags it as it does any page, two fingers
 * or the round button zoom it, and a tap lands on the drawn room itself.
 * Everything to press sits in a bar at the bottom, in reach of a thumb, with
 * one card above it that names whatever was tapped. The room stays dark behind
 * a lamp being lit until it is drawn, so nothing shows half made.
 *
 * shop_room.js attaches it and decides when it applies; without this file the
 * room keeps its fitted layout. The card's words and buttons come from
 * shop_room_counter.js, which also handles their presses.
 */
(function () {
  'use strict';
  // The counter room is drawn 1200 by 700 with the keeper at 641; the long room says its own shape.
  var COUNTER = { ratio: 1200 / 700, keeper: 641 / 1200 }, MAX = 1.9, STEP = .02;
  // How long the lamp takes to catch, and the longest the dark may last if the room never says it is drawn.
  var CATCH = 1300, GIVE_UP = 15000;
  var IDLE = 'Tap a thing to see what it is and what it costs.';

  var LAMP = '<svg viewBox="0 0 120 150" width="120" height="150" aria-hidden="true"><defs><radialGradient id="srm-lg"><stop offset="0" stop-color="#ffd27a" stop-opacity=".85"/><stop offset=".5" stop-color="#ff9a3a" stop-opacity=".25"/><stop offset="1" stop-color="#ff9a3a" stop-opacity="0"/></radialGradient></defs>' +
    '<circle class="srm-glow" cx="60" cy="62" r="56" fill="url(#srm-lg)"/><path d="M44,96 h32 l6,30 h-44 Z" fill="#8a6a34"/><rect x="36" y="124" width="48" height="8" rx="3" fill="#6a4e24"/>' +
    '<path d="M46,96 c-10,-18 -8,-46 14,-58 c22,12 24,40 14,58 Z" fill="#fff6dc" fill-opacity=".14" stroke="#e8d8b0" stroke-opacity=".5" stroke-width="1.5"/><rect x="57" y="82" width="6" height="14" fill="#3a2a18"/>' +
    '<path class="srm-flame" d="M60,52 c-9,13 -9,22 0,30 c9,-8 9,-17 0,-30 Z" fill="#ffc24a"/><path class="srm-flame" d="M60,64 c-4,6 -4,11 0,16 c4,-5 4,-10 0,-16 Z" fill="#fff4c8"/></svg>';

  var CSS = [
    '.srm-bar,.srm-over{display:none}',
    '.srm .srm-over{display:block;position:relative;flex:none;height:0;z-index:12}',
    // The bar keeps the height of its resting card, so a taller card grows over the room instead of resizing it.
    '.srm .srm-bar{display:block;position:relative;flex:none;height:calc(108px + env(safe-area-inset-bottom,0px));z-index:42}',
    '.srm-in{position:absolute;left:0;right:0;bottom:0;padding-bottom:env(safe-area-inset-bottom,0px);background:var(--color-card-bg,#1f2937);color:var(--color-text-primary,#f9fafb);box-shadow:0 -6px 18px rgb(0 0 0/.45);font-family:Inter,system-ui,sans-serif}',
    '.srm-card{min-height:48px;box-sizing:border-box;padding:8px 14px;display:flex;flex-wrap:wrap;gap:8px 12px;align-items:center;justify-content:space-between;font-size:14px;line-height:1.35}',
    '.srm-card>div:first-child{flex:1 1 160px;min-width:0;overflow-wrap:anywhere}.srm-card b{font-weight:600}.srm-card .srm-price{margin-left:6px;font-weight:600;font-variant-numeric:tabular-nums}',
    '.srm-card p{margin:0;font-size:12.5px;color:var(--color-text-secondary,#9ca3af)}',
    '.srm-acts{display:flex;flex-wrap:wrap;gap:6px}',
    '.srm-acts button{min-height:44px;padding:0 16px;border-radius:8px;border:1px solid var(--color-border,#374151);background:transparent;color:inherit;font:600 14px/1.2 inherit;font-family:inherit;cursor:pointer}',
    '.srm-acts button.primary{background:var(--color-accent-fill,#6366f1);border-color:var(--color-accent-fill,#6366f1);color:var(--color-accent-on-fill,#fff)}.srm-acts button:active{filter:brightness(1.15)}',
    '.srm-nav{display:flex;border-top:1px solid var(--color-border,#374151)}',
    '.srm-nav button{flex:1;min-width:0;min-height:60px;border:0;background:none;color:var(--color-text-secondary,#9ca3af);font:500 12px/1.2 Inter,system-ui,sans-serif;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:5px;cursor:pointer;position:relative}',
    '.srm-nav i{font-size:18px}.srm-nav button:active,.srm-nav button[aria-expanded="true"]{color:var(--color-text-primary,#f9fafb);background:color-mix(in srgb,currentColor 10%,transparent)}',
    '.srm-in button:focus-visible{outline:2px solid var(--color-accent,#6366f1);outline-offset:-2px}',
    '.srm-n{position:absolute;top:6px;left:calc(50% + 6px);min-width:18px;height:18px;padding:0 5px;box-sizing:border-box;border-radius:9px;background:#f59e0b;color:#1a120c;font-size:11px;font-weight:700;line-height:18px;text-align:center}.srm-n:empty{display:none}',
    // The zoom button rides above the card; its rings show it once, then it rests.
    '.srm-in .srm-zoom{position:absolute;right:12px;top:-64px;width:52px;height:52px;border:0;border-radius:50%;padding:0;display:grid;place-items:center;font-size:18px;background:var(--color-accent-fill,#6366f1);color:var(--color-accent-on-fill,#fff);box-shadow:0 4px 12px rgb(0 0 0/.5);cursor:pointer;transition:transform var(--dur-micro,120ms) var(--ease-out,ease-out)}',
    '.srm-in .srm-zoom:active{transform:scale(.94)}.srm-in .srm-zoom:focus-visible{outline-color:#fff;outline-offset:2px}',
    '.srm-zoom::before,.srm-zoom::after{content:"";position:absolute;inset:0;border-radius:50%;border:2px solid var(--color-accent,#6366f1);opacity:0;pointer-events:none}',
    '.srm-zoom.show{animation:srm-hop 1.1s var(--ease-out,ease-out) 1}.srm-zoom.show::before{animation:srm-ring 1.1s var(--ease-out,ease-out) 3}.srm-zoom.show::after{animation:srm-ring 1.1s var(--ease-out,ease-out) .28s 3}',
    '@keyframes srm-ring{0%{transform:none;opacity:.7}100%{transform:scale(1.9);opacity:0}}@keyframes srm-hop{18%{transform:scale(1.12)}40%{transform:none}}',
    '.srm-track{position:absolute;left:25%;width:50%;top:-12px;height:4px;border-radius:2px;background:rgb(255 255 255/.22);overflow:hidden;pointer-events:none}.srm-track i{display:block;height:100%;border-radius:2px;background:#fff;transform-origin:0 0}',
    '.srm-tip{position:absolute;left:50%;top:12px;transform:translateX(-50%);padding:9px 14px;border-radius:999px;background:rgb(20 14 9/.86);color:#f3e6cc;font:500 13px/1 Inter,system-ui,sans-serif;white-space:nowrap;pointer-events:none;transition:opacity var(--dur-standard,200ms)}.srm-tip.gone{opacity:0}',
    // The room in its scrolling box. A good that is out follows the finger instead of the scroll.
    '.srm .shr-stage{place-items:start;overflow:auto;scrollbar-width:none;overscroll-behavior:contain;touch-action:pan-x pan-y;background:#0b0a09}.srm .shr-stage::-webkit-scrollbar{display:none}',
    '.srm .shr-scene{margin:auto;touch-action:pan-x pan-y}.srm .src-svg{touch-action:pan-x pan-y}.srm .src-heldware,.srm .src-heldware *{touch-action:none}',
    '.srm .src-hint,.srm .src-card,.srm .src-turn,.srm .shr-peek,.srm .shr-fx,.srm .shr-top .shr-cart,.srm .shr-top .shr-out{display:none}',
    '.srm .shr-menu{left:8px;right:8px;top:auto;bottom:calc(68px + env(safe-area-inset-bottom,0px));width:auto;max-height:calc(100% - 140px);z-index:44;transform-origin:50% 100%}',
    '.srm .shr-menu :is(.shr-add,.shr-buy,.shr-tab){min-height:44px}',
    // The way in: a lamp catches in the dark, then its light spreads and the dark lifts once.
    '.srm-dark{position:absolute;inset:0 0 auto;z-index:41;display:grid;place-items:center;background:#070504;overflow:hidden;transition:opacity .28s var(--ease-in,ease-in)}.srm-dark[hidden]{display:none}.srm-dark.gone{opacity:0;pointer-events:none}',
    '.srm-lamp{display:flex;flex-direction:column;align-items:center;gap:10px;color:#cdbfa6;font:400 13px/1.3 Inter,system-ui,sans-serif}.srm-lamp svg{overflow:visible}.srm-lamp span{transition:opacity .2s}',
    '.srm-flame{transform-box:fill-box;transform-origin:50% 100%;animation:srm-catch .9s var(--ease-out,ease-out) .25s backwards}@keyframes srm-catch{0%{transform:scale(0)}55%{transform:scale(1.15,1.25)}}',
    '.srm-glow{transform-box:fill-box;transform-origin:50% 50%;animation:srm-warm .9s ease-out .45s backwards;transition:transform .5s var(--ease-out,ease-out)}@keyframes srm-warm{from{opacity:0}}',
    '.srm-dark.lit .srm-glow{transform:scale(14)}.srm-dark.lit .srm-lamp span{opacity:0}',
    '.srm-calm .srm-glow{transition:none;transform:none!important}.srm-calm .srm-zoom.show,.srm-calm .srm-zoom.show::before,.srm-calm .srm-zoom.show::after,.srm-calm .srm-flame,.srm-calm .srm-glow{animation:none}'
  ].join('\n');

  function esc(t) { return window.Chronicle.escapeHtml(String(t == null ? '' : t)); }
  function make(cls, html) { var d = document.createElement('div'); d.className = cls; d.innerHTML = html || ''; return d; }
  function still() { return matchMedia('(prefers-reduced-motion: reduce)').matches || /^(calm|off)$/.test(document.documentElement.getAttribute('data-motion') || ''); }

  function attach(o) {
    var st = document.getElementById('srm-css');
    if (!st) { st = document.createElement('style'); st.id = 'srm-css'; st.textContent = CSS; document.head.appendChild(st); }
    var C = function () { return (o.look && o.look()) || window.ShopRoomCounter; };
    function drawn() { var c = C(); return c.shape && c.shape(o.room); }
    function shape() { return drawn() || COUNTER; }
    function isLong() { return !!C().shape; }
    var over = make('srm-over', '<div class="srm-dark" hidden><div class="srm-lamp">' + LAMP + '<span>The keeper lights the lamp</span></div></div><div class="srm-tip gone">Drag to look around. Pinch to zoom.</div>');
    var bar = make('srm-bar', '<div class="srm-in"><div class="srm-track" aria-hidden="true"><i></i></div><button type="button" class="srm-zoom"><i class="fa-solid" aria-hidden="true"></i></button><div class="srm-card" aria-live="polite"></div>' +
      '<div class="srm-nav"><button type="button" data-srm="leave"><i class="fa-solid fa-door-open" aria-hidden="true"></i>Leave</button><button type="button" data-srm="turn"><i class="fa-solid fa-rotate-left" aria-hidden="true"></i><span>Turn round</span></button>' +
      '<button type="button" data-srm="list" aria-expanded="false"><i class="fa-solid fa-list" aria-hidden="true"></i>List</button><button type="button" data-srm="basket" aria-expanded="false"><i class="fa-solid fa-basket-shopping" aria-hidden="true"></i>Basket<span class="srm-n"></span></button></div></div>');
    var stage = o.stage, scene = o.scene, dark = over.firstChild, tip = over.lastChild, zoom = bar.querySelector('.srm-zoom'), card = bar.querySelector('.srm-card'), thumb = bar.querySelector('.srm-track i'), basket = bar.querySelector('[data-srm="basket"]'), turn = bar.querySelector('[data-srm="turn"]');
    stage.parentNode.insertBefore(over, stage); stage.parentNode.insertBefore(bar, stage.nextSibling);
    var mq = matchMedia('(max-width: 900px) and (orientation: portrait)'), k = 1, placed = false, pinch = null, darkT = 0, showT = 0, tipT = 0, waiting = [], from = null;

    // ---- Size and zoom ----
    function size() { var W = stage.clientWidth, H = stage.clientHeight; return { W: W, H: H, ratio: shape().ratio, min: isLong() ? .6 : Math.min(1, W / (H * COUNTER.ratio)) }; }
    function clamp(v) { return Math.max(size().min, Math.min(MAX, v)); }
    function fit() {
      var z = size(); if (!z.W || !z.H) return;
      k = clamp(k);
      scene.style.width = Math.round(z.H * k * z.ratio) + 'px'; scene.style.height = Math.round(z.H * k) + 'px';
      var out = k > z.min + STEP;
      zoom.firstChild.className = 'fa-solid ' + (out ? 'fa-magnifying-glass-minus' : 'fa-magnifying-glass-plus');
      zoom.setAttribute('aria-label', out ? (isLong() ? 'Step back' : 'See the whole room') : 'Go closer');
      dark.style.height = z.H + 'px';
      turn.lastChild.textContent = isLong() ? 'Keeper' : 'Turn round'; turn.firstChild.className = 'fa-solid ' + (isLong() ? 'fa-user' : 'fa-rotate-left');
      // The long room's shape is known only once it is laid out; it asks to be fitted again then.
      if (!placed && (drawn() || !isLong())) { placed = true; stage.scrollLeft = shape().keeper * stage.scrollWidth - z.W / 2; }
      track();
    }
    function track() {
      var w = stage.scrollWidth || 1, f = Math.min(1, stage.clientWidth / w);
      thumb.style.transform = 'translateX(' + (stage.scrollLeft / w * 100) + '%) scaleX(' + f + ')'; thumb.parentNode.style.opacity = f > .98 ? 0 : 1;
    }
    // Zooms about a point on the screen: what is under it stays under it.
    function zoomTo(nk, x, y) {
      var r = scene.getBoundingClientRect(), fx = (x - r.left) / r.width, fy = (y - r.top) / r.height;
      k = nk; fit(); r = scene.getBoundingClientRect();
      stage.scrollLeft += r.left + fx * r.width - x; stage.scrollTop += r.top + fy * r.height - y; track();
    }
    function used() { clearTimeout(tipT); tip.classList.add('gone'); }
    function gap(t) { return Math.hypot(t[0].clientX - t[1].clientX, t[0].clientY - t[1].clientY) || 1; }
    // During a pinch only a transform changes; the room is laid out again when the fingers lift.
    function onStart(e) {
      if (!api.active() || e.touches.length !== 2) return;
      e.preventDefault();
      var t = e.touches, r = scene.getBoundingClientRect();
      pinch = { d: gap(t), k: k, to: k, x: (t[0].clientX + t[1].clientX) / 2, y: (t[0].clientY + t[1].clientY) / 2 };
      scene.style.transformOrigin = (pinch.x - r.left) + 'px ' + (pinch.y - r.top) + 'px';
    }
    function onPinch(e) {
      if (!pinch || e.touches.length < 2) return;
      e.preventDefault(); used();
      pinch.to = clamp(pinch.k * gap(e.touches) / pinch.d); scene.style.transform = 'scale(' + (pinch.to / pinch.k).toFixed(4) + ')';
    }
    function onEnd() { if (!pinch) return; var p = pinch; pinch = null; scene.style.transform = scene.style.transformOrigin = ''; if (api.active()) zoomTo(p.to, p.x, p.y); }
    function onScroll() { if (!api.active()) return; track(); if (from !== null && Math.abs(stage.scrollLeft - from) > 24) used(); }

    // ---- The bar ----
    function onBar(e) {
      var b = e.target.closest('button'); if (!b) return;
      // The room's own root listener would read a press here as its own.
      e.stopPropagation();
      if (b === zoom) { var r = stage.getBoundingClientRect(), min = size().min; used(); zoomTo(k > min + STEP ? min : 1, r.left + r.width / 2, r.top + r.height / 2); return; }
      if (b.hasAttribute('data-act')) { C().act(o.room, b); return; }
      var n = b.getAttribute('data-srm');
      if (n === 'leave') o.leave(); else if (n === 'turn') { o.list(false); C().turn(o.room); } else if (n) o.list(!o.listed());
    }

    // ---- The way in ----
    function lift() {
      clearInterval(darkT); darkT = 0; dark.classList.add('lit');
      showT = setTimeout(function () {
        dark.classList.add('gone'); from = stage.scrollLeft; tip.classList.remove('gone'); tipT = setTimeout(used, 5000);
        zoom.classList.add('show');
        var w = waiting; waiting = []; w.forEach(function (f) { f(); });
        showT = setTimeout(function () { dark.hidden = true; }, 320);
      }, still() ? 0 : 480);
    }
    function stop() { clearInterval(darkT); darkT = 0; clearTimeout(showT); clearTimeout(tipT); waiting = []; dark.hidden = true; dark.className = 'srm-dark'; zoom.classList.remove('show'); tip.classList.add('gone'); }

    var api = {
      on: function () { return mq.matches; },
      active: function () { return o.root.classList.contains('srm'); },
      fit: fit,
      enter: function () {
        stop(); o.root.classList.toggle('srm-calm', still()); placed = false; k = 1; from = null; fit();
        dark.hidden = false;
        var t0 = Date.now(), least = still() ? 0 : CATCH;
        darkT = setInterval(function () {
          var s = o.room.querySelector('.src-stage'), t = Date.now() - t0;
          if (t > GIVE_UP || (t >= least && s && s.querySelector('.src-svg,.srl-bay') && !s.classList.contains('src-baking'))) lift();
        }, 100);
      },
      // Runs f once the room can be seen.
      lit: function (f) { if (darkT || (!dark.hidden && !dark.classList.contains('gone'))) waiting.push(f); else f(); },
      left: stop,
      basket: function () { return basket; },
      count: function (n) { basket.querySelector('.srm-n').textContent = n || ''; basket.setAttribute('aria-label', n ? 'Basket, ' + n + ' in it' : 'Basket'); },
      listing: function (on) { [].forEach.call(bar.querySelectorAll('[aria-expanded]'), function (b) { b.setAttribute('aria-expanded', String(!!on)); }); },
      // The card above the bar: null shows what to do.
      card: function (c, goods) {
        card.innerHTML = c ? '<div><b>' + esc(c.title) + '</b>' + (c.price ? ' <span class="srm-price">' + esc(c.price) + '</span>' : '') + (c.note ? '<p>' + esc(c.note) + '</p>' : '') + '</div>' + (c.acts ? '<div class="srm-acts">' + c.acts + '</div>' : '') :
          '<div><p>' + (goods === 0 ? 'Nothing for sale right now.' : IDLE) + '</p></div>';
      },
      // Slides to a point of the room, in its own 1200 by 700 units.
      look: function (x, y) {
        stage.scrollTo({ left: x / 1200 * stage.scrollWidth - stage.clientWidth / 2, top: y / 700 * stage.scrollHeight - stage.clientHeight / 2, behavior: still() ? 'auto' : 'smooth' });
      },
      detach: function () { stop(); mq.removeEventListener('change', onTurn); }
    };
    function onTurn() { stop(); placed = false; k = 1; o.changed(); }
    mq.addEventListener('change', onTurn);
    stage.addEventListener('touchstart', onStart, { passive: false }); stage.addEventListener('touchmove', onPinch, { passive: false });
    stage.addEventListener('touchend', onEnd); stage.addEventListener('touchcancel', onEnd);
    stage.addEventListener('scroll', onScroll, { passive: true }); bar.addEventListener('click', onBar);
    api.card(null);
    return api;
  }
  window.ShopRoomPhone = { attach: attach };
})();
