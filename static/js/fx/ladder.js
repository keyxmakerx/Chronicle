// ladder.js: what an effect plays on this device (window.FXLadder, FXMeter).
// Three steps, richest first: full (the engine at the size and finish the
// recipe was made for), plain (half the pixels, thirty frames a second, a
// lighter finish) and still (one drawn picture, or the number alone). An
// effect is written once and takes its step from here: the device and the
// browser decide whether it can run, the person's motion choice decides
// whether it may, and a meter watching real frame times steps it down when a
// device turns out slow. The decision logic has no DOM, so it runs in tests.
(function (root) {
  'use strict';

  var ORDER = ['full', 'plain', 'still'];
  // What each playing step asks of a recipe: pixel scale, frames a second, and
  // the options to pass to fx.finish.
  var TIERS = {
    full: { scale: 1, fps: 60, finish: {} },
    plain: { scale: 0.5, fps: 30, finish: { bloom: 0.3, grain: 0, fringe: 0 } }
  };

  // The first step to try. Off never plays; calm plays one pass when the
  // person asks. A device the page already found slow starts on plain.
  function pick(o) {
    if (!o.can || o.mode === 'off') return 'still';
    if (o.mode === 'calm' && !o.asked) return 'still';
    return o.slow ? 'plain' : 'full';
  }
  function down(tier) { return ORDER[Math.min(ORDER.length - 1, ORDER.indexOf(tier) + 1)]; }

  // Watches frame times. Says true once, after a full window, when most
  // frames ran past the limit: the caller steps down and a new meter starts.
  // The first frames are skipped, since shaders compile there.
  function Meter(o) {
    o = o || {};
    this.skip = o.skip === undefined ? 6 : o.skip; this.size = o.size || 30; this.limit = o.limit || 28; this.share = o.share || 0.5;
    this.n = 0; this.slow = 0;
  }
  Meter.prototype.push = function (ms) {
    if (this.skip > 0) { this.skip--; return false; }
    this.n++; if (ms > this.limit) this.slow++;
    if (this.n < this.size) return false;
    var due = this.slow / this.n > this.share;
    this.n = 0; this.slow = 0;
    return due;
  };

  // Runs one effect on one canvas. effect: { make(fx, tier, w, h) -> { frame(t, dt), destroy? },
  // still(g2d, w, h), length? }. What make builds draws through
  // fx.finish(hdr, tier.finish) into the default framebuffer, w by h pixels;
  // the stage stretches that into the canvas. Returns { tier(), ask(), stop() }.
  function run(el, canvas, effect, o) {
    o = o || {};
    var env = o.env || {}, stage = o.stage || root.FXStage, SG = root.SharedGL;
    var raf = env.raf || root.requestAnimationFrame.bind(root);
    var can = o.can !== undefined ? o.can : root.FX.can(), reduce = !!o.reduce;
    var asked = false, until = 0, t = 0, last = 0, drawn = -1e9, tier, inst = null, gen = -1, meter, pending = false, stopped = false;

    function mode() { return root.FX.mode(el, reduce); }
    function slow() { return !!(SG && SG.isSlow && SG.isSlow()); }
    function drawStill() { var g = canvas.getContext('2d'); g.clearRect(0, 0, canvas.width, canvas.height); if (effect.still) effect.still(g, canvas.width, canvas.height); }
    function drop() { if (inst && inst.destroy) inst.destroy(); inst = null; gen = -1; }
    // A frame is slow against its own step's pace: plain runs at half the rate.
    function newMeter(at) { return new Meter(Object.assign({ limit: TIERS[at] ? 1700 / TIERS[at].fps : 28 }, o.meter)); }
    function settle(next) {
      drop(); tier = next; meter = newMeter(next); last = 0;
      if (tier === 'still') drawStill();
    }
    function go() { if (!pending && !stopped && tier !== 'still') { pending = true; raf(step); } }
    function step(ts) {
      pending = false; if (stopped || tier === 'still') return;
      if (mode() === 'off' || !can || (mode() === 'calm' && t >= until)) { settle('still'); return; }
      if (!env.noHidden && root.document && root.document.hidden) { last = 0; go(); return; }
      if (stage.lost && stage.lost()) { last = 0; go(); return; }
      if (ts - drawn < 1000 / TIERS[tier].fps - 3) { go(); return; }
      var dt = last ? Math.min(0.05, (ts - last) / 1000) : 0, ms = last ? ts - last : 0, tp = TIERS[tier], ok;
      last = ts; drawn = ts;
      try {
        if (!inst || gen !== stage.gen()) {
          drop(); gen = stage.gen();
          var fx = stage.fx(); if (!fx) throw new Error('This device gave no graphics context.');
          inst = effect.make(fx, tp, Math.round(canvas.width * tp.scale), Math.round(canvas.height * tp.scale));
        }
        t += dt;
        ok = stage.render(canvas.width * tp.scale, canvas.height * tp.scale, function () { inst.frame(t, dt); }, canvas);
      } catch (e) { ok = false; if (root.console) console.error(e); }
      if (!ok) { settle('still'); return; }
      if (ms && meter.push(ms)) {
        if (tier === 'full' && SG && SG.markSlow) SG.markSlow();
        settle(down(tier));
      }
      go();
    }

    tier = pick({ can: can, mode: mode(), asked: false, slow: slow() });
    meter = newMeter(tier);
    if (tier === 'still') drawStill(); else go();

    return {
      tier: function () { return tier; },
      // Calm: plays one pass. Off, or a device that cannot: does nothing.
      ask: function () {
        var m = mode(); if (!can || m === 'off' || stopped) return;
        asked = true; until = t + (effect.length || 2);
        if (tier === 'still') { settle(pick({ can: can, mode: m, asked: asked, slow: slow() })); go(); }
      },
      stop: function () { stopped = true; drop(); }
    };
  }

  root.FXMeter = Meter;
  root.FXLadder = { ORDER: ORDER, TIERS: TIERS, pick: pick, down: down, run: run };
})(typeof window !== 'undefined' ? window : globalThis);
