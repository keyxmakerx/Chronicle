// stage.js: one graphics context for every small effect (window.FXStage).
// A browser allows only a handful of WebGL contexts, so effects that each made
// their own would start losing them on a busy page. The stage keeps one FX on
// one hidden canvas (the page's SharedGL canvas when it has one, so the sky,
// the crafting benches and these effects all share a single context), lends it
// to an effect for one frame, and copies the picture out to the effect's own
// 2D canvas at once. static/js/fx/fx.ai.md is the guide.
(function (root) {
  'use strict';

  var own = null, inst = null, instGen = -1, failed = false;

  function shared() { return root.SharedGL && root.SharedGL.context ? root.SharedGL : null; }

  // The hidden canvas and a count of how many times its context was restored.
  function host() {
    var sg = shared();
    if (sg) { var c = sg.context(); return c ? { canvas: c.canvas, gen: c.gen, fit: sg.fit, lost: c.lost } : null; }
    if (failed || !root.WebGL2RenderingContext) return null;
    if (!own) {
      var cv = document.createElement('canvas'); cv.width = 16; cv.height = 16;
      own = { canvas: cv, gen: 0, lost: false };
      cv.addEventListener('webglcontextlost', function (e) { e.preventDefault(); own.lost = true; });
      cv.addEventListener('webglcontextrestored', function () { own.lost = false; own.gen++; });
    }
    // Only ever grows, so one effect never shrinks another's room.
    return { canvas: own.canvas, gen: own.gen, lost: own.lost, fit: function (w, h) {
      if (own.canvas.width < w || own.canvas.height < h) { own.canvas.width = Math.max(own.canvas.width, w); own.canvas.height = Math.max(own.canvas.height, h); }
    } };
  }

  var FXStage = {
    // The shared FX, or null when this device cannot give one. A restored
    // context makes a new one: whatever an effect built on the old is gone,
    // and gen() is how it knows to rebuild.
    fx: function () {
      var h = host();
      if (!h || h.lost) return null;
      if (inst && instGen === h.gen && inst.canvas === h.canvas) return inst;
      try { inst = new root.FX(h.canvas, { keep: true }); instGen = h.gen; } catch (e) { inst = null; failed = !shared(); if (root.console) console.error(e); }
      return inst;
    },
    // True while the context is lost and may yet be restored.
    lost: function () { var h = host(); return !!h && h.lost; },
    gen: function () { var h = host(); return h ? h.gen : -1; },
    // Lends the context for one frame: draw(fx) must finish into the default
    // framebuffer (fx.finish(hdr, { target: null })). The picture is then
    // copied into dest, a canvas, stretched to fill it. False when there is no
    // context, so the caller falls down a step.
    render: function (w, h, draw, dest) {
      var fx = this.fx(); if (!fx) return false;
      var hs = host(); w = Math.max(1, Math.round(w)); h = Math.max(1, Math.round(h));
      hs.fit(w, h);
      fx.view = { w: w, h: h };
      // A recipe that threw must not leave its framebuffer or blending to the next user.
      try { draw(fx); } finally { fx.view = null; fx.gl.bindFramebuffer(fx.gl.FRAMEBUFFER, null); fx.gl.disable(fx.gl.BLEND); }
      if (hs.lost) return false;
      var g = dest.getContext('2d');
      g.drawImage(hs.canvas, 0, hs.canvas.height - h, w, h, 0, 0, dest.width, dest.height);
      return true;
    }
  };

  root.FXStage = FXStage;
})(typeof window !== 'undefined' ? window : globalThis);
