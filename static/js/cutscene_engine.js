/**
 * cutscene_engine.js — plays a Cut scene: a full-screen takeover drawn with
 * code, in three independent layers (the background, animations on top, and
 * words), described by the scene JSON the cutscenes plugin stores. How a
 * layer arrives and leaves, and where words sit, are choices of their own,
 * so any transition combines with any background, animation or text style.
 *
 * Standalone on purpose: no dependencies and no Chronicle globals, so the
 * Foundry module vendors this file unchanged and both play the same scene the
 * same way. ES5 so it runs anywhere either app does.
 *
 *   var run = ChronicleCutscene.play(host, scene, { reducedMotion, onClose, label });
 *   run.stop();
 *
 * A moment is a beat where the scene stops and asks a question. The clock
 * holds there, the question shows over the dimmed scene, and only
 * run.go(i) lets it go on: the engine never resumes by itself. onMoment(i,
 * moment) is called when it holds; run.hold(i) jumps a scene that has not
 * reached moment i yet to it, for a screen that joins late; run.held() is
 * the moment holding, or -1. With canContinue the question offers its own
 * Continue (the Director's preview).
 *
 * With onAnswer(i, {way, text}) the ways can be answered: Write it opens a
 * box, Leave it to your Director sends at once, and onAnswer returns a
 * promise that rejects with words a person may read. Without it the ways are
 * drawn but not answerable. run.answered(i, ans) shows an answer already
 * sent, for a screen that opens mid-hold; run.status(i, text, closed) sets
 * the quiet line under the question ("Ana is adding to the story…"), and
 * closed shuts the ways when someone else is answering for everyone;
 * run.go(i, lines) shows the lines that joined the story there, each
 * {line, from}, for a few seconds before the scene goes on. opts.released
 * lists moments already let go, so the scene plays past them.
 *
 * onClose(why) gets 'tap', 'auto', 'escape' or 'stopped'. With contained:
 * true the scene fills `host` instead of the window and leaves focus and the
 * page alone: the Director's preview and the sign-off mockups use it.
 * An auto ending closes `after` seconds once the last layer has arrived.
 *
 * Everything drawn per frame goes to one canvas; soft shapes are drawn small
 * on offscreen canvases and scaled up, so a phone holds the frame rate. The
 * words are DOM text set with textContent only: a scene's words are never
 * markup.
 */
(function (root) {
  'use strict';

  // ---------- The vocabulary ----------

  // The server refuses anything outside these lists; a Go test greps this file
  // for each one so the two cannot drift.
  var KINDS = {
    background: ['fall-asleep', 'black', 'fade-to-black', 'none'],
    overlays: ['eye', 'embers', 'letterbox', 'rain', 'lightning', 'snow', 'fog', 'stars', 'sigil', 'firelight'],
    textStyles: ['whisper', 'title', 'plain', 'caption'],
    endings: ['tap', 'auto']
  };

  // How the background arrives, apart from what it is. Today's backdrop is
  // black, and its three arrivals keep their old kind names on the wire
  // (ARRIVAL_KIND), so a player that predates the split plays a new scene
  // the same way. A blank text arrival or leaving is the style's own, and a
  // blank layout is the middle, so a scene written before these existed
  // normalises to exactly what it was.
  var ARRIVALS = ['cut', 'fade', 'fall-asleep'];
  var ARRIVAL_KIND = { cut: 'black', fade: 'fade-to-black', 'fall-asleep': 'fall-asleep' };
  // Ways to answer a moment, in the order they are drawn, and who answers.
  // A moment that names no known way is written.
  var WAYS = ['write', 'director'];
  var TEXT = {
    layouts: ['middle', 'corner'],
    arrivals: ['fade', 'rise', 'settle', 'slide'],
    leavings: ['fade', 'sink', 'slide']
  };

  // Looks are params of a kind, so a scene that names none plays the default
  // and an unknown one falls back to it rather than drawing nothing.
  var LOOKS = {
    'fall-asleep': [
      { id: 'ink', name: 'Ink in water', about: 'Darkness bleeds in from the edges like ink spreading through water, in curling soft tendrils that meet in the middle.' },
      { id: 'eyelids', name: 'Heavy eyelids', about: 'Soft dark patches breathe in from the edges while eyelids droop and flutter open twice before they give in.' },
      { id: 'drift', name: 'The page drifts off', about: 'The screen itself blurs, loses its colour and sinks, while darkness closes in like tunnel vision and soft dark spots float across it.' }
    ],
    // The fade's other looks are scene changes drawn on the effects engine
    // (static/js/fx/cutscene_fx.js); where it cannot run they play as the fade.
    'fade-to-black': [
      { id: 'fade', name: 'Even fade', about: 'The whole screen dims evenly.' },
      { id: 'burn', name: 'Burns away', about: 'The page burns away from one side, its edge glowing like an ember and charring what it has not reached yet.' },
      { id: 'spill', name: 'Ink spills', about: 'Ink spills from the middle, pushed out of round by a slow swirl, with a wet stain spreading ahead of it.' },
      { id: 'sweep', name: 'Light sweeps', about: 'A band of warm light crosses the screen and leaves the dark behind it.' }
    ],
    eye: [
      { id: 'rift', name: 'Burning seam', about: 'A line of green fire burns across the dark and tears open into a ragged eye with a round pupil that narrows onto you; as it opens, emerald fire blooms around it and a haze of heat veils the eye.', pupil: 'round' },
      { id: 'almond', name: 'Lids part', about: 'A thin seam of light cracks, hesitates, then the lids part on a burning iris with a slit pupil; as they open, emerald fire blooms around the eye and a haze of heat veils it.', pupil: 'slit' },
      { id: 'gather', name: 'Sparks gather', about: 'Sparks drift out of the dark into a ring of green fire; lines of light draw the eye around it, the pupil splits open and emerald fire blooms around it under a haze of heat.', pupil: 'slit' }
    ]
  };
  var DEFAULT_LOOK = { 'fall-asleep': 'ink', 'fade-to-black': 'fade', eye: 'rift' };
  // Any eye can take either pupil; one that names none draws its look's own
  // (the `pupil` of its LOOKS entry).
  var PUPILS = [
    { id: 'round', name: 'Round', about: 'A round black pupil that widens and narrows.' },
    { id: 'slit', name: 'Dragon slit', about: 'A tall reptilian slit that narrows and flares with the fire, in a scaled, veined iris.' }
  ];
  var DEFAULT_EYE = '#3dff7a';
  var DEFAULT_EMBER = '#ff9a3c';
  // Each kind that takes a colour starts from its own; the server keeps the
  // same table (DefaultColors), so a layer saved without one plays the same.
  var DEFAULT_COLOR = {
    eye: DEFAULT_EYE, embers: DEFAULT_EMBER, rain: '#9fb4c8', lightning: '#cfe0ff', snow: '#f2f6ff',
    fog: '#8c96a0', stars: '#fff3dc', sigil: '#b47cff', firelight: '#ffa04a'
  };

  // A trapped screen is hostile: the close mark and Esc work from this many
  // seconds in, whatever the scene says.
  var ESCAPE_AFTER = 2;
  // How long a line of words takes to arrive and to leave.
  var TEXT_IN = 1.4;
  var TEXT_OUT = 1.1;

  // A duration from the page's motion tokens, so the owner's Motion speed
  // retimes it. A page without them (Foundry) gets the fallback.
  function tokenMs(el, name, fallback) {
    try {
      var m = /^(-?[\d.]+)(ms|s)$/.exec(getComputedStyle(el).getPropertyValue(name).trim());
      var n = m ? parseFloat(m[1]) * (m[2] === 's' ? 1000 : 1) : NaN;
      return isFinite(n) && n >= 0 ? n : fallback;
    } catch (e) { return fallback; }
  }

  // ---------- Normalising a scene ----------

  // Times are clamped and kept to tenths of a second, as the server stores them.
  function num(v, lo, hi, def) {
    var n = typeof v === 'number' ? v : parseFloat(v);
    if (!isFinite(n)) return def;
    return Math.round(Math.min(hi, Math.max(lo, n)) * 10) / 10;
  }
  function inList(v, list) { return list.indexOf(v) >= 0; }
  function colour(v, def) { return typeof v === 'string' && /^#[0-9a-fA-F]{6}$/.test(v) ? v.toLowerCase() : def; }
  function pupil(v, lk) {
    for (var i = 0; i < PUPILS.length; i++) if (PUPILS[i].id === v) return v;
    var all = LOOKS.eye;
    for (var j = 0; j < all.length; j++) if (all[j].id === lk) return all[j].pupil;
    return 'round';
  }
  function look(kind, v) {
    var all = LOOKS[kind] || [];
    for (var i = 0; i < all.length; i++) if (all[i].id === v) return v;
    return DEFAULT_LOOK[kind] || '';
  }

  // normalise returns a scene the player can trust: numbers clamped, colours
  // checked, unknown overlay kinds dropped, an unknown background drawn as
  // none and an unknown text style as plain, so an older client never fails
  // on a newer scene. The server clamps the same ranges.
  function normalise(raw) {
    var s = raw && typeof raw === 'object' ? raw : {};
    var bg = s.background && typeof s.background === 'object' ? s.background : {};
    var bgKind = inList(bg.kind, KINDS.background) ? bg.kind : 'none';
    // A black backdrop named with a separate arrival is stored under the
    // arrival's old kind name, so the two spellings play the same.
    if (bgKind !== 'none' && inList(bg['in'], ARRIVALS)) bgKind = ARRIVAL_KIND[bg['in']];
    var bgParams = bg.params && typeof bg.params === 'object' ? bg.params : {};
    var out = {
      id: String(s.id == null ? '' : s.id),
      name: String(s.name == null ? '' : s.name),
      background: { kind: bgKind, seconds: num(bg.seconds, 0.5, 60, 7), params: {} },
      overlays: [],
      text: [],
      ending: { kind: 'tap', after: 0 }
    };
    if (bgKind === 'fall-asleep') out.background.params.look = look(bgKind, bgParams.look);
    // A fade names its look only when it is a scene change, so a fade written
    // before those existed normalises to exactly what it was.
    if (bgKind === 'fade-to-black' && look(bgKind, bgParams.look) !== DEFAULT_LOOK[bgKind]) out.background.params.look = bgParams.look;
    (Array.isArray(s.overlays) ? s.overlays : []).slice(0, 8).forEach(function (o) {
      if (!o || !inList(o.kind, KINDS.overlays)) return;
      var p = o.params && typeof o.params === 'object' ? o.params : {};
      var n = { kind: o.kind, at: num(o.at, 0, 120, 0), seconds: num(o.seconds, 0.5, 60, 3), params: {} };
      // Film bars are always black; every other layer takes a colour.
      if (o.kind !== 'letterbox') n.params.color = colour(p.color, DEFAULT_COLOR[o.kind]);
      if (o.kind === 'eye') {
        n.params.look = look('eye', p.look);
        n.params.pupil = pupil(p.pupil, n.params.look);
      }
      out.overlays.push(n);
    });
    (Array.isArray(s.text) ? s.text : []).slice(0, 12).forEach(function (t) {
      if (!t) return;
      var say = String(t.say == null ? '' : t.say).replace(/\s+/g, ' ').trim().slice(0, 280);
      if (!say) return;
      var secs = num(t.seconds, 0, 60, 5);
      // 0 or less means "stays to the end"; anything else is at least half a second.
      if (secs > 0 && secs < 0.5) secs = 0.5;
      var line = { say: say, at: num(t.at, 0, 120, 0), seconds: secs, style: inList(t.style, KINDS.textStyles) ? t.style : 'plain' };
      // Only a choice that differs from the default is kept, so an older
      // scene normalises to the same object it always did.
      if (inList(t.layout, TEXT.layouts) && t.layout !== 'middle') line.layout = t.layout;
      if (inList(t['in'], TEXT.arrivals)) line['in'] = t['in'];
      if (inList(t.out, TEXT.leavings)) line.out = t.out;
      out.text.push(line);
    });
    // Moments only when there are some, so an older scene normalises to the
    // object it always did. The Director's note is never kept: it is not
    // the player's to see.
    var moments = [];
    (Array.isArray(s.moments) ? s.moments : []).slice(0, 6).forEach(function (m) {
      if (!m || typeof m !== 'object') return;
      var ask = String(m.ask == null ? '' : m.ask).replace(/\s+/g, ' ').trim().slice(0, 200);
      if (!ask) return;
      var named = (Array.isArray(m.ways) ? m.ways : []).map(function (w) { return w && typeof w === 'object' ? w.kind : w; });
      var ways = WAYS.filter(function (k) { return named.indexOf(k) >= 0; }).map(function (k) { return { kind: k }; });
      if (!ways.length) ways = [{ kind: WAYS[0] }];
      var n = { at: num(m.at, 0, 120, 0), ask: ask, ways: ways };
      if (m.to === 'one') n.to = 'one';
      moments.push(n);
    });
    if (moments.length) out.moments = moments;
    var e = s.ending && typeof s.ending === 'object' ? s.ending : {};
    if (e.kind === 'auto') out.ending = { kind: 'auto', after: num(e.after, 0, 60, 3) };
    return out;
  }

  // ---------- The timeline ----------

  // timeline lists each layer's start, the moment it is fully built and the
  // moment it is gone (Infinity for one that stays). `last` is when the last
  // layer has finished arriving, which is when a tap scene offers Close; an
  // auto scene closes `after` seconds later.
  function timeline(scene) {
    // normalise is idempotent, so a scene is never trusted as already clean.
    var s = normalise(scene);
    var layers = [];
    var bg = s.background;
    var bgBuilt = bg.kind === 'black' || bg.kind === 'none' ? 0 : bg.seconds;
    layers.push({ type: 'background', index: 0, kind: bg.kind, start: 0, built: bgBuilt, end: Infinity });
    s.overlays.forEach(function (o, i) {
      layers.push({ type: 'overlay', index: i, kind: o.kind, start: o.at, built: o.at + o.seconds, end: Infinity });
    });
    s.text.forEach(function (t, i) {
      var end = t.seconds > 0 ? t.at + t.seconds : Infinity;
      layers.push({ type: 'text', index: i, kind: t.style, start: t.at, built: Math.min(end, t.at + TEXT_IN), end: end });
    });
    var last = 0;
    layers.forEach(function (l) { last = Math.max(last, l.end === Infinity ? l.built : l.end); });
    // A moment is reached before the scene can end, so Close never shows
    // before the last question has been asked.
    (s.moments || []).forEach(function (m) { last = Math.max(last, m.at); });
    return {
      scene: s,
      layers: layers,
      last: last,
      closeAt: s.ending.kind === 'auto' ? last + s.ending.after : null
    };
  }

  // activeAt says which layers are on screen at t seconds and how far along:
  // `progress` is 0..1 through the build-up, `leaving` 0..1 through a line's
  // fade out.
  function activeAt(tl, t) {
    var out = [];
    tl.layers.forEach(function (l) {
      if (t < l.start) return;
      if (l.type === 'background' && l.kind === 'none') return;
      if (l.end !== Infinity && t >= l.end + (l.type === 'text' ? TEXT_OUT : 0)) return;
      var span = l.type === 'text' ? TEXT_IN : l.built - l.start;
      var progress = span > 0 ? Math.min(1, (t - l.start) / span) : 1;
      var leaving = l.end !== Infinity && t > l.end ? Math.min(1, (t - l.end) / TEXT_OUT) : 0;
      out.push({ type: l.type, index: l.index, kind: l.kind, progress: progress, leaving: leaving });
    });
    return out;
  }

  // ending says what the player may do at t: close at all (after the escape
  // delay), see the quiet Close word (tap scenes, once everything arrived), or
  // be closed by the scene itself (auto scenes).
  function ending(tl, t) {
    var kind = tl.scene.ending.kind;
    return {
      canClose: t >= ESCAPE_AFTER,
      showClose: kind === 'tap' && t >= Math.max(tl.last, ESCAPE_AFTER),
      tapCloses: kind === 'tap' && t >= Math.max(tl.last, ESCAPE_AFTER),
      autoClose: kind === 'auto' && t >= Math.max(tl.closeAt, ESCAPE_AFTER)
    };
  }

  // ---------- Small maths ----------

  function clamp01(x) { return x < 0 ? 0 : x > 1 ? 1 : x; }
  function smooth(a, b, x) { var v = clamp01((x - a) / (b - a)); return v * v * (3 - 2 * v); }
  function easeOut(x) { x = clamp01(x); return 1 - (1 - x) * (1 - x) * (1 - x); }
  function easeInOut(x) { x = clamp01(x); return x < 0.5 ? 4 * x * x * x : 1 - Math.pow(-2 * x + 2, 3) / 2; }
  function lerp(a, b, x) { return a + (b - a) * x; }
  function hash(n) { var x = Math.sin(n * 127.1 + 311.7) * 43758.5453; return x - Math.floor(x); }
  // Value noise, 0..1: cheap, smooth and deterministic.
  function noise(x) {
    var i = Math.floor(x), f = x - i, u = f * f * (3 - 2 * f);
    return hash(i) * (1 - u) + hash(i + 1) * u;
  }
  function noise2(x, y) {
    var i = Math.floor(x), j = Math.floor(y), fx = x - i, fy = y - j;
    var ux = fx * fx * (3 - 2 * fx), uy = fy * fy * (3 - 2 * fy);
    var a = hash(i + j * 57), b = hash(i + 1 + j * 57), c = hash(i + (j + 1) * 57), d = hash(i + 1 + (j + 1) * 57);
    return lerp(lerp(a, b, ux), lerp(c, d, ux), uy);
  }
  // A seeded generator, so a scene lays out the same way every time it plays.
  function rng(seed) {
    var a = seed >>> 0;
    return function () {
      a = (a + 0x6D2B79F5) >>> 0;
      var t = a;
      t = Math.imul(t ^ (t >>> 15), t | 1);
      t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
      return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
  }
  function seedOf(str) {
    var h = 2166136261;
    for (var i = 0; i < str.length; i++) { h ^= str.charCodeAt(i); h = Math.imul(h, 16777619); }
    return h >>> 0;
  }
  function rgb(hex) {
    var n = parseInt(hex.slice(1), 16);
    return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
  }
  function mix(c, d, x) { return [Math.round(lerp(c[0], d[0], x)), Math.round(lerp(c[1], d[1], x)), Math.round(lerp(c[2], d[2], x))]; }
  function css(c, a) { return 'rgba(' + c[0] + ',' + c[1] + ',' + c[2] + ',' + (a == null ? 1 : Math.round(a * 1000) / 1000) + ')'; }

  // keyed interpolates [p, value] keyframes with a smooth step between each,
  // for movements that hesitate (lids that fight to stay open).
  function keyed(keys, p) {
    if (p <= keys[0][0]) return keys[0][1];
    for (var i = 1; i < keys.length; i++) {
      if (p <= keys[i][0]) {
        var a = keys[i - 1], b = keys[i];
        return lerp(a[1], b[1], smooth(0, 1, (p - a[0]) / (b[0] - a[0])));
      }
    }
    return keys[keys.length - 1][1];
  }

  // The lids droop, snap back open twice, then give in.
  var LID_KEYS = [[0, 1], [0.2, 0.9], [0.33, 0.4], [0.39, 0.8], [0.55, 0.2], [0.62, 0.52], [0.79, 0.07], [0.85, 0.2], [0.97, 0], [1, 0]];
  function lidOpen(p) { return keyed(LID_KEYS, p); }

  // How open each eye look is, 0..1, through its build-up u.
  function eyeOpen(lk, u) {
    if (lk === 'almond') return keyed([[0, 0], [0.14, 0], [0.3, 0.17], [0.5, 0.15], [0.86, 1], [1, 1]], u);
    if (lk === 'rift') return keyed([[0, 0], [0.32, 0], [0.78, 1], [1, 1]], u);
    return 1;
  }

  var pure = {
    KINDS: KINDS, LOOKS: LOOKS, PUPILS: PUPILS, DEFAULT_LOOK: DEFAULT_LOOK, ESCAPE_AFTER: ESCAPE_AFTER, TEXT_IN: TEXT_IN, TEXT_OUT: TEXT_OUT,
    normalise: normalise, timeline: timeline, activeAt: activeAt, ending: ending,
    lidOpen: lidOpen, eyeOpen: eyeOpen, noise: noise, rng: rng
  };

  // ---------- Below here: drawing (browser only) ----------
  var play = typeof document === 'undefined' ? function () { throw new Error('ChronicleCutscene.play needs a browser'); } : (function () {

  // ---------- Style ----------

  var STYLE_ID = 'cs-cut-style';
  var STYLE_TEXT = [
    '.cs-cut{position:fixed;inset:0;z-index:var(--cs-cut-z,2147483000);container-type:size;color:#eef2ee;outline:none;touch-action:none;overscroll-behavior:contain;-webkit-tap-highlight-color:transparent;-webkit-user-select:none;user-select:none;contain:strict;transition:opacity .5s ease-in}',
    '.cs-cut.cs-cut-boxed{position:absolute;z-index:5}',
    '.cs-cut.cs-cut-leave{opacity:0}',
    '.cs-cut.cs-cut-quick{transition-duration:.25s}',
    '.cs-cut-veil{position:absolute;inset:0;pointer-events:none}',
    '.cs-cut-canvas{position:absolute;inset:0;width:100%;height:100%;display:block}',
    '.cs-cut-grain{position:absolute;inset:-64px;pointer-events:none;opacity:0;transition:opacity 3s ease-out;animation:cs-cut-grain .5s steps(4) infinite}',
    '@keyframes cs-cut-grain{0%{transform:translate(0,0)}25%{transform:translate(-23px,17px)}50%{transform:translate(19px,-29px)}75%{transform:translate(-11px,-7px)}100%{transform:translate(0,0)}}',
    '.cs-cut-words{position:absolute;left:0;right:0;display:flex;flex-direction:column;align-items:center;gap:.65em;box-sizing:border-box;padding:0 max(22px,env(safe-area-inset-right)) 0 max(22px,env(safe-area-inset-left));text-align:center;pointer-events:none}',
    '.cs-cut-words.cs-cut-mid{top:50%;transform:translateY(-50%)}',
    '.cs-cut-line{margin:0;max-width:min(32ch,100%);font-family:var(--font-heading,Georgia),Georgia,"Times New Roman",serif;color:var(--cs-cut-ink,#e9f3ea);text-wrap:balance;overflow-wrap:break-word;line-height:1.4}',
    '.cs-cut-whisper{font-style:italic;font-size:clamp(18px,4.6vw,30px);font-size:clamp(18px,4.6cqw,30px);letter-spacing:.035em;text-shadow:0 0 18px var(--cs-cut-haze,rgba(61,255,122,.35)),0 0 2px rgba(0,0,0,.9)}',
    '.cs-cut-w{display:inline-block;opacity:0;animation:cs-cut-whisper 1.9s cubic-bezier(.2,.7,.2,1) forwards}',
    '@keyframes cs-cut-whisper{0%{opacity:0;filter:blur(9px);transform:translateY(7px)}60%{opacity:.95}100%{opacity:1;filter:blur(0);transform:none}}',
    '.cs-cut-title{font-size:clamp(24px,7vw,54px);font-size:clamp(24px,7cqw,54px);letter-spacing:.2em;text-indent:.2em;text-transform:uppercase;font-weight:600;line-height:1.15;text-shadow:0 0 28px var(--cs-cut-haze,rgba(61,255,122,.45)),0 0 3px rgba(0,0,0,.9);animation:cs-cut-title 2.6s cubic-bezier(.16,.8,.2,1) forwards}',
    '@keyframes cs-cut-title{0%{opacity:0;filter:blur(12px);transform:scale(1.07)}45%{opacity:1}100%{opacity:1;filter:blur(0);transform:none}}',
    '.cs-cut-plain{font-size:clamp(16px,4vw,23px);font-size:clamp(16px,4cqw,23px);text-shadow:0 0 2px rgba(0,0,0,.9);animation:cs-cut-plain 1.3s ease-out forwards}',
    '@keyframes cs-cut-plain{from{opacity:0;transform:translateY(5px)}to{opacity:1;transform:none}}',
    '.cs-cut-line.cs-cut-gone{animation:cs-cut-gone 1.1s ease-in forwards}',
    '@keyframes cs-cut-gone{from{opacity:1}to{opacity:0;filter:blur(7px);transform:translateY(-5px)}}',
    // Small, widely spaced capitals: a chapter number, or the line under a place.
    '.cs-cut-caption{font-size:clamp(11px,2.3vw,15px);font-size:clamp(11px,2.3cqw,15px);letter-spacing:.42em;text-indent:.42em;text-transform:uppercase;line-height:1.3;text-shadow:0 0 2px rgba(0,0,0,.9);animation:cs-cut-plain 1.3s ease-out forwards}',
    // The corner card: small words at the bottom left, clear of film bars.
    '.cs-cut-words.cs-cut-corner{top:auto;right:auto;bottom:max(16%,calc(env(safe-area-inset-bottom) + 24px));max-width:72%;align-items:flex-start;gap:.3em;text-align:left;padding-left:max(6%,22px,env(safe-area-inset-left))}',
    '.cs-cut-corner .cs-cut-line{max-width:min(30ch,100%);line-height:1.25;text-indent:0}',
    '.cs-cut-corner .cs-cut-title{font-size:clamp(15px,3.2vw,26px);font-size:clamp(15px,3.2cqw,26px);letter-spacing:.08em}',
    '.cs-cut-corner .cs-cut-whisper,.cs-cut-corner .cs-cut-plain{font-size:clamp(13px,2.4vw,19px);font-size:clamp(13px,2.4cqw,19px)}',
    // Arrivals and leavings chosen apart from the style replace its own.
    '.cs-cut-line.cs-cut-in-fade{animation:cs-cut-fade 1.2s ease-out forwards}',
    '.cs-cut-line.cs-cut-in-rise{animation:cs-cut-rise 1.3s cubic-bezier(.2,.7,.2,1) forwards}',
    '@keyframes cs-cut-rise{from{opacity:0;transform:translateY(.6em)}to{opacity:1;transform:none}}',
    '.cs-cut-line.cs-cut-in-settle{animation:cs-cut-settle 1.9s cubic-bezier(.16,.8,.2,1) forwards}',
    // Drawn together by transform, never letter-spacing: spacing widens the
    // line, so a long title would wrap, then jump back to one line mid-move.
    '@keyframes cs-cut-settle{0%{opacity:0;filter:blur(8px);transform:scaleX(1.3)}55%{opacity:1}100%{opacity:1;filter:blur(0);transform:none}}',
    '.cs-cut-corner .cs-cut-line.cs-cut-in-settle{transform-origin:left center}',
    '.cs-cut-line.cs-cut-in-slide{animation:cs-cut-slide 1.1s cubic-bezier(.2,.8,.2,1) forwards}',
    '@keyframes cs-cut-slide{from{opacity:0;transform:translateX(-.9em)}to{opacity:1;transform:none}}',
    '.cs-cut-line.cs-cut-gone.cs-cut-out-fade{animation:cs-cut-fadeout 1s ease-in forwards}',
    '.cs-cut-line.cs-cut-gone.cs-cut-out-sink{animation:cs-cut-sink 1s ease-in forwards}',
    '@keyframes cs-cut-sink{from{opacity:1}to{opacity:0;transform:translateY(.5em)}}',
    '.cs-cut-line.cs-cut-gone.cs-cut-out-slide{animation:cs-cut-slideout .9s ease-in forwards}',
    '@keyframes cs-cut-slideout{from{opacity:1}to{opacity:0;transform:translateX(-.9em)}}',
    '.cs-cut-calm .cs-cut-line,.cs-cut-calm .cs-cut-w{animation-name:cs-cut-fade;animation-timing-function:ease-out}',
    '.cs-cut-calm .cs-cut-line.cs-cut-gone{animation-name:cs-cut-fadeout}',
    '@keyframes cs-cut-fade{from{opacity:0}to{opacity:1}}',
    '@keyframes cs-cut-fadeout{from{opacity:1}to{opacity:0}}',
    '.cs-cut-x{position:absolute;top:max(10px,env(safe-area-inset-top));right:max(10px,env(safe-area-inset-right));width:44px;height:44px;margin:0;padding:0;border:0;border-radius:50%;background:rgba(255,255,255,.07);color:rgba(255,255,255,.72);display:flex;align-items:center;justify-content:center;cursor:pointer;opacity:0;visibility:hidden;transition:opacity .5s ease-out,visibility 0s .5s,background-color .12s,color .12s}',
    '.cs-cut-x svg{width:18px;height:18px}',
    '.cs-cut-x.cs-cut-on{opacity:1;visibility:visible;transition:opacity .5s ease-out,background-color .12s,color .12s}',
    '.cs-cut-x:hover{background:rgba(255,255,255,.16);color:#fff}',
    '.cs-cut-x:active{transform:scale(.96)}',
    '.cs-cut-end{position:absolute;left:50%;bottom:max(16px,calc(env(safe-area-inset-bottom) + 10px));transform:translateX(-50%);min-height:44px;min-width:88px;margin:0;padding:0 20px;border:0;border-radius:22px;background:none;color:rgba(255,255,255,.6);font:500 15px/44px system-ui,-apple-system,"Segoe UI",sans-serif;letter-spacing:.08em;cursor:pointer;opacity:0;visibility:hidden;transition:opacity 1s ease-out,visibility 0s 1s,color .12s,background-color .12s}',
    '.cs-cut-end.cs-cut-on{opacity:1;visibility:visible;transition:opacity 1s ease-out,color .12s,background-color .12s}',
    '.cs-cut-end:hover{color:#fff;background:rgba(255,255,255,.08)}',
    '.cs-cut-x:focus-visible,.cs-cut-end:focus-visible{outline:2px solid rgba(255,255,255,.85);outline-offset:2px}',
    '.cs-cut-tapclose{cursor:pointer}',
    // A moment: the scene dims under a scrim and the question stands in the
    // middle, rising a little as it fades in; Calm fades, Off just shows it.
    '.cs-cut-scrim{position:absolute;inset:0;background:rgba(0,0,0,.58);opacity:0;pointer-events:none;transition:opacity .28s ease-out}',
    '.cs-cut-held .cs-cut-scrim{opacity:1}',
    // The scene's own words step back while the question stands, so the two
    // never print over each other.
    '.cs-cut-words{transition:opacity .28s ease-out}',
    '.cs-cut-held .cs-cut-words{opacity:0}',
    '.cs-cut-ask{position:absolute;left:0;right:0;top:50%;transform:translateY(-50%);display:flex;flex-direction:column;align-items:center;box-sizing:border-box;padding:0 max(22px,env(safe-area-inset-right)) 0 max(22px,env(safe-area-inset-left));text-align:center;animation:cs-cut-ask .28s cubic-bezier(.2,.7,.2,1) both}',
    '@keyframes cs-cut-ask{from{opacity:0;transform:translateY(calc(-50% + 10px))}to{opacity:1;transform:translateY(-50%)}}',
    '.cs-cut-ask.cs-cut-ask-gone{animation:cs-cut-fadeout .16s ease-in forwards}',
    '.cs-cut-calm .cs-cut-ask{animation-name:cs-cut-fade;animation-timing-function:ease-out}',
    '.cs-cut-calm .cs-cut-ask.cs-cut-ask-gone{animation-name:cs-cut-fadeout}',
    '.cs-cut-still .cs-cut-ask,.cs-cut-still .cs-cut-ask.cs-cut-ask-gone{animation:none}',
    '.cs-cut-still .cs-cut-scrim,.cs-cut-still .cs-cut-words{transition:none}',
    '.cs-cut-turn{margin:0 0 .9em;font:500 clamp(11px,2.3cqw,14px)/1.3 system-ui,-apple-system,"Segoe UI",sans-serif;letter-spacing:.38em;text-indent:.38em;text-transform:uppercase;color:rgba(255,255,255,.72)}',
    '.cs-cut-q{margin:0;max-width:min(30ch,100%);font-family:var(--font-heading,Georgia),Georgia,"Times New Roman",serif;font-size:clamp(20px,4.4cqw,32px);line-height:1.3;color:var(--cs-cut-ink,#e9f3ea);text-wrap:balance;overflow-wrap:break-word;text-shadow:0 0 2px rgba(0,0,0,.9)}',
    '.cs-cut-ways{display:flex;flex-wrap:wrap;justify-content:center;gap:10px;width:min(38em,100%);margin:1.4em 0 0;padding:0;list-style:none}',
    '.cs-cut-way{display:flex;flex-direction:column;align-items:center;justify-content:center;gap:4px;flex:0 1 11em;min-width:8.5em;min-height:72px;box-sizing:border-box;padding:12px 14px;border:1px solid rgba(255,255,255,.2);border-radius:10px;background:rgba(18,20,24,.82);font:600 15px/1.25 system-ui,-apple-system,"Segoe UI",sans-serif;color:#fff}',
    '.cs-cut-way span{font-weight:400;font-size:12.5px;color:rgba(255,255,255,.66)}',
    '.cs-cut-way[aria-disabled="true"]{opacity:.5}',
    'button.cs-cut-way{margin:0;cursor:pointer;transition:background-color .12s,border-color .12s}',
    'button.cs-cut-way:hover{background:rgba(40,44,50,.9);border-color:rgba(255,255,255,.4)}',
    'button.cs-cut-way:active{transform:scale(.98)}',
    'button.cs-cut-way:focus-visible{outline:2px solid rgba(255,255,255,.85);outline-offset:2px}',
    'button.cs-cut-way:disabled{opacity:.5;cursor:default}',
    '.cs-cut-body{display:flex;flex-direction:column;align-items:center;width:100%}',
    '.cs-cut-box{display:flex;flex-direction:column;align-items:stretch;gap:10px;width:min(30em,100%);margin:1.4em 0 0}',
    '.cs-cut-box textarea{box-sizing:border-box;width:100%;min-height:88px;padding:10px 12px;border:1px solid rgba(255,255,255,.28);border-radius:10px;background:rgba(18,20,24,.86);color:#fff;font:400 16px/1.45 system-ui,-apple-system,"Segoe UI",sans-serif;resize:vertical}',
    '.cs-cut-box textarea:focus{outline:2px solid rgba(255,255,255,.85);outline-offset:1px}',
    '.cs-cut-row{display:flex;flex-wrap:wrap;justify-content:center;align-items:center;gap:10px}',
    '.cs-cut-row .cs-cut-go{margin:0}',
    '.cs-cut-note+.cs-cut-row,.cs-cut-said+.cs-cut-row{margin-top:16px}',
    '.cs-cut-go:disabled{opacity:.6;cursor:default}',
    '.cs-cut-quiet{min-height:44px;margin:0;padding:0 14px;border:0;border-radius:22px;background:none;color:rgba(255,255,255,.7);font:500 15px/44px system-ui,-apple-system,"Segoe UI",sans-serif;cursor:pointer;transition:color .12s,background-color .12s}',
    '.cs-cut-quiet:hover{color:#fff;background:rgba(255,255,255,.08)}',
    '.cs-cut-quiet:focus-visible{outline:2px solid rgba(255,255,255,.85);outline-offset:2px}',
    '.cs-cut-note{margin:.9em 0 0;max-width:min(34em,100%);font:400 15px/1.45 system-ui,-apple-system,"Segoe UI",sans-serif;color:rgba(255,255,255,.72);overflow-wrap:break-word}',
    '.cs-cut-said{margin:1.2em 0 0;max-width:min(30em,100%);font:italic 400 17px/1.45 system-ui,-apple-system,"Segoe UI",sans-serif;color:#fff;overflow-wrap:break-word}',
    '.cs-cut-err{margin:0;font:500 14px/1.4 system-ui,-apple-system,"Segoe UI",sans-serif;color:#ffd2c8}',
    '.cs-cut-status{min-height:1.4em;margin:1em 0 0;font:400 14px/1.4 system-ui,-apple-system,"Segoe UI",sans-serif;color:rgba(255,255,255,.66)}',
    '.cs-cut-lines{margin:1.2em 0 0;padding:0;list-style:none;max-width:min(32em,100%)}',
    '.cs-cut-lines li{margin:0 0 .7em;font-family:var(--font-heading,Georgia),Georgia,"Times New Roman",serif;font-size:clamp(17px,3cqw,22px);line-height:1.4;color:var(--cs-cut-ink,#e9f3ea);overflow-wrap:break-word;animation:cs-cut-fade .28s ease-out both}',
    '.cs-cut-lines li span{display:block;margin-top:2px;font:400 13px/1.3 system-ui,-apple-system,"Segoe UI",sans-serif;color:rgba(255,255,255,.62)}',
    '.cs-cut-still .cs-cut-lines li{animation:none}',
    '.cs-cut-go{min-height:44px;min-width:120px;margin:1.4em 0 0;padding:0 22px;border:0;border-radius:22px;background:rgba(255,255,255,.14);color:#fff;font:500 15px/44px system-ui,-apple-system,"Segoe UI",sans-serif;letter-spacing:.04em;cursor:pointer;transition:background-color .12s}',
    '.cs-cut-go:hover{background:rgba(255,255,255,.24)}',
    '.cs-cut-go:active{transform:scale(.97)}',
    '.cs-cut-go:focus-visible{outline:2px solid rgba(255,255,255,.85);outline-offset:2px}',
    '@container (max-width:480px){.cs-cut-way{flex-basis:100%}}'
  ].join('\n');

  function injectStyle(doc) {
    if (doc.getElementById(STYLE_ID)) return;
    var st = doc.createElement('style');
    st.id = STYLE_ID;
    st.textContent = STYLE_TEXT;
    (doc.head || doc.documentElement).appendChild(st);
  }

  function prefersReduced() {
    try {
      var m = document.documentElement.getAttribute('data-motion');
      if (m === 'calm' || m === 'off') return true;
      return !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
    } catch (e) { return false; }
  }

  function canvasOf(w, h) {
    var c = document.createElement('canvas');
    c.width = Math.max(1, Math.round(w));
    c.height = Math.max(1, Math.round(h));
    return c;
  }

  // The film grain is one small noise tile, made once per page and moved by
  // CSS, so it costs the main thread nothing per frame.
  var grainURL = null;
  function grain() {
    if (grainURL !== null) return grainURL;
    try {
      var c = canvasOf(128, 128), g = c.getContext('2d'), d = g.createImageData(128, 128), r = rng(7);
      for (var i = 0; i < d.data.length; i += 4) {
        var v = Math.floor(r() * 255);
        d.data[i] = d.data[i + 1] = d.data[i + 2] = v;
        d.data[i + 3] = 255;
      }
      g.putImageData(d, 0, 0);
      grainURL = c.toDataURL('image/png');
    } catch (e) { grainURL = ''; }
    return grainURL;
  }

  // ---------- Sprites ----------
  // Soft shapes are drawn once per colour and stamped, which is far cheaper
  // than building gradients every frame.

  var spriteCache = {};
  function sprites(hex) {
    if (spriteCache[hex]) return spriteCache[hex];
    var col = rgb(hex), hot = mix(col, [255, 255, 255], 0.7), white = [255, 255, 255];
    var glow = canvasOf(256, 256), g = glow.getContext('2d');
    var gr = g.createRadialGradient(128, 128, 0, 128, 128, 128);
    gr.addColorStop(0, css(hot, 0.85));
    gr.addColorStop(0.1, css(col, 0.55));
    gr.addColorStop(0.3, css(col, 0.2));
    gr.addColorStop(0.6, css(col, 0.06));
    gr.addColorStop(1, css(col, 0));
    g.fillStyle = gr; g.fillRect(0, 0, 256, 256);

    var ember = canvasOf(32, 32), e = ember.getContext('2d');
    var eg = e.createRadialGradient(16, 16, 0, 16, 16, 16);
    eg.addColorStop(0, css(white, 1));
    eg.addColorStop(0.2, css(hot, 0.95));
    eg.addColorStop(0.45, css(col, 0.5));
    eg.addColorStop(1, css(col, 0));
    e.fillStyle = eg; e.fillRect(0, 0, 32, 32);

    spriteCache[hex] = { glow: glow, ember: ember };
    return spriteCache[hex];
  }

  // stamp draws a sprite centred on x, y, rotated by a, w by h.
  function stamp(g, img, x, y, w, h, a, alpha) {
    if (alpha <= 0.003) return;
    g.globalAlpha = alpha > 1 ? 1 : alpha;
    if (a) {
      g.save();
      g.translate(x, y);
      g.rotate(a);
      g.drawImage(img, -w / 2, -h / 2, w, h);
      g.restore();
    } else {
      g.drawImage(img, x - w / 2, y - h / 2, w, h);
    }
    g.globalAlpha = 1;
  }

  // ---------- The background ----------

  // A low-resolution buffer the soft darkness is drawn into; scaled up to the
  // screen it blurs for free.
  function Buffer(scale, blur) {
    this.scale = scale;
    this.blur = blur;
    this.c = canvasOf(2, 2);
    this.g = this.c.getContext('2d');
    // A canvas filter blurs every draw call on its own, so the whole buffer
    // is blurred once, into a second one.
    this.filter = typeof this.g.filter === 'string';
    if (this.filter) { this.c2 = canvasOf(2, 2); this.g2 = this.c2.getContext('2d'); }
  }
  Buffer.prototype.size = function (w, h) {
    this.w = Math.max(24, Math.round(w * this.scale));
    this.h = Math.max(24, Math.round(h * this.scale));
    this.c.width = this.w; this.c.height = this.h;
    if (this.c2) { this.c2.width = this.w; this.c2.height = this.h; }
  };
  Buffer.prototype.out = function () {
    if (!this.filter) return this.c;
    this.g2.filter = 'none';
    this.g2.clearRect(0, 0, this.w, this.h);
    this.g2.filter = 'blur(' + this.blur + 'px)';
    this.g2.drawImage(this.c, 0, 0);
    return this.c2;
  };

  // The edge spots of the falling-asleep looks: where each starts on the
  // border, how far in it creeps and when it sets off.
  function edgeSpots(r, n) {
    var out = [];
    for (var i = 0; i < n; i++) {
      var side = i % 4, along = (i + r()) / n * 4 % 1;
      out.push({
        side: side,
        along: 0.08 + 0.84 * ((along + r() * 0.25) % 1),
        size: 0.22 + r() * 0.2,
        depth: 0.08 + r() * 0.26,
        delay: r() * 0.4,
        phase: r() * 6.28,
        speed: 0.6 + r() * 0.8,
        drift: r() * 100
      });
    }
    return out;
  }
  function edgePoint(s, w, h) {
    var m = Math.min(w, h) * 0.06;
    if (s.side === 0) return { x: s.along * w, y: -m, nx: 0, ny: 1 };
    if (s.side === 1) return { x: w + m, y: s.along * h, nx: -1, ny: 0 };
    if (s.side === 2) return { x: (1 - s.along) * w, y: h + m, nx: 0, ny: -1 };
    return { x: -m, y: (1 - s.along) * h, nx: 1, ny: 0 };
  }
  // Dark spots are stamped from two prepared sprites (soft, and ink with a
  // darker rim); building a gradient for each would cost far more.
  var spotSprites = null;
  function spotSprite(rim) {
    if (!spotSprites) {
      spotSprites = [false, true].map(function (withRim) {
        var c = canvasOf(64, 64), g = c.getContext('2d'), gr = g.createRadialGradient(32, 32, 0, 32, 32, 32);
        if (withRim) {
          gr.addColorStop(0, 'rgba(0,0,0,0.82)');
          gr.addColorStop(0.78, 'rgba(0,0,0,1)');
          gr.addColorStop(1, 'rgba(0,0,0,0)');
        } else {
          // Close to a Gaussian, so no spot ever shows an edge.
          gr.addColorStop(0, 'rgba(0,0,0,1)');
          gr.addColorStop(0.25, 'rgba(0,0,0,0.86)');
          gr.addColorStop(0.5, 'rgba(0,0,0,0.52)');
          gr.addColorStop(0.75, 'rgba(0,0,0,0.18)');
          gr.addColorStop(1, 'rgba(0,0,0,0)');
        }
        g.fillStyle = gr;
        g.fillRect(0, 0, 64, 64);
        return c;
      });
    }
    return spotSprites[rim ? 1 : 0];
  }
  function softSpot(g, x, y, r, a, rim) {
    if (r < 0.5 || a <= 0.004) return;
    g.globalAlpha = a > 1 ? 1 : a;
    g.drawImage(spotSprite(rim), x - r, y - r, r * 2, r * 2);
    g.globalAlpha = 1;
  }


  function inkBlooms(r) {
    var out = [];
    for (var i = 0; i < 13; i++) {
      var tds = [], k = 2 + Math.floor(r() * 2);
      for (var j = 0; j < k; j++) tds.push({ a: (r() - 0.5) * 1.6, curl: (r() - 0.5) * 3.2, len: 0.3 + r() * 0.45, seed: r() * 100, w: 0.8 + r() * 0.7 });
      out.push({ side: i % 4, along: 0.05 + r() * 0.9, delay: r() * 0.45, size: 0.1 + r() * 0.12, tendrils: tds });
    }
    return out;
  }
  function floaters(r, n) {
    var out = [];
    for (var i = 0; i < n; i++) {
      // Each spot is a loose cluster of blobs, so none reads as a circle.
      var parts = [];
      for (var k = 0; k < 4; k++) parts.push({ dx: (r() - 0.5) * 1.6, dy: (r() - 0.5) * 1.2, k: 0.45 + r() * 0.6 });
      out.push({ x: 0.15 + r() * 0.7, y: 0.12 + r() * 0.7, size: 0.06 + r() * 0.08, delay: 0.15 + r() * 0.45, s: r() * 100, parts: parts });
    }
    return out;
  }

  function Background(bg, seed, rm, veil) {
    var r = rng(seed);
    this.kind = bg.kind;
    this.look = bg.params.look || '';
    this.rm = rm;
    this.veil = veil;
    this.veilSet = '';
    if (this.kind !== 'fall-asleep' || rm) return;
    if (this.look === 'ink') {
      this.buf = new Buffer(0.25, 1.5);
      this.blooms = inkBlooms(r);
    } else if (this.look === 'eyelids') {
      this.buf = new Buffer(1 / 6, 2.2);
      this.spots = edgeSpots(r, 18);
    } else {
      this.buf = new Buffer(1 / 6, 2.4);
      this.spots = edgeSpots(r, 10);
      this.floaters = floaters(r, 8);
    }
  }
  Background.prototype.resize = function (w, h) {
    this.w = w; this.h = h;
    if (this.buf) this.buf.size(w, h);
  };
  Background.prototype.setVeil = function (v) {
    if (!this.veil || v === this.veilSet) return;
    this.veilSet = v;
    if (v === 'none') { this.veil.style.display = 'none'; return; }
    this.veil.style.display = '';
    this.veil.style.webkitBackdropFilter = v;
    this.veil.style.backdropFilter = v;
  };
  Background.prototype.draw = function (ctx, t, p) {
    var W = ctx.canvas.width, H = ctx.canvas.height;
    if (this.kind === 'none') return;
    if (this.kind === 'black') { ctx.fillStyle = '#000'; ctx.fillRect(0, 0, W, H); return; }
    if (this.kind === 'fade-to-black' || this.rm) {
      ctx.fillStyle = 'rgba(0,0,0,' + easeInOut(p) + ')';
      ctx.fillRect(0, 0, W, H);
      return;
    }
    // Once it is fully dark there is nothing left to draw but black.
    if (p >= 1) { this.setVeil('none'); ctx.fillStyle = '#000'; ctx.fillRect(0, 0, W, H); return; }
    var b = this.buf, g = b.g;
    g.setTransform(1, 0, 0, 1, 0, 0);
    g.globalCompositeOperation = 'source-over';
    g.clearRect(0, 0, b.w, b.h);
    if (this.look === 'ink') this.ink(g, b.w, b.h, t, p);
    else if (this.look === 'eyelids') this.lids(g, b.w, b.h, t, p);
    else this.drift(g, b.w, b.h, t, p);
    ctx.imageSmoothingEnabled = true;
    if ('imageSmoothingQuality' in ctx) ctx.imageSmoothingQuality = 'high';
    ctx.drawImage(b.out(), 0, 0, W, H);
    var last = smooth(0.82, 1, p);
    if (last > 0) { ctx.fillStyle = 'rgba(0,0,0,' + last + ')'; ctx.fillRect(0, 0, W, H); }
  };

  // Shared by the looks: soft dark patches that set off from the border,
  // creep inward on a wandering line and breathe as they go.
  Background.prototype.edges = function (g, w, h, t, p, reach, strength) {
    var m = Math.min(w, h);
    this.spots.forEach(function (s) {
      var q = easeInOut(clamp01((p - s.delay) / (1 - s.delay * 0.7)));
      if (q <= 0) return;
      var e = edgePoint(s, w, h);
      var d = s.depth * q * reach * m;
      var wob = (noise(t * 0.18 + s.drift) - 0.5) * m * 0.3;
      var x = e.x + e.nx * d - e.ny * wob, y = e.y + e.ny * d + e.nx * wob;
      var r = s.size * m * (0.45 + 1.9 * q) * (1 + 0.1 * Math.sin(t * s.speed * 1.4 + s.phase));
      var a = Math.min(1, 0.3 + 0.8 * q) * (0.82 + 0.18 * Math.sin(t * s.speed + s.phase * 2)) * strength;
      softSpot(g, x, y, r, a, false);
    });
  };

  Background.prototype.lids = function (g, w, h, t, p) {
    var R = Math.sqrt(w * w + h * h) / 2, cx = w / 2, cy = h / 2;
    var inner = R * Math.max(0, 0.9 - 0.95 * p);
    var vg = g.createRadialGradient(cx, cy, inner, cx, cy, inner + R * 0.85);
    vg.addColorStop(0, 'rgba(0,0,0,0)');
    vg.addColorStop(1, 'rgba(0,0,0,' + lerp(0.4, 1, p) + ')');
    g.fillStyle = vg; g.fillRect(0, 0, w, h);
    this.edges(g, w, h, t, p, 1.6, 1);
    // A tremble while the lids fight to stay open.
    var o = clamp01(lidOpen(p) + (noise(t * 3.1) - 0.5) * 0.03 * (1 - p));
    var gap = Math.pow(o, 1.35) * 1.15 * h;
    lid(g, w, h, cy, gap, -1);
    lid(g, w, h, cy, gap * 0.8, 1);
  };
  // One eyelid: a shadow that reaches past its edge, then the lid itself.
  function lid(g, w, h, cy, gap, dir) {
    var pad = w * 0.12, edge = dir < 0 ? -pad : h + pad;
    var passes = [[0.7, 0.3], [0.88, 0.55], [1, 1]];
    for (var i = 0; i < passes.length; i++) {
      var gp = gap * passes[i][0];
      g.fillStyle = 'rgba(4,1,2,' + passes[i][1] + ')';
      g.beginPath();
      g.moveTo(-pad, edge);
      g.lineTo(w + pad, edge);
      g.lineTo(w + pad, cy + dir * gp * 0.5);
      g.quadraticCurveTo(w / 2, cy + dir * gp * 1.5, -pad, cy + dir * gp * 0.5);
      g.closePath();
      g.fill();
    }
  }

  Background.prototype.ink = function (g, w, h, t, p) {
    var m = Math.min(w, h);
    g.fillStyle = 'rgba(0,0,0,' + (0.3 * smooth(0.25, 1, p)) + ')';
    g.fillRect(0, 0, w, h);
    this.blooms.forEach(function (bl) {
      var q = clamp01((p - bl.delay) / (1 - bl.delay * 0.8));
      if (q <= 0) return;
      var f = easeOut(q), e = edgePoint(bl, w, h);
      softSpot(g, e.x, e.y, m * bl.size * (0.6 + 2.2 * f), 0.5 + 0.45 * f, true);
      softSpot(g, e.x + e.nx * m * bl.size * f, e.y + e.ny * m * bl.size * f, m * bl.size * (0.4 + 1.4 * f), 0.4 * f, false);
      bl.tendrils.forEach(function (td) {
        // Many small overlapping stamps along a curling path, with feathery
        // wisps off its sides, read as one continuous tendril of ink.
        var steps = 22, x = e.x, y = e.y, ang = Math.atan2(e.ny, e.nx) + td.a;
        var reach = f * steps, step = td.len * m / steps * 1.15;
        for (var j = 0; j < reach; j++) {
          ang += (noise(td.seed + j * 0.22 + t * 0.04) - 0.5) * td.curl * 0.34;
          var part = Math.min(1, reach - j);
          x += Math.cos(ang) * step * part;
          y += Math.sin(ang) * step * part;
          var taper = 1 - j / steps * 0.5;
          var rad = m * 0.085 * td.w * taper * (0.55 + 0.75 * f) * (1 + 0.1 * Math.sin(t * 0.7 + j * 0.4 + td.seed));
          softSpot(g, x, y, rad * (0.5 + 0.5 * part), 0.3 * part, false);
          if (j % 2 === 1) {
            // Billows off alternate sides, so the plume's edge curls.
            var side = Math.sin(j * 0.9 + td.seed + t * 0.15) * 0.9, px = -Math.sin(ang), py = Math.cos(ang);
            softSpot(g, x + px * rad * side, y + py * rad * side, rad * 0.8, 0.24 * part, false);
          }
        }
      });
    });
  };

  Background.prototype.drift = function (g, w, h, t, p) {
    // The real page beneath loses focus in waves, as eyes do when they fight
    // sleep, while its colour drains and it dims.
    if (this.veil) {
      var nod = keyed([[0, 0], [0.24, 0.6], [0.32, 0.22], [0.5, 0.92], [0.58, 0.5], [0.74, 1], [1, 1]], p);
      var blur = Math.round((6.5 * nod * smooth(0, 0.3, p) + 2 * p) * 4) / 4;
      var sat = Math.round((1 - 0.95 * smooth(0.04, 0.6, p)) * 50) / 50;
      var bri = Math.round((1 - 0.5 * smooth(0.12, 0.95, p)) * 50) / 50;
      this.setVeil('blur(' + blur + 'px) saturate(' + sat + ') brightness(' + bri + ')');
    }
    var R = Math.sqrt(w * w + h * h) / 2, cx = w / 2, cy = h / 2, m = Math.min(w, h);
    // Tunnel vision: black everywhere, with a soft, uneven hole that closes.
    g.fillStyle = '#000';
    g.fillRect(0, 0, w, h);
    g.globalCompositeOperation = 'destination-out';
    var close = Math.pow(p, 0.8);
    for (var k = 0; k < 5; k++) {
      var ox = (noise(t * 0.11 + k * 13) - 0.5) * m * 0.22, oy = (noise(t * 0.09 + k * 29) - 0.5) * m * 0.18;
      var r = R * lerp(1.55, 0.04, close) * (0.78 + 0.44 * noise(t * 0.21 + k * 7));
      var gr = g.createRadialGradient(cx + ox, cy + oy, 0, cx + ox, cy + oy, r);
      gr.addColorStop(0, 'rgba(0,0,0,1)');
      gr.addColorStop(0.55, 'rgba(0,0,0,0.93)');
      gr.addColorStop(1, 'rgba(0,0,0,0)');
      g.fillStyle = gr;
      g.fillRect(cx + ox - r, cy + oy - r, r * 2, r * 2);
    }
    g.globalCompositeOperation = 'source-over';
    this.edges(g, w, h, t, p, 1.2, 0.8);
    // Dark spots float in what is left of sight, sinking slowly.
    this.floaters.forEach(function (f) {
      var a = smooth(f.delay, f.delay + 0.25, p) * 0.62;
      if (a <= 0) return;
      var x = (f.x + (noise(t * 0.06 + f.s) - 0.5) * 0.25) * w;
      var y = (f.y + (noise(t * 0.05 + f.s + 50) - 0.5) * 0.2 + t * 0.006) * h;
      var rad = m * f.size * (1 + 0.6 * p);
      f.parts.forEach(function (q, k) {
        var br = 1 + 0.18 * Math.sin(t * (0.5 + 0.2 * k) + f.s + k);
        softSpot(g, x + q.dx * rad * (1 + 0.2 * Math.sin(t * 0.3 + k)), y + q.dy * rad, rad * q.k * br, a * 0.55, false);
      });
    });
  };

  // ---------- Embers ----------

  // A few hundred sparks at most, each stamped from one sprite.
  function Embers(hex, rm) {
    this.sp = sprites(hex);
    this.rm = rm;
    this.list = [];
    this.acc = 0;
  }
  Embers.prototype.step = function (dt, rate, emit) {
    if (this.rm) return;
    this.acc = Math.min(4, this.acc + rate * dt);
    while (this.acc >= 1) {
      this.acc -= 1;
      if (this.list.length < 180) this.list.push(emit());
    }
    var keep = [];
    for (var i = 0; i < this.list.length; i++) {
      var e = this.list[i];
      e.age += dt;
      if (e.age >= e.life) continue;
      e.vx += (noise(e.s + e.age * 0.9) - 0.5) * 70 * dt;
      e.vx *= 1 - 0.6 * dt;
      e.vy -= e.lift * dt;
      e.x += e.vx * dt;
      e.y += e.vy * dt;
      keep.push(e);
    }
    this.list = keep;
  };
  Embers.prototype.draw = function (ctx, alpha) {
    if (!this.list.length) return;
    ctx.globalCompositeOperation = 'lighter';
    for (var i = 0; i < this.list.length; i++) {
      var e = this.list[i], k = e.age / e.life;
      var a = Math.pow(Math.sin(Math.PI * k), 0.7) * e.a * (0.65 + 0.35 * noise(e.s + e.age * 9)) * alpha;
      var size = e.size * (1 - k * 0.55) * 4;
      stamp(ctx, this.sp.ember, e.x, e.y, size, size, 0, a);
    }
    ctx.globalCompositeOperation = 'source-over';
  };
  function ember(x, y, vx, vy, life, size, lift) {
    return { x: x, y: y, vx: vx, vy: vy, life: life, size: size, lift: lift, age: 0, a: 0.6 + Math.random() * 0.4, s: Math.random() * 100 };
  }

  // The embers overlay: sparks rising off the bottom of the screen.
  function EmberLayer(ov, rm) {
    this.col = rgb(ov.params.color);
    this.e = new Embers(ov.params.color, rm);
    this.rm = rm;
  }
  EmberLayer.prototype.layout = function (w, h) { this.w = w; this.h = h; };
  EmberLayer.prototype.draw = function (ctx, t, u, after, dt, alpha) {
    var w = this.w, h = this.h;
    var heat = smooth(0, 1, u);
    var gr = ctx.createLinearGradient(0, h, 0, h * 0.55);
    gr.addColorStop(0, css(this.col, 0.16 * heat * alpha));
    gr.addColorStop(1, css(this.col, 0));
    ctx.globalCompositeOperation = 'lighter';
    ctx.fillStyle = gr;
    ctx.fillRect(0, h * 0.55, w, h * 0.45);
    ctx.globalCompositeOperation = 'source-over';
    this.e.step(dt, (8 + 34 * heat) * Math.max(0.6, w / 900), function () {
      return ember(Math.random() * w, h + 8, (Math.random() - 0.5) * 30, -(30 + Math.random() * 70), 2.5 + Math.random() * 4, 0.8 + Math.random() * 2.2, 4 + Math.random() * 8);
    });
    this.e.draw(ctx, alpha);
  };

  // Film bars: black bands slide in from the top and bottom over the layer's
  // build-up and stay, framing whatever is under them like a widescreen film.
  // Under reduced motion they are simply there, fading in.
  var BAR = 0.12;
  function Letterbox(rm) { this.rm = rm; }
  Letterbox.prototype.layout = function (w, h) { this.w = w; this.h = h; };
  Letterbox.prototype.draw = function (ctx, t, u, after, dt, alpha) {
    var w = this.w, h = this.h, bar = Math.ceil(h * BAR);
    var off = this.rm ? 0 : Math.round((1 - easeOut(u)) * bar);
    ctx.globalAlpha = alpha;
    ctx.fillStyle = '#000';
    ctx.fillRect(0, -off, w, bar);
    ctx.fillRect(0, h - bar + off, w, bar);
    ctx.globalAlpha = 1;
  };

  var WHITE = [255, 255, 255], BLACK = [0, 0, 0];

  // ---------- Weather and atmosphere ----------
  // Layers that set a place or a mood. Each builds in over its build-up and
  // then lives on its own clock. Under Calm and Off the clock stands still,
  // so each is one quiet frame that fades in, and nothing ever flashes.

  // Rain: two depths of slanting streaks under an overcast dimming, with a
  // mist where it lands. Every streak shares one path per depth, so a phone
  // draws a downpour in two strokes.
  var SLANT = 0.2;
  function Rain(ov, seed, rm) { this.col = rgb(ov.params.color); this.rm = rm; this.seed = seed; this.drops = []; }
  Rain.prototype.layout = function (w, h) {
    this.w = w; this.h = h;
    var r = rng(this.seed), n = Math.min(340, Math.round(w * h / 4800));
    this.drops = [];
    for (var i = 0; i < n; i++) this.drops.push({ x: r() * (w + h * SLANT), y: r() * h, z: r(), s: r() });
  };
  Rain.prototype.draw = function (ctx, t, u, after, dt, alpha) {
    var w = this.w, h = this.h, dens = smooth(0, 1, u), tt = this.rm ? 0 : t;
    ctx.fillStyle = 'rgba(4,8,14,' + (0.3 * dens * alpha) + ')';
    ctx.fillRect(0, 0, w, h);
    var mist = ctx.createLinearGradient(0, h, 0, h * 0.72);
    mist.addColorStop(0, css(this.col, 0.14 * dens * alpha));
    mist.addColorStop(1, css(this.col, 0));
    ctx.fillStyle = mist;
    ctx.fillRect(0, h * 0.72, w, h * 0.28);
    ctx.lineCap = 'round';
    var passes = [[0, 0.55, 1, 0.2], [0.55, 1.01, 1.6, 0.4]];
    for (var p = 0; p < passes.length; p++) {
      var pz = passes[p];
      ctx.beginPath();
      for (var i = 0; i < this.drops.length; i++) {
        var d = this.drops[i];
        if (d.z < pz[0] || d.z >= pz[1] || d.s > dens) continue;
        var len = 12 + 30 * d.z, speed = 800 + 1000 * d.z;
        var y = (d.y + tt * speed) % (h + len) - len / 2;
        var x = d.x - y * SLANT;
        ctx.moveTo(x, y);
        ctx.lineTo(x + len * SLANT, y - len);
      }
      ctx.lineWidth = pz[2];
      ctx.strokeStyle = css(this.col, pz[3] * alpha);
      ctx.stroke();
    }
  };

  // Lightning: the clouds gather and glow, then a forked bolt strikes once
  // the layer has built, with one flash, and strikes again every seven to
  // eleven seconds. One flash a strike, never a strobe; under Calm and Off
  // there is no flash and no second strike: the first bolt glows in and
  // stays, faint.
  function Lightning(ov, seed, rm) {
    this.col = rgb(ov.params.color);
    this.hot = mix(this.col, WHITE, 0.65);
    this.rm = rm;
    this.seed = seed;
    this.k = -1;
    this.bolt = null;
  }
  Lightning.prototype.layout = function (w, h) { this.w = w; this.h = h; this.k = -1; };
  // fork splits a line into a jagged path by moving each midpoint sideways.
  function fork(r, a, b, rough, depth, out) {
    if (depth === 0) { out.push(b); return; }
    var mx = (a[0] + b[0]) / 2 + (r() - 0.5) * rough, my = (a[1] + b[1]) / 2 + (r() - 0.5) * rough * 0.25;
    fork(r, a, [mx, my], rough / 2, depth - 1, out);
    fork(r, [mx, my], b, rough / 2, depth - 1, out);
  }
  Lightning.prototype.strike = function (k) {
    var r = rng(this.seed * 31 + k * 7 + 1), w = this.w, h = this.h;
    var x0 = w * (0.25 + 0.5 * r()), x1 = x0 + (r() - 0.5) * w * 0.3, y1 = h * (0.7 + 0.25 * r());
    var main = [[x0, -10]];
    fork(r, [x0, -10], [x1, y1], w * 0.22, 6, main);
    var paths = [main];
    var branches = 2 + Math.floor(r() * 3);
    for (var i = 0; i < branches; i++) {
      var from = main[2 + Math.floor(r() * (main.length * 0.6))];
      var to = [from[0] + (r() - 0.5) * w * 0.35, from[1] + h * (0.12 + 0.2 * r())];
      var br = [from];
      fork(r, from, to, w * 0.1, 4, br);
      paths.push(br);
    }
    this.bolt = paths;
    // Every other strike after the first is further off: a flash in the
    // clouds with no bolt.
    this.far = k > 0 && k % 2 === 1;
  };
  Lightning.prototype.draw = function (ctx, t, u, after, dt, alpha) {
    var w = this.w, h = this.h, dens = smooth(0, 1, u);
    ctx.fillStyle = 'rgba(5,7,16,' + (0.32 * dens * alpha) + ')';
    ctx.fillRect(0, 0, w, h);
    var stir = this.rm ? 0.6 : 0.45 + 0.55 * noise(t * 1.7 + this.seed);
    var sky = ctx.createRadialGradient(w * 0.5, -h * 0.2, 0, w * 0.5, -h * 0.2, h * 0.9);
    sky.addColorStop(0, css(this.col, 0.12 * dens * stir * alpha));
    sky.addColorStop(1, css(this.col, 0));
    ctx.globalCompositeOperation = 'lighter';
    ctx.fillStyle = sky;
    ctx.fillRect(0, 0, w, h);
    ctx.globalCompositeOperation = 'source-over';
    if (after < 0) return;
    // Strike k falls at s; find the latest one already due.
    var k = 0, s = 0;
    for (; !this.rm;) {
      var gap = 7 + 4 * hash(this.seed + k + 1);
      if (s + gap > after) break;
      s += gap; k++;
    }
    if (k !== this.k) { this.k = k; this.strike(k); }
    var age = after - s;
    if (!this.rm) {
      var flash = Math.exp(-age * 9) * (k === 0 ? 0.5 : this.far ? 0.18 : 0.3);
      if (flash > 0.004) { ctx.fillStyle = css(this.hot, flash * alpha); ctx.fillRect(0, 0, w, h); }
    }
    if (this.far) return;
    var glow = this.rm ? 0.6 * smooth(0, 0.8, age) : age < 0.06 ? 1 : Math.exp(-(age - 0.06) * 3.4);
    if (glow < 0.01) return;
    ctx.globalCompositeOperation = 'lighter';
    ctx.lineJoin = 'round';
    ctx.lineCap = 'round';
    var widths = [10, 4, 1.5], alphas = [0.1, 0.32, 0.95];
    for (var p = 0; p < 3; p++) {
      ctx.lineWidth = widths[p];
      ctx.strokeStyle = css(p === 2 ? WHITE : this.hot, alphas[p] * glow * alpha);
      for (var b = 0; b < this.bolt.length; b++) {
        var path = this.bolt[b];
        ctx.globalAlpha = b === 0 ? 1 : 0.55;
        ctx.beginPath();
        ctx.moveTo(path[0][0], path[0][1]);
        for (var i = 1; i < path.length; i++) ctx.lineTo(path[i][0], path[i][1]);
        ctx.stroke();
      }
    }
    ctx.globalAlpha = 1;
    ctx.globalCompositeOperation = 'source-over';
  };

  // One soft round dot per colour, stamped for snow and bright stars.
  var dotCache = {};
  function dot(hex) {
    if (dotCache[hex]) return dotCache[hex];
    var col = rgb(hex), c = canvasOf(32, 32), g = c.getContext('2d');
    var gr = g.createRadialGradient(16, 16, 0, 16, 16, 16);
    gr.addColorStop(0, css(mix(col, WHITE, 0.6), 1));
    gr.addColorStop(0.35, css(col, 0.7));
    gr.addColorStop(1, css(col, 0));
    g.fillStyle = gr; g.fillRect(0, 0, 32, 32);
    dotCache[hex] = c;
    return c;
  }

  // Snow: flakes at three depths drift down and sway on a light wind; the
  // near ones are bigger, brighter and quicker.
  function Snow(ov, seed, rm) { this.hex = ov.params.color; this.col = rgb(this.hex); this.rm = rm; this.seed = seed; this.flakes = []; }
  Snow.prototype.layout = function (w, h) {
    this.w = w; this.h = h;
    var r = rng(this.seed), n = Math.min(240, Math.round(w * h / 5600));
    this.flakes = [];
    for (var i = 0; i < n; i++) this.flakes.push({ x: r() * w, y: r() * h, z: r(), ph: r() * 6.28, s: r() });
  };
  Snow.prototype.draw = function (ctx, t, u, after, dt, alpha) {
    var w = this.w, h = this.h, dens = smooth(0, 1, u), tt = this.rm ? 0 : t, img = dot(this.hex);
    var hush = ctx.createLinearGradient(0, h, 0, h * 0.6);
    hush.addColorStop(0, css(this.col, 0.1 * dens * alpha));
    hush.addColorStop(1, css(this.col, 0));
    ctx.fillStyle = hush;
    ctx.fillRect(0, h * 0.6, w, h * 0.4);
    for (var i = 0; i < this.flakes.length; i++) {
      var f = this.flakes[i];
      if (f.s > dens) continue;
      var size = 3 + 10 * f.z * f.z;
      var y = (f.y + tt * (22 + 60 * f.z)) % (h + 20) - 10;
      var x = f.x + Math.sin(tt * (0.5 + 0.6 * f.z) + f.ph) * 20 * (0.4 + f.z) + tt * 10 * f.z;
      x = ((x % (w + 20)) + w + 20) % (w + 20) - 10;
      stamp(ctx, img, x, y, size, size, 0, (0.45 + 0.55 * f.z) * alpha);
    }
  };

  // Fog: three banks of mist roll across the lower screen at different
  // speeds, each a wrapped strip painted once and slid sideways.
  function fogStrip(hex, seed) {
    var c = canvasOf(512, 192), g = c.getContext('2d'), r = rng(seed), col = rgb(hex);
    var blob = canvasOf(64, 64), bg = blob.getContext('2d'), gr = bg.createRadialGradient(32, 32, 0, 32, 32, 32);
    gr.addColorStop(0, css(col, 0.5));
    gr.addColorStop(0.5, css(col, 0.22));
    gr.addColorStop(1, css(col, 0));
    bg.fillStyle = gr; bg.fillRect(0, 0, 64, 64);
    for (var i = 0; i < 30; i++) {
      var x = r() * 512, y = 96 + (r() + r() - 1) * 44, s = 90 + r() * 160, a = 0.5 + r() * 0.5;
      for (var k = -1; k <= 1; k++) stamp(g, blob, x + k * 512, y, s * 1.8, s * 0.55, 0, a);
    }
    // Fade the strip out at the top and bottom so no bank shows an edge.
    g.globalCompositeOperation = 'destination-in';
    var m = g.createLinearGradient(0, 0, 0, 192);
    m.addColorStop(0, 'rgba(0,0,0,0)');
    m.addColorStop(0.35, 'rgba(0,0,0,1)');
    m.addColorStop(0.65, 'rgba(0,0,0,1)');
    m.addColorStop(1, 'rgba(0,0,0,0)');
    g.fillStyle = m; g.fillRect(0, 0, 512, 192);
    return c;
  }
  function Fog(ov, seed, rm) {
    this.col = rgb(ov.params.color);
    this.rm = rm;
    this.strips = [fogStrip(ov.params.color, seed), fogStrip(ov.params.color, seed + 3), fogStrip(ov.params.color, seed + 9)];
  }
  Fog.prototype.layout = function (w, h) { this.w = w; this.h = h; };
  var FOG_BANKS = [[0.52, 9, 0.4], [0.68, -15, 0.55], [0.84, 24, 0.75]];
  Fog.prototype.draw = function (ctx, t, u, after, dt, alpha) {
    var w = this.w, h = this.h, dens = smooth(0, 1, u), tt = this.rm ? 0 : t;
    ctx.fillStyle = css(mix(this.col, BLACK, 0.85), 0.25 * dens * alpha);
    ctx.fillRect(0, 0, w, h);
    var sw = w * 1.5, sh = h * 0.5, rise = this.rm ? 0 : (1 - easeOut(u)) * h * 0.18;
    var ground = ctx.createLinearGradient(0, h, 0, h * 0.5 + rise);
    ground.addColorStop(0, css(this.col, 0.26 * dens * alpha));
    ground.addColorStop(1, css(this.col, 0));
    ctx.fillStyle = ground;
    ctx.fillRect(0, h * 0.5, w, h * 0.5);
    for (var b = 0; b < FOG_BANKS.length; b++) {
      var bank = FOG_BANKS[b];
      var off = ((tt * bank[1] + b * 170) % sw + sw) % sw;
      var y = h * bank[0] - sh / 2 + rise + Math.sin(tt * 0.15 + b) * h * 0.012;
      ctx.globalAlpha = bank[2] * dens * alpha;
      ctx.drawImage(this.strips[b], off - sw, y, sw, sh);
      ctx.drawImage(this.strips[b], off, y, sw, sh);
    }
    ctx.globalAlpha = 1;
  };

  // Stars: a night sky that comes out a star at a time over a faint band
  // of nebula, twinkles, and now and then lets a star fall.
  function Stars(ov, seed, rm) { this.hex = ov.params.color; this.col = rgb(this.hex); this.rm = rm; this.seed = seed; }
  Stars.prototype.layout = function (w, h) {
    this.w = w; this.h = h;
    var r = rng(this.seed), n = Math.min(420, Math.round(w * h / 2400));
    this.list = [];
    for (var i = 0; i < n; i++) this.list.push({ x: r() * w, y: Math.pow(r(), 1.3) * h, b: r(), ph: r() * 6.28, sp: 0.6 + r() * 2.2, s: r() });
    this.band = [];
    for (i = 0; i < 7; i++) this.band.push({ x: w * (i / 6), y: h * (0.62 - 0.45 * (i / 6)) + (r() - 0.5) * h * 0.1, s: h * (0.35 + r() * 0.3) });
  };
  Stars.prototype.draw = function (ctx, t, u, after, dt, alpha) {
    var w = this.w, h = this.h, dens = smooth(0, 1, u), tt = this.rm ? 0 : t;
    var sky = ctx.createLinearGradient(0, 0, 0, h);
    sky.addColorStop(0, 'rgba(6,10,30,' + (0.55 * dens * alpha) + ')');
    sky.addColorStop(1, 'rgba(2,3,8,' + (0.3 * dens * alpha) + ')');
    ctx.fillStyle = sky;
    ctx.fillRect(0, 0, w, h);
    ctx.globalCompositeOperation = 'lighter';
    var glow = sprites(this.hex).glow, img = dot(this.hex), tint = mix(this.col, WHITE, 0.45);
    for (var i = 0; i < this.band.length; i++) {
      var bd = this.band[i];
      stamp(ctx, glow, bd.x, bd.y, bd.s * 1.8, bd.s, -0.5, 0.09 * dens * alpha);
    }
    for (i = 0; i < this.list.length; i++) {
      var st = this.list[i], on = clamp01((u * 1.25 - st.s) / 0.25);
      if (on <= 0) continue;
      var a = on * (0.35 + 0.65 * st.b) * (0.7 + 0.3 * Math.sin(tt * st.sp + st.ph)) * alpha;
      if (st.b > 0.93) { stamp(ctx, img, st.x, st.y, 7, 7, 0, a); continue; }
      ctx.fillStyle = css(tint, a);
      var sz = 0.7 + st.b * 1.1;
      ctx.fillRect(st.x - sz / 2, st.y - sz / 2, sz, sz);
    }
    // A falling star every few seconds once the sky is out, never when still.
    if (!this.rm && after > 1) {
      var n = Math.floor((after - 1) / 6.5), age = after - 1 - n * 6.5;
      if (age < 0.9) {
        var r = rng(this.seed * 13 + n), x0 = w * (0.2 + 0.6 * r()), y0 = h * (0.05 + 0.25 * r()), q = easeOut(age / 0.9);
        var dx = w * 0.22, dy = h * 0.12, hx = x0 + dx * q, hy = y0 + dy * q, fade = Math.sin(Math.PI * age / 0.9);
        var tail = ctx.createLinearGradient(hx, hy, hx - dx * 0.35, hy - dy * 0.35);
        tail.addColorStop(0, css(WHITE, 0.9 * fade * alpha));
        tail.addColorStop(1, css(tint, 0));
        ctx.strokeStyle = tail;
        ctx.lineWidth = 1.6;
        ctx.lineCap = 'round';
        ctx.beginPath();
        ctx.moveTo(hx, hy);
        ctx.lineTo(hx - dx * 0.35, hy - dy * 0.35);
        ctx.stroke();
      }
    }
    ctx.globalCompositeOperation = 'source-over';
  };

  // A magic circle: the outer ring draws itself, then an inner ring, a
  // seven-pointed star and a ring of runes, one after another. Built, the
  // rune ring turns slowly against the star and the glow breathes. The
  // runes are made up from strokes on a three-by-three grid, so they
  // belong to no real alphabet.
  function Sigil(ov, seed, rm) {
    this.col = rgb(ov.params.color);
    this.hot = mix(this.col, WHITE, 0.55);
    this.hex = ov.params.color;
    this.rm = rm;
    var r = rng(seed);
    this.runes = [];
    for (var i = 0; i < 18; i++) {
      var strokes = [], n = 2 + Math.floor(r() * 3);
      for (var k = 0; k < n; k++) {
        var a = Math.floor(r() * 9), b = Math.floor(r() * 9);
        if (a === b) b = (b + 4) % 9;
        strokes.push([a % 3 - 1, Math.floor(a / 3) - 1, b % 3 - 1, Math.floor(b / 3) - 1]);
      }
      this.runes.push(strokes);
    }
  }
  Sigil.prototype.layout = function (w, h) { this.w = w; this.h = h; this.cx = w / 2; this.cy = h * 0.4; this.R = Math.min(w * 0.28, h * 0.26); };
  // glowStroke strokes the current path three times, wide and faint to
  // thin and bright, so it reads as light without a costly blur.
  function glowStroke(ctx, hot, a, s) {
    var widths = [9, 3.5, 1.4], alphas = [0.09, 0.3, 0.9];
    for (var p = 0; p < 3; p++) {
      ctx.lineWidth = widths[p] * s;
      ctx.strokeStyle = css(p === 2 ? mix(hot, WHITE, 0.5) : hot, alphas[p] * a);
      ctx.stroke();
    }
  }
  Sigil.prototype.draw = function (ctx, t, u, after, dt, alpha) {
    var cx = this.cx, cy = this.cy, R = this.R, s = Math.max(0.7, R / 200);
    var built = after >= 0, tt = this.rm ? 0 : t;
    var pulse = built && !this.rm ? 0.85 + 0.15 * Math.sin(after * 1.6) : 1;
    var turn = built && !this.rm ? after * 0.06 : 0;
    var a = alpha * pulse;
    ctx.globalCompositeOperation = 'lighter';
    stamp(ctx, sprites(this.hex).glow, cx, cy, R * 3, R * 3, 0, 0.32 * smooth(0, 1, u) * a);
    ctx.lineCap = 'round';
    ctx.lineJoin = 'round';
    // Under Calm and Off every part is simply there, fading in together.
    var part = this.rm ? function () { return 1; } : function (lo, hi) { return built ? 1 : smooth(lo, hi, u); };
    var p1 = part(0, 0.42), p2 = part(0.15, 0.55), p3 = part(0.35, 0.8), p4 = part(0.55, 1);
    if (p1 > 0) {
      ctx.beginPath(); ctx.arc(cx, cy, R, -Math.PI / 2, -Math.PI / 2 + Math.PI * 2 * p1); glowStroke(ctx, this.hot, a, s);
      ctx.beginPath(); ctx.arc(cx, cy, R * 1.04, -Math.PI / 2, -Math.PI / 2 - Math.PI * 2 * p1, true); glowStroke(ctx, this.hot, a * 0.5, s * 0.6);
    }
    if (p2 > 0) { ctx.beginPath(); ctx.arc(cx, cy, R * 0.8, Math.PI / 2, Math.PI / 2 + Math.PI * 2 * p2); glowStroke(ctx, this.hot, a, s); }
    if (p3 > 0) {
      // A {7/3} star, drawn edge by edge as it builds.
      var pts = [], spin = -turn * 0.6 - Math.PI / 2;
      for (var i = 0; i <= 7; i++) { var ang = spin + (i * 3 % 7) * Math.PI * 2 / 7; pts.push([cx + Math.cos(ang) * R * 0.78, cy + Math.sin(ang) * R * 0.78]); }
      var edges = p3 * 7;
      ctx.beginPath();
      ctx.moveTo(pts[0][0], pts[0][1]);
      for (i = 1; i <= 7 && i - 1 < edges; i++) {
        var f = Math.min(1, edges - (i - 1));
        ctx.lineTo(lerp(pts[i - 1][0], pts[i][0], f), lerp(pts[i - 1][1], pts[i][1], f));
      }
      glowStroke(ctx, this.hot, a * 0.8, s * 0.8);
      ctx.beginPath(); ctx.arc(cx, cy, R * 0.3 * p3, 0, Math.PI * 2); glowStroke(ctx, this.hot, a * 0.7, s * 0.7);
    }
    if (p4 > 0) {
      var n = this.runes.length, g = R * 0.055;
      for (var k = 0; k < n; k++) {
        var on = clamp01(p4 * n - k);
        if (on <= 0) break;
        var ra = turn + k * Math.PI * 2 / n - Math.PI / 2, rx = cx + Math.cos(ra) * R * 0.9, ry = cy + Math.sin(ra) * R * 0.9;
        var flick = this.rm ? 1 : 0.8 + 0.2 * noise(tt * 3 + k * 1.7);
        ctx.save();
        ctx.translate(rx, ry);
        ctx.rotate(ra + Math.PI / 2);
        ctx.beginPath();
        var st = this.runes[k];
        for (var q = 0; q < st.length; q++) { ctx.moveTo(st[q][0] * g, st[q][1] * g); ctx.lineTo(st[q][2] * g, st[q][3] * g); }
        glowStroke(ctx, this.hot, a * on * flick, s * 0.7);
        ctx.restore();
      }
    }
    ctx.globalCompositeOperation = 'source-over';
  };

  // Firelight: the warm, restless light of a hearth or a campfire just out
  // of sight below, flickering on two rhythms and leaning as the flames do,
  // with the dark gathering above it.
  function Firelight(ov, seed, rm) { this.col = rgb(ov.params.color); this.rm = rm; this.seed = seed; }
  Firelight.prototype.layout = function (w, h) { this.w = w; this.h = h; };
  Firelight.prototype.draw = function (ctx, t, u, after, dt, alpha) {
    var w = this.w, h = this.h, dens = smooth(0, 1, u), sd = this.seed;
    var f = this.rm ? 0.9 : 0.74 + 0.26 * (0.6 * noise(t * 2.3 + sd) + 0.4 * noise(t * 7.3 + sd * 3));
    var lean = this.rm ? 0 : (noise(t * 0.6 + sd * 5) - 0.5) * w * 0.06;
    var top = ctx.createLinearGradient(0, 0, 0, h * 0.7);
    top.addColorStop(0, 'rgba(6,3,2,' + (0.55 * dens * alpha) + ')');
    top.addColorStop(1, 'rgba(6,3,2,0)');
    ctx.fillStyle = top;
    ctx.fillRect(0, 0, w, h * 0.7);
    ctx.globalCompositeOperation = 'lighter';
    var x = w / 2 + lean, R = Math.max(w, h) * 0.85;
    var g = ctx.createRadialGradient(x, h * 1.05, 0, x, h * 1.05, R * f);
    g.addColorStop(0, css(mix(this.col, WHITE, 0.35), 0.6 * dens * alpha));
    g.addColorStop(0.3, css(this.col, 0.32 * dens * alpha));
    g.addColorStop(0.65, css(this.col, 0.1 * dens * alpha));
    g.addColorStop(1, css(this.col, 0));
    ctx.fillStyle = g;
    ctx.fillRect(0, 0, w, h);
    ctx.globalCompositeOperation = 'source-over';
  };

  // The layers above, by kind.
  var ATMOSPHERE = { rain: Rain, lightning: Lightning, snow: Snow, fog: Fog, stars: Stars, sigil: Sigil, firelight: Firelight };

  // ---------- Fire ----------
  // The eye's fire is a field of turbulent noise worked out per pixel on a
  // small buffer and scaled up, so its cost follows the buffer, not the
  // screen. Noise here reads a lookup table: the field samples it tens of
  // thousands of times a frame, which sin-hash noise could not afford.

  var NT = null;
  function qn(x, y) {
    if (!NT) {
      NT = new Float32Array(65536);
      var r = rng(4231);
      for (var k = 0; k < 65536; k++) NT[k] = r();
    }
    var xi = Math.floor(x), yi = Math.floor(y), xf = x - xi, yf = y - yi;
    var X0 = xi & 255, Y0 = (yi & 255) << 8, X1 = (X0 + 1) & 255, Y1 = ((yi + 1) & 255) << 8;
    var a = NT[Y0 + X0], b = NT[Y0 + X1], c = NT[Y1 + X0], d = NT[Y1 + X1];
    var u = xf * xf * (3 - 2 * xf), v = yf * yf * (3 - 2 * yf);
    return a + (b - a) * u + (c - a) * v + (a - b - c + d) * u * v;
  }

  // Pixels are written as whole words, so the colour table is laid out for
  // the machine's byte order.
  var LITTLE = new Uint8Array(new Uint32Array([1]).buffer)[0] === 1;
  function word(r, g, b, a) {
    return LITTLE ? ((a << 24) | (b << 16) | (g << 8) | r) >>> 0 : ((r << 24) | (g << 16) | (b << 8) | a) >>> 0;
  }
  // A ramp of [heat, colour, alpha] stops turned into 256 packed pixels.
  function rampTable(stops) {
    var out = new Uint32Array(256);
    for (var i = 0; i < 256; i++) {
      var v = i / 255, k = 1;
      while (k < stops.length - 1 && v > stops[k][0]) k++;
      var a = stops[k - 1], b = stops[k], f = clamp01((v - a[0]) / (b[0] - a[0]));
      var c = mix(a[1], b[1], f);
      out[i] = word(c[0], c[1], c[2], Math.round(255 * lerp(a[2], b[2], f)));
    }
    return out;
  }

  // The eye's outline as a distance: negative inside, growing outward, in
  // units of the eye's width. a and b are its half width and half height;
  // pe 0.5 is a circle, higher is the pointed almond of a lid.
  function outline(X, Y, a, b, pe) {
    var ax = X < 0 ? -X : X, ay = Y < 0 ? -Y : Y, hb = 0, dx = 0;
    if (ax < a) { var q = 1 - (ax * ax) / (a * a); hb = b * Math.pow(q, pe) * (Y > 0 ? 0.86 : 1); } else dx = ax - a;
    var dy = ay - hb;
    if (dx > 0) return Math.sqrt(dx * dx + (dy > 0 ? dy * dy : 0));
    return dy;
  }

  // One small buffer of field values over a region round the eye, in the
  // eye's own units, cut to what is on screen.
  function Field(cols, x0, x1, y0, y1) {
    this.cols = cols;
    this.rx0 = x0; this.rx1 = x1; this.ry0 = y0; this.ry1 = y1;
    this.c = canvasOf(2, 2);
    this.g = this.c.getContext('2d');
  }
  Field.prototype.layout = function (cx, cy, W, vw, vh, q) {
    var cell = W * (this.rx1 - this.rx0) / Math.max(24, Math.round(this.cols * q));
    // Only the part of the region that is on screen is worked out.
    var L = Math.max(cx + this.rx0 * W, 0), R = Math.min(cx + this.rx1 * W, vw);
    var T = Math.max(cy + this.ry0 * W, 0), B = Math.min(cy + this.ry1 * W, vh);
    var nx = Math.max(2, Math.ceil((R - L) / cell)), ny = Math.max(2, Math.ceil((B - T) / cell));
    this.x = L; this.y = T; this.w = nx * cell; this.h = ny * cell;
    this.nx = nx; this.ny = ny;
    this.c.width = nx; this.c.height = ny;
    this.img = this.g.createImageData(nx, ny);
    this.px = new Uint32Array(this.img.data.buffer);
    this.X = new Float32Array(nx);
    this.Y = new Float32Array(ny);
    for (var i = 0; i < nx; i++) this.X[i] = (L + (i + 0.5) * cell - cx) / W;
    for (var j = 0; j < ny; j++) this.Y[j] = (T + (j + 0.5) * cell - cy) / W;
  };
  Field.prototype.put = function () { this.g.putImageData(this.img, 0, 0); };

  // Fire: flames rise off the eye's outline, tallest above it, leaning out
  // at the sides and curling as they climb. Each pixel's heat is how far up
  // its flame it sits, broken by domain-warped noise carried up through the
  // flame, so tongues lick, split and thin to smoke. A bright bed along the
  // outline never goes out.
  function Fire(hex) {
    var col = rgb(hex), deep = mix(col, BLACK, 0.7), hot = mix(col, WHITE, 0.4);
    this.lut = rampTable([
      [0, mix(col, BLACK, 0.85), 0],
      [0.06, deep, 0.07],
      [0.16, deep, 0.32],
      [0.3, mix(col, BLACK, 0.4), 0.65],
      [0.5, col, 0.92],
      [0.7, hot, 1],
      [0.86, mix(col, WHITE, 0.72), 1],
      [1, mix(col, WHITE, 0.94), 1]
    ]);
    this.smoke = rampTable([[0, deep, 0], [1, mix(col, BLACK, 0.6), 0.16]]);
    this.f = new Field(200, -1.4, 1.4, -1.3, 0.62);
    this.glow = canvasOf(2, 2);
    this.gg = this.glow.getContext('2d');
    this.q = 1;
    this.cost = 0;
    this.frames = 0;
    this.key = '';
    this.tg = null;
  }
  Fire.prototype.layout = function (cx, cy, W, vw, vh) {
    this.args = [cx, cy, W, vw, vh];
    this.f.layout(cx, cy, W, vw, vh, this.q);
    this.glow.width = Math.max(2, Math.round(this.f.nx / 4));
    this.glow.height = Math.max(2, Math.round(this.f.ny / 4));
    this.tg = new Float32Array(this.f.nx);
    this.key = '';
  };
  // render works the field out for shape s ({a, b, pe, H, heat}) at time t.
  Fire.prototype.render = function (t, s) {
    var key = t + '|' + s.a + '|' + s.b + '|' + s.H + '|' + s.heat;
    if (key === this.key) return;
    this.key = key;
    var t0 = Date.now();
    var f = this.f, X = f.X, Y = f.Y, px = f.px, lut = this.lut, smk = this.smoke, nx = f.nx, ny = f.ny;
    var a = s.a, b = s.b, pe = s.pe, H = s.H, heat = s.heat, i, j;
    var rise = t * 1.1, sway = t * 0.55;
    // Some stretches of the outline burn higher for a while.
    for (i = 0; i < nx; i++) this.tg[i] = 0.4 + 0.75 * qn(X[i] * 5 + 40.5, t * 0.45) + 0.45 * qn(X[i] * 1.7 + 12.5, t * 0.21);
    // Short flames are small ones: the noise tightens as they shrink, so a
    // low fire breaks into many small licks instead of a few stiff columns.
    var vk = 0.5 / Math.max(0.12, H), uk = Math.sqrt(vk);
    var top = H * 3.1 + b, o = 0;
    for (j = 0; j < ny; j++) {
      var y = Y[j];
      for (i = 0; i < nx; i++, o++) {
        var x = X[i];
        if (y < -top || x > a + top || x < -a - top) { px[o] = 0; continue; }
        var d = outline(x, y, a, b, pe);
        if (d < -0.07) { px[o] = 0; continue; }
        // Tall above the eye, short beneath it, where flames only peek out;
        // anywhere over the outline counts as above, so a thin seam burns
        // along its whole length.
        var ax = x < 0 ? -x : x, ex = ax > a * 0.8 ? ax - a * 0.8 : 0;
        var up = 0.5 - 0.5 * y / (Math.sqrt(ex * ex * 0.5 + y * y) + 0.0001);
        // Tallest over the middle, so the fire rises as one plume round the
        // eye rather than a wall.
        var hk = H * (0.07 + 0.93 * up * up) * this.tg[i] * (1 - 0.7 * smooth(0.12, 0.9, ax));
        if (d > hk * 1.9) { px[o] = 0; continue; }
        var h01 = d / hk;
        var dd = d > 0 ? d : 0;
        // Flow lines: up through the flame and out at the sides, swaying
        // more the higher a tongue reaches.
        var u = (x - (x < 0 ? -1 : 1) * dd * 0.18 * (1 - up)) * uk, v = (y * 0.8 - dd * 0.35) * vk;
        u += (qn(u * 2.6 + 9.1, v * 2.2 + sway) - 0.5) * 0.16 * (h01 > 0 ? h01 : 0);
        var n = qn(u * 8, v * 3.4 + rise) * 0.6 + qn(u * 16 + 5.3, v * 7 + rise * 1.9) * 0.4;
        var hh = h01 > 0 ? h01 : 0, val = (1 - hh) * 1.05 + (n - 0.5) * (1 + 2.8 * hh) - 0.08;
        if (y > 0) val -= y * 2.6;
        var bed = d / 0.016;
        val = Math.max(val, Math.exp(-bed * bed) * (0.75 + 1.2 * (n - 0.5)));
        if (d < -0.02) val *= smooth(-0.07, -0.02, d);
        val *= heat;
        if (val > 0.004) {
          var k = Math.round(val * 165);
          px[o] = lut[k > 255 ? 255 : k];
        } else if (h01 > 0.55 && heat > 0) {
          // Thin smoke off the tips, lit faintly by the fire below.
          var sm = smooth(0.55, 1, h01) * (1 - smooth(1.2, 1.9, h01)) * smooth(0.5, 0.7, n) * heat;
          px[o] = sm > 0.01 ? smk[sm >= 1 ? 255 : Math.round(sm * 255)] : 0;
        } else px[o] = 0;
      }
    }
    f.put();
    this.gg.clearRect(0, 0, this.glow.width, this.glow.height);
    this.gg.drawImage(f.c, 0, 0, this.glow.width, this.glow.height);
    // A slow device gets a coarser field rather than a dropped frame.
    var ms = Date.now() - t0;
    this.cost = this.frames ? this.cost * 0.9 + ms * 0.1 : ms;
    this.frames++;
    if (this.frames > 12 && this.cost > 7 && this.q > 0.55) {
      this.q *= 0.8;
      this.frames = 0;
      this.layout.apply(this, this.args);
    }
  };
  Fire.prototype.draw = function (ctx, alpha, glow) {
    var f = this.f;
    ctx.globalCompositeOperation = 'lighter';
    ctx.imageSmoothingEnabled = true;
    if ('imageSmoothingQuality' in ctx) ctx.imageSmoothingQuality = 'low';
    ctx.globalAlpha = alpha;
    ctx.drawImage(f.c, f.x, f.y, f.w, f.h);
    // The flames light the air round them: the field shrunk and drawn back
    // up, which blurs it for free.
    ctx.globalAlpha = alpha * glow;
    ctx.drawImage(this.glow, f.x - f.w * 0.04, f.y - f.h * 0.04, f.w * 1.08, f.h * 1.08);
    ctx.globalAlpha = 1;
    ctx.globalCompositeOperation = 'source-over';
  };

  // Haze: a luminous mist that hangs over the eye and drifts slowly upward,
  // so the eye reads as seen through rising heat.
  function Haze(hex) {
    var col = rgb(hex);
    this.lut = rampTable([[0, mix(col, BLACK, 0.3), 0], [0.4, col, 0.4], [1, mix(col, WHITE, 0.55), 0.85]]);
    this.f = new Field(64, -0.66, 0.66, -0.42, 0.38);
    this.key = '';
  }
  Haze.prototype.layout = function (cx, cy, W, vw, vh) { this.f.layout(cx, cy, W, vw, vh, 1); this.key = ''; };
  Haze.prototype.render = function (t, s) {
    // The mist moves slowly, so twenty updates a second are plenty.
    var key = Math.round(t * 20) + '|' + s.a + '|' + s.b;
    if (key === this.key) return;
    this.key = key;
    var f = this.f, X = f.X, Y = f.Y, px = f.px, lut = this.lut, o = 0;
    var dr = t * 0.07, sw = t * 0.05;
    for (var j = 0; j < f.ny; j++) {
      for (var i = 0; i < f.nx; i++, o++) {
        var x = X[i], y = Y[j];
        var d = outline(x, y, s.a, s.b, s.pe);
        var m = (1 - smooth(-0.05, 0.05 + (y < 0 ? -y * 0.35 : 0), d)) * (y < 0 ? 1 : 1 - smooth(0, 0.3, y) * 0.5);
        if (m <= 0) { px[o] = 0; continue; }
        var w = qn(x * 2.5 + sw + 5, y * 4 + dr);
        var n = qn(x * 4 + w * 1.8 - sw, y * 6.5 + dr * 2.2 + w * 1.6) * 0.6 + qn(x * 9 + w * 2.4, y * 12 + dr * 3.5) * 0.4;
        var v = (0.16 + 0.84 * smooth(0.36, 0.78, n)) * m;
        px[o] = lut[Math.round(v * 255)];
      }
    }
    f.put();
  };
  Haze.prototype.draw = function (ctx, alpha) {
    var f = this.f;
    if (alpha <= 0.003) return;
    ctx.globalCompositeOperation = 'lighter';
    ctx.imageSmoothingEnabled = true;
    ctx.globalAlpha = alpha;
    ctx.drawImage(f.c, f.x, f.y, f.w, f.h);
    ctx.globalAlpha = 1;
    ctx.globalCompositeOperation = 'source-over';
  };

  // ---------- The eye ----------

  function Eye(ov, seed, rm) {
    var r = rng(seed);
    this.lk = ov.params.look || DEFAULT_LOOK.eye;
    this.pupil = pupil(ov.params.pupil, this.lk);
    this.hex = ov.params.color;
    this.col = rgb(this.hex);
    this.hot = mix(this.col, WHITE, 0.7);
    this.deep = mix(this.col, BLACK, 0.55);
    this.dark = mix(this.col, BLACK, 0.87);
    this.sp = sprites(this.hex);
    this.rm = rm;
    this.sparks = [];
    for (var i = 0; i < 130; i++) this.sparks.push({ a: r() * 6.283, r: 0.8 + r() * 1.6, d: r(), s: 0.5 + r() * 1.1, dir: r() < 0.5 ? -1 : 1 });
    this.e = new Embers(this.hex, rm);
    this.fire = new Fire(this.hex);
    this.haze = new Haze(this.hex);
    this.box = canvasOf(2, 2);
    this.g = this.box.getContext('2d');
  }
  Eye.prototype.layout = function (cx, cy, W, dpr, vw, vh) {
    this.cx = cx; this.cy = cy; this.W = W; this.dpr = dpr;
    this.bw = W * 1.75; this.bh = W * 1.45;
    this.box.width = Math.round(this.bw * dpr);
    this.box.height = Math.round(this.bh * dpr);
    this.fire.layout(cx, cy, W, vw, vh);
    this.haze.layout(cx, cy, W, vw, vh);
  };

  // shape is the outline the fire burns round at build-up u, in the eye's
  // units, with how tall its flames stand (H) and how hot they burn. Each
  // look keeps its own slow way of forming with only a low fire; the fire
  // blooms as the eye opens, surges, then settles to a burn that breathes.
  Eye.prototype.shape = function (t, u, after) {
    var lk = this.lk, open = eyeOpen(lk, u), a, b, pe = 0.8, low, bloom;
    if (lk === 'gather') {
      var lineP = smooth(0.5, 0.8, u);
      a = lerp(0.225, 0.54, lineP); b = lerp(0.225, 0.263, lineP); pe = lerp(0.5, 0.8, lineP);
      low = 0.4 * smooth(0.3, 0.58, u); bloom = smooth(0.62, 1, u);
    } else if (lk === 'almond') {
      a = 0.5; b = Math.max(0.006, 0.235 * open);
      low = 0.25 * smooth(0.04, 0.16, u); bloom = smooth(0.42, 0.92, u);
    } else {
      a = 0.5 * easeOut(smooth(0, 0.3, u)); b = Math.max(0.008, 0.235 * open);
      low = 0.6 * smooth(0, 0.08, u); bloom = smooth(0.34, 0.85, u);
    }
    var surge = smooth(0.8, 1, u) * Math.exp(-Math.max(0, after) / 1.8), e = easeOut(bloom);
    return {
      a: a, b: b, pe: pe,
      H: (0.1 + 0.42 * e) * (1 + 0.3 * surge) * (1 + 0.05 * Math.sin(t * 0.8)),
      heat: Math.min(1.15, Math.max(low, e) * (1 + 0.15 * surge))
    };
  };

  function bez(a, b, c, d, s) {
    var m = 1 - s;
    return m * m * m * a + 3 * m * m * s * b + 3 * m * s * s * c + s * s * s * d;
  }
  // The points along one lid (dir -1 top, 1 bottom) of an eye hw wide each
  // side and h open; ragged lids wander with noise.
  function lidPoints(hw, h, dir, n, rag, t, seed) {
    var pts = [], k = dir < 0 ? 1.33 : 1.12;
    for (var j = 0; j <= n; j++) {
      var s = j / n;
      var x = bez(-hw, -hw * 0.42, hw * 0.42, hw, s);
      var y = bez(0, dir * h * k, dir * h * k, 0, s);
      if (rag) y += (noise2(j * 0.9 + seed, t * 2.2) - 0.5) * rag * Math.sin(Math.PI * s);
      pts.push({ x: x, y: y, s: s });
    }
    return pts;
  }
  function trace(g, top, bottom) {
    g.beginPath();
    g.moveTo(top[0].x, top[0].y);
    for (var i = 1; i < top.length; i++) g.lineTo(top[i].x, top[i].y);
    for (var j = bottom.length - 1; j >= 0; j--) g.lineTo(bottom[j].x, bottom[j].y);
    g.closePath();
  }

  Eye.prototype.draw = function (ctx, t, u, after, dt, alpha) {
    var W = this.W, lk = this.lk, rm = this.rm;
    if (rm) { t = 3.3; u = 1; after = 4; }
    var I = lk === 'gather' ? smooth(0.2, 0.75, u) : lk === 'rift' ? smooth(0.03, 0.4, u) : smooth(0, 0.55, u);
    var beat = Math.pow(0.5 + 0.5 * Math.sin(t * 1.7), 10);
    // Under reduced motion nothing flickers: the eye glows, still.
    var flick = rm ? 0.93 : 0.86 + 0.14 * noise(t * 6.3);
    var cx = this.cx, cy = this.cy, s = this.shape(t, u, after);
    // The light the eye and its fire throw onto the dark around them,
    // wavering with the flames.
    var lit = Math.max(I * 0.6, s.heat) * (rm ? 1 : 0.88 + 0.12 * qn(t * 3.1, 17.5));
    ctx.globalCompositeOperation = 'lighter';
    stamp(ctx, this.sp.glow, cx, cy - W * 0.25 * s.heat, W * 7.5, W * 6, 0, 0.17 * lit * alpha);
    stamp(ctx, this.sp.glow, cx, cy - W * 0.02, W * 3 * (1 + 0.1 * beat), W * 2.1 * (1 + 0.1 * beat), 0, (0.3 + 0.15 * beat) * I * flick * alpha);
    ctx.globalCompositeOperation = 'source-over';
    // The fire burns behind the eye.
    if (s.heat > 0.003) {
      // The whole fire brightens and dims a little as it burns.
      if (!rm) s.heat *= 0.92 + 0.08 * qn(t * 4.7, 3.3);
      this.fire.render(t, s);
      this.fire.draw(ctx, rm ? alpha * 0.8 : alpha, 0.4);
    }
    this.paint(t, u, after, I, beat, flick);
    var box = this.box, dpr = this.dpr, X = (cx - this.bw / 2) * dpr, Y = (cy - this.bh * 0.6) * dpr;
    ctx.save();
    ctx.setTransform(1, 0, 0, 1, 0, 0);
    ctx.globalAlpha = alpha;
    if (rm) {
      ctx.drawImage(box, X, Y);
    } else {
      // Heat shimmer: the eye is laid down in thin strips, each nudged
      // sideways, more strongly above it where the heat rises.
      var strip = Math.max(2, Math.round(3 * dpr)), amp = 1.6 * dpr * I, bwp = box.width, bhp = box.height;
      for (var y = 0; y < bhp; y += strip) {
        var yc = y / dpr, wgt = 0.3 + 0.7 * (1 - y / bhp);
        var dx = (Math.sin(yc * 0.09 - t * 7) + 0.5 * Math.sin(yc * 0.031 + t * 3.3)) * amp * wgt;
        var sh = Math.min(strip, bhp - y);
        ctx.drawImage(box, 0, y, bwp, sh, X + dx, Y + y, bwp, sh);
      }
    }
    ctx.restore();
    // A haze of heat veils the eye once it is open.
    var hz = lk === 'gather' ? smooth(0.75, 1, u) : smooth(0.3, 1, eyeOpen(lk, u));
    if (hz > 0) {
      this.haze.render(t, s);
      this.haze.draw(ctx, alpha * 0.3 * hz);
    }
    // Embers rise off the flames, drift on the hot air and fade.
    var k = Math.max(0.5, W / 420);
    var rate = lk === 'rift' && u < 0.36 ? 26 * smooth(0.05, 0.2, u) : 30 * s.heat;
    this.e.step(dt, rate * k, function () {
      if (lk === 'rift' && u < 0.36) {
        var end = (Math.random() < 0.5 ? -1 : 1) * W * 0.5 * easeOut(smooth(0, 0.3, u));
        return ember(cx + end, cy, (Math.random() - 0.5) * 140, -(40 + Math.random() * 90), 0.8 + Math.random() * 1.4, 0.8 + Math.random() * 1.4, 30);
      }
      var x = (Math.random() * 2 - 1) * s.a * 1.05, prof = Math.max(0, 1 - x * x / (s.a * s.a));
      var y = -s.b * Math.pow(prof, s.pe) - Math.random() * s.H * (0.3 + 0.7 * prof);
      return ember(cx + x * W, cy + y * W, x * 50 * k + (Math.random() - 0.5) * 30, -(30 + Math.random() * 60) * k, 1.4 + Math.random() * 2.6, 0.7 + Math.random() * 1.8, (6 + Math.random() * 10) * k);
    });
    this.e.draw(ctx, alpha);
  };

  // paint draws the eye itself into its own box, centred at (bw/2, 0.6 bh).
  Eye.prototype.paint = function (t, u, after, I, beat, flick) {
    var g = this.g, dpr = this.dpr, W = this.W, hw = W / 2, hO = W * 0.235;
    var R = W * (this.lk === 'gather' ? 0.225 : 0.2);
    var lk = this.lk, sp = this.sp, col = this.col, hot = this.hot, open = eyeOpen(lk, u);
    g.setTransform(1, 0, 0, 1, 0, 0);
    g.globalCompositeOperation = 'source-over';
    g.globalAlpha = 1;
    g.clearRect(0, 0, this.box.width, this.box.height);
    g.setTransform(dpr, 0, 0, dpr, this.bw * dpr / 2, this.bh * dpr * 0.6);
    var h = hO * open, i, top = null, bottom = null;
    if (lk !== 'gather' && open > 0.002) {
      var rag = lk === 'rift' ? W * 0.04 * Math.min(1, open * 2.5) : 0;
      top = lidPoints(hw, h, -1, 28, rag, t, 3);
      bottom = lidPoints(hw, h, 1, 28, rag, t, 41);
    }

    var ignite = smooth(0.3, 0.58, u), lineP = smooth(0.5, 0.8, u);
    var lh = hO * 1.12, lw = hw * 1.08;
    if (lk === 'gather' && lineP > 0) {
      // The eye's white is dark smoke inside the lines of light.
      var smoke = g.createRadialGradient(0, 0, R * 0.8, 0, 0, lw);
      smoke.addColorStop(0, css(this.dark, 0.95 * lineP));
      smoke.addColorStop(1, css(BLACK, 0.85 * lineP));
      g.fillStyle = smoke;
      trace(g, lidPoints(lw, lh, -1, 24, 0, t, 0), lidPoints(lw, lh, 1, 24, 0, t, 0));
      g.fill();
    }

    g.globalCompositeOperation = 'lighter';
    if (lk === 'gather') {
      // Sparks spiral in out of the dark and become the ring.
      for (i = 0; i < this.sparks.length; i++) {
        var s = this.sparks[i], v = clamp01((u - s.d * 0.32) / 0.4);
        if (v <= 0 || v >= 1) continue;
        var e = easeInOut(v), rr = lerp(W * s.r, R, e), a = s.a + (1 - e) * 2.4 * s.dir;
        var size = W * 0.03 * s.s * (0.5 + v), fa = smooth(0, 0.15, v) * (1 - smooth(0.85, 1, v));
        stamp(g, sp.ember, Math.cos(a) * rr, Math.sin(a) * rr, size, size, 0, fa);
        // A short tail behind each spark shows which way it is turning.
        for (var tl2 = 1; tl2 <= 3; tl2++) {
          var e2 = easeInOut(Math.max(0, v - tl2 * 0.025)), r2 = lerp(W * s.r, R, e2), a2 = s.a + (1 - e2) * 2.4 * s.dir;
          stamp(g, sp.ember, Math.cos(a2) * r2, Math.sin(a2) * r2, size * (1 - tl2 * 0.2), size * (1 - tl2 * 0.2), 0, fa * (0.5 - tl2 * 0.12));
        }
      }
    }
    // The seam of light before the lids part.
    if (lk === 'almond') {
      var seam = smooth(0, 0.12, u) * (1 - 0.7 * smooth(0.3, 0.55, u));
      var reach = smooth(0, 0.16, u);
      stamp(g, sp.glow, 0, 0, W * 1.2 * reach, W * 0.1, 0, seam);
      g.fillStyle = css(hot, seam);
      g.beginPath();
      g.ellipse(0, 0, Math.max(0.1, hw * reach), W * 0.0035 + h * 0.2, 0, 0, 6.283);
      g.fill();
    } else if (lk === 'rift' && u < 0.6) {
      var sl = W * easeOut(smooth(0, 0.3, u)), fade = 1 - smooth(0.4, 0.6, u);
      if (sl > 1) {
        var pts = [];
        for (i = 0; i <= 24; i++) {
          var x = -sl / 2 + sl * i / 24;
          pts.push([x, (noise2(x * 0.05, t * 3) - 0.5) * W * 0.03]);
        }
        stamp(g, sp.glow, 0, 0, sl * 1.2, W * 0.14, 0, 0.9 * fade);
        g.lineJoin = 'round';
        [[W * 0.035, css(col, 0.35 * fade)], [W * 0.009, css(hot, 0.95 * fade)]].forEach(function (st) {
          g.lineWidth = st[0];
          g.strokeStyle = st[1];
          g.beginPath();
          g.moveTo(pts[0][0], pts[0][1]);
          for (var k = 1; k < pts.length; k++) g.lineTo(pts[k][0], pts[k][1]);
          g.stroke();
        });
      }
    }

    // The eye's body.
    g.globalCompositeOperation = 'source-over';
    if (lk === 'gather') {
      if (ignite > 0) {
        g.save();
        g.globalAlpha = ignite;
        var sc = lerp(1.14, 1, easeOut(ignite));
        g.scale(sc, sc);
        g.beginPath();
        g.arc(0, 0, R, 0, 6.283);
        g.clip();
        this.iris(g, R, t, u, after, flick, beat, this.pupil, false);
        g.restore();
      }
      // The ring forming as the sparks arrive.
      g.globalCompositeOperation = 'lighter';
      g.strokeStyle = css(hot, smooth(0.25, 0.5, u) * (1 - 0.5 * ignite) * flick);
      g.lineWidth = W * 0.012;
      g.beginPath();
      g.arc(0, 0, R, 0, 6.283);
      g.stroke();
      // Lines of light draw the lids outward from the middle.
      if (lineP > 0) {
        var lt = lidPoints(lw, lh, -1, 32, 0, t, 0), lb = lidPoints(lw, lh, 1, 32, 0, t, 0);
        var from = Math.round(16 - 16 * lineP), to = Math.round(16 + 16 * lineP);
        [[W * 0.07, css(col, 0.12 * lineP)], [W * 0.026, css(col, 0.35 * lineP)], [W * 0.008, css(hot, 0.95 * lineP * flick)]].forEach(function (st) {
          g.lineWidth = st[0];
          g.strokeStyle = st[1];
          g.lineCap = 'round';
          [lt, lb].forEach(function (pts) {
            g.beginPath();
            g.moveTo(pts[from].x, pts[from].y);
            for (var k = from + 1; k <= to; k++) g.lineTo(pts[k].x, pts[k].y);
            g.stroke();
          });
        });
      }
      g.globalCompositeOperation = 'source-over';
      return;
    }
    if (!top) return;
    g.save();
    trace(g, top, bottom);
    g.clip();
    this.iris(g, R, t, u, after, flick, beat, this.pupil, true);
    // The lids shade the eye they cover.
    var sh = g.createLinearGradient(0, -h * 1.1, 0, h * 1.1);
    sh.addColorStop(0, 'rgba(0,0,0,0.8)');
    sh.addColorStop(0.32, 'rgba(0,0,0,0)');
    sh.addColorStop(0.78, 'rgba(0,0,0,0)');
    sh.addColorStop(1, 'rgba(0,0,0,0.55)');
    g.fillStyle = sh;
    g.fillRect(-hw, -h * 1.4, W, h * 2.8);
    g.restore();
    // The lid edges burn.
    g.globalCompositeOperation = 'lighter';
    g.lineJoin = 'round';
    trace(g, top, bottom);
    g.lineWidth = W * 0.032;
    g.strokeStyle = css(col, 0.32 * flick);
    g.stroke();
    g.lineWidth = W * 0.0075;
    g.strokeStyle = css(hot, 0.9 * flick);
    g.stroke();
    g.globalCompositeOperation = 'source-over';
  };

  // iris paints the burning iris and its pupil at the origin, radius R.
  Eye.prototype.iris = function (g, R, t, u, after, flick, beat, pupil, lidded) {
    var col = this.col, hot = this.hot, deep = this.deep, dark = this.dark, W = this.W, i;
    if (lidded) {
      var body = g.createRadialGradient(0, 0, R * 0.7, 0, 0, W * 0.55);
      body.addColorStop(0, css(dark, 1));
      body.addColorStop(1, 'rgba(0,0,0,1)');
      g.fillStyle = body;
      g.fillRect(-W * 0.6, -W * 0.5, W * 1.2, W);
    }
    var base = g.createRadialGradient(0, 0, 0, 0, 0, R);
    base.addColorStop(0, css(hot, 1));
    base.addColorStop(0.3, css(col, 1));
    base.addColorStop(0.68, css(deep, 1));
    base.addColorStop(0.9, css(dark, 1));
    base.addColorStop(1, 'rgba(0,0,0,1)');
    g.fillStyle = base;
    g.beginPath();
    g.arc(0, 0, R, 0, 6.283);
    g.fill();
    // Plasma: fibres that flare and fade, and currents circling the pupil.
    g.globalCompositeOperation = 'lighter';
    g.lineCap = 'round';
    // Bright knots of plasma drift round inside the iris.
    for (i = 0; i < 9; i++) {
      var oa = i * 0.7 + t * (0.25 + 0.08 * i) * (i % 2 ? 1 : -1), orr = R * (0.32 + 0.42 * noise(i * 4 + t * 0.5));
      stamp(g, this.sp.glow, Math.cos(oa) * orr, Math.sin(oa) * orr, R * 0.9, R * 0.9, 0, 0.22 * noise(i * 7 + t * 1.4) * flick);
    }
    for (i = 0; i < 90; i++) {
      var a = i / 90 * 6.283 + t * 0.04 + (hash(i) - 0.5) * 0.12;
      var n = noise2(i * 0.53, t * 1.2), r0 = R * (0.17 + 0.1 * hash(i + 3)), r1 = R * (0.4 + 0.55 * n);
      var bend = Math.sin(t * 0.8 + i * 0.7) * 0.18, mid = (r0 + r1) * 0.53;
      g.strokeStyle = css(i % 4 === 0 ? hot : col, (0.12 + 0.42 * n) * flick);
      g.lineWidth = R * (0.012 + 0.026 * hash(i + 9));
      g.beginPath();
      g.moveTo(Math.cos(a) * r0, Math.sin(a) * r0);
      g.quadraticCurveTo(Math.cos(a + bend) * mid, Math.sin(a + bend) * mid, Math.cos(a + bend * 1.6) * r1, Math.sin(a + bend * 1.6) * r1);
      g.stroke();
    }
    g.lineWidth = R * 0.035;
    for (i = 0; i < 8; i++) {
      var st = t * (0.6 + 0.25 * i) * (i % 2 ? 1 : -1) + i * 1.3;
      g.strokeStyle = css(hot, (0.12 + 0.18 * noise(i * 5 + t)) * flick);
      g.beginPath();
      g.arc(0, 0, R * (0.3 + 0.075 * i), st, st + 0.5 + noise(i * 3 + t * 0.7) * 1.4);
      g.stroke();
    }
    g.strokeStyle = css(col, 0.45 * flick);
    g.lineWidth = R * 0.06;
    g.beginPath();
    g.arc(0, 0, R * 0.96, 0, 6.283);
    g.stroke();
    g.globalCompositeOperation = 'source-over';
    if (pupil === 'slit') this.scales(g, R, t, flick);
    // The pupil, which widens as it notices you and breathes after.
    var idle = smooth(0, 2, after);
    var dil, split = 1;
    if (this.lk === 'almond') dil = keyed([[0, 0.15], [0.86, 0.15], [0.94, 1], [1, 0.85]], u) - 0.3 * smooth(0, 4, after);
    else if (this.lk === 'rift') dil = keyed([[0, 1], [0.78, 1], [1, 0.2]], u);
    else { dil = keyed([[0, 0.9], [0.82, 0.9], [1, 0.35]], u); split = smooth(0.58, 0.84, u); }
    dil += (0.1 * Math.sin(after * 0.9) + 0.08 * beat) * idle;
    // White-hot round the pupil, where the power comes from.
    g.globalCompositeOperation = 'lighter';
    stamp(g, this.sp.glow, 0, 0, R * 1.5, R * 1.5, 0, (0.45 + 0.25 * beat) * flick);
    g.globalCompositeOperation = 'source-over';
    var halo = g.createRadialGradient(0, 0, 0, 0, 0, R * 0.62);
    halo.addColorStop(0, 'rgba(0,0,0,0.6)');
    halo.addColorStop(1, 'rgba(0,0,0,0)');
    g.fillStyle = halo;
    g.fillRect(-R, -R, R * 2, R * 2);
    g.beginPath();
    if (pupil === 'round') {
      g.arc(0, 0, R * (0.13 + 0.36 * clamp01(dil)), 0, 6.283);
    } else {
      // A dragon's slit: tall, sharp at both ends, and breathing with the
      // fire, narrowing as it flares and opening as it settles.
      var pw = R * (0.035 + 0.15 * clamp01(dil)) * (0.78 + 0.44 * qn(t * 1.6, 41.3)), ph = R * 0.97 * split;
      if (ph < 0.3) return;
      g.moveTo(0, -ph);
      g.bezierCurveTo(pw * 1.55, -ph * 0.5, pw * 1.55, ph * 0.5, 0, ph);
      g.bezierCurveTo(-pw * 1.55, ph * 0.5, -pw * 1.55, -ph * 0.5, 0, -ph);
    }
    g.fillStyle = '#000';
    g.fill();
    g.globalCompositeOperation = 'lighter';
    g.strokeStyle = css(hot, 0.5 * flick);
    g.lineWidth = R * 0.025;
    g.stroke();
    stamp(g, this.sp.ember, -R * 0.34, -R * 0.38, R * 0.32, R * 0.26, 0, 0.5);
    g.globalCompositeOperation = 'source-over';
  };

  // scales lays a reptile's iris over the plasma: a hot seam of light down
  // the middle where the slit opens, dark veins that branch out across it,
  // a crazing of scale-like cells round the rim, and flecks that glint.
  // Fixed per eye, so it reads as anatomy rather than flicker.
  Eye.prototype.scales = function (g, R, t, flick) {
    var col = this.col, hot = this.hot, dark = this.dark, i, k;
    g.globalCompositeOperation = 'lighter';
    stamp(g, this.sp.glow, 0, 0, R * 0.8, R * 2.1, 0, 0.32 * flick);
    g.globalCompositeOperation = 'source-over';
    g.lineCap = 'round';
    g.lineJoin = 'round';
    g.strokeStyle = css(dark, 0.5);
    for (i = 0; i < 26; i++) {
      var a = i / 26 * 6.283 + (hash(i + 70) - 0.5) * 0.2, r = R * (0.3 + 0.08 * hash(i + 71));
      var x = Math.cos(a) * r, y = Math.sin(a) * r;
      g.lineWidth = R * (0.009 + 0.011 * hash(i + 72));
      g.beginPath();
      g.moveTo(x, y);
      for (k = 1; k <= 5; k++) {
        a += (hash(i * 7 + k) - 0.5) * 0.5;
        r += R * 0.12;
        x = Math.cos(a) * r; y = Math.sin(a) * r;
        g.lineTo(x, y);
        // Every other vein forks once on its way out.
        if (k === 3 && i % 2) {
          var fa = a + (hash(i + k) < 0.5 ? -0.35 : 0.35);
          g.moveTo(x, y);
          g.lineTo(Math.cos(fa) * (r + R * 0.16), Math.sin(fa) * (r + R * 0.16));
          g.moveTo(x, y);
        }
      }
      g.stroke();
    }
    // Scale-like cells: short arcs in two staggered rings near the rim.
    g.lineWidth = R * 0.016;
    g.strokeStyle = css(dark, 0.5);
    for (k = 0; k < 2; k++) {
      var n = 22 + k * 6, rr = R * (0.74 + 0.12 * k);
      for (i = 0; i < n; i++) {
        var s0 = (i + k * 0.5) / n * 6.283;
        g.beginPath();
        g.arc(Math.cos(s0) * rr * 0.12, Math.sin(s0) * rr * 0.12, rr * 0.9, s0 - 0.11, s0 + 0.11);
        g.stroke();
      }
    }
    g.globalCompositeOperation = 'lighter';
    for (i = 0; i < 14; i++) {
      var fa2 = hash(i + 90) * 6.283, fr = R * (0.38 + 0.5 * hash(i + 91)), tw = 0.5 + 0.5 * Math.sin(t * (1.1 + hash(i + 92)) + i);
      stamp(g, this.sp.ember, Math.cos(fa2) * fr, Math.sin(fa2) * fr, R * 0.09, R * 0.09, 0, 0.35 * tw * flick);
    }
    g.strokeStyle = css(mix(col, hot, 0.5), 0.35 * flick);
    g.lineWidth = R * 0.02;
    g.beginPath();
    g.arc(0, 0, R * 0.99, 0, 6.283);
    g.stroke();
    g.globalCompositeOperation = 'source-over';
  };

  // ---------- Words ----------

  // Lines are plain text nodes: a scene's words are never read as markup.
  // boxes holds one container per layout; a line goes to its layout's box,
  // in scene order among the lines already there.
  function Words(boxes, scene, still) {
    this.boxes = boxes;
    this.still = !!still;
    this.lines = scene.text.map(function (t) { return { spec: t, box: boxes[t.layout || 'middle'] || boxes.middle, node: null, gone: false }; });
  }
  // Where each shown line sits, by layout: its box's place on screen plus
  // its offset in the box, so the line's own arrival transform is left out.
  Words.prototype.places = function () {
    var at = [], tops = [];
    for (var i = 0; i < this.lines.length; i++) {
      var l = this.lines[i];
      if (!l.node) continue;
      var k = tops.indexOf(l.box);
      if (k < 0) { tops.push(l.box, l.box.getBoundingClientRect().top); k = tops.length - 2; }
      at[i] = tops[k + 1] + l.node.offsetTop;
    }
    return at;
  };
  // A box centres its lines as a group, so a line joining or leaving moves
  // the others. They glide to their new place rather than jump, on top of
  // their own arrival; under reduced motion they are simply there.
  Words.prototype.glide = function (before) {
    if (this.still || !before) return;
    var after = this.places();
    for (var i = 0; i < this.lines.length; i++) {
      var l = this.lines[i], dy = before[i] - after[i];
      if (!l.node || before[i] == null || Math.abs(dy) < 1 || !l.node.animate) continue;
      try {
        l.node.animate([{ transform: 'translateY(' + dy + 'px)' }, { transform: 'translateY(0)' }],
          { duration: tokenMs(l.node, '--dur-large', 280), easing: 'cubic-bezier(.2,.7,.2,1)', composite: 'add' });
      } catch (e) { /* no Web Animations: the line keeps its old jump */ }
    }
  };
  Words.prototype.update = function (act) {
    var on = {}, i, before = null;
    for (i = 0; i < act.length; i++) if (act[i].type === 'text') on[act[i].index] = act[i];
    for (i = 0; i < this.lines.length; i++) {
      var c = this.lines[i];
      if ((on[i] && !c.node && !c.gone) || (!on[i] && c.node && c.gone)) { before = this.places(); break; }
    }
    for (i = 0; i < this.lines.length; i++) {
      var l = this.lines[i], a = on[i];
      if (a && !l.node && !l.gone) {
        l.node = this.make(l.spec);
        var next = null;
        for (var j = i + 1; j < this.lines.length; j++) if (this.lines[j].node && this.lines[j].box === l.box) { next = this.lines[j].node; break; }
        l.box.insertBefore(l.node, next);
      }
      if (a && l.node && a.leaving > 0 && !l.gone) {
        l.gone = true;
        l.node.className += ' cs-cut-gone' + (l.spec.out ? ' cs-cut-out-' + l.spec.out : '');
      }
      if (!a && l.node && l.gone) {
        l.box.removeChild(l.node);
        l.node = null;
      }
    }
    this.glide(before);
  };
  Words.prototype.make = function (spec) {
    var p = document.createElement('p');
    p.className = 'cs-cut-line cs-cut-' + spec.style + (spec['in'] ? ' cs-cut-in-' + spec['in'] : '');
    if (spec.style === 'whisper' && !spec['in']) {
      // A whisper's own arrival is a word at a time.
      spec.say.split(' ').forEach(function (w, k) {
        if (k) p.appendChild(document.createTextNode(' '));
        var s = document.createElement('span');
        s.className = 'cs-cut-w';
        s.style.animationDelay = (k * 0.12) + 's';
        s.textContent = w;
        p.appendChild(s);
      });
    } else {
      p.textContent = spec.say;
    }
    return p;
  };

  // ---------- Playing ----------

  var CLOSE_SVG = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18"/></svg>';

  // Off is the end state with nothing moving at all: the motion setting says
  // so, or the device asks for reduced motion. Calm still fades.
  function motionOff(opts) {
    if (opts.motion) return opts.motion === 'off';
    try {
      if (document.documentElement.getAttribute('data-motion') === 'off') return true;
      return !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
    } catch (e) { return false; }
  }

  function backdropOK() {
    try {
      return !!(window.CSS && CSS.supports && (CSS.supports('backdrop-filter', 'blur(1px)') || CSS.supports('-webkit-backdrop-filter', 'blur(1px)')));
    } catch (e) { return false; }
  }

  function play(host, raw, opts) {
    var doc = document;
    host = host || doc.body;
    injectStyle(doc);
    var tl = timeline(normalise(raw)), scene = tl.scene;
    var rm = opts.reducedMotion != null ? !!opts.reducedMotion : prefersReduced();
    var still = motionOff(opts);
    var words$ = opts.words || {};
    var say = function (k, def) { return typeof words$[k] === 'string' && words$[k] ? words$[k] : def; };
    var onMoment = typeof opts.onMoment === 'function' ? opts.onMoment : function () {};
    var onAnswer = typeof opts.onAnswer === 'function' ? opts.onAnswer : null;
    var boxed = !!opts.contained;
    var seed = seedOf(scene.id + '|' + scene.name);
    var onClose = typeof opts.onClose === 'function' ? opts.onClose : function () {};

    var el = doc.createElement('div');
    el.className = 'cs-cut' + (boxed ? ' cs-cut-boxed' : '') + (rm ? ' cs-cut-calm' : '') + (still ? ' cs-cut-still' : '');
    el.setAttribute('role', 'dialog');
    if (!boxed) el.setAttribute('aria-modal', 'true');
    el.setAttribute('aria-label', opts.label || scene.name || 'Cut scene');
    el.tabIndex = -1;
    var tint = null;
    scene.overlays.forEach(function (o) { if (!tint && o.kind === 'eye') tint = rgb(o.params.color); });
    if (tint) {
      el.style.setProperty('--cs-cut-ink', css(mix(tint, WHITE, 0.8)));
      el.style.setProperty('--cs-cut-haze', css(tint, 0.4));
    }
    var veil = null;
    if (scene.background.kind === 'fall-asleep' && scene.background.params.look === 'drift' && !rm && backdropOK()) {
      veil = doc.createElement('div');
      veil.className = 'cs-cut-veil';
      el.appendChild(veil);
    }
    var canvas = doc.createElement('canvas');
    canvas.className = 'cs-cut-canvas';
    canvas.setAttribute('aria-hidden', 'true');
    el.appendChild(canvas);
    var grainEl = null;
    if (!rm && grain()) {
      grainEl = doc.createElement('div');
      grainEl.className = 'cs-cut-grain';
      grainEl.setAttribute('aria-hidden', 'true');
      grainEl.style.backgroundImage = 'url(' + grain() + ')';
      el.appendChild(grainEl);
    }
    var wordsEl = doc.createElement('div');
    wordsEl.className = 'cs-cut-words';
    wordsEl.setAttribute('aria-live', 'polite');
    el.appendChild(wordsEl);
    var cornerEl = doc.createElement('div');
    cornerEl.className = 'cs-cut-words cs-cut-corner';
    cornerEl.setAttribute('aria-live', 'polite');
    el.appendChild(cornerEl);
    var scrim = null;
    if (scene.moments) {
      scrim = doc.createElement('div');
      scrim.className = 'cs-cut-scrim';
      scrim.setAttribute('aria-hidden', 'true');
      el.appendChild(scrim);
    }
    var xBtn = doc.createElement('button');
    xBtn.type = 'button';
    xBtn.className = 'cs-cut-x';
    xBtn.setAttribute('aria-label', 'Close');
    xBtn.innerHTML = CLOSE_SVG;
    el.appendChild(xBtn);
    var endBtn = doc.createElement('button');
    endBtn.type = 'button';
    endBtn.className = 'cs-cut-end';
    endBtn.textContent = 'Close';
    el.appendChild(endBtn);
    host.appendChild(el);

    var ctx = canvas.getContext('2d');
    var bg = new Background(scene.background, seed, rm, veil);
    var layers = scene.overlays.map(function (o, i) {
      if (o.kind === 'eye') return new Eye(o, seed + i + 1, rm);
      if (o.kind === 'letterbox') return new Letterbox(rm);
      if (ATMOSPHERE[o.kind]) return new ATMOSPHERE[o.kind](o, seed + i + 1, rm);
      return new EmberLayer(o, rm);
    });
    // The effects engine draws what it can of the scene over this canvas;
    // null where it cannot run, or under Calm and Off, and then every layer
    // is drawn here as before.
    var gpu = root.ChronicleCutsceneFX ? root.ChronicleCutsceneFX.attach(el, canvas, { reduced: rm || still, style: opts.fxStyle }) : null;
    var words = new Words({ middle: wordsEl, corner: cornerEl }, scene, rm);
    var hasEye = scene.overlays.some(function (o) { return o.kind === 'eye'; });
    var sigil = null;
    layers.forEach(function (l) { if (!sigil && l instanceof Sigil) sigil = l; });
    var w = 0, h = 0, dpr = 1;

    function layout() {
      w = el.clientWidth || window.innerWidth;
      h = el.clientHeight || window.innerHeight;
      dpr = Math.min(2, window.devicePixelRatio || 1);
      canvas.width = Math.max(1, Math.round(w * dpr));
      canvas.height = Math.max(1, Math.round(h * dpr));
      bg.resize(w, h);
      var W = Math.min(w * 0.72, h * 0.5, 560);
      // The eye makes room only for words in the middle; a corner card sits clear of it.
      var cy = hasEye && scene.text.some(function (x) { return !x.layout; }) ? h * 0.4 : h * 0.47;
      layers.forEach(function (l) { if (l instanceof Eye) l.layout(w / 2, cy, W, dpr, w, h); else l.layout(w, h); });
      if (hasEye) {
        wordsEl.classList.remove('cs-cut-mid');
        wordsEl.style.top = Math.round(cy + W * 0.235 * 1.3 + Math.max(26, h * 0.05)) + 'px';
      } else if (sigil) {
        // Words in the middle sit under a magic circle, never across it.
        wordsEl.classList.remove('cs-cut-mid');
        wordsEl.style.top = Math.round(sigil.cy + sigil.R * 1.08 + Math.max(18, h * 0.035)) + 'px';
      } else {
        wordsEl.classList.add('cs-cut-mid');
        wordsEl.style.top = '';
      }
    }

    // t is the wall clock, which drives what only flickers and drifts; tc is
    // the scene's clock, which stops while a moment holds. Without a moment
    // the two are the same.
    var t = 0, tc = 0, prev = null, raf = 0, done = false, resting = false, grainOn = false;
    var moments = scene.moments || [], held = -1, released = moments.map(function () { return false; });
    (Array.isArray(opts.released) ? opts.released : []).forEach(function (i) { if (i >= 0 && i < moments.length) released[i] = true; });
    // What this screen already sent at each moment, the quiet line under
    // each question, and whether its ways are shut.
    var sent = moments.map(function () { return null; });
    var statusOf = moments.map(function () { return ''; }), shut = moments.map(function () { return false; });
    var askEl = null, goBtn = null, bodyEl = null, statusEl = null, turnEl = null, leaveTimer = 0, builtLag = [];
    var xOn = false, endOn = false, sized = false;
    var prevFocus = boxed ? null : doc.activeElement;

    // Where the middle words stand, from 0 to 1 with y upwards, for an
    // effect that keeps clear of them; null while none are showing.
    function wordsBox() {
      if (!wordsEl.firstChild) return null;
      var r = wordsEl.getBoundingClientRect(), o = el.getBoundingClientRect();
      if (!r.width || !o.width) return null;
      var x0 = 1, x1 = 0;
      Array.prototype.forEach.call(wordsEl.children, function (c) {
        var b = c.getBoundingClientRect();
        x0 = Math.min(x0, (b.left - o.left) / o.width); x1 = Math.max(x1, (b.right - o.left) / o.width);
      });
      return [x0, 1 - (r.bottom - o.top) / o.height, x1, 1 - (r.top - o.top) / o.height];
    }

    function draw(dt) {
      if (!sized) { layout(); sized = true; }
      var act = activeAt(tl, tc);
      ctx.setTransform(1, 0, 0, 1, 0, 0);
      ctx.globalCompositeOperation = 'source-over';
      ctx.globalAlpha = 1;
      ctx.clearRect(0, 0, canvas.width, canvas.height);
      var bgp = 0, fx = gpu && !gpu.dead ? gpu : null;
      if (fx) fx.begin();
      for (var i = 0; i < act.length; i++) {
        var a = act[i];
        if (a.type !== 'background') continue;
        bgp = a.progress;
        if (fx && fx.claimsBackground(scene.background)) fx.background(scene.background.params.look, a.progress);
        else bg.draw(ctx, t, a.progress);
      }
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      for (i = 0; i < act.length; i++) {
        if (act[i].type !== 'overlay') continue;
        var ov = scene.overlays[act[i].index], since = tc - ov.at - ov.seconds;
        // A layer already built goes on living through a hold.
        if (since >= 0 && builtLag[act[i].index] == null) builtLag[act[i].index] = t - tc;
        if (builtLag[act[i].index] != null) since += t - tc - builtLag[act[i].index];
        // Under reduced motion a layer simply fades in over its build-up.
        if (fx && fx.claims(ov.kind)) { fx.layer(ov.kind, act[i].progress, 1, ov.params.color); continue; }
        if (fx && ov.kind === 'letterbox') fx.letterbox(BAR * easeOut(act[i].progress));
        layers[act[i].index].draw(ctx, t, act[i].progress, since, dt, rm ? smooth(0, 1, act[i].progress) : 1);
      }
      if (fx) {
        if (fx.style === 'air') fx.words(wordsBox());
        fx.render(t);
      }
      words.update(act);
      if (grainEl && !grainOn && (bgp > 0.3 || scene.background.kind === 'black')) { grainOn = true; grainEl.style.opacity = '0.07'; }
      var en = ending(tl, tc);
      if (t >= ESCAPE_AFTER && !xOn) { xOn = true; xBtn.classList.add('cs-cut-on'); }
      if (en.showClose && held < 0 && !endOn) {
        endOn = true;
        endBtn.classList.add('cs-cut-on');
        el.classList.add('cs-cut-tapclose');
        if (!boxed && doc.activeElement === el) endBtn.focus({ preventScroll: true });
      }
      if (en.autoClose && held < 0) { close('auto'); return; }
      // Long after everything has arrived the last frame holds still, so an
      // unattended screen stops drawing.
      if (held < 0 && tc > tl.last + 60) resting = true;
    }

    // due is the first moment not yet let go that the scene clock has
    // reached by `to`, or -1.
    function due(to) {
      var at = -1;
      for (var i = 0; i < moments.length; i++) {
        if (!released[i] && moments[i].at <= to && (at < 0 || moments[i].at < moments[at].at)) at = i;
      }
      return at;
    }

    var WAY_WORDS = {
      write: function () { return [say('write', 'Write it'), say('writeHint', 'in your words')]; },
      director: function () { return [say('director', 'Leave it to your Director'), say('directorHint', 'they decide')]; }
    };

    function btn(cls, text) {
      var b = doc.createElement('button');
      b.type = 'button';
      b.className = cls;
      b.textContent = text;
      return b;
    }
    function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
    function focusFirst() {
      var f = askEl && askEl.querySelector('textarea, button:not([disabled])');
      if (f) f.focus({ preventScroll: true }); else el.focus({ preventScroll: true });
    }
    function failure(e) {
      return e && e.plain && e.message ? e.message : say('failed', "That didn't send. Check the connection and try again.");
    }

    // showWays draws the ways to answer moment i: answerable buttons when
    // there is somewhere to send the answer, otherwise only their names.
    function showWays(i) {
      clear(bodyEl);
      var list = doc.createElement('ul');
      list.className = 'cs-cut-ways';
      moments[i].ways.forEach(function (w) {
        var li = doc.createElement('li');
        var label = (WAY_WORDS[w.kind] || WAY_WORDS.write)();
        var item = li;
        if (onAnswer) {
          li.style.display = 'contents';
          item = btn('cs-cut-way', label[0]);
          item.disabled = shut[i];
          item.addEventListener('click', function () {
            if (w.kind === 'write') showWrite(i); else send(i, { way: w.kind, text: '' }, item);
          });
          li.appendChild(item);
        } else {
          li.className = 'cs-cut-way';
          li.setAttribute('aria-disabled', 'true');
          li.appendChild(doc.createTextNode(label[0]));
        }
        var sub = doc.createElement('span');
        sub.textContent = label[1];
        item.appendChild(sub);
        list.appendChild(li);
      });
      bodyEl.appendChild(list);
    }

    // showWrite opens the box for a written answer, with what was sent
    // before when the answer is being changed.
    function showWrite(i) {
      clear(bodyEl);
      var box = doc.createElement('div');
      box.className = 'cs-cut-box';
      var ta = doc.createElement('textarea');
      ta.maxLength = 280;
      ta.rows = 3;
      ta.setAttribute('aria-label', say('yourAnswer', 'Your answer'));
      ta.value = sent[i] && sent[i].way === 'write' ? sent[i].text : '';
      box.appendChild(ta);
      var err = doc.createElement('p');
      err.className = 'cs-cut-err';
      err.setAttribute('role', 'alert');
      box.appendChild(err);
      var row = doc.createElement('div');
      row.className = 'cs-cut-row';
      var back = btn('cs-cut-quiet', say('back', 'Back'));
      var go = btn('cs-cut-go', say('send', 'Send'));
      row.appendChild(back);
      row.appendChild(go);
      box.appendChild(row);
      bodyEl.appendChild(box);
      back.addEventListener('click', function () { if (sent[i]) showSent(i); else showWays(i); if (!boxed) focusFirst(); });
      function submit() {
        var text = ta.value.replace(/\s+/g, ' ').trim();
        if (!text) { err.textContent = say('empty', 'Write a few words first.'); ta.focus(); return; }
        send(i, { way: 'write', text: text }, go, err);
      }
      go.addEventListener('click', submit);
      ta.addEventListener('keydown', function (ev) {
        if (ev.key === 'Enter' && !ev.shiftKey && !ev.isComposing) { ev.preventDefault(); submit(); }
        if (ev.key === 'Escape' || ev.key === 'Esc') { ev.preventDefault(); ev.stopPropagation(); back.click(); }
      });
      if (!boxed) ta.focus({ preventScroll: true });
    }

    // send hands the answer over and shows it sent, or why it was not.
    function send(i, ans, button, errEl) {
      if (!onAnswer || done) return;
      var was = button.textContent;
      button.disabled = true;
      if (button.className === 'cs-cut-go') button.textContent = say('sending', 'Sending…');
      var p;
      try { p = Promise.resolve(onAnswer(i, { way: ans.way, text: ans.text })); } catch (e) { p = Promise.reject(e); }
      p.then(function () {
        sent[i] = { way: ans.way, text: ans.text };
        if (held === i && !done) { showSent(i); if (!boxed) focusFirst(); }
      }, function (e) {
        if (done || held !== i) return;
        button.disabled = false;
        if (button.className === 'cs-cut-go') button.textContent = was;
        if (errEl) { errEl.textContent = failure(e); return; }
        statusEl.textContent = failure(e);
      });
    }

    // showSent is the answer as it went, and that the Director reads it
    // before it joins the story; it can be changed until the scene goes on.
    function showSent(i) {
      clear(bodyEl);
      var a = sent[i];
      if (a.way === 'write' && a.text) {
        var said = doc.createElement('p');
        said.className = 'cs-cut-said';
        said.textContent = '\u201c' + a.text + '\u201d';
        bodyEl.appendChild(said);
      }
      var note = doc.createElement('p');
      note.className = 'cs-cut-note';
      note.textContent = a.way === 'write' ? say('sent', 'Your Director reads it before it joins the story.') : say('leftIt', 'You left it to your Director. They decide what happens.');
      bodyEl.appendChild(note);
      if (onAnswer && !shut[i]) {
        var row = doc.createElement('div');
        row.className = 'cs-cut-row';
        var change = btn('cs-cut-quiet', say('change', 'Change my answer'));
        change.addEventListener('click', function () { showWays(i); if (!boxed) focusFirst(); });
        row.appendChild(change);
        bodyEl.appendChild(row);
      }
    }

    // showLines is what joined the story at moment i, just before it goes on.
    function showLines(i, lines) {
      clear(bodyEl);
      if (statusEl) statusEl.textContent = '';
      if (turnEl) turnEl.textContent = say('joined', 'Joins the story');
      var ul = doc.createElement('ul');
      ul.className = 'cs-cut-lines';
      ul.setAttribute('aria-live', 'polite');
      lines.forEach(function (l) {
        var li = doc.createElement('li');
        li.appendChild(doc.createTextNode('\u201c' + l.line + '\u201d'));
        if (l.from) {
          var by = doc.createElement('span');
          by.textContent = say('from', 'from') + ' ' + l.from;
          li.appendChild(by);
        }
        ul.appendChild(li);
      });
      bodyEl.appendChild(ul);
    }

    // holdAt stops the scene clock at moment i and puts its question up.
    function holdAt(i) {
      var m = moments[i];
      held = i;
      tc = Math.max(tc, m.at);
      el.classList.add('cs-cut-held');
      if (askEl && askEl.parentNode) askEl.parentNode.removeChild(askEl);
      askEl = doc.createElement('div');
      askEl.className = 'cs-cut-ask';
      askEl.setAttribute('role', 'group');
      var q = doc.createElement('p');
      q.className = 'cs-cut-q';
      q.id = 'cs-cut-q-' + seed + '-' + i;
      q.textContent = m.ask;
      askEl.setAttribute('aria-labelledby', q.id);
      var turn = turnEl = doc.createElement('p');
      turn.className = 'cs-cut-turn';
      turn.textContent = say('turn', 'Your turn');
      askEl.appendChild(turn);
      askEl.appendChild(q);
      bodyEl = doc.createElement('div');
      bodyEl.className = 'cs-cut-body';
      askEl.appendChild(bodyEl);
      statusEl = doc.createElement('p');
      statusEl.className = 'cs-cut-status';
      statusEl.setAttribute('aria-live', 'polite');
      statusEl.textContent = statusOf[i];
      askEl.appendChild(statusEl);
      if (sent[i]) showSent(i); else showWays(i);
      goBtn = null;
      if (opts.canContinue) {
        goBtn = doc.createElement('button');
        goBtn.type = 'button';
        goBtn.className = 'cs-cut-go';
        goBtn.textContent = say('go', 'Continue');
        askEl.appendChild(goBtn);
      }
      el.insertBefore(askEl, xBtn);
      if (goBtn && !boxed) goBtn.focus({ preventScroll: true });
      else if (!boxed) focusFirst();
      try { onMoment(i, { at: m.at, ask: m.ask, ways: m.ways.slice(), to: m.to || 'each' }); } catch (e) { /* the caller's problem */ }
    }

    // goFrom lets moment i go: the question leaves and the clock runs on.
    function goFrom(i) {
      if (i < 0 || i >= moments.length) return;
      released[i] = true;
      if (held !== i) return;
      held = -1;
      if (leaveTimer) { clearTimeout(leaveTimer); leaveTimer = 0; }
      el.classList.remove('cs-cut-held');
      var leaving = askEl;
      askEl = null;
      goBtn = null;
      bodyEl = null;
      statusEl = null;
      if (leaving) {
        if (still) { if (leaving.parentNode) leaving.parentNode.removeChild(leaving); } else {
          leaving.classList.add('cs-cut-ask-gone');
          setTimeout(function () { if (leaving.parentNode) leaving.parentNode.removeChild(leaving); }, 200);
        }
      }
      if (!boxed && !done) el.focus({ preventScroll: true });
      if (resting && !done) { resting = false; prev = null; raf = window.requestAnimationFrame(frame); }
    }

    function frame(now) {
      raf = 0;
      if (done) return;
      var dt = prev === null ? 0 : Math.min(0.1, (now - prev) / 1000);
      prev = now;
      t += dt;
      if (held < 0) {
        var next = due(tc + dt);
        if (next >= 0) holdAt(next); else tc += dt;
      }
      draw(dt);
      if (!done && !resting) raf = window.requestAnimationFrame(frame);
    }

    var relayout = 0;
    function onResize() {
      if (relayout) return;
      relayout = window.requestAnimationFrame(function () {
        relayout = 0;
        if (done) return;
        layout();
        if (resting) draw(0);
      });
    }

    function onKey(ev) {
      if (done) return;
      if (boxed && !el.contains(ev.target)) return;
      // The answer box takes its own keys (Enter sends, Escape steps back);
      // onBoxKey keeps them from the page.
      if (ev.key !== 'Tab' && askEl && ev.target && ev.target.tagName === 'TEXTAREA' && askEl.contains(ev.target)) return;
      if (ev.key === 'Escape' || ev.key === 'Esc') {
        ev.preventDefault();
        ev.stopPropagation();
        if (t >= ESCAPE_AFTER) close('escape');
        return;
      }
      if (ev.key === 'Tab' && !boxed) {
        // Focus stays inside the scene while it is up.
        var can = [xBtn, endBtn].filter(function (b) { return b.classList.contains('cs-cut-on'); });
        if (askEl) can = Array.prototype.slice.call(askEl.querySelectorAll('textarea, button:not([disabled])')).concat(can);
        ev.preventDefault();
        if (!can.length) { el.focus({ preventScroll: true }); return; }
        var at = can.indexOf(doc.activeElement);
        var next = ev.shiftKey ? (at <= 0 ? can.length - 1 : at - 1) : (at + 1) % can.length;
        can[next].focus({ preventScroll: true });
        return;
      }
      // Page shortcuts never fire under the scene.
      if (el.contains(ev.target)) ev.stopPropagation();
    }

    function onClick(ev) {
      if (done) return;
      var tgt = ev.target;
      if (xBtn.contains(tgt)) { if (t >= ESCAPE_AFTER) close('escape'); return; }
      if (goBtn && goBtn.contains(tgt)) { goFrom(held); return; }
      if (held >= 0) return;
      if (endBtn.contains(tgt) || ending(tl, tc).tapCloses) close('tap');
    }

    // While the scene covers the window the page under it is out of reach:
    // inert for the keyboard and screen readers, and its shortcuts stand down.
    var inerted = [], marked = false;
    function coverPage() {
      if (boxed) return;
      var html = doc.documentElement;
      if (!html.hasAttribute('data-full-surface')) { html.setAttribute('data-full-surface', ''); marked = true; }
      if (host !== doc.body) return;
      Array.prototype.forEach.call(doc.body.children, function (c) {
        if (c === el || c.tagName === 'SCRIPT' || c.tagName === 'STYLE' || c.hasAttribute('inert') || /(^| )cs-cut( |$)/.test(c.className)) return;
        c.setAttribute('inert', '');
        inerted.push(c);
      });
    }
    function uncoverPage() {
      inerted.forEach(function (c) { c.removeAttribute('inert'); });
      inerted = [];
      if (marked) doc.documentElement.removeAttribute('data-full-surface');
    }

    var ro = null;
    function close(why) {
      if (done) return;
      done = true;
      if (leaveTimer) clearTimeout(leaveTimer);
      if (raf) window.cancelAnimationFrame(raf);
      if (relayout) window.cancelAnimationFrame(relayout);
      doc.removeEventListener('keydown', onKey, true);
      window.removeEventListener('resize', onResize);
      window.removeEventListener('orientationchange', onResize);
      if (ro) ro.disconnect();
      uncoverPage();
      el.classList.add('cs-cut-leave');
      if (why === 'stopped') el.classList.add('cs-cut-quick');
      setTimeout(function () {
        // A browser allows only a few WebGL contexts, so the scene gives its own back.
        if (gpu) gpu.destroy();
        if (el.parentNode) el.parentNode.removeChild(el);
      }, why === 'stopped' ? 300 : 560);
      if (prevFocus && prevFocus.focus && doc.contains(prevFocus)) {
        try { prevFocus.focus({ preventScroll: true }); } catch (e) { /* the page moved on */ }
      }
      try { onClose(why); } catch (e) { /* the caller's problem, not the scene's */ }
    }

    function onBoxKey(ev) { if (askEl && askEl.contains(ev.target)) ev.stopPropagation(); }

    doc.addEventListener('keydown', onKey, true);
    el.addEventListener('keydown', onBoxKey);
    el.addEventListener('click', onClick);
    window.addEventListener('resize', onResize);
    window.addEventListener('orientationchange', onResize);
    if (window.ResizeObserver) { ro = new ResizeObserver(onResize); ro.observe(el); }
    coverPage();
    if (!boxed) el.focus({ preventScroll: true });
    layout();
    sized = true;
    var first = due(0);
    if (first >= 0) holdAt(first);
    draw(0);
    raf = window.requestAnimationFrame(frame);

    return {
      stop: function () { close('stopped'); },
      time: function () { return tc; },
      held: function () { return held; },
      go: function (i, lines) {
        if (done || i < 0 || i >= moments.length) return;
        var shown = (Array.isArray(lines) ? lines : []).filter(function (l) { return l && typeof l.line === 'string' && l.line; }).slice(0, 12)
          .map(function (l) { return { line: String(l.line).slice(0, 280), from: typeof l.from === 'string' ? l.from.slice(0, 80) : '' }; });
        if (held !== i || !shown.length) { goFrom(i); return; }
        // The lines stay long enough to read, then the scene goes on.
        released[i] = true;
        showLines(i, shown);
        if (leaveTimer) clearTimeout(leaveTimer);
        leaveTimer = setTimeout(function () { leaveTimer = 0; goFrom(i); }, Math.min(9000, 2500 + 1500 * shown.length));
      },
      answered: function (i, ans) {
        if (done || i < 0 || i >= moments.length || !ans || typeof ans !== 'object') return;
        var way = ans.way === 'director' ? 'director' : 'write';
        sent[i] = { way: way, text: way === 'write' ? String(ans.text || '').slice(0, 280) : '' };
        if (held === i && bodyEl && !leaveTimer) showSent(i);
      },
      status: function (i, text, closed) {
        if (done || i < 0 || i >= moments.length) return;
        statusOf[i] = typeof text === 'string' ? text.slice(0, 200) : '';
        var wasShut = shut[i];
        shut[i] = !!closed;
        if (held !== i || !statusEl || leaveTimer) return;
        statusEl.textContent = statusOf[i];
        if (wasShut !== shut[i] && bodyEl && !bodyEl.querySelector('textarea')) { if (sent[i]) showSent(i); else showWays(i); }
      },
      hold: function (i) {
        if (done || i < 0 || i >= moments.length || held === i) return;
        // Every moment before it counts as asked, so the scene lands on this one.
        for (var j = 0; j < moments.length; j++) if (moments[j].at < moments[i].at && j !== i) released[j] = true;
        released[i] = false;
        if (held >= 0) goFrom(held);
        if (tc <= moments[i].at) holdAt(i);
        else released[i] = true;
      },
      element: el
    };
  }

  return play;
  })();

  var api = {
    play: function (host, scene, opts) { return play(host, scene, opts || {}); },
    kinds: {
      background: KINDS.background.slice(), arrivals: ARRIVALS.slice(), overlays: KINDS.overlays.slice(), textStyles: KINDS.textStyles.slice(),
      layouts: TEXT.layouts.slice(), textArrivals: TEXT.arrivals.slice(), textLeavings: TEXT.leavings.slice(),
      ways: WAYS.slice()
    },
    looks: LOOKS,
    pupils: PUPILS,
    colors: DEFAULT_COLOR,
    _pure: pure
  };
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  if (root) root.ChronicleCutscene = api;
})(typeof window !== 'undefined' ? window : null);
